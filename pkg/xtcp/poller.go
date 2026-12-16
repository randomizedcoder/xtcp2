package xtcp

import (
	"context"
	"encoding/binary"
	"log"
	"sync"
	"syscall"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/misc"
	"golang.org/x/sys/unix"
)

// pollBurst is an operator-requested burst of polls: fire count polls,
// interval apart. Carried on x.pollBurstCh from the gRPC ConfigService to
// pollBurstRunner.
type pollBurst struct {
	count    uint32
	interval time.Duration
}

// MinPollFrequency is the fastest poll cadence the poller honors: the ticker
// interval is never set below it, whatever the configured frequency, jitter
// draw, or change-channel value.
//
// It is the Go belt to the proto rule (poll_frequency gte 1s on both
// XtcpConfig and SetPollFrequencyRequest — enforced by protovalidate at every
// entry point: the startup -frequency flag, the Set/reconfigure path, and
// SetPollFrequency). The belt exists because the timer math would otherwise
// trust the channel blindly: ticker.Reset panics on d <= 0, a sub-second
// duration would pass through silently, and a 100%% jitter draw halves the
// interval — computePollInterval clamps all of it, so the daemon can never
// tick faster than this, even if the proto rule regresses or a future caller
// skips validation.
const MinPollFrequency = 1 * time.Second

func (x *XTCP) Poller(ctx context.Context, wg *sync.WaitGroup) {

	defer wg.Done()
	// Detached context for the final flush: by the time this defer runs,
	// the parent ctx may already be Done (shutdown is what caused us to
	// return), and a canceled ctx would short-circuit Send and lose the
	// in-flight envelope. The destination's own Close() drains pending
	// produces with a 5s flush window.
	defer x.flushEnvelope(context.WithoutCancel(ctx), "shutdown")
	defer x.closeGate()

	if x.debugLevel > 10 {
		log.Printf("Poller started")
	}

	<-x.DestinationReady
	if x.debugLevel > 10 {
		log.Printf("Poller DestinationReady")
	}

	// Destination is up and netlinkers have started — the daemon is now
	// operational, so flip liveness/readiness (HTTP /readyz + gRPC health) to
	// ready, and back to not-ready when the poller returns (shutdown).
	x.setReady(true)
	defer x.setReady(false)

	freq := x.config.PollFrequency.AsDuration()
	pct := x.config.PollJitterPct

	// Jittered startup delay: on a synchronized fleet start (batch reboot,
	// container-runtime restart) this spreads the first poll — and, for
	// streaming destinations, the first upload — across the fleet instead of
	// firing everywhere at once. ctx-aware so shutdown during the delay exits
	// cleanly. pct==0 skips it entirely (pre-jitter behavior: immediate poll).
	if pct > 0 {
		delay := computeStartupDelay(freq, pct, misc.JitterDuration)
		if x.debugLevel > 10 {
			log.Printf("Poller startup jitter delay:%s", delay.Round(time.Millisecond))
		}
		if !x.pollerSleep(ctx, delay) {
			return
		}
	}

	ticker := time.NewTicker(computePollInterval(freq, pct, misc.JitterDuration))
	defer ticker.Stop()
	x.pollTimeoutTimer = time.NewTimer(x.config.PollTimeout.AsDuration())
	defer x.pollTimeoutTimer.Stop()

	count := x.reconcileThenPoll(ctx, 0)
	lastPollTime := time.Now()

	for pollingLoops := uint64(1); misc.MaxLoopsOrForEver(pollingLoops, x.config.MaxLoops); pollingLoops++ {

		x.pC.WithLabelValues("Poller", "pollingLoops", "count").Inc()
		if x.debugLevel > 10 {
			log.Printf("Poller pollingLoops:%d count:%d", pollingLoops, count)
		}

		select {
		case <-ctx.Done():
			x.pC.WithLabelValues("Poller", "complete", "count").Inc()
			return
		case <-ticker.C:
			x.handlePollerTick(pollingLoops, count)
			// Re-jitter the next interval so the cadence never re-synchronizes
			// with any other periodic event. pct==0 → exactly PollFrequency.
			ticker.Reset(computePollInterval(x.config.PollFrequency.AsDuration(), x.config.PollJitterPct, misc.JitterDuration))
		case <-x.pollRequestCh:
			next, polled := x.handlePollRequest(ctx, pollingLoops, count, lastPollTime)
			if !polled {
				continue
			}
			count = next
			lastPollTime = time.Now()
		case d := <-x.changePollFrequencyCh:
			x.handleChangePollFrequency(d, ticker, pollingLoops, count)
		case doneReceived := <-x.netlinkerDoneCh:
			count = x.handleNetlinkerDone(doneReceived, count)
			if count == 0 {
				// Once per completed poll cycle — never per loop iteration
				// (#451 review): a per-iteration refresh over N done signals is
				// O(N²) metric updates for a poll of N namespaces.
				x.refreshCoverageLags(time.Now())
				x.flushEnvelope(ctx, "poll_end")
			}
		case <-x.pollTimeoutTimer.C:
			count = x.handlePollTimeout()
			// The timeout is the other cycle boundary: a hung namespace's
			// growing lag must publish even when no poll completes.
			x.refreshCoverageLags(time.Now())
			x.flushEnvelope(ctx, "poll_timeout")
		}

		x.recordPollerCycleDuration(pollingLoops)
	}

	x.pC.WithLabelValues("Poller", "complete", "count").Inc()
}

