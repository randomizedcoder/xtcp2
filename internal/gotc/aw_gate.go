//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/m_gate.c parse_gate at iproute2 v7.2.0, with tc_util.c get_clockid
// (getClockid) and lib/utils_math.c get_size.

// gateEntryMax is add_gate_list's addattr_nest(n, 1024, …): each entry's
// nest is held to 1024 bytes of the whole message, so from about the 31st
// entry its header is refused and its end patches the first attribute
// after it (W293).
const gateEntryMax = 1024

// gateEntry is m_gate.c struct gate_entry.
type gateEntry struct {
	open      bool
	interval  uint32
	ipv       int32
	maxoctets int32
}

// gateExplain is m_gate.c explain, "pas" and all (W300).
func (r *runner) gateExplain() {
	r.errf("%s", "Usage: gate [ priority PRIO-SPEC ] [ base-time BASE-TIME ]\n"+
		"       [ cycle-time CYCLE-TIME ]\n"+
		"       [ cycle-time-ext CYCLE-TIME-EXT ]\n"+
		"       [ clockid CLOCKID ] [flags FLAGS]\n"+
		"       [ sched-entry GATE0 INTERVAL [ INTERNAL-PRIO-VALUE MAX-OCTETS ] ]\n"+
		"       [ sched-entry GATE1 INTERVAL [ INTERNAL-PRIO-VALUE MAX-OCTETS ] ]\n"+
		"       ......\n"+
		"       [ sched-entry GATEn INTERVAL [ INTERNAL-PRIO-VALUE MAX-OCTETS ] ]\n"+
		"       [ CONTROL ]\n"+
		"       GATEn := open | close\n"+
		"       INTERVAL : nanoseconds period of gate slot\n"+
		"       INTERNAL-PRIO-VALUE : internal priority decide which\n"+
		"                             rx queue number direct to.\n"+
		"                             default to be -1 which means wildcard.\n"+
		"       MAX-OCTETS : maximum number of MSDU octets that are\n"+
		"                    permitted to pas the gate during the\n"+
		"                    specified TimeInterval.\n"+
		"                    default to be -1 which means wildcard.\n"+
		"       CONTROL := pipe | drop | continue | pass |\n"+
		"                  goto chain <CHAIN_INDEX>\n")
}

// gateIncomplete is a sched-entry's failure: explain_entry_format, then
// "\"sched-entry\" is incomplete", a -1 (W300).
func (r *runner) gateIncomplete() {
	r.errf("Usage: sched-entry <open | close> <interval> [ <interval ipv> <octets max bytes> ]\n")
	r.errf("\"sched-entry\" is incomplete\n")
}

// gateArgs is parse_gate's locals.
type gateArgs struct {
	parm                  xtcpnl.TcGen
	clockid               int32
	base, cycle, cycleExt int64
	flags                 uint32
	prio                  int32
	entries               []gateEntry
}

