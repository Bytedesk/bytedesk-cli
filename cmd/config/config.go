// Package config manages the local, non-sensitive configuration file.
//
// License: AGPL-3.0
package config

import (
	"strings"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/core"
	"github.com/spf13/cobra"
)

// NewCommand builds `bytedesk config`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "config",
		Short: "Manage local configuration (non-sensitive only)",
	}
	c.AddCommand(newInitCommand(), newSetCommand(), newGetCommand(), newListCommand())
	return c
}

func newInitCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Create the config directory and an empty config",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.Load()
			if err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			if err := cfg.Save(); err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			p, _ := core.Path()
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{"path": p, "profiles": len(cfg.Profiles)}, nil)
		},
	}
}

// settable are the non-sensitive keys allowed via config set.
var settable = map[string]bool{
	"allowInsecureLoopback": true,
}

func newSetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a non-sensitive config value",
		Long: `Set a non-sensitive config value.

Allowed keys:
  allowInsecureLoopback  true|false   permit http:// for loopback hosts

Credentials are never stored here; use ` + "`bytedesk auth login`" + `.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key, value := args[0], args[1]
			if !settable[key] {
				return errs.NewValidation(errs.SubtypeInvalidArgument, "key", "unknown or sensitive key "+key+"; allowed: allowInsecureLoopback")
			}
			cfg, err := core.Load()
			if err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			switch key {
			case "allowInsecureLoopback":
				b, err := parseBool(value)
				if err != nil {
					return err
				}
				cfg.AllowInsecureLoopback = b
			}
			if err := cfg.Save(); err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{"key": key, "value": value}, nil)
		},
	}
}

func newGetCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Get a config value",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.Load()
			if err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			v, ok := cfgValue(cfg, args[0])
			if !ok {
				return errs.NewValidation(errs.SubtypeInvalidArgument, "key", "unknown key "+args[0])
			}
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{"key": args[0], "value": v}, nil)
		},
	}
}

func newListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List non-sensitive configuration",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := core.Load()
			if err != nil {
				return errs.NewConfig(errs.SubtypeInvalidConfig, err.Error())
			}
			p, _ := core.Path()
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{
				"path":                  p,
				"currentProfile":        cfg.CurrentProfile,
				"profiles":              cfg.SortedProfileNames(),
				"allowInsecureLoopback": cfg.AllowInsecureLoopback,
			}, nil)
		},
	}
}

func cfgValue(cfg *core.Config, key string) (interface{}, bool) {
	switch key {
	case "currentProfile":
		return cfg.CurrentProfile, true
	case "allowInsecureLoopback":
		return cfg.AllowInsecureLoopback, true
	case "profiles":
		return cfg.SortedProfileNames(), true
	}
	return nil, false
}

func parseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	}
	return false, errs.NewValidation(errs.SubtypeInvalidArgument, "value", "expected true|false, got "+s)
}
