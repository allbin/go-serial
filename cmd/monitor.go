/*
Copyright © 2025 Mathias Djärv <mathias.djarv@allbinary.se>
*/
package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/allbin/go-serial"
	"github.com/spf13/cobra"
)

var (
	monitorSignals  []string
	monitorTimeout  time.Duration
	monitorDuration time.Duration
)

// monitorCmd represents the monitor command
var monitorCmd = &cobra.Command{
	Use:   "monitor <port>",
	Short: "Monitor modem signal changes",
	Long: `Monitor modem control signal changes in real-time.

Prints the initial state of the watched signals, then every change, until
--duration elapses or the command is interrupted (Ctrl+C). --timeout reports
a quiet period when no change arrives within it, then keeps watching.

With --json each event is one JSON object per line: {"time", "event"
(initial, change or timeout), "signals", "changed"}.

Available signals: cts, dsr, ri, dcd`,
	Example: `  serial monitor /dev/ttyUSB0
  serial monitor /dev/ttyUSB0 --signals cts,dsr
  serial monitor ttyUSB0 --signals cts --duration 10s --json`,
	Args: cobra.ExactArgs(1),
	RunE: runMonitor,
}

// signalEvent is one --json line of monitor output.
type signalEvent struct {
	Time    time.Time            `json:"time"`
	Event   string               `json:"event"`
	Signals *serial.ModemSignals `json:"signals,omitempty"`
	Changed []string             `json:"changed,omitempty"`
}

func runMonitor(cmd *cobra.Command, args []string) error {
	portPath := resolvePort(args[0])
	if monitorDuration < 0 || monitorTimeout < 0 {
		return fmt.Errorf("--duration and --timeout must not be negative")
	}
	mask, err := parseSignalMask(monitorSignals)
	if err != nil {
		return err
	}

	port, err := serial.Open(portPath)
	if err != nil {
		return err
	}
	defer port.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if monitorDuration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, monitorDuration)
		defer cancel()
	}

	out := cmd.OutOrStdout()
	enc := json.NewEncoder(out)
	emit := func(event string, signals *serial.ModemSignals, changed serial.SignalMask) error {
		if jsonOutput {
			return enc.Encode(signalEvent{Time: time.Now(), Event: event, Signals: signals, Changed: signalNames(changed)})
		}
		timestamp := time.Now().Format("15:04:05.000")
		switch event {
		case "initial":
			fmt.Fprintf(out, "[%s] Initial state:\n", timestamp)
		case "change":
			fmt.Fprintf(out, "[%s] Signal change detected:\n", timestamp)
		case "timeout":
			fmt.Fprintf(out, "[%s] Timeout - no signal changes\n", timestamp)
			return nil
		}
		printSignals(out, *signals, changed)
		return nil
	}

	if !jsonOutput {
		fmt.Fprintf(cmd.ErrOrStderr(), "Monitoring %s on %s (Ctrl+C to stop)\n", strings.Join(monitorSignals, ", "), portPath)
	}

	initial, err := port.GetModemSignals()
	if err != nil {
		return fmt.Errorf("read initial signals: %w", err)
	}
	if err := emit("initial", &initial, mask); err != nil {
		return err
	}

	for {
		waitCtx, cancel := ctx, context.CancelFunc(func() {})
		if monitorTimeout > 0 {
			waitCtx, cancel = context.WithTimeout(ctx, monitorTimeout)
		}
		signals, changed, err := port.WaitForSignalChangeContext(waitCtx, mask)
		cancel()

		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, serial.ErrSignalTimeout):
			err = emit("timeout", nil, 0)
		case err != nil:
			return fmt.Errorf("wait for signal change: %w", err)
		default:
			err = emit("change", &signals, changed)
		}
		if err != nil {
			return err
		}
	}
}

func parseSignalMask(signalNames []string) (serial.SignalMask, error) {
	if len(signalNames) == 0 {
		return serial.SignalCTS | serial.SignalDSR | serial.SignalRI | serial.SignalDCD, nil
	}

	var mask serial.SignalMask
	for _, name := range signalNames {
		switch strings.ToLower(name) {
		case "cts":
			mask |= serial.SignalCTS
		case "dsr":
			mask |= serial.SignalDSR
		case "ri":
			mask |= serial.SignalRI
		case "dcd":
			mask |= serial.SignalDCD
		default:
			return 0, fmt.Errorf("unknown signal: %s (valid: cts, dsr, ri, dcd)", name)
		}
	}
	return mask, nil
}

// signalNames lists the input signals set in mask, in a fixed order.
func signalNames(mask serial.SignalMask) []string {
	var names []string
	for _, sig := range inputSignals {
		if mask&sig.mask != 0 {
			names = append(names, sig.name)
		}
	}
	return names
}

var inputSignals = []struct {
	name string
	mask serial.SignalMask
	get  func(serial.ModemSignals) bool
}{
	{"cts", serial.SignalCTS, func(s serial.ModemSignals) bool { return s.CTS }},
	{"dsr", serial.SignalDSR, func(s serial.ModemSignals) bool { return s.DSR }},
	{"ri", serial.SignalRI, func(s serial.ModemSignals) bool { return s.RI }},
	{"dcd", serial.SignalDCD, func(s serial.ModemSignals) bool { return s.DCD }},
}

// printSignals prints the level of each input signal set in mask.
func printSignals(w io.Writer, signals serial.ModemSignals, mask serial.SignalMask) {
	for _, sig := range inputSignals {
		if mask&sig.mask != 0 {
			fmt.Fprintf(w, "  %-4s %s\n", strings.ToUpper(sig.name)+":", formatSignalState(sig.get(signals)))
		}
	}
	fmt.Fprintln(w)
}

func init() {
	rootCmd.AddCommand(monitorCmd)

	monitorCmd.Flags().StringSliceVarP(&monitorSignals, "signals", "s", []string{"cts", "dsr", "ri", "dcd"},
		"Signals to monitor (comma-separated: cts,dsr,ri,dcd)")
	monitorCmd.Flags().DurationVarP(&monitorTimeout, "timeout", "t", 0,
		"report a timeout event after this long without a change, then keep watching (0 = never)")
	monitorCmd.Flags().DurationVarP(&monitorDuration, "duration", "d", 0,
		"stop after this long (0 = until interrupted)")
}
