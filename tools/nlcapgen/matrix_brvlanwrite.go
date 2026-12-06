package main

import "strings"

// The bridge vlan write space (gobridge 27C): `bridge vlan add`, `del`,
// `set` and `global set`, in one corpus directory, ws/brvlanwrite.
//
// bridge's side is bridge/vlan.c: vlan_modify (add, del: RTM_SETLINK or
// RTM_DELLINK, IFLA_AF_SPEC with VLAN_INFO or TUNNEL_INFO, with
// parse_tunnel_info), vlan_option_set (set: RTM_NEWVLAN, BRIDGE_VLANDB_ENTRY)
// and vlan_global_option_set (global set: RTM_NEWVLAN,
// BRIDGE_VLANDB_GLOBAL_OPTIONS), plus lib/utils.c's get_u8/u16/u32/u64 and
// parse_on_off. The kernel's side is net/core/rtnetlink.c's
// rtnl_bridge_setlink and rtnl_bridge_dellink, net/bridge/br_netlink.c's
// br_setlink, br_dellink, br_afspec and br_process_vlan_info,
// br_netlink_tunnel.c, and br_vlan.c's br_vlan_rtm_process with
// br_vlan_options.c's per-vlan and global options.
//
// Each write is the captured command; its setup is in Pre, and one readback
// records what the kernel kept: `bridge vlan show` for add and del, `bridge
// vlan tunnelshow dev vx0` for a tunnel mapping, `bridge -d vlan show` for
// set, and `bridge vlan global show dev br0` for global set. The rows pin
// the leads of docs/netlink/upstream/iproute2-bridge-write.md, increment 27
// (B91-B104, K29-K43).
//
// Writes are plain only. Determinism: fixed MACs, addrgenmode none before
// up, STP off unless the row is about STP, no packets.

// brVlanWriteModules are the modules the rows use.
var brVlanWriteModules = []string{"bridge", "vxlan"}

// brVwVlans: vid 10, 20 and 30-40 on d1 and on br0 itself.
const brVwVlans = "bridge vlan add dev d1 vid 10 && bridge vlan add dev d1 vid 20 && bridge vlan add dev d1 vid 30-40" +
	" && bridge vlan add dev br0 vid 10 self && bridge vlan add dev br0 vid 20 self && bridge vlan add dev br0 vid 30-40 self"

// brvFix is br0 (VLAN filtering on, MST off) with ports d1 and d2, and the
// brVwVlans.
var brvFix = []string{brCreate(false), brPorts("d1", "d2"), brVwVlans}

// brvOffFix is brvFix with VLAN filtering turned off (K32).
var brvOffFix = append(clonePre(brvFix), "ip link set br0 type bridge vlan_filtering 0")

// brvStpFix is brvFix with kernel STP on: a vlan state is the kernel's (K35).
var brvStpFix = append(clonePre(brvFix), "ip link set br0 type bridge stp_state 1")

// brvMstFix is MST on at creation (it cannot change once a port has
// VLANs), vid 10 mapped to MSTI 5 (K35, K41).
var brvMstFix = []string{brCreate(true), brPorts("d1", "d2"), brVwVlans,
	"bridge vlan global set dev br0 vid 10 msti 5"}

// brvMcFix is brvFix with per-VLAN multicast snooping (K38, K42).
var brvMcFix = append(clonePre(brvFix), "ip link set br0 type bridge mcast_vlan_snooping 1",
	"bridge vlan global set dev br0 vid 10 mcast_snooping 1")

// brvHoleFix has vid 13 missing from 10-20, on d1 and on br0 (K34, K40).
var brvHoleFix = []string{brCreate(false), brPorts("d1", "d2"),
	"bridge vlan add dev d1 vid 10-12 && bridge vlan add dev d1 vid 14-20" +
		" && bridge vlan add dev br0 vid 10-12 self && bridge vlan add dev br0 vid 14-20 self"}

// brvLoneFix is brvFix with d9, a dummy outside the bridge.
var brvLoneFix = append(clonePre(brvFix),
	"ip link add d9 address 02:00:00:00:01:09 type dummy && ip link set d9 addrgenmode none && ip link set d9 up")

// brvTunFix adds vx0, an external vxlan port with vlan_tunnel on and vids
// 10-20, no mappings (K33). A vid must be on the port before its mapping.
var brvTunFix = []string{brCreate(false), brPorts("d1", "d2"),
	"ip link add vx0 address 02:00:00:00:01:10 type vxlan external dstport 4789" +
		" && ip link set vx0 addrgenmode none && ip link set vx0 master br0 && ip link set vx0 up",
	"bridge link set dev vx0 vlan_tunnel on",
	"bridge vlan add dev vx0 vid 10-20"}

