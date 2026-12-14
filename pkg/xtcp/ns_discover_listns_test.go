package xtcp

import (
	"context"
	"encoding/binary"
	"errors"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"golang.org/x/sys/unix"
	"google.golang.org/protobuf/types/known/durationpb"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
	"github.com/randomizedcoder/xtcp2/pkg/nsdiscover"
)

// userNsInitInoTest is the initial user namespace's inode (the kernel's
// PROC_USER_INIT_INO), which nsdiscover.Lister.Probe requires.
const userNsInitInoTest = 0xEFFFFFFD

// fakeNsKernel is a listns kernel for xtcp's discovery: id → inode. Opens
// return real fds (/dev/null), because netNamespaceInstance closes the
// namespace fd with a real close.
type fakeNsKernel struct {
	mu      sync.Mutex
	ids     map[uint64]uint64 // listns id → inode
	listErr error
	// listDelay makes each listns call take this long (to outlast a deadline).
	listDelay time.Duration
	openErr   map[uint64]error
	stat      map[string]uint64 // Stat path → inode; nil: every path is ENOENT
	caps      uint32            // the caller's effective capabilities
	fds       map[int]uint64
	lists     int
	opens     int
}

func (k *fakeNsKernel) syscalls() nsdiscover.ListnsSyscalls {
	return nsdiscover.ListnsSyscalls{
		Listns: func(req *unix.NsIdReq, ids []uint64, _ uint) (int, error) {
			k.mu.Lock()
			defer k.mu.Unlock()
			k.lists++
			time.Sleep(k.listDelay)
			if k.listErr != nil {
				return -1, k.listErr
			}
			var all []uint64
			for id := range k.ids {
				if id > req.Ns_id {
					all = append(all, id)
				}
			}
			sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
			return copy(ids, all), nil
		},
		OpenByHandleAt: func(_ int, h unix.FileHandle, _ int) (int, error) {
			k.mu.Lock()
			defer k.mu.Unlock()
			k.opens++
			id := binary.NativeEndian.Uint64(h.Bytes()[0:8])
			if err, ok := k.openErr[id]; ok {
				return -1, err
			}
			if _, ok := k.ids[id]; !ok {
				return -1, unix.ESTALE
			}
			fd, err := unix.Open("/dev/null", unix.O_RDONLY|unix.O_CLOEXEC, 0)
			if err != nil {
				return -1, err
			}
			if k.fds == nil {
				k.fds = make(map[int]uint64)
			}
			k.fds[fd] = id
			return fd, nil
		},
		Fstat: func(fd int, st *unix.Stat_t) error {
			k.mu.Lock()
			defer k.mu.Unlock()
			id, ok := k.fds[fd]
			if !ok {
				return unix.EBADF
			}
			st.Ino = k.ids[id]
			return nil
		},
		Stat: func(path string, st *unix.Stat_t) error {
			ino, ok := k.stat[path]
			if !ok {
				return unix.ENOENT
			}
			st.Ino = ino
			return nil
		},
		Capget: func(_ *unix.CapUserHeader, data *unix.CapUserData) error {
			data.Effective = k.caps
			return nil
		},
		Close: func(fd int) error {
			k.mu.Lock()
			delete(k.fds, fd)
			k.mu.Unlock()
			return unix.Close(fd)
		},
	}
}

// useListns puts x under listns discovery over k, as selectNsDiscovery would.
func useListns(x *XTCP, k *fakeNsKernel) {
	x.nsLister = nsdiscover.NewListerWith("/proc", k.syscalls())
	x.nsListnsActive.Store(true)
	x.nsMethodDecided = true
}

// selfListnsIDCst is the id listSelf lists xtcp2's own namespace under.
const selfListnsIDCst = 1

// listSelf makes k list x's own namespace and x track it, as on a running
// daemon: its threads are in that namespace, and its default socket holds the
// slot. A listing without it is not trusted (discoverByListns). It returns
// the ids to list; listed is not modified.
func listSelf(x *XTCP, listed map[uint64]uint64) map[uint64]uint64 {
	out := make(map[uint64]uint64, len(listed)+1)
	has := false
	for id, ino := range listed {
		out[id] = ino
		has = has || ino == x.selfNsInode
	}
	if !has {
		out[selfListnsIDCst] = x.selfNsInode
	}
	if _, ok := x.nsMap.Load(x.selfNsInode); !ok {
		name := "default"
		x.nsMap.Store(x.selfNsInode, netNSitem{inode: x.selfNsInode, pid: 1, name: &name, cancel: func() {}, socketFD: 5})
	}
	return out
}

type pidNSTest = struct {
	ino    uint64
	cgroup string
}

// trackedNS is a namespace already in nsMap.
type trackedNS struct {
	pid  int
	nsID uint64
}

func storeTracked(x *XTCP, tracked map[uint64]trackedNS) {
	for ino, tr := range tracked {
		_, cancel := context.WithCancel(context.Background())
		name := "tracked"
		x.nsMap.Store(ino, netNSitem{inode: ino, pid: tr.pid, nsID: tr.nsID, name: &name, cancel: cancel, socketFD: 5})
	}
}

func counter(x *XTCP, function, variable, typ string) float64 {
	return testutil.ToFloat64(x.pC.WithLabelValues(function, variable, typ))
}

