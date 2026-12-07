//go:build gobridge_write

// gobridge_write builds this for gobridge's link set and mst set, its
// vlan add, del, set and global set, its vni add and del, and its fdb add,
// append, replace, del and flush. Like gotc's tc write builder it is
// compiled only behind its tag, so the default build of this package, and
// every daemon, cannot lay out a bridge write.

package xtcpnl

import (
	"encoding/binary"
	"errors"

	"golang.org/x/sys/unix"
)

// This file encodes the one RTM_SETLINK `bridge link set` (bridge/link.c
// brlink_modify, 332-639) and `bridge mst set` (bridge/mst.c mst_set,
// 164-242) send, at iproute2 v7.2.0: an ifinfomsg for PF_BRIDGE, then
//
//	link set: IFLA_PROTINFO|NLA_F_NESTED, always (lead B82), holding the
//	          IFLA_BRPORT_* attributes in brlink_modify's fixed order
//	          (BrPortProtinfo), then, when a flag or a mode was given,
//	          IFLA_AF_SPEC (no NLA_F_NESTED) holding IFLA_BRIDGE_FLAGS and
//	          IFLA_BRIDGE_MODE (BrAfSpecFlags)
//	mst set:  IFLA_AF_SPEC > IFLA_BRIDGE_MST > IFLA_BRIDGE_MST_ENTRY, the
//	          entry alone with NLA_F_NESTED (mst.c:234), holding
//	          IFLA_BRIDGE_MST_ENTRY_MSTI (u16) and _STATE (u8) (BrMstEntry)
//
// The order is the C's, whatever the argv order was. Values arrive as the
// C narrows them (the caller's business, B77-B80, B87): what is here is the
// layout. Nothing here sends. BuildBrLinkWriteRequest goes through
// BuildWriteRequest, and gobridge compares the bytes with a replay or writes
// them to a file (gobridge.md, increment 26: dry-run).
//
// Attribute types: include/uapi/linux/if_link.h (IFLA_PROTINFO 12,
// IFLA_AF_SPEC 26, IFLA_BRPORT_*) and include/uapi/linux/if_bridge.h
// (IFLA_BRIDGE_FLAGS 0, IFLA_BRIDGE_MODE 1, IFLA_BRIDGE_MST 6,
// IFLA_BRIDGE_MST_ENTRY 1, _MSTI 1, _STATE 2).

// BrLinkWriteBufCst is brlink_modify's and mst_set's char buf[512] after
// the ifinfomsg. The longest link set (every attribute, flags and mode) is
// 216 bytes, so no request reaches it; a builder that would is an error.
const BrLinkWriteBufCst = 512

// ErrBrLinkWriteEmpty is a BrLinkWrite with neither PROTINFO nor an MST
// entry: neither command sends that.
var ErrBrLinkWriteEmpty = errors.New("xtcpnl: a bridge port write carries PROTINFO or an MST entry")

// BrU8, BrU16 and BrU32 are an attribute brlink_modify sends only when it
// was given: its `-1` sentinels (and cost's `> 0`), already decided.
type (
	BrU8 struct {
		Set bool
		V   uint8
	}
	BrU16 struct {
		Set bool
		V   uint16
	}
	BrU32 struct {
		Set bool
		V   uint32
	}
)

// BrPortProtinfo is brlink_modify's IFLA_PROTINFO, field by field in the
// order it writes them (link.c:546-614).
type BrPortProtinfo struct {
	Guard          BrU8  // IFLA_BRPORT_GUARD
	Mode           BrU8  // IFLA_BRPORT_MODE (hairpin)
	FastLeave      BrU8  // IFLA_BRPORT_FAST_LEAVE
	Protect        BrU8  // IFLA_BRPORT_PROTECT (root_block)
	UnicastFlood   BrU8  // IFLA_BRPORT_UNICAST_FLOOD (flood)
	McastRouter    BrU8  // IFLA_BRPORT_MULTICAST_ROUTER
	McastFlood     BrU8  // IFLA_BRPORT_MCAST_FLOOD
	BcastFlood     BrU8  // IFLA_BRPORT_BCAST_FLOOD
	McastToUcast   BrU8  // IFLA_BRPORT_MCAST_TO_UCAST
	McastMaxGroups BrU32 // IFLA_BRPORT_MCAST_MAX_GROUPS
	Learning       BrU8  // IFLA_BRPORT_LEARNING
	LearningSync   BrU8  // IFLA_BRPORT_LEARNING_SYNC
	Cost           BrU32 // IFLA_BRPORT_COST
	Priority       BrU16 // IFLA_BRPORT_PRIORITY
	State          BrU8  // IFLA_BRPORT_STATE
	NeighSuppress  BrU8  // IFLA_BRPORT_NEIGH_SUPPRESS
	NeighVlanSupp  BrU8  // IFLA_BRPORT_NEIGH_VLAN_SUPPRESS
	NeighFwdGrat   BrU8  // IFLA_BRPORT_NEIGH_FORWARD_GRAT
	VlanTunnel     BrU8  // IFLA_BRPORT_VLAN_TUNNEL
	Isolated       BrU8  // IFLA_BRPORT_ISOLATED
	Locked         BrU8  // IFLA_BRPORT_LOCKED
	Mab            BrU8  // IFLA_BRPORT_MAB
	BackupPort     BrU32 // IFLA_BRPORT_BACKUP_PORT
	BackupNhid     BrU32 // IFLA_BRPORT_BACKUP_NHID
}

