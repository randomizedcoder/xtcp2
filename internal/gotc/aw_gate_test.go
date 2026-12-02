//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// gateEntryFmt is a sched-entry's -1: explain_entry_format and the
// incomplete message.
const gateEntryFmt = "Usage: sched-entry <open | close> <interval> [ <interval ipv> <octets max bytes> ]\n" +
	"\"sched-entry\" is incomplete\n"

// gateEntryAttrs is each ONE_ENTRY's attributes in ENTRY_LIST.
func gateEntryAttrs(t *testing.T, opts map[uint16][]byte) []map[uint16][]byte {
	t.Helper()
	b, ok := opts[xtcpnl.TcaGateEntryList]
	if !ok {
		t.Fatal("no ENTRY_LIST")
	}
	var out []map[uint16][]byte
	for len(b) >= 4 {
		l := int(binary.LittleEndian.Uint16(b))
		if l < 4 || l > len(b) {
			break
		}
		out = append(out, rtAttrs(b[4:l]))
		b = b[min((l+3)&^3, len(b)):]
	}
	return out
}

// gateEntriesAre checks each entry's open flag, interval, ipv and
// maxoctets.
func gateEntriesAre(want ...gateEntry) func(*testing.T, map[uint16][]byte) {
	return func(t *testing.T, opts map[uint16][]byte) {
		t.Helper()
		got := gateEntryAttrs(t, opts)
		if len(got) != len(want) {
			t.Fatalf("%d entries, want %d", len(got), len(want))
		}
		for i, w := range want {
			_, open := got[i][xtcpnl.TcaGateEntryGate]
			e := gateEntry{open: open,
				interval:  binary.LittleEndian.Uint32(got[i][xtcpnl.TcaGateEntryInterval]),
				ipv:       cint.Int(binary.LittleEndian.Uint32(got[i][xtcpnl.TcaGateEntryIpv])),
				maxoctets: cint.Int(binary.LittleEndian.Uint32(got[i][xtcpnl.TcaGateEntryMaxOctets]))}
			if e != w {
				t.Errorf("entry %d = %+v, want %+v", i, e, w)
			}
		}
	}
}

func le64b(v uint64) []byte { return binary.LittleEndian.AppendUint64(nil, v) }

