//go:build gobridge_write

package gobridge

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// vsent is what a vlan write row checks of the last write: its type, the
// ifindex, and its body as words in wire order. A vlan add or del is
// "f=FLAGS" (IFLA_BRIDGE_FLAGS), "v=FLAGS/VID" (VLAN_INFO) and
// "t=ID/VID/FLAGS" (TUNNEL_INFO), "N:" first when AF_SPEC or a tunnel nest
// carries NLA_F_NESTED; a set is "E", a global set "G" (lower case without
// NLA_F_NESTED), then "type=value", ENTRY_INFO as "1=FLAGS/VID".
type vsent struct {
	typ     uint16
	ifindex int64
	body    string
	writes  int
}

func vlanWriteSent(t *testing.T, reqs [][]byte) vsent {
	t.Helper()
	var s vsent
	var last []byte
	for _, r := range reqs {
		if len(r) < nlHeaderLen {
			continue
		}
		switch binary.LittleEndian.Uint16(r[4:6]) {
		case unix.RTM_SETLINK, unix.RTM_DELLINK, unix.RTM_NEWVLAN:
			s.writes++
			last = r
		}
	}
	if last == nil {
		return s
	}
	s.typ = binary.LittleEndian.Uint16(last[4:6])
	body := last[nlHeaderLen:]
	var words []string
	if s.typ == unix.RTM_NEWVLAN {
		s.ifindex = int64(binary.LittleEndian.Uint32(body[4:8]))
		walk(t, body[xtcpnl.BrVlanMsgSizeCst:], func(raw uint16, v []byte) {
			kind := map[uint16]string{xtcpnl.BridgeVlandbEntry: "e", xtcpnl.BridgeVlandbGlobalOptions: "g"}[raw&xtcpnl.NlaTypeMaskCst]
			if raw&unix.NLA_F_NESTED != 0 {
				kind = strings.ToUpper(kind)
			}
			words = append(words, kind)
			walk(t, v, func(typ uint16, val []byte) {
				if kind == "E" && typ == xtcpnl.BridgeVlandbEntryInfo && len(val) == 4 {
					words = append(words, fmt.Sprintf("1=%d/%d", le(val[:2]), le(val[2:])))
					return
				}
				words = append(words, fmt.Sprintf("%d=%d", typ, le(val)))
			})
		})
	} else {
		s.ifindex = int64(int32(binary.LittleEndian.Uint32(body[4:8])))
		walk(t, body[xtcpnl.IfInfomsgSizeCst:], func(raw uint16, v []byte) {
			if raw&xtcpnl.NlaTypeMaskCst != xtcpnl.IflaAfSpecCst {
				words = append(words, fmt.Sprintf("?%d", raw))
				return
			}
			if raw&unix.NLA_F_NESTED != 0 {
				words = append(words, "N:")
			}
			walk(t, v, func(typ uint16, val []byte) {
				switch typ & xtcpnl.NlaTypeMaskCst {
				case xtcpnl.IflaBridgeFlags:
					words = append(words, fmt.Sprintf("f=%d", le(val)))
				case xtcpnl.IflaBridgeVlanInfo:
					words = append(words, fmt.Sprintf("v=%d/%d", le(val[:2]), le(val[2:])))
				case xtcpnl.IflaBridgeVlanTunnelInfo:
					var f []string
					walk(t, val, func(_ uint16, x []byte) { f = append(f, fmt.Sprint(le(x))) })
					w := "t=" + strings.Join(f, "/")
					if typ&unix.NLA_F_NESTED != 0 {
						w = "N:" + w
					}
					words = append(words, w)
				}
			})
		})
	}
	s.body = strings.Join(words, " ")
	return s
}

func walk(t *testing.T, b []byte, fn func(raw uint16, v []byte)) {
	t.Helper()
	if err := xtcpnl.WalkRawAttrs(b, fn); err != nil {
		t.Fatalf("malformed attributes: %v", err)
	}
}

// le is a little-endian value of up to eight bytes.
func le(b []byte) uint64 {
	var n uint64
	for i := len(b) - 1; i >= 0; i-- {
		n = n<<8 | uint64(b[i])
	}
	return n
}

type vlanWant struct {
	stderr string
	rc     int
	sent   vsent
}

