//go:build gobridge_write

package gobridge

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// fdbSent is what an fdb write row checks of the last NEWNEIGH or
// DELNEIGH: its type and nlmsg flags (REQUEST and ACK left out), the
// ndmsg, and its attributes as "name=value" in wire order.
type fdbSent struct {
	typ     uint16
	nlFlags uint16
	state   uint16
	flags   uint8
	ifindex int32
	attrs   string
	writes  int
}

// fdbAttrName names the NDA_* attributes fdb_modify and fdb_flush send.
var fdbAttrName = map[uint16]string{
	unix.NDA_DST: "dst", unix.NDA_LLADDR: "mac", unix.NDA_VLAN: "vlan", unix.NDA_PORT: "port",
	unix.NDA_VNI: "vni", unix.NDA_IFINDEX: "ifindex", unix.NDA_SRC_VNI: "src_vni", xtcpnl.NdaNhID: "nhid",
	xtcpnl.NdaNdmStateMask: "smask", xtcpnl.NdaNdmFlagsMask: "fmask",
}

func fdbWriteSent(t *testing.T, reqs [][]byte) fdbSent {
	t.Helper()
	var s fdbSent
	var last []byte
	for _, r := range reqs {
		if len(r) < nlHeaderLen {
			continue
		}
		switch binary.LittleEndian.Uint16(r[4:6]) {
		case unix.RTM_NEWNEIGH, unix.RTM_DELNEIGH:
			s.writes++
			last = r
		}
	}
	if last == nil {
		return s
	}
	s.typ = binary.LittleEndian.Uint16(last[4:6])
	s.nlFlags = binary.LittleEndian.Uint16(last[6:8]) &^ (unix.NLM_F_REQUEST | unix.NLM_F_ACK)
	body := last[nlHeaderLen:]
	if len(body) < xtcpnl.NdMsgSizeCst {
		t.Fatalf("short ndmsg: %d bytes", len(body))
	}
	s.ifindex = cint.Int(binary.LittleEndian.Uint32(body[4:8]))
	s.state = binary.LittleEndian.Uint16(body[8:10])
	s.flags = body[10]
	var parts []string
	walk(t, body[xtcpnl.NdMsgSizeCst:], func(raw uint16, val []byte) {
		typ := raw & xtcpnl.NlaTypeMaskCst
		switch typ {
		case xtcpnl.NdaFdbExtAttrs:
			var kids []string
			walk(t, val, func(k uint16, v []byte) {
				switch {
				case k == xtcpnl.NfeaActivityNotify && len(v) == 1:
					kids = append(kids, "notify="+strconv.Itoa(int(v[0])))
				case k == xtcpnl.NfeaDontRefresh:
					kids = append(kids, fmt.Sprintf("norefresh(%d)", len(v)))
				default:
					kids = append(kids, fmt.Sprintf("?%d", k))
				}
			})
			parts = append(parts, "ext{"+strings.Join(kids, ",")+"}")
		case unix.NDA_LLADDR, unix.NDA_DST:
			parts = append(parts, fdbAttrName[typ]+"="+hex.EncodeToString(val))
		case unix.NDA_PORT:
			parts = append(parts, "port="+strconv.FormatUint(uint64(binary.BigEndian.Uint16(val)), 10))
		default:
			n, ok := fdbAttrName[typ]
			if !ok {
				n = "?" + strconv.Itoa(int(typ))
			}
			parts = append(parts, n+"="+strconv.FormatUint(le(val), 10))
		}
	})
	s.attrs = strings.Join(parts, ",")
	return s
}

// fdbCache is ll_init_map's reply for the fdb tests: br0 (3), d1 (4), d2
// (5), vx0 (7), d5 (9), and the B115 ports pa (32768), pb (65536) and pc
// (65537).
func fdbCache() Reply {
	return rep(link(unix.AF_UNSPEC, 3, up, name("br0")), link(unix.AF_UNSPEC, 4, up, name("d1")),
		link(unix.AF_UNSPEC, 5, up, name("d2")), link(unix.AF_UNSPEC, 7, up, name("vx0")),
		link(unix.AF_UNSPEC, 9, up, name("d5")), link(unix.AF_UNSPEC, 32768, up, name("pa")),
		link(unix.AF_UNSPEC, 65536, up, name("pb")), link(unix.AF_UNSPEC, 65537, up, name("pc")), done())
}

