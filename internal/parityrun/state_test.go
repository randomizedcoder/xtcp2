//go:build goip_write

package parityrun

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/goipparity"
)

func TestPartOf(t *testing.T) {
	rows := func(protos ...string) []goipparity.Command {
		out := make([]goipparity.Command, len(protos))
		for i, p := range protos {
			out[i] = goipparity.Command{Slug: strconv.Itoa(i), Proto: p}
		}
		return out
	}
	const g, x = goipparity.ProtoGenericCst, goipparity.ProtoXfrmCst
	tests := []struct {
		description string
		rows        []goipparity.Command
		part        string
		expected    string // the part's slugs
		left        int
		err         error
	}{
		{"positive: the route rows are early", rows("", "", g, x), partEarly, "01", 2, nil},
		{"positive: the rest are late", rows("", "", g, x), partLate, "23", 0, nil},
		{"boundary: route rows alone", rows("", ""), partEarly, "01", 0, nil},
		{"boundary: and their empty late part", rows("", ""), partLate, "", 0, nil},
		{"boundary: no route row", rows(x), partEarly, "", 1, nil},
		{"boundary: no rows", nil, partEarly, "", 0, nil},
		{"corner: a route row after the first other one is late", rows("", g, ""), partLate, "12", 0, nil},
		{"negative: an unknown part", rows(""), "middle", "", 0, errPart},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			mine, left, err := partOf(tt.rows, tt.part)
			var slugs strings.Builder
			for i := range mine {
				slugs.WriteString(mine[i].Slug)
			}
			if slugs.String() != tt.expected || left != tt.left || !errors.Is(err, tt.err) {
				t.Errorf("got %q, %d, %v; expected %q, %d, %v", slugs.String(), left, err, tt.expected, tt.left, tt.err)
			}
		})
	}
}

// deadPid is above the kernel's largest pid.
const deadPid = "4194305"

func TestWait(t *testing.T) {
	me := strconv.Itoa(os.Getpid())
	type reply struct {
		what     string
		left     int
		progress string
	}
	tests := []struct {
		description string
		files       map[string]string
		expected    reply
	}{
		{"positive: still running", map[string]string{"pid": me, "progress": "3 of 9"}, reply{stateRunning, 0, "3 of 9"}},
		{"positive: done", map[string]string{"pid": deadPid, "result": `{"Rows":9,"Left":4}`}, reply{stateDone, 4, "9 rows run"}},
		{"positive: stopped", map[string]string{"pid": deadPid, "result": `{"Rows":2,"Stopped":true}`}, reply{stateStopped, 0, "2 rows run"}},
		{"negative: killed in the middle", map[string]string{"pid": deadPid, "progress": "3 of 9"}, reply{stateDead, 0, "3 of 9"}},
		{"negative: a result cut short is none", map[string]string{"pid": deadPid, "result": `{"Rows":`}, reply{stateDead, 0, "no progress yet"}},
		{"negative: a pid that is no number", map[string]string{"pid": "x"}, reply{stateDead, 0, "no progress yet"}},
		{"boundary: not started yet", nil, reply{stateRunning, 0, "no progress yet"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			st := state{t.TempDir(), partEarly}
			for what, text := range tt.files {
				if err := st.write(what, text); err != nil {
					t.Fatal(err)
				}
			}
			what, left, progress := st.wait(20*time.Millisecond, time.Millisecond)
			if got := (reply{what, left, progress}); got != tt.expected {
				t.Errorf("got %+v, expected %+v", got, tt.expected)
			}
		})
	}
	t.Run("corner: it returns as soon as the part ends", func(t *testing.T) {
		st := state{t.TempDir(), partEarly}
		if err := st.begin(); err != nil {
			t.Fatal(err)
		}
		failed := make(chan error, 1)
		go func() {
			time.Sleep(50 * time.Millisecond)
			failed <- st.finish(&Result{Rows: 1})
		}()
		begun := time.Now()
		what, _, _ := st.wait(time.Minute, time.Millisecond)
		if err := <-failed; err != nil {
			t.Fatal(err)
		}
		if what != stateDone || time.Since(begun) > 10*time.Second {
			t.Errorf("state %s after %s, expected done at once", what, time.Since(begun))
		}
	})
}

