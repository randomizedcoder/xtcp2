//go:build gotc_write

package gotc

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The action write tests (22W). A row names a tcactwrite capture, whose
// cmd gotc runs against the capture's ip.pcap: the replay holds each
// request to tc's, byte for byte (simple's environment bytes masked,
// W189), and the row's expected rc and stderr, which are tc's, are checked
// too. A row with no capture runs `tc actions add action` and its words
// against one ACK, and checks the first action's options.

const tcactwriteDir = "../../pkg/xtcpnl/testdata/7_3_1/ws/tcactwrite"

// awExpected is a row's outcome.
type awExpected struct {
	rc     int
	stderr string // exact, unless has is set
	has    string // a substring stderr holds
	// opts checks the first action's options (fake rows); nil skips.
	opts func(t *testing.T, opts map[uint16][]byte)
	reqs int // fake rows: the requests sent
}

// awCase is one row of an action write table.
type awCase struct {
	description string
	row         string   // a tcactwrite capture
	args        []string // else: words after `tc actions add action`
	expected    awExpected
}

// runAwCases runs a table.
func runAwCases(t *testing.T, cases []awCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			var got result
			var reqs [][]byte
			if tc.row != "" {
				got = awReplayRow(t, tc.row)
				if got.pending != 0 {
					t.Errorf("%d recorded requests not asked for", got.pending)
				}
			} else {
				var replies []Reply
				if tc.expected.reqs > 0 {
					replies = []Reply{rep(ack())}
				}
				src := &fakeSource{replies: replies}
				var out, errb bytes.Buffer
				args := append([]string{"actions", "add", "action"}, tc.args...)
				rc := run(config{src: src, stdin: strings.NewReader(""), sys: emptySys(t)}, args, &out, &errb)
				got = result{stdout: out.String(), stderr: errb.String(), rc: rc}
				reqs = src.reqs
				if len(reqs) != tc.expected.reqs {
					t.Errorf("%d requests sent, want %d", len(reqs), tc.expected.reqs)
				}
			}
			e := tc.expected
			if got.rc != e.rc {
				t.Errorf("rc %d, want %d (stderr %q)", got.rc, e.rc, got.stderr)
			}
			switch {
			case e.has != "" && !strings.Contains(got.stderr, e.has):
				t.Errorf("stderr %q, want it to hold %q", got.stderr, e.has)
			case e.has == "" && got.stderr != e.stderr:
				t.Errorf("stderr\n got  %q\n want %q", got.stderr, e.stderr)
			}
			if e.opts != nil && len(reqs) > 0 {
				e.opts(t, firstActOpts(t, reqs[0]))
			}
		})
	}
}

// awReplayRow runs a tcactwrite row's cmd against its capture.
func awReplayRow(t *testing.T, id string) result {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join(tcactwriteDir, id))
	if err != nil {
		t.Fatal(err)
	}
	c := readCmdJSON(t, dir)
	pschedContent = readFile(t, pschedRow)
	got, want := corpusRow(t, dir, c)
	if got.stdout != want.stdout {
		t.Errorf("stdout\n got  %q\n want %q", got.stdout, want.stdout)
	}
	if got.stderr != want.stderr || got.rc != want.rc {
		t.Errorf("tc printed %q, rc %d; gotc %q, rc %d", want.stderr, want.rc, got.stderr, got.rc)
	}
	return got
}

// rtAttrs is the attributes in b by type (NLA_TYPE_MASK'd), first of each.
func rtAttrs(b []byte) map[uint16][]byte {
	m := map[uint16][]byte{}
	for len(b) >= 4 {
		l := int(binary.LittleEndian.Uint16(b))
		if l < 4 || l > len(b) {
			break
		}
		typ := binary.LittleEndian.Uint16(b[2:]) &^ (unix.NLA_F_NESTED | unix.NLA_F_NET_BYTEORDER)
		if _, ok := m[typ]; !ok {
			m[typ] = b[4:l]
		}
		b = b[min((l+3)&^3, len(b)):]
	}
	return m
}

// firstActOpts is the options of a standalone add's first action: TAB,
// then prio 1, then TCA_ACT_OPTIONS.
func firstActOpts(t *testing.T, req []byte) map[uint16][]byte {
	t.Helper()
	tab := rtAttrs(req[xtcpnl.NlMsgHdrSizeCst+xtcpnl.TcaMsgSizeCst:])[xtcpnl.TcaRootTab]
	act := rtAttrs(tab)[1]
	opts, ok := rtAttrs(act)[xtcpnl.TcaActOptions]
	if !ok {
		t.Fatalf("no TCA_ACT_OPTIONS in % x", req)
	}
	return rtAttrs(opts)
}

// optBytes checks attribute typ is want.
func optBytes(typ uint16, want []byte) func(*testing.T, map[uint16][]byte) {
	return func(t *testing.T, opts map[uint16][]byte) {
		t.Helper()
		if got, ok := opts[typ]; !ok || !bytes.Equal(got, want) {
			t.Errorf("attribute %d = % x (present %v), want % x", typ, got, ok, want)
		}
	}
}

// optAbsent checks attribute typ was not sent.
func optAbsent(typ uint16) func(*testing.T, map[uint16][]byte) {
	return func(t *testing.T, opts map[uint16][]byte) {
		t.Helper()
		if got, ok := opts[typ]; ok {
			t.Errorf("attribute %d = % x, want it absent", typ, got)
		}
	}
}

