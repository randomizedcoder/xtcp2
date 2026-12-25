//go:build goip_write

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/goipparity"
	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// fakeFS is countCorpus's readCmd over an in-memory corpus.
func fakeFS(files map[string]string) func(string) ([]byte, error) {
	return func(rel string) ([]byte, error) {
		s, ok := files[rel]
		if !ok {
			return nil, os.ErrNotExist
		}
		return []byte(s), nil
	}
}

func TestCountCorpus(t *testing.T) {
	cmd := func(c string) string { return `{"cmd": "` + c + `"}` }
	tests := []struct {
		description string
		files       map[string]string // path -> content ("" for a pcap)
		key         corpusKey
		expected    corpusCounts
	}{
		// positive
		{"a cmd.json row and its two pcaps",
			map[string]string{"7_3_1/ws/nh/a/cmd.json": cmd("ip nexthop add id 1 dev d0"), "7_3_1/ws/nh/a/ip.pcap": "", "7_3_1/ws/nh/a/netlink_route_dump.pcap": ""},
			corpusKey{"ip", "nexthop"}, corpusCounts{PcapsPin: 2, WsRows: 1}},
		{"an abbreviated object counts under its name",
			map[string]string{"7_3_0/ws/addr4/x/cmd.json": cmd("ip -6 a show"), "7_3_0/ws/addr4/x/ip.pcap": ""},
			corpusKey{"ip", "address"}, corpusCounts{PcapsPin: 1, WsRows: 1}},
		{"a dump file name",
			map[string]string{"7_1_4/dumps/x/netlink_route_getaddrlabel.pcap": ""},
			corpusKey{"ip", "addrlabel"}, corpusCounts{PcapsOlder: 1}},
		{"a link-write group",
			map[string]string{"7_3_0/link-write/addr-flush/flush_dev/ip.pcap": ""},
			corpusKey{"ip", "address"}, corpusCounts{PcapsPin: 1}},
		{"another tool",
			map[string]string{"7_3_1/ws/tcqdisc/a/cmd.json": cmd("tc qdisc add dev d0 root fq"), "7_3_1/ws/tcqdisc/a/ip.pcap": ""},
			corpusKey{"tc", "qdisc"}, corpusCounts{PcapsPin: 1, WsRows: 1}},
		{"a monitor helper is its tool's monitor",
			map[string]string{"7_3_1/ws/ev/a/cmd.json": cmd("xtcp2-nl-ipmon link"), "7_3_1/ws/ev/a/ip.pcap": ""},
			corpusKey{"ip", "monitor"}, corpusCounts{PcapsPin: 1, WsRows: 1}},
		// negative
		{"a non-pcap file is not a capture",
			map[string]string{"7_3_0/dumps/ip_addr/ip.out": ""},
			corpusKey{"ip", "address"}, corpusCounts{}},
		// boundary
		{"an empty corpus",
			map[string]string{},
			corpusKey{"ip", "link"}, corpusCounts{}},
		{"a cmd.json with no capture beside it is still a row",
			map[string]string{"7_3_0/ws/x/a/cmd.json": cmd("ip link show")},
			corpusKey{"ip", "link"}, corpusCounts{WsRows: 1}},
		// corner
		{"global options before the object",
			map[string]string{"7_3_0/ws/x/a/cmd.json": cmd("ip -n ns -j -s link show"), "7_3_0/ws/x/a/ip.pcap": ""},
			corpusKey{"ip", "link"}, corpusCounts{PcapsPin: 1, WsRows: 1}},
		{"an unknown object keeps its word",
			map[string]string{"7_3_0/ws/x/a/cmd.json": cmd("ip foo show"), "7_3_0/ws/x/a/ip.pcap": ""},
			corpusKey{"ip", "?foo"}, corpusCounts{PcapsPin: 1, WsRows: 1}},
		{"an option goip refuses still names the object",
			map[string]string{"7_3_0/ws/x/a/cmd.json": cmd("ip -0 tunnel show"), "7_3_0/ws/x/a/ip.pcap": ""},
			corpusKey{"ip", "tunnel"}, corpusCounts{PcapsPin: 1, WsRows: 1}},
		{"an ip -batch run",
			map[string]string{"7_3_0/ws/x/a/cmd.json": cmd("ip -batch b.txt"), "7_3_0/ws/x/a/ip.pcap": ""},
			corpusKey{"ip", "batch"}, corpusCounts{PcapsPin: 1, WsRows: 1}},
		{"tc -cf takes a value",
			map[string]string{"7_3_0/ws/x/a/cmd.json": cmd("tc -nm -cf cls.txt class show dev d0"), "7_3_0/ws/x/a/ip.pcap": ""},
			corpusKey{"tc", "class"}, corpusCounts{PcapsPin: 1, WsRows: 1}},
		{"no rule matches",
			map[string]string{"6_8_12/6_8_12_tcp_1000_sockets.pcap": ""},
			corpusKey{unattributedCst, unattributedCst}, corpusCounts{PcapsOlder: 1}},
		{"an rtnl event row is the monitor",
			map[string]string{"7_3_0/link-write/rtnl/nsid_del_event/ip.pcap": ""},
			corpusKey{"ip", "monitor"}, corpusCounts{PcapsPin: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			files := make([]string, 0, len(tt.files))
			for f := range tt.files {
				files = append(files, f)
			}
			got, _, err := countCorpus(files, fakeFS(tt.files))
			if err != nil {
				t.Fatalf("countCorpus: %v", err)
			}
			var c corpusCounts
			if g := got[tt.key]; g != nil {
				c = *g
			}
			if c != tt.expected {
				t.Errorf("%v = %+v, expected %+v (all: %v)", tt.key, c, tt.expected, got)
			}
		})
	}
}

