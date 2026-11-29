//go:build gotc_write

package gotc

import (
	"math"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/q_dualpi2.c dualpi2_parse_opt at iproute2 v7.2.0.

// dualpi2's enums (pkt_sched.h:1227-1250 at v7.4-rc4); each option starts
// at its __MAX, which means unset.
const (
	dpiDropOverloadOverflow = 0
	dpiDropOverloadDrop     = 1
	dpiDropOverloadUnset    = 2
	dpiDropEarlyDequeue     = 0
	dpiDropEarlyEnqueue     = 1
	dpiDropEarlyUnset       = 2
	dpiSplitGsoNo           = 0
	dpiSplitGsoYes          = 1
	dpiSplitGsoUnset        = 2
)

// q_dualpi2.c's macros.
const (
	dpiDefaultAlphaBeta = math.MaxUint32 // DEFAULT_ALPHA_BETA
	dpiAlphaBetaMax     = (2 << 23) - 1  // ALPHA_BETA_MAX
	dpiAlphaBetaScale   = 1 << 8         // ALPHA_BETA_SCALE
	dpiRttTypToMax      = 6              // RTT_TYP_TO_MAX
)

// dpiUsage is explain()'s lines.
const dpiUsage = "Usage: ... dualpi2\n" +
	"               [limit PACKETS]\n" +
	"               [memlimit BYTES]\n" +
	"               [coupling_factor NUMBER]\n" +
	"               [step_thresh TIME|PACKETS]\n" +
	"               [min_qlen_step PACKETS]\n" +
	"               [drop_on_overload|overflow]\n" +
	"               [drop_enqueue|drop_dequeue]\n" +
	"               [classic_protection PERCENTAGE]\n" +
	"               [max_rtt TIME [typical_rtt TIME]]\n" +
	"               [target TIME] [tupdate TIME]\n" +
	"               [alpha ALPHA] [beta BETA]\n" +
	"               [split_gso|no_split_gso]\n"

// cStrtof is strtof: the extent strtod reads, rounded once to a float.
func cStrtof(s string) (float32, string) {
	v, rest, _ := cStrtod(s)
	if rest == s {
		return 0, s
	}
	text := strings.TrimLeft(s[:len(s)-len(rest)], " \t\n\v\f\r")
	if f, err := strconv.ParseFloat(text, 32); err == nil || math.IsInf(f, 0) {
		return float32(f), rest
	}
	return float32(v), rest
}

// getFloatMinMax is lib/utils.c get_float_min_max: all of the word, then
// the range. A NaN fails both comparisons and passes (W52).
func getFloatMinMax(arg string, lo, hi float32) (float32, bool) {
	if arg == "" {
		return 0, false
	}
	f, rest := cStrtof(arg)
	if rest == arg || rest != "" {
		return 0, false
	}
	if f < lo || f > hi {
		return 0, false
	}
	return f, true
}

// dpiGetPackets is get_packets: strtoul base 10, then one of the packet
// suffixes, at most 0xFFFFFFFF. errno is not reset first (W54), which
// changes nothing a caller can see: a saturated value is past the bound.
func dpiGetPackets(arg string) (uint32, bool) {
	if arg == "" {
		return 0, false
	}
	v, rest, ok, over := strtoulOver(arg, 10)
	if !ok {
		return 0, false
	}
	switch rest {
	case "p", "pkt", "pkts", "packet", "packets":
	default:
		return 0, false
	}
	if over || v > math.MaxUint32 {
		return 0, false
	}
	return uint32(v), true
}

// dpiArgs is dualpi2_parse_opt's locals.
type dpiArgs struct {
	dropOverload, dropEarly, splitGso uint8
	alpha, beta                       uint32
	stepUnit                          uint16 // 0: neither
	setMinQlenStep                    bool
	coupling                          int32
	minQlenStep, memoryLimit          uint32
	stepThresh                        uint32
	cProtection                       int32
	tupdate, target, limit            uint32
	ecnMask                           uint8
	rttMax, rttTyp                    uint32
}

// dpiAlphaBeta is parse_alpha_beta: a float in [0, ALPHA_BETA_MAX], a
// warning under 1/256, then (uint32_t)(f * 256) in float arithmetic.
func (r *runner) dpiAlphaBeta(name, v string, dst *uint32) bool {
	f, ok := getFloatMinMax(v, 0.0, dpiAlphaBetaMax)
	if !ok {
		r.errf("Illegal \"%s\"\n", name)
		return false
	}
	if f < 1.0/dpiAlphaBetaScale {
		r.errf("Warning: \"%s\" is too small and will be rounded to zero.\n", name)
	}
	*dst = cDoubleToU32(float64(f * dpiAlphaBetaScale))
	return true
}

// dpiTryPercent is try_get_percent: parse_percent, then rint(per * 100)
// into an int (cvttsd2si 32-bit: INT_MIN out of range or NaN).
func dpiTryPercent(v string) (int32, bool) {
	per, rc := parsePercent(v)
	if rc != 0 {
		return 0, false
	}
	x := math.RoundToEven(per * 100)
	if math.IsNaN(x) || x >= 1<<31 || x < -(1<<31) {
		return math.MinInt32, true
	}
	return int32(x), true
}

// dpiTime is a get_time word with its message.
func (r *runner) dpiTime(word, v string, dst *uint32) bool {
	n, ok := getTime(v)
	if !ok {
		r.errf("Illegal \"%s\"\n", word)
		return false
	}
	*dst = n
	return true
}

// dpiU32 is a get_u32 base 10 word with its message.
func (r *runner) dpiU32(word, v string, dst *uint32) bool {
	n, ok := getU32(v, 10)
	if !ok {
		r.errf("Illegal \"%s\"\n", word)
		return false
	}
	*dst = n
	return true
}

// dpiWord is one turn of the loop on a word with a value.
func (r *runner) dpiWord(d *dpiArgs, word, v string) bool {
	switch word {
	case wordLimit:
		return r.dpiU32(word, v, &d.limit)
	case wordMemlimit:
		return r.dpiU32(word, v, &d.memoryLimit)
	case "min_qlen_step":
		d.setMinQlenStep = true
		return r.dpiU32(word, v, &d.minQlenStep)
	case wordTarget:
		return r.dpiTime(word, v, &d.target)
	case wordTupdate:
		return r.dpiTime(word, v, &d.tupdate)
	case "max_rtt":
		return r.dpiTime(word, v, &d.rttMax)
	case "typical_rtt":
		return r.dpiTime(word, v, &d.rttTyp)
	case wordAlpha:
		return r.dpiAlphaBeta(word, v, &d.alpha)
	case wordBeta:
		return r.dpiAlphaBeta(word, v, &d.beta)
	case "coupling_factor":
		c, ok := getS32(v, 0)
		if !ok || c > 0xff || c < 0 {
			r.errf("Illegal \"coupling_factor\"\n")
			return false
		}
		d.coupling = c
	case "step_thresh":
		// Time first, so a bare number is µs (W54), then packets.
		if n, ok := getTime(v); ok {
			d.stepThresh, d.stepUnit = n, xtcpnl.TcaDualpi2StepThreshUs
			return true
		}
		n, ok := dpiGetPackets(v)
		if !ok {
			r.errf("Illegal \"step_thresh\"\n")
			return false
		}
		d.stepThresh, d.stepUnit = n, xtcpnl.TcaDualpi2StepThreshPkts
	default: // classic_protection
		c, ok := dpiTryPercent(v)
		if !ok || c > 100 || c < 0 {
			r.errf("Illegal \"classic_protection\"\n")
			return false
		}
		d.cProtection = c
	}
	return true
}

// dpiFlag is one turn on a word with no value; false when it is none.
func (d *dpiArgs) dpiFlag(word string) bool {
	switch word {
	case "l4s_ect":
		d.ecnMask = xtcpnl.TcDualpi2EcnMaskL4sEct
	case "any_ect":
		d.ecnMask = xtcpnl.TcDualpi2EcnMaskAnyEct
	case wordOverflow:
		d.dropOverload = dpiDropOverloadOverflow
	case "drop_on_overload":
		d.dropOverload = dpiDropOverloadDrop
	case "drop_enqueue":
		d.dropEarly = dpiDropEarlyEnqueue
	case "drop_dequeue":
		d.dropEarly = dpiDropEarlyDequeue
	case "split_gso":
		d.splitGso = dpiSplitGsoYes
	case "no_split_gso":
		d.splitGso = dpiSplitGsoNo
	default:
		return false
	}
	return true
}

// parseDualpi2Qopt is dualpi2_parse_opt.
func parseDualpi2Qopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	d := &dpiArgs{
		dropOverload: dpiDropOverloadUnset, dropEarly: dpiDropEarlyUnset, splitGso: dpiSplitGsoUnset,
		alpha: dpiDefaultAlphaBeta, beta: dpiDefaultAlphaBeta, coupling: -1, cProtection: -1,
	}
	for ; len(args) > 0; args = args[1:] {
		a := args[0]
		switch a {
		case wordLimit, wordMemlimit, wordTarget, wordTupdate, wordAlpha, wordBeta, "coupling_factor",
			"step_thresh", "min_qlen_step", "classic_protection", "max_rtt", "typical_rtt":
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if !r.dpiWord(d, a, args[0]) {
				return nil, errKindParse
			}
			continue
		case helpWord:
			r.errf("%s", dpiUsage)
			return nil, errKindParse
		}
		if !d.dpiFlag(a) {
			r.errf("What is \"%s\"?\n", a)
			r.errf("%s", dpiUsage)
			return nil, errKindParse
		}
	}
	if (d.rttMax != 0 || d.rttTyp != 0) && !r.dpiAutoConfig(d) {
		return nil, errKindParse
	}
	return d.attrs, nil
}

