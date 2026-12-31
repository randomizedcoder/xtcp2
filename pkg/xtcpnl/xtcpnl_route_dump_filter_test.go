package xtcpnl

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/unix"
)

// TestBuildDumpRouteRequestSelect is iproute_dump_filter's four fields.
//
// go test ./pkg/xtcpnl/ -run TestBuildDumpRouteRequestSelect
func TestBuildDumpRouteRequestSelect(t *testing.T) {
	type want struct {
		length, flags uint32
		protocol      uint8
	}
	tests := []struct {
		description string
		filter      RouteDumpFilter
		expected    want
	}{
		{"positive: cached sets RTM_F_CLONED", RouteDumpFilter{Flags: unix.RTM_F_CLONED, Table: unix.RT_TABLE_MAIN},
			want{length: 36, flags: 0x200}},
		{"positive: protocol, table and device", RouteDumpFilter{Protocol: 4, Table: 254, Oif: 3}, want{length: 44, protocol: 4}},
		{"negative: nothing is the bare request", RouteDumpFilter{}, want{length: 28}},
		{"boundary: the largest table", RouteDumpFilter{Table: 0xFFFFFFFF}, want{length: 36}},
		{"corner: cached over every table has no attribute", RouteDumpFilter{Flags: unix.RTM_F_CLONED}, want{length: 28, flags: 0x200}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			b, err := BuildDumpRouteRequestSelect(unix.AF_INET, tc.filter, 1)
			if err != nil {
				t.Fatal(err)
			}
			got := want{binary.NativeEndian.Uint32(b), binary.NativeEndian.Uint32(b[24:28]), b[21]}
			if got != tc.expected {
				t.Errorf("got %+v, expected %+v", got, tc.expected)
			}
		})
	}
}
