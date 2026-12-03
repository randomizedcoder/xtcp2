//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// f_flower.c's L3 and L4 keys at iproute2 v7.2.0: ip_proto (:424), the
// addresses (:476-550), the u8 keys and arp_op (:552-627), icmp (:629),
// spi and l2tpv3 (:681-723), ports and ranges (:725-865), tcp_flags
// (:867) and tos/ttl (:900).

// flowerL3Arm is the chain from ip_proto to code.
func flowerL3Arm(r *runner, m *fmod, st *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case matches(a, "ip_proto"):
		return r.flowerVal(args, "ip_proto", func(v []string) (bool, error) {
			return r.flowerParseIPProto(m, st, v[0]), nil
		})
	case matches(a, "ip_tos"):
		return r.flowerVal(args, "ip_tos", func(v []string) (bool, error) {
			return flowerTosTTL(&m.ops, v[0], xtcpnl.TcaFlowerKeyIPTos, xtcpnl.TcaFlowerKeyIPTosMask), nil
		})
	case matches(a, "ip_ttl"):
		return r.flowerVal(args, "ip_ttl", func(v []string) (bool, error) {
			return flowerTosTTL(&m.ops, v[0], xtcpnl.TcaFlowerKeyIPTTL, xtcpnl.TcaFlowerKeyIPTTLMask), nil
		})
	case matches(a, wordDstIP):
		return r.flowerVal(args, wordDstIP, func(v []string) (bool, error) {
			return r.flowerParseIPAddr(m, v[0], st.ethType, flowerAddrTypes{xtcpnl.TcaFlowerKeyIPv4Dst,
				xtcpnl.TcaFlowerKeyIPv4DstMask, xtcpnl.TcaFlowerKeyIPv6Dst, xtcpnl.TcaFlowerKeyIPv6DstMask})
		})
	case matches(a, wordSrcIP):
		return r.flowerVal(args, wordSrcIP, func(v []string) (bool, error) {
			return r.flowerParseIPAddr(m, v[0], st.ethType, flowerAddrTypes{xtcpnl.TcaFlowerKeyIPv4Src,
				xtcpnl.TcaFlowerKeyIPv4SrcMask, xtcpnl.TcaFlowerKeyIPv6Src, xtcpnl.TcaFlowerKeyIPv6SrcMask})
		})
	case matches(a, wordDstPort):
		return r.flowerVal(args, wordDstPort, func(v []string) (bool, error) {
			return r.flowerPort(m, v, st.ipProto, false), nil
		})
	case matches(a, "src_port"):
		return r.flowerVal(args, "src_port", func(v []string) (bool, error) {
			return r.flowerPort(m, v, st.ipProto, true), nil
		})
	case matches(a, "tcp_flags"):
		return r.flowerVal(args, "tcp_flags", func(v []string) (bool, error) {
			return flowerTCPFlags(&m.ops, v[0]), nil
		})
	case matches(a, wordType):
		return r.flowerVal(args, "icmp type", func(v []string) (bool, error) {
			return flowerICMP(&m.ops, v[0], st, false), nil
		})
	case matches(a, "code"):
		return r.flowerVal(args, "icmp code", func(v []string) (bool, error) {
			return flowerICMP(&m.ops, v[0], st, true), nil
		})
	}
	return flowerL4Arm(r, m, st, args)
}

// flowerL4Arm is the chain from l2tpv3_sid to arp_sha, then pppoe_sid and
// ppp_proto.
func flowerL4Arm(r *runner, m *fmod, st *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case a == "l2tpv3_sid":
		return r.flowerVal(args, "", func(v []string) (bool, error) {
			if st.ipProto != ipprotoL2TP {
				r.errf("Can't set \"l2tpv3_sid\" if ip_proto isn't l2tp\n")
				return false, nil
			}
			if !putBe32(&m.ops, v[0], 10, xtcpnl.TcaFlowerKeyL2tpv3Sid) {
				r.errf("Illegal \"l2tpv3 session id\"\n")
				return false, nil
			}
			return true, nil
		})
	case a == "spi":
		return r.flowerVal(args, "", func(v []string) (bool, error) {
			return r.flowerSpi(m, v[0], st.ipProto), nil
		})
	case matches(a, "arp_tip"):
		return r.flowerArpIP(m, st, args, "arp_tip", xtcpnl.TcaFlowerKeyArpTip, xtcpnl.TcaFlowerKeyArpTipMask)
	case matches(a, "arp_sip"):
		return r.flowerArpIP(m, st, args, "arp_sip", xtcpnl.TcaFlowerKeyArpSip, xtcpnl.TcaFlowerKeyArpSipMask)
	case matches(a, "arp_op"):
		return r.flowerVal(args, "arp_op", func(v []string) (bool, error) {
			if !flowerEthTypeArp(st.ethType) {
				return false, nil
			}
			return flowerU8(&m.ops, v[0], xtcpnl.TcaFlowerKeyArpOp, xtcpnl.TcaFlowerKeyArpOpMask, true), nil
		})
	case matches(a, "arp_tha"):
		return r.flowerVal(args, "arp_tha", func(v []string) (bool, error) {
			return r.flowerParseEthAddr(m, st, v, xtcpnl.TcaFlowerKeyArpTha, xtcpnl.TcaFlowerKeyArpThaMask), nil
		})
	case matches(a, "arp_sha"):
		return r.flowerVal(args, "arp_sha", func(v []string) (bool, error) {
			return r.flowerParseEthAddr(m, st, v, xtcpnl.TcaFlowerKeyArpSha, xtcpnl.TcaFlowerKeyArpShaMask), nil
		})
	}
	return r.flowerPppArm(m, st, args)
}

