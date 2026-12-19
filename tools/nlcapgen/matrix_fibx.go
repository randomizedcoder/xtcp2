package main

// The fib selftest write forms W12-W14 left out (workbench breadth W15). A
// named family, as in matrix_rulex.go. Each row pins a lead of the W15
// bug-class sweep, written up in
// docs/netlink/upstream/iproute2-fib-selftest-write.md (FX1-FX5, KF1-KF3).
// iproute2's side is ip/ipnexthop.c parse_nh_group_type_res and ipnh_modify
// and ip/iproute.c do_iproute; the kernel's is net/ipv4/nexthop.c
// rtm_to_nh_config_grp_res, nh_check_attr_group and replace_nexthop_grp and
// net/ipv4/fib_trie.c fib_table_insert.
//
// The fixture is routeSetup's dummy d0 (192.0.2.10/24) and two gateway
// nexthops, ids 1 and 2. Group rows build group 10 from them. Rows about
// what the kernel kept write values that differ from the defaults (idle
// timer 120 s, unbalanced timer 0), so the readback tells applied from
// dropped.

// fibxNexthops are the group members every row starts with.
const fibxNexthops = "ip nexthop add id 1 via 192.0.2.1 dev d0 && ip nexthop add id 2 via 192.0.2.2 dev d0"

