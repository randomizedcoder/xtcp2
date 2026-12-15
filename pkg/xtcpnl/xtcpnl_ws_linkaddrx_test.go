package xtcpnl

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The linkaddrx rows' oracle (workbench breadth W11,
// tools/nlcapgen/matrix_linkaddrx.go). Like routegetx they are named rows
// with no axes, so each row's requests, in the order ip sent them, are
// pinned as text, and every link and address reply must decode. The pins
// are the capture's side of the W11 leads in
// docs/netlink/upstream/iproute2-link-addr-write.md and its kernel-*.md
// companions: two IFLA_MTU (LW1), the group wrap (LW2), the truncated
// macaddr list (LW5), the empty IFLA_PROP_LIST (LW7), pref as
// IFA_RT_PRIORITY (AW2), the base-0 prefix length (AW4) and the 0.0.0.0/0
// and AF_UNSPEC addresses (AW5). Where the lead is what the kernel kept,
// the row's readback (dump.out) is pinned too.

// linkaddrxNestedLink is the IFLA_* attributes rendered as a nest.
var linkaddrxNestedLink = map[uint16]bool{
	unix.IFLA_LINKINFO:  true,
	unix.IFLA_PROP_LIST: true,
}

// linkaddrxStringLink is the IFLA_* and IFLA_INFO_* attributes rendered as
// strings.
var linkaddrxStringLink = map[uint16]bool{
	unix.IFLA_IFNAME:     true,
	unix.IFLA_ALT_IFNAME: true,
}

// linkaddrxAttrs renders an attribute stream as "TYPE=VALUE ...": strings
// for the types str names, a {…} nest for the types nest names (its
// members rendered by inner, given the nest's type), hex for values up to
// 8 bytes and TYPE[LEN] for longer ones.
func linkaddrxAttrs(b []byte, str, nest map[uint16]bool, inner func(uint16, []byte) (string, error)) (string, error) {
	var parts []string
	var ierr error
	err := WalkRTAttrs(b, func(a uint16, v []byte) {
		switch {
		case str[a]:
			parts = append(parts, fmt.Sprintf("%d=%q", a, string(bytes.TrimRight(v, "\x00"))))
		case nest[a] && inner != nil:
			s, err := inner(a, v)
			if err != nil {
				ierr = err
			}
			parts = append(parts, fmt.Sprintf("%d{%s}", a, s))
		case len(v) <= 8:
			parts = append(parts, fmt.Sprintf("%d=%s", a, hex.EncodeToString(v)))
		default:
			parts = append(parts, fmt.Sprintf("%d[%d]", a, len(v)))
		}
	})
	if err != nil {
		return "", err
	}
	return strings.Join(parts, " "), ierr
}

// linkaddrxLinkInfo renders IFLA_LINKINFO: the kind as a string and
// IFLA_INFO_DATA one level deeper, its own nests by length.
func linkaddrxLinkInfo(b []byte) (string, error) {
	data := func(_ uint16, v []byte) (string, error) {
		return linkaddrxAttrs(v, nil, nil, nil)
	}
	return linkaddrxAttrs(b, map[uint16]bool{unix.IFLA_INFO_KIND: true},
		map[uint16]bool{unix.IFLA_INFO_DATA: true}, data)
}

// linkaddrxLinkNest renders a link request's nest: IFLA_LINKINFO, or
// IFLA_PROP_LIST's altnames.
func linkaddrxLinkNest(a uint16, b []byte) (string, error) {
	if a == unix.IFLA_LINKINFO {
		return linkaddrxLinkInfo(b)
	}
	return linkaddrxAttrs(b, map[uint16]bool{unix.IFLA_ALT_IFNAME: true}, nil, nil)
}

