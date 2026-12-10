package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestMrouteFamilies holds the W2 families' rows to what each pins.
func TestMrouteFamilies(t *testing.T) {
	fams := map[string]func() []row{"mroute": mrouteFamily, "mrule": mruleFamily}
	byID := map[string]row{}
	for name, fn := range fams {
		rows := fn()
		if err := checkRows(rows); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		classes := map[string]int{}
		for _, r := range rows {
			classes[strings.SplitN(r.Desc, ":", 2)[0]]++
			byID[r.ID] = r
		}
		for _, c := range []string{"positive", "negative", "boundary", "corner"} {
			if classes[c] == 0 {
				t.Errorf("%s has no %s row", name, c)
			}
		}
	}
	rc := func(r row) string {
		if r.Expect.RC == nil {
			return "-"
		}
		return fmt.Sprint(*r.Expect.RC)
	}
	cases := []struct {
		description string
		id          string
		expected    string // cmd|rc|refuser|errno|setup steps
	}{
		{"positive: a show with a holder of two entries", "mroute/show", "ip mroute show|0|none||3"},
		{"positive: an IPv6 show", "mroute/show-6", "ip -6 mroute show|0|none||3"},
		{"positive: an mrule add reads the rules back", "mrule/add", "ip mrule add table 10 pref 100|0|none||0"},
		{"negative: from is refused as ??? (MU1)", "mrule/err-from", "ip mrule add from 10.0.0.0/8 table 10|1|iproute2||0"},
		{"negative: get_prefix exits 1 (MR6)", "mroute/err-from", "ip mroute show from foo|1|iproute2||3"},
		{"negative: -f link is rc 0 (MR5)", "mroute/err-family", "ip -f link mroute show|0|none||3"},
		{"boundary: no holder", "mroute/empty", "ip mroute show|0|none||0"},
		{"boundary: pref 4294967295", "mrule/pref-max", "ip mrule add table 10 pref 4294967295|0|none||0"},
		{"corner: table 100 hidden from IPv4's show (MR1)", "mroute/table-n-default", "ip mroute show|0|none||3"},
		{"corner: a tos-only difference is EEXIST (MU2)", "mrule/dup-tos", "ip mrule add tos 0x08 table 13 pref 400|2|kernel|EEXIST|1"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			got := fmt.Sprintf("%s|%s|%s|%s|%d", r.Cmd, rc(r), r.Expect.RefusedBy, r.Expect.Errno, len(r.Pre))
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	if n := len(mrouteFamily()) + len(mruleFamily()); n != 60 {
		t.Errorf("%d rows, want 60", n)
	}
}

// TestMrtHolder holds the holder's shell to its contract.
func TestMrtHolder(t *testing.T) {
	cases := []struct {
		description string
		got         string
		expected    string
	}{
		{"positive: family, table, the devices, each MFC, then the ready file",
			fmt.Sprint(strings.Contains(mrtHolder(4, 0, 2, "a/b/0/1"), ".py 4 0 d0,d1 a/b/0/1 /run/nlcap-mrt.")), "true"},
		{"boundary: no MFC entry", fmt.Sprint(strings.Contains(mrtHolder(6, 100, 1), " 6 100 d0  /run/")), "true"},
		{"corner: the script has no single quote inside its lines", fmt.Sprint(strings.Count(mrtScript, "'")%2 == 0), "true"},
		{"negative: the holder never writes to the step's stdout", fmt.Sprint(strings.Contains(mrtHolder(4, 0, 1), "</dev/null >/dev/null 2>&1 &")), "true"},
		{"positive: 32 dummies for MAXVIFS", mrtDevs(32)[:22], "for i in $(seq 0 31); "},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.expected {
				t.Errorf("got %q, want %q", tc.got, tc.expected)
			}
		})
	}
}
