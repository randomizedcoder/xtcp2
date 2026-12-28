package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// scopeNames is rtnl_rtscope_n2a's table, and unlike every other name table in
// this package it has no static initializer in iproute2 at all: rtnl_rtscope_tab
// starts empty and is filled entirely from a config file
// (rtnl_rtscope_initialize -> rtnl_tab_initialize("/etc/iproute2/rt_scopes"),
// lib/rt_names.c). The five entries below are the contents of the rt_scopes
// file iproute2 ships, transcribed:
//
//	0	global
//	255	nowhere
//	254	host
//	253	link
//	200	site
//
// So baking them in is the same trade-off already taken for group names, and
// it carries the same caveat: a host that has edited rt_scopes will diverge.
// An id with no entry renders as its decimal value, which is also what `ip -N`
// does for every id.
var scopeNames = map[uint8]string{
	0:   "global",
	200: "site",
	253: "link",
	254: "host",
	255: "nowhere",
}

// scopeName is rtnl_rtscope_n2a (lib/rt_names.c).
func scopeName(scope uint8) string {
	if n, ok := scopeNames[scope]; ok {
		return n
	}
	return strconv.FormatUint(uint64(scope), 10)
}

// addrProtoNames is rtnl_addrprot_tab's static initializer
// (lib/rt_names.c:300-305), the IFAPROT_* names. This one *does* have a static
// table, which is why it is a slice here and scopeNames is not.
var addrProtoNames = [...]string{"unspec", "kernel_lo", "kernel_ra", "kernel_ll"}

// addrProtoName is rtnl_addrprot_n2a. The fallback is `%#x`, not decimal —
// different from every other n2a in this file, and transcribed rather than
// harmonized.
func addrProtoName(proto uint8) string {
	if int(proto) < len(addrProtoNames) {
		return addrProtoNames[proto]
	}
	return fmt.Sprintf("%#x", proto)
}

// familyName is lib/utils.c's family_name, returning "" where it returns
// "???" — print_addrinfo tests the first character for '?' and takes a
// different branch, with a different format string and a different JSON key,
// rather than printing the sentinel. Returning the empty string makes the
// caller's branch unavoidable instead of letting "???" leak into output.
func familyName(family uint8) string {
	switch family {
	case unix.AF_INET:
		return "inet"
	case unix.AF_INET6:
		return "inet6"
	case unix.AF_PACKET:
		return "link"
	case unix.AF_BRIDGE:
		return "bridge"
	case unix.AF_MPLS:
		return "mpls"
	}
	return ""
}

// ifaFlagNames is ifa_flag_data (ip/ipaddress.c:1379-1412) in table order,
// which print_ifa_flags walks in order and which therefore decides the token
// order on every address line.
//
// # Two entries share IFA_F_SECONDARY, and only the first one can ever print
//
// The table's first two rows are {"secondary", IFA_F_SECONDARY} and
// {"temporary", IFA_F_SECONDARY}. print_ifa_flags clears the bit at the end of
// every iteration (`flags &= ~flag_data->mask`), so by the time the loop
// reaches "temporary" the bit is gone and that row is unreachable as a print.
// The rendering it looks like it provides comes from a special case inside the
// *first* row instead:
//
//	if (flag_data->mask == IFA_F_SECONDARY && ifa->ifa_family == AF_INET6)
//		print "temporary" else print flag_data->name
//
// The duplicate row exists for the parsing direction. Collapsing the two into
// one entry here would be the faithful thing to do; keeping both, with the
// second marked unreachable, is what makes the next reader check.
//
// # IFA_F_PERMANENT prints when it is CLEAR, under a different name
//
// Its row emits "dynamic" on absence rather than anything on presence, which
// is the one inversion in the table and the reason this cannot be a plain
// bit-to-name map. Its position (index 8) still decides where "dynamic" lands
// among the other tokens: ip_addr_n:14 is "temporary deprecated dynamic",
// which is indices 0, 6, 8 in order.
var ifaFlagNames = []struct {
	bit  uint32
	name string
	// v6Secondary marks the row whose name changes to "temporary" for an
	// AF_INET6 address.
	v6Secondary bool
	// permanentInverted marks the row that prints when the bit is clear.
	permanentInverted bool
	// unreachable marks a row the bit-clearing makes dead; see above.
	unreachable bool
}{
	{bit: unix.IFA_F_SECONDARY, name: "secondary", v6Secondary: true},
	{bit: unix.IFA_F_SECONDARY, name: "temporary", unreachable: true},
	{bit: unix.IFA_F_NODAD, name: "nodad"},
	{bit: unix.IFA_F_OPTIMISTIC, name: "optimistic"},
	{bit: unix.IFA_F_DADFAILED, name: "dadfailed"},
	{bit: unix.IFA_F_HOMEADDRESS, name: "home"},
	{bit: unix.IFA_F_DEPRECATED, name: "deprecated"},
	{bit: unix.IFA_F_TENTATIVE, name: "tentative"},
	{bit: unix.IFA_F_PERMANENT, name: "permanent", permanentInverted: true},
	{bit: unix.IFA_F_MANAGETEMPADDR, name: "mngtmpaddr"},
	{bit: unix.IFA_F_NOPREFIXROUTE, name: "noprefixroute"},
	{bit: unix.IFA_F_MCAUTOJOIN, name: "autojoin"},
	{bit: unix.IFA_F_STABLE_PRIVACY, name: "stable-privacy"},
}

