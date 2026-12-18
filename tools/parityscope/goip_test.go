package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// sampleGoip is a goip in miniature: a dispatcher, an objects table, a
// writeOps table init fills, two types with a method of the same name, an
// interface call, an implicit String method and dead code.
var sampleGoip = map[string]string{
	"internal/goip/dispatch.go": `package goip

const objRouteCst = "route"

type object struct {
	name string
	run  func([]string) error
}

var objects = []object{
	{name: objRouteCst, run: runRoute},
	{name: "rule", run: runRule},
	{name: "link", run: runLink},
	{name: "mrule", run: runMrule},
	{name: "stats"},
}
`,
	"internal/goip/goip.go": `package goip

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// ErrShared is returned by the dispatcher itself.
var ErrShared = errors.New("shared")

func Run(args []string) int {
	if err := objects[0].run(args); err != nil {
		return exitCodeOf(err)
	}
	return 0
}

func exitCodeOf(err error) int {
	if errors.Is(err, ErrRuleUsage) || errors.Is(err, ErrShared) {
		return 255
	}
	fmt.Println(err, unix.EINVAL)
	return 1
}
`,
	"internal/goip/rule.go": `package goip

import "errors"

var ErrRuleUsage = errors.New("rule usage")

type ruleWrite struct{ n int }

func (w *ruleWrite) parse() error { return helper() }

func (w *ruleWrite) String() string { return "rule" }

type writeTable struct {
	ruleModify func(*ruleWrite) error
}

var writeOps writeTable

func init() { writeOps = writeTable{ruleModify: ruleModify} }

func runRule(args []string) error { return writeOps.ruleModify(&ruleWrite{}) }

func ruleModify(w *ruleWrite) error {
	if w.n < 0 {
		return ErrRuleUsage
	}
	return w.parse()
}

func runMrule(args []string) error { return runRule(args) }
`,
	"internal/goip/link.go": `package goip

type linkArgs struct{}

func (l linkArgs) parse() error { return nil }

func runLink(args []string) error {
	var l linkArgs
	return l.parse()
}

type parser interface{ parse() error }

func viaIface(p parser) error { return p.parse() }

func runRoute(args []string) error { return viaIface(linkArgs{}) }

func helper() error { return nil }

func deadCode() {}
`,
}

func sampleGraph(t *testing.T) goipReach {
	t.Helper()
	files := map[string][]byte{}
	for k, v := range sampleGoip {
		files[k] = []byte(v)
	}
	g, err := buildGoipGraph(files)
	if err != nil {
		t.Fatal(err)
	}
	return newGoipReach(g, []string{"link", "mrule", "route", "rule", "stats"})
}

// declNamed is the sample's declaration Recv.name or name.
func declNamed(t *testing.T, gr goipReach, name string) *decl {
	t.Helper()
	recv, meth, isMethod := strings.Cut(name, ".")
	for _, d := range gr.g.decls {
		if (isMethod && d.recvType == recv && d.name == meth) || (!isMethod && d.recvType == "" && d.name == name) {
			return d
		}
	}
	t.Fatalf("no declaration %s", name)
	return nil
}

func TestGoipEffectOf(t *testing.T) {
	gr := sampleGraph(t)
	tests := []struct {
		description string
		decl        string
		expected    effect
	}{
		{"positive: a write func, through its writeOps field", "ruleModify", effect{sections: []string{"mrule", "rule", "stats"}}},
		{"positive: a method resolved exactly, not by its name", "linkArgs.parse", effect{sections: []string{"link", "route", "stats"}}},
		{"corner: an interface call reaches every method of the name", "ruleWrite.parse", effect{sections: []string{"mrule", "route", "rule", "stats"}}},
		{"corner: a type reached reaches its String (route too: its interface call reaches ruleWrite.parse, so ruleWrite)",
			"ruleWrite.String", effect{sections: []string{"mrule", "route", "rule", "stats"}}},
		{"positive: an object calling another reaches its code", "runMrule", effect{sections: []string{"mrule", "stats"}}},
		{"negative: on goip.Run's own path", "exitCodeOf", effect{all: true}},
		{"corner: a sentinel exitCodeOf compares is read by the sections that return it", "ErrRuleUsage", effect{sections: []string{"mrule", "rule", "stats"}}},
		{"negative: a sentinel only the shared path uses", "ErrShared", effect{all: true}},
		{"negative: the objects table", "objects", effect{all: true}},
		{"negative: an init that fills a table", "init", effect{all: true}},
		{"boundary: dead code", "deadCode", effect{}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got := gr.effectOf(declNamed(t, gr, tt.decl))
			if got.all != tt.expected.all || (!got.all && !slices.Equal(got.sections, tt.expected.sections)) {
				t.Errorf("effectOf(%s) = %+v, expected %+v", tt.decl, got, tt.expected)
			}
		})
	}
}

func TestGoipUnmappedSection(t *testing.T) {
	gr := sampleGraph(t)
	tests := []struct {
		description string
		expected    []string
	}{
		{"corner: an object with no run func is run whenever goip changes", []string{"stats"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if !slices.Equal(gr.unmapped, tt.expected) {
				t.Errorf("unmapped = %v, expected %v", gr.unmapped, tt.expected)
			}
		})
	}
}

func TestGoipEffectSpans(t *testing.T) {
	gr := sampleGraph(t)
	const file = "internal/goip/goip.go"
	src := sampleGoip[file]
	tests := []struct {
		description string
		at          string
		expected    effect
	}{
		{"boundary: an import line", `"golang.org/x/sys/unix"`, effect{}},
		{"negative: the package clause", "package goip", effect{all: true}},
		{"negative: a shared func's body", "fmt.Println(err", effect{all: true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			l := lineOf(t, src, tt.at)
			got := gr.goipEffect(file, []span{{l, l}})
			if got.all != tt.expected.all || (!got.all && !slices.Equal(got.sections, tt.expected.sections)) {
				t.Errorf("goipEffect = %+v, expected %+v", got, tt.expected)
			}
		})
	}
}

func TestBuildGoipGraphErrors(t *testing.T) {
	tests := []struct {
		description string
		files       map[string][]byte
		expectedErr error
	}{
		{"negative: no objects table", map[string][]byte{"internal/goip/a.go": []byte("package goip\n")}, errNoObjects},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if _, err := buildGoipGraph(tt.files); !errors.Is(err, tt.expectedErr) {
				t.Errorf("err = %v, expected %v", err, tt.expectedErr)
			}
		})
	}
	t.Run("negative: not Go", func(t *testing.T) {
		if _, err := buildGoipGraph(map[string][]byte{"internal/goip/a.go": []byte("package goip\nfunc {")}); err == nil {
			t.Error("no error")
		}
	})
}

func TestStubImporter(t *testing.T) {
	tests := []struct {
		description string
		path        string
		expected    string
	}{
		{"positive: the last element", "golang.org/x/sys/unix", "unix"},
		{"corner: a major version suffix", "github.com/a/b/v2", "b"},
		{"corner: a dash", "example.com/go-thing", "go_thing"},
		{"boundary: a one-element path", "fmt", "fmt"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			p, err := stubImporter{}.Import(tt.path)
			if err != nil {
				t.Fatal(err)
			}
			if p.Name() != tt.expected || !p.Complete() {
				t.Errorf("Import(%q) = %s (complete %v), expected %s", tt.path, p.Name(), p.Complete(), tt.expected)
			}
		})
	}
}