// Append writes the set fields into ab, in brlink_modify's order, without
// the PROTINFO header (BuildBrLinkWriteRequest opens it).
func (p *BrPortProtinfo) Append(ab *AttrBuilder) error {
	w := brPut{ab: ab}
	w.u8(unix.IFLA_BRPORT_GUARD, p.Guard)
	w.u8(unix.IFLA_BRPORT_MODE, p.Mode)
	w.u8(unix.IFLA_BRPORT_FAST_LEAVE, p.FastLeave)
	w.u8(unix.IFLA_BRPORT_PROTECT, p.Protect)
	w.u8(unix.IFLA_BRPORT_UNICAST_FLOOD, p.UnicastFlood)
	w.u8(unix.IFLA_BRPORT_MULTICAST_ROUTER, p.McastRouter)
	w.u8(unix.IFLA_BRPORT_MCAST_FLOOD, p.McastFlood)
	w.u8(unix.IFLA_BRPORT_BCAST_FLOOD, p.BcastFlood)
	w.u8(unix.IFLA_BRPORT_MCAST_TO_UCAST, p.McastToUcast)
	w.u32(unix.IFLA_BRPORT_MCAST_MAX_GROUPS, p.McastMaxGroups)
	w.u8(unix.IFLA_BRPORT_LEARNING, p.Learning)
	w.u8(unix.IFLA_BRPORT_LEARNING_SYNC, p.LearningSync)
	w.u32(unix.IFLA_BRPORT_COST, p.Cost)
	w.u16(unix.IFLA_BRPORT_PRIORITY, p.Priority)
	w.u8(unix.IFLA_BRPORT_STATE, p.State)
	w.u8(unix.IFLA_BRPORT_NEIGH_SUPPRESS, p.NeighSuppress)
	w.u8(unix.IFLA_BRPORT_NEIGH_VLAN_SUPPRESS, p.NeighVlanSupp)
	w.u8(IflaBrportNeighForwardGrat, p.NeighFwdGrat)
	w.u8(unix.IFLA_BRPORT_VLAN_TUNNEL, p.VlanTunnel)
	w.u8(unix.IFLA_BRPORT_ISOLATED, p.Isolated)
	w.u8(unix.IFLA_BRPORT_LOCKED, p.Locked)
	w.u8(unix.IFLA_BRPORT_MAB, p.Mab)
	w.u32(unix.IFLA_BRPORT_BACKUP_PORT, p.BackupPort)
	w.u32(unix.IFLA_BRPORT_BACKUP_NHID, p.BackupNhid)
	return w.err
}

// brPut writes optional attributes until the first error, which it keeps.
type brPut struct {
	ab  *AttrBuilder
	err error
}

func (w *brPut) u8(t uint16, v BrU8) {
	if w.err == nil && v.Set {
		w.err = w.ab.PutU8(t, v.V)
	}
}

func (w *brPut) u16(t uint16, v BrU16) {
	if w.err == nil && v.Set {
		w.err = w.ab.PutU16(t, v.V)
	}
}

func (w *brPut) u32(t uint16, v BrU32) {
	if w.err == nil && v.Set {
		w.err = w.ab.PutU32(t, v.V)
	}
}

// BrAfSpecFlags is brlink_modify's IFLA_AF_SPEC (link.c:623-633): sent when
// Flags is non-zero or a mode was given.
type BrAfSpecFlags struct {
	Flags uint16 // IFLA_BRIDGE_FLAGS, BRIDGE_FLAGS_MASTER|_SELF; 0 is not sent
	Mode  BrU16  // IFLA_BRIDGE_MODE, BRIDGE_MODE_VEB / _VEPA
}

