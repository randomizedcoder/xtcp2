//go:build linux

package daemon

import (
	"net"
	"os/user"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// peerCred reads the caller's identity with SO_PEERCRED, which gives the
// pid, uid and primary gid; the supplementary groups come from the group
// database. Only the tests use this: the daemon serves on macOS.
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
		c    PeerCred
		serr error
	)
	err = rc.Control(func(fd uintptr) {
		u, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if err != nil {
			serr = err
			return
		}
		c.PID, c.UID, c.GID = int(u.Pid), int(u.Uid), int(u.Gid)
	})
	if err != nil {
		return PeerCred{}, err
	}
	if serr != nil {
		return PeerCred{}, serr
	}
	if u, err := user.LookupId(strconv.Itoa(c.UID)); err == nil {
		if names, err := u.GroupIds(); err == nil {
			c.Groups = []int{c.GID}
			for _, name := range names {
				if gid, err := strconv.Atoi(name); err == nil {
					c.Groups = append(c.Groups, gid)
				}
			}
		}
	}
	return c, nil
}
