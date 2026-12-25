package goip

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/randomizedcoder/xtcp2/internal/goip/model"
	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// routeGetVerbCst is do_iproute's `get`, matched with matches() after the
// list verbs (ip/iproute.c:2447), so `g` is get.
const routeGetVerbCst = "get"

// ErrRouteGetUsage is a refusal iproute_get ends with exit(-1), 255: invarg
// and, in NEXT_ARG, incomplete_command. A bad prefix is not one: get_prefix
// and get_addr exit 1 themselves, and nodev and "need at least a destination
// address" return -1, which do_cmd turns into 1.
var ErrRouteGetUsage = errors.New("route get")

// routeGetInvarg is invarg, which exits -1.
func routeGetInvarg(msg, arg string) error {
	return fmt.Errorf("%w: %w", ErrRouteGetUsage, invargErr(msg, arg))
}

// routeGetVRFChecker is name_is_vrf (ip/iplink_vrf.c:170-222): whether name
// is a VRF device, asked of the kernel while the walk is under way.
type routeGetVRFChecker func(name string) (bool, error)

// routeGetState is iproute_get's locals (ip/iproute.c:2043-2065): the request
// it fills as it walks argv, and what it resolves after the walk.
type routeGetState struct {
	g            xtcpnl.RouteGet
	idev, odev   string
	idevSet      bool
	odevSet      bool
	mark         uint32
	fibMatch     bool
	addressFound bool
	connected    bool
	fromOK       bool // `from` was given, which turns connected off
}

// routeGetArm is one arm of iproute_get's keyword chain.
type routeGetArm int

const (
	routeGetArmAddress routeGetArm = iota
	routeGetArmConnected
	routeGetArmFrom
	routeGetArmIif
	routeGetArmMark
	routeGetArmOif
	routeGetArmNotify
	routeGetArmUID
	routeGetArmFibmatch
	routeGetArmAs
	routeGetArmTos
	routeGetArmVrf
	routeGetArmSport
	routeGetArmDport
	routeGetArmIPProto
	routeGetArmFlowlabel
)

// routeGetKeyword is one test in the chain: an exact strcmp or a matches()
// prefix test.
type routeGetKeyword struct {
	keyword string
	prefix  bool
	arm     routeGetArm
}

// routeGetKeywords is iproute_get's else-if chain (ip/iproute.c:2068-2189), in
// its order, which decides what an abbreviation means: `d` is dsfield and not
// dport, `i` is iif and not ipproto, `f` is from and not fibmatch.
var routeGetKeywords = []routeGetKeyword{
	{keyword: tosKeywordCst, arm: routeGetArmTos},
	{keyword: dsfieldKeywordCst, prefix: true, arm: routeGetArmTos},
	{keyword: fromKeywordCst, prefix: true, arm: routeGetArmFrom},
	{keyword: iifKeywordCst, prefix: true, arm: routeGetArmIif},
	{keyword: "mark", prefix: true, arm: routeGetArmMark},
	{keyword: oifKeywordCst, prefix: true, arm: routeGetArmOif},
	{keyword: devKeywordCst, arm: routeGetArmOif},
	{keyword: "notify", prefix: true, arm: routeGetArmNotify},
	{keyword: "connected", prefix: true, arm: routeGetArmConnected},
	{keyword: vrfKeywordCst, prefix: true, arm: routeGetArmVrf},
	{keyword: "uid", prefix: true, arm: routeGetArmUID},
	{keyword: "fibmatch", prefix: true, arm: routeGetArmFibmatch},
	{keyword: routeAsKeywordCst, arm: routeGetArmAs},
	{keyword: xfrmSportCst, prefix: true, arm: routeGetArmSport},
	{keyword: xfrmDportCst, prefix: true, arm: routeGetArmDport},
	{keyword: fouIPProtoCst, prefix: true, arm: routeGetArmIPProto},
	{keyword: gre6Flowlabel, arm: routeGetArmFlowlabel},
}

