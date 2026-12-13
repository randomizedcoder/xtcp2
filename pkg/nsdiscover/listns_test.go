package nsdiscover

import (
	"encoding/binary"
	"errors"
	"reflect"
	"slices"
	"sort"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// fakeKernel is a listns/open_by_handle_at kernel for the Lister's seam.
type fakeKernel struct {
	// ids are the active namespaces, ascending; inodes maps id → inode
	// (default id*10).
	ids    []uint64
	inodes map[uint64]uint64
	// pages, when set, are returned by successive listns calls regardless of
	// the cursor (the last one repeats), to script a misbehaving kernel.
	pages [][]uint64
	// listnsErrs are returned by successive listns calls before any success.
	listnsErrs []error
	// listnsN, when non-zero, is returned as the id count (a lying kernel).
	listnsN int
	// openErr fails open_by_handle_at for an id; openErrAll fails every open.
	openErr    map[uint64]error
	openErrAll error
	// openEINTR is how many opens fail with EINTR first.
	openEINTR int
	// fstatErr fails fstat for an id.
	fstatErr map[uint64]error
	// stat answers Stat by path; a missing path is ENOENT.
	stat map[string]uint64
	// noSysAdmin drops CAP_SYS_ADMIN from the caller; capgetErr fails capget.
	noSysAdmin bool
	capgetErr  error

	listnsCalls int
	opens       int
	closes      int
	fds         map[int]uint64
	nextFD      int
}

func (k *fakeKernel) inode(id uint64) uint64 {
	if ino, ok := k.inodes[id]; ok {
		return ino
	}
	return id * 10
}

func (k *fakeKernel) syscalls() ListnsSyscalls {
	return ListnsSyscalls{
		Listns: func(req *unix.NsIdReq, ids []uint64, _ uint) (int, error) {
			k.listnsCalls++
			if len(k.listnsErrs) > 0 {
				err := k.listnsErrs[0]
				k.listnsErrs = k.listnsErrs[1:]
				return -1, err
			}
			if k.listnsN != 0 {
				return k.listnsN, nil
			}
			if k.pages != nil {
				i := k.listnsCalls - 1
				if i >= len(k.pages) {
					i = len(k.pages) - 1
				}
				return copy(ids, k.pages[i]), nil
			}
			n := 0
			for _, id := range k.ids {
				if id > req.Ns_id && n < len(ids) {
					ids[n] = id
					n++
				}
			}
			return n, nil
		},
		OpenByHandleAt: func(mountFD int, h unix.FileHandle, _ int) (int, error) {
			k.opens++
			if k.openEINTR > 0 {
				k.openEINTR--
				return -1, unix.EINTR
			}
			if mountFD != unix.FD_NSFS_ROOT || h.Type() != fileidNSFS {
				return -1, unix.EINVAL
			}
			id := binary.NativeEndian.Uint64(h.Bytes()[0:8])
			if k.openErrAll != nil {
				return -1, k.openErrAll
			}
			if err, ok := k.openErr[id]; ok {
				return -1, err
			}
			if !containsID(k.ids, id) && k.pages == nil {
				return -1, unix.ESTALE
			}
			if k.fds == nil {
				k.fds = make(map[int]uint64)
				k.nextFD = 100
			}
			k.nextFD++
			k.fds[k.nextFD] = id
			return k.nextFD, nil
		},
		Fstat: func(fd int, st *unix.Stat_t) error {
			id, ok := k.fds[fd]
			if !ok {
				return unix.EBADF
			}
			if err, ok := k.fstatErr[id]; ok {
				return err
			}
			st.Ino = k.inode(id)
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
			if k.capgetErr != nil {
				return k.capgetErr
			}
			if !k.noSysAdmin {
				data.Effective = 1 << unix.CAP_SYS_ADMIN
			}
			return nil
		},
		Close: func(fd int) error {
			if _, ok := k.fds[fd]; !ok {
				return unix.EBADF
			}
			delete(k.fds, fd)
			k.closes++
			return nil
		},
	}
}

func containsID(ids []uint64, id uint64) bool { return slices.Contains(ids, id) }

func collect(l *Lister, lim ScanLimits) (got []ListedNamespace, skipped int, stop ScanStop, err error) {
	skipped, stop, err = l.List(lim, func(ns ListedNamespace) { got = append(got, ns) })
	sort.Slice(got, func(i, j int) bool { return got[i].ID < got[j].ID })
	return got, skipped, stop, err
}

func listed(ids ...uint64) []ListedNamespace {
	out := make([]ListedNamespace, 0, len(ids))
	for _, id := range ids {
		out = append(out, ListedNamespace{ID: id, Inode: id * 10})
	}
	return out
}

func TestLister_List(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	keep := func(inodes ...uint64) func(uint64) bool {
		return func(ino uint64) bool { return containsID(inodes, ino) }
	}

	tests := []struct {
		description string
		// prior, when set, is the kernel's id set for a first listing that
		// warms the cache; kernel is the state for the measured listing.
		prior    []uint64
		kernel   fakeKernel
		pageSize int
		lim      ScanLimits

		expected            []ListedNamespace
		expectedSkipped     int
		expectedStop        ScanStop
		expectedErr         error // matched with errors.Is; nil: no error
		expectedAnyErr      bool  // an error with no sentinel
		expectedOpens       int   // opens made by the measured listing
		expectedListnsCalls int   // 0: not checked
		expectedCached      []uint64
	}{
		{
			description:         "positive: one page of namespaces is reported with its inodes",
			kernel:              fakeKernel{ids: []uint64{7, 11, 12}},
			expected:            listed(7, 11, 12),
			expectedOpens:       3,
			expectedListnsCalls: 1,
			expectedCached:      []uint64{7, 11, 12},
		},
		{
			description:         "positive: several pages are followed by the last id of each",
			kernel:              fakeKernel{ids: []uint64{1, 2, 3, 4, 5}},
			pageSize:            2,
			expected:            listed(1, 2, 3, 4, 5),
			expectedOpens:       5,
			expectedListnsCalls: 3,
			expectedCached:      []uint64{1, 2, 3, 4, 5},
		},
		{
			description:    "positive: ids already listed are answered from the cache with no open",
			prior:          []uint64{7, 11},
			kernel:         fakeKernel{ids: []uint64{7, 11}},
			expected:       listed(7, 11),
			expectedOpens:  0,
			expectedCached: []uint64{7, 11},
		},
		{
			description:    "positive: only the new id is opened when one is added",
			prior:          []uint64{7, 11},
			kernel:         fakeKernel{ids: []uint64{7, 11, 12}},
			expected:       listed(7, 11, 12),
			expectedOpens:  1,
			expectedCached: []uint64{7, 11, 12},
		},
		{
			description: "negative: ENOSYS is reported as ErrListnsUnsupported",
			kernel:      fakeKernel{listnsErrs: []error{unix.ENOSYS}},
			expectedErr: ErrListnsUnsupported,
		},
		{
			description: "negative: EPERM fails the listing",
			kernel:      fakeKernel{ids: []uint64{7}, listnsErrs: []error{unix.EPERM}},
			expectedErr: unix.EPERM,
		},
		{
			description:         "negative: EINTR is retried and the listing succeeds",
			kernel:              fakeKernel{ids: []uint64{7}, listnsErrs: []error{unix.EINTR, unix.EINTR}},
			expected:            listed(7),
			expectedOpens:       1,
			expectedListnsCalls: 3,
			expectedCached:      []uint64{7},
		},
		{
			description: "negative: EINTR on every retry fails the listing",
			kernel: fakeKernel{ids: []uint64{7}, listnsErrs: []error{
				unix.EINTR, unix.EINTR, unix.EINTR, unix.EINTR, unix.EINTR, unix.EINTR, unix.EINTR, unix.EINTR,
			}},
			expectedErr:         unix.EINTR,
			expectedListnsCalls: eintrRetries,
		},
		{
			description:     "negative: a namespace that dies before its open (ESTALE) is skipped, not an error",
			kernel:          fakeKernel{ids: []uint64{7, 11, 12}, openErr: map[uint64]error{11: unix.ESTALE}},
			expected:        listed(7, 12),
			expectedSkipped: 1,
			expectedOpens:   3,
			expectedCached:  []uint64{7, 12},
		},
		{
			description:     "negative: a namespace whose fstat fails is skipped and its fd closed",
			kernel:          fakeKernel{ids: []uint64{7, 11}, fstatErr: map[uint64]error{7: unix.EIO}},
			expected:        listed(11),
			expectedSkipped: 1,
			expectedOpens:   2,
			expectedCached:  []uint64{11},
		},
		{
			description:    "negative: an open interrupted by EINTR is retried",
			kernel:         fakeKernel{ids: []uint64{7}, openEINTR: 2},
			expected:       listed(7),
			expectedOpens:  3,
			expectedCached: []uint64{7},
		},
		{
			description:         "boundary: no namespaces at all",
			kernel:              fakeKernel{},
			expectedListnsCalls: 1,
		},
		{
			description:         "boundary: exactly one full page needs a second call to find the end",
			kernel:              fakeKernel{ids: []uint64{1, 2, 3}},
			pageSize:            3,
			expected:            listed(1, 2, 3),
			expectedOpens:       3,
			expectedListnsCalls: 2,
			expectedCached:      []uint64{1, 2, 3},
		},
		{
			description:         "boundary: a page size of one still lists everything",
			kernel:              fakeKernel{ids: []uint64{1, 2, 3}},
			pageSize:            1,
			expected:            listed(1, 2, 3),
			expectedOpens:       3,
			expectedListnsCalls: 4,
			expectedCached:      []uint64{1, 2, 3},
		},
		{
			description:    "boundary: an id that disappears is dropped from the cache",
			prior:          []uint64{1, 2, 3},
			kernel:         fakeKernel{ids: []uint64{1, 3}},
			expected:       listed(1, 3),
			expectedOpens:  0,
			expectedCached: []uint64{1, 3},
		},
		{
			description:    "boundary: past MaxNamespaces new ids are neither opened nor reported",
			kernel:         fakeKernel{ids: []uint64{1, 2, 3, 4}},
			lim:            ScanLimits{MaxNamespaces: 2},
			expected:       listed(1, 2),
			expectedStop:   ScanCap,
			expectedOpens:  2,
			expectedCached: []uint64{1, 2},
		},
		{
			description:    "boundary: exactly MaxNamespaces namespaces is a complete listing",
			kernel:         fakeKernel{ids: []uint64{1, 2}},
			lim:            ScanLimits{MaxNamespaces: 2},
			expected:       listed(1, 2),
			expectedStop:   ScanComplete,
			expectedOpens:  2,
			expectedCached: []uint64{1, 2},
		},
		{
			description:    "boundary: past MaxNamespaces a known id that Keep accepts is still reported",
			prior:          []uint64{1, 2, 3, 4},
			kernel:         fakeKernel{ids: []uint64{1, 2, 3, 4}},
			lim:            ScanLimits{MaxNamespaces: 2, Keep: keep(40)},
			expected:       listed(1, 2, 4),
			expectedStop:   ScanCap,
			expectedOpens:  0,
			expectedCached: []uint64{1, 2, 3, 4},
		},
		{
			description:    "boundary: a deadline already passed reports nothing and keeps the cache",
			prior:          []uint64{1, 2},
			kernel:         fakeKernel{ids: []uint64{1}},
			lim:            ScanLimits{Deadline: past},
			expectedStop:   ScanTimeout,
			expectedCached: []uint64{1, 2},
		},
		{
			description:    "corner: an id listed twice across pages is reported once",
			kernel:         fakeKernel{pages: [][]uint64{{1, 2}, {2, 3}, {}}},
			pageSize:       2,
			expected:       listed(1, 2, 3),
			expectedOpens:  3,
			expectedCached: []uint64{1, 2, 3},
		},
		{
			description:    "corner: an id of zero from the kernel is ignored",
			kernel:         fakeKernel{pages: [][]uint64{{0, 5}}},
			expected:       listed(5),
			expectedOpens:  1,
			expectedCached: []uint64{5},
		},
		{
			description:         "corner: a full page that does not advance the cursor ends the listing",
			kernel:              fakeKernel{pages: [][]uint64{{4, 5}, {4, 5}}},
			pageSize:            2,
			expected:            listed(4, 5),
			expectedOpens:       2,
			expectedListnsCalls: 2,
			expectedCached:      []uint64{4, 5},
		},
		{
			description:    "corner: an inode reused by a new id is reported under the new id only",
			prior:          []uint64{5},
			kernel:         fakeKernel{ids: []uint64{6}, inodes: map[uint64]uint64{6: 50}},
			expected:       []ListedNamespace{{ID: 6, Inode: 50}},
			expectedOpens:  1,
			expectedCached: []uint64{6},
		},
		{
			description:    "corner: a kernel claiming more ids than the buffer holds fails the listing",
			kernel:         fakeKernel{listnsN: listnsPageSize + 1},
			expectedAnyErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			k := tt.kernel
			l := NewListerWith("/proc", k.syscalls())
			if tt.pageSize > 0 {
				l.SetPageSize(tt.pageSize)
			}
			if tt.prior != nil {
				now := k
				k = fakeKernel{ids: tt.prior}
				l.sys = k.syscalls()
				if _, _, _, err := collect(l, ScanLimits{}); err != nil {
					t.Fatalf("prior listing: %v", err)
				}
				k = now
				l.sys = k.syscalls()
			}

			got, skipped, stop, err := collect(l, tt.lim)

			switch {
			case tt.expectedErr != nil:
				if !errors.Is(err, tt.expectedErr) {
					t.Fatalf("err = %v, expected %v", err, tt.expectedErr)
				}
			case tt.expectedAnyErr:
				if err == nil {
					t.Fatalf("err = nil, expected an error")
				}
			case err != nil:
				t.Fatalf("err = %v, expected none", err)
			}
			if !reflect.DeepEqual(got, tt.expected) && (len(got) != 0 || len(tt.expected) != 0) {
				t.Errorf("listed = %v, expected %v", got, tt.expected)
			}
			if skipped != tt.expectedSkipped {
				t.Errorf("skipped = %d, expected %d", skipped, tt.expectedSkipped)
			}
			if stop != tt.expectedStop {
				t.Errorf("stop = %d, expected %d", stop, tt.expectedStop)
			}
			if k.opens != tt.expectedOpens {
				t.Errorf("opens = %d, expected %d", k.opens, tt.expectedOpens)
			}
			if tt.expectedListnsCalls != 0 && k.listnsCalls != tt.expectedListnsCalls {
				t.Errorf("listns calls = %d, expected %d", k.listnsCalls, tt.expectedListnsCalls)
			}
			if len(k.fds) != 0 {
				t.Errorf("%d namespace fds left open", len(k.fds))
			}
			var cached []uint64
			for id := range l.inodes {
				cached = append(cached, id)
			}
			slices.Sort(cached)
			if !reflect.DeepEqual(cached, tt.expectedCached) && (len(cached) != 0 || len(tt.expectedCached) != 0) {
				t.Errorf("cached ids = %v, expected %v", cached, tt.expectedCached)
			}
		})
	}
}

