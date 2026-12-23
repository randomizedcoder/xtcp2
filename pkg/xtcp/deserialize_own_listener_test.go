package xtcp

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// mkInetDiagRecord builds one synthetic inet_diag netlink message — a
// 16-byte nlmsghdr (type INET_DIAG, on-wire Len exactly hdr+body) plus a
// 72-byte inet_diag_msg whose socket id carries sport/dport in network
// byte order, the offsets DeserializeInetDiagMsgXTCP reads. No attributes:
// nlh.Len is hdr+body, so attrLen is 0 and the drop path's offset math is
// exercised with the empty tail. The addresses are zeroed (0.0.0.0) —
// mkInetDiagRecordEndpoint controls them.
func mkInetDiagRecord(sport, dport uint16) []byte {
	return mkInetDiagRecordEndpoint(2, netip.MustParseAddr("0.0.0.0"), sport, netip.MustParseAddr("0.0.0.0"), dport)
}

// mkInetDiagRecordEndpoint is mkInetDiagRecord with the family and both
// addresses under the test's control. A v4 address fills the first 4
// bytes of the 16-byte idiag_src/idiag_dst arrays (zero elsewhere), as the
// kernel does for AF_INET sockets; a v6 address fills all 16.
func mkInetDiagRecordEndpoint(family uint8, src netip.Addr, sport uint16, dst netip.Addr, dport uint16) []byte {
	b := make([]byte, xtcpnl.NlMsgHdrSizeCst+xtcpnl.InetDiagMsgSizeCst)
	binary.LittleEndian.PutUint32(b[0:4], uint32(len(b)))
	binary.LittleEndian.PutUint16(b[4:6], xtcpnl.NlMsgHdrTypeInetDiagCst)
	body := b[xtcpnl.NlMsgHdrSizeCst:]
	body[0] = family
	body[1] = 1 // TCP_ESTABLISHED
	binary.BigEndian.PutUint16(body[4:6], sport)
	binary.BigEndian.PutUint16(body[6:8], dport)
	putAddr(body[8:24], src)
	putAddr(body[24:40], dst)
	return b
}

// putAddr writes addr's wire form into a 16-byte inet_diag address array:
// a v4 address fills the first 4 bytes (the kernel's AF_INET layout); any
// v6 form — including v4-mapped, which stays mapped — fills all 16.
func putAddr(out []byte, addr netip.Addr) {
	if addr.Is4() {
		b4 := addr.As4()
		copy(out[:4], b4[:])
		return
	}
	b16 := addr.As16()
	copy(out, b16[:])
}

// wildcard registers the endpoints the pre-#435 filter knew: port-only
// matches, both directions, every namespace.
func wildcard(ports ...uint16) []netip.AddrPort {
	ep := netip.MustParseAddr("0.0.0.0")
	eps := make([]netip.AddrPort, 0, len(ports))
	for _, p := range ports {
		eps = append(eps, netip.AddrPortFrom(ep, p))
	}
	return eps
}

func ownListenerDropCount(x *XTCP) float64 {
	return testutil.ToFloat64(x.pC.WithLabelValues("Deserialize", "ownListenerDrop", "count"))
}

