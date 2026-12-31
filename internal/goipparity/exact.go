//go:build goip_write

package goipparity

import (
	"strconv"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// FacetExact is an Exact row's stdout, each line with its number. It is
// DivergencePresence, which the allowlist cannot suppress.
const FacetExact StdoutFacet = "exact"

// exactLines is the FacetExact multiset of one side.
func exactLines(s string) multiset {
	m := multiset{}
	for i, line := range splitLines(s) {
		m.add(strconv.Itoa(i+1) + ": " + line)
	}
	return m
}

// diffExact is the FacetExact finding between two outputs, or nil.
func diffExact(command, ref, sub string) []StdoutDivergence {
	r, s := exactLines(ref).diff(exactLines(sub))
	if r == "" && s == "" {
		return nil
	}
	return []StdoutDivergence{{
		Command: command, Facet: FacetExact, Class: nlparity.DivergencePresence, Ref: r, Sub: s,
	}}
}

// addExact adds an Exact row's comparison to its report. The fixtures hold
// nothing that moves, so where ip's own two runs differ the row fails too: a
// D_control there would hide what the row is for.
func addExact(r *StdoutReport, ipA, goip, ipB string) {
	r.Findings = append(r.Findings, diffExact(r.Command, ipA, goip)...)
	r.Findings = append(r.Findings, diffExact(r.Command, ipA, ipB)...)
}
