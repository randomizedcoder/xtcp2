package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp"
	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/daemon"
)

func TestParseArgs(t *testing.T) {
	cases := []struct {
		description string
		args        []string
		wantErr     string // substring; empty means valid
		check       func(t *testing.T, o options)
	}{
		{"defaults", nil, "", func(t *testing.T, o options) {
			if o.count != 1 || o.frequency != 10*time.Second || o.dest != "stdout" || o.marshal != "jsonl" {
				t.Errorf("defaults = %+v", o)
			}
		}},
		{"count 0 polls forever", []string{"-count=0"}, "", func(t *testing.T, o options) {
			if o.count != 0 {
				t.Errorf("count = %d, want 0", o.count)
			}
		}},
		{"negative count", []string{"-count=-1"}, "-count must be 0 or more", nil},
		{"negative frequency", []string{"-frequency=-1s"}, "-frequency must not be negative", nil},
		{"summary output", []string{"-marshal", "summary"}, "", func(t *testing.T, o options) {
			if o.marshal != "summary" {
				t.Errorf("marshal = %q", o.marshal)
			}
		}},
		{"unknown marshal", []string{"-marshal", "nope"}, "-marshal must be socket, summary, jsonl, csv or protobuflist", nil},
		{"unknown cookie", []string{"-cookie", "nope"}, "-cookie must be hash or raw", nil},
		{"cookie with a non-record format", []string{"-marshal", "socket", "-cookie", "raw"}, "-cookie applies to the record formats", nil},
		{"positional argument", []string{"extra"}, `unexpected argument "extra"`, nil},
		{"capture with replay", []string{"-replay", "a", "-capture", "b"}, "-capture needs a live poll", nil},
		{"replay alone", []string{"-replay", "a"}, "", func(t *testing.T, o options) {
			if o.replay != "a" {
				t.Errorf("replay = %q", o.replay)
			}
		}},
		{"unknown flag", []string{"-nope"}, "flag provided but not defined", nil},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			o, err := parseArgs(tc.args, io_discard())
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs: %v", err)
			}
			if tc.check != nil {
				tc.check(t, o)
			}
		})
	}
}

// replayFixture is a reply with two sockets, built with the same bytes the
// decoder's own tests use, so run() exercises the output paths end to end.
func TestRunReplay(t *testing.T) {
	reply := buildReply(t, 2)
	path := filepath.Join(t.TempDir(), "capture.bin")
	if err := os.WriteFile(path, reply, 0o600); err != nil {
		t.Fatal(err)
	}
	// The real unprivileged capture: 91 PCBs reported, none listed.
	empty := filepath.Join("..", "..", "pkg", "bsdtcp", "testdata", "macos-27.3-arm64-unprivileged-empty.bin")

	cases := []struct {
		description string
		args        []string
		wantExit    int
		wantOut     []string
		wantNoOut   []string
		wantErr     string
	}{
		{"socket: one line per socket, the kernel's fields", []string{"-replay", path, "-marshal", "socket"},
			exitOK, []string{`"local_port":52341`, `"remote_port":443`, `"state":4`, `"replay":true`, `"kernel_version"`, `"hz":0`, `"uptime_ms":0`}, []string{`"platform"`}, ""},
		{"jsonl: one record per row, by default", []string{"-replay", path},
			exitOK, []string{`"platform":"darwin"`, `"schemaVersion":2`, `"inetDiagMsgState":1`, `"inetDiagMsgSocketDestinationPort":443`, `"recordCounter":"1"`, `"recordCounter":"2"`, `"tcpInfoState":1`}, []string{`"local_port"`}, "cookie: a hash of the socket's kernel address"},
		{"csv: the record columns, the header once", []string{"-replay", path, "-marshal", "csv"},
			exitOK, []string{"schemaVersion,daemonVersion,platform,kernelVersion,timestampNs,", ",2,ESTABLISHED,0,0,52341,443,"}, nil, ""},
		{"raw cookie: the kernel address itself", []string{"-replay", path, "-cookie", "raw"},
			exitOK, nil, nil, "cookie: the socket's kernel address (-cookie raw)"},
		{"replay without a sidecar dates no timer", []string{"-replay", path},
			exitOK, []string{`"recordCounter":"1"`}, nil, ".meta.json beside "},
		{"summary: table and histogram", []string{"-replay", path, "-marshal", "summary"},
			exitOK, []string{"ESTABLISHED", "192.168.1.5:52341", "17.57.145.42:443", "bytes 1280  2 sockets", "ESTABLISHED=1", "LISTEN=1"}, nil, ""},
		{"empty reply decodes to no output", []string{"-replay", empty},
			exitOK, nil, []string{"ESTABLISHED"}, ""},
		{"missing replay file", []string{"-replay", filepath.Join(t.TempDir(), "nope")},
			exitError, nil, nil, "-replay"},
		{"replay to a file", []string{"-replay", path, "-dest", filepath.Join(t.TempDir(), "out.jsonl")},
			exitOK, nil, nil, ""},
		{"layout prints the struct table", []string{"-layout"},
			exitOK, []string{"sizeof xinpgen = 24", "xtcpcb_n.t_srtt 136 4"}, nil, ""},
		{"version", []string{"-version"},
			exitOK, []string{"xtcp2-mac dev"}, nil, ""},
		{"help goes to stdout with exit 0", []string{"-help"},
			exitOK, []string{"Flags:", "-replay string"}, nil, ""},
		{"--help and -h too", []string{"-h"},
			exitOK, []string{"Flags:"}, nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tc.args, &out, &errOut)
			if code != tc.wantExit {
				t.Fatalf("exit = %d, want %d (stderr: %s)", code, tc.wantExit, errOut.String())
			}
			for _, want := range tc.wantOut {
				if !strings.Contains(out.String(), want) {
					t.Errorf("stdout lacks %q; got:\n%s", want, out.String())
				}
			}
			for _, no := range tc.wantNoOut {
				if strings.Contains(out.String(), no) {
					t.Errorf("stdout must not contain %q; got:\n%s", no, out.String())
				}
			}
			if tc.wantErr != "" && !strings.Contains(errOut.String(), tc.wantErr) {
				t.Errorf("stderr lacks %q; got:\n%s", tc.wantErr, errOut.String())
			}
		})
	}
}

