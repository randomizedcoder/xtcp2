package xtcpnl

// This file holds the per-family rtnetlink request builders that need more than
// a family byte: an extended-attribute mask, an interface index, a routing
// table, or an interface name.
//
// The three original builders (BuildDumpLinkRequest, BuildDumpAddrRequest,
// BuildDumpRouteRequest) stay in xtcpnl_rtnetlink.go — they are the
// family-byte-only forms xtcp2's own enrichment path uses. Everything here
// exists because `ip` sends something more specific, and the goip parity work
// compares request bytes for full equality.
//
// # Every shape here was verified against captured bytes or iproute2 source
//
// The two forms with committed captures are marked; the rest cite the iproute2
// function they mirror, and their fixtures are the gap Item 7 of the goip plan
// closes. Nothing here was written from a guess about what the kernel accepts.
//
//	BuildDumpLinkRequestExt      lib/libnetlink.c rtnl_linkdump_req_filter{,_fn}
//	BuildGetLinkByIndexRequest   lib/ll_map.c     ll_link_get
//	BuildGetLinkByNameRequest    lib/ll_map.c     ll_link_get
//	BuildIplinkGetRequest        ip/iplink.c      iplink_get
//	BuildDumpAddrRequestIndex    ip/ipaddress.c   ipaddr_list_flush_or_save
//	BuildDumpRouteRequestFilter  ip/iproute.c     iproute_dump_filter
//	BuildDumpNeighRequest        lib/libnetlink.c rtnl_neighdump_req
//	BuildDumpNeighRequestFilter  ip/ipneigh.c     ipneigh_dump_filter
//
// # Oversend is not reproduced, and that is deliberate
//
// iproute2 declares its request as a struct with a trailing `char buf[...]`
// and, for most commands, sends `sizeof(req)` rather than `nlmsg_len` — so the
// datagram carries a zeroed tail past the message: 128 bytes for addr and
// route, 256 for neigh, 0 for `ip link show` (rtnl_linkdump_req_filter_fn sends
// req.nlh.nlmsg_len, lib/libnetlink.c:618). The kernel ignores the tail.
// Builders here emit exactly nlmsg_len bytes; the tail is recorded by
// pkg/nlparity as DatagramLen/TailBytes and reported informationally, never
// gated. See docs/netlink/coverage-expansion.md.
//
// # The index-cache paths send a different mask from the show dumps
//
// `ip link show` and `ip addr show` dumps send IFLA_EXT_MASK 0x09,
// RTEXT_FILTER_VF|RTEXT_FILTER_SKIP_STATS (iplink_filter_req). iproute2's index
// cache sends its own: since commit de91e928 "ll_map: add
// RTEXT_FILTER_NAME_ONLY to ll_link_get() and ll_init_map()", first released in
// 7.2.0, both the single-get in ll_link_get (lib/ll_map.c:276-277) and the
// up-front link dump in ll_init_map (:395-398) send 0x109, VF|SKIP_STATS|
// RtextFilterNameOnly. 7.1.0 sent 0x09 and 0x01 respectively, and the
// fixtures captured with it under testdata/7_1_4 still show those.
//
// RTEXT_FILTER_NAME_ONLY first appears in the Linux 7.2 UAPI headers, so an
// older kernel ignores the bit and answers in full; 7.2 and later reply with
// the ifinfomsg header, the name and the altnames. Hence the mask is a CALLER argument on
// every builder here rather than a constant baked into the wire layer.

import (
	"encoding/binary"
	"errors"
	"strings"

	"golang.org/x/sys/unix"
)

var (
	// ErrBadIfName indicates an interface name that cannot go in IFLA_IFNAME:
	// empty, IfNameSizeCst or longer once NUL-terminated, or containing a
	// character the kernel rejects.
	ErrBadIfName = errors.New("xtcpnl: interface name not valid for IFLA_IFNAME")
)

const (
	// IfNameSizeCst is the kernel's IFNAMSIZ: the size of the buffer a device
	// name lives in, NUL included. So a name is at most 15 characters.
	//
	// linux/include/uapi/linux/if.h
	IfNameSizeCst = 16

	// AltIfNameSizeCst is the kernel's ALTIFNAMSIZ: an alternative name's
	// buffer, NUL included (include/uapi/linux/if.h).
	AltIfNameSizeCst = 128

	// reqAttrBufCst sizes the local attribute buffer these builders encode
	// into. The largest attribute stream any of them produces is an
	// IFLA_EXT_MASK (8) plus an IFLA_ALT_IFNAME, 4 bytes of header and a name
	// ip sends whatever its length (ll_link_get checks none); an altname the
	// kernel accepts is under ALTIFNAMSIZ, so 8+4+128 rounded up is ample, and
	// a longer one is the builder's error rather than a truncated request.
	// The buffer keeps the builders allocation-free apart from the request
	// itself.
	reqAttrBufCst = 8 + 4 + AltIfNameSizeCst + 4
)

// BuildDumpLinkRequestExt builds an RTM_GETLINK dump request carrying
// IFLA_EXT_MASK, which is what `ip link show` and `ip addr show` send.
//
// extMask == 0 omits the attribute entirely, which is not a special case but
// the exact shape iproute2 emits for `ip -4 addr show` / `ip -6 addr show`:
// both rtnl_linkdump_req_filter and rtnl_linkdump_req_filter_fn take their
// attribute-carrying path only for certain families (AF_UNSPEC|AF_BRIDGE and
// AF_UNSPEC|AF_PACKET respectively, lib/libnetlink.c:566,595) and otherwise
// fall through to __rtnl_linkdump_req, which sends a bare 32-byte
// nlmsghdr+ifinfomsg.
//
// The family-to-mask policy is the CALLER's, not this function's. Which
// families iproute2 decides to attach a mask to is a property of iproute2, not
// of the wire, and baking it in here would make the builder unable to express a
// request the kernel accepts perfectly well. Three real captured requests, all
// reproduced by this one function:
//
//	ip link show      AF_PACKET, 0x09  -> 40 bytes  (getlink.pcap rec 0)
//	ip -4 addr show   AF_INET,   0     -> 32 bytes  (getaddr.pcap rec 62)
//	ip -6 addr show   AF_INET6,  0     -> 32 bytes  (getaddr.pcap rec 70)
//
// The 0x09 is RTEXT_FILTER_VF|RTEXT_FILTER_SKIP_STATS, and SKIP_STATS is why
// IFLA_STATS and IFLA_STATS64 are absent from every reply in the fixtures.
func BuildDumpLinkRequestExt(family uint8, extMask, seq uint32) ([]byte, error) {
	hdr := make([]byte, IfInfomsgSizeCst)
	hdr[0] = family // ifi_family

	attrs, err := extMaskAttrs(extMask)
	if err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETLINK), uint16(unix.NLM_F_DUMP), seq, hdr, attrs)
}

