// License: AGPL-3.0
package cmd

import (
	"strings"
	"testing"
)

func threadFlagRoutes() *routeRT {
	return &routeRT{routes: map[string]string{
		"/api/v1/thread/update/star": `{"message":"ok","code":200,"data":{"uid":"t1","star":1}}`,
		"/api/v1/thread/update/mute": `{"message":"ok","code":200,"data":{"uid":"t1","mute":true}}`,
		"/api/v1/thread/update/top":  `{"message":"ok","code":200,"data":{"uid":"t1","top":true}}`,
		"/api/v1/thread/update/hide": `{"message":"ok","code":200,"data":{"uid":"t1","hide":true}}`,
	}}
}

// Reversible flag setters are not_required: no --yes needed, one POST, typed body.
func TestThreadFlagSettersDoNotRequireConfirmation(t *testing.T) {
	cases := []struct {
		field, value, want string
	}{
		{"star", "1", `"star":1`},
		{"star", "false", `"star":0`},
		{"mute", "true", `"mute":true`},
		{"top", "false", `"top":false`},
		{"hide", "1", `"hide":true`},
	}
	for _, c := range cases {
		rt := threadFlagRoutes()
		res := runCLIRoute(t, withToken(), rt, "thread", c.field, "--uid", "t1", "--value", c.value)
		if res.code != 0 || len(rt.hits) != 1 {
			t.Fatalf("%s=%s: exit %d hits %d: %s", c.field, c.value, res.code, len(rt.hits), res.stderr)
		}
		h := rt.hits[0]
		if h.Method != "POST" || h.Path != "/api/v1/thread/update/"+c.field {
			t.Errorf("%s: hit %s %s", c.field, h.Method, h.Path)
		}
		if !strings.Contains(h.Body, `"uid":"t1"`) || !strings.Contains(h.Body, c.want) {
			t.Errorf("%s=%s body %s want %s", c.field, c.value, h.Body, c.want)
		}
	}
}

func TestThreadFlagRejectsGarbageValue(t *testing.T) {
	rt := threadFlagRoutes()
	res := runCLIRoute(t, withToken(), rt, "thread", "mute", "--uid", "t1", "--value", "maybe")
	if res.code != 2 || len(rt.hits) != 0 {
		t.Errorf("exit %d hits %d", res.code, len(rt.hits))
	}
}

func TestThreadFlagSchemaIsWriteLow(t *testing.T) {
	for _, f := range []string{"thread.star", "thread.mute", "thread.top", "thread.hide"} {
		res := runCLI(t, nil, "schema", f)
		d := jsonBody(t, res.stdout)["data"].(map[string]interface{})
		sf := d["safety"].(map[string]interface{})
		if res.code != 0 || sf["effect"] != "write" || sf["risk"] != "low" || sf["confirmation"] != "not_required" || sf["idempotency"] != "safe" {
			t.Errorf("%s safety %v", f, sf)
		}
		if ep := d["endpoint"].(map[string]interface{}); ep["permission"] != nil {
			t.Errorf("%s: thread @PreAuthorize is commented out; permission must be absent, got %v", f, ep["permission"])
		}
	}
}
