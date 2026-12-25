package xtcpnl

import (
	"bytes"
	"testing"

	"golang.org/x/sys/unix"
)

// TestBuildDumpNeighRequestSelect pins ipneigh_dump_filter's request.
//
// go test ./pkg/xtcpnl/ -run TestBuildDumpNeighRequestSelect
func TestBuildDumpNeighRequestSelect(t *testing.T) {
	head := func(length, family, flags byte) []byte {
		return []byte{length, 0, 0, 0, 0x1e, 0, 0x01, 0x03, 7, 0, 0, 0, 0, 0, 0, 0,
			family, 0, 0, 0, 0, 0, 0, 0, 0, 0, flags, 0}
	}
	cat := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	tests := []struct {
		description string
		family      uint8
		filter      NeighDumpFilter
		expected    []byte
	}{
		{"negative: no filter sends no attribute", 0, NeighDumpFilter{}, head(28, 0, 0)},
		{"positive: a master", 0, NeighDumpFilter{Master: 5}, cat(head(36, 0, 0), []byte{8, 0, 9, 0, 5, 0, 0, 0})},
		{"boundary: nomaster is 0xffffffff", unix.AF_INET, NeighDumpFilter{Master: 0xffffffff},
			cat(head(36, 2, 0), []byte{8, 0, 9, 0, 0xff, 0xff, 0xff, 0xff})},
		{"corner: the device comes before the master, with the proxy table", 0,
			NeighDumpFilter{Flags: unix.NTF_PROXY, Ifindex: 3, Master: 5},
			cat(head(44, 0, 8), []byte{8, 0, 8, 0, 3, 0, 0, 0, 8, 0, 9, 0, 5, 0, 0, 0})},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, err := BuildDumpNeighRequestSelect(tc.family, tc.filter, 7)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, tc.expected) {
				t.Errorf("got %x\nexpected %x", got, tc.expected)
			}
		})
	}
}
