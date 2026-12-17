// Package errclass translates backend responses into typed errs.
//
// bytedesk wraps responses in JsonResult{message, code, data}. HTTP status is
// checked first; business codes are only mapped when they are verified. An
// unknown non-success code is an api error, never a guessed auth category.
//
// License: AGPL-3.0
package errclass

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

// SuccessCode is JsonResult.success(...) default.
const SuccessCode = 200

// JsonResult is the backend envelope.
type JsonResult struct {
	Message string          `json:"message"`
	Code    int             `json:"code"`
	Data    json.RawMessage `json:"data"`
}

// Decode parses a JsonResult body. An empty or non-JSON body is not fatal:
// the HTTP status alone decides.
func Decode(body []byte) (*JsonResult, bool) {
	if len(body) == 0 {
		return nil, false
	}
	var r JsonResult
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, false
	}
	return &r, true
}

// FromHTTP classifies a non-2xx response.
func FromHTTP(resp *http.Response, body []byte) error {
	r, hasEnvelope := Decode(body)
	msg := http.StatusText(resp.StatusCode)
	code := 0
	if hasEnvelope {
		if r.Message != "" {
			msg = r.Message
		}
		code = r.Code
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return errs.NewAuth(errs.SubtypeTokenRejected, msg).WithCode(code).WithHint("run `bytedesk auth login --access-token-stdin` to refresh credentials")
	case http.StatusForbidden:
		return errs.NewAuthorization(errs.SubtypePermissionDenied, msg).WithCode(code)
	case http.StatusTooManyRequests:
		return errs.NewAPI(errs.SubtypeRateLimited, msg).WithCode(code).WithHint("slow down and retry later")
	default:
		sub := errs.SubtypeHTTPError
		// Only a business (4xx) response carries a meaningful backend code;
		// a 5xx status wins over whatever code the body echoes.
		if resp.StatusCode < 500 && code != 0 && code != SuccessCode {
			sub = errs.SubtypeBusinessError
		}
		return errs.NewAPI(sub, fmt.Sprintf("HTTP %d: %s", resp.StatusCode, msg)).WithCode(code)
	}
}

// FromEnvelope classifies a 2xx response whose business code is not a
// success. Any non-200 code is an error; nothing is inferred from message text.
func FromEnvelope(r *JsonResult) error {
	if r.Code == SuccessCode {
		return nil
	}
	return errs.NewAPI(errs.SubtypeUnknownCode, fmt.Sprintf("business code %d: %s", r.Code, r.Message)).WithCode(r.Code)
}

// Transport wraps a transport-level error into a network error.
func Transport(err error) error {
	return errs.NewNetwork(errs.SubtypeConnectionRefused, err.Error()).WithHint("check the server URL and network connectivity")
}
