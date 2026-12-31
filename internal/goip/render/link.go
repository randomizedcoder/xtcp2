package render

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// LinkView is one link as `ip link show` presents it: everything resolved,
// nothing left to look up.
//
// It exists as a separate type from xtcpnl.LinkInfo for two reasons that both
// pay for themselves. The name resolution — `master br0`, the `@peer` suffix,
// M-DOWN — needs the interface index cache, which the decoder has no business
// knowing about; and the JSON renderer needs field names and omission rules
// that are `ip -j`'s, not the wire's.
//
// The JSON tags are `ip -j link show`'s key names, so the informational diff
// can be `ip -j link show | jq -S` against `goip -json link show | jq -S`.
// Sorting with -S is what makes key *order* irrelevant, which matters because
// iproute2's key order follows its print_* call order and is not worth
// reproducing.
type LinkView struct {
	IfIndex int32 `json:"ifindex"`

	// Link is IFLA_LINK's target, set only on the path where iproute2 resolves
	// it (no IFLA_LINK_NETNSID). LinkIndex is set on the other path, where the
	// peer lives in another namespace and only its index is meaningful. At
	// most one is ever set; see LinkViewOf.
	//
	// They are declared ahead of IfName because print_name_and_link emits
	// them before "ifname" (lib/utils.c:1302-1345), and `ip -j addr show`
	// is compared byte for byte (TestAddrShowReadbackGoldens).
	Link      *LinkTarget `json:"link,omitempty"`
	LinkIndex *int32      `json:"link_index,omitempty"`

	IfName string   `json:"ifname"`
	Flags  []string `json:"flags"`

	// MTU is nil without IFLA_MTU; print_linkinfo prints a present 0.
	MTU       *uint32 `json:"mtu,omitempty"`
	Qdisc     string  `json:"qdisc,omitempty"`
	Master    string  `json:"master,omitempty"`
	OperState string  `json:"operstate,omitempty"`
	LinkMode  string  `json:"linkmode,omitempty"`
	Group     string  `json:"group,omitempty"`
	TxQLen    *uint32 `json:"txqlen,omitempty"`

	// event is print_link_event's token for IFLA_EVENT, which only a
	// notification carries, so only `ip monitor`, which prints text under
	// -j as well, renders it. See linkEventToken.
	event string

	// LinkType is `omitempty` because `ip addr show` under -4 or -6 does not
	// print the `link/` line at all, and PRINT_ANY means JSON loses the key
	// with the text. See omitLinkLine.
	LinkType string `json:"link_type,omitempty"`
	Address  string `json:"address,omitempty"`
	// LinkPointToPoint: on a point-to-point link the second address is a
	// peer, which ip says with this bool (ip/ipaddress.c:1077-1084).
	LinkPointToPoint bool   `json:"link_pointtopoint,omitempty"`
	Broadcast        string `json:"broadcast,omitempty"`

	// PermAddr is `ip`'s " permaddr …" token, and it is `omitempty` for a
	// second reason on top of omitLinkLine: `ip` prints it only when
	// IFLA_PERM_ADDRESS differs from IFLA_ADDRESS (ip/ipaddress.c:1097-1100),
	// so on an ordinary NIC it is empty even though the attribute arrived.
	// xtcpnl.LinkInfo.PermAddrDiffers is that test.
	PermAddr string `json:"permaddr,omitempty"`

	// LinkNetnsID is a pointer because -1 is a real value meaning "the peer is
	// in a namespace I cannot name", which `ip` renders as
	// "link-netnsid unknown" — a different line from printing nothing at all.
	LinkNetnsID *int32 `json:"link_netnsid,omitempty"`

	// ProtoDown and ProtoDownReason are print_proto_down's tokens,
	// `protodown on` and `protodown_reason <0,3>`, outside the link/ line's
	// guard and outside -d (ip/ipaddress.c:904-941,1150-1151). The reasons
	// are numbers: protodown_reason_n2a names them from protodown_reasons.d,
	// and iproute2 ships none. See protoDownReasons for ip's faults.
	ProtoDown       bool     `json:"proto_down,omitempty"`
	ProtoDownReason []string `json:"proto_down_reason,omitempty"`

	// LinkDetailView is the `-d` token run, and nil means "do not print one".
	//
	// EMBEDDED, and anonymously, because iproute2 puts every one of these keys
	// at the TOP level of the link object — print_uint(PRINT_ANY,
	// "promiscuity", …) opens no JSON object around itself. A named field
	// would nest them one level down and diverge on every key at once.
	// encoding/json promotes an embedded struct pointer's fields and skips
	// them entirely when it is nil, which is exactly the two behaviors wanted.
	//
	// Nil-guarded rather than gated on a flag reaching the renderer, for the
	// same reason LinkView.Stats is — except that here the two conditions come
	// apart in the opposite direction. A reply carries these attributes
	// whether or not -d was asked for, always, because show_details never
	// reaches the request (see xtcpnl.LinkDetail). So the reply half of the
	// condition is satisfied by every link in the corpus and the caller's half
	// is the whole of it: only WithDetail sets this, and only the -d path
	// calls WithDetail.
	*LinkDetailView

	// IfAlias is IFLA_IFALIAS's `alias %s` continuation line
	// (ip/ipaddress.c:1273-1279), printed under `do_link || show_details`
	// after the detail run. Only WithAlias sets it. The kernel dumps the
	// attribute only when the alias is set, so empty is absent.
	IfAlias string `json:"ifalias,omitempty"`

	// Stats is the `-s` counter block, and nil means "do not print one".
	//
	// Nil-guarded rather than gated on a flag reaching the renderer, because
	// carrying counters and being asked for them are different conditions
	// and iproute2 requires both: print_linkinfo tests `do_link &&
	// show_stats` before calling __print_link_stats, which then returns early
	// if the attributes are absent (ip/ipaddress.c:832-834,1297-1300). A
	// reply can carry counters unasked — `ip -4 addr show`'s link dump does,
	// because its request sends no IFLA_EXT_MASK — and `ip` prints nothing
	// for them. So LinkViewOf leaves this nil and only the `-s` path fills
	// it, which keeps the two conditions distinct here too.
	//
	// json:"-" because iproute2's JSON shape for these counters is not this
	// flat struct: it is a nested rx/tx object, under one of two key names,
	// and with one counter swapped. JSONStats64 and JSONStats carry that.
	Stats         *xtcpnl.RtnlLinkStats64 `json:"-"`
	statsExtended bool
	statsCarrier  xtcpnl.U32Attr
	units         Units

	// JSONStats64 and JSONStats are the same counters in `ip -j`'s shape,
	// under the two names iproute2 chooses between. At most one is ever set.
	//
	// __print_link_stats passes `(ret == sizeof(*s)) ? "stats64" : "stats"`
	// (ip/ipaddress.c:836-837), where ret is get_rtnl_link_stats_rta's
	// return: sizeof(rtnl_link_stats64) when it read IFLA_STATS64, and
	// sizeof(rtnl_link_stats) when it fell back to IFLA_STATS. So the key
	// records which attribute the kernel sent; the contents are identical
	// either way, because the 32-bit form has already been widened. The text
	// render cannot see this distinction at all.
	//
	// # Why two omitempty fields and not a MarshalJSON
	//
	// A MarshalJSON on LinkView is the obvious way to pick a key name at
	// runtime, and it is unusable here: AddrGroupView embeds LinkView, and
	// encoding/json gives an embedded type's MarshalJSON precedence over
	// field promotion — so `ip -j addr show` would marshal to the bare link
	// object and lose addr_info entirely. That is not avoidable with the
	// usual `type alias` trick, because the alias still has the embedded
	// LinkView and the method comes back with it. Two mutually exclusive
	// fields cost one invariant that only WithStats can break, and the
	// embedding keeps working untouched.
	JSONStats64 *LinkStatsJSON `json:"stats64,omitempty"`
	JSONStats   *LinkStatsJSON `json:"stats,omitempty"`

	// AltNames come after the detail run and the counters, as in ip.
	AltNames []string `json:"altnames,omitempty"`

	// nameSuffix is the "@peer" or "@if2" part of the first line. It is not a
	// JSON field: iproute2 puts the bare ifname in JSON and only concatenates
	// for the text form (print_name_and_link, lib/utils.c:1302-1344).
	nameSuffix string

	// omitLinkLine suppresses the whole `    link/<type> …` continuation
	// line, which `ip addr show` does under -4 and -6.
	//
	// The guard is `if (!filter.family || filter.family == AF_PACKET ||
	// show_details)` (ip/ipaddress.c:1060), and it opens with the print_nl()
	// that starts the second line. So it does not merely hide three fields:
	// it removes the newline, and the two prints that follow it —
	// link-netnsid (:1114) and new-netnsid — sit **outside** the guard and
	// therefore land on the *stanza* line instead. Verified against the
	// pinned `ip` on a veth:
	//
	//	ip addr show:     …group default qlen 1000
	//	                      link/ether 6e:… brd ff:… link-netnsid 0
	//	ip -4 addr show:  …group default qlen 1000 link-netnsid 0
	//
	// which is why this is one flag controlling both, rather than an
	// omitempty on LinkType.
	omitLinkLine bool
}

