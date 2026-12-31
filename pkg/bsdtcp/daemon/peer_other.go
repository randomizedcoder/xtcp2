//go:build !darwin && !linux

package daemon

import "net"

// peerCred is what a platform without peer credentials gets: the daemon
// refuses every caller rather than serve unattributed.
func peerCred(net.Conn) (PeerCred, error) {
	return PeerCred{}, errNoPeerCred
}
