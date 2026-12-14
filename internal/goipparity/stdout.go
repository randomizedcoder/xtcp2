//go:build goip_write

package goipparity

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// Structural stdout comparison — the plan's Risk 1.
//
// # Why stdout is compared at all, when the decision said "informational"
//
// Request parity is reply-independent. A goip that sends byte-identical
// requests and then discards every reply is a perfect green on every netlink
// tier there is, because nothing in pkg/nlparity looks at what either tool
// printed. That is the largest hole in the harness and it costs about a
// hundred lines to close, so the plan recommends overriding the decision and
// this is that override.
//
// # Why it is coarse
//
// Byte-for-byte stdout parity is explicitly out of scope, and for good
// reason: `ip`'s column widths are data-dependent, its flag ordering is a
// hand-written table, and its lifetime counters change between two runs a
// second apart. A gate on any of that would fail for reasons unrelated to
// goip. So the comparison is over a handful of structural facets that are
// stable across runs and still cannot be satisfied by an empty output.
//
// # Why the loci are a closed, enumerable set
//
// A locus is a persisted allowlist key, and an entry whose locus nothing
// derives matches nothing forever while presenting as a decision somebody
// made. pkg/nlparity learned that the hard way with the RTM_GETLINK request
// role. Here every locus this file can emit is one of Facets() or
// FacetKeyword(kw) for kw in Keywords() — a finite list, which is what lets
// TestStdoutLociAreEnumerable check the committed allowlist against it
// statically, before any capture exists.
//
// # Why suppressibility is split the way it is
//
// Set membership and line count are DivergencePresence, which
// DivergenceClass.Suppressible refuses. That is the whole point: "goip
// rendered three of the four links" and "goip rendered nothing" must not be
// allowlistable, or the hole this file exists to close reopens as an entry
// with a plausible-sounding reason. Keyword *values* are DivergenceValue and
// therefore suppressible, which is what the `stdout:` version-skew entries
// needed while the pin was 7.1.0 — 7.1.0 suppresses `qlen 0` where 7.2.0
// prints it, a skew in the reference tool rather than a goip defect. goip
// follows 7.2.0 now and those entries are gone, but the next such skew lands
// the same way.
//
// # Where this narrows the plan's suppression rule, and why
//
// The plan says suppression applies to value divergences only, "never to
// presence/absence, [...] or a goip that omits an attribute entirely would be
// masked by that attribute's value being noisy". A keyword that `ip` prints
// and goip does not is an absence, and it is nonetheless DivergenceValue
// here. That is deliberate, and the argument is that the rule was written
// about netlink attributes, where an absence means goip failed to decode
// something the kernel sent.
//
// A rendered keyword is not that. 7.1.0's `ip -6 addr show` printed `qlen
// 1000` for lo from a SIOCGIFTXQLEN ioctl (7.2.0 dropped the fallback), because the link dump inet6_dump_ifinfo answers
// carries no IFLA_TXQLEN at all — so there is nothing in the netlink reply for
// goip to have missed, and "absent" is a rendering decision rather than a
// decode failure. Treating it as unsuppressible would make `-6 addr show`
// permanently ungateable over a difference that is not about goip.
//
// What keeps the plan's protection intact is that the facets which would
// catch a genuinely broken renderer — ifnames, ifindexes, cidrs, macs and the
// line count — are all DivergencePresence and cannot be allowlisted at all.
// A goip that rendered nothing, or three links of four, fails on those no
// matter what any entry says about a keyword.

// StdoutFacet is one structural property of a command's rendered output.
type StdoutFacet string

