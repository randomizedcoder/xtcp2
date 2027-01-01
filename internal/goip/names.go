package goip

import (
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"golang.org/x/sys/unix"
)

// llIdxA2N is ll_idx_a2n: sscanf(name, "if%u"), so "if3" is ifindex 3 and
// trailing characters after the digits are ignored.
func llIdxA2N(name string) uint32 {
	rest, ok := strings.CutPrefix(name, "if")
	if !ok {
		return 0
	}
	r := cStrtoul(rest, 10)
	if r.end == 0 {
		return 0
	}
	return cint.Low32(r.val)
}

// rtUnspecCst is the name of 0 in the rtnl name tables.
const rtUnspecCst = "unspec"

// The names rtnl_rtprot_a2n, rtnl_rtscope_a2n and rtnl_rttable_a2n know:
// iproute2's built-in tables plus the rt_protos, rt_scopes and rt_tables
// files it ships (etc/iproute2). A name added in a local file, or under
// rt_*.d, is not known here and is refused as an invalid value.
var (
	routeProtoNames = map[string]uint32{
		rtUnspecCst: 0, "redirect": 1, "kernel": 2, "boot": 3, "static": 4,
		"gated": 8, "ra": 9, "mrt": 10, "zebra": 11, "bird": 12, "dnrouted": 13,
		"xorp": 14, "ntk": 15, "dhcp": 16, "keepalived": 18, "babel": 42,
		"ovn": 84, "openr": 99, "bgp": 186, "isis": 187, "ospf": 188,
		"rip": 189, "eigrp": 192,
	}
	routeScopeNames = map[string]uint32{
		"global": 0, "site": 200, "link": 253, "host": 254, "nowhere": 255,
	}
	routeTableNames = map[string]uint32{
		rtUnspecCst: 0, "default": 253, "main": 254, "local": 255,
	}

	// addrProtoNames is rtnl_addrprot_tab; iproute2 ships no rt_addrprotos file.
	addrProtoNames = map[string]uint32{rtUnspecCst: 0, "kernel_lo": 1, "kernel_ra": 2, "kernel_ll": 3}
)

// rtnlNameA2N is the shape the three a2n functions share: the name by
// strcmp, then strtoul base 0 over the whole argument, at most maxVal.
func rtnlNameA2N(names map[string]uint32, arg string, maxVal uint64) (uint32, bool) {
	if v, ok := names[arg]; ok {
		return v, true
	}
	v, ok := cGetUnsigned(arg, 0, maxVal)
	if !ok {
		return 0, false
	}
	return cint.U32From64(v)
}

// rtnlNameA2N8 is rtnlNameA2N at most 255, for the one-byte rtm_scope and
// rtm_protocol.
func rtnlNameA2N8(names map[string]uint32, arg string) (uint8, bool) {
	v, ok := rtnlNameA2N(names, arg, math.MaxUint8)
	if !ok {
		return 0, false
	}
	return cint.U8From64(uint64(v))
}

// vrfTabler is ipvrf_get_table: a VRF device's table, or 0.
type vrfTabler func(name string) (uint32, error)

// routeRealmNames is iproute2 7.2.0's stock etc/iproute2/rt_realms: one
// name, the rest of the file commented out.
var routeRealmNames = map[string]uint32{"cosmos": 0}

// getRtRealmsOrRaw is get_rt_realms_or_raw (ip/rtm_map.c:118): [FROM/]TO,
// each half a stock rt_realms name or 0 to 255 in base 0, FROM in the high
// 16 bits; else get_unsigned in base 0 over the whole argument.
func getRtRealmsOrRaw(arg string) (uint32, bool) {
	if r, ok := getRtRealms(arg); ok {
		return r, true
	}
	v, ok := cGetUnsigned(arg, 0, math.MaxUint32)
	if !ok {
		return 0, false
	}
	return cint.U32From64(v)
}

func getRtRealms(arg string) (uint32, bool) {
	var realms uint32
	if from, to, ok := strings.Cut(arg, "/"); ok {
		f, ok := rtnlNameA2N(routeRealmNames, from, math.MaxUint8)
		if !ok {
			return 0, false
		}
		realms, arg = f<<16, to
	}
	if arg == "" {
		return realms, true
	}
	r, ok := rtnlNameA2N(routeRealmNames, arg, math.MaxUint8)
	if !ok {
		return 0, false
	}
	return realms | r, true
}

// rtnlRtntypeA2N is rtnl_rtntype_a2n (ip/rtm_map.c:59-93), in its order:
// `b` is broadcast and `u` unreachable, not unicast.
func rtnlRtntypeA2N(arg string) (uint8, bool) {
	switch {
	case arg == "local":
		return unix.RTN_LOCAL, true
	case arg == "nat":
		return unix.RTN_NAT, true
	case matchesPrefix(arg, "broadcast"), arg == "brd":
		return unix.RTN_BROADCAST, true
	case matchesPrefix(arg, "anycast"):
		return unix.RTN_ANYCAST, true
	case matchesPrefix(arg, "multicast"):
		return unix.RTN_MULTICAST, true
	case matchesPrefix(arg, "prohibit"):
		return unix.RTN_PROHIBIT, true
	case matchesPrefix(arg, "unreachable"):
		return unix.RTN_UNREACHABLE, true
	case matchesPrefix(arg, "blackhole"):
		return unix.RTN_BLACKHOLE, true
	case matchesPrefix(arg, "xresolve"):
		return unix.RTN_XRESOLVE, true
	case matchesPrefix(arg, "unicast"):
		return unix.RTN_UNICAST, true
	case arg == "throw":
		return unix.RTN_THROW, true
	}
	r := cStrtoul(arg, 0)
	if r.end == 0 || r.end != len(arg) || r.val > math.MaxUint8 {
		return 0, false
	}
	return uint8(r.val), true
}
