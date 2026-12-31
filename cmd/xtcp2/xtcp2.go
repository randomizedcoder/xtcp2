package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	runtimeDebug "runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"buf.build/go/protovalidate"
	"github.com/grafana/pyroscope-go"
	"github.com/pkg/profile"
	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
	"github.com/randomizedcoder/xtcp2/pkg/listener"
	"github.com/randomizedcoder/xtcp2/pkg/listenerauth"
	"github.com/randomizedcoder/xtcp2/pkg/listeners"
	"github.com/randomizedcoder/xtcp2/pkg/misc"
	"github.com/randomizedcoder/xtcp2/pkg/xtcp"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	debugLevelCst = 111

	signalChannelSizeCst = 10
	cancelSleepTimeCst   = 5 * time.Second

	// reconfigureEnvKey carries a full XtcpConfig (protojson) across a
	// soft-restart syscall.Exec. When set at startup it wins over flags/env.
	reconfigureEnvKey = "XTCP_CONFIG_JSON"
	// reconfigureGraceDelay is how long the reconfigure hook waits before
	// canceling the run context, so the gRPC Set response flushes to the
	// client before graceful shutdown + re-exec begin.
	reconfigureGraceDelay = 200 * time.Millisecond

	promListenCst                = ":9088" // [::1]:9088
	promPathCst                  = "/metrics"
	promMaxRequestsInFlight      = 10
	promEnableOpenMetrics        = true
	listenNetworkCst             = ""
	unixSocketModeCst       uint = 0o600
	unlinkStaleSocketCst         = true

	nltimeoutCst      = 1000
	pollFrequencyCst  = 10 * time.Second
	pollTimeoutCst    = 5 * time.Second
	maxLoopsCst       = 0
	netlinkersCst     = 2
	nlmsgSeqCst       = 666
	packetSizeCst     = 0
	packetSizeMplyCst = 8

	WriteFilesCst     = 0
	DestWriteFilesCst = 10

	capturePathCst = "./"
	// capturePathCst = "../../pkg/xtcpnl/testdata/netlink_packets_capture/"

	modulusCst = 1 // 2000

	// protobufList (Kafka path, length-delimited Envelope), protoJson,
	// protoText, msgpack (per-record debug formats).
	marshalCst = "protobufList"

	// envelopeFlushBytesCst caps the in-flight protobufList Envelope's
	// uncompressed marshaled byte size before deserialize.go triggers
	// an early mid-poll flush. Use as a safety net against pathological
	// per-record sizes; for everyday batch sizing prefer the row cap
	// below. 0 = use daemon's compile-time default
	// (EnvelopeFlushThresholdBytesCst, currently 768 KiB).
	envelopeFlushBytesCst = 0

	// envelopeFlushRowsCst caps the in-flight Envelope's row count
	// before deserialize.go triggers an early mid-poll flush. Cheap
	// (O(1) per append) and predictable. Whichever cap (rows or bytes)
	// trips first wins. 0 = use daemon's compile-time default
	// (EnvelopeFlushThresholdRowsCst, currently 10000 — aligned with
	// ClickHouse's kafka_max_rows_per_message).
	envelopeFlushRowsCst = 0

	// kafkaCompressionCst chooses the producer-batch compression codec.
	// Default "" → franz-go's broker-negotiated preference list (zstd
	// preferred). Explicit codec name pins one. See xtcp_config.proto
	// for the full menu; resolveKafkaCompression in destinations_kafka.go
	// validates the value at startup.
	kafkaCompressionCst = ""

	// s3parquet destination defaults. All empty/zero by default — only
	// kick in when -dest is s3parquet:... and the operator sets these
	// via flag or env. Picked up by the dest_s3parquet build-tagged
	// destination; on a binary built without -tags dest_s3parquet
	// these fields are wired through harmlessly.
	s3EndpointCst                        = ""
	s3BucketCst                          = ""
	s3PrefixCst                          = ""
	s3AccessKeyCst                       = ""
	s3SecretKeyCst                       = ""
	s3RegionCst                          = ""
	s3SkipBucketProbeCst                 = false
	s3ParquetFlushThresholdBytesCst uint = 0

	// Fleet jitter & upload backoff defaults (thundering-herd avoidance). See
	// docs/design-jitter-and-backoff.md. A 0 pct disables the corresponding
	// jitter (restoring deterministic behavior); the two 0-valued durations
	// mean "derive from poll_frequency" (see the s3parquet destination).
	pollJitterPctCst             uint   = 20
	s3FlushIntervalCst                  = 0 * time.Second
	s3FlushJitterPctCst          uint   = 20
	s3FlushThresholdJitterPctCst uint   = 20
	s3UploadMaxAttemptsCst       uint   = 10
	s3UploadBackoffCapCst               = 0 * time.Second
	s3QueueDepthCst              uint   = 16
	s3MaxBufferedBytesCst        uint64 = 64 * 1024 * 1024
	s3SpillMaxBytesCst           uint64 = 1024 * 1024 * 1024

	// tcp destination delivery bounds (#345/#339): the write deadline,
	// queue depth and byte bound handed to the tcp worker.
	tcpWriteTimeoutCst            = 30 * time.Second
	tcpQueueDepthCst       uint   = 16
	tcpMaxBufferedBytesCst uint64 = 0 // 0 = no byte bound (depth alone)

	// Namespace-reconcile cadence defaults (Method B /proc-scan discovery).
	// reconcileBeforePoll ties discovery to poll cadence (reconcile before each
	// poll) and is the real discovery mechanism. The background reconcile is now
	// just an occasional safety-net / confirmation: with the pre-poll reconcile
	// carrying discovery, it is expected to find nothing (mapReconciler dels/
	// stores stay 0 in Prometheus), so the default is deliberately long — 6h,
	// just enough to catch a hypothetical missed namespace and to let operators
	// confirm from the counters that the background pass is redundant. 0 disables
	// it entirely (the startup reconcile still runs once).
	reconcileFrequencyCst  = 6 * time.Hour
	reconcileBeforePollCst = true

	// Caps on what one namespace, or the number of namespaces, can cost the
	// collector (-maxDumpBytes, -maxRecordsPerNetns, -maxNetns). Generous
	// enough that no healthy host meets them; 0 turns a cap off. Provisional
	// until a fleet baseline is measured.
	maxDumpBytesCst       uint64 = 256 << 20
	maxRecordsPerNetnsCst uint64 = 1 << 18
	maxNetnsCst           uint   = 4096

	// Per-poll record budget across all namespaces (-maxRecordsPerPoll),
	// enforced before the dump from each namespace's sockstat count; and the
	// io_uring batch / io-wq worker cap for those reads.
	maxRecordsPerPollCst        uint64 = 1 << 20
	ioUringSockstatBatchSizeCst uint   = 64
	ioUringSockstatWorkersCst   uint   = 4

	// Reconcile limits: a time budget on the namespace scan, a per-owner
	// namespace quota and a cap on adds per reconcile.
	reconcileTimeoutCst              = 1 * time.Second
	maxNetnsPerOwnerCst         uint = 64
	maxNetnsAddsPerReconcileCst uint = 256
	// nsDiscoveryCst: listns(2) where it can be trusted, else the /proc scan.
	nsDiscoveryCst = "auto"

	// Pyroscope continuous-profiling defaults. Agent disabled when
	// pyroscopeUrlCst is empty; flip on via -pyroscopeUrl (or
	// PYROSCOPE_URL env, see environmentOverride).
	pyroscopeUrlCst            = ""
	pyroscopeAppNameCst        = "xtcp2"
	pyroscopeSampleHzCst  uint = 100
	pyroscopeUploadSecCst uint = 15

	// destCst is the `-dest` fallback used when the binary compiles in
	// several library destinations (the "full" flavor) — kafka is the
	// historical default. A binary with exactly one library destination
	// defaults to that destination instead; one with none defaults to
	// stdoutDestCst. See defaultDest.
	destCst = "kafka:redpanda-0:9092"
	// stdoutDestCst is the `-dest` default for the "min" flavor (no library
	// destinations compiled in): an always-compiled sink so the binary boots
	// without the operator having to pass -dest.
	stdoutDestCst = "stdout"
	// destCst = "udp:127.0.0.1:13000"
	// destCst = "nsq:nsqd:4150"
	// destCst = "nats:nats:8222"
	// destCst = "valkey:valkey:6379"
	// destCst = "null"

	topicCst = "xtcp"

	// relative to the container
	xtcpProtoFileCst  = "/xtcp_flat_record.proto"
	kafkaSchemaUrlCst = "http://localhost:18081"

	kafkaProduceTimeoutCst = 0 // not sure why this isn't working
	// kafkaProduceTimeoutCst = 30 * time.Second

	labelCst = ""
	tagCst   = ""

	locationCst           = ""
	hostnameCst           = ""
	resolveContainerIdCst = false

	// Best-effort metadata enrichment (all off by default; a failed
	// socket/sysfs read logs + bumps a counter and leaves the column empty).
	// Socket-path defaults match the fleet (see the enrichment spec).
	enrichContainerCst       = false
	dockerSocketCst          = "/run/docker.sock"
	enrichLldpCst            = false
	lldpdSocketCst           = "/run/lldpd.socket"
	lldpdVersionHintCst      = ""
	enrichNicCst             = false
	uplinkCountCst      uint = 2
	// uplinkInterfacesCst is a comma-separated override for the uplink NIC
	// selection; empty = auto-detect from the default routes.
	uplinkInterfacesCst = ""
	populateNsidCst     = false
	enrichLocalityCst   = false
	// localityRefreshIntervalCst throttles the full per-namespace rtnetlink
	// re-discovery: every namespace is re-dumped at most this often on the
	// reconcile path so interface/route changes are picked up within a minute.
	// New namespaces are dumped on the next reconcile regardless, and failed or
	// loopback-only namespaces retry on their own 30s-5m backoff. 0 = discover
	// each namespace once and never refresh (static topologies only).
	localityRefreshIntervalCst = 60 * time.Second
	// localityEventsCst keeps -enrichLocality on its timed re-dump until the
	// rtnetlink listener has soaked.
	localityEventsCst = false
	// eventsEnableCst: the rtnetlink events export is off by default
	// (docs/netlink/events-export.md) — an opt-in second stream beside the
	// record path.
	eventsEnableCst = false
	// eventsDestCst is where -eventsEnable writes: empty, so an operator who
	// enables the export without choosing a destination gets a startup error
	// (an empty -eventsDest path is rejected), never a silent no-op.
	eventsDestCst = ""
	// eventsFlushIntervalCst / eventsFlushThresholdRowsCst /
	// eventsFlushThresholdBytesCst: 0 means the EXM constants
	// (pkg/xtcp/events_export_policy.go), measured from the committed event
	// corpora — see the -eventsEnable flag's help text.
	eventsFlushIntervalCst       = 0
	eventsFlushThresholdRowsCst  = 0
	eventsFlushThresholdBytesCst = 0
	// ASN enrichment is off by default and the artifact path has no sensible
	// default. asnRefreshIntervalCst re-stats the artifact hourly and reloads it
	// only when its size/mtime changed, so a refreshed — or late-arriving —
	// ipfeed-collector file is picked up without a restart. 0 = load once.
	enrichAsnCst           = false
	asnDbPathCst           = ""
	asnRefreshIntervalCst  = 1 * time.Hour
	ipmetaBootstrapPathCst = "/share/xtcp2/ipmeta/bootstrap.lookup.parquet.zst"
	ipmetaCachePathCst     = "/var/lib/xtcp2/ipmeta/current.lookup.parquet.zst"

	// ipv4TtlCst and ipv6HopLimitCst keep replies to a scraper or client more
	// than two routers away from arriving, so an unexpectedly internet-exposed
	// host leaks little. 0 restores the kernel default.
	ipv4TtlCst      uint = 3
	ipv6HopLimitCst uint = 3

	// "default" enables every deserializer except the off-by-default ones
	// (meminfo, redundant with sk_mem_info). Use "all" to force everything.
	deserializersCst = "default"

	grpcPortCst = 8889

	netlinkerDoneChSizeCst = 100

	// startSleepCst = 10 * time.Second

	base10    = 10
	sixtyFour = 64
)

var (
	// Passed by "go build -ldflags" for the show version
	commit  string
	date    string
	version string

	debugLevel uint
)

// main function is responsible for a few key activities
// 0. Exits if we aren't running on Linux
// 1. Handles all the CLI flags
// 1.1 Populates a big cliFlags struct to make it easy to pass to other goroutines
// 3. Version printing
// 4.
// 5. Allows for profiling options
// 6. Starts the staters (the multiple metrics go routines), which includes the Prometheus metric endpoints HTTP handler
// 7. Starts the poller which is really the main loop for xtcp
// mainFlags holds the pointers returned by flag.X(...) for every CLI
// arg main() consumes. Bundling them keeps the top-level orchestration
// short and lets the per-section helpers (printFlags, buildConfig,
// startProfile) take a single argument instead of 30 positional ones.
type mainFlags struct {
	treatmentConfig      *string
	treatmentAttribution *string
	nltimeout            *uint64
	pollFrequency        *time.Duration
	pollTimeout          *time.Duration
	maxLoops             *uint64
	netlinkers           *uint
	nlmsgSeq             *uint
	packetSize           *uint64
	packetSizeMply       *uint
	writeFiles           *uint
	capturePath          *string
	modulus              *uint64
	marshal              *string
	columns              *string
	envelopeFlushBytes   *uint
	envelopeFlushRows    *uint
	kafkaCompression     *string
	s3Endpoint           *string
	s3Bucket             *string
	s3Prefix             *string
	s3AccessKey          *string
	s3SecretKey          *string
	s3Region             *string
	s3SkipBucketProbe    *bool
	s3AllowInsecure      *bool
	s3CAFile             *string
	s3ParquetFlushBytes  *uint

	pollJitterPct             *uint
	s3FlushInterval           *time.Duration
	s3FlushJitterPct          *uint
	s3FlushThresholdJitterPct *uint
	s3UploadMaxAttempts       *uint
	s3UploadBackoffCap        *time.Duration
	s3QueueDepth              *uint
	s3MaxBufferedBytes        *uint64
	s3SpillDir                *string
	s3SpillMaxBytes           *uint64

	tcpWriteTimeout     *time.Duration
	tcpQueueDepth       *uint
	tcpMaxBufferedBytes *uint64

	reconcileFrequency       *time.Duration
	reconcileBeforePoll      *bool
	reportOwnListenerSockets *bool

	maxDumpBytes       *uint64
	maxRecordsPerNetns *uint64
	maxNetns           *uint

	maxRecordsPerPoll        *uint64
	ioUringSockstatBatchSize *uint
	ioUringSockstatWorkers   *uint
	reconcileTimeout         *time.Duration
	maxNetnsPerOwner         *uint
	maxNetnsAddsPerReconcile *uint
	nsDiscovery              *string

	dest               *string
	destWriteFiles     *uint
	topic              *string
	xtcpProtoFile      *string
	kafkaSchemaUrl     *string
	produceTimeout     *time.Duration
	label              *string
	tag                *string
	location           *string
	hostname           *string
	resolveContainerId *bool

	enrichContainer  *bool
	dockerSocket     *string
	enrichLldp       *bool
	lldpdSocket      *string
	lldpdVersionHint *string
	enrichNic        *bool
	uplinkCount      *uint
	uplinkInterfaces *string
	populateNsid     *bool

	enrichAsn           *bool
	asnDbPath           *string
	asnRefreshInterval  *time.Duration
	ipmetaBootstrapPath *string
	ipmetaCachePath     *string

	enrichLocality          *bool
	localityRefreshInterval *time.Duration
	localityEvents          *bool

	eventsEnable        *bool
	eventsDest          *string
	eventsFlushInterval *time.Duration
	eventsFlushRows     *uint
	eventsFlushBytes    *uint

	linkMonitor                   *bool
	linkMonitorBaselineFile       *string
	linkMonitorSettle             *time.Duration
	linkMonitorLearnDeadline      *time.Duration
	linkMonitorResync             *time.Duration
	linkMonitorStatsInterval      *time.Duration
	linkMonitorStatsInclude       *string
	linkMonitorStatsExclude       *string
	linkMonitorNetstatFields      *string
	linkMonitorMaxSpeedExceptions *string
	linkMonitorMetricsCoreInclude *string
	linkMonitorMetricsCoreExclude *string
	linkMonitorMetricsAll         *bool
	linkMonitorCollectionMode     *string
	linkMonitorWatchInterval      *time.Duration
	linkMonitorSlowInterval       *time.Duration
	linkMonitorOnDemandTTL        *time.Duration
	linkMonitorOnDemandWait       *time.Duration
	linkMonitorErrorsWindow       *time.Duration
	linkMonitorFlapWindow         *time.Duration
	linkMonitorErrorsClasses      *string
	linkMonitorErrorsExclude      *string
	linkMonitorMetricsCategories  *string
	linkMonitorInterfacePaths     *bool
	linkMonitorMetricsAllPath     *string
	linkMonitorIPPaths            *bool
	linkMonitorIPMaxBytes         *uint
	linkMonitorIPListen           *string

	ipv4Ttl            *uint
	ipv6HopLimit       *uint
	listenerAuthMode   *string
	listenerRawToken   *string
	listenerHMACKey    *string
	listenerSignedSkew *uint
	listenerJitterMin  *time.Duration
	listenerJitterMax  *time.Duration
	listenerAdminMode  *string
	listenerAdminToken *string
	listenerAdminHMAC  *string
	grpcPort           *uint
	grpcListenNetwork  *string
	grpcListenAddress  *string
	grpcUnixSocketMode *uint
	grpcUnlinkStaleUDS *bool
	deserializers      *string
	promListen         *string
	promListenNetwork  *string
	promUnixSocketMode *uint
	promUnlinkStaleUDS *bool
	promPath           *string
	listeners          *listenerFlag
	healthcheck        *bool
	goMaxProcs         *uint
	maxThreads         *int
	profileMode        *string
	pyroscopeUrl       *string
	pyroscopeAppName   *string
	pyroscopeSampleHz  *uint
	pyroscopeUploadSec *uint
	v                  *bool
	conf               *bool
	d                  *uint
	ioUring            *bool
	ioUringRecvBatch   *uint
	ioUringCqeBatch    *uint
	debugPrometheus    *bool
}

// defaultDestFor picks the `-dest` default from the library destinations
// compiled into this binary: the sole one's registered default when exactly
// one is present, stdoutDestCst when none are (the "min" flavor), and destCst
// (kafka) when several are (the "full" flavor). lookup resolves a scheme to
// its registered default (xtcp.LibraryDefaultDest in production; a stub in
// tests). Kept pure so the branching is unit-testable without global state.
func defaultDestFor(libs []string, lookup func(string) string) string {
	switch len(libs) {
	case 1:
		return lookup(libs[0])
	case 0:
		return stdoutDestCst
	default:
		return destCst
	}
}

