//go:build darwin

package main

import (
	"os"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp"
	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/darwin"
)

// darwinSource reads the live PCB list through pkg/bsdtcp/darwin.
type darwinSource struct {
	host  darwin.Host
	clock bsdtcp.ClockInfo
	// The three kernel reads, as fields so tests can replace them.
	readPCB func() ([]byte, error)
}

// newLiveSource is the macOS half of the platform split: one sysctl read for
// the PCB list, plus the host and clock metadata every poll is stamped with.
// Both are read once; neither changes while the process runs.
func newLiveSource() (liveSource, error) {
	host, err := darwin.ReadHost()
	if err != nil {
		return nil, err
	}
	clock, err := darwin.ClockRate()
	if err != nil {
		return nil, err
	}
	return &darwinSource{host: host, clock: clock, readPCB: darwin.ReadPcbListN}, nil
}

// readHostMeta reads the host facts a poll is stamped with. Every one of
// them is an unprivileged sysctl.
func readHostMeta() (hostMeta, error) {
	host, err := darwin.ReadHost()
	if err != nil {
		return hostMeta{}, err
	}
	clock, err := darwin.ClockRate()
	if err != nil {
		return hostMeta{}, err
	}
	return hostMeta{
		KernelVersion: host.KernelVersion,
		OSVersion:     host.OSVersion,
		BootSession:   host.BootSession,
		Hostname:      host.Hostname,
		Hz:            clock.Hz,
	}, nil
}

// Privileged is whether this process is root: only then does the kernel
// list the PCBs.
func (s *darwinSource) Privileged() bool { return os.Geteuid() == 0 }

func (s *darwinSource) Read() ([]byte, time.Time, hostMeta, error) {
	at := time.Now()
	raw, err := s.readPCB()
	if err != nil {
		return nil, at, hostMeta{}, err
	}
	// The kernel clock the reply's deadlines are counted against, read
	// now that the bytes are in.
	uptime, err := uptimeMS()
	if err != nil {
		return nil, at, hostMeta{}, err
	}
	return raw, at, hostMeta{
		UptimeMS:      uptime,
		KernelVersion: s.host.KernelVersion,
		OSVersion:     s.host.OSVersion,
		BootSession:   s.host.BootSession,
		Hostname:      s.host.Hostname,
		Hz:            s.clock.Hz,
	}, nil
}
