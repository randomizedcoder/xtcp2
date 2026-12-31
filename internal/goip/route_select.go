package goip

import (
	"fmt"
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip/model"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"golang.org/x/sys/unix"
)

// This file is the selector loop `ip route show`, `flush` and `save` share
// (iproute_list_flush_or_save, ip/iproute.c, iproute2 7.3.0) and the arms of
// filter_nlmsg that need only the route. The kernel is asked for the table,
// the protocol, `dev` and `cached`; the rest is applied to the replies.

// routeVrfTable is ipvrf_get_table for the `vrf` selector.
func routeVrfTable(c *runCtx, svc *service.Service) vrfTabler {
	return func(name string) (uint32, error) { return svc.VRFTable(c.family, name) }
}

// routeSelectArm is one keyword arm that takes a value.
type routeSelectArm struct {
	name   string
	abbrev bool // matches(), where the others are strcmp
	set    func(p *routeSelectParse, v string) error
}

// routeSelectArms is the chain in its order, which decides the abbreviations:
// `t` is table, `v` vrf, `c` cached, `d` dsfield, `p` protocol, `s` scope, `m`
// metric and `r` realms.
var routeSelectArms = []routeSelectArm{
	{ruleTableKeyCst, true, (*routeSelectParse).table},
	{vrfKeywordCst, true, (*routeSelectParse).vrf},
	{"cached", true, nil},
	{"cloned", true, nil},
	{tosKeywordCst, false, (*routeSelectParse).tos},
	{dsfieldKeywordCst, true, (*routeSelectParse).tos},
	{protoKeywordCst, true, (*routeSelectParse).protocol},
	{addrScopeKeywordCst, true, (*routeSelectParse).scope},
	{linkTypeKeywordCst, true, (*routeSelectParse).typ},
	{devKeywordCst, false, (*routeSelectParse).dev},
	{oifKeywordCst, false, (*routeSelectParse).dev},
	{iifKeywordCst, false, (*routeSelectParse).iif},
	{"mark", false, (*routeSelectParse).mark},
	{routeMetricKeywordCst, true, (*routeSelectParse).metric},
	{routePriorityKeywordCst, true, (*routeSelectParse).metric},
	{routePreferenceKeywordCst, false, (*routeSelectParse).metric},
	{"via", false, (*routeSelectParse).via},
	{"src", false, (*routeSelectParse).src},
	{"realms", true, (*routeSelectParse).realms},
	{fromKeywordCst, true, (*routeSelectParse).from},
}

// routeSelectParse is the loop's state: the selectors so far and argv, whose
// index an arm moves when it reads more than one value.
type routeSelectParse struct {
	sel      routeSelectors
	args     []string
	i        int
	family   uint8
	vrfTable vrfTabler
}

// parseRouteShowArgs walks the selectors after the verb. Every one is
// last-wins, and `dev` and `oif` are one. A device name is resolved after the
// loop, but `vrf` inside it, so its request goes out before a later argument
// error.
func parseRouteShowArgs(args []string, family uint8, vrfTable vrfTabler) (routeSelectors, error) {
	p := routeSelectParse{sel: routeSelectors{Table: routeTableMainCst}, args: args, family: family, vrfTable: vrfTable}
	for ; p.i < len(args); p.i++ {
		if err := p.arm(); err != nil {
			return routeSelectors{}, err
		}
	}
	return p.sel, nil
}

// arm reads one selector.
func (p *routeSelectParse) arm() error {
	a := p.args[p.i]
	for _, k := range routeSelectArms {
		if a != k.name && (!k.abbrev || !matchesPrefix(a, k.name)) {
			continue
		}
		if k.set == nil {
			p.sel.Cloned = true
			return nil
		}
		if err := p.next(); err != nil {
			return err
		}
		return k.set(p, p.args[p.i])
	}
	// The else arm: the destination, after an optional `to`.
	if matchesPrefix(a, routeToKeywordCst) {
		if err := p.next(); err != nil {
			return err
		}
	}
	return p.prefix(&p.sel.Root, &p.sel.Match)
}

