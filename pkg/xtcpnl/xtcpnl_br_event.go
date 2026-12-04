package xtcpnl

import "golang.org/x/sys/unix"

// This file names the bridge object a `bridge monitor` event is about, as
// accept_msg (iproute2 bridge/monitor.c) dispatches it to print_linkinfo,
// print_fdb, print_mdb_mon, print_vlan_rtm, print_vnifilter_rtm or
// print_nlmsg_timestamp.

// BrObj is the bridge object an rtnetlink message is about.
type BrObj uint8

const (
	// BrObjNone is not a bridge event: accept_msg's default, which drops it
	// silently.
	BrObjNone BrObj = iota
	BrObjLink
	BrObjNeigh
	BrObjMdb
	BrObjVlan
	BrObjTunnel
	// BrObjTstamp is NLMSG_TSTAMP, the record rtmon writes ahead of each
	// batch; accept_msg prints it.
	BrObjTstamp
)

var brObjNames = [...]string{"not bridge", "link", "neigh", "mdb", "vlan", "tunnel", "tstamp"}

func (o BrObj) String() string {
	if int(o) < len(brObjNames) {
		return brObjNames[o]
	}
	return "BrObj(?)"
}

// nlmsgTstampCst is NLMSG_TSTAMP (iproute2 include/libnetlink.h), not a
// kernel type: rtmon writes it into its files.
const nlmsgTstampCst = 15

// BrEventKind is the bridge object of a monitor event of type typ, and
// whether the event is a delete. It follows accept_msg: only the NEW and
// DEL types are events there, so every GET and SET type (RTM_GETLINK,
// RTM_SETLINK, RTM_GETNEIGH, RTM_GETMDB, RTM_GETVLAN, RTM_GETTUNNEL) is
// none, as is every family accept_msg has no arm for.
//
// Values (linux/include/uapi/linux/rtnetlink.h): RTM_NEWLINK 16,
// RTM_DELLINK 17, RTM_NEWNEIGH 28, RTM_DELNEIGH 29, RTM_NEWMDB 84,
// RTM_DELMDB 85, RTM_NEWVLAN 112, RTM_DELVLAN 113, RTM_NEWTUNNEL 120,
// RTM_DELTUNNEL 121; NLMSG_TSTAMP 15.
func BrEventKind(typ uint16) (BrObj, bool) {
	switch typ {
	case unix.RTM_NEWLINK:
		return BrObjLink, false
	case unix.RTM_DELLINK:
		return BrObjLink, true
	case unix.RTM_NEWNEIGH:
		return BrObjNeigh, false
	case unix.RTM_DELNEIGH:
		return BrObjNeigh, true
	case unix.RTM_NEWMDB:
		return BrObjMdb, false
	case unix.RTM_DELMDB:
		return BrObjMdb, true
	case unix.RTM_NEWVLAN:
		return BrObjVlan, false
	case unix.RTM_DELVLAN:
		return BrObjVlan, true
	case unix.RTM_NEWTUNNEL:
		return BrObjTunnel, false
	case unix.RTM_DELTUNNEL:
		return BrObjTunnel, true
	case nlmsgTstampCst:
		return BrObjTstamp, false
	}
	return BrObjNone, false
}
