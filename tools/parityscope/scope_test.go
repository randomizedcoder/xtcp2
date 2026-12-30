package main

import (
	"errors"
	"slices"
	"testing"
	"testing/fstest"
)

func TestClassify(t *testing.T) {
	g := guest{
		closure:  map[string]bool{"cmd/goip": true, "internal/goip": true, "internal/goip/req": true, "pkg/xtcpnl": true, "pkg/nlparity": true, "internal/goipparity": true},
		embedded: embeddedBy(map[string][]string{"pkg/nlparity": {"goip-parity-allowlist.json", "data"}}),
	}
	tests := []struct {
		description string
		path        string
		expected    kind
	}{
		{"positive: the row table", commandsFileCst, kindRows},
		{"positive: the allowlist, though embedded", allowlistFileCst, kindAllowlist},
		{"positive: a goip source file", "internal/goip/rule_write.go", kindGoip},
		{"positive: a goip subpackage is shared", "internal/goip/req/req.go", kindAll},
		{"positive: an encoder package in the closure", "pkg/xtcpnl/xtcpnl_rtattr_encode.go", kindAll},
		{"positive: the comparator", "internal/goipparity/compare.go", kindAll},
		{"negative: a goip test", "internal/goip/rule_write_test.go", kindNone},
		{"negative: a picker test beside the rows", "internal/goipparity/commands_writes_test.go", kindNone},
		{"negative: Go outside the closure", "tools/nlcapgen/matrix_rulex.go", kindNone},
		{"negative: docs", "docs/netlink/ws-breadth-status.md", kindNone},
		{"negative: a capture corpus file", "pkg/xtcpnl/testdata/7_3_1/ws/rulex/ir3-nat/ip.pcap", kindNone},
		{"negative: workbench rows", "nix/microvms/workbench/rulex.rows.jsonl", kindNone},
		{"negative: a nix test script", "nix/tests/goip_docs.py", kindNone},
		{"positive: the VM's nix", "nix/microvms/mkVm.nix", kindAll},
		{"positive: the parity driver", "nix/microvms/scripts/goip-parity.exp", kindAll},
		{"positive: go.sum", "go.sum", kindAll},
		{"positive: flake.lock", "flake.lock", kindAll},
		{"positive: a save blob a row replays", "pkg/xtcpnl/testdata/7_1_4/link-write/rtnl/rule_save/ip.save", kindAll},
		{"positive: a monfile golden", "internal/goip/testdata/monitor/link.nl", kindAll},
		{"positive: VERSION", "VERSION", kindAll},
		{"corner: a file an embed directory holds", "pkg/nlparity/data/x.txt", kindAll},
		{"corner: a non-Go file in a closure package, not embedded", "pkg/nlparity/README", kindNone},
		{"corner: a near miss on a guest path", "VERSIONS", kindNone},
		{"negative: vagrant", "vagrant/scenarios/rt-5-4-cap-matrix.sh", kindNone},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got, why := g.classify(tt.path); got != tt.expected {
				t.Errorf("classify(%q) = %v (%s), expected %v", tt.path, got, why, tt.expected)
			}
		})
	}
}

func TestSectionOf(t *testing.T) {
	tests := []struct {
		description string
		name        string
		expected    string
	}{
		{"positive: the object leads", "rule add pref 1", "rule"},
		{"positive: options are skipped", "-6 -d rule add", "rule"},
		{"boundary: the object alone", "vrf", "vrf"},
		{"boundary: empty", "", ""},
		{"corner: only options", "-j -6", ""},
		{"corner: an abbreviation is its own section", "ru add", "ru"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := sectionOf(tt.name); got != tt.expected {
				t.Errorf("sectionOf(%q) = %q, expected %q", tt.name, got, tt.expected)
			}
		})
	}
}

func TestEffectMergeAndBothSides(t *testing.T) {
	why := func(e effect) string { return "sections" }
	tests := []struct {
		description string
		old, new    effect
		expected    effect
	}{
		{"positive: sections union, sorted and unique", effect{sections: []string{"rule", "link"}}, effect{sections: []string{"rule", "addr"}},
			effect{sections: []string{"addr", "link", "rule"}, why: "sections"}},
		{"positive: all on the new side wins, with its reason", effect{sections: []string{"rule"}}, allOf("new all"),
			effect{all: true, sections: []string{"rule"}, why: "new all"}},
		{"positive: all on the old side keeps the old reason", allOf("old all"), allOf("new all"),
			effect{all: true, why: "old all"}},
		{"boundary: none and none", noneOf("a"), noneOf("b"), effect{why: "sections"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got := bothSides(tt.old, tt.new, why)
			if got.all != tt.expected.all || !slices.Equal(got.sections, tt.expected.sections) || got.why != tt.expected.why {
				t.Errorf("bothSides = %+v, expected %+v", got, tt.expected)
			}
		})
	}
}

