package main

import (
	"slices"
	"strings"
)

// The flower write space (gotc 24C): `tc filter add|change|replace|delete`
// of flower filters and `tc chain add` of flower templates, in one corpus
// directory, ws/tcflowerwrite.
//
// tc's side is tc/f_flower.c's parse side at v7.2.0: explain(), the
// helpers flower_parse_eth_addr to flower_parse_cfm and flower_parse_opt,
// with tc_filter.c's frame and m_action.c for the actions. The kernel's
// side is net/sched/cls_flower.c (fl_change, fl_set_key and its policy)
// and cls_api.c.
//
// The rows pin the plan's leads (docs/netlink/upstream/
// iproute2-tc-flower-write.md, W321-W410): the keyword chain's prefixes
// (W321-W327), ip_proto's names and hex (W328, W329), keys before their
// context (W330-W337), police (W338), keys after an action (W339), the
// emission order (W340), the 16384 bound (W341), a change or replace with
// no protocol (W342), get's statics in a batch (W343), indev (W344),
// hw_tc's wrap (W345); repeats (W346-W352) and keys the kernel ignores
// outside their protocol (W353-W356); bases, wraps and ranges
// (W357-W369); MACs: uninitialised bytes (W370), short masks (W371), the
// prefix shift (W372), other mask notations (W373), v7.2.0's lladdr
// parser (W374) and vlan_ethtype's exit (W375); ct's bases, labels and
// state (W377-W382); the enc options' buffer overflows (W383-W387), short
// geneve data (W388), the missing NLA_F_NESTED (W389), masks (W390,
// W392), erspan's message and fields (W391, W393), vxlan's gbp (W394,
// W395), gtp (W396), pfcp (W397, W398); MPLS and CFM (W399-W402); the
// exits (W403-W405), argv NULs (W406) and the usage (W407-W410).
//
// The (R) rows record tc's own answer where tc reads or writes memory it
// doesn't own, crashes or shifts out of range; gotc refuses them by name.
// W370's rows send uninitialised stack bytes, so their requests may
// differ between batches. Determinism otherwise: explicit prefs and
// handles, fixed MACs, no packets.

// tcFlwModules are the filter write modules, act_pedit for the 16384
// bound and act_simple for the batches' DEF_DATA.
var tcFlwModules = append(slices.Clone(tcFwriteModules), "act_pedit", "act_simple")

// The command heads: F4 (protocol ip on d0's ingress) and the same with
// another protocol.
const tcFlw4 = tcFwI + "pref 1 protocol ip handle 1 flower "

func tcFlwP(proto string) string { return tcFwI + "pref 1 protocol " + proto + " handle 1 flower " }

// tcFlwMade is the base plus one flower filter at pref 1 handle 1.
var tcFlwMade = tcAwPre("tc " + tcFlw4 + "dst_ip 10.0.0.1 action drop")

// tcFlwHex is n hex digits.
func tcFlwHex(n int) string { return strings.Repeat("0", n) }

// tcFlwFixtures are tcflower's five fixtures, whose flower lines are each
// one positive write row.
var tcFlwFixtures = map[string][]string{
	"fx-l2": fll2Fix, "fx-l3": fll3Fix, "fx-enc": flencFix, "fx-ct": flctFix, "fx-misc": flmiscFix,
}

