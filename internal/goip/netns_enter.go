package goip

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// netnsEtcDir is NETNS_ETC_DIR, whose NAME directory holds the files -netns
// binds over /etc.
var netnsEtcDir = "/etc/netns"

// netnsSys is the calls netns_switch makes, a variable so a test can record
// them and fail each one.
var netnsSys = netnsCalls{
	open:    func(path string) (int, error) { return unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0) },
	close:   unix.Close,
	setns:   unix.Setns,
	unshare: unix.Unshare,
	mount: func(source, target, fstype string, flags uintptr) error {
		return unix.Mount(source, target, fstype, flags, "")
	},
	unmount: unix.Unmount,
	statfs:  unix.Statfs,
}

type netnsCalls struct {
	open    func(path string) (int, error)
	close   func(fd int) error
	setns   func(fd, nstype int) error
	unshare func(flags int) error
	mount   func(source, target, fstype string, flags uintptr) error
	unmount func(target string, flags int) error
	statfs  func(path string, st *unix.Statfs_t) error
}

// enterNetns is `ip -netns NAME`: netns_switch (lib/namespace.c). It moves
// the calling thread, which cmd/goip locks to the main goroutine, into the
// named network namespace, and into a mount namespace of its own where /sys
// and /etc are that namespace's. The host's mounts do not change.
//
// A replay reads no kernel, so under GOIP_REPLAY it does nothing.
func enterNetns(name string, errOut io.Writer) error {
	if _, ok := replayPathFromEnv(); ok {
		return nil
	}
	if err := netnsSetns(name); err != nil {
		return err
	}
	if err := netnsSys.unshare(unix.CLONE_NEWNS); err != nil {
		return fmt.Errorf("unshare failed: %s", errnoText(err))
	}
	// No mount below reaches the parent namespace.
	if err := netnsSys.mount("", "/", "none", unix.MS_SLAVE|unix.MS_REC); err != nil {
		return fmt.Errorf("%q failed: %s", "mount --make-rslave /", errnoText(err))
	}
	var flags uintptr
	if netnsSys.unmount("/sys", unix.MNT_DETACH) != nil {
		// A read-only /sys that stays cannot be covered by a writable one.
		var st unix.Statfs_t
		if netnsSys.statfs("/sys", &st) == nil && st.Flags&unix.ST_RDONLY != 0 {
			flags = unix.MS_RDONLY
		}
	}
	if err := netnsSys.mount(name, "/sys", "sysfs", flags); err != nil {
		return fmt.Errorf("mount of /sys failed: %s", errnoText(err))
	}
	return netnsBindEtc(name, errOut)
}

// netnsSetns opens the named namespace and joins it.
func netnsSetns(name string) error {
	fd, err := netnsSys.open(netnsRunDir + "/" + name)
	if err != nil {
		return fmt.Errorf("cannot open network namespace %q: %s", name, errnoText(err))
	}
	err = netnsSys.setns(fd, unix.CLONE_NEWNET)
	cerr := netnsSys.close(fd)
	if err != nil {
		return errors.Join(fmt.Errorf("setting the network namespace %q failed: %s", name, errnoText(err)), cerr)
	}
	return cerr
}

// netnsBindEtc is bind_etc: each file of /etc/netns/NAME bound over /etc's.
// A bind that fails is reported and passed; a name of NAME_MAX bytes or
// more has none.
func netnsBindEtc(name string, errOut io.Writer) error {
	if len(name) >= netnsNameMaxCst {
		return nil
	}
	dir := netnsEtcDir + "/" + name
	for _, f := range dirNamesOrNone(dir) {
		from, to := dir+"/"+f, "/etc/"+f
		if merr := netnsSys.mount(from, to, "none", unix.MS_BIND); merr != nil {
			if _, werr := fmt.Fprintf(errOut, "Bind %s -> %s failed: %s\n", from, to, errnoText(merr)); werr != nil {
				return werr
			}
		}
	}
	return nil
}

// dirNames is a directory's entries in readdir's order.
func dirNames(dir string) ([]string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	names, rerr := f.Readdirnames(-1)
	if err := errors.Join(rerr, f.Close()); err != nil {
		return nil, err
	}
	return names, nil
}

// dirNamesOrNone is dirNames, with a directory that will not open empty, as
// opendir failing is to most of ip's loops.
func dirNamesOrNone(dir string) []string {
	names, err := dirNames(dir)
	if err != nil {
		return nil
	}
	return names
}
