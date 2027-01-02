package goip

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/randomizedcoder/xtcp2/internal/tnlsys"
)

// Exit codes, matching `ip`: 1 for a usage or argument error, 2 for a runtime
// failure (ip/ip.c returns the errno-derived code, and 2 is what a failed
// netlink operation produces in practice).
const (
	ExitOK      = 0
	ExitUsage   = 1
	ExitFailure = 2
	// ExitMinusOne is `ip`'s exit(-1), from missarg, and do_cmd's -(1) for
	// a command that returned 1: `addr flush` running out of rounds
	// (ip/ip.c:131, ip/ipaddress.c:2012-2014).
	ExitMinusOne = 255
	// ExitMinusTwo is do_cmd's -(2), for a command that returned 2:
	// mptcp_monitor's listen ending in error (ip/ipmptcp.c).
	ExitMinusTwo = 254
	// ExitEINVAL is do_cmd's -(-EINVAL), for a command that returned
	// -EINVAL: `ip stats` refusing a selection (ip/ipstats.c).
	ExitEINVAL = 22
)

const usage = `Usage: goip [ OPTIONS ] OBJECT { COMMAND | help }
where  OBJECT := { address | addrlabel | fou | help | ila | ioam | l2tp | link |
                   macsec | maddress | monitor | mptcp | mroute | mrule |
                   neighbor | netconf | netns | nexthop | ntable | ntbl |
                   route | rule | sr | stats | tap | tcpmetrics |
                   token | tunnel | tuntap | vrf | xfrm }
       OPTIONS := { -he[lp] | -l[oops] COUNT | -4 | -6 | -0 | -j[son] |
                    -s[tats] | -d[etails] | -br[ief] | -o[neline] | -p[retty] |
                    -h[uman-readable] | -iec | -N[umeric] |
                    -b[atch] FILENAME | -force | -rc[vbuf] SIZE |
                    -n[etns] NAME }

goip is a subset of ip(8), built as a coverage test for pkg/xtcpnl.
It never creates, deletes or sets anything: the link, route and address
write verbs, address flush included, build their requests and write them to
the file GOIP_WRITE_OUT names, and refuse to run without it. Only the
lookups and dumps they need are sent.
`

// Run is the whole program, minus os.Args and os.Exit.
//
// Taking the writers as arguments and returning an int rather than calling
// os.Exit is what makes the CLI testable end to end: a test can assert on
// stdout, on stderr and on the exit code in one table row. cmd/goip is a
// dozen lines over this. The options are parsed by parseOptions, which
// ResolveShow shares.
func Run(args []string, stdout, stderr io.Writer) int {
	return run(args, os.Stdin, stdout, stderr)
}

// run is Run with stdin a parameter, which the showdump and restore verbs
// read.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if rc := applyReleaseEnv(stderr); rc != 0 {
		return rc
	}
	c := newRunCtx(stdin, stdout, stderr)

	o, args, err := parseOptionsIn(args, func(name string) error { return enterNetns(name, stderr) })
	if err != nil {
		return optionStatus(stderr, err)
	}
	if o.help {
		fmt.Fprint(stdout, usage)
		return ExitOK
	}
	c.apply(&o)
	if o.batch {
		return runBatch(c, &o, stdin)
	}

	obj, err := resolveInvocation(c, args)
	if err != nil {
		return c.invocationStatus(args, err)
	}
	closeSrc, err := c.open(sourceConfig{rcvbuf: o.rcvbuf})
	if err != nil {
		c.report(err)
		return ExitFailure
	}
	defer closeSrc()
	rc, _ := c.runObject(&obj, args[1:])
	return rc
}

// optionStatus reports an option parseOptions refused.
func optionStatus(stderr io.Writer, err error) int {
	var oe *optionError
	switch {
	case !errors.As(err, &oe):
		// The option's own refusal, exit(-1).
		fmt.Fprintf(stderr, "goip: %v\n", err)
		return ExitMinusOne
	case oe.missing && oe.row.arg == netnsOptArgCst:
		// -netns takes the word after it unchecked, so ip opens "(null)" (BT8).
		fmt.Fprintln(stderr, "Cannot open network namespace \"(null)\": No such file or directory")
		return ExitMinusOne
	case oe.missing:
		// utils.c's missarg, exit(-1).
		fmt.Fprintf(stderr, "Error: argument %q is required\n", oe.row.arg)
		return ExitMinusOne
	}
	// Every option goip does not implement is "unknown" here, as it was before
	// the chain held ip's full list.
	fmt.Fprintf(stderr, "Option %q is unknown, try \"goip -help\".\n", oe.arg)
	return ExitMinusOne
}

