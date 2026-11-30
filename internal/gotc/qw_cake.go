//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/q_cake.c cake_parse_opt at iproute2 v7.2.0, which cake_mq shares
// (q_cake.c:836: the same parse_qopt, nothing cake_mq-specific).

func (r *runner) cakeExplain() {
	r.errf("Usage: ... cake [ bandwidth RATE | unlimited* | autorate-ingress ]\n" +
		"                [ rtt TIME | datacentre | lan | metro | regional |\n" +
		"                  internet* | oceanic | satellite | interplanetary ]\n" +
		"                [ besteffort | diffserv8 | diffserv4 | diffserv3* ]\n" +
		"                [ flowblind | srchost | dsthost | hosts | flows |\n" +
		"                  dual-srchost | dual-dsthost | triple-isolate* ]\n" +
		"                [ nat | nonat* ]\n" +
		"                [ wash | nowash* ]\n" +
		"                [ split-gso* | no-split-gso ]\n" +
		"                [ ack-filter | ack-filter-aggressive | no-ack-filter* ]\n" +
		"                [ memlimit LIMIT ]\n" +
		"                [ fwmark MASK ]\n" +
		"                [ ptm | atm | noatm* ] [ overhead N | conservative | raw* ]\n" +
		"                [ mpu N ] [ ingress | egress* ]\n" +
		"                (* marks defaults)\n")
}

// cakePreset is struct cake_preset: target and interval in µs.
type cakePreset struct {
	name             string
	target, interval uint32
}

// cakePresets is presets[], in its order.
var cakePresets = [...]cakePreset{
	{"datacentre", 5, 100},
	{"lan", 50, 1000},
	{"metro", 500, 10000},
	{"regional", 1500, 30000},
	{"internet", 5000, 100000},
	{"oceanic", 15000, 300000},
	{"satellite", 50000, 1000000},
	{"interplanetary", 50000000, 1000000000},
}

// The int options cake_parse_opt starts at -1, in emission order after
// the fixed ones (cakeEnums' indexes).
const (
	cakeDiffserv = iota
	cakeFlow
	cakeNat
	cakeWash
	cakeGso
	cakeIngress
	cakeAck
	cakeEnumCount
)

// cakeEnumWord is a word that sets one of the -1-initialized ints.
type cakeEnumWord struct {
	slot int
	val  int32
}

// cakeEnumWords are the plain enum and flag words.
var cakeEnumWords = map[string]cakeEnumWord{
	"besteffort": {cakeDiffserv, xtcpnl.CakeBesteffort}, wordPrecedence: {cakeDiffserv, xtcpnl.CakePrecedence},
	"diffserv8": {cakeDiffserv, xtcpnl.CakeDiffserv8}, "diffserv4": {cakeDiffserv, xtcpnl.CakeDiffserv4},
	"diffserv": {cakeDiffserv, xtcpnl.CakeDiffserv4}, "diffserv3": {cakeDiffserv, xtcpnl.CakeDiffserv3},
	"nowash": {cakeWash, 0}, "wash": {cakeWash, 1},
	"split-gso": {cakeGso, 1}, "no-split-gso": {cakeGso, 0},
	"flowblind": {cakeFlow, xtcpnl.CakeFlowNone}, "srchost": {cakeFlow, xtcpnl.CakeFlowSrcIP},
	"dsthost": {cakeFlow, xtcpnl.CakeFlowDstIP}, "hosts": {cakeFlow, xtcpnl.CakeFlowHosts},
	wordFlows: {cakeFlow, xtcpnl.CakeFlowFlows}, "dual-srchost": {cakeFlow, xtcpnl.CakeFlowDualSrc},
	"dual-dsthost": {cakeFlow, xtcpnl.CakeFlowDualDst}, "triple-isolate": {cakeFlow, xtcpnl.CakeFlowTriple},
	"nat": {cakeNat, 1}, "nonat": {cakeNat, 0},
	"ingress": {cakeIngress, 1}, "egress": {cakeIngress, 0},
	"no-ack-filter": {cakeAck, xtcpnl.CakeAckNone}, "ack-filter": {cakeAck, xtcpnl.CakeAckFilter},
	"ack-filter-aggressive": {cakeAck, xtcpnl.CakeAckAggressive},
}

// cakeEnumAttrs are cakeEnums' attributes, by index.
var cakeEnumAttrs = [cakeEnumCount]uint16{
	xtcpnl.TcaCakeDiffservMode, xtcpnl.TcaCakeFlowMode, xtcpnl.TcaCakeNat, xtcpnl.TcaCakeWash,
	xtcpnl.TcaCakeSplitGso, xtcpnl.TcaCakeIngress, xtcpnl.TcaCakeAckFilter,
}

// cakeKeep is "leave unchanged" in cakeFraming.
const cakeKeep = -2

