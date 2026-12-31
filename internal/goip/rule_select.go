package goip

import (
	"encoding/binary"
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// This file is the selector loop of `ip rule show` and `ip rule flush`
// (iprule_list_flush_or_save, ip/iprule.c, iproute2 7.3.0) and filter_nlmsg,
// which applies it. No selector reaches the wire: the kernel refuses an
// attribute on a rule dump (net/core/fib_rules.c), so both send the same 28
// bytes whatever is asked for.
//
// Three selectors do less than they say, and goip copies them (RL1 and RL2 in
// docs/netlink/upstream/iproute2-rule-show.md): `protocol` is applied by flush
// alone, and a zero fwmark, ipproto or tun_id filters nothing.

const (
	// rulePortMaxMaskCst and ruleDscpMaxMaskCst are PORT_MAX_MASK and
	// DSCP_MAX_MASK: a mask equal to them is not sent.
	rulePortMaxMaskCst = 0xFFFF
	ruleDscpMaxMaskCst = 0x3F
	// ruleLabelMaxMaskCst is LABEL_MAX_MASK, the flowlabel's 20 bits.
	ruleLabelMaxMaskCst = 0xFFFFF
	ruleNotKeywordCst   = "not"
	ruleFromKeywordCst  = "from"
	ruleTosKeywordCst   = "tos"
)

// ruleFilter is iprule_list_flush_or_save's `filter`. A mask or has* field
// says its selector was given, where iproute2 keeps one; for fwmark, ipproto,
// tun_id and the table the value itself is that test.
type ruleFilter struct {
	family uint8 // preferred_family; AF_UNSPEC tests nothing

	pref    uint32
	hasPref bool
	not     bool
	src     inetPrefix // family AF_UNSPEC for none
	dst     inetPrefix
	tos     uint8
	hasTos  bool

	fwmark, fwmask uint32

	iif, oif       string
	hasIif, hasOif bool
	l3mdev         bool

	uid    xtcpnl.FibRuleUidRange
	hasUID bool

	ipproto uint8

	sport, dport         xtcpnl.FibRulePortRange
	sportMask, dportMask uint16

	tunID uint64

	dscp, dscpMask           uint32
	flowlabel, flowlabelMask uint32

	tb uint32

	protocol    uint8
	hasProtocol bool
}

// keep is filter_nlmsg. The protocol is not in it: flushKeep has that.
func (f *ruleFilter) keep(ri *xtcpnl.RuleInfo) bool {
	switch {
	case f.family != unix.AF_UNSPEC && ri.Family != f.family,
		f.hasPref && f.pref != ri.Priority,
		f.not && ri.Flags&unix.FIB_RULE_INVERT == 0,
		!rulePrefixKeeps(&f.src, ri.Family, ri.SrcLen, ri.Src),
		!rulePrefixKeeps(&f.dst, ri.Family, ri.DstLen, ri.Dst),
		f.hasTos && f.tos != ri.Tos,
		f.fwmark != 0 && f.fwmark != ri.Fwmark,
		f.fwmask != 0 && f.fwmask != ri.Fwmask,
		f.hasIif && (!ri.HasIifName || f.iif != ri.IifName),
		f.hasOif && (!ri.HasOifName || f.oif != ri.OifName),
		f.l3mdev && ri.L3mdev == 0,
		f.hasUID && (!ri.HasUidRange || f.uid != ri.UidRange),
		f.ipproto != 0 && f.ipproto != ri.IPProto,
		f.tunID != 0 && (!ri.HasTunID || f.tunID != ri.TunID),
		f.tb != 0 && f.tb != ri.Table:
		return false
	}
	return rulePortKeeps(f.sport, f.sportMask, ri.SportRange, ri.HasSportRange, ri.SportMask, ri.HasSportMask) &&
		rulePortKeeps(f.dport, f.dportMask, ri.DportRange, ri.HasDportRange, ri.DportMask, ri.HasDportMask) &&
		f.keepDscpLabel(ri)
}

// keepDscpLabel is filter_nlmsg's dscp and flowlabel tests. A mask of 0
// filters nothing, and a rule with no dscp mask has the full one.
func (f *ruleFilter) keepDscpLabel(ri *xtcpnl.RuleInfo) bool {
	if f.dscpMask != 0 {
		mask := uint32(ruleDscpMaxMaskCst)
		if ri.HasDscpMask {
			mask = uint32(ri.DscpMask)
		}
		if !ri.HasDscp || f.dscp != uint32(ri.Dscp) || f.dscpMask != mask {
			return false
		}
	}
	return f.flowlabelMask == 0 || ri.HasFlowlabel && ri.HasFlowlabelMask &&
		f.flowlabel == ri.Flowlabel && f.flowlabelMask == ri.FlowlabelMask
}

// flushKeep is flush_rule's tests: filter_nlmsg, then the protocol, which a
// rule that carries none passes.
func (f *ruleFilter) flushKeep(ri *xtcpnl.RuleInfo) bool {
	return f.keep(ri) && (!f.hasProtocol || !ri.HasProtocol || f.protocol == ri.Protocol)
}

// rulePrefixKeeps is the src and dst test: a rule's prefix inside p.
func rulePrefixKeeps(p *inetPrefix, family, plen uint8, addr []byte) bool {
	return p.family == unix.AF_UNSPEC ||
		p.family == family && p.bitlen <= int(plen) && inetPrefixMatch(p, addr)
}

// rulePortKeeps is the sport and dport test. A mask of 0 filters nothing, and
// a rule with no mask attribute has the full one.
func rulePortKeeps(want xtcpnl.FibRulePortRange, wantMask uint16, got xtcpnl.FibRulePortRange, has bool,
	mask uint16, hasMask bool) bool {
	if wantMask == 0 {
		return true
	}
	if !hasMask {
		mask = rulePortMaxMaskCst
	}
	return has && got == want && mask == wantMask
}

// parseRuleFilter is the argument loop. preferred is preferred_family and af
// the family dumped, which a prefix is read in.
//
// The order decides the abbreviations: `p` is preference and not protocol, `t`
// is tun_id, `ta` table, `to` the destination, and `s` src. A word that is no
// keyword, `help` too, is a destination prefix.
func parseRuleFilter(args []string, preferred, af uint8) (*ruleFilter, error) {
	f := &ruleFilter{family: preferred}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case ruleNotKeywordCst:
			f.not = true
			continue
		case "l3mdev":
			f.l3mdev = true
			continue
		}
		set := f.setter(args[i])
		if set == nil {
			// The else arm: an optional `dst` or `to`, then the prefix.
			set = (*ruleFilter).setDst
			if !matchesPrefix(args[i], "dst") && !matchesPrefix(args[i], routeToKeywordCst) {
				i--
			}
		}
		var err error
		if i, err = ruleNextArg(args, i); err != nil {
			return nil, err
		}
		if err = set(f, args[i], af); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// setter is the loop's keyword arms that take a value, nil for none.
func (f *ruleFilter) setter(a string) func(f *ruleFilter, v string, af uint8) error {
	switch {
	case matchesPrefix(a, "preference"), matchesPrefix(a, "order"), matchesPrefix(a, "priority"):
		return (*ruleFilter).setPref
	case a == ruleTosKeywordCst, a == "dsfield":
		return (*ruleFilter).setTos
	case a == "fwmark":
		return (*ruleFilter).setFwmark
	case a == devKeywordCst, a == "iif":
		return (*ruleFilter).setIif
	case a == "oif":
		return (*ruleFilter).setOif
	case a == "uidrange":
		return (*ruleFilter).setUID
	case matchesPrefix(a, "tun_id"):
		return (*ruleFilter).setTunID
	case matchesPrefix(a, "lookup"), matchesPrefix(a, ruleTableKeyCst):
		return (*ruleFilter).setTable
	case matchesPrefix(a, ruleFromKeywordCst), matchesPrefix(a, "src"):
		return (*ruleFilter).setSrc
	case matchesPrefix(a, protoKeywordCst):
		return (*ruleFilter).setProtocol
	case a == fouIPProtoCst:
		return (*ruleFilter).setIPProto
	case a == xfrmSportCst:
		return func(f *ruleFilter, v string, _ uint8) error { return setRulePort(&f.sport, &f.sportMask, v) }
	case a == xfrmDportCst:
		return func(f *ruleFilter, v string, _ uint8) error { return setRulePort(&f.dport, &f.dportMask, v) }
	case a == "dscp":
		return func(f *ruleFilter, v string, _ uint8) (err error) {
			f.dscp, f.dscpMask, err = parseRuleDscp(v)
			return err
		}
	case a == gre6Flowlabel:
		return func(f *ruleFilter, v string, _ uint8) (err error) {
			f.flowlabel, f.flowlabelMask, err = parseRuleFlowlabel(v)
			return err
		}
	}
	return nil
}

func (f *ruleFilter) setPref(v string, _ uint8) error {
	p, ok := getU32(v, 0)
	if !ok {
		return ruleInvarg("preference value is invalid\n", v)
	}
	f.pref, f.hasPref = p, true
	return nil
}

func (f *ruleFilter) setTos(v string, _ uint8) error {
	t, ok := rtnlDsfieldA2N(v)
	if !ok {
		return ruleInvarg("TOS value is invalid\n", v)
	}
	f.tos, f.hasTos = t, true
	return nil
}

// setFwmark leaves an earlier mask alone when this value has none.
func (f *ruleFilter) setFwmark(v string, _ uint8) error {
	mark, mask, hasMask, err := parseRuleFwmark(v)
	if err != nil {
		return err
	}
	f.fwmark = mark
	if hasMask {
		f.fwmask = mask
	}
	return nil
}

func (f *ruleFilter) setIif(v string, _ uint8) error {
	if !checkIfname(v) {
		return ruleInvarg("\"iif\"/\"dev\" not a valid ifname", v)
	}
	f.iif, f.hasIif = v, true
	return nil
}

func (f *ruleFilter) setOif(v string, _ uint8) error {
	if !checkIfname(v) {
		return ruleInvarg("\"oif\" not a valid ifname", v)
	}
	f.oif, f.hasOif = v, true
	return nil
}

func (f *ruleFilter) setUID(v string, _ uint8) error {
	start, end, ok := scanUintPair(v)
	if !ok {
		return ruleInvarg("invalid UID range\n", v)
	}
	f.uid, f.hasUID = xtcpnl.FibRuleUidRange{Start: start, End: end}, true
	return nil
}

func (f *ruleFilter) setTunID(v string, _ uint8) error {
	id, ok := cGetUnsigned(v, 0, math.MaxUint64)
	if !ok {
		return ruleInvarg(`"tun_id" value is invalid`+"\n", v)
	}
	f.tunID = id
	return nil
}

func (f *ruleFilter) setTable(v string, _ uint8) error {
	tid, ok := rtnlNameA2N(routeTableNames, v, math.MaxUint32)
	if !ok {
		return ruleInvarg("table id value is invalid\n", v)
	}
	f.tb = tid
	return nil
}

func (f *ruleFilter) setSrc(v string, af uint8) (err error) {
	f.src, err = routeGetPrefix(v, af)
	return err
}

func (f *ruleFilter) setDst(v string, af uint8) (err error) {
	f.dst, err = routeGetPrefix(v, af)
	return err
}

// setProtocol is filter.protocol and its mask, which `all` clears.
func (f *ruleFilter) setProtocol(v string, _ uint8) error {
	p, ok := rtnlNameA2N8(routeProtoNames, v)
	if !ok && v != addrNameAllCst {
		return ruleInvarg(`invalid "protocol"`+"\n", v)
	}
	f.protocol, f.hasProtocol = p, ok
	return nil
}

func (f *ruleFilter) setIPProto(v string, _ uint8) error {
	p, ok := inetProtoA2N(v)
	if !ok {
		return ruleInvarg("Invalid \"ipproto\" value\n", v)
	}
	f.ipproto = p
	return nil
}

func setRulePort(r *xtcpnl.FibRulePortRange, mask *uint16, v string) (err error) {
	r.Start, r.End, *mask, err = parsePortRange(v)
	return err
}

// inetProtoA2N is inet_proto_a2n: get_u8 base 10, then getprotobyname.
func inetProtoA2N(v string) (uint8, bool) {
	if p, ok := getU8(v, 10); ok {
		return p, true
	}
	return protoByName(v)
}

// parseRuleFwmark is a mark and, after a slash, a mask, each get_u32 base 0.
func parseRuleFwmark(arg string) (mark, mask uint32, hasMask bool, err error) {
	val, m, hasMask := strings.Cut(arg, "/")
	mark, ok := getU32(val, 0)
	if !ok {
		return 0, 0, false, ruleInvarg("fwmark value is invalid\n", val)
	}
	if hasMask {
		if mask, ok = getU32(m, 0); !ok {
			return 0, 0, false, ruleInvarg("fwmask value is invalid\n", m)
		}
	}
	return mark, mask, hasMask, nil
}

// parseRuleDscp is iprule_dscp_parse.
func parseRuleDscp(arg string) (dscp, mask uint32, err error) {
	val, m, slash := strings.Cut(arg, "/")
	dscp, ok := rtnlDscpA2N(val)
	if !ok {
		return 0, 0, ruleInvarg("invalid dscp", val)
	}
	mask = ruleDscpMaxMaskCst
	if slash {
		if mask, ok = getU32(m, 0); !ok {
			return 0, 0, ruleInvarg("invalid dscp mask", m)
		}
	}
	return dscp, mask, nil
}

// parseRuleFlowlabel is iprule_flowlabel_parse.
func parseRuleFlowlabel(arg string) (label, mask uint32, err error) {
	val, m, slash := strings.Cut(arg, "/")
	label, ok := getU32(val, 0)
	if !ok {
		return 0, 0, ruleInvarg("invalid flowlabel", val)
	}
	mask = ruleLabelMaxMaskCst
	if slash {
		if mask, ok = getU32(m, 0); !ok {
			return 0, 0, ruleInvarg("invalid flowlabel mask", m)
		}
	}
	return label, mask, nil
}

// parsePortRange is iprule_port_parse's three forms. A range takes no mask.
func parsePortRange(arg string) (start, end, mask uint16, err error) {
	mask = rulePortMaxMaskCst
	if lo, hi, ok := strings.Cut(arg, "-"); ok {
		var good bool
		if start, good = getU16(lo, 0); !good {
			return 0, 0, 0, ruleInvarg("invalid port range start", lo)
		}
		if end, good = getU16(hi, 0); !good {
			return 0, 0, 0, ruleInvarg("invalid port range end", hi)
		}
		return start, end, mask, nil
	}
	port, m, slash := strings.Cut(arg, "/")
	if slash {
		var good bool
		if mask, good = getU16(m, 0); !good {
			return 0, 0, 0, ruleInvarg("invalid mask", m)
		}
	}
	start, good := getU16(port, 0)
	if !good {
		return 0, 0, 0, ruleInvarg("invalid port", port)
	}
	return start, start, mask, nil
}

// rtnlDscpA2N is rtnl_dscp_a2n: get_u32 base 0, or a DS field name or hex
// value shifted down to its DSCP.
func rtnlDscpA2N(arg string) (uint32, bool) {
	if v, ok := getU32(arg, 0); ok {
		return v, true
	}
	ds, ok := rtnlDsfieldA2N(arg)
	return uint32(ds) >> 2, ok
}

// scanUintPair is sscanf(arg, "%u-%u", ...) == 2: each %u is strtoul base
// 10 after any leading space, a negative value wrapped to 32 bits, and
// anything after the second number is ignored.
func scanUintPair(arg string) (a, b uint32, ok bool) {
	r := cStrtoul(arg, 10)
	if r.end == 0 || r.end >= len(arg) || arg[r.end] != '-' {
		return 0, 0, false
	}
	r2 := cStrtoul(arg[r.end+1:], 10)
	if r2.end == 0 {
		return 0, 0, false
	}
	return lowU32(r.val), lowU32(r2.val), true
}

// lowU32 is a 64-bit strtoul result stored into an unsigned int: its low 32
// bits.
func lowU32(v uint64) uint32 {
	return binary.LittleEndian.Uint32(binary.LittleEndian.AppendUint64(nil, v))
}
