package xtcp

import (
	"net/netip"
	"sync/atomic"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
)

// The own-listener filter (#342, endpoint-scoped in #435): a record the
// daemon would publish about its own listener sockets is dropped before
// attributes and enrichment, in both the decoder (dropOwnListenerRecord)
// and the receiver's record-cap count (packetScan), through one shared
// predicate — recordIsOwnListener — so the cap and the output cannot
// drift on what is dropped.
//
// #435 semantics — match on endpoints, not port numbers:
//
//   - Server side: the record's local endpoint equals a bound listener, in
//     xtcp2's OWN namespace only. A same-port server in another namespace
//     (a container's HTTPS server while this daemon listens on :443) is
//     unrelated traffic and is reported.
//   - Client side: the record's remote endpoint equals a bound listener, in
//     ANY namespace. The client-side mirror of a connection to a published
//     listener — in the connecting container's namespace — is the other
//     half of the #431 record amplifier and must stay filtered.
//
// A wildcard bind (0.0.0.0, ::) matches on the port alone, deliberately:
// a :: bind is dual-stack (IPV6_V6ONLY=0 is Go's default) and NAT rewrote
// the peer address by the time an inet_diag dump sees it — a Docker
// port-publish maps host:p to container:p, so the remote endpoint of a
// published-port client is the bridge address, not the bound one. An
// address-exact wildcard match would unfilter DNAT'd amplifiers. The
// price: under a wildcard bind, a same-port connection to an unrelated
// service is dropped as before (#435's known residual); bind a specific
// address, or set report_own_listener_sockets, to avoid it.
const (
	afInet  = 2 // AF_INET — inet_diag's idiag_family for an IPv4 socket
	afInet6 = 10
)

// selfListenerSet holds the endpoints xtcp2's own listeners bound, in the
// wire form inet_diagSockID carries. nil (never set, or set empty) means
// the daemon registered no TCP listener — the filter is a no-op. Written
// once at startup (cmd/xtcp2, after binding the listeners) and read once
// per decoded record, so an atomic pointer keeps the hot path lock-free.
var selfListenerEndpoints atomic.Pointer[selfListenerSet]

// selfListenerSet is what a set of bound endpoints compiles to: specific
// binds as an exact address+port set, wildcard binds as a port-only set.
// Addresses are normalized the same way on both sides — v4-mapped v6
// (::ffff:a.b.c.d) to v4, zone dropped — at registration here and per
// record in wireAddr, so a dual-stack listener's mapped sockets match
// their v4 bind with no special case.
type selfListenerSet struct {
	endpoints map[selfEndpoint]struct{}
	// endpointPorts is endpoints' ports alone: a record whose port no
	// specific bind uses (nearly all) skips the address decode and the
	// netip-keyed lookup, which hashes far slower than a uint32.
	endpointPorts map[uint32]struct{}
	// wildcardPorts matches any address, either family, either side: a
	// bound 0.0.0.0 or :: port (dual-stack, and NAT makes the peer
	// address unreliable — see the package comment above). uint32 keys,
	// not uint16: Go's map fast path covers only 32/64-bit and string
	// keys, and this lookup runs per record (BenchmarkPacketRecordIsOwn).
	wildcardPorts map[uint32]struct{}
}

// selfEndpoint keys a specific bind. The port is uint32, the width the
// record carries, so a lookup needs no narrowing conversion.
type selfEndpoint struct {
	addr netip.Addr
	port uint32
}

// SetSelfListenerEndpoints records the TCP endpoints xtcp2's own listeners
// bound, for the endpoint-scoped self-observation record filter (#435 —
// the #342 follow-up). cmd/xtcp2 calls it once at startup after the
// listeners bind; an empty call clears the set (tests use this to reset
// between cases). A daemon with no TCP listener (the Unix-socket shape)
// registers nothing and the filter is a no-op.
func SetSelfListenerEndpoints(eps ...netip.AddrPort) {
	if len(eps) == 0 {
		selfListenerEndpoints.Store(nil)
		return
	}
	selfListenerEndpoints.Store(newSelfListenerSet(eps...))
}