func runVlanWrite(t *testing.T, args string, replies []Reply, stdin string) vlanWant {
	t.Helper()
	src := &fakeSource{replies: replies}
	var out, errb bytes.Buffer
	rc := run(config{src: src, stdin: strings.NewReader(stdin)}, shellWords(args), &out, &errb)
	if out.Len() != 0 {
		t.Errorf("stdout %q, want none", out.String())
	}
	return vlanWant{stderr: errb.String(), rc: rc, sent: vlanWriteSent(t, src.reqs)}
}

func runVlanTable(t *testing.T, tests []vlanRow) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := runVlanWrite(t, tc.args, tc.replies, ""); got != tc.expected {
				t.Errorf("bridge %s\n got  %#v\n want %#v", tc.args, got, tc.expected)
			}
		})
	}
}

type vlanRow struct {
	description string
	args        string
	replies     []Reply
	expected    vlanWant
}

const (
	reqArgs  = "Device and VLAN ID are required arguments.\n"
	notDone  = "Command line is not complete. Try option \"help\"\n"
	setlink  = unix.RTM_SETLINK
	dellink  = unix.RTM_DELLINK
	newvlan  = unix.RTM_NEWVLAN
	onlyOpts = xtcpnl.BridgeVlanInfoOnlyOpts
)

