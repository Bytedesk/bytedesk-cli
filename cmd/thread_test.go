// License: AGPL-3.0
package cmd

import (
	"strings"
	"testing"
)

func threadRoutes() *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile":             `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/thread/query/org":         pageBody(0, 2, 4, 2, "t1", "t2"),
		"/api/v1/thread/query/uid":         `{"message":"ok","code":200,"data":{"uid":"t1","status":"STARTED","topic":"demo"}}`,
		"/api/v1/thread/query/topic/owner": pageBody(0, 10, 1, 1, "tp1"),
		"/api/v1/thread/query/topic":       pageBody(0, 10, 1, 1, "tp0"),
		// /query must be matched last since the map is unordered; use a distinct
		// prefix that cannot collide with the others.
		"/api/v1/thread/query": pageBody(0, 10, 2, 1, "u1", "u2"),
	}}
}

func TestThreadListSinglePage(t *testing.T) {
	rt := threadRoutes()
	res := runCLIRoute(t, withToken(), rt, "thread", "list")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if len(rt.hits) != 1 || !strings.HasPrefix(rt.hits[0].Path, "/api/v1/thread/query") {
		t.Fatalf("hits %+v", rt.hits)
	}
	data := jsonBody(t, res.stdout)["data"].([]interface{})
	if len(data) != 2 {
		t.Errorf("rows %v", data)
	}
	// The server returns the records; pageNumber/pageSize must be on the wire.
	if !strings.Contains(rt.hits[0].RawQuery, "pageNumber=0") || !strings.Contains(rt.hits[0].RawQuery, "pageSize=10") {
		t.Errorf("paging params missing: %s", rt.hits[0].RawQuery)
	}
}

func TestThreadListOrgUsesOrgEndpoint(t *testing.T) {
	rt := threadRoutes()
	res := runCLIRoute(t, withToken(), rt, "thread", "list", "--org")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if !strings.HasPrefix(rt.hits[0].Path, "/api/v1/thread/query/org") {
		t.Errorf("--org must hit /query/org, got %s", rt.hits[0].Path)
	}
}

func TestThreadListFiltersGoOnTheWire(t *testing.T) {
	rt := threadRoutes()
	res := runCLIRoute(t, withToken(), rt, "thread", "list", "--status", "STARTED", "--owner-uid", "ag-1")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	q := rt.hits[0].RawQuery
	if !strings.Contains(q, "status=STARTED") || !strings.Contains(q, "ownerUid=ag-1") {
		t.Errorf("filters not sent: %s", q)
	}
	// Empty flags must not be sent at all.
	rt2 := threadRoutes()
	_ = runCLIRoute(t, withToken(), rt2, "thread", "list")
	if strings.Contains(rt2.hits[0].RawQuery, "status=") || strings.Contains(rt2.hits[0].RawQuery, "ownerUid=") {
		t.Errorf("empty filters leaked: %s", rt2.hits[0].RawQuery)
	}
}

func TestThreadListPageAllPaginates(t *testing.T) {
	rt := &routeRT{routes: map[string]string{
		"/api/v1/user/profile": `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/thread/query": pageBody(0, 2, 4, 2, "a", "b"),
	}}
	// The router is static, so page 2 returns the same body; the loop must stop
	// at totalPages=2 and concatenate both pages' content.
	res := runCLIRoute(t, withToken(), rt, "--page-all", "thread", "list")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if len(rt.hits) != 2 {
		t.Fatalf("expected 2 page requests, got %d", len(rt.hits))
	}
	if !strings.Contains(rt.hits[1].RawQuery, "pageNumber=1") {
		t.Errorf("second request must ask page 1: %s", rt.hits[1].RawQuery)
	}
	data := jsonBody(t, res.stdout)["data"].([]interface{})
	if len(data) != 4 {
		t.Errorf("rows %d want 4", len(data))
	}
	meta := jsonBody(t, res.stdout)["meta"].(map[string]interface{})
	if meta["truncated"] == true {
		t.Error("complete paging must not be truncated")
	}
}

func TestThreadGetByUid(t *testing.T) {
	rt := threadRoutes()
	res := runCLIRoute(t, withToken(), rt, "thread", "get", "--uid", "t1")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if !strings.Contains(rt.hits[0].RawQuery, "uid=t1") {
		t.Errorf("uid not sent: %s", rt.hits[0].RawQuery)
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["uid"] != "t1" {
		t.Errorf("data %v", data)
	}
}

func TestThreadGetRequiresUid(t *testing.T) {
	res := runCLIRoute(t, withToken(), threadRoutes(), "thread", "get")
	if res.code == 0 {
		t.Fatal("thread get without --uid must fail")
	}
}

func TestThreadTopicsAndTopicOwner(t *testing.T) {
	rt := threadRoutes()
	if res := runCLIRoute(t, withToken(), rt, "thread", "topics"); res.code != 0 {
		t.Fatalf("topics: %s", res.stderr)
	}
	if !strings.HasPrefix(rt.hits[0].Path, "/api/v1/thread/query/topic") || strings.HasPrefix(rt.hits[0].Path, "/api/v1/thread/query/topic/owner") {
		t.Errorf("topics hit %s", rt.hits[0].Path)
	}
	rt = threadRoutes()
	if res := runCLIRoute(t, withToken(), rt, "thread", "topic", "--topic", "tp-9"); res.code != 0 {
		t.Fatalf("topic: %s", res.stderr)
	}
	// the profile read may come first; find the topic hit
	var topicHit *routeHit
	for i := range rt.hits {
		if strings.HasPrefix(rt.hits[i].Path, "/api/v1/thread/query/topic/owner") {
			topicHit = &rt.hits[i]
		}
	}
	if topicHit == nil || !strings.Contains(topicHit.RawQuery, "topic=tp-9") {
		t.Errorf("topic hit %+v", rt.hits)
	}
}

func TestThreadDryRunIsOfflineAndMarksOrgUnverified(t *testing.T) {
	rt := threadRoutes()
	res := runCLIRoute(t, withToken(), rt, "--dry-run", "thread", "list", "--status", "STARTED")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if len(rt.hits) != 0 {
		t.Fatalf("dry-run must not hit the network, got %d", len(rt.hits))
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["dryRun"] != true || data["method"] != "GET" || data["path"] != "/api/v1/thread/query" {
		t.Errorf("preview %v", data)
	}
	if data["organizationVerified"] != false || data["profile"] != "prod" {
		t.Errorf("dry-run must mark the org as unverified and name the profile: %v", data)
	}
	if strings.Contains(res.stdout, withToken()["BYTEDESK_ACCESS_TOKEN"]) {
		t.Error("token leaked in dry-run")
	}
}

func TestThreadSchemaIsDeclared(t *testing.T) {
	res := runCLI(t, nil, "schema", "thread.list")
	if res.code != 0 {
		t.Fatal(res.stderr)
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["paginated"] != true {
		t.Error("thread.list must be declared paginated")
	}
	if data["safety"].(map[string]interface{})["effect"] != "read" {
		t.Error("thread.list must be read-only")
	}
	if ep := data["endpoint"].(map[string]interface{}); ep["path"] != "/api/v1/thread/query" || ep["permission"] != nil {
		t.Errorf("endpoint %v — thread @PreAuthorize is commented out so permission must be absent", ep)
	}
}
