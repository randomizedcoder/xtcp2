package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestRulexFamily(t *testing.T) {
	rows := rulexFamily()
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	classes := map[string]int{}
	byID := map[string]row{}
	for _, r := range rows {
		classes[strings.SplitN(r.Desc, ":", 2)[0]]++
		byID[r.ID] = r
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
		expected    string // cmd|rc|refuser|errno|readbacks
	}{
		{"positive: blackhole lines up with the rule action (IR1)", "rulex/ir1-type-blackhole",
			"ip rule add to 198.51.100.0/24 pref 100 blackhole|0|none||ip -d rule show,ip route get 198.51.100.1"},
		{"negative: local is a goto without a target (IR1)", "rulex/ir1-type-local",
			"ip rule add to 198.51.100.0/24 pref 100 type local|2|kernel|EINVAL|ip -d rule show"},
		{"corner: IPv6 throw reads back the IPv6 rules and route (IR1)", "rulex/ir1-type-throw-v6",
			"ip -6 rule add to 2001:db8:2::/64 pref 100 throw|0|none||ip -6 -d rule show,ip -6 route get 2001:db8:2::1"},
		{"boundary: type 256 is ip's invarg (IR1)", "rulex/ir1-type-num-256",
			"ip rule add to 198.51.100.0/24 pref 100 type 256|255|iproute2||ip -d rule show"},
		{"negative: help prints the usage, rc 255 (IR2)", "rulex/ir2-h",
			"ip rule add h|255|iproute2||ip -d rule show"},
		{"negative: an IPv6 from in an IPv4 rule is the kernel's EINVAL (IR4)", "rulex/ir4-from-v6-nofamily",
			"ip rule add from 2001:db8:2::/64 pref 100 table 10|2|kernel|EINVAL|ip -d rule show"},
		{"negative: l3mdev with a table is ip's -EINVAL, rc 22 (IR5)", "rulex/ir5-l3mdev-table-main",
			"ip rule add pref 100 table main l3mdev|22|iproute2||ip -d rule show"},
		{"boundary: IPv6 sup_pl 200 (IR10)", "rulex/ir10-suppl-200-v6",
			"ip -6 rule add to 2001:db8:2::/64 pref 100 table 10 sup_pl 200|0|none||ip -6 -d rule show"},
		{"boundary: dport 65535 is the kernel's EINVAL (KR8)", "rulex/kr8-dport-65535",
			"ip rule add pref 100 table 10 ipproto tcp dport 65535|2|kernel|EINVAL|ip -d rule show"},
		{"corner: not from after from is EEXIST (KR3)", "rulex/kr3-not-dup",
			"ip rule add not from 198.51.100.0/24 pref 100 table 10|2|kernel|EEXIST|ip -d rule show"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			rbs := make([]string, 0, len(r.Readback))
			for _, rb := range r.Readback {
				rbs = append(rbs, rb.Cmd)
			}
			got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy), r.Expect.Errno,
				strings.Join(rbs, ",")}, "|")
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	pres := []struct {
		description string
		id          string
		expected    int // pre steps after routeSetup
	}{
		{"positive: a lookup row adds the table 10 route", "rulex/ir1-type-throw", 1},
		{"corner: the duplicate adds the rule first", "rulex/kr3-not-dup", 1},
		{"boundary: a plain row has routeSetup alone", "rulex/ir2-t", 0},
	}
	for _, tc := range pres {
		t.Run(tc.description, func(t *testing.T) {
			if got := len(byID[tc.id].Pre) - 1; got != tc.expected {
				t.Errorf("got %d, want %d", got, tc.expected)
			}
		})
	}
	t.Run("corner: every row's first step is routeSetup", func(t *testing.T) {
		for _, r := range rows {
			if len(r.Pre) == 0 || r.Pre[0].Cmd != routeSetup {
				t.Errorf("%s: pre %v", r.ID, r.Pre)
			}
		}
	})
	t.Run("corner: no row needs the shell to build its words", func(t *testing.T) {
		for _, r := range rows {
			if strings.Contains(r.Cmd, "$") {
				t.Errorf("%s: %s", r.ID, r.Cmd)
			}
		}
	})
	t.Run("boundary: the row count", func(t *testing.T) {
		if n := len(byID); n != len(rows) || n != 58 {
			t.Errorf("%d ids of %d rows, want 58", n, len(rows))
		}
	})
}
