package goip

import (
	"errors"
	"fmt"
	"math"

	"github.com/randomizedcoder/xtcp2/internal/goip/model"
	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// runRoute handles `ip route ...`: the write verbs (route_write.go) and the
// list verbs.
//
// do_iproute (ip/iproute.c:2418-2462) tests its verbs in a fixed order with
// matches(), and the order decides what an abbreviation means:
//
//	l    -> list,  because no earlier verb starts with 'l'
//	s    -> show,  because the list group precedes "save"
//	sa   -> save,  which is NOT show — "sa" is not a prefix of "show"
//	ls   -> lst,   the third spelling of list, and the only one "ls" matches
//
// The write verbs come first in that chain, add through delete, and none
// starts with 'l' or 's'. After them goip implements list/show/lst, then
// get (route_get.go), then flush (route_flush.go), then save, restore and
// showdump (route_save.go, route_restore.go), and rejects everything else
// with ErrNotImplemented. The chain's order is kept: `sh` is show, `f`
// flush, `res` restore (`r` is replace) and `showd` showdump. The rejection
// is a deliberate narrowing of iproute2's two outcomes — it says "command
// unknown" for a typo and runs the verb otherwise — into the one the parity
// harness can act on. A bare `ip route` with no verb is a list
// (ip/iproute.c:2420).
//
// Note that a selector without a verb, `ip route table all`, is an error in
// `ip` too: do_iproute matches "table" against no verb and exits. It arrives
// here as ErrNotImplemented rather than as an unknown command, which is the
// same collapsing.
func runRoute(c *runCtx, args []string) error {
	if len(args) > 0 {
		v, ok := resolveVerb(routeVerbs, args[0])
		if !ok {
			return fmt.Errorf("route %q: %w", args[0], ErrNotImplemented)
		}
		rest := args[1:]
		if v.kind != verbShow {
			if ok, err := writeOps.route(c, v.name, rest); ok {
				return err
			}
			if c.family == unix.AF_MPLS && v.name != routeGetVerbCst {
				return routeMplsUnserved(v.name)
			}
			switch v.name {
			case routeGetVerbCst:
				return routeGet(c, rest)
			case routeFlushVerbCst:
				return writeOps.routeFlush(c, rest)
			case routeSaveVerbCst:
				return routeSave(c, rest)
			case routeRestoreVerbCst:
				return writeOps.routeRestore(c, rest)
			case routeShowdumpVerbCst:
				return routeShowdump(c, rest)
			}
			return fmt.Errorf("route %q: %w", v.name, ErrNotImplemented)
		}
		args = rest
	}
	svc := service.New(c.src, c.nextSeq)
	sel, err := parseRouteShowArgs(args, c.family, routeVrfTable(c, svc))
	if err != nil {
		return err
	}
	return routeShow(c, svc, sel)
}

// routeMplsUnserved refuses a route verb goip does not run in AF_MPLS: all
// but the writes, get and show (goip-parity-next.md, NX3).
func routeMplsUnserved(verb string) error {
	return fmt.Errorf("route %s in family mpls: %w", verb, ErrNotImplemented)
}

// routeSelectors is the subset of iproute2's `struct filter` that
// `ip route show`, `flush` and `save` fill from argv.
//
// Dev is the device NAME, not an index, because that is as far as the parser
// can get: resolving it costs a netlink round trip (ll_name_to_index →
// ll_link_get) and iproute2 defers it until after the whole argument loop has
// run (ip/iproute.c:2002-2017). Deferring it here too is what keeps an
// argument error — an unknown selector, a missing value — from being reported
// only after a request has already gone out.
type routeSelectors struct {
	// ip6Tables is filter_nlmsg's ip6_multiple_tables, which a batch keeps
	// between lines; nil is a clear one.
	ip6Tables *bool

	// Table is filter.tb, defaulting to RT_TABLE_MAIN.
	Table uint32

	// Dev is iproute2's local `od`, the pending `dev`/`oif` name.
	Dev string

	// DevSet is `od != NULL`. It is a separate field rather than a
	// Dev != "" test because the two differ on `ip route show dev ""`, which
	// is a real command: `od` is non-NULL and empty, ll_name_to_index fails
	// all three of its lookups, and `ip` exits with `Cannot find device ""`
	// (ip/iproute.c:2008-2010, lib/ll_map.c:354-372). Collapsing the two
	// would turn that into a silent unfiltered dump.
	DevSet bool

	// Root and Match are filter.rdst and filter.mdst: `root PREFIX`,
	// `match PREFIX`, and `[exact] PREFIX`, which sets both
	// (ip/iproute.c:1977-1993). The zero value filters nothing.
	Root, Match dstPrefix

	// Protocol and ProtoMask are filter.protocol and
	// `filter.protocolmask == -1`, set by `proto PROTO` (:1880-1891).
	// `proto all` sets both back to zero, so it filters nothing and
	// undoes an earlier `proto`; the mask is a bool because the C mask is
	// only ever 0 or -1.
	Protocol  uint8
	ProtoMask bool

	// Cloned is filter.cloned: `cached`, `cloned` or `table cache`.
	Cloned bool

	// TypeMask is filter.typemask, a bit per RTN_* value; 0 filters nothing.
	// `type` sets one bit and `vrf` all but local and broadcast.
	TypeMask uint64

	Tos       uint8
	TosMask   bool
	Scope     uint8
	ScopeMask bool // `scope all` clears it

	// Iif and IifSet are the pending `iif` name, as Dev and DevSet are;
	// iif is its index, which routeDumpScope fills in.
	Iif    string
	IifSet bool
	iif    uint32

	Mark, Metric         uint32
	MarkMask, MetricMask bool

	// Realms and RealmsMask are filter.realm and its mask, whose halves are
	// cleared for a side `realms` leaves out.
	Realms, RealmsMask uint32

	// Via and PrefSrc are filter.rvia and filter.rprefsrc, which filter by
	// family alone when there is no length (`default`).
	Via, PrefSrc dstPrefix

	// SrcRoot and SrcMatch are filter.rsrc and filter.msrc, `from`'s.
	SrcRoot, SrcMatch dstPrefix
}

// dumpFilter is iproute_dump_filter: the selectors the kernel applies too.
func (sel *routeSelectors) dumpFilter(oif uint32) xtcpnl.RouteDumpFilter {
	f := xtcpnl.RouteDumpFilter{Protocol: sel.Protocol, Table: sel.Table, Oif: oif}
	if sel.Cloned {
		f.Flags = unix.RTM_F_CLONED
	}
	return f
}

// dstPrefix is the part of an inet_prefix filter_nlmsg reads for a
// destination filter, in a comparable form: the address zero-padded to the
// 16 bytes an IPv6 address needs.
//
// A filter is active when it has a family or PREFIXLEN_SPECIFIED
// (ip/iproute.c:221-237, :295-300). `default` without -4/-6 has no family
// but is specified; `all` and `any` without one have neither and filter
// nothing, exactly as in `ip`.
type dstPrefix struct {
	Family    uint8
	Data      [16]byte
	Bitlen    int
	Specified bool
}

// active is filter_nlmsg's `family || flags & PREFIXLEN_SPECIFIED`.
func (p *dstPrefix) active() bool {
	return p.Family != unix.AF_UNSPEC || p.Specified
}

// routeShowDstPrefix is get_prefix for a destination selector, in the
// family -4/-6 chose (dump_family before its promotion, ip/iproute.c:1820).
func routeShowDstPrefix(arg string, family uint8) (dstPrefix, error) {
	ip, err := routeGetPrefix(arg, family)
	if err != nil {
		return dstPrefix{}, err
	}
	d := dstPrefix{Family: ip.family, Bitlen: ip.bitlen, Specified: prefixlenSpecified(arg)}
	copy(d.Data[:], ip.data)
	return d, nil
}

// routeTableMainCst is filter.tb's default, set at ip/iproute.c:1835 before
// any argument is read. It is why `ip route show` shows one table and why no
// line of ip_route_main carries a `table` token.
const routeTableMainCst uint32 = unix.RT_TABLE_MAIN

// routeShow resolves the device selector if there is one, runs the dump,
// resolves the device names the replies reference, and renders.
//
// # The family promotion, which is not the same as the -4/-6 option
//
// `dump_family = preferred_family`, and then
// `if (dump_family == AF_UNSPEC && filter.tb) dump_family = AF_INET`
// (ip/iproute.c:2000-2001). So plain `ip route show` asks the kernel for
// AF_INET while `ip route show table all` asks for AF_UNSPEC and gets both
// families. The promotion applies ONLY to the request: the client-side family
// filter in routeFilter still uses preferred_family, which is still AF_UNSPEC,
// so it drops nothing.
//
// The promotion is decided by the TABLE alone, and `dev NAME` does not enter
// it — `ip route show dev goip0` is (AF_INET, 254, idx) and
// `ip route show table all dev goip0` is (AF_UNSPEC, 0, idx). That is a real
// consequence rather than a curiosity: the second form is the only way to see
// an interface's v6 routes from this command without `-6`.
//
// # Where the name resolution goes, and why it is before the dump
//
// iproute2 resolves `od` after the argument loop and before
// rtnl_routedump_req (:2002-2021), so the throwaway ll_link_get is
// transaction one and the dump is transaction two. The order is observable on
// the wire and the parity comparator compares positionally, so it is
// reproduced rather than reordered — even though nothing here would break if
// the dump went first.
//
// One consequence of ll_name_to_index that goip inherits: the resolution get
// fills the index cache, so the name is already known by render time. goip
// does not exploit that — resolveRouteNames skips the OIF index for a
// different reason, below — but a `dev NAME` route whose RTA_IIF happened to
// be the same interface would be answered from the cache in both tools.
func routeShow(c *runCtx, svc *service.Service, sel routeSelectors) error {
	dumpFamily, oif, err := routeDumpScope(c, svc, &sel)
	if err != nil {
		return err
	}
	routes, err := svc.Routes(dumpFamily, sel.dumpFilter(oif))
	if err != nil && !mainTableAbsent(err, sel.Table) {
		if c.json && errors.Is(err, unix.ENOENT) {
			// ip closes its JSON array on a failed dump too.
			return errors.Join(err, writeViews(c, []render.RouteView{}))
		}
		return err
	}
	routes = routeFilter(routes, c.family, sel.Table, oif, &sel)
	return renderRoutes(c, svc, routes, &sel, oif, routeRenderStrict)
}

// mainTableAbsent is save_route_errhndlr (ip/iproute.c:1807-1817), which
// list and save pass to the dump and flush does not: an NLMSG_DONE carrying
// ENOENT, a table the kernel does not have, is an empty dump when the table
// asked for is main, and an error for any other.
func mainTableAbsent(err error, table uint32) bool {
	return table == unix.RT_TABLE_MAIN && errors.Is(err, unix.ENOENT)
}

// routeDumpScope is what iproute_list_flush_or_save works out between the
// argument loop and the dump, for show and save alike: the dump family, with
// the promotion above, and the devices' indexes, resolved first: `iif`'s, into
// sel.iif, and then `dev`'s.
func routeDumpScope(c *runCtx, svc *service.Service, sel *routeSelectors) (dumpFamily uint8, oif uint32, err error) {
	sel.ip6Tables = &c.carry.ip6Tables
	dumpFamily = c.family
	if dumpFamily == unix.AF_UNSPEC && sel.Table != unix.RT_TABLE_UNSPEC {
		dumpFamily = unix.AF_INET
	}
	resolve := c.linkResolver(svc)
	index := func(name string) (uint32, error) {
		idx, rerr := resolve(name)
		if rerr == nil && idx == 0 {
			rerr = noSuchDeviceError{err: nodevErr(name)}
		}
		return uint32(idx), rerr
	}
	if sel.IifSet {
		if sel.iif, err = index(sel.Iif); err != nil {
			return 0, 0, err
		}
	}
	if sel.DevSet {
		if oif, err = index(sel.Dev); err != nil {
			return 0, 0, err
		}
	}
	return dumpFamily, oif, nil
}

type routeRenderMode uint8

const (
	routeRenderStrict routeRenderMode = iota
	routeRenderFlush
)

// renderRoutes is print_route over routes that passed the filter: the device
// names resolved, then each route's line, under -j the array. sel.Table,
// sel.ProtoMask and oif are filter.tb, filter.protocolmask and filter.oif,
// which decide the `table`, `proto` and `dev` tokens.
func renderRoutes(c *runCtx, svc *service.Service, routes []model.Route, sel *routeSelectors, oif uint32, mode routeRenderMode) error {
	resolveRouteNames(c, svc, routes, oif != 0, sel.IifSet)

	f := render.RouteShowFilter{
		Table:     sel.Table,
		OifMask:   oif != 0,
		ProtoMask: sel.ProtoMask,

		TosMask: sel.TosMask, ScopeMask: sel.ScopeMask, MetricMask: sel.MetricMask, IifMask: sel.IifSet,
		RealmsMask: sel.RealmsMask == math.MaxUint32,
		ViaBitlen:  sel.Via.Bitlen, PrefSrcBitlen: sel.PrefSrc.Bitlen,

		Details: c.detailed(),
		Stats:   c.stats(),
		Realms:  &render.Realms{Numeric: c.numeric},
	}
	views := make([]render.RouteView, 0, len(routes))
	for i := range routes {
		views = append(views, render.RouteViewOf(xtcpnl.RouteInfo(routes[i]), c.lltab, f))
	}
	if c.detailed() {
		if err := resolveRouteNexthops(c, svc, routes, views, mode); err != nil {
			return err
		}
	}
	return writeViews(c, views)
}

// resolveRouteNexthops is print_cache_nexthop_id (ip/iproute.c:1002): under -d,
// a route that carries RTA_NH_ID is expanded into the nexthop object the id
// names, which `ip` fetches with one live RTM_GETNEXTHOP single-get per DISTINCT
// id (ipnh_cache_add) and prints on the route's own `\n\tnh_info ` line. A bare
// `route show` prints `nhid %u` from the attribute alone and sends nothing
// (ip/iproute.c:859-861, outside the guard), which is why this runs only under
// -d and RouteViewOf renders the `nhid` token regardless.
//
// # The cache is reproduced, not optimized away
//
// ipnh_cache_add keys on the id, so a second route on the same nexthop sends no
// second get; seen[] does the same. The get runs AFTER resolveRouteNames'
// oif resolution, matching netlink_route_getroute_detail's order, and the
// nexthop's own NHA_OIF is resolved before it is named — a fresh index there
// costs its own link get, exactly as print_nexthop's ll_index_to_name would.
//
// render.NexthopInfoText declines a nexthop group because ip recursively
// expands its members. Show returns ErrNotImplemented. A flush preview keeps
// the raw nhid so unsupported detail cannot discard the delete batch.
func resolveRouteNexthops(c *runCtx, svc *service.Service, routes []model.Route, views []render.RouteView, mode routeRenderMode) error {
	if c.carry.nhInfo == nil {
		c.carry.nhInfo = map[uint32]nexthopInfo{}
	}
	seen := c.carry.nhInfo
	for i := range routes {
		id := routes[i].NhID
		if id == 0 {
			continue
		}
		got, ok := seen[id]
		if !ok {
			nh, err := svc.NexthopByID(c.family, id, xtcpnl.NexthopOpFlags(c.showStats))
			if err != nil {
				return err
			}
			resolveIndexName(c, svc, nh.OIF)
			got.text, err = render.NexthopInfoText(xtcpnl.NexthopInfo(nh), c.showStats, c.lltab)
			if err != nil && (mode != routeRenderFlush || !errors.Is(err, render.ErrNexthopGroup)) {
				return fmt.Errorf("-d on a route with nhid %d: %v: %w", id, err, ErrNotImplemented)
			}
			if err == nil {
				view, verr := render.NexthopViewOf(xtcpnl.NexthopInfo(nh), true, c.showStats, c.lltab)
				if verr != nil {
					return verr
				}
				got.view = &view
			}
			seen[id] = got
		}
		views[i].NhInfo, views[i].NhObject = got.text, got.view
	}
	return nil
}

// routeFilter is the part of filter_nlmsg (ip/iproute.c:176-366) that a `show`
// with no selectors other than `table` still applies. It is not redundant with
// the request: the kernel answers a table-filtered dump on a best-effort basis
// and `ip` re-checks every reply.
//
// Four rules, in source order because the second one depends on it:
//
//   - preferred_family, the -4/-6 option, drops a reply of the other family.
//     This is the UNPROMOTED family; see routeShow.
//   - ip6_multiple_tables is latched the first time an IPv6 route arrives
//     carrying a table other than main, and it changes how the table filter is
//     applied to every IPv6 route AFTER it. The ordering dependence is real
//     and is reproduced rather than tidied: on a kernel without
//     CONFIG_IPV6_MULTIPLE_TABLES the v6 tables do not exist, so `ip` emulates
//     `table local` and `table main` by route type and refuses every other
//     table outright.
//   - a cloned route is dropped, unless `cached` was given, which drops every
//     other. `filter.cloned == !(rtm_flags & RTM_F_CLONED)` reads backwards.
//   - protocol, when `proto` was given: `(filter.protocol ^ rtm_protocol) &
//     filter.protocolmask` (:212), right after the table block. The kernel
//     filters a nonzero rtm_protocol on the dump side as well; this is the
//     re-check, and the one a replay source relies on.
//   - oif, when a `dev`/`oif` selector was given. See routeMatchesOif for the
//     one shape this does NOT drop.
func routeFilter(in []model.Route, preferredFamily uint8, table, oif uint32, dst *routeSelectors) []model.Route {
	keep := routeKeep(in, preferredFamily, table, oif, dst)
	out := make([]model.Route, 0, len(in))
	for i := range in {
		if keep[i] {
			out = append(out, in[i])
		}
	}
	return out
}

// routeKeep is routeFilter's verdict per route, in order, for a caller that
// keeps something other than the decoded route: save writes the reply whole.
func routeKeep(in []model.Route, preferredFamily uint8, table, oif uint32, dst *routeSelectors) []bool {
	keep := make([]bool, len(in))
	ip6Tables := dst.ip6Tables
	if ip6Tables == nil {
		ip6Tables = new(bool)
	}
	for i := range in {
		r := &in[i]
		if preferredFamily != unix.AF_UNSPEC && r.Family != preferredFamily {
			continue
		}
		if r.Family == unix.AF_INET6 && r.Table != unix.RT_TABLE_MAIN {
			*ip6Tables = true
		}
		if dst.Cloned != (r.Flags&unix.RTM_F_CLONED != 0) {
			continue
		}
		if r.Family == unix.AF_INET6 && !*ip6Tables {
			if table != unix.RT_TABLE_UNSPEC {
				switch table {
				case unix.RT_TABLE_LOCAL:
					if r.Type != unix.RTN_LOCAL {
						continue
					}
				case unix.RT_TABLE_MAIN:
					if r.Type == unix.RTN_LOCAL {
						continue
					}
				default:
					continue
				}
			}
		} else if table != unix.RT_TABLE_UNSPEC && table != r.Table {
			continue
		}
		if !dst.keep(r) {
			continue
		}
		// After the table block, not before it: the oif test sits at
		// ip/iproute.c:331, downstream of the ip6_multiple_tables latch at
		// :191. A route dropped here has already had its chance to set the
		// latch, and moving the test earlier would change how every LATER
		// IPv6 route is filtered.
		if oif != 0 && !routeMatchesOif(r, oif) {
			continue
		}
		keep[i] = true
	}
	return keep
}

// routeMatchesDst is filter_nlmsg's rdst and mdst arms (ip/iproute.c:221-237,
// :295-300): `root` keeps routes at least as long as the prefix and inside
// it, `match` keeps routes no longer than the prefix that contain it, and
// `exact` is both, so only the prefix itself.
//
// The route's address is RTA_DST's first (dst_len+7)/8 bytes over zeros, as
// filter_nlmsg copies it; a family-less filter (`default` without -4/-6)
// compares lengths and bits without a family test.
func routeMatchesDst(r *model.Route, root, match *dstPrefix) bool {
	return routePrefixKeeps(r.Family, r.Dst, r.DstLen, root, match)
}

// routePrefixKeeps is routeMatchesDst on either prefix of a route: the
// destination, or for `from` the source.
func routePrefixKeeps(family uint8, addr []byte, plen uint8, root, match *dstPrefix) bool {
	if root.active() && (root.Family != unix.AF_UNSPEC && family != root.Family || root.Bitlen > int(plen)) {
		return false
	}
	if match.active() && (match.Family != unix.AF_UNSPEC && family != match.Family ||
		match.Bitlen >= 0 && match.Bitlen < int(plen)) {
		return false
	}
	var a [16]byte
	copy(a[:], addr[:min(len(addr), (int(plen)+7)/8)])
	return (!root.active() || inetAddrMatch(&a, &root.Data, root.Bitlen)) &&
		(!match.active() || inetAddrMatch(&a, &match.Data, int(plen)))
}

// inetAddrMatch is inet_addr_match == 0 (lib/utils.c:938-964): the first
// bits of a and b agree. bits is clamped to the 128 an address can have; a
// dst_len past it is no valid route's.
func inetAddrMatch(a, b *[16]byte, bits int) bool {
	bits = min(max(bits, 0), 8*len(a))
	whole, rest := bits/8, bits%8
	if string(a[:whole]) != string(b[:whole]) {
		return false
	}
	if rest != 0 {
		mask := byte(0xff << (8 - rest))
		if (a[whole]^b[whole])&mask != 0 {
			return false
		}
	}
	return true
}

// routeMatchesOif is filter_nlmsg's oif arm (ip/iproute.c:331-341) plus
// filter_multipath (:158-174).
//
// # The shape it does not drop, which is the whole reason this is a function
//
// C's test is an if/else-if over two attributes:
//
//	if (tb[RTA_OIF])            { drop unless it matches }
//	else if (tb[RTA_MULTIPATH]) { drop unless some nexthop matches }
//
// A route with NEITHER — a blackhole, an unreachable, a prohibit, or a
// nexthop-object route carrying only RTA_NH_ID — matches no arm and therefore
// SURVIVES. `ip route show dev goip0` lists every blackhole route on the host
// alongside goip0's, and that is not a bug in iproute2 to be tidied away: the
// kernel applies RTA_OIF on the dump side too, so on a strict socket those
// replies do not arrive in the first place and the client-side arm never sees
// them. Reproducing the fall-through matters because goip's render tests feed
// this function a pcap directly, with no kernel in between.
//
// # Why the xor-and-mask is spelled as equality here
//
// C writes `(oif ^ filter.oif) & filter.oifmask` because oifmask is either 0
// or -1 and the same expression serves both. goip carries the mask as the
// oif != 0 test at the call site, so the surviving comparison is a plain
// equality — which is what the C reduces to when the mask is all-ones, the
// only value `dev NAME` can produce (:2015-2016).
func routeMatchesOif(r *model.Route, oif uint32) bool {
	if r.Oif != 0 {
		return r.Oif == oif
	}
	if len(r.Multipath) > 0 {
		for i := range r.Multipath {
			if uint32(r.Multipath[i].Ifindex) == oif {
				return true
			}
		}
		return false
	}
	return true
}

// resolveRouteNames fills the index cache the way `ip route show` fills it:
// lazily, one RTM_GETLINK single-get per index it has never seen.
//
// # Why this is not an up-front link dump, which would be simpler
//
// Because `ip route show` does not send one. iproute_list_flush_or_save
// (ip/iproute.c:1818) never calls ll_init_map — unlike `ip neigh show`, which
// does — and every name in the output is resolved during printing by
// ll_index_to_name, which on a cache miss calls ll_link_get(NULL, idx)
// (lib/ll_map.c:320,264). A dump instead of a get would keep the transaction
// COUNT plausible while sending nlmsg_flags 0x0301 and ifi_family AF_PACKET
// where `ip` sends 0x0001 and an ifi_index: identical output, and an L2
// request-equality failure. That is the assertion this command exists to
// exercise, so shortcutting it would defeat the point of implementing it.
//
// # Resolving up front rather than mid-render, and why the wire is unchanged
//
// The walk below is in print order — RTA_OIF, then RTA_IIF, then each
// multipath nexthop, for each route in dump order — which is exactly the order
// print_route asks for a name (ip/iproute.c:897, 986, 744). Netlink sees the
// same messages in the same sequence; only the interleaving with stdout
// differs, and stdout is not on the socket. Doing it here keeps the renderer a
// pure function of its inputs, which is what lets render/route_test.go run
// against a pcap with no service at all.
//
// # One divergence, documented rather than fixed
//
//   - **One socket, not one per lookup.** ll_link_get opens a fresh
//     rtnl_handle per call (lib/ll_map.c:280), so each of `ip`'s side-gets has
//     its own portid and its own time(NULL) seq seed; goip reuses its socket.
//     nlmon mirrors datagrams, not sockets, and the comparator normalizes
//     nlmsg_pid, so this is invisible on the wire — and goip's reused sequence
//     counter actually segments the transactions more cleanly than `ip`, whose
//     two sockets seeded in the same second collide.
//
// A failed get is not cached, and that is also iproute2's behavior: when
// ll_link_get returns something other than the index it asked for,
// ll_index_to_name falls through to if_indextoname and then to `if%u` without
// remembering anything (lib/ll_map.c:321-327). So a second route on a
// vanished index sends a second get. Reproducing the retry matters more than
// saving it, because the retry is what a parity capture would show.
//
// # oifMask suppresses the RTA_OIF walk, and it is the render that decides
//
// `dev NAME` makes `ip` print no `dev` token at all: print_route's call is
// guarded by `if (tb[RTA_OIF] && filter.oifmask != -1)` (ip/iproute.c:900),
// because the device is already in the command line. print_rta_ifidx is the
// only thing that would have called ll_index_to_name for that index, so the
// suppressed token suppresses the netlink transaction with it — a RENDER
// decision that is visible on the wire. `route show dev NAME` is therefore
// two transactions where the bare form is one plus one per distinct index,
// and it gets SHORTER as the interface gets busier.
//
// Two things the guard does not reach, and both are deliberate:
//
//   - RTA_IIF has the mirror-image guard at :984 keyed on filter.iifmask, not
//     oifmask, so a `dev NAME` route that also carries RTA_IIF still resolves
//     it, unless `iif` was given too.
//   - the multipath nexthops at :743 and :751 call ll_index_to_name with no
//     guard at all. A multipath route surviving an oif filter prints — and
//     resolves — every one of its nexthop devices, including the one named on
//     the command line. The gated topology has exactly one such route, and
//     the committed ip_route_dev sidecar shows the result: `dev goip0` on
//     none of the main lines and on both nexthops of 203.0.113.0/24.
func resolveRouteNames(c *runCtx, svc *service.Service, routes []model.Route, oifMask, iifMask bool) {
	for i := range routes {
		r := &routes[i]
		resolveEncapName(c, svc, r.Encap)
		if !oifMask {
			resolveIndexName(c, svc, int32(r.Oif))
		}
		if !iifMask {
			resolveIndexName(c, svc, int32(r.Iif))
		}
		for j := range r.Multipath {
			resolveEncapName(c, svc, r.Multipath[j].Encap)
			resolveIndexName(c, svc, r.Multipath[j].Ifindex)
		}
	}
}

// resolveEncapName is lwt_print_encap's ll_index_to_name calls: an xfrm
// encap's link_dev, or a seg6local encap's iif then oif. print_route prints the encap before the dev
// (ip/iproute.c:887, :900), and print_rta_multipath a hop's before the
// hop's dev (:727, :744), as print_nexthop does (ip/ipnexthop.c:571, :580),
// so each caller resolves it first.
func resolveEncapName(c *runCtx, svc *service.Service, e *xtcpnl.RouteEncap) {
	for _, idx := range encapNameIndexes(e) {
		resolveIndexName(c, svc, idx)
	}
}

// encapNameIndexes is the ifindexes lwt_print_encap names, in the order it
// asks for them; print_encap_seg6local returns before both without the
// action.
func encapNameIndexes(e *xtcpnl.RouteEncap) []int32 {
	var idx []int32
	switch {
	case e == nil:
	case e.Xfrm != nil && e.Xfrm.HasLink:
		idx = append(idx, int32(e.Xfrm.Link))
	case e.Seg6Local != nil && e.Seg6Local.HasAction:
		if e.Seg6Local.HasIIF {
			idx = append(idx, int32(e.Seg6Local.IIF))
		}
		if e.Seg6Local.HasOIF {
			idx = append(idx, int32(e.Seg6Local.OIF))
		}
	}
	return idx
}

// resolveIndexName is ll_index_to_name's cache-miss path. Index 0 is not a
// device — ll_index_to_name answers "*" for it without asking the kernel — and
// a cached index is answered from the cache.
//
// It lives in this file because `route show` is the command built around it,
// but it is not route-specific: linkShowDev calls it for the IFLA_MASTER and
// IFLA_LINK indexes print_linkinfo resolves the same way.
func resolveIndexName(c *runCtx, svc *service.Service, idx int32) {
	if idx == 0 || c.lltab.Cached(idx) {
		return
	}
	link, err := svc.LinkByIndex(idx)
	if err != nil {
		// See the doc comment above: nothing is cached, and IndexToName's
		// `if%u` fallback renders the token.
		return
	}
	c.lltab.Fill([]xtcpnl.LinkInfo{xtcpnl.LinkInfo(link)})
}
