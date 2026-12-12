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
		{"the listener itself (LISTEN row): sport matches", 9088, 44312, false, true},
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
	for i := 0; i < 200; i++ {
		buf := mkInetDiagRecord(9088, 49152)
		if _, _, err := runDeserialize(t, x, buf); err != nil {
			t.Fatalf("Deserialize: %v", err)
		}
	}
	<-done
}
