// Exit code derivation.
//
// License: AGPL-3.0
package output

import "github.com/Bytedesk/bytedesk-cli/errs"

const (
	ExitOK                   = 0
	ExitAPI                  = 1
	ExitValidation           = 2
	ExitAuth                 = 3
	ExitNetwork              = 4
	ExitInternal             = 5
	ExitPolicy               = 6
	ExitConfirmationRequired = 10
)

// ExitCodeOf returns the shell exit code for err. Untyped errors are internal.
func ExitCodeOf(err error) int {
	if err == nil {
		return ExitOK
	}
	return errs.CategoryOf(err).ExitCode()
}

// IsConfirmation reports whether err is the exit-code-10 gate signal.
func IsConfirmation(err error) bool { return errs.IsConfirmationRequired(err) }
