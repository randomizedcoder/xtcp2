//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_police.c act_parse_police and parse_police at iproute2 v7.2.0, and
// tc_util.c's parse_action_control_slash, which only police calls. As an
// action (`action police ...`) the kind word is skipped first; in a filter
// (`police ...`) the filter's own NEXT_ARG has done it, and the nest is the
// filter's TCA_*_POLICE.

// tcPoliceReclassify is TC_POLICE_RECLASSIFY (TC_ACT_RECLASSIFY), tc_police's
// action before any control word.
const tcPoliceReclassify = tcActReclassify

// policeUsage is m_police.c usage: exit(-1).
func (r *runner) policeUsage() error {
	r.errf("%s", "Usage: ... police [ rate BPS burst BYTES[/BYTES] ] \n"+
		"\t\t[ pkts_rate RATE pkts_burst PACKETS ] [ mtu BYTES[/BYTES] ]\n"+
		"\t\t[ peakrate BPS ] [ avrate BPS ] [ overhead BYTES ]\n"+
		"\t\t[ linklayer TYPE ] [ CONTROL ]\n"+
		"Where: CONTROL := conform-exceed <EXCEEDACT>[/NOTEXCEEDACT]\n"+
		"\t\t  Define how to handle packets which exceed (<EXCEEDACT>)\n"+
		"\t\t  or conform (<NOTEXCEEDACT>) the configured bandwidth limit.\n"+
		"       EXCEEDACT/NOTEXCEEDACT := { pipe | ok | reclassify | drop | continue |\n"+
		"\t\t\t\t   goto chain <CHAIN_INDEX> }\n")
	return exitCode(-1)
}

// parsePoliceAct is police_action_util's parse_aopt: NEXT_ARG past the
// kind word, then act_parse_police.
func (r *runner) parsePoliceAct(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	return r.actParsePolice(ops, args, tcaID)
}

// policeArm is a filter's police keyword: NEXT_ARG, then parse_police
// into the filter's TCA_*_POLICE; its -1 is "Illegal \"police\"" and the
// filter's -1. rest is where the filter's loop goes on (`continue`, with no
// step past it).
func (r *runner) policeArm(m *fmod, args []string, tcaID uint16) ([]string, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	rest, ok, err := r.actParsePolice(&m.ops, args, tcaID)
	if err != nil {
		return nil, err
	}
	if !ok {
		r.errf("Illegal \"police\"\n")
		return nil, errKindParse
	}
	return rest, nil
}

// policeArgs is what act_parse_police's loop gathers.
type policeArgs struct {
	p                      xtcpnl.TcPolice
	avrate                 uint32
	presult                int32
	mtu, mpu               uint32
	overhead               uint16
	linklayer              uint32
	rcell, pcell           int
	rate64, prate64, buf64 uint64
	pps64, ppsburst64      uint64
	ok                     int
}

// actParsePolice is act_parse_police from its loop on: args starts at the
// first word after the kind (or after a filter's police). ok false is its
// -1, which is silent for `rate` with `avrate` (W188).
func (r *runner) actParsePolice(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	if len(args) == 0 {
		return nil, false, nil
	}
	a := policeArgs{p: xtcpnl.TcPolice{Action: tcPoliceReclassify}, linklayer: linklayerEthernet, rcell: -1, pcell: -1}
	args, done, err := r.policeLoop(&a, args)
	if err != nil || done {
		return nil, false, err
	}
	if !r.policeChecks(&a) {
		return nil, false, nil
	}
	var rtab, ptab [256]uint32
	if a.rate64 != 0 {
		rs := rateSpec{rate: sat32(a.rate64), mpu: uint16(a.mpu & math.MaxUint16), overhead: a.overhead}
		r.core.calcRtable(&rs, &rtab, a.rcell, a.mtu, a.linklayer, a.rate64)
		a.p.Rate = rs.spec()
		a.p.Burst = r.core.calcXmittime(a.rate64, a.buf64)
		if a.p.Burst == math.MaxUint32 {
			r.errf("POLICE: burst out of range\n")
			return nil, false, nil
		}
	}
	a.p.Mtu = a.mtu
	if a.prate64 != 0 {
		ps := rateSpec{rate: sat32(a.prate64), mpu: uint16(a.mpu & math.MaxUint16), overhead: a.overhead}
		r.core.calcRtable(&ps, &ptab, a.pcell, a.mtu, a.linklayer, a.prate64)
		a.p.PeakRate = ps.spec()
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaPoliceTbf, a.p.Append(nil))
	if a.rate64 != 0 {
		ops.put(maxMsg, xtcpnl.TcaPoliceRate, tableBytes(&rtab))
		if a.rate64 > math.MaxUint32 {
			ops.put(maxMsg, xtcpnl.TcaPoliceRate64, binary.LittleEndian.AppendUint64(nil, a.rate64))
		}
	}
	if a.prate64 != 0 {
		ops.put(maxMsg, xtcpnl.TcaPolicePeakrate, tableBytes(&ptab))
		if a.prate64 > math.MaxUint32 {
			ops.put(maxMsg, xtcpnl.TcaPolicePeakrate64, binary.LittleEndian.AppendUint64(nil, a.prate64))
		}
	}
	if a.avrate != 0 {
		ops.u32(maxMsg, xtcpnl.TcaPoliceAvrate, a.avrate)
	}
	if a.presult != 0 {
		ops.u32(maxMsg, xtcpnl.TcaPoliceResult, cint.Bits(a.presult))
	}
	if a.pps64 != 0 {
		ops.put(maxMsg, xtcpnl.TcaPolicePktrate64, binary.LittleEndian.AppendUint64(nil, a.pps64))
		// tc_calc_xmittime's unsigned, into the __u64 (W167: the packet
		// count is not clamped, its time is).
		burst := r.core.calcXmittime(a.pps64, a.ppsburst64)
		ops.put(maxMsg, xtcpnl.TcaPolicePktburst64, binary.LittleEndian.AppendUint64(nil, uint64(burst)))
	}
	ops.end(nest)
	return args, true, nil
}

