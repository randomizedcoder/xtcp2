package main

import (
	"encoding/binary"
	"strings"

	"golang.org/x/sys/unix"
)

// The bridge monitor space (gobridge 25C): `bridge monitor` live, under the
// xtcp2-nl-brmon-ws helper (nix/microvms/netlink-capture.nix), which starts
// it in the background, waits until its socket is the one listening, runs a
// trigger and stops it with SIGTERM once its output matches; `bridge monitor
// file` over records nlcapgen writes; the argument refusals; and batches
// that carry monitor's statics into the lines after it. One corpus
// directory, ws/brmonitor, outside gobridge's ws/bridge* glob.
//
// bridge's side is bridge/monitor.c (accept_msg, do_monitor),
// lib/libnetlink.c (rtnl_listen, rtnl_from_file), lib/utils.c
// (print_timestamp, print_nlmsg_timestamp), and the printers print_linkinfo,
// print_fdb, print_mdb_mon, print_vlan_rtm and print_vnifilter_rtm, each of
// which calls print_headers after its own filters. The kernel's side is
// br_ifinfo_notify, fdb_notify, br_mdb_notify and br_rtr_notify,
// br_vlan_notify and vxlan_vnifilter_notify.
//
// The rows pin the plan's leads (docs/netlink/upstream/iproute2-bridge-monitor.md):
// a bare monitor joins neither BRVLAN nor TUNNEL (B58), the prefix dispatch
// (B59), word order (B60), -j ignored (B61), the batch statics (B62-B64,
// B69), file mode's selectors and names (B65, B66), AF_UNSPEC links
// printed (B67), the vlan monitor's port block (B70), the usage (B72), an
// unknown type dropped (B73) and file mode's stamps (B75); and the kernel
// notes K10-K16.
//
// Determinism: fixed MACs, addrgenmode none, STP off, IPv6 off on the mdb
// bridge; each fixture ends with a settle, so the link watcher's delayed
// events from the setup are sent before the monitor starts. Each trigger
// does its work, settles again, then makes one marker event the row's ERE
// waits for, so every event the work raised is in before SIGTERM. The -t
// stamps are the wall clock, masked by the corpus tests. Writes happen only
// in triggers and pre steps.

// brmSettle lets the link watcher send what the steps before it queued: it
// batches non-urgent events up to a second.
const brmSettle = "sleep 1.5"

// brmFix is br0, VLAN filtering on, with d1 and d2 on vid 10, and d3, a
// dummy that is up but no port yet.
var brmFix = []string{
	brCreate(false), brPorts("d1", "d2"),
	"bridge vlan add dev d1 vid 10 && bridge vlan add dev d2 vid 10",
	"ip link add d3 address 02:00:00:00:01:03 type dummy && ip link set d3 addrgenmode none && ip link set d3 up",
	brmSettle,
}

// brmVlanFix is brmFix with per-VLAN multicast snooping, for vlan global.
var brmVlanFix = append(clonePre(brmFix[:len(brmFix)-1]),
	"ip link set br0 type bridge mcast_vlan_snooping 1", brmSettle)

// brmMdbFix is br0 snooping IGMPv3 and MLDv2 with IPv6 off (its own MLD
// report would add a host join at a random moment), d1 and d2 on vid 10.
var brmMdbFix = []string{
	brCreate(false) + " && ip link set br0 type bridge mcast_igmp_version 3 mcast_mld_version 2" +
		" && echo 1 > /proc/sys/net/ipv6/conf/br0/disable_ipv6",
	brPorts("d1", "d2"),
	"bridge vlan add dev d1 vid 10 && bridge vlan add dev d2 vid 10 && bridge vlan add dev br0 vid 10 self",
	brmSettle,
}

// brmVxFix is vx0, a VXLAN with VNI 100 over d5, for remote fdb entries.
var brmVxFix = append(clonePre(fdbVxFix[:2]), brmSettle)

// brmVniFix is vx1, an external VNI-filtering VXLAN over d9, holding VNI 100.
var brmVniFix = append(clonePre(vnifFix[:2]), "bridge vni add dev vx1 vni 100", brmSettle)

