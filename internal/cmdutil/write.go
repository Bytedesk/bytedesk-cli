// WriteSpec is the shared skeleton for state-changing commands.
//
// It extends the ReadSpec idea — one declaration drives the schema, the gate,
// the dry-run preview and the request — with the pieces a write needs: a full
// SafetySpec (declared, never defaulted), the confirmation gate, and an
// explicit policy that non-idempotent requests are never retried.
//
// License: AGPL-3.0
package cmdutil

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/catalog"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
	"github.com/Bytedesk/bytedesk-cli/internal/risk"
)

// WriteSpec declares one state-changing command.
type WriteSpec struct {
	Path      string
	Summary   string
	UseWhen   string
	AvoidWhen string
	// Method is POST/PUT/PATCH/DELETE. GET is rejected: a write is never a read.
	Method   string
	Endpoint string
	// Permission is the backend @PreAuthorize authority when one is active.
	Permission string
	// Safety must be a complete, deliberate declaration. There is no default:
	// a write without one is a programming error.
	Safety   catalog.SafetySpec
	Flags    []catalog.Flag
	Examples []string
	// Stderr, when set, receives the one-line soft-delete note so the note
	// goes through the command's error writer instead of the process stderr.
	Stderr io.Writer
}

// Validate rejects a declaration that would misdescribe the command.
func (w WriteSpec) Validate() error {
	switch w.Method {
	case "POST", "PUT", "PATCH", "DELETE":
	default:
		return errs.NewInternal("WriteSpec " + w.Path + ": method must be POST/PUT/PATCH/DELETE, got " + w.Method)
	}
	if w.Endpoint == "" || w.Endpoint[0] != '/' {
		return errs.NewInternal("WriteSpec " + w.Path + ": endpoint must be an absolute path")
	}
	if w.Safety.Effect == catalog.EffectRead {
		return errs.NewInternal("WriteSpec " + w.Path + ": a write cannot declare effect=read")
	}
	if w.Safety.Confirmation == catalog.ConfirmNotRequired && w.Safety.Effect == catalog.EffectDestructive {
		return errs.NewInternal("WriteSpec " + w.Path + ": destructive commands must require confirmation")
	}
	return w.Safety.Validate()
}

// Register publishes the spec. It panics on an invalid declaration.
func (w WriteSpec) Register() {
	if err := w.Validate(); err != nil {
		panic(err.Error())
	}
	catalog.Register(catalog.Spec{
		Path:      w.Path,
		Summary:   w.Summary,
		UseWhen:   w.UseWhen,
		AvoidWhen: w.AvoidWhen,
		Flags:     w.Flags,
		Endpoint:  &catalog.Endpoint{Method: w.Method, Path: w.Endpoint, Permission: w.Permission},
		Safety:    w.Safety,
		DryRun:    true,
		Examples:  w.Examples,
	})
}

// Body builds the JSON body for one invocation. The factory is provided so a
// command can GET-then-merge before an update. The action string is what the
// gate shows the user; it should name the target (e.g. "kbase delete kb-1").
type Body func(ctx context.Context, f *Factory) (body interface{}, action string, err error)

// Run executes a write command in the required order: build body → gate →
// dry-run → request.
//
// Ordering note: the gate runs *after* build so the action label can name the
// real target (e.g. the discovered close key), but a build callback must only
// ever issue read-only GETs — never a state change — because an unconfirmed
// command still reaches build. In dry-run the write itself is never sent; a
// build that performed a discovery GET records it in the preview as
// "discoveryRequests" so the user can see the preview was not fully offline.
func (w WriteSpec) Run(ctx context.Context, stdout io.Writer, build Body) error {
	f, err := New()
	if err != nil {
		return err
	}
	before := f.DiscoveryCount()
	body, action, err := build(ctx, f)
	if err != nil {
		return err
	}
	discovery := f.DiscoveryCount() - before
	// The gate is a UX confirmation, never an authorization boundary.
	if err := risk.Gate(w.spec(), action, G.Yes); err != nil {
		return err
	}
	if G.DryRun {
		preview, err := f.DryRun(w.Method, w.Endpoint, nil, body)
		if err != nil {
			return err
		}
		preview["action"] = action
		if discovery > 0 {
			preview["discoveryRequests"] = discovery
			preview["offline"] = false
		} else {
			preview["offline"] = true
		}
		return output.Success(stdout, output.Format(G.Format), preview, nil, G.JQ)
	}
	c, err := f.Client()
	if err != nil {
		return err
	}
	resp, err := c.Do(ctx, client.Request{Method: w.Method, Path: w.Endpoint, Body: body})
	if err != nil {
		return err
	}
	var data interface{}
	if err := resp.Data(&data); err != nil {
		return err
	}
	// Soft delete is the backend's semantics for every *-delete endpoint the
	// CLI exposes; mention it once on stderr so stdout stays machine-clean.
	// Write through Cobra's error writer, never os.Stderr, so callers (and
	// tests) that capture the command's streams still see it.
	if w.Safety.Effect == catalog.EffectDestructive && !G.DryRun && w.Stderr != nil {
		fmt.Fprintln(w.Stderr, "note: bytedesk deletes are soft deletes; the object leaves lists but /query/uid still resolves it")
	}
	// Deliberately no os.Stderr fallback: a caller that captures the command's
	// streams must see every line the command emits.
	return output.Success(stdout, output.Format(G.Format), data, metaCount(data), G.JQ)
}

