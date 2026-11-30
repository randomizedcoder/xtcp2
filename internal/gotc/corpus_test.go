package gotc

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
	// 20W: what waits for a later increment (police and the other actions,
	// basic, cgroup, flower, bpf and flow's ematch), and W110, where tc
	// prints a tc_gact_p nothing set.
	"tcfwrite/ec-111": "not implemented: tc filter fw police",
	"tcfwrite/ec-112": "not implemented: tc filter u32 police",
	"tcfwrite/ec-113": "not implemented: tc filter action kind mirred",
	"tcfwrite/ec-116": "not implemented: tc filter write of kind flower",
	"tcfwrite/ec-117": "not implemented: tc filter write of kind bpf",
	"tcfwrite/ng-033": "uninitialised tc_gact_p (W110)",
	// 21W: where tc writes or reads memory it does not own, police and the
	// two ematch kinds refused by name, and trees past their bound, which
	// tc truncates and sends (W97, W151).
	"tcematch/ec-104": "quoted run past strbuf (W123)",
	"tcematch/ng-100": "quoted run past strbuf (W123)",
	"tcematch/ng-101": "quoted run past strbuf (W123)",
	"tcematch/ng-068": "meta mask walk past its NUL (W125)",
	"tcematch/ng-016": "kind of 63 bytes or more (W126)",
	"tcematch/ng-017": "kind of 63 bytes or more (W126)",
	"tcematch/ec-138": "not implemented: tc filter basic police",
	"tcematch/ec-139": "not implemented: tc filter basic police",
	"tcematch/ec-140": "not implemented: tc filter cgroup police",
	"tcematch/ng-108": "not implemented: tc filter write of ematch kind ipt",
	"tcematch/ng-109": "not implemented: tc filter write of ematch kind ipset",
	"tcematch/ng-110": "not implemented: tc filter write of ematch kind ipset",
	"tcematch/ec-137": "addattr_l exceeded its bound of 4096",
	"tcematch/ng-095": "addraw_l exceeded its bound of 16384",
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
	src, err := NewReplaySource(filepath.Join(dir, "ip.pcap"))
	if err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	rc := run(config{src: src, stdin: stdin, sys: testSys(t, dir)}, args, &out, &errb)
	return result{stdout: out.String(), stderr: errb.String(), rc: rc, pending: src.Pending()}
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
	got = replayIn(t, dir, stdin, args...)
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
