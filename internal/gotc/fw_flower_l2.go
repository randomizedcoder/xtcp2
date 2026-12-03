//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// f_flower.c's L2 keys at iproute2 v7.2.0: num_of_vlans, vlan and cvlan
// (:181-204, :1764-1846), both MPLS forms (:1475-1587, :1847-1951), the MAC
// addresses (flower_parse_eth_addr, :136), pppoe_sid and ppp_proto
// (:2133-2168) and cfm (:1589).

// MPLS label stack entry limits (uapi mpls.h: MPLS_LS_*_MASK >> SHIFT).
const (
	mplsLabelMax = 0xfffff
	mplsTcMax    = 7
	mplsBosMax   = 1
)

// PPP protocol numbers flower maps to ethertypes (ppp_defs.h).
const (
	pppIP     = 0x21
	pppIPv6   = 0x57
	pppMplsUC = 0x0281
	pppMplsMC = 0x0283
)

// flowerL2Arm is the chain from num_of_vlans to src_mac.
func flowerL2Arm(r *runner, m *fmod, st *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case a == wordNumOfVlans:
		return r.flowerVal(args, wordNumOfVlans, func(v []string) (bool, error) {
			n, ok := getU8(v[0], 10)
			if ok {
				st.numOfVlans = n
				m.ops.put(maxMsg, xtcpnl.TcaFlowerKeyNumOfVlans, []byte{n})
			}
			return ok, nil
		})
	case matches(a, "vlan_id"):
		return r.flowerVlanKey(m, args, "vlan_id", ethTypeVlan(st.tcProto, st.numOfVlans > 0), false, xtcpnl.TcaFlowerKeyVlanID)
	case matches(a, "vlan_prio"):
		return r.flowerVlanKey(m, args, "vlan_prio", ethTypeVlan(st.tcProto, st.numOfVlans > 0), true, xtcpnl.TcaFlowerKeyVlanPrio)
	case matches(a, "vlan_ethtype"):
		// The test is on the moving eth_type, where vlan_id's is on
		// tc_proto (W335).
		return r.flowerVal(args, "", func(v []string) (bool, error) {
			t, ok, err := r.flowerVlanEthType(m, v[0], st.ethType, true, st.numOfVlans > 0)
			if ok {
				st.vlanEthtype, st.ethType = t, t
			}
			return ok, err
		})
	case matches(a, "cvlan_id"):
		return r.flowerVlanKey(m, args, "cvlan_id", ethTypeVlan(st.vlanEthtype, st.numOfVlans > 1), false, xtcpnl.TcaFlowerKeyCvlanID)
	case matches(a, "cvlan_prio"):
		return r.flowerVlanKey(m, args, "cvlan_prio", ethTypeVlan(st.vlanEthtype, st.numOfVlans > 1), true, xtcpnl.TcaFlowerKeyCvlanPrio)
	case matches(a, "cvlan_ethtype"):
		return r.flowerVal(args, "", func(v []string) (bool, error) {
			t, ok, err := r.flowerVlanEthType(m, v[0], st.vlanEthtype, false, st.numOfVlans > 1)
			if ok {
				st.ethType = t
			}
			return ok, err
		})
	}
	return flowerMplsArm(r, m, st, args)
}

// ethTypeVlan is eth_type_vlan.
func ethTypeVlan(t uint16, goodNum bool) bool {
	return t == unix.ETH_P_8021Q || t == unix.ETH_P_8021AD || goodNum
}

