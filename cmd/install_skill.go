package cmd

import (
	_ "embed"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/allbin/go-serial/internal/skill"
	"github.com/spf13/cobra"
)

//go:embed skill.md
var skillContent string

// skillCmd represents the install skill command
var skillCmd = &cobra.Command{
	Use:   "skill",
	Short: "Install the serial skill for Claude Code and Codex",
	Long: `Install the serial CLI skill for every supported agent found on this machine.

Supported agents:

  Claude Code   ~/.claude/skills/serial/SKILL.md
  Codex         ~/.codex/skills/serial/SKILL.md

An agent counts as present when its executable is on $PATH or its config
directory holds more than the serial skill itself. Absent agents are skipped.
Each agent is reported as installed (nothing was there), updated (older
content was replaced), unchanged (already current), skipped, or failed.

Codex only reads name and description, so other frontmatter keys are stripped
from its copy.

Re-run after upgrading serial to pick up skill changes.`,
	Example: `  serial install skill
  serial install skill --json`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}

		results := skill.Install(skillContent, home)
		if jsonOutput {
			if err := printJSON(cmd.OutOrStdout(), results); err != nil {
				return err
			}
		} else if err := printSkillResults(cmd, results); err != nil {
			return err
		}

		var failed []string
		var written int
		for _, r := range results {
			switch {
			case r.Status == skill.StatusFailed:
				failed = append(failed, r.Name)
			case r.Status.Written():
				written++
			}
		}
		if len(failed) > 0 {
			return fmt.Errorf("could not install for %s", strings.Join(failed, ", "))
		}
		if written == 0 {
			return fmt.Errorf("no supported agent found on this machine")
		}
		return nil
	},
}

func init() {
	installCmd.AddCommand(skillCmd)
}

// printSkillResults renders one line per agent: status, name, and either the
// skill path or the reason nothing was written.
func printSkillResults(cmd *cobra.Command, results []skill.Result) error {
	tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	for _, r := range results {
		detail := r.Path
		if !r.Status.Written() {
			detail = r.Reason
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Status, r.Name, detail)
	}
	return tw.Flush()
}