// flushEnvelope drains x.currentEnvelope: marshals the accumulated rows,
// hands the bytes to the destination, then returns each *XtcpFlatRecord
// and the Envelope itself to their sync.Pools.
//
// A mid-poll cap flush (reason size_cap/rows_cap) ends a full envelope
// partway through a poll cycle, so it installs a fresh envelope under
// envelopeMu in the same critical section: otherwise currentEnvelope would
// stay nil until the next pollAllNetlinkSockets (up to poll_frequency away —
// 1h in prod) and every record parsed for the rest of the cycle would be
// dropped by the nil-envelope branch in processInetDiagRecord (counted as
// Deserialize/envelopePostFlushDrop). A terminal flush
// (poll_end/poll_timeout/shutdown) ends the cycle and leaves currentEnvelope
// nil; the next pollAllNetlinkSockets re-acquires a fresh envelope. Concurrent
// appends in deserialize.go take envelopeMu and tolerate nil by dropping the
// record (no-op + counter bump). That should only happen for decoders
// racing the final shutdown flush or a poll_timeout: poll_end waits for
// each socket's done signal, which goes out only after the dump's last
// packet is decoded (dumpState in netlinker.go), on the syscall and
// io_uring paths alike (docs/investigations/envelope-post-flush-drop.md).
func (x *XTCP) flushEnvelope(ctx context.Context, reason string) {
	reAcquire := reason == "size_cap" || reason == "rows_cap"

	x.envelopeMu.Lock()
	e := x.currentEnvelope
	if reAcquire {
		x.currentEnvelope = x.xtcpEnvelopePool.Get()
	} else {
		x.currentEnvelope = nil
	}
	x.currentEnvelopeBytes = 0
	x.envelopeMu.Unlock()

	if e == nil {
		return
	}
	if len(e.Row) == 0 {
		x.xtcpEnvelopePool.Put(e)
		return
	}

	rows := len(e.Row)
	buf := x.EnvelopeMarshaller(e)
	_, err := x.dest.Send(ctx, buf)

	// type label tracks the trigger: poll_end (all netlinkers done),
	// poll_timeout (timer fired first), size_cap (mid-poll early flush),
	// shutdown (final defer). Dashboards filter by this to spot whether
	// production is hitting size_cap excessively (envelope sizes too
	// large) or poll_timeout excessively (slow netns / dropped DONE).
	x.pC.WithLabelValues("Poller", "envelopeFlush", reason).Inc()
	x.pC.WithLabelValues("Poller", "envelopeRows", "count").Add(float64(rows))
	if err != nil {
		x.pC.WithLabelValues("Poller", "envelopeFlush", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("flushEnvelope reason=%s dest.Send err:%v rows:%d", reason, err, rows)
		}
	}

	for _, r := range e.Row {
		recycleRecord(r)
		x.xtcpRecordPool.Put(r)
	}
	x.EnvelopeZero(e)
	x.xtcpEnvelopePool.Put(e)
}

