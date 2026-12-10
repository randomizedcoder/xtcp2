package goip

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The RTM_GETNEIGHTBL dumps. Each pcap holds the ll_init_map link dump ahead of
// the table dump (do_ipntable runs ll_init_map first), so a single GOIP_REPLAY
// serves both: NeighTableLinks reads the RTM_NEWLINK replies to fill the index
// cache, NeighTables reads the RTM_NEWNEIGHTBL replies. The `_s` pcaps back the
// `-s` goldens; their reply bytes match the plain form (the kernel always sends
// config/stats), but they are paired with their own sidecars captured at the
// same instant - the config timestamps are wall-clock.
const (
	ntableDumpPcap        = "../../pkg/xtcpnl/testdata/7_1_4/dumps/netlink_route_getneightbl.pcap"
	ntableDumpPcapMesh    = "../../pkg/xtcpnl/testdata/7_1_4/dumps/mesh/netlink_route_getneightbl.pcap"
	ntableDumpPcapTunnel  = "../../pkg/xtcpnl/testdata/7_1_4/dumps/tunnel/netlink_route_getneightbl.pcap"
	ntableDumpPcapS       = "../../pkg/xtcpnl/testdata/7_1_4/dumps/netlink_route_getneightbl_s.pcap"
	ntableDumpPcapSMesh   = "../../pkg/xtcpnl/testdata/7_1_4/dumps/mesh/netlink_route_getneightbl_s.pcap"
	ntableDumpPcapSTunnel = "../../pkg/xtcpnl/testdata/7_1_4/dumps/tunnel/netlink_route_getneightbl_s.pcap"

	ntableSidecarDir = "../../pkg/xtcpnl/testdata/7_1_4/dumps/"
)

// The capture instants, recovered once from each committed `_s` pcap and its
// golden: now = golden_last_flush + ndtc_last_flush/1000, in UTC (the capture
// VM's zone). Injected via GOIP_NOW so `-s` replays reproduce the two wall-clock
// config dates byte-for-byte. The three topologies were captured seconds apart,
// so each carries its own instant.
const (
	ntableNowBase   = "2026-10-09T16:01:41Z"
	ntableNowMesh   = "2026-10-09T16:02:32Z"
	ntableNowTunnel = "2026-10-09T16:03:26Z"
)

