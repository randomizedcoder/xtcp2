package main

// The rtnl configuration objects (workbench breadth W1): ip addrlabel
// (ip/ipaddrlabel.c), ip ntable (ip/ipntable.c), ip netconf
// (ip/ipnetconf.c), ip token (ip/iptoken.c) and ip netns's nsid commands
// (ip/ipnetns.c set and list-id). Each is a named family: the commands are
// few, and each row says what it pins, so a generated space would add rows
// without adding cases. Every row runs in its own fresh namespace, so each
// starts from the kernel's defaults (addrlabel's ten-entry table, the
// neighbour tables' default parameters).
//
// The leads each row settles are in docs/netlink/upstream/
// iproute2-rtnl-config-objects.md (RA, RT, RN, RK), iproute2-netns-nsid.md
// (RS) and kernel-neigh-queue-len-unbounded.md (RT5).
//
// Determinism: ntable's `reachable` is drawn at random around
// base_reachable for every table and device, and `-s` adds wall-clock
// times and live counters, so those outputs differ between boots (the
// two-boot comparison masks them). netconf's dump includes AF_MPLS lines
// whenever mpls_router is loaded anywhere on the VM, so every netconf row
// loads it.

const (
	rtcfgDummy = "ip link add d0 type dummy && ip link set d0 addrgenmode none"
	rtcfgVeth  = "ip link add v0 type veth peer name v1 && ip link set v0 up && ip link set v1 up"
)

var (
	rtcfgOK = expect{RC: intp(0), RefusedBy: refNone}
	// rtcfgIP2 is a refusal ip makes before it sends.
	rtcfgIP2 = func(rc int) expect { return expect{RC: intp(rc), RefusedBy: refIproute2} }
	// rtcfgKern is a kernel refusal with its errno.
	rtcfgKern = func(rc int, errno string) expect {
		return expect{RC: intp(rc), Errno: errno, RefusedBy: refKernel}
	}
	// rtcfgRange is the policy refusal of an attribute of the wrong length
	// (IFAL_ADDRESS and IFLA_INET6_TOKEN are exactly an in6_addr).
	rtcfgRange = expect{RC: intp(2), Errno: "ERANGE", Extack: "Attribute failed policy validation", RefusedBy: refKernel}
	// rtcfgAckFail is ip refusing its arguments after a lookup the kernel
	// acknowledged (netns and ntable look things up before they parse).
	rtcfgAckFail = func(rc int) expect { return expect{RC: intp(rc), RefusedBy: refAckThenFail} }
)

// rtcfgRow is one row of family fam.
func rtcfgRow(fam, id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
	r := row{ID: fam + "/" + id, Desc: desc, Cmd: cmd, Readback: rb, Expect: exp}
	for _, p := range pre {
		r.Pre = append(r.Pre, preStep{Cmd: p})
	}
	return r
}

