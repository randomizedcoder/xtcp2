package main

import (
	"slices"
	"sort"
	"strings"
)

const helper = "xtcp2-nlcap"

// The phase names analyze makes itself, beside the helper's own stamps.
const (
	phaseStart   = "start"   // the helper's launch, up to its first stamp
	phaseRun     = "run"     // a subcommand with no stamps of its own
	phaseExit    = "exit"    // after the last stamp
	phaseConsole = "console" // host time less guest time
	phaseDriver  = "driver"  // between commands
)

// knownPhases is every stamp xtcp2-nlcap writes (nix/microvms/netlink-capture.nix).
var knownPhases = map[string]bool{
	phaseStart: true, "modprobe": true, "held": true, "ns-del": true,
	"ns-add": true, "ns-links": true, "ip": true, "tcpdump-start": true,
	"command": true, "sentinel": true, "tcpdump-stop": true, "filter": true,
	"count": true, "linkwatch": true,
}

// enough is the share of the time, in percent, that must be accounted for.
const enough = 95

// series is the durations that share one name.
type series struct {
	name  string
	each  []int64
	total int64
}

// row is one table row's time, or one other stage's.
type row struct {
	name  string
	kind  string
	setup int
	took  int64
}

// report is what the log adds up to.
type report struct {
	total, commands int64
	count           int
	phases          []*series
	stages          []*series
	kinds           []*series
	setups          []*series
	rows            []row
	missing         []*series // time no phase explains, by reason
	strays          int       // stamps inside no command
	stepsBack       int       // intervals the clock made negative
	cutOff, noEnd   bool
}

// table collects durations by name, in the order the names first appear.
type table struct {
	byName map[string]*series
	order  []*series
}

func (t *table) add(name string, d int64) {
	s := t.byName[name]
	if s == nil {
		if t.byName == nil {
			t.byName = map[string]*series{}
		}
		s = &series{name: name}
		t.byName[name] = s
		t.order = append(t.order, s)
	}
	s.each = append(s.each, d)
	s.total += d
}

// largestFirst returns the table's series by total time.
func (t *table) largestFirst() []*series {
	sort.SliceStable(t.order, func(i, j int) bool { return t.order[i].total > t.order[j].total })
	return t.order
}

// analysis is a report being added up.
type analysis struct {
	report
	phase, stage, kind, setup, lost table
}

// since is b-a, or 0, counted, when the clock stepped back.
func (a *analysis) since(from, to int64) int64 {
	if to < from {
		a.stepsBack++
		return 0
	}
	return to - from
}

func analyze(lg *runLog) *report {
	a := &analysis{}
	a.cutOff = lg.cutOff
	a.count = len(lg.commands)
	stamps := a.byCommand(lg)
	for i, c := range lg.commands {
		a.commands += a.addCommand(c, stamps[i])
	}
	a.addStages(lg)
	a.addDriver(lg)
	a.phases = a.phase.largestFirst()
	a.stages = a.stage.order
	a.kinds = a.kind.largestFirst()
	a.setups = a.setup.order
	slices.SortFunc(a.setups, func(x, y *series) int { return bucketRank(x.name) - bucketRank(y.name) })
	a.missing = a.lost.largestFirst()
	sort.SliceStable(a.rows, func(i, j int) bool { return a.rows[i].took > a.rows[j].took })
	return &a.report
}

// byCommand gives each command the stamps inside its guest time.
func (a *analysis) byCommand(lg *runLog) [][]stamp {
	out := make([][]stamp, len(lg.commands))
	var timed []int
	for i, c := range lg.commands {
		if c.guestStart != noTime && c.guestEnd != noTime {
			timed = append(timed, i)
		}
	}
	sort.SliceStable(timed, func(i, j int) bool {
		return lg.commands[timed[i]].guestStart < lg.commands[timed[j]].guestStart
	})
	for _, s := range lg.stamps {
		n := sort.Search(len(timed), func(i int) bool { return lg.commands[timed[i]].guestStart > s.at })
		if n == 0 || lg.commands[timed[n-1]].guestEnd < s.at {
			a.strays++
			continue
		}
		out[timed[n-1]] = append(out[timed[n-1]], s)
	}
	return out
}

