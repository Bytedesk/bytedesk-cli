// License: AGPL-3.0
package cmdutil

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/Bytedesk/bytedesk-cli/internal/client"
)

// clientForTest is a thin alias so paging tests read naturally.
type clientForTest = client.Client

func newClient(t *testing.T, rt http.RoundTripper) *client.Client {
	t.Helper()
	base, _ := url.Parse("https://server.example")
	c, err := client.New(client.Options{BaseURL: base, Token: "tok-00000000", Transport: rt, MaxRetries: 0})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
