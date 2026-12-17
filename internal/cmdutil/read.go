// ReadCommand is the shared skeleton for read-only domain commands.
//
// Every P1 list/get command follows the same shape: a catalog Spec, a client,
// one GET, and an envelope. Declaring them through this helper keeps the
// SafetySpec, the offline schema projection and the request in one place, so a
// command cannot drift from its own declaration.
//
// License: AGPL-3.0
package cmdutil

import (
	"context"
	"io"
	"net/url"
	"strings"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
)

// ReadSpec declares one read-only command.
type ReadSpec struct {
	// Path is the dotted command path, e.g. "thread.list".
	Path string
	// Summary, UseWhen, AvoidWhen feed --help and `bytedesk schema`.
	Summary   string
	UseWhen   string
	AvoidWhen string
	// Method and Endpoint are the backend call. Method must be GET/HEAD.
	Method   string
	Endpoint string
	// Permission is the backend @PreAuthorize authority when one is active;
	// leave empty when the annotation is commented out or absent.
	Permission string
	// Flags describe the command's own flags for the schema.
	Flags []catalog.Flag
	// Examples are shown in schema output.
	Examples []string
	// Paginated marks list commands.
	Paginated bool
	// NeedsCurrentOrg / NeedsCurrentUser document that the command resolves
	// the current organization or user from /user/profile before building its
	// params. That is a read-only discovery GET; dry-run discloses it.
	NeedsCurrentOrg  bool
	NeedsCurrentUser bool
}

// Validate rejects a declaration that would misdescribe the command.
func (r ReadSpec) Validate() error {
	if r.Method != "GET" && r.Method != "HEAD" {
		return errs.NewInternal("ReadSpec " + r.Path + ": only GET/HEAD read commands are allowed, got " + r.Method)
	}
	if r.Endpoint == "" || r.Endpoint[0] != '/' {
		return errs.NewInternal("ReadSpec " + r.Path + ": endpoint must be an absolute path")
	}
	return nil
}

// Register publishes the spec in the catalog. It panics on an invalid
// declaration, consistent with catalog.Register.
func (r ReadSpec) Register() {
	if err := r.Validate(); err != nil {
		panic(err.Error())
	}
	catalog.Register(catalog.Spec{
		Path:      r.Path,
		Summary:   r.Summary,
		UseWhen:   r.UseWhen,
		AvoidWhen: r.AvoidWhen,
		Flags:     r.Flags,
		Endpoint:  &catalog.Endpoint{Method: r.Method, Path: r.Endpoint, Permission: r.Permission},
		Safety:    catalog.ReadOnly,
		Paginated: r.Paginated,
		Examples:  r.Examples,
	})
}

// Params builds the query for one invocation. It may use the factory to
// resolve the active profile (e.g. to default orgUid).
type Params func(ctx context.Context, f *Factory) (url.Values, error)

// Run loads the active profile, performs the request for a read command and
// writes the envelope to w. Dry-run never touches the network. Paginated
// commands go through List; everything else is a single GET whose data is
// emitted verbatim.
func (r ReadSpec) Run(ctx context.Context, w io.Writer, build Params) error {
	f, err := New()
	if err != nil {
		return err
	}
	params := url.Values{}
	if build != nil {
		params, err = build(ctx, f)
		if err != nil {
			return err
		}
	}
	if G.DryRun {
		preview, err := f.DryRun(r.Method, r.Endpoint, params, nil)
		if err != nil {
			return err
		}
		return output.Success(w, output.Format(G.Format), preview, nil, G.JQ)
	}
	c, err := f.Client()
	if err != nil {
		return err
	}
	if r.Paginated {
		params = Paging().WithPage(params, 0)
		res, err := List(ctx, c, r.Endpoint, params, Paging())
		if err != nil {
			return err
		}
		return output.Success(w, output.Format(G.Format), res.Data, res.Meta, G.JQ)
	}
	resp, err := c.Do(ctx, client.Request{Method: r.Method, Path: r.Endpoint, Params: params})
	if err != nil {
		return err
	}
	var data interface{}
	if err := resp.Data(&data); err != nil {
		return err
	}
	return output.Success(w, output.Format(G.Format), data, metaCount(data), G.JQ)
}

func metaCount(v interface{}) *output.Meta {
	m := &output.Meta{}
	if rows, ok := output.ExtractList(v); ok {
		m.Count = len(rows)
	}
	return m
}

// SetIf adds a non-empty scalar query parameter. Empty flags are omitted so
// the server applies its own defaults instead of receiving "".
func SetIf(q url.Values, k, v string) {
	if strings.TrimSpace(v) != "" {
		q.Set(k, v)
	}
}

// OneOf returns the first non-empty value among vs, so a command can accept
// a flag and fall back to a positional argument without extra branching.
func OneOf(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ErrOneOf is returned when none of the required alternatives was provided.
func ErrOneOf(cmd string, flags ...string) error {
	return errs.NewValidation(errs.SubtypeMissingArgument, flags[0],
		cmd+": exactly one of "+strings.Join(flags, " | ")+" is required")
}

// ErrMutuallyExclusive is returned when flags that cannot coexist were both set.
func ErrMutuallyExclusive(flags ...string) error {
	return errs.NewValidation(errs.SubtypeInvalidArgument, flags[0],
		strings.Join(flags, " and ")+" are mutually exclusive; pass only one")
}