// The set facets. Each is compared as a multiset, so a duplicated line is a
// finding rather than a coincidence.
const (
	// FacetLines is the line count. Coarse, and the first thing to move when
	// a renderer breaks.
	FacetLines StdoutFacet = "lines"
	// FacetIfNames is the set of interface names, taken from the stanza
	// headers. The peer suffix is stripped: `58: ve-nfb-vpn@if2:` contributes
	// `ve-nfb-vpn`, because iproute2 puts the bare name in JSON and only
	// concatenates the suffix for the text form, so keeping the suffix would
	// make this facet disagree with itself across -json.
	FacetIfNames StdoutFacet = "ifnames"
	// FacetDevNames is the set of device names taken from `dev NAME` tokens.
	//
	// This is what route and neighbor listings use in place of FacetIfNames,
	// which they cannot: reStanza is anchored on a `N: name` header and neither
	// object prints one, so without this facet both commands compare little
	// more than a line count. It is what catches "goip printed the right
	// number of route lines with no device on any of them".
	//
	// It is a separate facet rather than a keyword because a device name must
	// not be allowlistable — Facets() are DivergencePresence, keywords are
	// DivergenceValue.
	FacetDevNames StdoutFacet = "devnames"
	// FacetIfIndexes is the set of `N:` stanza prefixes.
	FacetIfIndexes StdoutFacet = "ifindexes"
	// FacetCIDRs is the set of address/prefixlen tokens, v4 and v6.
	FacetCIDRs StdoutFacet = "cidrs"
	// FacetMACs is the set of six-octet hardware addresses.
	FacetMACs StdoutFacet = "macs"
	// FacetNextHops counts the `nexthop` words that open each continuation
	// line of a multipath route (print_rta_multipath, ip/iproute.c:694).
	//
	// It is a bare-token count and not a keyword for a concrete reason: the
	// keyword pattern consumes the token after the name, and the token after
	// `nexthop` is `via`. Making `nexthop` a keyword therefore ate the `via`
	// on exactly the lines where the gateway matters most, and the ECMP pair
	// 192.0.2.10/192.0.2.11 vanished from the via facet entirely. Counting
	// the word on its own leaves `via` and `weight` to be read normally.
	FacetNextHops StdoutFacet = "nexthops"
	// FacetFlags is the set of route flag tokens print_rt_flags emits
	// (ip/iproute.c:388-417): linkdown, onlink, dead and the rest.
	//
	// These are bare positional tokens, not `<keyword> <value>` pairs, so a
	// keyword facet cannot carry them. `linkdown` is the clearest case and the
	// reason this exists: on a v4 route it is the last token on the line, so
	// reKeyword's trailing `\s+(\S+)` never matches it, and on a v6 route it
	// precedes `pref medium` and would be recorded with the meaningless value
	// `pref`. A locus that matches on v6 and never on v4, carrying a value
	// that is not the flag, is the dead-locus mistake this file's header is
	// about. The whole point of the mesh/ topology is that every route in it
	// is linkdown, so the token has to be compared somewhere.
	FacetFlags StdoutFacet = "flags"
	// FacetStatsHeaders is the `-s` block's column HEADINGS, one element per
	// RX or TX header line, as `RX:bytes,packets,errors,dropped,missed,mcast`.
	//
	// # Why the headings and not the counters
	//
	// `ip -s link show` is the first command here whose output is expected to
	// differ between two runs on an idle machine: every value on both value
	// lines is a live counter. Comparing those values is not merely useless,
	// it is invisible — a locus that differs between the two reference `ip`
	// captures lands in D_control and is subtracted from the test, so it
	// would report clean while asserting nothing. The same mechanism that
	// makes valid_lft safe to compare makes the counters pointless to.
	//
	// The column WIDTHS are equally unstable, and for the same reason: each
	// is grown to the widest value in it (size_columns, ip/ipaddress.c:530-550),
	// so the header's whitespace moves when a counter crosses a power of ten.
	// That rules out comparing the header lines verbatim.
	//
	// What is left is stable, and is also the part a renderer gets wrong:
	// which headings appear, in what order, for which direction, and how
	// many times. Splitting on whitespace discards exactly the widths and
	// keeps exactly that. Per-line rather than per-command, so a stats block
	// missing from one link of eleven is a count of 10 against 11 rather
	// than a set that still matches.
	//
	// It also catches the one conditional column: `compressed` is printed
	// only when the counter is non-zero (:751,791), and it is the seventh
	// element when present.
	//
	// # What it deliberately does not catch
	//
	// Placement. A block emitted after the altnames instead of before
	// produces the same headings in the same order, and FacetLines is
	// likewise blind to a reordering. That belongs to a render unit test,
	// where it has one (TestLinkViewTextStatsBeforeAltnames), and not here.
	FacetStatsHeaders StdoutFacet = "statsheaders"
	// FacetTnlLines is the set of `ip tunnel` and `ip tuntap` stanzas, each
	// whole: the header line (`gre1: gre/ip remote … ttl 32 key 5`,
	// `tun1: tun multi_queue vnet_hdr persist`) and the indented lines under
	// it (the gre flag sentences, `Attached to processes:…`), joined by
	// ` | ` with each line's whitespace collapsed. In JSON, an element is a
	// top-level object with an ifname and a mode (tunnel) or flags (tuntap)
	// and no ifindex, re-encoded with its keys sorted.
	//
	// Neither object prints an `N: name` header or a `dev` on every line,
	// and its words (ttl, key, one_queue, multi_queue) are not keywords, so
	// without this facet a goip printing the wrong ttl or dropping a flag
	// compared on the line count alone (ws-breadth-status.md, W8). A facet
	// rather than new keywords, which are global: `ttl` and `key` would
	// become loci of every section. The header patterns cannot match an
	// `ip link` stanza, which opens with `N: `, so no other section's
	// output yields an element.
	FacetTnlLines StdoutFacet = "tnllines"
)

