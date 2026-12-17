// License: AGPL-3.0
package errs

import (
	"encoding/json"
	"testing"
)

func TestCategoryExitCodes(t *testing.T) {
	cases := map[Category]int{
		CategoryValidation:     2,
		CategoryAuthentication: 3,
		CategoryAuthorization:  3,
		CategoryConfig:         3,
		CategoryNetwork:        4,
		CategoryInternal:       5,
		CategoryPolicy:         6,
		CategoryAPI:            1,
		CategoryConfirmation:   10,
	}
	for c, want := range cases {
		if got := c.ExitCode(); got != want {
			t.Errorf("%s: got %d want %d", c, got, want)
		}
	}
}

func TestNewRejectsUndeclaredSubtype(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for undeclared subtype")
		}
	}()
	_ = New(CategoryAPI, Subtype("not_a_subtype"), "x")
}

func TestErrorWireShape(t *testing.T) {
	e := New(CategoryAuthorization, SubtypePermissionDenied, "denied").WithCode(403).WithHint("ask admin").WithParam("uid")
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]interface{}{
		"type": "authorization", "subtype": "permission_denied", "code": float64(403),
		"message": "denied", "hint": "ask admin", "param": "uid",
	} {
		if m[k] != want {
			t.Errorf("%s = %v, want %v", k, m[k], want)
		}
	}
	if _, has := m["Prob"]; has {
		t.Error("internal field Prob leaked onto the wire")
	}
}

func TestConfirmationRequiredIsNotFailureButExits10(t *testing.T) {
	e := NewConfirmationRequired("high", "org leave abc")
	if !IsConfirmationRequired(e) {
		t.Fatal("not detected as confirmation")
	}
	if CategoryOf(e) != CategoryConfirmation {
		t.Fatalf("category %s", CategoryOf(e))
	}
	b, _ := json.Marshal(e)
	var m map[string]interface{}
	_ = json.Unmarshal(b, &m)
	if m["risk"] != "high" || m["action"] != "org leave abc" {
		t.Errorf("risk/action not flattened: %s", b)
	}
	if m["type"] != "confirmation" {
		t.Errorf("type not flattened: %s", b)
	}
}

func TestAsReturnsFalseForUntyped(t *testing.T) {
	if _, ok := As(errPlain{}); ok {
		t.Fatal("untyped error matched")
	}
	if CategoryOf(errPlain{}) != CategoryInternal {
		t.Fatal("untyped error must map to internal")
	}
}

type errPlain struct{}

func (errPlain) Error() string { return "plain" }
