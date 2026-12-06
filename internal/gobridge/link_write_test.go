//go:build gobridge_write

package gobridge

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// ack is the kernel's ack of a write.
func ack() Reply { return rep(nlErr(0)) }

// sent is what a write row checks of the last SETLINK: the PROTINFO and
// AF_SPEC attributes as "type=value" in wire order, the MST entry, and
// whether PROTINFO and AF_SPEC were sent at all.
type sent struct {
	port     string // "" for none; "-" for no PROTINFO
	spec     string // "" for none or not sent
	mst      string // "msti/state", "" for none
	ifindex  int32
	setlinks int
}

func lastSetlink(t *testing.T, reqs [][]byte) sent {
	t.Helper()
	var s sent
	var last []byte
	for _, r := range reqs {
		if len(r) >= nlHeaderLen && binary.LittleEndian.Uint16(r[4:6]) == unix.RTM_SETLINK {
			s.setlinks++
			last = r
		}
	}
	if last == nil {
		return s
	}
	l, err := xtcpnl.ParseBridgeLink(last[nlHeaderLen:])
	if err != nil {
		t.Fatalf("ParseBridgeLink: %v", err)
	}
	s.ifindex = l.Index
	s.port = "-"
	if l.Attrs.Has(xtcpnl.IflaProtinfoCst) {
		s.port = attrList(l.Attrs.Bytes(xtcpnl.IflaProtinfoCst))
	}
	if l.Attrs.Has(xtcpnl.IflaAfSpecCst) && len(l.Mst) == 0 {
		s.spec = attrList(l.Attrs.Bytes(xtcpnl.IflaAfSpecCst))
	}
	if len(l.Mst) > 0 {
		m, _ := l.Mst[0].Attrs.U16(xtcpnl.IflaBridgeMstEntryMsti)
		st, _ := l.Mst[0].Attrs.U8(xtcpnl.IflaBridgeMstEntryState)
		s.mst = fmt.Sprintf("%d/%d", m, st)
	}
	return s
}

// attrList is a nest's attributes as "type=value" (value little-endian, by
// width), space-separated, in wire order.
func attrList(b []byte) string {
	var out []string
	if err := xtcpnl.WalkRawAttrs(b, func(raw uint16, v []byte) {
		var n uint64
		for i := len(v) - 1; i >= 0; i-- {
			n = n<<8 | uint64(v[i])
		}
		out = append(out, fmt.Sprintf("%d=%d", raw, n))
	}); err != nil {
		return "malformed"
	}
	return strings.Join(out, " ")
}

type writeWant struct {
	stderr string
	rc     int
	sent   sent
}

func runWrite(t *testing.T, args string, replies []Reply, stdin string) writeWant {
	t.Helper()
	src := &fakeSource{replies: replies}
	var out, errb bytes.Buffer
	rc := run(config{src: src, stdin: strings.NewReader(stdin)}, shellWords(args), &out, &errb)
	if out.Len() != 0 {
		t.Errorf("stdout %q, want none", out.String())
	}
	stderr := errb.String()
	if strings.HasPrefix(stderr, "Usage: bridge link set") {
		stderr = "Usage: bridge link set…"
	}
	return writeWant{stderr: stderr, rc: rc, sent: lastSetlink(t, src.reqs)}
}

