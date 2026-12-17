// License: AGPL-3.0
package cmd

import (
	"strings"
	"testing"
)

// ticketWriteRoutes serves the actions endpoint with a close action present.
func ticketWriteRoutes(closeType string) *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile": `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/ticket/workflow/actions": `{"message":"ok","code":200,"data":[{"ticketUid":"k1","actionable":true,"actions":[
			{"key":"claim","label":"认领","type":"claim","danger":false,"fields":[]}
		]},{"ticketUid":"k1","actionable":true,"actions":[
			{"key":"` + closeType + `","label":"关闭工单","type":"` + closeType + `","danger":true,"fields":[]}
		]}]}`,
		"/api/v1/ticket/workflow/action": `{"message":"ok","code":200,"data":{"uid":"k1","status":"CLOSED"}}`,
	}}
}

// nonProfileHits returns hits that are not the /user/profile lookup.
func nonProfileHits(hits []routeHit) []routeHit {
	var out []routeHit
	for _, h := range hits {
		if h.Path != "/api/v1/user/profile" {
			out = append(out, h)
		}
	}
	return out
}

func TestTicketActionGateThenExecute(t *testing.T) {
	rt := ticketWriteRoutes("close")
	// Without --yes: exit 10, nothing sent.
	res := runCLIRoute(t, withToken(), rt, "ticket", "action", "--uid", "k1", "--action", "assign", "--to", "ag-1")
	if res.code != 10 || len(rt.hits) != 0 {
		t.Fatalf("gate: exit %d hits %d: %s", res.code, len(rt.hits), res.stderr)
	}

	e := jsonBody(t, res.stderr)["error"].(map[string]interface{})
	if e["action"] != "ticket assign k1" || e["risk"] != "high" {
		t.Errorf("gate envelope %v", e)
	}
	// With --yes: exactly one POST with the server's TicketRequest field names.
	rt = ticketWriteRoutes("close")
	res = runCLIRoute(t, withToken(), rt, "--yes", "ticket", "action", "--uid", "k1", "--action", "assign", "--to", "ag-1", "--reason", "hand over")
	if res.code != 0 || len(rt.hits) != 1 {
		t.Fatalf("exec: exit %d hits %d: %s", res.code, len(rt.hits), res.stderr)
	}
	h := rt.hits[0]
	if h.Method != "POST" || h.Path != "/api/v1/ticket/workflow/action" {
		t.Errorf("hit %s %s", h.Method, h.Path)
	}
	for _, want := range []string{`"uid":"k1"`, `"actionKey":"assign"`, `"assigneeUid":"ag-1"`, `"reason":"hand over"`} {
		if !strings.Contains(h.Body, want) {
			t.Errorf("body missing %s: %s", want, h.Body)
		}
	}
}

func TestTicketActionRequiresDiscoveredKey(t *testing.T) {
	rt := ticketWriteRoutes("close")
	res := runCLIRoute(t, withToken(), rt, "--yes", "ticket", "action", "--uid", "k1")
	if res.code != 2 || !strings.Contains(res.stderr, "ticket actions") {
		t.Errorf("missing --action must point at `ticket actions`: exit %d %s", res.code, res.stderr)
	}
}

func TestTicketCloseDiscoversKeyAndGates(t *testing.T) {
	// Without --yes: the discovery GET happens (read-only) so the gate can name
	// the real action, but the close itself is NOT sent.
	rt := ticketWriteRoutes("close")
	res := runCLIRoute(t, withToken(), rt, "ticket", "close", "--uid", "k1")
	if res.code != 10 {
		t.Fatalf("exit %d want 10: %s", res.code, res.stderr)
	}
	if n := len(nonProfileHits(rt.hits)); n != 1 || nonProfileHits(rt.hits)[0].Method != "GET" {
		t.Fatalf("expected exactly one actions GET (plus the profile lookup), got %+v", rt.hits)
	}
	e := jsonBody(t, res.stderr)["error"].(map[string]interface{})
	if !strings.Contains(e["action"].(string), `"close"`) || !strings.Contains(e["action"].(string), "关闭工单") {
		t.Errorf("gate must name the discovered key and label: %v", e["action"])
	}
	// With --yes: discovery GET + one POST using the discovered key verbatim.
	rt = ticketWriteRoutes("close")
	res = runCLIRoute(t, withToken(), rt, "--yes", "ticket", "close", "--uid", "k1")
	np := nonProfileHits(rt.hits)
	if res.code != 0 || len(np) != 2 {
		t.Fatalf("exec: exit %d non-profile hits %d: %s", res.code, len(np), res.stderr)
	}
	if np[1].Method != "POST" || !strings.Contains(np[1].Body, `"actionKey":"close"`) {
		t.Errorf("close must POST the discovered key: %s %s", np[1].Method, np[1].Body)
	}
}

func TestTicketClosePrefersPlainCloseOverForce(t *testing.T) {
	// Only forceClose available → still closes, but the action label says so.
	rt := ticketWriteRoutes("forceClose")
	res := runCLIRoute(t, withToken(), rt, "--yes", "ticket", "close", "--uid", "k1")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	np := nonProfileHits(rt.hits)
	if len(np) < 2 || !strings.Contains(np[1].Body, `"actionKey":"forceClose"`) {
		t.Errorf("body hits %+v", np)
	}
}

