//go:build goip_write

package goipparity

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// A section is the ip object a row exercises: link, addr, route, xfrm and so
// on. `-section` on commands and compare narrows a run to the sections being
// worked on, so a run that only has to say something about `ip link` does not
// spend ~45 minutes capturing all 500-odd rows. A run without it is the full
// gate, and a filtered run says how many rows it left out (SectionLine), so
// the two cannot be mistaken for each other.

// ErrSection is a -section value that names no section, or an empty item.
var ErrSection = errors.New("goipparity: bad -section")

// Section is the row's ip object: the first word of Args that is not an
// option or the value of one, or batch for a Batch row, whose lines may name
// several. TestSections pins the set, so a row whose first word abbreviates
// its object (`l s`) or is an option's value fails there instead of forming a
// section of its own.
func (c Command) Section() string {
	if c.Batch != nil {
		return batchSectionCst
	}
	for i := 0; i < len(c.Args); i++ {
		switch a := c.Args[i]; {
		case slices.Contains(valuedOptions, a):
			i++
		case !strings.HasPrefix(a, "-"):
			return a
		}
	}
	return ""
}

// batchSectionCst is the section of the Batch rows.
const batchSectionCst = "batch"

// valuedOptions are the options of the table's rows that take a word.
var valuedOptions = []string{"-n", "-rcvbuf"}

// Sections lists the sections the table has rows in, sorted.
func Sections() []string {
	return sectionsOf(Commands())
}

func sectionsOf(cmds []Command) []string {
	var out []string
	for i := range cmds {
		if s := cmds[i].Section(); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

// SelectSections keeps the rows of cmds whose section spec names, in table
// order, which keeps the route rows ahead of the generic ones the driver's
// late setup waits for. spec is a comma-separated list; an empty spec keeps
// every row. A repeated section is harmless. It refuses a section with no
// rows and an empty item, naming the sections there are.
//
// An item ending in "_" is a slug prefix instead (wr_fibt_): it keeps the
// rows whose Slug starts with it, whatever their section, so a wave's new
// rows can be run without the rest of their sections. No section ends in
// "_". A prefix that matches no row is refused like an unknown section.
func SelectSections(cmds []Command, spec string) ([]Command, error) {
	if spec == "" {
		return cmds, nil
	}
	known := sectionsOf(cmds)
	want := strings.Split(spec, ",")
	for _, s := range want {
		if strings.HasSuffix(s, slugPrefixMarkCst) {
			if !slices.ContainsFunc(cmds, func(c Command) bool { return strings.HasPrefix(c.Slug, s) }) {
				return nil, fmt.Errorf("%w: no row's slug starts with %q", ErrSection, s)
			}
			continue
		}
		if !slices.Contains(known, s) {
			return nil, fmt.Errorf("%w: %q is not one of %s", ErrSection, s,
				strings.Join(known, ","))
		}
	}
	out := make([]Command, 0, len(cmds))
	for i := range cmds {
		if selected(cmds[i], want) {
			out = append(out, cmds[i])
		}
	}
	return out, nil
}

// slugPrefixMarkCst ends a -section item that is a slug prefix.
const slugPrefixMarkCst = "_"

// selected says whether one of want's items keeps c: its section, or a
// prefix of its slug.
func selected(c Command, want []string) bool {
	for _, w := range want {
		if strings.HasSuffix(w, slugPrefixMarkCst) {
			if strings.HasPrefix(c.Slug, w) {
				return true
			}
		} else if w == c.Section() {
			return true
		}
	}
	return false
}

// SectionLine is the report's note that a run was filtered: the sections and
// how many of the table's rows they hold. Empty for an unfiltered run.
func SectionLine(spec string, selected, total int) string {
	if spec == "" {
		return ""
	}
	return fmt.Sprintf("GOIP_PARITY_SECTION %s (%d of %d rows)", spec, selected, total)
}
