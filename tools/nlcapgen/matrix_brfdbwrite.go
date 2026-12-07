package main

import "strings"

// The bridge fdb write space (gobridge 29C): `bridge fdb add`, `append`,
// `replace`, `del`/`delete` and `flush`, in one corpus directory,
// ws/brfdbwrite.
//
// bridge's side is bridge/fdb.c: fdb_modify (RTM_NEWNEIGH with
// CREATE|EXCL, CREATE|APPEND or CREATE|REPLACE, or RTM_DELNEIGH; an ndmsg,
// LLADDR, DST, VLAN, NH_ID, PORT, VNI, SRC_VNI, IFINDEX, then the
// NDA_FDB_EXT_ATTRS nest) and fdb_flush (one RTM_DELNEIGH with NLM_F_BULK;
// IFINDEX, VLAN, SRC_VNI, NH_ID, VNI, PORT, DST and the two masks), with
// lib/utils.c's get_addr and glibc's getservbyname. The kernel's side is
// net/core/rtnetlink.c's rtnl_fdb_add/rtnl_fdb_del and the default
// handlers, net/bridge/br_fdb.c's br_fdb_add, br_fdb_delete and
// br_fdb_delete_bulk, and drivers/net/vxlan/vxlan_core.c's vxlan_fdb_add,
// vxlan_fdb_delete and vxlan_fdb_delete_bulk.
//
// Each write is the captured command; its setup is in Pre, and one readback
// records what the kernel kept: `bridge -d fdb show br br0` for the bridge
// fixtures, `bridge -d fdb show dev vx0` or `dev d1` otherwise. The rows
// pin the leads of docs/netlink/upstream/iproute2-bridge-write.md,
// increment 29 (B114-B127, K54-K66; K67 is source only).
//
// Every row that pins what the kernel kept writes a value the fixture
// lacks: a new MAC, another port, sticky or notify on an entry without it.
// Determinism: fixed MACs, addrgenmode none before up, no packets.

// brFdbWriteModules are the modules the rows use.
var brFdbWriteModules = []string{"bridge", "vxlan"}

// fbrNfFix is br0 with vlan_filtering 0 and port d1: a port still has pvid 1
// (K55's vid 0 and vid 1).
var fbrNfFix = []string{
	"ip link add br0 address 02:00:00:00:01:00 type bridge vlan_filtering 0 && ip link set br0 addrgenmode none",
	brPorts("d1"),
}

// fvxBrFix is fdbVxFix's d5 and vx0 with vx0 a port of br0 (vlan_filtering
// 1) on vid 10, holding a bridge entry on vid 10 and one on vid 1 (K54,
// K61: master and self in one request).
var fvxBrFix = []string{
	brCreate(false),
	fdbVxFix[0],
	"ip link add vx0 address 02:00:00:00:01:10 type vxlan id 100 dstport 4789 local 192.0.2.10 nolearning" +
		" && ip link set vx0 addrgenmode none && ip link set vx0 master br0 && ip link set vx0 up && ip link set br0 up",
	"bridge vlan add dev vx0 vid 10",
	"bridge fdb add 02:00:00:00:0f:10 dev vx0 master static vlan 10",
	"bridge fdb add 02:00:00:00:0f:11 dev vx0 master static vlan 1",
	"bridge fdb add 02:00:00:00:0f:12 dev vx0 self dst 192.0.2.1",
}

// fdumFix is d1, a dummy alone: the default fdb handlers (K65).
var fdumFix = []string{
	"ip link add d1 address 02:00:00:00:01:01 type dummy && ip link set d1 addrgenmode none && ip link set d1 up",
}

// fbigFix is br0 with ports whose ifindex does not fit a short (B115): pa
// at 32768, pb at 65536 and pc at 65537, each holding one static entry, and
// d1 holding one.
var fbigFix = []string{
	brCreate(false),
	fbigPort("pa", "32768", "1a") + " && " + fbigPort("pb", "65536", "1b") + " && " + fbigPort("pc", "65537", "1c") +
		" && ip link add d1 address 02:00:00:00:01:01 type dummy && ip link set d1 addrgenmode none" +
		" && ip link set d1 master br0 && ip link set d1 up && ip link set br0 up",
	"bridge fdb add 02:00:00:00:10:1a dev pa master static && bridge fdb add 02:00:00:00:10:1b dev pb master static" +
		" && bridge fdb add 02:00:00:00:10:1c dev pc master static && bridge fdb add 02:00:00:00:10:01 dev d1 master static",
}

// fbigPort is a dummy br0 port with a fixed ifindex and MAC.
func fbigPort(name, index, mac string) string {
	return "ip link add " + name + " index " + index + " address 02:00:00:00:01:" + mac + " type dummy" +
		" && ip link set " + name + " addrgenmode none && ip link set " + name + " master br0 && ip link set " + name + " up"
}

