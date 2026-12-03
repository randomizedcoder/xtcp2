package gotc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/wsreplay"
)

// corpusRows is how many rows each space holds (V002).
var corpusRows = map[string]int{
	"tcqdisc": 142, "tcclass": 82, "tcfilter": 159, "tcflower": 97, "tcaction": 138, "tcaction2": 105,
	"tcsched": 87, "tcaqm": 132,
}

// corpusKnown are the rows gotc cannot match byte for byte, each with the
// reason, so the rest are held exactly.
var corpusKnown = map[string]string{
	// Q34: tc's second graph walks freed nodes; its stderr's first line is
	// heap garbage ("!!!Deficit N, rta_len=<garbage>"). gotc gives the
	// abort's line and status.
	"tcclass/ng-012": "Q34 heap garbage on stderr",
}

// corpusWrites are the write rows 9C recorded so none could pass as a
// read: gotc refuses each, exit 255, sending nothing.
// corpusRefused are the rows gotc refuses, exit 255, naming what: a
// flower get with match keys.
var corpusRefused = map[string]string{
	// FL21: tc parses get's match keys, sends them, then fails on the
	// words left; gotc refuses the key.
	"tcflower/ng-004": "not implemented: flower ip_proto in a get",
	// 20W: W110, where tc prints a tc_gact_p nothing set (flower, the last
	// kind waiting, went live in 24W).
	"tcfwrite/ng-033": "uninitialised tc_gact_p (W110)",
	// 21W: where tc writes or reads memory it does not own, and the two
	// ematch kinds refused by name (police went live in 22W). Trees past
	// their bound, which tc truncates and sends (W97, W151), are sent as
	// tc sends them since 23W.
	"tcematch/ec-104": "quoted run past strbuf (W123)",
	"tcematch/ng-100": "quoted run past strbuf (W123)",
	"tcematch/ng-101": "quoted run past strbuf (W123)",
	"tcematch/ng-068": "meta mask walk past its NUL (W125)",
	"tcematch/ng-016": "kind of 63 bytes or more (W126)",
	"tcematch/ng-017": "kind of 63 bytes or more (W126)",
	"tcematch/ng-108": "not implemented: tc filter write of ematch kind ipt",
	"tcematch/ng-109": "not implemented: tc filter write of ematch kind ipset",
	"tcematch/ng-110": "not implemented: tc filter write of ematch kind ipset",
	// 23W: tc reaches bpf(2), libbpf or the ELF loader (eBPF), which gotc
	// never does (W314); ct reads past its 63-byte nat copy (W280); gate
	// casts inf, nan and out-of-range times with undefined behavior (W297).
	"tcact2write/ng-139": "eBPF program via bpf(2)", "tcact2write/ng-140": "eBPF program via bpf(2)",
	"tcact2write/ng-141": "eBPF program via bpf(2)", "tcact2write/ng-142": "eBPF program via bpf(2)",
	"tcact2write/ng-143": "eBPF program via bpf(2)", "tcact2write/ng-144": "eBPF program via bpf(2)",
	"tcact2write/ng-153": "eBPF program via bpf(2)", "tcact2write/ng-154": "eBPF program via bpf(2)",
	"tcact2write/ec-168": "reads past its unterminated 63-byte copy (W280)",
	"tcact2write/ec-204": "undefined behavior (W297)", "tcact2write/ec-205": "undefined behavior (W297)",
	"tcact2write/ec-206": "undefined behavior (W297)",
	// 24W: flower MACs that send uninitialised stack bytes (W370) or shift
	// by 64 or more (W372), option copies past tc's 4096-byte buffers
	// (W383, W384, W386), tc's crashes on an erspan option with no ':'
	// (W385) and a gtp option with no QFI (W387), and get_u64's stale
	// errno after a failed batch line (W397).
	"tcflowerwrite/ec-059": "is undefined, W372)", "tcflowerwrite/ec-060": "is undefined, W372)",
	"tcflowerwrite/ec-066": "uninitialised stack bytes, W370)", "tcflowerwrite/ec-067": "uninitialised stack bytes, W370)",
	"tcflowerwrite/ec-068": "uninitialised stack bytes, W370)", "tcflowerwrite/ec-069": "uninitialised stack bytes, W370)",
	"tcflowerwrite/ec-162": "4096-byte buffer (W384)",
	"tcflowerwrite/ng-070": "NULL minus the word, W385)",
	"tcflowerwrite/ng-071": "4096-byte buffer (W386)",
	"tcflowerwrite/ng-074": "4096-byte buffer (W383)",
	"tcflowerwrite/ng-075": "segfaults, W387)", "tcflowerwrite/ng-076": "segfaults, W387)",
	"tcflowerwrite/ng-088": "stale errno, W397)",
}