// TestDeserializeOwnListenerFilter drives Deserialize with synthetic
// records whose ports are under the test's control, asserting the #342
// self-observation filter under wildcard binds (#435: a wildcard bind
// matches on the port alone): a record whose local OR remote port is one
// of the daemon's own TCP listener ports is dropped before attributes and
// enrichment (never appended to the envelope, never fanned out), counted
// in ownListenerDrop, and does not disturb the records around it.
func TestDeserializeOwnListenerFilter(t *testing.T) {
	defer SetSelfListenerEndpoints()

	// The endpoints the "daemon" registered: a metrics listener on 9088
	// and a gRPC listener on 8889 (the red-team deploy's published pair),
	// both wildcard binds. The test records carry 0.0.0.0 addresses and
	// netns inode 0, equal to the test XTCP's selfNsInode 0 — the
	// daemon's own namespace.
	SetSelfListenerEndpoints(wildcard(9088, 8889)...)

	tests := []struct {
		description string
		sport       uint16
		dport       uint16
		optIn       bool
		wantDropped bool
	}{
		{"the listener itself (LISTEN row, dport 0): sport matches", 9088, 0, false, true},
		{"a conn accepted by the metrics listener: sport matches", 9088, 49152, false, true},
		{"a conn accepted by the gRPC listener: sport matches", 52000, 8889, false, true},
		{"the client-side mirror in the attacker's namespace: dport matches", 40200, 9088, false, true},
		{"an unrelated socket: neither port matches", 40200, 443, false, false},
		{"the catch: report_own_listener_sockets opts back in", 9088, 49152, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			x := newTestDeserializeXTCP(t)
			x.config.ReportOwnListenerSockets = tc.optIn
			buf := mkInetDiagRecord(tc.sport, tc.dport)
			rec, n, err := runDeserialize(t, x, buf)
			if err != nil {
				t.Fatalf("Deserialize: %v", err)
			}
			if n != 1 {
				t.Fatalf("n = %d, want 1 (the dropped record still counts as a message)", n)
			}
			rows := rec.EnvelopeRows()
			if tc.wantDropped {
				if rows != 0 {
					t.Fatalf("record appended to the envelope (rows=%d), want dropped", rows)
				}
				if got := ownListenerDropCount(x); got != 1 {
					t.Fatalf("ownListenerDrop = %v, want 1", got)
				}
			} else {
				if rows != 1 {
					t.Fatalf("envelope rows = %d, want 1", rows)
				}
				if got := ownListenerDropCount(x); got != 0 {
					t.Fatalf("ownListenerDrop = %v, want 0", got)
				}
			}
		})
	}
}

