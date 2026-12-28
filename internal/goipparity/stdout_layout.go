//go:build goip_write

package goipparity

import (
	"regexp"
	"strings"
)

const (
	// captureDevCst is the harness's nlmon device, up in every row's namespace.
	captureDevCst = "nlmon0"
	// FacetJSONLayout is each line of a `-p -j` document with its scalars
	// blanked: the indent, the punctuation and the member names. The JSON
	// facets decode, so without it a goip that ignored -p compared equal.
	FacetJSONLayout StdoutFacet = "jsonlayout"
	// FacetUnits is each `-h` counter with a unit, as `RX:bytes=1.05M`. A
	// plain counter gives none, so a goip that ignored -h is missing them.
	FacetUnits StdoutFacet = "units"
)

var (
	// reJSONScalar is a string, with the colon that makes it a name, or a
	// number or literal.
	reJSONScalar = regexp.MustCompile(`"(?:[^"\\]|\\.)*"(:?)|-?\d[\d.eE+-]*|\b(?:true|false|null)\b`)
	reUnit       = regexp.MustCompile(`^\d+(?:\.\d+)?[kMGTPE]i?$`)
	reUnitPair   = regexp.MustCompile(`\b(packets|bytes|errors|lblen|nflen) (\S+)`)
)

// prettyLayout is FacetJSONLayout's elements, or none for output that is not
// 7.3.0's -p document, which opens with `[ `.
func prettyLayout(s string) []string {
	if !strings.HasPrefix(s, "[ ") {
		return nil
	}
	lines := splitLines(s)
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, reJSONScalar.ReplaceAllStringFunc(line, func(tok string) string {
			if strings.HasSuffix(tok, ":") {
				return tok
			}
			return "_"
		}))
	}
	return out
}

// unitCounters is FacetUnits' elements: the values under each statistics
// heading by their column, and seg6local's `packets N bytes N errors N`.
// Under -o a heading and its values are parts of one line, split by `\`.
// The capture device is left out: its counters move between ip's two runs,
// and the control would then drop the whole facet.
func unitCounters(lines []string) []string {
	var out []string
	var dev, dir string
	var heads []string
	for part := range strings.SplitSeq(strings.Join(lines, `\`), `\`) {
		if m := reStanza.FindStringSubmatch(part); m != nil {
			dev, heads = m[2], nil
		}
		if dev == captureDevCst {
			continue
		}
		if m := reStatsHeader.FindStringSubmatch(part); m != nil {
			dir, heads = m[1], strings.Fields(m[2])
			continue
		}
		if heads != nil {
			for i, v := range strings.Fields(part) {
				if i < len(heads) && reUnit.MatchString(v) {
					out = append(out, dir+":"+heads[i]+"="+v)
				}
			}
			heads = nil
			continue
		}
		for _, m := range reUnitPair.FindAllStringSubmatch(part, -1) {
			if reUnit.MatchString(m[2]) {
				out = append(out, m[1]+"="+m[2])
			}
		}
	}
	return out
}
