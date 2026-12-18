// Package kbase implements read-only knowledge-base commands.
//
// Backend facts (verified): KbaseRestController and FaqRestController expose
// only /query/org (organization-wide) and /query/uid, both behind active
// HAS_KBASE_READ / HAS_FAQ_READ. There is no bare /query. Writes (create,
// update, delete, vector sync) are P2 concerns and are not declared here.
//
// License: AGPL-3.0
package kbase

import (
	"context"
	"net/url"

	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

var (
	listSpec = cmdutil.ReadSpec{
		Path:       "kbase.list",
		Summary:    "List knowledge bases of the current organization",
		Method:     "GET",
		Endpoint:   "/api/v1/kbase/query/org",
		Permission: "KBASE_READ",
		Paginated:  true,
		Flags:      []catalog.Flag{{Name: "name", Type: "string", Description: "filter by name (server-side contains match)"}, {Name: "page-all", Type: "bool", Description: "fetch every page"}},
	}
	getSpec = cmdutil.ReadSpec{
		Path:       "kbase.get",
		Summary:    "Get one knowledge base by uid",
		Method:     "GET",
		Endpoint:   "/api/v1/kbase/query/uid",
		Permission: "KBASE_READ",
		Flags:      []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "knowledge base uid"}},
	}
	faqListSpec = cmdutil.ReadSpec{
		Path:       "faq.list",
		Summary:    "List FAQ entries, optionally scoped to one knowledge base",
		Method:     "GET",
		Endpoint:   "/api/v1/faq/query/org",
		Permission: "FAQ_READ",
		Paginated:  true,
		Flags: []catalog.Flag{
			{Name: "kb", Type: "string", Description: "restrict to this knowledge base uid"},
			{Name: "page-all", Type: "bool", Description: "fetch every page"},
		},
	}
	faqGetSpec = cmdutil.ReadSpec{
		Path:       "faq.get",
		Summary:    "Get one FAQ entry by uid",
		Method:     "GET",
		Endpoint:   "/api/v1/faq/query/uid",
		Permission: "FAQ_READ",
		Flags:      []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: "FAQ uid"}},
	}
)

var (
	kbaseCRUD = cmdutil.CRUDSpecs{Noun: "kbase", Create: "/api/v1/kbase/create", Update: "/api/v1/kbase/update", Delete: "/api/v1/kbase/delete", GetPath: "/api/v1/kbase/query/uid",
		CreatePerm: "KBASE_CREATE", UpdatePerm: "KBASE_UPDATE", DeletePerm: "KBASE_DELETE"}
	faqCRUD = cmdutil.CRUDSpecs{Noun: "faq", Create: "/api/v1/faq/create", Update: "/api/v1/faq/update", Delete: "/api/v1/faq/delete", GetPath: "/api/v1/faq/query/uid",
		CreatePerm: "FAQ_CREATE", UpdatePerm: "FAQ_UPDATE", DeletePerm: "FAQ_DELETE"}
)

func init() {
	listSpec.Register()
	getSpec.Register()
	faqListSpec.Register()
	faqGetSpec.Register()
	kbaseCRUD.Register()
	faqCRUD.Register()
}

// NewCommand builds `bytedesk kbase` and `bytedesk faq`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "kbase",
		Short: "Read knowledge bases",
	}
	c.AddCommand(newListCommand(), newGetCommand(), newCreateCommand(kbaseCRUD), newUpdateCommand(kbaseCRUD), newDeleteCommand(kbaseCRUD))
	return c
}

// NewFaqCommand builds the sibling `bytedesk faq` command.
func NewFaqCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "faq",
		Short: "Read FAQ entries",
	}
	c.AddCommand(newFaqListCommand(), newFaqGetCommand(), newCreateCommand(faqCRUD), newUpdateCommand(faqCRUD), newDeleteCommand(faqCRUD))
	return c
}

func newCreateCommand(c cmdutil.CRUDSpecs) *cobra.Command {
	var data string
	cmd := &cobra.Command{
		Use:   "create --data <json|@file>",
		Short: "Create a " + c.Noun + " from a full JSON document",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return c.RunCreate(cmd.Context(), cmd.OutOrStdout(), data)
		},
	}
	cmd.Flags().StringVar(&data, "data", "", "JSON body, or @file relative to cwd")
	_ = cmd.MarkFlagRequired("data")
	return cmd
}

func newUpdateCommand(c cmdutil.CRUDSpecs) *cobra.Command {
	var uid string
	var sets []string
	cmd := &cobra.Command{
		Use:   "update --uid <uid> --set key=value [--set ...]",
		Short: "Update fields of a " + c.Noun + " (reads, merges, then writes the full object)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return c.RunUpdate(cmd.Context(), cmd.OutOrStdout(), uid, sets)
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", c.Noun+" uid")
	cmd.Flags().StringArrayVar(&sets, "set", nil, "key=value (repeatable)")
	_ = cmd.MarkFlagRequired("uid")
	_ = cmd.MarkFlagRequired("set")
	return cmd
}

func newDeleteCommand(c cmdutil.CRUDSpecs) *cobra.Command {
	var uid string
	cmd := &cobra.Command{
		Use:   "delete --uid <uid>",
		Short: "Delete a " + c.Noun,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return c.RunDelete(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), uid)
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", c.Noun+" uid")
	_ = cmd.MarkFlagRequired("uid")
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
	cmd.Flags().StringVar(&uid, "uid", "", "knowledge base uid")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}

func newFaqListCommand() *cobra.Command {
	var kb string
	cmd := &cobra.Command{
		Use:   "list [--kb <uid>] [--page-all]",
		Short: faqListSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return faqListSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				q := url.Values{}
				cmdutil.SetIf(q, "kbUid", kb)
				return q, nil
			})
		},
	}
	cmd.Flags().StringVar(&kb, "kb", "", "knowledge base uid")
	return cmd
}

func newFaqGetCommand() *cobra.Command {
	var uid string
	cmd := &cobra.Command{
		Use:   "get --uid <uid>",
		Short: faqGetSpec.Summary,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return faqGetSpec.Run(cmd.Context(), cmd.OutOrStdout(), func(ctx context.Context, f *cmdutil.Factory) (url.Values, error) {
				return url.Values{"uid": {uid}}, nil
			})
		},
	}
	cmd.Flags().StringVar(&uid, "uid", "", "FAQ uid")
	_ = cmd.MarkFlagRequired("uid")
	return cmd
}
