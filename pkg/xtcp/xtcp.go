// Package xtcp is the long-running daemon that streams TCP socket state
// out of the kernel via netlink inet_diag, deserializes the responses, and
// fans them out to configurable destinations (unixgram, unix, udp, kafka,
// nats, nsq, valkey, null). The package owns the netlinker, deserializer,
// poller, namespace-watcher, marshaller, and destination registries; cmd
// binaries wire them together.
package xtcp

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	grpchealth "google.golang.org/grpc/health"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"github.com/randomizedcoder/xtcp2/pkg/cgroupid"
	"github.com/randomizedcoder/xtcp2/pkg/dockermeta"
	"github.com/randomizedcoder/xtcp2/pkg/linkmonitor"
	"github.com/randomizedcoder/xtcp2/pkg/linkmonitor/linkmonitorhttp"
	"github.com/randomizedcoder/xtcp2/pkg/misc"
	"github.com/randomizedcoder/xtcp2/pkg/nsdiscover"
	"github.com/randomizedcoder/xtcp2/pkg/xsync"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

const (
	linuxNetNSDirCst  = "/run/netns/"
	dockerNetNsDirCst = "/run/docker/netns/"

	quantileError    = 0.05
	summaryVecMaxAge = 5 * time.Minute
)

type XTCP struct {
	treatmentStamp func(*xtcp_flat_record.XtcpFlatRecord)
	ctx            context.Context
	cancel         context.CancelFunc

	config *xtcp_config.XtcpConfig

	// ns[netNSitem]
	// nsMap is keyed by nsfs inode (uint64) → netNSitem; fdToNsMap maps a
	// socket fd → its owning inode. netNsDirs are the bind-mount dirs the
	// nsResolver consults for best-effort names (no longer scanned for discovery).
	netNsDirs   *sync.Map
	nsMap       *sync.Map
	fdToNsMap   *sync.Map
	storeCount  atomic.Uint64
	deleteCount atomic.Uint64
	generation  atomic.Uint64

	// Method B (/proc-scan) namespace discovery. nsScanner enumerates the live
	// namespaces (by inode + representative pid); nsResolver names them.
	// selfNsInode is xtcp's own netns inode — openDefaultNetLinkSocket already
	// holds a socket for it, so discovery keys the default socket by this inode
	// and reconcile dedups it rather than opening a second one.
	nsScanner   *nsdiscover.Scanner
	nsResolver  *nsdiscover.Resolver
	selfNsInode uint64

	// Method C (listns) namespace discovery, used when the kernel has it and
	// xtcp2 does not stay inside the namespaces (see selectNsDiscovery).
	// nsLister is set once, by the reconcile owner, before any namespace is
	// added; nsListnsActive is read by the per-namespace goroutines.
	// nsMethodDecided and nsMethodReason belong to the reconcile owner.
	nsLister        *nsdiscover.Lister
	nsListnsActive  atomic.Bool
	nsMethodDecided bool
	nsMethodReason  string

	// reconcileMu serializes reconcile(). Two goroutines call it now — the
	// background mapReconciler ticker and the Poller's pre-poll reconcile — and
	// nsScanner reuses buffers + a persistent /proc fd (lseek+getdents), so it is
	// NOT safe for concurrent use. The mutex guarantees single-threaded scanner
	// access as well as a coherent nsMap diff.
	reconcileMu sync.Mutex

	// nsWaiting queues the live namespaces -maxNetns keeps out: inode →
	// the reconcile sequence that first saw it waiting. Admission is in
	// that order, so a namespace cannot jump the queue. Owned by reconcile
	// (under reconcileMu); empty unless the cap is reached.
	nsWaiting    map[uint64]uint64
	nsWaitingSeq uint64

	packetBufferPool xsync.Pool[*[]byte]
	xtcpEnvelopePool xsync.Pool[*xtcp_flat_record.Envelope]
	xtcpRecordPool   xsync.Pool[*xtcp_flat_record.XtcpFlatRecord]
	nlhPool          xsync.Pool[*xtcpnl.NlMsgHdr]
	rtaPool          xsync.Pool[*xtcpnl.RTAttr]
	destBytesPool    xsync.Pool[*[]byte]

	currentEnvelope       *xtcp_flat_record.Envelope
	currentEnvelopeBytes  int // running proto.Size(currentEnvelope); see envelopeRowBytes
	pollStartTime         time.Time
	envelopeMu            sync.Mutex
	changePollFrequencyCh chan time.Duration
	pollRequestCh         chan struct{}
	// pollBurstCh carries an operator-requested burst (N polls spaced
	// interval apart) from the gRPC ConfigService to pollBurstRunner. Size 1
	// + a single consumer means one burst runs at a time; a second request
	// while one is in flight is rejected by the RPC (ResourceExhausted).
	pollBurstCh chan pollBurst
	// setS3FlushCh carries a runtime s3parquet upload-timing change from the
	// gRPC ConfigService to the s3parquet worker's select. Non-s3 builds
	// still allocate it (the field is untyped by any destination); nothing
	// consumes it there, so the RPC's non-blocking send simply drops.
	setS3FlushCh chan s3FlushControl

	nlRequest *[]byte
	// nlRequest6 is the AF_INET6 dump request; nil dumps AF_INET only.
	nlRequest6 *[]byte
	// nextDump holds, per socket, the dump to send when the running one's
	// NLMSG_DONE arrives: a poll dumps AF_INET, then AF_INET6, one at a
	// time, because a send while a dump runs gets EBUSY. Poller goroutine
	// only.
	nextDump map[int]queuedDump

	netlinkerDoneCh chan netlinkerDone
	pollTime        sync.Map

	pollTimeoutTimer *time.Timer

	hostname string

	// kernelVersion is uname's release on this host, read once by
	// initKernelVersion ("" when uname failed). It and platformName are stamped
	// on every record as kernel_version and platform.
	kernelVersion string

	// cgroupResolver maps a socket's cgroup id -> owning container id/runtime.
	// nil unless config.ResolveContainerId is set. See pkg/cgroupid.
	cgroupResolver *cgroupid.Resolver

	// Best-effort metadata enrichers (all nil/zero unless enabled via config;
	// each degrades to leaving its columns empty). See enrich.go.
	//
	// dockerIndex maps a socket's netns inode -> owning container (per-namespace,
	// kept fresh by a background goroutine). uplinkStamp holds the uplinks'
	// NIC + LLDP columns, built at startup, replaced whole when a refresh
	// finds the uplinks changed, and copied into every record; uplinkSrc is
	// where they are read from (zero = the real sources). nsidByInode is the opt-in nsid snapshot, rebuilt
	// each discovery cycle and read lock-free on the stamping path.
	dockerIndex *dockermeta.Index
	uplinkStamp atomic.Pointer[uplinkStamp]
	uplinkSrc   uplinkSources
	nsidByInode atomic.Pointer[map[uint64]int32]

	// The two compile-time-gated enrichers. Both are interfaces, and both are
	// nil unless the matching `enrich_<feature>` build tag is set AND the
	// runtime toggle is on; the stamping path treats nil as "off". They are
	// interfaces for the same reason `dest` below is: the concrete types
	// (*ipasn.Index, the per-namespace *localnet.Snapshot map) would drag
	// parquet-go and bart into every flavor, including the stdlib-only `min`
	// build. See enrich_core.go for the registry and enrich_{asn,locality}.go
	// for the implementations.
	//
	// asn maps a destination IP -> {ASN, network owner} by longest-prefix match
	// over the ipfeed-collector artifact. locality owns the per-namespace
	// address/route snapshots that classify a destination as self /
	// connected-subnet / remote BEFORE the ASN lookup; it is refreshed on the
	// single-owner reconcile path and read lock-free on the stamping path.
	asn      asnLookuper
	locality localityEnricher

	// eventsExport is the -eventsEnable producer (docs/netlink/events-export.md,
	// Tier EXD): one rtnlmon listener per namespace feeding an envelope that
	// flushes on EXM's caps. nil (the default — events_enable unset) means no
	// listener is ever started; the struct is not an interface because it costs
	// nothing to carry (pure Go, no third-party dependency beyond the already-
	// core proto runtime) — the same reasoning as the container/nsid enrichers
	// in enrich_core.go, unlike asn/locality above.
	eventsExport *eventsExport

	RTATypeDeserializer    map[int]func(buf []byte, xtcpRecord *xtcp_flat_record.XtcpFlatRecord) (err error)
	RTATypeDeserializerStr map[int]string

	xtcpRecordZeroizer map[xtcp_flat_record.XtcpFlatRecord_CongestionAlgorithm]func(xtcpRecord *xtcp_flat_record.XtcpFlatRecord)

	Marshallers sync.Map
	Marshaller  func(r *xtcp_flat_record.XtcpFlatRecord) (buf *[]byte)

	EnvelopeMarshallers sync.Map
	EnvelopeMarshaller  func(e *xtcp_flat_record.Envelope) (buf *[]byte)

	// dest is the chosen Destination for this process. Built once at startup
	// in InitDests by looking up x.config.Dest's scheme in the package-level
	// destRegistry. Per-destination state (clients, conns, fds, pools) lives
	// inside the implementation behind this interface — no destination-typed
	// fields leak onto XTCP, which is what lets `-tags dest_kafka` etc. omit
	// entire library packages from the binary.
	//
	// The same rule now covers the enrichers (asn / locality above): any
	// gated feature's concrete types must stay behind an interface declared in
	// untagged code. A single field of a tagged package's type anywhere on
	// this struct re-links that package into every flavor and silently undoes
	// the whole build-tag scheme.
	dest Destination

	// Signals poller can start
	DestinationReady chan struct{}

	// Netlinker function dispatch — same pattern as Marshaller. Variants
	// registered in InitNetlinkers; one chosen at init based on config.IoUring.
	Netlinkers     sync.Map
	Netlinker      NetlinkerFunc
	NetlinkerReady chan struct{}

	// decodeHook, when non-nil, is called with each received packet just
	// before it is decoded. Tests use it to hold one decoder mid-dump; it
	// is always nil in production.
	decodeHook func(fd int, packet []byte)

	// fatalf is the function used by initialization paths to abort on startup
	// errors. Defaults to log.Fatalf; tests override it with t.Fatalf so they
	// can drive the init paths without taking down the process.
	fatalf func(format string, args ...any)

	// pollerSleep is the context-aware sleep the Poller uses for its jittered
	// startup delay. Defaults to misc.SleepCtx; tests swap it for a recorder
	// so the delay is asserted without a real wait. See poller.go.
	pollerSleep func(ctx context.Context, d time.Duration) bool

	// registry is the Prometheus registry InitPromethus and the gRPC
	// service constructors register metrics into. Defaults to
	// prometheus.DefaultRegisterer in NewXTCP / NewNsTestingXTCP so
	// production behavior is unchanged; tests pre-fill this field with a
	// fresh prometheus.NewRegistry() so repeated InitPromethus /
	// NewXtcp*Service calls within the same process don't panic from
	// duplicate metrics collector registration.
	registry prometheus.Registerer

	// linkMonitor is the embedded link monitor, nil unless
	// config.link_monitor.enable. See linkmonitor.go.
	linkMonitor *linkmonitor.Monitor
	// linkMonitorPaths is the detail path layout LinkMonitorHandler serves.
	linkMonitorPaths linkMonitorPaths
	// linkMonitorRefresh counts detail path refreshes; nil unless on demand.
	linkMonitorRefresh *linkmonitorhttp.RefreshMetrics
	// linkMonitorDown is set when the monitor failed while xtcp2 ran on.
	linkMonitorDown atomic.Bool

	flatRecordService *xtcpFlatRecordService
	// grpcListeners are the gRPC listeners to serve (SetGRPCListeners).
	grpcListeners []GRPCListener
	configService *xtcpConfigService
	grpcHealth    *grpchealth.Server

	// reconfigureFunc is the process-level "soft restart" hook. The gRPC
	// ConfigService.Set handler calls it with a validated new config; the cmd
	// layer (runDaemonDefault) wires it to record the config and trigger a
	// graceful shutdown that ends in a syscall.Exec into the new config. nil
	// when unset (embedded/test callers) — Set then returns Unavailable.
	reconfigureFunc func(*xtcp_config.XtcpConfig)

	pC *prometheus.CounterVec
	pH *prometheus.SummaryVec
	pG prometheus.Gauge
	// pGV is the labeled gauge family for point-in-time sizes that are not
	// the namespace-map count pG already carries (e.g. how many namespaces
	// hold a locality snapshot / sit in the retry backoff).
	pGV *prometheus.GaugeVec

	// pDumpDropped counts dumps cut short by a cap, by reason ("bytes",
	// "records"); pNetnsDropped counts namespaces reconcile left untracked
	// at -maxNetns. See caps.go. nil until InitPromethus.
	pDumpDropped  *prometheus.CounterVec
	pNetnsDropped *prometheus.CounterVec
	// pCoverageLag is the per-namespace coverage gauge (#371): seconds
	// since each tracked namespace last completed a netlink dump. Label
	// cardinality is bounded by the tracked population — coverage.go seeds
	// at nsAdd, marks on netlinker-done, refreshes on the poller loop, and
	// forgets at nsDelete. nil until InitPromethus.
	pCoverageLag *prometheus.GaugeVec
	// coverageMu guards coverageState (per-namespace-inode label + last
	// done), shared by the poller's done path and reconcile's teardowns.
	coverageMu    sync.Mutex
	coverageState map[uint64]coverageEntry
	// asnSourceMu guards asnTableSource so exactly one loadAsn/source series
	// is in force at a time — the initial candidate (bootstrap/current/
	// previous) and the live table that replaces it must not both read 1
	// (#341's observability half).
	asnSourceMu    sync.Mutex
	asnTableSource string
	// The socket-count gate and reconcile limits (pollgate.go,
	// ns_reconcile.go).
	pPollSockets         prometheus.Gauge
	pPollDegraded        *prometheus.CounterVec
	pReconcileIncomplete *prometheus.CounterVec
	gate                 *pollGate
	// nsOwners caches each waiting candidate's owner (inode → owner), so a
	// namespace kept out by a cap isn't re-read every reconcile. Pruned to
	// the current candidates each reconcile. Owned by reconcile. Kept down
	// here, with the other FP-5 additions: a field added above the pools
	// shifts the hot pool fields and cost 5-10% at 4-8 decoders.
	nsOwners map[uint64]string

	debugLevel uint32
}

