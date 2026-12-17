// Predicates and constructors for classifying errors.
//
// License: AGPL-3.0
package errs

import "errors"

// As extracts the typed Problem from err, or false when err is untyped.
func As(err error) (Problem, bool) {
	var t Typed
	if errors.As(err, &t) {
		return t.Problem(), true
	}
	return Problem{}, false
}

// IsConfirmationRequired reports whether err is the exit-code-10 signal.
func IsConfirmationRequired(err error) bool {
	var cre *ConfirmationRequiredError
	return errors.As(err, &cre)
}

// CategoryOf returns the Category of err, or CategoryInternal for untyped errors.
func CategoryOf(err error) Category {
	if p, ok := As(err); ok {
		return p.Category
	}
	return CategoryInternal
}

// NewValidation builds a validation error.
func NewValidation(sub Subtype, param, msg string) *Error {
	return New(CategoryValidation, sub, msg).WithParam(param)
}

// NewConfig builds a config error.
func NewConfig(sub Subtype, msg string) *Error {
	return New(CategoryConfig, sub, msg)
}

// NewAuth builds an authentication error.
func NewAuth(sub Subtype, msg string) *Error {
	return New(CategoryAuthentication, sub, msg)
}

// NewAuthorization builds an authorization error.
func NewAuthorization(sub Subtype, msg string) *Error {
	return New(CategoryAuthorization, sub, msg)
}

// NewNetwork builds a network error.
func NewNetwork(sub Subtype, msg string) *Error {
	return New(CategoryNetwork, sub, msg)
}

// NewPolicy builds a policy error.
func NewPolicy(sub Subtype, msg string) *Error {
	return New(CategoryPolicy, sub, msg)
}

// NewInternal builds an internal error.
func NewInternal(msg string) *Error {
	return New(CategoryInternal, SubtypeInternal, msg)
}

// NewAPI builds an api error.
func NewAPI(sub Subtype, msg string) *Error {
	return New(CategoryAPI, sub, msg)
}
