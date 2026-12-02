package main

import (
	"slices"
	"strconv"
	"strings"
)

// The second action write space (gotc 23C): `tc actions add|change|
// replace|delete|flush` of the six kinds increment 22 left (pedit,
// tunnel_key, ife, ct, gate and bpf), standalone and inside filters, and
// the bpf filter's writes (cBPF), in one corpus directory, ws/tcact2write.
//
// tc's side is tc/m_pedit.c with p_ip.c, p_ip6.c, p_icmp.c, p_tcp.c,
// p_udp.c and p_eth.c, m_tunnel_key.c, m_ife.c, m_ct.c, m_gate.c, m_bpf.c,
// f_bpf.c and lib/bpf_legacy.c's cBPF parser, at v7.2.0; the frame is
// increment 22's (m_action.c). The kernel's side is act_pedit.c,
// act_tunnel_key.c, act_ife.c, act_ct.c, act_gate.c, act_bpf.c and
// cls_bpf.c.
//
// The rows pin the plan's leads (docs/netlink/upstream/
// iproute2-tc-action-write.md, W216-W320): pedit's positional at (W216),
// offmask's base (W217), the word its error names (W218), bad pedit
// parsing (W219), the 128-key limit (W220), pack_key8's message (W221),
// retain on long fields (W222), invert as set (W223), preserve and retain
// (W224), prefixes (W225-W227), the usage (W228), its dead messages
// (W229), unknown kinds (W230, W231), MACs (W232), addresses (W233,
// W234), negative offsets (W235), icmp_code (W236), dsfield and
// precedence (W237), flow_lbl (W238), icmp (W239), the ex rules (W240),
// pedit pedit (W241), no keys (W242), control before index (W243), goto
// (W244), an unknown word (W245), exits (W246), index's base (W247), a
// filter past 16384 (W248) and ex add (W249); tunnel_key's get_addr exit
// (W250), any (W251), mixed families (W252), no set or unset (W253), the
// bare kind (W254), prefixes (W255), bases (W256, W257), geneve's fields
// (W258-W260), erspan's (W261), two option kinds (W262), NO_CSUM (W263),
// index (W264), strtok's NULs (W265) and the usage (W266); ife's index
// alone (W267), no mode (W268), the kind loop (W269), prefixes (W270), use
// 0 and METALST's order (W271), bases (W272), decode's dropped words
// (W273), TYPE's order (W274) and padding (W275); ct's trailing nat
// (W276, W277), its usage exit (W278), get_addr (W279), the 63-byte copy
// (W280), any (W281), ports (W282), helpers (W283, W284), labels
// (W285-W287), index after control (W288), clear and force (W289), zone
// (W290), NULs (W291) and prefixes (W292); gate's 1024-byte nest bound
// (W293), its uninitialised maxoctets (W294) and partial ones (W295),
// bases (W296), strtod times (W297), negative base-time (W298), 0 as unset
// (W299), entry errors (W300, W301), prefixes (W302), control (W303),
// closed entries (W304), an empty list (W305) and no schedule checks
// (W306); bpf's 16384 bound (W307), the header (W308), instruction text
// (W309, W310), bytecode-file (W311), index (W312), the bare kind (W313),
// mode prefixes (W314), and the filter's missing program (W315), missing
// options (W316), order (W317), prefixes (W318), messages (W319) and skip
// flags (W320).
//
// Only cBPF is written: object-file, object-pinned and fd reach bpf(2) or
// libbpf, so those rows record tc's own answer and gotc refuses them by
// name. Determinism: explicit indexes, fixed MACs, no packets, a gate
// base-time in the past.

// tcA2Modules are increment 22's modules, cls_bpf and ife's three meta
// modules. An ife with no METALST asks the kernel to use every meta kind
// loaded, and is refused (EINVAL, no extack) when none is, so the meta
// modules are loaded up front rather than by whichever encode row runs
// first. act_ct loads its ftp helper on demand.
var tcA2Modules = append(slices.Clone(tcActWriteModules), "cls_bpf", "act_meta_mark", "act_meta_skbprio", "act_meta_skbtcindex")

// tcA2Kinds are the six kinds, in the plan's order.
var tcA2Kinds = []string{"pedit", "tunnel_key", "ife", "ct", "gate", "bpf"}

// tcA2One is one valid action of each kind, without its index.
var tcA2One = map[string]string{
	"pedit":      "pedit munge offset 12 u32 set 0x1",
	"tunnel_key": "tunnel_key unset",
	"ife":        "ife decode",
	"ct":         "ct commit",
	"gate":       "gate sched-entry open 1000000 -1 -1",
	"bpf":        "bpf bytecode '1,6 0 0 0'",
}

// tcA2Two is a second form of each kind, for change and replace.
var tcA2Two = map[string]string{
	"pedit":      "pedit ex munge ip ttl add 1",
	"tunnel_key": "tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7",
	"ife":        "ife encode allow mark",
	"ct":         "ct commit zone 5",
	"gate":       "gate base-time 1000 sched-entry close 2000000",
	"bpf":        "bpf bytecode '1,6 0 0 4294967295'",
}

// tcA2Prog is a four-instruction cBPF program: accept IPv4, drop the rest.
const tcA2Prog = "4,40 0 0 12,21 0 1 2048,6 0 0 262144,6 0 0 0"

// tcA2Keys is n raw pedit keys.
func tcA2Keys(n int) string {
	return strings.Repeat(" munge offset 0 u32 set 1", n)
}

// tcA2Entries is n open gate entries of 32 bytes each.
func tcA2Entries(n int) string {
	return strings.Repeat(" sched-entry open 1000 -1 -1", n)
}

// tcA2File is a pre step writing s to bpf.txt in the row's directory.
func tcA2File(s string) string { return "printf '%s' " + shq(s) + " > bpf.txt" }

// tcA2FileN is a pre step writing a bytecode file of header hdr and n
// one-instruction lines.
func tcA2FileN(hdr, n int) string {
	return "{ printf '%s\\n' " + strconv.Itoa(hdr) + "; i=0; while [ $i -lt " + strconv.Itoa(n) +
		" ]; do printf '6 0 0 0\\n'; i=$((i+1)); done; } > bpf.txt"
}

// tcA2Nat62 and tcA2Nat63 are v6 nat ranges of 62 and 63 bytes: ct's
// SPRINT_BUF copy keeps 63, so the second is left unterminated (W280).
const (
	tcA2Nat62 = "2001:0db8:0000:0000:0000:0000:0000:0001-2001:0db8:0000:0000::9"
	tcA2Nat63 = "2001:0db8:0000:0000:0000:0000:0000:0001-2001:0db8:0000:0000::09"
)

