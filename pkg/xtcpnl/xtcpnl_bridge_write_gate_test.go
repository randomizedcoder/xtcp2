package xtcpnl

import (
	"testing"

	"golang.org/x/sys/unix"
)

// TestBridgeWriteAdmitted pins the write gate for bridge's vlan writes
// (gobridge increment 27): RTM_NEWVLAN is vlan set and global set's, with a
// br_vlan_msg header; vlan add and del send RTM_SETLINK and RTM_DELLINK. The
// layout rows are TestBridgeWriteAdmittedBuild (tagged, beside BuildWriteRequest).
//
// go test ./pkg/xtcpnl/ -run TestBridgeWriteAdmitted
func TestBridgeWriteAdmitted(t *testing.T) {
	type want struct {
		admitted bool
		hdrLen   int
	}
	tests := []struct {
		description string
		msgType     uint16
		expected    want
	}{
		{"positive: RTM_NEWVLAN, vlan set and global set, admitted with br_vlan_msg", unix.RTM_NEWVLAN, want{true, BrVlanMsgSizeCst}},
		{"positive: RTM_SETLINK, vlan add, admitted as before", unix.RTM_SETLINK, want{true, IfInfomsgSizeCst}},
		{"positive: RTM_DELLINK, vlan del, admitted as before", unix.RTM_DELLINK, want{true, IfInfomsgSizeCst}},
		{"negative: RTM_DELVLAN, sent by no bridge command, not admitted", unix.RTM_DELVLAN, want{false, -1}},
		{"negative: RTM_GETVLAN, a GET is never a write", unix.RTM_GETVLAN, want{false, -1}},
		{"boundary: br_vlan_msg is 8 bytes", unix.RTM_NEWVLAN, want{true, 8}},
		{"corner: RTM_NEWLINK beside it is still ifinfomsg", unix.RTM_NEWLINK, want{true, IfInfomsgSizeCst}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			got := want{IsAdmittedWriteType(tc.msgType), FamilyHdrLen(tc.msgType)}
			if got != tc.expected {
				t.Errorf("type %d: got %+v, want %+v", tc.msgType, got, tc.expected)
			}
		})
	}
}