// ipDiagnostic carries a complete iproute2 diagnostic while retaining the
// underlying error for exit status and usage classification.
type ipDiagnostic struct {
	message string
	cause   error
}

func (d *ipDiagnostic) Error() string { return d.message }
func (d *ipDiagnostic) Unwrap() error { return d.cause }

// report prints complete iproute2 diagnostics verbatim.
func (c *runCtx) report(err error) {
	var diagnostic *ipDiagnostic
	if errors.As(err, &diagnostic) {
		fmt.Fprintln(c.errOut, diagnostic)
		return
	}
	fmt.Fprintf(c.errOut, "goip: %v\n", err)
}

// invocationStatus reports what resolveInvocation refused. Each is a status
// do_cmd returns, so none ends a -force batch.
func (c *runCtx) invocationStatus(args []string, err error) int {
	switch {
	case errors.Is(err, ErrNoObject):
		fmt.Fprint(c.errOut, usage)
		return ExitMinusOne
	case errors.Is(err, ErrUnknownObject):
		fmt.Fprintf(c.errOut, "Object %q is unknown, try \"goip -help\".\n", args[0])
	default:
		c.report(err)
	}
	return ExitUsage
}

// open opens the run's source and what tunnel and tuntap read. The closer
// reports its own failure.
func (c *runCtx) open(cfg sourceConfig) (func(), error) {
	src, closeSrc, err := openSource(cfg)
	if err != nil {
		return nil, err
	}
	closer := func() {
		if cerr := closeSrc(); cerr != nil {
			fmt.Fprintf(c.errOut, "goip: close: %v\n", cerr)
		}
	}
	c.src = src
	if c.sys, err = openSys(); err != nil {
		closer()
		return nil, err
	}
	return closer, nil
}

// runLine runs one batch line. exits is whether ip ends the process there.
func (c *runCtx) runLine(words []string) (rc int, exits bool) {
	obj, err := resolveInvocation(c, words)
	if err != nil {
		return c.invocationStatus(words, err), false
	}
	return c.runObject(&obj, words[1:])
}

// runObject runs one command and reports its failure.
func (c *runCtx) runObject(obj *object, args []string) (rc int, exits bool) {
	c.exited = false
	err := obj.run(c, args)
	switch {
	case err == nil:
		return ExitOK, c.exited
	case errors.Is(err, errHelpShown):
		return ExitMinusOne, true
	}
	c.report(err)
	return exitCodeOf(err), exitsProcess(err)
}