// TestRunDaemon collects through a real xtcp2-macd server, on any OS: the
// privilege-separated path, end to end. The server here serves the
// committed macOS capture in place of the sysctl.
func TestRunDaemon(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "pkg", "bsdtcp", "testdata", "macos-27.3-arm64-root.bin"))
	if err != nil {
		t.Fatal(err)
	}
	socket := shortSocketPath(t)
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

	cases := []struct {
		description string
		args        []string
		wantExit    int
		wantOut     []string
		wantErr     string
	}{
		{"summary through the daemon", []string{"-daemon", socket, "-marshal", "summary", "-count", "1"},
			exitOK, []string{"states: 89 sockets", "bytes 54872  89 sockets", "LISTEN=20", "ESTABLISHED=49"}, ""},
		{"socket dump through the daemon", []string{"-daemon", socket, "-marshal", "socket", "-count", "1"},
			exitOK, []string{`"local_port":`, `"replay":false`}, ""},
		{"records through the daemon", []string{"-daemon", socket, "-count", "1"},
			exitOK, []string{`"platform":"darwin"`, `"recordCounter":"89"`}, ""},
		{"-replay and -daemon together", []string{"-daemon", socket, "-replay", "x"},
			exitUsage, nil, "two different sources"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := run(tc.args, &out, &errOut)
			if code != tc.wantExit {
				t.Fatalf("exit = %d, want %d (stderr: %s)", code, tc.wantExit, errOut.String())
			}
			for _, want := range tc.wantOut {
				if !strings.Contains(out.String(), want) {
					t.Errorf("stdout lacks %q; got:\n%s", want, out.String())
				}
			}
			if tc.wantErr != "" && !strings.Contains(errOut.String(), tc.wantErr) {
				t.Errorf("stderr lacks %q; got:\n%s", tc.wantErr, errOut.String())
			}
		})
	}

	t.Run("-capture saves what the daemon returned, for its owner alone", func(t *testing.T) {
		captured := filepath.Join(t.TempDir(), "capture.bin")
		var out, errOut bytes.Buffer
		if code := run([]string{"-daemon", socket, "-capture", captured, "-count", "1"}, &out, &errOut); code != exitOK {
			t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitOK, errOut.String())
		}
		got, err := os.ReadFile(captured)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, fixture) {
			t.Errorf("the capture holds %d bytes, want the daemon's reply of %d", len(got), len(fixture))
		}
		fi, err := os.Stat(captured)
		if err != nil {
			t.Fatal(err)
		}
		if perm := fi.Mode().Perm(); perm != 0o600 {
			t.Errorf("capture mode = %o, want 600: it is the host's whole socket list", perm)
		}
	})

	t.Run("a capture that cannot be written fails the poll", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "no", "such", "dir", "capture.bin")
		var out, errOut bytes.Buffer
		code := run([]string{"-daemon", socket, "-capture", missing, "-count", "1"}, &out, &errOut)
		if code != exitError || !strings.Contains(errOut.String(), "-capture") {
			t.Errorf("exit = %d, stderr %q; want exit %d and a -capture error", code, errOut.String(), exitError)
		}
	})

	cancel()
	if err := <-done; err != nil {
		t.Errorf("server: %v", err)
	}

	t.Run("a daemon that is not root is reported as that, not as an empty host", func(t *testing.T) {
		srv := &daemon.Server{
			Socket:   socket,
			Read:     func() ([]byte, error) { return nil, fmt.Errorf("%w: only root", daemon.ErrUnprivileged) },
			Access:   policy,
			Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
			Deadline: 5 * time.Second,
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { _ = srv.ListenAndServeContext(ctx); close(done) }()
		waitForSocket(t, socket)
		// Gone before the next subtest dials the same path.
		defer func() {
			cancel()
			<-done
		}()

		var out, errOut bytes.Buffer
		if code := run([]string{"-daemon", socket, "-count", "1"}, &out, &errOut); code != exitError {
			t.Fatalf("exit = %d, want %d (stderr: %s)", code, exitError, errOut.String())
		}
		if !strings.Contains(errOut.String(), "xtcp2-macd is not running as root") {
			t.Errorf("stderr = %q", errOut.String())
		}
	})

	t.Run("a daemon that is down names the socket", func(t *testing.T) {
		var out, errOut bytes.Buffer
		if code := run([]string{"-daemon", socket, "-count", "1"}, &out, &errOut); code != exitError {
			t.Fatalf("exit = %d, want %d", code, exitError)
		}
		if !strings.Contains(errOut.String(), socket) {
			t.Errorf("stderr = %q", errOut.String())
		}
	})
}

