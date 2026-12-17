// The version command.
//
// License: AGPL-3.0
package version

import (
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/version"
	"github.com/spf13/cobra"
)

// NewCommand builds `bytedesk version`.
func NewCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the build version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{
				"version": version.Version,
				"commit":  version.Commit,
				"date":    version.Date,
			}, nil)
		},
	}
}