// addrlabelFamily: list, add, del and flush, and the RA leads.
func addrlabelFamily() []row {
	list := readback{Name: "list", Cmd: "ip addrlabel list"}
	js := readback{Name: "json", Cmd: "ip -j addrlabel list"}
	add := "ip addrlabel add prefix 2001:db8::/32 label 100"
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		return rtcfgRow("addrlabel", id, desc, cmd, pre, exp, rb...)
	}
	return []row{
		// positive
		r("list", "positive: the default table, ten entries", "ip addrlabel list", nil, rtcfgOK),
		r("bare", "positive: no verb lists", "ip addrlabel", nil, rtcfgOK),
		r("show", "positive: show is list", "ip addrlabel show", nil, rtcfgOK),
		r("lst", "positive: lst is list", "ip addrlabel lst", nil, rtcfgOK),
		r("list-json", "positive: the default table as JSON", "ip -j addrlabel list", nil, rtcfgOK),
		r("list-6", "positive: -6 is the family ip uses anyway", "ip -6 addrlabel list", nil, rtcfgOK),
		r("list-stats", "positive: -s -d add nothing to a label", "ip -s -d addrlabel list", nil, rtcfgOK),
		r("add", "positive: add a /32 with a label", add, nil, rtcfgOK, list),
		r("add-dev", "positive: add a label scoped to a device", "ip addrlabel add prefix 2001:db8:2::/48 dev d0 label 9",
			[]string{rtcfgDummy}, rtcfgOK, list),
		r("del", "positive: del with the label it was added with", "ip addrlabel del prefix 2001:db8::/32 label 100",
			[]string{add}, rtcfgOK, list),
		r("del-dev", "positive: del a device-scoped label with its device", "ip addrlabel del prefix 2001:db8:2::/48 dev d0 label 9",
			[]string{rtcfgDummy, "ip addrlabel add prefix 2001:db8:2::/48 dev d0 label 9"}, rtcfgOK, list),
		r("flush", "positive: flush deletes every entry, the defaults too", "ip addrlabel flush", nil, rtcfgOK, list),
		r("flush-added", "positive: flush deletes an added entry with the defaults", "ip addrlabel flush",
			[]string{add}, rtcfgOK, list),
		// negative
		r("err-add-v4", "negative: an IPv4 prefix reaches the kernel and fails policy (RA2)",
			"ip addrlabel add prefix 10.0.0.0/8 label 5", nil, rtcfgRange, list),
		r("err-add-any", "negative: prefix any sends an empty address and fails policy (RA2)",
			"ip addrlabel add prefix any label 3", nil, rtcfgRange, list),
		r("err-add-nolabel", "negative: add with no label is refused before the wire",
			"ip addrlabel add prefix 2001:db8:1::/48", nil, rtcfgIP2(1)),
		r("err-add-noprefix", "negative: add with no prefix is refused before the wire",
			"ip addrlabel add label 5", nil, rtcfgIP2(1)),
		r("err-add-dup", "negative: the same prefix twice is EEXIST", add, []string{add}, rtcfgKern(2, "EEXIST"), list),
		r("err-add-default-dup", "negative: ::/0 is already in the default table", "ip addrlabel add prefix ::/0 label 0",
			nil, rtcfgKern(2, "EEXIST")),
		r("err-label-max", "negative: label 0xffffffff is ip's no-label value, refused",
			"ip addrlabel add prefix 2001:db8:1::/48 label 0xffffffff", nil, rtcfgIP2(255)),
		r("err-label-word", "negative: a label that is not a number", "ip addrlabel add prefix 2001:db8:1::/48 label foo",
			nil, rtcfgIP2(255)),
		r("err-prefix-word", "negative: a prefix that is not an address", "ip addrlabel add prefix nosuch label 1",
			nil, expect{RC: intp(1), RefusedBy: refIproute2}),
		r("err-dev-nosuch", "negative: a device that isn't there", "ip addrlabel add prefix 2001:db8:1::/48 dev nosuch label 1",
			nil, expect{RC: intp(255)}),
		r("err-del-missing", "negative: del of an entry that isn't there is ESRCH",
			"ip addrlabel del prefix 2001:db8:9::/48 label 1", nil, rtcfgKern(2, "ESRCH")),
		r("err-del-nolabel", "negative: del with no label is refused, though the kernel ignores the label (RA1)",
			"ip addrlabel del prefix 2001:db8::/32", []string{add}, rtcfgIP2(1), list),
		r("err-del-nodev", "negative: del without the device of a device-scoped entry is ESRCH",
			"ip addrlabel del prefix 2001:db8:2::/48 label 9",
			[]string{rtcfgDummy, "ip addrlabel add prefix 2001:db8:2::/48 dev d0 label 9"}, rtcfgKern(2, "ESRCH"), list),
		r("err-list-arg", "negative: list takes no arguments", "ip addrlabel list foo", nil, rtcfgIP2(1)),
		r("err-flush-arg", "negative: flush takes no arguments", "ip addrlabel flush foo", nil, rtcfgIP2(1), list),
		r("err-list-v4", "negative: an AF_INET dump is EOPNOTSUPP (RA3: rc 255)", "ip -4 addrlabel list", nil,
			rtcfgKern(255, "ENOTSUP")),
		r("err-add-v4-family", "negative: an AF_INET add is EOPNOTSUPP", "ip -4 addrlabel add prefix 10.0.0.0/8 label 4",
			nil, rtcfgKern(2, "ENOTSUP")),
		r("err-verb", "negative: an unknown verb", "ip addrlabel frob", nil, rtcfgIP2(255)),
		// boundary
		r("prefix-0", "boundary: ::/0 after a flush", "ip addrlabel add prefix ::/0 label 5",
			[]string{"ip addrlabel flush"}, rtcfgOK, list),
		r("prefix-128", "boundary: a /128", "ip addrlabel add prefix 2001:db8:3::1/128 label 1", nil, rtcfgOK, list),
		r("label-0", "boundary: label 0", "ip addrlabel add prefix 2001:db8:a::/48 label 0", nil, rtcfgOK, list),
		r("label-max", "boundary: label 0xfffffffe, the largest ip sends", "ip addrlabel add prefix 2001:db8:1::/48 label 0xfffffffe",
			nil, rtcfgOK, js),
		// corner
		r("del-wrong-label", "corner: del with the wrong label deletes the entry (RA1)",
			"ip addrlabel del prefix 2001:db8::/32 label 7", []string{add},
			expect{RC: intp(0), RefusedBy: refNone, Match: &match{Readback: "list", Pattern: `2001:db8::/32`, Count: 0}}, list),
		r("junk-word", "corner: an unknown word is ignored (RA4)", "ip addrlabel add prefix 2001:db8:b::/48 label 1 junk",
			nil, rtcfgOK, list),
		r("two-labels", "corner: the last label wins (RA4)", "ip addrlabel add prefix 2001:db8:4::/48 label 1 label 2", nil,
			expect{RC: intp(0), RefusedBy: refNone, Match: &match{Readback: "list", Pattern: `2001:db8:4::/48 label 2 `, Count: 1}}, list),
		r("two-prefixes", "corner: the last prefix wins and the first is never added (RA4)",
			"ip addrlabel add prefix 2001:db8:5::/48 prefix 2001:db8:6::/48 label 1", nil,
			expect{RC: intp(0), RefusedBy: refNone, Match: &match{Readback: "list", Pattern: `2001:db8:5::`, Count: 0}}, list),
		r("host-bits", "corner: host bits past the length are cleared by the kernel",
			"ip addrlabel add prefix 2001:db8:7::1/48 label 1", nil,
			expect{RC: intp(0), RefusedBy: refNone, Match: &match{Readback: "list", Pattern: `2001:db8:7::/48 `, Count: 1}}, list),
		r("help", "corner: help prints the usage and exits 255", "ip addrlabel help", nil, rtcfgIP2(255)),
	}
}