// qwriteSent are the corpusWrites rows the gotc_write build sends and
// matches (17W, 18W, 19W), or answers as tc does before it sends (20W:
// the device is looked up before parse_fopt, so a missing one is "Cannot
// find device", rc 1, even for flower, whose parser waits).
var qwriteSent = map[string]bool{
	"tcqdisc/ng-018": true, "tcclass/ng-011": true,
	"tcsched/ng-001": true, "tcsched/ng-002": true, "tcsched/ng-003": true, "tcsched/ng-004": true,
	"tcaqm/ng-001": true, "tcaqm/ng-002": true, "tcaqm/ng-003": true,
	"tcfilter/ng-024": true, "tcflower/ng-009": true,
	// 22W: the deletes 9C recorded; tc's failed talk leaves "action" for
	// do_action to read as a command (W187).
	"tcaction/ng-006": true, "tcaction2/ng-007": true,
}

var corpusWrites = map[string]bool{
	"tcqdisc/ng-018": true, "tcclass/ng-011": true, "tcfilter/ng-024": true, "tcflower/ng-009": true,
	"tcaction/ng-006": true, "tcaction2/ng-007": true,
	"tcsched/ng-001": true, "tcsched/ng-002": true, "tcsched/ng-003": true, "tcsched/ng-004": true,
	"tcaqm/ng-001": true, "tcaqm/ng-002": true, "tcaqm/ng-003": true,
}

// pschedRow is the one row that reads the workbench's /proc/net/psched
// beside its capture; pschedContent is what it read, loaded before any
// row's Chdir.
const pschedRow = "../../pkg/xtcpnl/testdata/7_3_1/ws/tcqdisc/pw-001/psched.out"

var pschedContent string

// shareDir holds the workbench tc's CONF_USR_DIR files (iproute2 7.2.0's
// share/iproute2), as an absolute path taken before any row's Chdir.
var shareDir = func() string {
	d, err := filepath.Abs(filepath.Join("testdata", "share-iproute2"))
	if err != nil {
		panic(err)
	}
	return d
}()

// tcLibTestDir holds the workbench tc's LIBDIR/tc *.dist files, as an
// absolute path taken before any row's Chdir.
var tcLibTestDir = func() string {
	d, err := filepath.Abs(filepath.Join("testdata", "tc-lib"))
	if err != nil {
		panic(err)
	}
	return d
}()

type cmdJSON struct {
	ID     string `json:"id"`
	Cmd    string `json:"cmd"`
	Result struct {
		Status string `json:"status"`
	} `json:"result"`
}

func readCmdJSON(t *testing.T, dir string) cmdJSON {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "cmd.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c cmdJSON
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("%s/cmd.json: %v", dir, err)
	}
	return c
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type result struct {
	stdout, stderr string
	rc, pending    int
}

