//go:build goip_write

package goipparity

import (
	"slices"
	"strings"
)

// W21 (ws-breadth-status.md): `-batch`, `-n`, `-rcvbuf` and the namespace
// reads. TestBatxMatrixRows pins the rows with a capture to the corpus.

// batxBridgeSetup and batxBondSetup are two devices of a kind with xstats.
var (
	batxBridgeSetup = []string{
		"modules bridge",
		"link add br0 address 02:00:00:00:00:01 type bridge",
		"link add br1 address 02:00:00:00:00:02 type bridge",
	}
	batxBondSetup = []string{
		"modules bonding",
		"link add bo0 address 02:00:00:00:00:01 type bond mode 802.3ad",
		"link add bo1 address 02:00:00:00:00:02 type bond mode 802.3ad",
	}
	// batxPeersSetup is selxAddrsSetup with a namespace beside it.
	batxPeersSetup = append(slices.Clone(selxAddrsSetup), "peer nlcaprp1 1")
)

// batchRow is a read row of lines through `ip OPTS -batch -`.
func batchRow(slug, opts string, floor int, setup []string, lines ...string) Command {
	args := append(strings.Fields(opts), "-batch", "-")
	return Command{Name: strings.Join(args, " ") + " < " + strings.Join(lines, "; "), Slug: slug, Args: args,
		Floor: floor, Implemented: true, Setup: setup, Batch: lines, Exact: true}
}

// generic is c captured on NETLINK_GENERIC.
func generic(c Command) Command {
	c.Proto = ProtoGenericCst
	return c
}

// insideRow is a read of the row's namespace by `ip -n` from another one.
func insideRow(slug, opts, words string, floor int) Command {
	return Command{Name: opts + " " + words, Slug: slug, Floor: floor, Implemented: true,
		Setup: batxPeersSetup, From: "nlcaprp1", Exact: true}
}

