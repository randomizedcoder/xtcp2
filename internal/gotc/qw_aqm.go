//go:build gotc_write

package gotc

import (
	"math"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/q_codel.c, q_pie.c, q_fq_pie.c and q_hhf.c (flat u32 attributes),
// q_sfb.c, q_plug.c and q_skbprio.c parse_opt at iproute2 v7.2.0.

// flatHow is how a flat option's value is read.
type flatHow uint8

const (
	flatUnsigned flatHow = iota // get_unsigned base 0
	flatTime                    // get_time (no range check, W10)
	flatSize                    // get_size
)

// flatItem is one option, in the order its attribute is emitted. A value
// is sent when it differs from unset (0, or ~0 for codel's ce_threshold:
// so 0 cannot be sent, the recorded "zero means unset"); a tri-state
// (on/off words, an int that starts at -1) when either word was given.
type flatItem struct {
	word  string // a value's word; "" for a tri-state
	how   flatHow
	bound uint32 // 0: none
	ge    bool   // bound is ">= bound" (fq_pie ecn_prob), else "> bound"
	unset uint32
	on    string // a tri-state's words
	off   string
	attr  uint16
}

// flatSpec is one kind's options and usage.
type flatSpec struct {
	usage  string
	nested bool // TCA_OPTIONS | NLA_F_NESTED (fq_pie)
	items  []flatItem
}

// pieMax is ALPHA_MAX and BETA_MAX in q_pie.c and q_fq_pie.c.
const pieMax = 32

// Words the flat kinds share.
const (
	wordTupdate = "tupdate"
	wordNoecn   = "noecn"
)

// pieTris are pie's and fq_pie's three tri-states, in emission order.
func pieTris(ecn, bytemode, dq uint16) []flatItem {
	return []flatItem{
		{on: wordEcn, off: wordNoecn, attr: ecn},
		{on: wordBytemode, off: "nobytemode", attr: bytemode},
		{on: wordDqRateEstimator, off: "no_dq_rate_estimator", attr: dq},
	}
}

var (
	codelSpec = flatSpec{
		usage: "Usage: ... codel [ limit PACKETS ] [ target TIME ]\n" +
			"\t\t [ interval TIME ] [ ecn | noecn ]\n" +
			"\t\t [ ce_threshold TIME ]\n",
		items: []flatItem{
			{word: wordLimit, how: flatUnsigned, attr: xtcpnl.TcaCodelLimit},
			{word: wordInterval, how: flatTime, attr: xtcpnl.TcaCodelInterval},
			{word: wordTarget, how: flatTime, attr: xtcpnl.TcaCodelTarget},
			{on: wordEcn, off: wordNoecn, attr: xtcpnl.TcaCodelEcn},
			{word: wordCeThreshold, how: flatTime, unset: math.MaxUint32, attr: xtcpnl.TcaCodelCeThreshold},
		},
	}
	pieSpec = flatSpec{
		usage: "Usage: ... pie [ limit PACKETS ] [ target TIME ]\n" +
			"               [ tupdate TIME ] [ alpha ALPHA ] [ beta BETA ]\n" +
			"               [ bytemode | nobytemode ] [ ecn | noecn ]\n" +
			"               [ dq_rate_estimator | no_dq_rate_estimator ]\n",
		items: append([]flatItem{
			{word: wordLimit, how: flatUnsigned, attr: xtcpnl.TcaPieLimit},
			{word: wordTupdate, how: flatTime, attr: xtcpnl.TcaPieTupdate},
			{word: wordTarget, how: flatTime, attr: xtcpnl.TcaPieTarget},
			{word: wordAlpha, how: flatUnsigned, bound: pieMax, attr: xtcpnl.TcaPieAlpha},
			{word: wordBeta, how: flatUnsigned, bound: pieMax, attr: xtcpnl.TcaPieBeta},
		}, pieTris(xtcpnl.TcaPieEcn, xtcpnl.TcaPieBytemode, xtcpnl.TcaPieDqRateEstimator)...),
	}
	fqPieSpec = flatSpec{
		usage: "Usage: ... fq_pie [ limit PACKETS ] [ flows NUMBER ]\n" +
			"                  [ target TIME ] [ tupdate TIME ]\n" +
			"                  [ alpha NUMBER ] [ beta NUMBER ]\n" +
			"                  [ quantum BYTES ] [ memory_limit BYTES ]\n" +
			"                  [ ecn_prob PERCENTAGE ] [ [no]ecn ]\n" +
			"                  [ [no]bytemode ] [ [no_]dq_rate_estimator ]\n",
		nested: true,
		items: append([]flatItem{
			{word: wordLimit, how: flatUnsigned, attr: xtcpnl.TcaFqPieLimit},
			{word: wordFlows, how: flatUnsigned, attr: xtcpnl.TcaFqPieFlows},
			{word: wordTarget, how: flatTime, attr: xtcpnl.TcaFqPieTarget},
			{word: wordTupdate, how: flatTime, attr: xtcpnl.TcaFqPieTupdate},
			{word: wordAlpha, how: flatUnsigned, bound: pieMax, attr: xtcpnl.TcaFqPieAlpha},
			{word: wordBeta, how: flatUnsigned, bound: pieMax, attr: xtcpnl.TcaFqPieBeta},
			{word: wordQuantum, how: flatSize, attr: xtcpnl.TcaFqPieQuantum},
			{word: wordMemoryLimit, how: flatSize, attr: xtcpnl.TcaFqPieMemoryLimit},
			{word: "ecn_prob", how: flatUnsigned, bound: 100, ge: true, attr: xtcpnl.TcaFqPieEcnProb},
		}, pieTris(xtcpnl.TcaFqPieEcn, xtcpnl.TcaFqPieBytemode, xtcpnl.TcaFqPieDqRateEstimator)...),
	}
	hhfSpec = flatSpec{
		usage: "Usage: ... hhf\t[ limit PACKETS ] [ quantum BYTES]\n" +
			"\t\t[ hh_limit NUMBER ]\n" +
			"\t\t[ reset_timeout TIME ]\n" +
			"\t\t[ admit_bytes BYTES ]\n" +
			"\t\t[ evict_timeout TIME ]\n" +
			"\t\t[ non_hh_weight NUMBER ]\n",
		items: []flatItem{
			{word: wordLimit, how: flatUnsigned, attr: xtcpnl.TcaHhfBacklogLimit},
			{word: wordQuantum, how: flatUnsigned, attr: xtcpnl.TcaHhfQuantum},
			{word: "hh_limit", how: flatUnsigned, attr: xtcpnl.TcaHhfHhFlowsLimit},
			{word: "reset_timeout", how: flatTime, attr: xtcpnl.TcaHhfResetTimeout},
			{word: "admit_bytes", how: flatUnsigned, attr: xtcpnl.TcaHhfAdmitBytes},
			{word: "evict_timeout", how: flatTime, attr: xtcpnl.TcaHhfEvictTimeout},
			{word: "non_hh_weight", how: flatUnsigned, attr: xtcpnl.TcaHhfNonHhWeight},
		},
	}
)

// flatParser is a flat kind's parse_opt: each word looked up in the spec,
// then the attributes in its order.
func flatParser(spec *flatSpec) kindParser {
	return func(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
		vals := make([]int64, len(spec.items))
		for i, it := range spec.items {
			if it.word != "" {
				vals[i] = int64(it.unset)
			} else {
				vals[i] = -1
			}
		}
		for ; len(args) > 0; args = args[1:] {
			a := args[0]
			if a == helpWord {
				r.errf("%s", spec.usage)
				return nil, errKindParse
			}
			i, v, found := spec.lookup(a)
			if !found {
				r.errf("What is \"%s\"?\n", a)
				r.errf("%s", spec.usage)
				return nil, errKindParse
			}
			if spec.items[i].word == "" {
				vals[i] = v
				continue
			}
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			n, ok := spec.items[i].read(args[0])
			if !ok {
				r.errf("Illegal \"%s\"\n", a)
				return nil, errKindParse
			}
			vals[i] = int64(n)
		}
		return func(ab *xtcpnl.AttrBuilder) error {
			t := xtcpnl.TcaOptions
			if spec.nested {
				t |= unix.NLA_F_NESTED
			}
			tail, err := ab.BeginNest(t)
			if err != nil {
				return err
			}
			for i, it := range spec.items {
				if err := it.put(ab, vals[i]); err != nil {
					return err
				}
			}
			return ab.EndNest(tail)
		}, nil
	}
}

// lookup finds a word: a value's index, or a tri-state's index and value.
func (s *flatSpec) lookup(a string) (int, int64, bool) {
	for i, it := range s.items {
		switch a {
		case "":
		case it.word:
			return i, 0, true
		case it.on:
			return i, 1, true
		case it.off:
			return i, 0, true
		}
	}
	return 0, 0, false
}

// read is a value word's parse and bound.
func (it flatItem) read(v string) (uint32, bool) {
	var n uint32
	var ok bool
	switch it.how {
	case flatTime:
		n, ok = getTime(v)
	case flatSize:
		n, ok = getSize(v)
	default:
		n, ok = getUnsigned(v, 0)
	}
	if ok && it.bound != 0 && (n > it.bound || it.ge && n == it.bound) {
		ok = false
	}
	return n, ok
}

// put is the item's attribute when it is set: a u32 for a value, a C int
// (0 or 1) for a tri-state.
func (it flatItem) put(ab *xtcpnl.AttrBuilder, v int64) error {
	if it.word == "" {
		if v == -1 {
			return nil
		}
		return ab.PutU32(it.attr, uint32(v&1))
	}
	n := uint32(v & math.MaxUint32)
	if n == it.unset {
		return nil
	}
	return ab.PutU32(it.attr, n)
}

func (r *runner) sfbExplain() {
	r.errf("Usage: ... sfb [ rehash SECS ] [ db SECS ]\n" +
		"\t    [ limit PACKETS ] [ max PACKETS ] [ target PACKETS ]\n" +
		"\t    [ increment FLOAT ] [ decrement FLOAT ]\n" +
		"\t    [ penalty_rate PPS ] [ penalty_burst PACKETS ]\n")
}

// sfbGetProb is q_sfb.c get_prob: strtod, then [0, 1], then
// (u32)(d*SFB_MAX_PROB + 0.5). A NaN passes the range check (W52's class)
// and converts as x86 does.
func sfbGetProb(arg string) (uint32, bool) {
	if arg == "" {
		return 0, false
	}
	d, rest, _ := cStrtod(arg)
	if rest == arg || d < 0.0 || d > 1.0 {
		return 0, false
	}
	return cDoubleToU32(d*sfbMaxProb + 0.5), true
}

// sfbField is a pointer to an sfb word's field.
func sfbField(o *xtcpnl.TcSfbQopt, word string) (*uint32, bool) {
	switch word {
	case "rehash":
		return &o.RehashInterval, false
	case "db":
		return &o.WarmupTime, false
	case wordLimit:
		return &o.Limit, false
	case wordMax:
		return &o.Max, false
	case wordTarget:
		return &o.BinSize, false
	case "increment":
		return &o.Increment, true
	case "decrement":
		return &o.Decrement, true
	case "penalty_rate":
		return &o.PenaltyRate, false
	case "penalty_burst":
		return &o.PenaltyBurst, false
	}
	return nil, false
}

// parseSfbQopt is sfb_parse_opt: no help word (W59), get_u32 base 0, and
// max and target derived from each other in 32 bits (W59).
func parseSfbQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	o := xtcpnl.TcSfbQopt{
		RehashInterval: 600 * 1000, WarmupTime: 60 * 1000, PenaltyRate: 10, PenaltyBurst: 20,
		Increment: (sfbMaxProb + 1000) / 2000, Decrement: (sfbMaxProb + 10000) / 20000,
	}
	for ; len(args) > 0; args = args[1:] {
		a := args[0]
		dst, prob := sfbField(&o, a)
		if dst == nil {
			r.errf("What is \"%s\"?\n", a)
			r.sfbExplain()
			return nil, errKindParse
		}
		if len(args) < 2 {
			return nil, r.incomplete()
		}
		args = args[1:]
		var ok bool
		if prob {
			*dst, ok = sfbGetProb(args[0])
		} else {
			*dst, ok = getU32(args[0], 0)
		}
		if !ok {
			r.errf("Illegal \"%s\"\n", a)
			return nil, errKindParse
		}
	}
	if o.Max == 0 {
		if o.BinSize >= 1 {
			o.Max = (o.BinSize*5 + 1) / 4
		} else {
			o.Max = 25
		}
	}
	if o.BinSize == 0 {
		o.BinSize = (o.Max*4 + 3) / 5
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		tail, err := ab.BeginNest(xtcpnl.TcaOptions)
		if err != nil {
			return err
		}
		var b [xtcpnl.TcSfbQoptSizeCst]byte
		if err := ab.PutBytes(xtcpnl.TcaSfbParms, o.Append(b[:0])); err != nil {
			return err
		}
		return ab.EndNest(tail)
	}, nil
}

