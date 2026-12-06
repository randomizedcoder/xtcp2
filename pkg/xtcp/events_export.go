package xtcp

// The -eventsEnable producer (docs/netlink/events-export.md, Tier EXD): one
// rtnlmon listener per monitored namespace converts each rtnetlink
// notification (link, address, route, neigh, rule) to a
// gen/go/xtcp_netlink_events NetlinkEvent row and appends it to an envelope,
// which flushes to the events destination on EXM's caps — rows, bytes, the
// interval, and shutdown. The constants are events_export_policy.go's,
// measured from the committed event corpora; the config knobs
// (events_flush_*; 0 = the constant) let an operator tighten them.
//
// Off by default, and the record path is untouched: this file owns its own
// destination (a file at v1), because the destinations' factories are
// single-dest — every one reads the record's -dest at build — so a second
// instance for -eventsDest cannot resolve through the registry. The
// factory generalization is the ClickHouse tier's measured need.

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_netlink_events"
	"github.com/randomizedcoder/xtcp2/pkg/misc"
	"github.com/randomizedcoder/xtcp2/pkg/recordfmt"
	"github.com/randomizedcoder/xtcp2/pkg/rtnlmon"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// eventsRcvBufCst sizes each listener's receive buffer, the locality
// listener's 1 MiB choice (enrich_locality_listen.go): an overrun is a
// drain-plus-resync in rtnlmon, but each one is a full dump.
const eventsRcvBufCst = 1 << 20

// eventsExportGroups are all eight rtnlmon groups: the parser's five event
// families (link, addr, route, neigh, rule). The rule groups contribute no
// dump to the startup snapshot — nothing folds rules — and this consumer
// no-ops the snapshot anyway.
var eventsExportGroups = []rtnlmon.Group{
	rtnlmon.GroupLink,
	rtnlmon.GroupIPv4Addr, rtnlmon.GroupIPv6Addr,
	rtnlmon.GroupIPv4Route, rtnlmon.GroupIPv6Route,
	rtnlmon.GroupNeigh,
	rtnlmon.GroupIPv4Rule, rtnlmon.GroupIPv6Rule,
}

// eventsExport is the shared exporter: every namespace's listener appends
// here, and one flush writes the whole envelope. Not per-namespace because
// EXM measured the kernel sends one notification per datagram — the flush
// policy is the batching, and low volume across namespaces shares it.
type eventsExport struct {
	x *XTCP
	// f is the events destination file (-eventsDest file:/path). The sink is
	// owned here at v1; see the file comment for why it is not a registry
	// Destination.
	f *os.File

	// mu guards env, bytes and epoch: appends (each namespace listener), the
	// interval timer's callback and the caps check all serialize here.
	mu    sync.Mutex
	env   *xtcp_netlink_events.Envelope
	bytes int

	// interval / thresholdRows / thresholdBytes are the flush triggers, the
	// config's events_flush_* knobs with 0 = the EXM constants.
	interval       time.Duration
	thresholdRows  int
	thresholdBytes int

	// epoch guards the one-shot timer chain: each flush schedules the next
	// interval flush; a stale callback (a timer that fired while a cap flush
	// held the mutex) must not schedule again, or a second timer stacks
	// behind the live one and doubles the cadence forever after.
	epoch uint64

	// seams: nil means the real thing (the locality listener's pattern).
	// run is rtnlmon.Run; afterFunc schedules like time.AfterFunc; wait
	// sleeps d returning false if ctx ended first.
	run       func(ctx context.Context, opts rtnlmon.Options, h rtnlmon.Handler) error
	afterFunc func(d time.Duration, f func())
	wait      func(ctx context.Context, d time.Duration) bool

	live atomic.Int64
}

// eventsNetnsLabel is the label the export stamps per row: the discovered
// name, else the record path's synthetic form (nsdiscover.Resolver.Name's
// fallback, pkg/nsdiscover/resolve.go:93).
func eventsNetnsLabel(name string, inode uint64) string {
	if name != "" {
		return name
	}
	return "netns:[" + strconv.FormatUint(inode, 10) + "]"
}

