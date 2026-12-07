package xtcpnl

// This file is the request side of the wire: the attribute encoder and the
// generic request builder that BuildDumpRequest and the per-family builders sit
// on top of.
//
// It exists because request attributes are not optional. `ip link show` sends
// IFLA_EXT_MASK = RTEXT_FILTER_VF|RTEXT_FILTER_SKIP_STATS, and SKIP_STATS is
// what suppresses IFLA_STATS and IFLA_STATS64 in the reply. A request built
// without it gets two extra attributes back, both of them counters that change
// while the dump is being taken — so omitting the encoder does not merely lose
// a filter, it makes reply comparison intractable. See
// pkg/nlparity/nlparity_golden_test.go for the measured bytes.
//
// The read-only invariant is enforced here rather than left as a convention.
// docs/netlink/coverage-expansion.md states it as prose; BuildRequest turns it
// into a returned error. The write path has its own, separate entry point,
// BuildWriteRequest, which admits a closed set of write types and nothing else
// (docs/netlink/link-write-path.md, decision 1, and addr-write-path.md, Phase
// 4). goip only ever writes
// what it builds to a file; nothing here sends.
//
// The encoder mirrors iproute2's addattr_l (lib/libnetlink.c): a fixed,
// caller-provided buffer with a bounds check, rta_len counting its own header,
// and nlmsg_len advanced by the 4-byte-ALIGNED attribute length so an
// attribute's padding is part of the message.

import (
	"encoding/binary"
	"errors"

	"golang.org/x/sys/unix"
)

var (
	// ErrNotAGetRequest indicates a message type outside the read-only
	// allowlist: anything that is not an RTM_GET* or NLMSG_NOOP.
	ErrNotAGetRequest = errors.New("xtcpnl: only RTM_GET* and NLMSG_NOOP may be built")
	// ErrAttrNoSpace indicates the attribute, including its alignment padding,
	// does not fit in the builder's remaining buffer. The buffer is left
	// unmodified.
	ErrAttrNoSpace = errors.New("xtcpnl: attribute exceeds the builder's buffer")
	// ErrAttrTooLong indicates a payload too large for rta_len, which is a
	// uint16 counting its own 4-byte header.
	ErrAttrTooLong = errors.New("xtcpnl: attribute payload overflows rta_len")
	// ErrBadFamilyHdr indicates a family header whose length does not match
	// what the message type requires. Both too short and too long are errors —
	// see BuildRequest for why.
	ErrBadFamilyHdr = errors.New("xtcpnl: family header length wrong for the message type")
	// ErrNotAnAdmittedWrite indicates a message type outside the write gate:
	// anything that is not RTM_NEWROUTE, RTM_DELROUTE, RTM_NEWLINK,
	// RTM_DELLINK, RTM_NEWADDR or RTM_DELADDR. It is named for the set, not a
	// family, so admitting a type later does not rename it.
	ErrNotAnAdmittedWrite = errors.New("xtcpnl: only RTM_NEWROUTE, RTM_DELROUTE, RTM_NEWLINK, RTM_DELLINK, RTM_NEWADDR and RTM_DELADDR may be built as writes")
	// ErrNestNotOpen indicates an EndNest whose mark points past the
	// builder's cursor, so no nest header can be there: a mark from another
	// builder, or one taken before a Reset.
	ErrNestNotOpen = errors.New("xtcpnl: EndNest without a matching BeginNest")
)

// RtaMaxPayloadCst is the largest payload one rtattr can carry. rta_len is a
// uint16 and counts the 4-byte header, so the payload tops out 4 short of
// 0xffff.
const RtaMaxPayloadCst = 0xffff - RTAttrSizeCst