// handlePollerTick reacts to the periodic Ticker.C signal: bumps the
// ticker counter, optionally logs, and non-blocking-sends one pollReq
// to the pollRequestCh (default-arm drops the send if a poll is already
// queued — back-pressure prevents tick storms during long dumps).
func (x *XTCP) handlePollerTick(pollingLoops uint64, count int) {
	x.pC.WithLabelValues("Poller", "ticker", "count").Inc()
	if x.debugLevel > 10 {
		log.Printf("Poller <-ticker.C pollingLoops:%d count:%d", pollingLoops, count)
	}
	select {
	case x.pollRequestCh <- struct{}{}:
	default:
		// non-blocking
	}
}

// pollBurstRunner drives operator-requested poll bursts (TriggerPollBurst
// gRPC). It receives a pollBurst and pokes pollRequestCh count times, interval
// apart, so the poller issues a fresh dump each time. The RPC enforces
// interval > poll_timeout, so each poll finishes (bounded by the poller's
// pollTimeoutTimer) before the next poke — the poll is never coalesced away as
// alreadyPolling. Runs one burst at a time (pollBurstCh is size 1 with this as
// the sole consumer); a concurrent TriggerPollBurst is rejected by the RPC.
// pollerSleep is ctx-aware, so shutdown mid-burst exits cleanly.
func (x *XTCP) pollBurstRunner(ctx context.Context, wg *sync.WaitGroup) {
	defer wg.Done()

	if x.debugLevel > 10 {
		log.Printf("pollBurstRunner started")
	}

	for {
		select {
		case <-ctx.Done():
			return
		case b := <-x.pollBurstCh:
			x.pC.WithLabelValues("pollBurstRunner", "burst", "count").Inc()
			if x.debugLevel > 10 {
				log.Printf("pollBurstRunner burst count:%d interval:%s", b.count, b.interval)
			}
			for i := uint32(0); i < b.count; i++ {
				select {
				case x.pollRequestCh <- struct{}{}:
					x.pC.WithLabelValues("pollBurstRunner", "poke", "count").Inc()
				default:
					// pollRequestCh already has a poll queued; this burst poke
					// is subsumed by it. Count it so operators can see it.
					x.pC.WithLabelValues("pollBurstRunner", "pokeDropped", "count").Inc()
				}
				// Space the polls, but not after the final one. Bail on
				// shutdown (pollerSleep returns false when ctx is Done).
				if i+1 < b.count {
					if !x.pollerSleep(ctx, b.interval) {
						return
					}
				}
			}
		}
	}
}

// handleChangePollFrequency reacts to the gRPC-driven poll-frequency
// change: resets the ticker to the new duration (jittered like any other
// interval) and counts the reset. A sub-floor duration (or the <=0 values
// that used to panic ticker.Reset) is floored to MinPollFrequency and
// counted — the belt beside the proto rule: this code never trusts the
// channel's value.
func (x *XTCP) handleChangePollFrequency(d time.Duration, ticker *time.Ticker, pollingLoops uint64, count int) {
	if d < MinPollFrequency {
		x.pC.WithLabelValues("Poller", "ticker.Floored", "count").Inc()
		if x.debugLevel > 10 {
			log.Printf("Poller pollingLoops:%d count:%d poll frequency %s below the %s floor: floored",
				pollingLoops, count, d.Round(time.Millisecond), MinPollFrequency)
		}
		d = MinPollFrequency
	}
	interval := computePollInterval(d, x.config.PollJitterPct, misc.JitterDuration)
	ticker.Reset(interval)
	x.pC.WithLabelValues("Poller", "ticker.Reset", "count").Inc()
	if x.debugLevel > 10 {
		log.Printf("Poller pollingLoops:%d count:%d ticker.Reset:%s", pollingLoops, count, interval.Round(time.Millisecond).String())
	}
}

// computeStartupDelay returns the randomized initial delay before the first
// poll: a uniform draw in [0, freq*pct/100). pct==0 (or freq<=0) yields 0, so
// the daemon polls immediately (the pre-jitter behavior). jitter is injected
// (misc.JitterDuration in production) so unit tests can force an exact value.
func computeStartupDelay(freq time.Duration, pct uint32, jitter func(time.Duration) time.Duration) time.Duration {
	return jitter(misc.ScalePct(freq, pct))
}

