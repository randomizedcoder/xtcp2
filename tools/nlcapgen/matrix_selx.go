package main

// The show and flush selectors no earlier family reads (workbench breadth
// W17), on link, neigh, rule, route, nexthop and vrf. A named family, as in
// matrix_routegetx.go. The corner rows pin the leads in
// docs/netlink/upstream: iproute2-rule-show.md (RL), iproute2-route-show.md
// (RS), iproute2-vrf.md (MV5) and kernel-nexthop-fdb-dump-filter.md (NH16).

// selxLinks is d0 and d1 up in the main table, d2 in the VRF red (table 10)
// and d3 down, with fixed MACs so two boots print the same.
const selxLinks = "ip link set lo up && ip link add red address 02:00:00:00:00:09 type vrf table 10 && ip link set red up" +
	" && ip link add d0 address 02:00:00:00:00:01 type dummy && ip link add d1 address 02:00:00:00:00:02 type dummy" +
	" && ip link add d2 address 02:00:00:00:00:03 type dummy && ip link add d3 address 02:00:00:00:00:04 group 7 type dummy" +
	" && ip link set red addrgenmode none && ip link set d0 addrgenmode none && ip link set d1 addrgenmode none" +
	" && ip link set d2 addrgenmode none && ip link set d3 addrgenmode none" +
	" && ip link set d2 master red && ip link set d0 up && ip link set d1 up && ip link set d2 up"

// selxAddrs is one IPv4 subnet on each device that is up, and IPv6 on d0.
const selxAddrs = selxLinks + " && ip addr add 10.0.0.2/24 dev d0 && ip addr add 10.0.1.2/24 dev d1" +
	" && ip addr add 10.2.0.2/24 dev d2 && ip addr add 2001:db8::2/64 dev d0 nodad"

const selxNeighs = selxAddrs + " && ip neigh add 10.0.0.5 lladdr 02:00:00:00:01:05 dev d0 nud permanent" +
	" && ip neigh add 10.0.0.6 lladdr 02:00:00:00:01:06 dev d0 nud permanent protocol static" +
	" && ip neigh add 10.0.1.5 lladdr 02:00:00:00:01:15 dev d1 nud permanent" +
	" && ip neigh add 10.2.0.5 lladdr 02:00:00:00:01:25 dev d2 nud permanent" +
	" && ip neigh add 2001:db8::5 lladdr 02:00:00:00:01:35 dev d0 nud permanent"

const selxRules = selxAddrs + " && ip rule add pref 100 from 10.0.0.0/24 lookup 10" +
	" && ip rule add pref 101 to 10.9.0.0/16 lookup 11 && ip rule add pref 102 fwmark 0x10/0xff lookup 12" +
	" && ip rule add pref 103 iif d0 lookup 13 && ip rule add pref 104 oif d1 lookup 13" +
	" && ip rule add pref 105 ipproto tcp dport 80 lookup 14 && ip rule add pref 106 tos 0x10 lookup 15" +
	" && ip rule add pref 107 lookup 16 protocol static && ip rule add pref 108 from 10.0.0.0/24 blackhole"

const selxRoutes = selxAddrs + " && ip route add 10.10.0.0/16 via 10.0.0.1" +
	" && ip route add 10.11.0.0/16 via 10.0.1.1 metric 50 proto static && ip route add 10.12.0.0/16 dev d0 scope link src 10.0.0.2" +
	" && ip route add blackhole 10.13.0.0/16 && ip route add 10.14.0.0/16 nexthop via 10.0.0.1 nexthop via 10.0.1.1" +
	" && ip route add 10.15.0.0/16 tos 0x10 via 10.0.0.1 && ip route add 10.16.0.0/16 via 10.0.0.1 realm 5" +
	" && ip route add 10.17.0.0/16 via 10.2.0.1 table 10 && ip -6 route add 2001:db8:a::/48 via 2001:db8::1"

const selxNexthops = selxAddrs + " && ip nexthop add id 1 via 10.0.0.1 dev d0 proto static" +
	" && ip nexthop add id 2 via 10.0.1.1 dev d1 && ip nexthop add id 3 via 10.2.0.1 dev d2 && ip nexthop add id 5 via 10.0.0.9 fdb" +
	" && ip nexthop add id 11 group 1/2 type resilient buckets 4 idle_timer 1000" +
	" && ip nexthop add id 12 group 3 type resilient buckets 2 idle_timer 1000"