// TestDeserializeOwnListenerEndpoints is #435's table: the filter matches
// bound endpoints (address + port), not port numbers, and the server-side
// match is gated on the record being in xtcp2's own namespace. The test
// records carry netns inode 0 (runDeserialize's DeserializeArgs default);
// x.selfNsInode selects which side of the gate they fall on: 0 — the
// daemon's own namespace — or 7, any other.
func TestDeserializeOwnListenerEndpoints(t *testing.T) {
	defer SetSelfListenerEndpoints()

	// The daemon bound one specific v4 address and one specific v6
	// address, plus a wildcard port.
	SetSelfListenerEndpoints(
		netip.MustParseAddrPort("10.1.2.3:443"),
		netip.MustParseAddrPort("[2001:db8::1]:9443"),
		netip.MustParseAddrPort("0.0.0.0:9088"),
		netip.MustParseAddrPort("127.0.0.1:9090"),
	)
	v4 := netip.MustParseAddr("10.1.2.3")
	v4other := netip.MustParseAddr("10.9.9.9")
	v6 := netip.MustParseAddr("2001:db8::1")
	v6other := netip.MustParseAddr("2001:db8::2")
	mapped := netip.MustParseAddr("::ffff:10.1.2.3")
	mappedOther := netip.MustParseAddr("::ffff:10.9.9.9")
	any4 := netip.MustParseAddr("0.0.0.0")
	any6 := netip.MustParseAddr("::")
	lo := netip.MustParseAddr("127.0.0.1")

	tests := []struct {
		description   string
		selfInode     uint64
		family        uint8
		src           netip.Addr
		sport         uint16
		dst           netip.Addr
		dport         uint16
		optIn         bool
		expectedRows  int
		expectedDrops float64
	}{
		// Server side, own namespace: the listener row itself.
		{"own ns, the bound listener row (src = the bind)", 0, 2, v4, 443, any4, 0, false, 0, 1},
		{"own ns, a socket the listener accepted (src = the bind)", 0, 2, v4, 443, v4other, 49152, false, 0, 1},
		// Server side, own namespace, but a different address: a same-port
		// server on another local address is NOT the daemon's.
		{"own ns, same-port server on another address: reported", 0, 2, v4other, 443, any4, 0, false, 1, 0},
		// Server side in another namespace: the #435 headline — a
		// same-port server in a container is unrelated traffic.
		{"other ns, same-port server (the old false positive): reported", 7, 2, v4, 443, any4, 0, false, 1, 0},
		{"other ns, same-port server on another address: reported", 7, 2, v4other, 443, any4, 0, false, 1, 0},
		// Client side, any namespace: the remote endpoint is a bound
		// listener — the #431 amplifier's other half stays filtered.
		{"other ns, client to the published listener (the amplifier): dropped", 7, 2, v4other, 40200, v4, 443, false, 0, 1},
		{"own ns, client to the published listener: dropped", 0, 2, v4other, 40200, v4, 443, false, 0, 1},
		// Client side to an unrelated same-port server: the own-namespace
		// outbound-HTTPS false positive, fixed for specific binds.
		{"own ns, outbound to an unrelated same-port server: reported", 0, 2, v4other, 52000, v4other, 443, false, 1, 0},
		{"other ns, client to an unrelated same-port server: reported", 7, 2, v4other, 52000, v6, 443, false, 1, 0},
		// A loopback client to a specific bind is a different endpoint —
		// the documented specific-bind residual (#435's requirement is
		// endpoint equality).
		{"own ns, loopback client to a specific bind: reported (documented)", 0, 2, netip.MustParseAddr("127.0.0.1"), 52000, netip.MustParseAddr("127.0.0.1"), 443, false, 1, 0},
		// Wildcard bind: port-only, either side, any address — NAT makes
		// the peer address unreliable, so the amplifier shape stays
		// filtered everywhere (documented in SetSelfListenerEndpoints).
		{"other ns, client to the wildcard port: dropped", 7, 2, v4other, 40200, v4other, 9088, false, 0, 1},
		{"own ns, outbound to an unrelated same wildcard port: dropped (documented)", 0, 2, v4other, 52000, v4other, 9088, false, 0, 1},
		{"other ns, same-port server on the wildcard port: reported", 7, 2, v4other, 9088, any4, 0, false, 1, 0},
		// v6 specifics.
		{"other ns, v6 client to the v6 bind: dropped", 7, 10, v6other, 40200, v6, 9443, false, 0, 1},
		{"other ns, v6 client to a same-port other v6 server: reported", 7, 10, v6other, 40200, v6other, 9443, false, 1, 0},
		// A v4-mapped v6 record against the v4 bind: a dual-stack
		// listener's v4 sockets present as family v6 with a mapped
		// remote address.
		{"other ns, v4-mapped v6 client to the v4 bind: dropped", 7, 10, v6other, 40200, mapped, 443, false, 0, 1},
		// v6 and v4-mapped on the server side, and a v6 record on a
		// wildcard port (the wildcard is family-blind).
		{"own ns, the v6 bound listener row: dropped", 0, 10, v6, 9443, any6, 0, false, 0, 1},
		{"own ns, v4-mapped source on the v4 bind (a dual-stack accepted socket): dropped", 0, 10, mapped, 443, mappedOther, 40200, false, 0, 1},
		{"other ns, v6 client to the wildcard port: dropped", 7, 10, v6other, 40200, v6other, 9088, false, 0, 1},
		// A loopback bind is reachable from the own namespace only:
		// 127.0.0.1:9090 in a container is that container's own service.
		{"own ns, the loopback listener row: dropped", 0, 2, lo, 9090, any4, 0, false, 0, 1},
		{"own ns, client to the loopback bind: dropped", 0, 2, lo, 52000, lo, 9090, false, 0, 1},
		{"other ns, client to its own loopback :9090: reported", 7, 2, lo, 52000, lo, 9090, false, 1, 0},
		{"other ns, v4-mapped client to its own loopback :9090: reported", 7, 10, mappedOther, 52000, netip.MustParseAddr("::ffff:127.0.0.1"), 9090, false, 1, 0},
		// Boundary: the bound port one off, on the bound address.
		{"own ns, the bound address one port up: reported", 0, 2, v4, 444, any4, 0, false, 1, 0},
		// The opt-in stays.
		{"the catch: report_own_listener_sockets opts back in", 0, 2, v4, 443, any4, 0, true, 1, 0},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			x := newTestDeserializeXTCP(t)
			x.config.ReportOwnListenerSockets = tc.optIn
			x.selfNsInode = tc.selfInode
			buf := mkInetDiagRecordEndpoint(tc.family, tc.src, tc.sport, tc.dst, tc.dport)
			rec, n, err := runDeserialize(t, x, buf)
			if err != nil {
				t.Fatalf("Deserialize: %v", err)
			}
			if n != 1 {
				t.Fatalf("n = %d, want 1", n)
			}
			if rows := rec.EnvelopeRows(); rows != tc.expectedRows {
				t.Errorf("envelope rows = %d, expected %d", rows, tc.expectedRows)
			}
			if got := ownListenerDropCount(x); got != tc.expectedDrops {
				t.Errorf("ownListenerDrop = %v, expected %v", got, tc.expectedDrops)
			}
		})
	}
}

