// Package schema projects the catalog without touching the network.
//
// `bytedesk schema` lists every declared command; `bytedesk schema <path>`
// dumps one spec: flags, constraints, safety, endpoint and examples.
//
// License: AGPL-3.0
package schema

import (
	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
	"github.com/spf13/cobra"
)

// NewCommand builds `bytedesk schema`.
func NewCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "schema [command]",
		Short: "Describe declared commands (flags, safety, endpoint) without a network call",
		Long: `Project the command catalog.

With no argument every declared command is listed. With a dotted command path
the full spec is printed: flags, constraints, SafetySpec (effect, risk,
confirmation, idempotency), the backend endpoint it maps to, and examples.

This never contacts the server; it is the introspection surface for agents.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				all := catalog.All()
				return cmdutil.Success(cmd.OutOrStdout(), all, &output.Meta{Count: len(all)})
			}
			spec, ok := catalog.Get(args[0])
			if !ok {
				return errs.NewValidation(errs.SubtypeInvalidArgument, "command", "unknown command "+args[0]+"; run `bytedesk schema` to list")
			}
			return cmdutil.Success(cmd.OutOrStdout(), spec, nil)
		},
	}
}
