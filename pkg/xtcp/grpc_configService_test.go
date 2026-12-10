package xtcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
	"github.com/randomizedcoder/xtcp2/pkg/listeners"
)

// newConfigServiceFixture builds an xtcpConfigService directly,
// bypassing NewXtcpConfigService so the metric registration goes into
// a per-test registry instead of the package-global promauto one.
func newConfigServiceFixture(t *testing.T) (*xtcpConfigService, chan time.Duration) {
	t.Helper()
	ch := make(chan time.Duration, 1)
	chPtr := &ch
	// The new operator-control handlers signal on these; buffered so the
	// handler's non-blocking send lands and the test can read it back. Reach
	// them in tests via c.pollRequestCh / c.pollBurstCh / c.setS3FlushCh.
	pollCh := make(chan struct{}, 2)
	burstCh := make(chan pollBurst, 1)
	s3Ch := make(chan s3FlushControl, 2)
	reg := prometheus.NewRegistry()
	c := &xtcpConfigService{
		ctx: context.Background(),
		config: &xtcp_config.XtcpConfig{
			PollFrequency: durationpb.New(time.Second),
			PollTimeout:   durationpb.New(time.Second / 2),
		},
		changePollFrequencyCh: chPtr,
		pollRequestCh:         &pollCh,
		pollBurstCh:           &burstCh,
		setS3FlushCh:          &s3Ch,
		envelopeMu:            &sync.Mutex{},
		pC: promauto.With(reg).NewCounterVec(
			prometheus.CounterOpts{Subsystem: "xtcp_grpc_cs_test",
				Name: promNameCounts, Help: "test"},
			promLabels,
		),
		pH: promauto.With(reg).NewSummaryVec(
			prometheus.SummaryOpts{Subsystem: "xtcp_grpc_cs_test",
				Name: promNameHistograms, Help: "test",
				Objectives: map[float64]float64{0.5: quantileError},
				MaxAge:     summaryVecMaxAge},
			promLabels,
		),
	}
	return c, ch
}

// validSetConfig returns a fully-populated XtcpConfig that passes
// protovalidate — the shape an operator would send to Set after a Get.
func validSetConfig() *xtcp_config.XtcpConfig {
	return &xtcp_config.XtcpConfig{
		NlTimeoutMilliseconds:  5000,
		PollFrequency:          durationpb.New(10 * time.Second),
		PollTimeout:            durationpb.New(5 * time.Second),
		Netlinkers:             4,
		NetlinkersDoneChanSize: 100,
		NlmsgSeq:               1,
		Modulus:                1,
		MarshalTo:              "protobufList",
		Dest:                   "udp:127.0.0.1:13000",
		DebugLevel:             111,
		GrpcPort:               8080,
		CapturePath:            "/tmp",
		Topic:                  "xtcp",
		XtcpProtoFile:          "xtcp.proto",
		KafkaSchemaUrl:         "http://127.0.0.1:8081",
		IoUringRecvBatchSize:   64,
		IoUringCqeBatchSize:    128,
		S3UploadMaxAttempts:    10,
		// The read token every daemon runs with: the default listener needs
		// one, and Set refuses a config the restart could not start.
		ListenerAuth: &xtcp_config.ListenerAuth{RawToken: "set-token"},
	}
}

// ───────────────────────────────────────────────────────────────────────
// Get — returns the current config
// ───────────────────────────────────────────────────────────────────────

func TestConfigService_Get(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	resp, err := c.Get(context.Background(), &xtcp_config.GetRequest{})
	if err != nil {
		t.Fatalf("Get err: %v", err)
	}
	if resp == nil || resp.Config == nil {
		t.Fatal("Get returned nil Config")
	}
	if resp.Config.PollFrequency.AsDuration() != time.Second {
		t.Errorf("PollFrequency mismatch: %v", resp.Config.PollFrequency)
	}
}

// ───────────────────────────────────────────────────────────────────────
// Set — always returns Unimplemented (current behavior)
// ───────────────────────────────────────────────────────────────────────

// A nil config is rejected before anything else.
func TestConfigService_Set_nilConfig(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	_, err := c.Set(context.Background(), &xtcp_config.SetRequest{})
	if st, ok := status.FromError(err); !ok || st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for nil config; got %v", err)
	}
}

// A complete, valid config with no reconfigure hook wired returns Unavailable.
func TestConfigService_Set_noReconfigureHook(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	_, err := c.Set(context.Background(), &xtcp_config.SetRequest{Config: validSetConfig()})
	if st, ok := status.FromError(err); !ok || st.Code() != codes.Unavailable {
		t.Errorf("expected Unavailable when reconfigureFunc is nil; got %v", err)
	}
}

// ───────────────────────────────────────────────────────────────────────
// SetPollFrequency — mutates config + signals on the channel
// ───────────────────────────────────────────────────────────────────────

// Set validate-error branch — pass a SetRequest with an empty Config,
// which fails required-field validation on the transitively-validated
// XtcpConfig (poll_frequency, dest, etc.). debugLevel>10 exercises
// the inner log + counter branches.
func TestConfigService_Set_validateErr(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.debugLevel = 20
	_, err := c.Set(context.Background(), &xtcp_config.SetRequest{
		Config: &xtcp_config.XtcpConfig{},
	})
	if err == nil {
		t.Fatal("Set with empty config should fail validation")
	}
	if st, ok := status.FromError(err); !ok || st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument; got %v", err)
	}
}

