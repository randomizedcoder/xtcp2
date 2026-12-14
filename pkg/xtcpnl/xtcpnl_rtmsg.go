package xtcpnl

import (
	"encoding/binary"
	"errors"

	"golang.org/x/sys/unix"
)

// RtMsg mirrors the kernel's `struct rtmsg` — the family header of an RTM_*ROUTE
// message.
//
//	struct rtmsg {
//		unsigned char		rtm_family;
//		unsigned char		rtm_dst_len;
//		unsigned char		rtm_src_len;
//		unsigned char		rtm_tos;
//		unsigned char		rtm_table;	/* Routing table id */
//		unsigned char		rtm_protocol;	/* Routing protocol; see below	*/
//		unsigned char		rtm_scope;	/* See below	*/
//		unsigned char		rtm_type;	/* See below	*/
//		unsigned		rtm_flags;
//	};
//
// Reference: https://github.com/torvalds/linux/blob/master/include/uapi/linux/rtnetlink.h
type RtMsg struct {
	Family   uint8  // 1
	DstLen   uint8  // 1
	SrcLen   uint8  // 1
	Tos      uint8  // 1
	Table    uint8  // 1
	Protocol uint8  // 1
	Scope    uint8  // 1
	Type     uint8  // 1
	Flags    uint32 // 4 = 12 ( 12 / 4 = 3 )
}

const (
	RtMsgSizeCst = 12
	RtMsgReadCst = RtMsgSizeCst

	// RtaNhID is RTA_NH_ID from include/uapi/linux/rtnetlink.h (Linux 5.3+):
	// the id of the nexthop object a route points at instead of carrying its
	// own RTA_GATEWAY / RTA_OIF. golang.org/x/sys/unix does not export it.
	RtaNhID uint16 = 30

	// RtaFlowlabel is RTA_FLOWLABEL from include/uapi/linux/rtnetlink.h
	// (Linux 6.14+, ba4138032ae3): a route get's IPv6 flow label, a __be32.
	// golang.org/x/sys/unix does not export it.
	RtaFlowlabel uint16 = 31
)

var (
	ErrRtMsgSmall = errors.New("data too small for RtMsg")
)

// DeserializeRtMsg does a binary read of an RtMsg with a basic length check.
func DeserializeRtMsg(data []byte, m *RtMsg) (n int, err error) {
	if len(data) < RtMsgSizeCst {
		return 0, ErrRtMsgSmall
	}

	m.Family = data[0]
	m.DstLen = data[1]
	m.SrcLen = data[2]
	m.Tos = data[3]
	m.Table = data[4]
	m.Protocol = data[5]
	m.Scope = data[6]
	m.Type = data[7]
	m.Flags = binary.LittleEndian.Uint32(data[8:12])

	return RtMsgReadCst, nil
}