// parmsU32At checks the u32 at off in the PARMS-like attribute typ.
func parmsU32At(typ uint16, off int, want uint32) func(*testing.T, map[uint16][]byte) {
	return func(t *testing.T, opts map[uint16][]byte) {
		t.Helper()
		p := opts[typ]
		if len(p) < off+4 {
			t.Fatalf("attribute %d is %d bytes", typ, len(p))
		}
		if got := binary.LittleEndian.Uint32(p[off:]); got != want {
			t.Errorf("attribute %d u32 at %d = %#x, want %#x", typ, off, got, want)
		}
	}
}

// all runs each check.
func all(checks ...func(*testing.T, map[uint16][]byte)) func(*testing.T, map[uint16][]byte) {
	return func(t *testing.T, opts map[uint16][]byte) {
		t.Helper()
		for _, c := range checks {
			c(t, opts)
		}
	}
}

// le16b and le32b are little-endian payloads; u8b one byte.
func le16b(v uint16) []byte { return binary.LittleEndian.AppendUint16(nil, v) }
func le32b(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
func u8b(v uint8) []byte    { return []byte{v} }

// actAPIWarn is the kernel's extack for an action no driver offloads.
const actAPIWarn = "Warning: act_api: Failed to setup tc actions for offload.\n"

// parseTail is parse_action's report of a kind's -1 for an action whose
// kind word leaves n words.
func parseTail(n int, kind string) string {
	return "bad action parsing\nparse_action: bad value (" + strconv.Itoa(n) + ":" + kind + ")!\nIllegal \"action\"\n"
}

const talkErr = "We have an error talking to the kernel\n"

// TestGotcActionCmd is do_action's write verbs (awrite.go).
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcActionCmd
func TestGotcActionCmd(t *testing.T) {
	runAwCases(t, []awCase{
		{"positive: add one action (EXCL|CREATE)", "ec-001", nil, awExpected{stderr: actAPIWarn}},
		{"positive: change (CREATE|REPLACE)", "ec-002", nil, awExpected{stderr: actAPIWarn}},
		{"positive: replace (CREATE|REPLACE)", "ec-003", nil, awExpected{stderr: actAPIWarn}},
		{"positive: delete by index", "ec-005", nil, awExpected{}},
		{"positive: flush a kind (NLM_F_ROOT, TAB with KIND only)", "ec-006", nil, awExpected{}},
		{"negative: trailing junk after a complete add is sent, then unknown (W176)", "ng-084", nil,
			awExpected{rc: 255, stderr: "Command \"flowid\" is unknown, try \"tc actions help\".\n"}},
		{"negative: flush of an unknown kind is bad action, rc 0, nothing sent (W182)", "ec-239", nil,
			awExpected{stderr: "bad action nosuch\n"}},
		{"negative: delete with index 0 sends no INDEX, then reads action as a command (W178, W187)", "ng-085", nil,
			awExpected{rc: 255, stderr: "Error: Invalid TC action index value.\n" + talkErr +
				"Command \"action\" is unknown, try \"tc actions help\".\n"}},
		{"negative: add help is Illegal \"action\" (W186)", "", []string{"help"},
			awExpected{rc: 255, stderr: "Illegal \"action\"\n"}},
		{"boundary: 32 actions in an add are sent", "ec-230", nil, awExpected{}},
		{"boundary: 33 actions in an add are sent; the kernel refuses", "ng-083", nil,
			awExpected{rc: 255, stderr: "Error: Only 32 actions supported per filter.\n" + talkErr}},
		{"boundary: a delete of 33 actions sends all 33 (W179)", "ec-231", nil, awExpected{}},
		{"corner: a new command before any action sends an empty TAB, then the get (W177)", "ec-236", nil, awExpected{}},
		{"corner: flush skips its first word whatever it is (W181)", "ec-238", nil, awExpected{}},
		{"corner: since on a flush is sent as TIME_DELTA (W180)", "ec-237", nil, awExpected{}},
		{"corner: tc actions alone prints nothing, rc 0 (W186)", "ec-241", nil, awExpected{}},
		{"corner: skip_sw and skip_hw are both sent; bare EINVAL (W183)", "ng-077", nil,
			awExpected{rc: 255, stderr: "RTNETLINK answers: Invalid argument\n" + talkErr}},
	})
}

// TestGotcActParsers is the kind registry.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcActParsers
func TestGotcActParsers(t *testing.T) {
	cases := make([]awCase, 0, 21)
	cases = append(cases, awCase{"positive: gact's flow is unchanged (hw_stats d is delayed, W170)", "ec-228", nil, awExpected{}})
	for _, r := range []struct{ kind, row string }{
		{"police", "ec-244"}, {"mirred", "ec-245"}, {"skbedit", "ec-246"}, {"vlan", "ec-247"},
		{"csum", "ec-248"}, {"nat", "ec-249"}, {"simple", "ec-250"}, {"connmark", "ec-251"},
		{"ctinfo", "ec-252"}, {"sample", "ec-253"}, {"skbmod", "ec-254"}, {"mpls", "ec-255"},
	} {
		cases = append(cases, awCase{"positive: matchall carries " + r.kind, r.row, nil, awExpected{}})
	}
	for _, r := range []struct{ kind, row string }{
		{"pedit", "ec-217"}, {"tunnel_key", "ec-218"}, {"ife", "ec-219"}, {"ct", "ec-220"}, {"gate", "ec-221"}, {"bpf", "ec-222"},
	} {
		cases = append(cases, awCase{"negative: increment 23's " + r.kind + " is refused by name", "", []string{r.kind, "index", "1"},
			awExpected{rc: 255, stderr: "gotc: not implemented: tc actions action kind " + r.kind + "\n"}})
	}
	cases = append(cases,
		awCase{"boundary: an unlinked name falls back to gact, which reads it as a control (W114)", "", []string{"nosuchkind", "drop"},
			awExpected{rc: 255, stderr: "Bad action type nosuchkind\n" + gactExplainText}},
		awCase{"corner: the kind lookup is exact, so a prefix of mirred is gact's too", "", []string{"mir", "egress"},
			awExpected{rc: 255, stderr: "Bad action type mir\n" + gactExplainText}},
	)
	runAwCases(t, cases)
}

// TestGotcPoliceWrite is aw_police.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcPoliceWrite
func TestGotcPoliceWrite(t *testing.T) {
	police := func(f func(t *testing.T, p xtcpnl.TcPolice)) func(*testing.T, map[uint16][]byte) {
		return func(t *testing.T, opts map[uint16][]byte) {
			t.Helper()
			b := opts[xtcpnl.TcaPoliceTbf]
			if len(b) < xtcpnl.TcPoliceSizeCst {
				t.Fatalf("TBF is %d bytes", len(b))
			}
			attr := binary.LittleEndian.AppendUint16(nil, uint16(4+len(b)))
			attr = binary.LittleEndian.AppendUint16(attr, xtcpnl.TcaPoliceTbf)
			o, err := xtcpnl.ParseTcPolice(append(attr, b...))
			if err != nil {
				t.Fatal(err)
			}
			f(t, o.P)
		}
	}
	runAwCases(t, []awCase{
		{"positive: rate and burst", "ec-001", nil, awExpected{stderr: actAPIWarn}},
		{"positive: peakrate by its prefix p, with mtu (W170)", "ec-104", nil, awExpected{stderr: actAPIWarn}},
		{"positive: filter-side police on basic", "ec-259", nil, awExpected{}},
		{"positive: filter-side police on cgroup", "ec-260", nil, awExpected{}},
		{"positive: filter-side police on fw", "ec-261", nil, awExpected{}},
		{"positive: filter-side police on route", "ec-262", nil, awExpected{}},
		{"positive: filter-side police on u32", "ec-263", nil, awExpected{}},
		{"positive: filter-side police on flow", "ec-264", nil, awExpected{}},
		{"negative: rate without burst has the inverted message (W156)", "ng-001", nil,
			awExpected{rc: 255, stderr: "'burst' requires 'rate'.\n" + parseTail(5, "police")}},
		{"negative: pkts_rate without pkts_burst likewise (W156)", "ng-002", nil,
			awExpected{rc: 255, stderr: "'pkts_burst' requires 'pkts_rate'.\n" + parseTail(5, "police")}},
		{"negative: rate with avrate is a silent -1 (W188)", "ng-004", nil,
			awExpected{rc: 255, stderr: parseTail(9, "police")}},
		{"negative: a bad burst (W184)", "ng-009", nil,
			awExpected{rc: 255, stderr: "Error: argument \"10x\" is wrong: buffer\n"}},
		{"negative: a bad cell prints argv cut at the slash (W184)", "ng-010", nil,
			awExpected{rc: 255, stderr: "Error: argument \"10k\" is wrong: buffer\n"}},
		{"negative: a conform-exceed word that is no control is a silent -1 (W169)", "ng-011", nil,
			awExpected{rc: 255, stderr: parseTail(9, "police")}},
		{"boundary: mtu 255 is cell_log 0; the kernel's rtab refusal is ENOMEM (W164)", "ng-007", nil,
			awExpected{rc: 255, stderr: "RTNETLINK answers: Cannot allocate memory\n" + talkErr}},
		{"boundary: mtu 256 is cell_log 0 too, 257 is 1", "", []string{"police", "rate", "1mbit", "burst", "10k", "mtu", "257"},
			awExpected{reqs: 1, opts: police(func(t *testing.T, p xtcpnl.TcPolice) {
				if p.Rate.CellLog != 1 || p.Mtu != 257 {
					t.Errorf("cell_log %d mtu %d, want 1, 257", p.Rate.CellLog, p.Mtu)
				}
			})}},
		{"boundary: mpu 65535 is kept", "", []string{"police", "rate", "1mbit", "burst", "10k", "mpu", "65535"},
			awExpected{reqs: 1, opts: police(func(t *testing.T, p xtcpnl.TcPolice) {
				if p.Rate.Mpu != 65535 {
					t.Errorf("mpu %d, want 65535", p.Rate.Mpu)
				}
			})}},
		{"boundary: mpu 65536 is 0 in the u16 (W163)", "ec-098", nil, awExpected{stderr: actAPIWarn}},
		{"boundary: mtu 4294967295 is cell_log 24 and rtab wraps, as x86 tc (W165)", "ec-100", nil,
			awExpected{stderr: actAPIWarn}},
		{"corner: the slash form stops at a space: exceed pass, no conform (W168)", "ec-103", nil, awExpected{}},
		{"corner: trap is no police control: police, then gact trap (W157)", "ec-106", nil, awExpected{stderr: actAPIWarn}},
		{"corner: rate 0 then a rate passes duparg (W166)", "ec-101", nil, awExpected{stderr: actAPIWarn}},
		{"corner: a rate that rounds to 0 is absent (W166)", "ec-108", nil, awExpected{stderr: actAPIWarn}},
		{"corner: rate nan is the x86 cast, as tc sends it (W166)", "ec-109", nil, awExpected{stderr: actAPIWarn}},
		{"corner: goto in the slash form has no chain; the kernel refuses (W169)", "ng-006", nil,
			awExpected{rc: 255, stderr: "Error: can't goto NULL proto/chain.\n" + talkErr}},
	})
}

// TestGotcMirredWrite is aw_mirred.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcMirredWrite
func TestGotcMirredWrite(t *testing.T) {
	runAwCases(t, []awCase{
		{"positive: egress redirect in a filter", "ec-245", nil, awExpected{}},
		{"positive: ingress by its prefix i (W170)", "ec-120", nil, awExpected{}},
		{"negative: a missing device is nodev, then parse_action's lines (W162)", "ng-021", nil,
			awExpected{rc: 255, stderr: "Cannot find device \"nosuch\"\n" + parseTail(7, "mirred")}},
		{"negative: blockid 0 has no newline (W160)", "ng-022", nil,
			awExpected{rc: 255, stderr: "invalid block ID" + parseTail(7, "mirred")}},
		{"negative: a bare mirred is incomplete", "", []string{"mirred"},
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: an unknown first word is not supported", "", []string{"mirred", "bogus"},
			awExpected{rc: 255, stderr: "mirred option not supported bogus\n" + parseTail(2, "mirred")}},
		{"boundary: dev if3junk is ifindex 3 (W162)", "ec-119", nil, awExpected{}},
		{"corner: a control word after redirect is a second action (W158)", "ec-117", nil, awExpected{}},
		{"corner: an unknown word is stepped over (W159)", "ec-118", nil, awExpected{}},
		{"corner: blockid after dev is read as the next kind (W161)", "ng-028", nil,
			awExpected{rc: 255, has: "Bad action type blockid\n"}},
	})
}

// TestGotcSkbeditWrite is aw_skbedit.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcSkbeditWrite
func TestGotcSkbeditWrite(t *testing.T) {
	runAwCases(t, []awCase{
		{"positive: mark in a filter", "ec-246", nil, awExpected{}},
		{"positive: queue_mapping, ptype and inheritdsfield", "", []string{"skbedit", "queue_mapping", "3", "ptype", "otherhost", "inheritdsfield"},
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaSkbeditQueueMapping, le16b(3)),
				optBytes(xtcpnl.TcaSkbeditPtype, le16b(3)),
				optBytes(xtcpnl.TcaSkbeditFlags, binary.LittleEndian.AppendUint64(nil, xtcpnl.SkbeditFInheritDsfield)))}},
		{"negative: a bad ptype", "", []string{"skbedit", "ptype", "nosuch"},
			awExpected{rc: 255, stderr: "Illegal ptype (nosuch)\n" + parseTail(3, "skbedit")}},
		{"negative: no keyword is explain and -1", "", []string{"skbedit", "pipe"},
			awExpected{rc: 255, has: "Usage: ... skbedit <[QM] [PM] [MM] [PT] [IF]>\n"}},
		{"boundary: queue_mapping 65535 is sent", "", []string{"skbedit", "queue_mapping", "65535"},
			awExpected{reqs: 1, opts: optBytes(xtcpnl.TcaSkbeditQueueMapping, le16b(65535))}},
		{"boundary: queue_mapping 65536 is illegal", "", []string{"skbedit", "queue_mapping", "65536"},
			awExpected{rc: 255, stderr: "Illegal queue_mapping\n" + parseTail(3, "skbedit")}},
		{"boundary: priority is hex (W174)", "ec-132", nil, awExpected{}},
		{"boundary: priority 100000001 is 1:1 past 16 bits (W174)", "ec-133", nil, awExpected{}},
		{"corner: a second mark keeps the first's mask (W174)", "ec-134", nil, awExpected{}},
		{"corner: p is priority (W170)", "ec-136", nil, awExpected{}},
		{"corner: a control word after the index is a second action (W175)", "ec-137", nil, awExpected{}},
	})
}

