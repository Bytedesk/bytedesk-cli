// License: AGPL-3.0
package cmd

import (
	"strings"
	"testing"
)

func messageRoutes() *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile":         `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/message/thread/uid":   pageBody(10, 2, 1, "m1", "m2"),
		"/api/v1/message/thread/topic": pageBody(10, 1, 1, "mt1"),
		"/api/v1/message/query/uid":    `{"message":"ok","code":200,"data":{"uid":"m1","content":"hello"}}`,
		"/api/v1/message/unread/count": `{"message":"ok","code":200,"data":{"count":7}}`,
	}}
}

func TestMessageListByThreadSendsThreadUid(t *testing.T) {
	rt := messageRoutes()
	res := runCLIRoute(t, withToken(), rt, "message", "list", "--thread", "th-1")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if rt.hits[0].Path != "/api/v1/message/thread/uid" || !strings.Contains(rt.hits[0].RawQuery, "threadUid=th-1") {
		t.Errorf("hit %s?%s", rt.hits[0].Path, rt.hits[0].RawQuery)
	}
	if len(jsonBody(t, res.stdout)["data"].([]interface{})) != 2 {
		t.Error("rows")
	}
}

func TestMessageListByTopicSwitchesEndpoint(t *testing.T) {
	rt := messageRoutes()
	res := runCLIRoute(t, withToken(), rt, "message", "list", "--topic", "tp-1")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if rt.hits[0].Path != "/api/v1/message/thread/topic" || !strings.Contains(rt.hits[0].RawQuery, "topic=tp-1") {
		t.Errorf("hit %s?%s", rt.hits[0].Path, rt.hits[0].RawQuery)
	}
}

func TestMessageListRequiresExactlyOneSelector(t *testing.T) {
	rt := messageRoutes()
	if res := runCLIRoute(t, withToken(), rt, "message", "list"); res.code != 2 || len(rt.hits) != 0 {
		t.Errorf("no selector: exit %d hits %d", res.code, len(rt.hits))
	}
	if res := runCLIRoute(t, withToken(), rt, "message", "list", "--thread", "a", "--topic", "b"); res.code != 2 || len(rt.hits) != 0 {
		t.Errorf("both selectors: exit %d hits %d", res.code, len(rt.hits))
	}
}

func TestMessageGetAndUnread(t *testing.T) {
	rt := messageRoutes()
	res := runCLIRoute(t, withToken(), rt, "message", "get", "--uid", "m1")
	if res.code != 0 || !strings.Contains(rt.hits[0].RawQuery, "uid=m1") {
		t.Fatalf("get: exit %d %s", res.code, res.stderr)
	}
	rt = messageRoutes()
	res = runCLIRoute(t, withToken(), rt, "message", "unread")
	if res.code != 0 || rt.hits[0].Path != "/api/v1/message/unread/count" {
		t.Fatalf("unread: exit %d %s", res.code, res.stderr)
	}
	if jsonBody(t, res.stdout)["data"].(map[string]interface{})["count"] != float64(7) {
		t.Error("unread count body")
	}
}

// Cobra routes an unknown sub-command to the parent's help; the contract we
// care about is that `message send` is not a command and the help says so.
func TestMessageSendIsNotACommand(t *testing.T) {
	res := runCLI(t, withToken(), "message", "send")
	out := res.stdout + res.stderr
	if !strings.Contains(out, "deliberately not available") {
		t.Errorf("user must be told send is unavailable; got: %s", out)
	}
	if strings.Contains(out, "send ") && !strings.Contains(out, "not available") {
		t.Error("help appears to advertise a send command")
	}
	if res := runCLI(t, nil, "schema", "message.send"); res.code != 2 {
		t.Error("message.send must not be declared in the catalog")
	}
}

func ticketRoutes() *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile":                `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		"/api/v1/ticket/query":                pageBody(10, 1, 1, "k1"),
		"/api/v1/ticket/query/org":            pageBody(10, 3, 1, "k1", "k2", "k3"),
		"/api/v1/ticket/query/workbench/org":  pageBody(10, 2, 1, "w1", "w2"),
		"/api/v1/ticket/query/uid":            `{"message":"ok","code":200,"data":{"uid":"k1","title":"Printer broken"}}`,
		"/api/v1/ticket/query/thread/uid":     `{"message":"ok","code":200,"data":{"uid":"k9","threadUid":"th-9"}}`,
		"/api/v1/ticket/count/status":         `{"message":"ok","code":200,"data":[{"status":"OPEN","count":3}]}`,
		"/api/v1/ticket/workflow/actions":     `{"message":"ok","code":200,"data":[{"key":"assign","name":"Assign"}]}`,
		"/api/v1/ticket/history/activity":     `{"message":"ok","code":200,"data":[{"action":"created"}]}`,
		"/api/v1/ticket_comment/query/ticket": pageBody(10, 1, 1, "c1"),
	}}
}

func TestTicketListViewSwitchesEndpoint(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"ticket", "list"}, "/api/v1/ticket/query"},
		{[]string{"ticket", "list", "--org"}, "/api/v1/ticket/query/org"},
		{[]string{"ticket", "list", "--workbench"}, "/api/v1/ticket/query/workbench/org"},
	}
	for _, c := range cases {
		rt := ticketRoutes()
		res := runCLIRoute(t, withToken(), rt, c.args...)
		if res.code != 0 {
			t.Fatalf("%v: exit %d %s", c.args, res.code, res.stderr)
		}
		if rt.hits[0].Path != c.want {
			t.Errorf("%v hit %s want %s", c.args, rt.hits[0].Path, c.want)
		}
	}
	rt := ticketRoutes()
	if res := runCLIRoute(t, withToken(), rt, "ticket", "list", "--org", "--workbench"); res.code != 2 {
		t.Errorf("--org with --workbench must be rejected: exit %d", res.code)
	}
}

