package xtcpnl

import (
	"bytes"
	"encoding/binary"
	"errors"
	"net/netip"

	"golang.org/x/sys/unix"
)

// IfInfomsg mirrors the kernel's `struct ifinfomsg` — the family header of an
// RTM_*LINK message.
//
//	struct ifinfomsg {
//		unsigned char	ifi_family;
//		unsigned char	__ifi_pad;
//		unsigned short	ifi_type;
//		int		ifi_index;
//		unsigned	ifi_flags;
//		unsigned	ifi_change;
//	};
//
// Reference: https://github.com/torvalds/linux/blob/master/include/uapi/linux/rtnetlink.h
type IfInfomsg struct {
	Family uint8  // 1
	Pad    uint8  // 1
	Type   uint16 // 2
	Index  int32  // 4
	Flags  uint32 // 4
	Change uint32 // 4 = 16 ( 16 / 4 = 4 )
}

const (
	IfInfomsgSizeCst = 16
	IfInfomsgReadCst = IfInfomsgSizeCst
)

var (
	ErrIfInfomsgSmall = errors.New("data too small for IfInfomsg")
)

// DeserializeIfInfomsg does a binary read of an IfInfomsg with a basic length
// check.
func DeserializeIfInfomsg(data []byte, m *IfInfomsg) (n int, err error) {
	if len(data) < IfInfomsgSizeCst {
		return 0, ErrIfInfomsgSmall
	}

	m.Family = data[0]
	m.Pad = data[1]
	m.Type = binary.LittleEndian.Uint16(data[2:4])
	m.Index = int32(binary.LittleEndian.Uint32(data[4:8]))
	m.Flags = binary.LittleEndian.Uint32(data[8:12])
	m.Change = binary.LittleEndian.Uint32(data[12:16])

	return IfInfomsgReadCst, nil
}

// IF_OPER_* are the RFC 2863 operational states carried in IFLA_OPERSTATE.
// golang.org/x/sys/unix does not export them (unlike IFLA_OPERSTATE itself), so
// they are declared here from the kernel UAPI, as RtaNhID is in
// xtcpnl_rtmsg.go.
//
// Reference: https://github.com/torvalds/linux/blob/master/include/uapi/linux/if.h
const (
	IfOperUnknown        uint8 = 0
	IfOperNotPresent     uint8 = 1
	IfOperDown           uint8 = 2
	IfOperLowerLayerDown uint8 = 3
	IfOperTesting        uint8 = 4
	IfOperDormant        uint8 = 5
	IfOperUp             uint8 = 6
)

// IflaNetnsImmutable is IFLA_NETNS_IMMUTABLE, the u8 behind `ip -d`'s
// "netns-immutable" token. Declared here because golang.org/x/sys/unix does not
// export it, as NdaFlagsExt is in xtcpnl_ndmsg.go.
//
// The value is 67, and it is the one detail attribute whose number had to be
// counted rather than looked up. x/sys stops four short of it: its IFLA_* run
// ends at IFLA_GRO_IPV4_MAX_SIZE = 0x40, and the enum continues IFLA_DPLL_PIN
// 65, IFLA_MAX_PACING_OFFLOAD_HORIZON 66, IFLA_NETNS_IMMUTABLE 67,
// IFLA_HEADROOM 68, IFLA_TAILROOM 69. TestIflaNetnsImmutableValue pins that
// offset against the last constant x/sys does define.
//
// The count is also confirmed on the wire, which is worth more than the
// arithmetic: in netlink_route_getlink.pcap attribute 67 arrives as a u8 equal
// to 1 on lo and 0 on nlmon0 and goip0, and the committed ip_link_n sidecar
// prints "netns-immutable" on lo and on neither of the others. A miscount would
// have to reproduce that split by accident.
//
// Reference: https://github.com/torvalds/linux/blob/master/include/uapi/linux/if_link.h
const IflaNetnsImmutable uint16 = 67

// IN6_ADDR_GEN_MODE_* are IFLA_INET6_ADDR_GEN_MODE's values — `ip -d`'s
// "addrgenmode" token. x/sys/unix exports the attribute type and none of the
// values.
//
// Reference: https://github.com/torvalds/linux/blob/master/include/uapi/linux/if_link.h
const (
	In6AddrGenModeEUI64         uint8 = 0
	In6AddrGenModeNone          uint8 = 1
	In6AddrGenModeStablePrivacy uint8 = 2
	In6AddrGenModeRandom        uint8 = 3
)

// U32Attr is a __u32 attribute whose ABSENCE and whose ZERO render differently.
//
// LinkInfo spells that distinction as an `X uint32` beside a `HasX bool` — see
// MTU/HasMTU, TxQLen/HasTxQLen, Group/HasGroup. This type exists because
// LinkDetail below needs the same distinction ten times over, and twenty
// parallel fields is a wall rather than a struct. Where there is one of
// something the pair reads better; where there are ten, a named type does.
//
// The distinction is not theoretical here, and it is not "zero is rare" either:
// `ip -d link show` prints "promiscuity 0 allmulti 0 minmtu 0 maxmtu 0" on lo,
// so zero is the COMMON rendered value. What has to be told apart from it is a
// reply that carried no such attribute at all — which is every link in an
// AF_INET6 link dump, whose six attributes are listed at LinkInfo.TxQLen. The
// committed ip_addr_v6_n sidecar is that case rendered: `ip -d -6 addr show`
// restores the link/ line and prints not one detail token after it.
type U32Attr struct {
	Value   uint32
	Present bool
}

// setU32 fills a from the first four bytes of val, or leaves it absent when the
// attribute is short. A short attribute is treated as absent rather than as
// zero for the same reason the pair exists at all.
func (a *U32Attr) setU32(val []byte) {
	if len(val) < 4 {
		return
	}
	a.Value = binary.LittleEndian.Uint32(val[0:4])
	a.Present = true
}

