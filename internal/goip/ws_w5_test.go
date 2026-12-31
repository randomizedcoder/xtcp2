//go:build goip_write

package goip

import (
	"flag"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The W5 rows (tools/nlcapgen matrix_w5.go), ip xfrm state and policy,
// through ws_object_replay_test.go's harness. The writes are NETLINK_XFRM,
// so the harness reads ip's captures and goip's write file as that
// protocol. Regenerate
// the golden with:
//
//	go test -tags goip_write ./internal/goip/ -run TestWsW5Goip -update-ws-w5

var updateWsW5 = flag.Bool("update-ws-w5", false, "rewrite testdata/ws-w5.txt")

func TestWsW5Goip(t *testing.T) {
	wsObjCheck(t, wsObjSpace{
		golden: "testdata/ws-w5.txt",
		spaces: []string{"xfrmobj", "xfrmx"},
		writeTypes: map[uint16]bool{
			xtcpnl.XfrmMsgNewSA: true, xtcpnl.XfrmMsgUpdSA: true, xtcpnl.XfrmMsgDelSA: true,
			xtcpnl.XfrmMsgNewPolicy: true, xtcpnl.XfrmMsgUpdPolicy: true, xtcpnl.XfrmMsgDelPolicy: true,
			xtcpnl.XfrmMsgFlushSA: true, xtcpnl.XfrmMsgFlushPolicy: true, xtcpnl.XfrmMsgSetDefault: true,
		},
		proto: unix.NETLINK_XFRM,
	}, *updateWsW5)
}
