package jsonw

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFormat checks json_writer's compact document and its -p layout, as
// 7.3.0 writes them.
//
//	go test ./internal/jsonw/ -run TestFormat
func TestFormat(t *testing.T) {
	tests := []struct {
		description string
		in          string
		compact     string
		expected    string // under -p
	}{
		{"positive: objects in an array share a line", `[{"a":1},{"b":2}]`, `[{"a":1},{"b":2}]`,
			"[ {\n        \"a\": 1\n    },{\n        \"b\": 2\n    } ]"},
		{"positive: scalars in an array share one too", `{"f":["UP","LOWER_UP"]}`, `{"f":["UP","LOWER_UP"]}`,
			"{\n    \"f\": [ \"UP\",\"LOWER_UP\" ]\n}"},
		{"positive: a nested object", `{"a":{"b":{"c":null}},"d":true}`, `{"a":{"b":{"c":null}},"d":true}`,
			"{\n    \"a\": {\n        \"b\": {\n            \"c\": null\n        }\n    },\n    \"d\": true\n}"},
		{"boundary: an empty array", `[]`, `[]`, `[ ]`},
		{"boundary: an empty object", `{}`, `{}`, `{}`},
		{"boundary: empty objects in an array", `[{},{}]`, `[{},{}]`, `[ {},{} ]`},
		{"boundary: an empty array as a member", `{"a":[],"b":1}`, `{"a":[],"b":1}`, "{\n    \"a\": [ ],\n    \"b\": 1\n}"},
		{"boundary: no document", ``, ``, ``},
		{"boundary: a scalar alone", `-1.5`, `-1.5`, `-1.5`},
		{"corner: arrays in an array", `[[1,2],[]]`, `[[1,2],[]]`, `[ [ 1,2 ],[ ] ]`},
		{"corner: brackets, commas and colons in a string", `{"a[{,":"}],: y"}`, `{"a[{,":"}],: y"}`, "{\n    \"a[{,\": \"}],: y\"\n}"},
		{"corner: an escaped quote and a last backslash", `["a\"b","c\\"]`, `["a\"b","c\\"]`, `[ "a\"b","c\\" ]`},
		{"corner: encoding/json's extra escapes come off", `["\u003ca\u003e\u0026\u2028"]`, "[\"<a>&\u2028\"]", "[ \"<a>&\u2028\" ]"},
		{"corner: a backslash before u003c is text", `["\\u003c"]`, `["\\u003c"]`, `[ "\\u003c" ]`},
		{"corner: DEL and a control byte are escaped", "[\"\x7f\\u0001\"]", `["\u007f\u0001"]`, `[ "\u007f\u0001" ]`},
		{"corner: a surrogate pair", `["\ud83d\ude00"]`, "[\"\U0001F600\"]", "[ \"\U0001F600\" ]"},
		{"corner: bytes that are not UTF-8 pass", "[\"\xff\"]", "[\"\xff\"]", "[ \"\xff\" ]"},
		{"negative: the input's own whitespace is dropped", "[ {\n \"a\" : 1 } ,\t2 ]\n", `[{"a":1},2]`, "[ {\n        \"a\": 1\n    },2 ]"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := string(Format([]byte(tc.in), false)); got != tc.compact {
				t.Errorf("compact\n got %q\nwant %q", got, tc.compact)
			}
			pretty := string(Format([]byte(tc.in), true))
			if pretty != tc.expected {
				t.Errorf("under -p\n got %q\nwant %q", pretty, tc.expected)
			}
			if again := string(Format([]byte(pretty), true)); again != tc.expected {
				t.Errorf("laid out twice\n got %q\nwant %q", again, tc.expected)
			}
		})
	}
}

// useArrayLines sets ArrayLines for one test. Those that call it do not run
// in parallel.
func useArrayLines(t *testing.T) {
	t.Helper()
	prev := ArrayLines
	t.Cleanup(func() { ArrayLines = prev })
	ArrayLines = true
}