// tcflowerwriteSpace: flower's filter and chain template writes.
func tcflowerwriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, fix string, r readback, words string, pre []string) {
		val := bc(kind, fix, words, pre)
		cmds = append(cmds, val)
		rb[val.Name] = []readback{r}
	}
	base := tcFwriteBase
	f4 := func(kind brKind, fix, words string) { add(kind, fix, tcFwRbI, tcFlw4+words, base) }
	fp := func(kind brKind, fix, proto, words string) { add(kind, fix, tcFwRbI, tcFlwP(proto)+words, base) }

	// The read space's fixtures, each flower line one add. Block 20 is
	// the base's block 10.
	for _, fix := range []string{"fx-l2", "fx-l3", "fx-enc", "fx-ct", "fx-misc"} {
		for _, l := range tcFlwFixtures[fix] {
			words, ok := strings.CutPrefix(l, "tc ")
			if !ok || !strings.Contains(words, " flower") {
				continue
			}
			r := tcFwRbI
			if strings.HasPrefix(words, "filter add block 20 ") {
				words = strings.Replace(words, "block 20", "block 10", 1)
				r = tcFwRbBlock
			}
			add(brPos, fix, r, words, base)
		}
	}

	// The verbs.
	add(brPos, "v-change", tcFwRbI, "filter change dev d0 ingress pref 1 protocol ip handle 1 flower dst_ip 10.0.0.1 action pass", tcFlwMade)
	add(brPos, "v-replace", tcFwRbI, "filter replace dev d0 ingress pref 1 protocol ip handle 1 flower dst_ip 10.0.0.1 action pass", tcFlwMade)
	add(brPos, "v-replace-new", tcFwRbI, "filter replace dev d0 ingress pref 1 protocol ip handle 2 flower dst_ip 10.0.0.2 action pass", tcFlwMade)
	add(brPos, "v-delete", tcFwRbI, "filter delete dev d0 ingress pref 1 protocol ip handle 1 flower", tcFlwMade)
	add(brPos, "v-egress", tcFwRbE, tcFwE+"pref 1 protocol ip handle 1 flower dst_ip 10.0.0.1 action drop", base)
	add(brPos, "v-htb", tcFwRbP, tcFwP+"pref 1 protocol ip handle 1 flower dst_ip 10.0.0.1 classid 1:1", base)
	add(brPos, "v-chain", tcFwRbChain, "chain add dev d0 ingress chain 1 protocol ip flower dst_ip 0.0.0.0/16", base)
	tmpl := tcAwPre("tc chain add dev d0 ingress chain 1 protocol ip flower dst_ip 0.0.0.0/16")
	add(brPos, "v-chain-fit", tcFwRbI, tcFwI+"chain 1 pref 1 protocol ip handle 1 flower dst_ip 10.0.0.0/16 action drop", tmpl)
	add(brPos, "v-chain-del", tcFwRbChain, "chain delete dev d0 ingress chain 1", tmpl)
	add(brPos, "v-chain-mac", tcFwRbChain, "chain add dev d0 ingress chain 2 protocol all flower dst_mac 00:00:00:00:00:00/ff:ff:ff:00:00:00", base)

	// L2 keys.
	f4(brPos, "mac", "dst_mac 02:00:00:00:00:01")
	f4(brPos, "mac", "src_mac 02:00:00:00:00:01/48")
	f4(brPos, "mac", "dst_mac 02:00:00:00:00:01/ff:ff:ff:ff:ff:00")
	f4(brBoundary, "mac", "dst_mac 02:00:00:00:00:01/1")
	f4(brBoundary, "w372-49", "dst_mac 02:00:00:00:00:01/49")
	f4(brBoundary, "w372-64", "dst_mac 02:00:00:00:00:01/64")
	f4(brCorner, "w372-0", "dst_mac 02:00:00:00:00:01/0")
	f4(brCorner, "w372-65", "dst_mac 02:00:00:00:00:01/65")
	f4(brCorner, "w371", "dst_mac 00:11:22:33:44:55/ff")
	f4(brCorner, "w373-hex", "dst_mac 00:11:22:33:44:55/0x30")
	f4(brCorner, "w373-dot", "dst_mac 00:11:22:33:44:55/255.255.255.0")
	f4(brCorner, "w374-7", "dst_mac 00:11:22:33:44:55:66")
	f4(brCorner, "w374-junk", "dst_mac 00:11:22:33:44:55junk")
	f4(brCorner, "w370", "dst_mac aa")
	f4(brCorner, "w370-dot", "dst_mac 1.2.3.4")
	fp(brCorner, "w370-arp", "arp", "arp_sha aa")
	f4(brCorner, "w325", "dst 10.0.0.1")
	fp(brPos, "vlan", "802.1q", "vlan_id 4094 vlan_prio 7")
	fp(brPos, "vlan", "802.1q", "vlan_id 0")
	fp(brPos, "w361", "802.1q", "vlan_ethtype 0x800")
	fp(brPos, "w361-dec", "802.1q", "vlan_ethtype 2048")
	fp(brCorner, "w361-oct", "802.1q", "vlan_ethtype 800")
	fp(brPos, "vlan", "802.1ad", "vlan_id 1 vlan_ethtype 802.1ad cvlan_id 2 cvlan_ethtype ip")
	fp(brPos, "w334", "802.1q", "num_of_vlans 1 vlan_id 5")
	f4(brCorner, "k109", "num_of_vlans 1 vlan_id 5")
	fp(brBoundary, "mpls", "mpls_uc", "mpls_label 1048575 mpls_tc 7 mpls_bos 1 mpls_ttl 255")
	fp(brBoundary, "mpls", "mpls_uc", "mpls lse depth 7 label 1")
	fp(brPos, "mpls", "mpls_mc", "mpls lse depth 1 label 16 ttl 1")
	fp(brCorner, "w356-mpls", "mpls_uc", "mpls action drop")
	fp(brCorner, "w348", "mpls_uc", "mpls lse depth 1 label 100 mpls lse depth 2 label 200")
	fp(brCorner, "w348-depth", "mpls_uc", "mpls lse depth 1 depth 2 label 5")
	fp(brBoundary, "cfm", "cfm", "cfm mdl 7 op 255")
	fp(brCorner, "w356-cfm", "cfm", "cfm action drop")
	fp(brCorner, "w349", "cfm", "cfm mdl 3 cfm op 1")
	fp(brPos, "ppp", "ppp_ses", "pppoe_sid 65535 ppp_proto ipv6")
	fp(brPos, "w361-ppp", "ppp_ses", "ppp_proto 0x21")
	fp(brPos, "w336", "ppp_ses", "ppp_proto ip ip_proto tcp")
	fp(brPos, "arp", "rarp", "arp_op reply arp_tip 10.0.0.2")
	f4(brCorner, "w355", "arp_sha 02:00:00:00:00:01 arp_tha 02:00:00:00:00:02")
	f4(brPos, "l2", "l2_miss 0")
	f4(brPos, "l2", "classid 1:1")
	f4(brPos, "l2", "flowid 1:2")
	f4(brBoundary, "l2", "hw_tc 15")
	f4(brCorner, "w345", "hw_tc 4294967297")
	f4(brPos, "l2", "skip_hw verbose")
	f4(brCorner, "w322", "skip action drop")
	f4(brCorner, "w326-c", "c 1:1")
	f4(brCorner, "w326-v", "v")
	f4(brCorner, "w326-e", "e 10.0.0.1")
	f4(brCorner, "w326-g", "g 0102:80:00880022")
	f4(brCorner, "w326-ct", "ct +trk")
	f4(brCorner, "w346", "ip_proto tcp dst_port 80 ip_proto udp")
	f4(brCorner, "w346-class", "classid 1:1 hw_tc 2")
	f4(brCorner, "w346-ip", "dst_ip 10.0.0.1 dst_ip 10.0.0.2")
	f4(brCorner, "w347", "action drop classid 1:1 action pass")
	add(brCorner, "w340-all", tcFwRbI, tcFlwP("all")+"skip_hw", base)
	f4(brCorner, "w340-flags", "ip_flags frag dst_ip 10.0.0.1")

	// L3 and L4 keys.
	f4(brPos, "l4", "ip_proto tcp src_port 1000 dst_port 80")
	f4(brPos, "l4", "ip_proto sctp src_port 1-2")
	f4(brBoundary, "l4", "ip_proto udp dst_port 1-65535")
	f4(brCorner, "w328-t", "ip_proto t dst_port 80")
	f4(brCorner, "w328-a", "ip_proto a")
	f4(brCorner, "w328-e", "ip_proto e")
	f4(brCorner, "w323", "ip_proto icmp t 8")
	f4(brCorner, "w326-co", "ip_proto icmp co 0")
	f4(brPos, "icmp", "ip_proto icmp type 8 code 0")
	f4(brBoundary, "icmp", "ip_proto icmp type 255 code 255")
	fp(brPos, "icmp", "ipv6", "ip_proto icmpv6 type 135/255")
	f4(brPos, "esp", "ip_proto esp spi 0x1234")
	f4(brBoundary, "esp", "ip_proto ah spi 0xffffffff")
	f4(brBoundary, "l2tp", "ip_proto l2tp l2tpv3_sid 4294967295")
	f4(brPos, "tcpf", "ip_proto tcp tcp_flags 0x12/0xff")
	f4(brCorner, "w353", "tcp_flags 0x2")
	f4(brCorner, "w353-udp", "ip_proto udp tcp_flags 0x2")
	f4(brCorner, "w358", "ip_tos 16/16")
	f4(brCorner, "w358-1a", "ip_tos 1a ip_ttl 010")
	f4(brBoundary, "tos", "ip_ttl 255")
	add(brCorner, "w354", tcFwRbI, tcFlwP("all")+"ip_tos 0x10", base)
	fp(brCorner, "w354-arp", "arp", "ip_ttl 64")
	f4(brCorner, "w359", "ip_proto tcp dst_port 010")
	f4(brCorner, "w359-mask", "ip_proto tcp dst_port 010/0xffff")
	f4(brCorner, "w359-hex", "ip_proto tcp dst_port 0x50/0xffff")
	f4(brCorner, "w360", "ip_proto tcp dst_port 80/0xff00-90")
	f4(brCorner, "w363", "dst_ip 010.0.0.1")
	f4(brCorner, "w363-short", "dst_ip 10.1")
	f4(brPos, "ip", "dst_ip default")
	fp(brPos, "ip", "ipv6", "src_ip 2001:db8::/48 dst_ip ::1")
	f4(brPos, "flags", "ip_flags frag/firstfrag")
	f4(brCorner, "w352", "ip_flags frag ip_flags firstfrag")
	f4(brCorner, "w352-last", "ip_flags frag/nofrag")
	f4(brCorner, "w356-flags", "ip_flags /")
	f4(brCorner, "w356-empty", "ip_flags ''")

	// ct keys.
	f4(brBoundary, "ct", "ct_state +trk+est ct_zone 65535 ct_mark 0xffffffff/0xffffffff")
	f4(brPos, "ct", "ct_state +trk+new ct_label 0102/ffff")
	f4(brCorner, "w377", "ct_zone 010 ct_mark 0x10/010")
	f4(brBoundary, "ct", "ct_label "+tcFlwHex(32))
	f4(brCorner, "w380", "ct_label 123")
	f4(brCorner, "w380-1", "ct_label 1")
	f4(brCorner, "w381", "ct_label 01/")
	f4(brCorner, "w382", "ct_state +trk-trk")
	f4(brCorner, "w356-ct", "ct_state ''")

	// enc keys and options.
	f4(brBoundary, "enc", "enc_key_id 4294967295 enc_tos 255 enc_ttl 255")
	f4(brPos, "w389", "geneve_opts 0102:80:00880022")
	f4(brCorner, "w388", "geneve_opts 0102:80:008800220")
	f4(brBoundary, "geneve", "geneve_opts 0102:80:"+tcFlwHex(248))
	f4(brCorner, "w350", "geneve_opts 0102:80:00880022 vxlan_opts 5")
	f4(brPos, "vxlan", "vxlan_opts 0x48ffff")
	f4(brCorner, "w394", "vxlan_opts 0x10000")
	f4(brBoundary, "w384-4095", "vxlan_opts "+tcFlwHex(4095))
	f4(brCorner, "w384", "vxlan_opts "+tcFlwHex(4096))
	f4(brPos, "erspan", "erspan_opts 1:4294967295:0:0")
	f4(brCorner, "w393", "erspan_opts 2:0:2:64")
	f4(brCorner, "w387-3", "gtp_opts 1:2:3")
	f4(brCorner, "w396", "gtp_opts ff:ff")
	f4(brCorner, "w397", "pfcp_opts 1:-1")
	f4(brCorner, "w398", "pfcp_opts 1")

	// A protocol-less change, and get's statics in a batch.
	add(brCorner, "w342", tcFwRbI, "filter change dev d0 ingress pref 1 handle 1 flower dst_ip 10.0.0.1 action pass", tcFlwMade)
	batch := func(kind brKind, fix, name string, r readback, pre []string, lines ...string) {
		cmds = append(cmds, bb(kind, fix, name, "", false, batchFile(lines...), pre))
		rb[cmds[len(cmds)-1].Name] = []readback{r}
	}
	batch(brCorner, "w343-batch", "statics", tcFwRbI, tcFlwMade,
		"filter get dev d0 ingress pref 1 protocol ip handle 1 flower",
		"filter show dev d0 ingress")
	// argv NULs a later simple's 32-byte copy shows (W406). DEF_DATA is the
	// 32 bytes from sdata's word on: x, two NULs (makeargs' over getline's
	// '\n', and getline's), then 29 bytes of line 1. Flower's keys sit past
	// byte 64 of line 1, so line 2 starts with spaces (makeargs skips them,
	// as gotc's does) to move sdata's word over them.
	simpleAt := func(pad int) string { return strings.Repeat(" ", pad) + "actions add action simple sdata x" }
	batch(brCorner, "w406-port", "port-slash", tcAwRb("simple"), base,
		"filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 10-20 ct_zone 2/3 ct_mark 1/0xff",
		simpleAt(49))
	batch(brCorner, "w406-opts", "opts", tcAwRb("simple"), base,
		"filter add dev d0 ingress pref 1 protocol ip handle 1 flower vxlan_opts 1/9 geneve_opts 1:2:00880022,3:4:00a000b0",
		simpleAt(38))
	batch(brCorner, "w406-mac", "mac", tcAwRb("simple"), base,
		"filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 2:0:0:0:0:1 ct_label 01/ff",
		simpleAt(33))
	batch(brCorner, "w406-flags", "flags", tcAwRb("simple"), base,
		"filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags frag/firstfrag enc_flags tundf/tunoam",
		simpleAt(39))

	// The refusals.
	ack255 := expect{RC: intp(255), RefusedBy: refAckThenFail}
	ack1 := expect{RC: intp(1), RefusedBy: refAckThenFail}
	kf := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	crash := expect{RC: intp(139), RefusedBy: refAckThenFail}
	// abort is _FORTIFY_SOURCE's "*** buffer overflow detected ***", SIGABRT.
	abort := expect{RC: intp(134), RefusedBy: refAckThenFail}
	fB := func(fix, words string, exp expect, why string) badValue {
		return brBad(fix, tcFlw4+words, base, exp, why)
	}
	pB := func(fix, proto, words string, exp expect, why string) badValue {
		return brBad(fix, tcFlwP(proto)+words, base, exp, why)
	}
	bad := []badValue{
		// The keyword chain and contexts.
		fB("w321", "ip tcp", ack1, "ip is ip_flags: Illegal \"ip_flags\" (W321)"),
		fB("w324", "a drop", ack1, "a is arp_tip: Illegal \"arp_tip\" (W324)"),
		pB("w324-arp", "arp", "a drop", ack1, "a is arp_tip under arp: get_prefix's exit(1) (W324)"),
		fB("w327", "num_of_vlan 1", ack1, "num_of_vlans is a strcmp: What is (W327)"),
		fB("w327-ct", "ct_labels 1", ack1, "ct_label is a strcmp: What is (W327)"),
		fB("w328-es", "ip_proto es", ack1, "esp is exact and es isn't hex (W328)"),
		fB("w329", "ip_proto 17 dst_port 53", ack1, "17 is 0x17, so dst_port has no protocol (W329)"),
		fB("w330", "dst_port 80 ip_proto tcp", ack1, "dst_port before ip_proto (W330)"),
		fB("w330-range", "dst_port 5-1", ack1, "a reversed range before ip_proto (W330)"),
		fB("w331", "type 8 ip_proto icmp", ack1, "type before ip_proto (W331)"),
		pB("w332", "all", "dst_ip 10.0.0.1", ack1, "dst_ip under all: a bare Illegal (W332)"),
		fB("w332-arp", "arp_tip 10.0.0.1", ack1, "arp_tip under ip: a bare Illegal (W332)"),
		brBad("w333", tcFwI+"pref 1 handle 1 flower ip_proto tcp", base, ack1, "no protocol: Illegal \"eth_type\" for ip proto (W333)"),
		fB("w334-order", "vlan_id 5 num_of_vlans 1", ack1, "vlan_id before num_of_vlans (W334)"),
		pB("w335", "802.1q", "vlan_ethtype ip vlan_ethtype ipv6", ack1, "the second vlan_ethtype tests the moved eth_type (W335)"),
		pB("w336-order", "ppp_ses", "ip_proto tcp ppp_proto ip", ack1, "ip_proto before ppp_proto (W336)"),
		fB("w337", "cfm mdl 1", ack1, "Can't set attribute if ethertype isn't CFM (W337)"),
		fB("w338", "police rate 1mbit burst 10k", ack1, "flower has no police: What is (W338)"),
		fB("w339", "action drop ip_proto tcp", ack255, "ip_proto after an action is an action kind (W339)"),
		fB("w341", "action pedit ex"+tcA2Keys(128)+" action pedit ex"+tcA2Keys(128)+" action pedit ex"+tcA2Keys(128),
			ack1, "three 128-key pedit actions pass 16384: FLAGS doesn't fit (W341)"),
		brBad("w342-replace", "filter replace dev d0 ingress pref 1 handle 1 flower action pass", tcFlwMade,
			kf("EINVAL"), "a protocol-less replace: Protocol mismatch (W342, K110)"),
		fB("w344", "indev nosuch", kf("ENODEV"), "indev isn't looked up by tc (W344, K111)"),
		fB("w345-max", "hw_tc 4294967295", ack1, "hw_tc past TC_QOPT_MAX_QUEUE (W345)"),
		fB("w345-16", "hw_tc 17", ack1, "hw_tc 17 (W345)"),
		fB("w351", "skip_sw skip_hw", kf("EINVAL"), "both skip flags (W351, K107)"),
		fB("k107", "skip_sw", kf("ENOTSUP"), "skip_sw on a dummy (K107)"),
		brBad("k108-exist", tcFlw4+"dst_ip 10.0.0.1 action drop", tcFlwMade, kf("EEXIST"), "the same handle (K108)"),
		brBad("k108-key", tcFwI+"pref 1 protocol ip handle 2 flower dst_ip 10.0.0.1 action drop", tcFlwMade, kf("EEXIST"),
			"the same key under another handle (K108)"),
		brBad("k108-mask", "filter change dev d0 ingress pref 1 protocol ip handle 1 flower src_ip 10.0.0.1 action drop", tcFlwMade,
			kf("EINVAL"), "a change with another mask (K108)"),
		brBad("k112", tcFwI+"chain 1 pref 1 protocol ip handle 1 flower src_ip 10.0.0.1 action drop",
			tcAwPre("tc chain add dev d0 ingress chain 1 protocol ip flower dst_ip 0.0.0.0/16"), kf("EINVAL"),
			"Mask does not fit the template (K112)"),
		// Bases, wraps and ranges.
		fB("w357", "help", ack1, "the usage: the NOTE's bases, metavariables and omissions (W357, W407, W408)"),
		pB("w361-hex", "802.1q", "vlan_ethtype 88a8", ack255, "vlan_ethtype is base 0: invarg (W361)"),
		pB("w362", "ppp_ses", "ppp_proto ipv4", ack255, "the usage's ipv4: invarg (W362)"),
		fB("w364", "l2_miss 2", kf("ERANGE"), "l2_miss past the policy's 1 (W364)"),
		pB("w365", "cfm", "cfm mdl 8", kf("ERANGE"), "cfm mdl past 7 (W365, K99)"),
		fB("w366", "ip_proto udp spi 1", kf("EINVAL"), "spi under udp (W366, K95)"),
		pB("w367", "mpls_uc", "mpls lse depth 8 label 1", kf("EINVAL"), "mpls depth past 7 (W367, K98)"),
		fB("w368", "dst_ip any", kf("ERANGE"), "a 0-byte IPV4_DST (W368, K92)"),
		fB("w368-enc", "enc_dst_ip any", kf("ERANGE"), "a 0-byte ENC_IPV6_DST (W368)"),
		fB("w369-icmp", "ip_proto icmp type 8/0xff", ack1, "an icmp mask is base 10 (W369)"),
		pB("w369-arp", "arp", "arp_op 3", ack1, "arp_op takes 0-2 (W369)"),
		fB("w369-l2tp", "ip_proto l2tp l2tpv3_sid 0x10", ack1, "l2tpv3_sid is base 10 (W369)"),
		fB("w369-key", "enc_key_id 0x64", ack1, "enc_key_id is base 10 (W369)"),
		fB("w369-port", "enc_dst_port 4789/0xffff", ack1, "enc_dst_port has no mask (W369)"),
		fB("w359-hex", "ip_proto tcp dst_port 0x50", ack1, "an unmasked port is base 10 (W359)"),
		fB("w330-eq", "ip_proto tcp dst_port 5-5", ack1, "an empty range"),
		fB("icmp-big", "ip_proto icmp type 256", ack1, "icmp type past 255"),
		fB("tos-big", "ip_ttl 256", ack1, "ip_ttl past 255"),
		fB("tcpf-big", "ip_proto tcp tcp_flags 0x1000", ack1, "tcp_flags past 12 bits"),
		pB("mpls-big", "mpls_uc", "mpls_label 1048576", ack1, "an MPLS label past 20 bits"),
		pB("k98-mix", "mpls_uc", "mpls_label 1 mpls lse depth 1 label 2", ack1, "both MPLS forms: tc refuses the mix first, so K98's EBADMSG can't be reached"),
		pB("vlan-big", "802.1q", "vlan_id 4096", ack1, "a VLAN id past 12 bits"),
		fB("ct-zone", "ct_zone 65536", ack1, "ct_zone past 16 bits"),
		fB("ct-state", "ct_state +bogus", ack1, "an unknown ct_state flag"),
		fB("k94-est", "ct_state +est", kf("EINVAL"), "est without trk (K94)"),
		fB("k94-new", "ct_state +trk+new+est", kf("EINVAL"), "new with est (K94)"),
		fB("k100-long", "geneve_opts 0102:80:"+tcFlwHex(256), kf("ERANGE"), "128 bytes of geneve DATA (K100)"),
		fB("k100-total", "geneve_opts 0102:80:"+tcFlwHex(248)+",0102:81:"+tcFlwHex(248)+",0102:82:"+tcFlwHex(248),
			kf("ERANGE"), "three 124-byte options past 255 (K100)"),
		// MACs and VLANs.
		pB("w375", "802.1q", "vlan_ethtype bogus", ack255, "vlan_ethtype's invarg (W375)"),
		pB("w375-cvlan", "802.1ad", "vlan_ethtype 802.1q cvlan_ethtype bogus", ack255, "cvlan_ethtype's invarg names vlan_ethtype (W375)"),
		fB("mac-bad", "dst_mac zz:00:00:00:00:01", ack1, "a bad MAC group"),
		// ct.
		fB("w378", "ct_label 01/"+tcFlwHex(34), ack255, "a long mask, named as the label (W378)"),
		fB("w378-key", "ct_label "+tcFlwHex(34), ack255, "a long label (W378)"),
		fB("w379", "ct_label zz", ack255, "labels must be a hex string, then a blank line (W379)"),
		// enc options.
		fB("w388-3", "geneve_opts 0102:80:0088002", kf("ERANGE"), "3 bytes of geneve DATA (W388, K100)"),
		fB("w390", "geneve_opts 0102:80:00880022/ffff:ff:ffffffff:ff", ack1, "a 4-field geneve mask (W390)"),
		fB("w391", "erspan_opts 1:2:3:4:5", ack1, "Unknown \"geneve_opts\" type for erspan (W391)"),
		fB("w392", "erspan_opts 2:0:1:3/0xff:0:1:3", kf("EINVAL"), "a mask version that isn't the key's (W392, K102)"),
		fB("w393-ver", "erspan_opts 3:1:0:0", kf("EINVAL"), "erspan version 3 (W393, K102)"),
		fB("w385", "erspan_opts 1", abort, "no ':' or '/': NULL minus str as memcpy's length (W385)"),
		fB("w386", "erspan_opts "+strings.Repeat("1", 5000)+":1", abort, "memcpy into mask[4096] before the length check (W386)"),
		fB("w383-4091", "geneve_opts 0102:80:"+tcFlwHex(4083), kf("ERANGE"), "a 4091-char option fits tc's buffers; its 2041-byte DATA is past the kernel's 127 (K100)"),
		fB("w383-4092", "geneve_opts 0102:80:"+tcFlwHex(4084), kf("ERANGE"), "a 4092-char option still fits tc's buffers (K100)"),
		fB("w383", "geneve_opts 0102:80:"+tcFlwHex(4088), abort, "a 4096-char option: strcpy's NUL lands at key[4096] (W383)"),
		fB("w387", "gtp_opts 1", crash, "one gtp field: strlen(NULL) (W387)"),
		fB("w387-mask", "gtp_opts 1:2/ff", crash, "one gtp mask field: strlen(NULL) (W387)"),
		// MPLS and CFM.
		pB("w399", "mpls_uc", "mpls lse label 5", ack255, "depth is required (W399)"),
		pB("w400", "mpls_uc", "mpls lse depth 1 t 64", ack1, "t is tc: Illegal \"tc\" (W400)"),
		pB("w401", "mpls_uc", "mpls lse depth", ack255, "depth at the end: NEXT_ARG (W401)"),
		pB("w402", "cfm", "cfm", ack255, "a bare cfm: NEXT_ARG (W402)"),
		// Exits and dead branches.
		fB("w403", "dst_ip 1.2.3.400", ack1, "get_prefix's exit(1) (W403)"),
		pB("w404", "ipv6", "dst_ip 1.2.3.4", ack1, "a family mismatch exits before the dead Illegal (W404)"),
		fB("w410", "ip_flags no", ack1, "an empty flag word (W410)"),
		fB("w410-fam", "ip_flags tuncsum", ack1, "an enc flag in ip_flags (W410)"),
		// The batches whose exit ends a -force run, and W397's errno.
		bbBad("w405-prefix", "prefix-exit", "-force", false, batchFile(
			tcFlw4+"dst_ip 1.2.3.400",
			tcFwI+"pref 2 protocol ip handle 1 flower action pass"), base, ack1, "get_prefix's exit(1) ends -force (W405)"),
		bbBad("w405-invarg", "invarg-exit", "-force", false, batchFile(
			tcFlwP("802.1q")+"vlan_ethtype bogus",
			tcFwI+"pref 2 protocol ip handle 1 flower action pass"), base, ack255, "invarg's exit(-1) ends -force (W405)"),
		bbBad("w405-return", "return", "-force", false, batchFile(
			tcFlw4+"ip tcp",
			tcFwI+"pref 2 protocol ip handle 1 flower action pass"), base, ack1, "Illegal returns -1, so -force carries on (W405)"),
		bbBad("w397-batch", "errno", "-force", false, batchFile(
			tcFlw4+"hw_tc 99999999999999999999",
			tcFwI+"pref 2 protocol ip handle 1 flower pfcp_opts 1:1"), base, ack1, "a stale ERANGE refuses pfcp's default mask (W397)"),
	}
	sp := &space{
		Name: "tcflowerwrite",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  slices.Clone(bad),
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		r := tcBuildMods(tcFlwModules, vals)
		r.Readback = rb[vals[len(vals)-1].Name]
		return r
	}
	return sp
}
