package xtcp

// #386 regression: netNamespaceInstance must ABORT when
// openAndSetNSWithRetries cannot enter the namespace (a negative fd).
// Before the fix it proceeded anyway, opened the diag socket in the
// daemon's OWN netns, and stored it under the tenant's name — every poll
// then dumped the host's sockets as tenant records (rt-5-6's rprivate
// shape: ~8.5k host records under the tenant name, netnsInode = the
// staging file's tmpfs inode; rt-11-12's poisoned /dev/null symlink:
// tenant-named records 15 → 6679 in ~30 s with the listener-port count
// frozen — the discriminator separating misattributed host dumps from a
// tenant's real records).
//
// Legs: (1) the entry never opens (EACCES on a mode-0000 staging file —
// setns is never attempted); (2) every setns retry burns out (a symlink
// to /dev/null opens fine but setns returns EINVAL ten times);
// (3) the nsAdd-reserved slot stays socketFD=-1 and deletes cleanly;
// (4) the control: a healthy entry still gets its socket stored, so the
// guard cannot fire on the happy path.

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// stubRestoreOK points the restoreNsSetns seam at a stub that "succeeds",
// so netNamespaceInstance's deferred UnlockOSThread runs and the calling
// goroutine returns to the scheduler normally. What's under test here is
// the abort, not the tainted-M machinery (ns_thread_leak_test.go owns
// that).
func stubRestoreOK(t *testing.T) {
	t.Helper()
	orig := restoreNsSetns
	restoreNsSetns = func(int, int) error { return nil }
	t.Cleanup(func() { restoreNsSetns = orig })
}

// newAbortFixture is the newTestXTCP fixture plus the maps the
// store/delete assertions need.
func newAbortFixture(t *testing.T) *XTCP {
	t.Helper()
	x := newTestXTCP(t, "null:")
	x.nsMap = &sync.Map{}
	x.fdToNsMap = &sync.Map{}
	return x
}

func abortCount(x *XTCP) float64 {
	return testutil.ToFloat64(
		x.pC.WithLabelValues("netNamespaceInstance", "abortedNoNamespaceEntry", "count"))
}

func storesStarted(x *XTCP) float64 {
	return testutil.ToFloat64(
		x.pC.WithLabelValues("createWorksAndStore", "start", "counter"))
}

func mapSize(m *sync.Map) int {
	n := 0
	m.Range(func(_, _ any) bool { n++; return true })
	return n
}

// assertNothingStored: no collector was created for the namespace — no
// socket was stored anywhere the poller could pick up.
func assertNothingStored(t *testing.T, x *XTCP, inode uint64) {
	t.Helper()
	if _, ok := x.nsMap.Load(inode); ok {
		t.Errorf("nsMap[%d] stored: an aborted instance must not create a collector", inode)
	}
	if n := mapSize(x.fdToNsMap); n != 0 {
		t.Errorf("fdToNsMap has %d entries, want 0 (no socket was stored)", n)
	}
	if got := storesStarted(x); got != 0 {
		t.Errorf("createWorksAndStore start = %v, want 0 (createNetlinkersAndStore must not run)", got)
	}
}

// waitForCounter polls until cond is true or the deadline passes.
func waitForCounter(deadline time.Duration, cond func() bool) bool {
	end := time.Now().Add(deadline)
	for !cond() && time.Now().Before(end) {
		time.Sleep(2 * time.Millisecond)
	}
	return cond()
}