// nsIdentity is what discovery yields for one network namespace: its nsfs inode
// (the stable identity and the nsMap key), a representative live pid to enter it
// by (via /proc/<pid>/ns/net), a best-effort human name (the record's netns
// label), and an optional bind-mount path.
//
// A namespace is discovered one of two ways (see discoverNamespaces): the /proc
// scan (Method B) yields a live pid and path=="" — entered via /proc/<pid>/ns/net;
// the bind-mount scan of /run/netns + /run/docker/netns yields path!="" and pid==0
// — entered by opening that path directly (setns on the fd), so no host PID is
// required. When both find the same inode the /proc-scan entry wins (pid set).
type nsIdentity struct {
	inode uint64
	pid   int
	name  string
	path  string
	// nsID is the namespace's listns id (0: not from a listns listing). When
	// set, the namespace is entered by handle (open_by_handle_at), which
	// cannot land in another namespace the way a reused pid can; pid is then
	// only the source of the owner and the name.
	nsID uint64
	// owner is pid's quota owner (nsdiscover.Resolver.Owner), resolved for
	// candidates only when -maxNetnsPerOwner is on.
	owner string
}

// network namespace item
// these are the items we track about each network name space.
//
// Keyed in nsMap by inode (the stable identity — a namespace has no bind-mount
// path under Method B). pid is the representative pid it was entered by; after
// the socket is open the pid is irrelevant (the netlinker holds the socket), so
// pid death is harmless. name is the best-effort label stamped on each record.
type netNSitem struct {
	inode    uint64
	pid      int
	name     *string
	ctx      context.Context
	cancel   context.CancelFunc
	wg       *sync.WaitGroup
	socketFD int
	// stat is this namespace's sockstat fd, opened in the namespace for the
	// socket-count gate (sockstat.go). nil: the gate is off, the open
	// failed, or the slot is still reserved.
	stat *statHandle
	// owner is the namespace's owner for -maxNetnsPerOwner (see
	// nsIdentity.owner).
	owner string
	// nsID is the namespace's listns id (0: unknown). A tracked inode whose
	// listed id differs is a new namespace that reused the inode.
	nsID uint64
}

