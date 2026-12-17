// Package ops implements read-only service-operations commands: visitors,
// agent status, queues and workgroups.
//
// Backend facts (verified):
//   - VisitorRestController: /query/org has active HAS_VISITOR_READ; /query/uid
//     has it commented out; /query/visitorUid takes orgUid+visitorUid params.
//   - AgentStatusRestController: /agent/status/query/org has active
//     HAS_AGENT_STATUS_READ. Status *update* is a write (P2) and the enum must
//     be read from the server, not hard-coded.
//   - QueueRestController: /query/org, /query/uid (active QUEUE_READ),
//     /query/queuing and /agent/stats (annotation present but not active).
//   - WorkgroupRestController: /query/org behind active WORKGROUP_READ.
//
// License: AGPL-3.0
package ops

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

var (
	visitorListSpec = cmdutil.ReadSpec{
		Path:       "visitor.list",
		Summary:    "List visitors of the current organization",
		Method:     "GET",
		Endpoint:   "/api/v1/visitor/query/org",
		Permission: "VISITOR_READ",
		Paginated:  true,
		Flags:      []catalog.Flag{{Name: "nickname", Type: "string", Description: "filter by nickname"}, {Name: "page-all", Type: "bool", Description: "fetch every page"}},
	}
	visitorGetSpec = cmdutil.ReadSpec{
		Path:     "visitor.get",
		Summary:  "Get one visitor by internal uid, or by organization + visitor uid",
		Method:   "GET",
		Endpoint: "/api/v1/visitor/query/uid",
		// /query/uid's @PreAuthorize is commented out on the server; no Permission declared.
		Flags: []catalog.Flag{
			{Name: "uid", Type: "string", Description: "internal visitor uid"},
			{Name: "org", Type: "string", Description: "organization uid (with --visitor)"},
			{Name: "visitor", Type: "string", Description: "visitor uid (with --org); switches to /query/visitorUid"},
		},
	}
	agentStatusListSpec = cmdutil.ReadSpec{
		Path:       "agent.status.list",
		Summary:    "List agent status for the current organization",
		Method:     "GET",
		Endpoint:   "/api/v1/agent/status/query/org",
		Permission: "AGENT_STATUS_READ",
		Paginated:  true,
		Flags:      []catalog.Flag{{Name: "page-all", Type: "bool", Description: "fetch every page"}},
	}
	queueListSpec = cmdutil.ReadSpec{
		Path:       "queue.list",
		Summary:    "List queues of the current organization",
		Method:     "GET",
		Endpoint:   "/api/v1/queue/query/org",
		Permission: "QUEUE_READ",
		Paginated:  true,
		Flags:      []catalog.Flag{{Name: "page-all", Type: "bool", Description: "fetch every page"}},
	}
	queueGetSpec = cmdutil.ReadSpec{
		Path:       "queue.get",
		Summary:    "Get one queue by uid",
		Method:     "GET",
		Endpoint:   "/api/v1/queue/query/uid",
		Permission: "QUEUE_READ",
		Flags:      []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "queue uid"}},
	}
	queueStatsSpec = cmdutil.ReadSpec{
		Path:      "queue.stats",
		Summary:   "Queue statistics for the current agent",
		Method:    "GET",
		Endpoint:  "/api/v1/queue/agent/stats",
		AvoidWhen: "You need the list of waiting visitors; use queue queuing",
		// The endpoint takes @RequestParam agentUid; the CLI resolves the
		// current user from /user/profile (a read, disclosed in dry-run).
		NeedsCurrentUser: true,
	}
	queueQueuingSpec = cmdutil.ReadSpec{
		Path:     "queue.queuing",
		Summary:  "Visitors currently waiting in queues",
		Method:   "GET",
		Endpoint: "/api/v1/queue/query/queuing",
	}
	// visitorNoteSpec and visitorTagsSpec target different endpoints: the server's
	// update() only sets note (tags are deliberately ignored there) and
	// updateTagList() replaces the whole tag list. Both are medium-risk writes
	// behind active VISITOR_UPDATE.
	visitorNoteSpec = cmdutil.WriteSpec{
		Path: "visitor.update", Summary: "Set the note on a visitor", Method: "POST", Endpoint: "/api/v1/visitor/update", Permission: "VISITOR_UPDATE",
		Safety: catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskMedium, Confirmation: catalog.ConfirmNotRequired, Idempotency: catalog.IdempotencySafe},
		Flags:  []catalog.Flag{{Name: "uid", Type: "string", Required: true}, {Name: "note", Type: "string", Required: true, Description: "note text"}},
	}
	visitorTagsSpec = cmdutil.WriteSpec{
		Path: "visitor.tags", Summary: "Replace a visitor's tag list (full list, comma-separated)", Method: "POST", Endpoint: "/api/v1/visitor/update/tagList", Permission: "VISITOR_UPDATE",
		AvoidWhen: "You want to add one tag without knowing the others — read the visitor first; this replaces the whole list",
		Safety:    catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskMedium, Confirmation: catalog.ConfirmNotRequired, Idempotency: catalog.IdempotencySafe},
		Flags:     []catalog.Flag{{Name: "uid", Type: "string", Required: true}, {Name: "tags", Type: "string", Required: true, Description: "comma-separated full tag list"}},
	}
	// queueUnrepliedSpec marks every unreplied thread as replied for the agent.
	// Broad effect, not idempotent in any useful sense (it touches N threads),
	// so it is high / user_required.
	queueUnrepliedSpec = cmdutil.WriteSpec{
		Path: "queue.unreplied", Summary: "Mark all unreplied threads as replied", Method: "POST", Endpoint: "/api/v1/queue/update/unreplied/replied/all",
		AvoidWhen: "The user has not explicitly asked to mark everything replied",
		Safety:    catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskHigh, Confirmation: catalog.ConfirmUserRequired, Idempotency: catalog.IdempotencyUnsafe},
		Flags:     []catalog.Flag{{Name: "replied-all", Type: "bool", Required: true, Description: "must be true; exists so the intent is explicit in argv"}},
	}
	workgroupListSpec = cmdutil.ReadSpec{
		Path:       "workgroup.list",
		Summary:    "List workgroups of the current organization",
		Method:     "GET",
		Endpoint:   "/api/v1/workgroup/query/org",
		Permission: "WORKGROUP_READ",
		Paginated:  true,
		Flags:      []catalog.Flag{{Name: "name", Type: "string", Description: "filter by name"}, {Name: "page-all", Type: "bool", Description: "fetch every page"}},
	}
)

