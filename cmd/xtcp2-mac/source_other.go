//go:build !darwin

package main

import "errors"

// errNotMacOS is what a live poll gets everywhere but macOS. The binary still
// builds and runs on Linux so -replay, -layout and the fixture tests work
// there; it is also what the cross-compiled Mac binary is built from, so the
// two never diverge in decoding logic.
var errNotMacOS = errors.New("live collection needs macOS (net.inet.tcp.pcblist_n); -replay decodes a capture on any OS")

func newLiveSource() (liveSource, error) {
	return nil, errNotMacOS
}

// readHostMeta has nothing to read off macOS: a -daemon client there is a
// test or a relay, and its records carry empty host facts rather than a
// failure.
func readHostMeta() (hostMeta, error) {
	return hostMeta{}, nil
}
