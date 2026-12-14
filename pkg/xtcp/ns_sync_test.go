package xtcp

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
)

// Tests for the rules that keep xtcp2's view of the namespaces the kernel's:
// a namespace is only polled through a handle that is that namespace, and a
// namespace no process owns still counts against a quota.

// TestVerifyNsFD: a namespace fd is accepted only when its inode is the one
// discovered. Runs on a real fd (the test's own network namespace).
func TestVerifyNsFD(t *testing.T) {
	fd, err := unix.Open("/proc/self/ns/net", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Skipf("no /proc/self/ns/net: %v", err)
	}
	t.Cleanup(func() { _ = unix.Close(fd) })
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		t.Fatalf("fstat: %v", err)
	}

	tests := []struct {
		description string
		fd          int
		want        uint64
		expected    error // nil, errNsMismatch, or errAny for a syscall error
	}{
		{description: "positive: the fd is the namespace discovered", fd: fd, want: st.Ino, expected: nil},
		{description: "negative: the fd is another namespace (the pid was reused, or the mount replaced)", fd: fd, want: st.Ino + 1, expected: errNsMismatch},
		{description: "negative: a closed or invalid fd cannot be checked", fd: -1, want: st.Ino, expected: errAny},
		{description: "boundary: inode 0 never matches a real namespace", fd: fd, want: 0, expected: errNsMismatch},
		{description: "boundary: the largest inode does not match", fd: fd, want: ^uint64(0), expected: errNsMismatch},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got := verifyNsFD(tt.fd, tt.want)
			switch {
			case tt.expected == nil && got != nil:
				t.Errorf("verifyNsFD = %v, expected nil", got)
			case errors.Is(tt.expected, errAny) && (got == nil || errors.Is(got, errNsMismatch)):
				t.Errorf("verifyNsFD = %v, expected a syscall error", got)
			case errors.Is(tt.expected, errNsMismatch) && !errors.Is(got, errNsMismatch):
				t.Errorf("verifyNsFD = %v, expected errNsMismatch", got)
			}
		})
	}
}

// errAny stands for "some error other than errNsMismatch" in a table.
var errAny = errors.New("any error")