// TestDiscoverByListns: what one listns discovery returns, and when it runs
// the /proc scan.
func TestDiscoverByListns(t *testing.T) {
	const base = uint64(4026533000)
	const self = uint64(4026531840)
	type want struct {
		pid  int
		nsID uint64
	}

	tests := []struct {
		description string
		listed      map[uint64]uint64 // listns id → inode
		listErr     error
		// selfUnlisted: the listing lacks xtcp2's own namespace. Otherwise it
		// is listed and tracked (listSelf), and left out of the comparison
		// unless expected names it.
		selfUnlisted bool
		pids         map[int]pidNSTest
		tracked      map[uint64]trackedNS
		// scanTimesOut: the listing completes, then the deadline passes
		// before the /proc scan's first check. deadlinePassed: the deadline
		// has passed before the listing starts.
		scanTimesOut   bool
		deadlinePassed bool

		expected                map[uint64]want // inode → identity
		expectedStop            nsdiscover.ScanStop
		expectedProcScanSkipped float64
		expectedFallback        float64
		expectedDeferred        float64
		expectedInodeReused     float64
		expectedDeleted         []uint64
	}{
		{
			description:             "positive: steady state, every listed namespace is tracked, so /proc is not scanned",
			listed:                  map[uint64]uint64{11: base, 12: base + 1},
			pids:                    map[int]pidNSTest{100: {base, ""}, 101: {base + 1, ""}},
			tracked:                 map[uint64]trackedNS{base: {100, 11}, base + 1: {101, 12}},
			expected:                map[uint64]want{base: {0, 11}, base + 1: {0, 12}},
			expectedProcScanSkipped: 1,
		},
		{
			description: "positive: a new namespace with a process gets its pid from the /proc scan",
			listed:      map[uint64]uint64{11: base, 12: base + 1},
			pids:        map[int]pidNSTest{100: {base, ""}, 101: {base + 1, ""}},
			tracked:     map[uint64]trackedNS{base: {100, 11}},
			expected:    map[uint64]want{base: {100, 11}, base + 1: {101, 12}},
		},
		{
			description: "positive: a new namespace with no process is reported pid-less after a complete scan",
			listed:      map[uint64]uint64{11: base, 13: base + 2},
			pids:        map[int]pidNSTest{100: {base, ""}},
			tracked:     map[uint64]trackedNS{base: {100, 11}},
			expected:    map[uint64]want{base: {100, 11}, base + 2: {0, 13}},
		},
		{
			description:      "negative: a failed listing falls back to the /proc scan for this reconcile",
			listed:           map[uint64]uint64{11: base},
			listErr:          unix.EIO,
			pids:             map[int]pidNSTest{100: {base, ""}, 101: {base + 1, ""}},
			expected:         map[uint64]want{base: {100, 0}, base + 1: {101, 0}},
			expectedFallback: 1,
		},
		{
			description:      "negative: listns vanishing at runtime (ENOSYS) also falls back",
			listErr:          unix.ENOSYS,
			pids:             map[int]pidNSTest{100: {base, ""}},
			expected:         map[uint64]want{base: {100, 0}},
			expectedFallback: 1,
		},
		{
			description: "negative: after a scan that timed out, a new namespace it found no pid for is left out",
			listed:      map[uint64]uint64{11: base, 13: base + 2},
			pids: func() map[int]pidNSTest {
				m := map[int]pidNSTest{}
				for i := range 600 {
					m[100+i] = pidNSTest{base + 100 + uint64(i), ""}
				}
				return m
			}(),
			tracked:          map[uint64]trackedNS{base: {100, 11}},
			scanTimesOut:     true,
			expected:         map[uint64]want{base: {0, 11}},
			expectedStop:     nsdiscover.ScanTimeout,
			expectedDeferred: 1,
		},
		{
			description:             "boundary: a deadline passed before the listing reports nothing, so reconcile deletes nothing",
			listed:                  map[uint64]uint64{11: base},
			pids:                    map[int]pidNSTest{100: {base, ""}},
			tracked:                 map[uint64]trackedNS{base: {100, 11}},
			deadlinePassed:          true,
			expected:                map[uint64]want{},
			expectedStop:            nsdiscover.ScanTimeout,
			expectedProcScanSkipped: 1,
		},
		{
			description:      "negative: a listing without xtcp2's own namespace is not the whole set: this reconcile uses the /proc scan",
			listed:           map[uint64]uint64{11: base + 5},
			selfUnlisted:     true,
			pids:             map[int]pidNSTest{100: {base, ""}},
			expected:         map[uint64]want{base: {100, 0}},
			expectedFallback: 1,
		},
		{
			description:      "boundary: an empty listing lacks xtcp2's own namespace too, and is not trusted",
			listed:           map[uint64]uint64{},
			selfUnlisted:     true,
			pids:             map[int]pidNSTest{100: {base, ""}},
			expected:         map[uint64]want{base: {100, 0}},
			expectedFallback: 1,
		},
		{
			description:             "corner: a listing cut short by the deadline is excused for lacking xtcp2's own namespace",
			listed:                  map[uint64]uint64{11: base},
			selfUnlisted:            true,
			pids:                    map[int]pidNSTest{100: {base, ""}},
			tracked:                 map[uint64]trackedNS{base: {100, 11}},
			deadlinePassed:          true,
			expected:                map[uint64]want{},
			expectedStop:            nsdiscover.ScanTimeout,
			expectedProcScanSkipped: 1,
		},
		{
			description:             "boundary: only xtcp2's own namespace is listed",
			listed:                  map[uint64]uint64{7: self},
			tracked:                 map[uint64]trackedNS{self: {1, 0}},
			expected:                map[uint64]want{self: {0, 7}},
			expectedProcScanSkipped: 1,
		},
		{
			description: "corner: a namespace /proc shows but the kernel does not list is not reported",
			listed:      map[uint64]uint64{12: base + 1},
			pids:        map[int]pidNSTest{100: {base, ""}, 101: {base + 1, ""}},
			expected:    map[uint64]want{base + 1: {101, 12}},
		},
		{
			description:         "corner: a tracked inode listed under a new id was reused: the old namespace is deleted, the new one reported",
			listed:              map[uint64]uint64{20: base},
			pids:                map[int]pidNSTest{200: {base, ""}},
			tracked:             map[uint64]trackedNS{base: {100, 11}},
			expected:            map[uint64]want{base: {200, 20}},
			expectedInodeReused: 1,
			expectedDeleted:     []uint64{base},
		},
		{
			description:             "corner: a tracked namespace with no recorded id (added by a fallback scan) is not taken for a reused inode",
			listed:                  map[uint64]uint64{11: base},
			pids:                    map[int]pidNSTest{100: {base, ""}},
			tracked:                 map[uint64]trackedNS{base: {100, 0}},
			expected:                map[uint64]want{base: {0, 11}},
			expectedProcScanSkipped: 1,
		},
		{
			description:             "corner: xtcp2's own namespace is never deleted as a reused inode",
			listed:                  map[uint64]uint64{7: self},
			tracked:                 map[uint64]trackedNS{self: {1, 99}},
			expected:                map[uint64]want{self: {0, 7}},
			expectedProcScanSkipped: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newReconcileTestXTCP(t, procWithCgroups(t, tt.pids))
			x.selfNsInode = self
			storeTracked(x, tt.tracked)
			listed := tt.listed
			if !tt.selfUnlisted {
				listed = listSelf(x, tt.listed)
			}
			k := &fakeNsKernel{ids: listed, listErr: tt.listErr}
			useListns(x, k)

			lim := nsdiscover.ScanLimits{Deadline: time.Now().Add(time.Minute)}
			switch {
			case tt.deadlinePassed:
				lim.Deadline = time.Now().Add(-time.Second)
			case tt.scanTimesOut:
				// Warm the lister's cache so the listing opens nothing (it
				// checks the deadline before each open), then make the one
				// listns call outlast the deadline. The scan checks the
				// deadline every 256 pids; the fake /proc has more.
				if _, _, err := x.nsLister.List(nsdiscover.ScanLimits{}, func(nsdiscover.ListedNamespace) {}); err != nil {
					t.Fatalf("warming the lister: %v", err)
				}
				k.listDelay = 40 * time.Millisecond
				lim.Deadline = time.Now().Add(20 * time.Millisecond)
			}
			got, stop := x.discoverNamespaces(lim)
			if _, named := tt.expected[self]; !named {
				delete(got, self)
			}

			if len(got) != len(tt.expected) {
				t.Errorf("discovered %d namespaces %v, expected %d", len(got), got, len(tt.expected))
			}
			for ino, w := range tt.expected {
				id, ok := got[ino]
				if !ok {
					t.Errorf("inode %d not discovered", ino)
					continue
				}
				if id.pid != w.pid || id.nsID != w.nsID {
					t.Errorf("inode %d: pid=%d nsID=%d, expected pid=%d nsID=%d", ino, id.pid, id.nsID, w.pid, w.nsID)
				}
			}
			if stop != tt.expectedStop {
				t.Errorf("stop = %d, expected %d", stop, tt.expectedStop)
			}
			for name, w := range map[string]float64{
				"procScanSkipped": tt.expectedProcScanSkipped,
				"listnsDeferred":  tt.expectedDeferred,
				"inodeReused":     tt.expectedInodeReused,
			} {
				if g := counter(x, "discoverNamespaces", name, "counter"); g != w {
					t.Errorf("%s = %v, expected %v", name, g, w)
				}
			}
			if g := counter(x, "discoverNamespaces", "listnsFallback", "error"); g != tt.expectedFallback {
				t.Errorf("listnsFallback = %v, expected %v", g, tt.expectedFallback)
			}
			for _, ino := range tt.expectedDeleted {
				if _, ok := x.nsMap.Load(ino); ok {
					t.Errorf("tracked inode %d not deleted", ino)
				}
			}
		})
	}
}