// enricherBuildNote is the sentence appended to a compile-time-gated
// enricher's flag usage so `-help` describes the artifact in front of the
// operator. Without it a slim image advertises ASN/locality enrichment it
// physically cannot perform, and the operator only finds out when the daemon
// refuses to start.
func enricherBuildNote(name string) string {
	if xtcp.EnricherCompiledIn(name) {
		return " COMPILED IN to this binary."
	}
	return " NOT COMPILED IN to this binary: setting this flag is a startup error; " +
		"rebuild with -tags enrich_" + name + " or use an image whose tag carries the enrichment flavor."
}

// defaultDest is the `-dest` flag default, derived from the destinations
// linked into this binary. init() funcs in pkg/xtcp populate the registry
// before defineFlags runs, so the compiled-in set is known here. An explicit
// -dest flag or DEST env var still overrides this (it is only the default).
func defaultDest() string {
	return defaultDestFor(xtcp.CompiledInLibrarySchemes(), xtcp.LibraryDefaultDest)
}

// defineFlags registers all 92 CLI flags on the global flagset and returns the
// pointer bundle main() reads them through.
//
// It was 79 statements, over funlen's 70. Four helpers now carry 42 of them -
// defineS3Flags, defineListenerFlags, defineRuntimeFlags and the pre-existing
// defineEnrichmentFlags - leaving 40 here. Each helper takes *mainFlags,
// mutates in place and returns nothing, which is defineEnrichmentFlags'
// established shape.
//
// Every helper must use the package-level flag.X functions rather than a local
// flagset: cmd/xtcp2 registers on flag.CommandLine, so a helper with its own
// flagset would silently stop registering anything. The name, default and usage
// of all 92 are pinned by cmd/xtcp2/testdata/defineflags-golden.txt.
func defineFlags() *mainFlags {
	f := &mainFlags{}
	f.treatmentConfig = flag.String("treatmentConfig", "", "optional controller agent JSON config, running the treatment agent inside this daemon; needs a build with the treatment tag; route application requires enable_apply. Mutually exclusive with -treatmentAttribution")
	f.treatmentAttribution = flag.String("treatmentAttribution", "", "optional journal directory of a standalone xtcp2-treatment-agent (its config's directory, default /var/lib/xtcp2/routes); this daemon only reads the snapshot and stamps treatment provenance onto records. Mutually exclusive with -treatmentConfig")
	f.nltimeout = flag.Uint64("nltimeout", nltimeoutCst, "Netlink socket timeout in milliseconds.  Zero(0) for no timeout")
	f.pollFrequency = flag.Duration("frequency", pollFrequencyCst, "Poll frequency")
	f.pollTimeout = flag.Duration("timeout", pollTimeoutCst, "Poll timeout per name space")
	f.pollJitterPct = flag.Uint("pollJitterPct", pollJitterPctCst, "Poll-schedule jitter as a percent (0-100) of -frequency, applied to the startup delay and each tick to avoid a synchronized fleet. 0 disables (immediate first poll, fixed interval).")
	f.maxLoops = flag.Uint64("maxLoops", maxLoopsCst, "Maximum number of loops, or zero (0) for forever")
	f.netlinkers = flag.Uint("netlinkers", netlinkersCst, "decoders per socket that parse netlink dump packets (one receiver reads each socket). increase this if you have many flows")
	f.nlmsgSeq = flag.Uint("nlmsgSeq", nlmsgSeqCst, "nlmsgSeq sequence number (start), which should be uint32")
	// packetSize of the buffer the netlinkers syscall.Recvfrom to read into
	f.packetSize = flag.Uint64("packetSize", packetSizeCst, "netlinker packetSize.  buffer size = packetSize * packetSizeMply. Use zero (0) for syscall.Getpagesize()")
	f.packetSizeMply = flag.Uint("packetSizeMply", packetSizeMplyCst, "netlinker packetSize multiplier.  buffer size = packetSize * packetSizeMply")
	f.writeFiles = flag.Uint("writeFiles", WriteFilesCst, "Write netlink packets to writeFiles number of files ( to generate test data ) per netlinker. Debugging only: needs a binary built with -tags capture")
	f.capturePath = flag.String("capturePath", capturePathCst, "Write files path")
	f.modulus = flag.Uint64("modulus", modulusCst, "modulus. Report every X inetd messages to output")
	f.marshal = flag.String("marshal", marshalCst, "Marshaling of the exported data (protobufList, protoJson, protoText, msgpack, jsonl, csv, tsv)")
	f.columns = flag.String("columns", "", "csv/tsv only: comma-separated subset of XtcpFlatRecord json field names (e.g. hostname,inetDiagMsgSocketSourcePort,inetDiagMsgState,tcpInfoRtt); empty = all")
	f.envelopeFlushBytes = flag.Uint("envelopeFlushBytes", envelopeFlushBytesCst, "Safety-net cap on the in-flight protobufList Envelope's UNCOMPRESSED proto size in bytes (franz-go compresses post-flush, so wire size is typically 3-8x smaller). 0 = use daemon default (768 KiB). Whichever cap (bytes/rows) trips first wins.")
	f.envelopeFlushRows = flag.Uint("envelopeFlushRows", envelopeFlushRowsCst, "Primary cap on the in-flight protobufList Envelope's row count. 0 = use daemon default (10000). Cheap, predictable; pairs with -envelopeFlushBytes as a safety net.")
	f.kafkaCompression = flag.String("kafkaCompression", kafkaCompressionCst, "Kafka producer compression codec. '' or 'auto' = preference list [zstd,lz4,snappy,none] negotiated with broker; or pin one of: zstd, lz4, snappy, gzip, none. All codecs are decodable by Redpanda + ClickHouse's Kafka engine.")
	defineS3Flags(f)
	f.reconcileFrequency = flag.Duration("reconcileFrequency", reconcileFrequencyCst, "Period of the background namespace-reconcile ticker (Method B /proc scan). With -reconcileBeforePoll carrying discovery this is a rare safety-net expected to find nothing (watch mapReconciler dels/stores in Prometheus); default is long (6h). 0 disables it (startup reconcile still runs once).")
	f.reconcileBeforePoll = flag.Bool("reconcileBeforePoll", reconcileBeforePollCst, "Reconcile namespaces immediately before each poll cycle, so a newly-appeared namespace is entered within ~1 poll interval. Ties discovery cadence to poll cadence.")
	f.reportOwnListenerSockets = flag.Bool("reportOwnListenerSockets", false, "Report sockets on xtcp2's own TCP listener ports (self-observation): records whose local or remote port is one of those are normally dropped at decode (issue #342 — an attacker's ~4K idle connections to a published listener multiplied record volume ~149x, every attack socket being itself telemetry) and counted in xtcp_counts{function=\"Deserialize\",variable=\"ownListenerDrop\"}. A co-tenant connection to an unrelated service on the same port number is dropped too. Default false; changing it restarts the daemon (gRPC Set does).")
	f.dest = flag.String("dest", defaultDest(), "scheme:addr — kafka:host:9092, nats:..., nsq:..., valkey:..., udp:host:13000, tcp:host:9000, unix:/path, unixgram:/path, file:/path, http(s)://host/ingest, s3parquet:..., stdout, stderr, null (pair stdout/file/tcp with -marshal jsonl|csv|tsv)")
	f.destWriteFiles = flag.Uint("destWriteFiles", DestWriteFilesCst, "Write out the marshaled data to destWriteFiles number of files ( for debugging only )")
	f.topic = flag.String("topic", topicCst, "Kafka or NSQ topic")
	f.xtcpProtoFile = flag.String("xtcpProtoFile", xtcpProtoFileCst, "xtcpProtoFile for registering with the schema registry")
	f.kafkaSchemaUrl = flag.String("kafkaSchemaUrl", kafkaSchemaUrlCst, "kafka schema registry URL")
	f.produceTimeout = flag.Duration("produceTimeout", kafkaProduceTimeoutCst, "Kafka produce timeout (context.WithTimeout)")
	f.tcpWriteTimeout = flag.Duration("tcpWriteTimeout", tcpWriteTimeoutCst, "tcp dest: deadline on a single write (and the dial), bounding a wedged route to the timeout instead of the TCP retransmit window (~15.4 min at prod tcp_retries2). Past it the conn is closed, the next attempt re-dials under full-jitter backoff, and after 3 failed attempts the envelope is dropped (xtcp_tcp_dropped_total{reason=\"attempts\"}). 0 = 30s. Falls back to TCP_WRITE_TIMEOUT env.")
	f.tcpQueueDepth = flag.Uint("tcpQueueDepth", tcpQueueDepthCst, "tcp dest: envelopes queued between the poller and the write worker (max 4096). Past it the oldest is dropped and counted in xtcp_tcp_dropped_total{reason=\"queue_depth\"}, so a wedged sink never blocks polling. 0 = 16. Falls back to TCP_QUEUE_DEPTH env.")
	f.tcpMaxBufferedBytes = flag.Uint64("tcpMaxBufferedBytes", tcpMaxBufferedBytesCst, "tcp dest: marshaled envelope bytes the queue may hold. Past it the oldest envelope is dropped (reason=\"buffered_bytes\"); the newest is always kept. 0 = no byte bound. Falls back to TCP_MAX_BUFFERED_BYTES env.")
	f.label = flag.String("label", labelCst, "label applied to the protobuf")
	f.tag = flag.String("tag", tagCst, "label applied to the protobuf")
	f.location = flag.String("location", locationCst, "deployment grouping/facility this daemon runs in (data center, PoP, region, site, …); stamped on every record's `location`. Falls back to LOCATION env.")
	f.hostname = flag.String("hostname", hostnameCst, "hostname stamped on records; defaults to os.Hostname(). Set this in a container, where os.Hostname() returns the container id, not the host. Falls back to XTCP_HOSTNAME env (NOT HOSTNAME).")
	f.resolveContainerId = flag.Bool("resolveContainerId", resolveContainerIdCst, "resolve each socket's owning container id from its cgroup into container_id/container_runtime; needs /sys/fs/cgroup readable (mount it + --cgroupns=host in a container). Falls back to CONTAINER_ID_RESOLVE env.")
	defineCapFlags(f)
	defineEnrichmentFlags(f)
	defineLinkMonitorFlags(f)
	defineListenerFlags(f)
	f.deserializers = flag.String("deserializers", deserializersCst, fmt.Sprintf("Deserializers to enable. 'default'=%v ; 'all'=%v ; ''=none ; or a comma-separated subset", xtcp.GetDefaultDeserializers(), xtcp.GetAllDeserializers()))
	defineRuntimeFlags(f)
	f.v = flag.Bool("v", false, "show version")
	f.conf = flag.Bool("conf", false, "show config")
	f.d = flag.Uint("d", debugLevelCst, "debug level")
	return f
}

// defineS3Flags registers the s3parquet destination's flags. Split out of
// defineFlags, which was at 79 statements against funlen's 70, following
// defineEnrichmentFlags' precedent exactly: mutate in place, void return,
// called as a bare statement.
//
// Thirteen flags, all s3-prefixed. -pollJitterPct used to sit in the middle of
// this run in the source and is NOT here, because it is a poll-schedule knob;
// registration order is not observable - Go's flag package prints -help
// lexicographically via VisitAll - so it was lifted up to -frequency and
// -timeout where it belongs. printS3Flags still prints it, and says why.
func defineS3Flags(f *mainFlags) {
	f.s3Endpoint = flag.String("s3Endpoint", s3EndpointCst, "s3parquet: S3-compatible endpoint URL (e.g. http://127.0.0.1:9000 for MinIO). Falls back to S3_ENDPOINT env, or the address after `s3parquet:` in -dest. Required when -dest s3parquet:...")
	f.s3Bucket = flag.String("s3Bucket", s3BucketCst, "s3parquet: target bucket name. Falls back to S3_BUCKET env. Bucket must already exist; daemon does not auto-create.")
	f.s3Prefix = flag.String("s3Prefix", s3PrefixCst, "s3parquet: optional key prefix within the bucket. Combined with Hive-style partitioning host=…/date=…/hour=…/<file>.parquet.")
	f.s3AccessKey = flag.String("s3AccessKey", s3AccessKeyCst, "s3parquet: S3 access key. Prefer S3_ACCESS_KEY_FILE (path to a file, mode 0400, holding the key): a flag value shows in ps and docker inspect, warns, and is refused by production builds. Never logged.")
	f.s3SecretKey = flag.String("s3SecretKey", s3SecretKeyCst, "s3parquet: S3 secret key. Prefer S3_SECRET_KEY_FILE (path to a file, mode 0400, holding the key): a flag value shows in ps and docker inspect, warns, and is refused by production builds. Never logged.")
	f.s3Region = flag.String("s3Region", s3RegionCst, "s3parquet: S3 region. Defaults to 'us-east-1' when empty; required by AWS, ignored by most MinIO setups.")
	f.s3SkipBucketProbe = flag.Bool("s3SkipBucketProbe", s3SkipBucketProbeCst, "s3parquet: skip the startup BucketExists probe (a HeadBucket needing s3:ListBucket). Set true for a write-only, s3:PutObject-only credential. Falls back to S3_SKIP_BUCKET_PROBE env.")
	f.s3AllowInsecure = flag.Bool("s3AllowInsecure", false, "s3parquet: allow a plaintext http:// endpoint. The credential and every object cross the network unencrypted; for local test fixtures only. A bare host:port and https:// use TLS. Falls back to S3_ALLOW_INSECURE env.")
	f.s3CAFile = flag.String("s3CAFile", "", "s3parquet: PEM bundle of CA certificates to trust for the S3 endpoint, on top of the system roots. Falls back to S3_CA_FILE env.")
	f.s3ParquetFlushBytes = flag.Uint("s3ParquetFlushBytes", s3ParquetFlushThresholdBytesCst, "s3parquet: soft cap on the in-memory Parquet builder's uncompressed row bytes before finalize+upload. 0 = daemon default (63 MiB).")
	f.s3FlushInterval = flag.Duration("s3FlushInterval", s3FlushIntervalCst, "s3parquet: staleness ceiling — force-flush the in-memory Parquet object after this long even if under the byte cap. 0 = derive as max(-frequency, 30m).")
	f.s3FlushJitterPct = flag.Uint("s3FlushJitterPct", s3FlushJitterPctCst, "s3parquet: jitter as a percent (0-100) of -s3FlushInterval, applied to the timed flush so the fleet doesn't ceiling-flush in lockstep. 0 disables.")
	f.s3FlushThresholdJitterPct = flag.Uint("s3FlushThresholdJitterPct", s3FlushThresholdJitterPctCst, "s3parquet: per-object downward jitter as a percent (0-100) of the byte cap; each object finalizes at threshold*(1-rand[0,pct/100]) to de-sync the size-cap upload path. 0 disables.")
	f.s3UploadMaxAttempts = flag.Uint("s3UploadMaxAttempts", s3UploadMaxAttemptsCst, "s3parquet: max upload attempts (original + retries) before dropping the object. Retries use full-jitter exponential backoff.")
	f.s3UploadBackoffCap = flag.Duration("s3UploadBackoffCap", s3UploadBackoffCapCst, "s3parquet: cap on a single upload retry's backoff window (full jitter draws in [0,window]). 0 = derive as clamp(-frequency/10, 1s, 1h).")
	f.s3QueueDepth = flag.Uint("s3QueueDepth", s3QueueDepthCst, "s3parquet: envelopes queued for the upload worker (max 4096). Past it the oldest is dropped and counted in xtcp_s3_dropped_total{reason=\"queue_depth\"}, so an S3 outage never blocks polling. 0 = 16. Falls back to S3_QUEUE_DEPTH env.")
	f.s3MaxBufferedBytes = flag.Uint64("s3MaxBufferedBytes", s3MaxBufferedBytesCst, "s3parquet: marshaled envelope bytes the upload queue may hold. Past it the oldest envelope is dropped (reason=\"buffered_bytes\"); the newest is always kept. 0 = no byte bound. Falls back to S3_MAX_BUFFERED_BYTES env.")
	f.s3SpillDir = flag.String("s3SpillDir", "", "s3parquet: directory for Parquet objects that failed to upload; they are retried in the background, oldest first. The worker then tries each upload once and spills on failure, so it keeps draining the queue during an S3 outage. Empty = no spill (drop after -s3UploadMaxAttempts). One daemon per directory. Falls back to S3_SPILL_DIR env.")
	f.s3SpillMaxBytes = flag.Uint64("s3SpillMaxBytes", s3SpillMaxBytesCst, "s3parquet: bytes -s3SpillDir may hold; past it the oldest spilled object is deleted. 0 = 1 GiB. Falls back to S3_SPILL_MAX_BYTES env.")
}

// defineCapFlags registers the three caps on what a tenant can cost the
// collector: the bytes and records of one namespace's dump per poll, and the
// number of namespaces tracked. Paired with printCapFlags.
func defineCapFlags(f *mainFlags) {
	f.maxDumpBytes = flag.Uint64("maxDumpBytes", maxDumpBytesCst, "cap on the bytes of one namespace's inet_diag dump per poll; packets past it are drained undecoded and counted in xtcp_dump_dropped_total{reason=\"bytes\"}. 0 = unlimited. Falls back to MAX_DUMP_BYTES env.")
	f.maxRecordsPerNetns = flag.Uint64("maxRecordsPerNetns", maxRecordsPerNetnsCst, "cap on the records one namespace contributes per poll; the rest are dropped before decode and counted in xtcp_dump_dropped_total{reason=\"records\"}. 0 = unlimited. Falls back to MAX_RECORDS_PER_NETNS env.")
	f.maxNetns = flag.Uint("maxNetns", maxNetnsCst, "cap on the network namespaces tracked, xtcp2's own included; at the cap new namespaces wait for a freed slot, first come first served, and are counted in xtcp_netns_dropped_total. 0 = unlimited. Admission also never exceeds the thread budget ((-maxThreads - 500) / 2 per namespace, 3 with -eventsEnable + -localityEvents) — a fleet above it fatals the runtime (thread exhaustion). Falls back to MAX_NETNS env.")
	f.maxRecordsPerPoll = flag.Uint64("maxRecordsPerPoll", maxRecordsPerPollCst, "budget on the records all namespaces contribute per poll, checked before the dump from each namespace's sockstat count; over it, namespaces above their fair share stop asking for TIME_WAIT/SYN_RECV, then are sampled by port range across polls (xtcp_poll_degraded_total). 0 = off. Falls back to MAX_RECORDS_PER_POLL env.")
	f.ioUringSockstatBatchSize = flag.Uint("ioUringSockstatBatchSize", ioUringSockstatBatchSizeCst, "io_uring: sockstat reads per submit (1-1024). Ignored unless -ioUring. Falls back to IO_URING_SOCKSTAT_BATCH_SIZE env.")
	f.ioUringSockstatWorkers = flag.Uint("ioUringSockstatWorkers", ioUringSockstatWorkersCst, "io_uring: cap on kernel io-wq workers for sockstat reads (1-64). Ignored unless -ioUring. Falls back to IO_URING_SOCKSTAT_WORKERS env.")
	f.reconcileTimeout = flag.Duration("reconcileTimeout", reconcileTimeoutCst, "time budget for one reconcile's namespace scan; a scan cut short adds what it found but deletes nothing (xtcp_reconcile_incomplete_total). 0 = no limit. Falls back to RECONCILE_TIMEOUT env.")
	f.maxNetnsPerOwner = flag.Uint("maxNetnsPerOwner", maxNetnsPerOwnerCst, "cap on the namespaces one owner (outermost container id) may have tracked; bind-mounted namespaces with no process are exempt (xtcp_netns_dropped_total{reason=\"owner_quota\"}). 0 = no limit. Falls back to MAX_NETNS_PER_OWNER env.")
	f.maxNetnsAddsPerReconcile = flag.Uint("maxNetnsAddsPerReconcile", maxNetnsAddsPerReconcileCst, "cap on namespaces added per reconcile; the rest wait their turn (xtcp_netns_dropped_total{reason=\"add_rate\"}). 0 = no limit. Falls back to MAX_NETNS_ADDS_PER_RECONCILE env.")
	f.nsDiscovery = flag.String("nsDiscovery", nsDiscoveryCst, "how network namespaces are found: auto (listns(2) where it can be trusted: Linux >= 6.19, initial user namespace, no locality or events listener; else the /proc scan), listns (the same, with a startup warning when the /proc scan is used instead) or proc (always the /proc scan). Falls back to NS_DISCOVERY env.")
}