// TestNeighTblShowMatchesCapturedSidecars replays the committed RTM_GETNEIGHTBL
// dumps and compares goip's output with the `ip ntable show` sidecars.
//
// Text rows are BYTE exact: the kernel dumps the table list in a stable order
// and ipntable does no sorting. The `-s` rows set GOIP_NOW to the capture
// instant so the config last_flush/last_rand dates reproduce exactly; every
// other `-s` field is a pure function of the bytes. The JSON row compares
// structurally against the `-j -p` sidecar.
//
// go test ./internal/goip/ -run TestNeighTblShowMatchesCapturedSidecars
func TestNeighTblShowMatchesCapturedSidecars(t *testing.T) {
	tests := []struct {
		description    string
		args           []string
		pcap           string
		sidecar        string
		now            string
		jsonEquivalent bool
	}{
		{
			description: "positive: the full table list renders byte-for-byte",
			args:        []string{"ntable", "show"},
			pcap:        ntableDumpPcap,
			sidecar:     "ip_ntable",
		},
		{
			description:    "positive: the JSON form equals the -j -p sidecar structurally",
			args:           []string{"-j", "ntable", "show"},
			pcap:           ntableDumpPcap,
			sidecar:        "ip_ntable_json",
			jsonEquivalent: true,
		},
		{
			description: "positive: `-s` adds the config and stats blocks, timestamps reproduced via GOIP_NOW",
			args:        []string{"-s", "ntable", "show"},
			pcap:        ntableDumpPcapS,
			sidecar:     "ip_ntable_s",
			now:         ntableNowBase,
		},
		{
			description: "corner: the verb abbreviation `lst` resolves to the listing",
			args:        []string{"ntable", "lst"},
			pcap:        ntableDumpPcap,
			sidecar:     "ip_ntable",
		},
		{
			description: "corner: a bare `ntable` is a listing, taking the no-verb path",
			args:        []string{"ntable"},
			pcap:        ntableDumpPcap,
			sidecar:     "ip_ntable",
		},
		{
			description: "corner: the `ntbl` object alias resolves identically",
			args:        []string{"ntbl", "show"},
			pcap:        ntableDumpPcap,
			sidecar:     "ip_ntable",
		},
		{
			description: "corner: the mesh namespace, an independently captured topology",
			args:        []string{"ntable", "show"},
			pcap:        ntableDumpPcapMesh,
			sidecar:     "mesh/ip_ntable",
		},
		{
			description: "corner: the mesh namespace under `-s`",
			args:        []string{"-s", "ntable", "show"},
			pcap:        ntableDumpPcapSMesh,
			sidecar:     "mesh/ip_ntable_s",
			now:         ntableNowMesh,
		},
		{
			description: "corner: the tunnel namespace, more devices than the base",
			args:        []string{"ntable", "show"},
			pcap:        ntableDumpPcapTunnel,
			sidecar:     "tunnel/ip_ntable",
		},
		{
			description: "corner: the tunnel namespace under `-s`",
			args:        []string{"-s", "ntable", "show"},
			pcap:        ntableDumpPcapSTunnel,
			sidecar:     "tunnel/ip_ntable_s",
			now:         ntableNowTunnel,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			want, err := os.ReadFile(ntableSidecarDir + tc.sidecar)
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv("GOIP_REPLAY", tc.pcap)
			if tc.now != "" {
				t.Setenv("GOIP_NOW", tc.now)
			}
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, &stdout, &stderr); code != ExitOK {
				t.Fatalf("Run(%q) = %d, stderr=%s", tc.args, code, stderr.String())
			}
			if tc.jsonEquivalent {
				assertJSONEntriesEqual(t, stdout.Bytes(), want, false)
				return
			}
			if !bytes.Equal(stdout.Bytes(), want) {
				t.Fatalf("output mismatch\n got: %q\nwant: %q", stdout.Bytes(), want)
			}
		})
	}
}

// TestNeighTblSidecarsAreDistinct keeps the comparison helper honest. Unlike the
// addrlabel table, the neighbor tables are NOT identical across topologies: the
// device-specific parameter sets differ by interface set (the tunnel namespace
// has a gre device the base does not), and the reachable_time values are
// per-table randomized. So the measured assertion here is non-identity, plus the
// one text/JSON negative every object carries.
//
// go test ./internal/goip/ -run TestNeighTblSidecarsAreDistinct
func TestNeighTblSidecarsAreDistinct(t *testing.T) {
	tests := []struct {
		description string
		a, b        string
		wantEqual   bool
	}{
		{
			description: "corner: the base and tunnel tables differ, the tunnel having an extra device",
			a:           "ip_ntable", b: "tunnel/ip_ntable", wantEqual: false,
		},
		{
			description: "negative: the text and JSON forms of the same table differ",
			a:           "ip_ntable", b: "ip_ntable_json", wantEqual: false,
		},
		{
			description: "negative: the plain and `-s` forms differ, `-s` adding config and stats",
			a:           "ip_ntable", b: "ip_ntable_s", wantEqual: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			a, err := os.ReadFile(ntableSidecarDir + tt.a)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(ntableSidecarDir + tt.b)
			if err != nil {
				t.Fatal(err)
			}
			if got := bytes.Equal(a, b); got != tt.wantEqual {
				t.Errorf("bytes.Equal(%s, %s) = %v, want %v", tt.a, tt.b, got, tt.wantEqual)
			}
		})
	}
}

