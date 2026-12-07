package gobridge

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/nlmon"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// This is bridge/monitor.c: `bridge monitor`, live on the groups its words
// pick, or `bridge monitor file F` over raw nlmsghdr records, each event
// handed to the printers the shows use, which call print_headers after
// their own filters. The receive loop, the file walk and both stamps are
// internal/nlmon's, shared with goip and gotc.

// rtmgrpTCCst is RTMGRP_TC (linux/include/uapi/linux/rtnetlink.h), the one
// legacy group a bare `bridge monitor` leaves out of its bind mask.
const rtmgrpTCCst = 0x8

// The groups do_monitor names (linux/include/uapi/linux/rtnetlink.h):
// RTNLGRP_LINK 1, RTNLGRP_NEIGH 3 and RTNLGRP_MDB 26 go in the bind mask;
// RTNLGRP_BRVLAN 33 and RTNLGRP_TUNNEL 35 are past its 32 bits, so
// rtnl_add_nl_group joins them.
const (
	rtnlgrpLinkCst   = unix.RTNLGRP_LINK
	rtnlgrpNeighCst  = unix.RTNLGRP_NEIGH
	rtnlgrpMdbCst    = unix.RTNLGRP_MDB
	rtnlgrpBrvlanCst = unix.RTNLGRP_BRVLAN
	rtnlgrpTunnelCst = unix.RTNLGRP_TUNNEL
)

// nlMgrp is lib/libnetlink.h nl_mgrp: the bind mask of a group up to 31.
func nlMgrp(group uint32) uint32 { return 1 << (group - 1) }

// MonitorSource is a Source that can subscribe to multicast groups.
type MonitorSource interface {
	Subscribe(groups uint32, errOut io.Writer) (MonitorConn, error)
}

// MonitorConn is one subscription. AddGroup is rtnl_add_nl_group; Talk
// runs a request on it, as ll_init_map's dump runs on the monitor's own
// socket; Listen hands every message after to fn until fn fails or the
// source ends: a socket ends only on an error, a replay at the end of its
// capture.
type MonitorConn interface {
	Source
	AddGroup(group uint32) error
	// LinkSource is where ll_link_get's lookups go while the monitor
	// runs: a socket of their own, main, for a live monitor; the capture,
	// searched as the monitor's dump is, for a replay.
	LinkSource(main Source) Source
	Listen(fn func(nlmon.Msg) error) error
	Close() error
}

// monitorUsage is monitor.c usage, which exits -1. It does not say that
// file takes a name (B72).
const monitorUsage = "Usage: bridge monitor [file | link | fdb | mdb | vlan | vni | all]\n"

// errHandlerStop is a printer's -1 to rtnl_listen or rtnl_from_file,
// which hand it back to do_monitor.
var errHandlerStop = errors.New("gobridge: monitor handler returned -1")

// monitorWords is what do_monitor's loop leaves: the file, and the groups.
type monitorWords struct {
	file    string
	hasFile bool
	groups  uint32
	vlan    bool // lvlan: join RTNLGRP_BRVLAN
	vni     bool // lvni: join RTNLGRP_TUNNEL
}

// doMonitor is do_monitor. It closes the socket bridge.c opened before it
// parses a word (B63): a later batch line that sends finds it closed.
func (r *runner) doMonitor(args []string) error {
	r.closeRth()
	w, err := r.monitorArgs(args)
	if err != nil {
		return err
	}
	if w.hasFile {
		return r.monitorFile(w.file)
	}
	return r.monitorLive(w)
}

// monitorArgs is do_monitor's loop, in its order: file, link, fdb, mdb and
// vlan by prefix, vni and all exactly, then help by prefix (B59). A
// selector sets the mask to 0 and all sets it back, so the last of them
// wins (B60); all's vlan, vni and banner stay whatever follows.
func (r *runner) monitorArgs(args []string) (monitorWords, error) {
	w := monitorWords{groups: ^uint32(rtmgrpTCCst)}
	var link, neigh, mdb bool
	for len(args) > 0 {
		switch a := args[0]; {
		case matches(a, "file"):
			if len(args) < 2 {
				return w, r.incomplete() // NEXT_ARG
			}
			args = args[1:]
			w.file, w.hasFile = args[0], true
		case matches(a, "link"):
			link, w.groups = true, 0
		case matches(a, "fdb"):
			neigh, w.groups = true, 0
		case matches(a, "mdb"):
			mdb, w.groups = true, 0
		case matches(a, "vlan"):
			w.vlan, w.groups = true, 0
		case a == wordVni:
			w.vni, w.groups = true, 0
		case a == wordAll:
			w.groups, w.vlan, w.vni = ^uint32(rtmgrpTCCst), true, true
			r.prefixBanner = true // static, never reset (B62)
		case matches(a, helpWord):
			r.errf("%s", monitorUsage)
			return w, exitCode(-1)
		default:
			r.errf("Argument \"%s\" is unknown, try \"bridge monitor help\".\n", a)
			return w, exitCode(-1)
		}
		args = args[1:]
	}
	if link {
		w.groups |= nlMgrp(rtnlgrpLinkCst)
	}
	if neigh {
		w.groups |= nlMgrp(rtnlgrpNeighCst)
	}
	if mdb {
		w.groups |= nlMgrp(rtnlgrpMdbCst)
	}
	return w, nil
}

