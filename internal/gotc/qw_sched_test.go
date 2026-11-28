//go:build gotc_write

package gotc

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// How a kind parser ends.
const (
	outOK      = "ok"      // opts returned
	outParse   = "parse"   // errKindParse: tc's return -1, rc 1
	outNotImpl = "notimpl" // refused by name: tc overruns memory or crashes
	outExit    = "exit"    // invarg: exit 255
)

// TestGotcSchedWrite is the increment-15 kinds' parse_qopt and parse_copt
// on the leads (W26-W41) and their edges: how each ends, its message, and
// the attributes' length or bytes (the full requests are the tcswrite
// corpus's).
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcSchedWrite
func TestGotcSchedWrite(t *testing.T) {
	type expected struct {
		outcome string
		stderr  string // a substring; "" with outOK or outParse also means stderr is empty
		attrs   int    // the opts' length when outOK; 0 skips
		has     string // hex the opts must contain, when outOK
	}
	sixteen := strings.Repeat("E ", 16)
	tests := []struct {
		description string
		parse       kindParser
		args        string
		expected    expected
	}{
		{"positive: drr class quantum", parseDrrCopt, "quantum 1500", expected{outOK, "", 12, ""}},
		{"positive: qfq class weight and maxpkt", parseQfqCopt, "weight 10 maxpkt 2000", expected{outOK, "", 20, ""}},
		{"negative: qfq qdisc takes nothing", parseQfqQopt, "x", expected{outParse, "What is \"x\"?\nUsage: ... qfq\n", 0, ""}},
		{"corner: qfq qdisc h is help, no What is", parseQfqQopt, "h", expected{outParse, "Usage: ... qfq\n", 0, ""}},
		{"negative: multiq takes nothing", parseMultiqQopt, "x", expected{outParse, "Usage: ... multiq [help]", 0, ""}},
		{"positive: cbs credits and slopes", parseCbsQopt, "hicredit 30 locredit -1470 sendslope -980000 idleslope 20000",
			expected{outOK, "", 28, "1800010000000000" + "1e000000" + "42faffff"}},
		{"corner: cbs duplicate check is on nonzero (W3)", parseCbsQopt, "hicredit 0 hicredit 5", expected{outOK, "", 28, ""}},
		{"negative: cbs duplicate", parseCbsQopt, "idleslope 1 idleslope 2", expected{outParse, "cbs: duplicate \"idleslope\"", 0, ""}},
		{"positive: etf clock_tai without case", parseEtfQopt, "clockid clock_tai delta 300000 skip_sock_check",
			expected{outOK, "", 20, "e09304000b00000004000000"}},
		{"negative: etf offload twice", parseEtfQopt, "offload offload", expected{outParse, "etf: duplicate \"offload\"", 0, ""}},
		{"negative: etf bad clockid", parseEtfQopt, "clockid FOO", expected{outParse, "It must be a valid SYS-V id", 0, ""}},
		{"positive: hfsc sc sets rt and ls", parseHfscCopt, "sc rate 1mbit", expected{outOK, "", 36, ""}},
		// umax 5000 dmax 1s rate 1mbit is convex: d = 1000000 - (5000*10^6
		// mod 2^32)/125000 = 994360, not 960000.
		{"boundary: hfsc umax 5000 wraps in 32 bits (W39)", parseHfscCopt, "rt umax 5000 dmax 1s rate 1mbit",
			expected{outOK, "", 20, "10000100" + "00000000" + "382c0f00" + "48e80100"}},
		{"negative: hfsc rt rate 0 is tc's SIGFPE (W38)", parseHfscCopt, "rt rate 0", expected{outNotImpl, "", 0, ""}},
		{"corner: hfsc a bad m1 prints two errors (W41)", parseHfscCopt, "rt m1 bogus m2 1mbit",
			expected{outParse, "HFSC: Illegal \"m1\"\nHFSC: Illegal \"rt\"\n", 0, ""}},
		{"negative: hfsc ul without ls", parseHfscCopt, "ul m2 1mbit", expected{outParse, "Upper-limit Service Curve", 0, ""}},
		{"negative: hfsc two zero slopes", parseHfscCopt, "rt m2 0", expected{outParse, "two zero slopes", 0, ""}},
		{"boundary: ets priomap 256 is band 0 (W27)", parseEtsQopt, "bands 2 priomap 256 1",
			expected{outOK, "", 32, "0500060000000000" + "0500060001000000"}},
		{"negative: ets 17 quanta overrun tc's quanta[16] (W26)", parseEtsQopt,
			"quanta 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17", expected{outNotImpl, "", 0, ""}},
		{"boundary: ets 16 quanta", parseEtsQopt, "quanta 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16", expected{outOK, "", 0, ""}},
		{"negative: ets nothing", parseEtsQopt, "", expected{outParse, "One of \"bands\", \"quanta\" or \"strict\"", 0, ""}},
		{"negative: ets quanta 0", parseEtsQopt, "quanta 0", expected{outParse, "\"quanta\" must be > 0", 0, ""}},
		{"positive: ets class quantum", parseEtsCopt, "quantum 1500", expected{outOK, "", 12, "08000400dc050000"}},
		{"positive: mqprio header in the stretched nest", parseMqprioQopt, "num_tc 2 map 0 0 1 1 queues 4@0 4@4 hw 0",
			expected{outOK, "", 88, "58000200"}},
		{"negative: mqprio unknown word is invarg (W33)", parseMqprioQopt, "bogus", expected{outExit, "is wrong: unknown argument", 0, ""}},
		{"corner: mqprio mode after hw 0 is unknown (W31)", parseMqprioQopt, "hw 0 mode channel",
			expected{outExit, "argument \"mode\" is wrong", 0, ""}},
		{"negative: mqprio queues twice sums the pairs (W30)", parseMqprioQopt, "num_tc 2 queues 1@0 1@1 queues 1@0",
			expected{outParse, "pair count 3 can not be higher than given num_tc 2", 0, ""}},
		{"negative: mqprio 17 fp entries read past fp[16] (W28)", parseMqprioQopt, "fp " + sixteen + "fp E",
			expected{outNotImpl, "", 0, ""}},
		{"positive: taprio two entries and base-time", parseTaprioQopt,
			"clockid TAI base-time 1000 sched-entry S 1 300000 sched-entry S 2 200000", expected{outOK, "", 0, ""}},
		{"corner: taprio bad base-time sends the rest unread (W34)", parseTaprioQopt,
			"clockid TAI base-time x sched-entry S 1 1000", expected{outOK, "", 16, ""}},
		{"negative: taprio bad flags says nothing (W35)", parseTaprioQopt, "flags zz", expected{outParse, "", 0, ""}},
		{"negative: taprio unknown word is unnamed (W35)", parseTaprioQopt, "bogus", expected{outParse, "Unknown argument\n", 0, ""}},
		{"negative: taprio 17 max-sdu read past index 16 (W29)", parseTaprioQopt,
			"max-sdu " + strings.Repeat("0 ", 16) + "max-sdu 0", expected{outNotImpl, "", 0, ""}},
		{"negative: taprio duplicate cycle-time", parseTaprioQopt, "cycle-time 5 cycle-time 6",
			expected{outParse, "duplicate \"cycle-time\"", 0, ""}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var errb bytes.Buffer
			r := &runner{stderr: &errb, core: tcCore{clockFactor: 1, tickInUsec: 1}}
			opts, err := tc.parse(r, strings.Fields(tc.args), "d0")
			var ec exitCode
			got := outOK
			switch {
			case err == nil:
			case errors.Is(err, errKindParse):
				got = outParse
			case errors.Is(err, errNotImplemented):
				got = outNotImpl
			case errors.As(err, &ec) && ec == -1:
				got = outExit
			default:
				t.Fatalf("unexpected err %v", err)
			}
			if got != tc.expected.outcome {
				t.Fatalf("outcome %s (%v), want %s; stderr %q", got, err, tc.expected.outcome, errb.String())
			}
			if !strings.Contains(errb.String(), tc.expected.stderr) {
				t.Errorf("stderr %q lacks %q", errb.String(), tc.expected.stderr)
			}
			if tc.expected.stderr == "" && got != outNotImpl && errb.Len() != 0 {
				t.Errorf("stderr %q, want none", errb.String())
			}
			if got != outOK || opts == nil {
				return
			}
			ab := xtcpnl.NewAttrBuilder(make([]byte, 8192))
			if err := opts(&ab); err != nil {
				t.Fatal(err)
			}
			if tc.expected.attrs != 0 && ab.Len() != tc.expected.attrs {
				t.Errorf("attrs %d bytes, want %d: %x", ab.Len(), tc.expected.attrs, ab.Bytes())
			}
			if h := hex.EncodeToString(ab.Bytes()); !strings.Contains(h, tc.expected.has) {
				t.Errorf("attrs %s lack %s", h, tc.expected.has)
			}
		})
	}
}