// TestGotcVlanWrite is aw_vlan.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcVlanWrite
func TestGotcVlanWrite(t *testing.T) {
	runAwCases(t, []awCase{
		{"positive: pop in a filter", "ec-247", nil, awExpected{}},
		{"positive: push with protocol and priority", "", []string{"vlan", "push", "id", "10", "priority", "3", "protocol", "802.1ad"},
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaVlanPushVlanID, le16b(10)),
				optBytes(xtcpnl.TcaVlanPushVlanPriority, u8b(3)),
				optBytes(xtcpnl.TcaVlanPushVlanProtocol, []byte{0x88, 0xa8}))}},
		{"negative: a bad MAC is printed cut at its first colon (W172)", "ng-038", nil,
			awExpected{rc: 255, stderr: "\"zz\" is invalid lladdr.\nError: argument \"zz\" is wrong: dst_mac is invalid\n"}},
		{"negative: id without push or modify", "", []string{"vlan", "pop", "id", "5"},
			awExpected{rc: 255, stderr: "Error: argument \"id\" is wrong: only valid for push/modify\n"}},
		{"negative: a protocol other than 802.1Q and 802.1ad", "", []string{"vlan", "push", "id", "5", "protocol", "ip"},
			awExpected{rc: 255, has: "protocol not supported\n"}},
		{"boundary: id 4094 is sent", "", []string{"vlan", "push", "id", "4094"},
			awExpected{reqs: 1, opts: optBytes(xtcpnl.TcaVlanPushVlanID, le16b(4094))}},
		{"boundary: id 4095 is sent; the kernel's ERANGE has no extack (W171)", "ng-034", nil,
			awExpected{rc: 255, stderr: "RTNETLINK answers: Numerical result out of range\n" + talkErr}},
		{"boundary: a one-group and an eight-group MAC (W172)", "ec-148", nil, awExpected{}},
		{"corner: id is base 0 (W171)", "ec-146", nil, awExpected{}},
		{"corner: aa and a dotted MAC are accepted (W172)", "ec-147", nil, awExpected{}},
		{"corner: p is pop (W170)", "ec-149", nil, awExpected{}},
	})
}