// brvTunMapFix is brvTunFix with vid 10 mapped to tunnel id 1010.
var brvTunMapFix = append(clonePre(brvTunFix), "bridge vlan add dev vx0 vid 10 tunnel_info id 1010")

// The readbacks, by write.
var (
	brVlanReadback   = []readback{{Name: "vlan", Cmd: "bridge vlan show"}}
	brTunnelReadback = []readback{{Name: "tunnel", Cmd: "bridge vlan tunnelshow dev vx0"}}
	brOptsReadback   = []readback{{Name: "opts", Cmd: "bridge -d vlan show"}}
	brGlobalReadback = []readback{{Name: "global", Cmd: "bridge vlan global show dev br0"}}
)

// brVlanWriteFixes are the fixtures by name.
var brVlanWriteFixes = map[string][]string{
	"brv": brvFix, "brvoff": brvOffFix, "brvstp": brvStpFix, "brvmst": brvMstFix, "brvmc": brvMcFix,
	"brvhole": brvHoleFix, "brvlone": brvLoneFix, "brvtun": brvTunFix, "brvtunmap": brvTunMapFix,
}

// The keywords each command's loop tests, for the space test.
var (
	brVlanModifyKeywords = []string{"dev", "vid", "self", "master", "pvid", "untagged", "tunnel_info"}
	brVlanSetKeywords    = []string{"dev", "vid", "state", "mcast_router", "mcast_max_groups", "neigh_suppress",
		"neigh_forward_grat"}
	brVlanGlobalKeywords = []string{"dev", "vid", "mcast_snooping", "mcast_querier", "mcast_igmp_version",
		"mcast_mld_version", "mcast_last_member_count", "mcast_startup_query_count",
		"mcast_last_member_interval", "mcast_membership_interval", "mcast_querier_interval",
		"mcast_query_interval", "mcast_query_response_interval", "mcast_startup_query_interval", "msti"}
)

// brVlanReadbackFor is the readback an accepted write gets.
func brVlanReadbackFor(words string) []readback {
	switch {
	case strings.Contains(words, "global "):
		return brGlobalReadback
	case strings.HasPrefix(words, "vlan se"):
		return brOptsReadback
	case strings.Contains(words, "tunnel_info"), strings.Contains(words, "dev vx0"):
		return brTunnelReadback
	}
	return brVlanReadback
}