// TestGobridgeLinkWrite is linkWrite on scripted replies: cache() is
// ll_init_map (br0 3, d1 4, d2 5), then the SETLINK's answer. Attribute
// types: GUARD 5, MODE 4, PROTECT 6, FAST_LEAVE 7, LEARNING 8,
// UNICAST_FLOOD 9, COST 3, PRIORITY 2, STATE 1, MULTICAST_ROUTER 25,
// MCAST_MAX_GROUPS 42, BACKUP_PORT 34, BACKUP_NHID 44; AF_SPEC FLAGS 0,
// MODE 1.
func TestGobridgeLinkWrite(t *testing.T) {
	ok := []Reply{cache(), ack()}
	one := func(port string) sent { return sent{port: port, ifindex: 4, setlinks: 1} }
	usage := "Usage: bridge link set…"
	tests := []struct {
		description string
		args        string
		replies     []Reply
		expected    writeWant
	}{
		// Positive: on/off words, numbers, flags.
		{"positive: hairpin on", "link set dev d1 hairpin on", ok, writeWant{sent: one("4=1")}},
		{"positive: hairpin off", "link set dev d1 hairpin off", ok, writeWant{sent: one("4=0")}},
		{"positive: guard, root_block, fastleave, learning, flood in C's order", "link set dev d1 flood on learning off fastleave on root_block on guard on",
			ok, writeWant{sent: one("5=1 7=1 6=1 9=1 8=0")}},
		{"positive: the numbers at C's widths", "link set dev d1 cost 5 priority 3 state forwarding mcast_router 2 mcast_max_groups 9",
			ok, writeWant{sent: one("25=2 42=9 3=5 2=3 1=3")}},
		{"positive: state by number", "link set dev d1 state 2", ok, writeWant{sent: one("1=2")}},
		{"positive: self", "link set dev d1 self", ok, writeWant{sent: sent{port: "", spec: "0=2", ifindex: 4, setlinks: 1}}},
		{"positive: master", "link set dev d1 master", ok, writeWant{sent: sent{port: "", spec: "0=1", ifindex: 4, setlinks: 1}}},
		{"positive: hwmode veb", "link set dev d1 hwmode veb", ok, writeWant{sent: sent{port: "", spec: "0=2 1=0", ifindex: 4, setlinks: 1}}},
		{"positive: backup_port by name, backup_nhid hex", "link set dev d1 backup_port d2 backup_nhid 0x10", ok,
			writeWant{sent: one("34=5 44=16")}},
		{"positive: backup_nhid binary, glibc 2.38's 0b", "link set dev d1 backup_nhid 0b101", ok, writeWant{sent: one("44=5")}},
		{"positive: nobackup_port sends 0", "link set dev d1 nobackup_port", ok, writeWant{sent: one("34=0")}},
		{"positive: change is set", "link change dev d1 hairpin on", ok, writeWant{sent: one("4=1")}},
		// Negative: bridge's refusals, and the kernel's.
		{"negative: an unknown word is usage (B85)", "link set dev d1 bogus on", []Reply{cache()}, writeWant{stderr: usage, rc: 255}},
		{"negative: hairpin maybe returns -EINVAL, 234 (B84)", "link set dev d1 hairpin maybe", []Reply{cache()},
			writeWant{stderr: "Error: argument of \"hairpin\" must be one of \"off\", \"on\", not \"maybe\"\n", rc: 234}},
		{"negative: a bad state name", "link set dev d1 state bogus", []Reply{cache()},
			writeWant{stderr: "Error: invalid STP port state\n", rc: 255}},
		{"negative: no dev, after the loop (B90)", "link set cost 5", []Reply{cache()},
			writeWant{stderr: "Device is a required argument.\n", rc: 255}},
		{"negative: no such dev (B89)", "link set dev nosuch cost 5", []Reply{cache(), rep(nlErr(unix.ENODEV))},
			writeWant{stderr: "Cannot find bridge device \"nosuch\"\n", rc: 255}},
		{"negative: no such backup port (B89)", "link set dev d1 backup_port nosuch", []Reply{cache(), rep(nlErr(unix.ENODEV))},
			writeWant{stderr: "Error: device nosuch does not exist\n", rc: 255}},
		{"negative: a bad hwmode", "link set dev d1 hwmode x", []Reply{cache()},
			writeWant{stderr: "Mode argument must be \"vepa\" or \"veb\".\n", rc: 255}},
		{"negative: mcast_max_groups past s32 is invarg (B83)", "link set dev d1 mcast_max_groups 4294967295", []Reply{cache()},
			writeWant{stderr: "Error: argument \"4294967295\" is wrong: invalid mcast_max_groups\n", rc: 255}},
		{"negative: backup_nhid -1 is invarg", "link set dev d1 backup_nhid -1", []Reply{cache()},
			writeWant{stderr: "Error: argument \"-1\" is wrong: invalid backup_nhid\n", rc: 255}},
		{"negative: dev with no value", "link set dev", []Reply{cache()},
			writeWant{stderr: "Command line is not complete. Try option \"help\"\n", rc: 255}},
		{"negative: the kernel's NAK", "link set dev d1 self", []Reply{cache(), rep(nlErr(unix.EOPNOTSUPP))},
			writeWant{stderr: "RTNETLINK answers: Operation not supported\n", rc: 255, sent: sent{port: "", spec: "0=2", ifindex: 4, setlinks: 1}}},
		{"negative: the kernel's extack NAK", "link set dev d1 mab on", []Reply{cache(), rep(doneErrAck(unix.EINVAL, "MAB needs locked"))},
			writeWant{stderr: "Error: MAB needs locked.\n", rc: 255, sent: one("40=1")}},
		// Boundary: C's narrowing.
		{"boundary: mcast_router abc is atoi 0, sent (B77)", "link set dev d1 mcast_router abc", ok, writeWant{sent: one("25=0")}},
		{"boundary: mcast_router 200 is -56, dropped (B77)", "link set dev d1 mcast_router 200", ok, writeWant{sent: one("")}},
		{"boundary: mcast_router 300 is 44 (B77)", "link set dev d1 mcast_router 300", ok, writeWant{sent: one("25=44")}},
		{"boundary: cost 0 is not sent (B78)", "link set dev d1 cost 0", ok, writeWant{sent: one("")}},
		{"boundary: cost -1 is 0xffffffff (B78)", "link set dev d1 cost -1", ok, writeWant{sent: one("3=4294967295")}},
		{"boundary: priority 70000 is 4464 (B79)", "link set dev d1 priority 70000", ok, writeWant{sent: one("2=4464")}},
		{"boundary: priority 40000 is negative, dropped (B79)", "link set dev d1 priority 40000", ok, writeWant{sent: one("")}},
		{"boundary: state 200 is dropped (B80)", "link set dev d1 state 200", ok, writeWant{sent: one("")}},
		{"boundary: state 300 is 44 (B80)", "link set dev d1 state 300", ok, writeWant{sent: one("1=44")}},
		{"boundary: mcast_max_groups -1 is dropped (B83)", "link set dev d1 mcast_max_groups -1", ok, writeWant{sent: one("")}},
		{"boundary: mcast_max_groups 0x7fffffff", "link set dev d1 mcast_max_groups 0x7fffffff", ok, writeWant{sent: one("42=2147483647")}},
		// Corner.
		{"corner: hwmode after master is self alone (B81)", "link set dev d1 master hwmode vepa", ok,
			writeWant{sent: sent{port: "", spec: "0=2 1=1", ifindex: 4, setlinks: 1}}},
		{"corner: master after hwmode is both", "link set dev d1 hwmode vepa master", ok,
			writeWant{sent: sent{port: "", spec: "0=3 1=1", ifindex: 4, setlinks: 1}}},
		{"corner: nothing to set is an empty PROTINFO (B82)", "link set dev d1", ok, writeWant{sent: one("")}},
		{"corner: the later of two values wins", "link set dev d1 cost 5 cost 6", ok, writeWant{sent: one("3=6")}},
		{"corner: link s is set", "link s dev d1 hairpin on", ok, writeWant{sent: one("4=1")}},
		{"corner: the bridge itself is sent its index", "link set dev br0 self", ok,
			writeWant{sent: sent{port: "", spec: "0=2", ifindex: 3, setlinks: 1}}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := runWrite(t, tc.args, tc.replies, ""); got != tc.expected {
				t.Errorf("bridge %s\n got  %#v\n want %#v", tc.args, got, tc.expected)
			}
		})
	}
}

