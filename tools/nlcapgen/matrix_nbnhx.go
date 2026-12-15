package main

import (
	"strconv"
	"strings"
)

// The neighbour and nexthop write forms the neigh4, neigh6, nh4, nh6 and
// nhgrp spaces leave out (workbench breadth W12). A named family, as in
// matrix_linkaddrx.go. Each row pins a lead of the W12 bug-class sweep,
// written up in docs/netlink/upstream/iproute2-neigh-nexthop-write.md
// (NB1-NB5, NB10, NB11, NH1-NH11, NH15) and its kernel-*.md companions
// (NB6-NB10, NH12-NH15). iproute2's side is ip/ipneigh.c ipneigh_modify,
// ip/ipnexthop.c ipnh_modify, add_nh_group_attr, parse_nh_group_type_res
// and ipnh_list_flush, and lib/ll_addr.c ll_addr_a2n; the kernel's is
// net/core/neighbour.c neigh_add and neigh_delete and net/ipv4/nexthop.c
// rtm_to_nh_config and nh_check_attr_group.
//
// The neighbour fixture is neighSetup's veth pair; the nexthop one is
// routeSetup's dummy d0. Rows about what the kernel kept write values
// that differ from the defaults, so the readback tells applied from
// dropped.

// nbnhxIDs is "first/first+1/.../last", a group of nexthop ids.
func nbnhxIDs(first, last int) string {
	ids := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		ids = append(ids, strconv.Itoa(i))
	}
	return strings.Join(ids, "/")
}

// nbnhxNexthops is the setup step adding nexthops first..last, each
// "ip nexthop add id N " + spec.
func nbnhxNexthops(first, last int, spec string) string {
	steps := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		steps = append(steps, "ip nexthop add id "+strconv.Itoa(i)+" "+spec)
	}
	return strings.Join(steps, " && ")
}

// nbnhxLLAddr is an n-byte link-layer address, 0a:0b:...
func nbnhxLLAddr(n int) string {
	const hex = "0123456789abcdef"
	parts := make([]string, 0, n)
	for i := range n {
		b := 10 + i
		parts = append(parts, string(hex[b>>4])+string(hex[b&0xf]))
	}
	return strings.Join(parts, ":")
}