// addCommand splits one command's host time and returns it.
func (a *analysis) addCommand(c command, stamps []stamp) int64 {
	host := a.since(c.hostStart, c.hostEnd)
	if c.guestStart == noTime || c.guestEnd == noTime {
		a.lost.add("timed out", host)
		return host
	}
	guest := min(a.since(c.guestStart, c.guestEnd), host)
	a.phase.add(phaseConsole, host-guest)
	words := strings.Fields(c.text)
	if len(words) < 2 || words[0] != helper {
		name := "(empty)"
		if len(words) > 0 {
			name = words[0]
		}
		a.phase.add("shell/"+name, guest)
		return host
	}
	if len(stamps) == 0 {
		a.lost.add("no stamps: "+words[1], guest)
		return host
	}
	at, left := c.guestStart, guest
	for _, s := range stamps {
		d := min(a.since(at, s.at), left)
		at, left = s.at, left-d
		if knownPhases[s.phase] {
			a.phase.add(words[1]+"/"+s.phase, d)
		} else {
			a.lost.add("unknown phase: "+s.phase, d)
		}
	}
	rest := phaseExit
	if len(stamps) == 1 {
		rest = phaseRun
	}
	a.phase.add(words[1]+"/"+rest, left)
	return host
}

// addStages adds each mark's time, up to the next mark. The last mark is the
// end, or, in a log that was cut off, runs to the last command's end.
func (a *analysis) addStages(lg *runLog) {
	if len(lg.marks) == 0 {
		a.noEnd = true
		if n := len(lg.commands); n > 0 {
			a.total = a.since(lg.commands[0].hostStart, lg.commands[n-1].hostEnd)
		}
		return
	}
	marks := lg.marks
	if last := marks[len(marks)-1]; last.stage != "end" {
		a.noEnd = true
		end := last.at
		if n := len(lg.commands); n > 0 {
			end = max(end, lg.commands[n-1].hostEnd)
		}
		marks = append(slices.Clone(marks), mark{at: end, stage: "end"})
	}
	for i, m := range marks[:len(marks)-1] {
		took := a.since(m.at, marks[i+1].at)
		a.total += took
		if m.stage != stageRow {
			a.stage.add(m.stage, took)
			continue
		}
		a.stage.add("rows", took)
		a.kind.add(m.kind, took)
		a.setup.add(bucket(m.setup), took)
		a.rows = append(a.rows, row{name: m.slug, kind: m.kind, setup: m.setup, took: took})
	}
}

// addDriver adds the time between one command's end and the next one's start.
func (a *analysis) addDriver(lg *runLog) {
	for i := 1; i < len(lg.commands); i++ {
		a.phase.add(phaseDriver, a.since(lg.commands[i-1].hostEnd, lg.commands[i].hostStart))
	}
}

// accounted is the time some phase explains, never more than the total.
func (r *report) accounted() int64 {
	var sum int64
	for _, s := range r.phases {
		sum += s.total
	}
	return min(sum, r.total)
}

// enoughAccounted says whether the phases explain at least 95% of the total.
func (r *report) enoughAccounted() bool {
	return r.accounted()*100 >= r.total*enough
}

var buckets = []struct {
	name string
	upTo int
}{{"0", 0}, {"1-2", 2}, {"3-5", 5}, {"6-10", 10}}

const bucketRest = "11+"

// bucket is the setup-size group of a row with n steps.
func bucket(n int) string {
	for _, b := range buckets {
		if n <= b.upTo {
			return b.name
		}
	}
	return bucketRest
}

func bucketRank(name string) int {
	for i, b := range buckets {
		if b.name == name {
			return i
		}
	}
	return len(buckets)
}
