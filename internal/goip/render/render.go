// Package render turns decoded netlink objects into the text and JSON `ip`
// prints.
//
// The package is deliberately free of netlink: it takes a decoded
// xtcpnl.LinkInfo (and, later, AddrInfo and RouteInfo) plus a name lookup, and
// returns bytes. That is what makes the formatter testable from a committed
// pcap with no socket, no root and no VM — the same trick iproute2 uses for
// `ip addr showdump` (lib/libnetlink.c:1322).
//
// # What this package does and does not promise
//
// The goip plan's standing decision is that **netlink parity gates and stdout
// is informational**. This package is the informational half, and the
// distinction is not an excuse: every format string here is transcribed from a
// named iproute2 print_* call, and the tests cite the sidecar line each
// expectation reproduces. What it does mean is that a divergence found here is
// a bug report, not a broken build.
//
// Three divergences are known, deliberate, and listed once here rather than
// repeated at each site:
//
//   - **No config files are read.** `ip` resolves device group names through
//     /etc/iproute2/group then /usr/lib/iproute2/group
//     (rtnl_group_initialize, lib/rt_names.c:701-711). The shipped table holds
//     exactly one entry, "0 default", which is baked in below; a host that has
//     added group names will diverge.
//   - **No netns name resolution.** For a link with IFLA_LINK_NETNSID, `ip`
//     calls get_name_from_nsid and prints "link-netns <name>" when /run/netns
//     holds a matching entry, falling back to "link-netnsid <id>". Resolving
//     the name costs an RTM_GETNSID exchange per namespace, which would be
//     side traffic inside a parity capture window, so goip always prints the
//     numeric form. The committed sidecar happens to print the numeric form
//     too, because /run/netns was empty on the capture host.
//   - **`ip -d` detail attributes are not rendered at all**, by scope. The
//     committed sidecars were captured with `-d`, so a naive diff against them
//     shows a large difference that is expected; the plan's Item 7 adds plain
//     sidecars as the matched pair.
//   - **No SIOCGIFTXQLEN fallback**, and none in the pinned `ip` either.
//     When a reply carries no IFLA_TXQLEN — `ip -6 addr show`, whose replies
//     come from the kernel's inet6_dump_ifinfo — both print no qlen. iproute2
//     7.1.0 fell back to an ioctl there and printed "qlen 1000"; 7.2.0
//     removed the fallback with the change described at RenderQlenZero.
//
// # One version skew that changes output
//
// See RenderQlenZero.
package render

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"golang.org/x/sys/unix"
)

// RenderQlenZero selects which iproute2 generation's qlen behavior to
// reproduce, and it exists because the two disagree on a real link.
//
// iproute2 commit faceb326 "ip: drop unnecessary fallback to ioctl for tx
// queue length", first released in 7.2.0, rewrote print_queuelen. Before it:
//
//	if (qlen)
//		print_int(PRINT_ANY, "txqlen", "qlen %d", qlen);
//
// After it, the guard is gone and the print is unconditional once
// IFLA_TXQLEN is present (ip/ipaddress.c:160-167 in 7.2.0). So a zero txqlen
// prints nothing on 7.1.0 and "qlen 0" on 7.2.0.
//
// This is not hypothetical: in the testdata/7_1_4 fixtures, captured with
// 7.1.0, docker0, br-3a5828b2963a and veth179a698 all carry IFLA_TXQLEN with
// value 0, and ip_link_n's stanzas for all three end at "group default " with
// no qlen.
//
// true — the default and the parity target, iproute2 7.2.0 — prints the zero.
// false reproduces 7.1.0, for the fixtures captured with it. The knob exists
// so the difference is a named, flippable fact with a test row on each side,
// rather than a silent choice.
//
// # The same commit removed the ioctl fallback, which this knob does not cover
//
// faceb326 removed 22 lines and added 3. The guard above is the small half;
// the large half is an ioctl fallback for when IFLA_TXQLEN is absent
// altogether:
//
//	strcpy(ifr.ifr_name, rta_getattr_str(tb[IFLA_IFNAME]));
//	if (ioctl(s, SIOCGIFTXQLEN, &ifr) < 0) { … }
//	qlen = ifr.ifr_qlen;
//
// That path is unreachable on every command whose replies come from
// rtnl_dump_ifinfo. It was live on `ip -6 addr show`, whose replies come from
// inet6_dump_ifinfo and carry no IFLA_TXQLEN, so 7.1.0 printed "qlen 1000"
// for lo from an ioctl. goip never prints the ioctl value (see the package
// doc), and with 7.2.0 neither does `ip`.
var RenderQlenZero = true

// RenderBondLacpStrict is whether bond `-d` prints IFLA_BOND_LACP_STRICT.
//
// iproute2 commit 30365d09 "ip/bond: add lacp_strict support", first released
// in 7.3.0, added the attribute to bond_print_opt with print_on_off, after
// all_slaves_active (ip/iplink_bond.c:654-656 in 7.3.0). 7.2.0's IFLA_BOND_MAX
// stops before it, so parse_rtattr_nested drops it and nothing is printed,
// although a 7.3 kernel sends it on every bond.
//
// true, the default and the parity target, iproute2 7.3.0, prints it; false
// reproduces 7.2.0 and earlier, for the corpora captured with them.
var RenderBondLacpStrict = true

