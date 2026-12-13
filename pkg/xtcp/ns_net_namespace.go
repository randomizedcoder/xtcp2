package xtcp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// mountInfoDir is the path checkMountInfo scans for a namespace's bind
// mount. Made a var (was const) so tests can redirect to a tempfile and
// drive the os.Open error branch.
var mountInfoDir = "/proc/self/mountinfo"

// netNamespaceInstance runs as a goroutine, and moves the thread
// into a network namespace, opens a netlink socket, and passes
// the socketFD back to the creator of this goroutine
// then this goroutine blocks, waiting to be canceled
// https://pkg.go.dev/github.com/vishvananda/netns#GetFromName
// https://pkg.go.dev/github.com/vishvananda/netns#GetFromPath
// https://tip.golang.org/doc/go1.10#runtime
func (x *XTCP) netNamespaceInstance(nsCtx context.Context, nsCancel context.CancelFunc, inode uint64, pid int, name *string, path string, nsID uint64) {

	startTime := time.Now()
	x.pC.WithLabelValues("netNamespaceInstance", "start", "counter").Inc()
	defer x.pC.WithLabelValues("netNamespaceInstance", "end", "counter").Inc()
	defer func() {
		x.pH.WithLabelValues("netNamespaceInstance", "complete", "counter").Observe(time.Since(startTime).Seconds())
		if x.debugLevel > 10 {
			log.Printf("netNamespaceInstance complete: inode=%d name=%s after seconds:%0.3f", inode, *name, time.Since(startTime).Seconds())
		}
	}()

	if x.debugLevel > 10 {
		log.Printf("netNamespaceInstance: inode=%d pid=%d name=%s", inode, pid, *name)
	}

	runtime.LockOSThread()

	// CRITICAL: snapshot the calling thread's original netns BEFORE the
	// retry loop's `setns` calls, then restore it on the way out via
	// defer. Without this, the M returned to Go's scheduler after
	// UnlockOSThread carries the modified kernel netns indefinitely.
	//
	// Earlier this function used an unconditional `defer
	// runtime.UnlockOSThread()` paired with a best-effort Setns restore.
	// Under nsTest churn at 250 ms cadence, the restore Setns kept
	// failing with EPERM — likely because the kernel rejected setns into
	// a netns whose original userns context had been altered by all the
	// intervening ns operations on this thread. The runtime then dutifully
	// recycled the *tainted* M, but discovered the netns mismatch on the
	// next syscall and was forced to spin up a fresh M. Over 1 h 45 min
	// we accumulated >2000 OS threads and crashed with
	// `fatal error: thread exhaustion`.
	//
	// The reliable fix is to make UnlockOSThread *conditional on the
	// restore succeeding*. If restore fails we leave the goroutine
	// holding the lock — when this function returns the Go runtime
	// terminates the OS thread instead of reusing it (documented
	// behavior of runtime.LockOSThread). The cost is one OS thread
	// creation per failed restore (~10 µs) instead of an unbounded
	// accumulation of tainted Ms.
	//
	// leave is that restore. The deferred call runs it on the way out; under
	// listns discovery it also runs early, as soon as the sockets are open
	// (see below), and the deferred call is then a no-op.
	leave := func() bool { return false } // no origNs: the thread cannot leave
	origNs, errOrig := os.Open("/proc/thread-self/ns/net")
	if errOrig != nil {
		x.pC.WithLabelValues("netNamespaceInstance", "snapshotOrigNs", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("netNamespaceInstance snapshot original netns err: %v", errOrig)
		}
		// No origNs → can't restore → keep the lock and let the runtime
		// terminate this thread when the goroutine exits.
	} else {
		defer func() {
			if cerr := origNs.Close(); cerr != nil {
				log.Printf("netNamespaceInstance: origNs close: %v", cerr)
			}
		}()
		left := false
		leave = func() bool {
			if left {
				return true
			}
			if rerr := restoreNsSetns(int(origNs.Fd()), unix.CLONE_NEWNET); rerr != nil {
				x.pC.WithLabelValues("netNamespaceInstance", "restoreNs", "error").Inc()
				if x.debugLevel > 10 {
					log.Printf("netNamespaceInstance restore-netns err: %v (keeping thread locked → runtime will terminate it)", rerr)
				}
				// Skip UnlockOSThread on failure — see top-of-function
				// comment. Goroutine exits with the lock still held; Go
				// runtime terminates the thread.
				return false
			}
			left = true
			x.pC.WithLabelValues("netNamespaceInstance", "restoreNs", "count").Inc()
			runtime.UnlockOSThread() //nolint:forbidigo // safe: only called after Setns restore returned nil; tainted-M case takes the early `return false` above.
			return true
		}
		defer func() { leave() }()
	}

	// if x.debugLevel > 10 {
	// 	log.Printf("netNamespaceInstance after LockOSThread: %s", ns.name)
	// }

	// Enter the namespace by one of three handles (see nsIdentity /
	// discoverNamespaces):
	//   - nsID != 0: a listns listing. Entered by handle, which names exactly
	//     this namespace.
	//   - path != "": a /run/netns or /run/docker/netns bind mount. Already
	//     mounted when the scan found it, so no mount-readiness gate. This is
	//     the pid-less path that works without pid_mode:host.
	//   - otherwise the representative pid's /proc/<pid>/ns/net.
	//
	// #386: a failed entry must stop here. The thread is still in the daemon's
	// own namespace, so the socket below would open there and the host's
	// sockets would be recorded under this inode (rt-5-6: ~8.5k host records
	// under a tenant's name; rt-11-12: 15 -> 6679 in ~30 s). The entry fails
	// when the open fails (EACCES on a staging file whose nsfs mount never
	// propagated; the pid exited), when every setns retry fails (a symlink to
	// /dev/null opens but cannot be entered), or when it landed somewhere
	// else: a pid can exit and be reused, and a bind mount replaced, between
	// the scan and the open (enterNamespace checks the inode).
	//
	// The slot nsAdd reserved stays at socketFD=-1 (skipped by the poller,
	// torn down by nsDelete when the namespace leaves the live set), so a
	// namespace that cannot be entered is not retried every poll. This
	// counter, with the open/Setns error counters, is the operator's signal.
	fd := x.enterNamespace(inode, pid, path, nsID)
	if fd < 0 {
		x.pC.WithLabelValues("netNamespaceInstance", "abortedNoNamespaceEntry", "count").Inc()
		return
	}

	// If the namespace was deleted during the (possibly slow, retrying) setns
	// above, nsDelete has already called cancel() — reachable because nsAdd
	// stored it before this goroutine launched. Abort before opening a netlink
	// socket we'd immediately close; the deferred restore + UnlockOSThread
	// still run, so the OS thread is released/terminated cleanly instead of
	// this goroutine blocking forever on <-nsCtx.Done() (the leak that
	// exhausted the SetMaxThreads cap under churn).
	if nsCtx.Err() != nil {
		x.pC.WithLabelValues("netNamespaceInstance", "abortedDuringInit", "count").Inc()
		x.closeFD(fd)
		return
	}

	// if x.debugLevel > 10 {
	// 	log.Printf("netNamespaceInstance after unix.Setns: %s", ns.name)
	// }

	// https://godoc.org/golang.org/x/sys/unix#Socket
	socketFD, err := syscall.Socket(unix.AF_NETLINK, unix.SOCK_DGRAM, unix.NETLINK_INET_DIAG)
	if err != nil {
		x.pC.WithLabelValues("netNamespaceInstance", "Socket", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("netNamespaceInstance syscall.Socket err: %v", err)
		}
		// Don't leak fd: openAndSetNSWithRetries returned a netns fd
		// we no longer need now that this namespace's setup is
		// abandoned.
		x.closeFD(fd)
		return
	}

	defer x.closeSocket(socketFD)

	// The socket-count gate's fds, opened here so they are bound to this
	// namespace. Closed with the socket when the namespace goes.
	stat := x.openGateHandle()
	defer stat.close(x.closeFD)

	// https://godoc.org/golang.org/x/sys/unix#Bind
	// https://godoc.org/golang.org/x/sys/unix#SockaddrNetlink
	err = unix.Bind(socketFD, &unix.SockaddrNetlink{Family: syscall.AF_NETLINK})
	if err != nil {
		// Demoted from log.Fatalf: a per-namespace Bind failure used
		// to kill the entire daemon (and every other namespace's
		// goroutine + the gRPC services + the poller). Count it,
		// release the fd we opened to setns, and return so the
		// surrounding nsAdd path can move on.
		x.pC.WithLabelValues("netNamespaceInstance", "Bind", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("netNamespaceInstance unix.Bind err: %v", err)
		}
		x.closeFD(fd)
		return
	}

	// The per-ns context + cancel were created in nsAdd and stored in nsMap
	// before this goroutine launched, so nsDelete can always reach cancel()
	// (see nsAdd). createNetlinkersAndStore fills in the socketFD and starts
	// the netlinkers; it no-ops if the namespace was already deleted during
	// the setns/socket init above.
	x.createNetlinkersAndStore(nsCtx, nsCancel, inode, pid, name, socketFD, stat)

	x.pH.WithLabelValues("netNamespaceInstance", "store", "counter").Observe(time.Since(startTime).Seconds())

	// When the events export and the locality fold are both on, the export
	// needs a second in-namespace thread (listenNamespace below); the ns fd
	// is about to close, so dup it now — setns works with any open ns fd,
	// even after the discover path's pid is gone.
	nsFD := -1
	if x.eventsExportOn() && x.localityEventsOn() {
		if d, derr := unix.Dup(fd); derr == nil {
			nsFD = d
		} else {
			x.pC.WithLabelValues("netNamespaceInstance", "dupForEvents", "error").Inc()
		}
	}

	x.closeFD(fd)

	// Under listns discovery a namespace is gone when the kernel stops
	// listing it, and a thread inside it keeps it listed (so does an open
	// namespace fd; a socket does not). The sockets are open and stay bound
	// to the namespace, so the thread goes home now and this goroutine waits
	// off-thread. If it cannot go home the namespace is given up: reconcile
	// adds it again while it is still listed, and the locked thread ends
	// with this goroutine.
	if x.nsListnsActive.Load() {
		if !leave() {
			x.pC.WithLabelValues("netNamespaceInstance", "leaveNs", "error").Inc()
			x.nsAbandon(nsCtx, inode)
			return
		}
		x.pC.WithLabelValues("netNamespaceInstance", "leaveNs", "count").Inc()
	}

	// Block until done (per-ns ctx, not parent — see comment above). With
	// -localityEvents the wait runs the namespace's locality listener, on
	// this thread, which is already in the namespace; with -eventsEnable the
	// events listener takes the thread when the fold is off.
	x.listenNamespace(nsCtx, inode, name, nsFD)

	x.pC.WithLabelValues("netNamespaceInstance", "ctx.Done", "count").Inc()
}

