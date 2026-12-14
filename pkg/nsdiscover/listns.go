package nsdiscover

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// Method C: listns(2) discovery (Linux >= 6.19).
//
// listns returns the ids of the active network namespaces directly, so a
// listing costs O(namespaces) instead of the /proc scan's O(processes). An id
// is opened with open_by_handle_at(FD_NSFS_ROOT), which needs no pid and no
// bind mount, and its inode (xtcp2's namespace key) is read with fstat.
//
// Facts this relies on, measured on Linux 7.3.5 as root in the initial user
// namespace (docs/design-namespace-discovery-and-reconcile.md, Method C):
//
//   - the caller sees every network namespace only with CAP_SYS_ADMIN in the
//     initial user namespace; any other caller sees just the namespaces it is
//     in, with no error. Probe therefore refuses without that capability or
//     outside the initial userns.
//   - "active" means held by a task, an open nsfs fd or an nsfs bind mount. A
//     namespace held only by a socket, or by an open /proc/net file, is NOT
//     listed, and cannot be opened by handle.
//   - a handle opens with ns_type and ns_inum both zero, or both correct; the
//     type alone is refused with ESTALE.
//   - ids are never reused. Inode numbers are, immediately.

// fileidNSFS is the file-handle type of an nsfs handle (the kernel's
// FILEID_NSFS). x/sys/unix does not define it.
const fileidNSFS = 0xf1

// nsfsHandleSize is sizeof(struct nsfs_file_handle): ns_id u64, ns_type u32,
// ns_inum u32.
const nsfsHandleSize = 16

// userNsInitIno is the inode of the initial user namespace
// (PROC_USER_INIT_INO in the kernel's uapi).
const userNsInitIno = 0xEFFFFFFD

// listnsPageSize is how many ids one listns call asks for.
const listnsPageSize = 1024

// eintrRetries bounds the EINTR retries of one syscall.
const eintrRetries = 8

// ErrListnsUnsupported means this kernel has no listns(2) (Linux < 6.19), or a
// seccomp filter hides it.
var ErrListnsUnsupported = errors.New("listns(2) is not supported")

// ErrListnsNotInitUserns means the caller is not in the initial user namespace,
// where listns would silently list only the caller's own namespaces.
var ErrListnsNotInitUserns = errors.New("listns(2) lists every namespace only from the initial user namespace")

// ErrListnsNoCapability means the caller lacks CAP_SYS_ADMIN, without which
// listns would silently list only the caller's own namespaces.
var ErrListnsNoCapability = errors.New("listns(2) lists every namespace only with CAP_SYS_ADMIN")

// ErrListnsIncomplete means the probe's listing did not contain the caller's own
// network namespace, so it cannot be trusted to be complete.
var ErrListnsIncomplete = errors.New("listns(2) did not list the caller's own network namespace")

// ListnsSyscalls is the seam tests swap to fake the kernel.
type ListnsSyscalls struct {
	Listns         func(req *unix.NsIdReq, ids []uint64, flags uint) (int, error)
	OpenByHandleAt func(mountFD int, handle unix.FileHandle, flags int) (int, error)
	Fstat          func(fd int, st *unix.Stat_t) error
	Stat           func(path string, st *unix.Stat_t) error
	Close          func(fd int) error
	// Capget reads the caller's capabilities; data points at the first of
	// two CapUserData (LINUX_CAPABILITY_VERSION_3).
	Capget func(hdr *unix.CapUserHeader, data *unix.CapUserData) error
}

// realListnsSyscalls are the kernel's own.
func realListnsSyscalls() ListnsSyscalls {
	return ListnsSyscalls{
		Listns:         unix.Listns,
		OpenByHandleAt: unix.OpenByHandleAt,
		Fstat:          unix.Fstat,
		Stat:           unix.Stat,
		Close:          unix.Close,
		Capget:         unix.Capget,
	}
}

// ListedNamespace is one network namespace from a listing: its id (unique for
// the life of the system) and its inode.
type ListedNamespace struct {
	ID    uint64
	Inode uint64
}

// Lister lists network namespaces with listns(2). It caches each id's inode,
// so a listing with nothing new is listns calls alone. Not safe for concurrent
// use: xtcp2 calls it only from the reconcile owner.
type Lister struct {
	sys      ListnsSyscalls
	procRoot string
	buf      []uint64
	inodes   map[uint64]uint64   // ns id → inode, for the ids of the last listing
	seen     map[uint64]struct{} // ids of the listing in progress
}

// NewLister returns a Lister over the real syscalls. procRoot is the procfs
// mount Probe reads the caller's own namespaces from.
func NewLister(procRoot string) *Lister {
	return NewListerWith(procRoot, realListnsSyscalls())
}

// NewListerWith is NewLister over sys, for tests.
func NewListerWith(procRoot string, sys ListnsSyscalls) *Lister {
	return &Lister{
		sys:      sys,
		procRoot: procRoot,
		buf:      make([]uint64, listnsPageSize),
		inodes:   make(map[uint64]uint64),
		seen:     make(map[uint64]struct{}),
	}
}

// SetPageSize changes how many ids one listns call asks for (minimum 1). For
// tests and benchmarks; production keeps listnsPageSize.
func (l *Lister) SetPageSize(n int) {
	if n < 1 {
		n = 1
	}
	l.buf = make([]uint64, n)
}

