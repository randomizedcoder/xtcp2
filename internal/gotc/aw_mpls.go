//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math/bits"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/m_mpls.c parse_mpls at iproute2 v7.2.0.

// tcaMplsActDecTTL is TCA_MPLS_ACT_DEC_TTL, which m_mpls.go does not name.
const tcaMplsActDecTTL = 4

// mplsLabelUnset is parse_mpls's label before any `label`.
const mplsLabelUnset = 0xffffffff

// mplsExplain is m_mpls.c explain.
func (r *runner) mplsExplain() {
	r.errf("%s", "Usage: mpls pop [ protocol MPLS_PROTO ] [CONTROL]\n"+
		"       mpls push [ protocol MPLS_PROTO ] [ label MPLS_LABEL ] [ tc MPLS_TC ]\n"+
		"                 [ ttl MPLS_TTL ] [ bos MPLS_BOS ] [CONTROL]\n"+
		"       mpls mac_push [ protocol MPLS_PROTO ] [ label MPLS_LABEL ] [ tc MPLS_TC ]\n"+
		"                     [ ttl MPLS_TTL ] [ bos MPLS_BOS ] [CONTROL]\n"+
		"       mpls modify [ label MPLS_LABEL ] [ tc MPLS_TC ] [ ttl MPLS_TTL ]\n"+
		"                   [ bos MPLS_BOS ] [CONTROL]\n"+
		"           for pop, MPLS_PROTO is next header of packet - e.g. ip or mpls_uc\n"+
		"           for push and mac_push, MPLS_PROTO is one of mpls_uc or mpls_mc\n"+
		"               with default: mpls_uc\n"+
		"       CONTROL := reclassify | pipe | drop | continue | pass |\n"+
		"                  goto chain <CHAIN_INDEX>\n")
}

// mplsArgs is parse_mpls's locals.
type mplsArgs struct {
	parm         xtcpnl.TcActInt
	label        uint32
	action       uint32
	proto        uint16
	bos, tc, ttl uint8
}

// canModifyMplsFields is can_modify_mpls_fields.
func canModifyMplsFields(action uint32) bool {
	return action == tcaMplsActPush || action == tcaMplsActMacPush || action == tcaMplsActModify
}

// canSetEthtype is can_set_ethtype.
func canSetEthtype(action uint32) bool {
	return action == tcaMplsActPush || action == tcaMplsActMacPush || action == tcaMplsActPop
}

// parseMpls is parse_mpls: `index` straight after mpls skips the action
// check, the control word and the label and protocol checks; with no
// action word it is incomplete_command (W205); `p` is pop, `m` modify and
// `t` tc (W206); only push needs a label (W203); a protocol of 0 is unset
// (W204).
func (r *runner) parseMpls(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	a := mplsArgs{label: mplsLabelUnset, bos: 0xff, tc: 0xff}
	skip := args[0] == wordIndex
	if !skip {
		var done bool
		if args, done, err = r.mplsLoop(&a, args); err != nil || done {
			return nil, false, err
		}
		if a.action == 0 {
			return nil, false, r.incomplete()
		}
		if args, a.parm.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
			return nil, false, err
		}
		skip = len(args) > 0 && matches(args[0], wordIndex)
	}
	if skip {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, good := getU32(args[0], 10)
		if !good {
			return nil, false, r.invarg("illegal index", args[0])
		}
		a.parm.Index = i
		args = args[1:]
	}
	if a.action == tcaMplsActPush && a.label == mplsLabelUnset {
		return nil, false, r.missarg("label")
	}
	if (a.action == tcaMplsActPush || a.action == tcaMplsActMacPush) && a.proto != 0 &&
		a.proto != bits.ReverseBytes16(unix.ETH_P_MPLS_UC) && a.proto != bits.ReverseBytes16(unix.ETH_P_MPLS_MC) {
		mac := ""
		if a.action == tcaMplsActMacPush {
			mac = "mac_"
		}
		r.errf("invalid %spush protocol \"0x%04x\" - use mpls_(uc|mc)\n", mac, bits.ReverseBytes16(a.proto))
		return nil, false, nil
	}
	if a.action == tcaMplsActPop && a.proto == 0 {
		return nil, false, r.missarg("protocol")
	}
	a.parm.V = a.action
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaMplsParms, a.parm.Append(nil))
	if a.label != mplsLabelUnset {
		ops.u32(maxMsg, xtcpnl.TcaMplsLabel, a.label)
	}
	if a.proto != 0 {
		ops.put(maxMsg, xtcpnl.TcaMplsProto, binary.LittleEndian.AppendUint16(nil, a.proto))
	}
	if a.tc != 0xff {
		ops.put(maxMsg, xtcpnl.TcaMplsTC, []byte{a.tc})
	}
	if a.ttl != 0 {
		ops.put(maxMsg, xtcpnl.TcaMplsTTL, []byte{a.ttl})
	}
	if a.bos != 0xff {
		ops.put(maxMsg, xtcpnl.TcaMplsBos, []byte{a.bos})
	}
	ops.end(nest)
	return args, true, nil
}

