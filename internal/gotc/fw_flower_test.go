//go:build gotc_write

package gotc

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// flExpected is a flower row's outcome. A capture row is held to tc's
// stdout, stderr, rc and requests unless has is set, when gotc refuses by
// name instead; rc and stderr there document tc's answer. A fake row is
// held to rc, stderr (or has), the requests sent and, if set, the last
// request's attributes after the tcmsg.
type flExpected struct {
	rc     int
	stderr string
	has    string
	reqs   int
	attrs  []byte
}

// flCase is one row of TestGotcFlowerWrite.
type flCase struct {
	description string
	row         string   // a tcflowerwrite capture
	args        []string // else: gotc's argv
	stdin       string   // for -batch -
	replies     []Reply
	expected    flExpected
}

// flArgs is `filter add dev d0 ingress pref 1 protocol ip handle 1 flower`
// and words.
func flArgs(words ...string) []string {
	return append(strings.Fields("filter add dev d0 ingress pref 1 protocol ip handle 1 flower"), words...)
}

// flSent is a protocol ip flower filter's attributes: KIND, then
// TCA_OPTIONS (no NLA_F_NESTED) of keys, FLAGS 0 and ETH_TYPE last (W340).
func flSent(keys ...[]byte) []byte {
	return cat(kind("flower"), opts(cat(keys...), attr(xtcpnl.TcaFlowerFlags, u32le(0)),
		attr(xtcpnl.TcaFlowerKeyEthType, []byte{0x08, 0x00})))
}

func be16b(v uint16) []byte { return binary.BigEndian.AppendUint16(nil, v) }
func be32b(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }
func be64b(v uint64) []byte { return binary.BigEndian.AppendUint64(nil, v) }

// flNested is a nest with NLA_F_NESTED.
func flNested(t uint16, p ...[]byte) []byte { return attr(t|unix.NLA_F_NESTED, cat(p...)) }

