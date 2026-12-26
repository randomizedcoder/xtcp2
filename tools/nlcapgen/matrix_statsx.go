package main

// `-s -s`, and what flush prints under it (workbench breadth W19), a named
// family as in matrix_outm.go. The corner rows pin the leads in
// docs/netlink/upstream/iproute2-oneline.md (OL8). Counters above zero are
// goip unit tests, as no two boots count the same.

const statsxRoutes = selxAddrs + " && ip route add 10.10.0.0/16 via 10.0.0.1 table 5" +
	" && ip route add 10.12.0.0/16 dev d1 scope link table 5 && ip route add blackhole 10.13.0.0/16 table 5" +
	" && ip route add 10.14.0.0/16 table 5 nexthop via 10.0.0.1 nexthop via 10.0.1.1" +
	" && ip -6 route add 2001:db8:a::/48 via 2001:db8::1 table 5"

// statsxNexthops has a hash-threshold group, whose packets -s prints.
const statsxNexthops = selxAddrs + " && ip nexthop add id 1 via 10.0.0.1 dev d0 proto static" +
	" && ip nexthop add id 2 via 10.0.1.1 dev d1 && ip nexthop add id 10 group 1/2"

const statsxXfrm = outmXfrm + " && ip xfrm state add src 192.0.2.3 dst 192.0.2.4 proto ah spi 0x200 auth " +
	`"hmac(sha1)" 0x0123456789012345678901234567890123456789`

