//go:build gotc_write

package gotc

import (
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// TestGotcPeditWrite is aw_pedit.go and aw_pedit_hdr.go (23W). A row with
// a capture replays a tcact2write row, its requests held to tc's byte for
// byte, and checks tc's rc and stderr; a row without one runs `tc actions
// add action` against one ACK and checks the options it sent.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcPeditWrite
func TestGotcPeditWrite(t *testing.T) {
	row := func(id string) string { return "../tcact2write/" + id }
	const (
		badParse = "bad pedit parsing\n"
		// A standalone add of non-ex keys: no KEYS_EX, so tcf_pedit_cmd is
		// __PEDIT_CMD_MAX and the kernel's offload setup warns.
		offload = "Warning: act_pedit: Unsupported pedit command offload.\n"
	)
	construct := func(w string) string { return "Bad pedit construct (" + w + ")\nUsage: ... pedit munge [ex]" }
	// eth dst invert: pack_mac's two SET keys of ff:00:00:00:00:00 (W223).
	ethInvert := xtcpnl.TcPeditSel{Nkeys: 2, Keys: []xtcpnl.TcPeditKey{
		{Val: 0x000000ff},
		{Mask: htonl(0x0000ffff), Off: 4},
	}}.Append(nil)
	// ip ttl set 1: pack_key8 at byte 8 of word 8.
	ttl1 := xtcpnl.TcPeditSel{Nkeys: 1, Keys: []xtcpnl.TcPeditKey{
		{Val: htonl(1 << 24), Mask: htonl(0x00ffffff), Off: 8},
	}}.Append(nil)
	cases := []awCase{
		// positive
		{"positive: raw offset u32 set", row("ec-001"), nil, awExpected{stderr: offload}},
		{"positive: raw offset u16 at byte 2", row("ec-040"), nil, awExpected{stderr: offload}},
		{"positive: raw offset u8 at byte 1", row("ec-038"), nil, awExpected{stderr: offload}},
		{"positive: two munges and a control", row("ec-047"), nil, awExpected{stderr: offload}},
		{"positive: ex ip ttl add sends PARMS_EX and KEYS_EX (IP4, ADD)", row("ec-067"), nil, awExpected{}},
		{"positive: ex ip6 src packs four words", row("ec-069"), nil, awExpected{}},
		{"positive: ex tcp dport", row("ec-078"), nil, awExpected{}},
		{"positive: ex udp sport", row("ec-080"), nil, awExpected{}},
		{"positive: ex eth dst packs a u32 and a u16 key", row("ec-082"), nil, awExpected{}},
		{"positive: ex eth src starts on a 16-bit boundary", row("ec-083"), nil, awExpected{}},
		{"positive: four layered kinds in one action", row("ec-085"), nil, awExpected{}},
		{"positive: tos set with retain masks the value", row("ec-068"), nil, awExpected{}},
		{"positive: clear", row("ec-043"), nil, awExpected{stderr: offload}},
		{"positive: preserve", row("ec-045"), nil, awExpected{stderr: offload}},
		{"positive: ip6 traffic_class is shifted by 4 bits", row("ec-076"), nil, awExpected{}},
		{"positive: matchall carries pedit", row("ec-227"), nil, awExpected{}},
		{"positive: the batch carries eth dst's colon NULs into simple's sdata (W232)", row("ec-255"), nil, awExpected{}},
		{"positive: ip ttl set 1 with no capture", "", []string{"pedit", "munge", "ip", "ttl", "set", "1"},
			awExpected{reqs: 1, opts: optBytes(xtcpnl.TcaPeditParms, ttl1)}},
		// negative
		{"negative: ip6 without ex fails silently (W240)", row("ng-024"), nil,
			awExpected{rc: 255, has: badParse + construct("ip6")}},
		{"negative: tcp without ex fails silently (W240)", row("ng-025"), nil,
			awExpected{rc: 255, has: badParse + construct("tcp")}},
		{"negative: ex ip sport fails silently (W240)", row("ng-028"), nil,
			awExpected{rc: 255, has: badParse + construct("ip")}},
		{"negative: an unknown kind names the next word, two spaces (W230)", row("ng-016"), nil,
			awExpected{rc: 255, has: "Unknown action  hence option \"bar\" is unparsable\n" + badParse + construct("foo")}},
		{"negative: an unknown kind as the last word is incomplete (W230)", row("ng-017"), nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: icmp always fails (W239)", row("ng-023"), nil, awExpected{rc: 255, has: badParse + construct("icmp")}},
		{"negative: the man page's at/offmask/shift words are refused (W216)", row("ng-002"), nil,
			awExpected{rc: 255, has: construct("12")}},
		{"negative: add without ex", row("ng-014"), nil,
			awExpected{rc: 255, has: "Non extended mode. only 'set' command is supported\n" + badParse}},
		{"negative: decrement on tos", row("ng-042"), nil,
			awExpected{rc: 255, has: "decrement command is not supported for this field\n" + badParse}},
		{"negative: eth dst preserve is a retain past 32 bits, sic (W222)", row("ng-009"), nil,
			awExpected{rc: 255, has: "retain is not supported for fields longer the 32 bits\n" + badParse + construct("eth")}},
		{"negative: a bad MAC group is cut at its colon (W232)", row("ng-022"), nil,
			awExpected{rc: 255, has: "\"zz\" is invalid lladdr.\n" + badParse}},
		{"negative: a 7-group MAC fails with no message (W232)", row("ng-021"), nil,
			awExpected{rc: 255, has: badParse + construct("eth")}},
		{"negative: index is base 10 (W247)", row("ng-037"), nil, awExpected{rc: 255, has: "Pedit: Illegal \"index\"\nbad action parsing\n"}},
		{"negative: pedit pedit ex counts the second pedit (W241)", row("ng-030"), nil,
			awExpected{rc: 255, has: "'ex' must be before first 'munge'\n"}},
		{"negative: no key is sent as nkeys 0 and the kernel refuses (W242)", row("ng-031"), nil,
			awExpected{rc: 255, stderr: "Error: act_pedit: Pedit requires keys to be passed.\nWe have an error talking to the kernel\n"}},
		{"negative: help is usage and exit (W246)", row("ng-013"), nil, awExpected{rc: 255, has: "Usage: ... pedit munge [ex] <MUNGE> [CONTROL]\n"}},
		// boundary
		{"boundary: 128 keys are sent", row("ec-088"), nil, awExpected{stderr: offload}},
		{"boundary: the 129th key fails silently, naming the word after it (W220)", row("ng-006"), nil,
			awExpected{rc: 255, has: construct("index")}},
		{"boundary: ttl 255 is sent", row("ec-086"), nil, awExpected{stderr: offload}},
		{"boundary: ttl 256 is pack_key8's message with no closing parenthesis (W221)", row("ng-007"), nil,
			awExpected{rc: 255, has: "pack_key8 bad value (val 100 mask 0\n" + badParse}},
		{"boundary: dport 65535 is sent", row("ec-087"), nil, awExpected{stderr: offload}},
		{"boundary: dport 65536 is pack_key16's message", row("ng-008"), nil, awExpected{rc: 255, has: "pack_key16 bad value\n"}},
		{"boundary: 128-key ex actions past 16384 drop PARMS_EX and send KEYS_EX (W248)", row("ng-157"), nil,
			awExpected{rc: 255, has: "addattr_l ERROR: message exceeded bound of 16384\n"}},
		// corner
		{"corner: a pack failure at the end of the line names (null) (W218)", row("ng-003"), nil,
			awExpected{rc: 255, has: "pack_key32: 32 bit offsets must begin in 32bit boundaries\n" + construct("(null)")}},
		{"corner: eth dst invert sets ff:00:... (W223)", row("ec-091"), nil, awExpected{}},
		{"corner: eth dst invert's keys", "", []string{"pedit", "ex", "munge", "eth", "dst", "invert"},
			awExpected{reqs: 1, opts: optBytes(xtcpnl.TcaPeditParmsEx, ethInvert)}},
		{"corner: ip6 dst invert sets ff00:: (W223)", row("ec-092"), nil, awExpected{}},
		{"corner: a bare p after a key is pedit, so incomplete (W226)", row("ng-012"), nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"corner: r after a command is retain, so incomplete (W225)", row("ng-011"), nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"corner: a is at and u is u32 (W227)", row("ec-095"), nil, awExpected{stderr: offload}},
		{"corner: u1 is u16 (W227)", row("ec-097"), nil, awExpected{stderr: offload}},
		{"corner: offset -4 is 0xfffffffc (W235)", row("ec-104"), nil, awExpected{stderr: offload}},
		{"corner: the positional at form, offmask in base 16 (W217)", row("ec-089"), nil, awExpected{stderr: offload}},
		{"corner: trailing junk after a MAC's sixth group is accepted (W232)", row("ec-098"), nil, awExpected{}},
		{"corner: ip src drops the prefix length (W233)", row("ec-099"), nil, awExpected{stderr: offload}},
		{"corner: ip6 src any is :: (W234)", row("ec-102"), nil, awExpected{}},
		{"corner: icmp_code edits the type byte (W236)", row("ec-105"), nil, awExpected{stderr: offload}},
		{"corner: d is dsfield and p precedence (W237)", row("ec-106"), nil, awExpected{stderr: offload}},
		{"corner: flow_lbl's retain is 19 bits (W238)", row("ec-108"), nil, awExpected{}},
		{"corner: index before a control leaves it for a second gact (W243)", row("ec-109"), nil, awExpected{stderr: offload}},
		{"corner: a bad goto chain is reported twice (W244)", row("ng-033"), nil,
			awExpected{rc: 255, has: "Illegal \"chain index\"\nIllegal \"chain index\"\n"}},
		{"corner: an unknown word after a key is the next action kind (W245)", row("ng-034"), nil,
			awExpected{rc: 255, has: "Bad action type foo\n"}},
		{"corner: a 15+ byte kind is an unknown kind (W231)", row("ng-018"), nil,
			awExpected{rc: 255, has: construct("abcdefghijklmnopq")}},
	}
	runAwCases(t, cases)
}
