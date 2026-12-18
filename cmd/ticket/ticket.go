// Package ticket implements read-only ticket commands.
//
// Backend facts (verified): all query endpoints on TicketRestController,
// TicketController and TicketCommentRestController carry an active
// HAS_TICKET_READ / HAS_TICKET_COMMENT_READ @PreAuthorize. TicketRequest
// exposes status, priority, assigneeUid, reporterUid, workgroupUid as GET
// filters and threadUid for /query/thread/uid. Ticket close/assign are not
// here: the old /close endpoint is deprecated+hidden; the workflow
// actions/action pair is the supported path and is a write concern (P2).
//
// License: AGPL-3.0
package ticket

import (
	"context"
	"fmt"
	"net/url"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

const (
	permRead   = "TICKET_READ"
	permUpdate = "TICKET_UPDATE"
)

var (
	listSpec = cmdutil.ReadSpec{
		Path:       "ticket.list",
		Summary:    "List tickets: current user's, the whole organization's, or the workbench view",
		UseWhen:    "You need an overview of tickets, optionally filtered",
		AvoidWhen:  "You know the ticket uid; use ticket get",
		Method:     "GET",
		Endpoint:   "/api/v1/ticket/query",
		Permission: permRead,
		Paginated:  true,
		Flags: []catalog.Flag{
			{Name: "org", Type: "bool", Description: "list the whole organization (/query/org)"},
			{Name: "workbench", Type: "bool", Description: "list the workbench view for the organization (/query/workbench/org)"},
			{Name: "status", Type: "string", Description: "filter by status"},
			{Name: "priority", Type: "string", Description: "filter by priority"},
			{Name: "assignee", Type: "string", Description: "filter by assignee uid"},
			{Name: "reporter", Type: "string", Description: "filter by reporter uid"},
			{Name: "workgroup", Type: "string", Description: "filter by workgroup uid"},
			{Name: "page-all", Type: "bool", Description: "fetch every page"},
		},
		Examples: []string{
			"bytedesk --format table ticket list --status OPEN --priority HIGH",
			"bytedesk ticket list --org --page-all",
		},
	}
	getSpec = cmdutil.ReadSpec{
		Path:       "ticket.get",
		Summary:    "Get one ticket by uid, or by the uid of its conversation",
		Method:     "GET",
		Endpoint:   "/api/v1/ticket/query/uid",
		Permission: permRead,
		// With --thread the server requires orgUid, resolved from /user/profile.
		NeedsCurrentOrg: true,
		Flags: []catalog.Flag{
			{Name: "uid", Type: "string", Description: "ticket uid"},
			{Name: "thread", Type: "string", Description: "thread uid; switches to /query/thread/uid (resolves orgUid)"},
		},
	}
	statsSpec = cmdutil.ReadSpec{
		Path:       "ticket.stats",
		Summary:    "Ticket counts grouped by status for the current organization",
		Method:     "GET",
		Endpoint:   "/api/v1/ticket/count/status",
		Permission: permRead,
		// The backend does not auto-scope this endpoint; orgUid is resolved
		// from /user/profile at run time (a read, disclosed in dry-run).
		NeedsCurrentOrg: true,
	}
	actionsSpec = cmdutil.ReadSpec{
		Path:       "ticket.actions",
		Summary:    "List the workflow actions currently available on a ticket",
		UseWhen:    "You intend to act on a ticket and need the valid action keys first",
		AvoidWhen:  "You want to execute an action — that is a write (P2), not this command",
		Method:     "GET",
		Endpoint:   "/api/v1/ticket/workflow/actions",
		Permission: permRead,
		Flags:      []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "ticket uid"}},
	}
	historySpec = cmdutil.ReadSpec{
		Path:       "ticket.history",
		Summary:    "Activity history of a ticket",
		Method:     "GET",
		Endpoint:   "/api/v1/ticket/history/activity",
		Permission: permRead,
		Flags:      []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "ticket uid"}},
	}
	commentsSpec = cmdutil.ReadSpec{
		Path:       "ticket.comment.list",
		Summary:    "List the comments of a ticket",
		Method:     "GET",
		Endpoint:   "/api/v1/ticket_comment/query/ticket",
		Permission: "TICKET_COMMENT_READ",
		Paginated:  true,
		Flags:      []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "ticket uid"}, {Name: "page-all", Type: "bool", Description: "fetch every page"}},
	}

	// actionSpec executes one server-discovered workflow action. The server is
	// idempotent for terminal tickets and duplicate task submissions (returns
	// the current ticket), so idempotency=safe; confirmation is still required
	// because the effect on the ticket is real.
	actionSpec = cmdutil.WriteSpec{
		Path:       "ticket.action",
		Summary:    "Execute a workflow action on a ticket (key must come from `ticket actions`)",
		UseWhen:    "`ticket actions --uid` listed the key and the user approved the action",
		AvoidWhen:  "You have not run `ticket actions` for this ticket; the valid keys depend on its current task",
		Method:     "POST",
		Endpoint:   "/api/v1/ticket/workflow/action",
		Permission: permUpdate,
		Safety: catalog.SafetySpec{
			Effect: catalog.EffectWrite, Risk: catalog.RiskHigh,
			Confirmation: catalog.ConfirmUserRequired, Idempotency: catalog.IdempotencySafe,
		},
		Flags: []catalog.Flag{
			{Name: "uid", Type: "string", Required: true, Description: "ticket uid"},
			{Name: "action", Type: "string", Required: true, Description: "action key exactly as returned by `ticket actions`"},
			{Name: "reason", Type: "string", Description: "optional reason / comment passed to the workflow"},
			{Name: "to", Type: "string", Description: "optional target uid (assignee for assign/transfer, user for delegate)"},
		},
		Examples: []string{
			"bytedesk ticket actions --uid <uid>            # discover keys first",
			"bytedesk ticket action --uid <uid> --action assign --to <agent-uid>   # exit 10",
			"bytedesk --yes ticket action --uid <uid> --action assign --to <agent-uid>",
		},
	}
	closeSpec = cmdutil.WriteSpec{
		Path:       "ticket.close",
		Summary:    "Close a ticket via its current workflow (discovers the close action; never fakes status=CLOSED)",
		UseWhen:    "The user explicitly wants the ticket closed",
		AvoidWhen:  "The ticket is still being worked on; use `ticket actions` to see what is actually available",
		Method:     "POST",
		Endpoint:   "/api/v1/ticket/workflow/action",
		Permission: permUpdate,
		Safety: catalog.SafetySpec{
			Effect: catalog.EffectWrite, Risk: catalog.RiskHigh,
			Confirmation: catalog.ConfirmUserRequired, Idempotency: catalog.IdempotencySafe,
		},
		Flags: []catalog.Flag{
			{Name: "uid", Type: "string", Required: true, Description: "ticket uid"},
			{Name: "reason", Type: "string", Description: "optional reason / comment"},
		},
		Examples: []string{
			"bytedesk ticket close --uid <uid>       # exit 10, shows which close action applies",
			"bytedesk --yes ticket close --uid <uid>",
		},
	}
)