// IfaFlagByName is lookup_flag_data_by_name (ip/ipaddress.c:1417-1425): the
// mask of the first ifa_flag_data row whose name equals name, by strcmp.
//
// It walks the same table as IfaFlagTokens, unreachable row included. That
// row is "temporary", and here it is the parsing direction the comment above
// keeps it for: `ip addr show temporary` filters on IFA_F_SECONDARY. The
// table's "permanent" row is found by name too; the "dynamic" and "primary"
// inversions are get_filter's, not this lookup's.
func IfaFlagByName(name string) (uint32, bool) {
	for i := range ifaFlagNames {
		if ifaFlagNames[i].name == name {
			return ifaFlagNames[i].bit, true
		}
	}
	return 0, false
}

// IfaFlagTokens renders ifa_flags the way print_ifa_flags does, returning the
// named tokens and, separately, the residue of bits the table does not name.
//
// # Why the residue is returned apart from the names, and not as a token
//
// print_ifa_flags has two outputs, not one, and they are the only place in
// print_addrinfo where the text and JSON forms are not the same value under
// two spellings (ip/ipaddress.c:1442-1451):
//
//	if (is_json_context())
//		print_string(PRINT_JSON, "ifa_flags", NULL, "%02x" of flags);
//	else
//		fprintf(fp, "flags %02x ", flags);
//
// The named flags are a keyword in text and a boolean KEY in JSON; the residue
// is a `flags 1000` token in text and an "ifa_flags": "1000" STRING in JSON.
// Folding the residue into the token slice — which this function used to do —
// made the JSON renderer's only honest option parsing its own output back
// apart, so the two are returned as what they are.
//
// The returned string is empty when every bit was named, which is the common
// case and the whole corpus.
func IfaFlagTokens(flags uint32, family uint8) (names []string, ifaFlags string) {
	var out []string
	rest := flags
	for _, f := range ifaFlagNames {
		if f.unreachable {
			continue
		}
		switch {
		case f.permanentInverted:
			if rest&f.bit == 0 {
				out = append(out, "dynamic")
			}
		case rest&f.bit != 0:
			if f.v6Secondary && family == unix.AF_INET6 {
				out = append(out, "temporary")
			} else {
				out = append(out, f.name)
			}
		}
		rest &= ^f.bit
	}
	if rest != 0 {
		return out, fmt.Sprintf("%02x", rest)
	}
	return out, ""
}

