//go:build goip_write

// Command goip-parity-run runs the netlink parity table's rows in the parity
// guest: each row's Setup and its ip, goip, ip captures.
//
// It is a separate binary from cmd/goip-parity, which must never be able to
// open a socket. See internal/parityrun.
package main

import (
	"os"

	"github.com/randomizedcoder/xtcp2/internal/parityrun"
)

func main() {
	os.Exit(parityrun.Run(os.Args[1:], os.Stdout, os.Stderr))
}
