// Package catalog is the declarative single source of command metadata.
//
// One Spec drives --help, `bytedesk schema` introspection, runtime validation
// and the risk gate. There is no second hand-written catalog.
//
// License: AGPL-3.0
package catalog

import (
	"fmt"
	"sort"
)

// Effect describes what a command does to remote state.
type Effect string

const (
	EffectRead        Effect = "read"
	EffectWrite       Effect = "write"
	EffectDestructive Effect = "destructive"
)

// Risk is the blast radius if the command is run by mistake.
type Risk string

const (
	RiskLow    Risk = "low"
	RiskMedium Risk = "medium"
	RiskHigh   Risk = "high"
)

// Confirmation is whether the user must explicitly approve.
type Confirmation string

const (
	ConfirmNotRequired  Confirmation = "not_required"
	ConfirmUserRequired Confirmation = "user_required"
)

// Idempotency describes replay safety.
type Idempotency string

const (
	IdempotencySafe    Idempotency = "safe"
	IdempotencyUnsafe  Idempotency = "unsafe"
	IdempotencyUnknown Idempotency = "unknown"
)

// SafetySpec is the four-axis risk model. The fields are independent: none is
// derived from another.
type SafetySpec struct {
	Effect       Effect       `json:"effect"`
	Risk         Risk         `json:"risk"`
	Confirmation Confirmation `json:"confirmation"`
	Idempotency  Idempotency  `json:"idempotency"`
}

// UnknownWrite is the default for any undeclared write: worst case on every axis.
var UnknownWrite = SafetySpec{EffectWrite, RiskHigh, ConfirmUserRequired, IdempotencyUnknown}

// ReadOnly is the default for read-only commands.
var ReadOnly = SafetySpec{EffectRead, RiskLow, ConfirmNotRequired, IdempotencySafe}

// Validate rejects incomplete or contradictory declarations at registration.
func (s SafetySpec) Validate() error {
	switch s.Effect {
	case EffectRead, EffectWrite, EffectDestructive:
	default:
		return fmt.Errorf("effect %q", s.Effect)
	}
	switch s.Risk {
	case RiskLow, RiskMedium, RiskHigh:
	default:
		return fmt.Errorf("risk %q", s.Risk)
	}
	switch s.Confirmation {
	case ConfirmNotRequired, ConfirmUserRequired:
	default:
		return fmt.Errorf("confirmation %q", s.Confirmation)
	}
	switch s.Idempotency {
	case IdempotencySafe, IdempotencyUnsafe, IdempotencyUnknown:
	default:
		return fmt.Errorf("idempotency %q", s.Idempotency)
	}
	if s.Effect == EffectRead && s.Confirmation == ConfirmUserRequired {
		return fmt.Errorf("read commands must not require confirmation")
	}
	return nil
}

// Flag describes one CLI flag for schema output.
type Flag struct {
	Name        string   `json:"name"`
	Shorthand   string   `json:"shorthand,omitempty"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Required    bool     `json:"required,omitempty"`
	Default     string   `json:"default,omitempty"`
	Enum        []string `json:"enum,omitempty"`
}

// Endpoint is the backend call a command maps to.
type Endpoint struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	// Permission is the backend @PreAuthorize authority, when one is active.
	Permission string `json:"permission,omitempty"`
}

// Spec is the full declaration of one command.
type Spec struct {
	// Path is the dotted command path, e.g. "thread.close".
	Path      string     `json:"path"`
	Summary   string     `json:"summary"`
	UseWhen   string     `json:"useWhen,omitempty"`
	AvoidWhen string     `json:"avoidWhen,omitempty"`
	Flags     []Flag     `json:"flags,omitempty"`
	Endpoint  *Endpoint  `json:"endpoint,omitempty"`
	Safety    SafetySpec `json:"safety"`
	Paginated bool       `json:"paginated,omitempty"`
	DryRun    bool       `json:"dryRun"`
	Examples  []string   `json:"examples,omitempty"`
	// Deprecated marks commands kept only for migration.
	Deprecated string `json:"deprecated,omitempty"`
}

var registry = map[string]Spec{}

// Register adds a spec. Duplicate paths or invalid safety specs panic so the
// mistake is caught at build/test time, not on the wire.
func Register(s Spec) {
	if s.Path == "" {
		panic("catalog: spec path is empty")
	}
	if _, dup := registry[s.Path]; dup {
		panic("catalog: duplicate spec " + s.Path)
	}
	if err := s.Safety.Validate(); err != nil {
		panic("catalog: invalid safety for " + s.Path + ": " + err.Error())
	}
	if s.Endpoint != nil {
		if s.Endpoint.Method == "" || s.Endpoint.Path == "" {
			panic("catalog: endpoint needs method and path for " + s.Path)
		}
	}
	registry[s.Path] = s
}

// Get returns a spec by path.
func Get(path string) (Spec, bool) { s, ok := registry[path]; return s, ok }

// All returns every registered spec sorted by path.
func All() []Spec {
	out := make([]Spec, 0, len(registry))
	for _, s := range registry {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