// Leg 1 — the rt-5-6 shape: the entry-point open fails (EACCES on a
// mode-0000 staging file whose nsfs mount never propagated under
// rprivate). setns is never attempted; the instance must abort before
// opening a diag socket in the daemon's own netns.
func TestNetNamespaceInstance_abortsWhenEntryNeverOpens(t *testing.T) {
	x := newAbortFixture(t)
	name := "rt-386-eacces"
	// The staging file's tmpfs inode from the rt-5-6 evidence — the
	// identity the resolver admits even though the nsfs mount never
	// arrived.
	inode := uint64(693622)
	stubRestoreOK(t)

	var setnsCalls atomic.Int32
	withFakeSyscalls(t, openAndSetnsSyscallsT{
		open:  func(string, int, uint32) (int, error) { return -1, syscall.EACCES },
		setns: func(int, int) error { setnsCalls.Add(1); return nil },
		close: func(int) error { return nil },
	}, func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		x.netNamespaceInstance(ctx, cancel, inode, 0, &name, "/run/netns/"+name, 0)
	})

	if got := abortCount(x); got != 1 {
		t.Fatalf("abortedNoNamespaceEntry = %v, want 1 (an EACCES entry must abort the instance)", got)
	}
	if got := setnsCalls.Load(); got != 0 {
		t.Errorf("setns called %d times, want 0 (a failed open must not reach setns)", got)
	}
	assertNothingStored(t, x, inode)
}

// Leg 2 — the rt-11-12 shape: the entry opens (a symlink to /dev/null),
// but setns EINVALs on every one of the ten retries. The retry-exhaustion
// signature (Setns ×10, SetnsAfterRetries ×1) is the operator's detector;
// the abort is the fix.
func TestNetNamespaceInstance_abortsAfterSetnsExhaustion(t *testing.T) {
	x := newAbortFixture(t)
	name := "rt-386-poison"
	inode := uint64(12320015)
	stubRestoreOK(t)
	withShortBackoff(t)

	// A real /dev/null fd: the open succeeds (the poison), the setns into
	// it cannot. The fake close is a no-op — the file's real close is the
	// test's cleanup, so the fd number stays valid if anything reads it.
	nullFile, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	t.Cleanup(func() { _ = nullFile.Close() })

	var opens atomic.Int32
	withFakeSyscalls(t, openAndSetnsSyscallsT{
		open: func(string, int, uint32) (int, error) {
			opens.Add(1)
			return int(nullFile.Fd()), nil
		},
		setns: func(int, int) error { return syscall.EINVAL },
		close: func(int) error { return nil },
	}, func() {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		x.netNamespaceInstance(ctx, cancel, inode, 0, &name, "/run/netns/"+name, 0)
	})

	if got := abortCount(x); got != 1 {
		t.Fatalf("abortedNoNamespaceEntry = %v, want 1 (setns exhaustion must abort the instance)", got)
	}
	if got := opens.Load(); got != maxRetriesCst {
		t.Errorf("open attempts = %d, want %d", got, maxRetriesCst)
	}
	if got := testutil.ToFloat64(x.pC.WithLabelValues("openAndSetNSWithRetries", "Setns", "error")); got != maxRetriesCst {
		t.Errorf("Setns error counter = %v, want %d", got, maxRetriesCst)
	}
	if got := testutil.ToFloat64(x.pC.WithLabelValues("openAndSetNSWithRetries", "SetnsAfterRetries", "error")); got != 1 {
		t.Errorf("SetnsAfterRetries = %v, want 1", got)
	}
	assertNothingStored(t, x, inode)
}

