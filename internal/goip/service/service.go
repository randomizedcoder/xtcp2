// Package service is the shared typed read layer between rtnetlink decoding
// and presentation.  It contains no argv, renderer, or protobuf knowledge.
package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip/model"
	"github.com/randomizedcoder/xtcp2/internal/goip/req"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// Source intentionally matches goip's historical one-method source.  Replay
// fixtures and the live socket can therefore drive this layer unchanged.
type Source interface {
	Dump(request []byte, msgType uint16) ([][]byte, error)
}

type TalkSource interface {
	Talk(request []byte, msgType uint16) ([]byte, error)
}

// ExchangeSource is a replay's request-matched single get: the answer the
// capture recorded to the first not yet replayed request of the same bytes
// (seq and pid aside), its type and body, both zero for an ACK, or the errno
// a refusal carried. ErrNoExchange means the capture holds no such request.
type ExchangeSource interface {
	RouteTalk(request []byte) (uint16, []byte, error)
}

// ErrNoExchange is ExchangeSource's miss: no recorded request matched.
var ErrNoExchange = errors.New("goip: no recorded exchange for the request")

// MsgDumpSource is the sibling AddressMsgs needs: each reply whole, its
// nlmsghdr included.
type MsgDumpSource interface {
	DumpMsgs(request []byte, msgType uint16) ([][]byte, error)
}

// ErrNoMsgDump is AddressMsgs on a source that cannot keep reply headers.
var ErrNoMsgDump = errors.New("goip: source cannot return whole replies")

type Service struct {
	src     Source
	nextSeq func() uint32
}

func New(src Source, nextSeq func() uint32) *Service { return &Service{src: src, nextSeq: nextSeq} }

func decode[T any](s *Service, request []byte, typ uint16, name string, parse func([]byte) (T, error)) ([]T, error) {
	bodies, err := s.src.Dump(request, typ)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(bodies))
	for _, body := range bodies {
		v, err := parse(body)
		if err != nil {
			return nil, fmt.Errorf("goip: decode %s: %w", name, err)
		}
		out = append(out, v)
	}
	return out, nil
}

// Links runs the `ip link show` dump.
//
// extMask is req.ExtMaskShow for a bare show and req.ExtMaskStats under `-s`.
// See those constants for why one byte is the whole request-side difference
// between the two commands, and why it is passed rather than inferred.
func (s *Service) Links(extMask uint32) ([]model.Link, error) {
	r, err := req.LinkShowDump(extMask, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build link dump request: %w", err)
	}
	return s.links(r)
}

// LinksFiltered is Links with `ip link show`'s selectors: the same dump
// carrying the master and kind (req.LinkShowDumpFilter). A kernel that knows
// the kind returns only its links; one that does not returns them all. Either
// way the caller filters the replies again, as print_linkinfo does.
func (s *Service) LinksFiltered(extMask uint32, lf req.AddrShowLinkFilter) ([]model.Link, error) {
	r, err := req.LinkShowDumpFilter(extMask, lf, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build link dump request: %w", err)
	}
	return s.links(r)
}

func (s *Service) links(r []byte) ([]model.Link, error) {
	v, err := decode(s, r, uint16(unix.RTM_NEWLINK), "RTM_NEWLINK", xtcpnl.ParseNewLink)
	if err != nil {
		return nil, err
	}
	out := make([]model.Link, len(v))
	for i := range v {
		out[i] = model.Link(v[i])
	}
	// Safe here, unlike in Routes: an RTM_GETLINK dump is already ifindex-
	// ordered, so SortLinks is a no-op against a kernel and only normalizes a
	// replay source that reordered the replies.
	model.SortLinks(out)
	return out, nil
}

// Vrfs runs `ip vrf show`'s dump: the kind-filtered RTM_GETLINK (req.VrfShowDump).
// The kernel ignores the kind filter and answers with the full link list, so this
// returns every decoded link in dump order; the caller selects the VRF devices
// (Kind == "vrf"), exactly as ipvrf_print filters client-side.
func (s *Service) Vrfs() ([]model.Link, error) {
	r, err := req.VrfShowDump(s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build vrf dump request: %w", err)
	}
	v, err := decode(s, r, uint16(unix.RTM_NEWLINK), "RTM_NEWLINK", xtcpnl.ParseNewLink)
	if err != nil {
		return nil, err
	}
	out := make([]model.Link, len(v))
	for i := range v {
		out[i] = model.Link(v[i])
	}
	// ipvrf_show prints in dump order; a kernel dump is already ifindex-ordered
	// and SortLinks only normalizes a reordered replay, matching Links.
	model.SortLinks(out)
	return out, nil
}

// linkNotFoundError is the dump fallback's miss: the request asked for a link
// the dump does not hold. It is a type rather than a fmt.Errorf so
// VrfTableByName can recognize it with errors.As and normalize it to the
// kernel's ENODEV — the fallback stands in for a get, whose miss the kernel
// answers ENODEV. Its text is linkFromGet's old one, unchanged for every
// other caller.
type linkNotFoundError struct{ selector string }

func (e *linkNotFoundError) Error() string {
	return fmt.Sprintf("goip: link %s not found", e.selector)
}

// IsLinkNotFound is whether err is the dump fallback's miss, which stands in
// for the kernel's ENODEV to a single-get.
func IsLinkNotFound(err error) bool {
	var miss *linkNotFoundError
	return errors.As(err, &miss)
}

// linkFromGet is the body every single-get link accessor shares: send the
// caller's request over Talk when the source can do single-gets, otherwise fall
// back to one dump plus exact filtering, and hold both answers to the same
// identity check.
//
// The three accessors below differ only in the request they build and in how
// they recognize the link they asked for, so the talk-or-fall-back spine lives
// here once. selector names what was asked for, and appears in both error
// messages; the reply's own name and index are reported alongside it, because a
// single-get that answers with the wrong link is a kernel- or replay-level
// surprise worth seeing in full.
func (s *Service) linkFromGet(request []byte, match func(model.Link) bool, selector string) (model.Link, error) {
	if talk, ok := s.src.(TalkSource); ok {
		body, err := talk.Talk(request, uint16(unix.RTM_NEWLINK))
		if err != nil {
			return model.Link{}, err
		}
		li, err := xtcpnl.ParseNewLink(body)
		if err != nil {
			return model.Link{}, fmt.Errorf("goip: decode RTM_NEWLINK: %w", err)
		}
		if !match(model.Link(li)) {
			return model.Link{}, fmt.Errorf("goip: link reply %q/%d does not match %s", li.Name, li.Index, selector)
		}
		return model.Link(li), nil
	}
	// ExtMaskShow unconditionally: this fallback stands in for a by-name or
	// by-index single-get, and `-s` does not reach the resolution path that
	// issues those (ll_link_get's mask is hardcoded, lib/ll_map.c:277).
	links, err := s.Links(req.ExtMaskShow)
	if err != nil {
		return model.Link{}, err
	}
	for i := range links {
		if match(links[i]) {
			return links[i], nil
		}
	}
	return model.Link{}, &linkNotFoundError{selector: selector}
}

