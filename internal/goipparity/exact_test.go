//go:build goip_write

package goipparity

import (
	"strings"
	"testing"
)

// TestAddExact: an Exact row's stdout is held line by line, the "batch: "
// lines the driver adds included.
func TestAddExact(t *testing.T) {
	const a = "blue (id: 1)\nbatch: rc 0\n"
	tests := []struct {
		description    string
		ipA, goip, ipB string
		expected       string // each finding's ref -> sub, joined with "|"
	}{
		{"positive: all three agree", a, a, a, ""},
		{"negative: goip's exit status differs", a, "blue (id: 1)\nbatch: rc 1\n", a, "2: batch: rc 0 -> 2: batch: rc 1"},
		{"negative: ip's own runs differ", a, a, "blue\nbatch: rc 0\n", "1: blue (id: 1) -> 1: blue"},
		{"boundary: nothing printed", "", "", "", ""},
		{"boundary: goip printed nothing", "x\n", "", "x\n", "1: x -> "},
		{"corner: the order of the lines counts", "x\ny\n", "y\nx\n", "x\ny\n", "1: x,2: y -> 1: y,2: x"},
		{"corner: so does space at the end", "x \n", "x\n", "x \n", "1: x  -> 1: x"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			r := StdoutReport{Command: "netns list"}
			addExact(&r, tc.ipA, tc.goip, tc.ipB)
			got := make([]string, 0, len(r.Findings))
			for _, f := range r.Findings {
				got = append(got, f.Ref+" -> "+f.Sub)
			}
			if s := strings.Join(got, "|"); s != tc.expected {
				t.Errorf("got %q, want %q", s, tc.expected)
			}
		})
	}
}