func TestTicketListFiltersUseRequestFieldNames(t *testing.T) {
	rt := ticketRoutes()
	res := runCLIRoute(t, withToken(), rt, "ticket", "list", "--status", "OPEN", "--priority", "HIGH", "--assignee", "a1", "--reporter", "r1", "--workgroup", "wg1")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	q := rt.hits[0].RawQuery
	for _, want := range []string{"status=OPEN", "priority=HIGH", "assigneeUid=a1", "reporterUid=r1", "workgroupUid=wg1"} {
		if !strings.Contains(q, want) {
			t.Errorf("missing %s in %s", want, q)
		}
	}
}

func TestTicketGetByUidOrThread(t *testing.T) {
	rt := ticketRoutes()
	res := runCLIRoute(t, withToken(), rt, "ticket", "get", "--uid", "k1")
	if res.code != 0 || rt.hits[0].Path != "/api/v1/ticket/query/uid" || !strings.Contains(rt.hits[0].RawQuery, "uid=k1") {
		t.Fatalf("by uid: exit %d %s %s", res.code, res.stderr, rt.hits[0].RawQuery)
	}
	rt = ticketRoutes()
	res = runCLIRoute(t, withToken(), rt, "ticket", "get", "--thread", "th-9")
	// --thread resolves orgUid from /user/profile first (the server asserts
	// it), so the thread lookup is the second hit and carries both params.
	var threadHit *routeHit
	for i := range rt.hits {
		if rt.hits[i].Path == "/api/v1/ticket/query/thread/uid" {
			threadHit = &rt.hits[i]
		}
	}
	if res.code != 0 || threadHit == nil || !strings.Contains(threadHit.RawQuery, "threadUid=th-9") || !strings.Contains(threadHit.RawQuery, "orgUid=df_org_uid") {
		t.Fatalf("by thread: exit %d %s hits=%+v", res.code, res.stderr, rt.hits)
	}
	if res := runCLIRoute(t, withToken(), ticketRoutes(), "ticket", "get"); res.code != 2 {
		t.Errorf("no selector must fail: exit %d", res.code)
	}
}

func TestTicketStatsActionsHistoryComments(t *testing.T) {
	rt := ticketRoutes()
	if res := runCLIRoute(t, withToken(), rt, "ticket", "stats"); res.code != 0 {
		t.Fatalf("stats: %d %s", res.code, res.stderr)
	}
	// stats resolves orgUid from /user/profile first, then calls count/status with it.
	var statsHit *routeHit
	for i := range rt.hits {
		if rt.hits[i].Path == "/api/v1/ticket/count/status" {
			statsHit = &rt.hits[i]
		}
	}
	if statsHit == nil || !strings.Contains(statsHit.RawQuery, "orgUid=df_org_uid") {
		t.Errorf("stats must send the resolved orgUid: %+v", rt.hits)
	}
	rt = ticketRoutes()
	res := runCLIRoute(t, withToken(), rt, "ticket", "actions", "--uid", "k1")
	if res.code != 0 {
		t.Fatalf("actions: %d %s", res.code, res.stderr)
	}
	var actionsHit *routeHit
	for i := range rt.hits {
		if rt.hits[i].Path == "/api/v1/ticket/workflow/actions" {
			actionsHit = &rt.hits[i]
		}
	}
	if actionsHit == nil || !strings.Contains(actionsHit.RawQuery, "assigneeUid=df_super_uid") {
		t.Errorf("actions must send the current user as operator: %+v", rt.hits)
	}
	// actions must surface the server's keys verbatim, never a hard-coded list.
	if !strings.Contains(res.stdout, `"assign"`) {
		t.Errorf("actions output %s", res.stdout)
	}
	rt = ticketRoutes()
	if res := runCLIRoute(t, withToken(), rt, "ticket", "history", "--uid", "k1"); res.code != 0 {
		t.Fatalf("history: %d %s", res.code, res.stderr)
	}
	if !strings.HasSuffix(rt.hits[len(rt.hits)-1].Path, "/history/activity") {
		t.Errorf("history hit %+v", rt.hits)
	}
	rt = ticketRoutes()
	if res := runCLIRoute(t, withToken(), rt, "ticket", "comment", "list", "--uid", "k1"); res.code != 0 || rt.hits[0].Path != "/api/v1/ticket_comment/query/ticket" {
		t.Fatalf("comments: %d %s", res.code, res.stderr)
	}
	if !strings.Contains(rt.hits[0].RawQuery, "ticketUid=k1") {
		t.Errorf("comment param %s", rt.hits[0].RawQuery)
	}
}

func TestTicketSchemaCarriesActivePermissions(t *testing.T) {
	for path, want := range map[string]string{"ticket.list": "TICKET_READ", "ticket.actions": "TICKET_READ", "ticket.comment.list": "TICKET_COMMENT_READ"} {
		res := runCLI(t, nil, "schema", path)
		if res.code != 0 {
			t.Fatal(res.stderr)
		}
		ep := jsonBody(t, res.stdout)["data"].(map[string]interface{})["endpoint"].(map[string]interface{})
		if ep["permission"] != want {
			t.Errorf("%s permission %v want %s", path, ep["permission"], want)
		}
	}
}
