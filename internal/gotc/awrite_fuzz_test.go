//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// awFuzzSeeds are one or more seeds a kind and verb: what the action write
// tables run, as `tc actions` words.
var awFuzzSeeds = []string{
	"actions add action gact drop index 1",
	"actions change action police rate 1mbit burst 10k mtu 2k/8 peakrate 2mbit conform-exceed drop/pipe index 1",
	"actions replace action police pkts_rate 1000 pkts_burst 100 overhead 4 linklayer atm avrate 1mbit index 2",
	"actions add action police rate 1mbit burst 10k conform-exceed goto chain 3 pass trap",
	"actions add action mirred egress mirror dev d0 pipe index 3 cookie aabb",
	"actions add action mirred ingress redirect blockid 10 index 4",
	"actions add action skbedit queue_mapping 3 priority 1:2 mark 5/0xff ptype host inheritdsfield pipe index 5",
	"actions add action vlan push_eth dst_mac aa:bb:cc:dd:ee:ff src_mac 1.2.3.4 index 6",
	"actions add action vlan modify id 010 priority 7 protocol 802.1q goto chain 1",
	"actions add action csum iph and icmp or igmp + tcp udp udplite sctp c udp index 7",
	"actions add action nat egress 10.0.0.0/8 1.2.3.4 nat ingress 010.1 2.2.2.2/16 drop index 8",
	"actions add action simple sdata hello index 9 action simple sdata b",
	"actions add action connmark co zone 65535 continue index 10",
	"actions add action ctinfo c dscp 0xfc000000 0x1 cpmark 0xff zone 3 index 11",
	"actions add action sample rate 100 group 5 trunc 0 index 12",
	"actions add action skbmod set dmac 0x02:1aa:-1:0:0:1junk smac 1:2:3:4:5:6 etype 0x800 swap mac ecn index 010",
	"actions add action mpls push protocol mpls_mc label 1048575 tc 7 ttl 255 bos 1 pipe index 13",
	"actions add action mpls index 5",
	"actions delete action gact index 0 action police index 1",
	"actions flush foo gact since 1000",
	"actions add action get",
	"actions add action drop flowid 1:1",
	"actions add action gact pass index 1 skip_sw skip_hw no_percpu hw_stats d",
	"actions add action bpf bytecode 1,6\t0\t0\t0 index 1",
	"actions replace action bpf run bc 4,40\t0\t0\t12,21\t0\t1\t2048,6\t0\t0\t262144,6\t0\t0\t0 drop index 2",
	"actions add action bpf index 5 action bpf drop",
	"actions add action pedit munge offset 12 u32 set 0x1 pipe index 14",
	"actions add action pedit ex munge ip ttl add 1 munge ip6 src set ::1 munge tcp dport set 80 munge eth dst invert pipe",
	"actions replace action pedit munge ip tos set 0x10 retain 0xf0 munge offset -4 u8 at 0 offmask f shift 0 set 1",
	"actions add action tunnel_key set src_ip 1.1.1.1 dst_ip 2.2.2.2 id 1 dst_port 4789 tos 1a ttl 64 geneve_opts 0102:80:00880022 index 15",
	"actions change action tunnel_key set src_ip ::1 dst_ip ::2 erspan_opts 2:0:1:16 nocsum nofrag index 15",
	"actions add action tunnel_key unset vxlan_opts 1 pipe",
	"actions add action ife encode use mark 5 allow prio dst 01:02:03:04:05:06junk type 0xed3e index 16",
	"actions add action ife decode use tcindex 1 use mark 0 pipe",
	"actions add action ct commit zone 3 mark 1/0xff label 01/ff nat src addr 10.0.0.1-10.0.0.9 port 1000-2000 pipe index 17",
	"actions add action ct commit helper ipv4-udp-netbios-ns force pipe index 5",
	"actions add action ct clear zone 5/1",
	"actions add action gate base-time 1 cycle-time 2ms clockid CLOCK_TAI sched-entry open 1ms 2 1000 sched-entry close 1ms index 18",
	"actions add action gate priority -1 flags 0 cycle-time-ext 1.5 sched-entry open 4294967295ns -1 5G pipe index 5",
}

// bpfFuzzDevice is an input whose bytecode-file could name a device or a
// FIFO (bpf_parse_string reads it to EOF, as tc would, and stdin or a tty
// never ends): such inputs are skipped, as the fuzzer cannot finish them.
func bpfFuzzDevice(s string) bool {
	return strings.Contains(s, "dev/") || strings.Contains(s, "proc/") || strings.Contains(s, "sys/")
}