// matchName is the name test both by-name accessors apply to a reply.
//
// Alternative names count: `ip link show dev altname` resolves through the same
// cache, so a reply carrying the requested string in IFLA_PROP_LIST is the link
// that was asked for even though IFLA_IFNAME says otherwise.
func matchName(name string) func(model.Link) bool {
	return func(l model.Link) bool { return l.Name == name || contains(l.AltNames, name) }
}

// LinkByName performs a kernel single-get when the source supports it. Replay
// and legacy dump-only sources fall back to one link dump plus exact filtering.
//
// This is ll_link_get(name, 0) (lib/ll_map.c:264), reached from
// ll_name_to_index on a cache miss (:354-372). Its reply is never printed: the
// caller wants the ifindex, and `ip link show dev NAME` throws the rest away
// and asks again (ip/ipaddress.c:2254, then :2293). See LinkShowDev.
func (s *Service) LinkByName(name string) (model.Link, error) {
	r, err := req.LinkShowByName(name, s.nextSeq())
	if err != nil {
		return model.Link{}, fmt.Errorf("goip: build link get request: %w", err)
	}
	return s.linkFromGet(r, matchName(name), fmt.Sprintf("%q", name))
}

// IsVRF is name_is_vrf (ip/iplink_vrf.c:170-222): a by-name get with no ext
// mask, true when the reply's IFLA_INFO_KIND is "vrf".
//
// iproute2 reads a failed talk as "not a vrf" (rtnl_talk_suppress_rtnl_errmsg
// < 0 returns 0), so a kernel errno is false here rather than an error. A
// failure that is not the kernel's answer, such as a closed socket, is still
// returned.
func (s *Service) IsVRF(family uint8, name string) (bool, error) {
	r, err := req.VrfCheckByName(family, name, s.nextSeq())
	if err != nil {
		return false, fmt.Errorf("goip: build vrf check request: %w", err)
	}
	l, err := s.linkFromGet(r, matchName(name), fmt.Sprintf("%q", name))
	if err != nil {
		var errno unix.Errno
		if errors.As(err, &errno) {
			return false, nil
		}
		return false, err
	}
	return l.Kind == "vrf", nil
}

// VRFTable is ipvrf_get_table as iproute_modify's `vrf NAME` uses it
// (ip/iplink_vrf.c:102-166): VrfTableByName's get, with the ladder `ip`
// applies to a refusal. A get of "default" refused with ENODEV is the main
// table, and any other kernel errno is 0, which the caller reports as not a
// VRF. Anything else, a build or decode error, is returned.
func (s *Service) VRFTable(family uint8, name string) (uint32, error) {
	table, err := s.VrfTableByName(family, name)
	var errno unix.Errno
	if err != nil && errors.As(err, &errno) {
		if errno == unix.ENODEV && name == "default" {
			return unix.RT_TABLE_MAIN, nil
		}
		return 0, nil
	}
	return table, err
}

// VrfTableByName performs ipvrf_get_table (ip/iplink_vrf.c:102-166): the
// one RTM_GETLINK by-name single-get behind `ip vrf show NAME`, answered with
// the device's VRF table id. family is preferred_family, which lands in the
// request's ifi_family byte and nothing else (the kernel resolves the name
// without consulting it, net/core/rtnetlink.c:4346-4353).
//
// The request is name_is_vrf's (req.VrfCheckByName; iplink_vrf.c:102-133 and
// :170-222 build the same bytes), byte-pinned over both corpora by
// TestVrfShowNameRequestIsNameIsVrf, and the spine is linkFromGet's. The
// outcome ladder follows IsVRF's precedent rather than `ip`'s swallow
// (decision 3, docs/netlink/vrf-show-name.md): a kernel errno is the answer
// and reaches the caller as-is, so the object can apply ipvrf_get_table's
// ENODEV rules; anything else — a build or decode error — propagates loudly.
// The one normalization is the dump fallback's miss, which becomes ENODEV
// (decision 2) so the object's `default` rule behaves the same under
// GOIP_REPLAY as live.
//
// A reply that is not a vrf device is (0, nil) — `ip`'s Invalid VRF, the
// object's to print. A vrf-kind reply with no IFLA_VRF_TABLE is also (0, nil):
// that is iplink_vrf.c:161-165's BUG line, unreachable on any kernel that
// creates vrf devices, and documented rather than printed (decision 1).
func (s *Service) VrfTableByName(family uint8, name string) (uint32, error) {
	r, err := req.VrfCheckByName(family, name, s.nextSeq())
	if err != nil {
		return 0, fmt.Errorf("goip: build vrf table request: %w", err)
	}
	l, err := s.linkFromGet(r, matchName(name), fmt.Sprintf("%q", name))
	if err != nil {
		var miss *linkNotFoundError
		if errors.As(err, &miss) {
			return 0, fmt.Errorf("goip: vrf table %q: %w", name, unix.ENODEV)
		}
		return 0, err
	}
	if l.Kind != "vrf" {
		return 0, nil
	}
	return l.VrfTable.Value, nil
}

// LinkShowDev performs iplink_get (ip/iplink.c:1497-1515), the second and last
// request `ip link show dev NAME` sends and the one whose reply print_linkinfo
// renders (ip/ipaddress.c:2293).
//
// It is not LinkByName with a different socket. The two requests carry the same
// two attributes in opposite orders and different ifi_family values, and
// pkg/nlparity compares requests for full byte equality — so sending either
// one's bytes twice is a divergence. req.LinkShowDev has the details.
//
// extMask follows `-s`, and this is the only one of the command's two
// requests that does — LinkByName above is hardcoded because ll_link_get is.
func (s *Service) LinkShowDev(name string, extMask uint32) (model.Link, error) {
	r, err := req.LinkShowDev(name, extMask, s.nextSeq())
	if err != nil {
		return model.Link{}, fmt.Errorf("goip: build link get request: %w", err)
	}
	if _, ok := s.src.(TalkSource); !ok {
		// The dump fallback's last match: a capture of `ip link show NAME`
		// holds two replies for the one link, ll_link_get's first (under
		// 7.2's name-only mask, the name and index alone, lib/ll_map.c)
		// and then iplink_get's, this get's, the one ip renders
		// (ip/iplink.c:1193-1211).
		links, err := s.Links(req.ExtMaskShow)
		if err != nil {
			return model.Link{}, err
		}
		match := matchName(name)
		for i := len(links) - 1; i >= 0; i-- {
			if match(links[i]) {
				return links[i], nil
			}
		}
		return model.Link{}, &linkNotFoundError{selector: fmt.Sprintf("%q", name)}
	}
	return s.linkFromGet(r, matchName(name), fmt.Sprintf("%q", name))
}

// LinkByIndex performs the index-addressed RTM_GETLINK used after iproute2's
// link-name cache has resolved a `dev NAME` selector.
func (s *Service) LinkByIndex(index int32) (model.Link, error) {
	r, err := req.LinkShowByIndex(index, s.nextSeq())
	if err != nil {
		return model.Link{}, fmt.Errorf("goip: build link get request: %w", err)
	}
	match := func(l model.Link) bool { return l.Index == index }
	return s.linkFromGet(r, match, fmt.Sprintf("index %d", index))
}

