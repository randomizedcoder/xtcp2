//go:build goip_write

package goip

import (
	"flag"
	"testing"
)

// The W6 rows (tools/nlcapgen matrix_w6.go), ip sr and ip ioam, through
// ws_object_replay_test.go's harness. hmac set reads its secret from stdin,
// which the replay can't feed, so those rows are "shell"; their readbacks
// replay. Regenerate the golden with:
//
//	go test -tags goip_write ./internal/goip/ -run TestWsW6Goip -update-ws-w6

var updateWsW6 = flag.Bool("update-ws-w6", false, "rewrite testdata/ws-w6.txt")

func TestWsW6Goip(t *testing.T) {
	wsObjCheck(t, wsObjSpace{
		golden: "testdata/ws-w6.txt",
		spaces: []string{"sr", "ioam"},
		genl:   true,
	}, *updateWsW6)
}