// BuildDumpLinkRequestKind builds the RTM_GETLINK dump `ip vrf show` sends: an
// AF_UNSPEC dump carrying no IFLA_EXT_MASK but an IFLA_LINKINFO nest whose only
// entry is IFLA_INFO_KIND = kind. It is rtnl_linkdump_req_filter_fn's AF_UNSPEC
// path with ipvrf_filter_req as the filter (ip/ipvrf.c:482-499).
//
// Two things keep the bytes exact. First, IFLA_INFO_KIND is written with
// PutBytes, not PutString: iproute2 uses addattr_l(..., strlen(kind)) here, so
// the payload is len(kind) bytes with NO trailing NUL — "vrf" is three bytes,
// rta_len 7, padded to 8 — and the NUL that PutString (addattrstrz) would append
// is a wire difference the parity comparator catches. Second, the kernel does
// NOT filter the dump by this kind (ip/ipvrf.c:550-552); it returns the full
// link list and iproute2 filters kind == "vrf" in userspace, so goip does the
// same on the reply side (see obj_vrf.go).
func BuildDumpLinkRequestKind(family uint8, kind string, seq uint32) ([]byte, error) {
	hdr := make([]byte, IfInfomsgSizeCst)
	hdr[0] = family // ifi_family

	attrs, err := linkInfoKindAttrs(kind)
	if err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETLINK), uint16(unix.NLM_F_DUMP), seq, hdr, attrs)
}

// BuildDumpLinkRequestFilter builds the link dump `ip address show` sends
// with its selectors: rtnl_linkdump_req_filter_fn with iplink_filter_req as
// the filter (ip/ipaddress.c:2030-2063, lib/libnetlink.c:591-618).
//
// The filter runs for AF_UNSPEC and AF_PACKET only; any other family gets the
// bare 32-byte dump of BuildDumpLinkRequestFamily, selectors and all. When it
// runs it appends, in this order:
//
//   - IFLA_EXT_MASK = extMask, ALWAYS. iplink_filter_req addattr32s it even
//     when `novf` and `-s` together make it zero, where extMaskAttrs (and so
//     BuildDumpLinkRequestExt) leaves a zero mask out.
//   - IFLA_MASTER = master when it is non-zero: an ifindex for `master` and
//     `vrf`, 0xffffffff for `nomaster`.
//   - IFLA_LINKINFO{IFLA_INFO_KIND = kind} when kind is non-empty, with no NUL,
//     as linkInfoKindAttrs. iproute2 tests the pointer, so `type ""` would
//     send an empty kind; the caller passes hasKind for that.
//
// The buffer is sized to the kind rather than reqAttrBufCst: the kind is the
// user's word, and iproute2's iplink_req has a 1024-byte buffer for it.
func BuildDumpLinkRequestFilter(family uint8, extMask, master uint32, kind string, hasKind bool, seq uint32) ([]byte, error) {
	if family != unix.AF_UNSPEC && family != unix.AF_PACKET {
		return BuildDumpLinkRequestFamily(family, seq), nil
	}
	hdr := make([]byte, IfInfomsgSizeCst)
	hdr[0] = family // ifi_family

	const u32AttrLen = RTAttrSizeCst + 4
	size := 2 * u32AttrLen
	if hasKind {
		size += 2*RTAttrSizeCst + nlmsgAlign(len(kind))
	}
	ab := NewAttrBuilder(make([]byte, size))
	if err := ab.PutU32(uint16(unix.IFLA_EXT_MASK), extMask); err != nil {
		return nil, err
	}
	if master != 0 {
		if err := ab.PutU32(uint16(unix.IFLA_MASTER), master); err != nil {
			return nil, err
		}
	}
	if hasKind {
		inner := NewAttrBuilder(make([]byte, RTAttrSizeCst+nlmsgAlign(len(kind))))
		if err := inner.PutBytes(uint16(unix.IFLA_INFO_KIND), []byte(kind)); err != nil {
			return nil, err
		}
		if err := ab.PutBytes(uint16(unix.IFLA_LINKINFO), inner.Bytes()); err != nil {
			return nil, err
		}
	}
	return BuildRequest(uint16(unix.RTM_GETLINK), uint16(unix.NLM_F_DUMP), seq, hdr, ab.Bytes())
}

// linkInfoKindAttrs encodes a one-entry IFLA_LINKINFO nest holding
// IFLA_INFO_KIND = kind, the filter ipvrf_filter_req appends. The inner
// attribute is built first and wrapped with PutBytes so the nest is a pre-encoded
// blob, matching addattr_nest / addattr_nest_end.
func linkInfoKindAttrs(kind string) ([]byte, error) {
	var innerRaw [reqAttrBufCst]byte
	inner := NewAttrBuilder(innerRaw[:])
	if err := inner.PutBytes(uint16(unix.IFLA_INFO_KIND), []byte(kind)); err != nil {
		return nil, err
	}
	var outerRaw [reqAttrBufCst]byte
	outer := NewAttrBuilder(outerRaw[:])
	if err := outer.PutBytes(uint16(unix.IFLA_LINKINFO), inner.Bytes()); err != nil {
		return nil, err
	}
	return outer.Bytes(), nil
}

// BuildGetLinkByIndexRequest builds a single-get RTM_GETLINK for one interface
// index: NLM_F_REQUEST with no NLM_F_DUMP, ifi_index set, and IFLA_EXT_MASK.
//
// This is iproute2's ll_link_get (lib/ll_map.c:264), the lookup `ip` does when
// it has to render a name it does not have cached — IFLA_LINK's @peer suffix
// and IFLA_MASTER both trigger it. The captured form is 40 bytes with
// flags=0x0001, ifi_family=AF_UNSPEC and extMask=0x09
// (getroute.pcap records 4, 6, 8, 10, 12, 14, 16, 18, 20, 22 — ten of them, one
// per interface the route dump had to name). This is one of the two paths the
// version skew noted at the top of this file moves to 0x109.
//
// The reply is a single non-multipart message with no NLMSG_DONE, which is why
// TalkRtnetlink exists: DumpRtnetlink would block waiting for a DONE that never
// comes.
func BuildGetLinkByIndexRequest(family uint8, ifindex int32, extMask, seq uint32) ([]byte, error) {
	hdr := make([]byte, IfInfomsgSizeCst)
	hdr[0] = family // ifi_family
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(ifindex))

	attrs, err := extMaskAttrs(extMask)
	if err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETLINK), 0, seq, hdr, attrs)
}

// BuildGetLinkByNameRequest is the by-name half of ll_link_get: ifi_index left
// 0, and an IFLA_IFNAME attribute after the IFLA_EXT_MASK.
//
// The attribute ORDER is load-bearing for parity, not cosmetic. ll_link_get
// calls addattr32(IFLA_EXT_MASK) and only then addattr_l(IFLA_IFNAME)
// (lib/ll_map.c:289-293), and pkg/nlparity compares requests for full byte
// equality, so emitting the two the other way round is a divergence.
//
// The name goes in IFLA_IFNAME when iproute2's check_ifname accepts it and in
// IFLA_ALT_IFNAME when it does not (lib/ll_map.c:294-297), as linkNameAttrType
// decides: `ip link show alternate-name-0` and `ip link show a/b` ask for an
// alternative name (the W10 linkprop rows).
//
// There is no committed capture of this form — every single-get in the corpus
// is the by-index one, because `ip` already had the index. Item 7 of the goip
// plan adds `ip link show dev lo` to the capture script; until then its test
// rows are structural and say so.
func BuildGetLinkByNameRequest(family uint8, name string, extMask, seq uint32) ([]byte, error) {
	nameType, err := linkNameAttrType(name)
	if err != nil {
		return nil, err
	}

	hdr := make([]byte, IfInfomsgSizeCst)
	hdr[0] = family // ifi_family; ifi_index stays 0 — the name is the selector

	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if extMask != 0 {
		if err := ab.PutU32(uint16(unix.IFLA_EXT_MASK), extMask); err != nil {
			return nil, err
		}
	}
	if err := ab.PutString(nameType, name); err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETLINK), 0, seq, hdr, ab.Bytes())
}

