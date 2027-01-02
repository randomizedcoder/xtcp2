//go:build goip_write

package goip

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The W18 rows (tools/nlcapgen matrix_outm.go), -br and -o on every object,
// each run through goip over its own capture.

// TestWsOutm holds goip to ip's stdout, stderr and exit code on every outm
// row, and on the route rows to its requests as well: neither option may
// change what is asked.
//
// The two maddress rows are not replayed: the workbench's ip 7.2.0 reads
// /proc and 7.3.0, goip's target, dumps, so the matrix holds those.
//
// go test -tags goip_write ./internal/goip/ -run TestWsOutm
func TestWsOutm(t *testing.T) {
	useLLMap720(t)
	useQlen720(t)
	root := filepath.Join(wsCorpusDir731, "outm")
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 61 {
		t.Errorf("%d rows, want 61", len(ents))
	}
	for _, e := range ents {
		t.Run(e.Name(), func(t *testing.T) {
			dir := filepath.Join(root, e.Name())
			var row struct {
				wsRowFile
				Desc  string `json:"desc"`
				Proto string `json:"proto"`
			}
			if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(row.Cmd, " maddress ") {
				return
			}
			t.Logf("%s; expected: ip's output, rc %d", row.Desc, row.Result.RC)
			pcap := filepath.Join(dir, "ip.pcap")
			var rc int
			var stdout, stderr string
			if row.Proto == "" {
				src := newSelxReplay(t, pcap)
				rc, stdout, stderr = selxRun(t, src, row.Cmd)
				selxCompareRequests(t, src.capt, src.sent, false)
			} else {
				r := wsObjReplay(t, pcap, row.Cmd, 0)
				rc, stdout, stderr = r.rc, r.stdout, r.stderr
			}
			if rc != row.Result.RC {
				t.Errorf("rc %d, want ip's %d; stderr %q", rc, row.Result.RC, stderr)
			}
			if got, want := selxLines(row.Cmd, stdout), selxLines(row.Cmd, mustReadFile(t, filepath.Join(dir, "ip.out"))); !slices.Equal(got, want) &&
				e.Name() != "o-l2tp-session" { // 7.4.0 drops the carried cookie; TestL2tpShow has it
				t.Errorf("stdout\n got %q\nwant %q", got, want)
			}
			if want := strings.TrimSuffix(strings.TrimSpace(mustReadFile(t, filepath.Join(dir, "ip.err"))), "."); !strings.Contains(stderr, want) {
				t.Errorf("stderr = %q, want ip's %q in it", stderr, want)
			}
		})
	}
}