// doneErrAck is an NLMSG_ERROR NAK with an extack message, capped.
func doneErrAck(errno unix.Errno, msg string) Msg {
	body := cat(u32(negErrno(errno)), make([]byte, nlHeaderLen), at(unix.NLMSGERR_ATTR_MSG, append([]byte(msg), 0)...))
	return Msg{Type: unix.NLMSG_ERROR, Flags: unix.NLM_F_ACK_TLVS | unix.NLM_F_CAPPED, Body: body}
}

// TestGobridgeLinkWriteBatch is -force over a 234 line and a good one:
// the batch carries on, sends both lines' requests that were built, and
// ends rc 1 (B84); a usage line ends it (B85).
func TestGobridgeLinkWriteBatch(t *testing.T) {
	tests := []struct {
		description string
		stdin       string
		replies     []Reply
		expected    writeWant
	}{
		{"positive: two good lines, two SETLINKs", "link set dev d1 cost 5\nlink set dev d1 cost 6\n",
			[]Reply{cache(), ack(), ack()}, writeWant{sent: sent{port: "3=6", ifindex: 4, setlinks: 2}}},
		{"negative: rc 234 then a good line: carried on, rc 1 (B84)", "link set dev d1 hairpin maybe\nlink set dev d1 hairpin on\n",
			[]Reply{cache(), ack()}, writeWant{
				stderr: "Error: argument of \"hairpin\" must be one of \"off\", \"on\", not \"maybe\"\nCommand failed -:1\n",
				rc:     1, sent: sent{port: "4=1", ifindex: 4, setlinks: 1}}},
		{"boundary: a NAK then a good line: carried on, rc 1", "link set dev d1 cost 70000\nlink set dev d1 cost 6\n",
			[]Reply{cache(), rep(nlErr(unix.ERANGE)), ack()}, writeWant{
				stderr: "RTNETLINK answers: Numerical result out of range\nCommand failed -:1\n",
				rc:     1, sent: sent{port: "3=6", ifindex: 4, setlinks: 2}}},
		{"corner: usage ends the batch at once (B85)", "link set dev d1 bogus on\nlink set dev d1 hairpin on\n",
			[]Reply{cache()}, writeWant{stderr: "Usage: bridge link set…", rc: 255}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := runWrite(t, "-force -batch -", tc.replies, tc.stdin); got != tc.expected {
				t.Errorf("got  %#v\nwant %#v", got, tc.expected)
			}
		})
	}
}