// LinkTarget is IFLA_LINK's target in `ip`'s encoding, which has three states
// where a plain string has two.
//
// print_name_and_link (lib/utils.c:1309-1337) tests the attribute first and
// its value second, and all three arms render differently:
//
//	absent           no "@…" suffix, and no "link" key
//	present, != 0    "@<peer name>"   / "link": "<peer name>"  (:1321-1326)
//	present, == 0    "@NONE"          / "link": null           (:1332-1336)
//
// The third arm is not a curiosity. A tunnel device sits on no underlying
// interface and sends IFLA_LINK = 0, so every one of the fourteen links in
// the tunnel capture set — the five configured devices and the nine fallback
// ones alike — prints "@NONE". A `string` field with omitempty collapses arms
// one and three into "key absent", which is a divergence on every line.
//
// This is a field type rather than a MarshalJSON on LinkView for the reason
// recorded at LinkView.JSONStats64: AddrGroupView embeds LinkView, and an
// embedded MarshalJSON takes precedence over field promotion, so it would
// swallow addr_info.
type LinkTarget struct {
	// Name is the resolved peer name. It is never "" on the resolving path,
	// because NameTab.IndexToName falls back to "if%u" rather than to the
	// empty string, so "" unambiguously means the IFLA_LINK = 0 arm.
	Name string
}

