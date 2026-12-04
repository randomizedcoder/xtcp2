package xtcpnl

import (
	"testing"

	"golang.org/x/sys/unix"
)

// TestBrEventKind pins accept_msg's dispatch (iproute2 bridge/monitor.c):
// the NEW and DEL types of link, neigh, mdb, vlan and tunnel, and
// NLMSG_TSTAMP; every GET and SET type and every other family is none.
//
// go test ./pkg/xtcpnl/ -run TestBrEventKind
func TestBrEventKind(t *testing.T) {
	tests := []struct {
		description string
		typ         uint16
		expected    string // object ("not bridge" for none), then "del" for a delete
	}{
		{"positive: RTM_NEWLINK", unix.RTM_NEWLINK, "link"},
		{"positive: RTM_NEWNEIGH", unix.RTM_NEWNEIGH, "neigh"},
		{"positive: RTM_NEWMDB", unix.RTM_NEWMDB, "mdb"},
		{"positive: RTM_NEWVLAN", unix.RTM_NEWVLAN, "vlan"},
		{"positive: RTM_NEWTUNNEL", unix.RTM_NEWTUNNEL, "tunnel"},
		{"positive: RTM_DELLINK", unix.RTM_DELLINK, "link del"},
		{"positive: RTM_DELNEIGH", unix.RTM_DELNEIGH, "neigh del"},
		{"positive: RTM_DELMDB", unix.RTM_DELMDB, "mdb del"},
		{"positive: RTM_DELVLAN", unix.RTM_DELVLAN, "vlan del"},
		{"positive: RTM_DELTUNNEL", unix.RTM_DELTUNNEL, "tunnel del"},
		{"negative: RTM_NEWROUTE", unix.RTM_NEWROUTE, "not bridge"},
		{"negative: RTM_NEWADDR", unix.RTM_NEWADDR, "not bridge"},
		{"negative: RTM_NEWQDISC", unix.RTM_NEWQDISC, "not bridge"},
		{"negative: NLMSG_DONE", unix.NLMSG_DONE, "not bridge"},
		{"negative: NLMSG_ERROR", unix.NLMSG_ERROR, "not bridge"},
		{"boundary: RTM_GETLINK (NEWLINK + 2)", unix.RTM_GETLINK, "not bridge"},
		{"boundary: RTM_SETLINK (NEWLINK + 3)", unix.RTM_SETLINK, "not bridge"},
		{"boundary: 14, under NLMSG_TSTAMP", unix.RTM_NEWLINK - 2, "not bridge"},
		{"boundary: RTM_NEWLINK - 1 is NLMSG_TSTAMP (15)", unix.RTM_NEWLINK - 1, "tstamp"},
		{"boundary: RTM_GETNEIGH (NEWNEIGH + 2)", unix.RTM_GETNEIGH, "not bridge"},
		{"boundary: RTM_NEWMDB - 1", unix.RTM_NEWMDB - 1, "not bridge"},
		{"boundary: RTM_GETMDB (NEWMDB + 2)", unix.RTM_GETMDB, "not bridge"},
		{"boundary: RTM_NEWVLAN - 1", unix.RTM_NEWVLAN - 1, "not bridge"},
		{"boundary: RTM_GETVLAN (NEWVLAN + 2)", unix.RTM_GETVLAN, "not bridge"},
		{"boundary: RTM_NEWTUNNEL - 1", unix.RTM_NEWTUNNEL - 1, "not bridge"},
		{"boundary: RTM_GETTUNNEL (NEWTUNNEL + 2)", unix.RTM_GETTUNNEL, "not bridge"},
		{"boundary: the largest type", 0xffff, "not bridge"},
		{"corner: NLMSG_TSTAMP (15) is its own kind, not none", 15, "tstamp"},
		{"corner: type 0", 0, "not bridge"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			obj, del := BrEventKind(tc.typ)
			got := obj.String()
			if del {
				got += " del"
			}
			if got != tc.expected {
				t.Errorf("BrEventKind(%d) = %q, want %q", tc.typ, got, tc.expected)
			}
		})
	}
	if s := BrObj(200).String(); s != "BrObj(?)" {
		t.Errorf("BrObj(200).String() = %q", s)
	}
}
