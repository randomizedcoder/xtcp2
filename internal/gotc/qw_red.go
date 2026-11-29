//go:build gotc_write

package gotc

import (
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/q_red.c red_parse_opt, q_choke.c choke_parse_opt, q_gred.c
// gred_parse_opt and init_gred, tc_red.c's eval functions and tc_qevent.c's
// plain qevents, at iproute2 v7.2.0.

// redProbDefault is the parsers' default probability.
const redProbDefault = 0.02

// Words the red family shares.
const (
	wordAvpkt       = "avpkt"
	wordBandwidth   = "bandwidth"
	wordHarddrop    = "harddrop"
	wordProbability = "probability"
)

// redStab is tc_red_eval_idle_damping's sbuf.
type redStab [256]byte

// redEvalP and redEvalEwma (tc_red_eval_P and tc_red_eval_ewma) are
// qw_tbf.go's, which sfq's red mode ports. Plog's difference is a C int
// of the unsigned difference, so a gap of 2^31 or more is negative (W57);
// avpkt 0 makes the EWMA's a a NaN, which fails without a message (W58).

// cDoubleToU8 is C's (unsigned char) of a double on x86-64: cvttsd2si
// 32-bit (INT_MIN when out of range or NaN), then the low byte. A gcc -O2
// probe gives 300 -> 44, 256.5 -> 0, 3e9 -> 0, -1 -> 255.
func cDoubleToU8(v float64) uint8 {
	if math.IsNaN(v) || v >= 1<<31 || v <= -(1<<31)-1 {
		return 0
	}
	return uint8(int32(v) & 0xff)
}

// redEvalIdleDamping is tc_red_eval_idle_damping: Scell_log and the stab.
// 1<<Wlog and i<<clog are C ints. Each entry is a double stored in a u8
// before the 31 clamp; the xmit time is at least one tick, so an entry is
// at most 254*ln 2 and that store never wraps, but it is C's all the same.
func (r *runner) redEvalIdleDamping(wlog int, avpkt, bps uint32, sbuf *redStab) int {
	xmit := float64(r.core.calcXmittime(uint64(bps), uint64(avpkt)))
	lW := -math.Log(1.0-1.0/float64(cint.Int(uint32(1)<<uint(wlog)))) / xmit
	maxtime := 31 / lW
	clog := 0
	for ; clog < 32; clog++ {
		if maxtime/float64(cint.Int(uint32(1)<<uint(clog))) < 512 {
			break
		}
	}
	if clog >= 32 {
		return -1
	}
	sbuf[0] = 0
	for i := 1; i < 255; i++ {
		sbuf[i] = cDoubleToU8(float64(cint.Int(uint32(i)<<uint(clog))) * lW)
		if sbuf[i] > 31 {
			sbuf[i] = 31
		}
	}
	sbuf[255] = 31
	return clog
}

// cSscanfDouble is sscanf(s, "%lg", &d) == 1. Unlike strtod, glibc's
// scanf consumes the longest prefix that could still become a number and
// never backs up, so a prefix that stops short of a complete number fails:
// "1e", "1e+", "0x", "0x1p", "in", "infin", "nan(1". A complete number
// followed by other characters ("0.02junk", "infx", "0x1g") converts.
func cSscanfDouble(s string) (float64, bool) {
	s = strings.TrimLeft(s, " \t\n\v\f\r")
	n, ok := scanfFloatPrefix(s)
	if !ok {
		return 0, false
	}
	v, _, _ := cStrtod(s[:n])
	return v, true
}

// scanfFloatPrefix is the length scanf's %lg consumes from s, and whether
// those characters are a complete floating-point number.
func scanfFloatPrefix(s string) (int, bool) {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	if i < len(s) && (s[i]|0x20 == 'i' || s[i]|0x20 == 'n') {
		return scanfFloatWord(s, i)
	}
	digit, exp := isDecDigit, byte('e')
	if i+1 < len(s) && s[i] == '0' && s[i+1]|0x20 == 'x' {
		i += 2
		digit, exp = isHexDigit, 'p'
	}
	nd := 0
	for i < len(s) && digit(s[i]) {
		i, nd = i+1, nd+1
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && digit(s[i]) {
			i, nd = i+1, nd+1
		}
	}
	if nd == 0 {
		return i, false
	}
	if i < len(s) && s[i]|0x20 == exp {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		ne := 0
		for i < len(s) && isDecDigit(s[i]) {
			i, ne = i+1, ne+1
		}
		if ne == 0 {
			return i, false
		}
	}
	return i, true
}

// scanfFloatWord is scanfFloatPrefix for "inf", "infinity", "nan" and
// "nan(chars)", starting at s[i].
func scanfFloatWord(s string, i int) (int, bool) {
	word := "nan"
	if s[i]|0x20 == 'i' {
		word = "infinity"
	}
	k := 0
	for k < len(word) && i+k < len(s) && s[i+k]|0x20 == word[k] {
		k++
	}
	i += k
	switch {
	case word == "infinity":
		return i, k == 3 || k == 8
	case k < 3:
		return i, false
	case i < len(s) && s[i] == '(':
		i++
		for i < len(s) && (isDecDigit(s[i]) || s[i]|0x20 >= 'a' && s[i]|0x20 <= 'z' || s[i] == '_') {
			i++
		}
		if i < len(s) && s[i] == ')' {
			return i + 1, true
		}
		return i, false
	}
	return i, true
}

func isDecDigit(c byte) bool { return c >= '0' && c <= '9' }

func isHexDigit(c byte) bool { return isDecDigit(c) || c|0x20 >= 'a' && c|0x20 <= 'f' }

// redBandwidth is the parsers' bandwidth: a '%' is get_percent_rate, else
// get_rate (32-bit, W16).
func (r *runner) redBandwidth(v, dev string) (uint32, bool) {
	var rate uint32
	var ok bool
	if strings.Contains(v, "%") {
		rate, ok = r.getPercentRate(v, dev)
	} else {
		rate, ok = getRate(v)
	}
	if !ok {
		r.errf("Illegal \"bandwidth\"\n")
	}
	return rate, ok
}

// redMaxP is `max_P = probability * pow(2, 32)` into a __u32 (W43).
func redMaxP(p float64) uint32 { return cDoubleToU32(p * (1 << 32)) }

// redQevent is a qevent_plain: block_idx, 0 for unset.
type redQevent struct {
	name  string
	attr  uint16
	block uint32
}

// qeventParse is qevent_parse with qevent_parse_plain: args[0] is the
// qevent's name. It returns the args after the block words.
func (r *runner) qeventParse(qe []redQevent, args []string) ([]string, error) {
	name := args[0]
	for i := range qe {
		if name != qe[i].name {
			continue
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
		if qe[i].block != 0 {
			r.errf("Duplicate qevent\n")
			return nil, errKindParse
		}
		for len(args) > 0 && args[0] == "block" {
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if qe[i].block != 0 {
				r.errf("Qevent block index already specified\n")
				return nil, errKindParse
			}
			v, ok := getUnsigned(args[0], 10)
			if !ok || v == 0 {
				r.errf("Illegal qevent block index\n")
				return nil, errKindParse
			}
			qe[i].block = v
			args = args[1:] // NEXT_ARG_FWD
		}
		if qe[i].block == 0 {
			r.errf("Unspecified qevent block index\n")
			return nil, errKindParse
		}
		return args, nil
	}
	r.errf("Unknown qevent `%s'\n", name)
	return nil, errKindParse
}

func (r *runner) redExplain() {
	r.errf("Usage: ... red\tlimit BYTES [min BYTES] [max BYTES] avpkt BYTES [burst PACKETS]\n" +
		"\t\t[adaptive] [probability PROBABILITY] [bandwidth KBPS]\n" +
		"\t\t[ecn] [harddrop] [nodrop]\n" +
		"\t\t[qevent early_drop block IDX] [qevent mark block IDX]\n")
}

// redSupportedFlags is RED_SUPPORTED_FLAGS: TC_RED_HISTORIC_FLAGS |
// TC_RED_NODROP.
const redSupportedFlags = xtcpnl.TcRedEcn | xtcpnl.TcRedHarddrop | xtcpnl.TcRedAdaptative | xtcpnl.TcRedNodrop

// redArgs is red_parse_opt's locals.
type redArgs struct {
	opt                xtcpnl.TcRedQopt
	burst, avpkt, rate uint32
	prob               float64
	flags              uint32
	qe                 []redQevent
	sbuf               redStab
}

// redSize is a get_size word: limit, min, max, avpkt.
func (r *runner) redSize(word, v string, dst *uint32) bool {
	n, ok := getSize(v)
	if !ok {
		r.errf("Illegal \"%s\"\n", word)
		return false
	}
	*dst = n
	return true
}

// redWord is one turn of red_parse_opt's loop on a word with a value.
func (r *runner) redWord(e *redArgs, word, v, dev string) bool {
	var ok bool
	switch word {
	case wordLimit:
		return r.redSize(word, v, &e.opt.Limit)
	case wordMin:
		return r.redSize(word, v, &e.opt.QthMin)
	case wordMax:
		return r.redSize(word, v, &e.opt.QthMax)
	case wordAvpkt:
		return r.redSize(word, v, &e.avpkt)
	case wordBurst:
		if e.burst, ok = getUnsigned(v, 0); !ok {
			r.errf("Illegal \"burst\"\n")
		}
		return ok
	case wordProbability:
		if e.prob, ok = cSscanfDouble(v); !ok {
			r.errf("Illegal \"probability\"\n")
		}
		return ok
	default: // bandwidth
		e.rate, ok = r.redBandwidth(v, dev)
		return ok
	}
}

// parseRedQopt is red_parse_opt.
func parseRedQopt(r *runner, args []string, dev string) (func(*xtcpnl.AttrBuilder) error, error) {
	e := &redArgs{prob: redProbDefault, qe: []redQevent{
		{"early_drop", xtcpnl.TcaRedEarlyDropBlock, 0}, {wordMark, xtcpnl.TcaRedMarkBlock, 0}}}
	for len(args) > 0 {
		a := args[0]
		switch a {
		case wordLimit, wordMin, wordMax, wordBurst, wordAvpkt, wordProbability, wordBandwidth:
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if !r.redWord(e, a, args[0], dev) {
				return nil, errKindParse
			}
		case wordEcn:
			e.flags |= xtcpnl.TcRedEcn
		case wordHarddrop:
			e.flags |= xtcpnl.TcRedHarddrop
		case "nodrop":
			e.flags |= xtcpnl.TcRedNodrop
		case "adaptative", "adaptive":
			e.flags |= xtcpnl.TcRedAdaptative
		case helpWord:
			r.redExplain()
			return nil, errKindParse
		default:
			if !matches(a, "qevent") {
				r.errf("What is \"%s\"?\n", a)
				r.redExplain()
				return nil, errKindParse
			}
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			rest, err := r.qeventParse(e.qe, args[1:])
			if err != nil {
				return nil, err
			}
			args = rest
			continue
		}
		args = args[1:]
	}
	if e.opt.Limit == 0 || e.avpkt == 0 {
		r.errf("RED: Required parameter (limit, avpkt) is missing\n")
		return nil, errKindParse
	}
	if !r.redFinish(e, "RED") {
		return nil, errKindParse
	}
	return e.attrs, nil
}

// redFinish is red_parse_opt's defaults and evals, after the loop: the
// thresholds (Floyd's), burst from them (3*avpkt in 32 bits, W56), the
// 10Mbit default, then Wlog, Plog and Scell_log. red checks neither limit
// against max nor min against max (W57).
func (r *runner) redFinish(e *redArgs, who string) bool {
	if e.opt.QthMax == 0 {
		if e.opt.QthMin != 0 {
			e.opt.QthMax = e.opt.QthMin * 3
		} else {
			e.opt.QthMax = e.opt.Limit / 4
		}
	}
	if e.opt.QthMin == 0 {
		e.opt.QthMin = e.opt.QthMax / 3
	}
	if e.burst == 0 {
		e.burst = (2*e.opt.QthMin + e.opt.QthMax) / (3 * e.avpkt)
	}
	if e.rate == 0 {
		e.rate, _ = getRate("10Mbit")
		r.errf("%s: set bandwidth to 10Mbit\n", who)
	}
	return r.redEvals(e, who, e.opt.QthMin, e.opt.QthMax)
}

// redEvals is the three evals and their messages, shared by red, choke and
// gred; qmin and qmax are what each passes (choke's are multiplied by
// avpkt in 32 bits, W44).
func (r *runner) redEvals(e *redArgs, who string, qmin, qmax uint32) bool {
	parm := r.redEvalEwma(qmin, e.burst, e.avpkt)
	if parm < 0 {
		r.errf("%s: failed to calculate EWMA constant.\n", who)
		return false
	}
	if parm >= 10 {
		if who == "CHOKE" {
			r.errf("%s: WARNING. Burst %d seems to be too large.\n", who, cint.Int(e.burst))
		} else {
			r.errf("%s: WARNING. Burst %d seems to be too large.\n", who, e.burst)
		}
	}
	e.opt.Wlog = uint8(parm & 0xff)
	if parm = redEvalP(qmin, qmax, e.prob); parm < 0 {
		r.errf("%s: failed to calculate probability.\n", who)
		return false
	}
	e.opt.Plog = uint8(parm & 0xff)
	if parm = r.redEvalIdleDamping(int(e.opt.Wlog), e.avpkt, e.rate, &e.sbuf); parm < 0 {
		r.errf("%s: failed to calculate idle damping table.\n", who)
		return false
	}
	e.opt.ScellLog = uint8(parm & 0xff)
	return true
}

// attrs is red_parse_opt's TCA_OPTIONS: PARMS (flags never set in it),
// STAB, MAX_P, FLAGS as a bitfield32, then the qevents set.
func (e *redArgs) attrs(ab *xtcpnl.AttrBuilder) error {
	tail, err := ab.BeginNest(xtcpnl.TcaOptions)
	if err != nil {
		return err
	}
	var q [xtcpnl.TcRedQoptSizeCst]byte
	var bf [xtcpnl.NlaBitfield32SizeCst]byte
	for _, put := range []func() error{
		func() error { return ab.PutBytes(xtcpnl.TcaRedParms, e.opt.Append(q[:0])) },
		func() error { return ab.PutBytes(xtcpnl.TcaRedStab, e.sbuf[:]) },
		func() error { return ab.PutU32(xtcpnl.TcaRedMaxP, redMaxP(e.prob)) },
		func() error {
			return ab.PutBytes(xtcpnl.TcaRedFlags, xtcpnl.AppendNlaBitfield32(bf[:0], e.flags, redSupportedFlags))
		},
	} {
		if err := put(); err != nil {
			return err
		}
	}
	for _, q := range e.qe {
		if q.block != 0 {
			if err := ab.PutU32(q.attr, q.block); err != nil {
				return err
			}
		}
	}
	return ab.EndNest(tail)
}

func (r *runner) chokeExplain() {
	r.errf("Usage: ... choke limit PACKETS bandwidth KBPS [ecn]\n" +
		"\t\t [ min PACKETS ] [ max PACKETS ] [ burst PACKETS ]\n")
}

// chokeWord is one turn of choke_parse_opt's loop on a word with a value:
// limit, min, max and burst are get_unsigned base 0, avpkt get_size.
func (r *runner) chokeWord(e *redArgs, word, v, dev string) bool {
	var ok bool
	var dst *uint32
	switch word {
	case wordLimit:
		dst = &e.opt.Limit
	case wordMin:
		dst = &e.opt.QthMin
	case wordMax:
		dst = &e.opt.QthMax
	case wordBurst:
		dst = &e.burst
	default:
		return r.redWord(e, word, v, dev) // avpkt, probability, bandwidth
	}
	if *dst, ok = getUnsigned(v, 0); !ok {
		r.errf("Illegal \"%s\"\n", word)
	}
	return ok
}

// parseChokeQopt is choke_parse_opt: limit, min, max and burst are packets;
// the evals see min*avpkt and max*avpkt in 32 bits (W44).
func parseChokeQopt(r *runner, args []string, dev string) (func(*xtcpnl.AttrBuilder) error, error) {
	e := &redArgs{prob: redProbDefault, avpkt: 1000}
	ecn := false
	for ; len(args) > 0; args = args[1:] {
		switch a := args[0]; a {
		case wordLimit, wordMin, wordMax, wordBurst, wordAvpkt, wordProbability, wordBandwidth:
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if !r.chokeWord(e, a, args[0], dev) {
				return nil, errKindParse
			}
		case wordEcn:
			ecn = true
		case helpWord:
			r.chokeExplain()
			return nil, errKindParse
		default:
			r.errf("What is \"%s\"?\n", a)
			r.chokeExplain()
			return nil, errKindParse
		}
	}
	if e.rate == 0 || e.opt.Limit == 0 {
		r.errf("Required parameter (bandwidth, limit) is missing\n")
		return nil, errKindParse
	}
	if e.opt.QthMax == 0 {
		e.opt.QthMax = e.opt.Limit / 4
	}
	if e.opt.QthMin == 0 {
		e.opt.QthMin = e.opt.QthMax / 3
	}
	if e.burst == 0 {
		e.burst = (2*e.opt.QthMin + e.opt.QthMax) / 3
	}
	if e.opt.QthMax > e.opt.Limit {
		r.errf("\"max\" is larger than \"limit\"\n")
		return nil, errKindParse
	}
	if e.opt.QthMin >= e.opt.QthMax {
		r.errf("\"min\" is not smaller than \"max\"\n")
		return nil, errKindParse
	}
	if !r.redEvals(e, "CHOKE", e.opt.QthMin*e.avpkt, e.opt.QthMax*e.avpkt) {
		return nil, errKindParse
	}
	if ecn {
		e.opt.Flags |= xtcpnl.TcRedEcn
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		tail, err := ab.BeginNest(xtcpnl.TcaOptions)
		if err != nil {
			return err
		}
		var q [xtcpnl.TcRedQoptSizeCst]byte
		if err := ab.PutBytes(xtcpnl.TcaChokeParms, e.opt.Append(q[:0])); err != nil {
			return err
		}
		if err := ab.PutBytes(xtcpnl.TcaChokeStab, e.sbuf[:]); err != nil {
			return err
		}
		if err := ab.PutU32(xtcpnl.TcaChokeMaxP, redMaxP(e.prob)); err != nil {
			return err
		}
		return ab.EndNest(tail)
	}, nil
}

func (r *runner) gredExplain() {
	r.errf("Usage: tc qdisc { add | replace | change } ... gred setup vqs NUMBER\n" +
		"           default DEFAULT_VQ [ grio ] [ limit BYTES ] [ecn] [harddrop]\n" +
		"       tc qdisc change ... gred vq VQ [ prio VALUE ] limit BYTES\n" +
		"           min BYTES max BYTES avpkt BYTES [ burst PACKETS ]\n" +
		"           [ probability PROBABILITY ] [ bandwidth KBPS ] [ecn] [harddrop]\n")
}

// strtol10 is strtol(s, NULL, 10) on a 64-bit long: saturating, 0 when no
// digit is read.
func strtol10(s string) int64 {
	t := strings.TrimLeft(s, " \t\n\v\f\r")
	neg := false
	if t != "" && (t[0] == '+' || t[0] == '-') {
		neg, t = t[0] == '-', t[1:]
	}
	if t == "" || t[0] == '+' || t[0] == '-' || cIsSpace(t[0]) {
		return 0
	}
	mag, _, ok, over := strtoulOver(t, 10)
	switch {
	case !ok:
		return 0
	case neg && (over || mag > 1<<63):
		return math.MinInt64
	case neg:
		n, _ := cint.NegInt64(mag)
		return n
	case over || mag > math.MaxInt64:
		return math.MaxInt64
	}
	return cint.LongLong(mag)
}

// gredSetup is init_gred: the setup words after `setup`. default is
// checked against the vqs given so far (W45). It sets NLM_F_CREATE.
func gredSetup(r *runner, args []string) (func(*xtcpnl.AttrBuilder) error, error) {
	opt := xtcpnl.TcGredSopt{DefDP: xtcpnl.GredMaxDPsCst}
	var limit uint32
	for ; len(args) > 0; args = args[1:] {
		a := args[0]
		var ok bool
		switch a {
		case "vqs", "DPs":
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if opt.DPs, ok = getUnsigned(args[0], 10); !ok {
				r.errf("Illegal \"vqs\"\n")
				return nil, errKindParse
			}
			if opt.DPs > xtcpnl.GredMaxDPsCst {
				r.errf("GRED: only %d VQs are currently supported\n", xtcpnl.GredMaxDPsCst)
				return nil, errKindParse
			}
		case "default":
			if opt.DPs == 0 {
				r.errf("\"default\" must be defined after \"vqs\"\n")
				return nil, errKindParse
			}
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if opt.DefDP, ok = getUnsigned(args[0], 10); !ok {
				r.errf("Illegal \"default\"\n")
				return nil, errKindParse
			}
			if opt.DefDP >= opt.DPs {
				r.errf("\"default\" must be less than \"vqs\"\n")
				return nil, errKindParse
			}
		case "grio":
			opt.Grio = 1
		case wordLimit:
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if !r.redSize(wordLimit, args[0], &limit) {
				return nil, errKindParse
			}
		case wordEcn:
			opt.Flags |= xtcpnl.TcRedEcn
		case wordHarddrop:
			opt.Flags |= xtcpnl.TcRedHarddrop
		case helpWord:
			r.gredExplain()
			return nil, errKindParse
		default:
			r.errf("What is \"%s\"?\n", a)
			r.gredExplain()
			return nil, errKindParse
		}
	}
	if opt.DPs == 0 || opt.DefDP == xtcpnl.GredMaxDPsCst {
		r.errf("Illegal gred setup parameters\n")
		return nil, errKindParse
	}
	r.nlFlags |= unix.NLM_F_CREATE
	return func(ab *xtcpnl.AttrBuilder) error {
		tail, err := ab.BeginNest(xtcpnl.TcaOptions)
		if err != nil {
			return err
		}
		var b [xtcpnl.TcGredSoptSizeCst]byte
		if err := ab.PutBytes(xtcpnl.TcaGredDps, opt.Append(b[:0])); err != nil {
			return err
		}
		if limit != 0 {
			if err := ab.PutU32(xtcpnl.TcaGredLimit, limit); err != nil {
				return err
			}
		}
		return ab.EndNest(tail)
	}, nil
}

// gredArgs is gred_parse_opt's locals beside redArgs.
type gredArgs struct {
	redArgs
	q     xtcpnl.TcGredQopt
	flags uint32
	ok    int
}

// gredWord is one turn of gred_parse_opt's loop on a word with a value.
// prio is strtol base 10 with no check, into a u8 (W42).
func (r *runner) gredWord(g *gredArgs, word, v, dev string) bool {
	var ok bool
	switch word {
	case "vq", "DP":
		if g.q.DP, ok = getUnsigned(v, 10); !ok {
			r.errf("Illegal \"vq\"\n")
			return false
		}
		if g.q.DP >= xtcpnl.GredMaxDPsCst {
			r.errf("GRED: only %d VQs are currently supported\n", xtcpnl.GredMaxDPsCst)
			return false
		}
		return true
	case wordPrio:
		g.q.Prio = uint8(strtol10(v) & 0xff)
		return true
	case wordLimit:
		return r.redSize(word, v, &g.q.Limit)
	case wordMin:
		return r.redSize(word, v, &g.q.QthMin)
	case wordMax:
		return r.redSize(word, v, &g.q.QthMax)
	}
	return r.redWord(&g.redArgs, word, v, dev) // burst, avpkt, probability, bandwidth
}

// parseGredQopt is gred_parse_opt: `setup` hands the words after it to
// init_gred unless a counted word came first; ecn and harddrop are not
// counted, so before setup they are dropped (W46).
func parseGredQopt(r *runner, args []string, dev string) (func(*xtcpnl.AttrBuilder) error, error) {
	g := &gredArgs{redArgs: redArgs{prob: redProbDefault}, q: xtcpnl.TcGredQopt{DP: xtcpnl.GredMaxDPsCst}}
	for ; len(args) > 0; args = args[1:] {
		switch a := args[0]; a {
		case "setup":
			if g.ok != 0 {
				r.errf("Illegal \"setup\"\n")
				return nil, errKindParse
			}
			return gredSetup(r, args[1:])
		case wordLimit, wordMin, wordMax, "vq", "DP", wordBurst, wordAvpkt, wordProbability, wordPrio, wordBandwidth:
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if !r.gredWord(g, a, args[0], dev) {
				return nil, errKindParse
			}
			g.ok++
		case wordEcn:
			g.flags |= xtcpnl.TcRedEcn
		case wordHarddrop:
			g.flags |= xtcpnl.TcRedHarddrop
		case helpWord:
			r.gredExplain()
			return nil, errKindParse
		default:
			r.errf("What is \"%s\"?\n", a)
			r.gredExplain()
			return nil, errKindParse
		}
	}
	if g.ok == 0 {
		r.gredExplain()
		return nil, errKindParse
	}
	if g.q.DP == xtcpnl.GredMaxDPsCst || g.q.Limit == 0 || g.q.QthMin == 0 || g.q.QthMax == 0 || g.avpkt == 0 {
		r.errf("Required parameter (vq, limit, min, max, avpkt) is missing\n")
		return nil, errKindParse
	}
	if g.burst == 0 {
		g.burst = (2*g.q.QthMin + g.q.QthMax) / (3 * g.avpkt)
		r.errf("GRED: set burst to %d\n", g.burst)
	}
	if g.rate == 0 {
		g.rate, _ = getRate("10Mbit")
		r.errf("GRED: set bandwidth to 10Mbit\n")
	}
	if !r.redEvals(&g.redArgs, "GRED", g.q.QthMin, g.q.QthMax) {
		return nil, errKindParse
	}
	g.q.Wlog, g.q.Plog, g.q.ScellLog = g.opt.Wlog, g.opt.Plog, g.opt.ScellLog
	return g.attrs, nil
}

// attrs is gred_parse_opt's TCA_OPTIONS: PARMS, STAB, MAX_P, then a VQ
// list of one entry with the DP and its flags.
func (g *gredArgs) attrs(ab *xtcpnl.AttrBuilder) error {
	tail, err := ab.BeginNest(xtcpnl.TcaOptions)
	if err != nil {
		return err
	}
	var q [xtcpnl.TcGredQoptSizeCst]byte
	if err := ab.PutBytes(xtcpnl.TcaGredParms, g.q.Append(q[:0])); err != nil {
		return err
	}
	if err := ab.PutBytes(xtcpnl.TcaGredStab, g.sbuf[:]); err != nil {
		return err
	}
	if err := ab.PutU32(xtcpnl.TcaGredMaxP, redMaxP(g.prob)); err != nil {
		return err
	}
	vqs, err := ab.BeginNest(xtcpnl.TcaGredVqList)
	if err != nil {
		return err
	}
	entry, err := ab.BeginNest(xtcpnl.TcaGredVqEntry)
	if err != nil {
		return err
	}
	if err := ab.PutU32(xtcpnl.TcaGredVqDp, g.q.DP); err != nil {
		return err
	}
	if err := ab.PutU32(xtcpnl.TcaGredVqFlags, g.flags); err != nil {
		return err
	}
	if err := ab.EndNest(entry); err != nil {
		return err
	}
	if err := ab.EndNest(vqs); err != nil {
		return err
	}
	return ab.EndNest(tail)
}