// monitorFile is the file branch: fopen, then rtnl_from_file with every
// record, whatever the words picked (B65), and no ll_init_map, so a name
// the cache lacks is an RTM_GETLINK per index (B66). Only fopen's failure
// exits; rtnl_from_file's -1 and a printer's are do_monitor's return.
func (r *runner) monitorFile(path string) error {
	err := nlmon.ReadFile(path, r.acceptMsg)
	var ne *nlmon.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errHandlerStop):
		return retCode(-1)
	case errors.As(err, &ne) && errors.Is(err, nlmon.ErrOpen):
		r.errf("%s\n", ne.Text) // perror("Cannot fopen"); exit(-1)
		return exitCode(-1)
	case errors.As(err, &ne):
		r.errf("%s\n", ne.Text)
		return retCode(-1)
	}
	return err
}

// monitorLive is rtnl_open on the groups (failure exits 1), the BRVLAN and
// TUNNEL joins (each failure exits 1 with its line), ll_init_map on that
// socket, then rtnl_listen, whose failure exits 2.
func (r *runner) monitorLive(w monitorWords) error {
	ms, ok := r.mainSrc.(MonitorSource)
	if !ok {
		return fmt.Errorf("%w: bridge monitor on this source", errNotImplemented)
	}
	conn, err := ms.Subscribe(w.groups, r.stderr)
	if err != nil {
		r.errf("%v\n", err)
		return exitCode(1)
	}
	defer func() {
		if cerr := conn.Close(); cerr != nil && r.errOut == nil {
			r.errOut = cerr
		}
	}()
	if w.vlan && conn.AddGroup(rtnlgrpBrvlanCst) != nil {
		r.errf("Failed to add bridge vlan group to list\n")
		return exitCode(1)
	}
	if w.vni && conn.AddGroup(rtnlgrpTunnelCst) != nil {
		r.errf("Failed to add bridge vni group to list\n")
		return exitCode(1)
	}
	r.src = conn // rth is the monitor's socket now
	r.mainSrc = conn.LinkSource(r.mainSrc)
	if err := r.initMap(); err != nil {
		return err
	}
	err = conn.Listen(func(m nlmon.Msg) error {
		if err := r.acceptMsg(m); err != nil {
			return err
		}
		r.o.flush() // rtnl_listen's fflush(stdout) after each message
		return nil
	})
	var ne *nlmon.Error
	switch {
	case err == nil:
		return exitCode(0)
	case errors.Is(err, errHandlerStop):
		return exitCode(2)
	case errors.As(err, &ne) && (errors.Is(err, nlmon.ErrMalformed) || errors.Is(err, nlmon.ErrRemnant)):
		r.errf("%s\n", ne.Text) // exit(1) inside rtnl_listen
		return exitCode(1)
	case errors.As(err, &ne):
		r.errf("%s\n", ne.Text) // Truncated message, EOF, a receive error
		return exitCode(2)
	}
	return err
}

// acceptMsg is accept_msg: the printer by type, NLMSG_TSTAMP's line, and
// any other type dropped with nothing said (B73). A printer's -1 ends the
// walk; its 0 or 1 does not.
func (r *runner) acceptMsg(nm nlmon.Msg) error {
	m := Msg{Type: nm.Hdr.Type, Flags: nm.Hdr.Flags, Seq: nm.Hdr.Seq, PID: nm.Hdr.Pid, Body: nm.Body}
	var rc int
	var err error
	switch obj, _ := xtcpnl.BrEventKind(m.Type); obj {
	case xtcpnl.BrObjLink:
		rc, err = r.printLinkinfo(m)
	case xtcpnl.BrObjNeigh:
		rc, err = r.printFdb(m)
	case xtcpnl.BrObjMdb:
		rc, err = r.printMdbMon(m)
	case xtcpnl.BrObjTstamp:
		r.o.raw(nlmon.TstampText(m.Body))
	case xtcpnl.BrObjVlan:
		rc, err = r.printVlanRtm(m, true, false)
	case xtcpnl.BrObjTunnel:
		rc, err = r.printVnifilterRtm(m)
	case xtcpnl.BrObjNone:
	}
	switch {
	case err != nil:
		return err
	case rc < 0:
		return errHandlerStop
	}
	return nil
}

// printHeaders is monitor.c print_headers: the -t stamp, then the label
// once `all` has set prefix_banner. The printers call it after their
// filters, and the shows' printers are the same functions, so a banner
// set by one batch line shows in the shows after it (B62).
func (r *runner) printHeaders(label string) {
	if r.timestamp != 0 {
		r.o.raw(nlmon.Timestamp(r.now(), false))
	}
	if r.prefixBanner {
		r.o.raw(label)
	}
}

// closeRth is rtnl_close(&rth): the socket main or batch opened is closed,
// and rth.fd is -1, so a later send fails with EBADF (B63).
func (r *runner) closeRth() {
	r.rthClosed = true
	r.src = closedSource{}
}

// errBadFD is a send on rth after rtnl_close: sendmsg's EBADF.
var errBadFD = fmt.Errorf("%w", unix.EBADF)

// closedSource is rth once do_monitor has closed it: every send fails.
type closedSource struct{}

// Talk fails as sendmsg(-1) does.
func (closedSource) Talk([]byte) (Reply, error) { return Reply{}, errBadFD }

// nowFunc is the monitor's clock: GOBRIDGE_NOW (RFC3339) for a replay,
// else the wall clock.
func nowFunc() func() time.Time { return nlmon.NowFunc("GOBRIDGE_NOW") }