// Sent reports whether brlink_modify writes the nest.
func (f *BrAfSpecFlags) Sent() bool { return f.Flags > 0 || f.Mode.Set }

// Append writes IFLA_AF_SPEC and its attributes, without NLA_F_NESTED, as
// addattr_nest does; nothing when Sent is false.
func (f *BrAfSpecFlags) Append(ab *AttrBuilder) error {
	if !f.Sent() {
		return nil
	}
	m, err := ab.BeginNest(IflaAfSpecCst)
	if err != nil {
		return err
	}
	if f.Flags > 0 {
		if err := ab.PutU16(IflaBridgeFlags, f.Flags); err != nil {
			return err
		}
	}
	if f.Mode.Set {
		if err := ab.PutU16(IflaBridgeMode, f.Mode.V); err != nil {
			return err
		}
	}
	return ab.EndNest(m)
}

// BrMstEntry is mst_set's one entry.
type BrMstEntry struct {
	Msti  uint16
	State uint8
}

// Append writes IFLA_AF_SPEC > IFLA_BRIDGE_MST > IFLA_BRIDGE_MST_ENTRY:
// only the entry carries NLA_F_NESTED (mst.c:228-234).
func (e *BrMstEntry) Append(ab *AttrBuilder) error {
	spec, err := ab.BeginNest(IflaAfSpecCst)
	if err != nil {
		return err
	}
	mst, err := ab.BeginNest(IflaBridgeMst)
	if err != nil {
		return err
	}
	entry, err := ab.BeginNest(IflaBridgeMstEntry | unix.NLA_F_NESTED)
	if err != nil {
		return err
	}
	if err := ab.PutU16(IflaBridgeMstEntryMsti, e.Msti); err != nil {
		return err
	}
	if err := ab.PutU8(IflaBridgeMstEntryState, e.State); err != nil {
		return err
	}
	if err := ab.EndNest(entry); err != nil {
		return err
	}
	if err := ab.EndNest(mst); err != nil {
		return err
	}
	return ab.EndNest(spec)
}

// BrLinkWrite is one `bridge link set` (Protinfo set, AfSpec maybe) or
// `bridge mst set` (Mst set) request.
type BrLinkWrite struct {
	Ifindex  int32
	Protinfo *BrPortProtinfo // link set: always sent, empty or not
	AfSpec   BrAfSpecFlags   // link set: sent when Sent()
	Mst      *BrMstEntry     // mst set
}

