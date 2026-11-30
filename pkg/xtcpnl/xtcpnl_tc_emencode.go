package xtcpnl

// This file is the encode half of an ematch tree, as a `tc filter` write
// of basic, cgroup or flow carries it: an Append per struct, laid out field
// for field as include/uapi/linux/pkt_cls.h, tc_ematch/tc_em_cmp.h,
// tc_em_nbyte.h, tc_em_meta.h and can.h have them at v7.4-rc4, so
// decode(Append(x)) is x for every value a field can hold. Which nest each
// goes in, and the order, are tc/m_ematch.c's business and each module's
// parse_eopt (tc/em_*.c, iproute2 v7.2.0).
//
// The match headers and payloads go through addraw_l rather than addattr_l
// (AttrBuilder.PutRaw). Like xtcpnl_tc_fencode.go these are not behind a
// write tag: laying out a struct sends nothing.

// Append lays out h, struct tcf_ematch_tree_hdr (pkt_cls.h:724):
// nmatches and progid, host order.
func (h TcfEmatchTreeHdr) Append(b []byte) []byte {
	return appendU16(appendU16(b, h.NMatches), h.ProgID)
}

// Append lays out h, struct tcf_ematch_hdr (pkt_cls.h:737): matchid,
// kind, flags and pad, host order.
func (h TcfEmatchHdr) Append(b []byte) []byte {
	return appendU16(appendU16(appendU16(appendU16(b, h.MatchID), h.Kind), h.Flags), h.Pad)
}

// Append lays out c, struct tcf_em_cmp (tc_em_cmp.h:8): val, mask, off,
// then the four 4-bit fields two to a byte, the first in the low nibble
// (align|flags, layer|opnd), as GCC packs them on a little-endian target.
// A field wider than four bits keeps its low nibble, as a C bitfield
// assignment does.
func (c TcfEmCmp) Append(b []byte) []byte {
	b = appendU32(appendU32(b, c.Val), c.Mask)
	b = appendU16(b, c.Off)
	return append(b, c.Align&0xF|c.Flags<<4, c.Layer&0xF|c.Opnd<<4)
}

// Append lays out n, struct tcf_em_nbyte (tc_em_nbyte.h:8), and its
// needle: off, then len:12 and layer:4 in one little-endian u16 (len the
// low twelve bits), then Needle as given. em_nbyte.c assigns the needle's
// length to the 12-bit field, so a caller passes Len as tc computes it and
// Append keeps its low twelve bits (W136: a 4096-byte needle is len 0).
func (n TcfEmNbyte) Append(b []byte) []byte {
	b = appendU16(b, n.Off)
	b = appendU16(b, n.Len&0xFFF|uint16(n.Layer&0xF)<<12)
	return append(b, n.Needle...)
}

// Append lays out f, struct can_filter (can.h:288): can_id and can_mask,
// host order.
func (f CanFilter) Append(b []byte) []byte {
	return appendU32(appendU32(b, f.ID), f.Mask)
}

// Append lays out v, struct tcf_meta_val (tc_em_meta.h:17): kind, shift
// and op. struct tcf_meta_hdr (tc_em_meta.h:88) is the left value and
// then the right.
func (v TcfMetaVal) Append(b []byte) []byte {
	return append(appendU16(b, v.Kind), v.Shift, v.Op)
}