// defineListenerFlags registers the flags for xtcp2's own inbound listeners:
// the two outgoing TTL/hop-limit knobs, the six shared listener-auth flags, the
// five gRPC endpoint flags, the five Prometheus endpoint flags, and
// -healthcheck.
//
// Nineteen flags, split out of defineFlags for funlen. This one function pairs
// with TWO print helpers, printListenerAuthFlags and
// printListenerEndpointFlags, because printFlags emits the auth run and the
// endpoint run far apart with other domains between them. Stated here rather
// than implied, so the next reader does not go looking for the missing
// printListenerFlags.
func defineListenerFlags(f *mainFlags) {
	f.ipv4Ttl = flag.Uint("ipv4Ttl", ipv4TtlCst, "outgoing IPv4 TTL for xtcp2's TCP listeners (Prometheus + gRPC); 0 = kernel default. The low default keeps replies from traveling far if the host is internet-exposed; raise it for a distant scraper. Falls back to IPV4_TTL env.")
	f.ipv6HopLimit = flag.Uint("ipv6HopLimit", ipv6HopLimitCst, "outgoing IPv6 unicast hop limit for xtcp2's TCP listeners; 0 = kernel default. Falls back to IPV6_HOP_LIMIT env.")
	f.listenerAuthMode = flag.String("listenerAuthMode", "", "shared listener auth mode: disabled, raw, hmac-utc-minute. An unknown value is refused at startup (exit 64). Falls back to LISTENER_AUTH_MODE env.")
	f.listenerRawToken = flag.String("listenerRawToken", "", "listener auth raw bearer token. Prefer LISTENER_RAW_TOKEN or LISTENER_RAW_TOKEN_FILE; never logged.")
	f.listenerHMACKey = flag.String("listenerHMACSharedKey", "", "listener auth HMAC shared key. Prefer LISTENER_HMAC_SHARED_KEY or LISTENER_HMAC_SHARED_KEY_FILE; never logged.")
	f.listenerSignedSkew = flag.Uint("listenerSignedSkewMinutes", uint(listenerauth.DefaultSignedTokenSkewMinutes), "HMAC UTC-minute signed token skew in minutes (0-5). Falls back to LISTENER_SIGNED_SKEW_MINUTES env.")
	f.listenerJitterMin = flag.Duration("listenerAuthFailureJitterMin", listenerauth.DefaultFailureJitterMin, "minimum context-aware auth-failure jitter. Falls back to LISTENER_AUTH_FAILURE_JITTER_MIN env.")
	f.listenerJitterMax = flag.Duration("listenerAuthFailureJitterMax", listenerauth.DefaultFailureJitterMax, "maximum context-aware auth-failure jitter. Falls back to LISTENER_AUTH_FAILURE_JITTER_MAX env.")
	f.listenerAdminMode = flag.String("listenerAdminAuthMode", "", "admin listener auth mode: disabled, raw, hmac-utc-minute. An unknown value is refused at startup (exit 64). When set, admin RPCs and /debug/pprof require this credential and the shared listener credential becomes read-only. Falls back to LISTENER_ADMIN_AUTH_MODE env.")
	f.listenerAdminToken = flag.String("listenerAdminRawToken", "", "admin listener auth raw bearer token. Prefer LISTENER_ADMIN_RAW_TOKEN or LISTENER_ADMIN_RAW_TOKEN_FILE; never logged.")
	f.listenerAdminHMAC = flag.String("listenerAdminHMACSharedKey", "", "admin listener auth HMAC shared key. Prefer LISTENER_ADMIN_HMAC_SHARED_KEY or LISTENER_ADMIN_HMAC_SHARED_KEY_FILE; never logged.")
	f.grpcPort = flag.Uint("grpcPort", grpcPortCst, "GRPC listening port")
	f.grpcListenNetwork = flag.String("grpcListenNetwork", listenNetworkCst, "gRPC listener network: empty/tcp for TCP, unix for a Unix domain socket. Falls back to GRPC_LISTEN_NETWORK env.")
	f.grpcListenAddress = flag.String("grpcListenAddress", "", "gRPC TCP address or Unix socket path. Empty derives TCP from -grpcPort. Falls back to GRPC_LISTEN_ADDRESS env.")
	f.grpcUnixSocketMode = flag.Uint("grpcUnixSocketMode", unixSocketModeCst, "gRPC Unix socket file mode, e.g. 0600 or 0660. Falls back to GRPC_UNIX_SOCKET_MODE env.")
	f.grpcUnlinkStaleUDS = flag.Bool("grpcUnlinkStaleUnixSocket", unlinkStaleSocketCst, "remove an existing stale gRPC Unix socket before binding. Falls back to GRPC_UNLINK_STALE_UNIX_SOCKET env.")
	f.promListen = flag.String("promListen", promListenCst, "Prometheus http listening socket")
	f.promListenNetwork = flag.String("promListenNetwork", listenNetworkCst, "Prometheus listener network: empty/tcp for TCP, unix for a Unix domain socket. Falls back to PROM_LISTEN_NETWORK env.")
	f.promUnixSocketMode = flag.Uint("promUnixSocketMode", unixSocketModeCst, "Prometheus Unix socket file mode, e.g. 0600 or 0660. Falls back to PROM_UNIX_SOCKET_MODE env.")
	f.promUnlinkStaleUDS = flag.Bool("promUnlinkStaleUnixSocket", unlinkStaleSocketCst, "remove an existing stale Prometheus Unix socket before binding. Falls back to PROM_UNLINK_STALE_UNIX_SOCKET env.")
	f.promPath = flag.String("promPath", promPathCst, "Prometheus http path")
	f.listeners = &listenerFlag{}
	flag.Var(f.listeners, "listener", "a listener, repeatable: "+listeners.SpecSyntax+
		". Classes: health, metrics, metrics-detail, ip, debug, grpc-read, grpc-admin; each served by one listener. "+
		"Credentials are files only. With none, xtcp2 serves health, metrics and metrics-detail on "+listeners.DefaultSocketPath+
		" (mode 0600, raw bearer token from LISTENER_RAW_TOKEN_FILE). Replaces the deprecated -prom*/-grpc*/-linkMonitorIPListen flags. "+
		"Falls back to LISTENERS env, specs separated by ';'.")
	f.healthcheck = flag.Bool("healthcheck", false, "probe /readyz on the listener serving health and exit 0 (ready) / 1 (not ready or unreachable), then exit WITHOUT starting the daemon. For a container HEALTHCHECK on the scratch image (no shell/curl); reads the same listener flags and env as the daemon.")
}

// defineRuntimeFlags registers the process-level knobs that are about how this
// binary runs rather than what it collects: GOMAXPROCS, the OS-thread cap,
// -profile.mode, the four Pyroscope flags and the three io_uring flags.
//
// Ten flags, split out of defineFlags for funlen. -v, -conf and -d sit between
// the Pyroscope and io_uring runs in the source but stay in defineFlags; they
// are not runtime tuning, and since registration order is unobservable there
// was no reason to drag them along to keep a contiguous block.
func defineRuntimeFlags(f *mainFlags) {
	// Maximum number of CPUs that can be executing simultaneously
	// https://golang.org/pkg/runtime/#GOMAXPROCS -> zero (0) means default
	f.goMaxProcs = flag.Uint("goMaxProcs", 4, "goMaxProcs = https://golang.org/pkg/runtime/#GOMAXPROCS")
	// Caps the Go runtime's OS thread pool. >0 sets via debug.SetMaxThreads.
	// 0 (default) leaves Go's built-in 10000 in place. See the call site
	// for why this exists (soak-detected thread accumulation).
	f.maxThreads = flag.Int("maxThreads", 2000, "cap on Go runtime OS threads (debug.SetMaxThreads); 0 = use Go default 10000. Namespace admission is capped at (maxThreads - 500) / 2 per namespace (3 with -eventsEnable + -localityEvents): each tracked namespace pins its collector thread and its socket netlinker")
	// ./xtcp2 --profile.mode cpu
	// timeout 1h ./xtcp2 --profile.mode cpu
	f.profileMode = flag.String("profile.mode", "", "enable profiling mode, one of [cpu, mem, mutex, block]")
	// Pyroscope continuous profiling. Empty -pyroscopeUrl disables
	// the agent (zero overhead). Set per-environment via env vars or
	// the systemd drop-in; we never ship credentials in argv.
	f.pyroscopeUrl = flag.String("pyroscopeUrl", pyroscopeUrlCst, "Pyroscope server URL (e.g. http://127.0.0.1:4040). Empty disables the agent. Falls back to PYROSCOPE_URL env.")
	f.pyroscopeAppName = flag.String("pyroscopeAppName", pyroscopeAppNameCst, "Application name registered with Pyroscope. Falls back to PYROSCOPE_APP_NAME env.")
	f.pyroscopeSampleHz = flag.Uint("pyroscopeSampleHz", pyroscopeSampleHzCst, "CPU sampling rate in Hz fed to runtime.SetCPUProfileRate.")
	f.pyroscopeUploadSec = flag.Uint("pyroscopeUploadSec", pyroscopeUploadSecCst, "Seconds between batched profile uploads to Pyroscope.")
	f.ioUring = flag.Bool("ioUring", false, "Opt in to io_uring for netlink reads, one multishot recv per socket (Linux 6.1+). Destination writes stay syscalls")
	f.ioUringRecvBatch = flag.Uint("ioUringRecvBatch", 64, "io_uring receive buffers per socket, rounded up to a power of two (1-4096). Each holds one packet; with all in use, receiving pauses until they are recycled.")
	f.ioUringCqeBatch = flag.Uint("ioUringCqeBatch", 128, "io_uring max CQEs reaped per PeekBatchCQE call (1-4096)")
	f.debugPrometheus = flag.Bool("debugPrometheus", false, "also record the per-record Prometheus series (Deserialize n and nlPacketComplete), which cost more CPU than the decode at 100k sockets. Falls back to DEBUG_PROMETHEUS env.")
}

// defineEnrichmentFlags registers the best-effort metadata-enrichment flags.
// Split out of defineFlags to keep that function under the funlen threshold and
// to group the enrichment knobs together.
func defineEnrichmentFlags(f *mainFlags) {
	f.enrichContainer = flag.Bool("enrichContainer", enrichContainerCst, "best-effort: map each socket's netns to its owning container via the Docker Engine API, stamping container_id/runtime/name/image. Needs the docker socket mounted (see -dockerSocket). Non-fatal if unreachable. Falls back to ENRICH_CONTAINER env.")
	f.dockerSocket = flag.String("dockerSocket", dockerSocketCst, "path to the Docker Engine API unix socket used by -enrichContainer. Falls back to DOCKER_SOCKET env.")
	f.enrichLldp = flag.Bool("enrichLldp", enrichLldpCst, "best-effort: read LLDP neighbors from lldpd once at startup and stamp each uplink's switch/port (uplink*_lldp_*). Needs the lldpd control socket mounted (see -lldpdSocket). Non-fatal if unreachable. Falls back to ENRICH_LLDP env.")
	f.lldpdSocket = flag.String("lldpdSocket", lldpdSocketCst, "path to the lldpd control unix socket used by -enrichLldp. Falls back to LLDPD_SOCKET env.")
	f.lldpdVersionHint = flag.String("lldpdVersionHint", lldpdVersionHintCst, "optional lldpd version hint (e.g. \"1.0.18\") to disambiguate the control-protocol struct layout; empty = auto-detect. Falls back to LLDPD_VERSION_HINT env.")
	f.enrichNic = flag.Bool("enrichNic", enrichNicCst, "best-effort: read NIC identity (driver/model/pci/speed/firmware) from sysfs+ethtool once at startup and stamp each uplink's nic_* columns. Non-fatal on read failure. Falls back to ENRICH_NIC env.")
	f.uplinkCount = flag.Uint("uplinkCount", uplinkCountCst, "number of uplink slots to populate for LLDP/NIC enrichment (hosts are typically dual-homed = 2; max 2). Falls back to UPLINK_COUNT env.")
	f.uplinkInterfaces = flag.String("uplinkInterfaces", uplinkInterfacesCst, "comma-separated explicit uplink interface names (e.g. \"eth0,eth1\") overriding default-route auto-detection for -enrichLldp/-enrichNic. Falls back to UPLINK_INTERFACES env.")
	f.populateNsid = flag.Bool("populateNsid", populateNsidCst, "best-effort: query each namespace's NETNSA_NSID via rtnetlink into the nsid column (usually 0/unassigned for docker/containerd; netns_inode is the stable key). Falls back to POPULATE_NSID env.")
	f.enrichAsn = flag.Bool("enrichAsn", enrichAsnCst, "best-effort: longest-prefix-match each socket's destination against the ipfeed-collector Parquet artifact (-asnDbPath) and stamp enrich_socket_dest_asn / enrich_socket_dest_network_owner. Self and local-subnet destinations (see -enrichLocality) skip the lookup. Non-fatal when the artifact is missing. Falls back to ENRICH_ASN env."+enricherBuildNote(xtcp.EnricherAsn))
	f.asnDbPath = flag.String("asnDbPath", asnDbPathCst, "path to the ipfeed-collector Parquet artifact (prefix -> asn, network_owner) used by -enrichAsn. Falls back to ASN_DB_PATH env.")
	f.asnRefreshInterval = flag.Duration("asnRefreshInterval", asnRefreshIntervalCst, "how often -enrichAsn re-stats -asnDbPath and reloads it when its size/mtime changed (also how often a missing artifact is retried); 0 = load once at startup, never reload. Falls back to ASN_REFRESH_INTERVAL env.")
	f.ipmetaBootstrapPath = flag.String("ipmetaBootstrapPath", ipmetaBootstrapPathCst, "optional zstd-compressed lookup artifact baked into the image and used by -enrichAsn before live refresh. Must be an artifact the ipmeta-bootstrap tool wrote: the load verifies the embedded checksum and refuses a swapped file (docs/operations.md, ASN bootstrap and cache artifacts). Falls back to IPMETA_BOOTSTRAP_PATH env.")
	f.ipmetaCachePath = flag.String("ipmetaCachePath", ipmetaCachePathCst, "optional writable zstd-compressed lookup artifact used by -enrichAsn before the image bootstrap and refreshed after successful live reloads. Falls back to IPMETA_CACHE_PATH env.")
	f.enrichLocality = flag.Bool("enrichLocality", enrichLocalityCst, "best-effort: per namespace, dump the local addresses + routing table via rtnetlink and classify each socket's destination as self/local-subnet/remote, stamping the enrich_socket_dest_locality + interface-name columns (bound idiag_if and route egress). Non-fatal on read failure. Falls back to ENRICH_LOCALITY env."+enricherBuildNote(xtcp.EnricherLocality))
	f.localityRefreshInterval = flag.Duration("localityRefreshInterval", localityRefreshIntervalCst, "how often -enrichLocality re-dumps every namespace's addresses/routes on the reconcile path (new namespaces are always dumped on the next reconcile; failed or loopback-only namespaces retry on a 30s-5m backoff); 0 = discover each namespace once, never refresh. Auto-detected uplinks (no -uplinkInterfaces) are re-read on the same interval. Falls back to LOCALITY_REFRESH_INTERVAL env.")
	f.localityEvents = flag.Bool("localityEvents", localityEventsCst, "with -enrichLocality, keep each namespace's locality snapshot current from rtnetlink link/address/route notifications (one listener per namespace) so a change shows within about a second; -localityRefreshInterval then becomes a backstop resync. Ignored without -enrichLocality. Falls back to LOCALITY_EVENTS env.")

	f.eventsEnable = flag.Bool("eventsEnable", eventsEnableCst, "export rtnetlink notifications (link, address, route, neigh, rule) as xtcp_netlink_events rows, one listener per monitored namespace, flushed to -eventsDest on the events flush caps; the record path is untouched. Needs -eventsDest. Falls back to EVENTS_ENABLE env.")
	f.eventsDest = flag.String("eventsDest", eventsDestCst, "the events destination for -eventsEnable: a file: path at v1 (the destinations' factories are single-dest, so the export owns its file sink; see docs/netlink/events-export.md). Falls back to EVENTS_DEST env.")
	f.eventsFlushInterval = flag.Duration("eventsFlushInterval", eventsFlushIntervalCst, "time between interval flushes of the events envelope; 0 = the measured default (1s — the locality consumer's own chosen latency; see pkg/xtcp/events_export_policy.go). Falls back to EVENTS_FLUSH_INTERVAL env.")
	f.eventsFlushRows = flag.Uint("eventsFlushThresholdRows", eventsFlushThresholdRowsCst, "row-count cap on the events envelope (the boot flood peak is 56 events per 100ms, so the cap fires first under load); 0 = the measured default (64). Falls back to EVENTS_FLUSH_THRESHOLD_ROWS env.")
	f.eventsFlushBytes = flag.Uint("eventsFlushThresholdBytes", eventsFlushThresholdBytesCst, "size cap on the in-flight events envelope, in bytes (measured bodies run 40-1548); 0 = the measured default (64 KiB). Falls back to EVENTS_FLUSH_THRESHOLD_BYTES env.")
}