// TestReconcileListns runs whole reconciles under listns discovery.
func TestReconcileListns(t *testing.T) {
	const base = uint64(4026533000)
	const self = uint64(4026531840)
	idA, idB := strings.Repeat("a", 64), strings.Repeat("b", 64)

	tests := []struct {
		description string
		listed      map[uint64]uint64
		openErr     map[uint64]error
		pids        map[int]pidNSTest
		tracked     map[uint64]trackedNS
		maxNetns    uint32
		perOwner    uint32
		// selfUnlisted: the listing lacks xtcp2's own namespace (see
		// TestDiscoverByListns).
		selfUnlisted bool

		expectedDels    int
		expectedStores  int
		expectedDeleted []uint64
		expectedKept    []uint64
		expectedNsIDs   map[uint64]uint64 // added inode → the id it was added with
		// expectedAbandoned are inodes whose instance could not enter: no
		// socket, the slot left empty until a listing drops the namespace.
		expectedAbandoned []uint64
	}{
		{
			description:    "positive: a listed namespace with a process is added with its id and pid",
			listed:         map[uint64]uint64{11: base},
			pids:           map[int]pidNSTest{100: {base, cgroupOf(idA)}},
			maxNetns:       100,
			perOwner:       64,
			expectedStores: 1,
			expectedNsIDs:  map[uint64]uint64{base: 11},
		},
		{
			description:    "positive: a listed namespace with no process (held by a bind mount or an fd) is added",
			listed:         map[uint64]uint64{11: base},
			maxNetns:       100,
			perOwner:       64,
			expectedStores: 1,
			expectedNsIDs:  map[uint64]uint64{base: 11},
		},
		{
			description:     "positive: a tracked namespace the kernel no longer lists is deleted",
			listed:          map[uint64]uint64{11: base},
			pids:            map[int]pidNSTest{100: {base, ""}},
			tracked:         map[uint64]trackedNS{base: {100, 11}, base + 1: {101, 12}},
			maxNetns:        100,
			expectedDels:    1,
			expectedDeleted: []uint64{base + 1},
			expectedKept:    []uint64{base},
		},
		{
			description:     "negative: a namespace no longer listed is deleted even though /proc still shows a pid in it",
			listed:          map[uint64]uint64{},
			pids:            map[int]pidNSTest{100: {base, ""}},
			tracked:         map[uint64]trackedNS{base: {100, 11}},
			maxNetns:        100,
			expectedDels:    1,
			expectedDeleted: []uint64{base},
		},
		{
			description:       "negative: a namespace that dies between the listing and the entry gets no socket; its slot stays empty",
			listed:            map[uint64]uint64{11: base},
			openErr:           map[uint64]error{},
			pids:              map[int]pidNSTest{100: {base, ""}},
			maxNetns:          100,
			expectedStores:    1,
			expectedAbandoned: []uint64{base},
		},
		{
			description: "boundary: an owner at its quota is still refused under listns",
			listed:      map[uint64]uint64{11: base, 12: base + 1, 13: base + 2, 14: base + 3},
			pids: map[int]pidNSTest{
				100: {base, cgroupOf(idA)}, 101: {base + 1, cgroupOf(idA)},
				102: {base + 2, cgroupOf(idA)}, 103: {base + 3, cgroupOf(idB)},
			},
			maxNetns:       100,
			perOwner:       2,
			expectedStores: 3, // two of A's three, and B's one
		},
		{
			description:    "boundary: -maxNetns is still the ceiling under listns (3: xtcp2's own namespace and two more)",
			listed:         map[uint64]uint64{11: base, 12: base + 1, 13: base + 2},
			pids:           map[int]pidNSTest{100: {base, ""}, 101: {base + 1, ""}, 102: {base + 2, ""}},
			maxNetns:       3,
			expectedStores: 2,
		},
		{
			description:  "boundary: xtcp2's own namespace is kept when the listing does not hold it",
			listed:       map[uint64]uint64{},
			selfUnlisted: true,
			tracked:      map[uint64]trackedNS{self: {1, 0}},
			maxNetns:     100,
			expectedKept: []uint64{self},
		},
		{
			description:  "negative: a listing without xtcp2's own namespace deletes nothing it does not list: the /proc scan decides",
			listed:       map[uint64]uint64{},
			selfUnlisted: true,
			pids:         map[int]pidNSTest{100: {base, cgroupOf(idA)}},
			tracked:      map[uint64]trackedNS{base: {100, 11}},
			maxNetns:     100,
			expectedKept: []uint64{base},
		},
		{
			// -maxNetns=1 caps a listing at 4 namespaces reported. Own (id 1)
			// and ids 11-13 fill it; id 99, never listed before, is past it.
			description:  "corner: a namespace a /proc scan admitted (no id) that a capped listing did not reach is not deleted",
			listed:       map[uint64]uint64{11: base, 12: base + 1, 13: base + 2, 14: base + 3, 99: base + 9},
			pids:         map[int]pidNSTest{109: {base + 9, cgroupOf(idA)}},
			tracked:      map[uint64]trackedNS{base + 9: {109, 0}},
			maxNetns:     1,
			expectedKept: []uint64{base + 9, self},
		},
		{
			description:     "negative: the same namespace is deleted once a complete listing does not hold it",
			listed:          map[uint64]uint64{11: base},
			pids:            map[int]pidNSTest{100: {base, cgroupOf(idA)}},
			tracked:         map[uint64]trackedNS{base: {100, 11}, base + 9: {109, 0}},
			maxNetns:        100,
			expectedDels:    1,
			expectedDeleted: []uint64{base + 9},
			expectedKept:    []uint64{base, self},
		},
		{
			description:    "corner: a reused inode is replaced in one reconcile: old deleted, new added under the new id",
			listed:         map[uint64]uint64{20: base},
			pids:           map[int]pidNSTest{200: {base, ""}},
			tracked:        map[uint64]trackedNS{base: {100, 11}},
			maxNetns:       100,
			expectedStores: 1,
			expectedNsIDs:  map[uint64]uint64{base: 20},
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newReconcileTestXTCP(t, procWithCgroups(t, tt.pids))
			x.selfNsInode = self
			x.config.MaxNetns = tt.maxNetns
			x.config.MaxNetnsPerOwner = tt.perOwner
			x.config.ReconcileTimeout = durationpb.New(time.Minute)
			x.pReconcileIncomplete = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "ri"}, []string{"reason"})
			x.pNetnsDropped = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "nd"}, []string{"reason"})
			storeTracked(x, tt.tracked)
			listed := tt.listed
			if !tt.selfUnlisted {
				listed = listSelf(x, tt.listed)
			}
			k := &fakeNsKernel{ids: listed}
			useListns(x, k)

			// The namespace's context is canceled, so each instance stops
			// right after entering (abortedDuringInit), as in
			// TestReconcileLimits.
			fake := openAndSetnsSyscallsT{
				open:  func(string, int, uint32) (int, error) { return -1, unix.ENOENT },
				setns: func(int, int) error { return nil },
				close: unix.Close,
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			var dels, stores int
			withFakeSyscalls(t, fake, func() {
				// "dies between the listing and the entry": the listing has
				// been taken by the time the open is refused.
				if tt.openErr != nil {
					k.mu.Lock()
					k.openErr = map[uint64]error{}
					k.mu.Unlock()
					_, _, _ = x.nsLister.List(nsdiscover.ScanLimits{}, func(nsdiscover.ListedNamespace) {})
					k.mu.Lock()
					for id := range tt.listed {
						k.openErr[id] = unix.ESTALE
					}
					k.mu.Unlock()
				}
				dels, stores = x.reconcile(ctx)
				waitForNsInstanceEnd(t, x, float64(stores))
			})

			if dels != tt.expectedDels {
				t.Errorf("dels = %d, expected %d", dels, tt.expectedDels)
			}
			if stores != tt.expectedStores {
				t.Errorf("stores = %d, expected %d", stores, tt.expectedStores)
			}
			for _, ino := range tt.expectedDeleted {
				if _, ok := x.nsMap.Load(ino); ok {
					t.Errorf("inode %d not deleted", ino)
				}
			}
			for _, ino := range tt.expectedKept {
				if _, ok := x.nsMap.Load(ino); !ok {
					t.Errorf("inode %d deleted", ino)
				}
			}
			for ino, id := range tt.expectedNsIDs {
				v, ok := x.nsMap.Load(ino)
				if !ok {
					t.Errorf("inode %d not tracked", ino)
					continue
				}
				if got := v.(netNSitem).nsID; got != id {
					t.Errorf("inode %d tracked under id %d, expected %d", ino, got, id)
				}
			}
			for _, ino := range tt.expectedAbandoned {
				v, ok := x.nsMap.Load(ino)
				if !ok {
					t.Errorf("inode %d lost its slot after a failed entry", ino)
				} else if fd := v.(netNSitem).socketFD; fd >= 0 {
					t.Errorf("inode %d has socket %d after a failed entry", ino, fd)
				}
				if g := counter(x, "netNamespaceInstance", "abortedNoNamespaceEntry", "count"); g != 1 {
					t.Errorf("enter errors = %v, expected 1", g)
				}
			}
		})
	}
}

