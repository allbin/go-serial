package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/allbin/go-serial"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// addPortFlags registers the line and flow-control flags shared by commands
// that open a port for data I/O. Read them back with portOptions.
func addPortFlags(cmd *cobra.Command) {
	cmd.Flags().IntP("baud", "b", 115200, "baud rate")
	cmd.Flags().StringP("flow-control", "f", "none", "flow control: none, cts, rtscts")
	cmd.Flags().Bool("initial-rts", false, "assert RTS on open (implied when flow control is enabled; --initial-rts=false opts out)")
}

// portOptions turns the flags registered by addPortFlags into port options.
// Flow control requires an explicit initial RTS state, so enabling it asserts
// RTS unless the user set --initial-rts themselves.
func portOptions(cmd *cobra.Command) ([]serial.Option, error) {
	baud, _ := cmd.Flags().GetInt("baud")
	flowName, _ := cmd.Flags().GetString("flow-control")
	initialRTS, _ := cmd.Flags().GetBool("initial-rts")

	var flow serial.FlowControl
	switch strings.ToLower(flowName) {
	case "none", "":
		flow = serial.FlowControlNone
	case "cts":
		flow = serial.FlowControlCTS
	case "rtscts":
		flow = serial.FlowControlRTSCTS
	default:
		return nil, fmt.Errorf("invalid --flow-control %q (valid: none, cts, rtscts)", flowName)
	}

	opts := []serial.Option{
		serial.WithBaudRate(baud),
		serial.WithFlowControl(flow),
	}
	switch {
	case cmd.Flags().Changed("initial-rts"):
		opts = append(opts, serial.WithInitialRTS(initialRTS))
	case flow != serial.FlowControlNone:
		opts = append(opts, serial.WithInitialRTS(true))
	}
	return opts, nil
}

// resolvePort expands a bare device name such as "ttyUSB0" to "/dev/ttyUSB0".
// Anything containing a slash is taken as a path and returned unchanged.
func resolvePort(arg string) string {
	if strings.Contains(arg, "/") {
		return arg
	}
	return "/dev/" + arg
}

// isDevice reports whether arg names an existing character device.
func isDevice(arg string) bool {
	info, err := os.Stat(resolvePort(arg))
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// isTerminal reports whether f is attached to a terminal.
func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

// printJSON writes v as indented JSON.
func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// unescape interprets backslash escapes: \r \n \t \0 \\ and \xHH.
func unescape(s string) (string, error) {
	if !strings.Contains(s, `\`) {
		return s, nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			return "", fmt.Errorf("trailing backslash in %q", s)
		}
		i++
		switch s[i] {
		case 'r':
			b.WriteByte('\r')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '0':
			b.WriteByte(0)
		case '\\':
			b.WriteByte('\\')
		case 'x':
			if i+2 >= len(s) {
				return "", fmt.Errorf(`incomplete \x escape in %q`, s)
			}
			v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return "", fmt.Errorf(`invalid \x escape %q in %q`, s[i-1:i+3], s)
			}
			b.WriteByte(byte(v))
			i += 2
		default:
			return "", fmt.Errorf(`unknown escape \%c in %q (valid: \r \n \t \0 \\ \xHH)`, s[i], s)
		}
	}
	return b.String(), nil
}
