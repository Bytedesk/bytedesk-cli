// Problem is embedded by every typed error.
//
// License: AGPL-3.0
package errs

import (
	"encoding/json"
	"fmt"
)

// Problem is the shared payload of all typed errors.
type Problem struct {
	Category Category `json:"type"`
	Subtype  Subtype  `json:"subtype"`
	// Code is the upstream numeric code when known. It never carries CLI-internal meaning.
	Code    int    `json:"code,omitempty"`
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
	// Param names the single offending parameter.
	Param string `json:"param,omitempty"`
}

// Error implements error.
func (p Problem) Error() string { return p.Message }

// Typed is implemented by every typed error in this package.
type Typed interface {
	error
	Problem() Problem
}

// Error is the generic typed error. Domain constructors return it
// pre-populated with the right Category and Subtype.
type Error struct {
	Prob Problem `json:"-"`
}

// New builds a typed error. It panics when the subtype is not declared so a
// mistake is caught at construction rather than on the wire.
func New(cat Category, sub Subtype, msg string) *Error {
	if !IsDeclared(sub) {
		panic(fmt.Sprintf("errs: undeclared subtype %q", sub))
	}
	return &Error{Prob: Problem{Category: cat, Subtype: sub, Message: msg}}
}

// Error implements error.
func (e *Error) Error() string { return e.Prob.Message }

// Problem implements Typed.
func (e *Error) Problem() Problem { return e.Prob }

// MarshalJSON renders the Problem payload so the error envelope is {type,subtype,...}.
func (e *Error) MarshalJSON() ([]byte, error) { return json.Marshal(e.Prob) }

// WithCode returns a copy carrying the upstream numeric code.
func (e *Error) WithCode(code int) *Error {
	c := *e
	c.Prob.Code = code
	return &c
}

// WithHint returns a copy carrying a recovery hint.
func (e *Error) WithHint(hint string) *Error {
	c := *e
	c.Prob.Hint = hint
	return &c
}

// WithParam returns a copy naming the offending parameter.
func (e *Error) WithParam(param string) *Error {
	c := *e
	c.Prob.Param = param
	return &c
}

// ConfirmationRequiredError is emitted when a user_required command runs
// without --yes. It exits with code 10 and is not a failure.
type ConfirmationRequiredError struct {
	Prob   Problem `json:"-"`
	Risk   string  `json:"risk"`
	Action string  `json:"action"`
}

// NewConfirmationRequired builds the exit-code-10 signal.
func NewConfirmationRequired(risk, action string) *ConfirmationRequiredError {
	return &ConfirmationRequiredError{
		Prob: Problem{
			Category: CategoryConfirmation,
			Subtype:  SubtypeConfirmationRequired,
			Message:  fmt.Sprintf("high-risk operation requires confirmation: %s", action),
			Hint:     "present the action and risk to the user; after explicit consent re-run with --yes appended",
		},
		Risk:   risk,
		Action: action,
	}
}

// Error implements error.
func (e *ConfirmationRequiredError) Error() string { return e.Prob.Message }

// Problem implements Typed.
func (e *ConfirmationRequiredError) Problem() Problem { return e.Prob }

// MarshalJSON flattens the Problem fields alongside risk/action.
func (e *ConfirmationRequiredError) MarshalJSON() ([]byte, error) {
	type flat struct {
		Problem
		Risk   string `json:"risk"`
		Action string `json:"action"`
	}
	return json.Marshal(flat{Problem: e.Prob, Risk: e.Risk, Action: e.Action})
}

// FromProblem re-hydrates a typed error from a wire Problem.
func FromProblem(p Problem) *Error {
	return &Error{Prob: p}
}
