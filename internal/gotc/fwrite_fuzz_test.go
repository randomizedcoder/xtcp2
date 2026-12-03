//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// fuzzFilterMaxIn bounds an input: W97's row, 520 classid pairs, is about
// 6 KiB, so 16 KiB reaches every bound the parsers have.
const fuzzFilterMaxIn = 16384

// FuzzGotcFilterWrite runs `tc filter|chain <words>` through the write
// parsers (tc_filter_modify, the five kinds, the action frame and gact)
// against a d0 that exists, words split on single spaces so an empty word
// (W64's kind "") is reachable. A run must not panic, must exit with one of
// tc's codes, and every request it sends must be one well-formed netlink
// message within tc_filter_modify's MAX_MSG. The sys has the workbench's
// ematch_map, so the ematch kinds resolve (21W).
func FuzzGotcFilterWrite(f *testing.F) {
	for _, s := range []string{
		"filter add dev d0 ingress pref 1 protocol ip u32 match ip src 10.0.0.0/8 classid 1:1",
		"filter add dev d0 parent 1: handle 2: u32 divisor 16",
		"filter add dev d0 parent 1: u32 link 2: hashkey mask 0xff00 at 12 match ip dst 1.2.3.4/32",
		"filter add dev d0 parent 1: u32 ht 2: sample ip src 10.0.0.1/32 divisor 16 match u8 0 0",
		"filter add dev d0 parent 1: u32 match ip6 dst ::1/128 match ether src 00:11:22:33:44:55 offset plus 4 at 0 mask 0x0f00 shift 6 eat",
		"filter add dev d0 parent 1: u32 match mark 1 0xff order 5 indev d0 classid 1:2",
		"filter add dev d0 parent 1: handle 5/0xff fw classid 1:1 indev d0 action drop",
		"filter add dev d0 parent 1: route to 5 from 6 classid 1:1",
		"filter add dev d0 parent 1: route fromif d0 order 200 flowid 1:2",
		"filter add dev d0 parent 1: handle 1 flow hash keys src,dst,proto-src perturb 10 divisor 16 baseclass 1:1",
		"filter add dev d0 parent 1: flow map key nfct-src and 0xff or 1 xor 2 rshift 3 addend -10.0.0.1",
		"filter add dev d0 ingress matchall skip_sw action gact pass random determ drop 10 index 5 cookie aabb",
		"filter add dev d0 ingress matchall action drop action pass action goto chain 3 action jump 2 action pipe",
		"filter replace dev d0 ingress pref 1 protocol all matchall action continue no_percpu hw_stats delayed",
		"filter change dev d0 ingress pref 1 handle 1 matchall classid 1:1",
		"filter del dev d0 ingress pref 1 protocol ip handle 800::800 u32",
		"filter delete dev d0 ingress",
		"filter add block 5 parent 1: pref 2 handle 2 matchall action pass",
		"filter add dev d0 ingress chain 4 estimator 1sec 8sec matchall",
		"filter add dev d0 ingress  ",
		"chain add dev d0 ingress chain 5",
		"chain add dev d0 ingress chain 6 u32 match ip src 0.0.0.0/0",
		"chain del dev d0 ingress chain 5",
		"filter add dev d0 ingress matchall action gact random netrand pass abc",
		"filter add dev d0 ingress basic match cmp(u8 at 0 eq 1)",
		"filter add dev d0 ingress pref 1 basic match cmp(u16 at 3 layer 2 mask 0xff00 trans gt 20) and not nbyte(\"ab\\x41\\101\" at 2 layer 1) classid 1:1",
		"filter add dev d0 ingress basic match (u32(u8 1 0xff at nexthdr+3) or meta(priority shift 1 mask 0xf gt 2)) and canid(sff 0x123 eff 0x1:0x1fffffff)",
		"filter add dev d0 ingress basic match meta(dev eq \"eth0\") or meta(\"x\" eq priority) action pass",
		"filter add dev d0 egress cgroup match u32(u16 0x1122 0xffff at 1) action drop",
		"filter add dev d0 parent 1: flow hash keys dst divisor 8 match nbyte(\"abc\" at 0) or nbyte(\"xy\" at 0) perturb 5",
		"filter add dev d0 ingress basic match cmp( classid 1:1",
		"filter add dev d0 ingress basic match \"abc",
		"filter add dev d0 ingress basic match ipt(-m mark --mark 1) classid 1:1",
		"filter del dev d0 ingress pref 1 handle 08 basic",
		"filter add dev d0 ingress matchall action mirred egress redirect dev d0 pipe action police rate 1mbit burst 10k trap",
		"filter add dev d0 ingress u32 match u32 0 0 action skbedit mark 1 index 5 pipe action vlan pop action csum i",
		"filter add dev d0 ingress matchall action nat egress 10.1 1.2.3.4 action simple sdata hi action connmark zone 1",
		"filter add dev d0 ingress matchall action ctinfo dscp 0xfc000000 0x1junk action sample rate 5 index 3",
		"filter add dev d0 ingress matchall action skbmod set etype 0 action mpls mac_push action pedit ex munge",
		"filter add dev d0 parent 1: basic police rate 1mbit burst 10k mtu 255 conform-exceed drop/pipe classid 1:1",
		"filter add dev d0 parent 1: handle 1 fw police pkts_rate 1000 pkts_burst 100 action drop",
		"filter add dev d0 parent 1: route to 5 police rate 1mbit burst 10k/x",
		"filter add dev d0 ingress pref 1 protocol ip handle 1 bpf bytecode 1,6\t0\t0\t0 classid 1:1 da skip_hw action gact pass",
		"filter add dev d0 ingress bpf run bc 65537,6\t0\t0\t0xffff s f 1:2 police rate 1mbit burst 10k drop",
		"filter replace dev d0 ingress bpf classid 1:1",
		"filter add dev d0 ingress matchall action bpf bytecode 2,6\t0\t0\t0,6\t0\t0\t1 drop index 1",
		"filter add dev d0 ingress matchall action pedit munge ip ttl set 5 p action tunnel_key unset",
		"filter add dev d0 ingress matchall action ife encode allow mark action ct commit pipe index 5",
		"filter add dev d0 ingress matchall action gate sched-entry open 1ms -1 -1 sched-entry close 1ms action drop",
		"filter add dev d0 ingress pref 1 protocol 802.1ad handle 1 flower vlan_id 1 vlan_ethtype 802.1q cvlan_id 2 dst_mac 02:00:00:00:00:01/24 action pass",
		"filter add dev d0 ingress pref 1 protocol mpls_uc flower mpls lse depth 1 label 5 tc 3 lse depth 2 bos 1 mpls_ttl 4",
		"filter add dev d0 ingress pref 1 protocol ip flower ip_proto tcp dst_port 80-90 src_port 1/0xff tcp_flags 0x2/0x12 ip_tos 16/16 ip_flags frag/nofirstfrag",
		"filter add dev d0 ingress pref 1 protocol ip flower enc_dst_ip 10.0.0.1 enc_key_id 5 geneve_opts 0102:80:00880022,1:2:33/ffff:ff:ff vxlan_opts 1/9 erspan_opts 1:2:0:0 gtp_opts 1:2 pfcp_opts 1:-1 enc_flags tundf",
		"filter add dev d0 ingress pref 1 protocol ip flower ct_state +trk+est ct_zone 1/0xff ct_mark 1/0xff ct_label 01/ff action drop action pass",
		"filter add dev d0 ingress pref 1 protocol cfm flower cfm mdl 3 op 1 skip_hw verbose classid 1:1",
		"chain add dev d0 ingress chain 1 protocol ip flower dst_ip 0.0.0.0/16",
	} {
		f.Add(s)
	}
	sys := shareSys(f)
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > fuzzFilterMaxIn || bpfFuzzDevice(s) {
			t.Skip()
		}
		src := &fakeSource{replies: []Reply{rep(linkMsg(2, "d0")), rep(ack()), rep(ack()), rep(ack()), rep(ack())}}
		var out, errb strings.Builder
		rc := run(config{src: src, stdin: strings.NewReader(""), sys: sys}, strings.Split(s, " "), &out, &errb)
		switch rc {
		case 0, 1, 2, 255:
		default:
			t.Fatalf("rc %d for %q; tc exits 0, 1, 2 or 255", rc, s)
		}
		for i, req := range src.reqs {
			if len(req) < nlHeaderLen || len(req) > xtcpnl.TcFilterWriteBufCst {
				t.Fatalf("request %d is %d bytes for %q", i, len(req), s)
			}
			if n := binary.LittleEndian.Uint32(req[0:4]); int(n) != len(req) {
				t.Fatalf("request %d: nlmsg_len %d, %d bytes sent, for %q", i, n, len(req), s)
			}
		}
	})
}