func (w WriteSpec) spec() catalog.Spec {
	return catalog.Spec{
		Path: w.Path, Summary: w.Summary, UseWhen: w.UseWhen, AvoidWhen: w.AvoidWhen,
		Flags: w.Flags, Endpoint: &catalog.Endpoint{Method: w.Method, Path: w.Endpoint, Permission: w.Permission},
		Safety: w.Safety, DryRun: true, Examples: w.Examples,
	}
}

// RequireUID returns a validation error naming the flag when uid is empty.
func RequireUID(what string) error {
	return errs.NewValidation(errs.SubtypeMissingArgument, "uid", what+": --uid is required")
}

// ParseSetPairs turns --set key=value flags into a JSON object. Values that
// parse as JSON keep their type ("true" → true, "3" → 3); everything else is a
// string. Nested keys (a.b) are not supported: use --data for that.
func ParseSetPairs(pairs []string) (map[string]interface{}, error) {
	out := map[string]interface{}{}
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, errs.NewValidation(errs.SubtypeInvalidArgument, "set", "expected key=value, got "+p)
		}
		var typed interface{}
		if err := json.Unmarshal([]byte(v), &typed); err != nil {
			typed = v
		}
		out[strings.TrimSpace(k)] = typed
	}
	return out, nil
}

// MergeInto overlays patch onto base and returns a new map. base is read from
// the server (GET), patch is the user's --set pairs; the result is the full
// object the backend's replace-style update expects.
func MergeInto(base map[string]interface{}, patch map[string]interface{}) (map[string]interface{}, error) {
	if base == nil {
		return nil, errs.NewAPI(errs.SubtypeDecodingFailed, "server returned no object to merge into")
	}
	out := make(map[string]interface{}, len(base)+len(patch))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range patch {
		out[k] = v
	}
	return out, nil
}

// FetchObject GETs path?uid=uid and decodes the data object.
func FetchObject(ctx context.Context, c *client.Client, path, uid string) (map[string]interface{}, error) {
	resp, err := c.Do(ctx, client.Request{Method: "GET", Path: path, Params: url.Values{"uid": {uid}}})
	if err != nil {
		return nil, err
	}
	var obj map[string]interface{}
	if err := resp.Data(&obj); err != nil {
		return nil, err
	}
	return obj, nil
}

// Quote renders a short action label for the gate output.
func Quote(s string) string { return fmt.Sprintf("%q", s) }

// CRUDSpecs is the trio of write specs a simple resource (kbase, faq, robot)
// exposes, generated from one description so the three stay consistent.
//
// create: write / medium / not_required / unsafe — the caller supplies the
//
//	full JSON; nothing is guessed.
//
// update: write / medium / not_required / safe   — GET-then-merge so the
//
//	backend's replace-style update never resets fields to DTO defaults.
//
// delete: destructive / high / user_required / unsafe.
type CRUDSpecs struct {
	// Noun is the human name used in gate labels, e.g. "kbase".
	Noun string
	// Create/Update/Delete are the endpoint paths.
	Create, Update, Delete string
	// GetPath is the read endpoint used by update to fetch the current object.
	GetPath string
	// CreatePerm/UpdatePerm/DeletePerm are the active @PreAuthorize authorities.
	CreatePerm, UpdatePerm, DeletePerm string
}

// Specs returns the three registered-ready WriteSpecs.
func (c CRUDSpecs) Specs() (create, update, del WriteSpec) {
	lower := strings.ToLower(c.Noun)
	create = WriteSpec{
		Path: lower + ".create", Summary: "Create a " + c.Noun + " from a full JSON document",
		UseWhen:   "You have the complete object; the server validates required fields",
		AvoidWhen: "You want to change one field of an existing " + c.Noun + "; use " + lower + " update",
		Method:    "POST", Endpoint: c.Create, Permission: c.CreatePerm,
		Safety: catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskMedium, Confirmation: catalog.ConfirmNotRequired, Idempotency: catalog.IdempotencyUnsafe},
		Flags:  []catalog.Flag{{Name: "data", Type: "string", Required: true, Description: "JSON body, or @file relative to cwd"}},
	}
	update = WriteSpec{
		Path: lower + ".update", Summary: "Update fields of a " + c.Noun + " (reads, merges, then writes the full object)",
		UseWhen:   "Changing one or more top-level fields of an existing " + c.Noun,
		AvoidWhen: "You need to change nested structures; use `bytedesk api` with a full body",
		Method:    "POST", Endpoint: c.Update, Permission: c.UpdatePerm,
		Safety: catalog.SafetySpec{Effect: catalog.EffectWrite, Risk: catalog.RiskMedium, Confirmation: catalog.ConfirmNotRequired, Idempotency: catalog.IdempotencySafe},
		Flags: []catalog.Flag{
			{Name: "uid", Type: "string", Required: true, Description: c.Noun + " uid"},
			{Name: "set", Type: "string", Required: true, Description: "key=value (repeatable); JSON-typed values, e.g. --set name=Foo --set published=false"},
		},
	}
	del = WriteSpec{
		Path: lower + ".delete", Summary: "Delete a " + c.Noun,
		UseWhen:   "The user explicitly wants it gone; this cannot be undone",
		AvoidWhen: "Unsure; archive/unpublish via update instead",
		Method:    "POST", Endpoint: c.Delete, Permission: c.DeletePerm,
		Safety: catalog.SafetySpec{Effect: catalog.EffectDestructive, Risk: catalog.RiskHigh, Confirmation: catalog.ConfirmUserRequired, Idempotency: catalog.IdempotencyUnsafe},
		Flags:  []catalog.Flag{{Name: "uid", Type: "string", Required: true, Description: c.Noun + " uid"}},
	}
	return
}

