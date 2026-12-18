// Package cmdutil is the shared factory commands use to resolve config,
// credentials and an API client. It also owns the parsed global flags so every
// subpackage can read them.
//
// License: AGPL-3.0
package cmdutil

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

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
	// TimeoutSec is the per-request client timeout in seconds (default 60).
	TimeoutSec int
}

// Timeout returns the configured client timeout, defaulting to 60s. Slow
// self-hosted instances (the local dev profile can block for 10s+ on a
// health check) made a hard 30s unusable.
func Timeout() time.Duration {
	if G.TimeoutSec > 0 {
		return time.Duration(G.TimeoutSec) * time.Second
	}
	return 60 * time.Second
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
	// discovery counts clients handed out to build callbacks, so a dry-run
	// preview can disclose that a read-only discovery GET was made.
	discovery int
	// orgUID / userUID cache /user/profile lookups for this process.
	orgUID  string
	userUID string
}

// DiscoveryCount reports how many clients the Factory has handed out.
func (f *Factory) DiscoveryCount() int { return f.discovery }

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
		// core returns a bare error; wrap it so a missing/invalid current
		// profile classifies as config (exit 3) instead of internal (exit 5).
		p, err := f.Config.Current()
		if err != nil {
			return nil, errs.NewConfig(errs.SubtypeProfileNotFound, err.Error())
		}
		return p, nil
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
	f.discovery++
	return client.New(client.Options{BaseURL: u, Token: tok, Transport: f.transportOrDefault(), Timeout: Timeout()})
}

// RedactedToken returns a masked token for dry-run previews.
func (f *Factory) RedactedToken() string {
	tok, _ := f.Token()
	return credential.Redact(tok)
}

// DryRun renders the preview for a request: server, masked token, method,
// path, params and body. It never sends anything. A missing profile or server
// is an error: a preview that omits the target host is misleading.
//
// The target organization is deliberately NOT fetched during dry-run (that
// would be a network call). The preview names the profile and states
// organizationVerified=false so no one mistakes the preview for a verified
// authorization context; `auth status --check` is the offline-safe way to see
// the server-reported current organization.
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
	if p, err := f.Profile(); err == nil {
		out["profile"] = p.Name
		out["organizationVerified"] = false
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

// CurrentOrg returns the uid of the user's current organization as the server
// reports it (GET /api/v1/user/profile → currentOrganization.uid). It is
// fetched at most once per process and cached; a dry-run never calls it
// because it is a network read. Commands that hit endpoints the backend
// does not auto-scope (ticket count/status, workflow actions) need this.
func (f *Factory) CurrentOrg(ctx context.Context) (uid string, err error) {
	if f.orgUID != "" {
		return f.orgUID, nil
	}
	c, err := f.Client()
	if err != nil {
		return "", err
	}
	resp, err := c.Do(ctx, client.Request{Method: "GET", Path: "/api/v1/user/profile"})
	if err != nil {
		return "", err
	}
	var u struct {
		CurrentOrganization *struct {
			UID string `json:"uid"`
		} `json:"currentOrganization"`
	}
	if err := resp.Data(&u); err != nil {
		return "", err
	}
	if u.CurrentOrganization == nil || u.CurrentOrganization.UID == "" {
		return "", errs.NewAuthorization(errs.SubtypePermissionDenied, "the user has no current organization; run `bytedesk org switch --org <uid>` first")
	}
	f.orgUID = u.CurrentOrganization.UID
	return f.orgUID, nil
}

// CurrentUserID returns the uid of the authenticated user (/user/profile → uid).
func (f *Factory) CurrentUserID(ctx context.Context) (string, error) {
	if f.userUID != "" {
		return f.userUID, nil
	}
	c, err := f.Client()
	if err != nil {
		return "", err
	}
	resp, err := c.Do(ctx, client.Request{Method: "GET", Path: "/api/v1/user/profile"})
	if err != nil {
		return "", err
	}
	var u struct {
		UID string `json:"uid"`
	}
	if err := resp.Data(&u); err != nil {
		return "", err
	}
	f.userUID = u.UID
	return u.UID, nil
}
