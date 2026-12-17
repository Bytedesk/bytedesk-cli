// Package errs defines the typed error contract for bytedesk-cli.
//
// Every error carries a closed Category set and a declared Subtype; the two
// together form the wire-stable identifier that scripts and agents branch on.
// See ERROR_CONTRACT.md for the full specification.
//
// License: AGPL-3.0
package errs

// Category is the top-level taxonomy axis. Wire JSON: "type".
type Category string

const (
	CategoryValidation     Category = "validation"
	CategoryAuthentication Category = "authentication"
	CategoryAuthorization  Category = "authorization"
	CategoryConfig         Category = "config"
	CategoryNetwork        Category = "network"
	CategoryAPI            Category = "api"
	CategoryPolicy         Category = "policy"
	CategoryInternal       Category = "internal"
	CategoryConfirmation   Category = "confirmation"
)

// ExitCode is the shell exit code derived from a Category.
func (c Category) ExitCode() int {
	switch c {
	case CategoryValidation:
		return 2
	case CategoryAuthentication, CategoryAuthorization, CategoryConfig:
		return 3
	case CategoryNetwork:
		return 4
	case CategoryInternal:
		return 5
	case CategoryPolicy:
		return 6
	case CategoryConfirmation:
		return 10
	case CategoryAPI:
		return 1
	}
	return 5
}