// TestGetClockid is tc_util.c get_clockid: a CLOCK_ anywhere drops the
// first six bytes.
func TestGetClockid(t *testing.T) {
	tests := []struct {
		description string
		in          string
		expected    int32
		ok          bool
	}{
		{"positive: TAI", "TAI", 11, true},
		{"positive: CLOCK_ prefix, any case", "clock_monotonic", 1, true},
		{"negative: unknown clock", "CLOCK_PROCESS", 0, false},
		{"corner: CLOCK_ not at the start drops the wrong bytes", "xCLOCK_TAI", 0, false},
		{"boundary: empty", "", 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, ok := getClockid(tc.in)
			if got != tc.expected || ok != tc.ok {
				t.Errorf("getClockid(%q) = %d, %t; want %d, %t", tc.in, got, ok, tc.expected, tc.ok)
			}
		})
	}
}

// TestGetS64Strtok is lib/utils.c get_s64 in base 10 and strtok on '@'.
func TestGetS64Strtok(t *testing.T) {
	s64 := []struct {
		description string
		in          string
		expected    int64
		ok          bool
	}{
		{"positive: negative number", "-5", -5, true},
		{"negative: hex is not base 10", "0x10", 0, false},
		{"boundary: LLONG_MAX is ERANGE's value", "9223372036854775807", 0, false},
		{"boundary: one below LLONG_MAX", "9223372036854775806", 9223372036854775806, true},
		{"corner: empty", "", 0, false},
	}
	for _, tc := range s64 {
		t.Run(tc.description, func(t *testing.T) {
			got, ok := getS64(tc.in, 10)
			if got != tc.expected || ok != tc.ok {
				t.Errorf("getS64(%q) = %d, %t; want %d, %t", tc.in, got, ok, tc.expected, tc.ok)
			}
		})
	}
	toks := []struct {
		description string
		in          string
		expected    [2]string
		ok          [2]bool
	}{
		{"positive: count@offset", "4@0", [2]string{"4", "0"}, [2]bool{true, true}},
		{"corner: leading and doubled @ are skipped", "@@4@@0", [2]string{"4", "0"}, [2]bool{true, true}},
		{"negative: no offset", "4@", [2]string{"4", ""}, [2]bool{true, false}},
		{"boundary: only @", "@", [2]string{"", ""}, [2]bool{false, false}},
	}
	for _, tc := range toks {
		t.Run(tc.description, func(t *testing.T) {
			t1, ok1, t2, ok2 := strtokAt(tc.in)
			if [2]string{t1, t2} != tc.expected || [2]bool{ok1, ok2} != tc.ok {
				t.Errorf("strtokAt(%q) = %q %t %q %t", tc.in, t1, ok1, t2, ok2)
			}
		})
	}
}
