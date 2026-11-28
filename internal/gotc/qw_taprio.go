//go:build gotc_write

package gotc

import (
	"fmt"
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/q_taprio.c taprio_parse_opt at iproute2 v7.2.0.

// taprioSchedEntry is TCA_TAPRIO_SCHED_ENTRY, a member of the entry list.
const taprioSchedEntry = 1

func (r *runner) taprioExplain() {
	r.errf("Usage: ... taprio clockid CLOCKID\n" +
		"\t\t[num_tc NUMBER] [map P0 P1 ...]\n" +
		"\t\t[queues COUNT@OFFSET COUNT@OFFSET COUNT@OFFSET ...]\n" +
		"\t\t[ [sched-entry index cmd gate-mask interval] ... ]\n" +
		"\t\t[base-time time] [txtime-delay delay]\n" +
		"\t\t[fp FP0 FP1 FP2 ...]\n" +
		"\n" +
		"CLOCKID must be a valid SYS-V id (i.e. CLOCK_TAI)\n")
}

// getS64 is lib/utils.c get_s64: strtoll in base, all of it, no ERANGE.
func getS64(s string, base uint64) (int64, bool) {
	t := strings.TrimLeft(s, " \t\n\v\f\r")
	neg := false
	if t != "" && (t[0] == '+' || t[0] == '-') {
		neg, t = t[0] == '-', t[1:]
	}
	if t == "" || t[0] == '+' || t[0] == '-' || cIsSpace(t[0]) {
		return 0, false
	}
	mag, rest, ok, over := strtoulOver(t, base)
	if !ok || rest != "" || over {
		return 0, false
	}
	if neg {
		if mag >= 1<<63 {
			return 0, false // LLONG_MIN, and beyond, is ERANGE
		}
		n, _ := cint.NegInt64(mag)
		return n, true
	}
	if mag >= math.MaxInt64 {
		return 0, false
	}
	return cint.LongLong(mag), true
}

// taprioSchedItem is a struct sched_entry.
type taprioSchedItem struct {
	cmd            uint8
	mask, interval uint32
}

// taprioArgs is taprio_parse_opt's locals.
type taprioArgs struct {
	qoptState
	maxSdu                        [xtcpnl.TcQoptMaxQueueCst]uint32
	clockid                       int32
	cycleTimeExt, cycleTime, base int64
	entries                       []taprioSchedItem
	numMaxSdu                     uint32
	flags, txtimeDelay            uint32
}

// The words taprio_parse_opt takes more than twice.
const (
	wordBaseTime     = "base-time"
	wordCycleTime    = "cycle-time"
	wordCycleTimeExt = "cycle-time-extension"
	wordFlags        = "flags"
	wordTxtimeDelay  = "txtime-delay"
)

// The words etf, taprio, prio, fq and ets share.
const (
	wordClockid = "clockid"
	wordPriomap = "priomap"
	wordQuanta  = "quanta"
)

// taprioEntryCmd is str_to_entry_cmd: S, H and R.
func taprioEntryCmd(s string) (uint8, bool) {
	switch s {
	case "S":
		return 0, true // TC_TAPRIO_CMD_SET_GATES
	case "H":
		return 1, true // TC_TAPRIO_CMD_SET_AND_HOLD
	case "R":
		return 2, true // TC_TAPRIO_CMD_SET_AND_RELEASE
	}
	return 0, false
}

// errTaprioStop is a bad base-time, cycle-time or cycle-time-extension:
// PREV_ARG and break, so the request goes with what was parsed and the
// rest of argv unread, and no message (W34).
var errTaprioStop = fmt.Errorf("gotc: taprio stops parsing")

// taprioWord is one turn of taprio_parse_opt's loop; it returns the args
// left, args[0] the last word the turn took.
func (r *runner) taprioWord(t *taprioArgs, args []string) ([]string, error) {
	if rest, ok := t.listWord(args); ok {
		return rest, nil
	}
	if rest, ok, err := r.taprioScalarWord(t, args); ok {
		return rest, err
	}
	next := func() error {
		if len(args) < 2 {
			return r.incomplete()
		}
		args = args[1:]
		return nil
	}
	switch a := args[0]; a {
	case "num_tc":
		if err := next(); err != nil {
			return nil, err
		}
		v, ok := getU8(args[0], 10)
		if !ok {
			r.errf("Illegal \"num_tc\"\n")
			return nil, errKindParse
		}
		t.opt.NumTc = v
	case "max-sdu":
		args, _ = mqprioList(args, func(idx int, a string) bool {
			v, ok := getU32(a, 10)
			if ok {
				t.maxSdu[idx] = v
				t.numMaxSdu++
			}
			return ok
		})
		t.haveTcEntries = true
	case "sched-entry":
		explain := func() { r.errf("Usage: ... taprio ... sched-entry <cmd> <gate mask> <interval>\n") }
		if err := next(); err != nil {
			return nil, err
		}
		cmd, ok := taprioEntryCmd(args[0])
		if !ok {
			explain()
			return nil, errKindParse
		}
		if err := next(); err != nil {
			return nil, err
		}
		mask, ok := getU32(args[0], 16)
		if !ok {
			explain()
			return nil, errKindParse
		}
		if err := next(); err != nil {
			return nil, err
		}
		interval, ok := getU32(args[0], 0)
		if !ok {
			explain()
			return nil, errKindParse
		}
		t.entries = append(t.entries, taprioSchedItem{cmd, mask, interval})
	case helpWord:
		r.taprioExplain()
		return nil, errKindParse
	default:
		r.errf("Unknown argument\n") // the word unnamed (W35)
		return nil, errKindParse
	}
	return args, nil
}

// taprioScalarWord is the base-time, cycle-time, cycle-time-extension,
// clockid, flags and txtime-delay arms; ok false is a word that is none of
// them.
func (r *runner) taprioScalarWord(t *taprioArgs, args []string) (rest []string, ok bool, err error) {
	switch args[0] {
	case wordBaseTime, wordCycleTime, wordCycleTimeExt, wordClockid, wordFlags, wordTxtimeDelay:
	default:
		return nil, false, nil
	}
	next := func() error {
		if len(args) < 2 {
			return r.incomplete()
		}
		args = args[1:]
		return nil
	}
	dup := func(name string) error {
		r.errf("taprio: duplicate \"%s\" specification\n", name)
		return errKindParse
	}
	switch a := args[0]; a {
	case wordBaseTime, wordCycleTime, wordCycleTimeExt:
		if err := next(); err != nil {
			return nil, true, err
		}
		v := map[string]*int64{wordBaseTime: &t.base, wordCycleTime: &t.cycleTime, wordCycleTimeExt: &t.cycleTimeExt}[a]
		if a != wordBaseTime && *v != 0 {
			return nil, true, dup(a)
		}
		s, ok := getS64(args[0], 10)
		if !ok {
			return nil, true, errTaprioStop
		}
		*v = s
	case wordClockid:
		if err := next(); err != nil {
			return nil, true, err
		}
		if t.clockid != clockidInvalid {
			return nil, true, dup(wordClockid)
		}
		v, ok := getClockid(args[0])
		if !ok {
			r.errf("taprio: illegal value for \"clockid\": \"%s\".\n", args[0])
			r.errf("It must be a valid SYS-V id (i.e. CLOCK_TAI)\n")
			return nil, true, errKindParse
		}
		t.clockid = v
	case wordFlags, wordTxtimeDelay:
		if err := next(); err != nil {
			return nil, true, err
		}
		v := &t.flags
		if a == wordTxtimeDelay {
			v = &t.txtimeDelay
		}
		if *v != 0 {
			return nil, true, dup(a)
		}
		u, ok := getU32(args[0], 0)
		if !ok {
			return nil, true, errKindParse // no message (W35)
		}
		*v = u
	}
	return args, true, nil
}

// parseTaprioQopt is taprio_parse_opt.
func parseTaprioQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	t := &taprioArgs{clockid: clockidInvalid}
	for ; len(args) > 0; args = args[1:] {
		var err error
		args, err = r.taprioWord(t, args)
		if err == errTaprioStop {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if t.haveTcEntries && max(t.numMaxSdu, t.numFp) > xtcpnl.TcQoptMaxQueueCst {
		return nil, fmt.Errorf("%w: taprio with %d max-sdu or fp entries (tc reads past index %d)",
			errNotImplemented, max(t.numMaxSdu, t.numFp), xtcpnl.TcQoptMaxQueueCst)
	}
	return t.attrs, nil
}

// attrs is taprio's TCA_OPTIONS, a plain nest opened by hand: the scalar
// attributes when set, the TC_ENTRY nests, then the flagged entry list,
// sent even when empty.
func (t *taprioArgs) attrs(ab *xtcpnl.AttrBuilder) error {
	tail, err := ab.BeginNest(xtcpnl.TcaOptions)
	if err != nil {
		return err
	}
	if t.clockid != clockidInvalid {
		if err := ab.PutS32(xtcpnl.TcaTaprioAttrSchedClockid, t.clockid); err != nil {
			return err
		}
	}
	if t.flags != 0 {
		if err := ab.PutU32(xtcpnl.TcaTaprioAttrFlags, t.flags); err != nil {
			return err
		}
	}
	if t.opt.NumTc > 0 {
		var b [xtcpnl.TcMqprioQoptSizeCst]byte
		if err := ab.PutBytes(xtcpnl.TcaTaprioAttrPriomap, t.opt.Append(b[:0])); err != nil {
			return err
		}
	}
	if t.txtimeDelay != 0 {
		if err := ab.PutU32(xtcpnl.TcaTaprioAttrTxtimeDelay, t.txtimeDelay); err != nil {
			return err
		}
	}
	for _, s := range []struct {
		t uint16
		v int64
	}{{xtcpnl.TcaTaprioAttrSchedBaseTime, t.base}, {xtcpnl.TcaTaprioAttrSchedCycleTime, t.cycleTime},
		{xtcpnl.TcaTaprioAttrSchedCycleTimeExtension, t.cycleTimeExt}} {
		if s.v != 0 {
			if err := putU64(ab, s.t, cint.U64Bits(s.v)); err != nil {
				return err
			}
		}
	}
	if t.haveTcEntries {
		if err := t.tcEntries(ab); err != nil {
			return err
		}
	}
	l, err := ab.BeginNest(xtcpnl.TcaTaprioAttrSchedEntryList | unix.NLA_F_NESTED)
	if err != nil {
		return err
	}
	for _, e := range t.entries {
		a, err := ab.BeginNest(taprioSchedEntry)
		if err != nil {
			return err
		}
		if err := ab.PutU8(xtcpnl.TcaTaprioSchedEntryCmd, e.cmd); err != nil {
			return err
		}
		if err := putU32s(ab, []u32Attr{{xtcpnl.TcaTaprioSchedEntryGateMask, e.mask},
			{xtcpnl.TcaTaprioSchedEntryInterval, e.interval}}); err != nil {
			return err
		}
		if err := ab.EndNest(a); err != nil {
			return err
		}
	}
	if err := ab.EndNest(l); err != nil {
		return err
	}
	return ab.EndNest(tail)
}

// tcEntries is add_tc_entries: max(entries) flagged TC_ENTRY nests, each
// with MAX_SDU and FP for the indices that have them.
func (t *taprioArgs) tcEntries(ab *xtcpnl.AttrBuilder) error {
	for tc := range max(t.numMaxSdu, t.numFp) {
		l, err := ab.BeginNest(xtcpnl.TcaTaprioAttrTcEntry | unix.NLA_F_NESTED)
		if err != nil {
			return err
		}
		attrs := []u32Attr{{xtcpnl.TcaTaprioTcEntryIndex, tc}}
		if tc < t.numMaxSdu {
			attrs = append(attrs, u32Attr{xtcpnl.TcaTaprioTcEntryMaxSdu, t.maxSdu[tc]})
		}
		if tc < t.numFp {
			attrs = append(attrs, u32Attr{xtcpnl.TcaTaprioTcEntryFp, t.fp[tc]})
		}
		if err := putU32s(ab, attrs); err != nil {
			return err
		}
		if err := ab.EndNest(l); err != nil {
			return err
		}
	}
	return nil
}
