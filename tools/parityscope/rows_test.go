package main

import (
	"slices"
	"strings"
	"testing"
)

const sampleRows = `package goipparity

import "slices"

type Command struct {
	Name, Slug string
	Setup      []string
}

var commands = withArgs([]Command{
	{Name: "link show", Slug: "link_show"},
	// a comment between rows
	{Name: "-6 rule add pref 1", Slug: "rule_add",
		Setup: ruleSetup},
	{Name: "route add 1", Slug: "route_add", Setup: routeSetup},
})

func withArgs(c []Command) []Command { return c }

var ruleSetup = []string{"rule setup"}

var baseSetup = []string{"base setup"}

var routeSetup = append(slices.Clone(baseSetup), "route setup")

var codeSetup = []string{"code setup"}

var unusedSetup = []string{"unused setup"}

func useIt() []string { return codeSetup }
`

// lineOf is the 1-based line of the first line of src holding sub.
func lineOf(t *testing.T, src, sub string) int {
	t.Helper()
	for i, l := range strings.Split(src, "\n") {
		if strings.Contains(l, sub) {
			return i + 1
		}
	}
	t.Fatalf("%q not in source", sub)
	return 0
}

func TestRowsEffect(t *testing.T) {
	rt, err := readRowTable([]byte(sampleRows))
	if err != nil {
		t.Fatal(err)
	}
	if got := rt.sections(); !slices.Equal(got, []string{"link", "route", "rule"}) {
		t.Fatalf("sections = %v", got)
	}
	tests := []struct {
		description string
		at          string
		lines       int
		expected    effect
	}{
		{"positive: a one-line row", `"link show"`, 1, effect{sections: []string{"link"}}},
		{"positive: the second line of a row, its options skipped", "Setup: ruleSetup}", 1, effect{sections: []string{"rule"}}},
		{"positive: a span over two rows", `"link show"`, 4, effect{sections: []string{"link", "rule"}}},
		{"negative: a comment between rows", "a comment between rows", 1, effect{}},
		{"positive: a setup var, by the row that names it", `"rule setup"`, 1, effect{sections: []string{"rule"}}},
		{"corner: a setup var named through another var", `"base setup"`, 1, effect{sections: []string{"route"}}},
		{"boundary: a var no row or code names", `"unused setup"`, 1, effect{}},
		{"negative: a var a func names", `"code setup"`, 1, effect{all: true}},
		{"negative: a func", "func withArgs", 1, effect{all: true}},
		{"negative: the table's frame", "var commands = withArgs", 1, effect{all: true}},
		{"negative: the row type", "Name, Slug string", 1, effect{all: true}},
		{"boundary: an import", `import "slices"`, 1, effect{}},
		{"boundary: a blank line between declarations", "", 0, effect{}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var spans []span
			if tt.lines > 0 {
				from := lineOf(t, sampleRows, tt.at)
				spans = []span{{from, from + tt.lines - 1}}
			}
			got := rt.rowsEffect(spans)
			if got.all != tt.expected.all || (!got.all && !slices.Equal(got.sections, tt.expected.sections)) {
				t.Errorf("rowsEffect = %+v, expected %+v", got, tt.expected)
			}
		})
	}
}

func TestReadRowTableEmpty(t *testing.T) {
	tests := []struct {
		description string
		src         string
		expectErr   bool
	}{
		{"boundary: a missing file reads empty", "", false},
		{"negative: not Go", "package goipparity\nvar x = {", true},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			rt, err := readRowTable([]byte(tt.src))
			if (err != nil) != tt.expectErr {
				t.Fatalf("err = %v, expected an error: %v", err, tt.expectErr)
			}
			if err == nil && len(rt.rows) != 0 {
				t.Errorf("rows = %v, expected none", rt.rows)
			}
		})
	}
}