type fdbWant struct {
	stderr string
	rc     int
	sent   fdbSent
}

type fdbRow struct {
	description string
	args        string
	replies     []Reply
	stdin       string
	expected    fdbWant
}

func runFdbTable(t *testing.T, tests []fdbRow) {
	t.Helper()
	for i := range tests {
		tc := &tests[i]
		t.Run(tc.description, func(t *testing.T) {
			src := &fakeSource{replies: tc.replies}
			var out, errb bytes.Buffer
			rc := run(config{src: src, stdin: strings.NewReader(tc.stdin), services: testServices},
				shellWords(tc.args), &out, &errb)
			if out.Len() != 0 {
				t.Errorf("stdout %q, want none", out.String())
			}
			got := fdbWant{stderr: errb.String(), rc: rc, sent: fdbWriteSent(t, src.reqs)}
			if got != tc.expected {
				t.Errorf("bridge %s\n got  %#v\n want %#v", tc.args, got, tc.expected)
			}
		})
	}
}

const (
	newneigh    = unix.RTM_NEWNEIGH
	delneigh    = unix.RTM_DELNEIGH
	createExcl  = unix.NLM_F_CREATE | unix.NLM_F_EXCL
	stPermNoarp = unix.NUD_NOARP | unix.NUD_PERMANENT // the defaults: 0x82
	stStatic    = unix.NUD_NOARP | unix.NUD_REACHABLE // static: 0x42
	mac1        = "mac=020000000001"
	fdbReqArgs  = "Device and address are required arguments.\n"
	noSuchDev   = "Cannot find device \"nosuch\"\n"
)

