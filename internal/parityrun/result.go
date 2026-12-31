//go:build goip_write

package parityrun

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// Result is what happened to a part's rows, beside the captures. The
// comparator gives the verdict; this says why a capture is missing.
type Result struct {
	Rows         int      // rows run
	Left         int      // the table's rows after this part
	Stopped      bool     // stopped after a missed floor
	Skipped      []string // rows goip does not implement
	Refused      []string // ip Setup steps that failed
	SetupRefused []string // sides, or a read row's slug, whose Setup failed
	Missed       []Missed // captures under their floor
	Tries        []Try    // each side's tolerated steps
}

// Missed is a capture that was not kept.
type Missed struct {
	Name, Why string
}

// Try is one side's try steps' exit statuses, in order.
type Try struct {
	Slug, Side string
	RCs        []int
}

// merge adds o's rows after res's.
func (res *Result) merge(o Result) {
	res.Rows += o.Rows
	res.Stopped = res.Stopped || o.Stopped
	res.Skipped = append(res.Skipped, o.Skipped...)
	res.Refused = append(res.Refused, o.Refused...)
	res.SetupRefused = append(res.SetupRefused, o.SetupRefused...)
	res.Missed = append(res.Missed, o.Missed...)
	res.Tries = append(res.Tries, o.Tries...)
}

// divergent are the rows whose sides must run their try steps differently: it
// is how a run shows that the check works.
var divergent = []string{"try_div"}

// tries sorts the rows with try steps into those whose sides diverged, and
// those that did not do as divergent says.
func (res *Result) tries() (diverged, unexpected []string) {
	var slugs []string
	sides := map[string][]Try{}
	for _, t := range res.Tries {
		if _, seen := sides[t.Slug]; !seen {
			slugs = append(slugs, t.Slug)
		}
		sides[t.Slug] = append(sides[t.Slug], t)
	}
	for _, slug := range slugs {
		differ := false
		parts := make([]string, len(sides[slug]))
		for i, t := range sides[slug] {
			differ = differ || !slices.Equal(t.RCs, sides[slug][0].RCs)
			parts[i] = fmt.Sprintf("%s %v", t.Side, t.RCs)
		}
		if differ {
			diverged = append(diverged, slug+": "+strings.Join(parts, " "))
		}
		if differ != slices.Contains(divergent, slug) {
			unexpected = append(unexpected, slug)
		}
	}
	return diverged, unexpected
}

// report writes the driver's sentinels and says whether the run's try steps
// did as they should. A clean run writes the count of try steps, if any.
func (res *Result) report(w io.Writer) (bool, error) {
	var b strings.Builder
	list := func(sentinel string, items []string, why ...string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&b, "%s %d\n", sentinel, len(items))
		for _, line := range slices.Concat(items, why) {
			fmt.Fprintf(&b, "  %s\n", line)
		}
	}
	list("GOIP_PARITY_TOPO_REFUSED", res.Refused,
		"Those steps of a row's Setup failed. Not a failure by itself.")
	list("GOIP_PARITY_DRIVER_SKIPPED", res.Skipped)
	list("GOIP_PARITY_WRITE_SETUP_REFUSED", res.SetupRefused,
		"A refused precondition step skipped those sides (or, for a read",
		"row, the whole row), so their rows are MISSING above.")
	run, failed := 0, 0
	for _, t := range res.Tries {
		run += len(t.RCs)
		for _, rc := range t.RCs {
			if rc != 0 {
				failed++
			}
		}
	}
	if run > 0 {
		fmt.Fprintf(&b, "GOIP_PARITY_TRY_STEPS %d run, %d tolerated failures\n", run, failed)
	}
	diverged, unexpected := res.tries()
	list("GOIP_PARITY_TRY_DIVERGED", diverged,
		"Those rows' sides tolerated different try steps, so they ran",
		"different setups. Only "+strings.Join(divergent, ", ")+" should.")
	list("GOIP_PARITY_TRY_UNEXPECTED", unexpected,
		"A row diverged that should not have, or an expected divergence",
		"did not happen.")
	missed := make([]string, len(res.Missed))
	for i, m := range res.Missed {
		missed[i] = m.Name + ": " + strings.Join(strings.Fields(m.Why), " ")
	}
	list("GOIP_PARITY_MISSED_FLOOR", missed,
		"Those came in short (twice for a read, once for a write) and were",
		"DISCARDED rather than written,",
		"so the command is MISSING above rather than compared against a",
		"truncated capture.")
	_, err := io.WriteString(w, b.String())
	return len(unexpected) == 0, err
}