// BuildIplinkGetRequest is iplink_get (ip/iplink.c:1497-1515), the SECOND and
// last request `ip link show dev NAME` sends — the one whose reply is printed.
//
// It is not BuildGetLinkByNameRequest with different arguments. Three things
// differ, and pkg/nlparity compares requests for full byte equality, so the
// first two are divergences rather than details:
//
//   - THE ATTRIBUTE ORDER IS REVERSED. iplink_get adds IFLA_IFNAME first and
//     IFLA_EXT_MASK second; ll_link_get adds the mask first
//     (lib/ll_map.c:289-293). The same two attributes, opposite order, inside
//     one command — which is why `ip link show dev lo` cannot be served by
//     sending one request's bytes twice.
//   - ifi_family is preferred_family, not AF_UNSPEC, and for this command that
//     is AF_PACKET: ipaddr_list_link assigns it at ip/ipaddress.c:2416 before
//     any argument is parsed. That is also why `ip -4 link show dev lo` still
//     sends AF_PACKET — the -4 is overridden, not honored.
//   - It goes on the MAIN rtnl socket, where ll_link_get opens a throwaway one
//     (rtnl_open, lib/ll_map.c:281). nlmon cannot observe socket identity, so
//     this difference is invisible on the wire; it is recorded so it is not
//     rediscovered as a bug.
//
// # Unlike ll_link_get, this path carries no version skew
//
// Commit de91e928 added RTEXT_FILTER_NAME_ONLY to ll_link_get and ll_init_map
// and NOT to iplink_get, so this request's mask is 0x09 at the pinned 7.1.0
// and at the reading fork alike. filt_mask arrives as RTEXT_FILTER_VF —
// filter.vfinfo is set unconditionally at ip/ipaddress.c:2153 and cleared only
// by `novf` — and iplink_get ors in RTEXT_FILTER_SKIP_STATS when !show_stats.
// So of the two requests this command sends, only the first one moves when
// iproute2 does.
//
// # The mask attribute is unconditional here
//
// BuildGetLinkByNameRequest omits IFLA_EXT_MASK for a zero mask because
// ll_link_get's addattr32 is reached only with a mask that is never zero.
// iplink_get calls addattr32 unconditionally (:1514), so a caller passing 0
// gets a four-byte zero attribute rather than no attribute — which is what
// `ip -s novf link show dev lo` puts on the wire.
func BuildIplinkGetRequest(family uint8, name string, extMask, seq uint32) ([]byte, error) {
	nameType, err := linkNameAttrType(name)
	if err != nil {
		return nil, err
	}

	hdr := make([]byte, IfInfomsgSizeCst)
	hdr[0] = family // ifi_family; ifi_index stays 0 — the name is the selector

	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := ab.PutString(nameType, name); err != nil {
		return nil, err
	}
	if err := ab.PutU32(uint16(unix.IFLA_EXT_MASK), extMask); err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETLINK), 0, seq, hdr, ab.Bytes())
}

// BuildDumpAddrRequestIndex builds an RTM_GETADDR dump filtered to one
// interface by writing ifa_index into the REQUEST HEADER — there is no
// attribute for it (ip/ipaddress.c, ipaddr_list_flush_or_save).
//
// **The kernel honors this only on a socket with NETLINK_GET_STRICT_CHK set.**
// Without it the dump handler ignores everything past ifa_family and the caller
// silently gets every address on the host; `ip` sets the option in ip.c before
// any request. Nothing in this package sets socket options, so a caller using
// this builder must do it itself:
//
//	unix.SetsockoptInt(fd, unix.SOL_NETLINK, unix.NETLINK_GET_STRICT_CHK, 1)
//
// That option is also invisible to nlmon, so a capture cannot tell a strict
// socket from a lax one — which is the second risk recorded against the parity
// work in docs/netlink/coverage-expansion.md.
//
// ifindex 0 means "no filter" and produces exactly BuildDumpAddrRequest's
// bytes, so the two cannot disagree.
func BuildDumpAddrRequestIndex(family uint8, ifindex, seq uint32) []byte {
	hdr := make([]byte, IfAddrmsgSizeCst)
	hdr[0] = family // ifa_family; prefixlen, flags and scope stay 0
	binary.LittleEndian.PutUint32(hdr[4:8], ifindex)

	return BuildDumpRequest(uint16(unix.RTM_GETADDR), seq, hdr)
}

// BuildDumpRouteRequestFilter builds an RTM_GETROUTE dump carrying the two
// attributes iproute_dump_filter can attach: RTA_TABLE and RTA_OIF.
//
// table must be an RT_TABLE_* id or a numeric table. RT_TABLE_UNSPEC (0) omits
// the attribute, which is how `ip route show table all` asks for every table —
// and that is iproute2's own encoding, not a convention invented here:
// `filter.tb` defaults to RT_TABLE_MAIN (254) at ip/iproute.c:1836, `table all`
// sets it to 0, and iproute_dump_filter only adds RTA_TABLE `if (filter.tb)`
// (ip/iproute.c:1726).
//
// The attribute is needed because rtm_table is a single byte and cannot hold a
// table id above 255; RTA_TABLE is the u32 that supersedes it.
//
// oif is filter.oif, set by `dev NAME` or the synonym `oif NAME`
// (ip/iproute.c:1911-1913) after ll_name_to_index resolves the name
// (:2008-2016). Zero omits the attribute, for the same reason and by the same
// `if (filter.oif)` test (:1731).
//
// # One function, because iproute2 has one, and the order is why it matters
//
// iproute_dump_filter writes RTA_TABLE first and RTA_OIF second, in that
// order, each guarded by its own presence test. The parity comparator holds
// requests to full byte equality, so the order is part of the contract rather
// than an implementation detail — and two builders, one per attribute, would
// have no structural reason to agree on it. Keeping the pair in one function
// makes the order impossible to get wrong at a call site.
//
// # Captured forms
//
// getroute.pcap rec 0 (`ip route show table all`): 28 bytes, an all-zero
// rtmsg, no attributes. Note the family there is AF_UNSPEC, while plain
// `ip route show` sends AF_INET — ip/iproute.c:1998 promotes AF_UNSPEC to
// AF_INET whenever a table filter is set, so the default command is
// (AF_INET, 254, 0) and the all-tables command is (AF_UNSPEC, 0, 0).
// `ip route show dev NAME` is (AF_INET, 254, idx), 44 bytes.
func BuildDumpRouteRequestFilter(family uint8, table, oif, seq uint32) ([]byte, error) {
	return BuildDumpRouteRequestFilterProto(family, 0, table, oif, seq)
}

