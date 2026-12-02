//go:build gotc_write

package gotc

import (
	"encoding/binary"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_ife.c parse_ife at iproute2 v7.2.0.

// ethPIfe is ETH_P_IFE, the type ife prints when none is given.
const ethPIfe = 0xED3E

// ifeExplain is m_ife.c ife_explain.
func (r *runner) ifeExplain() {
	r.errf("%s", "Usage:... ife {decode|encode} [{ALLOW|USE} ATTR] [dst DMAC] [src SMAC] [type TYPE] [CONTROL] [index INDEX]\n"+
		"\tALLOW := Encode direction. Allows encoding specified metadata\n"+
		"\t\t e.g \"allow mark\"\n"+
		"\tUSE := Encode direction. Enforce Static encoding of specified metadata\n"+
		"\t\t e.g \"use mark 0x12\"\n"+
		"\tATTR := mark (32-bit), prio (32-bit), tcindex (16-bit)\n"+
		"\tDMAC := 6 byte Destination MAC address to encode\n"+
		"\tSMAC := optional 6 byte Source MAC address to encode\n"+
		"\tTYPE := optional 16 bit ethertype to encode\n"+
		"\tCONTROL := reclassify|pipe|drop|continue|ok\n"+
		"\tINDEX := optional IFE table index value used\n"+
		"encode is used for sending IFE packets\n"+
		"decode is used for receiving IFE packets\n")
}

// ifeUsage is ife_usage: exit(-1), which ends a -force batch (W268).
func (r *runner) ifeUsage() error {
	r.ifeExplain()
	return exitCode(-1)
}

// ifeArgs is parse_ife's locals.
type ifeArgs struct {
	p                   xtcpnl.TcIfe
	ok                  int
	dbuf, sbuf          [ethAlenCst]byte
	daddr, saddr        bool
	ifeType             uint16
	userType            bool
	mark, prio, tcindex bool // allow
	markV, prioV        uint32
	tcindexV            uint16
}

// parseIfe is parse_ife: the keyword loop, then the control word, then
// the index in base 0, which counts as a mode, so `ife index 5` is a
// decode (W267, W272); with neither mode nor index it is a usage exit
// (W268). The nest opens only now (W274); decode sends PARMS alone,
// dropping dst, src, type, allow and use (W273); encode always sends
// METALST, in the order mark, prio, tcindex, with use's value over allow
// and a value of 0 sending nothing (W271), TYPE in host order (W274), and
// the default type printed (AC70).
func (r *runner) parseIfe(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	var a ifeArgs
	args, err := r.ifeLoop(&a, args)
	if err != nil {
		return nil, false, err
	}
	if args, a.p.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	if len(args) > 0 && matches(args[0], "index") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, good := getU32(args[0], 0)
		if !good {
			r.errf("ife: Illegal \"index\"\n")
			return nil, false, nil
		}
		a.p.Index = i
		a.ok++
		args = args[1:]
	}
	if a.ok == 0 {
		r.errf("IFE requires decode/encode specified\n")
		return nil, false, r.ifeUsage()
	}
	tail := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaIfeParms, a.p.Append(nil))
	if a.p.Flags&xtcpnl.IfeEncode != 0 {
		r.ifeEncode(ops, &a)
	}
	ops.end(tail)
	return args, true, nil
}

// ifeEncode is parse_ife's encode attributes, between PARMS and the end of
// the options nest.
func (r *runner) ifeEncode(ops *fops, a *ifeArgs) {
	if a.daddr {
		ops.put(maxMsg, xtcpnl.TcaIfeDmac, append([]byte(nil), a.dbuf[:]...))
	}
	if a.userType {
		ops.put(maxMsg, xtcpnl.TcaIfeType, binary.LittleEndian.AppendUint16(nil, a.ifeType))
	} else {
		r.errf("IFE type 0x%04X\n", ethPIfe)
	}
	if a.saddr {
		ops.put(maxMsg, xtcpnl.TcaIfeSmac, append([]byte(nil), a.sbuf[:]...))
	}
	lst := ops.begin(maxMsg, xtcpnl.TcaIfeMetalst)
	switch {
	case a.markV != 0:
		ops.u32(maxMsg, xtcpnl.IfeMetaSkbmark, a.markV)
	case a.mark:
		ops.put(maxMsg, xtcpnl.IfeMetaSkbmark, nil)
	}
	switch {
	case a.prioV != 0:
		ops.u32(maxMsg, xtcpnl.IfeMetaPrio, a.prioV)
	case a.prio:
		ops.put(maxMsg, xtcpnl.IfeMetaPrio, nil)
	}
	switch {
	case a.tcindexV != 0:
		ops.put(maxMsg, xtcpnl.IfeMetaTcindex, binary.LittleEndian.AppendUint16(nil, a.tcindexV))
	case a.tcindex:
		ops.put(maxMsg, xtcpnl.IfeMetaTcindex, nil)
	}
	ops.end(lst)
}

