package xtcp

import (
	"sync/atomic"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
)

// selfListenerPorts holds the TCP ports xtcp2's own listeners bound, keyed
// for the decode-path membership check. nil (never set, or set empty)
// means the daemon registered no TCP listener — the filter is a no-op.
// Written once at startup (cmd/xtcp2, after binding the listeners) and read
// once per decoded record, so an atomic pointer keeps the hot path
// lock-free. The getter shape follows SetNetnsThreadBudget.
var selfListenerPorts atomic.Pointer[map[uint32]struct{}]

// SetSelfListenerPorts records the TCP ports xtcp2's own listeners bound,
// for the self-observation record filter (issue #342). cmd/xtcp2 calls it
// once at startup; an empty call clears the set (tests use this to reset
// between cases).
func SetSelfListenerPorts(ports ...uint16) {
	if len(ports) == 0 {
		selfListenerPorts.Store(nil)
		return
	}
	m := make(map[uint32]struct{}, len(ports))
	for _, p := range ports {
		m[uint32(p)] = struct{}{}
	}
	selfListenerPorts.Store(&m)
}

// dropOwnListenerRecord reports whether rec is self-observation: either
// endpoint carries one of this daemon's own TCP listener ports. Called
// once per decoded record, before attributes and enrichment — the whole
// point is that the record never gets that far.
//
// Both directions are checked on purpose. The accepted side of a
// connection to a daemon listener has the listener port as its LOCAL port
// (this daemon's own namespaces); the client-side mirror in another
// tracked namespace (the attacker's container) has it as its REMOTE port.
// Dropping only the local match would leave half the amplifier standing.
//
// report_own_listener_sockets=true opts the deployment back into
// self-observation; an empty port set (no TCP listeners) matches nothing.
func (x *XTCP) dropOwnListenerRecord(rec *xtcp_flat_record.XtcpFlatRecord) bool {
	return isOwnListenerPort(x.ownListenerPorts(), rec.InetDiagMsgSocketSourcePort, rec.InetDiagMsgSocketDestinationPort)
}

// ownListenerPorts is the port set the filter drops, or nil when it drops
// nothing: report_own_listener_sockets is on, or no TCP listener was
// registered. The decoder and the receiver's -maxRecordsPerNetns count
// (dumpTracker) both read it, so they agree on which records are dropped.
func (x *XTCP) ownListenerPorts() *map[uint32]struct{} {
	if x.config.GetReportOwnListenerSockets() {
		return nil
	}
	return selfListenerPorts.Load()
}

// isOwnListenerPort reports whether either port is in ports (nil: none).
func isOwnListenerPort(ports *map[uint32]struct{}, sport, dport uint32) bool {
	if ports == nil {
		return false
	}
	_, s := (*ports)[sport]
	_, d := (*ports)[dport]
	return s || d
}