// BuildDumpRouteRequestFilterProto is BuildDumpRouteRequestFilter with
// rtm_protocol, the one rtmsg byte iproute_dump_filter writes besides the
// family: `rtm->rtm_protocol = filter.protocol` (ip/iproute.c:1721), set by
// `ip route show proto PROTO` (:1880-1891). It is written unconditionally,
// so `proto all` and no `proto` at all both send 0, and the kernel reads a
// nonzero value as a dump-side filter (ip_valid_fib_dump_req's
// filter->protocol). The attributes are unchanged.
func BuildDumpRouteRequestFilterProto(family, protocol uint8, table, oif, seq uint32) ([]byte, error) {
	return BuildDumpRouteRequestSelect(family, RouteDumpFilter{Protocol: protocol, Table: table, Oif: oif}, seq)
}

// RouteDumpFilter is what iproute_dump_filter puts on the route dump.
type RouteDumpFilter struct {
	Flags    uint32 // rtm_flags: RTM_F_CLONED for `cached`
	Protocol uint8  // rtm_protocol; 0 for any
	Table    uint32 // RTA_TABLE; 0 sends none
	Oif      uint32 // RTA_OIF; 0 sends none
}

// BuildDumpRouteRequestSelect is BuildDumpRouteRequestFilterProto with
// rtm_flags, which iproute_dump_filter sets for `cached` and `cloned`.
func BuildDumpRouteRequestSelect(family uint8, f RouteDumpFilter, seq uint32) ([]byte, error) {
	hdr := make([]byte, RtMsgSizeCst)
	hdr[0] = family     // rtm_family
	hdr[5] = f.Protocol // rtm_protocol
	binary.NativeEndian.PutUint32(hdr[8:12], f.Flags)
	table, oif := f.Table, f.Oif

	var attrs []byte
	if table != uint32(unix.RT_TABLE_UNSPEC) || oif != 0 {
		var raw [reqAttrBufCst]byte
		ab := NewAttrBuilder(raw[:])
		if table != uint32(unix.RT_TABLE_UNSPEC) {
			if err := ab.PutU32(uint16(unix.RTA_TABLE), table); err != nil {
				return nil, err
			}
		}
		if oif != 0 {
			if err := ab.PutU32(uint16(unix.RTA_OIF), oif); err != nil {
				return nil, err
			}
		}
		attrs = ab.Bytes()
	}
	return BuildRequest(uint16(unix.RTM_GETROUTE), uint16(unix.NLM_F_DUMP), seq, hdr, attrs)
}

// RouteGet is the request `ip route get` builds (iproute_get,
// ip/iproute.c:2043-2224): the four rtmsg fields its arguments set, and the
// attributes in the order it adds them.
//
// Attrs is a list rather than a field per attribute because the order is the
// argv's: `from` writes RTA_SRC and the destination writes RTA_DST at the
// point each is parsed, so `get 192.0.2.5 from X` and `get from X 192.0.2.5`
// send the same attributes in different orders. RTA_IIF, RTA_OIF and RTA_MARK
// come after the loop, in that order, and the caller appends them last.
type RouteGet struct {
	Family   uint8
	DstLen   uint8
	SrcLen   uint8
	Tos      uint8
	RtmFlags uint32 // RTM_F_LOOKUP_TABLE, RTM_F_FIB_MATCH, RTM_F_NOTIFY
	Attrs    []RouteAttr
}

// routeGetBufCst is the attribute room, iproute_get's `char buf[1024]`.
const routeGetBufCst = 1024

// BuildGetRouteRequest builds the RTM_GETROUTE single get: NLM_F_REQUEST
// alone, because rtnl_talk asks for no ACK when it is given an answer buffer
// (lib/libnetlink.c:1049-1050), and the kernel answers with one RTM_NEWROUTE or an
// NLMSG_ERROR.
//
// Captured forms (link-write/rtnl/route_get*): `ip route get 192.0.2.5` is 36
// bytes, family AF_INET, dst_len 32, rtm_flags RTM_F_LOOKUP_TABLE and one
// RTA_DST; the IPv6 form has no lookup-table flag; `from 198.51.100.2 iif d1`
// adds RTA_SRC (src_len 32) after RTA_DST and RTA_IIF last, 52 bytes.
func BuildGetRouteRequest(g RouteGet, seq uint32) ([]byte, error) {
	hdr := make([]byte, 0, RtMsgSizeCst)
	hdr = append(hdr, g.Family, g.DstLen, g.SrcLen, g.Tos, 0, 0, 0, 0)
	hdr = binary.LittleEndian.AppendUint32(hdr, g.RtmFlags)

	var raw [routeGetBufCst]byte
	ab := NewAttrBuilder(raw[:])
	for _, a := range g.Attrs {
		if err := ab.PutBytes(a.Type, a.Payload); err != nil {
			return nil, err
		}
	}
	return BuildRequest(uint16(unix.RTM_GETROUTE), 0, seq, hdr, ab.Bytes())
}

// BuildDumpNexthopRequest builds the RTM_GETNEXTHOP dump `ip nexthop show`
// sends: rtnl_nexthopdump_req (lib/libnetlink.c:261), REQUEST|DUMP over an
// nhmsg whose nh_family is preferred_family and no attributes.
//
// The captured request is 24 bytes (NLMSG_LENGTH(sizeof(struct nhmsg)) = 24),
// flags 0x0301, nh_family=AF_UNSPEC for the bare command (preferred_family
// unset); netlink_route_getnexthop.pcap. Unlike the by-id get above this is a
// multipart dump terminated by NLMSG_DONE, so it is read with DumpRtnetlink.
func BuildDumpNexthopRequest(family uint8, seq uint32) []byte {
	hdr := make([]byte, NhMsgSizeCst)
	hdr[0] = family // nh_family; scope, protocol, resvd and flags stay 0

	return BuildDumpRequest(uint16(unix.RTM_GETNEXTHOP), seq, hdr)
}

// BuildGetNexthopByIDRequest builds the single-get RTM_GETNEXTHOP that
// `ip -d route show` sends for a route carrying RTA_NH_ID: NLM_F_REQUEST with no
// NLM_F_DUMP, an nhmsg whose nh_family is preferred_family, and two attributes.
//
// This is ipnh_get_id (ip/ipnexthop.c), reached from print_cache_nexthop_id ->
// ipnh_cache_add (ip/iproute.c:1002). The captured request is 40 bytes with
// flags=0x0001, nh_family=AF_UNSPEC (plain `route show` leaves preferred_family
// unset), NHA_ID then NHA_OP_FLAGS=0 — the op-flags attribute the reading fork
// sends unconditionally, so it is emitted here to match rather than guessed
// away (netlink_route_getroute_detail.pcap).
//
// The reply is a single non-multipart message, so reading it needs
// TalkRtnetlink; DumpRtnetlink would block on a NLMSG_DONE that never comes.
func BuildGetNexthopByIDRequest(family uint8, id, seq uint32) ([]byte, error) {
	return BuildGetNexthopByIDOpRequest(family, id, 0, seq)
}