// openGateFile is the seam tests swap to fake or fail the gate's opens.
var openGateFile = func(path string) (int, error) {
	return unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
}

// openGateHandle opens the calling thread's namespace's sockstat,
// sockstat6 and ip_local_port_range when the socket-count gate is on
// (-maxRecordsPerPoll > 0). nil when the gate is off or sockstat can't be
// opened (that namespace's count is then unknown); without the port range,
// a sampled namespace's shards split the default range; without sockstat6
// (no IPv6), its AF_INET6 sockets are not counted.
func (x *XTCP) openGateHandle() *statHandle {
	if x.config.GetMaxRecordsPerPoll() == 0 {
		return nil
	}
	fd := x.openGateFD(sockstatPath, "openSockstat")
	if fd < 0 {
		return nil
	}
	h := newStatHandle(fd, x.openGateFD(portRangePath, "openPortRange"))
	h.fd6 = x.openGateFD(sockstat6Path, "openSockstat6")
	return h
}

// openGateFD opens path, counting a failure under variable; -1 on error.
func (x *XTCP) openGateFD(path, variable string) int {
	fd, err := openGateFile(path)
	if err != nil {
		x.pC.WithLabelValues("netNamespaceInstance", variable, "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("openGateHandle %s: %v", path, err)
		}
		return -1
	}
	return fd
}

