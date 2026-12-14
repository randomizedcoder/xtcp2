//go:build goip_write

package goipparity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// FacetTnlLines' tests (ws-breadth-status.md, W8): its text and JSON
// elements over the workbench corpus's own `ip tunnel` and `ip tuntap`
// outputs, and CompareStdout over them with the faults the W8 mutants
// plant.

// tnlGolden is a tunnel or tuntap workbench row's ip.out.
func tnlGolden(t *testing.T, row string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tunobjWsDirCst, row, "ip.out"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 {
		t.Fatalf("%s: ip.out is empty, so any row using it is vacuous", row)
	}
	return string(b)
}

// The stanzas the tests name, as tnlStanzas writes them.
const (
	tnlGre1Cst = "gre1: gre/ip remote 198.51.100.2 local 192.0.2.1 ttl 32 key 5 | Drop packets out of sequence. | " +
		"Checksum in received packet is required. | Sequence packets on output. | Checksum output packets."
	tnlGre3Cst  = "gre3: gre/ip remote 239.1.1.1 local 192.0.2.1 ttl 1 key 4009820417"
	tnlIp6t1Cst = "ip6t1: ipv6/ipv6 remote 2001:db8::2 local 2001:db8::1 dev d0 encaplimit none hoplimit 1 " +
		"tclass inherit flowlabel 0x12345 (flowinfo 0x00012345) allow-localremote"
	tnlTap0Cst = "tap0: tap one_queue persist user 1000 group 100"
	tnlTun1Cst = "tun1: tun multi_queue vnet_hdr persist"
	tnlTap2Cst = "tap2: tap pi persist filter"

	// tnlGre0StatsCst is gre0's `-s` stanza: the tables iproute2 appends
	// unindented (the ec-010 capture), joined as the stanza's tail — the
	// review's third finding: they belong to the element, or a changed RX
	// count is invisible to parity.
	tnlGre0StatsCst = "gre0: gre/ip remote any local any ttl inherit nopmtudisc | " +
		"RX: Packets Bytes Errors CsumErrs OutOfSeq Mcasts | 0 0 0 0 0 0 | " +
		"TX: Packets Bytes Errors DeadLoop NoRoute NoBufs | 0 0 0 0 0 0"

	// tnlSit0JsonCst is sit0's object from the -j -s capture (pw-010): the
	// raw tables interleaved between the objects are stripped for the
	// decode, so the JSON — and its ttl — compares in the -j -s rows too.
	tnlSit0JsonCst = `{"ifname":"sit0","local":"0.0.0.0","mode":"ipv6/ip","nopmtudisc":null,"remote":"0.0.0.0","ttl":64}`

	// tnlIsa16JsonCst is isa16's object from pw-038: sixteen repeated `pr`
	// members, every one kept (the review's second finding) — last-wins
	// canonicalization let a dropped earlier router pass.
	tnlIsa16JsonCst = `{"ifname":"isa16","local":"192.0.2.1","mode":"ipv6/ip","pr":[` +
		`"192.0.2.25","192.0.2.24","192.0.2.23","192.0.2.22","192.0.2.21","192.0.2.20",` +
		`"192.0.2.19","192.0.2.18","192.0.2.17","192.0.2.16","192.0.2.15","192.0.2.14",` +
		`"192.0.2.13","192.0.2.12","192.0.2.11"],"remote":"0.0.0.0"}`
)

func TestStdoutTnlLines(t *testing.T) {
	tests := []struct {
		description string
		// row names a workbench row whose ip.out is the input; golden names
		// a 7_1_4 dumps sidecar; in is used when both are empty.
		row, golden, in string
		// count is the number of stanzas; has are stanzas among them, each
		// once.
		count int
		has   []string
	}{
		{description: "positive: the v4 tunnels", row: "tunnel/ec-003", count: 14,
			has: []string{tnlGre1Cst, tnlGre3Cst}},
		{description: "positive: the v6 tunnels", row: "tunnel/ec-039", count: 8, has: []string{tnlIp6t1Cst}},
		{description: "positive: the -s tables join the stanza", row: "tunnel/ec-010", count: 14,
			has: []string{tnlGre0StatsCst}},
		{description: "positive: the tuntap flags", row: "tuntap/pw-001", count: 3,
			has: []string{tnlTap0Cst, tnlTun1Cst, tnlTap2Cst}},
		{description: "positive: the holders", row: "tuntap/ec-015", count: 3, has: []string{
			tnlTap0Cst + " | Attached to processes:python3(209708)",
			tnlTun1Cst + " | Attached to processes:python3(209711)python3(209714)",
			tnlTap2Cst + " | Attached to processes:",
		}},
		{description: "negative: link output yields nothing", golden: "tunnel/ip_link", count: 0},
		{description: "negative: route output yields nothing", golden: "ip_route_main", count: 0},
		{description: "negative: a line under no header is not a stanza", in: "  Drop packets out of sequence.\n", count: 0},
		{description: "boundary: empty output", in: "", count: 0},
		{description: "boundary: a header alone, no newline", in: "tun1: tun", count: 1, has: []string{"tun1: tun"}},
		{description: "corner: a link device named tun", in: "4: tun: <POINTOPOINT> mtu 1500 qdisc noop state DOWN\n",
			count: 0},
		{description: "corner: an empty holder list", in: "tap2: tap pi persist filter\n\tAttached to processes:\n",
			count: 1, has: []string{tnlTap2Cst + " | Attached to processes:"}},
		{description: "corner: an unindented line ends the stanza", in: "gre9: gre/ip remote any local any ttl inherit\n" +
			"other\n  Checksum output packets.\n", count: 1, has: []string{"gre9: gre/ip remote any local any ttl inherit"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			in := tt.in
			switch {
			case tt.row != "":
				in = tnlGolden(t, tt.row)
			case tt.golden != "":
				in = routeGolden(t, tt.golden)
			}
			got := stdoutFacets(in)[FacetTnlLines]
			n := 0
			for _, c := range got {
				n += c
			}
			if n != tt.count {
				t.Errorf("%d stanzas; expected %d: %v", n, tt.count, got)
			}
			for _, h := range tt.has {
				if got[h] != 1 {
					t.Errorf("stanza %q: %d times; expected once (all: %v)", h, got[h], got)
				}
			}
		})
	}
}

