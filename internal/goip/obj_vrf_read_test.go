package goip

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestVrfIdentify reads a fake /proc's cgroup files.
func TestVrfIdentify(t *testing.T) {
	self := strconv.Itoa(os.Getpid())
	type result struct {
		out, err string
		code     int
	}
	tests := []struct {
		description string
		cgroup      string // pid 10's file, and goip's own
		args        string
		expected    result
	}{
		{"positive: a pid in a VRF", "0::/user/vrf/red\n", "10", result{out: "red\n"}},
		{"positive: goip itself", "0::/vrf/red\n", "", result{out: "red\n"}},
		{"positive: below a namespace's directory", "0::/a/blue-ns/vrf/red\n", "10", result{out: "red\n"}},
		{"negative: a pid in none prints nothing", "0::/user.slice\n", "10", result{}},
		{"negative: a pid that is gone", "", "99", result{err: "Failed to lookup vrf association: No such file or directory", code: ExitUsage}},
		{"negative: no pid", "", "red", result{err: `argument "red" is wrong: Invalid pid` + "\n", code: ExitMinusOne}},
		{"negative: two pids", "", "1 2", result{err: `argument "2" is wrong: Extra arguments specified` + "\n", code: ExitMinusOne}},
		{"boundary: a name of 31 bytes is whole", "0::/vrf/" + strings.Repeat("v", 31) + "\n", "10", result{out: strings.Repeat("v", 31) + "\n"}},
		{"boundary: the 32nd byte is cut", "0::/vrf/" + strings.Repeat("v", 32) + "\n", "10", result{out: strings.Repeat("v", 31) + "\n"}},
		{"corner: a cgroup v1 line does not count", "4:cpu:/vrf/no\n0::/vrf/red\n", "10", result{out: "red\n"}},
		{"corner: what follows the name stays", "0::/vrf/red/sub\n", "10", result{out: "red/sub\n"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			fakeProc(t, map[string]string{"10/cgroup": tc.cgroup, self + "/cgroup": tc.cgroup})
			var out bytes.Buffer
			err := vrfIdentify(&runCtx{out: &out}, strings.Fields(tc.args))
			got := result{out: out.String()}
			if err != nil {
				got.code = exitCodeOf(err)
				if got.err = err.Error(); strings.HasSuffix(got.err, tc.expected.err) {
					got.err = tc.expected.err
				}
			}
			if got != tc.expected {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
		})
	}
}

// TestVrfWalk reads a fake cgroup tree: red has 10 at the top, 11 below
// blue-ns and 12 deeper still.
func TestVrfWalk(t *testing.T) {
	tests := []struct {
		description string
		name, netns string
		expected    string
	}{
		{"positive: in a named namespace, its own directory only", "red", "blue-ns", "   11  sh\n"},
		{"positive: in one with no name, every directory", "red", "", "   10  sleep\n   11  sh\n   12  <terminated?>\n"},
		{"negative: a VRF no process is in", "green", "", ""},
		{"negative: a namespace with no directory", "red", "other-ns", ""},
		{"boundary: a five-digit pid fills the column, a longer one pushes it", "big", "", "12345  a\n1234567  b\n"},
		{"corner: a process with no Name line has an empty one", "noname", "", "   13  \n"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			fakeProc(t, map[string]string{
				"10/status": "Name:\tsleep\nPid:\t10\n", "11/status": "Name:\tsh\n", "13/status": "Pid:\t13\n",
				"12345/status": "Name:\ta\n", "1234567/status": "Name:\tb\n",
			})
			cg := t.TempDir()
			for path, pids := range map[string]string{
				"vrf/red": "10\n", "blue-ns/vrf/red": "11\n", "deep/er/vrf/red": "12\n",
				"vrf/big": "12345\n1234567\n", "vrf/noname": "13\n",
			} {
				writeFile(t, filepath.Join(cg, path, "cgroup.procs"), pids)
			}
			var out bytes.Buffer
			if err := vrfWalk(&runCtx{out: &out}, cg, tc.name, tc.netns); err != nil {
				t.Fatal(err)
			}
			if got := sortedLines(out.String()); got != sortedLines(tc.expected) {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestCgroup2Mount(t *testing.T) {
	tests := []struct {
		description string
		mounts      string
		expected    string
		err         error
	}{
		{"positive: the first cgroup2", "p /proc proc rw 0 0\nc /cg cgroup2 rw 0 0\nc /cg2 cgroup2 rw 0 0\n", "/cg", nil},
		{"negative: none, where ip would mount one", "p /proc proc rw 0 0\n", "", ErrNotImplemented},
		{"boundary: an empty file", "", "", ErrNotImplemented},
		{"corner: a v1 mount is not one", "c /cg cgroup rw 0 0\n", "", ErrNotImplemented},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			fakeProc(t, map[string]string{"mounts": tc.mounts})
			got, err := cgroup2Mount()
			if got != tc.expected || !errors.Is(err, tc.err) {
				t.Errorf("got %q, %v; want %q, %v", got, err, tc.expected, tc.err)
			}
		})
	}
}

// TestVrfPidsArgs: what vrf pids refuses before it reads the tree. The
// capture's namespace has no VRF.
func TestVrfPidsArgs(t *testing.T) {
	tests := []struct {
		description string
		args        []string
		expected    string
	}{
		{"negative: no name", nil, "Invalid arguments"},
		{"negative: two names", []string{"a", "b"}, "Invalid arguments"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			err := vrfPids(&runCtx{}, tc.args)
			if err == nil || !strings.HasSuffix(err.Error(), tc.expected) || exitCodeOf(err) != ExitUsage {
				t.Errorf("err = %v, want %q", err, tc.expected)
			}
		})
	}
}
