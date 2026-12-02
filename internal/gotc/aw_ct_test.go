//go:build gotc_write

package gotc

import (
	"bytes"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// ctUsageText is m_ct.c usage's text.
const ctUsageText = "Usage: ct clear\n" +
	"\tct commit [force] [zone ZONE] [mark MASKED_MARK] [label MASKED_LABEL] [nat NAT_SPEC] [helper HELPER]\n" +
	"\tct [nat] [zone ZONE]\n" +
	"Where: ZONE is the conntrack zone table number\n" +
	"\tNAT_SPEC is {src|dst} addr addr1[-addr2] [port port1[-port2]]\n" +
	"\tHELPER is family-proto-name such as ipv4-tcp-ftp\n" +
	"\n"

// TestGotcCtWrite is aw_ct.go: tcact2write rows are held to tc's bytes,
// the rest are fake rows checked attribute by attribute.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcCtWrite
func TestGotcCtWrite(t *testing.T) {
	nat63 := "2001:0db8:0000:0000:0000:0000:0000:0001-2001:0db8:0000:0000::09"
	cases := []awCase{
		{"positive: commit with zone, mark and label: each sent as read, both masks always", "", strings.Fields("ct commit zone 3 mark 1/0xff label 01/ff pipe"),
			awExpected{reqs: 1, opts: all(
				optBytes(xtcpnl.TcaCtZone, le16b(3)), optBytes(xtcpnl.TcaCtMark, le32b(1)),
				optBytes(xtcpnl.TcaCtMarkMask, le32b(0xff)), optBytes(xtcpnl.TcaCtLabels, []byte{1}),
				optBytes(xtcpnl.TcaCtLabelsMask, []byte{0xff}), optBytes(xtcpnl.TcaCtAction, le16b(xtcpnl.TcaCtActCommit)),
				parmsU32At(xtcpnl.TcaCtParms, 8, tcActPipe))}},
		{"positive: commit, zone, masked mark and label as tc sends them", act2Row("ec-153"), nil, awExpected{}},
		{"positive: mark alone has the all-ones mask, label alone 16 bytes of 0xff", "", strings.Fields("ct commit mark 5 label 0102"),
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaCtMarkMask, le32b(0xffffffff)),
				optBytes(xtcpnl.TcaCtLabelsMask, bytes.Repeat([]byte{0xff}, 16)))}},
		{"positive: a v4 nat range with ports", act2Row("ec-156"), nil, awExpected{}},
		{"positive: a v6 nat range with ports", act2Row("ec-159"), nil, awExpected{}},
		{"positive: a single address and port: MAX repeats MIN", "", strings.Fields("ct commit nat dst addr 10.0.0.1 port 80"),
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaCtNatIPv4Min, []byte{10, 0, 0, 1}), optBytes(xtcpnl.TcaCtNatIPv4Max, []byte{10, 0, 0, 1}),
				optBytes(xtcpnl.TcaCtNatPortMin, []byte{0, 80}), optBytes(xtcpnl.TcaCtNatPortMax, []byte{0, 80}))}},
		{"positive: helper ipv4-tcp-ftp sends FAMILY, PROTO and NAME", act2Row("ec-162"), nil, awExpected{stderr: actAPIWarn}},
		{"positive: helper's protocol by number and by name agree", "", strings.Fields("ct commit helper ipv6-6-ftp"),
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaCtHelperFamily, u8b(10)), optBytes(xtcpnl.TcaCtHelperProto, u8b(6)),
				optBytes(xtcpnl.TcaCtHelperName, []byte("ftp\x00")))}},
		{"negative: nat's address as the last words is incomplete (W276)", act2Row("ng-077"), nil, awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: a bare nat is incomplete, though the usage shows [nat] (W277)", act2Row("ng-078"), nil, awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: nat src without addr is usage's exit (W278)", act2Row("ng-079"), nil, awExpected{rc: 255, stderr: ctUsageText}},
		{"negative: a bad nat address is get_addr's exit(1) (W279)", act2Row("ng-080"), nil,
			awExpected{rc: 1, stderr: "Error: any valid address is expected rather than \"bogus\".\n"}},
		{"negative: the second address takes the first's family (W279)", act2Row("ng-081"), nil,
			awExpected{rc: 1, stderr: "Error: inet address is expected rather than \"2001:db8::1\".\n"}},
		{"negative: a hex port is no base-10 number (W282)", act2Row("ng-084"), nil, awExpected{rc: 255, stderr: "ct: Illegal nat port range\n" + parseTail(10, "ct")}},
		{"negative: a hex protocol is no base-10 number and no name (W284)", act2Row("ng-087"), nil, awExpected{rc: 255, stderr: "ct: Illegal \"helper\"\n" + parseTail(6, "ct")}},
		{"negative: clear with commit", act2Row("ng-094"), nil, awExpected{rc: 255, stderr: "ct: clear can only be used alone\n" + parseTail(5, "ct")}},
		{"negative: help is usage's exit", act2Row("ng-101"), nil, awExpected{rc: 255, stderr: ctUsageText}},
		{"negative: zone's slash is no mask (W290)", act2Row("ng-092"), nil, awExpected{rc: 255, stderr: "ct: Illegal \"zone\"\n" + parseTail(5, "ct")}},
		{"boundary: a 32-digit label is sent", act2Row("ec-166"), nil, awExpected{}},
		{"boundary: a 34-digit label is invarg naming it and its length (W285)", act2Row("ng-088"), nil,
			awExpected{rc: 255, stderr: "Error: argument \"0123456789abcdef0123456789abcdef01\" is wrong: 34 Max allowed size 32\n"}},
		{"boundary: a too-long mask is reported against the label (W285)", act2Row("ng-089"), nil,
			awExpected{rc: 255, stderr: "Error: argument \"01\" is wrong: 2 Max allowed size 32\n"}},
		{"boundary: a 62-byte nat range is parsed", act2Row("ec-167"), nil, awExpected{}},
		{"boundary: a 63-byte nat range is refused by name: tc reads past its copy (W280)", "", []string{"ct", "commit", "nat", "src", "addr", nat63},
			awExpected{rc: 255, has: "(W280)"}},
		{"boundary: a 63-byte port range is refused by name too (W280)", "", []string{"ct", "commit", "nat", "src", "addr", "10.0.0.1", "port", strings.Repeat("1", 63)},
			awExpected{rc: 255, has: "(W280)"}},
		{"corner: index after the control word is the next action's kind (W288)", act2Row("ng-091"), nil,
			awExpected{rc: 255, stderr: "Error: Failed to load TC action module.\n" + talkErr}},
		{"corner: a 4-field helper sends its third field (W283)", act2Row("ng-085"), nil,
			awExpected{rc: 255, stderr: "Error: act_ct: Failed to add helper.\n" + talkErr}},
		{"corner: addr any is a 0-byte IPV6_MIN and MAX (W281)", act2Row("ng-082"), nil,
			awExpected{rc: 255, stderr: "Error: binary attribute size out of range.\n" + talkErr}},
		{"corner: an odd label drops its last digit (W287)", act2Row("ec-172"), nil, awExpected{}},
		{"corner: label 0 sends no bytes (W287)", act2Row("ec-173"), nil, awExpected{}},
		{"corner: a bad label digit is invarg with a doubled newline (W286)", act2Row("ng-090"), nil,
			awExpected{rc: 255, stderr: "Error: argument \"zz\" is wrong: ct: labels must be a hex string\n\n"}},
		{"corner: prefixes: co is commit, z zone, m mark (W292)", act2Row("ec-177"), nil, awExpected{}},
		{"corner: h is help, not helper (W292)", act2Row("ng-093"), nil, awExpected{rc: 255, stderr: ctUsageText}},
		{"corner: nat with no src or dst reads its word again", act2Row("ec-161"), nil, awExpected{}},
		{"corner: the mark's and label's '/' NULs carry into a later simple sdata (W291)", act2Row("ec-257"), nil, awExpected{}},
		{"corner: the -force batch goes on after a -1", act2Row("ng-160"), nil,
			awExpected{rc: 1, stderr: "ct: clear can only be used alone\n" + parseTail(5, "ct") + "Command failed b.txt:1\n"}},
	}
	runAwCases(t, cases)
}