// lookupRouteGetKeyword is the chain's first match, or nil for the final else,
// the destination.
func lookupRouteGetKeyword(arg string) *routeGetKeyword {
	for i := range routeGetKeywords {
		kw := &routeGetKeywords[i]
		if (kw.prefix && matchesPrefix(arg, kw.keyword)) || arg == kw.keyword {
			return kw
		}
	}
	return nil
}

// parseRouteGetArgs is iproute_get's argument loop and the defaults after it,
// up to the name lookups (ip/iproute.c:2067-2195). family is preferred_family.
//
// Warnings go to warn, as iproute_get's fprintf(stderr) does: a destination
// prefix that is not a host route is sent as one anyway. isVRF is asked
// during the walk, as ip asks it, so a `vrf` before a refused word has
// already sent its RTM_GETLINK.
func parseRouteGetArgs(family uint8, args []string, warn func(string), isVRF routeGetVRFChecker) (routeGetState, error) {
	st := routeGetState{g: xtcpnl.RouteGet{Family: family}}
	for i := 0; i < len(args); i++ {
		var err error
		if kw := lookupRouteGetKeyword(args[i]); kw != nil {
			i, err = st.keyword(kw, args, i, isVRF)
		} else {
			i, err = st.destination(args, i, warn)
		}
		if err != nil {
			return routeGetState{}, err
		}
	}
	if !st.addressFound {
		return routeGetState{}, fmt.Errorf("%w: need at least a destination address", ErrInvalidArgument)
	}
	return st, nil
}

func (st *routeGetState) keyword(kw *routeGetKeyword, args []string, i int, isVRF routeGetVRFChecker) (int, error) {
	switch kw.arm {
	case routeGetArmConnected:
		st.connected = true
		return i, nil
	case routeGetArmNotify:
		st.g.RtmFlags |= unix.RTM_F_NOTIFY
		return i, nil
	case routeGetArmFibmatch:
		st.fibMatch = true
		return i, nil
	case routeGetArmAs:
		// iproute_modify's as, into the get (ip/iproute.c:2121-2131).
		a, i, err := asAddr(args, i, st.g.Family)
		if err != nil {
			return i, err
		}
		st.adoptFamily(a.family)
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrBytes(uint16(unix.RTA_NEWDST), a.data))
		return i, nil
	default:
		// The arms below take a value.
	}
	i, err := nextArg(args, i)
	if err != nil {
		return i, fmt.Errorf("%w: %w", ErrRouteGetUsage, err)
	}
	v := args[i]
	switch kw.arm {
	case routeGetArmFrom:
		st.fromOK = true
		return i, st.from(v)
	case routeGetArmIif:
		st.idev, st.idevSet = v, true
	case routeGetArmOif:
		st.odev, st.odevSet = v, true
	case routeGetArmVrf:
		return i, st.vrf(v, isVRF)
	case routeGetArmMark:
		m, ok := getU32(v, 0)
		if !ok {
			return i, routeGetInvarg("invalid mark value", v)
		}
		st.mark = m
	case routeGetArmUID:
		u, ok := getU32(v, 0)
		if !ok {
			return i, routeGetInvarg("invalid UID\n", v)
		}
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrU32(uint16(unix.RTA_UID), u))
	default:
		return i, st.flowKey(kw.arm, v)
	}
	return i, nil
}

// vrf is the vrf arm (ip/iproute.c:2104-2108): name_is_vrf, then the name as
// odev, so whichever of vrf, oif and dev comes last is the one sent. A name
// that cannot go in IFLA_IFNAME is not a VRF, as the kernel's refusal of it
// is to name_is_vrf; goip refuses it without sending, as the vrf object does.
func (st *routeGetState) vrf(v string, isVRF routeGetVRFChecker) error {
	ok, err := isVRF(v)
	if err != nil && !errors.Is(err, xtcpnl.ErrBadIfName) {
		return err
	}
	if !ok {
		return routeGetInvarg("Invalid VRF\n", v)
	}
	st.odev, st.odevSet = v, true
	return nil
}

