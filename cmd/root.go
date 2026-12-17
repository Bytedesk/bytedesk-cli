// Package cmd wires the command tree and the process exit contract.
//
// License: AGPL-3.0
package cmd

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	rootpkg "github.com/Bytedesk/bytedesk-cli"
	"github.com/Bytedesk/bytedesk-cli/cmd/api"
	"github.com/Bytedesk/bytedesk-cli/cmd/auth"
	"github.com/Bytedesk/bytedesk-cli/cmd/completion"
	"github.com/Bytedesk/bytedesk-cli/cmd/config"
	"github.com/Bytedesk/bytedesk-cli/cmd/org"
	"github.com/Bytedesk/bytedesk-cli/cmd/profile"
	"github.com/Bytedesk/bytedesk-cli/cmd/schema"
	"github.com/Bytedesk/bytedesk-cli/cmd/skill"
	versioncmd "github.com/Bytedesk/bytedesk-cli/cmd/version"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
	"github.com/spf13/cobra"
)

// Importing the root package registers the embedded skills via its init.
var _ = rootpkg.SkillsFS

// NewRoot builds the command tree.
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "bytedesk",
		Short:         "Command line interface for bytedesk",
		Long:          "bytedesk is the command line interface for the bytedesk customer service platform.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	g := &cmdutil.G
	root.PersistentFlags().StringVar(&g.Format, "format", "json", "output format: json|pretty|table|ndjson|csv")
	root.PersistentFlags().StringVar(&g.Profile, "profile", "", "profile to use (default: current profile)")
	root.PersistentFlags().BoolVar(&g.DryRun, "dry-run", false, "preview the request without sending it")
	root.PersistentFlags().StringVar(&g.JQ, "jq", "", "jq expression applied to the output")
	root.PersistentFlags().BoolVar(&g.PageAll, "page-all", false, "fetch all pages")
	root.PersistentFlags().IntVar(&g.PageLimit, "page-limit", 100, "maximum pages to fetch with --page-all")
	root.PersistentFlags().IntVar(&g.PageDelay, "page-delay", 0, "milliseconds to wait between pages")
	root.PersistentFlags().BoolVar(&g.AllowInsecure, "allow-insecure-loopback", false, "allow http:// for loopback hosts (local development)")
	root.PersistentFlags().BoolVar(&g.Yes, "yes", false, "confirm a user_required high-risk operation")

	root.AddCommand(
		auth.NewCommand(),
		config.NewCommand(),
		profile.NewCommand(),
		org.NewCommand(),
		versioncmd.NewCommand(),
		api.NewCommand(),
		schema.NewCommand(),
		skill.NewCommand(),
		completion.NewCommand(),
	)
	return root
}

// Execute runs the CLI and returns the process exit code. Success writes to
// stdout; every failure renders the typed envelope on stderr with the exit
// code derived from its category.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	root := NewRoot()
	if err := root.ExecuteContext(ctx); err != nil {
		return output.Failure(os.Stderr, err)
	}
	return output.ExitOK
}