// TestGotcFlowerWrite is fw_flower*.go (gotc 24W): capture rows held to
// tc's bytes, by area and lead, and fake rows for what the captures do
// not reach.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcFlowerWrite
func TestGotcFlowerWrite(t *testing.T) {
	d0 := []Reply{rep(linkMsg(2, "d0")), rep(ack())}
	d0Only := d0[:1]
	geneve1 := attr(xtcpnl.TcaFlowerKeyEncOptsGeneve, cat(attr(1, be16b(0x0102)), attr(2, u8b(0x80)), attr(3, []byte{0, 0x88, 0, 0x22})))
	geneve1Mask := attr(xtcpnl.TcaFlowerKeyEncOptsGeneve, cat(attr(1, be16b(0xffff)), attr(2, u8b(0xff)), attr(3, []byte{0xff, 0xff, 0xff, 0xff})))
	gtp := func(p ...[]byte) []byte { return flNested(xtcpnl.TcaFlowerKeyEncOptsGtp, p...) }
	pfcp := func(p ...[]byte) []byte { return flNested(xtcpnl.TcaFlowerKeyEncOptsPfcp, p...) }
	erspan := func(p ...[]byte) []byte { return flNested(xtcpnl.TcaFlowerKeyEncOptsErspan, p...) }
	encPair := func(key, mask []byte) []byte {
		return cat(flNested(xtcpnl.TcaFlowerKeyEncOpts, key), flNested(xtcpnl.TcaFlowerKeyEncOptsMask, mask))
	}
	zeros := func(n int) string { return strings.Repeat("0", n) }
	illegal := func(kw string) string { return "Illegal \"" + kw + "\"\n" }
	cases := []flCase{
		// positive: each area as tc sends it.
		{description: "positive: MACs with a mask and a prefix length", row: "ec-001"},
		{description: "positive: vlan id, prio and ethtype under 802.1q", row: "ec-003"},
		{description: "positive: QinQ cvlan under 802.1ad", row: "ec-004"},
		{description: "positive: arp keys under protocol arp", row: "ec-006"},
		{description: "positive: pppoe_sid and ppp_proto", row: "ec-007"},
		{description: "positive: the old mpls keys", row: "ec-008"},
		{description: "positive: the mpls lse form, two entries", row: "ec-009"},
		{description: "positive: cfm mdl and op", row: "ec-010"},
		{description: "positive: indev and l2_miss", row: "ec-011"},
		{description: "positive: addresses, ip_proto and a port range", row: "ec-014"},
		{description: "positive: icmp type with a mask, and code", row: "ec-017"},
		{description: "positive: esp spi in hex", row: "ec-020"},
		{description: "positive: ip_tos with a mask and ip_ttl", row: "ec-022"},
		{description: "positive: ip_flags frag/nofirstfrag", row: "ec-023"},
		{description: "positive: enc addresses, key id, port, tos and ttl", row: "ec-025"},
		{description: "positive: enc addresses of either family under protocol ip (eth_type 0)", row: "ec-026"},
		{description: "positive: two geneve options with masks", row: "ec-027"},
		{description: "positive: vxlan with a mask", row: "ec-028"},
		{description: "positive: erspan v1 and v2 with masks", row: "ec-029"},
		{description: "positive: erspan v2", row: "ec-030"},
		{description: "positive: gtp with a mask", row: "ec-031"},
		{description: "positive: pfcp with a mask", row: "ec-032"},
		{description: "positive: enc_flags tuncsum/notundf", row: "ec-033"},
		{description: "positive: ct_state, zone, masked mark and label", row: "ec-034"},
		{description: "positive: hw_tc is a CLASSID under the parent's major", row: "ec-038"},
		{description: "positive: change", row: "ec-043"},
		{description: "positive: replace an existing filter", row: "ec-044"},
		{description: "positive: delete", row: "ec-046"},
		{description: "positive: a chain template", row: "ec-049"},
		{description: "positive: a filter that fits the template", row: "ec-050"},
		{description: "positive: geneve without a mask: the default mask, neither nest NLA_F_NESTED (W389)",
			args: flArgs("geneve_opts", "0102:80:00880022"), replies: d0, expected: flExpected{reqs: 2,
				attrs: flSent(attr(xtcpnl.TcaFlowerKeyEncOpts, geneve1), attr(xtcpnl.TcaFlowerKeyEncOptsMask, geneve1Mask))}},
		{description: "positive: vxlan without a mask: GBP and 0xffffffff, both nests NLA_F_NESTED",
			args: flArgs("vxlan_opts", "5"), replies: d0, expected: flExpected{reqs: 2,
				attrs: flSent(encPair(flNested(xtcpnl.TcaFlowerKeyEncOptsVxlan, attr(1, u32le(5))),
					flNested(xtcpnl.TcaFlowerKeyEncOptsVxlan, attr(1, u32le(0xffffffff)))))}},
		{description: "positive: erspan without a mask copies the key's version (W392)",
			args: flArgs("erspan_opts", "2:0:1:3"), replies: d0, expected: flExpected{reqs: 2,
				attrs: flSent(encPair(erspan(attr(1, u8b(2)), attr(2, be32b(0)), attr(3, u8b(1)), attr(4, u8b(3))),
					erspan(attr(1, u8b(2)), attr(2, be32b(0xffffffff)), attr(3, u8b(0xff)), attr(4, u8b(0xff)))))}},
		{description: "positive: gtp without a mask is ff:ff",
			args: flArgs("gtp_opts", "1:8"), replies: d0, expected: flExpected{reqs: 2,
				attrs: flSent(encPair(gtp(attr(1, u8b(1)), attr(2, u8b(8))), gtp(attr(1, u8b(0xff)), attr(2, u8b(0xff)))))}},
		{description: "positive: pfcp without a mask: SEID be64 and an all-ones mask, outside a batch",
			args: flArgs("pfcp_opts", "1:1"), replies: d0, expected: flExpected{reqs: 2,
				attrs: flSent(encPair(pfcp(attr(1, u8b(1)), attr(2, be64b(1))), pfcp(attr(1, u8b(0xff)), attr(2, be64b(^uint64(0))))))}},
		{description: "positive: ip_flags nofrag: KEY_FLAGS 0 and its mask, after FLAGS, before ETH_TYPE",
			args: flArgs("ip_flags", "nofrag"), replies: d0, expected: flExpected{reqs: 2,
				attrs: cat(kind("flower"), opts(attr(xtcpnl.TcaFlowerFlags, u32le(0)),
					attr(xtcpnl.TcaFlowerKeyFlags, be32b(0)), attr(xtcpnl.TcaFlowerKeyFlagsMask, be32b(xtcpnl.TcaFlowerKeyFlagsIsFragment)),
					attr(xtcpnl.TcaFlowerKeyEthType, []byte{0x08, 0x00})))}},

		// negative: tc's answers.
		{description: "negative: ip is ip_flags, not ip_proto (W321)", row: "ng-001", expected: flExpected{rc: 1, stderr: illegal("ip_flags")}},
		{description: "negative: a is arp_tip, not action (W324)", row: "ng-002", expected: flExpected{rc: 1, stderr: illegal("arp_tip")}},
		{description: "negative: num_of_vlan is strcmp, so What is (W327)", row: "ng-004", expected: flExpected{rc: 1}},
		{description: "negative: ip_proto 17 is 0x17, so dst_port has no protocol (W329)", row: "ng-007", expected: flExpected{rc: 1, stderr: illegal("dst_port")}},
		{description: "negative: dst_port before ip_proto (W330)", row: "ng-008", expected: flExpected{rc: 1, stderr: illegal("dst_port")}},
		{description: "negative: vlan_id before num_of_vlans (W334)", row: "ng-014", expected: flExpected{rc: 1}},
		{description: "negative: cfm without the CFM ethertype names no attribute (W337)", row: "ng-017", expected: flExpected{rc: 1}},
		{description: "negative: flower has no police (W338)", row: "ng-018", expected: flExpected{rc: 1}},
		{description: "negative: a key after action is an action kind (W339)", row: "ng-019", expected: flExpected{rc: 255}},
		{description: "negative: replace with no protocol is the kernel's mismatch (W342)", row: "ng-021", expected: flExpected{rc: 2}},
		{description: "negative: indev is not looked up by tc (W344)", row: "ng-022", expected: flExpected{rc: 2}},
		{description: "negative: a bad address is get_prefix's exit(1) (W403)", row: "ng-081", expected: flExpected{rc: 1}},
		{description: "negative: an IPv4 address under ipv6 is get_prefix's exit(1) (W403)", row: "ng-082", expected: flExpected{rc: 1}},
		{description: "negative: a bare no is no flag (W410)", row: "ng-083", expected: flExpected{rc: 1, stderr: illegal("ip_flags")}},
		{description: "negative: an enc flag is not an ip flag", row: "ng-084", expected: flExpected{rc: 1, stderr: illegal("ip_flags")}},
		{description: "negative: an ip flag is not an enc flag", args: flArgs("enc_flags", "frag"), replies: d0Only,
			expected: flExpected{rc: 1, stderr: illegal("enc_flags"), reqs: 1}},
		{description: "negative: a geneve mask with a fourth field (W390)", row: "ng-066", expected: flExpected{rc: 1}},
		{description: "negative: erspan's fifth field names geneve (W391)", row: "ng-067", expected: flExpected{rc: 1}},
		{description: "negative: a third pfcp field", args: flArgs("pfcp_opts", "1:1:1"), replies: d0Only,
			expected: flExpected{rc: 1, stderr: "Unknown \"pfcp_opts\" type\n" + illegal("pfcp_opts"), reqs: 1}},
		{description: "negative: a geneve key with an empty field fails the key check", args: flArgs("geneve_opts", "0102::00880022"), replies: d0Only,
			expected: flExpected{rc: 1, stderr: illegal("geneve_opts"), reqs: 1}},
		{description: "negative: a gtp PDU type that fails is Illegal before QFI's NULL is reached", args: flArgs("gtp_opts", "zz"), replies: d0Only,
			expected: flExpected{rc: 1, stderr: illegal("gtp_opts"), reqs: 1}},
		{description: "negative: action as the last word is NEXT_ARG's exit", args: flArgs("action"), replies: d0Only,
			expected: flExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n", reqs: 1}},
		{description: "negative: refused by name: a 1-byte MAC sends stack bytes (W370)", row: "ec-066", expected: flExpected{has: "W370)"}},
		{description: "negative: refused by name: an erspan option with no ':' (W385)", row: "ng-070", expected: flExpected{rc: 134, has: "W385)"}},
		{description: "negative: refused by name: a gtp key with no QFI (W387)", row: "ng-075", expected: flExpected{rc: 139, has: "W387)"}},
		{description: "negative: refused by name: a gtp mask with no QFI (W387)", row: "ng-076", expected: flExpected{rc: 139, has: "W387)"}},

		// boundary: the sizes.
		{description: "boundary: MAC /48 is sent", row: "ec-054"},
		{description: "boundary: MAC /49 is tc's wrong mask, copied (W372)", row: "ec-057"},
		{description: "boundary: MAC /64 is tc's wrong mask, copied (W372)", row: "ec-058"},
		{description: "boundary: MAC /0 is refused by name (W372)", row: "ec-059", expected: flExpected{has: "W372)"}},
		{description: "boundary: MAC /65 is refused by name (W372)", row: "ec-060", expected: flExpected{has: "W372)"}},
		{description: "boundary: mpls depth 7 is sent", row: "ec-079"},
		{description: "boundary: mpls depth 8 is the kernel's", row: "ng-037", expected: flExpected{rc: 2}},
		{description: "boundary: cfm mdl 7 is sent", row: "ec-084"},
		{description: "boundary: cfm mdl 8 is the kernel's", row: "ng-035", expected: flExpected{rc: 2}},
		{description: "boundary: l2_miss 2 is the kernel's", row: "ng-034", expected: flExpected{rc: 2}},
		{description: "boundary: hw_tc 15 is sent", row: "ec-095"},
		{description: "boundary: hw_tc 2^32+1 wraps to 1 (W345)", row: "ec-096"},
		{description: "boundary: a 32-digit ct_label is sent", row: "ec-148"},
		{description: "boundary: a 34-digit ct_label is invarg (W378)", row: "ng-063", expected: flExpected{rc: 255}},
		{description: "boundary: a 4095-byte vxlan option is sent (W384)", row: "ec-161"},
		{description: "boundary: a 4096-byte vxlan option is refused by name (W384)", row: "ec-162", expected: flExpected{has: "W384)"}},
		{description: "boundary: a 4096-byte vxlan mask is refused by name (W384)", args: flArgs("vxlan_opts", "1/"+zeros(4096)), replies: d0Only,
			expected: flExpected{rc: 255, has: "vxlan_opts mask overflows", reqs: 1}},
		{description: "boundary: a 4097-byte vxlan option is tc's bound, -1", args: flArgs("vxlan_opts", zeros(4097)), replies: d0Only,
			expected: flExpected{rc: 1, stderr: illegal("vxlan_opts"), reqs: 1}},
		{description: "boundary: a geneve option of 4091 bytes passes tc (the kernel refuses it)", row: "ng-072", expected: flExpected{rc: 2}},
		{description: "boundary: a geneve option of 4096 bytes is refused by name (W383)", row: "ng-074", expected: flExpected{rc: 134, has: "W383)"}},
		{description: "boundary: a 1:2: geneve option of 4091 bytes: its default mask ends at byte 4095",
			args: flArgs("geneve_opts", "1:2:"+zeros(4087)), replies: d0, expected: flExpected{reqs: 2}},
		{description: "boundary: a 1:2: geneve option of 4092 bytes: its default mask passes the buffer (W383)",
			args: flArgs("geneve_opts", "1:2:"+zeros(4088)), replies: d0Only, expected: flExpected{rc: 255, has: "default mask overflows", reqs: 1}},
		{description: "boundary: erspan's ':' at byte 4074: the default mask fits, the version does not parse",
			args: flArgs("erspan_opts", strings.Repeat("1", 4074)+":1"), replies: d0Only, expected: flExpected{rc: 1, stderr: illegal("erspan_opts"), reqs: 1}},
		{description: "boundary: erspan's ':' at byte 4075: the default mask passes the buffer (W386)",
			args: flArgs("erspan_opts", strings.Repeat("1", 4075)+":1"), replies: d0Only, expected: flExpected{rc: 255, has: "W386)", reqs: 1}},

		// corner: repeats, order, NULs and batches.
		{description: "corner: ip_proto repeated: both sent, the kernel keeps the last (W346)", row: "ec-104"},
		{description: "corner: two action tables (W347)", row: "ec-040"},
		{description: "corner: protocol all: FLAGS alone, no ETH_TYPE (W340)", row: "ec-108"},
		{description: "corner: ip_flags before dst_ip: KEY_FLAGS after the loop (W340)", row: "ec-109"},
		{description: "corner: change with no protocol sends ETH_TYPE 0 (W342)", row: "ec-169"},
		{description: "corner: ip_flags repeats OR together (W352)", row: "ec-141"},
		{description: "corner: ip_flags / and '' are no change (W356)", row: "ec-143"},
		{description: "corner: geneve then vxlan: two ENC_OPTS pairs (W350)", row: "ec-158"},
		{description: "corner: a 3-nibble geneve DATA drops the odd one (W388)", row: "ec-156"},
		{description: "corner: gtp's third field is dropped (W387)", row: "ec-165"},
		{description: "corner: pfcp 1:-1 is an all-ones SEID (W397)", row: "ec-167"},
		{description: "corner: pfcp without a SEID (W398)", row: "ec-168"},
		{description: "corner: an empty gtp PDU type is skipped", args: flArgs("gtp_opts", ":8"), replies: d0,
			expected: flExpected{reqs: 2, attrs: flSent(encPair(gtp(attr(2, u8b(8))), gtp(attr(1, u8b(0xff)), attr(2, u8b(0xff)))))}},
		{description: "corner: empty erspan fields are skipped, and counted", args: flArgs("erspan_opts", "1:5::/1:0xff::"), replies: d0,
			expected: flExpected{reqs: 2, attrs: flSent(encPair(erspan(attr(1, u8b(1)), attr(2, be32b(5))), erspan(attr(1, u8b(1)), attr(2, be32b(0xff)))))}},
		{description: "corner: get then show in one batch: the statics get leaves set (W343)", row: "ec-170"},
		{description: "corner: the port '-' and the ct_zone and ct_mark slashes carry into a later simple sdata (W406)", row: "ec-171"},
		{description: "corner: vxlan's slash and geneve's commas carry into a later simple sdata (W406)", row: "ec-172"},
		{description: "corner: the MAC colons and ct_label's slash carry into a later simple sdata (W406)", row: "ec-173"},
		{description: "corner: the ip_flags and enc_flags slashes carry into a later simple sdata (W406)", row: "ec-174"},
		{description: "corner: -force goes past get_prefix's exit(1)? no: it ends the batch (W403)", row: "ng-085", expected: flExpected{rc: 1}},
		{description: "corner: -force goes past invarg's exit(-1)? no: it ends the batch (W405)", row: "ng-086", expected: flExpected{rc: 255}},
		{description: "corner: -force goes on after a -1", row: "ng-087", expected: flExpected{rc: 1}},
		{description: "corner: an all-ones SEID after a failed batch line is refused by name (W397)", row: "ng-088", expected: flExpected{rc: 1, has: "W397)"}},
		{description: "corner: an all-ones SEID after a batch line that succeeded is sent (W397)",
			args: []string{"-force", "-batch", "-"}, stdin: strings.Join(flArgs("dst_ip", "10.0.0.1"), " ") + "\n" + strings.Join(flArgs("pfcp_opts", "1:1"), " ") + "\n",
			replies: []Reply{rep(linkMsg(2, "d0"), done()), rep(ack()), rep(ack())}, expected: flExpected{reqs: 3}},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if tc.row != "" {
				flRow(t, tc.row, tc.expected)
				return
			}
			src := &fakeSource{replies: tc.replies}
			var out, errb bytes.Buffer
			rc := run(config{src: src, stdin: strings.NewReader(tc.stdin), sys: emptySys(t)}, tc.args, &out, &errb)
			e := tc.expected
			stderrOK := errb.String() == e.stderr
			if e.has != "" {
				stderrOK = strings.Contains(errb.String(), e.has)
			}
			if rc != e.rc || !stderrOK || len(src.reqs) != e.reqs || out.String() != "" {
				t.Fatalf("rc %d reqs %d stdout %q stderr %q; want rc %d reqs %d stderr %q (has %q)",
					rc, len(src.reqs), out.String(), errb.String(), e.rc, e.reqs, e.stderr, e.has)
			}
			if e.attrs == nil {
				return
			}
			if got := lastFilter(t, src.reqs); !bytes.Equal(got.attrs, e.attrs) {
				t.Errorf("attrs\n got  % x\n want % x", got.attrs, e.attrs)
			}
		})
	}
}