// TestGobridgeFdbModify is fdbModify on scripted replies: fdbCache() is
// ll_init_map, then the write's answer.
func TestGobridgeFdbModify(t *testing.T) {
	ok := []Reply{fdbCache(), ack()}
	refused := []Reply{fdbCache()}
	nosuch := []Reply{fdbCache(), rep(nlErr(unix.ENODEV))}
	add := func(state uint16, flags uint8, ifindex int32, attrs string) fdbWant {
		return fdbWant{sent: fdbSent{newneigh, createExcl, state, flags, ifindex, attrs, 1}}
	}
	d1 := func(state uint16, flags uint8, attrs string) fdbWant { return add(state, flags, 4, attrs) }
	vx := func(attrs string) fdbWant { return add(stPermNoarp, unix.NTF_SELF, 7, attrs) }
	bad := func(stderr string, rc int) fdbWant { return fdbWant{stderr: stderr, rc: rc} }
	const m = "fdb add 02:00:00:00:00:01 dev d1 master static "
	const v = "fdb add 02:00:00:00:00:01 dev vx0 dst 192.0.2.5 "
	const dst = ",dst=c0000205"
	runFdbTable(t, []fdbRow{
		// Positive.
		{"positive: the defaults are self and NOARP|PERMANENT", "fdb add 02:00:00:00:00:01 dev d1", ok, "",
			d1(stPermNoarp, unix.NTF_SELF, mac1)},
		{"positive: append", "fdb append 02:00:00:00:00:01 dev d1", ok, "",
			fdbWant{sent: fdbSent{newneigh, unix.NLM_F_CREATE | unix.NLM_F_APPEND, stPermNoarp, unix.NTF_SELF, 4, mac1, 1}}},
		{"positive: replace", "fdb replace 02:00:00:00:00:01 dev d1", ok, "",
			fdbWant{sent: fdbSent{newneigh, unix.NLM_F_CREATE | unix.NLM_F_REPLACE, stPermNoarp, unix.NTF_SELF, 4, mac1, 1}}},
		{"positive: del, delete and d are DELNEIGH with no flags", "fdb d 02:00:00:00:00:01 dev d1", ok, "",
			fdbWant{sent: fdbSent{delneigh, 0, stPermNoarp, unix.NTF_SELF, 4, mac1, 1}}},
		{"positive: a bridge static entry", m + "vlan 10", ok, "", d1(stStatic, unix.NTF_MASTER, mac1+",vlan=10")},
		{"positive: a vxlan entry in the C's order", "fdb add 02:00:00:00:00:01 dev vx0 dst 2001:db8::2 port 4790 vni 100 src_vni 200 via d5",
			ok, "", vx(mac1 + ",dst=20010db8000000000000000000000002,port=4790,vni=100,src_vni=200,ifindex=9")},
		{"positive: the ext attrs", m + "activity_notify inactive norefresh", ok, "",
			d1(stStatic, unix.NTF_MASTER, mac1+",ext{notify=3,norefresh(0)}")},
		{"positive: nhid alone", "fdb add 02:00:00:00:00:01 dev vx0 nhid 10", ok, "", vx(mac1 + ",nhid=10")},
		// Negative.
		{"negative: no dev", "fdb add 02:00:00:00:00:01", refused, "", bad(fdbReqArgs, 255)},
		{"negative: no address", "fdb add dev d1", refused, "", bad(fdbReqArgs, 255)},
		{"negative: a bad MAC", "fdb add zz:00:00:00:00:01 dev d1", refused, "", bad("Invalid mac address zz:00:00:00:00:01\n", 255)},
		{"negative: five bytes", "fdb add 02:00:00:00:00 dev d1", refused, "", bad("Invalid mac address 02:00:00:00:00\n", 255)},
		{"negative: via nosuch", "fdb add 02:00:00:00:00:01 dev d1 via nosuch", nosuch, "", bad(noSuchDev, 255)},
		{"negative: dev nosuch", "fdb add 02:00:00:00:00:01 dev nosuch", nosuch, "", bad(noSuchDev, 255)},
		{"negative: the nhid exclusion", "fdb add 02:00:00:00:00:01 dev vx0 nhid 5 dst 192.0.2.1", refused, "",
			bad("dst, port, vni are mutually exclusive with nhid\n", 255)},
		{"negative: port 65536", v + "port 65536", refused, "", bad("Error: argument \"65536\" is wrong: invalid port\n\n", 255)},
		{"negative: port 4789x is no service", v + "port 4789x", refused, "", bad("Error: argument \"4789x\" is wrong: invalid port\n\n", 255)},
		{"negative: port -1 is ULONG_MAX", v + "port -1", refused, "", bad("Error: argument \"-1\" is wrong: invalid port\n\n", 255)},
		{"negative: a tcp-only service", v + "port tcponly", refused, "", bad("Error: argument \"tcponly\" is wrong: invalid port\n\n", 255)},
		{"negative: -6 with a v4 dst exits 1", "-6 fdb add 02:00:00:00:00:01 dev vx0 dst 192.0.2.1", refused, "",
			bad("Error: inet6 address is expected rather than \"192.0.2.1\".\n", 1)},
		{"negative: -4 with a v6 dst exits 1", "-4 fdb add 02:00:00:00:00:01 dev vx0 dst 2001:db8::1", refused, "",
			bad("Error: inet address is expected rather than \"2001:db8::1\".\n", 1)},
		{"negative: dst foo exits 1", "fdb add 02:00:00:00:00:01 dev vx0 dst foo", refused, "",
			bad("Error: any valid address is expected rather than \"foo\".\n", 1)},
		{"negative: nhid abc", "fdb add 02:00:00:00:00:01 dev vx0 nhid abc", refused, "",
			bad("Error: argument \"abc\" is wrong: \"id\" value is invalid\n\n", 255)},
		{"negative: the kernel's NAK", m + "vlan 0", []Reply{fdbCache(), rep(doneErrAck(unix.EINVAL, "invalid vlan id"))}, "",
			fdbWant{stderr: "Error: invalid vlan id.\n", rc: 255, sent: fdbSent{newneigh, createExcl, stStatic, unix.NTF_MASTER, 4, mac1 + ",vlan=0", 1}}},
		// Boundary: vlan is atoi into a short (B114).
		{"boundary: vlan 65535 is -1, so none", m + "vlan 65535", ok, "", d1(stStatic, unix.NTF_MASTER, mac1)},
		{"boundary: vlan 70000 is 4464", m + "vlan 70000", ok, "", d1(stStatic, unix.NTF_MASTER, mac1+",vlan=4464")},
		{"boundary: vlan 4095 is sent", m + "vlan 4095", ok, "", d1(stStatic, unix.NTF_MASTER, mac1+",vlan=4095")},
		{"boundary: vlan -1 is none", m + "vlan -1", ok, "", d1(stStatic, unix.NTF_MASTER, mac1)},
		{"boundary: vlan abc is 0", m + "vlan abc", ok, "", d1(stStatic, unix.NTF_MASTER, mac1+",vlan=0")},
		// Boundary: port (B119).
		{"boundary: port 0 is not sent", v + "port 0", ok, "", vx(mac1 + dst)},
		{"boundary: port \"\" is 0", v + "port ''", ok, "", vx(mac1 + dst)},
		{"boundary: port 0x12b5 is base 0", v + "port 0x12b5", ok, "", vx(mac1 + dst + ",port=4789")},
		{"boundary: port 011 is octal", v + "port 011", ok, "", vx(mac1 + dst + ",port=9")},
		{"boundary: port vxlan from the services file", v + "port vxlan", ok, "", vx(mac1 + dst + ",port=4789")},
		{"boundary: port domain, its udp line", v + "port domain", ok, "", vx(mac1 + dst + ",port=53")},
		{"boundary: an alias, htons keeping 16 bits", v + "port wrapped", ok, "", vx(mac1 + dst + ",port=4464")},
		{"boundary: port 65535", v + "port 65535", ok, "", vx(mac1 + dst + ",port=65535")},
		// Boundary: vni (B125).
		{"boundary: vni 16777215", v + "vni 16777215", ok, "", vx(mac1 + dst + ",vni=16777215")},
		{"boundary: vni 16777216", v + "vni 16777216", refused, "", bad("Error: argument \"16777216\" is wrong: invalid VNI\n\n", 255)},
		{"boundary: vni 0x10 is 16", v + "vni 0x10", ok, "", vx(mac1 + dst + ",vni=16")},
		{"boundary: vni 08 is bad octal", v + "vni 08", refused, "", bad("Error: argument \"08\" is wrong: invalid VNI\n\n", 255)},
		{"boundary: vni \"\" sends 0", v + "vni ''", ok, "", vx(mac1 + dst + ",vni=0")},
		{"boundary: src_vni 16777216", v + "src_vni 16777216", refused, "",
			bad("Error: argument \"16777216\" is wrong: invalid src VNI\n\n", 255)},
		// Corner: the MAC (B123).
		{"corner: trailing text is ignored", "fdb add 02:00:00:00:00:01:99 dev d1", ok, "", d1(stPermNoarp, unix.NTF_SELF, mac1)},
		{"corner: a sign, -1 is ff", "fdb add -1:0:0:0:0:1 dev d1", ok, "", d1(stPermNoarp, unix.NTF_SELF, "mac=ff0000000001")},
		{"corner: 100 keeps its low byte", "fdb add 100:0:0:0:0:1 dev d1", ok, "", d1(stPermNoarp, unix.NTF_SELF, "mac=000000000001")},
		{"corner: 0x is taken", "fdb add 0x02:0:0:0:0:1 dev d1", ok, "", d1(stPermNoarp, unix.NTF_SELF, mac1)},
		// Corner: the states OR together (B124).
		{"corner: static dynamic is REACHABLE", "fdb add 02:00:00:00:00:01 dev d1 static dynamic", ok, "",
			d1(unix.NUD_REACHABLE, unix.NTF_SELF, mac1)},
		{"corner: local dynamic is PERMANENT|REACHABLE", "fdb add 02:00:00:00:00:01 dev d1 local dynamic", ok, "",
			d1(unix.NUD_PERMANENT|unix.NUD_REACHABLE, unix.NTF_SELF, mac1)},
		// Corner: the prefixes (B124).
		{"corner: s is static", "fdb add 02:00:00:00:00:01 dev d1 m s", ok, "", d1(stStatic, unix.NTF_MASTER, mac1)},
		{"corner: sti is sticky", "fdb add 02:00:00:00:00:01 dev d1 m sti", ok, "",
			d1(stPermNoarp, unix.NTF_MASTER|xtcpnl.NtfSticky, mac1)},
		{"corner: v 10 is vlan", "fdb add 02:00:00:00:00:01 dev d1 m v 10", ok, "", d1(stPermNoarp, unix.NTF_MASTER, mac1+",vlan=10")},
		{"corner: e is extern_learn, r router, u use", "fdb add 02:00:00:00:00:01 dev d1 e r u", ok, "",
			d1(stPermNoarp, unix.NTF_SELF|unix.NTF_EXT_LEARNED|unix.NTF_ROUTER|unix.NTF_USE, mac1)},
		{"corner: h is usage", "fdb add 02:00:00:00:00:01 dev d1 h", refused, "", bad(fdbUsageText, 255)},
		{"corner: to help is usage", "fdb add dev d1 to help", refused, "", bad(fdbUsageText, 255)},
		{"corner: to is optional", "fdb add to 02:00:00:00:00:01 dev d1", ok, "", d1(stPermNoarp, unix.NTF_SELF, mac1)},
		// Corner: duplicates.
		{"corner: a second vlan", m + "vlan 10 vlan 20", refused, "",
			bad("Error: either \"vlan\" is duplicate, or \"vlan\" is garbage.\n", 255)},
		{"corner: a negative vlan reads as unset", m + "vlan 65535 vlan 20", ok, "", d1(stStatic, unix.NTF_MASTER, mac1+",vlan=20")},
		{"corner: an unknown word is the address", "fdb add dev d1 slef 02:00:00:00:00:01", refused, "",
			bad("Error: either \"to\" is duplicate, or \"02:00:00:00:00:01\" is garbage.\n", 255)},
		{"corner: a second dst", v + "dst 192.0.2.6", refused, "",
			bad("Error: either \"dst\" is duplicate, or \"192.0.2.6\" is garbage.\n", 255)},
		{"corner: the last dev wins", "fdb add 02:00:00:00:00:01 dev d2 dev d1", ok, "", d1(stPermNoarp, unix.NTF_SELF, mac1)},
		// Corner: the empty DST (B121).
		{"corner: dst any is a 0-byte DST", "fdb add 02:00:00:00:00:01 dev vx0 dst any", ok, "", vx(mac1 + ",dst=")},
		{"corner: -4 dst default is 4 zero bytes", "-4 fdb add 02:00:00:00:00:01 dev vx0 dst default", ok, "",
			vx(mac1 + ",dst=00000000")},
		{"corner: -6 dst default is 16 zero bytes", "-6 fdb add 02:00:00:00:00:01 dev vx0 dst default", ok, "",
			vx(mac1 + ",dst=00000000000000000000000000000000")},
		// Corner: zero values are not sent (B120).
		{"corner: nhid 0 and port 0 pass the exclusion and send nothing", "fdb add 02:00:00:00:00:01 dev vx0 nhid 0 port 0", ok, "",
			vx(mac1)},
		{"corner: nhid 5 via d5 passes the client", "fdb add 02:00:00:00:00:01 dev vx0 nhid 5 via d5", ok, "",
			vx(mac1 + ",nhid=5,ifindex=9")},
		{"corner: notify 2 alone", m + "inactive", ok, "", d1(stStatic, unix.NTF_MASTER, mac1+",ext{notify=2}")},
		{"corner: norefresh alone", m + "norefresh", ok, "", d1(stStatic, unix.NTF_MASTER, mac1+",ext{norefresh(0)}")},
		// Corner: batches (B122).
		{"corner: via nosuch ends a -force batch", "-force -batch -",
			[]Reply{fdbCache(), rep(nlErr(unix.ENODEV))},
			"fdb add 02:00:00:00:00:01 dev d1 via nosuch\nfdb add 02:00:00:00:00:02 dev d1\n",
			bad(noSuchDev, 255)},
		{"corner: dev nosuch lets -force carry on", "-force -batch -",
			[]Reply{fdbCache(), rep(nlErr(unix.ENODEV)), ack()},
			"fdb add 02:00:00:00:00:01 dev nosuch\nfdb add 02:00:00:00:00:02 dev d1\n",
			fdbWant{stderr: noSuchDev + "Command failed -:1\n", rc: 1,
				sent: fdbSent{newneigh, createExcl, stPermNoarp, unix.NTF_SELF, 4, "mac=020000000002", 1}}},
	})
}

