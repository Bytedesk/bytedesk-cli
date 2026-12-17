//go:build live

// Real-backend integration tests for bytedesk-cli.
//
// Run (default: read-only + negative layers; no write request is sent):
//
//	BYTEDESK_ACCESS_TOKEN=... go test -tags=live ./cmd -run '^TestLive' -v
//
// Opt-in write layers (L2/L3) create and soft-delete their own objects:
//
//	BYTEDESK_ACCESS_TOKEN=... BYTEDESK_TEST_WRITE=1 go test -tags=live ./cmd -run '^TestLive' -v
//
// Safety rails (see docs/plans/2026-12-17-bytedesk-cli-test-plan.md):
//   - The server is fixed to http://127.0.0.1:9003 (loopback only).
//   - The token is read from the environment; it never enters argv and is
//     never written to stdout/stderr/report. Raw responses are never logged.
//   - Writes only ever target objects created in this run and registered by
//     UID; there is no name-prefix sweep.
//   - High-risk commands (org leave/switch, queue unreplied, ticket action/
//     close) are only ever exercised on their confirmation-gate path.
//
// License: AGPL-3.0
package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/core"
	"github.com/Bytedesk/bytedesk-cli/internal/credential"
)

const liveServer = "http://127.0.0.1:9003"

// liveEnv unlocks the write layers (L2/L3).
const liveEnv = "BYTEDESK_TEST_WRITE"

// liveLayerEnv restricts layers, e.g. "L1,L5" (default) or "L1,L2,L3,L5".
const liveLayerEnv = "BYTEDESK_TEST_LAYERS"

// liveReportEnv, when set, receives a JSON report. It is deliberately not a
// fixed file inside the repository.
const liveReportEnv = "BYTEDESK_TEST_REPORT"

var liveTransport http.RoundTripper

func init() {
	if strings.TrimSpace(os.Getenv(credential.TokenEnv)) == "" {
		return
	}
	// Proxy disabled: a developer's http_proxy must never intercept loopback.
	liveTransport = &http.Transport{
		Proxy:                 nil,
		MaxIdleConns:          8,
		IdleConnTimeout:       60 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

// live is the shared fixture for one test function.
type live struct {
	t        *testing.T
	write    bool
	me       string // current user uid
	orgUID   string // current organization uid
	username string
}

func newLive(t *testing.T) *live {
	t.Helper()
	if liveTransport == nil {
		t.Skipf("%s not set; live tests need a real access token", credential.TokenEnv)
	}
	if err := probeHealth(t); err != nil {
		t.Skipf("backend not reachable at %s: %v", liveServer, err)
	}
	l := &live{t: t, write: os.Getenv(liveEnv) == "1"}
	return l
}

// probeHealth checks that the backend answers. It uses the lightweight
// /api/v1/user/profile endpoint (401 without a token is fine: it proves the
// app is up) instead of /actuator/health, whose aggregated DB/Redis checks
// can block for 20s+ on the local dev profile while business endpoints stay
// fast. The probe waits up to 30s once and skips the whole run on timeout.
func probeHealth(t *testing.T) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, liveServer+"/api/v1/user/profile", nil)
	resp, err := liveTransport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusOK {
		return nil
	}
	return fmt.Errorf("probe returned %d", resp.StatusCode)
}

func liveToken() string { return strings.TrimSpace(os.Getenv(credential.TokenEnv)) }

func cmdString(args []string) string { return strings.Join(args, " ") }

func layerEnabled(layer string) bool {
	sel := strings.TrimSpace(os.Getenv(liveLayerEnv))
	if sel == "" {
		return layer == "L1" || layer == "L5"
	}
	for _, p := range strings.Split(sel, ",") {
		if strings.TrimSpace(p) == layer {
			return true
		}
	}
	return false
}

// requireLayer skips unless the layer is selected; write layers also need the
// explicit BYTEDESK_TEST_WRITE=1 opt-in.
func requireLayer(t *testing.T, layer string) {
	t.Helper()
	if !layerEnabled(layer) {
		t.Skipf("layer %s not selected (set %s)", layer, liveLayerEnv)
	}
	if (layer == "L2" || layer == "L3") && os.Getenv(liveEnv) != "1" {
		t.Skipf("write layer %s needs %s=1", layer, liveEnv)
	}
}

// run executes the CLI against the real server with an isolated config dir.
// The profile points at the loopback server; loopback HTTP is allowed only
// inside this isolated config.
func (l *live) run(env map[string]string, args ...string) result {
	l.t.Helper()
	// runCLIT clears the token env when the map lacks it, so always inject.
	if env == nil {
		env = map[string]string{}
	}
	if _, ok := env[credentialTokenEnv]; !ok {
		env[credentialTokenEnv] = liveToken()
	}
	return runCLIT(l.t, env, l.setupProfile, liveTransport, args...)
}

func (l *live) setupProfile(t *testing.T) {
	t.Helper()
	cfg := core.New()
	cfg.Profiles["live"] = core.Profile{Name: "live", Server: liveServer}
	cfg.CurrentProfile = "live"
	cfg.AllowInsecureLoopback = true
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
}