// TestSelectNsDiscovery: which method startup selects, and why.
func TestSelectNsDiscovery(t *testing.T) {
	const self = uint64(4026531840)
	const sysAdmin = uint32(1) << unix.CAP_SYS_ADMIN
	initStat := map[string]uint64{"/proc/self/ns/user": userNsInitInoTest, "/proc/self/ns/net": self}

	tests := []struct {
		description    string
		config         string
		selfNsInode    uint64
		caps           uint32
		eventsExport   bool
		localityEvents bool
		kernel         *fakeNsKernel

		expectedListns      bool
		expectedReason      string // substring of the logged reason
		expectedUnavailable float64
		expectedProbed      bool // the kernel was asked at all
	}{
		{
			description: "positive: auto on a kernel with listns selects listns",
			config:      "auto", selfNsInode: self, caps: sysAdmin,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{7: self, 11: 4026533000}, stat: initStat},
			expectedListns: true, expectedReason: nsMethodReasonListnsCst, expectedProbed: true,
		},
		{
			description: "positive: listns asked for and available selects listns with no warning",
			config:      "listns", selfNsInode: self, caps: sysAdmin,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{7: self}, stat: initStat},
			expectedListns: true, expectedReason: nsMethodReasonListnsCst, expectedProbed: true,
		},
		{
			description: "negative: proc configured keeps the /proc scan without asking the kernel",
			config:      "proc", selfNsInode: self, caps: sysAdmin,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{7: self}, stat: initStat},
			expectedReason: nsMethodReasonConfiguredCst,
		},
		{
			description: "negative: a kernel without listns (Linux < 6.19) falls back, silently under auto",
			config:      "auto", selfNsInode: self, caps: sysAdmin,
			kernel:         &fakeNsKernel{listErr: unix.ENOSYS, stat: initStat},
			expectedReason: nsdiscover.ErrListnsUnsupported.Error(), expectedProbed: true,
		},
		{
			description: "negative: listns asked for on a kernel without it falls back and is counted",
			config:      "listns", selfNsInode: self, caps: sysAdmin,
			kernel:         &fakeNsKernel{listErr: unix.ENOSYS, stat: initStat},
			expectedReason: nsdiscover.ErrListnsUnsupported.Error(), expectedUnavailable: 1, expectedProbed: true,
		},
		{
			description: "negative: the events export keeps threads in the namespaces, so the /proc scan is kept",
			config:      "auto", selfNsInode: self, caps: sysAdmin, eventsExport: true,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{7: self}, stat: initStat},
			expectedReason: nsMethodReasonListenersCst,
		},
		{
			description: "negative: the locality listener keeps threads in the namespaces, so the /proc scan is kept",
			config:      "listns", selfNsInode: self, caps: sysAdmin, localityEvents: true,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{7: self}, stat: initStat},
			expectedReason: nsMethodReasonListenersCst, expectedUnavailable: 1,
		},
		{
			description: "negative: without CAP_SYS_ADMIN listns would list only xtcp2's own namespaces",
			config:      "auto", selfNsInode: self, caps: 0,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{7: self}, stat: initStat},
			expectedReason: nsdiscover.ErrListnsNoCapability.Error(),
		},
		{
			description: "negative: outside the initial user namespace the /proc scan is kept",
			config:      "auto", selfNsInode: self, caps: sysAdmin,
			kernel: &fakeNsKernel{ids: map[uint64]uint64{7: self}, stat: map[string]uint64{
				"/proc/self/ns/user": 4026532999, "/proc/self/ns/net": self,
			}},
			expectedReason: nsdiscover.ErrListnsNotInitUserns.Error(), expectedProbed: false,
		},
		{
			description: "boundary: an empty setting behaves as auto",
			config:      "", selfNsInode: self, caps: sysAdmin,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{7: self}, stat: initStat},
			expectedListns: true, expectedReason: nsMethodReasonListnsCst, expectedProbed: true,
		},
		{
			description: "boundary: xtcp2's own namespace inode unknown keeps the /proc scan",
			config:      "auto", selfNsInode: 0, caps: sysAdmin,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{7: self}, stat: initStat},
			expectedReason: nsMethodReasonSelfCst,
		},
		{
			description: "corner: a listing that lacks xtcp2's own namespace is not trusted",
			config:      "auto", selfNsInode: self, caps: sysAdmin,
			kernel:         &fakeNsKernel{ids: map[uint64]uint64{11: 4026533000}, stat: initStat},
			expectedReason: nsdiscover.ErrListnsIncomplete.Error(), expectedProbed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newRunFixture(t)
			x.pGV = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "g"}, promLabels)
			x.config = &xtcp_config.XtcpConfig{NsDiscovery: tt.config, LocalityEventsEnable: tt.localityEvents}
			x.selfNsInode = tt.selfNsInode
			if tt.eventsExport {
				x.eventsExport = &eventsExport{}
			}
			if tt.localityEvents {
				x.locality = &recordingLocality{}
			}
			k := tt.kernel
			k.caps = tt.caps
			origFactory, origRoot := nsListerFactory, procRoot
			procRoot = "/proc"
			nsListerFactory = func(root string) *nsdiscover.Lister { return nsdiscover.NewListerWith(root, k.syscalls()) }
			t.Cleanup(func() { nsListerFactory, procRoot = origFactory, origRoot })

			x.selectNsDiscovery()

			if got := x.nsListnsActive.Load(); got != tt.expectedListns {
				t.Errorf("listns active = %t, expected %t (reason %q)", got, tt.expectedListns, x.nsMethodReason)
			}
			if (x.nsLister != nil) != tt.expectedListns {
				t.Errorf("lister set = %t, expected %t", x.nsLister != nil, tt.expectedListns)
			}
			if !strings.Contains(x.nsMethodReason, tt.expectedReason) {
				t.Errorf("reason = %q, expected it to contain %q", x.nsMethodReason, tt.expectedReason)
			}
			wantListns, wantProc := 0.0, 1.0
			if tt.expectedListns {
				wantListns, wantProc = 1, 0
			}
			if g := testutil.ToFloat64(x.pGV.WithLabelValues("discoverNamespaces", "listns", "gauge")); g != wantListns {
				t.Errorf("listns gauge = %v, expected %v", g, wantListns)
			}
			if g := testutil.ToFloat64(x.pGV.WithLabelValues("discoverNamespaces", "proc", "gauge")); g != wantProc {
				t.Errorf("proc gauge = %v, expected %v", g, wantProc)
			}
			if g := counter(x, "discoverNamespaces", "listnsUnavailable", "error"); g != tt.expectedUnavailable {
				t.Errorf("listnsUnavailable = %v, expected %v", g, tt.expectedUnavailable)
			}
			if probed := k.lists > 0; probed != tt.expectedProbed {
				t.Errorf("kernel listed %d times, expected probed=%t", k.lists, tt.expectedProbed)
			}

			// Decided once: a second call changes nothing, whatever the
			// kernel says now.
			k.listErr = errors.New("must not be asked again")
			lists := k.lists
			x.selectNsDiscovery()
			if k.lists != lists || x.nsListnsActive.Load() != tt.expectedListns {
				t.Errorf("a second selectNsDiscovery re-decided")
			}
		})
	}
}

