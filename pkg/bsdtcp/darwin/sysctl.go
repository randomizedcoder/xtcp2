//go:build darwin

// Package darwin reads the live PCB list and the clock rate on macOS. It is
// the only file in the collector that talks to the kernel; everything else in
// pkg/bsdtcp works on a captured reply on any OS.
package darwin

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp"
)

// Sysctl names.
const (
	// PCBListN is the sysctl that returns every TCP PCB as tagged records.
	PCBListN = "net.inet.tcp.pcblist_n"
	// ClockRateSysctl is kern.clockrate, struct clockinfo.
	ClockRateSysctl = "kern.clockrate"
	// BootSessionUUIDSysctl changes on every boot.
	BootSessionUUIDSysctl = "kern.bootsessionuuid"
	// OSReleaseSysctl is the Darwin kernel version (uname -r), e.g. "27.3.0".
	OSReleaseSysctl = "kern.osrelease"
	// OSProductVersionSysctl is the macOS product version, e.g. "27.3.1".
	OSProductVersionSysctl = "kern.osproductversion"
)

// sysctl(2) constants from <sys/sysctl.h> that x/sys/unix does not export.
const (
	ctlSysctl         = 0 // CTL_SYSCTL
	ctlSysctlName2OID = 3 // CTL_SYSCTL_NAME2OID
)

// ReadLimits bound the sysctl read loop.
const (
	// The PCB list grows between the size query and the read whenever a
	// socket appears; the buffer gets slack so that is the rare case, and
	// doubles on ENOMEM when it happens anyway.
	readSlack      = 1 << 16
	readMaxAttempt = 8
)

// ReadPcbListN reads net.inet.tcp.pcblist_n.
//
// The kernel computes the reply as it copies it out, so a buffer sized to
// the first call's answer can be too small by the time of the second. The
// loop queries the size, over-allocates, and doubles on ENOMEM. A reply that
// is merely 48 bytes long (header and trailer) is a kernel that listed
// nothing; that is reported by the caller, not here, because an idle
// single-user boot looks the same as a privilege refusal at this layer.
func ReadPcbListN() ([]byte, error) {
	oid, err := nameToOID(PCBListN)
	if err != nil {
		return nil, err
	}
	var size uintptr
	if _, _, errno := unix.Syscall6(unix.SYS_SYSCTL,
		uintptr(unsafe.Pointer(&oid[0])), uintptr(len(oid)),
		0, uintptr(unsafe.Pointer(&size)),
		0, 0); errno != 0 {
		return nil, fmt.Errorf("sysctl %s: size: %w", PCBListN, errno)
	}
	capacity := int(size)*2 + readSlack
	for attempt := 0; attempt < readMaxAttempt; attempt++ {
		buf := make([]byte, capacity)
		n := uintptr(capacity)
		_, _, errno := unix.Syscall6(unix.SYS_SYSCTL,
			uintptr(unsafe.Pointer(&oid[0])), uintptr(len(oid)),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)),
			0, 0)
		switch {
		case errno == 0:
			return buf[:n], nil
		case errno == unix.ENOMEM:
			capacity *= 2
		default:
			return nil, fmt.Errorf("sysctl %s: %w", PCBListN, errno)
		}
	}
	return nil, fmt.Errorf("sysctl %s: still growing after %d attempts (last buffer %d bytes)", PCBListN, readMaxAttempt, capacity)
}

// nameToOID resolves a dotted sysctl name to its MIB through
// sysctl.name2oid. The OID of pcblist_n is assigned at kernel build time
// (OID_AUTO), so it has to be looked up by name.
func nameToOID(name string) ([]int32, error) {
	mib := []int32{ctlSysctl, ctlSysctlName2OID}
	oid := make([]int32, 16)
	n := uintptr(len(oid) * 4)
	nm := append([]byte(name), 0)
	_, _, errno := unix.Syscall6(unix.SYS_SYSCTL,
		uintptr(unsafe.Pointer(&mib[0])), uintptr(len(mib)),
		uintptr(unsafe.Pointer(&oid[0])), uintptr(unsafe.Pointer(&n)),
		uintptr(unsafe.Pointer(&nm[0])), uintptr(len(nm)))
	if errno != 0 {
		return nil, fmt.Errorf("sysctl name2oid %s: %w", name, errno)
	}
	if n%4 != 0 || n == 0 {
		return nil, fmt.Errorf("sysctl name2oid %s: %d-byte OID", name, n)
	}
	return oid[:n/4], nil
}

// ClockRate reads kern.clockrate.
func ClockRate() (bsdtcp.ClockInfo, error) {
	raw, err := unix.SysctlRaw(ClockRateSysctl)
	if err != nil {
		return bsdtcp.ClockInfo{}, fmt.Errorf("sysctl %s: %w", ClockRateSysctl, err)
	}
	ci, err := bsdtcp.ParseClockInfo(raw)
	if err != nil {
		return bsdtcp.ClockInfo{}, fmt.Errorf("sysctl %s: %w", ClockRateSysctl, err)
	}
	return ci, nil
}

// Host is the host metadata a poll stamps into its records.
type Host struct {
	KernelVersion string // kern.osrelease, e.g. 27.3.0
	OSVersion     string // kern.osproductversion, e.g. 27.3.1
	BootSession   string // kern.bootsessionuuid, changes every boot
	Hostname      string
}

// ReadHost reads the kernel and boot identity.
func ReadHost() (Host, error) {
	var h Host
	var err error
	if h.KernelVersion, err = unix.Sysctl(OSReleaseSysctl); err != nil {
		return h, fmt.Errorf("sysctl %s: %w", OSReleaseSysctl, err)
	}
	if h.OSVersion, err = unix.Sysctl(OSProductVersionSysctl); err != nil {
		return h, fmt.Errorf("sysctl %s: %w", OSProductVersionSysctl, err)
	}
	if h.BootSession, err = unix.Sysctl(BootSessionUUIDSysctl); err != nil {
		return h, fmt.Errorf("sysctl %s: %w", BootSessionUUIDSysctl, err)
	}
	h.Hostname, err = unix.Sysctl("kern.hostname")
	if err != nil {
		return h, fmt.Errorf("sysctl kern.hostname: %w", err)
	}
	return h, nil
}

// UptimeMS reads CLOCK_UPTIME_RAW in whole milliseconds, truncated to 32
// bits: the kernel's tcp_now. XNU stamps every TCP timer deadline in
// xtcpcb_n from tcp_now = microuptime(), in milliseconds
// (TCP_RETRANSHZ), so a deadline compared with a value read here, right
// after the PCB list arrived, gives the time left on it.
func UptimeMS() (uint32, error) {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_UPTIME_RAW, &ts); err != nil {
		return 0, fmt.Errorf("clock_gettime(CLOCK_UPTIME_RAW): %w", err)
	}
	return uint32(ts.Sec*1000 + ts.Nsec/1_000_000), nil
}
