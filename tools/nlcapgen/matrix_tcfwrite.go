package main

import (
	"slices"
	"strings"
)

// The filter write space (gotc 20C): `tc filter add|change|replace|del`
// and `tc chain add|del` for u32, fw, route, flow and matchall, with the
// filter-side action frame and gact, in one corpus directory, ws/tcfwrite.
//
// tc's side is tc/tc_filter.c's tc_filter_modify (which chain add and del
// go through too), each kind's parse_fopt in tc/f_<kind>.c, m_action.c's
// parse_action and m_gact.c's parse_gact, at v7.2.0. The kernel's side is
// net/sched/cls_api.c (tc_new_tfilter, tc_del_tfilter, tc_ctl_chain),
// act_api.c, each classifier's change and act_gact.c's init.
//
// Each write is the captured command, its setup in Pre, and a readback
// (`tc -d filter show`, or `tc chain show`) records what the kernel kept.
// The rows pin the plan's leads
// (docs/netlink/upstream/iproute2-tc-filter-write.md, W64-W121): an empty
// kind (W64), dev cut to 15 bytes (W65), no dev at all (W66), block over
// parent (W67), the nonzero duplicate checks (W68), the unreachable
// Garbage arm (W69), the device looked up before parse_fopt (W70), the
// kind cut to 15 bytes (W71), the estimator's swapped invarg (W72), chain
// usage (W73), get_tc_classid with no range check (W74), the if%u fallback
// (W75); u32's narrowed handle (W76), ht "" (W77), u16 at an odd offset
// (W78), ip flags needing two words (W79), ip6 icmp_code's offmask (W80),
// mark's uninitialised success (W81), mark's NEXT_ARG and message (W82,
// W83), mask bases (W84), ether's %hhx (W85), offset and hashkey narrowed
// (W86-W89), sample's divisor NEXT_ARG (W90), the ht check testing the
// handle string (W91), order (W92), indev (W93), explain (W94), repeated
// attributes (W95); fw's dropped mask (W96), route's order (W98) and
// explain (W99), matchall's explain (W100) and skip_sw (W101), skip_sw
// after an action (W102); flow's addend test (W103-W105), its messages
// (W106, W107), MODE on change (W108) and identity MASK (W109); gact's
// uninitialised probability (W110), parse_action's NULL %s (W111), the
// sticky cookie (W112), 33 actions (W113), the gact fallback (W114), jump
// counts (W115), the new_cmd prefixes (W116), word order (W117, W118),
// cookie and help messages (W119), the probability message (W120),
// usage's exit(-1) in a -force batch (W121) and the realm cache answering
// a cached name with the last number parsed (W122). F5 (strtol handles) and F6
// (get_u32_handle's trailing text) are pinned on the write path too.
//
// gotc refuses by name what waits for a later increment: police, every
// action but gact, the basic, cgroup, flower and bpf kinds and flow's
// match. Those rows ("out-" fixtures) record tc's own answer.
//
// The workbench kernel has no CONFIG_GACT_PROB, so a gact random is
// refused with EOPNOTSUPP after tc has built it; the request is still
// tc's. Writes are plain only. Determinism: explicit prefs and handles,
// fixed MACs, no packets.

// tcFwriteModules are the qdisc, classifier and action modules the rows
// use; the out- rows need act_mirred, act_police, cls_basic, cls_bpf,
// cls_cgroup, cls_flower and em_cmp.
var tcFwriteModules = []string{
	"sch_htb", "sch_ingress",
	"cls_basic", "cls_bpf", "cls_cgroup", "cls_flow", "cls_flower", "cls_fw", "cls_matchall", "cls_route", "cls_u32",
	"act_gact", "act_mirred", "act_police", "em_cmp",
}

// tcFwriteBase is every row's state: d0 with clsact, d1 with an htb root
// and two classes, and d1's ingress in shared block 10.
var tcFwriteBase = []string{
	tcDummies("d0", "d1"),
	"tc qdisc add dev d0 clsact",
	"tc qdisc add dev d1 root handle 1: htb",
	"tc class add dev d1 parent 1: classid 1:1 htb rate 1mbit",
	"tc class add dev d1 parent 1: classid 1:2 htb rate 1mbit",
	"tc qdisc add dev d1 ingress_block 10 clsact",
}

// tcFwritePre is the base plus setup lines.
func tcFwritePre(lines ...string) []string {
	return append(clonePre(tcFwriteBase), lines...)
}

// The command heads: d0's clsact ingress and egress, d1's htb.
const (
	tcFwI = "filter add dev d0 ingress "
	tcFwE = "filter add dev d0 egress "
	tcFwP = "filter add dev d1 parent 1: "
	// tcFwM is a matchall on d0's egress, for the action rows.
	tcFwM = tcFwE + "pref 1 protocol all handle 1 matchall "
	// tcFwT2 is u32 hash table 2: with 16 buckets on d0's ingress.
	tcFwT2 = "tc " + tcFwI + "pref 9 protocol ip handle 2: u32 divisor 16"
)

