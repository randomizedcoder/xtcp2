package goip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TestNetnsList: names in directory order with their nsids. The map's asks
// come first, then one per name, as ip's do.
func TestNetnsList(t *testing.T) {
	type result struct {
		lines string // sorted, since readdir's order is the file system's
		err   error
	}
	ids := map[string]int32{"a": 7, "b": 0, "c": -1, "d": 9, "e": -1}
	cookies := map[string]uint64{"d": 1<<64 - 1, "e": 0}
	prev := netnsCookie
	t.Cleanup(func() { netnsCookie = prev })
	netnsCookie = func(path string) (uint64, bool) {
		v, ok := cookies[filepath.Base(path)]
		return v, ok
	}
	tests := []struct {
		description string
		names       []string
		noDir, json bool
		details     bool
		args        string
		expected    result
	}{
		{description: "positive: -j has the cookie, after the id", names: []string{"a", "d"}, json: true, args: "list",
			expected: result{lines: `[{"name":"a","id":7},{"name":"d","id":9,"cookie":18446744073709551615}]`}},
		{description: "positive: -d has it in the text", names: []string{"d", "e"}, details: true, args: "list",
			expected: result{lines: "d (id: 9) (cookie: 18446744073709551615)|e (cookie: 0)"}},
		{description: "negative: the text without -d does not", names: []string{"d"}, args: "list", expected: result{lines: "d (id: 9)"}},
		{description: "negative: -d on a kernel with no cookie", names: []string{"a"}, details: true, args: "list",
			expected: result{lines: "a (id: 7)"}},
		{description: "positive: an id is shown", names: []string{"a"}, args: "list", expected: result{lines: "a (id: 7)"}},
		{description: "positive: -j", names: []string{"a"}, json: true, args: "list", expected: result{lines: `[{"name":"a","id":7}]`}},
		{description: "negative: no directory prints nothing", noDir: true, args: "list"},
		{description: "negative: nor does -j", noDir: true, json: true, args: "list"},
		{description: "boundary: id 0 is an id", names: []string{"b"}, args: "list", expected: result{lines: "b (id: 0)"}},
		{description: "boundary: -1 is none", names: []string{"c"}, args: "list", expected: result{lines: "c"}},
		{description: "boundary: an empty directory", args: "list"},
		{description: "corner: a file that is no namespace is listed bare", names: []string{"junk"}, args: "list", expected: result{lines: "junk"}},
		{description: "corner: words after the verb are ignored (BT10)", names: []string{"a", "c"}, args: "list x y",
			expected: result{lines: "a (id: 7)|c"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			dir := netnsDir(t, tc.names...)
			if tc.noDir {
				if err := os.Remove(dir); err != nil {
					t.Fatal(err)
				}
			}
			out, err := runNetnsDetails(&nsidFake{ids: ids}, tc.json, tc.details, tc.args)
			lines := strings.Split(strings.TrimSpace(out), "\n")
			for i := range lines {
				lines[i] = strings.TrimSpace(lines[i])
			}
			sort.Strings(lines)
			if got := (result{strings.Join(lines, "|"), err}); got != tc.expected {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
		})
	}
}

// Exercise the real cookie lookup. Like the nsid lookup, it must not wait
// for a writer when a directory entry happens to be a FIFO.
func TestNetnsListFIFO(t *testing.T) {
	for _, tc := range []struct {
		description   string
		json, details bool
		expected      string
	}{
		{"plain list", false, false, "pipe\n"},
		{"details omit the unavailable cookie", false, true, "pipe\n"},
		{"JSON omits the unavailable cookie", true, false, "[{\"name\":\"pipe\"}]\n"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			path := filepath.Join(netnsDir(t), "pipe")
			if err := unix.Mkfifo(path, 0o600); err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			var out string
			var err error
			go func() {
				defer close(done)
				out, err = runNetnsDetails(&nsidFake{}, tc.json, tc.details, "list")
			}()
			select {
			case <-done:
				if err != nil || out != tc.expected {
					t.Fatalf("got %q, %v, want %q, nil", out, err, tc.expected)
				}
			case <-time.After(3 * time.Second):
				// Release a blocked open before restoring netnsRunDir.
				fd, openErr := unix.Open(path, unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
				if openErr != nil {
					t.Fatal(openErr)
				}
				<-done
				_ = unix.Close(fd)
				t.Fatal("netns list waited for a FIFO writer")
			}
		})
	}
}

// TestNetnsIdentifyPids runs both reads over a fake /proc: 10 and 11 are in
// "blue", 12 in a namespace with no name, 13 has no ns directory.
func TestNetnsIdentifyPids(t *testing.T) {
	setup := func(t *testing.T) {
		t.Helper()
		run := netnsDir(t, "blue", "empty")
		proc := fakeProc(t, map[string]string{"12/ns/net": "", "13/status": "", "meminfo": ""})
		for _, pid := range []string{"10", "11", "self"} {
			linkFile(t, filepath.Join(run, "blue"), filepath.Join(proc, pid, "ns", "net"))
		}
	}
	type result struct{ out, err string }
	tests := []struct {
		description string
		args        string
		expected    result
	}{
		{"positive: identify a pid", "identify 10", result{out: "blue\n"}},
		{"positive: identify itself", "identify", result{out: "blue\n"}},
		{"positive: pids", "pids blue", result{out: "10\n11\n"}},
		{"negative: identify's word is no pid", "identify self", result{err: "Specified string 'self' is not a pid"}},
		{"negative: a pid that is gone", "identify 99", result{err: "Cannot open network namespace: No such file or directory"}},
		{"negative: identify of two pids", "identify 1 2", result{err: "extra arguments specified"}},
		{"negative: pids with no name", "pids", result{err: "No netns name specified"}},
		{"negative: pids of an unknown name", "pids nosuch", result{err: "Cannot open network namespace: No such file or directory"}},
		{"negative: pids of two names", "pids blue empty", result{err: "extra arguments specified"}},
		{"boundary: a namespace with no name is an empty line", "identify 12", result{out: "\n"}},
		{"boundary: a namespace with no process", "pids empty", result{}},
		{"corner: `i` and `p` are enough", "i 10", result{out: "blue\n"}},
		{"corner: a name with a slash, before the verb is read", "pids a/b", result{err: `Invalid netns name "a/b"`}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			setup(t)
			out, err := runNetnsCtx(&nsidFake{}, false, tc.args)
			if tc.expected.err == "" != (err == nil) || (err != nil && !strings.HasSuffix(err.Error(), tc.expected.err)) {
				t.Errorf("err = %v, want %q", err, tc.expected.err)
			}
			if lines := strings.SplitAfter(out, "\n"); len(lines) > 2 {
				sort.Strings(lines[:len(lines)-1])
				out = strings.Join(lines, "")
			}
			if out != tc.expected.out {
				t.Errorf("out = %q, want %q", out, tc.expected.out)
			}
		})
	}
}