func (x *XTCP) closeSocket(socketFD int) {
	if err := unix.Close(socketFD); err != nil {
		x.pC.WithLabelValues("netNamespaceInstance", "closeSocketFD", "error").Inc()
		return
	}
	x.pC.WithLabelValues("netNamespaceInstance", "closeSocketFD", "count").Inc()
}

func (x *XTCP) closeFD(fd int) {
	if err := unix.Close(fd); err != nil {
		x.pC.WithLabelValues("netNamespaceInstance", "closeFd", "error").Inc()
		return
	}
	x.pC.WithLabelValues("netNamespaceInstance", "closeFd", "count").Inc()
}

func (x *XTCP) openDefaultNetLinkSocket(ctx context.Context) {

	// https://godoc.org/golang.org/x/sys/unix#Socket
	socketFD, err := syscall.Socket(
		unix.AF_NETLINK,
		unix.SOCK_DGRAM,
		unix.NETLINK_INET_DIAG,
	)
	if err != nil {
		log.Fatalf("openDefaultNetLinkSocket unix.Socket %s", err)
	}

	// Bind the socket
	// https://godoc.org/golang.org/x/sys/unix#Bind
	// https://godoc.org/golang.org/x/sys/unix#SockaddrNetlink
	err = unix.Bind(socketFD, &unix.SockaddrNetlink{Family: syscall.AF_NETLINK})
	if err != nil {
		log.Fatalf("openDefaultNetLinkSocket unix.Bind %s", err)
	}

	// Key the host/default socket by xtcp's own netns inode so the /proc-scan
	// discovery (which will also see this inode) dedups it instead of opening a
	// second socket for the same namespace. The record label stays "default" for
	// backward compatibility.
	df := "default"
	nsCtx, nsCancel := context.WithCancel(ctx)
	// xtcp2's own namespace: any unlocked thread is in it, and both fds live
	// as long as the daemon.
	x.createNetlinkersAndStore(nsCtx, nsCancel, x.selfNsInode, os.Getpid(), &df, socketFD, x.openGateHandle())

	// The host namespace has no netNamespaceInstance to run its locality
	// listener; any unlocked thread is in it.
	if x.localityEventsOn() {
		go x.locality.Listen(nsCtx, x.selfNsInode)
	}

	// The events export's root listener, the same way: any unlocked thread
	// is already in this namespace. The record label stays "default".
	if x.eventsExportOn() {
		go x.listenEventsExport(nsCtx, x.selfNsInode, "default")
	}

	if x.debugLevel > 10 {
		log.Printf("openDefaultNetLinkSocket default net namespace netlink socket stored (inode=%d)", x.selfNsInode)
	}
}