// flowerVlanKey is vlan_id, vlan_prio and the cvlan pair: NEXT_ARG, the
// ethertype test with its message (no Illegal), then get_u16 within 12
// bits or get_u8 within 3, base 10, as a host-order u16 or a u8.
func (r *runner) flowerVlanKey(m *fmod, args []string, name string, vlanOK, prio bool, t uint16) ([]string, bool, error) {
	return r.flowerVal(args, "", func(v []string) (bool, error) {
		if !vlanOK {
			if name[0] == 'c' {
				r.errf("Can't set \"%s\" if inner vlan ethertype isn't 802.1Q or 802.1AD and num_of_vlans is less than 2\n", name)
			} else {
				r.errf("Can't set \"%s\" if ethertype isn't 802.1Q or 802.1AD and num_of_vlans is 0\n", name)
			}
			return false, nil
		}
		if prio {
			p, ok := getU8(v[0], 10)
			if !ok || p&^0x7 != 0 {
				r.errf("Illegal \"%s\"\n", name)
				return false, nil
			}
			m.ops.put(maxMsg, t, []byte{p})
			return true, nil
		}
		vid, ok := getU16(v[0], 10)
		if !ok || vid&^0xfff != 0 {
			r.errf("Illegal \"%s\"\n", name)
			return false, nil
		}
		m.ops.put(maxMsg, t, binary.LittleEndian.AppendUint16(nil, vid))
		return true, nil
	})
}

// flowerVlanEthType is flower_parse_vlan_eth_type: the outer (vlan) or
// inner (cvlan) test, then ll_proto_a2n, whose failure is invarg naming
// vlan_ethtype either way (W375); numbers are base 0 (W361). It returns
// the host-order ethertype.
func (r *runner) flowerVlanEthType(m *fmod, s string, ethType uint16, outer, goodNum bool) (uint16, bool, error) {
	if !ethTypeVlan(ethType, goodNum) {
		if outer {
			r.errf("Can't set \"vlan_ethtype\" if ethertype isn't 802.1Q or 802.1AD and num_of_vlans is 0\n")
		} else {
			r.errf("Can't set \"cvlan_ethtype\" if ethertype isn't 802.1Q or 802.1AD and num_of_vlans less than 2\n")
		}
		return 0, false, nil
	}
	be, ok := llProtoA2N(s)
	if !ok {
		return 0, false, r.invarg("invalid vlan_ethtype", s)
	}
	t := xtcpnl.TcaFlowerKeyVlanEthType
	if !outer {
		t = xtcpnl.TcaFlowerKeyCvlanEthType
	}
	m.ops.put(maxMsg, t, binary.LittleEndian.AppendUint16(nil, be))
	return bits.ReverseBytes16(be), true, nil
}

// flowerIsMpls is the MPLS arms' test on eth_type.
func flowerIsMpls(t uint16) bool { return t == unix.ETH_P_MPLS_UC || t == unix.ETH_P_MPLS_MC }

// flowerMplsArm is mpls and the old form's four keys.
func flowerMplsArm(r *runner, m *fmod, st *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case matches(a, "mpls"):
		v, err := r.nextArg(args)
		if err != nil {
			return nil, true, err
		}
		if !flowerIsMpls(st.ethType) {
			r.errf("Can't set \"mpls\" if ethertype isn't MPLS\n")
			return nil, true, errKindParse
		}
		if st.mplsOld {
			r.errf("Can't set \"mpls\" if \"mpls_label\", \"mpls_tc\", \"mpls_bos\" or \"mpls_ttl\" is set\n")
			return nil, true, errKindParse
		}
		st.mplsNew = true
		rest, err := r.flowerMpls(m, v)
		return rest, true, err
	case matches(a, "mpls_label"):
		return r.flowerMplsOld(m, st, args, "mpls_label", mplsLabelMax, xtcpnl.TcaFlowerKeyMplsLabel)
	case matches(a, "mpls_tc"):
		return r.flowerMplsOld(m, st, args, "mpls_tc", mplsTcMax, xtcpnl.TcaFlowerKeyMplsTc)
	case matches(a, "mpls_bos"):
		return r.flowerMplsOld(m, st, args, "mpls_bos", mplsBosMax, xtcpnl.TcaFlowerKeyMplsBos)
	case matches(a, "mpls_ttl"):
		return r.flowerMplsOld(m, st, args, "mpls_ttl", 0xff, xtcpnl.TcaFlowerKeyMplsTTL)
	case matches(a, "dst_mac"):
		return r.flowerVal(args, "dst_mac", func(v []string) (bool, error) {
			return r.flowerParseEthAddr(m, st, v, xtcpnl.TcaFlowerKeyEthDst, xtcpnl.TcaFlowerKeyEthDstMask), nil
		})
	case matches(a, "src_mac"):
		return r.flowerVal(args, "src_mac", func(v []string) (bool, error) {
			return r.flowerParseEthAddr(m, st, v, xtcpnl.TcaFlowerKeyEthSrc, xtcpnl.TcaFlowerKeyEthSrcMask), nil
		})
	}
	return nil, false, nil
}