// newEventsExport opens the sink and resolves the flush knobs.
func newEventsExport(x *XTCP) (*eventsExport, error) {
	dest := x.config.GetEventsDest()
	path, ok := strings.CutPrefix(dest, "file:")
	if !ok {
		return nil, fmt.Errorf("xtcp: -eventsDest %q: v1 supports file: destinations (the registry's factories are single-dest; see docs/netlink/events-export.md EXD-T02)", dest)
	}
	if path == "" {
		return nil, fmt.Errorf("xtcp: -eventsDest: empty path (use -eventsDest file:/path/to/file)")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("xtcp: -eventsDest OpenFile(%q): %w", path, err)
	}
	interval := time.Duration(x.config.GetEventsFlushIntervalMs()) * time.Millisecond
	if interval <= 0 {
		interval = EventsFlushIntervalCst
	}
	rows := int(x.config.GetEventsFlushThresholdRows())
	if rows <= 0 {
		rows = EventsFlushThresholdRowsCst
	}
	bytes := int(x.config.GetEventsFlushThresholdBytes())
	if bytes <= 0 {
		bytes = EventsFlushThresholdBytesCst
	}
	ex := &eventsExport{
		x:              x,
		f:              f,
		env:            &xtcp_netlink_events.Envelope{},
		interval:       interval,
		thresholdRows:  rows,
		thresholdBytes: bytes,
	}
	// The interval chain starts HERE, not at the first flush: the timer is
	// armed inside flushLocked, so an exporter whose namespace never
	// produces events (quiet, or the caps never reached) would never arm
	// one - the 1s bound would be dead from the start. Arming at
	// construction makes "a lone event waits at most the interval" true for
	// the very first event, and the empty cadence is visible in the
	// flush counter from the first second.
	ex.arm()
	return ex, nil
}

// initEventsExport constructs the exporter when events_enable is set; a bad
// -eventsDest is a startup error, not a silent no-op — the operator asked
// for the export.
func (x *XTCP) initEventsExport() {
	if x.debugLevel > 10 {
		log.Printf("eventsExport: init: enable=%t dest=%q", x.config.GetEventsEnable(), x.config.GetEventsDest())
	}
	if !x.config.GetEventsEnable() {
		return
	}
	ex, err := newEventsExport(x)
	if err != nil {
		x.fatalf("startup events export: %v", err)
		return
	}
	x.eventsExport = ex
}

// eventsExportOn reports whether namespaces get an events listener.
func (x *XTCP) eventsExportOn() bool { return x.eventsExport != nil }

// closeEventsExport is Run's terminal step: the final flush (rows buffered
// under the interval) then the sink close. Listeners are already down — Run
// waits on the workers, and the per-namespace listeners end with their
// namespace ctx, a child of Run's ctx.
func (x *XTCP) closeEventsExport() {
	if x.eventsExport == nil {
		return
	}
	x.eventsExport.flush("shutdown")
	if err := x.eventsExport.f.Close(); err != nil {
		x.pC.WithLabelValues("eventsExport", "close", "error").Inc()
	}
}

// arm schedules the next interval flush. Caller holds ex.mu.
func (ex *eventsExport) arm() {
	ex.epoch++
	ep := ex.epoch
	f := ex.afterFunc
	if f == nil {
		f = func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }
	}
	f(ex.interval, func() { ex.onTimer(ep) })
}

// onTimer is the interval trigger; a stale epoch no-ops (see epoch's field
// comment).
func (ex *eventsExport) onTimer(ep uint64) {
	ex.mu.Lock()
	defer ex.mu.Unlock()
	if ep != ex.epoch {
		return
	}
	ex.flushLocked("interval")
}

// append adds one converted row and flushes on the caps.
func (ex *eventsExport) append(row *xtcp_netlink_events.NetlinkEvent) {
	ex.mu.Lock()
	defer ex.mu.Unlock()
	ex.env.Row = append(ex.env.Row, row)
	ex.bytes += row.SizeVT()
	if len(ex.env.Row) >= ex.thresholdRows {
		ex.flushLocked("rows_cap")
		return
	}
	if ex.bytes >= ex.thresholdBytes {
		ex.flushLocked("bytes_cap")
	}
}

// flush is the external entry (shutdown, the timer's onTimer through
// flushLocked): take the lock, drain the envelope, write it delimited, and
// schedule the next interval flush. An empty envelope is a no-op that still
// re-arms — the interval is since the last flush, empty or not.
func (ex *eventsExport) flush(reason string) {
	ex.mu.Lock()
	defer ex.mu.Unlock()
	ex.flushLocked(reason)
}