// FuzzGotcActionWrite runs `tc <words>` through do_action's write verbs
// and the 13 action parsers, words split on single spaces. A run must not
// panic, must exit with one of tc's codes, and every request it sends must
// be one well-formed netlink message within MAX_MSG.
//
// go test -tags gotc_write ./internal/gotc/ -run '^$' -fuzz FuzzGotcActionWrite -fuzztime 60s
func FuzzGotcActionWrite(f *testing.F) {
	for _, s := range awFuzzSeeds {
		f.Add(s)
	}
	sys := shareSys(f)
	f.Fuzz(func(t *testing.T, s string) {
		if len(s) > fuzzFilterMaxIn || bpfFuzzDevice(s) {
			t.Skip()
		}
		src := &fakeSource{replies: []Reply{rep(linkMsg(2, "d0")), rep(ack()), rep(ack()), rep(ack())}}
		var out, errb strings.Builder
		rc := run(config{src: src, stdin: strings.NewReader(""), sys: sys}, strings.Split(s, " "), &out, &errb)
		awFuzzCheck(t, rc, src.reqs, s)
	})
}

// FuzzGotcActionBatch runs two `tc actions` lines as one `-force -batch -`,
// so simple's line-buffer copy (W189) and the exits that end a -force batch
// (W185, W201) are driven from both sides.
//
// go test -tags gotc_write ./internal/gotc/ -run '^$' -fuzz FuzzGotcActionBatch -fuzztime 60s
func FuzzGotcActionBatch(f *testing.F) {
	for _, s := range [][2]string{
		{"actions add action simple sdata LLLLLLLLLLLLLLLLLLLL index 1 cookie abab", "actions add action simple sdata hi index 2"},
		{"actions add action police rate 1mbit burst 10x index 1", "actions add action gact pass index 1"},
		{"actions add action mpls push index 1", "actions flush action mpls"},
		{"actions add action nat sideways 1.1.1.1 2.2.2.2", "actions add action simple sdata x # tail"},
		{"actions add action pedit ex munge eth dst set aa:bb:cc:dd:ee:ff", "actions add action simple sdata LLLLLLLLLLLLLLLLLLLLLLLLLL"},
		{"actions add action tunnel_key set src_ip 1.1.1.1 dst_ip 2.2.2.2 id 1 geneve_opts 0102:80:00880022", "actions add action simple sdata LLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLLL"},
		{"actions add action ct mark 1/0xff label 01/ff", "actions add action simple sdata LLLLLLLLLLLLLLLLLLLLLLLLLLLLLLL"},
		{"actions add action tunnel_key set src_ip bogus", "actions add action gate sched-entry opn 1ms"},
	} {
		f.Add(s[0], s[1])
	}
	sys := shareSys(f)
	f.Fuzz(func(t *testing.T, a, b string) {
		if len(a)+len(b) > fuzzFilterMaxIn || strings.ContainsAny(a+b, "\n") || bpfFuzzDevice(a+b) {
			t.Skip()
		}
		stdin := a + "\n" + b + "\n"
		src := &fakeSource{replies: []Reply{links(), rep(ack()), rep(ack()), rep(ack())}}
		var out, errb strings.Builder
		rc := run(config{src: src, stdin: strings.NewReader(stdin), sys: sys}, []string{"-force", "-batch", "-"}, &out, &errb)
		awFuzzCheck(t, rc, src.reqs, stdin)
	})
}

// awFuzzCheck is the fuzz targets' invariants.
func awFuzzCheck(t *testing.T, rc int, reqs [][]byte, in string) {
	t.Helper()
	switch rc {
	case 0, 1, 2, 255:
	default:
		t.Fatalf("rc %d for %q; tc exits 0, 1, 2 or 255", rc, in)
	}
	for i, req := range reqs {
		if len(req) < nlHeaderLen || len(req) > xtcpnl.TcFilterWriteBufCst {
			t.Fatalf("request %d is %d bytes for %q", i, len(req), in)
		}
		if n := binary.LittleEndian.Uint32(req[0:4]); int(n) != len(req) {
			t.Fatalf("request %d: nlmsg_len %d, %d bytes sent, for %q", i, n, len(req), in)
		}
	}
}
