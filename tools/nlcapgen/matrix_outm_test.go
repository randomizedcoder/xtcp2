package main

import (
	"slices"
	"strings"
	"testing"
)

func TestOutmFamily(t *testing.T) {
	rows := outmFamily()
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	classes, options, protos := map[string]int{}, map[string]int{}, map[string]int{}
	objects := map[string]bool{}
	for _, r := range rows {
		classes[strings.SplitN(r.Desc, ":", 2)[0]]++
		words := strings.Fields(r.Cmd)[1:]
		at := slices.IndexFunc(words, func(w string) bool { return !strings.HasPrefix(w, "-") })
		for _, o := range words[:at] {
			options[o]++
		}
		objects[words[at]] = true
		protos[r.Proto]++
	}
	const withNeither = 2 // the -d -j link and -j -0 address rows
	cases := []struct {
		description string
		got         int
		expected    int
	}{
		{"positive: -br rows", options["-br"], 21},
		{"positive: -o rows", options["-o"], 40},
		{"positive: generic netlink and xfrm rows", protos["generic"] + protos["generic+route"] + protos["xfrm"], 11},
		{"boundary: the row count", len(rows), 61},
		{"boundary: every object that has a row", len(objects), 19},
		{"corner: rows with both options", options["-br"] + options["-o"] + withNeither - len(rows), 2},
		{"negative: no unclassed row", classes["positive"] + classes["negative"] + classes["boundary"] + classes["corner"], 61},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.expected {
				t.Errorf("%d, want %d", tc.got, tc.expected)
			}
		})
	}
}