// flowerMplsOld is mpls_label, mpls_tc, mpls_bos and mpls_ttl: NEXT_ARG,
// the MPLS test and the new form's conflict (messages, no Illegal), then
// base 10 within max. The label is a host-order u32, the rest u8s.
func (r *runner) flowerMplsOld(m *fmod, st *flowerState, args []string, name string, maxV uint32, t uint16) ([]string, bool, error) {
	return r.flowerVal(args, "", func(v []string) (bool, error) {
		if !flowerIsMpls(st.ethType) {
			r.errf("Can't set \"%s\" if ethertype isn't MPLS\n", name)
			return false, nil
		}
		if st.mplsNew {
			r.errf("Can't set \"%s\" if \"mpls\" is set\n", name)
			return false, nil
		}
		st.mplsOld = true
		if t == xtcpnl.TcaFlowerKeyMplsLabel {
			l, ok := getU32(v[0], 10)
			if !ok || l&^maxV != 0 {
				r.errf("Illegal \"%s\"\n", name)
				return false, nil
			}
			m.ops.u32(maxMsg, t, l)
			return true, nil
		}
		b, ok := getU8(v[0], 10)
		if !ok || uint32(b)&^maxV != 0 {
			r.errf("Illegal \"%s\"\n", name)
			return false, nil
		}
		m.ops.put(maxMsg, t, []byte{b})
		return true, nil
	})
}

// flowerMpls is flower_parse_mpls, from the word after mpls: an MPLS_OPTS
// nest of an LSE nest per `lse`, both NLA_F_NESTED. A first word that
// isn't lse leaves the nest empty and is parsed again by the main loop
// (W356); it returns the words from the first it didn't take.
func (r *runner) flowerMpls(m *fmod, args []string) ([]string, error) {
	nest := m.ops.begin(maxMsg, xtcpnl.TcaFlowerKeyMplsOpts|nlaFNested)
	for len(args) > 0 && matches(args[0], "lse") {
		v, err := r.nextArg(args)
		if err != nil {
			return nil, err
		}
		if args, err = r.flowerMplsLse(m, v); err != nil {
			return nil, err
		}
	}
	m.ops.end(nest)
	return args, nil
}

// flowerMplsLse is flower_parse_mpls_lse: depth, label, tc, bos and ttl by
// prefix in that order (`t` is tc, W400), base 10, repeats appended
// (W348); no depth is missarg (W399). Its messages don't say mpls (W401).
func (r *runner) flowerMplsLse(m *fmod, args []string) ([]string, error) {
	nest := m.ops.begin(maxMsg, xtcpnl.TcaFlowerKeyMplsOptsLse|nlaFNested)
	var depth uint8
	for len(args) > 0 {
		a := args[0]
		var name string
		var t uint16
		maxV := uint32(0xff)
		switch {
		case matches(a, wordDepth):
			name, t = wordDepth, xtcpnl.TcaFlowerKeyMplsOptLseDepth
		case matches(a, "label"):
			name, t, maxV = "label", xtcpnl.TcaFlowerKeyMplsOptLseLabel, mplsLabelMax
		case matches(a, "tc"):
			name, t, maxV = "tc", xtcpnl.TcaFlowerKeyMplsOptLseTc, mplsTcMax
		case matches(a, "bos"):
			name, t, maxV = "bos", xtcpnl.TcaFlowerKeyMplsOptLseBos, mplsBosMax
		case matches(a, "ttl"):
			name, t = "ttl", xtcpnl.TcaFlowerKeyMplsOptLseTTL
		}
		if name == "" {
			break
		}
		v, err := r.nextArg(args)
		if err != nil {
			return nil, err
		}
		if !flowerLseField(m, v[0], t, maxV, &depth) {
			r.errf("Illegal \"%s\"\n", name)
			return nil, errKindParse
		}
		args = v[1:]
	}
	if depth == 0 {
		return nil, r.missarg(wordDepth)
	}
	m.ops.end(nest)
	return args, nil
}