// BuildGetNexthopByIDOpRequest is BuildGetNexthopByIDRequest with the
// NHA_OP_FLAGS __ipnh_get_id sends: NexthopOpFlags of -s's count, for
// `ip -s nexthop get id N` and `ip -s nexthop show id N`.
func BuildGetNexthopByIDOpRequest(family uint8, id, opFlags, seq uint32) ([]byte, error) {
	hdr := make([]byte, NhMsgSizeCst)
	hdr[0] = family // nh_family; scope, protocol, resvd and flags stay 0

	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := ab.PutU32(NhaID, id); err != nil {
		return nil, err
	}
	if err := ab.PutU32(NhaOpFlags, opFlags); err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETNEXTHOP), 0, seq, hdr, ab.Bytes())
}

// NexthopDumpFilter is the wire-filter set `ip nexthop show` appends to the dump
// request (nh_dump_filter, ip/ipnexthop.c:70): OIF for `dev`, Master for `master`
// and `vrf` (a VRF is just a master), and the zero-length flag attributes Groups
// and Fdb, and OpFlags for -s (NexthopOpFlags). `protocol` is NOT here — iproute2 filters it client-side on the reply
// (print_cache_nexthop, :821), so it never reaches the request.
type NexthopDumpFilter struct {
	OIF    uint32 // NHA_OIF, 0 absent (index 0 is not a device)
	Master uint32 // NHA_MASTER, 0 absent
	Groups bool   // NHA_GROUPS flag
	Fdb    bool   // NHA_FDB flag
	// OpFlags is NHA_OP_FLAGS, 0 absent: nh_dump_filter sends it only when
	// nonzero, so a dump without -s carries none.
	OpFlags uint32
}

// BuildGetNexthopDumpRequest builds the filtered RTM_GETNEXTHOP dump
// (NLM_F_REQUEST|NLM_F_DUMP) `ip nexthop show SELECTOR` sends: an nhmsg whose
// nh_family is preferred_family, then the filter attrs in nh_dump_filter order —
// NHA_OIF, NHA_GROUPS, NHA_MASTER, NHA_FDB, NHA_OP_FLAGS. An empty filter is byte-identical to
// BuildDumpNexthopRequest's bare dump.
func BuildGetNexthopDumpRequest(family uint8, f NexthopDumpFilter, seq uint32) ([]byte, error) {
	hdr := make([]byte, NhMsgSizeCst)
	hdr[0] = family // nh_family; scope, protocol, resvd and flags stay 0

	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := f.put(&ab); err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETNEXTHOP), uint16(unix.NLM_F_DUMP), seq, hdr, ab.Bytes())
}

// put appends nh_dump_filter's attributes, in its order.
func (f *NexthopDumpFilter) put(ab *AttrBuilder) error {
	if f.OIF != 0 {
		if err := ab.PutU32(NhaOIF, f.OIF); err != nil {
			return err
		}
	}
	if f.Groups {
		if err := ab.PutBytes(NhaGroups, nil); err != nil {
			return err
		}
	}
	if f.Master != 0 {
		if err := ab.PutU32(NhaMaster, f.Master); err != nil {
			return err
		}
	}
	if f.Fdb {
		if err := ab.PutBytes(NhaFdb, nil); err != nil {
			return err
		}
	}
	if f.OpFlags != 0 {
		return ab.PutU32(NhaOpFlags, f.OpFlags)
	}
	return nil
}

// BuildDumpNeighRequest builds an RTM_GETNEIGH dump request (ndmsg) for the
// given address family, completing the set of four dump builders and closing
// TODO-SOON.md §17.
//
// It matters beyond `ip neigh show`: a multicast listener must re-dump to
// resync after ENOBUFS, and for neighbors there was previously nothing to
// re-dump with. The package could parse RTM_NEWNEIGH both solicited and
// unsolicited but could never ask for the current table.
//
// Shape from lib/libnetlink.c rtnl_neighdump_req: nlmsg_len = 28, flags
// REQUEST|DUMP, ndm_family set, everything else zero. iproute2 sends it inside
// a 284-byte datagram (`char buf[256]`); see the oversend note at the top of
// this file.
func BuildDumpNeighRequest(family uint8, seq uint32) []byte {
	hdr := make([]byte, NdMsgSizeCst)
	hdr[0] = family // ndm_family

	return BuildDumpRequest(uint16(unix.RTM_GETNEIGH), seq, hdr)
}

// BuildDumpNeighRequestFilter is BuildDumpNeighRequest with the two filters
// goip can reach: the device of `ip neigh show dev NAME` and the ndm_flags of
// `ip neigh show proxy`.
//
// ifindex 0 and ndmFlags 0 together produce exactly BuildDumpNeighRequest's
// bytes, which is how the bare command is spelled and why the two cannot
// disagree.
//
// # ndmFlags is a field write, and that makes `proxy` the cheapest selector here
//
// NTF_PROXY does not grow the datagram at all: it is one byte at offset 10 of a
// struct the bare command already sends, so `ip neigh show` and `ip neigh show
// proxy` are both 28 bytes and differ in exactly one of them. Contrast the
// device filter below, which adds 8. Neither changes the transaction count.
//
// The kernel reads that byte to pick a TABLE, not to filter one
// (net/core/neighbour.c:2956): it sends neigh_dump_info down pneigh_dump_table
// instead of neigh_dump_table, so the two commands return disjoint sets rather
// than a subset and a superset. A request that dropped the byte would answer
// with the wrong table's contents and still look well-formed.
//
// That test is `ndm_flags == NTF_PROXY`, an EQUALITY and not a mask test, so
// NTF_PROXY may not be or-ed with anything. It is also guarded on
// `nlmsg_len(nlh) >= sizeof(struct ndmsg)`, which holds here only because this
// builder always sends the full 12-byte struct — a caller that trimmed the
// header to the rtgenmsg the kernel will otherwise accept would lose the
// selector without changing a visible byte of it.
//
// # The index is an ATTRIBUTE here, not the ndm_ifindex field
//
// This is the trap, and it is worth more than the byte it costs. `struct ndmsg`
// has an `ndm_ifindex` member sitting at offset 4, exactly where
// BuildDumpAddrRequestIndex writes `ifa_index` for the addr equivalent — and
// iproute2 leaves it zero. ipneigh_dump_filter (ip/ipneigh.c:485-504) writes
// `addattr32(nlh, reqlen, NDA_IFINDEX, filter.index)` instead, so the request
// grows by 8 bytes rather than filling a field it already has.
//
// # Both traps are LOUD, and only because the socket is in strict-dump mode
//
// neigh_valid_dump_req (net/core/neighbour.c:2880-2907) rejects a dump request
// outright under strict check: EINVAL for a nonzero ndm_pad1, ndm_pad2,
// ndm_ifindex, ndm_state or ndm_type, and a separate EINVAL for
// `ndm_flags & ~NTF_PROXY`. So a builder that filled ndm_ifindex, or that
// or-ed NTF_PROXY into some other bit, does not get a well-formed dump of the
// wrong thing — it gets an error with a message naming the field.
//
// That is a property of the SOCKET and not of these bytes. `ip` sets
// NETLINK_GET_STRICT_CHK on its main handle at ip/ip.c:312 and goip sets it at
// internal/goip/source.go:93, so the loud behavior is what both sides see;
// drop the option and the same request is instead parsed leniently, where
// ndm_ifindex is simply unread and any extra flag bit falls through the
// equality above and silently returns the REGULAR table. Two failure modes for
// one mistake, chosen by a setsockopt made somewhere else, which is the reason
// to write the bytes correctly here rather than rely on either.
//
// # The other two things ipneigh_dump_filter writes, and their order
//
// Recorded here rather than in a commit message, because the parity comparator
// holds requests to full byte equality and the order is part of that contract:
//
//  1. `ndm->ndm_flags = filter.ndm_flags` (:490) — always, into the base
//     struct at offset 10, and BEFORE either attribute. That is the ndmFlags
//     parameter.
//  2. NDA_MASTER (:497-501), AFTER NDA_IFINDEX, for `master`/`vrf`. Same rule:
//     it goes here, second, or the byte order stops matching.
func BuildDumpNeighRequestFilter(family, ndmFlags uint8, ifindex, seq uint32) ([]byte, error) {
	return BuildDumpNeighRequestSelect(family, NeighDumpFilter{Flags: ndmFlags, Ifindex: ifindex}, seq)
}

