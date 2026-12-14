package xtcpnl

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The routegetx rows' oracle (workbench breadth W10,
// tools/nlcapgen/matrix_routegetx.go). They are named rows with no axes, so
// O3's model does not apply; instead each row's requests, in the order ip
// sent them, are pinned as text, and every route the kernel answered must
// decode. The pins are the capture's side of the W10 leads in
// docs/netlink/upstream/iproute2-route-get.md: connected resending the
// unchanged lookup (L1), the vrf GETLINK before the destination check (L7),
// the last of vrf and oif winning (L6), tos's sign (L9) and the flow label
// sent on IPv4 and past 20 bits (L10).

// wsRoutegetxRequests is msgs' route socket requests as text, in order:
// "link NAME" for a GETLINK by name, "link #NAME" for one by index (named
// from the link replies), and "route FAMILY tos=T ATTR=VALUE..."
// for a GETROUTE, its attributes in the order sent, RTA_OIF given as the
// device the link replies name.
func wsRoutegetxRequests(msgs []capturedNlMsg) ([]string, error) {
	names := map[uint32]string{}
	for _, m := range msgs {
		if m.proto == unix.NETLINK_ROUTE && m.h.Type == unix.RTM_NEWLINK && m.h.Flags&unix.NLM_F_REQUEST == 0 {
			if li, err := ParseNewLink(m.body); err == nil {
				names[uint32(li.Index)] = li.Name
			}
		}
	}
	var out []string
	for _, m := range msgs {
		if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
			continue
		}
		switch m.h.Type {
		case unix.RTM_GETLINK:
			if len(m.body) < unix.SizeofIfInfomsg {
				return nil, fmt.Errorf("GETLINK body %d bytes", len(m.body))
			}
			s := "link"
			if idx := int32(binary.LittleEndian.Uint32(m.body[4:8])); idx != 0 {
				s += " #" + names[uint32(idx)]
			}
			err := WalkRTAttrs(m.body[unix.SizeofIfInfomsg:], func(a uint16, v []byte) {
				switch a {
				case unix.IFLA_IFNAME:
					s += " " + string(bytes.TrimRight(v, "\x00"))
				case unix.IFLA_ALT_IFNAME:
					s += " alt=" + string(bytes.TrimRight(v, "\x00"))
				}
			})
			if err != nil {
				return nil, err
			}
			out = append(out, s)
		case unix.RTM_GETROUTE:
			var rt RtMsg
			if _, err := DeserializeRtMsg(m.body, &rt); err != nil {
				return nil, err
			}
			s := fmt.Sprintf("route %d tos=%#x", rt.Family, rt.Tos)
			err := WalkRTAttrs(m.body[RtMsgSizeCst:], func(a uint16, v []byte) {
				switch {
				case a == unix.RTA_OIF && len(v) == 4:
					s += " oif=" + names[binary.LittleEndian.Uint32(v)]
				case a == unix.RTA_DST:
					s += " dst"
				case a == unix.RTA_SRC:
					s += " src"
				default:
					s += fmt.Sprintf(" %d=%s", a, hex.EncodeToString(v))
				}
			})
			if err != nil {
				return nil, err
			}
			out = append(out, s)
		}
	}
	return out, nil
}

func TestWsRoutegetxCorpus(t *testing.T) {
	// RTA_UID is 25, RTA_IP_PROTO 27, RTA_SPORT 28, RTA_FLOWLABEL 31.
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
	}{
		{"positive: vrf checks red, resolves it, and looks up with oif red", "vrf",
			"link red | link red | route 2 tos=0x0 dst oif=red | link #d1"},
		{"positive: -6 vrf", "vrf-6",
			"link red | link red | route 10 tos=0x0 dst oif=red | link #d1"},
		{"positive: -j vrf sends what vrf sends", "vrf-json",
			"link red | link red | route 2 tos=0x0 dst oif=red | link #d1"},
		{"positive: dsfield CS1 is tos 0x20", "dsfield-name",
			"route 2 tos=0x20 dst | link #d0"},
		{"negative: vrf d0 stops after the check", "vrf-notvrf",
			"link d0"},
		{"negative: vrf nosuch stops after the check (L7)", "vrf-nosuch",
			"link nosuch"},
		{"negative: the vrf GETLINK goes out before the missing destination (L7)", "vrf-nodst",
			"link red"},
		{"negative: an IPv4 flow label is sent (L10)", "fl-v4",
			"route 2 tos=0x0 dst 31=00012345"},
		{"negative: a 21-bit flow label is sent (L10)", "fl-21bit",
			"route 10 tos=0x0 dst 31=00100000"},
		{"negative: tos 0x100 sends nothing", "tos-big",
			""},
		{"boundary: tos 0xff", "tos-ff",
			"route 2 tos=0xff dst | link #d0"},
		{"boundary: sport 0 is sent", "sport-0",
			"route 2 tos=0x0 dst 27=11 28=0000 | link #d0"},
		{"boundary: a 16-character vrf name is IFLA_IFNAME", "vrf-name-16",
			"link abcdefghijklmnop"},
		{"corner: oif after vrf wins, the vrf checked first (L6)", "vrf-then-oif",
			"link red | link d0 | route 2 tos=0x0 dst oif=d0"},
		{"corner: fl is a destination, so nothing is sent (L8)", "fl-abbrev",
			""},
		{"corner: tos -FFFFFFFFFFFFFFFF is tos 1 (L9)", "tos-negative",
			"route 2 tos=0x1 dst | link #d0"},
		{"corner: connected sends the same lookup twice (L1)", "connected",
			"route 2 tos=0x0 dst | link #d0 | route 2 tos=0x0 dst"},
		{"corner: -j connected sends it twice too (L3)", "connected-json",
			"route 2 tos=0x0 dst | link #d0 | route 2 tos=0x0 dst"},
		{"corner: connected with from sends one lookup (L4)", "connected-from",
			"route 2 tos=0x0 dst src | link #d0"},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "routegetx")
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			msgs := pcapNlMsgs(t, filepath.Join(root, tc.row, "ip.pcap"))
			reqs, err := wsRoutegetxRequests(msgs)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(reqs, " | "); got != tc.expected {
				t.Errorf("requests\n got %q\nwant %q", got, tc.expected)
			}
			for _, m := range msgs {
				if m.proto == unix.NETLINK_ROUTE && m.h.Type == unix.RTM_NEWROUTE && m.h.Flags&unix.NLM_F_REQUEST == 0 {
					if _, err := ParseNewRoute(m.body); err != nil {
						t.Errorf("reply: %v", err)
					}
				}
			}
		})
	}
	t.Run("corner: the table covers every routegetx row", func(t *testing.T) {
		dirs, err := filepath.Glob(filepath.Join(root, "*", "cmd.json"))
		if err != nil {
			t.Fatal(err)
		}
		if len(dirs) != len(tests) {
			t.Errorf("%d rows on disk, %d in the table", len(dirs), len(tests))
		}
	})
}
