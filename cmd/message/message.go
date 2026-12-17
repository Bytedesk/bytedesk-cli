// Package message implements read-only message commands.
//
// Backend facts (verified): GET /message/thread/uid lists a thread's messages
// (MessageRequest.threadUid), /message/thread/topic lists a topic's,
// /message/query/uid fetches one, and /message/unread/count is served by
// MessageUnreadRestController behind HAS_MESSAGE_UNREAD_READ. The first three
// have their @PreAuthorize commented out. Message send is intentionally absent:
// the only endpoint is an internal protobuf-JSON passthrough, not a contract.
//
// License: AGPL-3.0
package message

import (
	"context"
	"net/url"

	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

var (
	listSpec = cmdutil.ReadSpec{
		Path:      "message.list",
		Summary:   "List the messages of a conversation (by thread uid or topic)",
		UseWhen:   "You need the message history of a thread",
		AvoidWhen: "You want to send a message — message send is not available in this release",
		Method:    "GET",
		Endpoint:  "/api/v1/message/thread/uid",
		Paginated: true,
		Flags: []catalog.Flag{
			{Name: "thread", Type: "string", Description: "thread uid (default view)"},
			{Name: "topic", Type: "string", Description: "topic uid; switches to the topic message endpoint"},
			{Name: "page-all", Type: "bool", Description: "fetch every page"},
		},
		Examples: []string{"bytedesk message list --thread <uid> --page-all"},
	}
	getSpec = cmdutil.ReadSpec{
		Path:     "message.get",
		Summary:  "Get one message by uid",
		Method:   "GET",
		Endpoint: "/api/v1/message/query/uid",
		Flags:    []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "message uid"}},
	}
	unreadSpec = cmdutil.ReadSpec{
		Path:       "message.unread",
		Summary:    "Total unread message count for the current user",
		Method:     "GET",
		Endpoint:   "/api/v1/message/unread/count",
		Permission: "MESSAGE_UNREAD_READ",
	}
)

func init() {
	listSpec.Register()
	getSpec.Register()
	unreadSpec.Register()
}

// NewCommand builds `bytedesk message`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "message",
		Short: "Read messages",
		Long: `Read messages.

Sending messages (message send) is deliberately not available in this release:
the only backend endpoint is an internal passthrough meant as a WebSocket
fallback, not a stable contract.`,
	}
	c.AddCommand(newListCommand(), newGetCommand(), newUnreadCommand())
	return c
}

func newListCommand() *cobra.Command {
	var thread, topic string
	cmd := &cobra.Command{
		Use:   "list (--thread <uid> | --topic <uid>) [--page-all]",
		Short: listSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if thread == "" && topic == "" {
				return cmdutil.ErrOneOf("message list", "--thread", "--topic")
			}
			if thread != "" && topic != "" {
				return cmdutil.ErrMutuallyExclusive("--thread", "--topic")
			}
			spec := listSpec
			if topic != "" {
				spec.Endpoint = "/api/v1/message/thread/topic"
			}
			return spec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "threadUid", thread)
				cmdutil.SetIf(q, "topic", topic)
				return q, nil
			})
		},
	}
	cmd.Flags().StringVar(&thread, "thread", "", "thread uid")
	cmd.Flags().StringVar(&topic, "topic", "", "topic uid")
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
	cmd.Flags().StringVar(&uid, "uid", "", "message uid")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}

func newUnreadCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "unread",
		Short: unreadSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return unreadSpec.Run(cmd.Context(), cmd.OutOrStdout(), nil)
		},
	}
}
