package goip

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// nexthopSelectors is what ipnh_list_flush's loop leaves in filter
// (ip/ipnexthop.c), for show and flush.
type nexthopSelectors struct {
	dump xtcpnl.NexthopDumpFilter
	// proto is filter.proto, a 32-bit number: 0 filters nothing, and one past
	// 255 no nexthop has.
	proto uint32
	// id and idSet are `id N`, which ends the loop.
	id    uint32
	idSet bool
}

// runNexthop is do_ipnh restricted to the listing path (ip/ipnexthop.c:1437).
//
// Bare `ip nexthop` is ipnh_list_flush(0, NULL, IPNH_LIST) — the same dump as
// `show` with no filter (:1453-1454) — so an empty verb is the listing, not an
// error. add, replace and delete are nexthopModify, matched first as do_ipnh
// matches them; `get` and `bucket` are nexthopGet and runNexthopBucket, and
// `flush` between them is nexthopFlush.
//
// `id N` is a point GET (:1227); the selectors are parseNexthopShowArgs'.
func runNexthop(c *runCtx, args []string) error {
	if len(args) > 0 {
		v, ok := resolveVerb(nexthopVerbs, args[0])
		if !ok {
			return fmt.Errorf("nexthop %q: %w", args[0], ErrNotImplemented)
		}
		if v.kind != verbShow {
			if ok, err := writeOps.nexthop(c, v.name, args[1:]); ok {
				return err
			}
			switch v.name {
			case nexthopGetVerbCst:
				return nexthopGet(c, args[1:])
			case routeFlushVerbCst:
				return writeOps.nexthopFlush(c, args[1:])
			case nexthopBucketVerbCst:
				return runNexthopBucket(c, args[1:])
			}
			return fmt.Errorf("nexthop %q: %w", v.name, ErrNotImplemented)
		}
		args = args[1:]
	}
	svc := service.New(c.src, c.nextSeq)
	sel, err := parseNexthopShowArgs(args, nexthopLookups(c, svc))
	if err != nil {
		return err
	}
	if sel.idSet {
		return nexthopShowID(c, sel.id)
	}
	return nexthopShow(c, svc, sel)
}

// nexthopLookups is the loop's I/O: ll_name_to_index and name_is_vrf.
//
// name_is_vrf (ip/iplink_vrf.c:170) is not LinkByName: that is ll_link_get,
// whose 7.2.0 mask carries RTEXT_FILTER_NAME_ONLY, which a Linux 7.2+ kernel
// answers without IFLA_LINKINFO, so every VRF would read as not one.
func nexthopLookups(c *runCtx, svc *service.Service) addrLookups {
	return addrLookups{
		index: func(name string) (int32, error) { return nexthopNameToIndex(c, svc, name) },
		isVRF: func(name string) (bool, error) { return svc.IsVRF(c.family, name) },
	}
}

// parseNexthopShowArgs is ipnh_list_flush's selector loop, matches() but for
// `id`. A name is resolved as it is read, so the gets go out in argv order and
// ahead of a later argument's error. protocol takes a number, not a name.
func parseNexthopShowArgs(args []string, lk addrLookups) (nexthopSelectors, error) {
	var sel nexthopSelectors
	for i := 0; i < len(args); i++ {
		next, ok, err := nexthopDevArg(args, i, lk, &sel.dump.OIF, &sel.dump.Master)
		if err != nil {
			return sel, err
		}
		if ok {
			i = next
			continue
		}
		switch a := args[i]; {
		case matchesPrefix(a, "groups"):
			sel.dump.Groups = true
		case a == nhIDKeywordCst:
			if i, err = nextArg(args, i); err != nil {
				return sel, err
			}
			sel.id, err = parseNhID(args[i])
			sel.idSet = true
			return sel, err
		case matchesPrefix(a, protoKeywordCst):
			if i, err = nextArg(args, i); err != nil {
				return sel, err
			}
			if sel.proto, ok = getU32(args[i], 0); !ok {
				return sel, invargErr("invalid protocol value", args[i])
			}
		case matchesPrefix(a, "fdb"):
			sel.dump.Fdb = true
		case matchesPrefix(a, routeHelpKeywordCst):
			return sel, nexthopUsageErr()
		default:
			return sel, invargErr("", a)
		}
	}
	return sel, nil
}

// nexthopDevArg is the `dev`, `master` and `vrf` arms, which the nexthop and
// bucket loops share. ok is false when args[i] is none of them.
func nexthopDevArg(args []string, i int, lk addrLookups, oif, master *uint32) (next int, ok bool, err error) {
	a := args[i]
	target, missing := master, "Device does not exist\n"
	vrf := false
	switch {
	case matchesPrefix(a, devKeywordCst):
		target = oif
	case matchesPrefix(a, "master"):
	case matchesPrefix(a, vrfKeywordCst):
		vrf, missing = true, "VRF does not exist\n"
	default:
		return i, false, nil
	}
	if i, err = nextArg(args, i); err != nil {
		return i, true, err
	}
	if vrf {
		is, verr := lk.isVRF(args[i])
		if verr != nil {
			return i, true, verr
		}
		if !is {
			return i, true, invargErr("Invalid VRF\n", args[i])
		}
	}
	idx, err := lk.index(args[i])
	if err != nil {
		return i, true, err
	}
	if idx == 0 {
		return i, true, noSuchDevice(invargErr(missing, args[i]))
	}
	*target = uint32(idx)
	return i, true, nil
}

