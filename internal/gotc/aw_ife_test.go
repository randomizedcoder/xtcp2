//go:build gotc_write

package gotc

import (
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// ifeUsageHead is the first line of m_ife.c ife_explain.
const ifeUsageHead = "Usage:... ife {decode|encode} [{ALLOW|USE} ATTR] [dst DMAC] [src SMAC] [type TYPE] [CONTROL] [index INDEX]\n"

// ifeDefaultType is the line encode prints with no type given (AC70).
const ifeDefaultType = "IFE type 0xED3E\n"

// TestGotcIfeWrite is m_ife.c parse_ife (aw_ife.go). Rows named
// tcact2write/... are held to tc's capture byte for byte.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcIfeWrite
func TestGotcIfeWrite(t *testing.T) {
	const incomplete = "Command line is not complete. Try option \"help\"\n"
	metalst := func(want []byte) func(*testing.T, map[uint16][]byte) {
		return optBytes(xtcpnl.TcaIfeMetalst, want)
	}
	runAwCases(t, []awCase{
		{"positive: encode with type, dst, src and use, with the stderr chatter (AC70)", "tcact2write/ec-132", nil,
			awExpected{stderr: "IFE type 0xED3E\ndst MAC address <02:00:00:00:00:01>\nsrc MAC address <02:00:00:00:00:02>\n"}},
		{"positive: allow all three", "tcact2write/ec-133", nil, awExpected{stderr: ifeDefaultType}},
		{"positive: use prio and tcindex", "tcact2write/ec-134", nil, awExpected{stderr: ifeDefaultType}},
		{"positive: decode", "tcact2write/ec-013", nil, awExpected{}},
		{"positive: decode sends PARMS alone (W273)", "", []string{"ife", "decode"},
			awExpected{reqs: 1, opts: all(parmsU32At(xtcpnl.TcaIfeParms, 20, 0), optAbsent(xtcpnl.TcaIfeMetalst),
				optAbsent(xtcpnl.TcaIfeType))}},
		{"positive: change", "tcact2write/ec-014", nil, awExpected{stderr: ifeDefaultType}},
		{"positive: replace", "tcact2write/ec-016", nil, awExpected{stderr: ifeDefaultType}},
		{"positive: delete", "tcact2write/ec-017", nil, awExpected{}},
		{"positive: flush", "tcact2write/ec-018", nil, awExpected{}},
		{"positive: inside matchall", "tcact2write/ec-229", nil, awExpected{}},
		{"negative: no mode is the usage's exit(-1) (W268)", "tcact2write/ng-066", nil,
			awExpected{rc: 255, has: "IFE requires decode/encode specified\n" + ifeUsageHead}},
		{"negative: that exit ends a -force batch (W268)", "tcact2write/ng-158", nil,
			awExpected{rc: 255, has: "IFE requires decode/encode specified\n" + ifeUsageHead}},
		{"negative: a bare ife is incomplete (W269)", "tcact2write/ng-068", nil, awExpected{rc: 255, stderr: incomplete}},
		{"negative: ife as the last word is incomplete (W269)", "tcact2write/ng-067", nil, awExpected{rc: 255, stderr: incomplete}},
		{"negative: allow of an unknown attribute is invarg", "tcact2write/ng-069", nil,
			awExpected{rc: 255, stderr: "Error: argument \"foo\" is wrong: Illegal meta define\n"}},
		{"negative: a bad use mark", "tcact2write/ng-070", nil,
			awExpected{rc: 255, stderr: "Error: argument \"zz\" is wrong: ife mark val is invalid\n"}},
		{"negative: use of an unknown attribute", "tcact2write/ng-071", nil,
			awExpected{rc: 255, stderr: "Error: argument \"foo\" is wrong: Illegal meta use type\n"}},
		{"negative: a bad type", "tcact2write/ng-073", nil,
			awExpected{rc: 255, stderr: "Error: argument \"zz\" is wrong: ife type is invalid\n"}},
		{"negative: a bad MAC", "tcact2write/ng-074", nil,
			awExpected{rc: 255, stderr: "Error: argument \"zz\" is wrong: Invalid mac address\n"}},
		{"negative: a bad index", "tcact2write/ng-075", nil,
			awExpected{rc: 255, stderr: "ife: Illegal \"index\"\n" + parseTail(6, "ife")}},
		{"negative: help is exit(-1)", "tcact2write/ng-076", nil, awExpected{rc: 255, has: ifeUsageHead}},
		{"boundary: use mark 0 sends nothing, an empty METALST (W271)", "tcact2write/ec-142", nil, awExpected{stderr: ifeDefaultType}},
		{"boundary: use mark 0's METALST", "", []string{"ife", "encode", "use", "mark", "0"},
			awExpected{reqs: 1, stderr: ifeDefaultType, opts: metalst([]byte{})}},
		{"boundary: mark 4294967295 and tcindex 65535 are sent", "tcact2write/ec-137", nil, awExpected{stderr: ifeDefaultType}},
		{"boundary: tcindex 65536 is invarg", "tcact2write/ng-072", nil,
			awExpected{rc: 255, stderr: "Error: argument \"65536\" is wrong: ife tcindex val is invalid\n"}},
		{"corner: index alone counts as a mode, a decode with no METALST (W267)", "tcact2write/ec-138", nil, awExpected{}},
		{"corner: trailing junk after six groups is accepted (W196)", "tcact2write/ec-147", nil,
			awExpected{stderr: "dst MAC address <02:00:00:00:00:01junk>\n" + ifeDefaultType}},
		{"corner: 0x and over-long groups are sscanf's (W196)", "tcact2write/ec-148", nil,
			awExpected{stderr: "dst MAC address <0x2:1aa:00:00:00:01>\n" + ifeDefaultType}},
		{"corner: METALST is mark then tcindex, whatever the order given (W271)", "tcact2write/ec-143", nil,
			awExpected{stderr: ifeDefaultType}},
		{"corner: that METALST's bytes", "", []string{"ife", "encode", "use", "tcindex", "1", "use", "mark", "2"},
			awExpected{reqs: 1, stderr: ifeDefaultType, opts: metalst([]byte{8, 0, 1, 0, 2, 0, 0, 0, 6, 0, 5, 0, 1, 0, 0, 0})}},
		{"corner: use's value overrides allow", "tcact2write/ec-144", nil, awExpected{stderr: ifeDefaultType}},
		{"corner: words ife is a prefix of are skipped (W269)", "tcact2write/ec-139", nil, awExpected{}},
		{"corner: e, a, ds and t are encode, allow, dst and type (W270)", "tcact2write/ec-140", nil,
			awExpected{stderr: "dst MAC address <02:00:00:00:00:01>\nIFE type 0x1234\n"}},
		{"corner: the last of encode and decode wins (W270)", "tcact2write/ec-141", nil, awExpected{}},
		{"corner: mark and index are base 0 (W272)", "tcact2write/ec-145", nil, awExpected{stderr: ifeDefaultType}},
		{"corner: decode drops dst, type and allow, after their chatter (W273)", "tcact2write/ec-146", nil,
			awExpected{stderr: "dst MAC address <02:00:00:00:00:01>\nIFE type 0x1234\n"}},
		{"corner: TYPE is host order (W274)", "", []string{"ife", "encode", "type", "0x1234", "allow", "mark"},
			awExpected{reqs: 1, stderr: "IFE type 0x1234\n", opts: all(optBytes(xtcpnl.TcaIfeType, le16b(0x1234)),
				metalst([]byte{4, 0, 1, 0}))}},
		{"corner: a control word", "tcact2write/ec-136", nil, awExpected{stderr: ifeDefaultType}},
	})
}

// TestGotcIfeUsage holds ife_explain to m_ife.c's text.
func TestGotcIfeUsage(t *testing.T) {
	tests := []struct {
		description string
		line        int
		expected    string
	}{
		{"positive: the first line", 0, strings.TrimSuffix(ifeUsageHead, "\n")},
		{"boundary: the last line", 12, "decode is used for receiving IFE packets"},
		{"corner: ATTR names the widths", 5, "\tATTR := mark (32-bit), prio (32-bit), tcindex (16-bit)"},
		{"negative: nothing after the last newline", 13, ""},
	}
	var b strings.Builder
	r := &runner{stderr: &b}
	r.ifeExplain()
	lines := strings.Split(b.String(), "\n")
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if tc.line >= len(lines) || lines[tc.line] != tc.expected {
				t.Errorf("line %d of %q, want %q", tc.line, b.String(), tc.expected)
			}
		})
	}
}
