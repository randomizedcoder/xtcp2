package main

// `-N`, `-p`, `-h` and `-iec` (workbench breadth W20), a named family as in
// matrix_outm.go. The leads the corner rows pin are in
// docs/netlink/upstream/iproute2-number-formats.md (NF).

const numxRules = selxRules + " && ip rule add pref 110 dscp 8 lookup 17 && ip rule add pref 111 from 10.1.0.0/16 realms 3/4 lookup 18" +
	" && ip rule add pref 112 to 10.3.0.0/16 suppress_ifgroup default lookup 19 && ip rule add pref 113 ipproto 253 lookup main" +
	" && ip rule add pref 114 from 10.4.0.0/16 realms cosmos lookup default"

const numxRoutes = selxRoutes + " && ip route add 10.18.0.0/16 nexthop via 10.0.0.1 realms 3/4 nexthop via 10.0.1.1 realm cosmos" +
	" && ip route add 10.19.0.0/16 tos 0x04 via 10.0.0.1 proto 200"

// numxLocal is a seg6local route per table word, one with counters.
const numxLocal = selxAddrs + " && ip -6 route add 2001:db8:51::/64 table 100 encap seg6local action End.T table main count dev d0" +
	" && ip -6 route add 2001:db8:52::/64 table 100 encap seg6local action End.DT6 table local dev d0"

// numxKinds are the link kinds that print a protocol by name.
const numxKinds = "ip link add br0 address 02:00:00:00:00:21 type bridge vlan_filtering 1 vlan_protocol 802.1ad" +
	" && ip link add d0 address 02:00:00:00:00:01 type dummy && ip link add link d0 name v0 type vlan protocol 802.1ad id 7" +
	" && ip link add bu0 address 02:00:00:00:00:22 type bareudp dstport 6635 ethertype mpls_uc"

// numxTraffic counts exactly: each device takes n frames of l bytes from a
// packet socket, and with IPv6 off nothing else is sent.
const numxTraffic = "for d in h0 h1 h2 h3; do ip link add $d type dummy && ip link set $d addrgenmode none" +
	" && echo 1 > /proc/sys/net/ipv6/conf/$d/disable_ipv6 || exit 1; done" +
	" && ip link set h0 address 02:00:00:00:00:30 && ip link set h1 address 02:00:00:00:00:31" +
	" && ip link set h2 address 02:00:00:00:00:32 && ip link set h3 address 02:00:00:00:00:33" +
	" && for d in h0 h1 h2 h3; do ip link set $d up || exit 1; done && ip addr add 10.30.0.1/24 dev h0" +
	` && python3 -c 'import socket
for d,n,l in (("h0",1023,1025),("h1",999,1001),("h2",9999,1000)):
    s=socket.socket(socket.AF_PACKET,socket.SOCK_RAW)
    s.bind((d,2048))
    for i in range(n): s.send(bytes(l))'`

// numxAlias has what a JSON string must and must not escape.
const numxAlias = `ip link add d0 address 02:00:00:00:00:01 type dummy && ip link set d0 alias 'a<b>&"c\d",[{x}]: y'`

