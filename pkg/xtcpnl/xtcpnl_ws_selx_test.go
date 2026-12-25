package xtcpnl

import (
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The selx rows' oracle (workbench breadth W17, tools/nlcapgen/matrix_selx.go):
// which selectors ip puts in a request, and which it keeps for the replies.
// Each pinned row's requests are text, in the order ip sent them, and every
// reply in the family must decode.

// selxHeaders is each request type's name and header size.
var selxHeaders = map[uint16]struct {
	name string
	size int
}{
	unix.RTM_GETLINK:          {"getlink", IfInfomsgSizeCst},
	unix.RTM_GETNEIGH:         {"getneigh", NdMsgSizeCst},
	unix.RTM_DELNEIGH:         {"delneigh", NdMsgSizeCst},
	unix.RTM_GETRULE:          {"getrule", FibRuleHdrSizeCst},
	unix.RTM_DELRULE:          {"delrule", FibRuleHdrSizeCst},
	unix.RTM_GETROUTE:         {"getroute", RtMsgSizeCst},
	unix.RTM_DELROUTE:         {"delroute", RtMsgSizeCst},
	unix.RTM_GETNEXTHOP:       {"getnexthop", NhMsgSizeCst},
	unix.RTM_DELNEXTHOP:       {"delnexthop", NhMsgSizeCst},
	unix.RTM_GETNEXTHOPBUCKET: {"getbucket", NhMsgSizeCst},
}

// selxRequest is a request as "NAME fFAMILY ATTR=HEX...", dumps with a `*`.
func selxRequest(m capturedNlMsg) (string, error) {
	h, ok := selxHeaders[m.h.Type]
	if !ok || len(m.body) < h.size {
		return "", fmt.Errorf("type %d, body %d bytes", m.h.Type, len(m.body))
	}
	s := h.name
	if m.h.Flags&unix.NLM_F_DUMP == unix.NLM_F_DUMP {
		s += "*"
	}
	s += fmt.Sprintf(" f%d", m.body[0])
	err := WalkRTAttrs(m.body[h.size:], func(a uint16, v []byte) {
		s += fmt.Sprintf(" %d=%s", a, hex.EncodeToString(v))
	})
	return s, err
}

// selxDecode parses a reply of a type the family reads.
func selxDecode(typ uint16, body []byte) (known bool, err error) {
	switch typ {
	case unix.RTM_NEWLINK:
		_, err = ParseNewLink(body)
	case unix.RTM_NEWNEIGH:
		_, err = ParseNeigh(body)
	case unix.RTM_NEWRULE:
		_, err = ParseRule(body)
	case unix.RTM_NEWROUTE:
		_, err = ParseNewRoute(body)
	case unix.RTM_NEWNEXTHOP:
		_, err = ParseNewNexthop(body)
	case unix.RTM_NEWNEXTHOPBUCKET:
		_, err = ParseNexthopBucket(body)
	default:
		return false, nil
	}
	return true, err
}

func TestWsSelxCorpus(t *testing.T) {
	// red is ifindex 3 and d0 4. ip looks a name up with an IFLA_EXT_MASK (29)
	// and checks a VRF without one.
	const (
		red      = "getlink f0 29=09010000 3=72656400"
		isVRFred = "getlink f0 3=72656400"
	)
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
	}{
		{"positive: link master is IFLA_MASTER in the dump", "link-master",
			red + " | getlink* f17 29=09000000 10=03000000"},
		{"positive: link vrf resolves, checks, then dumps by master", "link-vrf",
			red + " | getlink f17 3=72656400 | getlink* f17 29=09000000 10=03000000"},
		{"positive: link up is not on the wire", "link-up",
			"getlink* f17 29=09000000"},
		{"positive: neigh master is NDA_MASTER", "neigh-master",
			red + " | getlink* f0 29=09010000 | getneigh* f0 9=03000000"},
		{"positive: route metric is not on the wire", "route-metric",
			"getroute* f2 15=fe000000 | getlink f0 29=09010000"},
		{"positive: route vrf is RTA_TABLE", "route-vrf",
			isVRFred + " | getroute* f2 15=0a000000 | getlink f0 29=09010000"},
		{"positive: nexthop dev is NHA_OIF", "nh-dev",
			"getlink f0 29=09010000 3=643000 | getnexthop* f0 5=04000000"},
		{"positive: bucket show master is NHA_MASTER", "nh-bucket-master",
			red + " | getbucket* f0 10=03000000"},
		{"positive: flush protocol dumps everything and deletes what it keeps", "nh-flush-proto",
			"getnexthop* f0 | delnexthop f0 1=01000000"},
		{"negative: a missing device stops after its get", "route-dev-nosuch",
			"getlink f0 29=09010000 3=6e6f7375636800"},
		{"negative: a VRF check that fails sends no dump", "nh-vrf-notvrf",
			"getlink f0 3=643000"},
		{"negative: a bad protocol sends nothing", "nh-proto-name",
			""},
		{"boundary: nothing matches, so nothing is deleted", "nh-flush-none",
			"getnexthop* f0"},
		{"corner: nomaster is NDA_MASTER with every bit set", "neigh-nomaster",
			"getlink* f0 29=09010000 | getneigh* f0 9=ffffffff"},
		{"corner: rule selectors are never on the wire", "rule-from",
			"getrule* f2"},
		{"corner: fdb is sent, and the kernel ignores it (NH16)", "nh-fdb",
			"getnexthop* f0 11= | getlink f0 29=09010000 | getlink f0 29=09010000 | getlink f0 29=09010000"},
		{"corner: flush id is one delete and no dump", "nh-flush-id",
			"delnexthop f0 1=05000000"},
		{"corner: -6 vrf show has no kind filter (MV5)", "vrf-6",
			"getlink* f10"},
		{"corner: -4 vrf show has none either", "vrf-4",
			"getlink* f2"},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "selx")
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
	t.Run("corner: every reply of every row decodes", func(t *testing.T) {
		pcaps, err := filepath.Glob(filepath.Join(root, "*", "*.pcap"))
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
		if len(pcaps) != 73 || n < 400 {
			t.Errorf("%d captures, %d replies; want 73 and 400 or more", len(pcaps), n)
		}
	})
}