func TestCountCorpusBadCmdJSON(t *testing.T) {
	tests := []struct {
		description string
		content     string
	}{
		{"invalid JSON", `{"cmd":`},
		{"no cmd", `{"id": "x"}`},
		{"a blank cmd", `{"cmd": "  "}`},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			files := map[string]string{"7_3_0/ws/x/a/cmd.json": tt.content}
			_, _, err := countCorpus([]string{"7_3_0/ws/x/a/cmd.json"}, fakeFS(files))
			if !errors.Is(err, errBadCmdJSON) || !strings.Contains(err.Error(), "7_3_0/ws/x/a/cmd.json") {
				t.Errorf("err = %v, expected errBadCmdJSON naming the file", err)
			}
		})
	}
}

// TestListFilesTracked: in a git checkout only the tracked files count, so a
// stray local capture is not in the table.
func TestListFilesTracked(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	gitRun := func(args ...string) {
		t.Helper()
		c := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitRun("init", "-q")
	for _, f := range []string{"tracked.pcap", "untracked.pcap"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gitRun("add", "tracked.pcap")
	tests := []struct {
		description string
		list        func(string) ([]string, error)
		expected    string
	}{
		{"git: the tracked file only", func(d string) ([]string, error) { return listFiles(t.Context(), d) }, "tracked.pcap"},
		{"no git: every file", walkFiles, "tracked.pcap,untracked.pcap"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, err := tt.list(dir)
			if err != nil {
				t.Fatal(err)
			}
			var keep []string
			for _, f := range got {
				if isPcap(f) {
					keep = append(keep, f)
				}
			}
			if s := strings.Join(keep, ","); s != tt.expected {
				t.Errorf("got %q, expected %q", s, tt.expected)
			}
		})
	}
}

func TestCountMatrix(t *testing.T) {
	al, err := nlparity.LoadAllowlist([]byte(`{
		"entries": [{"command": "netns list-id", "locus": "request:type(90):attr(3):get", "kind": "accepted-divergence", "reason": "r"}],
		"gated_commands": ["link show", "netns list-id"]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	cmds := []goipparity.Command{
		{Name: "link show", Args: []string{"link", "show"}},
		{Name: "link add d0 type dummy", Args: []string{"link", "add", "d0", "type", "dummy"}, Write: true},
		{Name: "addr show dynamic", Args: []string{"addr", "show", "dynamic"}},
		{Name: "netns list-id", Args: []string{"netns", "list-id"}},
	}
	got, err := countMatrix(cmds, al)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		description string
		object      string
		expected    matrixCounts
	}{
		{"positive: a gated show row and a write row", "link", matrixCounts{Rows: 2, Gated: 1, Writes: 1}},
		{"negative: an ungated row is not gated", "address", matrixCounts{Rows: 1}},
		{"corner: an allowlist entry counts under its row's object", "netns", matrixCounts{Rows: 1, Gated: 1, Allowlisted: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var c matrixCounts
			if g := got[tt.object]; g != nil {
				c = *g
			}
			if c != tt.expected {
				t.Errorf("%s = %+v, expected %+v", tt.object, c, tt.expected)
			}
		})
	}
}

func TestCountMatrixStaleEntry(t *testing.T) {
	al, err := nlparity.LoadAllowlist([]byte(`{
		"entries": [{"command": "link frob", "locus": "request:type(16):get", "kind": "accepted-divergence", "reason": "r"}],
		"gated_commands": []
	}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = countMatrix([]goipparity.Command{{Name: "link show", Args: []string{"link", "show"}}}, al)
	if !errors.Is(err, errStaleEntry) {
		t.Errorf("err = %v, expected errStaleEntry", err)
	}
}

// TestRealTotals pins the real tree's matrix totals, so a change to the
// counting that loses rows fails here as well as in the doc check.
func TestRealTotals(t *testing.T) {
	al, err := nlparity.EmbeddedAllowlist()
	if err != nil {
		t.Fatal(err)
	}
	cmds := goipparity.Commands()
	m, err := countMatrix(cmds, al)
	if err != nil {
		t.Fatal(err)
	}
	var tot matrixCounts
	for _, c := range m {
		addMatrix(&tot, c)
	}
	tests := []struct {
		description string
		got         int
		expected    int
	}{
		{"every row is counted once", tot.Rows, len(cmds)},
		{"gated is gated_commands that name a row", tot.Gated, countGated(cmds, al)},
		{"allowlisted is every entry", tot.Allowlisted, len(al.Entries)},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if tt.got != tt.expected {
				t.Errorf("got %d, expected %d", tt.got, tt.expected)
			}
		})
	}
	if _, ok := m[noObjectCst]; ok {
		t.Errorf("a matrix row resolved to no object")
	}
	for obj := range m {
		if strings.HasPrefix(obj, "?") {
			t.Errorf("a matrix row resolved to an unknown object %q", obj)
		}
	}
}

func countGated(cmds []goipparity.Command, al *nlparity.Allowlist) int {
	n := 0
	for i := range cmds {
		if al.IsGated(cmds[i].Name) {
			n++
		}
	}
	return n
}

func TestCheckDoc(t *testing.T) {
	want := "\nfresh\n"
	second := surfaceBeginCst + want + surfaceEndCst
	blocks := []block{{beginCst, endCst, want}, {surfaceBeginCst, surfaceEndCst, want}}
	tests := []struct {
		description string
		doc         string
		expected    int
	}{
		{"positive: the block is fresh", "a\n" + beginCst + want + endCst + second + "\nz", 0},
		{"negative: a count drifted", "a\n" + beginCst + "\nstale\n" + endCst + second + "\nz", 1},
		{"negative: only the second block drifted", beginCst + want + endCst + surfaceBeginCst + surfaceEndCst, 1},
		{"negative: the second block's markers are missing", beginCst + want + endCst, 2},
		{"negative: missing markers", "a\nz", 2},
		{"negative: markers out of order", endCst + want + beginCst + second, 2},
		{"boundary: the coverage block is not compared",
			beginCst + want + endCst + "\n" + coverBeginCst + "\nanything\n" + coverEndCst + second, 0},
		{"corner: the blocks in the other order", second + beginCst + want + endCst, 0},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var out, errb bytes.Buffer
			if rc := checkDoc(tt.doc, blocks, &out, &errb); rc != tt.expected {
				t.Errorf("rc = %d, expected %d (stderr %q)", rc, tt.expected, errb.String())
			}
		})
	}
}

