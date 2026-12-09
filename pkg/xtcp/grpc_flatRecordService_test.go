package xtcp

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"github.com/randomizedcoder/xtcp2/pkg/xsync"
)

// newFlatRecordServiceFixture constructs an xtcpFlatRecordService
// directly with a per-test Prometheus registry, bypassing
// NewXtcpFlatRecordService's global promauto registration.
func newFlatRecordServiceFixture(t *testing.T) *xtcpFlatRecordService {
	t.Helper()
	reg := prometheus.NewRegistry()
	ch := make(chan struct{}, 1)
	s := &xtcpFlatRecordService{
		ctx:           context.Background(),
		pollRequestCh: &ch,
		pC: promauto.With(reg).NewCounterVec(
			prometheus.CounterOpts{Subsystem: "xtcp_grpc_fr_test",
				Name: promNameCounts, Help: "test"},
			promLabels,
		),
		pH: promauto.With(reg).NewSummaryVec(
			prometheus.SummaryOpts{Subsystem: "xtcp_grpc_fr_test",
				Name: promNameHistograms, Help: "test",
				Objectives: map[float64]float64{0.5: quantileError},
				MaxAge:     summaryVecMaxAge},
			promLabels,
		),
	}
	s.FlatRecordsResponsePool = xsync.NewPool(func() *xtcp_flat_record.FlatRecordsResponse {
		return new(xtcp_flat_record.FlatRecordsResponse)
	})
	// The drain loops count through sendVec: sendCounts nil (tests,
	// embeddings) falls back to the service's own vec at use time
	// (production passes x.pC — the xtcp_counts family; the lazy fallback
	// is itself PR #416 review P2's fix).
	// s.sendCounts stays nil on purpose.
	return s
}

// frMapCount = frStoreCount - frDeleteCount.
func TestFlatRecordService_frMapCount(t *testing.T) {
	s := newFlatRecordServiceFixture(t)
	if got := s.frMapCount(); got != 0 {
		t.Errorf("empty frMapCount = %d, want 0", got)
	}
	s.frStoreCount.Add(7)
	s.frDeleteCount.Add(2)
	if got := s.frMapCount(); got != 5 {
		t.Errorf("frMapCount = %d, want 5", got)
	}
}

// pfrMapCount = pfrStoreCount - pfrDeleteCount.
func TestFlatRecordService_pfrMapCount(t *testing.T) {
	s := newFlatRecordServiceFixture(t)
	if got := s.pfrMapCount(); got != 0 {
		t.Errorf("empty pfrMapCount = %d, want 0", got)
	}
	s.pfrStoreCount.Add(10)
	s.pfrDeleteCount.Add(3)
	if got := s.pfrMapCount(); got != 7 {
		t.Errorf("pfrMapCount = %d, want 7", got)
	}
}

// flatRecordServiceSend on an XTCP with zero registered clients
// follows the early-return path (frMapCount + pfrMapCount both 0).
// The function should not panic and should leave the record alone.
func TestFlatRecordServiceSend_noClients(t *testing.T) {
	reg := prometheus.NewRegistry()
	x := &XTCP{
		flatRecordService: newFlatRecordServiceFixture(t),
	}
	x.pC = promauto.With(reg).NewCounterVec(
		prometheus.CounterOpts{Subsystem: "xtcp_send_test",
			Name: promNameCounts, Help: "test"},
		promLabels,
	)
	x.pH = promauto.With(reg).NewSummaryVec(
		prometheus.SummaryOpts{Subsystem: "xtcp_send_test",
			Name: promNameHistograms, Help: "test",
			Objectives: map[float64]float64{0.5: quantileError},
			MaxAge:     summaryVecMaxAge},
		promLabels,
	)
	x.flatRecordServiceSend(&xtcp_flat_record.XtcpFlatRecord{Hostname: "h"})
	// No panic = pass.
}

