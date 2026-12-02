//go:build gotc_write

package gotc

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/wsreplay"
)

// tdcActionSkips pins the tdc `tc actions` writes gotc refuses, by the
// action kind named: none since 23W ported increment 23's six.
var tdcActionSkips = map[string]int{}

// tdcActionKnown are the `tc actions` rows gotc cannot match, each with why.
var tdcActionKnown = map[string]string{}

// tdcActionWritesSent pins how many tdc `tc actions` writes gotc matches
// exactly (22W: gact and the 12 kinds of increment 12; 23W: bpf 7, pedit 69, ife 48, tunnel_key 35, ct 17,
// gate 8).
const tdcActionWritesSent = 516

var actionWriteRefused = regexp.MustCompile(`not implemented: tc actions action kind (\S+)`)

// TestGotcTdcActionWrites replays every tdc `tc actions` write (add,
// change, replace, delete, del and flush): tc's request bytes, output and
// exit code matched, simple's environment bytes masked (W189), or the
// refusal counted by kind.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcTdcActionWrites
func TestGotcTdcActionWrites(t *testing.T) {
	roots, err := filepath.Glob(tdcGlob)
	if err != nil || len(roots) == 0 {
		t.Fatalf("no tdc corpus: %v", err)
	}
	pschedContent = readFile(t, pschedRow)
	var dirs []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Name() == "ip.pcap" {
				dirs = append(dirs, filepath.Dir(p))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(dirs)
	skips := map[string]int{}
	sent := 0
	for _, dir := range dirs {
		var row tdcCmdRow
		if err := json.Unmarshal([]byte(readFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
			t.Fatal(err)
		}
		if strings.ContainsAny(row.Cmd, "|;&<>$") {
			continue
		}
		args := shellWords(row.Cmd)
		if len(args) < 3 || args[0] != "tc" {
			continue
		}
		obj := tcShowObject(args[1:])
		i := slices.Index(args, obj)
		if i+1 >= len(args) || !matches(obj, "actions") {
			continue
		}
		if !writeVerb(args[i+1], "add", "change", "replace", "delete", "flush") {
			continue
		}
		path := filepath.Join(dir, "ip.pcap")
		r, err := wsreplay.Open(path, wsreplay.Options{Err: ErrReplay, Canon: w189Canon(args[1:]), Clone: "gotc", Tool: "tc"})
		if err != nil {
			t.Fatal(err)
		}
		src := &ReplaySource{Replay: r, path: path}
		var out, errb bytes.Buffer
		rc := run(config{src: src, sys: testSys(t, dir)}, args[1:], &out, &errb)
		if m := actionWriteRefused.FindStringSubmatch(errb.String()); m != nil {
			skips[m[1]]++
			continue
		}
		wantRC, err := strconv.Atoi(strings.TrimSpace(readFile(t, filepath.Join(dir, "ip.rc"))))
		if err != nil {
			t.Fatal(err)
		}
		got := result{stdout: out.String(), stderr: errb.String(), rc: rc, pending: src.Pending()}
		want := result{stdout: readFile(t, filepath.Join(dir, "ip.out")), stderr: readFile(t, filepath.Join(dir, "ip.err")), rc: wantRC}
		if got != want {
			if _, ok := tdcActionKnown[row.ID]; ok {
				continue
			}
			t.Errorf("%s: %s\n got  %#v\n want %#v", row.ID, row.Cmd, got, want)
			continue
		}
		if _, ok := tdcActionKnown[row.ID]; ok {
			t.Errorf("%s now matches; drop it from tdcActionKnown", row.ID)
		}
		sent++
	}
	t.Logf("matched %d tdc action writes; refused %v", sent, skips)
	if sent != tdcActionWritesSent {
		t.Errorf("matched %d tdc action writes, want %d", sent, tdcActionWritesSent)
	}
	for k, n := range skips {
		if tdcActionSkips[k] != n {
			t.Errorf("%s refused %d times, want %d", k, n, tdcActionSkips[k])
		}
	}
	for k, n := range tdcActionSkips {
		if skips[k] != n {
			t.Errorf("%s refused %d times, want %d", k, skips[k], n)
		}
	}
}