// TestOpenAndSetNSByID: entering a namespace by its listns id.
func TestOpenAndSetNSByID(t *testing.T) {
	tests := []struct {
		description    string
		noLister       bool
		listed         map[uint64]uint64
		openErr        map[uint64]error
		setnsErr       error
		id             uint64
		expectedFD     bool // true: an fd >= 0 is returned
		expectedSetns  int
		expectedCloses int
		expectedErrVar string // the error counter that rises, "" for none
	}{
		{
			description: "positive: a listed namespace is opened and entered; the caller owns the fd",
			listed:      map[uint64]uint64{11: 4026533000}, id: 11,
			expectedFD: true, expectedSetns: 1,
		},
		{
			description: "negative: a stale id is not entered",
			listed:      map[uint64]uint64{11: 4026533000}, id: 12,
			expectedErrVar: "open",
		},
		{
			description: "negative: an open refused with EPERM is not entered",
			listed:      map[uint64]uint64{11: 4026533000}, openErr: map[uint64]error{11: unix.EPERM}, id: 11,
			expectedErrVar: "open",
		},
		{
			description: "negative: a failed setns closes the fd and is not retried",
			listed:      map[uint64]uint64{11: 4026533000}, setnsErr: unix.EPERM, id: 11,
			expectedSetns: 1, expectedCloses: 1, expectedErrVar: "Setns",
		},
		{
			description: "boundary: with no lister (the /proc scan was selected) nothing is opened",
			noLister:    true, id: 11,
		},
		{
			description: "corner: id zero is never listed, so it is stale",
			listed:      map[uint64]uint64{11: 4026533000}, id: 0,
			expectedErrVar: "open",
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newRunFixture(t)
			k := &fakeNsKernel{ids: tt.listed, openErr: tt.openErr}
			if !tt.noLister {
				useListns(x, k)
			}
			var setnses, closes int
			fake := openAndSetnsSyscallsT{
				open:  func(string, int, uint32) (int, error) { return -1, unix.ENOENT },
				setns: func(int, int) error { setnses++; return tt.setnsErr },
				close: func(fd int) error { closes++; return unix.Close(fd) },
			}
			var fd int
			withFakeSyscalls(t, fake, func() { fd = x.openAndSetNSByID(tt.id) })
			if fd >= 0 {
				_ = unix.Close(fd)
			}
			if (fd >= 0) != tt.expectedFD {
				t.Errorf("fd = %d, expected an fd: %t", fd, tt.expectedFD)
			}
			if !tt.expectedFD && fd != -1 {
				t.Errorf("fd = %d on failure, expected -1", fd)
			}
			if setnses != tt.expectedSetns {
				t.Errorf("setns calls = %d, expected %d", setnses, tt.expectedSetns)
			}
			if closes != tt.expectedCloses {
				t.Errorf("closes = %d, expected %d", closes, tt.expectedCloses)
			}
			for _, v := range []string{"open", "Setns"} {
				want := 0.0
				if v == tt.expectedErrVar {
					want = 1
				}
				if g := counter(x, "openAndSetNSByID", v, "error"); g != want {
					t.Errorf("%s errors = %v, expected %v", v, g, want)
				}
			}
		})
	}
}