// TestGotcGateWrite is aw_gate.go: tcact2write rows are held to tc's
// bytes, the rest are fake rows checked attribute by attribute.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcGateWrite
func TestGotcGateWrite(t *testing.T) {
	entries := func(n int, state string) []string {
		w := []string{"gate"}
		for range n {
			w = append(w, "sched-entry", state, "1000")
		}
		return append(w, "index", "1")
	}
	cases := []awCase{
		{"positive: entries and times as the plan's example", "",
			strings.Fields("gate base-time 1 cycle-time 2ms clockid CLOCK_TAI sched-entry open 1ms 2 1000 sched-entry close 1ms"),
			awExpected{reqs: 1, opts: all(
				optBytes(xtcpnl.TcaGateBaseTime, le64b(1)), optBytes(xtcpnl.TcaGateCycleTime, le64b(2000000)),
				optBytes(xtcpnl.TcaGateClockid, le32b(11)), optAbsent(xtcpnl.TcaGatePriority), optAbsent(xtcpnl.TcaGateFlags),
				parmsU32At(xtcpnl.TcaGateParms, 8, tcActPipe),
				gateEntriesAre(gateEntry{true, 1000000, 2, 1000}, gateEntry{false, 1000000, -1, -1}))}},
		{"positive: every option and three entries as tc sends them", act2Row("ec-179"), nil, awExpected{}},
		{"positive: two entries with base-time and cycle-time", act2Row("ec-190"), nil, awExpected{}},
		{"positive: each clockid name, with or without CLOCK_ and case", act2Row("ec-189"), nil, awExpected{}},
		{"negative: a bad state is the entry usage and incomplete (W300)", act2Row("ng-107"), nil, awExpected{rc: 255, stderr: gateEntryFmt + parseTail(6, "gate")}},
		{"negative: help is explain's exit(-1) (W301)", "", []string{"gate", "help"}, awExpected{rc: 255, has: "permitted to pas the gate"}},
		{"negative: a bare gate is incomplete", act2Row("ng-102"), nil, awExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: index is base 10, invarg's exit (W296, W301)", act2Row("ng-104"), nil, awExpected{rc: 255, stderr: "Error: argument \"0x1\" is wrong: index\n"}},
		{"negative: an unknown clockid", act2Row("ng-118"), nil, awExpected{rc: 255, stderr: "Error: argument \"FOO\" is wrong: clockid\n"}},
		{"negative: no entry and no index", act2Row("ng-119"), nil, awExpected{rc: 255, stderr: "gate: must add at least one entry\n" + parseTail(3, "gate")}},
		{"boundary: 30 open entries fit their 1024 bound", "", entries(30, "open"), awExpected{reqs: 1}},
		{"boundary: 31 open entries: the 31st's header is refused and its end patches its first attribute (W293)", "", entries(31, "open"),
			awExpected{reqs: 1, stderr: "addattr_l ERROR: message exceeded bound of 1024\n"}},
		{"boundary: 40 open entries: ten refused headers (W293)", "", entries(40, "open"),
			awExpected{reqs: 1, stderr: strings.Repeat("addattr_l ERROR: message exceeded bound of 1024\n", 10)}},
		{"boundary: the captured 31-entry row byte for byte (W293)", act2Row("ec-197"), nil,
			awExpected{stderr: "addattr_l ERROR: message exceeded bound of 1024\nWarning: Attribute isn't type 'entry'.\n"}},
		{"boundary: interval 4294967295ns is sent", act2Row("ec-194"), nil, awExpected{}},
		{"boundary: interval 4294967296 is too large", act2Row("ng-117"), nil, awExpected{rc: 255, stderr: "\"interval\" is too large\n" + parseTail(8, "gate")}},
		{"boundary: maxoctets 2147483648 is too large", act2Row("ng-103"), nil, awExpected{rc: 255, stderr: "\"maxoctets\" is too large\n" + parseTail(8, "gate")}},
		{"corner: maxoctets 1.5 is get_size's 1, and the word is used (W295)", act2Row("ec-200"), nil, awExpected{}},
		{"corner: maxoctets 5G keeps get_size's low 32 bits and is read again (W295)", "", strings.Fields("gate sched-entry open 1ms 1 5G"),
			awExpected{rc: 255, has: "Bad action type 5G"}},
		{"corner: maxoctets 0kb is 0, so -1 stays (W295)", act2Row("ec-201"), nil, awExpected{}},
		{"corner: a word after a numeric ipv meets get_size's uninitialised store, refused by name (W294)", "",
			strings.Fields("gate sched-entry open 100 1 sched-entry close 50"), awExpected{rc: 255, has: "(W294)"}},
		{"corner: inf base-time is a UB cast, refused by name (W297)", "", strings.Fields("gate base-time inf sched-entry open 1000000 -1 -1 index 1"),
			awExpected{rc: 255, has: "(W297)"}},
		{"corner: nan and 1e30 are refused by name too (W297)", "", strings.Fields("gate cycle-time 1e30 base-time nan sched-entry open 1000000"),
			awExpected{rc: 255, has: "(W297)"}},
		{"corner: an interval past 2^63 is refused by name (W297)", "", strings.Fields("gate sched-entry open 1e19"),
			awExpected{rc: 255, has: "(W297)"}},
		{"corner: 0 means unset: priority -1 and zero flags and times are not sent (W299)", act2Row("ec-209"), nil, awExpected{}},
		{"corner: priority -1 alone is not sent (W299)", "", strings.Fields("gate priority -1 flags 0 sched-entry open 1000000"),
			awExpected{reqs: 1, opts: all(optAbsent(xtcpnl.TcaGatePriority), optAbsent(xtcpnl.TcaGateFlags))}},
		{"corner: base-time -1 is u64 max (W298)", act2Row("ec-208"), nil, awExpected{}},
		{"corner: base-time -1ms is invarg (W298)", act2Row("ng-106"), nil, awExpected{rc: 255, stderr: "Error: argument \"-1ms\" is wrong: base-time\n"}},
		{"corner: a closed entry's ipv and maxoctets are -1 (W304)", "", strings.Fields("gate sched-entry close 1000000 3 8000"),
			awExpected{reqs: 1, opts: gateEntriesAre(gateEntry{false, 1000000, -1, -1})}},
		{"corner: p is priority and c cycle-time (W302)", act2Row("ec-210"), nil, awExpected{}},
		{"corner: index after the control word is a kind (W303)", act2Row("ng-114"), nil,
			awExpected{rc: 255, stderr: "Error: Failed to load TC action module.\n" + talkErr}},
		{"corner: gate index 5 sends an empty ENTRY_LIST (W305)", act2Row("ng-116"), nil,
			awExpected{rc: 255, stderr: "Error: The entry list is empty.\n" + talkErr}},
		{"corner: fractions truncate and hex goes through strtod (W296)", act2Row("ec-203"), nil, awExpected{}},
	}
	runAwCases(t, cases)
}

// TestGateHelpers is aw_gate.go's pure helpers.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGateHelpers
func TestGateHelpers(t *testing.T) {
	t.Run("gateTime64", func(t *testing.T) {
		for _, tc := range []struct {
			description, in string
			expected        int64
			ok, refused     bool
		}{
			{"positive: nanoseconds", "100ns", 100, true, false},
			{"positive: milliseconds", "2ms", 2000000, true, false},
			{"negative: a negative time", "-1ms", 0, false, false},
			{"negative: an unknown suffix", "1h", 0, false, false},
			{"negative: ERANGE", "1e400", 0, false, false},
			{"boundary: the largest double below 2^63", "9223372036854774784", 9223372036854774784, true, false},
			{"boundary: 2^63 is a UB cast", "9223372036854775808", 0, false, true},
			{"corner: inf", "inf", 0, false, true},
			{"corner: nan", "nan", 0, false, true},
			{"corner: a fraction truncates", "1.9ns", 1, true, false},
			{"corner: hex through strtod", "0x10", 16, true, false},
		} {
			t.Run(tc.description, func(t *testing.T) {
				v, ok, err := gateTime64(tc.in)
				if (err != nil) != tc.refused || ok != tc.ok || v != tc.expected {
					t.Errorf("gateTime64(%q) = %d, %v, %v; want %d, %v, refused %v", tc.in, v, ok, err, tc.expected, tc.ok, tc.refused)
				}
			})
		}
	})
	t.Run("gateGetSize", func(t *testing.T) {
		for _, tc := range []struct {
			description, in string
			expected        uint32
			wrote, ok       bool
		}{
			{"positive: kilobytes", "8k", 8192, true, true},
			{"positive: a fraction is its floor", "1.5", 1, true, true},
			{"negative: a word stores nothing (W294)", "index", 0, false, false},
			{"negative: an unknown suffix stores nothing (W294)", "1h", 0, false, false},
			{"boundary: u32 max", "4294967295", math.MaxUint32, true, true},
			{"boundary: 2^32 stores its low 32 bits and fails (W295)", "4294967296", 0, true, false},
			{"corner: 5G stores 1 GiB and fails (W295)", "5G", 1 << 30, true, false},
			{"corner: zero", "0kb", 0, true, true},
		} {
			t.Run(tc.description, func(t *testing.T) {
				v, wrote, ok := gateGetSize(tc.in)
				if v != tc.expected || wrote != tc.wrote || ok != tc.ok {
					t.Errorf("gateGetSize(%q) = %d, %v, %v; want %d, %v, %v", tc.in, v, wrote, ok, tc.expected, tc.wrote, tc.ok)
				}
			})
		}
	})
	t.Run("gateState", func(t *testing.T) {
		for _, tc := range []struct {
			description, in string
			expected        string
		}{
			{"positive: open", "open", "open"},
			{"positive: close", "close", "close"},
			{"negative: a typo", "opn", "bad"},
			{"boundary: a prefix is not enough", "o", "bad"},
			{"corner: strcasecmp", "OpEn", "open"},
		} {
			t.Run(tc.description, func(t *testing.T) {
				open, ok := gateState(tc.in)
				got := "bad"
				switch {
				case ok && open:
					got = "open"
				case ok:
					got = "close"
				}
				if got != tc.expected {
					t.Errorf("gateState(%q) = %s, want %s", tc.in, got, tc.expected)
				}
			})
		}
	})
}