// LinkNone is the IFLA_LINK = 0 target: "@NONE" in text, null in JSON.
func LinkNone() *LinkTarget { return &LinkTarget{} }

// MarshalJSON writes the peer name, or null for the IFLA_LINK = 0 arm
// (print_null at lib/utils.c:1334).
func (t LinkTarget) MarshalJSON() ([]byte, error) {
	if t.Name == "" {
		return []byte("null"), nil
	}
	return json.Marshal(t.Name)
}

// String is the text-form suffix: the peer name, or the literal NONE.
func (t LinkTarget) String() string {
	if t.Name == "" {
		return "NONE"
	}
	return t.Name
}

// linkMTU is IFLA_MTU when present (ip/ipaddress.c:1021-1024), 0 included.
// A non-zero MTU was present, which is how a hand-built LinkInfo says so.
func linkMTU(li xtcpnl.LinkInfo) *uint32 {
	if !li.HasMTU && li.MTU == 0 {
		return nil
	}
	mtu := li.MTU
	return &mtu
}

// LinkViewOf resolves a decoded link against the index cache.
//
// # print_name_and_link, which is where the subtlety lives
//
// lib/utils.c:1302-1344 decides three things at once, and they are coupled:
//
//	if (tb[IFLA_LINK]) {
//		if (iflink) {
//			if (tb[IFLA_LINK_NETNSID])  link = ll_idx_n2a(iflink);      // "if%u"
//			else {
//				link = ll_index_to_name(iflink);
//				m_flag = ll_index_to_flags(iflink);
//				m_flag = !(m_flag & IFF_UP);
//			}
//		} else link = "NONE";
//		if (link) name = name@link;
//	}
//
// So the presence of IFLA_LINK_NETNSID does double duty: it selects the cheap
// `if%u` suffix *and* suppresses the M-DOWN computation entirely. All three
// veths in the committed dump carry it, which is why ip_link_n shows
// `ve-nfb-vpn@if2` and no M-DOWN anywhere — a renderer that always resolved
// the name would emit `@enp1s0` instead, and one that always computed M-DOWN
// could emit it on a link `ip` leaves alone.
//
// # The -1 that must not be normalized
//
// On the resolving path, `ll_index_to_flags` returns -1 for an index that is
// not in the cache. `-1 & IFF_UP` is IFF_UP, which is non-zero, so
// `m_flag = !(...)` is **0** and there is no M-DOWN. A cache miss therefore
// behaves like "the peer is up", not like "the peer is down". Turning the -1
// into a 0 — the obvious Go instinct for "not found" — inverts it and prints
// M-DOWN on every unresolvable peer. That is the one behavior the NameTab
// interface documents at its method.
func LinkViewOf(li xtcpnl.LinkInfo, names NameTab) LinkView {
	v := LinkView{
		units:     names.Units(),
		MTU:       linkMTU(li),
		IfIndex:   li.Index,
		IfName:    li.Name,
		Qdisc:     li.Qdisc,
		LinkType:  names.Numeric().linkTypeName(&li),
		Address:   li.HWAddr(),
		Broadcast: li.BroadcastAddr(),
		AltNames:  li.AltNames,
	}
	// The state and mode words are presence-guarded, as print_linkinfo's
	// are (ip/ipaddress.c:858-860, 1040-1043): a message without
	// IFLA_OPERSTATE prints no state word at all, not "state UNKNOWN" — the
	// kernel always sends the attribute, so only a crafted blob rides the
	// difference.
	if li.HasOperState {
		v.OperState = operStateName(li.OperState)
	}
	if li.HasLinkMode {
		v.LinkMode = linkModeName(li.LinkMode)
	}

	// Presence is not the condition — see PermAddrDiffers. Setting this from
	// li.PermAddress != nil would put a permaddr token on nearly every link
	// in an ordinary dump, where `ip` prints none.
	if li.PermAddrDiffers() {
		v.PermAddr = li.PermAddr()
	}

	// Group and TxQLen are set only when the reply carried the attribute,
	// because iproute2 tests tb[IFLA_GROUP] and tb[IFLA_TXQLEN] for presence
	// (ip/ipaddress.c:1045,1155) and a reply with neither is a real case, not
	// a hypothetical: see xtcpnl.BuildDumpLinkRequestFamily on AF_INET6.
	if li.HasGroup {
		v.Group = names.Numeric().groupName(li.Group)
	}
	if li.HasEvent {
		v.event = linkEventToken(li.Event)
	}
	if li.HasTxQLen {
		txqlen := li.TxQLen
		v.TxQLen = &txqlen
	}

	if li.Broadcast != nil && li.Flags&unix.IFF_POINTOPOINT != 0 {
		v.LinkPointToPoint = true
	}

	// The outer test is presence and the inner one is the value, in that
	// order, because print_name_and_link distinguishes them — see LinkTarget.
	mdown := false
	if li.HasLink {
		switch {
		case li.Link == 0:
			// No underlying interface. Note this arm computes no M-DOWN:
			// there is no peer whose flags could be consulted.
			v.Link = LinkNone()
			v.nameSuffix = v.Link.String()
		case li.HasLinkNetnsID:
			idx := li.Link
			v.LinkIndex = &idx
			v.nameSuffix = "if" + strconv.FormatInt(int64(li.Link), 10)
		default:
			v.Link = &LinkTarget{Name: names.IndexToName(li.Link)}
			v.nameSuffix = v.Link.String()
			mdown = names.IndexToFlags(li.Link)&unix.IFF_UP == 0
		}
	}
	v.Flags = FlagTokens(li.Flags, mdown)

	if li.Master != 0 {
		v.Master = names.IndexToName(li.Master)
	}
	if li.HasLinkNetnsID {
		id := li.LinkNetnsID
		v.LinkNetnsID = &id
	}
	v.ProtoDown = li.HasProtoDown && li.ProtoDown != 0
	v.ProtoDownReason = protoDownReasons(li)
	return v
}

