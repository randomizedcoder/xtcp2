//go:build goip_write

package goip

import (
	"flag"
	"testing"
)

// The W7 rows (tools/nlcapgen matrix_w7.go), ip tcp_metrics and ip mptcp's
// writes, through ws_object_replay_test.go's harness. Regenerate the golden
// with:
//
//	go test -tags goip_write ./internal/goip/ -run TestWsW7Goip -update-ws-w7

var updateWsW7 = flag.Bool("update-ws-w7", false, "rewrite testdata/ws-w7.txt")

func TestWsW7Goip(t *testing.T) {
	wsObjCheck(t, wsObjSpace{
		golden: "testdata/ws-w7.txt",
		spaces: []string{"tcpm", "mptcpwrite"},
		genl:   true,
	}, *updateWsW7)
}