// TestDeserializeOwnListenerFilterNoPorts: with no endpoints registered
// (the daemon bound no TCP listener — the default Unix-socket shape), the
// filter is a no-op: every record flows.
func TestDeserializeOwnListenerFilterNoPorts(t *testing.T) {
	defer SetSelfListenerEndpoints()
	SetSelfListenerEndpoints()

	x := newTestDeserializeXTCP(t)
	rec, _, err := runDeserialize(t, x, mkInetDiagRecord(9088, 9088))
	if err != nil {
		t.Fatalf("Deserialize: %v", err)
	}
	if rows := rec.EnvelopeRows(); rows != 1 {
		t.Fatalf("envelope rows = %d, want 1 (no endpoints registered: nothing to match)", rows)
	}
	if got := ownListenerDropCount(x); got != 0 {
		t.Fatalf("ownListenerDrop = %v, want 0", got)
	}
}

// TestDeserializeOwnListenerFilterMiddleRecord: a dropped record in the
// middle of a packet must not disturb the records around it — the offset
// advances past the whole body, so the next record decodes normally.
// This is the amplifier's exact shape on the wire: the attack's sockets
// interleaved with the host's real telemetry.
func TestDeserializeOwnListenerFilterMiddleRecord(t *testing.T) {
	defer SetSelfListenerEndpoints()
	SetSelfListenerEndpoints(wildcard(9088)...)

	x := newTestDeserializeXTCP(t)
	buf := slices.Concat(
		mkInetDiagRecord(40200, 443),   // unrelated, kept
		mkInetDiagRecord(9088, 49152),  // the attack's accepted conn, dropped
		mkInetDiagRecord(49152, 9088),  // the attacker-side mirror, dropped
		mkInetDiagRecord(49152, 49153), // unrelated, kept
	)
	rec, n, err := runDeserialize(t, x, buf)
	if err != nil {
		t.Fatalf("Deserialize: %v", err)
	}
	if n != 4 {
		t.Fatalf("n = %d, want 4", n)
	}
	if rows := rec.EnvelopeRows(); rows != 2 {
		t.Fatalf("envelope rows = %d, want 2 (the two own-listener records dropped)", rows)
	}
	if got := ownListenerDropCount(x); got != 2 {
		t.Fatalf("ownListenerDrop = %v, want 2", got)
	}
	if got, want := envelopePorts(x), [][2]uint32{{40200, 443}, {49152, 49153}}; !slices.Equal(got, want) {
		t.Fatalf("kept records (sport, dport) = %v, want %v (the unrelated pair, in order)", got, want)
	}
}