// waitForSocket blocks until the server has created its socket.
func waitForSocket(t *testing.T, socket string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(socket); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("server did not listen")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// A live poll without macOS fails with the platform message rather than
// pretending to collect. On macOS this would read the real sysctl, so the
// case runs everywhere else only.
func TestRunLiveNeedsMacOS(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("would read the live sysctl on darwin")
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"-count=1"}, &out, &errOut); code != exitError {
		t.Fatalf("exit = %d, want %d", code, exitError)
	}
	if !strings.Contains(errOut.String(), "live collection needs macOS") {
		t.Errorf("stderr = %q", errOut.String())
	}
}

func io_discard() *bytes.Buffer { return &bytes.Buffer{} }

// buildReply writes an n-socket reply by hand, the way the kernel lays it
// out: socket 0 is ESTABLISHED and the rest LISTEN, each one fixed-size PCB
// item with every record tagged, between matching xinpgen ends.
func buildReply(t *testing.T, n int) []byte {
	t.Helper()
	var b bytes.Buffer
	u32 := func(v uint32) []byte { p := make([]byte, 4); binary.LittleEndian.PutUint32(p, v); return p }
	u16 := func(v uint16) []byte { p := make([]byte, 2); binary.BigEndian.PutUint16(p, v); return p } // ports: network byte order, as the kernel keeps them
	u64 := func(v uint64) []byte { p := make([]byte, 8); binary.LittleEndian.PutUint64(p, v); return p }
	xinpgen := func() {
		b.Write(u32(bsdtcp.SizeofXinpgen))
		b.Write(u32(uint32(n)))
		b.Write(u64(7))
		b.Write(u64(9))
	}
	var it []byte
	tag := func(slot, size int, kind uint32) {
		copy(it[slot:], u32(uint32(size)))
		copy(it[slot+4:], u32(kind))
	}
	xinpgen()
	for i := 0; i < n; i++ {
		it = make([]byte, bsdtcp.ItemSize)
		tag(bsdtcp.SlotInpcb, bsdtcp.SizeofXinpcbN, bsdtcp.KindInpcb)
		copy(it[bsdtcp.SlotInpcb+16:], u16(443))   // fport
		copy(it[bsdtcp.SlotInpcb+18:], u16(52341)) // lport
		it[bsdtcp.SlotInpcb+44] = bsdtcp.InpIPv4
		copy(it[bsdtcp.SlotInpcb+48+12:], []byte{17, 57, 145, 42})
		copy(it[bsdtcp.SlotInpcb+64+12:], []byte{192, 168, 1, 5})

		tag(bsdtcp.SlotSocket, bsdtcp.SizeofXsocketN, bsdtcp.KindSocket)
		copy(it[bsdtcp.SlotSocket+bsdtcp.OffXsoFamily:], u32(2)) // xso_family: AF_INET
		copy(it[bsdtcp.SlotSocket+64:], u32(501))                // so_uid
		copy(it[bsdtcp.SlotSocket+8:], u64(uint64(0x1234+i)))    // xso_so

		tag(bsdtcp.SlotRcvBuf, bsdtcp.SizeofXsockbufN, bsdtcp.KindRcvBuf)
		tag(bsdtcp.SlotSndBuf, bsdtcp.SizeofXsockbufN, bsdtcp.KindSndBuf)
		tag(bsdtcp.SlotStats, bsdtcp.SizeofXsockstatN, bsdtcp.KindStats)

		tag(bsdtcp.SlotTCPCB, bsdtcp.SizeofXtcpcbN, bsdtcp.KindTCPCB)
		state := uint32(bsdtcp.TCPSEstablished)
		if i > 0 {
			state = bsdtcp.TCPSListen
		}
		copy(it[bsdtcp.SlotTCPCB+36:], u32(state)) // t_state
		b.Write(it)
	}
	xinpgen()
	return b.Bytes()
}

// shortSocketPath is a unix socket path for one test: short, because macOS
// caps a unix socket path at 104 bytes and a sandboxed build directory can
// exceed that on its own.
func shortSocketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "xtmd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove %s: %v", dir, err)
		}
	})
	return filepath.Join(dir, "s.sock")
}
