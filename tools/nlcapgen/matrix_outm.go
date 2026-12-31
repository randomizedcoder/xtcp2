package main

// -br and -o on every object (workbench breadth W18), a named family as in
// matrix_selx.go. The corner rows pin the leads in docs/netlink/upstream's
// iproute2-oneline.md (OL). An alias holding a newline and showdump's stdin
// are goip unit tests: neither goes through the harness's command line.

// outmLinks adds an alias, an altname, a VLAN whose name fills IFNAMSIZ, so
// -br's column widens, and a label to selxAddrs.
const outmLinks = selxAddrs + " && ip link set d0 alias uplink && ip link property add dev d1 altname alt-one" +
	" && ip link add link d0 name vlan-15-chars-x type vlan id 5 && ip addr add 10.0.1.3/24 dev d1 label d1:x"

const outmNeighs = selxNeighs + " && ip neigh add proxy 10.0.0.77 dev d0"

const outmXfrm = "ip xfrm state add " + xfSD + " proto esp spi 0x100 reqid 1 mode tunnel " + xfEnc +
	" && ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 dir out tmpl " + xfSD + " proto esp reqid 1 mode tunnel"

// outmMptcp has fixed-MAC, up links, as an endpoint's dev is looked up.
const outmMptcp = selxAddrs + " && ip mptcp endpoint add 10.0.0.2 id 1 subflow dev d0 && ip mptcp endpoint add 10.0.1.2 id 2 signal"

