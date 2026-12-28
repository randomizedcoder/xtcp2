package main

import (
	"slices"
	"strings"
	"testing"
)

func TestNumxFamily(t *testing.T) {
	rows := numxFamily()
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	classes, opts, protos := map[string]int{}, map[string]int{}, map[string]int{}
	objects := map[string]bool{}
	fails, plain, prettyText := 0, 0, 0
	for _, r := range rows {
		classes[strings.SplitN(r.Desc, ":", 2)[0]]++
		words := strings.Fields(r.Cmd)[1:]
		at := slices.IndexFunc(words, func(w string) bool { return !strings.HasPrefix(w, "-") })
		n := 0
		for _, o := range words[:at] {
			opts[o]++
			if slices.Contains([]string{"-N", "-Numeric", "-p", "-pretty", "-h", "-hu", "-human-readable", "-iec"}, o) {
				n++
			}
		}
		if n == 0 {
			plain++
		}
		if slices.Contains(words[:at], "-p") && !slices.Contains(words[:at], "-j") {
			prettyText++
		}
		objects[words[at]] = true
		protos[r.Proto]++
		if *r.Expect.RC != 0 {
			fails++
		}
	}
	cases := []struct {
		description string
		got         int
		expected    int
	}{
		{"positive: -N rows", opts["-N"], 40},
		{"positive: -p rows", opts["-p"], 35},
		{"positive: -h rows", opts["-h"], 13},
		{"positive: -iec rows", opts["-iec"], 6},
		{"positive: xfrm rows, which -N must not change", protos["xfrm"], 2},
		{"positive: generic netlink rows", protos["generic"] + protos["generic+route"], 8},
		{"boundary: the row count", len(rows), 91},
		{"boundary: every object that has a row", len(objects), 20},
		{"boundary: the full spellings", opts["-Numeric"] + opts["-pretty"] + opts["-human-readable"], 3},
		{"corner: rows with none of the options, to compare with", plain, 2},
		{"negative: -p without -j", prettyText, 2},
		{"negative: rows that ip refuses", fails, 2},
		{"negative: no unclassed row", classes["positive"] + classes["negative"] + classes["boundary"] + classes["corner"], 91},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.expected {
				t.Errorf("%d, want %d", tc.got, tc.expected)
			}
		})
	}
}
