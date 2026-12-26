package xtcpnl

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The statsx rows' oracle (workbench breadth W19, tools/nlcapgen/matrix_statsx.go):
// a second -s is a printing option, except for nexthop, whose NHA_OP_FLAGS it
// widens, and every reply decodes.
func TestWsStatsxCorpus(t *testing.T) {
	const (
		statsMask = "getlink* f17 29=01000000"
		groups    = "getnexthop* f0 9= 14="
		all       = "getnexthop* f0 14="
		del       = "delnexthop f0 1="
	)
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
	}{
		{"positive: -s -s link is -s link's dump", "link", statsMask},
		{"boundary: so is -s -s -s", "link-three", "getlink f0 29=09010000 3=643300 | getlink f17 3=643300 29=01000000"},
		{"corner: -br too", "link-br", "getlink f0 29=09010000 3=643300 | getlink f17 3=643300 29=01000000"},
		{"positive: -s nexthop flush asks for the group's packets", "nh-flush-1", groups + "01000000 | " + del + "0a000000 | " +
			all + "01000000 | " + del + "01000000 | " + del + "02000000"},
		{"positive: -s -s asks for the hardware's too", "nh-flush", groups + "03000000 | " + del + "0a000000 | " +
			all + "03000000 | " + del + "01000000 | " + del + "02000000"},
		{"negative: flush id sends no dump, so no flags", "nh-flush-id", del + "02000000"},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "statsx")
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var reqs []string
			for _, m := range pcapNlMsgs(t, filepath.Join(root, tc.row, "ip.pcap")) {
				if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
					continue
				}
				s, err := selxRequest(m)
				if err != nil {
					t.Fatal(err)
				}
				reqs = append(reqs, s)
			}
			if got := strings.Join(reqs, " | "); got != tc.expected {
				t.Errorf("requests\n got %q\nwant %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: every link, neighbor, route and nexthop reply decodes", func(t *testing.T) {
		pcaps, err := filepath.Glob(filepath.Join(root, "*", "ip.pcap"))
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
		if len(pcaps) != 58 || n < 200 {
			t.Errorf("%d captures, %d replies; want 58 and 200 or more", len(pcaps), n)
		}
	})
}
