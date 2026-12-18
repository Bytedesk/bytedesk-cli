// Package client is the HTTP client for the bytedesk REST API.
//
// Security invariants:
//   - The Bearer token is only ever sent to the profile's server. Redirects to
//     a different scheme/host are blocked before the request is re-issued.
//   - Non-idempotent requests are never retried automatically.
//   - Server URL must be https (or loopback http when explicitly allowed).
//
// License: AGPL-3.0
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/errclass"
	"github.com/Bytedesk/bytedesk-cli/internal/validate"
)

// Options configures a Client.
type Options struct {
	// BaseURL is the validated server URL.
	BaseURL *url.URL
	// Token is the Bearer token.
	Token string
	// Timeout is the per-request timeout. Defaults to 30s.
	Timeout time.Duration
	// MaxRetries is the number of retries for idempotent requests on
	// transient failure (network error, 429, 5xx). Defaults to 2.
	MaxRetries int
	// Transport lets tests inject a fake round tripper.
	Transport http.RoundTripper
}

// Client talks to one bytedesk server.
type Client struct {
	base  *url.URL
	token string
	http  *http.Client
	retry int
}

// New builds a Client. It fails when the token is empty or the URL is nil.
func New(opts Options) (*Client, error) {
	if opts.BaseURL == nil {
		return nil, errs.NewConfig(errs.SubtypeServerNotSet, "server URL not configured")
	}
	if strings.TrimSpace(opts.Token) == "" {
		return nil, errs.NewAuth(errs.SubtypeNoCredentials, "no access token; run `bytedesk auth login --access-token-stdin`")
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	retries := opts.MaxRetries
	if retries == 0 {
		retries = 2
	}
	transport := opts.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	return &Client{
		base:  opts.BaseURL,
		token: opts.Token,
		retry: retries,
		http: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			// Never follow redirects transparently: the token must stay on base.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Request is one API call.
type Request struct {
	Method string
	Path   string
	// Params are query parameters.
	Params url.Values
	// Body is the JSON body; nil for GET.
	Body interface{}
	// RawBody, when set, is sent as-is with ContentType.
	RawBody     []byte
	ContentType string
}

// Response is the decoded backend envelope plus the raw body.
type Response struct {
	StatusCode int
	Header     http.Header
	Raw        []byte
	Result     *errclass.JsonResult
}

// Data decodes the envelope's data field into v.
//
// A 2xx response with an empty body (e.g. 204 No Content, which the backend
// returns for a repeated soft delete) carries no envelope and no data: that
// is a success with nothing to decode, not a decoding failure.
func (r *Response) Data(v interface{}) error {
	if r.Result == nil {
		if r.StatusCode >= 200 && r.StatusCode < 300 && len(r.Raw) == 0 {
			return nil
		}
		return errs.NewAPI(errs.SubtypeDecodingFailed, "response has no JsonResult envelope")
	}
	if len(r.Result.Data) == 0 || string(r.Result.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(r.Result.Data, v); err != nil {
		return errs.NewAPI(errs.SubtypeDecodingFailed, fmt.Sprintf("decode data: %v", err))
	}
	return nil
}

// Do executes the request and enforces the envelope contract.
func (c *Client) Do(ctx context.Context, req Request) (*Response, error) {
	if err := validate.APIPath(req.Path); err != nil {
		return nil, err
	}
	idempotent := req.Method == http.MethodGet || req.Method == http.MethodHead
	var lastErr error
	for attempt := 0; attempt <= c.retry; attempt++ {
		if attempt > 0 {
			if !idempotent {
				break
			}
			select {
			case <-ctx.Done():
				return nil, errs.NewNetwork(errs.SubtypeTimeout, "request cancelled: "+ctx.Err().Error())
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			}
		}
		resp, err := c.once(ctx, req, idempotent)
		if err == nil {
			return resp, nil
		}
		if !isTransient(err) || !idempotent {
			return nil, err
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errs.NewInternal("request loop exited without result")
}

func (c *Client) once(ctx context.Context, req Request, idempotent bool) (*Response, error) {
	out, raw, err := c.send(ctx, req)
	if err != nil {
		return nil, err
	}
	if !isRedirect(out.StatusCode) {
		return out, nil
	}
	// Validate the redirect before deciding anything: a cross-host target is
	// refused even when we would not follow it, so the token can never leak.
	loc := out.Header.Get("Location")
	next, perr := c.resolveRedirect(raw.Request.URL, loc)
	if perr != nil {
		return nil, perr
	}
	if !idempotent {
		return nil, errs.NewPolicy(errs.SubtypeRedirectBlocked, "redirect on non-idempotent request not followed")
	}
	r2 := req
	r2.Path = next
	r2.Params = nil
	out2, _, err := c.send(ctx, r2)
	return out2, err
}

func (c *Client) send(ctx context.Context, req Request) (*Response, *http.Response, error) {
	u := *c.base
	q := u.Query()
	for k, vs := range req.Params {
		for _, v := range vs {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	u.Path = strings.TrimRight(u.Path, "/") + req.Path

	var body io.Reader
	contentType := ""
	switch {
	case req.RawBody != nil:
		body = bytes.NewReader(req.RawBody)
		contentType = req.ContentType
	case req.Body != nil:
		b, err := json.Marshal(req.Body)
		if err != nil {
			return nil, nil, errs.NewValidation(errs.SubtypeInvalidArgument, "data", err.Error())
		}
		body = bytes.NewReader(b)
		contentType = "application/json"
	}

	httpReq, err := http.NewRequestWithContext(ctx, req.Method, u.String(), body)
	if err != nil {
		return nil, nil, errs.NewValidation(errs.SubtypeInvalidArgument, "path", err.Error())
	}
	if contentType != "" {
		httpReq.Header.Set("Content-Type", contentType)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.token)
	httpReq.Header.Set("User-Agent", "bytedesk-cli")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, nil, classifyTransport(err)
	}
	raw, rerr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if rerr != nil {
		return nil, nil, errs.NewNetwork(errs.SubtypeConnectionRefused, rerr.Error())
	}

	out := &Response{StatusCode: resp.StatusCode, Header: resp.Header.Clone(), Raw: raw}
	if isRedirect(resp.StatusCode) {
		return out, resp, nil
	}
	result, ok := errclass.Decode(raw)
	out.Result = result
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, errclass.FromHTTP(resp, raw)
	}
	if ok {
		if err := errclass.FromEnvelope(result); err != nil {
			return nil, nil, err
		}
	}
	return out, resp, nil
}

// resolveRedirect validates a Location header and returns the new path on
// the same server. Cross-host or scheme-relative targets are rejected.
func (c *Client) resolveRedirect(from *url.URL, loc string) (string, error) {
	if loc == "" {
		return "", errs.NewAPI(errs.SubtypeHTTPError, "redirect without Location")
	}
	ref, err := url.Parse(loc)
	if err != nil {
		return "", errs.NewAPI(errs.SubtypeHTTPError, fmt.Sprintf("invalid redirect Location: %v", err))
	}
	target := from.ResolveReference(ref)
	if !validate.SameHost(c.base, target) {
		return "", errs.NewPolicy(errs.SubtypeRedirectBlocked, fmt.Sprintf("refusing redirect to %s://%s; the access token stays on the configured server", target.Scheme, target.Host))
	}
	if target.User != nil {
		return "", errs.NewPolicy(errs.SubtypeRedirectBlocked, "redirect target embeds credentials")
	}
	path := target.Path
	if target.RawQuery != "" {
		path += "?" + target.RawQuery
	}
	return path, nil
}

func isRedirect(code int) bool {
	switch code {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	}
	return false
}

func isTransient(err error) bool {
	p, ok := errs.As(err)
	if !ok {
		return false
	}
	switch p.Category {
	case errs.CategoryNetwork:
		return true
	case errs.CategoryAPI:
		return p.Subtype == errs.SubtypeRateLimited
	}
	return false
}

func classifyTransport(err error) error {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return errs.NewNetwork(errs.SubtypeTimeout, err.Error()).WithHint("the server did not respond in time")
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		if strings.Contains(ue.Error(), "no such host") || strings.Contains(ue.Error(), "dial tcp") {
			return errclass.Transport(err)
		}
	}
	return errclass.Transport(err)
}
