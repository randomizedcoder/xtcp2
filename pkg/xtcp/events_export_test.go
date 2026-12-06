package xtcp

// The events export producer (pkg/xtcp/events_export.go): the flush
// triggers (rows cap, bytes cap, the interval, shutdown), the ProtobufList
// wire each flush writes, the header-carrying handler's glue (the
// netns/nsid provenance and the header fields reaching the row), and the
// namespace-wait dispatch. The conversion itself is round-trip tested over
// every committed event pcap in events_export_convert_test.go (V404);
// these pin the producer around it.

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_netlink_events"
	"github.com/randomizedcoder/xtcp2/pkg/recordfmt"
	"github.com/randomizedcoder/xtcp2/pkg/rtnlmon"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// newTestExporter builds the smallest eventsExport that flushes: a temp
// file sink, tiny thresholds, and the seams captured so a test can fire the
// interval itself. The XTCP is only counters + debugLevel.
func newTestExporter(t *testing.T) (*eventsExport, *eventsSeams) {
	t.Helper()
	x := &XTCP{
		pC:         prometheus.NewCounterVec(prometheus.CounterOpts{Name: "test"}, []string{"component", "variable", "reason"}),
		debugLevel: 0,
	}
	f := filepath.Join(t.TempDir(), "events.bin")
	sink, err := os.OpenFile(f, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sink.Close() })
	ex := &eventsExport{
		x:              x,
		f:              sink,
		env:            &xtcp_netlink_events.Envelope{},
		interval:       time.Hour, // the timer never fires on its own here
		thresholdRows:  2,
		thresholdBytes: 1 << 30, // effectively off; rows cap rules
	}
	seams := &eventsSeams{ex: ex}
	return ex, seams
}

// eventsSeams swaps the exporter's seams and tracks what was scheduled.
type eventsSeams struct {
	ex      *eventsExport
	mu      sync.Mutex
	timers  []func()
	waiting bool
}

func (s *eventsSeams) install() {
	s.ex.afterFunc = func(_ time.Duration, f func()) {
		s.mu.Lock()
		s.timers = append(s.timers, f)
		s.mu.Unlock()
	}
	s.ex.wait = func(ctx context.Context, _ time.Duration) bool {
		s.mu.Lock()
		s.waiting = true
		s.mu.Unlock()
		<-ctx.Done()
		return false
	}
}

// fire runs the oldest scheduled timer callback.
func (s *eventsSeams) fire() {
	s.mu.Lock()
	f := s.timers[0]
	s.timers = s.timers[1:]
	s.mu.Unlock()
	f()
}

func (s *eventsSeams) scheduled() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.timers)
}

// readBack walks the sink with recordfmt's delimited reader and
// unmarshals each envelope.
func readBack(t *testing.T, ex *eventsExport) []*xtcp_netlink_events.Envelope {
	t.Helper()
	bs, err := os.ReadFile(ex.f.Name())
	if err != nil {
		t.Fatal(err)
	}
	var out []*xtcp_netlink_events.Envelope
	for len(bs) > 0 {
		msg, rest, err := recordfmt.NextDelimited(bs)
		if err != nil {
			t.Fatalf("readBack: %v (after %d envelopes)", err, len(out))
		}
		e := &xtcp_netlink_events.Envelope{}
		if err := e.UnmarshalVT(msg); err != nil {
			t.Fatalf("UnmarshalVT: %v", err)
		}
		out = append(out, e)
		bs = rest
	}
	return out
}

// aRow builds one minimal converted row — the producer's tests care about
// the flush accounting, not the family payloads (V404's tests cover those).
func aRow(seq uint32) *xtcp_netlink_events.NetlinkEvent {
	return &xtcp_netlink_events.NetlinkEvent{
		SchemaVersion: XtcpNetlinkEventsSchemaVersion,
		NlmsgSeq:      seq,
		Netns:         "test",
		NetnsInode:    42,
		Action:        xtcp_netlink_events.NetlinkEvent_EVENT_ACTION_ADD,
		Payload:       &xtcp_netlink_events.NetlinkEvent_Link{Link: &xtcp_netlink_events.LinkEvent{}},
	}
}