// testSys is a sysFS root holding the workbench's psched and, when the row
// has one, its cls.txt (the -cf file, read relative to the root).
func testSys(t *testing.T, rowDir string) sysFS {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "proc", "net"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "proc", "net", "psched"), []byte(pschedContent), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(rowDir, "cls.txt")); err == nil {
		rt, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := rt.Close(); err != nil {
				t.Error(err)
			}
		}()
		if err := rt.WriteFile("cls.txt", b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// tc's CONF_USR_DIR files: the workbench tc's ematch_map and rt_realms.
	if err := os.MkdirAll(filepath.Join(root, confUsrDirCst), 0o755); err != nil {
		t.Fatal(err)
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rt.Close(); err != nil {
			t.Error(err)
		}
	}()
	for _, name := range []string{ematchMapName, "rt_realms"} {
		b, err := os.ReadFile(filepath.Join(shareDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := rt.WriteFile(strings.TrimPrefix(confUsrDirCst, "/")+"/"+name, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// tc's LIBDIR/tc distribution tables (netem's get_distribution), the
	// workbench iproute2 7.2.0's, at gotc's default tcLibDir.
	dists, err := filepath.Glob(filepath.Join(tcLibTestDir, "*.dist"))
	if err != nil || len(dists) == 0 {
		t.Fatalf("no tc-lib dist files: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "usr", "lib", "tc"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, d := range dists {
		b, err := os.ReadFile(d)
		if err != nil {
			t.Fatal(err)
		}
		if err := rt.WriteFile("usr/lib/tc/"+filepath.Base(d), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The workbench's dummy d0 has no speed: its sysfs file opens and
	// reads EINVAL, which read_prop's fgets reports as unknown (W9).
	if err := os.MkdirAll(filepath.Join(root, "sys", "class", "net", "d0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := rt.WriteFile("sys/class/net/d0/speed", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return sysFS{root: root, usrDir: confUsrDirCst}
}

// replayIn replays dir's ip.pcap through gotc, with stdin for `-batch -`.
func replayIn(t *testing.T, dir string, stdin io.Reader, args ...string) result {
	t.Helper()
	return replayCanon(t, dir, stdin, nil, args...)
}

// replayCanon is replayIn with requests matched through canon (nil is
// CanonSeqPID).
func replayCanon(t *testing.T, dir string, stdin io.Reader, canon func([]byte) []byte, args ...string) result {
	t.Helper()
	path := filepath.Join(dir, "ip.pcap")
	r, err := wsreplay.Open(path, wsreplay.Options{Err: ErrReplay, Canon: canon, Clone: "gotc", Tool: "tc"})
	if err != nil {
		t.Fatal(err)
	}
	src := &ReplaySource{Replay: r, path: path}
	var out, errb bytes.Buffer
	rc := run(config{src: src, stdin: stdin, sys: testSys(t, dir)}, args, &out, &errb)
	return result{stdout: out.String(), stderr: errb.String(), rc: rc, pending: src.Pending()}
}

// w189Canon is the canon for a command line whose simple actions copy
// SIMP_MAX_DATA bytes from their sdata word on (W189): past the words'
// NULs tc copies its environment, which gotc sends as zeros, so each
// TCA_DEF_DATA is masked from the end of argv on, worked out here from the
// row's own words. Nil (CanonSeqPID) when nothing reaches past argv, and
// for a batch, whose line buffer gotc rebuilds in full.
func w189Canon(args []string) func([]byte) []byte {
	var known []int // per sdata word, in order: the bytes argv holds from it
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-batch" || args[i] == "-b" {
			return nil
		}
		if args[i] == "sdata" {
			n := len(strings.Join(args[i+1:], "\x00")) + 1
			known = append(known, min(n, 32))
		}
	}
	if !slices.ContainsFunc(known, func(n int) bool { return n < 32 }) {
		return nil
	}
	// tc_defact PARMS (an rtattr of 24, type 2), then DEF_DATA (36, type 3).
	parms, data := []byte{24, 0, 2, 0}, []byte{36, 0, 3, 0}
	return func(req []byte) []byte {
		b := wsreplay.CanonSeqPID(req)
		k := 0
		for i := 0; i+4+20+4+32 <= len(b) && k < len(known); i++ {
			if !bytes.Equal(b[i:i+4], parms) || !bytes.Equal(b[i+24:i+28], data) {
				continue
			}
			clear(b[i+28+known[k] : i+28+32])
			k++
			i += 24 + 4 + 32 - 1
		}
		return b
	}
}

// jsonStream checks s is one or more JSON documents and nothing else.
func jsonStream(s string) error {
	dec := json.NewDecoder(strings.NewReader(s))
	n := 0
	for {
		var v any
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		n++
	}
	if n == 0 {
		return errors.New("no document")
	}
	return nil
}

// TestGotcCorpus replays every tcqdisc and tcclass row through gotc with
// the arguments tc was run with, and holds its stdout, stderr and exit
// code to tc's. Replay checks each request is tc's, byte for byte (seq
// aside), and the pending count that every recorded request was asked for.
//
// go test ./internal/gotc/ -run TestGotcCorpus
func TestGotcCorpus(t *testing.T) {
	bases, err := filepath.Glob("../../pkg/xtcpnl/testdata/*/ws/tcqdisc")
	if err != nil {
		t.Fatal(err)
	}
	spaces := []string{"tcclass", "tcfilter", "tcflower", "tcaction", "tcaction2", "tcsched", "tcaqm"}
	if writesBuilt {
		spaces = append(spaces, "tcqwrite")
		corpusRows["tcqwrite"] = 125
		spaces = append(spaces, "tcswrite")
		corpusRows["tcswrite"] = 114
		spaces = append(spaces, "tcawrite")
		corpusRows["tcawrite"] = 160
		spaces = append(spaces, "tcfwrite")
		corpusRows["tcfwrite"] = 183
		spaces = append(spaces, "tcematch")
		corpusRows["tcematch"] = 257
		spaces = append(spaces, "tcactwrite")
		corpusRows["tcactwrite"] = 363
		spaces = append(spaces, "tcact2write")
		corpusRows["tcact2write"] = 418
		spaces = append(spaces, "tcflowerwrite")
		corpusRows["tcflowerwrite"] = 262
	}
	for _, sp := range spaces {
		more, err := filepath.Glob("../../pkg/xtcpnl/testdata/*/ws/" + sp)
		if err != nil {
			t.Fatal(err)
		}
		bases = append(bases, more...)
	}
	pschedContent = readFile(t, pschedRow)
	if len(bases) == 0 {
		t.Fatal("no tc ws corpus")
	}
	rows, jsonRows, invalidJSON := 0, 0, 0
	perBase := map[string]int{}
	for _, base := range bases {
		base, err := filepath.Abs(base)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(base)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(base, e.Name())
			c := readCmdJSON(t, dir)
			rows++
			perBase[filepath.Base(base)]++
			t.Run(c.ID, func(t *testing.T) {
				got, want := corpusRow(t, dir, c)
				if corpusWrites[c.ID] && (!writesBuilt || !qwriteSent[c.ID]) {
					if got.rc != 255 || !strings.Contains(got.stderr, "not implemented") || got.stdout != "" {
						t.Fatalf("write row not refused: %#v", got)
					}
					return
				}
				if what, ok := corpusRefused[c.ID]; ok {
					if got.rc != 255 || !strings.Contains(got.stderr, what) {
						t.Fatalf("row not refused for %s: %#v", what, got)
					}
					return
				}
				if why, ok := corpusKnown[c.ID]; ok {
					if got.rc != want.rc || got.stdout != want.stdout {
						t.Fatalf("known row (%s) changed: got %#v\nwant %#v", why, got, want)
					}
					return
				}
				if got != want {
					t.Fatalf("%s\n got  %#v\n want %#v", c.Cmd, got, want)
				}
				if strings.Contains(" "+c.Cmd+" ", " -j ") && strings.HasPrefix(got.stdout, "[") {
					jsonRows++
					if err := jsonStream(got.stdout); err != nil {
						invalidJSON++ // tc's own: Q12, Q22, Q28
					}
				}
			})
		}
	}
	t.Logf("replayed %d tc rows, %d printing JSON, %d of them not a clean JSON stream", rows, jsonRows, invalidJSON)
	for name, want := range corpusRows {
		if perBase[name] != want {
			t.Errorf("%s: %d rows, want %d", name, perBase[name], want)
		}
	}
}

// corpusRow runs one row: a batch row's file is read from the row's
// directory, or from stdin after `<`.
func corpusRow(t *testing.T, dir string, c cmdJSON) (got, want result) {
	t.Helper()
	if c.Result.Status != "OK" {
		t.Fatalf("row status %s", c.Result.Status)
	}
	args := shellWords(c.Cmd) // "" and quoted ematch words (tcfwrite)
	if len(args) == 0 || args[0] != "tc" {
		t.Fatalf("cmd %q is not a tc command", c.Cmd)
	}
	args = args[1:]
	var stdin io.Reader
	if n := len(args); n >= 2 && args[n-2] == "<" {
		f, err := os.Open(filepath.Join(dir, args[n-1]))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := f.Close(); err != nil {
				t.Error(err)
			}
		})
		stdin, args = f, args[:n-2]
	}
	t.Chdir(dir)
	got = replayCanon(t, dir, stdin, w189Canon(args), args...)
	wantRC, err := strconv.Atoi(strings.TrimSpace(readFile(t, filepath.Join(dir, "ip.rc"))))
	if err != nil {
		t.Fatal(err)
	}
	want = result{
		stdout: readFile(t, filepath.Join(dir, "ip.out")),
		stderr: readFile(t, filepath.Join(dir, "ip.err")),
		rc:     wantRC,
	}
	return got, want
}
