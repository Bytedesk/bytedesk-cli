// Package version holds build metadata injected via -ldflags.
//
// License: AGPL-3.0
package version

var (
	// Version is the release version (git describe output).
	Version = "dev"
	// Commit is the short commit hash.
	Commit = "unknown"
	// Date is the build timestamp.
	Date = "unknown"
)

// String renders a human-readable version line.
func String() string {
	return Version + " (commit " + Commit + ", built " + Date + ")"
}