func init() {
	visitorListSpec.Register()
	visitorGetSpec.Register()
	agentStatusListSpec.Register()
	queueListSpec.Register()
	queueGetSpec.Register()
	queueStatsSpec.Register()
	queueQueuingSpec.Register()
	workgroupListSpec.Register()
	visitorNoteSpec.Register()
	visitorTagsSpec.Register()
	queueUnrepliedSpec.Register()
}

// NewVisitorCommand builds `bytedesk visitor`.
func NewVisitorCommand() *cobra.Command {
	c := &cobra.Command{Use: "visitor", Short: "Read visitors"}
	var nickname string
	list := &cobra.Command{
		Use:   "list [--nickname n] [--page-all]",
		Short: visitorListSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return visitorListSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "nickname", nickname)
				return q, nil
			})
		},
	}
	list.Flags().StringVar(&nickname, "nickname", "", "filter by nickname")

	var uid, org, visitor string
	get := &cobra.Command{
		Use:   "get (--uid <uid> | --org <uid> --visitor <uid>)",
		Short: visitorGetSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			byPair := org != "" || visitor != ""
			if uid == "" && !byPair {
				return cmdutil.ErrOneOf("visitor get", "--uid", "--org + --visitor")
			}
			if uid != "" && byPair {
				return cmdutil.ErrMutuallyExclusive("--uid", "--org/--visitor")
			}
			if byPair && (org == "" || visitor == "") {
				return cmdutil.ErrOneOf("visitor get", "--org", "--visitor")
			}
			spec := visitorGetSpec
			if byPair {
				spec.Endpoint = "/api/v1/visitor/query/visitorUid"
			}
			return spec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "uid", uid)
				cmdutil.SetIf(q, "orgUid", org)
				cmdutil.SetIf(q, "visitorUid", visitor)
				return q, nil
			})
		},
	}
	get.Flags().StringVar(&uid, "uid", "", "internal visitor uid")
	get.Flags().StringVar(&org, "org", "", "organization uid")
	get.Flags().StringVar(&visitor, "visitor", "", "visitor uid")
	var noteUID, note string
	update := &cobra.Command{
		Use:   "update --uid <uid> --note <text>",
		Short: visitorNoteSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return visitorNoteSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (interface{}, string, error) {
				if noteUID == "" {
					return nil, "", cmdutil.RequireUID("visitor update")
				}
				return map[string]interface{}{"uid": noteUID, "note": note}, "visitor update note " + noteUID, nil
			})
		},
	}
	update.Flags().StringVar(&noteUID, "uid", "", "visitor uid")
	update.Flags().StringVar(&note, "note", "", "note text")
	_ = update.MarkFlagRequired("uid")
	_ = update.MarkFlagRequired("note")

	var tagsUID, tags string
	tagCmd := &cobra.Command{
		Use:   "tags --uid <uid> --tags a,b,c",
		Short: visitorTagsSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return visitorTagsSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (interface{}, string, error) {
				if tagsUID == "" {
					return nil, "", cmdutil.RequireUID("visitor tags")
				}
				list := splitCSV(tags)
				if len(list) == 0 {
					return nil, "", errs.NewValidation(errs.SubtypeInvalidArgument, "tags", "give the full comma-separated list; pass an empty string only if you mean to clear every tag")
				}
				return map[string]interface{}{"uid": tagsUID, "tagList": list}, fmt.Sprintf("visitor replace tags %s (%d)", tagsUID, len(list)), nil
			})
		},
	}
	tagCmd.Flags().StringVar(&tagsUID, "uid", "", "visitor uid")
	tagCmd.Flags().StringVar(&tags, "tags", "", "comma-separated full tag list")
	_ = tagCmd.MarkFlagRequired("uid")
	_ = tagCmd.MarkFlagRequired("tags")
	c.AddCommand(list, get, update, tagCmd)
	return c
}