// brFdbWriteFixes are the fixtures by name.
var brFdbWriteFixes = map[string][]string{
	"fbr": fdbFix, "fbrnf": fbrNfFix, "fvx": fdbVxFix, "fvxbr": fvxBrFix, "fdum": fdumFix, "fbig": fbigFix,
}

// brFdbModifyKeywords are the words fdb_modify's loop tests, and
// brFdbFlushKeywords fdb_flush's, for the space test.
var (
	brFdbModifyKeywords = []string{
		"dev", "dst", "nhid", "port", "vni", "src_vni", "via", "self", "master", "router", "local", "permanent",
		"temp", "static", "dynamic", "vlan", "use", "extern_learn", "sticky", "activity_notify", "inactive",
		"norefresh", "to",
	}
	brFdbFlushKeywords = []string{
		"dev", "master", "self", "permanent", "nopermanent", "static", "nostatic", "dynamic", "nodynamic",
		"added_by_user", "noadded_by_user", "extern_learn", "noextern_learn", "sticky", "nosticky", "offloaded",
		"nooffloaded", "router", "norouter", "brport", "vlan", "src_vni", "nhid", "vni", "port", "dst",
	}
)

// brFdbReadback is the readback an accepted write gets in fixture fix.
func brFdbReadback(fix string) []readback {
	switch fix {
	case "fvx":
		return []readback{{Name: "fdb", Cmd: "bridge -d fdb show dev vx0"}}
	case "fdum":
		return []readback{{Name: "fdb", Cmd: "bridge -d fdb show dev d1"}}
	}
	return []readback{{Name: "fdb", Cmd: "bridge -d fdb show br br0"}}
}

