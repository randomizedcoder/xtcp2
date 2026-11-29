package xtcpnl

// The encode half of xtcpnl_tc_aqm.go (gotc 19P): an Append per struct an
// increment-16 qdisc write carries, laid out field for field as
// include/uapi/linux/pkt_sched.h has it at v7.4-rc4, so decode(Append(x))
// is x. The attribute each goes in, and the order, are the tc parser's
// business (tc/q_*.c at iproute2 v7.2.0). The flat u32/u8 attributes of
// codel, pie, fq_pie, hhf, cake and dualpi2 need no struct: AttrBuilder's
// PutU32 and PutU8 lay them out.

// Append lays out q, struct tc_red_qopt (pkt_sched.h:267); struct
// tc_choke_qopt (pkt_sched.h:386) has the same layout.
func (q TcRedQopt) Append(b []byte) []byte {
	b = appendU32(appendU32(appendU32(b, q.Limit), q.QthMin), q.QthMax)
	return append(b, q.Wlog, q.Plog, q.ScellLog, q.Flags)
}

// DecodeTcGredQopt decodes one struct tc_gred_qopt (pkt_sched.h:346).
func DecodeTcGredQopt(b []byte) (TcGredQopt, error) {
	if err := tcNeed(b, TcGredQoptSizeCst, "tc_gred_qopt"); err != nil {
		return TcGredQopt{}, err
	}
	r := tcRd{b: b}
	return TcGredQopt{Limit: r.u32(), QthMin: r.u32(), QthMax: r.u32(), DP: r.u32(), Backlog: r.u32(),
		Qave: r.u32(), Forced: r.u32(), Early: r.u32(), Other: r.u32(), Pdrop: r.u32(), Wlog: r.u8(),
		Plog: r.u8(), ScellLog: r.u8(), Prio: r.u8(), Packets: r.u32(), Bytesin: r.u32()}, nil
}

// Append lays out q, struct tc_gred_qopt (pkt_sched.h:346).
func (q TcGredQopt) Append(b []byte) []byte {
	for _, v := range [...]uint32{q.Limit, q.QthMin, q.QthMax, q.DP, q.Backlog, q.Qave, q.Forced, q.Early,
		q.Other, q.Pdrop} {
		b = appendU32(b, v)
	}
	b = append(b, q.Wlog, q.Plog, q.ScellLog, q.Prio)
	return appendU32(appendU32(b, q.Packets), q.Bytesin)
}

// DecodeTcGredSopt decodes a struct tc_gred_sopt (pkt_sched.h:366).
func DecodeTcGredSopt(b []byte) (TcGredSopt, error) {
	if err := tcNeed(b, TcGredSoptSizeCst, "tc_gred_sopt"); err != nil {
		return TcGredSopt{}, err
	}
	r := tcRd{b: b}
	return TcGredSopt{DPs: r.u32(), DefDP: r.u32(), Grio: r.u8(), Flags: r.u8(), Pad1: r.u16()}, nil
}

// Append lays out s, struct tc_gred_sopt (pkt_sched.h:366).
func (s TcGredSopt) Append(b []byte) []byte {
	b = appendU32(appendU32(b, s.DPs), s.DefDP)
	return appendU16(append(b, s.Grio, s.Flags), s.Pad1)
}

// Append lays out q, struct tc_sfb_qopt (pkt_sched.h:677).
func (q TcSfbQopt) Append(b []byte) []byte {
	for _, v := range [...]uint32{q.RehashInterval, q.WarmupTime, q.Max, q.BinSize, q.Increment,
		q.Decrement, q.Limit, q.PenaltyRate, q.PenaltyBurst} {
		b = appendU32(b, v)
	}
	return b
}

// TcPlugQoptSizeCst is sizeof(struct tc_plug_qopt).
const TcPlugQoptSizeCst = 8

// The TCQ_PLUG_* actions (pkt_sched.h:162-165).
const (
	TcqPlugBufferCst            = 0
	TcqPlugReleaseOneCst        = 1
	TcqPlugReleaseIndefiniteCst = 2
	TcqPlugLimitCst             = 3
)

// TcPlugQopt is struct tc_plug_qopt (pkt_sched.h:167): an int action and a
// u32 limit. sch_plug has no dump (K41), so only a write carries it.
type TcPlugQopt struct {
	Action int32
	Limit  uint32
}

// DecodeTcPlugQopt decodes a struct tc_plug_qopt.
func DecodeTcPlugQopt(b []byte) (TcPlugQopt, error) {
	if err := tcNeed(b, TcPlugQoptSizeCst, "tc_plug_qopt"); err != nil {
		return TcPlugQopt{}, err
	}
	r := tcRd{b: b}
	return TcPlugQopt{Action: r.s32(), Limit: r.u32()}, nil
}

// Append lays out q, struct tc_plug_qopt (pkt_sched.h:167).
func (q TcPlugQopt) Append(b []byte) []byte { return appendU32(appendS32(b, q.Action), q.Limit) }

// AppendNlaBitfield32 lays out struct nla_bitfield32 (netlink.h:265): the
// value, then the selector. red's TCA_RED_FLAGS is one (q_red.c:191).
func AppendNlaBitfield32(b []byte, value, selector uint32) []byte {
	return appendBitfield32(b, value, selector)
}
