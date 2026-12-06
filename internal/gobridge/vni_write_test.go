//go:build gobridge_write

package gobridge

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// vniSent is what a vni write row checks of the last write: its type, the
// ifindex, and its nests as "child,child|child" in wire order. A child is
// "sN" (START), "eN" (END) or "gTYPE:hex" (the group, type 0 for an
// AF_UNSPEC address). An empty nest is "".
type vniSent struct {
	typ     uint16
	ifindex uint32
	body    string
	writes  int
}

func vniWriteSent(t *testing.T, reqs [][]byte) vniSent {
	t.Helper()
	var s vniSent
	var last []byte
	for _, r := range reqs {
		if len(r) < nlHeaderLen {
			continue
		}
		switch binary.LittleEndian.Uint16(r[4:6]) {
		case unix.RTM_NEWTUNNEL, unix.RTM_DELTUNNEL:
			s.writes++
			last = r
		}
	}
	if last == nil {
		return s
	}
	s.typ = binary.LittleEndian.Uint16(last[4:6])
	body := last[nlHeaderLen:]
	s.ifindex = binary.LittleEndian.Uint32(body[4:8])
	var nests []string
	walk(t, body[xtcpnl.TunnelMsgSizeCst:], func(raw uint16, nest []byte) {
		if raw&xtcpnl.NlaTypeMaskCst != xtcpnl.VxlanVnifilterEntry {
			nests = append(nests, fmt.Sprintf("?%d", raw))
			return
		}
		var kids []string
		walk(t, nest, func(typ uint16, val []byte) {
			switch typ {
			case xtcpnl.VxlanVnifilterEntryStart:
				kids = append(kids, "s"+strconv.FormatUint(le(val), 10))
			case xtcpnl.VxlanVnifilterEntryEnd:
				kids = append(kids, "e"+strconv.FormatUint(le(val), 10))
			default:
				kids = append(kids, fmt.Sprintf("g%d:%s", typ, hex.EncodeToString(val)))
			}
		})
		nests = append(nests, strings.Join(kids, ","))
	})
	s.body = strings.Join(nests, "|")
	return s
}

// vniCache is ll_init_map's reply for the vni tests: vx0 (10), vx1 (11) and
// d1 (4), a dummy (vni_modify never checks the type, B89).
func vniCache() Reply {
	return rep(link(unix.AF_UNSPEC, 10, up, name("vx0")), link(unix.AF_UNSPEC, 11, up, name("vx1")),
		link(unix.AF_UNSPEC, 4, up, name("d1")), done())
}

type vniWant struct {
	stderr string
	rc     int
	sent   vniSent
}

func runVniWrite(t *testing.T, args string, replies []Reply, stdin string) vniWant {
	t.Helper()
	src := &fakeSource{replies: replies}
	var out, errb bytes.Buffer
	rc := run(config{src: src, stdin: strings.NewReader(stdin)}, shellWords(args), &out, &errb)
	if out.Len() != 0 {
		t.Errorf("stdout %q, want none", out.String())
	}
	return vniWant{stderr: errb.String(), rc: rc, sent: vniWriteSent(t, src.reqs)}
}

type vniRow struct {
	description string
	args        string
	replies     []Reply
	expected    vniWant
}

const (
	vniReqArgs = "Device and VNI ID are required arguments.\n"
	newtunnel  = unix.RTM_NEWTUNNEL
	deltunnel  = unix.RTM_DELTUNNEL
)

