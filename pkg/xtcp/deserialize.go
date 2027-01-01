package xtcp

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"github.com/randomizedcoder/xtcp2/pkg/xsync"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

var (
	ErrParseDeserializeNlMsgHdr       = errors.New("Deserialize DeserializeNlMsgHdr error")
	ErrParseDeserializeNLHTypeUnknown = errors.New("Deserialize nlh.Type unknown error")
)

type DeserializeArgs struct {
	ns             *string
	fd             int
	inode          uint64
	NLPacket       *[]byte
	xtcpRecordPool *xsync.Pool[*xtcp_flat_record.XtcpFlatRecord]
	nlhPool        *xsync.Pool[*xtcpnl.NlMsgHdr]
	rtaPool        *xsync.Pool[*xtcpnl.RTAttr]
	pC             *prometheus.CounterVec
	pH             *prometheus.SummaryVec
	// m holds the decoder's metric handles; nil looks them up per call.
	m  *decodeMetrics
	id uint32
	// keep is how many inet_diag records of this packet to keep under
	// -maxRecordsPerNetns (see dumpTracker.assign); 0 keeps them all.
	keep int
}

func (x *XTCP) Deserialize(ctx context.Context, d DeserializeArgs) (n uint64, err error) {

	if d.m == nil {
		d.m = newDecodeMetrics(d.pC, d.pH, x.config.DebugPrometheus)
	}
	startTime := time.Now()
	defer func() {
		d.m.complete.Observe(time.Since(startTime).Seconds())
	}()
	d.m.start.Inc()

	var startPollTime time.Time
	if s, ok := x.pollTime.Load(d.fd); ok {
		if t, isTime := s.(time.Time); isTime {
			startPollTime = t
		}
	} else {
		// pollTime entry missing — typically a race after nsDelete
		// (bug 68 cleans up pollTime on delete; an in-flight netlinker
		// can still hand a final packet to Deserialize). Fall back to
		// time.Now() rather than the zero value of time.Time, whose
		// UnixNano() is ~-6.2e19 ns (year 1 AD) and produces records
		// with a HUGE negative timestamp.
		d.pC.WithLabelValues("Deserialize", "pollTime", "error").Inc()
		startPollTime = time.Now()
	}

	// True epoch nanoseconds, stamped verbatim from the poll time. Earlier
	// this divided by 1e9 (yielding fractional epoch SECONDS in a float64),
	// which quietly served the ClickHouse numeric-DateTime64 path but made
	// the field name/type a lie and collapsed the derived Parquet event_date
	// to 1970-01-01. The ClickHouse MV now compensates with
	// fromUnixTimestamp64Nano, so records carry honest int64 nanoseconds.
	timestampNs := startPollTime.UnixNano()

	offset := 0
	length := 0
	end := len(*d.NLPacket)

	if x.debugLevel > 10 {
		log.Printf("Deserialize n:%d, offset:%d, end:%d", n, offset, end)
	}

	kept := 0
	for n = 0; offset < end; n++ {

		d.m.record.msg()

		// Safety net before slicing: if the remaining buffer is shorter than
		// a netlink header, the packet is truncated. DeserializeNlMsgHdr
		// below would already return ErrNlMsgHdrSmall, but the slice
		// expression that feeds it would panic with "slice bounds out of
		// range" first. Reject cleanly so a malformed kernel response (or
		// adversarial input) can't crash the daemon.
		if end-offset < xtcpnl.NlMsgHdrSizeCst {
			d.pC.WithLabelValues("Deserialize", "truncatedAtHeader", "error").Inc()
			return n, ErrParseDeserializeNlMsgHdr
		}

		if x.config.Modulus != 1 {
			if n%x.config.Modulus != 1 {
				d.m.cont.Inc()
				continue
			}
		}

		nlPacketStartTime := d.m.record.now()
		xtcpRecord := x.xtcpRecordPool.Get()

		xtcpRecord.Hostname = x.hostname
		// Record format provenance. schema_version is stamped unconditionally (not
		// best-effort) so per-version routing is reliable; daemon_version carries
		// the -ldflags build string for debugging which binary produced a row.
		xtcpRecord.SchemaVersion = XtcpFlatRecordSchemaVersion
		xtcpRecord.DaemonVersion = x.config.DaemonVersion
		// Which collector and kernel produced the row (fields 3 and 4): "linux"
		// here, and uname's release. xtcp2-mac stamps "darwin" the same way, so
		// the tables both write to can be split by source.
		xtcpRecord.Platform, xtcpRecord.KernelVersion = platformName, x.kernelVersion
		// Constant-per-instance identity. These are set from config here (they
		// were previously accepted into config but never stamped onto records).
		// String assignment copies only the header, so this is cheap in the
		// per-socket hot loop; Parquet/ClickHouse dictionary-compress the
		// constant columns to ~nothing.
		xtcpRecord.Label = x.config.Label
		xtcpRecord.Tag = x.config.Tag
		xtcpRecord.Location = x.config.Location
		xtcpRecord.TimestampNs = timestampNs
		// netns is the best-effort human name; netns_inode is the stable
		// identity (nsfs inode) of the namespace this socket lives in. The
		// name is threaded by pointer from the netlinker; the inode is passed
		// alongside (see DeserializeArgs.inode).
		xtcpRecord.Netns = *d.ns
		xtcpRecord.NetnsInode = d.inode
		xtcpRecord.RecordCounter = n
		xtcpRecord.SocketFd = uint64(d.fd)
		xtcpRecord.NetlinkerId = uint64(d.id)

		nlh := d.nlhPool.Get()

		length = xtcpnl.NlMsgHdrSizeCst
		if _, errD := xtcpnl.DeserializeNlMsgHdr((*d.NLPacket)[offset:offset+length], nlh); errD != nil {
			d.pC.WithLabelValues("Deserialize", "DeserializeNlMsgHdr", "error").Inc()
			// Both pool buffers were Get'd above; return them before
			// bailing out so a long-running daemon doesn't slowly drain
			// the pools on every malformed-packet recovery.
			d.nlhPool.Put(nlh)
			d.xtcpRecordPool.Put(xtcpRecord)
			return n, ErrParseDeserializeNlMsgHdr
		}
		offset += length

		if nlh.Type == xtcpnl.NlMsgHdrTypeDoneCst {
			// The done signal is the decoder's job, once the dump's last
			// packet is decoded (dumpState in netlinker.go); the packet
			// holding NLMSG_DONE may not be the last to finish.
			d.nlhPool.Put(nlh)
			d.xtcpRecordPool.Put(xtcpRecord)
			return n, nil
		}

		if nlh.Type != xtcpnl.NlMsgHdrTypeInetDiagCst {
			advance, ok := x.skipUnknownNlmsg(d, nlh, offset, end)
			d.nlhPool.Put(nlh)
			d.xtcpRecordPool.Put(xtcpRecord)
			if !ok {
				return n, nil
			}
			offset = advance
			continue
		}

		if d.keep != 0 && kept == d.keep {
			// Past -maxRecordsPerNetns: skip the body undecoded.
			var ok bool
			if offset, ok = skipRecordBody(&d, xtcpRecord, nlh, offset, end); !ok {
				return n, nil
			}
			continue
		}
		// kept counts toward keep only the records processInetDiagRecord
		// keeps: an own-listener record (#342) is dropped, as the
		// receiver's packetScan did not count it either.
		offset = x.processInetDiagRecord(ctx, d, xtcpRecord, nlh, offset, n, &kept)
		d.nlhPool.Put(nlh)
		d.m.record.done(nlPacketStartTime)
	}
	return n, nil
}

