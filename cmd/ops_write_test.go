// License: AGPL-3.0
package cmd

import (
	"strings"
	"testing"
)

func opsWriteRoutes() *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile":                       `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/visitor/update":                     "ECHO",
		"/api/v1/visitor/update/tagList":             "ECHO",
		"/api/v1/queue/update/unreplied/replied/all": `{"message":"ok","code":200,"data":{"updatedCount":12}}`,
	}}
}

func TestVisitorUpdateNoteHitsUpdateEndpoint(t *testing.T) {
	rt := opsWriteRoutes()
	res := runCLIRoute(t, withToken(), rt, "visitor", "update", "--uid", "v1", "--note", "VIP customer")
	if res.code != 0 || len(rt.hits) != 1 || rt.hits[0].Path != "/api/v1/visitor/update" {
		t.Fatalf("exit %d hits %+v: %s", res.code, rt.hits, res.stderr)
	}
	if !strings.Contains(rt.hits[0].Body, `"note":"VIP customer"`) || !strings.Contains(rt.hits[0].Body, `"uid":"v1"`) {
		t.Errorf("body %s", rt.hits[0].Body)
	}
	// Must NOT touch tagList: the server ignores it here anyway, and sending it
	// would imply a semantics the endpoint does not have.
	if strings.Contains(rt.hits[0].Body, "tagList") {
		t.Error("visitor update --note must not send tagList")
	}
}

func TestVisitorTagsReplacesFullList(t *testing.T) {
	rt := opsWriteRoutes()
	res := runCLIRoute(t, withToken(), rt, "visitor", "tags", "--uid", "v1", "--tags", "vip, eu , ,new")
	if res.code != 0 || rt.hits[0].Path != "/api/v1/visitor/update/tagList" {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if !strings.Contains(rt.hits[0].Body, `"tagList":["vip","eu","new"]`) {
		t.Errorf("tags must be trimmed and empties dropped: %s", rt.hits[0].Body)
	}
}

func TestQueueUnrepliedRequiresExplicitFlagAndConfirmation(t *testing.T) {
	rt := opsWriteRoutes()
	// Without --replied-all: validation error, nothing sent.
	res := runCLIRoute(t, withToken(), rt, "queue", "unreplied")
	if res.code != 2 || len(rt.hits) != 0 {
		t.Fatalf("no flag: exit %d hits %d", res.code, len(rt.hits))
	}
	// With --replied-all but no --yes: gate.
	rt = opsWriteRoutes()
	res = runCLIRoute(t, withToken(), rt, "queue", "unreplied", "--replied-all")
	if res.code != 10 || len(rt.hits) != 0 {
		t.Fatalf("gate: exit %d hits %d", res.code, len(rt.hits))
	}
	// With both: one POST, result surfaces the server's count.
	rt = opsWriteRoutes()
	res = runCLIRoute(t, withToken(), rt, "--yes", "queue", "unreplied", "--replied-all")
	if res.code != 0 || len(rt.hits) != 1 {
		t.Fatalf("exec: exit %d hits %d", res.code, len(rt.hits))
	}
	if jsonBody(t, res.stdout)["data"].(map[string]interface{})["updatedCount"] != float64(12) {
		t.Error("updated count not surfaced")
	}
}

func TestOpsWriteSchema(t *testing.T) {
	for path, w := range map[string][4]string{
		"visitor.update":  {"write", "medium", "VISITOR_UPDATE", "not_required"},
		"visitor.tags":    {"write", "medium", "VISITOR_UPDATE", "not_required"},
		"queue.unreplied": {"write", "high", "", "user_required"}, // /unreplied/replied/all @PreAuthorize is commented out
	} {
		res := runCLI(t, nil, "schema", path)
		d := jsonBody(t, res.stdout)["data"].(map[string]interface{})
		sf := d["safety"].(map[string]interface{})
		perm := d["endpoint"].(map[string]interface{})["permission"]
		if res.code != 0 || sf["effect"] != w[0] || sf["risk"] != w[1] || sf["confirmation"] != w[3] {
			t.Errorf("%s safety %v", path, sf)
		}
		if w[2] == "" && perm != nil {
			t.Errorf("%s permission must be absent, got %v", path, perm)
		}
		if w[2] != "" && perm != w[2] {
			t.Errorf("%s permission %v want %s", path, perm, w[2])
		}
	}
}