// policeLoop is act_parse_police's while loop. done is a -1 from a control
// word (parse_action_control's, after its message).
func (r *runner) policeLoop(a *policeArgs, args []string) (rest []string, done bool, err error) {
	for len(args) > 0 {
		w := args[0]
		var v []string
		switch {
		case matches(w, "index"):
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			i, ok := getU32(v[0], 10)
			if !ok {
				return nil, false, r.invarg("index", v[0])
			}
			a.p.Index = i
		case matches(w, "burst"), w == "buffer", w == "maxburst":
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.buf64 != 0 {
				return nil, false, r.duparg("buffer/burst", v[0])
			}
			b, ok := getSize64AndCell(v[0], &a.rcell)
			if !ok {
				return nil, false, r.invarg("buffer", sizeCellShown(v[0]))
			}
			a.buf64 = b
		case w == "mtu", w == "minburst":
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.mtu != 0 {
				return nil, false, r.duparg("mtu/minburst", v[0])
			}
			m, ok := getSizeAndCell(v[0], &a.pcell)
			if !ok {
				return nil, false, r.invarg("mtu", sizeCellShown(v[0]))
			}
			a.mtu = m
		case w == "mpu":
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.mpu != 0 {
				return nil, false, r.duparg("mpu", v[0])
			}
			m, ok := getSize(v[0])
			if !ok {
				return nil, false, r.invarg("mpu", v[0])
			}
			a.mpu = m
		case w == "rate":
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.rate64 != 0 { // a rate that came out 0 is no rate (W166)
				return nil, false, r.duparg("rate", v[0])
			}
			rt, ok := getRate64(v[0])
			if !ok {
				return nil, false, r.invarg("rate", v[0])
			}
			a.rate64 = rt
		case w == "avrate":
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.avrate != 0 {
				return nil, false, r.duparg("avrate", v[0])
			}
			rt, ok := getRate(v[0])
			if !ok {
				return nil, false, r.invarg("avrate", v[0])
			}
			a.avrate = rt
		case matches(w, "peakrate"):
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.prate64 != 0 {
				return nil, false, r.duparg("peakrate", v[0])
			}
			rt, ok := getRate64(v[0])
			if !ok {
				return nil, false, r.invarg("peakrate", v[0])
			}
			a.prate64 = rt
		case policeControlWord(w):
			// jump and trap are not among them: they end police, and the
			// next action is a gact (W157).
			rest, res, ok, err := r.parseActionControlNum(args, false)
			if err != nil {
				return nil, false, err
			}
			if !ok {
				return nil, true, nil
			}
			a.p.Action = res
			args = rest
			a.ok++
			continue
		case w == "conform-exceed":
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			rest, ok, err := r.parseActionControlSlash(v, &a.p.Action, &a.presult)
			if err != nil {
				return nil, false, err
			}
			if !ok {
				return nil, true, nil
			}
			args = rest
			a.ok++
			continue
		case matches(w, "overhead"):
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			o, ok := getU16(v[0], 10)
			if !ok {
				return nil, false, r.invarg("overhead", v[0])
			}
			a.overhead = o
		case matches(w, "linklayer"):
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			l, ok := getLinklayer(v[0])
			if !ok {
				return nil, false, r.invarg("linklayer", v[0])
			}
			a.linklayer = l
		case matches(w, "pkts_rate"):
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.pps64 != 0 {
				return nil, false, r.duparg("pkts_rate", v[0])
			}
			n, ok := getU64(v[0], 10)
			if !ok {
				return nil, false, r.invarg("pkts_rate", v[0])
			}
			a.pps64 = n
		case matches(w, "pkts_burst"):
			if v, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if a.ppsburst64 != 0 {
				return nil, false, r.duparg("pkts_burst", v[0])
			}
			n, ok := getU64(v[0], 10)
			if !ok {
				return nil, false, r.invarg("pkts_burst", v[0])
			}
			a.ppsburst64 = n
		case w == helpWord:
			return nil, false, r.policeUsage()
		default:
			if a.ok == 0 {
				return nil, true, nil
			}
			return args, false, nil
		}
		args = v[1:] // NEXT_ARG_FWD
		a.ok++
	}
	if a.ok == 0 {
		return nil, true, nil
	}
	return args, false, nil
}