// TestGobridgeVniModify is vniModify on scripted replies: vniCache() is
// ll_init_map (vx0 10, vx1 11, d1 4), then the write's answer. The group
// 239.1.1.1 is ef010101 under type 3 (GROUP); a v6 group is type 4 (GROUP6).
func TestGobridgeVniModify(t *testing.T) {
	ok := []Reply{vniCache(), ack()}
	refused := []Reply{vniCache()}
	add := func(body string) vniWant { return vniWant{sent: vniSent{newtunnel, 10, body, 1}} }
	del := func(body string) vniWant { return vniWant{sent: vniSent{deltunnel, 10, body, 1}} }
	bad := func(stderr string, rc int) vniWant { return vniWant{stderr: stderr, rc: rc} }
	g4 := "g3:ef010101"
	runVniTable(t, []vniRow{
		// Positive.
		{"positive: add one vni", "vni add dev vx0 vni 10", ok, add("s10")},
		{"positive: delete a range", "vni del dev vx0 vni 10-20", ok, del("s10,e20")},
		{"positive: the delete word", "vni delete dev vx0 vni 10", ok, del("s10")},
		{"positive: a list with a group in each nest", "vni add dev vx0 vni 10,20-22 group 239.1.1.1", ok,
			add("s10," + g4 + "|s20,e22," + g4)},
		{"positive: a v6 remote is GROUP6", "vni add dev vx0 vni 10 remote 2001:db8::2", ok,
			add("s10,g4:20010db8000000000000000000000002")},
		{"positive: keyword order is the same bytes", "vni add vni 10 group 239.1.1.1 dev vx0", ok, add("s10," + g4)},
		// Negative: bridge's refusals, and the kernel's.
		{"negative: no vni", "vni add dev vx0", refused, bad(vniReqArgs, 255)},
		{"negative: no dev", "vni add vni 10", refused, bad(vniReqArgs, 255)},
		{"negative: no such device", "vni add dev nosuch vni 10", []Reply{vniCache(), rep(nlErr(unix.ENODEV))},
			bad("Cannot find vxlan device \"nosuch\"\n", 255)},
		{"negative: a non-multicast group", "vni add dev vx0 vni 10 group 10.0.0.1", refused,
			bad("Error: argument \"10.0.0.1\" is wrong: invalid group address\n", 255)},
		{"negative: a bad address exits 1 (B112)", "vni add dev vx0 vni 10 remote foo", refused,
			bad("Error: any valid address is expected rather than \"foo\".\n", 1)},
		{"negative: a second vni is duparg", "vni add dev vx0 vni 10 vni 20", refused,
			bad("Error: duplicate \"vni\": \"20\" is the second value.\n", 255)},
		{"negative: group then remote is duparg destination", "vni add dev vx0 vni 10 group 239.1.1.1 remote 10.0.0.2", refused,
			bad("Error: duplicate \"destination\": \"10.0.0.2\" is the second value.\n", 255)},
		{"negative: the kernel's extack NAK", "vni add dev vx0 vni 0",
			[]Reply{vniCache(), rep(doneErrAck(unix.EINVAL, "vni start nor end found in vni entry"))},
			vniWant{stderr: "Error: vni start nor end found in vni entry.\n", rc: 255, sent: vniSent{newtunnel, 10, "s0", 1}}},
		// Boundary: atoi into a __u32 (B107).
		{"boundary: vni 0 sends START 0", "vni add dev vx0 vni 0", ok, add("s0")},
		{"boundary: vni abc is 0", "vni add dev vx0 vni abc", ok, add("s0")},
		{"boundary: vni 10abc is 10", "vni add dev vx0 vni 10abc", ok, add("s10")},
		{"boundary: vni 16777216 is accepted (K45)", "vni add dev vx0 vni 16777216", ok, add("s16777216")},
		{"boundary: vni 4294967295 is 0xffffffff", "vni add dev vx0 vni 4294967295", ok, add("s4294967295")},
		{"boundary: vni 4294967296 wraps to 0", "vni add dev vx0 vni 4294967296", ok, add("s0")},
		{"boundary: a huge vni clamps to 0xffffffff (K52)", "vni add dev vx0 vni 99999999999999999999", ok, add("s4294967295")},
		// Boundary: ranges (END only when non-zero, B108).
		{"boundary: 10-0 is START 10 only", "vni add dev vx0 vni 10-0", ok, add("s10")},
		{"boundary: 10- is START 10 only", "vni add dev vx0 vni 10-", ok, add("s10")},
		{"boundary: 20-10 is sent reversed", "vni add dev vx0 vni 20-10", ok, add("s20,e10")},
		{"boundary: 10-20-30 is 10-20", "vni add dev vx0 vni 10-20-30", ok, add("s10,e20")},
		{"boundary: -5 is 0-5", "vni add dev vx0 vni -5", ok, add("s0,e5")},
		{"boundary: a negative overflow END is LONG_MIN, (int) 0, so not sent", "vni add dev vx0 vni 10--99999999999999999999", ok, add("s10")},
		{"boundary: a positive overflow END clamps to 0xffffffff", "vni add dev vx0 vni 10-99999999999999999999", ok, add("s10,e4294967295")},
		// Corner.
		{"corner: remote any is a type-0 attribute (B111)", "vni add dev vx0 vni 10 remote any", ok, add("s10,g0:")},
		{"corner: remote 0.0.0.0 sends GROUP 0.0.0.0", "vni add dev vx0 vni 10 remote 0.0.0.0", ok, add("s10,g3:00000000")},
		{"corner: an empty list sends no nests (B109)", "vni add dev vx0 vni ,", ok, vniWant{sent: vniSent{newtunnel, 10, "", 1}}},
		{"corner: a bad address comes before the required check (B113)", "vni add group foo", refused,
			bad("Error: any valid address is expected rather than \"foo\".\n", 1)},
		{"corner: an unknown word is skipped", "vni add dev vx0 vni 10 grup 239.1.1.1", ok, add("s10")},
		{"corner: help anywhere is usage", "vni add dev vx0 vni 10 help", refused, vniWant{stderr: vniUsageText, rc: 255}},
	})
}

