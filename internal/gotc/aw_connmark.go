//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math/bits"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_connmark.c parse_connmark and tc/m_ctinfo.c parse_ctinfo at
// iproute2 v7.2.0.

// connmarkExplain is m_connmark.c explain.
func (r *runner) connmarkExplain() {
	r.errf("%s", "Usage: ... connmark [zone ZONE] [CONTROL] [index <INDEX>]\n"+
		"where :\n"+
		"\tZONE is the conntrack zone\n"+
		"\tCONTROL := reclassify | pipe | drop | continue | ok |\n"+
		"\t           goto chain <CHAIN_INDEX>\n")
}

// ctinfoExplain is m_ctinfo.c explain.
func (r *runner) ctinfoExplain() {
	r.errf("%s", "Usage: ... ctinfo [dscp mask [statemask]] [cpmark [mask]] [zone ZONE] [CONTROL] [index <INDEX>]\n"+
		"where :\n"+
		"\tdscp   MASK bitmask location of stored DSCP\n"+
		"\t       STATEMASK bitmask to determine conditional restoring\n"+
		"\tcpmark MASK mask applied to mark on restoration\n"+
		"\tZONE is the conntrack zone\n"+
		"\tCONTROL := reclassify | pipe | drop | continue | ok |\n"+
		"\t           goto chain <CHAIN_INDEX>\n")
}

// kindWords is the connmark and ctinfo opening loop: every word the kind
// is a prefix of is eaten (W210), help is usage's exit(-1). ok is whether
// any was.
func (r *runner) kindWords(args []string, kind string, explain func()) (rest []string, ok bool, err error) {
	for len(args) > 0 {
		switch {
		case matches(args[0], kind):
			ok = true
			args = args[1:]
		case matches(args[0], helpWord):
			explain()
			return nil, false, exitCode(-1)
		default:
			return args, ok, nil
		}
	}
	return args, ok, nil
}

// actIndex is the `index N` most kinds read last: NEXT_ARG, get_u32 base
// 10, msg on a bad one (a -1, done). A word other than index is left.
func (r *runner) actIndex(args []string, idx *uint32, msg string) (rest []string, done bool, err error) {
	if len(args) == 0 || !matches(args[0], "index") {
		return args, false, nil
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, err
	}
	i, ok := getU32(args[0], 10)
	if !ok {
		r.errf("%s", msg)
		return nil, true, nil
	}
	*idx = i
	return args[1:], false, nil
}

// parseConnmark is parse_connmark: zone, the control word, then index, in
// that order; tc_connmark's tail padding is zero (W214).
func (r *runner) parseConnmark(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	args, ok, err := r.kindWords(args, xtcpnl.TcActKindConnmark, r.connmarkExplain)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		r.connmarkExplain()
		return nil, false, nil
	}
	var sel xtcpnl.TcConnmark
	if len(args) > 0 && matches(args[0], "zone") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		z, good := getU16(args[0], 10)
		if !good {
			r.errf("connmark: Illegal \"zone\"\n")
			return nil, false, nil
		}
		sel.Zone = z
		args = args[1:]
	}
	if args, sel.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	args, done, err := r.actIndex(args, &sel.Index, "connmark: Illegal \"index\"\n")
	if err != nil || done {
		return nil, false, err
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaConnmarkParms, sel.Append(nil))
	ops.end(nest)
	return args, true, nil
}

// ctinfoArgs is parse_ctinfo's locals.
type ctinfoArgs struct {
	cpmarkmask, dscpmask, dscpstatemask uint32
	zone                                uint16
	sel                                 xtcpnl.TcGen
}

// parseCtinfo is parse_ctinfo: dscp MASK [STATEMASK], cpmark [MASK], zone,
// the control word and index, each once and in that order. A statemask or
// cpmark mask that is no number is left for the next action (W208); a
// zero mask is not sent (W209).
func (r *runner) parseCtinfo(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	args, ok, err := r.kindWords(args, xtcpnl.TcActKindCtinfo, r.ctinfoExplain)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		r.ctinfoExplain()
		return nil, false, nil
	}
	var a ctinfoArgs
	if len(args) > 0 && matches(args[0], "dscp") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		m, good := getU32(args[0], 0)
		if !good {
			r.errf("ctinfo: Illegal dscp \"mask\"\n")
			return nil, false, nil
		}
		a.dscpmask = m
		args = optionalU32(args, &a.dscpstatemask)
	}
	if len(args) > 0 && matches(args[0], "cpmark") {
		a.cpmarkmask = ^uint32(0)
		args = optionalU32(args, &a.cpmarkmask)
	}
	if len(args) > 0 && matches(args[0], "zone") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		z, good := getU16(args[0], 10)
		if !good {
			r.errf("ctinfo: Illegal \"zone\"\n")
			return nil, false, nil
		}
		a.zone = z
		args = args[1:]
	}
	if args, a.sel.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	args, done, err := r.actIndex(args, &a.sel.Index, "ctinfo: Illegal \"index\"\n")
	if err != nil || done {
		return nil, false, err
	}
	if a.dscpmask&a.dscpstatemask != 0 {
		r.errf("ctinfo: dscp mask & statemask must NOT overlap\n")
		return nil, false, nil
	}
	if a.dscpmask != 0 && a.dscpmask>>bits.TrailingZeros32(a.dscpmask) != 0x3f {
		r.errf("ctinfo: dscp mask must be 6 contiguous bits long\n")
		return nil, false, nil
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaCtinfoAct, a.sel.Append(nil))
	ops.put(maxMsg, xtcpnl.TcaCtinfoZone, binary.LittleEndian.AppendUint16(nil, a.zone))
	if a.dscpmask != 0 {
		ops.u32(maxMsg, xtcpnl.TcaCtinfoParmsDscpMask, a.dscpmask)
	}
	if a.dscpstatemask != 0 {
		ops.u32(maxMsg, xtcpnl.TcaCtinfoParmsDscpStatemask, a.dscpstatemask)
	}
	if a.cpmarkmask != 0 {
		ops.u32(maxMsg, xtcpnl.TcaCtinfoParmsCpmarkMask, a.cpmarkmask)
	}
	ops.end(nest)
	return args, true, nil
}

// optionalU32 is ctinfo's optional number after a keyword's word, args[0]:
// with a word after it (NEXT_ARG_OK) that word is read by get_u32 base 0
// and stepped over only when it is a number; with none, args runs out.
func optionalU32(args []string, v *uint32) []string {
	if len(args) <= 1 {
		return args[1:]
	}
	args = args[1:]
	if n, ok := getU32(args[0], 0); ok {
		*v = n
		return args[1:]
	}
	return args
}