// computePollInterval returns the next poll interval: freq shifted by a random
// offset in [-max/2, +max/2) where max = freq*pct/100, so the mean stays freq
// and the spread is ±max/2. pct==0 (or freq<=0) yields exactly freq. The result
// is always > 0 for a valid freq since pct<=100 ⇒ max/2 <= freq/2.
// The MinPollFrequency clamp is the last line of defense: even a 100%% jitter
// draw (which halves the interval) or a zero/negative freq cannot tick faster
// than the floor, and the ticker.Reset panic case (d <= 0) becomes a slow tick
// instead of a crash.
func computePollInterval(freq time.Duration, pct uint32, jitter func(time.Duration) time.Duration) time.Duration {
	limit := misc.ScalePct(freq, pct)
	if limit <= 0 {
		if freq < MinPollFrequency {
			return MinPollFrequency
		}
		return freq
	}
	interval := freq - limit/2 + jitter(limit)
	if interval < MinPollFrequency {
		return MinPollFrequency
	}
	return interval
}

// handleNetlinkerDone reacts to a per-fd "I'm done draining" signal
// from a Netlinker. Bumps the histogram via observeNetlinkerDone and
// returns count-1; caller assigns into its own count variable.
//
// A socket with a dump queued (the AF_INET6 dump after the AF_INET one) is
// sent it here and stays counted: count is the namespaces still dumping, so
// poll_end waits for each namespace's last dump. If that send fails the
// namespace is done.
func (x *XTCP) handleNetlinkerDone(d netlinkerDone, count int) int {
	x.observeNetlinkerDone(d, count)
	x.markCoverageDone(d.fd, d.t)
	if next, ok := x.nextDump[d.fd]; ok {
		delete(x.nextDump, d.fd)
		binary.LittleEndian.PutUint32((*next.req)[8:12], next.seq)
		x.pC.WithLabelValues("Poller", "dumpInet6", "count").Inc()
		if x.sendNetlinkDumpRequest(d.fd, next.req) == nil {
			return count
		}
	}
	count--
	if x.debugLevel > 1000 {
		log.Printf("Poller <-x.netlinkerDoneCh, count:%d", count)
	}
	return count
}

// handlePollTimeout reacts to the per-cycle PollTimeoutTimer firing:
// zeroes count so the next tick triggers a fresh dump, regardless of
// whether netlinkers reported done.
func (x *XTCP) handlePollTimeout() int {
	x.pC.WithLabelValues("Poller", "PollTimeout", "count").Inc()
	clear(x.nextDump)
	if x.debugLevel > 10 {
		log.Println("Poller <-time.After(*x.config.PollTimeout)")
	}
	return 0
}

// recordPollerCycleDuration observes the per-iteration duration since
// pollStartTime. Extracted from the loop tail for symmetry with the
// case-handlers above.
func (x *XTCP) recordPollerCycleDuration(pollingLoops uint64) {
	pollDuration := time.Since(x.pollStartTime)
	x.pH.WithLabelValues("Poller", "pollToDoneDuration", "count").Observe(pollDuration.Seconds())
	if x.debugLevel > 10 {
		log.Printf("Poller pollingLoops:%d pollDuration:%0.4fs %dms",
			pollingLoops, pollDuration.Seconds(), pollDuration.Milliseconds())
	}
}

// handlePollRequest reacts to a poll-request tick. Returns (newCount, true)
// when a fresh dump was issued, or (count, false) when the previous dump
// is still in flight and the request was coalesced.
func (x *XTCP) handlePollRequest(ctx context.Context, pollingLoops uint64, count int, lastPollTime time.Time) (int, bool) {
	x.pC.WithLabelValues("Poller", "pollRequestCh", "count").Inc()
	if x.debugLevel > 10 {
		log.Printf("Poller <-x.pollRequestCh pollingLoops:%d count:%d", pollingLoops, count)
	}

	if count > 0 {
		x.pC.WithLabelValues("Poller", "alreadyPolling", "count").Inc()
		if x.debugLevel > 10 {
			log.Printf("Poller pollingLoops:%d count:%d alreadyPolling", pollingLoops, count)
		}
		return count, false
	}
	if x.debugLevel > 10 {
		log.Printf("Poller <-ticker.C pollingLoops:%d timeSinceLastPoll:%0.3fs",
			pollingLoops, time.Since(lastPollTime).Seconds())
	}
	return x.reconcileThenPoll(ctx, pollingLoops), true
}