// LinkInfoData is what a tunnel parser's prefetch reads off its reply: the
// kind, the raw IFLA_INFO_DATA, and whether IFLA_LINKINFO and
// IFLA_INFO_DATA were there. AddrLen is IFLA_ADDRESS's length, which
// nl_get_ll_addr_len reads off the same get; HasAddress says it was there.
type LinkInfoData struct {
	Kind        string
	HasLinkInfo bool
	HasInfoData bool
	Data        []byte
	HasAddress  bool
	AddrLen     int
}

// LinkInfoDataByIndex is the get every tunnel parser but xfrm's sends before
// a set (ip/link_gre.c:69-201 and its siblings, iproute2 v7.2.0): RTM_GETLINK
// with NLM_F_REQUEST alone, ifi_family the preferred family, the device's
// index, and no attribute, 32 bytes. LinkByIndex's get carries
// IFLA_EXT_MASK, which this one doesn't. A kernel refusal is the talk's
// error; a reply too short for an ifinfomsg has neither nest. iplink_modify's
// address-length check (nl_get_ll_addr_len, ip/iplink.c:216) sends the same
// bytes.
func (s *Service) LinkInfoDataByIndex(family uint8, index int32) (LinkInfoData, error) {
	r, err := xtcpnl.BuildGetLinkByIndexRequest(family, index, 0, s.nextSeq())
	if err != nil {
		return LinkInfoData{}, fmt.Errorf("goip: build link get request: %w", err)
	}
	body, err := s.singleGet(r, uint16(unix.RTM_NEWLINK), "RTM_NEWLINK")
	if err != nil {
		return LinkInfoData{}, err
	}
	var d LinkInfoData
	if len(body) < xtcpnl.IfInfomsgSizeCst {
		return d, nil
	}
	// parse_rtattr keeps the last of a repeated attribute; the kernel
	// sends one of each.
	var nerr error
	err = xtcpnl.WalkRTAttrs(body[xtcpnl.IfInfomsgSizeCst:], func(atype uint16, val []byte) {
		switch atype &^ unix.NLA_F_NESTED {
		case unix.IFLA_ADDRESS:
			d.HasAddress, d.AddrLen = true, len(val)
		case unix.IFLA_LINKINFO:
			d.Kind, d.HasInfoData, d.Data = "", false, nil
			d.HasLinkInfo = true
			nerr = xtcpnl.WalkRTAttrsNested(val, func(itype uint16, ival []byte) {
				switch itype &^ unix.NLA_F_NESTED {
				case unix.IFLA_INFO_KIND:
					d.Kind = strings.TrimRight(string(ival), "\x00")
				case unix.IFLA_INFO_DATA:
					d.HasInfoData, d.Data = true, xtcpnl.CopyBytes(ival)
				}
			})
		}
	})
	if err == nil {
		err = nerr
	}
	if err != nil {
		return LinkInfoData{}, fmt.Errorf("goip: decode RTM_NEWLINK: %w", err)
	}
	return d, nil
}

func contains(v []string, want string) bool {
	for _, s := range v {
		if s == want {
			return true
		}
	}
	return false
}

// AddressSnapshot performs the link dump before the address dump, matching
// iproute2 and returning both typed collections from one application call.
//
// extMask is the caller's req.ExtMaskShow / req.ExtMaskStats choice, which is
// to say `-s`. It reaches the wire only for AF_UNSPEC and AF_PACKET; the
// family arm of req.AddrShowLinkDump drops it on purpose, and that function's
// doc has the derivation. The replies carry IFLA_STATS and IFLA_STATS64 under
// both the 0x01 mask and no mask at all, so what the caller renders is its own
// decision and not one it can read off this request.
func (s *Service) AddressSnapshot(family uint8, extMask uint32) ([]model.Link, []model.Address, error) {
	r, err := req.AddrShowLinkDump(family, extMask, s.nextSeq())
	if err != nil {
		return nil, nil, fmt.Errorf("goip: build addr link dump request: %w", err)
	}
	return s.addressSnapshot(r, family)
}

// AddressSnapshotFilter is AddressSnapshot with `ip address show`'s
// selectors, and with its two families kept apart.
//
// linkFamily is preferred_family, which ip_link_list passes to the link dump
// (ip/ipaddress.c:2104). addrFamily is filter.family, which ip_addr_list
// passes to the address dump (:2120) and which also decides whether that dump
// is sent at all. They differ after `to PREFIX`, which sets filter.family
// alone: `ip addr show to 192.0.2.0/24` sends an AF_UNSPEC link dump with its
// ext mask and an AF_INET address dump.
func (s *Service) AddressSnapshotFilter(linkFamily, addrFamily uint8, extMask uint32, lf req.AddrShowLinkFilter) ([]model.Link, []model.Address, error) {
	r, err := req.AddrShowLinkDumpFilter(linkFamily, extMask, lf, s.nextSeq())
	if err != nil {
		return nil, nil, fmt.Errorf("goip: build addr link dump request: %w", err)
	}
	return s.addressSnapshot(r, addrFamily)
}

func (s *Service) addressSnapshot(r []byte, family uint8) ([]model.Link, []model.Address, error) {
	ls, err := decode(s, r, uint16(unix.RTM_NEWLINK), "RTM_NEWLINK", xtcpnl.ParseNewLink)
	if err != nil {
		return nil, nil, err
	}
	links := make([]model.Link, len(ls))
	for i := range ls {
		links[i] = model.Link(ls[i])
	}
	var addrs []model.Address
	if family != unix.AF_PACKET {
		addrs, err = s.Addresses(family, 0)
		if err != nil {
			return nil, nil, err
		}
	}
	// Preserve link dump order for the CLI grouping; standalone address lists
	// use SortAddresses before pagination.
	return links, addrs, nil
}

// Addresses runs ip_addr_list (ip/ipaddress.c:2105-2118): the RTM_GETADDR dump
// that every `addr show` form ends with.
//
// ifindex is filter.ifindex — 0 for an unfiltered show, and the index a
// `dev NAME` selector resolved to otherwise. It is passed through to the
// request header rather than applied here, because that is where `ip` puts it;
// see req.AddrShowDump for why one builder serves both and for the socket
// option that decides whether the kernel acts on it.
//
// The replies are returned in dump order and NOT sorted, for the reason
// AddressSnapshot gives: the CLI groups them under links it prints in the
// kernel's own order, so imposing a canonical order here could only make the
// output differ from `ip`'s.
func (s *Service) Addresses(family uint8, ifindex uint32) ([]model.Address, error) {
	as, err := decode(s, req.AddrShowDump(family, ifindex, s.nextSeq()),
		uint16(unix.RTM_NEWADDR), "RTM_NEWADDR", xtcpnl.ParseNewAddr)
	if err != nil {
		return nil, err
	}
	out := make([]model.Address, len(as))
	for i := range as {
		out[i] = model.Address(as[i])
	}
	return out, nil
}

