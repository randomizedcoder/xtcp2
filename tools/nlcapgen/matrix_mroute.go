package main

import (
	"fmt"
	"strings"
)

// The multicast routing objects (workbench breadth W2): ip mroute
// (ip/ipmroute.c) and ip mrule (ip/iprule.c with RTNL_FAMILY_IPMR or
// RTNL_FAMILY_IP6MR). Both are named families, as in matrix_rtcfg.go.
//
// The kernel keeps a multicast routing table only while a socket holds
// MRT_INIT (MRT6_INIT for IPv6), and installs a VIF or an MFC entry only
// through that socket's setsockopt, so each mroute row starts a holder: a
// python process in the row's namespace that selects a table (MRT_TABLE),
// takes MRT_INIT, adds a VIF per device and the row's MFC entries, touches
// a ready file and sleeps past the row (mrtHolder). smcrouted would do the
// same, but it is not in the guest. The holder's MFC entries are static
// (MRT_ADD_MFC), so nothing in them ages and the counters stay at zero:
// the dumps are the same on every boot.
//
// Determinism: -s prints each entry's age (RTA_EXPIRES holds the time
// since the entry was last used), so the -s rows' outputs differ between
// boots in that one number; the two-boot comparison masks it.
//
// The leads each row settles are in docs/netlink/upstream/
// iproute2-mroute-mrule.md (MR, MU) and kernel-ipmr-rule-selectors-ignored.md
// (MU2).

// mrtScript is a pre step writing the holder to /run/nlcap-mrt.<ns>.py,
// where <ns> is the namespace's inode, so parallel rows never share a
// file. Its argv: family (4 or 6), table (0 is the default), the devices
// (comma separated, VIF i is the i-th), then each MFC as
// source/group/parent/oif+oif..., then the ready file. No line may hold a
// single quote: printf's arguments are single-quoted.
var mrtScript = "printf '%s\\n' " + strings.Join([]string{
	"'import socket,struct,sys,time'",
	"'v6=sys.argv[1]==\"6\"; t=int(sys.argv[2]); devs=[d for d in sys.argv[3].split(\",\") if d]'",
	"'if v6: s=socket.socket(socket.AF_INET6,socket.SOCK_RAW,socket.IPPROTO_ICMPV6); L=socket.IPPROTO_IPV6'",
	"'else: s=socket.socket(socket.AF_INET,socket.SOCK_RAW,socket.IPPROTO_IGMP); L=socket.IPPROTO_IP'",
	"'if t: s.setsockopt(L,209,struct.pack(\"I\",t))'",
	"'s.setsockopt(L,200,struct.pack(\"i\",1))'",
	"'for i,d in enumerate(devs):'",
	"'    x=socket.if_nametoindex(d)'",
	"'    s.setsockopt(L,202,struct.pack(\"HBBH2xI\",i,0,1,x,0) if v6 else struct.pack(\"HBBIiI\",i,8,1,0,x,0))'",
	"'def sa6(a): return struct.pack(\"HHI16sI\",socket.AF_INET6,0,0,socket.inet_pton(socket.AF_INET6,a),0)'",
	"'for m in sys.argv[4:-1]:'",
	"'    a,g,p,o=m.split(\"/\"); bits=bytearray(32)'",
	"'    for k in [int(n) for n in o.split(\"+\") if n]: bits[k//8 if v6 else k]|=(1<<(k%8)) if v6 else 1'",
	"'    if v6: s.setsockopt(L,204,struct.pack(\"28s28sH2x32s\",sa6(a),sa6(g),int(p),bytes(bits)))'",
	"'    else: s.setsockopt(L,204,struct.pack(\"4s4sH32s2xIIIi\",socket.inet_aton(a),socket.inet_aton(g),int(p),bytes(bits),0,0,0,0))'",
	"'open(sys.argv[-1],\"w\").close()'",
	"'time.sleep(60)'",
}, " ") + " > " + mrtFile("py")

// mrtFile is a per-namespace file under /run.
func mrtFile(ext string) string {
	return "/run/nlcap-mrt.$(readlink /proc/self/ns/net | tr -dc 0-9)." + ext
}

// mrtDevs adds dummies d0..d<n-1>, multicast and up, with no IPv6
// link-local address (addrgenmode none), so nothing they send changes a
// counter.
func mrtDevs(n int) string {
	return fmt.Sprintf("for i in $(seq 0 %d); do ip link add d$i type dummy && ip link set d$i addrgenmode none"+
		" && ip link set d$i multicast on up || exit 1; done", n-1)
}

// mrtHolder starts the holder for family v (4 or 6) in table (0: the
// default) with n VIFs on d0..d<n-1> and the MFC entries, and waits up to
// five seconds for its ready file.
func mrtHolder(v, table, n int, mfcs ...string) string {
	devs := make([]string, n)
	for i := range devs {
		devs[i] = fmt.Sprintf("d%d", i)
	}
	ready := mrtFile("ready")
	return fmt.Sprintf("rm -f %s; setsid python3 %s %d %d %s %s %s </dev/null >/dev/null 2>&1 & "+
		"for i in $(seq 50); do [ -e %s ] && exit 0; sleep 0.1; done; exit 1",
		ready, mrtFile("py"), v, table, strings.Join(devs, ","), strings.Join(mfcs, " "), ready, ready)
}

