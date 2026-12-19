package goip

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// ErrNtableUsage is a refusal ipntable.c ends with exit(-1), 255: usage()
// (`help`), an unknown command, and lib/utils.c's invarg, duparg, missarg
// and NEXT_ARG's incomplete_command in either verb's loop.
var ErrNtableUsage = errors.New("ntable")

// ntableUsageCst is usage()'s text (ip/ipntable.c:34-45).
const ntableUsageCst = "Usage: ip ntable change name NAME [ dev DEV ]\n" +
	"        [ thresh1 VAL ] [ thresh2 VAL ] [ thresh3 VAL ] [ gc_int MSEC ]\n" +
	"        [ PARMS ]\n" +
	"Usage: ip ntable show [ dev DEV ] [ name NAME ]\n" +
	"PARMS := [ base_reachable MSEC ] [ retrans MSEC ] [ gc_stale MSEC ]\n" +
	"         [ delay_probe MSEC ] [ queue LEN ]\n" +
	"         [ app_probes VAL ] [ ucast_probes VAL ] [ mcast_probes VAL ]\n" +
	"         [ mcast_reprobes VAL ] [ anycast_delay MSEC ]\n" +
	"         [ proxy_delay MSEC ] [ proxy_queue LEN ]\n" +
	"         [ locktime MSEC ]"

// ntableNameKeyCst is both verbs' `name` keyword.
const ntableNameKeyCst = "name"

// ntableNoneDevCst is ipntable_show's `dev none`, NONE_DEV
// (ip/ipntable.c:26): only the tables' own parameter sets print.
const ntableNoneDevCst = -1

// ntableUsage marks err as one of ErrNtableUsage's refusals.
func ntableUsage(err error) error {
	return fmt.Errorf("%w: %w", ErrNtableUsage, err)
}

// ntableShowVerbs are the spellings do_ipntable accepts for the listing, in its
// order (ip/ipntable.c:693-695): show, lst, list. All three call ipntable_show,
// so the order is immaterial to the result; the abbreviations fall out of it (s
// -> show, l/li -> list, ls -> lst). change and chg, matched ahead of them,
// are ntableChange; help, after them, is usage().
var ntableShowVerbs = []string{showVerbCst, lstVerbCst, listVerbCst}

func runNTable(c *runCtx, args []string) error {
	if len(args) > 0 {
		switch v := args[0]; {
		case matchesPrefix(v, ntableChangeVerbCst) || matchesPrefix(v, ntableChgVerbCst):
			return writeOps.ntableChange(c, args[1:])
		case matchesAny(v, ntableShowVerbs):
		case matchesPrefix(v, helpVerbCst):
			return fmt.Errorf("%w: %s", ErrNtableUsage, ntableUsageCst)
		default:
			return fmt.Errorf("%w: Command %q is unknown, try \"ip ntable help\"", ErrNtableUsage, v)
		}
		args = args[1:]
	}
	// A bare `ip ntable` is a list (ip/ipntable.c:699-700, argc<1).
	return ntableShow(c, args)
}

// ntableFilter is ipntable_show's filter: a device index (NONE_DEV for
// `dev none`) and a table name, each 0 or "" for none.
type ntableFilter struct {
	index int32
	name  string
}

// parseNTableShowArgs is ipntable_show's loop (ip/ipntable.c:650-667): `dev`
// and `name` by strcmp, each NEXT_ARG; any other word is invarg "unknown".
// `dev` is ll_name_to_index over ll_init_map's cache, a link get by name on a
// miss; 0 is invarg. A repeated keyword overwrites.
//
// The loop is TWO passes: syntax first (every word is `dev` or `name` with a
// following value — no kernel data in any of those refusals), resolution
// second. One pass in ip's order would let a malformed word AFTER a `dev`
// filter pay that dev's link dump before the refusal — the review's P2 on
// the lazy-fill fix (fuzz corpus f8f4157973211533 pinned the first shape,
// `/i/nt/s/dev/lo/<junk>` the second): ip had already run ll_init_map
// before its loop in every case, so no ip-observable ordering moves — the
// refusals are simply free of netlink I/O at every position.
func parseNTableShowArgs(args []string, index func(string) (int32, error)) (ntableFilter, error) {
	var f ntableFilter
	// Pass 1: syntax only.
	type pair struct {
		dev   bool
		value string
	}
	pairs := make([]pair, 0, len(args)/2)
	for i := 0; i < len(args); i++ {
		key := args[i]
		if key != devKeywordCst && key != ntableNameKeyCst {
			return f, ntableUsage(invargErr("unknown", key))
		}
		var err error
		if i, err = nextArg(args, i); err != nil {
			return f, ntableUsage(err)
		}
		pairs = append(pairs, pair{dev: key == devKeywordCst, value: args[i]})
	}
	// Pass 2: resolution — the only step that needs the kernel.
	for _, p := range pairs {
		if !p.dev {
			f.name = p.value
			continue
		}
		if p.value == noneKeywordCst {
			f.index = ntableNoneDevCst
			continue
		}
		idx, err := index(p.value)
		if err != nil {
			return f, err
		}
		if idx == 0 {
			return f, ntableUsage(invargErr(`"DEV" is invalid`, p.value))
		}
		f.index = idx
	}
	return f, nil
}

