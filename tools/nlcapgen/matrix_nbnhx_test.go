package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestNbnhxFamily(t *testing.T) {
	rows := nbnhxFamily()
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
		expected    string // cmd|rc|refuser|errno|readback
	}{
		{"positive: to before the address", "nbnhx/nb1-to",
			"ip neigh add to 192.0.2.5 lladdr 02:00:00:00:00:01 dev d0|0|none||ip -d neigh show"},
		{"positive: the IPv6 via before dev", "nbnhx/nh2-via6-dev",
			"ip nexthop add id 9 via 2001:db8:1::1 dev d0|0|none||ip -d nexthop show"},
		{"negative: help alone is ip's (NB1)", "nbnhx/nb1-help-alone",
			"ip neigh add help|255|iproute2||ip -d neigh show"},
		{"negative: hw_stats maybe exits 22 (NH7)", "nbnhx/nh7-hwstats-maybe",
			"ip nexthop add id 100 group 21 hw_stats maybe|22|iproute2||ip -d nexthop show"},
		{"negative: a second add is the kernel's EEXIST", "nbnhx/nb7-dup",
			"ip neigh add 192.0.2.7 lladdr 02:00:00:00:00:01 dev d0|2|kernel|EEXIST|ip -d neigh show"},
		{"boundary: weight 65535", "nbnhx/nh4-weight-65535",
			"ip nexthop add id 100 group 21,65535/22|0|none||ip -d nexthop show"},
		{"corner: the -force batch is the kernel's EEXIST (NB4)", "nbnhx/nb4-force-batch",
			"ip -force -batch b.txt|2|kernel|EEXIST|ip -d neigh show"},
		{"corner: a proxy row reads the proxy table (NB7)", "nbnhx/nb7-proxy-dup",
			"ip neigh add proxy 192.0.2.7 dev d0|0|none||ip -d neigh show proxy"},
		{"corner: dev before an IPv6 via fails after the lookup (NH2)", "nbnhx/nh2-dev-via6",
			"ip nexthop add id 9 dev d0 via 2001:db8:1::1|1|ack-then-fail||ip -d nexthop show"},
		{"corner: the flush hides the group's ENOENT (NH11)", "nbnhx/nh11-flush-cascade",
			"ip nexthop flush protocol 4|0|kernel-ignored|ENOENT|ip -d nexthop show"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy), r.Expect.Errno,
				r.Readback[0].Cmd}, "|")
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: every row's first step is its object's fixture", func(t *testing.T) {
		for _, r := range rows {
			want := routeSetup
			if strings.HasPrefix(r.ID, "nbnhx/nb") {
				want = neighSetup
			}
			if len(r.Pre) == 0 || r.Pre[0].Cmd != want {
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
		if n := len(byID); n != 53 {
			t.Errorf("%d rows, want 53", n)
		}
	})
}

func TestNbnhxHelpers(t *testing.T) {
	tests := []struct {
		description string
		got         func() string
		expected    string
	}{
		{"positive: ids 1..3", func() string { return nbnhxIDs(1, 3) }, "1/2/3"},
		{"boundary: one id", func() string { return nbnhxIDs(5, 5) }, "5"},
		{"boundary: none", func() string { return nbnhxIDs(2, 1) }, ""},
		{"corner: 127 ids, NH5's group", func() string { return fmt.Sprint(len(strings.Split(nbnhxIDs(1, 127), "/"))) }, "127"},
		{"positive: two nexthops", func() string { return nbnhxNexthops(1, 2, "dev d0") },
			"ip nexthop add id 1 dev d0 && ip nexthop add id 2 dev d0"},
		{"positive: a 3-byte lladdr", func() string { return nbnhxLLAddr(3) }, "0a:0b:0c"},
		{"boundary: no lladdr", func() string { return nbnhxLLAddr(0) }, ""},
		{"corner: 21 bytes, NB5's row, past 0x1f", func() string { s := nbnhxLLAddr(21); return s[len(s)-5:] }, "1d:1e"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := tc.got(); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}
