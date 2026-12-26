package xtcpnl

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The outm rows' oracle (workbench breadth W18, tools/nlcapgen/matrix_outm.go):
// -br and -o are printing options, so a row's requests are the plain form's,
// and every reply decodes.
func TestWsOutmCorpus(t *testing.T) {
	const (
		links = "getlink* f17 29=09000000"
		names = "getlink f0 29=09010000 " // then the name
	)
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
	}{
		{"positive: -br link is link's dump", "br-link", links},
		{"positive: -o link too", "o-link", links},
		{"positive: -o address dumps the links it does not print", "o-addr-6", "getlink* f10 | other"},
		{"negative: a missing device stops after its get", "br-link-nosuch", names + "3=6e6f7375636800"},
		{"boundary: group is not on the wire", "br-link-none", links},
		{"corner: -br -0 address is -br link's dump", "br-addr-0", links},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "outm")
	requests := func(t *testing.T, row string) string {
		t.Helper()
		var reqs []string
		for _, m := range pcapNlMsgs(t, filepath.Join(root, row, "ip.pcap")) {
			if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
				continue
			}
			s, err := selxRequest(m)
			if err != nil {
				s = "other" // the address dump, which selxHeaders leaves out
			}
			reqs = append(reqs, s)
		}
		return strings.Join(reqs, " | ")
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := requests(t, tc.row); got != tc.expected {
				t.Errorf("requests\n got %q\nwant %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: every link, neighbor, rule, route and nexthop reply decodes", func(t *testing.T) {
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
		if len(pcaps) != 61 || n < 200 {
			t.Errorf("%d captures, %d replies; want 61 and 200 or more", len(pcaps), n)
		}
	})
}