// LinkViewForAddr is LinkViewOf with the two differences `ip addr show` makes
// to the same stanza, both driven by variables print_linkinfo reads rather
// than by its arguments — which is why they are a separate constructor and
// not a field on LinkInfo.
//
//  1. **No `mode DEFAULT`.** print_linkmode is guarded by `do_link`
//     (ip/ipaddress.c:1043), and `do_link` is set only by `ipaddr_list_link`,
//     the `ip link show` entry point (:2417). The committed sidecars show
//     this directly: ip_link_n:1 has "state UNKNOWN mode DEFAULT group
//     default" and ip_addr_n:1 has "state UNKNOWN group default". Since
//     print_linkmode is the only emitter of the JSON "linkmode" key, the key
//     disappears from `ip -j addr show` too, which the omitempty tag handles.
//  2. **No `link/` line unless the family is AF_UNSPEC or AF_PACKET.** See
//     LinkView.omitLinkLine for what that moves rather than merely hides.
//
// family is the -4/-6/default selection as an AF_*, which for this command
// reaches the renderer unchanged; `link show`'s AF_PACKET override does not
// apply here.
//
// details is show_details, and it belongs to the SECOND difference rather than
// being a third one: the guard is `if (!filter.family || filter.family ==
// AF_PACKET || show_details)` (ip/ipaddress.c:1060), so -d is the third way to
// satisfy it and `ip -d -6 addr show` prints a `link/` line where `ip -6 addr
// show` prints none. The committed ip_addr_v6_n is that output, and it is the
// most useful two lines in the corpus for this renderer: the line comes back
// and NOT ONE detail token comes with it, because an AF_INET6 link dump
// carries no detail attribute. A renderer that emitted the run from the flag
// rather than from the attributes passes every other fixture and fails that
// one.
func LinkViewForAddr(li xtcpnl.LinkInfo, names NameTab, family uint8, details bool) LinkView {
	v := LinkViewForFamily(li, names, family, details)
	v.LinkMode = ""
	return v
}

