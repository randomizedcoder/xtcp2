//go:build gotc_write

package gotc

import (
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// The parse_fopt of fw (tc/f_fw.c), route (tc/f_route.c) and matchall
// (tc/f_matchall.c) at iproute2 v7.2.0, each its C loop: the keyword
// tests in tc's order, NEXT_ARG's exit for a missing value, and the
// attributes in argv order.

// fwExplain is f_fw.c explain.
func (r *runner) fwExplain() {
	r.errf("%s", "Usage: ... fw [ classid CLASSID ] [ indev DEV ] [ action ACTION_SPEC ]\n"+
		"\tCLASSID := Push matching packets to the class identified by CLASSID with format X:Y\n"+
		"\t\tCLASSID is parsed as hexadecimal input.\n"+
		"\tDEV := specify device for incoming device classification.\n"+
		"\tACTION_SPEC := Apply an action on matching packets.\n"+
		"\tNOTE: handle is represented as HANDLE[/FWMASK].\n"+
		"\t\tFWMASK is 0xffffffff by default.\n")
}

// parseFwFopt is f_fw.c fw_parse_opt. The handle is HANDLE[/MASK], each
// get_u32 base 0; with no options it returns before the nest, so the mask
// is dropped (W96).
func parseFwFopt(r *runner, m *fmod) error {
	var mask uint32
	maskSet := false
	if m.a.hasHandle {
		h, ms, slash := strings.Cut(m.handle, "/")
		if slash {
			r.mem.nul(m.a.handleAt, len(h)) // f_fw.c:43, never put back
		}
		v, ok := getU32(h, 0)
		if !ok {
			r.errf("Illegal \"handle\"\n")
			return errKindParse
		}
		m.w.Handle = v
		if slash {
			if mask, ok = getU32(ms, 0); !ok {
				r.errf("Illegal \"handle\" mask\n")
				return errKindParse
			}
			maskSet = true
		}
	}
	args := m.rest
	if len(args) == 0 {
		return nil
	}
	tail := m.ops.begin(fwBound, xtcpnl.TcaOptions)
	if maskSet {
		m.ops.u32(maxMsg, xtcpnl.TcaFwMask, mask)
	}
	for len(args) > 0 {
		a := args[0]
		switch {
		case matches(a, wordClassid) || matches(a, wordFlowid):
			v, err := r.nextArg(args)
			if err != nil {
				return err
			}
			args = v
			c, ok := tcClassid(args[0])
			if !ok {
				r.errf("Illegal \"classid\"\n")
				return errKindParse
			}
			m.ops.u32(fwBound, xtcpnl.TcaFwClassid, c)
		case matches(a, "police"):
			rest, err := r.policeArm(m, args, xtcpnl.TcaFwPolice)
			if err != nil {
				return err
			}
			args = rest
			continue
		case matches(a, wordAction):
			v, err := r.nextArg(args)
			if err != nil {
				return err
			}
			rest, ok, err := r.parseAction(m, v, xtcpnl.TcaFwAct)
			if err != nil {
				return err
			}
			if !ok {
				r.errf("Illegal fw \"action\"\n")
				return errKindParse
			}
			args = rest
			continue
		case a == wordIndev:
			args = args[1:]
			if len(args) < 1 {
				r.errf("Illegal indev\n")
				return errKindParse
			}
			m.ops.str(maxMsg, xtcpnl.TcaFwIndev, cutName(args[0], ifNameSize)) // d[IFNAMSIZ+1]
		case a == helpWord:
			r.fwExplain()
			return errKindParse
		default:
			r.errf("What is \"%s\"?\n", a)
			r.fwExplain()
			return errKindParse
		}
		args = args[1:]
	}
	m.ops.end(tail)
	return nil
}

// routeExplain is f_route.c explain.
func (r *runner) routeExplain() {
	r.errf("%s", "Usage: ... route [ from REALM | fromif TAG ] [ to REALM ]\n"+
		"                [ classid CLASSID ] [ action ACTION_SPEC ]\n"+
		"       ACTION_SPEC := ... look at individual actions\n"+
		"       CLASSID := X:Y\n"+
		"\n"+
		"NOTE: CLASSID is parsed as hexadecimal input.\n")
}

// parseRouteFopt is f_route.c route_parse_opt: the attributes in argv
// order, and a handle tc computes from to, from, fromif and order when
// none is given (order masked to 7 bits, W98).
func parseRouteFopt(r *runner, m *fmod) error {
	if m.a.hasHandle {
		v, ok := getU32(m.handle, 0)
		if !ok {
			r.errf("Illegal \"handle\"\n")
			return errKindParse
		}
		m.w.Handle = v
	}
	args := m.rest
	if len(args) == 0 {
		return nil
	}
	tail := m.ops.begin(fwBound, xtcpnl.TcaOptions)
	rs := routeState{fh: 0xFFFF8000}
	for len(args) > 0 {
		next, step, err := r.routeWord(m, &rs, args)
		if err != nil {
			return err
		}
		args = next
		if step {
			args = args[1:]
		}
	}
	m.ops.end(tail)
	if rs.order != 0 {
		rs.fh = rs.fh&^0x7F00 | rs.order<<8&0x7F00
	}
	if m.w.Handle == 0 {
		m.w.Handle = rs.fh
	}
	return nil
}

// routeState is route_parse_opt's fh and order.
type routeState struct {
	fh, order uint32
}

// routeWord is one pass of route_parse_opt's loop; step is its argv++ at
// the bottom, which the action arm skips.
func (r *runner) routeWord(m *fmod, rs *routeState, args []string) ([]string, bool, error) {
	a := args[0]
	var err error
	switch {
	case matches(a, "to"), matches(a, "from"): // no prefix is both
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		if err := r.routeRealm(m, rs, matches(a, "to"), args[0]); err != nil {
			return nil, false, err
		}
	case matches(a, "fromif"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		id, err := r.nameToIndex(args[0])
		if err != nil {
			return nil, false, err
		}
		if id == 0 {
			r.errf("Illegal \"fromif\"\n")
			return nil, false, errKindParse
		}
		m.ops.u32(fwBound, xtcpnl.TcaRoute4Iif, id)
		rs.fh = rs.fh&0xFFFF | (0x8000|id)<<16
	case matches(a, wordClassid) || a == wordFlowid:
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		c, ok := tcClassid(args[0])
		if !ok {
			r.errf("Illegal \"classid\"\n")
			return nil, false, errKindParse
		}
		m.ops.u32(fwBound, xtcpnl.TcaRoute4Classid, c)
	case matches(a, "police"):
		rest, err := r.policeArm(m, args, xtcpnl.TcaRoute4Police)
		if err != nil {
			return nil, false, err
		}
		return rest, false, nil
	case matches(a, wordAction):
		v, err := r.nextArg(args)
		if err != nil {
			return nil, false, err
		}
		rest, ok, err := r.parseAction(m, v, xtcpnl.TcaRoute4Act)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			r.errf("Illegal \"action\"\n")
			return nil, false, errKindParse
		}
		return rest, false, nil
	case matches(a, "order"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		v, ok := getU32(args[0], 0)
		if !ok {
			r.errf("Illegal \"order\"\n")
			return nil, false, errKindParse
		}
		rs.order = v
	case a == helpWord:
		r.routeExplain()
		return nil, false, errKindParse
	default:
		r.errf("What is \"%s\"?\n", a)
		r.routeExplain()
		return nil, false, errKindParse
	}
	return args, true, nil
}

// routeRealm is the to and from arms' value: the realm, its attribute,
// and its bits in the handle tc computes.
func (r *runner) routeRealm(m *fmod, rs *routeState, to bool, v string) error {
	id, ok := r.rtrealmA2N(v)
	switch {
	case !ok && to:
		r.errf("Illegal \"to\"\n")
		return errKindParse
	case !ok:
		r.errf("Illegal \"from\"\n")
		return errKindParse
	case to:
		m.ops.u32(fwBound, xtcpnl.TcaRoute4To, id)
		rs.fh = rs.fh&^0x80FF | id&0xFF
	default:
		m.ops.u32(fwBound, xtcpnl.TcaRoute4From, id)
		rs.fh = rs.fh&0xFFFF | id<<16
	}
	return nil
}

// rtrealmA2N is rt_names.c rtnl_rtrealm_a2n: the one-entry cache, the
// realm table (read once, as rtnl_rtrealm_n2a reads it), then strtoul
// base 0 up to 255.
func (r *runner) rtrealmA2N(arg string) (uint32, bool) {
	c := &r.realmA2N
	if c.set && c.name == arg {
		return uint32(c.res & math.MaxUint32), true
	}
	t := &r.realms
	if !t.inited {
		if t.names[0] == "" {
			t.names[0] = wordUnknown // the table's static initializer
		}
		t.inited = true
		if r.realmTabInit(confEtcDirCst + "/rt_realms") {
			r.realmTabInit(r.sys.usrDir + "/rt_realms")
		}
	}
	for i, n := range t.names {
		if n != "" && n == arg {
			c.name, c.set, c.res = n, true, uint64(i)
			return uint32(i), true
		}
	}
	v, rest, ok := strtoul(arg, 0) // 0 when nothing is read
	c.res = v
	if !ok || rest != "" || v > 255 {
		return 0, false
	}
	return uint32(v), true
}

// matchallExplain is f_matchall.c explain, copied from u32's (W100).
func (r *runner) matchallExplain() {
	r.errf("%s", "Usage: ... matchall [skip_sw | skip_hw]\n"+
		"                 [ action ACTION_SPEC ] [ classid CLASSID ]\n"+
		"\n"+
		"Where: SELECTOR := SAMPLE SAMPLE ...\n"+
		"       FILTERID := X:Y:Z\n"+
		"       ACTION_SPEC := ... look at individual actions\n"+
		"\n"+
		"NOTE: CLASSID is parsed as hexadecimal input.\n")
}

// parseMatchallFopt is f_matchall.c matchall_parse_opt: the handle is
// strtol (F5), skip_hw and skip_sw step with NEXT_ARG, so either as the
// last word exits 255 (W101), and FLAGS comes after the loop.
func parseMatchallFopt(r *runner, m *fmod) error {
	var h int64
	if m.a.hasHandle {
		h = strtol(m.handle)
		if h == math.MinInt64 || h == math.MaxInt64 {
			r.errf("Illegal handle \"%s\", must be numeric.\n", m.handle)
			return errKindParse
		}
	}
	m.w.Handle = cint.LongBits(h)
	args := m.rest
	if len(args) == 0 {
		return nil
	}
	tail := m.ops.begin(maxMsg, xtcpnl.TcaOptions)
	var flags uint32
	for len(args) > 0 {
		a := args[0]
		var err error
		switch {
		case matches(a, wordClassid) || a == wordFlowid:
			if args, err = r.nextArg(args); err != nil {
				return err
			}
			c, ok := tcClassid(args[0])
			if !ok {
				r.errf("Illegal \"classid\"\n")
				return errKindParse
			}
			m.ops.u32(maxMsg, xtcpnl.TcaMatchallClassid, c)
		case matches(a, wordAction):
			v, err := r.nextArg(args)
			if err != nil {
				return err
			}
			rest, ok, err := r.parseAction(m, v, xtcpnl.TcaMatchallAct)
			if err != nil {
				return err
			}
			if !ok {
				r.errf("Illegal \"action\"\n")
				return errKindParse
			}
			args = rest
			continue
		case a == wordSkipHw, a == wordSkipSw:
			if args, err = r.nextArg(args); err != nil {
				return err
			}
			if a == wordSkipHw {
				flags |= xtcpnl.TcaClsFlagsSkipHw
			} else {
				flags |= xtcpnl.TcaClsFlagsSkipSw
			}
			continue
		case a == helpWord:
			r.matchallExplain()
			return errKindParse
		default:
			r.errf("What is \"%s\"?\n", a)
			r.matchallExplain()
			return errKindParse
		}
		args = args[1:]
	}
	if flags != 0 {
		if flags == xtcpnl.TcaClsFlagsSkipHw|xtcpnl.TcaClsFlagsSkipSw {
			r.errf("skip_hw and skip_sw are mutually exclusive\n")
			return errKindParse
		}
		m.ops.u32(maxMsg, xtcpnl.TcaMatchallFlags, flags)
	}
	m.ops.end(tail)
	return nil
}