const (
	maxRetriesCst = 10
)

// backoffFactorNs is the base unit for the exponential backoff in
// openAndSetNSWithRetries / checkMountInfoWithRetries, stored as
// nanoseconds in an atomic so tests can shrink it without racing with
// concurrently running production-path tests (nsAdd → checkMountInfo
// reads this while a test mutates it; the previous plain-var version
// tripped the race detector). Production code never mutates it.
var backoffFactorNs atomic.Int64

func init() {
	backoffFactorNs.Store(int64(10 * time.Millisecond))
}

// backoffFactor returns the current backoff base duration. Wraps the
// atomic load so callers don't need to convert ns → time.Duration each
// time they need the value.
func backoffFactor() time.Duration {
	return time.Duration(backoffFactorNs.Load())
}

// openAndSetnsSyscalls is the seam that the test suite swaps for a
// fake. Default points at the real unix.* calls. NOT for production
// reconfiguration — only init_test.go (build-tag _test) flips it.
var openAndSetnsSyscalls = openAndSetnsSyscallsT{
	open:  unix.Open,
	setns: unix.Setns,
	close: unix.Close,
}

type openAndSetnsSyscallsT struct {
	open  func(path string, flag int, perm uint32) (int, error)
	setns func(fd int, nstype int) error
	close func(fd int) error
}

// restoreNsSetns is the seam used by netNamespaceInstance's deferred
// restore. Same signature as unix.Setns; tests swap it to force
// restore failures and exercise the tainted-M code path without
// needing real CAP_SYS_ADMIN or live network namespaces.
var restoreNsSetns = unix.Setns

