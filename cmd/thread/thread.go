// Package thread implements read-only conversation commands.
//
// Backend facts (verified against ThreadRestController): GET /query and
// /query/user are aliases for the current user's threads; /query/org is the
// organization-wide view; /query/uid fetches one; /query/topic and
// /query/topic/owner list topic threads. Every @PreAuthorize on these methods
// is commented out, so the catalog carries no Permission and the CLI gate is
// the only confirmation layer (not an authorization boundary).
//
// License: AGPL-3.0
package thread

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
	listSpec = cmdutil.ReadSpec{
		Path:      "thread.list",
		Summary:   "List conversations (threads) for the current user or the whole organization",
		UseWhen:   "You need an overview of conversations, optionally filtered by status or owner",
		AvoidWhen: "You already know the thread uid; use thread get instead of listing",
		Method:    "GET",
		// Default endpoint is the current-user view; --org switches to /query/org.
		Endpoint:  "/api/v1/thread/query",
		Paginated: true,
		Flags: []catalog.Flag{
			{Name: "org", Type: "bool", Description: "list the whole organization instead of only the current user's threads"},
			{Name: "status", Type: "string", Description: "filter by thread status, e.g. STARTED / CLOSED (server enum)"},
			{Name: "owner-uid", Type: "string", Description: "filter by the uid of the agent who owns the thread"},
			{Name: "page-all", Type: "bool", Description: "fetch every page (honours --page-limit)"},
		},
		Examples: []string{
			"bytedesk --format table thread list --status STARTED",
			"bytedesk thread list --org --page-all",
		},
	}
	getSpec = cmdutil.ReadSpec{
		Path:     "thread.get",
		Summary:  "Get one conversation by uid",
		UseWhen:  "You have a thread uid and need its detail",
		Method:   "GET",
		Endpoint: "/api/v1/thread/query/uid",
		Flags:    []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "thread uid"}},
		Examples: []string{"bytedesk thread get --uid <uid>"},
	}
	topicsSpec = cmdutil.ReadSpec{
		Path:      "thread.topics",
		Summary:   "List topic conversations for the current user",
		UseWhen:   "You need group/topic threads rather than one-to-one ones",
		Method:    "GET",
		Endpoint:  "/api/v1/thread/query/topic",
		Paginated: true,
		Flags:     []catalog.Flag{{Name: "page-all", Type: "bool", Description: "fetch every page"}},
	}
	// /query/topic/owner answers with ONE ThreadResponse: the current user's
	// thread inside the given topic (404 when none). It is not a page.
	topicOwnerSpec = cmdutil.ReadSpec{
		Path:      "thread.topic",
		Summary:   "Get the current user's conversation inside one topic",
		UseWhen:   "You have a topic uid and want the current user's thread for it",
		AvoidWhen: "You want all topic threads; use `thread topics`",
		Method:    "GET",
		Endpoint:  "/api/v1/thread/query/topic/owner",
		Flags:     []catalog.Flag{{Name: "topic", Type: "string", Required: true, Description: "topic uid (server requires it)"}},
	}
	// flagSpecs are the four reversible boolean settings on a thread. They are
	// idempotent (the server sets the value, it does not toggle) and trivially
	// undone by setting the opposite value, so they are write/low/not_required.
	// The backend @PreAuthorize on these is commented out; no Permission.
	// star is Integer on the server (1/0); the others are Boolean.
	flagSpecs = []flagSpec{
		{spec: cmdutil.WriteSpec{Path: "thread.star", Summary: "Star or unstar a thread", Endpoint: "/api/v1/thread/update/star"}, field: "star", integer: true, desc: "1 to star, 0 to unstar"},
		{spec: cmdutil.WriteSpec{Path: "thread.mute", Summary: "Mute or unmute a thread", Endpoint: "/api/v1/thread/update/mute"}, field: "mute", desc: "true to mute, false to unmute"},
		{spec: cmdutil.WriteSpec{Path: "thread.top", Summary: "Pin or unpin a thread to the top", Endpoint: "/api/v1/thread/update/top"}, field: "top", desc: "true to pin, false to unpin"},
		{spec: cmdutil.WriteSpec{Path: "thread.hide", Summary: "Hide or unhide a thread", Endpoint: "/api/v1/thread/update/hide"}, field: "hide", desc: "true to hide, false to unhide"},
	}
)

// flagSpec pairs a WriteSpec with the ThreadRequest field it sets.
type flagSpec struct {
	spec    cmdutil.WriteSpec
	field   string
	integer bool
	desc    string
}

