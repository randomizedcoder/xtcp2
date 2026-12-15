package xtcpnl

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The nbnhx rows' oracle (workbench breadth W12,
// tools/nlcapgen/matrix_nbnhx.go), shaped like the linkaddrx one: each
// row's requests, in the order ip sent them, are pinned as text, and every
// neighbour and nexthop reply must decode. The pins are the capture's side
// of the W12 leads in docs/netlink/upstream/iproute2-neigh-nexthop-write.md
// and its kernel-*.md companions; where the lead is what the kernel kept,
// the row's readback (dump.out) is pinned too.

// nbnhxNexthopNest is the NHA_* attributes rendered as a nest.
var nbnhxNexthopNest = map[uint16]bool{NhaResGroup: true}

// wsNbnhxRequests is msgs' route socket requests as text, in order:
// "neigh TYPE FAM #INDEX s=STATE f=FLAGS ATTRS" for a NEWNEIGH or
// DELNEIGH, "nh TYPE FAM p=PROTO f=FLAGS ATTRS" for a NEWNEXTHOP or
// DELNEXTHOP, and "getlink", "getneigh" or "getnh" for the lookups and
// dumps.
func wsNbnhxRequests(msgs []capturedNlMsg) ([]string, error) {
	var out []string
	for _, m := range msgs {
		if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
			continue
		}
		switch m.h.Type {
		case unix.RTM_GETLINK:
			out = append(out, "getlink")
		case unix.RTM_GETNEIGH:
			out = append(out, "getneigh")
		case unix.RTM_GETNEXTHOP:
			out = append(out, "getnh")
		case unix.RTM_NEWNEIGH, unix.RTM_DELNEIGH:
			if len(m.body) < unix.SizeofNdMsg {
				return nil, fmt.Errorf("neigh body %d bytes", len(m.body))
			}
			b := m.body
			t := "new"
			if m.h.Type == unix.RTM_DELNEIGH {
				t = "del"
			}
			s := fmt.Sprintf("neigh %s %d #%d s=%#x f=%#x", t, b[0], int32(binary.LittleEndian.Uint32(b[4:8])),
				binary.LittleEndian.Uint16(b[8:10]), b[10])
			attrs, err := linkaddrxAttrs(b[unix.SizeofNdMsg:], nil, nil, nil)
			if err != nil {
				return nil, err
			}
			if attrs != "" {
				s += " " + attrs
			}
			out = append(out, s)
		case unix.RTM_NEWNEXTHOP, unix.RTM_DELNEXTHOP:
			const nhmsgLen = 8
			if len(m.body) < nhmsgLen {
				return nil, fmt.Errorf("nexthop body %d bytes", len(m.body))
			}
			b := m.body
			t := "new"
			if m.h.Type == unix.RTM_DELNEXTHOP {
				t = "del"
			}
			s := fmt.Sprintf("nh %s %d p=%d f=%#x", t, b[0], b[2], binary.LittleEndian.Uint32(b[4:8]))
			attrs, err := linkaddrxAttrs(b[nhmsgLen:], nil, nbnhxNexthopNest,
				func(_ uint16, v []byte) (string, error) { return linkaddrxAttrs(v, nil, nil, nil) })
			if err != nil {
				return nil, err
			}
			if attrs != "" {
				s += " " + attrs
			}
			out = append(out, s)
		}
	}
	return out, nil
}

