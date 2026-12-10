package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestW5Family holds the xfrmobj rows to what each pins.
func TestW5Family(t *testing.T) {
	rows := xfrmobjFamily()
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	byID := map[string]row{}
	classes := map[string]int{}
	for _, r := range rows {
		byID[r.ID] = r
		classes[strings.SplitN(r.Desc, ":", 2)[0]]++
	}
	for _, c := range []string{"positive", "negative", "boundary", "corner"} {
		if classes[c] == 0 {
			t.Errorf("no %s row", c)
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
		expected    string // rc|refuser|errno|readbacks
	}{
		{"positive: an ESP SA reads the SAD back", "xfrmobj/state-add", "0|none||states"},
		{"positive: a policy reads the SPD back", "xfrmobj/policy-add", "0|none||policies"},
		{"positive: setdefault reads the defaults back", "xfrmobj/setdefault", "0|none||defaults"},
		{"negative: a duplicate SA", "xfrmobj/err-state-dup", "2|kernel|EEXIST|states"},
		{"negative: ptype sub without CONFIG_XFRM_SUB_POLICY", "xfrmobj/err-policy-sub", "2|kernel|EINVAL|"},
		{"boundary: spi 0xffffffff", "xfrmobj/spi-max", "0|none||states"},
		{"boundary: count of an empty SAD", "xfrmobj/state-count-empty", "0|none||"},
		{"corner: seq 1 reads back with -s (XS1, X29)", "xfrmobj/seq-1", "0|none||states"},
		{"corner: the GRE key filter (XS5)", "xfrmobj/gre-key-filter", "0|none||"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			var rbs []string
			for _, rb := range r.Readback {
				rbs = append(rbs, rb.Name)
			}
			got := strings.Join([]string{rc(r), string(r.Expect.RefusedBy), r.Expect.Errno, strings.Join(rbs, ",")}, "|")
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	props := []struct {
		description string
		check       func(r row) bool
	}{
		{"positive: every row is NETLINK_XFRM and loads xfrm_user", func(r row) bool { return r.Proto == "xfrm" && r.Modules[0] == "xfrm_user" }},
		{"negative: only the XS1 row reads back with -s (its add time is wall clock)", func(r row) bool {
			for _, rb := range r.Readback {
				if strings.Contains(rb.Cmd, " -s ") && r.ID != "xfrmobj/seq-1" {
					return false
				}
			}
			return true
		}},
		{"boundary: each readback is captured on NETLINK_XFRM", func(r row) bool {
			for _, rb := range r.Readback {
				if rb.Proto != "xfrm" {
					return false
				}
			}
			return true
		}},
		{"corner: at most one setup step", func(r row) bool { return len(r.Pre) <= 1 }},
	}
	for _, p := range props {
		t.Run(p.description, func(t *testing.T) {
			for _, r := range rows {
				if !p.check(r) {
					t.Errorf("%s: %s", r.ID, r.Cmd)
				}
			}
		})
	}
	if len(rows) != 61 {
		t.Errorf("%d rows, want 61", len(rows))
	}
}
