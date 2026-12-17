// License: AGPL-3.0
package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bytedesk/bytedesk-cli/internal/output"
)

func exitCodeOf(err error) int { return output.ExitCodeOf(err) }

func renderFailure(err error) string {
	var b bytes.Buffer
	output.Failure(&b, err)
	return b.String()
}

// P0 acceptance 1: no credentials → exit 0, ok:true, authenticated:false, no network.
func TestAuthStatusWithoutCredentialsIsOfflineOK(t *testing.T) {
	res := runCLI(t, nil, "auth", "status")
	if res.code != 0 {
		t.Fatalf("exit %d stderr %s", res.code, res.stderr)
	}
	m := jsonBody(t, res.stdout)
	if m["ok"] != true {
		t.Fatalf("ok != true: %s", res.stdout)
	}
	data := m["data"].(map[string]interface{})
	if data["authenticated"] != false {
		t.Errorf("authenticated = %v", data["authenticated"])
	}
	if res.hits != 0 {
		t.Errorf("network was touched %d times", res.hits)
	}
	if strings.Contains(res.stdout, "token") && strings.Contains(res.stdout, "tok") {
		t.Error("token leaked")
	}
}

// P0 acceptance 1 (variant): with a profile but no secret, still offline and false.
func TestAuthStatusWithProfileNoSecret(t *testing.T) {
	res := runCLIWith(t, nil, writeProfile, "auth", "status")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["authenticated"] != false {
		t.Errorf("authenticated = %v", data["authenticated"])
	}
	if data["profile"] != "prod" {
		t.Errorf("profile = %v", data["profile"])
	}
	if res.hits != 0 {
		t.Error("status without --check must not hit the network")
	}
}