// AddrView is one address as `ip addr show` presents it.
//
// The fields carry no JSON tags: MarshalJSON writes the members itself, in
// print_addrinfo's order, under the key names of its print_*(PRINT_ANY,
// "<key>", …) call sites. Those are taken from the source rather than from
// sample output, so a key that `ip` emits only in JSON is still right.
type AddrView struct {
	// Filtered is an address a selector dropped: `{}` under -j in 7.3.0.
	Filtered bool

	// index and dev lead the line under -o, and are "index" and "dev" under
	// -o -j. withDevice is set when they print; see WithDevice.
	index      int32
	dev        string
	withDevice bool

	// Family and FamilyIndex are mutually exclusive, and which one is set
	// changes the JSON key as well as the text: print_addrinfo emits
	// "family" for a family it can name and "family_index" for one it
	// cannot (ip/ipaddress.c:1596-1601).
	Family      string
	FamilyIndex *uint8

	// Local, Address, PrefixLen and Metric are print_addrinfo's
	// `if (rta_tb[IFA_LOCAL])` block (ip/ipaddress.c:1617-1641), and print
	// only when hasLocal is set; see hasLocal.
	Local     string
	PrefixLen uint8

	// Address is `ip`'s "address" key, which is the PEER on a point-to-point
	// address and is emitted only when it differs from Local. The naming is
	// iproute2's and it is the reverse of the wire's: IFA_LOCAL is the local
	// address and IFA_ADDRESS is the peer.
	Address string

	// Metric is IFA_RT_PRIORITY, `metric N` and "metric". A pointer because
	// presence decides, not the value: a metric of 0 still prints.
	Metric *uint32

	Broadcast string

	// Anycast and Multicast are IFA_ANYCAST and IFA_MULTICAST, `any ADDR`
	// and `mcast ADDR`. They come only in RTM_{NEW,DEL}{ANYCAST,MULTICAST}
	// messages, which `ip addr show` never receives and `ip monitor
	// maddress acaddress` does (ip/ipmonitor.c:156-160). They are printed
	// outside the local block, so a group membership prints with no
	// address before it: `    inet6 mcast ff02::1 scope link `.
	Anycast   string
	Multicast string

	Scope string

	// Flags are the print_ifa_flags named tokens. `ip -j` does not emit an
	// array: every named flag is its own boolean key
	// (print_bool(PRINT_JSON, flag_data->name, NULL, true),
	// ip/ipaddress.c:1434-1435), and the committed golden dumps/ip_addr_json
	// says plainly that `ip` emits "nodad": true.
	Flags []string

	// IfaFlags is the "%02x" of the bits the table does not name, which `ip`
	// emits under a key of its own rather than among the booleans. Empty
	// means every bit was named. See IfaFlagTokens for why this is a second
	// field and not a thirteenth token.
	IfaFlags string

	// Proto is the IFA_PROTO name. Text prints it only when it is non-zero;
	// JSON whenever the attribute was sent (`proto || is_json_context()`,
	// ip/ipaddress.c:1682-1688), which is jsonProto.
	Proto string
	Label string

	// ValidLifetime and PreferredLifetime are pointers because absent
	// IFA_CACHEINFO prints no lifetime line at all, which is different from a
	// lifetime of zero. 0xFFFFFFFF is "forever".
	ValidLifetime     *uint32
	PreferredLifetime *uint32

	// deprecated selects `%dsec` over `%usec` for the preferred lifetime,
	// and print_int over print_uint in JSON. print_addrinfo branches on
	// IFA_F_DEPRECATED for that one field, so a kernel reporting a negative
	// preferred lifetime on a deprecated address would print the negative
	// rather than a huge unsigned. Keeping the branch means keeping the bit.
	deprecated bool

	// hasLocal is rta_tb[IFA_LOCAL] after print_addrinfo's aliasing: false
	// only when the message carried neither IFA_LOCAL nor IFA_ADDRESS, which
	// is every multicast and anycast message. It is a flag rather than
	// `Local != ""` so a zero-length attribute, which still opens the block,
	// is not mistaken for an absent one.
	hasLocal bool

	// jsonProto is IFA_PROTO present; see Proto. A non-zero Proto counts
	// as present without HasProto, since nothing else could have set it.
	jsonProto bool

	// protoUnspec is IFA_PROTO 0, whose name depends on -N.
	protoUnspec bool
}

