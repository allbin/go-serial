package cmd

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"syscall"
	"time"

	"github.com/allbin/go-serial"
	"github.com/spf13/cobra"
)

// readPoll is the VTIME a reading command opens its port with. Each Read
// returns within this interval even when the line is silent, which bounds how
// late --wait, --idle and Ctrl+C take effect.
const readPoll = 100 * time.Millisecond

// Stop reasons reported by readStream.
const (
	stopUntil       = "until"
	stopIdle        = "idle"
	stopBytes       = "bytes"
	stopTimeout     = "timeout"
	stopInterrupted = "interrupted"
)

// readSpec bounds a read. Zero values disable a condition; with every field
// zero the read runs until ctx is cancelled.
type readSpec struct {
	wait  time.Duration // stop after this long in total
	until []byte        // stop once this sequence has been received
	idle  time.Duration // stop after this much silence, once data has arrived
	bytes int           // stop once at least this many bytes have arrived
}

// addReadFlags registers the flags parsed by parseReadSpec.
func addReadFlags(cmd *cobra.Command, defaultWait time.Duration) {
	cmd.Flags().Duration("wait", defaultWait, "stop reading after this long (0 = until interrupted)")
	cmd.Flags().String("until", "", `stop once this text is received; escapes \r \n \t \0 \\ \xHH are interpreted`)
	cmd.Flags().Duration("idle", 0, "stop after this much silence once data has arrived")
	cmd.Flags().Int("bytes", 0, "stop once at least this many bytes have arrived")
}

func parseReadSpec(cmd *cobra.Command) (readSpec, error) {
	var spec readSpec
	spec.wait, _ = cmd.Flags().GetDuration("wait")
	spec.idle, _ = cmd.Flags().GetDuration("idle")
	spec.bytes, _ = cmd.Flags().GetInt("bytes")
	until, _ := cmd.Flags().GetString("until")

	if spec.wait < 0 || spec.idle < 0 || spec.bytes < 0 {
		return spec, errors.New("--wait, --idle and --bytes must not be negative")
	}
	u, err := unescape(until)
	if err != nil {
		return spec, fmt.Errorf("--until: %w", err)
	}
	spec.until = []byte(u)
	return spec, nil
}

// readReport is the outcome of a read. Data and Hex hold what was received
// when the caller asked readStream to keep it.
type readReport struct {
	Port      string `json:"port,omitempty"`
	Bytes     int    `json:"bytes"`
	Data      string `json:"data"`
	Hex       string `json:"hex"`
	Reason    string `json:"reason"`
	ElapsedMs int64  `json:"elapsed_ms"`
}

// readStream reads from p until a condition in spec is met or ctx is done,
// passing each chunk to onChunk as it arrives. p must be opened with a VTIME
// of readPoll so that silent reads return. The received bytes are kept in the
// report only when keep is set; otherwise memory stays bounded however long
// the stream runs.
func readStream(ctx context.Context, p serial.Port, spec readSpec, keep bool, onChunk func([]byte) error) (readReport, error) {
	var (
		report   readReport
		data     []byte // everything received, when keep is set
		tail     []byte // enough recent bytes to match spec.until across chunks
		buf      = make([]byte, 4096)
		start    = time.Now()
		lastData time.Time
	)

	finish := func(reason string) readReport {
		report.Reason = reason
		report.ElapsedMs = time.Since(start).Milliseconds()
		if keep {
			report.Data = string(data)
			report.Hex = hex.EncodeToString(data)
		}
		return report
	}

	for {
		if ctx.Err() != nil {
			return finish(stopInterrupted), nil
		}
		now := time.Now()
		if spec.wait > 0 && now.Sub(start) >= spec.wait {
			return finish(stopTimeout), nil
		}
		if spec.idle > 0 && !lastData.IsZero() && now.Sub(lastData) >= spec.idle {
			return finish(stopIdle), nil
		}

		n, err := p.Read(buf)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return finish(""), fmt.Errorf("read: %w", err)
		}
		if n == 0 {
			continue
		}

		lastData = time.Now()
		chunk := buf[:n]
		if err := onChunk(chunk); err != nil {
			return finish(""), err
		}
		report.Bytes += n
		if keep {
			data = append(data, chunk...)
		}

		if len(spec.until) > 0 {
			tail = append(tail, chunk...)
			if bytes.Contains(tail, spec.until) {
				return finish(stopUntil), nil
			}
			// Keep only what a match straddling the next chunk could use.
			if excess := len(tail) - (len(spec.until) - 1); excess > 0 {
				tail = append(tail[:0], tail[excess:]...)
			}
		}
		if spec.bytes > 0 && report.Bytes >= spec.bytes {
			return finish(stopBytes), nil
		}
	}
}

// unmet returns an error when the read ended without meeting the condition
// the caller was waiting for, including when it was interrupted first. A read
// bounded only by time or silence has no such condition: an empty result
// simply means nothing arrived.
func (spec readSpec) unmet(r readReport) error {
	switch {
	case len(spec.until) > 0 && r.Reason != stopUntil:
		return fmt.Errorf("%q not received (%s after %d ms, %d bytes read)", spec.until, r.Reason, r.ElapsedMs, r.Bytes)
	case spec.bytes > 0 && len(spec.until) == 0 && r.Reason != stopBytes:
		return fmt.Errorf("only %d of %d bytes received (%s after %d ms)", r.Bytes, spec.bytes, r.Reason, r.ElapsedMs)
	}
	return nil
}

// chunkWriter returns an onChunk callback that streams raw bytes, or
// space-separated hex, to w. The returned done func ends a hex stream with a
// newline.
func chunkWriter(w io.Writer, asHex bool) (onChunk func([]byte) error, done func()) {
	if !asHex {
		return func(b []byte) error {
			_, err := w.Write(b)
			return err
		}, func() {}
	}
	started := false
	return func(b []byte) error {
			for _, c := range b {
				sep := " "
				if !started {
					sep, started = "", true
				}
				if _, err := fmt.Fprintf(w, "%s%02x", sep, c); err != nil {
					return err
				}
			}
			return nil
		}, func() {
			if started {
				fmt.Fprintln(w)
			}
		}
}
