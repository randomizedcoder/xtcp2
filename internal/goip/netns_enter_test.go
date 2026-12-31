package goip

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// recordNetnsSys replaces netns_switch's calls with ones that log, the ones
// named in fail failing.
func recordNetnsSys(t *testing.T, roSys bool, fail ...string) *[]string {
	t.Helper()
	calls := []string{}
	do := func(errno unix.Errno, name string, detail string) error {
		calls = append(calls, strings.TrimSpace(name+" "+detail))
		if slices.Contains(fail, name) || slices.Contains(fail, name+" "+detail) {
			return errno
		}
		return nil
	}
	old := netnsSys
	t.Cleanup(func() { netnsSys = old })
	netnsSys = netnsCalls{
		open:    func(p string) (int, error) { return 5, do(unix.ENOENT, "open", filepath.Base(p)) },
		close:   func(fd int) error { return do(unix.EBADF, "close", fmt.Sprint(fd)) },
		setns:   func(fd, ns int) error { return do(unix.EPERM, "setns", fmt.Sprintf("%d %#x", fd, ns)) },
		unshare: func(f int) error { return do(unix.EPERM, "unshare", fmt.Sprintf("%#x", f)) },
		mount: func(src, target, fstype string, flags uintptr) error {
			return do(unix.EBUSY, "mount", fmt.Sprintf("%s %s %#x", target, fstype, flags))
		},
		unmount: func(target string, _ int) error { return do(unix.EBUSY, "umount", target) },
		statfs: func(_ string, st *unix.Statfs_t) error {
			if roSys {
				st.Flags = unix.ST_RDONLY
			}
			return do(unix.EIO, "statfs", "")
		},
	}
	return &calls
}

// TestEnterNetns is netns_switch's call order, each call failing in turn.
func TestEnterNetns(t *testing.T) {
	const (
		join  = "open blue|setns 5 0x40000000|close 5"
		slave = "mount / none 0x84000"
		sys   = "umount /sys|mount /sys sysfs 0x0"
	)
	type result struct{ calls, err, stderr string }
	tests := []struct {
		description string
		name        string
		etc         []string // files under /etc/netns/NAME
		roSys       bool
		fail        []string
		replay      bool
		expected    result
	}{
		{description: "positive: no /etc/netns directory", name: "blue",
			expected: result{calls: join + "|unshare 0x20000|" + slave + "|" + sys}},
		{description: "positive: one file bound over /etc", name: "blue", etc: []string{"hosts"},
			expected: result{calls: join + "|unshare 0x20000|" + slave + "|" + sys + "|mount /etc/hosts none 0x1000"}},
		{description: "negative: an unknown name", name: "blue", fail: []string{"open"},
			expected: result{calls: "open blue", err: `cannot open network namespace "blue": No such file or directory`}},
		{description: "negative: setns refused, and the file still closed", name: "blue", fail: []string{"setns"},
			expected: result{calls: join, err: `setting the network namespace "blue" failed: Operation not permitted`}},
		{description: "negative: unshare refused", name: "blue", fail: []string{"unshare"},
			expected: result{calls: join + "|unshare 0x20000", err: "unshare failed: Operation not permitted"}},
		{description: "negative: the slave mount refused", name: "blue", fail: []string{slave},
			expected: result{calls: join + "|unshare 0x20000|" + slave, err: `"mount --make-rslave /" failed: Device or resource busy`}},
		{description: "negative: sysfs refused", name: "blue", fail: []string{"mount /sys sysfs 0x0"},
			expected: result{calls: join + "|unshare 0x20000|" + slave + "|" + sys, err: "mount of /sys failed: Device or resource busy"}},
		{description: "boundary: a name of 254 bytes has binds", name: strings.Repeat("n", 254), etc: []string{"hosts"},
			fail: []string{"open"}, expected: result{calls: "open " + strings.Repeat("n", 254),
				err: `cannot open network namespace "` + strings.Repeat("n", 254) + `": No such file or directory`}},
		{description: "corner: a read-only /sys that stays is covered read-only", name: "blue", roSys: true, fail: []string{"umount"},
			expected: result{calls: join + "|unshare 0x20000|" + slave + "|umount /sys|statfs|mount /sys sysfs 0x1"}},
		{description: "corner: a writable /sys that stays", name: "blue", fail: []string{"umount"},
			expected: result{calls: join + "|unshare 0x20000|" + slave + "|umount /sys|statfs|mount /sys sysfs 0x0"}},
		{description: "corner: a bind refused is reported and passed", name: "blue", etc: []string{"hosts"},
			fail: []string{"mount /etc/hosts none 0x1000"},
			expected: result{calls: join + "|unshare 0x20000|" + slave + "|" + sys + "|mount /etc/hosts none 0x1000",
				stderr: "Bind ETC/blue/hosts -> /etc/hosts failed: Device or resource busy\n"}},
		{description: "corner: a replay enters nothing", name: "blue", replay: true},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			replay := ""
			if tc.replay {
				replay = nexthopDumpPcap
			}
			t.Setenv("GOIP_REPLAY", replay)
			oldEtc := netnsEtcDir
			netnsEtcDir = t.TempDir()
			t.Cleanup(func() { netnsEtcDir = oldEtc })
			for _, f := range tc.etc {
				writeFile(t, filepath.Join(netnsEtcDir, tc.name, f), "")
			}
			calls := recordNetnsSys(t, tc.roSys, tc.fail...)
			var stderr bytes.Buffer
			err := enterNetns(tc.name, &stderr)
			got := result{calls: strings.Join(*calls, "|"), stderr: strings.ReplaceAll(stderr.String(), netnsEtcDir, "ETC")}
			if err != nil {
				got.err = err.Error()
			}
			if got != tc.expected {
				t.Errorf("got  %+v\nwant %+v", got, tc.expected)
			}
		})
	}
}