// IsGetRequestType reports whether msgType is an RTM_GET*.
//
// This is arithmetic rather than a list of constants, and that is deliberate.
// The kernel lays rtnetlink types out in groups of four from RTM_BASE — NEW,
// DEL, GET, SET — so a GET is always RTM_BASE + 4k + 2. Checked against every
// entry in linux/include/uapi/linux/rtnetlink.h's RTM enum, including the
// groups with missing members: RTM_GETNEIGHTBL (66) has no DEL, RTM_GETDCB
// (78) has neither NEW nor DEL, RTM_GETSTATS (94) has no DEL, and all three
// still land on residue 2 because the kernel keeps the slot empty rather than
// shifting the group.
//
// The rule is imprecise in exactly one direction, and it is the harmless one.
// It accepts an unallocated GET slot — 54 has no RTM_GETPREFIX, since
// RTM_NEWPREFIX (52) is notification-only — and the kernel answers such a
// request with an error. It can never accept a NEW, DEL or SET, because those
// occupy residues 0, 1 and 3 by construction. A list, by contrast, silently
// rejects every family added upstream after it was written.
func IsGetRequestType(msgType uint16) bool {
	return msgType >= uint16(unix.RTM_BASE) && (msgType-uint16(unix.RTM_BASE))%4 == 2
}

// IsBuildableRequestType reports whether BuildRequest will accept msgType:
// any RTM_GET*, plus NLMSG_NOOP.
//
// NLMSG_NOOP is the only control type in the set. NLMSG_ERROR, NLMSG_DONE and
// NLMSG_OVERRUN are kernel-to-userspace messages — nothing in userspace has a
// reason to send one, so they are rejected rather than permitted for symmetry.
func IsBuildableRequestType(msgType uint16) bool {
	if msgType == uint16(unix.NLMSG_NOOP) {
		return true
	}
	return IsGetRequestType(msgType)
}

// AttrBuilder appends rtattr TLVs to a caller-provided buffer.
//
// The buffer is fixed, not grown, which mirrors addattr_l's
// `(struct nlmsghdr *n, int maxlen, ...)` contract and keeps the encoder
// allocation-free on a path pkg/xtcp calls per namespace reconcile. Callers
// size a local array the way iproute2 sizes its `char buf[...]`:
//
//	var raw [64]byte
//	ab := NewAttrBuilder(raw[:])
//	if err := ab.PutU32(uint16(unix.IFLA_EXT_MASK), extMask); err != nil {
//		return nil, err
//	}
//	return BuildRequest(uint16(unix.RTM_GETLINK), flags, seq, hdr, ab.Bytes())
//
// The zero value has a nil buffer, so every Put fails with ErrAttrNoSpace. It
// is safe but useless; use NewAttrBuilder.
//
// A failed Put leaves the buffer byte-for-byte as it was, so a caller that
// ignores one error does not ship a half-written attribute.
type AttrBuilder struct {
	buf []byte
	n   int
}

// NewAttrBuilder returns a builder writing into buf. It does not clear buf;
// only the bytes an attribute occupies, including its padding, are written.
func NewAttrBuilder(buf []byte) AttrBuilder {
	return AttrBuilder{buf: buf}
}

// Len returns the number of bytes written so far, padding included.
func (a *AttrBuilder) Len() int { return a.n }

// Bytes returns the attributes written so far. It aliases the caller's buffer.
func (a *AttrBuilder) Bytes() []byte { return a.buf[:a.n] }

// Reset rewinds the builder to empty without touching the buffer's contents.
func (a *AttrBuilder) Reset() { a.n = 0 }

// reserve writes an attribute header for a payloadLen-byte payload, zeroes the
// payload region and its alignment padding, advances the cursor, and returns
// the payload region for the caller to fill.
//
// Zeroing is not tidiness. The buffer belongs to the caller and may hold
// anything — a previous request, or uninitialized stack — and a stale byte in
// an attribute's padding is a wire difference that no decoder would notice and
// a byte-for-byte parity comparison would.
func (a *AttrBuilder) reserve(atype uint16, payloadLen int) ([]byte, error) {
	if payloadLen < 0 || payloadLen > RtaMaxPayloadCst {
		return nil, ErrAttrTooLong
	}

	alen := RTAttrSizeCst + payloadLen
	adv := alen + FourByteAlignPadding(alen)

	// Written as a subtraction so a large payloadLen cannot overflow the sum.
	if adv > len(a.buf)-a.n {
		return nil, ErrAttrNoSpace
	}

	b := a.buf[a.n : a.n+adv]
	binary.LittleEndian.PutUint16(b[0:2], uint16(alen)) // rta_len
	binary.LittleEndian.PutUint16(b[2:4], atype)        // rta_type
	for i := RTAttrSizeCst; i < adv; i++ {
		b[i] = 0
	}

	a.n += adv
	return b[RTAttrSizeCst:alen], nil
}

