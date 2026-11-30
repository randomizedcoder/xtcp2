package xtcpnl

// This file is the encode half of the parms structs increment 12's action
// kinds carry (gotc 22P): an Append per struct, laid out field for field
// as include/uapi/linux/pkt_cls.h and include/uapi/linux/tc_act/*.h have
// them at v7.4-rc4, so the read side's ParseTc<Kind> gets x back. Which
// attribute each goes in, and the order, are the parser's business
// (tc/m_police.c, m_mirred.c, ... at iproute2 v7.2.0).
//
// Like xtcpnl_tc_fencode.go they are not behind a write tag: laying out a
// struct sends nothing, and the round-trip tests want every build.

// Append lays out g, tc_gen (pkt_cls.h:179): index, capab, action, refcnt,
// bindcnt. It is the whole parms struct of skbedit (tc_skbedit.h:21),
// simple (tc_defact.h:7), ctinfo (tc_ctinfo.h:8) and sample
// (tc_sample.h:9).
func (g TcGen) Append(b []byte) []byte {
	b = appendU32(appendU32(b, g.Index), g.Capab)
	return appendS32(appendS32(appendS32(b, g.Action), g.Refcnt), g.Bindcnt)
}

// Append lays out p, struct tc_police (pkt_cls.h:148): index, action,
// limit, burst, mtu, rate and peakrate (tc_ratespec each), refcnt,
// bindcnt, capab. It has no tc_gen: its fields are in their own order.
func (p TcPolice) Append(b []byte) []byte {
	b = appendS32(appendU32(b, p.Index), p.Action)
	b = appendU32(appendU32(appendU32(b, p.Limit), p.Burst), p.Mtu)
	b = p.PeakRate.Append(p.Rate.Append(b))
	return appendU32(appendS32(appendS32(b, p.Refcnt), p.Bindcnt), p.Capab)
}

// Append lays out m, struct tc_mirred (tc_mirred.h:13): tc_gen, eaction,
// ifindex.
func (m TcMirred) Append(b []byte) []byte {
	return appendU32(appendS32(m.TcGen.Append(b), m.Eaction), m.Ifindex)
}

// Append lays out a, the tc_gen-and-one-word structs: tc_vlan's v_action
// (tc_vlan.h:17), tc_mpls's m_action (tc_mpls.h:15), tc_csum's
// update_flags (tc_csum.h:27). The int fields are laid out as their bits.
func (a TcActInt) Append(b []byte) []byte { return appendU32(a.TcGen.Append(b), a.V) }

// Append lays out n, struct tc_nat (tc_nat.h:19): tc_gen, old_addr,
// new_addr and mask as sent (network order), flags.
func (n TcNat) Append(b []byte) []byte {
	b = n.TcGen.Append(b)
	b = append(append(append(b, n.OldAddr[:]...), n.NewAddr[:]...), n.Mask[:]...)
	return appendU32(b, n.Flags)
}

// Append lays out c, struct tc_connmark (tc_connmark.h:8): tc_gen, zone,
// and the two bytes of tail padding the struct's 4-byte alignment adds.
// m_connmark.c:38 zeroes the struct with `= {}`, so tc sends zeros there
// (W214).
func (c TcConnmark) Append(b []byte) []byte {
	return append(appendU16(c.TcGen.Append(b), c.Zone), 0, 0)
}

// Append lays out s, struct tc_skbmod (tc_skbmod.h:17): tc_gen, four bytes
// of padding that align the u64, then flags. m_skbmod.c:57 memsets the
// struct, so the padding is zero.
func (s TcSkbmod) Append(b []byte) []byte {
	b = append(s.TcGen.Append(b), 0, 0, 0, 0)
	return appendU64(b, s.Flags)
}