// fdbUsageText is fdbUsage's text, read from the untagged code.
var fdbUsageText = func() string {
	var b bytes.Buffer
	r := &runner{stderr: &b}
	if r.fdbUsage() == nil {
		panic("fdbUsage returned nil")
	}
	return b.String()
}()

// TestGobridgeFdbFlush is fdbFlush on scripted replies.
func TestGobridgeFdbFlush(t *testing.T) {
	ok := []Reply{fdbCache(), ack()}
	refused := []Reply{fdbCache()}
	flush := func(state uint16, flags uint8, attrs string) fdbWant {
		return fdbWant{sent: fdbSent{delneigh, unix.NLM_F_BULK, state, flags, 3, attrs, 1}}
	}
	bad := func(stderr string, rc int) fdbWant { return fdbWant{stderr: stderr, rc: rc} }
	const f = "fdb flush dev br0 "
	runFdbTable(t, []fdbRow{
		// Positive.
		{"positive: the minimum", "fdb flush dev br0", ok, "", flush(0, unix.NTF_SELF, "")},
		{"positive: brport, vlan and master", f + "brport d1 vlan 10 master", ok, "", flush(0, unix.NTF_MASTER, "ifindex=4,vlan=10")},
		{"positive: static", f + "static", ok, "", flush(unix.NUD_NOARP, unix.NTF_SELF, "smask=192")},
		{"positive: nopermanent", f + "nopermanent", ok, "", flush(0, unix.NTF_SELF, "smask=128")},
		{"positive: nodynamic", f + "nodynamic", ok, "", flush(unix.NUD_NOARP, unix.NTF_SELF, "smask=64")},
		{"positive: the flag words", f + "sticky noextern_learn added_by_user", ok, "",
			flush(0, unix.NTF_SELF|xtcpnl.NtfSticky|unix.NTF_USE, "fmask=81")},
		{"positive: the vxlan filters in the C's order", "fdb flush dev vx0 dst 192.0.2.1 port 4790 vni 200 nhid 10 src_vni 300", ok, "",
			fdbWant{sent: fdbSent{delneigh, unix.NLM_F_BULK, 0, unix.NTF_SELF, 7, "src_vni=300,nhid=10,vni=200,port=4790,dst=c0000201", 1}}},
		// Negative.
		{"negative: dev is required", "fdb flush brport d1", refused, "", bad("Device is a required argument.\n", 255)},
		{"negative: no such bridge", "fdb flush dev nosuch", []Reply{fdbCache(), rep(nlErr(unix.ENODEV))}, "",
			bad("Cannot find bridge device \"nosuch\"\n", 255)},
		{"negative: no such port", f + "brport nosuch", []Reply{fdbCache(), rep(nlErr(unix.ENODEV))}, "",
			bad("Cannot find bridge port device \"nosuch\"\n", 255)},
		{"negative: an unknown word", f + "bogus", refused, "", bad("bridge fdb: unknown command \"bogus\"?\n"+fdbUsageText, 255)},
		{"negative: nhid abc is nid", f + "nhid abc", refused, "", bad("Error: argument \"abc\" is wrong: \"nid\" value is invalid\n\n", 255)},
		// Boundary: vlan is a short (B116).
		{"boundary: vlan 4096", f + "vlan 4096", refused, "", bad("Invalid VLAN ID \"4096\"\n", 255)},
		{"boundary: vlan 70000 prints 4464", f + "vlan 70000", refused, "", bad("Invalid VLAN ID \"4464\"\n", 255)},
		{"boundary: vlan 65535 is no filter", f + "vlan 65535 static", ok, "", flush(unix.NUD_NOARP, unix.NTF_SELF, "smask=192")},
		{"boundary: vlan -5 is no filter", f + "vlan -5", ok, "", flush(0, unix.NTF_SELF, "")},
		{"boundary: vlan 0 is sent", f + "vlan 0", ok, "", flush(0, unix.NTF_SELF, "vlan=0")},
		// Boundary: brport's ifindex is a short (B115).
		{"boundary: 32768 sends no IFINDEX", f + "brport pa static", ok, "", flush(unix.NUD_NOARP, unix.NTF_SELF, "smask=192")},
		{"boundary: 65536 is 0", f + "brport pb", refused, "", bad("Cannot find bridge port device \"pb\"\n", 255)},
		{"boundary: 65537 is 1", f + "brport pc", ok, "", flush(0, unix.NTF_SELF, "ifindex=1")},
		// Corner.
		{"corner: help swallows the next word (B117)", f + "help permanent", ok, "", flush(0, unix.NTF_SELF, "")},
		{"corner: help with nothing to swallow", f + "help", refused, "", bad("Command line is not complete. Try option \"help\"\n", 255)},
		{"corner: permanent dynamic keeps PERMANENT (B118)", f + "permanent dynamic", ok, "",
			flush(unix.NUD_PERMANENT, unix.NTF_SELF, "smask=192")},
		{"corner: dynamic permanent, the same bytes", f + "dynamic permanent", ok, "",
			flush(unix.NUD_PERMANENT, unix.NTF_SELF, "smask=192")},
		{"corner: a second brport", f + "brport d1 brport d2", refused, "",
			bad("Error: either \"brport\" is duplicate, or \"brport\" is garbage.\n", 255)},
		{"corner: a second vlan", f + "vlan 1 vlan 2", refused, "",
			bad("Error: either \"vlan\" is duplicate, or \"vlan\" is garbage.\n", 255)},
		{"corner: a second dst", "fdb flush dev vx0 dst 192.0.2.1 dst 192.0.2.2", refused, "",
			bad("Error: either \"dst\" is duplicate, or \"192.0.2.2\" is garbage.\n", 255)},
		{"corner: flush is exact", "fdb fl dev br0", refused, "", bad("Command \"fl\" is unknown, try \"bridge fdb help\".\n", 255)},
		{"corner: norouter masks ROUTER", f + "norouter", ok, "", flush(0, unix.NTF_SELF, "fmask=128")},
	})
}