// attemptOpenAndSetns is one iteration of the retry loop. Returns:
//   - fd: the fd returned by Open. -1 on Open failure. On Setns failure
//     the fd has already been closed inside this helper, so the caller
//     must not close it again (Linux reuses fd numbers under load —
//     double-close lands on an unrelated socket).
//   - errOpen, errSetns: at most one is non-nil. errOpen != nil means
//     the iteration failed before any state was created. errSetns != nil
//     means the fd existed briefly and was closed.
func (x *XTCP) attemptOpenAndSetns(nsName *string) (fd int, errOpen, errSetns error) {
	fd, errOpen = openAndSetnsSyscalls.open(*nsName, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if errOpen != nil {
		x.pC.WithLabelValues("openAndSetNSWithRetries", "open", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("openAndSetNSWithRetries unix.Open err: %v", errOpen)
		}
		return fd, errOpen, nil
	}
	if x.debugLevel > 10 {
		log.Printf("openAndSetNSWithRetries after unix.Open: %s", *nsName)
	}

	// https://pkg.go.dev/golang.org/x/sys/unix#Setns
	// https://www.man7.org/linux/man-pages/man2/setns.2.html
	errSetns = openAndSetnsSyscalls.setns(fd, unix.CLONE_NEWNET)
	if errSetns == nil {
		return fd, nil, nil
	}
	x.pC.WithLabelValues("openAndSetNSWithRetries", "Setns", "error").Inc()
	if x.debugLevel > 10 {
		log.Printf("openAndSetNSWithRetries unix.Setns err: %v", errSetns)
	}
	if errC := openAndSetnsSyscalls.close(fd); errC != nil {
		x.pC.WithLabelValues("openAndSetNSWithRetries", "close", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("openAndSetNSWithRetries unix.Close errC: %v", errC)
		}
	}
	return fd, nil, errSetns
}

// backoffSleep sleeps 2^attempt * backoffFactor() between Setns retries.
// Skips attempt<=0 (no point sleeping before the first retry) and
// attempt>=maxRetriesCst (loop is about to terminate). Public visibility
// to allow benchmarks to drive it directly without the surrounding loop.
func (x *XTCP) backoffSleep(attempt int) {
	if attempt <= 0 || attempt >= maxRetriesCst {
		return
	}
	backoffDuration := time.Duration(math.Pow(2, float64(attempt))) * backoffFactor()
	if x.debugLevel > 10 {
		log.Printf("openAndSetNSWithRetries  %d < %d, sleeping: %0.3f", attempt, maxRetriesCst, backoffDuration.Seconds())
	}
	time.Sleep(backoffDuration)
}

// openAndSetNSWithRetries opens a namespace handle path and setns() into it,
// retrying the setns with exponential backoff.
//
// The handle is either a /run/netns/<name> bind mount or a /proc/<pid>/ns/net
// handle; both are opened + setns'd identically. The difference is the
// readiness gate: a freshly-created /run/netns bind mount can take a moment for
// the kernel to recognize (hence checkMountInfo, which waits for the mount to
// appear in /proc/self/mountinfo), whereas a /proc/<pid>/ns/net handle is
// immediately valid the moment the pid is observable — so callers entering by
// pid pass checkMount=false to skip the gate entirely.
//
// beware of bugs:
// https://github.com/iproute2/iproute2/blob/413cf4f03a9b6a219c94b86f41d67992b0a14b82/ip/ipnetns.c#L801
// https://bugs.debiax.org/cgi-bin/bugreport.cgi?bug=949235
//
// The Open+Setns+close-on-fail step is attemptOpenAndSetns; the backoff is
// backoffSleep. The remaining shell is the orchestration: optional mount-info
// gate, retry loop, success/exhaust return.
func (x *XTCP) openAndSetNSWithRetries(nsName *string, checkMount bool) (fd int) {

	// https://www.man7.org/linux/man-pages/man2/opex.2.html
	if x.debugLevel > 10 {
		log.Printf("openAndSetNSWithRetries nsFullName: %s checkMount:%t", *nsName, checkMount)
	}

	if checkMount {
		found, err := x.checkMountInfoWithRetries(nsName)
		if err != nil || !found {
			// Named return fd is zero-valued = 0 = stdin. Returning that
			// would let the caller's closeFD(fd) close stdin on the next
			// line. Return -1 (invalid-fd sentinel) so closeFD errors out
			// cleanly via EBADF instead.
			return -1
		}
	}

	for attempt := 0; attempt < maxRetriesCst; attempt++ {
		attemptFD, errOpen, errSetns := x.attemptOpenAndSetns(nsName)
		if errOpen != nil {
			// attemptFD is -1 on Open failure on Linux; pass it
			// through so the caller's closeFD path stays consistent.
			return attemptFD
		}
		if errSetns == nil {
			return attemptFD
		}
		x.backoffSleep(attempt)
	}

	x.pC.WithLabelValues("openAndSetNSWithRetries", "SetnsAfterRetries", "error").Inc()
	if x.debugLevel > 10 {
		log.Printf("openAndSetNSWithRetries unable to Setns:%s", *nsName)
	}
	// At this point the most recent Setns attempt's fd has already been
	// closed inside attemptOpenAndSetns. Returning that fd would let
	// the caller's deferred closeFD double-close it — and since Linux
	// reuses fd numbers, the second close could land on whatever
	// unrelated socket got that number in the meantime. Return -1 so
	// closeFD's Close errors out cleanly via EBADF + its counter, but
	// no real fd gets clobbered.
	return -1
}

// enterNamespace setns()es the calling thread into the namespace keyed by
// inode: by its listns id when it has one, else its bind-mount path, else
// /proc/<pid>/ns/net. It returns the namespace fd, or -1 with nothing left
// open when the entry failed or the handle turned out to be another
// namespace (verifyNsFD). In the second case the thread is inside that other
// namespace; the caller opens nothing there and restores it.
func (x *XTCP) enterNamespace(inode uint64, pid int, path string, nsID uint64) int {
	var fd int
	if nsID != 0 {
		fd = x.openAndSetNSByID(nsID)
	} else {
		handle := path
		if handle == "" {
			handle = procNsPath(pid)
		}
		fd = x.openAndSetNSWithRetries(&handle, false)
	}
	if fd < 0 {
		return -1
	}
	if err := nsVerify(fd, inode); err != nil {
		x.pC.WithLabelValues("netNamespaceInstance", "enterMismatch", "error").Inc()
		log.Printf("enterNamespace: inode=%d pid=%d path=%q nsID=%d: %v; not polled until rediscovered", inode, pid, path, nsID, err)
		x.closeFD(fd)
		return -1
	}
	return fd
}

// nsVerify is the seam tests swap for verifyNsFD.
var nsVerify = verifyNsFD

// verifyNsFD checks that fd is the namespace with inode want. A handle found
// by a scan names a pid or a path, not a namespace: the pid may have exited
// and its number been reused, or the path remounted, before it was opened.
func verifyNsFD(fd int, want uint64) error {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return fmt.Errorf("fstat namespace fd: %w", err)
	}
	if st.Ino != want {
		return fmt.Errorf("%w: opened inode %d", errNsMismatch, st.Ino)
	}
	return nil
}