// TestNetnsIdentifyLast: of two names for one namespace, the last in
// directory order is the one ip prints.
func TestNetnsIdentifyLast(t *testing.T) {
	run := netnsDir(t, "one")
	linkFile(t, filepath.Join(run, "one"), filepath.Join(run, "two"))
	proc := fakeProc(t, nil)
	linkFile(t, filepath.Join(run, "one"), filepath.Join(proc, "self", "ns", "net"))
	names, err := netnsNames()
	if err != nil {
		t.Fatal(err)
	}
	got, err := netnsOfPid("self")
	if err != nil || got != names[len(names)-1] {
		t.Errorf("got %q, %v; want %q", got, err, names[len(names)-1])
	}
}

// inotifyEvent is one struct inotify_event, its name padded to pad bytes.
func inotifyEvent(mask uint32, name string, pad int) []byte {
	b := make([]byte, unix.SizeofInotifyEvent+pad)
	binary.NativeEndian.PutUint32(b[4:], mask)
	binary.NativeEndian.PutUint32(b[12:], uint32(pad))
	copy(b[unix.SizeofInotifyEvent:], name)
	return b
}

func TestNetnsEvents(t *testing.T) {
	add := inotifyEvent(unix.IN_CREATE, "blue", 16)
	tests := []struct {
		description string
		buf         []byte
		expected    string
	}{
		{"positive: a create", add, "add blue\n"},
		{"positive: two in one read", append(bytes.Clone(add), inotifyEvent(unix.IN_DELETE, "red", 16)...), "add blue\ndelete red\n"},
		{"negative: the directory going away is neither", inotifyEvent(unix.IN_IGNORED, "", 0), ""},
		{"boundary: a 255-byte name", inotifyEvent(unix.IN_CREATE, strings.Repeat("n", 255), 256), "add " + strings.Repeat("n", 255) + "\n"},
		{"boundary: nothing read", nil, ""},
		{"corner: an event cut short ends the read", append(bytes.Clone(add), add[:20]...), "add blue\n"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := netnsEvents(tc.buf); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// closingWriter ends netnsWatch by failing once its text holds until.
type closingWriter struct {
	buf   bytes.Buffer
	until string
}

var errWatched = errors.New("seen enough")

func (w *closingWriter) Write(p []byte) (int, error) {
	n, err := w.buf.Write(p)
	if err == nil && strings.Contains(w.buf.String(), w.until) {
		err = errWatched
	}
	return n, err
}

// TestNetnsWatch runs the monitor over a real inotify descriptor. The events
// are queued by a watch added first, so nothing waits on another goroutine.
func TestNetnsWatch(t *testing.T) {
	dir := netnsDir(t)
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cerr := unix.Close(fd); cerr != nil {
			t.Error(cerr)
		}
	})
	if _, err := unix.InotifyAddWatch(fd, dir, unix.IN_CREATE|unix.IN_DELETE); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "m1"), "")
	if err := os.Remove(filepath.Join(dir, "m1")); err != nil {
		t.Fatal(err)
	}
	w := &closingWriter{until: "delete"}
	if err := netnsWatch(fd, w); !errors.Is(err, errWatched) {
		t.Fatalf("err = %v", err)
	}
	if got, want := w.buf.String(), "add m1\ndelete m1\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	netnsRunDir = filepath.Join(dir, "gone")
	if err := netnsWatch(fd, w); err == nil || !strings.HasSuffix(err.Error(), "inotify_add_watch failed: No such file or directory") {
		t.Errorf("a missing directory: %v", err)
	}
}