// TestGobridgeGetServByName is getservbyname(name, "udp") over the fixture.
func TestGobridgeGetServByName(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "services")
	// NixOS's /etc/services is a symlink into the store (29L).
	linked := filepath.Join(t.TempDir(), "services")
	if err := os.Symlink(testServices, linked); err != nil {
		t.Fatal(err)
	}
	type want struct {
		port uint16
		ok   bool
	}
	tests := []struct {
		description string
		file, name  string
		expected    want
	}{
		{"positive: vxlan", testServices, "vxlan", want{4789, true}},
		{"positive: domain's udp line, after its tcp one", testServices, "domain", want{53, true}},
		{"negative: a tcp-only service", testServices, "tcponly", want{0, false}},
		{"negative: no such service", testServices, "nosuch", want{0, false}},
		{"boundary: a port past 16 bits keeps its low bits", testServices, "bigport", want{4464, true}},
		{"corner: an alias matches", testServices, "wrapped", want{4464, true}},
		{"corner: a malformed port is skipped", testServices, "broken", want{0, false}},
		{"corner: a missing file finds nothing", missing, "vxlan", want{0, false}},
		{"corner: a symlink to the file is followed", linked, "vxlan", want{4789, true}},
		{"corner: a comment's words are no aliases", testServices, "Remote", want{0, false}},
	}
	for i := range tests {
		tc := &tests[i]
		t.Run(tc.description, func(t *testing.T) {
			r := &runner{services: tc.file}
			p, ok := r.getServByName(tc.name, "udp")
			if got := (want{p, ok}); got != tc.expected {
				t.Errorf("getservbyname(%q) = %+v, want %+v", tc.name, got, tc.expected)
			}
		})
	}
}

