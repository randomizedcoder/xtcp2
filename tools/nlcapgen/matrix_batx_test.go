package main

import (
	"strings"
	"testing"
)

func TestBatxFamily(t *testing.T) {
	rows := batxFamily()
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	classes, rcs := map[string]int{}, map[int]int{}
	force, stdin, bad := 0, 0, 0
	for _, r := range rows {
		classes[strings.SplitN(r.Desc, ":", 2)[0]]++
		rcs[*r.Expect.RC]++
		if strings.Contains(r.Cmd, " -force ") {
			force++
		}
		if strings.Contains(r.Cmd, "-batch -") {
			stdin++
		}
		if strings.Count(r.Cmd, "'")%2 != 0 || !strings.Contains(r.Cmd, "ip ") {
			bad++
		}
	}
	cases := []struct {
		description string
		got         int
		expected    int
	}{
		{"positive: batches that succeed", rcs[0], 28},
		{"positive: rows that read stdin", stdin, 34},
		{"negative: a returned failure is 1", rcs[1], 5},
		{"negative: an exit() is 255", rcs[255], 3},
		{"negative: no broken quoting", bad, 0},
		{"boundary: the row count", len(rows), 36},
		{"corner: rows with -force", force, 7},
		{"corner: every row has a class", classes["positive"] + classes["negative"] + classes["boundary"] + classes["corner"], 36},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.expected {
				t.Errorf("%d, want %d", tc.got, tc.expected)
			}
		})
	}
}

// TestBatxCmd checks the shell a batch's lines become.
func TestBatxCmd(t *testing.T) {
	tests := []struct {
		description, opts string
		lines             []string
		expected          string
	}{
		{"positive: two lines", "", []string{"a", "b"}, `printf 'a\nb\n' | ip -batch -`},
		{"positive: with options", "-force ", []string{"a"}, `printf 'a\n' | ip -force -batch -`},
		{"negative: no lines is still one, blank", "", nil, `printf '\n' | ip -batch -`},
		{"boundary: a blank first line", "", []string{"", "a"}, `printf '\na\n' | ip -batch -`},
		{"corner: a continued line's backslash is escaped by the row", "", []string{`a \\`}, `printf 'a \\\n' | ip -batch -`},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := batxCmd(tc.opts, tc.lines...); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}
