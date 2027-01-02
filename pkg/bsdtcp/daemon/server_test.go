package daemon

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"
)

// startServer runs a Server on a socket in a temporary directory and blocks
// until it accepts. The group is the test user's own, so the group rule can
// be exercised on any machine the tests run on.
// discardLog is a logger for servers whose log the test does not read.
func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// socketPath is a unix socket path for one test. macOS caps sun_path at 104
// bytes and a sandboxed build directory alone can exceed that, so the
// socket lives in /tmp under a short random directory, removed at the end.
func socketPath(t *testing.T) string {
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

func startServer(t *testing.T, p *AccessPolicy, read Reader) (string, func()) {
	t.Helper()
	socket := socketPath(t)
	srv := &Server{
		Socket:   socket,
		Read:     read,
		Access:   p,
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Deadline: 5 * time.Second,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServeContext(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("server exited before listening: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("server did not create its socket")
		}
		time.Sleep(2 * time.Millisecond)
	}
	return socket, func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("ListenAndServeContext: %v", err)
		}
	}
}

// testGroup is the name of the test user's primary group.
func testGroup(t *testing.T) string {
	t.Helper()
	g, err := user.LookupGroupId(fmt.Sprint(os.Getgid()))
	if err != nil {
		t.Fatalf("lookup group %d: %v", os.Getgid(), err)
	}
	return g.Name
}

// allowSelf is a policy that serves the test user by uid, whoever runs
// the tests (root in the Nix sandbox, a developer otherwise).
func allowSelf(t *testing.T) *AccessPolicy {
	t.Helper()
	p, err := NewAccessPolicy(nil, []int{os.Getuid()})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// fixture is the committed macOS 27.3 root capture: 89 PCBs, 54 KB.
func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("../testdata/macos-27.3-arm64-root.bin")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return b
}

func TestFetch(t *testing.T) {
	raw := fixture(t)
	var calls int
	read := func() ([]byte, error) { calls++; return raw, nil }
	p, err := NewAccessPolicy([]string{testGroup(t)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	socket, stop := startServer(t, p, read)
	defer stop()

	before := time.Now()
	got, readAt, err := (&Client{Socket: socket}).Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Errorf("reply is %d bytes, the fixture is %d; they differ", len(got), len(raw))
	}
	if readAt.Before(before) || readAt.After(time.Now()) {
		t.Errorf("read time %v is outside [%v, now]", readAt, before)
	}
	if calls != 1 {
		t.Errorf("reader called %d times, want 1", calls)
	}

	// The socket is root-owned where the test runs as root, always in the
	// group, and never open to others.
	fi, err := os.Stat(socket)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o660 {
		t.Errorf("socket mode is %o, want 660", perm)
	}
	if fi.Mode()&os.ModeSocket == 0 {
		t.Errorf("%s is not a socket", socket)
	}
	if os.Geteuid() == 0 {
		if sys, ok := fi.Sys().(*syscall.Stat_t); ok && sys.Uid != 0 {
			t.Errorf("socket uid is %d, want 0", sys.Uid)
		}
	}
}

func TestAccess(t *testing.T) {
	group := testGroup(t)
	other := "no-such-group-xtcp2-test"
	cases := []struct {
		description string
		groups      []string
		uids        []int
		allowRoot   bool
		cred        PeerCred
		wantAllowed bool
	}{
		{"root is served by default", []string{group}, nil, true, PeerCred{UID: 0}, true},
		{"root refused when the root rule is off", []string{group}, nil, false, PeerCred{UID: 0}, false},
		{"a listed uid is served", []string{group}, []int{1234}, true, PeerCred{UID: 1234}, true},
		{"an unlisted uid is refused", []string{group}, []int{1234}, true, PeerCred{UID: 1235, GID: 1, Groups: []int{1}}, false},
		{"the primary gid in the group is served", []string{group}, nil, false, PeerCred{UID: 501, GID: ownGid(t)}, true},
		{"a supplementary gid in the group is served", []string{group}, nil, false, PeerCred{UID: 501, GID: 20, Groups: []int{20, ownGid(t)}}, true},
		{"no groups configured serves nobody but root", nil, nil, true, PeerCred{UID: 501, GID: ownGid(t)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			p := &AccessPolicy{UIDs: tc.uids, Groups: tc.groups, AllowRoot: tc.allowRoot, gids: map[int]bool{}}
			for _, g := range tc.groups {
				grp, err := user.LookupGroup(g)
				if err != nil {
					t.Fatal(err)
				}
				gid, err := strconv.Atoi(grp.Gid)
				if err != nil {
					t.Fatal(err)
				}
				p.gids[gid] = true
			}
			if got := p.Allowed(tc.cred); got != tc.wantAllowed {
				t.Errorf("Allowed = %v, want %v", got, tc.wantAllowed)
			}
		})
	}
	if _, err := NewAccessPolicy([]string{other}, nil); err == nil {
		t.Errorf("unknown group %q was accepted", other)
	}
}

func ownGid(t *testing.T) int {
	t.Helper()
	g, err := user.LookupGroupId(fmt.Sprint(os.Getgid()))
	if err != nil {
		t.Fatal(err)
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		t.Fatal(err)
	}
	return gid
}

func TestRefusedAndErrors(t *testing.T) {
	raw := fixture(t)
	nobody, err := NewAccessPolicy(nil, []int{12345})
	if err != nil {
		t.Fatal(err)
	}
	nobody.AllowRoot = false
	own, err := NewAccessPolicy(nil, []int{os.Getuid()})
	if err != nil {
		t.Fatal(err)
	}
	own.AllowRoot = false
	groupOnly, err := NewAccessPolicy([]string{testGroup(t)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	groupOnly.AllowRoot = false

	cases := []struct {
		description string
		policy      *AccessPolicy
		read        Reader
		wantErr     error
	}{
		{"a caller on nobody's list is refused", nobody, func() ([]byte, error) { return raw, nil }, ErrRefused},
		{"the listed uid is served", own, func() ([]byte, error) { return raw, nil }, nil},
		{"a member of the group is served", groupOnly, func() ([]byte, error) { return raw, nil }, nil},
		{"a failing read is reported, not hidden", own, func() ([]byte, error) { return nil, errors.New("sysctl: operation not permitted") }, ErrReadFailed},
		{"a daemon that is not root says so, by status", own, func() ([]byte, error) {
			return nil, fmt.Errorf("%w: only root is shown the list", ErrUnprivileged)
		}, ErrUnprivileged},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			socket, stop := startServer(t, tc.policy, tc.read)
			defer stop()
			_, _, err := (&Client{Socket: socket}).Fetch(context.Background())
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("Fetch: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Fetch error = %v, want %v", err, tc.wantErr)
			}
			var reply *Error
			if !errors.As(err, &reply) || reply.Status != tc.wantErr.(*statusError).status {
				t.Errorf("status %v does not match %v", err, tc.wantErr)
			}
		})
	}
}

