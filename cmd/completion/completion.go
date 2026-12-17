// Shell completion via Cobra's built-in generators.
//
// License: AGPL-3.0
package completion

import (
	"os"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/spf13/cobra"
)

// NewCommand builds `bytedesk completion [bash|zsh|fish|powershell]`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "completion",
		Short: "Generate shell completion script",
		Long: `Generate the autocompletion script for bytedesk for the specified shell.
See each subcommand's help for details on how to use the generated script.`,
		Args: cobra.NoArgs,
	}
	for _, sh := range []string{"bash", "zsh", "fish", "powershell"} {
		sh := sh
		c.AddCommand(&cobra.Command{
			Use:   sh,
			Short: "Generate " + sh + " completion script",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				var err error
				switch sh {
				case "bash":
					err = cmd.Root().GenBashCompletion(os.Stdout)
				case "zsh":
					err = cmd.Root().GenZshCompletion(os.Stdout)
				case "fish":
					err = cmd.Root().GenFishCompletion(os.Stdout, true)
				case "powershell":
					err = cmd.Root().GenPowerShellCompletionWithDesc(os.Stdout)
				}
				if err != nil {
					return errs.NewInternal(err.Error())
				}
				return nil
			},
		})
	}
	return c
}