// flowerParseIPProto is flower_parse_ip_proto: eth_type must be IP or IPv6
// ("Illegal "eth_type" for ip proto", W333); tcp, udp, sctp and icmp by
// prefix, icmpv6 too but after icmp, l2tp, esp and ah exactly, anything
// else get_u8 base 16, so `17` is 23 and `e` 14 (W328, W329).
func (r *runner) flowerParseIPProto(m *fmod, st *flowerState, s string) bool {
	ip, ip6 := st.ethType == unix.ETH_P_IP, st.ethType == unix.ETH_P_IPV6
	var p uint8
	var ok bool
	switch {
	case !ip && !ip6:
	case matches(s, "tcp"):
		p, ok = ipprotoTCP, true
	case matches(s, "udp"):
		p, ok = ipprotoUDP, true
	case matches(s, "sctp"):
		p, ok = ipprotoSCTP, true
	case matches(s, "icmp"):
		p, ok = ipprotoICMP, ip
	case matches(s, "icmpv6"):
		p, ok = ipprotoICMPv6, ip6
	case s == "l2tp":
		p, ok = ipprotoL2TP, true
	case s == "esp":
		p, ok = ipprotoESP, true
	case s == "ah":
		p, ok = ipprotoAH, true
	default:
		v, good := getU8(s, 16)
		if !good {
			return false
		}
		p, ok = v, true
	}
	if !ok {
		r.errf("Illegal \"eth_type\" for ip proto\n")
		return false
	}
	m.ops.put(maxMsg, xtcpnl.TcaFlowerKeyIPProto, []byte{p})
	st.ipProto = p
	return true
}

// flowerAddrTypes is an address key's four attributes.
type flowerAddrTypes struct {
	a4, m4, a6, m6 uint16
}

// flowerParseIPAddr is flower_parse_ip_addr: the family from eth_type (IP,
// IPv6, 0 for any, else a bare -1, W332), then __flower_parse_ip_addr.
func (r *runner) flowerParseIPAddr(m *fmod, s string, ethType uint16, t flowerAddrTypes) (bool, error) {
	var family uint8
	switch ethType {
	case unix.ETH_P_IP:
		family = unix.AF_INET
	case unix.ETH_P_IPV6:
		family = unix.AF_INET6
	case 0:
		family = unix.AF_UNSPEC
	default:
		return false, nil
	}
	return true, r.flowerIPAddrFamily(m, s, family, t)
}

// flowerIPAddrFamily is __flower_parse_ip_addr: get_prefix, whose failure
// is its message and exit(1), so the Illegal after it can't print (W403);
// the family test after it is dead (W404). The address is bytelen bytes,
// 0 for any and all (W368), and the mask bitlen's ones over as many.
func (r *runner) flowerIPAddrFamily(m *fmod, s string, family uint8, t flowerAddrTypes) error {
	p, ok := getPrefix1(s, family)
	if !ok {
		r.errf("Error: %s prefix is expected rather than \"%s\".\n", familyNameVerbose(family), s)
		return exitCode(1)
	}
	n := p.byteLen()
	at, mt := t.a6, t.m6
	if p.family == unix.AF_INET {
		at, mt = t.a4, t.m4
	}
	m.ops.put(maxMsg, at, append([]byte(nil), p.data[:n]...))
	mask := make([]byte, n)
	bitsLeft := p.bitlen
	for i := 0; i < n/4; i++ {
		w := uint32(0xffffffff)
		switch {
		case bitsLeft == 0:
			w = 0
		case bitsLeft >= 32:
			bitsLeft -= 32
		default:
			w <<= 32 - bitsLeft
			bitsLeft = 0
		}
		binary.BigEndian.PutUint32(mask[4*i:], w)
	}
	m.ops.put(maxMsg, mt, mask)
	return nil
}