// TestGobridgeVlanModify is vlanModify on scripted replies: cache() is
// ll_init_map (br0 3, d1 4, d2 5), then the write's answer. VLAN_INFO
// flags: PVID 2, UNTAGGED 4, RANGE_BEGIN 8, RANGE_END 16; BRIDGE_FLAGS
// MASTER 1, SELF 2.
func TestGobridgeVlanModify(t *testing.T) {
	ok := []Reply{cache(), ack()}
	refused := []Reply{cache()}
	add := func(body string) vlanWant { return vlanWant{sent: vsent{setlink, 4, body, 1}} }
	del := func(body string) vlanWant { return vlanWant{sent: vsent{dellink, 4, body, 1}} }
	bad := func(stderr string) vlanWant { return vlanWant{stderr: stderr, rc: 255} }
	runVlanTable(t, []vlanRow{
		// Positive.
		{"positive: add one vid", "vlan add dev d1 vid 10", ok, add("v=0/10")},
		{"positive: delete a range, BEGIN then END", "vlan del dev d1 vid 10-20", ok, del("v=8/10 v=16/20")},
		{"positive: flags on the bridge itself", "vlan add dev br0 vid 10 self pvid untagged", ok,
			vlanWant{sent: vsent{setlink, 3, "f=2 v=6/10", 1}}},
		{"positive: master", "vlan add dev d1 vid 10 master", ok, add("f=1 v=0/10")},
		{"positive: a tunnel range, ID/VID/FLAGS in each nest", "vlan add dev d2 vid 10-20 tunnel_info id 1010-1020", ok,
			vlanWant{sent: vsent{setlink, 5, "t=1010/10/8 t=1020/20/16", 1}}},
		{"positive: delete is any prefix of delete", "vlan d dev d1 vid 10", ok, del("v=0/10")},
		// Negative: bridge's refusals, and the kernel's.
		{"negative: no dev", "vlan add vid 10", refused, bad(reqArgs)},
		{"negative: no vid", "vlan add dev d1", refused, bad(reqArgs)},
		{"negative: no such device", "vlan add dev nosuch vid 10", []Reply{cache(), rep(nlErr(unix.ENODEV))},
			bad("Cannot find bridge device \"nosuch\"\n")},
		{"negative: a range backwards", "vlan add dev d1 vid 20-10", refused, bad("Invalid VLAN range \"20-10\"\n")},
		{"negative: a range of one", "vlan add dev d1 vid 10-10", refused, bad("Invalid VLAN range \"10-10\"\n")},
		{"negative: a range with no end is 10-0", "vlan add dev d1 vid 10-", refused, bad("Invalid VLAN range \"10-0\"\n")},
		{"negative: pvid on a range", "vlan add dev d1 vid 10-20 pvid", refused, bad("pvid cannot be configured for a vlan range\n")},
		{"negative: a tunnel id past 24 bits", "vlan add dev d2 vid 10 tunnel_info id 16777216", refused,
			bad("Error: argument \"16777216\" is wrong: invalid tun id\n")},
		{"negative: a bad tunnel end names the start (B99)", "vlan add dev d2 vid 10 tunnel_info id 5-abc", refused,
			bad("Error: argument \"5\" is wrong: invalid tun id\n")},
		{"negative: tunnel_info without id", "vlan add dev d2 vid 10 tunnel_info 100", refused,
			bad("Error: argument \"100\" is wrong: tunnel id expected\n")},
		{"negative: tunnel_info last", "vlan add dev d2 vid 10 tunnel_info", refused, bad(notDone)},
		{"negative: the kernel's extack NAK", "vlan add dev d1 vid 4095", []Reply{cache(), rep(doneErrAck(unix.EINVAL, "bridge: Vlan id is invalid"))},
			vlanWant{stderr: "Error: bridge: Vlan id is invalid.\n", rc: 255, sent: vsent{setlink, 4, "v=0/4095", 1}}},
		{"negative: a delete's bare NAK (K29)", "vlan del dev d1 vid 4095", []Reply{cache(), rep(nlErr(unix.EINVAL))},
			vlanWant{stderr: "RTNETLINK answers: Invalid argument\n", rc: 255, sent: vsent{dellink, 4, "v=0/4095", 1}}},
		// Boundary: the short.
		{"boundary: 70000 is 4464 (B91)", "vlan add dev d1 vid 70000", refused, bad("Invalid VLAN ID \"4464\"\n")},
		{"boundary: 65535 is the -1 sentinel (B92)", "vlan add dev d1 vid 65535", refused, bad(reqArgs)},
		{"boundary: 40000 is negative and sent (B93)", "vlan add dev d1 vid 40000", ok, add("v=0/40000")},
		{"boundary: 65536 is 0 (B91)", "vlan add dev d1 vid 65536", ok, add("v=0/0")},
		{"boundary: 4095 is sent", "vlan add dev d1 vid 4095", ok, add("v=0/4095")},
		{"boundary: 4096 is refused", "vlan add dev d1 vid 4096", refused, bad("Invalid VLAN ID \"4096\"\n")},
		{"boundary: 0 is sent", "vlan add dev d1 vid 0", ok, add("v=0/0")},
		{"boundary: tunnel id 2^24-1", "vlan add dev d2 vid 10 tunnel_info id 0xffffff", ok,
			vlanWant{sent: vsent{setlink, 5, "t=16777215/10/0", 1}}},
		// Corner.
		{"corner: a repeated vid keeps the range (B96)", "vlan add dev d1 vid 5-8 vid 3", ok, add("v=8/3 v=16/8")},
		{"corner: tunnel_info wins, pvid dropped (B98)", "vlan add dev d2 vid 10 tunnel_info id 100 pvid", ok,
			vlanWant{sent: vsent{setlink, 5, "t=100/10/0", 1}}},
		{"corner: one vid drops the end id (B98)", "vlan add dev d2 vid 10 tunnel_info id 100-200", ok,
			vlanWant{sent: vsent{setlink, 5, "t=100/10/0", 1}}},
		{"corner: a vid range with one id sends end id 0 (B98)", "vlan add dev d2 vid 10-12 tunnel_info i 100", ok,
			vlanWant{sent: vsent{setlink, 5, "t=100/10/8 t=0/12/16", 1}}},
		{"corner: a repeated tunnel_info keeps the end id", "vlan add dev d2 vid 10-12 tunnel_info id 100-102 tunnel_info id 100", ok,
			vlanWant{sent: vsent{setlink, 5, "t=100/10/8 t=102/12/16", 1}}},
		{"corner: help swallows dev (B100)", "vlan add help dev d1 vid 10", refused, bad(reqArgs)},
		{"corner: h swallows untagged (B100)", "vlan add dev d1 vid 10 h untagged", ok, add("v=0/10")},
		{"corner: help last is NEXT_ARG", "vlan add dev d1 vid 10 help", refused, bad(notDone)},
		{"corner: a leading dash is 0-5 (B94)", "vlan add dev d1 vid -5", ok, add("v=8/0 v=16/5")},
		{"corner: atoi stops at letters (B95)", "vlan add dev d1 vid 10abc", ok, add("v=0/10")},
		{"corner: a negative start passes the range check", "vlan add dev d1 vid 40000-100", ok, add("v=8/40000 v=16/100")},
		{"corner: an unknown word is ignored", "vlan add dev d1 vid 10 bogus", ok, add("v=0/10")},
	})
}