// brfdbwriteSpace: bridge fdb add, append, replace, del, delete and flush.
func brfdbwriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, fix, words string) {
		val := bc(kind, fix, words, brFdbWriteFixes[fix])
		cmds = append(cmds, val)
		rb[val.Name] = brFdbReadback(fix)
	}
	adds := func(kind brKind, fix string, words ...string) {
		for _, w := range words {
			add(kind, fix, w)
		}
	}

	// fdb_modify on the bridge: each verb, state and flag, and the ext
	// attrs, each on a MAC or port the fixture lacks.
	adds(brPos, "fbr",
		"fdb add 02:00:00:00:0c:01 dev d1 master static vlan 10",
		"fdb add 02:00:00:00:0c:02 dev d1 master", // permanent by default; vid 0 and its copies (K55)
		"fdb add 02:00:00:00:0c:03 dev d1 master dynamic vlan 10",
		"fdb add 02:00:00:00:0c:04 dev d2 master static sticky vlan 10",
		"fdb add 02:00:00:00:0c:05 dev d1 master extern_learn vlan 10",
		"fdb add 02:00:00:00:0c:06 dev d1 master static vlan 10 activity_notify",
		"fdb add 02:00:00:00:0c:07 dev d1 master static vlan 10 activity_notify inactive",
		"fdb add 02:00:00:00:0c:08 dev d1 master static vlan 10 norefresh",       // B126: a nest with DONT_REFRESH alone
		"fdb add 02:00:00:00:0c:09 dev br0 self permanent",                       // br0's own table
		"fdb add 02:00:00:00:0c:0a dev br0 self permanent vlan 1",                //
		"fdb add 02:00:00:00:0c:0b dev d1 master use vlan 10",                    // K58: use ignores the state
		"fdb add 02:00:00:00:0c:0c dev d1",                                       // self, the default handler on a port
		"fdb add 02:00:00:00:0c:0d dev d1 master local vlan 10",                  //
		"fdb add 02:00:00:00:0c:0e dev d1 master temp vlan 10",                   // temp is static (B124)
		"fdb add 02:00:00:00:0c:0f dev d1 master router vlan 10",                 // K58: router ignored
		"fdb append 02:00:00:00:0c:11 dev d1 master static vlan 10",              //
		"fdb append 02:00:00:00:0a:01 dev d2 master static vlan 10",              // K56: append moves it, as replace
		"fdb replace 02:00:00:00:0a:01 dev d2 master static vlan 10",             // a replace moves it
		"fdb replace 02:00:00:00:0a:06 dev d1 master static",                     // K57: clears notify
		"fdb replace 02:00:00:00:0c:12 dev d1 master static vlan 10",             // CREATE: a new entry
		"fdb replace 02:00:00:00:0a:04 dev d1 master static",                     // a sticky entry onto another port
		"fdb replace 02:00:00:00:0a:02 dev d2 master static",                     // K56: a permanent entry onto d2
		"fdb replace 02:00:00:00:01:01 dev d2 master static vlan 10",             // K56: d1's own MAC onto d2
		"fdb del 02:00:00:00:0a:01 dev d1 master vlan 10",                        //
		"fdb delete 02:00:00:00:0a:03 dev d2 master",                             // K59: vid 0 and every vlan
		"fdb d 02:00:00:00:0a:07 dev d1 self",                                    // the default handler's delete
		"fdb del 02:00:00:00:0a:02 dev d1 master",                                //
		"fdb del 02:00:00:00:01:01 dev d1 master vlan 1",                         // K59: a port's own MAC
		"fdb del 02:00:00:00:0a:01 dev d1 master vlan 10 static sticky use",      // B126: ignored on delete
		"fdb del 02:00:00:00:0a:06 dev d1 master activity_notify",                // B126: the nest on delete
		"fdb del 02:00:00:00:0a:01 dev d1 master",                                // K59: vid 0 absent, vid 10 deleted
		"fdb a 02:00:00:00:0c:13 dev d1 master static vlan 10",                   // a is add (B21)
		"fdb ap 02:00:00:00:0c:14 dev d1 master static vlan 10",                  // ap is append
		"fdb r 02:00:00:00:0c:15 dev d1 master static vlan 10",                   // r is replace
		"fdb add to 02:00:00:00:0c:16 dev d1 master static vlan 10",              // to is optional
		"fdb add 02:00:00:00:0c:17 dev d1 m s v 10",                              // B124: the prefixes
		"fdb add 02:00:00:00:0c:19 dev d1 m st v 10",                             // st is static
		"fdb add 02:00:00:00:0c:1a dev d1 ma e v 10",                             // e is extern_learn
		"fdb add 02:00:00:00:0c:1b dev d1 master static dynamic vlan 10",         // B124: REACHABLE
		"fdb add 02:00:00:00:0c:1c dev d1 master dynamic static vlan 10",         // B124: REACHABLE too
		"fdb add 02:00:00:00:0c:1d dev d1 master local dynamic vlan 10",          // B124: PERMANENT|REACHABLE
		"fdb add 02:00:00:00:0c:40:99 dev d1 master static vlan 10",              // B123: trailing text
		"fdb add -2:0:0:0:0:41 dev d1 master static vlan 10",                     // B123: a sign, fe
		"fdb add 0x02:0:0:0:0:42 dev d1 master static vlan 10",                   // B123: 0x
		"fdb add 100:0:0:0:0:43 dev d1 master static vlan 10",                    // B123: truncated to 00
		"fdb add 02:00:00:00:0c:44 dev d2 dev d1 master static vlan 10",          // B125: the last dev wins
		"fdb add 02:00:00:00:0c:45 dev d1 master static vlan 10 port 4789",       // B121: ignored by the bridge
		"fdb add 02:00:00:00:0c:46 dev d1 master static vlan 10 dst 192.0.2.5",   // B121: ignored by the bridge
		"fdb add 02:00:00:00:0c:47 dev d1 master static vlan 10 vni 5 src_vni 6", // B121
		"fdb add ff:ff:ff:ff:ff:ff dev d1 master static vlan 10",                 // K68: broadcast accepted
		"fdb add -1:0:0:0:0:1 dev d1 master static vlan 10",                      // B123, K68: -1 is ff, multicast accepted
	)
	// Boundaries: fdb_modify's short vlan (B114).
	adds(brBoundary, "fbr",
		"fdb add 02:00:00:00:0c:20 dev d1 master static vlan 1",
		"fdb add 02:00:00:00:0c:21 dev d1 master static vlan 65535",         // B114: -1, no VLAN, every vlan
		"fdb add 02:00:00:00:0c:22 dev d1 master static vlan -1",            // B114: no VLAN
		"fdb add 02:00:00:00:0c:23 dev d1 master static vlan 65535 vlan 10", // B114: -1 reads as unset
		"fdb add 02:00:00:00:0c:24 dev d1 master static vlan 65546",         // B114: 10
	)
	// vlan_filtering 0 (K55).
	adds(brPos, "fbrnf",
		"fdb add 02:00:00:00:0c:30 dev d1 master static",
		"fdb add 02:00:00:00:0c:31 dev d1 master static vlan 1",
	)
	// fdb_modify on the vxlan.
	adds(brPos, "fvx",
		"fdb add 02:00:00:00:0d:01 dev vx0 dst 192.0.2.5",
		"fdb add 02:00:00:00:0d:03 dev vx0 dst 192.0.2.5 port 4790 vni 200 src_vni 100 via d5",
		"fdb add 02:00:00:00:0d:04 dev vx0 nhid 10",
		"fdb add 02:00:00:00:0d:05 dev vx0 dst 192.0.2.5 static",
		"fdb add 02:00:00:00:0d:06 dev vx0 dst 192.0.2.5 sticky router", // K64: echoed back
		"fdb add 02:00:00:00:0d:07 dev vx0 dst 192.0.2.5 vlan 10",       // K64: ignored
		"fdb add 02:00:00:00:0d:08 dev vx0 dst 192.0.2.5 activity_notify norefresh",
		"fdb add 02:00:00:00:0d:09 dev vx0 dst 192.0.2.5 vni 300 vni 400", // B125: the last wins
		"fdb add 02:00:00:00:0d:0a dev vx0 nhid 10 port 0",                // B120: port 0 is unset
		"fdb add 01:00:5e:00:00:0c dev vx0 dst 192.0.2.5",                 // a multicast MAC
		"fdb add 02:00:00:00:0b:01 dev vx0 dst 192.0.2.3",                 // K69: EXCL misses the src_vni 300 entry
		"fdb append 00:00:00:00:00:00 dev vx0 dst 192.0.2.6",              // another remote on the default
		"fdb replace 02:00:00:00:0b:02 dev vx0 dst 192.0.2.9",             // K63: a nexthop entry, a no-op
		"fdb del 00:00:00:00:00:00 dev vx0 dst 192.0.2.2",                 // K62: port 4789 matches no remote
		"fdb del 00:00:00:00:00:00 dev vx0 dst 192.0.2.2 port 4790 vni 200 via d5",
		"fdb del 00:00:00:00:00:00 dev vx0 dst 192.0.2.99", // K62: no such remote
		"fdb del 02:00:00:00:0b:02 dev vx0",                // the nexthop entry
		"-4 fdb add 02:00:00:00:0d:0c dev vx0 dst default", // B121: 4 zero bytes
	)
	// Boundaries: port, vni, src_vni and nhid (B119, B120, B125).
	adds(brBoundary, "fvx",
		"fdb add 02:00:00:00:0d:10 dev vx0 dst 192.0.2.5 port 0",
		"fdb add 02:00:00:00:0d:11 dev vx0 dst 192.0.2.5 port 1",
		"fdb add 02:00:00:00:0d:12 dev vx0 dst 192.0.2.5 port 65535",
		"fdb add 02:00:00:00:0d:13 dev vx0 dst 192.0.2.5 port 0x12b6", // base 0
		"fdb add 02:00:00:00:0d:14 dev vx0 dst 192.0.2.5 port 011",    // octal 9
		"fdb add 02:00:00:00:0d:15 dev vx0 dst 192.0.2.5 port vxlan",  // getservbyname: 4789
		"fdb add 02:00:00:00:0d:16 dev vx0 dst 192.0.2.5 port domain", // 53
		"fdb add 02:00:00:00:0d:20 dev vx0 dst 192.0.2.5 vni 0",
		"fdb add 02:00:00:00:0d:21 dev vx0 dst 192.0.2.5 vni 16777215",
		"fdb add 02:00:00:00:0d:22 dev vx0 dst 192.0.2.5 vni 0x10",
		"fdb add 02:00:00:00:0d:23 dev vx0 dst 192.0.2.5 src_vni 16777215",
	)
	// The dummy's default handlers (K65).
	adds(brPos, "fdum",
		"fdb add 02:00:00:00:0e:01 dev d1",
		"fdb add 02:00:00:00:0e:02 dev d1 self permanent",
		"fdb add 01:00:5e:00:00:0e dev d1", // dev_mc_add
	)
	// master and self in one request (K54).
	adds(brPos, "fvxbr",
		"fdb add 02:00:00:00:0f:01 dev vx0 master self static dst 192.0.2.5",
		"fdb del 02:00:00:00:0f:10 dev vx0 master vlan 10",
	)
	// Ports whose ifindex does not fit a short (B115).
	adds(brPos, "fbig",
		"fdb add 02:00:00:00:10:2a dev pa master static", // fdb_modify's ifindex is an int
		"fdb flush dev br0 brport d1 static",
	)
	adds(brBoundary, "fbig",
		"fdb flush dev br0 brport pa static", // B115: 32768 is negative: the whole bridge
	)

	// fdb_flush on the bridge.
	adds(brPos, "fbr",
		"fdb flush dev br0",
		"fdb flush dev br0 brport d1",
		"fdb flush dev br0 vlan 10",
		"fdb flush dev br0 static",
		"fdb flush dev br0 nostatic",
		"fdb flush dev br0 permanent",
		"fdb flush dev br0 nopermanent",
		"fdb flush dev br0 dynamic",
		"fdb flush dev br0 nodynamic",
		"fdb flush dev br0 sticky",
		"fdb flush dev br0 nosticky static",
		"fdb flush dev br0 extern_learn",
		"fdb flush dev br0 noextern_learn static",
		"fdb flush dev br0 added_by_user",
		"fdb flush dev br0 noadded_by_user",
		"fdb flush dev br0 offloaded",
		"fdb flush dev br0 nooffloaded static",
		"fdb flush dev br0 norouter",          // K60: an unmapped mask is dropped: everything
		"fdb flush dev br0 self",              //
		"fdb flush dev d1 master",             // through the port
		"fdb flush dev d1 master vlan 10",     //
		"fdb flush dev br0 brport d1 static",  //
		"fdb flush dev br0 permanent dynamic", // B118: matches nothing
		"fdb flush dev br0 dynamic permanent", // B118: the same bytes
		"fdb flush dev br0 help permanent",    // B117: permanent swallowed
	)
	adds(brBoundary, "fbr",
		"fdb flush dev br0 vlan 1",
		"fdb flush dev br0 vlan 4094",
		"fdb flush dev br0 vlan 40000 static", // B116: negative, every vlan
		"fdb flush dev br0 vlan 65535 static", // B116
		"fdb flush dev br0 vlan -5 static",    // B116
		"fdb flush dev br0 vlan 65546 static", // B116: 10
	)
	// fdb_flush on the vxlan.
	adds(brPos, "fvx",
		"fdb flush dev vx0",
		"fdb flush dev vx0 dst 192.0.2.1",
		"fdb flush dev vx0 vni 200",
		"fdb flush dev vx0 port 4790",
		"fdb flush dev vx0 port vxlan",
		"fdb flush dev vx0 src_vni 300",
		"fdb flush dev vx0 nhid 10",
		"fdb flush dev vx0 permanent",
		"fdb flush dev vx0 router",
		"fdb flush dev vx0 permanent dynamic", // K60
	)
	// master and self flushes through the vxlan port (K61).
	adds(brPos, "fvxbr",
		"fdb flush dev vx0 master",
		"fdb flush dev vx0 master self",
	)

	// Batches.
	type batch struct {
		fix, name, opts string
		lines           []string
	}
	for _, b := range []batch{
		{"fbr", "add-flush-show", "", []string{
			"fdb add 02:00:00:00:0c:60 dev d1 master static vlan 10", "fdb flush dev br0 static", "fdb show br br0"}},
		{"fbr", "add-del", "", []string{
			"fdb add 02:00:00:00:0c:62 dev d1 master static vlan 10", "fdb del 02:00:00:00:0c:62 dev d1 master vlan 10"}},
		{"fdum", "add-del", "", []string{"fdb add 02:00:00:00:0e:03 dev d1", "fdb del 02:00:00:00:0e:03 dev d1"}},
		// K63 needs a unicast entry the lookup can reach: the fixture's
		// 0b:01 was added with src_vni 300 and is unreachable (K69).
		{"fvx", "k63-append", "", []string{
			"fdb add 02:00:00:00:0d:30 dev vx0 dst 192.0.2.3", "fdb append 02:00:00:00:0d:30 dev vx0 dst 192.0.2.7"}},
		{"fvx", "k63-replace", "", []string{
			"fdb add 02:00:00:00:0d:31 dev vx0 dst 192.0.2.3", "fdb replace 02:00:00:00:0d:31 dev vx0 dst 192.0.2.8"}},
	} {
		val := bb(brPos, b.fix, b.name, b.opts, false, batchFile(b.lines...), brFdbWriteFixes[b.fix])
		cmds = append(cmds, val)
		rb[val.Name] = brFdbReadback(b.fix)
	}

	// do_fdb runs ll_init_map (fdb.c:948) before it reads a word, so every
	// fdb command dumps links first: bridge's own refusals are
	// ack-then-fail.
	tool := expBridgeArgs
	tool1 := expect{RC: intp(1), RefusedBy: refAckThenFail}
	kern := func(errno, extack string) expect {
		return expect{RC: intp(255), Errno: errno, Extack: extack, RefusedBy: refKernel}
	}
	bad := func(fix, words string, exp expect, why string) badValue {
		return brBad(fix, words, brFdbWriteFixes[fix], exp, why)
	}
	badVid := "invalid vlan id"
	unsupAttr := "Unsupported attribute"
	mac := "02:00:00:00:0c:70"
	bads := []badValue{
		// The kernel's refusals, fdb_modify.
		bad("fbr", "fdb add "+mac+" dev d1 master static vlan 0", kern("EINVAL", badVid), "vid 0 is sent"),
		bad("fbr", "fdb add "+mac+" dev d1 master static vlan 4095", kern("EINVAL", badVid), "vid 4095"),
		bad("fbr", "fdb add "+mac+" dev d1 master static vlan 70000", kern("EINVAL", badVid), "B114: 4464"),
		bad("fbr", "fdb add "+mac+" dev d1 master static vlan abc", kern("EINVAL", badVid), "B114: atoi garbage is 0"),
		bad("fbr", "fdb add "+mac+" dev d1 master static vlan 4094", kern("EINVAL", ""), "K66: unconfigured vlan, no extack"),
		bad("fbrnf", "fdb add "+mac+" dev d1 master static vlan 10", kern("EINVAL", ""), "K55: only vid 1 with vlan_filtering 0"),
		bad("fbr", "fdb add 02:00:00:00:0a:01 dev d1 master static vlan 10", kern("EEXIST", ""), "EXCL on an existing entry"),
		bad("fbr", "fdb add "+mac+" dev d2 master sticky vlan 10", kern("EINVAL", ""), "K66: sticky with the default PERMANENT"),
		bad("fbr", "fdb add "+mac+" dev d2 m sti v 10", kern("EINVAL", ""), "B124: sti is sticky, K66"),
		bad("fbr", "fdb add "+mac+" dev d1 master static vlan 10 inactive", kern("EINVAL", ""), "B126, K57: notify 2 alone"),
		bad("fbr", "fdb add "+mac+" dev br0 self static", kern("EINVAL", ""), "K66: br0 self without PERMANENT"),
		bad("fbr", "fdb add "+mac+" dev br0 self use", kern("EINVAL", ""), "K58: NTF_USE on br0"),
		bad("fbr", "fdb add "+mac+" dev br0 self permanent vlan 10", kern("EINVAL", ""), "K66: br0 lacks vid 10"),
		bad("fbr", "fdb add 00:00:00:00:00:00 dev d1 master static vlan 10", kern("EINVAL", ""), "B123, K66: the zero MAC"),
		bad("fbr", "fdb add "+mac+" dev d1 master self static vlan 10", kern("EINVAL", ""),
			"K54: the bridge entry is added, the default handler refuses static"),
		bad("fbr", "fdb del 02:00:00:00:0a:01 dev d2 master vlan 10", kern("ENOENT", ""), "another port's entry"),
		bad("fbr", "fdb del "+mac+" dev d1 master vlan 10", kern("ENOENT", ""), "a missing entry"),
		bad("fvx", "fdb del 02:00:00:00:0b:01 dev vx0", kern("ENOENT", ""), "K69: the lookup uses vx0's vni 100"),
		bad("fvx", "fdb del 02:00:00:00:0b:01 dev vx0 src_vni 300", kern("ENOENT", ""), "K69: src_vni is ignored by the lookup"),
		bad("fvx", "fdb append 02:00:00:00:0b:01 dev vx0 dst 192.0.2.7 src_vni 300", kern("EEXIST", ""), "K69: the insert hits the stuck entry"),
		bad("fvx", "fdb replace 02:00:00:00:0b:01 dev vx0 dst 192.0.2.8 src_vni 300", kern("EEXIST", ""), "K69: as append"),
		bad("fvx", "fdb add "+mac+" dev vx0 nhid 0", kern("EINVAL", ""), "B120: nhid 0 is not sent; no DST or NH_ID"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst 2001:db8::5", kern("EAFNOSUPPORT", ""), "K64: v6 DST on a v4 vxlan"),
		bad("fvx", "-6 fdb add "+mac+" dev vx0 dst 2001:db8::6", kern("EAFNOSUPPORT", ""), "B121: -6, v6 DST on a v4 vxlan"),
		bad("fvx", "fdb add 02:00:00:00:0b:02 dev vx0 nhid 10", kern("EEXIST", ""), "EXCL on the nexthop entry"),
		bad("fvx", "fdb add "+mac+" dev vx0 nhid 1", kern("EINVAL", "Nexthop is not a multipath group"), "nexthop 1 is not a group"),
		bad("fvx", "fdb add "+mac+" dev vx0 nhid 4294967295", kern("EINVAL", "Nexthop id does not exist"), "no such nexthop"),
		bad("fvx", "fdb add "+mac+" dev vx0 nhid 10 via d5", kern("EINVAL", "DST, VNI, ifindex and port are mutually exclusive with NH_ID"), "B120: via passes the client"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst any", kern("EAFNOSUPPORT", "Unsupported address family"), "B121: a 0-byte DST"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst all", kern("EAFNOSUPPORT", "Unsupported address family"), "B121: as any"),
		bad("fvx", "fdb replace 00:00:00:00:00:00 dev vx0 dst 192.0.2.9", kern("ENOTSUP", "Cannot replace non-unicast fdb entries"), "K63: not unicast"),
		bad("fvx", "fdb del "+mac+" dev vx0", kern("ENOENT", ""), "a missing entry"),
		bad("fdum", "fdb add 02:00:00:00:0e:04 dev d1 static", kern("EINVAL", ""), "K65: the default handler needs PERMANENT"),
		bad("fdum", "fdb add 02:00:00:00:0e:04 dev d1 vlan 10", kern("EINVAL", ""), "K65: vlans aren't supported yet"),
		bad("fdum", "fdb add 02:00:00:00:0e:04 dev d1 master", kern("ENOTSUP", ""), "master on a device that is no port"),
		bad("fdum", "fdb del 02:00:00:00:0e:04 dev d1", kern("ENOENT", ""), "dev_uc_del of a missing address"),
		bad("fbr", "fdb add "+mac+" dev nosuch master static", expBridgeENODEV, "B122: return nodev"),
		bad("fbr", "fdb add "+mac+" dev d1 master static via nosuch", expBridgeENODEV, "B122: exit(nodev)"),
		// The kernel's refusals, fdb_flush.
		bad("fbr", "fdb flush dev br0 vlan 0", kern("ERANGE", "integer out of range"), "B116: vid 0 against the policy's 1-4094"),
		bad("fbr", "fdb flush dev br0 vlan 4095", kern("ERANGE", "integer out of range"), "the policy"),
		bad("fbr", "fdb flush dev br0 router", kern("EINVAL", "Unsupported fdb flush ndm flag bits set"), "B127"),
		bad("fbr", "fdb flush dev br0 vni 100", kern("EINVAL", unsupAttr), "K61: the bridge policy"),
		bad("fbr", "fdb flush dev br0 port 4789", kern("EINVAL", unsupAttr), "K61"),
		bad("fbr", "fdb flush dev br0 dst 192.0.2.1", kern("EINVAL", unsupAttr), "K61"),
		bad("fbr", "fdb flush dev d1", kern("ENOTSUP", ""), "self on a dummy port: no bulk delete"),
		bad("fbr", "fdb flush dev br0 master", kern("ENOTSUP", ""), "master on the bridge itself"),
		bad("fbig", "fdb flush dev br0 brport pc static", kern("EINVAL", "Flush device is not a bridge or bridge port"),
			"B115: 65537 is lo's ifindex 1"),
		bad("fvx", "fdb flush dev vx0 vlan 10", kern("EINVAL", unsupAttr), "K61: the vxlan policy"),
		bad("fvx", "fdb flush dev vx0 sticky", kern("EINVAL", "Unsupported fdb flush ndm flag bits set"), "B127: sticky on a vxlan"),
		bad("fbr", "fdb flush dev nosuch", expBridgeENODEV, "B122: Cannot find bridge device"),
		bad("fbr", "fdb flush dev br0 brport nosuch", expBridgeENODEV, "B122: Cannot find bridge port device"),
		// bridge's own refusals.
		bad("fbr", "fdb add dev d1", tool, "no address: required arguments"),
		bad("fbr", "fdb add "+mac, tool, "no dev: required arguments"),
		bad("fbr", "fdb add", tool, "nothing: required arguments"),
		bad("fbr", "fdb del dev d1 master", tool, "no address on delete"),
		bad("fbr", "fdb add zz:00:00:00:00:01 dev d1 master", tool, "B123: Invalid mac address"),
		bad("fbr", "fdb add 02:00:00:00:0c dev d1 master", tool, "five bytes"),
		bad("fbr", "fdb add dev d1 slef "+mac, tool, "B123: the typo is the address, the MAC duparg2 to"),
		bad("fbr", "fdb add "+mac+" dev d1 help", tool, "help is usage"),
		bad("fbr", "fdb add "+mac+" dev d1 h", tool, "B124: h is help"),
		bad("fbr", "fdb add "+mac+" dev d1 master vlan 10 vlan 20", tool, "B114: duparg2 vlan"),
		bad("fbr", "fdb add "+mac+" dev d1 master vlan", tool, "vlan with no value"),
		bad("fbr", "fdb add "+mac+" dev d1 master dev", tool, "dev with no value"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst foo", tool1, "B121: get_addr exits 1"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst 192.0.2.5 dst 192.0.2.6", tool, "duparg2 dst"),
		bad("fvx", "-6 fdb add "+mac+" dev vx0 dst 192.0.2.5", tool1, "B121: inet6 expected"),
		bad("fvx", "-4 fdb add "+mac+" dev vx0 dst 2001:db8::5", tool1, "B121: inet expected"),
		bad("fvx", "fdb add "+mac+" dev vx0 nhid 10 dst 192.0.2.5", tool, "B120: the exclusion"),
		bad("fvx", "fdb add "+mac+" dev vx0 nhid 10 vni 5", tool, "B120: the exclusion"),
		bad("fvx", "fdb add "+mac+" dev vx0 nhid abc", tool, "B120: \"id\" value is invalid"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst 192.0.2.5 port 65536", tool, "B119: invalid port"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst 192.0.2.5 port 4789x", tool, "B119: getservbyname"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst 192.0.2.5 port -1", tool, "B119: ULONG_MAX"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst 192.0.2.5 vni 16777216", tool, "B125: invalid VNI"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst 192.0.2.5 vni 08", tool, "B125: octal"),
		bad("fvx", "fdb add "+mac+" dev vx0 dst 192.0.2.5 src_vni 16777216", tool, "invalid src VNI"),
		bad("fbr", "fdb flush brport d1", tool, "Device is a required argument"),
		bad("fbr", "fdb flush", tool, "nothing"),
		bad("fbr", "fdb flush dev br0 bogus", tool, "B127: unknown command, then usage"),
		bad("fbr", "fdb flush dev br0 help", tool, "B117: help with nothing to swallow"),
		bad("fbr", "fdb flush dev br0 vlan 4096", tool, "B116: Invalid VLAN ID"),
		bad("fbr", "fdb flush dev br0 vlan 70000", tool, "B116: Invalid VLAN ID \"4464\""),
		bad("fbig", "fdb flush dev br0 brport pb static", tool, "B115: 65536 is 0"),
		bad("fbr", "fdb flush dev br0 brport d1 brport d2", tool, "duparg2 brport"),
		bad("fbr", "fdb flush dev br0 vlan 1 vlan 2", tool, "duparg2 vlan"),
		bad("fvx", "fdb flush dev vx0 dst 192.0.2.1 dst 192.0.2.2", tool, "duparg2 dst"),
		bad("fvx", "fdb flush dev vx0 nhid abc", tool, "B120: \"nid\" value is invalid"),
		bad("fvx", "fdb flush dev vx0 port 65536", tool, "B119"),
		bad("fvx", "fdb flush dev vx0 dst foo", tool1, "B121"),
		bad("fbr", "fdb fl dev br0", tool, "B21: flush is exact"),
		// Batches.
		bbBad("fbr", "nodev-force", "-force", false, batchFile(
			"fdb add "+mac+" dev nosuch master static",
			"fdb add 02:00:00:00:0c:71 dev d1 master static vlan 10"), fdbFix,
			expect{RC: intp(1), Errno: "ENODEV", RefusedBy: refKernel},
			"B122: return nodev: -force carries on and the second line is sent"),
		bbBad("fbr", "via-force", "-force", false, batchFile(
			"fdb add "+mac+" dev d1 master static via nosuch",
			"fdb add 02:00:00:00:0c:71 dev d1 master static vlan 10"), fdbFix, expBridgeENODEV,
			"B122: exit(nodev) ends the batch"),
		bbBad("fvx", "getaddr-force", "-force", false, batchFile(
			"fdb add "+mac+" dev vx0 dst foo",
			"fdb add 02:00:00:00:0c:71 dev vx0 dst 192.0.2.5"), fdbVxFix, tool1,
			"get_addr exits 1: the batch ends"),
		bbBad("fbr", "required-force", "-force", false, batchFile(
			"fdb add dev d1",
			"fdb add 02:00:00:00:0c:71 dev d1 master static vlan 10"), fdbFix,
			expect{RC: intp(1), RefusedBy: refAckThenFail}, "the required check returns -1: -force carries on"),
		bbBad("fbr", "selfpartial-force", "-force", false, batchFile(
			"fdb add "+mac+" dev d1 master self static vlan 10",
			"fdb show br br0"), fdbFix, expect{RC: intp(1), Errno: "EINVAL", RefusedBy: refKernel},
			"K54: the bridge entry stays after the self step fails"),
		bbBad("fbr", "vid0excl-force", "-force", false, batchFile(
			"fdb add 02:00:00:00:0c:72 dev d1 master static vlan 10",
			"fdb add 02:00:00:00:0c:72 dev d1 master static",
			"fdb show br br0"), fdbFix, expect{RC: intp(1), Errno: "EEXIST", RefusedBy: refKernel},
			"K55: vid 0 is added, then the vid 10 copy is EEXIST"),
		bbBad("fvxbr", "vxpartial-force", "-force", false, batchFile(
			"fdb add "+mac+" dev vx0 master self static nhid 99",
			"fdb show br br0"), fvxBrFix, expect{RC: intp(1), Errno: "EINVAL", RefusedBy: refKernel},
			"K54: the bridge ignores nhid, the vxlan refuses it"),
		bbBad("fvxbr", "flushpartial-force", "-force", false, batchFile(
			"fdb flush dev vx0 master self vlan 10",
			"fdb show br br0"), fvxBrFix, expect{RC: intp(1), Errno: "EINVAL", RefusedBy: refKernel},
			"K61: the bridge flushes vid 10, then the vxlan refuses VLAN"),
	}

	sp := &space{
		Name: "brfdbwrite",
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
			Modules:  brFdbWriteModules,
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