// newSelfListenerSet compiles bound endpoints into the match structure.
// The address is unmapped before the wildcard test, so ::ffff:0.0.0.0 is
// a wildcard like 0.0.0.0 and ::.
func newSelfListenerSet(eps ...netip.AddrPort) *selfListenerSet {
	s := &selfListenerSet{
		endpoints:     make(map[selfEndpoint]struct{}, len(eps)),
		endpointPorts: make(map[uint32]struct{}, len(eps)),
		wildcardPorts: make(map[uint32]struct{}, len(eps)),
	}
	for _, ep := range eps {
		addr := ep.Addr().Unmap().WithZone("")
		if addr.IsUnspecified() {
			s.wildcardPorts[uint32(ep.Port())] = struct{}{}
			continue
		}
		s.endpoints[selfEndpoint{addr: addr, port: uint32(ep.Port())}] = struct{}{}
		s.endpointPorts[uint32(ep.Port())] = struct{}{}
	}
	return s
}

// recordIsOwnListener is THE predicate: one function for the decoder and
// the receiver's record-cap count (#435). It reports whether a socket
// record is self-observation:
//
//   - the record's namespace is xtcp2's own AND its local endpoint
//     equals a bound listener (the listener itself, or a socket it
//     accepted — an accepted socket's local endpoint IS the listener's), or
//   - its remote endpoint equals a bound listener, in any namespace (the
//     client-side mirror of a connection to a published listener) —
//     except a loopback bind, which only the own namespace can reach:
//     127.0.0.1:p in a container is that container's own service.
//
// src/dst are inet_diag's raw address bytes (16 each; v4 in the first 4,
// per family), sport/dport host order. selfInode is xtcp2's own netns
// inode; netnsInode the record's. own nil (report_own_listener_sockets
// opted in, or no TCP listener bound) matches nothing.
func recordIsOwnListener(own *selfListenerSet, selfInode, netnsInode uint64, family uint32, src, dst []byte, sport, dport uint32) bool {
	if own == nil {
		return false
	}
	ownNs := netnsInode == selfInode
	if ownNs && own.matchEndpoint(family, src, sport, true) {
		return true
	}
	return own.matchEndpoint(family, dst, dport, ownNs)
}

// matchEndpoint reports whether (addr, port) equals a bound endpoint: a
// wildcard port first (any address, any family), then the specific binds.
// ownNs false skips loopback binds, which are per-namespace.
func (s *selfListenerSet) matchEndpoint(family uint32, raw []byte, port uint32, ownNs bool) bool {
	if _, ok := s.wildcardPorts[port]; ok {
		return true
	}
	if _, ok := s.endpointPorts[port]; !ok {
		return false
	}
	addr, ok := wireAddr(family, raw)
	if !ok || (!ownNs && addr.IsLoopback()) {
		return false
	}
	_, ok = s.endpoints[selfEndpoint{addr: addr, port: port}]
	return ok
}

// wireAddr reads an inet_diag address array in the record's family: v4 is
// the first 4 bytes, v6 all 16, unmapped so a dual-stack listener's v4
// socket (family v6, ::ffff:a.b.c.d) compares equal to its v4 bind.
func wireAddr(family uint32, raw []byte) (netip.Addr, bool) {
	switch {
	case family == afInet && len(raw) >= 4:
		return netip.AddrFrom4([4]byte(raw[:4])), true
	case family == afInet6 && len(raw) >= 16:
		return netip.AddrFrom16([16]byte(raw[:16])).Unmap(), true
	}
	return netip.Addr{}, false
}

// dropOwnListenerRecord reports whether rec is self-observation, per
// recordIsOwnListener above: the decoder's half of the shared predicate.
func (x *XTCP) dropOwnListenerRecord(rec *xtcp_flat_record.XtcpFlatRecord) bool {
	return recordIsOwnListener(x.ownListenerSet(), x.selfNsInode, rec.GetNetnsInode(), rec.GetInetDiagMsgFamily(),
		rec.GetInetDiagMsgSocketSource(), rec.GetInetDiagMsgSocketDestination(),
		rec.GetInetDiagMsgSocketSourcePort(), rec.GetInetDiagMsgSocketDestinationPort())
}

// ownListenerSet is the endpoint set the filter drops, or nil when it drops
// nothing: report_own_listener_sockets is on, or no TCP listener was
// registered. The decoder and the receiver's -maxRecordsPerNetns count
// (dumpTracker) both read it, so they agree on which records are dropped.
func (x *XTCP) ownListenerSet() *selfListenerSet {
	if x.config.GetReportOwnListenerSockets() {
		return nil
	}
	return selfListenerEndpoints.Load()
}