// AddressBodies is Addresses with the replies left undecoded: the bodies
// after each nlmsghdr, in dump order. `ip addr flush` copies each reply
// whole into its RTM_DELADDR (ip/ipaddress.c:1562-1566), so it needs every
// byte the kernel sent, not the fields a decoder keeps. Each round sends the
// same request Addresses does.
func (s *Service) AddressBodies(family uint8, ifindex uint32) ([][]byte, error) {
	return s.src.Dump(req.AddrShowDump(family, ifindex, s.nextSeq()), uint16(unix.RTM_NEWADDR))
}

// AddressMsgs is AddressBodies with each reply whole, header included: `ip
// addr save` writes the replies to its file verbatim (ip/ipaddress.c:1821),
// flags and all. A source without DumpMsgs is refused before anything is
// sent.
func (s *Service) AddressMsgs(family uint8, ifindex uint32) ([][]byte, error) {
	src, ok := s.src.(MsgDumpSource)
	if !ok {
		return nil, ErrNoMsgDump
	}
	return src.DumpMsgs(req.AddrShowDump(family, ifindex, s.nextSeq()), uint16(unix.RTM_NEWADDR))
}

// RestoreLinks is ll_init_map's link dump before `ip addr restore`'s or `ip
// route restore`'s first write. The replies are read and dropped:
// ll_remember_index fills an index cache restore never reads.
func (s *Service) RestoreLinks() error {
	r, err := req.AddrRestoreLinkDump(s.nextSeq())
	if err != nil {
		return fmt.Errorf("goip: build address restore link dump request: %w", err)
	}
	if _, err := s.src.Dump(r, uint16(unix.RTM_NEWLINK)); err != nil {
		return fmt.Errorf("goip: address restore link dump: %w", err)
	}
	return nil
}

// AddrLinkGet performs ipaddr_link_get (ip/ipaddress.c:2052-2083), the
// by-index single-get `ip addr show dev NAME` sends once ll_name_to_index has
// resolved the selector.
//
// It is not LinkByIndex. That one is ll_link_get's index arm and is
// structurally AF_UNSPEC; this one carries preferred_family, so `-4` and `-6`
// change its header where they cannot change ll_link_get's. Both appear in
// this one command, one byte apart, and pkg/nlparity compares requests for
// full byte equality. req.AddrShowLinkGet has the derivation.
func (s *Service) AddrLinkGet(family uint8, index int32, extMask uint32) (model.Link, error) {
	r, err := req.AddrShowLinkGet(family, index, extMask, s.nextSeq())
	if err != nil {
		return model.Link{}, fmt.Errorf("goip: build addr link get request: %w", err)
	}
	match := func(l model.Link) bool { return l.Index == index }
	return s.linkFromGet(r, match, fmt.Sprintf("index %d", index))
}

// Routes performs the RTM_GETROUTE dump behind `ip route show`, with
// iproute_dump_filter's two optional attributes applied: table (RT_TABLE_UNSPEC
// for none) and oif (0 for none), and its rtm_protocol (0 for none).
// req.RouteShowDump has the derivation, including why `iif` is deliberately
// absent from this signature.
func (s *Service) Routes(family, protocol uint8, table, oif uint32) ([]model.Route, error) {
	r, err := req.RouteShowDump(family, protocol, table, oif, s.nextSeq())
	if err != nil {
		return nil, err
	}
	v, err := decode(s, r, uint16(unix.RTM_NEWROUTE), "RTM_NEWROUTE", xtcpnl.ParseNewRoute)
	if err != nil {
		return nil, err
	}
	out := make([]model.Route, len(v))
	for i := range v {
		out[i] = model.Route(v[i])
	}
	// Deliberately NOT model.SortRoutes: `ip route show` prints the kernel's
	// dump order, and for routes the two orders differ. The committed
	// `table all` golden (pkg/xtcpnl/testdata/7_1_4/dumps/ip_route_table_all)
	// is grouped v4-main, v4-local, v6-main, v6-local — family first, table
	// second — because the dump walks fib_trie and then fib6 in turn. Sorting
	// keys on Table first, so it would interleave the two families' main
	// tables ahead of either local table and produce output `ip` never emits.
	//
	// SortRoutes is for callers that need a canonical order across sources
	// regardless of how the kernel happened to walk its tables. Rendering is
	// the opposite requirement, so this path leaves the order alone — the same
	// policy AddressSnapshot follows, and for the same reason.
	return out, nil
}

// RouteBodies is Routes undecoded: `ip route flush` copies each reply it
// matches whole into its RTM_DELROUTE (ip/iproute.c:803-818), so it needs
// every byte the kernel sent. Each round sends the request Routes does.
func (s *Service) RouteBodies(family, protocol uint8, table, oif uint32) ([][]byte, error) {
	r, err := req.RouteShowDump(family, protocol, table, oif, s.nextSeq())
	if err != nil {
		return nil, err
	}
	return s.src.Dump(r, uint16(unix.RTM_NEWROUTE))
}

// RouteMsgs is Routes with each reply whole, header included, undecoded:
// `ip route save` writes the replies its filter keeps verbatim
// (ip/iproute.c:1675-1697). The request is Routes'. A source without
// DumpMsgs is refused before anything is sent.
func (s *Service) RouteMsgs(family, protocol uint8, table, oif uint32) ([][]byte, error) {
	src, ok := s.src.(MsgDumpSource)
	if !ok {
		return nil, ErrNoMsgDump
	}
	r, err := req.RouteShowDump(family, protocol, table, oif, s.nextSeq())
	if err != nil {
		return nil, err
	}
	return src.DumpMsgs(r, uint16(unix.RTM_NEWROUTE))
}

// singleGet sends a single-get request and returns its one reply body of
// replyType, named replyName in its error. A kernel refusal is the talk's error. A dump-only replay source
// cannot run a get, so it replays the recorded replies of replyType, of which
// a single-get capture holds one, and answers with the first.
// exchangeGet is singleGet answered by an ExchangeSource's matched request
// when the source is one and recorded the request, else singleGet.
func (s *Service) exchangeGet(r []byte, replyType uint16, replyName string) ([]byte, error) {
	ex, ok := s.src.(ExchangeSource)
	if !ok {
		return s.singleGet(r, replyType, replyName)
	}
	typ, body, err := ex.RouteTalk(r)
	switch {
	case errors.Is(err, ErrNoExchange):
		return s.singleGet(r, replyType, replyName)
	case err != nil:
		return nil, err
	case typ != replyType:
		return nil, fmt.Errorf("goip: talk: reply type %d, want %s", typ, replyName)
	}
	return body, nil
}

func (s *Service) singleGet(r []byte, replyType uint16, replyName string) ([]byte, error) {
	if talk, ok := s.src.(TalkSource); ok {
		return talk.Talk(r, replyType)
	}
	bodies, err := s.src.Dump(r, replyType)
	if err != nil {
		return nil, err
	}
	if len(bodies) == 0 {
		return nil, fmt.Errorf("goip: no %s reply in the capture", replyName)
	}
	return bodies[0], nil
}