// envelopePorts is the (sport, dport) of each record in the envelope, in order.
func envelopePorts(x *XTCP) [][2]uint32 {
	x.envelopeMu.Lock()
	defer x.envelopeMu.Unlock()
	var out [][2]uint32
	if x.currentEnvelope == nil {
		return out
	}
	for _, r := range x.currentEnvelope.Row {
		out = append(out, [2]uint32{r.InetDiagMsgSocketSourcePort, r.InetDiagMsgSocketDestinationPort})
	}
	return out
}

// TestDeserializeOwnListenerKeep: under -maxRecordsPerNetns, a dropped
// own-listener record does not use up the packet's keep budget, so the
// attack's sockets cannot push real records out.
func TestDeserializeOwnListenerKeep(t *testing.T) {
	defer SetSelfListenerEndpoints()
	SetSelfListenerEndpoints(wildcard(9088)...)

	own := func() []byte { return mkInetDiagRecord(9088, 49152) }
	host := func(p uint16) []byte { return mkInetDiagRecord(40000+p, 443) }

	tests := []struct {
		description   string
		buf           []byte
		keep          int
		optIn         bool
		expectedPorts []uint32 // the kept records' sports
		expectedDrops float64
	}{
		{description: "positive: own records ahead of the real ones leave the budget to the real ones",
			buf: slices.Concat(own(), own(), host(1), host(2), host(3)), keep: 2,
			expectedPorts: []uint32{40001, 40002}, expectedDrops: 2},
		{description: "negative: with no own records the budget is the first keep records",
			buf: slices.Concat(host(1), host(2), host(3)), keep: 2,
			expectedPorts: []uint32{40001, 40002}},
		{description: "boundary: own records after the budget is spent are skipped, not counted as drops",
			buf: slices.Concat(host(1), own(), host(2), own()), keep: 2,
			expectedPorts: []uint32{40001, 40002}, expectedDrops: 1},
		{description: "boundary: keep 0 keeps every real record",
			buf: slices.Concat(own(), host(1), own(), host(2)), keep: 0,
			expectedPorts: []uint32{40001, 40002}, expectedDrops: 2},
		{description: "corner: opted in, own records are kept and use the budget",
			buf: slices.Concat(own(), own(), host(1)), keep: 2, optIn: true,
			expectedPorts: []uint32{9088, 9088}},
		{description: "corner: a packet of only own records keeps nothing",
			buf: slices.Concat(own(), own(), own()), keep: 1,
			expectedDrops: 3},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newTestDeserializeXTCP(t)
			x.config.ReportOwnListenerSockets = tt.optIn
			if _, _, err := runDeserializeKeep(t, x, tt.buf, tt.keep); err != nil {
				t.Fatalf("Deserialize: %v", err)
			}
			got := envelopePorts(x)
			sports := make([]uint32, 0, len(got))
			for _, p := range got {
				sports = append(sports, p[0])
			}
			if !slices.Equal(sports, tt.expectedPorts) && (len(sports) != 0 || len(tt.expectedPorts) != 0) {
				t.Errorf("kept sports = %v, expected %v", sports, tt.expectedPorts)
			}
			if got := ownListenerDropCount(x); got != tt.expectedDrops {
				t.Errorf("ownListenerDrop = %v, expected %v", got, tt.expectedDrops)
			}
		})
	}
}