// ntableFamily: show in its forms and filters, per-device change, and the
// table-level change the kernel refuses outside init_net.
func ntableFamily() []row {
	pre := []string{rtcfgDummy}
	devRB := readback{Name: "dev", Cmd: "ip -j ntable show name arp_cache dev d0"}
	nd6RB := readback{Name: "dev", Cmd: "ip -j ntable show name ndisc_cache dev d0"}
	tblRB := readback{Name: "table", Cmd: "ip -j ntable show name arp_cache"}
	r := func(id, desc, cmd string, exp expect, rb ...readback) row {
		return rtcfgRow("ntable", id, desc, cmd, pre, exp, rb...)
	}
	chg := func(id, desc, args string, rb readback) row {
		return r(id, desc, "ip ntable change "+args, rtcfgOK, rb)
	}
	return []row{
		// positive
		r("show", "positive: every table and device", "ip ntable show", rtcfgOK),
		r("show-json", "positive: every table and device as JSON", "ip -j ntable show", rtcfgOK),
		r("show-arp", "positive: name arp_cache", "ip ntable show name arp_cache", rtcfgOK),
		r("show-ndisc", "positive: name ndisc_cache", "ip ntable show name ndisc_cache", rtcfgOK),
		r("show-dev", "positive: one device's parameters in every table", "ip ntable show dev d0", rtcfgOK),
		r("show-name-dev", "positive: one table and one device", "ip ntable show name arp_cache dev d0", rtcfgOK),
		r("show-4", "positive: -4 is the IPv4 tables", "ip -4 ntable show", rtcfgOK),
		r("show-6", "positive: -6 is the IPv6 tables", "ip -6 ntable show", rtcfgOK),
		r("show-json-dev", "positive: one device as JSON", "ip -j ntable show dev d0", rtcfgOK),
		chg("chg-queue", "positive: change one device's queue", "name arp_cache dev d0 queue 7", devRB),
		chg("chg-many", "positive: change every per-device parameter ip knows",
			"name arp_cache dev d0 app_probes 2 ucast_probes 4 mcast_probes 5 retrans 2000 base_reachable 20000 "+
				"gc_stale 30000 delay_probe 3000 anycast_delay 500 proxy_delay 400 proxy_queue 32 locktime 500", devRB),
		chg("chg-ndisc", "positive: change ndisc_cache on a device", "name ndisc_cache dev d0 queue 9 retrans 1500", nd6RB),
		chg("chg-ndisc-6", "positive: -6 with ndisc_cache", "name ndisc_cache dev d0 mcast_reprobes 2", nd6RB),
		// negative
		r("err-show-dev", "negative: a device that isn't there", "ip ntable show dev nosuch", expect{RC: intp(255)}),
		r("err-show-word", "negative: an unknown word", "ip ntable show foo", rtcfgAckFail(255)),
		r("err-chg-noname", "negative: change with no name", "ip ntable change thresh1 5", rtcfgAckFail(255)),
		r("err-chg-param", "negative: an unknown parameter", "ip ntable change name arp_cache dev d0 frob 1", rtcfgAckFail(255)),
		r("err-chg-value", "negative: a parameter value that is not a number", "ip ntable change name arp_cache dev d0 queue x",
			rtcfgAckFail(255)),
		r("err-chg-name", "negative: a table that isn't there is ENOENT", "ip ntable change name nosuch dev d0 queue 1",
			rtcfgKern(2, "ENOENT")),
		r("err-chg-thresh-netns", "negative: a table-level threshold is refused outside init_net",
			"ip ntable change name arp_cache thresh1 1", rtcfgKern(2, "ENOENT"), tblRB),
		r("err-chg-gc-netns", "negative: gc_int is table-level, refused outside init_net",
			"ip ntable change name arp_cache gc_int 1000", rtcfgKern(2, "ENOENT"), tblRB),
		// boundary
		chg("chg-queue-zero", "boundary: queue 0", "name arp_cache dev d0 queue 0", devRB),
		chg("chg-queue-max", "boundary: queue 4294967295 is acked and wraps in the kernel (RT5)",
			"name arp_cache dev d0 queue 4294967295", devRB),
		chg("chg-probes-max", "boundary: app_probes 4294967295 is stored as given", "name arp_cache dev d0 app_probes 4294967295", devRB),
		chg("chg-proxy-queue-zero", "boundary: proxy_queue 0", "name arp_cache dev d0 proxy_queue 0", devRB),
		chg("chg-locktime-zero", "boundary: locktime 0", "name arp_cache dev d0 locktime 0", devRB),
		// corner
		r("show-name-nosuch", "corner: a name no table has filters every table out, rc 0", "ip ntable show name nosuch", rtcfgOK),
		r("show-stats", "corner: -s adds config and stats; last_flush is a wall-clock time (RT1)",
			"ip -s ntable show name arp_cache", rtcfgOK),
		r("show-json-stats", "corner: -j -s", "ip -j -s ntable show name arp_cache", rtcfgOK),
		r("show-lo", "corner: lo has its own parameters", "ip ntable show name arp_cache dev lo", rtcfgOK),
	}
}

