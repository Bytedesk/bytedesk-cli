// Package skills embeds the Agent Skills and installs them into agent dirs.
//
// The embed directive lives in the repository root package because the
// embed directive cannot reference parent directories; this package re-exports
// the root package's embedded filesystem.
//
// License: AGPL-3.0
package skills

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Bytedesk/bytedesk-cli/errs"
)

// Embedded is populated by the root package's init via Register.
var (
	embedded   embed.FS
	registered bool
)

// Register hands the root-level embedded filesystem to this package. It is
// called once from the repository root package.
func Register(fs embed.FS) {
	embedded = fs
	registered = true
}

// FS returns the embedded skills filesystem rooted at the skills directory.
func FS() (fs.FS, error) {
	if !registered {
		return nil, errs.NewInternal("skills not embedded; import the root package bytedesk to register it")
	}
	sub, err := fs.Sub(embedded, "skills")
	if err != nil {
		return nil, errs.NewInternal("embedded skills not found: " + err.Error())
	}
	return sub, nil
}

// Names lists the embedded skill directories (bytedesk-shared, bytedesk-thread, ...).
func Names() ([]string, error) {
	f, err := FS()
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(f, ".")
	if err != nil {
		return nil, errs.NewInternal("read embedded skills: " + err.Error())
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

// AgentDir is one supported installation target.
type AgentDir struct {
	Agent string
	Path  func(home string) string
}

// Targets lists the agents `skill install` knows about.
func Targets(home string) []AgentDir {
	return []AgentDir{
		{Agent: "claude", Path: func(h string) string { return filepath.Join(h, ".claude", "skills") }},
		{Agent: "codex", Path: func(h string) string { return filepath.Join(h, ".codex", "skills") }},
		{Agent: "cursor", Path: func(h string) string { return filepath.Join(h, ".cursor", "skills") }},
		{Agent: "agents", Path: func(h string) string { return filepath.Join(h, ".agents", "skills") }},
	}
}

// Install copies every embedded skill into dir/<name>/.
func Install(dir string) ([]string, error) {
	f, err := FS()
	if err != nil {
		return nil, err
	}
	names, err := Names()
	if err != nil {
		return nil, err
	}
	var installed []string
	for _, name := range names {
		src, err := fs.Sub(f, name)
		if err != nil {
			return nil, errs.NewInternal(err.Error())
		}
		dst := filepath.Join(dir, name)
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return nil, errs.NewInternal("create " + dst + ": " + err.Error())
		}
		if err := copyFS(src, dst); err != nil {
			return nil, err
		}
		installed = append(installed, dst)
	}
	return installed, nil
}

func copyFS(src fs.FS, dst string) error {
	return fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
}
