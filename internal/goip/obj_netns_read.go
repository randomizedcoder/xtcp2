package goip

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"golang.org/x/sys/unix"
)

// The netns verbs that read NETNS_RUN_DIR and /proc: list, identify, pids,
// cookie and monitor.

// procDir is /proc, a variable so the tests can point it at a directory.
var procDir = "/proc"

// nsGetID is NS_GET_ID on a namespace's descriptor. A test replaces it.
var nsGetID = func(fd int) (uint64, error) {
	n, err := unix.IoctlGetInt(fd, unix.NS_GET_ID)
	return uint64(n), err
}

// netnsCookie is netns_get_cookie: NS_GET_ID on the namespace file. A test
// replaces it.
var netnsCookie = func(path string) (cookie uint64, ok bool) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return 0, false
	}
	cookie, err = nsGetID(fd)
	err = errors.Join(err, unix.Close(fd))
	return cookie, err == nil
}

// netnsList is netns_list: each name in directory order, its nsid when this
// namespace has given it one, and its cookie. Its arguments are ignored (BT10). No
// directory is no output, not even -j's array.
func netnsList(c *runCtx) error {
	svc := service.New(c.src, c.nextSeq)
	c.netnsNameMap(svc)
	names := dirNamesOrNone(netnsRunDir)
	if names == nil {
		return nil
	}
	views := make([]render.NetnsView, len(names))
	for i, name := range names {
		views[i].Name, views[i].Details = name, c.showDetails > 0
		path := filepath.Join(netnsRunDir, name)
		if id, ok := netnsNsid(svc, path); ok && id >= 0 {
			views[i].ID = &id
		}
		if cookie, ok := netnsCookie(path); ok {
			views[i].Cookie = &cookie
		}
	}
	return writeViews(c, views)
}

// nsFile is what identifies a namespace: its file's device and inode.
type nsFile struct {
	dev, ino uint64
}

// statNsFile is stat(2) on a namespace file.
func statNsFile(path string) (nsFile, error) {
	var st unix.Stat_t
	if err := unix.Stat(path, &st); err != nil {
		return nsFile{}, err
	}
	return nsFile{dev: st.Dev, ino: st.Ino}, nil
}

// openNsFile is ip's open(2) and fstat(2) of the namespace asked about,
// which unlike stat need read access.
func openNsFile(path string) (nsFile, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		return nsFile{}, fmt.Errorf("%w: Cannot open network namespace: %s", ErrInvalidArgument, errnoText(err))
	}
	var st unix.Stat_t
	err = unix.Fstat(fd, &st)
	cerr := unix.Close(fd)
	if err != nil {
		return nsFile{}, errors.Join(fmt.Errorf("%w: Stat of netns failed: %s", ErrInvalidArgument, errnoText(err)), cerr)
	}
	return nsFile{dev: st.Dev, ino: st.Ino}, cerr
}

// netnsOfPid is netns_identify_pid: the last name in the directory that is
// pid's namespace, "" for none.
func netnsOfPid(pid string) (string, error) {
	ns, err := openNsFile(procDir + "/" + pid + "/ns/net")
	if err != nil {
		return "", err
	}
	names, err := netnsNames()
	switch {
	case errors.Is(err, unix.ENOENT):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("%w: Failed to open directory %s:%s", ErrInvalidArgument, netnsRunDir, errnoText(err))
	}
	found := ""
	for _, name := range names {
		if got, serr := statNsFile(filepath.Join(netnsRunDir, name)); serr == nil && got == ns {
			found = name
		}
	}
	return found, nil
}

// isPid is is_pid: digits only.
func isPid(s string) bool {
	return strings.Trim(s, "0123456789") == ""
}

// errNetnsExtraArgs is identify's and pids' refusal of a second word.
var errNetnsExtraArgs = fmt.Errorf("%w: extra arguments specified", ErrInvalidArgument)

// netnsIdentify is netns_identify: goip itself without a pid. A namespace
// with no name prints an empty line.
func netnsIdentify(c *runCtx, args []string) error {
	pid := "self"
	switch {
	case len(args) > 1:
		return errNetnsExtraArgs
	case len(args) == 1:
		if pid = args[0]; !isPid(pid) {
			return fmt.Errorf("%w: Specified string '%s' is not a pid", ErrInvalidArgument, pid)
		}
	}
	if c.offline {
		return ErrNoReplay
	}
	name, err := netnsOfPid(pid)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(c.out, name)
	return err
}

