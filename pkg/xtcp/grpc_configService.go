package xtcp

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"buf.build/go/protovalidate"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
	"github.com/randomizedcoder/xtcp2/pkg/listenerauth"
	"github.com/randomizedcoder/xtcp2/pkg/listeners"
	"github.com/randomizedcoder/xtcp2/pkg/secretfile"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

// ReconfigureMaxConfigBytes bounds the protojson config, secrets blanked,
// that Set's soft restart carries to the exec'd image in one environment
// variable. The kernel caps each environment string at MAX_ARG_STRLEN, 32
// pages (128 KiB), and the variable's name, '=' and the NUL need room out of
// that, so execve would fail with E2BIG past it.
const ReconfigureMaxConfigBytes = 32*4096 - 64

type xtcpConfigService struct {
	xtcp_config.UnimplementedConfigServiceServer

	ctx context.Context

	config *xtcp_config.XtcpConfig

	changePollFrequencyCh *chan time.Duration
	pollRequestCh         *chan struct{}
	pollBurstCh           *chan pollBurst
	setS3FlushCh          *chan s3FlushControl

	// envelopeMu guards the envelope flush thresholds on config. It is the
	// same lock the deserialize hot path holds while reading them, so
	// SetEnvelopeFlush must take it to mutate them race-free (points at
	// XTCP.envelopeMu).
	envelopeMu *sync.Mutex

	// reconfigureFunc is the process-level soft-restart hook (see
	// XTCP.reconfigureFunc). Set implements a full-config change by invoking
	// it; nil → Set returns Unavailable.
	reconfigureFunc func(*xtcp_config.XtcpConfig)

	pC *prometheus.CounterVec
	pH *prometheus.SummaryVec

	debugLevel uint32
}

