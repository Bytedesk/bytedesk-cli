// Error rendering to stderr.
//
// License: AGPL-3.0
package output

import (
	"io"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

// Failure writes the error envelope {ok:false,error:{...}} to w and returns
// the process exit code. Untyped errors are wrapped as internal errors so a
// bare string never escapes onto the wire.
func Failure(w io.Writer, err error) int {
	code := ExitCodeOf(err)
	body := interface{}(err.Error())
	if p, ok := errs.As(err); ok {
		body = p
	} else {
		body = errs.NewInternal(err.Error()).Problem()
	}
	if cre, ok := err.(*errs.ConfirmationRequiredError); ok {
		body = confirmationBody{Problem: cre.Prob, Risk: cre.Risk, Action: cre.Action}
	}
	_ = encodeJSON(w, ErrorEnvelope{OK: false, Error: body}, "")
	return code
}

type confirmationBody struct {
	errs.Problem
	Risk   string `json:"risk"`
	Action string `json:"action"`
}