// FuzzGotcEmatchBatch runs two lines as one `-force -batch -`, so the
// state parse_ematch carries from line to line (flex's leftover buffer and
// start condition, strbuf, ematch_root: W124, W128, W129) is driven from
// both sides. A run must not panic or hang, must exit with one of tc's
// codes, and every request must be one well-formed message.
//
// go test -tags gotc_write ./internal/gotc/ -run '^$' -fuzz FuzzGotcEmatchBatch -fuzztime 60s
func FuzzGotcEmatchBatch(f *testing.F) {
	for _, s := range [][2]string{
		{`basic match "cmp(u8 at 0 eq 1)" classid 1:1`, `basic match 'nbyte("ab" at 0) and u32(u8 1 0xff at 0)' classid 1:2`},
		{`basic match "cmp(u8 at 0 eq 1)" "x not"`, `basic match "cmp(u8 at 0 eq 2)" classid 1:1`},
		{`basic match '"abc'`, `basic match "cmp(u8 at 0 eq 2)" classid 1:1`},
		{`basic match "(cmp(u8 at 0 eq 1))" classid 1:1`, `basic match '"' classid 1:1`},
		{`basic match 'nbyte("cmp" at 0)' classid 1:1`, `basic match '"cmp"(u8 at 0 eq 1)' classid 1:2`},
		{`cgroup match 'meta(priority eq 2)' action drop`, `cgroup match 'canid(sff 0x123)' action pass`},
	} {
		f.Add(s[0], s[1])
	}
	sys := shareSys(f)
	f.Fuzz(func(t *testing.T, a, b string) {
		if len(a)+len(b) > fuzzFilterMaxIn || strings.ContainsAny(a+b, "\n\\#") || bpfFuzzDevice(a+b) {
			t.Skip()
		}
		const pre = "filter add dev d0 ingress pref 1 protocol all handle 1 "
		stdin := pre + a + "\n" + pre + b + "\n"
		src := &fakeSource{replies: []Reply{links(), rep(ack()), rep(ack())}}
		var out, errb strings.Builder
		rc := run(config{src: src, stdin: strings.NewReader(stdin), sys: sys}, []string{"-force", "-batch", "-"}, &out, &errb)
		switch rc {
		case 0, 1, 2, 255:
		default:
			t.Fatalf("rc %d for %q; tc exits 0, 1, 2 or 255", rc, stdin)
		}
		for i, req := range src.reqs {
			if len(req) < nlHeaderLen || len(req) > xtcpnl.TcFilterWriteBufCst {
				t.Fatalf("request %d is %d bytes for %q", i, len(req), stdin)
			}
			if n := binary.LittleEndian.Uint32(req[0:4]); int(n) != len(req) {
				t.Fatalf("request %d: nlmsg_len %d, %d bytes sent, for %q", i, n, len(req), stdin)
			}
		}
	})
}