// printFlags echoes every flag xtcp2 will act on to stdout at startup.
//
// It prints 73 of the 92 registered flags, in an order that is NOT registration
// order - the Pyroscope block, the promListen/promPath pair, goMaxProcs, the
// enrichment block and the gRPC/Prometheus tail are each hoisted or demoted
// relative to defineFlags. So the four helpers below carve contiguous runs of
// the PRINTED sequence, which is why one of them pairs with two define
// functions and another prints a flag its define counterpart does not register.
//
// Split out at 74 statements, over funlen's 70. The output is pinned
// byte-for-byte by cmd/xtcp2/testdata/printflags-golden.txt, which is the only
// reason a mechanical carve of this function was safe to make.
func printFlags(f *mainFlags) {
	fmt.Println("*nltimeout(ms):", *f.nltimeout)
	fmt.Println("*pollFrequency:", *f.pollFrequency)
	fmt.Println("*pollTimeout:", *f.pollTimeout)
	fmt.Println("*maxLoops:", *f.maxLoops)
	fmt.Println("*netlinkers:", *f.netlinkers)
	fmt.Println("*nlmsgSeq:", *f.nlmsgSeq)
	fmt.Println("*packetSize:", *f.packetSize)
	fmt.Println("*packetSizeMply:", *f.packetSizeMply)
	fmt.Println("*writeFiles:", *f.writeFiles)
	fmt.Println("*capturePath:", *f.capturePath)
	fmt.Println("*modulus:", *f.modulus)
	fmt.Println("*marshal:", *f.marshal)
	fmt.Println("*columns:", *f.columns)
	fmt.Println("*envelopeFlushBytes:", *f.envelopeFlushBytes)
	fmt.Println("*envelopeFlushRows:", *f.envelopeFlushRows)
	fmt.Println("*kafkaCompression:", *f.kafkaCompression)
	printS3Flags(f)
	printCapFlags(f)
	fmt.Println("*pyroscopeUrl:", *f.pyroscopeUrl)
	fmt.Println("*pyroscopeAppName:", *f.pyroscopeAppName)
	fmt.Println("*pyroscopeSampleHz:", *f.pyroscopeSampleHz)
	fmt.Println("*pyroscopeUploadSec:", *f.pyroscopeUploadSec)
	fmt.Println("*dest:", *f.dest)
	fmt.Println("*destWriteFiles:", *f.destWriteFiles)
	fmt.Println("*topic:", *f.topic)
	fmt.Println("*xtcpProtoFile:", *f.xtcpProtoFile)
	fmt.Println("*kafkaSchemaUrl:", *f.kafkaSchemaUrl)
	fmt.Println("*produceTimeout:", *f.produceTimeout)
	fmt.Println("*promListen:", *f.promListen)
	fmt.Println("*promPath:", *f.promPath)
	printListenerAuthFlags(f)
	fmt.Println("*goMaxProcs:", *f.goMaxProcs)
	printEnrichmentFlags(f)
	printLinkMonitorFlags(f)
	printListenerEndpointFlags(f)
	fmt.Println("*d:", *f.d)
}

// printS3Flags prints the s3parquet destination's run, s3Endpoint through
// reconcileBeforePoll, and pairs with defineS3Flags.
//
// It prints fourteen lines for thirteen registered flags. *pollJitterPct is the
// fourteenth: it is a poll-schedule knob with nothing to do with S3, so
// defineS3Flags does not register it, but it has always PRINTED here and
// printFlags's output order is observable - it is what a startup log, a
// lifecycle scraper and testdata/printflags-golden.txt all read. Moving the
// line would be a behavior change for no gain, so the asymmetry is recorded
// here instead of being tidied away.
func printS3Flags(f *mainFlags) {
	fmt.Println("*s3Endpoint:", *f.s3Endpoint)
	fmt.Println("*s3Bucket:", *f.s3Bucket)
	fmt.Println("*s3Prefix:", *f.s3Prefix)
	// *f.s3AccessKey and *f.s3SecretKey intentionally NOT printed —
	// they would leak via console logs, lifecycle test scrapers, etc.
	fmt.Println("*s3Region:", *f.s3Region)
	fmt.Println("*s3SkipBucketProbe:", *f.s3SkipBucketProbe)
	fmt.Println("*s3AllowInsecure:", *f.s3AllowInsecure)
	fmt.Println("*s3CAFile:", *f.s3CAFile)
	fmt.Println("*s3ParquetFlushBytes:", *f.s3ParquetFlushBytes)
	fmt.Println("*pollJitterPct:", *f.pollJitterPct)
	fmt.Println("*s3FlushInterval:", *f.s3FlushInterval)
	fmt.Println("*s3FlushJitterPct:", *f.s3FlushJitterPct)
	fmt.Println("*s3FlushThresholdJitterPct:", *f.s3FlushThresholdJitterPct)
	fmt.Println("*s3UploadMaxAttempts:", *f.s3UploadMaxAttempts)
	fmt.Println("*s3UploadBackoffCap:", *f.s3UploadBackoffCap)
	fmt.Println("*s3QueueDepth:", *f.s3QueueDepth)
	fmt.Println("*s3MaxBufferedBytes:", *f.s3MaxBufferedBytes)
	fmt.Println("*s3SpillDir:", *f.s3SpillDir)
	fmt.Println("*s3SpillMaxBytes:", *f.s3SpillMaxBytes)
	fmt.Println("*reconcileFrequency:", *f.reconcileFrequency)
	fmt.Println("*reconcileBeforePoll:", *f.reconcileBeforePoll)
	fmt.Println("*reportOwnListenerSockets:", *f.reportOwnListenerSockets)
}

// printCapFlags prints the three tenant caps; pairs with defineCapFlags.
func printCapFlags(f *mainFlags) {
	fmt.Println("*maxDumpBytes:", *f.maxDumpBytes)
	fmt.Println("*maxRecordsPerNetns:", *f.maxRecordsPerNetns)
	fmt.Println("*maxNetns:", *f.maxNetns)
	fmt.Println("*maxRecordsPerPoll:", *f.maxRecordsPerPoll)
	fmt.Println("*ioUringSockstatBatchSize:", *f.ioUringSockstatBatchSize)
	fmt.Println("*ioUringSockstatWorkers:", *f.ioUringSockstatWorkers)
	fmt.Println("*reconcileTimeout:", *f.reconcileTimeout)
	fmt.Println("*maxNetnsPerOwner:", *f.maxNetnsPerOwner)
	fmt.Println("*maxNetnsAddsPerReconcile:", *f.maxNetnsAddsPerReconcile)
	fmt.Println("*nsDiscovery:", *f.nsDiscovery)
}

// printListenerAuthFlags prints the shared listener-auth run, listenerAuthMode
// through listenerAuthFailureJitterMax.
//
// The two secrets are DERIVED to a bool here, not omitted: an operator needs to
// know whether a token is configured, and `set: <bool>` answers that without
// the value reaching stdout. That is deliberately a different treatment from
// the S3 credentials in printS3Flags, which get no line at all - see the
// comment there. The derivation must stay `!= ""`, so an unset secret reports
// false rather than vanishing.
func printListenerAuthFlags(f *mainFlags) {
	fmt.Println("*listenerAuthMode:", *f.listenerAuthMode)
	fmt.Println("*listenerRawToken: set:", *f.listenerRawToken != "")
	fmt.Println("*listenerHMACSharedKey: set:", *f.listenerHMACKey != "")
	fmt.Println("*listenerSignedSkewMinutes:", *f.listenerSignedSkew)
	fmt.Println("*listenerAuthFailureJitterMin:", *f.listenerJitterMin)
	fmt.Println("*listenerAuthFailureJitterMax:", *f.listenerJitterMax)
	fmt.Println("*listenerAdminAuthMode:", *f.listenerAdminMode)
	fmt.Println("*listenerAdminRawToken: set:", *f.listenerAdminToken != "")
	fmt.Println("*listenerAdminHMACSharedKey: set:", *f.listenerAdminHMAC != "")
}

// printEnrichmentFlags prints the metadata-enrichment run, enrichContainer
// through localityRefreshInterval, and pairs with defineEnrichmentFlags and
// envOverrideEnrichment.
//
// compiledInEnrichers is the last line and is not a flag at all. It stays here
// because the flags and the compiled-in set are only meaningful together:
// either one alone implies the enrich_* columns will be populated when it may
// not be.
func printEnrichmentFlags(f *mainFlags) {
	fmt.Println("*enrichContainer:", *f.enrichContainer)
	fmt.Println("*dockerSocket:", *f.dockerSocket)
	fmt.Println("*enrichLldp:", *f.enrichLldp)
	fmt.Println("*lldpdSocket:", *f.lldpdSocket)
	fmt.Println("*lldpdVersionHint:", *f.lldpdVersionHint)
	fmt.Println("*enrichNic:", *f.enrichNic)
	fmt.Println("*uplinkCount:", *f.uplinkCount)
	fmt.Println("*uplinkInterfaces:", *f.uplinkInterfaces)
	fmt.Println("*populateNsid:", *f.populateNsid)
	fmt.Println("*enrichAsn:", *f.enrichAsn)
	fmt.Println("*asnDbPath:", *f.asnDbPath)
	fmt.Println("*asnRefreshInterval:", *f.asnRefreshInterval)
	fmt.Println("*ipmetaBootstrapPath:", *f.ipmetaBootstrapPath)
	fmt.Println("*ipmetaCachePath:", *f.ipmetaCachePath)
	fmt.Println("*enrichLocality:", *f.enrichLocality)
	fmt.Println("*localityRefreshInterval:", *f.localityRefreshInterval)
	fmt.Println("*localityEvents:", *f.localityEvents)
	fmt.Println("*eventsEnable:", *f.eventsEnable)
	fmt.Println("*eventsDest:", *f.eventsDest)
	fmt.Println("*eventsFlushInterval:", *f.eventsFlushInterval)
	fmt.Println("*eventsFlushThresholdRows:", *f.eventsFlushRows)
	fmt.Println("*eventsFlushThresholdBytes:", *f.eventsFlushBytes)
	// Which enrichers this artifact actually contains. Printed next to the
	// flags because the two together are what determine whether the enrich_*
	// columns will be populated; either one alone is misleading.
	fmt.Println("compiledInEnrichers:", xtcp.CompiledInEnrichers())
}

// printListenerEndpointFlags prints the gRPC and Prometheus endpoint run,
// grpcListenNetwork through promUnlinkStaleUnixSocket.
//
// This is the SECOND of two runs that pair with defineListenerFlags: that one
// function registers both this group and printListenerAuthFlags's, because
// printFlags does not print in registration order. The pairing is deliberately
// stated as partial rather than implied to be one-to-one.
//
// It must not dereference f.healthcheck, which defineListenerFlags registers
// and printFlags has never printed. TestPrintFlagsNilFields pins why: every
// existing caller leaves that pointer nil.
func printListenerEndpointFlags(f *mainFlags) {
	fmt.Println("*grpcListenNetwork:", *f.grpcListenNetwork)
	fmt.Println("*grpcListenAddress:", *f.grpcListenAddress)
	fmt.Println("*grpcUnixSocketMode:", *f.grpcUnixSocketMode)
	fmt.Println("*grpcUnlinkStaleUnixSocket:", *f.grpcUnlinkStaleUDS)
	fmt.Println("*promListenNetwork:", *f.promListenNetwork)
	fmt.Println("*promUnixSocketMode:", *f.promUnixSocketMode)
	fmt.Println("*promUnlinkStaleUnixSocket:", *f.promUnlinkStaleUDS)
	fmt.Println("*listener:", f.listeners.String())
}

func buildConfig(f *mainFlags, des *xtcp_config.EnabledDeserializers) *xtcp_config.XtcpConfig {
	grpcListener := buildOptionalListenerEndpoint(*f.grpcListenNetwork, *f.grpcListenAddress, *f.grpcUnixSocketMode, *f.grpcUnlinkStaleUDS, true)
	prometheusListener := buildOptionalListenerEndpoint(*f.promListenNetwork, *f.promListen, *f.promUnixSocketMode, *f.promUnlinkStaleUDS, false)
	return &xtcp_config.XtcpConfig{
		NlTimeoutMilliseconds:        *f.nltimeout,
		PollFrequency:                durationpb.New(*f.pollFrequency),
		PollTimeout:                  durationpb.New(*f.pollTimeout),
		MaxLoops:                     *f.maxLoops,
		Netlinkers:                   uint32(*f.netlinkers),
		NetlinkersDoneChanSize:       netlinkerDoneChSizeCst,
		NlmsgSeq:                     uint32(*f.nlmsgSeq),
		PacketSize:                   *f.packetSize,
		PacketSizeMply:               uint32(*f.packetSizeMply),
		WriteFiles:                   uint32(*f.writeFiles),
		CapturePath:                  *f.capturePath,
		Modulus:                      *f.modulus,
		MarshalTo:                    *f.marshal,
		CsvColumns:                   *f.columns,
		EnvelopeFlushThresholdBytes:  uint32(*f.envelopeFlushBytes),
		EnvelopeFlushThresholdRows:   uint32(*f.envelopeFlushRows),
		KafkaCompression:             *f.kafkaCompression,
		S3Endpoint:                   *f.s3Endpoint,
		S3Bucket:                     *f.s3Bucket,
		S3Prefix:                     *f.s3Prefix,
		S3AccessKey:                  *f.s3AccessKey,
		S3SecretKey:                  *f.s3SecretKey,
		S3Region:                     *f.s3Region,
		S3SkipBucketProbe:            *f.s3SkipBucketProbe,
		S3AllowInsecure:              *f.s3AllowInsecure,
		S3CaFile:                     *f.s3CAFile,
		S3ParquetFlushThresholdBytes: uint32(*f.s3ParquetFlushBytes),
		PollJitterPct:                uint32(*f.pollJitterPct),
		S3FlushInterval:              durationpb.New(*f.s3FlushInterval),
		S3FlushJitterPct:             uint32(*f.s3FlushJitterPct),
		S3FlushThresholdJitterPct:    uint32(*f.s3FlushThresholdJitterPct),
		S3UploadMaxAttempts:          uint32(*f.s3UploadMaxAttempts),
		S3UploadBackoffCap:           durationpb.New(*f.s3UploadBackoffCap),
		S3QueueDepth:                 uint32(*f.s3QueueDepth),
		S3MaxBufferedBytes:           *f.s3MaxBufferedBytes,
		S3SpillDir:                   *f.s3SpillDir,
		S3SpillMaxBytes:              *f.s3SpillMaxBytes,
		TcpWriteTimeout:              durationpb.New(*f.tcpWriteTimeout),
		TcpQueueDepth:                uint32(*f.tcpQueueDepth),
		TcpMaxBufferedBytes:          *f.tcpMaxBufferedBytes,
		ReconcileFrequency:           durationpb.New(*f.reconcileFrequency),
		ReconcileBeforePoll:          *f.reconcileBeforePoll,
		ReportOwnListenerSockets:     *f.reportOwnListenerSockets,
		MaxDumpBytes:                 *f.maxDumpBytes,
		MaxRecordsPerNetns:           *f.maxRecordsPerNetns,
		MaxNetns:                     uint32(*f.maxNetns),
		MaxRecordsPerPoll:            *f.maxRecordsPerPoll,
		IoUringSockstatBatchSize:     uint32(*f.ioUringSockstatBatchSize),
		IoUringSockstatWorkers:       uint32(*f.ioUringSockstatWorkers),
		ReconcileTimeout:             durationpb.New(*f.reconcileTimeout),
		MaxNetnsPerOwner:             uint32(*f.maxNetnsPerOwner),
		MaxNetnsAddsPerReconcile:     uint32(*f.maxNetnsAddsPerReconcile),
		NsDiscovery:                  *f.nsDiscovery,
		PyroscopeUrl:                 *f.pyroscopeUrl,
		PyroscopeAppName:             *f.pyroscopeAppName,
		PyroscopeSampleHz:            uint32(*f.pyroscopeSampleHz),
		PyroscopeUploadIntervalSec:   uint32(*f.pyroscopeUploadSec),
		Dest:                         *f.dest,
		DestWriteFiles:               uint32(*f.destWriteFiles),
		Topic:                        *f.topic,
		XtcpProtoFile:                *f.xtcpProtoFile,
		KafkaSchemaUrl:               *f.kafkaSchemaUrl,
		KafkaProduceTimeout:          durationpb.New(*f.produceTimeout),
		DebugLevel:                   uint32(*f.d),
		Label:                        *f.label,
		Tag:                          *f.tag,
		Location:                     *f.location,
		Hostname:                     *f.hostname,
		// DaemonVersion: build provenance (-ldflags) stamped on every record.
		DaemonVersion:             versionString(),
		ResolveContainerId:        *f.resolveContainerId,
		EnrichContainerEnable:     *f.enrichContainer,
		DockerSocketPath:          *f.dockerSocket,
		EnrichLldpEnable:          *f.enrichLldp,
		LldpdSocketPath:           *f.lldpdSocket,
		LldpdVersionHint:          *f.lldpdVersionHint,
		EnrichNicEnable:           *f.enrichNic,
		UplinkCount:               uint32(*f.uplinkCount),
		UplinkInterfaces:          splitCSV(*f.uplinkInterfaces),
		PopulateNsid:              *f.populateNsid,
		EnrichAsnEnable:           *f.enrichAsn,
		AsnDbPath:                 *f.asnDbPath,
		AsnRefreshInterval:        durationpb.New(*f.asnRefreshInterval),
		IpmetaBootstrapPath:       *f.ipmetaBootstrapPath,
		IpmetaCachePath:           *f.ipmetaCachePath,
		EnrichLocalityEnable:      *f.enrichLocality,
		LocalityRefreshInterval:   durationpb.New(*f.localityRefreshInterval),
		LocalityEventsEnable:      *f.localityEvents,
		EventsEnable:              *f.eventsEnable,
		EventsDest:                *f.eventsDest,
		EventsFlushIntervalMs:     uint32(f.eventsFlushInterval.Milliseconds()),
		EventsFlushThresholdRows:  uint32(*f.eventsFlushRows),
		EventsFlushThresholdBytes: uint32(*f.eventsFlushBytes),
		LinkMonitor:               buildLinkMonitorConfig(f),
		Ipv4Ttl:                   uint32(*f.ipv4Ttl),
		Ipv6HopLimit:              uint32(*f.ipv6HopLimit),
		ListenerAuth:              buildListenerAuth(f),
		AdminListenerAuth:         buildAdminListenerAuth(f),
		GrpcPort:                  uint32(*f.grpcPort),
		GrpcListener:              grpcListener,
		PrometheusListener:        prometheusListener,
		EnabledDeserializers:      des,

		IoUring:              *f.ioUring,
		IoUringRecvBatchSize: uint32(*f.ioUringRecvBatch),
		IoUringCqeBatchSize:  uint32(*f.ioUringCqeBatch),
		DebugPrometheus:      *f.debugPrometheus,
	}
}

func buildOptionalListenerEndpoint(networkValue, address string, unixSocketMode uint, unlinkStale bool, allowAddressOnly bool) *xtcp_config.ListenerEndpoint {
	if strings.TrimSpace(networkValue) == "" && (!allowAddressOnly || strings.TrimSpace(address) == "") {
		return nil
	}
	ep, err := listener.ProtoEndpoint(networkValue, address, unixSocketMode, unlinkStale)
	if err != nil {
		fatalf("listener config: %v", err)
		return nil
	}
	return ep
}

