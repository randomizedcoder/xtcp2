package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// errBadHunk is a `@@` line that is not `@@ -a[,b] +c[,d] @@`.
var errBadHunk = errors.New("bad hunk header")

// span is a run of lines, 1-based and inclusive.
type span struct {
	from, to int
}

func (s span) overlaps(from, to int) bool {
	return s.from <= to && from <= s.to
}

// hunk is one `git diff -U0` hunk: where it sits on each side and the lines
// it removed and added.
type hunk struct {
	oldSpan, newSpan span
	removed, added   []string
}

// fileDiff is one file's hunks. A binary file, or one only renamed or
// re-moded, has none; its path alone decides what it affects.
type fileDiff struct {
	path  string
	hunks []hunk
}

// parseDiff reads `git diff -U0 --no-renames` output. A file that was
// deleted keeps its old path, a new one its new path.
func parseDiff(text string) ([]fileDiff, error) {
	var files []fileDiff
	var cur *fileDiff
	var h *hunk
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
			files = append(files, fileDiff{path: diffGitPath(line)})
			cur, h = &files[len(files)-1], nil
		case cur == nil:
			continue
		case strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
			if h == nil {
				if p := diffSidePath(line[4:]); p != "" {
					cur.path = p
				}
				continue
			}
			addHunkLine(h, line)
		case strings.HasPrefix(line, "@@ "):
			nh, err := parseHunkHeader(line)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", cur.path, err)
			}
			cur.hunks = append(cur.hunks, nh)
			h = &cur.hunks[len(cur.hunks)-1]
		case h != nil:
			addHunkLine(h, line)
		}
	}
	return files, nil
}

func addHunkLine(h *hunk, line string) {
	switch {
	case strings.HasPrefix(line, "-"):
		h.removed = append(h.removed, line[1:])
	case strings.HasPrefix(line, "+"):
		h.added = append(h.added, line[1:])
	}
}

// diffGitPath is the b/ path of a `diff --git a/x b/x` line; diffSidePath
// replaces it with the ---/+++ path that exists, which is the only one for
// a deleted or added file.
func diffGitPath(line string) string {
	rest := strings.TrimPrefix(line, "diff --git ")
	if i := strings.LastIndex(rest, " b/"); i >= 0 {
		return rest[i+len(" b/"):]
	}
	return rest
}

func diffSidePath(p string) string {
	if p == "/dev/null" {
		return ""
	}
	if _, rest, ok := strings.Cut(p, "/"); ok {
		return rest
	}
	return p
}

// parseHunkHeader reads `@@ -a[,b] +c[,d] @@`. A count left out is 1.
func parseHunkHeader(line string) (hunk, error) {
	f := strings.Fields(line)
	if len(f) < 3 || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
		return hunk{}, fmt.Errorf("%q: %w", line, errBadHunk)
	}
	oldSpan, err := hunkSpan(f[1][1:])
	if err != nil {
		return hunk{}, fmt.Errorf("%q: %w", line, err)
	}
	newSpan, err := hunkSpan(f[2][1:])
	if err != nil {
		return hunk{}, fmt.Errorf("%q: %w", line, err)
	}
	return hunk{oldSpan: oldSpan, newSpan: newSpan}, nil
}

func hunkSpan(s string) (span, error) {
	startText, countText, hasCount := strings.Cut(s, ",")
	start, err := strconv.Atoi(startText)
	if err != nil {
		return span{}, errBadHunk
	}
	count := 1
	if hasCount {
		if count, err = strconv.Atoi(countText); err != nil {
			return span{}, errBadHunk
		}
	}
	return span{from: start, to: start + count - 1}, nil
}

// commentOnly reports whether a hunk changes only blank lines and line
// comments. A build constraint or other //go: directive is code.
func (h hunk) commentOnly() bool {
	for _, set := range [][]string{h.removed, h.added} {
		for _, l := range set {
			if !isCommentText(l) {
				return false
			}
		}
	}
	return true
}

// isCommentText reports whether a source line is blank or a line comment
// that is not a //go: directive.
func isCommentText(l string) bool {
	t := strings.TrimSpace(l)
	return t == "" || (strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "//go:"))
}

// codeSpans are the spans of fd's hunks that change code, on each side: a
// hunk's old span when it removed lines, its new span when it added some.
// A pure deletion is read in the old file, where the deleted lines are, and
// a pure addition in the new one.
func (fd fileDiff) codeSpans() (oldSpans, newSpans []span) {
	for _, h := range fd.hunks {
		if h.commentOnly() {
			continue
		}
		if len(h.removed) > 0 {
			oldSpans = append(oldSpans, h.oldSpan)
		}
		if len(h.added) > 0 {
			newSpans = append(newSpans, h.newSpan)
		}
	}
	return oldSpans, newSpans
}

// lineSpans are the code lines of fd's hunks, one span each, on each side.
// A line that only gained or lost a trailing comma is dropped from both:
// appending to a JSON array re-commas the element before it, which is no
// change to that element.
func (fd fileDiff) lineSpans() (oldSpans, newSpans []span) {
	for _, h := range fd.hunks {
		if h.commentOnly() {
			continue
		}
		recomma := map[string]bool{}
		for _, r := range h.removed {
			for _, a := range h.added {
				if a == r+"," || r == a+"," {
					recomma[r], recomma[a] = true, true
				}
			}
		}
		for i, r := range h.removed {
			if !recomma[r] {
				oldSpans = append(oldSpans, span{from: h.oldSpan.from + i, to: h.oldSpan.from + i})
			}
		}
		for i, a := range h.added {
			if !recomma[a] {
				newSpans = append(newSpans, span{from: h.newSpan.from + i, to: h.newSpan.from + i})
			}
		}
	}
	return oldSpans, newSpans
}