// cakeFraming is a framing word: the atm mode it sets (cakeKeep for
// none), the overhead it adds, or sets when assign, and the mpu it sets
// (cakeKeep for none). Every one marks the overhead as set; raw also sets
// the override, which nothing clears (W49).
type cakeFraming struct {
	atm    int32
	add    int32
	assign bool
	mpu    int32
}

// cakeFramings are the framing words; their additions accumulate past the
// 256 that only `overhead N` checks (W49).
var cakeFramings = map[string]cakeFraming{
	"raw":             {xtcpnl.CakeAtmNone, 0, true, cakeKeep},
	"conservative":    {xtcpnl.CakeAtmAtm, 48, true, cakeKeep},
	"ipoa-vcmux":      {xtcpnl.CakeAtmAtm, 8, false, cakeKeep},
	"ipoa-llcsnap":    {xtcpnl.CakeAtmAtm, 16, false, cakeKeep},
	"bridged-vcmux":   {xtcpnl.CakeAtmAtm, 24, false, cakeKeep},
	"bridged-llcsnap": {xtcpnl.CakeAtmAtm, 32, false, cakeKeep},
	"pppoa-vcmux":     {xtcpnl.CakeAtmAtm, 10, false, cakeKeep},
	"pppoa-llc":       {xtcpnl.CakeAtmAtm, 14, false, cakeKeep},
	"pppoe-vcmux":     {xtcpnl.CakeAtmAtm, 32, false, cakeKeep},
	"pppoe-llcsnap":   {xtcpnl.CakeAtmAtm, 40, false, cakeKeep},
	"pppoe-ptm":       {xtcpnl.CakeAtmPtm, 30, false, cakeKeep},
	"bridged-ptm":     {xtcpnl.CakeAtmPtm, 22, false, cakeKeep},
	"ethernet":        {cakeKeep, 38, false, 84},
	"ether-vlan":      {cakeKeep, 4, false, cakeKeep},
	"docsis":          {xtcpnl.CakeAtmNone, 18, false, 64},
}

// cakeArgs is cake_parse_opt's locals.
type cakeArgs struct {
	bandwidth        uint64
	unlimited        bool
	autorate         int32
	interval, target uint32
	preset           string
	enums            [cakeEnumCount]int32
	atm              int32
	overhead, mpu    int32
	overheadSet      bool
	override         bool
	memlimit, fwmark uint32
}

// cakeStrtolInt is `int v = strtol(arg, &p, 10)` with `!p || *p` refused:
// the long is narrowed to an int before the caller's range check (W63),
// and an empty word reads as 0 with *p the terminator, so it passes.
func cakeStrtolInt(arg string) (int32, bool) {
	t := strings.TrimLeft(arg, " \t\n\v\f\r")
	sign := ""
	if t != "" && (t[0] == '+' || t[0] == '-') {
		sign, t = t[:1], t[1:]
	}
	if t == "" || !isDigitByte(t[0]) {
		return 0, arg == "" // no digits: p is arg, so *p is 0 only for ""
	}
	_, rest, _, _ := strtoulOver(t, 10)
	return cint.LongToInt(strtol10(sign + t)), rest == ""
}

// cakeWord is one turn of cake_parse_opt's loop on a word with a value.
func (r *runner) cakeWord(c *cakeArgs, word, v string) bool {
	var ok bool
	switch word {
	case wordBandwidth:
		if c.bandwidth, ok = getRate64(v); !ok {
			r.errf("Illegal \"bandwidth\"\n")
			return false
		}
		c.unlimited, c.autorate = false, 0
	case "rtt":
		if c.interval, ok = getTime(v); !ok {
			r.errf("Illegal \"rtt\"\n")
			return false
		}
		if c.target = c.interval / 20; c.target == 0 {
			c.target = 1 // rtt 0 still sends TARGET 1 (W47)
		}
	case wordOverhead:
		n, good := cakeStrtolInt(v)
		if !good || n < -64 || n > 256 {
			r.errf("Illegal \"overhead\", valid range is -64 to 256\\n") // a literal backslash-n (W62)
			return false
		}
		c.overhead, c.overheadSet = n, true
	case wordMpu:
		n, good := cakeStrtolInt(v)
		if !good || n < 0 || n > 256 {
			r.errf("Illegal \"mpu\", valid range is 0 to 256\\n") // W62
			return false
		}
		c.mpu = n
	case wordMemlimit:
		if c.memlimit, ok = getSize(v); !ok {
			r.errf("Illegal value for \"memlimit\": \"%s\"\n", v)
			return false
		}
	default: // fwmark
		if c.fwmark, ok = getU32(v, 0); !ok {
			r.errf("Illegal value for \"fwmark\": \"%s\"\n", v)
			return false
		}
	}
	return true
}

