//go:build goip_write

package goipparity

import "strings"

// v740Commands are the rows for what iproute2 7.4.0 changed and no older row
// asked. vt0 and v6 sit on a link index over 255, which ip used to cut to its
// low byte on a set (7685d52f).
func v740Commands() []Command {
	const d258 = "link add d0 index 258 type dummy"
	write := func(slug, name string, floor int, setup []string) Command {
		return Command{Name: name, Slug: slug, Floor: floor, Implemented: true, Write: true, Setup: setup}
	}
	segs := func(n int) string { return strings.TrimSuffix(strings.Repeat("::1,", n), ",") }
	return []Command{
		write("v740_vti_link_kept", "link set vt0 type vti fwmark 6", 6,
			[]string{d258, "link add vt0 type vti remote 10.0.0.1 dev d0"}),
		write("v740_vti6_link_kept", "link set v6 type vti6 fwmark 6", 6,
			[]string{d258, "link add v6 type vti6 remote 2001:db8::1 dev d0"}),
		write("v740_seg6local_nflen_first",
			"-6 route add 2001:db8:5::/64 encap seg6local action End flavors next-csid nflen 16 lblen 32 dev d0", 4, gwWsSetupD0),
		// Encaps ip 7.3.0 dropped from the request (e31bab0d, 2ff6b6f0).
		write("v740_route_encap_62_segs", "-6 route add 2001:db8:2::/64 encap seg6 mode encap segs "+segs(62)+" dev d0", 4, gwWsSetupD0),
		write("v740_nexthop_encap_61_segs", "-6 nexthop add id 71 encap seg6 mode encap segs "+segs(61)+" dev d0", 4, gwWsSetupD0),
	}
}
