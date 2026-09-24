package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// jsonOutput switches every command that prints data to machine-readable JSON.
var jsonOutput bool

// rootCmd represents the base command when called without any subcommands
var rootCmd = &cobra.Command{
	Use:   "serial",
	Short: "Talk to serial ports and USB-serial devices",
	Long: `Talk to serial ports and USB-serial devices on Linux.

Discover ports, send data and read replies, capture output, read and set
modem signals (CTS, DSR, RI, DCD, RTS, DTR), and reset hung USB adapters.

A port can be given as a full path (/dev/ttyUSB0) or a bare name (ttyUSB0).

Pass --json to get machine-readable output. Run 'serial install skill' to
teach Claude Code and Codex how to use this CLI.`,
	Example: `  serial list --table
  serial send ttyUSB0 'AT\r' -e --read --until 'OK\r\n'
  serial read ttyUSB0 --wait 10s`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&jsonOutput, "json", false, "output machine-readable JSON")
}
