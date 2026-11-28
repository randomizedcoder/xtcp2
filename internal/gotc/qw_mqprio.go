//go:build gotc_write

package gotc

import (
	"fmt"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/q_mqprio.c mqprio_parse_opt at iproute2 v7.2.0.

// pkt_sched.h's mqprio and frame-preemption values.
const (
	mqprioModeChannel  = 1 // TC_MQPRIO_MODE_CHANNEL; TC_MQPRIO_MODE_DCB is 0
	mqprioShaperBwRate = 1 // TC_MQPRIO_SHAPER_BW_RATE; TC_MQPRIO_SHAPER_DCB is 0
	mqprioFMode        = 0x1
	mqprioFShaper      = 0x2
	mqprioFMinRate     = 0x4
	mqprioFMaxRate     = 0x8
	tcFpExpress        = 1
	tcFpPreemptible    = 2
)

func (r *runner) mqprioExplain() {
	r.errf("Usage: ... mqprio\t[num_tc NUMBER] [map P0 P1 ...]\n" +
		"\t\t\t[queues count1@offset1 count2@offset2 ...] " +
		"[hw 1|0]\n" +
		"\t\t\t[fp FP0 FP1 FP2 ...]\n" +
		"\t\t\t[mode dcb|channel]\n" +
		"\t\t\t[shaper bw_rlimit SHAPER_PARAMS]\n" +
		"Where: SHAPER_PARAMS := { min_rate MIN_RATE1 MIN_RATE2 ...|\n" +
		"\t\t\t  max_rate MAX_RATE1 MAX_RATE2 ... }\n")
}

// mqprioArgs is mqprio_parse_opt's locals.
type mqprioArgs struct {
	opt              xtcpnl.TcMqprioQopt
	minRate, maxRate [xtcpnl.TcQoptMaxQueueCst]uint64
	shaper, mode     uint16
	fp               [xtcpnl.TcQoptMaxQueueCst]uint32
	haveTcEntries    bool
	cntOffPairs      int
	numFp            uint32
	flags            uint32
}

// strtokAt is strtok(s, "@") then strtok(NULL, "@"): the first two runs
// of non-'@' bytes; ok2 false is the second strtok's NULL.
func strtokAt(s string) (tok1 string, ok1 bool, tok2 string, ok2 bool) {
	var toks []string
	for _, t := range strings.Split(s, "@") {
		if t != "" {
			toks = append(toks, t)
		}
	}
	switch len(toks) {
	case 0:
		return "", false, "", false
	case 1:
		return toks[0], true, "", false
	}
	return toks[0], true, toks[1], true
}

// mqprioList is one of the inner loops (map, queues, fp, min_rate,
// max_rate): while idx < TC_QOPT_MAX_QUEUE and NEXT_ARG_OK, take the next
// word with take, which returns false for PREV_ARG and break. It returns
// the args left (args[0] the last word taken, or the keyword) and idx.
func mqprioList(args []string, take func(idx int, a string) bool) ([]string, int) {
	idx := 0
	for idx < xtcpnl.TcQoptMaxQueueCst && len(args) > 1 {
		if !take(idx, args[1]) {
			break
		}
		args = args[1:]
		idx++
	}
	return args, idx
}

// mqprioRates is min_rate and max_rate: the values, then too few of them
// is an error only when no word follows (W32).
func (r *runner) mqprioRateList(m *mqprioArgs, args []string, rates *[xtcpnl.TcQoptMaxQueueCst]uint64, what string) ([]string, error) {
	args, idx := mqprioList(args, func(idx int, a string) bool {
		v, ok := getRate64(a)
		if ok {
			rates[idx] = v
		}
		return ok
	})
	if idx < int(m.opt.NumTc) && len(args) <= 1 {
		r.errf("Incomplete arguments, %s values expected\n", what)
		return nil, errKindParse
	}
	return args, nil
}

// mqprioWord is one turn of mqprio_parse_opt's loop; it returns the args
// left, args[0] the last word the turn took.
func (r *runner) mqprioWord(m *mqprioArgs, args []string) ([]string, error) {
	next := func() error {
		if len(args) < 2 {
			return r.incomplete()
		}
		args = args[1:]
		return nil
	}
	switch a := args[0]; {
	case a == "num_tc", a == "hw":
		if err := next(); err != nil {
			return nil, err
		}
		v, ok := getU8(args[0], 10)
		if !ok {
			r.errf("Illegal \"%s\"\n", a)
			return nil, errKindParse
		}
		if a == "hw" {
			m.opt.Hw = v
		} else {
			m.opt.NumTc = v
		}
	case a == "map":
		var idx int
		args, idx = mqprioList(args, func(idx int, a string) bool {
			v, ok := getU8(a, 10)
			if ok {
				m.opt.PrioTcMap[idx] = v
			}
			return ok
		})
		for ; idx < xtcpnl.TcQoptMaxQueueCst; idx++ {
			m.opt.PrioTcMap[idx] = 0
		}
	case a == "queues":
		// A repeat restarts idx but keeps counting pairs (W30); a count
		// parsed before a bad offset stays.
		args, _ = mqprioList(args, func(idx int, a string) bool {
			t1, ok1, t2, ok2 := strtokAt(a)
			c, good := getU16(t1, 10)
			if !ok1 || !good {
				return false
			}
			m.opt.Count[idx] = c
			o, good := getU16(t2, 10)
			if !ok2 || !good {
				return false
			}
			m.opt.Offset[idx] = o
			m.cntOffPairs++
			return true
		})
	case a == "fp":
		// A repeat restarts idx but keeps counting entries (W28).
		args, _ = mqprioList(args, func(idx int, a string) bool {
			switch a {
			case "E":
				m.fp[idx] = tcFpExpress
			case "P":
				m.fp[idx] = tcFpPreemptible
			default:
				return false
			}
			m.numFp++
			return true
		})
		m.haveTcEntries = true
	case m.opt.Hw != 0 && a == "mode": // only after a nonzero hw (W31)
		if err := next(); err != nil {
			return nil, err
		}
		switch v := args[0]; {
		case matches(v, "dcb"):
			m.mode = 0
		case matches(v, "channel"):
			m.mode = mqprioModeChannel
		default:
			r.errf("Illegal mode (%s)\n", v)
			return nil, errKindParse
		}
		if m.mode != 0 {
			m.flags |= mqprioFMode
		}
	case m.opt.Hw != 0 && a == "shaper":
		if err := next(); err != nil {
			return nil, err
		}
		switch v := args[0]; {
		case matches(v, "dcb"):
			m.shaper = 0
		case matches(v, "bw_rlimit"):
			m.shaper = mqprioShaperBwRate
			if len(args) <= 1 {
				r.errf("Incomplete shaper arguments\n")
				return nil, errKindParse
			}
		default:
			r.errf("Illegal shaper (%s)\n", v)
			return nil, errKindParse
		}
		if m.shaper != 0 {
			m.flags |= mqprioFShaper
		}
	case m.shaper == mqprioShaperBwRate && a == "min_rate":
		var err error
		if args, err = r.mqprioRateList(m, args, &m.minRate, "min_rate"); err != nil {
			return nil, err
		}
		m.flags |= mqprioFMinRate
	case m.shaper == mqprioShaperBwRate && a == "max_rate":
		var err error
		if args, err = r.mqprioRateList(m, args, &m.maxRate, "max_rate"); err != nil {
			return nil, err
		}
		m.flags |= mqprioFMaxRate
	case a == helpWord:
		r.mqprioExplain()
		return nil, errKindParse
	default:
		return nil, r.invarg("unknown argument", a) // exit 255 (W33)
	}
	return args, nil
}

// parseMqprioQopt is mqprio_parse_opt.
func parseMqprioQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	m := &mqprioArgs{opt: xtcpnl.TcMqprioQopt{
		NumTc:     8,
		PrioTcMap: [16]uint8{0, 1, 2, 3, 4, 5, 6, 7, 0, 1, 1, 1, 3, 3, 3, 3},
		Hw:        1,
	}}
	for ; len(args) > 0; args = args[1:] {
		var err error
		if args, err = r.mqprioWord(m, args); err != nil {
			return nil, err
		}
	}
	if m.cntOffPairs > int(m.opt.NumTc) {
		r.errf("queues count/offset pair count %d can not be higher than given num_tc %d\n",
			m.cntOffPairs, m.opt.NumTc)
		return nil, errKindParse
	}
	if m.haveTcEntries && m.numFp > xtcpnl.TcQoptMaxQueueCst {
		return nil, fmt.Errorf("%w: mqprio with %d fp entries (tc reads past fp[%d])",
			errNotImplemented, m.numFp, xtcpnl.TcQoptMaxQueueCst)
	}
	return m.attrs, nil
}