// TestPacketScanOwnListener: the receiver's header walk does not count
// own-listener records toward -maxRecordsPerNetns, running the same
// predicate the decoder does (#435) on the raw bytes.
func TestPacketScanOwnListener(t *testing.T) {
	wild := newSelfListenerSet(wildcard(9088)...)
	specific := newSelfListenerSet(netip.MustParseAddrPort("10.1.2.3:9088"))
	otherAddr := netip.MustParseAddr("10.9.9.9")
	short := mkInetDiagRecord(9088, 9088)[:xtcpnl.NlMsgHdrSizeCst+4] // header + 4 body bytes: no ports
	binary.LittleEndian.PutUint32(short[0:4], uint32(len(short)))
	// Ports present but the buffer ends inside the body: the decoder keeps
	// such a message as truncated, so the cap counts it too.
	const midBodyLen = xtcpnl.NlMsgHdrSizeCst + 40
	midBody := mkInetDiagRecord(9088, 49152)[:midBodyLen]
	binary.LittleEndian.PutUint32(midBody[0:4], midBodyLen)

	tests := []struct {
		description     string
		buf             []byte
		own             *selfListenerSet
		selfInode       uint64
		netnsInode      uint64
		expectedRecords int
	}{
		{description: "positive: wildcard port, own ns server side is not counted",
			buf: mkInetDiagRecord(9088, 1), own: wild, selfInode: 7, netnsInode: 7, expectedRecords: 0},
		{description: "positive: wildcard port, other ns client side is not counted",
			buf: mkInetDiagRecord(1, 9088), own: wild, selfInode: 7, netnsInode: 9, expectedRecords: 0},
		{description: "positive: #435 — a same-port server in another namespace is counted (reported)",
			buf: mkInetDiagRecord(9088, 1), own: wild, selfInode: 7, netnsInode: 9, expectedRecords: 1},
		{description: "positive: a specific bind matches its own address, not the port alone",
			buf: mkInetDiagRecordEndpoint(2, netip.MustParseAddr("10.1.2.3"), 9088, otherAddr, 1), own: specific, selfInode: 0, netnsInode: 0, expectedRecords: 0},
		{description: "positive: the specific bind's port on another address is counted",
			buf: mkInetDiagRecordEndpoint(2, otherAddr, 9088, otherAddr, 1), own: specific, selfInode: 0, netnsInode: 0, expectedRecords: 1},
		{description: "negative: no filter counts every record",
			buf: slices.Concat(mkInetDiagRecord(9088, 1), mkInetDiagRecord(1, 2)), own: nil, expectedRecords: 2},
		{description: "negative: an empty endpoint set counts every record",
			buf: slices.Concat(mkInetDiagRecord(9088, 1), mkInetDiagRecord(1, 2)), own: newSelfListenerSet(), expectedRecords: 2},
		{description: "boundary: a port byte-swapped (0x8023 vs 9088 = 0x2380) is counted",
			buf: mkInetDiagRecord(0x8023, 0x8023), own: wild, expectedRecords: 1},
		{description: "corner: a record too short to hold the ports is counted, as the decoder keeps it",
			buf: short, own: wild, expectedRecords: 1},
		{description: "corner: a record truncated inside the body is counted, as the decoder keeps it truncated",
			buf: midBody, own: wild, expectedRecords: 1},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if _, got := packetScan(tt.buf, tt.own, tt.selfInode, tt.netnsInode); got != tt.expectedRecords {
				t.Errorf("records = %d, expected %d", got, tt.expectedRecords)
			}
		})
	}
}