// RouteInfo is the subset of an RTM_NEWROUTE message xtcp2 keeps. DstLen and the
// header table/scope/type come from the rtmsg header; Dst/Gateway/PrefSrc hold
// raw network-order address bytes. Table is upgraded from RTA_TABLE when present
// (full table ids exceed the 8-bit header field). The local-subnet test
// (pkg/localnet) is Type==RTN_UNICAST && has a Dst prefix && no next hop, where
// "next hop" is any of Gateway, HasVia, HasMultipath or NhID (NOT scope-gated:
// IPv4 connected subnets are scope-link but IPv6 connected subnets are
// scope-universe); a locally-attached address is Type==RTN_LOCAL (typically in
// RT_TABLE_LOCAL, scope host).
//
// HasMultipath / HasVia / NhID record that the route is reached via a next hop
// expressed outside RTA_GATEWAY. HasMultipath and HasVia are kept as the
// presence predicates the local-subnet test reads, and are exactly
// len(Multipath) > 0 and Via != nil; the contents are in those two fields.
//
// HasPriority is not redundant with Priority != 0. `ip` prints the metric on
// attribute presence, not on value — `if (tb[RTA_PRIORITY] ...) print_uint(...
// "metric %u " ...)` (ip/iproute.c:941-943) — and the committed IPv6 dump
// contains routes that carry RTA_PRIORITY = 0 and are rendered `metric 0`,
// while the IPv4 dump's connected routes omit the attribute and print no metric
// token at all. Collapsing the two would emit `metric 0` on every v4 route.
type RouteInfo struct {
	Family       uint8
	DstLen       uint8
	SrcLen       uint8  // rtm_src_len; part of a route's identity
	Tos          uint8  // rtm_tos; part of a route's identity
	Table        uint32 // header rtm_table, upgraded by RTA_TABLE
	Scope        uint8
	Type         uint8
	Protocol     uint8
	Flags        uint32 // header rtm_flags — RTNH_F_* / RTM_F_*; `ip` renders linkdown, offload, trap
	Dst          []byte // RTA_DST
	Src          []byte // RTA_SRC
	Gateway      []byte // RTA_GATEWAY
	PrefSrc      []byte // RTA_PREFSRC
	Oif          uint32 // RTA_OIF
	Iif          uint32 // RTA_IIF, the input interface of a cloned or multicast route
	Priority     uint32 // RTA_PRIORITY
	HasPriority  bool   // RTA_PRIORITY present — see below, presence is what `ip` keys on
	Pref         uint8  // RTA_PREF, the ICMPv6 router preference (RFC 4191)
	HasPref      bool   // RTA_PREF present
	HasMultipath bool   // RTA_MULTIPATH present (ECMP nexthop list; gateways live inside it)
	HasVia       bool   // RTA_VIA present (gateway of a different address family)
	NhID         uint32 // RTA_NH_ID (nexthop object id; 0 = none)
	Mark         uint32 // RTA_MARK, the fwmark a `route get … mark` looked up with; `ip` prints it only when non-zero
	UID          uint32 // RTA_UID, the uid a route lookup was made for
	HasUID       bool   // RTA_UID present — `ip` prints `uid 0` on presence, as with HasPriority
	Flow         uint32 // RTA_FLOW, `realms FROM/TO`: TO in the low 16 bits, FROM in the high
	HasFlow      bool   // RTA_FLOW present — `ip` prints `realm 0` on presence

	// Multipath is the decoded RTA_MULTIPATH nexthop list, nil when absent.
	// An ECMP route's gateways exist ONLY here — see xtcpnl_rtnexthop.go for
	// why not walking it produces a wrong answer rather than a partial one.
	Multipath []RouteNextHop

	// Via is the decoded RTA_VIA payload, nil when absent: a next hop in a
	// different address family from the route (RFC 5549).
	Via *RtVia

	// Metrics is the decoded RTA_METRICS nested stream, nil when absent.
	Metrics *RouteMetrics

	// CacheInfo is the decoded RTA_CACHEINFO payload, nil when absent.
	//
	// A pointer rather than a value plus a HasCacheInfo bool, for the same
	// reason as Metrics and Via above: absent and all-zero are different
	// states here and both occur in the committed corpus. Every IPv6 route
	// carries the attribute with all 32 bytes zero, and no IPv4 route carries
	// it at all — see xtcpnl_rta_cacheinfo.go for why the kernel does that.
	CacheInfo *RtaCacheinfo

	// MfcStats is the decoded RTA_MFC_STATS payload of a multicast route,
	// nil when absent; Expires is RTA_EXPIRES, its idle time in USER_HZ
	// ticks, when HasExpires. See xtcpnl_rta_mfc_stats.go.
	MfcStats   *RtaMfcStats
	Expires    uint64
	HasExpires bool

	// NewDst is an AF_MPLS route's RTA_NEWDST, the labels it swaps the
	// incoming one for, nil when absent (a pop). The route's own label is
	// RTA_DST, one entry: ParseMPLSLabels(Dst). See xtcpnl_mpls.go.
	NewDst []MPLSLabel

	// TTLPropagate is an AF_MPLS route's RTA_TTL_PROPAGATE, 1 enabled or 0
	// disabled, when HasTTLPropagate. The kernel sends it only for a route
	// that set it (mpls_dump_route, net/mpls/af_mpls.c); absent is the
	// sysctl's default, and ip prints nothing for it.
	TTLPropagate    uint8
	HasTTLPropagate bool

	// Encap is RTA_ENCAP_TYPE and RTA_ENCAP, nil when neither is present:
	// `encap mpls 100/200` on an IP route. See xtcpnl_mpls.go.
	Encap *RouteEncap
}

