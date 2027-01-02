package goip

import (
	"bytes"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/cmdbatch"
	"github.com/randomizedcoder/xtcp2/internal/goip/req"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// batchProc is the /proc and NETNS_RUN_DIR the batch tables run over:
// `netns identify 10` prints blue, and 99 is gone.
func batchProc(t *testing.T) {
	t.Helper()
	run := netnsDir(t, "blue")
	proc := fakeProc(t, nil)
	linkFile(t, filepath.Join(run, "blue"), filepath.Join(proc, "10", "ns", "net"))
}

// TestRunBatch is do_batch's loop: which lines run, how a failure is
// reported, and the status.
func TestRunBatch(t *testing.T) {
	const (
		ok     = "netns identify 10\n"
		failed = "netns identify 99\n"
		exited = "netns frob\n"
	)
	words := func(n int) string { return "netns " + strings.Repeat("x ", n-1) + "\n" }
	type result struct {
		rc     int
		out    string
		failed string // the "Command failed" lines' numbers
	}
	tests := []struct {
		description string
		opts        string
		in          string
		stderr      string
		expected    result
	}{
		{description: "positive: two lines", in: ok + ok, expected: result{out: "blue\nblue\n"}},
		{description: "positive: -force with nothing failing", opts: "-force", in: ok, expected: result{out: "blue\n"}},
		{description: "negative: a returned failure ends the batch", in: ok + failed + ok,
			stderr: "Command failed -:2\n", expected: result{rc: 1, out: "blue\n", failed: "2"}},
		{description: "negative: -force goes on, and the status is still 1", opts: "-force", in: failed + ok + failed,
			expected: result{rc: 1, out: "blue\n", failed: "1 3"}},
		{description: "negative: an exit() ends it, even with -force, and is not reported", opts: "-force", in: ok + exited + ok,
			stderr: `Command "frob" is unknown`, expected: result{rc: 255, out: "blue\n"}},
		{description: "negative: an exit() after a failure has its own status", opts: "-force", in: failed + exited,
			expected: result{rc: 255, failed: "1"}},
		{description: "negative: an unknown object", opts: "-force", in: "frob\n" + ok,
			stderr: `Object "frob" is unknown`, expected: result{rc: 1, out: "blue\n", failed: "1"}},
		{description: "negative: an option on a line is an object", opts: "-force", in: "-4 netns identify 10\n" + ok,
			stderr: `Object "-4" is unknown`, expected: result{rc: 1, out: "blue\n", failed: "1"}},
		{description: "negative: a form goip does not do is a returned failure", opts: "-force", in: "netns add x\n" + ok,
			stderr: "not implemented", expected: result{rc: 1, out: "blue\n", failed: "1"}},
		{description: "boundary: an empty file"},
		{description: "boundary: only blanks and comments", in: "\n  \t\n# netns frob\n"},
		{description: "boundary: no newline at the end", in: strings.TrimSpace(ok), expected: result{out: "blue\n"}},
		{description: "boundary: 511 words are taken", opts: "-force", in: words(511), expected: result{rc: 255}},
		{description: "boundary: 512 end the process", opts: "-force", in: words(512) + ok,
			stderr: "too many arguments to command", expected: result{rc: 1}},
		{description: "corner: a continued line is numbered by its last", opts: "-force", in: "netns \\\n identify \\\n99\n" + failed,
			expected: result{rc: 1, failed: "3 4"}},
		{description: "corner: a continuation at the end drops the line, status 0 (BT5)", in: ok + "netns identify 99 \\\n",
			stderr: "missing continuation line", expected: result{out: "blue\n"}},
		{description: "corner: after a failure it is 1", opts: "-force", in: failed + "netns \\\n",
			expected: result{rc: 1, failed: "1"}},
		{description: "corner: a '#' inside quotes still starts a comment", in: "netns identify \"10#\"\n",
			stderr: "unterminated quoted string", expected: result{rc: 1}},
		{description: "corner: quoted words", in: "\"netns\" 'identify' 10\n", expected: result{out: "blue\n"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			batchProc(t)
			t.Setenv("GOIP_REPLAY", nexthopDumpPcap)
			var stdout, stderr bytes.Buffer
			args := append(strings.Fields(tc.opts), "-batch", "-")
			got := result{rc: run(args, strings.NewReader(tc.in), &stdout, &stderr), out: stdout.String()}
			var lines []string
			for _, l := range strings.Split(stderr.String(), "\n") {
				if n, ok := strings.CutPrefix(l, "Command failed -:"); ok {
					lines = append(lines, n)
				}
			}
			got.failed = strings.Join(lines, " ")
			if got != tc.expected {
				t.Errorf("got %+v, want %+v; stderr %q", got, tc.expected, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.stderr) {
				t.Errorf("stderr %q lacks %q", stderr.String(), tc.stderr)
			}
		})
	}
}

// TestRunBatchFile: the file -batch names, and the options around it.
func TestRunBatchFile(t *testing.T) {
	type result struct {
		rc          int
		out, stderr string
	}
	tests := []struct {
		description string
		args        string // FILE is a file with one good line
		expected    result
	}{
		{"positive: a file", "-batch FILE", result{out: "blue\n"}},
		{"positive: words after it are ignored", "-batch FILE frob", result{out: "blue\n"}},
		{"positive: -b is -batch", "-b FILE", result{out: "blue\n"}},
		{"positive: -rcvbuf", "-rcvbuf 0x100000 -batch FILE", result{out: "blue\n"}},
		{"negative: a missing file", "-batch /nonexistent/f",
			result{rc: 1, stderr: "goip: cannot open file \"/nonexistent/f\" for reading: No such file or directory\n"}},
		{"negative: no file", "-batch", result{rc: 255, stderr: "Error: argument \"batch file\" is required\n"}},
		{"negative: a bad -rcvbuf", "-rcvbuf 1k -batch FILE", result{rc: 255, stderr: "goip: invalid rcvbuf size '1k'\n"}},
		{"negative: no -rcvbuf size", "-rcvbuf", result{rc: 255, stderr: "Error: argument \"rcvbuf size\" is required\n"}},
		{"negative: -n with no name (BT8)", "-n",
			result{rc: 255, stderr: "Cannot open network namespace \"(null)\": No such file or directory\n"}},
		{"boundary: the largest -rcvbuf", "-rcvbuf 4294967295 -batch FILE", result{out: "blue\n"}},
		{"boundary: one more", "-rcvbuf 4294967296 -batch FILE", result{rc: 255, stderr: "goip: invalid rcvbuf size '4294967296'\n"}},
		{"corner: the last -batch wins", "-batch /nonexistent/f -batch FILE", result{out: "blue\n"}},
		{"corner: -force with no batch does nothing", "-force netns identify 10", result{out: "blue\n"}},
		{"corner: -help before the file is read", "-batch /nonexistent/f -help", result{out: usage}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			batchProc(t)
			t.Setenv("GOIP_REPLAY", nexthopDumpPcap)
			file := filepath.Join(t.TempDir(), "b")
			writeFile(t, file, "netns identify 10\n")
			var stdout, stderr bytes.Buffer
			rc := Run(strings.Fields(strings.ReplaceAll(tc.args, "FILE", file)), &stdout, &stderr)
			if got := (result{rc, stdout.String(), stderr.String()}); got != tc.expected {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
		})
	}
}

// TestBatchLineState: each line starts from the options, whatever the line
// before did to them, and the carry lives on.
func TestBatchLineState(t *testing.T) {
	const last = "netns identify 10\n"
	tests := []struct {
		description string
		family      uint8 // -f's
		in          string
		expected    uint8 // after the last line
	}{
		{"positive: the option's family", unix.AF_INET6, last, unix.AF_INET6},
		{"negative: no family", unix.AF_UNSPEC, last, unix.AF_UNSPEC},
		{"boundary: no line leaves the family it was", unix.AF_INET6, "", unix.AF_MPLS},
		{"corner: a line that sets another family", unix.AF_INET6, "mrule show\n" + last, unix.AF_INET6},
		{"corner: and one with no option to go back to", unix.AF_UNSPEC, "mrule show\n" + last, unix.AF_UNSPEC},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			batchProc(t)
			c := newRunCtx(nil, &bytes.Buffer{}, &bytes.Buffer{})
			c.src = &ReplaySource{}
			c.carry.link = true
			c.family = unix.AF_MPLS
			o := &options{family: tc.family, force: true}
			c.batchLines(o, cmdbatch.NewReader(strings.NewReader(tc.in)))
			if c.family != tc.expected {
				t.Errorf("family %d, want %d; %s", c.family, tc.expected, c.errOut)
			}
			if !c.carry.link {
				t.Error("carry.link was cleared")
			}
		})
	}
}

