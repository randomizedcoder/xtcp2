package xtcpnl

import "encoding/binary"

// This file is the encode half of the filter and action structs a `tc
// filter` write carries: an Append per struct, laid out field for field as
// include/uapi/linux/pkt_cls.h and tc_act/tc_gact.h have them at v7.4-rc4,
// so decode(Append(x)) is x. Which attribute each goes in, and the order,
// are the parser's business (tc/f_u32.c, tc/m_gact.c at iproute2 v7.2.0).
//
// Like xtcpnl_tc_qencode.go they are not behind a write tag: laying out a
// struct sends nothing, and the round-trip tests want every build.

// Append lays out k, struct tc_u32_key (pkt_cls.h:241): mask and val
// big-endian, off and offmask host ints.
func (k TcU32Key) Append(b []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, k.Mask)
	b = binary.BigEndian.AppendUint32(b, k.Val)
	b = appendS32(b, k.Off)
	return appendS32(b, k.Offmask)
}

// Append lays out s, struct tc_u32_sel (pkt_cls.h:248), and its keys:
// flags, offshift, nkeys, the pad byte, offmask (big-endian), off, offoff,
// hoff and hmask (big-endian), then each key. nkeys is s.NKeys as given,
// so a header claiming more keys than Keys holds is laid out as claimed;
// f_u32.c sends sizeof(sel) + nkeys keys, which a caller passes as Keys.
func (s TcU32Sel) Append(b []byte) []byte {
	b = append(b, s.Flags, s.Offshift, s.NKeys, 0)
	b = binary.BigEndian.AppendUint16(b, s.Offmask)
	b = appendU16(b, s.Off)
	b = appendS16(b, s.Offoff)
	b = appendS16(b, s.Hoff)
	b = binary.BigEndian.AppendUint32(b, s.Hmask)
	for _, k := range s.Keys {
		b = k.Append(b)
	}
	return b
}

// Append lays out m, struct tc_u32_mark (pkt_cls.h:265). f_u32.c's
// parse_mark never sets success, so tc sends what its stack held there
// (W81); a caller passes 0.
func (m TcU32Mark) Append(b []byte) []byte {
	return appendU32(appendU32(appendU32(b, m.Val), m.Mask), m.Success)
}

// Append lays out g, struct tc_gact (tc_gact.h:8): tc_gen's index, capab,
// action, refcnt and bindcnt.
func (g TcGact) Append(b []byte) []byte {
	b = appendU32(appendU32(b, g.Index), g.Capab)
	return appendS32(appendS32(appendS32(b, g.Action), g.Refcnt), g.Bindcnt)
}

// Append lays out p, struct tc_gact_p (tc_gact.h:13): ptype, pval,
// paction.
func (p TcGactP) Append(b []byte) []byte {
	return appendS32(appendU16(appendU16(b, p.Ptype), p.Pval), p.Paction)
}