func TestDiffLinesNamesTheLine(t *testing.T) {
	d := diffLines("a\nb\nc", "a\nB\nc")
	if !strings.Contains(d, "line 2:") || strings.Contains(d, "line 1:") {
		t.Errorf("diff = %q, expected only line 2", d)
	}
}

func TestReadProfile(t *testing.T) {
	const p = goipPkgCst
	tests := []struct {
		description string
		profile     string
		object      string
		expected    coverCounts
	}{
		// positive
		{"per-object attribution",
			"mode: set\n" + p + "obj_fou.go:1.1,2.2 8 1\n" + p + "obj_fou_write.go:1.1,2.2 2 0\n",
			"fou", coverCounts{Statements: 10, Covered: 8}},
		{"the link_ prefix",
			"mode: set\n" + p + "link_amt_args.go:1.1,2.2 4 1\n", "link", coverCounts{Statements: 4, Covered: 4}},
		{"an abbreviated file word",
			"mode: set\n" + p + "obj_maddr.go:1.1,2.2 3 0\n", "maddress", coverCounts{Statements: 3}},
		{"a file word that is not the object's name",
			"mode: set\n" + p + "ipstats_show.go:1.1,2.2 5 2\n", "stats", coverCounts{Statements: 5, Covered: 5}},
		// boundary
		{"an object with no file is absent",
			"mode: set\n" + p + "obj_fou.go:1.1,2.2 8 1\n", "token", coverCounts{}},
		// corner
		{"a shared file",
			"mode: set\n" + p + "dispatch.go:1.1,2.2 6 1\n" + p + "render/x.go:1.1,2.2 4 0\n",
			sharedCst, coverCounts{Statements: 10, Covered: 6}},
		{"a block repeated across test binaries counts once, covered if any ran",
			"mode: atomic\n" + p + "obj_sr.go:1.1,2.2 7 0\n" + p + "obj_sr.go:1.1,2.2 7 3\n",
			"sr", coverCounts{Statements: 7, Covered: 7}},
		{"another package is ignored",
			"mode: set\ngithub.com/randomizedcoder/xtcp2/pkg/xtcpnl/obj_fou.go:1.1,2.2 9 1\n",
			"fou", coverCounts{}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, err := readProfile(strings.NewReader(tt.profile))
			if err != nil {
				t.Fatal(err)
			}
			var c coverCounts
			if g := got[tt.object]; g != nil {
				c = *g
			}
			if c != tt.expected {
				t.Errorf("%s = %+v, expected %+v", tt.object, c, tt.expected)
			}
		})
	}
}