// parsePlugQopt is plug_parse_opt: the last action wins and limit stays
// (W60); TCA_OPTIONS is the bare struct, sent only when a word was given.
func parsePlugQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	explain := func() {
		r.errf("Usage: ... plug [block | release | release_indefinite | limit NUMBER]\n")
	}
	var o xtcpnl.TcPlugQopt
	ok := 0
	for ; len(args) > 0; args = args[1:] {
		switch a := args[0]; a {
		case "block":
			o.Action = xtcpnl.TcqPlugBufferCst
		case "release":
			o.Action = xtcpnl.TcqPlugReleaseOneCst
		case "release_indefinite":
			o.Action = xtcpnl.TcqPlugReleaseIndefiniteCst
		case wordLimit:
			o.Action = xtcpnl.TcqPlugLimitCst
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			var good bool
			if o.Limit, good = getSize(args[0]); !good {
				r.errf("Illegal value for \"limit\": \"%s\"\n", args[0])
				return nil, errKindParse
			}
		case helpWord:
			explain()
			return nil, errKindParse
		default:
			r.errf("%s: unknown parameter \"%s\"\n", xtcpnl.TcKindPlug, a)
			explain()
			return nil, errKindParse
		}
		ok++
	}
	if ok == 0 {
		return nil, nil
	}
	return func(ab *xtcpnl.AttrBuilder) error {
		var b [xtcpnl.TcPlugQoptSizeCst]byte
		return ab.PutBytes(xtcpnl.TcaOptions, o.Append(b[:0]))
	}, nil
}

// parseSkbprioQopt is skbprio_parse_opt: a bare tc_skbprio_qopt, sent only
// when limit was given.
func parseSkbprioQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	explain := func() { r.errf("Usage: ... <skbprio> [ limit NUMBER ]\n") }
	var limit uint32
	ok := 0
	for ; len(args) > 0; args = args[1:] {
		switch a := args[0]; a {
		case wordLimit:
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			var good bool
			if limit, good = getSize(args[0]); !good {
				r.errf("%s: Illegal \"limit\" value:\"%s\"\n", xtcpnl.TcKindSkbprio, args[0])
				return nil, errKindParse
			}
			ok++
		case helpWord:
			explain()
			return nil, errKindParse
		default:
			r.errf("%s: unknown parameter \"%s\"\n", xtcpnl.TcKindSkbprio, a)
			explain()
			return nil, errKindParse
		}
	}
	if ok == 0 {
		return nil, nil
	}
	return func(ab *xtcpnl.AttrBuilder) error { return ab.PutU32(xtcpnl.TcaOptions, limit) }, nil
}