func TestWsNbnhxCorpus(t *testing.T) {
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
		readback    string // a line dump.out must hold, or ""
	}{
		// NDA_DST 1, NDA_LLADDR 2, NDA_PROTOCOL 12, NDA_FLAGS_EXT 15;
		// NHA_ID 1, NHA_GROUP 2, NHA_GROUP_TYPE 3, NHA_OIF 5,
		// NHA_GATEWAY 6, NHA_FDB 11, NHA_RES_GROUP 12, NHA_HW_STATS_ENABLE
		// 16. State 0x80 is NUD_PERMANENT; flags 0x1 NTF_USE, 0x4
		// RTNH_F_ONLINK, 0x8 NTF_PROXY, 0x80 NTF_ROUTER.
		{"positive: to before the address", "nb1-to",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000205 2=020000000001", "192.0.2.5 dev d0 lladdr 02:00:00:00:00:01 PERMANENT"},
		{"positive: nud stale", "nb11-nud-stale",
			"getlink | neigh new 2 #4 s=0x4 f=0x0 1=c0000203 2=020000000001", "STALE"},
		{"positive: replace without use is permanent", "nb8-replace",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c000020c 2=02000000000c", "lladdr 02:00:00:00:00:0c PERMANENT"},
		{"positive: protocol 99 replaces static", "nb9-proto-change",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 12=63 1=c000020b 2=02000000000b", "proto openr"},
		{"positive: a group without -4 is AF_UNSPEC", "nh1-group",
			"nh new 0 p=0 f=0x0 1=64000000 2=1500000000000000", "id 100 group 21 "},
		{"positive: the IPv6 via before dev", "nh2-via6-dev",
			"getlink | nh new 10 p=0 f=0x0 1=09000000 6[16] 5=03000000", "id 9 via 2001:db8:1::1 dev d0"},
		{"positive: flush protocol 4 deletes id 1", "nh10-flush-4",
			"getnh | nh del 0 p=0 f=0x0 1=01000000", ""},
		{"negative: help alone sends nothing (NB1)", "nb1-help-alone", "", ""},
		{"negative: managed then nud permanent is the kernel's EINVAL (NB2)", "nb2-managed-nud",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000206 15=01000000", ""},
		{"negative: protocol bogus sends nothing (NB3)", "nb3-proto-bogus", "", ""},
		{"negative: a 5-byte lladdr is sent and refused", "nb6-lladdr-5",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000209 2=0200000000", ""},
		{"negative: a second add is EEXIST", "nb7-dup",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000207 2=020000000001", ""},
		{"negative: nud s sends nothing (NB11)", "nb11-nud-s", "", ""},
		{"negative: group 21/22/x sends nothing (NH3)", "nh3-group-x", "", ""},
		{"negative: weight 65537 sends nothing (NH4)", "nh4-weight-65537", "", ""},
		{"negative: hw_stats maybe sends nothing (NH7)", "nh7-hwstats-maybe", "", ""},
		{"negative: an unknown word sends nothing (NH8)", "nh8-bogus", "", ""},
		{"negative: id x sends nothing", "nh8-id-x", "", ""},
		{"negative: flush protocol static sends nothing (NH10)", "nh10-flush-static", "", ""},
		{"negative: buckets 0 on a group is sent and refused", "nh12-group-buckets0",
			"nh new 0 p=0 f=0x0 1=64000000 2=1500000000000000 12{1=0000} 3=0100", ""},
		{"boundary: 20 lladdr groups, 20 bytes", "nb5-lladdr-20",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000209 2[20]", "lladdr 0a:0b:0c:0d:0e:0f PERMANENT"},
		{"boundary: weight 65535 is kept", "nh4-weight-65535",
			"nh new 0 p=0 f=0x0 1=64000000 2[16]", "group 21,65535/22"},
		{"boundary: hw_stats after 125 members fits", "nh5-group-125",
			"nh new 0 p=0 f=0x0 1=e8030000 2[1000] 16=01000000", "id 1000 group "},
		{"corner: help before the address is skipped (NB1)", "nb1-help-skip",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000205 2=020000000001", "192.0.2.5 dev d0 lladdr 02:00:00:00:00:01 PERMANENT"},
		{"corner: managed after nud reachable sends state 0 (NB2)", "nb2-nud-managed",
			"getlink | neigh new 2 #4 s=0x0 f=0x0 1=c0000206 15=01000000", "192.0.2.6 dev d0 managed INCOMPLETE"},
		{"corner: nud twice, the last wins (NB2)", "nb2-nud-dup",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000206 2=020000000001", "PERMANENT"},
		{"corner: the batch stops after line 2's EEXIST (NB4)", "nb4-force-batch",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000201 2=020000000001 | neigh new 2 #4 s=0x80 f=0x0 1=c0000201 2=020000000001",
			"192.0.2.1 dev d0 lladdr 02:00:00:00:00:01 PERMANENT"},
		{"corner: 21 lladdr groups send 21 bytes (NB5)", "nb5-lladdr-21",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000209 2[21]", "lladdr 0a:0b:0c:0d:0e:0f PERMANENT"},
		{"corner: an 8-byte lladdr is kept as 6 (NB6)", "nb6-lladdr-8",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000209 2=0200000000010203", "lladdr 02:00:00:00:00:01 PERMANENT"},
		{"corner: a second proxy add is acked (NB7)", "nb7-proxy-dup",
			"getlink | neigh new 2 #4 s=0x80 f=0x8 1=c0000207", "192.0.2.7 dev d0 proxy"},
		{"corner: change of a missing proxy entry creates it (NB7)", "nb7-proxy-change",
			"getlink | neigh new 2 #4 s=0x80 f=0x8 1=c0000208", "192.0.2.8 dev d0 proxy"},
		{"corner: a proxy entry's lladdr and reachable are sent and dropped (NB7)", "nb7-proxy-lladdr",
			"getlink | neigh new 2 #4 s=0x2 f=0x8 1=c0000209 2=020000000009", "192.0.2.9 dev d0 proxy"},
		{"corner: replace with use drops lladdr and permanent (NB8)", "nb8-replace-use",
			"getlink | neigh new 2 #4 s=0x80 f=0x1 1=c000020c 2=02000000000c", "192.0.2.12 dev d0 INCOMPLETE"},
		{"corner: protocol 0 is sent and static kept (NB9)", "nb9-proto-clear",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 12=00 1=c000020b 2=02000000000b", "proto static"},
		{"corner: del sends lladdr, stale and router (NB10)", "nb10-del-mismatch",
			"getlink | neigh del 2 #4 s=0x4 f=0x80 1=c0000201 2=020000000099", ""},
		{"corner: nud p is permanent (NB11)", "nb11-nud-p",
			"getlink | neigh new 2 #4 s=0x80 f=0x0 1=c0000203 2=020000000001", "PERMANENT"},
		{"corner: nud 010 is 8, NUD_DELAY (NB11)", "nb11-nud-010",
			"getlink | neigh new 2 #4 s=0x8 f=0x0 1=c0000203 2=020000000001", ""},
		{"corner: -4 makes the group AF_INET (NH1)", "nh1-v4-group",
			"nh new 2 p=0 f=0x0 1=64000000 2=1500000000000000", ""},
		{"corner: dev before an IPv6 via stops after the lookup (NH2)", "nh2-dev-via6", "getlink", ""},
		{"corner: weight 65536 is sent as 0xffff (NH4)", "nh4-weight-65536",
			"nh new 0 p=0 f=0x0 1=64000000 2[16]", ""},
		{"corner: id after 127 members is dropped, the kernel picks 128 (NH5)", "nh5-id-dropped",
			"nh new 0 p=0 f=0x0 2[1016]", "id 128 group "},
		{"corner: hw_stats after 126 members is dropped (NH5)", "nh5-hwstats-dropped",
			"nh new 0 p=0 f=0x0 1=e8030000 2[1008]", ""},
		{"corner: type resilient after 126 members is dropped (NH5)", "nh5-type-dropped",
			"nh new 0 p=0 f=0x0 1=e8030000 2[1008]", "id 1000 group "},
		{"corner: the 1048-byte request has no type and no nest (NH6)", "nh6-nest-1048",
			"nh new 0 p=0 f=0x0 1=e8030000 11= 2[1008]", "id 1000 group "},
		{"corner: flush dev d0 id 5 deletes 5 without a dump (NH9)", "nh9-flush-dev-id",
			"getlink | nh del 0 p=0 f=0x0 1=05000000", ""},
		{"corner: list protocol 260 dumps and prints nothing (NH10)", "nh10-list-260", "getnh", ""},
		{"corner: the group's delete after its member's (NH11)", "nh11-flush-cascade",
			"getnh | nh del 0 p=0 f=0x0 1=01000000 | nh del 0 p=0 f=0x0 1=64000000", ""},
		{"corner: group type and nest on a single nexthop (NH12)", "nh12-single-resilient",
			"getlink | nh new 2 p=0 f=0x0 1=07000000 5=03000000 12{1=0000} 3=0100", "id 7 dev d0 scope host"},
		{"corner: onlink on a group is sent (NH13)", "nh13-group-onlink",
			"nh new 0 p=0 f=0x4 1=64000000 2=1500000000000000", "id 100 group 21 scope global"},
		{"corner: via 0.0.0.0 is kept as a device nexthop (NH14)", "nh14-via-zero4",
			"getlink | nh new 2 p=0 f=0x0 1=08000000 6=00000000 5=03000000", "id 8 dev d0 scope host"},
		{"corner: via :: is kept as a device nexthop (NH14)", "nh14-via-zero6",
			"getlink | nh new 10 p=0 f=0x0 1=08000000 6[16] 5=03000000", "id 8 dev d0 scope link"},
		{"corner: id 1 id 2 sends two NHA_ID, 2 kept (NH15)", "nh15-id-dup",
			"getlink | nh new 2 p=0 f=0x0 1=01000000 1=02000000 5=03000000", "id 2 dev d0"},
		{"corner: del id 5 id 6 sends two NHA_ID, 5 kept (NH15)", "nh15-del-dup",
			"nh del 0 p=0 f=0x0 1=05000000 1=06000000", "id 5 dev d0"},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "nbnhx")
	if os.Getenv("NBNHX_DUMP") != "" {
		dirs, _ := filepath.Glob(filepath.Join(root, "*"))
		for _, d := range dirs {
			reqs, err := wsNbnhxRequests(pcapNlMsgs(t, filepath.Join(d, "ip.pcap")))
			t.Logf("%s: %q %v", filepath.Base(d), strings.Join(reqs, " | "), err)
		}
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			msgs := pcapNlMsgs(t, filepath.Join(root, tc.row, "ip.pcap"))
			reqs, err := wsNbnhxRequests(msgs)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(reqs, " | "); got != tc.expected {
				t.Errorf("requests\n got %q\nwant %q", got, tc.expected)
			}
			for _, m := range msgs {
				if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST != 0 {
					continue
				}
				switch m.h.Type {
				case unix.RTM_NEWNEIGH:
					if _, err := ParseNeigh(m.body); err != nil {
						t.Errorf("neigh reply: %v", err)
					}
				case unix.RTM_NEWNEXTHOP:
					if _, err := ParseNewNexthop(m.body); err != nil {
						t.Errorf("nexthop reply: %v", err)
					}
				}
			}
			if tc.readback == "" {
				return
			}
			dump, err := os.ReadFile(filepath.Join(root, tc.row, "dump.out"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(dump), tc.readback) {
				t.Errorf("dump.out lacks %q", tc.readback)
			}
		})
	}
	t.Run("corner: the table covers every nbnhx row", func(t *testing.T) {
		dirs, err := filepath.Glob(filepath.Join(root, "*", "cmd.json"))
		if err != nil {
			t.Fatal(err)
		}
		if len(dirs) != len(tests) {
			t.Errorf("%d rows on disk, %d in the table", len(dirs), len(tests))
		}
	})
}
