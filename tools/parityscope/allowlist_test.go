package main

import (
	"errors"
	"slices"
	"testing"
)

const sampleAllowlist = `{
  "_comment": [
    "prose the comparator never reads"
  ],
  "entries": [
    {
      "command": "-j netns list-id",
      "reason": "an entry's reason"
    }
  ],
  "gated_commands": [
    "link show",
    "rule add pref 1",
    "bogus thing"
  ],
  "other": [
    "a key the scope does not read"
  ]
}
`

func TestAllowlistEffect(t *testing.T) {
	items, err := readAllowlist([]byte(sampleAllowlist))
	if err != nil {
		t.Fatal(err)
	}
	known := []string{"link", "netns", "rule"}
	tests := []struct {
		description string
		at          string
		expected    effect
	}{
		{"positive: a gated command", `"rule add pref 1"`, effect{sections: []string{"rule"}}},
		{"positive: an entry's reason, by its command", `"an entry's reason"`, effect{sections: []string{"netns"}}},
		{"negative: prose", "prose the comparator", effect{}},
		{"negative: a key the scope does not read", "a key the scope", effect{all: true}},
		{"negative: a command that names no section", `"bogus thing"`, effect{all: true}},
		{"negative: the frame between keys", `"gated_commands": [`, effect{all: true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			l := lineOf(t, sampleAllowlist, tt.at)
			got := allowlistEffect(items, []span{{l, l}}, known)
			if got.all != tt.expected.all || (!got.all && !slices.Equal(got.sections, tt.expected.sections)) {
				t.Errorf("allowlistEffect = %+v, expected %+v", got, tt.expected)
			}
		})
	}
}

func TestReadAllowlistShape(t *testing.T) {
	tests := []struct {
		description string
		src         string
		expectedN   int
		expectedErr error
	}{
		{"positive: the sample", sampleAllowlist, 6, nil},
		{"boundary: a missing file reads empty", "", 0, nil},
		{"boundary: empty arrays", `{"gated_commands": []}`, 0, nil},
		{"negative: a top-level array", `["x"]`, 0, errAllowlistShape},
		{"negative: a key holding a string", `{"k": "v"}`, 0, errAllowlistShape},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, err := readAllowlist([]byte(tt.src))
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("err = %v, expected %v", err, tt.expectedErr)
			}
			if len(got) != tt.expectedN {
				t.Errorf("%d items, expected %d: %+v", len(got), tt.expectedN, got)
			}
		})
	}
}
