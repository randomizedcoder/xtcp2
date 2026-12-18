package main

// The rule write forms the rule4, rule6, fibrule and kwrule spaces leave
// out (workbench breadth W14). A named family, as in matrix_rtx.go. Each
// row pins a lead of the W14 bug-class sweep, written up in
// docs/netlink/upstream/iproute2-rule-write.md (IR1-IR12) and its
// kernel-fib*-rule-*.md companions (KR1-KR8). iproute2's side is
// ip/iprule.c iprule_modify and iprule_port_parse and ip/rtm_map.c
// rtnl_rtntype_a2n; the kernel's is net/core/fib_rules.c fib_nl2rule,
// rule_exists and fib_newrule, net/ipv4/fib_rules.c and
// net/ipv6/fib6_rules.c.
//
// The fixture is routeSetup's dummy d0 (192.0.2.10/24, 2001:db8:1::10/64).
// Rows that look a route up add 198.51.100.0/24 (or 2001:db8:2::/64) to
// table 10 first. Rows about what the kernel kept write values that differ
// from the defaults, so the readback tells applied from dropped.

// rulexFamily: the W14 rule write leads.
func rulexFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	invarg := expIproute2Invarg
	kernel := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	rb4 := readback{Name: "dump", Cmd: "ip -d rule show"}
	rb6 := readback{Name: "dump", Cmd: "ip -6 -d rule show"}
	get4 := readback{Name: "get", Cmd: "ip route get 198.51.100.1"}
	get6 := readback{Name: "get", Cmd: "ip -6 route get 2001:db8:2::1"}
	const t10v4 = "ip route add 198.51.100.0/24 dev d0 table 10"
	const t10v6 = "ip -6 route add 2001:db8:2::/64 dev d0 table 10"
	r4 := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("rulex", id, desc, cmd, append([]string{routeSetup}, pre...), exp, rb4)
	}
	r6 := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("rulex", id, desc, cmd, append([]string{routeSetup}, pre...), exp, rb6)
	}
	// g4 and g6 also look the route up: what an action does to traffic.
	g4 := func(id, desc, cmd string, exp expect) row {
		return mrtRow("rulex", id, desc, cmd, []string{routeSetup, t10v4}, exp, rb4, get4)
	}
	g6 := func(id, desc, cmd string, exp expect) row {
		return mrtRow("rulex", id, desc, cmd, []string{routeSetup, t10v6}, exp, rb6, get6)
	}
	const a4 = "ip rule add to 198.51.100.0/24 pref 100 "
	const a6 = "ip -6 rule add to 2001:db8:2::/64 pref 100 "
	const tcp4 = "ip rule add pref 100 table 10 ipproto tcp "
	return []row{
		// IR1 and KR1: the type arm parses the route type table.
		g4("ir1-type-blackhole", "positive: blackhole is action 6 on both tables (IR1)", a4+"blackhole", ok),
		g6("ir1-type-unreachable-v6", "positive: IPv6 unreachable is action 7 on both tables (IR1)",
			a6+"unreachable", ok),
		r4("ir1-type-local", "negative: local is route type 2, the goto action without a target (IR1)",
			a4+"type local", kernel("EINVAL")),
		r4("ir1-type-broadcast", "corner: broadcast is route type 3, the nop action (IR1)", a4+"broadcast", ok),
		g4("ir1-type-anycast", "corner: anycast is stored as reserved action 4 (IR1, KR1)", a4+"anycast", ok),
		g4("ir1-type-throw", "corner: throw is stored as action 9, past FR_ACT_MAX (IR1, KR1)", a4+"throw", ok),
		g6("ir1-type-throw-v6", "corner: IPv6 throw is stored as action 9 (IR1, KR1)", a6+"throw", ok),
		r4("ir1-type-xresolve", "corner: xresolve is stored as action 11 (IR1, KR1)", a4+"xresolve", ok),
		r4("ir1-type-num-200", "boundary: a numeric type 200 is stored as action 200 (IR1, KR1)",
			a4+"type 200", ok),
		r4("ir1-type-num-255", "boundary: type 255 is the largest number ip takes (IR1)", a4+"type 255", ok),
		r4("ir1-type-num-256", "boundary: type 256 is refused by ip (IR1, IR9)", a4+"type 256", invarg),
		r4("ir1-type-bogus", "negative: an unknown type word is refused by ip (IR1, IR9)", a4+"bogus", invarg),
		// IR2: matches() prefixes.
		r4("ir2-n", "corner: n is nop, as not is strcmp'd (IR2)", a4+"n", ok),
		r4("ir2-t", "corner: t is tun_id, which comes before table (IR2)", a4+"t 10", ok),
		r4("ir2-ta", "positive: ta is table (IR2)", a4+"ta 10", ok),
		r4("ir2-s", "corner: s is suppress_prefixlength (IR2)", a4+"table 10 s 8", ok),
		r4("ir2-r", "corner: r is realms (IR2)", a4+"table 10 r 5", ok),
		r4("ir2-g", "corner: g is goto (IR2)", a4+"g 200", ok),
		r4("ir2-h", "negative: h is help, and ip prints the usage (IR2)", "ip rule add h",
			expect{RC: intp(255), RefusedBy: refIproute2}),
		// IR3: nat sends RTA_GATEWAY and RTN_NAT.
		g4("ir3-nat", "corner: nat sends attribute 5 and is stored as action 10 (IR3, KR1)",
			"ip rule add to 198.51.100.0/24 pref 100 nat 192.0.2.1", ok),
		// IR4 and KR2: the family is not taken from the address.
		r4("ir4-from-v6-nofamily", "negative: an IPv6 from without -6 is sent in an IPv4 rule (IR4)",
			"ip rule add from 2001:db8:2::/64 pref 100 table 10", kernel("EINVAL")),
		r4("ir4-from-v6-zero", "corner: from ::/0 without -6 is an IPv4 match-all (IR4, KR2)",
			"ip rule add from ::/0 pref 100 table 10", ok),
		r6("ir4-to-v4-on-v6", "negative: an IPv4 to under -6 is refused by ip (IR4)",
			"ip -6 rule add to 198.51.100.0/24 pref 100 table 10", expect{RC: intp(1), RefusedBy: refIproute2}),
		// IR5: l3mdev with a table.
		r4("ir5-l3mdev", "positive: l3mdev alone (IR5)", "ip rule add pref 100 l3mdev", ok),
		r4("ir5-l3mdev-table0", "corner: l3mdev table 0 passes the tid check (IR5)",
			"ip rule add pref 100 l3mdev table 0", ok),
		r4("ir5-l3mdev-table-main", "negative: l3mdev table main is refused by ip with -EINVAL (IR5)",
			"ip rule add pref 100 table main l3mdev", expect{RC: intp(22), RefusedBy: refIproute2}),
		// IR6: uidrange is sscanf'd.
		r4("ir6-uid-neg", "negative: uidrange -1-5 wraps to an invalid start (IR6)",
			a4+"table 10 uidrange -1-5", kernel("EINVAL")),
		r4("ir6-uid-junk", "corner: uidrange 1000-2000junk is accepted (IR6)",
			a4+"table 10 uidrange 1000-2000junk", ok),
		r4("ir6-uid-rev", "negative: a reversed uidrange is refused by the kernel (IR6)",
			a4+"table 10 uidrange 2000-1000", kernel("EINVAL")),
		r4("ir6-uid-max", "boundary: uidrange 0-4294967294 is the widest valid range (IR6)",
			a4+"table 10 uidrange 0-4294967294", ok),
		r4("ir6-uid-invalid", "boundary: uidrange 0-4294967295 ends on the invalid uid (IR6)",
			a4+"table 10 uidrange 0-4294967295", kernel("EINVAL")),
		// IR7: fwmark masks.
		r4("ir7-fwmask-empty", "negative: fwmark 1/ is refused by ip (IR7)", a4+"table 10 fwmark 1/", invarg),
		r4("ir7-mark0-mask", "corner: fwmark 0/0xff sends a zero mark with a mask (IR7)",
			a4+"table 10 fwmark 0/0xff", ok),
		r4("ir7-mark-outside-mask", "corner: a mark with bits outside its mask is accepted (IR7)",
			a4+"table 10 fwmark 0x100/0xff", ok),
		// IR8: repeated words.
		r4("ir8-table-1000-10", "corner: table 1000 then table 10 keeps FRA_TABLE 1000 (IR8)",
			a4+"table 1000 table 10", ok),
		r4("ir8-table-10-1000", "positive: table 10 then table 1000 lands in 1000 (IR8)",
			a4+"table 10 table 1000", ok),
		r4("ir8-pref-dup", "corner: pref 100 pref 200 sends two FRA_PRIORITY (IR8)",
			"ip rule add to 198.51.100.0/24 pref 100 pref 200 table 10", ok),
		// IR9: interface names.
		r4("ir9-iif-slash", "negative: iif a/b is refused by ip without a newline (IR9)",
			a4+"table 10 iif a/b", invarg),
		r4("ir9-oif-15", "boundary: a 15-character oif is accepted for a missing device (IR9)",
			a4+"table 10 oif abcdefghijklmno", ok),
		r4("ir9-oif-16", "boundary: a 16-character oif is refused by ip (IR9)",
			a4+"table 10 oif abcdefghijklmnop", invarg),
		// IR10 and KR4: suppress_prefixlength.
		r4("ir10-suppl-200", "boundary: sup_pl 200 is past /32 and accepted (IR10, KR4)",
			a4+"table 10 sup_pl 200", ok),
		r6("ir10-suppl-200-v6", "boundary: IPv6 sup_pl 200 is past /128 and accepted (IR10, KR4)",
			a6+"table 10 sup_pl 200", ok),
		r4("ir10-suppl-neg", "negative: sup_pl -1 is refused by ip (IR10)", a4+"table 10 sup_pl -1", invarg),
		// IR11 and KR8: ports.
		r4("ir11-dport-mask", "positive: dport 80/0xff sends a port mask (IR11)", tcp4+"dport 80/0xff", ok),
		r4("ir11-sport-rev", "negative: a reversed sport range is refused by the kernel (IR11)",
			tcp4+"sport 100-50", kernel("EINVAL")),
		r4("ir11-dport-range-mask", "negative: a range with a mask is refused by ip (IR11)",
			tcp4+"dport 80-90/0xff", invarg),
		r4("ir11-dport-mask-bad", "negative: a port with bits outside its mask is refused by the kernel (IR11)",
			tcp4+"dport 81/0xf0", kernel("EINVAL")),
		r4("kr8-dport-65534", "boundary: dport 65534 is the largest port the kernel takes (KR8)",
			tcp4+"dport 65534", ok),
		r4("kr8-dport-65535", "boundary: dport 65535 is refused as a range (KR8)", tcp4+"dport 65535",
			kernel("EINVAL")),
		// IR12 and KR7: a partial del.
		r4("ir12-del-main", "corner: del table main removes the default main rule (IR12)",
			"ip rule del table main", ok),
		r4("kr7-del-pref0", "corner: del pref 0 removes the local rule (KR7)", "ip rule del pref 0", ok),
		// KR3: rule_exists and FIB_RULE_INVERT.
		r4("kr3-dup", "positive: the same rule twice is EEXIST (KR3)",
			"ip rule add from 198.51.100.0/24 pref 100 table 10", kernel("EEXIST"),
			"ip rule add from 198.51.100.0/24 pref 100 table 10"),
		r4("kr3-not-dup", "corner: not from after from at the same pref is EEXIST (KR3)",
			"ip rule add not from 198.51.100.0/24 pref 100 table 10", kernel("EEXIST"),
			"ip rule add from 198.51.100.0/24 pref 100 table 10"),
		// KR5: IPv4-only selectors on an IPv6 rule.
		r6("kr5-v6-realms", "corner: an IPv6 rule takes realms (KR5)",
			"ip -6 rule add from 2001:db8:2::/64 pref 100 realms 5 table 10", ok),
		r6("kr5-v6-tos", "corner: an IPv6 rule takes tos (KR5)",
			"ip -6 rule add from 2001:db8:2::/64 pref 100 tos 0x10 table 10", ok),
		// KR6: goto targets.
		r4("kr6-goto-missing", "corner: a goto to a missing pref is stored unresolved (KR6)",
			"ip rule add pref 100 goto 200", ok),
		r4("kr6-goto-self", "negative: a goto to its own pref is refused (KR6)",
			"ip rule add pref 100 goto 100", kernel("EINVAL")),
		r4("kr6-goto-back", "negative: a backward goto is refused (KR6)",
			"ip rule add pref 100 goto 50", kernel("EINVAL")),
	}
}
