package main

import (
	"slices"
	"strings"
)

// The bridge port write space (gobridge 26C): `bridge link set` and
// `bridge mst set`, both one RTM_SETLINK for PF_BRIDGE, in one corpus
// directory, ws/brlinkwrite.
//
// bridge's side is bridge/link.c's brlink_modify (with parse_stp_state)
// and bridge/mst.c's mst_set, plus lib/utils.c's parse_on_off. The
// kernel's side is net/core/rtnetlink.c's rtnl_bridge_setlink, then
// net/bridge/br_netlink.c's br_setlink and br_setport (the port flags,
// then cost, priority and state, each range-checked by br_stp_if.c), and
// br_mst.c's br_mst_process for the MST entry.
//
// Each write is the captured command; its setup is in Pre, and a readback
// (`bridge -d link show`, or `bridge mst show dev d1`) records what the
// kernel kept. The rows pin the plan's leads
// (docs/netlink/upstream/iproute2-bridge-write.md, B77-B90, K18-K24): the
// narrowed numbers (B77-B80, B83, B87), hwmode wiping master (B81), the
// always-sent PROTINFO (B82), on/off's rc 234 (B84), usage on an unknown
// word (B85), mst's MSTI check reading the state (B86), `mst s` (B88), the
// device texts (B89) and dev checked last (B90).
//
// Writes are plain only: bridge prints nothing for a write, so -j adds
// nothing. Determinism: fixed MACs, addrgenmode none before up, STP off
// unless the row is about STP, no packets.

// brLinkWriteModules are the modules the rows use.
var brLinkWriteModules = []string{"bridge"}

// brLwFix is br0 (VLAN filtering, MST off) with ports d1 and d2, up.
var brLwFix = []string{brCreate(false), brPorts("d1", "d2")}

// brLwStpFix is brLwFix with kernel STP on: the kernel refuses a port state
// while it runs STP itself (K21).
var brLwStpFix = append(clonePre(brLwFix), "ip link set br0 type bridge stp_state 1")

// brLwDownFix is brLwFix with d1 down: a state change on a port that is not
// running is ENETDOWN (K21).
var brLwDownFix = append(clonePre(brLwFix), "ip link set d1 down")

// brLwVlans: vid 10 and 20 on d1 and on br0 itself, so that `bridge vlan
// global set` can map vid 10.
const brLwVlans = "bridge vlan add dev d1 vid 10 && bridge vlan add dev d1 vid 20" +
	" && bridge vlan add dev br0 vid 10 self && bridge vlan add dev br0 vid 20 self"

// brLwMstFix is MST on at creation (it cannot change once a port has
// VLANs), vid 10 mapped to MSTI 5; vid 20 stays in MSTI 0, the CST.
var brLwMstFix = []string{brCreate(true), brPorts("d1", "d2"), brLwVlans,
	"bridge vlan global set dev br0 vid 10 msti 5"}

// brLwMstOffFix has the same VLANs with MST off (K20).
var brLwMstOffFix = []string{brCreate(false), brPorts("d1", "d2"), brLwVlans}

// brLinkWriteOnOff are brlink_modify's parse_on_off words, in its order.
var brLinkWriteOnOff = []string{
	"guard", "hairpin", "fastleave", "root_block", "learning", "learning_sync", "flood",
	"mcast_flood", "bcast_flood", "mcast_to_unicast", "neigh_suppress", "neigh_vlan_suppress",
	"neigh_forward_grat", "vlan_tunnel", "isolated", "locked", "mab",
}

// brLinkWriteKeywords are every keyword brlink_modify's loop tests, for the
// space test.
var brLinkWriteKeywords = slices.Concat(brLinkWriteOnOff, []string{
	"dev", "mcast_router", "mcast_max_groups", "cost", "priority", "state", "hwmode", "self", "master",
	"backup_port", "nobackup_port", "backup_nhid",
})

// brStpStates are parse_stp_state's names, by value.
var brStpStates = []string{"disabled", "listening", "learning", "forwarding", "blocking"}