func TestLister_Probe(t *testing.T) {
	const selfNet = 70 // inode of id 7
	initStat := map[string]uint64{"/proc/self/ns/user": userNsInitIno, "/proc/self/ns/net": selfNet}

	tests := []struct {
		description    string
		kernel         fakeKernel
		expected       error // matched with errors.Is; nil: the probe passes
		expectedAnyErr bool
	}{
		{
			description: "positive: init userns, listns works and lists the caller's own namespace",
			kernel:      fakeKernel{ids: []uint64{7, 11}, stat: initStat},
		},
		{
			description: "boundary: the caller's own namespace is the only one",
			kernel:      fakeKernel{ids: []uint64{7}, stat: initStat},
		},
		{
			description: "negative: a kernel without listns",
			kernel:      fakeKernel{listnsErrs: []error{unix.ENOSYS}, stat: initStat},
			expected:    ErrListnsUnsupported,
		},
		{
			description: "negative: outside the initial user namespace listns is refused before it is called",
			kernel: fakeKernel{ids: []uint64{7}, stat: map[string]uint64{
				"/proc/self/ns/user": 4026532001, "/proc/self/ns/net": selfNet,
			}},
			expected: ErrListnsNotInitUserns,
		},
		{
			description: "negative: without CAP_SYS_ADMIN listns is refused before it is called",
			kernel:      fakeKernel{ids: []uint64{7}, stat: initStat, noSysAdmin: true},
			expected:    ErrListnsNoCapability,
		},
		{
			description: "negative: capabilities that cannot be read refuse listns",
			kernel:      fakeKernel{ids: []uint64{7}, stat: initStat, capgetErr: unix.EPERM},
			expected:    unix.EPERM,
		},
		{
			description: "negative: a listing without the caller's own namespace is not trusted",
			kernel:      fakeKernel{ids: []uint64{11, 12}, stat: initStat},
			expected:    ErrListnsIncomplete,
		},
		{
			description: "negative: open_by_handle_at blocked (seccomp) leaves the own namespace unresolved",
			kernel:      fakeKernel{ids: []uint64{7, 11}, stat: initStat, openErrAll: unix.EPERM},
			expected:    ErrListnsIncomplete,
		},
		{
			description: "negative: listns refused with EPERM",
			kernel:      fakeKernel{ids: []uint64{7}, stat: initStat, listnsErrs: []error{unix.EPERM}},
			expected:    unix.EPERM,
		},
		{
			description: "corner: no procfs to read the caller's user namespace from",
			kernel:      fakeKernel{ids: []uint64{7}},
			expected:    unix.ENOENT,
		},
		{
			description: "corner: the caller's network namespace cannot be read",
			kernel:      fakeKernel{ids: []uint64{7}, stat: map[string]uint64{"/proc/self/ns/user": userNsInitIno}},
			expected:    unix.ENOENT,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			k := tt.kernel
			err := NewListerWith("/proc", k.syscalls()).Probe()
			if tt.expected == nil {
				if err != nil {
					t.Fatalf("Probe = %v, expected nil", err)
				}
				return
			}
			if !errors.Is(err, tt.expected) {
				t.Fatalf("Probe = %v, expected %v", err, tt.expected)
			}
			refusedEarly := errors.Is(tt.expected, ErrListnsNotInitUserns) || errors.Is(tt.expected, ErrListnsNoCapability)
			if refusedEarly && k.listnsCalls != 0 {
				t.Errorf("listns called %d times after an early refusal, expected 0", k.listnsCalls)
			}
		})
	}
}