// RouteGet performs the RTM_GETROUTE single get behind `ip route get` and
// decodes its one RTM_NEWROUTE reply. A kernel refusal, `Network is
// unreachable`, comes back as the talk's error.
//
// A dump-only replay source answers through singleGet's fallback.
func (s *Service) RouteGet(g xtcpnl.RouteGet) (model.Route, error) {
	r, err := req.RouteGet(g, s.nextSeq())
	if err != nil {
		return model.Route{}, fmt.Errorf("goip: build route get request: %w", err)
	}
	body, err := s.singleGet(r, uint16(unix.RTM_NEWROUTE), "RTM_NEWROUTE")
	if err != nil {
		return model.Route{}, err
	}
	ri, err := xtcpnl.ParseNewRoute(body)
	if err != nil {
		return model.Route{}, fmt.Errorf("goip: decode RTM_NEWROUTE: %w", err)
	}
	return model.Route(ri), nil
}

// NexthopByID performs the RTM_GETNEXTHOP single-get `ip -d route show` sends
// for each distinct RTA_NH_ID (ipnh_cache_add). family is preferred_family.
//
// It mirrors linkFromGet's talk-or-fall-back spine: a live source does the
// kernel single-get, while a dump-only replay source dumps every RTM_NEWNEXTHOP
// and filters to the id — which works because the committed detail pcap records
// the one nexthop reply the capture's `ip -d route show` fetched. Either way the
// reply's own id is checked against the request, because a get that answers with
// a different nexthop is a kernel- or replay-level surprise worth seeing.
func (s *Service) NexthopByID(family uint8, id, opFlags uint32) (model.Nexthop, error) {
	r, err := req.NexthopGetByID(family, id, opFlags, s.nextSeq())
	if err != nil {
		return model.Nexthop{}, fmt.Errorf("goip: build nexthop get request: %w", err)
	}
	if talk, ok := s.src.(TalkSource); ok {
		body, terr := talk.Talk(r, uint16(unix.RTM_NEWNEXTHOP))
		if terr != nil {
			return model.Nexthop{}, terr
		}
		nh, perr := xtcpnl.ParseNewNexthop(body)
		if perr != nil {
			return model.Nexthop{}, fmt.Errorf("goip: decode RTM_NEWNEXTHOP: %w", perr)
		}
		if nh.ID != id {
			return model.Nexthop{}, fmt.Errorf("goip: nexthop reply id %d does not match requested %d", nh.ID, id)
		}
		return model.Nexthop(nh), nil
	}

	bodies, derr := s.src.Dump(r, uint16(unix.RTM_NEWNEXTHOP))
	if derr != nil {
		return model.Nexthop{}, derr
	}
	for _, body := range bodies {
		nh, perr := xtcpnl.ParseNewNexthop(body)
		if perr != nil {
			return model.Nexthop{}, fmt.Errorf("goip: decode RTM_NEWNEXTHOP: %w", perr)
		}
		if nh.ID == id {
			return model.Nexthop(nh), nil
		}
	}
	return model.Nexthop{}, fmt.Errorf("goip: no nexthop with id %d in the capture", id)
}

// Nexthops is the RTM_GETNEXTHOP dump behind `ip nexthop show`: every nexthop
// object the kernel walks, in dump order. family is preferred_family.
//
// It leaves the order alone for the same reason Routes does — `ip nexthop show`
// prints the kernel's walk, not a sorted view — and does not filter, because the
// bare command sends no selectors.
func (s *Service) Nexthops(family uint8) ([]model.Nexthop, error) {
	r, err := req.NexthopDump(family, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build nexthop dump request: %w", err)
	}
	v, err := decode(s, r, uint16(unix.RTM_NEWNEXTHOP), "RTM_NEWNEXTHOP", xtcpnl.ParseNewNexthop)
	if err != nil {
		return nil, err
	}
	out := make([]model.Nexthop, len(v))
	for i := range v {
		out[i] = model.Nexthop(v[i])
	}
	return out, nil
}

// NexthopBuckets is the RTM_GETNEXTHOPBUCKET dump behind `ip nexthop bucket
// show`, in the kernel's walk order. family is preferred_family.
func (s *Service) NexthopBuckets(family uint8, f xtcpnl.NexthopBucketDumpFilter) ([]model.NexthopBucket, error) {
	r, err := req.NexthopBucketDump(family, f, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build nexthop bucket dump request: %w", err)
	}
	v, err := decode(s, r, uint16(unix.RTM_NEWNEXTHOPBUCKET), "RTM_NEWNEXTHOPBUCKET", xtcpnl.ParseNexthopBucket)
	if err != nil {
		return nil, err
	}
	out := make([]model.NexthopBucket, len(v))
	for i := range v {
		out[i] = model.NexthopBucket(v[i])
	}
	return out, nil
}

// NexthopBucketGet performs `ip nexthop bucket get`'s RTM_GETNEXTHOPBUCKET
// single get and decodes the one RTM_NEWNEXTHOPBUCKET it answers with.
func (s *Service) NexthopBucketGet(family uint8, id uint32, index uint16) (model.NexthopBucket, error) {
	r, err := req.NexthopBucketGet(family, id, index, s.nextSeq())
	if err != nil {
		return model.NexthopBucket{}, fmt.Errorf("goip: build nexthop bucket get request: %w", err)
	}
	body, err := s.singleGet(r, uint16(unix.RTM_NEWNEXTHOPBUCKET), "RTM_NEWNEXTHOPBUCKET")
	if err != nil {
		return model.NexthopBucket{}, err
	}
	nb, err := xtcpnl.ParseNexthopBucket(body)
	if err != nil {
		return model.NexthopBucket{}, fmt.Errorf("goip: decode RTM_NEWNEXTHOPBUCKET: %w", err)
	}
	return model.NexthopBucket(nb), nil
}

// NexthopsFiltered is the wire-filtered RTM_GETNEXTHOP dump behind
// `ip nexthop show { dev | master | vrf | groups | fdb }`: the kernel narrows the
// set by the filter attrs, and the replies are decoded in dump order exactly as
// Nexthops does for the bare command. `protocol` is a client-side filter the
// caller applies after render, not part of this request.
func (s *Service) NexthopsFiltered(family uint8, f xtcpnl.NexthopDumpFilter) ([]model.Nexthop, error) {
	r, err := req.NexthopDumpFiltered(family, f, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build nexthop dump request: %w", err)
	}
	v, err := decode(s, r, uint16(unix.RTM_NEWNEXTHOP), "RTM_NEWNEXTHOP", xtcpnl.ParseNewNexthop)
	if err != nil {
		return nil, err
	}
	out := make([]model.Nexthop, len(v))
	for i := range v {
		out[i] = model.Nexthop(v[i])
	}
	return out, nil
}