func init() {
	listSpec.Register()
	getSpec.Register()
	statsSpec.Register()
	actionsSpec.Register()
	historySpec.Register()
	commentsSpec.Register()
	actionSpec.Register()
	closeSpec.Register()
}

// NewCommand builds `bytedesk ticket`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "ticket",
		Short: "Read tickets",
	}
	c.AddCommand(
		newListCommand(), newGetCommand(), newStatsCommand(),
		newActionsCommand(), newHistoryCommand(), newCommentCommand(),
		newActionCommand(), newCloseCommand(),
	)
	return c
}

func newListCommand() *cobra.Command {
	var org, workbench bool
	var status, priority, assignee, reporter, workgroup string
	cmd := &cobra.Command{
		Use:   "list [--org | --workbench] [--status s] [--priority p] [--assignee u] [--reporter u] [--workgroup u] [--page-all]",
		Short: listSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if org && workbench {
				return cmdutil.ErrMutuallyExclusive("--org", "--workbench")
			}
			spec := listSpec
			switch {
			case org:
				spec.Endpoint = "/api/v1/ticket/query/org"
			case workbench:
				spec.Endpoint = "/api/v1/ticket/query/workbench/org"
			}
			return spec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "status", status)
				cmdutil.SetIf(q, "priority", priority)
				cmdutil.SetIf(q, "assigneeUid", assignee)
				cmdutil.SetIf(q, "reporterUid", reporter)
				cmdutil.SetIf(q, "workgroupUid", workgroup)
				return q, nil
			})
		},
	}
	f := cmd.Flags()
	f.BoolVar(&org, "org", false, "list the whole organization")
	f.BoolVar(&workbench, "workbench", false, "list the workbench view")
	f.StringVar(&status, "status", "", "filter by status")
	f.StringVar(&priority, "priority", "", "filter by priority")
	f.StringVar(&assignee, "assignee", "", "filter by assignee uid")
	f.StringVar(&reporter, "reporter", "", "filter by reporter uid")
	f.StringVar(&workgroup, "workgroup", "", "filter by workgroup uid")
	return cmd
}

