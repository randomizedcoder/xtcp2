package xtcpnl

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The batx rows' oracle (workbench breadth W21, tools/nlcapgen/matrix_batx.go):
// which requests a batch's lines send, what a line leaves in the next one's,
// and every reply decodes.
func TestWsBatxCorpus(t *testing.T) {
	// d0 is ifindex 4 and red 3. byIndex is a name lookup by ifindex, d0 one by
	// name.
	const (
		byIndex = "getlink f0 29=09010000"
		d0      = "getlink f0 29=09010000 3=643000"
	)
	requests := func(t *testing.T, row string) []string {
		t.Helper()
		var reqs []string
		for _, m := range pcapNlMsgs(t, filepath.Join("testdata", "7_3_1", "ws-ip730", "batx", row, "ip.pcap")) {
			if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
				continue
			}
			s, err := selxRequest(m)
			if err != nil {
				t.Fatal(err)
			}
			reqs = append(reqs, s)
		}
		return reqs
	}
	tests := []struct {
		description string
		row         string
		expected    string
	}{
		{"positive: the link map is dumped once for two objects", "route-names", "getroute* f2 15=fe000000 | " + byIndex + " | " + byIndex +
			" | getroute* f2 15=0a000000 | " + byIndex + " | getlink* f0 29=09010000 | getneigh* f0"},
		{"positive: -force goes on after a failure", "fail-force", "getlink f0 29=09010000 3=6e6f7375636800 | " + d0 + " | getlink f17 3=643000 29=09000000"},
		{"negative: an exit() sends no more", "exit", ""},
		{"negative: id does not stay in a plain show", "nh-id", "getnexthop f0 1=01000000 14=00000000 | " + byIndex + " | getnexthop* f0 | " + byIndex + " | " + byIndex},
		{"boundary: an empty file sends nothing", "empty", ""},
		{"corner: dev stays in the next line's dump (BT2)", "nh-dev", d0 + " | getnexthop* f0 5=04000000 | getnexthop* f0 5=04000000"},
		{"corner: vrf too", "nh-vrf", "getlink f0 3=72656400 | getlink f0 29=09010000 3=72656400 | getnexthop* f0 10=03000000 | " + byIndex + " | getnexthop* f0 10=03000000"},
		{"corner: fdb too", "nh-fdb", "getnexthop* f0 11= | " + byIndex + " | " + byIndex + " | " + byIndex + " | getnexthop* f0 11="},
		{"corner: groups joins the next line's dev", "nh-groups", "getnexthop* f0 9= | " + d0 + " | getnexthop* f0 5=04000000 9="},
		{"corner: and goes into a bucket dump, which refuses it", "nh-bucket-groups", "getnexthop* f0 9= | getbucket* f0 9="},
		{"corner: proto is ip's own filter, so no request shows it", "nh-proto", "getnexthop* f0 | " + byIndex + " | getnexthop* f0"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := strings.Join(requests(t, tc.row), " | "); got != tc.expected {
				t.Errorf("requests\n got %q\nwant %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: every reply decodes", func(t *testing.T) {
		pcaps, err := filepath.Glob(filepath.Join("testdata", "7_3_1", "ws-ip730", "batx", "*", "ip.pcap"))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range pcaps {
			for _, m := range pcapNlMsgs(t, p) {
				if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST != 0 {
					continue
				}
				known, derr := selxDecode(m.h.Type, m.body)
				if derr != nil {
					t.Errorf("%s: type %d: %v", p, m.h.Type, derr)
				}
				if known {
					n++
				}
			}
		}
		if len(pcaps) != 36 || n < 100 {
			t.Errorf("%d captures, %d replies; want 36 and 100 or more", len(pcaps), n)
		}
	})
}