// TestBatchStatsLevel: each `stats show` adds to -s for the lines after it
// (BT15).
func TestBatchStatsLevel(t *testing.T) {
	const last = "netns identify 10\n"
	tests := []struct {
		description string
		opts        options
		in          string
		expected    int
	}{
		{"positive: one stats show", options{}, "stats show\n" + last, 1},
		{"negative: a bare stats adds nothing", options{}, "stats\n" + last, 0},
		{"negative: nor does stats help", options{}, "stats help\n" + last, 0},
		{"boundary: no stats line", options{showStats: 2}, last, 2},
		{"corner: they add up", options{}, "stats show\nstats show\n" + last, 2},
		{"corner: -d adds two, on top of -s", options{showStats: 1, showDetails: 1}, "stats show\n" + last, 3},
		{"corner: one that fails still counts", options{force: true}, "stats show group nosuch\n" + last, 1},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			batchProc(t)
			t.Setenv("GOIP_REPLAY", nexthopDumpPcap)
			c := newRunCtx(nil, &bytes.Buffer{}, &bytes.Buffer{})
			done, err := c.open(sourceConfig{batch: true})
			if err != nil {
				t.Fatal(err)
			}
			defer done()
			tc.opts.force = true
			c.batchLines(&tc.opts, cmdbatch.NewReader(strings.NewReader(tc.in)))
			if c.showStats != tc.expected {
				t.Errorf("-s level %d, want %d; %s", c.showStats, tc.expected, c.errOut)
			}
		})
	}
}