// fibxFamily: the W15 fib selftest write leads.
func fibxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	invarg := expIproute2Invarg
	kernel := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	nhs := readback{Name: "dump", Cmd: "ip nexthop show"}
	bkt := readback{Name: "buckets", Cmd: "ip nexthop bucket show id 10"}
	rts := readback{Name: "dump", Cmd: "ip route show 198.51.100.0/24"}
	// nh is a nexthop row; pre runs after the members exist.
	nh := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("fibx", id, desc, cmd, append([]string{routeSetup, fibxNexthops}, pre...), exp, nhs)
	}
	// nb also reads the bucket table back: who got the buckets.
	nb := func(id, desc, cmd string, exp expect) row {
		return mrtRow("fibx", id, desc, cmd, []string{routeSetup, fibxNexthops}, exp, nhs, bkt)
	}
	rt := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("fibx", id, desc, cmd, append([]string{routeSetup}, pre...), exp, rts)
	}
	const res = "ip nexthop add id 10 group 1/2 type resilient"
	const res8 = res + " buckets 8"
	const rep = "ip nexthop replace id 10 group 1/2"
	const r24 = " 198.51.100.0/24 dev d0"
	const r24via1 = "ip route add 198.51.100.0/24 via 192.0.2.1 dev d0"
	return []row{
		// FX1: no duparg on the resilient args or the group type.
		nh("fx1-res-buckets-dup", "corner: buckets 8 buckets 16 sends two BUCKETS, 16 kept (FX1)",
			res+" buckets 8 buckets 16", ok),
		nh("fx1-res-idle-dup", "corner: idle_timer 5 idle_timer 10 sends two IDLE_TIMER, 10 kept (FX1)",
			res8+" idle_timer 5 idle_timer 10", ok),
		nh("fx1-res-unbal-dup", "corner: unbalanced_timer 5 then 0 sends two UNBALANCED_TIMER (FX1)",
			res8+" unbalanced_timer 5 unbalanced_timer 0", ok),
		nh("fx1-type-res-mpath", "negative: type resilient then type mpath keeps the nest on an mpath group (FX1)",
			res8+" type mpath", kernel("EINVAL")),
		nh("fx1-type-mpath-res", "corner: type mpath then type resilient makes a resilient group (FX1)",
			"ip nexthop add id 10 group 1/2 type mpath type resilient buckets 8", ok),
		// FX2: the timers are seconds times 100.
		nh("fx2-idle-max", "boundary: idle_timer 42949671 is the largest ip takes (FX2)",
			res8+" idle_timer 42949671", ok),
		nh("fx2-idle-over", "boundary: idle_timer 42949672 is UINT32_MAX/100 and refused by ip (FX2)",
			res8+" idle_timer 42949672", invarg),
		nh("fx2-idle-0", "boundary: idle_timer 0 is accepted (FX2)", res8+" idle_timer 0", ok),
		nh("fx2-unbal-max", "boundary: unbalanced_timer 42949671 is accepted (FX2)",
			res8+" unbalanced_timer 42949671", ok),
		// FX3: the nest is opened only when a word follows the type.
		nh("fx3-res-buckets-only", "positive: a resilient group with 8 buckets (FX3)", res8, ok),
		nh("fx3-res-bare", "negative: a bare type resilient sends no nest; the add needs buckets (FX3)",
			res, kernel("EINVAL")),
		nh("fx3-res-empty-nest", "corner: type resilient before hw_stats sends an empty nest (FX3)",
			res+" hw_stats off", kernel("EINVAL")),
		nh("fx3-replace-bare", "positive: a bare type resilient replace keeps the buckets (FX3)",
			rep+" type resilient", ok, res8+" idle_timer 30"),
		// KF1: the bucket count.
		nb("kf1-buckets-1", "corner: one bucket for two members leaves one without (KF1)", res+" buckets 1", ok),
		nh("kf1-buckets-65535", "boundary: buckets 65535 is the largest u16 (KF1)", res+" buckets 65535", ok),
		nh("kf1-buckets-65536", "boundary: buckets 65536 is refused by ip (KF1)", res+" buckets 65536", invarg),
		// KF2: replace and the group type.
		nh("kf2-res-to-mpath", "negative: replacing a resilient group with an mpath one is refused (KF2)",
			rep, kernel("EINVAL"), res8),
		nh("kf2-mpath-to-res", "negative: replacing an mpath group with a resilient one is refused (KF2)",
			rep+" type resilient buckets 8", kernel("EINVAL"), "ip nexthop add id 10 group 1/2"),
		nh("kf2-buckets-change", "negative: a replace may not change the bucket count (KF2)",
			rep+" type resilient buckets 16", kernel("EINVAL"), res8),
		nh("kf2-replace-timer", "positive: a replace sets the idle timer and keeps the buckets (KF2)",
			rep+" type resilient idle_timer 30", ok, res8),
		// KF3: resilient args on an mpath group.
		nh("kf3-idle-on-mpath", "negative: idle_timer after type mpath is an unknown word to ip (KF3)",
			"ip nexthop add id 10 group 1/2 type mpath idle_timer 5", invarg),
		// FX4: the route verbs' matches() prefixes.
		rt("fx4-route-a", "positive: a is add (FX4)", "ip route a"+r24, ok),
		rt("fx4-route-t-missing", "negative: t is test, EXCL alone, on a missing route (FX4)",
			"ip route t"+r24, kernel("ENOENT")),
		rt("fx4-route-t-exists", "negative: t on an existing route is EEXIST (FX4)",
			"ip route t"+r24, kernel("EEXIST"), "ip route add"+r24),
		rt("fx4-route-p", "corner: p is prepend, CREATE alone (FX4)", "ip route p"+r24, ok),
		rt("fx4-route-ap", "corner: ap is append (FX4)", "ip route ap"+r24, ok),
		rt("fx4-route-c-missing", "negative: c is change, REPLACE alone, on a missing route (FX4)",
			"ip route c"+r24, kernel("ENOENT")),
		// FX5: IPv4 prepend.
		rt("fx5-prepend-v4", "corner: an IPv4 prepend adds a second route ahead of the first (FX5)",
			"ip route prepend 198.51.100.0/24 via 192.0.2.2 dev d0", ok, r24via1),
		rt("fx5-prepend-v4-dup", "negative: an IPv4 prepend of the same route is EEXIST (FX5)",
			"ip route prepend 198.51.100.0/24 via 192.0.2.1 dev d0", kernel("EEXIST"), r24via1),
	}
}