// Facets returns the set facets in report order.
func Facets() []StdoutFacet {
	return []StdoutFacet{
		FacetLines, FacetIfNames, FacetDevNames, FacetIfIndexes,
		FacetCIDRs, FacetMACs, FacetNextHops, FacetFlags,
		FacetStatsHeaders, FacetDumpRecords, FacetTnlLines,
	}
}

// FacetKeyword is the facet for one `<keyword> <value>` pair family.
func FacetKeyword(kw string) StdoutFacet { return StdoutFacet("keyword:" + kw) }

// Locus renders the allowlist key's second half.
func (f StdoutFacet) Locus() string { return "stdout:" + string(f) }

// The compared keyword spellings, named once.
//
// These are the text form's words, and stdout_json.go's jsonKeywordKeys maps
// iproute2's JSON key names onto them. Fourteen of the twenty-three are
// spelled the SAME in both formats, so each of those words would otherwise be
// written three times across this package — once in keywords below and twice
// as a map entry's key and value — and a typo in any one of the three would
// create a locus the allowlist cannot name while looking like a working
// mapping. Naming them removes that failure mode rather than merely satisfying
// goconst: the identity entries in jsonKeywordKeys share the SAME constant on
// both sides, so "iproute2 spells this one identically" is stated by the code
// instead of by two literals that happen to agree today.
const (
	kwMtuCst          = "mtu"
	kwQdiscCst        = "qdisc"
	kwStateCst        = "state"
	kwModeCst         = "mode"
	kwGroupCst        = "group"
	kwQlenCst         = "qlen"
	kwMasterCst       = "master"
	kwScopeCst        = "scope"
	kwBrdCst          = "brd"
	kwLinkNetnsidCst  = "link-netnsid"
	kwProtoCst        = "proto"
	kwValidLftCst     = "valid_lft"
	kwPreferredLftCst = "preferred_lft"
	kwViaCst          = "via"
	kwMetricCst       = "metric"
	kwSrcCst          = "src"
	kwTableCst        = "table"
	kwAdvmssCst       = "advmss"
	kwWeightCst       = "weight"
	kwPrefCst         = "pref"
	kwPeerCst         = "peer"
	kwPermaddrCst     = "permaddr"
	kwLladdrCst       = "lladdr"
)

// keywords are the iproute2 output keywords whose values are compared.
//
// A closed list rather than "every second token", because `ip`'s output is
// only mostly key/value: `<BROADCAST,MULTICAST,UP>` and `link/ether` are
// positional, and a positional reading of them produces loci that move
// whenever a flag is added. Naming the keywords keeps the locus set finite.
//
// valid_lft and preferred_lft are deliberately included even though they
// change between any two runs. They are not special-cased out, because
// SubtractStdout removes them for free: a value that moved between the two
// reference captures is in the control and is subtracted from the test. A
// hand-written exclusion would also hide a goip that printed the lifetime of
// the wrong address.
//
// The second line is the route set. `mtu`, `proto` and `scope` are already
// here for link and addr and are reused rather than repeated — a duplicate
// would put the same locus in StdoutLoci twice and emit the finding twice.
//
// `nexthop` is NOT here, even though it is a route keyword, because the
// pattern consumes the token after the name and that token is `via`; see
// FacetNextHops.
//
// `pref` is not in the original list for this step but is required: every
// line of ip_route6 and every v6 line of ip_route_table_all ends in
// `pref medium`, so leaving it out would leave RTA_PREF — which had to be
// implemented for those goldens to match at all — uncompared.
//
// The route flag tokens (`linkdown` and friends) are deliberately NOT here;
// see FacetFlags for why a bare positional token cannot be a keyword.
//
// The third line is the ll_addr_n2a set, and it is here because the renders
// that produce those tokens now exist. `brd` was on the first line from the
// start, so the link half of a link-layer address divergence was caught and
// the other three were not:
//
//	peer      the IFF_POINTOPOINT arm of ip/ipaddress.c:1077-1084, which
//	          takes the place of `brd` rather than joining it
//	permaddr  ip/ipaddress.c:1101, printed only when it DIFFERS from the
//	          address, so its absence is as meaningful as its value
//	lladdr    ip/ipneigh.c:432, the neighbor half — formatted through the
//	          DEVICE's ifi_type, which is the divergence that made the
//	          whole ll_addr_n2a thread worth pulling
//
// None of the three appears in the clean or mesh topologies the parity tier
// builds, so adding them changes no current run. That is the point: they are
// here so the facet is CAPABLE when a topology that produces them is
// compared, rather than being added at the same time as the thing they are
// supposed to catch.
//
// The spellings are the kw*Cst constants above; the three sets this comment
// describes are the groups in the literal, in that order.
var keywords = []string{
	kwMtuCst, kwQdiscCst, kwStateCst, kwModeCst, kwGroupCst, kwQlenCst, kwMasterCst,
	kwScopeCst, kwBrdCst, kwLinkNetnsidCst, kwProtoCst, kwValidLftCst, kwPreferredLftCst,
	kwViaCst, kwMetricCst, kwSrcCst, kwTableCst, kwAdvmssCst, kwWeightCst, kwPrefCst,
	kwPeerCst, kwPermaddrCst, kwLladdrCst,
}

