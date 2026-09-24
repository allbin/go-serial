package cmd

import (
	"github.com/spf13/cobra"
)

// installCmd represents the install command
var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Install agent integrations",
	Long: `Install supporting integrations for the serial CLI.

'serial install skill' installs the serial skill for every supported coding
agent found on this machine (Claude Code, Codex), so the agent knows how to
drive serial devices through this CLI.`,
}

func init() {
	rootCmd.AddCommand(installCmd)
}