// ParseNewRoute decodes an RTM_NEWROUTE message body (the bytes after the
// nlmsghdr): the rtmsg header followed by RTA_* attributes.
func ParseNewRoute(body []byte) (RouteInfo, error) {
	var m RtMsg
	if _, err := DeserializeRtMsg(body, &m); err != nil {
		return RouteInfo{}, err
	}

	ri := RouteInfo{
		Family:   m.Family,
		DstLen:   m.DstLen,
		SrcLen:   m.SrcLen,
		Tos:      m.Tos,
		Table:    uint32(m.Table),
		Scope:    m.Scope,
		Type:     m.Type,
		Protocol: m.Protocol,
		Flags:    m.Flags,
	}
	// The nested attributes are decoded by helpers that CAN fail, but
	// WalkRTAttrs's callback has no error return - so the first failure is
	// parked here and returned once the walk finishes. It is returned rather
	// than dropped because a malformed nexthop list changes the meaning of the
	// route, not just the completeness of the struct.
	var nestErr error
	var seen attrSeen
	// parse_rtattr, not parse_rtattr_flags: the route walkers take no mask
	// (ip/iproute.c:982-984), so a nested-flagged RTA_* — nothing the kernel
	// writes, everything a crafted blob can — matches no case and is dropped
	// whole.
	err := WalkRTAttrsRaw(body[RtMsgSizeCst:], func(atype uint16, val []byte) {
		if !seen.first(atype) {
			return
		}
		// First error wins, and the walk continues either way. The guard is on
		// nestErr rather than on the call, because the scalar arms have nothing
		// to do with a failed nest and must keep decoding: wrapping the call in
		// `if nestErr == nil` would silently stop recording RTA_DST, RTA_OIF
		// and the rest after a truncated RTA_MULTIPATH.
		if aerr := setRouteAttr(&ri, atype, val); aerr != nil && nestErr == nil {
			nestErr = aerr
		}
	})
	// Order matters. A framing error means the attribute STREAM could not be
	// walked, so nothing decoded out of it - including a parked nested error -
	// describes the message reliably, and it outranks nestErr for that reason.
	if err != nil {
		return RouteInfo{}, err
	}
	if nestErr != nil {
		return RouteInfo{}, nestErr
	}
	if eerr := ri.Encap.decode(); eerr != nil {
		return RouteInfo{}, eerr
	}
	return ri, nil
}

// setRouteAttr decodes one RTA_* attribute into ri.
//
// This follows the same shape as setLinkAttr (xtcpnl_ifinfomsg.go) and
// setRuleAttr (xtcpnl_fib_rule_hdr.go) - receiver first, then the attribute
// type and its value - and it exists for the same reason they do. ParseNewRoute
// was the one rtnetlink parser still inlining its switch, which left it with no
// complexity headroom: adding the RTA_CACHEINFO arm cost one case and two ifs
// and took it from gocyclo 29 to 32, against a ceiling of 30. The ceiling is
// not the thing that moves - see the ParseNewLink precedent in
// docs/netlink/coverage-status.md, where a ceiling that gives way whenever
// something reaches it was judged to measure nothing.
//
// The returned error is a deliberate deviation from those two siblings, which
// return nothing. Scalar attributes here cannot fail: a short payload is
// suppressed rather than reported, because storing a fabricated zero would
// claim the kernel said "no interface" when what it sent was truncated. The
// four nested attributes CAN fail, and such a failure changes what the route
// MEANS rather than how complete the struct is - walkNestTolerant's comment in
// xtcpnl_ifinfomsg.go already names this parser as the contrasting case.
//
// The switch has no default, so an attribute no arm handles leaves ri untouched
// and returns nil. That is what lets a reply from a newer kernel decode its
// known attributes instead of failing whole.
func setRouteAttr(ri *RouteInfo, atype uint16, val []byte) error {
	switch atype {
	case uint16(unix.RTA_DST):
		ri.Dst = CopyBytes(val)
	case uint16(unix.RTA_SRC):
		ri.Src = CopyBytes(val)
	case uint16(unix.RTA_GATEWAY):
		ri.Gateway = CopyBytes(val)
	case uint16(unix.RTA_PREFSRC):
		ri.PrefSrc = CopyBytes(val)
	case uint16(unix.RTA_OIF):
		if len(val) >= 4 {
			ri.Oif = binary.LittleEndian.Uint32(val[0:4])
		}
	case uint16(unix.RTA_IIF):
		if len(val) >= 4 {
			ri.Iif = binary.LittleEndian.Uint32(val[0:4])
		}
	case uint16(unix.RTA_PRIORITY):
		if len(val) >= 4 {
			ri.Priority = binary.LittleEndian.Uint32(val[0:4])
			ri.HasPriority = true
		}
	case uint16(unix.RTA_PREF):
		if len(val) >= 1 {
			ri.Pref = val[0]
			ri.HasPref = true
		}
	case uint16(unix.RTA_TTL_PROPAGATE):
		// Its first byte, as rta_getattr_u8 reads it (ip/iproute.c).
		if len(val) >= 1 {
			ri.TTLPropagate, ri.HasTTLPropagate = val[0], true
		}
	case uint16(unix.RTA_TABLE):
		if len(val) >= 4 {
			ri.Table = binary.LittleEndian.Uint32(val[0:4])
		}
	case uint16(unix.RTA_MULTIPATH), uint16(unix.RTA_VIA),
		uint16(unix.RTA_METRICS), uint16(unix.RTA_CACHEINFO),
		uint16(unix.RTA_NEWDST), uint16(unix.RTA_ENCAP_TYPE),
		uint16(unix.RTA_ENCAP), uint16(unix.RTA_ENCAP) | uint16(unix.NLA_F_NESTED):
		// The last case is the walk's one carve-out from parse_rtattr:
		// iproute2's own REQUEST builder writes RTA_ENCAP flagged (rta_nest,
		// lib/libnetlink.c:1519-1527), where the kernel's replies never do
		// (lwtunnel_fill_encap, nla_nest_start_noflag) — and a captured
		// request echo, which the corpus's O3 reads, carries the flagged
		// shape. Every other flagged RTA_* matches nothing, as in ip.
		return parseRouteNestedAttr(ri, atype&NlaTypeMaskCst, val)
	case uint16(unix.RTA_MFC_STATS), uint16(unix.RTA_EXPIRES):
		return setRouteMcastAttr(ri, atype, val)
	case RtaNhID:
		if len(val) >= 4 {
			ri.NhID = binary.LittleEndian.Uint32(val[0:4])
		}
	case uint16(unix.RTA_FLOW):
		if len(val) >= 4 {
			ri.Flow, ri.HasFlow = binary.LittleEndian.Uint32(val[0:4]), true
		}
	case uint16(unix.RTA_MARK):
		if len(val) >= 4 {
			ri.Mark = binary.LittleEndian.Uint32(val[0:4])
		}
	case uint16(unix.RTA_UID):
		// Only a route get's reply carries it. rt_fill_info writes it from
		// the lookup's flow key (net/ipv4/route.c:3076), and a dump has no
		// lookup. An output lookup's uid is the caller's, so root's get says
		// uid 0; an input lookup (`iif`) has INVALID_UID and none (:3355-3358).
		if len(val) >= 4 {
			ri.UID = binary.LittleEndian.Uint32(val[0:4])
			ri.HasUID = true
		}
	}
	return nil
}