// vniUsageText is bridge vni usage (vni.c:33-37).
const vniUsageText = "Usage: bridge vni { add | del } vni VNI\n" +
	"\t\t[ { group | remote } IP_ADDRESS ]\n" +
	"\t\tdev DEV\n" +
	"       bridge vni { show } [ dev DEV ]\n" +
	"\n" +
	"Where:\tVNI\t:= 0-16777215\n"

func runVniTable(t *testing.T, tests []vniRow) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := runVniWrite(t, tc.args, tc.replies, ""); got != tc.expected {
				t.Errorf("bridge %s\n got  %#v\n want %#v", tc.args, got, tc.expected)
			}
		})
	}
}

// vniList is first..first+n-1 joined by commas, each a single vni.
func vniList(first, n int) string {
	vs := make([]string, n)
	for i := range vs {
		vs[i] = strconv.Itoa(first + i)
	}
	return strings.Join(vs, ",")
}

// TestGobridgeVniBound is B110's byte budget: 83 single-vni items fit, 84-90
// drop a child each (an empty nest and a "bound of 1024" line), and from 91
// the nest header overflows req and bridge aborts (rc 134), which gobridge
// reproduces rather than corrupting memory.
func TestGobridgeVniBound(t *testing.T) {
	const bound1024 = "addattr_l ERROR: message exceeded bound of 1024\n"
	const bound1048 = "addattr_l ERROR: message exceeded bound of 1048\n"
	const noVni = "Error: vni start nor end found in vni entry.\n"
	tests := []struct {
		description string
		n           int
		suffix      string // words after the vni list
		replies     []Reply
		wantRC      int
		wantStderr  string
		wantNests   int
		wantFull    int    // nests with a START
		wantLast    string // the last nest's children, as vniWriteSent renders them
	}{
		{"boundary: 83 items all fit", 83, "", []Reply{vniCache(), ack()}, 0, "", 83, 83, "s182"},
		{"boundary: 84 items drop one child", 84, "", []Reply{vniCache(), rep(doneErrAck(unix.EINVAL, "vni start nor end found in vni entry"))},
			255, bound1024 + noVni, 84, 83, ""},
		{"boundary: 90 items drop seven", 90, "", []Reply{vniCache(), rep(doneErrAck(unix.EINVAL, "vni start nor end found in vni entry"))},
			255, strings.Repeat(bound1024, 7) + noVni, 90, 83, ""},
		{"corner: 91 items overflow req and abort (rc 134)", 91, "",
			[]Reply{vniCache(), rep(doneErrAck(unix.EINVAL, "vni start nor end found in vni entry"))},
			134, strings.Repeat(bound1024, 7) + bound1048 + bound1024 + noVni + "*** stack smashing detected ***: terminated\n", 90, 83, ""},
		{"boundary: 62 items with remote any all fit (16 bytes a nest)", 62, " remote any", []Reply{vniCache(), ack()},
			0, "", 62, 62, "s161,g0:"},
		{"corner: at 63 START is refused but the 4-byte type-0 group still fits (1024 bytes)", 63, " remote any",
			[]Reply{vniCache(), ack()}, 0, bound1024, 63, 62, "g0:"},
		{"corner: at 64 START and the group are each refused, each with its line (63's START too)", 64, " remote any",
			[]Reply{vniCache(), ack()}, 0, strings.Repeat(bound1024, 3), 64, 62, ""},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got := runVniWrite(t, "vni add dev vx0 vni "+vniList(100, tc.n)+tc.suffix, tc.replies, "")
			if got.rc != tc.wantRC {
				t.Errorf("rc %d, want %d", got.rc, tc.wantRC)
			}
			if got.stderr != tc.wantStderr {
				t.Errorf("stderr\n got  %q\n want %q", got.stderr, tc.wantStderr)
			}
			nests := 0
			if got.sent.body != "" {
				nests = strings.Count(got.sent.body, "|") + 1
			}
			full := 0
			for _, nest := range strings.Split(got.sent.body, "|") {
				if strings.HasPrefix(nest, "s") {
					full++
				}
			}
			if nests != tc.wantNests || full != tc.wantFull {
				t.Errorf("%d nests (%d full), want %d (%d full): %q", nests, full, tc.wantNests, tc.wantFull, got.sent.body)
			}
			all := strings.Split(got.sent.body, "|")
			if last := all[len(all)-1]; last != tc.wantLast {
				t.Errorf("last nest %q, want %q", last, tc.wantLast)
			}
		})
	}
}