func TestStdoutJSONTnlLines(t *testing.T) {
	tests := []struct {
		description string
		row, golden string
		in          string
		count       int
		has         []string
	}{
		{description: "positive: tunnel JSON, keys sorted", row: "tunnel/pw-003", count: 14, has: []string{
			`{"ifname":"ip_vti0","key":0,"local":"0.0.0.0","mode":"ip/ip","nopmtudisc":null,"remote":"0.0.0.0"}`,
		}},
		{description: "positive: tuntap JSON", row: "tuntap/ec-002", count: 3, has: []string{
			`{"flags":["tun","multi_queue","vnet_hdr","persist"],"ifname":"tun1"}`,
		}},
		{description: "positive: tuntap -d JSON", row: "tuntap/pw-015", count: 3, has: []string{
			`{"flags":["tun","multi_queue","vnet_hdr","persist"],"ifname":"tun1","processes":` +
				`[{"name":"python3","pid":211533},{"name":"python3","pid":211536}]}`,
			`{"flags":["tap","pi","persist","filter"],"ifname":"tap2","processes":[]}`,
		}},
		{description: "negative: link JSON (it has ifindex)", golden: "ip_link_json", count: 0},
		{description: "negative: an object with an ifname alone", in: `[{"ifname":"x"}]`, count: 0},
		{description: "boundary: []", in: `[]`, count: 0},
		{description: "corner: a mode with an ifindex is a link", in: `[{"ifindex":3,"ifname":"x","mode":"gre/ip"}]`,
			count: 0},
		{description: "corner: key order does not matter", in: `[{"mode":"gre/ip","ifname":"g"}]`, count: 1,
			has: []string{`{"ifname":"g","mode":"gre/ip"}`}},
		{description: "positive: -j -s, the interleaved tables stripped for the JSON", row: "tunnel/pw-010",
			count: 14, has: []string{tnlSit0JsonCst}},
		{description: "positive: isatap keeps every pr", row: "tunnel/pw-038", count: 1, has: []string{tnlIsa16JsonCst}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			in := tt.in
			switch {
			case tt.row != "":
				in = tnlGolden(t, tt.row)
			case tt.golden != "":
				in = routeGolden(t, tt.golden)
			}
			got := stdoutFacets(in)[FacetTnlLines]
			n := 0
			for _, c := range got {
				n += c
			}
			if n != tt.count {
				t.Errorf("%d elements; expected %d: %v", n, tt.count, got)
			}
			for _, h := range tt.has {
				if got[h] != 1 {
					t.Errorf("element %q: %d times; expected once (all: %v)", h, got[h], got)
				}
			}
		})
	}
	t.Run("corner: the same text and JSON count (ec-003, pw-003, both tnl4)", func(t *testing.T) {
		count := func(row string) int {
			n := 0
			for _, c := range stdoutFacets(tnlGolden(t, row))[FacetTnlLines] {
				n += c
			}
			return n
		}
		if a, b := count("tunnel/ec-003"), count("tunnel/pw-003"); a != b || a != 14 {
			t.Errorf("text %d, JSON %d; expected 14 and 14", a, b)
		}
	})
}