// SetPollFrequency validate-error branch — empty request fails validation
// since poll_frequency and poll_timeout are both required. debugLevel>10
// exercises the inner log + counter branches.
func TestConfigService_SetPollFrequency_validateErr(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.debugLevel = 20
	_, err := c.SetPollFrequency(context.Background(), &xtcp_config.SetPollFrequencyRequest{})
	if err == nil {
		t.Fatal("empty SetPollFrequencyRequest should fail validation")
	}
	if st, ok := status.FromError(err); !ok || st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument; got %v", err)
	}
}

// SetPollFrequency debug-log happy path: debugLevel>10 hits the entry
// + exit Printf branches.
func TestConfigService_SetPollFrequency_debugLog(t *testing.T) {
	c, ch := newConfigServiceFixture(t)
	c.debugLevel = 20
	req := &xtcp_config.SetPollFrequencyRequest{
		PollFrequency: durationpb.New(5 * time.Second),
		PollTimeout:   durationpb.New(2 * time.Second),
	}
	if _, err := c.SetPollFrequency(context.Background(), req); err != nil {
		t.Fatalf("err: %v", err)
	}
	<-ch
}

// SetPollFrequency enforces the poll-frequency floor (1 s, the fastest
// honored cadence — aligned with TriggerPollBurst.interval's floor): a
// sub-second request fails validation before the config is touched.
func TestConfigService_SetPollFrequency_floor(t *testing.T) {
	c, ch := newConfigServiceFixture(t)
	for _, bad := range []*xtcp_config.SetPollFrequencyRequest{
		{PollFrequency: durationpb.New(0), PollTimeout: durationpb.New(0)},
		{PollFrequency: durationpb.New(500 * time.Millisecond), PollTimeout: durationpb.New(100 * time.Millisecond)},
	} {
		if _, err := c.SetPollFrequency(context.Background(), bad); err == nil {
			t.Fatalf("poll frequency %s accepted: want the 1 s floor to reject it", bad.GetPollFrequency().AsDuration())
		}
	}
	// The floor itself is legal: 1 s / 500 ms validates and signals the
	// channel like any other change.
	if _, err := c.SetPollFrequency(context.Background(), &xtcp_config.SetPollFrequencyRequest{
		PollFrequency: durationpb.New(1 * time.Second),
		PollTimeout:   durationpb.New(500 * time.Millisecond),
	}); err != nil {
		t.Fatalf("1 s floor rejected: err: %v", err)
	}
	<-ch
}

// Get + Set + SetPollFrequency debug-log entry counters: hit the
// "start" counter and (where reachable) the debug-level log branch.
func TestConfigService_Get_debugLog(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.debugLevel = 20
	if _, err := c.Get(context.Background(), &xtcp_config.GetRequest{}); err != nil {
		t.Fatalf("err: %v", err)
	}
}

func TestConfigService_Set_debugLog(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.debugLevel = 20
	_, err := c.Set(context.Background(), &xtcp_config.SetRequest{})
	if err == nil {
		t.Fatal("Set should return Unimplemented")
	}
}

func TestConfigService_SetPollFrequency_happy(t *testing.T) {
	c, ch := newConfigServiceFixture(t)
	req := &xtcp_config.SetPollFrequencyRequest{
		PollFrequency: durationpb.New(7 * time.Second),
		PollTimeout:   durationpb.New(3 * time.Second),
	}
	_, err := c.SetPollFrequency(context.Background(), req)
	if err != nil {
		t.Fatalf("SetPollFrequency err: %v", err)
	}
	if c.config.PollFrequency.AsDuration() != 7*time.Second {
		t.Errorf("config.PollFrequency not updated: %v", c.config.PollFrequency)
	}
	if c.config.PollTimeout.AsDuration() != 3*time.Second {
		t.Errorf("config.PollTimeout not updated: %v", c.config.PollTimeout)
	}
	select {
	case d := <-ch:
		if d != 7*time.Second {
			t.Errorf("channel got %v, want 7s", d)
		}
	default:
		t.Error("SetPollFrequency should have signaled on changePollFrequencyCh")
	}
}

// SetPollFrequency now returns a populated response (previously nil,nil).
func TestConfigService_SetPollFrequency_response(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	resp, err := c.SetPollFrequency(context.Background(), &xtcp_config.SetPollFrequencyRequest{
		PollFrequency: durationpb.New(6 * time.Second),
		PollTimeout:   durationpb.New(2 * time.Second),
	})
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if resp == nil || resp.Config == nil {
		t.Fatal("expected non-nil response with Config")
	}
	if resp.Config.PollFrequency.AsDuration() != 6*time.Second {
		t.Errorf("response PollFrequency mismatch: %v", resp.Config.PollFrequency)
	}
}

// ───────────────────────────────────────────────────────────────────────
// TriggerPoll — pokes pollRequestCh once
// ───────────────────────────────────────────────────────────────────────

func TestConfigService_TriggerPoll_happy(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	resp, err := c.TriggerPoll(context.Background(), &xtcp_config.TriggerPollRequest{})
	if err != nil {
		t.Fatalf("TriggerPoll err: %v", err)
	}
	if resp == nil {
		t.Fatal("nil response")
	}
	select {
	case <-*c.pollRequestCh:
	default:
		t.Error("TriggerPoll should have poked pollRequestCh")
	}
}