// flRow replays a tcflowerwrite capture: tc's answer, or a refusal by
// name when e.has is set. e.rc and e.stderr, when set, are checked
// against the capture, so the table states tc's answer.
func flRow(t *testing.T, id string, e flExpected) {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join(tcactwriteDir, "..", "tcflowerwrite", id))
	if err != nil {
		t.Fatal(err)
	}
	c := readCmdJSON(t, dir)
	pschedContent = readFile(t, pschedRow)
	got, want := corpusRow(t, dir, c)
	if want.rc != e.rc || (e.stderr != "" && want.stderr != e.stderr) {
		t.Fatalf("the capture is rc %d stderr %q; the table says rc %d stderr %q", want.rc, want.stderr, e.rc, e.stderr)
	}
	if e.has != "" {
		if got.rc != 255 || !strings.Contains(got.stderr, e.has) || got.stdout != "" {
			t.Fatalf("not refused for %s: %#v", e.has, got)
		}
		return
	}
	if got != want {
		t.Fatalf("got  %#v\nwant %#v", got, want)
	}
}

// fuzzFlowerOptsMaxIn bounds a fuzzed option: past twice FLOWER_OPTS_MAX
// every bound the wrappers have is reached.
const fuzzFlowerOptsMaxIn = 2 * flowerOptsMax