// TestLinkMapCache: in a batch ll_init_map's dump goes out once.
func TestLinkMapCache(t *testing.T) {
	src := func(on bool) *ReplaySource {
		s, err := OpenReplayPortid("../../pkg/xtcpnl/testdata/7_1_4/dumps/netlink_route_getnexthop.pcap", 0)
		if err != nil {
			t.Fatal(err)
		}
		s.linkMap.on = on
		return s
	}
	mapDump, other := linkMapRequests(t)
	kept := [][]byte{[]byte("kept")}
	tests := []struct {
		description string
		on          bool
		first, then []byte
		expected    bool // whether `then` is answered from the first reply
	}{
		{"positive: the second is answered from the first", true, mapDump(1), mapDump(1), true},
		{"negative: a single command keeps nothing", false, mapDump(1), mapDump(1), false},
		{"negative: another dump is not kept", true, other, other, false},
		{"negative: another dump is not answered", true, mapDump(1), other, false},
		{"boundary: the seq differs, as it does in a batch", true, mapDump(1), mapDump(0xffffffff), true},
		{"corner: a short request", true, mapDump(1), mapDump(1)[:16], false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			m := &src(tc.on).linkMap
			m.put(tc.first, kept)
			m.put(tc.first, nil) // the first answer is the one kept
			got, ok := m.get(tc.then)
			if ok != tc.expected || (ok && !bytes.Equal(got[0], kept[0])) {
				t.Errorf("get = %q, %v; want %v", got, ok, tc.expected)
			}
		})
	}
}

// TestOpenNetlinkOptions reads the socket's options back: strict checking
// is on but in a batch, and the kernel doubles and bounds -rcvbuf.
func TestOpenNetlinkOptions(t *testing.T) {
	size := func(n int) *int { return &n }
	type result struct{ strict, rcvbuf int }
	base := result{strict: 1, rcvbuf: sockRcvbuf(t, sourceConfig{})}
	small := sockRcvbuf(t, sourceConfig{rcvbuf: size(0)})
	if small >= base.rcvbuf {
		t.Fatalf("SO_RCVBUF 0 gives %d and the default %d, so this test sees nothing", small, base.rcvbuf)
	}
	tests := []struct {
		description string
		cfg         sourceConfig
		expected    result
	}{
		{"positive: a single command", sourceConfig{}, base},
		{"positive: -rcvbuf", sourceConfig{rcvbuf: size(8192)}, result{1, 16384}},
		{"negative: a batch has no strict checking (BT4)", sourceConfig{batch: true}, result{0, base.rcvbuf}},
		{"boundary: -rcvbuf 0 is the kernel's least", sourceConfig{rcvbuf: size(0)}, result{1, small}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			s := openTestNetlink(t, tc.cfg)
			strict, err := unix.GetsockoptInt(s.fd, unix.SOL_NETLINK, unix.NETLINK_GET_STRICT_CHK)
			if err != nil {
				t.Fatal(err)
			}
			if got := (result{strict, sockRcvbuf(t, tc.cfg)}); got != tc.expected {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
		})
	}
}

