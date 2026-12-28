package goip

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/cint"
)

// `ip vrf identify` and `ip vrf pids` (ip/ipvrf.c) read the cgroup2 tree,
// where `ip vrf exec` puts a command in [NETNS-ns/]vrf/NAME.

const (
	// vrfNameMaxCst is the longest name vrf_identify's 32-byte buffer holds.
	vrfNameMaxCst = 31
	// vrfNetnsMaxCst is ipvrf_get_netns's 256-byte buffer, less the 3 it
	// keeps for "-ns" and the NUL.
	vrfNetnsMaxCst = 252
	// commMaxCst is read_cgroup_pids's 32-byte comm.
	commMaxCst = 31
)

// cutBytes is strlcpy into a buffer of n+1 bytes.
func cutBytes(s string, n int) string {
	return s[:min(len(s), n)]
}

// vrfIdentify is ipvrf_identify: goip itself without a pid. A process in no
// VRF prints nothing.
func vrfIdentify(c *runCtx, args []string) error {
	pid := ""
	switch len(args) {
	case 0:
		pid = strconv.Itoa(os.Getpid())
	case 1:
		v, ok := getU32(args[0], 10)
		if !ok {
			return fmt.Errorf("%w: %w", ErrVrfUsage, invargErr("Invalid pid\n", args[0]))
		}
		pid = strconv.FormatInt(int64(cint.Int(v)), 10)
	default:
		return fmt.Errorf("%w: %w", ErrVrfUsage, invargErr("Extra arguments specified\n", args[1]))
	}
	if c.offline {
		return ErrNoReplay
	}
	lines, err := procLinesOf(procDir + "/" + pid + "/cgroup")
	if err != nil {
		return fmt.Errorf("%w: Failed to lookup vrf association: %s", ErrInvalidArgument, errnoText(err))
	}
	name := vrfOfCgroups(lines)
	if name == "" {
		return nil
	}
	_, err = fmt.Fprintln(c.out, name)
	return err
}

// vrfOfCgroups is vrf_identify's search: what follows /vrf/ on the first
// cgroup2 line that has it.
func vrfOfCgroups(lines []string) string {
	for _, l := range lines {
		if !strings.Contains(l, "::/") {
			continue
		}
		if _, name, ok := strings.Cut(l, "/vrf/"); ok {
			return cutBytes(name, vrfNameMaxCst)
		}
	}
	return ""
}

// vrfPids is ipvrf_pids: the processes in every vrf/NAME cgroup of this
// network namespace, each with its command name.
func vrfPids(c *runCtx, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("%w: Invalid arguments", ErrInvalidArgument)
	}
	name := args[0]
	is, err := service.New(c.src, c.nextSeq).IsVRF(c.family, name)
	if err != nil {
		return err
	}
	if !is {
		return fmt.Errorf("%w: Invalid VRF name", ErrInvalidArgument)
	}
	mnt, err := cgroup2Mount()
	if err != nil {
		return err
	}
	netns, err := netnsOfPid("self")
	if err != nil {
		return fmt.Errorf("vrf pids: %w", err)
	}
	if netns != "" {
		netns = cutBytes(netns, vrfNetnsMaxCst) + "-ns"
	}
	return vrfWalk(c, mnt, name, netns)
}

// cgroup2Mount is find_cgroup2_mount: the first cgroup2 in /proc/mounts,
// its path as that file escapes it. ip mounts one when there is none.
func cgroup2Mount() (string, error) {
	lines, err := procLinesOf(procDir + "/mounts")
	if err != nil {
		return "", fmt.Errorf("%w: Failed to open mounts file: %s", ErrInvalidArgument, errnoText(err))
	}
	for _, l := range lines {
		if f := strings.Fields(l); len(f) >= 3 && f[2] == "cgroup2" {
			return f[1], nil
		}
	}
	return "", fmt.Errorf("vrf pids without a cgroup2 mount, which ip would make: %w", ErrNotImplemented)
}

// vrfWalk is recurse_dir: every directory below base, in readdir's order,
// but for those named vrf, whose NAME is read when base is netns's.
func vrfWalk(c *runCtx, base, name, netns string) error {
	entries, err := dirNames(base)
	if err != nil {
		return fmt.Errorf("%w: %s: %s", ErrInvalidArgument, base, errnoText(err))
	}
	for _, e := range entries {
		if e == vrfKeywordCst {
			if netns == "" || base[strings.LastIndexByte(base, '/')+1:] == netns {
				if err := vrfPrintPids(c, base+"/vrf/"+name+"/cgroup.procs"); err != nil {
					return err
				}
			}
			continue
		}
		path := base + "/" + e
		if st, serr := os.Lstat(path); serr != nil || !st.IsDir() {
			continue
		}
		if err := vrfWalk(c, path, name, netns); err != nil {
			return err
		}
	}
	return nil
}

// cgroupProcs is a cgroup.procs file's pids, none when it is not there.
func cgroupProcs(path string) []string {
	pids, err := procLinesOf(path)
	if err != nil {
		return nil
	}
	return pids
}

// vrfPrintPids is read_cgroup_pids.
func vrfPrintPids(c *runCtx, path string) error {
	for _, pid := range cgroupProcs(path) {
		if _, err := fmt.Fprintf(c.out, "%5s  %s\n", pid, commandName(pid)); err != nil {
			return err
		}
	}
	return nil
}

// commandName is get_command_name: the Name line of the process's status.
func commandName(pid string) string {
	lines, err := procLinesOf(procDir + "/" + pid + "/status")
	if err != nil {
		return "<terminated?>"
	}
	for _, l := range lines {
		if _, name, ok := strings.Cut(l, "Name:"); ok {
			return cutBytes(strings.TrimLeft(name, " \t\n\v\f\r"), commMaxCst)
		}
	}
	return ""
}