// AddrViewOf resolves a decoded address for rendering.
//
// The IFA_LOCAL/IFA_ADDRESS aliasing is already done by xtcpnl.ParseNewAddr in
// both directions, so what is left here is the comparison print_addrinfo makes
// between them: the peer is printed only when the two differ, over the
// family's address length rather than the slice length
// (ip/ipaddress.c:1607-1617).
//
// num is -N, as an address resolves no index and so takes no NameTab.
//
// IFA_MC_USERS is decoded and not rendered: 7.1.0's print_addrinfo does not
// print it.
func AddrViewOf(ai xtcpnl.AddrInfo, num Numeric) AddrView {
	v := AddrView{
		Family:    familyName(ai.Family),
		Local:     addrString(ai.Local, ai.Family),
		PrefixLen: ai.Prefixlen,
		Broadcast: addrString(ai.Broadcast, ai.Family),
		Anycast:   addrString(ai.Anycast, ai.Family),
		Multicast: addrString(ai.Multicast, ai.Family),
		Scope:     num.scopeName(ai.Scope),
		Label:     ai.Label,
		hasLocal:  ai.Local != nil,
		jsonProto: ai.HasProto || ai.Proto != 0,
	}
	v.Flags, v.IfaFlags = IfaFlagTokens(ai.Flags, ai.Family)
	if v.Family == "" {
		fam := ai.Family
		v.FamilyIndex = &fam
	}
	if !equalAddrBytes(ai.Address, ai.Local, ai.Family) {
		v.Address = addrString(ai.Address, ai.Family)
	}
	if ai.HasRtPriority {
		metric := ai.RtPriority
		v.Metric = &metric
	}
	if v.jsonProto {
		v.Proto = num.addrProtoName(ai.Proto)
		v.protoUnspec = ai.Proto == 0
	}
	if ai.HasCacheInfo {
		valid := ai.CacheInfo.Valid
		preferred := ai.CacheInfo.Preferred
		v.ValidLifetime = &valid
		v.PreferredLifetime = &preferred
		v.deprecated = ai.Flags&unix.IFA_F_DEPRECATED != 0
	}
	return v
}

// MarshalJSON writes the object member by member, in print_addrinfo's order
// (ip/ipaddress.c:1596-1700):
//
//	family | family_index
//	local, address, prefixlen, metric    only when hasLocal
//	broadcast, anycast, multicast
//	scope
//	one boolean per named flag, then ifa_flags
//	protocol, label
//	valid_life_time, preferred_life_time
//
// # Why a method here is safe when LinkView cannot have one
//
// LinkView deliberately has no MarshalJSON, because AddrGroupView EMBEDS it
// and encoding/json gives an embedded type's marshaler precedence over field
// promotion — a LinkView.MarshalJSON would make `ip -j addr show` lose
// addr_info entirely (link.go:94-104). AddrView is not embedded anywhere; it
// appears only as AddrGroupView.AddrInfo's element type, where the marshaler
// is called per element and composes normally. The distinction is the
// embedding, not the package convention.
//
// # Why the order is written out and not left to struct tags
//
// The flag booleans sit between "scope" and "protocol", and no struct field
// order puts a variable set of keys there. JSON member order carries no
// meaning, but goip's output is compared byte for byte against every
// captured `ip -j addr show` (TestAddrShowReadbackGoldens), and that holds
// only if the order is `ip`'s.
func (v AddrView) MarshalJSON() ([]byte, error) {
	if v.Filtered {
		return []byte("{}"), nil
	}
	w := jsonObject{}
	if v.withDevice {
		w.member("index", v.index)
		w.member("dev", v.dev)
	}
	if v.Family != "" {
		w.member("family", v.Family)
	} else if v.FamilyIndex != nil {
		w.member("family_index", *v.FamilyIndex)
	}
	if v.hasLocal {
		w.member("local", v.Local)
		if v.Address != "" {
			w.member("address", v.Address)
		}
		w.member("prefixlen", v.PrefixLen)
		if v.Metric != nil {
			w.member("metric", *v.Metric)
		}
	}
	if v.Broadcast != "" {
		w.member("broadcast", v.Broadcast)
	}
	if v.Anycast != "" {
		w.member("anycast", v.Anycast)
	}
	if v.Multicast != "" {
		w.member("multicast", v.Multicast)
	}
	w.member("scope", v.Scope)
	for _, f := range v.Flags {
		w.member(f, true)
	}
	if v.IfaFlags != "" {
		w.member("ifa_flags", v.IfaFlags)
	}
	if v.jsonProto {
		w.member("protocol", v.Proto)
	}
	if v.Label != "" {
		w.member("label", v.Label)
	}
	if v.ValidLifetime != nil && v.PreferredLifetime != nil {
		w.member("valid_life_time", *v.ValidLifetime)
		if v.deprecated && *v.PreferredLifetime != xtcpnl.IfaLifetimeInfinityCst {
			w.member("preferred_life_time", int32(*v.PreferredLifetime))
		} else {
			w.member("preferred_life_time", *v.PreferredLifetime)
		}
	}
	return w.bytes()
}

// jsonObject writes one compact JSON object member by member, keeping the
// first marshaling error.
type jsonObject struct {
	b   bytes.Buffer
	err error
}