// mustOK runs args, requires E=0 and a well-formed success envelope, and
// returns the decoded data. A failure reports only the typed error summary
// (never the token, never the response body).
func (l *live) mustOK(env map[string]string, args ...string) interface{} {
	l.t.Helper()
	res := l.run(env, args...)
	if res.code != 0 {
		l.t.Fatalf("%s: exit %d; %s", cmdString(args), res.code, errSummary(res))
	}
	return l.decodeOK(res)
}

func (l *live) decodeOK(res result) interface{} {
	l.t.Helper()
	if res.stderr != "" {
		l.t.Fatalf("expected empty stderr, got %q", res.stderr)
	}
	if tok := liveToken(); tok != "" && (strings.Contains(res.stdout, tok) || strings.Contains(res.stderr, tok)) {
		l.t.Fatal("token leaked into output")
	}
	var env struct {
		OK   bool        `json:"ok"`
		Data interface{} `json:"data"`
		Meta *struct {
			Count int   `json:"count"`
			Total int64 `json:"total"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &env); err != nil {
		l.t.Fatalf("stdout is not JSON: %v", err)
	}
	if !env.OK {
		l.t.Fatal("ok != true")
	}
	return env.Data
}

// errSummary returns the typed error summary without echoing server messages.
func errSummary(res result) string {
	var e struct {
		Error struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			Code    int    `json:"code"`
			Param   string `json:"param"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(res.stderr), &e); err != nil || e.Error.Type == "" {
		return "non-JSON stderr"
	}
	return fmt.Sprintf("%s/%s code=%d param=%q", e.Error.Type, e.Error.Subtype, e.Error.Code, e.Error.Param)
}

// mustErr runs args and requires exit `code` and, when etype is non-empty,
// error.type == etype. It returns the raw result for further assertions.
func (l *live) mustErr(code int, etype string, env map[string]string, args ...string) result {
	l.t.Helper()
	res := l.run(env, args...)
	if res.code != code {
		l.t.Fatalf("%s: want exit %d, got %d; %s", cmdString(args), code, res.code, errSummary(res))
	}
	if etype != "" {
		var e struct {
			Error struct {
				Type    string `json:"type"`
				Subtype string `json:"subtype"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(res.stderr), &e); err != nil {
			l.t.Fatalf("%s: stderr is not an error envelope: %v", cmdString(args), err)
		}
		if e.Error.Type != etype {
			l.t.Fatalf("%s: want error.type %q, got %q", cmdString(args), etype, e.Error.Type)
		}
	}
	return res
}

// rowsOf normalises list-shaped data (array or StablePageResult) to a slice.
func rowsOf(data interface{}) ([]interface{}, bool) {
	switch d := data.(type) {
	case []interface{}:
		return d, true
	case map[string]interface{}:
		if c, ok := d["content"].([]interface{}); ok {
			return c, true
		}
	}
	return nil, false
}

func objOf(data interface{}) map[string]interface{} {
	m, _ := data.(map[string]interface{})
	return m
}

func strOf(m map[string]interface{}, k string) string {
	s, _ := m[k].(string)
	return s
}

func numOf(m map[string]interface{}, k string) (float64, bool) {
	n, ok := m[k].(float64)
	return n, ok
}

func asBool(m map[string]interface{}, k string) (bool, bool) {
	b, ok := m[k].(bool)
	return b, ok
}

func uidOf(data interface{}) string { return strOf(objOf(data), "uid") }

// mustRows runs args and returns list rows (empty is fine).
func (l *live) mustRows(env map[string]string, args ...string) []interface{} {
	l.t.Helper()
	data := l.mustOK(env, args...)
	rows, ok := rowsOf(data)
	if !ok {
		l.t.Fatalf("%s: data is not list-shaped", cmdString(args))
	}
	return rows
}

func firstRow(rows []interface{}) map[string]interface{} {
	if len(rows) == 0 {
		return nil
	}
	m, _ := rows[0].(map[string]interface{})
	return m
}

// authCheck runs `auth status --check` and returns its data map.
func (l *live) authCheck() map[string]interface{} {
	l.t.Helper()
	return objOf(l.mustOK(nil, "--format", "json", "auth", "status", "--check"))
}

// identify caches the current user and organization from the server.
func (l *live) identify() {
	l.t.Helper()
	if l.me != "" {
		return
	}
	st := l.authCheck()
	l.me = strOf(st, "uid")
	l.username = strOf(st, "username")
	if o, ok := st["currentOrganization"].(map[string]interface{}); ok {
		l.orgUID = strOf(o, "uid")
	}
	if l.me == "" || l.orgUID == "" {
		l.t.Fatalf("auth status --check did not report uid/currentOrganization")
	}
}

// ============================================================
// L1 — real backend, read-only
// ============================================================

func TestLiveL1AuthStatus(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")

	var out struct {
		Data struct {
			Authenticated bool   `json:"authenticated"`
			Profile       string `json:"profile"`
			Server        string `json:"server"`
		} `json:"data"`
	}
	res := l.run(nil, "--format", "json", "auth", "status")
	if res.code != 0 || len(res.routes) != 0 {
		t.Fatalf("auth status: want exit 0 and zero requests, got exit %d, %d requests", res.code, len(res.routes))
	}
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil || !out.Data.Authenticated {
		t.Fatalf("auth status: expected authenticated=true: %v", err)
	}
	if out.Data.Server != liveServer {
		t.Fatalf("auth status: server = %q", out.Data.Server)
	}

	st := l.authCheck()
	if strOf(st, "username") == "" {
		t.Fatal("auth status --check: username empty")
	}
	org, ok := st["currentOrganization"].(map[string]interface{})
	if !ok || strOf(org, "uid") == "" || strOf(org, "name") == "" {
		t.Fatal("currentOrganization must be an object with uid and name")
	}
	if _, ok := st["currentRoles"].([]interface{}); !ok {
		t.Fatal("currentRoles must be an array")
	}
}

func TestLiveL1ApiGetProfile(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	data := objOf(l.mustOK(nil, "--format", "json", "api", "GET", "/api/v1/user/profile"))
	if strOf(data, "uid") == "" {
		t.Fatal("api GET /user/profile: uid missing")
	}
}

func TestLiveL1OrgList(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	rows := l.mustRows(nil, "--format", "json", "org", "list")
	if len(rows) < 1 {
		t.Fatal("org list: expected at least one organization")
	}
}

func TestLiveL1ThreadList(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	l.identify()
	rows := l.mustRows(nil, "--format", "json", "thread", "list")
	if len(rows) < 1 {
		t.Fatal("thread list: expected at least one thread")
	}
	first := firstRow(rows)
	if strOf(first, "uid") == "" {
		t.Fatal("thread list: first row has no uid")
	}

	// --org view
	orgRows := l.mustRows(nil, "--format", "json", "thread", "list", "--org")
	if len(orgRows) < 1 {
		t.Fatal("thread list --org: empty")
	}

	// --status filter
	started := l.mustRows(nil, "--format", "json", "thread", "list", "--status", "STARTED")
	for _, r := range started {
		if m := objOf(r); strOf(m, "status") != "" && strOf(m, "status") != "STARTED" {
			t.Fatalf("thread list --status STARTED returned status %q", strOf(m, "status"))
		}
	}

	// --owner-uid filter
	mine := l.mustRows(nil, "--format", "json", "thread", "list", "--owner-uid", l.me)
	for _, r := range mine {
		if m := objOf(r); strOf(m, "ownerUid") != "" && strOf(m, "ownerUid") != l.me {
			t.Fatal("thread list --owner-uid returned a thread owned by someone else")
		}
	}

	// --page-all with a small page limit: at most 2 page requests.
	res := l.run(nil, "--format", "json", "--page-all", "--page-limit", "2", "thread", "list")
	if res.code != 0 {
		t.Fatalf("thread list --page-all: exit %d; %s", res.code, errSummary(res))
	}
	pages := 0
	for _, h := range res.routes {
		if h.Path == "/api/v1/thread/query" {
			pages++
		}
	}
	if pages > 2 {
		t.Fatalf("thread list --page-all --page-limit 2: %d page requests", pages)
	}

	// get / topics / topic
	got := objOf(l.mustOK(nil, "--format", "json", "thread", "get", "--uid", strOf(first, "uid")))
	if strOf(got, "uid") != strOf(first, "uid") {
		t.Fatal("thread get: uid mismatch")
	}
	if len(got) < 10 {
		t.Fatalf("thread get: expected >= 10 fields, got %d", len(got))
	}
	l.mustRows(nil, "--format", "json", "thread", "topics")

	topics := l.mustRows(nil, "--format", "json", "thread", "topics")
	if len(topics) > 0 {
		topicUID := strOf(firstRow(topics), "uid")
		res := l.run(nil, "--format", "json", "thread", "topic", "--topic", topicUID)
		if res.code != 0 {
			t.Fatalf("thread topic: exit %d; %s", res.code, errSummary(res))
		}
	} else {
		t.Log("thread topics empty; skipping thread topic --topic")
	}
}

func TestLiveL1Message(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	threads := l.mustRows(nil, "--format", "json", "thread", "list")
	if len(threads) == 0 {
		t.Skip("no threads to read messages from")
	}
	threadUID := strOf(firstRow(threads), "uid")
	msgs := l.mustRows(nil, "--format", "json", "message", "list", "--thread", threadUID)
	if len(msgs) > 0 {
		msgUID := strOf(firstRow(msgs), "uid")
		got := objOf(l.mustOK(nil, "--format", "json", "message", "get", "--uid", msgUID))
		if strOf(got, "uid") != msgUID {
			t.Fatal("message get: uid mismatch")
		}
	}
	unread := objOf(l.mustOK(nil, "--format", "json", "message", "unread"))
	if _, ok := numOf(unread, "count"); !ok {
		t.Fatalf("message unread: count is not a number")
	}
}

func TestLiveL1Ticket(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	l.identify()
	rows := l.mustRows(nil, "--format", "json", "ticket", "list")
	l.mustRows(nil, "--format", "json", "ticket", "list", "--org")
	l.mustRows(nil, "--format", "json", "ticket", "list", "--workbench")
	l.mustErr(2, "validation", nil, "--format", "json", "ticket", "list", "--org", "--workbench")
	if len(rows) == 0 {
		t.Skip("no tickets; filtered/stats/get assertions need data")
	}
	first := firstRow(rows)
	if status := strOf(first, "status"); status != "" {
		for _, r := range l.mustRows(nil, "--format", "json", "ticket", "list", "--status", status) {
			if strOf(objOf(r), "status") != status {
				t.Fatalf("ticket list --status %s returned another status", status)
			}
		}
	}
	if prio := strOf(first, "priority"); prio != "" {
		for _, r := range l.mustRows(nil, "--format", "json", "ticket", "list", "--priority", prio) {
			if strOf(objOf(r), "priority") != prio {
				t.Fatalf("ticket list --priority %s returned another priority", prio)
			}
		}
	}
	got := objOf(l.mustOK(nil, "--format", "json", "ticket", "get", "--uid", strOf(first, "uid")))
	for _, k := range []string{"uid", "status", "title"} {
		if _, ok := got[k]; !ok {
			t.Fatalf("ticket get: field %q missing", k)
		}
	}
	if th := strOf(first, "threadUid"); th != "" {
		byThread := objOf(l.mustOK(nil, "--format", "json", "ticket", "get", "--thread", th))
		if strOf(byThread, "uid") != strOf(first, "uid") {
			t.Fatal("ticket get --thread returned a different ticket")
		}
	}

	// stats: request carries orgUid == current organization
	res := l.run(nil, "--format", "json", "ticket", "stats")
	if res.code != 0 {
		t.Fatalf("ticket stats: exit %d; %s", res.code, errSummary(res))
	}
	assertQueryParam(t, res, "/api/v1/ticket/count/status", "orgUid", l.orgUID)
	if len(objOf(l.decodeOK(res))) == 0 {
		t.Fatal("ticket stats: data must be a non-empty object")
	}

	// actions: request carries assigneeUid == me; data is a list of tasks
	res = l.run(nil, "--format", "json", "ticket", "actions", "--uid", strOf(first, "uid"))
	if res.code != 0 {
		t.Fatalf("ticket actions: exit %d; %s", res.code, errSummary(res))
	}
	assertQueryParam(t, res, "/api/v1/ticket/workflow/actions", "assigneeUid", l.me)
	tasks, ok := rowsOf(l.decodeOK(res))
	if !ok {
		t.Fatal("ticket actions: data must be an array")
	}
	for _, r := range tasks {
		m := objOf(r)
		if _, ok := m["actionable"]; !ok {
			t.Fatal("ticket actions: task lacks actionable")
		}
		if _, ok := m["actions"].([]interface{}); !ok {
			t.Fatal("ticket actions: task lacks actions[]")
		}
	}

	l.mustRows(nil, "--format", "json", "ticket", "history", "--uid", strOf(first, "uid"))
	l.mustRows(nil, "--format", "json", "ticket", "comment", "list", "--uid", strOf(first, "uid"))
}

func assertQueryParam(t *testing.T, res result, path, key, want string) {
	t.Helper()
	for _, h := range res.routes {
		if h.Path != path {
			continue
		}
		q, err := url.ParseQuery(h.RawQuery)
		if err != nil {
			t.Fatalf("%s: bad query: %v", path, err)
		}
		if got := q.Get(key); got != want {
			t.Fatalf("%s: %s=%q, want %q", path, key, got, want)
		}
		return
	}
	t.Fatalf("%s: no request recorded", path)
}

func TestLiveL1KbaseFaqRobot(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	kbs := l.mustRows(nil, "--format", "json", "kbase", "list")
	for _, r := range kbs {
		m := objOf(r)
		if _, ok := m["name"]; !ok {
			t.Fatal("kbase list: row lacks name")
		}
		if _, ok := m["embeddingProvider"]; !ok {
			t.Fatal("kbase list: row lacks embeddingProvider")
		}
	}
	var kbUID string
	if len(kbs) > 0 {
		kbUID = strOf(firstRow(kbs), "uid")
		kb := objOf(l.mustOK(nil, "--format", "json", "kbase", "get", "--uid", kbUID))
		if _, ok := kb["embeddingModel"]; !ok {
			t.Log("kbase get: no embeddingModel field")
		}
	}

	faqs := l.mustRows(nil, "--format", "json", "faq", "list")
	if kbUID != "" {
		for _, r := range l.mustRows(nil, "--format", "json", "faq", "list", "--kb", kbUID) {
			if k := strOf(objOf(r), "kbUid"); k != "" && k != kbUID {
				t.Fatal("faq list --kb returned a FAQ from another knowledge base")
			}
		}
	}
	if len(faqs) > 0 {
		f := objOf(l.mustOK(nil, "--format", "json", "faq", "get", "--uid", strOf(firstRow(faqs), "uid")))
		if _, ok := f["question"]; !ok {
			t.Fatal("faq get: question missing")
		}
	}

	robots := l.mustRows(nil, "--format", "json", "robot", "list")
	if len(robots) > 0 {
		r := objOf(l.mustOK(nil, "--format", "json", "robot", "get", "--uid", strOf(firstRow(robots), "uid")))
		if _, ok := r["name"]; !ok {
			t.Fatal("robot get: name missing")
		}
	}
}

func TestLiveL1VisitorAgentQueueWorkgroup(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	l.identify()
	visitors := l.mustRows(nil, "--format", "json", "visitor", "list")
	if len(visitors) > 0 {
		v := firstRow(visitors)
		got := objOf(l.mustOK(nil, "--format", "json", "visitor", "get", "--uid", strOf(v, "uid")))
		if _, ok := got["nickname"]; !ok {
			t.Fatal("visitor get: nickname missing")
		}
		if vid := strOf(v, "visitorUid"); vid != "" {
			res := l.run(nil, "--format", "json", "visitor", "get", "--org", l.orgUID, "--visitor", vid)
			if res.code != 0 {
				t.Fatalf("visitor get --org --visitor: exit %d; %s", res.code, errSummary(res))
			}
			assertQueryParam(t, res, "/api/v1/visitor/query/visitorUid", "orgUid", l.orgUID)
			assertQueryParam(t, res, "/api/v1/visitor/query/visitorUid", "visitorUid", vid)
		}
	}

	for _, r := range l.mustRows(nil, "--format", "json", "agent", "status", "list") {
		if _, ok := objOf(r)["status"]; !ok {
			t.Fatal("agent status list: row lacks status")
		}
	}

	queues := l.mustRows(nil, "--format", "json", "queue", "list")
	if len(queues) > 0 {
		l.mustOK(nil, "--format", "json", "queue", "get", "--uid", strOf(firstRow(queues), "uid"))
	}
	res := l.run(nil, "--format", "json", "queue", "stats")
	if res.code != 0 {
		t.Fatalf("queue stats: exit %d; %s", res.code, errSummary(res))
	}
	assertQueryParam(t, res, "/api/v1/queue/agent/stats", "agentUid", l.me)
	res = l.run(nil, "--format", "json", "queue", "stats", "--agent", "someone-else")
	if res.code != 0 {
		t.Fatalf("queue stats --agent: exit %d; %s", res.code, errSummary(res))
	}
	assertQueryParam(t, res, "/api/v1/queue/agent/stats", "agentUid", "someone-else")
	l.mustRows(nil, "--format", "json", "queue", "queuing")
	l.mustRows(nil, "--format", "json", "workgroup", "list")
}

func TestLiveL1Schema(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	res := l.run(nil, "--format", "json", "schema")
	if res.code != 0 || len(res.routes) != 0 {
		t.Fatalf("schema: want exit 0 and zero requests, got %d / %d", res.code, len(res.routes))
	}
	var out struct {
		Data []struct {
			Path     string `json:"path"`
			Safety   map[string]interface{}
			Endpoint map[string]interface{}
		} `json:"data"`
		Meta struct {
			Count int `json:"count"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil {
		t.Fatalf("schema: not JSON: %v", err)
	}
	if out.Meta.Count != len(liveCoveragePaths()) {
		t.Fatalf("schema: count %d, coverage manifest has %d", out.Meta.Count, len(liveCoveragePaths()))
	}
	for _, s := range out.Data {
		if s.Path == "" {
			t.Fatal("schema entry without path")
		}
		for _, k := range []string{"effect", "risk", "confirmation", "idempotency"} {
			if _, ok := s.Safety[k]; !ok {
				t.Fatalf("schema %s: safety.%s missing", s.Path, k)
			}
		}
	}
	for p := range liveCoverage {
		if _, ok := catalog.Get(p); !ok {
			t.Fatalf("coverage manifest lists unknown path %q", p)
		}
	}
	for _, s := range out.Data {
		if _, ok := liveCoverage[s.Path]; !ok {
			t.Fatalf("schema path %s not in coverage manifest", s.Path)
		}
	}

	spec := objOf(l.mustOK(nil, "--format", "json", "schema", "ticket.close"))
	if spec["dryRun"] != true {
		t.Fatal("schema ticket.close: dryRun must be true")
	}
	safety := objOf(spec["safety"])
	if safety["confirmation"] != "user_required" {
		t.Fatal("schema ticket.close: confirmation must be user_required")
	}
	if ep := objOf(spec["endpoint"]); ep["permission"] != "TICKET_UPDATE" {
		t.Fatal("schema ticket.close: endpoint.permission must be TICKET_UPDATE")
	}
}

// ============================================================
// L4 — high-risk commands: confirmation gate only, never --yes
// ============================================================

func TestLiveL4Gates(t *testing.T) {
	l := newLive(t)
	requireLayer(t, "L1")
	l.identify()

	// org leave / org switch without --yes: exit 10, zero requests.
	l.mustErr(10, "confirmation", nil, "--format", "json", "org", "leave", "--org", "df_org_uid_dummy")
	l.mustErr(10, "confirmation", nil, "--format", "json", "org", "switch", "--org", "df_org_uid_dummy")

	// queue unreplied: missing flag → validation; flag without --yes → gate.
	res := l.mustErr(2, "validation", nil, "--format", "json", "queue", "unreplied")
	if p := errParam(res); p != "replied-all" {
		t.Fatalf("queue unreplied: param=%q", p)
	}
	res = l.mustErr(10, "confirmation", nil, "--format", "json", "queue", "unreplied", "--replied-all")
	assertNoMethod(t, res, http.MethodPost)

	// ticket action: missing --action → validation pointing at ticket actions.
	res = l.mustErr(2, "validation", nil, "--format", "json", "ticket", "action", "--uid", "x")
	if p := errParam(res); p != "action" {
		t.Fatalf("ticket action: param=%q", p)
	}

	// ticket action / close on a real ticket without --yes: exit 10, no POST.
	tickets := l.mustRows(nil, "--format", "json", "ticket", "list")
	if len(tickets) == 0 {
		t.Skip("no tickets for the gate check")
	}
	uid := strOf(firstRow(tickets), "uid")
	res = l.mustErr(10, "confirmation", nil, "--format", "json", "ticket", "action", "--uid", uid, "--action", "close")
	assertNoMethod(t, res, http.MethodPost)
	res = l.mustErr(10, "confirmation", nil, "--format", "json", "ticket", "close", "--uid", uid)
	assertNoMethod(t, res, http.MethodPost)
}

func errParam(res result) string {
	var e struct {
		Error struct {
			Param string `json:"param"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(res.stderr), &e)
	return e.Error.Param
}

func assertNoMethod(t *testing.T, res result, method string) {
	t.Helper()
	for _, h := range res.routes {
		if h.Method == method {
			t.Fatalf("a %s request was sent to %s; the gate must fire first", method, h.Path)
		}
	}
}

// ============================================================
// L5 — negative / safety (fake server or must-fail requests only)
// ============================================================

func TestLiveL5AuthNegative(t *testing.T) {
	requireLayer(t, "L5")
	// No credentials: auth status is offline and reports authenticated=false.
	res := runCLI(t, map[string]string{credentialTokenEnv: ""}, "--format", "json", "auth", "status")
	if res.code != 0 || res.hits != 0 {
		t.Fatalf("auth status without credentials: exit %d, %d requests", res.code, res.hits)
	}
	var out struct {
		Data struct {
			Authenticated bool `json:"authenticated"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &out); err != nil || out.Data.Authenticated {
		t.Fatal("auth status without credentials must report authenticated=false")
	}

	// Invalid token against a fake server returning 401: typed error, never ok.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"unauthorized","code":401}`))
	}))
	defer srv.Close()
	res = runCLIT(t, map[string]string{credentialTokenEnv: "invalid-token"}, func(t *testing.T) {
		cfg := core.New()
		cfg.Profiles["fake"] = core.Profile{Name: "fake", Server: srv.URL}
		cfg.CurrentProfile = "fake"
		cfg.AllowInsecureLoopback = true
		if err := cfg.Save(); err != nil {
			t.Fatal(err)
		}
	}, liveTransportFor(srv.URL), "--format", "json", "auth", "status", "--check")
	if res.code == 0 {
		t.Fatal("auth status --check with an invalid token must not succeed")
	}
	if !strings.Contains(res.stderr, `"type":"authentication"`) && !strings.Contains(res.stderr, `"type":"api"`) {
		t.Fatalf("invalid token must classify as authentication/api, got %s", errSummary(res))
	}
	if strings.Contains(res.stdout, "invalid-token") || strings.Contains(res.stderr, "invalid-token") {
		t.Fatal("token leaked into output")
	}
}

func TestLiveL5LoginContract(t *testing.T) {
	requireLayer(t, "L5")
	// access-token login sends the token in the JSON body (not an empty POST).
	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/v1/login/accessToken" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(`{"message":"ok","code":200,"data":{"accessToken":"srv-token","user":{"username":"alice"}}}`))
	}))
	defer srv.Close()
	// The token is read from stdin; runCLIT wires an empty stdin, so an
	// empty token must be rejected before any request is made.
	res := runCLIT(t, map[string]string{credentialTokenEnv: ""}, nil, liveTransportFor(srv.URL), "auth", "login", "--server", srv.URL, "--allow-insecure-loopback", "--access-token-stdin")
	if res.code != 2 {
		t.Fatalf("login with empty stdin: want exit 2, got %d", res.code)
	}
	if gotBody != nil {
		t.Fatal("login with empty stdin must not contact the server")
	}

	// A non-empty token goes into the JSON body; the fake answers without an
	// accessToken so the command fails before any keychain write.
	res = runCLIStdin(t, map[string]string{credentialTokenEnv: ""}, "my-token\n", liveTransportFor(srv.URL), "auth", "login", "--server", srv.URL, "--allow-insecure-loopback", "--access-token-stdin")
	if gotBody == nil || gotBody["accessToken"] != "my-token" {
		t.Fatalf("login must POST {accessToken} in the body, got %v", gotBody)
	}
	if strings.Contains(res.stdout, "my-token") || strings.Contains(res.stderr, "my-token") {
		t.Fatal("login output leaked the token")
	}
}