// tcact2writeSpace: the action writes of the six kinds and the bpf
// filter's writes.
func tcact2writeSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, fix string, r readback, words string, pre []string) {
		val := bc(kind, fix, words, pre)
		cmds = append(cmds, val)
		rb[val.Name] = []readback{r}
	}
	base := tcFwriteBase
	a := func(kind brKind, fix, k, words string) {
		add(kind, fix, tcAwRb(k), "actions add action "+words, base)
	}
	// af is a standalone add with a pre step (bpf.txt).
	af := func(kind brKind, fix, k, words, file string) {
		add(kind, fix, tcAwRb(k), "actions add action "+words, tcAwPre(file))
	}

	// The verb grid: each kind's add, change, replace, delete and flush.
	for _, k := range tcA2Kinds {
		one, two := tcA2One[k], tcA2Two[k]
		made := tcAwPre("tc actions add action " + one + " index 1")
		a(brPos, "v-add", k, one+" index 1")
		add(brPos, "v-change", tcAwRb(k), "actions change action "+two+" index 1", made)
		add(brPos, "v-replace", tcAwRb(k), "actions replace action "+two+" index 1", made)
		add(brPos, "v-replace-new", tcAwRb(k), "actions replace action "+two+" index 2", base)
		add(brPos, "v-delete", tcAwRb(k), "actions delete action "+k+" index 1", made)
		add(brPos, "v-flush", tcAwRb(k), "actions flush action "+k,
			tcAwPre("tc actions add action "+one+" index 1", "tc actions add action "+one+" index 2"))
	}

	// pedit: raw offsets, every command, every layered field.
	p := func(kind brKind, fix, words string) { a(kind, fix, "pedit", words) }
	p(brPos, "ped", "pedit munge offset 0 u8 set 0x1 index 1")
	p(brPos, "ped", "pedit munge offset 1 u8 set 0x1 index 1")
	p(brPos, "ped", "pedit munge offset 3 u8 set 0x1 index 1")
	p(brPos, "ped", "pedit munge offset 2 u16 set 0x1 index 1")
	p(brPos, "ped", "pedit munge offset 12 u16 set 0x0800 retain 0xff00 index 1")
	p(brPos, "ped", "pedit munge offset 12 u32 at 0 f 2 set 0x1 index 1")
	p(brPos, "ped", "pedit munge offset 12 u32 clear index 1")
	p(brPos, "ped", "pedit munge offset 12 u32 invert index 1")
	p(brPos, "ped", "pedit munge offset 12 u32 preserve index 1")
	p(brPos, "ped", "pedit munge offset 12 u32 set 0x1 drop index 1")
	p(brPos, "ped", "pedit munge offset 12 u32 set 0x1 munge offset 16 u32 set 0x2 pipe index 1")
	p(brPos, "ped", "pedit ex munge offset 12 u32 add 1 index 1")
	for _, f := range []string{"src set 10.0.0.1", "dst set 10.0.0.2", "tos set 0x10", "dsfield set 0x10", "ihl set 5",
		"ttl set 64", "protocol set 17", "precedence set 0x20", "nofrag set 0", "firstfrag set 0", "ce set 0x80",
		"df set 0x40", "mf set 0x20", "dport set 80", "sport set 53", "icmp_type set 8"} {
		p(brPos, "ped-ip", "pedit munge ip "+f+" index 1")
	}
	for _, f := range []string{"ip src set 10.0.0.1", "ip ttl decrement", "ip ttl add 1", "ip tos set 0x10 retain 0xf0",
		"ip6 src set 2001:db8::1", "ip6 dst set 2001:db8::2", "ip6 flow_lbl set 0x12345", "ip6 payload_len set 100",
		"ip6 nexthdr set 6", "ip6 hoplimit set 64", "ip6 hoplimit decrement", "ip6 traffic_class set 0x10",
		"tcp sport set 80", "tcp dport set 443", "tcp flags set 0x02", "udp sport set 53", "udp dport set 67",
		"eth dst set 02:00:00:00:00:09", "eth src set 02:00:00:00:00:0a", "eth type set 0x0800"} {
		p(brPos, "ped-ex", "pedit ex munge "+f+" index 1")
	}
	p(brPos, "ped-ex", "pedit ex munge ip ttl set 10 munge ip6 hoplimit set 10 munge tcp dport set 80 munge eth type set 0x86dd index 1")
	p(brBoundary, "ped", "pedit munge ip ttl set 255 index 1")
	p(brBoundary, "ped", "pedit munge ip dport set 65535 index 1")
	p(brBoundary, "w220", "pedit"+tcA2Keys(128)+" index 1")
	p(brCorner, "w216-at", "pedit munge offset 12 u32 at 4 0xff 24 set 1 index 1")
	p(brCorner, "w217", "pedit munge offset 12 u32 at 0x4 10 2 set 1 index 1")
	p(brCorner, "w223", "pedit ex munge eth dst invert index 1")
	p(brCorner, "w223-ip6", "pedit ex munge ip6 dst invert index 1")
	p(brCorner, "w224", "pedit munge offset 12 u32 preserve retain 0xff index 1")
	p(brCorner, "w224-set", "pedit munge offset 12 u32 set 0x1234 retain 0xff index 1")
	p(brCorner, "w227", "pedit munge offset 12 u32 a 0 f 0 set 1 index 1")
	p(brCorner, "w227-u", "pedit munge offset 12 u set 1 index 1")
	p(brCorner, "w227-u1", "pedit munge offset 12 u1 set 1 index 1")
	p(brCorner, "w232-junk", "pedit ex munge eth dst set 02:00:00:00:00:01junk index 1")
	p(brCorner, "w233", "pedit munge ip src set 10.0.0.1/8 index 1")
	p(brCorner, "w233-legacy", "pedit munge ip src set 010.1 index 1")
	p(brCorner, "w233-any", "pedit munge ip dst set any index 1")
	p(brCorner, "w234", "pedit ex munge ip6 src set any index 1")
	p(brCorner, "w234-len", "pedit ex munge ip6 src set 2001:db8::1/64 index 1")
	p(brCorner, "w235", "pedit munge offset -4 u32 set 1 index 1")
	p(brCorner, "w236", "pedit munge ip icmp_code set 3 index 1")
	p(brCorner, "w237-d", "pedit munge ip d set 1 index 1")
	p(brCorner, "w237-p", "pedit munge ip p set 1 index 1")
	p(brCorner, "w238", "pedit ex munge ip6 flow_lbl set 0xfffff index 1")
	p(brCorner, "w243", "pedit munge ip ttl set 1 index 5 pipe")
	p(brCorner, "w249", "pedit ex munge ip6 src add ::1 index 1")
	p(brCorner, "w249-eth", "pedit ex munge eth dst add 00:00:00:00:00:01 index 1")

	// tunnel_key.
	tk := func(kind brKind, fix, words string) { a(kind, fix, "tunnel_key", words) }
	const tkSet = "tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 "
	tk(brPos, "tk", tkSet+"id 7 dst_port 4789 tos 0x10 ttl 64 index 1")
	tk(brPos, "tk", "tunnel_key set src_ip 2001:db8::1 dst_ip 2001:db8::2 id 8 dst_port 6081 index 1")
	tk(brPos, "tk", tkSet+"id 7 nocsum nofrag index 1")
	tk(brPos, "tk", tkSet+"id 7 csum index 1")
	tk(brPos, "tk", tkSet+"index 1")
	tk(brPos, "tk", tkSet+"id 7 geneve_opts 0102:80:00880022 index 1")
	tk(brPos, "tk", "tunnel_key set src_ip 2001:db8::1 dst_ip 2001:db8::2 id 8 geneve_opts 0102:80:00880022,0103:81:00a000b0,0104:82:0011223344556677 index 1")
	tk(brPos, "tk", tkSet+"id 9 vxlan_opts 4660 index 1")
	tk(brPos, "tk", tkSet+"id 10 erspan_opts 1:12:0:0 index 1")
	tk(brPos, "tk", tkSet+"id 11 erspan_opts 2:0:1:7 index 1")
	tk(brPos, "tk", "tunnel_key unset drop index 1")
	tk(brPos, "tk", tkSet+"id 7 pipe index 1")
	tk(brBoundary, "tk", tkSet+"id 7 tos 255 ttl 255 index 1")
	tk(brBoundary, "tk", tkSet+"id 4294967295 dst_port 65535 index 1")
	tk(brCorner, "w255", "tunnel_key s src_ip 10.0.0.1 d 10.0.0.2 i 7 t 1 n index 1")
	tk(brCorner, "w257", tkSet+"id 7 tos 1a ttl 010 index 1")
	tk(brCorner, "w259-8", tkSet+"id 7 geneve_opts 0102:80:00112233 index 1")
	tk(brCorner, "w262", tkSet+"id 7 geneve_opts 0102:80:00880022 vxlan_opts 4660 index 1")
	tk(brCorner, "w263", "tunnel_key unset src_ip 10.0.0.1 dst_ip 10.0.0.2 nocsum index 1")
	tk(brCorner, "w264", "tunnel_key unset index 5 pipe")

	// ife.
	fe := func(kind brKind, fix, words string) { a(kind, fix, "ife", words) }
	fe(brPos, "w274", "ife encode type 0xED3E dst 02:00:00:00:00:01 src 02:00:00:00:00:02 use mark 7 index 1") // TYPE in host order
	fe(brPos, "w275", "ife encode allow mark allow prio allow tcindex index 1")                                // tc_ife's padding
	fe(brPos, "ife", "ife encode use prio 5 use tcindex 3 index 1")
	fe(brPos, "ife", "ife decode index 1")
	fe(brPos, "ife", "ife encode allow mark drop index 1")
	fe(brBoundary, "ife", "ife encode use mark 4294967295 use tcindex 65535 index 1")
	fe(brCorner, "w267", "ife index 5")
	fe(brCorner, "w269", "ife ife i decode index 1")
	fe(brCorner, "w270", "ife e a mark ds 02:00:00:00:00:01 t 0x1234 index 1")
	fe(brCorner, "w270-last", "ife encode decode index 1")
	fe(brCorner, "w271", "ife encode use mark 0 index 1")
	fe(brCorner, "w271-order", "ife encode use tcindex 1 use mark 2 allow prio index 1")
	fe(brCorner, "w271-over", "ife encode allow mark use mark 9 index 1")
	fe(brCorner, "w272", "ife encode use mark 010 index 0x5")
	fe(brCorner, "w273", "ife decode dst 02:00:00:00:00:01 type 0x1234 allow mark index 1")
	fe(brCorner, "w196-ife", "ife encode dst 02:00:00:00:00:01junk allow mark index 1")
	fe(brCorner, "w196-ife-x", "ife encode dst 0x2:1aa:00:00:00:01 allow mark index 1")

	// ct.
	c := func(kind brKind, fix, words string) { a(kind, fix, "ct", words) }
	c(brPos, "ct", "ct index 1")
	c(brPos, "ct", "ct commit force index 1")
	c(brPos, "ct", "ct clear index 1")
	c(brPos, "ct", "ct zone 5 index 1")
	c(brPos, "ct", "ct commit zone 404 mark 0x42/0xf0 label 12312300000000000000000000000001/ffffffff000000000000000000000001 index 1")
	c(brPos, "ct", "ct commit mark 5 index 1")
	c(brPos, "ct", "ct commit label 0102 index 1")
	c(brPos, "ct", "ct commit nat src addr 10.0.0.1-10.0.0.9 port 1000-2000 index 1")
	c(brPos, "ct", "ct commit nat dst addr 10.0.0.1 port 80 index 1")
	c(brPos, "ct", "ct commit nat dst addr 2001:db8::1 index 1")
	c(brPos, "ct", "ct commit nat src addr 2001:db8::1-2001:db8::9 port 80-90 index 1")
	c(brPos, "ct", "ct nat index 1")
	c(brPos, "ct", "ct nat zone 3 index 1")
	c(brPos, "ct", "ct commit helper ipv4-tcp-ftp index 1")
	c(brPos, "ct", "ct commit helper ipv6-tcp-ftp index 1")
	c(brPos, "ct", "ct commit index 1 drop")
	c(brBoundary, "ct", "ct zone 65535 index 1")
	c(brBoundary, "w285-32", "ct commit label 0123456789abcdef0123456789abcdef index 1")
	c(brBoundary, "w280-62", "ct commit nat src addr "+tcA2Nat62+" index 1")
	c(brCorner, "w280", "ct commit nat src addr "+tcA2Nat63+" index 1") // unterminated: gotc refuses by name
	c(brCorner, "w281", "ct commit nat src addr 10.0.0.1 index 1")
	c(brCorner, "w282", "ct commit nat src addr 10.0.0.1 port 2000-1000 index 1")
	c(brCorner, "w284", "ct commit helper ipv4-6-ftp index 1")
	c(brCorner, "w287-odd", "ct commit label 00g index 1")
	c(brCorner, "w287-0", "ct commit label 0 index 1")
	c(brCorner, "w289", "ct clear zone 5 mark 1 index 1")
	c(brCorner, "w289-force", "ct force index 1")
	c(brCorner, "w290", "ct zone 010 index 1")
	c(brCorner, "w292", "ct co z 5 m 1 index 1")
	c(brCorner, "w292-c", "ct c index 1")

	// gate.
	g := func(kind brKind, fix, words string) { a(kind, fix, "gate", words) }
	g(brPos, "gate", "gate priority 2 clockid CLOCK_TAI base-time 200000000000ns cycle-time 300000000ns cycle-time-ext 1000ns"+
		" sched-entry open 100000000ns 3 8000 sched-entry close 100000000ns -1 -1 sched-entry open 100000000ns 1 -1 index 1")
	g(brPos, "gate", "gate sched-entry close 100000000ns index 1")
	g(brPos, "gate", "gate sched-entry open 1ms index 1")
	g(brPos, "gate", "gate sched-entry open 1us -1 -1 index 1")
	g(brPos, "gate", "gate sched-entry open 1000000 3 8k index 1")
	for _, ck := range []string{"CLOCK_TAI", "CLOCK_REALTIME", "CLOCK_MONOTONIC", "CLOCK_BOOTTIME", "tai", "clock_boottime"} {
		g(brPos, "gate-clk", "gate clockid "+ck+" sched-entry open 1000000 -1 -1 index 1")
	}
	g(brPos, "gate", "gate base-time 1 cycle-time 2000000 sched-entry open 1000000 -1 -1 sched-entry close 1000000 index 1")
	g(brPos, "gate", "gate flags 1 sched-entry open 1000000 -1 -1 index 1")
	g(brPos, "gate", "gate sched-entry open 1000000 -1 -1 index 1 drop")
	g(brBoundary, "gate", "gate sched-entry open 4294967295 -1 -1 index 1")
	g(brBoundary, "gate", "gate sched-entry open 4294967295ns -1 -1 index 1")
	g(brBoundary, "gate", "gate sched-entry open 1000 2147483647 2147483647 index 1")
	g(brBoundary, "w293-30", "gate"+tcA2Entries(30)+" index 1")
	g(brCorner, "w293-31", "gate"+tcA2Entries(31)+" index 1")
	g(brCorner, "w293-40", "gate"+tcA2Entries(40)+" index 1")
	g(brCorner, "w293-close", "gate"+strings.Repeat(" sched-entry close 1000", 36)+" index 1")
	// W294 has no row: a numeric ipv followed by a word that isn't a
	// size reads get_size's uninitialised sz64, a stack value that
	// changes from run to run (three runs sent 0x33874a91, 0x4c352a91
	// and 0x7fec5a91, or refused it as "maxoctets" too large). gotc
	// refuses it by name; its unit test pins that.
	g(brCorner, "w295", "gate sched-entry open 1ms 1 1.5 index 1")
	g(brCorner, "w295-0kb", "gate sched-entry open 1ms 1 0kb index 1")
	g(brCorner, "w296", "gate priority 0x2 sched-entry open 0x10 0x3 0x10 index 1")
	g(brCorner, "w296-time", "gate base-time 0x10 cycle-time 1.5 sched-entry open 1000000 -1 -1 index 1")
	// UB casts tc sends and the kernel accepts; gotc refuses them by name.
	g(brCorner, "w297-inf", "gate base-time inf sched-entry open 1000000 -1 -1 index 1")
	g(brCorner, "w297-nan", "gate base-time nan sched-entry open 1000000 -1 -1 index 1")
	g(brCorner, "w297-big", "gate cycle-time 1e30 sched-entry open 1000000 -1 -1 index 1")
	g(brCorner, "w297-frac", "gate base-time 1.9ns sched-entry open 1000000 -1 -1 index 1")
	g(brCorner, "w298", "gate base-time -1 sched-entry open 1000000 -1 -1 index 1")
	g(brCorner, "w299", "gate priority -1 flags 0 base-time 0 cycle-time 0 sched-entry open 1000000 -1 -1 index 1")
	g(brCorner, "w302", "gate p 2 c 2000000 sched-entry open 1000000 -1 -1 index 1")
	g(brCorner, "w304", "gate sched-entry close 1000000 3 8000 index 1")
	g(brCorner, "w306", "gate cycle-time 1000 sched-entry open 1000000 -1 -1 sched-entry open 1000000 -1 -1 index 1")

	// bpf: the action.
	b := func(kind brKind, fix, words string) { a(kind, fix, "bpf", words) }
	b(brPos, "bpf", "bpf bytecode '"+tcA2Prog+"' index 1")
	b(brPos, "bpf", "bpf bc '1,6 0 0 0' index 1")
	b(brPos, "bpf", "bpf run bytecode '1,6 0 0 0' index 1")
	b(brPos, "bpf", "bpf bytecode '1,6 0 0 0' drop index 1")
	b(brPos, "bpf", "bpf bytecode '1,6 0 0 0,' index 1")
	af(brPos, "bpf-file", "bpf", "bpf bytecode-file bpf.txt index 1", tcA2File("4\n40 0 0 12\n21 0 1 2048\n6 0 0 262144\n6 0 0 0\n"))
	af(brPos, "bpf-file", "bpf", "bpf bcf bpf.txt index 1", tcA2File("1,6 0 0 0"))
	af(brPos, "bpf-file", "bpf", "bpf bytecode-file bpf.txt index 1", tcA2File("2,\t6  0 0 0\n\n6 0 0 1\n"))
	af(brCorner, "w311-dash", "bpf", "bpf bytecode-file - index 1", "printf '1,6 0 0 0' > ./-")
	af(brBoundary, "w307-2038", "bpf", "bpf bytecode-file bpf.txt index 1", tcA2FileN(2038, 2038))
	b(brCorner, "w308", "bpf bytecode '65537,6 0 0 0' index 1")
	b(brCorner, "w309", "bpf bytecode '1,6 0 0 0xffff' index 1")
	b(brCorner, "w309-wrap", "bpf bytecode '1,65542 256 0 4294967296' index 1")
	b(brCorner, "w314", "bpf b '1,6 0 0 0' index 1")

	// Inside filters: a matchall carrying each kind.
	for _, k := range tcA2Kinds {
		add(brPos, "f-"+k, tcFwRbE, tcFwM+"action "+tcA2One[k], base)
	}
	add(brPos, "f-list", tcFwRbE, tcFwM+"action pedit ex munge ip ttl add 1 action ct commit zone 3"+
		" action gate sched-entry open 1ms action tunnel_key unset action ife decode action bpf bytecode '1,6 0 0 0'", base)
	add(brPos, "f-bind", tcFwRbE, tcFwM+"action ct index 1", tcAwPre("tc actions add action ct commit index 1"))
	add(brCorner, "w242-bind", tcFwRbE, tcFwM+"action pedit index 1", tcAwPre("tc actions add action "+tcA2One["pedit"]+" index 1"))
	add(brCorner, "w305-bind", tcFwRbE, tcFwM+"action gate index 1", tcAwPre("tc actions add action "+tcA2One["gate"]+" index 1"))
	add(brCorner, "w312-bind", tcFwRbE, tcFwM+"action bpf index 1", tcAwPre("tc actions add action "+tcA2One["bpf"]+" index 1"))
	add(brCorner, "w248-2", tcFwRbE, tcFwM+"action pedit ex"+tcA2Keys(128)+" action pedit ex"+tcA2Keys(128), base)

	// The bpf filter.
	const fb = tcFwI + "pref 1 protocol ip handle 1 bpf "
	madeF := tcAwPre("tc " + fb + "bytecode '1,6 0 0 0' classid 1:1")
	add(brPos, "fb", tcFwRbI, fb+"bytecode '"+tcA2Prog+"' classid 1:1", base)
	add(brPos, "fb", tcFwRbI, fb+"bytecode '1,6 0 0 0' da skip_hw", base)
	add(brPos, "fb", tcFwRbI, fb+"bytecode '1,6 0 0 4294967295' action gact pass", base)
	add(brPos, "fb", tcFwRbI, fb+"bytecode '1,6 0 0 4294967295' police rate 1mbit burst 10k drop", base)
	add(brPos, "fb", tcFwRbI, fb+"run bytecode '1,6 0 0 0' flowid 1:2", base)
	add(brPos, "fb", tcFwRbI, fb+"bc '1,6 0 0 0' direct-action", base)
	add(brPos, "fb", tcFwRbI, fb+"flowid 1:1 bytecode '1,6 0 0 0'", base)
	add(brPos, "fb", tcFwRbI, fb+"bytecode '1,6 0 0 0' action pedit ex munge ip ttl add 1 action ct commit", base)
	add(brPos, "fb-file", tcFwRbI, fb+"bytecode-file bpf.txt classid 1:1", tcAwPre(tcA2File(tcA2Prog)))
	add(brPos, "fb-v", tcFwRbI, strings.Replace(fb, "filter add", "filter change", 1)+"bytecode '1,6 0 0 1' classid 1:2", madeF)
	add(brPos, "fb-v", tcFwRbI, strings.Replace(fb, "filter add", "filter replace", 1)+"bytecode '1,6 0 0 1' classid 1:2", madeF)
	add(brPos, "fb-v", tcFwRbI, strings.Replace(fb, "filter add", "filter replace", 1)+"bytecode '1,6 0 0 1'", base)
	add(brPos, "fb-v", tcFwRbI, "filter delete dev d0 ingress pref 1 protocol ip handle 1 bpf", madeF)
	add(brPos, "fb-p", tcFwRbP, tcFwP+"pref 1 protocol ip handle 7 bpf bytecode '1,6 0 0 0' classid 1:2", base)
	add(brCorner, "w317", tcFwRbI, fb+"classid 1:1 bytecode '1,6 0 0 0' classid 1:2 da action gact pass", base)
	add(brCorner, "w318", tcFwRbI, fb+"bytecode '1,6 0 0 0' s f 1:1", base)

	// Batches: NULs tc writes into a line buffer, which a later simple's
	// 32-byte copy shows (W189); the exits that end a -force batch; and
	// bytecode-file in a batch.
	batch := func(kind brKind, fix, name string, r readback, pre []string, lines ...string) {
		cmds = append(cmds, bb(kind, fix, name, "", false, batchFile(lines...), pre))
		rb[cmds[len(cmds)-1].Name] = []readback{r}
	}
	batch(brCorner, "w232-batch", "eth-colons", tcAwRb("simple"), base,
		"actions add action pedit ex munge eth dst set 02:00:00:00:00:01 index 1",
		"actions add action simple sdata x")
	batch(brCorner, "w265-batch", "strtok", tcAwRb("simple"), base,
		"actions add action tunnel_key geneve_opts 0102:80:00880022,0103:81:00a000b0 set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 1 index 1",
		"actions add action simple sdata x")
	batch(brCorner, "w291-batch", "slash", tcAwRb("simple"), base,
		"actions add action ct commit mark 0x1/0xff label 01/ff index 1",
		"actions add action simple sdata x")
	batch(brPos, "bpf-batch", "file", tcFwRbI, tcAwPre(tcA2File("1,6 0 0 0")),
		"actions add action bpf bytecode-file bpf.txt index 1",
		"filter add dev d0 ingress pref 1 protocol ip handle 1 bpf bytecode-file bpf.txt action bpf index 1")

	// The refusals.
	ack255 := expect{RC: intp(255), RefusedBy: refAckThenFail}
	ack1 := expect{RC: intp(1), RefusedBy: refAckThenFail}
	tool1 := expect{RC: intp(1), RefusedBy: refIproute2}
	k := func(errno string) expect { return expect{RC: intp(255), Errno: errno, RefusedBy: refKernel} }
	kf := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	aB := func(fix, words string, exp expect, why string) badValue {
		return brBad(fix, "actions add action "+words, base, exp, why)
	}
	fB := func(fix, words string, exp expect, why string) badValue {
		return brBad(fix, fb+words, base, exp, why)
	}
	bad := []badValue{
		// pedit.
		aB("w191-ped", "pedit", tcTool, "a bare pedit: NEXT_ARG (W246)"),
		aB("w216", "pedit munge offset 12 u32 at 0 offmask f shift 0 set 1 index 1", tcTool,
			"the man page's at form: Bad pedit construct (12) (W216)"),
		aB("w218", "pedit munge offset 2 u32 set 1", tcTool, "a failed pack at the end of the line: Bad pedit construct ((null)) (W218)"),
		aB("w218-idx", "pedit munge offset 2 u32 set 1 index 1", tcTool, "the same with index after: (index) (W218)"),
		aB("w219", "pedit munge ip foo set 1 index 1", tcTool, "bad pedit parsing, then Bad pedit construct (ip) (W219)"),
		aB("w220-129", "pedit"+tcA2Keys(129)+" index 1", tcTool, "key 129: pack_key returns -1 with no message of its own (W220)"),
		aB("w221", "pedit munge ip ttl set 256 index 1", tcTool, "pack_key8 bad value (val 100 mask 0 (W221)"),
		aB("w221-16", "pedit munge ip dport set 65536 index 1", tcTool, "pack_key16 bad value (W221)"),
		aB("w222", "pedit ex munge eth dst preserve index 1", tcTool, "retain is not supported for fields longer the 32 bits (W222)"),
		aB("w222-ip6", "pedit ex munge ip6 src set ::1 retain 0xff index 1", tcTool, "the same for ip6 (W222)"),
		aB("w225", "pedit munge ip ttl set 5 r", tcTool, "r is retain: NEXT_ARG (W225)"),
		aB("w226", "pedit munge ip ttl set 5 p", tcTool, "p is pedit: NEXT_ARG (W226)"),
		aB("w228", "pedit help", tcTool, "the usage, exit(-1) (W228)"),
		aB("w229", "pedit munge ip ttl add 1 index 1", tcTool, "Non extended mode. only 'set' command is supported (W229)"),
		aB("w229-dec", "pedit munge ip ttl decrement index 1", tcTool, "decrement without ex (W229)"),
		aB("w230", "pedit munge foo bar index 1", tcTool, "Unknown action  hence option \"bar\" is unparsable (W230)"),
		aB("w230-end", "pedit munge foo", tcTool, "an unknown kind at the end of the line: NEXT_ARG (W230)"),
		aB("w231", "pedit munge abcdefghijklmnopq bar index 1", tcTool, "a 17-byte kind: k[16] unterminated (W231)"),
		aB("w232", "pedit ex munge eth dst set aa index 1", tcTool, "one MAC group (W232)"),
		aB("w232-p4", "pedit ex munge eth dst set 1.2.3.4 index 1", tcTool, "a dotted MAC is 4 bytes (W232)"),
		aB("w232-long", "pedit ex munge eth dst set 02:00:00:00:00:01:02 index 1", tcTool, "seven MAC groups (W232)"),
		aB("w232-bad", "pedit ex munge eth dst set zz:00:00:00:00:01 index 1", tcTool, "a bad group (W232)"),
		aB("w239", "pedit munge icmp type set 1 index 1", tcTool, "icmp always fails (W239)"),
		aB("w240-ip6", "pedit munge ip6 src set ::1 index 1", tcTool, "ip6 without ex (W240)"),
		aB("w240-tcp", "pedit munge tcp dport set 80 index 1", tcTool, "tcp without ex (W240)"),
		aB("w240-udp", "pedit munge udp sport set 53 index 1", tcTool, "udp without ex (W240)"),
		aB("w240-eth", "pedit munge eth type set 0x800 index 1", tcTool, "eth without ex (W240)"),
		aB("w240-sport", "pedit ex munge ip sport set 1 index 1", tcTool, "ip sport with ex (W240)"),
		aB("w240-icmp", "pedit ex munge ip icmp_type set 1 index 1", tcTool, "ip icmp_type with ex (W240)"),
		aB("w241", "pedit pedit ex munge ip ttl set 1 index 1", tcTool, "'ex' must be before first 'munge' (W241)"),
		aB("w242", "pedit pipe index 1", k("EINVAL"), "no keys on a create (W242)"),
		aB("w242-ex", "pedit ex pipe index 1", k("EINVAL"), "no keys with ex: an empty KEYS_EX (W242)"),
		aB("w244", "pedit munge ip ttl set 1 goto chain x index 1", tcTool, "Illegal \"chain index\" twice (W244)"),
		aB("w245", "pedit munge ip ttl set 1 foo index 1", tcTool, "an unknown word becomes the next kind (W245)"),
		aB("w246", "pedit munge ip src", tcTool, "a bare ip src: -1, Bad pedit construct (W246)"),
		aB("w246-set", "pedit munge ip src set", tcTool, "set with no value: NEXT_ARG (W246)"),
		aB("w247", "pedit munge ip ttl set 1 index 0x5", tcTool, "Pedit: Illegal \"index\" (W247)"),
		aB("ped-off", "pedit munge offset 13 u32 set 1 index 1", tcTool, "pack_key32: 32 bit offsets must begin in 32bit boundaries"),
		aB("ped-off16", "pedit munge offset 3 u16 set 1 index 1", tcTool, "pack_key16 bad index value 3"),
		aB("ped-offzz", "pedit munge offset zz u32 set 1 index 1", tcTool, "an unparsable offset: Bad pedit construct (zz)"),
		aB("ped-u64", "pedit munge offset 12 u64 set 1 index 1", tcTool, "no such width"),
		aB("ped-dec", "pedit ex munge ip tos decrement index 1", tcTool, "decrement command is not supported for this field"),
		aB("ped-cmd", "pedit munge offset 12 u32 bogus index 1", tcTool, "no such command"),
		aB("ped-nomunge", "pedit offset 12 u32 set 1 index 1", tcTool, "offset is the next kind after an empty pedit"),
		// tunnel_key.
		aB("w250", "tunnel_key set src_ip bogus dst_ip 10.0.0.2 id 1 index 1", tool1,
			"get_addr's message and exit(1); Illegal \"src_ip\" can't be reached (W250)"),
		aB("w251", "tunnel_key set src_ip any dst_ip 10.0.0.2 id 1 index 1", k("ERANGE"), "a 0-byte IPV6_SRC (W251)"),
		aB("w252", "tunnel_key set src_ip 10.0.0.1 dst_ip 2001:db8::2 id 1 index 1", k("EINVAL"), "mixed families (W252)"),
		aB("w253", "tunnel_key src_ip 10.0.0.1 dst_ip 10.0.0.2 id 1 index 1", k("EINVAL"), "t_action 0: Unknown tunnel key action (W253)"),
		aB("w254", "tunnel_key", tcTool, "a bare tunnel_key: NEXT_ARG (W254)"),
		aB("w256-id", tkSet+"id 0x7 index 1", tcTool, "Illegal \"id\" (W256)"),
		aB("w256-port", tkSet+"id 7 dst_port 0x12b5 index 1", tcTool, "Illegal \"dst port\" (W256)"),
		aB("w256-index", tkSet+"id 7 index 0x1", tcTool, "tunnel_key: Illegal \"index\" (W256)"),
		aB("w258", tkSet+"id 7 geneve_opts 0102::01020304 index 1", tcTool, "strtok merges the empty field: Illegal \"geneve_opts\" (W258)"),
		aB("w258-nodata", tkSet+"id 7 geneve_opts 0102:80 index 1", k("EINVAL"), "no DATA (W258)"),
		aB("w259-1", tkSet+"id 7 geneve_opts 0102:80:0 index 1", k("ERANGE"), "1 hex char is 0 bytes of DATA: less than 4 bytes long (W259)"),
		aB("w259-7", tkSet+"id 7 geneve_opts 0102:80:0011223 index 1", k("ERANGE"), "7 hex chars are 3 bytes: the odd nibble is dropped (W259)"),
		aB("w261", tkSet+"id 7 erspan_opts 2::1:16 index 1", k("EINVAL"), "strtok shifts the fields: Missing tunnel key erspan option dir or hwid (W261)"),
		aB("w260", tkSet+"id 7 geneve_opts '' index 1", k("EINVAL"), "an empty ENC_OPTS (W260)"),
		aB("w266", "tunnel_key set set src_ip 10.0.0.1 dst_ip 10.0.0.2 index 1", tcTool, "unexpected \"set\" - action already specified (W266)"),
		aB("tk-noaddr", "tunnel_key set id 1 index 1", tcTool, "set needs tunnel_key parameters"),
		aB("tk-tos", tkSet+"id 7 tos 256 index 1", tcTool, "Illegal \"tos\""),
		aB("tk-vx", tkSet+"id 7 vxlan_opts zz index 1", tcTool, "Illegal \"vxlan_opts\""),
		aB("tk-er", tkSet+"id 7 erspan_opts 1:2:3:4:5 index 1", tcTool, "Illegal \"erspan_opts\""),
		aB("tk-help", "tunnel_key help", tcTool, "the usage, exit(-1)"),
		aB("tk-tail", tkSet+"id", tcTool, "id with no value: NEXT_ARG"),
		// ife.
		aB("w268", "ife pipe", tcTool, "IFE requires decode/encode specified, usage, exit(-1) (W268)"),
		aB("w269-end", "ife decode ife", tcTool, "ife at the end of the line: NEXT_ARG (W269)"),
		aB("w191-ife", "ife", tcTool, "a bare ife (W269)"),
		aB("ife-allow", "ife encode allow foo index 1", tcTool, "Illegal meta define, exit(-1)"),
		aB("ife-use", "ife encode use mark zz index 1", tcTool, "ife mark val is invalid"),
		aB("ife-use-kind", "ife encode use foo 1 index 1", tcTool, "Illegal meta use type"),
		aB("ife-tcindex", "ife encode use tcindex 65536 index 1", tcTool, "ife tcindex val is invalid"),
		aB("ife-type", "ife encode type zz index 1", tcTool, "ife type is invalid"),
		aB("ife-mac", "ife encode dst zz index 1", tcTool, "Invalid mac address"),
		aB("ife-index", "ife encode allow mark index zz", tcTool, "ife: Illegal \"index\""),
		aB("ife-help", "ife help", tcTool, "the usage, exit(-1)"),
		// ct.
		aB("w276", "ct commit nat src addr 1.1.1.1", tcTool, "nat's range as the last words: NEXT_ARG (W276)"),
		aB("w277", "ct nat", tcTool, "nat as the last word: NEXT_ARG (W277)"),
		aB("w278", "ct commit nat src foo index 1", tcTool, "no addr: the usage, exit(-1) (W278)"),
		aB("w279", "ct commit nat src addr bogus index 1", tool1, "get_addr's message, exit(1) (W279)"),
		aB("w279-fam", "ct commit nat src addr 10.0.0.1-2001:db8::1 index 1", tool1, "the second address takes the first's family (W279)"),
		aB("w281-any", "ct commit nat src addr any index 1", k("ERANGE"), "a 0-byte IPV6_MIN (W281)"),
		aB("w282", "ct commit nat src addr 10.0.0.1 port 80- index 1", tcTool, "ct: Illegal nat port range (W282)"),
		aB("w282-hex", "ct commit nat src addr 10.0.0.1 port 0x50 index 1", tcTool, "ports are base 10 (W282)"),
		aB("w283", "ct commit helper ipv4-udp-netbios-ns index 1", k("EINVAL"), "%[^-] keeps 3 fields: netbios, no such helper (W283)"),
		aB("w283-long", "ct commit helper ipv4-tcp-abcdefghijklmnopqrstuv index 1", k("ERANGE"), "a 22-byte name, past the kernel's 16 (W283)"),
		aB("w284-hex", "ct commit helper ipv4-0x6-ftp index 1", tcTool, "ct: Illegal \"helper\" (W284)"),
		aB("w285", "ct commit label 0123456789abcdef0123456789abcdef01 index 1", tcTool, "label too long, exit(-1) (W285)"),
		aB("w285-mask", "ct commit label 01/0123456789abcdef0123456789abcdef01 index 1", tcTool, "mask too long, named as the label (W285)"),
		aB("w286", "ct commit label zz index 1", tcTool, "ct: labels must be a hex string, then a blank line (W286)"),
		aB("w288", "ct commit pipe index 5", k("ENOENT"), "index after control is the next kind: Failed to load TC action module (W288)"),
		aB("w290-mask", "ct zone 5/1 index 1", tcTool, "zone takes no mask: ct: Illegal \"zone\" (W290)"),
		aB("w292-h", "ct h", tcTool, "h is help: the usage, exit(-1) (W292)"),
		aB("ct-clear", "ct clear commit index 1", tcTool, "ct: clear can only be used alone"),
		aB("ct-both", "ct commit nat src addr 1.1.1.1 nat dst addr 2.2.2.2 index 1", tcTool, "ct: src and dst nat can't be used together"),
		aB("ct-natonly", "ct commit nat index 1", tcTool, "ct: commit and nat must set src or dst"),
		aB("ct-nocommit", "ct nat src addr 1.1.1.1 index 1", tcTool, "ct: src or dst is only valid if commit is set"),
		aB("ct-mark", "ct commit mark zz index 1", tcTool, "ct: Illegal \"mark\""),
		aB("ct-index", "ct index 0x5", tcTool, "ct: Illegal \"index\""),
		aB("ct-helper", "ct commit helper ipv5-tcp-ftp index 1", tcTool, "an unknown family"),
		aB("ct-help", "ct help", tcTool, "the usage, exit(-1)"),
		// gate.
		aB("w191-gate", "gate", tcTool, "a bare gate: NEXT_ARG"),
		aB("w295-big", "gate sched-entry open 1ms 1 2147483648 index 1", tcTool, "\"maxoctets\" is too large"),
		aB("w296-index", "gate sched-entry open 1000000 -1 -1 index 0x1", tcTool, "index is base 10: invarg, exit(-1) (W296)"),
		aB("w297-half", "gate sched-entry open 0.5 -1 -1 index 1", k("EINVAL"), "interval 0.5 is 0 (W297)"),
		aB("w298-ms", "gate base-time -1ms sched-entry open 1000000 -1 -1 index 1", tcTool, "a negative time with a unit: invarg (W298)"),
		aB("w300", "gate sched-entry opn 1ms index 1", tcTool, "the entry usage and \"sched-entry\" is incomplete (W300)"),
		aB("w300-end", "gate sched-entry", tcTool, "sched-entry at the end (W300)"),
		aB("w300-state", "gate sched-entry open", tcTool, "no interval (W300)"),
		aB("w300-int", "gate sched-entry open zz index 1", tcTool, "a bad interval (W300)"),
		aB("w301", "gate help", tcTool, "the usage, exit(-1) (W301)"),
		aB("w301-prio", "gate priority zz sched-entry open 1ms index 1", tcTool, "invarg, exit(-1) (W301)"),
		aB("w302-h", "gate h", tcTool, "h is help (W302)"),
		aB("w303", "gate sched-entry open 1000000 -1 -1 pipe index 5", k("ENOENT"), "index after control is the next kind: Failed to load TC action module (W303)"),
		aB("w303-goto", "gate sched-entry open 1000000 -1 -1 goto chain x", tcTool, "Illegal \"chain index\" twice (W303)"),
		aB("w305", "gate index 5", k("EINVAL"), "an empty ENTRY_LIST on create (W305)"),
		aB("gate-big", "gate sched-entry open 4294967296 -1 -1 index 1", tcTool, "\"interval\" is too large"),
		aB("gate-clk", "gate clockid FOO sched-entry open 1ms index 1", tcTool, "an unknown clockid"),
		aB("gate-none", "gate priority 2", tcTool, "gate: must add at least one entry"),
		// bpf: the action.
		aB("w307-2039", "bpf bytecode-file bpf.txt index 1", k("EINVAL"), "2039 instructions: PARMS past 16384, addattr_l ERROR (W307)"),
		aB("w307-2041", "bpf bytecode-file bpf.txt index 1", k("EINVAL"), "2041 instructions: PARMS past 16384 (W307)"),
		aB("w307-2042", "bpf bytecode-file bpf.txt index 1", k("EINVAL"), "2042: OPS_LEN with no OPS (W307)"),
		aB("w307-4097", "bpf bytecode-file bpf.txt index 1", tcTool, "past BPF_MAXINSNS: no message (W307)"),
		aB("w308-space", "bpf bytecode '4 ,6 0 0 0' index 1", tcTool, "the header's separator: -EINVAL with no message (W308)"),
		aB("w308-zero", "bpf bytecode '0,6 0 0 0' index 1", tcTool, "a header of 0 (W308)"),
		aB("w309-hex", "bpf bytecode '1,0x6 0 0 0' index 1", tcTool, "Error at instruction 0! (W309)"),
		aB("w310", "bpf bytecode '1,6 0 0 0, ' index 1", tcTool, "Real program length exceeds encoded length parameter! (W310)"),
		aB("w310-less", "bpf bytecode '2,6 0 0 0' index 1", tcTool, "Parsed program length is less than encoded length parameter! (W310)"),
		aB("w311-blank", "bpf bytecode-file bpf.txt index 1", tcTool, "a leading blank line: no message (W311)"),
		aB("w311-crlf", "bpf bytecode-file bpf.txt index 1", tcTool, "CRLF: no message (W311)"),
		aB("w311-dir", "bpf bytecode-file . index 1", tcTool, "a directory: -E2BIG with no message (W311)"),
		aB("w311-none", "bpf bytecode-file nosuch.txt index 1", tcTool, "Cannot fopen: No such file or directory (W311)"),
		aB("w312-two", "bpf bytecode '1,6 0 0 0' bytecode '1,6 0 0 1' index 1", tcTool, "a second program word is the next kind (W312)"),
		aB("w312-drop", "bpf drop", tcTool, "What mode is \"drop\"? (W312)"),
		aB("w312", "bpf index 5", k("EINVAL"), "index ends the loop: PARMS only on a create (W312)"),
		aB("w313", "bpf", tcTool, "a bare bpf: NEXT_ARG (W313)"),
		aB("w313-help", "bpf help", tcTool, "help returns -1: bad action parsing (W313)"),
		aB("w313-index", "bpf bytecode '1,6 0 0 0' index zz", tcTool, "bpf: Illegal \"index\" (W313)"),
		aB("w314-obj", "bpf o nosuch.o index 1", tcTool, "o is object-file: an eBPF load (W314)"),
		aB("w314-p", "bpf p /sys/fs/bpf/nosuch index 1", tcTool, "p is pinned: bpf(2) (W314)"),
		aB("w314-fd", "bpf f 3 index 1", tcTool, "f is fd: pinned, bpf(2) (W314)"),
		aB("ebpf-obj", "bpf object-file nosuch.o index 1", tcTool, "eBPF object-file: tc's answer, refused by name in gotc"),
		aB("ebpf-pinned", "bpf object-pinned /sys/fs/bpf/nosuch index 1", tcTool, "eBPF object-pinned: bpf(2)"),
		aB("ebpf-run", "bpf run obj nosuch.o index 1", tcTool, "eBPF obj after run"),
		// bpf: the filter.
		fB("w315", "classid 1:1", kf("EINVAL"), "options but no program: OPS_LEN 0 (W315)"),
		brBad("w316", tcFwI+"pref 1 protocol ip handle 1 bpf", base, kf("EINVAL"), "no words: no OPTIONS (W316)"),
		fB("w319", "bytecode '1,6 0 0 0' bogus", ack1, "What is \"bogus\"?, the usage (W319)"),
		fB("w319-flowid", "bytecode '1,6 0 0 0' flowid zz", ack1, "Illegal \"classid\" for flowid (W319)"),
		fB("w319-parse", "bytecode '1,6 0 0'", ack1, "Unable to parse bpf command line (W319)"),
		fB("w320", "bytecode '1,6 0 0 0' skip_hw skip_sw", kf("EINVAL"), "both skip flags (W320)"),
		fB("w320-sw", "bytecode '1,6 0 0 0' skip_sw", kf("ENOTSUP"), "skip_sw on a dummy (W320)"),
		fB("fb-help", "help", ack1, "the filter's usage"),
		fB("fb-obj", "object-file nosuch.o", ack1, "eBPF object-file in a filter: tc's answer"),
		fB("fb-pinned", "pinned /sys/fs/bpf/nosuch", ack1, "eBPF pinned in a filter: bpf(2)"),
		fB("fb-action", "bytecode '1,6 0 0 0' action bogus", ack255, "Bad action type bogus: gact's usage, exit(-1)"),
		fB("fb-ops", "bytecode '1,6 0 0 0,6 0 0 0'", ack1, "an encoded length of 1 with two instructions"),
		brBad("w248", "actions add action pedit ex"+tcA2Keys(128)+" index 1 action pedit ex"+tcA2Keys(128)+
			" index 2 action pedit ex"+tcA2Keys(128)+" index 3", base, k("EINVAL"),
			"three 128-key ex actions pass 16384: the errors are ignored and a malformed nest is sent (W248)"),
		// The batches whose exit ends a -force run.
		bbBad("w268-force", "ife-exit", "-force", false, batchFile(
			"actions add action ife pipe",
			"actions add action gact pass index 2"), base, ack255, "ife's usage exit ends -force (W268)"),
		bbBad("w250-force", "addr-exit", "-force", false, batchFile(
			"actions add action tunnel_key set src_ip bogus dst_ip 10.0.0.2 id 1 index 1",
			"actions add action gact pass index 2"), base, ack1, "get_addr's exit(1) ends -force (W250)"),
		bbBad("ct-force", "return", "-force", false, batchFile(
			"actions add action ct clear commit index 1",
			"actions add action gact pass index 2"), base, ack1, "ct returns -1, so -force carries on"),
	}
	// The bad rows that read bpf.txt carry its pre step.
	files := map[string]string{
		"w307-2039":  tcA2FileN(2039, 2039),
		"w307-2041":  tcA2FileN(2041, 2041),
		"w307-2042":  tcA2FileN(2042, 2042),
		"w307-4097":  tcA2FileN(4097, 4097),
		"w311-blank": tcA2File("\n1\n6 0 0 0\n"),
		"w311-crlf":  tcA2File("1\r\n6 0 0 0\r\n"),
	}
	for i := range bad {
		if f, ok := files[bad[i].Value.Facts["fix"]]; ok {
			bad[i].Value.Pre = tcAwPre(f)
		}
	}
	sp := &space{
		Name: "tcact2write",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  slices.Clone(bad),
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		r := tcBuildMods(tcA2Modules, vals)
		r.Readback = rb[vals[len(vals)-1].Name]
		return r
	}
	return sp
}
