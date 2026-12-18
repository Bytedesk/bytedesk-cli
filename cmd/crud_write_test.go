// License: AGPL-3.0
package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

// crudRoutes models a resource whose server-side update is replace-style: the
// current object has fields the user will NOT pass, so a naive partial PATCH
// would lose them. The fake echoes back whatever body it receives.
func crudRoutes(prefix string) *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/user/profile": `{"message":"ok","code":200,"data":{"uid":"df_super_uid","username":"alice","currentOrganization":{"uid":"df_org_uid","name":"Default Org"}}}`,
		prefix + "/query/uid":  `{"message":"ok","code":200,"data":{"uid":"x1","name":"Old name","description":"keep me","published":true,"embeddingProvider":"openai","embeddingModel":"text-embedding-3-small","orgUid":"o1","userUid":"u1"}}`,
		prefix + "/create":     `{"message":"ok","code":200,"data":{"uid":"x9","name":"New"}}`,
		prefix + "/update":     `ECHO`,
		prefix + "/delete":     `{"message":"ok","code":200,"data":true}`,
	}}
}

func TestKbaseUpdateMergesBeforeWriting(t *testing.T) {
	// --set name=New only; the server must receive the FULL object including
	// description/published/embedding* that the user never mentioned.
	rt := crudRoutes("/api/v1/kbase")
	res := runCLIRoute(t, withToken(), rt, "kbase", "update", "--uid", "x1", "--set", "name=New name", "--set", "published=false")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	if len(rt.hits) != 2 || rt.hits[0].Method != "GET" || rt.hits[1].Method != "POST" {
		t.Fatalf("update must GET then POST: %+v", rt.hits)
	}
	var sent map[string]interface{}
	if err := json.Unmarshal([]byte(rt.hits[1].Body), &sent); err != nil {
		t.Fatalf("body not json: %s", rt.hits[1].Body)
	}
	if sent["name"] != "New name" || sent["published"] != false {
		t.Errorf("patch not applied: %v", sent)
	}
	// Untouched fields must survive — this is the whole point of merge-then-write.
	for _, k := range []string{"description", "embeddingProvider", "embeddingModel", "orgUid", "userUid"} {
		if _, ok := sent[k]; !ok {
			t.Errorf("field %q was dropped by update; the backend's replace-style update would reset it", k)
		}
	}
	if sent["uid"] != "x1" {
		t.Errorf("uid must be sent: %v", sent)
	}
}

func TestKbaseUpdateDryRunStillReadsButNeverWrites(t *testing.T) {
	rt := crudRoutes("/api/v1/kbase")
	res := runCLIRoute(t, withToken(), rt, "--dry-run", "kbase", "update", "--uid", "x1", "--set", "name=Z")
	if res.code != 0 {
		t.Fatalf("exit %d: %s", res.code, res.stderr)
	}
	var posts int
	for _, h := range rt.hits {
		if h.Method == "POST" {
			posts++
		}
	}
	if posts != 0 {
		t.Error("dry-run must not POST")
	}
	data := jsonBody(t, res.stdout)["data"].(map[string]interface{})
	if data["offline"] != false || data["discoveryRequests"] != float64(1) {
		t.Errorf("dry-run must disclose the merge GET: %v", data)
	}
	body := data["body"].(map[string]interface{})
	if body["description"] != "keep me" {
		t.Errorf("preview body must be the merged object: %v", body)
	}
}

func TestKbaseCreateSendsVerbatimJSON(t *testing.T) {
	rt := crudRoutes("/api/v1/kbase")
	res := runCLIRoute(t, withToken(), rt, "kbase", "create", "--data", `{"name":"Handbook","description":"desc","embeddingProvider":"openai","embeddingModel":"m"}`)
	if res.code != 0 || len(rt.hits) != 1 || rt.hits[0].Method != "POST" {
		t.Fatalf("exit %d hits %+v: %s", res.code, rt.hits, res.stderr)
	}
	var sent map[string]interface{}
	_ = json.Unmarshal([]byte(rt.hits[0].Body), &sent)
	if sent["name"] != "Handbook" || len(sent) != 4 {
		t.Errorf("create must send the object verbatim (no added/removed keys): %v", sent)
	}
}

func TestKbaseCreateRejectsNonObject(t *testing.T) {
	rt := crudRoutes("/api/v1/kbase")
	if res := runCLIRoute(t, withToken(), rt, "kbase", "create", "--data", `[1,2]`); res.code != 2 || len(rt.hits) != 0 {
		t.Errorf("array: exit %d", res.code)
	}
	if res := runCLIRoute(t, withToken(), rt, "kbase", "create", "--data", `@/etc/passwd`); res.code != 2 || len(rt.hits) != 0 {
		t.Errorf("abs path: exit %d", res.code)
	}
}