// NeighDumpFilter is what ipneigh_dump_filter puts on the neighbor dump.
type NeighDumpFilter struct {
	Flags   uint8  // ndm_flags: NTF_PROXY for the proxy table
	Ifindex uint32 // NDA_IFINDEX; 0 sends none
	Master  uint32 // NDA_MASTER; 0 sends none, 0xffffffff is `nomaster`
}

// BuildDumpNeighRequestSelect is BuildDumpNeighRequestFilter with NDA_MASTER,
// which ipneigh_dump_filter puts after NDA_IFINDEX.
func BuildDumpNeighRequestSelect(family uint8, f NeighDumpFilter, seq uint32) ([]byte, error) {
	hdr := make([]byte, NdMsgSizeCst)
	hdr[0] = family // ndm_family; ndm_ifindex stays 0, see above
	// Written unconditionally, as ipneigh_dump_filter does.
	hdr[NdMsgFlagsOffCst] = f.Flags

	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if f.Ifindex != 0 {
		if err := ab.PutU32(uint16(unix.NDA_IFINDEX), f.Ifindex); err != nil {
			return nil, err
		}
	}
	if f.Master != 0 {
		if err := ab.PutU32(uint16(unix.NDA_MASTER), f.Master); err != nil {
			return nil, err
		}
	}
	return BuildRequest(uint16(unix.RTM_GETNEIGH), uint16(unix.NLM_F_DUMP), seq, hdr, ab.Bytes())
}

// NeighGet is the request `ip neigh get` builds (ipneigh_get,
// ip/ipneigh.c:663-725): the ndmsg's family, ifindex and flags, and NDA_DST.
type NeighGet struct {
	Family  uint8
	Flags   uint8 // NTF_PROXY for `proxy ADDR`
	Ifindex int32
	Dst     []byte
}

// BuildGetNeighRequest builds the RTM_GETNEIGH single get: NLM_F_REQUEST
// alone, as rtnl_talk with an answer buffer sends it, an ndmsg whose
// ndm_family is the address's, and one NDA_DST. The kernel answers with one
// RTM_NEWNEIGH, or ENOENT for an entry it does not hold.
//
// Captured form (link-write/rtnl/neigh_get): `ip neigh get 192.0.2.2 dev d0`
// is 36 bytes, family AF_INET, ifindex 4, ndm_state, ndm_flags and ndm_type 0,
// and an 8-byte NDA_DST.
func BuildGetNeighRequest(g NeighGet, seq uint32) ([]byte, error) {
	hdr := make([]byte, NdMsgSizeCst)
	hdr[0] = g.Family
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(g.Ifindex))
	hdr[NdMsgFlagsOffCst] = g.Flags

	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := ab.PutBytes(uint16(unix.NDA_DST), g.Dst); err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETNEIGH), 0, seq, hdr, ab.Bytes())
}

// BuildDumpRuleRequest builds `ip rule show`'s only request: RTM_GETRULE with
// NLM_F_DUMP and a fib_rule_hdr whose family byte is the only thing set.
//
// It is rtnl_ruledump_req (lib/libnetlink.c:407-421) and that function is
// unusually short, so it is quoted whole rather than paraphrased:
//
//	struct {
//		struct nlmsghdr nlh;
//		struct fib_rule_hdr frh;
//	} req = {
//		.nlh.nlmsg_len = NLMSG_LENGTH(sizeof(struct fib_rule_hdr)),
//		.nlh.nlmsg_type = RTM_GETRULE,
//		.nlh.nlmsg_flags = NLM_F_DUMP | NLM_F_REQUEST,
//		.nlh.nlmsg_seq = rth->dump = ++rth->seq,
//		.frh.family = family
//	};
//	return send(rth->fd, &req, sizeof(req), 0);
//
// # Three things make this the simplest dump in the corpus
//
// There is no attribute stream, and there CANNOT be one. Every `ip rule show`
// selector — `from`, `to`, `iif`, `oif`, `fwmark`, `pref`, `uidrange` and the
// rest — is applied client-side in filter_nlmsg (ip/iprule.c:98-243), against
// replies; and under strict check the kernel rejects a rule dump carrying any
// attribute at all, `if (nlmsg_attrlen(nlh, sizeof(*frh)))` →
// "Invalid data after header in fib rule dump request"
// (net/core/fib_rules.c:1278-1281). So unlike neigh, where `dev NAME` costs
// eight bytes of NDA_IFINDEX, and unlike route, where `dev NAME` moves a whole
// transaction, every form of `ip rule show` sends these same 28 bytes — and
// the nil attrs argument below is the only value the kernel accepts, not a
// convenience. That makes the request comparison a statement about the family
// byte and nothing else.
//
// Second, there is no ll_init_map. iprule_list_flush_or_save never calls it,
// which is why `ip rule show` prints an FRA_IIFNAME as the string the kernel
// sent rather than resolving an index — the attribute is a NAME on the wire,
// not an ifindex. One transaction, total.
//
// Third, the designated initializer leaves dst_len, src_len, tos, table, res1,
// res2, action and flags all zero, and fib_valid_dumprule_req tests exactly
// that eight-way disjunction (net/core/fib_rules.c:1271-1276) before it will
// dump anything. So the zeros are load-bearing rather than incidental, the
// same relationship BuildDumpNeighRequestFilter documents for ndm_ifindex.
// Note which field is NOT in that list: family. The validator never looks at
// it, so a wrong family byte yields an empty dump rather than an error — the
// quiet failure mode, and the reason the substitution below is worth a test.
//
// # The family byte is never AF_UNSPEC from `ip`, and that is the caller's job
//
// iprule_list_flush_or_save substitutes AF_INET for AF_UNSPEC before it gets
// here (ip/iprule.c:749-752), so a bare `ip rule show` asks for IPv4 rules and
// not for every family. This builder does NOT do that substitution, because
// rtnl_ruledump_req does not: it sends whatever family it is handed. The
// substitution lives with its `ip` counterpart, in internal/goip/obj_rule.go.
// Splitting it that way keeps each function comparable to the C one it is
// named after, and leaves this builder usable for the AF_UNSPEC dump that
// `ip` never sends but the kernel will happily answer.
func BuildDumpRuleRequest(family uint8, seq uint32) ([]byte, error) {
	hdr := make([]byte, FibRuleHdrSizeCst)
	hdr[0] = family // frh.family; every other byte stays zero, see above

	return BuildRequest(uint16(unix.RTM_GETRULE), uint16(unix.NLM_F_DUMP), seq, hdr, nil)
}

