//go:build gotc_write

package gotc

import (
	"errors"
	"math"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// The parse_fopt of basic (tc/f_basic.c) and cgroup (tc/f_cgroup.c) at
// iproute2 v7.2.0: an ematch tree, actions, and for basic a classid.

// basicExplain is f_basic.c explain, u32's SELECTOR and FILTERID copied in
// and police and flowid left out (W150).
func (r *runner) basicExplain() {
	r.errf("%s", "Usage: ... basic [ match EMATCH_TREE ]\n"+
		"                 [ action ACTION_SPEC ] [ classid CLASSID ]\n"+
		"\n"+
		"Where:\tSELECTOR := SAMPLE SAMPLE ...\n"+
		"\tFILTERID := X:Y:Z\n"+
		"\tACTION_SPEC := ... look at individual actions\n"+
		"\n"+
		"NOTE: CLASSID is parsed as hexadecimal input.\n")
}

// cgroupExplain is f_cgroup.c explain.
func (r *runner) cgroupExplain() {
	r.errf("%s", "Usage: ... cgroup [ match EMATCH_TREE ]\n"+
		"                  [ action ACTION_SPEC ]\n")
}

// emHandle is basic's and cgroup's handle: strtol base 0 with only
// LONG_MIN and LONG_MAX refused, so junk is 0 and the long is narrowed to
// the u32 (W147).
func (r *runner) emHandle(m *fmod) error {
	if !m.a.hasHandle {
		return nil
	}
	h := strtol(m.handle)
	if h == math.MinInt64 || h == math.MaxInt64 {
		r.errf("Illegal handle \"%s\", must be numeric.\n", m.handle)
		return errKindParse
	}
	m.w.Handle = cint.LongBits(h)
	return nil
}

// emMatchArm is the match arm both share, and flow's: NEXT_ARG, then
// parse_ematch, whose failure is `Illegal "ematch"`.
func (r *runner) emMatchArm(m *fmod, args []string, tcaID uint16) ([]string, error) {
	if _, err := r.nextArg(args); err != nil {
		return nil, err
	}
	rest, err := r.parseEmatch(m, args, tcaID)
	if errors.Is(err, errEmatch) {
		r.errf("Illegal \"ematch\"\n")
		return nil, errKindParse
	}
	return rest, err
}

// emActionArm is the action arm: NEXT_ARG, then parse_action.
func (r *runner) emActionArm(m *fmod, args []string, tcaID uint16) ([]string, error) {
	v, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	rest, ok, err := r.parseAction(m, v, tcaID)
	if err != nil {
		return nil, err
	}
	if !ok {
		r.errf("Illegal \"action\"\n")
		return nil, errKindParse
	}
	return rest, nil
}

// parseBasicFopt is f_basic.c basic_parse_opt. With no words it sends no
// TCA_OPTIONS at all, which the kernel refuses (W148).
func parseBasicFopt(r *runner, m *fmod) error {
	if err := r.emHandle(m); err != nil {
		return err
	}
	args := m.rest
	if len(args) == 0 {
		return nil
	}
	tail := m.ops.begin(maxMsg, xtcpnl.TcaOptions)
	for len(args) > 0 {
		a := args[0]
		var err error
		switch {
		case matches(a, "match"):
			if args, err = r.emMatchArm(m, args, xtcpnl.TcaBasicEmatches); err != nil {
				return err
			}
			continue
		case matches(a, wordClassid) || a == wordFlowid:
			if args, err = r.nextArg(args); err != nil {
				return err
			}
			c, ok := tcClassid(args[0])
			if !ok {
				r.errf("Illegal \"classid\"\n")
				return errKindParse
			}
			m.ops.u32(maxMsg, xtcpnl.TcaBasicClassid, c)
		case matches(a, wordAction):
			if args, err = r.emActionArm(m, args, xtcpnl.TcaBasicAct); err != nil {
				return err
			}
			continue
		case matches(a, "police"):
			if args, err = r.policeArm(m, args, xtcpnl.TcaBasicPolice); err != nil {
				return err
			}
			continue
		case a == helpWord: // strcmp: "h" is not help (W150)
			r.basicExplain()
			return errKindParse
		default:
			r.errf("What is \"%s\"?\n", a)
			r.basicExplain()
			return errKindParse
		}
		args = args[1:]
	}
	m.ops.end(tail)
	return nil
}

// parseCgroupFopt is f_cgroup.c cgroup_parse_opt: the nest always, even
// empty.
func parseCgroupFopt(r *runner, m *fmod) error {
	if err := r.emHandle(m); err != nil {
		return err
	}
	tail := m.ops.begin(maxMsg, xtcpnl.TcaOptions)
	args := m.rest
	for len(args) > 0 {
		a := args[0]
		var err error
		switch {
		case matches(a, "match"):
			args, err = r.emMatchArm(m, args, xtcpnl.TcaCgroupEmatches)
		case matches(a, wordAction):
			args, err = r.emActionArm(m, args, xtcpnl.TcaCgroupAct)
		case matches(a, "police"):
			args, err = r.policeArm(m, args, xtcpnl.TcaCgroupPolice)
		case a == helpWord:
			r.cgroupExplain()
			return errKindParse
		default:
			r.errf("What is \"%s\"?\n", a)
			r.cgroupExplain()
			return errKindParse
		}
		if err != nil {
			return err
		}
	}
	m.ops.end(tail)
	return nil
}