// LinkDetail is the group of attributes print_linkinfo reads only under `ip -d`
// (ip/ipaddress.c:1153-1284), kept together because they are decoded
// unconditionally and rendered conditionally.
//
// # The attributes arrive whether or not -d was asked for
//
// Nothing in the request selects them: `ip link show` and `ip -d link show`
// send the same 40-byte datagram, because show_details never reaches filt_mask
// (ip/ipaddress.c:2017-2026 tests filter.vfinfo and show_stats and nothing
// else). Every reply in netlink_route_getlink.pcap already carries all of
// these. So -d is a pure render flag, and the whole of its cost is here and in
// render.LinkDetailView — which is why `ip -d link show` needed no capture.
//
// # Field order is print order
//
// The fields are in the order print_linkinfo emits them, which is a contract
// and not a preference: the tokens run together on one line, so a renderer that
// walks this struct in declaration order produces the right line. The two runs
// of U32Attr are contiguous for the same reason — render walks each as a table.
//
// # What is deliberately not here
//
// IFLA_DPLL_PIN, IFLA_MAX_PACING_OFFLOAD_HORIZON, IFLA_HEADROOM and
// IFLA_TAILROOM all arrive in the committed dump and none is decoded, because
// no iproute2 release up to 7.2.0 prints any of them.
//
// IFLA_DPLL_PIN is the one worth a sentence, because iproute2 7.3.0 DOES
// print it: 20e860c6 "ip: display DPLL pin information in link details"
// added `dpll-pin N` after parentdev (ip/ipaddress.c:1273-1283 in 7.3.0). It
// would print nothing here anyway, because in the committed dump, and on
// every link a VM has, the attribute arrives as a ZERO-LENGTH nest and the
// token needs DPLL_A_PIN_ID inside it. Only a NIC with a DPLL recovered-clock
// pin fills it.
//
// The per-kind IFLA_INFO_DATA blob is also not here; see LinkInfo.HasInfoData
// for why its PRESENCE is recorded when its contents are not.
type LinkDetail struct {
	// The first run, printed before the link kind.
	Promiscuity U32Attr // IFLA_PROMISCUITY — "promiscuity %u "
	AllMulti    U32Attr // IFLA_ALLMULTI — "allmulti %u "
	MinMTU      U32Attr // IFLA_MIN_MTU — "minmtu %u "
	MaxMTU      U32Attr // IFLA_MAX_MTU — "maxmtu %u "

	// NetnsImmutable is IFLA_NETNS_IMMUTABLE, and it is a plain bool where
	// everything around it carries presence, because iproute2 tests the VALUE:
	// `if (tb[X] && rta_getattr_u8(tb[X]))` (ip/ipaddress.c:1176-1179). All
	// three links in the committed dump carry the attribute and only lo carries
	// a 1, so presence would print the token three times where `ip` prints it
	// once.
	NetnsImmutable bool

	// AddrGenMode is IFLA_AF_SPEC -> AF_INET6 -> IFLA_INET6_ADDR_GEN_MODE, the
	// "addrgenmode" token, and it is the only field here that comes from a
	// two-level nest rather than a top-level attribute.
	//
	// It is also the only one `ip addr show` does not print even under -d:
	// print_af_spec is guarded by `do_link && tb[IFLA_AF_SPEC]`
	// (ip/ipaddress.c:1185-1186), and do_link is set only by the `ip link show`
	// entry point. The committed pair says it plainly — ip_link_n has
	// "addrgenmode eui64" on every link and ip_addr_n has it on none — which is
	// why render keeps this token behind a flag of its own.
	AddrGenMode    uint8
	HasAddrGenMode bool

	// The second run, printed after the link kind.
	NumTxQueues    U32Attr // IFLA_NUM_TX_QUEUES — "numtxqueues %u "
	NumRxQueues    U32Attr // IFLA_NUM_RX_QUEUES — "numrxqueues %u "
	GSOMaxSize     U32Attr // IFLA_GSO_MAX_SIZE — "gso_max_size %u "
	GSOMaxSegs     U32Attr // IFLA_GSO_MAX_SEGS — "gso_max_segs %u "
	TSOMaxSize     U32Attr // IFLA_TSO_MAX_SIZE — "tso_max_size %u "
	TSOMaxSegs     U32Attr // IFLA_TSO_MAX_SEGS — "tso_max_segs %u "
	GROMaxSize     U32Attr // IFLA_GRO_MAX_SIZE — "gro_max_size %u "
	GSOIPv4MaxSize U32Attr // IFLA_GSO_IPV4_MAX_SIZE — "gso_ipv4_max_size %u "
	GROIPv4MaxSize U32Attr // IFLA_GRO_IPV4_MAX_SIZE — "gro_ipv4_max_size %u "

	// The tail, which is physical-device territory: none of these appears on
	// any link in the 7_1_4 guest topology, and four of them appear in the
	// 7_1_8 host dump on the three real NICs.
	PhysPortName     string // IFLA_PHYS_PORT_NAME — "portname %s "
	PhysPortID       []byte // IFLA_PHYS_PORT_ID — "portid %s ", lower hex
	PhysSwitchID     []byte // IFLA_PHYS_SWITCH_ID — "switchid %s ", lower hex
	ParentDevBusName string // IFLA_PARENT_DEV_BUS_NAME — "parentbus %s "
	ParentDevName    string // IFLA_PARENT_DEV_NAME — "parentdev %s "
}

