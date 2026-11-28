//go:build gotc_write

package gotc

import (
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/q_drr.c, q_qfq.c, q_multiq.c, q_cbs.c and q_etf.c parse_opt and
// parse_class_opt at iproute2 v7.2.0, with tc_util.c get_clockid.

// whatIs is the kinds' `What is "%s"?` for an unknown word.
func (r *runner) whatIs(a string) { r.errf("What is \"%s\"?\n", a) }

// parseDrrQopt is drr_parse_opt: no options.
func parseDrrQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	if len(args) > 0 {
		if args[0] != helpWord {
			r.whatIs(args[0])
		}
		r.errf("Usage: ... drr\n")
		return nil, errKindParse
	}
	return nil, nil
}

// parseDrrCopt is drr_parse_class_opt: TCA_OPTIONS always, with one
// TCA_DRR_QUANTUM for each quantum given (a repeat is sent twice).
func parseDrrCopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	explain2 := func() { r.errf("Usage: ... drr quantum SIZE\n") }
	var quanta []u32Attr
	for ; len(args) > 0; args = args[1:] {
		switch args[0] {
		case wordQuantum:
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			v, ok := getSize(args[0])
			if !ok {
				r.errf("Illegal \"quantum\"\n")
				return nil, errKindParse
			}
			quanta = append(quanta, u32Attr{xtcpnl.TcaDrrQuantum, v})
		case helpWord:
			explain2()
			return nil, errKindParse
		default:
			r.whatIs(args[0])
			explain2()
			return nil, errKindParse
		}
	}
	return optionsNest(quanta), nil
}

// optionsNest is addattr_nest(TCA_OPTIONS) around the u32 attributes.
func optionsNest(attrs []u32Attr) func(*xtcpnl.AttrBuilder) error {
	return func(ab *xtcpnl.AttrBuilder) error {
		m, err := ab.BeginNest(xtcpnl.TcaOptions)
		if err != nil {
			return err
		}
		if err := putU32s(ab, attrs); err != nil {
			return err
		}
		return ab.EndNest(m)
	}
}

// parseQfqQopt is qfq_parse_opt: any word fails; one that is a prefix of
// "help" skips the "What is" line.
func parseQfqQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	if len(args) > 0 {
		if !matches(args[0], helpWord) {
			r.whatIs(args[0])
		}
		r.errf("Usage: ... qfq\n")
		return nil, errKindParse
	}
	return nil, nil
}

// parseQfqCopt is qfq_parse_class_opt: weight and maxpkt as get_u32 base
// 10, each sent as given, in argv order.
func parseQfqCopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	explain := func() { r.errf("Usage: ... qfq weight NUMBER maxpkt BYTES\n") }
	var attrs []u32Attr
	for ; len(args) > 0; args = args[1:] {
		var t uint16
		var name string
		switch a := args[0]; {
		case matches(a, "weight"):
			t, name = xtcpnl.TcaQfqWeight, "weight"
		case matches(a, "maxpkt"):
			t, name = xtcpnl.TcaQfqLmax, "maxpkt"
		case a == helpWord:
			explain()
			return nil, errKindParse
		default:
			r.whatIs(a)
			explain()
			return nil, errKindParse
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
		v, ok := getU32(args[0], 10)
		if !ok {
			r.errf("Illegal \"%s\"\n", name)
			return nil, errKindParse
		}
		attrs = append(attrs, u32Attr{t, v})
	}
	return optionsNest(attrs), nil
}

// parseMultiqQopt is multiq_parse_opt: a zeroed tc_multiq_qopt.
func parseMultiqQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	if len(args) > 0 {
		if args[0] != helpWord {
			r.whatIs(args[0])
		}
		r.errf("Usage: ... multiq [help]\n")
		return nil, errKindParse
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		var b [xtcpnl.TcMultiqQoptSizeCst]byte
		return ab.PutBytes(xtcpnl.TcaOptions, xtcpnl.TcMultiqQopt{}.Append(b[:0]))
	}, nil
}

