// License: AGPL-3.0
package errclass

import (
	"net/http"
	"testing"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

func resp(code int) *http.Response { return &http.Response{StatusCode: code} }

func TestFromHTTPMapsStatusToCategory(t *testing.T) {
	cases := []struct {
		code     int
		body     string
		cat      errs.Category
		sub      errs.Subtype
		upstream int
	}{
		{401, `{"message":"token expired","code":401,"data":null}`, errs.CategoryAuthentication, errs.SubtypeTokenRejected, 401},
		{403, `{"message":"no permission","code":403}`, errs.CategoryAuthorization, errs.SubtypePermissionDenied, 403},
		{429, `{"message":"slow down","code":429}`, errs.CategoryAPI, errs.SubtypeRateLimited, 429},
		{500, `{"message":"boom","code":500}`, errs.CategoryAPI, errs.SubtypeHTTPError, 500},
		{500, `not json`, errs.CategoryAPI, errs.SubtypeHTTPError, 0},
		{400, `{"message":"bad","code":4001}`, errs.CategoryAPI, errs.SubtypeBusinessError, 4001},
	}
	for _, c := range cases {
		err := FromHTTP(resp(c.code), []byte(c.body))
		p, ok := errs.As(err)
		if !ok {
			t.Fatalf("%d: untyped error", c.code)
		}
		if p.Category != c.cat || p.Subtype != c.sub {
			t.Errorf("%d: got %s/%s want %s/%s", c.code, p.Category, p.Subtype, c.cat, c.sub)
		}
		if p.Code != c.upstream {
			t.Errorf("%d: code %d want %d", c.code, p.Code, c.upstream)
		}
	}
}

// The success code must never be inferred from message text.
func TestFromEnvelopeTreatsAnyNon200AsError(t *testing.T) {
	if err := FromEnvelope(&JsonResult{Code: 200, Message: "ok"}); err != nil {
		t.Fatalf("200 must be success: %v", err)
	}
	for _, r := range []*JsonResult{
		{Code: 400, Message: "login required"},
		{Code: 401, Message: "unauthorized"},
		{Code: 403, Message: "forbidden"},
		{Code: 99999, Message: "anything"},
	} {
		err := FromEnvelope(r)
		if err == nil {
			t.Errorf("code %d must be an error", r.Code)
			continue
		}
		p, _ := errs.As(err)
		// Must be api/unknown_code — never re-classified as auth by text.
		if p.Category != errs.CategoryAPI || p.Subtype != errs.SubtypeUnknownCode {
			t.Errorf("code %d: got %s/%s, must stay api/unknown_code", r.Code, p.Category, p.Subtype)
		}
		if p.Code != r.Code {
			t.Errorf("code %d: upstream code not preserved", r.Code)
		}
	}
}

func TestDecodeIgnoresNonJSON(t *testing.T) {
	if _, ok := Decode(nil); ok {
		t.Error("empty body decoded")
	}
	if _, ok := Decode([]byte("<html>")); ok {
		t.Error("html decoded")
	}
	r, ok := Decode([]byte(`{"message":"m","code":1,"data":{"x":1}}`))
	if !ok || r.Code != 1 || string(r.Data) != `{"x":1}` {
		t.Errorf("valid envelope mis-decoded: %+v", r)
	}
}
