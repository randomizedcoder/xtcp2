package xtcp

import (
	"encoding/binary"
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
// exercised with the empty tail.
func mkInetDiagRecord(sport, dport uint16) []byte {
	b := make([]byte, xtcpnl.NlMsgHdrSizeCst+xtcpnl.InetDiagMsgSizeCst)
	binary.LittleEndian.PutUint32(b[0:4], uint32(len(b)))
	binary.LittleEndian.PutUint16(b[4:6], xtcpnl.NlMsgHdrTypeInetDiagCst)
	body := b[xtcpnl.NlMsgHdrSizeCst:]
	body[0] = 2 // AF_INET
	body[1] = 1 // TCP_ESTABLISHED
	binary.BigEndian.PutUint16(body[4:6], sport)
	binary.BigEndian.PutUint16(body[6:8], dport)
	return b
}

func ownListenerDropCount(x *XTCP) float64 {
	return testutil.ToFloat64(x.pC.WithLabelValues("Deserialize", "ownListenerDrop", "count"))
}

// TestDeserializeOwnListenerFilter drives Deserialize with synthetic
// records whose ports are under the test's control, asserting the #342
// self-observation filter: a record whose local OR remote port is one of
// the daemon's own TCP listener ports is dropped before attributes and
// enrichment (never appended to the envelope, never fanned out), counted
// in ownListenerDrop, and does not disturb the records around it.
func TestDeserializeOwnListenerFilter(t *testing.T) {
	defer SetSelfListenerPorts()

	// The port set the "daemon" registered: a metrics listener on 9088 and
	// a gRPC listener on 8889 (the red-team deploy's published pair).
	SetSelfListenerPorts(9088, 8889)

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

// TestDeserializeOwnListenerFilterNoPorts: with no ports registered
// (the daemon bound no TCP listener — the default Unix-socket shape), the
// filter is a no-op: every record flows.
func TestDeserializeOwnListenerFilterNoPorts(t *testing.T) {
	defer SetSelfListenerPorts()
	SetSelfListenerPorts()

	x := newTestDeserializeXTCP(t)
	rec, _, err := runDeserialize(t, x, mkInetDiagRecord(9088, 9088))
	if err != nil {
		t.Fatalf("Deserialize: %v", err)
	}
	if rows := rec.EnvelopeRows(); rows != 1 {
		t.Fatalf("envelope rows = %d, want 1 (no ports registered: nothing to match)", rows)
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
	defer SetSelfListenerPorts()
	SetSelfListenerPorts(9088)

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
	defer SetSelfListenerPorts()
	SetSelfListenerPorts(9088)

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
// own-listener records toward -maxRecordsPerNetns, reading the ports as the
// decoder does.
func TestPacketScanOwnListener(t *testing.T) {
	ports := map[uint32]struct{}{9088: {}}
	short := mkInetDiagRecord(9088, 9088)[:xtcpnl.NlMsgHdrSizeCst+4] // header + 4 body bytes: no ports
	binary.LittleEndian.PutUint32(short[0:4], uint32(len(short)))

	tests := []struct {
		description     string
		buf             []byte
		own             *map[uint32]struct{}
		expectedRecords int
	}{
		{description: "positive: sport or dport on an own port is not counted",
			buf: slices.Concat(mkInetDiagRecord(9088, 1), mkInetDiagRecord(1, 9088), mkInetDiagRecord(1, 2)), own: &ports, expectedRecords: 1},
		{description: "negative: no filter counts every record",
			buf: slices.Concat(mkInetDiagRecord(9088, 1), mkInetDiagRecord(1, 2)), own: nil, expectedRecords: 2},
		{description: "negative: an empty port set counts every record",
			buf: slices.Concat(mkInetDiagRecord(9088, 1), mkInetDiagRecord(1, 2)), own: &map[uint32]struct{}{}, expectedRecords: 2},
		{description: "boundary: a port byte-swapped (0x8023 vs 9088 = 0x2380) is counted",
			buf: mkInetDiagRecord(0x8023, 0x8023), own: &ports, expectedRecords: 1},
		{description: "corner: a record too short to hold the ports is counted, as the decoder keeps it",
			buf: short, own: &ports, expectedRecords: 1},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if _, got := packetScan(tt.buf, tt.own); got != tt.expectedRecords {
				t.Errorf("records = %d, expected %d", got, tt.expectedRecords)
			}
		})
	}
}

// TestDumpTrackerOwnListener: across a dump, own-listener records do not
// use up the record cap, in the packet that crosses it or before.
func TestDumpTrackerOwnListener(t *testing.T) {
	defer SetSelfListenerPorts()
	SetSelfListenerPorts(9088)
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
			tr := x.newNetlinkerDumpTracker()
			for i, p := range tt.packets {
				a := tr.assign(p)
				if a.keep != tt.expectKeep[i] || a.drop != tt.expectDrop[i] {
					t.Errorf("packet %d: keep=%d drop=%t, expected keep=%d drop=%t", i, a.keep, a.drop, tt.expectKeep[i], tt.expectDrop[i])
				}
			}
		})
	}
}

// TestSetSelfListenerPortsConcurrent: the registry is written once at
// startup and read once per record; a decoder racing a (late) writer must
// see either the old or the new set, never a torn map — the atomic
// pointer guarantees it, and -race proves the code doesn't do anything
// cleverer than Load/Store.
func TestSetSelfListenerPortsConcurrent(t *testing.T) {
	defer SetSelfListenerPorts()
	x := newTestDeserializeXTCP(t)
	x.config.ReportOwnListenerSockets = false

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 200; i++ {
			SetSelfListenerPorts(9088, 8889)
			SetSelfListenerPorts()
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