// netconfFamily: show in its forms, the sysctl values it reports, and the
// RN leads.
func netconfFamily() []row {
	mods := []string{"mpls_router"}
	r := func(id, desc, cmd string, pre []string, exp expect) row {
		row := rtcfgRow("netconf", id, desc, cmd, append([]string{rtcfgDummy}, pre...), exp)
		row.Modules = mods
		return row
	}
	sysctls := "sysctl -qw net.ipv4.conf.d0.forwarding=1 net.ipv4.conf.d0.rp_filter=1 net.ipv4.conf.d0.proxy_arp=1 " +
		"net.ipv4.conf.d0.ignore_routes_with_linkdown=1 net.ipv6.conf.d0.forwarding=1 net.ipv6.conf.d0.proxy_ndp=1"
	return []row{
		// positive
		r("show", "positive: every family and device", "ip netconf show", nil, rtcfgOK),
		r("bare", "positive: no verb shows", "ip netconf", nil, rtcfgOK),
		r("show-4", "positive: -4", "ip -4 netconf show", nil, rtcfgOK),
		r("show-6", "positive: -6", "ip -6 netconf show", nil, rtcfgOK),
		r("show-mpls", "positive: -M, the AF_MPLS input flag", "ip -M netconf show", nil, rtcfgOK),
		r("show-dev-lo", "positive: dev lo, both families", "ip netconf show dev lo", nil, rtcfgOK),
		r("show-dev-d0", "positive: dev d0, both families", "ip netconf show dev d0", nil, rtcfgOK),
		r("show-4-dev", "positive: -4 dev d0", "ip -4 netconf show dev d0", nil, rtcfgOK),
		r("show-6-dev", "positive: -6 dev d0", "ip -6 netconf show dev d0", nil, rtcfgOK),
		r("json", "positive: every family and device as JSON", "ip -j netconf show", nil, rtcfgOK),
		r("json-6", "positive: -j -6", "ip -j -6 netconf show", nil, rtcfgOK),
		r("sysctl-on", "positive: forwarding, strict rp_filter, proxy_neigh and ignore_routes_with_linkdown on",
			"ip netconf show dev d0", []string{sysctls}, rtcfgOK),
		r("sysctl-on-json", "positive: the same values as JSON", "ip -j netconf show", []string{sysctls}, rtcfgOK),
		r("mpls-input", "positive: -M dev d0 with input on", "ip -M netconf show dev d0",
			[]string{"sysctl -qw net.mpls.conf.d0.input=1"}, rtcfgOK),
		r("rp-loose", "positive: rp_filter 2 is loose", "ip -4 netconf show dev d0",
			[]string{"sysctl -qw net.ipv4.conf.d0.rp_filter=2"}, rtcfgOK),
		// negative
		r("err-dev", "negative: a device that isn't there", "ip netconf show dev nosuch", nil, rtcfgKern(1, "ENODEV")),
		r("err-dev-all", "negative: all is not a device ip can name", "ip -6 netconf show dev all", nil, rtcfgKern(1, "ENODEV")),
		r("err-dev-default", "negative: default is not a device ip can name", "ip -6 netconf show dev default", nil, rtcfgKern(1, "ENODEV")),
		// boundary
		r("show-link", "boundary: -0 asks for AF_PACKET, which has no netconf", "ip -0 netconf show", nil, rtcfgOK),
		r("show-down", "boundary: a device that is down", "ip netconf show dev d0", []string{"ip link set d0 down"}, rtcfgOK),
		// corner
		r("json-dev-lo", "corner: -j -4 with a dev prints text (RN1)", "ip -j -4 netconf show dev lo", nil, rtcfgOK),
		r("json-dev-d0", "corner: -j with a dev prints text, both families (RN1)", "ip -j netconf show dev d0", nil, rtcfgOK),
		r("junk-word", "corner: an unknown word is ignored (RN3)", "ip netconf show foo", nil, rtcfgOK),
		r("junk-after-dev", "corner: a word after the device is ignored (RN3)", "ip netconf show dev d0 junk", nil, rtcfgOK),
	}
}