// numxFamily: the number formats and the JSON layout.
func numxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	noDev := expect{RC: intp(1), Errno: "ENODEV", RefusedBy: refKernel}
	tool := expect{RC: intp(255), RefusedBy: refIproute2}
	in := func(proto string, mods []string, pre ...string) func(id, desc, cmd string, exp expect) row {
		return func(id, desc, cmd string, exp expect) row {
			r := mrtRow("numx", id, desc, cmd, pre, exp)
			r.Proto, r.Modules = proto, mods
			return r
		}
	}
	vrf := []string{"vrf"}
	link, neigh := in("", vrf, outmLinks), in("", vrf, outmNeighs)
	rule, route, nh := in("", vrf, numxRules), in("", vrf, numxRoutes), in("", vrf, statsxNexthops)
	local, kinds := in("", vrf, numxLocal), in("", []string{"bareudp"}, numxKinds)
	mr := in("", nil, mrtPre(4, 0, 3, mrtMFC4...)...)
	xfrm := in("xfrm", []string{"xfrm_user", "esp4", "esp6", "ah4", "ah6"}, outmXfrm)
	traffic, alias := in("", nil, numxTraffic), in("", nil, numxAlias)
	l2tp := in("generic", []string{"l2tp_core", "l2tp_netlink", "l2tp_eth", "l2tp_ip", "l2tp_ip6"}, l2tpTunnel+" && "+l2tpSess1)
	macsec := in("generic+route", []string{"macsec"}, msPre("encrypt on", "ip macsec add ms0 tx sa 0 pn 1 on key 01 "+msKey128,
		"ip macsec add ms0 rx port 1 address 02:00:00:00:00:01")...)
	ila := in("generic+route", []string{"ila"}, "ip link add d0 type dummy && ip link set d0 up",
		"ip ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 dev d0")
	ioam := in("generic", nil, "ip ioam namespace add 1 data 0xdeadbeef && ip ioam namespace add 2 && ip ioam schema add 7 abcd")
	mptcp := in("generic+route", nil, outmMptcp)
	return []row{
		// -N: link and address
		link("num-link", "positive: -N prints the group as a number", "ip -N link show dev d3", ok),
		link("num-link-lo", "positive: -N prints link/[772]", "ip -N link show dev lo", ok),
		link("num-link-json", "positive: -N -j link", "ip -N -j link show dev d0", ok),
		link("num-link-br", "corner: -br has no name to print as a number", "ip -N -br link show dev d0", ok),
		link("num-link-group", "corner: an argument still takes a name", "ip -N link show group default", ok),
		link("num-link-nosuch", "negative: -N on a missing device", "ip -N link show dev nosuch", noDev),
		kinds("num-vlan", "positive: -N vlan protocol", "ip -N -d link show dev v0", ok),
		kinds("num-bridge", "positive: -N bridge vlan_protocol", "ip -N -d link show dev br0", ok),
		kinds("num-bareudp", "positive: -N bareudp ethertype", "ip -N -d link show dev bu0", ok),
		kinds("num-kinds-json", "positive: -N -j protocols", "ip -N -d -j link show type vlan", ok),
		link("num-addr-lo", "positive: -N scope and address proto", "ip -N address show dev lo", ok),
		link("num-addr", "corner: an address with no proto prints none", "ip -N address show dev d0", ok),
		link("num-addr-json", "positive: -N -j address", "ip -N -j address show dev lo", ok),
		link("num-addr-o", "positive: -N -o address", "ip -N -o address show dev d1", ok),
		link("num-addr-scope", "corner: scope still takes a name", "ip -N address show scope host", ok),
		link("num-addr-flush", "positive: -N reaches what a flush prints", "ip -N -s -s address flush dev d1", ok),
		// -N: route, rule, neigh, nexthop, mroute, seg6local
		route("num-route", "positive: -N route", "ip -N route show", ok),
		route("num-route-all", "positive: -N table, type and scope", "ip -N route show table all", ok),
		route("num-route-detail", "positive: -N -d route", "ip -N -d route show", ok),
		route("num-route-json", "positive: -N -j route", "ip -N -j route show", ok),
		route("num-route-6", "positive: -N -6 route", "ip -N -6 route show", ok),
		route("num-route-names", "corner: the selectors still take names", "ip -N route show table main proto static scope global", ok),
		route("num-route-get", "positive: -N route get", "ip -N route get 10.10.0.1", ok),
		route("num-route-get-json", "positive: -N -j route get", "ip -N -j route get 10.16.0.1", ok),
		route("num-route-flush", "positive: -N reaches what a flush prints", "ip -N -s -s route flush proto static", ok),
		route("num-route-badtable", "negative: an unknown table name", "ip -N route show table nosuch", tool),
		rule("num-rule", "corner: -N rule, whose ipproto-6 rule add refuses (NF1)", "ip -N rule show", ok),
		rule("num-rule-json", "positive: -N -j rule", "ip -N -j rule show", ok),
		rule("num-rule-detail", "positive: -N -d rule prints the proto", "ip -N -d rule show", ok),
		neigh("num-neigh", "positive: -N neigh proto", "ip -N neigh show to 10.0.0.6", ok),
		neigh("num-neigh-json", "positive: -N -j neigh", "ip -N -j neigh show to 10.0.0.6", ok),
		nh("num-nexthop", "positive: -N nexthop scope and proto", "ip -N nexthop show", ok),
		nh("num-nexthop-json", "positive: -N -j nexthop", "ip -N -j nexthop show", ok),
		mr("num-mroute", "positive: -N mroute table", "ip -N mroute show table all", ok),
		local("num-seg6local", "positive: -N seg6local tables", "ip -N -6 route show table 100", ok),
		local("num-seg6local-json", "positive: -N -j seg6local tables", "ip -N -j -6 route show table 100", ok),
		xfrm("num-xfrm-state", "corner: xfrm looks protocols up itself, so -N changes nothing", "ip -N xfrm state", ok),
		xfrm("num-xfrm-policy", "corner: nor for a policy", "ip -N xfrm policy", ok),
		// -p: one row per JSON writer
		link("pretty-link", "positive: -p -j link", "ip -p -j link show", ok),
		link("pretty-link-detail", "positive: -p -j -d link", "ip -p -j -d link show dev vlan-15-chars-x", ok),
		link("pretty-link-text", "negative: -p without -j changes nothing", "ip -p link show dev d3", ok),
		link("pretty-link-br", "positive: -p -j -br link", "ip -p -j -br link show", ok),
		link("pretty-link-none", "boundary: an empty list", "ip -p -j link show group 77", ok),
		link("pretty-link-stats", "positive: -p -j -s link nests three deep", "ip -p -j -s link show dev d3", ok),
		alias("pretty-escape", "corner: brackets, commas and quotes inside a string", "ip -p -j link show dev d0", ok),
		alias("json-escape", "corner: <, > and & are not escaped", "ip -j link show dev d0", ok),
		link("pretty-addr", "positive: -p -j address", "ip -p -j address show", ok),
		link("pretty-addr-dev", "positive: -p -j address on one device", "ip -p -j address show dev d1", ok),
		link("pretty-addr-none", "boundary: devices with no such address are empty objects", "ip -p -j address show scope link", ok),
		link("pretty-vrf", "positive: -p -j vrf", "ip -p -j vrf show", ok),
		route("pretty-route", "positive: -p -j route", "ip -p -j route show", ok),
		route("pretty-route-none", "boundary: an empty table", "ip -p -j route show table 10 proto static", ok),
		route("pretty-route-get", "positive: -p -j route get", "ip -p -j route get 10.10.0.1", ok),
		local("pretty-seg6local", "corner: a nested encapsulation", "ip -p -j -s -6 route show table 100", ok),
		rule("pretty-rule", "positive: -p -j rule", "ip -p -j rule show", ok),
		neigh("pretty-neigh", "positive: -p -j neigh", "ip -p -j neigh show to 10.0.0.6", ok),
		nh("pretty-nexthop", "positive: -p -j nexthop", "ip -p -j nexthop show", ok),
		link("pretty-netconf", "positive: -p -j netconf", "ip -p -j netconf show dev d0", ok),
		link("pretty-ntable", "positive: -p -j ntable", "ip -p -j ntable show dev d0 name ndisc_cache", ok),
		link("pretty-addrlabel", "positive: -p -j addrlabel", "ip -p -j addrlabel show", ok),
		link("pretty-token", "positive: -p -j token", "ip -p -j token list", ok),
		link("pretty-maddr", "positive: -p -j maddress", "ip -p -j maddress show dev d0", ok),
		link("pretty-stats", "positive: -p -j stats", "ip -p -j stats show dev d3 group link", ok),
		mr("pretty-mroute", "positive: -p -j mroute", "ip -p -j mroute show", ok),
		l2tp("pretty-l2tp-tunnel", "positive: -p -j l2tp tunnel", "ip -p -j l2tp show tunnel", ok),
		l2tp("pretty-l2tp-session", "positive: -p -j l2tp session", "ip -p -j l2tp show session", ok),
		macsec("pretty-macsec", "positive: -p -j macsec", "ip -p -j macsec show", ok),
		ila("pretty-ila", "positive: -p -j ila", "ip -p -j ila list", ok),
		ioam("pretty-ioam-ns", "positive: -p -j ioam namespace", "ip -p -j ioam namespace show", ok),
		ioam("pretty-ioam-schema", "positive: -p -j ioam schema", "ip -p -j ioam schema show", ok),
		mptcp("pretty-mptcp-endpoint", "positive: -p -j mptcp endpoint", "ip -p -j mptcp endpoint show", ok),
		mptcp("pretty-mptcp-limits", "positive: -p -j mptcp limits", "ip -p -j mptcp limits show", ok),
		// -h and -iec
		traffic("human-link", "corner: -h -s link, 1000k and 10.00k among it (NF2)", "ip -h -s link show", ok),
		traffic("human-link-iec", "corner: -h -iec -s link, 1024ki among it (NF2)", "ip -h -iec -s link show", ok),
		traffic("human-link-plain", "positive: the same counters unscaled", "ip -s link show", ok),
		traffic("human-iec-alone", "negative: -iec without -h changes nothing", "ip -iec -s link show dev h2", ok),
		traffic("human-link-two", "positive: -h -s -s link", "ip -h -s -s link show dev h2", ok),
		traffic("human-link-o", "positive: -h -o -s link", "ip -h -o -s link show dev h2", ok),
		traffic("human-link-json", "negative: JSON has no units", "ip -h -s -j link show dev h2", ok),
		traffic("human-link-nostats", "boundary: -h with no counters to print", "ip -h link show dev h2", ok),
		traffic("human-link-zero", "boundary: counters of zero", "ip -h -iec -s link show dev h3", ok),
		traffic("human-addr", "positive: -h -s address", "ip -h -s address show dev h0", ok),
		traffic("human-stats", "positive: -h stats", "ip -h stats show dev h2 group link", ok),
		traffic("human-stats-iec", "positive: -h -iec stats", "ip -h -iec stats show dev h2 group link", ok),
		local("human-seg6local", "boundary: seg6local counters of zero", "ip -h -s -6 route show table 100", ok),
		traffic("human-word", "positive: the whole word", "ip -human-readable -s link show dev h1", ok),
		traffic("human-abbrev", "boundary: -hu is -human-readable", "ip -hu -s link show dev h1", ok),
		// the options themselves, and all four at once
		link("opt-numeric", "boundary: -Numeric in full", "ip -Numeric link show dev d3", ok),
		link("opt-pretty", "boundary: -pretty in full", "ip -pretty -j link show dev d3", ok),
		traffic("opt-all", "corner: the four together", "ip -N -p -h -iec -s -j link show dev h2", ok),
		traffic("opt-all-text", "corner: the four together, in text", "ip -N -p -h -iec -s -d link show dev h2", ok),
	}
}