// Bodies of the kernel's own notifications, from batch 1 of this space's
// live rows (7.3.1), for the file records. Each header's ifindex is the
// fixture's (br0 3, d1 4, d2 5, d3 6, mk0 7) unless a record sets another.
const (
	// ec-001: d3 as a port, cost 9 (RTM_NEWLINK AF_BRIDGE), its delete
	// (RTM_DELLINK AF_BRIDGE), and mk0's add (RTM_NEWLINK AF_UNSPEC).
	brmLinkHex    = "0700010006000000c300010000000000070003006433000008000a000300000008000400dc05000005001000000000000a000100020000000103000058010c80050001000300000006000200200000000800030009000000050004000000000005000500000000000500060000000000050007000000000005001c00000000000500080001000000050009000100000005001b000100000005001e000100000005000a000000000005000c00000000000c000d0080000200000001000c000e00800002000000010006000f00038000000600100000000000060011000380000006001200030000000500130000000000050014000000000005001d000000000006001f000000000005002000000000000500230000000000050024000000000005002100000000000500270000000000050028000000000005002b000000000005002d00000000000c00150000000000000000000c001600db050000000000000c0017000000000000000000050019000100000008002500000200000800260000000000080029000000000008002a00000000000c001a000800020006000100"
	brmDelLinkHex = "0700010006000000c300010000000000070003006433000008000a000300000008000400dc05000005001000000000000a00010002000000010300000c001a000800020006000100"
	brmUnspecHex  = "000001000700000082000000ffffffff080003006d6b300008000d00e803000005001000020000000500110000000000050043000000000008000400dc0500000800320000000000080033000000000008001b000000000008001e000000000008003d000000000008001f000100000008002800ffff0000080029000000010008003a000000010008003f0000000100080040000000010008003b000000010008003c00ffff0000080042000000000008002000010000000500210001000000080023000000000008002f000000000008003000000000000600440000000000060045000000000005002700000000000a00010002000000010f00000a000200ffffffffffff0000cc0017000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000640007000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000c002b000500020000000000100012000a00010064756d6d79000000090006006e6f6f700000000030031a008c00020088000100000000000000000000000000010000000100000001000000010000000200000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000100000000000000000000000000000000000000000000000000000010270000e80300000000000000000000000000000000000001000000a0020a00080001000000000014000500ffff000027080000d1590000e8030000f40002000000000040000000dc05000001000000010000000100000001000000ffffffffa00f0000e80300000000000000a30200805101000300000058020000100000000000000001000000010000000100000060ea0000000000000000000000000000000000000000000000000000ffffffff000000000000000010270000e8030000010000000000000000000000010000000000000000000000010000000000000000000000000000000000000080ee360000000000000000000100000000000000000000000000000000000000000000000004000000000000ffff0000ffffffff0100000000000000000000000000000034010300260000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000003c00060007000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000001400070000000000000000000000000000000000050008000000000024000e00000000000000000000000000000000000000000000000000000000000000000004003e8004004180"
	// ec-002: 02:00:00:00:0a:01 on d1 vlan 10, and its delete on d2; the
	// AF_INET neighbor 192.0.2.5 on br0 (K15). ec-003: vx0's remote with
	// dst 192.0.2.2 port 4790 vni 200.
	brmFdbHex    = "0700000004000000400000000a000200020000000a010000080009000300000008000f00000000001400030000000000000000000000000000000000060005000a000000"
	brmDelFdbHex = "0700000005000000400000000a000200020000000a010000080009000300000008000f00000000001400030000000000000000000000000000000000060005000a000000"
	brmInetHex   = "02000000030000008000000108000100c00002050a000200020000000a05000008000400000000001400030000000000000000000000000001000000"
	brmFdbVxHex  = "0700000004000000c00002010a000200000000000000000008000100c00002020600060012b6000008000700c80000001400030000000000000000000000000000000000"
	// ec-004: 239.1.1.1 on d1 vid 10, 01:02:03:04:05:06 on d2, the
	// 239.1.1.1 delete, and d2 made a router port.
	brmMdbHex    = "0700000003000000400001003c000100380001000400000001000a00ef01010100000000000000000000000008000000080001000000000005000500040000000500030000000000"
	brmMdbL2Hex  = "07000000030000003800010034000100300001000500000001000a00010203040506000000000000000000000000000008000100000000000500050004000000"
	brmMdbRtrHex = "07000000030000000c0002000800010005000000"
	// ec-005: vid 20 on d1, 30-32 on d2 (K12), vid 20's delete, and br0's
	// vid 10 global options.
	brmVlanHex       = "07000000040000003c00018008000100000014000500030003000000050009000000000005000a0000000000050006000100000008000700000000000800080000000000"
	brmVlanRangeHex  = "0700000005000000440001800800010000001e0006000200200000000500030003000000050009000000000005000a0000000000050006000100000008000700000000000800080000000000"
	brmDelVlanHex    = "07000000040000000c0001800800010000001400"
	brmVlanGlobalHex = "07000000030000008c000280060001000a000000050003000100000005000400030000000800060002000000080007000200000005000f00000000000c00080064000000000000000c000a0090650000000000000c000b009c630000000000000c000c00d4300000000000000c000d00e8030000000000000c000e00350c00000000000005000500010000000600120000000000"
	// ec-006: vni 500 added and deleted.
	brmVniHex = "07000000040000000c00018008000100f4010000"
)

