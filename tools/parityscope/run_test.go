package main

import (
	"bytes"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeInputs serves one version of the sample tree as both old and new,
// with the diffs given.
func fakeInputs(diffs []fileDiff, oldTree, newTree map[string]string) inputs {
	read := func(tree map[string]string) func(string) ([]byte, error) {
		return func(p string) ([]byte, error) { return []byte(tree[p]), nil }
	}
	goip := func(tree map[string]string) func() (map[string][]byte, error) {
		return func() (map[string][]byte, error) {
			out := map[string][]byte{}
			for p, s := range tree {
				if strings.HasPrefix(p, goipPkgCst+"/") {
					out[p] = []byte(s)
				}
			}
			return out, nil
		}
	}
	return inputs{
		diffs:   diffs,
		oldFile: read(oldTree),
		newFile: read(newTree),
		oldGoip: goip(oldTree),
		newGoip: goip(newTree),
		guest:   guest{closure: map[string]bool{"internal/goip": true, "pkg/xtcpnl": true}},
	}
}

func sampleTree() map[string]string {
	tree := maps.Clone(sampleGoip)
	tree[commandsFileCst] = sampleRows
	tree[allowlistFileCst] = sampleAllowlist
	return tree
}

// changeAt is a one-line change at the line of src holding sub.
func changeAt(t *testing.T, path, src, sub string) fileDiff {
	t.Helper()
	l := lineOf(t, src, sub)
	return fileDiff{path: path, hunks: []hunk{{oldSpan: span{l, l}, newSpan: span{l, l}, removed: []string{"x"}, added: []string{"y"}}}}
}

func TestComputeScope(t *testing.T) {
	tree := sampleTree()
	doc := fileDiff{path: "docs/x.md", hunks: []hunk{{oldSpan: span{1, 1}, newSpan: span{1, 1}, removed: []string{"a"}, added: []string{"b"}}}}
	tests := []struct {
		description string
		diffs       []fileDiff
		expected    string
	}{
		{"boundary: no change", nil, scopeNoneCst},
		{"negative: docs only", []fileDiff{doc}, scopeNoneCst},
		{"positive: a rule row and the rule write path", []fileDiff{doc,
			changeAt(t, commandsFileCst, sampleRows, `"-6 rule add pref 1"`),
			changeAt(t, "internal/goip/rule.go", sampleGoip["internal/goip/rule.go"], "func ruleModify")},
			"rule"}, // the sample rows have no mrule or stats section
		{"positive: a gated command alone", []fileDiff{changeAt(t, allowlistFileCst, sampleAllowlist, `"link show"`)}, "link"},
		{"negative: a shared goip func", []fileDiff{changeAt(t, "internal/goip/goip.go", sampleGoip["internal/goip/goip.go"], "fmt.Println")}, scopeAllCst},
		{"negative: an encoder", []fileDiff{{path: "pkg/xtcpnl/encode.go"}}, scopeAllCst},
		{"negative: nix", []fileDiff{{path: "nix/microvms/lib.nix"}}, scopeAllCst},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			total, reports, err := computeScope(fakeInputs(tt.diffs, tree, tree))
			if err != nil {
				t.Fatal(err)
			}
			if got := scopeLine(total); got != tt.expected {
				t.Errorf("scope = %q, expected %q", got, tt.expected)
			}
			if len(reports) != len(tt.diffs) {
				t.Errorf("%d reports for %d paths", len(reports), len(tt.diffs))
			}
		})
	}
}

func TestComputeScopeDeletedRow(t *testing.T) {
	newTree := sampleTree()
	oldTree := sampleTree()
	// The old table had a netns row the new one dropped: the deletion is
	// read in the old file.
	oldTree[commandsFileCst] = strings.Replace(sampleRows, "\t{Name: \"link show\"",
		"\t{Name: \"netns list\", Slug: \"netns_list\"},\n\t{Name: \"link show\"", 1)
	l := lineOf(t, oldTree[commandsFileCst], `"netns list"`)
	tests := []struct {
		description string
		diffs       []fileDiff
		expected    string
	}{
		{"corner: a deleted row runs its section", []fileDiff{{path: commandsFileCst, hunks: []hunk{
			{oldSpan: span{l, l}, newSpan: span{l - 1, l - 2}, removed: []string{`{Name: "netns list"…`}}}}}, "netns"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			total, _, err := computeScope(fakeInputs(tt.diffs, oldTree, newTree))
			if err != nil {
				t.Fatal(err)
			}
			if got := scopeLine(total); got != tt.expected {
				t.Errorf("scope = %q, expected %q", got, tt.expected)
			}
		})
	}
}

// TestRunInGitRepo drives the binary's run() over a real git repository:
// a base commit, then a working-tree change to a row.
func TestRunInGitRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	tree := sampleTree()
	tree["go.mod"] = "module example.com/m\n\ngo 1.27\n"
	tree["cmd/goip/main.go"] = "package main\nimport \"example.com/m/internal/goip\"\nfunc main() { goip.Run(nil) }\n"
	tree["cmd/goip-parity/main.go"] = "package main\nfunc main() {}\n"
	tree["cmd/goip-parity-run/main.go"] = "package main\nfunc main() {}\n"
	write := func(p, s string) {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for p, s := range tree {
		write(p, s)
	}
	gitDo := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	gitDo("init", "-q", "-b", "main")
	gitDo("add", "-A")
	gitDo("commit", "-q", "-m", "base")
	tests := []struct {
		description string
		edit        func()
		expected    string
		expectedRC  int
	}{
		{"boundary: a clean tree", func() {}, scopeNoneCst, 0},
		{"positive: a link row edited in the working tree", func() {
			write(commandsFileCst, strings.Replace(sampleRows, `"link show"`, `"link show dev d0"`, 1))
		}, "link", 0},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			tt.edit()
			var stdout, stderr bytes.Buffer
			rc := run([]string{"-base", "main", "-C", dir}, &stdout, &stderr)
			if rc != tt.expectedRC || strings.TrimSpace(stdout.String()) != tt.expected {
				t.Errorf("rc %d stdout %q, expected %d %q; stderr:\n%s", rc, stdout.String(), tt.expectedRC, tt.expected, stderr.String())
			}
		})
	}
}

func TestRunUsage(t *testing.T) {
	tests := []struct {
		description string
		args        []string
		expectedRC  int
	}{
		{"negative: no -base", nil, 2},
		{"negative: a stray argument", []string{"-base", "main", "extra"}, 2},
		{"negative: an unknown flag", []string{"-nope"}, 2},
		{"negative: not a repository", []string{"-base", "main", "-C", "/nonexistent-parityscope"}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if rc := run(tt.args, &stdout, &stderr); rc != tt.expectedRC {
				t.Errorf("rc = %d, expected %d; stderr %s", rc, tt.expectedRC, stderr.String())
			}
		})
	}
}
