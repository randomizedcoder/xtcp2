package xtcp

import (
	"errors"
	"log"

	"github.com/randomizedcoder/xtcp2/pkg/nsdiscover"
)

// Values of -nsDiscovery (config ns_discovery). Empty means auto.
const (
	nsDiscoveryAutoCst   = "auto"
	nsDiscoveryListnsCst = "listns"
	nsDiscoveryProcCst   = "proc"
)

// Why the /proc scan was selected, for the startup log line.
const (
	nsMethodReasonConfiguredCst = "-nsDiscovery=proc"
	nsMethodReasonSelfCst       = "xtcp2's own network namespace is unknown"
	nsMethodReasonListenersCst  = "a locality or events listener keeps a thread inside each namespace, and that keeps a dead namespace listed"
	nsMethodReasonListnsCst     = "listns(2) is available"
)

// nsListerFactory builds the lister selectNsDiscovery probes. A var so tests
// can fake the kernel; the package's TestMain replaces it with a kernel that
// has no listns, so no test lists the host's namespaces by accident.
var nsListerFactory = nsdiscover.NewLister

// selectNsDiscovery decides, once, how namespaces are discovered: with
// listns(2) (Method C) or the /proc scan (Method B). Run calls it before the
// first reconcile. listns is used only when all of these hold:
//
//   - -nsDiscovery is not "proc";
//   - no locality or events listener is on. Those keep a thread inside each
//     namespace for its lifetime, and a thread keeps a namespace listed, so
//     listns would never show it gone;
//   - the lister's probe passes: CAP_SYS_ADMIN is effective and xtcp2 is in
//     the initial user namespace (otherwise listns lists only the caller's
//     own namespaces, silently), the kernel has listns, and a listing works
//     and contains xtcp2's own namespace.
func (x *XTCP) selectNsDiscovery() {
	x.reconcileMu.Lock()
	defer x.reconcileMu.Unlock()
	if x.nsMethodDecided {
		return
	}
	x.nsMethodDecided = true

	want := x.config.GetNsDiscovery()
	lister, reason := x.probeListns(want)
	x.nsLister = lister
	x.nsMethodReason = reason
	x.nsListnsActive.Store(lister != nil)

	method := nsDiscoveryProcCst
	if lister != nil {
		method = nsDiscoveryListnsCst
	}
	for _, m := range []string{nsDiscoveryListnsCst, nsDiscoveryProcCst} {
		v := 0.0
		if m == method {
			v = 1
		}
		x.pGV.WithLabelValues("discoverNamespaces", m, "gauge").Set(v)
	}
	log.Printf("namespace discovery: %s (%s)", method, reason)
	if want == nsDiscoveryListnsCst && lister == nil {
		x.pC.WithLabelValues("discoverNamespaces", "listnsUnavailable", "error").Inc()
		log.Printf("WARNING: -nsDiscovery=listns was asked for but cannot be used; using the /proc scan")
	}
}

// probeListns returns a lister when listns discovery can be used, else nil,
// and the reason either way.
func (x *XTCP) probeListns(want string) (*nsdiscover.Lister, string) {
	switch {
	case want == nsDiscoveryProcCst:
		return nil, nsMethodReasonConfiguredCst
	case x.selfNsInode == 0:
		return nil, nsMethodReasonSelfCst
	case x.eventsExportOn() || x.localityEventsOn():
		return nil, nsMethodReasonListenersCst
	}
	lister := nsListerFactory(procRoot)
	if err := lister.Probe(); err != nil {
		return nil, err.Error()
	}
	return lister, nsMethodReasonListnsCst
}

// nsListnsGiveUp switches namespace discovery to the /proc scan for the rest
// of the run. It is called when a namespace thread cannot leave its
// namespace: under listns that thread would keep a dead namespace listed, and
// the failure is the daemon's, so it would repeat for every namespace. Under
// the scan a thread inside each namespace is the normal state. Namespaces
// already tracked stay tracked; the next reconcile is a /proc scan. Only the
// first call does anything.
func (x *XTCP) nsListnsGiveUp(reason string) {
	if !x.nsListnsActive.CompareAndSwap(true, false) {
		return
	}
	x.pC.WithLabelValues("discoverNamespaces", "listnsGiveUp", "error").Inc()
	if x.pGV != nil {
		x.pGV.WithLabelValues("discoverNamespaces", nsDiscoveryListnsCst, "gauge").Set(0)
		x.pGV.WithLabelValues("discoverNamespaces", nsDiscoveryProcCst, "gauge").Set(1)
	}
	log.Printf("WARNING: namespace discovery: %s; using the /proc scan from now on", reason)
}

