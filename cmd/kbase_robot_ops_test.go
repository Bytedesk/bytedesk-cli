// License: AGPL-3.0
package cmd

import (
	"strings"
	"testing"
)

func kbaseRoutes() *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile":    `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/kbase/query/org": pageBody(0, 10, 1, 1, "kb1"),
		"/api/v1/kbase/query/uid": `{"message":"ok","code":200,"data":{"uid":"kb1","name":"Handbook"}}`,
		"/api/v1/faq/query/org":   pageBody(0, 10, 2, 1, "f1", "f2"),
		"/api/v1/faq/query/uid":   `{"message":"ok","code":200,"data":{"uid":"f1","question":"How?"}}`,
	}}
}

func TestKbaseAndFaqRead(t *testing.T) {
	rt := kbaseRoutes()
	res := runCLIRoute(t, withToken(), rt, "kbase", "list")
	if res.code != 0 || rt.hits[0].Path != "/api/v1/kbase/query/org" {
		t.Fatalf("kbase list: %d %s %s", res.code, res.stderr, rt.hits[0].Path)
	}
	rt = kbaseRoutes()
	res = runCLIRoute(t, withToken(), rt, "kbase", "get", "--uid", "kb1")
	if res.code != 0 || !strings.Contains(rt.hits[0].RawQuery, "uid=kb1") {
		t.Fatalf("kbase get: %d %s", res.code, res.stderr)
	}
	rt = kbaseRoutes()
	res = runCLIRoute(t, withToken(), rt, "faq", "list", "--kb", "kb1")
	if res.code != 0 || rt.hits[0].Path != "/api/v1/faq/query/org" || !strings.Contains(rt.hits[0].RawQuery, "kbUid=kb1") {
		t.Fatalf("faq list: %d %s %s", res.code, res.stderr, rt.hits[0].RawQuery)
	}
	rt = kbaseRoutes()
	res = runCLIRoute(t, withToken(), rt, "faq", "get", "--uid", "f1")
	if res.code != 0 || jsonBody(t, res.stdout)["data"].(map[string]interface{})["question"] != "How?" {
		t.Fatalf("faq get: %d %s", res.code, res.stderr)
	}
}

func TestKbaseSchemaPermissions(t *testing.T) {
	for path, want := range map[string]string{"kbase.list": "KBASE_READ", "faq.list": "FAQ_READ", "robot.list": "ROBOT_READ"} {
		res := runCLI(t, nil, "schema", path)
		ep := jsonBody(t, res.stdout)["data"].(map[string]interface{})["endpoint"].(map[string]interface{})
		if res.code != 0 || ep["permission"] != want {
			t.Errorf("%s: %v", path, ep)
		}
	}
}

func robotRoutes() *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile":    `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/robot/query/org": pageBody(0, 10, 1, 1, "rb1"),
		"/api/v1/robot/query/uid": `{"message":"ok","code":200,"data":{"uid":"rb1","name":"Support bot"}}`,
	}}
}

func TestRobotRead(t *testing.T) {
	rt := robotRoutes()
	res := runCLIRoute(t, withToken(), rt, "robot", "list")
	if res.code != 0 || rt.hits[0].Path != "/api/v1/robot/query/org" {
		t.Fatalf("robot list: %d %s", res.code, res.stderr)
	}
	rt = robotRoutes()
	res = runCLIRoute(t, withToken(), rt, "robot", "get", "--uid", "rb1")
	if res.code != 0 || jsonBody(t, res.stdout)["data"].(map[string]interface{})["name"] != "Support bot" {
		t.Fatalf("robot get: %d %s", res.code, res.stderr)
	}
}

func opsRoutes() *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile":             `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/visitor/query/org":        pageBody(0, 10, 1, 1, "v1"),
		"/api/v1/visitor/query/uid":        `{"message":"ok","code":200,"data":{"uid":"v1","nickname":"Ann"}}`,
		"/api/v1/visitor/query/visitorUid": `{"message":"ok","code":200,"data":{"uid":"v2","nickname":"Bob"}}`,
		"/api/v1/agent/status/query/org":   pageBody(0, 10, 2, 1, "s1", "s2"),
		"/api/v1/queue/query/org":          pageBody(0, 10, 1, 1, "q1"),
		"/api/v1/queue/query/uid":          `{"message":"ok","code":200,"data":{"uid":"q1"}}`,
		"/api/v1/queue/agent/stats":        `{"message":"ok","code":200,"data":{"waiting":3}}`,
		"/api/v1/queue/query/queuing":      pageBody(0, 10, 2, 1, "w1", "w2"),
		"/api/v1/workgroup/query/org":      pageBody(0, 10, 1, 1, "wg1"),
	}}
}