// A canceled request context returns Canceled (the non-blocking send only
// falls to ctx.Done when the buffer is full, so fill it first).
func TestConfigService_TriggerPoll_ctxCanceled(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	// Fill pollRequestCh (buffer 2) so the send arm blocks and ctx.Done wins.
	*c.pollRequestCh <- struct{}{}
	*c.pollRequestCh <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.TriggerPoll(ctx, &xtcp_config.TriggerPollRequest{})
	if st, ok := status.FromError(err); !ok || st.Code() != codes.Canceled {
		t.Errorf("expected Canceled; got %v", err)
	}
}

// ───────────────────────────────────────────────────────────────────────
// TriggerPollBurst — validates + schedules on pollBurstCh
// ───────────────────────────────────────────────────────────────────────

func TestConfigService_TriggerPollBurst_happy(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	// poll_timeout is 500ms in the fixture; 10s interval clears it.
	req := &xtcp_config.TriggerPollBurstRequest{
		Count:    6,
		Interval: durationpb.New(10 * time.Second),
	}
	resp, err := c.TriggerPollBurst(context.Background(), req)
	if err != nil {
		t.Fatalf("TriggerPollBurst err: %v", err)
	}
	if resp == nil || resp.Count != 6 || resp.Interval.AsDuration() != 10*time.Second {
		t.Errorf("unexpected response: %+v", resp)
	}
	select {
	case b := <-*c.pollBurstCh:
		if b.count != 6 || b.interval != 10*time.Second {
			t.Errorf("burst got %+v, want {6, 10s}", b)
		}
	default:
		t.Error("TriggerPollBurst should have scheduled on pollBurstCh")
	}
}

func TestConfigService_TriggerPollBurst_validateErr(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.debugLevel = 20
	// count=0 violates gte:1; interval unset violates required.
	_, err := c.TriggerPollBurst(context.Background(), &xtcp_config.TriggerPollBurstRequest{})
	if st, ok := status.FromError(err); !ok || st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument; got %v", err)
	}
}

// interval must exceed poll_timeout, else the poll would be coalesced away.
func TestConfigService_TriggerPollBurst_intervalTooShort(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.config.PollTimeout = durationpb.New(10 * time.Second)
	req := &xtcp_config.TriggerPollBurstRequest{
		Count:    3,
		Interval: durationpb.New(5 * time.Second), // <= poll_timeout
	}
	_, err := c.TriggerPollBurst(context.Background(), req)
	if st, ok := status.FromError(err); !ok || st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument for interval<=poll_timeout; got %v", err)
	}
}

// A second burst while one is queued (channel full) is rejected.
func TestConfigService_TriggerPollBurst_busy(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	req := &xtcp_config.TriggerPollBurstRequest{
		Count:    2,
		Interval: durationpb.New(10 * time.Second),
	}
	if _, err := c.TriggerPollBurst(context.Background(), req); err != nil {
		t.Fatalf("first burst err: %v", err)
	}
	// pollBurstCh is size 1 and now full → second is ResourceExhausted.
	_, err := c.TriggerPollBurst(context.Background(), req)
	if st, ok := status.FromError(err); !ok || st.Code() != codes.ResourceExhausted {
		t.Errorf("expected ResourceExhausted; got %v", err)
	}
}

// ───────────────────────────────────────────────────────────────────────
// SetS3Upload — mutates config + signals the s3 worker
// ───────────────────────────────────────────────────────────────────────

func TestConfigService_SetS3Upload_happy(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.config.Dest = "s3parquet:http://127.0.0.1:9000"
	req := &xtcp_config.SetS3UploadRequest{
		S3FlushInterval:              durationpb.New(5 * time.Second),
		S3ParquetFlushThresholdBytes: 1024,
	}
	resp, err := c.SetS3Upload(context.Background(), req)
	if err != nil {
		t.Fatalf("SetS3Upload err: %v", err)
	}
	if resp == nil || resp.Config == nil {
		t.Fatal("nil response/config")
	}
	if c.config.S3FlushInterval.AsDuration() != 5*time.Second {
		t.Errorf("config.S3FlushInterval not updated: %v", c.config.S3FlushInterval)
	}
	if c.config.S3ParquetFlushThresholdBytes != 1024 {
		t.Errorf("config.S3ParquetFlushThresholdBytes not updated: %d", c.config.S3ParquetFlushThresholdBytes)
	}
	select {
	case ctrl := <-*c.setS3FlushCh:
		if ctrl.interval == nil || *ctrl.interval != 5*time.Second {
			t.Errorf("ctrl.interval mismatch: %v", ctrl.interval)
		}
		if ctrl.thresholdBytes == nil || *ctrl.thresholdBytes != 1024 {
			t.Errorf("ctrl.thresholdBytes mismatch: %v", ctrl.thresholdBytes)
		}
	default:
		t.Error("SetS3Upload should have signaled on setS3FlushCh")
	}
}

func TestConfigService_SetS3Upload_notS3Parquet(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.config.Dest = "kafka:127.0.0.1:9092"
	req := &xtcp_config.SetS3UploadRequest{S3FlushInterval: durationpb.New(5 * time.Second)}
	_, err := c.SetS3Upload(context.Background(), req)
	if st, ok := status.FromError(err); !ok || st.Code() != codes.FailedPrecondition {
		t.Errorf("expected FailedPrecondition; got %v", err)
	}
}