// errNsMismatch means a namespace handle opened a different namespace from
// the one discovered.
var errNsMismatch = errors.New("namespace handle is a different namespace")

// openAndSetNSByID opens the namespace with listns id nsID by handle and
// setns()es into it. One attempt: a handle either names a live namespace or
// is stale, and neither changes with waiting (the retries in
// openAndSetNSWithRetries are for a bind mount still being set up). It
// returns the namespace fd, or -1 with nothing left open.
func (x *XTCP) openAndSetNSByID(nsID uint64) int {
	if x.nsLister == nil {
		return -1
	}
	fd, err := x.nsLister.Open(nsID)
	if err != nil {
		x.pC.WithLabelValues("openAndSetNSByID", "open", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("openAndSetNSByID open nsID=%d err: %v", nsID, err)
		}
		return -1
	}
	if err := openAndSetnsSyscalls.setns(fd, unix.CLONE_NEWNET); err != nil {
		x.pC.WithLabelValues("openAndSetNSByID", "Setns", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("openAndSetNSByID setns nsID=%d err: %v", nsID, err)
		}
		if errC := openAndSetnsSyscalls.close(fd); errC != nil {
			x.pC.WithLabelValues("openAndSetNSByID", "close", "error").Inc()
		}
		return -1
	}
	return fd
}

// nsAbandon gives back the slot of a namespace whose instance could not be
// set up, so a later reconcile can add it again. It only deletes the slot
// this instance was started for: by the time it runs, reconcile may have
// deleted that one and reserved the inode for a newer namespace.
func (x *XTCP) nsAbandon(nsCtx context.Context, inode uint64) {
	v, ok := x.nsMap.Load(inode)
	if !ok {
		return
	}
	if item, ok := v.(netNSitem); !ok || item.ctx != nsCtx {
		return
	}
	x.nsDelete(inode)
}

// openNsFD opens a handle on id's namespace for a short use (an nsid query,
// a locality dump): by listns id when it has one, else its bind-mount path,
// else /proc/<pid>/ns/net. The caller closes it promptly — an open namespace
// fd keeps the namespace listed by listns.
func (x *XTCP) openNsFD(id nsIdentity) (int, error) {
	if id.nsID != 0 && x.nsLister != nil {
		return x.nsLister.Open(id.nsID)
	}
	handle := id.path
	if handle == "" {
		handle = procNsPath(id.pid)
	}
	return unix.Open(handle, unix.O_RDONLY|unix.O_CLOEXEC, 0)
}