// LinkInfo is the subset of an RTM_*LINK message xtcp2 keeps: the interface
// index, flags, and name (IFLA_IFNAME), used to label addresses/routes per
// link, plus the state fields a link up/down event turns on.
//
// Change (ifi_change) is a mask of which IFF_* bits this particular message
// reports as having changed. A full dump reply carries 0; a notification
// triggered by `ip link set dev X down` carries IFF_UP. It is therefore the way
// to tell "this link happens to be down" from "this link just went down".
//
// OperState and Carrier come from optional attributes: both read 0 when the
// attribute is absent, which for OperState coincides with the real value
// IfOperUnknown. Prefer the Flags-derived helpers (IsUp, IsAdminDown,
// IsCarrierDown) for decisions, since ifi_flags is always present.
//
// The second group of fields is what `ip link show` needs to render a line at
// all, and each is present in the committed 7.1.8 link dump:
//
//	Address/Broadcast  the MAC and its broadcast — "link/ether aa:.. brd ff:.."
//	Qdisc              "qdisc noqueue"
//	TxQLen             "qlen 1000"; `ip` omits the word entirely when 0
//	LinkMode           "mode DEFAULT" (0) or "mode DORMANT" (1)
//	Group              "group default" (0)
//	Link               the peer index behind the "@if2" suffix on a veth
//	Master             the enslaving bridge — "master br-3a5828b2963a"
//	Kind               IFLA_LINKINFO -> IFLA_INFO_KIND: "veth", "bridge", "nlmon"
//
// Index 0 is not a valid interface index, so Master == 0 means the attribute
// was absent. Link does NOT work that way — see HasLink. IFLA_LINK_NETNSID
// needs the explicit HasLinkNetnsID because -1 is a value the kernel really
// sends, meaning "the peer is in a netns I cannot name" — iproute2 prints
// "link-netnsid unknown" for it, which is a different line from printing
// nothing.
type LinkInfo struct {
	Index        int32
	Flags        uint32
	Name         string
	Change       uint32 // ifi_change — which IFF_* bits this message reports changing
	Type         uint16 // ifi_type — ARPHRD_* (ARPHRD_ETHER, ARPHRD_LOOPBACK, …)
	OperState    uint8  // IFLA_OPERSTATE (IF_OPER_*); IfOperUnknown if absent
	HasOperState bool   // IFLA_OPERSTATE present (zero is IF_OPER_UNKNOWN)
	Carrier      uint8  // IFLA_CARRIER (0/1); 0 if absent
	HasCarrier   bool   // IFLA_CARRIER present (zero is legitimate)
	MTU          uint32 // IFLA_MTU; 0 if absent
	HasMTU       bool   // IFLA_MTU present

	Address   []byte // IFLA_ADDRESS — the hardware address; nil if absent
	Broadcast []byte // IFLA_BROADCAST; nil if absent

	// PermAddress is IFLA_PERM_ADDRESS, the address the device was born with
	// — `ip`'s " permaddr …" token. nil if absent.
	//
	// It is rendered CONDITIONALLY, unlike the two above: `ip` prints it only
	// when it is absent-from or different-to IFLA_ADDRESS
	// (ip/ipaddress.c:1094-1111), so on an ordinary NIC whose MAC has never
	// been overridden it decodes to a value and prints nothing. See
	// LinkInfo.PermAddrDiffers, which is that test and not a nil check.
	PermAddress []byte
	Qdisc       string // IFLA_QDISC
	Kind        string // IFLA_LINKINFO -> IFLA_INFO_KIND

	// IfAlias is IFLA_IFALIAS, `ip link set alias`'s text and ip's
	// "alias %s" line. The kernel dumps it NUL-terminated and only when
	// set (rtnl_fill_ifinfo); iproute2 sends it without the NUL.
	IfAlias string

	// ProtoDown is IFLA_PROTO_DOWN, `protodown on|off`; HasProtoDown is its
	// presence, which gates print_proto_down as a whole.
	ProtoDown    uint8
	HasProtoDown bool
	// ProtoDownReason is IFLA_PROTO_DOWN_REASON's
	// IFLA_PROTO_DOWN_REASON_VALUE, a u32 bit per reason. The kernel sends
	// the nest only when the value is non-zero. HasProtoDownReason is the
	// nest's presence, HasProtoDownReasonValue the value's.
	ProtoDownReason                             uint32
	HasProtoDownReason, HasProtoDownReasonValue bool

	// SlaveKind is IFLA_LINKINFO -> IFLA_INFO_SLAVE_KIND: what this link is to
	// its master, rather than what it is in itself. print_linktype emits it as
	// a second continuation line under -d (ip/ipaddress.c:250-258), so a
	// bridge port shows "veth" on one line and "bridge_slave" on the next.
	//
	// This holds the WIRE value, which for that bridge port is "bridge" and
	// not "bridge_slave". The suffix lives in iproute2's format string —
	// `"    %s_slave "` — so it reaches the text form and not the `-j` one,
	// and reproducing that split is the renderer's job rather than the
	// decoder's. See render.LinkView.detailText.
	SlaveKind string

	// HasInfoData and HasInfoSlaveData record that IFLA_INFO_DATA or
	// IFLA_INFO_SLAVE_DATA was in the nest, whether or not its kind is one
	// goip decodes.
	//
	// The contents are decoded kind by kind, never wholesale: they are the
	// per-kind blob iproute2 hands to one of forty print_opt implementations,
	// and each kind is admitted only with a captured fixture to ground it.
	// The decoded kinds each have a field below (VrfTable, Bond, Bridge, Vlan,
	// and on through Netkit); every other kind's blob stays opaque. The
	// PRESENCE is in scope because it is exactly the condition under which a
	// -d render that stopped at the kind token would be WRONG rather than
	// merely short — print_linktype prints the kind and then
	// the whole of print_opt's output on the same line. render.LinkDetailView
	// reads these to refuse instead of truncating.
	//
	// Measured on the corpus: every link in the 7_1_4 guest topology has an
	// IFLA_LINKINFO holding IFLA_INFO_KIND alone, so nothing there is refused.
	HasInfoData      bool
	HasInfoSlaveData bool

	// HasLinkInfo records that IFLA_LINKINFO itself was present, whatever it
	// held. match_link_kind (ip/ipaddress.c:221-227) refuses a link with no
	// IFLA_LINKINFO before it compares kinds, and compares a missing kind as
	// "": so `ip addr show type _slave` keeps an unenslaved dummy (a nest with
	// no IFLA_INFO_SLAVE_KIND) and drops lo (no nest at all). Kind and
	// SlaveKind being empty cannot tell those two apart.
	HasLinkInfo bool

	// VrfTable and VrfPortTable are the VRF routing table id. VrfTable is
	// IFLA_INFO_DATA -> IFLA_VRF_TABLE when Kind is "vrf" (vrf_print_opt,
	// ip/iplink_vrf.c:55); VrfPortTable is IFLA_INFO_SLAVE_DATA ->
	// IFLA_VRF_PORT_TABLE when SlaveKind is "vrf" (vrf_slave_print_opt, :67).
	VrfTable     U32Attr
	VrfPortTable U32Attr

	// Bond is IFLA_INFO_DATA decoded when Kind is "bond"; BondSlave is
	// IFLA_INFO_SLAVE_DATA decoded when SlaveKind is "bond" — a port of one.
	// nil otherwise. See xtcpnl_bond.go.
	Bond      *BondInfo
	BondSlave *BondSlaveInfo

	// Bridge is IFLA_INFO_DATA decoded when Kind is "bridge"; BridgeSlave is
	// IFLA_INFO_SLAVE_DATA decoded when SlaveKind is "bridge" — a port of
	// one. nil otherwise. See xtcpnl_bridge.go and xtcpnl_bridge_slave.go.
	Bridge      *BridgeInfo
	BridgeSlave *BridgeSlaveInfo
	// Vlan is IFLA_INFO_DATA decoded when Kind is "vlan".
	Vlan *VlanInfo
	// Macvlan is IFLA_INFO_DATA decoded when Kind is "macvlan" or
	// "macvtap", which share the attributes.
	Macvlan *MacvlanInfo
	// Ipvlan is IFLA_INFO_DATA decoded when Kind is "ipvlan" or "ipvtap".
	Ipvlan *IpvlanInfo
	// Vxlan is IFLA_INFO_DATA decoded when Kind is "vxlan".
	Vxlan *VxlanInfo
	// Geneve is IFLA_INFO_DATA decoded when Kind is "geneve".
	Geneve *GeneveInfo
	// Bareudp is IFLA_INFO_DATA decoded when Kind is "bareudp".
	Bareudp *BareudpInfo
	// Amt is IFLA_INFO_DATA decoded when Kind is "amt".
	Amt *AmtInfo
	// Gtp is IFLA_INFO_DATA decoded when Kind is "gtp".
	Gtp *GtpInfo
	// Gre is IFLA_INFO_DATA decoded when Kind is "gre", "gretap",
	// "erspan", "ip6gre", "ip6gretap" or "ip6erspan".
	Gre *GreInfo
	// Iptun is IFLA_INFO_DATA decoded when Kind is "ipip", "sit" or
	// "ip6tnl".
	Iptun *IptunInfo
	// Vti is IFLA_INFO_DATA decoded when Kind is "vti" or "vti6".
	Vti *VtiInfo
	// Xfrm is IFLA_INFO_DATA decoded when Kind is "xfrm".
	Xfrm *XfrmLinkInfo
	// Hsr is IFLA_INFO_DATA decoded when Kind is "hsr".
	Hsr *HsrInfo
	// Netkit is IFLA_INFO_DATA decoded when Kind is "netkit".
	Netkit *NetkitInfo
	// Ovpn is IFLA_INFO_DATA decoded when Kind is "ovpn".
	Ovpn *OvpnInfo
	// Macsec is IFLA_INFO_DATA decoded when Kind is "macsec".
	Macsec *MacsecLinkInfo

	Link int32 // IFLA_LINK — peer/lower interface index

	// HasLink separates "IFLA_LINK absent" from "IFLA_LINK carrying 0", which
	// are two different renders and not one.
	//
	// Index 0 is not a valid interface index, so it is tempting to read Link
	// == 0 as absence — and print_name_and_link does not
	// (lib/utils.c:1309-1337). It tests the attribute first and the value
	// second: absent prints no suffix at all, while present-and-zero prints
	// the literal "@NONE" and, in JSON, "link": null. A tunnel device sits on
	// no underlying interface and sends exactly the second form, so every link
	// in the tunnel capture set is "@NONE".
	HasLink bool

	Master         int32 // IFLA_MASTER — enslaving interface index; 0 if absent
	LinkNetnsID    int32 // IFLA_LINK_NETNSID; only meaningful with HasLinkNetnsID
	HasLinkNetnsID bool  // IFLA_LINK_NETNSID present (the value may be -1)
	LinkMode       uint8 // IFLA_LINKMODE — IF_LINK_MODE_DEFAULT / _DORMANT
	HasLinkMode    bool  // IFLA_LINKMODE present (zero is DEFAULT)

	// TxQLen/Group carry presence flags because zero is a legal value for
	// both and "absent" renders differently from "zero".
	//
	// Three of the eleven links in the committed dump carry IFLA_TXQLEN with
	// value 0 (docker0, br-3a5828b2963a, veth179a698) while a whole class of
	// reply carries no IFLA_TXQLEN at all: an RTM_GETLINK dump whose
	// ifi_family is AF_INET6 is answered by the kernel's inet6_dump_ifinfo
	// (net/ipv6/addrconf.c) rather than rtnl_dump_ifinfo, and that function
	// emits only IFLA_IFNAME, IFLA_ADDRESS, IFLA_MTU, IFLA_LINK,
	// IFLA_OPERSTATE and IFLA_PROTINFO. Measured, not inferred: the 11 link
	// replies to `ip -6 addr show` in netlink_route_getaddr.pcap carry six
	// attribute types against the AF_INET run's forty-six.
	//
	// iproute2 distinguishes the two cases by testing tb[IFLA_TXQLEN] and
	// tb[IFLA_GROUP] for presence (ip/ipaddress.c:1045,1155), so a decoder
	// that collapses absent to zero cannot render either command correctly.
	TxQLen    uint32 // IFLA_TXQLEN; only meaningful with HasTxQLen
	HasTxQLen bool   // IFLA_TXQLEN present (the value may be 0)
	Group     uint32 // IFLA_GROUP; only meaningful with HasGroup
	HasGroup  bool   // IFLA_GROUP present (the value may be 0)
	// Event is IFLA_EVENT, which the kernel puts only in a notification and
	// only when the event is not IFLA_EVENT_NONE (rtnl_fill_ifinfo), so a
	// dump never carries it. `ip monitor` prints it (print_link_event).
	Event    uint32
	HasEvent bool

	// AltNames are the IFLA_ALT_IFNAME entries inside IFLA_PROP_LIST, in wire
	// order — `ip`'s "altname" continuation lines. nil when the link has none,
	// which is the common case: 4 of the 11 links in the committed dump carry
	// one. Unlike every other field here this is a slice, because a link may
	// hold several alternative names and iproute2 prints one line per name
	// rather than picking one.
	AltNames []string

	// Stats is IFLA_STATS64, or IFLA_STATS widened, or nil when the reply
	// carried neither — which is every reply to a request that set
	// RTEXT_FILTER_SKIP_STATS, i.e. everything but `ip -s`. See
	// xtcpnl_link_stats.go for the selection and length rules, which are
	// iproute2's, not this package's.
	//
	// A pointer, and the only one in this struct, for two reasons that point
	// the same way. RtnlLinkStats64 is 200 bytes against the rest of LinkInfo
	// put together, and LinkInfo is copied per link on every dump — a dump of
	// a few hundred interfaces would pay that on every reply to carry a field
	// that is nil in all of them. And nil already means "absent", so this is
	// the one field that needs no Has* companion.
	Stats *RtnlLinkStats64

	// StatsIs64 records which attribute Stats came from: true for
	// IFLA_STATS64, false for a widened IFLA_STATS. Meaningless when Stats is
	// nil.
	//
	// It exists because the choice is observable in `ip -j` output and
	// nowhere else. __print_link_stats passes get_rtnl_link_stats_rta's
	// return value through as the JSON object name — `(ret == sizeof(*s)) ?
	// "stats64" : "stats"` (ip/ipaddress.c:836) — so the same counters appear
	// under a different key depending on which attribute the kernel sent.
	// The text form is identical either way, which is exactly why this is
	// easy to lose.
	StatsIs64 bool

	// StatsFields counts complete counters present in the selected IFLA_STATS64
	// or IFLA_STATS payload, in RtnlLinkStats64 declaration/UAPI order (0..25).
	// Trailing absent counters are not observed zeros. Zero also excludes the
	// IFLA_PROTINFO IPv6 MIB fallback from device traffic observations.
	StatsFields uint8

	// Carrier counters retain absence separately from a legitimate zero.
	CarrierChanges, CarrierUpCount, CarrierDownCount U32Attr

	// Detail is the `ip -d` attribute group. Always decoded, because the
	// kernel always sends it; see LinkDetail.
	Detail LinkDetail
}

