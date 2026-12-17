// Package org implements organization listing, switching and leaving.
//
// Switching updates the user's currentOrganization on the server; it does
// not write anything into the JWT. Every switch therefore echoes back the
// organization the server now reports.
//
// License: AGPL-3.0
package org

import (
	"net/http"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
	"github.com/Bytedesk/bytedesk-cli/internal/risk"
	"github.com/spf13/cobra"
)

func init() {
	catalog.Register(catalog.Spec{
		Path:     "org.list",
		Summary:  "List organizations available to the current user",
		UseWhen:  "You need the organization uid before running an org-scoped command",
		Endpoint: &catalog.Endpoint{Method: "GET", Path: "/api/v1/user/organizations"},
		Safety:   catalog.ReadOnly,
		Flags:    []catalog.Flag{{Name: "page-all", Type: "bool", Description: "fetch all pages"}},
	})
	catalog.Register(catalog.Spec{
		Path:      "org.switch",
		Summary:   "Switch the current user's organization context",
		UseWhen:   "The next commands must run against a different organization",
		AvoidWhen: "You are unsure which uid; run org list first",
		Endpoint:  &catalog.Endpoint{Method: "POST", Path: "/api/v1/user/switch/organization"},
		Safety: catalog.SafetySpec{
			Effect: catalog.EffectWrite, Risk: catalog.RiskMedium,
			Confirmation: catalog.ConfirmUserRequired, Idempotency: catalog.IdempotencySafe,
		},
		DryRun: true,
		Flags:  []catalog.Flag{{Name: "org", Type: "string", Required: true, Description: "organization uid"}},
	})
	catalog.Register(catalog.Spec{
		Path:      "org.leave",
		Summary:   "Leave an organization (removes membership)",
		AvoidWhen: "You only want to switch context; use org switch",
		Endpoint:  &catalog.Endpoint{Method: "POST", Path: "/api/v1/user/leave/organization"},
		Safety: catalog.SafetySpec{
			Effect: catalog.EffectDestructive, Risk: catalog.RiskHigh,
			Confirmation: catalog.ConfirmUserRequired, Idempotency: catalog.IdempotencyUnsafe,
		},
		DryRun: true,
		Flags:  []catalog.Flag{{Name: "org", Type: "string", Required: true, Description: "organization uid"}},
	})
}

// NewCommand builds `bytedesk org`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "org",
		Short: "List and switch organizations",
	}
	c.AddCommand(newListCommand(), newSwitchCommand(), newLeaveCommand())
	return c
}

func newListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List organizations available to the current user",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			f, err := cmdutil.New()
			if err != nil {
				return err
			}
			c, err := f.Client()
			if err != nil {
				return err
			}
			resp, err := c.Do(cmd.Context(), client.Request{Method: http.MethodGet, Path: "/api/v1/user/organizations"})
			if err != nil {
				return err
			}
			var data interface{}
			if err := resp.Data(&data); err != nil {
				return err
			}
			return cmdutil.Success(cmd.OutOrStdout(), data, outputMeta(data))
		},
	}
}

func newSwitchCommand() *cobra.Command {
	var orgUID string
	cmd := &cobra.Command{
		Use:   "switch --org <uid>",
		Short: "Switch the current organization (user_required)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if orgUID == "" {
				return errs.NewValidation(errs.SubtypeMissingArgument, "org", "--org is required")
			}
			spec, _ := catalog.Get("org.switch")
			if err := risk.Gate(spec, "org switch "+orgUID, cmdutil.G.Yes); err != nil {
				return err
			}
			f, err := cmdutil.New()
			if err != nil {
				return err
			}
			body := map[string]string{"orgUid": orgUID}
			if cmdutil.G.DryRun {
				preview, err := f.DryRun("POST", "/api/v1/user/switch/organization", nil, body)
				if err != nil {
					return err
				}
				return cmdutil.Success(cmd.OutOrStdout(), preview, nil)
			}
			c, err := f.Client()
			if err != nil {
				return err
			}
			resp, err := c.Do(cmd.Context(), client.Request{Method: http.MethodPost, Path: "/api/v1/user/switch/organization", Body: body})
			if err != nil {
				return err
			}
			_ = resp
			// Read back the organization the server now reports so the output
			// never rests on a local cache.
			out := map[string]interface{}{"requested": orgUID}
			if rc, cerr := f.Client(); cerr == nil {
				if pr, derr := rc.Do(cmd.Context(), client.Request{Method: http.MethodGet, Path: "/api/v1/user/profile"}); derr == nil {
					var u struct {
						CurrentOrganization *struct {
							UID  string `json:"uid"`
							Name string `json:"name"`
						} `json:"currentOrganization"`
					}
					if uerr := pr.Data(&u); uerr == nil && u.CurrentOrganization != nil {
						out["currentOrganization"] = map[string]string{"uid": u.CurrentOrganization.UID, "name": u.CurrentOrganization.Name}
					}
				}
			}
			return cmdutil.Success(cmd.OutOrStdout(), out, nil)
		},
	}
	cmd.Flags().StringVar(&orgUID, "org", "", "organization uid")
	_ = cmd.MarkFlagRequired("org")
	return cmd
}

func newLeaveCommand() *cobra.Command {
	var orgUID string
	cmd := &cobra.Command{
		Use:   "leave --org <uid>",
		Short: "Leave an organization (destructive, user_required)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if orgUID == "" {
				return errs.NewValidation(errs.SubtypeMissingArgument, "org", "--org is required")
			}
			spec, _ := catalog.Get("org.leave")
			if err := risk.Gate(spec, "org leave "+orgUID, cmdutil.G.Yes); err != nil {
				return err
			}
			f, err := cmdutil.New()
			if err != nil {
				return err
			}
			body := map[string]string{"orgUid": orgUID}
			if cmdutil.G.DryRun {
				preview, err := f.DryRun("POST", "/api/v1/user/leave/organization", nil, body)
				if err != nil {
					return err
				}
				return cmdutil.Success(cmd.OutOrStdout(), preview, nil)
			}
			c, err := f.Client()
			if err != nil {
				return err
			}
			if _, err := c.Do(cmd.Context(), client.Request{Method: http.MethodPost, Path: "/api/v1/user/leave/organization", Body: body}); err != nil {
				return err
			}
			return cmdutil.Success(cmd.OutOrStdout(), map[string]interface{}{"left": orgUID}, nil)
		},
	}
	cmd.Flags().StringVar(&orgUID, "org", "", "organization uid")
	_ = cmd.MarkFlagRequired("org")
	return cmd
}

func outputMeta(v interface{}) *output.Meta {
	m := &output.Meta{}
	if rows, ok := output.ExtractList(v); ok {
		m.Count = len(rows)
	}
	return m
}
