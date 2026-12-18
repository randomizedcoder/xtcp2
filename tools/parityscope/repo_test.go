package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoRoot is the checkout this package sits in.
const repoRoot = "../.."

// nixRepoPath is a `../../path` (from nix/microvms) or `../path` (from nix/)
// reference to a file outside nix/, cut at the first interpolation.
var nixRepoPath = regexp.MustCompile(`(?:\.\./)+([A-Za-z_][A-Za-z0-9_./-]*)`)

// TestGuestPathsCoverNix holds guestPaths to the nix the parity guest is
// built from: every repo path outside nix/ that the VM nix or the binaries'
// nix names must be a whole-run path, else a change to it would be scoped
// to nothing.
func TestGuestPathsCoverNix(t *testing.T) {
	g := guest{closure: map[string]bool{}}
	tests := []struct {
		description string
		glob        string
		up          string
	}{
		{"positive: the VM definitions", "nix/microvms/*.nix", "../../"},
		{"positive: the binaries' build", "nix/binaries.nix", "../"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			files, err := filepath.Glob(filepath.Join(repoRoot, tt.glob))
			if err != nil || len(files) == 0 {
				t.Fatalf("glob %s: %v (%d files)", tt.glob, err, len(files))
			}
			seen := 0
			for _, f := range files {
				src, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range nixRepoPath.FindAllStringSubmatch(string(src), -1) {
					if !strings.HasPrefix(m[0], tt.up) || strings.HasPrefix(m[0], tt.up+"../") {
						continue
					}
					p := strings.TrimSuffix(m[1], "/")
					seen++
					if k, why := g.classify(p); k != kindAll && !underAny(p, guestPaths) {
						t.Errorf("%s names %s, which the scope reads as %v (%s): add it to guestPaths", f, p, k, why)
					}
				}
			}
			if seen == 0 {
				t.Errorf("%s: no repo paths found; the pattern has drifted", tt.glob)
			}
		})
	}
}

// TestRealGoipGraph pins the scope against the real goip: every row section
// has an object with a run func, the shared path stays a small part of the
// package (the graph collapsing into "everything is shared" would make every
// goip change a full run), and the rule write path is rule's and mrule's.
func TestRealGoipGraph(t *testing.T) {
	files := map[string][]byte{}
	ents, err := os.ReadDir(filepath.Join(repoRoot, goipPkgCst))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if isGoipSource(e.Name()) {
			p := goipPkgCst + "/" + e.Name()
			b, err := os.ReadFile(filepath.Join(repoRoot, p))
			if err != nil {
				t.Fatal(err)
			}
			files[p] = b
		}
	}
	g, err := buildGoipGraph(files)
	if err != nil {
		t.Fatal(err)
	}
	rowsSrc, err := os.ReadFile(filepath.Join(repoRoot, commandsFileCst))
	if err != nil {
		t.Fatal(err)
	}
	rt, err := readRowTable(rowsSrc)
	if err != nil {
		t.Fatal(err)
	}
	gr := newGoipReach(g, rt.sections())
	if len(gr.unmapped) != 0 {
		t.Errorf("sections with no goip object: %v", gr.unmapped)
	}
	const maxCommonShare = 4 // at most a quarter of goip on every row's path
	if len(gr.common)*maxCommonShare > len(g.decls) {
		t.Errorf("goip.Run reaches %d of %d declarations on its own", len(gr.common), len(g.decls))
	}
	tests := []struct {
		description string
		recvType    string
		name        string
		in, notIn   []string
	}{
		{"positive: rule's write, reached by rule and by mrule through runRule", "", "ruleModify", []string{"rule", "mrule"}, []string{"link", "addr", "xfrm"}},
		{"positive: link's write is link's", "", "linkWrite", []string{"link"}, []string{"rule", "xfrm"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var d *decl
			for _, x := range g.decls {
				if x.name == tt.name && x.recvType == tt.recvType {
					d = x
				}
			}
			if d == nil {
				t.Fatalf("no %s in goip", tt.name)
			}
			if gr.common[d] {
				t.Fatalf("%s is on goip.Run's own path", tt.name)
			}
			for _, s := range tt.in {
				if !gr.sections[s][d] {
					t.Errorf("section %s does not reach %s", s, tt.name)
				}
			}
			for _, s := range tt.notIn {
				if gr.sections[s][d] {
					t.Errorf("section %s reaches %s", s, tt.name)
				}
			}
		})
	}
}

// TestStdlibOnly keeps the tool buildable on its own: nix/goip-parity-scope.nix
// compiles its non-test sources under a module of their own, with no
// dependencies.
func TestStdlibOnly(t *testing.T) {
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), testSuffixCst) {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, im := range f.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			if first, _, _ := strings.Cut(p, "/"); strings.Contains(first, ".") {
				t.Errorf("%s imports %s: the tool must build from the standard library alone", e.Name(), p)
			}
		}
	}
	if checked == 0 {
		t.Error("no sources read")
	}
}