// BuildDumpAddrLabelRequest builds the RTM_GETADDRLABEL dump behind
// `ip addrlabel show`: an ifaddrlblmsg whose ifal_family is the caller's and no
// attributes, the bare form rtnl_addrlbldump_req sends (lib/libnetlink.c:365-379).
//
// The AF_UNSPEC -> AF_INET6 substitution iproute2 makes lives with its `ip`
// counterpart in internal/goip/obj_addrlabel.go, not here, for the reason
// BuildDumpRuleRequest documents: this builder sends whatever family it is
// handed, matching the C helper it is named after.
func BuildDumpAddrLabelRequest(family uint8, seq uint32) []byte {
	hdr := make([]byte, IfAddrlblmsgSizeCst)
	hdr[0] = family // ifal_family; every other byte stays zero

	return BuildDumpRequest(uint16(unix.RTM_GETADDRLABEL), seq, hdr)
}

// BuildDumpNeighTblRequest builds the RTM_GETNEIGHTBL dump `ip ntable show`
// sends (rtnl_neightbldump_req): a 4-byte ndtmsg with only ndtm_family set, no
// oversend and no family substitution — the one rule and addrlabel make has no
// parallel here (ipntable passes preferred_family straight through).
func BuildDumpNeighTblRequest(family uint8, seq uint32) []byte {
	hdr := make([]byte, NdtMsgSizeCst)
	hdr[0] = family // ndtm_family; the three pad bytes stay zero

	return BuildDumpRequest(uint16(unix.RTM_GETNEIGHTBL), seq, hdr)
}

// BuildDumpNetconfRequest builds the RTM_GETNETCONF dump `ip netconf show` sends
// (rtnl_netconfdump_req, lib/libnetlink.c:500-515): a 4-byte netconfmsg with only
// ncm_family set, no attributes and no family substitution — ipnetconf passes
// preferred_family straight through, the ntable pattern rather than the rule and
// addrlabel one. A modern kernel answers an AF_UNSPEC request with every family.
func BuildDumpNetconfRequest(family uint8, seq uint32) []byte {
	hdr := make([]byte, NetconfMsgSizeCst)
	hdr[0] = family // ncm_family; the three pad bytes stay zero

	return BuildDumpRequest(uint16(unix.RTM_GETNETCONF), seq, hdr)
}

// BuildGetNetconfByIndexRequest builds the non-dump RTM_GETNETCONF point get
// `ip -4 netconf show dev X` sends (ipnetconf.c:190-193): NLM_F_REQUEST|NLM_F_ACK
// (rtnl_talk adds the ACK) with no NLM_F_DUMP, a netconfmsg whose ncm_family is
// the caller's, and a single NETCONFA_IFINDEX attribute carrying the ifindex as a
// 4-byte int. The flag set is the point where this differs on the wire from the
// nexthop by-id get, which carries NLM_F_REQUEST alone. The reply is one
// non-multipart message with no NLMSG_DONE, so it is read with TalkRtnetlink.
func BuildGetNetconfByIndexRequest(family uint8, ifindex int32, seq uint32) ([]byte, error) {
	hdr := make([]byte, NetconfMsgSizeCst)
	hdr[0] = family // ncm_family; the three pad bytes stay zero

	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := ab.PutU32(NetconfaIfindex, uint32(ifindex)); err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETNETCONF), uint16(unix.NLM_F_ACK), seq, hdr, ab.Bytes())
}

// ifStatsHdr builds the 12-byte if_stats_msg header shared by the stats dump and
// point get: family at [0], ifindex at [4:8], filter_mask at [8:12], the two pad
// bytes left zero.
func ifStatsHdr(family uint8, ifindex, filterMask uint32) []byte {
	hdr := make([]byte, IfStatsMsgSizeCst)
	hdr[0] = family
	binary.LittleEndian.PutUint32(hdr[4:8], ifindex)
	binary.LittleEndian.PutUint32(hdr[8:12], filterMask)
	return hdr
}

// BuildDumpStatsRequest builds the RTM_GETSTATS dump `ip stats show` sends
// (rtnl_statsdump_req_filter, lib/libnetlink.c:647-673): an if_stats_msg with
// family (PF_UNSPEC), ifindex 0 and the filter_mask. goip passes
// StatsFilterLink64 (the link group alone); a whole-group request needs no
// IFLA_STATS_GET_FILTERS nest, only the mask in the header.
func BuildDumpStatsRequest(family uint8, ifindex, filterMask, seq uint32) []byte {
	return BuildDumpRequest(uint16(unix.RTM_GETSTATS), seq, ifStatsHdr(family, ifindex, filterMask))
}

// BuildGetStatsByIndexRequest builds the non-dump RTM_GETSTATS point get
// `ip stats show dev X` sends (ip/ipstats.c:831-851): NLM_F_REQUEST alone, with
// no NLM_F_DUMP and no NLM_F_ACK. ipstats_show_one sets exactly NLM_F_REQUEST
// (:834) and rtnl_talk does not add an ACK, so the captured _dev request flag
// word is 0x0001 — unlike netconf's point get. The if_stats_msg carries the
// ifindex and filter_mask and no attributes (the link group is a whole-group
// request). The reply is one non-multipart message with no NLMSG_DONE.
func BuildGetStatsByIndexRequest(ifindex, filterMask, seq uint32) ([]byte, error) {
	hdr := ifStatsHdr(unix.AF_UNSPEC, ifindex, filterMask)
	return BuildRequest(uint16(unix.RTM_GETSTATS), 0, seq, hdr, nil)
}

// StatsFilter is the selection `ip stats show` puts in a request: Mask is
// if_stats_msg's filter_mask, a bit per IFLA_STATS_* group, and Xstats,
// XstatsSlave and Offload are the sub-masks of the three groups ip selects
// inside (ipstats_stat_dump_filters, ip/ipstats.c), a bit per
// LINK_XSTATS_TYPE_* or IFLA_OFFLOAD_XSTATS_*.
type StatsFilter struct {
	Mask        uint32
	Xstats      uint32
	XstatsSlave uint32
	Offload     uint32
}

// The full sub-mask of each selectable group, (1 << max) - 1, which ip sends
// as no sub-mask at all (ipstats_req_should_filter_at): LINK_XSTATS_TYPE_MAX
// is 2 and IFLA_OFFLOAD_XSTATS_MAX 3.
const (
	statsXstatsFullCst  = 1<<2 - 1
	statsOffloadFullCst = 1<<3 - 1
)