// flowKey is the arms that write the header's tos or one flow attribute, in
// argv order (ip/iproute.c:2068-2074, 2129-2158): tos and dsfield through
// rtnl_dsfield_a2n, the ports through get_be16 and the flow label through
// get_be32, each in network order, and ipproto through inet_proto_a2n.
func (st *routeGetState) flowKey(arm routeGetArm, v string) error {
	switch arm {
	case routeGetArmTos:
		t, ok := rtnlDsfieldA2N(v)
		if !ok {
			return routeGetInvarg("TOS value is invalid\n", v)
		}
		st.g.Tos = t
	case routeGetArmSport, routeGetArmDport:
		msg, typ := "invalid sport\n", uint16(unix.RTA_SPORT)
		if arm == routeGetArmDport {
			msg, typ = "invalid dport\n", uint16(unix.RTA_DPORT)
		}
		p, ok := getU16(v, 0)
		if !ok {
			return routeGetInvarg(msg, v)
		}
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrBytes(typ, binary.BigEndian.AppendUint16(nil, p)))
	case routeGetArmIPProto:
		p, ok := getU8(v, 10)
		if !ok {
			if p, ok = protoByName(v); !ok {
				return routeGetInvarg("Invalid \"ipproto\" value\n", v)
			}
		}
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrBytes(uint16(unix.RTA_IP_PROTO), []byte{p}))
	case routeGetArmFlowlabel:
		l, ok := getU32(v, 0)
		if !ok {
			return routeGetInvarg("invalid flowlabel", v)
		}
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrBytes(xtcpnl.RtaFlowlabel, binary.BigEndian.AppendUint32(nil, l)))
	default:
		// Every other arm is handled by keyword.
	}
	return nil
}

// from is the `from` arm (ip/iproute.c:2076-2088): a prefix in the request's
// family so far, which also sets that family if it was unset.
func (st *routeGetState) from(v string) error {
	if matchesPrefix(v, routeHelpKeywordCst) {
		return routeHelpErr()
	}
	p, err := routeGetPrefix(v, st.g.Family)
	if err != nil {
		return err
	}
	st.adoptFamily(p.family)
	if len(p.data) > 0 {
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrBytes(uint16(unix.RTA_SRC), p.data))
	}
	st.g.SrcLen = bitlenU8(p.bitlen)
	return nil
}

// destination is the final else (ip/iproute.c:2161-2188): an optional `to`,
// then the prefix, whose length is forced to the host length with a warning.
func (st *routeGetState) destination(args []string, i int, warn func(string)) (int, error) {
	if args[i] == routeToKeywordCst {
		var err error
		if i, err = nextArg(args, i); err != nil {
			return i, err
		}
	}
	v := args[i]
	if matchesPrefix(v, routeHelpKeywordCst) {
		return i, routeHelpErr()
	}
	p, err := routeGetPrefix(v, st.g.Family)
	if err != nil {
		return i, err
	}
	st.adoptFamily(p.family)
	if len(p.data) > 0 {
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrBytes(uint16(unix.RTA_DST), p.data))
	}
	host := afBitLen(st.g.Family)
	switch {
	case st.g.Family == unix.AF_INET && p.bitlen != host,
		st.g.Family == unix.AF_INET6 && p.bitlen != host:
		warn(fmt.Sprintf("Warning: /%d as prefix is invalid, only /%d (or none) is supported.\n", p.bitlen, host))
		st.g.DstLen = bitlenU8(host)
	default:
		st.g.DstLen = bitlenU8(p.bitlen)
	}
	st.addressFound = true
	return i, nil
}

func (st *routeGetState) adoptFamily(f uint8) {
	if st.g.Family == unix.AF_UNSPEC {
		st.g.Family = f
	}
}