// TestNsListnsGiveUp: the switch to the /proc scan happens once, and moves
// the method gauges with it.
func TestNsListnsGiveUp(t *testing.T) {
	tests := []struct {
		description string
		listns      bool
		calls       int

		expectedGiveUps float64
		expectedListns  float64 // the listns gauge after the calls (-1: never set)
	}{
		{description: "positive: listns active, one call switches to the scan", listns: true, calls: 1, expectedGiveUps: 1, expectedListns: 0},
		{description: "negative: already the scan, a call does nothing", listns: false, calls: 1, expectedGiveUps: 0, expectedListns: -1},
		{description: "boundary: no call leaves listns on", listns: true, calls: 0, expectedGiveUps: 0, expectedListns: -1},
		{description: "corner: concurrent failures switch once and count once", listns: true, calls: 8, expectedGiveUps: 1, expectedListns: 0},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newRunFixture(t)
			x.pGV = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "g"}, promLabels)
			x.pGV.WithLabelValues("discoverNamespaces", "listns", "gauge").Set(-1)
			x.nsListnsActive.Store(tt.listns)

			var wg sync.WaitGroup
			for range tt.calls {
				wg.Add(1)
				go func() { defer wg.Done(); x.nsListnsGiveUp("test") }()
			}
			wg.Wait()

			if g := counter(x, "discoverNamespaces", "listnsGiveUp", "error"); g != tt.expectedGiveUps {
				t.Errorf("listnsGiveUp = %v, expected %v", g, tt.expectedGiveUps)
			}
			if want := tt.listns && tt.expectedGiveUps == 0; x.nsListnsActive.Load() != want {
				t.Errorf("nsListnsActive = %t, expected %t", x.nsListnsActive.Load(), want)
			}
			if g := testutil.ToFloat64(x.pGV.WithLabelValues("discoverNamespaces", "listns", "gauge")); g != tt.expectedListns {
				t.Errorf("listns gauge = %v, expected %v", g, tt.expectedListns)
			}
		})
	}
}

