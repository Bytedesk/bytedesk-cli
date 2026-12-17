// License: AGPL-3.0
package catalog

import (
	"testing"
)

func TestRegisterRejectsInvalidSpecs(t *testing.T) {
	cases := map[string]func(){
		"empty path": func() { Register(Spec{Safety: ReadOnly}) },
		"bad effect": func() {
			Register(Spec{Path: "t.a", Safety: SafetySpec{"x", RiskLow, ConfirmNotRequired, IdempotencySafe}})
		},
		"bad risk": func() {
			Register(Spec{Path: "t.b", Safety: SafetySpec{EffectRead, "x", ConfirmNotRequired, IdempotencySafe}})
		},
		"bad confirm":    func() { Register(Spec{Path: "t.c", Safety: SafetySpec{EffectRead, RiskLow, "x", IdempotencySafe}}) },
		"bad idempotent": func() { Register(Spec{Path: "t.d", Safety: SafetySpec{EffectRead, RiskLow, ConfirmNotRequired, "x"}}) },
		"read+confirm": func() {
			Register(Spec{Path: "t.e", Safety: SafetySpec{EffectRead, RiskLow, ConfirmUserRequired, IdempotencySafe}})
		},
		"partial ep": func() { Register(Spec{Path: "t.f", Safety: ReadOnly, Endpoint: &Endpoint{Method: "GET"}}) },
	}
	for name, fn := range cases {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: expected panic", name)
				}
			}()
			fn()
		}()
	}
}

func TestDuplicatePathPanics(t *testing.T) {
	Register(Spec{Path: "dup.once", Safety: ReadOnly})
	defer func() {
		if recover() == nil {
			t.Error("expected panic on duplicate")
		}
	}()
	Register(Spec{Path: "dup.once", Safety: ReadOnly})
}

func TestAllIsSorted(t *testing.T) {
	Register(Spec{Path: "zz.last", Safety: ReadOnly})
	all := All()
	for i := 1; i < len(all); i++ {
		if all[i-1].Path > all[i].Path {
			t.Errorf("not sorted: %s > %s", all[i-1].Path, all[i].Path)
		}
	}
	if _, ok := Get("does.not.exist"); ok {
		t.Error("unknown path resolved")
	}
}

func TestSafetyFieldsAreIndependent(t *testing.T) {
	// ReadOnly and UnknownWrite differ on every axis; none derived from another.
	r := ReadOnly
	if r.Effect == EffectWrite || r.Risk == RiskHigh || r.Confirmation == ConfirmUserRequired || r.Idempotency == IdempotencyUnknown {
		t.Error("ReadOnly defaults wrong")
	}
	u := UnknownWrite
	if u.Effect != EffectWrite || u.Risk != RiskHigh || u.Confirmation != ConfirmUserRequired || u.Idempotency != IdempotencyUnknown {
		t.Error("UnknownWrite defaults wrong")
	}
	// A medium-risk write without confirmation is valid (independent axes).
	if err := (SafetySpec{EffectWrite, RiskMedium, ConfirmNotRequired, IdempotencySafe}).Validate(); err != nil {
		t.Errorf("medium write without confirmation rejected: %v", err)
	}
}