// fuzzVniWords are the vni writes' keywords and the values their parse reads:
// dev names, vni lists and ranges (bounded so no wide range is ever built,
// K45/K52), group and remote addresses, and the words that end or skip.
var fuzzVniWords = []string{
	"dev", "vx0", "vx1", "nosuch", "vni", "group", "remote", "help", "h",
	"0", "1", "10", "10-20", "20-10", "10-0", "10-", "-5", "10,20,30", "10,20-22,30", "10,,20",
	"16777215", "16777216", "4294967295", "4294967296", "abc", "10abc", "+10", ",",
	"239.1.1.1", "ff05::1", "10.0.0.2", "2001:db8::2", "any", "all", "default", "0.0.0.0", "::", "foo", "10.2",
}

// FuzzGobridgeVniWrite draws add, del or delete and up to ten words, and
// checks vniModify never panics, its rc is one bridge gives (0, 1, 134 for
// the B110 abort, or 255), and every request it builds is an admitted write
// that ParseTunnelMsg decodes.
func FuzzGobridgeVniWrite(f *testing.F) {
	f.Add(uint8(0), []byte{0, 1, 9, 2}) // vni add dev vx0 vni 10
	f.Add(uint8(1), []byte{0, 1, 9, 3}) // vni del dev vx0 vni 10-20
	f.Add(uint8(2), []byte{0, 1, 9, 2}) // vni delete dev vx0 vni 10
	f.Add(uint8(0), []byte{0, 1, 9, 18, 5, 28})
	f.Add(uint8(0), []byte{0, 1, 9, 2, 6, 33}) // remote any (type 0)
	f.Fuzz(func(t *testing.T, sub uint8, picks []byte) {
		if len(picks) > 10 {
			picks = picks[:10]
		}
		args := []string{"vni", []string{"add", "del", "delete"}[sub%3]}
		for _, p := range picks {
			if int(p) < len(fuzzVniWords) {
				args = append(args, fuzzVniWords[p])
			} else {
				args = append(args, string([]byte{p}))
			}
		}
		replies := make([]Reply, 0, 3)
		replies = append(replies, vniCache(), rep(nlErr(unix.ENODEV)), ack())
		src := &fakeSource{replies: replies}
		var stdout, stderr bytes.Buffer
		switch rc := run(config{src: src}, args, &stdout, &stderr); rc {
		case 0, 1, 134, 255:
		default:
			t.Fatalf("%q: rc %d; stderr %q", args, rc, stderr.String())
		}
		for _, r := range src.reqs {
			if len(r) < nlHeaderLen {
				continue
			}
			typ := binary.LittleEndian.Uint16(r[4:6])
			if typ != unix.RTM_NEWTUNNEL && typ != unix.RTM_DELTUNNEL {
				continue
			}
			if !xtcpnl.IsAdmittedWriteType(typ) {
				t.Fatalf("%q: a write the gate does not admit", args)
			}
			if _, err := xtcpnl.ParseTunnelMsg(r[nlHeaderLen:]); err != nil {
				t.Fatalf("%q: a vni write that does not decode: %v", args, err)
			}
		}
	})
}

// TestGobridgeVniBatch is vni_modify in a -force batch: the required check's
// return -1 carries on (the second line is sent and acked), while get_addr's
// exit 1 ends the batch.
func TestGobridgeVniBatch(t *testing.T) {
	// required-force: line 1 is missing its vni (return -1), line 2 is sent.
	got := runVniWrite(t, "-force -batch -", []Reply{vniCache(), ack()},
		"vni add dev vx0\nvni add dev vx0 vni 10\n")
	if got.rc != 1 || got.sent.writes != 1 || got.sent.body != "s10" {
		t.Errorf("required-force: rc %d writes %d body %q", got.rc, got.sent.writes, got.sent.body)
	}
	if got.stderr != vniReqArgs+"Command failed -:1\n" {
		t.Errorf("required-force stderr %q", got.stderr)
	}
	// getaddr-force: line 1's bad address exits 1, so line 2 never runs.
	got = runVniWrite(t, "-force -batch -", []Reply{vniCache()},
		"vni add dev vx0 vni 10 remote foo\nvni add dev vx0 vni 20\n")
	if got.rc != 1 || got.sent.writes != 0 {
		t.Errorf("getaddr-force: rc %d writes %d", got.rc, got.sent.writes)
	}
	if got.stderr != "Error: any valid address is expected rather than \"foo\".\n" {
		t.Errorf("getaddr-force stderr %q", got.stderr)
	}
}
