// Package validate enforces input invariants that protect the token.
//
// License: AGPL-3.0
package validate

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

// ServerURL validates a server base URL. It must be https, or http only on a
// loopback host when allowInsecureLoopback is set. Userinfo is rejected so a
// URL can never smuggle a password.
func ServerURL(raw string, allowInsecureLoopback bool) (*url.URL, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, errs.NewConfig(errs.SubtypeServerNotSet, "server URL is empty; pass --server or run `bytedesk profile add`")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errs.NewValidation(errs.SubtypeInvalidArgument, "server", fmt.Sprintf("invalid server URL: %v", err))
	}
	if u.User != nil {
		return nil, errs.NewPolicy(errs.SubtypeInsecureTransport, "server URL must not embed username/password")
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !allowInsecureLoopback || !isLoopback(u.Hostname()) {
			return nil, errs.NewPolicy(errs.SubtypeInsecureTransport, "server URL must use https (http is only allowed for loopback with --allow-insecure-loopback)")
		}
	default:
		return nil, errs.NewPolicy(errs.SubtypeInsecureTransport, fmt.Sprintf("unsupported scheme %q; use https", u.Scheme))
	}
	if u.Host == "" {
		return nil, errs.NewValidation(errs.SubtypeInvalidArgument, "server", "server URL has no host")
	}
	// Keep a deployment path prefix (e.g. https://host/bytedesk) but drop any
	// trailing slash, query and fragment: the API path is appended verbatim.
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u, nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// APIPath validates a raw-API path: relative, absolute-path form, no scheme,
// no host, no userinfo. This keeps the Bearer token pinned to the profile server.
func APIPath(p string) error {
	// Security policy checks come first so an attempted absolute or
	// scheme-relative URL is reported as policy, not as a formatting slip.
	if strings.Contains(p, "://") || strings.HasPrefix(p, "//") {
		return errs.NewPolicy(errs.SubtypeHostNotAllowed, "absolute and scheme-relative URLs are not allowed; pass a path on the configured server")
	}
	if p == "" || !strings.HasPrefix(p, "/") {
		return errs.NewValidation(errs.SubtypeInvalidArgument, "path", "path must start with /")
	}
	u, err := url.Parse(p)
	if err != nil {
		return errs.NewValidation(errs.SubtypeInvalidArgument, "path", fmt.Sprintf("invalid path: %v", err))
	}
	if u.Scheme != "" || u.Host != "" || u.User != nil {
		return errs.NewPolicy(errs.SubtypeHostNotAllowed, "absolute URLs are not allowed; pass a path on the configured server")
	}
	return nil
}

// SameHost reports whether target shares scheme+host with base.
func SameHost(base, target *url.URL) bool {
	return base.Scheme == target.Scheme && base.Host == target.Host
}