// TestGobridgeMstWrite is mstWrite on scripted replies.
func TestGobridgeMstWrite(t *testing.T) {
	ok := []Reply{cache(), ack()}
	m := func(s string) sent { return sent{port: "-", mst: s, ifindex: 4, setlinks: 1} }
	req := "Device, MSTI and state are required arguments.\n"
	tests := []struct {
		description string
		args        string
		replies     []Reply
		expected    writeWant
	}{
		{"positive: a state by name", "mst set dev d1 msti 5 state forwarding", ok, writeWant{sent: m("5/3")}},
		{"positive: a state by number", "mst set dev d1 msti 5 state 3", ok, writeWant{sent: m("5/3")}},
		{"positive: words in any order", "mst set state 1 msti 7 dev d1", ok, writeWant{sent: m("7/1")}},
		{"negative: no dev", "mst set msti 5 state 3", []Reply{cache()}, writeWant{stderr: req, rc: 255}},
		{"negative: no msti", "mst set dev d1 state 3", []Reply{cache()}, writeWant{stderr: req, rc: 255}},
		{"negative: no state", "mst set dev d1 msti 5", []Reply{cache()}, writeWant{stderr: req, rc: 255}},
		{"negative: a bad state", "mst set dev d1 msti 5 state bogus", []Reply{cache()},
			writeWant{stderr: "Error: invalid STP port state\n", rc: 255}},
		{"negative: state 256 is out of bridge's range", "mst set dev d1 msti 5 state 256", []Reply{cache()},
			writeWant{stderr: "Error: invalid STP port state\n", rc: 255}},
		{"negative: a bad MSTI", "mst set dev d1 msti abc state 3", []Reply{cache()}, writeWant{stderr: "Error: invalid MSTI\n", rc: 255}},
		{"negative: no such device is nodev's text (B89)", "mst set dev nosuch msti 5 state 3", []Reply{cache(), rep(nlErr(unix.ENODEV))},
			writeWant{stderr: "Cannot find device \"nosuch\"\n", rc: 255}},
		{"negative: help", "mst set dev d1 he", []Reply{cache()}, writeWant{stderr: "Usage: bridge mst set dev DEV msti MSTI state STATE\n       bridge mst {show} [ dev DEV ]\n", rc: 255}},
		{"negative: the kernel's extack NAK", "mst set dev d1 msti 5 state 3", []Reply{cache(), rep(doneErrAck(unix.EBUSY, "bridge: MST off"))},
			writeWant{stderr: "Error: bridge: MST off.\n", rc: 255, sent: m("5/3")}},
		{"boundary: msti -1 is 65535 (B87)", "mst set dev d1 msti -1 state 3", ok, writeWant{sent: m("65535/3")}},
		{"boundary: msti 70000 is 4464 (B87)", "mst set dev d1 msti 70000 state 3", ok, writeWant{sent: m("4464/3")}},
		{"boundary: msti 4094", "mst set dev d1 msti 4094 state 3", ok, writeWant{sent: m("4094/3")}},
		{"boundary: state 255 passes bridge", "mst set dev d1 msti 5 state 255", ok, writeWant{sent: m("5/255")}},
		{"corner: an empty MSTI is sent as 0 (B86)", `mst set dev d1 msti "" state 3`, ok, writeWant{sent: m("0/3")}},
		{"corner: an empty state is an invalid MSTI (B86)", `mst set dev d1 msti 5 state ""`, []Reply{cache()},
			writeWant{stderr: "Error: invalid MSTI\n", rc: 255}},
		{"corner: an unknown word is ignored", "mst set dev d1 bogus msti 5 state 3", ok, writeWant{sent: m("5/3")}},
		{"corner: mst s is set (B88)", "mst s dev d1 msti 5 state 3", ok, writeWant{sent: m("5/3")}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := runWrite(t, tc.args, tc.replies, ""); got != tc.expected {
				t.Errorf("bridge %s\n got  %#v\n want %#v", tc.args, got, tc.expected)
			}
		})
	}
}