// TestGobridgeVlanSet is vlanSet. ENTRY options: INFO 1, RANGE 2, STATE 3,
// MCAST_ROUTER 6, MCAST_MAX_GROUPS 8, NEIGH_SUPPRESS 9,
// NEIGH_FORWARD_GRAT 10; ONLY_OPTS is flag 64.
func TestGobridgeVlanSet(t *testing.T) {
	ok := []Reply{cache(), ack()}
	refused := []Reply{cache()}
	set := func(opts string) vlanWant {
		return vlanWant{sent: vsent{newvlan, 4, strings.TrimSpace("E 1=64/10 " + opts), 1}}
	}
	bad := func(stderr string, rc int) vlanWant { return vlanWant{stderr: stderr, rc: rc} }
	big := strings.Repeat(" neigh_suppress on", 127)
	runVlanTable(t, []vlanRow{
		// Positive: each option at C's width.
		{"positive: state by name", "vlan set dev d1 vid 10 state forwarding", ok, set("3=3")},
		{"positive: state by number", "vlan set dev d1 vid 10 state 1", ok, set("3=1")},
		{"positive: mcast_router", "vlan set dev d1 vid 10 mcast_router 2", ok, set("6=2")},
		{"positive: mcast_max_groups", "vlan set dev d1 vid 10 mcast_max_groups 9", ok, set("8=9")},
		{"positive: neigh_suppress on", "vlan set dev d1 vid 10 neigh_suppress on", ok, set("9=1")},
		{"positive: neigh_forward_grat off", "vlan set dev d1 vid 10 neigh_forward_grat off", ok, set("10=0")},
		{"positive: command-line order kept", "vlan set dev d1 vid 10 neigh_suppress on state 3", ok, set("9=1 3=3")},
		{"positive: a range", "vlan set dev d1 vid 10-20 state 2", ok, set("2=20 3=2")},
		// Negative.
		{"negative: on/off is -EINVAL, 234 (B103)", "vlan set dev d1 vid 10 neigh_suppress yes", refused,
			bad("Error: argument of \"neigh_suppress\" must be one of \"off\", \"on\", not \"yes\"\n", 234)},
		{"negative: get_u8 is invarg, 255 (B103)", "vlan set dev d1 vid 10 mcast_router 300", refused,
			bad("Error: argument \"300\" is wrong: invalid mcast_router\n", 255)},
		{"negative: a bad state name", "vlan set dev d1 vid 10 state bogus", refused, bad("Error: invalid STP state\n", 255)},
		{"negative: no such device, set's text (B89)", "vlan set dev nosuch vid 10", []Reply{cache(), rep(nlErr(unix.ENODEV))},
			bad("Cannot find network device \"nosuch\"\n", 255)},
		{"negative: no dev", "vlan set vid 10 state 3", refused, bad(reqArgs, 255)},
		{"negative: max_groups -1 is invarg", "vlan set dev d1 vid 10 mcast_max_groups -1", refused,
			bad("Error: argument \"-1\" is wrong: invalid mcast_max_groups\n", 255)},
		{"negative: a range of one", "vlan set dev d1 vid 10-10", refused, bad("Invalid VLAN range \"10-10\"\n", 255)},
		// Boundary.
		{"boundary: state 256 is 0 (B102)", "vlan set dev d1 vid 10 state 256", ok, set("3=0")},
		{"boundary: state -2 is 254 (B102)", "vlan set dev d1 vid 10 state -2", ok, set("3=254")},
		{"boundary: state -1 is refused (B102)", "vlan set dev d1 vid 10 state -1", refused, bad("Error: invalid STP state\n", 255)},
		{"boundary: base 0, 010 is 8 (B104)", "vlan set dev d1 vid 10 mcast_router 010", ok, set("6=8")},
		{"boundary: base 0, 0b10 is 2 (glibc 2.38)", "vlan set dev d1 vid 10 mcast_router 0b10", ok, set("6=2")},
		{"boundary: 0b2 is not binary", "vlan set dev d1 vid 10 mcast_router 0b2", refused,
			bad("Error: argument \"0b2\" is wrong: invalid mcast_router\n", 255)},
		{"boundary: base 0, 0x10 is 16 (B104)", "vlan set dev d1 vid 10 mcast_max_groups 0x10", ok, set("8=16")},
		{"boundary: a wrapped negative is 1 (B105)", "vlan set dev d1 vid 10 mcast_max_groups -18446744073709551615", ok, set("8=1")},
		{"boundary: max_groups at u32 max", "vlan set dev d1 vid 10 mcast_max_groups 4294967295", ok, set("8=4294967295")},
		{"boundary: 126 options fit, the 127th is dropped (B106)", "vlan set dev d1 vid 10" + big, ok, vlanWant{
			stderr: "addattr_l ERROR: message exceeded bound of 1048\n",
			sent:   vsent{newvlan, 4, "E 1=64/10" + strings.Repeat(" 9=1", 126), 1}}},
		// Corner.
		{"corner: nothing to set is sent (B101)", "vlan set dev d1 vid 10", ok, set("")},
		{"corner: an unknown word is ignored (B101)", "vlan set dev d1 vid 10 stat forwarding", ok, set("")},
		{"corner: two vids, two entries (B97)", "vlan set dev d1 vid 10 vid 20 state 1", ok, set("1=64/20 3=1")},
		{"corner: help swallows state (B100)", "vlan set dev d1 vid 10 help state 3", ok, set("")},
		{"corner: se is set", "vlan se dev d1 vid 10 state 3", ok, set("3=3")},
		{"corner: 65535 is the sentinel, refused after the loop (B92)", "vlan set dev d1 vid 65535 state 3", refused, bad(reqArgs, 255)},
	})
}