// LinkViewForFamily is LinkViewForAddr with do_link set, as every address
// listing in a batch prints after an `ip link show` line (BT1).
func LinkViewForFamily(li xtcpnl.LinkInfo, names NameTab, family uint8, details bool) LinkView {
	v := LinkViewOf(li, names)
	if !details && family != unix.AF_UNSPEC && family != unix.AF_PACKET {
		v.omitLinkLine = true
		v.LinkType = ""
		v.Address = ""
		v.Broadcast = ""
		v.PermAddr = ""
		v.LinkPointToPoint = false
	}
	return v
}

// WithStats attaches the `-s` counter block, and is the only way one gets
// attached.
//
// It is a separate step from LinkViewOf because the two conditions iproute2
// requires are separate: `do_link && show_stats` is the caller's, and the
// attributes being present is the reply's. LinkViewOf sees only the reply, so
// a view it built alone would print counters for `ip -4 addr show`, whose
// link dump carries them unasked. Calling this from the `-s` path and nowhere
// else keeps the caller's half of the condition where the caller is.
//
// A reply that carried no counters still leaves Stats nil, which is
// __print_link_stats returning early on get_rtnl_link_stats_rta's -1
// (ip/ipaddress.c:832-834) — so "asked for and not sent" prints nothing
// rather than printing zeros.
//
// It sets all three stats fields together because they are one fact in three
// shapes, and a view with the text source set and the JSON pair clear would
// print counters and emit none.
//
// count is show_stats: above one, the block has the error counters too.
func (v LinkView) WithStats(li xtcpnl.LinkInfo, count int) LinkView {
	if li.Stats == nil {
		return v
	}
	v.Stats = li.Stats
	v.statsExtended = count > 1
	v.statsCarrier = li.CarrierChanges

	s := linkStatsJSONFor(li, count)
	if li.StatsIs64 {
		v.JSONStats64 = &s
	} else {
		v.JSONStats = &s
	}
	return v
}

