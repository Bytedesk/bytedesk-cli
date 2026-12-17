// License: AGPL-3.0
package cmdutil

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

// pageServer answers /items with a scripted sequence of StablePageResult bodies.
type pageServer struct {
	bodies []string // one per request, in order
	hits   int
	params []string // RawQuery per hit
}

func (p *pageServer) RoundTrip(r *http.Request) (*http.Response, error) {
	i := p.hits
	p.hits++
	p.params = append(p.params, r.URL.RawQuery)
	if i >= len(p.bodies) {
		return nil, errors.New("unexpected extra request")
	}
	if p.bodies[i] == "" {
		return nil, errors.New("connection reset") // simulate transport failure
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(p.bodies[i])), Request: r}, nil
}

// stablePage renders a StablePageResult fixture like PageResponseBodyAdvice.
func stablePage(number, size, totalElements, totalPages int, uids ...string) string {
	content := make([]map[string]string, 0, len(uids))
	for _, u := range uids {
		content = append(content, map[string]string{"uid": u})
	}
	b, _ := json.Marshal(map[string]interface{}{
		"message": "success", "code": 200,
		"data": map[string]interface{}{
			"content": content, "number": number, "size": size,
			"numberOfElements": len(uids), "totalElements": totalElements, "totalPages": totalPages,
		},
	})
	return string(b)
}

func newPagingClient(t *testing.T, ps *pageServer) *clientForTest {
	t.Helper()
	return newClient(t, ps)
}

func TestListSinglePagePassesThrough(t *testing.T) {
	ps := &pageServer{bodies: []string{stablePage(0, 10, 2, 1, "a", "b")}}
	G = Globals{PageLimit: 100}
	c := newPagingClient(t, ps)
	res, err := List(context.Background(), c, "/items", nil, Paging())
	if err != nil {
		t.Fatal(err)
	}
	if ps.hits != 1 {
		t.Fatalf("hits=%d want 1", ps.hits)
	}
	if !strings.Contains(ps.params[0], "pageNumber=0") || !strings.Contains(ps.params[0], "pageSize=10") {
		t.Errorf("params %s", ps.params[0])
	}
	if res.Meta.Count != 2 || res.Meta.Truncated || res.Meta.Total != 2 {
		t.Errorf("meta %+v", res.Meta)
	}
	rows, _ := res.Data.([]interface{})
	if len(rows) != 2 {
		t.Errorf("rows %v", res.Data)
	}
}

func TestListPageAllCollectsEveryPage(t *testing.T) {
	ps := &pageServer{bodies: []string{
		stablePage(0, 2, 5, 3, "a", "b"),
		stablePage(1, 2, 5, 3, "c", "d"),
		stablePage(2, 2, 5, 3, "e"),
	}}
	G = Globals{PageAll: true, PageLimit: 100}
	c := newPagingClient(t, ps)
	res, err := List(context.Background(), c, "/items", nil, Paging())
	if err != nil {
		t.Fatal(err)
	}
	if ps.hits != 3 {
		t.Fatalf("hits=%d want 3", ps.hits)
	}
	for i, want := range []string{"pageNumber=0", "pageNumber=1", "pageNumber=2"} {
		if !strings.Contains(ps.params[i], want) {
			t.Errorf("request %d params %s, want %s", i, ps.params[i], want)
		}
	}
	rows := res.Data.([]interface{})
	if len(rows) != 5 || res.Meta.Count != 5 || res.Meta.Truncated {
		t.Errorf("rows=%d meta=%+v", len(rows), res.Meta)
	}
	// Data must be the records, not the page wrapper, so table/csv render.
	if _, ok := res.Data.(map[string]interface{}); ok {
		t.Error("page wrapper leaked as data")
	}
}

func TestListPageAllHonoursLimitAndReportsTruncated(t *testing.T) {
	ps := &pageServer{bodies: []string{
		stablePage(0, 2, 10, 5, "a", "b"),
		stablePage(1, 2, 10, 5, "c", "d"),
	}}
	G = Globals{PageAll: true, PageLimit: 2}
	c := newPagingClient(t, ps)
	res, err := List(context.Background(), c, "/items", nil, Paging())
	if err != nil {
		t.Fatal(err)
	}
	if ps.hits != 2 {
		t.Fatalf("hits=%d want exactly 2 (--page-limit)", ps.hits)
	}
	if !res.Meta.Truncated {
		t.Error("meta.truncated must be true when --page-limit stopped early")
	}
	if res.Meta.Count != 4 || res.Meta.Total != 10 {
		t.Errorf("meta %+v", res.Meta)
	}
}

func TestListPageAllFailsLoudlyOnPageError(t *testing.T) {
	ps := &pageServer{bodies: []string{
		stablePage(0, 2, 4, 2, "a", "b"),
		"", // transport failure on page 2
	}}
	G = Globals{PageAll: true, PageLimit: 100}
	c := newPagingClient(t, ps)
	_, err := List(context.Background(), c, "/items", nil, Paging())
	if err == nil {
		t.Fatal("a failed page must be an error, not a silent partial result")
	}
	if !strings.Contains(err.Error(), "collected 1 page") {
		t.Errorf("error should say how far it got: %v", err)
	}
	if errs.CategoryOf(err) != errs.CategoryNetwork {
		t.Errorf("category %s", errs.CategoryOf(err))
	}
}

func TestListPageAllStopsWhenServerReportsLastPage(t *testing.T) {
	// totalPages=1 with a full page: must not issue a second request.
	ps := &pageServer{bodies: []string{stablePage(0, 2, 2, 1, "a", "b")}}
	G = Globals{PageAll: true, PageLimit: 100}
	c := newPagingClient(t, ps)
	res, err := List(context.Background(), c, "/items", nil, Paging())
	if err != nil {
		t.Fatal(err)
	}
	if ps.hits != 1 {
		t.Errorf("hits=%d want 1", ps.hits)
	}
	if res.Meta.Truncated {
		t.Error("a complete single page is not truncated")
	}
}