// selxFamily: the selectors of ip's show and flush loops.
func selxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	// The kernel answers the name's GETLINK with ENODEV; ip exits 1 through
	// nodev(), 255 through invarg().
	noDev := expect{RC: intp(1), Errno: "ENODEV", RefusedBy: refKernel}
	noDevInvarg := expect{RC: intp(255), Errno: "ENODEV", RefusedBy: refKernel}
	notVRF := expect{RC: intp(255), RefusedBy: refAckThenFail}
	in := func(pre string, rb ...readback) func(id, desc, cmd string, exp expect) row {
		return func(id, desc, cmd string, exp expect) row {
			r := mrtRow("selx", id, desc, cmd, []string{pre}, exp, rb...)
			r.Modules = []string{"vrf"}
			return r
		}
	}
	link, neigh, rule := in(selxLinks), in(selxNeighs), in(selxRules)
	route, nh := in(selxRoutes), in(selxNexthops)
	neighF := in(selxNeighs, readback{Name: "neigh", Cmd: "ip neigh show"})
	ruleF := in(selxRules, readback{Name: "rule", Cmd: "ip rule show"})
	routeF := in(selxRoutes, readback{Name: "route", Cmd: "ip route show table all"})
	nhF := in(selxNexthops, readback{Name: "nexthop", Cmd: "ip nexthop show"})
	return []row{
		// link
		link("link-up", "positive: up filters on IFF_UP after the dump", "ip link show up", ok),
		link("link-master", "positive: master goes in the dump as IFLA_MASTER", "ip link show master red", ok),
		link("link-vrf", "positive: vrf checks the name, then is master", "ip link show vrf red", ok),
		link("link-nomaster", "positive: nomaster is client-side", "ip link show nomaster", ok),
		link("link-group", "positive: ip filters the group itself, not in the dump", "ip link show group 7", ok),
		link("link-type", "positive: type goes in the dump as IFLA_LINKINFO", "ip link show type vrf", ok),
		link("link-group-0", "boundary: group 0 is default", "ip link show group default", ok),
		link("link-vrf-notvrf", "negative: a device that is not a VRF", "ip link show vrf d0", notVRF),
		link("link-master-nosuch", "negative: a missing master", "ip link show master nosuch", noDevInvarg),
		link("link-json-up", "corner: -j with up and type together", "ip -j link show up type dummy", ok),
		// neigh
		neigh("neigh-master", "positive: master is NDA_MASTER", "ip neigh show master red", ok),
		neigh("neigh-vrf", "positive: vrf checks the name, then is master", "ip neigh show vrf red", ok),
		neigh("neigh-nomaster", "positive: nomaster is NDA_MASTER with every bit set", "ip neigh show nomaster", ok),
		neigh("neigh-proto", "positive: protocol is client-side", "ip neigh show protocol static", ok),
		neigh("neigh-to", "positive: a prefix is client-side", "ip neigh show to 10.0.0.0/24", ok),
		neigh("neigh-to-32", "boundary: a /32 keeps one", "ip neigh show 10.0.0.5", ok),
		neigh("neigh-unused", "corner: unused keeps the entries with no reference", "ip neigh show unused", ok),
		neigh("neigh-nosuch", "negative: a missing device", "ip neigh show dev nosuch", noDev),
		neighF("neigh-flush-to", "positive: flush by prefix deletes its one match; two would go in hash order", "ip neigh flush to 10.0.1.0/24 nud permanent", ok),
		neighF("neigh-flush-vrf", "corner: flush in a VRF", "ip neigh flush vrf red nud permanent", ok),
		// rule
		rule("rule-from", "positive: from", "ip rule show from 10.0.0.0/24", ok),
		rule("rule-to", "positive: to", "ip rule show to 10.9.0.0/16", ok),
		rule("rule-fwmark", "positive: fwmark with a mask", "ip rule show fwmark 0x10/0xff", ok),
		rule("rule-iif", "positive: iif", "ip rule show iif d0", ok),
		rule("rule-dport", "positive: ipproto and dport", "ip rule show ipproto tcp dport 80", ok),
		rule("rule-pref-0", "boundary: preference 0 is the local rule", "ip rule show pref 0", ok),
		rule("rule-fwmark-0", "corner: a zero fwmark filters nothing (RL2)", "ip rule show fwmark 0", ok),
		rule("rule-proto", "corner: protocol does not filter show (RL1)", "ip rule show protocol static", ok),
		rule("rule-bad", "negative: a bad fwmark", "ip rule show fwmark x", expIproute2Invarg),
		ruleF("rule-flush-iif", "positive: flush by iif", "ip rule flush iif d0", ok),
		ruleF("rule-flush-proto", "corner: flush does filter by protocol", "ip rule flush protocol static", ok),
		// route
		route("route-via", "positive: via leaves out the multipath route (RS3)", "ip route show via 10.0.0.1", ok),
		route("route-src", "positive: src", "ip route show src 10.0.0.2", ok),
		route("route-scope", "positive: scope", "ip route show scope link", ok),
		route("route-type", "positive: type", "ip route show type blackhole", ok),
		route("route-tos", "positive: tos", "ip route show tos 0x10", ok),
		route("route-metric", "positive: metric", "ip route show metric 50", ok),
		route("route-realms", "positive: realms", "ip route show realms 5", ok),
		route("route-vrf", "positive: vrf is its table", "ip route show vrf red", ok),
		route("route-via-6", "positive: -6 via", "ip -6 route show via 2001:db8::1", ok),
		route("route-metric-0", "boundary: metric 0", "ip route show metric 0", ok),
		route("route-type-33", "corner: type 33 is type 1 (RS2)", "ip route show type 33", ok),
		route("route-mark", "corner: a mark no FIB dump carries (RS4)", "ip route show mark 1", ok),
		route("route-cached-6", "corner: -6 cached", "ip -6 route show cached", ok),
		route("route-dev-nosuch", "negative: a missing device", "ip route show dev nosuch", noDev),
		route("route-scope-bad", "negative: a bad scope", "ip route show scope wombat", expIproute2Invarg),
		routeF("route-flush-via", "positive: flush by via", "ip route flush via 10.0.0.1", ok),
		routeF("route-flush-metric", "boundary: flush by a metric one route has", "ip route flush metric 50", ok),
		// nexthop
		nh("nh-dev", "positive: dev is NHA_OIF", "ip nexthop show dev d0", ok),
		nh("nh-proto", "positive: protocol is client-side", "ip nexthop show protocol 4", ok),
		nh("nh-fdb", "corner: the kernel ignores fdb (NH16)", "ip nexthop show fdb", ok),
		nh("nh-vrf-notvrf", "negative: a device that is not a VRF", "ip nexthop show vrf d0", notVRF),
		nh("nh-proto-name", "negative: protocol takes no name", "ip nexthop show protocol static", expIproute2Invarg),
		nh("nh-bucket-dev", "positive: bucket show dev", "ip nexthop bucket show dev d1", ok),
		nh("nh-bucket-master", "positive: bucket show master", "ip nexthop bucket show master red", ok),
		nh("nh-bucket-vrf", "positive: bucket show vrf", "ip nexthop bucket show vrf red", ok),
		nhF("nh-flush-dev", "positive: flush dev", "ip nexthop flush dev d2", ok),
		nhF("nh-flush-proto", "positive: flush protocol", "ip nexthop flush protocol 4", ok),
		nhF("nh-flush-none", "boundary: a protocol no nexthop has", "ip nexthop flush protocol 77", ok),
		nhF("nh-flush-id", "corner: flush id is one delete and no message", "ip nexthop flush id 5", ok),
		// vrf
		link("vrf-4", "positive: -4 lists the VRF", "ip -4 vrf show", ok),
		link("vrf-6", "corner: -6 lists none (MV5)", "ip -6 vrf show", ok),
		// route get is routegetx's; this is the one refusal it left out.
		route("get-connected-fibmatch", "negative: fibmatch has no source to connect", "ip route get 10.10.0.1 connected fibmatch",
			expect{RC: intp(1), RefusedBy: refAckThenFail}),
	}
}
