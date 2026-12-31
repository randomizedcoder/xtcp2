package main

import (
	"slices"
	"strings"
	"testing"
)

func TestSelxFamily(t *testing.T) {
	rows := selxFamily()
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	classes := map[string]int{}
	objects := map[string]int{}
	byID := map[string]row{}
	for _, r := range rows {
		classes[strings.SplitN(r.Desc, ":", 2)[0]]++
		words := strings.Fields(r.Cmd)
		objects[words[slices.IndexFunc(words[1:], func(w string) bool { return !strings.HasPrefix(w, "-") })+1]]++
		byID[r.ID] = r
	}
	cases := []struct {
		description string
		got         int
		expected    int
	}{
		{"positive: link rows", objects["link"], 10},
		{"positive: neigh rows", objects["neigh"], 10},
		{"positive: rule rows", objects["rule"], 11},
		{"positive: route rows", objects["route"], 18},
		{"positive: nexthop rows", objects["nexthop"], 12},
		{"positive: vrf rows", objects["vrf"], 2},
		{"boundary: the row count", len(byID), 63},
		{"negative: no unclassed row", classes["positive"] + classes["negative"] + classes["boundary"] + classes["corner"], 63},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.expected {
				t.Errorf("%d, want %d", tc.got, tc.expected)
			}
		})
	}
	t.Run("corner: a flush reads back, a show does not, and every row loads vrf", func(t *testing.T) {
		for _, r := range rows {
			flush := strings.Contains(r.Cmd, " flush ")
			if flush != (len(r.Readback) == 1) || !slices.Equal(r.Modules, []string{"vrf"}) {
				t.Errorf("%s: %d readbacks, modules %v", r.ID, len(r.Readback), r.Modules)
			}
		}
	})
}