// brmEvents is a file of the kernel's notifications, one of each NEW and
// DEL type: a port's add and delete and mk0's AF_UNSPEC add (B67); an fdb
// entry, its delete, a vxlan remote whose ifindex is d1 here (B66) and an
// AF_INET neighbor (K15); two mdb entries, a delete and a router port;
// two vlan entries, a delete and br0's global options; vni 500 added and
// deleted, vx1's ifindex, which is d1 here (B66); then a TSTAMP and an
// RTM_NEWROUTE, which accept_msg prints and drops (B73).
func brmEvents() []byte {
	recs := []struct {
		typ   uint16
		hex   string
		index uint32
	}{
		{unix.RTM_NEWLINK, brmLinkHex, 0},
		{unix.RTM_NEWLINK, brmUnspecHex, 0},
		{unix.RTM_DELLINK, brmDelLinkHex, 0},
		{unix.RTM_NEWNEIGH, brmFdbHex, 0},
		{unix.RTM_DELNEIGH, brmDelFdbHex, 0},
		{unix.RTM_NEWNEIGH, brmFdbVxHex, 0},
		{unix.RTM_NEWNEIGH, brmInetHex, 0},
		{unix.RTM_NEWMDB, brmMdbHex, 0},
		{unix.RTM_NEWMDB, brmMdbL2Hex, 0},
		{unix.RTM_DELMDB, brmMdbHex, 0},
		{unix.RTM_NEWMDB, brmMdbRtrHex, 0},
		{unix.RTM_NEWVLAN, brmVlanHex, 0},
		{unix.RTM_NEWVLAN, brmVlanRangeHex, 0},
		{unix.RTM_DELVLAN, brmDelVlanHex, 0},
		{unix.RTM_NEWVLAN, brmVlanGlobalHex, 0},
		{unix.RTM_NEWTUNNEL, brmVniHex, 0},
		{unix.RTM_DELTUNNEL, brmVniHex, 0},
	}
	b := make([]byte, 0, 4096)
	for _, r := range recs {
		b = append(b, monRec(r.typ, 0, monBody(r.hex, r.index), 0)...)
	}
	b = append(b, monRec(brmTstampCst, 0, binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 0), 7), 0)...)
	b = append(b, monRec(unix.RTM_NEWROUTE, 0, make([]byte, 12), 0)...)
	return b
}

// brmTstampCst is NLMSG_TSTAMP (iproute2 include/libnetlink.h).
const brmTstampCst = 15

// brmOne is a file of one record: the fdb entry.
func brmOne() []byte { return monRec(unix.RTM_NEWNEIGH, 0, monBody(brmFdbHex, 0), 0) }

// brmMissingIndex is ifindex 9, which brmFix lacks.
const brmMissingIndex = 9

