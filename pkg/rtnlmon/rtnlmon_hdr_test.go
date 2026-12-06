package rtnlmon

// The HandlerHdr dispatch: Run hands a header-carrying consumer the
// notification's own nlmsghdr — the type, flags, sequence and pid the
// kernel sent — instead of the plain Event. The header fields are the ones
// the events export (pkg/xtcp/events_export.go) wraps; this pins that they
// survive the interface, byte for byte, and that the rule groups are valid
// but contribute no snapshot dump.

import (
	"context"
	"encoding/binary"
	"errors"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// hdrRecorder records each EventHdr call: the header and the event, plus a
// flag proving Event itself never ran.
type hdrRecorder struct {
	log   *[]string
	hdrs  []xtcpnl.NlMsgHdr
	sawEv bool
}

func (r *hdrRecorder) Snapshot(_ Snapshot, reason Reason) error {
	*r.log = append(*r.log, "snapshot "+reason.String())
	return nil
}

func (r *hdrRecorder) Event(ev any) error {
	r.sawEv = true
	*r.log = append(*r.log, "event "+describe(ev))
	return nil
}

func (r *hdrRecorder) EventHdr(hdr xtcpnl.NlMsgHdr, ev any) error {
	r.hdrs = append(r.hdrs, hdr)
	*r.log = append(*r.log, "eventhdr "+describe(ev))
	return nil
}

// retag rewrites d's nlmsghdr flags, seq and pid in place: distinctive
// values the test can demand back, proving the handler saw the kernel's
// header and not a zero-valued struct.
func retag(t *testing.T, d []byte, flags uint16, seq, pid uint32) {
	t.Helper()
	if len(d) < xtcpnl.NlMsgHdrSizeCst {
		t.Fatalf("datagram %d bytes < header %d", len(d), xtcpnl.NlMsgHdrSizeCst)
	}
	binary.LittleEndian.PutUint16(d[6:8], flags)
	binary.LittleEndian.PutUint32(d[8:12], seq)
	binary.LittleEndian.PutUint32(d[12:16], pid)
}

func TestRunHandlerHdr(t *testing.T) {
	link := datagrams(t, tdLink)
	// NLM_F_ECHO (0x0008): distinctive yet still a notification —
	// WalkNotifications drops REQUEST|MULTI-flagged messages, so those bits
	// must stay clear (IsRtnetlinkNotification's documented trap).
	retag(t, link[0], unix.NLM_F_ECHO, 0x6b03d2bc, 725)
	retag(t, link[1], 0, 42, 1)

	for _, row := range []struct {
		description string
		hdr         bool
		expected    []string
	}{
		{
			description: "positive: HandlerHdr dispatches through EventHdr with the header",
			hdr:         true,
			expected:    []string{"snapshot start", "eventhdr link add 3", "eventhdr link add 3"},
		},
		{
			description: "positive: a plain Handler still dispatches through Event",
			expected:    []string{"snapshot start", "event link add 3", "event link add 3"},
		},
	} {
		t.Run(row.description, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			var log []string
			var h Handler
			var hr *hdrRecorder
			if row.hdr {
				hr = &hdrRecorder{log: &log}
				h = hr
			} else {
				h = recorder{log: &log}
			}
			conn := &fakeConn{items: items([][]byte{link[0], link[1]}, false), log: &log, cancel: cancel, t: t}
			dump := func(context.Context) (Snapshot, error) { return Snapshot{}, nil }
			err := run(ctx, conn, dump, defaultConfig(), h)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("run: %v", err)
			}
			if len(log) != len(row.expected) {
				t.Fatalf("log = %v, want %v", log, row.expected)
			}
			for i := range log {
				if log[i] != row.expected[i] {
					t.Fatalf("log[%d] = %q, want %q (log %v)", i, log[i], row.expected[i], log)
				}
			}
			if hr != nil {
				if hr.sawEv {
					t.Error("Event ran for a HandlerHdr consumer — run must dispatch through EventHdr")
				}
				wantHdrs := []struct {
					flags    uint16
					seq, pid uint32
				}{
					{unix.NLM_F_ECHO, 0x6b03d2bc, 725}, {0, 42, 1},
				}
				if len(hr.hdrs) != len(wantHdrs) {
					t.Fatalf("captured %d headers, want %d", len(hr.hdrs), len(wantHdrs))
				}
				for i, w := range wantHdrs {
					g := hr.hdrs[i]
					if g.Flags != w.flags || g.Seq != w.seq || g.Pid != w.pid {
						t.Errorf("hdr[%d] = flags %#x seq %d pid %d, want %#x %d %d", i, g.Flags, g.Seq, g.Pid, w.flags, w.seq, w.pid)
					}
					if g.Type != unix.RTM_NEWLINK && g.Type != unix.RTM_DELLINK {
						t.Errorf("hdr[%d] type = %d, want RTM_NEWLINK/DELLINK", i, g.Type)
					}
				}
			}
		})
	}
}

func TestPlanDumpsRuleGroups(t *testing.T) {
	for _, row := range []struct {
		description string
		groups      []Group
		expected    [][]byte
	}{
		{
			description: "positive: the rule groups are valid and contribute no dump",
			groups:      []Group{GroupLink, GroupIPv4Rule, GroupIPv6Rule},
			expected:    [][]byte{xtcpnl.BuildDumpLinkRequest(1)},
		},
		{
			description: "positive: rules alone plan nothing — a live-only consumer",
			groups:      []Group{GroupIPv4Rule, GroupIPv6Rule},
			expected:    nil,
		},
	} {
		t.Run(row.description, func(t *testing.T) {
			plan, err := planDumps(row.groups)
			if err != nil {
				t.Fatalf("planDumps: %v", err)
			}
			if len(plan) != len(row.expected) {
				t.Fatalf("plan has %d dumps, want %d", len(plan), len(row.expected))
			}
		})
	}
}