// HWAddr returns the hardware address as `ip` prints it, or "" when
// IFLA_ADDRESS is absent.
//
// It is NOT always colon-hex: on the five tunnel ARPHRD types the address is
// an IP endpoint and `ip` prints it as one. See LLAddrN2A, which this defers
// to, and which is why the link's ifi_type is part of the answer.
//
// The length is not assumed to be 6 either. InfiniBand carries 20 bytes and a
// tunnel carries 4, and `ip` prints all of them. Truncating to 6 would
// silently corrupt those.
//
// An absent attribute is not the same as a zero address: lo really does have
// 00:00:00:00:00:00, while nlmon0 in the committed dump has no IFLA_ADDRESS at
// all and `ip` prints "link/netlink " with nothing after it. A tunnel fallback
// device such as tunl0 is a third case again — four bytes of zero, which is a
// present address that prints "0.0.0.0".
func (li LinkInfo) HWAddr() string {
	return LLAddrN2A(li.Address, li.Type)
}

// BroadcastAddr is HWAddr for IFLA_BROADCAST, the "brd ff:ff:ff:ff:ff:ff" half
// of the same line — or the "peer 198.51.100.1" half, since `ip` swaps the
// keyword on IFF_POINTOPOINT (ip/ipaddress.c:1077-1084) without changing how
// the value itself is formatted. Same ifi_type, same function, so a tunnel's
// broadcast renders as an IP exactly as its address does.
func (li LinkInfo) BroadcastAddr() string {
	return LLAddrN2A(li.Broadcast, li.Type)
}

// PermAddr is HWAddr for IFLA_PERM_ADDRESS — the third and last attribute `ip`
// puts through ll_addr_n2a with this link's ifi_type (ip/ipaddress.c:1106-1109),
// so a tunnel's permaddr prints as an IP exactly as its address does.
//
// This does NOT decide whether to print it. See PermAddrDiffers.
func (li LinkInfo) PermAddr() string {
	return LLAddrN2A(li.PermAddress, li.Type)
}

// PermAddrDiffers reports whether `ip` would print the " permaddr …" token,
// which is not the same question as whether IFLA_PERM_ADDRESS arrived.
//
// ip/ipaddress.c:1097-1100 prints it only when IFLA_ADDRESS is absent, or is a
// different length, or differs byte for byte. An ordinary NIC reports a
// permanent address equal to its current one and gets no token at all, so a
// renderer keyed on presence alone would add a line to nearly every link in a
// normal dump.
//
// The five tunnel families are where the two answers part company: ip6_tunnel
// and ip6_gre fill perm_addr with eth_random_addr (ip6_tunnel.c:1913,
// ip6_gre.c:1443) while IFLA_ADDRESS holds the configured local endpoint, so
// they always differ and the token is always printed — with a value that is
// fresh every boot.
func (li LinkInfo) PermAddrDiffers() bool {
	if len(li.PermAddress) == 0 {
		return false
	}
	return !bytes.Equal(li.PermAddress, li.Address)
}