// Neither field set fails the at-least-one CEL rule.
func TestConfigService_SetS3Upload_validateErr(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.debugLevel = 20
	c.config.Dest = "s3parquet:http://127.0.0.1:9000"
	_, err := c.SetS3Upload(context.Background(), &xtcp_config.SetS3UploadRequest{})
	if st, ok := status.FromError(err); !ok || st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument; got %v", err)
	}
}

// Threshold-only change leaves interval unset in the control message.
func TestConfigService_SetS3Upload_thresholdOnly(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.config.Dest = "s3parquet:http://127.0.0.1:9000"
	req := &xtcp_config.SetS3UploadRequest{S3ParquetFlushThresholdBytes: 2048}
	if _, err := c.SetS3Upload(context.Background(), req); err != nil {
		t.Fatalf("err: %v", err)
	}
	select {
	case ctrl := <-*c.setS3FlushCh:
		if ctrl.interval != nil {
			t.Errorf("interval should be unset, got %v", *ctrl.interval)
		}
		if ctrl.thresholdBytes == nil || *ctrl.thresholdBytes != 2048 {
			t.Errorf("thresholdBytes mismatch: %v", ctrl.thresholdBytes)
		}
	default:
		t.Error("expected signal on setS3FlushCh")
	}
}

// ───────────────────────────────────────────────────────────────────────
// SetEnvelopeFlush — mutates the two envelope flush thresholds on config
// ───────────────────────────────────────────────────────────────────────

// TestConfigService_SetEnvelopeFlush exercises the runtime setter for the
// protobufList envelope flush thresholds. The setter writes
// EnvelopeFlushThreshold{Bytes,Rows} onto the shared config under envelopeMu
// (the same lock the deserialize hot path reads them under); a 0 field means
// "leave unchanged", and an all-zero request is rejected by the at-least-one
// CEL rule. The deserialize hot path re-reads config each append, so no
// channel/worker handoff is involved here.
//
// Columns: description, category (positive/negative/boundary/corner),
// pre* (config seeded before the call), req* (request fields, 0 = omit),
// wantCode (codes.OK on success), want* (expected config after the call),
// and a human-readable outcome.
func TestConfigService_SetEnvelopeFlush(t *testing.T) {
	tests := []struct {
		description string
		category    string
		preBytes    uint32
		preRows     uint32
		reqBytes    uint32
		reqRows     uint32
		wantCode    codes.Code
		wantBytes   uint32
		wantRows    uint32
		outcome     string
	}{
		{
			description: "both fields set updates both thresholds on config",
			category:    "positive",
			preBytes:    0, preRows: 0,
			reqBytes: 5000, reqRows: 500,
			wantCode:  codes.OK,
			wantBytes: 5000, wantRows: 500,
			outcome: "both caps applied",
		},
		{
			description: "bytes-only request updates bytes and leaves rows untouched",
			category:    "boundary",
			preBytes:    111, preRows: 222,
			reqBytes: 5000, reqRows: 0,
			wantCode:  codes.OK,
			wantBytes: 5000, wantRows: 222,
			outcome: "bytes applied; rows unchanged",
		},
		{
			description: "rows-only request updates rows and leaves bytes untouched",
			category:    "boundary",
			preBytes:    111, preRows: 222,
			reqBytes: 0, reqRows: 500,
			wantCode:  codes.OK,
			wantBytes: 111, wantRows: 500,
			outcome: "rows applied; bytes unchanged",
		},
		{
			description: "empty request violates the at-least-one CEL rule",
			category:    "negative",
			preBytes:    111, preRows: 222,
			reqBytes: 0, reqRows: 0,
			wantCode:  codes.InvalidArgument,
			wantBytes: 111, wantRows: 222,
			outcome: "rejected; config untouched",
		},
		{
			description: "above the cap: 200 MiB bytes refused, config untouched (#340)",
			category:    "negative",
			preBytes:    111, preRows: 222,
			reqBytes: 200 * 1024 * 1024, reqRows: 500,
			wantCode:  codes.InvalidArgument,
			wantBytes: 111, wantRows: 222,
			outcome: "bytes above 64 MiB rejected; config untouched",
		},
		{
			description: "above the cap: 2,000,000 rows refused, config untouched (#340)",
			category:    "negative",
			preBytes:    111, preRows: 222,
			reqBytes: 4096, reqRows: 2_000_000,
			wantCode:  codes.InvalidArgument,
			wantBytes: 111, wantRows: 222,
			outcome: "rows above 1,000,000 rejected; config untouched",
		},
		{
			description: "the uint32 max (4 GiB / 4294967295 rows) refused — the rt-3-4 finding, now the fix guard",
			category:    "corner",
			preBytes:    0, preRows: 0,
			reqBytes: 4294967295, reqRows: 4294967295,
			wantCode:  codes.InvalidArgument,
			wantBytes: 0, wantRows: 0,
			outcome: "the uint32 max rejected; config untouched",
		},
		{
			description: "at the cap: 64 MiB / 1,000,000 accepted (the worst legal shape)",
			category:    "boundary",
			preBytes:    0, preRows: 0,
			reqBytes: 67108864, reqRows: 1_000_000,
			wantCode:  codes.OK,
			wantBytes: 67108864, wantRows: 1_000_000,
			outcome: "the ceiling itself is legal — only above it is refused",
		},
	}

	for _, tc := range tests {
		t.Run(tc.category+"/"+tc.description, func(t *testing.T) {
			c, _ := newConfigServiceFixture(t)
			c.config.EnvelopeFlushThresholdBytes = tc.preBytes
			c.config.EnvelopeFlushThresholdRows = tc.preRows

			req := &xtcp_config.SetEnvelopeFlushRequest{
				EnvelopeFlushThresholdBytes: tc.reqBytes,
				EnvelopeFlushThresholdRows:  tc.reqRows,
			}
			resp, err := c.SetEnvelopeFlush(context.Background(), req)

			if tc.wantCode == codes.OK {
				if err != nil {
					t.Fatalf("%s [%s]: unexpected err: %v (%s)", tc.description, tc.category, err, tc.outcome)
				}
				if resp == nil || resp.Config == nil {
					t.Fatalf("%s [%s]: nil response/config (%s)", tc.description, tc.category, tc.outcome)
				}
			} else {
				if st, ok := status.FromError(err); !ok || st.Code() != tc.wantCode {
					t.Errorf("%s [%s]: got err %v, want code %v (%s)", tc.description, tc.category, err, tc.wantCode, tc.outcome)
				}
			}

			if c.config.EnvelopeFlushThresholdBytes != tc.wantBytes {
				t.Errorf("%s [%s]: config bytes = %d, want %d (%s)",
					tc.description, tc.category, c.config.EnvelopeFlushThresholdBytes, tc.wantBytes, tc.outcome)
			}
			if c.config.EnvelopeFlushThresholdRows != tc.wantRows {
				t.Errorf("%s [%s]: config rows = %d, want %d (%s)",
					tc.description, tc.category, c.config.EnvelopeFlushThresholdRows, tc.wantRows, tc.outcome)
			}
		})
	}
}