// TestLlAddrA2N is ll_addr_a2n.
func TestLlAddrA2N(t *testing.T) {
	tests := []struct {
		description string
		arg         string
		expected    struct {
			addr   [6]byte
			shown  string
			ok     bool
			stderr string
		}
	}{
		{"positive: six groups", "02:00:00:00:00:01", exp6([6]byte{2, 0, 0, 0, 0, 1}, "02", true, "")},
		{"negative: a group past 255", "100:00", exp6([6]byte{}, "100", false, "\"100\" is invalid lladdr.\n")},
		{"negative: a group that is no hex is printed cut at its colon", "aa:zz:cc", exp6([6]byte{0xaa}, "aa", false, "\"zz\" is invalid lladdr.\n")},
		{"negative: -1 is negative as an int", "-1", exp6([6]byte{}, "-1", false, "\"-1\" is invalid lladdr.\n")},
		{"boundary: one group zero-pads", "aa", exp6([6]byte{0xaa}, "aa", true, "")},
		{"boundary: eight groups keep the first six", "1:2:3:4:5:6:7:8", exp6([6]byte{1, 2, 3, 4, 5, 6}, "1", true, "")},
		{"corner: a dot is an IPv4 address in the first four", "1.2.3.4", exp6([6]byte{1, 2, 3, 4}, "1.2.3.4", true, "")},
		{"corner: an empty group", "aa::bb", exp6([6]byte{0xaa}, "aa", false, "\"\" is invalid lladdr.\n")},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var errb bytes.Buffer
			r := &runner{stderr: &errb}
			var addr [6]byte
			shown, ok := r.llAddrA2N(addr[:], tc.arg)
			e := tc.expected
			if addr != e.addr || shown != e.shown || ok != e.ok || errb.String() != e.stderr {
				t.Errorf("got (% x, %q, %v, %q), want (% x, %q, %v, %q)", addr, shown, ok, errb.String(), e.addr, e.shown, e.ok, e.stderr)
			}
		})
	}
}