func newGetCommand() *cobra.Command {
	var uid, thread string
	cmd := &cobra.Command{
		Use:   "get (--uid <uid> | --thread <uid>)",
		Short: getSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if uid == "" && thread == "" {
				return cmdutil.ErrOneOf("ticket get", "--uid", "--thread")
			}
			if uid != "" && thread != "" {
				return cmdutil.ErrMutuallyExclusive("--uid", "--thread")
			}
			spec := getSpec
			if thread != "" {
				spec.Endpoint = "/api/v1/ticket/query/thread/uid"
			}
			return spec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "uid", uid)
				if thread != "" {
					// /query/thread/uid asserts orgUid on the server; resolve
					// the current organization (a read, disclosed in dry-run).
					org, err := f.CurrentOrg(ctx)
					if err != nil {
						return nil, err
					}
					q.Set("orgUid", org)
					q.Set("threadUid", thread)
				}
				return q, nil
			})
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", "ticket uid")
	cmd.Flags().StringVar(&thread, "thread", "", "thread uid")
	return cmd
}

func newStatsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "stats",
		Short: statsSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return statsSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				org, err := f.CurrentOrg(ctx)
				if err != nil {
					return nil, err
				}
				return url.Values{"orgUid": {org}}, nil
			})
		},
	}
}

func newActionsCommand() *cobra.Command {
	var uid string
	cmd := &cobra.Command{
		Use:   "actions --uid <uid>",
		Short: actionsSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return actionsSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				me, err := f.CurrentUserID(ctx)
				if err != nil {
					return nil, err
				}
				return url.Values{"uid": {uid}, "assigneeUid": {me}}, nil
			})
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", "ticket uid")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}

func newHistoryCommand() *cobra.Command {
	var uid string
	cmd := &cobra.Command{
		Use:   "history --uid <uid>",
		Short: historySpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return historySpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				return url.Values{"uid": {uid}}, nil
			})
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", "ticket uid")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}

func newCommentCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "comment",
		Short: "Ticket comments",
	}
	var uid string
	list := &cobra.Command{
		Use:   "list --uid <uid> [--page-all]",
		Short: commentsSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return commentsSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				return url.Values{"ticketUid": {uid}}, nil
			})
		},
	}
	list.Flags().StringVar(&uid, "uid", "", "ticket uid")
	_ = list.MarkFlagRequired("uid")
	c.AddCommand(list)
	return c
}

func newActionCommand() *cobra.Command {
	var uid, action, reason, to string
	cmd := &cobra.Command{
		Use:   "action --uid <uid> --action <key> [--reason r] [--to <uid>]",
		Short: actionSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return actionSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (interface{}, string, error) {
				if uid == "" {
					return nil, "", cmdutil.RequireUID("ticket action")
				}
				if action == "" {
					return nil, "", errs.NewValidation(errs.SubtypeMissingArgument, "action", "--action is required; run `bytedesk ticket actions --uid "+uid+"` to list valid keys")
				}
				body := map[string]interface{}{"uid": uid, "actionKey": action}
				if reason != "" {
					body["reason"] = reason
				}
				if to != "" {
					body["assigneeUid"] = to
					body["assignee"] = map[string]string{"uid": to}
				}
				// executeWorkflowAction requires an operator uid (assignee.uid or
				// assigneeUid). Without --to the operator is the current user;
				// this is a read and is disclosed in dry-run.
				if to == "" {
					me, err := f.CurrentUserID(ctx)
					if err != nil {
						return nil, "", err
					}
					body["assigneeUid"] = me
				}
				return body, "ticket " + action + " " + uid, nil
			})
		},
	}
	f := cmd.Flags()
	f.StringVar(&uid, "uid", "", "ticket uid")
	f.StringVar(&action, "action", "", "action key from `ticket actions`")
	f.StringVar(&reason, "reason", "", "reason / comment")
	f.StringVar(&to, "to", "", "target uid (assignee for assign/transfer)")
	_ = cmd.MarkFlagRequired("uid")
	// --action is validated in the build callback so the error can point at
	// `ticket actions`; Cobra's generic required-flag message would not.
	return cmd
}

