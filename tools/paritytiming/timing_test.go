package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// lines joins a log's lines, writing each "|" as a tab.
func lines(l ...string) string {
	return strings.ReplaceAll(strings.Join(l, "\n")+"\n", "|", "\t")
}

// phaseTotals is a report's phases as name to microseconds.
func phaseTotals(list []*series) map[string]int64 {
	out := map[string]int64{}
	for _, s := range list {
		out[s.name] = s.total
	}
	return out
}

func TestAnalyze(t *testing.T) {
	type expected struct {
		total, accounted int64
		enough           bool
		phases           map[string]int64
		missing          map[string]int64
		kinds            map[string]int64
		setups           map[string]int64
		strays, back     int
		noEnd, cutOff    bool
	}
	tests := []struct {
		description string
		log         string
		expected    expected
	}{
		{
			description: "positive: a complete side splits into its stamps, the console and the driver",
			log: lines("mark|0|setup", "cmd|1|0|100|1000|1090|0|xtcp2-nlcap ns-add goipw",
				"cmd|2|110|200|1100|1180|0|xtcp2-nlcap capio goipw parity a.ip_a 1 'ip link' a.out", "mark|200|end",
				"s|1010|start", "s|1050|modprobe", "s|1085|ns-links",
				"s|1105|start", "s|1130|tcpdump-start", "s|1140|command", "s|1175|count"),
			expected: expected{total: 200, accounted: 200, enough: true, phases: map[string]int64{
				"console": 20, "driver": 10, "ns-add/start": 10, "ns-add/modprobe": 40, "ns-add/ns-links": 35, "ns-add/exit": 5,
				"capio/start": 5, "capio/tcpdump-start": 25, "capio/command": 10, "capio/count": 35, "capio/exit": 5,
			}},
		},
		{
			description: "positive: a read row and a write row, by kind and setup size",
			log: lines("mark|0|setup", "mark|10|row|link_show|read|0", "cmd|1|10|40|5|35|0|ip link",
				"mark|40|row|link_add|write|7", "cmd|2|40|100|45|105|0|ip link", "mark|100|end"),
			expected: expected{total: 100, accounted: 90, phases: map[string]int64{"console": 0, "driver": 0, "shell/ip": 90},
				kinds: map[string]int64{"read": 30, "write": 60}, setups: map[string]int64{"0": 30, "6-10": 60}},
		},
		{
			description: "positive: rows of one kind add up",
			log: lines("mark|0|row|a|read|1", "cmd|1|0|10|0|10|0|x", "mark|10|row|b|read|2", "cmd|2|10|30|10|30|0|x",
				"mark|30|row|c|read|3", "cmd|3|30|60|30|60|0|x", "mark|60|end"),
			expected: expected{total: 60, accounted: 60, enough: true, phases: map[string]int64{"console": 0, "driver": 0, "shell/x": 60},
				kinds: map[string]int64{"read": 60}, setups: map[string]int64{"1-2": 30, "3-5": 30}},
		},
		{
			description: "negative: a guest end without a start is unaccounted",
			log:         lines("mark|0|setup", "cmd|1|0|100|-|50|0|ip link", "mark|100|end"),
			expected:    expected{total: 100, missing: map[string]int64{"timed out": 100}},
		},
		{
			description: "negative: an unknown phase is unaccounted, and named",
			log: lines("mark|0|setup", "cmd|1|0|100|0|100|0|xtcp2-nlcap topo x", "mark|100|end",
				"s|10|start", "s|60|new-phase", "s|90|ip"),
			expected: expected{total: 100, accounted: 50, missing: map[string]int64{"unknown phase: new-phase": 50},
				phases: map[string]int64{"console": 0, "topo/start": 10, "topo/ip": 30, "topo/exit": 10}},
		},
		{
			description: "negative: a helper command with no stamps is unaccounted",
			log:         lines("mark|0|setup", "cmd|1|0|100|0|90|0|xtcp2-nlcap topo x", "mark|100|end"),
			expected: expected{total: 100, accounted: 10, missing: map[string]int64{"no stamps: topo": 90},
				phases: map[string]int64{"console": 10}},
		},
		{
			description: "negative: a stamp inside no command is counted, not added",
			log: lines("mark|0|setup", "cmd|1|0|10|100|110|0|ip link", "mark|10|end",
				"s|99|start", "s|111|start"),
			expected: expected{total: 10, accounted: 10, enough: true, strays: 2, phases: map[string]int64{"console": 0, "shell/ip": 10}},
		},
		{
			description: "boundary: an empty log",
			log:         "",
			expected:    expected{enough: true, noEnd: true},
		},
		{
			description: "boundary: one command and no marks",
			log:         lines("cmd|1|5|15|100|108|0|xtcp2-nlcap dir parity", "s|101|start"),
			expected: expected{total: 10, accounted: 10, enough: true, noEnd: true,
				phases: map[string]int64{"console": 2, "dir/start": 1, "dir/run": 7}},
		},
		{
			description: "boundary: a command of zero duration",
			log:         lines("mark|7|setup", "cmd|1|7|7|3|3|0|true", "mark|7|end"),
			expected:    expected{enough: true, phases: map[string]int64{"console": 0, "shell/true": 0}},
		},
		{
			description: "boundary: exactly 95% accounted for is enough",
			log:         lines("mark|0|setup", "cmd|1|0|95|0|95|0|ip link", "mark|100|end"),
			expected:    expected{total: 100, accounted: 95, enough: true, phases: map[string]int64{"console": 0, "shell/ip": 95}},
		},
		{
			description: "boundary: just under 95% is not",
			log:         lines("mark|0|setup", "cmd|1|0|949|0|949|0|ip link", "mark|1000|end"),
			expected:    expected{total: 1000, accounted: 949, phases: map[string]int64{"console": 0, "shell/ip": 949}},
		},
		{
			description: "boundary: setup sizes at each group's edges",
			log: lines("mark|0|row|a|w|0", "mark|1|row|b|w|1", "mark|2|row|c|w|2", "mark|3|row|d|w|3", "mark|4|row|e|w|5",
				"mark|5|row|f|w|6", "mark|6|row|g|w|10", "mark|7|row|h|w|11", "mark|8|end"),
			expected: expected{total: 8, kinds: map[string]int64{"w": 8},
				setups: map[string]int64{"0": 1, "1-2": 2, "3-5": 2, "6-10": 2, "11+": 1}},
		},
		{
			description: "corner: a command that timed out keeps the run's total",
			log: lines("mark|0|setup", "cmd|1|0|60|5|-|-1|xtcp2-nlcap mon x", "cmd|2|60|100|70|110|0|ip link", "mark|100|end",
				"s|6|start"),
			expected: expected{total: 100, accounted: 40, strays: 1, missing: map[string]int64{"timed out": 60},
				phases: map[string]int64{"console": 0, "driver": 0, "shell/ip": 40}},
		},
		{
			description: "corner: a clock that steps back counts as 0, and is noted",
			log: lines("mark|0|setup", "cmd|1|0|100|50|40|0|ip link", "cmd|2|90|200|60|160|0|xtcp2-nlcap topo x", "mark|200|end",
				"s|80|start", "s|70|ip"),
			expected: expected{total: 200, accounted: 200, enough: true, back: 3,
				phases: map[string]int64{"console": 110, "driver": 0, "shell/ip": 0, "topo/start": 20, "topo/ip": 0, "topo/exit": 80}},
		},
		{
			description: "corner: a guest time over the host's is held to the host's",
			log:         lines("mark|0|setup", "cmd|1|0|10|0|12|0|ip link", "mark|10|end"),
			expected:    expected{total: 10, accounted: 10, enough: true, phases: map[string]int64{"console": 0, "shell/ip": 10}},
		},
		{
			description: "corner: a log cut off mid-line, before its end mark",
			log:         lines("mark|0|row|a|read|0", "cmd|1|0|10|0|10|0|ip link") + "cmd\t2\t10\t2",
			expected: expected{total: 10, accounted: 10, enough: true, noEnd: true, cutOff: true,
				phases: map[string]int64{"console": 0, "shell/ip": 10}, kinds: map[string]int64{"read": 10}, setups: map[string]int64{"0": 10}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			lg, err := parse(tt.log)
			if err != nil {
				t.Fatal(err)
			}
			r := analyze(lg)
			e := tt.expected
			if r.total != e.total || r.accounted() != e.accounted || r.enoughAccounted() != e.enough {
				t.Errorf("total %d accounted %d enough %v, want %d %d %v",
					r.total, r.accounted(), r.enoughAccounted(), e.total, e.accounted, e.enough)
			}
			if r.strays != e.strays || r.stepsBack != e.back || r.noEnd != e.noEnd || r.cutOff != e.cutOff {
				t.Errorf("strays %d back %d noEnd %v cutOff %v, want %d %d %v %v",
					r.strays, r.stepsBack, r.noEnd, r.cutOff, e.strays, e.back, e.noEnd, e.cutOff)
			}
			for _, m := range []struct {
				what string
				got  []*series
				want map[string]int64
			}{{"phases", r.phases, e.phases}, {"missing", r.missing, e.missing}, {"kinds", r.kinds, e.kinds}, {"setups", r.setups, e.setups}} {
				got := phaseTotals(m.got)
				for name := range got {
					if _, ok := m.want[name]; !ok {
						t.Errorf("%s: unexpected %s=%d", m.what, name, got[name])
					}
				}
				for name, want := range m.want {
					if have, ok := got[name]; !ok || have != want {
						t.Errorf("%s: %s=%d (present %v), want %d", m.what, name, have, ok, want)
					}
				}
			}
		})
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		description string
		log         string
		expected    error
	}{
		{"negative: a bad host time", lines("cmd|1|x|2|3|4|0|ip"), errNumber},
		{"negative: a host time may not be missing", lines("cmd|1|-|2|3|4|0|ip"), errNumber},
		{"negative: a negative time", lines("s|-5|start"), errNumber},
		{"negative: a bad exit status", lines("cmd|1|1|2|3|4|?|ip"), errNumber},
		{"negative: a bad setup count", lines("mark|1|row|a|read|many"), errNumber},
		{"negative: a stamp with no phase", lines("s|5"), errFields},
		{"negative: a row mark without its fields", lines("mark|1|row|a"), errFields},
		{"negative: a stage mark with too many", lines("mark|1|setup|a"), errFields},
		{"negative: an unknown line kind", lines("what|1"), errKind},
		{"boundary: an empty line inside the log", lines("mark|1|setup", "", "mark|2|end"), errKind},
		{"corner: a short line that is not the last", lines("cmd|2|10", "mark|2|end"), errFields},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if _, err := parse(tt.log); !errors.Is(err, tt.expected) {
				t.Errorf("got %v, want %v", err, tt.expected)
			}
		})
	}
}

