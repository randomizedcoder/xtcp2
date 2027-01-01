//go:build darwin

package main

import "github.com/randomizedcoder/xtcp2/pkg/bsdtcp/darwin"

// uptimeMS reads the kernel's tcp_now: CLOCK_UPTIME_RAW in milliseconds,
// truncated to 32 bits. It is read by the source that fetched the reply,
// right after the bytes arrived, so the timer deadlines in the reply can be
// turned into the time left on them.
func uptimeMS() (uint32, error) {
	return darwin.UptimeMS()
}