// splitCSV splits a comma-separated list, trimming blanks and dropping empties.
func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// NewAgentCommand builds `bytedesk agent` (status list only in P1).
func NewAgentCommand() *cobra.Command {
	c := &cobra.Command{Use: "agent", Short: "Agent commands"}
	status := &cobra.Command{Use: "status", Short: "Agent status"}
	list := &cobra.Command{
		Use:   "list [--page-all]",
		Short: agentStatusListSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return agentStatusListSpec.Run(cmd.Context(), cmd.OutOrStdout(), nil)
		},
	}
	status.AddCommand(list)
	c.AddCommand(status)
	return c
}

// NewQueueCommand builds `bytedesk queue`.
func NewQueueCommand() *cobra.Command {
	c := &cobra.Command{Use: "queue", Short: "Read queues"}
	var uid string
	get := &cobra.Command{
		Use:   "get --uid <uid>",
		Short: queueGetSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return queueGetSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				return url.Values{"uid": {uid}}, nil
			})
		},
	}
	get.Flags().StringVar(&uid, "uid", "", "queue uid")
	_ = get.MarkFlagRequired("uid")
	list := &cobra.Command{
		Use:   "list [--page-all]",
		Short: queueListSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return queueListSpec.Run(cmd.Context(), cmd.OutOrStdout(), nil)
		},
	}
	var statsAgent string
	stats := &cobra.Command{
		Use:   "stats [--agent <uid>]",
		Short: queueStatsSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return queueStatsSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				agent := statsAgent
				if agent == "" {
					var err error
					if agent, err = f.CurrentUserID(ctx); err != nil {
						return nil, err
					}
				}
				return url.Values{"agentUid": {agent}}, nil
			})
		},
	}
	stats.Flags().StringVar(&statsAgent, "agent", "", "agent uid (default: current user)")
	queuing := &cobra.Command{
		Use:   "queuing",
		Short: queueQueuingSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return queueQueuingSpec.Run(cmd.Context(), cmd.OutOrStdout(), nil)
		},
	}
	var repliedAll bool
	unreplied := &cobra.Command{
		Use:   "unreplied --replied-all",
		Short: queueUnrepliedSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !repliedAll {
				return errs.NewValidation(errs.SubtypeMissingArgument, "replied-all", "--replied-all must be passed explicitly; this marks every unreplied thread as replied")
			}
			return queueUnrepliedSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (interface{}, string, error) {
				return map[string]interface{}{}, "queue mark all unreplied threads as replied", nil
			})
		},
	}
	unreplied.Flags().BoolVar(&repliedAll, "replied-all", false, "must be true; marks every unreplied thread as replied")
	c.AddCommand(list, get, stats, queuing, unreplied)
	return c
}

// NewWorkgroupCommand builds `bytedesk workgroup`.
func NewWorkgroupCommand() *cobra.Command {
	c := &cobra.Command{Use: "workgroup", Short: "Read workgroups"}
	var name string
	list := &cobra.Command{
		Use:   "list [--name n] [--page-all]",
		Short: workgroupListSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return workgroupListSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "name", name)
				return q, nil
			})
		},
	}
	list.Flags().StringVar(&name, "name", "", "filter by name")
	c.AddCommand(list)
	return c
}
