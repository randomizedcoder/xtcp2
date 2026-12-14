package main

// The route get forms the routeget spaces leave out (workbench breadth
// W10): vrf, the flow label's edges, tos's sign, and connected. A named
// family, as in matrix_mroute.go. Each corner and negative row pins a lead
// of the W10 bug-class sweep, written up in
// docs/netlink/upstream/iproute2-route-get.md (L1, L3, L4, L6-L10);
// iproute2's side is ip/iproute.c iproute_get and ip/iplink_vrf.c
// name_is_vrf.
//
// The fixture is routeGetSetup plus a VRF, red (table 10), holding d1 with
// 203.0.113.10/24 and 2001:db8:5::10/64, so a lookup in red resolves on
// d1's connected routes and one in the main table on d0's.

// routeGetxSetup is the routeget fixture and the VRF.
const routeGetxSetup = routeGetSetup + " && ip link add red type vrf table 10 && ip link set red up" +
	" && ip link add d1 type dummy && ip link set d1 addrgenmode none && ip link set d1 master red" +
	" && ip link set d1 up && ip addr add 203.0.113.10/24 dev d1 && ip -6 addr add 2001:db8:5::10/64 dev d1 nodad"

// routegetxFamily: ip route get's vrf, flowlabel, tos and connected forms.
func routegetxFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	// iproute_get's return -1 ("need at least a destination address") is
	// do_cmd's -(-1), exit 1; get_prefix's "prefix is expected" exits 1.
	one := expect{RC: intp(1), RefusedBy: refIproute2}
	// name_is_vrf's GETLINK is answered, and ip refuses what came back:
	// a device that is not a VRF (Invalid VRF, 255), or, with no
	// destination, iproute_get's own check after it (1).
	notVRF := expect{RC: intp(255), RefusedBy: refAckThenFail}
	noDst := expect{RC: intp(1), RefusedBy: refAckThenFail}
	// The kernel refuses name_is_vrf's GETLINK and ip reports Invalid VRF:
	// no such device, or a name too long for IFLA_IFNAME.
	vrfErr := func(errno string) expect { return expect{RC: intp(255), Errno: errno, RefusedBy: refKernel} }
	pre := []string{routeGetxSetup}
	r := func(id, desc, cmd string, exp expect) row {
		row := mrtRow("routegetx", id, desc, cmd, pre, exp)
		row.Modules = []string{"vrf"}
		return row
	}
	return []row{
		// positive
		r("vrf", "positive: vrf names the oif after name_is_vrf's GETLINK", "ip route get 203.0.113.5 vrf red", ok),
		r("vrf-6", "positive: -6 vrf", "ip -6 route get 2001:db8:5::5 vrf red", ok),
		r("vrf-json", "positive: -j vrf", "ip -j route get 203.0.113.5 vrf red", ok),
		r("dsfield-name", "positive: dsfield takes an rt_dsfield name", "ip route get 192.0.2.1 dsfield CS1", ok),
		// negative
		r("vrf-notvrf", "negative: a device that is not a VRF is Invalid VRF", "ip route get 203.0.113.5 vrf d0", notVRF),
		r("vrf-nosuch", "negative: a missing device is Invalid VRF too, not Cannot find device (L7)",
			"ip route get 203.0.113.5 vrf nosuch", vrfErr("ENODEV")),
		r("vrf-nodst", "negative: name_is_vrf's GETLINK goes out before the missing destination is found (L7)",
			"ip route get vrf red", noDst),
		r("fl-v4", "negative: an IPv4 flow label reaches the kernel, which refuses it (L10)",
			"ip -4 route get 192.0.2.1 flowlabel 0x12345", *expKernelEINVAL),
		r("fl-21bit", "negative: a flow label past 20 bits reaches the kernel, which refuses it (L10)",
			"ip -6 route get 2001:db8:1::1 flowlabel 0x100000", *expKernelEINVAL),
		r("tos-big", "negative: a tos past u8", "ip route get 192.0.2.1 tos 0x100", expIproute2Invarg),
		// boundary
		r("tos-ff", "boundary: tos 0xff, the largest", "ip route get 192.0.2.1 tos 0xff", ok),
		r("sport-0", "boundary: sport 0", "ip route get 192.0.2.1 ipproto udp sport 0", ok),
		r("vrf-name-16", "boundary: a 16-character vrf name goes in IFLA_IFNAME, which the kernel refuses (ERANGE)",
			"ip route get 203.0.113.5 vrf abcdefghijklmnop", vrfErr("ERANGE")),
		// corner
		r("vrf-then-oif", "corner: oif after vrf wins silently (L6)", "ip route get 192.0.2.5 vrf red oif d0", ok),
		r("fl-abbrev", "corner: flowlabel is matched exactly, so fl is a destination (L8)", "ip -6 route get fl 5", one),
		r("tos-negative", "corner: strtoul takes a sign, so tos -FFFFFFFFFFFFFFFF is 1 (L9)",
			"ip route get 192.0.2.1 tos -FFFFFFFFFFFFFFFF", ok),
		r("connected", "corner: connected resends the first request (L1)", "ip route get 192.0.2.5 connected", ok),
		r("connected-json", "corner: -j connected prints text after the closed array (L3)",
			"ip -j route get 192.0.2.5 connected", ok),
		r("connected-from", "corner: connected with from is ignored (L4)",
			"ip route get 192.0.2.5 from 192.0.2.10 connected", ok),
	}
}