// TestNetNamespaceInstance_entry: a namespace whose entry fails, or lands in
// another namespace, gets no socket and leaves its slot empty, whichever handle
// it was entered by. Without that the socket is opened in xtcp2's own
// namespace and the host's sockets are recorded under this inode.
func TestNetNamespaceInstance_entry(t *testing.T) {
	const ino = uint64(4026533000)
	realFD := func(string, int, uint32) (int, error) {
		return unix.Open("/dev/null", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	}

	tests := []struct {
		description string
		id          nsIdentity
		open        func(string, int, uint32) (int, error)
		setnsErr    error
		verifyErr   error

		expectedStored    bool    // the socket was opened and stored
		expectedEnterErr  float64 // netNamespaceInstance/enter/error
		expectedMismatch  float64 // netNamespaceInstance/enterMismatch/error
		expectedSocketFDs float64 // createWorksAndStore starts: sockets handed on
	}{
		{
			description:    "positive: entered by pid, the socket is opened and the slot kept",
			id:             nsIdentity{inode: ino, pid: 100},
			open:           realFD,
			expectedStored: true, expectedSocketFDs: 1,
		},
		{
			description:    "positive: entered by bind-mount path",
			id:             nsIdentity{inode: ino, path: "/run/netns/a"},
			open:           realFD,
			expectedStored: true, expectedSocketFDs: 1,
		},
		{
			description:      "negative: /proc/<pid>/ns/net cannot be opened (the pid exited): no socket, the slot stays empty",
			id:               nsIdentity{inode: ino, pid: 100},
			open:             func(string, int, uint32) (int, error) { return -1, unix.ENOENT },
			expectedEnterErr: 1,
		},
		{
			description:      "negative: setns into a bind mount fails on every retry: no socket, the slot stays empty",
			id:               nsIdentity{inode: ino, path: "/run/netns/a"},
			open:             realFD,
			setnsErr:         unix.EPERM,
			expectedEnterErr: 1,
		},
		{
			description:      "negative: the pid was reused and its handle is another namespace: no socket, the slot stays empty",
			id:               nsIdentity{inode: ino, pid: 100},
			open:             realFD,
			verifyErr:        errNsMismatch,
			expectedEnterErr: 1, expectedMismatch: 1,
		},
		{
			description:      "corner: the bind-mount path now holds a different namespace",
			id:               nsIdentity{inode: ino, path: "/run/netns/a"},
			open:             realFD,
			verifyErr:        errNsMismatch,
			expectedEnterErr: 1, expectedMismatch: 1,
		},
		{
			description:      "negative: the handle cannot be checked (fstat fails): treated as not this namespace",
			id:               nsIdentity{inode: ino, pid: 100},
			open:             realFD,
			verifyErr:        unix.EBADF,
			expectedEnterErr: 1, expectedMismatch: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			withShortBackoff(t)
			x := newNsExtraFixture(t)
			x.config = &xtcp_config.XtcpConfig{Netlinkers: 0}
			x.Netlinker = func(_ context.Context, _ *sync.WaitGroup, _ *string, _ uint64, _ int, _ uint32) {}

			origSyscalls, origRestore, origVerify := openAndSetnsSyscalls, restoreNsSetns, nsVerify
			openAndSetnsSyscalls = openAndSetnsSyscallsT{
				open:  tt.open,
				setns: func(int, int) error { return tt.setnsErr },
				close: unix.Close,
			}
			restoreNsSetns = func(int, int) error { return nil }
			var verified []uint64
			var mu sync.Mutex
			nsVerify = func(_ int, want uint64) error {
				mu.Lock()
				verified = append(verified, want)
				mu.Unlock()
				return tt.verifyErr
			}
			t.Cleanup(func() { openAndSetnsSyscalls, restoreNsSetns, nsVerify = origSyscalls, origRestore, origVerify })

			tt.id.name = "ns"
			x.nsAdd(context.Background(), tt.id)

			deadline := time.After(10 * time.Second)
			for {
				v, ok := x.nsMap.Load(ino)
				stored := ok && v.(netNSitem).socketFD >= 0
				ended := counter(x, "netNamespaceInstance", "end", "counter") >= 1
				if stored || ended {
					break
				}
				select {
				case <-deadline:
					t.Fatal("the namespace instance neither stored a socket nor ended")
				case <-time.After(2 * time.Millisecond):
				}
			}

			v, tracked := x.nsMap.Load(ino)
			stored := tracked && v.(netNSitem).socketFD >= 0
			if stored != tt.expectedStored {
				t.Errorf("socket stored = %t, expected %t", stored, tt.expectedStored)
			}
			if !tt.expectedStored && !tracked {
				t.Errorf("the slot was given back: a failed entry keeps it, empty, until the namespace leaves the live set")
			}
			if g := counter(x, "netNamespaceInstance", "abortedNoNamespaceEntry", "count"); g != tt.expectedEnterErr {
				t.Errorf("enter errors = %v, expected %v", g, tt.expectedEnterErr)
			}
			if g := counter(x, "netNamespaceInstance", "enterMismatch", "error"); g != tt.expectedMismatch {
				t.Errorf("enterMismatch = %v, expected %v", g, tt.expectedMismatch)
			}
			if g := counter(x, "createWorksAndStore", "start", "counter"); g != tt.expectedSocketFDs {
				t.Errorf("sockets handed to the netlinkers = %v, expected %v", g, tt.expectedSocketFDs)
			}
			mu.Lock()
			for _, want := range verified {
				if want != ino {
					t.Errorf("verified against inode %d, expected %d", want, ino)
				}
			}
			mu.Unlock()

			if tracked {
				x.nsDelete(ino)
			}
			waitForNsInstanceEnd(t, x, 1)
		})
	}
}