// queuedDump is a dump request waiting for its socket's running dump to
// end, with the poll's sequence number to stamp on it.
type queuedDump struct {
	req *[]byte
	seq uint32
}

type netlinkerDone struct {
	fd int
	t  time.Time
}

// constructorRegistry is the prometheus.Registerer the NewXTCP /
// NewNsTestingXTCP constructors install on the returned XTCP before
// calling Init. Defaults to prometheus.DefaultRegisterer (production
// behavior). Tests swap this in for a fresh prometheus.NewRegistry()
// so the constructors are re-runnable in one process without panicking
// from duplicate metrics collector registration.
var constructorRegistry prometheus.Registerer = prometheus.DefaultRegisterer

// SetConstructorRegistry swaps the registry used by NewXTCP /
// NewNsTestingXTCP and returns the previous value. Intended for cross-
// package tests (cmd/ns, cmd/xtcp2) that want a fresh registry per
// test invocation. Restoring the previous value via the returned hook
// keeps successive tests' registrations isolated.
func SetConstructorRegistry(reg prometheus.Registerer) prometheus.Registerer {
	prev := constructorRegistry
	constructorRegistry = reg
	return prev
}

// SetNetNsCandidateDirs swaps the netns-directory list initSyncMaps
// probes for. Returns the previous list so tests can restore it.
// Cross-package tests (cmd/ns) prepend a tempdir so initSyncMaps
// doesn't fatalf on sandboxes lacking /run/netns + /run/docker/netns.
func SetNetNsCandidateDirs(dirs []string) []string {
	prev := netNsCandidateDirs
	netNsCandidateDirs = dirs
	return prev
}

