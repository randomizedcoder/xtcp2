package nlparity

// go test ./pkg/nlparity/ -run TestAllowlist
//
// The allowlist's own tests. Two tables and a census:
//
//   - TestAllowlistLoad validates the loader against constructed documents.
//     Constructed is right here and not a fixture: every row is about a
//     MALFORMED file, and a malformed file is not something a capture produces.
//   - TestAllowlistSuppression is the one that matters. It asserts that the
//     values-only rule holds for every unsuppressible class at a locus that IS
//     allowlisted, which is the exact shape of the bug the rule exists to stop.
//   - TestAllowlistCommitted censuses the committed file: no entries since
//     goip follows the 7.2.0 pin, none of the retired 7.1.0 skews back, and
//     the gated command list exactly as measured.

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// doc builds an allowlist document from entries, so a row can state the one
// field it is about instead of a whole JSON literal.
func doc(t *testing.T, gated []string, entries ...Entry) []byte {
	t.Helper()
	if entries == nil {
		entries = []Entry{}
	}
	if gated == nil {
		gated = []string{}
	}
	b, err := json.Marshal(map[string]any{
		"_comment":       []string{"test document"},
		"entries":        entries,
		"gated_commands": gated,
	})
	if err != nil {
		t.Fatalf("doc: marshal: %v", err)
	}
	return b
}

// okEntry is a minimal valid entry; rows mutate one field of it.
func okEntry() Entry {
	return Entry{
		Command: "link show",
		Locus:   "request:RTM_GETLINK:IFLA_EXT_MASK",
		Kind:    KindAcceptedDivergence,
		Reason:  "a reason, which is mandatory",
	}
}

func TestAllowlistLoad(t *testing.T) {
	skew := func() Entry {
		e := okEntry()
		e.Kind = KindVersionSkew
		e.IPVersion = "7.1.0"
		return e
	}

	tests := []struct {
		description string
		input       []byte
		wantErr     error
		wantEntries int
		wantGated   []string
	}{
		{
			description: "positive: a valid document loads every entry and its gated list",
			input: doc(t, []string{"link show"}, okEntry(), func() Entry {
				e := okEntry()
				e.Locus = "request:RTM_GETADDR:ifa_family"
				return e
			}()),
			wantEntries: 2,
			wantGated:   []string{"link show"},
		},
		{
			description: "positive: a version-skew entry with an ip_version loads",
			input:       doc(t, nil, skew()),
			wantEntries: 1,
		},
		{
			description: "negative: an unknown kind is refused rather than becoming a fifth category",
			input: doc(t, nil, func() Entry {
				e := okEntry()
				e.Kind = "probably-fine"
				return e
			}()),
			wantErr: ErrAllowlistBadKind,
		},
		{
			description: "negative: an entry with no reason is a refusal to explain",
			input: doc(t, nil, func() Entry {
				e := okEntry()
				e.Reason = ""
				return e
			}()),
			wantErr: ErrAllowlistNoReason,
		},
		{
			description: "negative: a version-skew entry with no ip_version cannot expire when the pin moves",
			input: doc(t, nil, func() Entry {
				e := skew()
				e.IPVersion = ""
				return e
			}()),
			wantErr: ErrAllowlistNoIPVersion,
		},
		{
			description: "negative: an ip_version on a non-skew kind claims to be about a release and is not",
			input: doc(t, nil, func() Entry {
				e := okEntry()
				e.IPVersion = "7.1.0"
				return e
			}()),
			wantErr: ErrAllowlistIPVersionUnked,
		},
		{
			description: "negative: an entry with no command matches every command or none, so it is refused",
			input: doc(t, nil, func() Entry {
				e := okEntry()
				e.Command = ""
				return e
			}()),
			wantErr: ErrAllowlistNoCommand,
		},
		{
			description: "negative: an entry with no locus would suppress a whole command",
			input: doc(t, nil, func() Entry {
				e := okEntry()
				e.Locus = ""
				return e
			}()),
			wantErr: ErrAllowlistNoLocus,
		},
		{
			description: "negative: a document that is not JSON at all",
			input:       []byte("{entries: [] }"),
			wantErr:     ErrAllowlistBadJSON,
		},
		{
			description: "boundary: empty entries and empty gated_commands are valid - it is the honest starting state",
			input:       doc(t, nil),
			wantEntries: 0,
			wantGated:   nil,
		},
		{
			description: "boundary: an entry whose reason is a single space is present, so it loads",
			input: doc(t, nil, func() Entry {
				e := okEntry()
				e.Reason = " "
				return e
			}()),
			wantEntries: 1,
		},
		{
			description: "boundary: a gated command with no entries is the goal state, not an error",
			input:       doc(t, []string{"link show"}),
			wantEntries: 0,
			wantGated:   []string{"link show"},
		},
		{
			description: "corner: two entries sharing a locus are ambiguous precedence, so the load fails",
			input:       doc(t, nil, okEntry(), okEntry()),
			wantErr:     ErrAllowlistDuplicate,
		},
		{
			description: "corner: the same locus under a DIFFERENT command is not a duplicate",
			input: doc(t, nil, okEntry(), func() Entry {
				e := okEntry()
				e.Command = "addr show"
				return e
			}()),
			wantEntries: 2,
		},
		{
			description: "corner: the duplicate check sees past a command/locus split, so \"a\"+\"bc\" != \"ab\"+\"c\"",
			input: doc(t, nil, Entry{Command: "a", Locus: "bc", Kind: KindSideSocket, Reason: "r"},
				Entry{Command: "ab", Locus: "c", Kind: KindSideSocket, Reason: "r"}),
			wantEntries: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, err := LoadAllowlist(tc.input)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want errors.Is(_, %v)", err, tc.wantErr)
				}
				if got != nil {
					t.Fatalf("got a non-nil Allowlist alongside an error; there is no partially-valid result")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got.Entries) != tc.wantEntries {
				t.Fatalf("len(Entries) = %d, want %d", len(got.Entries), tc.wantEntries)
			}
			for _, c := range tc.wantGated {
				if !got.IsGated(c) {
					t.Fatalf("IsGated(%q) = false, want true", c)
				}
			}
			if len(tc.wantGated) == 0 && len(got.GatedCommands) != 0 {
				t.Fatalf("GatedCommands = %v, want empty", got.GatedCommands)
			}
		})
	}
}

func TestAllowlistSuppression(t *testing.T) {
	// One entry, and every row below asks about THAT locus. A row that expects
	// no suppression is therefore asserting the rule, not a missing entry.
	const cmd = "link show"
	const locus = "reply:RTM_NEWLINK:ifindex=2:IFLA_QDISC"
	a, err := LoadAllowlist(doc(t, []string{cmd}, Entry{
		Command: cmd,
		Locus:   locus,
		Kind:    KindVolatileFallback,
		Reason:  "the qdisc name moved between the two control captures",
	}))
	if err != nil {
		t.Fatalf("LoadAllowlist: %v", err)
	}

	tests := []struct {
		description string
		command     string
		locus       string
		class       DivergenceClass
		want        bool
	}{
		{
			description: "positive: a value divergence at an allowlisted locus is suppressed",
			command:     cmd, locus: locus, class: DivergenceValue, want: true,
		},
		{
			description: "positive: the same locus is suppressed for a volatile-fallback entry, so the kind does not change the values-only rule",
			command:     cmd, locus: locus, class: DivergenceValue, want: true,
		},
		{
			description: "negative: a PRESENCE divergence at the same locus is still reported - the whole rule",
			command:     cmd, locus: locus, class: DivergencePresence, want: false,
		},
		{
			description: "negative: a transaction-count divergence is never suppressible",
			command:     cmd, locus: locus, class: DivergenceTransactionCount, want: false,
		},
		{
			description: "negative: a key-set divergence is never suppressible",
			command:     cmd, locus: locus, class: DivergenceKeySet, want: false,
		},
		{
			description: "negative: a key-order divergence is never suppressible",
			command:     cmd, locus: locus, class: DivergenceKeyOrder, want: false,
		},
		{
			description: "negative: an attribute-order divergence is never suppressible",
			command:     cmd, locus: locus, class: DivergenceAttrOrder, want: false,
		},
		{
			description: "negative: a value divergence at an UNLISTED locus is reported",
			command:     cmd, locus: "reply:RTM_NEWLINK:ifindex=3:IFLA_QDISC", class: DivergenceValue, want: false,
		},
		{
			description: "boundary: the same locus under a different command does not match",
			command:     "addr show", locus: locus, class: DivergenceValue, want: false,
		},
		{
			description: "boundary: an empty command and locus match nothing, since neither can be stored",
			command:     "", locus: "", class: DivergenceValue, want: false,
		},
		{
			description: "corner: a class value outside the declared set is unsuppressible, not silently a value",
			command:     cmd, locus: locus, class: DivergenceClass(200), want: false,
		},
		{
			description: "corner: a locus that is a PREFIX of the entry's does not match, so a divergence that moves goes red",
			command:     cmd, locus: "reply:RTM_NEWLINK:ifindex=2", class: DivergenceValue, want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := a.Suppresses(tc.command, tc.locus, tc.class); got != tc.want {
				t.Fatalf("Suppresses(%q, %q, %s) = %v, want %v",
					tc.command, tc.locus, tc.class, got, tc.want)
			}
			// The entry is a fact about the file; suppression is a decision
			// about a finding. Asserting both on the same row is what documents
			// that they are different questions.
			_, found := a.Lookup(tc.command, tc.locus)
			wantFound := tc.command == cmd && tc.locus == locus
			if found != wantFound {
				t.Fatalf("Lookup(%q, %q) found = %v, want %v", tc.command, tc.locus, found, wantFound)
			}
		})
	}
}