// observeNetlinkerDone records the per-fd poll→done latency and (at
// debug levels) emits a log line tagged with the netns that owns the fd.
func (x *XTCP) observeNetlinkerDone(d netlinkerDone, count int) {
	x.pC.WithLabelValues("Poller", "done", "count").Inc()

	p, ok := x.pollTime.Load(d.fd)
	if !ok {
		return
	}
	pt, ok := p.(time.Time)
	if !ok {
		return
	}
	pTime := d.t.Sub(pt)
	x.pH.WithLabelValues("Poller", "pollToDoneDuration", "count").Observe(pTime.Seconds())

	if x.debugLevel <= 10 {
		return
	}
	if ns, okNs := x.fdToNsMap.Load(d.fd); okNs {
		if inode, okI := ns.(uint64); okI {
			log.Printf("Poller <-x.netlinkerDoneCh, count:%d fd:%d inode:%d after: %0.3fs %dms",
				count, d.fd, inode, pTime.Seconds(), pTime.Milliseconds())
			return
		}
	}
	x.pC.WithLabelValues("Poller", "fdToNsMap", "error").Inc()
	log.Printf("Poller <-x.netlinkerDoneCh, count:%d fd:%d after: %0.3fs %dms",
		count, d.fd, pTime.Seconds(), pTime.Milliseconds())
}

// reconcileThenPoll runs a pre-poll reconcile and then issues the dump against
// every ready socket. The reconcile re-derives the live namespace set from /proc
// immediately before polling, so a namespace that appeared since the last cycle
// (e.g. a container that just started) is entered and gets a socket without
// waiting up to reconcileFrequency (5m) for the background ticker — this ties
// discovery cadence to poll cadence. reconcile is mutex-guarded, so it never
// races the background mapReconciler or the shared, buffer-reusing nsScanner.
//
// A namespace discovered here is polled starting the NEXT cycle: its socket
// opens asynchronously (netNamespaceInstance) and is still -1 (reserved, skipped
// by pollAllNetlinkSockets) during this cycle.
func (x *XTCP) reconcileThenPoll(ctx context.Context, pollingLoops uint64) (count int) {
	// Pre-poll reconcile is on by default; -reconcileBeforePoll=false opts out and
	// leaves discovery to the background mapReconciler ticker.
	if x.reconcileBeforePollEnabled() {
		dels, stores := x.reconcile(ctx)
		// #370: this is the ACTUAL discovery path in the default shape (one
		// reconcile per poll); its deltas were dropped, so netns churn was
		// invisible unless the 6h ticker happened to fire. Counted under its
		// own function label — prePollReconcile — so the two paths stay
		// distinguishable (a churn investigation needs to know which one
		// saw it; the ticker keeps mapReconciler stores/dels).
		x.pC.WithLabelValues("prePollReconcile", "dels", "count").Add(float64(dels))
		x.pC.WithLabelValues("prePollReconcile", "stores", "count").Add(float64(stores))
		if (dels > 0 || stores > 0) && x.debugLevel > 10 {
			log.Printf("reconcileThenPoll pre-poll reconcile dels:%d stores:%d", dels, stores)
		}
	}
	return x.pollAllNetlinkSockets(pollingLoops)
}