// capabilityCheck is the startup capability gate, indirected through a
// package var (like constructorRegistry / netNsCandidateDirs) so tests
// can run NewXTCP / NewNsTestingXTCP → Init to completion on unprivileged
// sandboxes. The capability logic itself is exercised directly in
// init_capabilities_test.go; production keeps the hard fail-fast.
var capabilityCheck = (*XTCP).checkCapabilities

// SetCapabilityCheck swaps the capability-check seam and returns the
// previous value. Cross-package tests (cmd/ns) install a no-op and
// restore on cleanup so Init doesn't fatalf without CAP_SYS_ADMIN /
// CAP_NET_ADMIN.
func SetCapabilityCheck(f func(*XTCP) error) func(*XTCP) error {
	prev := capabilityCheck
	capabilityCheck = f
	return prev
}

func NewXTCP(ctx context.Context, cancel context.CancelFunc, config *xtcp_config.XtcpConfig) *XTCP {

	x := new(XTCP)

	x.ctx = ctx
	x.cancel = cancel

	x.config = config
	x.debugLevel = x.config.DebugLevel
	x.fatalf = log.Fatalf
	x.pollerSleep = misc.SleepCtx
	x.registry = constructorRegistry

	x.Init(ctx)

	return x
}

// OnReconfigure registers the process-level soft-restart hook, invoked by the
// gRPC ConfigService.Set handler with a validated new config. Must be called
// after NewXTCP and before RunWithPoller, so it is set before the gRPC config
// service is constructed in startGRPCServers. See cmd/xtcp2.
func (x *XTCP) OnReconfigure(f func(*xtcp_config.XtcpConfig)) {
	x.reconfigureFunc = f
}