// The readbacks.
var (
	tcFwRbI     = readback{Name: "dump", Cmd: "tc -d filter show dev d0 ingress"}
	tcFwRbE     = readback{Name: "dump", Cmd: "tc -d filter show dev d0 egress"}
	tcFwRbP     = readback{Name: "dump", Cmd: "tc -d filter show dev d1 parent 1:"}
	tcFwRbBlock = readback{Name: "dump", Cmd: "tc -d filter show block 10"}
	tcFwRbChain = readback{Name: "dump", Cmd: "tc chain show dev d0 ingress"}
	tcFwRbC7    = readback{Name: "dump", Cmd: "tc -d filter show dev d0 ingress chain 7"}
	tcFwRbLo    = readback{Name: "dump", Cmd: "tc -d filter show dev lo egress"}
)

// tcFwGactCtl are gact's control words, each one row.
var tcFwGactCtl = []string{
	"drop", "pass", "ok", "continue", "reclassify", "pipe", "shot", "trap",
	"goto chain 5", "jump 1", "gact drop", "gact index 7",
}

// tcfwriteSpace: the filter and chain writes of u32, fw, route, flow and
// matchall.
func tcfwriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, fix string, r readback, words string, pre []string) {
		val := bc(kind, fix, words, pre)
		cmds = append(cmds, val)
		rb[val.Name] = []readback{r}
	}
	base := tcFwriteBase
	t2 := tcFwritePre(tcFwT2)

	// u32.
	add(brPos, "u32-0", tcFwRbI, tcFwI+"pref 1 protocol ip u32 match ip src 10.0.0.0/8 action pass", base)
	add(brPos, "u32-1", tcFwRbI, tcFwI+"pref 2 protocol ip handle 800::5 u32 match ip dst 192.168.1.1/32"+
		" match ip tos 0x10 0xff match ip protocol 6 0xff match ip sport 80 0xffff match ip dport 443 0xffff classid 1:1", base)
	add(brPos, "u32-2", tcFwRbI, tcFwI+"pref 3 protocol ip u32 match ip ihl 5 0xf match ip nofrag action drop", base)
	add(brPos, "u32-3", tcFwRbI, tcFwI+"pref 3 protocol ip u32 match ip df match ip mf match ip icmp_type 8 0xff"+
		" match ip icmp_code 0 0xff action drop", base)
	add(brPos, "u32-4", tcFwRbI, tcFwI+"pref 3 protocol ip u32 match ip firstfrag classid 1:2", base)
	add(brPos, "u32-5", tcFwRbI, tcFwI+"pref 4 protocol ipv6 u32 match ip6 src 2001:db8::/32 match ip6 dst 2001:db8:1::1/128"+
		" match ip6 priority 0x10 0xff match ip6 protocol 6 0xff match ip6 flowlabel 0x12345 0xfffff"+
		" match ip6 sport 80 0xffff match ip6 dport 443 0xffff action pass", base)
	add(brPos, "u32-6", tcFwRbI, tcFwI+"pref 5 protocol ip u32 match tcp src 80 0xffff match tcp dst 443 0xffff action pass", base)
	add(brPos, "u32-7", tcFwRbI, tcFwI+"pref 5 protocol ip u32 match udp src 53 0xffff match udp dst 5353 0xffff classid 1:2", base)
	add(brPos, "u32-8", tcFwRbI, tcFwI+"pref 5 protocol ip u32 match icmp type 8 0xff match icmp code 0 0xff action drop", base)
	add(brPos, "u32-9", tcFwRbI, tcFwI+"pref 6 protocol ip u32 match u32 0x0a000001 0xffffffff at 16"+
		" match u16 0x0800 0xffff at -2 match u8 6 0xff at 9 match u8 0x10 0xff at nexthdr+13 action pass", base)
	add(brPos, "u32-a", tcFwRbI, tcFwI+"pref 7 protocol all u32 match ether src aa:bb:cc:dd:ee:ff"+
		" match ether dst 02:00:00:00:02:00 action pass", base)
	add(brCorner, "u32-mark", tcFwRbI, tcFwI+"pref 8 protocol ip u32 match mark 0x10 0xff match ip src 10.0.0.0/8 action pass", base)
	add(brPos, "u32-ht", tcFwRbI, strings.TrimPrefix(tcFwT2, "tc "), base)
	add(brPos, "u32-hash", tcFwRbI, tcFwI+"pref 9 protocol ip u32 ht 800:: match ip src 10.0.0.0/8"+
		" hashkey mask 0x000000ff at 12 link 2:", t2)
	add(brPos, "u32-sample", tcFwRbI, tcFwI+"pref 9 protocol ip u32 ht 2: sample ip src 10.0.0.1/32 divisor 16"+
		" match ip src 10.0.0.1/32 classid 1:1", t2)
	add(brPos, "u32-offset", tcFwRbI, tcFwI+"pref 9 protocol ip u32 ht 800:: match ip protocol 6 0xff"+
		" offset at 0 mask 0x0f00 shift 6 plus 0 eat link 2:", t2)
	add(brPos, "u32-order", tcFwRbI, tcFwI+"pref 10 protocol ip u32 order 10 indev d1 skip_hw match ip src 10.0.0.0/8 classid 1:1", base)
	add(brPos, "u32-flowid", tcFwRbI, tcFwI+"pref 11 protocol ip handle 800::7 u32 match ip src 10.0.0.0/8 flowid 1:1", base)
	u32Pre := tcFwritePre("tc " + tcFwI + "pref 1 protocol ip handle 800::1 u32 match ip src 10.0.0.0/8 classid 1:1")
	for _, verb := range []string{"change", "replace"} {
		add(brPos, "u32-"+verb, tcFwRbI, "filter "+verb+" dev d0 ingress pref 1 protocol ip handle 800::1 u32"+
			" match ip src 10.0.0.0/8 classid 1:2", u32Pre)
	}
	for _, verb := range []string{"del", "delete"} {
		add(brPos, "u32-"+verb, tcFwRbI, "filter "+verb+" dev d0 ingress pref 1 protocol ip handle 800::1 u32", u32Pre)
	}

	// fw.
	add(brPos, "fw-0", tcFwRbP, tcFwP+"pref 10 protocol ip handle 5 fw classid 1:1", base)
	add(brPos, "fw-1", tcFwRbP, tcFwP+"pref 11 protocol ip handle 6/0xff fw action pass", base)
	add(brPos, "fw-2", tcFwRbP, tcFwP+"pref 12 protocol ip handle 7 fw indev d0 classid 1:2", base)
	add(brPos, "fw-3", tcFwRbP, tcFwP+"pref 13 protocol ip handle 8 fw flowid 1:1 action drop", base)
	add(brPos, "fw-est", tcFwRbP, tcFwP+"estimator 1s 8s pref 14 protocol ip handle 9 fw classid 1:1", base)
	fwPre := tcFwritePre("tc " + tcFwP + "pref 10 protocol ip handle 5 fw classid 1:1")
	for _, verb := range []string{"change", "replace"} {
		add(brPos, "fw-"+verb, tcFwRbP, "filter "+verb+" dev d1 parent 1: pref 10 protocol ip handle 5 fw classid 1:2", fwPre)
	}
	add(brPos, "fw-del", tcFwRbP, "filter del dev d1 parent 1: pref 10 protocol ip handle 5 fw", fwPre)

	// route.
	add(brPos, "route-0", tcFwRbP, tcFwP+"pref 20 protocol ip route from 1 to 2 classid 1:1", base)
	add(brPos, "route-1", tcFwRbP, tcFwP+"pref 21 protocol ip route fromif d0 to 3 classid 1:1", base)
	add(brPos, "route-2", tcFwRbP, tcFwP+"pref 22 protocol ip route to 4 order 5 action pass", base)
	add(brPos, "route-3", tcFwRbP, tcFwP+"pref 23 protocol ip route to 5 classid 1:2 action drop", base)
	add(brPos, "route-4", tcFwRbP, tcFwP+"pref 24 protocol ip route from cosmos classid 1:1", base)
	routePre := tcFwritePre("tc " + tcFwP + "pref 20 protocol ip route from 1 to 2 classid 1:1")
	for _, verb := range []string{"change", "replace"} {
		add(brPos, "route-"+verb, tcFwRbP, "filter "+verb+" dev d1 parent 1: pref 20 protocol ip route from 1 to 2 classid 1:2", routePre)
	}
	add(brPos, "route-del", tcFwRbP, "filter del dev d1 parent 1: pref 20 protocol ip route from 1 to 2", routePre)

	// flow.
	add(brPos, "flow-0", tcFwRbP, tcFwP+"pref 30 protocol ip handle 1 flow hash keys src,dst,proto,proto-src,proto-dst"+
		" divisor 1024 perturb 10 baseclass 1:1", base)
	add(brPos, "flow-1", tcFwRbP, tcFwP+"pref 31 protocol ip handle 2 flow map key priority and 0xff or 0x10 xor 0x1"+
		" rshift 2 addend 3 divisor 16 baseclass 1:1", base)
	add(brPos, "flow-2", tcFwRbP, tcFwP+"pref 32 protocol ip handle 3 flow hash keys nfct-src,nfct-dst,nfct-proto-src,"+
		"nfct-proto-dst,rt-classid,sk-uid,sk-gid,vlan-tag,rxhash,iif,mark,priority,nfct divisor 64", base)
	add(brPos, "flow-3", tcFwRbP, tcFwP+"pref 33 protocol ip handle 4 flow hash keys dst divisor 8 action drop", base)
	add(brPos, "flow-4", tcFwRbP, tcFwP+"pref 34 protocol ip handle 5 flow map key src addend 10.0.0.1 divisor 16", base)
	add(brPos, "flow-5", tcFwRbP, tcFwP+"pref 35 protocol ip handle 6 flow map key dst addend -10.0.0.1 divisor 16", base)
	flowPre := tcFwritePre("tc " + tcFwP + "pref 30 protocol ip handle 1 flow hash keys src,dst divisor 1024 perturb 10 baseclass 1:1")
	for _, verb := range []string{"change", "replace"} {
		add(brPos, "flow-"+verb, tcFwRbP, "filter "+verb+" dev d1 parent 1: pref 30 protocol ip handle 1 flow"+
			" hash keys src divisor 512 baseclass 1:1", flowPre)
	}
	add(brPos, "flow-del", tcFwRbP, "filter del dev d1 parent 1: pref 30 protocol ip handle 1 flow", flowPre)

	// matchall: the kernel has no change for it (EEXIST, refused below).
	add(brPos, "m-0", tcFwRbE, tcFwE+"pref 1 protocol all handle 1 matchall action drop", base)
	add(brPos, "m-1", tcFwRbE, tcFwE+"pref 2 protocol all handle 2 matchall classid 1:1 skip_hw action pass", base)
	add(brPos, "m-proto", tcFwRbE, tcFwE+"pref 3 handle 3 matchall action pass", base)
	mPre := tcFwritePre("tc " + tcFwM + "action drop")
	add(brPos, "m-del", tcFwRbE, "filter del dev d0 egress pref 1 protocol all handle 1 matchall", mPre)
	add(brPos, "m-delall", tcFwRbE, "filter del dev d0 egress", mPre)
	add(brPos, "m-delpref", tcFwRbE, "filter delete dev d0 egress pref 1", mPre)

	// gact: each control word, index, cookie, hw_stats, no_percpu, two
	// actions.
	for i, c := range tcFwGactCtl {
		add(brPos, "gact-"+tcAwriteIdx(i), tcFwRbE, tcFwM+"action "+c, base)
	}
	add(brPos, "gact-index", tcFwRbE, tcFwM+"action drop index 5", base)
	add(brPos, "gact-cookie", tcFwRbE, tcFwM+"action pass cookie aabbccdd", base)
	for _, h := range []string{"immediate", "delayed", "disabled"} {
		add(brPos, "gact-hw-"+h, tcFwRbE, tcFwM+"action pass hw_stats "+h, base)
	}
	add(brPos, "gact-npc", tcFwRbE, tcFwM+"action pass no_percpu", base)
	add(brPos, "gact-two", tcFwRbE, tcFwM+"action pass action drop", base)

	// chain, block, chain index, a root-less parent.
	add(brPos, "chain-add", tcFwRbChain, "chain add dev d0 ingress chain 5", base)
	add(brPos, "chain-del", tcFwRbChain, "chain del dev d0 ingress chain 9", tcFwritePre("tc chain add dev d0 ingress chain 9"))
	add(brPos, "block", tcFwRbBlock, "filter add block 10 pref 1 protocol all handle 1 matchall action pass", base)
	add(brPos, "chain-f", tcFwRbC7, tcFwI+"chain 7 pref 1 protocol all handle 1 matchall action pass", base)

	// The plan's leads that tc sends.
	alt := tcFwritePre("ip link property add dev d0 altname abcdefghijklmnopq")
	add(brCorner, "w65", tcFwRbE, tcFwE+"pref 1 protocol all handle 1 matchall action pass", alt)
	add(brCorner, "w67", tcFwRbBlock, "filter add block 10 parent 1: pref 2 protocol all handle 2 matchall action pass", base)
	add(brCorner, "w68", tcFwRbE, tcFwE+"pref 0 pref 5 protocol all handle 5 matchall action pass", base)
	add(brCorner, "w68-none", tcFwRbI, "filter add dev d0 parent none ingress pref 5 protocol all handle 5 matchall action pass", base)
	add(brBoundary, "w74", tcFwRbP, tcFwP+"pref 14 protocol ip handle 9 fw classid 100000001", base)
	add(brBoundary, "w74-neg", tcFwRbP, tcFwP+"pref 14 protocol ip handle 9 fw classid -1", base)
	add(brCorner, "w75", tcFwRbLo, "filter add dev if1junk egress pref 9 protocol all handle 9 matchall action pass",
		tcFwritePre("tc qdisc add dev lo clsact"))
	add(brBoundary, "w76", tcFwRbI, tcFwI+"pref 1 protocol ip handle 100000800::5 u32 match ip src 10.0.0.0/8 action pass", base)
	add(brCorner, "w78", tcFwRbI, tcFwI+"pref 1 protocol ip u32 match u16 0x1234 0xffff at 1 action pass", base)
	add(brCorner, "w79", tcFwRbI, tcFwI+"pref 1 protocol ip u32 match ip nofrag action pass", base)
	add(brCorner, "w80", tcFwRbI, tcFwI+"pref 1 protocol ipv6 u32 match ip6 icmp_type 128 0xff match ip6 icmp_code 0 0xff action pass", base)
	add(brCorner, "w84", tcFwRbI, tcFwI+"pref 1 protocol ip u32 match u32 1 255 at 0 action pass", base)
	add(brCorner, "w85", tcFwRbI, tcFwI+"pref 1 protocol all u32 match ether src aa:bb:cc:dd:ee:ffzz action pass", base)
	add(brCorner, "w85-wrap", tcFwRbI, tcFwI+"pref 1 protocol all u32 match ether dst 1ff:2:3:4:5:6 action pass", base)
	add(brBoundary, "w86", tcFwRbI, tcFwI+"pref 1 protocol ip u32 match ip protocol 6 0xff offset plus 70000 action pass", base)
	add(brBoundary, "w87", tcFwRbI, tcFwI+"pref 1 protocol ip u32 match ip protocol 6 0xff offset at 65538 mask 0x0f00 shift 6 action pass", base)
	add(brBoundary, "w88", tcFwRbI, tcFwI+"pref 1 protocol ip u32 match ip protocol 6 0xff offset at 0 mask 0x0f00 shift 258 action pass", base)
	add(brBoundary, "w89", tcFwRbI, tcFwI+"pref 1 protocol ip u32 ht 800:: match ip src 10.0.0.0/8 hashkey mask 0x000000ff at 65536 link 2:", t2)
	add(brCorner, "w91", tcFwRbI, tcFwI+"pref 9 protocol ip u32 ht 2:3:4 match ip src 10.0.0.1/32 classid 1:1", t2)
	add(brCorner, "w92", tcFwRbI, tcFwI+"pref 1 protocol ip handle 800:: u32 order 0x1005 match ip src 10.0.0.0/8 action pass", base)
	add(brCorner, "w95", tcFwRbP, tcFwP+"pref 10 protocol ip handle 5 fw classid 1:1 classid 1:2", base)
	add(brBoundary, "w98", tcFwRbP, tcFwP+"pref 22 protocol ip route to 4 order 200 classid 1:1", base)
	add(brCorner, "w122", tcFwRbP, tcFwP+"pref 25 protocol ip route from cosmos to 3 from cosmos classid 1:1", base)
	add(brCorner, "w103", tcFwRbP, tcFwP+"pref 34 protocol ip handle 5 flow map key proto-src addend 10.0.0.1 divisor 16", base)
	flowHash := tcFwritePre("tc " + tcFwP + "pref 30 protocol ip handle 1 flow hash keys src,dst divisor 1024 perturb 10")
	add(brCorner, "w108", tcFwRbP, "filter change dev d1 parent 1: pref 30 protocol ip handle 1 flow divisor 16", flowHash)
	flowMask := tcFwritePre("tc " + tcFwP + "pref 30 protocol ip handle 1 flow map key mark and 0xff divisor 16")
	add(brCorner, "w109", tcFwRbP, "filter change dev d1 parent 1: pref 30 protocol ip handle 1 flow map key mark"+
		" and 0xffffffff divisor 16", flowMask)
	add(brCorner, "w112", tcFwRbE, tcFwM+"action drop cookie aabb action pass", base)
	add(brCorner, "w115", tcFwRbE, tcFwM+"action jump 0", base)
	add(brCorner, "w115-512", tcFwRbE, tcFwM+"action jump 512", base)
	add(brCorner, "w117", tcFwRbE, tcFwM+"action drop classid 1:1", base)
	add(brCorner, "w119", tcFwRbE, tcFwM+`action pass cookie ""`, base)
	add(brCorner, "f5", tcFwRbE, tcFwE+"pref 4 protocol all handle 0x10zz matchall action pass", base)
	add(brCorner, "f6", tcFwRbI, tcFwI+"pref 1 protocol ip handle 800::5x u32 match ip src 10.0.0.0/8 action pass", base)
	add(brBoundary, "pref-max", tcFwRbE, tcFwE+"pref 0xffff protocol all handle 1 matchall action pass", base)

	// What gotc refuses by name until a later increment; tc's answer is
	// recorded.
	add(brPos, "out-police", tcFwRbP, tcFwP+"pref 40 protocol ip handle 5 fw police rate 1mbit burst 10k drop", base)
	add(brPos, "out-police-u32", tcFwRbI, tcFwI+"pref 12 protocol ip u32 match ip src 10.0.0.0/8 police rate 1mbit burst 10k drop", base)
	add(brPos, "out-mirred", tcFwRbE, tcFwM+"action mirred egress redirect dev d1", base)
	add(brPos, "out-basic", tcFwRbI, tcFwI+`pref 1 protocol all handle 1 basic match "cmp(u8 at 0 layer 1 eq 8)" action pass`, base)
	add(brPos, "out-cgroup", tcFwRbE, tcFwE+"pref 1 protocol all handle 1 cgroup action pass", base)
	add(brPos, "out-flower", tcFwRbI, tcFwI+"pref 1 protocol ip handle 1 flower dst_ip 10.0.0.1 action drop", base)
	add(brPos, "out-bpf", tcFwRbI, tcFwI+`pref 1 protocol all handle 1 bpf bytecode "1,6 0 0 0" action pass`, base)
	add(brPos, "out-flowmatch", tcFwRbP, tcFwP+`pref 36 protocol ip handle 7 flow hash keys dst divisor 8 match "cmp(u8 at 0 layer 1 eq 8)" action drop`, base)

	// Batches: two filters; and W121's usage exit ending a -force batch
	// before its second line.
	cmds = append(cmds, bb(brPos, "batch", "two", "", false, batchFile(
		tcFwE+"pref 1 protocol all handle 1 matchall action drop",
		tcFwP+"pref 10 protocol ip handle 5 fw classid 1:1"), base))
	rb[cmds[len(cmds)-1].Name] = []readback{tcFwRbE}

	exit255 := expect{RC: intp(255), RefusedBy: refIproute2}
	// tc looks the device up (or dumps the links) before parse_fopt, so
	// its own refusals come after an acknowledged request.
	ack1 := expect{RC: intp(1), RefusedBy: refAckThenFail}
	ack255 := expect{RC: intp(255), RefusedBy: refAckThenFail}
	kNodev := expect{RC: intp(1), Errno: "ENODEV", RefusedBy: refKernel}
	none0 := expect{RC: intp(0), RefusedBy: refNone}
	k := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	bad := []badValue{
		brBad("w64", tcFwI+`pref 1 protocol all ""`, base, k("EINVAL"),
			"an empty kind: no TCA_KIND is sent; Filter kind and protocol must be specified (W64)"),
		brBad("w65", "filter add dev abcdefghijklmnopq egress pref 1 protocol all handle 1 matchall action pass", alt, kNodev,
			"dev is cut to 15 bytes: Cannot find device \"abcdefghijklmno\", rc 1 (W65)"),
		brBad("w66", "filter add pref 1 protocol all matchall action pass", base, k("ENODEV"),
			"no dev and no block: ifindex 0 is sent (W66)"),
		brBad("w69", "filter add dev d0 ingress", base, k("EINVAL"),
			"no kind: the Garbage arm is never reached, the kernel refuses (W69)"),
		brBad("w70", "filter add dev nosuch ingress pref 1 u32 bogus", base, kNodev,
			"the device is looked up before parse_fopt: only the device is named, rc 1 (W70)"),
		brBad("w71", tcFwI+"pref 1 protocol all matchallmatchallxx", base, k("ENOENT"),
			"the kind is cut to 15 bytes and sent cut: TC classifier not found (W71)"),
		brBad("w72", tcFwP+"estimator zz 1s pref 1 protocol ip handle 5 fw classid 1:1", base, exit255,
			"invarg's arguments swapped: argument \"invalid estimator interval\" is wrong: estimator (W72)"),
		brBad("w73", "chain help", base, none0, "chain usage's stray bracket and missing words, rc 0 (W73)"),
		brBad("w74-root", "filter add dev d1 parent 1ffffffff pref 14 protocol ip handle 9 fw classid 1:1", base, k("ENOENT"),
			"parent 1ffffffff is root ffff:ffff: no class ffff (W74)"),
		brBad("w77", tcFwI+`pref 1 protocol ip u32 ht "" match ip src 10.0.0.0/8 action pass`, base, ack1,
			"ht \"\": memcmp reads 2 bytes of a 1-byte string; Illegal \"ht\", rc 1 (W77)"),
		brBad("w79", tcFwI+"pref 1 protocol ip u32 match ip nofrag", base, ack1,
			"a flag word needs two words left: Illegal \"match\", rc 1 (W79)"),
		brBad("w82", tcFwI+"pref 1 protocol ip u32 match mark 0x10 0xff", base, ack255,
			"mark's NEXT_ARG after the mask: rc 255 (W82)"),
		brBad("w83", tcFwI+"pref 1 protocol ip u32 match mark 5", base, ack255,
			"a missing mask: argument \"mark\" is required, rc 255 (W83)"),
		brBad("w88", tcFwI+"pref 1 protocol ip u32 match ip protocol 6 0xff offset at 0 mask 0x0f00 shift 300 action pass", base,
			k("EINVAL"), "shift 300 is sent as 44: offshift must be less than 16 (W88)"),
		brBad("w90", tcFwI+"pref 9 protocol ip u32 ht 2: sample ip src 10.0.0.1/32 divisor 16", t2, ack255,
			"sample's divisor NEXT_ARG as the last words: rc 255 (W90)"),
		brBad("w91", tcFwI+"pref 9 protocol ip handle 2:3:5 u32 ht 2:3:4 match ip src 10.0.0.1/32 classid 1:1", t2, ack1,
			"with a filter handle the ht check fires: \"ht\" must be a hash table, rc 1 (W91's contrast)"),
		brBad("w92", tcFwI+"pref 1 protocol ip u32 order 0x801000 match ip src 10.0.0.0/8 action pass", base, k("EINVAL"),
			"order is ORed into tcm_handle: table 8 (W92)"),
		brBad("w92-handle", tcFwI+"pref 1 protocol ip handle 800::5 u32 order 6 match ip src 10.0.0.0/8 action pass", base, ack1,
			"\"order\" contradicts \"handle\", rc 1 (W92's contrast)"),
		brBad("w93", tcFwI+"pref 1 protocol ip u32 indev abcdefghijklmnopqr match ip src 10.0.0.0/8 action pass", base, k("EINVAL"),
			"indev keeps 16 characters: Interface name too long (W93)"),
		brBad("w93-none", tcFwI+"pref 1 protocol ip u32 indev", base, ack1, "a missing indev: Illegal indev, rc 1 (W93)"),
		brBad("w94", tcFwI+"pref 1 protocol ip u32 help", base, ack1, "u32 explain, rc 1 (W94)"),
		brBad("w96", tcFwP+"pref 15 protocol ip handle 5/0xff fw", base, k("EINVAL"),
			"no options: the mask is dropped and the kernel refuses (W96)"),
		brBad("w99", tcFwP+"pref 22 protocol ip route help", base, ack1, "route explain, rc 1 (W99)"),
		brBad("w100", tcFwE+"pref 1 matchall help", base, ack1, "matchall explain copied from u32, rc 1 (W100)"),
		brBad("w101", tcFwE+"pref 1 protocol all handle 1 matchall skip_sw", base, ack255,
			"skip_sw as the last word steps with NEXT_ARG: rc 255 (W101)"),
		brBad("w102", tcFwM+"action drop skip_sw", base, k("EINVAL"),
			"skip_sw after an action is the action's flag: Mismatch between action and filter offload flags (W102)"),
		brBad("w102-hw", tcFwM+"action drop skip_hw", base, k("EINVAL"), "the same for skip_hw (W102)"),
		brBad("w103", tcFwP+"pref 34 protocol ip handle 5 flow map key nfct-src addend 10.0.0.1 divisor 16", base, ack1,
			"the addend test ORs enum indices: nfct-src refused, Illegal \"addend\" (W103)"),
		brBad("w104", tcFwP+"pref 34 protocol ip handle 5 flow map key src addend foo divisor 16", base, ack1,
			"get_addr exits with its own message, rc 1 (W104)"),
		brBad("w105", tcFwP+"pref 34 protocol ip handle 5 flow map addend 10.0.0.1 key src divisor 16", base, ack1,
			"addend before keys: Illegal \"addend\" (W105)"),
		brBad("w106", tcFwP+"pref 34 protocol ip handle 5 flow map key mark and zz divisor 16", base, ack1,
			"a bad and: Illegal \"mask\" (W106)"),
		brBad("w107", tcFwP+"pref 34 protocol ip handle 5 flow map key src,src divisor 16", base, ack1,
			"nkeys counts duplicates: Invalid mode \"map\" for multiple keys (W107)"),
		brBad("w110", tcFwM+"action drop random determ pass abc", base, ack1,
			"get_u16 fails and tc prints the uninitialised probability (W110; gotc refuses)"),
		brBad("w111", tcFwM+"action drop action", base, ack1,
			"bad action empty, then parse_action: bad value (0:(null)) (W111)"),
		brBad("w113", tcFwM+strings.TrimSpace(strings.Repeat("action pass ", 33)), base, k("EINVAL"),
			"no TCA_ACT_MAX_PRIO check: 33 actions are sent, Only 32 actions supported per filter (W113)"),
		brBad("w114", tcFwM+"action drop cookie aa index 5", base, k("ENOENT"),
			"an unknown kind keeps its name: KIND \"index\", Failed to load TC action module (W114)"),
		brBad("w114-foo", tcFwM+"action foo", base, ack255, "Bad action type foo and gact usage, rc 255 (W114)"),
		brBad("w115", tcFwM+"action pass random determ goto chain 5 10", base, k("ENOTSUP"),
			"gact random: the guest has no CONFIG_GACT_PROB (W115)"),
		brBad("w116", tcFwM+"action d", base, ack1, "d is the delete prefix, not drop: What is \"d\"? (W116)"),
		brBad("w117", tcFwM+"action drop act pass", base, ack255,
			"only classid and flowid end the action list: Bad action type act (W117)"),
		brBad("w118", tcFwM+"action drop index 5 random determ pass 10", base, ack255,
			"random after index starts a new action: Bad action type random (W118)"),
		brBad("w118-h", tcFwM+"action drop h", base, ack255, "h after the control word is gact help, rc 255 (W118)"),
		brBad("w119", tcFwM+"action help", base, ack1, "action help: Illegal \"action\", rc 1 (W119)"),
		brBad("w119-drop", tcFwM+"action drop help", base, ack255, "action drop help: gact usage, rc 255 (W119)"),
		brBad("w119-cookie", tcFwM+"action pass cookie zz", base, ack255,
			"cookie must be a hex string, with a blank line, rc 255 (W119)"),
		brBad("w120", tcFwM+"action drop random determ pass 10001", base, ack1,
			"Illegal probability val  0x2711: double space, hex (W120)"),
		brBad("gact-rand", tcFwM+"action pass random determ drop 10", base, k("ENOTSUP"),
			"gact random: the guest has no CONFIG_GACT_PROB"),
		brBad("gact-netrand", tcFwM+"action gact drop random netrand pass 50 index 9", base, k("ENOTSUP"),
			"gact random netrand: the guest has no CONFIG_GACT_PROB"),
		brBad("m-change", "filter change dev d0 egress pref 1 protocol all handle 1 matchall action pass", mPre, k("EEXIST"),
			"matchall has no change: File exists"),
		brBad("m-replace", "filter replace dev d0 egress pref 1 protocol all handle 1 matchall action pass", mPre, k("EEXIST"),
			"replace is CREATE without REPLACE, and matchall has no change: File exists"),
		brBad("m-skipsw", tcFwE+"pref 4 protocol all handle 4 matchall skip_sw action pass", base, k("ENOTSUP"),
			"skip_sw on a dummy, which cannot offload"),
		brBad("u32-pref", "filter replace dev d0 ingress pref 2 protocol ip handle 800::2 u32 match ip src 10.0.0.0/8 classid 1:2",
			u32Pre, k("EINVAL"), "a new pref has its own root table: Handle specified hash table address mismatch"),
		brBad("chain-tmpl", "chain add dev d0 ingress chain 6 protocol ip u32 match ip src 10.0.0.0/8", base, k("ENOTSUP"),
			"a u32 chain template: Chain templates are not supported with specified classifier"),
		brBad("root", "filter add dev d1 root pref 14 protocol ip handle 9 fw classid 1:1", base, k("ENOENT"),
			"root is parent ffff:ffff: no class ffff under htb"),
		brBad("pref-over", tcFwE+"pref 0x10000 protocol all handle 1 matchall action pass", base, exit255,
			"invalid priority value, rc 255"),
		brBad("devblock", "filter add dev d0 block 10 pref 1 matchall action pass", base, exit255,
			"\"dev\" and \"block\" are mutually exclusive, rc 255"),
		brBad("handle-nokind", "filter add dev d0 ingress handle 5", base, ack255,
			"Must specify filter type when using \"handle\", rc 255"),
		brBad("parent-dup", "filter add dev d0 ingress egress pref 1 matchall action pass", base, exit255,
			"\"egress\" is duplicate parent ID, rc 255"),
		brBad("proto-dup", tcFwE+"pref 1 protocol ip protocol all matchall action pass", base, exit255,
			"duplicate \"protocol\", rc 255"),
		brBad("chain-dup", tcFwE+"chain 1 chain 2 pref 1 matchall action pass", base, exit255, "duplicate \"chain\", rc 255"),
		brBad("help", "filter help", base, none0, "filter usage, rc 0"),
		brBad("kind-help", tcFwE+"pref 1 fw help", base, ack1, "fw explain, rc 1"),
		brBad("nextarg", "filter add dev d0 egress pref", base, exit255, "NEXT_ARG with no value: rc 255"),
		bbBad("w121", "force", "-force", false, batchFile(
			tcFwM+"action drop help",
			tcFwP+"pref 10 protocol ip handle 5 fw classid 1:1"), base, ack255,
			"gact usage exit(-1)s, ending a -force batch before its second line (W121)"),
	}
	sp := &space{
		Name: "tcfwrite",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  slices.Clone(bad),
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		r := tcBuildMods(tcFwriteModules, vals)
		last := vals[len(vals)-1]
		r.Readback = rb[last.Name]
		if last.Facts["fix"] == "w75" {
			// The GETLINK by name is refused, then the if%u fallback
			// sends the filter: rc 0 over the kernel's ENODEV.
			r.Expect = expect{RC: intp(0), Errno: "ENODEV", RefusedBy: refKernelIgnored}
		}
		return r
	}
	return sp
}