// parseGate is parse_gate: the options in any order and any number of
// times, the last winning (W306), until a word that is none; then the
// control word, so `index` after it is the next action's kind (W303).
// A zero value is not sent, nor priority -1 (W299). A bad option value is
// invarg's exit(-1) (W301).
func (r *runner) parseGate(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	a := gateArgs{parm: xtcpnl.TcGen{Action: tcActPipe}, clockid: clockidInvalid, prio: -1}
	args, err := r.nextArg(args) // past "gate": a bare gate is incomplete
	if err != nil {
		return nil, false, err
	}
loop:
	for len(args) > 0 {
		var good bool
		switch {
		case matches(args[0], "index"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.parm.Index, good = getU32(args[0], 10); !good {
				return nil, false, r.invarg("index", args[0])
			}
		case matches(args[0], "priority"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.prio, good = getS32(args[0], 0); !good {
				return nil, false, r.invarg("priority", args[0])
			}
		case matches(args[0], "base-time"):
			if args, err = r.gateS64Time(args, &a.base, "base-time"); err != nil {
				return nil, false, err
			}
		case matches(args[0], "cycle-time"):
			if args, err = r.gateS64Time(args, &a.cycle, "cycle-time"); err != nil {
				return nil, false, err
			}
		case matches(args[0], "cycle-time-ext"):
			if args, err = r.gateS64Time(args, &a.cycleExt, "cycle-time-ext"); err != nil {
				return nil, false, err
			}
		case matches(args[0], "clockid"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.clockid, good = getClockid(args[0]); !good {
				return nil, false, r.invarg("clockid", args[0])
			}
		case matches(args[0], "flags"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.flags, good = getU32(args[0], 0); !good {
				return nil, false, r.invarg("flags", args[0])
			}
		case matches(args[0], "sched-entry"):
			var e gateEntry
			if args, e, good, err = r.gateSchedEntry(args); err != nil || !good {
				return nil, false, err
			}
			a.entries = append(a.entries, e)
		case matches(args[0], helpWord):
			r.gateExplain()
			return nil, false, exitCode(-1)
		default:
			break loop
		}
		args = args[1:]
	}
	if args, a.parm.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	if len(a.entries) == 0 && a.parm.Index == 0 {
		r.errf("gate: must add at least one entry\n")
		return nil, false, nil
	}
	a.put(ops, tcaID)
	return args, true, nil
}

// put is parse_gate's attributes: PARMS, then each nonzero option, then
// ENTRY_LIST, empty for `gate index N` (W305), each entry's nest held to
// 1024 (W293). A closed entry always carries ipv and maxoctets -1 (W304).
func (a *gateArgs) put(ops *fops, tcaID uint16) {
	le32 := func(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }
	le64 := func(v int64) []byte { return binary.LittleEndian.AppendUint64(nil, cint.U64Bits(v)) }
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaGateParms, a.parm.Append(nil))
	if a.prio != -1 {
		ops.put(maxMsg, xtcpnl.TcaGatePriority, le32(cint.Bits(a.prio)))
	}
	if a.flags != 0 {
		ops.put(maxMsg, xtcpnl.TcaGateFlags, le32(a.flags))
	}
	if a.base != 0 {
		ops.put(maxMsg, xtcpnl.TcaGateBaseTime, le64(a.base))
	}
	if a.cycle != 0 {
		ops.put(maxMsg, xtcpnl.TcaGateCycleTime, le64(a.cycle))
	}
	if a.cycleExt != 0 {
		ops.put(maxMsg, xtcpnl.TcaGateCycleTimeExt, le64(a.cycleExt))
	}
	if a.clockid != clockidInvalid {
		ops.put(maxMsg, xtcpnl.TcaGateClockid, le32(cint.Bits(a.clockid)))
	}
	list := ops.begin(maxMsg, xtcpnl.TcaGateEntryList|unix.NLA_F_NESTED)
	for _, e := range a.entries {
		en := ops.begin(gateEntryMax, xtcpnl.TcaGateOneEntry|unix.NLA_F_NESTED)
		if e.open {
			ops.put(maxMsg, xtcpnl.TcaGateEntryGate, nil)
		}
		ops.put(maxMsg, xtcpnl.TcaGateEntryInterval, le32(e.interval))
		ops.put(maxMsg, xtcpnl.TcaGateEntryIpv, le32(cint.Bits(e.ipv)))
		ops.put(maxMsg, xtcpnl.TcaGateEntryMaxOctets, le32(cint.Bits(e.maxoctets)))
		ops.end(en)
	}
	ops.end(list)
	ops.end(nest)
}

// gateS64Time is the base-time, cycle-time and cycle-time-ext arms:
// get_s64 base 10, else get_time64 (so -1 is u64 max and -1ms is invarg,
// W298), else invarg naming the option.
func (r *runner) gateS64Time(args []string, v *int64, name string) ([]string, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	if n, ok := getS64(args[0], 10); ok {
		*v = n
		return args, nil
	}
	n, ok, err := gateTime64(args[0])
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, r.invarg(name, args[0])
	}
	*v = n
	return args, nil
}

// gateTime64 is get_time64, refusing by name the strtod results tc casts
// to __s64 out of range, inf and nan among them: undefined behaviour
// (W297). Fractions truncate.
func gateTime64(s string) (int64, bool, error) {
	ns, p, erange := cStrtod(s)
	if p == s || ns < 0 || (math.IsInf(ns, 1) && erange) {
		return 0, false, nil
	}
	switch strings.ToLower(p) {
	case "":
	case "s", "sec", "secs":
		ns *= nsecPerSec
	case "ms", "msec", "msecs":
		ns *= nsecPerMsec
	case "us", "usec", "usecs":
		ns *= nsecPerUsec
	case "ns", "nsec", "nsecs":
	default:
		return 0, false, nil
	}
	if math.IsNaN(ns) || ns >= 1<<63 {
		return 0, false, fmt.Errorf("%w: gate time %q: tc casts %g to __s64, undefined behaviour (W297)",
			errNotImplemented, s, ns)
	}
	return cDoubleToI64(ns), true, nil
}

// gateState is get_gate_state: OPEN or CLOSE by strcasecmp.
func gateState(s string) (open, ok bool) {
	switch {
	case strings.EqualFold(s, "OPEN"):
		return true, true
	case strings.EqualFold(s, "CLOSE"):
		return false, true
	}
	return false, false
}

// gateSchedEntry is parse_gate's sched-entry arm, args at "sched-entry":
// the state, the interval (get_u32 base 0, else get_time64 within a u32),
// then an optional ipv (get_s32 base 0; a word that is none is read again
// as an option) and, after an ipv, an optional maxoctets (get_s32 base 0,
// else get_size, whose failure still keeps what it wrote and reads the
// word again, W295). rest is at the entry's last word. ok false is a -1.
func (r *runner) gateSchedEntry(args []string) (rest []string, e gateEntry, ok bool, err error) {
	e = gateEntry{ipv: -1, maxoctets: -1}
	if len(args) < 2 {
		r.gateIncomplete()
		return nil, e, false, nil
	}
	args = args[1:]
	if e.open, ok = gateState(args[0]); !ok {
		r.gateIncomplete()
		return nil, e, false, nil
	}
	if len(args) < 2 {
		r.gateIncomplete()
		return nil, e, false, nil
	}
	args = args[1:]
	var iv64 int64
	if e.interval, ok = getU32(args[0], 0); !ok {
		if iv64, ok, err = gateTime64(args[0]); err != nil {
			return nil, e, false, err
		}
		if !ok {
			r.gateIncomplete()
			return nil, e, false, nil
		}
	}
	if iv64 > math.MaxUint32 {
		r.errf("\"interval\" is too large\n")
		return nil, e, false, nil
	}
	if iv64 != 0 {
		e.interval = cint.LongBits(iv64)
	}
	if len(args) < 2 {
		return args, e, true, nil
	}
	ipv, good := getS32(args[1], 0)
	if !good {
		return args, e, true, nil // PREV_ARG
	}
	args = args[1:]
	e.ipv = ipv
	if !e.open {
		e.ipv = -1
	}
	if len(args) < 2 {
		return args, e, true, nil
	}
	ipvAt := args
	args = args[1:]
	var mu uint32
	if mo, good := getS32(args[0], 0); good {
		e.maxoctets = mo
	} else {
		var wrote bool
		mu, wrote, good = gateGetSize(args[0])
		if !wrote {
			return nil, e, false, fmt.Errorf("%w: gate maxoctets %q: get_size stores an uninitialised value (W294)",
				errNotImplemented, args[0])
		}
		if !good {
			args = ipvAt // PREV_ARG
		}
	}
	if mu > math.MaxInt32 {
		r.errf("\"maxoctets\" is too large\n")
		return nil, e, false, nil
	}
	if mu != 0 {
		e.maxoctets = cint.Int(mu)
	}
	if !e.open {
		e.maxoctets = -1
	}
	return args, e, true, nil
}

// gateGetSize is get_size as maxoctets meets it: wrote false is a
// get_size64 that returned before storing, whose caller then stores the
// uninitialised sz64 (W294); with wrote true, v is the low 32 bits of
// what it stored, also when ok is false (past floor or 32 bits, W295).
func gateGetSize(s string) (v uint32, wrote, ok bool) {
	sz, p, erange := cStrtod(s)
	if p == s || sz < 0 || (math.IsInf(sz, 1) && erange) {
		return 0, false, false
	}
	switch strings.ToLower(p) {
	case "", "b":
	case "kb", "k":
		sz *= 1024
	case "gb", "g":
		sz *= 1024 * 1024 * 1024
	case "gbit":
		sz *= 1024 * 1024 * 1024 / 8
	case "mb", "m":
		sz *= 1024 * 1024
	case "mbit":
		sz *= 1024 * 1024 / 8
	case "kbit":
		sz *= 1024 / 8
	default:
		return 0, false, false
	}
	v64 := cDoubleToU64(sz)
	return cint.Low32(v64), true, float64(v64) == math.Floor(sz) && v64 <= math.MaxUint32
}