// flowerLseField parses and adds one LSE field: the label a get_u32, the
// rest get_u8, base 10 within maxV; depth must be 1 or more.
func flowerLseField(m *fmod, s string, t uint16, maxV uint32, depth *uint8) bool {
	if t == xtcpnl.TcaFlowerKeyMplsOptLseLabel {
		l, ok := getU32(s, 10)
		if !ok || l&^maxV != 0 {
			return false
		}
		m.ops.u32(maxMsg, t, l)
		return true
	}
	b, ok := getU8(s, 10)
	if !ok || uint32(b)&^maxV != 0 {
		return false
	}
	if t == xtcpnl.TcaFlowerKeyMplsOptLseDepth {
		if *depth = b; b < 1 {
			return false
		}
	}
	m.ops.put(maxMsg, t, []byte{b})
	return true
}

// flowerParseEthAddr is flower_parse_eth_addr: ll_addr_a2n into a 6-byte
// buffer, sent whole whatever length it parsed; then the mask: /BITS
// (get_unsigned base 10) as htonll(0xffffffffffff << (64 - BITS)), or
// another ll_addr_a2n over the same buffer, so a short mask keeps the
// key's tail (W371) and `/0x30` is a 1-byte mask (W373); no mask is all
// ones. The '/' is put back; ll_addr_a2n's ':' NULs are not (W406).
//
// A key shorter than 6 bytes sends uninitialised stack bytes (W370), and
// /0 or /65+ shifts by 64 or more (W372): both are refused by name once
// the parse succeeds, as tc would then send them.
func (r *runner) flowerParseEthAddr(m *fmod, st *flowerState, args []string, t, mt uint16) bool {
	w := args[0]
	key, mask, slash := strings.Cut(w, "/")
	var addr [6]byte
	_, cut, ok := r.llAddrA2N(addr[:], key)
	r.mem.nulEach(args, ':', cut)
	if !ok {
		return false
	}
	if n := llAddrLen(key, cut); n < len(addr) {
		st.refuse(fmt.Errorf("%w: flower MAC %q is %d bytes (tc sends %d uninitialised stack bytes, W370)",
			errNotImplemented, key, n, len(addr)-n))
	}
	m.ops.put(maxMsg, t, append([]byte(nil), addr[:]...))
	switch {
	case !slash:
		addr = [6]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	default:
		if b, isBits := getUnsigned(mask, 10); isBits {
			if b == 0 || b > 64 {
				st.refuse(fmt.Errorf("%w: flower MAC mask /%d (tc's shift by 64-%d is undefined, W372)",
					errNotImplemented, b, b))
			} else {
				var be [8]byte
				binary.BigEndian.PutUint64(be[:], uint64(0xffffffffffff)<<(64-b))
				copy(addr[:], be[:6])
			}
		} else {
			_, mcut, ok := r.llAddrA2N(addr[:], mask)
			r.flowerNulAfter(args, len(key)+1, ':', mcut)
			if !ok {
				return false
			}
		}
	}
	m.ops.put(maxMsg, mt, append([]byte(nil), addr[:]...))
	return true
}

// llAddrLen is what ll_addr_a2n returns for a key it took: 4 for a dotted
// one, else the groups it read (up to 7, W374).
func llAddrLen(key string, cut int) int {
	if strings.Contains(key, ".") {
		return 4
	}
	return min(cut+1, 7)
}