// TestNetnsBindEtcLongName: bind_etc skips a name of NAME_MAX bytes.
func TestNetnsBindEtcLongName(t *testing.T) {
	tests := []struct {
		description string
		length      int
		expected    int // binds
	}{
		{"positive: a short name", 4, 1},
		{"boundary: 254 bytes", 254, 1},
		{"boundary: 255 bytes", 255, 0},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			oldEtc := netnsEtcDir
			netnsEtcDir = t.TempDir()
			t.Cleanup(func() { netnsEtcDir = oldEtc })
			name := strings.Repeat("n", tc.length)
			writeFile(t, filepath.Join(netnsEtcDir, name, "hosts"), "")
			calls := recordNetnsSys(t, false)
			if err := netnsBindEtc(name, &bytes.Buffer{}); err != nil || len(*calls) != tc.expected {
				t.Errorf("binds %v, err %v; want %d", *calls, err, tc.expected)
			}
		})
	}
}

// TestNoNewGoroutines: -netns moves one thread, so a goroutine that opens a
// socket or reads /proc/self would do it in the namespace goip started in.
func TestNoNewGoroutines(t *testing.T) {
	// obj_mptcp.go's only waits for a signal, ends the output and exits.
	expected := map[string]int{"obj_mptcp.go": 1}
	fset := token.NewFileSet()
	got := map[string]int{}
	for _, dir := range []string{".", "req", "render", "service", "model", "../cmdbatch", "../tnlsys", "../nlmon"} {
		pkgs, err := parser.ParseDir(fset, dir, func(fi fs.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pkgs {
			for path, f := range p.Files {
				ast.Inspect(f, func(n ast.Node) bool {
					if _, ok := n.(*ast.GoStmt); ok {
						got[filepath.Base(path)]++
					}
					return true
				})
			}
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(expected) {
		t.Errorf("go statements in %v, want %v", got, expected)
	}
}