func (o *jsonObject) member(key string, val any) {
	if o.err != nil {
		return
	}
	k, err := json.Marshal(key)
	if err != nil {
		o.err = err
		return
	}
	v, err := json.Marshal(val)
	if err != nil {
		o.err = err
		return
	}
	if o.b.Len() == 0 {
		o.b.WriteByte('{')
	} else {
		o.b.WriteByte(',')
	}
	o.b.Write(k)
	o.b.WriteByte(':')
	o.b.Write(v)
}

func (o *jsonObject) bytes() ([]byte, error) {
	if o.err != nil {
		return nil, o.err
	}
	if o.b.Len() == 0 {
		return []byte("{}"), nil
	}
	o.b.WriteByte('}')
	return o.b.Bytes(), nil
}

// equalAddrBytes is print_addrinfo's memcmp: four bytes for AF_INET and
// sixteen for everything else, which is the literal
// `ifa->ifa_family == AF_INET ? 4 : 16`. Comparing the full slices instead
// would be equivalent here and wrong on a family whose address is longer than
// the field iproute2 looks at.
func equalAddrBytes(a, b []byte, family uint8) bool {
	n := 16
	if family == unix.AF_INET {
		n = 4
	}
	if len(a) < n || len(b) < n {
		return len(a) == len(b) && string(a) == string(b)
	}
	return string(a[:n]) == string(b[:n])
}

// addrString is format_host_rta with name resolution off, which is what `ip`
// does for an address dump unless -r is given.
//
// netip is used rather than a hand-rolled formatter because its output is
// RFC 5952 and so is glibc's inet_ntop: both compress the longest run of two
// or more zero groups, leave a single zero group uncompressed, strip leading
// zeros within a group, and lowercase the hex. The committed sidecar exercises
// all four (`fd10:10:4::2`, `fe80::609:73ff:fecf:d8d0`).
//
// The agreement stops at IPv4-mapped addresses, and netip.Addr.Unmap is
// deliberately NOT called here. glibc renders a 16-byte
// 0:…:ffff:c000:0201 as "::ffff:192.0.2.1" (measured), keeping the prefix,
// whereas Unmap would turn it into the bare "192.0.2.1". Sixteen bytes came
// off the wire on an AF_INET6 address, so sixteen bytes' worth of text is the
// faithful rendering; the kernel does not put a mapped address on an
// interface, which is why the divergence had to be reasoned about rather than
// observed.
//
// A length that matches neither family renders as bare lowercase hex rather
// than being dropped, so a malformed attribute is visible instead of silently
// becoming an empty field.
func addrString(b []byte, family uint8) string {
	if len(b) == 0 {
		return ""
	}
	switch {
	case family == unix.AF_INET && len(b) == 4,
		family == unix.AF_INET6 && len(b) == 16:
		if a, ok := netip.AddrFromSlice(b); ok {
			return a.String()
		}
	case family == unix.AF_MPLS && len(b)%xtcpnl.MPLSLabelEntrySizeCst == 0:
		return mplsNtop(b)
	}
	var sb strings.Builder
	for _, c := range b {
		fmt.Fprintf(&sb, "%02x", c)
	}
	return sb.String()
}

// Text renders one address line, plus its lifetime continuation line when the
// reply carried IFA_CACHEINFO. Newline terminated.
//
// print_addrinfo's field order (ip/ipaddress.c:1578-1707), which is not the
// order the attributes arrive in:
//
//	inet 172.16.50.219/24 metric 50 brd 172.16.50.255 scope global dynamic noprefixroute enp1s0
//	   valid_lft 47871sec preferred_lft 47871sec
//
// The address, peer, prefix length and metric are one block, printed only
// when the message had an address (hasLocal); `any` and `mcast` come after
// `brd`, outside it.
//
// Three spacing details, all transcribed:
//
//   - the prefix is `"    %s "` on the family name, and `/%d ` on the prefix
//     length, so every field carries its own trailing space;
//   - the label is `"%s"` with no trailing space, so a v4 line ends flush and
//     a v6 line — which has no IFA_LABEL — ends in a trailing space. ip_addr_n
//     shows both, and the difference is not cosmetic for a byte comparison;
//   - the lifetime line is indented seven spaces, not four.
func (v AddrView) Text() string { return v.text("\n") }

// OnelineText changes the lifetime separator while preserving the label verbatim.
func (v AddrView) OnelineText() string { return v.text(onelineSL) }

