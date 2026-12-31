//go:build !darwin

package main

import (
	"errors"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/daemon"
)

// errNotMacOS is what every fetch gets off macOS. The daemon still builds
// and runs elsewhere so its flags, socket and access rules can be tested.
var errNotMacOS = errors.New("net.inet.tcp.pcblist_n is a macOS sysctl; this daemon serves it on macOS only")

func newReader() daemon.Reader {
	return func() ([]byte, error) { return nil, errNotMacOS }
}