// TestDumpTrackerOwnListener: across a dump, own-listener records do not
// use up the record cap, in the packet that crosses it or before.
func TestDumpTrackerOwnListener(t *testing.T) {
	defer SetSelfListenerEndpoints()
	SetSelfListenerEndpoints(wildcard(9088)...)
	own := func(k int) []byte {
		b := make([]byte, 0, k*(xtcpnl.NlMsgHdrSizeCst+xtcpnl.InetDiagMsgSizeCst))
		for range k {
			b = append(b, mkInetDiagRecord(9088, 49152)...)
		}
		return b
	}
	host := func(k int) []byte {
		b := make([]byte, 0, k*(xtcpnl.NlMsgHdrSizeCst+xtcpnl.InetDiagMsgSizeCst))
		for range k {
			b = append(b, mkInetDiagRecord(40000, 443)...)
		}
		return b
	}

	tests := []struct {
		description string
		optIn       bool
		packets     [][]byte
		expectKeep  []int  // assignment.keep per packet
		expectDrop  []bool // assignment.drop per packet
	}{
		{description: "positive: a packet of only own records does not use the budget",
			packets: [][]byte{own(10), host(3)}, expectKeep: []int{0, 0}, expectDrop: []bool{false, false}},
		{description: "positive: own records in the crossing packet leave room for its real ones",
			packets: [][]byte{host(2), slices.Concat(own(5), host(2))}, expectKeep: []int{0, 1}, expectDrop: []bool{false, false}},
		{description: "negative: opted in, own records count and fill the budget",
			optIn: true, packets: [][]byte{own(3), host(1)}, expectKeep: []int{0, 0}, expectDrop: []bool{false, true}},
		{description: "boundary: real records exactly at the cap, then more, drains the next packet",
			packets: [][]byte{slices.Concat(own(2), host(3)), host(1)}, expectKeep: []int{0, 0}, expectDrop: []bool{false, true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newTestDeserializeXTCP(t)
			x.config.ReportOwnListenerSockets = tt.optIn
			x.config.MaxRecordsPerNetns = 3
			x.selfNsInode = 5
			// The tracker caps the daemon's own namespace (netns 5): the
			// server side matches, as the decoder's does for the same
			// namespace.
			tr := x.newNetlinkerDumpTracker(5)
			for i, p := range tt.packets {
				a := tr.assign(p)
				if a.keep != tt.expectKeep[i] || a.drop != tt.expectDrop[i] {
					t.Errorf("packet %d: keep=%d drop=%t, expected keep=%d drop=%t", i, a.keep, a.drop, tt.expectKeep[i], tt.expectDrop[i])
				}
			}
		})
	}
}

// TestDumpTrackerOwnListenerOtherNetns: the tracker of a namespace that is
// not the daemon's own counts a same-port server (the #435 headline —
// unrelated traffic that the port-only filter used to hide), while the
// client-side mirror of a connection to the listener still does not count.
func TestDumpTrackerOwnListenerOtherNetns(t *testing.T) {
	defer SetSelfListenerEndpoints()
	SetSelfListenerEndpoints(wildcard(9088)...)

	x := newTestDeserializeXTCP(t)
	x.selfNsInode = 5
	x.config.MaxRecordsPerNetns = 3
	tr := x.newNetlinkerDumpTracker(9) // capping namespace 9

	// A server on the daemon's port in namespace 9: reported, so it counts.
	if a := tr.assign(mkInetDiagRecord(9088, 1)); a.keep != 0 {
		t.Fatalf("same-port server in another ns: keep=%d, want 0 (counted)", a.keep)
	}
	if got := tr.records; got != 1 {
		t.Fatalf("records = %d, want 1 (the same-port server counts)", got)
	}
	// A client to the daemon's listener in namespace 9: filtered, so it
	// does not count.
	if a := tr.assign(mkInetDiagRecord(40200, 9088)); a.keep != 0 {
		t.Fatalf("client mirror: keep=%d, want 0 (not counted)", a.keep)
	}
	if got := tr.records; got != 1 {
		t.Fatalf("records = %d, want 1 (the client mirror does not count)", got)
	}
}

// TestSetSelfListenerEndpointsConcurrent: the registry is written once at
// startup and read once per record; a decoder racing a (late) writer must
// see either the old or the new set, never a torn map — the atomic
// pointer guarantees it, and -race proves the code doesn't do anything
// cleverer than Load/Store.
func TestSetSelfListenerEndpointsConcurrent(t *testing.T) {
	defer SetSelfListenerEndpoints()
	x := newTestDeserializeXTCP(t)
	x.config.ReportOwnListenerSockets = false

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			SetSelfListenerEndpoints(wildcard(9088, 8889)...)
			SetSelfListenerEndpoints()
		}
	}()
	// Each record is either dropped (the set held 9088) or kept (it was
	// empty): exactly one of the two, every time.
	for i := 0; i < 200; i++ {
		before := ownListenerDropCount(x)
		rec, _, err := runDeserialize(t, x, mkInetDiagRecord(9088, 49152))
		if err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
		dropped := ownListenerDropCount(x) - before
		if rows := rec.EnvelopeRows(); float64(rows)+dropped != 1 {
			t.Fatalf("iteration %d: rows=%d drops=%v, want exactly one of kept or dropped", i, rows, dropped)
		}
	}
	<-done
}