// BuildBrLinkWriteRequest lays out w as brlink_modify or mst_set does:
// RTM_SETLINK, NLM_F_REQUEST|NLM_F_ACK (rtnl_talk adds the ACK), an
// ifinfomsg for PF_BRIDGE and w.Ifindex, then the attributes.
func BuildBrLinkWriteRequest(w *BrLinkWrite, seq uint32) ([]byte, error) {
	if w.Protinfo == nil && w.Mst == nil {
		return nil, ErrBrLinkWriteEmpty
	}
	var raw [BrLinkWriteBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if w.Protinfo != nil {
		m, err := ab.BeginNest(IflaProtinfoCst | unix.NLA_F_NESTED)
		if err != nil {
			return nil, err
		}
		if err := w.Protinfo.Append(&ab); err != nil {
			return nil, err
		}
		if err := ab.EndNest(m); err != nil {
			return nil, err
		}
		if err := w.AfSpec.Append(&ab); err != nil {
			return nil, err
		}
	}
	if w.Mst != nil {
		if err := w.Mst.Append(&ab); err != nil {
			return nil, err
		}
	}
	hdr := EncodeIfInfomsg(unix.AF_BRIDGE, w.Ifindex, 0, 0)
	return BuildWriteRequest(unix.RTM_SETLINK, unix.NLM_F_ACK, seq, hdr, ab.Bytes())
}

// The vlan writes (gobridge increment 27), at iproute2 v7.2.0
// (bridge/vlan.c):
//
//	vlan add, del: vlan_modify (156-264), RTM_SETLINK or RTM_DELLINK, an
//	          ifinfomsg for PF_BRIDGE, then IFLA_AF_SPEC (no NLA_F_NESTED)
//	          holding IFLA_BRIDGE_FLAGS (u16, only when non-zero) and then
//	          either IFLA_BRIDGE_VLAN_INFO (one struct bridge_vlan_info, or a
//	          RANGE_BEGIN and a RANGE_END one) or IFLA_BRIDGE_VLAN_TUNNEL_INFO
//	          nests (no NLA_F_NESTED; ID u32, VID u16, FLAGS u16, in that
//	          order: add_tunnel_info, 98-111), never both (BrVlanModify)
//	vlan set, global set: vlan_option_set (266-401) and
//	          vlan_global_option_set (403-575), RTM_NEWVLAN, a br_vlan_msg,
//	          then one BRIDGE_VLANDB_ENTRY or BRIDGE_VLANDB_GLOBAL_OPTIONS,
//	          each with NLA_F_NESTED, holding the options in command-line
//	          order, repeats included (BrVlanOpts)
//
// As for link set, the values arrive as the C narrowed them, and which
// attributes survive vlan_global_option_set's 1024-byte bound is the
// caller's business: what is here is the layout.

// BrVlanWriteBufCst is vlan_modify's, vlan_option_set's and
// vlan_global_option_set's char buf[1024] after the family header.
const BrVlanWriteBufCst = 1024

var (
	// ErrBrVlanModifyKind is a BrVlanModify with both VLAN_INFO and
	// TUNNEL_INFO, or neither: vlan_modify sends exactly one kind.
	ErrBrVlanModifyKind = errors.New("xtcpnl: a vlan add or del carries VLAN_INFO or TUNNEL_INFO, not both or neither")

	// ErrBrVlanModifyType is a vlan add or del built as anything but
	// RTM_SETLINK or RTM_DELLINK.
	ErrBrVlanModifyType = errors.New("xtcpnl: a vlan add or del is RTM_SETLINK or RTM_DELLINK")
)

// BrVlanVinfo is struct bridge_vlan_info as vlan_modify and vlan_option_set
// send it (BrVlanEntry is the decoded entry).
type BrVlanVinfo struct {
	Flags uint16 // BRIDGE_VLAN_INFO_*
	Vid   uint16
}

// Bytes is the struct: __u16 flags, __u16 vid, host order.
func (v BrVlanVinfo) Bytes() []byte {
	return binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(make([]byte, 0, BridgeVlanInfoSizeCst), v.Flags), v.Vid)
}

// BrVlanTunnel is one IFLA_BRIDGE_VLAN_TUNNEL_INFO nest.
type BrVlanTunnel struct {
	ID    uint32 // IFLA_BRIDGE_VLAN_TUNNEL_ID
	Vid   uint16 // IFLA_BRIDGE_VLAN_TUNNEL_VID
	Flags uint16 // IFLA_BRIDGE_VLAN_TUNNEL_FLAGS, BRIDGE_VLAN_INFO_RANGE_*
}

// Append writes the nest as add_tunnel_info does: addattr_nest, no
// NLA_F_NESTED, then ID, VID and FLAGS.
func (t BrVlanTunnel) Append(ab *AttrBuilder) error {
	m, err := ab.BeginNest(IflaBridgeVlanTunnelInfo)
	if err != nil {
		return err
	}
	if err := ab.PutU32(IflaBridgeVlanTunnelID, t.ID); err != nil {
		return err
	}
	if err := ab.PutU16(IflaBridgeVlanTunnelVid, t.Vid); err != nil {
		return err
	}
	if err := ab.PutU16(IflaBridgeVlanTunnelFlags, t.Flags); err != nil {
		return err
	}
	return ab.EndNest(m)
}

// BrVlanModify is one `bridge vlan add` or `bridge vlan del` request.
type BrVlanModify struct {
	Ifindex int32
	Flags   uint16 // IFLA_BRIDGE_FLAGS, BRIDGE_FLAGS_MASTER|_SELF; 0 is not sent
	Vlans   []BrVlanVinfo
	Tunnels []BrVlanTunnel
}