// outmFamily: the output modes.
func outmFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	noDev := expect{RC: intp(1), Errno: "ENODEV", RefusedBy: refKernel}
	in := func(proto string, mods []string, pre ...string) func(id, desc, cmd string, exp expect) row {
		return func(id, desc, cmd string, exp expect) row {
			r := mrtRow("outm", id, desc, cmd, pre, exp)
			r.Proto, r.Modules = proto, mods
			return r
		}
	}
	vrf := []string{"vrf"}
	link, neigh := in("", vrf, outmLinks), in("", vrf, outmNeighs)
	rule, route, nh := in("", vrf, selxRules), in("", vrf, selxRoutes), in("", vrf, selxNexthops)
	mr := in("", nil, mrtPre(4, 0, 3, mrtMFC4...)...)
	xfrm := in("xfrm", []string{"xfrm_user", "esp4", "esp6", "ah4", "ah6"}, outmXfrm)
	l2tp := in("generic", []string{"l2tp_core", "l2tp_netlink", "l2tp_eth", "l2tp_ip", "l2tp_ip6"},
		l2tpTunnel+" && "+l2tpSess1+" && "+l2tpSess2+" && ip l2tp add tunnel tunnel_id 2 peer_tunnel_id 2 encap ip local 127.0.0.1 remote 127.0.0.1")
	macsec := in("generic+route", []string{"macsec"}, msPre("encrypt on", "ip macsec add ms0 tx sa 0 pn 1 on key 01 "+msKey128,
		"ip macsec add ms0 rx port 1 address 02:00:00:00:00:01")...)
	ila := in("generic+route", []string{"ila"}, "ip link add d0 type dummy && ip link set d0 up",
		"ip ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 dev d0")
	ioam := in("generic", nil, "ip ioam namespace add 1 data 0xdeadbeef && ip ioam namespace add 2 && ip ioam schema add 7 abcd")
	mptcp := in("generic+route", nil, outmMptcp)
	return []row{
		// link: print_linkinfo and print_linkinfo_brief
		link("br-link", "positive: -br link, an altname and an alias left out", "ip -br link show", ok),
		link("br-link-json", "positive: -br -j link", "ip -br -j link show", ok),
		link("br-link-up", "positive: -br keeps the selectors", "ip -br link show up", ok),
		link("br-link-dev", "boundary: one device whose name is 15 characters", "ip -br link show dev vlan-15-chars-x", ok),
		link("br-link-none", "boundary: a group with no member prints nothing", "ip -br link show group 77", ok),
		link("br-link-nosuch", "negative: -br on a missing device", "ip -br link show dev nosuch", noDev),
		link("o-link", "positive: -o link puts the altname and alias on the line", "ip -o link show", ok),
		link("o-link-detail", "positive: -o -d link", "ip -o -d link show", ok),
		link("d-link-json", "corner: -d -j link prints altnames last", "ip -d -j link show dev d1", ok),
		link("o-link-stats", "positive: -o -s link on a device that is down", "ip -o -s link show dev d3", ok),
		link("o-link-json", "corner: -j ignores -o", "ip -o -j link show dev d0", ok),
		link("br-o-link", "corner: -br wins over -o", "ip -br -o link show", ok),
		// address: ipaddr_list_flush_or_save
		link("br-addr-up", "positive: -br address with up", "ip -br address show up", ok),
		link("br-addr-dev", "positive: -br address with dev", "ip -br address show dev d0", ok),
		link("br-addr-0", "positive: -br -0 is -br link", "ip -br -0 address show", ok),
		link("br-addr-label", "corner: -br with label prints no device name (OL4)", "ip -br address show label d1:*", ok),
		link("br-addr-detail", "corner: -br ignores -d", "ip -br -d address show dev d0", ok),
		link("br-addr-o", "corner: -br wins over -o", "ip -br -o address show dev d0", ok),
		link("o-addr-up", "positive: -o address with up", "ip -o address show up", ok),
		link("o-addr-dev", "positive: -o address with dev", "ip -o address show dev d0", ok),
		link("o-addr-json", "positive: -o -j address leaves the link out", "ip -o -j address show dev d0", ok),
		link("o-addr-detail", "corner: -o -d address prints no link detail", "ip -o -d address show dev d0", ok),
		link("o-addr-6", "positive: -o -6 address", "ip -o -6 address show", ok),
		link("o-addr-nosuch", "negative: -o address on a missing device", "ip -o address show dev nosuch", noDev),
		link("o-addr-slave", "corner: -o drops type X_slave (OL5)", "ip -o address show type vrf_slave", ok),
		link("o-addr-0", "positive: -o -0 is the link on a line", "ip -o -0 address show", ok),
		link("json-addr-0", "corner: -j -0 has no addr_info", "ip -j -0 address show dev d0", ok),
		link("o-addr-0-stats", "corner: -o -0 -s ends no line (OL1)", "ip -o -0 -s address show group 7", ok),
		link("br-vrf", "positive: -br vrf", "ip -br vrf show", ok),
		link("o-vrf", "positive: -o vrf", "ip -o vrf show", ok),
		// neigh
		neigh("br-neigh", "positive: -br neigh", "ip -br neigh show dev d0", ok),
		neigh("br-neigh-json", "positive: -br -j neigh", "ip -br -j neigh show dev d1", ok),
		neigh("br-neigh-get", "positive: -br neigh get", "ip -br neigh get 10.0.0.5 dev d0", ok),
		neigh("br-neigh-proxy", "corner: a proxy entry has no address", "ip -br neigh show proxy", ok),
		neigh("br-neigh-none", "boundary: a prefix with no entry", "ip -br neigh show to 10.77.0.0/16", ok),
		neigh("o-neigh", "positive: -o neigh", "ip -o neigh show dev d0", ok),
		// the objects that do not read brief
		rule("br-rule", "corner: rule ignores -br", "ip -br rule show", ok),
		rule("o-rule", "positive: -o rule", "ip -o rule show", ok),
		route("br-route", "corner: route ignores -br", "ip -br route show", ok),
		route("o-route", "positive: -o route puts the nexthops on the line", "ip -o route show", ok),
		route("o-route-get", "positive: -o route get", "ip -o route get 10.10.0.1", ok),
		nh("o-nexthop", "positive: -o nexthop", "ip -o nexthop show", ok),
		link("o-netconf", "positive: -o netconf", "ip -o netconf show dev d0", ok),
		link("o-ntable", "positive: -o ntable", "ip -o ntable show dev d0 name ndisc_cache", ok),
		link("o-addrlabel", "positive: -o addrlabel", "ip -o addrlabel show", ok),
		link("o-maddr", "positive: -o maddress", "ip -o maddress show dev d0", ok),
		link("o-maddr-json", "corner: -o -j maddress", "ip -o -j maddress show dev d0", ok),
		link("o-stats", "corner: -o stats ends no line (OL2)", "ip -o stats show dev d3 group link", ok),
		mr("o-mroute", "positive: -o mroute", "ip -o mroute show", ok),
		mr("o-mroute-stats", "positive: -o -s mroute", "ip -o -s mroute show", ok),
		// xfrm and generic netlink
		xfrm("o-xfrm-state", "positive: -o xfrm state", "ip -o xfrm state", ok),
		xfrm("o-xfrm-policy", "positive: -o xfrm policy", "ip -o xfrm policy", ok),
		xfrm("o-xfrm-count", "positive: -o xfrm state count", "ip -o xfrm state count", ok),
		l2tp("o-l2tp-tunnel", "corner: a UDP tunnel is two lines, an IP one none (OL2, OL7)", "ip -o l2tp show tunnel", ok),
		l2tp("o-l2tp-session", "positive: -o l2tp session", "ip -o l2tp show session", ok),
		macsec("o-macsec", "corner: -o macsec still breaks its line (OL7)", "ip -o macsec show", ok),
		ila("o-ila", "corner: -o ila ends no line (OL2)", "ip -o ila list", ok),
		ioam("o-ioam-ns", "corner: -o ioam namespace ends no line (OL2)", "ip -o ioam namespace show", ok),
		ioam("o-ioam-schema", "corner: -o ioam schema ends no line (OL2)", "ip -o ioam schema show", ok),
		mptcp("o-mptcp-endpoint", "corner: -o mptcp endpoint ends no line (OL2)", "ip -o mptcp endpoint show", ok),
		mptcp("o-mptcp-limits", "corner: -o mptcp limits ends no line (OL2)", "ip -o mptcp limits show", ok),
	}
}