// cakeFlag is one turn on a word with no value; false when it is none.
func (c *cakeArgs) cakeFlag(word string) bool {
	if e, ok := cakeEnumWords[word]; ok {
		c.enums[e.slot] = e.val
		return true
	}
	if f, ok := cakeFramings[word]; ok {
		if f.atm != cakeKeep {
			c.atm = f.atm
		}
		if f.assign {
			c.overhead = f.add
		} else {
			c.overhead += f.add
		}
		if f.mpu != cakeKeep {
			c.mpu = f.mpu
		}
		c.overheadSet = true
		c.override = c.override || word == "raw"
		return true
	}
	switch word {
	case "unlimited":
		c.bandwidth, c.unlimited, c.autorate = 0, true, 0
	case "autorate-ingress":
		c.autorate = 1
	case "ptm":
		c.atm = xtcpnl.CakeAtmPtm
	case "atm":
		c.atm = xtcpnl.CakeAtmAtm
	case "noatm":
		c.atm = xtcpnl.CakeAtmNone
	case "via-ethernet": // ignored
	default:
		return false
	}
	return true
}

// parseCakeQopt is cake_parse_opt: bandwidth clears autorate, so the order
// of the two decides it (W48); a second preset is duparg's exit 255, while
// rtt and a preset override each other silently (W50); mpu, memlimit and
// fwmark of 0 are not sent (W51).
func parseCakeQopt(r *runner, args []string, _ string) (func(*xtcpnl.AttrBuilder) error, error) {
	c := &cakeArgs{autorate: -1, atm: -1}
	for i := range c.enums {
		c.enums[i] = -1
	}
	for ; len(args) > 0; args = args[1:] {
		a := args[0]
		switch a {
		case wordBandwidth, "rtt", wordOverhead, wordMpu, wordMemlimit, wordFwmark:
			if len(args) < 2 {
				return nil, r.incomplete()
			}
			args = args[1:]
			if !r.cakeWord(c, a, args[0]) {
				return nil, errKindParse
			}
			continue
		case helpWord:
			r.cakeExplain()
			return nil, errKindParse
		}
		if p, ok := cakeFindPreset(a); ok {
			if c.preset != "" {
				return nil, r.duparg(a, c.preset)
			}
			c.preset, c.target, c.interval = p.name, p.target, p.interval
			continue
		}
		if !c.cakeFlag(a) {
			r.errf("What is \"%s\"?\n", a)
			r.cakeExplain()
			return nil, errKindParse
		}
	}
	return c.attrs, nil
}

// cakeFindPreset is find_preset.
func cakeFindPreset(a string) (cakePreset, bool) {
	for _, p := range cakePresets {
		if p.name == a {
			return p, true
		}
	}
	return cakePreset{}, false
}

// attrs is cake_parse_opt's TCA_OPTIONS (addattr_l of no data, its length
// fixed after: a plain nest), in its order.
func (c *cakeArgs) attrs(ab *xtcpnl.AttrBuilder) error {
	tail, err := ab.BeginNest(xtcpnl.TcaOptions)
	if err != nil {
		return err
	}
	var puts []func() error
	put32 := func(t uint16, v uint32) { puts = append(puts, func() error { return ab.PutU32(t, v) }) }
	putInt := func(t uint16, v int32) { puts = append(puts, func() error { return ab.PutS32(t, v) }) }
	if c.bandwidth != 0 || c.unlimited {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], c.bandwidth)
		puts = append(puts, func() error { return ab.PutBytes(xtcpnl.TcaCakeBaseRate64, b[:]) })
	}
	if v := c.enums[cakeDiffserv]; v != -1 {
		putInt(xtcpnl.TcaCakeDiffservMode, v)
	}
	if c.atm != -1 {
		putInt(xtcpnl.TcaCakeAtm, c.atm)
	}
	if v := c.enums[cakeFlow]; v != -1 {
		putInt(xtcpnl.TcaCakeFlowMode, v)
	}
	if c.overheadSet {
		putInt(xtcpnl.TcaCakeOverhead, c.overhead)
	}
	if c.override {
		put32(xtcpnl.TcaCakeRaw, 0)
	}
	if c.mpu > 0 {
		putInt(xtcpnl.TcaCakeMpu, c.mpu)
	}
	if c.interval != 0 {
		put32(xtcpnl.TcaCakeRtt, c.interval)
	}
	if c.target != 0 {
		put32(xtcpnl.TcaCakeTarget, c.target)
	}
	if c.autorate != -1 {
		putInt(xtcpnl.TcaCakeAutorate, c.autorate)
	}
	if c.memlimit != 0 {
		put32(xtcpnl.TcaCakeMemory, c.memlimit)
	}
	if c.fwmark != 0 {
		put32(xtcpnl.TcaCakeFwmark, c.fwmark)
	}
	for _, i := range []int{cakeNat, cakeWash, cakeGso, cakeIngress, cakeAck} {
		if v := c.enums[i]; v != -1 {
			putInt(cakeEnumAttrs[i], v)
		}
	}
	for _, p := range puts {
		if err := p(); err != nil {
			return err
		}
	}
	return ab.EndNest(tail)
}