// The MFC entries the rows use: two IPv4 (S,G) and one IPv6.
var (
	mrtMFC4 = []string{"10.0.0.1/239.1.1.1/0/1+2", "10.0.0.2/239.1.1.2/1/2"}
	mrtMFC6 = []string{"2001:db8::1/ff0e::1/0/1+2"}
)

// mrtRow is one row of family fam.
func mrtRow(fam, id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
	r := row{ID: fam + "/" + id, Desc: desc, Cmd: cmd, Readback: rb, Expect: exp}
	for _, p := range pre {
		r.Pre = append(r.Pre, preStep{Cmd: p})
	}
	return r
}

// mrtPre is the setup of a row with a holder.
func mrtPre(v, table, n int, mfcs ...string) []string {
	return []string{mrtDevs(n), mrtScript, mrtHolder(v, table, n, mfcs...)}
}

// mrouteFamily: ip mroute show in its forms and filters, IPv4 and IPv6,
// and the MR leads.
func mrouteFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	two4 := mrtPre(4, 0, 3, mrtMFC4...)
	one6 := mrtPre(6, 0, 3, mrtMFC6...)
	r := func(id, desc, cmd string, pre []string, exp expect) row {
		return mrtRow("mroute", id, desc, cmd, pre, exp)
	}
	all32 := make([]string, 0, 31)
	for i := 1; i < 32; i++ {
		all32 = append(all32, fmt.Sprint(i))
	}
	return []row{
		// positive
		r("show", "positive: two (S,G) entries in the default table", "ip mroute show", two4, ok),
		r("bare", "positive: no verb shows", "ip mroute", two4, ok),
		r("list", "positive: list is show", "ip mroute list", two4, ok),
		r("lst", "positive: lst is show", "ip mroute lst", two4, ok),
		r("show-stats", "positive: -s adds the packet and byte counters", "ip -s mroute show", two4, ok),
		r("json", "positive: -j", "ip -j mroute show", two4, ok),
		r("json-stats", "positive: -j -s", "ip -j -s mroute show", two4, ok),
		r("iif", "positive: iif d0 keeps the entry arriving on d0", "ip mroute show iif d0", two4, ok),
		r("from", "positive: from a source", "ip mroute show from 10.0.0.2", two4, ok),
		r("from-prefix", "positive: from a source prefix", "ip mroute show from 10.0.0.0/24", two4, ok),
		r("to", "positive: to a group", "ip mroute show to 239.1.1.1", two4, ok),
		r("to-bare", "positive: a bare prefix is to", "ip mroute show 239.1.1.2", two4, ok),
		r("table-default", "positive: table default is the IPv4 default", "ip mroute show table default", two4, ok),
		r("table-all", "positive: table all", "ip mroute show table all", two4, ok),
		r("table-n", "positive: a numbered table", "ip mroute show table 100", mrtPre(4, 100, 3, mrtMFC4...), ok),
		r("show-6", "positive: an IPv6 entry", "ip -6 mroute show", one6, ok),
		r("show-6-stats", "positive: IPv6 with -s", "ip -6 -s mroute show", one6, ok),
		r("json-6", "positive: IPv6 as JSON", "ip -j -6 mroute show", one6, ok),
		r("iif-6", "positive: IPv6 iif", "ip -6 mroute show iif d0", one6, ok),
		r("to-6", "positive: IPv6 to a group", "ip -6 mroute show to ff0e::1", one6, ok),
		// negative
		r("err-iif", "negative: an iif that isn't there", "ip mroute show iif nosuch", two4, expect{RC: intp(1)}),
		r("err-table", "negative: a table that is neither a name nor a number", "ip mroute show table foo", two4,
			expect{RC: intp(255), RefusedBy: refIproute2}),
		r("err-from", "negative: from that is not a prefix: get_prefix exits 1 before ip's own message (MR6)",
			"ip mroute show from foo", two4, expect{RC: intp(1), RefusedBy: refIproute2}),
		r("err-to", "negative: to that is not a prefix: get_prefix exits 1 before ip's own message (MR6)",
			"ip mroute show to foo", two4, expect{RC: intp(1), RefusedBy: refIproute2}),
		r("err-verb", "negative: an unknown verb", "ip mroute frob", nil, expect{RC: intp(255), RefusedBy: refIproute2}),
		r("err-family", "negative: -f link has no multicast routing; rc 0 and nothing is sent (MR5)",
			"ip -f link mroute show", two4, expect{RC: intp(0), RefusedBy: refNone}),
		// boundary
		r("empty", "boundary: no holder, no table: nothing", "ip mroute show", nil, ok),
		r("vifs-only", "boundary: VIFs and no MFC entry: nothing", "ip mroute show", mrtPre(4, 0, 3), ok),
		r("vifs-32", "boundary: 32 VIFs (MAXVIFS), one entry out of 31 of them", "ip mroute show",
			mrtPre(4, 0, 32, "10.0.0.1/239.1.1.1/0/"+strings.Join(all32, "+")), ok),
		r("to-32", "boundary: a /32 group", "ip mroute show to 239.1.1.1/32", two4, ok),
		r("from-0", "boundary: from 0/0 keeps every entry", "ip mroute show from 0.0.0.0/0", two4, ok),
		r("show-6-empty", "boundary: IPv6 with no holder", "ip -6 mroute show", nil, ok),
		// corner
		r("table-n-default", "corner: entries in table 100 are not shown without table: IPv4 filters on 253 (MR1)",
			"ip mroute show", mrtPre(4, 100, 3, mrtMFC4...), ok),
		r("table-n-6", "corner: IPv6 shows every table, so table 100's entry is shown (MR1)",
			"ip -6 mroute show", mrtPre(6, 100, 3, mrtMFC6...), ok),
		r("filters", "corner: from and iif together", "ip mroute show from 10.0.0.2 iif d1", two4, ok),
		r("help", "corner: help prints the usage and exits 255", "ip mroute help", nil, expect{RC: intp(255), RefusedBy: refIproute2}),
	}
}

