//go:build gotc_write

package gotc

import "github.com/randomizedcoder/xtcp2/pkg/xtcpnl"

// tc/p_ip.c, p_ip6.c, p_icmp.c, p_tcp.c, p_udp.c and p_eth.c at iproute2
// v7.2.0: the layered kinds get_pedit_kind finds by dlsym in tc itself,
// p_pedit_<kind>. Any other name is its noexist arm, pedit_parse_nopopt
// (W230), and so is a name of 15 bytes or more, whose strncpy leaves k
// unterminated (W231): no symbol can match it.

// The parse_val types (m_pedit.h).
const (
	peditTIPv4 = 1
	peditTIPv6 = 2
	peditTU32  = 4
	peditTMAC  = 5
)

// peditAllowDec is PEDIT_ALLOW_DEC.
const peditAllowDec = 1 << 0

// peditField is one field arm of a layered parser: the word (strcmp, or
// matches when prefix), the offset and parse_cmd's len, type, retain and
// flags. tcShift is ip6 traffic_class's 4-bit shift of the key it packed.
type peditField struct {
	name    string
	prefix  bool
	off     uint32
	len     uint32
	typ     int
	retain  uint32
	flags   int
	tcShift bool
}

// is the field's test of word w.
func (f peditField) is(w string) bool {
	if f.prefix {
		return matches(w, f.name)
	}
	return w == f.name
}

// peditHdr is one p_pedit_<kind>: needEx is its `if (!sel->extended)
// return -1` before any field (W240); exCut is the index of ip's first
// field past `if (sel->extended) return -1` (sport, dport and icmp_*),
// -1 for none. ip's htype is NETWORK without ex.
type peditHdr struct {
	needEx bool
	htype  uint16
	exCut  int
	fields []peditField
}

const (
	ru32 = 0xFFFFFFFF
	ru16 = 0xFFFF
	ru8  = 0xFF
)

// peditHdrs are the six layered kinds, by id. icmp has no field: parse_icmp
// always returns -1 (W239).
var peditHdrs = map[string]*peditHdr{
	"ip": {htype: xtcpnl.PeditHtypeIP4, exCut: 13, fields: []peditField{
		{name: wordSrc, off: 12, len: 4, typ: peditTIPv4, retain: ru32},
		{name: wordDst, off: 16, len: 4, typ: peditTIPv4, retain: ru32},
		{name: wordTos, off: 1, len: 1, typ: peditTU32, retain: ru8},
		{name: "dsfield", prefix: true, off: 1, len: 1, typ: peditTU32, retain: ru8},
		{name: "ihl", off: 0, len: 1, typ: peditTU32, retain: 0x0f},
		{name: wordTTL, off: 8, len: 1, typ: peditTU32, retain: ru8, flags: peditAllowDec},
		{name: "protocol", off: 9, len: 1, typ: peditTU32, retain: ru8},
		{name: "precedence", prefix: true, off: 1, len: 1, typ: peditTU32, retain: ru8},
		{name: wordNofrag, off: 6, len: 1, typ: peditTU32, retain: 0x3F},
		{name: wordFirstfrag, off: 6, len: 1, typ: peditTU32, retain: 0x1F},
		{name: "ce", off: 6, len: 1, typ: peditTU32, retain: 0x80},
		{name: "df", off: 6, len: 1, typ: peditTU32, retain: 0x40},
		{name: "mf", off: 6, len: 1, typ: peditTU32, retain: 0x20},
		// exCut: the rest assume a 20-byte IP header (W237).
		{name: wordDport, off: 22, len: 2, typ: peditTU32, retain: ru16},
		{name: wordSport, off: 20, len: 2, typ: peditTU32, retain: ru16},
		{name: wordIcmpType, off: 20, len: 1, typ: peditTU32, retain: ru8},
		{name: wordIcmpCode, off: 20, len: 1, typ: peditTU32, retain: ru8}, // the type byte (W236)
	}},
	"ip6": {needEx: true, htype: xtcpnl.PeditHtypeIP6, exCut: -1, fields: []peditField{
		{name: wordSrc, off: 8, len: 16, typ: peditTIPv6, retain: ru32},
		{name: wordDst, off: 24, len: 16, typ: peditTIPv6, retain: ru32},
		{name: "flow_lbl", off: 0, len: 4, typ: peditTU32, retain: 0x0007ffff}, // 19 bits (W238)
		{name: "payload_len", off: 4, len: 2, typ: peditTU32, retain: ru16},
		{name: "nexthdr", off: 6, len: 1, typ: peditTU32, retain: ru8},
		{name: "hoplimit", off: 7, len: 1, typ: peditTU32, retain: ru8, flags: peditAllowDec},
		{name: "traffic_class", off: 1, len: 1, typ: peditTU32, retain: ru8, tcShift: true},
	}},
	"icmp": {exCut: -1},
	"tcp": {needEx: true, htype: xtcpnl.PeditHtypeTCP, exCut: -1, fields: []peditField{
		{name: wordSport, off: 0, len: 2, typ: peditTU32, retain: ru16},
		{name: wordDport, off: 2, len: 2, typ: peditTU32, retain: ru16},
		{name: wordFlags, off: 13, len: 1, typ: peditTU32, retain: ru8},
	}},
	"udp": {needEx: true, htype: xtcpnl.PeditHtypeUDP, exCut: -1, fields: []peditField{
		{name: wordSport, off: 0, len: 2, typ: peditTU32, retain: ru16},
		{name: wordDport, off: 2, len: 2, typ: peditTU32, retain: ru16},
	}},
	"eth": {needEx: true, htype: xtcpnl.PeditHtypeEth, exCut: -1, fields: []peditField{
		{name: wordType, off: 12, len: 2, typ: peditTU32, retain: ru16},
		{name: wordDst, off: 0, len: 6, typ: peditTMAC, retain: ru32},
		{name: wordSrc, off: 6, len: 6, typ: peditTMAC, retain: ru32},
	}},
}

// peditLayer is a p_pedit_<kind>'s parse_peopt: args starts at the field
// word. rest is what it writes back, which parse_munge keeps only when ok.
func (r *runner) peditLayer(h *peditHdr, s *peditSel, k *peditKey, args []string) (rest []string, ok bool, err error) {
	if len(args) < 2 || h.fields == nil || (h.needEx && !s.extended) {
		return args, false, nil
	}
	k.htype = h.htype
	if !s.extended {
		k.htype = xtcpnl.PeditHtypeNetwork // ip only: the rest need ex
	}
	for i, f := range h.fields {
		if i == h.exCut && s.extended {
			return args, false, nil
		}
		if !f.is(args[0]) {
			continue
		}
		k.off = f.off
		rest, ok, err = r.peditCmd(s, k, args[1:], f.len, f.typ, f.retain, f.flags)
		if ok && f.tcShift {
			key := &s.keys[len(s.keys)-1]
			key.Mask = htonl(htonl(key.Mask)<<4 | 0xf)
			key.Val = htonl(htonl(key.Val) << 4)
		}
		return rest, ok, err
	}
	return args, false, nil
}
