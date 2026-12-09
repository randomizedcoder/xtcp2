package xtcp

import (
	"context"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"github.com/randomizedcoder/xtcp2/pkg/xsync"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

// frStreamBuffer bounds one FlatRecords/PollFlatRecords stream's queued
// responses. A full buffer means the consumer stopped reading (or reads
// slower than the decode fleet produces — issue #337): flatRecordServiceSend
// drops the record and counts it instead of blocking the decode hot path,
// which pre-fix serialized every decoder behind the slowest stream's
// HTTP/2 flow-control window (rt-11-3: one never-reading stream took the
// catcher 1993 → 0 lines/6 s fleet-wide; rt-4-4: four 1-msg/30 s readers
// collapsed it to exactly their paced reads).
const frStreamBuffer = 1024

type xtcpFlatRecordService struct {
	xtcp_flat_record.UnimplementedXTCPFlatRecordServiceServer

	ctx context.Context

	// FlatRecordsClients maps each open FlatRecords stream to its delivery
	// channel (buffered frStreamBuffer): flatRecordServiceSend enqueues
	// non-blocking (drop-on-full), and the handler's drain loop is the
	// stream's single sender (#337's decoupled fan-out — the pre-fix value
	// was a per-stream send mutex the decode hot path locked across the
	// blocking Send).
	FlatRecordsClients sync.Map
	frStoreCount       atomic.Uint64
	frDeleteCount      atomic.Uint64

	// PollFlatRecordsClients: the same shape for poll streams.
	PollFlatRecordsClients sync.Map
	pfrStoreCount          atomic.Uint64
	pfrDeleteCount         atomic.Uint64

	// sendCounts is the XTCP-family (xtcp_counts) CounterVec so the
	// drain-side flatRecordServiceSend series stay in the documented family
	// (docs/metrics.md); the fan-out's counters were always there, and the
	// sends moved into the handlers with #337's decoupled fan-out.
	sendCounts *prometheus.CounterVec

	FlatRecordsResponsePool *xsync.Pool[*xtcp_flat_record.FlatRecordsResponse]

	pollRequestCh *chan struct{}

	pC *prometheus.CounterVec
	pH *prometheus.SummaryVec

	debugLevel uint32
}

// NewXtcpFlatRecordService builds the gRPC FlatRecordService. The reg
// argument is the prometheus.Registerer the service's CounterVec +
// SummaryVec are registered into; pass nil to use
// prometheus.DefaultRegisterer (the production default). Tests inject a
// fresh prometheus.NewRegistry() so the constructor can be called more
// than once per process.
func NewXtcpFlatRecordService(ctx context.Context, reg prometheus.Registerer, pollRequestCh *chan struct{}, sendCounts *prometheus.CounterVec, debugLevel uint32) *xtcpFlatRecordService {

	s := new(xtcpFlatRecordService)

	s.debugLevel = debugLevel
	s.ctx = ctx

	s.FlatRecordsResponsePool = xsync.NewPool(func() *xtcp_flat_record.FlatRecordsResponse {
		return new(xtcp_flat_record.FlatRecordsResponse)
	})

	s.pollRequestCh = pollRequestCh
	if sendCounts == nil {
		// Tests (and any non-XTCP embedding) may omit the XTCP-family vec;
		// the drain-side flatRecordServiceSend series then land in this
		// service's own family. Production always passes x.pC.
		sendCounts = s.pC
	}
	s.sendCounts = sendCounts

	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	factory := promauto.With(reg)

	s.pC = factory.NewCounterVec(
		prometheus.CounterOpts{
			Subsystem: "xtcp_record_grpc",
			Name:      promNameCounts,
			Help:      promHelpCounts,
		},
		promLabels,
	)

	s.pH = factory.NewSummaryVec(
		prometheus.SummaryOpts{
			Subsystem: "xtcp_record_grpc",
			Name:      promNameHistograms,
			Help:      promHelpHistograms,
			Objectives: map[float64]float64{
				0.1:  quantileError,
				0.5:  quantileError,
				0.99: quantileError,
			},
			MaxAge: summaryVecMaxAge,
		},
		promLabels,
	)

	return s
}

// FlatRecords is the GRPC handler.  This accepts the client,
// stores the pointer to the client's "stream" in the map, which allows
// other goroutines to send data on the stream.
// Then this goroutine just blocks waiting for the client to disconnect,
// or the context to be canceled()
func (s *xtcpFlatRecordService) FlatRecords(
	flatRecordsReq *xtcp_flat_record.FlatRecordsRequest,
	stream xtcp_flat_record.XTCPFlatRecordService_FlatRecordsServer) error {

	startTime := time.Now()
	defer func() {
		s.pH.WithLabelValues("FlatRecords", "complete", "count").Observe(time.Since(startTime).Seconds())
		s.pC.WithLabelValues("FlatRecords", "complete", "count").Inc()
	}()
	s.pC.WithLabelValues("FlatRecords", "start", "count").Inc()

	ctx := stream.Context()

	// The delivery channel: flatRecordServiceSend enqueues here (never
	// blocking — a stalled consumer must not backpressure the decode fleet,
	// issue #337) and THIS handler's drain loop is the stream's single
	// sender (gRPC forbids concurrent SendMsg; the pre-#337 design
	// serialized with a per-stream mutex ON the decode hot path — one
	// never-reading stream wedged every decoder: rt-11-3, catcher 1993 →
	// 0 lines/6 s).
	ch := make(chan *xtcp_flat_record.FlatRecordsResponse, frStreamBuffer)
	s.FlatRecordsClients.Store(&stream, ch)
	s.frStoreCount.Add(1)
	defer func() {
		s.FlatRecordsClients.Delete(&stream)
		s.frDeleteCount.Add(1)
	}()

	for {
		select {
		case <-s.ctx.Done():
			return nil
		case <-ctx.Done():
			return nil
		case resp := <-ch:
			if err := stream.Send(resp); err != nil {
				// A failed Send means the stream is gone: stop draining —
				// the deferred Delete removes it, the RPC ends, and the
				// queued responses still in ch are dropped (a dead
				// consumer's backlog is not worth an exit-time flush).
				s.sendCounts.WithLabelValues("flatRecordServiceSend", "frSend", "error").Inc()
				return nil
			}
			s.sendCounts.WithLabelValues("flatRecordServiceSend", "frSent", "count").Inc()
			// Safe to recycle: Send returned, so gRPC has finished with the
			// message (the record inside is a per-stream clone — the
			// original was pool-recycled the moment flatRecordServiceSend
			// returned).
			resp.XtcpFlatRecord = nil
			s.FlatRecordsResponsePool.Put(resp)
		}
	}
}

func (s *xtcpFlatRecordService) PollFlatRecords(
	stream grpc.BidiStreamingServer[xtcp_flat_record.PollFlatRecordsRequest, xtcp_flat_record.PollFlatRecordsResponse]) error {

	startTime := time.Now()
	defer func() {
		s.pH.WithLabelValues("PollFlatRecords", "complete", "count").Observe(time.Since(startTime).Seconds())
		s.pC.WithLabelValues("PollFlatRecords", "complete", "count").Inc()
	}()
	s.pC.WithLabelValues("PollFlatRecords", "start", "count").Inc()

	ctx := stream.Context()

	// The Recv goroutine: pokes the poller as requests arrive. It is
	// separate because the handler goroutine now drains the delivery
	// channel — gRPC allows one concurrent Recv and one Send per stream
	// (#337's decoupled fan-out; the pre-fix handler Recv-looped here while
	// the decode hot path held a per-stream mutex across the blocking Send).
	recvDone := make(chan struct{})
	go func() {
		defer close(recvDone)
		for {
			_, err := stream.Recv()
			s.pC.WithLabelValues("PollFlatRecords", "srv.Recv", "count").Inc()
			if err == io.EOF {
				s.pC.WithLabelValues("PollFlatRecords", "io.EOF", "count").Inc()
				if s.debugLevel > 10 {
					log.Println("PollFlatRecords io.EOF")
				}
				return
			}
			if err != nil {
				s.pC.WithLabelValues("PollFlatRecords", "srv.Recv", "error").Inc()
				if s.debugLevel > 10 {
					log.Printf("PollFlatRecords receive error %v", err)
				}
				return
			}
			// Buffered channel of size 2 — third in-flight poke would block
			// forever if the poller isn't draining (mid-shutdown, paused,
			// already-polling state). Non-blocking send so the Recv loop
			// stays responsive; observe both the stream ctx and the
			// service-level ctx so coalesced pokes don't wedge teardown.
			select {
			case *s.pollRequestCh <- struct{}{}:
			case <-ctx.Done():
				s.pC.WithLabelValues("PollFlatRecords", "ctxDone", "count").Inc()
				return
			case <-s.ctx.Done():
				s.pC.WithLabelValues("PollFlatRecords", "serverCtxDone", "count").Inc()
				return
			default:
				s.pC.WithLabelValues("PollFlatRecords", "chFull", "count").Inc()
			}
			if s.debugLevel > 10 {
				log.Printf("PollFlatRecords *s.pollRequestCh <- struct{}{}")
			}
		}
	}()

	// The delivery channel: flatRecordServiceSend enqueues non-blocking
	// (drop-on-full) and the drain loop below is this stream's single
	// sender — see the FlatRecords handler for the #337 rationale.
	ch := make(chan *xtcp_flat_record.PollFlatRecordsResponse, frStreamBuffer)
	s.PollFlatRecordsClients.Store(&stream, ch)
	s.pfrStoreCount.Add(1)
	defer func() {
		s.PollFlatRecordsClients.Delete(&stream)
		s.pfrDeleteCount.Add(1)
	}()

	// The drain loop — the handler goroutine is the stream's single sender.
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-ctx.Done():
			return ctx.Err()
		case <-recvDone:
			return nil
		case resp := <-ch:
			if err := stream.Send(resp); err != nil {
				// A failed Send means the stream is gone: stop draining —
				// the deferred Delete removes it, the RPC ends, and the
				// queued responses still in ch are dropped (a dead
				// consumer's backlog is not worth an exit-time flush).
				s.sendCounts.WithLabelValues("flatRecordServiceSend", "pfrSend", "error").Inc()
				return nil
			}
			s.sendCounts.WithLabelValues("flatRecordServiceSend", "pfrSent", "count").Inc()
		}
	}

}