func exp6(a [6]byte, shown string, ok bool, stderr string) struct {
	addr   [6]byte
	shown  string
	ok     bool
	stderr string
} {
	return struct {
		addr   [6]byte
		shown  string
		ok     bool
		stderr string
	}{a, shown, ok, stderr}
}

// TestGotcCsumWrite is aw_csum.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcCsumWrite
func TestGotcCsumWrite(t *testing.T) {
	flags := func(v uint32) func(*testing.T, map[uint16][]byte) { return parmsU32At(xtcpnl.TcaCsumParms, 20, v) }
	runAwCases(t, []awCase{
		{"positive: iph in a filter", "ec-248", nil, awExpected{}},
		{"positive: every target joined by and, or and +", "", []string{"csum", "iph", "and", "icmp", "or", "igmp", "+", "tcp", "udp", "udplite", "sctp"},
			awExpected{reqs: 1, opts: flags(0x7f)}},
		{"negative: no target is the empty list (W173)", "ng-041", nil,
			awExpected{rc: 255, stderr: "Illegal csum construct, empty <UPDATE> list\n" + parseTail(4, "csum")}},
		{"boundary: one target is its bit", "", []string{"csum", "sctp"}, awExpected{reqs: 1, opts: flags(0x40)}},
		{"boundary: udplite is not read as udp's prefix", "", []string{"csum", "udplite"}, awExpected{reqs: 1, opts: flags(0x20)}},
		{"corner: index straight after csum skips the list check (W173)", "ec-160", nil, awExpected{}},
		{"corner: i and u are iph and udp (W170)", "ec-162", nil, awExpected{}},
		{"corner: a second csum word starts another list", "", []string{"csum", "tcp", "c", "udp"}, awExpected{reqs: 1, opts: flags(0x18)}},
	})
}

// TestGotcNatWrite is aw_nat.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcNatWrite
func TestGotcNatWrite(t *testing.T) {
	mask := func(m []byte) func(*testing.T, map[uint16][]byte) {
		return func(t *testing.T, opts map[uint16][]byte) {
			t.Helper()
			p := opts[xtcpnl.TcaNatParms]
			if len(p) < 32 || !bytes.Equal(p[28:32], m) {
				t.Errorf("parms % x, want mask % x", p, m)
			}
		}
	}
	runAwCases(t, []awCase{
		{"positive: ingress in a filter", "ec-249", nil, awExpected{}},
		{"negative: a bad prefix names the direction word (W192)", "ng-044", nil,
			awExpected{rc: 255, has: "Illegal nat construct (ingress)\nUsage: ... nat NAT\n"}},
		{"negative: a bare nat is incomplete (W191)", "ng-047", nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"boundary: /0 is mask 0", "", []string{"nat", "egress", "0.0.0.0/0", "1.2.3.4"}, awExpected{reqs: 1, opts: mask([]byte{0, 0, 0, 0})}},
		{"boundary: /32 is all ones", "", []string{"nat", "egress", "10.0.0.1/32", "1.2.3.4"}, awExpected{reqs: 1, opts: mask([]byte{255, 255, 255, 255})}},
		{"corner: a repeated nat ORs egress in (W193)", "ec-169", nil, awExpected{}},
		{"corner: NEW's prefix length is dropped (W194)", "ec-170", nil, awExpected{}},
		{"corner: legacy IPv4 forms (W195)", "ec-171", nil, awExpected{}},
	})
}