// TestGobridgeFdbWrite730 replays 7_3_0's fdbbr and fdbvx (bridge fdb add,
// append, replace and del on kernel 7.3.0, V133's extra replay): every
// request byte for byte, and stdout, stderr and rc as bridge's.
func TestGobridgeFdbWrite730(t *testing.T) {
	want := map[string]int{"fdbbr": 99, "fdbvx": 100}
	for name, n := range want {
		base, err := filepath.Abs("../../pkg/xtcpnl/testdata/7_3_0/ws/" + name)
		if err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(base)
		if err != nil {
			t.Fatal(err)
		}
		rows := 0
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(base, e.Name())
			c := readCmdJSON(t, dir)
			rows++
			t.Run(name+"/"+e.Name(), func(t *testing.T) { replayCorpusRow(t, dir, c) })
		}
		if rows != n {
			t.Errorf("%s: %d rows, want %d", name, rows, n)
		}
	}
}

// fuzzFdbWords are the words FuzzGobridgeFdbWrite draws from: every
// fdb_modify and fdb_flush keyword, the fixture's devices, and numbers,
// MACs and addresses at and past their edges.
var fuzzFdbWords = []string{
	"dev", "d1", "br0", "vx0", "nosuch", "02:00:00:00:00:01", "zz:00", "-1:0:0:0:0:1", "to", "help", "h",
	"dst", "192.0.2.1", "2001:db8::1", "any", "default", "foo", "nhid", "port", "vxlan", "4789x", "vni", "src_vni",
	"via", "d5", "self", "master", "m", "router", "local", "permanent", "temp", "static", "s", "dynamic", "vlan", "v",
	"use", "extern_learn", "sticky", "sti", "activity_notify", "inactive", "norefresh", "brport", "pa", "pb", "pc",
	"nopermanent", "nostatic", "nodynamic", "added_by_user", "noadded_by_user", "noextern_learn", "nosticky",
	"offloaded", "nooffloaded", "norouter", "0", "1", "10", "4094", "4095", "4096", "65535", "65536", "70000",
	"-1", "-5", "abc", "0x10", "011", "08", "16777215", "16777216", "4294967295", "", "-4", "-6",
}