// Keywords returns the compared keywords, sorted, so a report's line order is
// stable enough to diff.
func Keywords() []string {
	out := make([]string, len(keywords))
	copy(out, keywords)
	sort.Strings(out)
	return out
}

// StdoutLoci is every locus this file can emit. The allowlist is checked
// against it; see the header.
func StdoutLoci() []string {
	out := make([]string, 0, len(Facets())+len(keywords))
	for _, f := range Facets() {
		out = append(out, f.Locus())
	}
	for _, kw := range Keywords() {
		out = append(out, FacetKeyword(kw).Locus())
	}
	sort.Strings(out)
	return out
}

// StdoutDivergence is one structural stdout finding.
//
// Kept out of nlparity.Divergence rather than folded into it: pkg/nlparity is
// netlink-only by construction, and its Level enum has no honest value for a
// finding about rendered text. Class is borrowed, though, so that the same
// Suppressible rule governs both halves of the harness — there is exactly one
// place that decides what may be allowlisted.
type StdoutDivergence struct {
	// Command is the argv both tools were driven with, and the allowlist key's
	// first half.
	Command string
	// Facet is what differed.
	Facet StdoutFacet
	// Class decides suppressibility. Presence for structure, Value for a
	// keyword's payload.
	Class nlparity.DivergenceClass
	// Ref and Sub are the differing elements on each side, rendered. Empty
	// means "nothing on this side", which is the finding worth reading.
	Ref, Sub string
}

// Locus is the allowlist key's second half.
func (d StdoutDivergence) Locus() string { return d.Facet.Locus() }

// Key is the finding's identity for allowlist lookup and control
// subtraction. It excludes Ref and Sub necessarily: a control diff's values
// differ from a test diff's by definition, so a key including them would
// never match and the subtraction would be a no-op that looked like one
// working.
func (d StdoutDivergence) Key() string {
	return fmt.Sprintf("%s|%s", d.Class, d.Locus())
}

// String renders a report line.
func (d StdoutDivergence) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "stdout %s %s", d.Class, d.Locus())
	switch {
	case d.Ref != "" && d.Sub != "":
		fmt.Fprintf(&b, ": ip=%s goip=%s", d.Ref, d.Sub)
	case d.Ref != "":
		fmt.Fprintf(&b, ": ip=%s goip=<absent>", d.Ref)
	case d.Sub != "":
		fmt.Fprintf(&b, ": ip=<absent> goip=%s", d.Sub)
	}
	return b.String()
}

