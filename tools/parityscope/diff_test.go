package main

import (
	"errors"
	"slices"
	"testing"
)

const sampleDiff = `diff --git a/docs/a.md b/docs/a.md
index 1..2 100644
--- a/docs/a.md
+++ b/docs/a.md
@@ -3 +3 @@ heading
-old
+new
diff --git a/internal/goip/gone.go b/internal/goip/gone.go
deleted file mode 100644
--- a/internal/goip/gone.go
+++ /dev/null
@@ -1,2 +0,0 @@
-package goip
--- a line that starts with two dashes
diff --git a/internal/goip/new.go b/internal/goip/new.go
new file mode 100644
--- /dev/null
+++ b/internal/goip/new.go
@@ -0,0 +1,2 @@
+package goip
+++ a line that starts with two pluses
diff --git a/pkg/x/blob.pcap b/pkg/x/blob.pcap
Binary files a/pkg/x/blob.pcap and b/pkg/x/blob.pcap differ
`

func TestParseDiff(t *testing.T) {
	files, err := parseDiff(sampleDiff)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		description string
		index       int
		expected    fileDiff
	}{
		{"positive: a one-line change, counts left out", 0, fileDiff{path: "docs/a.md", hunks: []hunk{
			{oldSpan: span{3, 3}, newSpan: span{3, 3}, removed: []string{"old"}, added: []string{"new"}}}}},
		{"corner: a deleted file keeps its old path; a removed line starting -- is content", 1, fileDiff{path: "internal/goip/gone.go", hunks: []hunk{
			{oldSpan: span{1, 2}, newSpan: span{0, -1}, removed: []string{"package goip", "-- a line that starts with two dashes"}}}}},
		{"corner: an added file; an added line starting ++ is content", 2, fileDiff{path: "internal/goip/new.go", hunks: []hunk{
			{oldSpan: span{0, -1}, newSpan: span{1, 2}, added: []string{"package goip", "++ a line that starts with two pluses"}}}}},
		{"boundary: a binary file has no hunks", 3, fileDiff{path: "pkg/x/blob.pcap"}},
	}
	if len(files) != len(tests) {
		t.Fatalf("parseDiff: %d files, expected %d: %+v", len(files), len(tests), files)
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got := files[tt.index]
			if got.path != tt.expected.path || len(got.hunks) != len(tt.expected.hunks) {
				t.Fatalf("got %+v, expected %+v", got, tt.expected)
			}
			for i, h := range got.hunks {
				w := tt.expected.hunks[i]
				if h.oldSpan != w.oldSpan || h.newSpan != w.newSpan || !slices.Equal(h.removed, w.removed) || !slices.Equal(h.added, w.added) {
					t.Errorf("hunk %d = %+v, expected %+v", i, h, w)
				}
			}
		})
	}
}

func TestParseHunkHeader(t *testing.T) {
	tests := []struct {
		description string
		line        string
		expected    hunk
		expectedErr error
	}{
		{"positive: both counts", "@@ -10,3 +12,4 @@ func f()", hunk{oldSpan: span{10, 12}, newSpan: span{12, 15}}, nil},
		{"boundary: counts left out are 1", "@@ -7 +9 @@", hunk{oldSpan: span{7, 7}, newSpan: span{9, 9}}, nil},
		{"boundary: a zero count is an empty span", "@@ -5,0 +6,2 @@", hunk{oldSpan: span{5, 4}, newSpan: span{6, 7}}, nil},
		{"negative: no new side", "@@ -1,2 @@", hunk{}, errBadHunk},
		{"negative: a word for a line", "@@ -a,2 +1 @@", hunk{}, errBadHunk},
		{"negative: a word for a count", "@@ -1,b +1 @@", hunk{}, errBadHunk},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, err := parseHunkHeader(tt.line)
			if !errors.Is(err, tt.expectedErr) {
				t.Fatalf("err = %v, expected %v", err, tt.expectedErr)
			}
			if got.oldSpan != tt.expected.oldSpan || got.newSpan != tt.expected.newSpan {
				t.Errorf("got %+v, expected %+v", got, tt.expected)
			}
		})
	}
}

func TestCodeSpans(t *testing.T) {
	tests := []struct {
		description string
		hunks       []hunk
		expectedOld []span
		expectedNew []span
	}{
		{"positive: a changed line is read on both sides",
			[]hunk{{oldSpan: span{4, 4}, newSpan: span{4, 4}, removed: []string{"x := 1"}, added: []string{"x := 2"}}},
			[]span{{4, 4}}, []span{{4, 4}}},
		{"corner: a pure deletion is read only in the old file",
			[]hunk{{oldSpan: span{4, 6}, newSpan: span{3, 2}, removed: []string{"a", "b", "c"}}},
			[]span{{4, 6}}, nil},
		{"corner: a pure addition is read only in the new file",
			[]hunk{{oldSpan: span{3, 2}, newSpan: span{4, 5}, added: []string{"a", "b"}}},
			nil, []span{{4, 5}}},
		{"negative: comments and blanks only are no change",
			[]hunk{{oldSpan: span{1, 2}, newSpan: span{1, 2}, removed: []string{"// old", ""}, added: []string{"\t// new", "  "}}},
			nil, nil},
		{"corner: a //go: directive is code",
			[]hunk{{oldSpan: span{1, 1}, newSpan: span{1, 1}, removed: []string{"//go:build a"}, added: []string{"//go:build b"}}},
			[]span{{1, 1}}, []span{{1, 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			o, n := fileDiff{hunks: tt.hunks}.codeSpans()
			if !slices.Equal(o, tt.expectedOld) || !slices.Equal(n, tt.expectedNew) {
				t.Errorf("codeSpans = %v, %v; expected %v, %v", o, n, tt.expectedOld, tt.expectedNew)
			}
		})
	}
}

func TestLineSpans(t *testing.T) {
	tests := []struct {
		description string
		hunks       []hunk
		expectedOld []span
		expectedNew []span
	}{
		{"positive: an appended element is its own line; the re-commaed one before it is dropped",
			[]hunk{{oldSpan: span{9, 9}, newSpan: span{9, 10}, removed: []string{`    "a"`}, added: []string{`    "a",`, `    "b"`}}},
			nil, []span{{10, 10}}},
		{"positive: a removed last element; the comma it leaves is dropped",
			[]hunk{{oldSpan: span{9, 10}, newSpan: span{9, 9}, removed: []string{`    "a",`, `    "b"`}, added: []string{`    "a"`}}},
			[]span{{10, 10}}, nil},
		{"negative: a changed element is read on both sides",
			[]hunk{{oldSpan: span{3, 3}, newSpan: span{3, 3}, removed: []string{`    "a",`}, added: []string{`    "c",`}}},
			[]span{{3, 3}}, []span{{3, 3}}},
		{"boundary: no hunks", nil, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			o, n := fileDiff{hunks: tt.hunks}.lineSpans()
			if !slices.Equal(o, tt.expectedOld) || !slices.Equal(n, tt.expectedNew) {
				t.Errorf("lineSpans = %v, %v; expected %v, %v", o, n, tt.expectedOld, tt.expectedNew)
			}
		})
	}
}