// PutU8 appends a one-byte attribute.
//
// It goes through PutBytes rather than indexing the reserved payload: a
// one-element copy and a `p[0] =` do the same thing, and only one of them has
// an index that could be wrong. Behavior is unchanged — PutBytes reserves
// len(v) and copies, which for a single byte is exactly what this did.
func (a *AttrBuilder) PutU8(atype uint16, v uint8) error {
	return a.PutBytes(atype, []byte{v})
}

// PutU16 appends a two-byte host-order attribute, iproute2's addattr16:
// rta_len is 6 and the two bytes after the value are padding.
func (a *AttrBuilder) PutU16(atype uint16, v uint16) error {
	p, err := a.reserve(atype, 2)
	if err != nil {
		return err
	}
	binary.LittleEndian.PutUint16(p, v)
	return nil
}

// PutS32 appends a four-byte signed attribute: the same bytes as PutU32 of
// the two's complement, which is all addattr32 of an int does.
func (a *AttrBuilder) PutS32(atype uint16, v int32) error {
	return a.PutU32(atype, uint32(v))
}

// PutU32 appends a four-byte host-order attribute. This is the common shape:
// IFLA_EXT_MASK, IFLA_MASTER, RTA_TABLE and IFA_FLAGS are all u32 selectors.
func (a *AttrBuilder) PutU32(atype uint16, v uint32) error {
	p, err := a.reserve(atype, 4)
	if err != nil {
		return err
	}
	binary.LittleEndian.PutUint32(p, v)
	return nil
}

// PutString appends a NUL-terminated string attribute, matching iproute2's
// addattrstrz — which is addattr_l with strlen(s)+1, so the terminator is
// inside rta_len rather than being padding. An empty string still costs one
// byte of payload.
func (a *AttrBuilder) PutString(atype uint16, s string) error {
	p, err := a.reserve(atype, len(s)+1)
	if err != nil {
		return err
	}
	copy(p, s) // p[len(s)] is the NUL, already zeroed by reserve
	return nil
}

// PutBytes appends an opaque payload — a MAC, an IP, a pre-encoded nest.
// A zero-length value is legal and yields a bare 4-byte attribute, which is
// how the kernel spells a flag-style attribute.
func (a *AttrBuilder) PutBytes(atype uint16, v []byte) error {
	p, err := a.reserve(atype, len(v))
	if err != nil {
		return err
	}
	copy(p, v)
	return nil
}

// PutRaw appends v with no attribute header, iproute2's addraw_l
// (lib/libnetlink.c:1395 at v7.2.0): the bytes, then zeros to the next
// four-byte boundary. tc's ematch tree carries each match's header and
// payload this way, inside the match's nest. Like every Put, one that
// doesn't fit writes nothing and is ErrAttrNoSpace.
func (a *AttrBuilder) PutRaw(v []byte) error {
	adv := len(v) + FourByteAlignPadding(len(v))
	// Written as a subtraction so a large v cannot overflow the sum.
	if adv > len(a.buf)-a.n {
		return ErrAttrNoSpace
	}
	b := a.buf[a.n : a.n+adv]
	n := copy(b, v)
	for i := n; i < adv; i++ {
		b[i] = 0
	}
	a.n += adv
	return nil
}

// NestMark is an open nest: the offset of its header in the builder. It is
// returned by BeginNest and consumed by EndNest.
type NestMark struct {
	off int
}

