// Package cmd wires the command tree and the process exit contract.
//
// License: AGPL-3.0
package cmd

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	rootpkg "github.com/Bytedesk/bytedesk-cli"
	"github.com/Bytedesk/bytedesk-cli/cmd/api"
	"github.com/Bytedesk/bytedesk-cli/cmd/auth"
	"github.com/Bytedesk/bytedesk-cli/cmd/completion"
	"github.com/Bytedesk/bytedesk-cli/cmd/config"
	"github.com/Bytedesk/bytedesk-cli/cmd/kbase"
	"github.com/Bytedesk/bytedesk-cli/cmd/message"
	"github.com/Bytedesk/bytedesk-cli/cmd/ops"
	"github.com/Bytedesk/bytedesk-cli/cmd/org"
	"github.com/Bytedesk/bytedesk-cli/cmd/profile"
	"github.com/Bytedesk/bytedesk-cli/cmd/robot"
	"github.com/Bytedesk/bytedesk-cli/cmd/schema"
	"github.com/Bytedesk/bytedesk-cli/cmd/skill"
	"github.com/Bytedesk/bytedesk-cli/cmd/thread"
	"github.com/Bytedesk/bytedesk-cli/cmd/ticket"
	versioncmd "github.com/Bytedesk/bytedesk-cli/cmd/version"
	"github.com/Bytedesk/bytedesk-cli/errs"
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
	root.PersistentFlags().IntVar(&g.TimeoutSec, "timeout", 60, "per-request timeout in seconds")
	// Validate --format before any command runs: an unsupported value must be
	// a typed validation error (exit 2), never a silent fallback to JSON.
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		if _, err := output.ParseFormat(g.Format); err != nil {
			return err
		}
		return nil
	}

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
		thread.NewCommand(),
		message.NewCommand(),
		ticket.NewCommand(),
		kbase.NewCommand(),
		kbase.NewFaqCommand(),
		robot.NewCommand(),
		ops.NewVisitorCommand(),
		ops.NewAgentCommand(),
		ops.NewQueueCommand(),
		ops.NewWorkgroupCommand(),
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
		return output.Failure(os.Stderr, classify(err))
	}
	return output.ExitOK
}

// classify maps Cobra's own errors (unknown command/flag, missing required
// flag) onto the typed contract so a usage slip exits 2, not 5.
func classify(err error) error {
	if _, ok := errs.As(err); ok {
		return err
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "required flag(s)"):
		// Cobra: `required flag(s) "action" not set`
		const q = "\""
		flag := msg[strings.Index(msg, q)+1:]
		flag = flag[:strings.Index(flag, q)]
		return errs.NewValidation(errs.SubtypeMissingArgument, flag, msg)
	case strings.Contains(msg, "unknown flag"), strings.Contains(msg, "unknown shorthand flag"):
		return errs.NewValidation(errs.SubtypeInvalidArgument, "flag", msg)
	case strings.Contains(msg, "unknown command"), strings.Contains(msg, "accepts "):
		return errs.NewValidation(errs.SubtypeInvalidArgument, "command", msg)
	}
	return err
}
