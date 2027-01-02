//go:build goip_write

package goip

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// TestMacsecExitCodes maps each macsec error to ip's exit status.
//
// go test ./internal/goip/ -run TestMacsecExitCodes
func TestMacsecExitCodes(t *testing.T) {
	tests := []struct {
		description string
		err         error
		expected    int
	}{
		{"positive: usage is exit(-1)", macsecUsage(), ExitMinusOne},
		{"positive: invarg wrapped as usage is 255, not ErrInvalidArgument's 1",
			macsecInvarg(invargErr("expected pn", "x")), ExitMinusOne},
		{"positive: a missing device is -1, exit 1", fmt.Errorf("%w: Device", ErrMacsecRefused), ExitUsage},
		{"positive: a terminated dump is exit(1)", fmt.Errorf("%w: x", ErrMacsecDumpTerminated), ExitUsage},
		{"corner: an unwrapped error is 2", fmt.Errorf("other"), ExitFailure},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := exitCodeOf(tc.err); got != tc.expected {
				t.Errorf("exit %d, want %d", got, tc.expected)
			}
		})
	}
}

// macsecWsDir is the workbench's W3 macsec rows.
var macsecWsDir = filepath.Join(wsCorpusDir731, "macsec")

// The W3 capture predates the 7.4.0 address and replay window checks.
// Reuse its link lookup and check the new diagnostics directly.
func TestMacsecLinkDiagnostics(t *testing.T) {
	useLLMap720(t)
	useQlen720(t)
	pcap := filepath.Join(macsecWsDir, "address-noport", "ip.pcap")
	const missingPort = "Error: argument \"02:00:00:00:00:09\" is wrong: expected port after address\n"
	for _, tc := range []struct {
		description string
		args        string
		exit        int
		expected    string
	}{
		{"address alone", "address 02:00:00:00:00:09", ExitMinusOne, missingPort},
		{"address before another option", "address 02:00:00:00:00:09 encrypt on", ExitMinusOne, missingPort},
		{"zero window without replay", "window 0", ExitUsage,
			"replay window set, but replay protection not enabled. did you mean 'replay on window 0'?\n"},
		{"maximum window without replay", "port 1 window 4294967295", ExitUsage,
			"replay window set, but replay protection not enabled. did you mean 'replay on window 4294967295'?\n"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			r := wsObjReplay(t, pcap, "ip link add link d0 ms0 type macsec "+tc.args, 0)
			if r.rc != tc.exit || r.stderr != tc.expected {
				t.Errorf("exit %d, stderr %q, want %d and %q", r.rc, r.stderr, tc.exit, tc.expected)
			}
			if r.stdout != "" || len(r.writes) != 0 {
				t.Errorf("unexpected stdout %q and %d writes", r.stdout, len(r.writes))
			}
		})
	}
}

// TestMacsecWrite replays W3 rows' commands (tools/nlcapgen matrix_w3.go)
// through Run and holds goip to ip's capture: the exit, ip's stderr line
// within goip's (goip prefixes its own), and the requests written, byte for
// byte with seq and pid zeroed, generic netlink for the SA writes and
// RTM_NEWLINK for the link adds. extra, when set, is a hex run goip's one
// write must hold.
//
// go test -tags goip_write ./internal/goip/ -run TestMacsecWrite
func TestMacsecWrite(t *testing.T) {
	tests := []struct {
		description string
		row         string
		extra       string
		expected    int
	}{
		{description: "positive: add tx sa 0 pn 1 on key 01 KEY, ip's genl request", row: "tx-sa-add", expected: ExitOK},
		{description: "positive: a link add with port 1, IFLA_MACSEC_PORT 1", row: "link-add", extra: "06000200" + "0001",
			expected: ExitOK},
		{description: "positive: a link add by sci, IFLA_MACSEC_SCI in network order", row: "link-add-sci",
			extra: "0c000100" + "0200000000100005", expected: ExitOK},
		{description: "positive: the flags in argv order, then nothing held", row: "link-add-flags", expected: ExitOK},
		{description: "negative: an odd-length key is invarg's, exit 255, nothing written", row: "err-key-odd",
			expected: ExitMinusOne},
		{description: "negative: sa 4 is past get_an's 3, exit 255, nothing written", row: "err-sa-4", expected: ExitMinusOne},
		{description: "negative: end_station with send_sci is check_txsc_flags', exit 1", row: "err-end-station",
			expected: ExitUsage},
		{description: "negative: an unknown cipher is invarg's, exit 255", row: "err-cipher", expected: ExitMinusOne},
		{description: "boundary: sa 3, get_an's last, is accepted", row: "sa-3", expected: ExitOK},
		{description: "boundary: replay on window 2147483648, the window's u32 as written", row: "window-big",
			extra: "08000500" + "00000080", expected: ExitOK},
		{description: "corner: replay off window 32 sends replay 0 and no window", row: "replay-off-window",
			extra: "05000c00" + "00", expected: ExitOK},
	}
	useLLMap720(t)
	useQlen720(t)
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			dir := filepath.Join(macsecWsDir, tc.row)
			pcap := filepath.Join(dir, "ip.pcap")
			cmd := wsCmdOf(t, dir)
			r := wsObjReplay(t, pcap, cmd, 0)
			if r.rc != tc.expected {
				t.Fatalf("%s: rc %d, want %d; stderr %q", cmd, r.rc, tc.expected, r.stderr)
			}
			if ipErr := strings.TrimSpace(wsReadOptional(filepath.Join(dir, "ip.err"))); !strings.Contains(r.stderr, ipErr) {
				t.Errorf("stderr %q lacks ip's %q", r.stderr, ipErr)
			}
			want, _ := wsObjIPWrites(t, pcap, map[uint16]bool{unix.RTM_NEWLINK: true}, 0)
			g, _ := wsObjIPGenlWrites(t, pcap)
			want = append(want, g...)
			if !slices.EqualFunc(r.writes, want, bytes.Equal) {
				t.Fatalf("writes differ:\n got %x\nwant %x", r.writes, want)
			}
			if tc.extra != "" {
				x, err := hex.DecodeString(tc.extra)
				if err != nil {
					t.Fatal(err)
				}
				if len(r.writes) != 1 || !bytes.Contains(r.writes[0], x) {
					t.Errorf("the write lacks %s", tc.extra)
				}
			}
		})
	}
}

// wsCmdOf is a workbench row's command, its cmd.json's cmd.
func wsCmdOf(t *testing.T, dir string) string {
	t.Helper()
	var row struct {
		Cmd string `json:"cmd"`
	}
	if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
		t.Fatal(err)
	}
	return row.Cmd
}

// wsReadOptional is a file's text, "" when it is absent, as a row with no
// stderr has no ip.err.
func wsReadOptional(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
