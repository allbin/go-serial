/*
Copyright © 2025 Mathias Djärv <mathias.djarv@allbinary.se>
*/
package cmd

import (
	"bufio"
	"context"
	"encoding/hex"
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

// sendCmd represents the send command
var sendCmd = &cobra.Command{
	Use:   "send <port> [data]",
	Short: "Send data to a serial port, optionally reading the reply",
	Long: `Send data to a serial port, and with --read, read the reply on the same open.

Data comes from the argument, or from stdin when it is piped. With neither, a
terminal user is prompted for it.

Data is sent as given. -e interprets escapes (\r \n \t \0 \\ \xHH), --hex
takes hex digits ("48 65 6c" or "0x48656c"), and --newline appends \n.

--read reads the reply after the write, flushing stale input first. Reading
stops at the first of --wait (default 2s), --until, --idle or --bytes; with no
--until, --idle or --bytes it stops after 500ms of silence. The reply goes to
stdout (--hex-reply for hex) and a one-line summary to stderr. Setting any
reading flag implies --read.

Exits non-zero when --until or --bytes was given and not met.

The old argument order 'send <data> <port>' is still accepted.`,
	Example: `  # AT command with CR, wait for the final OK
  serial send ttyUSB0 'AT+GMR\r' -e --until 'OK\r\n'

  # binary request, read the 8-byte response as hex
  serial send /dev/ttyUSB0 --hex '01 03 00 00 00 02 c4 0b' --bytes 8 --hex-reply

  # fire and forget, data from a pipe
  printf 'reboot\r' | serial send ttyACM0

  # machine-readable
  serial send ttyUSB0 'status\n' -e --read --json`,
	Args: cobra.RangeArgs(1, 2),
	RunE: runSend,
}

func init() {
	rootCmd.AddCommand(sendCmd)

	addPortFlags(sendCmd)
	sendCmd.Flags().BoolP("newline", "n", false, "append \\n to the data")
	sendCmd.Flags().BoolP("escapes", "e", false, `interpret escapes in the data: \r \n \t \0 \\ \xHH`)
	sendCmd.Flags().BoolP("hex", "x", false, "data is hex digits (e.g. '48656c6c6f' for 'Hello')")
	sendCmd.Flags().DurationP("timeout", "t", 5*time.Second, "timeout for the write, including waiting for CTS")

	sendCmd.Flags().BoolP("read", "r", false, "read the reply after sending")
	addReadFlags(sendCmd, 2*time.Second)
	sendCmd.Flags().Bool("hex-reply", false, "print the reply as space-separated hex")
}

// defaultReplyIdle ends a --read that has no other stop condition.
const defaultReplyIdle = 500 * time.Millisecond

// sendReport is the --json output of send.
type sendReport struct {
	Port  string      `json:"port"`
	Sent  int         `json:"sent"`
	Reply *readReport `json:"reply,omitempty"`
}

func runSend(cmd *cobra.Command, args []string) error {
	portArg, data, err := sendArgs(args)
	if err != nil {
		return err
	}
	portPath := resolvePort(portArg)

	payload, err := encodePayload(cmd, data)
	if err != nil {
		return err
	}

	opts, err := portOptions(cmd)
	if err != nil {
		return err
	}
	timeout, _ := cmd.Flags().GetDuration("timeout")

	read, _ := cmd.Flags().GetBool("read")
	for _, name := range []string{"wait", "until", "idle", "bytes", "hex-reply"} {
		read = read || cmd.Flags().Changed(name)
	}
	var spec readSpec
	if read {
		if spec, err = parseReadSpec(cmd); err != nil {
			return err
		}
		if len(spec.until) == 0 && spec.idle == 0 && spec.bytes == 0 {
			spec.idle = defaultReplyIdle
		}
		opts = append(opts, serial.WithReadTimeout(readPoll))
	}

	port, err := serial.Open(portPath, opts...)
	if err != nil {
		return err
	}
	defer port.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if read {
		// Anything already buffered predates the request; it is not the reply.
		if err := port.FlushInput(); err != nil {
			return fmt.Errorf("flush input: %w", err)
		}
	}

	writeCtx, cancel := context.WithTimeout(ctx, timeout)
	n, err := port.WriteContext(writeCtx, payload)
	cancel()
	if err != nil {
		return fmt.Errorf("write to %s: %w", portPath, err)
	}
	if !jsonOutput {
		fmt.Fprintf(cmd.ErrOrStderr(), "sent %d bytes to %s\n", n, portPath)
	}

	report := sendReport{Port: portPath, Sent: n}
	if !read {
		if jsonOutput {
			return printJSON(cmd.OutOrStdout(), report)
		}
		return nil
	}

	asHex, _ := cmd.Flags().GetBool("hex-reply")
	onChunk, done := chunkWriter(cmd.OutOrStdout(), asHex)
	if jsonOutput {
		onChunk, done = func([]byte) error { return nil }, func() {}
	}
	reply, err := readStream(ctx, port, spec, jsonOutput, onChunk)
	done()
	if err != nil {
		return err
	}

	if jsonOutput {
		report.Reply = &reply
		if err := printJSON(cmd.OutOrStdout(), report); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(cmd.ErrOrStderr(), "read %d bytes (%s after %d ms)\n", reply.Bytes, reply.Reason, reply.ElapsedMs)
	}
	return spec.unmet(reply)
}

// sendArgs splits the arguments into port and data. The documented order is
// "<port> [data]"; the older "<data> <port>" is recognised when only the
// second argument names a device. A missing data argument is read from stdin,
// or prompted for on a terminal.
func sendArgs(args []string) (port, data string, err error) {
	if len(args) == 2 {
		if !isDevice(args[0]) && isDevice(args[1]) {
			return args[1], args[0], nil
		}
		return args[0], args[1], nil
	}

	if isTerminal(os.Stdin) {
		fmt.Fprint(os.Stderr, "Enter data to send: ")
		scanner := bufio.NewScanner(os.Stdin)
		scanner.Scan()
		return args[0], scanner.Text(), scanner.Err()
	}
	stdin, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", "", fmt.Errorf("read stdin: %w", err)
	}
	if len(stdin) == 0 {
		return "", "", fmt.Errorf("no data to send: pass it as an argument or pipe it on stdin")
	}
	return args[0], string(stdin), nil
}

// encodePayload applies --hex, --escapes and --newline to data.
func encodePayload(cmd *cobra.Command, data string) ([]byte, error) {
	hexMode, _ := cmd.Flags().GetBool("hex")
	escapes, _ := cmd.Flags().GetBool("escapes")
	newline, _ := cmd.Flags().GetBool("newline")

	var err error
	switch {
	case hexMode && escapes:
		return nil, fmt.Errorf("--hex and --escapes cannot be combined")
	case hexMode:
		if data, err = parseHexString(data); err != nil {
			return nil, fmt.Errorf("invalid hex data: %w", err)
		}
	case escapes:
		if data, err = unescape(data); err != nil {
			return nil, err
		}
	}
	if newline {
		data += "\n"
	}
	if data == "" {
		return nil, fmt.Errorf("no data to send")
	}
	return []byte(data), nil
}

// parseHexString decodes hex digits, ignoring whitespace and 0x prefixes.
func parseHexString(hexStr string) (string, error) {
	hexStr = strings.Join(strings.Fields(hexStr), "")
	hexStr = strings.ReplaceAll(hexStr, "0x", "")
	hexStr = strings.ReplaceAll(hexStr, "0X", "")

	b, err := hex.DecodeString(hexStr)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