// P0 acceptance 5: --check verifies against the server and never prints the token.
func TestAuthStatusCheckVerifiesAndNeverPrintsToken(t *testing.T) {
	res := runCLIWith(t, map[string]string{credentialTokenEnv: "super-secret-token-value"}, writeProfile, "auth", "status", "--check")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if strings.Contains(res.stdout+res.stderr, "super-secret") {
		t.Error("token leaked to output")
	}
	if res.hits != 1 {
		t.Errorf("expected 1 request, got %d", res.hits)
	}
	if res.lastRequest.Header.Get("Authorization") != "Bearer super-secret-token-value" {
		t.Errorf("bearer header wrong: %q", res.lastRequest.Header.Get("Authorization"))
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["authenticated"] != true || data["username"] != "alice" {
		t.Errorf("data = %v", data)
	}
	org := data["currentOrganization"].(map[string]interface{})
	if org["uid"] != "df_org_uid" || org["name"] != "Default Org" {
		t.Errorf("currentOrganization must be the server's object, got %v", data["currentOrganization"])
	}
	if data["currentRoles"].([]interface{})[0] != "super" {
		t.Errorf("currentRoles = %v", data["currentRoles"])
	}
}

// P0 acceptance 5: config list never exposes a secret even when one is injected.
func TestConfigListNeverExposesSecret(t *testing.T) {
	res := runCLIWith(t, map[string]string{credentialTokenEnv: "super-secret-token-value"}, writeProfile, "config", "list")
	if strings.Contains(res.stdout, "super-secret") {
		t.Error("secret leaked via config list")
	}
	m := jsonBody(t, res.stdout)
	if _, has := m["data"].(map[string]interface{})["token"]; has {
		t.Error("config list exposes a token field")
	}
}

func TestConfigSetRejectsSensitiveKeys(t *testing.T) {
	res := runCLI(t, nil, "config", "set", "token", "abc")
	if res.code != 2 {
		t.Fatalf("exit %d want 2: %s", res.code, res.stderr)
	}
	if !strings.Contains(res.stderr, "unknown or sensitive key") {
		t.Errorf("stderr %s", res.stderr)
	}
}

// P0 acceptance 3: user_required command without --yes → exit 10 with action/risk.
func TestOrgSwitchGateWithoutYes(t *testing.T) {
	res := runCLIWith(t, map[string]string{credentialTokenEnv: "tok-123456789"}, writeProfile, "org", "switch", "--org", "org-42")
	if res.code != 10 {
		t.Fatalf("exit %d want 10: %s", res.code, res.stderr)
	}
	m := jsonBody(t, res.stderr)
	e := m["error"].(map[string]interface{})
	if e["type"] != "confirmation" || e["risk"] != "medium" || e["action"] != "org switch org-42" {
		t.Errorf("envelope = %v", e)
	}
	if res.hits != 0 {
		t.Error("gated command must not hit the network")
	}
}

// P0 acceptance 3: with --yes the same command proceeds.
func TestOrgSwitchWithYesProceeds(t *testing.T) {
	res := runCLIWith(t, map[string]string{credentialTokenEnv: "tok-123456789"}, writeProfile, "--yes", "org", "switch", "--org", "org-42")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if res.hits == 0 {
		t.Error("expected the switch to be sent")
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["requested"] != "org-42" {
		t.Errorf("data = %v", data)
	}
	// The command re-reads the profile to echo the server-reported org object.
	if org, ok := data["currentOrganization"].(map[string]interface{}); !ok || org["uid"] != "df_org_uid" {
		t.Errorf("currentOrganization not echoed from server: %v", data["currentOrganization"])
	}
}

// P0 acceptance 4: --dry-run sends nothing and shows server, masked token, method, path, body.
func TestDryRunSendsNothingAndMasksToken(t *testing.T) {
	res := runCLIWith(t, map[string]string{credentialTokenEnv: "abcdefghijklmnop"}, writeProfile, "--dry-run", "--yes", "org", "switch", "--org", "org-42")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if res.hits != 0 {
		t.Errorf("dry-run hit the network %d times", res.hits)
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["dryRun"] != true || data["server"] != "https://server.example" ||
		data["method"] != "POST" || data["path"] != "/api/v1/user/switch/organization" {
		t.Errorf("preview = %v", data)
	}
	if tok, _ := data["token"].(string); tok != "abcd…mnop" {
		t.Errorf("token not masked: %q", data["token"])
	}
	if strings.Contains(res.stdout, "abcdefghijklmnop") {
		t.Error("full token leaked in dry-run")
	}
	if data["body"].(map[string]interface{})["orgUid"] != "org-42" {
		t.Errorf("body = %v", data["body"])
	}
}

// Dry-run with no server must fail loudly rather than print a hostless preview.
func TestDryRunWithoutServerFails(t *testing.T) {
	res := runCLI(t, nil, "--dry-run", "--yes", "org", "switch", "--org", "x")
	if res.code != 3 {
		t.Fatalf("exit %d want 3: %s", res.code, res.stderr)
	}
}

// P0 acceptance 7: Raw API rejects absolute/scheme-relative URLs and never sends.
func TestRawAPIRejectsOffServerTargets(t *testing.T) {
	for _, target := range []string{"https://evil.example/x", "//evil.example/x"} {
		res := runCLIWith(t, map[string]string{credentialTokenEnv: "tok"}, writeProfile, "api", "GET", target)
		if res.code != 6 {
			t.Errorf("%q: exit %d want 6: %s", target, res.code, res.stderr)
		}
		if res.hits != 0 {
			t.Errorf("%q: request sent to %s", target, res.lastRequest.URL)
		}
	}
}

// P0 acceptance 7: non-GET Raw API is gated until --yes.
func TestRawAPIWriteIsGated(t *testing.T) {
	res := runCLIWith(t, map[string]string{credentialTokenEnv: "tok"}, writeProfile, "api", "POST", "/api/v1/ticket/create", "--data", `{"title":"x"}`)
	if res.code != 10 || res.hits != 0 {
		t.Fatalf("exit %d hits %d: %s", res.code, res.hits, res.stderr)
	}
	res2 := runCLIWith(t, map[string]string{credentialTokenEnv: "tok"}, writeProfile, "--yes", "api", "POST", "/api/v1/ticket/create", "--data", `{"title":"x"}`)
	if res2.code != 0 || res2.hits != 1 {
		t.Fatalf("with --yes: exit %d hits %d: %s", res2.code, res2.hits, res2.stderr)
	}
	var body map[string]string
	_ = json.NewDecoder(res2.lastRequest.Body).Decode(&body)
	if body["title"] != "x" {
		t.Errorf("body = %v", body)
	}
}

// P0 acceptance 7: GET Raw API passes through and --params becomes the query string.
func TestRawAPIGetWithParams(t *testing.T) {
	res := runCLIWith(t, map[string]string{credentialTokenEnv: "tok"}, writeProfile, "api", "GET", "/api/v1/thread/query", "--params", `{"pageNumber":0,"pageSize":10}`)
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if res.lastRequest.URL.Path != "/api/v1/thread/query" {
		t.Errorf("path %s", res.lastRequest.URL.Path)
	}
	if res.lastRequest.URL.Query().Get("pageNumber") != "0" || res.lastRequest.URL.Query().Get("pageSize") != "10" {
		t.Errorf("query %s", res.lastRequest.URL.RawQuery)
	}
}

func TestRawAPIDataAtFileRelativeOnly(t *testing.T) {
	dir := t.TempDir()
	// Files are resolved relative to cwd; chdir into the temp dir for this test.
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "ticket.json", `{"title":"from file"}`)

	res := runCLIWith(t, map[string]string{credentialTokenEnv: "tok"}, writeProfile, "--yes", "api", "POST", "/api/v1/ticket/create", "--data", "@ticket.json")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	var body map[string]string
	_ = json.NewDecoder(res.lastRequest.Body).Decode(&body)
	if body["title"] != "from file" {
		t.Errorf("body = %v", body)
	}

	res2 := runCLIWith(t, map[string]string{credentialTokenEnv: "tok"}, writeProfile, "--yes", "api", "POST", "/api/v1/ticket/create", "--data", "@/etc/passwd")
	if res2.code != 2 {
		t.Errorf("absolute path: exit %d want 2", res2.code)
	}
	res3 := runCLIWith(t, map[string]string{credentialTokenEnv: "tok"}, writeProfile, "--yes", "api", "POST", "/api/v1/ticket/create", "--data", "@../../etc/passwd")
	if res3.code != 2 {
		t.Errorf("parent path: exit %d want 2", res3.code)
	}
}

// P0 acceptance 6: schema never touches the network and lists every command.
func TestSchemaIsOfflineAndComplete(t *testing.T) {
	res := runCLI(t, nil, "schema")
	if res.code != 0 || res.hits != 0 {
		t.Fatalf("exit %d hits %d: %s", res.code, res.hits, res.stderr)
	}
	m := jsonBody(t, res.stdout)
	if m["ok"] != true {
		t.Fatal("ok != true")
	}
	var paths []string
	for _, item := range m["data"].([]interface{}) {
		paths = append(paths, item.(map[string]interface{})["path"].(string))
	}
	for _, want := range []string{"api", "org.list", "org.switch", "org.leave"} {
		found := false
		for _, p := range paths {
			if p == want {
				found = true
			}
		}
		if !found {
			t.Errorf("schema missing %s", want)
		}
	}
}

func TestSchemaSingleCommandShowsSafety(t *testing.T) {
	res := runCLI(t, nil, "schema", "org.leave")
	if res.code != 0 {
		t.Fatal(res.stderr)
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	safety := data["safety"].(map[string]interface{})
	if safety["effect"] != "destructive" || safety["confirmation"] != "user_required" {
		t.Errorf("safety = %v", safety)
	}
	if data["endpoint"].(map[string]interface{})["path"] != "/api/v1/user/leave/organization" {
		t.Errorf("endpoint = %v", data["endpoint"])
	}
}

func TestSchemaUnknownCommandIsValidation(t *testing.T) {
	res := runCLI(t, nil, "schema", "no.such")
	if res.code != 2 || !strings.Contains(res.stderr, "unknown command") {
		t.Errorf("exit %d: %s", res.code, res.stderr)
	}
}

func TestLoginRejectsNonHTTPSServer(t *testing.T) {
	res := runCLI(t, nil, "auth", "login", "--server", "http://example.com", "--access-token-stdin")
	if res.code != 6 {
		t.Fatalf("exit %d want 6: %s", res.code, res.stderr)
	}
	if res.hits != 0 {
		t.Error("request sent to insecure server")
	}
}

func TestLoginNeedsASecretSource(t *testing.T) {
	res := runCLI(t, nil, "auth", "login", "--server", "https://example.com")
	if res.code != 2 {
		t.Fatalf("exit %d want 2: %s", res.code, res.stderr)
	}
	if res.hits != 0 {
		t.Error("request sent without a secret")
	}
}

func TestLoginWithoutPasswordFlagNeverReadsArgv(t *testing.T) {
	// --password <value> must not exist; Cobra rejects unknown flags before any code runs.
	res := runCLI(t, nil, "auth", "login", "--server", "https://example.com", "--password", "hunter2")
	if res.code == 0 {
		t.Fatal("--password flag accepted; secrets must never enter argv")
	}
}

func TestSkillInstallWritesEmbeddedSkills(t *testing.T) {
	home := t.TempDir()
	t.Setenv("BYTEDESK_SKILLS_HOME", home)
	res := runCLI(t, nil, "skill", "install", "--agent", "claude")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	data := jsonBody(t, res.stdout)["data"].([]interface{})
	if len(data) != 1 {
		t.Fatalf("data = %v", data)
	}
	skills := data[0].(map[string]interface{})["skills"].([]interface{})
	if len(skills) == 0 {
		t.Fatal("no skills installed")
	}
	for _, s := range skills {
		if _, err := os.Stat(filepath.Join(s.(string), "SKILL.md")); err != nil {
			t.Errorf("SKILL.md missing in %s", s)
		}
	}
}

func TestSkillInstallWithoutAgentSkipsMissingDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("BYTEDESK_SKILLS_HOME", home)
	res := runCLI(t, nil, "skill", "install")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	for _, r := range jsonBody(t, res.stdout)["data"].([]interface{}) {
		if r.(map[string]interface{})["skipped"] != true {
			t.Errorf("expected skipped, got %v", r)
		}
	}
}

func TestVersion(t *testing.T) {
	res := runCLI(t, nil, "version")
	if res.code != 0 || jsonBody(t, res.stdout)["data"] == nil {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
}

// An explicit --allow-insecure-loopback at profile-add time must be remembered,
// otherwise the user opted in and the very next command still refuses the server.
func TestProfileAddPersistsLoopbackOptIn(t *testing.T) {
	res := runCLI(t, nil, "profile", "add", "dev", "--server", "http://127.0.0.1:9003", "--allow-insecure-loopback")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	// A subsequent command must accept the loopback server without the flag.
	res2 := runCLIWith(t, nil, nil, "config", "get", "allowInsecureLoopback")
	if res2.code != 0 || !strings.Contains(res2.stdout, "true") {
		t.Errorf("opt-in not persisted: %s", res2.stdout)
	}
	// Without the flag, http:// is still refused.
	res3 := runCLI(t, nil, "profile", "add", "dev2", "--server", "http://127.0.0.1:9004")
	if res3.code != 6 {
		t.Errorf("without opt-in loopback http must be policy-rejected: exit %d", res3.code)
	}
}