// RunCreate parses --data (inline JSON or @file) and posts it verbatim.
func (c CRUDSpecs) RunCreate(ctx context.Context, stdout io.Writer, data string) error {
	create, _, _ := c.Specs()
	return create.Run(ctx, stdout, func(ctx context.Context, f *Factory) (interface{}, string, error) {
		body, err := ReadJSONArg(data, "data")
		if err != nil {
			return nil, "", err
		}
		return body, c.Noun + " create", nil
	})
}

// RunUpdate fetches the object, overlays --set pairs, and posts the merged
// object. The read is disclosed in dry-run via discoveryRequests.
func (c CRUDSpecs) RunUpdate(ctx context.Context, stdout io.Writer, uid string, sets []string) error {
	_, update, _ := c.Specs()
	return update.Run(ctx, stdout, func(ctx context.Context, f *Factory) (interface{}, string, error) {
		if uid == "" {
			return nil, "", RequireUID(c.Noun + " update")
		}
		patch, err := ParseSetPairs(sets)
		if err != nil {
			return nil, "", err
		}
		cl, err := f.Client()
		if err != nil {
			return nil, "", err
		}
		current, err := FetchObject(ctx, cl, c.GetPath, uid)
		if err != nil {
			return nil, "", err
		}
		merged, err := MergeInto(current, patch)
		if err != nil {
			return nil, "", err
		}
		keys := make([]string, 0, len(patch))
		for k := range patch {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return merged, fmt.Sprintf("%s update %s (%s)", c.Noun, uid, strings.Join(keys, ", ")), nil
	})
}

// RunDelete posts {uid}. The server's delete is a soft delete: the object
// disappears from lists but /query/uid still resolves it (deleted=true).
// The output says so, because "I deleted it and get still works" is a
// frequent source of confusion.
func (c CRUDSpecs) RunDelete(ctx context.Context, stdout, stderr io.Writer, uid string) error {
	_, _, del := c.Specs()
	del.Stderr = stderr
	if err := del.Run(ctx, stdout, func(ctx context.Context, f *Factory) (interface{}, string, error) {
		if uid == "" {
			return nil, "", RequireUID(c.Noun + " delete")
		}
		return map[string]interface{}{"uid": uid}, c.Noun + " delete " + uid, nil
	}); err != nil {
		return err
	}
	return nil
}

// ReadJSONArg resolves a --data value: "@file" reads a cwd-relative file,
// "-" reads stdin is not supported here (commands pipe via api), otherwise the
// value is parsed as JSON. Only an object is accepted for create.
func ReadJSONArg(data, flag string) (map[string]interface{}, error) {
	if strings.TrimSpace(data) == "" {
		return nil, errs.NewValidation(errs.SubtypeMissingArgument, flag, "--"+flag+" is required (JSON object or @file)")
	}
	raw := []byte(data)
	if strings.HasPrefix(data, "@") {
		rel := strings.TrimPrefix(data, "@")
		if filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
			return nil, errs.NewValidation(errs.SubtypeUnsafeFilePath, flag, "file path must be relative to the current directory")
		}
		b, err := os.ReadFile(filepath.Clean(rel))
		if err != nil {
			return nil, errs.NewValidation(errs.SubtypeInvalidArgument, flag, err.Error())
		}
		raw = b
	}
	var v interface{}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, errs.NewValidation(errs.SubtypeInvalidArgument, flag, err.Error())
	}
	obj, ok := v.(map[string]interface{})
	if !ok {
		return nil, errs.NewValidation(errs.SubtypeInvalidArgument, flag, "expected a JSON object")
	}
	return obj, nil
}

// Register publishes all three specs of a CRUD trio.
func (c CRUDSpecs) Register() {
	create, update, del := c.Specs()
	create.Register()
	update.Register()
	del.Register()
}