// Neighbors is the RTM_GETNEIGH dump, optionally filtered to one interface and
// optionally asking for the proxy table instead of the neighbor table.
//
// ifindex 0 is the unfiltered form; see req.NeighShowDump for why the index
// travels as an NDA_IFINDEX attribute rather than in ndm_ifindex.
//
// ndmFlags is NTF_PROXY or zero. It is not a filter over these replies — it
// picks which table the kernel walks — so a caller cannot get the same answer
// by passing zero and discarding rows afterwards.
func (s *Service) Neighbors(family, ndmFlags uint8, ifindex uint32) ([]model.Neighbor, error) {
	r, err := req.NeighShowDump(family, ndmFlags, ifindex, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build neighbor dump request: %w", err)
	}
	v, err := decode(s, r, uint16(unix.RTM_NEWNEIGH), "RTM_NEWNEIGH", xtcpnl.ParseNeigh)
	if err != nil {
		return nil, err
	}
	out := make([]model.Neighbor, len(v))
	for i := range v {
		out[i] = model.Neighbor(v[i])
	}
	model.SortNeighbors(out)
	return out, nil
}

// NeighborBodies is Neighbors with the replies undecoded and in the
// kernel's order: `ip neigh flush` copies each reply it keeps whole into an
// RTM_DELNEIGH (ip/ipneigh.c:369-382). The request is Neighbors'.
func (s *Service) NeighborBodies(family, ndmFlags uint8, ifindex uint32) ([][]byte, error) {
	r, err := req.NeighShowDump(family, ndmFlags, ifindex, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build neighbor dump request: %w", err)
	}
	return s.src.Dump(r, uint16(unix.RTM_NEWNEIGH))
}

// NeighGet performs `ip neigh get`'s RTM_GETNEIGH single get and decodes the
// one RTM_NEWNEIGH it answers with. A kernel refusal (ENOENT for an entry it
// does not hold) is the talk's error.
func (s *Service) NeighGet(g xtcpnl.NeighGet) (model.Neighbor, error) {
	r, err := req.NeighGet(g, s.nextSeq())
	if err != nil {
		return model.Neighbor{}, fmt.Errorf("goip: build neighbor get request: %w", err)
	}
	body, err := s.singleGet(r, uint16(unix.RTM_NEWNEIGH), "RTM_NEWNEIGH")
	if err != nil {
		return model.Neighbor{}, err
	}
	n, err := xtcpnl.ParseNeigh(body)
	if err != nil {
		return model.Neighbor{}, fmt.Errorf("goip: decode RTM_NEWNEIGH: %w", err)
	}
	return model.Neighbor(n), nil
}

// NeighborLinks is ll_init_map's link dump (ip/ipneigh.c:597), which every
// `ip neigh show` sends before the neighbor dump whether or not a device was
// named.
//
// It is split out from the neighbor dump rather than paired with it because
// `dev NAME` is resolved BETWEEN the two, out of this dump's own replies —
// which is the whole reason the selector costs no extra transaction. A
// combined call would have to take the name and duplicate the index cache's
// lookup to do it.
func (s *Service) NeighborLinks() ([]model.Link, error) {
	r, err := req.NeighShowLinkDump(s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build neighbor link dump request: %w", err)
	}
	ls, err := decode(s, r, uint16(unix.RTM_NEWLINK), "RTM_NEWLINK", xtcpnl.ParseNewLink)
	if err != nil {
		return nil, err
	}
	links := make([]model.Link, len(ls))
	for i := range ls {
		links[i] = model.Link(ls[i])
	}
	return links, nil
}

// AddrLabelMsgs sends `ip addrlabel show`'s dump and returns each
// RTM_NEWADDRLABEL reply whole: `ip addrlabel flush` sends each back as an
// RTM_DELADDRLABEL.
func (s *Service) AddrLabelMsgs(family uint8) ([][]byte, error) {
	src, ok := s.src.(MsgDumpSource)
	if !ok {
		return nil, ErrNoMsgDump
	}
	return src.DumpMsgs(req.AddrLabelShowDump(family, s.nextSeq()), uint16(unix.RTM_NEWADDRLABEL))
}

// RuleMsgs sends `ip rule show`'s dump and returns each RTM_NEWRULE reply
// whole, its header as the kernel sent it: `ip rule save` writes them to its
// file, and `ip rule flush` sends each back as an RTM_DELRULE that keeps the
// reply's seq and port id.
func (s *Service) RuleMsgs(family uint8) ([][]byte, error) {
	src, ok := s.src.(MsgDumpSource)
	if !ok {
		return nil, ErrNoMsgDump
	}
	r, err := req.RuleShowDump(family, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build rule dump request: %w", err)
	}
	return src.DumpMsgs(r, uint16(unix.RTM_NEWRULE))
}

// Rules is `ip rule show`'s single dump.
//
// The shortest method in this file, and the shape is the point: no
// ll_init_map beforehand, no by-index side-gets afterwards, and no filtering
// argument, because iprule_list_flush_or_save applies every selector
// client-side. Compare Neighbors, whose caller must send NeighborLinks first,
// and Routes, whose replies can each cost a side-get to name an interface.
//
// The replies are left in wire order. The kernel's rule list is maintained in
// preference order, so that IS the order `ip` prints; see model.Rule for why
// there is no SortRules.
func (s *Service) Rules(family uint8) ([]model.Rule, error) {
	r, err := req.RuleShowDump(family, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build rule dump request: %w", err)
	}
	v, err := decode(s, r, uint16(unix.RTM_NEWRULE), "RTM_NEWRULE", xtcpnl.ParseRule)
	if err != nil {
		return nil, err
	}
	out := make([]model.Rule, len(v))
	for i := range v {
		out[i] = model.Rule(v[i])
	}
	return out, nil
}

// AddrLabels runs the `ip addrlabel show` dump (RTM_GETADDRLABEL). No sort: the
// kernel dump order is stable and iproute2 renders it as-is.
func (s *Service) AddrLabels(family uint8) ([]model.AddrLabel, error) {
	r := req.AddrLabelShowDump(family, s.nextSeq())
	v, err := decode(s, r, uint16(unix.RTM_NEWADDRLABEL), "RTM_NEWADDRLABEL", xtcpnl.ParseNewAddrLabel)
	if err != nil {
		return nil, err
	}
	out := make([]model.AddrLabel, len(v))
	for i := range v {
		out[i] = model.AddrLabel(v[i])
	}
	return out, nil
}

// LinkTokens runs `ip token list`'s AF_INET6 link dump (req.TokenShowDump).
func (s *Service) LinkTokens() ([]model.LinkToken, error) {
	v, err := decode(s, req.TokenShowDump(s.nextSeq()), uint16(unix.RTM_NEWLINK), "RTM_NEWLINK", xtcpnl.ParseLinkToken)
	if err != nil {
		return nil, err
	}
	out := make([]model.LinkToken, len(v))
	for i := range v {
		out[i] = model.LinkToken(v[i])
	}
	return out, nil
}

