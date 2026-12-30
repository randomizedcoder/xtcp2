//go:build goip_write

package parityrun

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/goipparity"
)

// A part is the rows up to the driver's late setup, or those after it. The
// late setup loads modules that would change what a route row reads, so it
// runs once, before the first row of another protocol.
const (
	partEarly = "early"
	partLate  = "late"
)

var parts = []string{partEarly, partLate}

// routeProto is the protocol of the rows that come before the late setup.
const routeProto = "route"

var (
	errPart     = errors.New("no such part")
	errRowCount = errors.New("not every row was run")
)

// lateFrom is the index of the first row the late setup comes before.
func lateFrom(rows []goipparity.Command) int {
	for i := range rows {
		if rows[i].Protocol() != routeProto {
			return i
		}
	}
	return len(rows)
}

// partOf is a part's rows, in table order, and how many come after them.
func partOf(rows []goipparity.Command, part string) (mine []goipparity.Command, left int, err error) {
	split := lateFrom(rows)
	switch part {
	case partEarly:
		return rows[:split], len(rows) - split, nil
	case partLate:
		return rows[split:], 0, nil
	}
	return nil, 0, fmt.Errorf("%w: %q, want %s", errPart, part, strings.Join(parts, " or "))
}

// state is one part's files in the guest, by which the driver follows it.
//
//	pid       the runner's process
//	progress  the row it is at
//	result    its Result, written last and whole: without it the part failed
type state struct{ dir, part string }

func (s state) path(what string) string { return filepath.Join(s.dir, s.part+"."+what) }

// write replaces a state file in one step, so a reader never sees half of it.
func (s state) write(what, text string) error {
	tmp := s.path(what + ".new")
	if err := os.WriteFile(tmp, []byte(text), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(what))
}

// begin clears what an earlier run left and records this process.
func (s state) begin() error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	for _, what := range []string{"result", "progress"} {
		if err := os.Remove(s.path(what)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return s.write("pid", strconv.Itoa(os.Getpid()))
}

func (s state) finish(res *Result) error {
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	return s.write("result", string(b))
}

func (s state) result() (Result, error) {
	var res Result
	b, err := os.ReadFile(s.path("result"))
	if err != nil {
		return res, err
	}
	return res, json.Unmarshal(b, &res)
}

// The states `wait` prints, which the driver acts on.
const (
	stateRunning = "running"
	stateDone    = "done"
	stateStopped = "stopped" // done, after a missed floor
	stateDead    = "dead"    // ended without a result
)

// startGrace is how long the runner may take to write its pid.
const startGrace = 10 * time.Second

// wait returns the part's state, after at most limit or as soon as the part
// has ended, how many rows come after it, and its last progress line.
func (s state) wait(limit, poll time.Duration) (what string, left int, progress string) {
	begun := time.Now()
	for {
		// Asked before the result is read: a runner that ends in between has
		// left its result behind.
		alive := s.alive(time.Since(begun))
		if res, err := s.result(); err == nil {
			what = stateDone
			if res.Stopped {
				what = stateStopped
			}
			return what, res.Left, fmt.Sprintf("%d rows run", res.Rows)
		}
		b, err := os.ReadFile(s.path("progress"))
		if err != nil {
			progress = "no progress yet"
		} else {
			progress = string(b)
		}
		if !alive {
			return stateDead, 0, progress
		}
		if time.Since(begun) >= limit {
			return stateRunning, 0, progress
		}
		time.Sleep(poll)
	}
}

// alive says whether the runner's process exists. Before it has written its
// pid it counts as alive for startGrace.
func (s state) alive(waited time.Duration) bool {
	b, err := os.ReadFile(s.path("pid"))
	if err != nil {
		return waited < startGrace
	}
	pid, err := strconv.Atoi(string(b))
	return err == nil && pid > 0 && syscall.Kill(pid, 0) == nil
}

// results merges every part's result and checks that they add up to want
// rows. The late part may be left out: it is empty, or a missed floor came first.
func results(dir string, want int) (*Result, error) {
	all := &Result{}
	for _, part := range parts {
		res, err := state{dir, part}.result()
		if part == partLate && errors.Is(err, os.ErrNotExist) && (all.Stopped || all.Left == 0) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("the %s part left no result: %w", part, err)
		}
		all.Left = res.Left
		all.merge(res)
	}
	if !all.Stopped && all.Rows != want {
		return nil, fmt.Errorf("%w: %d of %d", errRowCount, all.Rows, want)
	}
	return all, nil
}