func TestRun(t *testing.T) {
	good := lines("mark|0|setup", "mark|1000|row|slow_row|write|3", "cmd|1|1000|900000|5|890000|0|ip link",
		"mark|900000|row|quick_row|read|0", "cmd|2|900000|1000000|900000|990000|0|ip link", "mark|1000000|end")
	tests := []struct {
		description string
		log         string
		args        []string
		rc          int
		expected    string
		absent      string
	}{
		{"positive: the report names the total and the slowest row", good, nil, 0, "slow_row", "LOW"},
		{"positive: -slowest cuts the list", good, []string{"-slowest", "1"}, 0, "slowest 1 of 2 rows", "quick_row"},
		{"boundary: -slowest 0 leaves the list out", good, []string{"-slowest", "0"}, 0, "accounted=99.9% OK", "slow_row"},
		{"boundary: an empty log says so", "", nil, 0, "no commands in the log", "total="},
		{"negative: a low share is called LOW", lines("mark|0|setup", "cmd|1|0|50|0|50|0|x", "mark|100|end"), nil, 0, "accounted=50.0% LOW", "OK"},
		{"negative: a bad line gives its number", lines("mark|0|setup", "bad"), nil, 1, "line 2: unknown line kind", "accounted"},
		{"negative: a negative -slowest is refused", good, []string{"-slowest", "-1"}, 2, "Usage", "accounted"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "log")
			if err := os.WriteFile(path, []byte(tt.log), 0o600); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			rc := run(append(tt.args, path), &out, &out)
			if rc != tt.rc {
				t.Errorf("rc %d, want %d", rc, tt.rc)
			}
			if !strings.Contains(out.String(), tt.expected) || strings.Contains(out.String(), tt.absent) {
				t.Errorf("want %q and no %q in:\n%s", tt.expected, tt.absent, out.String())
			}
		})
	}
	if rc := run([]string{filepath.Join(t.TempDir(), "absent")}, &bytes.Buffer{}, &bytes.Buffer{}); rc != 1 {
		t.Errorf("a missing log: rc %d, want 1", rc)
	}
}

// TestKnownPhases holds knownPhases to the stamps the capture helper writes.
func TestKnownPhases(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "nix", "microvms", "netlink-capture.nix"))
	if err != nil {
		t.Fatal(err)
	}
	written := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^ +stamp ([a-z-]+)$`).FindAllStringSubmatch(string(src), -1) {
		written[m[1]] = true
		if !knownPhases[m[1]] {
			t.Errorf("the helper stamps %s, which knownPhases does not list", m[1])
		}
	}
	for p := range knownPhases {
		if !written[p] {
			t.Errorf("knownPhases lists %s, which the helper never stamps", p)
		}
	}
}