// FlatRecords + PollFlatRecords streaming RPC tests via bufconn. The
// bufconn sub-package is anchored in the dependency graph via a blank
// import in bufconn_import.go so buildGoModule includes it in the Nix
// vendored source.

func setupBufconnServer(t *testing.T, s *xtcpFlatRecordService) (*grpc.ClientConn, func()) {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	xtcp_flat_record.RegisterXTCPFlatRecordServiceServer(srv, s)
	go func() {
		_ = srv.Serve(lis)
	}()
	dialer := func(_ context.Context, _ string) (net.Conn, error) {
		return lis.Dial()
	}
	conn, err := grpc.NewClient("passthrough://bufconn",
		grpc.WithContextDialer(dialer),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		_ = conn.Close()
		srv.Stop()
	}
	return conn, cleanup
}

func TestFlatRecords_bufconnCancelExits(t *testing.T) {
	srvSvc := newFlatRecordServiceFixture(t)
	conn, cleanup := setupBufconnServer(t, srvSvc)
	defer cleanup()

	client := xtcp_flat_record.NewXTCPFlatRecordServiceClient(conn)
	ctx, cancel := context.WithCancel(t.Context())
	stream, err := client.FlatRecords(ctx, &xtcp_flat_record.FlatRecordsRequest{})
	if err != nil {
		t.Fatalf("FlatRecords: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if got := srvSvc.frMapCount(); got != 1 {
		t.Errorf("frMapCount = %d, want 1 after open stream", got)
	}

	// While the stream is open, drive flatRecordServiceSend through the
	// FlatRecordsClients map — exercises the frClientCount > 0 path that
	// the no-clients tests skip.
	reg := prometheus.NewRegistry()
	x := &XTCP{flatRecordService: srvSvc}
	x.pC = promauto.With(reg).NewCounterVec(
		prometheus.CounterOpts{Subsystem: "xtcp_send_buf_test",
			Name: promNameCounts, Help: "test"},
		promLabels,
	)
	x.pH = promauto.With(reg).NewSummaryVec(
		prometheus.SummaryOpts{Subsystem: "xtcp_send_buf_test",
			Name: promNameHistograms, Help: "test",
			Objectives: map[float64]float64{0.5: quantileError},
			MaxAge:     summaryVecMaxAge},
		promLabels,
	)
	x.flatRecordServiceSend(&xtcp_flat_record.XtcpFlatRecord{Hostname: "via-stream"})

	// Verify the client received the record.
	if rerr := stream.RecvMsg(&xtcp_flat_record.FlatRecordsResponse{}); rerr != nil {
		t.Errorf("RecvMsg from stream: %v", rerr)
	}

	cancel()
	_, _ = stream.Recv()
	time.Sleep(50 * time.Millisecond)
	if got := srvSvc.frMapCount(); got != 0 {
		t.Errorf("frMapCount = %d, want 0 after close", got)
	}
}

func TestPollFlatRecords_bufconn(t *testing.T) {
	srvSvc := newFlatRecordServiceFixture(t)
	conn, cleanup := setupBufconnServer(t, srvSvc)
	defer cleanup()

	client := xtcp_flat_record.NewXTCPFlatRecordServiceClient(conn)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream, err := client.PollFlatRecords(ctx)
	if err != nil {
		t.Fatalf("PollFlatRecords: %v", err)
	}
	if err := stream.Send(&xtcp_flat_record.PollFlatRecordsRequest{}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if err := stream.CloseSend(); err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("CloseSend: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
}

// Same flow as TestPollFlatRecords_bufconn but with debugLevel>10 so the
// io.EOF + send-success log branches fire.
func TestPollFlatRecords_bufconnDebugLog(t *testing.T) {
	srvSvc := newFlatRecordServiceFixture(t)
	srvSvc.debugLevel = 20
	conn, cleanup := setupBufconnServer(t, srvSvc)
	defer cleanup()

	client := xtcp_flat_record.NewXTCPFlatRecordServiceClient(conn)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream, err := client.PollFlatRecords(ctx)
	if err != nil {
		t.Fatalf("PollFlatRecords: %v", err)
	}
	if err := stream.Send(&xtcp_flat_record.PollFlatRecordsRequest{}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if err := stream.CloseSend(); err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("CloseSend: %v", err)
	}
	time.Sleep(80 * time.Millisecond)
}

// flatRecordServiceSend pfrClients>0 path: open a PollFlatRecords
// bufconn stream so PollFlatRecordsClients has a registered entry,
// then fire flatRecordServiceSend. Exercises the previously-untested
// pfr send loop (which had a type-assertion bug that would have
// panicked — fixed in the same commit).
func TestFlatRecordServiceSend_pfrStream(t *testing.T) {
	srvSvc := newFlatRecordServiceFixture(t)
	srvSvc.debugLevel = 2000 // hit the pfrSend debug branch too
	conn, cleanup := setupBufconnServer(t, srvSvc)
	defer cleanup()

	client := xtcp_flat_record.NewXTCPFlatRecordServiceClient(conn)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream, err := client.PollFlatRecords(ctx)
	if err != nil {
		t.Fatalf("PollFlatRecords: %v", err)
	}
	if err := stream.Send(&xtcp_flat_record.PollFlatRecordsRequest{}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	time.Sleep(80 * time.Millisecond) // let the server-side Store complete
	if got := srvSvc.pfrMapCount(); got != 1 {
		t.Errorf("pfrMapCount = %d, want 1 after open stream", got)
	}

	// Drive flatRecordServiceSend; the pfrClients>0 branch fires and
	// wraps the record in a PollFlatRecordsResponse before sending.
	reg := prometheus.NewRegistry()
	x := &XTCP{flatRecordService: srvSvc}
	x.pC = promauto.With(reg).NewCounterVec(
		prometheus.CounterOpts{Subsystem: "xtcp_send_pfr_test",
			Name: promNameCounts, Help: "test"},
		promLabels,
	)
	x.pH = promauto.With(reg).NewSummaryVec(
		prometheus.SummaryOpts{Subsystem: "xtcp_send_pfr_test",
			Name: promNameHistograms, Help: "test",
			Objectives: map[float64]float64{0.5: quantileError},
			MaxAge:     summaryVecMaxAge},
		promLabels,
	)
	x.debugLevel = 2000
	x.flatRecordServiceSend(&xtcp_flat_record.XtcpFlatRecord{Hostname: "pfr-test"})

	// Verify the client receives the record on the stream.
	resp, rerr := stream.Recv()
	if rerr != nil {
		t.Errorf("Recv: %v", rerr)
	} else if resp.GetXtcpFlatRecord().GetHostname() != "pfr-test" {
		t.Errorf("hostname = %q, want pfr-test", resp.GetXtcpFlatRecord().GetHostname())
	}
}

// TestFlatRecordServiceSend_pfrConcurrent reproduces the production
// condition that the single-threaded tests never exercise: a PollFlatRecords
// stream held open while flatRecordServiceSend fires from many goroutines at
// once (in the daemon, one per parallel Netlinker — see
// ns_createNetlinkersAndStore.go / deserialize.go). gRPC forbids concurrent
// SendMsg on a single stream; without the per-stream send lock these racing
// sends corrupt the stream's HTTP/2 framing (flagged by `go test -race`) and
// records silently fail to arrive — the root cause of `xtcp2client -poll`
// delivering zero records. The client must receive every record and the run
// must be race-clean.
func TestFlatRecordServiceSend_pfrConcurrent(t *testing.T) {
	const senders = 64

	srvSvc := newFlatRecordServiceFixture(t)
	conn, cleanup := setupBufconnServer(t, srvSvc)
	defer cleanup()

	client := xtcp_flat_record.NewXTCPFlatRecordServiceClient(conn)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream, err := client.PollFlatRecords(ctx)
	if err != nil {
		t.Fatalf("PollFlatRecords: %v", err)
	}
	// Send one request so the server-side handler registers the stream in
	// PollFlatRecordsClients before we start broadcasting.
	if err := stream.Send(&xtcp_flat_record.PollFlatRecordsRequest{}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for srvSvc.pfrMapCount() != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("pfrMapCount = %d, want 1 after open stream", srvSvc.pfrMapCount())
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Receiver goroutine: count records the client actually receives.
	received := make(chan struct{}, senders)
	go func() {
		for {
			if _, rerr := stream.Recv(); rerr != nil {
				return
			}
			received <- struct{}{}
		}
	}()

	// An XTCP whose flatRecordServiceSend fans out to the open pfr stream.
	reg := prometheus.NewRegistry()
	x := &XTCP{flatRecordService: srvSvc}
	x.pC = promauto.With(reg).NewCounterVec(
		prometheus.CounterOpts{Subsystem: "xtcp_send_conc_test",
			Name: promNameCounts, Help: "test"},
		promLabels,
	)
	x.pH = promauto.With(reg).NewSummaryVec(
		prometheus.SummaryOpts{Subsystem: "xtcp_send_conc_test",
			Name: promNameHistograms, Help: "test",
			Objectives: map[float64]float64{0.5: quantileError},
			MaxAge:     summaryVecMaxAge},
		promLabels,
	)

	// Fire flatRecordServiceSend concurrently — the exact race the daemon
	// hits when many Netlinker goroutines deliver records at the same time.
	var wg sync.WaitGroup
	wg.Add(senders)
	for i := 0; i < senders; i++ {
		go func() {
			defer wg.Done()
			x.flatRecordServiceSend(&xtcp_flat_record.XtcpFlatRecord{Hostname: "conc"})
		}()
	}
	wg.Wait()

	// Every broadcast record must reach the client.
	got := 0
	timeout := time.After(5 * time.Second)
	for got < senders {
		select {
		case <-received:
			got++
		case <-timeout:
			t.Fatalf("received %d/%d records before timeout", got, senders)
		}
	}
}

// frMapCount + pfrMapCount debugLevel>1000 branches are gated by an
// extreme debug threshold; bumping s.debugLevel triggers them.
func TestFlatRecordService_mapCountDebugLog(t *testing.T) {
	s := newFlatRecordServiceFixture(t)
	s.debugLevel = 2000
	_ = s.frMapCount()
	_ = s.pfrMapCount()
}

// ───────────────────────────────────────────────────────────────────────
// #337 regression: the decoupled fan-out. flatRecordServiceSend enqueues
// (non-blocking, drop-on-full) and the handler goroutine is the single
// sender. Pre-fix, one stalled consumer's HTTP/2 flow-control window
// blocked the per-stream mutex the decode hot path held across Send —
// the whole decode fleet wedged (rt-11-3: catcher 1993 → 0 lines/6 s).
// ───────────────────────────────────────────────────────────────────────

// newXForFanOut builds an XTCP wired to the service fixture, for driving
// flatRecordServiceSend directly.
func newXForFanOut(t *testing.T, s *xtcpFlatRecordService) *XTCP {
	t.Helper()
	reg := prometheus.NewRegistry()
	x := &XTCP{flatRecordService: s}
	x.pC = promauto.With(reg).NewCounterVec(
		prometheus.CounterOpts{Subsystem: "xtcp_send_337_test",
			Name: promNameCounts, Help: "test"},
		promLabels,
	)
	x.pH = promauto.With(reg).NewSummaryVec(
		prometheus.SummaryOpts{Subsystem: "xtcp_send_337_test",
			Name: promNameHistograms, Help: "test",
			Objectives: map[float64]float64{0.5: quantileError},
			MaxAge:     summaryVecMaxAge},
		promLabels,
	)
	return x
}

// registerStalledStream puts a stream-shaped map entry whose channel is
// already full (a consumer that stopped reading) into
// FlatRecordsClients, so flatRecordServiceSend's enqueue hits the
// drop-on-full path deterministically — no real stream, no window races.
func registerStalledStream(t *testing.T, s *xtcpFlatRecordService) {
	t.Helper()
	ch := make(chan *xtcp_flat_record.FlatRecordsResponse, 1)
	ch <- &xtcp_flat_record.FlatRecordsResponse{}
	s.FlatRecordsClients.Store("stalled-stream", ch)
	s.frStoreCount.Add(1)
	t.Cleanup(func() {
		s.FlatRecordsClients.Delete("stalled-stream")
		s.frDeleteCount.Add(1)
	})
}

func fanOutCount(x *XTCP, variable, typ string) float64 {
	return testutil.ToFloat64(
		x.pC.WithLabelValues("flatRecordServiceSend", variable, typ))
}

// Drop-on-full: a stalled consumer must not block the fan-out — the
// record is dropped and counted, frSent never grows (nothing drained).
func TestFlatRecordServiceSend_dropOnFull(t *testing.T) {
	s := newFlatRecordServiceFixture(t)
	registerStalledStream(t, s)
	x := newXForFanOut(t, s)

	start := time.Now()
	x.flatRecordServiceSend(&xtcp_flat_record.XtcpFlatRecord{Hostname: "drop-me"})
	elapsed := time.Since(start)

	if elapsed > time.Second {
		t.Fatalf("flatRecordServiceSend blocked %v on a stalled stream — the queue must be non-blocking (#337)", elapsed)
	}
	if got := fanOutCount(x, "frDropped", "count"); got != 1 {
		t.Errorf("frDropped = %v, want 1 (the stalled stream's buffer was full)", got)
	}
	if got := fanOutCount(x, "frQueued", "count"); got != 0 {
		t.Errorf("frQueued = %v, want 0", got)
	}
}

// The fleet keeps flowing: 64 concurrent decode-path sends against a
// stalled stream all complete promptly (pre-fix, the first blocking Send
// held the per-stream mutex and every sender queued behind it).
func TestFlatRecordServiceSend_stalledStreamDoesNotBlockConcurrentSends(t *testing.T) {
	s := newFlatRecordServiceFixture(t)
	registerStalledStream(t, s)
	x := newXForFanOut(t, s)

	const senders = 64
	done := make(chan struct{}, senders)
	start := time.Now()
	for i := 0; i < senders; i++ {
		go func() {
			x.flatRecordServiceSend(&xtcp_flat_record.XtcpFlatRecord{Hostname: "conc"})
			done <- struct{}{}
		}()
	}
	for i := 0; i < senders; i++ {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d/%d sends completed — a stalled stream is backpressuring the decode fleet (#337)", i, senders)
		}
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("%d concurrent sends took %v with a stalled consumer — must stay fast", senders, elapsed)
	}
	if got := fanOutCount(x, "frDropped", "count"); got != senders {
		t.Errorf("frDropped = %v, want %d", got, senders)
	}
}

// The queued entry owns its record: the record is pool-recycled (or
// handed to the envelope) the moment flatRecordServiceSend returns, so a
// mutation right after the call must NOT leak into what the client
// receives — the enqueue clones.
func TestFlatRecords_sendOwnsItsRecord(t *testing.T) {
	srvSvc := newFlatRecordServiceFixture(t)
	conn, cleanup := setupBufconnServer(t, srvSvc)
	defer cleanup()

	client := xtcp_flat_record.NewXTCPFlatRecordServiceClient(conn)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream, err := client.FlatRecords(ctx, &xtcp_flat_record.FlatRecordsRequest{})
	if err != nil {
		t.Fatalf("FlatRecords: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for srvSvc.frMapCount() != 1 {
		if time.Now().After(deadline) {
			t.Fatalf("frMapCount = %d, want 1 after open stream", srvSvc.frMapCount())
		}
		time.Sleep(5 * time.Millisecond)
	}

	x := newXForFanOut(t, srvSvc)
	rec := &xtcp_flat_record.XtcpFlatRecord{Hostname: "before"}
	x.flatRecordServiceSend(rec)
	// Simulate the pool recycle / envelope handoff: the decode path
	// mutates the record as soon as flatRecordServiceSend returns.
	rec.Hostname = "recycled"
	rec.InetDiagMsgInode = 0xDEADBEEF

	resp := new(xtcp_flat_record.FlatRecordsResponse)
	if rerr := stream.RecvMsg(resp); rerr != nil {
		t.Fatalf("RecvMsg: %v", rerr)
	}
	if got := resp.GetXtcpFlatRecord().GetHostname(); got != "before" {
		t.Errorf("client received hostname %q, want \"before\" — the queued entry must own its record (the clone is missing)", got)
	}
	if got := resp.GetXtcpFlatRecord().GetInetDiagMsgInode(); got == 0xDEADBEEF {
		t.Errorf("client received the post-send mutation — the record leaked through")
	}
}

// parkedFlatRecordsStream is a FlatRecords server stream whose Send parks
// forever — the stalled-consumer shape (a full HTTP/2 flow-control window),
// reproducible without a real transport. Embedding the interface satisfies
// the type; the handler only calls Send and Context.
type parkedFlatRecordsStream struct {
	xtcp_flat_record.XTCPFlatRecordService_FlatRecordsServer
	ctx         context.Context
	enteredSend chan struct{} // closed when the sender goroutine parks in Send
	releaseSend chan struct{} // closed by the test to un-park (cleanup)
}

func (p *parkedFlatRecordsStream) Send(*xtcp_flat_record.FlatRecordsResponse) error {
	close(p.enteredSend)
	<-p.releaseSend
	return nil
}

func (p *parkedFlatRecordsStream) Context() context.Context { return p.ctx }

// parkedPollFlatRecordsStream is the same shape for PollFlatRecords: Recv
// parks (a live client, no half-close), Send parks (a full window).
type parkedPollFlatRecordsStream struct {
	xtcp_flat_record.XTCPFlatRecordService_PollFlatRecordsServer
	ctx         context.Context
	enteredSend chan struct{}
	releaseSend chan struct{}
}

func (p *parkedPollFlatRecordsStream) Send(*xtcp_flat_record.PollFlatRecordsResponse) error {
	close(p.enteredSend)
	<-p.releaseSend
	return nil
}

func (p *parkedPollFlatRecordsStream) Recv() (*xtcp_flat_record.PollFlatRecordsRequest, error) {
	<-p.releaseSend
	return nil, io.EOF
}

func (p *parkedPollFlatRecordsStream) Context() context.Context { return p.ctx }

// TestNewXtcpFlatRecordService_nilSendCounts: the constructor-time fallback
// used to read s.pC BEFORE it was assigned and store a nil vec — the first
// drain-side send panicked (PR #416 review P2). sendVec resolves LAZILY:
// with sendCounts nil it falls back to the constructor-built pC, so it is
// never nil after construction.
func TestNewXtcpFlatRecordService_nilSendCounts(t *testing.T) {
	reg := prometheus.NewRegistry()
	ch := make(chan struct{}, 1)
	s := NewXtcpFlatRecordService(t.Context(), reg, &ch, nil, 0)
	if s.sendCounts != nil {
		t.Fatalf("fixture premise: sendCounts = %v, want nil (the omitted optional)", s.sendCounts)
	}
	if s.sendVec() == nil {
		t.Fatal("sendVec() = nil after construction — the drain path would panic on its first send (the P2)")
	}
	if s.sendVec() != s.pC {
		t.Fatal("sendVec() did not fall back to the service's own pC")
	}
	s.frDrainCount("frSent", "count") // must not panic
}

// TestFlatRecords_shutdownAbortsParkedSend: a stalled consumer's parked Send
// must not pin the handler against service cancellation — pre-fix, the
// Send ran inside the handler's select case, so GracefulStop waited
// forever (PR #416 review P2). With the sender goroutine split out, the
// handler returns while the Send stays parked.
func TestFlatRecords_shutdownAbortsParkedSend(t *testing.T) {
	srvSvc := newFlatRecordServiceFixture(t)
	release := make(chan struct{})
	defer close(release) // un-park the abandoned sender at cleanup

	sctx, scancel := context.WithCancel(t.Context())
	srvSvc.ctx = sctx

	stream := &parkedFlatRecordsStream{
		ctx:         t.Context(),
		enteredSend: make(chan struct{}),
		releaseSend: release,
	}
	handlerDone := make(chan error, 1)
	go func() { handlerDone <- srvSvc.FlatRecords(&xtcp_flat_record.FlatRecordsRequest{}, stream) }()

	// Wait for the handler to register the stream BEFORE driving the
	// fan-out (the bufconn tests sleep for the same reason: an enqueue
	// before the Store is a silent no-clients return).
	deadline := time.Now().Add(2 * time.Second)
	for srvSvc.frMapCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the handler never registered the stream")
		}
		time.Sleep(2 * time.Millisecond)
	}
	x := newXForFanOut(t, srvSvc)
	x.flatRecordServiceSend(&xtcp_flat_record.XtcpFlatRecord{Hostname: "parked"})

	select {
	case <-stream.enteredSend: // the sender goroutine is parked in Send
	case <-time.After(5 * time.Second):
		t.Fatal("the sender never parked in Send — fixture broken")
	}

	// Shutdown: cancel the service ctx. The handler MUST return promptly —
	// the parked Send cannot hold it (the GracefulStop contract).
	scancel()
	select {
	case err := <-handlerDone:
		if err != nil {
			t.Fatalf("FlatRecords returned %v on shutdown", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the handler is still blocked on the parked Send 2s after the service ctx canceled — GracefulStop would hang (the P2)")
	}
	if got := srvSvc.frMapCount(); got != 0 {
		t.Errorf("frMapCount = %d after the handler returned, want 0", got)
	}
}

// TestPollFlatRecords_shutdownAbortsParkedSend: the same guarantee on the
// poll-stream handler (its drain loop got the same restructure).
func TestPollFlatRecords_shutdownAbortsParkedSend(t *testing.T) {
	srvSvc := newFlatRecordServiceFixture(t)
	release := make(chan struct{})
	defer close(release)

	sctx, scancel := context.WithCancel(t.Context())
	srvSvc.ctx = sctx

	stream := &parkedPollFlatRecordsStream{
		ctx:         t.Context(),
		enteredSend: make(chan struct{}),
		releaseSend: release,
	}
	handlerDone := make(chan error, 1)
	go func() { handlerDone <- srvSvc.PollFlatRecords(stream) }()

	// Wait for the handler to register the stream BEFORE driving the
	// fan-out (an enqueue before the Store is a silent no-clients return).
	deadline := time.Now().Add(2 * time.Second)
	for srvSvc.pfrMapCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the handler never registered the stream")
		}
		time.Sleep(2 * time.Millisecond)
	}
	x := newXForFanOut(t, srvSvc)
	x.flatRecordServiceSend(&xtcp_flat_record.XtcpFlatRecord{Hostname: "parked"})

	select {
	case <-stream.enteredSend:
	case <-time.After(5 * time.Second):
		t.Fatal("the sender never parked in Send — fixture broken")
	}

	scancel()
	select {
	case err := <-handlerDone:
		if err != nil && err != context.Canceled {
			t.Fatalf("PollFlatRecords returned %v on shutdown", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the poll handler is still blocked on the parked Send 2s after the service ctx canceled — GracefulStop would hang (the P2)")
	}
	if got := srvSvc.pfrMapCount(); got != 0 {
		t.Errorf("pfrMapCount = %d after the handler returned, want 0", got)
	}
}
