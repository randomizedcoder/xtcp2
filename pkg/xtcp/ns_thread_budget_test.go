package xtcp

import (
	"context"
	"syscall"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/protobuf/proto"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
)

// withNetnsThreadBudget pins the daemon's effective SetMaxThreads value for
// one test and restores the previous setting after (package-level seam —
// tests in this package run without -race-unsafe parallelism on it, but the
// restore keeps leaks from crossing tests).
func withNetnsThreadBudget(t *testing.T, maxThreads int) {
	t.Helper()
	prev := netnsThreadBudget.Load()
	SetNetnsThreadBudget(maxThreads)
	t.Cleanup(func() { netnsThreadBudget.Store(prev) })
}

func newThreadBudgetXTCP(t *testing.T, maxNetns uint32, eventsAndLocality bool) *XTCP {
	t.Helper()
	x := newRunFixture(t)
	x.config = &xtcp_config.XtcpConfig{
		Netlinkers: 0, MaxNetns: maxNetns,
		EventsEnable: eventsAndLocality, LocalityEventsEnable: eventsAndLocality,
	}
	return x
}

// TestNetnsThreadCap_derivation: the namespace count the thread budget can
// hold — (threads − 500 headroom) / per-namespace (2, or 3 with
// -eventsEnable + -localityEvents — the second in-namespace events
// listener), never below 1, and the Go default (10,000) when no ceiling was
// recorded. -ioUring does NOT change the count: the ring goroutine replaces
// the syscall receiver (init_netlinkers.go's key dispatch).
func TestNetnsThreadCap_derivation(t *testing.T) {
	tests := []struct {
		description       string
		maxThreads        int  // 0 = unset → Go default
		eventsAndLocality bool // -eventsEnable + -localityEvents: the third in-ns thread
		expected          int
	}{
		{"the defaults: 2000 threads, 2 Ms per namespace → 750", 2000, false, 750},
		{"the both-on composition: 3 Ms per namespace → 500 (PR #417 review P2 — 750 was itself a fatal at the floor)", 2000, true, 500},
		{"unset budget → the Go default 10,000 → 4750", 0, false, 4750},
		{"unset budget, both-on → 3166", 0, true, 3166},
		{"a tight budget: 600 threads → 50", 600, false, 50},
		{"a tight budget, both-on: 600 threads → 33", 600, true, 33},
		{"below the headroom: 300 threads → still 1 (the floor never 0)", 300, false, 1},
		{"absurd: 2 threads → 1", 2, false, 1},
		{"a raised ceiling: 8192 threads → 3846", 8192, false, 3846},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			withNetnsThreadBudget(t, tc.maxThreads)
			x := newThreadBudgetXTCP(t, 4096, tc.eventsAndLocality)
			if nsCap, _, _ := x.netnsThreadCap(); nsCap != tc.expected {
				t.Fatalf("netnsThreadCap() = %d, want %d", nsCap, tc.expected)
			}
		})
	}
}

// TestEffectiveMaxNetns: the admission bound is the configured -maxNetns
// unless it sits above the thread budget — then the floor (#389: the 4096
// default exceeds the 2000-thread ceiling, so the configured cap is a
// guaranteed fatal error before it engages). 0 stays 0 (unlimited is an
// explicit operator opt-out).
func TestEffectiveMaxNetns(t *testing.T) {
	tests := []struct {
		description string
		maxNetns    uint32
		maxThreads  int // 0 = unset
		expected    uint32
	}{
		{"the defaults: 4096 configured vs the 2000-thread floor → 750", 4096, 2000, 750},
		{"a configured cap under the floor is kept as-is", 100, 2000, 100},
		{"exactly the floor is kept", 750, 2000, 750},
		{"no ceiling recorded: the Go default's floor (4750) still clamps 4096... no: 4096 < 4750 → kept", 4096, 0, 4096},
		{"a raised ceiling: 4096 under a 10,000-thread budget → kept", 4096, 10000, 4096},
		{"unlimited stays unlimited", 0, 2000, 0},
		{"a floor of 1 still admits the self namespace", 1, 2, 1},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			withNetnsThreadBudget(t, tc.maxThreads)
			x := newThreadBudgetXTCP(t, tc.maxNetns, false)
			if got := x.effectiveMaxNetns(); got != tc.expected {
				t.Fatalf("effectiveMaxNetns() = %d, want %d (configured %d, threads %d)", got, tc.expected, tc.maxNetns, tc.maxThreads)
			}
		})
	}
}

