package main

import (
	"slices"
	"strconv"
	"strings"
)

// The action write space (gotc 22C): `tc actions add|change|replace|
// delete|flush` and the parse side of the increment-12 kinds (police,
// mirred, skbedit, vlan, csum, nat, simple, connmark, ctinfo, sample,
// skbmod and mpls), standalone and inside filters, in one corpus
// directory, ws/tcactwrite.
//
// tc's side is tc/m_action.c (do_action, tc_action_modify, tc_action_gd
// and tc_act_list_or_flush, parse_action), tc_util.c's
// parse_action_control family and each kind's parse in tc/m_<kind>.c, at
// v7.2.0. The kernel's side is net/sched/act_api.c and each act_<kind>.c.
//
// Each standalone write is the captured command, its setup in Pre, and a
// readback (`tc actions ls action <kind>`) of what the kernel kept; a
// filter write reads the filter back. The rows pin the plan's leads
// (docs/netlink/upstream/iproute2-tc-action-write.md, W156-W215): police's
// inverted message (W156), its control words (W157), mirred's control
// (W158), skipped words (W159), blockid 0 (W160), dev and blockid
// (W161), the device (W162), mpu (W163), cell_log 0 (W164) and its UB
// shift (W165), rates that round to 0 (W166), the pps burst (W167),
// conform-exceed (W168, W169), prefix collisions (W170), vlan's id (W171)
// and MACs (W172), csum's index (W173), skbedit's mark and priority
// (W174), control after index (W175), a command after an add (W176), an
// empty add (W177), delete's index 0 (W178) and 33 actions (W179),
// flush's since (W180), its skipped word (W181) and failures (W182),
// skip_sw with skip_hw (W183), police's messages (W184), exit(-1) in a
// -force batch (W185), bare tc actions (W186); simple's 32-byte copy
// (W189) and order (W190), bare kinds (W191), nat's message (W192),
// repeat (W193), prefix (W194) and IPv4 forms (W195), skbmod's MACs
// (W196), modes (W197), etype 0 (W198), stderr (W199), index base (W200),
// exit paths (W201), mpls's usage (W202), label (W203), protocol 0
// (W204), action word (W205), prefixes (W206) and label 3 (W207),
// ctinfo's statemask (W208, W209), the kind-word loop (W210), sample's
// messages (W211) and index (W212), simple with no sdata (W213), and goto
// with a bad chain (W215). Capturing found two more: a failed delete's
// return of 1 that do_action doesn't stop on (W187), and police's rate
// with avrate refused with no message (W188).
//
// gotc refuses by name what waits for increment 23: pedit, tunnel_key,
// ife, ct, gate and the bpf action. tc and the kernel accept them, so
// their "out-" rows are positive.
//
// Writes are plain only. Determinism: explicit indexes, fixed MACs, no
// packets.

// tcActWriteModules are the qdisc, classifier and action modules the
// rows use; act_connmark and act_ctinfo pull in nf_conntrack and
// act_sample psample.
var tcActWriteModules = []string{
	"sch_htb", "sch_ingress",
	"cls_basic", "cls_cgroup", "cls_flow", "cls_fw", "cls_matchall", "cls_route", "cls_u32",
	"act_gact", "act_police", "act_mirred", "act_skbedit", "act_vlan", "act_csum", "act_nat",
	"act_simple", "act_connmark", "act_ctinfo", "act_sample", "act_skbmod", "act_mpls",
	"act_pedit", "act_tunnel_key", "act_ife", "act_ct", "act_gate", "act_bpf",
}

// tcAwKinds are the twelve kinds, in the plan's order.
var tcAwKinds = []string{
	"police", "mirred", "skbedit", "vlan", "csum", "nat", "simple", "connmark", "ctinfo", "sample", "skbmod", "mpls",
}

// tcAwOne is one valid action of each kind, without its index: the add,
// change, replace, delete and flush grid builds on it.
var tcAwOne = map[string]string{
	"police":   "police rate 1mbit burst 10k",
	"mirred":   "mirred egress redirect dev d1",
	"skbedit":  "skbedit mark 5",
	"vlan":     "vlan pop",
	"csum":     "csum iph",
	"nat":      "nat ingress 10.0.0.0/8 192.168.0.1",
	"simple":   "simple sdata hello",
	"connmark": "connmark zone 5",
	"ctinfo":   "ctinfo dscp 0xfc000000",
	"sample":   "sample rate 100 group 5",
	"skbmod":   "skbmod swap mac",
	"mpls":     "mpls pop protocol ipv4",
}

// tcAwTwo is a second form of each kind, for change and replace.
var tcAwTwo = map[string]string{
	"police":   "police rate 2mbit burst 20k",
	"mirred":   "mirred egress mirror dev d1",
	"skbedit":  "skbedit priority 5",
	"vlan":     "vlan push id 100",
	"csum":     "csum tcp",
	"nat":      "nat egress 10.1.2.3 10.4.5.6",
	"simple":   "simple sdata world",
	"connmark": "connmark zone 6",
	"ctinfo":   "ctinfo cpmark 0xff",
	"sample":   "sample rate 200 group 6",
	"skbmod":   "skbmod set etype 0xbeef",
	"mpls":     "mpls dec_ttl",
}

