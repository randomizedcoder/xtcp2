//go:build goip_write

package goip

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// The W20 rows (tools/nlcapgen matrix_numx.go), `-N`, `-p`, `-h` and `-iec`,
// each run through goip over its own capture and compared byte for byte.

// numxRun runs one row's command over its capture.
func numxRun(t *testing.T, dir, cmd, proto string) (rc int, stdout, stderr string) {
	t.Helper()
	pcap := filepath.Join(dir, "ip.pcap")
	if proto != "" {
		r := wsObjReplay(t, pcap, cmd, 0)
		return r.rc, r.stdout, r.stderr
	}
	out := filepath.Join(t.TempDir(), "write.bin")
	t.Setenv(writeOutEnvCst, out)
	src := newSelxReplay(t, pcap)
	rc, stdout, stderr = selxRun(t, src, cmd)
	sent := src.sent
	if b, err := os.ReadFile(out); err == nil {
		msgs, err := nlparity.ParseWriteRequests(b)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range msgs {
			sent = append(sent, capturedRequest(m))
		}
	}
	selxCompareRequests(t, src.capt, sent, strings.Contains(cmd+" ", " flush "))
	return rc, stdout, stderr
}

// TestWsNumx holds goip to ip's stdout to the byte, and to its stderr, exit
// code and requests, on every numx row.
//
// go test -tags goip_write ./internal/goip/ -run TestWsNumx
func TestWsNumx(t *testing.T) {
	useLLMap720(t)
	useQlen720(t)
	root := filepath.Join(wsCorpusDir731, "numx")
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 91 {
		t.Errorf("%d rows, want 91", len(ents))
	}
	for _, e := range ents {
		// 7.2.0 reads procfs for this one; TestFormatCorpus has its layout.
		if e.Name() == "pretty-maddr" {
			continue
		}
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
			t.Logf("%s; expected: ip's requests and output, rc %d", row.Desc, row.Result.RC)
			rc, stdout, stderr := numxRun(t, dir, row.Cmd, row.Proto)
			// goip exits 1 for route's invarg, where ip exits 255.
			if (rc == ExitOK) != (row.Result.RC == 0) {
				t.Errorf("rc %d, want ip's %d; stderr %q", rc, row.Result.RC, stderr)
			}
			want := mustReadFile(t, filepath.Join(dir, "ip.out"))
			if e.Name() == "pretty-mptcp-limits" {
				want = "{\n    \"add_addr_accepted\": 0,\n    \"subflows\": 2\n}\n" // 7.4.0's; 7.2.0 printed text
			}
			if stdout != want {
				t.Errorf("stdout\n got %q\nwant %q", stdout, want)
			}
			want = strings.TrimSuffix(strings.TrimSpace(mustReadFile(t, filepath.Join(dir, "ip.err"))), ".")
			if !strings.Contains(stderr, want) || want == "" && stderr != "" {
				t.Errorf("stderr = %q, want ip's %q in it", stderr, want)
			}
		})
	}
}