// exitCodeOf is the status `ip` exits with for an object's error. It exits
// 1 for an argument it refuses before sending (do_cmd negates
// iplink_modify's -1), 2 for a kernel refusal (its -2), and 255 for a flush
// that ran out of rounds (ipaddr_flush's 1, negated) or a dump file showdump
// refuses (its exit(-1)), as for mrule's family refusal. A save whose dump failed exits 1, and so does a
// neigh flush whose dump failed. The monitor exits 255 for an argument or a
// file it refuses, 1 for a subscription refused or a file whose walk fails,
// and 2 for a listen that ends in error. tcp_metrics exits 255 for what
// tcp_metrics.c ends with exit(-1), 1 for a dump it refuses or a family
// genl_init_handle cannot resolve, and 2 for a kernel refusal. sr exits 255
// for what ipseg6.c ends with exit(-1), 1 for a dump or a reply it cannot
// finish or parse, and 2 for a refused tunsrc show. ioam exits 255 for
// what ipioam6.c ends with exit(-1), and 1 for a dump it cannot finish or a
// monitor that cannot subscribe or whose listen ends. mptcp exits 255 for
// what ipmptcp.c ends with exit(-1) and for a monitor that cannot
// subscribe, 254 for a monitor whose listen ends in error, 1 for an answer
// it refuses, and 2 for a dump it cannot finish or a kernel refusal. fou
// exits 255 for what ipfou.c ends with exit(-1) and for a dump it cannot
// finish, and 1 for a device it refuses or a show given arguments. ila
// exits 255 for what ipila.c ends with exit(-1) and for a dump it cannot
// finish, and 1 for a show given arguments. l2tp exits 255 for what
// ipl2tp.c ends with exit(-1), and 1 for a dump it cannot finish. macsec
// exits 255 for what ipmacsec.c ends with exit(-1), and 1 for a device
// ll_name_to_index does not find, an SA check_sa_args refuses and a dump
// it cannot finish. xfrm exits 255 for what ip/xfrm*.c ends with exit(-1),
// 1 for an SPI the protocol cannot take, an answer it cannot print and a
// dump it cannot finish, and 2 for a kernel refusal. vrf exits 255 for
// what ipvrf.c ends with exit(-1) — `vrf help`, two or more names, an
// unknown command — and for an Invalid VRF, ipvrf_show's NAME branch with a
// zero table, whose 1 do_cmd negates.
// tunnel and tuntap exit 255 for what iptunnel.c, ip6tunnel.c and
// iptuntap.c end with exit(-1), and 1 for a show that returns -1. mroute
// exits 255 for what ipmroute.c ends with exit(-1), and 1 for a prefix
// get_prefix refuses or an iif no device has. rule and mrule exit 255 for
// what iprule.c ends with exit(-1), 1 for a prefix get_prefix refuses, and
// 22 for an l3mdev rule given a table, iprule_modify's -EINVAL.
func exitCodeOf(err error) int {
	switch {
	case exitedMinusOne(err):
		return ExitMinusOne
	case errors.Is(err, ErrFlushIncomplete), errors.Is(err, ErrDumpFile), errors.Is(err, ErrRuleDumpTerminated),
		errors.Is(err, ErrAddrLabelUsage), errors.Is(err, ErrAddrLabelDumpTerminated), errors.Is(err, ErrNtableUsage),
		errors.Is(err, ErrNetconfUsage), errors.Is(err, ErrTokenUsage), errors.Is(err, ErrNetnsUsage),
		errors.Is(err, ErrAddrLabelFlushTerminated), errors.Is(err, ErrMruleFamily), errors.Is(err, ErrMonitorAbort),
		errors.Is(err, ErrTCPMetricsUsage), errors.Is(err, ErrSrUsage), errors.Is(err, ErrIoamUsage),
		errors.Is(err, ErrMptcpUsage), errors.Is(err, ErrMptcpSubscribe), errors.Is(err, ErrFouUsage),
		errors.Is(err, ErrFouDumpTerminated), errors.Is(err, ErrIlaUsage), errors.Is(err, ErrIlaDumpTerminated),
		errors.Is(err, ErrL2tpUsage), errors.Is(err, ErrMacsecUsage), errors.Is(err, ErrXfrmUsage),
		errors.Is(err, ErrVrfUsage), errors.Is(err, ErrVrfInvalid), errors.Is(err, ErrMaddrUsage),
		errors.Is(err, ErrStatsUsage), errors.Is(err, ErrTunnelUsage), errors.Is(err, ErrMrouteUsage),
		errors.Is(err, ErrRuleUsage), errors.Is(err, ErrRouteGetUsage), errors.Is(err, ErrRouteNexthops):
		return ExitMinusOne
	case errors.Is(err, ErrStatsInval), errors.Is(err, ErrRuleInval):
		return ExitEINVAL
	case errors.Is(err, ErrStatsShow):
		return ExitFailure
	case errors.Is(err, ErrLinkUsage):
		// Ahead of ErrInvalidArgument, which its refusals wrap.
		return ExitMinusOne
	case errors.Is(err, ErrMptcpListen):
		return ExitMinusTwo
	case errors.Is(err, ErrMptcpDumpTerminated):
		// Ahead of ErrMptcpReply, which a refused answer in a dump wraps.
		return ExitFailure
	case errors.Is(err, ErrMonitorSetup), errors.Is(err, ErrMonitorFile):
		return ExitUsage
	case errors.Is(err, ErrNotImplemented), errors.Is(err, ErrInvalidArgument),
		errors.Is(err, ErrWriteNotApplied), errors.Is(err, ErrWriteNotCompiled), errors.Is(err, ErrSaveTerminated),
		errors.Is(err, ErrDumpTerminated), errors.Is(err, ErrAddrFlushTerminated), errors.Is(err, ErrNeighFlushTerminated),
		errors.Is(err, ErrTCPMetricsDumpTerminated), errors.Is(err, ErrGenlResolve),
		errors.Is(err, ErrSrReply), errors.Is(err, ErrSrDumpTerminated), errors.Is(err, ErrSrSecretLen),
		errors.Is(err, ErrIoamDumpTerminated), errors.Is(err, ErrIoamMonitor),
		errors.Is(err, ErrMptcpReply), errors.Is(err, ErrFouRefused), errors.Is(err, ErrIlaRefused),
		errors.Is(err, ErrL2tpDumpTerminated), errors.Is(err, ErrMacsecRefused),
		errors.Is(err, ErrMacsecDumpTerminated), errors.Is(err, ErrXfrmRefused),
		errors.Is(err, ErrXfrmDumpTerminated), errors.Is(err, ErrTunnelRefused),
		errors.Is(err, ErrAfstatsDumpTerminated):
		return ExitUsage
	}
	return ExitFailure
}

