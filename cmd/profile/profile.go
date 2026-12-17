// Package profile manages server × account profiles (non-sensitive only).
//
// License: AGPL-3.0
package profile

import (
	"fmt"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/core"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
	"github.com/Bytedesk/bytedesk-cli/internal/validate"
	"github.com/spf13/cobra"
)

// NewCommand builds `bytedesk profile`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "profile",
		Short: "Manage server and account profiles",
	}
	c.AddCommand(newAddCommand(), newUseCommand(), newListCommand(), newRemoveCommand())
	return c
}

func newAddCommand() *cobra.Command {
	var allowInsecure bool
	cmd := &cobra.Command{
		Use:   "add <name> --server <url> [--username <u>]",
		Short: "Add a profile (server × account) without storing a secret",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if name == "" {
				return errs.NewValidation(errs.SubtypeMissingArgument, "name", "profile name is required")
			}
			server, _ := cmd.Flags().GetString("server")
			username, _ := cmd.Flags().GetString("username")
			u, err := validate.ServerURL(server, allowInsecure)
			if err != nil {
				return err
			}
			cfg, err := core.Load()
			if err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			if _, exists := cfg.Profiles[name]; exists {
				return errs.NewValidation(errs.SubtypeInvalidArgument, "name", fmt.Sprintf("profile %q already exists", name))
			}
			cfg.Profiles[name] = core.Profile{Name: name, Server: u.String(), Username: username}
			if cfg.CurrentProfile == "" {
				cfg.CurrentProfile = name
			}
			// An explicit opt-in at add time is remembered so later commands can
			// actually reach the loopback server; it stays visible in `config list`
			// and can be revoked with `config set allowInsecureLoopback false`.
			if allowInsecure {
				cfg.AllowInsecureLoopback = true
			}
			if err := cfg.Save(); err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{"profile": name, "server": u.String(), "username": username, "current": cfg.CurrentProfile == name}, nil)
		},
	}
	cmd.Flags().String("server", "", "server base URL (https://...)")
	cmd.Flags().String("username", "", "username (informational; the secret is stored via `auth login`)")
	cmd.Flags().BoolVar(&allowInsecure, "allow-insecure-loopback", false, "allow http:// for loopback hosts")
	_ = cmd.MarkFlagRequired("server")
	return cmd
}

func newUseCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "use <name>",
		Short: "Switch the current profile",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.Load()
			if err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			if _, ok := cfg.Profiles[args[0]]; !ok {
				return errs.NewConfig(errs.SubtypeProfileNotFound, fmt.Sprintf("profile %q not found", args[0]))
			}
			cfg.CurrentProfile = args[0]
			if err := cfg.Save(); err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{"currentProfile": args[0]}, nil)
		},
	}
}

func newListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List profiles",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.Load()
			if err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			items := make([]map[string]interface{}, 0, len(cfg.Profiles))
			for _, n := range cfg.SortedProfileNames() {
				p := cfg.Profiles[n]
				items = append(items, map[string]interface{}{"name": p.Name, "server": p.Server, "username": p.Username, "current": n == cfg.CurrentProfile})
			}
			return cmdutil.Success(cmd.OutOrStdout(), items, &output.Meta{Count: len(items)})
		},
	}
}

func newRemoveCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <name>",
		Short: "Remove a profile from config (does not revoke its token)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.Load()
			if err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			name := args[0]
			if _, ok := cfg.Profiles[name]; !ok {
				return errs.NewConfig(errs.SubtypeProfileNotFound, fmt.Sprintf("profile %q not found", name))
			}
			delete(cfg.Profiles, name)
			if cfg.CurrentProfile == name {
				cfg.CurrentProfile = ""
			}
			if err := cfg.Save(); err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{"removed": name, "currentProfile": cfg.CurrentProfile}, nil)
		},
	}
}
