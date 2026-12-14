package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestRoutegetxFamily(t *testing.T) {
	rows := routegetxFamily()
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
		expected    string // cmd|rc|refuser|errno|proto
	}{
		{"positive: vrf", "routegetx/vrf", "ip route get 203.0.113.5 vrf red|0|none||"},
		{"positive: dsfield by name", "routegetx/dsfield-name", "ip route get 192.0.2.1 dsfield CS1|0|none||"},
		{"negative: not a VRF", "routegetx/vrf-notvrf", "ip route get 203.0.113.5 vrf d0|255|ack-then-fail||"},
		{"negative: no destination after the vrf check (L7)", "routegetx/vrf-nodst", "ip route get vrf red|1|ack-then-fail||"},
		{"negative: an IPv4 flow label is the kernel's EINVAL (L10)", "routegetx/fl-v4", "ip -4 route get 192.0.2.1 flowlabel 0x12345|2|kernel|EINVAL|"},
		{"negative: a missing vrf device is the kernel's ENODEV (L7)", "routegetx/vrf-nosuch", "ip route get 203.0.113.5 vrf nosuch|255|kernel|ENODEV|"},
		{"boundary: a 16-character vrf name is the kernel's ERANGE", "routegetx/vrf-name-16", "ip route get 203.0.113.5 vrf abcdefghijklmnop|255|kernel|ERANGE|"},
		{"boundary: tos 0xff", "routegetx/tos-ff", "ip route get 192.0.2.1 tos 0xff|0|none||"},
		{"corner: fl is a destination (L8)", "routegetx/fl-abbrev", "ip -6 route get fl 5|1|iproute2||"},
		{"corner: connected (L1)", "routegetx/connected", "ip route get 192.0.2.5 connected|0|none||"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			if got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy), r.Expect.Errno, r.Proto}, "|"); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: every row loads vrf and runs the VRF fixture in one step", func(t *testing.T) {
		for _, r := range rows {
			if len(r.Modules) != 1 || r.Modules[0] != "vrf" || len(r.Pre) != 1 || r.Pre[0].Cmd != routeGetxSetup {
				t.Errorf("%s: modules %v, %d steps", r.ID, r.Modules, len(r.Pre))
			}
		}
	})
	t.Run("boundary: the row count", func(t *testing.T) {
		if n := len(byID); n != 19 {
			t.Errorf("%d rows, want 19", n)
		}
	})
}