func TestResults(t *testing.T) {
	tests := []struct {
		description string
		early, late *Result
		want        int
		rows        int
		expected    error
	}{
		{"positive: both parts", &Result{Rows: 2, Left: 3}, &Result{Rows: 3}, 5, 5, nil},
		{"boundary: no late rows, and no late part", &Result{Rows: 2}, nil, 2, 2, nil},
		{"corner: stopped early, so no late part", &Result{Rows: 1, Left: 3, Stopped: true}, nil, 5, 1, nil},
		{"negative: the late part left nothing", &Result{Rows: 2, Left: 3}, nil, 5, 0, os.ErrNotExist},
		{"negative: the early part left nothing", nil, &Result{Rows: 3}, 5, 0, os.ErrNotExist},
		{"negative: a row went missing", &Result{Rows: 1, Left: 3}, &Result{Rows: 3}, 5, 0, errRowCount},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			dir := t.TempDir()
			for part, res := range map[string]*Result{partEarly: tt.early, partLate: tt.late} {
				if res == nil {
					continue
				}
				if err := (state{dir, part}).finish(res); err != nil {
					t.Fatal(err)
				}
			}
			got, err := results(dir, tt.want)
			if !errors.Is(err, tt.expected) {
				t.Fatalf("err = %v, expected %v", err, tt.expected)
			}
			if err == nil && got.Rows != tt.rows {
				t.Errorf("rows = %d, expected %d", got.Rows, tt.rows)
			}
		})
	}
}

func TestReport(t *testing.T) {
	same := []Try{{"a", "ip_a", []int{1}}, {"a", "goip", []int{1}}}
	differ := []Try{{"a", "ip_a", []int{0}}, {"a", "goip", []int{2}}}
	asDivergent := func(tries []Try) []Try {
		out := slices.Clone(tries)
		for i := range out {
			out[i].Slug = divergent[0]
		}
		return out
	}
	tests := []struct {
		description string
		res         Result
		sentinels   string
		ok          bool
	}{
		{"boundary: nothing to say", Result{Rows: 5}, "", true},
		{"positive: every list", Result{Refused: []string{"r"}, Skipped: []string{"s", "t"}, SetupRefused: []string{"u"},
			Missed: []Missed{{"m", "why\nthen"}}, Tries: same},
			"GOIP_PARITY_TOPO_REFUSED 1|GOIP_PARITY_DRIVER_SKIPPED 2|GOIP_PARITY_WRITE_SETUP_REFUSED 1|" +
				"GOIP_PARITY_TRY_STEPS 2 run, 2 tolerated failures|GOIP_PARITY_MISSED_FLOOR 1", true},
		{"negative: a row diverged that should not", Result{Tries: differ},
			"GOIP_PARITY_TRY_STEPS 2 run, 1 tolerated failures|GOIP_PARITY_TRY_DIVERGED 1|GOIP_PARITY_TRY_UNEXPECTED 1", false},
		{"corner: the row that must diverge does", Result{Tries: asDivergent(differ)},
			"GOIP_PARITY_TRY_STEPS 2 run, 1 tolerated failures|GOIP_PARITY_TRY_DIVERGED 1", true},
		{"negative: the row that must diverge does not", Result{Tries: asDivergent(same)},
			"GOIP_PARITY_TRY_STEPS 2 run, 2 tolerated failures|GOIP_PARITY_TRY_UNEXPECTED 1", false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var b bytes.Buffer
			ok, err := tt.res.report(&b)
			if err != nil {
				t.Fatal(err)
			}
			sentinels := regexp.MustCompile(`(?m)^GOIP.*$`).FindAllString(b.String(), -1)
			if got := strings.Join(sentinels, "|"); got != tt.sentinels || ok != tt.ok {
				t.Errorf("got %q, %v\nexpected %q, %v", got, ok, tt.sentinels, tt.ok)
			}
		})
	}
}

