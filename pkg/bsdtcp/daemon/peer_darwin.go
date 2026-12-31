//go:build darwin

package daemon

import (
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// peerCred reads the caller's identity with two getsockopt calls the kernel
// answers from the connection itself: LOCAL_PEERCRED gives the uid and every
// group, LOCAL_PEERPID the pid. No directory service is involved, so a lookup
// can neither hang the daemon nor disagree with the kernel about who
// connected. It works without cgo.
func peerCred(conn net.Conn) (PeerCred, error) {
	sc, ok := conn.(syscall.Conn)
	if !ok {
		return PeerCred{}, errNoPeerCred
	}
	rc, err := sc.SyscallConn()
	if err != nil {
		return PeerCred{}, err
	}
	var (
		c       PeerCred
		credErr error
		idErr   error
	)
	err = rc.Control(func(fd uintptr) {
		x, err := unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		if err != nil {
			idErr = err
			return
		}
		c.UID = int(x.Uid)
		n := min(int(x.Ngroups), len(x.Groups))
		for _, g := range x.Groups[:max(n, 0)] {
			c.Groups = append(c.Groups, int(g))
		}
		if n > 0 {
			c.GID = int(x.Groups[0])
		}
		pid, err := unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
		if err != nil {
			credErr = err
			return
		}
		c.PID = pid
	})
	switch {
	case err != nil:
		return PeerCred{}, err
	case idErr != nil:
		return PeerCred{}, idErr
	case credErr != nil:
		return PeerCred{}, credErr
	}
	return c, nil
}