// netnsPids is netns_pids: every process in the named namespace, in /proc's
// order. A process that is gone, or that this user may not look at, is left
// out.
func netnsPids(c *runCtx, args []string) error {
	switch {
	case len(args) == 0:
		return fmt.Errorf("%w: No netns name specified", ErrInvalidArgument)
	case len(args) > 1:
		return errNetnsExtraArgs
	}
	if c.offline {
		return ErrNoReplay
	}
	ns, err := openNsFile(netnsRunDir + "/" + args[0])
	if err != nil {
		return err
	}
	pids, err := dirNames(procDir)
	if err != nil {
		return fmt.Errorf("%w: Open of /proc failed: %s", ErrInvalidArgument, errnoText(err))
	}
	for _, pid := range pids {
		if !isPid(pid) {
			continue
		}
		if got, serr := statNsFile(procDir + "/" + pid + "/ns/net"); serr != nil || got != ns {
			continue
		}
		if _, werr := fmt.Fprintln(c.out, pid); werr != nil {
			return werr
		}
	}
	return nil
}

// netnsCookieOf is netns_cookie: the cookie of a namespace by name or pid,
// goip's own without one.
func netnsCookieOf(c *runCtx, args []string) error {
	if len(args) > 1 {
		return errNetnsExtraArgs
	}
	if c.offline {
		return ErrNoReplay
	}
	name := "/proc/self/ns/net"
	var fd int
	var err error
	if len(args) == 1 {
		name = args[0]
		fd, err = netnsGetFd(name)
	} else {
		fd, err = netnsOpen(procDir + "/self/ns/net")
	}
	quoted := "\"" + name + "\""
	if err != nil {
		return fmt.Errorf("%w: Cannot open network namespace %s: %s", ErrInvalidArgument, quoted, errnoText(err))
	}
	cookie, err := nsGetID(fd)
	cerr := unix.Close(fd)
	if err != nil {
		return errors.Join(fmt.Errorf("%w: Cannot get cookie of network namespace %s: %s", ErrInvalidArgument, quoted, errnoText(err)), cerr)
	}
	if cerr != nil {
		return cerr
	}
	return writeViews(c, []render.NetnsCookieView{{Cookie: cookie}})
}

// netnsMonitor is netns_monitor: a line for each file made or removed in
// NETNS_RUN_DIR, until goip is killed. ip makes the directory when it is
// missing; goip changes nothing, so there it fails. Each line is written at
// once, where ip's wait in a buffer when stdout is a pipe (BT7).
func netnsMonitor(c *runCtx) error {
	if c.offline {
		return ErrNoReplay
	}
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		return fmt.Errorf("%w: inotify_init failed: %s", ErrInvalidArgument, errnoText(err))
	}
	err = netnsWatch(fd, c.out)
	return errors.Join(err, unix.Close(fd))
}

// netnsWatch prints fd's events for the directory.
func netnsWatch(fd int, out io.Writer) error {
	if _, err := unix.InotifyAddWatch(fd, netnsRunDir, unix.IN_CREATE|unix.IN_DELETE); err != nil {
		return fmt.Errorf("%w: inotify_add_watch failed: %s", ErrInvalidArgument, errnoText(err))
	}
	buf := make([]byte, 4096)
	for {
		n, err := unix.Read(fd, buf)
		switch {
		case errors.Is(err, unix.EINTR):
			// The Go runtime's own signals, which ip has none of.
			continue
		case err != nil:
			return fmt.Errorf("%w: read failed: %s", ErrInvalidArgument, errnoText(err))
		}
		if _, err := io.WriteString(out, netnsEvents(buf[:n])); err != nil {
			return err
		}
	}
}

// netnsEvents is netns_monitor's lines for one read's struct inotify_events.
func netnsEvents(buf []byte) string {
	var b strings.Builder
	for len(buf) >= unix.SizeofInotifyEvent {
		mask := binary.NativeEndian.Uint32(buf[4:])
		end := unix.SizeofInotifyEvent + int(binary.NativeEndian.Uint32(buf[12:]))
		if end > len(buf) {
			break
		}
		// The name is NUL-padded.
		name, _, _ := strings.Cut(string(buf[unix.SizeofInotifyEvent:end]), "\x00")
		if mask&unix.IN_CREATE != 0 {
			b.WriteString("add " + name + "\n")
		}
		if mask&unix.IN_DELETE != 0 {
			b.WriteString("delete " + name + "\n")
		}
		buf = buf[end:]
	}
	return b.String()
}

// procLinesOf is a /proc file's lines.
func procLinesOf(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	lines := procLines(f)
	return lines, f.Close()
}