// TestGobridgeVlanGlobalSet is vlanGlobalSet. GLOBAL_OPTIONS: ID 1, RANGE
// 2, MCAST_SNOOPING 3, IGMP 4, MLD 5, LAST_MEMBER_CNT 6, STARTUP_QUERY_CNT
// 7, LAST_MEMBER_INTVL 8, MEMBERSHIP_INTVL 10, QUERIER_INTVL 11, QUERY_INTVL
// 12, QUERY_RESPONSE_INTVL 13, STARTUP_QUERY_INTVL 14, QUERIER 15, MSTI 18.
func TestGobridgeVlanGlobalSet(t *testing.T) {
	ok := []Reply{cache(), ack()}
	refused := []Reply{cache()}
	g := func(opts string) vlanWant {
		return vlanWant{sent: vsent{newvlan, 3, strings.TrimSpace("G 1=10 " + opts), 1}}
	}
	bad := func(stderr string) vlanWant { return vlanWant{stderr: stderr, rc: 255} }
	rows := make([]vlanRow, 0, 29)
	for _, c := range []struct {
		word string
		typ  int
		v    string
	}{
		{"mcast_snooping", 3, "1"}, {"mcast_querier", 15, "1"}, {"mcast_igmp_version", 4, "3"}, {"mcast_mld_version", 5, "2"},
		{"mcast_last_member_count", 6, "3"}, {"mcast_startup_query_count", 7, "3"}, {"mcast_last_member_interval", 8, "200"},
		{"mcast_membership_interval", 10, "30000"}, {"mcast_querier_interval", 11, "30000"}, {"mcast_query_interval", 12, "15000"},
		{"mcast_query_response_interval", 13, "2000"}, {"mcast_startup_query_interval", 14, "4000"}, {"msti", 18, "5"},
	} {
		rows = append(rows, vlanRow{"positive: " + c.word, "vlan global set dev br0 vid 10 " + c.word + " " + c.v, ok,
			g(fmt.Sprintf("%d=%s", c.typ, c.v))})
	}
	big := strings.Repeat(" mcast_querier 1", 124)
	rows = append(rows, []vlanRow{
		{"positive: a range", "vlan global set dev br0 vid 10-20 mcast_snooping 1", ok, g("2=20 3=1")},
		{"negative: get_u8 past 255", "vlan global set dev br0 vid 10 mcast_snooping 256", refused,
			bad("Error: argument \"256\" is wrong: invalid mcast_snooping\n")},
		{"negative: msti abc", "vlan global set dev br0 vid 10 msti abc", refused, bad("Error: argument \"abc\" is wrong: invalid msti\n")},
		{"negative: msti -1 past u16", "vlan global set dev br0 vid 10 msti -1", refused, bad("Error: argument \"-1\" is wrong: invalid msti\n")},
		{"negative: no dev", "vlan global set vid 10 mcast_snooping 1", refused, bad(reqArgs)},
		{"negative: no vid", "vlan global set dev br0 mcast_snooping 1", refused, bad(reqArgs)},
		{"negative: no such device", "vlan global set dev nosuch vid 10", []Reply{cache(), rep(nlErr(unix.ENODEV))},
			bad("Cannot find network device \"nosuch\"\n")},
		{"boundary: the widest u64", "vlan global set dev br0 vid 10 mcast_membership_interval 18446744073709551615", ok,
			g("10=18446744073709551615")},
		{"boundary: a u64 takes a sign: -1 is 2^64-1 (B105)", "vlan global set dev br0 vid 10 mcast_membership_interval -1", ok,
			g("10=18446744073709551615")},
		{"boundary: msti 65535 is sent (K41 refuses it)", "vlan global set dev br0 vid 10 msti 65535", ok, g("18=65535")},
		{"boundary: 123 options fit under 1024, then two are dropped (B106)",
			"vlan global set dev br0 vid 10" + big + " mcast_snooping 0", ok, vlanWant{
				stderr: strings.Repeat("addattr_l ERROR: message exceeded bound of 1024\n", 2),
				sent:   vsent{newvlan, 3, "G 1=10" + strings.Repeat(" 15=1", 123), 1}}},
		{"boundary: past 1024 the vid still fits under 1048 (B106)", "vlan global set dev br0 vid 10" + big + " vid 20", ok, vlanWant{
			stderr: "addattr_l ERROR: message exceeded bound of 1024\n",
			sent:   vsent{newvlan, 3, "G 1=10" + strings.Repeat(" 15=1", 123) + " 1=20", 1}}},
		{"corner: vid_end outlives its keyword (B97)", "vlan global set dev br0 vid 5-10 vid 20", ok,
			vlanWant{sent: vsent{newvlan, 3, "G 1=5 2=10 1=20 2=10", 1}}},
		{"corner: a 65535 end clears vid_end (B97, B92)", "vlan global set dev br0 vid 10-20 vid 40000-65535", ok,
			vlanWant{sent: vsent{newvlan, 3, "G 1=10 2=20 1=40000", 1}}},
		{"corner: help is exact: h is ignored", "vlan global set dev br0 vid 10 h mcast_snooping 1", ok, g("3=1")},
		{"corner: help swallows the next word", "vlan global set dev br0 vid 10 help mcast_snooping 1", ok, g("")},
		{"corner: base 0 (B104)", "vlan global set dev br0 vid 10 msti 0x10", ok, g("18=16")},
		{"corner: base 0, binary (glibc 2.38)", "vlan global set dev br0 vid 10 msti 0b101", ok, g("18=5")},
	}...)
	runVlanTable(t, rows)
}

