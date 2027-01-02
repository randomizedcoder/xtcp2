package main

import (
	"context"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/daemon"
)

// daemonSource fetches every reply from xtcp2-macd instead of reading the
// kernel: the privilege-separated way to collect. The daemon does the one
// privileged sysctl; the host facts are read here, because on macOS they
// are unprivileged sysctls (kern.clockrate, the hostname, the kernel and
// OS versions), and this process is where they are used.
type daemonSource struct {
	client *daemon.Client
	host   hostMeta
}

// newDaemonSource prepares a source that fetches from the daemon at path.
// It does not connect: a daemon that is down is reported by the first poll,
// with the socket path in the message.
func newDaemonSource(path string) (liveSource, error) {
	host, err := readHostMeta()
	if err != nil {
		return nil, err
	}
	return &daemonSource{client: &daemon.Client{Socket: path}, host: host}, nil
}

// Privileged is true: a daemon that is not root does not return an empty
// list, it refuses the fetch with its own status.
func (s *daemonSource) Privileged() bool { return true }

func (s *daemonSource) Read() ([]byte, time.Time, hostMeta, error) {
	raw, readAt, err := s.client.Fetch(context.Background())
	if err != nil {
		return nil, readAt, s.host, err
	}
	// Read here, on this machine, rather than in the daemon: the protocol
	// stays as it is, and the clock is the one the records are dated with.
	uptime, err := uptimeMS()
	if err != nil {
		return nil, readAt, s.host, err
	}
	s.host.UptimeMS = uptime
	return raw, readAt, s.host, nil
}
