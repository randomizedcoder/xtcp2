package main

import (
	"strconv"
	"strings"
	"testing"
)

func TestFibxFamily(t *testing.T) {
	rows := fibxFamily()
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
		return strconv.Itoa(*r.Expect.RC)
	}
	tests := []struct {
		description string
		id          string
		expected    string // cmd|rc|refuser|errno|readbacks
	}{
		{"positive: the resilient group with buckets (FX3)", "fibx/fx3-res-buckets-only",
			"ip nexthop add id 10 group 1/2 type resilient buckets 8|0|none||ip nexthop show"},
		{"positive: IPv4 prepend reads the prefix back (FX5)", "fibx/fx5-prepend-v4",
			"ip route prepend 198.51.100.0/24 via 192.0.2.2 dev d0|0|none||ip route show 198.51.100.0/24"},
		{"negative: idle_timer at UINT32_MAX/100 is ip's invarg (FX2)", "fibx/fx2-idle-over",
			"ip nexthop add id 10 group 1/2 type resilient buckets 8 idle_timer 42949672|255|iproute2||ip nexthop show"},
		{"negative: route test on an existing route is EEXIST (FX4)", "fibx/fx4-route-t-exists",
			"ip route t 198.51.100.0/24 dev d0|2|kernel|EEXIST|ip route show 198.51.100.0/24"},
		{"boundary: idle_timer one below the cap (FX2)", "fibx/fx2-idle-max",
			"ip nexthop add id 10 group 1/2 type resilient buckets 8 idle_timer 42949671|0|none||ip nexthop show"},
		{"boundary: one bucket reads the bucket table back (KF1)", "fibx/kf1-buckets-1",
			"ip nexthop add id 10 group 1/2 type resilient buckets 1|0|none||ip nexthop show,ip nexthop bucket show id 10"},
		{"corner: a duplicate buckets (FX1)", "fibx/fx1-res-buckets-dup",
			"ip nexthop add id 10 group 1/2 type resilient buckets 8 buckets 16|0|none||ip nexthop show"},
		{"corner: a bare type resilient is the kernel's EINVAL (FX3)", "fibx/fx3-res-bare",
			"ip nexthop add id 10 group 1/2 type resilient|2|kernel|EINVAL|ip nexthop show"},
	}
	for _, tc := range tests {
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
				t.Errorf("got %q, expected %q", got, tc.expected)
			}
		})
	}
	pres := []struct {
		description string
		id          string
		expected    []string // the pre steps after routeSetup
	}{
		{"positive: a group row has the members", "fibx/fx1-res-buckets-dup", []string{fibxNexthops}},
		{"positive: a replace row makes the group first", "fibx/kf2-res-to-mpath",
			[]string{fibxNexthops, "ip nexthop add id 10 group 1/2 type resilient buckets 8"}},
		{"negative: a route row has no nexthops", "fibx/fx4-route-p", nil},
		{"boundary: the prepend row has the first route", "fibx/fx5-prepend-v4",
			[]string{"ip route add 198.51.100.0/24 via 192.0.2.1 dev d0"}},
		{"corner: the mpath-to-resilient row makes an mpath group", "fibx/kf2-mpath-to-res",
			[]string{fibxNexthops, "ip nexthop add id 10 group 1/2"}},
	}
	for _, tc := range pres {
		t.Run(tc.description, func(t *testing.T) {
			var got []string
			for _, p := range byID[tc.id].Pre[1:] {
				got = append(got, p.Cmd)
			}
			if strings.Join(got, ";") != strings.Join(tc.expected, ";") {
				t.Errorf("got %q, expected %q", got, tc.expected)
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
		if n := len(byID); n != len(rows) || n != 29 {
			t.Errorf("%d ids of %d rows, expected 29", n, len(rows))
		}
	})
}