// TestGotcSimpleWrite is aw_simple.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcSimpleWrite
func TestGotcSimpleWrite(t *testing.T) {
	runAwCases(t, []awCase{
		{"positive: sdata and index", "ec-178", nil, awExpected{}},
		{"positive: in a filter, the end of argv then the environment (W189)", "ec-250", nil, awExpected{}},
		{"negative: a bare kind is incomplete (W191)", "ng-048", nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: no sdata is sent; the kernel's bare EINVAL (W213)", "ng-049", nil,
			awExpected{rc: 255, stderr: "RTNETLINK answers: Invalid argument\n" + talkErr}},
		{"negative: help is usage's exit(-1)", "", []string{"simple", "help"},
			awExpected{rc: 255, has: "Usage:... simple [sdata STRING] [index INDEX] [CONTROL]\n"}},
		{"negative: a control word alone is explain and -1", "", []string{"simple", "pipe"},
			awExpected{rc: 255, has: "Usage:... simple [sdata STRING]"}},
		{"boundary: sdata of 30 bytes", "ec-177", nil, awExpected{}},
		{"boundary: sdata of 31 bytes fills DEF_DATA", "ec-176", nil, awExpected{}},
		{"boundary: sdata of 32 bytes is too long", "ng-051", nil,
			awExpected{rc: 255, stderr: "simple: Illegal string len 32 <" + strings.Repeat("s", 32) + ">\n" + parseTail(5, "simple")}},
		{"boundary: sdata of 33 bytes is too long", "ng-052", nil,
			awExpected{rc: 255, stderr: "simple: Illegal string len 33 <" + strings.Repeat("s", 33) + ">\n" + parseTail(5, "simple")}},
		{"corner: the next action's words fill DEF_DATA (W189)", "ec-232", nil, awExpected{}},
		{"corner: the batch line buffer's leftover fills DEF_DATA (W189)", "ec-269", nil, awExpected{}},
		{"corner: a control word after the index is a second action (W190)", "ec-179", nil, awExpected{}},
		{"corner: words past argv are zeros in gotc", "", []string{"simple", "sdata", "hi"},
			awExpected{reqs: 1, opts: optBytes(xtcpnl.TcaDefData, append([]byte("hi\x00"), make([]byte, 29)...))}},
	})
}

// TestGotcConnmarkCtinfoWrite is aw_connmark.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcConnmarkCtinfoWrite
func TestGotcConnmarkCtinfoWrite(t *testing.T) {
	zone := func(z uint16) func(*testing.T, map[uint16][]byte) {
		return func(t *testing.T, opts map[uint16][]byte) {
			t.Helper()
			p := opts[xtcpnl.TcaConnmarkParms]
			if len(p) != xtcpnl.TcConnmarkSizeCst || binary.LittleEndian.Uint16(p[20:]) != z || p[22] != 0 || p[23] != 0 {
				t.Errorf("parms % x, want zone %d and 2 bytes of zero padding (W214)", p, z)
			}
		}
	}
	runAwCases(t, []awCase{
		{"positive: connmark zone in a filter", "ec-251", nil, awExpected{}},
		{"positive: ctinfo dscp in a filter", "ec-252", nil, awExpected{}},
		{"positive: ctinfo dscp, statemask, cpmark and zone", "", []string{"ctinfo", "dscp", "0xfc000000", "0x1", "cpmark", "0xff", "zone", "3"},
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaCtinfoParmsDscpMask, le32b(0xfc000000)),
				optBytes(xtcpnl.TcaCtinfoParmsDscpStatemask, le32b(1)),
				optBytes(xtcpnl.TcaCtinfoParmsCpmarkMask, le32b(0xff)), optBytes(xtcpnl.TcaCtinfoZone, le16b(3)))}},
		{"negative: a mask that is not 6 contiguous bits", "", []string{"ctinfo", "dscp", "0xf0f00000"},
			awExpected{rc: 255, stderr: "ctinfo: dscp mask must be 6 contiguous bits long\n" + parseTail(3, "ctinfo")}},
		{"negative: a mask and statemask that overlap", "", []string{"ctinfo", "dscp", "0xfc000000", "0x4000000"},
			awExpected{rc: 255, stderr: "ctinfo: dscp mask & statemask must NOT overlap\n" + parseTail(4, "ctinfo")}},
		{"negative: connmark help is usage's exit(-1)", "", []string{"connmark", "help"},
			awExpected{rc: 255, has: "Usage: ... connmark [zone ZONE] [CONTROL] [index <INDEX>]\n"}},
		{"negative: ctinfo help is usage's exit(-1)", "", []string{"ctinfo", "help"},
			awExpected{rc: 255, has: "Usage: ... ctinfo [dscp mask [statemask]]"}},
		{"boundary: zone 0 is sent", "", []string{"connmark", "zone", "0"}, awExpected{reqs: 1, opts: zone(0)}},
		{"boundary: zone 65535 is sent", "", []string{"connmark", "zone", "65535"}, awExpected{reqs: 1, opts: zone(65535)}},
		{"boundary: zone 65536 is illegal", "", []string{"connmark", "zone", "65536"},
			awExpected{rc: 255, stderr: "connmark: Illegal \"zone\"\n" + parseTail(3, "connmark")}},
		{"corner: a junk statemask is the next action's kind (W208)", "ng-056", nil,
			awExpected{rc: 255, has: "Bad action type 0x1junk\n"}},
		{"corner: cpmark 0 sends no mask (W209)", "ec-189", nil, awExpected{}},
		{"corner: a statemask with mask 0 is sent alone (W209)", "", []string{"ctinfo", "dscp", "0", "0x3"},
			awExpected{reqs: 1, opts: all(optAbsent(xtcpnl.TcaCtinfoParmsDscpMask), optBytes(xtcpnl.TcaCtinfoParmsDscpStatemask, le32b(3)))}},
		{"corner: ctinfo's prefix c is eaten (W210)", "ec-191", nil, awExpected{}},
		{"corner: connmark's prefix co is eaten (W210)", "ec-192", nil, awExpected{}},
		{"corner: goto with a bad chain is reported twice and read as gact (W215)", "ng-054", nil,
			awExpected{rc: 255, has: "Illegal \"chain index\"\nIllegal \"chain index\"\n"}},
	})
}