func TestLister_Open(t *testing.T) {
	tests := []struct {
		description   string
		kernel        fakeKernel
		id            uint64
		expected      error // nil: an fd is returned
		expectedOpens int
	}{
		{
			description:   "positive: an active namespace opens",
			kernel:        fakeKernel{ids: []uint64{7}},
			id:            7,
			expectedOpens: 1,
		},
		{
			description:   "negative: a namespace that is no longer active is ESTALE",
			kernel:        fakeKernel{ids: []uint64{7}},
			id:            8,
			expected:      unix.ESTALE,
			expectedOpens: 1,
		},
		{
			description:   "boundary: EINTR on all but the last retry still opens",
			kernel:        fakeKernel{ids: []uint64{7}, openEINTR: eintrRetries - 1},
			id:            7,
			expectedOpens: eintrRetries,
		},
		{
			description:   "corner: EINTR on every retry is returned",
			kernel:        fakeKernel{ids: []uint64{7}, openEINTR: eintrRetries},
			id:            7,
			expected:      unix.EINTR,
			expectedOpens: eintrRetries,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			k := tt.kernel
			fd, err := NewListerWith("/proc", k.syscalls()).Open(tt.id)
			if tt.expected == nil {
				if err != nil || fd < 0 {
					t.Fatalf("Open = (%d, %v), expected an fd", fd, err)
				}
			} else if !errors.Is(err, tt.expected) || fd != -1 {
				t.Fatalf("Open = (%d, %v), expected (-1, %v)", fd, err, tt.expected)
			}
			if k.opens != tt.expectedOpens {
				t.Errorf("opens = %d, expected %d", k.opens, tt.expectedOpens)
			}
		})
	}
}