func TestScopeLine(t *testing.T) {
	tests := []struct {
		description string
		eff         effect
		expected    string
	}{
		{"positive: sections, comma separated", effect{sections: []string{"mrule", "rule"}}, "mrule,rule"},
		{"positive: all beats sections", effect{all: true, sections: []string{"rule"}}, scopeAllCst},
		{"boundary: nothing", effect{}, scopeNoneCst},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := scopeLine(tt.eff); got != tt.expected {
				t.Errorf("scopeLine = %q, expected %q", got, tt.expected)
			}
		})
	}
}

func TestReadGuest(t *testing.T) {
	const mod = "example.com/m"
	tree := fstest.MapFS{
		"go.mod":                      {Data: []byte("module " + mod + "\n\ngo 1.27\n")},
		"cmd/goip/main.go":            {Data: []byte("package main\nimport \"" + mod + "/internal/goip\"\nfunc main() { goip.Run() }\n")},
		"cmd/goip-parity/main.go":     {Data: []byte("package main\nimport \"" + mod + "/pkg/nlparity\"\nfunc main() {}\n")},
		"cmd/goip-parity-run/main.go": {Data: []byte("package main\nimport \"" + mod + "/internal/parityrun\"\nfunc main() {}\n")},
		"internal/parityrun/r.go":     {Data: []byte("package parityrun\n")},
		"internal/goip/goip.go":       {Data: []byte("package goip\nimport (\n\t\"fmt\"\n\t\"" + mod + "/pkg/enc\"\n)\nfunc Run() { fmt.Println(enc.X) }\n")},
		"internal/goip/goip_test.go":  {Data: []byte("package goip\nimport \"" + mod + "/pkg/testonly\"\n")},
		"pkg/enc/enc.go":              {Data: []byte("package enc\nconst X = 1\n")},
		"pkg/nlparity/allow.go":       {Data: []byte("package nlparity\nimport _ \"embed\"\n//go:embed allow.json rows/*.txt\nvar b []byte\n")},
		"pkg/testonly/t.go":           {Data: []byte("package testonly\n")},
		"pkg/unrelated/u.go":          {Data: []byte("package unrelated\n")},
	}
	g, err := readGuest(tree)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		description string
		path        string
		inClosure   bool
		embedded    bool
	}{
		{"positive: a root", "cmd/goip", true, false},
		{"positive: imported by a root", "internal/goip", true, false},
		{"positive: imported transitively", "pkg/enc", true, false},
		{"positive: imported by the row loop alone", "internal/parityrun", true, false},
		{"negative: imported only by a test", "pkg/testonly", false, false},
		{"negative: imported by nothing", "pkg/unrelated", false, false},
		{"positive: an embedded file", "pkg/nlparity/allow.json", false, true},
		{"positive: an embedded glob", "pkg/nlparity/rows/a.txt", false, true},
		{"negative: a sibling the glob misses", "pkg/nlparity/rows/a.csv", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := g.closure[tt.path]; got != tt.inClosure {
				t.Errorf("closure[%q] = %v, expected %v", tt.path, got, tt.inClosure)
			}
			if got := g.embedded(tt.path); got != tt.embedded {
				t.Errorf("embedded(%q) = %v, expected %v", tt.path, got, tt.embedded)
			}
		})
	}
}

func TestReadGuestErrors(t *testing.T) {
	tests := []struct {
		description string
		tree        fstest.MapFS
		expectedErr error
	}{
		{"negative: no module line", fstest.MapFS{"go.mod": {Data: []byte("go 1.27\n")}}, errNoModule},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if _, err := readGuest(tt.tree); !errors.Is(err, tt.expectedErr) {
				t.Errorf("readGuest err = %v, expected %v", err, tt.expectedErr)
			}
		})
	}
	t.Run("negative: no go.mod", func(t *testing.T) {
		if _, err := readGuest(fstest.MapFS{}); err == nil {
			t.Error("readGuest of an empty tree: no error")
		}
	})
}
