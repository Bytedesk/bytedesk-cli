// License: AGPL-3.0
package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

func TestSuccessEnvelopeHasNoCodeField(t *testing.T) {
	var b bytes.Buffer
	if err := Success(&b, FormatJSON, map[string]interface{}{"uid": "u1"}, &Meta{Count: 1}, ""); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.HasPrefix(out, `{"ok":true,"data":`) {
		t.Fatalf("unexpected envelope: %s", out)
	}
	if strings.Contains(out, `"code"`) || strings.Contains(out, `"message"`) {
		t.Errorf("success envelope leaked code/message: %s", out)
	}
}

func TestFailureNeverOutputsOKTrue(t *testing.T) {
	for _, e := range []error{
		errs.NewAuth(errs.SubtypeTokenRejected, "bad").WithCode(401),
		errs.NewAuthorization(errs.SubtypePermissionDenied, "no"),
		errs.NewAPI(errs.SubtypeUnknownCode, "weird").WithCode(4001),
		errPlain{},
	} {
		var b bytes.Buffer
		code := Failure(&b, e)
		if strings.Contains(b.String(), `"ok":true`) {
			t.Errorf("error %v rendered ok:true", e)
		}
		if code == 0 {
			t.Errorf("error %v exited 0", e)
		}
		if !strings.Contains(b.String(), `"type":`) {
			t.Errorf("error %v missing type: %s", e, b.String())
		}
		// Untyped errors must be wrapped, never leaked as a bare string.
		if strings.Contains(b.String(), `"error":"`) {
			t.Errorf("error %v rendered as bare string: %s", e, b.String())
		}
	}
}

type errPlain struct{}

func (errPlain) Error() string { return "plain" }

func TestFailureExitCodesByCategory(t *testing.T) {
	cases := []struct {
		e    error
		code int
	}{
		{errs.NewValidation(errs.SubtypeInvalidArgument, "x", "y"), 2},
		{errs.NewConfig(errs.SubtypeServerNotSet, "x"), 3},
		{errs.NewNetwork(errs.SubtypeTimeout, "x"), 4},
		{errs.NewInternal("x"), 5},
		{errs.NewPolicy(errs.SubtypeHostNotAllowed, "x"), 6},
		{errs.NewAPI(errs.SubtypeHTTPError, "x"), 1},
		{errs.NewConfirmationRequired("high", "x"), 10},
		{errPlain{}, 5},
	}
	for _, c := range cases {
		var b bytes.Buffer
		if got := Failure(&b, c.e); got != c.code {
			t.Errorf("%v: exit %d want %d", c.e, got, c.code)
		}
	}
}

// StablePageResult fixture as emitted by the backend's PageResponseBodyAdvice.
const stablePage = `{"content":[{"uid":"a","title":"A"},{"uid":"b","title":"B"}],"number":0,"numberOfElements":2,"size":10,"totalElements":2,"totalPages":1}`

func TestExtractListFromStablePageResult(t *testing.T) {
	var v interface{}
	_ = jsonUnmarshal(stablePage, &v)
	rows, ok := ExtractList(v)
	if !ok || len(rows) != 2 {
		t.Fatalf("ExtractList = %v %v", rows, ok)
	}
}

func TestJQProjectsTypedAndGenericData(t *testing.T) {
	var b bytes.Buffer
	type row struct {
		Uid string `json:"uid"`
	}
	if err := Success(&b, FormatJSON, []row{{Uid: "x"}, {Uid: "y"}}, nil, ".[ ].uid"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `"x"`) || strings.Contains(b.String(), "PANIC") {
		t.Errorf("jq over typed data failed: %s", b.String())
	}

	var b2 bytes.Buffer
	err := Success(&b2, FormatJSON, map[string]string{"a": "1"}, nil, ".[")
	if err == nil || !strings.Contains(err.Error(), "invalid jq") {
		t.Errorf("expected invalid jq error, got %v", err)
	}
}