// skipRecordBody returns rec and nlh to their pools and the offset past
// nlh's body, for a record dropped by -maxRecordsPerNetns. A length that
// would rewind or overrun reports !ok, ending the packet, as for an unknown
// message.
func skipRecordBody(d *DeserializeArgs, rec *xtcp_flat_record.XtcpFlatRecord, nlh *xtcpnl.NlMsgHdr, offset, end int) (int, bool) {
	bodyLen := int(nlh.Len) - xtcpnl.NlMsgHdrSizeCst
	d.xtcpRecordPool.Put(rec)
	d.nlhPool.Put(nlh)
	if bodyLen < 0 || offset+bodyLen > end {
		return 0, false
	}
	return offset + bodyLen, true
}

// processInetDiagRecord parses the InetDiagMsg body + its attributes
// into xtcpRecord, fans the populated record out to the gRPC stream
// service, and ships it through the configured destination. Returns
// the new offset after consuming the message body. It adds one to *kept
// unless the own-listener filter (#342) dropped the record.
//
// All slice operations on d.NLPacket are bounded against len(*d.NLPacket)
// and against nlh.Len. A malformed (or adversarial) netlink message that
// claims a larger body than the buffer holds — or claims a body smaller
// than InetDiagMsgSizeCst — must produce a clean error return rather
// than a slice-bounds-out-of-range panic that would crash the daemon.
func (x *XTCP) processInetDiagRecord(
	ctx context.Context,
	d DeserializeArgs,
	xtcpRecord *xtcp_flat_record.XtcpFlatRecord,
	nlh *xtcpnl.NlMsgHdr,
	offset int,
	n uint64,
	kept *int,
) int {
	bufEnd := len(*d.NLPacket)
	length := xtcpnl.InetDiagMsgSizeCst
	if offset+length > bufEnd {
		// Truncated inet-diag header — skip the rest of the buffer
		// instead of panicking on the slice expression below.
		d.pC.WithLabelValues("Deserialize", "truncatedInetDiagMsg", "error").Inc()
		*kept++
		return bufEnd
	}
	if ierr := xtcpnl.DeserializeInetDiagMsgXTCP((*d.NLPacket)[offset:offset+length], xtcpRecord); ierr != nil {
		d.pC.WithLabelValues("Deserialize", "DeserializeInetDiagMsgXTCP", "error").Inc()
	}
	offset += length

	// nlh.Len <= NlMsgHdrSizeCst+InetDiagMsgSizeCst → no attributes.
	// nlh.Len lying about a larger length than the buffer holds →
	// clamp to the buffer end so DeserializeAttributes can't read OOB.
	attrLen := int(nlh.Len) - xtcpnl.NlMsgHdrSizeCst - xtcpnl.InetDiagMsgSizeCst
	if attrLen < 0 {
		d.pC.WithLabelValues("Deserialize", "inetDiagNlhLenTooSmall", "error").Inc()
		attrLen = 0
	}
	if offset+attrLen > bufEnd {
		d.pC.WithLabelValues("Deserialize", "inetDiagNlhLenOverflow", "error").Inc()
		attrLen = bufEnd - offset
	}

	// #342/#435: the attack's own sockets are telemetry — an unprivileged
	// co-tenant connecting to a published listener multiplied record volume
	// ~149x with ~4K idle conns, because every attack socket is itself a
	// record (both sides of each conn: the accepted socket in this
	// daemon's namespace, the client-side mirror in the attacker's tracked
	// namespace, and the TIME_WAIT churn both leave behind). Drop records
	// whose endpoints are the daemon's own listeners — the local endpoint in
	// this daemon's own namespace (the listener and its accepted sockets),
	// or the remote endpoint in any namespace (the client-side mirror; a
	// wildcard bind matches on the port, as NAT rewrites peer addresses) —
	// before attributes and enrichment; the record returns to its pool
	// undecoded, and the offset still advances past the whole body so the
	// dump's remaining records are unaffected. Opt back in with
	// report_own_listener_sockets (SetSelfListenerEndpoints registered
	// nothing when the daemon has no TCP listeners, so the filter is a
	// no-op there). Counted in ownListenerDrop; the receiver's packetScan
	// runs the same predicate so the record cap agrees.
	if x.dropOwnListenerRecord(xtcpRecord) {
		recycleRecord(xtcpRecord)
		x.xtcpRecordPool.Put(xtcpRecord)
		d.m.ownListenerDrop.Inc()
		return offset + attrLen
	}

	*kept++

	x.DeserializeAttributes(DeserializeAttributesArgs{
		NLPacket:   d.NLPacket,
		xtcpRecord: xtcpRecord,
		rtaPool:    d.rtaPool,
		pC:         d.pC,
		pH:         d.pH,
		id:         d.id,
		offset:     offset,
		end:        offset + attrLen,
	})
	offset += attrLen

	// Best-effort metadata enrichment: static per-boot uplink NIC/LLDP columns
	// plus per-namespace container labels (Docker Engine API, keyed by netns
	// inode) and opt-in nsid. All O(1) and no-op when their enricher is off.
	x.applyEnrichment(xtcpRecord)
	if x.treatmentStamp != nil {
		x.treatmentStamp(xtcpRecord)
	}

	// Fallback container resolution from the socket's cgroup id (populated by
	// DeserializeAttributes above). Only runs when the Docker index didn't
	// already identify the container — e.g. host-net container sockets that
	// carry a container cgroup but no distinct netns inode. O(1) cached lookup;
	// empty when the resolver is disabled or the cgroup isn't a container.
	if xtcpRecord.ContainerId == "" && x.cgroupResolver != nil && xtcpRecord.InetDiagCgroupId != 0 {
		xtcpRecord.ContainerId, xtcpRecord.ContainerRuntime = x.cgroupResolver.Resolve(xtcpRecord.InetDiagCgroupId)
	}

	if x.debugLevel > 1000 {
		log.Printf("Deserialize n:%d envelope append", n)
	}

	x.flatRecordServiceSend(xtcpRecord)

	// ProtobufList: record is owned by currentEnvelope until flushEnvelope
	// at cycle end marshals and pool-returns it. The mutex serializes
	// appends from N×K parallel decoders (one per netns × Netlinkers).
	// A nil currentEnvelope means a terminal flush has already run
	// (shutdown or poll_timeout; see flushEnvelope); return the record to
	// its pool so it doesn't leak.
	//
	// Size-cap safety valves: row count (primary, cheap, predictable)
	// + a byte cap (secondary safety net for pathological per-record
	// sizes). Whichever trips first triggers an early flush so the
	// next append lands in a fresh envelope. The byte total is tracked
	// incrementally — each append adds the row's exact wire contribution
	// (envelopeRowBytes) to x.currentEnvelopeBytes — so both checks are
	// O(1) per append (no proto.Size walk over the whole envelope).
	x.envelopeMu.Lock()
	if x.currentEnvelope == nil {
		x.envelopeMu.Unlock()
		d.m.envelopePostFlushDrop.Inc()
		recycleRecord(xtcpRecord)
		x.xtcpRecordPool.Put(xtcpRecord)
		return offset
	}
	x.currentEnvelope.Row = append(x.currentEnvelope.Row, xtcpRecord)
	x.currentEnvelopeBytes += envelopeRowBytes(xtcpRecord)
	rowCount := len(x.currentEnvelope.Row)
	rowThreshold := int(x.config.EnvelopeFlushThresholdRows)
	if rowThreshold == 0 {
		rowThreshold = EnvelopeFlushThresholdRowsCst
	}
	byteThreshold := int(x.config.EnvelopeFlushThresholdBytes)
	if byteThreshold == 0 {
		byteThreshold = EnvelopeFlushThresholdBytesCst
	}
	flushReason := ""
	if rowCount >= rowThreshold {
		flushReason = "rows_cap"
	} else if x.currentEnvelopeBytes > byteThreshold {
		flushReason = "size_cap"
	}
	x.envelopeMu.Unlock()
	d.m.envelopeAppend.Inc()

	if flushReason != "" {
		x.flushEnvelope(ctx, flushReason)
	}

	return offset
}