func TestAllowlistCommitted(t *testing.T) {
	a, err := EmbeddedAllowlist()
	if err != nil {
		t.Fatalf("EmbeddedAllowlist: %v", err)
	}

	// The seven skews that stood against iproute2 7.1.0, retired when the pin
	// moved to 7.2.0 and goip moved with it (internal/goip/req.ExtMaskLLMap,
	// render.RenderQlenZero). They are listed so that none comes back
	// quietly: goip sends and prints what 7.2.0 does at each of these, so an
	// entry here again would be suppressing a divergence goip has stopped
	// having, or hiding one it has started having again.
	//
	// Keyed by command AND locus, which is what Entry.key() is keyed on. The
	// request loci end in `dump` and `get` because a locus must be spelled the
	// way the differ DERIVES it — see requestRole in nlparity_diff.go — and the
	// stdout loci are internal/goipparity's StdoutLoci() member.
	retired := []struct{ command, locus string }{
		{"neigh show", "request:RTM_GETLINK:IFLA_EXT_MASK:dump"},
		{"neigh show dev", "request:RTM_GETLINK:IFLA_EXT_MASK:dump"},
		{"neigh show proxy", "request:RTM_GETLINK:IFLA_EXT_MASK:dump"},
		{"link show dev", "request:RTM_GETLINK:IFLA_EXT_MASK:get"},
		{"link show", "stdout:keyword:qlen"},
		{"-6 addr show", "stdout:keyword:qlen"},
		{"-s -6 addr show", "stdout:keyword:qlen"},
	}

	// Every command a measured-clean Tier C run has earned, in the order the
	// runs happened. Hoisted to function scope because two rows below read it
	// and they assert opposite directions: one that each of these IS gated,
	// one that NOTHING ELSE is. Keeping a single list is what makes the pair
	// a containment check rather than two lists that can drift apart.
	earned := []string{
		"link show",
		"-4 link show",
		"-6 link show",
		"link show dev",
		"addr show",
		"-4 addr show",
		"-6 addr show",
		"addr show dev",
		"route show",
		"route show table all",
		"-6 route show",
		"route show dev",
		"neigh show",
		"neigh show dev",
		"neigh show proxy",
		"-d link show",
		"-d addr show",
		"-d route show",
		"-d neigh show",
		"rule show",
		"-4 rule show",
		"-6 rule show",
		"-d rule show",
		"-s link show",
		// The `-s` sweep's three quiet rows, gated on runs 4 and 5 at
		// fb67da4 and quiet on all five: 0/0/0 in the first three runs,
		// 0/0 in these two. `-s -6 addr show` is the one whose quiet is
		// structural rather than sampled — `-s` cannot reach a PF_INET6
		// link dump's wire at all, inet6_fill_ifinfo hardcoding
		// ext_filter_mask to 0.
		//
		// The sweep's other two are deliberately still out: `-s addr show`
		// is noisy with variance (2/2/6 then 2/2) and so belongs to the
		// `-s link show` bar rather than this one, and `-s neigh show` is
		// stable at nl=2, which is the weaker evidence for a noisy row.
		// They are the ungated surface the row below names.
		"-s -6 addr show",
		"-s route show",
		"-s rule show",
		// Seven of the sixteen rows ntable/netconf/stats/vrf added, gated on
		// runs 8 and 9 - the first live grounding of those objects. Both runs
		// reported GOIP_PARITY_PASS with stdout=0 and no unsuppressed findings,
		// txns matching ip: ntable 2/2 on all three forms, netconf 2/2, vrf
		// 1/1. vrf is the pristine pair (nl=0); ntable and netconf are noisy on
		// the IFLA_STATS/type-64 counters D_control absorbs, nl moving 5->4 and
		// 4->6 across runs. The OTHER nine rows (the stats family and the two
		// netconf-dev forms) diverge on the wire - RTM_GETSTATS type(94) and a
		// per-name RTM_GETLINK that goip answers from a plain dump - so they
		// stay ungated with that reason in goip-parity-allowlist.json's _comment.
		"ntable show",
		"-s ntable show",
		"-j ntable show",
		"netconf show",
		"-j netconf show",
		"vrf show",
		"-j vrf show",
		// The three `vrf show NAME` rows - the single-lookup path (VS4 of
		// docs/netlink/vrf-show-name.md, `ipvrf_get_table` iplink_vrf.c:102-166)
		// - gated on two consecutive clean ungated runs measured 2026-11-01,
		// both GOIP_PARITY_PASS 510/510 with GOIP_PARITY_UNGATED_CLEAN,
		// txns 1/1, control nl=0 stdout=0, and identical captures on all
		// three sides: vrf_show_name 2 datagrams / 12 bytes (`goipvrf 100\n`),
		// vrf_show_default 2 / 12 (`default 254\n`), vrf_show_novrf 2 / 0
		// (stdout silent; `Invalid VRF` is stderr, dropped).
		"vrf show goipvrf",
		"vrf show default",
		"vrf show goip0",
		// The three `vrf show NAME` family rows (VF2 of
		// docs/netlink/vrf-family-forms.md, the parked decision-8 increment)
		// - gated on two consecutive clean ungated runs measured 2026-11-04,
		// both GOIP_PARITY_PASS 513/513 with GOIP_PARITY_UNGATED_CLEAN, txns
		// 1/1, control nl=0 stdout=0, the answer and stdout the plain NAME
		// row's own — the family byte is the whole difference the rows carry
		// (iplink_vrf.c:110-113; the kernel resolves the name without
		// consulting the family, rtnetlink.c:4346-4355).
		"-4 vrf show goipvrf",
		"-6 vrf show goipvrf",
		"-0 vrf show goipvrf",
		// nexthop and addrlabel, gated on runs 10 and 11 - the first live
		// grounding of those two objects, which were replay-grounded only.
		// Both runs GOIP_PARITY_PASS with stdout=0 and no unsuppressed findings,
		// txns matching ip: nexthop 3/3, addrlabel 1/1. All five are pristine
		// (control: nl=0), the vrf bar; the -j forms do not reach the wire and
		// -6 addrlabel show is byte-identical to addrlabel show.
		"nexthop show",
		"-j nexthop show",
		"addrlabel show",
		"-6 addrlabel show",
		"-j addrlabel show",
		// The three nexthop selector rows, gated on two runs at iproute2
		// 7.2.0: GOIP_PARITY_PASS with stdout=0, control nl=0 and txns 2/2,
		// 3/3 and 4/4 on both.
		"nexthop show dev goip0",
		"nexthop show master goipvrf",
		"nexthop show vrf goipvrf",
		// The six maddress rows (NX4d), gated on two maddress section runs
		// at iproute2 7.3.0 (2026-11-10): GOIP_PARITY_PASS with stdout=0 and
		// control nl=0 on both, txns 5/5, 4/4, 4/4, 5/5, 3/3 and 1/1, the
		// reports alike but for the pids.
		"maddress show",
		"-4 maddress show",
		"-6 maddress show",
		"-j maddress show",
		"maddress show dev d0",
		"maddress show dev nosuch",
		// The seven NX8 nexthop -s rows, gated on two nexthop section runs at
		// iproute2 7.3.0 (2026-11-12): GOIP_PARITY_PASS with stdout=0 and
		// control nl=0 on both, txns 2/2 on the four dumps and 1/1 on the
		// three gets.
		"-s nexthop show",
		"-s -s nexthop show",
		"-j -s nexthop show",
		"-j -s -s nexthop show",
		"-s nexthop get id 10",
		"-s nexthop show id 12",
		"-d nexthop show id 12",
		// The twenty NX9 rows, gated on two route,nexthop section runs on the
		// parity guest's rpl and ioam6 kernel (2026-11-12): GOIP_PARITY_PASS
		// with stdout=0 and control nl=0 on both, txns 2/2, every write rc 0.
		// The seven readbacks, the bpf route and nexthop among them:
		"-6 route show table main",
		"-j -6 route show table main",
		"-d -6 route show table main",
		"-4 route show table main",
		"-j -4 route show table main",
		"-6 nexthop show",
		"-j -6 nexthop show",
		// The thirteen rpl and ioam6 writes:
		"-6 route add 2001:db8:2::/64 encap rpl segs 2001:db8:9::1 dev d0",
		"-6 route add 2001:db8:2::/64 encap rpl segs 2001:db8:9::1,2001:db8:9::2,2001:db8:9::3 dev d0",
		"-6 route add 2001:db8:2::/64 encap rpl dev d0",
		"-6 route add 2001:db8:2::/64 encap ioam6 mode encap tundst 2001:db8:9::1 trace prealloc type 0x800000 ns 1 size 12 dev d0",
		"-6 route add 2001:db8:2::/64 encap ioam6 mode auto tundst 2001:db8:9::1 trace prealloc type 0x800000 ns 1 size 12 dev d0",
		"-6 route add 2001:db8:2::/64 encap ioam6 freq 1000000/1000000 trace prealloc type 0x800000 ns 1 size 12 dev d0",
		"-6 route add 2001:db8:2::/64 encap ioam6 trace prealloc type 0x800000 ns 1 size 4 dev d0",
		"-6 route add 2001:db8:2::/64 encap ioam6 trace prealloc type 0x800000 ns 1 size 244 dev d0",
		"-6 route add 2001:db8:2::/64 encap ioam6 trace prealloc type 0x800000 ns 65535 size 12 dev d0",
		"-6 nexthop add id 81 encap rpl segs 2001:db8:9::1 dev d0",
		"-6 nexthop add id 82 encap ioam6 trace prealloc type 0x800000 ns 1 size 12 dev d0",
		"-6 route add 2001:db8:2::/64 nexthop via 2001:db8:1::1 dev d0 encap rpl segs 2001:db8:9::1 nexthop via 2001:db8:1::2 dev d0",
		"-6 route add 2001:db8:2::/64 nexthop via 2001:db8:1::1 encap ioam6 trace prealloc type 0x800000 ns 1 size 12 dev d0 nexthop via 2001:db8:1::2 dev d0",
		// The fourteen NX10b bpf writes, goip loading the object with
		// cilium/ebpf, gated on two route,nexthop section runs (2026-11-13):
		"-4 route add 198.51.100.0/24 encap bpf in obj /run/nlcap-ws/lwt_bpf.o sec lwt_in dev d0",
		"-4 route add 198.51.100.0/24 encap bpf out obj /run/nlcap-ws/lwt_bpf.o sec lwt_out dev d0",
		"-4 route add 198.51.100.0/24 encap bpf xmit obj /run/nlcap-ws/lwt_bpf.o sec lwt_xmit dev d0",
		"-4 route add 198.51.100.0/24 encap bpf in obj /run/nlcap-ws/lwt_bpf.o sec lwt_in out obj /run/nlcap-ws/lwt_bpf.o sec lwt_out xmit obj /run/nlcap-ws/lwt_bpf.o sec lwt_xmit headroom 16 dev d0",
		"-4 route add 198.51.100.0/24 encap bpf xmit obj /run/nlcap-ws/lwt_bpf.o sec lwt_xmit headroom 1 dev d0",
		"-4 route add 198.51.100.0/24 encap bpf xmit obj /run/nlcap-ws/lwt_bpf.o sec lwt_xmit headroom 256 dev d0",
		"-4 route add 198.51.100.0/24 encap bpf in obj /run/nlcap-ws/lwt_bpf.o sec lwt_xmit dev d0",
		"-4 route add 198.51.100.0/24 encap bpf in obj /run/nlcap-ws/lwt_bpf.o sec lwt_in in obj /run/nlcap-ws/lwt_bpf.o sec lwt_out dev d0",
		"-4 route add 198.51.100.0/24 encap bpf xmit obj /run/nlcap-ws/lwt_bpf.o sec lwt_xmit headroom 8 headroom 9 dev d0",
		"-4 route add 198.51.100.0/24 encap bpf xmit obj /run/nlcap-ws/lwt_bpf.o sec lwt_xmit headroom 257 dev d0",
		"-4 route add 198.51.100.0/24 encap bpf headroom 16 dev d0",
		"-6 nexthop add id 83 encap bpf in obj /run/nlcap-ws/lwt_bpf.o sec lwt_in dev d0",
		"-6 nexthop add id 84 encap bpf xmit obj /run/nlcap-ws/lwt_bpf.o sec lwt_xmit headroom 32 dev d0",
		"-6 route add 2001:db8:2::/64 nexthop via 2001:db8:1::1 dev d0 encap bpf in obj /run/nlcap-ws/lwt_bpf.o sec lwt_in nexthop via 2001:db8:1::2 dev d0",
		// The fifteen NX5a stats rows, gated on two stats section runs at
		// iproute2 7.3.0 (2026-11-10): GOIP_PARITY_PASS with stdout=0 on
		// both, txns 6/6 on the twelve dumps and 2/2 on the three dev d0
		// rows. Control nl=0, but for lo's IFLA_STATS_LINK_64 counters
		// moving between captures (nl=1 to 3 on the rows that print
		// group link), which the control suppresses.
		"stats",
		"stats show",
		"-s stats show",
		"-j stats show",
		"-j -s stats show",
		"-j -s stats show group link",
		"stats show group offload",
		"stats show group offload subgroup l3_stats",
		"stats show group offload subgroup cpu_hit subgroup l3_stats",
		"stats show group afstats",
		"stats show group link group afstats",
		"stats show group xstats_slave",
		"stats show dev d0",
		"stats show dev d0 group offload subgroup l3_stats",
		"-j stats show dev d0 group offload",
		// The eleven NX5b and NX5c link stats rows, gated on two link section
		// runs at iproute2 7.3.0: all 812 rows GOIP_PARITY_PASS twice with
		// identical verdicts, txns matching ip (1 to 3 per row) and control
		// nl=0 stdout=0 on every link afstats and xstats row.
		"-j link afstats",
		"link afstats dev v2",
		"link afstats dev nosuch",
		"link xstats type bond",
		"link xstats type bond_slave",
		"-j link xstats type bond_slave",
		"link xstats type bond 802.3ad",
		"link xstats type bond_slave dev la1",
		"-j link xstats type bridge",
		"link xstats type bridge_slave stp",
		"link xstats type bridge_slave dev nosuch",
		// The twenty-one link write rows, gated on the phase 7 runs: all
		// GOIP_PARITY_PASS twice with identical verdicts, txns matching ip
		// with goip's GOIP_WRITE_OUT file counted as its write, control nl=0
		// on the nine rows with no lookups and nl=2 to 4 on the rest.
		"link add d0 type dummy",
		"link add v0 type veth peer name v1",
		"link add bond0 type bond",
		"link add bond0 type bond mode 802.3ad lacp_rate fast miimon 100 xmit_hash_policy layer3+4",
		"link add bond0 type bond mode 802.3ad lacp_rate fast lacp_active on ad_select bandwidth ad_actor_sys_prio 100 ad_user_port_key 7 ad_actor_system 02:00:00:00:00:0a min_links 1",
		"link add bond0 type bond mode active-backup arp_interval 100 arp_ip_target 10.0.0.1,10.0.0.2 arp_validate all",
		"link add bond0 type bond mode 4",
		"link set la1 down master bond0",
		"link set la1 master bond0",
		"link set la1 nomaster",
		"link set la1 type bond_slave queue_id 1",
		"link set la1 type bond_slave actor_port_prio 200",
		"link set bond0 type bond lacp_rate slow",
		"link set bond0 type bond mode balance-rr",
		"link set bond0 type bond lacp_rate fast",
		"link add bond0 type bond arp_interval 100 miimon 100",
		"link replace bond0 type bond",
		"link set bond0 up",
		"link set bond0 down",
		"link set d0 name d1 mtu 9000 alias uplink",
		"link del bond0",
		// The two bond `-d link show` read rows, the first read rows with a
		// Setup, gated on two runs after the phase 7 runs: GOIP_PARITY_PASS
		// both times with stdout=0, txns matching ip (2/2 and 4/4) and
		// control nl=0, the setup leaving the veth peers down so nothing
		// moves between sides.
		"-d link show dev bond0",
		"-d link show dev la1",
		// Six stats point gets, gated on the two runs after those: the five
		// bond xstats rows on the same bond, and `stats show group link dev`,
		// which left the permanent set once goip resolved its name with a
		// get by name rather than a link dump. All GOIP_PARITY_PASS both
		// times, stdout=0, control nl=0, txns 2/2.
		"stats show group link dev",
		"stats show dev bond0 group xstats",
		"stats show dev la1 group xstats_slave",
		"stats show dev bond0 group xstats subgroup bond suite 802.3ad",
		"stats show dev la1 group xstats_slave subgroup bond suite 802.3ad",
		"-j stats show dev la1 group xstats_slave",
		// The 26 route write rows (route-write-path.md phase 5), gated on
		// the two runs after those: GOIP_PARITY_PASS both times, stdout=0,
		// identical on both. A dev row is txns 2/2 with control nl=2 (the
		// lookup reply's random MAC and cacheinfo of a fresh dummy), a
		// dev-less row 1/1 with control nl=0.
		"route replace 192.0.2.50/32 dev d0 congctl lock cubic rto_min 3ms initcwnd 32 initrwnd 32 quickack 1",
		"route replace 198.51.100.0/24 dev d0",
		"route add 198.51.100.0/24 dev d0",
		"route add 198.51.100.0/24 via 192.0.2.254 dev d0",
		"route add 198.51.100.0/24 via 192.0.2.254",
		"route replace default via 192.0.2.254",
		"route change 198.51.100.0/24 dev d0 metric 100",
		"route append 198.51.100.0/24 dev d0 metric 200",
		"route prepend 198.51.100.0/24 dev d0 metric 300",
		"route test 198.51.100.0/24 dev d0",
		"route del 198.51.100.0/24 dev d0",
		"route del 198.51.100.0/24",
		"route del 203.0.113.99/32",
		"route add 198.51.100.0/24 dev d0 table 100",
		"route add 198.51.100.0/24 dev d0 table 300",
		"route add blackhole 198.51.100.0/24",
		"route add unreachable 198.51.100.0/24",
		"route add local 192.0.2.77 dev d0",
		"route add 198.51.100.0/24 dev d0 src 192.0.2.1 proto static scope link metric 50",
		"route add 198.51.100.0/24 via 203.0.113.1 dev d0 onlink",
		"route add 198.51.100.0/24 via inet6 2001:db8::2 dev d0",
		"-6 route replace 2001:db8:1::/64 via 2001:db8::2 dev d0",
		"-6 route del 2001:db8:1::/64 dev d0",
		"route replace 198.51.100.0/24 dev d0 mtu lock 1400 advmss 1360 window 65535 rtt 3ms rttvar 10ms ssthresh 100 cwnd 10 reordering 5 hoplimit 64 initcwnd 10 initrwnd 20 features ecn tcp_usec_ts fastopen_no_cookie 1",
		"route replace 198.51.100.0/24 dev d0 rtt 24 rttvar 40 rto_min 200",
		"route replace 198.51.100.0/24 dev d0 initcwnd 10 initcwnd 20",
		// A1-T02's four addr-show state rows, each on its own device with a
		// Setup, gated on the two runs after those: GOIP_PARITY_PASS, txns 3/3,
		// control nl=0 stdout=0 and zero findings on both.
		"addr show dev metric0",
		"addr show dev peer4",
		"addr show dev peer6",
		"addr show dev autojoin0",
		// A2-T03's selector rows, each on its addr-show state with a Setup,
		// gated on the two runs after those: GOIP_PARITY_PASS on both, with the
		// same txns, control and zero findings each time. `addr show dynamic`
		// is not here: its lifetime counts down between the sides.
		"addr show to 192.0.2.0/24",
		"addr show scope link",
		"addr show scope all",
		"addr show up",
		"addr show down",
		"addr show permanent",
		"addr show -tentative",
		"addr show tentative",
		"addr show secondary",
		"addr show primary",
		`addr show label "d0:*"`,
		"addr show group default",
		"addr show master bond0",
		"-4 addr show master bond0",
		"addr show nomaster",
		"addr show vrf vrf0",
		"addr show vrf d1",
		"addr show type dummy",
		"addr show type bond_slave",
		"addr show proto 99",
		"addr show novf",
		"addr show d0",
		// A7-T02's address write rows, each on its corpus Setup, gated on the
		// two runs after A7-T01: GOIP_PARITY_PASS on both, with the same txns,
		// control and zero findings each time. The lifetime write is here: its
		// request carries the fixed 3600/1800, and only readback counts down.
		"addr add 192.0.2.10/24 dev d0",
		"addr add 10.0.0.1 peer 10.0.0.2/32 dev d0",
		"addr add 192.0.2.10/24 brd + dev d0",
		"addr add 192.0.2.10/24 brd - dev d0",
		"addr add 192.0.2.10/31 brd + dev d0",
		"addr add 192.0.2.10/24 brd + label d0:1 dev d0",
		"addr add 192.0.2.10/24 metric 50 dev d0",
		"addr add 192.0.2.10/24 pref 7 dev d0",
		"addr add 192.0.2.10/24 proto kernel_lo dev d0",
		"addr add 192.0.2.10/24 valid_lft 3600 preferred_lft 1800 dev d0",
		"addr add 192.0.2.2/24 dev d0",
		"addr add 127.0.0.2/8 dev d0",
		"addr add 224.0.0.251/32 autojoin dev d0",
		"-6 addr add 2001:db8::5/64 nodad dev d0",
		"-6 addr add 2001:db8::5/64 nodad noprefixroute dev d0",
		"addr add nodad 2001:db8::5/64 dev d0",
		"-6 addr add 2001:db8::5/48 mngtmpaddr dev d0",
		"-6 addr add 2001:db8::5/64 nodad optimistic dev d0",
		"addr add 192.0.2.1/24 dev d0",
		"addr change 192.0.2.10/24 dev d0",
		"addr replace 192.0.2.1/24 metric 9 dev d0",
		"addr del 192.0.2.1/24 dev d0",
		"addr del 192.0.2.1 dev d0",
		"addr del 192.0.2.99/24 dev d0",
		"addr add 192.0.2.2/24 scope link dev d0",
		"-6 addr add ff02::fb/128 dev d0",
		"addr add 192.0.2.10/24 label d0:0123456789abc dev d0",
		// A8-T03's address flush rows, gated on two runs with GOIP_PARITY_PASS
		// on both and the same txns, control, datagrams and zero findings each
		// time.
		"addr flush dev d0",
		"addr flush dev d0 primary",
		"addr flush dev d0 secondary",
		"addr flush dev d0 scope link",
		"-6 addr flush dev d0",
		"-s addr flush dev d0",
		"addr flush d0",
		// A9-T03's address restore rows, each reading its own slug's blob,
		// gated on two runs with GOIP_PARITY_PASS on both, all three sides
		// at their full datagram count and zero findings each time.
		"addr restore < restore_fresh.save",
		"addr restore < restore_existing.save",
		// A3-T03's output-mode rows: -br, -o and -br -j on mixed_links, and
		// -o -6 on v6_peer, gated on two runs with GOIP_PARITY_PASS on both and
		// the same txns, control and zero findings each time.
		"-br addr show",
		"-o addr show",
		"-br -j addr show",
		"-o -6 addr show",
		// G0-T01's twelve family, table and `-j` read rows, queued since the
		// JSON facet work, gated on two runs with GOIP_PARITY_PASS on both and
		// the same txns and zero findings each time; control moved only on
		// `-4 neigh show`, ifindex 3's counters, which D_control subtracts.
		"-0 addr show",
		"route show table main",
		"route show table local",
		"-4 route show",
		"-4 neigh show",
		"-6 neigh show",
		"-j addr show",
		"-j link show",
		"-j route show",
		"-j neigh show",
		"-j rule show",
		"-j -s link show",
		// G0-T02's six stats dump rows, once goip named each record with
		// ll_index_to_name's get by index in place of an up-front link dump:
		// txns ip=6 goip=6 and GOIP_PARITY_PASS with zero findings on two
		// runs. Until then they were the six stats rows of the permanent set.
		"stats show group link",
		"-s stats show group link",
		"-j stats show group link",
		"stats show group xstats",
		"-s stats show group xstats",
		"-j stats show group xstats",
		// G0-T03's four. The two `-s` forms held out since the `-s` sweep
		// gate on G0-T01's bar: every run since has passed them with zero
		// findings and txns 2/2, and `-4 neigh show`, the same link and
		// neighbor dumps, showed D_control absorbing a moved count. The two
		// netconf-dev rows gate once goip sent ll_name_to_index's get by
		// name and the segmenter closed an ACKed point get on its ACK:
		// txns 3/3, no finding and no hygiene orphan on two runs.
		"-s addr show",
		"-s neigh show",
		"netconf show dev",
		"-4 netconf show dev",
		// G1-T01's six `route get` rows, new with goip's route get: txns
		// 2/2 (3/3 from/iif, 1/1 unreachable) and GOIP_PARITY_PASS with zero
		// findings on their first two runs.
		"route get 192.0.2.5",
		"route get fibmatch 192.0.2.5",
		"route get 192.0.2.5 notify",
		"-6 route get 2001:db8::5",
		"route get 192.0.2.5 from 198.51.100.2 iif d1",
		"route get 203.0.113.1",
		// G1-T02's two `neigh get` rows: txns 2/2 and GOIP_PARITY_PASS with
		// zero findings on their first two runs.
		"neigh get 192.0.2.2 dev d0",
		"neigh get 192.0.2.9 dev d0",
		// G1-T03's two `nexthop get` and two `nexthop bucket` rows, likewise.
		"nexthop get id 1",
		"nexthop get id 9",
		"nexthop bucket show id 20",
		"nexthop bucket get id 20 index 0",
		// G1-T04's two `link xstats` rows and `link afstats`, likewise.
		"link xstats type bridge",
		"link xstats type bridge_slave",
		"link afstats",
		// G2-T01's `route save` row and its two `route showdump` rows.
		"route save table 100",
		"route showdump < route_save.save",
		"-d route showdump < route_save.save",
		// G2-T02's `route restore` row.
		"route restore < route_save.save",
		// G2-T03's four `route flush` rows.
		"route flush table 100",
		"-s route flush table 100",
		"route flush tab 100",
		"route flush t 100",
		// G3-T01's nine `neigh` write and flush rows.
		"neigh add 192.0.2.2 lladdr 02:00:00:00:00:02 dev d0 nud permanent",
		"neigh a 192.0.2.2 lladdr 02:00:00:00:00:02 dev d0 nud permanent",
		"neigh change 192.0.2.2 lladdr 02:00:00:00:00:03 dev d0 nud reachable",
		"neigh change 192.0.2.9 lladdr 02:00:00:00:00:09 dev d0",
		"neigh replace 192.0.2.3 lladdr 02:00:00:00:00:03 dev d0 nud stale",
		"neigh del 192.0.2.2 dev d0",
		"neigh flush dev d0",
		"-s neigh flush dev d0",
		"neigh f dev d0",
		// G3-T02's twenty `rule` write, flush, save and restore rows.
		"rule add pref 101 from 192.0.2.0/24 table 100",
		"rule add pref 102 to 198.51.100.0/24 table 100",
		"rule add pref 103 tos 0x10 table 100",
		"rule add pref 104 dscp 10 table 100",
		"rule add pref 105 fwmark 0x7/0xff table 100",
		"rule add pref 106 iif d9 table 100",
		"rule add pref 107 oif d9 table 100",
		"rule add pref 108 uidrange 1000-2000 table 100",
		"rule add pref 109 ipproto tcp sport 1000-2000 dport 80 table 100",
		"rule add pref 110 not from 203.0.113.0/24 goto 112",
		"rule add pref 111 table main suppress_prefixlength 0",
		"rule add pref 112 protocol static table 100",
		"rule add pref 113 l3mdev",
		"-6 rule add pref 114 flowlabel 0x12345 table 100",
		"rule add pref 100 from 192.0.2.0/24 table 100",
		"rule del pref 100",
		"rule del pref 4242",
		"rule flush",
		"rule save",
		"rule restore < rule_save.save",
		// G3-T03's eight `nexthop` write and flush rows.
		"nexthop add id 1 via 192.0.2.2 dev d0",
		"nexthop add id 10 group 1,3/2",
		"nexthop add id 20 group 1/2 type resilient buckets 1024",
		"nexthop add id 1 blackhole",
		"nexthop replace id 1 via 192.0.2.4 dev d0",
		"nexthop del id 1",
		"nexthop flush",
		"nexthop f",
		// G3-T04's three `addrlabel` write and flush rows.
		"addrlabel add prefix 2001:db8::/32 label 99",
		"addrlabel del prefix 2001:db8::/32 label 99",
		"addrlabel flush",
		// G3-T05's three `ntable change` rows and its `stats set` row.
		"ntable change name arp_cache dev d0 queue 64",
		"ntable change name nosuch_cache queue 64",
		"ntable change name arp_cache thresh1 64",
		"stats set dev d0 l3_stats on",
		// G3-T06's three `link property` rows.
		"link property add dev d0 altname d0alt",
		"link property del dev d0 altname d0alt",
		"link property add dev d0 altname lo",
		// G4-T01's six `mroute show` rows.
		"mroute show",
		"-6 mroute show",
		"mroute show iif v0",
		"mroute show table all",
		"-s mroute show",
		"-j mroute show",
		// G4-T02's four `mrule show` rows.
		"mrule show",
		"-6 mrule show",
		"-d mrule show",
		"-j mrule show",
		// G4-T03's five `token` rows.
		"token show",
		"token get dev v0",
		"-j token show",
		"token set ::1:2:3:4/64 dev d0",
		"token add ::1:2:3:4/64 dev d0",
		// G4-T04's five `netns` rows.
		"netns list-id",
		"-j netns list-id",
		"netns list-id nsid 2",
		"netns list-id nsid 1 target-nsid 2",
		"netns set c1set 7",
		// G6-T01's fourteen `tcp_metrics` rows, the first genl object's.
		"tcp_metrics show",
		"tcp_metrics list",
		"-6 tcp_metrics show",
		"tcp_metrics show address 192.0.2.1",
		"tcp_metrics show src 192.0.2.2 address 192.0.2.1",
		"tcp_metrics show address 2001:db8::1",
		"tcp_metrics show address 192.0.2.9",
		"tcp_metrics delete address 192.0.2.1",
		"tcp_metrics delete src 192.0.2.2 address 192.0.2.1",
		"tcp_metrics delete address 192.0.2.9",
		"tcp_metrics flush all",
		"tcp_metrics flush 192.0.2.0/24",
		"-6 tcp_metrics flush",
		"tcp_metrics flush address 192.0.2.0/24",
		// G6-T02's eleven `sr` rows.
		"sr hmac s",
		"sr hmac show",
		"sr hm show",
		"sr tunsrc show",
		"sr hmac set 1 sha256",
		"sr hmac set 2 sha1",
		"sr hmac set 1 sha1",
		"sr hmac se 1 sha256",
		"sr hmac set 9 sha256",
		"sr hmac set 3 sha256",
		"sr tunsrc set 2001:db8::1",
		// G6-T03's twenty `ioam` rows.
		"ioam namespace show",
		"ioam schema show",
		"-j ioam namespace show",
		"-j ioam schema show",
		"ioam namespace add 1",
		"ioam namespace add 2 data 42 wide 2a",
		"ioam namespace add 3 data 0xffffffff wide ffffffffffffffff",
		"ioam namespace add 0x1",
		"ioam namespace del 1",
		"ioam namespace del 9",
		"ioam schema add 1 abcd",
		"ioam schema add 2 abcde",
		"ioam schema add 1 wxyz",
		"ioam schema del 1",
		"ioam schema del 9",
		"ioam namespace set 1 schema 1",
		"ioam namespace set 1 schema none",
		"ioam namespace set 1 schema 9",
		"ioam schema del 0x1",
		"ioam namespace del 01",
		// G6-T04's twenty-eight `mptcp` rows.
		"mptcp endpoint s",
		"mptcp endpoint show",
		"mptcp endpoint show id 2",
		"mptcp endpoint show id 9",
		"mptcp limits show",
		"mptcp endpoint add 192.0.2.2 port 10100 subflow",
		"-j mptcp endpoint show",
		"-j mptcp endpoint show id 2",
		"-j mptcp limits show",
		"mptcp endpoint add 192.0.2.1 id 1 subflow",
		"mptcp endpoint add 2001:db8::1 dev d0 signal backup",
		"mptcp endpoint add 192.0.2.2 port 10100 signal",
		"mptcp endpoint add 192.0.2.2 subflow fullmesh",
		"mptcp endpoint add 192.0.2.1 subflow",
		"mptcp endpoint add 192.0.2.2 id 1 subflow",
		"mptcp endpoint change id 1 backup",
		"mptcp endpoint change 192.0.2.1 fullmesh",
		"mptcp endpoint change id 1 nobackup",
		"mptcp endpoint change id 9 backup",
		"mptcp endpoint delete id 1",
		"mptcp endpoint delete id 9",
		"mptcp endpoint delete id 0 192.0.2.1",
		"mptcp endpoint flush",
		"mptcp limits set subflows 4 add_addr_accepted 3",
		"mptcp limits set add_addr_accepted 2",
		"mptcp limits set",
		"mptcp limits set subflows 8 add_addr_accepted 8",
		"mptcp limits set subflows 9",
		// G6-T05's twenty-four `fou` rows.
		"fou s",
		"fou show",
		"fou show port 5555",
		"fou add port 0 gue",
		"fou add port 5555 gue local 192.0.2.1 dev nosuch",
		"-j fou show",
		"-j fou sho",
		"-j fou sh",
		"fou add port 5555 ipproto 4",
		"fou add port 5555 gue",
		"fou add port 5555 gue -6",
		"fou add port 5555 ipproto 4 local 192.0.2.1 peer 192.0.2.2 peer_port 5556",
		"fou add port 5555 gue -6 local 2001:db8::1 peer 2001:db8::2 peer_port 5556",
		"fou add port 5555 ipproto 4 local 192.0.2.1 dev d0",
		"fou add port 5555 ipproto 4 dev d0",
		"fou a port 5555 gue",
		"fou a port 5555 gue -6",
		"fou add ipproto 4",
		"fou add port 5555",
		"fou del port 5555",
		"fou d port 5555",
		"fou del port 5555 -6",
		"fou del port 5555 local 192.0.2.1 peer 192.0.2.2 peer_port 5556",
		"fou de port 5555",
		// G6-T06's eighteen `ila` rows.
		"ila s",
		"ila show",
		"ila show 2001:db8:1:2",
		"ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 bogus",
		"-j ila show",
		"-j ila sho",
		"-j ila sh",
		"ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4",
		"ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 dev d0",
		"ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 csum-mode adj-transport ident-type luid",
		"ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 csum-mode neutral-map-auto ident-type use-format",
		"ila a loc_match 2001:db8:1:2 loc 2001:db8:3:4",
		"ila a loc_match 2001:db8:1:2 loc 2001:db8:3:4 dev d0",
		"ila add loc_match 2001:db8:1:2",
		"ila del loc_match 2001:db8:1:2",
		"ila d loc_match 2001:db8:1:2",
		"ila del loc_match 2001:db8:1:2 dev d0",
		"ila de loc_match 2001:db8:1:2",
		// G6-T07's twenty-eight `l2tp` rows.
		"l2tp s tunnel",
		"l2tp show tunnel",
		"l2tp show tunnel tunnel_id 1",
		"l2tp s session",
		"l2tp show session",
		"l2tp show session tunnel_id 1 session_id 10",
		"l2tp show",
		"l2tp add tunnel tunnel_id 1 peer_tunnel_id 2 remote 192.0.2.2 udp_sport 5000 udp_dport 6000",
		"l2tp add session tunnel_id 1 session_id 10",
		"-j l2tp show tunnel",
		"-j l2tp sho tunnel",
		"-j l2tp show session",
		"-j l2tp sho session",
		"l2tp add tunnel tunnel_id 1 peer_tunnel_id 2 local 192.0.2.1 remote 192.0.2.2 udp_sport 5000 udp_dport 6000",
		"l2tp add tunnel tunnel_id 1 peer_tunnel_id 2 local 192.0.2.1 remote 192.0.2.2 udp_sport 5000 udp_dport 6000 udp_csum on",
		"l2tp add tunnel tunnel_id 1 peer_tunnel_id 2 local 2001:db8::1 remote 2001:db8::2 udp_sport 5000 udp_dport 6000 udp6_csum_rx off",
		"l2tp add tunnel tunnel_id 1 peer_tunnel_id 2 encap ip local 192.0.2.1 remote 192.0.2.2",
		"l2tp add tunnel tunnel_id 1 peer_tunnel_id 2 local 192.0.2.1 remote 192.0.2.2 udp_sport 5001 udp_dport 6001",
		"l2tp del tunnel tunnel_id 1",
		"l2tp del tunnel tunnel_id 9",
		"l2tp d tunnel tunnel_id 1",
		"l2tp add session tunnel_id 1 session_id 10 peer_session_id 20",
		"l2tp add session name l2tp9 tunnel_id 1 session_id 10 peer_session_id 20 cookie 0102030405060708 peer_cookie 0a0b0c0d seq both l2spec_type none",
		"l2tp a session tunnel_id 1 session_id 10 peer_session_id 20",
		"l2tp ad session tunnel_id 1 session_id 10 peer_session_id 20",
		"l2tp add session tid 1 session_id 10 peer_session_id 20",
		"l2tp del session tunnel_id 1 session_id 10",
		"l2tp del session tunnel_id 1 session_id 99",
		// G6-T08's thirty-nine `macsec` rows.
		"macsec show",
		"macsec s",
		"macsec show macsec1",
		"macsec show nodev0",
		"macsec add macsec0 tx sa 1 pn 1",
		"macsec add macsec0 tx sa 1 key 01000000000000000000000000000000 81818181818181818181818181818181",
		"macsec add macsec0 tx sa 4 pn 1 key 01000000000000000000000000000000 81818181818181818181818181818181",
		"macsec set macsec0 tx sa 0 key 01000000000000000000000000000000 81818181818181818181818181818181",
		"-j macsec show",
		"-j macsec sho",
		"-j macsec sh",
		"-j macsec show macsec0",
		"-s macsec show",
		"-s macsec sho",
		"-s -j macsec show",
		"macsec add macsec0 tx sa 0 pn 1 on key 01000000000000000000000000000000 81818181818181818181818181818181",
		"macsec add macsec0 tx sa 3 pn 100 off key 01000000000000000000000000000000 81818181818181818181818181818181",
		"macsec a macsec0 tx sa 0 pn 1 on key 01000000000000000000000000000000 81818181818181818181818181818181",
		"macsec add macsec0 tx sa 1 pn 1 key 01000000000000000000000000000000 8181818181818181818181818181818181818181818181818181818181818181",
		"macsec add d0 tx sa 0 pn 1 key 01000000000000000000000000000000 81818181818181818181818181818181",
		"macsec set macsec0 tx sa 0 pn 50 off",
		"macsec d macsec0 tx sa 0",
		"macsec del macsec0 tx sa 0",
		"macsec del macsec0 tx sa 2",
		"macsec add macsec0 rx sci 0a0b0c0d0e0f0001 on",
		"macsec add macsec0 rx port 1 address 02:00:00:00:00:01",
		"macsec a macsec0 rx sci 0a0b0c0d0e0f0001 on",
		"macsec set macsec0 rx sci 0a0b0c0d0e0f0001 off",
		"macsec del macsec0 rx sci 0a0b0c0d0e0f0001",
		"macsec d macsec0 rx sci 0a0b0c0d0e0f0001",
		"macsec add macsec0 rx sci 0a0b0c0d0e0f0001 sa 0 pn 1 on key 02000000000000000000000000000000 82828282828282828282828282828282",
		"macsec a macsec0 rx sci 0a0b0c0d0e0f0001 sa 0 pn 1 on key 02000000000000000000000000000000 82828282828282828282828282828282",
		"macsec set macsec0 rx sci 0a0b0c0d0e0f0001 sa 0 pn 60 off",
		"macsec d macsec0 rx sci 0a0b0c0d0e0f0001 sa 0",
		"macsec del macsec0 rx sci 0a0b0c0d0e0f0001 sa 0",
		"macsec add macsec0 tx sa 0 xpn 1 salt 0102030405060708090a0b0c ssci 1 on key 01000000000000000000000000000000 81818181818181818181818181818181",
		"macsec add macsec0 tx sa 0 pn 1 salt 0102030405060708090a0b0c ssci 1 key 01000000000000000000000000000000 81818181818181818181818181818181",
		"macsec offload macsec0 off",
		"macsec offload macsec0 mac",
		// G7-T01's nine `xfrm state` rows.
		"xfrm state list",
		"xfrm state show",
		"xfrm state list dst 192.0.2.2",
		"xfrm state list nokeys",
		"xfrm state get src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100",
		"xfrm state g src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100",
		"xfrm state count",
		"xfrm state c",
		"-s xfrm state count",
		// G7-T02's 17 `xfrm state` write rows.
		"xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 reqid 1 mode transport auth sha256 0x1111111111111111111111111111111111111111111111111111111111111111 enc aes 0x22222222222222222222222222222222",
		"xfrm state add src 2001:db8::1 dst 2001:db8::2 proto esp spi 0x101 reqid 2 mode tunnel auth-trunc sha256 0x1111111111111111111111111111111111111111111111111111111111111111 128 enc aes 0x22222222222222222222222222222222",
		"xfrm state add src 192.0.2.1 dst 192.0.2.3 proto esp spi 0x102 reqid 3 mode transport aead \"rfc4106(gcm(aes))\" 0x3333333333333333333333333333333333333333 128",
		"xfrm state add src 192.0.2.1 dst 192.0.2.4 proto esp spi 0x103 mode transport enc aes 0x22222222222222222222222222222222",
		"xfrm state a src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 reqid 1 mode transport auth sha256 0x1111111111111111111111111111111111111111111111111111111111111111 enc aes 0x22222222222222222222222222222222",
		"xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 mode transport enc nosuchalg 0x22222222222222222222222222222222",
		"xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 mode transport enc aes 0x222222222222222222222222222222",
		"xfrm state update src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 reqid 1 mode transport auth sha256 0x1111111111111111111111111111111111111111111111111111111111111111 enc aes 0x22222222222222222222222222222222 limit time-hard 3600",
		"xfrm state update src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x200 mode transport auth sha256 0x1111111111111111111111111111111111111111111111111111111111111111 enc aes 0x22222222222222222222222222222222",
		"xfrm state u src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 reqid 1 mode transport auth sha256 0x1111111111111111111111111111111111111111111111111111111111111111 enc aes 0x22222222222222222222222222222222",
		"xfrm state delete src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100",
		"xfrm state d src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100",
		"xfrm state deleteall",
		"xfrm state delall",
		"xfrm state flush",
		"xfrm state flush proto ah",
		"xfrm state allocspi src 192.0.2.1 dst 192.0.2.2 proto esp min 0x100 max 0x100",
		// G7-T03's ten `xfrm policy` rows.
		"xfrm policy list",
		"xfrm policy show",
		"xfrm policy list dir in",
		"xfrm policy get src 192.0.2.1/32 dst 192.0.2.2/32 dir out",
		"xfrm policy get index 1 dir out",
		"xfrm policy g src 192.0.2.1/32 dst 192.0.2.2/32 dir out",
		"xfrm policy count",
		"xfrm policy c",
		"-s -s xfrm policy count",
		"xfrm policy getd",
		// G7-T04's 13 `xfrm policy` write rows.
		"xfrm policy add src 192.0.2.1/32 dst 192.0.2.2/32 dir out tmpl src 192.0.2.1 dst 192.0.2.2 proto esp reqid 1 mode transport",
		"xfrm policy add src 2001:db8::1/128 dst 2001:db8::2/128 proto tcp dport 443 dir in priority 10 action block",
		"xfrm policy a src 192.0.2.1/32 dst 192.0.2.2/32 dir out tmpl src 192.0.2.1 dst 192.0.2.2 proto esp reqid 1 mode transport",
		"xfrm policy update src 192.0.2.1/32 dst 192.0.2.2/32 dir out priority 5 tmpl src 192.0.2.1 dst 192.0.2.2 proto esp reqid 1 mode transport",
		"xfrm policy update src 192.0.2.1/32 dst 192.0.2.2/32 dir out tmpl src 192.0.2.1 dst 192.0.2.2 proto esp reqid 1 mode transport",
		"xfrm policy delete src 192.0.2.1/32 dst 192.0.2.2/32 dir out",
		"xfrm policy d src 192.0.2.1/32 dst 192.0.2.2/32 dir out",
		"xfrm policy deleteall",
		"xfrm policy delall",
		"xfrm policy flush",
		"xfrm policy f",
		"xfrm policy set hthresh4 24 16 hthresh6 64 48",
		"xfrm policy setdefault in block fwd block out accept",
		// KG0-T02's `link set … inet` rows, gated on two runs: the full
		// table, then `--section link`, each row GOIP_PARITY_PASS both
		// times (goip-link-kinds-status.md, V135 and V136).
		"link set dev d0 inet forwarding on",
		"link set dev d0 inet rp_filter 2",
		"link set dev d0 inet rp_filter 3",
		"link set dev d0 inet tag 0x10",
		"link set dev d0 inet arp_ignore 010",
		"link set dev d0 inet medium_id -1",
		"link set dev d0 inet medium_id -2",
		"link set dev d0 inet forwarding on proxy_arp on rp_filter 1 arp_ignore 2",
		"link set dev d0 inet forwarding on proxy_arp on accept_redirects on secure_redirects on send_redirects on shared_media on rp_filter 1 accept_source_route on bootp_relay on log_martians on tag 7 arp_filter on medium_id 1 disable_xfrm on disable_policy on force_igmp_version 2 arp_announce 1 arp_ignore 1 promote_secondaries on arp_accept 1 arp_notify on accept_local on src_vmark on proxy_arp_pvlan on route_localnet on bc_forwarding on igmpv2_unsolicited_report_interval 1000 igmpv3_unsolicited_report_interval 1000 ignore_routes_with_linkdown on drop_unicast_in_l2_multicast on drop_gratuitous_arp on arp_evict_nocarrier on",
		"link set dev d0 inet forwarding on forwarding off",
		"link set dev d0 inet forwarding on mtu 1400",
		// KG1-T05's bridge rows, 92 writes and 4 `-d` reads, gated on two
		// `--section link` runs, each row GOIP_PARITY_PASS both times
		// (goip-link-kinds-status.md, V154 and V155). The British timer
		// keyword is split for misspell, as xtcpnl.BridgeKeywordAgeingTime is.
		"link add br0 type bridge",
		"link add br0 type bridge forward_delay 400",
		"link add br0 type bridge hello_time 100",
		"link add br0 type bridge max_age 1000",
		"link add br0 type bridge age" + "ing_time 15000",
		"link add br0 type bridge stp_state 1",
		"link add br0 type bridge priority 100",
		"link add br0 type bridge vlan_filtering 1",
		"link add br0 type bridge vlan_protocol 802.1ad",
		"link add br0 type bridge group_fwd_mask 8",
		"link add br0 type bridge group_address 01:80:c2:00:00:0e",
		"link add br0 type bridge no_linklocal_learn 1",
		"link add br0 type bridge mst_enabled 1",
		"link add br0 type bridge fdb_max_learned 100",
		"link add br0 type bridge vlan_default_pvid 10",
		"link add br0 type bridge vlan_stats_enabled 1",
		"link add br0 type bridge vlan_stats_per_port 1",
		"link add br0 type bridge mcast_router 2",
		"link add br0 type bridge mcast_snooping 0",
		"link add br0 type bridge vlan_filtering 1 mcast_vlan_snooping 1",
		"link add br0 type bridge mcast_query_use_ifaddr 1",
		"link add br0 type bridge mcast_querier 1",
		"link add br0 type bridge mcast_hash_elasticity 8",
		"link add br0 type bridge mcast_hash_max 1024",
		"link add br0 type bridge mcast_last_member_count 3",
		"link add br0 type bridge mcast_startup_query_count 3",
		"link add br0 type bridge mcast_last_member_interval 200",
		"link add br0 type bridge mcast_membership_interval 30000",
		"link add br0 type bridge mcast_querier_interval 30000",
		"link add br0 type bridge mcast_query_interval 15000",
		"link add br0 type bridge mcast_query_response_interval 500",
		"link add br0 type bridge mcast_startup_query_interval 1000",
		"link add br0 type bridge mcast_stats_enabled 1",
		"link add br0 type bridge mcast_igmp_version 3",
		"link add br0 type bridge mcast_mld_version 2",
		"link add br0 type bridge nf_call_iptables 1",
		"link add br0 type bridge nf_call_ip6tables 1",
		"link add br0 type bridge nf_call_arptables 1",
		"link add br0 type bridge mdb_offload_fail_notification 1",
		"link add br0 type bridge fdb_local_vlan_0 1",
		"link add br0 type bridge fdb_flush",
		"link add br0 type bridge stp_mode auto",
		"link add br0 type bridge stp_mode user",
		"link add br0 type bridge stp_mode kernel",
		"link add br0 type bridge mst_enabled 1 mdb_offload_fail_notification 1 fdb_local_vlan_0 1",
		"link add br0 type bridge stp_state 1 priority 100 vlan_filtering 1 mcast_snooping 0",
		"link set br0 type bridge age" + "ing_time 15000",
		"link set br0 type bridge vlan_filtering 1",
		"link set br0 type bridge stp_mode user",
		"link set dev br0 type bridge stp_mode user",
		"link add br0 type bridge forward_d 400",
		"link add br0 type bridge group_address 01:80:c2:00:00:01",
		"link add br0 type bridge group_fwd_mask 1",
		"link add br0 type bridge mcast_igmp_version 4",
		"link add br0 type bridge mcast_vlan_snooping 1",
		"link set dev p0 type bridge_slave state 4",
		"link set dev p0 type bridge_slave priority 7",
		"link set dev p0 type bridge_slave cost 10",
		"link set dev p0 type bridge_slave hairpin on",
		"link set dev p0 type bridge_slave guard on",
		"link set dev p0 type bridge_slave root_block on",
		"link set dev p0 type bridge_slave fastleave on",
		"link set dev p0 type bridge_slave learning off",
		"link set dev p0 type bridge_slave flood off",
		"link set dev p0 type bridge_slave mcast_flood off",
		"link set dev p0 type bridge_slave bcast_flood off",
		"link set dev p0 type bridge_slave mcast_to_unicast on",
		"link set dev p0 type bridge_slave proxy_arp on",
		"link set dev p0 type bridge_slave proxy_arp_wifi on",
		"link set dev p0 type bridge_slave mcast_router 2",
		"link set dev p0 type bridge_slave mcast_fast_leave on",
		"link set dev p0 type bridge_slave neigh_suppress on",
		"link set dev p0 type bridge_slave neigh_vlan_suppress on",
		"link set dev p0 type bridge_slave group_fwd_mask 8",
		"link set dev p0 type bridge_slave vlan_tunnel on",
		"link set dev p0 type bridge_slave isolated on",
		"link set dev p0 type bridge_slave locked on",
		"link set dev p0 type bridge_slave locked on mab on",
		"link set dev p0 type bridge_slave backup_nhid 5",
		"link set dev p0 type bridge_slave fdb_flush",
		"link set dev p0 type bridge_slave nobackup_port",
		"link set dev p0 type bridge_slave neigh_forward_grat on",
		"link set dev p0 type bridge_slave backup_port p1",
		"link set dev p0 type bridge_slave cost 10 priority 7 learning off",
		"link set dev p0 type bridge_slave co 10",
		"link set dev p0 type bridge_slave state 5",
		"link set dev p0 type bridge_slave priority 64",
		"link set dev p0 type bridge_slave cost 0",
		"link set dev p0 type bridge_slave group_fwd_mask 2",
		"link set dev p0 type bridge_slave mab on",
		"link set dev p0 type bridge_slave backup_port p0",
		"link set p0 type bridge_slave cost 10",
		"-d link show dev br0",
		"-d -j link show dev br0",
		"-d link show dev p0",
		"-d -j link show dev p0",
		// KG2-T05's VLAN family rows, 68 writes and 10 `-d` reads, gated on
		// two `--section link` runs, each row GOIP_PARITY_PASS both times
		// (goip-link-kinds-status.md, V169 and V170).
		"link add link d0 name v0 type vlan id 10",
		"link add link d0 name v0 type vlan id 10 protocol 802.1ad",
		"link add link d0 name v0 type vlan id 10 reorder_hdr off",
		"link add link d0 name v0 type vlan id 10 gvrp on",
		"link add link d0 name v0 type vlan id 10 mvrp on",
		"link add link d0 name v0 type vlan id 10 loose_binding on",
		"link add link d0 name v0 type vlan id 10 bridge_binding on",
		"link add link d0 name v0 type vlan id 10 ingress-qos-map 1:2 3:4",
		"link add link d0 name v0 type vlan id 10 egress-qos-map 2:1 4:3",
		"link add link d0 name v0 type vlan id 10 protocol 802.1ad gvrp on mvrp on",
		"link add link d0 name v0 type vlan id 4094",
		"link add link d0 name v0 type vlan i 10",
		"link set v0 type vlan loose_binding on",
		"link set v0 type vlan egress-qos-map 1:5",
		"link set v0 type vlan id 20",
		"link add link d0 name v0 type vlan",
		"link add name v0 type vlan id 10",
		"link add link d0 name v0 type vlan id 4095",
		"link add link d0 name v0 type vlan id 10 protocol ip",
		"link add link d0 name v1 type vlan id 10",
		"link add link lo name v0 type vlan id 10",
		"link add link d0 name m0 type macvlan",
		"link add link d0 name m0 type macvlan mode private",
		"link add link d0 name m0 type macvlan mode vepa",
		"link add link d0 name m0 type macvlan mode bridge",
		"link add link d0 name m0 type macvlan mode passthru",
		"link add link d0 name m0 type macvlan mode source",
		"link add link d0 name m0 type macvlan mode bridge flag nodst",
		"link add link d0 name m0 type macvlan mode bridge nodst",
		"link add link d0 name m0 type macvlan mode bridge flag null",
		"link add link d0 name m0 type macvlan mode passthru nopromisc",
		"link add link d0 name m0 type macvlan bcqueuelen 2000",
		"link add link d0 name m0 type macvlan bclim 10",
		"link add link d0 name m0 type macvlan bclim -1",
		"link add link d0 name m0 type macvlan mode source macaddr add 02:00:00:00:00:01",
		"link add link d0 name m0 type macvlan mode source macaddr set 02:00:00:00:00:01 02:00:00:00:00:02",
		"link add link d0 name m0 type macvlan mo bridge",
		"link set m0 type macvlan mode private",
		"link set m0 type macvlan macaddr del 02:00:00:00:00:01",
		"link set m0 type macvlan macaddr flush",
		"link set m0 type macvlan bcqueuelen 500",
		"link set m0 type macvlan mode passthru",
		"link add link d0 name m0 type macvlan mode bridge macaddr add 02:00:00:00:00:01",
		"link add link d0 name m0 type macvlan mode source macaddr add 01:00:5e:00:00:01",
		"link add link d0 name m1 type macvlan mode passthru",
		"link add link lo name m0 type macvlan",
		"link add link d0 name t0 type macvtap",
		"link add link d0 name t0 type macvtap mode bridge",
		"link add link d0 name t0 type macvtap mode passthru",
		"link add link d0 name t0 type macvtap bcqueuelen 2000",
		"link set t0 type macvtap mode private",
		"link add link d0 name i0 type ipvlan",
		"link add link d0 name i0 type ipvlan mode l2",
		"link add link d0 name i0 type ipvlan mode l3",
		"link add link d0 name i0 type ipvlan mode l3s",
		"link add link d0 name i0 type ipvlan private",
		"link add link d0 name i0 type ipvlan vepa",
		"link add link d0 name i0 type ipvlan bridge",
		"link add link d0 name i0 type ipvlan mode l2 vepa",
		"link add link d0 name i0 type ipvlan mo l2",
		"link set i0 type ipvlan mode l2",
		"link set i0 type ipvlan vepa",
		"link add name i0 type ipvlan",
		"link add link lo name i0 type ipvlan",
		"link add link d0 dev i0 type ipvlan",
		"link add link d0 name j0 type ipvtap",
		"link add link d0 name j0 type ipvtap mode l2",
		"link set j0 type ipvtap mode l2",
		"-d link show dev v0",
		"-d -j link show dev v0",
		"-d link show dev m0",
		"-d -j link show dev m0",
		"-d link show dev t0",
		"-d -j link show dev t0",
		"-d link show dev i0",
		"-d -j link show dev i0",
		"-d link show dev j0",
		"-d -j link show dev j0",
		// KG3-T05's UDP overlay rows, 127 writes and 11 `-d` reads, gated on
		// two `--section link` runs, each row GOIP_PARITY_PASS both times
		// (goip-link-kinds-status.md, V186 and V187). vxlan's British timer
		// keyword is split for misspell, as xtcpnl.VxlanKeywordAgeing is.
		"link add vx0 type vxlan id 42",
		"link add vx0 type vxlan id 42 dstport 4789",
		"link add vx0 type vxlan id 42 dstport 0",
		"link add vx0 type vxlan id 0 dstport 4789",
		"link add vx0 type vxlan id 16777215 dstport 4789",
		"link add vx0 type vxlan v 42 dstport 4789",
		"link add vx0 type vxlan id 42 dstport 4789 remote 10.0.0.1",
		"link add vx0 type vxlan id 42 dstport 4789 remote 2001:db8::1",
		"link add vx0 type vxlan id 42 dstport 4789 group 239.1.1.1 dev d0",
		"link add vx0 type vxlan id 42 dstport 4789 group ff05::1 dev d0",
		"link add vx0 type vxlan id 42 dstport 4789 local 10.0.0.1",
		"link add vx0 type vxlan id 42 dstport 4789 local fe80::1 dev d0",
		"link add vx0 type vxlan id 42 dstport 4789 ttl 64",
		"link add vx0 type vxlan id 42 dstport 4789 ttl auto",
		"link add vx0 type vxlan id 42 dstport 4789 ttl inherit",
		"link add vx0 type vxlan id 42 dstport 4789 tos 10",
		"link add vx0 type vxlan id 42 dstport 4789 tos inherit",
		"link add vx0 type vxlan id 42 dstport 4789 df set",
		"link add vx0 type vxlan id 42 dstport 4789 df unset",
		"link add vx0 type vxlan id 42 dstport 4789 df inherit",
		"link add vx0 type vxlan id 42 dstport 4789 remote 2001:db8::1 flowlabel 0x12345",
		"link add vx0 type vxlan id 42 dstport 4789 age" + "ing 600",
		"link add vx0 type vxlan id 42 dstport 4789 age" + "ing none",
		"link add vx0 type vxlan id 42 dstport 4789 maxaddress 100",
		"link add vx0 type vxlan id 42 dstport 4789 srcport 1000 2000",
		"link add vx0 type vxlan id 42 dstport 4789 proxy",
		"link add vx0 type vxlan id 42 dstport 4789 rsc",
		"link add vx0 type vxlan id 42 dstport 4789 l2miss",
		"link add vx0 type vxlan id 42 dstport 4789 l3miss",
		"link add vx0 type vxlan id 42 dstport 4789 noudpcsum",
		"link add vx0 type vxlan id 42 dstport 4789 udp6zerocsumtx",
		"link add vx0 type vxlan id 42 dstport 4789 udp6zerocsumrx",
		"link add vx0 type vxlan id 42 dstport 4789 remcsumtx",
		"link add vx0 type vxlan id 42 dstport 4789 remcsumrx",
		"link add vx0 type vxlan id 42 dstport 4789 nolearning",
		"link add vx0 type vxlan id 42 dstport 4789 nolocalbypass",
		"link add vx0 type vxlan id 42 dstport 4789 gbp",
		"link add vx0 type vxlan id 42 dstport 4789 mcroute",
		"link add vx0 type vxlan external",
		"link add vx0 type vxlan external vnifilter dstport 4789",
		"link add vx0 type vxlan external gpe",
		"link add vx0 type vxlan id 42 dstport 4789 reserved_bits 0",
		"link add vx0 type vxlan id 42 dstport 4789 no",
		"link set vx0 type vxlan ttl 32 tos inherit df set age" + "ing 600 nolearning remote 10.0.0.2",
		"link set vx0 type vxlan dev d0",
		"link set vx0 type vxlan id 42",
		"link add vx0 type vxlan",
		"link add vx1 type vxlan id 42 dstport 4789",
		"link add vx0 type vxlan id 42 local fe80::1",
		"link add vx0 type vxlan id 42 local fe80::1 remote 2001:db8::1",
		"link add vx0 type vxlan id 42 flowlabel 5",
		"link add vx0 type vxlan id 42 srcport 2000 1000",
		"link add vx0 type vxlan id 42 gpe",
		"link add vx0 type vxlan id 42 reserved_bits 0x0800000000000000",
		"link set vx0 type vxlan id 43",
		"link set vx0 type vxlan dstport 4789",
		"link set vx0 type vxlan proxy",
		"link set vx0 type vxlan remote 2001:db8::1",
		"link add gn0 type geneve id 1 remote 10.0.0.1",
		"link add gn0 type geneve id 1 remote 2001:db8::1",
		"link add gn0 type geneve external",
		"link add gn0 type geneve id 16777215 remote 10.0.0.1",
		"link add gn0 type geneve i 1 r 10.0.0.1",
		"link add gn0 type geneve id 1 remote 10.0.0.1 local 10.0.0.2",
		"link add gn0 type geneve id 1 remote 2001:db8::1 local 2001:db8::2",
		"link add gn0 type geneve external local 192.168.0.1",
		"link add gn0 type geneve external local 2001:db8::1",
		"link add gn0 type geneve id 1 remote 10.0.0.1 ttl 64",
		"link add gn0 type geneve id 1 remote 10.0.0.1 ttl inherit",
		"link add gn0 type geneve id 1 remote 10.0.0.1 tos 10",
		"link add gn0 type geneve id 1 remote 10.0.0.1 df set",
		"link add gn0 type geneve id 1 remote 10.0.0.1 dstport 4789",
		"link add gn0 type geneve id 1 remote 10.0.0.1 dstport 0",
		"link add gn0 type geneve id 1 remote 2001:db8::1 flowlabel 0xfffff",
		"link add gn0 type geneve id 1 remote 2001:db8::1 udp6zerocsumtx udp6zerocsumrx",
		"link add gn0 type geneve id 1 remote 10.0.0.1 udpcsum udp6zerocsumtx",
		"link add gn0 type geneve id 1 remote 10.0.0.1 innerprotoinherit",
		"link set gn0 type geneve id 1 ttl 5 tos 10 df set",
		"link set gn0 type geneve id 1 remote 10.0.0.9",
		"link set gn0 type geneve id 1 local 10.0.0.2",
		"link add gn0 type geneve",
		"link add gn0 type geneve id 1 remote fe80::1",
		"link add gn0 type geneve id 1 remote 2001:db8::1 local fe80::2",
		"link add gn0 type geneve id 1 remote 10.0.0.1 local 2001:db8::2",
		"link add gn0 type geneve id 1 remote 10.0.0.1 label 5",
		"link add gn0 type geneve external udpcsum",
		"link add gn1 type geneve id 1 remote 10.0.0.1",
		"link add dev gn1 type geneve id 1 remote 10.0.0.1",
		"link set gn0 type geneve id 2",
		"link set gn0 type geneve id 1 dstport 6081",
		"link set gn0 type geneve id 1 remote 2001:db8::1",
		"link set dev gn0 type geneve id 1 local 10.0.0.2",
		"link set gn0 type geneve id 0",
		"link add b0 type bareudp dstport 6635 ethertype mpls_uc",
		"link add b0 type bareudp dstport 6635 ethertype ipv4",
		"link add b0 type bareudp dstport 6635 ethertype 0x1234",
		"link add b0 type bareudp dstport 6635 ethertype ip srcportmin 1000",
		"link add b0 type bareudp dstport 6635 ethertype mpls_uc multiproto",
		"link add b0 type bareudp d 6635 e ip s 1 m",
		"link add b0 type bareudp",
		"link add b0 type bareudp dstport 6635 ethertype ipv6 multiproto",
		"link add b1 type bareudp dstport 6635 ethertype mpls_uc",
		"link set b0 type bareudp dstport 6635 ethertype ip",
		"link add a0 type amt mode gateway dev d0 local 10.0.0.1 discovery 10.0.0.2",
		"link add a0 type amt mode relay dev d0 local 10.0.0.1",
		"link add a0 type amt mode gateway dev d0 local 10.0.0.1 discovery 10.0.0.2 relay_port 3000 gateway_port 3001 max_tunnels 10",
		"link add a0 type amt mode relay dev d0 local 10.0.0.1 max_tunnels 0",
		"link add a0 type amt mode gateway mode relay dev d0 local 10.0.0.1",
		"link add a0 type amt",
		"link add a0 type amt mode relay local 10.0.0.1",
		"link add a0 type amt mode gateway dev d0 local 10.0.0.1",
		"link add a0 type amt mode relay dev lo local 10.0.0.1",
		"link add a0 type amt mode relay dev d0 local 127.0.0.1",
		"link add a0 type amt mode relay dev d0 local 10.0.0.1 relay_port 0",
		"link add a0 type amt mode gateway dev d0 local 10.0.0.1 discovery 224.0.0.1",
		"link set a0 type amt mode relay dev d0 local 10.0.0.1",
		"link add g0 type gtp role ggsn",
		"link add g0 type gtp role sgsn",
		"link add g0 type gtp role ggsn hsize 4096",
		"link add g0 type gtp role ggsn hsize 131071",
		"link add g0 type gtp role ggsn hsize 0",
		"link add g0 type gtp role ggsn restart_count 255",
		"link add g0 type gtp role ggsn foo",
		"link add g0 type gtp",
		"link add g1 type gtp role sgsn",
		"link set g0 type gtp role ggsn",
		"link set g0 type gtp",
		"-d link show dev vx0",
		"-d -j link show dev vx0",
		"-d link show dev gn0",
		"-d -j link show dev gn0",
		"-d link show dev b0",
		"-d -j link show dev b0",
		"-d link show dev a0",
		"-d -j link show dev a0",
		"-d link show dev g0",
		"-d -j link show dev g0",
		"-d -d link show dev vx0",
		// KG4-T09's IP tunnel rows, 248 writes and 24 `-d` reads, gated on
		// two `--section link` runs, each row GOIP_PARITY_PASS both times
		// (goip-link-kinds-status.md, V216 and V217).
		"link add gr0 type gre remote 10.0.0.1",
		"link add gr0 type gre",
		"link add gr0 type gre remote any local 10.0.0.2",
		"link add gr0 type gre remote 10.0.0.1 dev d0",
		"link add gr0 type gre remote 10.0.0.1 key 42",
		"link add gr0 type gre remote 10.0.0.1 ikey 1.2.3.4 okey 5",
		"link add gr0 type gre remote 10.0.0.1 seq csum noocsum",
		"link add gr0 type gre remote 10.0.0.1 hoplimit 255",
		"link add gr0 type gre remote 10.0.0.1 tclass ff",
		"link add gr0 type gre remote 10.0.0.1 tos inherit",
		"link add gr0 type gre remote 10.0.0.1 nopmtudisc ignore-df",
		"link add gr0 type gre remote 10.0.0.1 fwmark 0x10",
		"link add gr0 type gre remote 10.0.0.1 encap none",
		"link add gr0 type gre remote 10.0.0.1 encap fou encap-sport auto encap-dport 5555 encap-csum noencap-csum encap-udp6-csum encap-remcsum",
		"link add gr0 type gre external",
		"link add gr0 type gre external encap fou",
		"link add gr0 type gre remote 239.1.1.1 local 10.0.0.1",
		"link add gr0 type gre r 10.0.0.1 l 10.0.0.2 t 64 k 5 s c",
		"link add gr0 type gre remote 10.0.0.1 key 5 no",
		"link add gr1 type gre remote 10.0.0.1 key 5",
		"link set gr0 type gre ttl 32 tos 10 key 5 seq csum fwmark 7 local 10.0.0.2 remote 10.0.0.2",
		"link set gr0 type gre dev d0",
		"link set gr0 type gre",
		"link set gr0 type gre ttl 64",
		"link add gr0 type gre remote 10.0.0.1 ignore-df",
		"link add gr1 type gre remote 10.0.0.1",
		"link add gr1 type gre external",
		"link set gr0 type gre remote any",
		"link set gr1 type gre remote 10.0.0.1",
		"link set gr0 type gre external",
		"link set gr0 type gre pmtudisc noignore-df",
		"link add gt0 type gretap remote 10.0.0.1",
		"link add gt0 type gretap",
		"link add gt0 type gretap external",
		"link add gt0 type gretap remote 239.1.1.1 local 10.0.0.1",
		"link add gt0 address 02:00:00:00:00:01 type gretap remote 10.0.0.1",
		"link set gt0 type gretap remote any",
		"link add gt0 address 01:00:5e:00:00:01 type gretap remote 10.0.0.1",
		"link add gt1 type gretap external",
		"link set gt0 type gretap external",
		"link set gr0 type gretap ttl 5",
		"link add es0 type erspan remote 10.0.0.1 seq key 10",
		"link add es0 type erspan",
		"link add es0 type erspan remote 10.0.0.1 seq key 10 erspan 123",
		"link add es0 type erspan remote 10.0.0.1 seq key 10 erspan 1048575",
		"link add es0 type erspan remote 10.0.0.1 iseq okey 10",
		"link add es0 type erspan remote 10.0.0.1 seq key 1023",
		"link add es0 type erspan remote 10.0.0.1 erspan_ver 0 csum",
		"link add es0 type erspan remote 10.0.0.1 seq key 10 erspan_ver 2 erspan_dir egress erspan_hwid 7",
		"link add es0 type erspan remote 10.0.0.1 seq key 10 erspan_ver 2 erspan_hwid 0x3f",
		"link add es0 type erspan remote 10.0.0.1 seq key 10 erspan_ver 2 erspan_dir e",
		"link add es0 type erspan remote 10.0.0.1 seq key 10 erspan_dir egress erspan_hwid 7",
		"link add es0 type erspan external",
		"link set es0 type erspan erspan 200",
		"link set es0 type erspan erspan_ver 0 noseq",
		"link add es0 type erspan remote 10.0.0.1",
		"link add es0 type erspan remote 10.0.0.1 seq key 10 csum",
		"link add es0 type erspan remote 10.0.0.1 seq key 1024",
		"link add es0 type erspan remote 10.0.0.1 seq key 10 erspan_ver 2 erspan_hwid 0x40",
		"link set es0 type erspan noseq",
		"link add g6 type ip6gre remote 2001:db8::1",
		"link add g6 type ip6gre",
		"link add g6 type ip6gre remote 2001:db8::1 dev d0",
		"link add g6 type ip6gre remote 2001:db8::1 ttl inherit",
		"link add g6 type ip6gre remote 2001:db8::1 encaplimit none",
		"link add g6 type ip6gre remote 2001:db8::1 hoplimit 255 tclass ff flowlabel 0xfffff",
		"link add g6 type ip6gre remote 2001:db8::1 tclass inherit flowlabel inherit fwmark inherit dscp inherit allow-localremote",
		"link add g6 type ip6gre remote 2001:db8::1 fwmark 0x10",
		"link add g6 type ip6gre remote 2001:db8::1 key 42 seq csum",
		"link add g6 type ip6gre remote 2001:db8::1 ikey 1.2.3.4 okey 5 iseq ocsum",
		"link add g6 type ip6gre remote 2001:db8::1 key 42 seq csum nokey noseq nocsum",
		"link add g6 type ip6gre r 2001:db8::1 l 2001:db8::2 h 10 tc 20 k 5",
		"link add g6 type ip6gre remote 2001:db8::1 hoplimit 10 hoplimit 20",
		"link add g6 type ip6gre remote 2001:db8::1 encap none encap-sport 5555 encap-dport 6666 encap-csum encap-remcsum noencap-udp6-csum",
		"link add g6 type ip6gre external",
		"link add g6 type ip6gre remote 2001:db8::1 erspan_ver 0",
		"link add g7 type ip6gre remote 2001:db8::1 key 1",
		"link set g6 type ip6gre hoplimit 10 tclass 20 flowlabel 0x1 encaplimit 2 key 5 local 2001:db8::2",
		"link set g6 type ip6gre",
		"link set g6 type ip6gre external",
		"link set g6 type ip6gre hoplimit 10",
		"link add g7 type ip6gre remote 2001:db8::1",
		"link add g7 type ip6gre external",
		"link set g7 type ip6gre remote 2001:db8::1",
		"link add g6 type ip6gre remote 2001:db8::1 encap fou encap-dport 5555",
		"link add g6 type ip6gre remote 2001:db8::1 encap gue encap-dport 5555",
		"link add gt6 type ip6gretap remote 2001:db8::1",
		"link add gt6 type ip6gretap",
		"link add gt6 type ip6gretap remote ::",
		"link add dev gt6 type ip6gretap remote 2001:db8::1",
		"link set gt6 type ip6gretap hoplimit 10 key 5",
		"link set gt7 type ip6gretap remote 2001:db8::1",
		"link add gt7 type ip6gretap remote 2001:db8::1",
		"link add gt6 type ip6gretap external",
		"link set gt6 type ip6gre hoplimit 5",
		"link add es6 type ip6erspan remote 2001:db8::1 key 10 seq",
		"link add es6 type ip6erspan",
		"link add es6 type ip6erspan external",
		"link add es6 type ip6erspan remote 2001:db8::1 key 10 seq erspan 1048575",
		"link add es6 type ip6erspan remote 2001:db8::1 key 10 seq erspan_ver 2 erspan_dir e erspan_hwid 63",
		"link add es6 type ip6erspan remote 2001:db8::1 key 10 seq erspan_hwid 64",
		"link add es6 type ip6erspan remote 2001:db8::1 key 1023 seq",
		"link add es6 type ip6erspan remote 2001:db8::1 ikey 10 oseq",
		"link set es6 type ip6erspan erspan_ver 2 erspan_dir egress erspan_hwid 63",
		"link add es6 type ip6erspan remote 2001:db8::1 key 10",
		"link add es6 type ip6erspan remote 2001:db8::1 key 10 seq csum",
		"link add es6 type ip6erspan remote 2001:db8::1 key 1024 seq",
		"link add es6 type ip6erspan remote 2001:db8::1 key 10 seq erspan_ver 0",
		"link add es6 type ip6erspan remote 2001:db8::1 key 10 seq erspan_ver 2 erspan_hwid 64",
		"link set es6 type ip6erspan noseq",
		"link add ip0 type ipip remote 10.0.0.1",
		"link add ip0 type ipip",
		"link add ip0 type ipip remote 10.0.0.1 mode ipip",
		"link add ip0 type ipip remote 10.0.0.1 mode mplsip",
		"link add ip0 type ipip remote 10.0.0.1 mode any",
		"link add ip0 type ipip remote 10.0.0.1 mode ip4ip4",
		"link add ip0 type ipip remote 10.0.0.1 local 10.0.0.2",
		"link add ip0 type ipip remote 10.0.0.1 dev d0",
		"link add ip0 type ipip remote 10.0.0.1 ttl 255",
		"link add ip0 type ipip remote 10.0.0.1 ttl inherit",
		"link add ip0 type ipip remote 10.0.0.1 tos 10",
		"link add ip0 type ipip remote 10.0.0.1 tos inherit",
		"link add ip0 type ipip remote 10.0.0.1 nopmtudisc",
		"link add ip0 type ipip remote 10.0.0.1 fwmark 0xffffffff",
		"link add ip0 type ipip external",
		"link add ip0 type ipip remote 10.0.0.1 encap fou encap-sport auto encap-dport 5555",
		"link add ip0 type ipip remote 10.0.0.1 encap gue encap-sport 1000 encap-dport 6000 encap-csum encap-udp6-csum encap-remcsum",
		"link add ip0 type ipip remote 10.0.0.1 encap fou encap-csum noencap noencap-csum",
		"link add ip0 type ipip remote 10.0.0.1 6rd-prefix 2001:db8::/32",
		"link add ip0 type ipip remote 239.1.1.1",
		"link set ip0 type ipip hlim 64 dsf 10 fwmark 5 local 10.0.0.2",
		"link set ip0 type ipip d d0",
		"link set ip0 type ipip mode mplsip",
		"link set ip0 type ipip encap fou encap-dport 5555",
		"link set ip0 type ipip nopmtudisc",
		"link set ip0 type ipip",
		"link add ip1 type ipip remote 10.0.0.1",
		"link add ip1 type ipip external",
		"link set ip0 type ipip remote any",
		"link set ip0 type ipip remote 10.0.0.1",
		"link set ip0 type ipip remote 239.1.1.1",
		"link set ip0 type ipip remote 10.0.0.2",
		"link set ip0 type ipip ttl 64",
		"link set ip0 type ipip external",
		"link add st0 type sit remote 10.0.0.1",
		"link add st0 type sit",
		"link add st0 type sit remote 10.0.0.1 mode ip6ip",
		"link add st0 type sit remote 10.0.0.1 mode ipip",
		"link add st0 type sit remote 10.0.0.1 mode mplsip",
		"link add st0 type sit remote 10.0.0.1 mode any",
		"link add st0 type sit remote 10.0.0.1 mode ipv6/ipv4",
		"link add st0 type sit remote 10.0.0.1 local 10.0.0.2 dev d0",
		"link add st0 type sit remote 10.0.0.1 ttl 64 tos inherit",
		"link add st0 type sit remote 10.0.0.1 nopmtudisc",
		"link add st0 type sit isatap",
		"link add st0 type sit remote 10.0.0.1 fwmark 7",
		"link add st0 type sit remote 10.0.0.1 6rd-prefix 2001:db8::/32 6rd-relay_prefix 10.0.0.0/8",
		"link add st0 type sit remote 10.0.0.1 6rd-prefix 2001:db8::/48 6rd-relay_prefix 10.0.0.0/8",
		"link add st0 type sit external",
		"link add st0 type sit remote 10.0.0.1 encap fou encap-sport 1000 encap-dport 5555",
		"link set st0 type sit ttl 64 tos 10 local 10.0.0.2",
		"link set st0 type sit mode ipip",
		"link set st0 type sit isatap",
		"link set st0 type sit",
		"link add st1 type sit remote 10.0.0.1",
		"link add st1 type sit",
		"link set st0 type sit remote any",
		"link set st0 type sit remote 10.0.0.1",
		"link set st0 type sit remote 10.0.0.2",
		"link set st0 type sit external",
		"link add t6 type ip6tnl remote 2001:db8::1",
		"link add t6 type ip6tnl",
		"link add t6 type ip6tnl remote 2001:db8::1 mode ip6ip6",
		"link add t6 type ip6tnl remote 2001:db8::1 mode ipip6",
		"link add t6 type ip6tnl remote 2001:db8::1 mode any",
		"link add t6 type ip6tnl remote 2001:db8::1 mode ip4ip6",
		"link add t6 type ip6tnl remote 2001:db8::1 local 2001:db8::2",
		"link add t6 type ip6tnl remote 2001:db8::1 dev d0",
		"link add t6 type ip6tnl remote 2001:db8::1 hoplimit 255",
		"link add t6 type ip6tnl remote 2001:db8::1 hoplimit inherit",
		"link add t6 type ip6tnl remote 2001:db8::1 hoplimit 10 ttl 20",
		"link add t6 type ip6tnl remote 2001:db8::1 encaplimit 0",
		"link add t6 type ip6tnl remote 2001:db8::1 encaplimit none",
		"link add t6 type ip6tnl remote 2001:db8::1 tclass ff",
		"link add t6 type ip6tnl remote 2001:db8::1 tclass inherit",
		"link add t6 type ip6tnl remote 2001:db8::1 dsf 10",
		"link add t6 type ip6tnl remote 2001:db8::1 flowlabel 0xfffff",
		"link add t6 type ip6tnl remote 2001:db8::1 fl inherit",
		"link add t6 type ip6tnl remote 2001:db8::1 dscp inherit",
		"link add t6 type ip6tnl remote 2001:db8::1 fwmark 0xffffffff",
		"link add t6 type ip6tnl remote 2001:db8::1 fwmark inherit",
		"link add t6 type ip6tnl remote 2001:db8::1 allow-localremote",
		"link add t6 type ip6tnl external",
		"link add t6 type ip6tnl remote 2001:db8::1 noencap encap-sport 1000 encap-dport 5555 encap-csum noencap-udp6-csum encap-remcsum",
		"link set t6 type ip6tnl hlim 32 encaplimit none tclass inherit flowlabel 0x12345 dscp inherit",
		"link set t6 type ip6tnl mode ipip6",
		"link set t6 type ip6tnl remote 2001:db8::2",
		"link set t6 type ip6tnl tclass 0x20",
		"link set t6 type ip6tnl",
		"link add t6 type ip6tnl remote 2001:db8::1 encap fou encap-dport 5555",
		"link add t7 type ip6tnl remote 2001:db8::1",
		"link add t7 type ip6tnl",
		"link add t7 type ip6tnl external",
		"link set dev t6 type ip6tnl remote 2001:db8::2",
		"link set t6 type ip6tnl hoplimit 5",
		"link set t6 type ip6tnl external",
		"link add vt0 type vti remote 10.0.0.1 local 10.0.0.2",
		"link add vt0 type vti",
		"link add vt0 type vti remote 10.0.0.1 ikey 1.2.3.4 okey 0x10",
		"link add vt0 type vti remote 10.0.0.1 key 4294967295",
		"link add vt0 type vti remote 10.0.0.1 key 5 ikey 6",
		"link add vt0 type vti remote 10.0.0.1 dev d0",
		"link add vt0 type vti remote 10.0.0.1 fwmark 0x10",
		"link add vt0 type vti r 10.0.0.1 l 10.0.0.2 i 1 o 2 d d0",
		"link add vt1 type vti remote 10.0.0.1 dev d0",
		"link set vt0 type vti fwmark 5",
		"link set vt0 type vti",
		"link add vt1 type vti remote 10.0.0.1 key 7",
		"link add vt1 type vti",
		"link set vt0 type vti remote 10.0.0.1",
		"link set vt0 type vti remote any",
		"link set vt1 type vti remote 10.0.0.1",
		"link add v6 type vti6 remote 2001:db8::1 local 2001:db8::2",
		"link add v6 type vti6",
		"link add v6 type vti6 remote 2001:db8::1 key 5 dev d0 fwmark 0x10",
		"link set v6 type vti6 fwmark 5",
		"link set v6 type vti6",
		"link set v6 type vti6 remote 2001:db8::1",
		"link set v6 type vti6 remote any",
		"link add v7 type vti6 remote 2001:db8::1 dev d0",
		"link set v7 type vti6 remote 2001:db8::1",
		"link add xf0 type xfrm if_id 1",
		"link add xf0 type xfrm dev d0 if_id 1",
		"link add xf0 type xfrm if_id 0xffffffff",
		"link add xf0 type xfrm external",
		"link add xf0 type xfrm d d0 i 5",
		"link add xf0 type xfrm if_id 1 if_id 2",
		"link set xf0 type xfrm if_id 2",
		"link set xf0 type xfrm dev d0 if_id 2",
		"link set xf0 type xfrm",
		"link add xf0 type xfrm",
		"link add xf1 type xfrm dev d0 if_id 1",
		"link add xf1 type xfrm external",
		"link set dev xf0 type xfrm if_id 2",
		"link set xf0 type xfrm dev d0 if_id 1",
		"link set xf1 type xfrm if_id 1",
		"link set xf0 type xfrm external",
		"link set xf0 type xfrm if_id 5",
		"-d link show dev gr0",
		"-d -j link show dev gr0",
		"-d link show dev gt0",
		"-d -j link show dev gt0",
		"-d link show dev es0",
		"-d -j link show dev es0",
		"-d link show dev g6",
		"-d -j link show dev g6",
		"-d link show dev gt6",
		"-d -j link show dev gt6",
		"-d link show dev es6",
		"-d -j link show dev es6",
		"-d link show dev ip0",
		"-d -j link show dev ip0",
		"-d link show dev st0",
		"-d -j link show dev st0",
		"-d link show dev t6",
		"-d -j link show dev t6",
		"-d link show dev vt0",
		"-d -j link show dev vt0",
		"-d link show dev v6",
		"-d -j link show dev v6",
		"-d link show dev xf0",
		"-d -j link show dev xf0",
		// KG5-T07's remaining kinds, 122 writes and 22 `-d` reads, gated on
		// two `--section link` runs, each row GOIP_PARITY_PASS both times
		// (goip-link-kinds-status.md, V241 and V242).
		"link add hs0 type hsr slave1 d0 slave2 d1",
		"link add hs0 type hsr slave1 d0 slave2 d1 supervision 42",
		"link add hs0 type hsr slave1 d0 slave2 d1 supervision 255",
		"link add hs0 type hsr slave1 d0 slave2 d1 supervision 0xff",
		"link add hs0 type hsr slave1 d0 slave2 d1 supervision 1 supervision 2",
		"link add hs0 type hsr slave1 d0 slave2 d1 version 1",
		"link add hs0 type hsr slave1 d0 slave2 d1 proto 1",
		"link add hs0 type hsr slave1 d0 slave2 d1 interlink d2",
		"link add hs0 type hsr sl d0 slave2 d1 s 7 v 1 p 0",
		"link add hs0 type hsr",
		"link add hs0 type hsr slave1 d0",
		"link add hs0 type hsr slave2 d1",
		"link add hs0 type hsr slave1 d0 slave2 d0",
		"link add hs0 type hsr slave1 d0 slave2 d1 version 2",
		"link add hs0 type hsr slave1 d0 slave2 d1 proto 2",
		"link add hs0 type hsr slave1 d0 slave2 d1 proto 1 version 0",
		"link add hs0 type hsr slave1 d0 slave2 d1 interlink d0",
		"link add hs0 type hsr slave1 lo slave2 d1",
		"link set hs0 type hsr supervision 5",
		"link set hs0 type hsr",
		"link add nt0 type netkit",
		"link add nt0 type netkit peer",
		"link add nt0 type netkit mode l2",
		"link add nt0 type netkit mode l3",
		"link add nt0 type netkit blackhole",
		"link add nt0 type netkit forward blackhole",
		"link add nt0 type netkit scrub none",
		"link add nt0 type netkit peer blackhole",
		"link add nt0 type netkit peer scrub none",
		"link add nt0 type netkit peer name nt1",
		"link add nt0 type netkit peer nt1",
		"link add nt0 type netkit peer black",
		"link add nt0 type netkit peer mode l2",
		"link add nt0 type netkit peer up",
		"link add nt0 address 02:00:00:00:00:01 type netkit mode l2",
		"link add nt0 type netkit peer name nt0",
		"link add nt0 address 02:00:00:00:00:01 type netkit",
		"link add nt0 type netkit peer address 02:00:00:00:00:01",
		"link add nt0 address 01:00:00:00:00:01 type netkit mode l2",
		"link set nt0 type netkit blackhole",
		"link set nt0 type netkit peer blackhole",
		"link set nt0 type netkit",
		"link set nt0 type netkit peer",
		"link set nt0 type netkit mode l3",
		"link set nt0 type netkit scrub none",
		"link set nt0 type netkit peer name nt1",
		"link set nt1 type netkit blackhole",
		"link add vr0 type vrf table 10",
		"link add vr0 type vrf table 4294967295",
		"link add vr0 type vrf table 0x10",
		"link add vr0 type vrf table main",
		"link add vr0 type vrf table 10 table 20",
		"link add vr0 type vrf t 10",
		"link add dev vr0 type vrf table 10",
		"link add vr0 type vrf",
		"link add vr0 type vrf table 0",
		"link add vr0 address 01:00:00:00:00:01 type vrf table 10",
		"link set vr0 type vrf table 20",
		"link set vr0 type vrf",
		"link set d0 master vr0",
		"link set d0 vrf vr0",
		"link set d0 type vrf_slave",
		"link set dev d0 nomaster",
		"link set lo master vr0",
		"link set vr1 master vr0",
		"link add vs0 type vrf_slave",
		"link add vc0 type vxcan",
		"link add vc0 type vxcan peer",
		"link add vc0 type vxcan peer name vc1",
		"link add vc0 type vxcan peer vc1",
		"link add vc0 up type vxcan",
		"link add vc0 type vxcan peer name vc0",
		"link add vc0 type vxcan peer up",
		"link set vc0 type vxcan peer name vc1",
		"link set vc0 type vxcan",
		"link add bat0 type batadv",
		"link add bat0 type batadv ra BATMAN_V",
		"link add bat0 type batadv ra BATMAN_IV",
		"link add bat0 type batadv r BATMAN_V",
		"link add bat0 type batadv ra BATMAN_IV ra BATMAN_V",
		"link add dev bat0 type batadv",
		"link add bat0 type batadv ra BOGUS",
		"link add bat0 type batadv ra batman_v",
		"link add bat0 mtu 67 type batadv",
		"link set bat0 type batadv ra BATMAN_V",
		"link set bat0 type batadv ra BOGUS",
		"link set bat0 type batadv",
		"link add ib0 type ifb",
		"link add ib0 numtxqueues 4 type ifb",
		"link set ib0 type ifb",
		"link set ib0 type vcan",
		"link add ib0 address 01:00:5e:00:00:01 type ifb",
		"link add nm0 type nlmon",
		"link add nm0 mtu 16 type nlmon",
		"link add nm0 address 00:11:22:33:44:55 type nlmon",
		"link add nm0 mtu 15 type nlmon",
		"link set nm0 type nlmon",
		"link add vn0 type vcan",
		"link add vn0 mtu 16 type vcan",
		"link add vn0 mtu 100 type vcan",
		"link set vn0 mtu 72",
		"link set vn0 mtu 76",
		"link set vn0 mtu 2060",
		"link set vn0 up mtu 72",
		"link set vn0 type vcan",
		"link set vn0 mtu 75",
		"link set vn0 mtu 2061",
		"link set dev vn0 mtu 72",
		"link add tm0 type team",
		"link set tm0 type team",
		"link set d0 master tm0",
		"link add d0 master tm0 type dummy",
		"link set dev d0 master tm0",
		"link set d0 nomaster",
		"link add tm0 address 01:00:5e:00:00:01 type team",
		"link set d0 up master tm0",
		"link add d0 up master tm0 type dummy",
		"link set lo master tm0",
		"link set tm0 master tm0",
		"link add ts0 type team_slave",
		"link set d0 type team_slave",
		"link set dev d0 type team_slave",
		"-d link show dev hs0",
		"-d -j link show dev hs0",
		"-d link show dev nt0",
		"-d -j link show dev nt0",
		"-d link show dev vr0",
		"-d -j link show dev vr0",
		"-d link show dev d0",
		"-d -j link show dev d0",
		"-d link show dev vc0",
		"-d -j link show dev vc0",
		"-d link show dev bat0",
		"-d -j link show dev bat0",
		"-d link show dev ib0",
		"-d -j link show dev ib0",
		"-d link show dev nm0",
		"-d -j link show dev nm0",
		"-d link show dev vn0",
		"-d -j link show dev vn0",
		"-d link show dev tm0",
		"-d -j link show dev tm0",
		"-d link show d0",
		"-d -j link show d0",
		// GW5's 35 keyword rows, 6 nexthop and rule, 18 link and 11 route,
		// gated on a `--section route,link,nexthop,rule` run and the full run
		// after it, each row GOIP_PARITY_PASS both times
		// (goip-write-keywords-status.md, GW5-T04).
		"-4 nexthop add id 10 dev d0 hw_stats on",
		"nexthop add id 1 group 21/26 type resilient buckets 2 hw_stats on",
		"nexthop replace group 21/22 type mpath hw_stats on protocol static",
		"nexthop add group 21/22/23 type resilient buckets 8 idle_timer 10 unbalanced_timer 20 hw_stats off protocol static",
		"nexthop replace id 0 group 21/22/23 type resilient buckets 2 hw_stats off protocol static",
		"-4 rule del not from 198.51.100.0/24 to 203.0.113.0/24 pref 100 fwmark 0x10 iif d0 oif d0 tos 0x10 ipproto tcp sport 80 dport 80 uidrange 1000-2000 suppress_prefixlength 0 protocol static realms 10 lookup main",
		"link set dev d0 up mtu 1400 txqueuelen 500 group 5 alias hello address 02:00:00:00:00:aa multicast on gso_max_size 32768 mode dormant name d9",
		"link set dev d0 address 01:00:00:00:00:01",
		"link set dev d0 mtu 0 txqlen 0 group 2147483647 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa gso_max_segs 65535",
		"link set dev d0 mtu 65535 qlen 32767 group 2147483647 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa gro_max_size 524280",
		"link set dev d0 gro_max_size 524281",
		"link set dev d0 dynamic on gso_ipv4_max_size 32768",
		"link set dev d0 trailers off gro_ipv4_max_size 32768",
		"link set dev d0 master br0 addrgenmode eui64 xdpgeneric none",
		"link set dev d0 vrf v0 addrgenmode none carrier on xdpdrv off",
		"link set dev d0 addrgenmode stable_secret",
		"link set dev d0 nomaster addrgenmode random xdpdrv off",
		"link set dev m0 protodown on protodown_reason 0 on up",
		"link set dev d0 protodown on",
		"link set dev m0 protodown off protodown_reason 0 on up",
		"link set dev d0 mtu 65535 qlen 32767 group 2147483647 broadcast ff:ff:ff:ff:ff:fe promisc on gro_max_size 32768 state dormant",
		"link set dev d0 master br0 addrgenmode random carrier off xdp off",
		"link set dev d0 link-netnsid 5",
		"link set dev d0 parentdev br0",
		"-4 route prepend unicast 0.0.0.0/0 table 255 proto 255 scope global nhid 10",
		"-4 route add blackhole 198.51.100.7/32 table 4294967295 nhid 10",
		"-6 route add blackhole 2001:db8:2::7/128 table 4294967295 nhid 10",
		"-6 route del prohibit 8000::/1 table main metric 1024 pref low mtu lock 1400 nhid 10",
		"-6 route replace unicast default table main metric 0 proto static pref low expires 60 mtu 1280 src 2001:db8:1::10 via 2001:db8:1::1 dev d0",
		"-6 route append local ::/0 table 100 metric 1024 proto 255 pref medium mtu lock 1400 via 2001:db8:1::1",
		"-6 route del unreachable ::/0 preference 7 proto 0 pref medium advmss 1300 via 2001:db8:1::1",
		"-6 route prepend anycast 8000::/1 table 255 metric 4294967295 proto 0 pref high advmss 1300 via 2001:db8:3::1 dev d0 onlink",
		"-6 route del blackhole default table 256 metric 4294967295 proto 255 pref low expires 60 dev d0",
		"-4 route add multicast 198.51.100.6/31 table 256 preference 7 scope global mtu lock 1400 src 192.0.2.10 nexthop via 192.0.2.1 dev d0 weight 1 nexthop via 192.0.2.2 dev d0 weight 256",
		"-4 route del multicast 198.51.100.6/31 table 256 preference 7 nexthop via 192.0.2.1 dev d0 weight 1 nexthop via 192.0.2.2 dev d0 weight 256",
		// goip-live-forms.md's 23 kwlive rows, 13 route, 4 link, 5 nexthop
		// and 1 rule, gated on a `--section route,link,nexthop,rule` run and
		// the full run after it, each row GOIP_PARITY_PASS both times
		// (goip-live-forms-status.md, LF3-T02).
		"-4 route add 198.51.100.0/24 dev d0 tos 0x10",
		"-4 route add 198.51.100.0/24 dev d0 tos 0x01",
		"-4 route add 198.51.100.0/24 dev d0 dsfield 0x10",
		"-6 route add 2001:db8:2::/64 dev d0 dsfield 0x10",
		"-4 route add 198.51.100.0/24 dev d0 realms 5",
		"-4 route add 198.51.100.0/24 dev d0 realms 1/2",
		"-4 route add 198.51.100.0/24 dev d0 vrf vrf0",
		"-4 route add 198.51.100.0/24 dev d0 vrf vrf1",
		"-4 route add 198.51.100.0/24 nexthop via 203.0.113.1 dev d0 onlink nexthop via 192.0.2.1 dev d0",
		"-4 route add 198.51.100.0/24 nexthop via inet6 2001:db8:1::1 dev d0 nexthop via 192.0.2.1 dev d0",
		"-4 route add 198.51.100.0/24 nexthop via 192.0.2.1 dev d0 realms 3 nexthop via 192.0.2.2 dev d0",
		"-6 route add 2001:db8:2::/64 dev d0 pref 1",
		"-6 route add 2001:db8:2::/64 dev d0 pref 2",
		"link set group 5 mtu 1400",
		"link set d0 xdpoffload off",
		"link add d7 index 77 type dummy",
		"link add d8 index 1 type dummy",
		"-4 rule add pref 200 realms 1/2 table 100",
		"nexthop add id 55 via 192.0.2.1 dev d0 hw_stats off",
		"nexthop add id 51 encap mpls 101 via 192.0.2.1 dev d0",
		"nexthop add id 52 encap mpls 101/102 via 192.0.2.1 dev d0",
		"nexthop add id 53 encap mpls 101 ttl 10 via 192.0.2.1 dev d0",
		"nexthop add id 54 encap mpls 101 via 2001:db8:1::1 dev d0",
		// goip-lwt-encap.md's 23 lwt rows, 17 route, 3 hop and 3 nexthop,
		// gated on two `--section route,nexthop` runs, each row
		// GOIP_PARITY_PASS both times (goip-lwt-encap-status.md, LE4-T02).
		"-4 route add 198.51.100.0/24 encap mpls 100 via 192.0.2.1 dev d0",
		"-4 route add 198.51.100.0/24 encap mpls 3 via 192.0.2.1 dev d0",
		"-4 route add 198.51.100.0/24 encap mpls 100/200 ttl 10 via 192.0.2.1 dev d0",
		"-4 route add 198.51.100.0/24 encap mpls 100 ttl 0 via 192.0.2.1 dev d0",
		"-4 route add 198.51.100.0/24 encap ip id 1 dst 203.0.113.5 dev d0",
		"-4 route add 198.51.100.0/24 encap ip id 1 dst 203.0.113.5 src 192.0.2.10 tos 0x10 ttl 64 key csum seq dev d0",
		"-4 route add 198.51.100.0/24 encap ip id 1 dst 203.0.113.5 geneve_opts 0x0102:0x80:00112233 dev d0",
		"-4 route add 198.51.100.0/24 encap ip id 1 dst 203.0.113.5 geneve_opts 0x0102:0x80:001122 dev d0",
		"-4 route add 198.51.100.0/24 encap ip id 1 dst 203.0.113.5 geneve_opts 0102:80:00112233 dev d0",
		"-4 route add 198.51.100.0/24 encap ip id 1 dst 203.0.113.5 geneve_opts 0x0102:0x80:00112233,0x0102:0x81:44556677 dev d0",
		"-4 route add 198.51.100.0/24 encap ip id 1 dst 203.0.113.5 vxlan_opts 0x800 dev d0",
		"-4 route add 198.51.100.0/24 encap ip id 1 dst 203.0.113.5 erspan_opts 1:0x1234:: dev d0",
		"-6 route add 2001:db8:2::/64 encap ip6 id 1 dst 2001:db8:9::1 dev d0",
		"-6 route add 2001:db8:2::/64 encap ip6 id 1 dst 2001:db8:9::1 src 2001:db8:1::10 tc 0x10 hoplimit 64 key csum seq dev d0",
		"-6 route add 2001:db8:2::/64 encap ip6 id 1 dst 2001:db8:9::1 geneve_opts 0x0102:0x80:00112233 dev d0",
		"-6 route add 2001:db8:2::/64 encap mpls 100 via 2001:db8:1::1 dev d0",
		"-6 route add 2001:db8:2::/64 encap ip id 1 dst 203.0.113.5 dev d0",
		"-4 route add 198.51.100.0/24 nexthop encap mpls 100 via 192.0.2.1 dev d0 nexthop via 192.0.2.2 dev d0",
		"-4 route add 198.51.100.0/24 nexthop encap ip id 1 dst 203.0.113.5 via 192.0.2.1 dev d0 nexthop encap ip id 2 dst 203.0.113.6 via 192.0.2.2 dev d0",
		"-6 route add 2001:db8:2::/64 nexthop encap ip6 dst 2001:db8:9::1 via 2001:db8:1::1 dev d0 nexthop via 2001:db8:1::2 dev d0",
		"nexthop add id 61 encap ip id 1 dst 203.0.113.5 via 192.0.2.1 dev d0",
		"nexthop add id 62 encap ip6 dst 2001:db8:9::1 via 2001:db8:1::1 dev d0",
		"nexthop add id 63 encap ip id 1 dst 203.0.113.5 geneve_opts 0x0102:0x80:00112233 via 192.0.2.1 dev d0",
		// goip-lwt-srv6.md's 43 lwtx rows: 10 seg6 on IPv6, 2 on IPv4, 15
		// seg6local, 5 ila, 4 xfrm, 3 request-only, 2 hop and 2 nexthop,
		// gated on two `--section route,nexthop` runs, each row
		// GOIP_PARITY_PASS both times (goip-lwt-srv6-status.md, LX4-T02).
		"-6 route add 2001:db8:2::/64 encap seg6 mode encap segs 2001:db8:9::1 dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 mode encap segs 2001:db8:9::1,2001:db8:9::2,2001:db8:9::3 dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 mode inline segs 2001:db8:9::1 dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 mode l2encap segs 2001:db8:9::1 dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 mode encap.red segs 2001:db8:9::1,2001:db8:9::2,2001:db8:9::3 dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 mode l2encap.red segs 2001:db8:9::1 dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 mode encap segs 2001:db8:9::1 hmac 7 dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 mode encap tunsrc 2001:db8:1::10 segs 2001:db8:9::1 dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 mode encap segs 2001:db8:9::1 hmac x dev d0",
		"-6 route add 2001:db8:2::/64 encap seg6 hmac 1 dev d0",
		"-4 route add 198.51.100.0/24 encap seg6 mode encap segs 2001:db8:9::1 dev d0",
		"-4 route add 198.51.100.0/24 encap seg6 mode inline segs 2001:db8:9::1 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End count dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End flavors next-csid lblen 32 nflen 16 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End flavors psp dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End flavors usp dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.X nh6 2001:db8:1::1 oif d0 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.X dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.T table 100 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.DX2 oif d0 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.DX6 nh6 2001:db8:1::1 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.DX4 nh4 192.0.2.1 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.DT6 table 100 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.DT4 vrftable 100 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.B6 srh segs 2001:db8:9::1,2001:db8:9::2,2001:db8:9::3 dev d0",
		"-6 route add 2001:db8:5::/64 encap seg6local action End.B6.Encaps srh segs 2001:db8:9::1 hmac 7 dev d0",
		"-6 route add 2001:db8:0:1::/64 encap ila 2001:0:0:2 ident-type luid dev d0",
		"-6 route add 2001:db8:0:1::/64 encap ila 2001:0:0:2 dev d0",
		"-6 route add 2001:db8:0:1::/64 encap ila 2001:0:0:2 csum-mode no-action ident-type luid hook-type output dev d0",
		"-6 route add 2001:db8:0:1::/64 encap ila 2001:0:0:2 csum-mode adj-transport ident-type luid dev d0",
		"-4 route add 198.51.100.0/24 encap ila 2001:0:0:2 ident-type luid dev d0",
		"-6 route add 2001:db8:2::/64 dev d0 encap xfrm if_id 1",
		"-6 route add 2001:db8:2::/64 encap xfrm if_id 1 dev d0",
		"-6 route add 2001:db8:2::/64 dev d0 encap xfrm if_id 1 link_dev d0",
		"-4 route add 198.51.100.0/24 dev d0 encap xfrm if_id 7",
		"-6 route add 2001:db8:2::/64 encap ioam6 trace prealloc type 0x800000 ns 1 size 12 dev d0",
		"-6 route add 2001:db8:2::/64 encap ioam6 freq 1/2 mode encap tunsrc 2001:db8:1::10 tundst 2001:db8:9::1 trace prealloc type 0x800000 ns 1 size 12 dev d0",
		"-6 route add 2001:db8:2::/64 encap rpl segs 2001:db8:9::1,2001:db8:9::2 dev d0",
		"-6 route add 2001:db8:2::/64 nexthop via 2001:db8:1::1 dev d0 encap seg6 mode encap segs 2001:db8:9::1 nexthop via 2001:db8:1::2 dev d0",
		"-4 route add 198.51.100.0/24 nexthop via 192.0.2.1 dev d0 encap seg6 mode encap segs 2001:db8:9::1 nexthop via 192.0.2.2 dev d0",
		"-6 nexthop add id 71 encap seg6 mode encap segs 2001:db8:9::1 dev d0",
		"-6 nexthop add id 72 encap seg6local action End dev d0",
		// goip-parity-next.md's three NX2 netns rows: a set by name and by
		// path, and an add with an index, gated on two `--section link`
		// runs, each row GOIP_PARITY_PASS both times
		// (goip-parity-next-status.md, NX2).
		"link set dev d0 netns c1mv",
		"link set dev d0 netns /proc/self/ns/net",
		"link add d9 netns c1mv index 100 type dummy",
		// goip-parity-next.md's seven NX3a MPLS route writes, gated on two
		// `--section route` runs, each row GOIP_PARITY_PASS both times
		// (goip-parity-next-status.md, NX3a).
		"-M route add 16 as 200 ttl-propagate enabled via inet6 2001:db8::2 dev d0",
		"-M route add 100 as to 200 dev d0",
		"-M route add 100 as 200/300/400 ttl-propagate enabled nexthop via inet 10.0.0.2 dev d0 nexthop via inet6 2001:db8::2 dev d0",
		"-M route add 100 as 100/101/102/103/104/105/106/107/108/109/110/111/112/113/114/115/116/117/118/119/120/121/122/123/124/125/126/127/128/129 nexthop as 300 via inet 10.0.0.2 dev d0 nexthop as 400 via inet 10.0.0.3 dev d0",
		"-M route add 15 via inet 10.0.0.2 dev d0",
		"-M route del 100",
		"route add 10.1.0.0/24 as 200 via 10.0.0.2",
		// The four NX3b MPLS reads, gated on two `--section route` runs, each
		// row GOIP_PARITY_PASS both times (goip-parity-next-status.md, NX3b).
		"-M route show",
		"-j -M route show",
		"-M route get 100",
		"-M route get 100 as 200",
		// EG1-T01's two monitor rows (goip-parity-events.md, V393-V395):
		// the harness's first, gated on two consecutive clean `--section
		// monitor` runs, both rows GOIP_PARITY_PASS both times
		// (goip-parity-events-status.md, V395).
		"monitor link maddress carrier",
		"monitor link maddress admin",
		// The thirty that follow (EG1-T02's thirteen live rows, EG2-T01's
		// seventeen offline rows) gated on the two consecutive clean
		// `--section monitor` runs each: their own landing's first run and
		// EG2-T02's (V401) second (goip-parity-events-status.md, V398-V401).
		"monitor address maddress dad",
		"monitor route maddress autoconf",
		"monitor neigh maddress v4",
		"monitor nexthop maddress bucket",
		"monitor netconf maddress del",
		"monitor rule maddress v4",
		"monitor stats maddress l3",
		"monitor nsid maddress live",
		"monitor prefix route maddress ra",
		"monitor acaddress maddress anycast",
		"monitor all mixed",
		"monitor maddress esrch",
		"monitor nsid maddress eexist",
		"monitor file bond-partner-fast.nl",
		"monitor file bond-partner-slow.nl",
		"monitor file bond-partner-zero.nl",
		"monitor file bond-partner-all.nl",
		"monitor file bond-partner-hibyte.nl",
		"monitor file bond-partner-hionly.nl",
		"monitor file bond-partner-absent.nl",
		"monitor file bond-partner-trunc1.nl",
		"monitor file bond-actor-u8.nl",
		"monitor file linkpd-0009.nl",
		"monitor file linkpd-0100.nl",
		"monitor file linkpd-80000001.nl",
		"monitor file route-metrics-nested.nl",
		"monitor file route-metrics-overlong.nl",
		"monitor file route-metrics-v038pad.nl",
		"monitor file evnhb-bucket.nl",
		"monitor file notnetlink.txt",
		// W8's 108 `ip tunnel` and `ip tuntap` rows (ws-breadth-status.md, W8;
		// goip-tunnel-status.md, V008), gated on two consecutive clean
		// `--section tunnel,tuntap` runs at the measured floors, all 108
		// GOIP_PARITY_PASS both times.
		"tunnel show",
		"tunnel",
		"tunnel list",
		"tunnel lst",
		"tunnel sh",
		"-4 tunnel show",
		"-s tunnel show",
		"-d tunnel show",
		"-o tunnel show",
		"tunnel show remote 198.51.100.2",
		"tunnel show local 192.0.2.1",
		"tunnel show dev d0",
		"tunnel show isa1",
		"tunnel show isan",
		"tunnel show nosuch",
		"tunnel show ipip1",
		"tunnel show mode any",
		"tunnel show isa16",
		"-6 tunnel show",
		"-6 tunnel",
		"-6 tunnel list",
		"-s -6 tunnel show",
		"-o -6 tunnel show",
		"-6 tunnel show ip6t1",
		"-s -6 tunnel show ip6t1",
		"-6 tunnel show mode ip6gre",
		"-6 tunnel show mode ip6ip6",
		"-6 tunnel show mode ipip6",
		"-6 tunnel show mode vti6",
		"-6 tunnel show mode any",
		"tunnel show mode ip6ip6",
		"-6 tunnel show remote 2001:db8::2",
		"-6 tunnel show local 2001:db8::1",
		"-6 tunnel show dev d0",
		"-6 tunnel show encaplimit none",
		"-6 tunnel show hoplimit 1",
		"-6 tunnel show tclass inherit",
		"-6 tunnel show flowlabel 0x12345",
		"-6 tunnel show key 9",
		"-6 tunnel show allow-localremote",
		"-6 tunnel show encaplimit 300",
		"-j tunnel show",
		"-j tunnel",
		"-j tunnel list",
		"-j tunnel lst",
		"-j tunnel sh",
		"-j -4 tunnel show",
		"-j -s tunnel show",
		"-j -d tunnel show",
		"-j -o tunnel show",
		"-j tunnel show remote 198.51.100.2",
		"-j tunnel show local 192.0.2.1",
		"-j tunnel show dev d0",
		"-j tunnel show isa1",
		"-j tunnel show isan",
		"-j tunnel show nosuch",
		"-j tunnel show ipip1",
		"-j tunnel show mode any",
		"-j tunnel show isa16",
		"-j -6 tunnel show",
		"-j -6 tunnel",
		"-j -6 tunnel list",
		"-j -s -6 tunnel show",
		"-j -o -6 tunnel show",
		"-j -6 tunnel show ip6t1",
		"-j -s -6 tunnel show ip6t1",
		"-j -6 tunnel show mode ip6gre",
		"-j -6 tunnel show mode ip6ip6",
		"-j -6 tunnel show mode ipip6",
		"-j -6 tunnel show mode vti6",
		"-j -6 tunnel show mode any",
		"-j tunnel show mode ip6ip6",
		"-j -6 tunnel show remote 2001:db8::2",
		"-j -6 tunnel show local 2001:db8::1",
		"-j -6 tunnel show dev d0",
		"-j -6 tunnel show encaplimit none",
		"-j -6 tunnel show hoplimit 1",
		"-j -6 tunnel show tclass inherit",
		"-j -6 tunnel show flowlabel 0x12345",
		"-j -6 tunnel show key 9",
		"-j -6 tunnel show allow-localremote",
		"-j -6 tunnel show encaplimit 300",
		"-j tuntap show",
		"tuntap",
		"tuntap list",
		"tuntap lst",
		"tuntap sh",
		"-o tuntap show",
		"-s tuntap show",
		"-6 tuntap show",
		"tuntap show dev tap0",
		"tuntap show bogus words",
		"-d tuntap show",
		"-o -d tuntap show",
		"-d tuntap",
		"tuntap show",
		"-j tuntap",
		"-j tuntap list",
		"-j tuntap lst",
		"-j tuntap sh",
		"-j -o tuntap show",
		"-j -s tuntap show",
		"-j -6 tuntap show",
		"-j tuntap show dev tap0",
		"-j tuntap show bogus words",
		"-j -d tuntap show",
		"-j -o -d tuntap show",
		"-j -d tuntap",
		// W10's 269 read rows (ws-breadth-status.md, W10;
		// internal/goipparity/commands_reads_test.go), one per goipcov
		// signature the workbench reads had and no row did. Gated on two
		// consecutive clean section runs at the measured floors (each the
		// least datagram count of a Floor-1 run's three captures): every
		// row GOIP_PARITY_PASS, OVERALL_PASS and UNGATED_CLEAN both times.
		"addrlabel",
		"-s -d addrlabel list",
		"link show dev bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"link show alternate-name-0",
		"link show dev a/b",
		"link show bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"link show a/b",
		"mroute",
		"mroute show from 10.0.0.2 iif d1",
		"mroute show from 10.0.0.2",
		"-6 mroute show iif d0",
		"-j -6 mroute show",
		"-j -s mroute show",
		"-6 -s mroute show",
		"mroute show table default",
		"mroute show table 100",
		"mroute show to 239.1.1.1",
		"-6 mroute show to ff0e::1",
		"mroute show 239.1.1.2",
		"-j -6 mrule show",
		"mrule list table 10",
		"netconf",
		"-j -6 netconf show",
		"-j netconf show dev d0",
		"-j -4 netconf show dev lo",
		"netconf show dev d0 junk",
		"netconf show foo",
		"-M netconf show dev d0",
		"-4 netconf show",
		"-6 netconf show",
		"-6 netconf show dev d0",
		"netconf show dev lo",
		"-0 netconf show",
		"-M netconf show",
		"-4 ntable show",
		"-6 ntable show",
		"ntable show name arp_cache",
		"ntable show dev d0",
		"-j ntable show dev d0",
		"-j -s ntable show name arp_cache",
		"ntable show name arp_cache dev lo",
		"ntable show name arp_cache dev d0",
		"ntable show name nosuch",
		"ntable show name ndisc_cache",
		"-s ntable show name arp_cache",
		"-4 route get 192.0.2.5/32 mark 0 uid 0 dport 65535",
		"-4 route get 192.0.2.1",
		"-4 route get 198.51.100.7 from 192.0.2.10 oif d0 mark 0x10 uid 1000 ipproto tcp sport 1234 tos 0x10 fibmatch",
		"-4 route get 192.0.2.5/32 dev d0 mark 0 uid 0 ipproto udp dport 80 dsfield 0x08 notify",
		"-4 route get to 198.51.100.9 mark 4294967295 ipproto icmp sport 1234 dport 443",
		"-4 route get 192.0.2.1 dport 65535",
		"-4 route get 198.51.100.7 oif d0 mark 0 uid 0 ipproto udp dport 80 dsfield 0x08 notify",
		"-4 route get 198.51.100.7 from 192.0.2.10 mark 4294967295 ipproto icmp sport 1234 dport 443 tos 0x10 notify",
		"-4 route get 192.0.2.5/32 dev d0 mark 0x10 ipproto tcp dport 65535 dsfield 0x08",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 mark 0 uid 1000 dport 80 fibmatch",
		"-4 route get to 198.51.100.9 mark 0x10 uid 0 ipproto icmp sport 1234",
		"-4 route get to 198.51.100.9 from 192.0.2.10 dev d0 uid 1000 ipproto udp tos 0x10 fibmatch",
		"-4 route get 192.0.2.1 dev d0 mark 4294967295 uid 0 sport 1234 dport 443 dsfield 0x08 fibmatch",
		"-4 route get 198.51.100.7 dev d0 uid 1000 ipproto icmp dport 65535 notify",
		"-4 route get 192.0.2.5/32 oif d0 uid 0 ipproto tcp tos 0x10 notify",
		"-4 route get to 198.51.100.9 oif d0 mark 4294967295 dport 65535",
		"-4 route get 192.0.2.1 dev d0 mark 0 ipproto udp sport 1234",
		"-4 route get 198.51.100.7 mark 0x10 dsfield 0x08 fibmatch",
		"-4 route get 192.0.2.5/32 mark 4294967295 uid 1000 ipproto udp sport 1234 dport 443",
		"-4 route get to 198.51.100.9 mark 0 ipproto tcp dport 80 tos 0x10",
		"-4 route get 192.0.2.1 oif d0 mark 0 ipproto icmp dsfield 0x08 fibmatch",
		"-4 route get 198.51.100.7 mark 4294967295 ipproto tcp sport 1234",
		"-4 route get 192.0.2.5/32 ipproto icmp sport 1234 dsfield 0x08 notify",
		"-4 route get 192.0.2.1 dev d0 ipproto icmp dport 80 notify",
		"-4 route get 192.0.2.1 from 192.0.2.10 mark 0 uid 0 ipproto udp dport 65535 tos 0x10",
		"-4 route get to 198.51.100.9 oif d0 ipproto tcp sport 1234 dport 443 dsfield 0x08 notify",
		"-4 route get 192.0.2.1 from 192.0.2.10 uid 1000 sport 1234 dsfield 0x08 notify",
		"-4 route get 192.0.2.1 mark 0x10 ipproto udp dport 80 notify",
		"-4 route get 192.0.2.1 mark 0x10 sport 1234 dport 443 tos 0x10",
		"-4 route get 192.0.2.1 mark 0 sport 1234 dport 443",
		"-4 route get 192.0.2.1 mark 4294967295",
		"-4 route get 192.0.2.1 mark 4294967295 dport 80",
		"-4 route get 192.0.2.1 dport 65535 fibmatch",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 mark 0",
		"-4 route get to 198.51.100.9 from 192.0.2.10 dev d0 uid 0 dport 65535 fibmatch",
		"-4 route get to 198.51.100.9 dev d0 dport 80 dsfield 0x08 fibmatch",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 dev d0 ipproto tcp dport 65535 fibmatch",
		"-4 route get to 198.51.100.9 from 192.0.2.10 oif d0 uid 0 ipproto icmp dsfield 0x08 fibmatch",
		"-4 route get 192.0.2.1 dev d0 mark 0 uid 0 sport 1234 dport 443 tos 0x10",
		"-4 route get to 198.51.100.9 from 192.0.2.10 uid 0 ipproto udp dsfield 0x08 fibmatch",
		"-4 route get 192.0.2.5/32 oif d0 mark 0 uid 0 ipproto tcp dport 65535 tos 0x10",
		"-4 route get 198.51.100.7 from 192.0.2.10 dev d0 mark 0x10 uid 0 ipproto icmp dport 80 tos 0x10",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 dev d0 mark 0 uid 1000 ipproto tcp dport 65535",
		"-4 route get 192.0.2.1 mark 0 uid 0 tos 0x10",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 dev d0 mark 0 uid 0 ipproto tcp dport 80 notify",
		"-4 route get 192.0.2.1 from 192.0.2.10 dev d0 mark 4294967295 ipproto tcp sport 1234 dport 443 notify",
		"-4 route get 192.0.2.1 mark 0 uid 0 ipproto icmp sport 1234 tos 0x10 notify",
		"-4 route get to 198.51.100.9 oif d0 uid 1000 ipproto icmp sport 1234 tos 0x10",
		"-4 route get to 198.51.100.9 ipproto udp sport 1234 dport 443 fibmatch",
		"-4 route get to 198.51.100.9 oif d0 mark 4294967295 uid 1000 ipproto tcp dport 65535 tos 0x10 notify",
		"-4 route get 192.0.2.1 dev d0 mark 4294967295 uid 1000 dport 80 tos 0x10",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 dev d0 mark 4294967295 ipproto udp sport 1234 dport 443 tos 0x10",
		"-4 route get 192.0.2.1 dev d0 mark 0x10 ipproto udp dport 80 dsfield 0x08 fibmatch",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 oif d0 mark 0x10 uid 1000 ipproto tcp sport 1234 dsfield 0x08 fibmatch",
		"-4 route get 192.0.2.1 oif d0 mark 4294967295 uid 0 tos 0x10 fibmatch",
		"-4 route get 198.51.100.7 from 192.0.2.10 dev d0 uid 0 ipproto icmp dsfield 0x08 notify",
		"-4 route get to 198.51.100.9 oif d0 mark 0 uid 1000 ipproto icmp tos 0x10 fibmatch",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 oif d0 mark 0 uid 0 ipproto udp sport 1234 dport 443 dsfield 0x08 notify",
		"-4 route get 198.51.100.7 from 192.0.2.10 oif d0 mark 4294967295 uid 1000 ipproto tcp dport 65535 fibmatch",
		"-4 route get 192.0.2.1 from 192.0.2.10 uid 0 ipproto tcp tos 0x10 notify",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 dev d0 ipproto icmp dport 80 fibmatch",
		"-4 route get to 198.51.100.9 from 192.0.2.10 dev d0 mark 0 uid 0 ipproto udp sport 1234 dport 443",
		"-4 route get 192.0.2.1 oif d0 mark 4294967295 uid 0 ipproto icmp dport 65535 tos 0x10 fibmatch",
		"-4 route get to 198.51.100.9 from 192.0.2.10 dev d0 ipproto icmp dport 65535 tos 0x10 fibmatch",
		"-4 route get to 198.51.100.9 from 192.0.2.10 dev d0 ipproto icmp sport 1234 tos 0x10",
		"-4 route get to 198.51.100.9 uid 1000 ipproto udp sport 1234 tos 0x10 notify",
		"-4 route get 198.51.100.7 from 192.0.2.10 oif d0 uid 1000 sport 1234 dport 443 tos 0x10",
		"-4 route get 192.0.2.5/32 from 192.0.2.10 mark 0 uid 0 ipproto icmp dport 80 dsfield 0x08",
		"-4 route get 192.0.2.1 dev d0 mark 0x10 uid 1000 ipproto tcp",
		"-4 route get 192.0.2.1 mark 0 dport 65535 tos 0x10 notify",
		"-4 route get 198.51.100.7 oif d0 mark 0x10 uid 1000 sport 1234 dport 443 tos 0x10 fibmatch",
		"-4 route get to 198.51.100.9 from 192.0.2.10 oif d0 mark 0x10 ipproto udp sport 1234 notify",
		"-4 route get 192.0.2.1 from 192.0.2.10 oif d0 mark 0 uid 1000 ipproto udp dport 80 notify",
		"-6 route get 2001:db8:1::5/128 mark 0 uid 0 dport 65535 flowlabel 0xfffff",
		"-6 route get 2001:db8:9::7 from 2001:db8:1::10 oif d0 mark 0x10 uid 1000 ipproto tcp sport 1234 flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:1::5/128 dev d0 mark 0 uid 0 ipproto udp dport 80 flowlabel 0xfffff",
		"-6 route get to 2001:db8:9::9 mark 4294967295 ipproto ipv6-icmp sport 1234 dport 443",
		"-6 route get 2001:db8:1::1 dport 65535",
		"-6 route get 2001:db8:9::7 oif d0 mark 0 uid 0 ipproto udp dport 80 flowlabel 0xfffff",
		"-6 route get 2001:db8:9::7 from 2001:db8:1::10 mark 4294967295 ipproto ipv6-icmp sport 1234 dport 443 flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:1::5/128 dev d0 mark 0x10 ipproto tcp dport 65535 flowlabel 0xfffff",
		"-6 route get 2001:db8:1::5/128 from 2001:db8:1::10 mark 0 uid 1000 dport 80 fibmatch",
		"-6 route get to 2001:db8:9::9 mark 0x10 uid 0 ipproto ipv6-icmp sport 1234",
		"-6 route get to 2001:db8:9::9 from 2001:db8:1::10 dev d0 uid 1000 ipproto udp flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:1::1 dev d0 mark 4294967295 uid 0 sport 1234 dport 443 flowlabel 0xfffff fibmatch",
		"-6 route get 2001:db8:9::7 dev d0 uid 1000 ipproto ipv6-icmp dport 65535",
		"-6 route get 2001:db8:1::5/128 oif d0 uid 0 ipproto tcp flowlabel 0x12345",
		"-6 route get to 2001:db8:9::9 oif d0 mark 4294967295 dport 65535",
		"-6 route get 2001:db8:1::1 dev d0 mark 0 ipproto udp sport 1234",
		"-6 route get 2001:db8:9::7 mark 0x10 flowlabel 0xfffff",
		"-6 route get 2001:db8:1::5/128 mark 4294967295 uid 1000 ipproto udp sport 1234 dport 443",
		"-6 route get to 2001:db8:9::9 mark 0 ipproto tcp dport 80 flowlabel 0x12345",
		"-6 route get 2001:db8:1::1 oif d0 mark 0 ipproto ipv6-icmp flowlabel 0xfffff",
		"-6 route get 2001:db8:9::7 mark 4294967295 ipproto tcp sport 1234",
		"-6 route get 2001:db8:1::5/128 ipproto ipv6-icmp sport 1234 flowlabel 0xfffff",
		"-6 route get 2001:db8:1::1 dev d0 ipproto ipv6-icmp dport 80",
		"-6 route get 2001:db8:1::1 from 2001:db8:1::10 mark 0 uid 0 ipproto udp dport 65535 flowlabel 0x12345",
		"-6 route get to 2001:db8:9::9 oif d0 ipproto tcp sport 1234 dport 443 flowlabel 0xfffff",
		"-6 route get 2001:db8:1::1 from 2001:db8:1::10 uid 1000 sport 1234 flowlabel 0xfffff",
		"-6 route get 2001:db8:1::1 mark 0x10 ipproto udp dport 80",
		"-6 route get 2001:db8:1::1 mark 0x10 sport 1234 dport 443 flowlabel 0x12345",
		"-6 route get 2001:db8:1::1 mark 0 sport 1234 dport 443",
		"-6 route get 2001:db8:1::1 mark 4294967295",
		"-6 route get 2001:db8:1::1 mark 4294967295 dport 80",
		"-6 route get 2001:db8:1::1 dport 65535 fibmatch",
		"-6 route get 2001:db8:1::5/128 from 2001:db8:1::10 mark 0",
		"-6 route get to 2001:db8:9::9 from 2001:db8:1::10 dev d0 uid 0 dport 65535 fibmatch",
		"-6 route get to 2001:db8:9::9 dev d0 dport 80 flowlabel 0xfffff fibmatch",
		"-6 route get 2001:db8:1::5/128 from 2001:db8:1::10 dev d0 ipproto tcp dport 65535",
		"-6 route get to 2001:db8:9::9 from 2001:db8:1::10 oif d0 uid 0 ipproto ipv6-icmp flowlabel 0xfffff fibmatch",
		"-6 route get 2001:db8:1::1 dev d0 mark 0 uid 0 sport 1234 dport 443 flowlabel 0x12345",
		"-6 route get to 2001:db8:9::9 from 2001:db8:1::10 uid 0 ipproto udp flowlabel 0xfffff",
		"-6 route get 2001:db8:1::5/128 oif d0 mark 0 uid 0 ipproto tcp dport 65535 flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:9::7 from 2001:db8:1::10 dev d0 mark 0x10 uid 0 ipproto ipv6-icmp dport 80 flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:1::5/128 from 2001:db8:1::10 dev d0 mark 0 uid 1000 ipproto tcp dport 65535",
		"-6 route get 2001:db8:1::1 mark 0 uid 0 flowlabel 0x12345",
		"-6 route get 2001:db8:1::1 from 2001:db8:1::10 dev d0 mark 4294967295 ipproto tcp sport 1234 dport 443 fibmatch",
		"-6 route get 2001:db8:1::1 mark 0 uid 0 ipproto ipv6-icmp sport 1234 flowlabel 0x12345 fibmatch",
		"-6 route get to 2001:db8:9::9 oif d0 uid 1000 ipproto ipv6-icmp sport 1234 flowlabel 0x12345 fibmatch",
		"-6 route get to 2001:db8:9::9 ipproto udp sport 1234 dport 443 fibmatch",
		"-6 route get to 2001:db8:9::9 oif d0 mark 4294967295 uid 1000 ipproto tcp dport 65535 flowlabel 0x12345",
		"-6 route get 2001:db8:1::1 dev d0 mark 4294967295 uid 1000 dport 80 flowlabel 0x12345",
		"-6 route get 2001:db8:1::5/128 from 2001:db8:1::10 dev d0 mark 4294967295 ipproto udp sport 1234 dport 443 flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:1::1 dev d0 mark 0x10 ipproto udp dport 80 flowlabel 0xfffff",
		"-6 route get 2001:db8:1::1 oif d0 mark 4294967295 uid 0 flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:9::7 from 2001:db8:1::10 dev d0 uid 0 ipproto ipv6-icmp flowlabel 0xfffff fibmatch",
		"-6 route get to 2001:db8:9::9 oif d0 mark 0 uid 1000 ipproto ipv6-icmp flowlabel 0x12345",
		"-6 route get 2001:db8:1::5/128 from 2001:db8:1::10 oif d0 mark 0 uid 0 ipproto udp sport 1234 dport 443 flowlabel 0xfffff fibmatch",
		"-6 route get 2001:db8:9::7 from 2001:db8:1::10 oif d0 mark 4294967295 uid 1000 ipproto tcp dport 65535",
		"-6 route get 2001:db8:1::1 from 2001:db8:1::10 uid 0 ipproto tcp flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:1::5/128 from 2001:db8:1::10 dev d0 ipproto ipv6-icmp dport 80 fibmatch",
		"-6 route get to 2001:db8:9::9 from 2001:db8:1::10 dev d0 mark 0 uid 0 ipproto udp sport 1234 dport 443",
		"-6 route get 2001:db8:1::1 oif d0 mark 4294967295 uid 0 ipproto ipv6-icmp dport 65535 flowlabel 0x12345 fibmatch",
		"-6 route get to 2001:db8:9::9 from 2001:db8:1::10 dev d0 ipproto ipv6-icmp dport 65535 flowlabel 0x12345",
		"-6 route get to 2001:db8:9::9 from 2001:db8:1::10 dev d0 ipproto ipv6-icmp sport 1234 flowlabel 0x12345",
		"-6 route get to 2001:db8:9::9 uid 1000 ipproto udp sport 1234 flowlabel 0x12345 fibmatch",
		"-6 route get 2001:db8:9::7 from 2001:db8:1::10 oif d0 uid 1000 sport 1234 dport 443 flowlabel 0x12345",
		"-6 route get 2001:db8:1::5/128 from 2001:db8:1::10 mark 0 uid 0 ipproto ipv6-icmp dport 80 flowlabel 0xfffff",
		"-6 route get 2001:db8:1::1 dev d0 mark 0x10 uid 1000 ipproto tcp fibmatch",
		"-6 route get 2001:db8:1::1 mark 0 dport 65535 flowlabel 0x12345",
		"-6 route get 2001:db8:9::7 oif d0 mark 0x10 uid 1000 sport 1234 dport 443 flowlabel 0x12345 fibmatch",
		"-6 route get to 2001:db8:9::9 from 2001:db8:1::10 oif d0 mark 0x10 ipproto udp sport 1234 fibmatch",
		"-6 route get 2001:db8:1::1 from 2001:db8:1::10 oif d0 mark 0 uid 1000 ipproto udp dport 80",
		"route get 192.0.2.1 dsfield CS1",
		"route get 192.0.2.1 ipproto udp sport 0",
		"route get 192.0.2.1 tos 0xff",
		"route get 192.0.2.1 tos -FFFFFFFFFFFFFFFF",
		"route get 203.0.113.5 vrf red",
		"-6 route get 2001:db8:5::5 vrf red",
		"-j route get 203.0.113.5 vrf red",
		"route get 192.0.2.5 vrf red oif d0",
		"-j stats show group afstats",
		"-j -s stats show group afstats",
		"-s stats show group afstats",
		"-j stats show group offload subgroup cpu_hit",
		"-j -s stats show group offload subgroup cpu_hit",
		"-s stats show group offload subgroup cpu_hit",
		"stats show group offload subgroup cpu_hit",
		"-j stats show dev d0",
		"-j -s stats show dev d0",
		"-s stats show dev d0",
		"-j stats show group offload subgroup hw_stats_info",
		"-j -s stats show group offload subgroup hw_stats_info",
		"-s stats show group offload subgroup hw_stats_info",
		"stats show group offload subgroup hw_stats_info",
		"-j stats show dev d0 group offload subgroup l3_stats",
		"-j -s stats show dev d0 group offload subgroup l3_stats",
		"-s stats show dev d0 group offload subgroup l3_stats",
		"-j stats show group offload subgroup l3_stats",
		"-j -s stats show group offload subgroup l3_stats",
		"-s stats show group offload subgroup l3_stats",
		"-j link afstats dev d0",
		"-j -s link afstats dev d0",
		"-s link afstats dev d0",
		"-j -s link afstats",
		"-s link afstats",
		"-j stats show group offload",
		"-j -s stats show group offload",
		"-s stats show group offload",
		"-j stats show group link group afstats",
		"-j -s stats show group link group afstats",
		"-s stats show group link group afstats",
		"-j stats show group offload subgroup cpu_hit subgroup l3_stats",
		"-j -s stats show group offload subgroup cpu_hit subgroup l3_stats",
		"-s stats show group offload subgroup cpu_hit subgroup l3_stats",
		"-j link xstats type bond",
		"-j -s link xstats type bond",
		"-j -s link xstats type bond_slave",
		"-s link xstats type bond_slave",
		"-s link xstats type bond",
		"-j -s link xstats type bridge",
		"-j link xstats type bridge_slave",
		"-j -s link xstats type bridge_slave",
		"-s link xstats type bridge_slave",
		"-s link xstats type bridge",
		"-j -s stats show group xstats",
		"-j stats show group xstats_slave",
		"-j -s stats show group xstats_slave",
		"-s stats show group xstats_slave",
		"token",
		"token get",
		"token list foo",
		"vrf",
		"-j vrf show vrf0",
		"l2tp show session session_id 2 tunnel_id 1",
		"-s l2tp show session",
		"mptcp endpoint",
		"mptcp limits",
		"mptcp limits show subflows 3",
		"-j mptcp endpoint",
		"-j mptcp limits",
		"-j mptcp limits show subflows 3",
		"-j sr hmac show",
		"sr hmac show junk",
		"-j sr tunsrc show",
		"-j tcp_metrics show 127.0.0.2",
		"tcp_metrics show 10.0.0.0/8",
		"-j tcp_metrics show",
		"tcp_metrics show src 127.0.0.1",
		"xfrm policy getdefault",
		"xfrm policy list proto gre key 0x10005",
		"-j xfrm policy list",
		"xfrm state list spi 0x100",
		"-j xfrm state list",
		// W11's 457 link and address write rows (ws-breadth-status.md, W11;
		// internal/goipparity/commands_writes_test.go), one per goipcov
		// signature the workbench link and addr writes had and no row did.
		// Gated on two consecutive clean link,addr section runs: every row
		// GOIP_PARITY_PASS, OVERALL_PASS and UNGATED_CLEAN both times.
		"-4 addr add 192.0.2.1/32 label d0:abcdefghijkl scope 255 metric 0 preferred_lft 0 proto unspec dev d0",
		"-4 addr add 192.0.2.0/31 label d0:abcdefghijkl scope 255 metric 4294967295 valid_lft 60 preferred_lft 60 proto 255 dev d0",
		"-4 addr add 192.0.2.1/24 dev d0",
		"-4 addr add 192.0.2.1 bro 192.0.2.127 scope 255 priority 5 valid_lft 60 preferred_lft 60 proto 255 dev d0",
		"-4 addr add local 192.0.2.1/24 preference 7 dev d0",
		"-4 addr replace 192.0.2.1/32 peer 198.51.100.1/32 broadcast 192.0.2.255 label d0:1 scope link metric 100 valid_lft 100 preferred_lft 50 noprefixroute proto kernel_ra dev d0",
		"-4 addr change 192.0.2.0/31 remote 198.51.100.0/24 brd + label d0:abcdefghijkl scope host metric 0 valid_lft forever preferred_lft forever nodad proto 99 dev d0",
		"-4 addr del 192.0.2.1/24 brd - scope host metric 100 nodad proto kernel_ra dev d0",
		"-4 addr del 192.0.2.1/32 remote 198.51.100.0/24 bro 192.0.2.127 label foo scope link metric 0 valid_lft forever preferred_lft forever proto unspec dev d0",
		"-4 addr del 192.0.2.0/31 peer 198.51.100.1/32 label d0:1 scope global metric 4294967295 valid_lft 100 preferred_lft 50 noprefixroute proto 255 dev d0",
		"-4 addr add 239.1.1.1/32 peer 198.51.100.1/32 autojoin dev d0",
		"-4 addr add 192.0.2.1/24 label d0:abcdefghijklm dev d0",
		"-4 addr add 192.0.2.1/32 peer 198.51.100.1/32 broadcast 192.0.2.255 label d0:1 scope link metric 100 valid_lft 100 preferred_lft 50 noprefixroute proto kernel_ra dev d0",
		"-4 addr add 192.0.2.0/31 remote 198.51.100.0/24 brd + label d0:abcdefghijkl scope host metric 0 valid_lft forever preferred_lft forever nodad proto 99 dev d0",
		"-4 addr add 192.0.2.1 bro 192.0.2.127 label d0:1 scope 255 priority 5 valid_lft 60 preferred_lft 60 nodad proto 255 dev d0",
		"-4 addr add 239.1.1.1/32 label d0:1 scope host metric 0 preferred_lft 0 noprefixroute dev d0",
		"-4 addr add 0.0.0.0/24 label d0:abcdefghijkl scope link metric 4294967295 valid_lft 60 preferred_lft 60 proto kernel_ra dev d0",
		"-4 addr replace 192.0.2.1/24 peer 198.51.100.1/32 brd + label foo scope 255 preference 7 noprefixroute proto unspec dev d0",
		"-4 addr replace 192.0.2.1/32 scope global priority 5 valid_lft 100 preferred_lft 50 nodad dev d0",
		"-4 addr replace 192.0.2.0/31 broadcast 192.0.2.255 scope host metric 4294967295 valid_lft 60 preferred_lft 60 proto unspec dev d0",
		"-4 addr replace 192.0.2.1/0 remote 198.51.100.0/24 bro 192.0.2.127 metric 100 preferred_lft 0 proto kernel_ra dev d0",
		"-4 addr replace 192.0.2.1 peer 198.51.100.1/32 brd - label d0:abcdefghijkl valid_lft forever preferred_lft forever noprefixroute proto 255 dev d0",
		"-4 addr replace local 192.0.2.1/24 peer 198.51.100.1/32 scope 255 metric 0 valid_lft forever preferred_lft forever proto 99 dev d0",
		"-4 addr replace 127.0.0.2/8 peer 198.51.100.1/32 bro 192.0.2.127 label d0:1 scope global nodad proto 99 dev d0",
		"-4 addr replace 239.1.1.1/32 peer 198.51.100.1/32 broadcast 192.0.2.255 label foo scope link priority 5 nodad proto kernel_ra dev d0",
		"-4 addr replace 0.0.0.0/24 peer 198.51.100.1/32 broadcast 192.0.2.255 scope host preferred_lft 0 noprefixroute proto 255 dev d0",
		"-4 addr change 192.0.2.1/24 remote 198.51.100.0/24 broadcast 192.0.2.255 label d0:1 scope global metric 0 valid_lft forever preferred_lft forever proto 255 dev d0",
		"-4 addr change 192.0.2.0/31 peer 198.51.100.1/32 label foo metric 100 valid_lft 60 preferred_lft 60 noprefixroute dev d0",
		"-4 addr change 192.0.2.1/0 peer 198.51.100.1/32 scope link preference 7 preferred_lft 0 nodad proto 99 dev d0",
		"-4 addr change 192.0.2.1 remote 198.51.100.0/24 label foo scope host valid_lft 100 preferred_lft 50 proto unspec dev d0",
		"-4 addr change local 192.0.2.1/24 remote 198.51.100.0/24 brd - label d0:1 scope link priority 5 noprefixroute dev d0",
		"-4 addr change 127.0.0.2/8 remote 198.51.100.0/24 label d0:abcdefghijkl scope 255 metric 4294967295 valid_lft 100 preferred_lft 50 noprefixroute proto kernel_ra dev d0",
		"-4 addr change 239.1.1.1/32 remote 198.51.100.0/24 bro 192.0.2.127 label d0:abcdefghijkl scope global preference 7 valid_lft 60 preferred_lft 60 proto unspec dev d0",
		"-4 addr change 0.0.0.0/24 remote 198.51.100.0/24 brd + label d0:1 priority 5 valid_lft 100 preferred_lft 50 proto unspec dev d0",
		"-4 addr del local 192.0.2.1/24 brd + label foo valid_lft 60 preferred_lft 60 nodad proto 99 dev d0",
		"-4 addr del 239.1.1.1/32 brd + valid_lft 100 preferred_lft 50 autojoin proto kernel_ra dev d0",
		"-4 addr del 0.0.0.0/24 brd - label foo scope 255 preference 7 valid_lft forever preferred_lft forever dev d0",
		"-4 addr add 192.0.2.1/32 brd - scope host preference 7 valid_lft 60 preferred_lft 60 proto 99 dev d0",
		"-4 addr add 192.0.2.0/31 brd - scope 255 metric 100 valid_lft 100 preferred_lft 50 proto 99 dev d0",
		"-4 addr add 192.0.2.0/31 bro 192.0.2.127 metric 4294967295 valid_lft forever preferred_lft forever noprefixroute proto 99 dev d0",
		"-4 addr add 192.0.2.1/0 brd + label d0:1 scope host metric 0 noprefixroute proto 255 dev d0",
		"-4 addr add 192.0.2.1 broadcast 192.0.2.255 scope link metric 0 dev d0",
		"-4 addr add local 192.0.2.1/24 bro 192.0.2.127 scope host metric 100 preferred_lft 0 proto unspec dev d0",
		"-4 addr add 127.0.0.2/8 brd - scope host metric 0 valid_lft 100 preferred_lft 50 proto kernel_ra dev d0",
		"-4 addr add 239.1.1.1/32 brd - scope 255 metric 100 valid_lft forever preferred_lft forever proto kernel_ra dev d0",
		"-4 addr add 192.0.2.1/24 scope link metric 4294967295 preferred_lft 0 nodad proto unspec dev d0",
		"-4 addr add 192.0.2.1/32 scope 255 preferred_lft 0 proto 255 dev d0",
		"-4 addr add local 192.0.2.1/24 scope global metric 4294967295 proto kernel_ra dev d0",
		"-4 addr add 192.0.2.0/31 priority 5 preferred_lft 0 dev d0",
		"-4 addr add 192.0.2.0/31 label d0:1 preference 7 proto kernel_ra dev d0",
		"-4 addr add 192.0.2.1/0 priority 5 valid_lft forever preferred_lft forever dev d0",
		"-4 addr add 192.0.2.1 metric 4294967295 proto 99 dev d0",
		"-4 addr add 192.0.2.1 preference 7 proto 255 dev d0",
		"-4 addr add 127.0.0.2/8 priority 5 preferred_lft 0 proto unspec dev d0",
		"-4 addr add 127.0.0.2/8 preference 7 dev d0",
		"-4 addr add 0.0.0.0/24 metric 0 nodad proto 99 dev d0",
		"-4 addr add 192.0.2.1/24 valid_lft 60 preferred_lft 60 dev d0",
		"-4 addr add local 192.0.2.1/24 label foo proto 255 dev d0",
		"-4 addr add 239.1.1.1/32 proto 255 dev d0",
		"-4 addr add 192.0.2.1/24 label d0:abcdefghijkl metric 100 dev d0",
		"-4 addr change 192.0.2.1/0 label d0:abcdefghijkl scope link priority 5 preferred_lft 0 dev d0",
		"-4 addr change 192.0.2.0/31 peer 198.51.100.1/32 bro 192.0.2.127 scope 255 metric 0 valid_lft 100 preferred_lft 50 nodad proto kernel_ra dev d0",
		"-4 addr del local 192.0.2.1/24 bro 192.0.2.127 label foo scope global preference 7 valid_lft 60 preferred_lft 60 noprefixroute proto 99 dev d0",
		"-4 addr add 192.0.2.1/24 peer 198.51.100.1/32 bro 192.0.2.127 label foo metric 4294967295 valid_lft 100 preferred_lft 50 proto 255 dev d0",
		"-4 addr change 192.0.2.0/31 peer 198.51.100.1/32 broadcast 192.0.2.255 scope 255 metric 4294967295 valid_lft forever preferred_lft forever proto unspec dev d0",
		"-4 addr replace 127.0.0.2/8 valid_lft forever preferred_lft forever nodad proto kernel_ra dev d0",
		"-4 addr replace 192.0.2.1/32 broadcast 192.0.2.255 label d0:abcdefghijkl scope global preference 7 preferred_lft 0 noprefixroute proto 99 dev d0",
		"-4 addr del 192.0.2.0/31 bro 192.0.2.127 label d0:abcdefghijkl scope host preferred_lft 0 noprefixroute dev d0",
		"-4 addr del 0.0.0.0/24 remote 198.51.100.0/24 label d0:abcdefghijkl preference 7 valid_lft 100 preferred_lft 50 proto unspec dev d0",
		"-4 addr del 239.1.1.1/32 peer 198.51.100.1/32 broadcast 192.0.2.255 label d0:1 scope host metric 0 valid_lft 100 preferred_lft 50 nodad proto unspec dev d0",
		"-4 addr replace 192.0.2.1/24 brd - label d0:abcdefghijkl scope global metric 0 valid_lft forever preferred_lft forever nodad dev d0",
		"-4 addr del 239.1.1.1/32 peer 198.51.100.1/32 label d0:1 priority 5 valid_lft forever preferred_lft forever proto 99 dev d0",
		"-4 addr del 192.0.2.1/24 brd - label foo scope link metric 4294967295 preferred_lft 0 noprefixroute proto unspec dev d0",
		"-4 addr change 192.0.2.1 brd + scope 255 metric 100 valid_lft 100 preferred_lft 50 noprefixroute proto unspec dev d0",
		"-4 addr add 192.0.2.1/32 peer 198.51.100.1/32 brd + label d0:1 scope 255 priority 5 valid_lft 100 preferred_lft 50 nodad proto 255 dev d0",
		"-4 addr change 239.1.1.1/32 remote 198.51.100.0/24 brd - scope link metric 4294967295 valid_lft 100 preferred_lft 50 nodad dev d0",
		"-4 addr replace 192.0.2.1/0 remote 198.51.100.0/24 bro 192.0.2.127 label d0:1 scope link preference 7 valid_lft 100 preferred_lft 50 noprefixroute proto 255 dev d0",
		"-4 addr replace 0.0.0.0/24 peer 198.51.100.1/32 label foo scope link metric 100 valid_lft 60 preferred_lft 60 proto 255 dev d0",
		"-4 addr add 127.0.0.2/8 label d0:abcdefghijkl scope 255 metric 100 preferred_lft 0 noprefixroute proto kernel_ra dev d0",
		"-4 addr change 192.0.2.0/31 peer 198.51.100.1/32 bro 192.0.2.127 label foo scope host metric 4294967295 valid_lft 100 preferred_lft 50 nodad proto 99 dev d0",
		"-4 addr del 239.1.1.1/32 remote 198.51.100.0/24 label d0:abcdefghijkl scope link dev d0",
		"-4 addr del 127.0.0.2/8 peer 198.51.100.1/32 bro 192.0.2.127 label d0:1 scope global preference 7 preferred_lft 0 nodad proto kernel_ra dev d0",
		"-4 addr change 127.0.0.2/8 remote 198.51.100.0/24 scope host metric 0 dev d0",
		"-4 addr del 127.0.0.2/8 peer 198.51.100.1/32 bro 192.0.2.127 label foo scope 255 valid_lft forever preferred_lft forever dev d0",
		"-4 addr change 192.0.2.1 remote 198.51.100.0/24 broadcast 192.0.2.255 label foo scope link priority 5 preferred_lft 0 proto unspec dev d0",
		"-4 addr replace 192.0.2.1/24 remote 198.51.100.0/24 brd - label foo scope host preference 7 valid_lft 60 preferred_lft 60 nodad proto 99 dev d0",
		"-4 addr add 192.0.2.1/32 bro 192.0.2.127 label d0:1 metric 4294967295 nodad proto 255 dev d0",
		"-4 addr del 192.0.2.1/32 scope global priority 5 valid_lft 100 preferred_lft 50 nodad proto 99 dev d0",
		"-4 addr replace 192.0.2.1 brd + label d0:abcdefghijkl preference 7 valid_lft 100 preferred_lft 50 nodad proto unspec dev d0",
		"-4 addr change 192.0.2.1 peer 198.51.100.1/32 brd + label foo scope global priority 5 preferred_lft 0 nodad dev d0",
		"-4 addr add 192.0.2.1/32 broadcast 192.0.2.255 label foo valid_lft 60 preferred_lft 60 noprefixroute dev d0",
		"-4 addr replace 127.0.0.2/8 remote 198.51.100.0/24 brd - label d0:1 scope host metric 0 nodad proto kernel_ra dev d0",
		"-4 addr replace local 192.0.2.1/24 remote 198.51.100.0/24 brd - scope global preference 7 nodad proto kernel_ra dev d0",
		"-4 addr replace 192.0.2.1/32 remote 198.51.100.0/24 bro 192.0.2.127 label d0:1 scope global preference 7 valid_lft forever preferred_lft forever proto 255 dev d0",
		"-4 addr add 192.0.2.1 broadcast 192.0.2.255 label foo scope link metric 4294967295 valid_lft 60 preferred_lft 60 proto unspec dev d0",
		"-4 addr del local 192.0.2.1/24 remote 198.51.100.0/24 broadcast 192.0.2.255 scope host preference 7 valid_lft 60 preferred_lft 60 proto 255 dev d0",
		"-4 addr replace 0.0.0.0/24 peer 198.51.100.1/32 label d0:1 scope host metric 0 nodad proto kernel_ra dev d0",
		"-6 addr add 2001:db8:1::1/128 metric 0 preferred_lft 0 proto unspec dev d0",
		"-6 addr add 2001:db8:1::1/0 metric 4294967295 valid_lft 60 preferred_lft 60 proto 255 dev d0",
		"-6 addr add fe80::1/64 priority 5 valid_lft 60 preferred_lft 60 home proto 255 dev d0",
		"-6 addr add 2001:db8:1::1/128 peer 2001:db8:9::1/128 broadcast 2001:db8:1::ff label d0:1 scope link metric 100 valid_lft 100 preferred_lft 50 nodad proto kernel_ra dev d0",
		"-6 addr replace 2001:db8:1::1/128 peer 2001:db8:9::1/128 broadcast 2001:db8:1::ff label d0:1 scope link metric 100 valid_lft 100 preferred_lft 50 nodad proto kernel_ra dev d0",
		"-6 addr change 2001:db8:1::1/0 peer 2001:db8:9::/64 metric 0 valid_lft forever preferred_lft forever optimistic proto 99 dev d0",
		"-6 addr del 2001:db8:1::1 metric 4294967295 preferred_lft 0 nodad optimistic proto unspec dev d0",
		"-6 addr add ff0e::1:1/128 preference 7 mngtmpaddr dev d0",
		"-6 addr add ::/64 noprefixroute dev d0",
		"-6 addr del 2001:db8:1::1/64 label d0:1 preference 7 preferred_lft 0 optimistic proto kernel_ra dev d0",
		"-6 addr del 2001:db8:1::1/0 peer 2001:db8:9::1/128 priority 5 valid_lft 100 preferred_lft 50 nodad optimistic dev d0",
		"-6 addr add 2001:db8:1::1/0 peer 2001:db8:9::/64 label d0:1 metric 0 valid_lft forever preferred_lft forever optimistic proto 99 dev d0",
		"-6 addr add 2001:db8:1::1 broadcast 2001:db8:1::ff scope link metric 4294967295 preferred_lft 0 nodad optimistic proto unspec dev d0",
		"-6 addr add fe80::1/64 label d0:1 scope link priority 5 valid_lft 60 preferred_lft 60 home proto 255 dev d0",
		"-6 addr add ff0e::1:1/128 preference 7 valid_lft 100 preferred_lft 50 mngtmpaddr proto kernel_ra dev d0",
		"-6 addr add ::/64 metric 100 valid_lft forever preferred_lft forever noprefixroute proto unspec dev d0",
		"-6 addr replace 2001:db8:1::1/128 metric 0 preferred_lft 0 nodad proto 255 dev d0",
		"-6 addr replace 2001:db8:1::1/0 broadcast 2001:db8:1::ff scope link optimistic dev d0",
		"-6 addr replace 2001:db8:1::1 peer 2001:db8:9::/64 label d0:1 priority 5 nodad optimistic proto kernel_ra dev d0",
		"-6 addr replace fe80::1/64 peer 2001:db8:9::1/128 broadcast 2001:db8:1::ff preference 7 valid_lft forever preferred_lft forever home dev d0",
		"-6 addr replace ff0e::1:1/128 peer 2001:db8:9::1/128 broadcast 2001:db8:1::ff label d0:1 scope link metric 0 noprefixroute proto unspec dev d0",
		"-6 addr replace ::/64 peer 2001:db8:9::1/128 broadcast 2001:db8:1::ff label d0:1 scope link preferred_lft 0 mngtmpaddr proto 99 dev d0",
		"-6 addr change 2001:db8:1::1/64 peer 2001:db8:9::/64 broadcast 2001:db8:1::ff scope link priority 5 valid_lft 100 preferred_lft 50 proto unspec dev d0",
		"-6 addr change 2001:db8:1::1/0 peer 2001:db8:9::1/128 metric 100 preferred_lft 0 proto 255 dev d0",
		"-6 addr change 2001:db8:1::1 peer 2001:db8:9::1/128 valid_lft forever preferred_lft forever nodad proto kernel_ra dev d0",
		"-6 addr change fe80::1/64 peer 2001:db8:9::/64 valid_lft 60 preferred_lft 60 noprefixroute dev d0",
		"-6 addr change ff0e::1:1/128 peer 2001:db8:9::/64 metric 100 preferred_lft 0 home proto 99 dev d0",
		"-6 addr change ::/64 peer 2001:db8:9::/64 preference 7 nodad proto 255 dev d0",
		"-6 addr del 2001:db8:1::1 metric 100 valid_lft 60 preferred_lft 60 mngtmpaddr dev d0",
		"-6 addr del fe80::1/64 metric 0 proto 99 dev d0",
		"-6 addr del ff0e::1:1/128 metric 4294967295 valid_lft forever preferred_lft forever proto kernel_ra dev d0",
		"-6 addr del ::/64 metric 0 valid_lft 100 preferred_lft 50 home proto kernel_ra dev d0",
		"-6 addr replace 2001:db8:1::1/64 metric 100 nodad optimistic proto 255 dev d0",
		"-6 addr change 2001:db8:1::1/64 metric 0 valid_lft forever preferred_lft forever mngtmpaddr dev d0",
		"-6 addr replace 2001:db8:1::1 valid_lft 100 preferred_lft 50 proto 99 dev d0",
		"-6 addr change 2001:db8:1::1/128 peer 2001:db8:9::1/128 priority 5 valid_lft 60 preferred_lft 60 optimistic proto 99 dev d0",
		"-6 addr change 2001:db8:1::1/128 preference 7 valid_lft forever preferred_lft forever nodad optimistic proto 99 dev d0",
		"-6 addr del 2001:db8:1::1/64 metric 4294967295 valid_lft 100 preferred_lft 50 nodad proto unspec dev d0",
		"-6 addr del 2001:db8:1::1/64 metric 4294967295 valid_lft 100 preferred_lft 50 noprefixroute proto 255 dev d0",
		"-6 addr add 2001:db8:1::1/0 peer 2001:db8:9::/64 metric 4294967295 mngtmpaddr proto kernel_ra dev d0",
		"-6 addr add 2001:db8:1::1 metric 0 valid_lft 60 preferred_lft 60 nodad optimistic proto kernel_ra dev d0",
		"-6 addr add 2001:db8:1::1 scope link preference 7 home proto unspec dev d0",
		"-6 addr add fe80::1/64 metric 100 valid_lft 100 preferred_lft 50 optimistic proto unspec dev d0",
		"-6 addr add ff0e::1:1/128 valid_lft 60 preferred_lft 60 nodad dev d0",
		"-6 addr add ff0e::1:1/128 priority 5 valid_lft forever preferred_lft forever autojoin proto 255 dev d0",
		"-6 addr add ::/64 metric 4294967295 valid_lft 60 preferred_lft 60 dev d0",
		"-6 addr add ::/64 priority 5 preferred_lft 0 noprefixroute dev d0",
		"-6 addr add 2001:db8:1::1/64 home proto unspec dev d0",
		"-6 addr add 2001:db8:1::1/128 label d0:1 preference 7 proto unspec dev d0",
		"-6 addr add 2001:db8:1::1/128 metric 4294967295 home dev d0",
		"-6 addr add 2001:db8:1::1/128 priority 5 mngtmpaddr proto unspec dev d0",
		"-6 addr add 2001:db8:1::1/128 preference 7 noprefixroute proto kernel_ra dev d0",
		"-6 addr add 2001:db8:1::1/0 priority 5 nodad proto 99 dev d0",
		"-6 addr add 2001:db8:1::1/0 home dev d0",
		"-6 addr add 2001:db8:1::1/0 noprefixroute proto 99 dev d0",
		"-6 addr add 2001:db8:1::1 metric 4294967295 optimistic proto 255 dev d0",
		"-6 addr add fe80::1/64 mngtmpaddr proto 255 dev d0",
		"-6 addr add ff0e::1:1/128 optimistic dev d0",
		"-6 addr add 2001:db8:1::1/64 broadcast 2001:db8:1::ff valid_lft 60 preferred_lft 60 dev d0",
		"-6 addr change 2001:db8:1::1/64 broadcast 2001:db8:1::ff label d0:1 priority 5 preferred_lft 0 dev d0",
		"-6 addr change ::/64 peer 2001:db8:9::1/128 scope link metric 0 valid_lft 100 preferred_lft 50 mngtmpaddr proto kernel_ra dev d0",
		"-6 addr del 2001:db8:1::1/128 label d0:1 scope link preference 7 valid_lft 60 preferred_lft 60 mngtmpaddr proto 99 dev d0",
		"-6 addr add 2001:db8:1::1/0 peer 2001:db8:9::1/128 label d0:1 metric 4294967295 valid_lft 100 preferred_lft 50 proto 255 dev d0",
		"-6 addr add ::/64 peer 2001:db8:9::1/128 broadcast 2001:db8:1::ff metric 100 valid_lft 60 preferred_lft 60 optimistic proto 255 dev d0",
		"-6 addr change 2001:db8:1::1 label d0:1 scope link metric 4294967295 valid_lft 60 preferred_lft 60 nodad optimistic dev d0",
		"-6 addr add 2001:db8:1::1/64 broadcast 2001:db8:1::ff metric 0 valid_lft 100 preferred_lft 50 mngtmpaddr proto kernel_ra dev d0",
		"-6 addr change ff0e::1:1/128 peer 2001:db8:9::/64 label d0:1 scope link priority 5 preferred_lft 0 mngtmpaddr proto 255 dev d0",
		"-6 addr change 2001:db8:1::1/0 label d0:1 priority 5 preferred_lft 0 nodad dev d0",
		"-6 addr change fe80::1/64 scope link metric 100 preferred_lft 0 nodad optimistic proto kernel_ra dev d0",
		"-6 addr replace ff0e::1:1/128 peer 2001:db8:9::1/128 label d0:1 valid_lft forever preferred_lft forever nodad optimistic proto unspec dev d0",
		"-6 addr change 2001:db8:1::1/64 broadcast 2001:db8:1::ff label d0:1 metric 4294967295 valid_lft 60 preferred_lft 60 home dev d0",
		"-6 addr add 2001:db8:1::1/128 broadcast 2001:db8:1::ff scope link priority 5 valid_lft forever preferred_lft forever home proto unspec dev d0",
		"-6 addr change ff0e::1:1/128 broadcast 2001:db8:1::ff scope link metric 100 valid_lft forever preferred_lft forever optimistic proto 255 dev d0",
		"-6 addr change 2001:db8:1::1/128 peer 2001:db8:9::1/128 label d0:1 preference 7 preferred_lft 0 nodad optimistic dev d0",
		"-6 addr del ::/64 peer 2001:db8:9::/64 metric 100 valid_lft forever preferred_lft forever noprefixroute proto 255 dev d0",
		"-6 addr del 2001:db8:1::1 peer 2001:db8:9::/64 broadcast 2001:db8:1::ff label d0:1 scope link preference 7 preferred_lft 0 nodad optimistic proto kernel_ra dev d0",
		"-6 addr change 2001:db8:1::1/64 label d0:1 metric 0 valid_lft 60 preferred_lft 60 optimistic proto kernel_ra dev d0",
		"-6 addr del ff0e::1:1/128 peer 2001:db8:9::/64 broadcast 2001:db8:1::ff label d0:1 scope link metric 100 mngtmpaddr proto kernel_ra dev d0",
		"-6 addr replace 2001:db8:1::1/0 scope link home proto 255 dev d0",
		"-6 addr add 2001:db8:1::1 peer 2001:db8:9::/64 broadcast 2001:db8:1::ff label d0:1 scope link metric 4294967295 valid_lft 60 preferred_lft 60 nodad proto 99 dev d0",
		"-6 addr replace 2001:db8:1::1/128 peer 2001:db8:9::1/128 broadcast 2001:db8:1::ff label d0:1 metric 4294967295 valid_lft 60 preferred_lft 60 optimistic proto unspec dev d0",
		"-6 addr del 2001:db8:1::1 peer 2001:db8:9::/64 label d0:1 scope link preference 7 nodad optimistic proto 99 dev d0",
		"-6 addr replace 2001:db8:1::1/128 peer 2001:db8:9::1/128 broadcast 2001:db8:1::ff label d0:1 metric 0 valid_lft 100 preferred_lft 50 nodad proto kernel_ra dev d0",
		"-6 addr add 2001:db8:1::1/0 peer 2001:db8:9::1/128 label d0:1 priority 5 preferred_lft 0 nodad optimistic proto 99 dev d0",
		"-6 addr replace ::/64 broadcast 2001:db8:1::ff valid_lft 60 preferred_lft 60 nodad optimistic proto kernel_ra dev d0",
		"-6 addr del 2001:db8:1::1/0 peer 2001:db8:9::/64 broadcast 2001:db8:1::ff scope link nodad proto unspec dev d0",
		"-6 addr add ff0e::1:1/128 peer 2001:db8:9::/64 broadcast 2001:db8:1::ff label d0:1 scope link priority 5 valid_lft forever preferred_lft forever noprefixroute dev d0",
		"-6 addr del ::/64 scope link metric 4294967295 valid_lft 100 preferred_lft 50 noprefixroute dev d0",
		"-6 addr replace ff0e::1:1/128 peer 2001:db8:9::/64 preference 7 preferred_lft 0 autojoin proto 99 dev d0",
		"-6 addr del 2001:db8:1::1 peer 2001:db8:9::/64 scope link metric 0 valid_lft 60 preferred_lft 60 optimistic proto unspec dev d0",
		"link add n0 mtu 1500 txqueuelen 0 link d0 type vlan id 4094",
		"link add dev n0 up mtu 1400 txqueuelen 100 address 02:00:00:00:01:01 numtxqueues 4 type ifb",
		"link add name n0 mtu 1500 txqueuelen 0 numrxqueues 4 type veth peer name p0",
		"link add n0 mtu 9000 numtxqueues 2 numrxqueues 3 type veth peer name p0 mtu 1400",
		"link add n0 link d0 type vlan id 10",
		"link add n0 link d0 type vlan protocol 802.1ad id 20",
		"link add n0 link d0 type macvlan mode bridge",
		"link add n0 link d0 type macvlan mode private",
		"link add n0 link d0 type macvlan mode passthru",
		"link add abcdefghijklmnop type dummy",
		"link add n0 type vlan id 10",
		"link add n0 type nosuch",
		"link add n0 up mtu 1400 txqueuelen 100 address 02:00:00:00:01:01 numtxqueues 4 type ifb",
		"link add dev n0 mtu 1400 txqueuelen 0 numrxqueues 4 type veth peer name p0",
		"link add dev n0 up address 02:00:00:00:01:01 numtxqueues 2 numrxqueues 3 type veth peer name p0 mtu 1400",
		"link add name n0 mtu 1500 txqueuelen 100 numtxqueues 2 numrxqueues 3 link d0 type vlan id 10",
		"link add name n0 up mtu 9000 txqueuelen 0 address 02:00:00:00:01:01 link d0 type vlan id 4094",
		"link add n0 up mtu 1500 txqueuelen 0 numtxqueues 4 link d0 type vlan protocol 802.1ad id 20",
		"link add n0 mtu 9000 numtxqueues 4 link d0 type macvlan mode bridge",
		"link add dev n0 mtu 1500 address 02:00:00:00:01:01 numrxqueues 4 link d0 type macvlan mode private",
		"link add dev n0 mtu 9000 txqueuelen 100 link d0 type macvlan mode passthru",
		"link add name n0 numtxqueues 4 type bridge",
		"link add name n0 mtu 1400 type bridge stp_state 1",
		"link add n0 up txqueuelen 100 numrxqueues 4 link d0 type vlan id 4094",
		"link add n0 mtu 1400 txqueuelen 0 numtxqueues 2 numrxqueues 3 type veth peer name p0 mtu 1400",
		"link add dev n0 txqueuelen 0 numtxqueues 4 type ifb",
		"link add name n0 mtu 9000 numrxqueues 4 link d0 type vlan protocol 802.1ad id 20",
		"link add n0 up address 02:00:00:00:01:01 type veth peer name p0",
		"link add n0 up address 02:00:00:00:01:01 link d0 type vlan id 10",
		"link add n0 up txqueuelen 100 link d0 type macvlan mode private",
		"link add n0 up address 02:00:00:00:01:01 numtxqueues 4 link d0 type macvlan mode passthru",
		"link add n0 up mtu 1400 txqueuelen 100 address 02:00:00:00:01:01 type bridge",
		"link add n0 up txqueuelen 100 address 02:00:00:00:01:01 numtxqueues 4 type bridge stp_state 1",
		"link add dev n0 up mtu 1400 txqueuelen 100 address 02:00:00:00:01:01 numtxqueues 4 type dummy",
		"link add dev n0 mtu 1400 txqueuelen 0 numtxqueues 4 link d0 type vlan id 10",
		"link add dev n0 mtu 1400 numtxqueues 4 link d0 type vlan id 4094",
		"link add dev n0 txqueuelen 100 address 02:00:00:00:01:01 link d0 type vlan protocol 802.1ad id 20",
		"link add dev n0 up txqueuelen 100 address 02:00:00:00:01:01 link d0 type macvlan mode bridge",
		"link add dev n0 mtu 1500 txqueuelen 0 type bridge",
		"link add dev n0 mtu 1500 txqueuelen 0 numrxqueues 4 type bridge stp_state 1",
		"link add name n0 mtu 1500 txqueuelen 0 numrxqueues 4 type dummy",
		"link add name n0 mtu 1500 type ifb",
		"link add name n0 mtu 1500 txqueuelen 100 numtxqueues 4 type veth peer name p0",
		"link add name n0 mtu 1500 txqueuelen 100 type veth peer name p0 mtu 1400",
		"link add name n0 mtu 1400 txqueuelen 0 numrxqueues 4 link d0 type macvlan mode bridge",
		"link add name n0 mtu 1400 txqueuelen 0 numtxqueues 4 link d0 type macvlan mode private",
		"link add name n0 mtu 1400 txqueuelen 0 numrxqueues 4 link d0 type macvlan mode passthru",
		"link add n0 mtu 9000 numtxqueues 2 numrxqueues 3 type dummy",
		"link add n0 mtu 1400 numtxqueues 2 numrxqueues 3 link d0 type vlan protocol 802.1ad id 20",
		"link add n0 mtu 1500 numtxqueues 2 numrxqueues 3 link d0 type vlan id 4094",
		"link add n0 mtu 1500 numtxqueues 2 numrxqueues 3 link d0 type macvlan mode bridge",
		"link add n0 mtu 1500 numtxqueues 2 numrxqueues 3 link d0 type macvlan mode passthru",
		"link add n0 mtu 9000 numrxqueues 4 type ifb",
		"link add n0 mtu 9000 numtxqueues 2 numrxqueues 3 type veth peer name p0",
		"link add n0 mtu 9000 numtxqueues 4 type veth peer name p0 mtu 1400",
		"link add n0 mtu 9000 numrxqueues 4 link d0 type vlan id 10",
		"link add n0 mtu 9000 numtxqueues 2 numrxqueues 3 link d0 type macvlan mode private",
		"link add n0 mtu 9000 numrxqueues 4 type bridge",
		"link add n0 mtu 9000 numtxqueues 2 numrxqueues 3 type bridge stp_state 1",
		"link add n0 numrxqueues 4 type veth peer name p0 mtu 1400",
		"link add n0 numtxqueues 2 numrxqueues 3 type ifb",
		"link add n0 numtxqueues 2 numrxqueues 3 type bridge",
		"link add dev n0 up mtu 1400 txqueuelen 0 address 02:00:00:00:01:01 link d0 type macvlan mode private",
		"link add n0 mtu 9000 type veth peer name p0",
		"link add dev n0 up mtu 1500 txqueuelen 100 type bridge stp_state 1",
		"link add n0 up address 02:00:00:00:01:01 numtxqueues 4 type bridge stp_state 1",
		"link add name n0 address 02:00:00:00:01:01 link d0 type macvlan mode private",
		"link add dev n0 up mtu 1500 txqueuelen 100 numtxqueues 2 numrxqueues 3 link d0 type vlan id 10",
		"link add name n0 mtu 1400 txqueuelen 100 numtxqueues 2 numrxqueues 3 link d0 type macvlan mode private",
		"link add name n0 mtu 9000 txqueuelen 100 numtxqueues 2 numrxqueues 3 type veth peer name p0 mtu 1400",
		"link add n0 mtu 1500 txqueuelen 0 numtxqueues 2 numrxqueues 3 link d0 type macvlan mode bridge",
		"link add name n0 address 02:00:00:00:01:01 numtxqueues 4 link d0 type vlan protocol 802.1ad id 20",
		"link add dev n0 up mtu 1400 numtxqueues 4 link d0 type macvlan mode passthru",
		"link add name n0 up mtu 9000 address 02:00:00:00:01:01 numtxqueues 2 numrxqueues 3 type veth peer name p0 mtu 1400",
		"link add dev n0 up mtu 1400 txqueuelen 0 type bridge",
		"link add n0 mtu 1500 txqueuelen 0 numtxqueues 4 type bridge",
		"link add n0 up mtu 1500 txqueuelen 0 address 02:00:00:00:01:01 numrxqueues 4 type ifb",
		"link add n0 up mtu 9000 address 02:00:00:00:01:01 numrxqueues 4 link d0 type vlan protocol 802.1ad id 20",
		"link add n0 mtu 1400 address 02:00:00:00:01:01 link d0 type vlan id 10",
		"link add n0 mtu 9000 type bridge stp_state 1",
		"link add n0 mtu 1400 txqueuelen 100 address 02:00:00:00:01:01 numtxqueues 2 numrxqueues 3 link d0 type macvlan mode bridge",
		"link add dev n0 up mtu 9000 address 02:00:00:00:01:01 link d0 type macvlan mode bridge",
		"link add name n0 up mtu 1500 txqueuelen 100 address 02:00:00:00:01:01 type bridge stp_state 1",
		"link add name n0 mtu 1400 txqueuelen 0 address 02:00:00:00:01:01 numtxqueues 2 numrxqueues 3 type dummy",
		"link add n0 up mtu 1400 txqueuelen 0 address 02:00:00:00:01:01 numtxqueues 2 numrxqueues 3 type bridge stp_state 1",
		"link add dev n0 up mtu 1500 txqueuelen 100 numtxqueues 4 link d0 type macvlan mode bridge",
		"link add n0 up mtu 1500 txqueuelen 0 numrxqueues 4 type bridge",
		"link add dev n0 mtu 9000 address 02:00:00:00:01:01 numtxqueues 4 type veth peer name p0",
		"link add n0 txqueuelen 0 type veth peer name p0",
		"link add dev n0 up mtu 1400 link d0 type macvlan mode passthru",
		"link add dev n0 up mtu 1400 txqueuelen 0 address 02:00:00:00:01:01 type bridge stp_state 1",
		"link add n0 up mtu 9000 txqueuelen 100 address 02:00:00:00:01:01 type veth peer name p0",
		"link add n0 up mtu 1500 txqueuelen 0 address 02:00:00:00:01:01 numtxqueues 4 link d0 type vlan id 4094",
		"link add name n0 up mtu 1400 txqueuelen 100 address 02:00:00:00:01:01 numrxqueues 4 type veth peer name p0 mtu 1400",
		"link add n0 address 02:00:00:00:01:01 numtxqueues 4 type veth peer name p0",
		"link add name n0 txqueuelen 100 address 02:00:00:00:01:01 numrxqueues 4 link d0 type vlan id 4094",
		"link add name n0 mtu 1400 txqueuelen 0 numrxqueues 4 type veth peer name p0 mtu 1400",
		"link add n0 up mtu 9000 txqueuelen 0 address 02:00:00:00:01:01 numrxqueues 4 link d0 type macvlan mode passthru",
		"link add n0 txqueuelen 100 address 02:00:00:00:01:01 numtxqueues 2 numrxqueues 3 type veth peer name p0",
		"link add dev n0 mtu 1400 txqueuelen 100 address 02:00:00:00:01:01 numtxqueues 2 numrxqueues 3 type bridge",
		"link add dev n0 up mtu 9000 txqueuelen 0 address 02:00:00:00:01:01 link d0 type macvlan mode bridge",
		"-6 addr add nodad 2001:db8::1/64 dev d0",
		"addr add 2001:db8::1/64 dev d0 nodad",
		"addr add 192.0.2.1/24 dev d0 pref 100",
		"addr add 192.0.2.1/24 dev d0 preferred_lft 100 valid_lft 200",
		"-4 addr add 192.0.2.1/24 brd + dev d0",
		"addr add any dev d0",
		"-4 addr add default dev d0",
		"addr change 192.0.2.1/24 dev d0 scope host label d0:x",
		"addr replace 192.0.2.1/24 dev d0 broadcast 192.0.2.254",
		"addr replace 192.0.2.1/24 dev d0 noprefixroute",
		"-6 addr add 2001:db8::1/64 anycast 2001:db8::2 dev d0 nodad",
		"-6 addr add 2001:db8::1/64 dev d0 label d0:x scope host nodad",
		"link set dev d0 mtu -1 mtu 1400",
		"link set dev d0 txqlen -1 txqlen 50",
		"link add link d0 name v13 type vlan id 13 ingress-qos-map 7:1",
		"link add link d0 name v12 type vlan id 12 egress-qos-map 1:9",
		"link set dev d0 group 2147483647",
		"link set mv0 type macvlan macaddr set 02:00:00:00:00:00 02:00:00:00:00:01 02:00:00:00:00:02 02:00:00:00:00:03 02:00:00:00:00:04 02:00:00:00:00:05 02:00:00:00:00:06 02:00:00:00:00:07 02:00:00:00:00:08 02:00:00:00:00:09 02:00:00:00:00:0a 02:00:00:00:00:0b 02:00:00:00:00:0c 02:00:00:00:00:0d 02:00:00:00:00:0e 02:00:00:00:00:0f 02:00:00:00:00:10 02:00:00:00:00:11 02:00:00:00:00:12 02:00:00:00:00:13 02:00:00:00:00:14 02:00:00:00:00:15 02:00:00:00:00:16 02:00:00:00:00:17 02:00:00:00:00:18 02:00:00:00:00:19 02:00:00:00:00:1a 02:00:00:00:00:1b 02:00:00:00:00:1c 02:00:00:00:00:1d 02:00:00:00:00:1e 02:00:00:00:00:1f 02:00:00:00:00:20 02:00:00:00:00:21 02:00:00:00:00:22 02:00:00:00:00:23 02:00:00:00:00:24 02:00:00:00:00:25 02:00:00:00:00:26 02:00:00:00:00:27 02:00:00:00:00:28 02:00:00:00:00:29 02:00:00:00:00:2a 02:00:00:00:00:2b 02:00:00:00:00:2c 02:00:00:00:00:2d 02:00:00:00:00:2e 02:00:00:00:00:2f 02:00:00:00:00:30 02:00:00:00:00:31 02:00:00:00:00:32 02:00:00:00:00:33 02:00:00:00:00:34 02:00:00:00:00:35 02:00:00:00:00:36 02:00:00:00:00:37 02:00:00:00:00:38 02:00:00:00:00:39 02:00:00:00:00:3a 02:00:00:00:00:3b 02:00:00:00:00:3c 02:00:00:00:00:3d 02:00:00:00:00:3e 02:00:00:00:00:3f 02:00:00:00:00:40 02:00:00:00:00:41 02:00:00:00:00:42 02:00:00:00:00:43 02:00:00:00:00:44 02:00:00:00:00:45",
		"link add d1 address 00:11:22:33:44:55:66 type dummy",
		"link set dev d0 broadcast ff:ff:ff:ff:ff:ff:ff",
		"link property add dev d0",
		"link property add dev d0 altname a1 altname d0",
		"link property add dev d0 altname ..",
		"link property add dev d0 altname a/b",
		"link set dev d0",
		"link set dev d0 nomaster xdp off",
		"link set dev d0 nomaster addrgenmode random xdpgeneric none",
		"link set dev d0 vrf v0 xdp off",
		"link set dev d0 nomaster carrier off",
		"link set dev d0 carrier on xdpgeneric none",
		"link set dev d0 addrgenmode random xdpdrv off",
		"link set dev d0 addrgenmode random carrier on xdpdrv off",
		"link set dev d0 vrf v0 addrgenmode random carrier on xdpdrv off",
		"link set dev d0 vrf v0 addrgenmode eui64 carrier off",
		"link set dev d0 addrgenmode eui64 xdpdrv off",
		"link set dev d0 addrgenmode eui64 carrier on xdpgeneric none",
		"link set dev m0 protodown off protodown_reason 0 off",
		"link set dev m0 protodown_reason 31 on",
		"link set dev m0 protodown_reason 0 on up",
		"link set dev m0 protodown_reason 0 off",
		"link set dev m0 protodown on up",
		"link set dev m0 protodown on protodown_reason 0 on",
		"link set dev m0 protodown on protodown_reason 0 off up",
		"link set dev m0 protodown off",
		"link set dev m0 protodown off protodown_reason 31 on",
		"link set dev m0 protodown on protodown_reason 0 off",
		"link set dev m0 protodown off protodown_reason 0 off up",
		"link property add altname alt0 dev d0",
		"link property del altname alternate-name-0 d0",
		"link property add altname alt1 altname alt2 dev d0",
		"link property add altname a/b dev d0",
		"link property add altname alternate-name-0 d0",
		"link property add altname bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb dev d0",
		"link property del altname alternate-name-0 dev d0",
		"link property del altname bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb d0",
		"link property del altname alt1 altname alt2 d0",
		"link property del altname a/b d0",
		"link property del altname alt1 altname alt2 dev d0",
		"link property del altname a/b dev d0",
		"link property add altname alt1 altname alt2 d0",
		"link set dev d0 down mtu 0 txqlen 0 group default alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa addr 02:00:00:00:00:bb multicast off gso_max_segs 100 mode default",
		"link set dev d0 txq 100 allmulticast on gso_max_segs 65535",
		"link set dev d0 arp off gro_max_size 524280",
		"link set dev d0 txqlen 32768",
		"link set dev d0 mtu 1400 txqueuelen 500 group 5 alias hello address 02:00:00:00:00:aa multicast on gso_max_size 32768 mode dormant name d9",
		"link set dev d0 mtu 0 txqlen 0 group default alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa addr 02:00:00:00:00:bb multicast off gso_max_segs 100 mode default",
		"link set dev d0 mtu 65535 qlen 32767 group 2147483647 broadcast ff:ff:ff:ff:ff:fe promisc on gro_max_size 32768 state dormant name d9",
		"link set dev d0 up txqueuelen 500 group default address 02:00:00:00:00:aa allmulticast on gso_max_segs 65535 mode default name d9",
		"link set dev d0 up mtu 1400 group 2147483647 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa arp off gro_max_size 524280 mode dormant",
		"link set dev d0 up mtu 0 qlen 32767 alias hello addr 02:00:00:00:00:bb dynamic on gso_ipv4_max_size 32768 name d9",
		"link set dev d0 up mtu 65535 txqlen 0 group 5 trailers off gro_ipv4_max_size 32768 state dormant",
		"link set dev d0 down txqlen 0 group 2147483647 alias hello broadcast ff:ff:ff:ff:ff:fe gso_max_size 32768 mode default",
		"link set dev d0 down mtu 1400 qlen 32767 group default multicast on gso_max_segs 100 name d9",
		"link set dev d0 down mtu 0 group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa promisc on state dormant name d9",
		"link set dev d0 down mtu 65535 txqueuelen 500 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa addr 02:00:00:00:00:bb allmulticast on gro_max_size 32768 mode dormant",
		"link set dev d0 txq 100 group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa addr 02:00:00:00:00:bb arp off gso_max_segs 65535",
		"link set dev d0 up mtu 1400 txq 100 broadcast ff:ff:ff:ff:ff:fe multicast off mode dormant name d9",
		"link set dev d0 down mtu 0 txq 100 group 2147483647 dynamic on gso_max_size 32768 mode default",
		"link set dev d0 mtu 1400 txqlen 0 alias hello allmulticast on gso_max_segs 65535 state dormant name d9",
		"link set dev d0 group default alias hello broadcast ff:ff:ff:ff:ff:fe dynamic on gro_ipv4_max_size 32768 mode dormant name d9",
		"link set dev d0 qlen 32767 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa trailers off gro_max_size 524280 mode default",
		"link set dev d0 up mtu 1400 txqueuelen 500 group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa broadcast ff:ff:ff:ff:ff:fe gso_ipv4_max_size 32768 mode default",
		"link set dev d0 up alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa addr 02:00:00:00:00:bb multicast on gso_max_size 32768 state dormant",
		"link set dev d0 up txqueuelen 500 alias hello promisc on gso_max_segs 100",
		"link set dev d0 down group 5 alias hello multicast off gro_max_size 32768",
		"link set dev d0 down mtu 0 txqueuelen 500 broadcast ff:ff:ff:ff:ff:fe arp off gro_max_size 524280 state dormant name d9",
		"link set dev d0 down mtu 1400 group default alias hello addr 02:00:00:00:00:bb trailers off mode default name d9",
		"link set dev d0 group default promisc on gso_ipv4_max_size 32768 mode dormant",
		"link set dev d0 up mtu 1400 txqlen 0 group default address 02:00:00:00:00:aa arp off gro_max_size 32768",
		"link set dev d0 down mtu 0 group 2147483647 addr 02:00:00:00:00:bb gso_max_segs 65535 mode dormant name d9",
		"link set dev d0 down mtu 65535 txq 100 group default alias hello address 02:00:00:00:00:aa gso_ipv4_max_size 32768 state dormant",
		"link set dev d0 down mtu 1400 txqueuelen 500 group 2147483647 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa multicast off gro_ipv4_max_size 32768",
		"link set dev d0 mtu 65535 multicast on mode default",
		"link set dev d0 mtu 1400 txqlen 0 addr 02:00:00:00:00:bb promisc on gro_max_size 524280",
		"link set dev d0 mtu 1400 txqueuelen 500 group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa dynamic on gso_max_segs 100 state dormant",
		"link set dev d0 mtu 0 txqlen 0 group 2147483647 broadcast ff:ff:ff:ff:ff:fe multicast on gso_ipv4_max_size 32768",
		"link set dev d0 mtu 0 group 5 broadcast ff:ff:ff:ff:ff:fe allmulticast on gso_max_segs 100",
		"link set dev d0 mtu 0 txqueuelen 500 group 2147483647 broadcast ff:ff:ff:ff:ff:fe trailers off",
		"link set dev d0 mtu 65535 qlen 32767 group 5 multicast off gso_max_size 32768",
		"link set dev d0 mtu 65535 qlen 32767 alias hello arp off gro_ipv4_max_size 32768 mode default",
		"link set dev d0 mtu 65535 txqlen 0 dynamic on mode dormant",
		"link set dev d0 mtu 0 txq 100 multicast on gro_max_size 32768 mode default",
		"link set dev d0 mtu 0 txq 100 addr 02:00:00:00:00:bb promisc on gro_ipv4_max_size 32768 mode default",
		"link set dev d0 mtu 65535 txq 100 group 2147483647 allmulticast on gso_max_segs 100 mode dormant",
		"link set dev d0 mtu 65535 qlen 32767 broadcast ff:ff:ff:ff:ff:fe gso_max_segs 65535 mode dormant",
		"link set dev d0 mtu 65535 txq 100 group 5 alias hello gro_max_size 524280",
		"link set dev d0 qlen 32767 allmulticast on",
		"link set dev d0 txq 100 trailers off gso_max_size 32768 mode dormant",
		"link set dev d0 group default promisc on gso_max_size 32768",
		"link set dev d0 group default multicast on gro_max_size 524280",
		"link set dev d0 gso_max_segs 100",
		"link set dev d0 gro_ipv4_max_size 32768",
		"link set dev d0 multicast on gso_max_segs 65535",
		"link set dev d0 multicast on gro_ipv4_max_size 32768",
		"link set dev d0 multicast off gso_max_segs 65535 state dormant",
		"link set dev d0 multicast off gro_max_size 524280",
		"link set dev d0 multicast off gso_ipv4_max_size 32768",
		"link set dev d0 promisc on gso_max_segs 65535",
		"link set dev d0 allmulticast on gso_max_size 32768",
		"link set dev d0 allmulticast on gro_max_size 524280",
		"link set dev d0 allmulticast on gso_ipv4_max_size 32768",
		"link set dev d0 arp off",
		"link set dev d0 arp off gso_max_size 32768",
		"link set dev d0 arp off gso_max_segs 100",
		"link set dev d0 arp off gso_ipv4_max_size 32768",
		"link set dev d0 dynamic on gro_max_size 32768",
		"link set dev d0 dynamic on gso_max_segs 65535",
		"link set dev d0 trailers off gso_max_segs 100",
		"link set dev d0 trailers off gro_max_size 32768",
		"link set dev d0 up mtu 1400 group default promisc on gro_max_size 524280",
		"link set dev d0 mtu 65535 txqueuelen 500 group default alias hello addr 02:00:00:00:00:bb multicast off gro_max_size 32768 state dormant",
		"link set dev d0 down address 02:00:00:00:00:aa dynamic on gro_max_size 524280 mode dormant",
		"link set dev d0 up mtu 1400 txqlen 0 trailers off gro_max_size 32768",
		"link set dev d0 down mtu 65535 group default alias hello arp off gso_ipv4_max_size 32768 mode default",
		"link set dev d0 mtu 65535 txqueuelen 500 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa multicast on gso_max_segs 65535 mode default",
		"link set dev d0 mtu 65535 group default multicast off gro_max_size 32768 mode dormant name d9",
		"link set dev d0 up mtu 65535 group default alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa trailers off gso_max_size 32768 mode dormant name d9",
		"link set dev d0 mtu 0 txqlen 0 group default alias hello addr 02:00:00:00:00:bb multicast on gro_ipv4_max_size 32768",
		"link set dev d0 up mtu 1400 qlen 32767 group default alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa multicast on mode dormant name d9",
		"link set dev d0 mtu 1400 group default alias hello addr 02:00:00:00:00:bb arp off gro_max_size 32768 name d9",
		"link set dev d0 down mtu 65535 group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa dynamic on gso_max_segs 65535 mode default name d9",
		"link set dev d0 down mtu 65535 txqlen 0 alias hello addr 02:00:00:00:00:bb dynamic on gso_max_segs 65535 mode dormant",
		"link set dev d0 up mtu 65535 txqueuelen 500 broadcast ff:ff:ff:ff:ff:fe promisc on gso_max_segs 100",
		"link set dev d0 down mtu 1400 txqlen 0 group 5 alias hello arp off gro_max_size 32768",
		"link set dev d0 down mtu 0 txqlen 0 alias hello broadcast ff:ff:ff:ff:ff:fe allmulticast on gso_ipv4_max_size 32768",
		"link set dev d0 up group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa broadcast ff:ff:ff:ff:ff:fe multicast on gso_max_segs 100 state dormant name d9",
		"link set dev d0 qlen 32767 group 5 addr 02:00:00:00:00:bb trailers off gso_max_segs 100 mode default",
		"link set dev d0 down mtu 1400 txqueuelen 500 group 5 alias hello address 02:00:00:00:00:aa dynamic on gso_max_size 32768 mode default",
		"link set dev d0 down group default alias hello allmulticast on gso_max_size 32768 mode dormant name d9",
		"link set dev d0 down qlen 32767 group 2147483647 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa dynamic on gro_ipv4_max_size 32768 name d9",
		"link set dev d0 mtu 1400 txq 100 alias hello promisc on gso_max_segs 65535 mode dormant name d9",
		"link set dev d0 down mtu 0 qlen 32767 group default alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa multicast off gro_ipv4_max_size 32768 state dormant name d9",
		"link set dev d0 down mtu 1400 txqueuelen 500 address 02:00:00:00:00:aa arp off mode default",
		"link set dev d0 up group default alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa trailers off gro_ipv4_max_size 32768 state dormant",
		"link set dev d0 mtu 1400 txqlen 0 group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa addr 02:00:00:00:00:bb arp off gso_max_size 32768 mode default",
		"link set dev d0 txqueuelen 500 group default alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa addr 02:00:00:00:00:bb promisc on gso_ipv4_max_size 32768 mode dormant name d9",
		"link set dev d0 mtu 65535 txqlen 0 broadcast ff:ff:ff:ff:ff:fe trailers off gso_max_segs 100 name d9",
		"link set dev d0 mtu 0 txqueuelen 500 group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa arp off gro_max_size 32768 state dormant",
		"link set dev d0 group default alias hello allmulticast on gso_max_segs 100 state dormant name d9",
		"link set dev d0 up mtu 65535 qlen 32767 group default alias hello allmulticast on gro_max_size 524280 state dormant",
		"link set dev d0 down mtu 65535 txqlen 0 group 2147483647 trailers off gro_max_size 32768 mode dormant name d9",
		"link set dev d0 down mtu 0 txqlen 0 group 2147483647 alias hello broadcast ff:ff:ff:ff:ff:fe dynamic on gro_max_size 524280 mode dormant",
		"link set dev d0 down mtu 65535 group 5 alias aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa address 02:00:00:00:00:aa multicast on gso_max_segs 100",
		"link set dev d0 up mtu 0 qlen 32767 group 2147483647 alias hello address 02:00:00:00:00:aa trailers off gso_max_segs 100 mode default",
		"link set dev d0 down txqlen 0 alias hello address 02:00:00:00:00:aa allmulticast on gro_max_size 524280 state dormant",
		"link set dev d0 down mtu 65535 alias hello address 02:00:00:00:00:aa multicast off state dormant name d9",
		"link set dev d0 mtu 1400 txq 100 dynamic on gso_max_segs 65535 mode dormant",
		"link set dev d0 down mtu 0 address 02:00:00:00:00:aa allmulticast on gso_max_size 32768 name d9",
		"link set dev d0 down mtu 0 qlen 32767 addr 02:00:00:00:00:bb dynamic on gro_ipv4_max_size 32768 mode dormant name d9",
	}

	tests := []struct {
		description string
		check       func(t *testing.T, a *Allowlist)
	}{
		{
			// It loaded above, so every validation rule holds on it. Eight is
			// the measured state since goip follows the 7.2.0 pin: the netns
			// rows' NETNSA_FD (G4-T04) and the link netns rows'
			// IFLA_NET_NS_FD (NX2), accepted divergences, and no version
			// skew. The next entry is a decision, and this row makes it one
			// a test notices.
			description: "positive: the committed file loads with the eight namespace-descriptor entries alone",
			check: func(t *testing.T, a *Allowlist) {
				if len(a.Entries) != 8 {
					t.Fatalf("%d entries, want 8", len(a.Entries))
				}
				for i := range a.Entries {
					c := a.Entries[i].Command
					if a.Entries[i].Kind != KindAcceptedDivergence || !strings.HasPrefix(c, "netns ") &&
						!strings.HasPrefix(c, "-j netns ") && !strings.Contains(c, " netns ") {
						t.Errorf("entry %d is %q at %q, kind %s", i, a.Entries[i].Command, a.Entries[i].Locus, a.Entries[i].Kind)
					}
				}
			},
		},
		{
			description: "negative: none of the seven retired 7.1.0 skews is allowlisted",
			check: func(t *testing.T, a *Allowlist) {
				for _, r := range retired {
					if e, ok := a.Lookup(r.command, r.locus); ok {
						t.Errorf("%q/%q is allowlisted again (kind %s, ip_version %q)",
							r.command, r.locus, e.Kind, e.IPVersion)
					}
				}
			},
		},
		{
			description: "boundary: no entry cites de91e928, 7bd7f335 or faceb326, the commits goip now follows",
			check: func(t *testing.T, a *Allowlist) {
				for i := range a.Entries {
					for _, commit := range []string{"de91e928", "7bd7f335", "faceb326"} {
						if strings.Contains(a.Entries[i].Reason, commit) {
							t.Errorf("entry %q/%q cites %s", a.Entries[i].Command, a.Entries[i].Locus, commit)
						}
					}
				}
			},
		},
		{
			description: "boundary: every version-skew entry names the pinned release, so it expires when the pin moves",
			check: func(t *testing.T, a *Allowlist) {
				for i := range a.Entries {
					if a.Entries[i].Kind == KindVersionSkew && a.Entries[i].IPVersion != "7.2.0" {
						t.Fatalf("entry %q ip_version = %q, want the pinned 7.2.0",
							a.Entries[i].Locus, a.Entries[i].IPVersion)
					}
				}
			},
		},
		{
			// This row used to assert gated_commands was EMPTY, on the grounds
			// that a command may not be gated before its tier is built. Tier C
			// is built - nix run .#microvm-x86_64-goip-parity - and it reported
			// each name below clean on two consecutive runs whose every line
			// was identical. So the row asserts the state that measurement
			// earned rather than the state that preceded it. Emptiness was
			// never the property worth protecting; gating without evidence
			// was.
			//
			// "Clean" is not "silent", and the list stopped being uniform
			// once `neigh show dev` joined it. Many of these reported control
			// nl=0 stdout=0 with nothing suppressed at all; `-4 addr show`,
			// `neigh show`, `neigh show dev`, `neigh show proxy` and `-d
			// neigh show` reported nl=2 or more, `-6 addr show` reported
			// nl=1 on two runs of five and also carries an allow-suppressed
			// qlen locus. Which names are noisy is a sample and not a
			// property - `-6 addr show` was quiet on the first two runs and
			// noisy on the next two - so this list is deliberately not
			// partitioned into quiet and noisy names. A control-suppressed
			// locus is absorbed before Result.Findings exists, so it is not
			// a finding and does not weaken the gate; the argument is
			// spelled out in goip-parity-allowlist.json's _comment. What
			// every name here does share is zero FINDINGS.
			//
			// The list is spelled out rather than counted. A count would pass
			// for any twenty-four names, and the point of the row is which
			// twenty-four.
			//
			// The four `rule show` names are the newest, and they are the
			// quietest entries in the list: all four measured `control: nl=0
			// stdout=0` with nothing suppressed on both ungated runs, and one
			// transaction per side rather than two. That last number is the
			// interesting one - they are the only commands here whose ip side
			// opens a single socket, because ip/iprule.c has no ll_init_map
			// and needs none, FRA_IIFNAME and FRA_OIFNAME being strings on the
			// wire.
			//
			// `-s link show` is the newest name and the last one in the
			// table to gate. It was held out through every revision of this
			// row above, as the permanently-noisy command whose steady state
			// had to stay observable, and it is in now on three back-to-back
			// runs of one unmodified tree. Those runs did NOT agree, and that
			// is why they count: its control went nl=2, nl=2, nl=6 while
			// Findings stayed empty all three times, which is the only shape
			// of evidence that separates `D_control absorbed the delta` from
			// `there was no delta to absorb`. Three identical quiet runs
			// would have been the weaker result. The argument and the six
			// loci are in goip-parity-allowlist.json's _comment.
			//
			// The three newest names are the `-s` sweep's quiet rows -
			// `-s -6 addr show`, `-s route show`, `-s rule show` - gated on
			// runs 4 and 5 and quiet on all five runs, 0/0/0 then 0/0. They
			// gate on the ORDINARY bar, the identical-runs one, which is
			// worth saying beside the paragraph above: `-s link show` needed
			// disagreeing runs only because it is permanently noisy, and
			// that inversion applies to noisy rows and not to quiet ones.
			// Reading it as the new general rule would hold a quiet command
			// out forever waiting for noise it will never produce.
			//
			// This list was briefly EVERY command in the table, during the
			// interval when twenty-four was the whole of it, which made the
			// row read as if it could be `len(GatedCommands) ==
			// len(Commands())`. It still cannot, and not only because the
			// `-s` sweep took the table to twenty-nine: internal/goipparity
			// owns the table and imports this package, so reading it back
			// here is an import cycle. Spelling the names is also what makes
			// adding one a deliberate edit rather than a silently satisfied
			// count.
			description: "positive: every command a measured-clean Tier C run earned is gated",
			check: func(t *testing.T, a *Allowlist) {
				for _, c := range earned {
					if !a.IsGated(c) {
						t.Fatalf("GatedCommands = %v, want it to include %q",
							a.GatedCommands, c)
					}
				}
			},
		},
		{
			// The row above asserts what IS gated; this asserts what is
			// deliberately NOT, because GOIP_PARITY_UNGATED_CLEAN only means
			// something while something is ungated. It counts StatusWarn on
			// commands outside gated_commands
			// (internal/goipparity/compare.go:265-266, reported at :334-338),
			// so a list that grew to cover the whole table would make it
			// vacuously
			// true - green because nothing is left to warn about, which is
			// indistinguishable from green because nothing warned. That
			// happened once already, for the interval when nine commands
			// were the whole table, and goip-parity-allowlist.json's
			// _comment records it.
			//
			// `-s link show` used to be the one command held out, and this
			// row asserted its absence. It is gated now, so for one interval
			// the ungated surface was EMPTY and UNGATED_CLEAN vacuously true
			// - the second such interval, the first being when nine commands
			// were the whole table. The `-s` sweep's other five commands
			// ended it; the row below names them.
			//
			// What this row asserts is the direction that has teeth either
			// way: nothing is gated that `earned` does not record evidence
			// for. That is the failure mode once the list covers most of the
			// table - not a command sneaking out of the gate, but a command
			// sneaking INTO it by a one-line JSON edit with no measured run
			// behind it. The row above checks earned ⊆ gated; this checks
			// gated ⊆ earned, and the pair is set equality written so each
			// direction fails with its own message.
			description: "negative: nothing is gated that no measured run earned",
			check: func(t *testing.T, a *Allowlist) {
				isEarned := make(map[string]bool, len(earned))
				for _, c := range earned {
					isEarned[c] = true
				}
				for _, c := range a.GatedCommands {
					if !isEarned[c] {
						t.Fatalf("gated_commands contains %q, which `earned` does "+
							"not list; gate a command only after a Tier C run "+
							"measured it clean, and record the run alongside the "+
							"name", c)
					}
				}
			},
		},
		{
			// The row that makes GOIP_PARITY_UNGATED_CLEAN load-bearing
			// again, by asserting the ungated surface is non-empty AND
			// chosen.
			//
			// The sentinel counts StatusWarn on commands outside
			// gated_commands (internal/goipparity/compare.go:265-266,
			// reported at :334-338), so it is evidence of something only
			// while some command is outside. It has been vacuous twice - once
			// when nine commands were the whole table, once when the
			// twenty-fourth was gated - and both intervals ended the same
			// way, by a new command being compared ungated first.
			//
			// Until G0-T03 this row held out the two `-s` sweep commands
			// whose noise was unresolved. They gated there, with the two
			// netconf-dev rows, which leaves one command ungated: `addr show
			// dynamic`, whose finite valid_lft counts down between ip_a and
			// goip, so it can never gate (addr-write-path.md, "Gating").
			// That is the ungated surface now, and the reason it is out is
			// a property of the command, not of a run, so no clean run can
			// sweep it in. internal/goipparity's TestUngatedSurfaceIsNotVacuous
			// pins the set by name.
			description: "negative: addr show dynamic, whose valid_lft counts down, is deliberately NOT gated, so UNGATED_CLEAN still reads a row",
			check: func(t *testing.T, a *Allowlist) {
				heldOut := []string{
					"addr show dynamic",
				}
				for _, c := range heldOut {
					if a.IsGated(c) {
						t.Fatalf("gated_commands includes %q, which prints a "+
							"finite lifetime that counts down between ip_a and "+
							"goip, so no run can earn it; gating it also empties "+
							"the ungated surface that GOIP_PARITY_UNGATED_CLEAN "+
							"reads", c)
					}
				}
			},
		},
		{
			// A duplicate would be silently harmless - IsGated is a set lookup
			// - and that is exactly why it is worth failing on: the list is
			// read by humans deciding what to gate next, and a name appearing
			// twice makes it look like two decisions were taken.
			description: "negative: no gated command is blank or listed twice",
			check: func(t *testing.T, a *Allowlist) {
				seen := map[string]bool{}
				for _, c := range a.GatedCommands {
					if c == "" {
						t.Fatalf("gated_commands contains an empty name: %v",
							a.GatedCommands)
					}
					if seen[c] {
						t.Fatalf("gated_commands names %q twice", c)
					}
					seen[c] = true
				}
			},
		},
		{
			description: "negative: nothing in the committed file suppresses a presence divergence",
			check: func(t *testing.T, a *Allowlist) {
				for i := range a.Entries {
					e := a.Entries[i]
					if a.Suppresses(e.Command, e.Locus, DivergencePresence) {
						t.Fatalf("entry %q suppresses a presence divergence", e.Locus)
					}
				}
			},
		},
		{
			description: "negative: no committed entry is a volatile-fallback, since each one would be an open bug against D_control",
			check: func(t *testing.T, a *Allowlist) {
				for i := range a.Entries {
					if a.Entries[i].Kind == KindVolatileFallback {
						t.Fatalf("entry %q is a volatile-fallback; each is a bug report, not a resting place",
							a.Entries[i].Locus)
					}
				}
			},
		},
		{
			description: "corner: the file's _comment header survives loading, so a rewrite cannot drop it",
			check: func(t *testing.T, a *Allowlist) {
				if len(a.Comment) == 0 {
					t.Fatalf("_comment is empty; the rationale header is part of the file")
				}
			},
		},
		{
			// On a constructed document, since the committed one is empty:
			// the two de91e928 loci as the file held them at the 7.1.0 pin,
			// one per command.
			description: "corner: EntriesFor groups one locus per command under its own command",
			check: func(t *testing.T, _ *Allowlist) {
				e := func(command, locus string) Entry {
					x := okEntry()
					x.Command, x.Locus = command, locus
					return x
				}
				g, err := LoadAllowlist(doc(t, nil,
					e("neigh show", "request:RTM_GETLINK:IFLA_EXT_MASK:dump"),
					e("link show dev", "request:RTM_GETLINK:IFLA_EXT_MASK:get")))
				if err != nil {
					t.Fatalf("LoadAllowlist: %v", err)
				}
				for _, cmd := range []string{"neigh show", "link show dev"} {
					if got := len(g.EntriesFor(cmd)); got != 1 {
						t.Fatalf("EntriesFor(%q) = %d entries, want 1", cmd, got)
					}
				}
				if got := len(g.EntriesFor("no such command")); got != 0 {
					t.Fatalf("EntriesFor(unknown) = %d, want 0", got)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) { tc.check(t, a) })
	}
}