// startProfile installs the pkg/profile hook selected by `mode` and
// returns the corresponding Stop closure for the caller to defer.
// "github.com/pkg/profile"
// https://dave.cheney.net/2013/07/07/introducing-profile-super-simple-profiling-for-go-programs
// e.g. ./xtcp -profile.mode trace; go tool trace trace.out
// e.g. ./xtcp -profile.mode cpu; go tool pprof -http=":8081" xtcp cpu.pprof
func startProfile(mode string, debugLevel uint) func() {
	if debugLevel > 10 {
		log.Println("*profileMode:", mode)
	}
	var p interface{ Stop() }
	switch mode {
	case "cpu":
		p = profile.Start(profile.CPUProfile, profile.ProfilePath("."))
	case "mem":
		p = profile.Start(profile.MemProfile, profile.ProfilePath("."))
	case "memheap":
		p = profile.Start(profile.MemProfileHeap, profile.ProfilePath("."))
	case "mutex":
		p = profile.Start(profile.MutexProfile, profile.ProfilePath("."))
	case "block":
		p = profile.Start(profile.BlockProfile, profile.ProfilePath("."))
	case "trace":
		p = profile.Start(profile.TraceProfile, profile.ProfilePath("."))
	case "goroutine":
		p = profile.Start(profile.GoroutineProfile, profile.ProfilePath("."))
	default:
		if debugLevel > 1000 {
			log.Println("No profiling")
		}
		return func() {}
	}
	return p.Stop
}

// startPyroscope starts the Pyroscope continuous-profiling agent if a
// server URL is configured. Returns a stop function (no-op when the
// agent is disabled). All five profile types are enabled so a single
// scrape gives operators CPU, memory, goroutine, mutex, and block data
// — essential for diagnosing the kind of OS-thread accumulation that
// killed the first 12 h soak.
func startPyroscope(url, appName string, sampleHz, uploadSec uint, debugLevel uint) func() {
	if url == "" {
		if debugLevel > 1000 {
			log.Println("Pyroscope disabled (empty -pyroscopeUrl)")
		}
		return func() {}
	}
	if appName == "" {
		appName = pyroscopeAppNameCst
	}
	if sampleHz == 0 {
		sampleHz = 100
	}
	if uploadSec == 0 {
		uploadSec = 15
	}
	cfg := pyroscope.Config{
		ApplicationName: appName,
		ServerAddress:   url,
		UploadRate:      time.Duration(uploadSec) * time.Second,
		SampleRate:      uint32(sampleHz),
		ProfileTypes: []pyroscope.ProfileType{
			pyroscope.ProfileCPU,
			pyroscope.ProfileAllocObjects,
			pyroscope.ProfileAllocSpace,
			pyroscope.ProfileInuseObjects,
			pyroscope.ProfileInuseSpace,
			pyroscope.ProfileGoroutines,
			pyroscope.ProfileMutexCount,
			pyroscope.ProfileMutexDuration,
			pyroscope.ProfileBlockCount,
			pyroscope.ProfileBlockDuration,
		},
	}
	p, err := pyroscope.Start(cfg)
	if err != nil {
		// Profiling is observability, never block startup on it.
		log.Printf("pyroscope agent disabled: %v", err)
		return func() {}
	}
	if debugLevel > 10 {
		log.Printf("Pyroscope agent started: server=%s app=%s sampleHz=%d uploadInterval=%ds",
			url, appName, sampleHz, uploadSec)
	}
	return func() {
		if err := p.Stop(); err != nil {
			log.Printf("pyroscope stop: %v", err)
		}
	}
}

// versionString builds the -v output line. Exposed (lowercase but in the
// same package, called from tests) so the version-flag path is testable
// without a subprocess.
func versionString() string {
	return fmt.Sprintf("xtcp commit:%s\tdate(UTC):%s\tversion:%s%s",
		commit, date, version, buildSuffix())
}

// buildSuffix marks a binary that carries the netlink capture writer, so a
// debug build is recognizable from its version line.
func buildSuffix() string {
	if xtcp.CaptureCompiledIn {
		return "+capture"
	}
	return ""
}

// prepareConfig runs the env-override + validation portion of main() up
// to (but not including) the NewXTCP / RunWithPoller daemon-start step.
// Returns the built *xtcp_config.XtcpConfig and a `done` flag set when
// either -v or -conf short-circuited the run (caller should exit 0).
func prepareConfig(f *mainFlags) (*xtcp_config.XtcpConfig, bool) {
	if *f.v {
		log.Print(versionString())
		return nil, true
	}

	environmentOverrideDebugLevel(f.d, *f.d)
	debugLevel = *f.d

	if debugLevel > 10 {
		printFlags(f)
	}

	c := buildConfig(f, getDeserializers(*f.deserializers))

	if debugLevel > 100 {
		printConfig(c, "Before environmentOverrideConfig")
	}
	environmentOverrideConfig(c, debugLevel)
	if debugLevel > 100 {
		printConfig(c, "After environmentOverrideConfig")
	}

	if *f.conf {
		printConfig(c, "conf argument")
		return c, true
	}
	return c, false
}

// daemonRunner builds the xtcp daemon and runs it. Defaults to the
// production xtcp.NewXTCP + RunWithPoller path; tests substitute a stub
// that returns immediately so cmd/xtcp2 tests don't need real netlink.
var daemonRunner = runDaemonDefault

// pendingReexec is the config a ConfigService.Set soft restart asked for.
// runDaemonDefault records it once the daemon has drained; finishMain
// re-execs into it after runMain has returned.
var pendingReexec atomic.Pointer[xtcp_config.XtcpConfig]

func main() {
	misc.DieIfNotLinux()
	os.Exit(finishMain(runMain(context.Background()), execSelfWithConfig))
}

// finishMain re-execs into a pending soft-restart config, and otherwise
// returns code for os.Exit. It runs after runMain's deferred cleanup on
// purpose: those defers stop the CPU profilers (-profile.mode=cpu and the
// Pyroscope agent). A running CPU profile arms ITIMER_PROF, which survives
// execve while SIGPROF reverts to its default action, so exec'ing with the
// profile still on kills the new image ("Profiling timer expired") before
// the Go runtime installs its handler, and systemd restarts xtcp2 with the
// old config. A failed run (non-zero code) is never re-exec'd.
func finishMain(code int, reexec func(*xtcp_config.XtcpConfig)) int {
	if newCfg := pendingReexec.Swap(nil); newCfg != nil && code == 0 {
		reexec(newCfg) // returns only if the exec failed
	}
	return code
}

// startupConfig builds the config the daemon runs: flags and env, the
// _FILE secrets, the soft-restart carry, then the checks that refuse it
// before anything binds or starts. A nil config means exit with the code.
func startupConfig(f *mainFlags) (*xtcp_config.XtcpConfig, int) {
	c, done := prepareConfig(f)
	if done {
		return nil, 0
	}
	// #343: refuse an unknown mode before any file read or bind — the
	// builders leave a typo as unset and the credential would infer the
	// mode, so the daemon would keep working with the operator's typo
	// visible only in the startup print.
	if err := checkAuthModeStrings(f); err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return nil, exitCodeFor(err)
	}
	if err := applySecretFiles(c); err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return nil, exitCodeFor(err)
	}
	environmentOverrideProm(f.promListen, f.promPath, debugLevel)
	if err := configureListeners(c, *f.listeners, legacyListenerSettings(flag.CommandLine), *f.promListen); err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return nil, exitCodeFor(err)
	}

	// Soft-restart carry: if a prior ConfigService.Set re-exec'd us with a full
	// config in the environment, that config wins over the flag/env-derived one.
	// A malformed value is fatal — the restart intent is explicit, so silently
	// falling back to the flag config would be surprising and wrong.
	if envc, ok, err := loadReconfigureConfig(); err != nil {
		fatalf("reconfigure: invalid %s: %v", reconfigureEnvKey, err)
		return nil, 1
	} else if ok {
		c = envc
		if debugLevel > 10 {
			log.Printf("reconfigure: loaded config from %s (soft restart)", reconfigureEnvKey)
		}
	}

	// Refuse a config that needs a debug writer this binary was built
	// without (netlink capture, the file destination), before anything
	// binds or starts. Checked after the soft-restart carry so that config
	// is covered too.
	if err := xtcp.CheckBuildSupport(c); err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return nil, exitCodeFor(err)
	}
	if err := xtcp.CheckS3Transport(c); err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return nil, exitCodeFor(err)
	}
	return c, 0
}

// runMain wires the production main body. Extracted so tests can run
// it with stubbed daemonRunner / listenersStarter.
func runMain(ctx context.Context) int {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	complete := make(chan struct{}, signalChannelSizeCst)
	initSignalHandler(cancel, complete, linkMonitorHTTP.rebaseline, reconcileTreatments)

	f := defineFlags()
	flag.Parse()
	if err := checkNoPositional(flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return 2
	}
	if err := checkSecretFlags(flag.CommandLine, productionBuild()); err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return exitCodeFor(err)
	}

	// Container HEALTHCHECK mode: probe the local /readyz and exit, without
	// starting the daemon. The scratch image has no shell/curl, so the binary
	// self-checks (same pattern as the docker_custom_scrape exporter).
	if *f.healthcheck {
		return runHealthcheck(runCtx, f)
	}

	c, code := startupConfig(f)
	if c == nil {
		return code
	}
	// Validate the whole config, then resolve the listeners and their
	// credentials, before anything binds or starts.
	if err := protovalidate.Validate(c); err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2: config validation failed:", err)
		return exitUsage
	}
	if err := checkTreatmentFlags(*f.treatmentConfig, *f.treatmentAttribution); err != nil {
		// A build without the agent, or both modes at once, is a property of
		// the deployment that is identical on every host: fail loudly.
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return exitUsage
	}
	specs, warnings, err := listeners.Resolve(c, readSecretFile)
	for _, w := range warnings {
		log.Printf("WARNING: %s", w)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return exitCodeFor(err)
	}

	environmentOverrideGoMaxProcs(f.goMaxProcs, debugLevel)
	if runtime.NumCPU() > int(*f.goMaxProcs) {
		mp := runtime.GOMAXPROCS(int(*f.goMaxProcs))
		if debugLevel > 10 {
			log.Printf("Main runtime.GOMAXPROCS now:%d was:%d\n", *f.goMaxProcs, mp)
		}
	}

	// Cap the Go-runtime OS thread pool. Default is 10000, which means a
	// thread-accumulating bug (xtcp2 burned ~1121 threads in a 1h soak with
	// 4-per-sec ns churn) silently grows until clone(2) returns EAGAIN and
	// the runtime *fatal-errors* with `failed to create new OS thread`.
	// 2000 is high enough for legitimate burst load (one Recvfrom-blocked
	// receiver per socket × hundreds of namespaces) but catches the leak
	// before it crashes; SetMaxThreads converts the leak into a controlled
	// abort with the same diagnostic.
	// Override via -maxThreads if a future deployment legitimately needs
	// more (e.g. >500 simultaneous namespaces).
	if *f.maxThreads > 0 {
		debugSetMaxThreads(*f.maxThreads, debugLevel)
	}

	// #389: record the effective thread ceiling for the namespace
	// admission budget — the reconcile admits at most (threads − 500)/2
	// namespaces (3 each with -eventsEnable + -localityEvents) so a
	// namespace fleet cannot pass the thread ceiling before -maxNetns
	// engages (measured: the fatal fired at ~937 empty flood namespaces on
	// the 2000 default, with -maxNetns still at 4096). 0 keeps the Go
	// default (10,000).
	xtcp.SetNetnsThreadBudget(*f.maxThreads)

	defer startProfile(*f.profileMode, debugLevel)()
	defer startPyroscope(c.PyroscopeUrl, c.PyroscopeAppName,
		uint(c.PyroscopeSampleHz), uint(c.PyroscopeUploadIntervalSec),
		debugLevel)()

	linkMonitorHTTP.promPath = *f.promPath
	// The HTTP listeners drain after the daemon, so scrapes and /readyz see
	// the shutdown through to the end.
	var httpWG sync.WaitGroup
	defer httpWG.Wait()
	defer cancel()
	grpcLns, tcpEndpoints, err := listenersStarter(runCtx, &httpWG, specs, *f.promPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "xtcp2:", err)
		return exitCodeFor(err)
	}
	// Publish the actual bound endpoints before the first poll can decode
	// records (#435: endpoints, so same-port unrelated traffic is not
	// dropped — see SetSelfListenerEndpoints).
	xtcp.SetSelfListenerEndpoints(tcpEndpoints...)

	// c.Location, not the flag: LOCATION from the environment counts too.
	stopTreatments, err := startTreatments(runCtx, *f.treatmentConfig, *f.treatmentAttribution, c.Location)
	if err != nil {
		// Controller availability/configuration must not stop socket telemetry.
		log.Printf("treatment agent unavailable: %v", err)
	} else {
		defer stopTreatments()
	}
	daemonRunner(runCtx, cancel, c, grpcLns)
	closeGRPCListeners(grpcLns)
	// The signal handler exits once complete is sent, so drain first.
	cancel()
	httpWG.Wait()
	select {
	case complete <- struct{}{}:
	default:
	}
	if debugLevel > 10 {
		log.Println("xtcp2.go Main complete - farewell")
	}
	return 0
}

// runDaemonDefault is the production daemon body: build an xtcp instance
// and run RunWithPoller until ctx cancels the WG.
func runDaemonDefault(ctx context.Context, cancel context.CancelFunc, c *xtcp_config.XtcpConfig, grpcLns []xtcp.GRPCListener) {
	x := xtcp.NewXTCP(ctx, cancel, c)
	if stamp := treatmentStamper(); stamp != nil {
		x.SetTreatmentStamper(stamp)
	}
	x.SetGRPCListeners(grpcLns)
	detach, err := linkMonitorHTTP.attach(x)
	if err != nil {
		fatalf("link monitor http: %v", err)
		return
	}

	// Soft-restart wiring: the gRPC ConfigService.Set handler calls this hook
	// with a validated new config. Record it, then (after a short grace so the
	// Set response reaches the client) cancel the run context to start graceful
	// shutdown. Buffered channel + non-blocking send: only the first request in
	// a shutdown window is honored.
	restartCh := make(chan *xtcp_config.XtcpConfig, 1)
	x.OnReconfigure(func(newCfg *xtcp_config.XtcpConfig) {
		select {
		case restartCh <- newCfg:
		default:
		}
		time.AfterFunc(reconfigureGraceDelay, cancel)
	})

	if debugLevel > 10 {
		log.Println("xtcp.Run(ctx, &wg)")
	}
	var wg sync.WaitGroup
	wg.Add(1)
	x.RunWithPoller(ctx, &wg)
	if debugLevel > 10 {
		log.Println("xtcp.Run(ctx) complete. wg.Wait()")
	}
	wg.Wait()
	detach()

	// Graceful shutdown is complete here — the Poller's deferred flush and
	// closeDestination have drained all buffered records, so no data is lost.
	// If a reconfigure was requested, hand the new config to finishMain, which
	// re-execs (same binary, same container/PID) once runMain's deferred
	// cleanup has stopped the profilers.
	select {
	case newCfg := <-restartCh:
		pendingReexec.Store(newCfg)
	default:
	}
}

// loadReconfigureConfig returns the full XtcpConfig carried across a
// soft-restart re-exec: the config from the reconfigureEnvKey environment
// variable, and its secrets from the memfd reconfigureMemfdFDKey names (see
// reexec_handoff.go). ok is false when the variable is unset/empty (normal
// first boot). A non-nil error means the carry was present but unusable.
func loadReconfigureConfig() (c *xtcp_config.XtcpConfig, ok bool, err error) {
	v, present := os.LookupEnv(reconfigureEnvKey)
	if !present || v == "" {
		if fd, set := os.LookupEnv(reconfigureMemfdFDKey); set && fd != "" {
			return nil, false, fmt.Errorf("%w: %s is set without %s", errReconfigureSecrets,
				reconfigureMemfdFDKey, reconfigureEnvKey)
		}
		return nil, false, nil
	}
	c = &xtcp_config.XtcpConfig{}
	if err := protojson.Unmarshal([]byte(v), c); err != nil {
		return nil, false, err
	}
	if err := loadReconfigureSecrets(c); err != nil {
		return nil, false, err
	}
	return c, true, nil
}

// execSelfWithConfig re-execs this binary in place (same PID/container),
// carrying newCfg so the fresh process boots with it: the config, secrets
// blanked, as protojson in reconfigureEnvKey, and the secrets in a sealed
// memfd (reexec_handoff.go). argv is rebuilt from the flags the command line
// set, so process-level flags carry unchanged; only the XtcpConfig is
// overridden at startup. On success syscall.Exec does not return; on failure
// it logs and returns so the caller exits normally.
func execSelfWithConfig(newCfg *xtcp_config.XtcpConfig) {
	exe, err := os.Executable()
	if err != nil {
		log.Printf("reconfigure: os.Executable failed, cannot re-exec: %v", err)
		return
	}
	redacted, secrets := splitSecrets(newCfg)
	js, err := protojson.Marshal(redacted)
	if err != nil {
		log.Printf("reconfigure: protojson.Marshal failed, cannot re-exec: %v", err)
		return
	}
	// ConfigService.Set refuses a config past this, so reaching it means a
	// caller skipped Set; execve would fail with E2BIG.
	if len(js) > xtcp.ReconfigureMaxConfigBytes {
		log.Printf("reconfigure: config is %d bytes, past %d, cannot re-exec", len(js), xtcp.ReconfigureMaxConfigBytes)
		return
	}
	env := envWithoutKey(envWithoutKey(os.Environ(), reconfigureEnvKey), reconfigureMemfdFDKey)
	env = append(env, reconfigureEnvKey+"="+string(js))
	var carried *os.File
	if proto.Size(secrets) > 0 {
		sb, err := protojson.Marshal(secrets)
		if err != nil {
			log.Printf("reconfigure: protojson.Marshal of the secrets failed, cannot re-exec: %v", err)
			return
		}
		f, fd, err := secretsMemfd(sb)
		if err != nil {
			log.Printf("reconfigure: cannot carry the secrets, cannot re-exec: %v", err)
			return
		}
		carried = f
		env = append(env, reconfigureMemfdFDKey+"="+strconv.Itoa(fd))
	}
	argv := reexecArgv(exe, flag.CommandLine)
	log.Printf("reconfigure: re-exec %s (soft restart, config %d bytes, %d flags)", exe, len(js), len(argv)-1)
	if err := syscall.Exec(exe, argv, env); err != nil {
		log.Printf("reconfigure: syscall.Exec failed: %v", err)
	}
	if carried != nil {
		if err := carried.Close(); err != nil {
			log.Printf("reconfigure: closing the secrets memfd: %v", err)
		}
	}
}

