//go:build goip_write

package goip

import (
	"golang.org/x/sys/unix"
)

// The descriptors `ip link … netns` opens with netnsGetFd, which the request
// carries as IFLA_NET_NS_FD.

// openFds is ip's open_fds: the descriptors a command opened for its
// request, closed once it is written.
type openFds []int

func (o *openFds) add(fd int) {
	*o = append(*o, fd)
}

// close closes them all. A failed close is EBADF, which nothing here can
// act on.
func (o *openFds) close() {
	for _, fd := range *o {
		if err := unix.Close(fd); err != nil {
			continue
		}
	}
	*o = nil
}