// TestFormatArrayLines is the -p layout of 7.4.0's json_writer, and that the
// compact document has none.
//
//	go test ./internal/jsonw/ -run TestFormatArrayLines
func TestFormatArrayLines(t *testing.T) {
	useArrayLines(t)
	tests := []struct{ description, in, expected string }{
		{"positive: objects in an array", `[{"a":1},{"b":2}]`,
			"[\n    {\n        \"a\": 1\n    },\n    {\n        \"b\": 2\n    }\n]"},
		{"positive: scalars in an array", `{"f":["UP","LOWER_UP"]}`,
			"{\n    \"f\": [\n        \"UP\",\n        \"LOWER_UP\"\n    ]\n}"},
		{"positive: a nested object, on its name's line", `{"a":{"b":null},"d":true}`,
			"{\n    \"a\": {\n        \"b\": null\n    },\n    \"d\": true\n}"},
		{"boundary: an empty array", `[]`, `[]`},
		{"boundary: an empty object", `{}`, `{}`},
		{"boundary: empty objects in an array", `[{},{}]`, "[\n    {},\n    {}\n]"},
		{"boundary: empty containers as members", `{"a":[],"b":{},"c":1}`, "{\n    \"a\": [],\n    \"b\": {},\n    \"c\": 1\n}"},
		{"boundary: no document", ``, ``},
		{"boundary: a scalar alone", `-1.5`, `-1.5`},
		{"corner: arrays in an array", `[[1,2],[]]`, "[\n    [\n        1,\n        2\n    ],\n    []\n]"},
		{"corner: brackets, commas and colons in a string", `{"a[{,":"}],: y"}`, "{\n    \"a[{,\": \"}],: y\"\n}"},
		{"negative: the input's own whitespace is dropped", "[ {\n \"a\" : 1 } ,\t2 ]\n", "[\n    {\n        \"a\": 1\n    },\n    2\n]"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got := string(Format([]byte(tc.in), true))
			if got != tc.expected {
				t.Errorf("under -p\n got %q\nwant %q", got, tc.expected)
			}
			if again := string(Format([]byte(got), true)); again != tc.expected {
				t.Errorf("laid out twice\n got %q\nwant %q", again, tc.expected)
			}
			l := Layout{}
			if plain, want := string(l.Document(nil, []byte(tc.in))), string(Format([]byte(tc.in), false)); plain != want {
				t.Errorf("compact by Layout\n got %q\nwant %q", plain, want)
			}
		})
	}
}

// TestFormatMalformed checks that a cut-short document neither panics nor
// loops: Format is only given valid ones.
//
//	go test ./internal/jsonw/ -run TestFormatMalformed
func TestFormatMalformed(t *testing.T) {
	tests := []struct{ description, in, expected string }{
		{"negative: an open string", `["ab`, `["a"`},
		{"negative: a quote alone", `"`, `""`},
		{"negative: a lone closer", `]`, `]`},
		{"boundary: a cut unicode escape", `["\u00"]`, "[\"\\u0000\"]"},
		{"corner: a high surrogate alone", `["\ud83d"]`, "[\"\uFFFD\"]"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := string(Format([]byte(tc.in), false)); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// TestFormatCorpus lays out what `ip -p -j` printed again, from the compact
// form, and wants the same bytes.
//
//	go test ./internal/jsonw/ -run TestFormatCorpus
func TestFormatCorpus(t *testing.T) {
	outs, err := filepath.Glob(filepath.Join("..", "..", "pkg", "xtcpnl", "testdata", "7_3_1", "ws", "numx", "pretty-*", "ip.out"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range outs {
		name := filepath.Base(filepath.Dir(p))
		t.Run("positive: "+name+" expects ip's bytes", func(t *testing.T) {
			want, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, want); err != nil {
				// -p without -j, and mptcp limits, print text.
				if name != "pretty-link-text" && name != "pretty-mptcp-limits" {
					t.Fatal(err)
				}
				return
			}
			n++
			if got := string(Format(compact.Bytes(), true)) + "\n"; got != string(want) {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			if got := string(Format(want, false)); !strings.EqualFold(got, compact.String()) {
				t.Errorf("compact\n got %s\nwant %s", got, compact.String())
			}
		})
	}
	if n < 30 {
		t.Errorf("%d documents, want 30 or more", n)
	}
}
