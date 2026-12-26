package main

import (
	"slices"
	"strings"
	"testing"
)

func TestStatsxFamily(t *testing.T) {
	rows := statsxFamily()
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	classes, stats, protos := map[string]int{}, map[int]int{}, map[string]int{}
	objects := map[string]bool{}
	deletes, readbacks, fails := 0, 0, 0
	for _, r := range rows {
		classes[strings.SplitN(r.Desc, ":", 2)[0]]++
		words := strings.Fields(r.Cmd)[1:]
		at := slices.IndexFunc(words, func(w string) bool { return !strings.HasPrefix(w, "-") })
		n := 0
		for _, o := range words[:at] {
			if o == "-s" {
				n++
			}
		}
		stats[n]++
		objects[words[at]] = true
		protos[r.Proto]++
		if slices.Contains(words, "flush") || slices.Contains(words, "deleteall") {
			deletes++
		}
		if len(r.Readback) > 0 {
			readbacks++
		}
		if *r.Expect.RC != 0 {
			fails++
		}
	}
	cases := []struct {
		description string
		got         int
		expected    int
	}{
		{"positive: -s -s rows", stats[2], 49},
		{"positive: xfrm rows", protos["xfrm"], 12},
		{"positive: generic netlink rows", protos["generic"], 4},
		{"positive: one -s, to compare with", stats[1], 8},
		{"boundary: three -s", stats[3], 1},
		{"boundary: no row without -s", stats[0], 0},
		{"boundary: the row count", len(rows), 58},
		{"boundary: every object that has a row", len(objects), 7},
		{"corner: only a refused flush has no readback", deletes - readbacks, 1},
		{"negative: rows that ip refuses", fails, 3},
		{"negative: no unclassed row", classes["positive"] + classes["negative"] + classes["boundary"] + classes["corner"], 58},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.expected {
				t.Errorf("%d, want %d", tc.got, tc.expected)
			}
		})
	}
}