// dpiFloat01, dpiFloat03 are the float literals 0.1f and 0.3f, promoted
// to double in the auto-config's double arithmetic.
var (
	dpiFloat01 = float64(float32(0.1))
	dpiFloat03 = float64(float32(0.3))
)

// dpiAutoConfig is the max_rtt/typical_rtt block: rtt_max = rtt_typ * 6
// in 32 bits (W53), then target, tupdate, alpha and beta from them,
// overriding what was given (with a warning), and the Auto-config line.
func (r *runner) dpiAutoConfig(d *dpiArgs) bool {
	switch {
	case d.rttTyp == 0:
		d.rttTyp = max(d.rttMax/dpiRttTypToMax, 1)
	case d.rttMax == 0:
		d.rttMax = d.rttTyp * dpiRttTypToMax
	case d.rttTyp > d.rttMax:
		r.errf("typical_rtt must be <= max_rtt!\n")
		return false
	}
	if d.alpha != dpiDefaultAlphaBeta || d.beta != dpiDefaultAlphaBeta || d.tupdate != 0 || d.target != 0 {
		r.errf("rtt_max is specified, ignore alpha/beta/tupdate/target\n")
	}
	d.target = d.rttTyp
	third := float64(d.rttMax) / 3.0
	tup := third
	if float64(d.rttTyp) < third {
		tup = float64(d.rttTyp)
	}
	d.tupdate = max(cDoubleToU32(tup), 1)
	alphaF := float64(d.tupdate) / float64(d.rttMax) / float64(d.rttMax) * timeUnitsPerSec * dpiFloat01
	betaF := dpiFloat03 / float64(d.rttMax) * timeUnitsPerSec
	if betaF > dpiAlphaBetaMax {
		r.errf("max_rtt=%s is too low and cause beta to overflow!\n", sprintTime(d.rttMax))
		return false
	}
	const minAB = 1.0 / dpiAlphaBetaScale
	if alphaF < minAB || betaF < minAB {
		r.errf("Large max_rtt=%s rounds down alpha=%s and/or beta=%s!\n",
			sprintTime(d.rttMax), cFixed6(alphaF), cFixed6(betaF))
		return false
	}
	r.errf("Auto-config [max_rtt: %s, typical_rtt: %s]: target=%s tupdate=%s alpha=%s beta=%s\n",
		sprintTime(d.rttMax), sprintTime(d.rttTyp), sprintTime(d.target), sprintTime(d.tupdate),
		cFixed6(alphaF), cFixed6(betaF))
	d.alpha = cDoubleToU32(alphaF * dpiAlphaBetaScale)
	d.beta = cDoubleToU32(betaF * dpiAlphaBetaScale)
	return true
}