// The readbacks: every port's protinfo, or d1's MST states.
var (
	brLinkReadback = []readback{{Name: "link", Cmd: "bridge -d link show"}}
	brMstReadback  = []readback{{Name: "mst", Cmd: "bridge mst show dev d1"}}
)

// brlinkwriteSpace: bridge link set and mst set.
func brlinkwriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, fix, words string, pre []string, r []readback) {
		val := bc(kind, fix, words, pre)
		cmds = append(cmds, val)
		rb[val.Name] = r
	}
	link := func(kind brKind, words string) {
		add(kind, "brl", strings.TrimSpace("link set dev d1 "+words), brLwFix, brLinkReadback)
	}
	mst := func(kind brKind, words string) {
		add(kind, "brmst", "mst set dev d1 "+words, brLwMstFix, brMstReadback)
	}

	// Each on/off word, on then off. mab on needs locked and learning (K19),
	// so it is a negative below and here comes with them.
	for _, w := range brLinkWriteOnOff {
		if w != "mab" {
			link(brPos, w+" on")
		}
		link(brPos, w+" off")
	}
	link(brPos, "locked on learning on mab on")
	// The numbers, in range.
	for _, w := range []string{"cost 1", "cost 5", "cost 65535", "priority 0", "priority 3", "priority 63",
		"mcast_router 0", "mcast_router 1", "mcast_router 2", "mcast_router 3",
		"mcast_max_groups 0", "mcast_max_groups 9"} {
		link(brPos, w)
	}
	for i, s := range brStpStates {
		link(brPos, "state "+s)
		link(brPos, "state "+string(rune('0'+i)))
	}
	// Backups, flags, aliases, several words at once (attribute order).
	link(brPos, "backup_port d2")
	add(brPos, "brl", "link set dev d1 nobackup_port", append(clonePre(brLwFix), "bridge link set dev d1 backup_port d2"),
		brLinkReadback)
	link(brPos, "backup_nhid 10") // stored unchecked: no nexthop 10 exists
	link(brPos, "master cost 9")
	add(brPos, "brl", "link change dev d1 hairpin on", brLwFix, brLinkReadback)
	add(brCorner, "brl", "link s dev d1 cost 8", brLwFix, brLinkReadback)
	link(brPos, "cost 9 priority 4 hairpin on learning off state forwarding mcast_router 2 isolated on")
	link(brPos, "neigh_suppress on mcast_max_groups 7 backup_port d2 backup_nhid 3 guard on")
	// B82: nothing to set is an empty PROTINFO, acked.
	link(brCorner, "")
	// The bridge itself with self: br_setlink ignores PROTINFO when there is
	// no port, so the cost is acked and dropped (K23).
	add(brCorner, "brl", "link set dev br0 self cost 5", brLwFix, brLinkReadback)
	// The narrowings bridge sends nothing for, or sends wrapped and the
	// kernel accepts: rc 0.
	for _, w := range []string{
		"cost 0", "cost x", // B78: not sent
		"priority -1", "priority 40000", // B79: wraps negative, not sent
		"state 200", "state 128", "state -1", // B80: wraps negative, not sent
		"mcast_router abc", "mcast_router 200", // B77: atoi 0 is sent; -56 is not
		"mcast_max_groups -1", // B83: not sent
	} {
		link(brBoundary, w)
	}

	// mst set: every state by name and number in MSTI 5.
	for i, s := range brStpStates {
		mst(brPos, "msti 5 state "+s)
		mst(brPos, "msti 5 state "+string(rune('0'+i)))
	}
	add(brCorner, "brmst", "mst s dev d1 msti 5 state 3", brLwMstFix, brMstReadback) // B88
	mst(brCorner, "bogus msti 5 state 3")                                            // an unknown word is ignored
	mst(brBoundary, "msti 1 state 3")
	mst(brBoundary, "msti 4094 state 3") // no VLAN maps to it: acked, nothing changes (K24)

	// Batches.
	linkBatch := bb(brPos, "brl", "set-show", "", false, batchFile(
		"link set dev d1 cost 9 hairpin on",
		"link show dev d1"), brLwFix)
	mstBatch := bb(brPos, "brmst", "set-show", "", false, batchFile(
		"mst set dev d1 msti 5 state 3",
		"mst show dev d1"), brLwMstFix)
	cmds = append(cmds, linkBatch, mstBatch)
	rb[linkBatch.Name] = brLinkReadback
	rb[mstBatch.Name] = brMstReadback

	ack := expect{RC: intp(255), RefusedBy: refAckThenFail}
	onoff := expect{RC: intp(234), RefusedBy: refAckThenFail}
	kern := func(errno, extack string) expect {
		return expect{RC: intp(255), Errno: errno, Extack: extack, RefusedBy: refKernel}
	}
	linkBad := func(words string, exp expect, why string) badValue {
		return brBad("brl", "link set dev d1 "+words, brLwFix, exp, why)
	}
	mstBad := func(words string, exp expect, why string) badValue {
		return brBad("brmst", "mst set dev d1 "+words, brLwMstFix, exp, why)
	}
	mabMsg := "Bridge port must be locked and have learning enabled when MAB is enabled"
	rangeMsg := "integer out of range"
	bad := []badValue{
		// The kernel's refusals.
		linkBad("self", kern("ENOTSUP", ""), "self on a dummy: no ndo_bridge_setlink (K18)"),
		linkBad("hwmode veb", kern("ENOTSUP", ""), "hwmode is self (K18)"),
		linkBad("master hwmode vepa", kern("ENOTSUP", ""), "hwmode wipes master: self alone (B81, K18)"),
		linkBad("hwmode vepa master", kern("ENOTSUP", ""), "master then self: the master half applies, self fails (B81)"),
		linkBad("mab on", kern("EINVAL", mabMsg), "MAB without locked and learning (K19)"),
		linkBad("cost 65536", kern("ERANGE", ""), "above BR_MAX_PATH_COST (K22)"),
		linkBad("cost -1", kern("ERANGE", ""), "atoi -1 is 0xffffffff in a __u32 (B78, K22)"),
		linkBad("priority 64", kern("ERANGE", ""), "above BR_MAX_PORT_PRIORITY (K22)"),
		linkBad("priority 70000", kern("ERANGE", ""), "70000 is 4464 in a __s16 (B79, K22)"),
		linkBad("state 5", kern("EINVAL", ""), "above BR_STATE_BLOCKING"),
		linkBad("state 300", kern("EINVAL", ""), "300 is 44 in a __s8 (B80)"),
		linkBad("mcast_router 4", kern("EINVAL", ""), "no router type 4 (K22)"),
		linkBad("mcast_router 300", kern("EINVAL", ""), "300 is 44 in a __s8 (B77)"),
		brBad("brlstp", "link set dev d1 state forwarding", brLwStpFix, kern("EBUSY", ""), "kernel STP owns the state (K21)"),
		brBad("brldown", "link set dev d1 state forwarding", brLwDownFix, kern("ENETDOWN", ""), "the port is down (K21)"),
		brBad("brldown", "link set dev d1 state disabled", brLwDownFix, kern("ENETDOWN", ""),
			"not running: even disabled is refused (K21)"),
		brBad("brl", "link set dev br0 cost 5", brLwFix, kern("ENOTSUP", ""), "the bridge has no master (K23)"),
		brBad("brmstoff", "mst set dev d1 msti 5 state 3", brLwMstOffFix,
			kern("EBUSY", "Can't modify MST state when MST is disabled"), "MST off (K20)"),
		mstBad("msti 0 state 3", kern("ERANGE", rangeMsg), "MSTI 0 is the CST: the policy's range is 1-4094"),
		mstBad("msti -1 state 3", kern("ERANGE", rangeMsg), "-1 is 65535 in a __u16 (B87)"),
		mstBad("msti 70000 state 3", kern("ERANGE", rangeMsg), "70000 is 4464 in a __u16 (B87)"),
		mstBad(`msti "" state 3`, kern("ERANGE", rangeMsg), "the MSTI check reads the state: MSTI 0 is sent (B86)"),
		mstBad("msti 5 state 5", kern("ERANGE", rangeMsg), "above BR_STATE_BLOCKING: the policy"),
		mstBad("msti 5 state 255", kern("ERANGE", rangeMsg), "UINT8_MAX passes bridge, not the policy"),
		// bridge's own refusals, each after ll_init_map.
		linkBad("bogus on", ack, "an unknown word is usage (B85)"),
		linkBad("hairpin maybe", onoff, "parse_on_off returns -EINVAL: rc 234 (B84)"),
		linkBad("state bogus", ack, "Error: invalid STP port state"),
		linkBad("hwmode x", ack, "Mode argument must be vepa or veb"),
		linkBad("mcast_max_groups 4294967295", ack, "get_s32 overflows: invarg (B83)"),
		linkBad("backup_nhid abc", ack, "invarg"),
		linkBad("help", ack, "help is not a keyword: usage"),
		brBad("brl", "link set cost 5", brLwFix, ack, "Device is a required argument, after the loop (B90)"),
		brBad("brl", "link set cost 5 hairpin maybe", brLwFix, onoff, "the loop's 234 comes before dev's check (B90)"),
		brBad("brl", "link set dev", brLwFix, ack, "dev with no value: NEXT_ARG"),
		brBad("brl", "link set dev nosuch cost 5", brLwFix, expBridgeENODEV, "Cannot find bridge device (B89)"),
		linkBad("backup_port nosuch", expBridgeENODEV, "Error: device nosuch does not exist (B89)"),
		brBad("brmst", "mst set dev nosuch msti 5 state 3", brLwMstFix, expBridgeENODEV, "nodev: Cannot find device (B89)"),
		mstBad("msti 5", ack, "no state: the required-arguments text"),
		brBad("brmst", "mst set msti 5 state 3", brLwMstFix, ack, "no dev: the required-arguments text"),
		mstBad("msti abc state 3", ack, "Error: invalid MSTI"),
		mstBad(`msti 5 state ""`, ack, "an empty state fails the MSTI check (B86)"),
		mstBad("msti 5 state 256", ack, "above UINT8_MAX: invalid STP port state"),
		mstBad("msti 5 state -1", ack, "negative: invalid STP port state"),
		mstBad("msti 5 state bogus", ack, "parse_stp_state: invalid STP port state"),
		mstBad("help", ack, "help: usage"),
		brBad("brmst", "mst set dev", brLwMstFix, ack, "dev with no value: NEXT_ARG"),
		// Batches.
		bbBad("brl", "onoff-force", "-force", false, batchFile(
			"link set dev d1 hairpin maybe",
			"link set dev d1 hairpin on"), brLwFix, expect{RC: intp(1), RefusedBy: refAckThenFail},
			"234 is a return: -force carries on, the batch is rc 1 (B84)"),
		bbBad("brl", "usage-force", "-force", false, batchFile(
			"link set dev d1 bogus on",
			"link set dev d1 hairpin on"), brLwFix, ack,
			"usage exits: the batch ends at the first line (B85)"),
		bbBad("brl", "partial-force", "-d -force", false, batchFile(
			"link set dev d1 hairpin on cost 70000",
			"link show dev d1"), brLwFix, expect{RC: intp(1), Errno: "ERANGE", RefusedBy: refKernel},
			"br_setport applies the flags before the cost's ERANGE: the -d show has hairpin on (K25)"),
	}

	sp := &space{
		Name: "brlinkwrite",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  bad,
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		var pre []string
		for _, val := range vals {
			pre = append(pre, val.Pre...)
		}
		r := row{
			Cmd:      strings.TrimSpace("bridge " + vals[len(vals)-1].Arg),
			Proto:    "route",
			Modules:  brLinkWriteModules,
			Expect:   expect{RC: intp(0), RefusedBy: refNone},
			Axes:     mergeFacts(vals),
			Readback: rb[vals[len(vals)-1].Name],
		}
		for _, p := range pre {
			r.Pre = append(r.Pre, preStep{Cmd: p})
		}
		return r
	}
	return sp
}