// flushLocked is flush with the lock held. The write goes to the sink
// verbatim; the framing is the ProtobufList wire (recordfmt.AppendDelimited
// — varint(size) || Envelope bytes), the record path's own envelope form.
func (ex *eventsExport) flushLocked(reason string) {
	defer ex.arm()
	x := ex.x
	// The flush counter fires on every trigger, an empty envelope included:
	// the interval is EXM's "a lone event waits at most 1s" bound, and the
	// count on the empty cadence is the proof the timer chain lives (the
	// record path's own flushEnvelope counter tracks its triggers the same
	// way). The rows counter is the data.
	x.pC.WithLabelValues("eventsExport", "flush", reason).Inc()
	if len(ex.env.Row) == 0 {
		return
	}
	buf, err := recordfmt.AppendDelimited(nil, ex.env)
	if err == nil {
		_, err = ex.f.Write(buf)
	}
	x.pC.WithLabelValues("eventsExport", "rows", "count").Add(float64(len(ex.env.Row)))
	if err != nil {
		x.pC.WithLabelValues("eventsExport", "flush", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("eventsExport flush reason=%s err:%v rows:%d", reason, err, len(ex.env.Row))
		}
	}
	ex.env.Row = ex.env.Row[:0]
	ex.bytes = 0
}

// eventsExportHandler is one namespace's consumer: each event becomes a
// NetlinkEvent row. It implements rtnlmon.HandlerHdr — the header-carrying
// variant — because the wrapper's nlmsg_seq/nlmsg_pid (the originating
// process's echo; the §13 note's own trap) would vanish at the plain
// Handler interface.
type eventsExportHandler struct {
	x     *XTCP
	inode uint64
	label string
	// now is the row timestamp source; nil means time.Now.
	now func() time.Time
}

// Snapshot no-ops: Run's snapshot (startup, overrun, truncated, periodic) is
// resync state, not events — the export must not emit a namespace's whole
// table at startup. The non-startup reasons still count: an overrun means
// the kernel dropped notifications to this socket, and the drop is visible
// here, not silent.
func (h *eventsExportHandler) Snapshot(_ rtnlmon.Snapshot, reason rtnlmon.Reason) error {
	if reason != rtnlmon.ReasonStart {
		h.x.pC.WithLabelValues("eventsExport", "resync", string(reason)).Inc()
	}
	return nil
}

// Event is unreachable (HandlerHdr consumers dispatch through EventHdr); it
// exists only to satisfy Handler.
func (h *eventsExportHandler) Event(ev any) error {
	return fmt.Errorf("xtcp: eventsExportHandler: Event(%T) called — run dispatched a HandlerHdr consumer through Event", ev)
}

// EventHdr converts one notification and appends it. A conversion failure
// counts and drops the row rather than ending Run: an unsupported payload
// is a bug, and one bad message must not restart the listener (rtnlmon
// treats a Handler error as fatal to the run).
func (h *eventsExportHandler) EventHdr(hdr xtcpnl.NlMsgHdr, ev any) error {
	nsid, assigned := uint64(0), false
	if m := h.x.nsidByInode.Load(); m != nil {
		if id, ok := (*m)[h.inode]; ok {
			nsid, assigned = uint64(id), true
		}
	}
	now := time.Now
	if h.now != nil {
		now = h.now
	}
	row, err := ConvertNetlinkEvent(hdr, ev, now().UnixNano(), h.label, h.inode, nsid, assigned)
	if err != nil {
		h.x.pC.WithLabelValues("eventsExport", "convert", "error").Inc()
		return nil
	}
	h.x.eventsExport.append(row)
	return nil
}