// parseRouteNestedAttr decodes the RTA_* attributes whose payload is a
// struct or a stream of its own rather than a scalar, and is the only part of
// route attribute decoding that can return an error.
//
// They are split from setRouteAttr because they are the arms that grow. A
// scalar costs a case and a length guard; a nested attribute costs a case, a
// decode and an error check, which is why four of them carried more than half
// of the inlined switch's complexity. Splitting on that line gives both
// functions headroom instead of moving the problem from one to the other.
//
// Each presence flag is set BEFORE the decode that can fail, which is behavior
// preserved from the inlined version rather than an accident of ordering.
// RTA_MULTIPATH arrived, and that stays true whether or not its nexthop list
// walks: a caller seeing HasMultipath with a nil Multipath is seeing a route
// whose next hops could not be read, which is a different thing from a route
// with no next hops. ParseNewRoute discards ri wholesale on error and so cannot
// observe the distinction, but setRouteAttr's direct callers and tests can -
// see TestSetRouteAttr.
func parseRouteNestedAttr(ri *RouteInfo, atype uint16, val []byte) error {
	switch atype {
	case uint16(unix.RTA_MULTIPATH):
		ri.HasMultipath = true
		return WalkRouteNextHops(val, func(nh RouteNextHop) {
			ri.Multipath = append(ri.Multipath, nh)
		})
	case uint16(unix.RTA_VIA):
		ri.HasVia = true
		var v RtVia
		if _, verr := DeserializeRtVia(val, &v); verr != nil {
			return verr
		}
		ri.Via = &v
	case uint16(unix.RTA_METRICS):
		mx, merr := ParseRouteMetrics(val)
		if merr != nil {
			return merr
		}
		ri.Metrics = mx
	case uint16(unix.RTA_CACHEINFO):
		var ci RtaCacheinfo
		if _, cerr := DeserializeRtaCacheinfo(val, &ci); cerr != nil {
			return cerr
		}
		ri.CacheInfo = &ci
	case uint16(unix.RTA_NEWDST):
		labels, lerr := ParseMPLSLabels(val)
		if lerr != nil {
			return lerr
		}
		ri.NewDst = labels
	case uint16(unix.RTA_ENCAP_TYPE), uint16(unix.RTA_ENCAP):
		// Decoded by ParseNewRoute once the walk has both; see RouteEncap.
		setEncapAttr(&ri.Encap, atype, val)
	}
	return nil
}
