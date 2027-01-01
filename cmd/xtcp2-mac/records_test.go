package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp"
	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/daemon"
	"github.com/randomizedcoder/xtcp2/pkg/recordfmt"
	"google.golang.org/protobuf/proto"
)

// startDaemon runs an xtcp2-macd server serving the committed macOS
// capture, on any OS, and returns its socket path and a stop function.
func startDaemon(t *testing.T) (socket string, stop func()) {
	t.Helper()
	fixture, err := os.ReadFile(rootCapture)
	if err != nil {
		t.Fatal(err)
	}
	socket = shortSocketPath(t)
	policy, err := daemon.NewAccessPolicy(nil, []int{os.Getuid()})
	if err != nil {
		t.Fatal(err)
	}
	srv := &daemon.Server{
		Socket:   socket,
		Read:     func() ([]byte, error) { return fixture, nil },
		Access:   policy,
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Deadline: 5 * time.Second,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServeContext(ctx) }()
	waitForSocket(t, socket)
	return socket, func() {
		cancel()
		<-done
	}
}

// rootCapture is the root capture of macOS 27.3 the fixture tests decode.
const rootCapture = "../../pkg/bsdtcp/testdata/macos-27.3-arm64-root.bin"

// TestProtobufListReplay is the end to end: the fixture replayed into a
// protobuflist file reads back as one Envelope of the 89 rows, in order.
func TestProtobufListReplay(t *testing.T) {
	pb := filepath.Join(t.TempDir(), "poll.pb")
	var out, errOut bytes.Buffer
	if code := run([]string{"-replay", rootCapture, "-dest", "file:" + pb, "-marshal", "protobuflist"}, &out, &errOut); code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, errOut.String())
	}
	if out.Len() != 0 {
		t.Fatalf("%d bytes went to stdout, want the file alone", out.Len())
	}
	b, err := os.ReadFile(pb)
	if err != nil {
		t.Fatal(err)
	}
	msg, rest, err := recordfmt.NextDelimited(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 0 {
		t.Fatalf("%d bytes follow the first Envelope, want one Envelope per poll", len(rest))
	}
	var env xtcp_flat_record.Envelope
	if err := proto.Unmarshal(msg, &env); err != nil {
		t.Fatal(err)
	}
	if len(env.GetRow()) != 89 {
		t.Fatalf("%d rows, want 89", len(env.GetRow()))
	}
	for i, r := range env.GetRow() {
		if r.GetRecordCounter() != uint64(i+1) {
			t.Fatalf("row %d has record_counter %d", i, r.GetRecordCounter())
		}
		if r.GetPlatform() != "darwin" || r.GetSchemaVersion() != 2 {
			t.Fatalf("row %d is stamped platform %q, schema_version %d", i, r.GetPlatform(), r.GetSchemaVersion())
		}
	}
	if last := env.GetRow()[88]; last.GetInetDiagMsgFamily() != 10 {
		t.Fatalf("the last row has family %d, want 10 (an IPv6 socket)", last.GetInetDiagMsgFamily())
	}
}

func TestMixedPollWithSocketlessTimeWait(t *testing.T) {
	sockets := []bsdtcp.Socket{
		{Family: 2, TCP: &bsdtcp.TCPControlBlock{State: bsdtcp.TCPSEstablished}},
		{InpVflag: bsdtcp.InpIPv4, TCP: &bsdtcp.TCPControlBlock{State: bsdtcp.TCPSTimeWait}},
	}
	var out bytes.Buffer
	rw := newRecordWriter(marshalProtobufList)
	if _, _, err := rw.write(&out, &bsdtcp.Mapper{}, sockets, time.Now(), 0); err != nil {
		t.Fatal(err)
	}
	msg, rest, err := recordfmt.NextDelimited(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var env xtcp_flat_record.Envelope
	if err := proto.Unmarshal(msg, &env); err != nil {
		t.Fatal(err)
	}
	rows := env.GetRow()
	if len(rest) != 0 || len(rows) != 2 || rows[0].GetInetDiagMsgState() != bsdtcp.LinuxTCPEstablished ||
		rows[1].GetInetDiagMsgState() != bsdtcp.LinuxTCPTimeWait {
		t.Fatalf("expected one envelope with established and TIME_WAIT rows, got %v and %d trailing bytes", rows, len(rest))
	}
}

// TestReplayWrittenOnce: a replay is one fixed reply, whatever -count says.
func TestReplayWrittenOnce(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"-replay", rootCapture, "-count", "3", "-frequency", "0", "-marshal", "protobuflist"}, &out, &errOut); code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, errOut.String())
	}
	b := out.Bytes()
	_, rest, err := recordfmt.NextDelimited(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(rest) != 0 {
		t.Fatalf("%d bytes follow the Envelope: a replay was written more than once", len(rest))
	}
}

