//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math/bits"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/m_vlan.c parse_vlan and lib/ll_addr.c ll_addr_a2n at iproute2 v7.2.0.

// The TCA_VLAN_ACT_* values parse_vlan sets that m_vlan.go does not name.
const (
	tcaVlanActPop    = 1
	tcaVlanActPopEth = 4
)

// vlanExplain is m_vlan.c explain.
func (r *runner) vlanExplain() {
	r.errf("%s", "Usage: vlan pop [CONTROL]\n"+
		"       vlan push [ protocol VLANPROTO ] id VLANID [ priority VLANPRIO ] [CONTROL]\n"+
		"       vlan modify [ protocol VLANPROTO ] id VLANID [ priority VLANPRIO ] [CONTROL]\n"+
		"       vlan pop_eth [CONTROL]\n"+
		"       vlan push_eth dst_mac LLADDR src_mac LLADDR [CONTROL]\n"+
		"       VLANPROTO is one of 802.1Q or 802.1AD\n"+
		"            with default: 802.1Q\n"+
		"       CONTROL := reclassify | pipe | drop | continue | pass |\n"+
		"                  goto chain <CHAIN_INDEX>\n")
}

// vlanArgs is parse_vlan's locals.
type vlanArgs struct {
	action                   uint32
	dst, src                 [ethAlenCst]byte
	dstSet, srcSet           bool
	id, proto                uint16
	prio                     uint8
	idSet, protoSet, prioSet bool
	parm                     xtcpnl.TcActInt
}

// hasPushAttribs is has_push_attribs.
func hasPushAttribs(action uint32) bool {
	return action == tcaVlanActPush || action == tcaVlanActModify
}

// parseVlan is parse_vlan: `p` is pop (W170); id is get_u16 in base 0, so
// 010 is 8, and 4095 is not checked (W171); the control word and index
// come after the keywords, in that order (W175).
func (r *runner) parseVlan(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	a := vlanArgs{}
	args, done, err := r.vlanLoop(&a, args)
	if err != nil || done {
		return nil, false, err
	}
	if args, a.parm.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	if len(args) > 0 && matches(args[0], "index") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, ok := getU32(args[0], 10)
		if !ok {
			r.errf("vlan: Illegal \"index\"\n")
			return nil, false, nil
		}
		a.parm.Index = i
		args = args[1:]
	}
	if hasPushAttribs(a.action) && !a.idSet {
		r.errf("id needs to be set for %s\n", vlanActionNames[a.action])
		r.vlanExplain()
		return nil, false, nil
	}
	if a.action == tcaVlanActPushEth {
		switch {
		case !a.dstSet:
			r.errf("dst_mac needs to be set for %s\n", vlanActionNames[a.action])
			r.vlanExplain()
			return nil, false, nil
		case !a.srcSet:
			r.errf("src_mac needs to be set for %s\n", vlanActionNames[a.action])
			r.vlanExplain()
			return nil, false, nil
		}
	}
	a.parm.V = a.action
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaVlanParms, a.parm.Append(nil))
	if a.idSet {
		ops.put(maxMsg, xtcpnl.TcaVlanPushVlanID, binary.LittleEndian.AppendUint16(nil, a.id))
	}
	if a.protoSet {
		if a.proto != bits.ReverseBytes16(unix.ETH_P_8021Q) && a.proto != bits.ReverseBytes16(unix.ETH_P_8021AD) {
			r.errf("protocol not supported\n")
			r.vlanExplain()
			return nil, false, nil
		}
		ops.put(maxMsg, xtcpnl.TcaVlanPushVlanProtocol, binary.LittleEndian.AppendUint16(nil, a.proto))
	}
	if a.prioSet {
		ops.put(maxMsg, xtcpnl.TcaVlanPushVlanPriority, []byte{a.prio})
	}
	if a.dstSet {
		ops.put(maxMsg, xtcpnl.TcaVlanPushEthDst, append([]byte(nil), a.dst[:]...))
	}
	if a.srcSet {
		ops.put(maxMsg, xtcpnl.TcaVlanPushEthSrc, append([]byte(nil), a.src[:]...))
	}
	ops.end(nest)
	return args, true, nil
}

