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
// v4/v6 binds as exact address+port maps, and wildcard binds as a
// port-only set. v4-mapped v6 binds (netip's Is4In6) normalize to v4.
// The maps' key bytes are the same bytes inet_diag carries — v4 in the
// first 4 bytes of idiag_src/idiag_dst, v6 all 16 — so matching is a
// slice copy and a lookup, no per-record address parsing.
type selfListenerSet struct {
	v4 map[[4]byte]map[uint16]struct{}
	v6 map[[16]byte]map[uint16]struct{}
	// wildcardPorts matches any address, either family, either side: a
	// bound 0.0.0.0 or :: port (dual-stack, and NAT makes the peer
	// address unreliable — see the package comment above).
	wildcardPorts map[uint16]struct{}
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
func newSelfListenerSet(eps ...netip.AddrPort) *selfListenerSet {
	s := &selfListenerSet{wildcardPorts: map[uint16]struct{}{}}
	for _, ep := range eps {
		port := ep.Port()
		addr := ep.Addr()
		if addr.IsUnspecified() { // 0.0.0.0 or :: — port-only match
			s.wildcardPorts[port] = struct{}{}
			continue
		}
		if a := addr.Unmap(); a.Is4() { // ::ffff:a.b.c.d normalizes to v4
			var k [4]byte
			b4 := a.As4()
			copy(k[:], b4[:])
			if s.v4[k] == nil {
				if s.v4 == nil {
					s.v4 = map[[4]byte]map[uint16]struct{}{}
				}
				s.v4[k] = map[uint16]struct{}{}
			}
			s.v4[k][port] = struct{}{}
			continue
		}
		var k [16]byte
		b16 := addr.As16()
		copy(k[:], b16[:])
		if s.v6[k] == nil {
			if s.v6 == nil {
				s.v6 = map[[16]byte]map[uint16]struct{}{}
			}
			s.v6[k] = map[uint16]struct{}{}
		}
		s.v6[k][port] = struct{}{}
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
//     client-side mirror of a connection to a published listener).
//
// src/dst are inet_diag's raw address bytes (16 each; v4 in the first 4,
// per family), sport/dport host order. selfInode is xtcp2's own netns
// inode; netnsInode the record's. own nil (report_own_listener_sockets
// opted in, or no TCP listener bound) matches nothing.
func recordIsOwnListener(own *selfListenerSet, selfInode, netnsInode uint64, family uint32, src, dst []byte, sport, dport uint32) bool {
	if own == nil {
		return false
	}
	if netnsInode == selfInode && own.matchEndpoint(family, src, sport) {
		return true
	}
	return own.matchEndpoint(family, dst, dport)
}

// matchEndpoint reports whether (addr, port) equals a bound endpoint in the
// record's family: a wildcard port first (any address), then the specific
// binds. A v6 address that is v4-mapped also tries the v4 map — a
// dual-stack listener's v4 connections present as family v6 with a mapped
// remote address.
func (s *selfListenerSet) matchEndpoint(family uint32, addr []byte, port uint32) bool {
	if s == nil {
		return false
	}
	if _, ok := s.wildcardPorts[uint16(port)]; ok {
		return true
	}
	switch family {
	case afInet:
		if len(addr) >= 4 && s.v4 != nil {
			var k [4]byte
			copy(k[:], addr[:4])
			if ports, ok := s.v4[k]; ok {
				_, ok := ports[uint16(port)]
				return ok
			}
		}
	case afInet6:
		if len(addr) >= 16 && s.v6 != nil {
			var k [16]byte
			copy(k[:], addr[:16])
			if ports, ok := s.v6[k]; ok {
				_, ok := ports[uint16(port)]
				return ok
			}
		}
		// A v4-mapped v6 address (::ffff:a.b.c.d) is the wire form of a
		// v4 socket on a dual-stack listener; the bytes after the
		// 12-byte prefix are the v4 address the daemon bound.
		if len(addr) >= 16 && isV4Mapped(addr) && s.v4 != nil {
			var k [4]byte
			copy(k[:], addr[12:16])
			if ports, ok := s.v4[k]; ok {
				_, ok := ports[uint16(port)]
				return ok
			}
		}
	}
	return false
}

// isV4Mapped reports whether addr is the ::ffff:a.b.c.d form: 10 zero
// bytes, 0xff 0xff, then the 4 v4 bytes.
func isV4Mapped(addr []byte) bool {
	for i := 0; i < 10; i++ {
		if addr[i] != 0 {
			return false
		}
	}
	return addr[10] == 0xff && addr[11] == 0xff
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