// BuildBrVlanModifyRequest lays out m as vlan_modify does: msgType
// (RTM_SETLINK for add, RTM_DELLINK for del), NLM_F_REQUEST|NLM_F_ACK, an
// ifinfomsg for PF_BRIDGE and m.Ifindex, then IFLA_AF_SPEC.
func BuildBrVlanModifyRequest(m *BrVlanModify, msgType uint16, seq uint32) ([]byte, error) {
	if msgType != unix.RTM_SETLINK && msgType != unix.RTM_DELLINK {
		return nil, ErrBrVlanModifyType
	}
	if (len(m.Vlans) == 0) == (len(m.Tunnels) == 0) {
		return nil, ErrBrVlanModifyKind
	}
	var raw [BrVlanWriteBufCst]byte
	ab := NewAttrBuilder(raw[:])
	spec, err := ab.BeginNest(IflaAfSpecCst)
	if err != nil {
		return nil, err
	}
	if m.Flags != 0 {
		if err := ab.PutU16(IflaBridgeFlags, m.Flags); err != nil {
			return nil, err
		}
	}
	for _, v := range m.Vlans {
		if err := ab.PutBytes(IflaBridgeVlanInfo, v.Bytes()); err != nil {
			return nil, err
		}
	}
	for _, t := range m.Tunnels {
		if err := t.Append(&ab); err != nil {
			return nil, err
		}
	}
	if err := ab.EndNest(spec); err != nil {
		return nil, err
	}
	hdr := EncodeIfInfomsg(unix.AF_BRIDGE, m.Ifindex, 0, 0)
	return BuildWriteRequest(msgType, unix.NLM_F_ACK, seq, hdr, ab.Bytes())
}

// BrVlanOpt is one attribute of a vlan set or global set nest, its value
// already laid out. The options are a list, not a struct, because the C
// writes them in command-line order and writes a repeated word twice (B97).
type BrVlanOpt struct {
	Type uint16
	Val  []byte
}

// BrVlanOptU8 is addattr8's value. BrVlanOptU16, BrVlanOptU32 and
// BrVlanOptU64 are addattr16/32/64's; BrVlanOptInfo is ENTRY_INFO's struct.
func BrVlanOptU8(t uint16, v uint8) BrVlanOpt { return BrVlanOpt{t, []byte{v}} }

func BrVlanOptU16(t, v uint16) BrVlanOpt {
	return BrVlanOpt{t, binary.LittleEndian.AppendUint16(nil, v)}
}

func BrVlanOptU32(t uint16, v uint32) BrVlanOpt {
	return BrVlanOpt{t, binary.LittleEndian.AppendUint32(nil, v)}
}

func BrVlanOptU64(t uint16, v uint64) BrVlanOpt {
	return BrVlanOpt{t, binary.LittleEndian.AppendUint64(nil, v)}
}

func BrVlanOptInfo(v BrVlanVinfo) BrVlanOpt { return BrVlanOpt{BridgeVlandbEntryInfo, v.Bytes()} }

// BrVlanOpts is one `bridge vlan set` (Global false: a BRIDGE_VLANDB_ENTRY)
// or `bridge vlan global set` (Global true: BRIDGE_VLANDB_GLOBAL_OPTIONS)
// request.
type BrVlanOpts struct {
	Ifindex uint32 // br_vlan_msg.ifindex
	Global  bool
	Opts    []BrVlanOpt
}

// RTAttrLen is the bytes opt takes in the request, padding included: what
// addattr_l tests against its bound.
func (o BrVlanOpt) RTAttrLen() int {
	n := RTAttrSizeCst + len(o.Val)
	return n + FourByteAlignPadding(n)
}

// BuildBrVlanOptsRequest lays out o as vlan_option_set or
// vlan_global_option_set does: RTM_NEWVLAN, NLM_F_REQUEST|NLM_F_ACK, a
// br_vlan_msg for PF_BRIDGE and o.Ifindex, then the nest with NLA_F_NESTED
// and every option in order.
func BuildBrVlanOptsRequest(o *BrVlanOpts, seq uint32) ([]byte, error) {
	var raw [BrVlanWriteBufCst]byte
	ab := NewAttrBuilder(raw[:])
	nest := uint16(BridgeVlandbEntry)
	if o.Global {
		nest = BridgeVlandbGlobalOptions
	}
	m, err := ab.BeginNest(nest | unix.NLA_F_NESTED)
	if err != nil {
		return nil, err
	}
	for _, opt := range o.Opts {
		if err := ab.PutBytes(opt.Type, opt.Val); err != nil {
			return nil, err
		}
	}
	if err := ab.EndNest(m); err != nil {
		return nil, err
	}
	hdr := binary.LittleEndian.AppendUint32([]byte{unix.AF_BRIDGE, 0, 0, 0}, o.Ifindex) // br_vlan_msg
	return BuildWriteRequest(unix.RTM_NEWVLAN, unix.NLM_F_ACK, seq, hdr, ab.Bytes())
}

// BrVniWriteBufCst is vni_modify's char buf[1024] after the tunnel_msg
// (bridge/vni.c:87): the attributes' room, whatever the bounds B110 mixes.
const BrVniWriteBufCst = 1024