// TestReconcile_admissionStopsAtThreadBudget: the #389 regression guard at
// the reconcile level — 800 live candidates with -maxNetns 4096 configured
// and the 2000-thread ceiling recorded: exactly 750 admit (the thread
// budget's floor), the other 50 wait (counted in
// xtcp_netns_dropped_total{reason="max_netns"}), and none of the 50 launch
// a collector. Pre-fix, the same shape admitted past 937 and the process
// died in openAndSetNSWithRetries (fatal error: thread exhaustion).
func TestReconcile_admissionStopsAtThreadBudget(t *testing.T) {
	const base = uint64(4026534000)
	const candidates = 800
	const expected = 750 // (2000 − 500) / 2

	proc := buildProcTreeForXTCP(t, candidates, candidates, base)
	x := newReconcileTestXTCP(t, proc)
	x.config.MaxNetns = 4096 // the shipped default — above the 2000-thread ceiling
	withNetnsThreadBudget(t, 2000)
	x.pNetnsDropped = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "netns_dropped"}, []string{"reason"})

	fake := openAndSetnsSyscallsT{
		open:  func(string, int, uint32) (int, error) { return -1, syscall.ENOENT },
		setns: func(int, int) error { return nil },
		close: func(int) error { return nil },
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // each spawned instance aborts during init

	var dels, stores int
	withFakeSyscalls(t, fake, func() {
		dels, stores = x.reconcile(ctx)
		waitForNsInstanceEnd(t, x, float64(expected))
	})

	if dels != 0 {
		t.Fatalf("reconcile deleted %d namespaces from a full live set", dels)
	}
	if stores != expected {
		t.Fatalf("reconcile admitted %d namespaces, want %d (the thread-budget floor: 2000 threads − 500 headroom, 2 per namespace)", stores, expected)
	}
	if got := testutil.ToFloat64(x.pNetnsDropped.WithLabelValues("max_netns")); got != candidates-expected {
		t.Fatalf("max_netns drops = %v, want %d (the overflow waits, not admits)", got, candidates-expected)
	}
	if n := lenSyncMap(x.nsMap); n != expected {
		t.Fatalf("nsMap holds %d namespaces, want %d", n, expected)
	}
}

// TestReconcile_admissionStopsAtConfiguredCapBelowBudget: the control —
// with -maxNetns under the thread floor, the configured cap still binds
// exactly as before (the floor only ever lowers the bound).
func TestReconcile_admissionStopsAtConfiguredCapBelowBudget(t *testing.T) {
	const base = uint64(4026535000)
	const candidates = 20
	const expected = 7

	proc := buildProcTreeForXTCP(t, candidates, candidates, base)
	x := newReconcileTestXTCP(t, proc)
	x.config.MaxNetns = expected // 7 < 750: the configured cap governs
	withNetnsThreadBudget(t, 2000)
	x.pNetnsDropped = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "netns_dropped"}, []string{"reason"})

	fake := openAndSetnsSyscallsT{
		open:  func(string, int, uint32) (int, error) { return -1, syscall.ENOENT },
		setns: func(int, int) error { return nil },
		close: func(int) error { return nil },
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var dels, stores int
	withFakeSyscalls(t, fake, func() {
		dels, stores = x.reconcile(ctx)
		waitForNsInstanceEnd(t, x, float64(expected))
	})

	if dels != 0 || stores != expected {
		t.Fatalf("reconcile = (%d, %d), want (0, %d)", dels, stores, expected)
	}
	if got := testutil.ToFloat64(x.pNetnsDropped.WithLabelValues("max_netns")); got != candidates-expected {
		t.Fatalf("max_netns drops = %v, want %d", got, candidates-expected)
	}
}

// TestEffectiveMaxNetns_configUnchanged: the floor clamps the admission
// decision only — the configured -maxNetns (which the scan cap, the fd
// warning and the config service read) is not rewritten.
func TestEffectiveMaxNetns_configUnchanged(t *testing.T) {
	withNetnsThreadBudget(t, 2000)
	x := newThreadBudgetXTCP(t, 4096, false)
	before := proto.Clone(x.config).(*xtcp_config.XtcpConfig)
	if got := x.effectiveMaxNetns(); got != 750 {
		t.Fatalf("effectiveMaxNetns() = %d, want 750", got)
	}
	if !proto.Equal(x.config, before) {
		t.Fatalf("effectiveMaxNetns mutated the running config: %v", x.config)
	}
	if x.config.GetMaxNetns() != 4096 {
		t.Fatalf("config MaxNetns = %d, want the configured 4096 (the scan cap and fd warning keep their semantics)", x.config.GetMaxNetns())
	}
}