// flowerEthTypeArp is flower_eth_type_arp.
func flowerEthTypeArp(t uint16) bool { return t == ethPARP || t == ethPRARP }

// flowerArpIP is arp_tip and arp_sip: under ARP or RARP (else a bare
// Illegal), an AF_INET prefix.
func (r *runner) flowerArpIP(m *fmod, st *flowerState, args []string, name string, at, mt uint16) ([]string, bool, error) {
	return r.flowerVal(args, name, func(v []string) (bool, error) {
		if !flowerEthTypeArp(st.ethType) {
			return false, nil
		}
		return true, r.flowerIPAddrFamily(m, v[0], unix.AF_INET, flowerAddrTypes{at, mt, 0, 0})
	})
}

// flowerU8 is flower_parse_u8: VALUE[/MASK], base 10, the mask 0xff
// without one; arp is arp_op's names (request, reply, by strcmp) and its
// test (0, 1 or 2, W369). The '/' is put back.
func flowerU8(ops *fops, s string, t, mt uint16, arp bool) bool {
	v, msk, slash := strings.Cut(s, "/")
	var val uint8
	var ok bool
	switch {
	case arp && v == "request":
		val, ok = arpopRequest, true
	case arp && v == "reply":
		val, ok = arpopReply, true
	default:
		val, ok = getU8(v, 10)
	}
	if !ok || (arp && val > arpopReply) {
		return false
	}
	mask := uint8(0xff)
	if slash {
		if mask, ok = getU8(msk, 10); !ok {
			return false
		}
	}
	ops.put(maxMsg, t, []byte{val})
	ops.put(maxMsg, mt, []byte{mask})
	return true
}

// flowerICMP is flower_parse_icmp: the attributes by eth_type and
// ip_proto (IP with icmp, IPv6 with icmpv6, else a bare Illegal, W331),
// then flower_parse_u8 base 10, the mask too (W369).
func flowerICMP(ops *fops, s string, st *flowerState, code bool) bool {
	var t, mt uint16
	switch {
	case st.ethType == unix.ETH_P_IP && st.ipProto == ipprotoICMP:
		t, mt = xtcpnl.TcaFlowerKeyICMPv4Type, xtcpnl.TcaFlowerKeyICMPv4TypeMsk
		if code {
			t, mt = xtcpnl.TcaFlowerKeyICMPv4Code, xtcpnl.TcaFlowerKeyICMPv4CodeMsk
		}
	case st.ethType == unix.ETH_P_IPV6 && st.ipProto == ipprotoICMPv6:
		t, mt = xtcpnl.TcaFlowerKeyICMPv6Type, xtcpnl.TcaFlowerKeyICMPv6TypeMsk
		if code {
			t, mt = xtcpnl.TcaFlowerKeyICMPv6Code, xtcpnl.TcaFlowerKeyICMPv6CodeMsk
		}
	default:
		return false
	}
	return flowerU8(ops, s, t, mt, false)
}

// flowerSpi is flower_parse_spi: ip_proto UDP, ESP or AH (the kernel
// takes only ESP and AH, W366), get_be32 base 16, the mask all ones.
func (r *runner) flowerSpi(m *fmod, s string, ipProto uint8) bool {
	if ipProto != ipprotoUDP && ipProto != ipprotoESP && ipProto != ipprotoAH {
		r.errf("Can't set \"spi\" if ip_proto isn't ESP/UDP/AH\n")
		return false
	}
	if !putBe32(&m.ops, s, 16, xtcpnl.TcaFlowerKeySpi) {
		r.errf("Illegal \"spi index\"\n")
		return false
	}
	m.ops.u32(maxMsg, xtcpnl.TcaFlowerKeySpiMask, 0xffffffff)
	return true
}

