package xtcpnl

import (
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The numx rows' oracle (workbench breadth W20, tools/nlcapgen/matrix_numx.go):
// -N, -p, -h and -iec are printing options, so none reaches a request.
func TestWsNumxCorpus(t *testing.T) {
	root := filepath.Join("testdata", "7_3_1", "ws", "numx")
	tests := []struct {
		description string
		row, other  string // rows that differ in these options alone
		expected    bool   // the same requests
	}{
		{"positive: -h asks for what a plain -s does", "human-link", "human-link-plain", true},
		{"positive: so does -h -iec", "human-link-iec", "human-link-plain", true},
		{"positive: -N and its JSON", "num-route", "num-route-json", true},
		{"positive: the full spelling", "human-word", "human-abbrev", true},
		{"corner: all four, text or JSON", "opt-all", "opt-all-text", true},
		{"boundary: -N and -p on one device", "num-link", "pretty-link-text", true},
		{"negative: -s is no printing option", "human-link-zero", "human-link-nostats", false},
	}
	requests := func(t *testing.T, row string) string {
		t.Helper()
		var reqs []string
		for _, m := range pcapNlMsgs(t, filepath.Join(root, row, "ip.pcap")) {
			if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
				continue
			}
			s, err := selxRequest(m)
			if err != nil {
				t.Fatal(err)
			}
			reqs = append(reqs, s)
		}
		return strings.Join(reqs, " | ")
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			a, b := requests(t, tc.row), requests(t, tc.other)
			if a == "" || (a == b) != tc.expected {
				t.Errorf("same %v, want %v\n%s: %s\n%s: %s", a == b, tc.expected, tc.row, a, tc.other, b)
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
		if len(pcaps) != 91 || n < 300 {
			t.Errorf("%d captures, %d replies; want 91 and 300 or more", len(pcaps), n)
		}
	})
}
