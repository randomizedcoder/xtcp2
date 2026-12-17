package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestRtxFamily(t *testing.T) {
	rows := rtxFamily()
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
		{"positive: table 10 then 1000 (RT4)", "rtx/rt4-table-10-1000",
			"ip route add 198.51.100.0/24 dev d0 table 10 table 1000|0|none||ip -d route show table all"},
		{"positive: the IPv6 pre reads the IPv6 table (RT7)", "rtx/rt7-pre-v6",
			"ip -6 route add 2001:db8:2::/64 dev d0 pre high|0|none||ip -6 -d route show table all"},
		{"negative: features as the last word (RT6)", "rtx/rt6-features-last",
			"ip route add 198.51.100.0/24 dev d0 features|255|iproute2||ip -d route show table all"},
		{"negative: a missing device is the lookup's ENODEV, rc 1 (RT10)", "rtx/rt10-dev-missing",
			"ip route add 198.51.100.0/24 dev nosuch|1|kernel|ENODEV|ip -d route show table all"},
		{"negative: IPv4 test is the kernel's ENOENT (K3)", "rtx/k3-test-v4",
			"ip route test 198.51.100.0/24 dev d0|2|kernel|ENOENT|ip -d route show table all"},
		{"negative: IPv6 nhid 0 is the kernel's EINVAL (K2)", "rtx/rt5-nhid0-v6",
			"ip -6 route add 2001:db8:2::/64 nhid 0 dev d0|2|kernel|EINVAL|ip -6 -d route show table all"},
		{"boundary: IPv6 pref 7 is accepted (RT14)", "rtx/rt14-pref-7",
			"ip -6 route add 2001:db8:2::/64 dev d0 pref 7|0|none||ip -6 -d route show table all"},
		{"corner: the duplicate append is EEXIST (K10)", "rtx/k10-append-dup-expires",
			"ip -6 route append 2001:db8:2::/64 via 2001:db8:1::1 dev d0|2|kernel|EEXIST|ip -6 -d route show table all"},
		{"corner: IPv4 nat is the kernel's EINVAL (K11)", "rtx/k11-nat-v4",
			"ip route add nat 198.51.100.5 dev d0|2|kernel|EINVAL|ip -d route show table all"},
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
	sizes := []struct {
		description string
		id          string
		word        string
		expected    string // count|rc
	}{
		{"boundary: 507 bare hops fit (RT1)", "rtx/rt1-nh-507", "nexthop dev d0", "507|0"},
		{"boundary: 508 bare hops exit 1 (RT1)", "rtx/rt1-nh-508", "nexthop dev d0", "508|1"},
		{"corner: 512 bare hops abort (RT1)", "rtx/rt1-nh-512", "nexthop dev d0", "512|134"},
		{"boundary: 253 via hops fit (RT2)", "rtx/rt2-via-253", "nexthop via", "253|0"},
		{"negative: 256 via hops exit 255 (RT2)", "rtx/rt2-via-256", "nexthop via", "256|255"},
		{"positive: 29 windows fit (RT3)", "rtx/rt3-mx-window-29", "window 1", "29|0"},
		{"corner: 31 windows pass mxbuf with rc 0 (RT3)", "rtx/rt3-mx-window-31", "window 1", "31|0"},
	}
	for _, tc := range sizes {
		t.Run(tc.description, func(t *testing.T) {
			r := byID[tc.id]
			if got := fmt.Sprintf("%d|%s", strings.Count(r.Cmd, tc.word), rc(r)); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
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
	t.Run("corner: K1 reads back with a route get", func(t *testing.T) {
		r := byID["rtx/k1-from-v4"]
		if len(r.Readback) != 2 || r.Readback[1].Cmd != "ip route get 198.51.100.1 from 192.0.2.10" {
			t.Errorf("readback %v", r.Readback)
		}
	})
	t.Run("boundary: the row count", func(t *testing.T) {
		if n := len(byID); n != 54 {
			t.Errorf("%d rows, want 54", n)
		}
	})
}

func TestRtxHelpers(t *testing.T) {
	tests := []struct {
		description string
		got         func() string
		expected    string
	}{
		{"positive: three words", func() string { return rtxRepeat("window 1", 3) }, "window 1 window 1 window 1"},
		{"boundary: one word", func() string { return rtxRepeat("x", 1) }, "x"},
		{"boundary: none", func() string { return rtxRepeat("x", 0) }, ""},
		{"negative: a negative count", func() string { return rtxRepeat("x", -1) }, ""},
		{"positive: two via hops", func() string { return rtxViaHops(2) },
			"nexthop via 192.0.2.1 dev d0 nexthop via 192.0.2.2 dev d0"},
		{"corner: the fixture's .10 is skipped", func() string { return strings.Fields(rtxViaHops(10))[9*5+2] },
			"192.0.2.11"},
		{"corner: past .250 wraps to .1", func() string {
			f := strings.Fields(rtxViaHops(250))
			return f[len(f)-3]
		}, "192.0.2.1"},
		{"boundary: no hops", func() string { return rtxViaHops(0) }, ""},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := tc.got(); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}