// TestCtHelpers is aw_ct.go's pure helpers.
//
// go test -tags gotc_write ./internal/gotc/ -run TestCtHelpers
func TestCtHelpers(t *testing.T) {
	t.Run("scanDash3", func(t *testing.T) {
		for _, tc := range []struct {
			description, in string
			expected        string // f|p|name, or "" for a count short of 3
		}{
			{"positive: three fields", "ipv4-tcp-ftp", "ipv4|tcp|ftp"},
			{"corner: a fourth field is dropped (W283)", "ipv4-udp-netbios-ns", "ipv4|udp|netbios"},
			{"negative: an empty name", "ipv4-tcp-", ""},
			{"negative: an empty first field", "-tcp-ftp", ""},
			{"negative: two fields", "ipv4-tcp", ""},
			{"boundary: one byte each", "a-b-c", "a|b|c"},
			{"corner: a doubled dash is an empty field", "ipv4--ftp", ""},
		} {
			t.Run(tc.description, func(t *testing.T) {
				f, p, n, ok := scanDash3(tc.in)
				got := ""
				if ok {
					got = f + "|" + p + "|" + n
				}
				if got != tc.expected {
					t.Errorf("scanDash3(%q) = %q, want %q", tc.in, got, tc.expected)
				}
			})
		}
	})
	t.Run("inetProtoA2N", func(t *testing.T) {
		for _, tc := range []struct {
			description, in string
			expected        int // -1 for none
		}{
			{"positive: a name", "tcp", 6},
			{"positive: an alias", "UDP", 17},
			{"positive: a number", "6", 6},
			{"boundary: 255", "255", 255},
			{"negative: 256 is no u8 and no name", "256", -1},
			{"negative: hex is no base-10 number (W284)", "0x6", -1},
			{"corner: getprotobyname is case-sensitive", "Tcp", -1},
		} {
			t.Run(tc.description, func(t *testing.T) {
				v, ok := inetProtoA2N(tc.in)
				got := -1
				if ok {
					got = int(v)
				}
				if got != tc.expected {
					t.Errorf("inetProtoA2N(%q) = %d, want %d", tc.in, got, tc.expected)
				}
			})
		}
	})
	t.Run("ctCheck", func(t *testing.T) {
		const (
			c   = xtcpnl.TcaCtActCommit
			n   = xtcpnl.TcaCtActNat
			src = xtcpnl.TcaCtActNatSrc
			dst = xtcpnl.TcaCtActNatDst
		)
		for _, tc := range []struct {
			description string
			act         uint16
			expected    string
		}{
			{"positive: commit with nat src", c | n | src, ""},
			{"positive: nat alone (restore)", n, ""},
			{"negative: clear and force", xtcpnl.TcaCtActClear | xtcpnl.TcaCtActForce, "ct: clear can only be used alone\n"},
			{"negative: src and dst", c | n | src | dst, "ct: src and dst nat can't be used together\n"},
			{"negative: commit and nat without a direction", c | n, "ct: commit and nat must set src or dst\n"},
			{"negative: a direction without commit", n | dst, "ct: src or dst is only valid if commit is set\n"},
			{"boundary: nothing", 0, ""},
			{"corner: clear alone", xtcpnl.TcaCtActClear, ""},
		} {
			t.Run(tc.description, func(t *testing.T) {
				if got := ctCheck(tc.act); got != tc.expected {
					t.Errorf("ctCheck(%#x) = %q, want %q", tc.act, got, tc.expected)
				}
			})
		}
	})
}