// listenEventsExport keeps one rtnlmon.Run alive until ctx ends, on the
// caller's OS thread — which must already be in the namespace (rtnlmon
// opens its sockets, the resync dumps included, in the calling thread's
// namespace). Restarts back off 30s→5m; a run that lasted the 5m cap
// starts the backoff over.
func (x *XTCP) listenEventsExport(ctx context.Context, inode uint64, label string) {
	if x.eventsExport == nil {
		<-ctx.Done()
		return
	}
	ex := x.eventsExport
	ex.live.Add(1)
	defer ex.live.Add(-1)
	h := &eventsExportHandler{x: x, inode: inode, label: label}
	opts := rtnlmon.Options{Groups: eventsExportGroups, RcvBuf: eventsRcvBufCst}
	run := ex.run
	if run == nil {
		run = rtnlmon.Run
	}
	wait := ex.wait
	if wait == nil {
		wait = misc.SleepCtx
	}
	const firstBackoff = 30 * time.Second
	const capBackoff = 5 * time.Minute
	backoff := firstBackoff
	for {
		started := time.Now()
		err := run(ctx, opts, h)
		if ctx.Err() != nil {
			return
		}
		x.pC.WithLabelValues("eventsExport", "run", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("eventsExport: inode=%d: %v", inode, err)
		}
		if time.Since(started) >= capBackoff {
			backoff = firstBackoff
		}
		if !wait(ctx, backoff) {
			return
		}
		x.pC.WithLabelValues("eventsExport", "restarts", "count").Inc()
		if backoff *= 2; backoff > capBackoff {
			backoff = capBackoff
		}
	}
}

// listenEventsExportThread is the second in-namespace thread for the
// both-on composition (-localityEvents holds the namespace's own thread;
// the design's simple composition is two sockets — the shared-listener
// fan-out is the follow-up if this thread ever measures as a cost). The
// dance mirrors netNamespaceInstance's: setns in, run, restore out — and
// on a failed restore keep the thread locked so the runtime terminates it
// rather than returning it to the pool in the wrong namespace.
func (x *XTCP) listenEventsExportThread(ctx context.Context, nsFD int, inode uint64, label string) {
	runtime.LockOSThread()
	// The restore handle, opened before the setns moves this thread.
	// The restore happens BEFORE any Unlock: on failure the thread is
	// tainted (in a namespace it must not run other goroutines in), so it
	// stays locked and the runtime terminates it — netNamespaceInstance's
	// documented lesson, mirrored here including the nolint on the one
	// Unlock that runs only after a successful restore.
	orig, err := os.Open("/proc/thread-self/ns/net")
	if err != nil {
		x.pC.WithLabelValues("eventsExport", "thread", "openOrigError").Inc()
		x.closeFD(nsFD)
		runtime.UnlockOSThread() //nolint:forbidigo // safe: Setns was never attempted — this thread never left its namespace.
		return
	}
	defer orig.Close()
	if err := unix.Setns(nsFD, unix.CLONE_NEWNET); err != nil {
		x.pC.WithLabelValues("eventsExport", "thread", "setnsError").Inc()
		x.closeFD(nsFD)
		runtime.UnlockOSThread() //nolint:forbidigo // safe: Setns failed — this thread never left its namespace.
		return
	}
	x.closeFD(nsFD)
	x.listenEventsExport(ctx, inode, label)
	if err := unix.Setns(int(orig.Fd()), unix.CLONE_NEWNET); err != nil {
		x.pC.WithLabelValues("eventsExport", "thread", "restoreError").Inc()
		if x.debugLevel > 10 {
			log.Printf("eventsExport: inode=%d restore-netns err: %v (keeping thread locked → runtime will terminate it)", inode, err)
		}
		return
	}
	runtime.UnlockOSThread() //nolint:forbidigo // safe: only called after the restore Setns returned nil; the tainted case takes the early return above.
}

// listenNamespace is netNamespaceInstance's wait: this thread is in the
// namespace and hosts exactly one listener —
//   - events off: the locality fold or the plain wait (today's path);
//   - events on, locality off (the default): the export takes the thread;
//   - both on: the fold keeps the thread (unchanged) and the export gets
//     its own in-namespace thread through the dup'd nsFD.
func (x *XTCP) listenNamespace(ctx context.Context, inode uint64, name *string, nsFD int) {
	label := ""
	if name != nil {
		label = *name
	}
	label = eventsNetnsLabel(label, inode)
	switch {
	case !x.eventsExportOn():
		x.listenLocality(ctx, inode)
	case x.localityEventsOn():
		if nsFD >= 0 {
			go x.listenEventsExportThread(ctx, nsFD, inode, label)
		} else {
			x.pC.WithLabelValues("eventsExport", "dup", "error").Inc()
		}
		x.listenLocality(ctx, inode)
	default:
		x.listenEventsExport(ctx, inode, label)
	}
}