// procNsPath returns the /proc/<pid>/ns/net handle path used to enter a
// namespace by a representative pid (the /proc-scan discovery path). Unlike a
// /run/netns bind mount, this handle is valid the moment the pid is observable,
// so callers pass checkMount=false to openAndSetNSWithRetries.
func procNsPath(pid int) string {
	return "/proc/" + strconv.Itoa(pid) + "/ns/net"
}

// checkMountInfoWithRetries is a retry look with exponential backoff around checkMountInfo
func (x *XTCP) checkMountInfoWithRetries(nsName *string) (found bool, err error) {

	for attempt := 0; attempt < maxRetriesCst; attempt++ {

		exists, errC := x.checkMountInfo(nsName)
		if errC != nil {
			err = errC
			continue
		}

		if exists {
			found = true
			break
		}

		backoffDuration := time.Duration(math.Pow(2, float64(attempt))) * backoffFactor()
		if x.debugLevel > 10 {
			log.Printf("openAndSetNSWithRetries  %d < %d, sleeping: %0.3f", attempt, maxRetriesCst, backoffDuration.Seconds())
		}
		time.Sleep(backoffDuration)
	}

	return found, err
}

// checkMountInfo read proc mountinfo to check if the namespace is fully mounted
// this is to allow us to check if the network namespace is ready
// for us to open a netlink socket
// mountInfoDir = "/proc/self/mountinfo"
// https://www.man7.org/linux/man-pages/man5/proc_pid_mountinfo.5.html
func (x *XTCP) checkMountInfo(nsName *string) (bool, error) {

	x.pC.WithLabelValues("checkMountInfo", "start", "count").Inc()
	if x.debugLevel > 10 {
		log.Printf("checkMountInfo start: %s", *nsName)
	}

	file, err := os.Open(mountInfoDir)
	if err != nil {
		x.pC.WithLabelValues("checkMountInfo", "os.Open", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("checkMountInfo os.Open error: %v", err)
		}
		return false, fmt.Errorf("failed to open /proc/self/mountinfo: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.Contains(line, *nsName) {
			x.pC.WithLabelValues("checkMountInfo", "found", "count").Inc()
			if x.debugLevel > 10 {
				log.Printf("checkMountInfo found: %s", *nsName)
			}
			return true, nil
		}
	}
	x.pC.WithLabelValues("checkMountInfo", "notFound", "count").Inc()

	if err = scanner.Err(); err != nil {
		x.pC.WithLabelValues("checkMountInfo", "scanner.Err", "error").Inc()
		return false, fmt.Errorf("error reading /proc/self/mountinfo: %w", err)
	}

	return false, nil
}

// setSocketTimeoutViaSyscall sets a socket read timeout
// https://www.man7.org/linux/man-pages/man3/setsockopt.3p.html
// doing this so that netlinkers can close on their own, otherwise they will
// never stop being blocked on the read to the socketFD
func (x *XTCP) setSocketTimeoutViaSyscall(timeout int64, socketFD int) {

	if timeout == 0 {
		return
	}

	// timeout is in milliseconds. Decompose into seconds + leftover
	// microseconds so any value works. Previously the >=1000 branch
	// set only tv.Sec = timeout/1000 (dropping sub-second remainders:
	// 1500ms → 1s, 2500ms → 2s, etc). Match the matching xtcpnl helper.
	var tv syscall.Timeval
	tv.Sec = timeout / 1000
	tv.Usec = (timeout % 1000) * 1000

	// https://godoc.org/golang.org/x/sys/unix#SetsockoptTimeval
	err := syscall.SetsockoptTimeval(socketFD, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &tv)
	if err != nil {
		// Demoted from log.Fatalf: this is called per-namespace from
		// createNetlinkersAndStore. A SO_RCVTIMEO setsockopt failure on
		// one namespace's fd shouldn't tear down the whole daemon (every
		// gRPC service, every other namespace's netlinkers, the poller).
		// Without the timeout the netlinker can't observe ctx
		// cancellation between recv calls — record that in a counter so
		// the operator can see the affected namespace can't shut down
		// cleanly, but keep the rest of the daemon running.
		x.pC.WithLabelValues("setSocketTimeoutViaSyscall", "SetsockoptTimeval", "error").Inc()
		if x.debugLevel > 10 {
			log.Printf("setSocketTimeoutViaSyscall SetsockoptTimeval err: %v", err)
		}
	}
}