// RenderBondPartnerU8 is whether the bond slave's AD partner port state is
// printed as iproute2 7.2.0 read it, the bare octet (rta_getattr_u8), rather
// than the u16 the attribute carries.
//
// iproute2 read IFLA_BOND_SLAVE_AD_PARTNER_OPER_PORT_STATE with
// rta_getattr_u8 until 4f49441d (with 0067cbc8 and 075f1b6f), first released
// in 7.3.0, which reads the u16. Every value the kernel produces fits in
// the eight LACP state bits, so the two agree on kernel input — the
// difference needs a crafted attribute: 0x0100 prints 0 at u8 and 256 at
// u16, 0x013f prints 63 and 319. The u8 read is the low byte on a
// little-endian host, as rta_getattr_u8 is on the corpus VMs; big-endian
// hosts are out of scope.
//
// false, the default and the parity target, is 7.3.0's u16; true reproduces
// 7.2.0 and earlier. Unlike its siblings the knob names the older behavior,
// because that is what it switches on — the GOIP_IP730 seam maps both ways.
var RenderBondPartnerU8 = false

// RenderNhDstPort is whether a nexthop renders as iproute2 7.3.0's does.
//
// iproute2 commit ad2b2d95 "ip nexthop: support fdb destination port", first
// released in 7.3.0, changed print_null's format from "fdb" to "fdb " and
// added "dst_port %u " after it for a nonzero NHA_DST_PORT
// (ip/ipnexthop.c:597-602 in 7.3.0). 7.2.0 ends an fdb line "fdb\n" and
// prints no port.
//
// true, the default and the parity target, is 7.3.0's; false reproduces
// 7.2.0 and earlier.
var RenderNhDstPort = true

// NameTab is what a renderer needs from the interface index cache, and no
// more: iproute2's ll_index_to_name, ll_index_to_flags and ll_index_to_type.
//
// It is an interface here rather than a concrete type so this package stays
// free of the netlink socket the real cache is filled from, and so the
// formatter tests can supply a fixed map.
type NameTab interface {
	// Numeric is -N, which every lookup of a name for a number tests.
	Numeric() Numeric

	// Units is -h and -iec, which print_num's callers test.
	Units() Units

	// IndexToName resolves an interface index to a name, with iproute2's
	// fallbacks: "*" for index 0 (lib/ll_map.c:313) and "if%u" for an index
	// that is not in the cache (:327).
	IndexToName(idx int32) string

	// IndexToFlags returns the cached ifi_flags for an index, or -1 when the
	// index is not cached, exactly as ll_index_to_flags does
	// (lib/ll_map.c:343-352). The -1 is load-bearing and must not be
	// normalized to 0 — see LinkView's M-DOWN handling.
	IndexToFlags(idx int32) int64

	// IndexToType returns the cached ifi_type for an index, or 0
	// (ll_index_to_type, lib/ll_map.c).
	//
	// It exists for exactly one caller, and the asymmetry is the reason. A
	// link renders its own address with its own ifi_type, straight off the
	// message being printed. A NEIGHBOR has no type of its own — struct ndmsg
	// carries none — so print_neigh formats NDA_LLADDR with the type of the
	// neighbor's DEVICE, via ll_index_to_type(r->ndm_ifindex)
	// (ip/ipneigh.c:428-430). Resolving that needs a lookup, and this is it.
	//
	// Unlike IndexToFlags there is no sentinel, and none is needed:
	// ll_index_to_type answers 0 on a miss, and 0 is ARPHRD_NETROM, which has
	// no special case in ll_addr_n2a. A cache miss and an unremarkable type
	// therefore render identically, so nothing downstream has to tell them
	// apart.
	IndexToType(idx int32) uint16
}

// operStates are the RFC 2863 names, indexed by IFLA_OPERSTATE.
// ip/ipaddress.c:120-123.
var operStates = [...]string{
	"UNKNOWN", "NOTPRESENT", "DOWN", "LOWERLAYERDOWN",
	"TESTING", "DORMANT", "UP",
}

// linkModes are IFLA_LINKMODE's names. ip/ipaddress.c:170-172.
var linkModes = [...]string{"DEFAULT", "DORMANT"}

