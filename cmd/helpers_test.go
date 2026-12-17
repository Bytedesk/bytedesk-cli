// License: AGPL-3.0
package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/core"
)

// runCLI executes the root command against an isolated config dir and
// captures stdout, stderr and the exit code exactly as main() would.
type result struct {
	stdout, stderr string
	code           int
	hits           int32
	lastRequest    *http.Request
	routes         []routeHit
}

func runCLI(t *testing.T, env map[string]string, args ...string) result {
	t.Helper()
	return runCLIWith(t, env, nil, args...)
}

// runCLIWith is runCLI plus a setup hook that runs after the isolated config
// dir exists, so a test can seed a profile before the command executes.
func runCLIWith(t *testing.T, env map[string]string, setup func(*testing.T), args ...string) result {
	t.Helper()
	return runCLIT(t, env, setup, nil, args...)
}

// runCLIT is the full form: an optional transport overrides the default
// recording fake so a test can route by path.
func runCLIT(t *testing.T, env map[string]string, setup func(*testing.T), tr http.RoundTripper, args ...string) result {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(core.ConfigDirEnv, dir)
	for k, v := range env {
		t.Setenv(k, v)
	}
	if _, ok := env[credentialTokenEnv]; !ok {
		t.Setenv(credentialTokenEnv, "")
	}
	if setup != nil {
		setup(t)
	}

	rt := &recordingRT{}
	if tr != nil {
		rt = &recordingRT{} // still used for the hit counter / last request
	}
	cmdutil.G = cmdutil.Globals{}
	root := NewRoot()
	// Inject the transport into every factory a command creates.
	cmdutil.DefaultTransport = rt
	if tr != nil {
		cmdutil.DefaultTransport = tr
	}

	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(args)

	err := root.ExecuteContext(context.Background())
	res := result{stdout: out.String(), stderr: errb.String(), hits: atomic.LoadInt32(&rt.hits)}
	if tr == nil {
		if rt.last != nil {
			res.lastRequest = rt.last
		}
	} else if r, ok := tr.(*routeRT); ok {
		res.hits = int32(len(r.hits))
		res.routes = r.hits
	}
	if err != nil {
		// Mirror Execute(): Cobra usage errors become typed validation errors.
		err = classify(err)
		res.code = exitCodeOf(err)
		res.stderr = renderFailure(err)
	}
	return res
}

// recordingRT counts requests and records the last one.
type recordingRT struct {
	hits int32
	last *http.Request
}

func (r *recordingRT) RoundTrip(req *http.Request) (*http.Response, error) {
	atomic.AddInt32(&r.hits, 1)
	r.last = req
	// Mirrors the real /api/v1/user/profile: currentOrganization is an object.
	body := `{"message":"ok","code":200,"data":{"uid":"fake","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"},"currentRoles":[{"uid":"r1","name":"super"}]}}`
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

const credentialTokenEnv = "BYTEDESK_ACCESS_TOKEN"

// routeRT answers each request from the first matching path prefix and
// records every hit so tests can assert on count and query.
type routeRT struct {
	routes map[string]string // path prefix -> JSON body
	hits   []routeHit
}

type routeHit struct {
	Path     string
	RawQuery string
	Method   string
	Body     string
}

func (r *routeRT) RoundTrip(req *http.Request) (*http.Response, error) {
	body := ""
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		body = string(b)
	}
	r.hits = append(r.hits, routeHit{Path: req.URL.Path, RawQuery: req.URL.RawQuery, Method: req.Method, Body: body})
	// "ECHO" as a route body wraps the request body in a JsonResult envelope,
	// so a test can assert exactly what was POSTed.
	if resp, ok := r.routes[req.URL.Path]; ok {
		if resp == "ECHO" {
			resp = `{"message":"ok","code":200,"data":` + body + `}`
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(resp)), Request: req}, nil
	}
	best, bestResp := "", ""
	for prefix, resp := range r.routes {
		if strings.HasPrefix(req.URL.Path, prefix) && len(prefix) > len(best) {
			best, bestResp = prefix, resp
		}
	}
	if best != "" {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(bestResp)), Request: req}, nil
	}
	return &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"message":"not found","code":404}`)), Request: req}, nil
}

// runCLIRoute runs the command with a routeRT as the transport so tests can
// script different responses per endpoint.
func runCLIRoute(t *testing.T, env map[string]string, rt *routeRT, args ...string) result {
	t.Helper()
	return runCLIT(t, env, writeProfile, rt, args...)
}

// pageBody renders a StablePageResult envelope with the given uids.
func pageBody(number, size, totalElements, totalPages int, uids ...string) string {
	content := make([]map[string]string, 0, len(uids))
	for _, u := range uids {
		content = append(content, map[string]string{"uid": u, "title": "t-" + u})
	}
	b, _ := json.Marshal(map[string]interface{}{
		"message": "success", "code": 200,
		"data": map[string]interface{}{
			"content": content, "number": number, "size": size,
			"numberOfElements": len(uids), "totalElements": totalElements, "totalPages": totalPages,
		},
	})
	return string(b)
}

// hasProfile writes a config with one profile pointed at a fake https server.
// runCLI creates a fresh config dir per call, so tests that need a profile
// call runCLIWithProfile instead of hasProfile+runCLI.
func writeProfile(t *testing.T) {
	t.Helper()
	cfg := core.New()
	cfg.Profiles["prod"] = core.Profile{Name: "prod", Server: "https://server.example"}
	cfg.CurrentProfile = "prod"
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
}

func jsonBody(t *testing.T, s string) map[string]interface{} {
	t.Helper()
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not json: %q (%v)", s, err)
	}
	return m
}

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// withToken is the env most domain tests need: a profile exists and a token is injected.
func withToken() map[string]string {
	return map[string]string{credentialTokenEnv: "tok-1234567890"}
}
