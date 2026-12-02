//go:build gotc_write

package gotc

import (
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tunnelKeyUsage is m_tunnel_key.c explain's text.
const tunnelKeyUsage = "Usage: tunnel_key unset\n" +
	"       tunnel_key set <TUNNEL_KEY>\n" +
	"Where TUNNEL_KEY is a combination of:\n" +
	"id <TUNNELID>\n" +
	"src_ip <IP> (mandatory)\n" +
	"dst_ip <IP> (mandatory)\n" +
	"dst_port <UDP_PORT>\n" +
	"geneve_opts | vxlan_opts | erspan_opts <OPTIONS>\n" +
	"csum | nocsum (default is \"csum\")\n" +
	"nofrag\n"

// geneveDataLen checks the first geneve option's DATA is n bytes.
func geneveDataLen(n int) func(*testing.T, map[uint16][]byte) {
	return func(t *testing.T, opts map[uint16][]byte) {
		t.Helper()
		enc, ok := opts[xtcpnl.TcaTunnelKeyEncOpts]
		if !ok {
			t.Fatal("no ENC_OPTS")
		}
		data, ok := rtAttrs(rtAttrs(enc)[xtcpnl.TcaTunnelKeyEncOptsGeneve])[xtcpnl.TcaTunnelKeyEncOptGeneveData]
		if !ok || len(data) != n {
			t.Errorf("geneve DATA % x (present %v), want %d bytes", data, ok, n)
		}
	}
}

// TestGotcTunnelKeyWrite is m_tunnel_key.c parse_tunnel_key (aw_tunnel_key.go).
// Rows named tcact2write/... are held to tc's capture byte for byte.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcTunnelKeyWrite
func TestGotcTunnelKeyWrite(t *testing.T) {
	const kerr = "We have an error talking to the kernel\n"
	runAwCases(t, []awCase{
		{"positive: set v4 with id, dst_port, tos 0x10 (base 16 after base 10) and ttl", "tcact2write/ec-112", nil, awExpected{}},
		{"positive: set v6 with dst_port", "tcact2write/ec-113", nil, awExpected{}},
		{"positive: geneve, its ENC_OPTS without NLA_F_NESTED", "tcact2write/ec-117", nil, awExpected{}},
		{"positive: three geneve options on v6", "tcact2write/ec-118", nil, awExpected{}},
		{"positive: vxlan, both nests with NLA_F_NESTED", "tcact2write/ec-119", nil, awExpected{}},
		{"positive: erspan v1 and v2", "tcact2write/ec-120", nil, awExpected{}},
		{"positive: erspan v2", "tcact2write/ec-121", nil, awExpected{}},
		{"positive: unset sends PARMS and NO_CSUM (W263)", "tcact2write/ec-007", nil, awExpected{}},
		{"positive: unset's attributes", "", []string{"tunnel_key", "unset"},
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaTunnelKeyNoCsum, u8b(0)),
				parmsU32At(xtcpnl.TcaTunnelKeyParms, 20, xtcpnl.TcaTunnelKeyActRelease),
				parmsU32At(xtcpnl.TcaTunnelKeyParms, 8, tcActPipe))}},
		{"positive: change, replace, delete and flush", "tcact2write/ec-008", nil, awExpected{}},
		{"positive: replace", "tcact2write/ec-009", nil, awExpected{}},
		{"positive: delete", "tcact2write/ec-011", nil, awExpected{}},
		{"positive: flush", "tcact2write/ec-012", nil, awExpected{}},
		{"positive: inside matchall", "tcact2write/ec-228", nil, awExpected{}},
		{"positive: nocsum and nofrag", "tcact2write/ec-114", nil, awExpected{}},
		{"negative: a bad address is get_addr's exit(1); Illegal \"src_ip\" never prints (W250)", "tcact2write/ng-045", nil,
			awExpected{rc: 1, stderr: "Error: any valid address is expected rather than \"bogus\".\n"}},
		{"negative: get_addr's exit(1) ends a -force batch (W250)", "tcact2write/ng-159", nil,
			awExpected{rc: 1, stderr: "Error: any valid address is expected rather than \"bogus\".\n"}},
		{"negative: no set or unset sends t_action 0, which the kernel refuses (W253)", "tcact2write/ng-048", nil,
			awExpected{rc: 255, stderr: "Error: Unknown tunnel key action.\n" + kerr}},
		{"negative: a bare tunnel_key is incomplete (W254)", "tcact2write/ng-049", nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: id with no value is incomplete", "tcact2write/ng-065", nil,
			awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: id is base 10 (W256)", "tcact2write/ng-050", nil,
			awExpected{rc: 255, stderr: "Illegal \"id\"\n" + parseTail(10, "tunnel_key")}},
		{"negative: dst_port is base 10 and its message has a space (W256)", "tcact2write/ng-051", nil,
			awExpected{rc: 255, stderr: "Illegal \"dst port\"\n" + parseTail(12, "tunnel_key")}},
		{"negative: index is base 10 (W256)", "tcact2write/ng-052", nil,
			awExpected{rc: 255, stderr: "tunnel_key: Illegal \"index\"\n" + parseTail(10, "tunnel_key")}},
		{"negative: a second set (W266)", "tcact2write/ng-059", nil,
			awExpected{rc: 255, stderr: "unexpected \"set\" - action already specified\n" + tunnelKeyUsage + parseTail(9, "tunnel_key")}},
		{"negative: set with no addresses", "tcact2write/ng-060", nil,
			awExpected{rc: 255, stderr: "set needs tunnel_key parameters\n" + tunnelKeyUsage + parseTail(6, "tunnel_key")}},
		{"negative: help is exit(-1)", "tcact2write/ng-064", nil, awExpected{rc: 255, stderr: tunnelKeyUsage}},
		{"negative: a bad vxlan GBP", "tcact2write/ng-062", nil,
			awExpected{rc: 255, stderr: "Illegal \"vxlan_opts\"\n" + parseTail(12, "tunnel_key")}},
		{"negative: a fifth erspan field", "tcact2write/ng-063", nil,
			awExpected{rc: 255, stderr: "Illegal \"erspan_opts\"\n" + parseTail(12, "tunnel_key")}},
		{"boundary: tos and ttl 255", "tcact2write/ec-124", nil, awExpected{}},
		{"boundary: tos 256 fails in both bases", "tcact2write/ng-061", nil,
			awExpected{rc: 255, stderr: "Illegal \"tos\"\n" + parseTail(12, "tunnel_key")}},
		{"boundary: id and dst_port at their limits", "tcact2write/ec-125", nil, awExpected{}},
		{"boundary: one DATA character is 0 bytes (W259)", "tcact2write/ng-055", nil,
			awExpected{rc: 255, stderr: "Error: Tunnel key geneve option data is less than 4 bytes long.\n" + kerr}},
		{"boundary: seven DATA characters are 3 bytes, the last nibble unread (W259)", "tcact2write/ng-056", nil,
			awExpected{rc: 255, stderr: "Error: Tunnel key geneve option data is less than 4 bytes long.\n" + kerr}},
		{"boundary: eight DATA characters are 4 bytes", "tcact2write/ec-128", nil, awExpected{}},
		{"boundary: DATA lengths 1, 7 and 8 give 0, 3 and 4 bytes (W259)", "",
			[]string{"tunnel_key", "unset", "geneve_opts", "0102:80:0"}, awExpected{reqs: 1, opts: geneveDataLen(0)}},
		{"boundary: DATA of 7 characters", "", []string{"tunnel_key", "unset", "geneve_opts", "0102:80:0011223"},
			awExpected{reqs: 1, opts: geneveDataLen(3)}},
		{"boundary: DATA of 8 characters", "", []string{"tunnel_key", "unset", "geneve_opts", "0102:80:00112233"},
			awExpected{reqs: 1, opts: geneveDataLen(4)}},
		{"corner: an empty geneve field merges and shifts the rest (W258)", "tcact2write/ng-053", nil,
			awExpected{rc: 255, stderr: "Illegal \"geneve_opts\"\n" + parseTail(12, "tunnel_key")}},
		{"corner: geneve with no DATA is sent; the kernel refuses", "tcact2write/ng-054", nil,
			awExpected{rc: 255, stderr: "Error: Missing tunnel key geneve option class, type or data.\n" + kerr}},
		{"corner: an empty erspan field shifts dir into index's place (W261)", "tcact2write/ng-057", nil,
			awExpected{rc: 255, stderr: "Error: Missing tunnel key erspan option dir or hwid.\n" + kerr}},
		{"corner: an empty geneve_opts sends an empty ENC_OPTS (W260)", "tcact2write/ng-058", nil,
			awExpected{rc: 255, stderr: "Error: Empty list of tunnel options.\n" + kerr}},
		{"corner: src_ip any sends 0 bytes of IPV6_SRC (W251)", "tcact2write/ng-046", nil,
			awExpected{rc: 255, stderr: "Error: Failed to parse nested tunnel key attributes.\n" + kerr}},
		{"corner: src_ip any's attribute", "", []string{"tunnel_key", "unset", "src_ip", "any"},
			awExpected{reqs: 1, opts: all(optBytes(xtcpnl.TcaTunnelKeyEncIPv6Src, []byte{}), optAbsent(xtcpnl.TcaTunnelKeyEncIPv4Src))}},
		{"corner: a v4 src and a v6 dst are both sent (W252)", "tcact2write/ng-047", nil,
			awExpected{rc: 255, stderr: "Error: Missing either ipv4 or ipv6 src and dst.\n" + kerr}},
		{"corner: strtok_r's NULs stay in the batch buffer for simple's sdata (W265)", "tcact2write/ec-256", nil, awExpected{}},
		{"corner: geneve and vxlan send two ENC_OPTS (W262)", "tcact2write/ec-129", nil, awExpected{}},
		{"corner: unset sends the addresses and NO_CSUM 1 (W263)", "tcact2write/ec-130", nil, awExpected{}},
		{"corner: control before index, so a later pipe is a second action (W264)", "tcact2write/ec-131", nil, awExpected{}},
		{"corner: a control word", "tcact2write/ec-122", nil, awExpected{}},
		{"corner: tos 1a is 26 and ttl 010 is 10 (W257)", "tcact2write/ec-127", nil, awExpected{}},
		{"corner: s, d, i, t and n are set, dst_ip, id, tos and nocsum (W255)", "tcact2write/ec-126", nil, awExpected{}},
		{"corner: nofrag is a strcmp, so nof is the next action's kind", "", []string{"tunnel_key", "unset", "nof"},
			awExpected{rc: 255, stderr: "Bad action type nof\n" + gactExplainText}},
	})
}

