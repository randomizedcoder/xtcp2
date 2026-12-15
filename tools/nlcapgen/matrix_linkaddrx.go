package main

import "strings"

// The link and address write forms the linkset, linkadd, linkattr,
// linkprop and addr spaces leave out (workbench breadth W11). A named
// family, as in matrix_routegetx.go. Each row pins a lead of the W11
// bug-class sweep, written up in
// docs/netlink/upstream/iproute2-link-addr-write.md (LW1-LW7, LW9, LW10,
// AW1-AW5, AW8) and its kernel-*.md companions (LW8, LW10, AW5-AW7).
// iproute2's side is ip/iplink.c iplink_parse and iplink_prop_mod,
// ip/iplink_vlan.c, ip/iplink_macvlan.c, ip/ipaddress.c ipaddr_modify and
// lib/utils.c get_prefix; the kernel's is net/core/rtnetlink.c,
// net/8021q/vlan_netlink.c, net/ipv4/devinet.c and net/ipv6/addrconf.c.
//
// The fixture is d0, a dummy, up with addrgenmode none. Rows about what
// the kernel kept write values that differ from the fixture's defaults,
// so the readback tells applied from dropped.

// linkaddrxSetup is d0, up.
const linkaddrxSetup = linkSetup + " && ip link set d0 up"

// linkaddrxMACs is n source MACs for macvlan's macaddr set,
// 02:00:00:00:HH:LL.
func linkaddrxMACs(n int) string {
	const hex = "0123456789abcdef"
	macs := make([]string, 0, n)
	for i := range n {
		hi, lo := i>>8, i&0xff
		macs = append(macs, "02:00:00:00:"+string(hex[hi>>4])+string(hex[hi&0xf])+":"+
			string(hex[lo>>4])+string(hex[lo&0xf]))
	}
	return strings.Join(macs, " ")
}