// Text renders the view the way a plain `ip link show` stanza reads, newline
// terminated.
//
// The layout is print_linkinfo's call order (ip/ipaddress.c:1016-1333) with
// every `if (show_details)` branch removed, since goip does not implement -d:
//
//	1: lo: <LOOPBACK,UP,LOWER_UP> mtu 65536 qdisc noqueue state UNKNOWN mode DEFAULT group default qlen 1000
//	    link/loopback 00:00:00:00:00:00 brd 00:00:00:00:00:00
//
// Two spacing details are transcribed, not chosen. Each field's format string
// carries its own **trailing** space, so the first line ends in a trailing
// space whenever the last field printed was not qlen — which is exactly what
// the sidecar shows for docker0 ("group default " then end of line). And the
// second line's prefix is `"    link/%s "`, so a link with no IFLA_ADDRESS
// ends in two spaces: `"    link/netlink "` plus nothing, which ip_link_n:33
// confirms.
//
// An altname becomes its own continuation line. iproute2 emits it as
// `"%s    altname "` with _SL_ ("\n") as the leading argument, so the newline
// belongs to the altname rather than to the line before it — which is why the
// single trailing newline is written once at the end.
func (v LinkView) Text() string {
	var b strings.Builder

	name := v.IfName
	if v.nameSuffix != "" {
		name += "@" + v.nameSuffix
	}
	fmt.Fprintf(&b, "%d: %s: ", v.IfIndex, name)
	b.WriteString(joinFlags(v.Flags))

	if v.MTU != nil {
		fmt.Fprintf(&b, "mtu %d ", *v.MTU)
	}
	if v.Qdisc != "" {
		fmt.Fprintf(&b, "qdisc %s ", v.Qdisc)
	}
	if v.Master != "" {
		fmt.Fprintf(&b, "master %s ", v.Master)
	}
	if v.OperState != "" {
		fmt.Fprintf(&b, "state %s ", v.OperState)
	}
	if v.LinkMode != "" {
		fmt.Fprintf(&b, "mode %s ", v.LinkMode)
	}
	if v.Group != "" {
		fmt.Fprintf(&b, "group %s ", v.Group)
	}
	if v.TxQLen != nil && (*v.TxQLen != 0 || RenderQlenZero) {
		fmt.Fprintf(&b, "qlen %d", *v.TxQLen)
	}
	b.WriteString(v.event)

	if !v.omitLinkLine {
		fmt.Fprintf(&b, "\n    link/%s ", v.LinkType)
		b.WriteString(v.Address)
		if v.Broadcast != "" {
			if v.LinkPointToPoint {
				b.WriteString(" peer ")
			} else {
				b.WriteString(" brd ")
			}
			b.WriteString(v.Broadcast)
		}
		// Inside the same guard `ip` puts it in: the permaddr token belongs
		// to the link/ line and closes at ip/ipaddress.c:1112, so -4 and -6
		// drop it along with the rest of the line.
		if v.PermAddr != "" {
			b.WriteString(" permaddr ")
			b.WriteString(v.PermAddr)
		}
	}
	// Outside the guard above, so with omitLinkLine set this appends to the
	// stanza line rather than opening a second one. ip/ipaddress.c:1114.
	if v.LinkNetnsID != nil {
		if *v.LinkNetnsID >= 0 {
			fmt.Fprintf(&b, " link-netnsid %d", *v.LinkNetnsID)
		} else {
			b.WriteString(" link-netnsid unknown")
		}
	}
	if v.ProtoDown {
		b.WriteString(" protodown on ")
	}
	// No space before it, as ip's format has none (P14): after
	// `protodown on ` that reads right, and after a link/ line it does not.
	if len(v.ProtoDownReason) > 0 {
		b.WriteString("protodown_reason <")
		b.WriteString(strings.Join(v.ProtoDownReason, ","))
		b.WriteString(">")
	}
	// The `-d` run, and it lands here rather than anywhere else because
	// print_linkinfo's `if (show_details)` block opens at ip/ipaddress.c:1153
	// — AFTER the link-netnsid print at :1114 and BEFORE the stats at :1297.
	// It is not inside the omitLinkLine guard, and the committed goldens are
	// the proof: `ip -d -6 addr show` restores the link/ line (the guard at
	// :1060 tests show_details too) but prints no detail token at all,
	// because an AF_INET6 link dump carries none of the attributes.
	b.WriteString(v.detailText())
	if v.IfAlias != "" {
		b.WriteString("\n    alias ")
		b.WriteString(v.IfAlias)
	}

	// Before the altnames, not after, and that order is iproute2's rather
	// than arbitrary: print_linkinfo emits the stats block at
	// ip/ipaddress.c:1297-1300 and the IFLA_PROP_LIST altnames at
	// :1322-1327. Getting it backwards is invisible on every link in the
	// clean topology, none of which has an altname, and wrong on four of
	// the eleven links in the 7_1_8 dump.
	if v.Stats != nil {
		b.WriteString("\n")
		b.WriteString(linkStatsText(v.units, *v.Stats, v.statsExtended, v.statsCarrier))
	}

	for _, alt := range v.AltNames {
		fmt.Fprintf(&b, "\n    altname %s", alt)
	}
	b.WriteString("\n")

	return b.String()
}

