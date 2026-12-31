//go:build darwin

package main

import (
	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/daemon"
	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/darwin"
)

// newReader is the one privileged call: the sysctl that lists every TCP
// protocol control block. pkg/bsdtcp/darwin grows the buffer until the
// kernel's reply fits.
func newReader() daemon.Reader {
	return func() ([]byte, error) { return darwin.ReadPcbListN() }
}
