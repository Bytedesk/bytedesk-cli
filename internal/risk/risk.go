// Package risk enforces the confirmation gate declared by a catalog Spec.
//
// License: AGPL-3.0
package risk

import (
	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
)

// Gate decides whether a command may proceed.
//
// When the spec requires user confirmation and confirmed is false it returns
// a *errs.ConfirmationRequiredError carrying the action and risk. The caller
// must surface it to the user; it exits with code 10 and is not a failure.
func Gate(s catalog.Spec, action string, confirmed bool) error {
	if s.Safety.Confirmation != catalog.ConfirmUserRequired {
		return nil
	}
	if confirmed {
		return nil
	}
	return errs.NewConfirmationRequired(string(s.Safety.Risk), action)
}

// Requires reports whether the spec needs --yes.
func Requires(s catalog.Spec) bool {
	return s.Safety.Confirmation == catalog.ConfirmUserRequired
}