// TestConfigService_SetEnvelopeFlush_raceSafe validates the concurrency
// contract: the setter writes the two threshold fields under the same
// envelopeMu the deserialize hot path holds while reading them. The reader
// goroutine here mirrors deserialize.go (Lock → read both thresholds →
// Unlock). Run with -race: if the setter mutated config without the shared
// lock, the detector would flag a data race.
func TestConfigService_SetEnvelopeFlush_raceSafe(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	const iters = 2000

	var wg sync.WaitGroup
	wg.Add(2)

	// Writer: hammer the setter.
	go func() {
		defer wg.Done()
		for i := 0; i < iters; i++ {
			_, _ = c.SetEnvelopeFlush(context.Background(), &xtcp_config.SetEnvelopeFlushRequest{
				EnvelopeFlushThresholdBytes: uint32(i + 1),
				EnvelopeFlushThresholdRows:  uint32(i + 1),
			})
		}
	}()

	// Reader: mirror the deserialize.go hot-path read under envelopeMu.
	go func() {
		defer wg.Done()
		for i := 0; i < iters; i++ {
			c.envelopeMu.Lock()
			_ = c.config.EnvelopeFlushThresholdBytes
			_ = c.config.EnvelopeFlushThresholdRows
			c.envelopeMu.Unlock()
		}
	}()

	wg.Wait()
}

// TestEnvelopeFlushAboveBelt pins the Go half of the #340 bound: at the
// ceiling is legal (the worst legal shape — what rt-3-4 now runs its
// growth window under), above it on either axis is not. The proto rule's
// half is pinned by TestConfigService_SetEnvelopeFlush's negative rows.
func TestEnvelopeFlushAboveBelt(t *testing.T) {
	tests := []struct {
		description string
		bytes, rows uint32
		wantAbove   bool
	}{
		{"the defaults (768 KiB / 10000)", EnvelopeFlushThresholdBytesCst, EnvelopeFlushThresholdRowsCst, false},
		{"0 = the compile-time default", 0, 0, false},
		{"at the ceiling: 64 MiB / 1,000,000 — the worst legal shape", EnvelopeFlushThresholdBytesMaxCst, EnvelopeFlushThresholdRowsMaxCst, false},
		{"one byte above the ceiling", EnvelopeFlushThresholdBytesMaxCst + 1, EnvelopeFlushThresholdRowsMaxCst, true},
		{"one row above the ceiling", 0, EnvelopeFlushThresholdRowsMaxCst + 1, true},
		{"the rt-3-4 finding: the uint32 max (4 GiB / 4294967295 rows)", 4294967295, 4294967295, true},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := envelopeFlushAboveBelt(tc.bytes, tc.rows); got != tc.wantAbove {
				t.Errorf("envelopeFlushAboveBelt(%d, %d) = %v, want %v", tc.bytes, tc.rows, got, tc.wantAbove)
			}
		})
	}
}

// ───────────────────────────────────────────────────────────────────────
// Set — full-config soft restart
// ───────────────────────────────────────────────────────────────────────

func TestConfigService_Set_invalidConfig(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.debugLevel = 20
	// Missing required fields → protovalidate fails.
	_, err := c.Set(context.Background(), &xtcp_config.SetRequest{Config: &xtcp_config.XtcpConfig{}})
	if st, ok := status.FromError(err); !ok || st.Code() != codes.InvalidArgument {
		t.Errorf("expected InvalidArgument; got %v", err)
	}
}