func TestVisitorGetByUidOrPair(t *testing.T) {
	rt := opsRoutes()
	res := runCLIRoute(t, withToken(), rt, "visitor", "get", "--uid", "v1")
	if res.code != 0 || rt.hits[0].Path != "/api/v1/visitor/query/uid" {
		t.Fatalf("by uid: %d %s", res.code, res.stderr)
	}
	rt = opsRoutes()
	res = runCLIRoute(t, withToken(), rt, "visitor", "get", "--org", "o1", "--visitor", "vv")
	if res.code != 0 || rt.hits[0].Path != "/api/v1/visitor/query/visitorUid" {
		t.Fatalf("by pair: %d %s %s", res.code, res.stderr, rt.hits[0].Path)
	}
	if !strings.Contains(rt.hits[0].RawQuery, "orgUid=o1") || !strings.Contains(rt.hits[0].RawQuery, "visitorUid=vv") {
		t.Errorf("pair params %s", rt.hits[0].RawQuery)
	}
	// half a pair is rejected
	if res := runCLIRoute(t, withToken(), opsRoutes(), "visitor", "get", "--org", "o1"); res.code != 2 {
		t.Errorf("--org alone must fail: exit %d", res.code)
	}
	if res := runCLIRoute(t, withToken(), opsRoutes(), "visitor", "get", "--uid", "v1", "--visitor", "vv"); res.code != 2 {
		t.Errorf("uid + visitor must fail: exit %d", res.code)
	}
}

func TestOpsReadCommandsHitVerifiedEndpoints(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"visitor", "list"}, "/api/v1/visitor/query/org"},
		{[]string{"agent", "status", "list"}, "/api/v1/agent/status/query/org"},
		{[]string{"queue", "list"}, "/api/v1/queue/query/org"},
		{[]string{"queue", "get", "--uid", "q1"}, "/api/v1/queue/query/uid"},
		{[]string{"queue", "stats"}, "/api/v1/queue/agent/stats"},
		{[]string{"queue", "queuing"}, "/api/v1/queue/query/queuing"},
		{[]string{"workgroup", "list"}, "/api/v1/workgroup/query/org"},
	}
	for _, c := range cases {
		rt := opsRoutes()
		res := runCLIRoute(t, withToken(), rt, c.args...)
		if res.code != 0 {
			t.Fatalf("%v: exit %d %s", c.args, res.code, res.stderr)
		}
		if rt.hits[len(rt.hits)-1].Path != c.want {
			t.Errorf("%v hit %s want %s", c.args, rt.hits[len(rt.hits)-1].Path, c.want)
		}
	}
	// queue stats resolves agentUid from the current user unless --agent given.
	rt := opsRoutes()
	_ = runCLIRoute(t, withToken(), rt, "queue", "stats")
	var statsHit *routeHit
	for i := range rt.hits {
		if rt.hits[i].Path == "/api/v1/queue/agent/stats" {
			statsHit = &rt.hits[i]
		}
	}
	if statsHit == nil || !strings.Contains(statsHit.RawQuery, "agentUid=df_super_uid") {
		t.Errorf("queue stats must send the resolved agentUid: %+v", rt.hits)
	}
	rt = opsRoutes()
	_ = runCLIRoute(t, withToken(), rt, "queue", "stats", "--agent", "ag-7")
	for i := range rt.hits {
		if rt.hits[i].Path == "/api/v1/queue/agent/stats" && !strings.Contains(rt.hits[i].RawQuery, "agentUid=ag-7") {
			t.Errorf("--agent must win: %s", rt.hits[i].RawQuery)
		}
	}
}

func TestOpsSchemaPermissions(t *testing.T) {
	for path, want := range map[string]interface{}{
		"visitor.list": "VISITOR_READ", "visitor.get": nil, // /query/uid @PreAuthorize is commented out
		"agent.status.list": "AGENT_STATUS_READ", "queue.list": "QUEUE_READ",
		"queue.stats": nil, "queue.queuing": nil, "workgroup.list": "WORKGROUP_READ",
	} {
		res := runCLI(t, nil, "schema", path)
		if res.code != 0 {
			t.Fatalf("%s: %s", path, res.stderr)
		}
		ep := jsonBody(t, res.stdout)["data"].(map[string]interface{})["endpoint"].(map[string]interface{})
		if ep["permission"] != want {
			t.Errorf("%s permission=%v want=%v", path, ep["permission"], want)
		}
	}
}