func (v AddrView) text(sl string) string {
	var b strings.Builder

	if v.withDevice {
		fmt.Fprintf(&b, "%d: %s", uint32(v.index), v.dev)
	}
	switch {
	case v.Family != "":
		fmt.Fprintf(&b, "    %s ", v.Family)
	case v.FamilyIndex != nil:
		// The unnameable-family fallback is a whole different format string.
		fmt.Fprintf(&b, "    family %d ", *v.FamilyIndex)
	}

	if v.hasLocal {
		b.WriteString(v.Local)
		if v.Address != "" {
			fmt.Fprintf(&b, " peer %s", v.Address)
		}
		fmt.Fprintf(&b, "/%d ", v.PrefixLen)
		if v.Metric != nil {
			fmt.Fprintf(&b, "metric %d ", *v.Metric)
		}
	}

	if v.Broadcast != "" {
		fmt.Fprintf(&b, "brd %s ", v.Broadcast)
	}
	if v.Anycast != "" {
		fmt.Fprintf(&b, "any %s ", v.Anycast)
	}
	if v.Multicast != "" {
		fmt.Fprintf(&b, "mcast %s ", v.Multicast)
	}
	fmt.Fprintf(&b, "scope %s ", v.Scope)
	for _, f := range v.Flags {
		fmt.Fprintf(&b, "%s ", f)
	}
	if v.IfaFlags != "" {
		fmt.Fprintf(&b, "flags %s ", v.IfaFlags)
	}
	// IFA_PROTO 0 is printed only in JSON.
	if v.Proto != "" && !v.protoUnspec {
		fmt.Fprintf(&b, "proto %s ", v.Proto)
	}
	b.WriteString(v.Label)

	if v.ValidLifetime != nil && v.PreferredLifetime != nil {
		b.WriteString(sl + "       valid_lft ")
		b.WriteString(lifetime(*v.ValidLifetime, false))
		b.WriteString(" preferred_lft ")
		b.WriteString(lifetime(*v.PreferredLifetime, v.deprecated))
	}
	b.WriteString("\n")
	return b.String()
}

// WithDevice is v led by its index and device, which print_addrinfo adds
// under filter.oneline. A Filtered address prints neither.
func (v AddrView) WithDevice(index int32, dev string) AddrView {
	v.index, v.dev, v.withDevice = index, dev, true
	return v
}

// lifetime is the valid_lft/preferred_lft value: "forever" for
// INFINITY_LIFE_TIME, else the seconds with a "sec" suffix. signed selects
// `%dsec` over `%usec`, which print_addrinfo does for the preferred lifetime
// of a deprecated address only.
func lifetime(v uint32, signed bool) string {
	if v == xtcpnl.IfaLifetimeInfinityCst {
		return "forever"
	}
	if signed {
		return strconv.FormatInt(int64(int32(v)), 10) + "sec"
	}
	return strconv.FormatUint(uint64(v), 10) + "sec"
}

// AddrGroupView is what `ip addr show` prints for one link: the link stanza,
// then that link's addresses.
//
// The nesting mirrors iproute2's own loop, which walks the *link* list and
// calls print_selected_addrinfo per link (ip/ipaddress.c:2320-2334) rather
// than walking addresses. That is why an address whose ifindex matches no link
// in the dump is not printed at all, and why the JSON shape is a link object
// with an addr_info array inside it.
type AddrGroupView struct {
	LinkView

	// AddrInfo is nil only under -0, which opens no addr_info array.
	AddrInfo []AddrView `json:"addr_info,omitzero"`

	// Headerless is print_linkinfo returning 0, which only `ip address show
	// label PATTERN` does (ip/ipaddress.c:1002-1003): it returns before
	// printing anything, so the group is its address lines alone, with no
	// stats after them because the caller prints those only for res > 0.
	// In JSON that leaves the object ipaddr_list_flush_or_save opens around
	// every link holding only its addr_info array.
	Headerless bool `json:"-"`

	// The `-s` counter block, and the three fields below are declared AFTER
	// AddrInfo for a reason that is invisible in Go and decisive in JSON.
	//
	// # Why these duplicate LinkView's and do not reuse them
	//
	// print_link_stats runs at ip/ipaddress.c:2333, which is AFTER
	// print_selected_addrinfo at :2332. So on this object the counters come
	// BELOW the address lines, where `ip -s link show` puts them directly
	// under the link stanza (print_linkinfo, :1297-1300). LinkView renders
	// the second layout and LinkView.WithStats is the only way to reach it,
	// so this object deliberately does not call it.
	//
	// encoding/json emits an embedded struct's promoted fields at the
	// position of the embedding, so LinkView's `stats64`/`stats` keys would
	// land BEFORE `addr_info` — the opposite of iproute2's order. Declaring
	// the same JSON names here fixes that: on a tag conflict encoding/json
	// takes the field at the SHALLOWER depth, so these win outright and
	// LinkView's promoted pair is dropped rather than duplicated.
	//
	// The Go names differ from LinkView's on purpose. Naming them Stats and
	// JSONStats64 would shadow the embedded fields, and then `g.Stats` would
	// silently mean one of two things depending on how the reader counts
	// depth. Different names make `g.LinkStats` and `g.LinkView.Stats` two
	// visibly different expressions, which is what they are.
	LinkStats         *xtcpnl.RtnlLinkStats64 `json:"-"`
	linkStatsExtended bool
	linkStatsCarrier  xtcpnl.U32Attr

	JSONLinkStats64 *LinkStatsJSON `json:"stats64,omitempty"`
	JSONLinkStats   *LinkStatsJSON `json:"stats,omitempty"`
}