// next is NEXT_ARG.
func (p *routeSelectParse) next() (err error) {
	p.i, err = nextArg(p.args, p.i)
	return err
}

// prefix is `root PREFIX`, `match PREFIX` or `[exact] PREFIX`, which sets
// both, at the current word.
func (p *routeSelectParse) prefix(root, match *dstPrefix) error {
	setRoot, setMatch, word := true, true, true
	switch a := p.args[p.i]; {
	case matchesPrefix(a, "root"):
		setMatch = false
	case matchesPrefix(a, "match"):
		setRoot = false
	case !matchesPrefix(a, "exact"):
		word = false
	}
	if word {
		if err := p.next(); err != nil {
			return err
		}
	}
	d, err := routeShowDstPrefix(p.args[p.i], p.family)
	if err != nil {
		return err
	}
	if setRoot {
		*root = d
	}
	if setMatch {
		*match = d
	}
	return nil
}

func (p *routeSelectParse) from(string) error { return p.prefix(&p.sel.SrcRoot, &p.sel.SrcMatch) }

// table is rtnl_rttable_a2n, then `all`, `cache` and `help`. `cache` leaves
// the table alone. The names are the built-in ones: a host's rt_tables is not
// read.
func (p *routeSelectParse) table(v string) error {
	id, ok := rtnlNameA2N(routeTableNames, v, math.MaxUint32)
	switch {
	case ok:
		p.sel.Table = id
	case v == addrNameAllCst:
		p.sel.Table = unix.RT_TABLE_UNSPEC
	case v == "cache":
		p.sel.Cloned = true
	case v == addrHelpKeywordCst:
		return routeSelectHelp()
	default:
		return invargErr("table id value is invalid\n", v)
	}
	return nil
}

func (p *routeSelectParse) vrf(v string) error {
	id, err := p.vrfTable(v)
	if err != nil {
		return err
	}
	if id == 0 {
		return invargErr("Invalid VRF\n", v)
	}
	p.sel.Table = id
	p.sel.TypeMask = ^uint64(1<<unix.RTN_LOCAL | 1<<unix.RTN_BROADCAST)
	return nil
}

func (p *routeSelectParse) tos(v string) error {
	t, ok := rtnlDsfieldA2N(v)
	if !ok {
		return invargErr("TOS value is invalid\n", v)
	}
	p.sel.Tos, p.sel.TosMask = t, true
	return nil
}

// protocol is rtnl_rtprot_a2n, then `all`, which clears an earlier one. The
// names are the ones `ip route add proto` takes.
func (p *routeSelectParse) protocol(v string) error {
	proto, ok := rtnlNameA2N8(routeProtoNames, v)
	if !ok && v != addrNameAllCst {
		return invargErr("invalid \"protocol\"\n", v)
	}
	p.sel.Protocol, p.sel.ProtoMask = proto, ok
	return nil
}

func (p *routeSelectParse) scope(v string) error {
	s, ok := rtnlNameA2N8(routeScopeNames, v)
	if !ok && v != addrNameAllCst {
		return invargErr("invalid \"scope\"\n", v)
	}
	p.sel.Scope, p.sel.ScopeMask = s, ok
	return nil
}

// typ is `filter.typemask = (1<<type)`, an int shift, which x86 and arm64
// both do modulo 32: `type 33` is unicast (RSH2 in
// docs/netlink/upstream/iproute2-route-show.md).
func (p *routeSelectParse) typ(v string) error {
	t, ok := rtnlRtntypeA2N(v)
	if !ok {
		return invargErr("node type value is invalid\n", v)
	}
	p.sel.TypeMask = uint64(1) << (t % 32)
	return nil
}

func (p *routeSelectParse) dev(v string) error {
	p.sel.Dev, p.sel.DevSet = v, true
	return nil
}

