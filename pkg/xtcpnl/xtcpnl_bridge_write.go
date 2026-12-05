//go:build gobridge_write

// gobridge_write builds this for gobridge's link set and mst set. Like gotc's
// tc write builder it is compiled only behind its tag, so the default build
// of this package, and every daemon, cannot lay out a bridge port write.

package xtcpnl

import (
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
