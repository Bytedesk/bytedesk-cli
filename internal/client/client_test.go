// License: AGPL-3.0
package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

// fakeRT is a scripted RoundTripper: each request pops the next responder.
type fakeRT struct {
	responses []func(*http.Request) *http.Response
	hits      int32
}

func (f *fakeRT) RoundTrip(r *http.Request) (*http.Response, error) {
	i := int(atomic.AddInt32(&f.hits, 1)) - 1
	if i >= len(f.responses) {
		i = len(f.responses) - 1
	}
	if resp := f.responses[i](r); resp != nil {
		// net/http populates resp.Request; mirror that so redirect resolution
		// resolves relative Location headers against the real URL.
		resp.Request = r
		return resp, nil
	}
	return nil, errors.New("connection reset by peer")
}

func jsonResp(code int, body string, hdr http.Header) *http.Response {
	return &http.Response{
		StatusCode: code,
		Header:     hdr,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newTestClient(t *testing.T, rt http.RoundTripper) *Client {
	t.Helper()
	base, _ := url.Parse("https://server.example")
	c, err := New(Options{BaseURL: base, Token: "tok-12345678", Transport: rt, MaxRetries: 1})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewRejectsMissingTokenOrURL(t *testing.T) {
	base, _ := url.Parse("https://x")
	if _, err := New(Options{BaseURL: base, Token: ""}); err == nil {
		t.Error("empty token accepted")
	} else if p, _ := errs.As(err); p.Category != errs.CategoryAuthentication {
		t.Errorf("category %s", p.Category)
	}
	if _, err := New(Options{BaseURL: nil, Token: "t"}); err == nil {
		t.Error("nil URL accepted")
	}
}

func TestBearerAndBaseURL(t *testing.T) {
	var got *http.Request
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		got = r
		return jsonResp(200, `{"message":"ok","code":200,"data":{"uid":"u1"}}`, nil)
	}}}
	c := newTestClient(t, rt)
	resp, err := c.Do(context.Background(), Request{Method: "GET", Path: "/api/v1/thread/query", Params: url.Values{"pageNumber": {"0"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Header.Get("Authorization") != "Bearer tok-12345678" {
		t.Errorf("authorization header %q", got.Header.Get("Authorization"))
	}
	if got.URL.String() != "https://server.example/api/v1/thread/query?pageNumber=0" {
		t.Errorf("url %s", got.URL.String())
	}
	var d struct{ Uid string }
	if err := resp.Data(&d); err != nil || d.Uid != "u1" {
		t.Errorf("data decode: %+v %v", d, err)
	}
}

func TestRejectsAbsolutePath(t *testing.T) {
	rt := &fakeRT{}
	c := newTestClient(t, rt)
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "https://evil.example/x"})
	if err == nil {
		t.Fatal("absolute path accepted")
	}
	if p, _ := errs.As(err); p.Category != errs.CategoryPolicy {
		t.Errorf("category %s", p.Category)
	}
	if rt.hits != 0 {
		t.Error("request was sent despite policy violation")
	}
}

func TestCrossHostRedirectBlocked(t *testing.T) {
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		return jsonResp(302, "", http.Header{"Location": {"https://evil.example/steal"}})
	}}}
	c := newTestClient(t, rt)
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/api/v1/x"})
	if err == nil {
		t.Fatal("cross-host redirect followed")
	}
	p, _ := errs.As(err)
	if p.Category != errs.CategoryPolicy || p.Subtype != errs.SubtypeRedirectBlocked {
		t.Errorf("got %s/%s", p.Category, p.Subtype)
	}
	if rt.hits != 1 {
		t.Errorf("redirect target was contacted %d times", rt.hits)
	}
}

func TestSameHostRedirectFollowedForGet(t *testing.T) {
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{
		func(r *http.Request) *http.Response {
			return jsonResp(302, "", http.Header{"Location": {"/api/v1/moved"}})
		},
		func(r *http.Request) *http.Response {
			if r.URL.Path != "/api/v1/moved" {
				t.Errorf("redirect landed on %s", r.URL.Path)
			}
			return jsonResp(200, `{"code":200,"message":"ok","data":{"moved":true}}`, nil)
		},
	}}
	c := newTestClient(t, rt)
	resp, err := c.Do(context.Background(), Request{Method: "GET", Path: "/api/v1/old"})
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]interface{}
	_ = resp.Data(&d)
	if d["moved"] != true {
		t.Errorf("data %v", d)
	}
}

func TestRedirectNotFollowedForPost(t *testing.T) {
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		return jsonResp(307, "", http.Header{"Location": {"/api/v1/other"}})
	}}}
	c := newTestClient(t, rt)
	_, err := c.Do(context.Background(), Request{Method: "POST", Path: "/api/v1/x", Body: map[string]string{"a": "1"}})
	if err == nil {
		t.Fatal("POST redirect followed")
	}
	if rt.hits != 1 {
		t.Errorf("POST was re-issued %d times", rt.hits)
	}
}