// signalNetlinkerDone emits the per-fd "dump complete" event the poller
// is waiting for. Tries a non-blocking send first so we can count
// instances where the channel is saturated, then falls back to the
// blocking send to preserve at-least-once delivery.
func (x *XTCP) signalNetlinkerDone(fd int) {
	select {
	case x.netlinkerDoneCh <- netlinkerDone{fd: fd, t: time.Now()}:
	default:
		x.pC.WithLabelValues("Deserialize", "netlinkerDoneCh", "error").Inc()
		x.netlinkerDoneCh <- netlinkerDone{fd: fd, t: time.Now()}
	}
}

// skipUnknownNlmsg advances `offset` past a non-InetDiag message body
// (NLMSG_NOOP=1, NLMSG_ERROR=2, NLMSG_OVERRUN=4, or any vendor/firewall
// message the kernel interleaves). nlh.Len covers header + payload;
// the header has already been consumed, so the body length is
// `nlh.Len - 16`. Returns (newOffset, true) on success or (0, false)
// when the declared length would either rewind the cursor or overrun
// the buffer — both of which would otherwise lead to an infinite loop
// or a panic. The caller releases pool resources in either case.
func (x *XTCP) skipUnknownNlmsg(d DeserializeArgs, nlh *xtcpnl.NlMsgHdr, offset, end int) (int, bool) {
	d.pC.WithLabelValues("Deserialize", "skipUnknownType", "count").Inc()
	if x.debugLevel > 10 {
		log.Printf("Deserialize skipping nlh.Type:%d nlh.Len:%d offset:%d end:%d",
			nlh.Type, nlh.Len, offset, end)
	}
	bodyLen := int(nlh.Len) - xtcpnl.NlMsgHdrSizeCst
	if bodyLen < 0 || offset+bodyLen > end {
		d.pC.WithLabelValues("Deserialize", "skipUnknownTypeBadLen", "error").Inc()
		return 0, false
	}
	return offset + bodyLen, true
}