// statsxFamily: show_stats above one.
func statsxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	noDev := expect{RC: intp(1), Errno: "ENODEV", RefusedBy: refKernel}
	inval := expect{RC: intp(255)}
	in := func(proto string, mods []string, pre string, rb ...readback) func(id, desc, cmd string, exp expect) row {
		return func(id, desc, cmd string, exp expect) row {
			r := mrtRow("statsx", id, desc, cmd, []string{pre}, exp, rb...)
			r.Proto, r.Modules = proto, mods
			return r
		}
	}
	vrf := []string{"vrf"}
	link := in("", vrf, outmLinks)
	addrF := in("", vrf, outmLinks, readback{Name: "addr", Cmd: "ip address show"})
	neigh := in("", vrf, selxNeighs)
	neighF := in("", vrf, selxNeighs, readback{Name: "neigh", Cmd: "ip neigh show"})
	route := in("", vrf, statsxRoutes)
	routeF := in("", vrf, statsxRoutes, readback{Name: "route", Cmd: "ip route show table 5"})
	nh := in("", vrf, statsxNexthops)
	nhF := in("", vrf, statsxNexthops, readback{Name: "nexthop", Cmd: "ip nexthop show"})
	xmods := []string{"xfrm_user", "esp4", "esp6", "ah4", "ah6"}
	xfrm := in("xfrm", xmods, statsxXfrm)
	xfrmF := in("xfrm", xmods, statsxXfrm, readback{Name: "state", Cmd: "ip xfrm state", Proto: "xfrm"},
		readback{Name: "policy", Cmd: "ip xfrm policy", Proto: "xfrm"})
	tcpm := in("generic", nil, tcpmConns)
	tcpmF := in("generic", nil, tcpmConns, readback{Name: "show", Cmd: "ip tcp_metrics show", Proto: "generic"})
	return []row{
		// link and address: print_stats64
		link("link", "positive: -s -s link", "ip -s -s link show", ok),
		link("link-dev", "positive: -s -s link on one device", "ip -s -s link show dev d3", ok),
		link("link-json", "positive: -s -s -j link", "ip -s -s -j link show dev d3", ok),
		link("link-o", "corner: -s -s -o link", "ip -s -s -o link show dev d3", ok),
		link("link-br", "corner: -br ignores -s -s", "ip -s -s -br link show dev d3", ok),
		link("link-three", "boundary: a third -s changes nothing", "ip -s -s -s link show dev d3", ok),
		link("link-none", "boundary: no link matches", "ip -s -s link show group 77", ok),
		link("link-nosuch", "negative: a missing device", "ip -s -s link show dev nosuch", noDev),
		link("addr-dev", "positive: -s -s address", "ip -s -s address show dev d1", ok),
		link("addr-json", "positive: -s -s -j address", "ip -s -s -j address show dev d3", ok),
		link("addr-6", "corner: an IPv6 link dump has no counters", "ip -s -s -6 address show", ok),
		link("addr-0", "positive: -s -s -0 address", "ip -s -s -0 address show dev d3", ok),
		// address flush
		addrF("addr-flush", "positive: -s -s address flush prints each address", "ip -s -s address flush dev d1", ok),
		addrF("addr-flush-1", "positive: -s address flush does not", "ip -s address flush dev d1", ok),
		addrF("addr-flush-json", "corner: -j changes nothing", "ip -s -s -j address flush dev d1", ok),
		addrF("addr-flush-o", "positive: -o joins the lifetimes", "ip -s -s -o address flush dev d1", ok),
		addrF("addr-flush-br", "corner: -br ends no line (OL8)", "ip -s -s -br address flush dev d1", ok),
		addrF("addr-flush-6", "positive: -6 address flush", "ip -s -s -6 address flush dev d0", ok),
		addrF("addr-flush-none", "boundary: nothing to flush", "ip -s -s address flush dev d3", ok),
		// neigh
		neigh("neigh", "positive: -s -s neigh is -s", "ip -s -s neigh show dev d1", ok),
		neighF("neigh-flush", "positive: -s -s neigh flush prints each entry", "ip -s -s neigh flush dev d1 nud permanent", ok),
		neighF("neigh-flush-to", "positive: with no dev the device is printed", "ip -s -s neigh flush to 10.0.1.0/24 nud permanent", ok),
		neighF("neigh-flush-br", "corner: -br neigh flush", "ip -s -s -br neigh flush dev d1 nud permanent", ok),
		neighF("neigh-flush-none", "boundary: nothing to flush", "ip -s -s neigh flush dev d3", ok),
		// route
		route("route", "positive: -s -s route is -s", "ip -s -s route show table 5", ok),
		routeF("route-flush", "positive: -s -s route flush prints each route", "ip -s -s route flush table 5", ok),
		routeF("route-flush-1", "positive: -s route flush does not", "ip -s route flush table 5", ok),
		routeF("route-flush-detail", "positive: with -d the type and scope too", "ip -s -s -d route flush table 5", ok),
		routeF("route-flush-o", "corner: -o joins the nexthops", "ip -s -s -o route flush table 5", ok),
		routeF("route-flush-json", "corner: -j prints text", "ip -s -s -j route flush table 5", ok),
		routeF("route-flush-6", "positive: -6 route flush", "ip -s -s -6 route flush table 5", ok),
		routeF("route-flush-root", "positive: root leaves the table out", "ip -s -s route flush table 5 root 10.12.0.0/14", ok),
		routeF("route-flush-all", "corner: table all names the table", "ip -s -s route flush table all type blackhole", ok),
		routeF("route-flush-none", "boundary: nothing to flush", "ip -s -s route flush table 5 type prohibit", ok),
		routeF("route-flush-notable", "negative: a table that does not exist", "ip -s -s route flush table 77",
			expect{RC: intp(2), RefusedBy: refKernel}),
		// nexthop
		nh("nh", "positive: -s nexthop counts a group's packets", "ip -s nexthop show", ok),
		nh("nh-hw", "positive: -s -s asks for the hardware counts", "ip -s -s nexthop show", ok),
		nhF("nh-flush-1", "positive: -s nexthop flush asks for counters", "ip -s nexthop flush", ok),
		nhF("nh-flush", "positive: -s -s nexthop flush asks for both", "ip -s -s nexthop flush", ok),
		nhF("nh-flush-dev", "positive: -s nexthop flush dev", "ip -s nexthop flush dev d1", ok),
		nhF("nh-flush-id", "corner: id is one delete, whatever -s", "ip -s nexthop flush id 2", ok),
		nhF("nh-flush-none", "boundary: nothing to flush", "ip -s nexthop flush dev d2", ok),
		// xfrm
		xfrm("xfrm-state", "positive: -s -s xfrm state is -s", "ip -s -s xfrm state", ok),
		xfrm("xfrm-state-count", "positive: -s -s state count is -s", "ip -s -s xfrm state count", ok),
		xfrm("xfrm-policy", "positive: -s -s xfrm policy is -s", "ip -s -s xfrm policy", ok),
		xfrm("xfrm-policy-get", "positive: -s -s policy get", "ip -s -s xfrm policy get src 10.0.0.0/24 dst 10.0.1.0/24 dir out", ok),
		xfrmF("xfrm-state-deleteall", "positive: the rounds go to stderr", "ip -s -s xfrm state deleteall", ok),
		xfrmF("xfrm-state-deleteall-1", "corner: with one -s they do not", "ip -s xfrm state deleteall", ok),
		xfrmF("xfrm-state-deleteall-none", "boundary: no state matches", "ip -s -s xfrm state deleteall proto comp", ok),
		xfrmF("xfrm-policy-deleteall", "positive: policy rounds", "ip -s -s xfrm policy deleteall", ok),
		xfrmF("xfrm-state-flush", "positive: proto 0 is printed as a number", "ip -s -s xfrm state flush", ok),
		xfrmF("xfrm-state-flush-proto", "positive: a named proto", "ip -s -s xfrm state flush proto ah", ok),
		xfrmF("xfrm-policy-flush", "positive: Flush policy", "ip -s -s xfrm policy flush", ok),
		xfrm("xfrm-state-flush-bad", "negative: an unknown proto prints no Flush line", "ip -s -s xfrm state flush proto nosuch", inval),
		// tcp_metrics
		tcpm("tcpm", "positive: -s -s tcp_metrics is -s", "ip -s -s tcp_metrics show 127.0.0.2", ok),
		tcpmF("tcpm-flush", "corner: a flush of everything prints nothing", "ip -s -s tcp_metrics flush", ok),
		tcpmF("tcpm-flush-prefix", "positive: a prefix prints each entry as deleted", "ip -s -s tcp_metrics flush 127.0.0.2/31", ok),
		tcpmF("tcpm-flush-none", "boundary: nothing to flush", "ip -s -s tcp_metrics flush 10.0.0.0/8", ok),
	}
}