// TestNsfsHandle pins the handle to the kernel's struct nsfs_file_handle
// layout: the bytes below are what name_to_handle_at returns on Linux 7.3 for
// a network namespace, with ns_type and ns_inum zeroed.
func TestNsfsHandle(t *testing.T) {
	tests := []struct {
		description string
		id          uint64
		expected    []byte
	}{
		{
			description: "positive: the initial network namespace (id 7)",
			id:          7,
			expected:    []byte{7, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			description: "positive: the id is little-endian in the first eight bytes",
			id:          0x0102030405060708,
			expected:    []byte{8, 7, 6, 5, 4, 3, 2, 1, 0, 0, 0, 0, 0, 0, 0, 0},
		},
		{
			description: "boundary: id zero",
			id:          0,
			expected:    make([]byte, 16),
		},
		{
			description: "boundary: the largest id",
			id:          ^uint64(0),
			expected:    []byte{255, 255, 255, 255, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0, 0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			h := NsfsHandle(tt.id)
			if h.Type() != 0xf1 {
				t.Errorf("handle type = %#x, expected 0xf1 (FILEID_NSFS)", h.Type())
			}
			if h.Size() != 16 {
				t.Errorf("handle size = %d, expected 16", h.Size())
			}
			if !reflect.DeepEqual(h.Bytes(), tt.expected) {
				t.Errorf("handle bytes = %v, expected %v", h.Bytes(), tt.expected)
			}
		})
	}
}
