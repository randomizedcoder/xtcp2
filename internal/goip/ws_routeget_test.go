//go:build goip_write

package goip

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The W10 route get replay: every `ip route get` row of the workbench's
// route get families (routeget4, routeget6 and routegetx) and of the fib
// selftest families (fibrule, fibt), run through goip over the row's own
// capture. Unlike GOIP_REPLAY's source, which answers a single get with the
// recorded reply of its type whatever was asked, routeGetReplay answers only
// a request byte-identical to one ip sent (seq and pid aside), so a wrong
// tos, port or flow label fails as no reply. Each row is "same" when goip
// exits as ip did, prints ip.out, prints ip.err (goip's "goip: " prefix
// aside) and sends ip's requests in ip's order; the rest are a golden.
// Regenerate it with:
//
//	go test -tags goip_write ./internal/goip/ -run TestWsRouteGet -update-ws-routeget

var updateWsRouteGet = flag.Bool("update-ws-routeget", false, "rewrite testdata/ws-routeget.txt")

// wsRouteGetSpaces are the corpus roots and families the replay reads.
var wsRouteGetSpaces = []struct{ root, space string }{
	{wsCorpusDir, "routeget4"},
	{wsCorpusDir, "routeget6"},
	{wsCorpusDir, "fibrule"},
	{wsCorpusDir, "fibt"},
	{wsCorpusDir731, "routegetx"},
}

// wsRouteGetArgs is a row's command without ip and its options, when it is
// a route get: the options, and the words after `get`.
func wsRouteGetArgs(cmd string) (options, []string, bool) {
	f := wsObjArgv(cmd)
	if len(f) < 2 || filepath.Base(f[0]) != "ip" || strings.Contains(cmd, "$") {
		return options{}, nil, false
	}
	o, rest, err := parseOptions(f[1:])
	if err != nil || len(rest) < 2 {
		return options{}, nil, false
	}
	obj, err := lookupObject(rest[0])
	if err != nil || obj.canonical() != "route" || !matchesPrefix(rest[1], routeGetVerbCst) {
		return options{}, nil, false
	}
	return o, rest[2:], true
}

// wsRouteGetRun is run's tail over src: the options as run applies them,
// then routeGet, its error printed and mapped to an exit as run does.
func wsRouteGetRun(src Source, o options, args []string) (rc int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	c := newRunCtx(nil, &out, &errOut)
	c.src = src
	c.family = o.family
	c.json = o.json
	c.showStats, c.showDetails = o.showStats, o.showDetails
	if err := routeGet(c, args); err != nil {
		fmt.Fprintf(&errOut, "goip: %v\n", err)
		return exitCodeOf(err), out.String(), errOut.String()
	}
	return ExitOK, out.String(), errOut.String()
}

// wsRouteGetOutcome names how goip's run differs from ip's, "same" if not.
// goip's "goip: " prefix is stripped before stderr is compared.
func wsRouteGetOutcome(rc int, stdout, stderr string, sent, ipReqs [][]byte, wantRC int, wantOut, wantErr string) string {
	var diffs []string
	if rc != wantRC {
		diffs = append(diffs, fmt.Sprintf("rc %d/%d", rc, wantRC))
	}
	if stdout != wantOut {
		diffs = append(diffs, "stdout")
	}
	if strings.ReplaceAll(stderr, "goip: ", "") != wantErr {
		diffs = append(diffs, "stderr")
	}
	if !slices.EqualFunc(sent, ipReqs, bytes.Equal) {
		diffs = append(diffs, fmt.Sprintf("requests %d/%d", len(sent), len(ipReqs)))
	}
	if len(diffs) == 0 {
		return "same"
	}
	return strings.Join(diffs, ", ")
}