func TestBadRequestAndNotADaemon(t *testing.T) {
	socket, stop := startServer(t, allowSelf(t), func() ([]byte, error) { return nil, nil })
	defer stop()

	t.Run("a request of the wrong version", func(t *testing.T) {
		conn, err := net.Dial("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if _, err := conn.Write([]byte{2}); err != nil {
			t.Fatal(err)
		}
		f, err := ReadFrame(conn)
		if err != nil {
			t.Fatal(err)
		}
		if f.Status != StatusBadRequest {
			t.Errorf("status = %d, want %d", f.Status, StatusBadRequest)
		}
	})
	t.Run("a closed connection without a request", func(t *testing.T) {
		conn, err := net.Dial("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("something else listening on the path", func(t *testing.T) {
		path := socketPath(t)
		ln, err := net.Listen("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				// Wait for the request so closing the connection cannot race
				// the client's write and hide the invalid reply header.
				if err := ReadRequest(c); err != nil {
					t.Errorf("read request: %v", err)
				} else if _, err := c.Write([]byte("NOPE NOPE NOPE NOPE NOPE NOPE")); err != nil {
					t.Errorf("write: %v", err)
				}
				if err := c.Close(); err != nil {
					t.Errorf("close: %v", err)
				}
			}
		}()
		_, _, err = (&Client{Socket: path}).Fetch(context.Background())
		if !errors.Is(err, ErrBadMagic) {
			t.Fatalf("Fetch error = %v, want %v", err, ErrBadMagic)
		}
	})
	t.Run("nothing listening", func(t *testing.T) {
		_, _, err := (&Client{Socket: socketPath(t)}).Fetch(context.Background())
		if err == nil {
			t.Fatal("Fetch succeeded with no daemon")
		}
	})
}

