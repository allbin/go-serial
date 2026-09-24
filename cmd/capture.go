/*
Copyright © 2025 Mathias Djärv <mathias.djarv@allbinary.se>
*/
package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/allbin/go-serial"
	"github.com/spf13/cobra"
)

// captureCmd represents the capture command
var captureCmd = &cobra.Command{
	Use:   "capture <port> <output-file>",
	Short: "Capture serial data to a file",
	Long: `Capture incoming serial data to a file for later parsing.

Writes the raw bytes received on the port to the output file until --duration
elapses or the command is interrupted (Ctrl+C). The file is opened in append
mode, so captures can be resumed without overwriting existing data.

A summary is printed to stderr at the end, or to stdout as JSON with --json.`,
	Example: `  serial capture /dev/ttyUSB0 data.log
  serial capture ttyUSB0 boot.log --duration 30s
  serial capture /dev/ttyUSB0 capture.log --console
  serial capture /dev/ttyUSB0 capture.log --flow-control cts`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		opts, err := portOptions(cmd)
		if err != nil {
			return err
		}
		duration, _ := cmd.Flags().GetDuration("duration")
		if duration < 0 {
			return fmt.Errorf("--duration must not be negative")
		}
		showConsole, _ := cmd.Flags().GetBool("console")
		return runCapture(cmd, resolvePort(args[0]), args[1], duration, showConsole, opts)
	},
}

func init() {
	rootCmd.AddCommand(captureCmd)

	addPortFlags(captureCmd)
	captureCmd.Flags().DurationP("duration", "d", 0, "stop after this long (0 = until interrupted)")
	captureCmd.Flags().BoolP("console", "c", false, "also write incoming data to stdout")
	captureCmd.Flags().Int("buffer", 4096, "read buffer size")
	_ = captureCmd.Flags().MarkDeprecated("buffer", "the buffer size is fixed and this flag is ignored")
}

// captureReport is the --json output of capture.
type captureReport struct {
	Port      string `json:"port"`
	File      string `json:"file"`
	Bytes     int    `json:"bytes"`
	Reason    string `json:"reason"`
	ElapsedMs int64  `json:"elapsed_ms"`
}

func runCapture(cmd *cobra.Command, portPath, outputPath string, duration time.Duration, showConsole bool, opts []serial.Option) error {
	port, err := serial.Open(portPath, append(opts, serial.WithReadTimeout(readPoll))...)
	if err != nil {
		return err
	}
	defer port.Close()

	file, err := os.OpenFile(outputPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("open output file: %w", err)
	}
	defer file.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	stderr := cmd.ErrOrStderr()
	if !jsonOutput {
		fmt.Fprintf(stderr, "Capturing %s to %s (Ctrl+C to stop)\n", portPath, outputPath)
	}

	onChunk := func(b []byte) error {
		if _, err := file.Write(b); err != nil {
			return fmt.Errorf("write %s: %w", outputPath, err)
		}
		if showConsole && !jsonOutput {
			_, err := cmd.OutOrStdout().Write(b)
			return err
		}
		return nil
	}
	report, err := readStream(ctx, port, readSpec{wait: duration}, false, onChunk)
	if err != nil {
		return err
	}

	if jsonOutput {
		return printJSON(cmd.OutOrStdout(), captureReport{
			Port:      portPath,
			File:      outputPath,
			Bytes:     report.Bytes,
			Reason:    report.Reason,
			ElapsedMs: report.ElapsedMs,
		})
	}
	fmt.Fprintf(stderr, "Captured %d bytes in %v\n", report.Bytes, time.Duration(report.ElapsedMs)*time.Millisecond)
	return nil
}