// mruleFamily: ip mrule, IPv4 and IPv6, and the MU leads.
func mruleFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	show := readback{Name: "show", Cmd: "ip mrule show"}
	show6 := readback{Name: "show", Cmd: "ip -6 mrule show"}
	add := "ip mrule add table 10 pref 100"
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		return mrtRow("mrule", id, desc, cmd, pre, exp, rb...)
	}
	devs := []string{"ip link add d0 type dummy && ip link set d0 addrgenmode none && ip link set d0 up"}
	return []row{
		// positive
		r("show", "positive: the default rule", "ip mrule show", nil, ok),
		r("show-6", "positive: the IPv6 default rule", "ip -6 mrule show", nil, ok),
		r("show-details", "positive: -d", "ip -d mrule show", nil, ok),
		r("json", "positive: -j", "ip -j mrule show", nil, ok),
		r("json-6", "positive: -j -6", "ip -j -6 mrule show", nil, ok),
		r("add", "positive: add a rule to table 10", add, nil, ok, show),
		r("add-6", "positive: add an IPv6 rule", "ip -6 mrule add table 10 pref 100", nil, ok, show6),
		r("add-iif", "positive: add with iif", "ip mrule add iif d0 table 11 pref 200", devs, ok, show),
		r("add-fwmark", "positive: add with fwmark", "ip mrule add fwmark 0x10 table 12 pref 300", nil, ok, show),
		r("del", "positive: del by pref", "ip mrule del pref 100", []string{add}, ok, show),
		r("flush", "positive: flush removes the added rule; the default stays", "ip mrule flush", []string{add}, ok, show),
		r("list-table", "positive: list with a table selector", "ip mrule list table 10", []string{add}, ok),
		// negative
		r("err-from", "negative: from is refused as ??? (MU1)", "ip mrule add from 10.0.0.0/8 table 10", nil,
			expect{RC: intp(1), RefusedBy: refIproute2}, show),
		r("err-to", "negative: to is refused as ??? (MU1)", "ip mrule add to 239.0.0.0/8 table 10", nil,
			expect{RC: intp(1), RefusedBy: refIproute2}, show),
		r("err-del-missing", "negative: del of a rule that isn't there", "ip mrule del pref 4242", nil, expect{RC: intp(2), Errno: "ENOENT", RefusedBy: refKernel}),
		r("err-table", "negative: a table that is not a name or number", "ip mrule add table foo", nil, expect{RC: intp(255), RefusedBy: refIproute2}),
		r("err-word", "negative: an unknown selector", "ip mrule add frob 1 table 10", nil, expect{RC: intp(255)}),
		// boundary
		r("pref-0", "boundary: pref 0", "ip mrule add table 10 pref 0", nil, ok, show),
		r("pref-max", "boundary: pref 4294967295", "ip mrule add table 10 pref 4294967295", nil, ok, show),
		r("table-big", "boundary: table 4294967295", "ip mrule add table 4294967295 pref 50", nil, ok, show),
		// corner
		r("tos-ignored", "corner: tos reaches the kernel, which stores none of it (MU2)",
			"ip mrule add tos 0x10 table 13 pref 400", nil, ok, show),
		r("dup-tos", "corner: a second rule differing only in tos is EEXIST: compare ignores it (MU2)",
			"ip mrule add tos 0x08 table 13 pref 400", []string{"ip mrule add tos 0x10 table 13 pref 400"},
			expect{RC: intp(2), Errno: "EEXIST", RefusedBy: refKernel}, show),
		r("help", "corner: mrule help says ip rule, and exits 255 (MU3)", "ip mrule help", nil, expect{RC: intp(255), RefusedBy: refIproute2}),
		r("flush-default", "corner: flush leaves the default rule", "ip mrule flush", nil, ok, show),
	}
}