// cFixed6 is printf's %f: six decimals, "inf" and "nan" as glibc spells
// them.
func cFixed6(v float64) string {
	switch {
	case math.IsNaN(v):
		if math.Signbit(v) {
			return "-nan"
		}
		return "nan"
	case math.IsInf(v, 1):
		return "inf"
	case math.IsInf(v, -1):
		return "-inf"
	}
	return strconv.FormatFloat(v, 'f', 6, 64)
}

// attrs is dualpi2_parse_opt's flagged TCA_OPTIONS, in its order.
func (d *dpiArgs) attrs(ab *xtcpnl.AttrBuilder) error {
	tail, err := ab.BeginNest(xtcpnl.TcaOptions | unix.NLA_F_NESTED)
	if err != nil {
		return err
	}
	type u32 struct {
		on bool
		t  uint16
		v  uint32
	}
	type u8 struct {
		on bool
		t  uint16
		v  uint8
	}
	head := []u32{
		{d.limit != 0, xtcpnl.TcaDualpi2Limit, d.limit},
		{d.memoryLimit != 0, xtcpnl.TcaDualpi2MemoryLimit, d.memoryLimit},
		{d.tupdate != 0, xtcpnl.TcaDualpi2Tupdate, d.tupdate},
		{d.target != 0, xtcpnl.TcaDualpi2Target, d.target},
		{d.alpha != dpiDefaultAlphaBeta, xtcpnl.TcaDualpi2Alpha, d.alpha},
		{d.beta != dpiDefaultAlphaBeta, xtcpnl.TcaDualpi2Beta, d.beta},
	}
	for _, a := range head {
		if a.on {
			if err := ab.PutU32(a.t, a.v); err != nil {
				return err
			}
		}
	}
	mid := []u8{
		{d.ecnMask != 0, xtcpnl.TcaDualpi2EcnMask, d.ecnMask},
		{d.dropOverload != dpiDropOverloadUnset, xtcpnl.TcaDualpi2DropOverload, d.dropOverload},
		{d.coupling != -1, xtcpnl.TcaDualpi2Coupling, uint8(cint.Bits(d.coupling) & 0xff)},
		{d.splitGso != dpiSplitGsoUnset, xtcpnl.TcaDualpi2SplitGso, d.splitGso},
	}
	for _, a := range mid {
		if a.on {
			if err := ab.PutU8(a.t, a.v); err != nil {
				return err
			}
		}
	}
	if d.stepThresh != 0 && d.stepUnit != 0 { // step_thresh 0 is not sent (W54)
		if err := ab.PutU32(d.stepUnit, d.stepThresh); err != nil {
			return err
		}
	}
	if d.setMinQlenStep {
		if err := ab.PutU32(xtcpnl.TcaDualpi2MinQlenStep, d.minQlenStep); err != nil {
			return err
		}
	}
	tailAttrs := []u8{
		{d.dropEarly != dpiDropEarlyUnset, xtcpnl.TcaDualpi2DropEarly, d.dropEarly},
		{d.cProtection != -1, xtcpnl.TcaDualpi2CProtection, uint8(cint.Bits(d.cProtection) & 0xff)},
	}
	for _, a := range tailAttrs {
		if a.on {
			if err := ab.PutU8(a.t, a.v); err != nil {
				return err
			}
		}
	}
	return ab.EndNest(tail)
}
