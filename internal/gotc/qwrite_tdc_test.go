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
)

// The tdc corpus's own commands are tc's request oracle for writes: each
// row's ip.pcap holds what tc sent for cmd and the kernel's answer, ip.out,
// ip.err and ip.rc what tc printed. A qdisc or class write of a kind gotc
// parses must match all of it, request bytes included; a write of a kind
// whose parser waits for increment 18 or 19 is refused, counted by kind.

// tdcWriteSkips pins the refusals by kind.
var tdcWriteSkips = map[string]int{}

// tdcWriteKnown are the rows gotc cannot match, each with why.
var tdcWriteKnown = map[string]string{
	// W26: tc writes the 17th quantum past quanta[16] and sends what the
	// stack holds; gotc refuses the 17th by name.
	"tdc/qdiscs/ets/65b6": "W26: 17 ets quanta",
}

// tdcWritesSent pins how many tdc writes gotc sends exactly.
const tdcWritesSent = 409

var writeKindRefused = regexp.MustCompile(`not implemented: tc (?:qdisc|class) write of kind (\S+)`)

type tdcCmdRow struct {
	ID  string `json:"id"`
	Cmd string `json:"cmd"`
}

// TestGotcTdcWrites replays every tdc qdisc and class write.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcTdcWrites
func TestGotcTdcWrites(t *testing.T) {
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
		args := strings.Fields(row.Cmd)
		if len(args) < 3 || args[0] != "tc" || strings.ContainsAny(row.Cmd, "|;&<>$'\"") {
			continue
		}
		obj := tcShowObject(args[1:])
		i := slices.Index(args, obj)
		if i+1 >= len(args) {
			continue
		}
		verb := args[i+1]
		qdisc := obj == "qdisc" && writeVerb(verb, "add", "change", "replace", "link", "delete")
		class := obj == "class" && writeVerb(verb, "add", "change", "replace", "delete")
		if !qdisc && !class {
			continue
		}
		src, err := NewReplaySource(filepath.Join(dir, "ip.pcap"))
		if err != nil {
			t.Fatal(err)
		}
		var out, errb bytes.Buffer
		rc := run(config{src: src, sys: testSys(t, dir)}, args[1:], &out, &errb)
		if m := writeKindRefused.FindStringSubmatch(errb.String()); m != nil {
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
			if _, ok := tdcWriteKnown[row.ID]; ok {
				continue
			}
			t.Errorf("%s: %s\n got  %#v\n want %#v", row.ID, row.Cmd, got, want)
			continue
		}
		if _, ok := tdcWriteKnown[row.ID]; ok {
			t.Errorf("%s now matches; drop it from tdcWriteKnown", row.ID)
		}
		sent++
	}
	t.Logf("matched %d tdc writes; refused by kind %v", sent, skips)
	if sent != tdcWritesSent {
		t.Errorf("matched %d tdc writes, want %d", sent, tdcWritesSent)
	}
	for k, n := range skips {
		if tdcWriteSkips[k] != n {
			t.Errorf("kind %s refused %d times, want %d", k, n, tdcWriteSkips[k])
		}
	}
	for k, n := range tdcWriteSkips {
		if skips[k] != n {
			t.Errorf("kind %s refused %d times, want %d", k, skips[k], n)
		}
	}
}

// tdcFilterSkips pins the tdc filter writes gotc refuses, by what it
// names: a filter kind (flower, bpf), police, an action kind, an ematch
// kind, or an ematch lead. basic, cgroup and flow's match are sent since
// 21W; five of their rows carry skbedit.
var tdcFilterSkips = map[string]int{
	"kind bpf": 4, "kind flower": 2,
	"action bpf": 1, "action connmark": 1, "action csum": 1, "action ct": 7, "action ctinfo": 1,
	"action gate": 1, "action ife": 2, "action mirred": 10, "action mpls": 1, "action nat": 1,
	"action pedit": 1, "action police": 6, "action sample": 1, "action skbedit": 7, "action skbmod": 1,
	"action tunnel_key": 1, "action vlan": 1,
}

// tdcFilterKnown are the filter rows gotc cannot match, each with why.
var tdcFilterKnown = map[string]string{}

// tdcFilterWritesSent pins how many tdc filter and chain writes gotc
// matches exactly (20W 134, 21W's basic, cgroup and flow match 111 more).
const tdcFilterWritesSent = 245

var filterWriteRefused = regexp.MustCompile(`not implemented: (?:tc filter (?:write of kind (\S+)|(\S+) police|action kind (\S+)|write of ematch kind (\S+))|tc ematch .*\((W\d+)\))`)

// filterRefusal is the name a refusal gives: the kind, "police", the
// action kind, the ematch kind, or the ematch lead.
func filterRefusal(stderr string) (string, bool) {
	m := filterWriteRefused.FindStringSubmatch(stderr)
	switch {
	case m == nil:
		return "", false
	case m[1] != "":
		return "kind " + m[1], true
	case m[2] != "":
		return "police", true
	case m[3] != "":
		return "action " + m[3], true
	case m[4] != "":
		return "ematch " + m[4], true
	}
	return "ematch " + m[5], true
}

// TestGotcTdcFilterWrites replays every tdc filter and chain write: the
// words split as sh would (the basic and cgroup ematches are quoted), and
// tc's request bytes, output and exit code matched, or the refusal
// counted by name.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcTdcFilterWrites
func TestGotcTdcFilterWrites(t *testing.T) {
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
		if i+1 >= len(args) {
			continue
		}
		verb := args[i+1]
		filter := obj == "filter" && writeVerb(verb, "add", "change", "replace", "delete")
		chain := obj == "chain" && writeVerb(verb, "add", "delete")
		if !filter && !chain {
			continue
		}
		src, err := NewReplaySource(filepath.Join(dir, "ip.pcap"))
		if err != nil {
			t.Fatal(err)
		}
		var out, errb bytes.Buffer
		rc := run(config{src: src, sys: testSys(t, dir)}, args[1:], &out, &errb)
		if why, ok := filterRefusal(errb.String()); ok {
			skips[why]++
			continue
		}
		wantRC, err := strconv.Atoi(strings.TrimSpace(readFile(t, filepath.Join(dir, "ip.rc"))))
		if err != nil {
			t.Fatal(err)
		}
		got := result{stdout: out.String(), stderr: errb.String(), rc: rc, pending: src.Pending()}
		want := result{stdout: readFile(t, filepath.Join(dir, "ip.out")), stderr: readFile(t, filepath.Join(dir, "ip.err")), rc: wantRC}
		if got != want {
			if _, ok := tdcFilterKnown[row.ID]; ok {
				continue
			}
			t.Errorf("%s: %s\n got  %#v\n want %#v", row.ID, row.Cmd, got, want)
			continue
		}
		if _, ok := tdcFilterKnown[row.ID]; ok {
			t.Errorf("%s now matches; drop it from tdcFilterKnown", row.ID)
		}
		sent++
	}
	t.Logf("matched %d tdc filter writes; refused %v", sent, skips)
	if sent != tdcFilterWritesSent {
		t.Errorf("matched %d tdc filter writes, want %d", sent, tdcFilterWritesSent)
	}
	for k, n := range skips {
		if tdcFilterSkips[k] != n {
			t.Errorf("%s refused %d times, want %d", k, n, tdcFilterSkips[k])
		}
	}
	for k, n := range tdcFilterSkips {
		if skips[k] != n {
			t.Errorf("%s refused %d times, want %d", k, skips[k], n)
		}
	}
}