// TestGobridgeCNumbers pins the C number parsers the writes use: strtol,
// get_s32 and get_u32, base 0 included.
func TestGobridgeCNumbers(t *testing.T) {
	type want struct {
		v      int64
		end    int
		over   bool
		s32    int32
		s32ok  bool
		u32    uint32
		u32ok  bool
		strtol int64 // strtol(s, 10)
	}
	tests := []struct {
		description string
		in          string
		expected    want
	}{
		{"positive: decimal", "42", want{v: 42, end: 2, s32: 42, s32ok: true, u32: 42, u32ok: true, strtol: 42}},
		{"positive: hex, base 0", "0x10", want{v: 16, end: 4, s32: 16, s32ok: true, u32: 16, u32ok: true, strtol: 0}},
		{"positive: octal, base 0", "010", want{v: 8, end: 3, s32: 8, s32ok: true, u32: 8, u32ok: true, strtol: 10}},
		{"positive: binary, base 0 (glibc 2.38)", "0b10", want{v: 2, end: 4, s32: 2, s32ok: true, u32: 2, u32ok: true, strtol: 0}},
		{"positive: binary, upper-case B", "0B11", want{v: 3, end: 4, s32: 3, s32ok: true, u32: 3, u32ok: true, strtol: 0}},
		{"negative: no digits", "abc", want{}},
		{"negative: trailing junk", "5x", want{v: 5, end: 1, strtol: 5}},
		{"negative: -1 is not a u32", "-1", want{v: -1, end: 2, s32: -1, s32ok: true, strtol: -1}},
		{"boundary: MaxInt32", "2147483647", want{v: 2147483647, end: 10, s32: 2147483647, s32ok: true, u32: 2147483647, u32ok: true, strtol: 2147483647}},
		{"boundary: MaxUint32 is a u32, not an s32", "4294967295", want{v: 4294967295, end: 10, u32: 4294967295, u32ok: true, strtol: 4294967295}},
		{"boundary: past LONG_MAX saturates", "99999999999999999999", want{v: 1<<63 - 1, end: 20, over: true, strtol: 1<<63 - 1}},
		{"corner: leading space and +", " +7", want{v: 7, end: 3, s32: 7, s32ok: true, u32: 7, u32ok: true, strtol: 7}},
		{"corner: -0 is a u32", "-0", want{v: 0, end: 2, s32: 0, s32ok: true, u32: 0, u32ok: true, strtol: 0}},
		{"corner: 0x with no hex digit is 0, x left", "0x", want{v: 0, end: 1, strtol: 0}},
		{"corner: 0b with no binary digit is 0, b left", "0b2", want{v: 0, end: 1, strtol: 0}},
		{"corner: a bare 0b is 0, b left", "0b", want{v: 0, end: 1, strtol: 0}},
		{"corner: a signed binary", "-0b1", want{v: -1, end: 4, s32: -1, s32ok: true, strtol: 0}},
		{"corner: base 0 reads 0b1 as 1, base 10 as 0", "0b1", want{v: 1, end: 3, s32: 1, s32ok: true, u32: 1, u32ok: true, strtol: 0}},
		{"corner: empty", "", want{}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var got want
			got.v, got.end, got.over = strtol(tc.in, 0)
			got.s32, got.s32ok = getS32(tc.in)
			got.u32, got.u32ok = getU32(tc.in)
			got.strtol, _, _ = strtol(tc.in, 10)
			if got != tc.expected {
				t.Errorf("%q\n got  %+v\n want %+v", tc.in, got, tc.expected)
			}
		})
	}
	if !slices.Contains(xtcpnl.BridgePortStates, "blocking") || parseStpState("blocking") != 4 || parseStpState("Blocking") != -1 {
		t.Error("parseStpState is not parse_stp_state's strcmp")
	}
}