// BeginNest opens a nested attribute, iproute2's addattr_nest: a bare 4-byte
// header whose rta_len EndNest fills in once the inner attributes are written.
//
// The type is written as given. iproute2 does not set NLA_F_NESTED on the
// nests a write carries (IFLA_LINKINFO, IFLA_INFO_DATA, RTA_METRICS), and a
// byte-for-byte parity comparison would see the bit, so it is the caller's to
// add if a nest ever needs it.
func (a *AttrBuilder) BeginNest(atype uint16) (NestMark, error) {
	m := NestMark{off: a.n}
	if _, err := a.reserve(atype, 0); err != nil {
		return NestMark{}, err
	}
	return m, nil
}

// Mark is the nest a failed addattr_nest returns: NLMSG_TAIL, with no
// header written there. EndNest on it then sets the rta_len of whatever
// attribute was written at the mark since, to everything from there to the
// cursor, as addattr_nest_end does to tc's message (the broken nest of
// gotc's W293); with nothing written since, EndNest is ErrNestNotOpen and
// changes nothing, as tc's write lands past nlmsg_len.
func (a *AttrBuilder) Mark() NestMark { return NestMark{off: a.n} }

// EndNest closes the nest m opened, iproute2's addattr_nest_end: rta_len
// becomes everything from the nest header to the cursor, inner padding
// included, because every inner attribute already advanced the cursor by its
// aligned length.
//
// A nest whose contents overflow rta_len is removed whole: the cursor rewinds
// to m, and ErrAttrTooLong is returned. That keeps the "a failed Put leaves
// the buffer as it was" rule for the nest as a unit. Nests close innermost
// first; closing an outer one first leaves the inner rta_len 4 and is a
// caller bug no check here can see.
func (a *AttrBuilder) EndNest(m NestMark) error {
	if m.off < 0 || m.off+RTAttrSizeCst > a.n {
		return ErrNestNotOpen
	}
	l := a.n - m.off
	if l > 0xffff {
		a.n = m.off
		return ErrAttrTooLong
	}
	binary.LittleEndian.PutUint16(a.buf[m.off:m.off+2], uint16(l))
	return nil
}

// BuildRequest lays out a netlink request: a 16-byte nlmsghdr, then the fixed
// family header for msgType, then a pre-encoded attribute stream.
//
// NLM_F_REQUEST is ORed into flags unconditionally. A netlink message without
// it is not a request and the kernel will not answer it, and this function
// builds nothing else.
//
// nlmsg_pid is left 0: the kernel fills in the peer port id on the way back,
// and a request carrying a non-zero pid is how a capture tells a reply from a
// request (see pkg/nlparity).
//
// # The read-only invariant, and why it is enforced on the message type
//
// msgType must be an RTM_GET* or NLMSG_NOOP; anything else returns
// ErrNotAGetRequest. That is the whole of the write guard, and it has to be,
// because the flags cannot help: the kernel overloads the same bits by message
// type. NLM_F_ROOT and NLM_F_REPLACE are both 0x100, NLM_F_MATCH and
// NLM_F_EXCL are both 0x200, NLM_F_ATOMIC and NLM_F_CREATE are both 0x400
// (linux/include/uapi/linux/netlink.h:70-79). So NLM_F_DUMP — ROOT|MATCH,
// 0x300 — is bit-identical to REPLACE|EXCL. Refusing "write flags" is not
// something that can be written down, and a GET can never mutate whatever bits
// are set.
//
// Attributes on a GET select and filter; they do not mutate. IFLA_EXT_MASK
// chooses which optional attributes the reply carries, IFLA_IFNAME chooses
// which row. That is why an encoder is compatible with a read-only library.
//
// # The family header must match exactly
//
// A mismatch in either direction returns ErrBadFamilyHdr. Too short is
// obviously wrong. Too long is worse than it looks: the bytes past the struct
// land exactly where the kernel reads the first rta_len and rta_type, so a
// 20-byte "ifinfomsg" produces a request the kernel parses as having a
// garbage-length attribute. The attrs argument exists so no caller ever needs
// to do that.
//
// Message types this package does not model — FamilyHdrLen returns -1, e.g.
// RTM_GETDCB, whose dcbmsg no request here builds yet — are not checked.
// There is nothing to check against, and refusing them would block every
// family added later. RTM_GETRULE, RTM_GETQDISC, RTM_GETTFILTER and then
// RTM_GETACTION used to be the example in this sentence and are now modeled; when the next family lands,
// move the example rather than deleting it, because an unchecked type is the
// interesting case, not a footnote.
func BuildRequest(msgType, flags uint16, seq uint32, familyHdr, attrs []byte) ([]byte, error) {
	if !IsBuildableRequestType(msgType) {
		return nil, ErrNotAGetRequest
	}
	if want := FamilyHdrLen(msgType); want >= 0 && len(familyHdr) != want {
		return nil, ErrBadFamilyHdr
	}

	return layoutRequest(msgType, flags|uint16(unix.NLM_F_REQUEST), seq, familyHdr, attrs), nil
}

