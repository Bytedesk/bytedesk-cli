// Package robot implements read-only AI-robot commands.
//
// Backend facts (verified): RobotRestController exposes /query/org and
// /query/uid behind active HAS_ROBOT_READ. Create/update/delete and the
// prompt/model/kb setters are writes (P2). create-llm-thread only creates a
// thread and is not a conversation test, so it is not surfaced either.
//
// License: AGPL-3.0
package robot

import (
	"context"
	"net/url"
	"strings"

	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

var (
	listSpec = cmdutil.ReadSpec{
		Path:       "robot.list",
		Summary:    "List AI robots of the current organization",
		Method:     "GET",
		Endpoint:   "/api/v1/robot/query/org",
		Permission: "ROBOT_READ",
		Paginated:  true,
		Flags:      []catalog.Flag{{Name: "name", Type: "string", Description: "filter by name"}, {Name: "page-all", Type: "bool", Description: "fetch every page"}},
	}
	getSpec = cmdutil.ReadSpec{
		Path:       "robot.get",
		Summary:    "Get one AI robot by uid",
		Method:     "GET",
		Endpoint:   "/api/v1/robot/query/uid",
		Permission: "ROBOT_READ",
		Flags:      []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "robot uid"}},
	}
)

var (
	robotCRUD = cmdutil.CRUDSpecs{Noun: "robot", Create: "/api/v1/robot/create", Update: "/api/v1/robot/update", Delete: "/api/v1/robot/delete", GetPath: "/api/v1/robot/query/uid",
		CreatePerm: "ROBOT_CREATE", UpdatePerm: "ROBOT_UPDATE", DeletePerm: "ROBOT_DELETE"}
)

func init() {
	listSpec.Register()
	getSpec.Register()
	robotCRUD.Register()
	promptSpec.Register()
	modelSpec.Register()
	kbSpec.Register()
}

// NewCommand builds `bytedesk robot`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "robot",
		Short: "Read AI robots",
	}
	c.AddCommand(newListCommand(), newGetCommand(),
		newCreateCommand(), newUpdateCommand(), newDeleteCommand(),
		newSetterCommand(&promptSpec, "prompt", "--text"), newSetterCommand(&modelSpec, "model", "--model"), newSetterCommand(&kbSpec, "kb", "--kb"))
	return c
}

func newCreateCommand() *cobra.Command {
	var data string
	cmd := &cobra.Command{Use: "create --data <json|@file>", Short: "Create a robot from a full JSON document", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return robotCRUD.RunCreate(cmd.Context(), cmd.OutOrStdout(), data)
		}}
	cmd.Flags().StringVar(&data, "data", "", "JSON body, or @file relative to cwd")
	_ = cmd.MarkFlagRequired("data")
	return cmd
}

func newUpdateCommand() *cobra.Command {
	var uid string
	var sets []string
	cmd := &cobra.Command{Use: "update --uid <uid> --set key=value", Short: "Update fields of a robot (reads, merges, then writes)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return robotCRUD.RunUpdate(cmd.Context(), cmd.OutOrStdout(), uid, sets)
		}}
	cmd.Flags().StringVar(&uid, "uid", "", "robot uid")
	cmd.Flags().StringArrayVar(&sets, "set", nil, "key=value (repeatable)")
	_ = cmd.MarkFlagRequired("uid")
	_ = cmd.MarkFlagRequired("set")
	return cmd
}

func newDeleteCommand() *cobra.Command {
	var uid string
	cmd := &cobra.Command{Use: "delete --uid <uid>", Short: "Delete a robot", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return robotCRUD.RunDelete(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), uid)
		}}
	cmd.Flags().StringVar(&uid, "uid", "", "robot uid")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}

// setterSpecs are the single-field robot updates. Each posts {uid, <field>}
// to a dedicated endpoint behind ROBOT_UPDATE.
var (
	promptSpec = cmdutil.WriteSpec{Path: "robot.prompt", Summary: "Set a robot's system prompt text", Method: "POST", Endpoint: "/api/v1/robot/update/prompt/text", Permission: "ROBOT_UPDATE",
		Safety: catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskMedium, Confirmation: catalog.ConfirmNotRequired, Idempotency: catalog.IdempotencySafe},
		Flags:  []catalog.Flag{{Name: "uid", Type: "string", Required: true}, {Name: "text", Type: "string", Required: true, Description: "prompt text (use @file for long prompts)"}}}
	modelSpec = cmdutil.WriteSpec{Path: "robot.model", Summary: "Set a robot's model", Method: "POST", Endpoint: "/api/v1/robot/update/model", Permission: "ROBOT_UPDATE",
		Safety: catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskMedium, Confirmation: catalog.ConfirmNotRequired, Idempotency: catalog.IdempotencySafe},
		Flags:  []catalog.Flag{{Name: "uid", Type: "string", Required: true}, {Name: "model", Type: "string", Required: true, Description: "model identifier as configured on the server"}}}
	kbSpec = cmdutil.WriteSpec{Path: "robot.kb", Summary: "Set the knowledge base attached to a robot", Method: "POST", Endpoint: "/api/v1/robot/update/kbUid", Permission: "ROBOT_UPDATE",
		Safety: catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskMedium, Confirmation: catalog.ConfirmNotRequired, Idempotency: catalog.IdempotencySafe},
		Flags:  []catalog.Flag{{Name: "uid", Type: "string", Required: true}, {Name: "kb", Type: "string", Required: true, Description: "knowledge base uid"}}}
)

// newSetterCommand builds a single-field robot setter. The body field name
// matches what the server's RobotRequest reads for that endpoint.
func newSetterCommand(spec *cmdutil.WriteSpec, name, flag string) *cobra.Command {
	var uid, value string
	cmd := &cobra.Command{
		Use:   name + " --uid <uid> " + flag + " <value>",
		Short: spec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return spec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (interface{}, string, error) {
				if uid == "" {
					return nil, "", cmdutil.RequireUID("robot " + name)
				}
				// The server reads the model from the nested llm.textModel
				// (RobotRequest has no top-level model field); prompt and
				// kbUid are top-level.
				var body map[string]interface{}
				switch name {
				case "model":
					body = map[string]interface{}{"uid": uid, "llm": map[string]interface{}{"textModel": value}}
				default:
					body = map[string]interface{}{"uid": uid, map[string]string{"prompt": "prompt", "kb": "kbUid"}[name]: value}
				}
				return body, "robot " + name + " " + uid, nil
			})
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", "robot uid")
	cmd.Flags().StringVar(&value, strings.TrimPrefix(flag, "--"), "", spec.Summary)
	_ = cmd.MarkFlagRequired("uid")
	_ = cmd.MarkFlagRequired(strings.TrimPrefix(flag, "--"))
	return cmd
}

func newListCommand() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "list [--name n] [--page-all]",
		Short: listSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return listSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "name", name)
				return q, nil
			})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "filter by name")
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
	cmd.Flags().StringVar(&uid, "uid", "", "robot uid")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}
