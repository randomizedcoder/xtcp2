package xtcp

import (
	"os"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/randomizedcoder/xtcp2/pkg/nsdiscover"
)

// TestMain disables the hard startup capability check for this package's
// tests so NewXTCP / NewNsTestingXTCP (→ Init) run to completion on
// unprivileged CI sandboxes that lack CAP_SYS_ADMIN / CAP_NET_ADMIN.
// The capability logic itself is exercised directly, with the real
// method, in init_capabilities_test.go — the seam only short-circuits
// the Init() startup gate that would otherwise os.Exit the test binary.
func TestMain(m *testing.M) {
	SetCapabilityCheck(func(*XTCP) error { return nil })
	// No test lists the host's namespaces by accident: unless a test installs
	// its own kernel, listns is absent (as on Linux < 6.19) and discovery is
	// the /proc scan over the test's fake /proc.
	nsListerFactory = func(procRoot string) *nsdiscover.Lister {
		return nsdiscover.NewListerWith(procRoot, nsdiscover.ListnsSyscalls{
			Listns:         func(*unix.NsIdReq, []uint64, uint) (int, error) { return -1, unix.ENOSYS },
			OpenByHandleAt: func(int, unix.FileHandle, int) (int, error) { return -1, unix.ENOSYS },
			Fstat:          unix.Fstat,
			Stat:           unix.Stat,
			Close:          unix.Close,
			Capget:         unix.Capget,
		})
	}
	// Tests enter namespaces through fake fds, which have no inode to check.
	// verifyNsFD itself is tested directly.
	nsVerify = func(int, uint64) error { return nil }
	os.Exit(m.Run())
}
