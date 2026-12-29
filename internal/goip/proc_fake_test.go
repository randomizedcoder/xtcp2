package goip

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// fakeProc points procDir at a new directory holding files, each a path
// below it and its text.
func fakeProc(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		writeFile(t, filepath.Join(dir, name), text)
	}
	old := procDir
	procDir = dir
	t.Cleanup(func() { procDir = old })
	return dir
}

// writeFile writes a file and the directories above it.
func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// linkFile makes path a hard link to target: one inode, two names, as a
// bound namespace file and /proc/PID/ns/net are.
func linkFile(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(target, path); err != nil {
		t.Fatal(err)
	}
}

// sortedLines is s with its lines in order, for output in readdir's.
func sortedLines(s string) string {
	lines := strings.SplitAfter(s, "\n")
	sort.Strings(lines)
	return strings.Join(lines, "")
}