func TestConfigService_Set_happy(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	var got *xtcp_config.XtcpConfig
	c.reconfigureFunc = func(cfg *xtcp_config.XtcpConfig) { got = cfg }

	in := validSetConfig()
	in.Tag = "INC-1234"
	resp, err := c.Set(context.Background(), &xtcp_config.SetRequest{Config: in})
	if err != nil {
		t.Fatalf("Set err: %v", err)
	}
	if resp == nil || resp.Config == nil || resp.Config.Tag != "INC-1234" {
		t.Errorf("unexpected response: %+v", resp)
	}
	if got == nil || got.Tag != "INC-1234" {
		t.Error("reconfigureFunc was not invoked with the new config")
	}
}

// padConfigJSON grows cfg's enabled_deserializers map, which validation
// leaves unbounded, until cfg's protojson is exactly n bytes with its
// secrets redacted, the form Set measures.
func padConfigJSON(t *testing.T, cfg *xtcp_config.XtcpConfig, n int) {
	t.Helper()
	size := func() int {
		r, ok := proto.Clone(cfg).(*xtcp_config.XtcpConfig)
		if !ok {
			t.Fatal("clone failed")
		}
		RedactSecrets(r)
		js, err := protojson.Marshal(r)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return len(js)
	}
	cfg.EnabledDeserializers = &xtcp_config.EnabledDeserializers{Enabled: map[string]bool{}}
	m := cfg.EnabledDeserializers.Enabled
	for i := 0; size() < n-1024; i += 32 {
		for j := i; j < i+32; j++ {
			m[fmt.Sprintf("pad%07d", j)] = true
		}
	}
	// 32 keys are about 600 bytes, so this stops short of n. One more key,
	// its length chosen to land on n: measure what an entry
	// with a one-byte key costs, then lengthen that key by the remainder.
	before := size()
	m["z"] = true
	short := size() - before
	delete(m, "z")
	m[strings.Repeat("z", n-before-short+1)] = true
	if got := size(); got != n {
		t.Fatalf("padded config is %d bytes, want %d", got, n)
	}
}

// TestConfigService_Set_configSizeLimit: Set refuses a config the restart's
// environment variable could not carry, before it shuts anything down.
func TestConfigService_Set_configSizeLimit(t *testing.T) {
	tests := []struct {
		category    string
		description string
		jsonBytes   int // 0 leaves validSetConfig unpadded
		secrets     bool
		expected    codes.Code
	}{
		{"positive", "a typical config restarts", 0, false, codes.OK},
		{"boundary", "a config at exactly the limit restarts", ReconfigureMaxConfigBytes, false, codes.OK},
		{"boundary", "a config one byte past the limit is refused", ReconfigureMaxConfigBytes + 1, false, codes.FailedPrecondition},
		{"corner", "secrets don't count: they travel in the memfd, not the variable", ReconfigureMaxConfigBytes, true, codes.OK},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Logf("%s: %s; expected: %v", tc.category, tc.description, tc.expected)
			c, _ := newConfigServiceFixture(t)
			restarted := false
			c.reconfigureFunc = func(*xtcp_config.XtcpConfig) { restarted = true }
			in := validSetConfig()
			if tc.jsonBytes > 0 {
				padConfigJSON(t, in, tc.jsonBytes)
			}
			if tc.secrets {
				in.S3SecretKey = strings.Repeat("s", 4096)
				in.S3AccessKey = strings.Repeat("a", 4096)
			}
			_, err := c.Set(context.Background(), &xtcp_config.SetRequest{Config: in})
			if got := status.Code(err); got != tc.expected {
				t.Fatalf("Set code = %v, want %v (err %v)", got, tc.expected, err)
			}
			if restarted != (tc.expected == codes.OK) {
				t.Errorf("restarted = %v, want %v", restarted, tc.expected == codes.OK)
			}
		})
	}
}

// Empty credential fields inherit the running config's values (so a
// redacted Get → Set round-trip can't wipe creds).
func TestConfigService_Set_secretPreservation(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.config.S3SecretKey = "live-secret"
	c.config.S3AccessKey = "live-access"
	var got *xtcp_config.XtcpConfig
	c.reconfigureFunc = func(cfg *xtcp_config.XtcpConfig) { got = cfg }

	in := validSetConfig() // no S3 creds set → empty
	if _, err := c.Set(context.Background(), &xtcp_config.SetRequest{Config: in}); err != nil {
		t.Fatalf("Set err: %v", err)
	}
	if got.S3SecretKey != "live-secret" {
		t.Errorf("S3SecretKey = %q, want inherited 'live-secret'", got.S3SecretKey)
	}
	if got.S3AccessKey != "live-access" {
		t.Errorf("S3AccessKey = %q, want inherited 'live-access'", got.S3AccessKey)
	}
}

// An explicit non-empty credential in Set overrides the running value. The
// new value reaches the reconfigure hook but is not echoed in the response.
func TestConfigService_Set_secretOverride(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.config.S3SecretKey = "live-secret"
	var got *xtcp_config.XtcpConfig
	c.reconfigureFunc = func(cfg *xtcp_config.XtcpConfig) { got = cfg }

	in := validSetConfig()
	in.S3SecretKey = "new-secret"
	resp, err := c.Set(context.Background(), &xtcp_config.SetRequest{Config: in})
	if err != nil {
		t.Fatalf("Set err: %v", err)
	}
	if got.S3SecretKey != "new-secret" {
		t.Errorf("hook S3SecretKey = %q, want 'new-secret'", got.S3SecretKey)
	}
	if resp.Config.S3SecretKey != "" {
		t.Errorf("response S3SecretKey = %q, want redacted", resp.Config.S3SecretKey)
	}
}