// The markers: one event of the monitored kind, made last, that the row's
// ERE waits for.
const (
	brmMarkLink = "ip link add mk0 address 02:00:00:00:01:0f type dummy"
	brmMarkFdb  = "bridge fdb add 02:00:00:00:0f:ff dev d1 master static vlan 10"
	brmMarkVx   = "bridge fdb add 02:00:00:00:0f:ff dev vx0 dst 192.0.2.9"
	brmMarkMdb  = "bridge mdb add dev br0 port d1 grp 239.9.9.9 permanent vid 10"
	brmMarkVlan = "bridge vlan add dev d2 vid 3999"
	brmMarkVni  = "bridge vni add dev vx1 vni 999999"
	brmSeeLink  = "mk0"
	brmSeeFdb   = "0f:ff"
	brmSeeMdb   = `239\.9\.9\.9`
	brmSeeVlan  = "3999"
	brmSeeVni   = "999999"
)

// brmTrig is a trigger: the work, a settle, then the marker.
func brmTrig(work, mark string) string { return work + " && " + brmSettle + " && " + mark }

// brmLive is a live row: bridge's args, the fixture, the trigger and the
// ERE the monitor's output must match before SIGTERM.
func brmLive(kind brKind, name, args string, pre []string, trigger, until string) value {
	return monLive(kind, name, args, pre, trigger, until)
}

// brMonBuild makes a brmonitor row: a live value runs bridge under the
// helper, any other as itself.
func brMonBuild(vals []value) row {
	val := vals[0]
	r := row{
		Proto:   "route",
		Modules: bridgeModules,
		Expect:  expect{RC: intp(0), RefusedBy: refNone},
		Axes:    mergeFacts(vals),
	}
	for _, p := range val.Pre {
		r.Pre = append(r.Pre, preStep{Cmd: p})
	}
	if val.Facts["mode"] != "live" {
		r.Cmd = "bridge " + val.Arg
		return r
	}
	words := []string{"xtcp2-nl-brmon-ws", shq(val.Arg), shq(val.Facts["trigger"])}
	if u := val.Facts["until"]; u != "" {
		for _, re := range strings.Split(u, "\n") {
			words = append(words, shq(re))
		}
	}
	r.Cmd = strings.Join(words, " ")
	return r
}