// LLAddrN2A mirrors iproute2's ll_addr_n2a (lib/ll_addr.c:26-44). `ip` passes
// BOTH halves of the `link/` line through it — IFLA_ADDRESS and
// IFLA_BROADCAST, each with ifi->ifi_type (ip/ipaddress.c:1067-1092) — so a
// divergence here is a divergence in two places at once.
//
// # Three consumers, and the third is not on a link at all
//
// IFLA_ADDRESS, IFLA_BROADCAST and IFLA_PERM_ADDRESS take ifi_type straight off
// the message being printed. print_neigh is the odd one: NDA_LLADDR belongs to
// a NEIGHBOR, whose ndmsg carries no type, so `ip` reaches for the type of the
// neighbor's DEVICE via ll_index_to_type(r->ndm_ifindex)
// (ip/ipneigh.c:428-430). That is why this is exported — internal/goip/render
// needs it for a path that has no LinkInfo in hand.
//
// # The parse side is not symmetric, which is worth knowing before capturing
//
// ll_addr_a2n (lib/ll_addr.c:47-63) decides on a literal '.' in the STRING and
// never looks at the device type. So `ip neigh add … lladdr 192.0.2.99 dev
// gre1` stores four bytes no matter what gre1 is, while rendering those four
// bytes back needs gre1 to be ARPHRD_IPGRE. Input is type-blind, output is
// type-driven.
//
// It is not a hex formatter. Two special cases come first:
//
//	len == 4  && type ∈ {ARPHRD_TUNNEL, ARPHRD_SIT, ARPHRD_IPGRE}
//	          → inet_ntop(AF_INET)   (:32-35), e.g. "192.0.2.3"
//	len == 16 && type ∈ {ARPHRD_TUNNEL6, ARPHRD_IP6GRE}
//	          → inet_ntop(AF_INET6)  (:37-38), e.g. "2001:db8::1"
//
// Each test is a length AND a type, never one or the other. A 4-byte address
// on an ARPHRD_ETHER link stays hex, and a 6-byte address on an ARPHRD_SIT
// link stays hex too — the type alone does not license the conversion. Only
// when both tests fail does the generic loop at :40-43 run.
//
// netip rather than net.IP is deliberate, and it is not a style choice.
// net.IP.String() renders a v4-mapped 16-byte address as the dotted quad
// "1.2.3.4"; inet_ntop(AF_INET6) renders "::ffff:1.2.3.4", and so does netip.
// A v4-mapped local endpoint on an ip6tnl is unusual but perfectly legal, and
// the entire point of this function is to agree with the C.
func LLAddrN2A(b []byte, ifiType uint16) string {
	switch {
	case len(b) == 4 &&
		(ifiType == unix.ARPHRD_TUNNEL ||
			ifiType == unix.ARPHRD_SIT ||
			ifiType == unix.ARPHRD_IPGRE):
		return netip.AddrFrom4([4]byte(b)).String()

	case len(b) == 16 &&
		(ifiType == unix.ARPHRD_TUNNEL6 || ifiType == unix.ARPHRD_IP6GRE):
		return netip.AddrFrom16([16]byte(b)).String()
	}
	return hwAddrString(b)
}

// TypeName is the ARPHRD_* name `ip` prints after "link/".
func (li LinkInfo) TypeName() string {
	return ARPHRDName(li.Type)
}

// hwAddrString is the FALL-THROUGH half of ll_addr_n2a (lib/ll_addr.c:40-43)
// on its own: "%02x" per byte, ":" between, any length.
//
// Callers rendering a link-layer address want LLAddrN2A, which applies the
// type-dependent special cases first and then lands here. This half is
// separate because it is also the whole answer for every ARPHRD type that has
// no special case, which is all but five of them.
func hwAddrString(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	const hexDigits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*3-1)
	for i, c := range b {
		if i > 0 {
			out = append(out, ':')
		}
		out = append(out, hexDigits[c>>4], hexDigits[c&0x0f])
	}
	return string(out)
}

// IsUp reports whether the link is both administratively up and operationally
// running — IFF_UP and IFF_RUNNING together, which is what "usable" means.
func (li LinkInfo) IsUp() bool {
	const up = unix.IFF_UP | unix.IFF_RUNNING
	return li.Flags&up == up
}

// IsAdminDown reports an administrative down: IFF_UP is clear, i.e. someone ran
// `ip link set dev X down`.
func (li LinkInfo) IsAdminDown() bool {
	return li.Flags&unix.IFF_UP == 0
}

// IsCarrierDown reports a carrier loss: the link is administratively up but not
// running, i.e. the cable is out or the veth peer went away.
//
// This is the distinction that makes link events worth having — both cases show
// up as "not usable", but only one of them is an operator action.
func (li LinkInfo) IsCarrierDown() bool {
	return li.Flags&unix.IFF_UP != 0 && li.Flags&unix.IFF_RUNNING == 0
}

// ParseNewLink decodes an RTM_NEWLINK or RTM_DELLINK message body (the bytes
// after the nlmsghdr): the ifinfomsg header followed by IFLA_* attributes.
//
// The set decoded is what it takes to render an `ip link show` line: IFNAME,
// OPERSTATE, CARRIER, MTU, ADDRESS, BROADCAST, QDISC, TXQLEN, LINKMODE, GROUP,
// LINK, MASTER, LINK_NETNSID, and IFLA_INFO_KIND from inside IFLA_LINKINFO.
// Everything else in the message — 30-odd attributes per link in the committed
// dump, most of them the `-d` detail `ip` only prints on request — is skipped.
//
// IFLA_STATS and IFLA_STATS64 ARE decoded, into Stats, and the claim that
// stood here before them is worth recording because it was wrong in a
// load-bearing way. It read: "deliberately not here — absent from every reply
// in the committed fixtures because the request sets RTEXT_FILTER_SKIP_STATS,
// and they return only under `ip -s`."
//
// The first half is false and the second is misleading. `ip -4 addr show` and
// `ip neigh show` take their link dump through a path that sends no
// IFLA_EXT_MASK at all — rtnl_linkdump_req_filter_fn forwards filter_fn only
// for AF_UNSPEC and AF_PACKET (lib/libnetlink.c:595) — so no
// RTEXT_FILTER_SKIP_STATS reaches the kernel and it appends both attributes to
// every reply. Both are in the committed corpus at full length, 96 and 200
// bytes, on every link of netlink_route_getaddr_v4.pcap and
// netlink_route_getneigh.pcap, and kernel notifications carry them too. `ip
// -s` is the way to get stats onto a command that DOES set the mask, such as
// `link show`; it was never what made them reachable.
//
// The decode rules are iproute2's and live in xtcpnl_link_stats.go.
//
// Duplicated attributes take the first occurrence; see
// xtcpnl_rtattr_firstwins.go for why that is iproute2's rule and not the
// kernel's.
//
// The name is retained for the dump path; RTM_DELLINK carries the same layout,
// so ParseRtnetlinkEvent reuses this for both senses.
func ParseNewLink(body []byte) (LinkInfo, error) {
	var m IfInfomsg
	if _, err := DeserializeIfInfomsg(body, &m); err != nil {
		return LinkInfo{}, err
	}

	li := LinkInfo{
		Index:  m.Index,
		Flags:  m.Flags,
		Change: m.Change,
		Type:   m.Type,
	}
	var seen attrSeen
	var raw linkStatsRaw
	err := WalkRTAttrs(body[IfInfomsgSizeCst:], func(atype uint16, val []byte) {
		if !seen.first(atype) {
			return
		}
		setLinkAttr(&li, &raw, atype, val)
	})
	if err != nil {
		return LinkInfo{}, err
	}

	// Absent is not zero, and absent is not an error either. DecodeLinkStats
	// returns ErrLinkStatsNone when neither attribute was present, which is
	// the ordinary case for every command except `ip -s` — so Stats is left
	// nil rather than the error dropping a perfectly good link.
	if s, serr := DecodeLinkStats(raw.stats64, raw.stats, raw.protinfo); serr == nil {
		li.Stats = &s
		// The same test DecodeLinkStats made, and the reason it is repeated
		// rather than returned: the selection rule is presence of
		// IFLA_STATS64, full stop, so a caller that has the raw attributes
		// already knows the answer and a third return value would only be a
		// second place for it to be wrong.
		//
		// The IFLA_PROTINFO arm counts as 64-bit, and that is not a
		// convenience. Upstream's third arm ends `return sizeof(*stats64)`,
		// and __print_link_stats keys the JSON object on that return value
		// (`size == sizeof(stats64) ? "stats64" : "stats"`, ip/ipaddress.c:836)
		// — so `ip -s -6 -j addr show` emits "stats64" over MIB counters that
		// never saw a struct rtnl_link_stats64. Nothing in the text output
		// reveals this, so getting it wrong would be invisible until the JSON
		// golden disagreed.
		li.StatsIs64 = raw.stats64 != nil ||
			(raw.stats == nil && raw.protinfo != nil)
	}
	li.StatsFields = raw.completeFields()
	return li, nil
}

