//go:build goip_write

package goip

import (
	"flag"
	"testing"

	"golang.org/x/sys/unix"
)

// The W3 rows (tools/nlcapgen matrix_w3.go), ip macsec and ip vrf, through
// ws_object_replay_test.go's harness. macsec's SA and SC writes are generic
// netlink and its link adds route, so both are compared. Regenerate the
// golden with:
//
//	go test -tags goip_write ./internal/goip/ -run TestWsW3Goip -update-ws-w3

var updateWsW3 = flag.Bool("update-ws-w3", false, "rewrite testdata/ws-w3.txt")

func TestWsW3Goip(t *testing.T) {
	wsObjCheck(t, wsObjSpace{
		golden:     "testdata/ws-w3.txt",
		spaces:     []string{"macsec", "vrf"},
		writeTypes: map[uint16]bool{unix.RTM_NEWLINK: true},
		genl:       true,
		// A generic readback's capture holds no route socket message.
		routeFromReadbacks: true,
	}, *updateWsW3)
}