func (x *XTCP) pollAllNetlinkSockets(pollingLoops uint64) (count int) {

	startTime := time.Now()

	x.envelopeMu.Lock()
	x.currentEnvelope = x.xtcpEnvelopePool.Get()
	x.currentEnvelopeBytes = 0
	x.pollStartTime = startTime
	x.envelopeMu.Unlock()

	// A poll that timed out may have left dumps queued.
	if x.nextDump == nil {
		x.nextDump = make(map[int]queuedDump)
	}
	clear(x.nextDump)
	seq := x.config.NlmsgSeq + uint32(pollingLoops)

	if x.gateEnabled() {
		polled := 0
		for _, s := range x.planGatedPoll() {
			x.setRequestSeq(s.req, pollingLoops)
			x.pollWith(s.fd, s.req)
			x.queueDump(s.fd, s.req6, seq)
			polled++
		}
		x.pollTimeoutTimer.Reset(x.config.PollTimeout.AsDuration())
		return polled
	}

	x.updateNetlinkRequestSequenceNumber(pollingLoops)

	socketFDs := x.GetNetlinkSocketFDs()
	polled := 0
	for i, socketFD := range socketFDs {
		// Skip slots reserved by nsAdd whose socket isn't open yet
		// (createNetlinkersAndStore hasn't published the real fd — socketFD is
		// still -1). They get polled on the next cycle once ready. Counting a
		// -1 here would make Poller expect a done signal that never arrives.
		if socketFD < 0 {
			continue
		}
		x.poll(socketFD)
		x.queueDump(socketFD, x.nlRequest6, seq)
		polled++
		if x.debugLevel > 10 {
			log.Printf("pollAllNetlinkSockets Poll i:%d fd:%d", i, socketFD)
		}
	}

	// restart the timeout timer
	x.pollTimeoutTimer.Reset(x.config.PollTimeout.AsDuration())

	// Return the count of fds we actually issued a poll against (excludes the
	// not-yet-ready -1 slots), NOT len(socketFDs) — Poller waits for exactly
	// this many netlinker-done signals before advancing.
	return polled
}

func (x *XTCP) updateNetlinkRequestSequenceNumber(pollingLoops uint64) {
	binary.LittleEndian.PutUint32((*x.nlRequest)[8:12], x.config.NlmsgSeq+uint32(pollingLoops))
}

// queueDump queues req (nil: nothing) to be sent on fd once its running
// dump ends; handleNetlinkerDone sends it. Both of a poll's dumps carry its
// sequence number, which is how the receiver knows the second one is the
// same poll (see dumpTracker).
func (x *XTCP) queueDump(fd int, req *[]byte, seq uint32) {
	if req != nil {
		x.nextDump[fd] = queuedDump{req: req, seq: seq}
	}
}

func (x *XTCP) poll(fd int) {
	x.pollWith(fd, x.nlRequest)
}

// pollWith sends req, the request planned for this namespace, on fd.
func (x *XTCP) pollWith(fd int, req *[]byte) {

	startTime := time.Now()

	x.pollTime.Store(fd, startTime)

	// A failed send is counted inside; the poll timeout ends a namespace
	// that never answers.
	if err := x.sendNetlinkDumpRequest(fd, req); err != nil && x.debugLevel > 10 {
		log.Printf("pollWith fd:%d send err:%v", fd, err)
	}
	// x.SendNetlinkDumpRequestPtr(x.socketFD, x.socketAddress, x.nlRequest)
	// x.SendNetlinkDumpRequestPtrIOUring(x.socketFD, x.nlRequest)

	x.pC.WithLabelValues("poller", "poll", "count").Inc()
	if x.debugLevel > 10 {
		log.Printf("poll fd:%d pollTime:%s", fd, startTime.Format(time.RFC3339))
	}
}

// sendDumpRequest is the seam tests swap to capture the request each
// namespace is sent.
var sendDumpRequest = func(fd int, b []byte) error {
	return unix.Sendto(fd, b, 0, &unix.SockaddrNetlink{Family: syscall.AF_NETLINK})
}

func (x *XTCP) sendNetlinkDumpRequest(fd int, packetBytes *[]byte) error {
	// Send the netlink dump request
	// https://godoc.org/golang.org/x/sys/unix#Sendto
	err := sendDumpRequest(fd, *packetBytes)
	if err != nil {
		x.pC.WithLabelValues("SendNetlinkDumpRequest", "Sendto", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("unix.Sendto:%s", err)
		}
	}
	return err
}

// func (x *XTCP) SendNetlinkDumpRequestPtrIOUring(
// 	socketFileDescriptor int,
// 	packetBytes *[]byte,
// ) {

// 	// https://pkg.go.dev/github.com/iceber/iouring-go@v0.0.0-20230403020409-002cfd2e2a90#Send
// 	prep := iouring.Send(socketFileDescriptor, *packetBytes, 0)
// 	if _, err := x.iour.SubmitRequest(prep, x.resulter); err != nil {
// 		log.Panicf("submit write request error: %v", err)
// 	}
// }