// TestGotcSampleWrite is aw_sample.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcSampleWrite
func TestGotcSampleWrite(t *testing.T) {
	runAwCases(t, []awCase{
		{"positive: rate and group in a filter", "ec-253", nil, awExpected{}},
		{"positive: rate, group and trunc", "", []string{"sample", "rate", "100", "group", "5", "trunc", "128"},
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaSampleRate, le32b(100)),
				optBytes(xtcpnl.TcaSamplePsampleGroup, le32b(5)), optBytes(xtcpnl.TcaSampleTruncSize, le32b(128)))}},
		{"negative: a bare kind is missarg sample count (W211)", "ng-057", nil,
			awExpected{rc: 255, stderr: "Error: argument \"sample count\" is required\n"}},
		{"negative: a bad rate is usage's exit", "", []string{"sample", "rate", "x"},
			awExpected{rc: 255, has: "Illegal rate x\nUsage: sample SAMPLE_CONF\n"}},
		{"boundary: trunc 0 is sent", "", []string{"sample", "rate", "1", "group", "1", "trunc", "0"},
			awExpected{reqs: 1, opts: optBytes(xtcpnl.TcaSampleTruncSize, le32b(0))}},
		{"corner: an index skips the group check; the kernel refuses (W212)", "ng-058", nil,
			awExpected{rc: 255, stderr: "Error: sample rate and group are required.\n" + talkErr}},
		{"corner: no group is usage's exit", "", []string{"sample", "rate", "5"},
			awExpected{rc: 255, has: "param \"group\" not set\nUsage: sample SAMPLE_CONF\n"}},
	})
}

// TestGotcSkbmodWrite is aw_skbmod.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcSkbmodWrite
func TestGotcSkbmodWrite(t *testing.T) {
	runAwCases(t, []awCase{
		{"positive: swap mac in a filter", "ec-254", nil, awExpected{}},
		{"positive: set dmac with debug text on stderr (W199)", "ec-204", nil,
			awExpected{stderr: "dst MAC address <02:00:00:00:00:01>\n"}},
		{"positive: ecn", "", []string{"skbmod", "ecn"},
			awExpected{reqs: 1, opts: func(t *testing.T, opts map[uint16][]byte) {
				t.Helper()
				p := opts[xtcpnl.TcaSkbmodParms]
				if len(p) != 32 || binary.LittleEndian.Uint64(p[24:]) != xtcpnl.SkbmodFEcn {
					t.Errorf("parms % x, want flags SKBMOD_F_ECN", p)
				}
			}}},
		{"negative: a bare set is incomplete (W191)", "ng-061", nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: a short MAC", "", []string{"skbmod", "set", "dmac", "02:00"},
			awExpected{rc: 255, stderr: "Invalid dst mac address 02:00\n" + parseTail(4, "skbmod")}},
		{"negative: help is skbmod_usage's exit(-1) (W201)", "", []string{"skbmod", "help"},
			awExpected{rc: 255, has: "Usage:... skbmod { set <SETTABLE> | swap <SWAPPABLE> | ecn }"}},
		{"negative: no option is skbmod_usage's exit(-1) (W201)", "", []string{"skbmod", "pipe"},
			awExpected{rc: 255, has: "skbmod requires at least one option\nUsage:... skbmod"}},
		{"boundary: etype 0 sets the flag with no ETYPE (W198)", "ng-062", nil,
			awExpected{rc: 255, stderr: "skbmod etype 0x0\nRTNETLINK answers: Invalid argument\n" + talkErr}},
		{"corner: trailing junk after six groups is accepted (W196)", "ec-202", nil,
			awExpected{stderr: "dst MAC address <02:00:00:00:00:01:junk>\n"}},
		{"corner: 0x and over-long groups are sscanf's (W196)", "ec-203", nil,
			awExpected{stderr: "dst MAC address <0x02:1aa:00:00:00:01>\n"}},
		{"corner: index is base 0 (W200)", "ec-206", nil, awExpected{}},
	})
}