func TestEventsExportFlushRowsCap(t *testing.T) {
	ex, seams := newTestExporter(t)
	seams.install()
	ex.append(aRow(1))
	if got := len(ex.env.Row); got != 1 {
		t.Fatalf("first append buffered, rows = %d, want 1", got)
	}
	ex.append(aRow(2)) // hits thresholdRows=2 → flush
	if got := len(ex.env.Row); got != 0 {
		t.Fatalf("rows cap did not drain the envelope: %d rows", got)
	}
	envs := readBack(t, ex)
	if len(envs) != 1 {
		t.Fatalf("sink holds %d envelopes, want 1", len(envs))
	}
	if len(envs[0].Row) != 2 {
		t.Fatalf("first envelope holds %d rows, want 2", len(envs[0].Row))
	}
	if envs[0].Row[0].NlmsgSeq != 1 || envs[0].Row[1].NlmsgSeq != 2 {
		t.Fatalf("row order not preserved: seqs %d, %d", envs[0].Row[0].NlmsgSeq, envs[0].Row[1].NlmsgSeq)
	}
	if seams.scheduled() != 1 {
		t.Fatalf("flush armed %d timers, want exactly 1 (the epoch chain)", seams.scheduled())
	}
}

func TestEventsExportFlushBytesCap(t *testing.T) {
	ex, seams := newTestExporter(t)
	seams.install()
	ex.thresholdRows = 1 << 30 // off; bytes cap rules
	row := aRow(1)
	ex.bytes = ex.thresholdBytes // the cap is on bytes ALREADY buffered…
	// …and append adds the row then checks: the row lands, the envelope drains.
	ex.append(row)
	envs := readBack(t, ex)
	if len(envs) != 1 || len(envs[0].Row) != 1 {
		t.Fatalf("bytes cap: sink holds %d envelopes / %d rows", len(envs), len(envs[0].Row))
	}
	if ex.bytes != 0 {
		t.Fatalf("bytes counter not reset: %d", ex.bytes)
	}
}

func TestEventsExportFlushInterval(t *testing.T) {
	ex, seams := newTestExporter(t)
	seams.install()
	ex.append(aRow(1)) // buffered, no cap hit
	if envs := readBack(t, ex); len(envs) != 0 {
		t.Fatalf("interval: sink written before the timer fired")
	}
	if seams.scheduled() != 0 {
		t.Fatalf("no flush yet — no timer should be armed by append")
	}
	// The startup arm: the first timer comes from the first flush only
	// (the producer arms in flushLocked); simulate the daemon's lifecycle
	// by arming once, then firing.
	ex.mu.Lock()
	ex.arm()
	ex.mu.Unlock()
	seams.fire()
	envs := readBack(t, ex)
	if len(envs) != 1 || len(envs[0].Row) != 1 {
		t.Fatalf("interval flush: sink holds %d envelopes, want 1 with the buffered row", len(envs))
	}
	// The empty second interval: the chain re-arms, an empty flush writes
	// nothing but keeps the chain alive.
	seams.fire()
	if envs := readBack(t, ex); len(envs) != 1 {
		t.Fatalf("empty interval flush wrote bytes: %d envelopes", len(envs))
	}
	if seams.scheduled() != 1 {
		t.Fatalf("the epoch chain lost its timer: %d scheduled", seams.scheduled())
	}
}

func TestEventsExportStaleTimerNoOp(t *testing.T) {
	ex, seams := newTestExporter(t)
	seams.install()
	ex.mu.Lock()
	ex.arm()
	ex.mu.Unlock()
	// A cap flush happens between the arm and the fire: its own arm makes
	// the pending timer stale.
	ex.append(aRow(1))
	ex.append(aRow(2)) // rows cap flush → re-arm (epoch moves)
	seams.fire()       // the STALE timer: must no-op without stacking
	if got := seams.scheduled(); got != 1 {
		t.Fatalf("stale timer stacked a second one: %d scheduled, want 1", got)
	}
	envs := readBack(t, ex)
	if len(envs) != 1 || len(envs[0].Row) != 2 {
		t.Fatalf("stale fire split the envelope: %d envelopes", len(envs))
	}
}