func TestCompareStdoutTnl(t *testing.T) {
	// The -s goldens for the review's planted faults: a changed RX count
	// (the tables are part of the stanza), a wrong ttl in the -j -s JSON
	// (the interleaved tables no longer break the decode), and a dropped
	// isatap router (every pr kept). Each is a tnllines finding with the
	// stanza or element on both sides.
	sTnl := tnlGolden(t, "tunnel/ec-010")
	jsTnl := tnlGolden(t, "tunnel/pw-010")
	isa := tnlGolden(t, "tunnel/pw-038")
	tnl := tnlGolden(t, "tunnel/ec-003")
	tap := tnlGolden(t, "tuntap/ec-015")
	lines := strings.SplitAfter(tnl, "\n")
	reversed := make([]string, 0, len(lines))
	// The stanzas in another order: gre1 and its four lines moved to the end.
	var gre1 []string
	for i, l := range lines {
		if strings.HasPrefix(l, "gre1:") {
			gre1 = append(gre1, lines[i:i+5]...)
		}
	}
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "gre1:") {
			i += 4
			continue
		}
		reversed = append(reversed, lines[i])
	}
	reversed = append(reversed, gre1...)
	tests := []struct {
		description string
		ref, sub    string
		// expected is the tnllines finding's Ref and Sub, or nil for none.
		expected *[2]string
	}{
		{"negative: identical", tnl, tnl, nil},
		{"positive: wrong ttl", tnl, strings.Replace(tnl, "ttl 32 key 5", "ttl 64 key 5", 1),
			&[2]string{tnlGre1Cst, strings.Replace(tnlGre1Cst, "ttl 32", "ttl 64", 1)}},
		{"positive: a dropped flag", tap, strings.Replace(tap, "tun multi_queue vnet_hdr", "tun vnet_hdr", 1),
			&[2]string{tnlTun1Cst + " | Attached to processes:python3(209711)python3(209714)",
				"tun1: tun vnet_hdr persist | Attached to processes:python3(209711)python3(209714)"}},
		{"positive: a lost continuation line", tnl, strings.Replace(tnl, "  Checksum output packets.\ngre2", "gre2", 1),
			&[2]string{tnlGre1Cst, strings.TrimSuffix(tnlGre1Cst, " | Checksum output packets.")}},
		{"positive: a lost holder", tap, strings.Replace(tap, "python3(209711)python3(209714)", "python3(209711)", 1),
			&[2]string{tnlTun1Cst + " | Attached to processes:python3(209711)python3(209714)",
				tnlTun1Cst + " | Attached to processes:python3(209711)"}},
		{"positive: a missing stanza", tnl, strings.Replace(tnl, tnlGre3Cst+"\n", "", 1),
			&[2]string{tnlGre3Cst, ""}},
		{"boundary: both empty", "", "", nil},
		{"corner: reordered stanzas", tnl, strings.Join(reversed, ""), nil},
		{"positive: a changed RX packet count", sTnl,
			strings.Replace(sTnl, "RX: Packets    Bytes        Errors CsumErrs OutOfSeq Mcasts\n    0 ",
				"RX: Packets    Bytes        Errors CsumErrs OutOfSeq Mcasts\n    1 ", 1),
			&[2]string{tnlGre0StatsCst, strings.Replace(tnlGre0StatsCst, "Mcasts | 0 0 0 0 0 0", "Mcasts | 1 0 0 0 0 0", 1)}},
		{"positive: a wrong ttl in the -j -s JSON", jsTnl,
			strings.Replace(jsTnl, `"ttl":64,"nopmtudisc"`, `"ttl":63,"nopmtudisc"`, 1),
			&[2]string{tnlSit0JsonCst, strings.Replace(tnlSit0JsonCst, `"ttl":64`, `"ttl":63`, 1)}},
		{"positive: a dropped isatap router", isa,
			strings.Replace(isa, `"pr":"192.0.2.25",`, "", 1),
			&[2]string{tnlIsa16JsonCst, strings.Replace(tnlIsa16JsonCst, `"192.0.2.25",`, "", 1)}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var got *StdoutDivergence
			for _, d := range CompareStdout("tunnel show", tt.ref, tt.sub) {
				if d.Facet == FacetTnlLines {
					got = &d
				}
			}
			switch {
			case tt.expected == nil && got != nil:
				t.Errorf("unexpected finding %s", got)
			case tt.expected != nil && got == nil:
				t.Errorf("no tnllines finding; expected ip=%q goip=%q", tt.expected[0], tt.expected[1])
			case tt.expected != nil:
				if got.Ref != tt.expected[0] || got.Sub != tt.expected[1] {
					t.Errorf("finding ip=%q goip=%q; expected ip=%q goip=%q", got.Ref, got.Sub, tt.expected[0], tt.expected[1])
				}
				if got.Class != nlparity.DivergencePresence || got.Class.Suppressible() {
					t.Errorf("class %v; expected Presence, not suppressible", got.Class)
				}
			}
		})
	}
	t.Run("corner: the control subtracts", func(t *testing.T) {
		ipB := strings.Replace(tnl, "ttl 32 key 5", "ttl 64 key 5", 1)
		r := CompareStdoutWithControl("tunnel show", tnl, ipB, ipB, nil)
		for _, d := range r.Findings {
			if d.Facet == FacetTnlLines {
				t.Errorf("tnllines finding survived the control: %s", d)
			}
		}
		found := false
		for _, d := range r.ControlSuppressed {
			found = found || d.Facet == FacetTnlLines
		}
		if !found {
			t.Error("tnllines not among the control-suppressed findings")
		}
	})
	t.Run("corner: no allowlist entry suppresses it", func(t *testing.T) {
		al := &nlparity.Allowlist{}
		if al.Suppresses("tunnel show", FacetTnlLines.Locus(), nlparity.DivergencePresence) {
			t.Error("an empty allowlist suppressed a Presence tnllines finding")
		}
	})
}