// finish is iproute_get after its loop (ip/iproute.c:2197-2224): the device
// lookups, iif first, then RTA_MARK, then the family default and the flags
// that depend on it.
func (st *routeGetState) finish(resolve linkResolver) error {
	if st.idevSet {
		idx, err := resolve(st.idev)
		if err != nil {
			return err
		}
		if idx == 0 {
			return noSuchDevice(nodevErr(st.idev))
		}
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrU32(uint16(unix.RTA_IIF), uint32(idx)))
	}
	if st.odevSet {
		idx, err := resolve(st.odev)
		if err != nil {
			return err
		}
		if idx == 0 {
			return noSuchDevice(nodevErr(st.odev))
		}
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrU32(uint16(unix.RTA_OIF), uint32(idx)))
	}
	if st.mark != 0 {
		st.g.Attrs = append(st.g.Attrs, xtcpnl.RouteAttrU32(uint16(unix.RTA_MARK), st.mark))
	}
	if st.g.Family == unix.AF_UNSPEC {
		st.g.Family = unix.AF_INET
	}
	// Only IPv4 supports RTM_F_LOOKUP_TABLE (ip/iproute.c:2219-2221).
	if st.g.Family == unix.AF_INET {
		st.g.RtmFlags |= unix.RTM_F_LOOKUP_TABLE
	}
	if st.fibMatch {
		st.g.RtmFlags |= unix.RTM_F_FIB_MATCH
	}
	return nil
}

// routeGet is `ip route get` (iproute_get, ip/iproute.c:2043-2294): one
// RTM_GETROUTE single get, and print_route over its one reply.
//
// The traffic is the request's and the names': a `from … iif d1` get first
// resolves d1 by name, and the reply's devices are named afterwards with one
// RTM_GETLINK by index each, d1 already cached by its lookup
// (link-write/rtnl/route_get_from_iif). An error reply, `Network is
// unreachable`, is a failed talk and exit 2, with nothing on stdout.
//
// print_route's filter_nlmsg runs over the reply with iproute_get's reset
// filter (filter.cloned = 2, so the cloned test never drops), which leaves
// one test that can: a reply in a family other than a set preferred_family is
// silently not printed (ip/iproute.c:188-189).
func routeGet(c *runCtx, args []string) error {
	svc := service.New(c.src, c.nextSeq)
	st, err := parseRouteGetArgs(c.family, args, func(s string) {
		fmt.Fprint(c.errOut, s)
	}, func(name string) (bool, error) {
		return svc.IsVRF(c.family, name)
	})
	if err != nil {
		return err
	}
	resolve := newLinkNameResolverRemember(svc, func(l xtcpnl.LinkInfo) {
		c.lltab.Fill([]xtcpnl.LinkInfo{l})
	})
	if err := st.finish(resolve); err != nil {
		return err
	}

	r, err := svc.RouteGet(st.g)
	if err != nil {
		return err
	}
	realms := new(render.Realms)
	if !st.connected || st.fromOK {
		return routeGetPrint(c, svc, r, realms, c.json)
	}
	if err = routeGetPrint(c, svc, r, realms, c.json); err != nil {
		return err
	}
	if r.PrefSrc == nil && r.Src == nil {
		return fmt.Errorf("%w: Failed to connect the route", ErrInvalidArgument)
	}
	// ip edits the reply it is about to free and sends the first request
	// again, so the second line repeats the first (L1 in
	// docs/netlink/upstream/iproute2-route-get.md). The JSON array is closed by
	// then, so under -j the second is text.
	if r, err = svc.RouteGet(st.g); err != nil {
		return err
	}
	return routeGetPrint(c, svc, r, realms, false)
}

// routeGetPrint is print_route over one reply. A reply in a family other than a
// set preferred_family prints nothing, which leaves the JSON array empty.
func routeGetPrint(c *runCtx, svc *service.Service, r model.Route, realms *render.Realms, asJSON bool) error {
	views := []render.RouteView{}
	if c.family == unix.AF_UNSPEC || r.Family == c.family {
		resolveRouteNames(c, svc, []model.Route{r}, false, false)
		f := render.RouteShowFilter{Details: c.detailed(), Stats: c.stats(), Realms: realms}
		views = append(views, render.RouteViewOf(xtcpnl.RouteInfo(r), c.lltab, f))
	}
	if asJSON {
		return json.NewEncoder(c.out).Encode(views)
	}
	for i := range views {
		if _, err := fmt.Fprint(c.out, views[i].Text()); err != nil {
			return err
		}
	}
	return nil
}
