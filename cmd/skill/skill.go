// bytedesk skill install: copy embedded Agent Skills into agent directories.
//
// License: AGPL-3.0
package skill

import (
	"os"

	"github.com/Bytedesk/bytedesk-cli/errs"
	"github.com/Bytedesk/bytedesk-cli/internal/cmdutil"
	"github.com/Bytedesk/bytedesk-cli/internal/output"
	"github.com/Bytedesk/bytedesk-cli/internal/skills"
	"github.com/spf13/cobra"
)

// NewCommand builds `bytedesk skill`.
func NewCommand() *cobra.Command {
	c := &cobra.Command{
		Use:   "skill",
		Short: "Install the embedded Agent Skills",
	}
	c.AddCommand(newInstallCommand(), newListCommand())
	return c
}

func newListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List embedded skills",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			names, err := skills.Names()
			if err != nil {
				return err
			}
			return cmdutil.Success(cmd.OutOrStdout(), names, &output.Meta{Count: len(names)})
		},
	}
}

func newInstallCommand() *cobra.Command {
	var agent string
	cmd := &cobra.Command{
		Use:   "install [--agent claude|codex|cursor|agents]",
		Short: "Install embedded skills into the agent's skills directory",
		Long: `Install the embedded Agent Skills (bytedesk-shared and one per domain).

Without --agent every known agent directory that already exists is targeted
(~/.claude/skills, ~/.codex/skills, ~/.cursor/skills, ~/.agents/skills). With
--agent only that agent's directory is used and created if needed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			home, err := skillsHome()
			if err != nil {
				return err
			}
			targets := skills.Targets(home)
			if agent != "" {
				found := false
				for _, t := range targets {
					if t.Agent == agent {
						targets = []skills.AgentDir{t}
						found = true
						break
					}
				}
				if !found {
					return errs.NewValidation(errs.SubtypeInvalidArgument, "agent", "unknown agent "+agent+"; use claude|codex|cursor|agents")
				}
			}
			type result struct {
				Agent     string   `json:"agent"`
				Directory string   `json:"directory"`
				Skills    []string `json:"skills,omitempty"`
				Skipped   bool     `json:"skipped,omitempty"`
			}
			var results []result
			for _, t := range targets {
				dir := t.Path(home)
				if agent == "" {
					if _, err := os.Stat(dir); os.IsNotExist(err) {
						results = append(results, result{Agent: t.Agent, Directory: dir, Skipped: true})
						continue
					}
				}
				installed, err := skills.Install(dir)
				if err != nil {
					return err
				}
				results = append(results, result{Agent: t.Agent, Directory: dir, Skills: installed})
			}
			return cmdutil.Success(cmd.OutOrStdout(), results, &output.Meta{Count: len(results)})
		},
	}
	cmd.Flags().StringVar(&agent, "agent", "", "target one agent: claude|codex|cursor|agents")
	return cmd
}

// SkillsHomeEnv overrides where agent skill directories live (~). Tests set
// it because os.UserHomeDir() reads USERPROFILE on Windows, not HOME.
const SkillsHomeEnv = "BYTEDESK_SKILLS_HOME"

func skillsHome() (string, error) {
	if h := os.Getenv(SkillsHomeEnv); h != "" {
		return h, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errs.NewInternal(err.Error())
	}
	return home, nil
}
