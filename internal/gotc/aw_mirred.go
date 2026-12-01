//go:build gotc_write

package gotc

import (
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_mirred.c parse_mirred and parse_direction at iproute2 v7.2.0.

// mirredExplain is m_mirred.c explain.
func (r *runner) mirredExplain() {
	r.errf("%s", "Usage: mirred <DIRECTION> <ACTION> [index INDEX] <TARGET>\n"+
		"where:\n"+
		"\tDIRECTION := <ingress | egress>\n"+
		"\tACTION := <mirror | redirect>\n"+
		"\tINDEX  is the specific policy instance id\n"+
		"\tTARGET := <BLOCK | DEVICE>\n"+
		"\tDEVICE := dev DEVICENAME\n"+
		"\tDEVICENAME is the devicename\n"+
		"\tBLOCK := blockid BLOCKID\n"+
		"\tBLOCKID := 32-bit unsigned block ID\n")
}

// parseMirred is parse_mirred: NEXT_ARG past "mirred", then
// parse_direction for a word egress, ingress or index is led by; help is
// usage's exit(-1).
func (r *runner) parseMirred(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	w := args[0]
	switch {
	case matches(w, "egress"), matches(w, "ingress"), matches(w, "index"):
		return r.mirredDirection(ops, args, tcaID)
	case matches(w, helpWord):
		r.mirredExplain()
		return nil, false, exitCode(-1)
	}
	r.errf("mirred option not supported %s\n", w)
	return nil, false, nil
}

// mirredArgs is parse_direction's locals.
type mirredArgs struct {
	p                              xtcpnl.TcMirred
	ok, iok                        int
	mirror, redir, ingress, egress bool
	d                              string
	blockid                        uint32
}

// mirredDirection is parse_direction. A word the loop does not know is
// stepped over by its closing NEXT_ARG (W159); only mirror takes a control
// word (W158); and the blockid and dev checks are dead, as each target
// ends the loop (W161).
func (r *runner) mirredDirection(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	a := mirredArgs{}
	args, done, err := r.mirredLoop(&a, args)
	if err != nil || done {
		return nil, false, err
	}
	if a.ok == 0 && a.iok == 0 {
		return nil, false, nil
	}
	if a.d != "" {
		idx, err := r.nameToIndex(a.d)
		if err != nil {
			return nil, false, err
		}
		if idx == 0 {
			r.errf("Cannot find device \"%s\"\n", a.d) // nodev's -1
			return nil, false, nil
		}
		a.p.Ifindex = idx
	}
	if a.p.Eaction == xtcpnl.TcaEgressMirrorCst || a.p.Eaction == xtcpnl.TcaIngressMirrorCst {
		if args, a.p.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
			return nil, false, err
		}
	}
	if len(args) > 0 {
		if a.iok > 0 && matches(args[0], "index") {
			r.errf("mirred: Illegal double index\n")
			return nil, false, nil
		}
		if matches(args[0], "index") {
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			i, ok := getU32(args[0], 10)
			if !ok {
				r.errf("mirred: Illegal \"index\"\n")
				return nil, false, nil
			}
			a.p.Index = i
			args = args[1:]
		}
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaMirredParms, a.p.Append(nil))
	if a.blockid != 0 {
		ops.u32(maxMsg, xtcpnl.TcaMirredBlockid, a.blockid)
	}
	ops.end(nest)
	return args, true, nil
}

// mirredLoop is parse_direction's while loop. done is a return -1 from
// inside it.
func (r *runner) mirredLoop(a *mirredArgs, args []string) (rest []string, done bool, err error) {
	for len(args) > 0 {
		w := args[0]
		switch {
		case matches(w, wordAction):
			args, err = r.nextArg(args)
			return args, false, err
		case !a.egress && matches(w, "egress"):
			a.egress = true
			if a.ingress {
				r.errf("Can't have both egress and ingress\n")
				return nil, true, nil
			}
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			a.ok++
			continue
		case !a.ingress && matches(w, "ingress"):
			a.ingress = true
			if a.egress {
				r.errf("Can't have both ingress and egress\n")
				return nil, true, nil
			}
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			a.ok++
			continue
		}
		rest, stop, done, err := r.mirredWord(a, args)
		if err != nil || done || stop {
			return rest, done, err
		}
		if args, err = r.nextArg(rest); err != nil {
			return nil, false, err
		}
	}
	return args, false, nil
}

// mirredWord is the loop's else arm, for args[0]: stop is its break, with
// rest where the loop left argv; otherwise rest is where the loop's closing
// NEXT_ARG steps from (an index's value, or the word itself).
func (r *runner) mirredWord(a *mirredArgs, args []string) (rest []string, stop, done bool, err error) {
	w := args[0]
	switch {
	case matches(w, "index"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, false, err
		}
		i, ok := getU32(args[0], 10)
		if !ok {
			r.errf("Illegal \"index\"\n")
			return nil, false, true, nil
		}
		a.p.Index = i
		a.iok++
		if a.ok == 0 {
			return args[1:], true, false, nil
		}
		// args is at the index's value, which the closing NEXT_ARG steps over.
		return args, false, false, nil
	case a.ok == 0:
		r.errf("was expecting egress or ingress (%s)\n", w)
		return args, true, false, nil
	case !a.mirror && matches(w, "mirror"):
		a.mirror = true
		if a.redir {
			r.errf("Can't have both mirror and redir\n")
			return nil, false, true, nil
		}
		a.p.Eaction = xtcpnl.TcaIngressMirrorCst
		if a.egress {
			a.p.Eaction = xtcpnl.TcaEgressMirrorCst
		}
		a.p.Action = tcActPipe
		a.ok++
	case !a.redir && matches(w, "redirect"):
		a.redir = true
		if a.mirror {
			r.errf("Can't have both mirror and redir\n")
			return nil, false, true, nil
		}
		a.p.Eaction = xtcpnl.TcaIngressRedirCst
		if a.egress {
			a.p.Eaction = xtcpnl.TcaEgressRedirCst
		}
		a.p.Action = tcActStolen
		a.ok++
	case a.redir || a.mirror:
		rest, done, err := r.mirredTarget(a, args)
		return rest, true, done, err
	}
	return args, false, false, nil
}

// mirredTarget is the redirect and mirror arm's target: blockid by strcmp
// (non-zero, base 0; its message has no newline, W160), then dev by
// matches, cut to IFNAMSIZ-1 (W162); the loop then breaks, whatever the
// word was.
func (r *runner) mirredTarget(a *mirredArgs, args []string) (rest []string, done bool, err error) {
	if args[0] == "blockid" {
		if a.d != "" {
			r.errf("blockid and device are mutually exclusive.\n")
			return nil, true, nil
		}
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		b, ok := getU32(args[0], 0)
		if !ok || b == 0 {
			r.errf("invalid block ID")
			return nil, true, nil
		}
		a.blockid = b
		args = args[1:]
	}
	if len(args) > 0 && matches(args[0], "dev") {
		if a.blockid != 0 {
			r.errf("blockid and device are mutually exclusive.\n")
			return nil, true, nil
		}
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		if a.d != "" {
			return nil, false, r.duparg("dev", args[0])
		}
		a.d = cutName(args[0], ifNameSize-1)
		args = args[1:]
	}
	return args, false, nil
}
