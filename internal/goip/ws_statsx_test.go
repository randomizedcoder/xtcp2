//go:build goip_write

package goip

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The W19 rows (tools/nlcapgen matrix_statsx.go), `-s -s` and what flush
// prints under it, each run through goip over its own capture.

// statsxWriteTypes are the writes of the xfrm rows.
var statsxWriteTypes = map[uint16]bool{
	xtcpnl.XfrmMsgDelSA: true, xtcpnl.XfrmMsgDelPolicy: true,
	xtcpnl.XfrmMsgFlushSA: true, xtcpnl.XfrmMsgFlushPolicy: true,
}

// statsxHex is msgs in hex, sorted, each once.
func statsxHex(msgs [][]byte) []string {
	out := make([]string, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, hex.EncodeToString(m))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// statsxGenlDels is ip's tcp_metrics deletes in a capture. A flush asks for no
// ack, so wsObjIPGenlWrites does not see them.
func statsxGenlDels(t *testing.T, pcap string) [][]byte {
	t.Helper()
	capt, err := nlparity.ParseCaptureFile(pcap, unix.NETLINK_GENERIC)
	if err != nil {
		t.Fatal(err)
	}
	var dels [][]byte
	for _, m := range capt.Requests() {
		if m.Hdr.Type != unix.GENL_ID_CTRL && len(m.Body) > 0 && m.Body[0] == xtcpnl.TCPMetricsCmdDel {
			dels = append(dels, canonMsg(m))
		}
	}
	return dels
}

// TestWsStatsx holds goip to ip's stdout, stderr, exit code and requests on
// every statsx row. A flush's deletes are what goip writes, compared as sets.
//
// go test -tags goip_write ./internal/goip/ -run TestWsStatsx
func TestWsStatsx(t *testing.T) {
	useLLMap720(t)
	useQlen720(t)
	root := filepath.Join(wsCorpusDir731, "statsx")
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 58 {
		t.Errorf("%d rows, want 58", len(ents))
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
			t.Logf("%s; expected: ip's requests and output, rc %d", row.Desc, row.Result.RC)
			pcap := filepath.Join(dir, "ip.pcap")
			var rc int
			var stdout, stderr string
			if row.Proto == "" {
				out := filepath.Join(t.TempDir(), "write.bin")
				t.Setenv(writeOutEnvCst, out)
				// The VM gives a row with nothing to write no file.
				if strings.HasSuffix(e.Name(), "-none") {
					unsetWriteOut(t)
				}
				src := newSelxReplay(t, pcap)
				rc, stdout, stderr = selxRun(t, src, row.Cmd)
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
				selxCompareRequests(t, src.capt, sent, strings.Contains(row.Cmd+" ", " flush "))
			} else {
				r := wsObjReplay(t, pcap, row.Cmd, 0)
				rc, stdout, stderr = r.rc, r.stdout, r.stderr
				var ip [][]byte
				if row.Proto == "xfrm" {
					ip, _ = wsObjIPWrites(t, pcap, statsxWriteTypes, unix.NETLINK_XFRM)
				} else {
					ip = statsxGenlDels(t, pcap)
				}
				if got, want := statsxHex(r.writes), statsxHex(ip); !slices.Equal(got, want) {
					t.Errorf("writes\n got %q\nwant %q", got, want)
				}
			}
			if rc != row.Result.RC {
				t.Errorf("rc %d, want ip's %d; stderr %q", rc, row.Result.RC, stderr)
			}
			if got, want := selxLines(row.Cmd, stdout), selxLines(row.Cmd, mustReadFile(t, filepath.Join(dir, "ip.out"))); !slices.Equal(got, want) {
				t.Errorf("stdout\n got %q\nwant %q", got, want)
			}
			want := strings.TrimSuffix(strings.TrimSpace(mustReadFile(t, filepath.Join(dir, "ip.err"))), ".")
			// goip prints a dump's errno, not the kernel's text for it.
			if first, rest, ok := strings.Cut(want, "\n"); ok && strings.HasPrefix(first, "Error: ") {
				want = rest
			}
			if !strings.Contains(stderr, want) || want == "" && stderr != "" {
				t.Errorf("stderr = %q, want ip's %q in it", stderr, want)
			}
		})
	}
}