// FuzzGobridgeFdbWrite drives fdbModify and fdbFlush with up to 12 words:
// no panic, rc 0, 1 or 255, and every NEWNEIGH or DELNEIGH it lays out is
// admitted and decodes with ParseNeigh.
func FuzzGobridgeFdbWrite(f *testing.F) {
	f.Add(uint8(0), []byte{0, 1, 5})         // fdb add dev d1 MAC
	f.Add(uint8(4), []byte{0, 2})            // fdb flush dev br0
	f.Add(uint8(0), []byte{0, 3, 5, 11, 12}) // vxlan dst
	f.Add(uint8(4), []byte{0, 2, 44, 45})    // flush brport pa
	f.Add(uint8(1), []byte{0, 1, 5, 35, 66}) // vlan 65535
	f.Fuzz(func(t *testing.T, sub uint8, picks []byte) {
		if len(picks) > 12 {
			picks = picks[:12]
		}
		args := []string{"fdb", []string{"add", "append", "replace", "del", "flush", "a", "d"}[int(sub)%7]}
		for _, p := range picks {
			if int(p) < len(fuzzFdbWords) {
				args = append(args, fuzzFdbWords[p])
			} else {
				args = append(args, string([]byte{p}))
			}
		}
		replies := make([]Reply, 0, 4)
		replies = append(replies, fdbCache(), rep(nlErr(unix.ENODEV)), rep(nlErr(unix.ENODEV)), ack())
		src := &fakeSource{replies: replies}
		var stdout, stderr bytes.Buffer
		switch rc := run(config{src: src, services: testServices}, args, &stdout, &stderr); rc {
		case 0, 1, 255:
		default:
			t.Fatalf("%q: rc %d; stderr %q", args, rc, stderr.String())
		}
		for _, r := range src.reqs {
			if len(r) < nlHeaderLen {
				continue
			}
			typ := binary.LittleEndian.Uint16(r[4:6])
			if typ != unix.RTM_NEWNEIGH && typ != unix.RTM_DELNEIGH {
				continue
			}
			if !xtcpnl.IsAdmittedWriteType(typ) {
				t.Fatalf("%q: a write the gate does not admit", args)
			}
			if _, err := xtcpnl.ParseNeigh(r[nlHeaderLen:]); err != nil {
				t.Fatalf("%q: an fdb write that does not decode: %v", args, err)
			}
		}
	})
}