// TestDeleteReusedInodesFillsID: a tracked namespace with no listns id takes
// the id it is listed under, but only once its instance has stored its socket
// and while it is live.
func TestDeleteReusedInodesFillsID(t *testing.T) {
	const ino = uint64(4026533000)
	const self = uint64(4026531840)

	tests := []struct {
		description string
		inode       uint64
		trackedID   uint64
		socketFD    int
		canceled    bool
		listedID    uint64 // 0: not listed

		expectedID      uint64
		expectedTracked bool
		expectedFilled  float64
	}{
		{description: "positive: a stored, live nsID-0 entry takes its listed id", inode: ino, trackedID: 0, socketFD: 5, listedID: 11, expectedID: 11, expectedTracked: true, expectedFilled: 1},
		{description: "negative: an entry with the same id is unchanged", inode: ino, trackedID: 11, socketFD: 5, listedID: 11, expectedID: 11, expectedTracked: true},
		{description: "negative: an entry listed under a different id is a reused inode and is deleted", inode: ino, trackedID: 11, socketFD: 5, listedID: 12, expectedTracked: false},
		{description: "boundary: an unlisted nsID-0 entry is left as it is", inode: ino, trackedID: 0, socketFD: 5, listedID: 0, expectedID: 0, expectedTracked: true},
		{description: "corner: a slot whose instance has not stored its socket yet is not filled", inode: ino, trackedID: 0, socketFD: -1, listedID: 11, expectedID: 0, expectedTracked: true},
		{description: "corner: a canceled entry is not filled", inode: ino, trackedID: 0, socketFD: 5, canceled: true, listedID: 11, expectedID: 0, expectedTracked: true},
		{description: "corner: xtcp2's own namespace is never touched", inode: self, trackedID: 0, socketFD: 5, listedID: 11, expectedID: 0, expectedTracked: true},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newRunFixture(t)
			x.selfNsInode = self
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.canceled {
				cancel()
			}
			name := "n"
			x.nsMap.Store(tt.inode, netNSitem{inode: tt.inode, name: &name, ctx: ctx, cancel: cancel, socketFD: tt.socketFD, nsID: tt.trackedID})
			listed := map[uint64]nsIdentity{}
			if tt.listedID != 0 {
				listed[tt.inode] = nsIdentity{inode: tt.inode, nsID: tt.listedID}
			}

			x.deleteReusedInodes(listed)

			v, tracked := x.nsMap.Load(tt.inode)
			if tracked != tt.expectedTracked {
				t.Fatalf("tracked = %t, expected %t", tracked, tt.expectedTracked)
			}
			if tracked {
				if g := v.(netNSitem); g.nsID != tt.expectedID || g.socketFD != tt.socketFD {
					t.Errorf("nsID = %d socketFD = %d, expected %d and %d", g.nsID, g.socketFD, tt.expectedID, tt.socketFD)
				}
			}
			if g := counter(x, "discoverNamespaces", "nsIDFilled", "counter"); g != tt.expectedFilled {
				t.Errorf("nsIDFilled = %v, expected %v", g, tt.expectedFilled)
			}
		})
	}
}