// batxCommands are W21's rows.
func batxCommands() []Command {
	const force = "-force"
	links, addrs, nhs := selxLinksSetup, selxAddrsSetup, selxNexthopsSetup
	neighs := batchRow("batx_neigh_dev", "", 4, selxNeighsSetup, "neigh show dev d0", "neigh show")
	neighs.Exact = false // goip sorts, ip prints the kernel's hash order
	return withArgs([]Command{
		// The loop.
		batchRow("batx_two", "", 4, links, "link show dev d0", "link show dev d1"),
		batchRow("batx_strict", "", 2, links, "link show dev d0"),
		batchRow("batx_comments", "", 2, links, "", "# x", `link show \`, " dev d0 # y"),
		batchRow("batx_json", "-j", 4, links, "link show dev d0", "link show dev d1"),
		batchRow("batx_family", "-6", 4, links, "addr show", "route show"),
		// Failures.
		batchRow("batx_fail", "", 2, links, "link show dev nosuch", "link show dev d0"),
		batchRow("batx_fail_force", force, 4, links, "link show dev nosuch", "link show dev d0"),
		batchRow("batx_object", force, 2, links, "frob", "link show dev d0"),
		batchRow("batx_xfrm_object", force, 2, links, "link show dev d0", "xfrm frob"),
		batchRow("batx_exit_late", force, 2, links, "link show dev nosuch", "route show table", "link show dev d0"),
		// What 7.4.0 refuses before it sends, as fou_refused and ila_refused are.
		batchRow("batx_refused_seg6", "-6", 2, links, "link show dev d0",
			"route add 2001:db8:2::/64 encap seg6 mode encap segs 2001:db8:9::1 hmac x dev d0"),
		batchRow("batx_continuation", "", 2, links, "link show dev d0", `link show dev d1 \`),
		// What a line leaves for the next.
		batchRow("batx_addr_after_link", "", 4, addrs, "link show dev d0", "addr show dev d0"),
		batchRow("batx_addrs_after_link", "", 4, addrs, "link show dev d0", "addr show"),
		batchRow("batx_link_after_addr", "", 4, addrs, "addr show dev d0", "link show dev d0"),
		// addr show proto by name, and a filtered address leaves no {} in JSON.
		batchRow("batx_addr_proto_name", "", 16, addrs, "addr show proto kernel_lo", "addr show proto kernel_ll", "addr show proto unspec", "addr show proto 0x1"),
		batchRow("batx_addr_proto_json", "-j", 8, addrs, "addr show proto kernel_lo", "addr show proto kernel_ll"),
		batchRow("batx_addr_proto_refused", force, 2, links, "link show dev d0", "addr show proto kernel"),
		// The window is unsigned, and a macsec address needs a port.
		batchRow("batx_macsec_window", "-d", 2, macsecWindowSetup, "link show dev ms0"),
		batchRow("batx_macsec_window_json", "-d -j", 2, macsecWindowSetup, "link show dev ms0"),
		batchRow("batx_macsec_address", force, 2, macsecDummySetup, "link show dev d0",
			"link add link d0 ms0 type macsec address 02:00:00:00:00:09"),
		batchRow("batx_afstats_nosuch", force, 4, links, "link show dev d0", "link afstats dev nosuch"),
		batchRow("batx_nh_dev", "", 4, nhs, "nexthop show dev d0", "nexthop show"),
		batchRow("batx_nh_groups", "", 4, nhs, "nexthop show groups", "nexthop show dev d0"),
		batchRow("batx_nh_vrf", "", 4, nhs, "nexthop show vrf red", "nexthop show"),
		batchRow("batx_nh_fdb", "", 4, nhs, "nexthop show fdb", "nexthop show"),
		batchRow("batx_nh_proto", "", 4, nhs, "nexthop show proto 4", "nexthop show"),
		batchRow("batx_nh_id", "", 4, nhs, "nexthop show id 1", "nexthop show"),
		batchRow("batx_nh_bucket_groups", force, 4, nhs, "nexthop show groups", "nexthop bucket show"),
		batchRow("batx_xstats_bridge", "", 4, batxBridgeSetup, "link xstats type bridge dev br0", "link xstats type bridge"),
		batchRow("batx_xstats_bond", "", 4, batxBondSetup, "link xstats type bond dev bo0", "link xstats type bond"),
		batchRow("batx_stats_after", "", 4, links, "stats show dev lo group link", "link show dev lo"),
		batchRow("batx_stats_details", "-d", 4, links, "stats show dev lo group link", "link show dev lo"),
		// What it does not.
		neighs,
		batchRow("batx_family_reset", "", 4, selxRulesSetup, "mrule show", "rule show", "addr show dev d0"),
		batchRow("batx_route_table", "", 4, selxRoutesSetup, "route show table 10", "route show"),
		// /proc and the namespaces, which no capture has. The link line gives
		// the row its floor.
		batchRow("batx_maddr_dev", "", 2, addrs, "maddr show dev d0", "maddr show", "link show dev d0"),
		batchRow("batx_maddr_dup", force, 2, addrs, "link show dev d0", "maddr show dev d0", "maddr show dev d1"),
		batchRow("batx_netns_list", "", 2, netnsSetup, "netns list", "netns show", "link show dev lo"),
		batchRow("batx_netns_json", "-j", 2, netnsSetup, "netns list", "link show dev lo"),
		batchRow("batx_netns_details", "-d", 2, netnsSetup, "netns list", "link show dev lo"),
		batchRow("batx_netns_identify", "", 2, netnsSetup, "netns identify", "netns identify 1", "netns pids nlcaprp1", "link show dev lo"),
		batchRow("batx_netns_cookie", "", 2, netnsSetup, "netns cookie", "netns cookie nlcaprp1", "netns cookie 1", "link show dev lo"),
		batchRow("batx_netns_cookie_json", "-j", 2, netnsSetup, "netns cookie nlcaprp1", "link show dev lo"),
		batchRow("batx_netns_cookie_refused", force, 2, netnsSetup, "netns cookie nosuch", "netns cookie 1 2", "netns cookie 9223372036854775808",
			"link show dev lo"),
		batchRow("batx_vrf_identify", "", 4, links, "link show dev lo", "vrf identify", "vrf pids nosuch"),
		// The options.
		{Name: "-rcvbuf 4096 link show", Slug: "batx_rcvbuf", Floor: 3, Implemented: true, Setup: links, Exact: true},
		insideRow("batx_inside_link", "-n goipw", "link show", 3),
		insideRow("batx_inside_addr_6", "-6 -n goipw", "addr show", 3),
		insideRow("batx_inside_routes", "-n goipw", "route show table all", 3),
	})
}