// BrVniEntry is one VXLAN_VNIFILTER_ENTRY nest of `bridge vni add` or `del`
// (parse_vni_filter, bridge/vni.c:45-80), as the C wrote it: START unless
// NoStart, END only when HasEnd (the C writes it only when non-zero, B108),
// and the group when HasGroup, under GroupType as the C chose it. GroupType
// is kept raw, so an AF_UNSPEC address's type 0 can be laid out (B111).
// NoStart is a START the C's 1024 bound refused (B110). The C tries each
// child on its own, so a 4-byte type-0 group can still fit after START is
// refused. With no END and no group, NoStart is an empty nest: the 4-byte
// header alone.
type BrVniEntry struct {
	Start, End uint32
	HasEnd     bool
	GroupType  uint16
	Group      []byte
	HasGroup   bool
	NoStart    bool
}

// BrVniModify is one vni_modify request: the tunnel_msg's ifindex and the
// entries in item order. No entries is a request the C sends (`vni ,`,
// B109), which the kernel refuses.
type BrVniModify struct {
	Ifindex uint32
	Entries []BrVniEntry
}

// ErrBrVniType is a vni write built for a type other than RTM_NEWTUNNEL or
// RTM_DELTUNNEL.
var ErrBrVniType = errors.New("xtcpnl: a vni write is RTM_NEWTUNNEL or RTM_DELTUNNEL")

// BuildBrVniWriteRequest lays out m as vni_modify does: msgType
// (RTM_NEWTUNNEL for add, RTM_DELTUNNEL for del and delete),
// NLM_F_REQUEST|NLM_F_ACK, a tunnel_msg for PF_BRIDGE and m.Ifindex, then
// one VXLAN_VNIFILTER_ENTRY|NLA_F_NESTED per entry holding ENTRY_START,
// ENTRY_END and the group, in that order (vni.c:68-75).
func BuildBrVniWriteRequest(m *BrVniModify, msgType uint16, seq uint32) ([]byte, error) {
	if msgType != unix.RTM_NEWTUNNEL && msgType != unix.RTM_DELTUNNEL {
		return nil, ErrBrVniType
	}
	var raw [BrVniWriteBufCst]byte
	ab := NewAttrBuilder(raw[:])
	for _, e := range m.Entries {
		mark, err := ab.BeginNest(VxlanVnifilterEntry | unix.NLA_F_NESTED)
		if err != nil {
			return nil, err
		}
		if err := putBrVniChildren(&ab, e); err != nil {
			return nil, err
		}
		if err := ab.EndNest(mark); err != nil {
			return nil, err
		}
	}
	hdr := binary.LittleEndian.AppendUint32([]byte{unix.AF_BRIDGE, 0, 0, 0}, m.Ifindex) // tunnel_msg
	return BuildWriteRequest(msgType, unix.NLM_F_ACK, seq, hdr, ab.Bytes())
}

// putBrVniChildren writes one entry's START (unless NoStart), END and group.
func putBrVniChildren(ab *AttrBuilder, e BrVniEntry) error {
	if !e.NoStart {
		if err := ab.PutU32(VxlanVnifilterEntryStart, e.Start); err != nil {
			return err
		}
	}
	if e.HasEnd {
		if err := ab.PutU32(VxlanVnifilterEntryEnd, e.End); err != nil {
			return err
		}
	}
	if e.HasGroup {
		return ab.PutBytes(e.GroupType, e.Group)
	}
	return nil
}

// BrFdbWriteBufCst is fdb_modify's and fdb_flush's char buf[256] after the
// ndmsg (bridge/fdb.c:456, 752). Every attribute either path sends is
// fixed-width, so the widest request (about 120 bytes) never reaches it.
const BrFdbWriteBufCst = 256

// BrFdbModify is one fdb_modify request (bridge/fdb.c:451-627): the ndmsg's
// state, flags and ifindex, then the attributes as the C decided to send
// them. The zero values follow the C's send tests: NhID, Port and Via go
// out only when non-zero (fdb.c:599, 602, 613), so `nhid 0`, `port 0` and a
// missing `via` all send nothing (B119, B120). VNI and SrcVNI have presence
// bits because the C's "unset" is ~0, not 0, so VNI 0 is sent (B125). Port is
// in host order; the wire carries it big-endian. HasDst with an empty Dst is
// B121's 0-byte NDA_DST (`dst any` with no family). Vlan is the C's short,
// sent only when it was not negative (B114), which HasVlan carries. The ext
// nest (fdb_add_ext_attrs, fdb.c:423-449) goes out when HasNotify or
// NoRefresh, after every other attribute.
type BrFdbModify struct {
	State     uint16
	Flags     uint8
	Ifindex   int32
	LLAddr    [6]byte
	Dst       []byte
	HasDst    bool
	Vlan      uint16
	HasVlan   bool
	NhID      uint32
	Port      uint16
	VNI       uint32
	HasVNI    bool
	SrcVNI    uint32
	HasSrcVNI bool
	Via       uint32
	Notify    uint8
	HasNotify bool
	NoRefresh bool
}