// mplsActionA2N is the action words, in tc's order.
func mplsActionA2N(w string) (uint32, bool) {
	for _, c := range [...]struct {
		n string
		v uint32
	}{
		{wordPop, tcaMplsActPop}, {wordPush, tcaMplsActPush}, {wordModify, tcaMplsActModify},
		{"mac_push", tcaMplsActMacPush}, {"dec_ttl", tcaMplsActDecTTL},
	} {
		if matches(w, c.n) {
			return c.v, true
		}
	}
	return 0, false
}

// mplsLoop is parse_mpls's keyword loop: done is a second action word's
// return -1.
func (r *runner) mplsLoop(a *mplsArgs, args []string) (rest []string, done bool, err error) {
	for len(args) > 0 {
		w := args[0]
		if act, ok := mplsActionA2N(w); ok {
			if a.action != 0 {
				r.errf("Error: got \"%s\" but action already set to \"%s\"\n", w, mplsActionNames[a.action])
				r.mplsExplain()
				return nil, true, nil
			}
			a.action = act
			args = args[1:]
			continue
		}
		switch {
		case matches(w, "label"), matches(w, "tc"), matches(w, wordTTL), matches(w, "bos"):
			if args, err = r.mplsField(a, args); err != nil {
				return nil, false, err
			}
		case matches(w, "protocol"):
			if !canSetEthtype(a.action) {
				return nil, false, r.invarg("only valid for push, mac_push and pop", w)
			}
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			p, ok := llProtoA2N(args[0])
			if !ok {
				return nil, false, r.invarg("protocol is invalid", args[0])
			}
			a.proto = p
		case matches(w, helpWord):
			r.mplsExplain()
			return nil, false, exitCode(-1)
		default:
			return args, false, nil
		}
		args = args[1:]
	}
	return args, false, nil
}

// mplsField is the label, tc, ttl and bos arms, each invarg's exit unless
// the action is push, mac_push or modify; it returns args at the value.
func (r *runner) mplsField(a *mplsArgs, args []string) ([]string, error) {
	w := args[0]
	if !canModifyMplsFields(a.action) {
		return nil, r.invarg("only valid for push, mac_push and modify", w)
	}
	args, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	v := args[0]
	switch {
	case matches(w, "label"):
		l, ok := getU32(v, 0)
		if !ok || l > 0xfffff {
			return nil, r.invarg("label must be <=0xFFFFF", v)
		}
		a.label = l
	case matches(w, "tc"):
		t, ok := getU8(v, 0)
		if !ok || t&^0x7 != 0 {
			return nil, r.invarg("tc field is 3 bits max", v)
		}
		a.tc = t
	case matches(w, wordTTL):
		t, ok := getU8(v, 0)
		if !ok || t == 0 {
			return nil, r.invarg("ttl must be >0 and <=255", v)
		}
		a.ttl = t
	default:
		b, ok := getU8(v, 0)
		if !ok || b&^0x1 != 0 {
			return nil, r.invarg("bos must be 0 or 1", v)
		}
		a.bos = b
	}
	return args, nil
}