func TestListenRefusesNonSocket(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := &Server{
		Socket: path, Read: func() ([]byte, error) { return nil, nil }, Access: &AccessPolicy{},
		Log: discardLog(),
	}
	if err := srv.ListenAndServeContext(context.Background()); !errors.Is(err, ErrSocketInUse) {
		t.Fatalf("ListenAndServeContext error = %v, want %v", err, ErrSocketInUse)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "precious" {
		t.Errorf("the file was disturbed: %q, %v", b, err)
	}
}

func TestStaleSocketIsReplaced(t *testing.T) {
	socket := socketPath(t)
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	// Closing leaves the socket file behind, as a killed daemon does.
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	srv := &Server{
		Socket: socket, Read: func() ([]byte, error) { return []byte("ok"), nil }, Access: allowSelf(t),
		Log: discardLog(),
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServeContext(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server did not create its socket")
		}
		time.Sleep(2 * time.Millisecond)
	}
	raw, _, err := (&Client{Socket: socket}).Fetch(context.Background())
	if err != nil || string(raw) != "ok" {
		t.Fatalf("Fetch = %q, %v; want ok", raw, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("ListenAndServeContext: %v", err)
	}
	if _, err := os.Stat(socket); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket still exists after shutdown: %v", err)
	}
}

func TestConcurrentFetches(t *testing.T) {
	raw := fixture(t)
	socket, stop := startServer(t, allowSelf(t), func() ([]byte, error) { return raw, nil })
	defer stop()

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, _, err := (&Client{Socket: socket}).Fetch(context.Background())
			if err != nil {
				errs <- err
				return
			}
			if !bytes.Equal(got, raw) {
				errs <- fmt.Errorf("reply differs from the fixture")
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestFrame(t *testing.T) {
	at := time.Unix(1_700_000_000, 1234)
	cases := []struct {
		description string
		frame       Frame
		wantBytes   int
	}{
		{"empty body", Frame{Status: StatusRefused, ReadAt: at}, headerLen},
		{"a body", Frame{Status: StatusOK, ReadAt: at, Body: make([]byte, 1000)}, headerLen + 1000},
		{"no read time", Frame{Status: StatusOK}, headerLen},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			var buf bytes.Buffer
			if err := WriteFrame(&buf, tc.frame); err != nil {
				t.Fatal(err)
			}
			if buf.Len() != tc.wantBytes {
				t.Errorf("frame is %d bytes, want %d", buf.Len(), tc.wantBytes)
			}
			got, err := ReadFrame(&buf)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != tc.frame.Status || !bytes.Equal(got.Body, tc.frame.Body) {
				t.Errorf("round trip changed the frame: %+v", got)
			}
			if !tc.frame.ReadAt.IsZero() && !got.ReadAt.Equal(tc.frame.ReadAt) {
				t.Errorf("read time = %v, want %v", got.ReadAt, tc.frame.ReadAt)
			}
			if tc.frame.ReadAt.IsZero() && !got.ReadAt.IsZero() {
				t.Errorf("read time = %v, want zero", got.ReadAt)
			}
		})
	}
}

func TestReadFrameRejects(t *testing.T) {
	good := func() []byte {
		var buf bytes.Buffer
		if err := WriteFrame(&buf, Frame{Status: StatusOK, Body: []byte("abc")}); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	magic := good()
	copy(magic, "NOPE")
	version := good()
	version[4] = 9
	huge := good()
	huge[20], huge[21], huge[22], huge[23] = 0xff, 0xff, 0xff, 0x7f
	truncated := good()[:len(good())-1]

	cases := []struct {
		description string
		input       []byte
		wantErr     error
	}{
		{"nothing", nil, io.EOF},
		{"a short header", good()[:10], io.ErrUnexpectedEOF},
		{"another protocol's magic", magic, ErrBadMagic},
		{"another protocol version", version, ErrBadVersion},
		{"a length above the cap", huge, ErrTooLarge},
		{"a body cut short", truncated, io.ErrUnexpectedEOF},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			_, err := ReadFrame(bytes.NewReader(tc.input))
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("ReadFrame error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestReadRequestRejects(t *testing.T) {
	cases := []struct {
		description string
		input       []byte
		wantErr     error
	}{
		{"the protocol version", []byte{1}, nil},
		{"a later version", []byte{2}, ErrBadVersion},
		{"no byte", nil, io.EOF},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			err := ReadRequest(bytes.NewReader(tc.input))
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("ReadRequest error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}