// flowerNulAfter is nul at each of the first n bytes c in words[0] from
// byte from on.
func (r *runner) flowerNulAfter(words []string, from int, c byte, n int) {
	w := words[0]
	for k := from; k < len(w) && n > 0; k++ {
		if w[k] == c {
			r.mem.nul(words, k)
			n--
		}
	}
}

// refuse keeps the first refusal by name, which parseFlowerFopt returns
// only if the whole parse succeeds: a later failure is tc's, which never
// sends.
func (st *flowerState) refuse(err error) {
	if st.refusal == nil {
		st.refusal = err
	}
}

// flowerPppArm is pppoe_sid and ppp_proto, both strcmp, both needing
// eth_type PPP_SES (messages, no Illegal for the test).
func (r *runner) flowerPppArm(m *fmod, st *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	if a != wordPppoeSid && a != "ppp_proto" {
		return nil, false, nil
	}
	return r.flowerVal(args, "", func(v []string) (bool, error) {
		if st.ethType != unix.ETH_P_PPP_SES {
			r.errf("Can't set \"%s\" if ethertype isn't PPPoE session\n", a)
			return false, nil
		}
		if a == wordPppoeSid {
			if !putBe16(&m.ops, v[0], 10, xtcpnl.TcaFlowerKeyPppoeSid) {
				r.errf("Illegal \"pppoe_sid\"\n")
				return false, nil
			}
			return true, nil
		}
		p, ok := pppProtoA2N(v[0])
		if !ok {
			return false, r.invarg("invalid ppp_proto", v[0])
		}
		switch p {
		case pppIP:
			st.ethType = unix.ETH_P_IP
		case pppIPv6:
			st.ethType = unix.ETH_P_IPV6
		case pppMplsUC:
			st.ethType = unix.ETH_P_MPLS_UC
		case pppMplsMC:
			st.ethType = unix.ETH_P_MPLS_MC
		}
		m.ops.put(maxMsg, xtcpnl.TcaFlowerKeyPppProto, binary.BigEndian.AppendUint16(nil, p))
		return true, nil
	})
}

// pppProtoA2N is ppp_proto_a2n (proto_a2n): a name by strcasecmp, else
// get_be16 base 0 (W361); `ipv4` is not a name (W362). It returns the
// host-order number.
func pppProtoA2N(s string) (uint16, bool) {
	for _, p := range pppProtoNames {
		if strings.EqualFold(p.name, s) {
			return p.id, true
		}
	}
	return getU16(s, 0)
}

// flowerCfm is flower_parse_cfm, from the word after cfm: the CFM test (a
// message that names no attribute, W337), then a CFM nest (NLA_F_NESTED)
// of mdl and op by strcmp, base 10, repeats appended (W349); the first
// other word ends it and is parsed again by the main loop, so a bare cfm
// is an empty nest (W356).
func (r *runner) flowerCfm(m *fmod, st *flowerState, args []string) ([]string, error) {
	if st.ethType != unix.ETH_P_CFM {
		r.errf("Can't set attribute if ethertype isn't CFM\n")
		return nil, errKindParse
	}
	nest := m.ops.begin(maxMsg, xtcpnl.TcaFlowerKeyCfm|nlaFNested)
	for len(args) > 0 {
		var t uint16
		var name string
		switch args[0] {
		case "mdl":
			t, name = xtcpnl.TcaFlowerKeyCfmMdLevel, "cfm md level"
		case "op":
			t, name = xtcpnl.TcaFlowerKeyCfmOpcode, "cfm opcode"
		}
		if name == "" {
			break
		}
		v, err := r.nextArg(args)
		if err != nil {
			return nil, err
		}
		if !putU8(&m.ops, v[0], 10, t) {
			r.errf("Illegal \"%s\"\n", name)
			return nil, errKindParse
		}
		args = v[1:]
	}
	m.ops.end(nest)
	return args, nil
}