// brmonitorSpace: `bridge monitor` live over five fixtures, file mode over
// the live rows' own notifications, batches, and the refusals.
func brmonitorSpace() *space {
	const (
		portLife = "ip link set d3 master br0 && bridge link set dev d3 cost 9 && ip link set d3 nomaster"
		netdev   = "ip link set d3 mtu 1400 && ip link set d3 down"
		fdbLife  = "bridge fdb add 02:00:00:00:0a:01 dev d1 master static vlan 10" +
			" && bridge fdb replace 02:00:00:00:0a:01 dev d2 master static vlan 10" +
			" && bridge fdb del 02:00:00:00:0a:01 dev d2 master vlan 10" +
			" && ip neigh add 192.0.2.5 lladdr 02:00:00:00:0a:05 dev br0"
		vxLife = "bridge fdb add 00:00:00:00:00:00 dev vx0 dst 192.0.2.1" +
			" && bridge fdb append 00:00:00:00:00:00 dev vx0 dst 192.0.2.2 port 4790 vni 200" +
			" && bridge fdb del 00:00:00:00:00:00 dev vx0 dst 192.0.2.1"
		mdbLife = "bridge mdb add dev br0 port d1 grp 239.1.1.1 permanent vid 10" +
			" && bridge mdb add dev br0 port d2 grp ff0e::1 permanent vid 10" +
			" && bridge mdb add dev br0 port d2 grp 01:02:03:04:05:06 permanent vid 10" +
			" && bridge mdb replace dev br0 port d1 grp 239.1.1.1 permanent vid 10" +
			" && bridge mdb del dev br0 port d1 grp 239.1.1.1 vid 10" +
			" && bridge link set dev d2 mcast_router 2"
		vlanLife = "bridge vlan add dev d1 vid 20 && bridge vlan add dev d2 vid 30-32" +
			" && bridge vlan del dev d1 vid 20 && bridge vlan global set dev br0 vid 10 mcast_igmp_version 3"
		vniLife = "bridge vni add dev vx1 vni 500 && bridge vni add dev vx1 vni 600-602 && bridge vni del dev vx1 vni 500"
		vlan20  = "bridge vlan add dev d1 vid 20"
		vlanFdb = "bridge vlan add dev d1 vid 20 && bridge fdb add 02:00:00:00:0a:01 dev d1 master static vlan 10"
		fdbAdd  = "bridge fdb add 02:00:00:00:0a:01 dev d1 master static vlan 10"
	)
	cmds := make([]value, 0, 30)
	cmds = append(cmds,
		// Each selector, with a NEW and a DEL of its kind.
		brmLive(brPos, "link", "monitor link", brmFix, brmTrig(portLife, brmMarkLink), brmSeeLink),       // K11, B67
		brmLive(brPos, "fdb", "monitor fdb", brmFix, brmTrig(fdbLife, brmMarkFdb), brmSeeFdb),            // K15, K16
		brmLive(brPos, "fdbvx", "monitor fdb", brmVxFix, brmTrig(vxLife, brmMarkVx), brmSeeFdb),          // a remote entry
		brmLive(brPos, "mdb", "monitor mdb", brmMdbFix, brmTrig(mdbLife, brmMarkMdb), brmSeeMdb),         // K14
		brmLive(brPos, "vlan", "monitor vlan", brmVlanFix, brmTrig(vlanLife, brmMarkVlan), brmSeeVlan),   // K10, K12, B70
		brmLive(brPos, "vni", "monitor vni", brmVniFix, brmTrig(vniLife, brmMarkVni), brmSeeVni),         // K13
		brmLive(brPos, "fdbvlan", "monitor fdb vlan", brmFix, brmTrig(vlanFdb, brmMarkVlan), brmSeeVlan), // two selectors
		// The groups a bare monitor and all join, and word order.
		brmLive(brCorner, "bare", "monitor", brmFix, brmTrig(vlan20, brmMarkFdb), brmSeeFdb),                // B58, K10
		brmLive(brCorner, "all", "monitor all", brmFix, brmTrig(vlan20, brmMarkFdb), brmSeeFdb),             // B58, banners
		brmLive(brCorner, "alllink", "monitor all link", brmFix, brmTrig(vlanFdb, brmMarkLink), brmSeeLink), // B60
		brmLive(brCorner, "linkall", "monitor link all", brmFix, brmTrig(vlanFdb, brmMarkLink), brmSeeLink), // B60
		brmLive(brCorner, "prefix", "monitor v", brmFix, brmTrig(vlan20, brmMarkVlan), brmSeeVlan),          // B59
		brmLive(brCorner, "prefix", "monitor fd", brmFix, brmTrig(fdbAdd, brmMarkFdb), brmSeeFdb),           // B59
		// The printers in monitor mode.
		brmLive(brCorner, "netdev", "monitor link", brmFix, brmTrig(netdev, brmMarkLink), brmSeeLink), // B67
		// Options.
		brmLive(brCorner, "stamp", "-t monitor fdb", brmFix, brmTrig(fdbAdd, brmMarkFdb), brmSeeFdb),
		brmLive(brCorner, "json", "-j monitor fdb", brmFix, brmTrig(fdbAdd, brmMarkFdb), brmSeeFdb), // B61
		brmLive(brPos, "details", "-d monitor link", brmFix, brmTrig(portLife, brmMarkLink), brmSeeLink),
		brmLive(brPos, "stats", "-s monitor vlan", brmVlanFix, brmTrig(vlan20, brmMarkVlan), brmSeeVlan),
	)
	// File mode over brmFix, whose names the records' ifindexes resolve to
	// by RTM_GETLINK (no ll_init_map, B66).
	events := append(clonePre(brmFix), monFile(brmEvents()))
	one := append(clonePre(brmFix), monFile(brmOne()))
	cmds = append(cmds,
		monOffline(brPos, "file", "monitor file m.bin", events),
		monOffline(brCorner, "file", "monitor file m.bin link", events), // B65
		monOffline(brCorner, "file", "monitor file m.bin all", events),  // banners
		monOffline(brCorner, "file", "-t monitor file m.bin", events),   // B75
		monOffline(brCorner, "file", "-j monitor file m.bin", events),   // B61
		monOffline(brPos, "file", "-d -s monitor file m.bin", events),
		monOffline(brBoundary, "one", "monitor file m.bin", one),
		monOffline(brBoundary, "empty", "monitor file m.bin", append(clonePre(brmFix), ": > m.bin")),
	)
	// Batches: statics that outlive the line (B62, B64, B69).
	for _, b := range []struct {
		name, opts string
		lines      []string
	}{
		{"filter-then-file", "", []string{"fdb show dev d1", "monitor file m.bin"}},       // B69
		{"all-then-file", "", []string{"monitor file m.bin all", "monitor file m.bin"}},   // B62
		{"show-then-stamped-file", "-t", []string{"fdb show", "monitor file m.bin"}},      // B64
		{"file-then-file", "", []string{"monitor file m.bin", "monitor file m.bin link"}}, // a file needs no rth
	} {
		v := bb(brCorner, "file", b.name, b.opts, false, batchFile(b.lines...), events)
		v.Facts["mode"] = "file"
		cmds = append(cmds, v)
	}
	tool := expect{RC: intp(255), RefusedBy: refIproute2}
	// The dump that fails on the closed rth never reaches the wire; every
	// request that did, the file's name lookups, was acknowledged.
	ack1 := expect{RC: intp(1), RefusedBy: refAckThenFail}
	rec := monRec(unix.RTM_NEWNEIGH, 0, monBody(brmFdbHex, 0), 0)
	brmBatchBad := func(name, opts string, lines []string, exp expect, why string) badValue {
		b := bbBad("file", name, opts, false, batchFile(lines...), events, exp, why)
		b.Value.Facts["mode"] = "file"
		return b
	}
	bad := []badValue{
		monBad("bare", "monitor help", nil, tool, "help prints the usage and exits 255 (B72)"),
		monBad("bare", "monitor h", nil, tool, "h is help by prefix, past every selector (B59)"),
		monBad("bare", "monitor f", nil, tool, "f is file, not fdb, and takes the next word (B59)"),
		monBad("bare", "monitor fdbx", nil, tool, "an unknown word"),
		monBad("bare", "monitor a", nil, tool, "all is strcmp: a is unknown (B59)"),
		monBad("bare", "monitor vn", nil, tool, "vni is strcmp and vn no prefix of vlan: unknown (B59)"),
		monBad("bare", "monitor file", nil, tool, "file with no value (B72)"),
		monBad("bare", "monitor file /nonexistent", nil, tool, "Cannot fopen"),
		monBad("trunc", "monitor file m.bin", append(clonePre(brmFix), monFile(rec[:len(rec)-8])), tool,
			"a record cut inside its body"),
		monBad("malformed", "monitor file m.bin", append(clonePre(brmFix), monFile(monRec(unix.RTM_NEWNEIGH, 0, nil, 8))), tool,
			"a record whose length is under the header's"),
		monBad("missing", "monitor file m.bin",
			append(clonePre(brmFix), monFile(monRec(unix.RTM_NEWTUNNEL, 0, monBody(brmVniHex, brmMissingIndex), 0))),
			expect{RC: intp(0), Errno: "ENODEV", RefusedBy: refKernelIgnored},
			"a record's ifindex the host lacks: ll_link_get's RTM_GETLINK gets ENODEV and the name is if9, rc 0 (B66)"),
		brmBatchBad("file-then-show", "", []string{"monitor file m.bin", "vlan show"}, ack1,
			"monitor closed rth, so the show's dump request fails with EBADF and exits 1 (B63)"),
		brmBatchBad("all-then-show", "", []string{"monitor file m.bin all", "fdb show"}, ack1,
			"the banner would leak into the show, but B63's EBADF exits first (B62)"),
		brmBatchBad("missing-then-show", "-force", []string{"monitor file /nonexistent", "link show"}, tool,
			"Cannot fopen exits -1, which ends even a -force batch"),
	}
	return &space{
		Name:    "brmonitor",
		Axes:    []axis{{Name: "cmd", Values: cmds}},
		Bad:     bad,
		Build:   brMonBuild,
		NegBase: func([]value) bool { return true },
	}
}