// linkStatsRaw carries the three stats-bearing attributes out of the attribute
// walk undecoded, because no arm can decide on its own which one wins: the
// kernel emits IFLA_STATS before IFLA_STATS64, so choosing at the case would
// mean choosing before the winner has been seen.
//
// protinfo is the IFLA_INET6_STATS carrier and is only ever populated on an
// AF_INET6 link dump, where the other two are absent. It is kept raw for the
// same reason, and for one more: on an AF_BRIDGE dump the same attribute
// carries bridge-port flags instead, so deciding what it means at the case
// would mean deciding without knowing which of the three is present.
type linkStatsRaw struct {
	stats    []byte
	stats64  []byte
	protinfo []byte
}

// setLinkAttr applies one RTA to a LinkInfo under construction.
//
// It is a function rather than the closure it used to be for one reason
// worth stating, because it is the kind of split that otherwise looks like
// taste: ParseNewLink's cyclomatic complexity is this switch's, and adding
// the two stats cases took it past the gocyclo ceiling of 30. Moving the
// switch out is the split that keeps the ceiling meaningful — the alternative
// was raising it, which would have been suppressing the finding rather than
// fixing it. The duplicate-attribute check stays at the call site, because it
// is a property of the walk and not of any one attribute.
//
// What remains here is the dispatch itself, which is now a router rather than a
// decoder: the fixed-width scalars go to setLinkScalarAttr, the `ip -d` group
// falls through the default arm to setLinkDetailAttr, and only the handful of
// attributes with no sibling — the strings, the raw addresses and the three
// deferred stats slices — are still handled inline.
func setLinkAttr(li *LinkInfo, raw *linkStatsRaw, atype uint16, val []byte) {
	switch atype {
	case uint16(unix.IFLA_IFNAME):
		li.Name = string(bytes.TrimRight(val, "\x00"))

	// The fixed-width scalars are decoded one level down. They are the group
	// that grows every time the kernel adds an ifinfo scalar, and each one
	// costs a case AND a length guard, so nine of them carried eighteen of
	// this switch's twenty-nine. See setLinkScalarAttr.
	case uint16(unix.IFLA_OPERSTATE), uint16(unix.IFLA_CARRIER),
		uint16(unix.IFLA_MTU), uint16(unix.IFLA_TXQLEN),
		uint16(unix.IFLA_LINKMODE), uint16(unix.IFLA_GROUP),
		uint16(unix.IFLA_LINK), uint16(unix.IFLA_MASTER),
		uint16(unix.IFLA_LINK_NETNSID), uint16(unix.IFLA_EVENT),
		uint16(unix.IFLA_PROTO_DOWN):
		setLinkScalarAttr(li, atype, val)
	case uint16(unix.IFLA_PROTO_DOWN_REASON):
		setProtoDownReason(li, val)

	case uint16(unix.IFLA_ADDRESS):
		li.Address = CopyBytes(val)
	case uint16(unix.IFLA_BROADCAST):
		li.Broadcast = CopyBytes(val)
	case uint16(unix.IFLA_PERM_ADDRESS):
		li.PermAddress = CopyBytes(val)
	case uint16(unix.IFLA_QDISC):
		li.Qdisc = string(bytes.TrimRight(val, "\x00"))
	case uint16(unix.IFLA_IFALIAS):
		li.IfAlias = string(bytes.TrimRight(val, "\x00"))
	case uint16(unix.IFLA_LINKINFO):
		li.HasLinkInfo = true
		setLinkInfoNest(li, val)
	case uint16(unix.IFLA_PROP_LIST):
		li.AltNames = linkAltNames(val)

	// The two stats attributes are kept as raw slices and resolved after
	// the walk rather than decoded in place. IFLA_STATS64 wins over
	// IFLA_STATS whenever both are present, and that is not a property
	// either arm can evaluate on its own: the kernel emits IFLA_STATS
	// first, so deciding there would mean deciding before the winner has
	// been seen.
	case uint16(unix.IFLA_CARRIER_CHANGES):
		li.CarrierChanges.setU32(val)
	case uint16(unix.IFLA_CARRIER_UP_COUNT):
		li.CarrierUpCount.setU32(val)
	case uint16(unix.IFLA_CARRIER_DOWN_COUNT):
		li.CarrierDownCount.setU32(val)
	case uint16(unix.IFLA_STATS):
		raw.stats = val
	case uint16(unix.IFLA_STATS64):
		raw.stats64 = val
	case uint16(unix.IFLA_PROTINFO):
		raw.protinfo = val

	default:
		setLinkDetailAttr(&li.Detail, atype, val)
	}
}

// setProtoDownReason reads IFLA_PROTO_DOWN_REASON's value, the first of a
// repeated one, as parse_rtattr_nested does. A malformed nest keeps what was
// read before it.
func setProtoDownReason(li *LinkInfo, val []byte) {
	li.HasProtoDownReason = true
	walkNestTolerant(val, func(atype uint16, v []byte) {
		if atype == uint16(unix.IFLA_PROTO_DOWN_REASON_VALUE) && !li.HasProtoDownReasonValue && len(v) >= 4 {
			li.ProtoDownReason = binary.LittleEndian.Uint32(v)
			li.HasProtoDownReasonValue = true
		}
	})
}

