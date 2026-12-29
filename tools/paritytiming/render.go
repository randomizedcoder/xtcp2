package main

import (
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"
)

func (r *report) render(slowest int) string {
	var b strings.Builder
	if r.count == 0 {
		b.WriteString("GOIP_PARITY_TIMING no commands in the log\n")
		return b.String()
	}
	verdict := "OK"
	if !r.enoughAccounted() {
		verdict = "LOW"
	}
	fmt.Fprintf(&b, "GOIP_PARITY_TIMING total=%ss commands=%d accounted=%s %s\n",
		seconds(r.total), r.count, percent(r.accounted(), r.total), verdict)
	for _, s := range r.missing {
		fmt.Fprintf(&b, "  unaccounted: %s: %ss in %d\n", s.name, seconds(s.total), len(s.each))
	}
	for _, n := range []struct {
		n    int
		what string
	}{
		{r.strays, "stamps inside no command"},
		{r.stepsBack, "intervals where the clock stepped back, counted as 0"},
	} {
		if n.n > 0 {
			fmt.Fprintf(&b, "  note: %d %s\n", n.n, n.what)
		}
	}
	if r.cutOff {
		b.WriteString("  note: the last line was cut off and dropped\n")
	}
	if r.noEnd {
		b.WriteString("  note: no end mark; the run did not finish\n")
	}
	r.section(&b, "phase", r.phases)
	r.section(&b, "stage", r.stages)
	r.section(&b, "row kind", r.kinds)
	r.section(&b, "setup steps", r.setups)
	r.slowRows(&b, slowest)
	return b.String()
}

func (r *report) section(b *strings.Builder, title string, list []*series) {
	if len(list) == 0 {
		return
	}
	b.WriteString("\n")
	w := tabwriter.NewWriter(b, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintf(w, "count\ttotal s\tshare\tmean ms\tmedian ms\tmax ms\t  %s\n", title)
	for _, s := range list {
		each := slices.Clone(s.each)
		slices.Sort(each)
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t  %s\n", len(each), seconds(s.total),
			percent(s.total, r.total), millis(s.total/int64(len(each))),
			millis(median(each)), millis(each[len(each)-1]), s.name)
	}
	flush(w)
}

func (r *report) slowRows(b *strings.Builder, slowest int) {
	n := min(slowest, len(r.rows))
	if n == 0 {
		return
	}
	b.WriteString("\n")
	w := tabwriter.NewWriter(b, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintf(w, "ms\tsetup steps\tkind\t  slowest %d of %d rows\n", n, len(r.rows))
	for _, x := range r.rows[:n] {
		fmt.Fprintf(w, "%s\t%d\t%s\t  %s\n", millis(x.took), x.setup, x.kind, x.name)
	}
	flush(w)
}

// flush can't fail: the writer below is a strings.Builder.
func flush(w *tabwriter.Writer) {
	if err := w.Flush(); err != nil {
		panic(err)
	}
}

// median of a sorted, non-empty list.
func median(sorted []int64) int64 {
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func seconds(us int64) string { return fmt.Sprintf("%.1f", float64(us)/1e6) }

func millis(us int64) string { return fmt.Sprintf("%.1f", float64(us)/1e3) }

func percent(part, whole int64) string {
	if whole == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(part)/float64(whole))
}