// TestQuotaOwner: what each kind of namespace counts against for
// -maxNetnsPerOwner.
func TestQuotaOwner(t *testing.T) {
	tests := []struct {
		description    string
		id             nsIdentity
		expectedOwner  string
		expectedExempt bool
	}{
		{description: "positive: a namespace with a process counts against that process's owner",
			id: nsIdentity{pid: 100, owner: "/docker/a"}, expectedOwner: "/docker/a"},
		{description: "positive: a process's owner wins over a bind mount and a listns id",
			id: nsIdentity{pid: 100, owner: "/docker/a", path: "/run/netns/a", nsID: 11}, expectedOwner: "/docker/a"},
		{description: "positive: a bind-mounted namespace with no process is exempt (the /proc scan)",
			id: nsIdentity{path: "/run/netns/a"}, expectedExempt: true},
		{description: "positive: a bind-mounted namespace with no process is exempt under listns too",
			id: nsIdentity{path: "/run/netns/a", nsID: 11}, expectedExempt: true},
		{description: "negative: a listed namespace with neither process nor bind mount (held by an fd) shares one owner",
			id: nsIdentity{nsID: 11}, expectedOwner: noProcessOwnerCst},
		{description: "boundary: pid 0 with an owner string set is still not a process",
			id: nsIdentity{pid: 0, owner: "/docker/a", nsID: 11}, expectedOwner: noProcessOwnerCst},
		{description: "boundary: a negative pid is not a process",
			id: nsIdentity{pid: -1, nsID: 11}, expectedOwner: noProcessOwnerCst},
		{description: "corner: no pid, no path, no id (cannot come from a scan) is exempt, as before listns",
			id: nsIdentity{}, expectedExempt: true},
		{description: "corner: a process with an empty owner (root cgroup) counts against the empty owner",
			id: nsIdentity{pid: 100}, expectedOwner: ""},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			owner, exempt := quotaOwner(tt.id)
			if owner != tt.expectedOwner || exempt != tt.expectedExempt {
				t.Errorf("quotaOwner = (%q, %t), expected (%q, %t)", owner, exempt, tt.expectedOwner, tt.expectedExempt)
			}
		})
	}
}

// TestAdmitNamespaces_noProcess: namespaces held only by an fd, which a
// tenant can create without limit, share one owner's quota and so cannot
// fill -maxNetns.
func TestAdmitNamespaces_noProcess(t *testing.T) {
	fdHeld := func(n int, from uint64) []nsIdentity {
		out := make([]nsIdentity, 0, n)
		for i := range n {
			out = append(out, nsIdentity{inode: from + uint64(i), nsID: 100 + uint64(i)})
		}
		return out
	}
	bind := func(inode uint64) nsIdentity { return nsIdentity{inode: inode, nsID: inode, path: "/run/netns/x"} }
	proc := func(pid int, inode uint64, owner string) nsIdentity {
		return nsIdentity{inode: inode, pid: pid, nsID: inode, owner: owner}
	}

	tests := []struct {
		description string
		candidates  []nsIdentity
		owners      map[string]int // tracked per owner
		maxNetns    uint32
		perOwner    uint32

		expected           []uint64 // admitted inodes, in order
		expectedOwnerQuota int
		expectedNoProcess  int // owners[noProcessOwnerCst] afterwards
	}{
		{
			description: "positive: fd-held namespaces under the quota are admitted",
			candidates:  fdHeld(2, 10), owners: map[string]int{}, maxNetns: 100, perOwner: 3,
			expected: []uint64{10, 11}, expectedNoProcess: 2,
		},
		{
			description: "boundary: one below the quota, the next fd-held namespace is admitted",
			candidates:  fdHeld(1, 10), owners: map[string]int{noProcessOwnerCst: 2}, maxNetns: 100, perOwner: 3,
			expected: []uint64{10}, expectedNoProcess: 3,
		},
		{
			description: "boundary: at the quota, the next fd-held namespace is refused",
			candidates:  fdHeld(1, 10), owners: map[string]int{noProcessOwnerCst: 3}, maxNetns: 100, perOwner: 3,
			expected: []uint64{}, expectedOwnerQuota: 1, expectedNoProcess: 3,
		},
		{
			description: "negative: a flood of fd-held namespaces takes one owner's share, not -maxNetns: a container's namespace still gets in",
			candidates:  append(fdHeld(50, 10), proc(9000, 5000, "/docker/a")),
			owners:      map[string]int{}, maxNetns: 20, perOwner: 3,
			expected: []uint64{10, 11, 12, 5000}, expectedOwnerQuota: 47, expectedNoProcess: 3,
		},
		{
			description: "positive: bind-mounted namespaces stay exempt, however many",
			candidates:  []nsIdentity{bind(20), bind(21), bind(22), bind(23)},
			owners:      map[string]int{noProcessOwnerCst: 3}, maxNetns: 100, perOwner: 3,
			expected: []uint64{20, 21, 22, 23}, expectedNoProcess: 3,
		},
		{
			description: "corner: the quota off admits every fd-held namespace and counts none",
			candidates:  fdHeld(5, 10), owners: nil, maxNetns: 100, perOwner: 0,
			expected: []uint64{10, 11, 12, 13, 14},
		},
		{
			description: "corner: fd-held namespaces do not use up a container's quota, nor it theirs",
			candidates:  append(fdHeld(1, 10), proc(9000, 5000, "/docker/a")),
			owners:      map[string]int{"/docker/a": 2, noProcessOwnerCst: 2}, maxNetns: 100, perOwner: 3,
			expected: []uint64{10, 5000}, expectedNoProcess: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			lim := admitLimits{maxNetns: tt.maxNetns, maxPerOwner: tt.perOwner, self: 1}
			admit, drops := admitNamespaces(slices.Clone(tt.candidates), 0, tt.owners, lim, nil)
			got := make([]uint64, 0, len(admit))
			for _, id := range admit {
				got = append(got, id.inode)
			}
			if !slices.Equal(got, tt.expected) {
				t.Errorf("admitted %v, expected %v", got, tt.expected)
			}
			if drops.ownerQuota != tt.expectedOwnerQuota {
				t.Errorf("owner-quota drops = %d, expected %d", drops.ownerQuota, tt.expectedOwnerQuota)
			}
			if g := tt.owners[noProcessOwnerCst]; g != tt.expectedNoProcess {
				t.Errorf("fd-held namespaces counted = %d, expected %d", g, tt.expectedNoProcess)
			}
		})
	}
}

