package xtcp

import (
	"strconv"
	"time"
)

// Per-namespace coverage lag (#371): pollToDoneDuration is aggregate across
// namespaces, and coverage had no metric at all — the red-team harness
// measured "namespace X's records are N s stale" OUTSIDE the daemon (the
// catcher-side victim_lag_s, rt-11-4/rt-11-8), so an operator could not
// alert on a single degraded namespace hidden behind the fleet.
//
// The gauge answers it directly: xtcp_coverage_lag_seconds{netns=…,
// netns_inode=…} is seconds since that namespace last completed a netlink
// dump, seeded at discovery (a namespace that never dumps shows a lag
// growing from the moment it was tracked, not an invisible absence), marked
// on every netlinker-done, and republished once per completed poll cycle
// (poll_end and poll_timeout — never per loop iteration: a per-iteration
// refresh is O(N²) metric updates over a poll of N namespaces). Both the
// name and the inode label the series (#451 review): two namespaces with
// the same display name are distinct series, and deleting either removes
// only its own. The label set leaves with the entry: forgetCoverage
// (nsDelete) and the refresh's nsMap-absence prune keep label cardinality
// bounded by the mapReconciler population (~maxNetns), never by netns
// churn.
//
// The netns label is the record-stamped best-effort name, the inode when
// there is none — resolved once at seed time so a rename mid-life cannot
// fork the series. The default namespace seeds at socket-open
// (openDefaultNetLinkSocket bypasses nsAdd), discovered namespaces at
// nsAdd's reservation; the earlier clock wins (seed is if-absent).
type coverageEntry struct {
	label      string
	inodeLabel string
	lastDone   time.Time
}

// seedCoverage starts a tracked namespace's coverage clock. nsAdd calls it
// with the discovery moment; createNetlinkersAndStore calls it at socket-open
// so the default namespace (whose socket bypasses nsAdd) gets a series too.
// If-absent: the discovery clock wins when both paths seed the same inode. A
// no-op until InitPromethus (embedded callers without a registry).
func (x *XTCP) seedCoverage(inode uint64, name *string, now time.Time) {
	if x.pCoverageLag == nil {
		return
	}
	x.coverageMu.Lock()
	defer x.coverageMu.Unlock()
	x.coverageInit()
	if _, ok := x.coverageState[inode]; ok {
		return
	}
	x.coverageState[inode] = coverageEntry{
		label:      coverageLabel(inode, name),
		inodeLabel: strconv.FormatUint(inode, 10),
		lastDone:   now,
	}
}

// markCoverageDone records fd's namespace as covered at t — the netlinker
// sent its done signal, so the namespace's dump completed.
func (x *XTCP) markCoverageDone(fd int, t time.Time) {
	if x.pCoverageLag == nil {
		return
	}
	inodeAny, ok := x.fdToNsMap.Load(fd)
	if !ok {
		return // the fd's teardown raced the done signal; nothing to mark
	}
	inode, ok := inodeAny.(uint64)
	if !ok {
		return
	}
	x.coverageMu.Lock()
	defer x.coverageMu.Unlock()
	if entry, ok := x.coverageState[inode]; ok {
		// Keep the seed-time label: a rename mid-life must not fork the series.
		entry.lastDone = t
		x.coverageState[inode] = entry
	}
}

// refreshCoverageLags republishes every tracked namespace's lag and prunes
// entries whose nsMap slot is gone (forgetCoverage usually ran first; this
// catches deletes racing the refresh).
func (x *XTCP) refreshCoverageLags(now time.Time) {
	if x.pCoverageLag == nil {
		return
	}
	x.coverageMu.Lock()
	defer x.coverageMu.Unlock()
	for inode, entry := range x.coverageState {
		if _, ok := x.nsMap.Load(inode); !ok {
			x.pCoverageLag.DeleteLabelValues(entry.label, entry.inodeLabel)
			delete(x.coverageState, inode)
			continue
		}
		x.pCoverageLag.WithLabelValues(entry.label, entry.inodeLabel).Set(now.Sub(entry.lastDone).Seconds())
	}
}

// forgetCoverage removes a torn-down namespace's label and state
// (nsDelete) — without it every add/remove cycle leaves a stale series
// and cardinality rides churn instead of the tracked population.
func (x *XTCP) forgetCoverage(inode uint64) {
	if x.pCoverageLag == nil {
		return
	}
	x.coverageMu.Lock()
	defer x.coverageMu.Unlock()
	if x.coverageState == nil {
		return
	}
	if entry, ok := x.coverageState[inode]; ok {
		x.pCoverageLag.DeleteLabelValues(entry.label, entry.inodeLabel)
		delete(x.coverageState, inode)
	}
}

// coverageInit maps the lazy state; the poller's done path may run before
// any seed on embedded callers. Callers hold coverageMu.
func (x *XTCP) coverageInit() {
	if x.coverageState == nil {
		x.coverageState = make(map[uint64]coverageEntry)
	}
}

// coverageLabel is the gauge identity: the best-effort name each record
// carries, the inode when there is none.
func coverageLabel(inode uint64, name *string) string {
	if name != nil && *name != "" {
		return *name
	}
	return strconv.FormatUint(inode, 10)
}