// policeControlWord is the control-word arm's matches() list: no jump, no
// trap.
func policeControlWord(w string) bool {
	for _, c := range [...]string{"reclassify", wordDrop, "shot", "continue", "pass", "ok", "pipe", "goto"} {
		if matches(w, c) {
			return true
		}
	}
	return false
}

// policeChecks is act_parse_police's checks after the loop, each a -1;
// `rate` with `avrate` is one with no message (W188).
func (r *runner) policeChecks(a *policeArgs) bool {
	switch {
	case a.rate64 != 0 && a.avrate != 0:
		return false
	case a.rate64 == 0 && a.avrate == 0 && a.p.Index == 0 && a.mtu == 0 && a.pps64 == 0:
		r.errf("'rate' or 'avrate' or 'mtu' or 'pkts_rate' MUST be specified.\n")
		return false
	case a.rate64 != 0 && a.buf64 == 0 && a.avrate == 0:
		r.errf("'burst' requires 'rate'.\n") // inverted (W156)
		return false
	case a.pps64 != 0 && a.ppsburst64 == 0:
		r.errf("'pkts_burst' requires 'pkts_rate'.\n")
		return false
	case a.pps64 != 0 && a.rate64 != 0:
		r.errf("'rate' and 'pkts_rate' are not allowed in same action.\n")
		return false
	case a.prate64 != 0 && a.rate64 == 0:
		r.errf("'peakrate' requires 'rate'.\n")
		return false
	case a.prate64 != 0 && a.mtu == 0:
		r.errf("'mtu' is required, if 'peakrate' is requested.\n")
		return false
	}
	return true
}

// tableBytes is a rate table as addattr_l(…, rtab, 1024) sends it.
func tableBytes(tab *[256]uint32) []byte {
	b := make([]byte, 0, 1024)
	for _, v := range tab {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b
}

// parseActionControlSlash is parse_action_control_slash(…, allow_num
// true): EXCEED[/NOTEXCEED] in one word, each through action_a2n, whose
// goto takes no chain here (W169), a miss being -1 with no message; with
// no '/', the spaced form. ok false is its -1.
func (r *runner) parseActionControlSlash(args []string, res1, res2 *int32) ([]string, bool, error) {
	w := args[0]
	e, n, slash := strings.Cut(w, "/")
	if !slash {
		return r.parseActionControlSlashSpaces(args, res1, res2)
	}
	v1, ok := actionA2NNum(e, true)
	if !ok {
		return nil, false, nil
	}
	v2, ok := actionA2NNum(n, true)
	if !ok {
		return nil, false, nil
	}
	*res1, *res2 = v1, v2
	return args[1:], true, nil
}

// parseActionControlSlashSpaces is parse_action_control_slash_spaces: a
// control, then optionally "/" and a second; anything else after the
// first ends it, the second unset (W168).
func (r *runner) parseActionControlSlashSpaces(args []string, res1, res2 *int32) ([]string, bool, error) {
	r1, r2 := int32(-1), int32(-1)
	got := 0
	for len(args) > 0 && got < 2 {
		dst := &r1
		if got == 1 {
			if args[0] != "/" {
				break
			}
			dst = &r2
			v, err := r.nextArg(args)
			if err != nil {
				return nil, false, err
			}
			args = v
		}
		rest, res, ok, err := r.parseActionControlNum(args, true)
		if err != nil || !ok {
			return nil, false, err
		}
		*dst, args = res, rest
		got++
	}
	*res1 = r1
	if got == 2 {
		*res2 = r2
	}
	return args, true, nil
}

// actionA2NNum is action_a2n: a control word by prefix, or with allowNum a
// whole "%d" (sscanf(arg, "%d%c") == 1).
func actionA2NNum(arg string, allowNum bool) (int32, bool) {
	if v, ok := actionA2N(arg); ok {
		return v, true
	}
	if !allowNum {
		return 0, false
	}
	return scanfIntOnly(arg)
}

// scanfIntOnly is sscanf(s, "%d%c", &n, &dummy) == 1: white space, a sign
// and decimal digits, and nothing after them. glibc reads the digits with
// strtol and stores the long's low 32 bits.
func scanfIntOnly(s string) (int32, bool) {
	t := skipSpace(s)
	neg := false
	if t != "" && (t[0] == '+' || t[0] == '-') {
		neg, t = t[0] == '-', t[1:]
	}
	i := 0
	var mag uint64
	over := false
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		if mag > (math.MaxUint64-9)/10 {
			over = true
		} else {
			mag = mag*10 + uint64(t[i]-'0')
		}
		i++
	}
	if i == 0 || i != len(t) {
		return 0, false
	}
	var l int64
	switch {
	case !neg && (over || mag > math.MaxInt64):
		l = math.MaxInt64
	case neg && (over || mag > 1<<63):
		l = math.MinInt64
	case neg:
		l, _ = cint.NegInt64(mag)
	default:
		l = cint.LongLong(mag)
	}
	return cint.Int(cint.Low32(cint.U64Bits(l))), true
}