// TestTrackedOwners_noProcess: a tracked fd-held namespace keeps counting
// against the shared owner on later reconciles; exempt ones never count.
func TestTrackedOwners_noProcess(t *testing.T) {
	const self = uint64(1)
	tests := []struct {
		description string
		items       []netNSitem
		expected    map[string]int
	}{
		{
			description: "positive: a namespace with a process counts against its owner",
			items:       []netNSitem{{inode: 10, pid: 100, owner: "/docker/a"}},
			expected:    map[string]int{"/docker/a": 1},
		},
		{
			description: "positive: a tracked fd-held namespace counts against the shared owner",
			items:       []netNSitem{{inode: 10, owner: noProcessOwnerCst, nsID: 11}, {inode: 11, owner: noProcessOwnerCst, nsID: 12}},
			expected:    map[string]int{noProcessOwnerCst: 2},
		},
		{
			description: "negative: a bind-mounted namespace (no pid, no owner) counts against nobody",
			items:       []netNSitem{{inode: 10, nsID: 11}},
			expected:    map[string]int{},
		},
		{
			description: "boundary: nothing tracked",
			items:       nil,
			expected:    map[string]int{},
		},
		{
			description: "corner: xtcp2's own namespace never counts",
			items:       []netNSitem{{inode: self, pid: 1, owner: "/system.slice/xtcp2.service"}},
			expected:    map[string]int{},
		},
		{
			description: "corner: both kinds together are counted apart",
			items:       []netNSitem{{inode: 10, pid: 100, owner: "/docker/a"}, {inode: 11, owner: noProcessOwnerCst}, {inode: 12}},
			expected:    map[string]int{"/docker/a": 1, noProcessOwnerCst: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			x := newNsExtraFixture(t)
			x.selfNsInode = self
			for _, it := range tt.items {
				x.nsMap.Store(it.inode, it)
			}
			got := x.trackedOwners()
			if len(got) != len(tt.expected) {
				t.Errorf("owners = %v, expected %v", got, tt.expected)
			}
			for o, n := range tt.expected {
				if got[o] != n {
					t.Errorf("owner %q = %d, expected %d (all: %v)", o, got[o], n, got)
				}
			}
		})
	}
}