// IsAdmittedWriteType reports whether BuildWriteRequest will accept msgType.
//
// This is a list, where IsGetRequestType is arithmetic, and the difference is
// the point. The read gate admits every GET because a GET cannot mutate, so a
// family added upstream should pass. The write gate admits only what goip has
// an encoder and a parity target for, so a family added upstream must not.
// RTM_SETLINK is left out: iproute2 sends RTM_NEWLINK for `ip link set`
// (do_iplink, ip/iplink.c), so it has no parity target. The address pair is
// what do_ipaddr sends: RTM_NEWADDR for add, change and replace, and
// RTM_DELADDR for delete (ip/ipaddress.c:2679-2687). The neighbor pair is
// do_ipneigh's: RTM_NEWNEIGH for add, change and replace, RTM_DELNEIGH for
// delete and for flush's copies (ip/ipneigh.c:747-755, :378). The rule pair is
// do_iprule's: RTM_NEWRULE for add and restore, RTM_DELRULE for delete and for
// flush's copies (ip/iprule.c:1246-1253, :618-620). The nexthop pair is
// do_ipnh's: RTM_NEWNEXTHOP for add and replace, RTM_DELNEXTHOP for delete and
// for flush's deletes (ip/ipnexthop.c:1456-1463, :140-160). The addrlabel pair
// is do_ipaddrlabel's: RTM_NEWADDRLABEL for add, RTM_DELADDRLABEL for delete
// and for flush's copies (ip/ipaddrlabel.c:252-255, :204). RTM_SETNEIGHTBL
// is `ip ntable change` (ip/ipntable.c:690) and RTM_SETSTATS is `ip stats set`
// (ip/ipstats.c:1247), each a lone set with no NEW or DEL beside it. The
// link property pair is iplink_prop's: RTM_NEWLINKPROP for add and
// RTM_DELLINKPROP for del (ip/iplink.c:1785-1788). RTM_SETLINK is `ip token
// set` and `del` (ip/iptoken.c:173), the only `ip` command that sends it.
// RTM_NEWNSID is `ip netns set` (set_netns_id_from_name, lib/namespace.c),
// with no DEL beside it: a namespace's nsid goes when the namespace does.
// The qdisc and class pairs are tc's: do_qdisc and do_class send
// RTM_NEWQDISC/RTM_NEWTCLASS for add, change, replace and link, and
// RTM_DELQDISC/RTM_DELTCLASS for delete (tc/tc_qdisc.c, tc/tc_class.c).
// The filter and chain pairs are tc_filter_modify's: do_filter sends
// RTM_NEWTFILTER for add, change and replace and RTM_DELTFILTER for
// delete, do_chain RTM_NEWCHAIN for add and RTM_DELCHAIN for delete
// (tc/tc_filter.c:752-803). The action pair is do_action's: RTM_NEWACTION
// for add, change and replace (tc_action_modify), RTM_DELACTION for delete
// (tc_action_gd) and flush (tc_act_list_or_flush with NLM_F_ROOT)
// (tc/m_action.c:869-914). RTM_NEWVLAN is bridge's `vlan set` and `vlan
// global set` (vlan_option_set and vlan_global_option_set, bridge/vlan.c:266-575);
// `vlan add` and `del` send RTM_SETLINK and RTM_DELLINK, already above.
// RTM_DELVLAN stays out: no bridge command sends it. RTM_NEWTUNNEL and
// RTM_DELTUNNEL are bridge's `vni add` and `vni del`/`delete` (vni_modify,
// bridge/vni.c:392-396); RTM_GETTUNNEL is `vni show`, a read.
func IsAdmittedWriteType(msgType uint16) bool {
	switch msgType {
	case uint16(unix.RTM_NEWROUTE), uint16(unix.RTM_DELROUTE),
		uint16(unix.RTM_NEWLINK), uint16(unix.RTM_DELLINK),
		uint16(unix.RTM_NEWADDR), uint16(unix.RTM_DELADDR),
		uint16(unix.RTM_NEWNEIGH), uint16(unix.RTM_DELNEIGH),
		uint16(unix.RTM_NEWRULE), uint16(unix.RTM_DELRULE),
		uint16(unix.RTM_NEWNEXTHOP), uint16(unix.RTM_DELNEXTHOP),
		uint16(unix.RTM_NEWADDRLABEL), uint16(unix.RTM_DELADDRLABEL),
		uint16(unix.RTM_SETNEIGHTBL), uint16(unix.RTM_SETSTATS),
		uint16(unix.RTM_NEWLINKPROP), uint16(unix.RTM_DELLINKPROP),
		uint16(unix.RTM_SETLINK), uint16(unix.RTM_NEWNSID),
		uint16(unix.RTM_NEWQDISC), uint16(unix.RTM_DELQDISC),
		uint16(unix.RTM_NEWTCLASS), uint16(unix.RTM_DELTCLASS),
		uint16(unix.RTM_NEWTFILTER), uint16(unix.RTM_DELTFILTER),
		uint16(unix.RTM_NEWCHAIN), uint16(unix.RTM_DELCHAIN),
		uint16(unix.RTM_NEWACTION), uint16(unix.RTM_DELACTION),
		uint16(unix.RTM_NEWVLAN),
		uint16(unix.RTM_NEWTUNNEL), uint16(unix.RTM_DELTUNNEL):
		return true
	}
	return false
}

