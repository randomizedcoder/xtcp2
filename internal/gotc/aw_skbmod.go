//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_skbmod.c parse_skbmod at iproute2 v7.2.0.

// The SKBMOD_F_* bits xtcpnl does not name.
const (
	skbmodFDmac  = 1 << 0
	skbmodFSmac  = 1 << 1
	skbmodFEtype = 1 << 2
)

// skbmodExplain is m_skbmod.c skbmod_explain.
func (r *runner) skbmodExplain() {
	r.errf("%s", "Usage:... skbmod { set <SETTABLE> | swap <SWAPPABLE> | ecn } [CONTROL] [index INDEX]\n"+
		"where SETTABLE is: [dmac DMAC] [smac SMAC] [etype ETYPE]\n"+
		"where SWAPPABLE is: \"mac\" to swap mac addresses\n"+
		"\tDMAC := 6 byte Destination MAC address\n"+
		"\tSMAC := optional 6 byte Source MAC address\n"+
		"\tETYPE := optional 16 bit ethertype\n"+
		"\tCONTROL := reclassify | pipe | drop | continue | ok |\n"+
		"\t           goto chain <CHAIN_INDEX>\n"+
		"\tINDEX := skbmod index value to use\n")
}

// skbmodUsage is skbmod_usage: exit(-1) (W201).
func (r *runner) skbmodUsage() error {
	r.skbmodExplain()
	return exitCode(-1)
}

// skbmodArgs is parse_skbmod's locals.
type skbmodArgs struct {
	p            xtcpnl.TcSkbmod
	ok           int
	dbuf, sbuf   [ethAlenCst]byte
	daddr, saddr bool
	etype        uint16
}

// parseSkbmod is parse_skbmod: free keywords in any order and mix (W197),
// skbmod, swap and set each a NEXT_ARG (so a bare `set` is incomplete,
// W191), the MACs by sscanf "%hhx:..." (W196), debug lines on stderr for
// each set (W199), etype 0 a flag with no ETYPE (W198), and the index in
// base 0 (W200).
func (r *runner) parseSkbmod(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	var a skbmodArgs
	args, done, err := r.skbmodLoop(&a, args)
	if err != nil || done {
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
			r.errf("skbmod: Illegal \"index\"\n")
			return nil, false, nil
		}
		a.p.Index = i
		a.ok++
		args = args[1:]
	}
	if a.ok == 0 {
		r.errf("skbmod requires at least one option\n")
		return nil, false, r.skbmodUsage()
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaSkbmodParms, a.p.Append(nil))
	if a.daddr {
		ops.put(maxMsg, xtcpnl.TcaSkbmodDmac, append([]byte(nil), a.dbuf[:]...))
	}
	if a.etype != 0 {
		ops.put(maxMsg, xtcpnl.TcaSkbmodEtype, binary.LittleEndian.AppendUint16(nil, a.etype))
	}
	if a.saddr {
		ops.put(maxMsg, xtcpnl.TcaSkbmodSmac, append([]byte(nil), a.sbuf[:]...))
	}
	ops.end(nest)
	return args, true, nil
}

// skbmodLoop is parse_skbmod's keyword loop, in tc's order: `s` is skbmod,
// `e` etype. done is a return -1.
func (r *runner) skbmodLoop(a *skbmodArgs, args []string) (rest []string, done bool, err error) {
	for len(args) > 0 {
		w := args[0]
		switch {
		case matches(w, xtcpnl.TcActKindSkbmod), matches(w, "swap"), matches(w, "set"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			continue
		case matches(w, "mac"):
			a.p.Flags |= xtcpnl.SkbmodFSwapmac
			a.ok++
		case matches(w, "etype"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			e, good := getU16(args[0], 0)
			if !good {
				return nil, false, r.invarg("ethertype is invalid", args[0])
			}
			a.etype = e
			r.errf("skbmod etype 0x%x\n", e)
			a.p.Flags |= skbmodFEtype
			a.ok++
		case matches(w, "dmac"), matches(w, "smac"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if !r.skbmodMac(a, matches(w, "dmac"), args[0]) {
				return nil, true, nil
			}
		case matches(w, "ecn"):
			a.p.Flags |= xtcpnl.SkbmodFEcn
			a.ok++
		case matches(w, helpWord):
			return nil, false, r.skbmodUsage()
		default:
			return args, false, nil
		}
		args = args[1:]
	}
	return args, false, nil
}

// skbmodMac is the dmac and smac arms: false is their -1.
func (r *runner) skbmodMac(a *skbmodArgs, dst bool, v string) bool {
	buf, n := sscanfMac(v)
	switch {
	case dst && n != ethAlenCst:
		r.errf("Invalid dst mac address %s\n", v)
		return false
	case !dst && n != ethAlenCst:
		r.errf("Invalid smac address %s\n", v)
		return false
	case dst:
		a.dbuf, a.daddr = buf, true
		a.p.Flags |= skbmodFDmac
		r.errf("dst MAC address <%s>\n", v)
	default:
		a.sbuf, a.saddr = buf, true
		a.p.Flags |= skbmodFSmac
		r.errf("src MAC address <%s>\n", v)
	}
	a.ok++
	return true
}

// sscanfMac is glibc sscanf(s, "%hhx:%hhx:%hhx:%hhx:%hhx:%hhx", ...): the
// conversions made, each value's low byte, and what follows the sixth is
// never looked at (W196).
func sscanfMac(s string) (b [ethAlenCst]byte, n int) {
	for n < ethAlenCst {
		if n > 0 {
			if s == "" || s[0] != ':' {
				return b, n
			}
			s = s[1:]
		}
		v, rest, ok := scanfHex(s)
		if !ok {
			return b, n
		}
		b[n] = byte(v & math.MaxUint8)
		s = rest
		n++
	}
	return b, n
}

// scanfHex is one glibc scanf %x conversion: leading space, a sign, a
// leading 0 and its x, then hex digits, as strtoul reads them: a minus
// negates and overflow is ULONG_MAX. ok is false when no digit was read,
// and a 0x with no hex digit after it is no conversion at all: glibc has
// taken the x and cannot give it back, so `0x:` fails where strtoul reads
// the 0 (checked against glibc 2.44: sscanf("0x:2", "%x") is 0).
func scanfHex(s string) (v uint64, rest string, ok bool) {
	t := skipSpace(s)
	neg := false
	if t != "" && (t[0] == '+' || t[0] == '-') {
		neg = t[0] == '-'
		t = t[1:]
	}
	zero := t != "" && t[0] == '0'
	if zero {
		t = t[1:]
		if t != "" && t[0]|0x20 == 'x' {
			t = t[1:]
			zero = false // the 0 was the prefix's, so a digit must follow
		}
	}
	i, over := 0, false
	for ; i < len(t) && hexVal(t[i]) >= 0; i++ {
		d8, _ := cint.U8(hexVal(t[i]))
		d := uint64(d8)
		if v > (math.MaxUint64-d)/16 {
			over = true
		}
		v = v*16 + d
	}
	if i == 0 && !zero {
		return 0, s, false
	}
	switch {
	case over:
		v = math.MaxUint64
	case neg:
		v = -v
	}
	return v, t[i:], true
}