func TestEventsExportShutdownFlush(t *testing.T) {
	ex, seams := newTestExporter(t)
	seams.install()
	ex.append(aRow(1)) // buffered, under every cap
	closeEventsExport := func() { ex.flush("shutdown") }
	closeEventsExport()
	envs := readBack(t, ex)
	if len(envs) != 1 || len(envs[0].Row) != 1 {
		t.Fatalf("shutdown flush lost the buffered row: %d envelopes", len(envs))
	}
}

func TestEventsExportHandler(t *testing.T) {
	ex, seams := newTestExporter(t)
	seams.install()
	x := ex.x
	x.eventsExport = ex
	// The nsid snapshot the handler reads at event time.
	m := map[uint64]int32{42: 7}
	x.nsidByInode.Store(&m)
	h := &eventsExportHandler{x: x, inode: 42, label: "netns:[42]", now: func() time.Time {
		return time.Unix(1700000000, 0)
	}}

	// The startup snapshot is resync state, not events.
	if err := h.Snapshot(rtnlmon.Snapshot{}, rtnlmon.ReasonStart); err != nil {
		t.Fatalf("Snapshot(start): %v", err)
	}
	if envs := readBack(t, ex); len(envs) != 0 {
		t.Fatalf("startup snapshot wrote rows: %d envelopes", len(envs))
	}

	// A notification: the header reaches the row, the nsid resolves.
	hdr := xtcpnl.NlMsgHdr{Type: 16, Flags: 8, Seq: 0x6b03d2bc, Pid: 725}
	if err := h.EventHdr(hdr, xtcpnl.LinkEvent{Action: xtcpnl.EventActionAdd, Link: xtcpnl.LinkInfo{Index: 3}}); err != nil {
		t.Fatalf("EventHdr: %v", err)
	}
	if got := len(ex.env.Row); got != 1 {
		t.Fatalf("EventHdr buffered %d rows, want 1", got)
	}
	row := ex.env.Row[0]
	if row.NlmsgType != 16 || row.NlmsgFlags != 8 || row.NlmsgSeq != 0x6b03d2bc || row.NlmsgPid != 725 {
		t.Fatalf("header fields did not reach the row: %+v", row)
	}
	if row.Netns != "netns:[42]" || row.NetnsInode != 42 || row.Nsid != 7 || !row.NsidAssigned {
		t.Fatalf("provenance wrong: netns=%q inode=%d nsid=%d assigned=%t", row.Netns, row.NetnsInode, row.Nsid, row.NsidAssigned)
	}
	if row.TimestampNs != 1700000000*1e9 {
		t.Fatalf("timestamp = %d", row.TimestampNs)
	}

	// A conversion failure counts and drops, never ends the run.
	if err := h.EventHdr(hdr, "not an event"); err != nil {
		t.Fatalf("EventHdr(unsupported): %v", err)
	}
	if got := len(ex.env.Row); got != 1 {
		t.Fatalf("unsupported payload appended a row: %d", got)
	}

	// The plain Event is the documented unreachable branch.
	if err := h.Event("anything"); err == nil {
		t.Fatal("Event (not EventHdr) must fail loudly, not silently")
	}
}