// envWithoutKey returns env with any existing KEY=... entries for key removed,
// so a re-exec replaces rather than duplicates the carried config.
func envWithoutKey(env []string, key string) []string {
	prefix := key + "="
	out := env[:0:0]
	for _, e := range env {
		if strings.HasPrefix(e, prefix) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// initSignalHandler sets up signal handling for the process, and
// will call cancel() when received. SIGUSR1 calls rebaseline instead.
// The signals are routed before it returns and the loop runs in its own
// goroutine, so a SIGTERM sent while flags are still being parsed takes the
// graceful path instead of Go's default, which exits at once. (Go drops a
// SIGUSR1 that arrives before any Notify; it never kills the process.)
func initSignalHandler(cancel context.CancelFunc, complete <-chan struct{}, rebaseline func(), reconcile ...func()) {
	c := notifySignals()
	go awaitSignalAndShutdown(c, cancel, complete, cancelSleepTimeCst, true, rebaseline, reconcile...)
}

// notifySignals routes SIGINT, SIGTERM and SIGUSR1 to the returned channel.
func notifySignals() chan os.Signal {
	c := make(chan os.Signal, signalChannelSizeCst)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM, syscall.SIGUSR1, syscall.SIGHUP)
	return c
}

// awaitSignalAndShutdown blocks on `sigs` until a signal other than SIGUSR1,
// calls cancel(), then waits for
// either `complete` or `timeout` before optionally calling os.Exit(0).
// Split out so tests can drive it with a synthetic sigs channel and
// doExit=false (without raising real OS signals or terminating the test
// process).
func awaitSignalAndShutdown(
	sigs <-chan os.Signal,
	cancel context.CancelFunc,
	complete <-chan struct{},
	timeout time.Duration,
	doExit bool,
	rebaseline func(),
	reconcile ...func(),
) {
	// SIGUSR1 never shuts down; a nil rebaseline ignores it.
	for sig := <-sigs; sig == syscall.SIGUSR1 || sig == syscall.SIGHUP; sig = <-sigs {
		if sig == syscall.SIGUSR1 && rebaseline != nil {
			rebaseline()
		}
		if sig == syscall.SIGHUP {
			for _, fn := range reconcile {
				if fn != nil {
					fn()
				}
			}
		}
	}
	log.Printf("Signal caught, closing application")
	cancel()

	log.Printf("Signal caught, cancel() called, and sleeping to allow goroutines to close, sleeping:%s",
		timeout.String())
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-complete:
		log.Printf("<-complete exit(0)")
	case <-timer.C:
		log.Printf("Sleep complete, goodbye! exit(0)")
	}

	if doExit {
		os.Exit(0) //nolint:gocritic // intentional process exit; deferred timer.Stop is moot once the process terminates
	}
}

// runHealthcheck probes /readyz on the listener serving health and returns a
// process exit code: 0 when ready (HTTP 200), 1 otherwise (not ready, or
// unreachable). It is the `-healthcheck` mode used by the container
// HEALTHCHECK on the scratch image (no shell/curl to run an external probe).
// It resolves the listeners from the same flags and env as the daemon,
// quietly, and sends the health listener's credential.
func runHealthcheck(ctx context.Context, f *mainFlags) int {
	c := buildConfig(f, nil)
	environmentOverrideConfig(c, 0)
	environmentOverrideProm(f.promListen, f.promPath, 0)
	err := applyListenerSecretFiles(c)
	if err == nil {
		err = configureListeners(c, *f.listeners, legacyListenerSettings(flag.CommandLine), *f.promListen)
	}
	var specs []listeners.Spec
	if err == nil {
		specs, _, err = listeners.Resolve(c, readSecretFile)
	}
	if err != nil {
		log.Printf("healthcheck: %v", err)
		return 1
	}
	s, ok := listeners.Find(specs, listeners.Health)
	if !ok {
		log.Printf("healthcheck: no listener serves health")
		return 1
	}
	return probeReady(ctx, s.Endpoint, s.ClientAuth())
}

// probeReady GETs /readyz on ep. A TCP listener on an unspecified address is
// probed on loopback.
func probeReady(ctx context.Context, ep listener.Endpoint, clientAuth listenerauth.ClientAuth) int {
	target := "unix:" + ep.Address
	url := "http://unix/readyz"
	var d net.Dialer
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		return d.DialContext(ctx, listener.NetworkUnix, ep.Address)
	}
	if ep.Network == listener.NetworkTCP {
		addr, err := loopbackTarget(ep.Address)
		if err != nil {
			log.Printf("healthcheck: %v", err)
			return 1
		}
		target, url = addr, "http://"+addr+"/readyz"
		dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return d.DialContext(ctx, listener.NetworkTCP, addr)
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		log.Printf("healthcheck: new request %s: %v", target, err)
		return 1
	}
	listenerauth.HTTPRequestWithClientAuth(req, clientAuth, time.Now())
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DialContext: dial}}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("healthcheck: GET %s /readyz: %v", target, err)
		return 1
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		return 0
	}
	log.Printf("healthcheck: %s /readyz -> %d", target, resp.StatusCode)
	return 1
}

// loopbackTarget is the address to probe a TCP listener on: its own, or
// loopback when it listens on all addresses.
func loopbackTarget(address string) (string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return "", fmt.Errorf("health listener address %q: %w", address, err)
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	return net.JoinHostPort(host, port), nil
}

// environmentOverrideProm MUTATES promListen, promPath, if the environment
// variables exist.  This allows over riding the cli flags
func environmentOverrideProm(promListen, promPath *string, debugLevel uint) {
	key := "PROM_LISTEN"
	if value, exists := os.LookupEnv(key); exists {
		*promListen = value
		if debugLevel > 10 {
			log.Printf("key:%s, c.PromListen:%s", key, *promListen)
		}
	}

	key = "PROM_PATH"
	if value, exists := os.LookupEnv(key); exists {
		*promPath = value
		if debugLevel > 10 {
			log.Printf("key:%s, c.PromPath:%s", key, *promPath)
		}
	}
}

// environmentOverrideDebugLevel MUTATES d if env var is set.
//
// Atoi+uint(i) wraps negative values to MaxUint (the bug 11 trap from
// the prior envUint{32,64} fix); ParseUint rejects "-1" up front so
// DEBUG_LEVEL=-5 doesn't silently turn every debug check into "yes".
func environmentOverrideDebugLevel(d *uint, debugLevel uint) {
	key := "DEBUG_LEVEL"
	if value, exists := os.LookupEnv(key); exists {
		if i, err := strconv.ParseUint(value, base10, sixtyFour); err == nil {
			*d = uint(i)
			if debugLevel > 10 {
				log.Printf("key:%s, d:%d", key, *d)
			}
		}
	}
}

// environmentOverrideGoMaxProcs MUTATES goMaxProcs if env var is set.
// Same fix shape as environmentOverrideDebugLevel above — ParseUint
// rejects negative values that previously wrapped via Atoi + uint(i).
// debugSetMaxThreads bounds the Go runtime's OS thread pool. Default Go is
// 10000; soak runs showed a thread-accumulation pattern that crashed near
// 1121 (RLIMIT_NPROC, errno=11). Capping at a chosen value via runtime/debug
// keeps the failure mode explicit + configurable instead of trip-wired by
// whatever ulimit happens to be in effect.
func debugSetMaxThreads(n int, debugLevel uint) {
	prev := runtimeDebug.SetMaxThreads(n)
	if debugLevel > 10 {
		log.Printf("debug.SetMaxThreads: cap=%d (previous=%d)", n, prev)
	}
}

func environmentOverrideGoMaxProcs(goMaxProcs *uint, debugLevel uint) {
	key := "GOMAXPROCS"
	if value, exists := os.LookupEnv(key); exists {
		if i, err := strconv.ParseUint(value, base10, sixtyFour); err == nil {
			*goMaxProcs = uint(i)
			if debugLevel > 10 {
				log.Printf("key:%s, goMaxProcs:%d", key, *goMaxProcs)
			}
		}
	}
}

// environmentOverrideConfig MUTATES the config if environment variables exist
// this is to allow the environment variables to override the arguments
// (probably poor form to be mutatating)
func environmentOverrideConfig(c *xtcp_config.XtcpConfig, debugLevel uint) {
	envOverridePolling(c, debugLevel)
	envOverrideNetlinker(c, debugLevel)
	envOverridePacket(c, debugLevel)
	envOverrideMarshalAndDest(c, debugLevel)
	envOverrideCaps(c, debugLevel)
	envOverrideS3Queue(c, debugLevel)
	envOverrideTCPQueue(c, debugLevel)
	envOverrideKafka(c, debugLevel)
	envOverrideLabeling(c, debugLevel)
	envOverrideEnrichment(c, debugLevel)
	envOverrideLinkMonitor(c, debugLevel)
	envOverrideListeners(c, debugLevel)
	envOverrideListenerAuth(c, debugLevel)
}

func buildListenerAuth(f *mainFlags) *xtcp_config.ListenerAuth {
	return &xtcp_config.ListenerAuth{
		Mode:                   listenerAuthModeValue(*f.listenerAuthMode),
		RawToken:               *f.listenerRawToken,
		HmacSharedKey:          *f.listenerHMACKey,
		SignedTokenSkewMinutes: proto.Uint32(uint32(*f.listenerSignedSkew)),
		FailureJitterMin:       durationpb.New(*f.listenerJitterMin),
		FailureJitterMax:       durationpb.New(*f.listenerJitterMax),
	}
}

// buildAdminListenerAuth builds the admin credential from its own mode and
// secrets. Skew and failure jitter are shared with the read credential.
func buildAdminListenerAuth(f *mainFlags) *xtcp_config.ListenerAuth {
	a := buildListenerAuth(f)
	a.Mode = listenerAuthModeValue(*f.listenerAdminMode)
	a.RawToken = *f.listenerAdminToken
	a.HmacSharedKey = *f.listenerAdminHMAC
	return a
}

// listenerAuthModeValue parses a mode flag or env value. Empty is unset, not
// disabled: an unset read credential resolves to raw, so turning auth off
// has to be typed. An unknown value is left as unset HERE — startupConfig
// refuses it (checkAuthModeStrings) before the daemon runs, so no typo'd
// value can reach this parse; the credential inference below is for an unset
// mode only.
func listenerAuthModeValue(s string) xtcp_config.ListenerAuthMode {
	if strings.TrimSpace(s) == "" {
		return xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_UNSPECIFIED
	}
	mode, err := listenerauth.ParseMode(s)
	if err != nil {
		return xtcp_config.ListenerAuthMode_LISTENER_AUTH_MODE_UNSPECIFIED
	}
	return mode
}

// checkAuthModeStrings refuses an unknown -listenerAuthMode,
// -listenerAdminAuthMode, LISTENER_AUTH_MODE or LISTENER_ADMIN_AUTH_MODE
// value (#343): the builders leave a typo as unset and the credential then
// infers the mode, so a typo'd deployment keeps working and the drift
// surfaces only in an incident's startup print. Startup is the whole fix —
// there is no later check — so every one of the four knobs is read here,
// flagged or env, and each refusal names the knob and the value.
func checkAuthModeStrings(f *mainFlags) error {
	knobs := []struct{ name, value string }{
		{"-listenerAuthMode", *f.listenerAuthMode},
		{"-listenerAdminAuthMode", *f.listenerAdminMode},
		{"LISTENER_AUTH_MODE", os.Getenv("LISTENER_AUTH_MODE")},
		{"LISTENER_ADMIN_AUTH_MODE", os.Getenv("LISTENER_ADMIN_AUTH_MODE")},
	}
	for _, knob := range knobs {
		if strings.TrimSpace(knob.value) == "" {
			continue // unset, not disabled — typing off stays deliberate
		}
		if _, err := listenerauth.ParseMode(knob.value); err != nil {
			return fmt.Errorf("%w: %s %v", errUsage, knob.name, err)
		}
	}
	return nil
}

func envOverrideListenerAuth(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if c.ListenerAuth == nil {
		c.ListenerAuth = &xtcp_config.ListenerAuth{}
	}
	a := c.ListenerAuth
	envOverrideAuthCredential(a, "LISTENER_", "listener", debugLevel)
	if v, ok := envUint32("LISTENER_SIGNED_SKEW_MINUTES"); ok {
		a.SignedTokenSkewMinutes = proto.Uint32(v)
	}
	if v, ok := envDuration("LISTENER_AUTH_FAILURE_JITTER_MIN"); ok {
		a.FailureJitterMin = durationpb.New(v)
	}
	if v, ok := envDuration("LISTENER_AUTH_FAILURE_JITTER_MAX"); ok {
		a.FailureJitterMax = durationpb.New(v)
	}
	if c.AdminListenerAuth == nil {
		c.AdminListenerAuth = &xtcp_config.ListenerAuth{}
	}
	admin := c.AdminListenerAuth
	envOverrideAuthCredential(admin, "LISTENER_ADMIN_", "listener admin", debugLevel)
	// The admin credential shares the read credential's timing knobs.
	admin.SignedTokenSkewMinutes = a.SignedTokenSkewMinutes
	admin.FailureJitterMin = a.FailureJitterMin
	admin.FailureJitterMax = a.FailureJitterMax
}

// envOverrideAuthCredential applies <prefix>AUTH_MODE, <prefix>RAW_TOKEN and
// <prefix>HMAC_SHARED_KEY. The _FILE forms are read afterwards by
// applySecretFiles, which can fail startup on a bad file.
func envOverrideAuthCredential(a *xtcp_config.ListenerAuth, prefix, what string, debugLevel uint) {
	if v, ok := envString(prefix + "AUTH_MODE"); ok && strings.TrimSpace(v) != "" {
		// A non-empty value that does not parse never reaches here in the
		// daemon: startupConfig refuses it first (checkAuthModeStrings).
		// The mode is only assigned on a clean parse so this helper stays
		// inert for callers without that guard.
		if mode, err := listenerauth.ParseMode(v); err == nil {
			a.Mode = mode
			logEnv(prefix+"AUTH_MODE", what+" auth mode set", debugLevel)
		}
	}
	if v, ok := os.LookupEnv(prefix + "RAW_TOKEN"); ok {
		a.RawToken = v
		logEnv(prefix+"RAW_TOKEN", what+" raw token set", debugLevel)
	}
	if v, ok := os.LookupEnv(prefix + "HMAC_SHARED_KEY"); ok {
		a.HmacSharedKey = v
		logEnv(prefix+"HMAC_SHARED_KEY", what+" HMAC key set", debugLevel)
	}
}

// envUint64 parses an env var as base-10 int64 and yields it as uint64.
// Returns ok=false when the var is unset or unparseable.
func envUint64(key string) (uint64, bool) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return 0, false
	}
	// ParseUint (not ParseInt) so a negative env value like "-1" is
	// rejected. Previously: ParseInt + uint64(i) → -1 became MaxUint64.
	u, err := strconv.ParseUint(v, base10, sixtyFour)
	if err != nil {
		return 0, false
	}
	return u, true
}

// envUint32 parses an env var as decimal int and yields it as uint32.
func envUint32(key string) (uint32, bool) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return 0, false
	}
	// Same fix as envUint64: ParseUint rejects negative values that
	// previously wrapped to a huge unsigned via Atoi + uint32(i).
	u, err := strconv.ParseUint(v, base10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(u), true
}

// maxUnixSocketMode is the largest permission-bits value a socket mode may
// take, matching the unix_socket_mode lte 511 rule in xtcp_config.proto.
const maxUnixSocketMode = 0o777

// envFileMode parses a Unix socket mode the way flag.Uint parses
// -promUnixSocketMode: base prefixes apply, so "0600" and "0o600" are octal
// and "384" is decimal. envUint32 read "0600" as decimal 600 (0o1130). A
// value that doesn't parse, or sets bits above 0777, returns (0, false) and
// is logged, so the listener keeps its 0600 default rather than opening up.
func envFileMode(key string) (uint32, bool) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return 0, false
	}
	u, err := strconv.ParseUint(v, 0, 32)
	if err != nil || u > maxUnixSocketMode {
		log.Printf("%s=%q ignored: want permission bits 0..0777, e.g. 0600 or 0660", key, v)
		return 0, false
	}
	return uint32(u), true
}

// envBool parses a boolean env var via strconv.ParseBool (accepts
// 1/t/T/TRUE/true/True and 0/f/F/FALSE/false/False). Returns (false, false)
// when the var is unset or unparseable, so a typo leaves the config default
// untouched rather than silently flipping the flag.
func envBool(key string) (bool, bool) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return false, false
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, false
	}
	return b, true
}

// envDuration parses an env var via time.ParseDuration.
func envDuration(key string) (time.Duration, bool) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return 0, false
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, false
	}
	return d, true
}

// envString returns the env value if set.
func envString(key string) (string, bool) {
	return os.LookupEnv(key)
}

// splitCSV parses a comma-separated flag/env value into a trimmed, non-empty
// string slice (e.g. "eth0, eth1" -> ["eth0","eth1"]). An empty or all-blank
// input yields nil so an unset -uplinkInterfaces leaves UplinkInterfaces unset.
func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func logEnv(key, msg string, debugLevel uint) {
	if debugLevel > 10 {
		log.Printf("key:%s, %s", key, msg)
	}
}

func envOverridePolling(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envUint64("NLTIMEOUTMS"); ok {
		c.NlTimeoutMilliseconds = v
		logEnv("NLTIMEOUTMS", fmt.Sprintf("c.NlTimeoutMilliseconds:%d", v), debugLevel)
	}
	if d, ok := envDuration("POLL_FREQUENCY"); ok {
		c.PollFrequency = durationpb.New(d)
		logEnv("POLL_FREQUENCY", fmt.Sprintf("c.PollingFrequency:%s", c.PollFrequency.String()), debugLevel)
	}
	if d, ok := envDuration("POLL_TIMEOUT"); ok {
		c.PollTimeout = durationpb.New(d)
		logEnv("POLL_TIMEOUT", fmt.Sprintf("c.PollingFrequency:%s", c.PollTimeout.String()), debugLevel)
	}
	if v, ok := envUint64("MAX_LOOPS"); ok {
		c.MaxLoops = v
		logEnv("MAX_LOOPS", fmt.Sprintf("c.MaxLoops:%d", v), debugLevel)
	}
	if v, ok := envUint64("MODULUS"); ok {
		c.Modulus = v
		logEnv("MODULUS", fmt.Sprintf("c.Modulus:%d", v), debugLevel)
	}
	if v, ok := envUint32("POLL_JITTER_PCT"); ok {
		c.PollJitterPct = v
		logEnv("POLL_JITTER_PCT", fmt.Sprintf("c.PollJitterPct:%d", v), debugLevel)
	}
}

func envOverrideNetlinker(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envUint32("NETLINKERS"); ok {
		c.Netlinkers = v
		logEnv("NETLINKERS", fmt.Sprintf("c.Netlinkers:%d", v), debugLevel)
	}
	if v, ok := envUint32("NETLINKERS_DONE_CHAN_SIZE"); ok {
		c.NetlinkersDoneChanSize = v
		logEnv("NETLINKERS_DONE_CHAN_SIZE", fmt.Sprintf("c.NetlinkersDoneChanSize:%d", v), debugLevel)
	}
	if v, ok := envUint32("NLMSQSEQ"); ok {
		c.NlmsgSeq = v
		logEnv("NLMSQSEQ", fmt.Sprintf("c.NlmsgSeq:%d", v), debugLevel)
	}
	if v, ok := envBool("DEBUG_PROMETHEUS"); ok {
		c.DebugPrometheus = v
		logEnv("DEBUG_PROMETHEUS", fmt.Sprintf("c.DebugPrometheus:%t", v), debugLevel)
	}
}

