//go:build goip_write

package goip

import (
	"flag"
	"testing"
)

// The W4 rows (tools/nlcapgen matrix_w4.go), ip l2tp, ip fou's writes and
// ip ila, through ws_object_replay_test.go's harness; all three write
// generic netlink. Regenerate the golden with:
//
//	go test -tags goip_write ./internal/goip/ -run TestWsW4Goip -update-ws-w4

var updateWsW4 = flag.Bool("update-ws-w4", false, "rewrite testdata/ws-w4.txt")

func TestWsW4Goip(t *testing.T) {
	wsObjCheck(t, wsObjSpace{
		golden: "testdata/ws-w4.txt",
		spaces: []string{"l2tp", "fouwrite", "ilaobj"},
		genl:   true,
	}, *updateWsW4)
}