// BuildStatsRequest builds the RTM_GETSTATS `ip stats show` sends for a
// selection: a dump (NLM_F_DUMP, rtnl_statsdump_req_filter) for ifindex 0,
// else ipstats_show_one's get of one device, NLM_F_REQUEST alone. When a
// sub-mask is set and not full, an IFLA_STATS_GET_FILTERS nest carries
// each such sub-mask as a u32 at its group's id, in id order
// (ipstats_req_add_filters).
func BuildStatsRequest(ifindex uint32, f StatsFilter, seq uint32) ([]byte, error) {
	subs := []struct {
		group      uint16
		mask, full uint32
	}{
		{unix.IFLA_STATS_LINK_XSTATS, f.Xstats, statsXstatsFullCst},
		{unix.IFLA_STATS_LINK_XSTATS_SLAVE, f.XstatsSlave, statsXstatsFullCst},
		{unix.IFLA_STATS_LINK_OFFLOAD_XSTATS, f.Offload, statsOffloadFullCst},
	}
	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	var nest NestMark
	open := false
	for _, sub := range subs {
		if sub.mask == 0 || sub.mask == sub.full {
			continue
		}
		if !open {
			m, err := ab.BeginNest(unix.IFLA_STATS_GET_FILTERS | unix.NLA_F_NESTED)
			if err != nil {
				return nil, err
			}
			nest, open = m, true
		}
		if err := ab.PutU32(sub.group, sub.mask); err != nil {
			return nil, err
		}
	}
	var attrs []byte
	if open {
		if err := ab.EndNest(nest); err != nil {
			return nil, err
		}
		attrs = ab.Bytes()
	}
	hdr := ifStatsHdr(unix.AF_UNSPEC, ifindex, f.Mask)
	if ifindex == 0 {
		return BuildRequest(uint16(unix.RTM_GETSTATS), uint16(unix.NLM_F_DUMP), seq, hdr, attrs)
	}
	return BuildRequest(uint16(unix.RTM_GETSTATS), 0, seq, hdr, attrs)
}

// BuildDumpMulticastRequest builds the RTM_GETMULTICAST dump `ip maddress
// show` sends from iproute2 7.3.0 (rtnl_mcaddrdump_req, lib/libnetlink.c):
// an ifaddrmsg with ifa_family the caller's, ifa_index the device `dev`
// names or 0, and no attributes. ip sends one per family, AF_INET then
// AF_INET6, for a show of both.
func BuildDumpMulticastRequest(family uint8, ifindex uint32, seq uint32) []byte {
	hdr := make([]byte, IfAddrmsgSizeCst)
	hdr[0] = family
	binary.LittleEndian.PutUint32(hdr[4:8], ifindex)
	return BuildDumpRequest(uint16(unix.RTM_GETMULTICAST), seq, hdr)
}

// extMaskAttrs encodes a lone IFLA_EXT_MASK, or nothing at all for mask 0.
func extMaskAttrs(extMask uint32) ([]byte, error) {
	if extMask == 0 {
		return nil, nil
	}
	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := ab.PutU32(uint16(unix.IFLA_EXT_MASK), extMask); err != nil {
		return nil, err
	}
	return ab.Bytes(), nil
}

// linkNameAttrType is the attribute a by-name get names its device with, as
// ll_link_get and iplink_get choose it (lib/ll_map.c:294-297,
// ip/iplink.c:1503-1507): IFLA_IFNAME when check_ifname accepts the name, and
// IFLA_ALT_IFNAME otherwise, with no other check, so a 16-character name, one
// with a '/' or a space, "." and ".." all ask for an alternative name.
//
// check_ifname (lib/utils.c:844-858) is dev_valid_name without the ':' test,
// so "eth0:1" goes in IFLA_IFNAME, as ip sends it.
//
// Three names are refused: the empty name, which argv cannot carry to ip as
// a selector; a name with a NUL in it, which PutString would cut short
// (validIfName's extra rule); and a name of ALTIFNAMSIZ bytes or more, which
// no device can have. ip sends that last one and the kernel's policy refuses
// it, so ip reports no such device where goip reports the name; a kernel
// cannot have such a name, so no capture can tell the two apart.
func linkNameAttrType(name string) (uint16, error) {
	if name == "" || strings.IndexByte(name, 0) >= 0 || len(name) >= AltIfNameSizeCst {
		return 0, ErrBadIfName
	}
	if len(name) >= IfNameSizeCst || name == "." || name == ".." || strings.ContainsAny(name, "/ \t\n\v\f\r") {
		return uint16(unix.IFLA_ALT_IFNAME), nil
	}
	return uint16(unix.IFLA_IFNAME), nil
}

// BuildNameIsVrfRequest is name_is_vrf's request (ip/iplink_vrf.c:170-195):
// an RTM_GETLINK with ifi_family = preferred_family, no IFLA_EXT_MASK, and
// the name in IFLA_IFNAME whatever it is. Unlike ll_link_get it never falls
// back to IFLA_ALT_IFNAME, so a name validIfName refuses is an error here:
// the kernel refuses the IFLA_IFNAME too, and name_is_vrf reads any refusal
// as not a VRF.
func BuildNameIsVrfRequest(family uint8, name string, seq uint32) ([]byte, error) {
	if err := validIfName(name); err != nil {
		return nil, err
	}
	hdr := make([]byte, IfInfomsgSizeCst)
	hdr[0] = family
	var raw [reqAttrBufCst]byte
	ab := NewAttrBuilder(raw[:])
	if err := ab.PutString(uint16(unix.IFLA_IFNAME), name); err != nil {
		return nil, err
	}
	return BuildRequest(uint16(unix.RTM_GETLINK), 0, seq, hdr, ab.Bytes())
}

// validIfName applies the kernel's dev_valid_name rules to an IFLA_IFNAME
// selector, plus one rule the kernel cannot express.
//
// The kernel's version is:
//
//	bool dev_valid_name(const char *name) {
//		if (*name == '\0')                        return false;
//		if (strnlen(name, IFNAMSIZ) == IFNAMSIZ)  return false;
//		if (!strcmp(name, ".") || !strcmp(name, "..")) return false;
//		while (*name) {
//			if (*name == '/' || *name == ':' || isspace(*name)) return false;
//			name++;
//		}
//		return true;
//	}
//
// Note ':' as well as '/' — it is excluded because `ip` uses "dev:label"
// syntax for address labels, so a colon in a device name would make an
// argument ambiguous.
//
// # The extra rule: an embedded NUL is rejected
//
// dev_valid_name's loop stops at the first NUL because it reads a C string, so
// the kernel has no way to see anything after one. A Go string can hold one,
// and that difference is a real hazard rather than a theoretical one: PutString
// appends its own terminator, so "lo\x00extra" would go on the wire as
// `lo\0extra\0` and the kernel would read the name as "lo". The request would
// succeed and answer about a *different interface than the caller named*.
// Failing loudly is the only safe answer; silently addressing "lo" is worse
// than an error.
//
// iproute2 never meets this case, because its names come from argv and execve
// cannot pass an embedded NUL. A Go library can be called with anything.
//
// net/core/dev.c dev_valid_name
func validIfName(name string) error {
	if name == "" || len(name) >= IfNameSizeCst {
		return ErrBadIfName
	}
	if name == "." || name == ".." {
		return ErrBadIfName
	}
	if strings.ContainsAny(name, "/: \t\n\v\f\r") {
		return ErrBadIfName
	}
	if strings.IndexByte(name, 0) >= 0 {
		return ErrBadIfName
	}
	return nil
}
