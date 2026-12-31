//go:build goip_write

package parityrun

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// Timing writes the runner's part of the --timing log, in the lines
// tools/paritytiming reads. A nil Timing writes nothing.
type Timing struct {
	w   io.Writer
	seq int
	err error
}

// NewTiming logs to w.
func NewTiming(w io.Writer) *Timing { return &Timing{w: w} }

// Err is the first write error.
func (t *Timing) Err() error {
	if t == nil {
		return nil
	}
	return t.err
}

func (t *Timing) line(fields ...string) {
	if _, err := io.WriteString(t.w, strings.Join(fields, "\t")+"\n"); err != nil && t.err == nil {
		t.err = err
	}
}

func micros(at time.Time) string { return fmt.Sprint(at.UnixMicro()) }

func (t *Timing) mark(stage string) {
	if t != nil {
		t.line("mark", micros(time.Now()), stage)
	}
}

func (t *Timing) row(slug, kind string, steps int) {
	if t != nil {
		t.line("mark", micros(time.Now()), "row", slug, kind, fmt.Sprint(steps))
	}
}

// oneLine keeps a command on its line and in its field.
var oneLine = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

// command logs one command. There is no console between the runner and it, so
// the host's and the guest's times are the same.
func (t *Timing) command(start, end time.Time, rc int, command string) {
	if t == nil {
		return
	}
	t.seq++
	from, to := micros(start), micros(end)
	t.line("cmd", fmt.Sprint(t.seq), from, to, from, to, fmt.Sprint(rc), oneLine.Replace(command))
}