// Non-idempotent requests must never be retried, even on transient failure.
func TestPostNotRetriedOnTransientFailure(t *testing.T) {
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		return nil // transport error
	}}}
	c := newTestClient(t, rt)
	_, err := c.Do(context.Background(), Request{Method: "POST", Path: "/api/v1/x", Body: map[string]string{"a": "1"}})
	if err == nil {
		t.Fatal("expected transport error")
	}
	if rt.hits != 1 {
		t.Errorf("POST retried %d times", rt.hits)
	}
}

// Idempotent GET may retry transient failures up to MaxRetries.
func TestGetRetriedOnTransientFailure(t *testing.T) {
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		return nil
	}}}
	c := newTestClient(t, rt)
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/api/v1/x"})
	if err == nil {
		t.Fatal("expected transport error")
	}
	if rt.hits != 2 { // 1 initial + MaxRetries=1
		t.Errorf("GET hits = %d, want 2", rt.hits)
	}
	if p, _ := errs.As(err); p.Category != errs.CategoryNetwork {
		t.Errorf("category %s", p.Category)
	}
}

func TestBusinessErrorCodeIsErrorEvenOn200(t *testing.T) {
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		return jsonResp(200, `{"message":"login required","code":401,"data":null}`, nil)
	}}}
	c := newTestClient(t, rt)
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/api/v1/x"})
	if err == nil {
		t.Fatal("200 + business code 401 treated as success")
	}
	p, _ := errs.As(err)
	if p.Category != errs.CategoryAPI || p.Subtype != errs.SubtypeUnknownCode {
		t.Errorf("business code must stay api/unknown_code, got %s/%s", p.Category, p.Subtype)
	}
}

func Test401MapsToAuthentication(t *testing.T) {
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		return jsonResp(401, `{"message":"invalid token","code":401}`, nil)
	}}}
	c := newTestClient(t, rt)
	_, err := c.Do(context.Background(), Request{Method: "GET", Path: "/api/v1/x"})
	p, _ := errs.As(err)
	if p.Category != errs.CategoryAuthentication || p.Subtype != errs.SubtypeTokenRejected {
		t.Errorf("got %s/%s", p.Category, p.Subtype)
	}
}

func TestTransportTimeoutClassified(t *testing.T) {
	base, _ := url.Parse("https://x")
	c, _ := New(Options{BaseURL: base, Token: "t", Timeout: 10 * time.Millisecond, Transport: timeoutRT{}})
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	_, err := c.Do(ctx, Request{Method: "GET", Path: "/x"})
	if err == nil {
		t.Fatal("expected timeout")
	}
	p, ok := errs.As(err)
	if !ok || p.Category != errs.CategoryNetwork {
		t.Errorf("got %+v ok=%v", p, ok)
	}
}

type timeoutRT struct{}

func (timeoutRT) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: context.DeadlineExceeded}
}

func TestDataDecodeErrorsAreTyped(t *testing.T) {
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		return jsonResp(200, `{"code":200,"data":{"uid":123}}`, nil)
	}}}
	c := newTestClient(t, rt)
	resp, err := c.Do(context.Background(), Request{Method: "GET", Path: "/x"})
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Uid string `json:"uid"`
	}
	if err := resp.Data(&d); err == nil {
		t.Fatal("expected decode error")
	} else if p, _ := errs.As(err); p.Subtype != errs.SubtypeDecodingFailed {
		t.Errorf("subtype %s", p.Subtype)
	}
	var raw map[string]interface{}
	_ = json.Unmarshal(resp.Raw, &raw)
	if raw["code"] != float64(200) {
		t.Errorf("raw envelope not preserved: %s", resp.Raw)
	}
}

// A 2xx with an empty body (204 No Content, as the backend answers for a
// repeated soft delete) is a success with nothing to decode, not a decoding
// failure. Verified against the real backend by the live suite.
func TestEmpty2xxBodyIsSuccessWithoutData(t *testing.T) {
	for _, code := range []int{http.StatusNoContent, http.StatusOK} {
		rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
			return jsonResp(code, "", nil)
		}}}
		c := newTestClient(t, rt)
		resp, err := c.Do(context.Background(), Request{Method: "POST", Path: "/api/v1/x/delete", Body: map[string]string{"uid": "u"}})
		if err != nil {
			t.Fatalf("%d: Do returned %v", code, err)
		}
		var v map[string]interface{}
		if err := resp.Data(&v); err != nil {
			t.Fatalf("%d: Data returned %v", code, err)
		}
		if v != nil {
			t.Fatalf("%d: expected nil data, got %v", code, v)
		}
	}
	// A non-2xx empty body must still be an error.
	rt := &fakeRT{responses: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		return jsonResp(http.StatusInternalServerError, "", nil)
	}}}
	c := newTestClient(t, rt)
	if _, err := c.Do(context.Background(), Request{Method: "POST", Path: "/api/v1/x/delete"}); err == nil {
		t.Fatal("500 with empty body must be an error")
	}
}