// ZeroXTCPCongRecord will zero out the congestion algorithm specific fields
// We need to do this because these won't get over written each time
func (x *XTCP) ZeroXTCPCongRecord(xtcpRecord *xtcp_flat_record.XtcpFlatRecord) {
	// func (x *XTCP) ZeroXTCPCongRecord(xtcpRecord *xtcp_flat_record.Envelope_XtcpFlatRecord) {
	if zeroer, ok := x.xtcpRecordZeroizer[xtcpRecord.InetDiagCongEnum]; ok {
		zeroer(xtcpRecord)
	}
}

type DeserializeAttributesArgs struct {
	NLPacket   *[]byte
	xtcpRecord *xtcp_flat_record.XtcpFlatRecord
	// xtcpRecord *xtcp_flat_record.Envelope_XtcpFlatRecord
	rtaPool *xsync.Pool[*xtcpnl.RTAttr]
	pC      *prometheus.CounterVec
	pH      *prometheus.SummaryVec
	id      uint32
	offset  int
	end     int
}

func (x *XTCP) DeserializeAttributes(d DeserializeAttributesArgs) {

	// Prometheus counters ended up using a lot of CPU, so don't bother
	// startTime := time.Now()
	// defer func() {
	// 	d.pH.WithLabelValues("Deserialize", "complete", "count").Observe(time.Since(startTime).Seconds())
	// }()
	// d.pC.WithLabelValues("Deserialize", "start", "count").Inc()

	bufEnd := len(*d.NLPacket)
	for j := 0; d.offset < d.end; j++ {

		// Each RTAttr is at least RTAttrSizeCst (4) bytes. If less than
		// that remains in this attributes section — or in the buffer
		// generally — the next slice would panic. Stop the loop and
		// count the truncation so it's visible in metrics.
		if d.offset+xtcpnl.RTAttrSizeCst > d.end ||
			d.offset+xtcpnl.RTAttrSizeCst > bufEnd {
			d.pC.WithLabelValues("DeserializeAttributes", "truncatedRTAttrHeader", "error").Inc()
			return
		}

		rta := d.rtaPool.Get()

		length := xtcpnl.RTAttrSizeCst
		_, errD := xtcpnl.DeserializeRTAttr((*d.NLPacket)[d.offset:d.offset+length], rta)
		if errD != nil {
			// Don't log.Fatal — that would crash the daemon on a single
			// malformed attribute. Count the error and stop parsing
			// this attribute block; the next inet-diag record can still
			// proceed cleanly.
			d.pC.WithLabelValues("DeserializeAttributes", "DeserializeRTAttr", "error").Inc()
			d.rtaPool.Put(rta)
			return
		}
		d.offset += length

		// rta.Len lying about a payload smaller than the 4-byte RTAttr
		// header → negative attribute body length. Stop here rather
		// than slicing with a negative bound.
		bodyLen := int(rta.Len) - xtcpnl.RTAttrSizeCst + xtcpnl.FourByteAlignPadding(int(rta.Len))
		if bodyLen < 0 {
			d.pC.WithLabelValues("DeserializeAttributes", "rtaLenTooSmall", "error").Inc()
			d.rtaPool.Put(rta)
			return
		}
		// rta.Len lying about a payload larger than the buffer holds →
		// the slice would extend OOB. Clamp to the buffer end.
		end := d.offset + bodyLen
		if end > d.end || end > bufEnd {
			d.pC.WithLabelValues("DeserializeAttributes", "rtaLenOverflow", "error").Inc()
			if d.end < bufEnd {
				end = d.end
			} else {
				end = bufEnd
			}
		}
		if aerr := x.DeserializeAttribute(DeserializeAttributeArgs{
			Type:       int(rta.Type),
			buf:        (*d.NLPacket)[d.offset:end],
			xtcpRecord: d.xtcpRecord,
			pC:         d.pC,
			pH:         d.pH,
		}); aerr != nil {
			// A per-attribute deserializer reported a problem. Today the
			// deserializers always return nil, but surface it rather than
			// swallow it: count + log and keep parsing the next attribute
			// so one bad TLV doesn't drop the whole record.
			d.pC.WithLabelValues("DeserializeAttributes", "attribute", "error").Inc()
			if x.debugLevel > 100 {
				log.Printf("DeserializeAttributes attribute type %d: %v", rta.Type, aerr)
			}
		}

		d.offset += bodyLen
		// Same overflow could push d.offset past d.end on the next
		// iteration's slice; loop condition catches that.

		d.rtaPool.Put(rta)
	}
}