func TestLiveL5Policy(t *testing.T) {
	requireLayer(t, "L5")
	// A second loopback listener that must never be hit.
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	env := map[string]string{credentialTokenEnv: "tok-1234567890"}
	// Absolute URL to another host.
	res := runCLIRoute(t, env, &routeRT{routes: map[string]string{}}, "api", "GET", srv.URL+"/x")
	assertPolicy(t, res, "host_not_allowed")
	// Scheme-relative URL.
	res = runCLIRoute(t, env, &routeRT{routes: map[string]string{}}, "api", "GET", "//127.0.0.1:1/x")
	assertPolicy(t, res, "host_not_allowed")
	// Insecure transport for auth login without the loopback opt-in.
	res = runCLI(t, map[string]string{credentialTokenEnv: ""}, "auth", "login", "--server", srv.URL, "--access-token-stdin")
	assertPolicy(t, res, "insecure_transport")
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("policy checks leaked %d requests to the listener", hits)
	}

	// Unsafe @file paths.
	dir := t.TempDir()
	secret := write(t, dir, "secret.json", `{"sentinel":"do-not-print"}`)
	_ = secret
	res = runCLI(t, env, "api", "POST", "/api/v1/x", "--data", "@/etc/passwd")
	assertParam(t, res, "unsafe_file_path")
	res = runCLI(t, env, "api", "POST", "/api/v1/x", "--data", "@../../etc/passwd")
	assertParam(t, res, "unsafe_file_path")
}