// discoverByListns is the listns discovery (Method C). The kernel's listing
// is the set of namespaces; the /proc scan runs only when the listing holds a
// namespace xtcp2 does not track, to find the pid its owner and name are read
// from. With nothing new, a reconcile is the listns calls alone.
//
// Rules, each with its reason:
//
//   - A listed namespace the scan finds no process or bind mount for is
//     admitted without a pid only when the scan was complete. After a scan
//     that timed out or hit its cap it may have a process the scan did not
//     reach; admitting it pid-less would exempt it from -maxNetnsPerOwner, so
//     it is left out and seen again next reconcile.
//   - A tracked inode listed under a different id is a new namespace that
//     reused the inode (the kernel reuses them at once). The old one is
//     deleted here and the new one is added by this reconcile.
//   - If the listing fails, or lacks xtcp2's own namespace, this reconcile
//     uses the /proc scan.
func (x *XTCP) discoverByListns(lim nsdiscover.ScanLimits) (map[uint64]nsIdentity, nsdiscover.ScanStop) {
	out := make(map[uint64]nsIdentity)
	skipped, stop, err := x.nsLister.List(lim, func(ns nsdiscover.ListedNamespace) {
		out[ns.Inode] = nsIdentity{inode: ns.Inode, nsID: ns.ID}
	})
	if err != nil {
		x.pC.WithLabelValues("discoverNamespaces", "listnsFallback", "error").Inc()
		if !errors.Is(err, nsdiscover.ErrListnsUnsupported) || x.debugLevel > 10 {
			log.Printf("discoverByListns: %v; this reconcile uses the /proc scan", err)
		}
		return x.discoverByProc(lim)
	}
	// Every listing must hold xtcp2's own namespace: its threads are in it.
	// One that does not is not the whole set (the probe checks this once, at
	// startup; this is the same check for every listing after it), and
	// deleting by it would drop every namespace. A timed-out listing is
	// excused: it stopped early and deletes nothing.
	if _, self := out[x.selfNsInode]; !self && stop != nsdiscover.ScanTimeout {
		x.pC.WithLabelValues("discoverNamespaces", "listnsFallback", "error").Inc()
		log.Printf("discoverByListns: %v; this reconcile uses the /proc scan", nsdiscover.ErrListnsIncomplete)
		return x.discoverByProc(lim)
	}
	x.pC.WithLabelValues("discoverNamespaces", "foundListns", "counter").Add(float64(len(out)))
	if skipped > 0 {
		x.pC.WithLabelValues("discoverNamespaces", "skippedListns", "counter").Add(float64(skipped))
	}

	x.deleteReusedInodes(out)

	untracked := false
	for inode := range out {
		if _, ok := x.nsMap.Load(inode); !ok {
			untracked = true
			break
		}
	}
	if !untracked {
		x.pC.WithLabelValues("discoverNamespaces", "procScanSkipped", "counter").Inc()
		return out, stop
	}

	byProc, procStop := x.discoverByProc(lim)
	deferred := 0
	for inode, id := range out {
		if p, ok := byProc[inode]; ok {
			id.pid, id.path = p.pid, p.path
			out[inode] = id
			continue
		}
		if _, tracked := x.nsMap.Load(inode); tracked {
			continue
		}
		if procStop != nsdiscover.ScanComplete {
			delete(out, inode)
			deferred++
		}
	}
	if deferred > 0 {
		x.pC.WithLabelValues("discoverNamespaces", "listnsDeferred", "counter").Add(float64(deferred))
	}
	if x.debugLevel > 10 {
		log.Printf("discoverByListns listed:%d byProc:%d deferred:%d skipped:%d", len(out), len(byProc), deferred, skipped)
	}
	return out, worseStop(stop, procStop)
}

// deleteReusedInodes deletes each tracked namespace whose inode is now listed
// under a different listns id: the namespace xtcp2 holds a socket in is gone
// and a new one has its inode number. xtcp2's own namespace is left alone.
//
// A tracked entry with no recorded id (admitted by a /proc scan on a
// reconcile where listns failed) takes the id it is listed under now, so
// inode reuse is caught for it from here on and a capped listing no longer
// has to keep it unlisted (deleteGone). Only an entry whose instance has
// stored its socket is filled in: before that the instance's own Store would
// overwrite it. The caller holds reconcileMu, and every delete runs under it,
// so a live entry cannot be deleted between the check and the Store.
func (x *XTCP) deleteReusedInodes(listed map[uint64]nsIdentity) {
	x.nsMap.Range(func(key, value interface{}) bool {
		inode, ok := key.(uint64)
		item, okI := value.(netNSitem)
		if !ok || !okI || inode == x.selfNsInode {
			return true
		}
		now, live := listed[inode]
		if !live || now.nsID == 0 {
			return true
		}
		if item.nsID == 0 {
			if item.socketFD >= 0 && item.ctx != nil && item.ctx.Err() == nil {
				item.nsID = now.nsID
				x.nsMap.Store(inode, item)
				x.pC.WithLabelValues("discoverNamespaces", "nsIDFilled", "counter").Inc()
			}
			return true
		}
		if now.nsID != item.nsID {
			x.nsDelete(inode)
			x.pC.WithLabelValues("discoverNamespaces", "inodeReused", "counter").Inc()
		}
		return true
	})
}

// worseStop is the less complete of two stops: a timeout (some namespaces
// unseen) over a cap (all seen, some unreported) over complete.
func worseStop(a, b nsdiscover.ScanStop) nsdiscover.ScanStop {
	switch {
	case a == nsdiscover.ScanTimeout || b == nsdiscover.ScanTimeout:
		return nsdiscover.ScanTimeout
	case a == nsdiscover.ScanCap || b == nsdiscover.ScanCap:
		return nsdiscover.ScanCap
	default:
		return nsdiscover.ScanComplete
	}
}