// newCloseCommand discovers the close action from the server before executing.
// It never invents a key: it calls `ticket actions`, picks the entry whose
// type is "close" (preferred) or "forceClose", and uses that exact key.
func newCloseCommand() *cobra.Command {
	var uid, reason string
	cmd := &cobra.Command{
		Use:   "close --uid <uid> [--reason r]",
		Short: closeSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return closeSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (interface{}, string, error) {
				if uid == "" {
					return nil, "", cmdutil.RequireUID("ticket close")
				}
				key, label, forced, err := discoverCloseAction(cmd.Context(), f, uid)
				if err != nil {
					return nil, "", err
				}
				body := map[string]interface{}{"uid": uid, "actionKey": key}
				if reason != "" {
					body["reason"] = reason
				}
				verb := "close"
				if forced {
					verb = "force-close"
				}
				return body, fmt.Sprintf("ticket %s %s (via action %q: %s)", verb, uid, key, label), nil
			})
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", "ticket uid")
	cmd.Flags().StringVar(&reason, "reason", "", "reason / comment")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}

// clientRequest adapts to client.Request without importing client at every call.
type clientRequest = client.Request

// discoverCloseAction reads the current task's actions and returns the close
// key. This is a read, so it happens even in dry-run: the preview can then
// show exactly which action would run.
func discoverCloseAction(ctx context.Context, f *cmdutil.Factory, uid string) (key, label string, forced bool, err error) {
	// Build the params/body via the factory so dry-run still gets a client.
	c, err := f.Client()
	if err != nil {
		return "", "", false, err
	}
	me, err := f.CurrentUserID(ctx)
	if err != nil {
		return "", "", false, err
	}
	resp, err := c.Do(ctx, clientRequest{Method: "GET", Path: "/api/v1/ticket/workflow/actions", Params: url.Values{"uid": {uid}, "assigneeUid": {me}}})
	if err != nil {
		return "", "", false, err
	}
	// The server returns a LIST of tasks (a ticket may have several active
	// Flowable tasks); each task carries its own actionable flag and actions.
	type action struct {
		Key    string `json:"key"`
		Label  string `json:"label"`
		Type   string `json:"type"`
		Danger bool   `json:"danger"`
	}
	type task struct {
		TaskName   string   `json:"taskName"`
		Actionable bool     `json:"actionable"`
		Actions    []action `json:"actions"`
	}
	var tasks []task
	if err := resp.Data(&tasks); err != nil {
		return "", "", false, err
	}
	var force *action
	actionable := false
	for ti := range tasks {
		if tasks[ti].Actionable {
			actionable = true
		}
		for i := range tasks[ti].Actions {
			a := &tasks[ti].Actions[i]
			switch a.Type {
			case "close":
				return a.Key, a.Label, false, nil
			case "forceClose":
				force = a
			}
		}
	}
	if force != nil {
		return force.Key, force.Label, true, nil
	}
	if len(tasks) == 0 {
		return "", "", false, errs.NewValidation(errs.SubtypeInvalidArgument, "action", "this ticket has no active workflow task; nothing to close").WithHint("run `bytedesk ticket actions --uid " + uid + "`")
	}
	if !actionable {
		return "", "", false, errs.NewAuthorization(errs.SubtypePermissionDenied, "no active task is actionable for you; the ticket cannot be closed from here").WithHint("run `bytedesk ticket actions --uid " + uid + "`")
	}
	return "", "", false, errs.NewValidation(errs.SubtypeInvalidArgument, "action", "no close/forceClose action is available on this ticket's active tasks").WithHint("run `bytedesk ticket actions --uid " + uid + "` to see what is available")
}
