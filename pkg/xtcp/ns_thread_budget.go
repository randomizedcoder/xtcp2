package xtcp

import (
	"log"
	"sync"
	"sync/atomic"
)

// The OS-thread budget for namespace admission (issue #389, measured in
// rt-11-11: a flood of 4200 empty host netns killed the daemon ~50 s in —
// `fatal error: thread exhaustion` at the 937th flood entry — because every
// admitted namespace pins OS threads for its lifetime:
//
//   - netNamespaceInstance's LockOSThread'd M, which stays in the namespace
//     for listenNamespace (the thread cannot serve anyone else), and
//   - the socket receiver's Recvfrom: a raw syscall.Socket fd is not in the
//     netpoller, so the blocked syscall pins an M for its duration (with
//     -ioUring the ring goroutine's LockOSThread adds a third).
//
// The decode pools are channel-blocked and share Ms — they cost none.
//
// The -maxNetns default (4096) sits above the -maxThreads default (2000),
// so the configured cap itself is unreachable: ~2 threads per namespace
// fatal-errors the process at ~950 tracked namespaces — no deferred cleanup
// runs (exit 2), the catcher freezes, and no daemon-side counter can exist
// because the daemon is dead. The fix is the admission floor: the reconcile
// admits at most (threads − headroom) / per-namespace namespaces, and the
// overflow waits in the -maxNetns queue — counted in
// xtcp_netns_dropped_total{reason="max_netns"} exactly as a configured
// cap's overflow is, with the waiting-queue bound (4 × the effective cap)
// keeping the queue itself bounded under a flood.
//
// Deliberately NOT clamped at the config: the scan cap (4 × -maxNetns) keeps
// sizing from the CONFIGURED value so a flood is still fully scanned (its
// coverage stays visible), and checkFDLimit keeps warning about the
// configured fd need; only the admission decision — the point where threads
// are actually launched — takes the floor.

// goDefaultMaxThreads mirrors the Go runtime's debug.SetMaxThreads default
// (10,000 threads), used when the daemon runs without -maxThreads.
const goDefaultMaxThreads = 10000

// netnsThreadHeadroomCst reserves OS threads for everything that is not a
// per-namespace collector: the gRPC and HTTP listeners (a connection's
// reader can park an M in a blocked read), the poller, the destination
// writers, the resolver scans and transient bursts. The measured edge on
// the red-team VM: the fatal fired at ~937 flood namespaces — ~1874
// collector Ms — leaving the rest of the daemon ~126. 500 covers that
// baseline with margin.
const netnsThreadHeadroomCst = 500

// The OS threads one admitted namespace pins for its lifetime (see the
// file comment): the locked instance M + the Recvfrom-blocked receiver,
// plus the io_uring ring goroutine's M with -ioUring.
const (
	netnsThreadsPerNs        = 2
	netnsThreadsPerNsIoUring = 3
)

// netnsThreadBudget holds the daemon's effective debug.SetMaxThreads value
// (0 = unset: the Go default). A package-level seam rather than a config
// field: the XtcpConfig proto carries the operator's intent, while this is
// a runtime fact about the process that the reconcile needs from its first
// cycle — and the seam keeps tests able to pin it without a proto change.
var netnsThreadBudget atomic.Int64

// SetNetnsThreadBudget records the daemon's OS-thread ceiling: the
// effective -maxThreads value (the Go default's 10,000 when it is 0 or
// unset). cmd/xtcp2 calls it once at startup, before the collectors start;
// values <= 0 keep the previous setting.
func SetNetnsThreadBudget(maxThreads int) {
	if maxThreads > 0 {
		netnsThreadBudget.Store(int64(maxThreads))
	}
}

// netnsThreadCap returns the namespace count the thread budget can hold:
// (threads − headroom) / per-namespace, always at least 1 (a floor of 0
// would mean admitting nothing at all — the daemon's own namespace is
// always admitted regardless, by admitNamespaces). It also returns the
// effective thread ceiling and the per-namespace cost, for the clamp's
// one-line announcement.
func (x *XTCP) netnsThreadCap() (cap, threads, per int) {
	threads = int(netnsThreadBudget.Load())
	if threads <= 0 {
		threads = goDefaultMaxThreads
	}
	per = netnsThreadsPerNs
	if x.config.GetIoUring() {
		per = netnsThreadsPerNsIoUring
	}
	cap = (threads - netnsThreadHeadroomCst) / per
	if cap < 1 {
		cap = 1
	}
	return cap, threads, per
}

// warnNetnsThreadCapOnce keeps the clamp announcement to a single log line:
// the reconcile consults the budget every cycle, the config is startup-only
// (preserveCaps), so the clamp is stable for the daemon's life.
var warnNetnsThreadCapOnce sync.Once

// effectiveMaxNetns is the admission bound: the configured -maxNetns, or the
// thread-budget floor when the configuration sits above what the process
// can hold. 0 stays 0 — unlimited is an explicit operator opt-out — but
// the ceiling is still announced once so the operator knows where the fatal
// edge is.
func (x *XTCP) effectiveMaxNetns() uint32 {
	configured := x.config.GetMaxNetns()
	if configured == 0 {
		warnNetnsThreadCapOnce.Do(func() {
			_, threads, per := x.netnsThreadCap()
			log.Printf("-maxNetns is unlimited (0) with a %d-thread ceiling: ~%d namespaces is the fatal edge (fatal error: thread exhaustion, exit 2 — no cleanup runs); set -maxNetns under it or raise -maxThreads",
				threads, (threads-netnsThreadHeadroomCst)/per)
		})
		return 0
	}
	cap, threads, per := x.netnsThreadCap()
	if int(configured) > cap {
		warnNetnsThreadCapOnce.Do(func() {
			log.Printf("maxNetns admission capped by the thread budget: -maxNetns %d exceeds the %d namespaces %d threads can hold (%d per namespace, %d headroom); admitting at most %d — the rest wait in the -maxNetns queue (xtcp_netns_dropped_total{reason=\"max_netns\"}); raise -maxThreads or lower -maxNetns",
				configured, cap, threads, per, netnsThreadHeadroomCst, cap)
		})
		return uint32(cap)
	}
	return configured
}
