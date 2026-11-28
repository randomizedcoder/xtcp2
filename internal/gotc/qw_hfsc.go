//go:build gotc_write

package gotc

import (
	"fmt"
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/q_hfsc.c hfsc_parse_opt, hfsc_parse_class_opt and hfsc_get_sc at
// iproute2 v7.2.0.

func (r *runner) hfscExplainQdisc() {
	r.errf("Usage: ... hfsc [ default CLASSID ]\n" +
		"\n" +
		" default: default class for unclassified packets\n")
}

func (r *runner) hfscExplainClass() {
	r.errf("Usage: ... hfsc [ [ rt SC ] [ ls SC ] | [ sc SC ] ] [ ul SC ]\n" +
		"\n" +
		"SC := [ [ m1 BPS ] d SEC ] m2 BPS\n" +
		"\n" +
		" m1 : slope of first segment\n" +
		" d  : x-coordinate of intersection\n" +
		" m2 : slope of second segment\n" +
		"\n" +
		"Alternative format:\n" +
		"\n" +
		"SC := [ [ umax BYTE ] dmax SEC ] rate BPS\n" +
		"\n" +
		" umax : maximum unit of work\n" +
		" dmax : maximum delay\n" +
		" rate : rate\n" +
		"\n" +
		"Remarks:\n" +
		" - at least one of 'rt', 'ls' or 'sc' must be specified\n" +
		" - 'ul' can only be specified with 'ls' or 'sc'\n" +
		"\n")
}

func (r *runner) hfscExplain1(arg string) { r.errf("HFSC: Illegal \"%s\"\n", arg) }

// parseHfscQopt is hfsc_parse_opt: default is get_u16 base 16, its
// duplicate check on a nonzero value (W3). TCA_OPTIONS is always sent.
func parseHfscQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	var q xtcpnl.TcHfscQopt
	for ; len(args) > 0; args = args[1:] {
		switch a := args[0]; {
		case matches(a, "default"):
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if q.Defcls != 0 {
				r.errf("HFSC: Double \"default\"\n")
				return nil, errKindParse
			}
			v, ok := getU16(args[0], 16)
			if !ok {
				r.hfscExplain1("default")
				return nil, errKindParse
			}
			q.Defcls = v
		case matches(a, helpWord):
			r.hfscExplainQdisc()
			return nil, errKindParse
		default:
			r.errf("HFSC: What is \"%s\" ?\n", a)
			r.hfscExplainQdisc()
			return nil, errKindParse
		}
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		var b [xtcpnl.TcHfscQoptSizeCst]byte
		return ab.PutBytes(xtcpnl.TcaOptions, q.Append(b[:0]))
	}, nil
}

