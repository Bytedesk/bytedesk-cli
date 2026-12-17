// Package bytedesk embeds the Agent Skills. go:embed cannot reach parent
// directories, so the directive must live in a package at the repository
// root; cmd imports this package so the embed is registered for both the
// binary and its tests.
//
// License: AGPL-3.0
package bytedesk

import (
	"embed"

	"github.com/Bytedesk/bytedesk-cli/internal/skills"
)

// SkillsFS is the embedded skills tree. It is exported only so importing
// packages can keep the import live via a blank identifier.
//
//go:embed all:skills
var SkillsFS embed.FS

func init() { skills.Register(SkillsFS) }