func NewNsTestingXTCP(ctx context.Context, cancel context.CancelFunc, debugLevel uint32) *XTCP {

	x := new(XTCP)

	x.ctx = ctx
	x.cancel = cancel
	x.fatalf = log.Fatalf
	x.pollerSleep = misc.SleepCtx
	x.registry = constructorRegistry

	x.config = &xtcp_config.XtcpConfig{
		NlTimeoutMilliseconds: 5000,
		Dest:                  schemeNull,
		MarshalTo:             MarshallerProtobufList,
		Topic:                 "not-a-topic",
		EnabledDeserializers: &xtcp_config.EnabledDeserializers{
			Enabled: make(map[string]bool),
		},
	}
	x.debugLevel = debugLevel

	x.Init(ctx)

	return x
}

// RunWithPoller is the main run function for xTCP
// it starts everything required, including the netlink socket poller
func (x *XTCP) RunWithPoller(ctx context.Context, wg *sync.WaitGroup) {
	x.Run(ctx, wg, true)
}

// RunNoPoller is only for testing, do not run this for real
// This will only monitor the name spaces, and was used for
// testing the kernel/user-land correctly stay in sync, there's
// no leaks, etc.  See also /cmd/nsTest/nsTest.go
// Basically, it just doesn't start the poller
func (x *XTCP) RunNoPoller(ctx context.Context, wg *sync.WaitGroup) {
	x.Run(ctx, wg, false)
}