// WithStats attaches the `-s` counter block to the GROUP, below the addresses.
//
// It is AddrGroupView's counterpart to LinkView.WithStats and splits the
// condition the same way: `!do_link && show_stats` is the caller's half and
// the attributes being present is the reply's. A reply with neither
// IFLA_STATS nor IFLA_STATS64 leaves every field nil and prints nothing,
// which is __print_link_stats returning early on get_rtnl_link_stats_rta's -1
// (ip/ipaddress.c:832-834) — "asked for and not sent" must print nothing
// rather than a block of zeros.
//
// All three fields move together because they are one fact in three shapes;
// a view with the text source set and the JSON pair clear would print
// counters under `ip -s addr show` and emit none under `ip -s -j addr show`.
//
// count is show_stats, as in LinkView.WithStats.
func (g AddrGroupView) WithStats(li xtcpnl.LinkInfo, count int) AddrGroupView {
	if li.Stats == nil {
		return g
	}
	g.LinkStats = li.Stats
	g.linkStatsExtended = count > 1
	g.linkStatsCarrier = li.CarrierChanges

	s := linkStatsJSONFor(li, count)
	if li.StatsIs64 {
		g.JSONLinkStats64 = &s
	} else {
		g.JSONLinkStats = &s
	}
	return g
}

// Text renders the link stanza, its address lines, and the `-s` block last.
//
// Ranged by index: AddrView is 232 bytes and Text reads it, so the value form
// copies every address in the group to call a method on it.
//
// The newline is on the other side of the block from the link object's. Here
// print_link_stats does `__print_link_stats(...); print_nl()`
// (ip/ipaddress.c:840-848); there print_linkinfo does `print_nl();
// __print_link_stats(...)` (:1297-1300). LinkStatsText emits neither, so each
// caller supplies its own and the two differ by exactly that.
func (g AddrGroupView) Text() string {
	var b strings.Builder
	if !g.Headerless {
		b.WriteString(g.LinkView.Text())
	}
	for i := range g.AddrInfo {
		b.WriteString(g.AddrInfo[i].Text())
	}
	if g.LinkStats != nil && !g.Headerless {
		b.WriteString(linkStatsText(g.units, *g.LinkStats, g.linkStatsExtended, g.linkStatsCarrier))
		b.WriteString("\n")
	}
	return b.String()
}

// addrGroupFields is AddrGroupView without its methods, so MarshalJSON can
// hand the ordinary case back to encoding/json.
type addrGroupFields AddrGroupView

// MarshalJSON is encoding/json's output for a group with a header, and
// `{"addr_info":[...]}` for a Headerless one.
func (g AddrGroupView) MarshalJSON() ([]byte, error) {
	if g.Headerless {
		// `ip` opens the array whether or not an address follows.
		if g.AddrInfo == nil {
			g.AddrInfo = []AddrView{}
		}
		return json.Marshal(struct {
			AddrInfo []AddrView `json:"addr_info"`
		}{g.AddrInfo})
	}
	return json.Marshal(addrGroupFields(g))
}