// ifeLoop is parse_ife's keyword loop, in tc's order: a word `ife` is a
// prefix of is skipped by NEXT_ARG, so it is incomplete at the end of the
// line (W269); `d` is decode and dst needs `ds`, the last of decode and
// encode wins (W270); every bad value is invarg's exit (W268).
func (r *runner) ifeLoop(a *ifeArgs, args []string) ([]string, error) {
	var err error
	for len(args) > 0 {
		w := args[0]
		switch {
		case matches(w, xtcpnl.TcActKindIfe):
			if args, err = r.nextArg(args); err != nil {
				return nil, err
			}
			continue
		case matches(w, "decode"):
			a.p.Flags = 0 // IFE_DECODE
			a.ok++
		case matches(w, "encode"):
			a.p.Flags = xtcpnl.IfeEncode
			a.ok++
		case matches(w, "allow"):
			if args, err = r.nextArg(args); err != nil {
				return nil, err
			}
			if err = r.ifeAllow(a, args[0]); err != nil {
				return nil, err
			}
		case matches(w, "use"):
			if args, err = r.ifeUse(a, args); err != nil {
				return nil, err
			}
		case matches(w, wordType):
			if args, err = r.nextArg(args); err != nil {
				return nil, err
			}
			t, good := getU16(args[0], 0)
			if !good {
				return nil, r.invarg("ife type is invalid", args[0])
			}
			a.ifeType, a.userType = t, true
			r.errf("IFE type 0x%04X\n", t)
		case matches(w, wordDst), matches(w, wordSrc):
			if args, err = r.nextArg(args); err != nil {
				return nil, err
			}
			if err = r.ifeMac(a, matches(w, wordDst), args[0]); err != nil {
				return nil, err
			}
		case matches(w, helpWord):
			return nil, r.ifeUsage()
		default:
			return args, nil
		}
		args = args[1:]
	}
	return args, nil
}

// ifeAllow is the allow arm's attribute.
func (r *runner) ifeAllow(a *ifeArgs, v string) error {
	switch {
	case matches(v, "mark"):
		a.mark = true
	case matches(v, wordPrio):
		a.prio = true
	case matches(v, "tcindex"):
		a.tcindex = true
	default:
		return r.invarg("Illegal meta define", v)
	}
	return nil
}

// ifeUse is the use arm: the attribute and its value, base 0; args is
// left at the value.
func (r *runner) ifeUse(a *ifeArgs, args []string) ([]string, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	attr := args[0]
	var name string
	switch {
	case matches(attr, "mark"):
		name = "mark"
	case matches(attr, wordPrio):
		name = wordPrio
	case matches(attr, "tcindex"):
		name = "tcindex"
	default:
		return nil, r.invarg("Illegal meta use type", attr)
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, err
	}
	v := args[0]
	var good bool
	switch name {
	case "mark":
		a.markV, good = getU32(v, 0)
	case wordPrio:
		a.prioV, good = getU32(v, 0)
	default:
		a.tcindexV, good = getU16(v, 0)
	}
	if !good {
		return nil, r.invarg("ife "+name+" val is invalid", v)
	}
	return args, nil
}

// ifeMac is the dst and src arms: sscanf "%hhx:..." (W196), invarg's exit
// on fewer than six, then the address echoed to stderr.
func (r *runner) ifeMac(a *ifeArgs, dst bool, v string) error {
	buf, n := sscanfMac(v)
	if n != ethAlenCst {
		return r.invarg("Invalid mac address", v)
	}
	if dst {
		a.dbuf, a.daddr = buf, true
		r.errf("dst MAC address <%s>\n", v)
	} else {
		a.sbuf, a.saddr = buf, true
		r.errf("src MAC address <%s>\n", v)
	}
	return nil
}
