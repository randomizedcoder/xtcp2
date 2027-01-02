package goip

import (
	"path/filepath"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"golang.org/x/sys/unix"
)

// netnsGetFd is netns_get_fd (lib/namespace.c): a word with no slash is a
// name under NETNS_RUN_DIR, otherwise a path; when that doesn't open, a word
// that get_integer reads is a pid, /proc/PID/ns/net. It doesn't check that
// what opened is a namespace. The error is the errno ip is left with.
func netnsGetFd(s string) (int, error) {
	path := s
	if !strings.Contains(s, "/") {
		path = filepath.Join(netnsRunDir, s)
	}
	fd, err := netnsOpen(path)
	if err == nil {
		return fd, nil
	}
	if _, ok := getInteger(s, 0); ok {
		return netnsOpen(procDir + "/" + s + "/ns/net")
	}
	if strtolOverflows(s) {
		err = unix.ERANGE
	}
	return -1, err
}

// strtolOverflows reports whether strtol(s, NULL, 0) sets ERANGE, which it
// does for the leading digits whatever follows them.
func strtolOverflows(s string) bool {
	r := cStrtoul(s, 0)
	if r.end == 0 || r.overflow {
		return r.overflow
	}
	ok := false
	if r.neg {
		_, ok = cint.NegInt64(-r.val)
	} else {
		_, ok = cint.Int64(r.val)
	}
	return !ok
}