// tokenFamily: set, get, list and del, and the RK leads.
func tokenFamily() []row {
	pre := []string{rtcfgVeth}
	get := readback{Name: "get", Cmd: "ip token get dev v0"}
	list := readback{Name: "list", Cmd: "ip token list"}
	set := "ip token set ::1:2 dev v0"
	r := func(id, desc, cmd string, more []string, exp expect, rb ...readback) row {
		return rtcfgRow("token", id, desc, cmd, append(append([]string(nil), pre...), more...), exp, rb...)
	}
	return []row{
		// positive
		r("list", "positive: list, every device with IPv6", "ip token list", nil, rtcfgOK),
		r("bare", "positive: no verb lists", "ip token", nil, rtcfgOK),
		r("lst", "positive: lst", "ip token lst", nil, rtcfgOK),
		r("show", "positive: show", "ip token show", nil, rtcfgOK),
		r("list-json", "positive: list as JSON", "ip -j token list", []string{set}, rtcfgOK),
		r("set", "positive: set a token", set, nil, rtcfgOK, get),
		r("set-peer", "positive: set on the other end", "ip token set ::1 dev v1", nil, rtcfgOK, list),
		r("get", "positive: get prints ::1:2 as ::0.1.0.2 (glibc's IPv4-compatible form)", "ip token get dev v0",
			[]string{set}, rtcfgOK),
		r("del", "positive: del clears the token", "ip token del ::1:2 dev v0", []string{set}, rtcfgOK, get),
		r("set-down", "positive: set on a device that is down", "ip token set ::2 dev v1",
			[]string{"ip link set v1 down"}, rtcfgOK, list),
		// negative
		r("err-set-dummy", "negative: a dummy does no neighbour discovery", "ip token set ::1 dev d0",
			[]string{rtcfgDummy}, rtcfgKern(2, "EINVAL")),
		r("err-set-lo", "negative: lo is refused", "ip token set ::1 dev lo", nil, rtcfgKern(2, "EINVAL")),
		r("err-set-nodev", "negative: set with no dev", "ip token set ::1", nil, rtcfgAckFail(1)),
		r("err-set-none", "negative: set with nothing", "ip token set", nil, rtcfgAckFail(1)),
		r("err-set-dev", "negative: a device that isn't there", "ip token set ::1 dev nosuch", nil, expect{RC: intp(255)}),
		r("err-get-dev", "negative: get of a device that isn't there", "ip token get dev nosuch", nil, expect{RC: intp(255)}),
		r("err-set-word", "negative: a token that is not an address", "ip token set foo dev v0", nil, expect{RC: intp(1)}),
		r("err-set-any", "negative: any sends an empty token and fails policy (RK2)", "ip token set any dev v0", nil,
			rtcfgRange, get),
		r("err-verb", "negative: an unknown verb", "ip token frob", nil, rtcfgAckFail(255)),
		// boundary
		r("set-max", "boundary: every low bit set", "ip token set ::ffff:ffff:ffff:ffff dev v0", nil, rtcfgOK, get),
		r("set-zero", "boundary: :: clears", "ip token set :: dev v0", []string{set}, rtcfgOK, get),
		r("set-one", "boundary: ::1", "ip token set ::1 dev v0", nil, rtcfgOK, get),
		// corner
		r("set-high-bits", "corner: the high 64 bits are dropped silently (RK2)", "ip token set 2001:db8::1:2 dev v0", nil,
			rtcfgOK, get),
		r("two-devs", "corner: the second dev is dropped (RK1)", "ip token set ::5 dev v0 dev v1", nil, rtcfgOK, list),
		r("junk-word", "corner: an unknown word is ignored (RK1)", "ip token set ::1 dev v0 junk", nil, rtcfgOK, get),
		r("del-other-value", "corner: del ignores the value (RK3)", "ip token del ::9 dev v0",
			[]string{"ip token set ::5 dev v0"}, rtcfgOK, get),
		r("del-novalue", "corner: del with no value clears", "ip token del dev v0", []string{set}, rtcfgOK, get),
		r("list-junk", "corner: list ignores a word", "ip token list foo", nil, rtcfgOK),
		r("get-nodev", "corner: get with no dev lists every device", "ip token get", nil, rtcfgOK),
	}
}