// ErrBrFdbType is an fdb write built for a type and flag set fdb_modify
// does not send: RTM_NEWNEIGH with CREATE|EXCL (add), CREATE|APPEND
// (append) or CREATE|REPLACE (replace), or RTM_DELNEIGH with none (del).
var ErrBrFdbType = errors.New("xtcpnl: an fdb write is RTM_NEWNEIGH with CREATE|EXCL, CREATE|APPEND or CREATE|REPLACE, or RTM_DELNEIGH with no flags")

// brFdbNdmsg lays out the 12-byte ndmsg: family PF_BRIDGE, two pad bytes,
// ifindex, state, flags, and type 0.
func brFdbNdmsg(ifindex int32, state uint16, flags uint8) []byte {
	h := make([]byte, 0, NdMsgSizeCst)
	h = append(h, unix.AF_BRIDGE, 0, 0, 0)
	h = binary.LittleEndian.AppendUint32(h, uint32(ifindex))
	h = binary.LittleEndian.AppendUint16(h, state)
	return append(h, flags, 0)
}

// brFdbModifyFlags reports whether msgType and nlFlags are a pair do_fdb
// passes to fdb_modify (bridge/fdb.c:956-967).
func brFdbModifyFlags(msgType, nlFlags uint16) bool {
	const create = unix.NLM_F_CREATE
	switch msgType {
	case unix.RTM_NEWNEIGH:
		switch nlFlags {
		case create | unix.NLM_F_EXCL, create | unix.NLM_F_APPEND, create | unix.NLM_F_REPLACE:
			return true
		}
	case unix.RTM_DELNEIGH:
		return nlFlags == 0
	}
	return false
}

