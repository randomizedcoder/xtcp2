package attribution

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/treatment/reconcile"
	"golang.org/x/sys/unix"
)

// inotifyEvent encodes one struct inotify_event the way the kernel does: the
// fixed header, then a NUL-padded name of ev.Len bytes.
func inotifyEvent(mask uint32, name string, nameLen int) []byte {
	b := make([]byte, unix.SizeofInotifyEvent+nameLen)
	binary.NativeEndian.PutUint32(b[4:], mask)
	binary.NativeEndian.PutUint32(b[12:], uint32(nameLen))
	copy(b[unix.SizeofInotifyEvent:], name)
	return b
}

func concat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestClassifyEvents(t *testing.T) {
	snap := reconcile.SnapshotFile
	tests := []struct {
		name        string
		description string
		buf         []byte
		expected    [2]bool // changed, gone
	}{
		{"snapshot_renamed_in", "positive: IN_MOVED_TO of the snapshot is a change",
			inotifyEvent(unix.IN_MOVED_TO, snap, 32), [2]bool{true, false}},
		{"dir_deleted", "positive: IN_DELETE_SELF means the directory went away",
			inotifyEvent(unix.IN_DELETE_SELF, "", 0), [2]bool{false, true}},
		{"other_file", "negative: a write to some other file in the directory is ignored",
			inotifyEvent(unix.IN_CLOSE_WRITE, "lock", 16), [2]bool{false, false}},
		{"empty", "boundary: a zero-length read reports nothing",
			nil, [2]bool{false, false}},
		{"short_header", "boundary: fewer bytes than one header are ignored",
			inotifyEvent(unix.IN_MOVED_TO, snap, 32)[:unix.SizeofInotifyEvent-1], [2]bool{false, false}},
		{"name_past_end", "boundary: a name running past the read is not matched",
			inotifyEvent(unix.IN_MOVED_TO, snap, 32)[:unix.SizeofInotifyEvent+4], [2]bool{false, false}},
		{"overflow", "corner: IN_Q_OVERFLOW forces a refresh even without a name",
			inotifyEvent(unix.IN_Q_OVERFLOW, "", 0), [2]bool{true, false}},
		{"several_in_one_read", "corner: a later event in the same read is still seen",
			concat(inotifyEvent(unix.IN_CREATE, "lock", 16), inotifyEvent(unix.IN_MOVED_TO, snap, 32)), [2]bool{true, false}},
		{"change_then_gone", "corner: both flags are reported when one read holds both",
			concat(inotifyEvent(unix.IN_MOVED_TO, snap, 32), inotifyEvent(unix.IN_IGNORED, "", 0)), [2]bool{true, true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			changed, gone := classifyEvents(tc.buf)
			if got := [2]bool{changed, gone}; got != tc.expected {
				t.Errorf("%s: (changed, gone) = %v, want %v", tc.description, got, tc.expected)
			}
		})
	}
}

// errReader fails every read with err.
type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func TestReadEventsExit(t *testing.T) {
	tests := []struct {
		name        string
		description string
		err         error
		expected    int // "inotify read" log lines
	}{
		{"closed", "positive: Run closing the file is the normal exit and is silent", os.ErrClosed, 0},
		{"wrapped_closed", "boundary: os.ErrClosed is recognized through wrapping",
			fmt.Errorf("read inotify: %w", os.ErrClosed), 0},
		{"other_error", "negative: any other error ends the watch and says polling continues",
			errors.New("boom"), 1},
		{"eof", "corner: EOF is not a close Run asked for, so it is logged", io.EOF, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var sink logSink
			w := &Watcher{cfg: WatchConfig{Poll: time.Minute, Log: sink.printf}}
			done := make(chan struct{})
			go func() { defer close(done); w.readEvents(errReader{tc.err}, make(chan bool, 1)) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatalf("%s: readEvents did not return", tc.description)
			}
			if got := sink.count("inotify read"); got != tc.expected {
				t.Errorf("%s: %d log lines, want %d", tc.description, got, tc.expected)
			}
		})
	}
}

// TestReadEventsDeliversThenStops drives readEvents over a real pipe: an event
// arrives as a notification, and closing the read end ends the loop at once.
func TestReadEventsDeliversThenStops(t *testing.T) {
	r, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer wr.Close()
	var sink logSink
	w := &Watcher{cfg: WatchConfig{Poll: time.Minute, Log: sink.printf}}
	events := make(chan bool, 1)
	done := make(chan struct{})
	go func() { defer close(done); w.readEvents(r, events) }()
	if _, err := wr.Write(inotifyEvent(unix.IN_MOVED_TO, reconcile.SnapshotFile, 32)); err != nil {
		t.Fatal(err)
	}
	select {
	case changed := <-events:
		if !changed {
			t.Fatal("snapshot rename reported as the directory going away")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no notification for a snapshot rename")
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("readEvents still blocked after its file was closed")
	}
	if n := sink.count("inotify read"); n != 0 {
		t.Errorf("a requested close was logged %d times", n)
	}
}

// TestWatcherRunLeavesNoReader is the regression for the stolen-chunk bug:
// once Run returns, nothing it started may read a descriptor number the
// process reuses. The stack check is the deterministic half: the old reader
// outlived Run by up to its 1 s poll. Each round then pushes data through a
// fresh pipe (which takes the lowest free number, the one inotify just gave
// up) and checks every byte arrives. Run returning well inside the old 1 s
// poll timeout also shows the reader is woken by the close, not by a timeout.
func TestWatcherRunLeavesNoReader(t *testing.T) {
	const rounds = 20
	payload := strings.Repeat("0123456789abcdef\n", 256) // 4 KiB, within one pipe buffer
	for i := range rounds {
		w, err := NewWatcher(WatchConfig{Dir: t.TempDir(), NetnsInode: 7, Poll: time.Hour, Log: func(string, ...any) {}}, &Stamper{})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); w.Run(ctx) }()
		time.Sleep(5 * time.Millisecond) // let Run reach its select with the reader started
		start := time.Now()
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("round %d: Run did not return after cancel", i)
		}
		if took := time.Since(start); took > 500*time.Millisecond {
			t.Errorf("round %d: Run took %s to return; the reader should wake on close", i, took)
		}
		stacks := make([]byte, 1<<20)
		if st := string(stacks[:runtime.Stack(stacks, true)]); strings.Contains(st, "attribution.(*Watcher).readEvents") {
			t.Fatalf("round %d: Run returned while its inotify reader was still running:\n%s", i, st)
		}

		r, wr, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := wr.WriteString(payload); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond) // give a leaked reader its chance
		if err := wr.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != payload {
			t.Fatalf("round %d: pipe delivered %d of %d bytes; something still reads a closed watcher's descriptor", i, len(got), len(payload))
		}
	}
}
