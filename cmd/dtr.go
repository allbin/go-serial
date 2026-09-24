/*
Copyright © 2025 Mathias Djärv <mathias.djarv@allbinary.se>
*/
package cmd

import (
	"github.com/allbin/go-serial"
	"github.com/spf13/cobra"
)

// dtrCmd represents the dtr command
var dtrCmd = &cobra.Command{
	Use:   "dtr <port> <state>",
	Short: "Control DTR (Data Terminal Ready) signal",
	Long: `Manually set the DTR (Data Terminal Ready) signal state.

The DTR signal indicates that the terminal is ready for communication.

Valid states: high, low, on, off, true, false, 1, 0`,
	Example: `  serial dtr /dev/ttyUSB0 high
  serial dtr ttyUSB0 off --json`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return setOutputSignal(cmd, args, "DTR", serial.Port.SetDTR, serial.Port.GetDTR)
	},
}

func init() {
	rootCmd.AddCommand(dtrCmd)
}