// nbnhxFamily: the W12 neighbour and nexthop write leads.
func nbnhxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	invarg := expIproute2Invarg
	kernel := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	ip := func(rc int) expect { return expect{RC: intp(rc), RefusedBy: refIproute2} }
	neighRB := readback{Name: "dump", Cmd: "ip -d neigh show"}
	proxyRB := readback{Name: "dump", Cmd: "ip -d neigh show proxy"}
	nhRB := readback{Name: "dump", Cmd: "ip -d nexthop show"}
	neigh := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("nbnhx", id, desc, cmd, append([]string{neighSetup}, pre...), exp, neighRB)
	}
	proxy := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("nbnhx", id, desc, cmd, append([]string{neighSetup}, pre...), exp, proxyRB)
	}
	nh := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("nbnhx", id, desc, cmd, append([]string{routeSetup}, pre...), exp, nhRB)
	}
	const mac1 = "02:00:00:00:00:01"
	members := "ip nexthop add id 21 via 192.0.2.1 dev d0 && ip nexthop add id 22 via 192.0.2.2 dev d0"
	devs127 := nbnhxNexthops(1, 127, "dev d0")
	fdb126 := nbnhxNexthops(1, 126, "via 192.0.2.1 fdb")
	return []row{
		// NB1: the fallback branch's help.
		neigh("nb1-help-skip", "corner: help before the address is skipped and .5 is added (NB1)",
			"ip neigh add help 192.0.2.5 lladdr "+mac1+" dev d0", ok),
		neigh("nb1-help-alone", "negative: help alone is an incomplete command, not usage (NB1)",
			"ip neigh add help", ip(255)),
		neigh("nb1-to", "positive: to before the address",
			"ip neigh add to 192.0.2.5 lladdr "+mac1+" dev d0", ok),
		// NB2: managed resets the state.
		neigh("nb2-nud-managed", "corner: managed after nud drops the nud, acked (NB2)",
			"ip neigh add 192.0.2.6 nud reachable managed dev d0", ok),
		neigh("nb2-managed-nud", "negative: nud permanent after managed is the kernel's (NB2)",
			"ip neigh add 192.0.2.6 managed nud permanent dev d0", kernel("EINVAL")),
		neigh("nb2-nud-dup", "corner: nud twice is no duplicate argument, the last wins (NB2)",
			"ip neigh add 192.0.2.6 lladdr "+mac1+" nud stale nud permanent dev d0", ok),
		// NB3: the invarg newline.
		neigh("nb3-proto-bogus", "negative: protocol bogus, the message ends in a newline (NB3)",
			"ip neigh add 192.0.2.1 lladdr "+mac1+" dev d0 protocol bogus", invarg),
		// NB4: exit(2) ends a -force batch.
		neigh("nb4-force-batch", "corner: the EEXIST on line 2 ends a -force batch, line 3 never runs (NB4)",
			"ip -force -batch b.txt", kernel("EEXIST"),
			batchFile("neigh add 192.0.2.1 lladdr "+mac1+" dev d0", "neigh add 192.0.2.1 lladdr "+mac1+" dev d0",
				"neigh add 192.0.2.2 lladdr 02:00:00:00:00:02 dev d0")),
		// NB5, NB6: the lladdr length.
		neigh("nb5-lladdr-21", "corner: 21 lladdr groups send 21 bytes from a 20-byte buffer (NB5)",
			"ip neigh add 192.0.2.9 lladdr "+nbnhxLLAddr(21)+" dev d0", ok),
		neigh("nb5-lladdr-20", "boundary: 20 lladdr groups fill the buffer",
			"ip neigh add 192.0.2.9 lladdr "+nbnhxLLAddr(20)+" dev d0", ok),
		neigh("nb6-lladdr-8", "corner: an 8-byte lladdr is acked and kept as 6 (NB6)",
			"ip neigh add 192.0.2.9 lladdr 02:00:00:00:00:01:02:03 dev d0", ok),
		neigh("nb6-lladdr-5", "negative: a 5-byte lladdr is the kernel's",
			"ip neigh add 192.0.2.9 lladdr 02:00:00:00:00 dev d0", kernel("EINVAL")),
		// NB7: the proxy path.
		proxy("nb7-proxy-dup", "corner: adding a proxy entry twice is acked, no EEXIST (NB7)",
			"ip neigh add proxy 192.0.2.7 dev d0", ok, "ip neigh add proxy 192.0.2.7 dev d0"),
		neigh("nb7-dup", "negative: adding an entry twice is EEXIST",
			"ip neigh add 192.0.2.7 lladdr "+mac1+" dev d0", kernel("EEXIST"),
			"ip neigh add 192.0.2.7 lladdr "+mac1+" dev d0"),
		proxy("nb7-proxy-change", "corner: change of a missing proxy entry creates it (NB7)",
			"ip neigh change proxy 192.0.2.8 dev d0", ok),
		proxy("nb7-proxy-lladdr", "corner: a proxy entry's lladdr and nud are acked and dropped (NB7)",
			"ip neigh add proxy 192.0.2.9 dev d0 lladdr 02:00:00:00:00:09 nud reachable", ok),
		// NB8: use drops the update.
		neigh("nb8-replace-use", "corner: replace with use drops the lladdr and the permanent state (NB8)",
			"ip neigh replace 192.0.2.12 lladdr 02:00:00:00:00:0c nud permanent dev d0 use", ok),
		neigh("nb8-replace", "positive: the same replace without use is permanent",
			"ip neigh replace 192.0.2.12 lladdr 02:00:00:00:00:0c nud permanent dev d0", ok),
		// NB9: protocol 0.
		neigh("nb9-proto-clear", "corner: replace with protocol 0 keeps proto static (NB9)",
			"ip neigh replace 192.0.2.11 lladdr 02:00:00:00:00:0b dev d0 protocol 0", ok,
			"ip neigh add 192.0.2.11 lladdr 02:00:00:00:00:0b dev d0 protocol static"),
		neigh("nb9-proto-change", "positive: replace with protocol 99 changes it",
			"ip neigh replace 192.0.2.11 lladdr 02:00:00:00:00:0b dev d0 protocol 99", ok,
			"ip neigh add 192.0.2.11 lladdr 02:00:00:00:00:0b dev d0 protocol static"),
		// NB10: del with add keywords.
		neigh("nb10-del-mismatch", "corner: del with a different lladdr, nud and router still deletes (NB10)",
			"ip neigh del 192.0.2.1 lladdr 02:00:00:00:00:99 nud stale router dev d0", ok,
			"ip neigh add 192.0.2.1 lladdr "+mac1+" dev d0"),
		// NB11: the nud names.
		neigh("nb11-nud-p", "corner: nud p is permanent, not probe (NB11)",
			"ip neigh add 192.0.2.3 lladdr "+mac1+" nud p dev d0", ok),
		neigh("nb11-nud-s", "negative: nud s is refused though stale is the only s state (NB11)",
			"ip neigh add 192.0.2.3 lladdr "+mac1+" nud s dev d0", invarg),
		neigh("nb11-nud-010", "corner: nud 010 is octal 8, NUD_DELAY (NB11)",
			"ip neigh add 192.0.2.3 lladdr "+mac1+" nud 010 dev d0", ok),
		neigh("nb11-nud-stale", "positive: nud stale",
			"ip neigh add 192.0.2.3 lladdr "+mac1+" nud stale dev d0", ok),

		// NH1: -4 and a group.
		nh("nh1-v4-group", "corner: -4 sets a group's family and the kernel refuses it (NH1)",
			"ip -4 nexthop add id 100 group 21", kernel("EINVAL"), members),
		nh("nh1-group", "positive: the same group without -4",
			"ip nexthop add id 100 group 21", ok, members),
		// NH2: dev sets the family before via.
		nh("nh2-dev-via6", "corner: dev before an IPv6 via parses it as inet, after the dev lookup (NH2)",
			"ip nexthop add id 9 dev d0 via 2001:db8:1::1", expect{RC: intp(1), RefusedBy: refAckThenFail}),
		nh("nh2-via6-dev", "positive: the IPv6 via before dev",
			"ip nexthop add id 9 via 2001:db8:1::1 dev d0", ok),
		// NH3: the group's message.
		nh("nh3-group-x", "negative: group 21/22/x names only 21, and ends in a newline (NH3)",
			"ip nexthop add id 10 group 21/22/x", invarg, members),
		// NH4: the weight.
		nh("nh4-weight-65536", "corner: weight 65536 passes ip and is 0xffff, which the kernel refuses (NH4)",
			"ip nexthop add id 100 group 21,65536/22", kernel("EINVAL"), members),
		nh("nh4-weight-65535", "boundary: weight 65535, the largest the kernel takes",
			"ip nexthop add id 100 group 21,65535/22", ok, members),
		nh("nh4-weight-65537", "negative: weight 65537 is ip's",
			"ip nexthop add id 100 group 21,65537/22", invarg, members),
		// NH5: unchecked addattr past the 1048-byte request.
		nh("nh5-id-dropped", "corner: id after a 127-member group is dropped and the kernel picks one (NH5)",
			"ip nexthop add group "+nbnhxIDs(1, 127)+" id 1000", ok, devs127),
		nh("nh5-hwstats-dropped", "corner: hw_stats after a 126-member group is dropped (NH5)",
			"ip nexthop add id 1000 group "+nbnhxIDs(1, 126)+" hw_stats on", ok, devs127),
		nh("nh5-type-dropped", "corner: type resilient after a 126-member group is dropped, an mpath group (NH5)",
			"ip nexthop add id 1000 group "+nbnhxIDs(1, 126)+" type resilient", ok, devs127),
		nh("nh5-group-125", "boundary: hw_stats after a 125-member group fits",
			"ip nexthop add id 1000 group "+nbnhxIDs(1, 125)+" hw_stats on", ok, devs127),
		// NH6: the nest at exactly 1048 bytes.
		nh("nh6-nest-1048", "corner: the resilient nest of a full request writes past it (NH6)",
			"ip nexthop add id 1000 fdb group "+nbnhxIDs(1, 126)+" type resilient buckets 128", ok, fdb126),
		// NH7: parse_on_off's rc.
		nh("nh7-hwstats-maybe", "negative: hw_stats maybe returns -EINVAL from ipnh_modify, exit 22 where the other errors give 255 (NH7)",
			"ip nexthop add id 100 group 21 hw_stats maybe", ip(22), members),
		// NH8: the empty reason.
		nh("nh8-bogus", "negative: an unknown word gets an empty reason (NH8)",
			"ip nexthop add id 1 bogus", invarg),
		nh("nh8-id-x", "negative: id x", "ip nexthop add id x dev d0", invarg),
		// NH9-NH11: list and flush.
		nh("nh9-flush-dev-id", "corner: flush dev d0 id 5 deletes 5 on d1 (NH9)",
			"ip nexthop flush dev d0 id 5", ok,
			"ip link add d1 type dummy && ip link set d1 up && ip nexthop add id 5 dev d1"),
		nh("nh10-flush-static", "negative: flush protocol static takes no name (NH10)",
			"ip nexthop flush protocol static", invarg),
		nh("nh10-list-260", "corner: list protocol 260 can never match a u8 (NH10)",
			"ip nexthop list protocol 260", ok, "ip nexthop add id 1 dev d0 protocol 4"),
		nh("nh10-flush-4", "positive: flush protocol 4",
			"ip nexthop flush protocol 4", ok, "ip nexthop add id 1 dev d0 protocol 4"),
		nh("nh11-flush-cascade", "corner: the group gone with its member is ENOENT, still Flushed and rc 0 (NH11)",
			"ip nexthop flush protocol 4", expect{RC: intp(0), Errno: "ENOENT", RefusedBy: refKernelIgnored},
			"ip nexthop add id 1 dev d0 protocol 4 && ip nexthop add id 100 group 1 protocol 4"),
		// NH12-NH14: the kernel's.
		nh("nh12-single-resilient", "corner: type resilient buckets 0 on a single nexthop is acked unparsed (NH12)",
			"ip nexthop add id 7 dev d0 type resilient buckets 0", ok),
		nh("nh12-group-buckets0", "negative: buckets 0 on a group is the kernel's",
			"ip nexthop add id 100 group 21 type resilient buckets 0", kernel("EINVAL"), members),
		nh("nh13-group-onlink", "corner: onlink on a group is acked and dropped (NH13)",
			"ip nexthop add id 100 group 21 onlink", ok, members),
		nh("nh14-via-zero4", "corner: via 0.0.0.0 is acked as a device nexthop (NH14)",
			"ip nexthop add id 8 via 0.0.0.0 dev d0", ok),
		nh("nh14-via-zero6", "corner: via :: is acked as a device nexthop (NH14)",
			"ip -6 nexthop add id 8 via :: dev d0", ok),
		// NH15: no duparg.
		nh("nh15-id-dup", "corner: id 1 id 2 is two NHA_ID, the kernel takes 2 (NH15)",
			"ip nexthop add id 1 id 2 dev d0", ok),
		nh("nh15-del-dup", "corner: del id 5 id 6 deletes only 6 (NH15)",
			"ip nexthop del id 5 id 6", ok, "ip nexthop add id 5 dev d0 && ip nexthop add id 6 dev d0"),
	}
}
