package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/allbin/go-serial"
)

// scriptedPort replays chunks from Read, one per call, then reports silence.
// An empty chunk stands for one silent poll interval. Methods other than Read
// are not used by readStream and panic through the nil embedded interface.
type scriptedPort struct {
	serial.Port
	chunks [][]byte
	poll   time.Duration
}

func (p *scriptedPort) Read(buf []byte) (int, error) {
	if len(p.chunks) == 0 {
		time.Sleep(p.poll)
		return 0, nil
	}
	chunk := p.chunks[0]
	p.chunks = p.chunks[1:]
	if chunk == nil {
		return 0, syscall.EINTR
	}
	if len(chunk) == 0 {
		time.Sleep(p.poll)
	}
	return copy(buf, chunk), nil
}

func newScripted(chunks ...string) *scriptedPort {
	p := &scriptedPort{poll: 5 * time.Millisecond}
	for _, c := range chunks {
		p.chunks = append(p.chunks, []byte(c))
	}
	return p
}

func TestReadStreamStopConditions(t *testing.T) {
	tests := []struct {
		name       string
		chunks     []string
		spec       readSpec
		wantReason string
		wantData   string
	}{
		{
			name:       "until split across chunks",
			chunks:     []string{"AT\r\nO", "K\r\n", "late"},
			spec:       readSpec{until: []byte("OK\r\n"), wait: time.Second},
			wantReason: stopUntil,
			wantData:   "AT\r\nOK\r\n",
		},
		{
			name:       "bytes",
			chunks:     []string{"abc", "def", "ghi"},
			spec:       readSpec{bytes: 5, wait: time.Second},
			wantReason: stopBytes,
			wantData:   "abcdef",
		},
		{
			name:       "idle after data",
			chunks:     []string{"", "", "hello"},
			spec:       readSpec{idle: 20 * time.Millisecond, wait: time.Second},
			wantReason: stopIdle,
			wantData:   "hello",
		},
		{
			name:       "wait with nothing received",
			spec:       readSpec{wait: 30 * time.Millisecond, idle: 10 * time.Millisecond},
			wantReason: stopTimeout,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var streamed bytes.Buffer
			onChunk, _ := chunkWriter(&streamed, false)
			r, err := readStream(context.Background(), newScripted(tt.chunks...), tt.spec, true, onChunk)
			if err != nil {
				t.Fatal(err)
			}
			if r.Reason != tt.wantReason {
				t.Errorf("reason = %q, want %q", r.Reason, tt.wantReason)
			}
			if r.Data != tt.wantData || streamed.String() != tt.wantData {
				t.Errorf("data = %q, streamed = %q, want %q", r.Data, streamed.String(), tt.wantData)
			}
			if r.Bytes != len(tt.wantData) {
				t.Errorf("bytes = %d, want %d", r.Bytes, len(tt.wantData))
			}
		})
	}
}

func TestReadStreamUntilWithoutKeep(t *testing.T) {
	var streamed bytes.Buffer
	onChunk, _ := chunkWriter(&streamed, false)
	p := newScripted("xxxxEN", "", "D", "after")
	r, err := readStream(context.Background(), p, readSpec{until: []byte("END"), wait: time.Second}, false, onChunk)
	if err != nil || r.Reason != stopUntil {
		t.Fatalf("reason = %q, err = %v; want until across chunks", r.Reason, err)
	}
	if r.Data != "" || streamed.String() != "xxxxEND" {
		t.Errorf("data = %q (want not kept), streamed = %q", r.Data, streamed.String())
	}
}

func TestReadStreamRetriesEINTR(t *testing.T) {
	p := newScripted("a")
	p.chunks = append([][]byte{nil}, p.chunks...)
	r, err := readStream(context.Background(), p, readSpec{bytes: 1, wait: time.Second}, true, func([]byte) error { return nil })
	if err != nil || r.Data != "a" {
		t.Fatalf("got %q, %v; want the byte after EINTR", r.Data, err)
	}
}

func TestReadStreamInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := readStream(ctx, newScripted(), readSpec{until: []byte("x")}, false, func([]byte) error { return nil })
	if err != nil || r.Reason != stopInterrupted {
		t.Fatalf("reason = %q, err = %v; want interrupted", r.Reason, err)
	}
	if err := (readSpec{until: []byte("x")}).unmet(r); err == nil {
		t.Error("interrupted before --until matched should be an error")
	}
	if err := (readSpec{}).unmet(r); err != nil {
		t.Errorf("interrupting an unconditioned read is not an error: %v", err)
	}
}

func TestReadSpecUnmet(t *testing.T) {
	until := readSpec{until: []byte("OK")}
	if err := until.unmet(readReport{Reason: stopTimeout}); err == nil {
		t.Error("until not received should be an error")
	}
	if err := until.unmet(readReport{Reason: stopUntil}); err != nil {
		t.Errorf("until received: %v", err)
	}
	if err := (readSpec{bytes: 4}).unmet(readReport{Reason: stopIdle, Bytes: 2}); err == nil {
		t.Error("short byte count should be an error")
	}
	if err := (readSpec{idle: time.Second}).unmet(readReport{Reason: stopTimeout}); err != nil {
		t.Errorf("a read bounded only by time has no unmet condition: %v", err)
	}
}

func TestChunkWriterHex(t *testing.T) {
	var buf bytes.Buffer
	onChunk, done := chunkWriter(&buf, true)
	_ = onChunk([]byte{0x01, 0xab})
	_ = onChunk([]byte{0xff})
	done()
	if got := buf.String(); got != "01 ab ff\n" {
		t.Errorf("hex = %q", got)
	}
}

func TestUnescape(t *testing.T) {
	good := map[string]string{
		`plain`:        "plain",
		`AT\r\n`:       "AT\r\n",
		`a\tb\0c`:      "a\tb\x00c",
		`\x02data\x03`: "\x02data\x03",
		`back\\slash`:  `back\slash`,
	}
	for in, want := range good {
		got, err := unescape(in)
		if err != nil || got != want {
			t.Errorf("unescape(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{`trailing\`, `\q`, `\x4`, `\xzz`} {
		if _, err := unescape(in); err == nil {
			t.Errorf("unescape(%q) should fail", in)
		}
	}
}

func TestParseHexString(t *testing.T) {
	for in, want := range map[string]string{
		"48656c6c6f":     "Hello",
		"48 65 6C 6c 6f": "Hello",
		"0x48 0x65":      "He",
		"01 03\n00 00":   "\x01\x03\x00\x00",
	} {
		got, err := parseHexString(in)
		if err != nil || got != want {
			t.Errorf("parseHexString(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"4", "4g", "zz"} {
		if _, err := parseHexString(in); err == nil {
			t.Errorf("parseHexString(%q) should fail", in)
		}
	}
}

func TestSendArgsOrder(t *testing.T) {
	dev := filepath.Join(t.TempDir(), "notadevice")
	if err := os.WriteFile(dev, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	// /dev/null is a character device on every Linux system.
	port, data, err := sendArgs([]string{"/dev/null", "hello"})
	if err != nil || port != "/dev/null" || data != "hello" {
		t.Errorf("port-first: got %q %q %v", port, data, err)
	}
	port, data, err = sendArgs([]string{"hello", "/dev/null"})
	if err != nil || port != "/dev/null" || data != "hello" {
		t.Errorf("legacy data-first: got %q %q %v", port, data, err)
	}
	// Neither is a device: take the documented order and let open fail.
	port, data, _ = sendArgs([]string{dev, "hello"})
	if port != dev || data != "hello" {
		t.Errorf("no device: got %q %q", port, data)
	}
}

func TestResolvePort(t *testing.T) {
	for in, want := range map[string]string{
		"ttyUSB0":      "/dev/ttyUSB0",
		"/dev/ttyACM1": "/dev/ttyACM1",
		"./pty":        "./pty",
	} {
		if got := resolvePort(in); got != want {
			t.Errorf("resolvePort(%q) = %q, want %q", in, got, want)
		}
	}
}