// frMapCount is a small helper to determine the number
// of items in the FlatRecordsClients map
func (s *xtcpFlatRecordService) frMapCount() (count uint64) {
	store := s.frStoreCount.Load()
	deleted := s.frDeleteCount.Load()
	count = store - deleted
	if s.debugLevel > 1000 {
		log.Printf("frMapCount:%d", count)
	}
	return count
}

// pfrMapCount is a small helper to determine the number
// of items in the FlatRecordsClients map
func (s *xtcpFlatRecordService) pfrMapCount() (count uint64) {
	store := s.pfrStoreCount.Load()
	deleted := s.pfrDeleteCount.Load()
	count = store - deleted
	if s.debugLevel > 1000 {
		log.Printf("pfrMapCount:%d", count)
	}
	return count
}

// flatRecordServiceSend is called with a protobuf record, and does the grpc .Send()
// for each connected GRPC client
func (x *XTCP) flatRecordServiceSend(xtcpRecord *xtcp_flat_record.XtcpFlatRecord) {
	// func (x *XTCP) flatRecordServiceSend(xtcpRecord *xtcp_flat_record.Envelope_XtcpFlatRecord) {

	// Check if there are clients. This runs once per record, so with none
	// (the usual case) it returns before touching a metric: the start and
	// complete counts, the summary and its time.Now cost more than the
	// decode. They count sends to clients, not records. With no listener
	// serving gRPC there is no service and nothing to send to.
	if x.flatRecordService == nil {
		return
	}
	frClientCount := x.flatRecordService.frMapCount()
	pfrClientCount := x.flatRecordService.pfrMapCount()

	if x.debugLevel > 1000 {
		log.Printf("flatRecordServiceSend frClientCount:%d pfrClientCount:%d", frClientCount, pfrClientCount)
	}

	if frClientCount == 0 && pfrClientCount == 0 {
		if x.debugLevel > 1000 {
			log.Printf("flatRecordServiceSend no clients, frClientCount:%d pfrClientCount:%d", frClientCount, pfrClientCount)
		}
		return
	}

	startTime := time.Now()
	defer func() {
		x.pH.WithLabelValues("flatRecordServiceSend", "complete", "count").Observe(time.Since(startTime).Seconds())
		x.pC.WithLabelValues("flatRecordServiceSend", "complete", "count").Inc()
	}()
	x.pC.WithLabelValues("flatRecordServiceSend", "start", "count").Inc()

	// #337's decoupled fan-out: enqueue, never block. A queued entry must
	// own its record — the shared xtcpRecord is pool-recycled (or handed to
	// the envelope) the moment this function returns, and the drain-side
	// Send may still be queued behind the consumer's reads — so each stream
	// gets a proto.Clone in its own pooled response wrapper. The decoupling
	// is also the paced-reader fix (rt-4-4): delivery no longer couples to
	// the consumer's read rate — it drops on full instead.
	if frClientCount > 0 {
		x.flatRecordService.FlatRecordsClients.Range(func(k, v interface{}) bool {

			ch, ok := v.(chan *xtcp_flat_record.FlatRecordsResponse)
			if !ok {
				return true
			}
			resp := x.flatRecordService.FlatRecordsResponsePool.Get()
			// Reset the pooled response so its internal proto state (state,
			// sizeCache, unknownFields) is cleared from the previous send —
			// proto.Marshal trusts sizeCache for the on-wire byte count (the
			// bug-55 shape: partially-overwriting a recycled struct).
			resp.Reset()
			resp.XtcpFlatRecord = proto.Clone(xtcpRecord).(*xtcp_flat_record.XtcpFlatRecord)
			select {
			case ch <- resp:
				x.pC.WithLabelValues("flatRecordServiceSend", "frQueued", "count").Inc()
				if x.debugLevel > 1000 {
					log.Printf("flatRecordServiceSend frQueued")
				}
			default:
				// The consumer stalled: its buffer is full. Drop this record
				// (counted) — the decode hot path must never wait on
				// listener delivery (#337: one never-reading stream used to
				// wedge the whole decode fleet behind its HTTP/2 flow-control
				// window).
				x.pC.WithLabelValues("flatRecordServiceSend", "frDropped", "count").Inc()
				if x.debugLevel > 1000 {
					log.Printf("flatRecordServiceSend frDropped (buffer full)")
				}
				resp.XtcpFlatRecord = nil
				x.flatRecordService.FlatRecordsResponsePool.Put(resp)
			}
			return true
		})
	}

	if pfrClientCount > 0 {
		// PollFlatRecords streams take PollFlatRecordsResponse (not
		// FlatRecordsResponse) — PollFlatRecordsResponse.XtcpFlatRecord
		// mirrors FlatRecordsResponse, so we wrap the record the same way.
		// The response wrapper is a fresh allocation (as before #337): the
		// pfr side has no pool.
		x.flatRecordService.PollFlatRecordsClients.Range(func(k, v interface{}) bool {

			ch, ok := v.(chan *xtcp_flat_record.PollFlatRecordsResponse)
			if !ok {
				return true
			}
			pollResp := &xtcp_flat_record.PollFlatRecordsResponse{
				XtcpFlatRecord: proto.Clone(xtcpRecord).(*xtcp_flat_record.XtcpFlatRecord),
			}
			select {
			case ch <- pollResp:
				x.pC.WithLabelValues("flatRecordServiceSend", "pfrQueued", "count").Inc()
				if x.debugLevel > 1000 {
					log.Printf("flatRecordServiceSend pfrQueued")
				}
			default:
				x.pC.WithLabelValues("flatRecordServiceSend", "pfrDropped", "count").Inc()
				if x.debugLevel > 1000 {
					log.Printf("flatRecordServiceSend pfrDropped (buffer full)")
				}
			}
			return true
		})
	}

}