// Probe reports whether List can be trusted on this system: nil when it can.
// It fails with ErrListnsUnsupported on a kernel without listns,
// ErrListnsNoCapability without CAP_SYS_ADMIN, ErrListnsNotInitUserns
// outside the initial user namespace, and
// ErrListnsIncomplete when a listing lacks the caller's own network
// namespace (which also catches a blocked open_by_handle_at, since the
// listing resolves every id's inode through it).
func (l *Lister) Probe() error {
	hdr := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var caps [2]unix.CapUserData
	if err := l.sys.Capget(&hdr, &caps[0]); err != nil {
		return fmt.Errorf("capget: %w", err)
	}
	if caps[0].Effective&(1<<unix.CAP_SYS_ADMIN) == 0 {
		return ErrListnsNoCapability
	}
	var st unix.Stat_t
	if err := l.sys.Stat(l.procRoot+"/self/ns/user", &st); err != nil {
		return fmt.Errorf("stat own user namespace: %w", err)
	}
	if st.Ino != userNsInitIno {
		return ErrListnsNotInitUserns
	}
	if err := l.sys.Stat(l.procRoot+"/self/ns/net", &st); err != nil {
		return fmt.Errorf("stat own network namespace: %w", err)
	}
	self := st.Ino

	found := false
	_, _, err := l.List(ScanLimits{}, func(ns ListedNamespace) {
		if ns.Inode == self {
			found = true
		}
	})
	if err != nil {
		return err
	}
	if !found {
		return ErrListnsIncomplete
	}
	return nil
}

// List calls fn once per active network namespace. skipped counts the ids
// whose inode could not be read (the namespace went away between the listing
// and the open). stop is as for Scanner.ScanLimited:
//
//   - lim.Deadline is checked before each listns call and each open; past it
//     the listing stops (ScanTimeout) and namespaces not yet reported may
//     still be live.
//   - lim.MaxNamespaces bounds the namespaces reported. Past it the listing
//     still pages through every id but reports only ids it already knows and
//     lim.Keep accepts, and opens nothing new (ScanCap).
//
// A non-nil err means the listing failed and nothing reported can be relied
// on; ENOSYS is returned as ErrListnsUnsupported.
func (l *Lister) List(lim ScanLimits, fn func(ListedNamespace)) (skipped int, stop ScanStop, err error) {
	clear(l.seen)
	stop = ScanComplete
	reported := 0
	req := unix.NsIdReq{Size: unix.NS_ID_REQ_SIZE_VER0, Ns_type: unix.NET_NS}

	for {
		if pastDeadline(lim.Deadline) {
			return skipped, ScanTimeout, nil
		}
		n, lerr := l.listns(&req)
		if lerr != nil {
			return skipped, stop, lerr
		}
		for _, id := range l.buf[:n] {
			if _, dup := l.seen[id]; dup || id == 0 {
				continue
			}
			l.seen[id] = struct{}{}

			atCap := lim.MaxNamespaces > 0 && reported >= lim.MaxNamespaces
			inode, known := l.inodes[id]
			switch {
			case known && atCap && (lim.Keep == nil || !lim.Keep(inode)):
				stop = ScanCap
				continue
			case !known && atCap:
				stop = ScanCap
				continue
			case !known:
				if pastDeadline(lim.Deadline) {
					return skipped, ScanTimeout, nil
				}
				var ierr error
				if inode, ierr = l.inodeOf(id); ierr != nil {
					skipped++
					continue
				}
				l.inodes[id] = inode
			}
			reported++
			fn(ListedNamespace{ID: id, Inode: inode})
		}
		// A short page is the end. A full page whose last id does not move
		// the cursor forward would loop forever: stop there too.
		if n < len(l.buf) || l.buf[n-1] <= req.Ns_id {
			break
		}
		req.Ns_id = l.buf[n-1]
	}

	// Every id was seen: forget the ones that have gone.
	for id := range l.inodes {
		if _, ok := l.seen[id]; !ok {
			delete(l.inodes, id)
		}
	}
	return skipped, stop, nil
}

// Open returns an fd for the network namespace id, for setns. The caller
// closes it. ESTALE means the namespace is no longer active.
func (l *Lister) Open(id uint64) (int, error) {
	var fd int
	var err error
	for range eintrRetries {
		fd, err = l.sys.OpenByHandleAt(unix.FD_NSFS_ROOT, NsfsHandle(id), unix.O_RDONLY|unix.O_CLOEXEC)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	if err != nil {
		return -1, err
	}
	return fd, nil
}

// NsfsHandle is the file handle of the namespace id: a struct
// nsfs_file_handle with ns_type and ns_inum zero, which the kernel accepts as
// "any" (a type without an inode is refused).
func NsfsHandle(id uint64) unix.FileHandle {
	b := make([]byte, nsfsHandleSize)
	binary.NativeEndian.PutUint64(b[0:8], id) // a C struct: host byte order
	return unix.NewFileHandle(fileidNSFS, b)
}

// listns is one listns call into l.buf, retrying EINTR.
func (l *Lister) listns(req *unix.NsIdReq) (int, error) {
	var n int
	var err error
	for range eintrRetries {
		n, err = l.sys.Listns(req, l.buf, 0)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	switch {
	case err == nil:
		if n < 0 || n > len(l.buf) {
			return 0, fmt.Errorf("listns returned %d ids for a buffer of %d", n, len(l.buf))
		}
		return n, nil
	case errors.Is(err, unix.ENOSYS):
		return 0, ErrListnsUnsupported
	default:
		return 0, fmt.Errorf("listns: %w", err)
	}
}

// inodeOf opens the namespace id and returns its inode.
func (l *Lister) inodeOf(id uint64) (uint64, error) {
	fd, err := l.Open(id)
	if err != nil {
		return 0, err
	}
	var st unix.Stat_t
	serr := l.sys.Fstat(fd, &st)
	if cerr := l.sys.Close(fd); serr == nil && cerr != nil {
		serr = cerr
	}
	if serr != nil {
		return 0, serr
	}
	return st.Ino, nil
}

func pastDeadline(d time.Time) bool {
	return !d.IsZero() && time.Now().After(d)
}