// linkaddrxFamily: the W11 link and address write leads.
func linkaddrxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	invarg := expIproute2Invarg
	// The kernel's refusal, its errno read from the capture.
	kernel := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	// A name lookup the kernel refuses (ll_name_to_index's GETLINK), which
	// ip then reports as its own invalid argument.
	lookup := expect{RC: intp(255), Errno: "ENODEV", RefusedBy: refKernel}
	linkRB := readback{Name: "dump", Cmd: "ip -d link show"}
	addrRB := readback{Name: "dump", Cmd: "ip -d address show dev d0"}
	base := []string{linkaddrxSetup}
	link := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("linkaddrx", id, desc, cmd, append(base[:1:1], pre...), exp, linkRB)
	}
	addr := func(id, desc, cmd string, exp expect, pre ...string) row {
		return mrtRow("linkaddrx", id, desc, cmd, append(base[:1:1], pre...), exp, addrRB)
	}
	vlan := func(r row) row { r.Modules = []string{"8021q"}; return r }
	macvlan := func(r row) row { r.Modules = []string{"macvlan"}; return r }
	mvPre := "ip link add mv0 link d0 type macvlan mode source"
	return []row{
		// LW1: -1 is iplink_parse's "not seen yet".
		link("lw1-mtu-dup", "corner: mtu -1 then mtu 1400 passes the duplicate check, two IFLA_MTU (LW1)",
			"ip link set dev d0 mtu -1 mtu 1400", ok),
		link("lw1-mtu-dup-pos", "negative: mtu 1400 twice is a duplicate argument",
			"ip link set dev d0 mtu 1400 mtu 1300", invarg),
		link("lw1-mtu-neg1", "boundary: mtu -1 alone is 0xffffffff, past the dummy's maximum (LW1)",
			"ip link set dev d0 mtu -1", kernel("EINVAL")),
		link("lw1-txqlen-dup", "corner: txqlen -1 then txqlen 50 passes the duplicate check; the kernel's range check on the first refuses it (LW1)",
			"ip link set dev d0 txqlen -1 txqlen 50", kernel("ERANGE")),
		// LW2: rtnl_group_a2n's strtol into an int.
		link("lw2-group-wrap", "corner: group 4294967301 wraps to 5 (LW2)",
			"ip link set dev d0 group 4294967301", ok),
		link("lw2-group-2g", "boundary: group 2147483648 is refused though IFLA_GROUP is a u32 (LW2)",
			"ip link set dev d0 group 2147483648", invarg),
		link("lw2-group-max", "boundary: group 2147483647, the largest ip takes",
			"ip link set dev d0 group 2147483647", ok),
		// LW3: index by atoi.
		link("lw3-index-junk", "corner: index 7x is ifindex 7 (LW3)",
			"ip link add d1 index 7x type dummy", ok),
		link("lw3-index", "positive: index 7", "ip link add d1 index 7 type dummy", ok),
		// LW4: the link-netns message after the loop.
		link("lw4-linknetns-set", "negative: a missing link-netns names *argv after the loop (LW4)",
			"ip link set dev d0 link-netns nosuchns", invarg),
		link("lw4-linknetns-add", "negative: link-netns on add blames the word after the kind (LW4)",
			"ip link add v0 link-netns nosuchns type veth peer name v1", invarg),
		// LW5: macaddr set past addattr_l's 1024.
		macvlan(link("lw5-macaddr-70", "boundary: macaddr set with 70 MACs fits the request",
			"ip link set mv0 type macvlan macaddr set "+linkaddrxMACs(70), ok, mvPre)),
		macvlan(link("lw5-macaddr-100", "corner: macaddr set with 100 MACs overflows addattr_l and sends a truncated list (LW5)",
			"ip link set mv0 type macvlan macaddr set "+linkaddrxMACs(100), ok, mvPre)),
		// LW6: the hardware address length.
		link("lw6-addr-add-7", "corner: a 7-byte address on add is not checked by ip; the kernel refuses it (LW6)",
			"ip link add d1 address 00:11:22:33:44:55:66 type dummy", kernel("EINVAL")),
		link("lw6-addr-set-7", "negative: a 7-byte address on set is checked, after a GETLINK for the length",
			"ip link set dev d0 address 00:11:22:33:44:55:66", expect{RC: intp(1), RefusedBy: refAckThenFail}),
		link("lw6-brd-7", "corner: a 7-byte broadcast is never checked (LW6)",
			"ip link set dev d0 broadcast ff:ff:ff:ff:ff:ff:ff", ok),
		// LW7-LW9: link property.
		link("lw7-prop-empty", "corner: property add with no altname sends an empty IFLA_PROP_LIST, acked (LW7)",
			"ip link property add dev d0", ok),
		link("lw8-prop-partial", "corner: the second altname's EEXIST fails the request, the first stays (LW8)",
			"ip link property add dev d0 altname a1 altname d0", kernel("EEXIST")),
		link("lw9-altname-dotdot", "corner: an altname of .. is accepted (LW9)",
			"ip link property add dev d0 altname ..", ok),
		link("lw9-altname-slash", "corner: an altname with a / is accepted (LW9)",
			"ip link property add dev d0 altname a/b", ok),
		link("lw9-name-slash", "negative: the same / in a name is refused",
			"ip link set dev d0 name a/b", invarg),
		// LW10: vlan changelink and the qos maps.
		vlan(link("lw10-vlan-id-change", "corner: changing an existing vlan's id is acked and ignored (LW10)",
			"ip link set v10 type vlan id 20", ok, "ip link add link d0 name v10 type vlan id 10")),
		vlan(link("lw10-qos-ingress-9", "corner: ingress-qos-map 9:1 is masked to 1:1 (LW10)",
			"ip link add link d0 name v11 type vlan id 11 ingress-qos-map 9:1", ok)),
		vlan(link("lw10-qos-egress-9", "corner: egress-qos-map 1:9 is masked to 1:1 (LW10)",
			"ip link add link d0 name v12 type vlan id 12 egress-qos-map 1:9", ok)),
		vlan(link("lw10-qos-7", "boundary: ingress-qos-map 7:1, the largest key",
			"ip link add link d0 name v13 type vlan id 13 ingress-qos-map 7:1", ok)),
		// AW1: the IPv6-only flags before the address.
		addr("aw1-nodad-first", "corner: nodad before the address is warned about and dropped (AW1)",
			"ip addr add nodad 2001:db8::1/64 dev d0", ok),
		addr("aw1-nodad-last", "positive: nodad after the address", "ip addr add 2001:db8::1/64 dev d0 nodad", ok),
		addr("aw1-nodad-first-6", "positive: -6 nodad before the address", "ip -6 addr add nodad 2001:db8::1/64 dev d0", ok),
		// AW2: metric's synonyms before preferred_lft.
		addr("aw2-pref", "corner: pref is preference, IFA_RT_PRIORITY, not preferred_lft (AW2)",
			"ip addr add 192.0.2.1/24 dev d0 pref 100", ok),
		addr("aw2-preferred", "positive: preferred_lft 100",
			"ip addr add 192.0.2.1/24 dev d0 preferred_lft 100 valid_lft 200", ok),
		// AW3: brd + with nothing to derive it from.
		addr("aw3-brd-plus-nolocal", "corner: brd + with no local address reads an uninitialised peer (AW3)",
			"ip -4 addr add brd + dev d0", kernel("EINVAL")),
		addr("aw3-brd-plus", "positive: brd + from the local address",
			"ip -4 addr add 192.0.2.1/24 brd + dev d0", ok),
		// AW4: the prefix length in base 0.
		addr("aw4-plen-octal", "corner: /010 is /8 (AW4)", "ip addr add 192.0.2.1/010 dev d0", ok),
		addr("aw4-plen-hex", "corner: /0x18 is /24 (AW4)", "ip addr add 192.0.2.1/0x18 dev d0", ok),
		addr("aw4-plen-040", "boundary: /040 is /32 (AW4)", "ip addr add 192.0.2.1/040 dev d0", ok),
		addr("aw4-plen-33", "negative: /33", "ip addr add 192.0.2.1/33 dev d0", expect{RC: intp(1), RefusedBy: refIproute2}),
		// AW5: the any and default addresses.
		addr("aw5-default", "corner: -4 add default sends 0.0.0.0/0, acked and nothing added (AW5)",
			"ip -4 addr add default dev d0", ok),
		addr("aw5-any", "corner: add any without -4 sends AF_UNSPEC (AW5)", "ip addr add any dev d0", kernel("ENOTSUP")),
		// AW6: IPv4 change and replace.
		addr("aw6-change-scope-label", "corner: change ignores scope and label, and resets the metric (AW6)",
			"ip addr change 192.0.2.1/24 dev d0 scope host label d0:x", ok,
			"ip addr add 192.0.2.1/24 dev d0 metric 100 proto 5"),
		addr("aw6-replace-noprefixroute", "corner: replace with noprefixroute on an existing address (AW6)",
			"ip addr replace 192.0.2.1/24 dev d0 noprefixroute", ok, "ip addr add 192.0.2.1/24 dev d0"),
		addr("aw6-replace-brd", "corner: replace with a new broadcast on an existing address (AW6)",
			"ip addr replace 192.0.2.1/24 dev d0 broadcast 192.0.2.254", ok, "ip addr add 192.0.2.1/24 dev d0"),
		// AW7: IPv6 drops.
		addr("aw7-v6-label-scope", "corner: IPv6 label and scope host are acked and dropped (AW7)",
			"ip -6 addr add 2001:db8::1/64 dev d0 label d0:x scope host nodad", ok),
		addr("aw7-v6-anycast", "corner: IPv6 anycast is acked and dropped (AW7)",
			"ip -6 addr add 2001:db8::1/64 anycast 2001:db8::2 dev d0 nodad", ok),
		// AW8: the invarg texts.
		addr("aw8-metric-x", "negative: metric x, the message ends in a newline (AW8)",
			"ip addr add 192.0.2.1/24 dev d0 metric x", invarg),
		link("aw8-mtu-x", "negative: mtu x, the message ends in a newline (AW8)", "ip link set dev d0 mtu x", invarg),
		link("aw8-master-nosuch", "negative: master nosuch says Device does not exist (AW8)",
			"ip link set dev d0 master nosuch", lookup),
	}
}