// --jq emits the projected value itself: a bare scalar is pipeable, and no
// stale pre-projection meta is attached.
func TestJQEmitsProjectedValueWithoutEnvelope(t *testing.T) {
	var b bytes.Buffer
	if err := Success(&b, FormatJSON, []map[string]string{{"uid": "abc-123"}}, &Meta{Count: 10, Total: 37}, ".[0].uid"); err != nil {
		t.Fatal(err)
	}
	if got := b.String(); got != "abc-123\n" {
		t.Errorf("scalar projection must print bare, got %q", got)
	}
	var b2 bytes.Buffer
	if err := Success(&b2, FormatTable, []map[string]string{{"uid": "a"}, {"uid": "b"}}, nil, ".[] | {uid}"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b2.String(), "a") || strings.Contains(b2.String(), `"ok"`) {
		t.Errorf("list projection under table must render rows, no envelope: %q", b2.String())
	}
	var b3 bytes.Buffer
	if err := Success(&b3, FormatJSON, []int{1, 2, 3}, nil, ".[] | select(. > 1)"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b3.String(), "meta") || !strings.Contains(b3.String(), "2") {
		t.Errorf("no meta may leak into a projection: %q", b3.String())
	}
}

func TestTableAndCSVRenderLists(t *testing.T) {
	var v interface{}
	_ = jsonUnmarshal(stablePage, &v)
	var tb bytes.Buffer
	if err := Success(&tb, FormatTable, v, nil, ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tb.String(), "uid") || !strings.Contains(tb.String(), "A") {
		t.Errorf("table missing cells:\n%s", tb.String())
	}
	var cb bytes.Buffer
	if err := Success(&cb, FormatCSV, v, nil, ""); err != nil {
		t.Fatal(err)
	}
	// Columns are sorted alphabetically so output is deterministic (Go map
	// iteration order is random).
	if !strings.HasPrefix(cb.String(), "title,uid\nA,a\nB,b\n") {
		t.Errorf("csv not deterministic/sorted: %q", cb.String())
	}
	// Running twice must produce byte-identical output.
	var cb2 bytes.Buffer
	_ = Success(&cb2, FormatCSV, v, nil, "")
	if cb.String() != cb2.String() {
		t.Errorf("csv differs between runs:\n%q\n%q", cb.String(), cb2.String())
	}
	var nb bytes.Buffer
	if err := Success(&nb, FormatNDJSON, v, nil, ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(nb.String(), "\n"); got != 2 {
		t.Errorf("ndjson lines = %d", got)
	}
}

func TestEmptyListRendersNoData(t *testing.T) {
	var b bytes.Buffer
	if err := Success(&b, FormatTable, []interface{}{}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(b.String()) != "No data" {
		t.Errorf("got %q", b.String())
	}
}

func jsonUnmarshal(s string, v interface{}) error { return json.Unmarshal([]byte(s), v) }

func TestJQCollectsAllGeneratorResults(t *testing.T) {
	var b bytes.Buffer
	data := []map[string]interface{}{{"n": 1}, {"n": 2}, {"n": 3}}
	if err := Success(&b, FormatJSON, data, nil, ".[] | select(.n > 1) | .n"); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(b.String()) != "[2,3]" {
		t.Errorf("generator results not collected as a bare list: %q", b.String())
	}
	var b2 bytes.Buffer
	if err := Success(&b2, FormatJSON, data, nil, ".[0].n"); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(b2.String()) != "1" {
		t.Errorf("single result should be a bare scalar: %q", b2.String())
	}
}

// A select() that matches nothing is not an error: exit 0 with No data.
func TestJQEmptyResultIsNotAnError(t *testing.T) {
	var b bytes.Buffer
	err := Success(&b, FormatJSON, []map[string]int{{"n": 1}}, nil, ".[] | select(.n > 99)")
	if err != nil {
		t.Fatalf("empty projection must not be an internal error: %v", err)
	}
	if strings.TrimSpace(b.String()) != "No data" {
		t.Errorf("got %q", b.String())
	}
}