// TestNewSelfListenerSet: registration normalizes a bind the same way
// wireAddr normalizes a record — unmapped, zone dropped — and a wildcard
// is recognized after unmapping.
func TestNewSelfListenerSet(t *testing.T) {
	tests := []struct {
		description       string
		bind              string
		expectedWildcards int
		expectedSpecific  int
	}{
		{"positive: 0.0.0.0 is a wildcard", "0.0.0.0:9088", 1, 0},
		{"positive: :: is a wildcard", "[::]:9088", 1, 0},
		{"corner: ::ffff:0.0.0.0 is a wildcard, not a bind on 0.0.0.0", "[::ffff:0.0.0.0]:9088", 1, 0},
		{"positive: a v4 address is a specific bind", "10.1.2.3:443", 0, 1},
		{"corner: a v4-mapped address is the v4 bind", "[::ffff:10.1.2.3]:443", 0, 1},
		{"corner: a zoned link-local bind drops the zone", "[fe80::1%eth0]:443", 0, 1},
		{"boundary: port 0 still registers", "10.1.2.3:0", 0, 1},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			s := newSelfListenerSet(netip.MustParseAddrPort(tc.bind))
			if got := len(s.wildcardPorts); got != tc.expectedWildcards {
				t.Errorf("wildcard ports = %d, expected %d", got, tc.expectedWildcards)
			}
			if got := len(s.endpoints); got != tc.expectedSpecific {
				t.Errorf("specific endpoints = %d, expected %d", got, tc.expectedSpecific)
			}
			for ep := range s.endpoints {
				if ep.addr.Is4In6() || ep.addr.Zone() != "" {
					t.Errorf("endpoint %v not normalized", ep.addr)
				}
			}
		})
	}
}

// BenchmarkPacketRecordIsOwn is the cap-side predicate per record, under a
// wildcard bind (the common deploy) and specific binds, over a mix of
// matching and non-matching v4/v6 records. It must not allocate.
//
// go test -run '^$' -bench PacketRecordIsOwn -benchmem ./pkg/xtcp/
func BenchmarkPacketRecordIsOwn(b *testing.B) {
	v4 := netip.MustParseAddr("10.1.2.3")
	v6 := netip.MustParseAddr("2001:db8::1")
	other := netip.MustParseAddr("10.9.9.9")
	recs := [][]byte{
		mkInetDiagRecordEndpoint(afInet, v4, 9088, other, 40000),
		mkInetDiagRecordEndpoint(afInet, other, 40000, v4, 443),
		mkInetDiagRecordEndpoint(afInet, other, 52000, other, 80),
		mkInetDiagRecordEndpoint(afInet6, v6, 52000, netip.MustParseAddr("2001:db8::2"), 9443),
	}
	for _, bc := range []struct {
		name string
		eps  []netip.AddrPort
	}{
		{"wildcard", wildcard(9088, 8889, 443)},
		{"specific", []netip.AddrPort{
			netip.AddrPortFrom(v4, 9088), netip.AddrPortFrom(v4, 443), netip.AddrPortFrom(v6, 9443),
		}},
	} {
		b.Run(bc.name, func(b *testing.B) {
			own := newSelfListenerSet(bc.eps...)
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				packetRecordIsOwn(recs[i%len(recs)], own, 0, 1)
			}
		})
	}
}
