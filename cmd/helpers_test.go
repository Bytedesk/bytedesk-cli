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
}

func runCLI(t *testing.T, env map[string]string, args ...string) result {
	t.Helper()
	return runCLIWith(t, env, nil, args...)
}

// runCLIWith is runCLI plus a setup hook that runs after the isolated config
// dir exists, so a test can seed a profile before the command executes.
func runCLIWith(t *testing.T, env map[string]string, setup func(*testing.T), args ...string) result {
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
	cmdutil.G = cmdutil.Globals{}
	root := NewRoot()
	// Inject the transport into every factory a command creates.
	cmdutil.DefaultTransport = rt

	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(args)

	err := root.ExecuteContext(context.Background())
	res := result{stdout: out.String(), stderr: errb.String(), hits: atomic.LoadInt32(&rt.hits)}
	if rt.last != nil {
		res.lastRequest = rt.last
	}
	if err != nil {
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
	body := `{"message":"ok","code":200,"data":{"uid":"fake","username":"alice","currentOrganization":"org-1"}}`
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

const credentialTokenEnv = "BYTEDESK_ACCESS_TOKEN"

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
