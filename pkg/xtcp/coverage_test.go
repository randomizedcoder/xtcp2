package xtcp

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// newCoverageFixture is a poller fixture with the coverage gauge
// registered — the per-namespace series #371 asked for.
func newCoverageFixture(t *testing.T) *XTCP {
	t.Helper()
	x := newPollerFixture(t)
	x.pCoverageLag = promauto.With(prometheus.NewRegistry()).NewGaugeVec(
		prometheus.GaugeOpts{Name: "xtcp_coverage_lag_seconds_test", Help: "test"},
		[]string{"netns"},
	)
	return x
}

// TestCoverageLagGauge pins #371's per-namespace coverage: seeded at add,
// marked on netlinker-done, republished as (now - lastDone) on the poller
// loop, forgotten at teardown — and a never-dumped namespace shows a lag
// growing from discovery, not an invisible absence.
func TestCoverageLagGauge(t *testing.T) {
	x := newCoverageFixture(t)
	tenant := "tenant-a"
	const ino = uint64(4026532001)

	// The tracked namespace: nsMap slot reserved (nsAdd), fd registered
	// (createNetlinkersAndStore), seeded at discovery.
	x.nsMap.Store(ino, netNSitem{inode: ino, name: &tenant, socketFD: 7, cancel: func() {}})
	x.fdToNsMap.Store(7, ino)
	discovery := time.Now().Add(-40 * time.Second)
	x.seedCoverage(ino, &tenant, discovery)

	// The refresh publishes now - lastDone for every tracked namespace.
	x.refreshCoverageLags(discovery.Add(10 * time.Second))
	if got := testutil.ToFloat64(x.pCoverageLag.WithLabelValues(tenant)); got != 10 {
		t.Fatalf("seeded lag = %v, want 10 (40 s since discovery, refreshed 10 s in)", got)
	}

	// A completed dump marks the namespace covered; the lag restarts.
	done := discovery.Add(20 * time.Second)
	x.markCoverageDone(7, done)
	x.refreshCoverageLags(done.Add(5 * time.Second))
	if got := testutil.ToFloat64(x.pCoverageLag.WithLabelValues(tenant)); got != 5 {
		t.Fatalf("post-done lag = %v, want 5 (dump completed 5 s ago)", got)
	}

	// A never-dumped namespace is visible from discovery: its lag grows.
	x.markCoverageDone(7, discovery.Add(25*time.Second)) // last dump here
	x.refreshCoverageLags(discovery.Add(35 * time.Second))
	if got := testutil.ToFloat64(x.pCoverageLag.WithLabelValues(tenant)); got != 10 {
		t.Fatalf("growing lag = %v, want 10 (10 s since the last done)", got)
	}
}

// TestCoverageLagPruneAndForget pins the cardinality bound: the label
// leaves with the entry (nsDelete), and the refresh prunes entries whose
// nsMap slot is gone even when no forget ran.
func TestCoverageLagPruneAndForget(t *testing.T) {
	x := newCoverageFixture(t)
	tenant := "tenant-b"
	const ino = uint64(4026532002)

	x.nsMap.Store(ino, netNSitem{inode: ino, name: &tenant, socketFD: 7, cancel: func() {}})
	x.fdToNsMap.Store(7, ino)
	x.seedCoverage(ino, &tenant, time.Now())
	x.refreshCoverageLags(time.Now())
	if got := testutil.CollectAndCount(x.pCoverageLag); got != 1 {
		t.Fatalf("series = %d after seed, want 1", got)
	}

	// nsDelete forgets: the label and the state are gone.
	x.nsDelete(ino)
	if got := testutil.CollectAndCount(x.pCoverageLag); got != 0 {
		t.Fatalf("series = %d after nsDelete, want 0 (the label left with the entry)", got)
	}
	x.coverageMu.Lock()
	if _, ok := x.coverageState[ino]; ok {
		t.Fatal("coverage state survived nsDelete")
	}
	x.coverageMu.Unlock()

	// The refresh's prune: a stale entry whose nsMap slot vanished without
	// a forget (a delete racing the refresh) is dropped, not leaked.
	x.coverageMu.Lock()
	x.coverageState[ino] = coverageEntry{label: tenant, lastDone: time.Now()}
	x.coverageMu.Unlock()
	x.refreshCoverageLags(time.Now())
	x.coverageMu.Lock()
	_, leaked := x.coverageState[ino]
	x.coverageMu.Unlock()
	if leaked {
		t.Fatal("a pruned inode's state leaked through the refresh")
	}
	if got := testutil.CollectAndCount(x.pCoverageLag); got != 0 {
		t.Fatalf("series = %d after the prune refresh, want 0", got)
	}
}

// TestCoverageLagLabelResolution pins the label identity: the record's
// best-effort name, the inode when there is none — resolved once at seed
// time, so a rename mid-life cannot fork the series.
func TestCoverageLagLabelResolution(t *testing.T) {
	x := newCoverageFixture(t)
	const named, unnamed = uint64(4026532003), uint64(4026532004)
	name := "named-ns"

	x.nsMap.Store(named, netNSitem{inode: named, name: &name, socketFD: 8, cancel: func() {}})
	x.nsMap.Store(unnamed, netNSitem{inode: unnamed, socketFD: 9, cancel: func() {}})
	x.fdToNsMap.Store(8, named)
	x.fdToNsMap.Store(9, unnamed)
	now := time.Now()
	x.seedCoverage(named, &name, now)
	x.seedCoverage(unnamed, nil, now)

	x.refreshCoverageLags(now)
	if got := testutil.ToFloat64(x.pCoverageLag.WithLabelValues(name)); got != 0 {
		t.Fatalf("named label = %v, want 0 (fresh seed)", got)
	}
	if got := testutil.ToFloat64(x.pCoverageLag.WithLabelValues("4026532004")); got != 0 {
		t.Fatalf("inode-fallback label = %v, want 0 (fresh seed)", got)
	}
	if got := testutil.CollectAndCount(x.pCoverageLag); got != 2 {
		t.Fatalf("series = %d, want 2", got)
	}

	// A rename mid-life must not fork the series: the seed-time label holds.
	renamed := "renamed-ns"
	x.nsMap.Store(named, netNSitem{inode: named, name: &renamed, socketFD: 8, cancel: func() {}})
	mark := now.Add(time.Second)
	x.markCoverageDone(8, mark)
	x.refreshCoverageLags(mark)
	if got := testutil.CollectAndCount(x.pCoverageLag); got != 2 {
		t.Fatalf("series = %d after a rename, want 2 (no fork)", got)
	}
	if got := testutil.ToFloat64(x.pCoverageLag.WithLabelValues(name)); got != 0 {
		t.Fatalf("seed-time label = %v after a done, want 0 (just covered)", got)
	}
}

// TestCoverageLagNilRegistry: embedded callers without InitPromethus skip
// every hook — the pDumpDropped nil-guard pattern.
func TestCoverageLagNilRegistry(t *testing.T) {
	x := newPollerFixture(t) // no pCoverageLag
	x.seedCoverage(1, nil, time.Now())
	x.markCoverageDone(0, time.Now())
	x.refreshCoverageLags(time.Now())
	x.forgetCoverage(1)
}
