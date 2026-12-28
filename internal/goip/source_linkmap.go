package goip

import (
	"bytes"

	"github.com/randomizedcoder/xtcp2/internal/goip/req"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// linkMapCache is ll_init_map's `initialized`: its link dump goes out once
// per process, so in a batch only the first command that needs it sends it.
// The later ones get the first answer, which is what ip's map still holds.
type linkMapCache struct {
	on, filled bool
	bodies     [][]byte
}

// get is the kept answer, when request is ll_init_map's.
func (m *linkMapCache) get(request []byte) ([][]byte, bool) {
	if !m.filled || !isLinkMapDump(request) {
		return nil, false
	}
	return m.bodies, true
}

// put keeps the answer to ll_init_map's request; other requests pass.
func (m *linkMapCache) put(request []byte, bodies [][]byte) {
	if m.on && !m.filled && isLinkMapDump(request) {
		m.filled, m.bodies = true, bodies
	}
}

// nlmsgSeqOffCst and nlmsgSeqEndCst bound nlmsg_seq in struct nlmsghdr.
const (
	nlmsgSeqOffCst = 8
	nlmsgSeqEndCst = 12
)

// isLinkMapDump reports whether request is ll_init_map's, whatever its seq.
func isLinkMapDump(request []byte) bool {
	want, err := xtcpnl.BuildDumpLinkRequestExt(unix.AF_UNSPEC, req.ExtMaskLLInitMap(), 0)
	return err == nil && len(request) == len(want) && bytes.Equal(request[:nlmsgSeqOffCst], want[:nlmsgSeqOffCst]) &&
		bytes.Equal(request[nlmsgSeqEndCst:], want[nlmsgSeqEndCst:])
}
