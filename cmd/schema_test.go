// License: AGPL-3.0
package cmd

import (
	"encoding/json"
	"sort"
	"testing"

	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
)

// TestSchemaSnapshot pins the catalog. Any change to a command's path, safety,
// endpoint or permission must be a deliberate edit here so it gets reviewed:
// the schema is the contract agents introspect.
func TestSchemaSnapshot(t *testing.T) {
	type row struct {
		Path, Effect, Confirmation, Method, Endpoint, Permission string
		Paginated                                                bool
	}
	var rows []row
	for _, s := range catalog.All() {
		r := row{Path: s.Path, Effect: string(s.Safety.Effect), Confirmation: string(s.Safety.Confirmation), Paginated: s.Paginated}
		if s.Endpoint != nil {
			r.Method, r.Endpoint, r.Permission = s.Endpoint.Method, s.Endpoint.Path, s.Endpoint.Permission
		}
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	got, _ := json.MarshalIndent(rows, "", "  ")

	want := []row{
		{"agent.status.list", "read", "not_required", "GET", "/api/v1/agent/status/query/org", "AGENT_STATUS_READ", true},
		{"api", "write", "user_required", "", "", "", false},
		{"faq.create", "write", "not_required", "POST", "/api/v1/faq/create", "FAQ_CREATE", false},
		{"faq.delete", "destructive", "user_required", "POST", "/api/v1/faq/delete", "FAQ_DELETE", false},
		{"faq.get", "read", "not_required", "GET", "/api/v1/faq/query/uid", "FAQ_READ", false},
		{"faq.list", "read", "not_required", "GET", "/api/v1/faq/query/org", "FAQ_READ", true},
		{"faq.update", "write", "not_required", "POST", "/api/v1/faq/update", "FAQ_UPDATE", false},
		{"kbase.create", "write", "not_required", "POST", "/api/v1/kbase/create", "KBASE_CREATE", false},
		{"kbase.delete", "destructive", "user_required", "POST", "/api/v1/kbase/delete", "KBASE_DELETE", false},
		{"kbase.get", "read", "not_required", "GET", "/api/v1/kbase/query/uid", "KBASE_READ", false},
		{"kbase.list", "read", "not_required", "GET", "/api/v1/kbase/query/org", "KBASE_READ", true},
		{"kbase.update", "write", "not_required", "POST", "/api/v1/kbase/update", "KBASE_UPDATE", false},
		{"message.get", "read", "not_required", "GET", "/api/v1/message/query/uid", "", false},
		{"message.list", "read", "not_required", "GET", "/api/v1/message/thread/uid", "", true},
		{"message.unread", "read", "not_required", "GET", "/api/v1/message/unread/count", "MESSAGE_UNREAD_READ", false},
		{"org.leave", "destructive", "user_required", "POST", "/api/v1/user/leave/organization", "", false},
		{"org.list", "read", "not_required", "GET", "/api/v1/user/organizations", "", false},
		{"org.switch", "write", "user_required", "POST", "/api/v1/user/switch/organization", "", false},
		{"queue.get", "read", "not_required", "GET", "/api/v1/queue/query/uid", "QUEUE_READ", false},
		{"queue.list", "read", "not_required", "GET", "/api/v1/queue/query/org", "QUEUE_READ", true},
		{"queue.queuing", "read", "not_required", "GET", "/api/v1/queue/query/queuing", "", false},
		{"queue.stats", "read", "not_required", "GET", "/api/v1/queue/agent/stats", "", false},
		{"queue.unreplied", "write", "user_required", "POST", "/api/v1/queue/update/unreplied/replied/all", "", false},
		{"robot.create", "write", "not_required", "POST", "/api/v1/robot/create", "ROBOT_CREATE", false},
		{"robot.delete", "destructive", "user_required", "POST", "/api/v1/robot/delete", "ROBOT_DELETE", false},
		{"robot.get", "read", "not_required", "GET", "/api/v1/robot/query/uid", "ROBOT_READ", false},
		{"robot.kb", "write", "not_required", "POST", "/api/v1/robot/update/kbUid", "ROBOT_UPDATE", false},
		{"robot.list", "read", "not_required", "GET", "/api/v1/robot/query/org", "ROBOT_READ", true},
		{"robot.model", "write", "not_required", "POST", "/api/v1/robot/update/model", "ROBOT_UPDATE", false},
		{"robot.prompt", "write", "not_required", "POST", "/api/v1/robot/update/prompt/text", "ROBOT_UPDATE", false},
		{"robot.update", "write", "not_required", "POST", "/api/v1/robot/update", "ROBOT_UPDATE", false},
		{"thread.get", "read", "not_required", "GET", "/api/v1/thread/query/uid", "", false},
		{"thread.hide", "write", "not_required", "POST", "/api/v1/thread/update/hide", "", false},
		{"thread.list", "read", "not_required", "GET", "/api/v1/thread/query", "", true},
		{"thread.mute", "write", "not_required", "POST", "/api/v1/thread/update/mute", "", false},
		{"thread.star", "write", "not_required", "POST", "/api/v1/thread/update/star", "", false},
		{"thread.top", "write", "not_required", "POST", "/api/v1/thread/update/top", "", false},
		{"thread.topic", "read", "not_required", "GET", "/api/v1/thread/query/topic/owner", "", false},
		{"thread.topics", "read", "not_required", "GET", "/api/v1/thread/query/topic", "", true},
		{"ticket.action", "write", "user_required", "POST", "/api/v1/ticket/workflow/action", "TICKET_UPDATE", false},
		{"ticket.actions", "read", "not_required", "GET", "/api/v1/ticket/workflow/actions", "TICKET_READ", false},
		{"ticket.close", "write", "user_required", "POST", "/api/v1/ticket/workflow/action", "TICKET_UPDATE", false},
		{"ticket.comment.list", "read", "not_required", "GET", "/api/v1/ticket_comment/query/ticket", "TICKET_COMMENT_READ", true},
		{"ticket.get", "read", "not_required", "GET", "/api/v1/ticket/query/uid", "TICKET_READ", false},
		{"ticket.history", "read", "not_required", "GET", "/api/v1/ticket/history/activity", "TICKET_READ", false},
		{"ticket.list", "read", "not_required", "GET", "/api/v1/ticket/query", "TICKET_READ", true},
		{"ticket.stats", "read", "not_required", "GET", "/api/v1/ticket/count/status", "TICKET_READ", false},
		{"visitor.get", "read", "not_required", "GET", "/api/v1/visitor/query/uid", "", false},
		{"visitor.list", "read", "not_required", "GET", "/api/v1/visitor/query/org", "VISITOR_READ", true},
		{"visitor.tags", "write", "not_required", "POST", "/api/v1/visitor/update/tagList", "VISITOR_UPDATE", false},
		{"visitor.update", "write", "not_required", "POST", "/api/v1/visitor/update", "VISITOR_UPDATE", false},
		{"workgroup.list", "read", "not_required", "GET", "/api/v1/workgroup/query/org", "WORKGROUP_READ", true},
	}
	wb, _ := json.MarshalIndent(want, "", "  ")
	if string(got) != string(wb) {
		t.Errorf("catalog snapshot changed.\n--- got ---\n%s\n--- want ---\n%s\nIf the change is intended, update the snapshot in schema_test.go.", got, wb)
	}
}

// Invariants every declared command must satisfy, independent of the snapshot.
// Commands are classified by their declared effect, not by name.
func TestCatalogInvariants(t *testing.T) {
	for _, s := range catalog.All() {
		isRead := s.Safety.Effect == catalog.EffectRead
		if s.Path == "api" {
			continue // the raw escape hatch is declared as the worst-case write
		}
		if isRead {
			if s.Safety != catalog.ReadOnly {
				t.Errorf("%s: read commands must use catalog.ReadOnly, got %+v", s.Path, s.Safety)
			}
			if s.Endpoint == nil || s.Endpoint.Method != "GET" {
				t.Errorf("%s: read commands must be GET with an endpoint", s.Path)
			}
			continue
		}
		// Writes: must be a mutating method, must declare dry-run, and must
		// never be GET.
		if s.Endpoint == nil {
			t.Errorf("%s: write commands need an endpoint", s.Path)
			continue
		}
		switch s.Endpoint.Method {
		case "POST", "PUT", "PATCH", "DELETE":
		default:
			t.Errorf("%s: a write must use a mutating method, got %s", s.Path, s.Endpoint.Method)
		}
		if !s.DryRun {
			t.Errorf("%s: write commands must declare dryRun", s.Path)
		}
		if s.Safety.Effect == catalog.EffectDestructive && s.Safety.Confirmation != catalog.ConfirmUserRequired {
			t.Errorf("%s: destructive commands must require confirmation", s.Path)
		}
	}
}