// attrs is mqprio's TCA_OPTIONS: the struct, then MODE, SHAPER, the
// TC_ENTRY nests and the rate nests, all inside it (BeginNestData).
func (m *mqprioArgs) attrs(ab *xtcpnl.AttrBuilder) error {
	var b [xtcpnl.TcMqprioQoptSizeCst]byte
	tail, err := ab.BeginNestData(xtcpnl.TcaOptions, m.opt.Append(b[:0]))
	if err != nil {
		return err
	}
	if m.flags&mqprioFMode != 0 {
		if err := ab.PutU16(xtcpnl.TcaMqprioMode, m.mode); err != nil {
			return err
		}
	}
	if m.flags&mqprioFShaper != 0 {
		if err := ab.PutU16(xtcpnl.TcaMqprioShaper, m.shaper); err != nil {
			return err
		}
	}
	if m.haveTcEntries {
		for tc := range m.numFp {
			l, err := ab.BeginNest(xtcpnl.TcaMqprioTcEntry | unix.NLA_F_NESTED)
			if err != nil {
				return err
			}
			if err := putU32s(ab, []u32Attr{{xtcpnl.TcaMqprioTcEntryIndex, tc},
				{xtcpnl.TcaMqprioTcEntryFp, m.fp[tc]}}); err != nil {
				return err
			}
			if err := ab.EndNest(l); err != nil {
				return err
			}
		}
	}
	for _, rs := range []struct {
		flag  uint32
		t     uint16
		rates *[xtcpnl.TcQoptMaxQueueCst]uint64
	}{{mqprioFMinRate, xtcpnl.TcaMqprioMinRate64, &m.minRate}, {mqprioFMaxRate, xtcpnl.TcaMqprioMaxRate64, &m.maxRate}} {
		if m.flags&rs.flag == 0 {
			continue
		}
		start, err := ab.BeginNest(rs.t | unix.NLA_F_NESTED)
		if err != nil {
			return err
		}
		for _, v := range rs.rates {
			if err := putU64(ab, rs.t, v); err != nil {
				return err
			}
		}
		if err := ab.EndNest(start); err != nil {
			return err
		}
	}
	return ab.EndNest(tail)
}
