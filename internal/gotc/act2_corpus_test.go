//go:build gotc_write

package gotc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tcact2writeDir is increment 23's capture space (23C).
const tcact2writeDir = "../../pkg/xtcpnl/testdata/7_3_1/ws/tcact2write"

// TestGotcAct2Corpus replays every tcact2write row as TestGotcCorpus does
// and holds gotc's stdout, stderr, exit code and requests to tc's. While
// 23W ports its kinds one at a time, a row gotc still refuses by name for
// a kind not yet ported is skipped; every other row is held exactly.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcAct2Corpus
func TestGotcAct2Corpus(t *testing.T) {
	base, err := filepath.Abs(tcact2writeDir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	pschedContent = readFile(t, pschedRow)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(base, e.Name())
		c := readCmdJSON(t, dir)
		t.Run(e.Name(), func(t *testing.T) {
			got, want := corpusRow(t, dir, c)
			if why, ok := act2Refused[e.Name()]; ok {
				if got.rc != 255 || !strings.Contains(got.stderr, why) {
					t.Fatalf("%s: want gotc's refusal %q, got %#v", c.Cmd, why, got)
				}
				return
			}
			if got.rc == 255 && act2Unported(got.stderr) {
				t.Skipf("kind not ported yet: %s", strings.TrimSpace(got.stderr))
			}
			if got != want {
				t.Fatalf("%s\n got  %#v\n want %#v", c.Cmd, got, want)
			}
		})
	}
}

// act2Refused are the rows gotc refuses by name, each with its message:
// tc reaches bpf(2), libbpf or the ELF loader (eBPF), which gotc never
// does, in the action (W314's mode words) and the filter.
var act2Refused = map[string]string{
	"ng-139": "eBPF program via bpf(2)", "ng-140": "eBPF program via bpf(2)",
	"ng-141": "eBPF program via bpf(2)", "ng-142": "eBPF program via bpf(2)",
	"ng-143": "eBPF program via bpf(2)", "ng-144": "eBPF program via bpf(2)",
	"ng-153": "eBPF program via bpf(2)", "ng-154": "eBPF program via bpf(2)",
}

// act2Unported is gotc's refusal by name of a kind increment 23 ports.
func act2Unported(stderr string) bool {
	if !strings.Contains(stderr, "not implemented: tc ") {
		return false
	}
	for _, k := range []string{"pedit", "tunnel_key", "ife", "ct", "gate"} {
		if strings.Contains(stderr, "action kind "+k+"\n") || strings.Contains(stderr, "filter write of kind "+k+"\n") {
			return true
		}
	}
	return false
}