func TestReplaySidecar(t *testing.T) {
	// A capture made through the daemon, which writes the sidecar beside
	// it; each case then rewrites or removes that sidecar.
	socket, stop := startDaemon(t)
	defer stop()
	capture := filepath.Join(t.TempDir(), "capture.bin")
	var out, errOut bytes.Buffer
	if code := run([]string{"-daemon", socket, "-capture", capture, "-count", "1"}, &out, &errOut); code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, errOut.String())
	}
	readAt := time.Unix(1_700_000_000, 0)
	sidecar := bsdtcp.CaptureMeta{
		ReadTimeNS:    readAt.UnixNano(),
		UptimeMS:      1,
		Hostname:      "mac",
		KernelVersion: "27.3.0",
		OSVersion:     "27.3.1",
		BootSession:   "BOOT",
	}
	cases := []struct {
		description string
		sidecar     *bsdtcp.CaptureMeta
		malformed   bool
		wantExit    int
		wantOut     []string
		wantNoOut   []string
		wantErr     string
	}{
		{"with the sidecar, the timers are dated and the host is stamped", &sidecar, false,
			exitOK, []string{`"inetDiagMsgExpires":`, `"hostname":"mac"`, `"kernelVersion":"27.3.0"`, `"hostBootId":"BOOT"`, `"timestampNs":"1700000000000000000"`}, nil, ""},
		{"without the sidecar, no timer is dated and the log says why", nil, false,
			exitOK, []string{`"recordCounter":"89"`}, []string{`"inetDiagMsgExpires":`, `"hostname":"mac"`}, "inet_diag_msg_expires is 0"},
		{"a malformed sidecar is an error, not an undated record", &sidecar, true,
			exitError, nil, []string{`"recordCounter"`}, "capture meta"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			side := bsdtcp.CaptureMetaPath(capture)
			switch {
			case tc.sidecar == nil:
				if err := os.Remove(side); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			case tc.malformed:
				if err := os.WriteFile(side, []byte("{not json"), 0o600); err != nil {
					t.Fatal(err)
				}
			default:
				if err := bsdtcp.WriteCaptureMeta(capture, *tc.sidecar); err != nil {
					t.Fatal(err)
				}
			}
			out, errOut := new(bytes.Buffer), new(bytes.Buffer)
			code := run([]string{"-replay", capture}, out, errOut)
			if code != tc.wantExit {
				t.Fatalf("exit = %d, want %d (stderr: %s)", code, tc.wantExit, errOut.String())
			}
			for _, want := range tc.wantOut {
				if !strings.Contains(out.String(), want) {
					t.Errorf("stdout lacks %q", want)
				}
			}
			for _, no := range tc.wantNoOut {
				if strings.Contains(out.String(), no) {
					t.Errorf("stdout must not contain %q", no)
				}
			}
			if !strings.Contains(errOut.String(), tc.wantErr) {
				t.Errorf("stderr lacks %q; got:\n%s", tc.wantErr, errOut.String())
			}
		})
	}
}

func TestCaptureWritesSidecar(t *testing.T) {
	// Through the daemon, on any OS: the sidecar is written beside the
	// capture with the host facts and the read time.
	socket, stop := startDaemon(t)
	defer stop()
	captured := filepath.Join(t.TempDir(), "capture.bin")
	var out, errOut bytes.Buffer
	if code := run([]string{"-daemon", socket, "-capture", captured, "-count", "1"}, &out, &errOut); code != exitOK {
		t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, errOut.String())
	}
	meta, err := bsdtcp.ReadCaptureMeta(captured)
	if err != nil {
		t.Fatal(err)
	}
	if meta == nil {
		t.Fatal("no sidecar beside the capture")
	}
	if meta.ReadTimeNS == 0 {
		t.Errorf("the sidecar has no read time: %+v", meta)
	}
	b, err := os.ReadFile(bsdtcp.CaptureMetaPath(captured))
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"read_time_ns", "uptime_ms", "hostname", "kernel_version", "os_version", "boot_session"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("the sidecar lacks %q: %s", k, b)
		}
	}
	fi, err := os.Stat(bsdtcp.CaptureMetaPath(captured))
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("sidecar mode = %o, want 600: it names the host", perm)
	}
}

func TestSplitEnvelopes(t *testing.T) {
	const rowsCap = recordfmt.EnvelopeFlushThresholdRows
	// A row of 2 KiB: the byte cap trips at about 380 of them, far below the
	// row cap.
	fat := &xtcp_flat_record.XtcpFlatRecord{Location: strings.Repeat("x", 2048)}
	thin := &xtcp_flat_record.XtcpFlatRecord{Hostname: strings.Repeat("h", 50)}
	cases := []struct {
		description string
		rows        int
		fat         bool
		expected    []int // rows per Envelope
	}{
		{"no rows is no Envelope", 0, false, nil},
		{"a poll under both caps is one Envelope", 89, false, []int{89}},
		{"a poll of thin rows splits at the row cap", rowsCap + 1, false, []int{rowsCap, 1}},
		{"a poll of fat rows splits at the byte cap", 1000, true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			rows := make([]*xtcp_flat_record.XtcpFlatRecord, tc.rows)
			for i := range rows {
				rows[i] = thin
				if tc.fat {
					rows[i] = fat
				}
			}
			var got []int
			for _, env := range splitEnvelopes(rows) {
				got = append(got, len(env.GetRow()))
				size := 0
				if len(env.GetRow()) > rowsCap {
					t.Errorf("an Envelope holds %d rows, over the row cap of %d", len(env.GetRow()), rowsCap)
				}
				for _, r := range env.GetRow() {
					size += recordfmt.EnvelopeRowBytes(r)
				}
				// Like the daemon, an Envelope closes once it is over a cap, so it
				// may exceed the byte cap by less than its last row.
				last := env.GetRow()[len(env.GetRow())-1]
				if size-recordfmt.EnvelopeRowBytes(last) > recordfmt.EnvelopeFlushThresholdBytes {
					t.Errorf("an Envelope is %d bytes before its last row, over the byte cap of %d", size, recordfmt.EnvelopeFlushThresholdBytes)
				}
			}
			if tc.rows == 0 {
				if len(got) != 0 {
					t.Fatalf("%v Envelopes for no rows, want none", got)
				}
				return
			}
			if tc.expected == nil {
				if len(got) < 2 {
					t.Fatalf("%d Envelopes for %d fat rows, want the byte cap to split them", len(got), len(rows))
				}
				return
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.expected) {
				t.Fatalf("Envelopes of %v rows, want %v", got, tc.expected)
			}
		})
	}
}