// TestStrtok is glibc strtok_r over one word.
func TestStrtok(t *testing.T) {
	type tok struct {
		tok          string
		at, nul, nxt int
		ok           bool
	}
	tests := []struct {
		description string
		w           string
		from        int
		expected    tok
	}{
		{"positive: the first field, a NUL over its delimiter", "ab:cd", 0, tok{"ab", 0, 2, 3, true}},
		{"positive: the last field, no NUL", "ab:cd", 3, tok{"cd", 3, -1, 5, true}},
		{"negative: an empty word has no token", "", 0, tok{"", 0, -1, 0, false}},
		{"negative: only delimiters", ":::", 0, tok{"", 0, -1, 3, false}},
		{"boundary: past the end", "ab", 2, tok{"", 0, -1, 2, false}},
		{"corner: leading and doubled delimiters merge (W258)", "::ab::cd", 0, tok{"ab", 2, 4, 5, true}},
		{"corner: a trailing delimiter gets its NUL", "ab:", 0, tok{"ab", 0, 2, 3, true}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var g tok
			g.tok, g.at, g.nul, g.nxt, g.ok = strtok(tc.w, tc.from, ":")
			if g != tc.expected {
				t.Errorf("strtok(%q, %d) = %+v, want %+v", tc.w, tc.from, g, tc.expected)
			}
		})
	}
}