// setLinkScalarAttr applies one fixed-width scalar IFLA_* to a LinkInfo.
//
// Split from setLinkAttr for the reason setLinkAttr was split from ParseNewLink
// and setLinkDetailAttr from setLinkAttr, both recorded above: these nine
// attributes carried eighteen of setLinkAttr's twenty-nine cyclomatic points,
// leaving it one short of the gocyclo ceiling of thirty, so the next IFLA_*
// scalar the kernel added would have tripped it. They are also the cheapest
// group to move, because every one of them is the same two lines under the same
// kind of guard, and nothing about them depends on another attribute.
//
// Each one suppresses a short payload rather than reporting it: these are
// fixed-width members, and storing a fabricated zero would claim the kernel
// said "MTU 0" when what it sent was truncated. There is no error return for
// the same reason — a truncated scalar is a completeness problem, not a
// meaning one, so the link still decodes. That is the opposite of
// setRouteAttr's nested attributes, which do return an error; see
// walkNestTolerant below for where the line is drawn.
//
// IFLA_MASTER is the one member of the group with no presence bool, and that
// asymmetry is deliberate rather than an omission — see the LinkInfo doc
// comment: index 0 is not a valid interface index, so Master == 0 already means
// the attribute was absent. IFLA_LINK sits immediately beside it and DOES have
// one, and IFLA_LINK_NETNSID needs its own because -1 is a value the kernel
// really sends.
func setLinkScalarAttr(li *LinkInfo, atype uint16, val []byte) {
	switch atype {
	case uint16(unix.IFLA_OPERSTATE):
		if len(val) >= 1 {
			li.OperState = val[0]
			li.HasOperState = true
		}
	case uint16(unix.IFLA_CARRIER):
		if len(val) >= 1 {
			li.Carrier = val[0]
			li.HasCarrier = true
		}
	case uint16(unix.IFLA_MTU):
		if len(val) >= 4 {
			li.MTU = binary.LittleEndian.Uint32(val[0:4])
			li.HasMTU = true
		}
	case uint16(unix.IFLA_TXQLEN):
		if len(val) >= 4 {
			li.TxQLen = binary.LittleEndian.Uint32(val[0:4])
			li.HasTxQLen = true
		}
	case uint16(unix.IFLA_EVENT):
		if len(val) >= 4 {
			li.Event = binary.LittleEndian.Uint32(val[0:4])
			li.HasEvent = true
		}
	case uint16(unix.IFLA_LINKMODE):
		if len(val) >= 1 {
			li.LinkMode = val[0]
			li.HasLinkMode = true
		}
	case uint16(unix.IFLA_PROTO_DOWN):
		if len(val) >= 1 {
			li.ProtoDown = val[0]
			li.HasProtoDown = true
		}
	case uint16(unix.IFLA_GROUP):
		if len(val) >= 4 {
			li.Group = binary.LittleEndian.Uint32(val[0:4])
			li.HasGroup = true
		}
	case uint16(unix.IFLA_LINK):
		if len(val) >= 4 {
			li.Link = int32(binary.LittleEndian.Uint32(val[0:4]))
			li.HasLink = true
		}
	case uint16(unix.IFLA_MASTER):
		if len(val) >= 4 {
			li.Master = int32(binary.LittleEndian.Uint32(val[0:4]))
		}
	case uint16(unix.IFLA_LINK_NETNSID):
		if len(val) >= 4 {
			li.LinkNetnsID = int32(binary.LittleEndian.Uint32(val[0:4]))
			li.HasLinkNetnsID = true
		}
	}
}

// setLinkDetailAttr applies one RTA to the `ip -d` attribute group.
//
// It is split from setLinkAttr rather than folded into it for the reason
// setLinkAttr itself was split out of ParseNewLink, recorded there: these
// twenty cases would take that switch's cyclomatic complexity from nineteen to
// thirty-nine, past the gocyclo ceiling of thirty. Raising the ceiling would be
// suppressing the finding rather than fixing it; the split is the fix, and it
// happens to divide the switch exactly where the render does — the attributes a
// plain `ip link show` reads, and the ones only -d does.
//
// Reached from setLinkAttr's default arm, so an attribute belonging to neither
// group still falls through both and is ignored.
func setLinkDetailAttr(d *LinkDetail, atype uint16, val []byte) {
	switch atype {
	case uint16(unix.IFLA_PROMISCUITY):
		d.Promiscuity.setU32(val)
	case uint16(unix.IFLA_ALLMULTI):
		d.AllMulti.setU32(val)
	case uint16(unix.IFLA_MIN_MTU):
		d.MinMTU.setU32(val)
	case uint16(unix.IFLA_MAX_MTU):
		d.MaxMTU.setU32(val)

	case IflaNetnsImmutable:
		// The value, not the presence — see LinkDetail.NetnsImmutable.
		if len(val) >= 1 {
			d.NetnsImmutable = val[0] != 0
		}
	case uint16(unix.IFLA_AF_SPEC):
		setAddrGenMode(d, val)

	case uint16(unix.IFLA_NUM_TX_QUEUES):
		d.NumTxQueues.setU32(val)
	case uint16(unix.IFLA_NUM_RX_QUEUES):
		d.NumRxQueues.setU32(val)
	case uint16(unix.IFLA_GSO_MAX_SIZE):
		d.GSOMaxSize.setU32(val)
	case uint16(unix.IFLA_GSO_MAX_SEGS):
		d.GSOMaxSegs.setU32(val)
	case uint16(unix.IFLA_TSO_MAX_SIZE):
		d.TSOMaxSize.setU32(val)
	case uint16(unix.IFLA_TSO_MAX_SEGS):
		d.TSOMaxSegs.setU32(val)
	case uint16(unix.IFLA_GRO_MAX_SIZE):
		d.GROMaxSize.setU32(val)
	case uint16(unix.IFLA_GSO_IPV4_MAX_SIZE):
		d.GSOIPv4MaxSize.setU32(val)
	case uint16(unix.IFLA_GRO_IPV4_MAX_SIZE):
		d.GROIPv4MaxSize.setU32(val)

	case uint16(unix.IFLA_PHYS_PORT_NAME):
		d.PhysPortName = string(bytes.TrimRight(val, "\x00"))
	case uint16(unix.IFLA_PHYS_PORT_ID):
		d.PhysPortID = CopyBytes(val)
	case uint16(unix.IFLA_PHYS_SWITCH_ID):
		d.PhysSwitchID = CopyBytes(val)
	case uint16(unix.IFLA_PARENT_DEV_BUS_NAME):
		d.ParentDevBusName = string(bytes.TrimRight(val, "\x00"))
	case uint16(unix.IFLA_PARENT_DEV_NAME):
		d.ParentDevName = string(bytes.TrimRight(val, "\x00"))
	}
}

// setAddrGenMode descends IFLA_AF_SPEC to the one value inside it that `ip -d`
// prints.
//
// Two levels, and the outer one is not a plain nest: IFLA_AF_SPEC's entries are
// keyed by ADDRESS FAMILY rather than by an IFLA_* attribute type, so the entry
// wanted is `AF_INET6` (10) and the sibling `AF_INET` (2) — 140 bytes of
// devconf in the committed dump — is not an attribute type at all. iproute2
// says the same thing with parse_rtattr_one_nested(AF_INET6, …)
// (ip/ipaddress.c:158-166). Reading the outer level as IFLA_* would be a
// type-punning bug that happened to compile.
//
// Tolerant of a malformed nest at either level, for the reason recorded at
// walkNestTolerant: an undecodable devconf blob should cost this one token, not
// the whole link.
func setAddrGenMode(d *LinkDetail, val []byte) {
	walkNestTolerant(val, func(family uint16, afVal []byte) {
		if family != uint16(unix.AF_INET6) {
			return
		}
		walkNestTolerant(afVal, func(atype uint16, inner []byte) {
			if atype != uint16(unix.IFLA_INET6_ADDR_GEN_MODE) || len(inner) < 1 {
				return
			}
			if !d.HasAddrGenMode {
				d.AddrGenMode = inner[0]
				d.HasAddrGenMode = true
			}
		})
	})
}

