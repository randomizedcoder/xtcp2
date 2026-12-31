// Command xtcp2-macd is the privileged half of the macOS collector.
//
// macOS 27 lists nothing from net.inet.tcp.pcblist_n for an unprivileged
// caller, so that one read runs as root, here, and nothing else does: the
// daemon accepts a connection, checks who made it, reads the sysctl once and
// writes the bytes back. xtcp2-mac, run as an ordinary user, fetches from it
// with -daemon and does the parsing, mapping and shipping on its own side.
//
// Run it under launchd (docs/macos-install.md); from a terminal,
//
//	sudo xtcp2-macd -socket /var/run/xtcp2-macd.sock -allow-group admin
//
// is the same thing until the terminal closes.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/daemon"
)

// version, commit and date are set with -ldflags "-X main.version=..." by
// nix/lib/mkGoBinary.nix, as for every binary in this repository.
var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

// Exit codes.
const (
	exitOK    = 0
	exitUsage = 2
	exitError = 1
)

type options struct {
	socket  string
	groups  groupList
	uids    uidList
	verbose bool
	version bool
	help    bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args, stderr)
	if opts.help {
		printUsage(stdout)
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "xtcp2-macd: %v\n", err)
		return exitUsage
	}
	if opts.version {
		fmt.Fprintf(stdout, "xtcp2-macd %s (commit %s, built %s)\n", version, commit, date)
		return exitOK
	}

	policy, err := daemon.NewAccessPolicy(opts.groups.names, opts.uids)
	if err != nil {
		fmt.Fprintf(stderr, "xtcp2-macd: %v\n", err)
		return exitError
	}
	level := slog.LevelInfo
	if opts.verbose {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))

	read := newReader()
	if !daemon.IsRoot() {
		// The kernel shows this daemon an empty list. Every fetch is answered
		// with that fact, by status, instead of with the empty list.
		log.Warn("not running as root: every fetch will be refused as unprivileged; run the daemon under launchd or with sudo",
			"uid", os.Geteuid())
		read = unprivilegedRead
	}
	srv := &daemon.Server{
		Socket: opts.socket,
		Read:   read,
		Access: policy,
		Log:    log,
	}
	log.Info("listening", "socket", opts.socket, "owner", policy.SocketOwnerName(),
		"groups", strings.Join(opts.groups.names, ","), "uids", fmt.Sprint(opts.uids))
	if err := srv.ListenAndServeContext(ctx); err != nil {
		fmt.Fprintf(stderr, "xtcp2-macd: %v\n", err)
		return exitError
	}
	return exitOK
}

// unprivilegedRead is the read of a daemon that is not root.
func unprivilegedRead() ([]byte, error) {
	return nil, fmt.Errorf("%w: only root is shown net.inet.tcp.pcblist_n; start the daemon with launchd, or with sudo",
		daemon.ErrUnprivileged)
}

// groupList collects repeated -allow-group flags. It starts holding the
// default, the admin group, and the first flag replaces that: the list is
// then exactly the groups named on the command line.
type groupList struct {
	names     []string
	defaulted bool
}

func newGroupList() groupList {
	return groupList{names: []string{daemon.DefaultGroup}, defaulted: true}
}

func (l *groupList) String() string { return strings.Join(l.names, ",") }

func (l *groupList) Set(v string) error {
	if v == "" {
		return fmt.Errorf("group name is empty")
	}
	if l.defaulted {
		l.names, l.defaulted = nil, false
	}
	l.names = append(l.names, v)
	return nil
}

// uidList collects repeated -allow-uid flags.
type uidList []int

func (l *uidList) String() string {
	parts := make([]string, len(*l))
	for i, u := range *l {
		parts[i] = fmt.Sprint(u)
	}
	return strings.Join(parts, ",")
}

func (l *uidList) Set(v string) error {
	var uid int
	if _, err := fmt.Sscan(v, &uid); err != nil || uid < 0 || fmt.Sprint(uid) != v {
		return fmt.Errorf("uid %q is not a non-negative integer", v)
	}
	*l = append(*l, uid)
	return nil
}

// printUsage writes the usage to w.
func printUsage(w io.Writer) {
	var o options
	fs := newFlagSet(&o, w)
	fs.Usage()
}

// newFlagSet builds the flag set bound to o, with its output on w.
func newFlagSet(o *options, w io.Writer) *flag.FlagSet {
	o.groups = newGroupList()
	fs := flag.NewFlagSet("xtcp2-macd", flag.ContinueOnError)
	fs.SetOutput(w)
	fs.StringVar(&o.socket, "socket", daemon.DefaultSocket, "unix socket to serve the PCB list on")
	fs.Var(&o.groups, "allow-group", "group whose members may fetch (repeatable; replaces the default admin)")
	fs.Var(&o.uids, "allow-uid", "uid that may fetch, besides root (repeatable)")
	fs.BoolVar(&o.verbose, "verbose", false, "log every fetch as well as refusals")
	fs.BoolVar(&o.version, "version", false, "print the version and exit")
	fs.Usage = func() {
		fmt.Fprintf(w, "xtcp2-macd — the privileged reader for xtcp2-mac (version %s)\n\n", version)
		fmt.Fprintln(w, "Serves net.inet.tcp.pcblist_n to unprivileged callers over a unix socket:\nthe only privileged read in the macOS collector. xtcp2-mac -daemon <socket>\nis the client. Normally run by launchd as root; see docs/macos-install.md.\n\nFlags:")
		fs.PrintDefaults()
	}
	return fs
}

func parseArgs(args []string, stderr io.Writer) (options, error) {
	var o options
	for _, a := range args {
		// -help prints the usage to stdout and exits 0, which the flag
		// package would otherwise treat as a usage error.
		if a == "-help" || a == "--help" {
			o.help = true
			return o, nil
		}
	}
	fs := newFlagSet(&o, stderr)
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if o.socket == "" {
		return o, fmt.Errorf("-socket must not be empty")
	}
	if len(o.groups.names) == 0 {
		return o, fmt.Errorf("-allow-group must name at least one group")
	}
	return o, nil
}
