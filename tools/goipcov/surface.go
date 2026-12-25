//go:build goip_write

package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip"
)

// The states of a surface form. Every state but done is a form goip refuses.
const (
	doneCst       = "done"
	gapCst        = "gap"
	laterCst      = "later"
	deliberateCst = "deliberate"
)

// noStdinCst is what `showdump` says of an empty stdin, as ip does.
const noStdinCst = "Magic mismatch"

// optionsObjCst is the object column of a form that names no object.
const optionsObjCst = "(options)"

// surfaceForm is one ip command line, and the iproute2 file and function
// under ip/ that serves it there.
type surfaceForm struct{ args, source string }

// surfaceGroup is forms that share a state. where is a gap's wave, a later
// form's phase or a deliberate refusal's reason.
type surfaceGroup struct {
	state, where, title string
	forms               []surfaceForm
}

var (
	waveRE   = regexp.MustCompile(`^W[0-9]+$`)
	sourceRE = regexp.MustCompile(`^[a-z0-9_]+\.c [a-z0-9_]+$`)
)

// verifySurface describes every row whose state is not what probe says.
func verifySurface(groups []surfaceGroup, probe func([]string) error) []string {
	var bad []string
	seen := map[string]bool{}
	for _, g := range groups {
		switch g.state {
		case gapCst:
			if !waveRE.MatchString(g.where) {
				bad = append(bad, fmt.Sprintf("group %q: a gap needs a wave, not %q", g.title, g.where))
			}
		case doneCst, laterCst, deliberateCst:
			if g.where == "" {
				bad = append(bad, fmt.Sprintf("group %q: no phase or reason", g.title))
			}
		default:
			bad = append(bad, fmt.Sprintf("group %q: unknown state %q", g.title, g.state))
			continue
		}
		for _, f := range g.forms {
			if seen[f.args] {
				bad = append(bad, fmt.Sprintf("%q: listed twice", f.args))
			}
			seen[f.args] = true
			if !sourceRE.MatchString(f.source) {
				bad = append(bad, fmt.Sprintf("%q: source %q is not \"file.c function\"", f.args, f.source))
			}
			if msg := stateMismatch(g.state, probe(strings.Fields(f.args))); msg != "" {
				bad = append(bad, fmt.Sprintf("%q is listed as %s, but %s", f.args, g.state, msg))
			}
		}
	}
	return bad
}

// stateMismatch says how a form's probe error contradicts its state, or "".
func stateMismatch(state string, err error) string {
	refused := errors.Is(err, goip.ErrNotImplemented)
	switch {
	case state != doneCst && !refused:
		return fmt.Sprintf("goip does not refuse it (%v)", err)
	case state == doneCst && refused:
		return fmt.Sprintf("goip refuses it (%v)", err)
	case state == doneCst && err != nil && strings.Contains(err.Error(), noStdinCst):
		return "" // showdump runs, and the probe gives it no dump to read
	case state == doneCst && err != nil && !errors.Is(err, goip.ErrNoReplay):
		return fmt.Sprintf("goip failed before completing the probe (%v)", err)
	}
	return ""
}

// surfaceObject is the object a form is counted under.
func surfaceObject(args string) string {
	obj, err := goip.ObjectOf(strings.Fields(args))
	if err != nil {
		return optionsObjCst
	}
	return obj
}

// renderSurface renders the surface block's body.
func renderSurface(groups []surfaceGroup) string {
	var b strings.Builder
	b.WriteString("\n_Generated from `tools/goipcov/surface_forms.go`; regenerate it with " +
		"`go run -tags goip_write ./tools/goipcov -write`. `-check`, and so the `test-goipcov-table` " +
		"check, runs every form through goip offline and fails when a listed state is wrong._\n\n")
	b.WriteString("The list is seeded by hand. It proves the forms on it, not that no other form is missing. " +
		"A gap has a wave, a later form has a phase, and a deliberate refusal has a reason.\n\n")
	b.WriteString("| state | where | what | forms |\n|---|---|---|---:|\n")
	for _, g := range groups {
		fmt.Fprintf(&b, "| %s | %s | %s | %d |\n", g.state, g.where, g.title, len(g.forms))
	}
	b.WriteString("\n")
	for _, g := range groups {
		fmt.Fprintf(&b, "<details><summary>%s, %s: %s (%d)</summary>\n\n", g.state, g.where, g.title, len(g.forms))
		b.WriteString("| object | form | iproute2 |\n|---|---|---|\n")
		for _, f := range g.forms {
			fmt.Fprintf(&b, "| %s | `ip %s` | `ip/%s` |\n", mdName(surfaceObject(f.args)), f.args, f.source)
		}
		b.WriteString("\n</details>\n\n")
	}
	return b.String()
}