func TestReadProfileBad(t *testing.T) {
	tests := []struct {
		description string
		profile     string
	}{
		{"garbage", "mode: set\nnot a profile line\n"},
		{"a non-numeric count", "mode: set\n" + goipPkgCst + "obj_fou.go:1.1,2.2 8 x\n"},
		{"a negative count", "mode: set\n" + goipPkgCst + "obj_fou.go:1.1,2.2 8 -1\n"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			_, err := readProfile(strings.NewReader(tt.profile))
			if !errors.Is(err, errBadProfile) || !strings.Contains(err.Error(), "line 2") {
				t.Errorf("err = %v, expected errBadProfile naming line 2", err)
			}
		})
	}
}

func TestRenderCover(t *testing.T) {
	out := renderCover([]string{"fou", "token"},
		map[string]*coverCounts{"fou": {Statements: 10, Covered: 8}, sharedCst: {Statements: 10, Covered: 2}}, "`abc` on 2026-12-09")
	tests := []struct {
		description string
		expected    string
	}{
		{"positive: a measured object", "| `fou` | 10 | 8 | 80.0 % |"},
		{"boundary: an object with no file is a dash, not 0 %", "| `token` | — | — | — |"},
		{"corner: the shared row", "| `(shared)` | 10 | 2 | 20.0 % |"},
		{"corner: the total", "| **total** | **20** | **10** | **50.0 %** |"},
		{"the stamp", "at `abc` on 2026-12-09"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if !strings.Contains(out, tt.expected) {
				t.Errorf("missing %q in\n%s", tt.expected, out)
			}
		})
	}
}

// TestDocIsFresh is -check over the repository, when the doc is there (the
// nix Go source leaves docs/ out; the test-goipcov-table check runs it over
// the full tree instead).
func TestDocIsFresh(t *testing.T) {
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, docPathCst)); err != nil {
		t.Skipf("no %s in this source tree", docPathCst)
	}
	var out, errb bytes.Buffer
	if rc := run([]string{"-root", root, "-check"}, &out, &errb); rc != 0 {
		t.Errorf("goipcov -check rc %d:\n%s", rc, errb.String())
	}
}
