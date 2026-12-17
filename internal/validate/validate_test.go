// License: AGPL-3.0
package validate

import (
	"testing"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

func TestServerURLPolicy(t *testing.T) {
	cases := []struct {
		raw            string
		allowLoopback  bool
		wantOK         bool
		wantPath       string // expected u.Path when ok
		wantErrSubtype errs.Subtype
	}{
		{"https://example.com", false, true, "", ""},
		{"https://example.com/", false, true, "", ""},
		{"https://example.com/bytedesk/", false, true, "/bytedesk", "deployment path prefix is kept"},
		{"https://example.com/api/v1?x=1#f", false, true, "/api/v1", ""}, // query/fragment dropped
		{"http://example.com", false, false, "", errs.SubtypeInsecureTransport},
		{"http://127.0.0.1:9003", false, false, "", errs.SubtypeInsecureTransport},
		{"http://127.0.0.1:9003", true, true, "", ""},
		{"http://localhost:9003", true, true, "", ""},
		{"http://[::1]:9003", true, true, "", ""},
		{"ftp://example.com", false, false, "", errs.SubtypeInsecureTransport},
		{"https://user:pw@example.com", false, false, "", errs.SubtypeInsecureTransport},
		{"", false, false, "", errs.SubtypeServerNotSet},
		{"https://", false, false, "", errs.SubtypeInvalidArgument},
	}
	for _, c := range cases {
		u, err := ServerURL(c.raw, c.allowLoopback)
		if !c.wantOK {
			if err == nil {
				t.Errorf("%q: expected error", c.raw)
				continue
			}
			p, _ := errs.As(err)
			if p.Subtype != c.wantErrSubtype {
				t.Errorf("%q: subtype %s want %s", c.raw, p.Subtype, c.wantErrSubtype)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: unexpected error %v", c.raw, err)
			continue
		}
		if u.Path != c.wantPath || u.RawQuery != "" || u.Fragment != "" {
			t.Errorf("%q: got path=%q want %q (query=%q fragment=%q)", c.raw, u.Path, c.wantPath, u.RawQuery, u.Fragment)
		}
	}
}

func TestAPIPathPolicy(t *testing.T) {
	ok := []string{"/api/v1/thread/query", "/auth/v1/login", "/a/b?x=1"}
	for _, p := range ok {
		if err := APIPath(p); err != nil {
			t.Errorf("%q: unexpected error %v", p, err)
		}
	}
	blocked := map[string]errs.Subtype{
		"https://evil.example/x":         errs.SubtypeHostNotAllowed,
		"//evil.example/x":               errs.SubtypeHostNotAllowed,
		"http://127.0.0.1:9003/api/v1/x": errs.SubtypeHostNotAllowed,
		"api/v1/x":                       errs.SubtypeInvalidArgument,
		"":                               errs.SubtypeInvalidArgument,
	}
	for p, want := range blocked {
		err := APIPath(p)
		if err == nil {
			t.Errorf("%q: expected error", p)
			continue
		}
		pr, _ := errs.As(err)
		if pr.Subtype != want {
			t.Errorf("%q: subtype %s want %s", p, pr.Subtype, want)
		}
	}
}

func TestSameHost(t *testing.T) {
	a := mustURL(t, "https://example.com")
	b := mustURL(t, "https://example.com/other")
	c := mustURL(t, "https://evil.example")
	d := mustURL(t, "http://example.com")
	if !SameHost(a, b) {
		t.Error("same scheme+host must match")
	}
	if SameHost(a, c) || SameHost(a, d) {
		t.Error("different host or scheme must not match")
	}
}