// parseHfscCopt is hfsc_parse_class_opt. rt, ls, sc and ul may repeat,
// the last one winning (W41); sc sets both rt and ls.
func parseHfscCopt(r *runner, args []string, dev string) (func(*xtcpnl.AttrBuilder) error, error) {
	var rsc, fsc, usc xtcpnl.TcServiceCurve
	var rscOK, fscOK, uscOK bool
	for ; len(args) > 0; args = args[1:] {
		a := args[0]
		var sc *xtcpnl.TcServiceCurve
		var name string
		switch {
		case matches(a, "rt"):
			sc, name = &rsc, "rt"
		case matches(a, "ls"):
			sc, name = &fsc, "ls"
		case matches(a, "sc"):
			sc, name = &rsc, "sc"
		case matches(a, "ul"):
			sc, name = &usc, "ul"
		case matches(a, helpWord):
			r.hfscExplainClass()
			return nil, errKindParse
		default:
			r.errf("HFSC: What is \"%s\" ?\n", a)
			r.hfscExplainClass()
			return nil, errKindParse
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		rest, err := r.hfscGetSc(args[1:], sc, dev)
		if err != nil {
			if err == errKindParse {
				r.hfscExplain1(name)
			}
			return nil, err
		}
		args = rest
		switch name {
		case "rt":
			rscOK = true
		case "ls":
			fscOK = true
		case "sc":
			fsc, rscOK, fscOK = rsc, true, true
		default:
			uscOK = true
		}
	}
	if !rscOK && !fscOK && !uscOK {
		r.errf("HFSC: no parameters given\n")
		r.hfscExplainClass()
		return nil, errKindParse
	}
	if uscOK && !fscOK {
		r.errf("HFSC: Upper-limit Service Curve without Link-Share Service Curve\n")
		r.hfscExplainClass()
		return nil, errKindParse
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		m, err := ab.BeginNest(xtcpnl.TcaOptions)
		if err != nil {
			return err
		}
		for _, c := range []struct {
			ok bool
			t  uint16
			sc xtcpnl.TcServiceCurve
		}{{rscOK, xtcpnl.TcaHfscRsc, rsc}, {fscOK, xtcpnl.TcaHfscFsc, fsc}, {uscOK, xtcpnl.TcaHfscUsc, usc}} {
			if !c.ok {
				continue
			}
			var b [xtcpnl.TcServiceCurveSizeCst]byte
			if err := ab.PutBytes(c.t, c.sc.Append(b[:0])); err != nil {
				return err
			}
		}
		return ab.EndNest(m)
	}, nil
}

// hfscGetSc is hfsc_get_sc: the m1/d/m2 form, else the umax/dmax/rate form
// from the same word, then the two-zero-slopes check. args[0] is the
// curve's first word; on success the returned args[0] is its last.
func (r *runner) hfscGetSc(args []string, sc *xtcpnl.TcServiceCurve, dev string) ([]string, error) {
	rest, err := r.hfscGetSc1(args, sc, dev)
	if err == errKindParse {
		rest, err = r.hfscGetSc2(args, sc, dev)
	}
	if err != nil {
		return nil, err
	}
	if sc.M1 == 0 && sc.M2 == 0 {
		r.errf("HFSC: Service Curve has two zero slopes\n")
		return nil, errKindParse
	}
	return rest, nil
}

// hfscRate is the m1, m2 and rate values: a '%' is get_percent_rate.
func (r *runner) hfscRate(name, v, dev string) (uint32, bool) {
	var rate uint32
	var ok bool
	if strings.Contains(v, "%") {
		rate, ok = r.getPercentRate(v, dev)
	} else {
		rate, ok = getRate(v)
	}
	if !ok {
		r.hfscExplain1(name)
	}
	return rate, ok
}

// time2ktime is tc_core.c tc_core_time2ktime: time * clock_factor, a
// double, into an unsigned int.
func (r *runner) time2ktime(t uint32) uint32 { return cDoubleToU32(float64(t) * r.core.clockFactor) }

// hfscGetSc1 is hfsc_get_sc1. NEXT_ARG exits (incomplete) even when the
// other form would have parsed the words.
func (r *runner) hfscGetSc1(args []string, sc *xtcpnl.TcServiceCurve, dev string) ([]string, error) {
	var m1, d, m2 uint32
	var ok bool
	if matches(args[0], "m1") {
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
		if m1, ok = r.hfscRate("m1", args[0], dev); !ok {
			return nil, errKindParse
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
	}
	if matches(args[0], "d") {
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
		if d, ok = getTime(args[0]); !ok {
			r.hfscExplain1("d")
			return nil, errKindParse
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
	}
	if !matches(args[0], "m2") {
		return nil, errKindParse
	}
	if len(args) < 2 {
		return nil, r.incomplete()
	}
	args = args[1:]
	if m2, ok = r.hfscRate("m2", args[0], dev); !ok {
		return nil, errKindParse
	}
	*sc = xtcpnl.TcServiceCurve{M1: m1, D: r.time2ktime(d), M2: m2}
	return args, nil
}

// hfscGetSc2 is hfsc_get_sc2. Its arithmetic is C's: umax *
// TIME_UNITS_PER_SEC in 32 bits (W39), a concave m1 converted from a
// double with no range check (W40). A convex curve at rate 0 divides by
// zero (SIGFPE in tc, W38): gotc refuses it.
func (r *runner) hfscGetSc2(args []string, sc *xtcpnl.TcServiceCurve, dev string) ([]string, error) {
	var umax, dmax, rate uint32
	var ok bool
	if matches(args[0], "umax") {
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
		if umax, ok = getSize(args[0]); !ok {
			r.hfscExplain1("umax")
			return nil, errKindParse
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
	}
	if matches(args[0], "dmax") {
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
		if dmax, ok = getTime(args[0]); !ok {
			r.hfscExplain1("dmax")
			return nil, errKindParse
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
	}
	if !matches(args[0], wordRate) {
		return nil, errKindParse
	}
	if len(args) < 2 {
		return nil, r.incomplete()
	}
	args = args[1:]
	if rate, ok = r.hfscRate(wordRate, args[0], dev); !ok {
		return nil, errKindParse
	}
	if umax != 0 && dmax == 0 {
		r.errf("HFSC: umax given but dmax is zero.\n")
		return nil, errKindParse
	}
	if dmax != 0 {
		if m1 := math.Ceil(float64(umax) * timeUnitsPerSec / float64(dmax)); m1 > float64(rate) {
			*sc = xtcpnl.TcServiceCurve{M1: cDoubleToU32(m1), D: r.time2ktime(dmax), M2: rate}
			return args, nil
		}
	}
	if rate == 0 {
		return nil, fmt.Errorf("%w: hfsc convex curve at rate 0 (tc divides by it, SIGFPE)", errNotImplemented)
	}
	*sc = xtcpnl.TcServiceCurve{D: r.time2ktime(dmax - umax*timeUnitsPerSec/rate), M2: rate}
	return args, nil
}
