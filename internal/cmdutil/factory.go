// Package cmdutil is the shared factory commands use to resolve config,
// credentials and an API client. It also owns the parsed global flags so every
// subpackage can read them.
//
// License: AGPL-3.0
package cmdutil

import (
	"io"
	"net/http"
	"net/url"
	"os"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/core"
	"github.com/Bytedesk/bytedesk-cli/internal/credential"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
	"github.com/Bytedesk/bytedesk-cli/internal/validate"
)

// Globals holds the resolved global flags for the current invocation.
type Globals struct {
	Format        string
	Profile       string
	DryRun        bool
	JQ            string
	PageAll       bool
	PageLimit     int
	PageDelay     int
	AllowInsecure bool
	Yes           bool
}

// G is the live global flag set, bound by the root command's persistent flags.
var G Globals

// DefaultTransport, when non-nil, replaces http.DefaultTransport for every
// client a Factory builds. Tests use it to intercept requests without a server.
var DefaultTransport http.RoundTripper

// Factory resolves everything a command needs.
type Factory struct {
	Config  *core.Config
	Globals Globals
	// transport lets tests inject a fake round tripper.
	transport http.RoundTripper
}

// New loads config from disk.
func New() (*Factory, error) {
	cfg, err := core.Load()
	if err != nil {
		return nil, errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
	}
	return &Factory{Config: cfg, Globals: G}, nil
}

// NewWithConfig builds a factory over an in-memory config (tests).
func NewWithConfig(cfg *core.Config) *Factory {
	return &Factory{Config: cfg, Globals: G}
}

// SetTransport overrides the HTTP transport (tests).
func (f *Factory) SetTransport(t http.RoundTripper) { f.transport = t }

// transportOrDefault returns the per-factory transport, else the package
// default, else nil (client falls back to http.DefaultTransport).
func (f *Factory) transportOrDefault() http.RoundTripper {
	if f.transport != nil {
		return f.transport
	}
	return DefaultTransport
}

// Profile returns the active profile: --profile flag, else config current.
func (f *Factory) Profile() (*core.Profile, error) {
	name := f.Globals.Profile
	if name == "" {
		return f.Config.Current()
	}
	p, ok := f.Config.Profiles[name]
	if !ok {
		return nil, errs.NewConfig(errs.SubtypeProfileNotFound, "profile "+name+" not found")
	}
	cp := p
	return &cp, nil
}

// Server validates and returns the active server URL.
//
// Precedence: active profile's server, then $BYTEDESK_SERVER.
func (f *Factory) Server() (*url.URL, error) {
	allow := f.Config.AllowInsecureLoopback || f.Globals.AllowInsecure
	if p, err := f.Profile(); err == nil && p.Server != "" {
		return validate.ServerURL(p.Server, allow)
	}
	if env := os.Getenv(core.ServerEnv); env != "" {
		return validate.ServerURL(env, allow)
	}
	return nil, errs.NewConfig(errs.SubtypeServerNotSet, "no server configured; run `bytedesk profile add` or pass --server")
}

// Token returns the access token for the active profile.
func (f *Factory) Token() (string, error) {
	p, err := f.Profile()
	if err != nil {
		return "", err
	}
	return credential.Load(p.Name)
}

// Client builds an authenticated client.
func (f *Factory) Client() (*client.Client, error) {
	u, err := f.Server()
	if err != nil {
		return nil, err
	}
	tok, err := f.Token()
	if err != nil {
		return nil, err
	}
	return client.New(client.Options{BaseURL: u, Token: tok, Transport: f.transportOrDefault()})
}

// RedactedToken returns a masked token for dry-run previews.
func (f *Factory) RedactedToken() string {
	tok, _ := f.Token()
	return credential.Redact(tok)
}

// DryRun renders the preview for a request: server, masked token, method,
// path, params and body. It never sends anything. A missing profile or server
// is an error: a preview that omits the target host is misleading.
func (f *Factory) DryRun(method, path string, params url.Values, body interface{}) (map[string]interface{}, error) {
	u, err := f.Server()
	if err != nil {
		return nil, err
	}
	out := map[string]interface{}{
		"dryRun": true,
		"server": u.String(),
		"method": method,
		"path":   path,
	}
	if tok := f.RedactedToken(); tok != "" {
		out["token"] = tok
	}
	if len(params) > 0 {
		out["params"] = params
	}
	if body != nil {
		out["body"] = body
	}
	return out, nil
}

// Success writes a success envelope with the globally selected format and jq.
func Success(w io.Writer, data interface{}, meta *output.Meta) error {
	return output.Success(w, output.Format(G.Format), data, meta, G.JQ)
}