func envOverridePacket(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envUint64("PACKET_SIZE"); ok {
		c.PacketSize = v
		logEnv("PACKET_SIZE", fmt.Sprintf("c.PacketSize:%d", v), debugLevel)
	}
	if v, ok := envUint32("PACKETSIZEMPLY"); ok {
		c.PacketSizeMply = v
		logEnv("PACKETSIZEMPLY", fmt.Sprintf("c.PacketSizeMply:%d", v), debugLevel)
	}
	if v, ok := envUint32("WRITEFILES"); ok {
		c.WriteFiles = v
		logEnv("WRITEFILES", fmt.Sprintf("c.WriteFiles:%d", v), debugLevel)
	}
	if v, ok := envString("CAPTUREPATH"); ok {
		c.CapturePath = v
		logEnv("CAPTUREPATH", fmt.Sprintf("c.CapturePath:%s", v), debugLevel)
	}
}

// envOverrideOwnListenerSockets carries REPORT_OWN_LISTENER_SOCKETS into
// the config, split out of envOverrideMarshalAndDest (which sits at the
// funlen ceiling). The flag's default false IS the #342 filter, so this
// env var exists to opt back in — the same job -reportOwnListenerSockets
// does.
func envOverrideOwnListenerSockets(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envBool("REPORT_OWN_LISTENER_SOCKETS"); ok {
		c.ReportOwnListenerSockets = v
		logEnv("REPORT_OWN_LISTENER_SOCKETS", fmt.Sprintf("c.ReportOwnListenerSockets:%v", v), debugLevel)
	}
}

func envOverrideMarshalAndDest(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envString("MARSHAL"); ok {
		c.MarshalTo = v
		logEnv("MARSHAL", fmt.Sprintf("c.Marshal:%s", v), debugLevel)
	}
	if v, ok := envUint32("ENVELOPE_FLUSH_BYTES"); ok {
		c.EnvelopeFlushThresholdBytes = v
		logEnv("ENVELOPE_FLUSH_BYTES", fmt.Sprintf("c.EnvelopeFlushThresholdBytes:%d", v), debugLevel)
	}
	if v, ok := envUint32("ENVELOPE_FLUSH_ROWS"); ok {
		c.EnvelopeFlushThresholdRows = v
		logEnv("ENVELOPE_FLUSH_ROWS", fmt.Sprintf("c.EnvelopeFlushThresholdRows:%d", v), debugLevel)
	}
	if v, ok := envString("KAFKA_COMPRESSION"); ok {
		c.KafkaCompression = v
		logEnv("KAFKA_COMPRESSION", fmt.Sprintf("c.KafkaCompression:%s", v), debugLevel)
	}
	if v, ok := envString("S3_ENDPOINT"); ok {
		c.S3Endpoint = v
		logEnv("S3_ENDPOINT", fmt.Sprintf("c.S3Endpoint:%s", v), debugLevel)
	}
	if v, ok := envString("S3_BUCKET"); ok {
		c.S3Bucket = v
		logEnv("S3_BUCKET", fmt.Sprintf("c.S3Bucket:%s", v), debugLevel)
	}
	if v, ok := envString("S3_PREFIX"); ok {
		c.S3Prefix = v
		logEnv("S3_PREFIX", fmt.Sprintf("c.S3Prefix:%s", v), debugLevel)
	}
	if v, ok := envString("S3_ACCESS_KEY"); ok {
		c.S3AccessKey = v
		// Intentionally NOT logging the access key value — only that
		// the env var was set. Same for S3_SECRET_KEY below.
		logEnv("S3_ACCESS_KEY", "set", debugLevel)
	}
	if v, ok := envString("S3_SECRET_KEY"); ok {
		c.S3SecretKey = v
		logEnv("S3_SECRET_KEY", "set", debugLevel)
	}
	if v, ok := envString("S3_REGION"); ok {
		c.S3Region = v
		logEnv("S3_REGION", fmt.Sprintf("c.S3Region:%s", v), debugLevel)
	}
	if v, ok := envBool("S3_SKIP_BUCKET_PROBE"); ok {
		c.S3SkipBucketProbe = v
		logEnv("S3_SKIP_BUCKET_PROBE", fmt.Sprintf("c.S3SkipBucketProbe:%t", v), debugLevel)
	}
	if v, ok := envBool("S3_ALLOW_INSECURE"); ok {
		c.S3AllowInsecure = v
		logEnv("S3_ALLOW_INSECURE", fmt.Sprintf("c.S3AllowInsecure:%t", v), debugLevel)
	}
	if v, ok := envString("S3_CA_FILE"); ok {
		c.S3CaFile = v
		logEnv("S3_CA_FILE", fmt.Sprintf("c.S3CaFile:%s", v), debugLevel)
	}
	if v, ok := envUint32("S3_PARQUET_FLUSH_BYTES"); ok {
		c.S3ParquetFlushThresholdBytes = v
		logEnv("S3_PARQUET_FLUSH_BYTES", fmt.Sprintf("c.S3ParquetFlushThresholdBytes:%d", v), debugLevel)
	}
	if d, ok := envDuration("S3_FLUSH_INTERVAL"); ok {
		c.S3FlushInterval = durationpb.New(d)
		logEnv("S3_FLUSH_INTERVAL", fmt.Sprintf("c.S3FlushInterval:%s", c.S3FlushInterval.String()), debugLevel)
	}
	if v, ok := envUint32("S3_FLUSH_JITTER_PCT"); ok {
		c.S3FlushJitterPct = v
		logEnv("S3_FLUSH_JITTER_PCT", fmt.Sprintf("c.S3FlushJitterPct:%d", v), debugLevel)
	}
	if v, ok := envUint32("S3_FLUSH_THRESHOLD_JITTER_PCT"); ok {
		c.S3FlushThresholdJitterPct = v
		logEnv("S3_FLUSH_THRESHOLD_JITTER_PCT", fmt.Sprintf("c.S3FlushThresholdJitterPct:%d", v), debugLevel)
	}
	if v, ok := envUint32("S3_UPLOAD_MAX_ATTEMPTS"); ok {
		c.S3UploadMaxAttempts = v
		logEnv("S3_UPLOAD_MAX_ATTEMPTS", fmt.Sprintf("c.S3UploadMaxAttempts:%d", v), debugLevel)
	}
	if d, ok := envDuration("S3_UPLOAD_BACKOFF_CAP"); ok {
		c.S3UploadBackoffCap = durationpb.New(d)
		logEnv("S3_UPLOAD_BACKOFF_CAP", fmt.Sprintf("c.S3UploadBackoffCap:%s", c.S3UploadBackoffCap.String()), debugLevel)
	}
	if d, ok := envDuration("RECONCILE_FREQUENCY"); ok {
		c.ReconcileFrequency = durationpb.New(d)
		logEnv("RECONCILE_FREQUENCY", fmt.Sprintf("c.ReconcileFrequency:%s", c.ReconcileFrequency.String()), debugLevel)
	}
	if v, ok := envBool("RECONCILE_BEFORE_POLL"); ok {
		c.ReconcileBeforePoll = v
		logEnv("RECONCILE_BEFORE_POLL", fmt.Sprintf("c.ReconcileBeforePoll:%v", v), debugLevel)
	}
	envOverrideOwnListenerSockets(c, debugLevel)
	if v, ok := envString("DEST"); ok {
		c.Dest = v
		logEnv("DEST", fmt.Sprintf("c.Dest:%s", v), debugLevel)
	}
	if v, ok := envUint32("DEST_WRITE_FILES"); ok {
		c.DestWriteFiles = v
		logEnv("DEST_WRITE_FILES", fmt.Sprintf("c.DestWriteFiles:%d", v), debugLevel)
	}
}

func envOverrideKafka(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envString("TOPIC"); ok {
		c.Topic = v
		logEnv("TOPIC", fmt.Sprintf("c.Topic:%s", v), debugLevel)
	}
	if v, ok := envString("XTCP_PROTO_FILE"); ok {
		c.XtcpProtoFile = v
		logEnv("XTCP_PROTO_FILE", fmt.Sprintf("c.XtcpProtoFile:%s", v), debugLevel)
	}
	if v, ok := envString("KAFKA_SCHEMA_URL"); ok {
		c.KafkaSchemaUrl = v
		logEnv("KAFKA_SCHEMA_URL", fmt.Sprintf("c.KafkaSchemaUrl:%s", v), debugLevel)
	}
	if d, ok := envDuration("KAFKA_PRODUCE_TIMEOUT"); ok {
		c.KafkaProduceTimeout = durationpb.New(d)
		logEnv("KAFKA_PRODUCE_TIMEOUT", fmt.Sprintf("c.KafkaProduceTimeout:%s", c.KafkaProduceTimeout.AsDuration()), debugLevel)
	}
}

// envOverrideLabeling applies the five env vars that stamp WHO and WHERE on
// every record: LABEL, TAG, LOCATION, XTCP_HOSTNAME and CONTAINER_ID_RESOLVE.
//
// It used to apply twenty-four, of which its name covered five. The other
// nineteen were the sixteen ENRICH_*/UPLINK_*/IPMETA_*/ASN_*/LLDP*/NSID vars,
// now in envOverrideEnrichment, and three that were simply misfiled -
// IPV4_TTL, IPV6_HOP_LIMIT and GRPC_PORT, which configure xtcp2's own TCP
// listeners and are now in envOverrideListeners where the rest of that domain
// lives. The split was forced by funlen at 72 statements, but the seam it
// needed was already mis-drawn.
func envOverrideLabeling(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envString("LABEL"); ok {
		c.Label = v
		logEnv("LABEL", fmt.Sprintf("c.Label:%s", v), debugLevel)
	}
	if v, ok := envString("TAG"); ok {
		c.Tag = v
		logEnv("TAG", fmt.Sprintf("c.Tag:%s", v), debugLevel)
	}
	if v, ok := envString("LOCATION"); ok {
		c.Location = v
		logEnv("LOCATION", fmt.Sprintf("c.Location:%s", v), debugLevel)
	}
	if v, ok := envString("XTCP_HOSTNAME"); ok {
		c.Hostname = v
		logEnv("XTCP_HOSTNAME", fmt.Sprintf("c.Hostname:%s", v), debugLevel)
	}
	if v, ok := envBool("CONTAINER_ID_RESOLVE"); ok {
		c.ResolveContainerId = v
		logEnv("CONTAINER_ID_RESOLVE", fmt.Sprintf("c.ResolveContainerId:%t", v), debugLevel)
	}
}

// envOverrideEnrichment applies the sixteen best-effort metadata-enrichment env
// vars - exactly the set defineEnrichmentFlags registers, which is what makes
// the pairing checkable rather than asserted.
//
// Split out of envOverrideLabeling, whose name covered five of its twenty-four
// vars and whose 72 statements were over funlen's ceiling. Registered in
// environmentOverrideConfig immediately after envOverrideLabeling so the
// 5-then-16 relative order is preserved; the vars write disjoint fields, so the
// order is not load-bearing, but keeping it means the split cannot be the cause
// if something downstream turns out to care.
func envOverrideEnrichment(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envBool("ENRICH_CONTAINER"); ok {
		c.EnrichContainerEnable = v
		logEnv("ENRICH_CONTAINER", fmt.Sprintf("c.EnrichContainerEnable:%t", v), debugLevel)
	}
	if v, ok := envString("DOCKER_SOCKET"); ok {
		c.DockerSocketPath = v
		logEnv("DOCKER_SOCKET", fmt.Sprintf("c.DockerSocketPath:%s", v), debugLevel)
	}
	if v, ok := envBool("ENRICH_LLDP"); ok {
		c.EnrichLldpEnable = v
		logEnv("ENRICH_LLDP", fmt.Sprintf("c.EnrichLldpEnable:%t", v), debugLevel)
	}
	if v, ok := envString("LLDPD_SOCKET"); ok {
		c.LldpdSocketPath = v
		logEnv("LLDPD_SOCKET", fmt.Sprintf("c.LldpdSocketPath:%s", v), debugLevel)
	}
	if v, ok := envString("LLDPD_VERSION_HINT"); ok {
		c.LldpdVersionHint = v
		logEnv("LLDPD_VERSION_HINT", fmt.Sprintf("c.LldpdVersionHint:%s", v), debugLevel)
	}
	if v, ok := envBool("ENRICH_NIC"); ok {
		c.EnrichNicEnable = v
		logEnv("ENRICH_NIC", fmt.Sprintf("c.EnrichNicEnable:%t", v), debugLevel)
	}
	if v, ok := envBool("ENRICH_ASN"); ok {
		c.EnrichAsnEnable = v
		logEnv("ENRICH_ASN", fmt.Sprintf("c.EnrichAsnEnable:%t", v), debugLevel)
	}
	if v, ok := envString("ASN_DB_PATH"); ok {
		c.AsnDbPath = v
		logEnv("ASN_DB_PATH", fmt.Sprintf("c.AsnDbPath:%s", v), debugLevel)
	}
	if d, ok := envDuration("ASN_REFRESH_INTERVAL"); ok {
		c.AsnRefreshInterval = durationpb.New(d)
		logEnv("ASN_REFRESH_INTERVAL", fmt.Sprintf("c.AsnRefreshInterval:%s", c.AsnRefreshInterval.String()), debugLevel)
	}
	if v, ok := envString("IPMETA_BOOTSTRAP_PATH"); ok {
		c.IpmetaBootstrapPath = v
		logEnv("IPMETA_BOOTSTRAP_PATH", fmt.Sprintf("c.IpmetaBootstrapPath:%s", v), debugLevel)
	}
	if v, ok := envString("IPMETA_CACHE_PATH"); ok {
		c.IpmetaCachePath = v
		logEnv("IPMETA_CACHE_PATH", fmt.Sprintf("c.IpmetaCachePath:%s", v), debugLevel)
	}
	if v, ok := envBool("ENRICH_LOCALITY"); ok {
		c.EnrichLocalityEnable = v
		logEnv("ENRICH_LOCALITY", fmt.Sprintf("c.EnrichLocalityEnable:%t", v), debugLevel)
	}
	if d, ok := envDuration("LOCALITY_REFRESH_INTERVAL"); ok {
		c.LocalityRefreshInterval = durationpb.New(d)
		logEnv("LOCALITY_REFRESH_INTERVAL", fmt.Sprintf("c.LocalityRefreshInterval:%s", c.LocalityRefreshInterval.String()), debugLevel)
	}
	if v, ok := envBool("LOCALITY_EVENTS"); ok {
		c.LocalityEventsEnable = v
		logEnv("LOCALITY_EVENTS", fmt.Sprintf("c.LocalityEventsEnable:%t", v), debugLevel)
	}
	if v, ok := envBool("EVENTS_ENABLE"); ok {
		c.EventsEnable = v
		logEnv("EVENTS_ENABLE", fmt.Sprintf("c.EventsEnable:%t", v), debugLevel)
	}
	if v, ok := envString("EVENTS_DEST"); ok && strings.TrimSpace(v) != "" {
		c.EventsDest = v
		logEnv("EVENTS_DEST", fmt.Sprintf("c.EventsDest:%s", c.EventsDest), debugLevel)
	}
	if v, ok := envDuration("EVENTS_FLUSH_INTERVAL"); ok {
		c.EventsFlushIntervalMs = uint32(v.Milliseconds())
		logEnv("EVENTS_FLUSH_INTERVAL", fmt.Sprintf("c.EventsFlushIntervalMs:%d", c.EventsFlushIntervalMs), debugLevel)
	}
	if v, ok := envUint32("EVENTS_FLUSH_THRESHOLD_ROWS"); ok {
		c.EventsFlushThresholdRows = v
		logEnv("EVENTS_FLUSH_THRESHOLD_ROWS", fmt.Sprintf("c.EventsFlushThresholdRows:%d", c.EventsFlushThresholdRows), debugLevel)
	}
	if v, ok := envUint32("EVENTS_FLUSH_THRESHOLD_BYTES"); ok {
		c.EventsFlushThresholdBytes = v
		logEnv("EVENTS_FLUSH_THRESHOLD_BYTES", fmt.Sprintf("c.EventsFlushThresholdBytes:%d", c.EventsFlushThresholdBytes), debugLevel)
	}
	if v, ok := envUint32("UPLINK_COUNT"); ok {
		c.UplinkCount = v
		logEnv("UPLINK_COUNT", fmt.Sprintf("c.UplinkCount:%d", v), debugLevel)
	}
	if v, ok := envString("UPLINK_INTERFACES"); ok {
		c.UplinkInterfaces = splitCSV(v)
		logEnv("UPLINK_INTERFACES", fmt.Sprintf("c.UplinkInterfaces:%v", c.UplinkInterfaces), debugLevel)
	}
	if v, ok := envBool("POPULATE_NSID"); ok {
		c.PopulateNsid = v
		logEnv("POPULATE_NSID", fmt.Sprintf("c.PopulateNsid:%t", v), debugLevel)
	}
}