// TestRunNTableArgs covers the CLI surface: the verbs runNTable accepts and the
// selectors it refuses. Refusing dev/name matters for the ntable reason -
// ipntable applies them client-side over an unfiltered dump, so a selector goip
// accepted would narrow nothing while claiming to.
//
// go test ./internal/goip/ -run TestRunNTableArgs
func TestRunNTableArgs(t *testing.T) {
	const firstLine = "inet arp_cache \n"

	tests := []struct {
		description      string
		args             []string
		wantCode         int
		wantStdoutPrefix string
		wantStderrSubstr string
	}{
		{
			description:      "positive: `ntable show` renders the first table",
			args:             []string{"ntable", "show"},
			wantCode:         ExitOK,
			wantStdoutPrefix: firstLine,
		},
		{
			description:      "positive: `ntable list` is a synonym",
			args:             []string{"ntable", "list"},
			wantCode:         ExitOK,
			wantStdoutPrefix: firstLine,
		},
		{
			description:      "positive: `ntable lst` is the third synonym",
			args:             []string{"ntable", "lst"},
			wantCode:         ExitOK,
			wantStdoutPrefix: firstLine,
		},
		{
			description:      "positive: a bare `ntable` lists, taking the no-verb path",
			args:             []string{"ntable"},
			wantCode:         ExitOK,
			wantStdoutPrefix: firstLine,
		},
		{
			description:      "positive: the `ntbl` object alias lists too",
			args:             []string{"ntbl"},
			wantCode:         ExitOK,
			wantStdoutPrefix: firstLine,
		},
		{
			// "s" is a prefix of show alone (list/lst need "l"), so it resolves.
			description:      "boundary: `ntable s` abbreviates show",
			args:             []string{"ntable", "s"},
			wantCode:         ExitOK,
			wantStdoutPrefix: firstLine,
		},
		{
			description:      "boundary: `ntable ls` abbreviates lst and not list",
			args:             []string{"ntable", "ls"},
			wantCode:         ExitOK,
			wantStdoutPrefix: firstLine,
		},
		{
			description:      "negative: `change` with no arguments is ip's missing-NAME refusal, exit(-1)",
			args:             []string{"ntable", "change"},
			wantCode:         ExitMinusOne,
			wantStderrSubstr: `argument "NAME" is required`,
		},
		{
			description:      "negative: `chg`, change's other spelling, is the same refusal",
			args:             []string{"ntable", "chg"},
			wantCode:         ExitMinusOne,
			wantStderrSubstr: `argument "NAME" is required`,
		},
		{
			description:      "negative: `help` is usage(), exit(-1)",
			args:             []string{"ntable", "help"},
			wantCode:         ExitMinusOne,
			wantStderrSubstr: "Usage: ip ntable show [ dev DEV ] [ name NAME ]",
		},
		{
			// print_ntable drops the other names client-side; arp_cache is
			// the dump's first table, so the output still starts with it.
			description:      "positive: a `name` selector filters the dump",
			args:             []string{"ntable", "show", "name", "arp_cache"},
			wantCode:         ExitOK,
			wantStdoutPrefix: firstLine,
		},
		{
			description:      "negative: an unknown selector is invarg, exit(-1)",
			args:             []string{"ntable", "show", "foo"},
			wantCode:         ExitMinusOne,
			wantStderrSubstr: `argument "foo" is wrong: unknown`,
		},
		{
			description:      "corner: a trailing `dev` is NEXT_ARG's incomplete command, exit(-1)",
			args:             []string{"ntable", "show", "dev"},
			wantCode:         ExitMinusOne,
			wantStderrSubstr: "Command line is not complete",
		},
		{
			description:      "negative: an unknown verb is refused, exit(-1)",
			args:             []string{"ntable", "frobnicate"},
			wantCode:         ExitMinusOne,
			wantStderrSubstr: `Command "frobnicate" is unknown, try "ip ntable help"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			t.Setenv("GOIP_REPLAY", ntableDumpPcap)
			var stdout, stderr bytes.Buffer
			code := Run(tt.args, &stdout, &stderr)
			skipIfNotCompiledText(t, stderr.String())
			if code != tt.wantCode {
				t.Fatalf("Run(%q) = %d, want %d; stderr=%s",
					tt.args, code, tt.wantCode, stderr.String())
			}
			if tt.wantStdoutPrefix != "" && !bytes.HasPrefix(stdout.Bytes(), []byte(tt.wantStdoutPrefix)) {
				t.Errorf("stdout = %q, want it to start with %q", stdout.String(), tt.wantStdoutPrefix)
			}
			if tt.wantStderrSubstr != "" && !bytes.Contains(stderr.Bytes(), []byte(tt.wantStderrSubstr)) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tt.wantStderrSubstr)
			}
		})
	}
}

// TestNtableShowFilter is ipntable_show's loop and print_ntable's filter
// (ip/ipntable.c:558-578, 650-667) over hand-built tables: a table's own
// set (no NDTPA_IFINDEX), a device's set, and a message with no NDTA_PARMS.
//
// go test ./internal/goip/ -run TestNtableShowFilter
func TestNtableShowFilter(t *testing.T) {
	own := xtcpnl.NeighTblInfo{Name: "arp_cache", HasName: true, HasParms: true}
	d0 := xtcpnl.NeighTblInfo{Name: "arp_cache", HasName: true, HasParms: true,
		Parms: xtcpnl.NeighTblParms{Ifindex: 3, HasIfindex: true}}
	bare := xtcpnl.NeighTblInfo{Name: "ndisc_cache", HasName: true}
	index := func(name string) (int32, error) {
		if name == "d0" {
			return 3, nil
		}
		return 0, nil
	}
	keeps := func(f ntableFilter) string {
		var b strings.Builder
		for _, ti := range []xtcpnl.NeighTblInfo{own, d0, bare} {
			if f.keeps(&ti) {
				b.WriteByte('y')
			} else {
				b.WriteByte('n')
			}
		}
		return b.String()
	}
	tests := []struct {
		description string
		args        string
		expected    string // own, d0, bare kept; or the refusal's exit
	}{
		{"positive: no selector keeps every table", "", "yyy"},
		{"positive: dev d0 keeps d0's set and the message without parms", "dev d0", "nyy"},
		{"positive: name arp_cache keeps both arp_cache sets", "name arp_cache", "yyn"},
		{"boundary: dev none keeps the tables' own sets only", "dev none", "yny"},
		{"corner: name and dev together intersect", "name arp_cache dev d0", "nyn"},
		{"corner: a repeated name overwrites, the last one filters", "name arp_cache name ndisc_cache", "nny"},
		{"negative: a dev the cache and the get do not know is invarg", "dev nosuch", "rc 255"},
		{"negative: an unknown word is invarg", "foo", "rc 255"},
		{"boundary: a trailing name is incomplete", "name", "rc 255"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			f, err := parseNTableShowArgs(strings.Fields(tc.args), index)
			got := ""
			if err != nil {
				got = fmt.Sprintf("rc %d", exitCodeOf(err))
			} else {
				got = keeps(f)
			}
			if got != tc.expected {
				t.Errorf("got %q, want %q (err %v)", got, tc.expected, err)
			}
		})
	}
}

// TestNtableJSONTimes pins print_ndtconfig's two dates under -j -s
// (ip/ipntable.c:310-354): ntable_strtime_delta prints "(error)" for a zero
// age and otherwise now minus the age's whole seconds. now is the ws
// ntable/show-json-stats capture's instant.
//
// go test ./internal/goip/ -run TestNtableJSONTimes
func TestNtableJSONTimes(t *testing.T) {
	now := time.Date(2026, 12, 10, 6, 25, 20, 0, time.UTC)
	tests := []struct {
		description string
		flush, rand uint32 // ndtc_last_flush, ndtc_last_rand, msec ago
		expected    string
	}{
		{"positive: a fixed age of 17 s and one of 40 days", 17000, 40 * 86400 * 1000,
			`"last_flush":"2026-12-10 06:25:03","last_rand":"2026-10-31 06:25:20"`},
		{"negative: a zero age is ntable_strtime_delta's (error)", 0, 1000,
			`"last_flush":"(error)","last_rand":"2026-12-10 06:25:19"`},
		{"boundary: 999 ms truncates to 0 s, now itself, not (error)", 999, 0,
			`"last_flush":"2026-12-10 06:25:20","last_rand":"(error)"`},
		{"corner: the largest age, 4294967295 ms, goes back 49 days 17 h", 0xffffffff, 1,
			`"last_flush":"2026-10-21 13:22:33","last_rand":"2026-12-10 06:25:20"`},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			ti := xtcpnl.NeighTblInfo{Family: unix.AF_INET, Name: "arp_cache", HasName: true, HasConfig: true,
				Config: xtcpnl.NdtConfig{LastFlush: tc.flush, LastRand: tc.rand}}
			b, err := json.Marshal(render.NeighTblViewOf(ti, &LLTab{}, true, now))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), tc.expected) {
				t.Errorf("got %s, want it to contain %s", b, tc.expected)
			}
		})
	}
}