// nexthopShowID is `ip nexthop show id N` (ip/ipnexthop.c:1227 -> __ipnh_get_id):
// a single RTM_GETNEXTHOP carrying NHA_ID, rendered by the same print_nexthop as
// the dump. A group id renders its group line; a resilient group is declined.
// The get carries NHA_OP_FLAGS for -s's count, 0 without it.
func nexthopShowID(c *runCtx, id uint32) error {
	svc := service.New(c.src, c.nextSeq)
	nh, err := svc.NexthopByID(c.family, id, xtcpnl.NexthopOpFlags(c.showStats))
	if err != nil {
		return err
	}
	resolveEncapName(c, svc, nh.Encap)
	resolveIndexName(c, svc, nh.OIF)
	if c.json {
		// ip -j nexthop show id N keeps the dump's array wrapper around the one
		// object (ip_nexthop_id_json), so encode a one-element slice.
		view, verr := render.NexthopViewOf(xtcpnl.NexthopInfo(nh), c.detailed(), c.showStats, c.lltab)
		if verr != nil {
			return fmt.Errorf("nexthop id %d: %v: %w", nh.ID, verr, ErrNotImplemented)
		}
		return json.NewEncoder(c.out).Encode([]render.NexthopView{view})
	}
	line, rerr := render.NexthopText(xtcpnl.NexthopInfo(nh), c.detailed(), c.showStats, c.lltab)
	if rerr != nil {
		return fmt.Errorf("nexthop id %d: %v: %w", nh.ID, rerr, ErrNotImplemented)
	}
	if _, werr := fmt.Fprintln(c.out, line); werr != nil {
		return werr
	}
	return nil
}

// nexthopShow is ipnh_list_flush's dump-and-print: the RTM_GETNEXTHOP dump, then
// print_nexthop per object. nh_oif is resolved to a name the way
// print_rta_ifidx's ll_index_to_name does — a per-index link single-get on a
// cache miss (ip/iproute.c:443) during the render, so it follows the dump just as
// it does on the wire.
//
// The names in the filter are resolved by then: ipnexthop.c has no
// ll_init_map, so there is no link dump. protocol is a client-side filter over
// the reply, so it sends the bare dump and drops non-matching entries after
// render resolution.
func nexthopShow(c *runCtx, svc *service.Service, sel nexthopSelectors) error {
	// ipnh_get_op_flags: -s and -s -s ask for the group stats, last in the
	// dump's attributes.
	filter := sel.dump
	filter.OpFlags = xtcpnl.NexthopOpFlags(c.showStats)

	nhs, err := svc.NexthopsFiltered(c.family, filter)
	if err != nil {
		return err
	}
	for i := range nhs {
		resolveEncapName(c, svc, nhs[i].Encap)
		resolveIndexName(c, svc, nhs[i].OIF)
	}

	var views []render.NexthopView
	for i := range nhs {
		// Client-side protocol filter (print_cache_nexthop, ip/ipnexthop.c:815):
		// proto 0 is unspec and disables the filter, matching `if (filter.proto &&
		// ...)`.
		if sel.proto != 0 && uint32(nhs[i].Protocol) != sel.proto {
			continue
		}
		if c.json {
			view, verr := render.NexthopViewOf(xtcpnl.NexthopInfo(nhs[i]), c.detailed(), c.showStats, c.lltab)
			if verr != nil {
				return fmt.Errorf("nexthop id %d: %v: %w", nhs[i].ID, verr, ErrNotImplemented)
			}
			views = append(views, view)
			continue
		}
		line, rerr := render.NexthopText(xtcpnl.NexthopInfo(nhs[i]), c.detailed(), c.showStats, c.lltab)
		if rerr != nil {
			return fmt.Errorf("nexthop id %d: %v: %w", nhs[i].ID, rerr, ErrNotImplemented)
		}
		if _, werr := fmt.Fprintln(c.out, line); werr != nil {
			return werr
		}
	}
	if c.json {
		if views == nil {
			views = []render.NexthopView{}
		}
		return json.NewEncoder(c.out).Encode(views)
	}
	return nil
}

// nexthopNameToIndex is ll_name_to_index (lib/ll_map.c:354-372). A name the
// cache already holds as a primary name sends nothing, as ll_get_by_name
// matches only im->name; any other name sends ll_link_get, whose reply fills
// the cache. A name the kernel does not have is 0, but for ip's `if%u`.
func nexthopNameToIndex(c *runCtx, svc *service.Service, name string) (int32, error) {
	if idx := c.lltab.NameToIndex(name); idx != 0 && c.lltab.IndexToName(idx) == name {
		return idx, nil
	}
	resolved, err := svc.LinkByName(name)
	if err != nil {
		var errno unix.Errno
		if errors.As(err, &errno) {
			return cint.Int(llIdxA2N(name)), nil
		}
		return 0, fmt.Errorf("nexthop show: %w", err)
	}
	c.lltab.Fill([]xtcpnl.LinkInfo{xtcpnl.LinkInfo(resolved)})
	return resolved.Index, nil
}