// setLinkInfoNest descends IFLA_LINKINFO and takes the four things this
// package keeps from it: the kind — "veth", "bridge", "nlmon" — the slave
// kind, and whether either per-kind data blob was present.
//
// This is the first production caller of WalkRTAttrsNested, closing
// TODO-SOON.md §12. The descent is one level for every kind but the ones
// goip decodes: IFLA_INFO_DATA is the per-kind blob `ip` hands to one of
// forty print_opt implementations, and only the kinds with a LinkInfo field
// are opened. The presence of the rest is recorded — see
// LinkInfo.HasInfoData.
//
// A walk error inside the nest is swallowed rather than failing the whole
// message. That is the same tolerance WalkRTAttrs already applies to a short
// trailing attribute at the top level, and the alternative — dropping an
// otherwise good link because a nest it did not need was malformed — is worse
// for a renderer.
func setLinkInfoNest(li *LinkInfo, val []byte) {
	var infoData, slaveData []byte
	walkNestTolerant(val, func(atype uint16, inner []byte) {
		switch atype {
		case uint16(unix.IFLA_INFO_KIND):
			if li.Kind == "" {
				li.Kind = string(bytes.TrimRight(inner, "\x00"))
			}
		case uint16(unix.IFLA_INFO_SLAVE_KIND):
			if li.SlaveKind == "" {
				li.SlaveKind = string(bytes.TrimRight(inner, "\x00"))
			}
		case uint16(unix.IFLA_INFO_DATA):
			li.HasInfoData = true
			infoData = inner
		case uint16(unix.IFLA_INFO_SLAVE_DATA):
			li.HasInfoSlaveData = true
			slaveData = inner
		}
	})
	// Decode the per-kind blobs goip renders, once the kind is known. The
	// kernel sends IFLA_INFO_KIND before IFLA_INFO_DATA, but this is done after
	// the walk so it does not rely on that order.
	if li.Kind == vrfKindCst {
		li.VrfTable = vrfTableAttr(infoData, IflaVrfTable)
	}
	if li.SlaveKind == vrfKindCst {
		li.VrfPortTable = vrfTableAttr(slaveData, IflaVrfPortTable)
	}
	if li.Kind == bondKindCst {
		li.Bond = ParseBondInfoData(infoData)
	}
	if li.SlaveKind == bondKindCst {
		li.BondSlave = ParseBondSlaveData(slaveData)
	}
	if li.Kind == bridgeKindCst {
		li.Bridge = ParseBridgeInfoData(infoData)
	}
	if li.SlaveKind == bridgeKindCst {
		li.BridgeSlave = ParseBridgeSlaveData(slaveData)
	}
	if li.Kind == vlanKindCst {
		li.Vlan = ParseVlanInfoData(infoData)
	}
	if li.Kind == macvlanKindCst || li.Kind == macvtapKindCst {
		li.Macvlan = ParseMacvlanInfoData(infoData)
	}
	if li.Kind == ipvlanKindCst || li.Kind == ipvtapKindCst {
		li.Ipvlan = ParseIpvlanInfoData(infoData)
	}
	if li.Kind == vxlanKindCst {
		li.Vxlan = ParseVxlanInfoData(infoData)
	}
	if li.Kind == geneveKindCst {
		li.Geneve = ParseGeneveInfoData(infoData)
	}
	if li.Kind == bareudpKindCst {
		li.Bareudp = ParseBareudpInfoData(infoData)
	}
	if li.Kind == amtKindCst {
		li.Amt = ParseAmtInfoData(infoData)
	}
	if li.Kind == gtpKindCst {
		li.Gtp = ParseGtpInfoData(infoData)
	}
	setLinkInfoDataByKind(li, infoData)
}

// setLinkInfoDataByKind decodes the IFLA_INFO_DATA of the kinds that share
// one switch: the tunnels, hsr, netkit, ovpn and macsec. It is split from
// setLinkInfoNest, which was one point short of the gocyclo ceiling.
func setLinkInfoDataByKind(li *LinkInfo, infoData []byte) {
	switch li.Kind {
	case greKindCst, gretapKindCst, erspanKindCst, ip6greKindCst, ip6gretapKindCst, ip6erspanKindCst:
		li.Gre = ParseGreInfoData(infoData)
	case ipipKindCst, sitKindCst, ip6tnlKindCst:
		li.Iptun = ParseIptunInfoData(infoData)
	case vtiKindCst, vti6KindCst:
		li.Vti = ParseVtiInfoData(infoData)
	case xfrmKindCst:
		li.Xfrm = ParseXfrmLinkInfoData(infoData)
	case hsrKindCst:
		li.Hsr = ParseHsrInfoData(infoData)
	case netkitKindCst:
		li.Netkit = ParseNetkitInfoData(infoData)
	case ovpnKindCst:
		li.Ovpn = ParseOvpnInfoData(infoData)
	case macsecKindCst:
		li.Macsec = ParseMacsecLinkInfoData(infoData)
	}
}

// vrfKindCst is IFLA_INFO_KIND / IFLA_INFO_SLAVE_KIND for a VRF device and its
// enslaved ports.
const vrfKindCst = "vrf"

// IflaVrfTable and IflaVrfPortTable are the single attribute each VRF nest
// carries: the routing table id (include/uapi/linux/if_link.h IFLA_VRF_TABLE,
// IFLA_VRF_PORT_TABLE).
const (
	IflaVrfTable     uint16 = 1
	IflaVrfPortTable uint16 = 1
)

// vrfTableAttr returns the u32 at attr within a VRF nest, absent on a short or
// missing one. The nest holds only the table id, so a single lookup suffices.
func vrfTableAttr(nest []byte, attr uint16) U32Attr {
	var out U32Attr
	if nest == nil {
		return out
	}
	walkNestTolerant(nest, func(atype uint16, inner []byte) {
		if atype == attr && !out.Present {
			out.setU32(inner)
		}
	})
	return out
}

// walkNestTolerant walks a nested attribute stream and keeps whatever fn
// collected before a malformed attribute, instead of reporting the error.
//
// It exists so that the tolerance is stated once, in a signature, rather than
// as a bare `_ =` at each call site: a discarded error reads identically
// whether it was considered or overlooked, and this package has both kinds.
// ParseNewRoute is the contrast - it parks a nested error and returns it,
// because a truncated RTA_MULTIPATH changes what the route MEANS. The nests
// below are decorative by comparison: losing an altname or a device kind costs
// a renderer one line, and dropping the whole link to report it costs more.
func walkNestTolerant(val []byte, fn func(atype uint16, val []byte)) {
	if err := WalkRTAttrsNested(val, fn); err != nil {
		return
	}
}

// linkAltNames descends IFLA_PROP_LIST and returns every IFLA_ALT_IFNAME in
// it, in wire order — the alternative interface names `ip` prints as one
// "altname <name>" continuation line each.
//
// # Why first-wins does NOT apply inside this nest
//
// Everywhere else in this package a repeated attribute type takes the first
// occurrence, because that is what iproute2's parse_rtattr does
// (lib/libnetlink.c:1554). IFLA_PROP_LIST is the exception, and the exception
// is in iproute2 too: ipaddress.c:1318-1330 walks the nest with a bare
// RTA_NEXT loop and prints *every* IFLA_ALT_IFNAME it finds rather than
// building a tb[] table. A link may legitimately carry several alternative
// names, so collapsing them to the first would drop output rather than
// deduplicate it.
//
// # Why this is not an `ip -d` detail
//
// It looks like one, because the committed sidecar was captured with `ip -d`
// and the altname lines sit among the detail attributes. They are not: the
// IFLA_PROP_LIST block sits *outside* print_linkinfo's `if (show_details)`
// guard, so a plain `ip link show` prints altnames too. Four of the eleven
// links in the committed dump carry one — enp1s0, both enp35s0f* ports and
// one veth — so a renderer that skips them is four lines short on this
// fixture.
//
// Non-nested short reads are tolerated the same way linkInfoKind tolerates
// them, and an entry of any type other than IFLA_ALT_IFNAME is ignored: the
// kernel is free to add siblings to this nest.
func linkAltNames(val []byte) []string {
	var names []string
	walkNestTolerant(val, func(atype uint16, inner []byte) {
		if atype != uint16(unix.IFLA_ALT_IFNAME) {
			return
		}
		if n := string(bytes.TrimRight(inner, "\x00")); n != "" {
			names = append(names, n)
		}
	})
	return names
}

func (r linkStatsRaw) completeFields() uint8 {
	if r.stats64 != nil {
		return uint8(min(len(r.stats64)/8, RtnlLinkStats64SizeCst/8))
	}
	if r.stats != nil {
		return uint8(min(len(r.stats)/4, RtnlLinkStatsSizeCst/4))
	}
	return 0
}