// linkFlagNames is the IFF_* table in the order print_link_flags emits it,
// which is NOT numeric order — ip/ipaddress.c:94-111. UP comes after
// NOTRAILERS and before LOWER_UP, so `<BROADCAST,MULTICAST,UP,LOWER_UP>`
// rather than `<UP,BROADCAST,MULTICAST,LOWER_UP>`. Reordering this table
// changes output on every link in the fixture.
//
// IFF_RUNNING is absent on purpose: print_link_flags consumes it to decide
// NO-CARRIER and then clears it, so it never appears as a token of its own.
var linkFlagNames = []struct {
	bit  uint32
	name string
}{
	{unix.IFF_LOOPBACK, "LOOPBACK"},
	{unix.IFF_BROADCAST, "BROADCAST"},
	{unix.IFF_POINTOPOINT, "POINTOPOINT"},
	{unix.IFF_MULTICAST, "MULTICAST"},
	{unix.IFF_NOARP, "NOARP"},
	{unix.IFF_ALLMULTI, "ALLMULTI"},
	{unix.IFF_PROMISC, "PROMISC"},
	{unix.IFF_MASTER, "MASTER"},
	{unix.IFF_SLAVE, "SLAVE"},
	{unix.IFF_DEBUG, "DEBUG"},
	{unix.IFF_DYNAMIC, "DYNAMIC"},
	{unix.IFF_AUTOMEDIA, "AUTOMEDIA"},
	{unix.IFF_PORTSEL, "PORTSEL"},
	{unix.IFF_NOTRAILERS, "NOTRAILERS"},
	{unix.IFF_UP, "UP"},
	{unix.IFF_LOWER_UP, "LOWER_UP"},
	{unix.IFF_DORMANT, "DORMANT"},
	{unix.IFF_ECHO, "ECHO"},
}

// FlagTokens renders ifi_flags the way print_link_flags does
// (ip/ipaddress.c:84-118), returning the tokens without the surrounding
// angle brackets so the JSON renderer can use the same list.
//
// The three rules that are easy to get wrong, all transcribed rather than
// inferred:
//
//   - **NO-CARRIER is synthetic and comes first.** It is emitted when IFF_UP
//     is set and IFF_RUNNING is clear — an administratively-up link with no
//     carrier — and there is no IFF_NO_CARRIER bit behind it.
//   - **IFF_RUNNING is then cleared and never named.** virbr0 in the committed
//     dump is the case: flags 0x1003, UP without RUNNING, rendering
//     `<NO-CARRIER,BROADCAST,MULTICAST,UP>`.
//   - **Unrecognized bits are printed as bare lowercase hex**, with no name
//     and no separator of their own (`print_hex(PRINT_ANY, NULL, "%x", flags)`
//     after the table). They are a token here so the join handles the comma.
//
// mdown is print_name_and_link's return value; see LinkView.
// The result is never nil: a link with no flags prints `"flags":[]`.
func FlagTokens(flags uint32, mdown bool) []string {
	out := []string{}
	if flags&unix.IFF_UP != 0 && flags&unix.IFF_RUNNING == 0 {
		out = append(out, "NO-CARRIER")
	}
	rest := flags & ^uint32(unix.IFF_RUNNING)
	for _, f := range linkFlagNames {
		if rest&f.bit != 0 {
			rest &= ^f.bit
			out = append(out, f.name)
		}
	}
	if rest != 0 {
		out = append(out, strconv.FormatUint(uint64(rest), 16))
	}
	if mdown {
		out = append(out, "M-DOWN")
	}
	return out
}

// operStateName is print_operstate's text form: a name from the table, or
// `%#llx` for a state the table does not cover (ip/ipaddress.c:125-149).
func operStateName(state uint8) string {
	if int(state) < len(operStates) {
		return operStates[state]
	}
	return fmt.Sprintf("%#x", state)
}

// linkModeName is print_linkmode's text form, falling back to the decimal
// index (ip/ipaddress.c:174-188).
func linkModeName(mode uint8) string {
	if int(mode) < len(linkModes) {
		return linkModes[mode]
	}
	return strconv.FormatUint(uint64(mode), 10)
}

// OperStateNames is a copy of the operstate table, indexed by
// IFLA_OPERSTATE: get_operstate's names for `link set state`.
func OperStateNames() []string { return slices.Clone(operStates[:]) }

// LinkModeNames is a copy of the link mode table, indexed by IFLA_LINKMODE:
// get_link_mode's names for `link set mode`.
func LinkModeNames() []string { return slices.Clone(linkModes[:]) }

// groupZeroName is the sole entry of the group table iproute2 ships
// (etc/iproute2/group: "0 default"). It is named rather than inlined because
// the package spells the same six letters for three unrelated things — this
// netdev group, RT_TABLE_DEFAULT, and the wildcard route prefix
// (routePrefixWildcard) — and only a name distinguishes them at the call site.
const groupZeroName = "default"

// groupName is rtnl_group_n2a over the table iproute2 actually ships, which
// has exactly one entry. Anything else falls through to the decimal id, which
// is also what `ip` does on a host with no group file at all
// (lib/rt_names.c:748-768).
func groupName(group uint32) string {
	if group == 0 {
		return groupZeroName
	}
	return groupNumber(group)
}

// groupNumber is rtnl_group_n2a's %d of an int: a group over 2147483647 is
// negative (NF3 in docs/netlink/upstream/iproute2-number-formats.md).
func groupNumber(group uint32) string {
	return strconv.Itoa(int(cint.Int(group)))
}

// joinFlags wraps FlagTokens' output in the angle brackets and trailing space
// print_link_flags closes with (`close_json_array(PRINT_ANY, "> ")`).
func joinFlags(tokens []string) string {
	return "<" + strings.Join(tokens, ",") + "> "
}