// TestConfigService_responsesRedactSecrets checks every RPC that returns a
// config: none may carry S3 credentials or either listener auth secret, and
// none may blank the live config.
func TestConfigService_responsesRedactSecrets(t *testing.T) {
	withSecrets := func(cfg *xtcp_config.XtcpConfig) {
		cfg.S3SecretKey = "s3-secret"
		cfg.S3AccessKey = "s3-access"
		cfg.ListenerAuth = &xtcp_config.ListenerAuth{
			Mode: xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_RAW_TOKEN, RawToken: "read-token", HmacSharedKey: "read-key"}
		cfg.AdminListenerAuth = &xtcp_config.ListenerAuth{
			Mode: xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_RAW_TOKEN, RawToken: "admin-token", HmacSharedKey: "admin-key"}
	}
	tests := []struct {
		category    string
		description string
		call        func(*xtcpConfigService) (*xtcp_config.XtcpConfig, error)
		expected    string
	}{
		{"positive", "Get, the one READ method, returns a redacted config", func(c *xtcpConfigService) (*xtcp_config.XtcpConfig, error) {
			r, err := c.Get(context.Background(), &xtcp_config.GetRequest{})
			return r.GetConfig(), err
		}, "no secrets"},
		{"negative", "Set does not echo the secrets it copied back in from the running config", func(c *xtcpConfigService) (*xtcp_config.XtcpConfig, error) {
			c.reconfigureFunc = func(*xtcp_config.XtcpConfig) {}
			in := validSetConfig()
			in.ListenerAuth = &xtcp_config.ListenerAuth{Mode: xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_RAW_TOKEN}
			in.AdminListenerAuth = &xtcp_config.ListenerAuth{Mode: xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_RAW_TOKEN}
			r, err := c.Set(context.Background(), &xtcp_config.SetRequest{Config: in})
			return r.GetConfig(), err
		}, "no secrets"},
		{"negative", "SetPollFrequency used to return the live config", func(c *xtcpConfigService) (*xtcp_config.XtcpConfig, error) {
			r, err := c.SetPollFrequency(context.Background(), &xtcp_config.SetPollFrequencyRequest{
				PollFrequency: durationpb.New(2 * time.Second), PollTimeout: durationpb.New(time.Second)})
			return r.GetConfig(), err
		}, "no secrets"},
		{"negative", "SetS3Upload used to return the live config", func(c *xtcpConfigService) (*xtcp_config.XtcpConfig, error) {
			c.config.Dest = "s3parquet:bucket"
			r, err := c.SetS3Upload(context.Background(), &xtcp_config.SetS3UploadRequest{S3FlushInterval: durationpb.New(time.Minute)})
			return r.GetConfig(), err
		}, "no secrets"},
		{"corner", "SetEnvelopeFlush used to return the live config", func(c *xtcpConfigService) (*xtcp_config.XtcpConfig, error) {
			r, err := c.SetEnvelopeFlush(context.Background(), &xtcp_config.SetEnvelopeFlushRequest{EnvelopeFlushThresholdRows: 10})
			return r.GetConfig(), err
		}, "no secrets"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Logf("%s: %s; expected: %s", tc.category, tc.description, tc.expected)
			c, _ := newConfigServiceFixture(t)
			withSecrets(c.config)
			got, err := tc.call(c)
			if err != nil {
				t.Fatal(err)
			}
			text := prototext.Format(got)
			for _, secret := range []string{"s3-secret", "s3-access", "read-token", "read-key", "admin-token", "admin-key"} {
				if strings.Contains(text, secret) {
					t.Errorf("response carries %q", secret)
				}
			}
			if c.config.AdminListenerAuth.GetRawToken() != "admin-token" || c.config.S3SecretKey != "s3-secret" {
				t.Error("redaction mutated the live config")
			}
		})
	}
}

// Get redacts S3 credentials and does not mutate the live config.
func TestConfigService_Get_redactsSecrets(t *testing.T) {
	c, _ := newConfigServiceFixture(t)
	c.config.S3SecretKey = "live-secret"
	c.config.S3AccessKey = "live-access"
	resp, err := c.Get(context.Background(), &xtcp_config.GetRequest{})
	if err != nil {
		t.Fatalf("Get err: %v", err)
	}
	if resp.Config.S3SecretKey != "" || resp.Config.S3AccessKey != "" {
		t.Errorf("Get should redact S3 creds; got secret=%q access=%q",
			resp.Config.S3SecretKey, resp.Config.S3AccessKey)
	}
	// The live config must be untouched.
	if c.config.S3SecretKey != "live-secret" || c.config.S3AccessKey != "live-access" {
		t.Error("Get must not mutate the live config's credentials")
	}
}