func TestTicketCloseDryRunDisclosesDiscoveryRequest(t *testing.T) {
	// Dry-run: one read-only discovery GET, zero POSTs, preview says offline=false.
	rt := ticketWriteRoutes("close")
	res := runCLIRoute(t, withToken(), rt, "--dry-run", "--yes", "ticket", "close", "--uid", "k1")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	var posts int
	for _, h := range rt.hits {
		if h.Method == "POST" {
			posts++
		}
	}
	if posts != 0 || len(rt.hits) != 2 {
		t.Errorf("dry-run must send only the two discovery GETs (profile + actions): %+v", rt.hits)
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["offline"] != false || data["discoveryRequests"] != float64(2) {
		t.Errorf("dry-run must disclose both discovery GETs: %v", data)
	}
	if !strings.Contains(data["action"].(string), "close") {
		t.Errorf("preview action %v", data["action"])
	}
}

func TestTicketActionDryRunWithToIsOffline(t *testing.T) {
	rt := ticketWriteRoutes("close")
	res := runCLIRoute(t, withToken(), rt, "--dry-run", "--yes", "ticket", "action", "--uid", "k1", "--action", "assign", "--to", "ag-1")
	if res.code != 0 || len(rt.hits) != 0 {
		t.Fatalf("exit %d hits %d: %s", res.code, len(rt.hits), res.stderr)
	}
	if jsonBody(t, res.stdout)["data"].(map[string]interface{})["offline"] != true {
		t.Error("--to supplies the operator, so dry-run must be offline")
	}
}

func TestTicketActionDryRunDisclosesOperatorLookup(t *testing.T) {
	// Without --to the server needs the current user as operator, so dry-run
	// makes exactly one read-only /user/profile GET and discloses it; no POST.
	rt := ticketWriteRoutes("close")
	res := runCLIRoute(t, withToken(), rt, "--dry-run", "--yes", "ticket", "action", "--uid", "k1", "--action", "claim")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	for _, h := range rt.hits {
		if h.Method == "POST" {
			t.Fatal("dry-run must not POST")
		}
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["method"] != "POST" || data["offline"] != false {
		t.Errorf("preview %v", data)
	}
	if body := data["body"].(map[string]interface{}); body["assigneeUid"] != "df_super_uid" {
		t.Errorf("preview body must carry the operator uid: %v", body)
	}
	if strings.Contains(res.stdout, withToken()["BYTEDESK_ACCESS_TOKEN"]) {
		t.Error("full token leaked in dry-run preview")
	}
}

func TestTicketCloseWhenNoActiveTask(t *testing.T) {
	rt := &routeRT{routes: map[string]string{
		"/api/v1/user/profile":            `{"message":"ok","code":200,"data":{"uid":"df_super_uid","currentOrganization":{"uid":"df_org_uid"}}}`,
		"/api/v1/ticket/workflow/actions": `{"message":"ok","code":200,"data":[]}`,
	}}
	res := runCLIRoute(t, withToken(), rt, "--yes", "ticket", "close", "--uid", "k1")
	if res.code != 2 || !strings.Contains(res.stderr, "no active workflow task") {
		t.Errorf("empty task list must be a clear validation error: exit %d %s", res.code, res.stderr)
	}
}

func TestTicketCloseWhenNoCloseActionAvailable(t *testing.T) {
	rt := &routeRT{routes: map[string]string{
		"/api/v1/user/profile":            `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/ticket/workflow/actions": `{"message":"ok","code":200,"data":[{"ticketUid":"k1","actionable":true,"actions":[{"key":"assign","type":"assign"}]}]}`,
	}}
	res := runCLIRoute(t, withToken(), rt, "--yes", "ticket", "close", "--uid", "k1")
	if res.code != 2 || !strings.Contains(res.stderr, "no close") {
		t.Errorf("must refuse to invent a key: exit %d %s", res.code, res.stderr)
	}
	if n := len(nonProfileHits(rt.hits)); n != 1 {
		t.Errorf("only the actions GET (plus profile) may be sent when refusing: %+v", rt.hits)
	}
}

func TestTicketWriteSpecsInSchema(t *testing.T) {
	for path, want := range map[string]string{"ticket.action": "TICKET_UPDATE", "ticket.close": "TICKET_UPDATE"} {
		res := runCLI(t, nil, "schema", path)
		d := jsonBody(t, res.stdout)["data"].(map[string]interface{})
		sf := d["safety"].(map[string]interface{})
		if res.code != 0 || d["endpoint"].(map[string]interface{})["permission"] != want {
			t.Errorf("%s: %v", path, d["endpoint"])
		}
		if sf["effect"] != "write" || sf["risk"] != "high" || sf["confirmation"] != "user_required" || sf["idempotency"] != "safe" {
			t.Errorf("%s safety %v", path, sf)
		}
		if d["dryRun"] != true {
			t.Errorf("%s must declare dryRun", path)
		}
	}
}
