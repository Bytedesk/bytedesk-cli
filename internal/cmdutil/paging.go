// Pagination over the backend's StablePageResult shape.
//
// Requests use pageNumber (0-based) and pageSize; responses carry content,
// number, size, totalElements, totalPages. Without --page-all a single page is
// passed through as-is. With --page-all pages are collected until totalPages
// is reached or --page-limit stops early (meta.truncated=true). A failed page
// request is an error, never silently skipped.
//
// License: AGPL-3.0
package cmdutil

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/client"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
)

// DefaultPageSize is the backend default (BaseRequest.pageSize = 10).
const DefaultPageSize = 10

// PageOptions are the paging flags for one list command.
type PageOptions struct {
	All   bool
	Limit int
	Delay time.Duration
	Size  int
}

// Paging returns the page options derived from the global flags.
func Paging() PageOptions {
	limit := G.PageLimit
	if limit <= 0 {
		limit = 100
	}
	return PageOptions{All: G.PageAll, Limit: limit, Delay: time.Duration(G.PageDelay) * time.Millisecond}
}

// WithPage writes pageNumber/pageSize into params for the given 0-based page.
func (p PageOptions) WithPage(params url.Values, page int) url.Values {
	if params == nil {
		params = url.Values{}
	}
	size := p.Size
	if size <= 0 {
		size = DefaultPageSize
	}
	params.Set("pageNumber", strconv.Itoa(page))
	params.Set("pageSize", strconv.Itoa(size))
	return params
}

// Result is what a paged call returns: the records plus the meta to emit.
type Result struct {
	Data interface{}
	Meta *output.Meta
}

// List executes a GET and returns either the single page's content or, with
// --page-all, every page concatenated. The raw page object is never leaked as
// the data; the records are.
func List(ctx context.Context, c *client.Client, path string, params url.Values, opts PageOptions) (*Result, error) {
	params = opts.WithPage(params, 0)
	first, err := fetchPage(ctx, c, path, params)
	if err != nil {
		return nil, err
	}
	if !opts.All {
		return &Result{Data: first.Content, Meta: metaFor(first, len(first.Content), false, opts)}, nil
	}

	all := make([]interface{}, 0, len(first.Content))
	all = append(all, first.Content...)
	fetched := 1
	// Request consecutive pages until the server-reported totalPages is
	// reached, --page-limit caps us, or a page comes back empty (guards against
	// an inconsistent totalPages). Only the local counter decides; the
	// server-echoed number is not trusted for control flow.
	for fetched < first.TotalPages && fetched < opts.Limit {
		if opts.Delay > 0 {
			select {
			case <-ctx.Done():
				return nil, errs.NewNetwork(errs.SubtypeTimeout, "paging cancelled: "+ctx.Err().Error())
			case <-time.After(opts.Delay):
			}
		}
		opts.WithPage(params, fetched)
		next, err := fetchPage(ctx, c, path, params)
		if err != nil {
			return nil, fmt.Errorf("%w; collected %d page(s) before the failure", err, fetched)
		}
		if len(next.Content) == 0 {
			break
		}
		all = append(all, next.Content...)
		fetched++
		if next.TotalPages > first.TotalPages {
			first.TotalPages = next.TotalPages
		}
		first = next
	}
	// Truncated iff the server still has pages beyond the last one we fetched.
	truncated := fetched < first.TotalPages
	return &Result{Data: all, Meta: metaFor(first, len(all), truncated, opts)}, nil
}

// fetchPage performs one GET and decodes the StablePageResult envelope.
func fetchPage(ctx context.Context, c *client.Client, path string, params url.Values) (*output.Page, error) {
	resp, err := c.Do(ctx, client.Request{Method: "GET", Path: path, Params: params})
	if err != nil {
		return nil, err
	}
	var page output.Page
	if err := resp.Data(&page); err != nil {
		return nil, err
	}
	return &page, nil
}

func metaFor(p *output.Page, count int, truncated bool, opts PageOptions) *output.Meta {
	size := opts.Size
	if size <= 0 {
		size = DefaultPageSize
	}
	return &output.Meta{
		Count:     count,
		Page:      p.Number,
		Size:      size,
		Total:     p.TotalElements,
		Truncated: truncated,
	}
}
