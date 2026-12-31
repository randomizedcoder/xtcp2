//go:build goip_write

package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/goip"
)

// TestVerifySurface checks what verifySurface reports for one group.
//
// go test -tags goip_write ./tools/goipcov/ -run TestVerifySurface
func TestVerifySurface(t *testing.T) {
	refused := fmt.Errorf("x: %w", goip.ErrNotImplemented)
	form := surfaceForm{"link show", "ipaddress.c print_linkinfo"}
	one := func(state, where string) surfaceGroup {
		return surfaceGroup{state, where, "t", []surfaceForm{form}}
	}
	tests := []struct {
		description string
		group       surfaceGroup
		probe       error
		// expected is a part of each problem reported, in order.
		expected []string
	}{
		{"positive: a gap goip refuses", one(gapCst, "W17"), refused, nil},
		{"positive: a later form goip refuses", one(laterCst, "ioctl"), refused, nil},
		{"positive: a deliberate refusal", one(deliberateCst, "no value"), refused, nil},
		{"positive: a done form that asks for a reply", one(doneCst, "served"), goip.ErrNoReplay, nil},
		{"positive: a wrapped replay stop", one(doneCst, "served"), fmt.Errorf("dump: %w", goip.ErrNoReplay), nil},
		{"negative: a magic mismatch is a failure", one(doneCst, "served"), errors.New("Magic mismatch (0 elems, 0 magic)"), []string{"failed before completing"}},
		{"negative: an unexpected error", one(doneCst, "served"), errors.New("device missing"), []string{"device missing"}},
		{"negative: a gap goip has closed", one(gapCst, "W17"), goip.ErrNoReplay, []string{"does not refuse"}},
		{"negative: a done form goip refuses", one(doneCst, "served"), refused, []string{"goip refuses it"}},
		{"negative: a done form with bad arguments", one(doneCst, "served"), goip.ErrInvalidArgument, []string{"failed before completing"}},
		{"negative: an unknown state", one("maybe", "W17"), refused, []string{"unknown state"}},
		{"negative: a gap with no wave", one(gapCst, "soon"), refused, []string{"needs a wave"}},
		{"negative: a source with no function",
			surfaceGroup{gapCst, "W17", "t", []surfaceForm{{"link show", "ipaddress.c"}}}, refused, []string{"source"}},
		{"boundary: a group with no forms", surfaceGroup{gapCst, "W17", "t", nil}, nil, nil},
		{"boundary: a done form that succeeds", one(doneCst, "served"), nil, nil},
		{"boundary: an empty reason", one(deliberateCst, ""), refused, []string{"no phase or reason"}},
		{"corner: a gap that fails for another reason is not a refusal", one(gapCst, "W17"), errors.New("no such device"), []string{"no such device"}},
		{"corner: a form listed twice",
			surfaceGroup{gapCst, "W17", "t", []surfaceForm{form, form}}, refused, []string{"listed twice"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got := verifySurface([]surfaceGroup{tt.group}, func([]string) error { return tt.probe })
			if len(got) != len(tt.expected) {
				t.Fatalf("problems %q, expected %q", got, tt.expected)
			}
			for i, want := range tt.expected {
				if !strings.Contains(got[i], want) {
					t.Errorf("problem %d is %q, expected it to contain %q", i, got[i], want)
				}
			}
		})
	}
}

// TestSurfaceStates runs every listed form through goip.
//
// go test -tags goip_write ./tools/goipcov/ -run TestSurfaceStates
func TestSurfaceStates(t *testing.T) {
	for _, bad := range verifySurface(surface, goip.Probe) {
		t.Error(bad)
	}
}

// TestSurfaceFlip moves each group to the opposite state: every one of its
// forms must then be reported.
//
// go test -tags goip_write ./tools/goipcov/ -run TestSurfaceFlip
func TestSurfaceFlip(t *testing.T) {
	for _, g := range surface {
		t.Run(g.state+"/"+g.where, func(t *testing.T) {
			if g.state == doneCst {
				g.state, g.where = gapCst, "W99"
			} else {
				g.state = doneCst
			}
			if got := verifySurface([]surfaceGroup{g}, goip.Probe); len(got) != len(g.forms) {
				t.Errorf("%d problems for %d forms: %q", len(got), len(g.forms), got)
			}
		})
	}
}

// TestSurfaceObject checks the object column.
//
// go test -tags goip_write ./tools/goipcov/ -run TestSurfaceObject
func TestSurfaceObject(t *testing.T) {
	tests := []struct{ description, args, expected string }{
		{"positive: the first word", "link show", "link"},
		{"negative: no such object", "frob", optionsObjCst},
		{"boundary: no words", "", optionsObjCst},
		{"corner: options before an abbreviation", "-s -s a show", "address"},
		{"corner: an option that takes a value and no object", "-batch f", optionsObjCst},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := surfaceObject(tt.args); got != tt.expected {
				t.Errorf("surfaceObject(%q) = %q, expected %q", tt.args, got, tt.expected)
			}
		})
	}
}

// TestRenderSurface checks the rendered counts and rows.
//
// go test -tags goip_write ./tools/goipcov/ -run TestRenderSurface
func TestRenderSurface(t *testing.T) {
	form := surfaceForm{"-br link show", "ipaddress.c print_linkinfo_brief"}
	tests := []struct {
		description string
		groups      []surfaceGroup
		expected    string
		absent      bool
	}{
		{"positive: a group's count", []surfaceGroup{{gapCst, "W18", "brief", []surfaceForm{form}}}, "| gap | W18 | brief | 1 |\n", false},
		{"positive: a form's row", []surfaceGroup{{gapCst, "W18", "brief", []surfaceForm{form}}},
			"| `link` | `ip -br link show` | `ip/ipaddress.c print_linkinfo_brief` |\n", false},
		{"negative: another group's state is not shown", []surfaceGroup{{gapCst, "W18", "brief", nil}}, "| later |", true},
		{"boundary: a group with no forms", []surfaceGroup{{gapCst, "W18", "brief", nil}}, "| gap | W18 | brief | 0 |\n", false},
		{"corner: no groups still says how to regenerate", nil, "-write", false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := renderSurface(tt.groups); strings.Contains(got, tt.expected) == tt.absent {
				t.Errorf("contains %q = %v in:\n%s", tt.expected, !strings.Contains(got, tt.expected) == tt.absent, got)
			}
		})
	}
}

// TestDoneRequiresValidCommand covers parser errors returned by real probes.
func TestDoneRequiresValidCommand(t *testing.T) {
	for _, args := range []string{"", "frob show", "-badflag link show", "-loops"} {
		t.Run(args, func(t *testing.T) {
			g := surfaceGroup{doneCst, "served", "invalid command", []surfaceForm{{args, "ip.c main"}}}
			if bad := verifySurface([]surfaceGroup{g}, goip.Probe); len(bad) != 1 || !strings.Contains(bad[0], "failed before completing") {
				t.Fatalf("verifySurface(%q) = %v", args, bad)
			}
		})
	}
}