// TestCLI goes through a dry run of both parts of a small section, then reads
// it back as the driver does.
func TestCLI(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "early.timing")
	rows := func(part string, more ...string) []string {
		return append([]string{"rows", "-part", part, "-state", dir, "-dir", "/cap", "-dry-run", "-section", "sr,tcp_metrics"}, more...)
	}
	tests := []struct {
		description string
		args        []string
		code        int
		expected    string // on stdout or stderr
	}{
		{"boundary: no subcommand", nil, goipparity.ExitUsage, "Usage:"},
		{"positive: help", []string{"-help"}, goipparity.ExitOK, "Usage:"},
		{"negative: an unknown subcommand", []string{"frob"}, goipparity.ExitUsage, `"frob" is unknown`},
		{"negative: a missing option", []string{"rows", "-part", "early"}, goipparity.ExitUsage, "-state"},
		{"negative: a stray argument", []string{"wait", "x"}, goipparity.ExitUsage, "unexpected arguments"},
		{"negative: an unknown section", append(rows(partEarly), "-section", "nope"), goipparity.ExitUsage, `"nope"`},
		{"negative: an unknown part", rows("middle"), goipparity.ExitUsage, "no such part"},
		{"negative: a report before any part", []string{"report", "-state", dir}, goipparity.ExitFailure, "early part left no result"},
		{"negative: a timing log that can't be made", rows(partEarly, "-timing", dir), goipparity.ExitFailure, dir},
		{"negative: which left no result", []string{"report", "-state", dir}, goipparity.ExitFailure, "early part left no result"},
		{"positive: the early part", rows(partEarly, "-timing", log), goipparity.ExitOK, ""},
		{"positive: wait finds it done", []string{"wait", "-part", partEarly, "-state", dir}, goipparity.ExitOK, "GOIP_PARITY_RUN early done left="},
		{"negative: a report before the late part", []string{"report", "-state", dir, "-section", "sr,tcp_metrics"}, goipparity.ExitFailure, "late part left no result"},
		{"positive: the late part", rows(partLate), goipparity.ExitOK, ""},
		{"positive: the report", []string{"report", "-state", dir, "-section", "sr,tcp_metrics"}, goipparity.ExitOK, ""},
		{"corner: a report for other rows than were run", []string{"report", "-state", dir}, goipparity.ExitFailure, "not every row was run"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var out bytes.Buffer
			code := Run(tt.args, &out, &out)
			if code != tt.code || !strings.Contains(out.String(), tt.expected) {
				t.Errorf("exit %d with %q\nexpected %d with %q", code, out.String(), tt.code, tt.expected)
			}
		})
	}
	t.Run("negative: output that can't be written", func(t *testing.T) {
		if code := Run([]string{"-help"}, badWriter{}, badWriter{}); code != goipparity.ExitFailure {
			t.Errorf("exit %d, expected %d", code, goipparity.ExitFailure)
		}
	})
}

func TestTiming(t *testing.T) {
	var b bytes.Buffer
	tm := NewTiming(&b)
	tm.row("slug", kindRead, 2)
	at := time.UnixMicro(1000)
	tm.command(at, at.Add(5*time.Microsecond), NoExit, "a\tb\nc")
	tm.mark("wait")
	lines := strings.Split(b.String(), "\n")
	tests := []struct {
		description string
		got         string
		expected    string // a pattern
	}{
		{"positive: a row", lines[0], `^mark\t\d+\trow\tslug\tread\t2$`},
		{"corner: a command keeps to its field, with no console time", lines[1], `^cmd\t1\t1000\t1005\t1000\t1005\t-1\ta b c$`},
		{"positive: a stage", lines[2], `^mark\t\d+\twait$`},
		{"boundary: the last line is whole", lines[3], `^$`},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if !regexp.MustCompile(tt.expected).MatchString(tt.got) {
				t.Errorf("got %q, expected %s", tt.got, tt.expected)
			}
		})
	}
}