// NewXtcpConfigService builds the gRPC ConfigService. The reg argument
// is the prometheus.Registerer the service's CounterVec + SummaryVec are
// registered into; pass nil to use prometheus.DefaultRegisterer (the
// production default). Tests inject a fresh prometheus.NewRegistry() so
// the constructor can be called more than once per process.
func NewXtcpConfigService(
	ctx context.Context,
	reg prometheus.Registerer,
	config *xtcp_config.XtcpConfig,
	changePollFrequencyCh *chan time.Duration,
	pollRequestCh *chan struct{},
	pollBurstCh *chan pollBurst,
	setS3FlushCh *chan s3FlushControl,
	envelopeMu *sync.Mutex,
	reconfigureFunc func(*xtcp_config.XtcpConfig),
	debugLevel uint32) *xtcpConfigService {

	c := new(xtcpConfigService)

	c.debugLevel = debugLevel
	c.ctx = ctx

	c.config = config

	c.changePollFrequencyCh = changePollFrequencyCh
	c.pollRequestCh = pollRequestCh
	c.pollBurstCh = pollBurstCh
	c.setS3FlushCh = setS3FlushCh
	c.envelopeMu = envelopeMu
	c.reconfigureFunc = reconfigureFunc

	if reg == nil {
		reg = prometheus.DefaultRegisterer
	}
	factory := promauto.With(reg)

	c.pC = factory.NewCounterVec(
		prometheus.CounterOpts{
			Subsystem: "xtcp_config_grpc",
			Name:      promNameCounts,
			Help:      promHelpCounts,
		},
		promLabels,
	)

	c.pH = factory.NewSummaryVec(
		prometheus.SummaryOpts{
			Subsystem: "xtcp_config_grpc",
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

	return c
}

func (c *xtcpConfigService) Get(
	ctx context.Context, in *xtcp_config.GetRequest) (*xtcp_config.GetResponse, error) {

	c.pC.WithLabelValues("Get", "start", "counter").Inc()

	if err := protovalidate.Validate(in); err != nil {
		c.pC.WithLabelValues("Get", "Validate", "error").Inc()
		if c.debugLevel > 10 {
			log.Println("Get config validation failed:", err)
		}
		err = status.Error(codes.InvalidArgument, err.Error())
		return nil, err
	}

	redacted, err := c.redactedConfig()
	if err != nil {
		c.pC.WithLabelValues("Get", "clone", "error").Inc()
		return nil, err
	}

	resp := &xtcp_config.GetResponse{
		Config: redacted,
	}

	return resp, nil
}

func (c *xtcpConfigService) Set(
	ctx context.Context, in *xtcp_config.SetRequest) (*xtcp_config.SetResponse, error) {

	c.pC.WithLabelValues("Set", "start", "counter").Inc()

	if in.Config == nil {
		c.pC.WithLabelValues("Set", "nilConfig", "error").Inc()
		return nil, status.Error(codes.InvalidArgument, "config is required")
	}

	// Validate the incoming full config (all XtcpConfig required-field /
	// CEL rules) before we commit to a restart.
	if err := protovalidate.Validate(in.Config); err != nil {
		c.pC.WithLabelValues("Set", "Validate", "error").Inc()
		if c.debugLevel > 10 {
			log.Println("Set config validation failed:", err)
		}
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// Reject a config that turns on a compile-time-gated enricher this binary
	// does not contain. Set ends in syscall.Exec of the SAME binary (see
	// execSelfWithConfig), so a missing `enrich_<feature>` build tag cannot be
	// resolved by restarting — accepting it would soft-restart the daemon into
	// a config it can never honor and silently leave the columns empty. The
	// startup path makes the same check fatal; here it is a FailedPrecondition
	// so the running daemon keeps serving its old, working config.
	if err := checkConfigEnrichersCompiledIn(in.Config); err != nil {
		c.pC.WithLabelValues("Set", "enricherNotCompiledIn", "error").Inc()
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}

	// Same reasoning for the build-tag-gated debug writers (the netlink
	// capture writer, the file destination): a binary built without them
	// cannot be restarted into using them.
	if err := CheckBuildSupport(in.Config); err != nil {
		c.pC.WithLabelValues("Set", "notCompiledIn", "error").Inc()
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	if err := CheckS3Transport(in.Config); err != nil {
		c.pC.WithLabelValues("Set", "s3Transport", "error").Inc()
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	// Secret preservation: an operator does Get → edit → Set, and Get redacts
	// the S3 credentials (see below). Empty credential fields therefore mean
	// "unchanged", not "clear" — inherit them from the running config so a
	// round-trip can never wipe the daemon's creds.
	if in.Config.S3SecretKey == "" {
		in.Config.S3SecretKey = c.config.S3SecretKey
	}
	if in.Config.S3AccessKey == "" {
		in.Config.S3AccessKey = c.config.S3AccessKey
	}
	preserveAuthSecrets(in.Config.ListenerAuth, c.config.ListenerAuth)
	preserveCaps(in.Config, c.config)
	preserveAuthSecrets(in.Config.AdminListenerAuth, c.config.AdminListenerAuth)
	if _, err := listenerauth.NewPolicy(in.Config.ListenerAuth, in.Config.AdminListenerAuth, nil); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	// Resolve the listeners as the restart will: the rules (one listener per
	// class, no inline credentials, auth off only on a socket or loopback,
	// ...), every credential file read, every auth policy built. Anything the
	// restart would refuse at startup, after this daemon has stopped, is
	// refused here instead. After the secret preservation above, so a
	// Get → Set round-trip is judged with the credentials it will run with;
	// on a clone, so the file contents never enter in.Config or the response.
	probe, ok := proto.Clone(in.Config).(*xtcp_config.XtcpConfig)
	if !ok {
		c.pC.WithLabelValues("Set", "clone", "error").Inc()
		return nil, status.Error(codes.Internal, "config clone failed")
	}
	if _, _, err := listeners.Resolve(probe, secretfile.Read); err != nil {
		c.pC.WithLabelValues("Set", "listeners", "error").Inc()
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// The soft-restart hook is only wired in the real daemon (cmd/xtcp2).
	// Embedded/test callers leave it nil — there is nothing to restart.
	if c.reconfigureFunc == nil {
		c.pC.WithLabelValues("Set", "noReconfigure", "error").Inc()
		return nil, status.Error(codes.Unavailable, "runtime reconfigure is not available in this deployment")
	}

	if c.debugLevel > 10 {
		log.Printf("Set: reconfigure requested (dest:%q marshal:%q) — soft restart",
			in.Config.Dest, in.Config.MarshalTo)
	}

	// Hand the validated config to the process-level hook, which records it
	// and triggers a graceful shutdown ending in syscall.Exec into the new
	// config. The cancel is delayed slightly there so this response flushes
	// to the client first.
	// Clone before handing the config over: the response must not echo the
	// secrets that were just copied back in, and the hook owns in.Config.
	resp, ok := proto.Clone(in.Config).(*xtcp_config.XtcpConfig)
	if !ok {
		c.pC.WithLabelValues("Set", "clone", "error").Inc()
		return nil, status.Error(codes.Internal, "config clone failed")
	}
	RedactSecrets(resp)

	// The restart carries resp's JSON, the same config with the same secrets
	// blanked, in the environment; refuse one execve could not carry while
	// the daemon still runs the old config.
	js, err := protojson.Marshal(resp)
	if err != nil {
		c.pC.WithLabelValues("Set", "marshal", "error").Inc()
		return nil, status.Error(codes.Internal, err.Error())
	}
	if len(js) > ReconfigureMaxConfigBytes {
		c.pC.WithLabelValues("Set", "tooLarge", "error").Inc()
		return nil, status.Errorf(codes.FailedPrecondition,
			"config is %d bytes as JSON, past the %d a soft restart can carry", len(js), ReconfigureMaxConfigBytes)
	}

	c.reconfigureFunc(in.Config)
	c.pC.WithLabelValues("Set", "reconfigure", "counter").Inc()

	return &xtcp_config.SetResponse{Config: resp}, nil
}

// redactedConfig clones the running config and blanks every secret. Every
// ConfigService response that carries a config goes through it, so a read
// credential (which reaches Get) and the runtime setters never hand out S3
// credentials or listener auth secrets. The clone is taken under envelopeMu,
// the lock SetEnvelopeFlush and the deserialize hot path share.
func (c *xtcpConfigService) redactedConfig() (*xtcp_config.XtcpConfig, error) {
	c.envelopeMu.Lock()
	redacted, ok := proto.Clone(c.config).(*xtcp_config.XtcpConfig)
	c.envelopeMu.Unlock()
	if !ok {
		return nil, status.Error(codes.Internal, "config clone failed")
	}
	RedactSecrets(redacted)
	return redacted, nil
}

// RedactSecrets blanks secrets in place. Set treats empty secret fields as
// "unchanged", so a Get → edit → Set round-trip preserves them. It is the one
// list of secret fields: the soft restart's splitSecrets blanks with it too.
func RedactSecrets(cfg *xtcp_config.XtcpConfig) {
	cfg.S3SecretKey = ""
	cfg.S3AccessKey = ""
	auths := make([]*xtcp_config.ListenerAuth, 0, 2+2*len(cfg.GetListeners()))
	auths = append(auths, cfg.ListenerAuth, cfg.AdminListenerAuth)
	// Per-listener credentials are file paths (listeners refuse them inline),
	// so there is nothing to carry across a soft restart; blank any inline
	// value anyway so a response can never echo one.
	for _, l := range cfg.GetListeners() {
		auths = append(auths, l.GetAuth(), l.GetAdminAuth())
	}
	for _, a := range auths {
		if a != nil {
			a.RawToken = ""
			a.HmacSharedKey = ""
		}
	}
}

// preserveAuthSecrets copies running secrets into an incoming auth block whose
// secret fields are empty.
func preserveAuthSecrets(in, running *xtcp_config.ListenerAuth) {
	if in == nil || running == nil {
		return
	}
	if in.RawToken == "" {
		in.RawToken = running.RawToken
	}
	if in.HmacSharedKey == "" {
		in.HmacSharedKey = running.HmacSharedKey
	}
}

func (c *xtcpConfigService) SetPollFrequency(
	ctx context.Context, in *xtcp_config.SetPollFrequencyRequest) (*xtcp_config.SetPollFrequencyResponse, error) {

	c.pC.WithLabelValues("SetPollFrequency", "start", "counter").Inc()

	if c.debugLevel > 10 {
		log.Printf("SetPollFrequency in.PollFrequency:%0.2f in.PollTimeout:%0.2f",
			in.PollFrequency.AsDuration().Seconds(), in.PollTimeout.AsDuration().Seconds())
	}

	if err := protovalidate.Validate(in); err != nil {
		c.pC.WithLabelValues("SetPollFrequency", "Validate", "error").Inc()
		if c.debugLevel > 10 {
			log.Println("SetPollFrequency config validation failed:", err)
		}
		err = status.Error(codes.InvalidArgument, err.Error())
		return nil, err
	}

	c.config.PollFrequency = in.PollFrequency
	c.config.PollTimeout = in.PollTimeout

	// Send the new poll frequency to the poller. The channel is buffered
	// (size 2), so two sends can succeed without a reader; the third
	// would block forever — pegging the gRPC handler goroutine — if the
	// poller stopped reading (mid-shutdown, paused, etc.). Use ctx-aware
	// select with a non-blocking default fallback so a coalesced
	// frequency-change is dropped (the next caller will resend) rather
	// than wedging the RPC.
	select {
	case *c.changePollFrequencyCh <- c.config.PollFrequency.AsDuration():
	case <-ctx.Done():
		c.pC.WithLabelValues("SetPollFrequency", "ctxDone", "count").Inc()
		return nil, status.Error(codes.Canceled, ctx.Err().Error())
	case <-c.ctx.Done():
		c.pC.WithLabelValues("SetPollFrequency", "serverCtxDone", "count").Inc()
		return nil, status.Error(codes.Unavailable, "server shutting down")
	default:
		c.pC.WithLabelValues("SetPollFrequency", "chFull", "count").Inc()
	}

	if c.debugLevel > 10 {
		log.Printf("SetPollFrequency c.config.PollFrequency:%0.2f c.config.PollTimeout:%0.2f",
			c.config.PollFrequency.AsDuration().Seconds(), c.config.PollTimeout.AsDuration().Seconds())
	}

	cfg, err := c.redactedConfig()
	if err != nil {
		c.pC.WithLabelValues("SetPollFrequency", "clone", "error").Inc()
		return nil, err
	}
	return &xtcp_config.SetPollFrequencyResponse{Config: cfg}, nil
}

// TriggerPoll fires a single poll immediately without changing the configured
// cadence, by poking the poller's pollRequestCh (the same primitive the
// PollFlatRecords stream uses). The poll is coalesced if a dump is already in
// flight. The ctx-aware non-blocking select mirrors SetPollFrequency: never
// wedge the RPC goroutine if the poller has stopped reading.
func (c *xtcpConfigService) TriggerPoll(
	ctx context.Context, in *xtcp_config.TriggerPollRequest) (*xtcp_config.TriggerPollResponse, error) {

	c.pC.WithLabelValues("TriggerPoll", "start", "counter").Inc()

	if err := protovalidate.Validate(in); err != nil {
		c.pC.WithLabelValues("TriggerPoll", "Validate", "error").Inc()
		if c.debugLevel > 10 {
			log.Println("TriggerPoll validation failed:", err)
		}
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	select {
	case *c.pollRequestCh <- struct{}{}:
	case <-ctx.Done():
		c.pC.WithLabelValues("TriggerPoll", "ctxDone", "count").Inc()
		return nil, status.Error(codes.Canceled, ctx.Err().Error())
	case <-c.ctx.Done():
		c.pC.WithLabelValues("TriggerPoll", "serverCtxDone", "count").Inc()
		return nil, status.Error(codes.Unavailable, "server shutting down")
	default:
		// pollRequestCh already has a poll queued (buffer full) — the pending
		// poll subsumes this request, so dropping it is correct, not an error.
		c.pC.WithLabelValues("TriggerPoll", "chFull", "count").Inc()
	}

	return &xtcp_config.TriggerPollResponse{}, nil
}

// TriggerPollBurst schedules a burst of in.Count polls, in.Interval apart, and
// returns immediately; pollBurstRunner drives the spacing. Records flow to the
// configured destination (and any connected PollFlatRecords stream). Requires
// interval > poll_timeout so each poll completes before the next fires (the
// pollTimeoutTimer force-zeroes the in-flight count by poll_timeout), which
// guarantees no poll is dropped as alreadyPolling.
func (c *xtcpConfigService) TriggerPollBurst(
	ctx context.Context, in *xtcp_config.TriggerPollBurstRequest) (*xtcp_config.TriggerPollBurstResponse, error) {

	c.pC.WithLabelValues("TriggerPollBurst", "start", "counter").Inc()

	if err := protovalidate.Validate(in); err != nil {
		c.pC.WithLabelValues("TriggerPollBurst", "Validate", "error").Inc()
		if c.debugLevel > 10 {
			log.Println("TriggerPollBurst validation failed:", err)
		}
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	interval := in.Interval.AsDuration()
	pollTimeout := c.config.PollTimeout.AsDuration()
	if interval <= pollTimeout {
		c.pC.WithLabelValues("TriggerPollBurst", "intervalTooShort", "error").Inc()
		return nil, status.Errorf(codes.InvalidArgument,
			"interval %s must exceed poll_timeout %s so each poll completes before the next fires",
			interval, pollTimeout)
	}

	select {
	case *c.pollBurstCh <- pollBurst{count: in.Count, interval: interval}:
	case <-ctx.Done():
		c.pC.WithLabelValues("TriggerPollBurst", "ctxDone", "count").Inc()
		return nil, status.Error(codes.Canceled, ctx.Err().Error())
	case <-c.ctx.Done():
		c.pC.WithLabelValues("TriggerPollBurst", "serverCtxDone", "count").Inc()
		return nil, status.Error(codes.Unavailable, "server shutting down")
	default:
		// pollBurstCh is size 1 with a single consumer, so a full channel
		// means a burst is already running. Reject rather than queue.
		c.pC.WithLabelValues("TriggerPollBurst", "burstBusy", "count").Inc()
		return nil, status.Error(codes.ResourceExhausted, "a poll burst is already running")
	}

	if c.debugLevel > 10 {
		log.Printf("TriggerPollBurst scheduled count:%d interval:%s", in.Count, interval)
	}

	return &xtcp_config.TriggerPollBurstResponse{Count: in.Count, Interval: in.Interval}, nil
}

// SetS3Upload changes the s3parquet upload timing at runtime: the
// staleness-flush timer and/or the byte-cap threshold. It mutates the shared
// config (so a subsequent Get reflects it) and signals the s3parquet worker
// via setS3FlushCh. Only effective when the destination is s3parquet; other
// destinations have no consumer, so it fails fast with FailedPrecondition.
func (c *xtcpConfigService) SetS3Upload(
	ctx context.Context, in *xtcp_config.SetS3UploadRequest) (*xtcp_config.SetS3UploadResponse, error) {

	c.pC.WithLabelValues("SetS3Upload", "start", "counter").Inc()

	if err := protovalidate.Validate(in); err != nil {
		c.pC.WithLabelValues("SetS3Upload", "Validate", "error").Inc()
		if c.debugLevel > 10 {
			log.Println("SetS3Upload validation failed:", err)
		}
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if !strings.HasPrefix(c.config.Dest, schemeS3Parquet+":") {
		c.pC.WithLabelValues("SetS3Upload", "notS3Parquet", "error").Inc()
		return nil, status.Errorf(codes.FailedPrecondition,
			"destination %q is not s3parquet; SetS3Upload has no effect", c.config.Dest)
	}

	var ctrl s3FlushControl
	if in.S3FlushInterval != nil {
		c.config.S3FlushInterval = in.S3FlushInterval
		d := in.S3FlushInterval.AsDuration()
		ctrl.interval = &d
	}
	if in.S3ParquetFlushThresholdBytes > 0 {
		c.config.S3ParquetFlushThresholdBytes = in.S3ParquetFlushThresholdBytes
		b := in.S3ParquetFlushThresholdBytes
		ctrl.thresholdBytes = &b
	}

	select {
	case *c.setS3FlushCh <- ctrl:
	case <-ctx.Done():
		c.pC.WithLabelValues("SetS3Upload", "ctxDone", "count").Inc()
		return nil, status.Error(codes.Canceled, ctx.Err().Error())
	case <-c.ctx.Done():
		c.pC.WithLabelValues("SetS3Upload", "serverCtxDone", "count").Inc()
		return nil, status.Error(codes.Unavailable, "server shutting down")
	default:
		// Buffered (size 2); a full channel means the worker hasn't drained
		// prior changes yet. Config is already updated; drop the signal and
		// let the next call reconcile.
		c.pC.WithLabelValues("SetS3Upload", "chFull", "count").Inc()
	}

	if c.debugLevel > 10 {
		log.Printf("SetS3Upload interval:%v thresholdBytes:%d", ctrl.interval, in.S3ParquetFlushThresholdBytes)
	}

	cfg, err := c.redactedConfig()
	if err != nil {
		c.pC.WithLabelValues("SetS3Upload", "clone", "error").Inc()
		return nil, err
	}
	return &xtcp_config.SetS3UploadResponse{Config: cfg}, nil
}

// envelopeFlushAboveBelt is the Go-side half of the #340 bound (the
// proto lte rule is the constant; this is the belt). Its own test pins
// the constants; the handler test pins the rule. They must agree — a
// request at the ceiling is the worst legal shape, above it nothing a
// deployment can mean.
func envelopeFlushAboveBelt(bytes, rows uint32) bool {
	return bytes > EnvelopeFlushThresholdBytesMaxCst || rows > EnvelopeFlushThresholdRowsMaxCst
}

// SetEnvelopeFlush changes the in-flight protobufList envelope flush
// thresholds at runtime. A 0 field is left unchanged; the at-least-one CEL
// rule rejects an all-zero request. Unlike SetS3Upload there is no channel
// handoff: the deserialize hot path re-reads these two fields from config on
// every append, so the write takes effect on the next record. The write is
// done under envelopeMu — the same lock the hot path holds while reading the
// thresholds (deserialize.go) — so it is race-free.
func (c *xtcpConfigService) SetEnvelopeFlush(
	ctx context.Context, in *xtcp_config.SetEnvelopeFlushRequest) (*xtcp_config.SetEnvelopeFlushResponse, error) {

	c.pC.WithLabelValues("SetEnvelopeFlush", "start", "counter").Inc()

	if err := protovalidate.Validate(in); err != nil {
		c.pC.WithLabelValues("SetEnvelopeFlush", "Validate", "error").Inc()
		if c.debugLevel > 10 {
			log.Println("SetEnvelopeFlush validation failed:", err)
		}
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// The Go belt beside the proto rule (#340): refuse values above the
	// ceiling even if a future path reached this write without Validate —
	// the same refusal, the same code, no second failure mode.
	if envelopeFlushAboveBelt(in.GetEnvelopeFlushThresholdBytes(), in.GetEnvelopeFlushThresholdRows()) {
		c.pC.WithLabelValues("SetEnvelopeFlush", "maxExceeded", "error").Inc()
		if c.debugLevel > 10 {
			log.Printf("SetEnvelopeFlush above the cap: bytes:%d rows:%d",
				in.GetEnvelopeFlushThresholdBytes(), in.GetEnvelopeFlushThresholdRows())
		}
		return nil, status.Errorf(codes.InvalidArgument,
			"envelope flush thresholds above the cap (max %d bytes, %d rows) — no deployment can mean 4 GiB",
			EnvelopeFlushThresholdBytesMaxCst, EnvelopeFlushThresholdRowsMaxCst)
	}

	c.envelopeMu.Lock()
	if in.EnvelopeFlushThresholdBytes > 0 {
		c.config.EnvelopeFlushThresholdBytes = in.EnvelopeFlushThresholdBytes
	}
	if in.EnvelopeFlushThresholdRows > 0 {
		c.config.EnvelopeFlushThresholdRows = in.EnvelopeFlushThresholdRows
	}
	c.envelopeMu.Unlock()

	if c.debugLevel > 10 {
		log.Printf("SetEnvelopeFlush bytes:%d rows:%d",
			in.EnvelopeFlushThresholdBytes, in.EnvelopeFlushThresholdRows)
	}

	cfg, err := c.redactedConfig()
	if err != nil {
		c.pC.WithLabelValues("SetEnvelopeFlush", "clone", "error").Inc()
		return nil, err
	}
	return &xtcp_config.SetEnvelopeFlushResponse{Config: cfg}, nil
}

// preserveCaps keeps the running daemon's tenant caps (-maxDumpBytes,
// -maxRecordsPerNetns, -maxNetns, -maxRecordsPerPoll, -maxNetnsPerOwner,
// -maxNetnsAddsPerReconcile, -reconcileTimeout, -nsDiscovery (the method is
// chosen once, before the first reconcile), the sockstat ring sizing and
// the S3 queue bounds -s3QueueDepth and -s3MaxBufferedBytes, and the spill
// -s3SpillDir and -s3SpillMaxBytes) across a Set. They bound what a workload
// can cost the collector, so they are startup-only: a Set that omitted them
// would otherwise turn them off (0), and one that raised them would undo the
// bound from the admin plane. The spill dir also keeps the admin plane from
// pointing the daemon's file writes at another path. Change them with flags
// or env and a restart.
func preserveCaps(in, running *xtcp_config.XtcpConfig) {
	in.MaxDumpBytes = running.GetMaxDumpBytes()
	in.MaxRecordsPerNetns = running.GetMaxRecordsPerNetns()
	in.MaxNetns = running.GetMaxNetns()
	in.MaxRecordsPerPoll = running.GetMaxRecordsPerPoll()
	in.IoUringSockstatBatchSize = running.GetIoUringSockstatBatchSize()
	in.IoUringSockstatWorkers = running.GetIoUringSockstatWorkers()
	in.MaxNetnsPerOwner = running.GetMaxNetnsPerOwner()
	in.MaxNetnsAddsPerReconcile = running.GetMaxNetnsAddsPerReconcile()
	in.NsDiscovery = running.GetNsDiscovery()
	in.S3QueueDepth = running.GetS3QueueDepth()
	in.S3MaxBufferedBytes = running.GetS3MaxBufferedBytes()
	in.S3SpillDir = running.GetS3SpillDir()
	in.S3SpillMaxBytes = running.GetS3SpillMaxBytes()
	in.ReconcileTimeout = nil
	if rt := running.GetReconcileTimeout(); rt != nil {
		in.ReconcileTimeout = durationpb.New(rt.AsDuration())
	}
}