func (p *routeSelectParse) iif(v string) error {
	p.sel.Iif, p.sel.IifSet = v, true
	return nil
}

func (p *routeSelectParse) mark(v string) error {
	m, ok := getU32(v, 0)
	if !ok {
		return invargErr("invalid mark value", v)
	}
	p.sel.Mark, p.sel.MarkMask = m, true
	return nil
}

func (p *routeSelectParse) metric(v string) error {
	m, ok := getU32(v, 0)
	if !ok {
		return invargErr("\"metric\" value is invalid\n", v)
	}
	p.sel.Metric, p.sel.MetricMask = m, true
	return nil
}

// via is an optional family word and a prefix in it, else in -4/-6's family.
func (p *routeSelectParse) via(v string) (err error) {
	family := readFamily(v)
	if family == unix.AF_UNSPEC {
		family = p.family
	} else if err = p.next(); err != nil {
		return err
	}
	p.sel.Via, err = routeShowDstPrefix(p.args[p.i], family)
	return err
}

func (p *routeSelectParse) src(v string) (err error) {
	p.sel.PrefSrc, err = routeShowDstPrefix(v, p.family)
	return err
}

// realms is get_rt_realms_or_raw and the mask: a zero side is not compared
// when the argument leaves it out, `FROM/` or `/TO` or `TO`.
func (p *routeSelectParse) realms(v string) error {
	r, ok := getRtRealmsOrRaw(v)
	if !ok {
		return invargErr("invalid realms\n", v)
	}
	mask := uint32(math.MaxUint32)
	if r&0xFFFF == 0 && v[len(v)-1] == '/' {
		mask &^= 0xFFFF
	}
	if r&0xFFFF0000 == 0 && (!strings.Contains(v, "/") || v[0] == '/') {
		mask &^= 0xFFFF0000
	}
	p.sel.Realms, p.sel.RealmsMask = r, mask
	return nil
}

// routeSelectHelp refuses `table help`, iproute.c's usage.
func routeSelectHelp() error {
	return fmt.Errorf("route show table help: %w", ErrNotImplemented)
}

// keep is filter_nlmsg after its table arm, `dev` aside.
func (sel *routeSelectors) keep(r *model.Route) bool {
	switch {
	case sel.ProtoMask && r.Protocol != sel.Protocol,
		sel.ScopeMask && r.Scope != sel.Scope,
		sel.TypeMask != 0 && sel.TypeMask&(1<<r.Type) == 0,
		sel.TosMask && r.Tos != sel.Tos,
		(r.Flow^sel.Realms)&sel.RealmsMask != 0,
		sel.IifSet && r.Iif != sel.iif,
		sel.MarkMask && r.Mark != sel.Mark,
		sel.MetricMask && r.Priority != sel.Metric:
		return false
	}
	return routeMatchesDst(r, &sel.Root, &sel.Match) &&
		routePrefixKeeps(r.Family, r.Src, r.SrcLen, &sel.SrcRoot, &sel.SrcMatch) &&
		sel.keepVia(r) &&
		(sel.PrefSrc.Family == unix.AF_UNSPEC || sel.PrefSrc.holds(r.Family, r.PrefSrc))
}

// keepVia is the rvia arm: the main next hop, RTA_VIA over RTA_GATEWAY. The
// hops of a multipath route are not looked at, so it never matches (RSH3).
func (sel *routeSelectors) keepVia(r *model.Route) bool {
	if sel.Via.Family == unix.AF_UNSPEC {
		return true
	}
	family, addr := r.Family, r.Gateway
	if r.Via != nil {
		family, addr = uint8(r.Via.Family), r.Via.Addr
	}
	return sel.Via.holds(family, addr)
}

// holds is the via and src test: the family, then the first bits. An absent
// address is all zeros.
func (p *dstPrefix) holds(family uint8, addr []byte) bool {
	var a [16]byte
	copy(a[:], addr)
	return family == p.Family && inetAddrMatch(&a, &p.Data, p.Bitlen)
}