// BuildBrFdbWriteRequest lays out m as fdb_modify does: msgType and nlFlags
// as do_fdb chose them, plus NLM_F_REQUEST and rtnl_talk's NLM_F_ACK, the
// ndmsg, then LLADDR, DST, VLAN, NH_ID, PORT, VNI, SRC_VNI, IFINDEX and the
// NDA_FDB_EXT_ATTRS|NLA_F_NESTED nest, in that order (fdb.c:593-623).
func BuildBrFdbWriteRequest(m *BrFdbModify, msgType, nlFlags uint16, seq uint32) ([]byte, error) {
	if !brFdbModifyFlags(msgType, nlFlags) {
		return nil, ErrBrFdbType
	}
	var raw [BrFdbWriteBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := putBrFdbModify(&ab, m); err != nil {
		return nil, err
	}
	hdr := brFdbNdmsg(m.Ifindex, m.State, m.Flags)
	return BuildWriteRequest(msgType, nlFlags|unix.NLM_F_ACK, seq, hdr, ab.Bytes())
}

// putBrFdbModify writes fdb_modify's attributes in the C's order.
func putBrFdbModify(ab *AttrBuilder, m *BrFdbModify) error {
	if err := ab.PutBytes(unix.NDA_LLADDR, m.LLAddr[:]); err != nil {
		return err
	}
	if m.HasDst {
		if err := ab.PutBytes(unix.NDA_DST, m.Dst); err != nil {
			return err
		}
	}
	if m.HasVlan {
		if err := ab.PutU16(unix.NDA_VLAN, m.Vlan); err != nil {
			return err
		}
	}
	if m.NhID != 0 {
		if err := ab.PutU32(NdaNhID, m.NhID); err != nil {
			return err
		}
	}
	if err := putBrFdbTail(ab, m.Port, m.VNI, m.HasVNI, m.SrcVNI, m.HasSrcVNI); err != nil {
		return err
	}
	if m.Via != 0 {
		if err := ab.PutU32(unix.NDA_IFINDEX, m.Via); err != nil {
			return err
		}
	}
	if !m.HasNotify && !m.NoRefresh {
		return nil
	}
	mark, err := ab.BeginNest(NdaFdbExtAttrs | unix.NLA_F_NESTED)
	if err != nil {
		return err
	}
	if m.HasNotify {
		if err := ab.PutU8(NfeaActivityNotify, m.Notify); err != nil {
			return err
		}
	}
	if m.NoRefresh {
		if err := ab.PutBytes(NfeaDontRefresh, nil); err != nil {
			return err
		}
	}
	return ab.EndNest(mark)
}

// putBrFdbTail writes fdb_modify's PORT (big-endian, when non-zero), VNI and
// SRC_VNI (when set), in that order (fdb.c:602-612).
func putBrFdbTail(ab *AttrBuilder, port uint16, vni uint32, hasVNI bool, srcVNI uint32, hasSrcVNI bool) error {
	if port != 0 {
		if err := ab.PutBytes(unix.NDA_PORT, binary.BigEndian.AppendUint16(nil, port)); err != nil {
			return err
		}
	}
	if hasVNI {
		if err := ab.PutU32(unix.NDA_VNI, vni); err != nil {
			return err
		}
	}
	if hasSrcVNI {
		return ab.PutU32(unix.NDA_SRC_VNI, srcVNI)
	}
	return nil
}

// BrFdbFlush is one fdb_flush request (bridge/fdb.c:747-944). Brport and
// Vlan are the C's shorts, sent only when not negative (B115, B116), which
// HasBrport and HasVlan carry: a brport whose ifindex wrapped negative, or a
// vlan of 32768 and up, sends nothing. SrcVNI and VNI have presence bits as
// in BrFdbModify; NhID and Port go out when non-zero, the masks when
// non-zero (fdb.c:937-942). FlagsMask is the C's unsigned short cut to the
// u8 addattr8 writes.
type BrFdbFlush struct {
	State     uint16
	Flags     uint8
	Ifindex   int32
	Brport    uint32
	HasBrport bool
	Vlan      uint16
	HasVlan   bool
	SrcVNI    uint32
	HasSrcVNI bool
	NhID      uint32
	VNI       uint32
	HasVNI    bool
	Port      uint16
	Dst       []byte
	HasDst    bool
	FlagsMask uint8
	StateMask uint16
}

// BuildBrFdbFlushWriteRequest lays out f as fdb_flush does: RTM_DELNEIGH
// with NLM_F_REQUEST|NLM_F_BULK and rtnl_talk's NLM_F_ACK, the ndmsg, then
// IFINDEX (brport), VLAN, SRC_VNI, NH_ID, VNI, PORT, DST, NDM_FLAGS_MASK
// (u8) and NDM_STATE_MASK (u16), in that order (fdb.c:917-942).
func BuildBrFdbFlushWriteRequest(f *BrFdbFlush, seq uint32) ([]byte, error) {
	var raw [BrFdbWriteBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := putBrFdbFlush(&ab, f); err != nil {
		return nil, err
	}
	hdr := brFdbNdmsg(f.Ifindex, f.State, f.Flags)
	return BuildWriteRequest(unix.RTM_DELNEIGH, unix.NLM_F_BULK|unix.NLM_F_ACK, seq, hdr, ab.Bytes())
}

// putBrFdbFlush writes fdb_flush's attributes in the C's order.
func putBrFdbFlush(ab *AttrBuilder, f *BrFdbFlush) error {
	if f.HasBrport {
		if err := ab.PutU32(unix.NDA_IFINDEX, f.Brport); err != nil {
			return err
		}
	}
	if f.HasVlan {
		if err := ab.PutU16(unix.NDA_VLAN, f.Vlan); err != nil {
			return err
		}
	}
	if f.HasSrcVNI {
		if err := ab.PutU32(unix.NDA_SRC_VNI, f.SrcVNI); err != nil {
			return err
		}
	}
	if f.NhID != 0 {
		if err := ab.PutU32(NdaNhID, f.NhID); err != nil {
			return err
		}
	}
	if f.HasVNI {
		if err := ab.PutU32(unix.NDA_VNI, f.VNI); err != nil {
			return err
		}
	}
	if f.Port != 0 {
		if err := ab.PutBytes(unix.NDA_PORT, binary.BigEndian.AppendUint16(nil, f.Port)); err != nil {
			return err
		}
	}
	if f.HasDst {
		if err := ab.PutBytes(unix.NDA_DST, f.Dst); err != nil {
			return err
		}
	}
	if f.FlagsMask != 0 {
		if err := ab.PutU8(NdaNdmFlagsMask, f.FlagsMask); err != nil {
			return err
		}
	}
	if f.StateMask != 0 {
		return ab.PutU16(NdaNdmStateMask, f.StateMask)
	}
	return nil
}