// nsidKey names a peer's pid file by this namespace's inode, so the
// capture step finds the pid its own pre step wrote.
const nsidKey = `/tmp/nlcap-nsid-$(readlink /proc/self/ns/net | tr -dc 0-9)-`

// nsidPeers starts one unnamed peer namespace per name, each held by a
// background sleep and named by its pid in nsidKey+name. ip netns set takes
// a pid, not a /proc path (iproute2-netns-nsid.md). All in one step: a
// later step can't see anything but the files.
func nsidPeers(names ...string) string {
	s := `peer() { unshare -n sleep 120 >/dev/null 2>&1 & x=$!; ` +
		`for i in $(seq 50); do [ "$(readlink /proc/$x/ns/net)" != "$(readlink /proc/self/ns/net)" ] && break; sleep 0.1; done; ` +
		`echo $x > ` + nsidKey + `$1; }`
	for _, n := range names {
		s += "; peer " + n
	}
	return s
}

// nsidPid is a peer's pid, for a command.
func nsidPid(name string) string { return "$(cat " + nsidKey + name + ")" }

// nsidFamily: ip netns set and list-id, and the RS leads. Every row is
// serial: list-id first asks the kernel for the nsid of every name under
// /run/netns, and the workbench names each live row's namespace there, so
// a row run beside others captures a different number of RTM_GETNSID
// requests each time. Alone, it sees only its own. err-set-path's stderr
// names the peer's pid, so it differs between runs.
func nsidFamily() []row {
	list := readback{Name: "list", Cmd: "ip netns list-id"}
	two := nsidPeers("a", "b") + "; ip netns set " + nsidPid("a") + " 7; ip netns set " + nsidPid("b") + " auto"
	// target: peer a (our nsid 7) assigns us nsid 4 in its own view.
	target := nsidPeers("a", "b") + "; ip netns set " + nsidPid("a") + " 7; ip netns set " + nsidPid("b") + " auto" +
		"; nsenter -t " + nsidPid("a") + " -n ip netns set $$ 4"
	r := func(id, desc, cmd string, pre string, exp expect, rb ...readback) row {
		var p []string
		if pre != "" {
			p = []string{pre}
		}
		row := rtcfgRow("nsid", id, desc, cmd, p, exp, rb...)
		row.Serial = true
		return row
	}
	return []row{
		// positive
		r("list-empty", "positive: list-id with no peers", "ip netns list-id", "", rtcfgOK),
		r("list", "positive: list-id with two peers, 7 and auto (0)", "ip netns list-id", two, rtcfgOK),
		r("json-list", "positive: list-id as JSON", "ip -j netns list-id", two, rtcfgOK),
		r("list-nsid", "positive: list-id nsid 7", "ip netns list-id nsid 7", two, rtcfgOK),
		r("json-list-nsid", "positive: list-id nsid 7 as JSON", "ip -j netns list-id nsid 7", two, rtcfgOK),
		r("set", "positive: set a peer's nsid", "ip netns set "+nsidPid("a")+" 7", nsidPeers("a"), rtcfgOK, list),
		r("set-auto", "positive: set auto takes the lowest free id", "ip netns set "+nsidPid("b")+" auto", nsidPeers("a", "b")+"; ip netns set "+nsidPid("a")+" 7", rtcfgOK, list),
		r("list-target", "positive: list-id target-nsid 7, the peer's view of us (RS6: text)", "ip netns list-id target-nsid 7",
			target, rtcfgOK),
		// negative
		r("err-list-nsid", "negative: an nsid no peer has", "ip netns list-id nsid 99", two, rtcfgKern(2, "ENOENT")),
		r("err-list-target", "negative: a target-nsid no peer has", "ip netns list-id target-nsid 99", two,
			expect{RC: intp(1), RefusedBy: refKernel}),
		r("err-set-assigned", "negative: a peer that already has an nsid", "ip netns set "+nsidPid("a")+" 8", two,
			rtcfgKern(2, "EEXIST"), list),
		r("err-set-used", "negative: an nsid another peer has", "ip netns set "+nsidPid("c")+" 7", two+"; peer c",
			expect{RC: intp(2), RefusedBy: refKernel}, list),
		r("err-set-big", "negative: 2147483648 is refused before the wire", "ip netns set "+nsidPid("a")+" 2147483648",
			nsidPeers("a"), rtcfgIP2(255)),
		r("err-set-neg", "negative: -1 is refused, naming the word", "ip netns set "+nsidPid("a")+" -1", nsidPeers("a"), rtcfgIP2(255)),
		r("err-set-word", "negative: an nsid that is not a number", "ip netns set "+nsidPid("a")+" foo", nsidPeers("a"), rtcfgIP2(255)),
		r("err-set-nonsid", "negative: set with a name and no nsid", "ip netns set "+nsidPid("a"), nsidPeers("a"), rtcfgIP2(1)),
		r("err-set-none", "negative: set with nothing", "ip netns set", "", rtcfgIP2(1)),
		r("err-set-nopid", "negative: a pid that doesn't exist fails with no message (RS4)", "ip netns set 999999 3", "", rtcfgIP2(1)),
		r("err-set-path", "negative: a /proc path is not a name ip takes", "ip netns set /proc/"+nsidPid("a")+"/ns/net 7",
			nsidPeers("a"), rtcfgIP2(255)),
		r("err-list-nsid-neg", "negative: nsid -1 names (null) (RS1)", "ip netns list-id nsid -1", "", rtcfgAckFail(255)),
		r("err-list-word", "negative: an unknown word prints the usage", "ip netns list-id foo", "", rtcfgAckFail(255)),
		// boundary
		r("set-zero", "boundary: nsid 0", "ip netns set "+nsidPid("a")+" 0", nsidPeers("a"), rtcfgOK, list),
		r("set-max", "boundary: nsid 2147483647", "ip netns set "+nsidPid("a")+" 2147483647", nsidPeers("a"), rtcfgOK, list),
		r("list-target-nsid", "boundary: target-nsid with an nsid the target hasn't assigned", "ip netns list-id target-nsid 7 nsid 0",
			target, rtcfgOK),
		// corner
		r("json-list-target", "corner: JSON drops current-nsid when it is unassigned (RS6)", "ip -j netns list-id target-nsid 7",
			target, rtcfgOK),
		r("set-junk", "corner: a word after the nsid is ignored (RS4)", "ip netns set "+nsidPid("a")+" 1 junk", nsidPeers("a"),
			rtcfgOK, list),
	}
}