// flowerPortTypesFor is flower_port_attr_type, flower_port_attr_mask_type and
// flower_port_range_attr_type for tcp, udp and sctp.
func flowerPortTypesFor(ipProto uint8, src bool) (key, mask, lo, hi uint16, ok bool) {
	switch ipProto {
	case ipprotoTCP:
		key, mask = xtcpnl.TcaFlowerKeyTCPDst, xtcpnl.TcaFlowerKeyTCPDstMask
		if src {
			key, mask = xtcpnl.TcaFlowerKeyTCPSrc, xtcpnl.TcaFlowerKeyTCPSrcMask
		}
	case ipprotoUDP:
		key, mask = xtcpnl.TcaFlowerKeyUDPDst, xtcpnl.TcaFlowerKeyUDPDstMask
		if src {
			key, mask = xtcpnl.TcaFlowerKeyUDPSrc, xtcpnl.TcaFlowerKeyUDPSrcMask
		}
	case ipprotoSCTP:
		key, mask = xtcpnl.TcaFlowerKeySCTPDst, xtcpnl.TcaFlowerKeySCTPDstMask
		if src {
			key, mask = xtcpnl.TcaFlowerKeySCTPSrc, xtcpnl.TcaFlowerKeySCTPSrcMask
		}
	default:
		return 0, 0, 0, 0, false
	}
	lo, hi = xtcpnl.TcaFlowerKeyPortDstMin, xtcpnl.TcaFlowerKeyPortDstMax
	if src {
		lo, hi = xtcpnl.TcaFlowerKeyPortSrcMin, xtcpnl.TcaFlowerKeyPortSrcMax
	}
	return key, mask, lo, hi, true
}

// flowerPort is flower_parse_port. parse_range writes a NUL at the first
// '-', which stays (W406), and reads each side get_be16 base 10; when it
// fails, a '/' before that NUL makes it a masked port, flower_parse_u16
// base 0 with its own NUL at the '/' (W359), and the '-' and what follows
// are dropped (W360). A range needs max > min, tested before ip_proto
// (W330).
func (r *runner) flowerPort(m *fmod, args []string, ipProto uint8, src bool) bool {
	w := args[0]
	lo, hi, isRange := strings.Cut(w, "-")
	if isRange {
		r.mem.nul(args, len(lo))
	}
	minV, ok := getU16(lo, 10)
	var maxV uint16
	if ok && isRange {
		maxV, ok = getU16(hi, 10)
	}
	slash := false
	if !ok {
		if !strings.Contains(lo, "/") {
			return false
		}
		slash, isRange = true, false
	}
	key, maskT, loT, hiT, known := flowerPortTypesFor(ipProto, src)
	if isRange {
		if maxV <= minV {
			r.errf("max value should be greater than min value\n")
			return false
		}
		if !known {
			return false
		}
		m.ops.put(maxMsg, loT, binary.BigEndian.AppendUint16(nil, minV))
		m.ops.put(maxMsg, hiT, binary.BigEndian.AppendUint16(nil, maxV))
		return true
	}
	if !known {
		return false
	}
	if !slash {
		m.ops.put(maxMsg, key, binary.BigEndian.AppendUint16(nil, minV))
		return true
	}
	// flower_parse_u16 runs on the word cut at the '-': its NUL at the
	// '/' goes into argv here, before it parses, as tc's does.
	r.mem.nul(args, strings.IndexByte(lo, '/'))
	return r.flowerU16(&m.ops, []string{lo}, key, maskT, true)
}

// flowerTCPFlags is flower_parse_tcp_flags: hex, within 0xfff, the mask
// 0xfff without one, both htons'd. The '/' is put back.
func flowerTCPFlags(ops *fops, s string) bool {
	v, msk, slash := strings.Cut(s, "/")
	f, ok := getU16(v, 16)
	if !ok || f&^0xfff != 0 {
		return false
	}
	ops.put(maxMsg, xtcpnl.TcaFlowerKeyTCPFlags, binary.BigEndian.AppendUint16(nil, f))
	f = 0xfff
	if slash {
		if f, ok = getU16(msk, 16); !ok || f&^0xfff != 0 {
			return false
		}
	}
	ops.put(maxMsg, xtcpnl.TcaFlowerKeyTCPFlagsMask, binary.BigEndian.AppendUint16(nil, f))
	return true
}

// flowerTosTTL is flower_parse_ip_tos_ttl: base 10, else base 16 (W358),
// the mask base 16, 0xff without one. The '/' is put back.
func flowerTosTTL(ops *fops, s string, t, mt uint16) bool {
	v, msk, slash := strings.Cut(s, "/")
	if !putTosTTL(ops, v, t) {
		return false
	}
	mask := uint8(0xff)
	if slash {
		var ok bool
		if mask, ok = getU8(msk, 16); !ok {
			return false
		}
	}
	ops.put(maxMsg, mt, []byte{mask})
	return true
}
