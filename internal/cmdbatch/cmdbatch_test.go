package cmdbatch

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

// command is one Next result: the words and the line number after it.
type command struct {
	words []string
	line  int
}

func TestReader(t *testing.T) {
	tests := []struct {
		description string
		input       string
		expected    []command
		expectedErr error
	}{
		{"positive: two commands", "link show\naddr show dev lo\n",
			[]command{{[]string{"link", "show"}, 1}, {[]string{"addr", "show", "dev", "lo"}, 2}}, io.EOF},
		{"positive: comments and blank lines are skipped but counted", "# top\n\n  \t\nlink # tail\n",
			[]command{{[]string{"link"}, 4}}, io.EOF},
		{"positive: a continuation joins two lines", "link \\\nshow\naddr\n",
			[]command{{[]string{"link", "show"}, 2}, {[]string{"addr"}, 3}}, io.EOF},
		{"negative: an unterminated quote", "link 'show\n", nil, ErrUnterminated},
		{"negative: a missing continuation drops its line", "link\naddr \\\n",
			[]command{{[]string{"link"}, 1}}, ErrMissingContinuation},
		{"boundary: empty input", "", nil, io.EOF},
		{"boundary: no final newline", "link show",
			[]command{{[]string{"link", "show"}, 1}}, io.EOF},
		{"corner: a hash inside quotes still starts a comment", "link 'a#b'\n", nil, ErrUnterminated},
		{"corner: a backslash without a newline is a word", "link \\ show\n",
			[]command{{[]string{"link", "\\", "show"}, 1}}, io.EOF},
		{"corner: a comment hides its backslash", "link # x \\\nshow\n",
			[]command{{[]string{"link"}, 1}, {[]string{"show"}, 2}}, io.EOF},
		{"corner: a NUL ends the line", "link\x00show\naddr\n",
			[]command{{[]string{"link"}, 1}, {[]string{"addr"}, 2}}, io.EOF},
		{"corner: two continuations in a row", "a \\\nb \\\nc\n",
			[]command{{[]string{"a", "b", "c"}, 3}}, io.EOF},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			r := NewReader(strings.NewReader(tc.input))
			var got []command
			var err error
			for {
				var words []string
				if words, err = r.Next(); err != nil {
					break
				}
				got = append(got, command{words, r.Line()})
			}
			if !errors.Is(err, tc.expectedErr) {
				t.Errorf("err = %v, expected %v", err, tc.expectedErr)
			}
			if !slices.EqualFunc(got, tc.expected, func(a, b command) bool {
				return a.line == b.line && slices.Equal(a.words, b.words)
			}) {
				t.Errorf("commands = %+v, expected %+v", got, tc.expected)
			}
		})
	}
}

func TestSplit(t *testing.T) {
	tests := []struct {
		description string
		input       string
		expected    []string
		expectedErr error
	}{
		{"positive: every separator", "a\tb\rc d\n", []string{"a", "b", "c", "d"}, nil},
		{"positive: both quotes", `"a b" 'c d'`, []string{"a b", "c d"}, nil},
		{"negative: an unterminated double quote", `a "b`, nil, ErrUnterminated},
		{"boundary: empty", "", nil, nil},
		{"boundary: only separators", " \t\n", nil, nil},
		{"boundary: 511 words", strings.Repeat("a ", 511), slices.Repeat([]string{"a"}, 511), nil},
		{"boundary: 512 words", strings.Repeat("a ", 512), nil, ErrTooManyArgs},
		{"corner: an empty quoted word", `a "" b`, []string{"a", "", "b"}, nil},
		{"corner: a closing quote ends the word", `"a"bc`, []string{"a", "bc"}, nil},
		{"corner: a quote inside a word is plain", `a"b c"`, []string{`a"b`, `c"`}, nil},
		{"corner: the other quote inside quotes", `"it's"`, []string{"it's"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, err := Split(tc.input)
			if !errors.Is(err, tc.expectedErr) || !slices.Equal(got, tc.expected) {
				t.Errorf("Split = %q, %v; expected %q, %v", got, err, tc.expected, tc.expectedErr)
			}
		})
	}
}

func TestRest(t *testing.T) {
	r := NewReader(strings.NewReader("route restore\nraw bytes\nmore"))
	if _, err := r.Next(); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(r.Rest())
	if err != nil || string(rest) != "raw bytes\nmore" {
		t.Errorf("Rest = %q, %v", rest, err)
	}
	if _, err := r.Next(); !errors.Is(err, io.EOF) {
		t.Errorf("Next after Rest: %v, expected EOF", err)
	}
}
