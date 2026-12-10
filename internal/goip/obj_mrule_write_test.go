//go:build goip_write

package goip

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// TestRunMruleWrites replays W2's mrule rows (pkg/xtcpnl/testdata/7_3_1/ws/
// mrule) through Run: do_multirule hands iprule_modify and the flush the
// multicast family, so goip writes ip's requests byte for byte (seq and pid
// zeroed) and exits as ip did. A write the kernel refused (dup-tos,
// err-del-missing) exits 0 here: goip writes to GOIP_WRITE_OUT and never
// sees the refusal. A refusal before any write exits ip's status and
// carries ip's message; goip's stderr adds its "goip: " prefix and an error
// class, and drops the trailing period, as every goip error does, so the
// row checks ip's text is inside it.
//
// go test -tags goip_write ./internal/goip/ -run TestRunMruleWrites
func TestRunMruleWrites(t *testing.T) {
	type result struct {
		rc     int
		writes int
	}
	tests := []struct {
		description string
		row         string
		expected    result
	}{
		{"positive: add, family 128 in the header", "add", result{0, 1}},
		{"positive: -6 add is family 129", "add-6", result{0, 1}},
		{"positive: fwmark is sent, the kernel ignores it", "add-fwmark", result{0, 1}},
		{"positive: iif by name, no lookup", "add-iif", result{0, 1}},
		{"positive: del is RTM_DELRULE with no table", "del", result{0, 1}},
		{"positive: flush deletes each rule with a priority", "flush", result{0, 2}},
		{"corner: flush deletes ipmr's default rule too", "flush-default", result{0, 1}},
		{"boundary: pref 0", "pref-0", result{0, 1}},
		{"boundary: pref 4294967295", "pref-max", result{0, 1}},
		{"boundary: table 4294967295 goes in FRA_TABLE", "table-big", result{0, 1}},
		{"corner: tos is sent, the kernel ignores it (MU2)", "tos-ignored", result{0, 1}},
		{"corner: an add the kernel refused is the same write, exit 0", "dup-tos", result{0, 1}},
		{"corner: a del the kernel refused is the same write, exit 0", "err-del-missing", result{0, 1}},
		{"negative: from is get_prefix's ??? refusal, exit 1 (MU1)", "err-from", result{1, 0}},
		{"negative: to is refused the same way (MU1)", "err-to", result{1, 0}},
		{"negative: table foo is invarg, exit 255", "err-table", result{255, 0}},
		{"negative: an unknown word is the type arm's invarg, exit 255", "err-word", result{255, 0}},
		{"negative: help is ip rule's usage, exit 255 (MU3)", "help", result{255, 0}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			dir := filepath.Join(wsCorpusDir731, "mrule", tc.row)
			cmd := wsMruleCmd(t, dir)
			pcap := filepath.Join(dir, "ip.pcap")
			r := wsObjReplay(t, pcap, cmd, 0)
			ipWrites, _ := wsObjIPWrites(t, pcap, map[uint16]bool{unix.RTM_NEWRULE: true, unix.RTM_DELRULE: true}, 0)
			ipRC, err := strconv.Atoi(strings.TrimSpace(mustReadFile(t, filepath.Join(dir, "ip.rc"))))
			if err != nil {
				t.Fatal(err)
			}
			if got := (result{r.rc, len(r.writes)}); got != tc.expected {
				t.Fatalf("got %+v, want %+v; stderr %q", got, tc.expected, r.stderr)
			}
			if !slices.EqualFunc(r.writes, ipWrites, bytes.Equal) {
				t.Errorf("writes differ\ngoip %x\nip   %x", r.writes, ipWrites)
			}
			if r.stdout != "" {
				t.Errorf("stdout %q, want none", r.stdout)
			}
			if len(ipWrites) > 0 {
				// The write rows: ip's status is the kernel's answer.
				return
			}
			if r.rc != ipRC {
				t.Errorf("rc %d, ip %d", r.rc, ipRC)
			}
			ipErr := strings.TrimRight(wsMruleErr(t, dir), ".\n")
			if !strings.Contains(r.stderr, ipErr) {
				t.Errorf("stderr %q does not hold ip's %q", r.stderr, ipErr)
			}
		})
	}
}

// wsMruleCmd is the row's command line.
func wsMruleCmd(t *testing.T, dir string) string {
	t.Helper()
	var row struct {
		Cmd string `json:"cmd"`
	}
	if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
		t.Fatal(err)
	}
	return row.Cmd
}

// wsMruleErr is the row's ip.err, empty when there is none.
func wsMruleErr(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "ip.err"))
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