// TestEventsExportIntervalFromConstruction pins the load-bearing fix the
// EXD-T03 gate caught (the interface-naming run that exported nothing on a
// quiet boot): the interval chain is armed at CONSTRUCTION, not at the
// first flush — flushLocked arms the next timer, so an exporter whose
// namespaces produce no events would otherwise never arm one, and the 1s
// bound would be dead from the start. The observable: the flush counter
// ticks on the empty cadence, with no events at all.
func TestEventsExportIntervalFromConstruction(t *testing.T) {
	f := filepath.Join(t.TempDir(), "events.bin")
	x := &XTCP{
		pC: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "test"}, []string{"function", "variable", "type"}),
		config: &xtcp_config.XtcpConfig{
			EventsEnable:          true,
			EventsDest:            "file:" + f,
			EventsFlushIntervalMs: 50,
		},
	}
	ex, err := newEventsExport(x)
	if err != nil {
		t.Fatalf("newEventsExport: %v", err)
	}
	defer func() { _ = ex.f.Close() }()
	// No events, no caps: with the timer never armed this exporter would
	// stay silent forever. The construction arm must have the cadence
	// running within a few intervals.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if testutil.ToFloat64(x.pC.WithLabelValues("eventsExport", "flush", "interval")) >= 2 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the interval never fired without a first flush: 0 intervals after 2s")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEventsNetnsLabel(t *testing.T) {
	for _, row := range []struct {
		description string
		name        string
		inode       uint64
		expected    string
	}{
		{description: "positive: the discovered name", name: "pod-abc", inode: 42, expected: "pod-abc"},
		{description: "positive: the record path's synthetic form", name: "", inode: 42, expected: "netns:[42]"},
		{description: "boundary: inode 0", name: "", inode: 0, expected: "netns:[0]"},
	} {
		t.Run(row.description, func(t *testing.T) {
			if got := eventsNetnsLabel(row.name, row.inode); got != row.expected {
				t.Fatalf("eventsNetnsLabel(%q, %d) = %q, want %q", row.name, row.inode, got, row.expected)
			}
		})
	}
}

// dispatchLocality implements localityEnricher for the dispatch test (the
// enrich_seam_test.go fakeLocality is a fixed-table resolver whose Listen
// records nothing): Listen reports that it ran on the wait thread.
type dispatchLocality struct {
	listened chan struct{}
}

func newDispatchLocality() *dispatchLocality {
	return &dispatchLocality{listened: make(chan struct{})}
}

func (f *dispatchLocality) Refresh(map[uint64]nsIdentity) {}
func (f *dispatchLocality) Resolve(uint64, netip.Addr, uint32) (localityResult, bool) {
	return localityResult{}, false
}
func (f *dispatchLocality) Active() bool { return true }
func (f *dispatchLocality) Listen(context.Context, uint64) {
	close(f.listened)
}

// TestEventsExportWaitDispatch pins netNamespaceInstance's wait: the thread
// hosts exactly one listener, and which one is a pure function of the two
// config bits.
func TestEventsExportWaitDispatch(t *testing.T) {
	name := "pod-abc"
	for _, row := range []struct {
		description string
		events      bool
		locality    bool
		// which listener the wait thread runs
		threadEvents   bool
		threadLocality bool
	}{
		{
			description: "positive: events off — today's path (the fold or the wait)",
		},
		{
			description:  "positive: events on, locality off (the default composition) — the export takes the thread",
			events:       true,
			threadEvents: true,
		},
		{
			description:    "positive: both on — the fold keeps the thread, the export moves to its own",
			events:         true,
			locality:       true,
			threadLocality: true,
		},
	} {
		t.Run(row.description, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ex, seams := newTestExporter(t)
			seams.install()
			x := ex.x
			x.eventsExport = ex
			x.config = &xtcp_config.XtcpConfig{
				EventsEnable:         row.events,
				LocalityEventsEnable: row.locality,
			}
			var loc *dispatchLocality
			if row.locality {
				loc = newDispatchLocality()
				x.locality = loc
			}
			if row.events {
				// The wait thread calls the run seam; return the ctx error
				// so the listener loop ends without the backoff.
				ex.run = func(ctx context.Context, _ rtnlmon.Options, _ rtnlmon.Handler) error {
					return ctx.Err()
				}
			}
			go x.listenNamespace(ctx, 42, &name, -1)
			deadline := time.After(5 * time.Second)
			for {
				select {
				case <-deadline:
					t.Fatal("listenNamespace never settled")
				default:
				}
				seams.mu.Lock()
				done := seams.waiting
				seams.mu.Unlock()
				if loc != nil {
					select {
					case <-loc.listened:
						if row.threadLocality {
							return // the fold holds the thread, as composed
						}
					default:
					}
				}
				if done && row.threadEvents {
					return // the export holds the thread (its backoff wait)
				}
				if !row.events && !row.locality {
					// the plain wait: ctx done, no listener at all — give the
					// goroutine a moment, then cancel and call it settled.
					cancel()
					time.Sleep(10 * time.Millisecond)
					return
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}