// layoutRequest writes the bytes, with no validation. It is the single place
// an nlmsghdr is laid out on the request side, shared by BuildRequest,
// BuildWriteRequest and BuildDumpRequest so they cannot drift in how they pack
// a message.
func layoutRequest(msgType, flags uint16, seq uint32, familyHdr, attrs []byte) []byte {
	total := NlMsgHdrSizeCst + len(familyHdr) + len(attrs)
	b := make([]byte, total)

	binary.LittleEndian.PutUint32(b[0:4], uint32(total)) // nlmsg_len
	binary.LittleEndian.PutUint16(b[4:6], msgType)       // nlmsg_type
	binary.LittleEndian.PutUint16(b[6:8], flags)         // nlmsg_flags
	binary.LittleEndian.PutUint32(b[8:12], seq)          // nlmsg_seq
	// b[12:16] nlmsg_pid = 0 (kernel fills the peer pid)

	copy(b[NlMsgHdrSizeCst:], familyHdr)
	copy(b[NlMsgHdrSizeCst+len(familyHdr):], attrs)
	return b
}

// FamilyHdrLen returns the size of the fixed family header that follows the
// nlmsghdr for an rtnetlink message type, or -1 if this package does not model
// the type.
//
// The attribute stream starts after that header, so getting it wrong shifts
// every attribute. -1 rather than 0 because a zero-length family header is a
// real thing in netlink — NLMSG_NOOP and NLMSG_DONE have none — and must not
// be confused with "no idea".
func FamilyHdrLen(msgType uint16) int {
	switch msgType {
	case uint16(unix.RTM_GETLINK), uint16(unix.RTM_NEWLINK),
		uint16(unix.RTM_DELLINK), uint16(unix.RTM_SETLINK):
		return IfInfomsgSizeCst // struct ifinfomsg, 16
	case uint16(unix.RTM_NEWLINKPROP), uint16(unix.RTM_DELLINKPROP):
		// struct ifinfomsg too (rtnl_newlinkprop, net/core/rtnetlink.c), with
		// no GET member. Unmodeled, pkg/nlparity compared a link property
		// request by length alone.
		return IfInfomsgSizeCst
	case uint16(unix.RTM_GETADDR), uint16(unix.RTM_NEWADDR), uint16(unix.RTM_DELADDR):
		return IfAddrmsgSizeCst // struct ifaddrmsg, 8
	case uint16(unix.RTM_GETMULTICAST), uint16(unix.RTM_NEWMULTICAST):
		// struct ifaddrmsg too (inet_dump_ifmcaddr, net/ipv4/devinet.c), with
		// no DEL member: `ip maddress show` from iproute2 7.3.0.
		return IfAddrmsgSizeCst
	case uint16(unix.RTM_GETROUTE), uint16(unix.RTM_NEWROUTE), uint16(unix.RTM_DELROUTE):
		return RtMsgSizeCst // struct rtmsg, 12
	case uint16(unix.RTM_GETNEIGH), uint16(unix.RTM_NEWNEIGH), uint16(unix.RTM_DELNEIGH):
		return NdMsgSizeCst // struct ndmsg, 12
	case uint16(unix.RTM_GETRULE), uint16(unix.RTM_NEWRULE), uint16(unix.RTM_DELRULE):
		// struct fib_rule_hdr, 12. The same length as ndmsg and rtmsg, which
		// is why the test table pairs a rule request against those two: a
		// length check alone cannot tell the three apart, and only the
		// msgType case arm can.
		return FibRuleHdrSizeCst
	case uint16(unix.RTM_GETNEXTHOP), uint16(unix.RTM_NEWNEXTHOP), uint16(unix.RTM_DELNEXTHOP):
		return NhMsgSizeCst // struct nhmsg, 8
	case uint16(unix.RTM_GETNEXTHOPBUCKET), uint16(unix.RTM_NEWNEXTHOPBUCKET),
		uint16(unix.RTM_DELNEXTHOPBUCKET):
		// The bucket messages carry struct nhmsg too (nh_fill_res_bucket,
		// net/ipv4/nexthop.c). Unmodeled, pkg/nlparity compared a bucket
		// request's body by length alone and decoded none of a reply's
		// attributes.
		return NhMsgSizeCst
	case uint16(unix.RTM_GETADDRLABEL), uint16(unix.RTM_NEWADDRLABEL),
		uint16(unix.RTM_DELADDRLABEL):
		return IfAddrlblmsgSizeCst // struct ifaddrlblmsg, 12
	case uint16(unix.RTM_GETNEIGHTBL), uint16(unix.RTM_NEWNEIGHTBL),
		uint16(unix.RTM_SETNEIGHTBL):
		return NdtMsgSizeCst // struct ndtmsg, 4
	case uint16(unix.RTM_GETNETCONF), uint16(unix.RTM_NEWNETCONF),
		uint16(unix.RTM_DELNETCONF):
		// struct netconfmsg, 4 after NLMSG_ALIGN — the same length as ndtmsg,
		// which is why only the msgType case arm, not a length check, tells the
		// two apart (the ndmsg/rtmsg/fib_rule_hdr note above).
		return NetconfMsgSizeCst
	case uint16(unix.RTM_GETSTATS), uint16(unix.RTM_NEWSTATS), uint16(unix.RTM_SETSTATS):
		// struct if_stats_msg, 12. RTM_GETSTATS has no DEL member (the group
		// note above); RTM_SETSTATS is `ip stats set`'s write
		// (ip/ipstats.c ipstats_set_do), with the same header.
		return IfStatsMsgSizeCst
	case uint16(unix.RTM_GETNSID), uint16(unix.RTM_NEWNSID), uint16(unix.RTM_DELNSID):
		// struct rtgenmsg, its one byte padded to 4 (RtGenMsgSizeCst).
		// Unmodeled, pkg/nlparity compared an nsid request by length alone,
		// so a NETNSA_NSID of 8 against ip's 7 compared clean.
		return RtGenMsgSizeCst
	case uint16(unix.RTM_GETQDISC), uint16(unix.RTM_NEWQDISC), uint16(unix.RTM_DELQDISC),
		uint16(unix.RTM_GETTCLASS), uint16(unix.RTM_NEWTCLASS), uint16(unix.RTM_DELTCLASS),
		uint16(unix.RTM_GETTFILTER), uint16(unix.RTM_NEWTFILTER), uint16(unix.RTM_DELTFILTER),
		uint16(unix.RTM_GETCHAIN), uint16(unix.RTM_NEWCHAIN), uint16(unix.RTM_DELCHAIN):
		// struct tcmsg, 20: `tc qdisc show`, `tc class show`, and `tc
		// filter` and `tc chain` show and get (gotc).
		return TcMsgSizeCst
	case uint16(unix.RTM_GETACTION), uint16(unix.RTM_NEWACTION), uint16(unix.RTM_DELACTION):
		// struct tcamsg, 4: `tc actions list` and `get` (gotc).
		return TcaMsgSizeCst
	case uint16(unix.RTM_NEWVLAN):
		// struct br_vlan_msg, 8: bridge's `vlan set` and `vlan global set`
		// (gobridge). RTM_GETVLAN and RTM_DELVLAN, the same header, stay
		// unmodeled until a request needs them, so no parity result moves.
		return BrVlanMsgSizeCst
	case uint16(unix.RTM_NEWTUNNEL), uint16(unix.RTM_DELTUNNEL):
		// struct tunnel_msg, 8: bridge's `vni add` and `vni del`
		// (gobridge). RTM_GETTUNNEL, the same header, stays unmodeled
		// until a request needs it, so no parity result moves.
		return TunnelMsgSizeCst
	case uint16(unix.NLMSG_DONE), uint16(unix.NLMSG_NOOP), uint16(unix.NLMSG_ERROR):
		return 0
	default:
		return -1
	}
}