func envOverrideListeners(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envString("GRPC_LISTEN_NETWORK"); ok {
		ep := ensureGrpcListener(c)
		n, err := listener.ParseNetwork(v)
		if err == nil {
			ep.Network = n
			logEnv("GRPC_LISTEN_NETWORK", fmt.Sprintf("c.GrpcListener.Network:%s", n.String()), debugLevel)
		}
	}
	if v, ok := envString("GRPC_LISTEN_ADDRESS"); ok {
		ep := ensureGrpcListener(c)
		ep.Address = v
		logEnv("GRPC_LISTEN_ADDRESS", fmt.Sprintf("c.GrpcListener.Address:%s", v), debugLevel)
	}
	if v, ok := envFileMode("GRPC_UNIX_SOCKET_MODE"); ok {
		ep := ensureGrpcListener(c)
		ep.UnixSocketMode = v
		logEnv("GRPC_UNIX_SOCKET_MODE", fmt.Sprintf("c.GrpcListener.UnixSocketMode:%#o", v), debugLevel)
	}
	if v, ok := envBool("GRPC_UNLINK_STALE_UNIX_SOCKET"); ok {
		ep := ensureGrpcListener(c)
		ep.UnlinkStaleUnixSocket = v
		logEnv("GRPC_UNLINK_STALE_UNIX_SOCKET", fmt.Sprintf("c.GrpcListener.UnlinkStaleUnixSocket:%t", v), debugLevel)
	}

	if v, ok := envString("PROM_LISTEN_NETWORK"); ok && strings.TrimSpace(v) != "" {
		ep := ensurePrometheusListener(c)
		n, err := listener.ParseNetwork(v)
		if err == nil {
			ep.Network = n
			logEnv("PROM_LISTEN_NETWORK", fmt.Sprintf("c.PrometheusListener.Network:%s", n.String()), debugLevel)
		}
	}
	if v, ok := envString("PROM_LISTEN"); ok && c.PrometheusListener != nil {
		c.PrometheusListener.Address = v
		logEnv("PROM_LISTEN", fmt.Sprintf("c.PrometheusListener.Address:%s", v), debugLevel)
	}
	if v, ok := envFileMode("PROM_UNIX_SOCKET_MODE"); ok {
		ep := ensurePrometheusListener(c)
		ep.UnixSocketMode = v
		logEnv("PROM_UNIX_SOCKET_MODE", fmt.Sprintf("c.PrometheusListener.UnixSocketMode:%#o", v), debugLevel)
	}
	if v, ok := envBool("PROM_UNLINK_STALE_UNIX_SOCKET"); ok {
		ep := ensurePrometheusListener(c)
		ep.UnlinkStaleUnixSocket = v
		logEnv("PROM_UNLINK_STALE_UNIX_SOCKET", fmt.Sprintf("c.PrometheusListener.UnlinkStaleUnixSocket:%t", v), debugLevel)
	}

	// IPV4_TTL, IPV6_HOP_LIMIT and GRPC_PORT, moved here from
	// envOverrideLabeling, which had no claim on them: the first two set the
	// outgoing TTL/hop limit for xtcp2's OWN TCP listeners (Prometheus +
	// gRPC), per their flag usage, and the third is the gRPC port.
	//
	// They are the only writes in this function that go to a top-level scalar
	// rather than through ensureGrpcListener/ensurePrometheusListener, so none
	// of them needs an endpoint to exist first. c.GrpcPort is read only by
	// pkg/xtcp/grpc_server.go, as the TCP fallback when GrpcListener carries no
	// address, and that is long after every override has run - which is why
	// moving GRPC_PORT from before the GRPC_LISTEN_* vars to after them is
	// behavior-preserving rather than merely untested.
	if v, ok := envUint32("IPV4_TTL"); ok {
		c.Ipv4Ttl = v
		logEnv("IPV4_TTL", fmt.Sprintf("c.Ipv4Ttl:%d", v), debugLevel)
	}
	if v, ok := envUint32("IPV6_HOP_LIMIT"); ok {
		c.Ipv6HopLimit = v
		logEnv("IPV6_HOP_LIMIT", fmt.Sprintf("c.Ipv6HopLimit:%d", v), debugLevel)
	}
	if v, ok := envUint32("GRPC_PORT"); ok {
		c.GrpcPort = v
		logEnv("GRPC_PORT", fmt.Sprintf("c.GrpcPort:%d", v), debugLevel)
	}
}

func ensureGrpcListener(c *xtcp_config.XtcpConfig) *xtcp_config.ListenerEndpoint {
	if c.GrpcListener == nil {
		c.GrpcListener = &xtcp_config.ListenerEndpoint{UnlinkStaleUnixSocket: unlinkStaleSocketCst}
	}
	return c.GrpcListener
}

func ensurePrometheusListener(c *xtcp_config.XtcpConfig) *xtcp_config.ListenerEndpoint {
	if c.PrometheusListener == nil {
		c.PrometheusListener = &xtcp_config.ListenerEndpoint{UnlinkStaleUnixSocket: unlinkStaleSocketCst}
	}
	return c.PrometheusListener
}

func printConfig(c *xtcp_config.XtcpConfig, comment string) {
	fmt.Println(comment)
	fmt.Println("c.NlTimeoutMilliseconds:", c.NlTimeoutMilliseconds)
	fmt.Println("c.PollFrequency:", c.PollFrequency.AsDuration())
	fmt.Println("c.PollTimeout:", c.PollTimeout.AsDuration())
	fmt.Println("c.MaxLoops:", c.MaxLoops)
	fmt.Println("c.Netlinkers:", c.Netlinkers)
	fmt.Println("c.NlmsgSeq:", c.NlmsgSeq)
	fmt.Println("c.PacketSize:", c.PacketSize)
	fmt.Println("c.PacketSizeMply:", c.PacketSizeMply)
	fmt.Println("c.WriteFiles:", c.WriteFiles)
	fmt.Println("c.CapturePath:", c.CapturePath)
	fmt.Println("c.Modulus:", c.Modulus)
	fmt.Println("c.MarshalTo:", c.MarshalTo)
	fmt.Println("c.EnvelopeFlushThresholdBytes:", c.EnvelopeFlushThresholdBytes)
	fmt.Println("c.EnvelopeFlushThresholdRows:", c.EnvelopeFlushThresholdRows)
	fmt.Println("c.KafkaCompression:", c.KafkaCompression)
	fmt.Println("c.S3Endpoint:", c.S3Endpoint)
	fmt.Println("c.S3Bucket:", c.S3Bucket)
	fmt.Println("c.S3Prefix:", c.S3Prefix)
	// c.S3AccessKey / c.S3SecretKey intentionally NOT printed.
	fmt.Println("c.S3Region:", c.S3Region)
	fmt.Println("c.S3ParquetFlushThresholdBytes:", c.S3ParquetFlushThresholdBytes)
	fmt.Println("c.PollJitterPct:", c.PollJitterPct)
	fmt.Println("c.S3FlushInterval:", c.S3FlushInterval.AsDuration())
	fmt.Println("c.S3FlushJitterPct:", c.S3FlushJitterPct)
	fmt.Println("c.S3FlushThresholdJitterPct:", c.S3FlushThresholdJitterPct)
	fmt.Println("c.S3UploadMaxAttempts:", c.S3UploadMaxAttempts)
	fmt.Println("c.S3UploadBackoffCap:", c.S3UploadBackoffCap.AsDuration())
	fmt.Println("c.ReconcileFrequency:", c.ReconcileFrequency.AsDuration())
	fmt.Println("c.ReconcileBeforePoll:", c.ReconcileBeforePoll)
	printConfigCaps(c)
	fmt.Println("c.Dest:", c.Dest)
	fmt.Println("c.DestWriteFiles:", c.DestWriteFiles)
	fmt.Println("c.Topic:", c.Topic)
	fmt.Println("c.XtcpProtoFile:", c.XtcpProtoFile)
	fmt.Println("c.KafkaSchemaUrl:", c.KafkaSchemaUrl)
	fmt.Println("c.KafkaProduceTimeout:", c.KafkaProduceTimeout.AsDuration())
	fmt.Println("c.DebugLevel:", c.DebugLevel)
	fmt.Println("c.Ipv4Ttl:", c.Ipv4Ttl)
	fmt.Println("c.Ipv6HopLimit:", c.Ipv6HopLimit)
	printListenerAuthConfig(c)
	fmt.Println("c.Label:", c.Label)
	fmt.Println("c.Tag:", c.Tag)
	fmt.Println("c.Location:", c.Location)
	fmt.Println("c.Hostname:", c.Hostname)
	fmt.Println("c.DaemonVersion:", c.DaemonVersion)
	fmt.Println("c.ResolveContainerId:", c.ResolveContainerId)
	fmt.Println("c.EnrichContainerEnable:", c.EnrichContainerEnable)
	fmt.Println("c.DockerSocketPath:", c.DockerSocketPath)
	fmt.Println("c.EnrichLldpEnable:", c.EnrichLldpEnable)
	fmt.Println("c.LldpdSocketPath:", c.LldpdSocketPath)
	fmt.Println("c.LldpdVersionHint:", c.LldpdVersionHint)
	fmt.Println("c.EnrichNicEnable:", c.EnrichNicEnable)
	fmt.Println("c.UplinkCount:", c.UplinkCount)
	fmt.Println("c.UplinkInterfaces:", c.UplinkInterfaces)
	fmt.Println("c.PopulateNsid:", c.PopulateNsid)
	fmt.Println("c.EnrichAsnEnable:", c.EnrichAsnEnable)
	fmt.Println("c.AsnDbPath:", c.AsnDbPath)
	fmt.Println("c.AsnRefreshInterval:", c.AsnRefreshInterval)
	fmt.Println("c.EnrichLocalityEnable:", c.EnrichLocalityEnable)
	fmt.Println("compiledInEnrichers:", xtcp.CompiledInEnrichers())
	fmt.Println("c.LocalityRefreshInterval:", c.LocalityRefreshInterval)
	fmt.Println("c.LocalityEventsEnable:", c.LocalityEventsEnable)
	printLinkMonitorConfig(c)
	fmt.Println("c.GrpcPort:", c.GrpcPort)
	if c.GrpcListener == nil {
		fmt.Println("c.GrpcListener: unset")
	} else {
		fmt.Printf("c.GrpcListener: network=%s address=%s mode=%#o unlinkStale=%t\n", c.GrpcListener.GetNetwork(), c.GrpcListener.GetAddress(), c.GrpcListener.GetUnixSocketMode(), c.GrpcListener.GetUnlinkStaleUnixSocket())
	}
	if c.PrometheusListener == nil {
		fmt.Println("c.PrometheusListener: unset")
	} else {
		fmt.Printf("c.PrometheusListener: network=%s address=%s mode=%#o unlinkStale=%t\n", c.PrometheusListener.GetNetwork(), c.PrometheusListener.GetAddress(), c.PrometheusListener.GetUnixSocketMode(), c.PrometheusListener.GetUnlinkStaleUnixSocket())
	}
	fmt.Println("c.EnabledDeserializers:", c.EnabledDeserializers)
}

// printListenerAuthConfig prints whether each credential is set, never its value.
func printListenerAuthConfig(c *xtcp_config.XtcpConfig) {
	if c.ListenerAuth == nil {
		fmt.Println("c.ListenerAuth.Mode: disabled")
		fmt.Println("c.ListenerAuth.RawToken: set: false")
		fmt.Println("c.ListenerAuth.HmacSharedKey: set: false")
	} else {
		fmt.Println("c.ListenerAuth.Mode:", listenerauth.ModeString(c.ListenerAuth.GetMode()))
		fmt.Println("c.ListenerAuth.RawToken: set:", c.ListenerAuth.GetRawToken() != "")
		fmt.Println("c.ListenerAuth.HmacSharedKey: set:", c.ListenerAuth.GetHmacSharedKey() != "")
		fmt.Println("c.ListenerAuth.SignedTokenSkewMinutes:", c.ListenerAuth.GetSignedTokenSkewMinutes())
	}
}

func getDeserializers(str string) *xtcp_config.EnabledDeserializers {

	key := "DESERIALIZERS"
	if value, exists := os.LookupEnv(key); exists {
		str = value
		if debugLevel > 10 {
			log.Printf("key:%s, str:%s", key, str)
		}
	}

	des := &xtcp_config.EnabledDeserializers{
		Enabled: make(map[string]bool),
	}

	if str == "default" {
		for _, item := range xtcp.GetDefaultDeserializers() {
			des.Enabled[item] = true
		}
		return des
	}

	if str == "all" {
		for _, item := range xtcp.GetAllDeserializers() {
			des.Enabled[item] = true
		}
		return des
	}

	if str == "" {
		return des
	}

	s := strings.Split(str, ",")
	for _, item := range s {
		des.Enabled[item] = true
	}

	return des
}

// checkNoPositional rejects arguments left after flag parsing. xtcp2 takes
// none, and Go's flag package stops at the first one, so every flag after it
// is silently dropped too. The usual cause is an empty value lost to unquoted
// joining: `-ipmetaBootstrapPath "" -ipmetaCachePath /x` run as
// `-ipmetaBootstrapPath -ipmetaCachePath /x` sets the bootstrap path to
// "-ipmetaCachePath" and leaves "/x" behind.
func checkNoPositional(args []string) error {
	if len(args) == 0 {
		return nil
	}
	return fmt.Errorf("unexpected argument %q: flags take -name value, and an empty value must be quoted (-name \"\" or -name=)", args[0])
}

// envOverrideTCPQueue applies TCP_WRITE_TIMEOUT, TCP_QUEUE_DEPTH and
// TCP_MAX_BUFFERED_BYTES, the tcp destination's delivery bounds.
func envOverrideTCPQueue(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envDuration("TCP_WRITE_TIMEOUT"); ok {
		c.TcpWriteTimeout = durationpb.New(v)
		logEnv("TCP_WRITE_TIMEOUT", fmt.Sprintf("c.TcpWriteTimeout:%s", v), debugLevel)
	}
	if v, ok := envUint32("TCP_QUEUE_DEPTH"); ok {
		c.TcpQueueDepth = v
		logEnv("TCP_QUEUE_DEPTH", fmt.Sprintf("c.TcpQueueDepth:%d", v), debugLevel)
	}
	if v, ok := envUint64("TCP_MAX_BUFFERED_BYTES"); ok {
		c.TcpMaxBufferedBytes = v
		logEnv("TCP_MAX_BUFFERED_BYTES", fmt.Sprintf("c.TcpMaxBufferedBytes:%d", v), debugLevel)
	}
}

// envOverrideS3Queue applies S3_QUEUE_DEPTH, S3_MAX_BUFFERED_BYTES,
// S3_SPILL_DIR and S3_SPILL_MAX_BYTES, the s3parquet upload queue's bounds
// and its spill directory.
func envOverrideS3Queue(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envUint32("S3_QUEUE_DEPTH"); ok {
		c.S3QueueDepth = v
		logEnv("S3_QUEUE_DEPTH", fmt.Sprintf("c.S3QueueDepth:%d", v), debugLevel)
	}
	if v, ok := envUint64("S3_MAX_BUFFERED_BYTES"); ok {
		c.S3MaxBufferedBytes = v
		logEnv("S3_MAX_BUFFERED_BYTES", fmt.Sprintf("c.S3MaxBufferedBytes:%d", v), debugLevel)
	}
	if v, ok := envString("S3_SPILL_DIR"); ok {
		c.S3SpillDir = v
		logEnv("S3_SPILL_DIR", "c.S3SpillDir:"+v, debugLevel)
	}
	if v, ok := envUint64("S3_SPILL_MAX_BYTES"); ok {
		c.S3SpillMaxBytes = v
		logEnv("S3_SPILL_MAX_BYTES", fmt.Sprintf("c.S3SpillMaxBytes:%d", v), debugLevel)
	}
}

// envOverrideCaps applies MAX_DUMP_BYTES, MAX_RECORDS_PER_NETNS and
// MAX_NETNS; see defineCapFlags.
func envOverrideCaps(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envUint64("MAX_DUMP_BYTES"); ok {
		c.MaxDumpBytes = v
		logEnv("MAX_DUMP_BYTES", fmt.Sprintf("c.MaxDumpBytes:%d", v), debugLevel)
	}
	if v, ok := envUint64("MAX_RECORDS_PER_NETNS"); ok {
		c.MaxRecordsPerNetns = v
		logEnv("MAX_RECORDS_PER_NETNS", fmt.Sprintf("c.MaxRecordsPerNetns:%d", v), debugLevel)
	}
	if v, ok := envUint32("MAX_NETNS"); ok {
		c.MaxNetns = v
		logEnv("MAX_NETNS", fmt.Sprintf("c.MaxNetns:%d", v), debugLevel)
	}
	if v, ok := envUint64("MAX_RECORDS_PER_POLL"); ok {
		c.MaxRecordsPerPoll = v
		logEnv("MAX_RECORDS_PER_POLL", fmt.Sprintf("c.MaxRecordsPerPoll:%d", v), debugLevel)
	}
	envOverrideReconcileLimits(c, debugLevel)
}

// envOverrideReconcileLimits applies the sockstat io_uring knobs and the
// reconcile limits; split from envOverrideCaps for funlen.
func envOverrideReconcileLimits(c *xtcp_config.XtcpConfig, debugLevel uint) {
	if v, ok := envUint32("IO_URING_SOCKSTAT_BATCH_SIZE"); ok {
		c.IoUringSockstatBatchSize = v
		logEnv("IO_URING_SOCKSTAT_BATCH_SIZE", fmt.Sprintf("c.IoUringSockstatBatchSize:%d", v), debugLevel)
	}
	if v, ok := envUint32("IO_URING_SOCKSTAT_WORKERS"); ok {
		c.IoUringSockstatWorkers = v
		logEnv("IO_URING_SOCKSTAT_WORKERS", fmt.Sprintf("c.IoUringSockstatWorkers:%d", v), debugLevel)
	}
	if d, ok := envDuration("RECONCILE_TIMEOUT"); ok {
		c.ReconcileTimeout = durationpb.New(d)
		logEnv("RECONCILE_TIMEOUT", fmt.Sprintf("c.ReconcileTimeout:%s", d), debugLevel)
	}
	if v, ok := envUint32("MAX_NETNS_PER_OWNER"); ok {
		c.MaxNetnsPerOwner = v
		logEnv("MAX_NETNS_PER_OWNER", fmt.Sprintf("c.MaxNetnsPerOwner:%d", v), debugLevel)
	}
	if v, ok := envUint32("MAX_NETNS_ADDS_PER_RECONCILE"); ok {
		c.MaxNetnsAddsPerReconcile = v
		logEnv("MAX_NETNS_ADDS_PER_RECONCILE", fmt.Sprintf("c.MaxNetnsAddsPerReconcile:%d", v), debugLevel)
	}
	if v, ok := envString("NS_DISCOVERY"); ok && strings.TrimSpace(v) != "" {
		c.NsDiscovery = strings.TrimSpace(v)
		logEnv("NS_DISCOVERY", fmt.Sprintf("c.NsDiscovery:%s", c.NsDiscovery), debugLevel)
	}
}

// printConfigCaps prints the three tenant caps for printConfig.
func printConfigCaps(c *xtcp_config.XtcpConfig) {
	fmt.Println("c.MaxDumpBytes:", c.MaxDumpBytes)
	fmt.Println("c.MaxRecordsPerNetns:", c.MaxRecordsPerNetns)
	fmt.Println("c.MaxNetns:", c.MaxNetns)
	fmt.Println("c.MaxRecordsPerPoll:", c.MaxRecordsPerPoll)
	fmt.Println("c.IoUringSockstatBatchSize:", c.IoUringSockstatBatchSize)
	fmt.Println("c.IoUringSockstatWorkers:", c.IoUringSockstatWorkers)
	fmt.Println("c.ReconcileTimeout:", c.ReconcileTimeout.AsDuration())
	fmt.Println("c.MaxNetnsPerOwner:", c.MaxNetnsPerOwner)
	fmt.Println("c.MaxNetnsAddsPerReconcile:", c.MaxNetnsAddsPerReconcile)
	fmt.Println("c.NsDiscovery:", c.NsDiscovery)
	fmt.Println("c.S3QueueDepth:", c.S3QueueDepth)
	fmt.Println("c.TcpWriteTimeout:", c.TcpWriteTimeout)
	fmt.Println("c.TcpQueueDepth:", c.TcpQueueDepth)
	fmt.Println("c.TcpMaxBufferedBytes:", c.TcpMaxBufferedBytes)
	fmt.Println("c.S3MaxBufferedBytes:", c.S3MaxBufferedBytes)
	fmt.Println("c.S3SpillDir:", c.S3SpillDir)
	fmt.Println("c.S3SpillMaxBytes:", c.S3SpillMaxBytes)
}