// TestConfigService_Set_listeners: Set refuses a listener config the restart
// would refuse at startup, before the running daemon stops.
// TestConfigService_Set_listeners: Set refuses, before scheduling the
// restart, any listener set the restart would refuse at startup, and judges
// a Get → edit → Set round trip with the secrets it will run with. Each row
// starts from a running config holding a read and an admin token (admin
// mode unset, so inferred raw), takes Get's redacted copy, sets its
// listeners and calls Set.
func TestConfigService_Set_listeners(t *testing.T) {
	dir := t.TempDir()
	file := func(name string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("file-token\n"), mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	goodFile := file("token", 0o600)
	openFile := file("open-token", 0o644)
	missingFile := filepath.Join(dir, "missing")

	sock := func(name string, serves ...xtcp_config.EndpointClass) *xtcp_config.Listener {
		return &xtcp_config.Listener{Name: name, Endpoint: &xtcp_config.ListenerEndpoint{Address: "/run/xtcp2/" + name + ".sock"}, Serves: serves}
	}
	withAuth := func(l *xtcp_config.Listener, auth, admin *xtcp_config.ListenerAuth) *xtcp_config.Listener {
		l.Auth, l.AdminAuth = auth, admin
		return l
	}
	tokenFile := func(p string) *xtcp_config.ListenerAuth { return &xtcp_config.ListenerAuth{RawTokenFile: p} }
	ls := func(l ...*xtcp_config.Listener) []*xtcp_config.Listener { return l }

	tests := []struct {
		name, category, description string
		listeners                   []*xtcp_config.Listener
		expected                    codes.Code
	}{
		{"default_roundtrip", "positive", "no listeners: the default socket, with the running read token restored",
			nil, codes.OK},
		{"valid", "positive", "a valid listener set on the running tokens",
			ls(sock("m", listeners.Health, listeners.Metrics)), codes.OK},
		{"token_file", "positive", "a listener whose token file exists, mode 0600",
			ls(withAuth(sock("m", listeners.Metrics), tokenFile(goodFile), nil)), codes.OK},
		{"admin_inferred_roundtrip", "positive", "grpc-read and grpc-admin inheriting the redacted, mode-unset admin token: accepted once restored",
			ls(sock("g", listeners.GRPCRead, listeners.GRPCAdmin)), codes.OK},
		{"admin_inferred_roundtrip_http", "corner", "metrics and debug on one listener, the same inherited admin token",
			ls(sock("m", listeners.Health, listeners.Metrics, listeners.Debug)), codes.OK},
		{"class_twice", "negative", "a class served by two listeners",
			ls(sock("a", listeners.Metrics), sock("b", listeners.Metrics)), codes.InvalidArgument},
		{"inline_token", "negative", "a listener carrying its token inline",
			ls(withAuth(sock("m", listeners.Metrics), &xtcp_config.ListenerAuth{RawToken: "x"}, nil)), codes.InvalidArgument},
		{"missing_token_file", "negative", "a listener token file that does not exist is refused before the restart",
			ls(withAuth(sock("m", listeners.Metrics), tokenFile(missingFile), nil)), codes.InvalidArgument},
		{"open_token_file", "negative", "a world-readable listener token file is refused before the restart",
			ls(withAuth(sock("m", listeners.Metrics), tokenFile(openFile), nil)), codes.InvalidArgument},
		{"missing_admin_token_file", "boundary", "only the admin credential file is missing",
			ls(withAuth(sock("g", listeners.GRPCAdmin), nil, tokenFile(missingFile))), codes.InvalidArgument},
		{"untyped_tcp", "corner", "a TCP address without network=tcp",
			ls(&xtcp_config.Listener{Name: "m", Endpoint: &xtcp_config.ListenerEndpoint{Address: ":9088"}, Serves: []xtcp_config.EndpointClass{listeners.Metrics}}), codes.InvalidArgument},
	}
	for _, tc := range tests {
		t.Run(tc.category+"/"+tc.name, func(t *testing.T) {
			t.Logf("%s: %s; expected: %v", tc.category, tc.description, tc.expected)
			c, _ := newConfigServiceFixture(t)
			running := validSetConfig()
			running.ListenerAuth = &xtcp_config.ListenerAuth{Mode: xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_RAW_TOKEN, RawToken: "read-token"}
			running.AdminListenerAuth = &xtcp_config.ListenerAuth{RawToken: "admin-token"}
			c.config = running
			var restarted *xtcp_config.XtcpConfig
			c.reconfigureFunc = func(cfg *xtcp_config.XtcpConfig) { restarted = cfg }

			got, err := c.Get(context.Background(), &xtcp_config.GetRequest{})
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			cfg := got.GetConfig()
			cfg.Listeners = tc.listeners
			resp, err := c.Set(context.Background(), &xtcp_config.SetRequest{Config: cfg})
			if code := status.Code(err); code != tc.expected {
				t.Fatalf("%s: code = %v (%v), want %v", tc.description, code, err, tc.expected)
			}
			if tc.expected != codes.OK {
				if restarted != nil {
					t.Errorf("%s: a refused Set scheduled the restart", tc.description)
				}
				return
			}
			if restarted == nil {
				t.Fatalf("%s: Set returned OK without scheduling the restart", tc.description)
			}
			if a := restarted.GetAdminListenerAuth().GetRawToken(); a != "admin-token" {
				t.Errorf("%s: restart admin token = %q, want the running one restored", tc.description, a)
			}
			// The probe resolved a clone: file contents never reach the
			// restart config or the response.
			for _, l := range append(restarted.GetListeners(), resp.GetConfig().GetListeners()...) {
				if l.GetAuth().GetRawToken() != "" || l.GetAdminAuth().GetRawToken() != "" {
					t.Errorf("%s: listener %q carries a token read from its file", tc.description, l.GetName())
				}
			}
		})
	}
}
