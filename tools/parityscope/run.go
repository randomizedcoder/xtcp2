package main

import (
	"fmt"
	"slices"
	"strings"
)

// Scope words the tool prints in place of a section list.
const (
	scopeAllCst  = "all"
	scopeNoneCst = "none"
)

// inputs is everything a scope is read from, behind functions so the tests
// can hand in a fake tree.
type inputs struct {
	diffs []fileDiff
	// oldFile and newFile read one version of a path; a missing file reads
	// empty.
	oldFile, newFile func(p string) ([]byte, error)
	// oldGoip and newGoip read goip's non-test files of each version, by
	// path. Only called when a goip file changed.
	oldGoip, newGoip func() (map[string][]byte, error)
	guest            guest
}

// fileReport is one changed path and what it needs.
type fileReport struct {
	path string
	eff  effect
}

// computeScope reads every change and folds their effects.
func computeScope(in inputs) (effect, []fileReport, error) {
	rowsOld, rowsNew, err := readRowsBoth(in)
	if err != nil {
		return effect{}, nil, err
	}
	known := rowsNew.sections()
	for _, s := range rowsOld.sections() {
		if !slices.Contains(known, s) {
			known = append(known, s)
		}
	}
	slices.Sort(known)
	var goipOld, goipNew *goipReach
	var total effect
	reports := make([]fileReport, 0, len(in.diffs))
	for _, fd := range in.diffs {
		var eff effect
		k, why := in.guest.classify(fd.path)
		switch k {
		case kindNone:
			eff = noneOf(why)
		case kindAll:
			eff = allOf(why)
		case kindRows:
			oldSpans, newSpans := fd.codeSpans()
			eff = bothSides(rowsOld.rowsEffect(oldSpans), rowsNew.rowsEffect(newSpans), rowsWhy)
		case kindAllowlist:
			eff, err = allowlistBoth(in, fd, known)
		case kindGoip:
			if goipOld == nil {
				if goipOld, goipNew, err = loadGoipBoth(in, known); err != nil {
					return effect{}, nil, err
				}
			}
			oldSpans, newSpans := fd.codeSpans()
			e1 := goipOld.goipEffect(fd.path, oldSpans)
			e2 := goipNew.goipEffect(fd.path, newSpans)
			eff = bothSides(e1, e2, func(effect) string { return joinWhy(e1.why, e2.why) })
		}
		if err != nil {
			return effect{}, nil, err
		}
		total.merge(eff)
		reports = append(reports, fileReport{path: fd.path, eff: eff})
	}
	return total, reports, nil
}

func joinWhy(a, b string) string {
	switch {
	case a == "" || a == b:
		return b
	case b == "":
		return a
	}
	return a + "; " + b
}

func readRowsBoth(in inputs) (rowTable, rowTable, error) {
	oldSrc, err := in.oldFile(commandsFileCst)
	if err != nil {
		return rowTable{}, rowTable{}, err
	}
	newSrc, err := in.newFile(commandsFileCst)
	if err != nil {
		return rowTable{}, rowTable{}, err
	}
	rowsOld, err := readRowTable(oldSrc)
	if err != nil {
		return rowTable{}, rowTable{}, fmt.Errorf("old: %w", err)
	}
	rowsNew, err := readRowTable(newSrc)
	if err != nil {
		return rowTable{}, rowTable{}, fmt.Errorf("new: %w", err)
	}
	return rowsOld, rowsNew, nil
}

func allowlistBoth(in inputs, fd fileDiff, known []string) (effect, error) {
	oldSrc, err := in.oldFile(fd.path)
	if err != nil {
		return effect{}, err
	}
	newSrc, err := in.newFile(fd.path)
	if err != nil {
		return effect{}, err
	}
	oldItems, err := readAllowlist(oldSrc)
	if err != nil {
		return effect{}, fmt.Errorf("old: %w", err)
	}
	newItems, err := readAllowlist(newSrc)
	if err != nil {
		return effect{}, fmt.Errorf("new: %w", err)
	}
	oldSpans, newSpans := fd.lineSpans()
	eff := bothSides(allowlistEffect(oldItems, oldSpans, known), allowlistEffect(newItems, newSpans, known), rowsWhy)
	return eff, nil
}

func loadGoipBoth(in inputs, known []string) (*goipReach, *goipReach, error) {
	load := func(side string, read func() (map[string][]byte, error)) (*goipReach, error) {
		files, err := read()
		if err != nil {
			return nil, fmt.Errorf("%s goip: %w", side, err)
		}
		g, err := buildGoipGraph(files)
		if err != nil {
			return nil, fmt.Errorf("%s goip: %w", side, err)
		}
		gr := newGoipReach(g, known)
		return &gr, nil
	}
	o, err := load("old", in.oldGoip)
	if err != nil {
		return nil, nil, err
	}
	n, err := load("new", in.newGoip)
	if err != nil {
		return nil, nil, err
	}
	return o, n, nil
}

// scopeLine is the tool's answer: "all", "none" or the sections.
func scopeLine(e effect) string {
	switch {
	case e.all:
		return scopeAllCst
	case len(e.sections) == 0:
		return scopeNoneCst
	}
	return strings.Join(e.sections, ",")
}

// reportLine is one path's line of the reasons the tool prints.
func reportLine(r fileReport) string {
	what := scopeLine(r.eff)
	if r.eff.why == "" {
		return fmt.Sprintf("%s: %s", r.path, what)
	}
	return fmt.Sprintf("%s: %s (%s)", r.path, what, r.eff.why)
}