// keeps is print_ntable's filter (ip/ipntable.c:558-578): a named table of
// another name is dropped; so, when it carries NDTA_PARMS, is a parameter
// set of another device than `dev`'s, or a table's own set (no
// NDTPA_IFINDEX) under a `dev` other than none. A message without
// NDTA_PARMS passes the dev filter.
func (f *ntableFilter) keeps(ti *xtcpnl.NeighTblInfo) bool {
	if f.name != "" && ti.HasName && ti.Name != f.name {
		return false
	}
	if !ti.HasParms || f.index == 0 {
		return true
	}
	if ti.Parms.HasIfindex {
		return f.index == ti.Parms.Ifindex
	}
	return f.index == ntableNoneDevCst
}

// ntableShow sends the requests `ip ntable show` sends — ll_init_map's link
// dump then the RTM_GETNEIGHTBL dump (ip/ipntable.c:685,668) — and renders the
// replies print_ntable keeps. The link dump fills the index cache a
// device-specific parameter set resolves its NDTPA_IFINDEX against, and that
// `dev` is looked up in; there is no family substitution, so a bare show
// asks AF_UNSPEC and every reply is printed.
//
// The cache fills LAZILY (fuzz campaign 2026-12-18, FuzzIPHandler corpus
// f8f4157973211533: `/i/nt/s/0` was a 400 that had already paid ll_init_map's
// round trip — iproute2's own order, but the goiphttp contract holds
// "rejections are cheap: a 400 sends nothing"): the argument parse runs
// first with an index resolver that fills the cache only when a `dev NAME`
// actually needs it, so the parse's own refusals (invarg "unknown", the
// missarg shapes — no kernel data in them) fire before any message. A `dev`
// lookup and every render still fill the cache, exactly as iproute2's
// unconditional ll_init_map did, so the answers do not move.
func ntableShow(c *runCtx, args []string) error {
	svc := service.New(c.src, c.nextSeq)

	linksFilled := false
	fillLinks := func() error {
		if linksFilled {
			return nil
		}
		linksFilled = true
		links, err := svc.NeighTableLinks()
		if err != nil {
			return err
		}
		decoded := make([]xtcpnl.LinkInfo, len(links))
		for i := range links {
			decoded[i] = xtcpnl.LinkInfo(links[i])
		}
		c.lltab.Fill(decoded)
		return nil
	}

	f, err := parseNTableShowArgs(args, func(name string) (int32, error) {
		if err := fillLinks(); err != nil {
			return 0, err
		}
		return llNameToIndex(c, name)
	})
	if err != nil {
		return err
	}
	if err := fillLinks(); err != nil {
		return err
	}

	tables, err := svc.NeighTables(c.family)
	if err != nil {
		return err
	}

	views := make([]render.NeighTblView, 0, len(tables))
	for i := range tables {
		ti := xtcpnl.NeighTblInfo(tables[i])
		// Client-side family drop (ip/ipntable.c:552): `preferred_family &&
		// preferred_family != ndtm_family`. A bare show has c.family AF_UNSPEC
		// and keeps every table.
		if c.family != unix.AF_UNSPEC && c.family != ti.Family {
			continue
		}
		if !f.keeps(&ti) {
			continue
		}
		views = append(views, render.NeighTblViewOf(ti, c.lltab, c.stats(), c.now))
	}

	if c.json {
		return json.NewEncoder(c.out).Encode(views)
	}
	for i := range views {
		if _, err := fmt.Fprint(c.out, views[i].Text()); err != nil {
			return err
		}
	}
	return nil
}