type DeserializeAttributeArgs struct {
	Type       int
	buf        []byte
	xtcpRecord *xtcp_flat_record.XtcpFlatRecord
	// xtcpRecord *xtcp_flat_record.Envelope_XtcpFlatRecord
	pC *prometheus.CounterVec
	pH *prometheus.SummaryVec
}

func (x *XTCP) DeserializeAttribute(d DeserializeAttributeArgs) error {

	// Prometheus counters ended up using a lot of CPU, so don't bother
	// startTime := time.Now()
	// defer func() {
	// 	pH.WithLabelValues("DeserializeAttribute", x.RTATypeDeserializerStr[Type], "count").Observe(time.Since(startTime).Seconds())
	// }()
	// pC.WithLabelValues("DeserializeAttribute", x.RTATypeDeserializerStr[Type], "count").Inc()

	if Deserializer, ok := x.RTATypeDeserializer[d.Type]; ok {
		if derr := Deserializer(d.buf, d.xtcpRecord); derr != nil {
			d.pC.WithLabelValues("DeserializeAttribute", "deserializer", "error").Inc()
			if x.debugLevel > 100 {
				log.Printf("DeserializeAttribute type %d deserializer: %v", d.Type, derr)
			}
			return derr
		}
		return nil
	}

	if x.debugLevel > 1000 {
		log.Printf("DeserializeAttribute skipping:%d", d.Type)
	}

	return nil
}