// NsidByFD is netns_id_from_name's RTM_GETNSID for one namespace file's
// descriptor: its one RTM_NEWNSID reply, or the kernel's refusal.
func (s *Service) NsidByFD(fd uint32) (model.Nsid, error) {
	r, err := req.NsidByFD(fd, s.nextSeq())
	if err != nil {
		return model.Nsid{}, fmt.Errorf("goip: build nsid request: %w", err)
	}
	return s.nsidGet(r)
}

// NsidGet is `ip netns list-id nsid N`'s RTM_GETNSID: its one RTM_NEWNSID
// reply, or the kernel's refusal.
func (s *Service) NsidGet(nsid, target int32, hasTarget bool) (model.Nsid, error) {
	r, err := req.NsidGet(nsid, target, hasTarget, s.nextSeq())
	if err != nil {
		return model.Nsid{}, fmt.Errorf("goip: build nsid request: %w", err)
	}
	return s.nsidGet(r)
}

// nsidGet is a single get's RTM_NEWNSID. A replay answers it by request
// first: ip's nsid gets go out on rtnsh, after netns_map_init's by-fd asks
// and ahead of netns_get_name's, so the capture's first RTM_NEWNSID is
// often another request's (ip/ipnetns.c get_netnsid_from_netnsid).
func (s *Service) nsidGet(r []byte) (model.Nsid, error) {
	body, err := s.exchangeGet(r, uint16(unix.RTM_NEWNSID), "RTM_NEWNSID")
	if err != nil {
		return model.Nsid{}, err
	}
	ni, err := xtcpnl.ParseNsid(body)
	if err != nil {
		return model.Nsid{}, fmt.Errorf("goip: decode RTM_NEWNSID: %w", err)
	}
	return model.Nsid(ni), nil
}

// Nsids is `ip netns list-id`'s RTM_GETNSID dump, in the kernel's order.
func (s *Service) Nsids(target int32, hasTarget bool) ([]model.Nsid, error) {
	r, err := req.NsidDump(target, hasTarget, s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build nsid dump: %w", err)
	}
	v, err := decode(s, r, uint16(unix.RTM_NEWNSID), "RTM_NEWNSID", xtcpnl.ParseNsid)
	if err != nil {
		return nil, err
	}
	out := make([]model.Nsid, len(v))
	for i := range v {
		out[i] = model.Nsid(v[i])
	}
	return out, nil
}

// NeighTableLinks is ll_init_map's link dump before the ntable dump
// (ip/ipntable.c:685), the NeighborLinks twin. It is split out so obj_ntable can
// Fill the index cache between the link dump and the table dump, which is how a
// device-specific parameter set's NDTPA_IFINDEX resolves with no extra request.
func (s *Service) NeighTableLinks() ([]model.Link, error) {
	r, err := req.NeighTblShowLinkDump(s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build ntable link dump request: %w", err)
	}
	ls, err := decode(s, r, uint16(unix.RTM_NEWLINK), "RTM_NEWLINK", xtcpnl.ParseNewLink)
	if err != nil {
		return nil, err
	}
	links := make([]model.Link, len(ls))
	for i := range ls {
		links[i] = model.Link(ls[i])
	}
	return links, nil
}

// NeighTables is `ip ntable show`'s dump. Like Rules it has no Sort companion:
// the kernel's table list is in a stable order, so wire order is render order.
func (s *Service) NeighTables(family uint8) ([]model.NeighTbl, error) {
	r := req.NeighTblShowDump(family, s.nextSeq())
	v, err := decode(s, r, uint16(unix.RTM_NEWNEIGHTBL), "RTM_NEWNEIGHTBL", xtcpnl.ParseNewNeighTbl)
	if err != nil {
		return nil, err
	}
	out := make([]model.NeighTbl, len(v))
	for i := range v {
		out[i] = model.NeighTbl(v[i])
	}
	return out, nil
}

// NetconfLinks is ll_init_map's link dump (ip/ipnetconf.c:186), called
// unconditionally before the netconf transaction, the NeighTableLinks twin. It is
// split out so obj_netconf can Fill the index cache between the link dump and the
// netconf dump, which is how NETCONFA_IFINDEX resolves to a name — and how a
// `dev NAME` selector resolves to an ifindex — with no extra request.
func (s *Service) NetconfLinks() ([]model.Link, error) {
	r, err := req.NetconfShowLinkDump(s.nextSeq())
	if err != nil {
		return nil, fmt.Errorf("goip: build netconf link dump request: %w", err)
	}
	ls, err := decode(s, r, uint16(unix.RTM_NEWLINK), "RTM_NEWLINK", xtcpnl.ParseNewLink)
	if err != nil {
		return nil, err
	}
	links := make([]model.Link, len(ls))
	for i := range ls {
		links[i] = model.Link(ls[i])
	}
	return links, nil
}

// Netconfs is `ip netconf show`'s dump. family is preferred_family: AF_UNSPEC for
// a bare show, which a modern kernel answers with every family (inet, inet6, and
// mpls if loaded) in one dump. Like NeighTables it does no sorting — wire order is
// render order.
//
// The two-pass fallback mirrors do_show's goto-dump loop (ip/ipnetconf.c:200-227):
// a kernel too old to dump AF_UNSPEC answers EOPNOTSUPP, so the request is retried
// as AF_INET and then AF_INET6 and the results concatenated. That path cannot run
// on a kernel new enough to dump AF_UNSPEC and is uncapturable here, so it is
// tested as a contract (a fake error-injecting Source), not claimed as
// capture-grounded. EOPNOTSUPP matches through the error chain because netlinkErr
// wraps syscall.Errno and NetlinkSource.Dump wraps it with %w.
func (s *Service) Netconfs(family uint8) ([]model.Netconf, error) {
	if family != unix.AF_UNSPEC {
		return s.netconfDump(family)
	}
	out, err := s.netconfDump(unix.AF_UNSPEC)
	if err == nil {
		return out, nil
	}
	if !errors.Is(err, unix.EOPNOTSUPP) {
		return nil, err
	}
	v4, err := s.netconfDump(unix.AF_INET)
	if err != nil {
		return nil, err
	}
	v6, err := s.netconfDump(unix.AF_INET6)
	if err != nil {
		return nil, err
	}
	return append(v4, v6...), nil
}

func (s *Service) netconfDump(family uint8) ([]model.Netconf, error) {
	r := req.NetconfShowDump(family, s.nextSeq())
	v, err := decode(s, r, uint16(unix.RTM_NEWNETCONF), "RTM_NEWNETCONF", xtcpnl.ParseNewNetconf)
	if err != nil {
		return nil, err
	}
	out := make([]model.Netconf, len(v))
	for i := range v {
		out[i] = model.Netconf(v[i])
	}
	return out, nil
}

