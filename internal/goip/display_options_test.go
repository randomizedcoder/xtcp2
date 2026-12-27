package goip

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
)

// TestDisplayOptions checks what -N, -p, -h and -iec leave in a runCtx, by
// ip's prefix rule.
//
//	go test ./internal/goip/ -run TestDisplayOptions
func TestDisplayOptions(t *testing.T) {
	type expected struct {
		numeric render.Numeric
		pretty  bool
		units   render.Units
		help    bool
		errText string // "" for none
	}
	human := render.Units{Human: true}
	tests := []struct {
		description string
		args        string
		expected    expected
	}{
		{"positive: -N", "-N link", expected{numeric: true}},
		{"positive: -p", "-p link", expected{pretty: true}},
		{"positive: -h is -human-readable, tested before -help", "-h link", expected{units: human}},
		{"positive: -iec", "-iec link", expected{units: render.Units{IEC: true}}},
		{"positive: all four", "-N -p -h -iec link", expected{numeric: true, pretty: true, units: render.Units{Human: true, IEC: true}}},
		{"boundary: every full word", "-Numeric -pretty -human-readable -iec link",
			expected{numeric: true, pretty: true, units: render.Units{Human: true, IEC: true}}},
		{"boundary: -hu is the shortest that only -human-readable takes", "-hu link", expected{units: human}},
		{"boundary: -he is the shortest -help", "-he link", expected{help: true}},
		{"boundary: -i is -iec", "-i link", expected{units: render.Units{IEC: true}}},
		{"corner: a second dash comes off", "--pretty --Numeric link", expected{numeric: true, pretty: true}},
		{"corner: twice is once", "-h -h link", expected{units: human}},
		{"negative: none of them", "-s link", expected{}},
		{"negative: -human matches, -humane does not", "-humane link", expected{errText: `Option "-humane" is unknown`}},
		{"negative: -numeric, as the option is a capital", "-numeric link", expected{errText: `Option "-numeric" is unknown`}},
		{"corner: after the object it is an argument", "link -N", expected{}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			o, _, err := parseOptions(strings.Fields(tc.args))
			if err != nil || tc.expected.errText != "" {
				if err == nil || err.Error() != tc.expected.errText {
					t.Fatalf("err %v, want %q", err, tc.expected.errText)
				}
				return
			}
			c := newRunCtx(nil, &bytes.Buffer{}, &bytes.Buffer{})
			c.apply(&o)
			if got := (expected{numeric: c.numeric, pretty: c.pretty, units: c.units, help: o.help}); got != tc.expected {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
			if c.lltab.Numeric() != c.numeric || c.lltab.Units() != c.units {
				t.Errorf("the name table has %v and %+v", c.lltab.Numeric(), c.lltab.Units())
			}
		})
	}
}

// TestHelpOptionOutput checks where each spelling's usage goes: ip has no
// short -help, so `-h` alone is a missing object.
//
//	go test ./internal/goip/ -run TestHelpOptionOutput
func TestHelpOptionOutput(t *testing.T) {
	tests := []struct {
		description string
		args        string
		rc          int
		expected    string // the stream the usage is on
	}{
		{"positive: -help", "-help", ExitOK, "stdout"},
		{"boundary: -he", "-he", ExitOK, "stdout"},
		{"corner: -h", "-h", ExitUsage, "stderr"},
		{"corner: -h -help", "-h -help", ExitOK, "stdout"},
		{"negative: -N alone names no object", "-N", ExitUsage, "stderr"},
		{"negative: nor do the four together", "-N -p -h -iec", ExitUsage, "stderr"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			rc := run(strings.Fields(tc.args), strings.NewReader(""), &stdout, &stderr)
			got := "stderr"
			if stdout.Len() > 0 {
				got = "stdout"
			}
			if rc != tc.rc || got != tc.expected {
				t.Errorf("exit %d on %s, want %d on %s", rc, got, tc.rc, tc.expected)
			}
			if out := stdout.String() + stderr.String(); out != usage {
				t.Errorf("printed %q, want the usage", out)
			}
		})
	}
}

// failWriter is a full pipe.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("full") }

// TestWriteJSON checks the one writer every struct-built document goes
// through.
//
//	go test ./internal/goip/ -run TestWriteJSON
func TestWriteJSON(t *testing.T) {
	tests := []struct {
		description string
		v           any
		pretty      bool
		fail        bool
		expected    string
		err         bool
	}{
		{description: "positive: compact", v: []map[string]int{{"a": 1}}, expected: "[{\"a\":1}]\n"},
		{description: "positive: -p", v: []map[string]int{{"a": 1}}, pretty: true, expected: "[ {\n        \"a\": 1\n    } ]\n"},
		{description: "boundary: an empty list", v: []int{}, expected: "[]\n"},
		{description: "boundary: an empty list under -p", v: []int{}, pretty: true, expected: "[ ]\n"},
		{description: "corner: <, > and & as ip prints them", v: []string{"<&>"}, expected: "[\"<&>\"]\n"},
		{description: "negative: a value with no JSON", v: func() {}, err: true},
		{description: "negative: a writer that fails", v: 1, fail: true, err: true},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var out bytes.Buffer
			c := newRunCtx(nil, &out, &bytes.Buffer{})
			c.pretty = tc.pretty
			if tc.fail {
				c.out = failWriter{}
			}
			err := c.writeJSON(tc.v)
			if (err != nil) != tc.err || out.String() != tc.expected {
				t.Errorf("%q, err %v; want %q, an error %v", out.String(), err, tc.expected, tc.err)
			}
		})
	}
}