// TestGobridgeVlanWriteBatch is -force over the two error paths (B103):
// rc 234 carries on, invarg ends the batch.
func TestGobridgeVlanWriteBatch(t *testing.T) {
	tests := []vlanRow{
		{"positive: two good lines, two writes", "vlan add dev d1 vid 10\nvlan set dev d1 vid 10 state 3\n",
			[]Reply{cache(), ack(), ack()}, vlanWant{sent: vsent{newvlan, 4, "E 1=64/10 3=3", 2}}},
		{"negative: rc 234 then a good line: carried on, rc 1", "vlan set dev d1 vid 10 neigh_suppress yes\nvlan set dev d1 vid 10 state 3\n",
			[]Reply{cache(), ack()}, vlanWant{
				stderr: "Error: argument of \"neigh_suppress\" must be one of \"off\", \"on\", not \"yes\"\nCommand failed -:1\n",
				rc:     1, sent: vsent{newvlan, 4, "E 1=64/10 3=3", 1}}},
		{"boundary: a NAK then a good line: carried on, rc 1", "vlan add dev d1 vid 0\nvlan add dev d1 vid 10\n",
			[]Reply{cache(), rep(nlErr(unix.EINVAL)), ack()}, vlanWant{
				stderr: "RTNETLINK answers: Invalid argument\nCommand failed -:1\n",
				rc:     1, sent: vsent{setlink, 4, "v=0/10", 2}}},
		{"corner: invarg ends the batch at once", "vlan global set dev br0 vid 10 mcast_querier 300\nvlan add dev d1 vid 10\n",
			[]Reply{cache()}, vlanWant{stderr: "Error: argument \"300\" is wrong: invalid mcast_querier\n", rc: 255}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			// tc.args is the batch's stdin.
			if got := runVlanWrite(t, "-force -batch -", tc.replies, tc.args); got != tc.expected {
				t.Errorf("got  %#v\nwant %#v", got, tc.expected)
			}
		})
	}
}

