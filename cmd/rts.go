/*
Copyright © 2025 Mathias Djärv <mathias.djarv@allbinary.se>
*/
package cmd

import (
	"fmt"
	"strings"

	"github.com/allbin/go-serial"
	"github.com/spf13/cobra"
)

// rtsCmd represents the rts command
var rtsCmd = &cobra.Command{
	Use:   "rts <port> <state>",
	Short: "Control RTS (Request To Send) signal",
	Long: `Manually set the RTS (Request To Send) signal state.

The RTS signal can be used for software flow control or custom signaling.

Valid states: high, low, on, off, true, false, 1, 0`,
	Example: `  serial rts /dev/ttyUSB0 high
  serial rts ttyUSB0 off --json`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return setOutputSignal(cmd, args, "RTS", serial.Port.SetRTS, serial.Port.GetRTS)
	},
}

// setOutputSignal drives an output modem line (RTS or DTR) to the state in
// args[1], then reads it back and reports the resulting level.
func setOutputSignal(cmd *cobra.Command, args []string, name string,
	set func(serial.Port, bool) error, get func(serial.Port) (bool, error)) error {
	portPath := resolvePort(args[0])
	state, err := parseSignalState(args[1])
	if err != nil {
		return err
	}

	port, err := serial.Open(portPath)
	if err != nil {
		return err
	}
	defer port.Close()

	if err := set(port, state); err != nil {
		return fmt.Errorf("set %s: %w", name, err)
	}
	current, err := get(port)
	if err != nil {
		return fmt.Errorf("verify %s: %w", name, err)
	}

	if jsonOutput {
		return printJSON(cmd.OutOrStdout(), map[string]any{
			"port":                portPath,
			strings.ToLower(name): current,
		})
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s set to %s on %s\n", name, formatSignalState(current), portPath)
	return nil
}

func parseSignalState(state string) (bool, error) {
	switch strings.ToLower(state) {
	case "high", "on", "true", "1":
		return true, nil
	case "low", "off", "false", "0":
		return false, nil
	default:
		return false, fmt.Errorf("invalid state: %s (valid: high, low, on, off, true, false, 1, 0)", state)
	}
}

func init() {
	rootCmd.AddCommand(rtsCmd)
}
