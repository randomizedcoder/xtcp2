package main

import (
	"path"
	"slices"
	"strings"
)

// Paths the scope reads more closely than by where they sit.
const (
	commandsFileCst  = "internal/goipparity/commands.go"
	allowlistFileCst = "pkg/nlparity/goip-parity-allowlist.json"
	goipPkgCst       = "internal/goip"
	testSuffixCst    = "_test.go"
)

// guestPaths are the repo paths outside nix/ and the Go closure that the
// parity guest's nix reads: the save blobs and monfile goldens its rows
// replay (nix/microvms/default.nix goipParitySaveBlobs), the files mkVm.nix
// copies in, and VERSION, which every binary's version string carries.
// TestGuestPathsCoverNix holds this list to the `../../` paths in
// nix/microvms/*.nix.
var guestPaths = []string{
	"VERSION",
	"build/containers/clickhouse",
	"internal/goip/testdata/monitor",
	"pkg/linkmonitor/testdata/rdmasysfs",
	"pkg/xtcpnl/testdata/7_1_4/link-write/addr-save",
	"pkg/xtcpnl/testdata/7_1_4/link-write/rtnl",
	"proto/xtcp_flat_record",
}

// quietNixPaths are under nix/ but build nothing the parity guest runs: the
// checks' own scripts and the capture workbench.
var quietNixPaths = []string{
	"nix/tests",
	"nix/microvms/workbench",
}

// wholeRunFiles change every binary or the VM itself.
var wholeRunFiles = []string{"flake.nix", "flake.lock", "go.mod", "go.sum"}

// effect is what one change needs: every section, some, or none, and why.
type effect struct {
	all      bool
	sections []string
	why      string
}

func allOf(why string) effect  { return effect{all: true, why: why} }
func noneOf(why string) effect { return effect{why: why} }

// merge folds o into e.
func (e *effect) merge(o effect) {
	if o.all && !e.all {
		e.why = o.why
	}
	e.all = e.all || o.all
	for _, s := range o.sections {
		if !slices.Contains(e.sections, s) {
			e.sections = append(e.sections, s)
		}
	}
	slices.Sort(e.sections)
}

// bothSides folds the old file's effect and the new one's. When either
// needs every section, its reason is the one kept.
func bothSides(o, n effect, why func(effect) string) effect {
	e := o
	e.merge(n)
	switch {
	case o.all:
		e.why = o.why
	case n.all:
		e.why = n.why
	default:
		e.why = why(e)
	}
	return e
}

// kind is how a path is read.
type kind int

const (
	kindNone kind = iota
	kindAll
	kindGoip
	kindRows
	kindAllowlist
)

// guest is what the classifier knows of the parity guest's inputs: the Go
// package directories in cmd/goip's and cmd/goip-parity's closure, and the
// files their packages embed.
type guest struct {
	closure  map[string]bool
	embedded func(p string) bool
}

// classify says how a changed path is read, and why when the path alone
// decides it.
func (g guest) classify(p string) (kind, string) {
	switch {
	case p == commandsFileCst:
		return kindRows, ""
	case p == allowlistFileCst:
		return kindAllowlist, ""
	case underAny(p, guestPaths):
		return kindAll, "the parity guest's nix reads it"
	case strings.HasSuffix(p, testSuffixCst):
		return kindNone, "a test file"
	case underAny(p, quietNixPaths):
		return kindNone, "nix the parity guest does not build"
	case strings.HasPrefix(p, "nix/"), slices.Contains(wholeRunFiles, p):
		return kindAll, "a nix or module input of every binary"
	case strings.HasSuffix(p, ".go"):
		dir := path.Dir(p)
		switch {
		case dir == goipPkgCst:
			return kindGoip, ""
		case g.closure[dir]:
			return kindAll, "in goip's or goip-parity's Go closure (" + dir + ")"
		}
		return kindNone, "not in goip's or goip-parity's Go closure"
	case g.embedded != nil && g.embedded(p):
		return kindAll, "embedded by a package in the guest's Go closure"
	}
	return kindNone, "not a parity guest input"
}

// underAny reports whether p is one of roots or below one.
func underAny(p string, roots []string) bool {
	for _, r := range roots {
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}

// sectionOf is a row's section: its first word that is not an option, as
// goipparity's Command.Section reads Args.
func sectionOf(name string) string {
	for _, w := range strings.Fields(name) {
		if !strings.HasPrefix(w, "-") {
			return w
		}
	}
	return ""
}