// TestScanfMac is sscanf "%hhx:%hhx:%hhx:%hhx:%hhx:%hhx".
func TestScanfMac(t *testing.T) {
	tests := []struct {
		description string
		s           string
		expected    struct {
			b [6]byte
			n int
		}
	}{
		{"positive: six groups", "02:00:00:00:00:01", macN([6]byte{2, 0, 0, 0, 0, 1}, 6)},
		{"negative: a missing colon stops it", "02 00", macN([6]byte{2}, 1)},
		{"negative: nothing to convert", "zz", macN([6]byte{}, 0)},
		{"boundary: a group's low byte (1aa is aa)", "1aa:1:2:3:4:5", macN([6]byte{0xaa, 1, 2, 3, 4, 5}, 6)},
		{"boundary: -1 is ff", "-1:0:0:0:0:0", macN([6]byte{0xff}, 6)},
		{"corner: 0x with no digit is 0, its x taken", "0x:1:2:3:4:5", macN([6]byte{0, 1, 2, 3, 4, 5}, 6)},
		{"corner: trailing junk after the sixth", "1:2:3:4:5:6junk", macN([6]byte{1, 2, 3, 4, 5, 6}, 6)},
		{"corner: leading space in a group", "1: 2:3:4:5:6", macN([6]byte{1, 2, 3, 4, 5, 6}, 6)},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			b, n := sscanfMac(tc.s)
			if b != tc.expected.b || n != tc.expected.n {
				t.Errorf("got (% x, %d), want (% x, %d)", b, n, tc.expected.b, tc.expected.n)
			}
		})
	}
}

func macN(b [6]byte, n int) struct {
	b [6]byte
	n int
} {
	return struct {
		b [6]byte
		n int
	}{b, n}
}

// TestGotcMplsWrite is aw_mpls.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcMplsWrite
func TestGotcMplsWrite(t *testing.T) {
	inv := func(v, msg string) awExpected {
		return awExpected{rc: 255, stderr: "Error: argument \"" + v + "\" is wrong: " + msg + "\n"}
	}
	runAwCases(t, []awCase{
		{"positive: pop in a filter", "ec-255", nil, awExpected{}},
		{"positive: push with label, tc, ttl and bos", "", []string{"mpls", "push", "label", "100", "tc", "3", "ttl", "64", "bos", "1"},
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaMplsLabel, le32b(100)), optBytes(xtcpnl.TcaMplsTC, u8b(3)),
				optBytes(xtcpnl.TcaMplsTTL, u8b(64)), optBytes(xtcpnl.TcaMplsBos, u8b(1)))}},
		{"negative: push with no label is missarg", "", []string{"mpls", "push"},
			awExpected{rc: 255, stderr: "Error: argument \"label\" is required\n"}},
		{"negative: no action word is incomplete (W205)", "ng-066", nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: ind is no index, so incomplete too (W205)", "ng-067", nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"boundary: label 1048575 is sent", "", []string{"mpls", "push", "label", "1048575"},
			awExpected{reqs: 1, opts: optBytes(xtcpnl.TcaMplsLabel, le32b(1048575))}},
		{"boundary: label 1048576", "", []string{"mpls", "push", "label", "1048576"}, inv("1048576", "label must be <=0xFFFFF")},
		{"boundary: label 3 is the kernel's to refuse (W207)", "ng-070", nil,
			awExpected{rc: 255, stderr: "Error: act_mpls: MPLS label out of range.\n" + talkErr}},
		{"boundary: tc 8", "", []string{"mpls", "push", "label", "1", "tc", "8"}, inv("8", "tc field is 3 bits max")},
		{"boundary: ttl 0", "", []string{"mpls", "push", "label", "1", "ttl", "0"}, inv("0", "ttl must be >0 and <=255")},
		{"boundary: ttl 255 is sent", "", []string{"mpls", "push", "label", "1", "ttl", "255"},
			awExpected{reqs: 1, opts: optBytes(xtcpnl.TcaMplsTTL, u8b(255))}},
		{"boundary: pop protocol 0 is missarg (W204)", "ng-069", nil,
			awExpected{rc: 255, stderr: "Error: argument \"protocol\" is required\n"}},
		{"boundary: push protocol 0 sends no PROTO (W204)", "ec-215", nil, awExpected{}},
		{"corner: t is tc (W206)", "ng-068", nil, inv("64", "tc field is 3 bits max")},
		{"corner: p is pop (W206)", "ec-216", nil, awExpected{}},
		{"corner: mac_push needs no label; the kernel refuses (W203)", "ng-071", nil,
			awExpected{rc: 255, stderr: "Error: act_mpls: Label is required for MPLS push.\n" + talkErr}},
		{"corner: a second action word", "", []string{"mpls", "pop", "push"},
			awExpected{rc: 255, has: "Error: got \"push\" but action already set to \"pop\"\n"}},
	})
}

// TestGotcActionBatchExits is the exit(-1) paths in a -force batch: each
// ends the batch where tc's does (W185, W201); a parser's -1 does not.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcActionBatchExits
func TestGotcActionBatchExits(t *testing.T) {
	runAwCases(t, []awCase{
		{"negative: police's invarg ends a -force batch (W185)", "ng-092", nil,
			awExpected{rc: 255, stderr: "Error: argument \"10x\" is wrong: buffer\n"}},
		{"negative: mpls's missarg ends a -force batch (W201)", "ng-093", nil,
			awExpected{rc: 255, stderr: "Error: argument \"label\" is required\n"}},
		{"boundary: nat's -1 does not: the batch goes on, rc 1", "ng-094", nil,
			awExpected{rc: 1, has: "Illegal nat construct (sideways)\n"}},
		{"corner: the line buffer survives between lines (W189)", "ec-269", nil, awExpected{}},
	})
}