// fuzzVlanWords are the vlan writes' keywords and the values their
// boundaries turn on.
var fuzzVlanWords = []string{
	"dev", "d1", "br0", "vid", "self", "master", "pvid", "untagged", "tunnel_info", "id", "i", "help", "h",
	"state", "mcast_router", "mcast_max_groups", "neigh_suppress", "neigh_forward_grat", "on", "off",
	"mcast_snooping", "mcast_querier", "mcast_igmp_version", "mcast_mld_version", "mcast_last_member_count",
	"mcast_startup_query_count", "mcast_last_member_interval", "mcast_membership_interval",
	"mcast_querier_interval", "mcast_query_interval", "mcast_query_response_interval",
	"mcast_startup_query_interval", "msti", "forwarding", "blocking",
	"0", "1", "10", "10-20", "20-10", "-5", "5-", "4095", "4096", "40000", "65535", "65536", "70000",
	"16777215", "16777216", "100-200", "5-abc", "256", "-1", "-2", "0x10", "010", "abc",
	"18446744073709551615", "-18446744073709551615", "99999999999999999999",
}

// FuzzGobridgeVlanWrite runs one of the four vlan writes on up to 14 drawn
// words (a byte past the list is a raw one-byte word), every request acked:
// gobridge must not panic, must exit as bridge can (0, 1, 234 or 255), and
// every write it sends must pass the write gate and decode.
//
// go test -tags gobridge_write ./internal/gobridge/ -run XXX -fuzz FuzzGobridgeVlanWrite -fuzztime 60s
func FuzzGobridgeVlanWrite(f *testing.F) {
	f.Add(uint8(0), []byte{0, 1, 3, 37})
	f.Add(uint8(1), []byte{0, 1, 3, 38})
	f.Add(uint8(2), []byte{0, 1, 3, 37, 13, 36})
	f.Add(uint8(3), []byte{0, 2, 3, 37, 20, 36})
	f.Add(uint8(0), []byte{0, 1, 3, 38, 8, 9, 50})
	f.Fuzz(func(t *testing.T, sub uint8, picks []byte) {
		if len(picks) > 14 {
			picks = picks[:14]
		}
		args := [][]string{{"vlan", "add"}, {"vlan", "del"}, {"vlan", "set"}, {"vlan", "global", "set"}}[sub%4]
		args = append([]string(nil), args...)
		for _, p := range picks {
			if int(p) < len(fuzzVlanWords) {
				args = append(args, fuzzVlanWords[p])
			} else {
				args = append(args, string([]byte{p}))
			}
		}
		replies := make([]Reply, 0, 17)
		replies = append(replies, cache())
		for range 16 {
			replies = append(replies, ack())
		}
		src := &fakeSource{replies: replies}
		var stdout, stderr bytes.Buffer
		switch rc := run(config{src: src}, args, &stdout, &stderr); rc {
		case 0, 1, 234, 255:
		default:
			t.Fatalf("%q: rc %d; stderr %q", args, rc, stderr.String())
		}
		for _, r := range src.reqs {
			if len(r) < nlHeaderLen {
				continue
			}
			switch typ := binary.LittleEndian.Uint16(r[4:6]); typ {
			case unix.RTM_SETLINK, unix.RTM_DELLINK:
				if _, err := xtcpnl.ParseBridgeLink(r[nlHeaderLen:]); err != nil {
					t.Fatalf("%q: a vlan add or del that does not decode: %v", args, err)
				}
			case unix.RTM_NEWVLAN:
				if _, err := xtcpnl.ParseBrVlanTables(r[nlHeaderLen:]); err != nil {
					t.Fatalf("%q: a vlan set that does not decode: %v", args, err)
				}
			default:
				continue
			}
			if !xtcpnl.IsAdmittedWriteType(binary.LittleEndian.Uint16(r[4:6])) {
				t.Fatalf("%q: a write the gate does not admit", args)
			}
		}
	})
}
