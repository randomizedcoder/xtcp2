package main

import (
	"strconv"
	"strings"
)

// The route write forms the route4, route6, kwroute4 and kwroute6 spaces
// leave out (workbench breadth W13). A named family, as in
// matrix_nbnhx.go. Each row pins a lead of the W13 bug-class sweep,
// written up in docs/netlink/upstream/iproute2-route-write.md (RT1-RT18)
// and its kernel-*.md companions (K1-K11). iproute2's side is
// ip/iproute.c iproute_modify and parse_nexthops and lib/rt_names.c;
// the kernel's is net/ipv4/fib_frontend.c rtm_to_fib_config,
// net/ipv4/fib_semantics.c fib_create_info, net/ipv4/metrics.c
// ip_metrics_convert, and net/ipv6/route.c rtm_to_fib6_config and
// net/ipv6/ip6_fib.c fib6_add_rt2node.
//
// The fixture is routeSetup's dummy d0 (192.0.2.10/24, 2001:db8:1::10/64).
// Rows about what the kernel kept write values that differ from the
// defaults, so the readback tells applied from dropped.

// rtxRepeat is word repeated n times, space-separated.
func rtxRepeat(word string, n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat(word+" ", n), " ")
}

// rtxViaHops is n "nexthop via 192.0.2.H dev d0" hops, H cycling over
// 1..9 and 11..250 (the fixture's own .10 is left out).
func rtxViaHops(n int) string {
	hops := make([]string, 0, n)
	h := 0
	for range n {
		h++
		if h == 10 {
			h++
		}
		if h > 250 {
			h = 1
		}
		hops = append(hops, "nexthop via 192.0.2."+strconv.Itoa(h)+" dev d0")
	}
	return strings.Join(hops, " ")
}