// vlanLoop is parse_vlan's keyword loop: done is a return -1.
func (r *runner) vlanLoop(a *vlanArgs, args []string) (rest []string, done bool, err error) {
	for len(args) > 0 {
		w := args[0]
		if act, ok := vlanActionA2N(w); ok {
			if a.action != 0 {
				r.errf("unexpected \"%s\" - action already specified\n", w)
				r.vlanExplain()
				return nil, true, nil
			}
			a.action = act
			args = args[1:]
			continue
		}
		switch {
		case matches(w, "id"), matches(w, "protocol"), matches(w, "priority"):
			if args, err = r.vlanPushAttr(a, args); err != nil {
				return nil, false, err
			}
		case matches(w, "dst_mac"), matches(w, "src_mac"):
			if args, err = r.vlanMac(a, args); err != nil {
				return nil, false, err
			}
		case matches(w, helpWord):
			r.vlanExplain()
			return nil, false, exitCode(-1)
		default:
			return args, false, nil
		}
		args = args[1:]
	}
	return args, false, nil
}

// vlanActionA2N is the action words, in tc's order: pop before pop_eth,
// push before push_eth, so a prefix of both is the first.
func vlanActionA2N(w string) (uint32, bool) {
	for _, c := range [...]struct {
		n string
		v uint32
	}{
		{wordPop, tcaVlanActPop}, {wordPush, tcaVlanActPush}, {wordModify, tcaVlanActModify},
		{"pop_eth", tcaVlanActPopEth}, {"push_eth", tcaVlanActPushEth},
	} {
		if matches(w, c.n) {
			return c.v, true
		}
	}
	return 0, false
}

// vlanPushAttr is the id, protocol and priority arms, each invarg's exit
// unless the action is push or modify; it returns args at the value.
func (r *runner) vlanPushAttr(a *vlanArgs, args []string) ([]string, error) {
	w := args[0]
	if !hasPushAttribs(a.action) {
		return nil, r.invarg("only valid for push/modify", w)
	}
	args, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	v := args[0]
	switch {
	case matches(w, "id"):
		id, ok := getU16(v, 0)
		if !ok {
			return nil, r.invarg("id is invalid", v)
		}
		a.id, a.idSet = id, true
	case matches(w, "protocol"):
		p, ok := llProtoA2N(v)
		if !ok {
			return nil, r.invarg("protocol is invalid", v)
		}
		a.proto, a.protoSet = p, true
	default:
		p, ok := getU8(v, 0)
		if !ok || p&^0x7 != 0 {
			return nil, r.invarg("prio is invalid", v)
		}
		a.prio, a.prioSet = p, true
	}
	return args, nil
}

// vlanMac is the dst_mac and src_mac arms: invarg's exit unless the action
// is push_eth; ll_addr_a2n has cut argv at its first colon by the time
// invarg prints it (W172).
func (r *runner) vlanMac(a *vlanArgs, args []string) ([]string, error) {
	w := args[0]
	if a.action != tcaVlanActPushEth {
		return nil, r.invarg("only valid for push_eth", w)
	}
	args, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	dst, msg := &a.dst, "dst_mac is invalid"
	if matches(w, "src_mac") {
		dst, msg = &a.src, "src_mac is invalid"
	}
	shown, cut, ok := r.llAddrA2N(dst[:], args[0])
	r.mem.nulEach(args, ':', cut)
	if !ok {
		return nil, r.invarg(msg, shown)
	}
	if dst == &a.dst {
		a.dstSet = true
	} else {
		a.srcSet = true
	}
	return args, nil
}

// llAddrA2N is ll_addr_a2n(lladdr, len(lladdr), arg): with a dot anywhere,
// get_addr_1's IPv4 address in the first 4 bytes; otherwise up to
// len(lladdr) colon-separated groups, each glibc sscanf "%x" (scanfHex,
// so `0x` with no digit is no conversion) in 0..255, so `aa` is one byte
// and an eighth group is never read (W172). Each colon reached is written
// to NUL before its group is read, and cut is how many: shown is argv as
// tc then prints it, cut at its first colon, and the caller writes the
// NULs into argv's memory.
func (r *runner) llAddrA2N(lladdr []byte, arg string) (shown string, cut int, ok bool) {
	if strings.Contains(arg, ".") {
		pfx, ok := getAddr1(arg, unix.AF_INET)
		if !ok {
			r.errf("\"%s\" is invalid lladdr.\n", arg)
			return arg, 0, false
		}
		if len(lladdr) < 4 {
			return arg, 0, false
		}
		copy(lladdr, pfx.data[:4])
		return arg, 0, true
	}
	shown, _, _ = strings.Cut(arg, ":")
	for i := range lladdr {
		g, next, more := strings.Cut(arg, ":")
		if more {
			cut++
		}
		v, _, ok := scanfHex(g)
		temp := cint.Int(cint.Low32(v)) // sscanf %x into an int
		if !ok || temp < 0 || temp > 255 {
			r.errf("\"%s\" is invalid lladdr.\n", g)
			return shown, cut, false
		}
		lladdr[i] = byte(temp)
		if !more {
			break
		}
		arg = next
	}
	return shown, cut, true
}
