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

// readCmd represents the read command
var readCmd = &cobra.Command{
	Use:   "read <port>",
	Short: "Read from a serial port until a stop condition",
	Long: `Read incoming data from a serial port and print it to stdout, then exit.

Reading stops at the first condition met:
  --wait     total time elapsed (default 5s; 0 reads until Ctrl+C)
  --until    a byte sequence was received
  --idle     the line went silent for this long after data arrived
  --bytes    at least this many bytes arrived

Timing resolution is 100ms. Data is streamed as raw bytes; --hex prints
space-separated hex instead. With --json a single object is printed at the end
with the data as text and hex, the byte count, and the stop reason (until, idle,
bytes, timeout or interrupted).

Exits non-zero when --until or --bytes was given and not met.

To send a command and read its reply, use 'serial send --read' instead: it
keeps the port open between the write and the read.`,
	Example: `  # print whatever arrives in the next 10 seconds
  serial read ttyUSB0 --wait 10s

  # wait up to 30s for a boot banner to finish
  serial read ttyUSB0 --until 'login:' --wait 30s

  # read one 16-byte binary frame as hex
  serial read /dev/ttyUSB0 --bytes 16 --hex

  # machine-readable
  serial read ttyUSB0 --idle 500ms --json`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		spec, err := parseReadSpec(cmd)
		if err != nil {
			return err
		}
		opts, err := portOptions(cmd)
		if err != nil {
			return err
		}
		asHex, _ := cmd.Flags().GetBool("hex")
		return runRead(cmd, resolvePort(args[0]), spec, asHex, opts)
	},
}

func init() {
	rootCmd.AddCommand(readCmd)

	addPortFlags(readCmd)
	addReadFlags(readCmd, 5*time.Second)
	readCmd.Flags().BoolP("hex", "x", false, "print data as space-separated hex")
}

// runRead opens portPath and streams what it receives to stdout until spec is
// met, or prints one JSON report at the end with --json.
func runRead(cmd *cobra.Command, portPath string, spec readSpec, asHex bool, opts []serial.Option) error {
	port, err := serial.Open(portPath, append(opts, serial.WithReadTimeout(readPoll))...)
	if err != nil {
		return err
	}
	defer port.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	out := cmd.OutOrStdout()
	onChunk, done := chunkWriter(out, asHex)
	if jsonOutput {
		onChunk, done = func([]byte) error { return nil }, func() {}
	}

	report, err := readStream(ctx, port, spec, jsonOutput, onChunk)
	done()
	if err != nil {
		return err
	}
	if jsonOutput {
		report.Port = portPath
		if err := printJSON(out, report); err != nil {
			return fmt.Errorf("write output: %w", err)
		}
	}
	return spec.unmet(report)
}