// parseCbsQopt is cbs_parse_opt. Each option's duplicate check is on a
// nonzero value (W3), so `hicredit 0 hicredit 5` passes.
func parseCbsQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	explain := func() {
		r.errf("Usage: ... cbs hicredit BYTES locredit BYTES sendslope BPS idleslope BPS\n" +
			"\t   [offload 0|1]\n")
	}
	var opt xtcpnl.TcCbsQopt
	for ; len(args) > 0; args = args[1:] {
		a := args[0]
		var s32 *int32
		var name string
		switch {
		case matches(a, "offload"):
			name = "offload"
		case matches(a, "hicredit"):
			s32, name = &opt.Hicredit, "hicredit"
		case matches(a, "locredit"):
			s32, name = &opt.Locredit, "locredit"
		case matches(a, "sendslope"):
			s32, name = &opt.Sendslope, "sendslope"
		case matches(a, "idleslope"):
			s32, name = &opt.Idleslope, "idleslope"
		case a == helpWord:
			explain()
			return nil, errKindParse
		default:
			r.errf("cbs: unknown parameter \"%s\"\n", a)
			explain()
			return nil, errKindParse
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
		if (s32 == nil && opt.Offload != 0) || (s32 != nil && *s32 != 0) {
			r.errf("cbs: duplicate \"%s\" specification\n", name)
			return nil, errKindParse
		}
		var ok bool
		if s32 == nil {
			opt.Offload, ok = getU8(args[0], 0)
		} else {
			*s32, ok = getS32(args[0], 0)
		}
		if !ok {
			r.errf("cbs: illegal value for \"%s\": \"%s\"\n", name, args[0])
			return nil, errKindParse
		}
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		m, err := ab.BeginNest(xtcpnl.TcaOptions)
		if err != nil {
			return err
		}
		var b [xtcpnl.TcCbsQoptSizeCst]byte
		if err := ab.PutBytes(xtcpnl.TcaCbsParms, opt.Append(b[:0])); err != nil {
			return err
		}
		return ab.EndNest(m)
	}, nil
}

// The tc_etf_qopt flags (pkt_sched.h:992-994).
const (
	etfDeadlineModeOn = 1 << 0
	etfOffloadOn      = 1 << 1
	etfSkipSockCheck  = 1 << 2
)

// clockNames is tc_util.c clockt_map: the clocks a qdisc can use.
var clockNames = []struct {
	name string
	id   int32
}{{"BOOTTIME", 7}, {"MONOTONIC", 1}, {"REALTIME", 0}, {"TAI", 11}}

// getClockid is tc_util.c get_clockid: a "CLOCK_" anywhere in the word
// (strcasestr) drops the word's first six bytes, then the rest is matched
// without case.
func getClockid(s string) (int32, bool) {
	if strings.Contains(strings.ToUpper(s), "CLOCK_") {
		s = s[len("CLOCK_"):]
	}
	for _, c := range clockNames {
		if strings.EqualFold(c.name, s) {
			return c.id, true
		}
	}
	return 0, false
}

// parseEtfQopt is etf_parse_opt; delta's duplicate check is on a nonzero
// value (W3). TCA_OPTIONS is opened by hand (addattr_l with no data) and
// closed over TCA_ETF_PARMS: a plain nest's bytes.
func parseEtfQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	explain := func() {
		r.errf("Usage: ... etf delta NANOS clockid CLOCKID [offload] [deadline_mode]\n" +
			"CLOCKID must be a valid SYS-V id (i.e. CLOCK_TAI)\n")
	}
	dup := func(name string) error {
		r.errf("etf: duplicate \"%s\" specification\n", name)
		return errKindParse
	}
	opt := xtcpnl.TcEtfQopt{Clockid: clockidInvalid}
	flag := func(bit uint32, name string) error {
		if opt.Flags&bit != 0 {
			return dup(name)
		}
		opt.Flags |= bit
		return nil
	}
	for ; len(args) > 0; args = args[1:] {
		a := args[0]
		var err error
		switch {
		case matches(a, "offload"):
			err = flag(etfOffloadOn, "offload")
		case matches(a, "deadline_mode"):
			err = flag(etfDeadlineModeOn, "deadline_mode")
		case matches(a, "delta"):
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if opt.Delta != 0 {
				return nil, dup("delta")
			}
			v, ok := getS32(args[0], 0)
			if !ok {
				r.errf("etf: illegal value for \"delta\": \"%s\"\n", args[0])
				return nil, errKindParse
			}
			opt.Delta = v
		case matches(a, wordClockid):
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if opt.Clockid != clockidInvalid {
				return nil, dup(wordClockid)
			}
			v, ok := getClockid(args[0])
			if !ok {
				r.errf("etf: illegal value for \"clockid\": \"%s\".\n"+
					"It must be a valid SYS-V id (i.e. CLOCK_TAI)\n", args[0])
				return nil, errKindParse
			}
			opt.Clockid = v
		case a == "skip_sock_check":
			err = flag(etfSkipSockCheck, "skip_sock_check")
		case a == helpWord:
			explain()
			return nil, errKindParse
		default:
			r.errf("etf: unknown parameter \"%s\"\n", a)
			explain()
			return nil, errKindParse
		}
		if err != nil {
			return nil, err
		}
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		m, err := ab.BeginNest(xtcpnl.TcaOptions)
		if err != nil {
			return err
		}
		var b [xtcpnl.TcEtfQoptSizeCst]byte
		if err := ab.PutBytes(xtcpnl.TcaEtfParms, opt.Append(b[:0])); err != nil {
			return err
		}
		return ab.EndNest(m)
	}, nil
}