// rtxFamily: the W13 route write leads.
func rtxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	invarg := expIproute2Invarg
	kernel := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	// ack is ip failing after its dev lookups were acked: the bounds of
	// RT1 and RT2. nodev is the lookup itself refused.
	ack := func(rc int) expect { return expect{RC: intp(rc), RefusedBy: refAckThenFail} }
	nodev := func(rc int) expect { return expect{RC: intp(rc), Errno: "ENODEV", RefusedBy: refKernel} }
	rb4 := readback{Name: "dump", Cmd: "ip -d route show table all"}
	rb6 := readback{Name: "dump", Cmd: "ip -6 -d route show table all"}
	r4 := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("rtx", id, desc, cmd, append([]string{routeSetup}, pre...), exp, rb4)
	}
	r6 := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("rtx", id, desc, cmd, append([]string{routeSetup}, pre...), exp, rb6)
	}
	const d1 = "ip link add d1 type dummy && ip link set d1 addrgenmode none && ip link set d1 up"
	const p4 = "ip route add 198.51.100.0/24 "
	const p6 = "ip -6 route add 2001:db8:2::/64 "
	devHops := func(n int) string { return rtxRepeat("nexthop dev d0", n) }
	k1 := mrtRow("rtx", "k1-from-v4",
		"corner: an IPv4 from is accepted and dropped, so the route matches every source (K1)",
		p4+"from 203.0.113.0/24 dev d0", []string{routeSetup}, ok, rb4,
		readback{Name: "get", Cmd: "ip route get 198.51.100.1 from 192.0.2.10"})
	return []row{
		// RT1: parse_nexthops' unbounded rtnh writes into buf[4096].
		r4("rt1-nh-507", "boundary: 507 bare hops fit in the 4096-byte buffer (RT1)",
			p4+devHops(507), ok),
		r4("rt1-nh-508", "boundary: 508 bare hops pass the buffer and addattr_l refuses (RT1)",
			p4+devHops(508), ack(1)),
		r4("rt1-nh-512", "corner: 512 bare hops write past the stack buffer and ip aborts (RT1)",
			p4+devHops(512), ack(134)),
		// RT2: the per-hop bound on via hops.
		r4("rt2-via-253", "boundary: 253 via hops fit (RT2)", p4+rtxViaHops(253), ok),
		r4("rt2-via-254", "boundary: 254 via hops reach the final addattr_l bound (RT2)",
			p4+rtxViaHops(254), ack(1)),
		r4("rt2-via-256", "negative: 256 via hops fail the per-hop rta_addattr_l (RT2)",
			p4+rtxViaHops(256), ack(255)),
		// RT3: mxbuf[256] writes go unchecked.
		r4("rt3-mx-window-29", "positive: lock and 29 window metrics fit in mxbuf (RT3)",
			p4+"dev d0 mtu lock 1400 "+rtxRepeat("window 1", 29), ok),
		r4("rt3-mx-window-31", "corner: 31 window metrics pass mxbuf; the lock is dropped and ip exits 0 (RT3)",
			p4+"dev d0 mtu lock 1400 "+rtxRepeat("window 1", 31), ok),
		r4("rt3-mx-congctl-long", "corner: a 250-character congctl passes mxbuf (RT3)",
			p4+"dev d0 mtu lock 1400 congctl "+strings.Repeat("c", 250), ok),
		// RT4: a repeated table.
		r4("rt4-table-1000-10", "corner: table 1000 then table 10 lands in 1000 (RT4)",
			p4+"dev d0 table 1000 table 10", ok),
		r4("rt4-table-10-1000", "positive: table 10 then table 1000 lands in 1000 (RT4)",
			p4+"dev d0 table 10 table 1000", ok),
		// RT5 and K2: nhid 0.
		r4("rt5-nhid0-v4", "corner: IPv4 nhid 0 is read as no nhid (RT5, K2)", p4+"nhid 0 dev d0", ok),
		r6("rt5-nhid0-v6", "negative: IPv6 nhid 0 next to dev is refused (RT5, K2)", p6+"nhid 0 dev d0",
			kernel("EINVAL")),
		// RT6.
		r4("rt6-features-last", "negative: features as the last word prints (null) (RT6)",
			p4+"dev d0 features", invarg),
		// RT7 and RT8: prefix traps.
		r6("rt7-pre-v6", "corner: pre is the RA preference (RT7)", p6+"dev d0 pre high", ok),
		r4("rt7-preference", "corner: preference is the metric (RT7)", p4+"dev d0 preference 5", ok),
		r4("rt7-prefe", "negative: prefe falls through to the prefix parser (RT7)", p4+"dev d0 prefe 5", invarg),
		r4("rt8-rt", "corner: rt matches rttvar (RT8)", p4+"dev d0 rt 10", ok),
		r4("rt8-r", "corner: r matches reordering (RT8)", p4+"dev d0 r 3", ok),
		r4("rt8-s", "corner: s matches ssthresh (RT8)", p4+"dev d0 s 7", ok),
		// RT9: route types.
		r4("rt9-un", "corner: un is unreachable, not unicast (RT9)", "ip route add un 198.51.100.0/24", ok),
		r4("rt9-type-numeric", "negative: a numeric type is garbage (RT9)", "ip route add 7 198.51.100.0/24 dev d0",
			invarg),
		// RT10: a missing device.
		r4("rt10-dev-missing", "negative: a missing top-level device exits 1 (RT10)", p4+"dev nosuch", nodev(1)),
		r4("rt10-nh-dev-missing", "negative: a missing hop device exits 255 (RT10)",
			p4+"nexthop dev nosuch nexthop dev d0", nodev(255)),
		// RT11: a repeated dev or via.
		r4("rt11-dev-dup", "corner: a repeated dev is last-wins (RT11)", p4+"dev lo dev d0", ok),
		r4("rt11-via-dup", "negative: a second via is refused (RT11)", p4+"via 192.0.2.1 via 192.0.2.2", invarg),
		// RT12: repeated metrics.
		r4("rt12-mtu-lock-dup", "corner: mtu lock 1400 mtu 1300 keeps the lock on 1300 (RT12)",
			p4+"dev d0 mtu lock 1400 mtu 1300", ok),
		r4("rt12-features-dup", "corner: a second features drops the first (RT12)",
			p4+"dev d0 features ecn features tcp_usec_ts", ok),
		// RT13, RT14 and K5, RT15, RT17.
		r4("rt13-pervasive", "negative: the usage's pervasive is refused (RT13)", p4+"dev d0 pervasive", invarg),
		r6("rt14-pref-7", "boundary: pref 7 becomes medium (RT14, K5)", p6+"dev d0 pref 7", ok),
		r6("k5-pref-2", "boundary: pref 2 (INVALID) becomes medium (K5)", p6+"dev d0 pref 2", ok),
		r4("rt15-local-table0", "corner: table 0 sends a local route to main (RT15)",
			"ip route add local 198.51.100.5 dev d0 table 0", ok),
		r4("rt17-quickack-2", "negative: quickack 2 is refused by ip (RT17)", p4+"dev d0 quickack 2", invarg),
		// K1, K3, K4.
		k1,
		r4("k3-test-v4", "negative: IPv4 test of a missing route is ENOENT (K3, RT18)",
			"ip route test 198.51.100.0/24 dev d0", kernel("ENOENT")),
		r6("k3-test-v6", "corner: IPv6 test of a missing route creates it (K3, RT18)",
			"ip -6 route test 2001:db8:2::/64 dev d0", ok),
		r4("k4-v4-expires-pref", "corner: IPv4 accepts expires, pref and ttl-propagate and drops them (K4)",
			p4+"dev d0 expires 10 pref high ttl-propagate disabled", ok),
		// K6: clamped metrics.
		r4("k6-mtu-100000", "boundary: mtu 100000 is clamped to 65520 (K6)", p4+"dev d0 mtu 100000", ok),
		r4("k6-advmss-70000", "boundary: advmss 70000 is clamped to 65495 (K6)", p4+"dev d0 advmss 70000", ok),
		r6("k6-mtu-v6", "boundary: IPv6 mtu 100000 is clamped to 65520 (K6)", p6+"dev d0 mtu 100000", ok),
		// K7: a top-level onlink with a multipath.
		r4("k7-onlink-mp-v4", "negative: IPv4 drops a top-level onlink from the hops (K7)",
			p4+"onlink nexthop via 203.0.113.1 dev d0 nexthop via 203.0.113.2 dev d0", kernel("ENETUNREACH")),
		r4("k7-onlink-hop-v4", "positive: IPv4 per-hop onlink (K7)",
			p4+"nexthop via 203.0.113.1 dev d0 onlink nexthop via 203.0.113.2 dev d0 onlink", ok),
		r6("k7-onlink-mp-v6", "corner: IPv6 keeps a top-level onlink for every hop (K7)",
			p6+"onlink nexthop via 2001:db8:3::1 dev d0 nexthop via 2001:db8:3::2 dev d0", ok),
		// K8: a top-level via with a multipath.
		r6("k8-via-devhop-v6", "corner: IPv6 gives the top-level via to a device-only hop (K8)",
			p6+"via 2001:db8:1::2 nexthop dev d0", ok),
		r6("k8-via-mp-v6", "corner: IPv6 gives the top-level via to the hop without one (K8)",
			p6+"via 2001:db8:1::2 nexthop dev d0 nexthop via 2001:db8:1::3 dev d0", ok),
		r6("k8-devonly-v6", "negative: IPv6 refuses device-only hops without a via (K8)",
			p6+"nexthop dev d0 nexthop dev d1", kernel("EINVAL"), d1),
		r4("k8-via-devhop-v4", "negative: IPv4 checks the top-level via against the first hop (K8)",
			p4+"via 192.0.2.1 nexthop dev d0", kernel("EINVAL")),
		// K9 and K10.
		r6("k9-prepend-v6", "corner: IPv6 prepend joins the route as a sibling (K9)",
			"ip -6 route prepend 2001:db8:2::/64 via 2001:db8:1::2 dev d0", ok,
			p6+"via 2001:db8:1::1 dev d0"),
		r4("k9-prepend-v4", "positive: IPv4 prepend adds a separate route (K9)",
			"ip route prepend 198.51.100.0/24 via 192.0.2.2 dev d0", ok, p4+"via 192.0.2.1 dev d0"),
		r6("k10-append-dup-expires", "corner: an IPv6 duplicate append clears expires, then EEXIST (K10)",
			"ip -6 route append 2001:db8:2::/64 via 2001:db8:1::1 dev d0", kernel("EEXIST"),
			p6+"via 2001:db8:1::1 dev d0 expires 300"),
		// K11: nat.
		r6("k11-nat-v6", "corner: IPv6 nat is added and forwards like unicast (K11)",
			"ip -6 route add nat 2001:db8:2::5 dev d0", ok),
		r4("k11-nat-v4", "negative: IPv4 nat is refused for its scope (K11)",
			"ip route add nat 198.51.100.5 dev d0", kernel("EINVAL")),
		// The extras: IPv6 ignores realm and scope.
		r6("kx-v6-realm", "corner: IPv6 drops realm (K extra)", p6+"dev d0 realm 5", ok),
		r6("kx-v6-scope-link", "corner: IPv6 drops scope link (K extra)", p6+"dev d0 scope link", ok),
	}
}