// IsUsage reports whether err is one of ip's usage refusals: the argv is
// malformed — an unknown command word, a missing or repeated argument, a
// word the object's loop does not know — the shape ip exits 255 printing
// usage for. The dump, flush and monitor terminations that share that exit
// code are deliberately excluded: they are the kernel's or the
// environment's refusals, not the caller's. The HTTP surface maps this
// class to 400 (goiphttp.statusOf), the way the CLI maps it to usage.
func IsUsage(err error) bool {
	switch {
	case errors.Is(err, ErrAddrLabelUsage), errors.Is(err, ErrNtableUsage),
		errors.Is(err, ErrNetconfUsage), errors.Is(err, ErrTokenUsage), errors.Is(err, ErrNetnsUsage),
		errors.Is(err, ErrTCPMetricsUsage), errors.Is(err, ErrSrUsage), errors.Is(err, ErrIoamUsage),
		errors.Is(err, ErrMptcpUsage), errors.Is(err, ErrFouUsage), errors.Is(err, ErrIlaUsage),
		errors.Is(err, ErrL2tpUsage), errors.Is(err, ErrMacsecUsage), errors.Is(err, ErrXfrmUsage),
		errors.Is(err, ErrVrfUsage), errors.Is(err, ErrMaddrUsage), errors.Is(err, ErrStatsUsage),
		errors.Is(err, ErrTunnelUsage), errors.Is(err, ErrMrouteUsage), errors.Is(err, ErrRuleUsage),
		errors.Is(err, ErrRouteGetUsage), errors.Is(err, ErrMruleFamily), errors.Is(err, ErrRouteNexthops),
		errors.Is(err, ErrLinkUsage):
		return true
	}
	return false
}

// openSource picks the live socket or, when GOIP_REPLAY names a pcap, the
// replay source. The returned closer is always safe to call.
//
// The closer returns an error rather than nothing because the only way closing
// a netlink fd fails is EBADF, which means it was already closed — a
// double-close in this package, not a condition of the machine. Discarding it
// would hide the one bug it can report. `ip` never closes its socket at all, so
// there is no iproute2 behavior to match here.
func openSource(cfg sourceConfig) (Source, func() error, error) {
	noop := func() error { return nil }
	if path, ok := replayPathFromEnv(); ok {
		s, err := OpenReplayPortid(path, replayPortidFromEnv())
		if err != nil {
			return nil, noop, err
		}
		s.linkMap.on = cfg.batch
		return s, noop, nil
	}
	s, err := openNetlink(cfg)
	if err != nil {
		return nil, noop, err
	}
	return s, s.Close, nil
}

// openSys picks what tunnel and tuntap ask outside netlink: the snapshot
// GOIP_TNLSYS names (a tnlsnap sidecar, internal/tnlsys), an empty one
// under GOIP_REPLAY, so a replay never asks the host's kernel and a
// question its capture did not record fails as a replay error, or the
// live kernel. Like GOIP_REPLAY it is an environment variable so goip's
// argv stays ip's.
func openSys() (tnlsys.Sys, error) {
	if p := os.Getenv("GOIP_TNLSYS"); p != "" {
		return tnlsys.Load(p)
	}
	if _, ok := replayPathFromEnv(); ok {
		return &tnlsys.Snapshot{}, nil
	}
	return tnlsys.Live{}, nil
}
