// Netlinker is the per-socket code that receives netlink packets from the
// kernel and feeds the deserializer. The function-pointer x.Netlinker
// (registered in pkg/xtcp/init_netlinkers.go) is one of:
//
//	netlinkerSyscall  — the synchronous syscall.Recvfrom path: one
//	                    receiver per socket plus a pool of decoders.
//	netlinkerIoUring  — the opt-in io_uring path: one ring per socket
//	                    with a multishot recv, feeding the same decoders.
//
// Selection happens at init time from config.IoUring. Same dispatch
// pattern as Marshaller/Destination (sync.Map of closures + chosen
// function pointer on XTCP).

package xtcp

import (
	"context"
	"encoding/binary"
	"log"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

const (
	forceGCModulesCst = 1000
	nlmsgAlignToCst   = 4
)

// NetlinkerFunc runs the netlinkers for one fd until ctx is canceled,
// calling wg.Done when they have all exited. netlinkers is
// config.Netlinkers: the decoder count for the syscall variant, the ring
// goroutine count for io_uring. The chosen variant is stored in
// x.Netlinker (sync.Map dispatch — see init_netlinkers.go) and called once
// per socket from ns_createNetlinkersAndStore.go. nsName is the
// best-effort namespace name (by pointer, shared) and inode is its stable
// nsfs identity; both are stamped onto every record.
type NetlinkerFunc func(ctx context.Context, wg *sync.WaitGroup, nsName *string, inode uint64, fd int, netlinkers uint32)

// recvOneFromKernel performs a single syscall.Recvfrom into buf and
// classifies the result. retry=true means the caller should skip the
// rest of the iteration (timeout / non-fatal recv error). Returning
// retry=true with n=0 is the normal flow on SO_RCVTIMEO expiry — the
// outer loop then re-checks ctx and tries again.
func (x *XTCP) recvOneFromKernel(fd int, buf []byte) (n int, retry bool) {
	startTime := time.Now()
	// https://www.man7.org/linux/man-pages/man3/recvfrom.3p.html
	n, _, err := syscall.Recvfrom(fd, buf, 0)
	x.pH.WithLabelValues("Netlinker", "Recvfrom", "count").Observe(time.Since(startTime).Seconds())

	if nerr, ok := err.(net.Error); ok && nerr.Timeout() {
		x.pC.WithLabelValues("Netlinker", "Timeout", "count").Inc()
		return 0, true
	}
	if err != nil {
		x.pC.WithLabelValues("Netlinker", "nerr", "count").Inc()
		return 0, true
	}
	return n, false
}

// maybeForceGC fires runtime.GC every forceGCModulesCst packets. The
// previous body fired on packets==0 too, forcing a GC before any work
// was done; skip the zero case so it fires every Nth packet AFTER the
// first, not on startup.
func (x *XTCP) maybeForceGC(packets int) {
	if packets <= 0 || packets%forceGCModulesCst != 0 {
		return
	}
	x.pC.WithLabelValues("Netlinker", "runtime.GC()", "count").Inc()
	runtime.GC()
}

// logRecvDebug emits the "after Recvfrom" debug log line, looking up
// the namespace name from fdToNsMap. Extracted from a 5-line if-ok-else
// block that appeared verbatim at two call sites.
func (x *XTCP) logRecvDebug(id uint32, packets, n, fd int) {
	if x.debugLevel <= 100 {
		return
	}
	if ns, ok := x.fdToNsMap.Load(fd); ok {
		if inode, okI := ns.(uint64); okI {
			log.Printf("Netlinker %d Recvfrom packets:%d, n:%d, fd:%d inode:%d", id, packets, n, fd, inode)
			return
		}
	}
	log.Printf("Netlinker %d Recvfrom packets:%d, n:%d, fd:%d Unknown FD!!", id, packets, n, fd)
}

// logProcessedDebug emits the "after Deserialize" debug log line with
// the same ns-lookup pattern as logRecvDebug.
func (x *XTCP) logProcessedDebug(id uint32, packets, n int, p uint64, fd int) {
	if x.debugLevel <= 100 {
		return
	}
	if ns, ok := x.fdToNsMap.Load(fd); ok {
		if inode, okI := ns.(uint64); okI {
			log.Printf("Netlinker %d packets:%d, n:%d, p:%d, fd:%d inode:%d", id, packets, n, p, fd, inode)
			return
		}
	}
	log.Printf("Netlinker %d packets:%d, n:%d, p:%d, fd:%d", id, packets, n, p, fd)
}

// netlinkerSyscall is the synchronous path for one socket: a single
// receiver goroutine (this one) reads the socket with syscall.Recvfrom and
// hands each packet to `netlinkers` decoder goroutines, which deserialize
// in parallel. The SO_RCVTIMEO set by setSocketTimeoutViaSyscall caps
// Recvfrom blocking time so the receiver can poll ctx for cancel.
//
// Why one receiver: the kernel builds a dump one packet at a time per
// socket (netlink_dump under nl_cb_mutex), so several readers on one fd
// don't receive any faster; decoding is the CPU-bound part, and that stays
// parallel. One receiver also sees the packets in the kernel's order,
// which is what lets the dump's end be detected correctly: see dumpState.
// Earlier, `netlinkers` goroutines each did Recvfrom + Deserialize, and
// the one that read the 20-byte NLMSG_DONE packet signaled done while its
// siblings were still decoding the dump's last data packets, so the
// poll-end flush dropped their records
// (docs/investigations/envelope-post-flush-drop.md).
func (x *XTCP) netlinkerSyscall(ctx context.Context, wg *sync.WaitGroup, nsName *string, inode uint64, fd int, netlinkers uint32) {

	defer wg.Done()

	if x.debugLevel > 10 {
		log.Printf("Netlinker started ns:%s fd:%d decoders:%d", *nsName, fd, netlinkers)
	}

	packetCh, decodersWG := x.startDecoders(ctx, nsName, inode, fd, netlinkers, "Netlinker")

	x.netlinkReceiver(ctx, packetCh, fd, inode)

	decodersWG.Wait()

	x.pC.WithLabelValues("Netlinker", "complete", "count").Inc()
}

// startDecoders starts max(netlinkers, 1) netlinkDecoder goroutines for fd
// and returns the channel the receiver feeds them through. The decoders
// exit once the receiver closes it; wait on the WaitGroup for that. label
// is the metrics function label, "Netlinker" or "NetlinkerIoUring".
func (x *XTCP) startDecoders(ctx context.Context, nsName *string, inode uint64, fd int, netlinkers uint32, label string) (chan dumpPacket, *sync.WaitGroup) {
	decoders := max(netlinkers, 1)
	packetCh := make(chan dumpPacket, decoders)

	decodersWG := new(sync.WaitGroup)
	for id := range decoders {
		decodersWG.Add(1)
		go x.netlinkDecoder(ctx, decodersWG, packetCh, nsName, inode, fd, id, label)
	}
	return packetCh, decodersWG
}

// dumpState tracks one dump on one socket, so the done signal goes out
// only after the last of its packets has been decoded, by whichever
// decoder finishes last.
//
// The receiver numbers packets in the order the kernel delivered them and,
// when it sees NLMSG_DONE in the dump's k-th packet, stores total = k
// before handing that packet to a decoder. Each decoder increments decoded
// after deserializing a packet; the one whose increment reaches total
// signals done. That increment is the last of the dump's k increments, and
// the done packet's own increment (which follows the store of total) is
// among them, so the last one always sees total. Before the store, total
// is 0 and decoded is at least 1, so nothing can signal early. signaled
// makes the signal exactly-once regardless.
//
// The count can't come from the kernel: every message of a dump, NLMSG_DONE
// included, carries the request's nlmsg_seq, not a per-message number.
type dumpState struct {
	total    atomic.Uint64
	decoded  atomic.Uint64
	signaled atomic.Bool
}

// dumpPacket is one received packet on its way from the receiver to a
// decoder. buf comes from packetBufferPool; the decoder returns it. keep is
// how many of its inet_diag records the decoder may keep under
// -maxRecordsPerNetns, 0 for all of them.
type dumpPacket struct {
	buf  *[]byte
	n    int
	dump *dumpState
	keep int
}

// dumpTracker is a receiver's position in the current dump. Only the
// receiver goroutine uses it, so the caps cost no atomics. maxBytes and
// maxRecords are -maxDumpBytes and -maxRecordsPerNetns, 0 for no cap, and
// they are the namespace's share of a poll: one socket per namespace, and a
// poll's dumps (AF_INET, then AF_INET6) carry the poll's sequence number,
// which the kernel copies into every reply. So bytes and records restart
// when a dump starts with a new sequence number, not at every NLMSG_DONE.
type dumpTracker struct {
	dump       *dumpState
	packets    uint64
	bytes      uint64
	records    uint64
	maxBytes   uint64
	maxRecords uint64
	seq        uint32 // the sequence number bytes and records count for
	seqSet     bool
	// own, when set, returns the endpoint set of records the decoder drops
	// as the daemon's own listener sockets (#431, endpoint-scoped in #435);
	// those records do not count toward maxRecords, so an attack's sockets
	// cannot push real records past the cap. nil counts every record.
	own func() *selfListenerSet
	// selfInode is xtcp2's own netns inode, netnsInode the namespace this
	// tracker caps — the server-side match is gated on their equality, as
	// the decoder's predicate is (#435).
	selfInode  uint64
	netnsInode uint64
}

func newDumpTracker(maxBytes, maxRecords uint64) *dumpTracker {
	return &dumpTracker{dump: new(dumpState), maxBytes: maxBytes, maxRecords: maxRecords}
}

// newNetlinkerDumpTracker is the tracker a netlinker uses: the configured
// caps, the own-listener filter's endpoint set, and both sides of its
// namespace gate (selfInode from the daemon, netnsInode from the
// netlinker this tracker belongs to), so the record cap counts only the
// records the decoder keeps.
func (x *XTCP) newNetlinkerDumpTracker(netnsInode uint64) *dumpTracker {
	t := newDumpTracker(x.config.GetMaxDumpBytes(), x.config.GetMaxRecordsPerNetns())
	t.own = x.ownListenerSet
	t.selfInode = x.selfNsInode
	t.netnsInode = netnsInode
	return t
}

// assignment is what assign decided for a packet: its dump; whether to
// drain it undecoded (drop), and which cap that was (overBytes, else the
// record cap); how many records a decoder may keep (keep, 0 for all); the
// records the record cap dropped; and whether the packet is the dump's
// first past either cap (bytesCut, recordsCut).
type assignment struct {
	dump           *dumpState
	drop           bool
	overBytes      bool
	keep           int
	recordsDropped int
	bytesCut       bool
	recordsCut     bool
}

// assign numbers packet b, the next one received, and returns the dump it
// belongs to. If b holds NLMSG_DONE it stores the dump's total before
// returning, so before b is handed to a decoder, and the next packet starts
// a new dump.
//
// It also applies the caps, from the same header walk that finds
// NLMSG_DONE. A packet that takes the dump past maxBytes is drained
// undecoded, and so is every later packet of the dump. A packet that takes
// it past maxRecords keeps only the records still in budget; one with none
// left is drained. Either way the kept records are a prefix of the dump,
// and a drained packet is still numbered, so NLMSG_DONE still ends the dump
// and the done signal is unaffected.
func (t *dumpTracker) assign(b []byte) assignment {
	if t.packets == 0 && len(b) >= xtcpnl.NlMsgHdrSizeCst {
		if seq := binary.LittleEndian.Uint32(b[8:12]); !t.seqSet || seq != t.seq {
			t.seq, t.seqSet, t.bytes, t.records = seq, true, 0, 0
		}
	}
	t.packets++
	var own *selfListenerSet
	if t.maxRecords != 0 && t.own != nil {
		own = t.own()
	}
	done, recs := packetScan(b, own, t.selfInode, t.netnsInode)
	a := assignment{dump: t.dump}
	if t.maxBytes != 0 {
		wasOver := t.bytes > t.maxBytes
		t.bytes += uint64(len(b))
		if t.bytes > t.maxBytes {
			a.drop, a.overBytes, a.bytesCut = true, true, !wasOver
		}
	}
	if t.maxRecords != 0 && !a.drop {
		before := t.records
		t.records += uint64(recs)
		if t.records > t.maxRecords {
			room := 0
			if before < t.maxRecords {
				room = int(t.maxRecords - before)
			}
			a.recordsDropped = recs - room
			a.recordsCut = before <= t.maxRecords
			if room == 0 {
				a.drop = true
			} else {
				a.keep = room
			}
		}
	}
	if done {
		a.dump.total.Store(t.packets)
		t.dump, t.packets = new(dumpState), 0
	}
	return a
}

// handOff sends a received packet to the decoders, or, past a cap, drains
// it: the buffer goes back to the pool and the packet counts as decoded, so
// the dump's done signal still goes out. Both receivers use it. With the
// caps off, or under them, it is the plain send.
func (x *XTCP) handOff(packetCh chan<- dumpPacket, tracker *dumpTracker, buf *[]byte, n int, fd int) {
	a := tracker.assign((*buf)[:n])
	if a.bytesCut {
		x.dumpTruncated(dumpDropBytesCst, fd, tracker.maxBytes)
	}
	if a.recordsCut {
		x.dumpTruncated(dumpDropRecordsCst, fd, tracker.maxRecords)
	}
	if a.recordsDropped > 0 {
		x.pC.WithLabelValues("Netlinker", "recordsCap", "drop").Add(float64(a.recordsDropped))
	}
	if !a.drop {
		packetCh <- dumpPacket{buf: buf, n: n, dump: a.dump, keep: a.keep}
		return
	}
	if a.overBytes {
		x.pC.WithLabelValues("Netlinker", "dumpBytesCap", "drop").Inc()
	}
	x.putPacketBuffer(buf)
	x.packetDecoded(a.dump, fd)
}

// netlinkReceiver reads packets from fd until ctx is canceled, numbering
// them per dump (see dumpState) and sending them to the decoders. It
// closes packetCh on return, which stops the decoders once they've drained
// it.
func (x *XTCP) netlinkReceiver(ctx context.Context, packetCh chan<- dumpPacket, fd int, inode uint64) {

	defer close(packetCh)

	wf := x.config.WriteFiles

	tracker := x.newNetlinkerDumpTracker(inode)

	recvfromCalls := x.pC.WithLabelValues("Netlinker", "RecvfromCalls", "count")
	packetsCount := x.pC.WithLabelValues("Netlinker", "packets", "count")
	nBytes := x.pC.WithLabelValues("Netlinker", "n", "count")

	for packets := 0; ; packets++ {

		recvfromCalls.Inc()

		if x.checkDoneNonBlocking(ctx) {
			return
		}

		packetBuffer := x.packetBufferPool.Get()

		// keep in mind that via SetSocketTimeoutViaSyscall, the setsocket option
		// has set a read timeout to x.config.NLTimeout milliseconds, so
		// Recvfrom will not block forever, allowing Netlinkers to be shutdown
		n, retry := x.recvOneFromKernel(fd, *packetBuffer)
		if retry {
			x.putPacketBuffer(packetBuffer)
			continue
		}

		x.logRecvDebug(0, packets, n, fd)

		packetsCount.Inc()
		nBytes.Add(float64(n))

		wf = x.captureToFileIfEnabled(wf, (*packetBuffer)[:n], 0)

		x.handOff(packetCh, tracker, packetBuffer, n, fd)

		x.maybeForceGC(packets)
	}
}

// netlinkDecoder deserializes packets from packetCh until it's closed,
// then exits. id is stamped on the records as NetlinkerId; label is the
// metrics function label.
func (x *XTCP) netlinkDecoder(ctx context.Context, wg *sync.WaitGroup, packetCh <-chan dumpPacket, nsName *string, inode uint64, fd int, id uint32, label string) {

	defer wg.Done()

	m := newDecodeMetrics(x.pC, x.pH, x.config.DebugPrometheus)
	records := x.pC.WithLabelValues(label, "p", "count")

	packets := 0
	for p := range packetCh {

		b := (*p.buf)[:p.n]

		if x.decodeHook != nil {
			x.decodeHook(fd, b)
		}

		n, errD := x.Deserialize(
			ctx,
			DeserializeArgs{
				ns:             nsName,
				fd:             fd,
				inode:          inode,
				NLPacket:       &b,
				xtcpRecordPool: &x.xtcpRecordPool,
				nlhPool:        &x.nlhPool,
				rtaPool:        &x.rtaPool,
				pC:             x.pC,
				pH:             x.pH,
				m:              m,
				id:             id,
				keep:           p.keep,
			})
		if errD != nil {
			x.pC.WithLabelValues(label, "ParseNLPacket", "error").Inc()
		} else {
			records.Add(float64(n))
			x.logProcessedDebug(id, packets, p.n, n, fd)
		}

		x.putPacketBuffer(p.buf)

		// Counted even when Deserialize failed: the packet is finished
		// with either way, and the dump's done must not wait on it.
		x.packetDecoded(p.dump, fd)
		packets++
	}
}

// packetDecoded counts one decoded packet of dump d and signals done for
// fd if it was the dump's last (see dumpState).
func (x *XTCP) packetDecoded(d *dumpState, fd int) {
	if d.decoded.Add(1) == d.total.Load() && d.signaled.CompareAndSwap(false, true) {
		x.signalNetlinkerDone(fd)
	}
}

// packetHasDone reports whether a netlink packet contains an NLMSG_DONE
// message; see packetScan.
func packetHasDone(b []byte) bool {
	done, _ := packetScan(b, nil, 0, 0)
	return done
}

// packetScan walks a netlink packet's message headers without decoding the
// bodies, reporting whether it holds NLMSG_DONE and how many inet_diag
// records come before it. A header whose nlmsg_len is shorter than a header
// stops the walk, like Deserialize, so a malformed packet can't loop
// forever.
//
// own is the own-listener filter's endpoint set (nil: off), with
// selfInode/netnsInode its namespace gate — the same predicate the decoder
// applies (recordIsOwnListener), on the raw bytes, so a record dropped one
// side is not counted the other. A record whose message is not dropped is
// counted: it uses up -maxRecordsPerNetns.
func packetScan(b []byte, own *selfListenerSet, selfInode, netnsInode uint64) (done bool, records int) {
	for off := 0; off+xtcpnl.NlMsgHdrSizeCst <= len(b); {
		switch binary.LittleEndian.Uint16(b[off+4 : off+6]) {
		case xtcpnl.NlMsgHdrTypeDoneCst:
			return true, records
		case xtcpnl.NlMsgHdrTypeInetDiagCst:
			if !packetRecordIsOwn(b[off:], own, selfInode, netnsInode) {
				records++
			}
		}
		l := int(binary.LittleEndian.Uint32(b[off : off+4]))
		if l < xtcpnl.NlMsgHdrSizeCst {
			return false, records
		}
		off += nlmsgAlign(l)
	}
	return false, records
}

// inetDiagPortsOffCst is where inet_diag_sockid's big-endian sport and dport
// start in a netlink message: the header, then the family, state, timer and
// retrans bytes of inet_diag_msg.
const inetDiagPortsOffCst = xtcpnl.NlMsgHdrSizeCst + 4

// inetDiagSrcOffCst/inetDiagDstOffCst are where idiag_src/idiag_dst's
// 16-byte arrays start: after the header's family/state/timer/retrans and
// the two ports.
const (
	inetDiagSrcOffCst = inetDiagPortsOffCst + 4
	inetDiagDstOffCst = inetDiagPortsOffCst + 20
)

// packetRecordIsOwn reports whether the inet_diag message at the start of m
// is a record the decoder's own-listener filter drops, running the shared
// predicate (#435) on the raw bytes so the cap and the output cannot drift.
// The family, ports and addresses are read at the same offsets, and in the
// same byte order, as DeserializeInetDiagMsgXTCP.
//
// The full 72-byte body must be in the buffer for ANY match, wildcard
// ports included: the decoder keeps a shorter message as truncated
// (truncatedInetDiagMsg counts it toward keep), so matching on its ports
// alone would not count a record the decoder keeps. A claimed nlmsg_len
// below the ports is conservatively not a match — the decoder would still
// parse a full body present in the buffer, but a header that short cannot
// carry one.
func packetRecordIsOwn(m []byte, own *selfListenerSet, selfInode, netnsInode uint64) bool {
	if own == nil || len(m) < xtcpnl.NlMsgHdrSizeCst+xtcpnl.InetDiagMsgSizeCst ||
		int(binary.LittleEndian.Uint32(m[0:4])) < inetDiagPortsOffCst+4 {
		return false
	}
	sport := uint32(binary.BigEndian.Uint16(m[inetDiagPortsOffCst:]))
	dport := uint32(binary.BigEndian.Uint16(m[inetDiagPortsOffCst+2:]))
	return recordIsOwnListener(own, selfInode, netnsInode,
		uint32(m[xtcpnl.NlMsgHdrSizeCst]),
		m[inetDiagSrcOffCst:inetDiagSrcOffCst+16],
		m[inetDiagDstOffCst:inetDiagDstOffCst+16],
		sport, dport)
}

// nlmsgAlign rounds a netlink message length up to NLMSG_ALIGNTO (4).
func nlmsgAlign(l int) int {
	return (l + nlmsgAlignToCst - 1) &^ (nlmsgAlignToCst - 1)
}

// putPacketBuffer restores the slice header to full capacity before
// returning it to the pool. (*packetBuffer)[:0] would Put a zero-length
// slice — a later Get would call syscall.Recvfrom on it, which panics on
// &p[0] when len(p)==0. handleRecvCQE (netlinker_iouring.go) also
// restores cap on Get as a defensive measure.
func (x *XTCP) putPacketBuffer(packetBuffer *[]byte) {
	*packetBuffer = (*packetBuffer)[:cap(*packetBuffer)]
	x.packetBufferPool.Put(packetBuffer)
}