func TestDeleteIsGatedThenPostsUID(t *testing.T) {
	for _, noun := range []string{"kbase", "faq", "robot"} {
		prefix := map[string]string{"kbase": "/api/v1/kbase", "faq": "/api/v1/faq", "robot": "/api/v1/robot"}[noun]
		rt := crudRoutes(prefix)
		res := runCLIRoute(t, withToken(), rt, noun, "delete", "--uid", "x1")
		if res.code != 10 || len(rt.hits) != 0 {
			t.Fatalf("%s delete gate: exit %d hits %d", noun, res.code, len(rt.hits))
		}
		e := jsonBody(t, res.stderr)["error"].(map[string]interface{})
		if e["action"] != noun+" delete x1" || e["risk"] != "high" {
			t.Errorf("%s gate envelope %v", noun, e)
		}
		rt = crudRoutes(prefix)
		res = runCLIRoute(t, withToken(), rt, "--yes", noun, "delete", "--uid", "x1")
		if res.code != 0 || len(rt.hits) != 1 || !strings.Contains(rt.hits[0].Body, `"uid":"x1"`) {
			t.Errorf("%s delete exec: exit %d hits %+v", noun, res.code, rt.hits)
		}
	}
}

func TestRobotSettersPostSingleField(t *testing.T) {
	cases := []struct {
		args       []string
		path, want string
	}{
		{[]string{"robot", "prompt", "--uid", "r1", "--text", "Be brief."}, "/api/v1/robot/update/prompt/text", `"prompt":"Be brief."`},
		// The server reads the model from llm.textModel; a top-level
		// "model" is silently ignored (verified against the real backend).
		{[]string{"robot", "model", "--uid", "r1", "--model", "gpt-4o"}, "/api/v1/robot/update/model", `"llm":{"textModel":"gpt-4o"}`},
		{[]string{"robot", "kb", "--uid", "r1", "--kb", "kb1"}, "/api/v1/robot/update/kbUid", `"kbUid":"kb1"`},
	}
	for _, c := range cases {
		rt := &routeRT{routes: map[string]string{c.path: `{"message":"ok","code":200,"data":{"uid":"r1"}}`}}
		res := runCLIRoute(t, withToken(), rt, c.args...)
		if res.code != 0 || len(rt.hits) != 1 || rt.hits[0].Path != c.path {
			t.Fatalf("%v: exit %d hits %+v: %s", c.args, res.code, rt.hits, res.stderr)
		}
		if !strings.Contains(rt.hits[0].Body, c.want) || !strings.Contains(rt.hits[0].Body, `"uid":"r1"`) {
			t.Errorf("%v body %s want %s", c.args, rt.hits[0].Body, c.want)
		}
	}
}

func TestCRUDSchemaCarriesPermissionsAndSafety(t *testing.T) {
	expect := map[string][4]string{
		"kbase.create": {"write", "medium", "KBASE_CREATE", "unsafe"},
		"kbase.update": {"write", "medium", "KBASE_UPDATE", "safe"},
		"kbase.delete": {"destructive", "high", "KBASE_DELETE", "unsafe"},
		"faq.create":   {"write", "medium", "FAQ_CREATE", "unsafe"},
		"faq.update":   {"write", "medium", "FAQ_UPDATE", "safe"},
		"faq.delete":   {"destructive", "high", "FAQ_DELETE", "unsafe"},
		"robot.create": {"write", "medium", "ROBOT_CREATE", "unsafe"},
		"robot.update": {"write", "medium", "ROBOT_UPDATE", "safe"},
		"robot.delete": {"destructive", "high", "ROBOT_DELETE", "unsafe"},
		"robot.prompt": {"write", "medium", "ROBOT_UPDATE", "safe"},
		"robot.model":  {"write", "medium", "ROBOT_UPDATE", "safe"},
		"robot.kb":     {"write", "medium", "ROBOT_UPDATE", "safe"},
	}
	for path, w := range expect {
		res := runCLI(t, nil, "schema", path)
		d := jsonBody(t, res.stdout)["data"].(map[string]interface{})
		sf := d["safety"].(map[string]interface{})
		perm := d["endpoint"].(map[string]interface{})["permission"]
		if res.code != 0 || sf["effect"] != w[0] || sf["risk"] != w[1] || perm != w[2] || sf["idempotency"] != w[3] {
			t.Errorf("%s: effect=%v risk=%v perm=%v idem=%v", path, sf["effect"], sf["risk"], perm, sf["idempotency"])
		}
		if w[0] == "destructive" && sf["confirmation"] != "user_required" {
			t.Errorf("%s: destructive must require confirmation", path)
		}
	}
}