// NetconfByIndex is the non-dump RTM_GETNETCONF point get `ip -4 netconf show dev
// X` sends (ip/ipnetconf.c:188-198). It mirrors NexthopByID's talk-or-fall-back
// spine: a live source does the kernel single-get, a dump-only replay source (no
// Talk) dumps every RTM_NEWNETCONF and filters to the ifindex — the committed
// dev4 pcap records the one reply the capture's point get fetched. The reply's own
// NETCONFA_IFINDEX is checked against the request.
func (s *Service) NetconfByIndex(family uint8, ifindex int32) (model.Netconf, error) {
	r, err := req.NetconfGetByIndex(family, ifindex, s.nextSeq())
	if err != nil {
		return model.Netconf{}, fmt.Errorf("goip: build netconf get request: %w", err)
	}
	if talk, ok := s.src.(TalkSource); ok {
		body, terr := talk.Talk(r, uint16(unix.RTM_NEWNETCONF))
		if terr != nil {
			return model.Netconf{}, terr
		}
		ni, perr := xtcpnl.ParseNewNetconf(body)
		if perr != nil {
			return model.Netconf{}, fmt.Errorf("goip: decode RTM_NEWNETCONF: %w", perr)
		}
		if !ni.HasIfindex || ni.Ifindex != ifindex {
			return model.Netconf{}, fmt.Errorf("goip: netconf reply ifindex %d does not match requested %d", ni.Ifindex, ifindex)
		}
		return model.Netconf(ni), nil
	}

	bodies, derr := s.src.Dump(r, uint16(unix.RTM_NEWNETCONF))
	if derr != nil {
		return model.Netconf{}, derr
	}
	for _, body := range bodies {
		ni, perr := xtcpnl.ParseNewNetconf(body)
		if perr != nil {
			return model.Netconf{}, fmt.Errorf("goip: decode RTM_NEWNETCONF: %w", perr)
		}
		if ni.HasIfindex && ni.Ifindex == ifindex {
			return model.Netconf(ni), nil
		}
	}
	return model.Netconf{}, fmt.Errorf("goip: no netconf record for ifindex %d in the capture", ifindex)
}

// IfStats is `ip stats show group link`'s dump. Unlike Netconfs it is a plain
// single dump: stats has no EOPNOTSUPP family fallback (the request is always
// PF_UNSPEC and the kernel answers every interface). It does no sorting — wire
// order (ifindex) is render order.
func (s *Service) IfStats() ([]model.IfStats, error) {
	r := req.StatsShowDump(s.nextSeq())
	v, err := decode(s, r, uint16(unix.RTM_NEWSTATS), "RTM_NEWSTATS", xtcpnl.ParseNewStats)
	if err != nil {
		return nil, err
	}
	out := make([]model.IfStats, len(v))
	for i := range v {
		out[i] = model.IfStats(v[i])
	}
	return out, nil
}

// IfStatsXstats is `ip stats show group xstats`'s dump: the same plain single
// dump as IfStats but requesting the link-xstats group (filter_mask 0x2). The
// decode is the same ParseNewStats, which descends the bridge vlan/mcast and
// bond 802.3ad bodies.
func (s *Service) IfStatsXstats() ([]model.IfStats, error) {
	return s.ifStatsDump(req.StatsShowXstatsDump(s.nextSeq()))
}

// IfStatsXstatsSlave is `ip stats show group xstats_slave`'s dump
// (filter_mask 0x4); ParseNewStats puts its bodies in IfStats.Slave.
func (s *Service) IfStatsXstatsSlave() ([]model.IfStats, error) {
	return s.ifStatsDump(req.StatsShowXstatsSlaveDump(s.nextSeq()))
}

// IfStatsAfSpec is `ip link afstats`'s dump (filter_mask 0x10);
// ParseNewStats lists each record's IFLA_STATS_AF_SPEC members.
func (s *Service) IfStatsAfSpec() ([]model.IfStats, error) {
	return s.ifStatsDump(req.LinkAfstatsDump(s.nextSeq()))
}

// ifStatsDump sends one RTM_GETSTATS dump request and decodes the replies.
func (s *Service) ifStatsDump(r []byte) ([]model.IfStats, error) {
	v, err := decode(s, r, uint16(unix.RTM_NEWSTATS), "RTM_NEWSTATS", xtcpnl.ParseNewStats)
	if err != nil {
		return nil, err
	}
	out := make([]model.IfStats, len(v))
	for i := range v {
		out[i] = model.IfStats(v[i])
	}
	return out, nil
}

// IfStatsByIndex is the non-dump RTM_GETSTATS point get `ip stats show group link
// dev X` sends (ip/ipstats.c:831-851). It mirrors NetconfByIndex's talk-or-fall-
// back spine: a live source does the kernel single-get, a dump-only replay source
// (no Talk) dumps every RTM_NEWSTATS and filters to the ifindex — the committed
// dev pcap records the one reply the capture's point get fetched.
func (s *Service) IfStatsByIndex(ifindex uint32) (model.IfStats, error) {
	return s.ifStatsGet(ifindex, req.StatsGetByIndex)
}

// IfStatsXstatsByIndex is `ip stats show dev X group xstats`'s point get
// (filter_mask 0x2), the same spine as IfStatsByIndex.
func (s *Service) IfStatsXstatsByIndex(ifindex uint32) (model.IfStats, error) {
	return s.ifStatsGet(ifindex, req.StatsGetXstatsByIndex)
}

// IfStatsXstatsSlaveByIndex is `ip stats show dev X group xstats_slave`'s
// point get (filter_mask 0x4); ParseNewStats puts its bodies in IfStats.Slave.
func (s *Service) IfStatsXstatsSlaveByIndex(ifindex uint32) (model.IfStats, error) {
	return s.ifStatsGet(ifindex, req.StatsGetXstatsSlaveByIndex)
}

// ifStatsGet builds one point get with build and fetches the record for
// ifindex: the kernel single-get on a live source, or a filtered dump on a
// replay source with no Talk.
func (s *Service) ifStatsGet(ifindex uint32, build func(ifindex, seq uint32) ([]byte, error)) (model.IfStats, error) {
	r, err := build(ifindex, s.nextSeq())
	if err != nil {
		return model.IfStats{}, fmt.Errorf("goip: build stats get request: %w", err)
	}
	if talk, ok := s.src.(TalkSource); ok {
		body, terr := talk.Talk(r, uint16(unix.RTM_NEWSTATS))
		if terr != nil {
			return model.IfStats{}, terr
		}
		si, perr := xtcpnl.ParseNewStats(body)
		if perr != nil {
			return model.IfStats{}, fmt.Errorf("goip: decode RTM_NEWSTATS: %w", perr)
		}
		if si.Ifindex != ifindex {
			return model.IfStats{}, fmt.Errorf("goip: stats reply ifindex %d does not match requested %d", si.Ifindex, ifindex)
		}
		return model.IfStats(si), nil
	}

	bodies, derr := s.src.Dump(r, uint16(unix.RTM_NEWSTATS))
	if derr != nil {
		return model.IfStats{}, derr
	}
	for _, body := range bodies {
		si, perr := xtcpnl.ParseNewStats(body)
		if perr != nil {
			return model.IfStats{}, fmt.Errorf("goip: decode RTM_NEWSTATS: %w", perr)
		}
		if si.Ifindex == ifindex {
			return model.IfStats(si), nil
		}
	}
	return model.IfStats{}, fmt.Errorf("goip: no stats record for ifindex %d in the capture", ifindex)
}
