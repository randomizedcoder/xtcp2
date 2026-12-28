package main

import "strings"

// `ip -batch` (workbench breadth W21): what one line leaves for the next,
// where a failure ends the file, and the options beside it. Captured with ip
// 7.3.0, so under testdata/7_3_1/ws-ip730. A named family as
// in matrix_statsx.go. The rows pin BT1 to BT15 in
// docs/netlink/upstream/iproute2-batch-and-netns.md. A named namespace cannot
// be captured here: `ip netns exec`, which runs the command, hides it (RS2 in
// iproute2-netns-nsid.md). The parity matrix has those rows.

// batxBridge and batxBond are two devices of a kind with xstats.
const (
	batxBridge = "ip link add br0 address 02:00:00:00:00:01 type bridge && ip link add br1 address 02:00:00:00:00:02 type bridge"
	batxBond   = "ip link add bo0 address 02:00:00:00:00:01 type bond mode 802.3ad && ip link add bo1 address 02:00:00:00:00:02 type bond mode 802.3ad"
)

// batxCmd is a batch of lines on stdin.
func batxCmd(opts string, lines ...string) string {
	return "printf '" + strings.Join(lines, `\n`) + `\n' | ip ` + opts + "-batch -"
}

// batxFamily: ip -batch.
func batxFamily() []row {
	in := func(mods []string, pre string) func(id, desc, cmd string, rc int) row {
		return func(id, desc, cmd string, rc int) row {
			exp := expect{RC: intp(rc)}
			if rc == 0 {
				exp.RefusedBy = refNone
			}
			r := mrtRow("batx", id, desc, cmd, []string{pre}, exp)
			r.Modules = mods
			return r
		}
	}
	vrf := []string{"vrf"}
	link, neigh, route := in(vrf, selxLinks), in(vrf, selxNeighs), in(vrf, selxRoutes)
	addr, nh := in(vrf, selxAddrs), in(vrf, selxNexthops)
	bridge, bond := in([]string{"bridge"}, batxBridge), in([]string{"bonding"}, batxBond)
	const force = "-force "
	return []row{
		// The loop.
		link("two", "positive: two lines on one socket", batxCmd("", "link show dev d0", "link show dev d1"), 0),
		link("strict", "positive: a batch's requests are a single command's (BT4)", batxCmd("", "link show dev d0"), 0),
		link("comments", "boundary: blank lines, comments and a continued line", batxCmd("", "", "# x", `link show \\\n dev d0 # y`), 0),
		link("empty", "boundary: an empty file", "ip -batch /dev/null", 0),
		link("no-newline", "boundary: no newline at the end", "printf 'link show dev d0' | ip -batch -", 0),
		link("words", "corner: words after the file are ignored", "echo link show dev d0 | ip -batch - addr", 0),
		link("missing", "negative: no such file", "ip -batch /nonexistent", 1),
		link("json", "corner: -j prints one array a line", batxCmd("-j ", "link show dev d0", "link show dev d1"), 0),
		link("family", "corner: -6 is for every line", batxCmd("-6 ", "addr show", "route show"), 0),
		// Failures.
		link("fail", "negative: a returned failure ends the batch", batxCmd("", "link show dev nosuch", "link show dev d0"), 1),
		link("fail-force", "negative: -force goes on, status 1", batxCmd(force, "link show dev nosuch", "link show dev d0"), 1),
		link("object", "negative: an unknown object is returned", batxCmd(force, "frob", "link show dev d0"), 1),
		link("exit", "negative: an exit() ends a -force batch (BT6)", batxCmd(force, "link show bogus x", "link show dev d0"), 255),
		link("exit-late", "corner: and its status is the batch's", batxCmd(force, "link show dev nosuch", "route show table", "link show dev d0"), 255),
		link("continuation", "corner: a missing continuation is status 0 (BT5)", batxCmd("", "link show dev d0", `link show dev d1 \\`), 0),
		addr("save-exit", "corner: addr save ends the batch with 0 (BT12)", batxCmd(force, "addr save dev d0", "link show dev d0")+" | tail -c 4", 0),
		// What a line leaves.
		addr("addr-after-link", "corner: addr show dev loses its addresses (BT1)", batxCmd("", "link show dev d0", "addr show dev d0"), 0),
		addr("addrs-after-link", "corner: addr show gains the link words (BT1)", batxCmd("", "link show dev d0", "addr show"), 0),
		addr("link-after-addr", "negative: the other order leaves nothing", batxCmd("", "addr show dev d0", "link show dev d0"), 0),
		nh("nh-dev", "corner: nexthop show keeps dev (BT2)", batxCmd("", "nexthop show dev d0", "nexthop show"), 0),
		nh("nh-groups", "corner: groups and dev add up to nothing (BT2)", batxCmd("", "nexthop show groups", "nexthop show dev d0"), 0),
		nh("nh-vrf", "corner: vrf stays (BT2)", batxCmd("", "nexthop show vrf red", "nexthop show"), 0),
		nh("nh-fdb", "corner: fdb stays (BT2)", batxCmd("", "nexthop show fdb", "nexthop show"), 0),
		nh("nh-proto", "corner: proto stays (BT2)", batxCmd("", "nexthop show proto 4", "nexthop show"), 0),
		nh("nh-id", "negative: id does not stay", batxCmd("", "nexthop show id 1", "nexthop show"), 0),
		nh("nh-bucket-groups", "corner: groups in a bucket dump is EINVAL (BT2)", batxCmd(force, "nexthop show groups", "nexthop bucket show"), 1),
		addr("maddr-dev", "corner: maddr show keeps dev (BT3)", batxCmd("", "maddr show dev d0", "maddr show"), 0),
		addr("maddr-dup", "negative: a second maddr show dev is refused (BT3)", batxCmd(force, "maddr show dev d0", "maddr show dev d1"), 255),
		bridge("xstats-bridge", "corner: link xstats keeps dev (BT14)", batxCmd("", "link xstats type bridge dev br0", "link xstats type bridge"), 0),
		bond("xstats-bond", "corner: so does bond's (BT14)", batxCmd("", "link xstats type bond dev bo0", "link xstats type bond"), 0),
		link("stats-after", "corner: a line after stats show has one more -s (BT15)", batxCmd("", "stats show dev lo group link", "link show dev lo"), 0),
		link("stats-details", "corner: and -d adds two (BT15)", batxCmd("-d ", "stats show dev lo group link", "link show dev lo"), 0),
		link("stats-bare", "negative: stats alone adds none", batxCmd("", "stats", "link show dev lo"), 0),
		// What it does not.
		neigh("neigh-dev", "negative: neigh show starts clean", batxCmd("", "neigh show dev d0", "neigh show"), 0),
		route("route-table", "negative: route show starts clean", batxCmd("", "route show table 10", "route show"), 0),
		route("route-names", "positive: the link dump goes out once", batxCmd("", "route show", "route show table 10", "neigh show"), 0),
	}
}
