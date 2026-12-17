// Package api is the Raw API escape hatch: bytedesk api <METHOD> <path>.
//
// The path is always relative and pinned to the profile server so the Bearer
// token can never be sent elsewhere. Non-GET requests are treated as unknown
// high-risk writes until the user confirms with --yes.
//
// License: AGPL-3.0
package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/risk"
	"github.com/Bytedesk/bytedesk-cli/internal/validate"
	"github.com/spf13/cobra"
)

func init() {
	catalog.Register(catalog.Spec{
		Path:    "api",
		Summary: "Call any bytedesk REST endpoint on the configured server",
		UseWhen: "A domain command does not exist yet for the endpoint you need",
		AvoidWhen: "A typed command exists; prefer it (it has a verified contract and safety spec). " +
			"Non-GET calls always require --yes",
		Safety: catalog.UnknownWrite,
		Flags: []catalog.Flag{
			{Name: "params", Type: "string", Description: `query params as JSON, e.g. {"pageNumber":0,"pageSize":10}`},
			{Name: "data", Type: "string", Description: "request body as JSON, or @file relative to cwd"},
		},
	})
}

// NewCommand builds `bytedesk api`.
func NewCommand() *cobra.Command {
	var paramsJSON, data string
	cmd := &cobra.Command{
		Use:   "api <METHOD> <path> [--params JSON] [--data JSON|@file]",
		Short: "Call a REST endpoint directly (path is relative to the configured server)",
		Long: `Call a REST endpoint directly.

The path must be relative (starts with /) and is always sent to the configured
profile server; absolute and scheme-relative URLs are rejected so the access
token can never leave that server. GET is read-only. Every other method is an
unknown high-risk write and exits with code 10 until you re-run with --yes.

  bytedesk api GET /api/v1/thread/query --params '{"pageNumber":0,"pageSize":10}'
  bytedesk api POST /api/v1/ticket/create --data @ticket.json --yes`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			method := strings.ToUpper(args[0])
			path := args[1]
			if err := validate.APIPath(path); err != nil {
				return err
			}
			switch method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			default:
				return errs.NewValidation(errs.SubtypeInvalidArgument, "METHOD", "unsupported method "+method)
			}
			params, err := parseParams(paramsJSON)
			if err != nil {
				return err
			}
			body, raw, err := readData(cmd.InOrStdin(), data)
			if err != nil {
				return err
			}
			isRead := method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
			if !isRead {
				spec, _ := catalog.Get("api")
				if err := risk.Gate(spec, fmt.Sprintf("%s %s", method, path), cmdutil.G.Yes); err != nil {
					return err
				}
			}
			f, err := cmdutil.New()
			if err != nil {
				return err
			}
			if cmdutil.G.DryRun {
				preview, err := f.DryRun(method, path, params, previewBody(raw, body))
				if err != nil {
					return err
				}
				return cmdutil.Success(cmd.OutOrStdout(), preview, nil)
			}
			c, err := f.Client()
			if err != nil {
				return err
			}
			req := client.Request{Method: method, Path: path, Params: params}
			if raw != nil {
				req.RawBody = raw
				req.ContentType = "application/json"
			} else {
				req.Body = body
			}
			resp, err := c.Do(cmd.Context(), req)
			if err != nil {
				return err
			}
			var out interface{}
			if len(resp.Raw) > 0 {
				if err := json.Unmarshal(resp.Raw, &out); err != nil {
					return errs.NewAPI(errs.SubtypeDecodingFailed, "response is not JSON: "+err.Error())
				}
			}
			return cmdutil.Success(cmd.OutOrStdout(), out, nil)
		},
	}
	cmd.Flags().StringVar(&paramsJSON, "params", "", `query params as JSON`)
	cmd.Flags().StringVar(&data, "data", "", "request body as JSON, or @file relative to cwd")
	return cmd
}

func parseParams(s string) (url.Values, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil, errs.NewValidation(errs.SubtypeInvalidArgument, "params", err.Error())
	}
	q := url.Values{}
	for k, v := range m {
		switch x := v.(type) {
		case string:
			q.Set(k, x)
		default:
			b, _ := json.Marshal(x)
			q.Set(k, string(b))
		}
	}
	return q, nil
}

// readData resolves --data: "@file" reads a cwd-relative file, otherwise the
// value is parsed as JSON. "-" is not supported for the body; pipe via stdin
// to the command instead by passing --data -.
func readData(stdin io.Reader, data string) (interface{}, []byte, error) {
	if data == "" {
		return nil, nil, nil
	}
	if data == "-" {
		b, err := io.ReadAll(stdin)
		if err != nil {
			return nil, nil, errs.NewInternal(err.Error())
		}
		var v interface{}
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, nil, errs.NewValidation(errs.SubtypeInvalidArgument, "data", err.Error())
		}
		return v, b, nil
	}
	if strings.HasPrefix(data, "@") {
		rel := strings.TrimPrefix(data, "@")
		if filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
			return nil, nil, errs.NewValidation(errs.SubtypeUnsafeFilePath, "data", "file path must be relative to the current directory")
		}
		b, err := os.ReadFile(filepath.Clean(rel))
		if err != nil {
			return nil, nil, errs.NewValidation(errs.SubtypeInvalidArgument, "data", err.Error())
		}
		var v interface{}
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, nil, errs.NewValidation(errs.SubtypeInvalidArgument, "data", err.Error())
		}
		return v, b, nil
	}
	var v interface{}
	if err := json.Unmarshal([]byte(data), &v); err != nil {
		return nil, nil, errs.NewValidation(errs.SubtypeInvalidArgument, "data", err.Error())
	}
	return v, nil, nil
}

// previewBody shows the parsed body in dry-run output.
func previewBody(raw []byte, body interface{}) interface{} {
	if body != nil {
		return body
	}
	if len(raw) > 0 {
		return string(raw)
	}
	return nil
}