// openTestNetlink opens a source, or skips where there are no sockets.
func openTestNetlink(t *testing.T, cfg sourceConfig) *NetlinkSource {
	t.Helper()
	s, err := openNetlink(cfg)
	if errors.Is(err, unix.EPERM) || errors.Is(err, unix.EAFNOSUPPORT) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cerr := s.Close(); cerr != nil {
			t.Error(cerr)
		}
	})
	return s
}

func sockRcvbuf(t *testing.T, cfg sourceConfig) int {
	t.Helper()
	n, err := unix.GetsockoptInt(openTestNetlink(t, cfg).fd, unix.SOL_SOCKET, unix.SO_RCVBUF)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestResolveShowRefusesBatch: a read-only caller may not name a file or a
// namespace, nor size the socket.
func TestResolveShowRefusesBatch(t *testing.T) {
	tests := []struct {
		description string
		args        string
	}{
		{"negative: -batch", "-batch /etc/passwd link show"},
		{"negative: -force", "-force link show"},
		{"negative: -rcvbuf", "-rcvbuf 1 link show"},
		{"negative: -n", "-n blue link show"},
		{"corner: an abbreviation", "-ba - link show"},
		{"corner: after a good option", "-j -netns blue link show"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			calls := recordNetnsSys(t, false)
			if _, _, err := ResolveShow(strings.Fields(tc.args)); !errors.Is(err, ErrRefusedOption) {
				t.Errorf("err = %v, want ErrRefusedOption", err)
			}
			if len(*calls) != 0 {
				t.Errorf("made the calls %v", *calls)
			}
		})
	}
}

// TestNetnsOptionOrder: -n takes effect as it is read, so a bad name wins
// over a later bad option and not over an earlier one.
func TestNetnsOptionOrder(t *testing.T) {
	tests := []struct {
		description string
		args        string
		expected    string // "rc: stderr"
	}{
		{"negative: a bad name before a bad option", "-n nosuch -bogus link", `255: cannot open network namespace "nosuch"`},
		{"negative: a bad option before it", "-bogus -n nosuch link", `255: Option "-bogus" is unknown`},
		{"negative: before -help", "-n nosuch -help", `255: cannot open network namespace "nosuch"`},
		{"boundary: an empty name is the directory", "-n EMPTY link", `255: cannot open network namespace ""`},
		{"corner: the second name of two", "-n blue -n nosuch link", `255: cannot open network namespace "nosuch"`},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Setenv("GOIP_REPLAY", "")
			netnsDir(t, "blue")
			recordNetnsSys(t, false, "open nosuch", "open "+filepath.Base(netnsRunDir))
			args := strings.Fields(tc.args)
			for i := range args {
				if args[i] == "EMPTY" {
					args[i] = ""
				}
			}
			var stdout, stderr bytes.Buffer
			rc := Run(args, &stdout, &stderr)
			got := strconv.Itoa(rc) + ": " + strings.TrimPrefix(stderr.String(), "goip: ")
			if !strings.HasPrefix(got, tc.expected) {
				t.Errorf("got %q, want prefix %q", got, tc.expected)
			}
		})
	}
}

// linkMapRequests is ll_init_map's request at any seq, and another dump.
func linkMapRequests(t *testing.T) (mapDump func(seq uint32) []byte, other []byte) {
	t.Helper()
	build := func(ext, seq uint32) []byte {
		b, err := xtcpnl.BuildDumpLinkRequestExt(unix.AF_UNSPEC, ext, seq)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	return func(seq uint32) []byte { return build(req.ExtMaskLLInitMap(), seq) }, build(0, 1)
}

func TestBatchAfstats(t *testing.T) {
	const diagnostic = "Device \"nosuch\" does not exist.\nCommand failed -:1\n"
	for _, tc := range []struct {
		description string
		force       bool
		expected    string
	}{
		{"negative: stop after the missing device", false, ""},
		{"positive: -force runs the next line", true, "blue\n"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			batchProc(t)
			var out, stderr bytes.Buffer
			c := newRunCtx(nil, &out, &stderr)
			c.src = &enodevSource{}
			lines := cmdbatch.NewReader(strings.NewReader("link afstats dev nosuch\nnetns identify 10\n"))
			rc := c.batchLines(&options{force: tc.force, batchFile: "-"}, lines)
			if rc != ExitUsage || out.String() != tc.expected || stderr.String() != diagnostic {
				t.Errorf("exit %d, stdout %q, stderr %q, want 1, %q, %q", rc, out.String(), stderr.String(), tc.expected, diagnostic)
			}
		})
	}
}