// fuzzLinkWords are the words FuzzGobridgeLinkSet draws from: every keyword
// of brlink_modify and mst_set, the values the corpus uses, and their edges.
var fuzzLinkWords = []string{
	"dev", "d1", "d2", "br0", "nosuch", "on", "off", "maybe", "", "help", "he",
	"guard", "hairpin", "fastleave", "root_block", "learning", "learning_sync", "flood", "mcast_router",
	"mcast_flood", "bcast_flood", "mcast_to_unicast", "mcast_max_groups", "cost", "priority", "state",
	"hwmode", "vepa", "veb", "self", "master", "neigh_suppress", "neigh_vlan_suppress", "neigh_forward_grat",
	"vlan_tunnel", "isolated", "locked", "mab", "backup_port", "nobackup_port", "backup_nhid", "msti",
	"forwarding", "blocking", "disabled", "0", "1", "3", "4", "5", "63", "64", "200", "255", "256", "300",
	"-1", "40000", "70000", "65535", "4294967295", "0x10", "010", "0b10", "0b2", "abc", " 7", "99999999999999999999",
}

// FuzzGobridgeLinkSet runs link set and mst set on up to 12 drawn words
// (each byte picks one; a byte past the list is a raw one-byte word), with
// every request acked: gobridge must not panic, must exit as bridge can
// (0, 1, 234 or 255), and every SETLINK it sends must decode.
//
// go test -tags gobridge_write ./internal/gobridge/ -run XXX -fuzz FuzzGobridgeLinkSet -fuzztime 60s
func FuzzGobridgeLinkSet(f *testing.F) {
	f.Add(false, []byte{0, 1, 13, 5})
	f.Add(true, []byte{0, 1, 41, 50, 25, 44})
	f.Add(false, []byte{})
	f.Add(false, []byte{0, 1, 23, 56, 24, 59, 25, 64})
	f.Add(true, []byte{41, 8, 25, 8, 0, 1})
	f.Fuzz(func(t *testing.T, mst bool, picks []byte) {
		if len(picks) > 12 {
			picks = picks[:12]
		}
		args := []string{"link", "set"}
		if mst {
			args = []string{"mst", "set"}
		}
		for _, p := range picks {
			if int(p) < len(fuzzLinkWords) {
				args = append(args, fuzzLinkWords[p])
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
			if len(r) >= nlHeaderLen && binary.LittleEndian.Uint16(r[4:6]) == unix.RTM_SETLINK {
				if _, err := xtcpnl.ParseBridgeLink(r[nlHeaderLen:]); err != nil {
					t.Fatalf("%q: a SETLINK that does not decode: %v", args, err)
				}
			}
		}
	})
}
