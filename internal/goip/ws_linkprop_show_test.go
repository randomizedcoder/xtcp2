package goip

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestWsLinkpropShow replays the linkprop family's `ip link show` rows
// (tools/nlcapgen, kernel 7.3.0) through goip, as wsStatsCheck replays the
// stats rows: the exit, stdout, and every request byte for byte. A name
// check_ifname refuses (16 characters or more, or a '/') is asked for as an
// alternative name in both of the command's GETLINKs, ll_link_get's and
// iplink_get's (W10).
//
// go test ./internal/goip/ -run TestWsLinkpropShow
func TestWsLinkpropShow(t *testing.T) {
	useLLMap720(t)
	tests := []struct {
		description string
		row         string
		expected    string // the name the row asks for
	}{
		{"positive: a 127-character altname", "rn1-007", strings.Repeat("b", 127)},
		{"positive: the same with dev", "ec-003", strings.Repeat("b", 127)},
		{"positive: an altname with a '/'", "rn1-008", "a/b"},
		{"positive: the same with dev", "pw-011", "a/b"},
		{"boundary: a 16-character altname is the first past IFNAMSIZ", "pw-009", "alternate-name-0"},
		{"boundary: the same with dev", "rn1-002", "alternate-name-0"},
		{"corner: a short altname goes in IFLA_IFNAME and the kernel finds it there too", "rn1-004", "alt0"},
		{"corner: the same with dev", "pw-008", "alt0"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			dir := filepath.Join(wsCorpusDir, "linkprop", tc.row)
			var row wsRowFile
			if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
				t.Fatal(err)
			}
			if f := strings.Fields(row.Cmd); f[len(f)-1] != tc.expected {
				t.Fatalf("%s: %q does not ask for %q", tc.row, row.Cmd, tc.expected)
			}
			rc, err := strconv.Atoi(strings.TrimSpace(mustReadFile(t, filepath.Join(dir, "ip.rc"))))
			if err != nil {
				t.Fatal(err)
			}
			out, err := os.ReadFile(filepath.Join(dir, "ip.out"))
			if err != nil {
				t.Fatal(err)
			}
			wsStatsCheck(t, wsStatsRow{id: tc.row, cmd: row.Cmd, dir: dir, out: out, rc: rc})
		})
	}
}