func init() {
	listSpec.Register()
	getSpec.Register()
	topicsSpec.Register()
	topicOwnerSpec.Register()
	for i := range flagSpecs {
		fs := &flagSpecs[i]
		fs.spec.Method = "POST"
		fs.spec.Safety = catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskLow, Confirmation: catalog.ConfirmNotRequired, Idempotency: catalog.IdempotencySafe}
		fs.spec.AvoidWhen = "You want to close the thread; closing is a workflow action not available in this release"
		fs.spec.Flags = []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "thread uid"}, {Name: "value", Type: "string", Required: true, Description: fs.desc}}
		fs.spec.Examples = []string{"bytedesk thread " + fs.field + " --uid <uid> --value " + map[bool]string{true: "1", false: "true"}[fs.integer]}
		fs.spec.Register()
	}
}

// NewCommand builds `bytedesk thread`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "thread",
		Short: "Read conversations (threads)",
	}
	c.AddCommand(newListCommand(), newGetCommand(), newTopicsCommand(), newTopicCommand(),
		newFlagCommand(&flagSpecs[0]), newFlagCommand(&flagSpecs[1]), newFlagCommand(&flagSpecs[2]), newFlagCommand(&flagSpecs[3]))
	return c
}

// newFlagCommand builds one reversible flag setter (star/mute/top/hide).
func newFlagCommand(fs *flagSpec) *cobra.Command {
	var uid, value string
	cmd := &cobra.Command{
		Use:   fs.field + " --uid <uid> --value <v>",
		Short: fs.spec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return fs.spec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (interface{}, string, error) {
				if uid == "" {
					return nil, "", cmdutil.RequireUID("thread " + fs.field)
				}
				v, err := parseFlagValue(fs, value)
				if err != nil {
					return nil, "", err
				}
				body := map[string]interface{}{"uid": uid, fs.field: v}
				return body, fmt.Sprintf("thread %s %s = %v", fs.field, uid, v), nil
			})
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", "thread uid")
	cmd.Flags().StringVar(&value, "value", "", fs.desc)
	_ = cmd.MarkFlagRequired("uid")
	_ = cmd.MarkFlagRequired("value")
	return cmd
}

// parseFlagValue accepts true/false/1/0 and returns the JSON type the
// ThreadRequest field expects (Integer for star, Boolean otherwise).
func parseFlagValue(fs *flagSpec, raw string) (interface{}, error) {
	r := strings.ToLower(strings.TrimSpace(raw))
	var b bool
	switch r {
	case "true", "1":
		b = true
	case "false", "0":
		b = false
	default:
		return nil, errs.NewValidation(errs.SubtypeInvalidArgument, "value", fs.field+": expected true|false|1|0, got "+raw)
	}
	if fs.integer {
		if b {
			return 1, nil
		}
		return 0, nil
	}
	return b, nil
}

func newListCommand() *cobra.Command {
	var org bool
	var status, ownerUID string
	cmd := &cobra.Command{
		Use:   "list [--org] [--status s] [--owner-uid u] [--page-all]",
		Short: listSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			spec := listSpec
			if org {
				spec.Endpoint = "/api/v1/thread/query/org"
			}
			return spec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "status", status)
				cmdutil.SetIf(q, "ownerUid", ownerUID)
				return q, nil
			})
		},
	}
	f := cmd.Flags()
	f.BoolVar(&org, "org", false, "list the whole organization instead of only the current user's threads")
	f.StringVar(&status, "status", "", "filter by thread status")
	f.StringVar(&ownerUID, "owner-uid", "", "filter by owner uid")
	return cmd
}

func newGetCommand() *cobra.Command {
	var uid string
	cmd := &cobra.Command{
		Use:   "get --uid <uid>",
		Short: getSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return getSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				return url.Values{"uid": {uid}}, nil
			})
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", "thread uid")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}

func newTopicsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "topics",
		Short: topicsSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return topicsSpec.Run(cmd.Context(), cmd.OutOrStdout(), nil)
		},
	}
}

func newTopicCommand() *cobra.Command {
	var topic string
	cmd := &cobra.Command{
		Use:   "topic --topic <uid>",
		Short: topicOwnerSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return topicOwnerSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				return url.Values{"topic": {topic}}, nil
			})
		},
	}
	cmd.Flags().StringVar(&topic, "topic", "", "topic uid")
	_ = cmd.MarkFlagRequired("topic")
	return cmd
}
