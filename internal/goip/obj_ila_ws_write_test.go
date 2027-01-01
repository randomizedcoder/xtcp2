//go:build goip_write

package goip

import (
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// TestIlaWrite replays W4 ila rows (tools/nlcapgen matrix_w4.go), d0 the
// workbench's index 4: each add and del request equals ip's in the row's
// capture, byte for byte, and, as IL3 has it
// (docs/netlink/upstream/iproute2-ila-seg6-ioam6.md), a value
// ila_parse_opt refuses or a check it fails prints its message and the
// request goes out bare, exit 0. args, when given, replaces the row's
// command (its capture, then, has no write). The commands are ILA_CMD_*:
// 1 ADD, 2 DEL.
//
// go test -tags goip_write ./internal/goip/ -run TestIlaWrite
func TestIlaWrite(t *testing.T) {
	const (
		locs = "0c00030020010db8000100090c00010020010db800030009" // 2001:db8:1:9 to 2001:db8:3:9
		pair = "loc_match 2001:db8:1:9 loc 2001:db8:3:9"
	)
	tests := []struct {
		description string
		row         string
		args        string
		expected    wsWriteOutcome
	}{
		{description: "positive: add with a device, ip's full request, IFINDEX 4", row: "add",
			expected: wsWriteOutcome{cmds: "1",
				attrs: "0c00030020010db8000100020c00010020010db80003000408000400" + "04000000"}},
		{description: "positive: add with no device", row: "add-nodev", expected: wsWriteOutcome{cmds: "1"}},
		{description: "positive: csum-mode adj-transport, CSUM_MODE 0", row: "add-csum-adj",
			expected: wsWriteOutcome{cmds: "1"}},
		{description: "positive: csum-mode neutral-map", row: "add-csum-map", expected: wsWriteOutcome{cmds: "1"}},
		{description: "positive: csum-mode neutral-map-auto", row: "add-csum-auto",
			expected: wsWriteOutcome{cmds: "1"}},
		{description: "positive: ident-type luid, IDENT_TYPE 1", row: "add-ident-luid",
			expected: wsWriteOutcome{cmds: "1", attrs: "0c00030020010db8000100070c00010020010db800030009" + "0500080001000000"}},
		{description: "positive: ident-type use-format, IDENT_TYPE 32", row: "add-ident-luid",
			args:     "add " + pair + " ident-type use-format",
			expected: wsWriteOutcome{cmds: "1", attrs: locs + "0500080020000000"}},
		{description: "positive: del with a device", row: "del", expected: wsWriteOutcome{cmds: "2"}},
		{description: "positive: del by the locator to match alone", row: "del-match-only",
			expected: wsWriteOutcome{cmds: "2"}},
		{description: "negative: del of a missing entry, the same request, exit 0 as ip's", row: "del-missing",
			expected: wsWriteOutcome{cmds: "2"}},
		{description: "negative: an entry in use, the same request the kernel refuses", row: "err-dup",
			expected: wsWriteOutcome{cmds: "1"}},
		{description: "negative: IL3, a bad csum-mode is refused, where 7.3.0 sent the empty request",
			row: "err-csum-mode", expected: wsWriteOutcome{exit: ExitUsage, err: "Bad csum-mode: frob", cmds: "-", refused740: true}},
		{description: "negative: IL3, a bad ident-type, refused", row: "err-ident",
			expected: wsWriteOutcome{exit: ExitUsage, err: "Bad ident-type: frob", cmds: "-", refused740: true}},
		{description: "negative: IL3, a bad locator to match, refused", row: "err-loc-word",
			expected: wsWriteOutcome{exit: ExitUsage, err: "Bad locator to match: foo", cmds: "-", refused740: true}},
		{description: "negative: IL3, add with no locator, refused", row: "err-no-loc",
			expected: wsWriteOutcome{exit: ExitUsage, err: "ila: missing locator", cmds: "-", refused740: true}},
		{description: "negative: a word it does not know is usage, exit 255, nothing sent", row: "err-word",
			expected: wsWriteOutcome{exit: ExitMinusOne, err: "Usage: ip ila add", cmds: "-"}},
		{description: "negative: hook-type, which ip 7.2.0 compiles out, usage", row: "hook-type",
			expected: wsWriteOutcome{exit: ExitMinusOne, err: "Usage: ip ila add", cmds: "-"}},
		{description: "boundary: every locator word 0", row: "zeros", expected: wsWriteOutcome{cmds: "1"}},
		{description: "boundary: every locator word ffff", row: "ones", expected: wsWriteOutcome{cmds: "1"}},
		{description: "boundary: a locator word of 0x10000, refused", row: "add-ident-luid",
			args:     "add loc_match 2001:db8:1:10000 loc 2001:db8:3:9",
			expected: wsWriteOutcome{exit: ExitUsage, err: "Bad locator to match: 2001:db8:1:10000", cmds: "-", refused740: true}},
		{description: "corner: IL2, add with no locator to match prints ip's locator0match", row: "err-no-loc-match",
			expected: wsWriteOutcome{exit: ExitUsage, err: "ila: missing locator0match", cmds: "-", refused740: true}},
		{description: "corner: IL3, a device that isn't there, refused", row: "add-ident-luid",
			args:     "add " + pair + " dev nosuch",
			expected: wsWriteOutcome{exit: ExitUsage, err: "No such interface: nosuch", cmds: "-", refused740: true}},
		{description: "corner: del needs no locator, the checks add's alone, no-action CSUM_MODE 2", row: "add-ident-luid",
			args:     "del loc_match 2001:db8:1:9 csum-mode no-action",
			expected: wsWriteOutcome{cmds: "2", attrs: "0c00030020010db800010009" + "0500070002000000"}},
		{description: "corner: the words by prefix, a repeat the last's", row: "add-ident-luid",
			args:     "a loc_match 2001:db8:1:9 loc 1 l 2001:db8:3:9 c no-action c adj-transport",
			expected: wsWriteOutcome{cmds: "1", attrs: locs + "0500070000000000"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			args := tc.args
			if args == "" {
				args = wsRowCmd(t, "ilaobj", tc.row, "ila")
			}
			r := genlRunArgs(t, runIla, xtcpnl.ILAGenlName, wsGenlReplay(t, "ilaobj", tc.row, ""), false,
				unix.AF_UNSPEC, args)
			wsWriteCheck(t, r, wsIPPcap("ilaobj", tc.row, tc.args), tc.expected)
		})
	}
}