// wsLinkaddrxRequests is msgs' route socket requests as text, in order:
// "getlink NAME" or "getlink #INDEX" for a GETLINK, "TYPE #INDEX ATTRS"
// for a NEWLINK, SETLINK or NEWLINKPROP (TYPE newlink, setlink or prop,
// the ifinfomsg's index), and "addr FAMILY/PLEN f=FLAGS s=SCOPE ATTRS" for
// a NEWADDR. IFLA_LINKINFO and IFLA_PROP_LIST are rendered one nest deep.
func wsLinkaddrxRequests(msgs []capturedNlMsg) ([]string, error) {
	var out []string
	link := func(name string, body []byte) error {
		if len(body) < unix.SizeofIfInfomsg {
			return fmt.Errorf("%s body %d bytes", name, len(body))
		}
		s := fmt.Sprintf("%s #%d", name, int32(binary.LittleEndian.Uint32(body[4:8])))
		attrs, err := linkaddrxAttrs(body[unix.SizeofIfInfomsg:], linkaddrxStringLink, linkaddrxNestedLink,
			linkaddrxLinkNest)
		if err != nil {
			return err
		}
		if attrs != "" {
			s += " " + attrs
		}
		out = append(out, s)
		return nil
	}
	for _, m := range msgs {
		if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
			continue
		}
		var err error
		switch m.h.Type {
		case unix.RTM_GETLINK:
			if len(m.body) < unix.SizeofIfInfomsg {
				return nil, fmt.Errorf("GETLINK body %d bytes", len(m.body))
			}
			s := "getlink"
			if idx := int32(binary.LittleEndian.Uint32(m.body[4:8])); idx != 0 {
				s += fmt.Sprintf(" #%d", idx)
			}
			err = WalkRTAttrs(m.body[unix.SizeofIfInfomsg:], func(a uint16, v []byte) {
				if a == unix.IFLA_IFNAME {
					s += " " + string(bytes.TrimRight(v, "\x00"))
				}
			})
			out = append(out, s)
		case unix.RTM_NEWLINK:
			err = link("newlink", m.body)
		case unix.RTM_SETLINK:
			err = link("setlink", m.body)
		case unix.RTM_NEWLINKPROP:
			err = link("prop", m.body)
		case unix.RTM_NEWADDR:
			var h IfAddrmsg
			if _, err = DeserializeIfAddrmsg(m.body, &h); err != nil {
				return nil, err
			}
			s := fmt.Sprintf("addr %d/%d f=%#x s=%d", h.Family, h.Prefixlen, h.Flags, h.Scope)
			attrs, aerr := linkaddrxAttrs(m.body[IfAddrmsgSizeCst:],
				map[uint16]bool{unix.IFA_LABEL: true}, nil, nil)
			if aerr != nil {
				return nil, aerr
			}
			if attrs != "" {
				s += " " + attrs
			}
			out = append(out, s)
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func TestWsLinkaddrxCorpus(t *testing.T) {
	// IFLA_MTU 4, IFLA_TXQLEN 13, IFLA_GROUP 27, IFLA_BROADCAST 2,
	// IFLA_ADDRESS 1, IFLA_LINKINFO 18, IFLA_PROP_LIST 52, IFLA_ALT_IFNAME
	// 53; IFA_ADDRESS 1, IFA_LOCAL 2, IFA_LABEL 3, IFA_BROADCAST 4,
	// IFA_ANYCAST 5, IFA_FLAGS 8, IFA_RT_PRIORITY 9, IFA_PROTO 11.
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
		readback    string // a line dump.out must hold, or ""
	}{
		{"positive: nodad after the address is IFA_F_NODAD", "aw1-nodad-last",
			"getlink d0 | addr 10/64 f=0x2 s=0 2[16] 1[16]", "inet6 2001:db8::1/64 scope global nodad"},
		{"positive: -6 nodad before the address is IFA_F_NODAD", "aw1-nodad-first-6",
			"getlink d0 | addr 10/64 f=0x2 s=0 2[16] 1[16]", ""},
		{"positive: preferred_lft is IFA_CACHEINFO", "aw2-preferred",
			"getlink d0 | addr 2/24 f=0x0 s=0 2=c0000201 1=c0000201 6[16]", ""},
		{"positive: brd + from the local address", "aw3-brd-plus",
			"getlink d0 | addr 2/24 f=0x0 s=0 2=c0000201 1=c0000201 4=c00002ff", "brd 192.0.2.255"},
		{"positive: index 7", "lw3-index",
			`newlink #7 3="d1" 18{1="dummy"}`, "7: d1:"},
		{"positive: macaddr set with 70 MACs, 840 bytes", "lw5-macaddr-70",
			`getlink mv0 | newlink #4 18{1="macvlan" 2{3=03000000 5[840]}}`, ""},
		{"negative: mtu 1400 twice sends nothing", "lw1-mtu-dup-pos", "", ""},
		{"negative: group 2^31 sends nothing (LW2)", "lw2-group-2g", "", ""},
		{"negative: a missing link-netns sends nothing (LW4)", "lw4-linknetns-set", "", ""},
		{"negative: link-netns on add sends nothing (LW4)", "lw4-linknetns-add", "", ""},
		{"negative: a 7-byte address on set stops after the length GETLINK", "lw6-addr-set-7",
			"getlink d0 | getlink #3", ""},
		{"negative: a / in a name sends nothing", "lw9-name-slash", "", ""},
		{"negative: /33 sends nothing", "aw4-plen-33", "", ""},
		{"negative: metric x sends nothing (AW8)", "aw8-metric-x", "", ""},
		{"negative: mtu x sends nothing (AW8)", "aw8-mtu-x", "", ""},
		{"negative: master nosuch is the lookup alone (AW8)", "aw8-master-nosuch", "getlink nosuch", ""},
		{"boundary: mtu -1 alone is 0xffffffff (LW1)", "lw1-mtu-neg1",
			"getlink d0 | newlink #3 4=ffffffff", ""},
		{"boundary: group 2^31-1", "lw2-group-max",
			"getlink d0 | newlink #3 27=ffffff7f", ""},
		{"boundary: /040 is /32 (AW4)", "aw4-plen-040",
			"getlink d0 | addr 2/32 f=0x0 s=0 2=c0000201 1=c0000201", ""},
		{"boundary: ingress-qos-map 7:1 is kept", "lw10-qos-7",
			`getlink d0 | newlink #0 5=03000000 3="v13" 18{1="vlan" 2{1=0d00 4[12]}}`, "ingress-qos-map { 7:1 }"},
		{"corner: mtu -1 mtu 1400 sends two IFLA_MTU, the last kept (LW1)", "lw1-mtu-dup",
			"getlink d0 | newlink #3 4=ffffffff 4=78050000", "mtu 1400"},
		{"corner: txqlen -1 txqlen 50 sends two IFLA_TXQLEN (LW1)", "lw1-txqlen-dup",
			"getlink d0 | newlink #3 13=ffffffff 13=32000000", ""},
		{"corner: group 4294967301 is IFLA_GROUP 5 (LW2)", "lw2-group-wrap",
			"getlink d0 | newlink #3 27=05000000", "group 5"},
		{"corner: index 7x is ifindex 7 (LW3)", "lw3-index-junk",
			`newlink #7 3="d1" 18{1="dummy"}`, "7: d1:"},
		{"corner: 100 MACs send 80, 960 bytes (LW5)", "lw5-macaddr-100",
			`getlink mv0 | newlink #4 18{1="macvlan" 2{3=03000000 5[960]}}`, ""},
		{"corner: a 7-byte address on add is sent (LW6)", "lw6-addr-add-7",
			`newlink #0 1=00112233445566 3="d1" 18{1="dummy"}`, ""},
		{"corner: a 7-byte broadcast is sent (LW6)", "lw6-brd-7",
			"getlink d0 | newlink #3 2=ffffffffffffff", "brd ff:ff:ff:ff:ff:ff"},
		{"corner: property add with no altname is an empty IFLA_PROP_LIST (LW7)", "lw7-prop-empty",
			"getlink d0 | prop #3 52{}", ""},
		{"corner: the EEXIST on d0 leaves a1 applied (LW8)", "lw8-prop-partial",
			`getlink d0 | prop #3 52{53="a1" 53="d0"}`, "altname a1"},
		{"corner: an altname of .. (LW9)", "lw9-altname-dotdot",
			`getlink d0 | prop #3 52{53=".."}`, "altname .."},
		{"corner: an altname with a / (LW9)", "lw9-altname-slash",
			`getlink d0 | prop #3 52{53="a/b"}`, "altname a/b"},
		{"corner: the new vlan id 20 is acked and id 10 kept (LW10)", "lw10-vlan-id-change",
			`getlink v10 | newlink #4 18{1="vlan" 2{1=1400}}`, "vlan protocol 802.1Q id 10"},
		{"corner: ingress-qos-map 9:1 is kept as 1:1 (LW10)", "lw10-qos-ingress-9",
			`getlink d0 | newlink #0 5=03000000 3="v11" 18{1="vlan" 2{1=0b00 4[12]}}`, "ingress-qos-map { 1:1 }"},
		{"corner: egress-qos-map 1:9 is kept as 1:1 (LW10)", "lw10-qos-egress-9",
			`getlink d0 | newlink #0 5=03000000 3="v12" 18{1="vlan" 2{1=0c00 3[12]}}`, "egress-qos-map { 1:1 }"},
		{"corner: nodad before the address is dropped (AW1)", "aw1-nodad-first",
			"getlink d0 | addr 10/64 f=0x0 s=0 2[16] 1[16]", "inet6 2001:db8::1/64 scope global \n"},
		{"corner: pref is IFA_RT_PRIORITY 100 (AW2)", "aw2-pref",
			"getlink d0 | addr 2/24 f=0x0 s=0 2=c0000201 9=64000000 1=c0000201", "metric 100"},
		{"corner: brd + with no local sends no IFA_BROADCAST in this capture (AW3)", "aw3-brd-plus-nolocal",
			"getlink d0 | addr 2/0 f=0x0 s=0", ""},
		{"corner: /010 is /8 (AW4)", "aw4-plen-octal",
			"getlink d0 | addr 2/8 f=0x0 s=0 2=c0000201 1=c0000201", ""},
		{"corner: /0x18 is /24 (AW4)", "aw4-plen-hex",
			"getlink d0 | addr 2/24 f=0x0 s=0 2=c0000201 1=c0000201", ""},
		{"corner: -4 add default sends 0.0.0.0/0 (AW5)", "aw5-default",
			"getlink d0 | addr 2/0 f=0x0 s=0 2=00000000 1=00000000", ""},
		{"corner: add any sends AF_UNSPEC and an empty IFA_LOCAL (AW5)", "aw5-any",
			"getlink d0 | addr 0/0 f=0x0 s=0 2=", ""},
		{"corner: change sends scope host and label d0:x; global, no label and no metric kept (AW6)",
			"aw6-change-scope-label",
			`getlink d0 | addr 2/24 f=0x0 s=254 2=c0000201 3="d0:x" 1=c0000201`,
			"inet 192.0.2.1/24 scope global d0\n"},
		{"corner: replace sends noprefixroute; not kept (AW6)", "aw6-replace-noprefixroute",
			"getlink d0 | addr 2/24 f=0x0 s=0 2=c0000201 8=00020000 1=c0000201",
			"inet 192.0.2.1/24 scope global d0\n"},
		{"corner: replace sends broadcast .254; not kept (AW6)", "aw6-replace-brd",
			"getlink d0 | addr 2/24 f=0x0 s=0 2=c0000201 4=c00002fe 1=c0000201",
			"inet 192.0.2.1/24 scope global d0\n"},
		{"corner: IPv6 scope host and label d0:x are dropped (AW7)", "aw7-v6-label-scope",
			`getlink d0 | addr 10/64 f=0x2 s=254 2[16] 3="d0:x" 1[16]`, "inet6 2001:db8::1/64 scope global nodad"},
		{"corner: IPv6 anycast is dropped (AW7)", "aw7-v6-anycast",
			"getlink d0 | addr 10/64 f=0x2 s=0 2[16] 5[16] 1[16]", "inet6 2001:db8::1/64 scope global nodad"},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "linkaddrx")
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			msgs := pcapNlMsgs(t, filepath.Join(root, tc.row, "ip.pcap"))
			reqs, err := wsLinkaddrxRequests(msgs)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(reqs, " | "); got != tc.expected {
				t.Errorf("requests\n got %q\nwant %q", got, tc.expected)
			}
			for _, m := range msgs {
				if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST != 0 {
					continue
				}
				switch m.h.Type {
				case unix.RTM_NEWLINK:
					if _, err := ParseNewLink(m.body); err != nil {
						t.Errorf("link reply: %v", err)
					}
				case unix.RTM_NEWADDR:
					if _, err := ParseNewAddr(m.body); err != nil {
						t.Errorf("addr reply: %v", err)
					}
				}
			}
			if tc.readback == "" {
				return
			}
			dump, err := os.ReadFile(filepath.Join(root, tc.row, "dump.out"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(dump), tc.readback) {
				t.Errorf("dump.out lacks %q", tc.readback)
			}
		})
	}
	t.Run("corner: the table covers every linkaddrx row", func(t *testing.T) {
		dirs, err := filepath.Glob(filepath.Join(root, "*", "cmd.json"))
		if err != nil {
			t.Fatal(err)
		}
		if len(dirs) != len(tests) {
			t.Errorf("%d rows on disk, %d in the table", len(dirs), len(tests))
		}
	})
}