// Leg 3 — the full nsAdd path: the slot nsAdd reserves BEFORE launching
// the goroutine must stay socketFD=-1 when the instance aborts (the
// poller skips -1 slots), and nsDelete must tear it down cleanly — the
// lifecycle reconcile's deleteGone relies on when the poisoned entry
// leaves the live set.
func TestNsAdd_failedEntryKeepsNegOneSlotAndDeletesCleanly(t *testing.T) {
	x := newAbortFixture(t)
	stubRestoreOK(t)
	withShortBackoff(t)

	const inode = uint64(555000111)
	withFakeSyscalls(t, openAndSetnsSyscallsT{
		open:  func(string, int, uint32) (int, error) { return -1, syscall.EACCES },
		setns: func(int, int) error { return nil },
		close: func(int) error { return nil },
	}, func() {
		x.nsAdd(context.Background(), nsIdentity{
			inode: inode, pid: 42, name: "rt-386-slot", path: "/run/netns/rt-386-slot",
		})
		// The goroutine nsAdd launched is async: wait for the abort INSIDE
		// the swap so the instance deterministically reads the fake EACCES
		// open, not a post-restore real one (which would also abort — on
		// ENOENT — but with a different counter signature).
		if !waitForCounter(5*time.Second, func() bool { return abortCount(x) >= 1 }) {
			t.Fatalf("abortedNoNamespaceEntry never fired (instance did not run/abort)")
		}
	})

	v, ok := x.nsMap.Load(inode)
	if !ok {
		t.Fatalf("nsMap[%d] missing: nsAdd must reserve the slot even when the entry fails", inode)
	}
	item, ok := v.(netNSitem)
	if !ok {
		t.Fatalf("nsMap[%d] value is %T, want netNSitem", inode, v)
	}
	if item.socketFD != -1 {
		t.Errorf("slot socketFD = %d, want -1 (no collector may be stored under a failed entry)", item.socketFD)
	}
	if got := storesStarted(x); got != 0 {
		t.Errorf("createWorksAndStore start = %v, want 0", got)
	}

	// The teardown path reconcile's deleteGone takes when the entry leaves
	// the live set: must not panic on the -1 fd and must remove the slot.
	x.nsDelete(inode)
	if _, still := x.nsMap.Load(inode); still {
		t.Errorf("nsMap[%d] still present after nsDelete", inode)
	}
	if got := testutil.ToFloat64(x.pC.WithLabelValues("delete", "delete", "counter")); got != 1 {
		t.Errorf("delete counter = %v, want 1", got)
	}
}

// Control — a healthy entry (open + setns succeed) must still get its
// socket stored and its instance parked in listenNamespace: the guard
// cannot fire on the happy path. The fake open returns a real fd; the
// diag socket is real, bound in the test's own netns.
func TestNetNamespaceInstance_healthyEntryStillStores(t *testing.T) {
	x := newAbortFixture(t)
	name := "rt-386-healthy"
	// An nsfs inode from the rt-5-6 evidence — what a real entry resolves to.
	inode := uint64(4026532340)
	stubRestoreOK(t)

	nullFile, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	t.Cleanup(func() { _ = nullFile.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exited := make(chan struct{})
	withFakeSyscalls(t, openAndSetnsSyscallsT{
		open:  func(string, int, uint32) (int, error) { return int(nullFile.Fd()), nil },
		setns: func(int, int) error { return nil },
		close: func(int) error { return nil },
	}, func() {
		// The goroutine must launch INSIDE the swap AND the swap must outlive
		// the instance's seam use: a bare `go func()` launched here may not be
		// scheduled until after fn returns and withFakeSyscalls has restored
		// the real syscalls — then the instance would ENOENT-abort instead of
		// exercising the healthy path. Park here until the store happened
		// (well past the last seam read: open, then setns).
		go func() {
			x.netNamespaceInstance(ctx, cancel, inode, 1, &name, "/run/netns/"+name, 0)
			close(exited)
		}()
		if !waitForCounter(5*time.Second, func() bool { return storesStarted(x) >= 1 }) {
			t.Fatalf("createWorksAndStore never ran (the healthy path broke)")
		}
	})

	if got := abortCount(x); got != 0 {
		t.Errorf("abortedNoNamespaceEntry = %v, want 0 on the healthy path", got)
	}
	v, ok := x.nsMap.Load(inode)
	if !ok {
		t.Fatalf("nsMap[%d] missing on the healthy path", inode)
	}
	item, ok := v.(netNSitem)
	if !ok {
		t.Fatalf("nsMap[%d] value is %T, want netNSitem", inode, v)
	}
	if item.socketFD < 0 {
		t.Errorf("slot socketFD = %d, want a real fd on the healthy path", item.socketFD)
	}

	// listenNamespace parks the instance on the per-ns ctx; cancel must
	// release it (the deferred closeSocket then closes the real socket).
	cancel()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatalf("instance did not exit after cancel")
	}
}