// brvlanwriteSpace: bridge vlan add, del, set and global set.
func brvlanwriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, fix, words string) {
		val := bc(kind, fix, words, brVlanWriteFixes[fix])
		cmds = append(cmds, val)
		rb[val.Name] = brVlanReadbackFor(words)
	}

	// vlan add and del: each flag, a range, the bridge itself.
	for _, w := range []string{
		"vlan add dev d1 vid 50", "vlan add dev d1 vid 50-60", "vlan add dev d1 vid 50 pvid",
		"vlan add dev d1 vid 50 untagged", "vlan add dev d1 vid 50 pvid untagged", "vlan add dev d1 vid 50-60 untagged",
		"vlan add dev br0 vid 50 self", "vlan add dev br0 vid 50-60 self untagged", "vlan add dev d1 vid 50 master",
		"vlan add dev d2 vid 10", "vlan add dev d1 vid 10 pvid",
		"vlan del dev d1 vid 10", "vlan del dev d1 vid 30-40", "vlan del dev br0 vid 10 self",
		"vlan del dev d1 vid 10 master", "vlan delete dev d1 vid 20", "vlan del dev d1 vid 1", "vlan del dev d1 vid 35-38",
	} {
		add(brPos, "brv", w)
	}
	for _, w := range []string{
		"vlan add dev d1 vid 1",         // re-adding the default pvid without flags clears them
		"vlan add dev d1 vid 4094",      // the top valid vid
		"vlan add dev d1 vid 4000-4094", // a range to the top
		"vlan add dev d1 vid 50abc",     // B95: atoi stops at the letters
		"vlan add dev d1 vid 50-60-70",  // B95: the end is atoi("60-70")
		"vlan del dev d1 vid 50",        // K30: a vid the port lacks is acked
		"vlan del dev d1 vid 25-28",     // K30: a range the port lacks
	} {
		add(brBoundary, "brv", w)
	}
	for _, w := range []string{
		"vlan a dev d1 vid 50",                 // a prefix is add
		"vlan d dev d1 vid 20",                 // a prefix is delete
		"vlan del dev d1 vid 10 pvid",          // flags on a delete are sent and ignored
		"vlan add dev d1 vid 5-8 vid 3",        // B96: the range state survives: 3-8
		"vlan add dev d1 vid 50 h untagged",    // B100: h swallows untagged
		"vlan add dev d1 vid 50 bogus",         // an unknown word is ignored
		"vlan add dev d1 vid 50 dev d2",        // the last dev wins
		"vlan add dev d1 untagged vid 50 pvid", // flags anywhere
	} {
		add(brCorner, "brv", w)
	}
	add(brPos, "brvoff", "vlan add dev d1 vid 50") // K32: no VLAN filtering, still stored
	add(brPos, "brvoff", "vlan del dev d1 vid 1")

	// Tunnel mappings.
	for _, w := range []string{
		"vlan add dev vx0 vid 10 tunnel_info id 1010", "vlan add dev vx0 vid 10-12 tunnel_info id 1010-1012",
		"vlan add dev vx0 vid 15 tunnel_info id 0x10",
	} {
		add(brPos, "brvtun", w)
	}
	add(brBoundary, "brvtun", "vlan add dev vx0 vid 10 tunnel_info id 16777215")
	add(brBoundary, "brvtun", "vlan add dev vx0 vid 10 tunnel_info id 0")
	add(brCorner, "brvtun", "vlan add dev vx0 vid 10 tunnel_info i 1010")                // id by prefix
	add(brCorner, "brvtun", "vlan add dev vx0 vid 10 tunnel_info id 1010 pvid untagged") // B98: the flags are dropped
	add(brCorner, "brvtun", "vlan add dev vx0 vid 10 tunnel_info id 1010-1020")          // B98: the end id is dropped
	add(brPos, "brvtunmap", "vlan del dev vx0 vid 10 tunnel_info id 1010")               // the mapping goes
	add(brPos, "brvtunmap", "vlan del dev vx0 vid 10")                                   // the vid and its mapping go
	add(brCorner, "brvtunmap", "vlan del dev vx0 vid 11 tunnel_info id 1011")            // an unmapped vid

	// vlan set: each option on d1's vid 10.
	for i, s := range brStpStates {
		add(brPos, "brv", "vlan set dev d1 vid 10 state "+s)
		add(brPos, "brv", "vlan set dev d1 vid 10 state "+string(rune('0'+i)))
	}
	for _, w := range []string{
		"vlan set dev d1 vid 10 neigh_suppress on", "vlan set dev d1 vid 10 neigh_suppress off",
		"vlan set dev d1 vid 10 neigh_forward_grat on", "vlan set dev d1 vid 10 neigh_forward_grat off",
		"vlan set dev d1 vid 30-40 state blocking", "vlan set dev br0 vid 10 state 3",
		"vlan set dev d1 vid 10 neigh_suppress on state 3", "vlan set dev d1 vid 10 state 3 neigh_suppress on",
		"vlan set dev d1 vid 10 mcast_router 2", // per-VLAN snooping off
	} {
		add(brPos, "brv", w)
	}
	for _, w := range []string{
		"vlan set dev d1 vid 10 mcast_router 0", "vlan set dev d1 vid 10 mcast_router 1",
		"vlan set dev d1 vid 10 mcast_router 3", "vlan set dev br0 vid 10 mcast_router 2",
		"vlan set dev d1 vid 10 mcast_max_groups 9", "vlan set dev d1 vid 10 mcast_max_groups 0",
		"vlan set dev d1 vid 10 mcast_router 2 mcast_max_groups 7 neigh_suppress on state forwarding",
	} {
		add(brPos, "brvmc", w)
	}
	add(brBoundary, "brvmc", "vlan set dev d1 vid 10 mcast_max_groups 4294967295")
	add(brBoundary, "brvmc", "vlan set dev d1 vid 10 mcast_max_groups 0x10")                       // B104
	add(brBoundary, "brvmc", "vlan set dev d1 vid 10 mcast_router 0x2")                            // B104
	add(brBoundary, "brvmc", "vlan set dev d1 vid 10 mcast_max_groups -18446744073709551615")      // B105: strtoul wraps to 1
	add(brBoundary, "brvmc", "vlan global set dev br0 vid 10 mcast_querier -18446744073709551615") // B105: get_u8 too
	add(brBoundary, "brv", "vlan set dev d1 vid 10 state 256")                                     // B102: 0 is sent
	add(brCorner, "brv", "vlan set dev d1 vid 10")                                                 // B101: no option, acked
	add(brCorner, "brv", "vlan set dev d1 vid 10 stat forwarding")                                 // B101: a typo is ignored
	add(brCorner, "brv", "vlan se dev d1 vid 10 state 3")                                          // a prefix is set
	add(brCorner, "brv", "vlan set dev d1 vid 10 vid 20 state 1")                                  // B97: two ENTRY_INFO, the kernel keeps the last
	add(brCorner, "brv", "vlan set dev d1 vid 10 help state 3")                                    // B100: help swallows state

	// vlan global set: each option.
	for _, w := range []string{
		"mcast_snooping 0", "mcast_snooping 1", "mcast_querier 1", "mcast_igmp_version 2", "mcast_igmp_version 3",
		"mcast_mld_version 1", "mcast_mld_version 2", "mcast_last_member_count 3", "mcast_startup_query_count 3",
		"mcast_last_member_interval 200", "mcast_membership_interval 30000", "mcast_querier_interval 30000",
		"mcast_query_interval 15000", "mcast_query_response_interval 2000", "mcast_startup_query_interval 4000",
		"mcast_igmp_version 3 mcast_mld_version 2 mcast_querier 1",
	} {
		add(brPos, "brvmc", "vlan global set dev br0 vid 10 "+w)
	}
	add(brPos, "brvmc", "vlan global set dev br0 vid 30-40 mcast_snooping 0")
	add(brPos, "brvmst", "vlan global set dev br0 vid 20 msti 5")
	add(brPos, "brv", "vlan global set dev br0 vid 10 mcast_snooping 0") // K42: snooping off, stored
	add(brPos, "brv", "vlan global set dev br0 vid 10 msti 5")           // K41: MST off, accepted
	for _, w := range []string{
		"msti 0", "msti 4095", "msti 0x10", // B104
	} {
		add(brBoundary, "brvmst", "vlan global set dev br0 vid 20 "+w)
	}
	for _, w := range []string{
		"mcast_query_interval 0", "mcast_query_interval 18446744073709551615", // K43
		"mcast_startup_query_interval 0", "mcast_membership_interval -1", // get_u64 takes a sign
		"mcast_snooping 2", "mcast_last_member_count 4294967295",
	} {
		add(brBoundary, "brvmc", "vlan global set dev br0 vid 10 "+w)
	}
	add(brCorner, "brv", "vlan global set dev br0 vid 10")                         // nothing to set: acked
	add(brCorner, "brv", "vlan global set dev br0 vid 10 h mcast_snooping 0")      // help is exact: h is ignored
	add(brCorner, "brv", "vlan global set dev br0 vid 10 help mcast_snooping 0")   // help swallows mcast_snooping
	add(brCorner, "brv", "vlan global set dev br0 vid 10 bogus 1")                 // ignored
	add(brCorner, "brv", "vlan global set dev br0 vid 10 vid 20 mcast_snooping 0") // two IDs, the kernel keeps the last

	// Batches.
	type batch struct {
		kind       brKind
		fix, name  string
		opts       string
		lines      []string
		readbacked []readback
	}
	for _, b := range []batch{
		{brPos, "brv", "add-show", "", []string{"vlan add dev d1 vid 50", "vlan show dev d1"}, brVlanReadback},
		{brCorner, "brv", "del-missing-show", "", []string{"vlan del dev d1 vid 50", "vlan show dev d1"}, brVlanReadback},
		{brPos, "brv", "set-show", "-d", []string{"vlan set dev d1 vid 10 state 3", "vlan show dev d1"}, brOptsReadback},
		{brPos, "brvmc", "global-show", "", []string{"vlan global set dev br0 vid 10 mcast_querier 1",
			"vlan global show dev br0"}, brGlobalReadback},
	} {
		val := bb(b.kind, b.fix, b.name, b.opts, false, batchFile(b.lines...), brVlanWriteFixes[b.fix])
		cmds = append(cmds, val)
		rb[val.Name] = b.readbacked
	}

	// B106 (27W): an attribute past addattr_l's bound is dropped with its
	// message and the request sent without it, rc 0. set's bound is
	// sizeof(req), 1048: 126 one-byte options fit after the vid, so the
	// state is dropped. global set's options are bound by 1024: 123 fit, so
	// mcast_snooping is dropped; a vid is still bound by 1048 and fits.
	// Appended after the batches so no earlier row's id moves.
	add(brCorner, "brv", "vlan set dev d1 vid 10"+strings.Repeat(" neigh_suppress on", 126)+" state 2")
	add(brCorner, "brv", "vlan global set dev br0 vid 10"+strings.Repeat(" mcast_querier 1", 123)+" mcast_snooping 0")
	add(brCorner, "brv", "vlan global set dev br0 vid 10"+strings.Repeat(" mcast_querier 1", 124)+" vid 20")

	ack := expect{RC: intp(255), RefusedBy: refAckThenFail}
	onoff := expect{RC: intp(234), RefusedBy: refAckThenFail}
	kern := func(errno, extack string) expect {
		return expect{RC: intp(255), Errno: errno, Extack: extack, RefusedBy: refKernel}
	}
	bad := func(fix, words string, exp expect, why string) badValue {
		return brBad(fix, words, brVlanWriteFixes[fix], exp, why)
	}
	vidMsg := "Vlan id is invalid"
	rangeMsg := "integer out of range"
	bads := []badValue{
		// vlan add and del: the kernel's refusals.
		bad("brv", "vlan add dev d1 vid 0", kern("EINVAL", vidMsg), "vid 0 passes the client"),
		bad("brv", "vlan add dev d1 vid 4095", kern("EINVAL", vidMsg), "4095 passes the client's >= 4096"),
		bad("brv", "vlan add dev d1 vid 40000", kern("EINVAL", vidMsg), "a negative short passes >= 4096 (B93)"),
		bad("brv", "vlan add dev d1 vid 65536", kern("EINVAL", vidMsg), "65536 is 0 in a short (B91)"),
		bad("brv", "vlan add dev d1 vid -5", kern("EINVAL", vidMsg), "a leading dash is a range 0-5 (B94)"),
		bad("brv", "vlan add dev d1 vid abc", kern("EINVAL", vidMsg), "atoi garbage is vid 0 (B95)"),
		bad("brv", "vlan add dev d1 vid 50-4095", kern("EINVAL", vidMsg), "a range end of 4095 passes the client"),
		bad("brv", "vlan del dev d1 vid 4095", kern("EINVAL", ""), "br_dellink drops the extack (K29)"),
		bad("brv", "vlan del dev d1 vid 0", kern("EINVAL", ""), "br_dellink drops the extack (K29)"),
		bad("brv", "vlan add dev br0 vid 50", kern("ENOTSUP", ""), "the bridge without self has no master (K31)"),
		bad("brv", "vlan del dev br0 vid 10", kern("ENOTSUP", ""), "the bridge without self has no master (K31)"),
		bad("brv", "vlan add dev d1 vid 50 self", kern("ENOTSUP", ""), "self on a dummy: no ndo_bridge_setlink (K31)"),
		bad("brv", "vlan add dev d1 vid 50 master self", kern("ENOTSUP", ""), "master applies, then self fails (K31)"),
		bad("brvlone", "vlan add dev d9 vid 50", kern("ENOTSUP", ""), "d9 is in no bridge"),
		bad("brv", "vlan add dev br0 vid 50 self master", kern("ENOTSUP", ""),
			"master runs first and br0 has no master (K31; 27C: predicted accepted)"),
		// vlan add and del: bridge's own refusals, after ll_init_map.
		bad("brv", "vlan add dev d1 vid 4096", ack, "Invalid VLAN ID"),
		bad("brv", "vlan add dev d1 vid 70000", ack, "Invalid VLAN ID \"4464\": the truncated value (B91)"),
		bad("brv", "vlan add dev d1 vid 65535", ack, "65535 is the -1 sentinel: required arguments (B92)"),
		bad("brv", "vlan add dev d1 vid 50-50", ack, "Invalid VLAN range"),
		bad("brv", "vlan add dev d1 vid 60-50", ack, "Invalid VLAN range"),
		bad("brv", "vlan add dev d1 vid 50-", ack, "Invalid VLAN range \"50-0\""),
		bad("brv", "vlan add dev d1 vid 50-4096", ack, "Invalid VLAN range"),
		bad("brv", "vlan add dev d1 vid 50-58 vid 60", ack, "the range state survives: \"60-58\" (B96)"),
		bad("brv", "vlan add dev d1 vid 50-60 pvid", ack, "pvid cannot be configured for a vlan range"),
		bad("brv", "vlan add help dev d1 vid 50", ack, "help swallows dev: required arguments (B100)"),
		bad("brv", "vlan add dev d1 vid 50 help", ack, "help as the last word: NEXT_ARG"),
		bad("brv", "vlan add dev d1", ack, "no vid: required arguments"),
		bad("brv", "vlan add vid 50", ack, "no dev: required arguments"),
		bad("brv", "vlan add dev d1 vid", ack, "vid with no value: NEXT_ARG"),
		bad("brv", "vlan del dev d1 vid 4096", ack, "Invalid VLAN ID"),
		bad("brv", "vlan add dev nosuch vid 50", expBridgeENODEV, "Cannot find bridge device (B89)"),
		// Tunnel mappings.
		bad("brvtun", "vlan add dev vx0 vid 10 tunnel_info id 16777216", ack, "invalid tun id"),
		bad("brvtun", "vlan add dev vx0 vid 10 tunnel_info id 5-abc", ack, "the error names the start, \"5\" (B99)"),
		bad("brvtun", "vlan add dev vx0 vid 10 tunnel_info id abc", ack, "invalid tun id"),
		bad("brvtun", "vlan add dev vx0 vid 10 tunnel_info 100", ack, "tunnel id expected"),
		bad("brvtun", "vlan add dev vx0 vid 10 tunnel_info", ack, "tunnel_info with no value: NEXT_ARG"),
		bad("brvtun", "vlan add dev vx0 vid 10 tunnel_info id", ack, "id with no value: NEXT_ARG"),
		bad("brvtun", "vlan add dev vx0 vid 10-12 tunnel_info id 1010", kern("EINVAL", ""),
			"a vid range with one id sends end id 0 (B98)"),
		bad("brvtun", "vlan add dev vx0 vid 10-12 tunnel_info id 1010-1020", kern("EINVAL", ""),
			"ranges of different lengths (K33)"),
		bad("brvtun", "vlan add dev vx0 vid 4095 tunnel_info id 1010", kern("ERANGE", ""),
			"the tunnel path's vid check is ERANGE (K33)"),
		bad("brvtun", "vlan add dev vx0 vid 30 tunnel_info id 1030", kern("EINVAL", ""), "vid 30 is not on vx0"),
		bad("brvtun", "vlan add dev d1 vid 10 tunnel_info id 1010", kern("EINVAL", ""),
			"d1 has no vlan_tunnel (K33)"),
		bad("brvtunmap", "vlan add dev vx0 vid 10 tunnel_info id 2020", kern("EEXIST", ""),
			"vid 10 is mapped already (K33)"),
		bad("brvtunmap", "vlan add dev vx0 vid 10 tunnel_info id 1010", kern("EEXIST", ""),
			"the same mapping again is EEXIST too (K33; 27C: predicted accepted)"),
		bad("brvtunmap", "vlan add dev vx0 vid 11-12 tunnel_info id 1011-1012 pvid", ack,
			"the pvid-in-range check reads vinfo.flags before tunnel_info replaces it (B98; 27C: predicted accepted)"),
		// vlan set.
		bad("brv", "vlan set dev d1 vid 10 state -2", kern("EINVAL", "Invalid vlan state"), "-2 is 254 in a u8 (B102)"),
		bad("brv", "vlan set dev d1 vid 10 state 5", kern("EINVAL", "Invalid vlan state"), "above blocking (K35)"),
		bad("brv", "vlan set dev d1 vid 50 state 3", kern("ENOENT", "Vlan range start doesn't exist, can't process options"),
			"vid 50 is not on d1 (K34)"),
		bad("brv", "vlan set dev d1 vid 40000 state 3", kern("EINVAL", vidMsg), "a negative short passes >= 4096 (B93)"),
		bad("brv", "vlan set dev d1 vid 0 state 3", kern("EINVAL", vidMsg), "vid 0 passes the client"),
		bad("brv", "vlan set dev d1 vid -5 state 3", kern("EINVAL", vidMsg), "a leading dash is vid 0 to 5 (B94)"),
		bad("brv", "vlan set dev d1 vid 30-4095 state 3", kern("EINVAL", vidMsg), "a range end of 4095 passes the client"),
		bad("brv", "vlan set dev br0 vid 10 neigh_suppress on", kern("EINVAL", "Can't set neigh_suppress for non-port vlans"),
			"the bridge's own vlan"),
		bad("brvmc", "vlan set dev br0 vid 10 mcast_max_groups 5",
			kern("EINVAL", "Can't set mcast_max_groups for non-port vlans"), "the bridge's own vlan"),
		bad("brv", "vlan set dev d1 vid 10 mcast_max_groups 9", kern("EINVAL", "Multicast snooping disabled on this VLAN"),
			"per-VLAN snooping off (K38)"),
		bad("brvmc", "vlan set dev br0 vid 10 mcast_router 3", kern("EINVAL", ""), "temp is a port's router type (K37)"),
		bad("brvmc", "vlan set dev d1 vid 10 mcast_router 4", kern("EINVAL", ""), "no router type 4 (K37)"),
		bad("brvmc", "vlan set dev d1 vid 10 mcast_router 010", kern("EINVAL", ""), "base 0: 010 is 8 (B104, K37)"),
		bad("brvstp", "vlan set dev d1 vid 10 state 3", kern("EBUSY", "Can't modify vlan state when using kernel STP"),
			"kernel STP (K35)"),
		bad("brvmst", "vlan set dev d1 vid 10 state 3", kern("EBUSY", "Can't modify vlan state directly when MST is enabled"),
			"MST on (K35)"),
		bad("brvlone", "vlan set dev d9 vid 10 state 3", kern("EINVAL", "The device is not a valid bridge or bridge port"),
			"d9 is in no bridge"),
		bad("brv", "vlan set dev d1 vid 10 state -1", ack, "Error: invalid STP state (B102)"),
		bad("brv", "vlan set dev d1 vid 10 state bogus", ack, "Error: invalid STP state"),
		bad("brv", `vlan set dev d1 vid 10 state ""`, ack, "an empty state goes to parse_stp_state"),
		bad("brv", "vlan set dev d1 vid 10 mcast_router 300", ack, "get_u8: invarg (B103)"),
		bad("brv", "vlan set dev d1 vid 10 mcast_router -1", ack, "get_u8 of -1: invarg"),
		bad("brv", "vlan set dev d1 vid 10 mcast_max_groups 4294967296", ack, "get_u32: invarg"),
		bad("brv", "vlan set dev d1 vid 10 mcast_max_groups -1", ack, "get_u32 of -1: invarg (B103: link set's is get_s32)"),
		bad("brv", "vlan set dev d1 vid 10 neigh_suppress yes", onoff, "parse_on_off returns -EINVAL: rc 234 (B103)"),
		bad("brv", "vlan set dev d1 vid 10 neigh_forward_grat 1", onoff, "parse_on_off returns -EINVAL: rc 234"),
		bad("brv", "vlan set dev nosuch vid 10 state 3", expBridgeENODEV, "Cannot find network device (B89)"),
		bad("brv", "vlan set vid 10 state 3", ack, "no dev: required arguments, after the loop"),
		bad("brv", "vlan set dev d1 state 3", ack, "no vid: required arguments"),
		bad("brv", "vlan set dev d1 vid 65535 state 3", ack, "65535 is the -1 sentinel (B92)"),
		bad("brv", "vlan set dev d1 vid 4096 state 3", ack, "Invalid VLAN ID"),
		bad("brv", "vlan set dev d1 vid 70000 state 3", ack, "Invalid VLAN ID \"4464\" (B91)"),
		bad("brv", "vlan set dev d1 vid 10-10 state 3", ack, "Invalid VLAN range"),
		bad("brv", "vlan set dev d1 vid 10- state 3", ack, "Invalid VLAN range \"10-0\""),
		bad("brv", "vlan set dev d1 vid 10 state", ack, "state with no value: NEXT_ARG"),
		// vlan global set.
		bad("brv", "vlan global set dev d1 vid 10 mcast_snooping 1",
			kern("EINVAL", "Global vlan options can only be set on bridge device"), "a port (K40)"),
		bad("brv", "vlan global set dev br0 vid 50 mcast_snooping 1",
			kern("ENOENT", "Vlan in range doesn't exist, can't process global options"), "vid 50 is not on br0 (K40)"),
		bad("brv", "vlan global set dev br0 vid 5-10 vid 20 mcast_snooping 0",
			kern("EINVAL", "End vlan id is less than or equal to start vlan id"),
			"vid_end outlives its keyword: ID 20, RANGE 10 (B97)"),
		bad("brv", "vlan global set dev br0 vid 4095 mcast_snooping 1", kern("EINVAL", vidMsg), "4095 passes the client"),
		bad("brvmst", "vlan global set dev br0 vid 20 msti 4096", kern("ERANGE", rangeMsg), "the policy's max is 4095 (K41)"),
		bad("brvmc", "vlan global set dev br0 vid 10 mcast_igmp_version 4", kern("EINVAL", ""), "IGMPv2 or v3 only (K42)"),
		bad("brvmc", "vlan global set dev br0 vid 10 mcast_igmp_version 1", kern("EINVAL", ""), "IGMPv2 or v3 only"),
		bad("brvmc", "vlan global set dev br0 vid 10 mcast_mld_version 3", kern("EINVAL", ""), "MLDv1 or v2 only"),
		bad("brv", "vlan global set dev br0 vid 10 mcast_snooping 256", ack, "get_u8: invarg"),
		bad("brv", "vlan global set dev br0 vid 10 mcast_last_member_count 4294967296", ack, "get_u32: invarg"),
		bad("brv", "vlan global set dev br0 vid 10 msti 65536", ack, "get_u16: invarg"),
		bad("brv", "vlan global set dev br0 vid 10 msti -1", ack, "get_u16 of -1: invarg"),
		bad("brv", "vlan global set dev br0 vid 10 mcast_query_interval abc", ack, "get_u64: invarg"),
		bad("brv", "vlan global set dev br0 mcast_snooping 1", ack, "no vid: required arguments"),
		bad("brv", "vlan global set vid 10 mcast_snooping 1", ack, "no dev: required arguments"),
		bad("brv", "vlan global set dev br0 vid 65535 mcast_snooping 1", ack, "the -1 sentinel (B92)"),
		bad("brv", "vlan global set dev nosuch vid 10", expBridgeENODEV, "Cannot find network device (B89)"),
		bad("brv", "vlan global set dev br0 vid 10 mcast_snooping", ack, "NEXT_ARG"),
		bad("brv", "vlan global se dev br0 vid 10", ack, "vlan_global's strcmp: usage (B21, B88)"),
		// Batches.
		bbBad("brv", "onoff-force", "-force", false, batchFile(
			"vlan set dev d1 vid 10 neigh_suppress yes",
			"vlan set dev d1 vid 10 state 3"), brvFix, expect{RC: intp(1), RefusedBy: refAckThenFail},
			"234 is a return: -force carries on (B103)"),
		bbBad("brv", "invarg-force", "-force", false, batchFile(
			"vlan set dev d1 vid 10 mcast_router 300",
			"vlan set dev d1 vid 10 state 3"), brvFix, ack,
			"invarg exits: the batch ends at the first line (B103)"),
		bbBad("brv", "global-invarg-force", "-force", false, batchFile(
			"vlan global set dev br0 vid 10 mcast_querier 300",
			"vlan global set dev br0 vid 10 mcast_querier 1"), brvFix, ack,
			"invarg exits in global set too"),
		bbBad("brv", "master-self-force", "-force", false, batchFile(
			"vlan add dev d1 vid 50 master self",
			"vlan show dev d1"), brvFix, expect{RC: intp(1), Errno: "ENOTSUP", RefusedBy: refKernel},
			"the master half is applied before self fails: vid 50 shows (K31)"),
		bbBad("brvhole", "hole-force", "-d -force", false, batchFile(
			"vlan set dev d1 vid 10-20 state 2",
			"vlan show dev d1"), brvHoleFix, expect{RC: intp(1), Errno: "ENOENT", RefusedBy: refKernel},
			"10-12 take state learning before 13 is missing (K34)"),
		bbBad("brv", "nonport-force", "-d -force", false, batchFile(
			"vlan set dev br0 vid 10 state 2 neigh_suppress on",
			"vlan show dev br0"), brvFix, expect{RC: intp(1), Errno: "EINVAL", RefusedBy: refKernel},
			"state learning is written before neigh_suppress fails (K36)"),
		bbBad("brvmc", "global-partial-force", "-force", false, batchFile(
			"vlan global set dev br0 vid 10 mcast_snooping 0 mcast_igmp_version 4",
			"vlan global show dev br0"), brvMcFix, expect{RC: intp(1), Errno: "EINVAL", RefusedBy: refKernel},
			"snooping is written before the IGMP version fails (K42)"),
		bbBad("brvhole", "global-hole-force", "-force", false, batchFile(
			"vlan global set dev br0 vid 10-20 mcast_snooping 0",
			"vlan global show dev br0"), brvHoleFix, expect{RC: intp(1), Errno: "ENOENT", RefusedBy: refKernel},
			"10-12 are written before 13 is missing (K40)"),
	}

	sp := &space{
		Name: "brvlanwrite",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  bads,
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
			Modules:  brVlanWriteModules,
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
