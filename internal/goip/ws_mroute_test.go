//go:build goip_write

package goip

import (
	"flag"
	"testing"

	"golang.org/x/sys/unix"
)

// The W2 rows (tools/nlcapgen matrix_mroute.go), ip mroute and ip mrule,
// through ws_object_replay_test.go's harness. Regenerate the golden with:
//
//	go test -tags goip_write ./internal/goip/ -run TestWsMrouteGoip -update-ws-mroute

var updateWsMroute = flag.Bool("update-ws-mroute", false, "rewrite testdata/ws-mroute.txt")

func TestWsMrouteGoip(t *testing.T) {
	wsObjCheck(t, wsObjSpace{
		golden:     "testdata/ws-mroute.txt",
		spaces:     []string{"mroute", "mrule"},
		writeTypes: map[uint16]bool{unix.RTM_NEWRULE: true, unix.RTM_DELRULE: true},
	}, *updateWsMroute)
}