func TestWsRouteGetOutcome(t *testing.T) {
	a, b := []byte{1}, []byte{2}
	tests := []struct {
		description string
		rc          int
		stdout      string
		stderr      string
		sent        [][]byte
		expected    string
	}{
		{"positive: the same run", 0, "x\n", "", [][]byte{a, b}, "same"},
		{"negative: another exit", 1, "x\n", "", [][]byte{a, b}, "rc 1/0"},
		{"negative: a request byte differs", 0, "x\n", "", [][]byte{a, a}, "requests 2/2"},
		{"negative: a request missing", 0, "x\n", "", [][]byte{a}, "requests 1/2"},
		{"negative: stdout differs", 0, "y\n", "", [][]byte{a, b}, "stdout"},
		{"boundary: no requests on either side", 0, "x\n", "", nil, "requests 0/2"},
		{"corner: goip's prefix is not a difference", 0, "x\n", "goip: w\n", [][]byte{a, b}, "stderr"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got := wsRouteGetOutcome(tc.rc, tc.stdout, tc.stderr, tc.sent, [][]byte{a, b}, 0, "x\n", "")
			if got != tc.expected {
				t.Errorf("got %q, expected %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: a prefixed stderr equal to ip's once stripped is the same", func(t *testing.T) {
		if got := wsRouteGetOutcome(0, "", "goip: w\n", nil, nil, 0, "", "w\n"); got != "same" {
			t.Errorf("got %q, expected same", got)
		}
	})
}

// TestWsRouteGet replays the route get rows and holds the ones that are not
// the same to testdata/ws-routeget.txt.
func TestWsRouteGet(t *testing.T) {
	useLLMap720(t)
	var head, report []string
	for _, sp := range wsRouteGetSpaces {
		dirSp := filepath.Join(sp.root, sp.space)
		ents, err := os.ReadDir(dirSp)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		same, differ := 0, 0
		for _, e := range ents {
			dir := filepath.Join(dirSp, e.Name())
			var row wsRowFile
			if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
				t.Fatal(err)
			}
			o, args, ok := wsRouteGetArgs(row.Cmd)
			if !ok {
				continue
			}
			pcap := filepath.Join(dir, "ip.pcap")
			src := routeGetReplay{newStatsReplay(t, pcap)}
			rc, stdout, stderr := wsRouteGetRun(src, o, args)
			outcome := wsRouteGetOutcome(rc, stdout, stderr, src.sent, captureRequests(t, pcap),
				row.Result.RC, mustReadFile(t, filepath.Join(dir, "ip.out")), mustReadFile(t, filepath.Join(dir, "ip.err")))
			if outcome == "same" {
				same++
				continue
			}
			differ++
			report = append(report, fmt.Sprintf("%s/%s %s | %s", sp.space, e.Name(), outcome, row.Cmd))
		}
		head = append(head, fmt.Sprintf("# %s: %d same, %d differ", sp.space, same, differ))
	}
	got := strings.Join(append(head, report...), "\n") + "\n"
	const golden = "testdata/ws-routeget.txt"
	if *updateWsRouteGet {
		if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run with -update-ws-routeget to write it)", err)
	}
	for _, l := range wsO5GoldenDiff(string(want), got) {
		t.Error(l)
	}
}

// TestWsRouteGetIsStrict is the oracle's own check: the replay answers only
// ip's bytes, so a get that differs from ip's in one value is no reply and
// the row is not the same.
func TestWsRouteGetIsStrict(t *testing.T) {
	useLLMap720(t)
	tests := []struct {
		description string
		row         string
		cmd         string
		expected    string
	}{
		{"positive: ip's own command is the same", "routeget4/ec-002",
			"ip -4 route get 198.51.100.7 from 192.0.2.10 oif d0 mark 0x10 uid 1000 ipproto tcp sport 1234 tos 0x10 fibmatch",
			"same"},
		{"negative: another tos", "routeget4/ec-002",
			"ip -4 route get 198.51.100.7 from 192.0.2.10 oif d0 mark 0x10 uid 1000 ipproto tcp sport 1234 tos 0x14 fibmatch",
			"differs"},
		{"negative: another sport", "routeget4/ec-002",
			"ip -4 route get 198.51.100.7 from 192.0.2.10 oif d0 mark 0x10 uid 1000 ipproto tcp sport 1235 tos 0x10 fibmatch",
			"differs"},
		{"negative: another flow label", "routeget6/ec-002",
			"ip -6 route get 2001:db8:9::7 from 2001:db8:1::10 oif d0 mark 0x10 uid 1000 ipproto tcp sport 1234 flowlabel 0x12346 fibmatch",
			"differs"},
		{"corner: the same words in another order send other bytes", "routeget4/ec-002",
			"ip -4 route get 198.51.100.7 from 192.0.2.10 oif d0 mark 0x10 uid 1000 sport 1234 ipproto tcp tos 0x10 fibmatch",
			"differs"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			dir := filepath.Join(wsCorpusDir, tc.row)
			var row wsRowFile
			if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
				t.Fatal(err)
			}
			o, args, ok := wsRouteGetArgs(tc.cmd)
			if !ok {
				t.Fatalf("%q: not a route get", tc.cmd)
			}
			pcap := filepath.Join(dir, "ip.pcap")
			src := routeGetReplay{newStatsReplay(t, pcap)}
			rc, stdout, stderr := wsRouteGetRun(src, o, args)
			got := wsRouteGetOutcome(rc, stdout, stderr, src.sent, captureRequests(t, pcap),
				row.Result.RC, mustReadFile(t, filepath.Join(dir, "ip.out")), mustReadFile(t, filepath.Join(dir, "ip.err")))
			if (got == "same") != (tc.expected == "same") {
				t.Errorf("outcome %q, expected %q", got, tc.expected)
			}
		})
	}
}