// The extraction patterns. Anchored where `ip`'s format lets them be, because
// an unanchored ifname pattern matches half the line.
var (
	// A stanza header opens at column zero with `N: name` or `N: name@peer`.
	// Continuation lines are indented, which is how they are told apart.
	reStanza = regexp.MustCompile(`^(\d+):\s+([^:@\s]+)`)
	// A v4 CIDR. The octet bound is not validated: this is a set comparison,
	// and `999.0.0.1/8` appearing on exactly one side is still the finding.
	reCIDR4 = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3}/\d{1,2})\b`)
	// A v6 CIDR, requiring the double colon or two single ones so a MAC
	// cannot match it.
	reCIDR6 = regexp.MustCompile(`\b([0-9a-fA-F:]*:[0-9a-fA-F:]*:[0-9a-fA-F]*/\d{1,3})\b`)
	// Exactly six two-digit octets, which a compressed IPv6 address cannot
	// be: `ip` prints v6 with up to four digits per group.
	reMAC = regexp.MustCompile(`\b([0-9a-fA-F]{2}(?::[0-9a-fA-F]{2}){5})\b`)
	// `dev NAME`, as route, neigh and the nexthop continuation lines print
	// it. The leading \b is what keeps a name ending in `dev` — `netdev`, and
	// `ve-dev` is a plausible veth — from contributing its peer's name.
	//
	// A device literally named `dev` yields one match, not two: Go's regexp
	// scans for non-overlapping matches, so `dev dev` is consumed whole and
	// contributes the single element `dev`.
	reDev = regexp.MustCompile(`\bdev\s+(\S+)`)
)

// reTnlHeader matches an `ip tunnel` stanza header: the name, then the
// mode as print_tunnel spells it (ip/iptunnel.c, tnl_print_mode), any/ip
// to gre/ipv6. reTuntapHeader matches an `ip tuntap` one (ip/iptuntap.c,
// print_tuntap): the name, then tun or tap. The name must hold a non-digit,
// so `4: tun: <POINTOPOINT>` (an `ip link` stanza of a device named tun)
// is not one. reTnlCont is a stanza's continuation: an indented line.
// reTnlStatsHead matches an `ip tunnel -s` statistics heading — UNindented,
// unlike link stats' indented reStatsHeader form — and reTnlStatsRow one of
// its indented number rows (the ws/tunnel pw-010 and ec-010 corpus
// captures): the tables `ip -j -s tunnel show` also interleaves between the
// JSON objects (upstream iptunnel.c prints them with plain printf, T1). A
// heading joins an open stanza, so a plain `-s` listing's tables are part of
// each tunnel's element; a row is an ordinary indented continuation, which
// reTnlCont already takes. The JSON facet strips both shapes (see
// tnlStripStatsTables).
var (
	reTnlHeader    = regexp.MustCompile(`^([^\s:]+): (any|ip|ipv6|gre)/(ip|ipv6) `)
	reTuntapHeader = regexp.MustCompile(`^([^\s:]*[^\s:0-9][^\s:]*): (tun|tap)( |$)`)
	reTnlCont      = regexp.MustCompile(`^\s`)
	reTnlStatsHead = regexp.MustCompile(`^(RX|TX): Packets\b`)
	reTnlStatsRow  = regexp.MustCompile(`^\s+[0-9]`)
)

// tnlStanzaSepCst joins a tunnel stanza's lines into one element.
const tnlStanzaSepCst = " | "

// tnlStanzas is FacetTnlLines' text elements: each header line and the
// indented lines after it, joined, each line's whitespace collapsed.
func tnlStanzas(lines []string) []string {
	var out []string
	// cur is the open stanza so far; open is false between stanzas.
	cur, open := "", false
	flush := func() {
		if open {
			out = append(out, cur)
			cur, open = "", false
		}
	}
	for _, line := range lines {
		collapsed := strings.Join(strings.Fields(line), " ")
		switch {
		case reTnlHeader.MatchString(line) || reTuntapHeader.MatchString(line):
			flush()
			cur, open = collapsed, true
		case open && (reTnlCont.MatchString(line) || reTnlStatsHead.MatchString(line)):
			cur += tnlStanzaSepCst + collapsed
		default:
			flush()
		}
	}
	flush()
	return out
}

// tnlStripStatsTables removes iproute2's raw `ip tunnel -s` statistics
// tables from s: the unindented `RX: Packets…`/`TX: Packets…` headings and
// their indented number rows. jsonEntries retries a failed decode on the
// stripped text, so `ip -j -s tunnel show`'s objects (which the tables
// interleave and break, T1) compare as JSON instead of the whole listing
// falling to the text facet, which has no tunnel stanza to find. Only
// lines of exactly those two shapes are removed; a listing broken for
// any other reason strips to itself and still fails.
func tnlStripStatsTables(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(s, "\n") {
		if reTnlStatsHead.MatchString(line) || reTnlStatsRow.MatchString(line) {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}

// flagTokens are the bare flag words, spelled as render.RtFlagTokens /
// print_rt_flags and render.NeighFlagTokens / print_neigh spell them.
//
// The \b on both sides is doing real work: `offload` must not match inside
// `rt_offload`, and it does not, because `_` is a word character. The same
// boundary is what keeps `proxy` out of `proxy_arp`.
//
// # Two sources, one facet, and why that is not a conflation
//
// The first two lines are print_rt_flags (ip/iproute.c:388-417); the third is
// print_neigh's flag run (ip/ipneigh.c:440-451). They share a facet because
// they share a SHAPE — bare positional tokens, compared for presence — and
// because no single command emits both: a route listing has no neighbors in
// it and a neighbor listing has no routes. `offload` is in both vocabularies
// and was already here as the route spelling; one entry serves both, since
// the facet is a set of words and not a map to their origin.
//
// # Four of the five are live; one is not
//
// `proxy` was live the moment it was listed. `neigh show proxy` is a compared
// and GATED command, and both lines of its committed golden end in the token:
//
//	192.0.2.60 dev goip0 proxy
//	2001:db8::60 dev goip0 proxy
//
// That it was missing is the point — the command whose entire reason for
// existing is that `proxy` dispatches the kernel to a DIFFERENT table
// (pneigh_dump_table) was comparing the token that says so only as part of a
// line count.
//
// `router`, `extern_learn` and `extern_valid` became live with the flagged
// neighbors added to nltopo::build_clean. That proc is shared: the capture
// script builds the `dumps/` namespace from it (capture-netlink-dumps.exp:374)
// and the parity harness builds its own from the same code
// (goip-parity.exp:265), so a topology entry becomes a fixture and a compared
// line in one move. `neigh show` is gated, so all three are enforced rather
// than advisory. The combined entry puts all three on one line, which is the
// only place the facet sees tokens from both ndm_flags and NDA_FLAGS_EXT
// adjacent.
//
// `managed` is the one that stays dormant, and the obstacle is the device
// rather than the flag. A dummy carries IFF_NOARP, so every neighbor on it is
// NUD_NOARP, and `ip neigh show`'s default filter is `0xFF & ~NUD_NOARP`
// (ip/ipneigh.c:523) — the entry exists and is simply not printed. Reaching
// it needs the veth pair in build_mesh, a namespace the parity tier does not
// build. Listed for completeness of print_neigh's run, as `peer` and
// `permaddr` are in keywords: the facet is capable before the thing it
// catches exists, rather than arriving with it.
//
// `locked` is deliberately ABSENT, and it is the one token in print_neigh's
// vocabulary that a future topology still could not produce: iproute2 prints
// it from bridge/fdb.c:121 only, so it belongs to `bridge fdb` output and not
// to any `ip` command this harness compares. Listing it would create a locus
// that can never match.
var flagTokens = []string{
	"dead", "onlink", "pervasive", "offload", "trap", "notify",
	"linkdown", "unresolved", "rt_offload", "rt_trap", "rt_offload_failed",
	"router", "proxy", "managed", "extern_learn", "extern_valid",
}

var reFlag = regexp.MustCompile(`\b(` + strings.Join(flagTokens, "|") + `)\b`)

// reNextHop matches the bare `nexthop` word; see FacetNextHops.
var reNextHop = regexp.MustCompile(`\bnexthop\b`)

// reStatsHeader matches an `    RX: …` or `    TX: …` column-heading line and
// captures the direction and the headings.
//
// The leading `^\s+` is load-bearing twice over. It excludes a stanza line,
// which opens at column zero — an interface really can be named `RX` — and it
// excludes `ip -s -s`'s `    RX errors:` line, where the colon does not
// follow the direction. goip rejects `-s -s`, but `ip` does not, and this
// pattern runs over `ip`'s output too.
var reStatsHeader = regexp.MustCompile(`^\s+(RX|TX):\s+(\S.*)$`)

// reKeyword matches `<keyword> <value>` for the compared keywords, built once
// from the table so the two cannot drift.
var reKeyword = regexp.MustCompile(
	`\b(` + strings.Join(keywords, "|") + `)\s+(\S+)`)

// multiset counts occurrences, because a duplicated element is a finding.
type multiset map[string]int

// add records one occurrence.
func (m multiset) add(s string) { m[s]++ }

// diff renders the symmetric difference of two multisets as two sorted,
// comma-joined strings, or two empty strings when they are equal.
//
// Sorted so the report is diffable, and rendered with counts only where a
// count is above one, so the common case reads as a plain list.
func (m multiset) diff(other multiset) (refOnly, subOnly string) {
	var refs, subs []string
	seen := make(map[string]bool, len(m)+len(other))
	for k := range m {
		seen[k] = true
	}
	for k := range other {
		seen[k] = true
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		a, b := m[k], other[k]
		if a == b {
			continue
		}
		if a > b {
			refs = append(refs, render(k, a-b))
		} else {
			subs = append(subs, render(k, b-a))
		}
	}
	return strings.Join(refs, ","), strings.Join(subs, ",")
}

// render writes an element, with its surplus count when that is above one.
func render(k string, n int) string {
	if n == 1 {
		return k
	}
	return fmt.Sprintf("%s x%d", k, n)
}

// stdoutFacets extracts every facet of one side's output.
//
// # Two formats, one locus set
//
// `ip -j` and `goip -j` emit JSON, where not one of the patterns below
// matches: reStanza needs an `N: name` header, reKeyword needs whitespace
// after the keyword rather than `": "`, and an address and its prefix length
// are separate keys. A text-only extraction over JSON yields empty sets, and
// empty sets match empty sets — so a `-j` row would have reported PASS
// against a goip that printed `[]`.
//
// jsonFacets closes that by filling the SAME facets and the SAME keywords
// from JSON. It adds no locus: StdoutLoci() is unchanged, so the allowlist
// and TestStdoutLociAreEnumerable are untouched by the existence of the
// second format. See stdout_json.go.
//
// # A third format, which adds one locus
//
// A dump file, `route save`'s or `address save`'s, is recognized by its magic
// and fills FacetDumpRecords alone, a locus no text or JSON output reaches.
// See stdout_dump.go.
//
// # Why the dispatch is per side rather than per command
//
// The format is detected from the output, not from the argv, and each side is
// detected on its own. That is deliberate: a goip that printed text where
// `ip` printed JSON is a divergence, and detecting per side reports it as
// one — a large pile of findings across every facet — where a per-command
// decision would have forced both sides through one extractor and compared
// the wrong things quietly.
func stdoutFacets(s string) map[StdoutFacet]multiset {
	sets := newFacetSets()
	if elems, ok := dumpFileRecords(s); ok {
		dumpFacets(elems, sets)
		return sets
	}
	if entries, ok := jsonEntries(s); ok {
		jsonFacets(entries, sets)
		return sets
	}
	textFacets(s, sets)
	return sets
}

// newFacetSets returns an empty multiset for every locus this file can emit.
//
// Every facet is present and empty rather than absent, because multiset.diff
// over a missing key and an empty one are the same answer and a nil map would
// make the extractors responsible for initialization.
func newFacetSets() map[StdoutFacet]multiset {
	sets := make(map[StdoutFacet]multiset, len(Facets())+len(keywords))
	for _, f := range Facets() {
		sets[f] = multiset{}
	}
	for _, kw := range keywords {
		sets[FacetKeyword(kw)] = multiset{}
	}
	return sets
}

// textFacets extracts every facet of one side's TEXT output in a single pass.
func textFacets(s string, sets map[StdoutFacet]multiset) {
	lines := splitLines(s)
	for _, st := range tnlStanzas(lines) {
		sets[FacetTnlLines].add(st)
	}
	for _, line := range lines {
		// The line count is a multiset over the *line numbers*, not over the
		// lines: comparing the lines themselves would be byte-for-byte
		// parity by the back door, which is out of scope. A count is all
		// this facet claims to be.
		sets[FacetLines].add("line")

		if m := reStanza.FindStringSubmatch(line); m != nil {
			sets[FacetIfIndexes].add(m[1])
			sets[FacetIfNames].add(m[2])
		}
		for _, m := range reCIDR4.FindAllString(line, -1) {
			sets[FacetCIDRs].add(m)
		}
		for _, m := range reCIDR6.FindAllString(line, -1) {
			sets[FacetCIDRs].add(strings.ToLower(m))
		}
		for _, m := range reMAC.FindAllString(line, -1) {
			sets[FacetMACs].add(strings.ToLower(m))
		}
		for _, m := range reDev.FindAllStringSubmatch(line, -1) {
			sets[FacetDevNames].add(m[1])
		}
		for _, m := range reFlag.FindAllString(line, -1) {
			sets[FacetFlags].add(m)
		}
		for _, m := range reNextHop.FindAllString(line, -1) {
			sets[FacetNextHops].add(m)
		}
		// strings.Fields is what discards the widths: it collapses every
		// run of spaces, so the same headings at two different column
		// widths produce the same element. See FacetStatsHeaders.
		if m := reStatsHeader.FindStringSubmatch(line); m != nil {
			sets[FacetStatsHeaders].add(
				m[1] + ":" + strings.Join(strings.Fields(m[2]), ","))
		}
		for _, m := range reKeyword.FindAllStringSubmatch(line, -1) {
			sets[FacetKeyword(m[1])].add(m[2])
		}
	}
}

// splitLines splits on newlines, treating a trailing newline as a terminator
// rather than as an extra empty line. The empty string is zero lines, not
// one — which matters, because "goip printed nothing" is the finding this
// facet exists to catch and an off-by-one there would report 1 against 1.
func splitLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// CompareStdout compares two renderings of one command structurally.
//
// One finding per facet, naming the symmetric difference — not one per
// differing element. A goip that rendered no links at all should produce a
// handful of readable findings rather than one per interface, and the locus
// set has to stay finite for the allowlist to be checkable.
func CompareStdout(command, ref, sub string) []StdoutDivergence {
	refSets, subSets := stdoutFacets(ref), stdoutFacets(sub)

	var out []StdoutDivergence
	emit := func(f StdoutFacet, class nlparity.DivergenceClass) {
		r, s := refSets[f].diff(subSets[f])
		if r == "" && s == "" {
			return
		}
		out = append(out, StdoutDivergence{
			Command: command, Facet: f, Class: class, Ref: r, Sub: s,
		})
	}

	// Structure is unsuppressible; see the header.
	for _, f := range Facets() {
		emit(f, nlparity.DivergencePresence)
	}
	// Keyword values are, which is what the committed qlen entries need.
	for _, kw := range Keywords() {
		emit(FacetKeyword(kw), nlparity.DivergenceValue)
	}
	return out
}

// SubtractStdout removes from test every finding whose Key also appears in
// control, once per occurrence.
//
// The same D_control trick as the netlink side, for the same reason: a
// difference that shows up between the two *reference* captures is by
// construction not attributable to goip. It is what makes valid_lft and
// preferred_lft comparable at all without a hand-written volatile list.
func SubtractStdout(test, control []StdoutDivergence) []StdoutDivergence {
	if len(control) == 0 {
		return test
	}
	budget := make(map[string]int, len(control))
	for _, d := range control {
		budget[d.Key()]++
	}
	out := make([]StdoutDivergence, 0, len(test))
	for _, d := range test {
		if budget[d.Key()] > 0 {
			budget[d.Key()]--
			continue
		}
		out = append(out, d)
	}
	return out
}

// StdoutReport is the stdout half of one command's result.
type StdoutReport struct {
	// Command is the argv both tools were driven with.
	Command string
	// Findings survived control subtraction and allowlisting.
	Findings []StdoutDivergence
	// ControlSuppressed moved between the two reference captures.
	ControlSuppressed []StdoutDivergence
	// AllowSuppressed were matched by an allowlist entry. Value class only,
	// because Suppresses refuses the rest.
	AllowSuppressed []StdoutDivergence
	// ControlSize is |D_control| for stdout, the noise sentinel.
	ControlSize int
	// Compared is false when a side's output was not recorded, in which case
	// nothing above was measured and the caller must not read a clean report
	// as a passing one.
	Compared bool
}

// Failed reports whether the stdout comparison should fail a build.
func (r StdoutReport) Failed() bool { return len(r.Findings) != 0 }

// CompareStdoutWithControl is the whole stdout comparison: diff, control
// subtraction, allowlisting. al may be nil, which suppresses nothing.
func CompareStdoutWithControl(
	command, ipA, goip, ipB string, al *nlparity.Allowlist,
) StdoutReport {
	control := CompareStdout(command, ipA, ipB)
	all := CompareStdout(command, ipA, goip)

	r := StdoutReport{Command: command, ControlSize: len(control), Compared: true}

	kept := SubtractStdout(all, control)
	if len(kept) != len(all) {
		keptKeys := make(map[string]int, len(kept))
		for _, d := range kept {
			keptKeys[d.Key()]++
		}
		for _, d := range all {
			if keptKeys[d.Key()] > 0 {
				keptKeys[d.Key()]--
				continue
			}
			r.ControlSuppressed = append(r.ControlSuppressed, d)
		}
	}

	for _, d := range kept {
		if al != nil && al.Suppresses(command, d.Locus(), d.Class) {
			r.AllowSuppressed = append(r.AllowSuppressed, d)
			continue
		}
		r.Findings = append(r.Findings, d)
	}
	return r
}