// tcAwPre is the base (20C's: d0 with clsact, d1 with an htb root, two
// classes and ingress block 10) plus setup lines.
func tcAwPre(lines ...string) []string {
	return append(clonePre(tcFwriteBase), lines...)
}

// tcAwRb is the readback of one kind's actions.
func tcAwRb(kind string) readback {
	return readback{Name: "dump", Cmd: "tc actions ls action " + kind}
}

// tcAwRange is n actions of form, indexes lo upward.
func tcAwRange(form string, lo, n int) string {
	var b strings.Builder
	for i := lo; i < lo+n; i++ {
		b.WriteString(" action " + form + " index " + strconv.Itoa(i))
	}
	return b.String()
}

// tcAwSdata is an n-byte sdata word.
func tcAwSdata(n int) string { return strings.Repeat("s", n) }

// tcactwriteSpace: the action writes of the twelve kinds.
func tcactwriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, fix string, r readback, words string, pre []string) {
		val := bc(kind, fix, words, pre)
		cmds = append(cmds, val)
		rb[val.Name] = []readback{r}
	}
	base := tcFwriteBase
	// a is a standalone add of one kind: "actions add action <words>".
	a := func(kind brKind, fix, k, words string) {
		add(kind, fix, tcAwRb(k), "actions add action "+words, base)
	}

	// The verb grid: each kind's add, change, replace, delete and flush,
	// the last four on an action made first.
	for _, k := range tcAwKinds {
		one, two := tcAwOne[k], tcAwTwo[k]
		made := tcAwPre("tc actions add action " + one + " index 1")
		a(brPos, "v-add", k, one+" index 1")
		add(brPos, "v-change", tcAwRb(k), "actions change action "+two+" index 1", made)
		add(brPos, "v-replace", tcAwRb(k), "actions replace action "+two+" index 1", made)
		add(brPos, "v-replace-new", tcAwRb(k), "actions replace action "+two+" index 2", base)
		add(brPos, "v-delete", tcAwRb(k), "actions delete action "+k+" index 1", made)
		add(brPos, "v-flush", tcAwRb(k), "actions flush action "+k,
			tcAwPre("tc actions add action "+one+" index 1", "tc actions add action "+one+" index 2"))
	}

	// police: every keyword.
	a(brPos, "pol", "police", "police rate 1mbit burst 10k mtu 2k index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k peakrate 2mbit mtu 2k index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k/8 mtu 2k/8 index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k overhead 20 linklayer atm mpu 64 index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k linklayer ethernet index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k conform-exceed drop/pipe index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k conform-exceed pipe/reclassify index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k conform-exceed continue index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k drop index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k pass index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k reclassify index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k shot index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k ok index 1")
	a(brPos, "pol", "police", "police pkts_rate 1000 pkts_burst 100 index 1")
	a(brPos, "pol", "police", "police rate 40gbit burst 1m index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k peakrate 40gbit mtu 2k index 1")
	a(brPos, "pol", "police", "police rate 100kbit burst 10k index 1")
	a(brPos, "pol", "police", "police rate 1Mibit burst 10Kb index 1")
	a(brPos, "pol", "police", "police rate 125000bps burst 10k index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k action drop index 1")
	a(brPos, "pol", "police", "police rate 1mbit burst 10k index 1 cookie 0102")
	a(brCorner, "pol", "police", "police rate 1mbit burst 10k")
	a(brCorner, "pol", "police", "police index 1 rate 1mbit burst 10k")
	a(brBoundary, "pol", "police", "police rate 1mbit burst 10k mtu 256 index 1")
	a(brBoundary, "pol", "police", "police rate 1mbit burst 10k mpu 65535 index 1")
	a(brBoundary, "w163", "police", "police rate 1mbit burst 10k mpu 65536 index 1")
	a(brCorner, "w163-norate", "police", "police pkts_rate 1000 pkts_burst 100 mpu 64 overhead 4 index 1")
	a(brCorner, "w165", "police", "police rate 1mbit burst 10k mtu 4294967295 index 1")
	a(brCorner, "w166-0", "police", "police rate 0 rate 1mbit burst 10k index 1")
	a(brCorner, "w167", "police", "police pkts_rate 1 pkts_burst 1000 index 1")
	a(brCorner, "w168", "police", "police rate 1mbit burst 10k conform-exceed drop pass index 1")
	a(brCorner, "w170-p", "police", "police rate 1mbit burst 10k p 2mbit mtu 2k index 1")
	a(brCorner, "w170-o", "police", "police rate 1mbit burst 10k o index 1")
	a(brCorner, "w157", "police", "police rate 1mbit burst 10k trap index 1")
	a(brCorner, "pol-none", "police", "police index 1")
	a(brCorner, "w166", "police", "police rate 7bit burst 10k mtu 1500 index 1")
	a(brCorner, "w166-nan", "police", "police rate nan burst 10k index 1")

	// mirred.
	a(brPos, "mir", "mirred", "mirred egress mirror dev d1 index 1")
	a(brPos, "mir", "mirred", "mirred ingress redirect dev d1 index 1")
	a(brPos, "mir", "mirred", "mirred ingress mirror dev d1 index 1")
	a(brPos, "mir", "mirred", "mirred egress redirect blockid 10 index 1")
	a(brPos, "mir", "mirred", "mirred egress mirror dev d1 pipe index 1")
	a(brPos, "mir", "mirred", "mirred egress mirror dev d1 drop index 1")
	a(brPos, "mir", "mirred", "mirred egress redirect dev d1 index 1 cookie aabb")
	a(brCorner, "w158", "mirred", "mirred egress redirect dev d1 pipe index 1")
	a(brCorner, "w159", "mirred", "mirred egress bogus egress redirect dev d1 index 1")
	a(brCorner, "w162-junk", "mirred", "mirred egress redirect dev if3junk index 1")
	a(brCorner, "w170-i", "mirred", "mirred i redirect dev d1 index 1")
	a(brCorner, "w175-mir", "mirred", "mirred egress mirror dev d1 index 1 pipe")

	// skbedit.
	a(brPos, "skb", "skbedit", "skbedit queue_mapping 3 index 1")
	a(brPos, "skb", "skbedit", "skbedit priority 1:2 index 1")
	a(brPos, "skb", "skbedit", "skbedit mark 0x10/0xff index 1")
	a(brPos, "skb", "skbedit", "skbedit ptype host index 1")
	a(brPos, "skb", "skbedit", "skbedit ptype otherhost index 1")
	a(brPos, "skb", "skbedit", "skbedit ptype broadcast index 1")
	a(brPos, "skb", "skbedit", "skbedit ptype multicast index 1")
	a(brPos, "skb", "skbedit", "skbedit inheritdsfield index 1")
	a(brPos, "skb", "skbedit", "skbedit queue_mapping 3 priority 5 mark 7 ptype host inheritdsfield pipe index 1")
	a(brBoundary, "skb", "skbedit", "skbedit queue_mapping 65535 index 1")
	a(brBoundary, "w174", "skbedit", "skbedit priority 10 index 1")
	a(brBoundary, "w174-wrap", "skbedit", "skbedit priority 100000001 index 1")
	a(brCorner, "w174-mark", "skbedit", "skbedit mark 5/0xff mark 6 index 1")
	a(brCorner, "w174-base", "skbedit", "skbedit mark 010 index 1")
	a(brCorner, "w170-skb", "skbedit", "skbedit p 5 index 1")
	a(brCorner, "w175", "skbedit", "skbedit mark 1 index 5 pipe")

	// vlan.
	a(brPos, "vl", "vlan", "vlan push id 100 protocol 802.1ad priority 3 index 1")
	a(brPos, "vl", "vlan", "vlan push id 100 protocol 802.1q index 1")
	a(brPos, "vl", "vlan", "vlan modify id 200 priority 7 index 1")
	a(brPos, "vl", "vlan", "vlan push_eth dst_mac 02:00:00:00:00:01 src_mac 02:00:00:00:00:02 index 1")
	a(brPos, "vl", "vlan", "vlan pop_eth index 1")
	a(brPos, "vl", "vlan", "vlan pop pipe index 1")
	a(brBoundary, "vl", "vlan", "vlan push id 0 index 1")
	a(brBoundary, "vl", "vlan", "vlan push id 4094 index 1")
	a(brCorner, "w171", "vlan", "vlan push id 010 index 1")
	a(brCorner, "w172", "vlan", "vlan push_eth dst_mac aa src_mac 1.2.3.4 index 1")
	a(brCorner, "w172-long", "vlan", "vlan push_eth dst_mac 02:00:00:00:00:01:02:03 src_mac 02:00:00:00:00:02 index 1")
	a(brCorner, "w170-vl", "vlan", "vlan p index 1")
	a(brCorner, "w175-vl", "vlan", "vlan pop index 3 drop")

	// csum.
	for _, fl := range []string{"iph", "icmp", "igmp", "tcp", "udp", "udplite", "sctp"} {
		a(brPos, "cs", "csum", "csum "+fl+" index 1")
	}
	a(brBoundary, "cs", "csum", "csum iph icmp igmp tcp udp udplite sctp index 1")
	a(brPos, "cs", "csum", "csum iph and tcp and udp drop index 1")
	a(brCorner, "w173", "csum", "csum index 5")
	a(brCorner, "w173-drop", "csum", "csum index 5 drop")
	a(brCorner, "w170-cs", "csum", "csum i u index 1")
	a(brCorner, "w175-cs", "csum", "csum tcp index 3 pipe")

	// nat.
	a(brPos, "nat", "nat", "nat ingress 10.0.0.0/24 192.168.0.1 index 1")
	a(brPos, "nat", "nat", "nat egress 10.1.2.3 10.4.5.6 index 1")
	a(brPos, "nat", "nat", "nat egress 10.1.2.3/32 10.4.5.6 drop index 1")
	a(brBoundary, "nat", "nat", "nat egress 0.0.0.0/0 10.4.5.6 index 1")
	a(brBoundary, "nat", "nat", "nat ingress default 10.4.5.6 index 1")
	a(brCorner, "w193", "nat", "nat egress 10.0.0.0/8 2.0.0.0 nat ingress 11.0.0.0/8 3.0.0.0 index 1")
	a(brCorner, "w194", "nat", "nat egress 10.0.0.0/8 1.2.3.4/16 index 1")
	a(brCorner, "w195", "nat", "nat egress 010.0.0.1 10.1 index 1")
	a(brCorner, "w195-mask", "nat", "nat egress 10.0.0.0/0x10 10.1.0.0 index 1")
	a(brCorner, "w195-dot", "nat", "nat egress 10.0.0.0/255.255.0.0 10.1.0.0 index 1")

	// simple: sdata of 0 (none), 5, 31, 32 and 33 bytes.
	a(brPos, "sim", "simple", "simple sdata hello index 1")
	a(brPos, "sim", "simple", "simple sdata hello drop index 1")
	a(brBoundary, "sim", "simple", "simple sdata "+tcAwSdata(31)+" index 1")
	a(brBoundary, "sim", "simple", "simple sdata "+tcAwSdata(30)+" index 1")
	a(brCorner, "w189", "simple", "simple sdata hi index 7")
	a(brCorner, "w190", "simple", "simple sdata x index 5 drop")

	// connmark and ctinfo.
	a(brPos, "cm", "connmark", "connmark index 1")
	a(brPos, "cm", "connmark", "connmark zone 0 index 1")
	a(brBoundary, "cm", "connmark", "connmark zone 65535 index 1")
	a(brPos, "cm", "connmark", "connmark zone 5 drop index 1")
	a(brPos, "cti", "ctinfo", "ctinfo dscp 0xfc000000 0x01000000 index 1")
	a(brPos, "cti", "ctinfo", "ctinfo cpmark 0xffffffff zone 3 index 1")
	a(brPos, "cti", "ctinfo", "ctinfo cpmark index 1")
	a(brPos, "cti", "ctinfo", "ctinfo dscp 0x3f index 1")
	a(brPos, "cti", "ctinfo", "ctinfo dscp 0xfc000000 cpmark 0xff zone 3 pipe index 1")
	a(brCorner, "w209", "ctinfo", "ctinfo cpmark 0 index 1")
	a(brCorner, "cti-none", "ctinfo", "ctinfo index 1")
	a(brCorner, "w210", "ctinfo", "ctinfo c dscp 0xfc000000 index 1")
	a(brCorner, "w210-cm", "connmark", "connmark co zone 5 index 1")

	// sample.
	a(brPos, "smp", "sample", "sample rate 100 group 5 trunc 64 index 1")
	a(brPos, "smp", "sample", "sample rate 1 group 1 index 1")
	a(brPos, "smp", "sample", "sample rate 100 group 5 drop index 1")
	a(brBoundary, "smp", "sample", "sample rate 4294967295 group 4294967295 trunc 4294967295 index 1")
	a(brBoundary, "smp", "sample", "sample rate 1 group 1 trunc 0 index 1")

	// skbmod.
	a(brPos, "smod", "skbmod", "skbmod set dmac 02:00:00:00:00:01 set smac 02:00:00:00:00:02 index 1")
	a(brPos, "smod", "skbmod", "skbmod set etype 0x800 index 1")
	a(brPos, "smod", "skbmod", "skbmod set dmac 02:00:00:00:00:01 set etype 0x86dd drop index 1")
	a(brPos, "smod", "skbmod", "skbmod ecn index 1")
	a(brCorner, "w196", "skbmod", "skbmod set dmac 02:00:00:00:00:01:junk index 1")
	a(brCorner, "w196-x", "skbmod", "skbmod set dmac 0x02:1aa:00:00:00:01 index 1")
	a(brCorner, "w197", "skbmod", "skbmod set dmac 02:00:00:00:00:01 swap mac index 1")
	a(brCorner, "w197-mac", "skbmod", "skbmod mac index 1")
	a(brCorner, "w200", "skbmod", "skbmod swap mac index 010")

	// mpls.
	a(brPos, "mp", "mpls", "mpls push label 100 tc 3 ttl 64 index 1")
	a(brPos, "mp", "mpls", "mpls push protocol mpls_mc label 100 bos 0 index 1")
	a(brPos, "mp", "mpls", "mpls mac_push label 300 bos 1 index 1")
	a(brPos, "mp", "mpls", "mpls modify label 200 tc 7 ttl 255 index 1")
	a(brPos, "mp", "mpls", "mpls dec_ttl pipe index 1")
	a(brPos, "mp", "mpls", "mpls pop protocol ipv6 index 1")
	a(brBoundary, "mp", "mpls", "mpls push label 1048575 index 1")
	a(brBoundary, "mp", "mpls", "mpls push label 0 ttl 1 index 1")
	a(brCorner, "w204", "mpls", "mpls push label 5 protocol 0 index 1")
	a(brCorner, "w206", "mpls", "mpls p protocol ipv4 index 1")

	// Increment 23's kinds: tc and the kernel accept them, and gotc
	// refuses them by name until then.
	a(brPos, "out-pedit", "pedit", "pedit ex munge ip ttl set 10 index 1")
	a(brPos, "out-tunnel_key", "tunnel_key", "tunnel_key unset index 1")
	a(brPos, "out-ife", "ife", "ife encode allow mark index 1")
	a(brPos, "out-ct", "ct", "ct commit index 1")
	a(brPos, "out-gate", "gate", "gate base-time 0 sched-entry open 1000000 -1 -1 index 1")
	a(brPos, "out-bpf", "bpf", "bpf bytecode '1,6 0 0 0' index 1")

	// The frame: cookie, hw_stats, no_percpu, skip_sw, the 32-action
	// bound and several kinds in one add.
	a(brPos, "fr", "gact", "gact pass index 1 cookie 0102030405060708090a0b0c0d0e0f10")
	a(brPos, "fr", "gact", "gact pass index 1 hw_stats immediate")
	a(brPos, "fr", "gact", "gact pass index 1 hw_stats delayed")
	a(brPos, "fr", "gact", "gact pass index 1 hw_stats disabled")
	a(brPos, "fr", "gact", "gact pass index 1 no_percpu")
	a(brCorner, "w170-hw", "gact", "gact pass index 1 hw_stats d")
	add(brPos, "fr", tcAwRb("gact"), "actions add action police rate 1mbit burst 10k index 1 action mirred egress redirect dev d1 index 1"+
		" action skbedit mark 1 index 1 action gact drop index 2", base)
	add(brBoundary, "fr32", tcAwRb("gact"), "actions add"+tcAwRange("gact pass", 1, 32), base)
	add(brBoundary, "w179", tcAwRb("gact"), "actions delete"+tcAwRange("gact", 1, 33),
		tcAwPre("tc actions add"+tcAwRange("gact pass", 1, 32), "tc actions add action gact pass index 33"))
	add(brPos, "fr", tcAwRb("simple"), "actions add action simple sdata a index 1 action simple sdata b index 2", base)
	add(brPos, "fr-del2", tcAwRb("gact"), "actions delete action gact index 1 action gact index 2",
		tcAwPre("tc actions add action gact pass index 1 action gact drop index 2"))
	add(brPos, "fr-del-mixed", tcAwRb("gact"), "actions delete action gact index 1 action police index 1",
		tcAwPre("tc actions add action gact pass index 1 action police rate 1mbit burst 10k index 1"))
	add(brPos, "fr-del-abbrev", tcAwRb("gact"), "actions del action gact index 1", tcAwPre("tc actions add action gact pass index 1"))

	// m_action.c's own corners.
	add(brCorner, "w177", tcAwRb("gact"), "actions add action get action gact index 1", tcAwPre("tc actions add action gact pass index 1"))
	add(brCorner, "w180", tcAwRb("gact"), "actions flush action gact since 1000", tcAwPre("tc actions add action gact pass index 1"))
	add(brCorner, "w181", tcAwRb("gact"), "actions flush foo gact", tcAwPre("tc actions add action gact pass index 1"))
	add(brCorner, "w182", tcAwRb("gact"), "actions flush action nosuch", base)
	add(brCorner, "flush-empty", tcAwRb("gact"), "actions flush action gact", base)
	add(brCorner, "w186", tcAwRb("gact"), "actions", base)
	add(brCorner, "two-cmds", tcAwRb("gact"), "actions add action gact drop index 1 delete action gact index 1", base)
	add(brCorner, "two-adds", tcAwRb("gact"), "actions add action gact drop index 1 add action gact pass index 2", base)

	// Inside filters: a matchall carrying each kind, and filter-side
	// police on the six kinds that take it.
	for _, k := range tcAwKinds {
		add(brPos, "f-"+k, tcFwRbE, tcFwM+"action "+tcAwOne[k], base)
	}
	add(brPos, "f-u32", tcFwRbI, tcFwI+"pref 12 protocol ip handle 800::1 u32 match ip src 10.0.0.0/8 action skbedit mark 1 action mirred egress mirror dev d1", base)
	add(brPos, "f-list", tcFwRbE, tcFwM+"action police rate 1mbit burst 10k action vlan push id 5 action csum iph action nat egress 10.0.0.1 10.0.0.2", base)
	add(brPos, "f-bind", tcFwRbE, tcFwM+"action police index 1", tcAwPre("tc actions add action police rate 1mbit burst 10k index 1"))
	add(brPos, "fp-basic", tcFwRbI, tcFwI+"pref 1 protocol all handle 1 basic police rate 1mbit burst 10k drop", base)
	add(brPos, "fp-cgroup", tcFwRbE, tcFwE+"pref 1 protocol all handle 1 cgroup police rate 1mbit burst 10k drop", base)
	add(brPos, "fp-fw", tcFwRbP, tcFwP+"pref 40 protocol ip handle 5 fw police rate 1mbit burst 10k drop", base)
	add(brPos, "fp-route", tcFwRbP, tcFwP+"pref 41 protocol ip route to 5 police rate 1mbit burst 10k drop", base)
	add(brPos, "fp-u32", tcFwRbI, tcFwI+"pref 12 protocol ip u32 match ip src 10.0.0.0/8 police rate 1mbit burst 10k drop", base)
	add(brPos, "fp-flow", tcFwRbP, tcFwP+"pref 30 protocol ip handle 1 flow hash keys dst divisor 8 police rate 1mbit burst 10k drop", base)
	add(brPos, "fp-act", tcFwRbI, tcFwI+"pref 1 protocol all handle 1 basic police rate 1mbit burst 10k drop action pass", base)
	add(brPos, "fp-index", tcFwRbI, tcFwI+"pref 1 protocol all handle 1 basic police index 1",
		tcAwPre("tc actions add action police rate 1mbit burst 10k index 1"))

	// Batches: two adds; a flush then an add; W189's line buffer; and the
	// exits that end a -force batch (W185, W201).
	batch := func(kind brKind, fix, name string, r readback, opts string, lines ...string) {
		cmds = append(cmds, bb(kind, fix, name, opts, false, batchFile(lines...), base))
		rb[cmds[len(cmds)-1].Name] = []readback{r}
	}
	batch(brPos, "batch", "two", tcAwRb("gact"), "",
		"actions add action gact drop index 1",
		"actions add action police rate 1mbit burst 10k index 1")
	batch(brPos, "batch", "flush-add", tcAwRb("gact"), "",
		"actions flush action gact",
		"actions add action gact pass index 1")
	batch(brCorner, "w189-batch", "leftover", tcAwRb("simple"), "",
		"actions add action simple sdata "+strings.Repeat("L", 20)+" index 1 cookie "+strings.Repeat("ab", 16),
		"actions add action simple sdata hi index 2")

	// The refusals. tc parses before any request, so most stop with no
	// message sent: exit(-1) or a return of -1.
	// ack255 and ack1 are refusals after every request was answered: an
	// add (W176), mirred's GETLINK for its device (W161), or tc -batch's
	// opening link dump (W185, W201).
	ack255 := expect{RC: intp(255), RefusedBy: refAckThenFail}
	ack1 := expect{RC: intp(1), RefusedBy: refAckThenFail}
	// kNodev: mirred's GETLINK by name is refused, then tc gives up.
	kNodev := expect{RC: intp(255), Errno: "ENODEV", RefusedBy: refKernel}
	k := func(errno string) expect { return expect{RC: intp(255), Errno: errno, RefusedBy: refKernel} }
	aB := func(fix, words string, exp expect, why string) badValue {
		return brBad(fix, "actions add action "+words, base, exp, why)
	}
	bad := []badValue{
		// police.
		aB("w156", "police rate 1mbit index 1", tcTool, "rate with no burst: 'burst' requires 'rate'. (W156)"),
		aB("w156-pps", "police pkts_rate 10 index 1", tcTool, "'pkts_burst' requires 'pkts_rate'. (W156)"),
		aB("pol-dup", "police rate 1mbit rate 2mbit burst 10k index 1", tcTool, "duplicate rate"),
		aB("w188", "police rate 1mbit burst 10k avrate 1mbit index 1", tcTool,
			"rate with avrate: -1 with no message of its own, bad action parsing (W188)"),
		aB("pol-avrate", "police avrate 1mbit index 1", k("EINVAL"),
			"avrate needs an estimator, which tc actions add never sends: EINVAL with no extack (K)"),
		aB("w169", "police rate 1mbit burst 10k conform-exceed goto/pass index 1", k("EINVAL"),
			"conform goto with no chain is goto chain 0: can't goto NULL proto/chain (W169)"),
		aB("w164", "police rate 1mbit burst 10k mtu 255 index 1", k("ENOMEM"),
			"mtu 255 gives cell_log 0; the kernel's rtab refusal is ENOMEM (W164)"),
		aB("w164-cell", "police rate 1mbit burst 10k/1 mtu 2k index 1", k("ENOMEM"), "burst 10k/1: cell_log 0 (W164)"),
		aB("w184", "police rate 1mbit burst 10x index 1", tcTool, "argument \"10x\" is wrong: buffer (W184)"),
		aB("w184-cell", "police rate 1mbit burst 10k/x index 1", tcTool, "the / is cut to NUL: \"10k\" (W184)"),
		aB("w169-bad", "police rate 1mbit burst 10k conform-exceed foo/pass index 1", tcTool,
			"a bad conform side: -1 with no message (W169)"),
		aB("w169-goto", "police rate 1mbit burst 10k conform-exceed pass/goto index 1", k("EINVAL"),
			"exceed goto with no chain is goto chain 0 (W169)"),
		aB("pol-rate-bad", "police rate zz burst 10k index 1", tcTool, "an unparsable rate"),
		aB("pol-mtu-bad", "police rate 1mbit burst 10k mtu zz index 1", tcTool, "an unparsable mtu"),
		aB("pol-ll", "police rate 1mbit burst 10k linklayer foo index 1", tcTool, "an unknown linklayer"),
		aB("pol-tail", "police rate 1mbit burst", tcTool, "burst with no value: NEXT_ARG, rc 255"),
		aB("pol-help", "police help", tcTool, "police's usage, rc 255"),
		aB("pol-maxburst", "police rate 1mbit buffer 10k maxburst 2k index 1", tcTool, "maxburst is burst's third name: duplicate \"buffer/burst\""),
		aB("pol-pps-rate", "police rate 1mbit burst 10k pkts_rate 1000 pkts_burst 100 index 1", tcTool, "rate and pkts_rate are not allowed in one action"),
		aB("w169-jump", "police rate 1mbit burst 10k conform-exceed jump 1/pass index 1", tcTool, "the slash form takes no jump: Invalid \"jump count\" (1/pass) (W169)"),
		// mirred.
		aB("w162", "mirred egress redirect dev nosuch index 1", kNodev,
			"Cannot find device, bad action parsing, parse_action: bad value, Illegal \"action\" (W162)"),
		aB("w160", "mirred egress redirect blockid 0 index 1", tcTool, "invalid block IDbad action parsing (W160)"),
		aB("mir-nodev", "mirred egress redirect index 1", tcTool, "neither dev nor blockid"),
		aB("mir-dir", "mirred redirect dev d1 index 1", tcTool, "no direction"),
		aB("mir-act", "mirred egress dev d1 index 1", tcTool, "no mirror or redirect"),
		aB("mir-tail", "mirred egress redirect dev", tcTool, "dev with no value: NEXT_ARG"),
		aB("mir-help", "mirred help", tcTool, "mirred's usage"),
		aB("w161", "mirred egress redirect dev d1 blockid 5", ack255, "blockid after dev is the next kind: Bad action type blockid (W161)"),
		// skbedit.
		aB("skb-ptype", "skbedit ptype nosuch index 1", tcTool, "an unknown ptype"),
		aB("skb-none", "skbedit index 5", k("EINVAL"), "no flags: the kernel refuses a create (K)"),
		aB("skb-qm", "skbedit queue_mapping zz index 1", tcTool, "an unparsable queue_mapping"),
		aB("skb-mark", "skbedit mark zz index 1", tcTool, "an unparsable mark"),
		aB("skb-help", "skbedit help", tcTool, "skbedit's usage"),
		// vlan.
		aB("w171-4095", "vlan push id 4095 index 1", k("ERANGE"), "id 4095: ERANGE with no extack (W171)"),
		aB("vl-noid", "vlan push index 1", tcTool, "push with no id"),
		aB("vl-prio", "vlan push id 5 priority 8 index 1", tcTool, "priority past 7"),
		aB("vl-proto", "vlan push id 5 protocol foo index 1", tcTool, "an unknown protocol"),
		aB("w172-bad", "vlan push_eth dst_mac zz:00:00:00:00:01 src_mac 02:00:00:00:00:02 index 1", tcTool,
			"a bad MAC: the invarg is cut at the first colon (W172)"),
		aB("vl-none", "vlan index 1", k("EINVAL"), "no vlan action"),
		aB("vl-help", "vlan help", tcTool, "vlan's usage"),
		// csum.
		aB("w173-foo", "csum foo index 1", tcTool, "empty <UPDATE> list (W173)"),
		aB("cs-help", "csum help", tcTool, "csum's usage"),
		aB("cs-and", "csum and index 1", tcTool, "and alone: Illegal csum construct, empty <UPDATE> list"),
		// nat.
		aB("w192", "nat ingress 10.0.0.0/33 1.1.1.1 index 1", tcTool, "Illegal nat construct (ingress) (W192)"),
		aB("nat-dir", "nat sideways 10.0.0.0/8 1.1.1.1 index 1", tcTool, "neither ingress nor egress"),
		aB("nat-new", "nat egress 10.0.0.0/8 zz index 1", tcTool, "a bad new address"),
		aB("w191-nat", "nat", tcTool, "a bare nat: NEXT_ARG, Command line is not complete (W191)"),
		// simple.
		aB("w191-sim", "simple", tcTool, "a bare simple: NEXT_ARG (W191)"),
		aB("w213", "simple index 5", k("EINVAL"), "no sdata: the kernel refuses a create (W213)"),
		aB("sim-tail", "simple sdata", tcTool, "sdata with no value: NEXT_ARG"),
		aB("sim-32", "simple sdata "+tcAwSdata(32)+" index 1", tcTool, "simple: Illegal string len 32"),
		aB("sim-33", "simple sdata "+tcAwSdata(33)+" index 1", tcTool, "simple: Illegal string len 33"),
		// connmark and ctinfo.
		aB("cm-zone", "connmark zone zz index 1", tcTool, "an unparsable zone"),
		aB("w215", "connmark goto chain x index 1", tcTool, "Illegal \"chain index\" (W215)"),
		aB("cti-mask", "ctinfo dscp 0xf0f00000 index 1", tcTool, "a dscp mask that isn't contiguous"),
		aB("w208", "ctinfo dscp 0xfc000000 0x1junk index 1", tcTool, "a junk statemask is the next kind: Bad action type 0x1junk (W208)"),
		// sample.
		aB("w211", "sample", tcTool, "argument \"sample count\" is required (W211)"),
		aB("w212", "sample rate 5 index 3", k("EINVAL"), "index skips the rate and group checks (W212)"),
		aB("smp-group", "sample rate 5 index", tcTool, "index with no value"),
		aB("smp-rate0", "sample rate 0 group 1 index 1", k("EINVAL"), "rate 0"),
		// skbmod.
		aB("w191-smod", "skbmod set", tcTool, "set with no value: NEXT_ARG (W191)"),
		aB("w198", "skbmod set etype 0 index 1", k("EINVAL"), "etype 0: the flag with no ETYPE attribute (W198)"),
		aB("smod-mac", "skbmod set dmac zz index 1", tcTool, "an unparsable MAC"),
		aB("smod-none", "skbmod index 1", k("EINVAL"), "no skbmod action"),
		// mpls.
		aB("mp-nolabel", "mpls push index 1", tcTool, "push with no label"),
		aB("w205", "mpls pipe", tcTool, "no action word (W205)"),
		aB("w205-ind", "mpls ind 5", tcTool, "ind is strcmp'd: no action word (W205)"),
		aB("w206-t", "mpls push label 5 t 64 index 1", tcTool, "t is tc: tc field is 3 bits max (W206)"),
		aB("w204", "mpls pop protocol 0 index 1", tcTool, "protocol 0 is unset: argument \"protocol\" is required (W204)"),
		aB("w207-3", "mpls push label 3 index 1", k("EINVAL"), "label 3: act_mpls: MPLS label out of range (W207)"),
		aB("w203", "mpls mac_push index 1", k("EINVAL"), "mac_push with no label: act_mpls: Label is required for MPLS push (W203)"),
		aB("mp-label", "mpls push label 1048576 index 1", tcTool, "a label past 20 bits"),
		aB("mp-tc", "mpls push label 5 tc 8 index 1", tcTool, "tc past 3 bits"),
		aB("mp-ttl", "mpls push label 5 ttl 0 index 1", tcTool, "ttl 0"),
		aB("mp-pop", "mpls pop index 1", tcTool, "pop with no protocol"),
		aB("mp-help", "mpls help", tcTool, "mpls's usage"),
		// The frame.
		aB("w183", "gact pass index 1 skip_sw skip_hw", k("EINVAL"), "skip_sw with skip_hw: EINVAL with no extack (W183)"),
		aB("fr-skipsw", "gact pass index 1 skip_sw", k("EINVAL"), "skip_sw with no device to offload to: EINVAL with no extack (K)"),
		aB("fr-cookie", "gact pass index 1 cookie zz", tcTool, "a cookie that isn't hex"),
		aB("fr-cookie-long", "gact pass index 1 cookie "+strings.Repeat("ab", 33), tcTool, "a cookie past 32 bytes"),
		aB("fr-hw", "gact pass index 1 hw_stats foo", tcTool, "an unknown hw_stats"),
		aB("fr-hw-any", "gact pass index 1 hw_stats any", tcTool, "any is no hw_stats word"),
		brBad("w113", "actions add"+tcAwRange("gact pass", 1, 33), base, k("EINVAL"), "33 actions: tc sends all 33 (W113)"),
		// m_action.c.
		brBad("w176", "actions add action drop flowid 1:1", base, ack255,
			"the add is committed, then Command \"flowid\" is unknown (W176)"),
		brBad("w178", "actions delete action gact index 0", tcAwPre("tc actions add action gact pass index 1"), k("EINVAL"),
			"index 0 sends no INDEX: Invalid TC action index value, then Command \"action\" is unknown (W178, W187)"),
		brBad("w187", "actions delete action gact index 7", base, k("ENOENT"),
			"no such index: the failed delete returns 1, so do_action reads action as a command (W187)"),
		brBad("del-noidx", "actions delete action gact", base, tcTool, "delete with no index"),
		brBad("add-dup", "actions add action gact pass index 1", tcAwPre("tc actions add action gact pass index 1"), k("EEXIST"),
			"add of an index that exists: EXCL"),
		brBad("act-help", "actions add help", base, tcTool, "add help: Illegal \"action\" (W186)"),
		brBad("act-unknown", "actions bogus", base, tcTool, "Command \"bogus\" is unknown"),
		brBad("flush-none", "actions flush", base, tcTool, "flush with no kind: the usage"),
		// The batches whose exit ends a -force run.
		bbBad("w185", "usage-exit", "-force", false, batchFile(
			"actions add action police rate 1mbit burst 10x index 1",
			"actions add action gact pass index 2"), base, ack255,
			"police's invarg exits, so line 2 never runs (W185)"),
		bbBad("w201", "mpls-exit", "-force", false, batchFile(
			"actions add action mpls push index 1",
			"actions add action gact pass index 2"), base, ack255,
			"mpls's missarg exits (W201)"),
		bbBad("w185-ret", "return", "-force", false, batchFile(
			"actions add action nat sideways 10.0.0.0/8 1.1.1.1 index 1",
			"actions add action gact pass index 2"), base, ack1,
			"nat returns -1, so -force carries on to line 2"),
	}
	sp := &space{
		Name: "tcactwrite",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  slices.Clone(bad),
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		r := tcBuildMods(tcActWriteModules, vals)
		last := vals[len(vals)-1]
		r.Readback = rb[last.Name]
		if last.Facts["fix"] == "w162-junk" {
			// The GETLINK by name is refused, then the if%u fallback
			// sends the action: rc 0 over the kernel's ENODEV (W75).
			r.Expect = expect{RC: intp(0), Errno: "ENODEV", RefusedBy: refKernelIgnored}
		}
		return r
	}
	return sp
}