// linkEvents is print_linkinfo's link_events (ip/ipaddress.c), by
// IFLA_EVENT_*.
var linkEvents = []string{"NONE", "REBOOT", "FEATURE CHANGE", "BONDING FAILOVER",
	"NOTIFY PEERS", "RESEND IGMP", "BONDING OPTION"}

// linkEventToken is print_link_event: the event's name and a space, its
// number, through "%d", for one past the table, and nothing for
// IFLA_EVENT_NONE.
func linkEventToken(event uint32) string {
	switch {
	case event >= uint32(len(linkEvents)):
		return "event " + strconv.Itoa(int(int32(event))) + " "
	case event == 0:
		return ""
	}
	return "event " + linkEvents[event] + " "
}

// protoDownReasons is print_proto_down's reason list, with ip's faults
// (P14): it tests the link's own tb[IFLA_PROTO_DOWN_REASON_VALUE], which is
// IFLA_BROADCAST, not the nest's, and reads the u32 value as a u8, so only
// reasons 0 to 7 print, and a value with none of them prints nothing. ip
// dereferences a missing value under a present IFLA_BROADCAST; goip prints
// nothing there, and the kernel never sends that nest.
func protoDownReasons(li xtcpnl.LinkInfo) []string {
	if !li.HasProtoDown || !li.HasProtoDownReason || li.Broadcast == nil || !li.HasProtoDownReasonValue {
		return nil
	}
	var out []string
	for i, reason := 0, uint8(li.ProtoDownReason); reason != 0; i, reason = i+1, reason>>1 {
		if reason&1 != 0 {
			out = append(out, strconv.Itoa(i))
		}
	}
	return out
}

// WithAlias adds the link's alias line, which print_linkinfo prints for
// `ip link show` (do_link) and, under -d, for `ip addr show` and the
// monitor.
func (v LinkView) WithAlias(li xtcpnl.LinkInfo) LinkView {
	v.IfAlias = li.IfAlias
	return v
}

// WithoutQlen drops the qlen token, as print_linkinfo does when
// filter.showqueue is clear: `ip monitor`'s filter, which
// ipaddr_reset_filter zeroes.
func (v LinkView) WithoutQlen() LinkView {
	v.TxQLen = nil
	return v
}