// RTEXT_FILTER_VF and RTEXT_FILTER_SKIP_STATS are absent from
// golang.org/x/sys/unix v0.49.0 (verified), while IFLA_EXT_MASK is present.
// Declared here with a kernel citation, as xtcpnl_rtmsg.go:45 does for RtaNhID.
//
// These two are the value `ip link show` and `ip addr show` put in
// IFLA_EXT_MASK: 0x09. iproute2 sets VF unconditionally (filter.vfinfo = 1 at
// ip/ipaddress.c:2153) and SKIP_STATS whenever -s was not given
// (iplink_filter_req), so 0x09 is what both 7.1.0 and 7.2.0 emit for a bare
// show — there is no version skew to design around.
//
// linux/include/uapi/linux/rtnetlink.h:835,838
const (
	RTEXT_FILTER_VF         = 1 << 0 //nolint:revive,staticcheck // kernel UAPI spelling, matching the rest of this package
	RTEXT_FILTER_SKIP_STATS = 1 << 3 //nolint:revive,staticcheck // kernel UAPI spelling
)

// RtextFilterNameOnly is RTEXT_FILTER_NAME_ONLY: reply with the link's
// header, name and altnames, not its full attribute set. Also absent from x/sys v0.49.0.
// iproute2 7.2.0 sets it, with VF and SKIP_STATS, on both of its index-cache
// requests, ll_link_get and ll_init_map (commit de91e928, lib/ll_map.c:276-277
// and :395-398), so those send 0x109 where 7.1.0 sent 0x09 and 0x01.
//
// linux/include/uapi/linux/rtnetlink.h:841 (Linux 7.2 headers)
const RtextFilterNameOnly = 1 << 8
