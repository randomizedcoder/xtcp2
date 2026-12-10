package goip

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/randomizedcoder/xtcp2/internal/goip/model"
	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// ErrNetconfUsage is a refusal ipnetconf.c ends with exit(-1), 255:
// usage() (`help`), an unknown command, and NEXT_ARG's incomplete_command.
var ErrNetconfUsage = errors.New("netconf")

// netconfUsageCst is usage()'s text (ip/ipnetconf.c:35).
const netconfUsageCst = "Usage: ip netconf show [ dev STRING ]"

// runNetconf is do_ipnetconf (ip/ipnetconf.c:233-249): show, lst and list
// by matches(), then help, and any other word "Command ... is unknown",
// exit(-1). A bare `ip netconf` is do_show(0, NULL) (:243).
func runNetconf(c *runCtx, args []string) error {
	if len(args) > 0 {
		v, ok := resolveVerb(netconfVerbs, args[0])
		switch {
		case ok && v.kind == verbShow:
		case ok && v.name == helpVerbCst:
			return fmt.Errorf("%w: %s", ErrNetconfUsage, netconfUsageCst)
		default:
			return fmt.Errorf("%w: Command %q is unknown, try \"ip netconf help\"", ErrNetconfUsage, args[0])
		}
		args = args[1:]
	}
	devs, incomplete := parseNetconfShowArgs(args)
	return netconfShow(c, devs, incomplete)
}

// parseNetconfShowArgs is do_show's argument loop (ip/ipnetconf.c:172-184).
// The sole keyword is `dev STRING`, strcmp'd, so it does not abbreviate;
// every other word is skipped (RN3 in docs/netlink/upstream/
// iproute2-rtnl-config-objects.md). It returns every dev's name in order,
// and NEXT_ARG's error when the last dev has none. The loop resolves each
// dev as it meets it, so an unknown one fails before a later dev or a
// trailing incomplete `dev` is looked at: netconfShow resolves them in this
// order before it returns incomplete, and the last one filters.
func parseNetconfShowArgs(args []string) (devs []string, incomplete error) {
	for i := 0; i < len(args); i++ {
		if args[i] != devKeywordCst {
			continue
		}
		var err error
		if i, err = nextArg(args, i); err != nil {
			return devs, fmt.Errorf("%w: %w", ErrNetconfUsage, err)
		}
		devs = append(devs, args[i])
	}
	return devs, nil
}

// netconfShow sends the requests `ip netconf show` sends — for a dev,
// ll_name_to_index's RTM_GETLINK by name on the still-empty cache
// (ip/ipnetconf.c:175), then ll_init_map's link dump (:186), then the netconf
// transaction — and renders the replies. iproute2's :188 branch chooses the form: an explicit family AND a dev
// is a point GET; a bare dev is a dump filtered to the ifindex client-side; a bare
// show dumps every family (AF_UNSPEC) and drops none.
func netconfShow(c *runCtx, devs []string, incomplete error) error {
	svc := service.New(c.src, c.nextSeq)

	// ll_name_to_index for each dev in turn, with 0 the "device does not
	// exist" answer (ip/ipnetconf.c:175-181) whatever the get failed on.
	// Resolved before ll_init_map, as iproute2 does, so each is a get by
	// name and not a lookup in the dump; a name already resolved comes from
	// ll_name_to_index's cache and sends nothing. The last dev filters.
	var dev string
	var devIdx int32
	resolvedIdx := map[string]int32{}
	for _, d := range devs {
		idx, seen := resolvedIdx[d]
		if !seen {
			resolved, lerr := svc.LinkByName(d)
			if lerr != nil {
				return noSuchDevice(fmt.Errorf("%w: Device %q does not exist", ErrInvalidArgument, d))
			}
			idx = resolved.Index
			resolvedIdx[d] = idx
		}
		dev, devIdx = d, idx
	}
	if incomplete != nil {
		return incomplete
	}

	links, err := svc.NetconfLinks()
	if err != nil {
		return err
	}
	decoded := make([]xtcpnl.LinkInfo, len(links))
	for i := range links {
		decoded[i] = xtcpnl.LinkInfo(links[i])
	}
	c.lltab.Fill(decoded)

	// ip/ipnetconf.c:188 picks the point get only when both an ifindex and an
	// explicit family are set; everything else is the dump path (with a
	// client-side ifindex filter when a dev was named).
	if dev != "" && c.family != unix.AF_UNSPEC {
		nc, gerr := svc.NetconfByIndex(c.family, devIdx)
		if gerr != nil {
			return gerr
		}
		// The point get prints with no new_json_obj (:195-199), so print_*
		// have no JSON writer and -j prints text: RN1 in
		// docs/netlink/upstream/iproute2-rtnl-config-objects.md.
		return netconfRenderText(c, []model.Netconf{nc})
	}

	records, err := svc.Netconfs(c.family)
	if err != nil {
		return err
	}
	kept := records[:0]
	for i := range records {
		ni := xtcpnl.NetconfInfo(records[i])
		// Client-side family drop (ip/ipnetconf.c:69-70) and ifindex drop
		// (:78-79). A bare show keeps every record (c.family AF_UNSPEC, no dev).
		if c.family != unix.AF_UNSPEC && c.family != ni.Family {
			continue
		}
		if dev != "" && (!ni.HasIfindex || ni.Ifindex != devIdx) {
			continue
		}
		kept = append(kept, records[i])
	}
	return netconfRender(c, kept)
}

// netconfRender builds the views and emits them. goip always emits a single JSON
// array, even when the (unreachable-here) old-kernel fallback would have run;
// iproute2's fallback emits two concatenated arrays — malformed JSON — which goip
// deliberately does not reproduce. Parity only ever runs on the modern capture
// kernel, where one AF_UNSPEC dump answers every family in one array.
func netconfRender(c *runCtx, records []model.Netconf) error {
	views := make([]render.NetconfView, 0, len(records))
	for i := range records {
		views = append(views, render.NetconfViewOf(xtcpnl.NetconfInfo(records[i]), c.lltab))
	}
	if c.json {
		return json.NewEncoder(c.out).Encode(views)
	}
	return netconfWriteText(c, views)
}

// netconfRenderText renders the records as text whatever -j says.
func netconfRenderText(c *runCtx, records []model.Netconf) error {
	views := make([]render.NetconfView, 0, len(records))
	for i := range records {
		views = append(views, render.NetconfViewOf(xtcpnl.NetconfInfo(records[i]), c.lltab))
	}
	return netconfWriteText(c, views)
}

// netconfWriteText prints each view's text line.
func netconfWriteText(c *runCtx, views []render.NetconfView) error {
	for i := range views {
		if _, err := fmt.Fprint(c.out, views[i].Text()); err != nil {
			return err
		}
	}
	return nil
}
