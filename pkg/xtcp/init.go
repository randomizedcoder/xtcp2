package xtcp

import (
	"context"
	"log"
	"os"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/randomizedcoder/xtcp2/pkg/cgroupid"
	"github.com/randomizedcoder/xtcp2/pkg/nsdiscover"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

const (
	destinationReadyChSize    = 2
	changePollFrequencyChSize = 2
	pollRequestChSize         = 2
	// pollBurstChSize is 1: a single pollBurstRunner consumes it, so at most
	// one burst is queued/running — a concurrent TriggerPollBurst RPC is
	// rejected rather than queued behind the first.
	pollBurstChSize  = 1
	setS3FlushChSize = 2
)

func (x *XTCP) Init(ctx context.Context) {

	startTime := time.Now()

	if x.debugLevel > 10 {
		log.Println("Init starting")
	}

	if err := capabilityCheck(x); err != nil {
		// checkCapabilities returns a multi-line, actionable error when
		// a hard-required capability (CAP_NET_ADMIN / CAP_SYS_ADMIN) is
		// missing. Fatal at startup so the operator gets a clean exit
		// + diagnostic — far better than a daemon that limps for
		// 1-2 hours and then crashes with "thread exhaustion" because
		// it couldn't setns into discovered namespaces. Soft-required
		// caps (CAP_NET_RAW, CAP_SYS_RESOURCE) print a warning and the
		// daemon continues.
		x.fatalf("startup capability check: %v", err)
		return
	}

	x.announceCapture()

	// initChanenls first, so that signaling channels are ready
	x.initChannels()

	if x.debugLevel > 10 {
		log.Printf("InitMarshallers starting, after:%0.3f", time.Since(startTime).Seconds())
	}

	wg := new(sync.WaitGroup)

	wg.Add(1)
	go x.InitMarshallers(wg)
	wg.Add(1)
	go x.InitEnvelopeMarshallers(wg)
	wg.Add(1)
	go x.InitDests(ctx, wg)
	wg.Add(1)
	go x.InitNetlinkers(ctx, wg)

	wg.Wait()

	x.InputValidation()

	wg.Add(1)
	go x.InitPromethus(wg)

	wg.Add(1)
	go x.InitDeserializers(wg)
	wg.Add(1)
	go x.InitZeroizers(wg)

	wg.Add(1)
	go x.InitSyncPools(wg)
	x.initSyncMaps()

	// x.InitIOURing()

	// x.socketFD = xtcpnl.OpenNetlinkSocketWithTimeout(*x.config.NLTimeout)
	x.initNetlinkRequests()

	x.initHostname()
	x.initKernelVersion()
	x.initContainerResolver()

	// The -eventsEnable producer (docs/netlink/events-export.md, Tier EXD).
	// After InputValidation, so a bad -eventsDest fails on the validated
	// config; before the workers start, so every listener sees it.
	x.initEventsExport()

	wg.Wait()

	// After InitPromethus, like the enrichers below: it sets a gauge.
	x.checkNetnsPropagation()
	x.checkFDLimit()

	// initEnrichers runs AFTER the wait, not before it. Every enricher reports
	// its outcome through x.pC / x.pGV, which InitPromethus creates on one of
	// the goroutines above; called earlier it can bump a counter on a nil
	// *CounterVec. Reachable today with -enrichAsn and a missing artifact.
	x.initEnrichers(ctx)

	// Like the enrichers, after InitPromethus: the collector joins the same
	// registry.
	x.initLinkMonitor()

	if x.debugLevel > 10 {
		log.Printf("Init complete after:%0.3f", time.Since(startTime).Seconds())
	}
}

// initContainerResolver builds the cgroup-id -> container-id resolver when
// enabled via config. Off by default; the daemon runs identically without it,
// leaving container_id/container_runtime empty. See pkg/cgroupid.
func (x *XTCP) initContainerResolver() {
	if x.config == nil || !x.config.ResolveContainerId {
		return
	}
	x.cgroupResolver = cgroupid.New(cgroupid.DefaultRoot)
	if x.debugLevel > 10 {
		log.Printf("initContainerResolver: cgroup->container resolution enabled (root:%s)", cgroupid.DefaultRoot)
	}
}

func (x *XTCP) initChannels() {

	x.DestinationReady = make(chan struct{}, destinationReadyChSize)
	x.NetlinkerReady = make(chan struct{}, netlinkerReadyChSize)
	x.netlinkerDoneCh = make(chan netlinkerDone, int(x.config.NetlinkersDoneChanSize))
	x.changePollFrequencyCh = make(chan time.Duration, changePollFrequencyChSize)
	x.pollRequestCh = make(chan struct{}, pollRequestChSize)
	x.pollBurstCh = make(chan pollBurst, pollBurstChSize)
	x.setS3FlushCh = make(chan s3FlushControl, setS3FlushChSize)

}

// hostnameLookup is the indirection point for x.initHostname so tests can
// inject an error-returning fake without breaking the host. Production
// defaults to os.Hostname.
var hostnameLookup = os.Hostname

func (x *XTCP) initHostname() {
	// An explicit override wins over os.Hostname(). This is required in a
	// container: os.Hostname() there returns the container id (Docker's UTS
	// hostname), not the host. Operators inject the real host identity via the
	// -hostname flag / XTCP_HOSTNAME env.
	if x.config != nil && x.config.Hostname != "" {
		x.hostname = x.config.Hostname
		return
	}
	hostname, err := hostnameLookup()
	if err != nil {
		x.callFatalf("os.Hostname() error:%s", err)
		return
	}
	x.hostname = hostname
}

// platformName is stamped on every record as platform (proto field 3): the
// operating system this collector ran on, as Go names it. It separates the
// rows of xtcp2 from those of xtcp2-mac ("darwin"), which write to the same
// tables.
const platformName = "linux"

// unameRelease is the indirection point for x.initKernelVersion, so tests can
// inject a failure. Production calls uname(2).
var unameRelease = func() (string, error) {
	var u unix.Utsname
	if err := unix.Uname(&u); err != nil {
		return "", err
	}
	return unix.ByteSliceToString(u.Release[:]), nil
}

// initKernelVersion reads the kernel release once (the output of `uname -r`)
// for the kernel_version field on every record. The field is informational,
// so a failure is logged and leaves it empty.
func (x *XTCP) initKernelVersion() {
	release, err := unameRelease()
	if err != nil {
		log.Printf("initKernelVersion: uname err: %v", err)
		return
	}
	x.kernelVersion = release
}

// callFatalf invokes x.fatalf when set, falling back to log.Fatalf when
// it isn't (paths that call initSyncMaps / initHostname before the parent
// constructor wires up the fatalf field shouldn't crash on nil-deref).
func (x *XTCP) callFatalf(format string, args ...any) {
	if x.fatalf != nil {
		x.fatalf(format, args...)
		return
	}
	log.Fatalf(format, args...)
}

// netNsCandidateDirs is the list of directories initSyncMaps probes for
// network-namespace mounts. Production lists the two well-known kernel +
// docker locations; tests can prepend a tempdir to this slice so the
// probe finds at least one valid entry and the function runs to
// completion.
var netNsCandidateDirs = []string{linuxNetNSDirCst, dockerNetNsDirCst}

// procRoot is the procfs mount the /proc-scan discovery reads. A var so tests
// can point it at a synthetic tree; production uses "/proc".
var procRoot = "/proc"

// checkDirectoryExists reports whether dir exists and is a directory. Treats any
// Stat error as "no" and only dereferences info on the success path (a
// non-not-exist error — EACCES, EIO — leaves info==nil, so info.IsDir() would
// panic).
func checkDirectoryExists(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil {
		return false
	}
	return info.IsDir()
}

func (x *XTCP) initSyncMaps() {
	x.nsMap = &sync.Map{}
	x.fdToNsMap = &sync.Map{}
	x.netNsDirs = &sync.Map{}

	// Probe the well-known bind-mount dirs. Under Method B these are consulted
	// only for best-effort namespace *names* (discovery itself scans /proc), so
	// a missing /run/netns — e.g. a container with only anonymous namespaces —
	// is fine and no longer fatal.
	var nameDirs []string
	for _, dir := range netNsCandidateDirs {
		if _, err := os.Stat(dir); err == nil {
			x.netNsDirs.Store(dir, true)
			nameDirs = append(nameDirs, dir)
			if x.debugLevel > 10 {
				log.Println("initSyncMaps x.netNsDirs.Store(" + dir + ")")
			}
		} else if x.debugLevel > 10 {
			log.Println("initSyncMaps NOT x.netNsDirs.Store(" + dir + ")")
		}
	}

	x.initNsDiscovery(nameDirs)
}

// initNsDiscovery constructs the reused /proc scanner + name resolver and records
// xtcp's own netns inode (so openDefaultNetLinkSocket's host socket dedups
// against the /proc-scan). Tests may replace x.nsScanner / x.nsResolver /
// x.selfNsInode afterwards to point at a synthetic tree.
func (x *XTCP) initNsDiscovery(nameDirs []string) {
	x.nsScanner = nsdiscover.NewScanner(procRoot)
	x.nsResolver = nsdiscover.NewResolver(procRoot, nameDirs)

	var st unix.Stat_t
	if err := unix.Stat(procRoot+"/self/ns/net", &st); err != nil {
		if x.debugLevel > 10 {
			log.Printf("initNsDiscovery stat %s/self/ns/net err: %v", procRoot, err)
		}
		return
	}
	x.selfNsInode = st.Ino
	// The scan must not see xtcp2's own pid (see Scanner.SkipPid); reconcile
	// keeps selfNsInode without it.
	x.nsScanner.SkipPid(os.Getpid())
}

// dumpFamilies are the address families each poll dumps, in the order
// they are sent to a namespace's socket.
var dumpFamilies = []uint8{unix.AF_INET, unix.AF_INET6}

// createNetLinkRequests builds one SOCK_DIAG_BY_FAMILY dump request per
// family in dumpFamilies, in that order. The kernel answers a request only
// with sockets of its family (tcp_diag.c skips sk_family != sdiag_family),
// and sock_diag dispatches on the family, so there is no one request for
// both.
func (x *XTCP) createNetLinkRequests() []*[]byte {
	reqs := make([]*[]byte, 0, len(dumpFamilies))
	for _, f := range dumpFamilies {
		reqs = append(reqs, x.buildDumpRequest(f))
	}
	return reqs
}

// initNetlinkRequests builds the requests every poll sends.
func (x *XTCP) initNetlinkRequests() {
	reqs := x.createNetLinkRequests()
	x.nlRequest, x.nlRequest6 = reqs[0], reqs[1]
}

// CreateNetLinkRequest builds the AF_INET dump request.
func (x *XTCP) CreateNetLinkRequest(wg *sync.WaitGroup) (nlRequest *[]byte) {
	defer wg.Done()
	return x.buildDumpRequest(unix.AF_INET)
}

// buildDumpRequest builds the dump request for one address family.
func (x *XTCP) buildDumpRequest(family uint8) *[]byte {
	nlh := xtcpnl.NlMsgHdr{
		Len:   xtcpnl.InetDiagRequestSizeCst,
		Type:  xtcpnl.SocketDiagByFamilyCst,
		Flags: uint16(syscall.NLM_F_DUMP | syscall.NLM_F_REQUEST | syscall.NLM_F_REPLACE | syscall.NLM_F_EXCL),
		Seq:   x.config.NlmsgSeq,
	}

	req := xtcpnl.InetDiagReqV2{
		SDiagFamily:   family,
		SDiagProtocol: unix.IPPROTO_TCP,
		// idiag_ext is derived from the enabled deserializers so we request
		// exactly the optional attributes we will parse (was a hardcoded 127).
		// meminfo is off by default — redundant with sk_mem_info — so bit 0 is
		// normally clear; see IDiagExtFromEnabled. GetEnabled() is nil-safe.
		IDiagExt:    IDiagExtFromEnabled(x.config.EnabledDeserializers.GetEnabled()),
		IDiagStates: idiagStatesAll,
	}

	requestBytes := make([]byte, xtcpnl.InetDiagRequestSizeCst)
	xtcpnl.SerializeNetlinkDiagRequest(nlh, req, &requestBytes)
	return &requestBytes
}

// idiagStatesAll is the state mask ss sends (previous xtcp lit every bit
// with 0xFF).
const idiagStatesAll = 4282318848