// TestNetNamespaceInstance_leavesUnderListns: under listns discovery the
// instance's thread leaves the namespace once its sockets are open, because a
// thread inside a namespace keeps the kernel listing it.
func TestNetNamespaceInstance_leavesUnderListns(t *testing.T) {
	const ino = uint64(4026533000)

	tests := []struct {
		description string
		listns      bool
		restoreErr  error

		expectedLeft     float64 // leaveNs count
		expectedLeaveErr float64
		expectedTracked  bool    // the slot is still there once set up
		expectedRestores float64 // restoreNs count before the namespace is deleted
		expectedGiveUps  float64 // listnsGiveUp count
	}{
		{
			description:  "positive: under listns the thread leaves as soon as the socket is open and the namespace stays tracked",
			listns:       true,
			expectedLeft: 1, expectedTracked: true, expectedRestores: 1,
		},
		{
			description:     "negative: under the /proc scan the thread stays until the namespace is deleted",
			listns:          false,
			expectedTracked: true,
		},
		{
			description: "corner: a thread that cannot leave keeps the namespace polled and switches discovery to the /proc scan",
			listns:      true, restoreErr: unix.EPERM,
			expectedLeaveErr: 1, expectedTracked: true, expectedGiveUps: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newNsExtraFixture(t)
			x.config = &xtcp_config.XtcpConfig{Netlinkers: 0}
			x.Netlinker = func(_ context.Context, _ *sync.WaitGroup, _ *string, _ uint64, _ int, _ uint32) {}
			k := &fakeNsKernel{ids: map[uint64]uint64{11: ino}}
			x.nsLister = nsdiscover.NewListerWith("/proc", k.syscalls())
			x.nsListnsActive.Store(tt.listns)

			origSyscalls, origRestore := openAndSetnsSyscalls, restoreNsSetns
			openAndSetnsSyscalls = openAndSetnsSyscallsT{
				open:  func(string, int, uint32) (int, error) { return -1, unix.ENOENT },
				setns: func(int, int) error { return nil },
				close: unix.Close,
			}
			restoreNsSetns = func(int, int) error { return tt.restoreErr }
			t.Cleanup(func() { openAndSetnsSyscalls, restoreNsSetns = origSyscalls, origRestore })

			x.nsAdd(context.Background(), nsIdentity{inode: ino, nsID: 11, name: "ns"})

			// Set up means: the socket is stored, or the slot was given up.
			deadline := time.After(5 * time.Second)
			for {
				v, ok := x.nsMap.Load(ino)
				stored := ok && v.(netNSitem).socketFD >= 0
				settled := counter(x, "netNamespaceInstance", "leaveNs", "count")+
					counter(x, "netNamespaceInstance", "leaveNs", "error") >= 1
				if (tt.listns && settled) || (!tt.listns && stored) {
					break
				}
				select {
				case <-deadline:
					t.Fatal("the namespace instance never finished setting up")
				case <-time.After(5 * time.Millisecond):
				}
			}
			if g := counter(x, "discoverNamespaces", "listnsGiveUp", "error"); g != tt.expectedGiveUps {
				t.Errorf("listnsGiveUp = %v, expected %v", g, tt.expectedGiveUps)
			}
			if want := tt.listns && tt.expectedGiveUps == 0; x.nsListnsActive.Load() != want {
				t.Errorf("nsListnsActive = %t, expected %t", x.nsListnsActive.Load(), want)
			}

			if g := counter(x, "netNamespaceInstance", "leaveNs", "count"); g != tt.expectedLeft {
				t.Errorf("leaveNs count = %v, expected %v", g, tt.expectedLeft)
			}
			if g := counter(x, "netNamespaceInstance", "leaveNs", "error"); g != tt.expectedLeaveErr {
				t.Errorf("leaveNs errors = %v, expected %v", g, tt.expectedLeaveErr)
			}
			if g := counter(x, "netNamespaceInstance", "restoreNs", "count"); g != tt.expectedRestores {
				t.Errorf("restores before delete = %v, expected %v", g, tt.expectedRestores)
			}
			if _, tracked := x.nsMap.Load(ino); tracked != tt.expectedTracked {
				t.Errorf("tracked = %t, expected %t", tracked, tt.expectedTracked)
			}

			// Deleting the namespace ends the instance either way, and the
			// thread is restored exactly once in total.
			if tt.expectedTracked {
				x.nsDelete(ino)
			}
			waitForNsInstanceEnd(t, x, 1)
			wantRestores := 1.0
			if tt.restoreErr != nil {
				wantRestores = 0
			}
			if g := counter(x, "netNamespaceInstance", "restoreNs", "count"); g != wantRestores {
				t.Errorf("restores in total = %v, expected %v", g, wantRestores)
			}
		})
	}
}