func (x *XTCP) Run(ctx context.Context, wg *sync.WaitGroup, runPoller bool) {

	// wg is the CALLER's WaitGroup — it tracks Run's own completion, so it is
	// Done'd exactly once, when Run returns. The worker goroutines below get a
	// SEPARATE inner WaitGroup that Run waits on itself. Sharing one WaitGroup
	// for both purposes deadlocks: Run's wait would also count the caller's
	// pending Add(1), which is only released by this defer AFTER the wait — so
	// on shutdown the counter can never reach zero and graceful shutdown (the
	// deferred destination flush + the reconfigure re-exec) never runs.
	defer wg.Done()

	var workers sync.WaitGroup

	x.pC.WithLabelValues("Run", "start", "counter").Inc()

	x.startGRPCServers(ctx)

	if x.linkMonitor != nil {
		workers.Add(1)
		go x.runLinkMonitor(ctx, &workers)
	}

	x.openDefaultNetLinkSocket(ctx)

	// Before the first reconcile: listns or the /proc scan.
	x.selectNsDiscovery()

	workers.Add(1)
	go x.nsMapCountReporter(ctx, &workers)

	// Namespace discovery is reconcile(): a /proc scan re-derives ground truth
	// (incl. anonymous namespaces) and converges nsMap — there is no inotify
	// watcher under Method B. Two goroutines drive it: the Poller runs a pre-poll
	// reconcile every cycle (so discovery tracks poll cadence), and this
	// background mapReconciler ticks slowly as a floor — and is the ONLY driver
	// when the poller is disabled (runPoller=false). reconcile is mutex-guarded,
	// so the two never race the shared nsScanner.
	workers.Add(1)
	go x.mapReconciler(ctx, &workers)

	if runPoller {
		workers.Add(1)
		go x.Poller(ctx, &workers)

		// pollBurstRunner drives operator-requested poll bursts (TriggerPollBurst
		// gRPC) by poking pollRequestCh, which only the poller drains — so it
		// only makes sense when the poller is running.
		workers.Add(1)
		go x.pollBurstRunner(ctx, &workers)
	}

	if x.debugLevel > 10 {
		log.Println("XTCP.Run() workers.Wait()")
	}
	workers.Wait()

	x.cancel()

	if x.debugLevel > 10 {
		log.Println("XTCP.Run() x.cancel()")
	}

	x.closeDestination()

	// The events export's terminal flush: the workers (each namespace's
	// listener among them) are down, so nothing appends after this. After
	// closeDestination, whose drains are the record path's own.
	x.closeEventsExport()

	// Release the persistent /proc scanner fd. Safe here: wg.Wait above means
	// both scanner users — the background mapReconciler and the Poller's pre-poll
	// reconcile — have already exited.
	if x.nsScanner != nil {
		if cerr := x.nsScanner.Close(); cerr != nil && x.debugLevel > 10 {
			log.Printf("XTCP.Run() nsScanner close: %v", cerr)
		}
	}

	// Stop the best-effort enrichers' background work (docker event/refresh
	// goroutine). Safe here: no deserialize goroutine reads x.dockerIndex after
	// workers.Wait above.
	x.closeEnrichers()

	if x.debugLevel > 10 {
		log.Println("XTCP.Run() complete")
	}
}

func (x *XTCP) checkDoneNonBlocking(ctx context.Context) (netlinkerDone bool) {
	select {
	case <-ctx.Done():
		netlinkerDone = true
	default:
		// non blocking...
	}
	return
}

func (x *XTCP) closeDestination() {
	if x.dest == nil {
		return
	}
	if err := x.dest.Close(); err != nil && x.debugLevel > 10 {
		log.Printf("closeDestination: %v", err)
	}
}