// flowerOptsKeywords are the words FuzzFlowerEncOpts puts before its
// value: the five option kinds and the two flags words.
var flowerOptsKeywords = []string{"geneve_opts", "vxlan_opts", "erspan_opts", "gtp_opts", "pfcp_opts", "enc_flags", "ip_flags"}

// FuzzFlowerEncOpts runs one option value through each enc option parser,
// on the command line and as the first of two `-force -batch -` lines
// whose second reads the first's NULs through simple's sdata (W406). The
// wrappers are where tc crashes or writes past its buffers, so a run must
// not panic, must exit with one of tc's codes, must refuse only by the
// leads that name those paths, and every request must be one well-formed
// message within MAX_MSG.
//
// go test -tags gotc_write ./internal/gotc/ -run '^$' -fuzz FuzzFlowerEncOpts -fuzztime 60s
func FuzzFlowerEncOpts(f *testing.F) {
	for _, s := range []struct {
		kw uint8
		v  string
	}{
		{0, "0102:80:00880022"}, {0, "0102:80:00880022/ffff:ff:ffffffff,1:2:33"}, {0, "1:2:" + strings.Repeat("0", 4088)},
		{1, "5"}, {1, "1/" + strings.Repeat("0", 4096)}, {2, "2:0:1:3"}, {2, "1"}, {2, "1:5::/1:0xff::"},
		{3, "1:8"}, {3, "1:2/ff"}, {3, ":8"}, {4, "1:-1"}, {4, "1:1:1"}, {5, "tuncsum/notundf"}, {6, "frag//nofirstfrag"},
	} {
		f.Add(s.kw, s.v)
	}
	sys := shareSys(f)
	f.Fuzz(func(t *testing.T, kw uint8, v string) {
		if len(v) > fuzzFlowerOptsMaxIn || strings.ContainsAny(v, "\x00 \t\n\v\f\r#\\\"'") {
			t.Skip()
		}
		word := flowerOptsKeywords[int(kw)%len(flowerOptsKeywords)]
		line := strings.Join(flArgs(word), " ") + " " + v
		for _, in := range []struct {
			args  []string
			stdin string
		}{
			{flArgs(word, v), ""},
			{[]string{"-force", "-batch", "-"}, line + "\nactions add action simple sdata x\n"},
		} {
			src := &fakeSource{replies: []Reply{rep(linkMsg(2, "d0"), done()), rep(ack()), rep(ack())}}
			var out, errb strings.Builder
			rc := run(config{src: src, stdin: strings.NewReader(in.stdin), sys: sys}, in.args, &out, &errb)
			switch rc {
			case 0, 1, 2, 255:
			default:
				t.Fatalf("rc %d for %s %q", rc, word, v)
			}
			if i := strings.Index(errb.String(), "not implemented"); i >= 0 && !flowerOptsLead(errb.String()[i:]) {
				t.Fatalf("refused by no option lead for %s %q: %q", word, v, errb.String())
			}
			for i, req := range src.reqs {
				if len(req) < nlHeaderLen || len(req) > maxMsg {
					t.Fatalf("request %d is %d bytes for %s %q", i, len(req), word, v)
				}
				if n := binary.LittleEndian.Uint32(req[0:4]); int(n) != len(req) {
					t.Fatalf("request %d: nlmsg_len %d, %d bytes sent, for %s %q", i, n, len(req), word, v)
				}
			}
		}
	})
}

// flowerOptsLead is a refusal naming one of the option leads.
func flowerOptsLead(s string) bool {
	for _, l := range []string{"(W383)", "(W384)", "W385)", "(W386)", "W387)", "W397)"} {
		if strings.Contains(s, l) {
			return true
		}
	}
	return false
}
