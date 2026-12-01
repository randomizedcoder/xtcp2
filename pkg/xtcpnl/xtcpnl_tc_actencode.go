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

// The parms structs of increment 13's kinds (gotc 23P). ct, gate and the
// bpf action's parms are plain tc_gen (tc_ct.h:40, tc_gate.h:9,
// tc_bpf.h:11), which TcGen.Append lays out as is.

// Append lays out k, struct tc_pedit_key (tc_pedit.h:52): mask, val, off,
// at, offmask, shift. Val and Mask are as the host reads them; pack_key32
// and its kin (tc/m_pedit.c:153) store them in network order already.
func (k TcPeditKey) Append(b []byte) []byte {
	b = appendU32(appendU32(appendU32(b, k.Mask), k.Val), k.Off)
	return appendU32(appendU32(appendU32(b, k.At), k.Offmask), k.Shift)
}

// TcPeditSel is struct tc_pedit_sel (tc_pedit.h:61) with its keys, as
// m_pedit.c:697-703 sends it in PARMS or PARMS_EX: sizeof(sel.sel) plus
// nkeys keys. Nkeys is its own field, as on the read side (TcPeditOpt);
// tc always sends len(Keys).
type TcPeditSel struct {
	TcGen
	Nkeys uint8
	Flags uint8
	Keys  []TcPeditKey
}

// Append lays out s: tc_gen, nkeys, flags, the two bytes of padding that
// align keys[] to 4 (zero: m_pedit.c:626 starts from `= {}`), then each
// key.
func (s TcPeditSel) Append(b []byte) []byte {
	b = append(s.TcGen.Append(b), s.Nkeys, s.Flags, 0, 0)
	for _, k := range s.Keys {
		b = k.Append(b)
	}
	return b
}

// TcTunnelKey is struct tc_tunnel_key (tc_tunnel_key.h:15): tc_gen and
// t_action (TcaTunnelKeyActSet or TcaTunnelKeyActRelease, 0 when tc sends
// neither, W253).
type TcTunnelKey struct {
	TcGen
	TAction int32
}

// Append lays out t, 24 bytes.
func (t TcTunnelKey) Append(b []byte) []byte { return appendS32(t.TcGen.Append(b), t.TAction) }

// TcIfe is struct tc_ife (tc_ife.h:13): tc_gen and flags (IfeEncode or 0).
type TcIfe struct {
	TcGen
	Flags uint16
}

// Append lays out i: tc_gen, flags, and the two bytes of tail padding the
// struct's 4-byte alignment adds. m_ife.c:53 zeroes the struct with
// `= { 0 }`, so tc sends zeros there (W275, as W214 for connmark).
func (i TcIfe) Append(b []byte) []byte {
	return append(appendU16(i.TcGen.Append(b), i.Flags), 0, 0)
}

// Append lays out x, struct sock_filter (filter.h:24): code, jt, jf, k,
// in host order, as bpf_parse_ops (lib/bpf_legacy.c:320) fills it and the
// kernel copies it.
func (x TcBpfInsn) Append(b []byte) []byte {
	return appendU32(append(appendU16(b, x.Code), x.Jt, x.Jf), x.K)
}