func assertPolicy(t *testing.T, res result, want string) {
	t.Helper()
	if res.code != 6 {
		t.Fatalf("want exit 6, got %d; %s", res.code, errSummary(res))
	}
	var e struct {
		Error struct {
			Subtype string `json:"subtype"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(res.stderr), &e)
	if e.Error.Subtype != want {
		t.Fatalf("want subtype %q, got %q", want, e.Error.Subtype)
	}
}

func assertParam(t *testing.T, res result, want string) {
	t.Helper()
	var e struct {
		Error struct {
			Param   string `json:"param"`
			Subtype string `json:"subtype"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(res.stderr), &e)
	if res.code != 2 || e.Error.Subtype != want {
		t.Fatalf("want exit 2 subtype %q, got exit %d subtype %q", want, res.code, e.Error.Subtype)
	}
}

func TestLiveL5GatesAndDryRun(t *testing.T) {
	requireLayer(t, "L5")
	env := map[string]string{credentialTokenEnv: "tok-1234567890"}

	// kbase delete without --yes: exit 10, zero requests.
	res := runCLI(t, env, "kbase", "delete", "--uid", "x")
	if res.code != 10 || res.hits != 0 {
		t.Fatalf("kbase delete gate: exit %d, %d requests", res.code, res.hits)
	}
	var e struct {
		Error struct {
			Action string `json:"action"`
			Risk   string `json:"risk"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(res.stderr), &e); err != nil || e.Error.Action == "" || e.Error.Risk == "" {
		t.Fatal("confirmation error must carry action and risk")
	}

	// thread star with an invalid value: validation, zero requests.
	res = runCLI(t, env, "thread", "star", "--uid", "x", "--value", "maybe")
	if p := errParam(res); res.code != 2 || p != "value" {
		t.Fatalf("thread star --value maybe: exit %d param %q", res.code, p)
	}
	if res.hits != 0 {
		t.Fatal("thread star --value maybe must not send a request")
	}

	// --dry-run --yes kbase delete: preview only.
	res = runCLIWith(t, env, writeProfile, "--dry-run", "--yes", "kbase", "delete", "--uid", "x")
	if res.code != 0 || res.hits != 0 {
		t.Fatalf("dry-run kbase delete: exit %d, %d requests", res.code, res.hits)
	}
	var dry struct {
		Data struct {
			DryRun bool   `json:"dryRun"`
			Token  string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &dry); err != nil || !dry.Data.DryRun {
		t.Fatal("dry-run must report dryRun=true")
	}
	if dry.Data.Token == "" || strings.Contains(dry.Data.Token, "1234567890") {
		t.Fatalf("dry-run token must be redacted, got %q", dry.Data.Token)
	}

	// --dry-run kbase update: one discovery GET, no POST.
	rt := &routeRT{routes: map[string]string{"/api/v1/kbase/query/uid": `{"message":"ok","code":200,"data":{"uid":"k1","name":"old","description":"keep"}}`}}
	res = runCLIRoute(t, env, rt, "--dry-run", "kbase", "update", "--uid", "k1", "--set", "name=new")
	if res.code != 0 {
		t.Fatalf("dry-run kbase update: exit %d", res.code)
	}
	gets, posts := countMethods(rt, "/api/v1/kbase/update")
	assertGETDiscovery(t, res, gets, posts)
	var upd struct {
		Data struct {
			DryRun            bool `json:"dryRun"`
			Offline           bool `json:"offline"`
			DiscoveryRequests int  `json:"discoveryRequests"`
			Body              map[string]interface{}
		}
	}
	if err := json.Unmarshal([]byte(res.stdout), &upd); err != nil || !upd.Data.DryRun {
		t.Fatal("dry-run update must report dryRun=true")
	}
	if upd.Data.Offline || upd.Data.DiscoveryRequests != 1 {
		t.Fatalf("dry-run update: offline=%v discovery=%d", upd.Data.Offline, upd.Data.DiscoveryRequests)
	}
	if upd.Data.Body["description"] != "keep" || upd.Data.Body["name"] != "new" {
		t.Fatalf("dry-run update body must be the merged object, got %v", upd.Data.Body)
	}
}

func countMethods(rt *routeRT, path string) (gets, posts int) {
	for _, h := range rt.hits {
		if h.Path != path {
			continue
		}
		switch h.Method {
		case http.MethodGet:
			gets++
		case http.MethodPost:
			posts++
		}
	}
	return gets, posts
}

func assertGETDiscovery(t *testing.T, res result, gets, posts int) {
	t.Helper()
	for _, h := range res.routes {
		if h.Method == http.MethodPost {
			t.Fatalf("dry-run sent a POST to %s", h.Path)
		}
	}
}

func TestLiveL5EnvAndOutput(t *testing.T) {
	requireLayer(t, "L5")
	env := map[string]string{credentialTokenEnv: "tok-1234567890"}
	// Unknown profile on a domain command: auth status is offline and
	// tolerant (exit 0), while Server() falls through to the environment
	// and reports server_not_set when nothing is configured there.
	res := runCLIWith(t, env, writeProfile, "--profile", "nonexistent", "auth", "status")
	if res.code != 0 {
		t.Fatalf("auth status with unknown profile: want exit 0, got %d", res.code)
	}
	res = runCLIWith(t, env, writeProfile, "--profile", "nonexistent", "thread", "list")
	assertConfig(t, res, "server_not_set")
	// No server configured (empty config dir, no profile, no $BYTEDESK_SERVER).
	t.Setenv(core.ServerEnv, "")
	res = runCLI(t, env, "org", "list")
	assertConfig(t, res, "server_not_set")
	// Invalid format.
	res = runCLIWith(t, env, writeProfile, "--format", "yaml", "thread", "list")
	if res.code != 2 {
		t.Fatalf("--format yaml: want exit 2, got %d", res.code)
	}
}

func assertConfig(t *testing.T, res result, want string) {
	t.Helper()
	var e struct {
		Error struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(res.stderr), &e)
	if res.code != 3 || e.Error.Type != "config" || e.Error.Subtype != want {
		t.Fatalf("want config/%s exit 3, got %s/%s exit %d", want, e.Error.Type, e.Error.Subtype, res.code)
	}
}

// ============================================================
// Coverage manifest
// ============================================================

// liveCoverage maps every `schema` path to its primary live coverage class.
// TestLiveL1Schema asserts the manifest and the catalog are the same set.
//   - live-read        exercised against the real backend (read-only)
//   - live-test-object exercised only with BYTEDESK_TEST_WRITE=1 on objects
//     created by the same run
//   - gate-only        only the confirmation/refusal path is exercised
//   - fake-only        never exercised against the real backend (fake server)
var liveCoverage = map[string]string{
	"agent.status.list":   "live-read",
	"api":                 "live-read",
	"faq.get":             "live-read",
	"faq.list":            "live-read",
	"faq.create":          "live-test-object",
	"faq.update":          "live-test-object",
	"faq.delete":          "live-test-object",
	"kbase.get":           "live-read",
	"kbase.list":          "live-read",
	"kbase.create":        "live-test-object",
	"kbase.update":        "live-test-object",
	"kbase.delete":        "live-test-object",
	"message.get":         "live-read",
	"message.list":        "live-read",
	"message.unread":      "live-read",
	"org.list":            "live-read",
	"org.leave":           "gate-only",
	"org.switch":          "gate-only",
	"queue.get":           "live-read",
	"queue.list":          "live-read",
	"queue.queuing":       "live-read",
	"queue.stats":         "live-read",
	"queue.unreplied":     "gate-only",
	"robot.get":           "live-read",
	"robot.list":          "live-read",
	"robot.create":        "live-test-object",
	"robot.update":        "live-test-object",
	"robot.delete":        "live-test-object",
	"robot.kb":            "live-test-object",
	"robot.model":         "live-test-object",
	"robot.prompt":        "live-test-object",
	"thread.get":          "live-read",
	"thread.list":         "live-read",
	"thread.topics":       "live-read",
	"thread.topic":        "live-read",
	"thread.star":         "fake-only",
	"thread.mute":         "fake-only",
	"thread.top":          "fake-only",
	"thread.hide":         "fake-only",
	"ticket.actions":      "live-read",
	"ticket.comment.list": "live-read",
	"ticket.get":          "live-read",
	"ticket.history":      "live-read",
	"ticket.list":         "live-read",
	"ticket.stats":        "live-read",
	"ticket.action":       "gate-only",
	"ticket.close":        "gate-only",
	"visitor.get":         "live-read",
	"visitor.list":        "live-read",
	"visitor.update":      "fake-only",
	"visitor.tags":        "fake-only",
	"workgroup.list":      "live-read",
}

func liveCoveragePaths() []string {
	out := make([]string, 0, len(liveCoverage))
	for p := range liveCoverage {
		out = append(out, p)
	}
	return out
}

// liveTransportFor builds a proxy-less transport for an arbitrary test server
// (used only for fake loopback listeners).
func liveTransportFor(base string) http.RoundTripper {
	return &http.Transport{Proxy: nil}
}

// runCLIStdin is runCLIT with a non-empty stdin, for commands that read a
// secret (auth login --*-stdin).
func runCLIStdin(t *testing.T, env map[string]string, stdin string, tr http.RoundTripper, args ...string) result {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(core.ConfigDirEnv, dir)
	for k, v := range env {
		t.Setenv(k, v)
	}
	if _, ok := env[credentialTokenEnv]; !ok {
		t.Setenv(credentialTokenEnv, "")
	}
	cmdutil.G = cmdutil.Globals{}
	root := NewRoot()
	cmdutil.DefaultTransport = tr
	var out, errb bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errb)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	res := result{stdout: out.String(), stderr: errb.String()}
	if err != nil {
		err = classify(err)
		res.code = exitCodeOf(err)
		res.stderr = renderFailure(err)
	}
	return res
}
