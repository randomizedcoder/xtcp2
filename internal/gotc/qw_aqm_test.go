//go:build gotc_write

package gotc

import (
	"bytes"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// aqmAttr is one TCA_OPTIONS member a row checks: its payload as hex, or
// absent when hex is "-". off > 0 checks one byte at that payload offset.
type aqmAttr struct {
	t   uint16
	hex string
	off int
}

// TestGotcAqmWrite is the increment-16 kinds' parse_qopt on the leads
// (W42-W63) and their edges: how each ends, its whole stderr (taken from
// the host's tc 7.2.0), and the TCA_OPTIONS members it sends. The full
// requests are the tcawrite corpus's and tdc's.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcAqmWrite
func TestGotcAqmWrite(t *testing.T) {
	type expected struct {
		outcome string
		stderr  string // exact
		attrs   []aqmAttr
		flags   uint16 // nlmsg flags the parser adds
	}
	bad := func(s string) expected { return expected{outParse, s, nil, 0} }
	ok := func(stderr string, a ...aqmAttr) expected { return expected{outOK, stderr, a, 0} }
	absent := func(t uint16) aqmAttr { return aqmAttr{t, "-", 0} }
	gredVQ := "limit 60KB min 15KB max 45KB avpkt 1000 burst 20 bandwidth 10Mbit vq 1 "
	tests := []struct {
		description string
		parse       kindParser
		args        string
		expected    expected
	}{
		{"positive: red defaults, MAX_P 0.02 and the flag selector", parseRedQopt, "limit 400k min 30k max 90k avpkt 1k",
			ok("RED: set bandwidth to 10Mbit\n", aqmAttr{xtcpnl.TcaRedMaxP, "51b81e05", 0},
				aqmAttr{xtcpnl.TcaRedFlags, "000000000f000000", 0})},
		{"positive: red qevent block", parseRedQopt, "limit 400k avpkt 1k bandwidth 10Mbit qevent early_drop block 10",
			ok("", aqmAttr{xtcpnl.TcaRedEarlyDropBlock, "0a000000", 0}, absent(xtcpnl.TcaRedMarkBlock))},
		{"negative: red qevent twice", parseRedQopt, "limit 400k avpkt 1k qevent early_drop block 10 qevent early_drop block 11",
			bad("Duplicate qevent\n")},
		{"negative: red unknown qevent", parseRedQopt, "limit 400k avpkt 1k qevent bogus block 1", bad("Unknown qevent `bogus'\n")},
		{"negative: red qevent block 0", parseRedQopt, "limit 400k avpkt 1k qevent mark block 0", bad("Illegal qevent block index\n")},
		{"boundary: red probability 1 is MAX_P 0 (W43)", parseRedQopt, "limit 400k avpkt 1k bandwidth 10Mbit probability 1",
			ok("", aqmAttr{xtcpnl.TcaRedMaxP, "00000000", 0})},
		{"positive: gred setup sets NLM_F_CREATE", parseGredQopt, "setup vqs 4 default 0",
			expected{outOK, "", []aqmAttr{{xtcpnl.TcaGredDps, "040000000000000000000000", 0}}, unix.NLM_F_CREATE}},
		{"negative: gred prio 300 is sent as 44 (W42)", parseGredQopt, gredVQ + "prio 300",
			ok("", aqmAttr{xtcpnl.TcaGredParms, "2c", 43})},
		{"corner: gred prio abc is sent as 0 (W42)", parseGredQopt, gredVQ + "prio abc",
			ok("", aqmAttr{xtcpnl.TcaGredParms, "00", 43})},
		{"corner: gred default checked before a later vqs (W45)", parseGredQopt, "setup vqs 4 default 3 vqs 2",
			expected{outOK, "", []aqmAttr{{xtcpnl.TcaGredDps, "020000000300000000000000", 0}}, unix.NLM_F_CREATE}},
		{"corner: gred ecn before setup is dropped (W46)", parseGredQopt, "ecn setup vqs 4 default 0",
			expected{outOK, "", []aqmAttr{{xtcpnl.TcaGredDps, "040000000000000000000000", 0}}, unix.NLM_F_CREATE}},
		{"negative: gred limit before setup", parseGredQopt, "limit 1k setup vqs 4 default 0", bad("Illegal \"setup\"\n")},
		{"negative: gred default before vqs", parseGredQopt, "setup default 1", bad("\"default\" must be defined after \"vqs\"\n")},
		{"boundary: gred 17 vqs", parseGredQopt, "setup vqs 17", bad("GRED: only 16 VQs are currently supported\n")},
		{"negative: choke avpkt 0 (W58)", parseChokeQopt, "limit 1000 bandwidth 10Mbit avpkt 0",
			bad("CHOKE: failed to calculate EWMA constant.\n")},
		{"boundary: choke thresholds wrap in 32 bits (W44)", parseChokeQopt,
			"limit 2000000 bandwidth 10Mbit min 1500000 max 1600000 avpkt 3000",
			bad("CHOKE: WARNING. Burst 1533333 seems to be too large.\nCHOKE: failed to calculate probability.\n")},
		{"negative: sfb has no help (W59)", parseSfbQopt, "help", bad("What is \"help\"?\n" +
			"Usage: ... sfb [ rehash SECS ] [ db SECS ]\n\t    [ limit PACKETS ] [ max PACKETS ] [ target PACKETS ]\n" +
			"\t    [ increment FLOAT ] [ decrement FLOAT ]\n\t    [ penalty_rate PPS ] [ penalty_burst PACKETS ]\n")},
		{"negative: fq_pie ecn_prob 100", flatParser(&fqPieSpec), "ecn_prob 100", bad("Illegal \"ecn_prob\"\n")},
		{"corner: codel zeros are not sent", flatParser(&codelSpec), "limit 0 target 0 interval 0",
			ok("", absent(xtcpnl.TcaCodelLimit), absent(xtcpnl.TcaCodelTarget), absent(xtcpnl.TcaCodelInterval))},
		{"negative: codel unknown word", flatParser(&codelSpec), "bogus", bad("What is \"bogus\"?\n" +
			"Usage: ... codel [ limit PACKETS ] [ target TIME ]\n\t\t [ interval TIME ] [ ecn | noecn ]\n\t\t [ ce_threshold TIME ]\n")},
		{"positive: pie noecn is a 0 int", flatParser(&pieSpec), "noecn", ok("", aqmAttr{xtcpnl.TcaPieEcn, "00000000", 0})},
		{"positive: cake preset and ethernet framing", parseCakeQopt, "bandwidth 10mbit lan ethernet",
			ok("", aqmAttr{xtcpnl.TcaCakeBaseRate64, "d012130000000000", 0}, aqmAttr{xtcpnl.TcaCakeOverhead, "26000000", 0},
				aqmAttr{xtcpnl.TcaCakeMpu, "54000000", 0}, aqmAttr{xtcpnl.TcaCakeRtt, "e8030000", 0},
				aqmAttr{xtcpnl.TcaCakeTarget, "32000000", 0}, aqmAttr{xtcpnl.TcaCakeAutorate, "00000000", 0})},
		{"negative: cake second preset is duparg (W50)", parseCakeQopt, "lan metro",
			expected{outExit, "Error: duplicate \"metro\": \"lan\" is the second value.\n", nil, 0}},
		{"corner: cake rtt 0 sends TARGET 1 and no RTT (W47)", parseCakeQopt, "rtt 0",
			ok("", aqmAttr{xtcpnl.TcaCakeTarget, "01000000", 0}, absent(xtcpnl.TcaCakeRtt))},
		{"corner: cake bandwidth after autorate clears it (W48)", parseCakeQopt, "autorate-ingress bandwidth 10mbit",
			ok("", aqmAttr{xtcpnl.TcaCakeAutorate, "00000000", 0})},
		{"corner: cake autorate after bandwidth keeps it (W48)", parseCakeQopt, "bandwidth 10mbit autorate-ingress",
			ok("", aqmAttr{xtcpnl.TcaCakeAutorate, "01000000", 0})},
		{"boundary: cake ether-vlan seventy times is overhead 280 (W49)", parseCakeQopt, strings.Repeat("ether-vlan ", 70),
			ok("", aqmAttr{xtcpnl.TcaCakeOverhead, "18010000", 0})},
		{"corner: cake raw stays set under ethernet (W49)", parseCakeQopt, "raw ethernet",
			ok("", aqmAttr{xtcpnl.TcaCakeRaw, "00000000", 0}, aqmAttr{xtcpnl.TcaCakeOverhead, "26000000", 0})},
		{"corner: cake ethernet mpu 0 sends no MPU (W51)", parseCakeQopt, "ethernet mpu 0", ok("", absent(xtcpnl.TcaCakeMpu))},
		{"negative: cake overhead 300 ends in a literal backslash-n (W62)", parseCakeQopt, "overhead 300",
			bad("Illegal \"overhead\", valid range is -64 to 256\\n")},
		{"negative: cake mpu -1 (W62)", parseCakeQopt, "mpu -1", bad("Illegal \"mpu\", valid range is 0 to 256\\n")},
		{"boundary: cake overhead 4294967296 narrows to 0 (W63)", parseCakeQopt, "overhead 4294967296",
			ok("", aqmAttr{xtcpnl.TcaCakeOverhead, "00000000", 0})},
		{"corner: cake overhead of an empty word is 0 (W63)", parseCakeQopt, "overhead ''",
			ok("", aqmAttr{xtcpnl.TcaCakeOverhead, "00000000", 0})},
		{"positive: dualpi2 auto-config from typical_rtt", parseDualpi2Qopt, "typical_rtt 20ms",
			ok("Auto-config [max_rtt: 120ms, typical_rtt: 20ms]: target=20ms tupdate=20ms alpha=0.138889 beta=2.500000\n",
				aqmAttr{xtcpnl.TcaDualpi2Target, "204e0000", 0}, aqmAttr{xtcpnl.TcaDualpi2Tupdate, "204e0000", 0})},
		{"boundary: dualpi2 rtt_max wraps to 0 (W53)", parseDualpi2Qopt, "typical_rtt 2147.483648s",
			bad("max_rtt=0us is too low and cause beta to overflow!\n")},
		{"negative: dualpi2 typical over max", parseDualpi2Qopt, "max_rtt 10ms typical_rtt 20ms", bad("typical_rtt must be <= max_rtt!\n")},
		{"corner: dualpi2 alpha nan is sent as 0 (W52)", parseDualpi2Qopt, "alpha nan",
			ok("", aqmAttr{xtcpnl.TcaDualpi2Alpha, "00000000", 0})},
		{"corner: dualpi2 small alpha warns and is 0", parseDualpi2Qopt, "alpha 0.001",
			ok("Warning: \"alpha\" is too small and will be rounded to zero.\n", aqmAttr{xtcpnl.TcaDualpi2Alpha, "00000000", 0})},
		{"negative: dualpi2 alpha past its max", parseDualpi2Qopt, "alpha 99999999", bad("Illegal \"alpha\"\n")},
		{"corner: dualpi2 classic_protection % is 0 (W55)", parseDualpi2Qopt, "classic_protection %",
			ok("", aqmAttr{xtcpnl.TcaDualpi2CProtection, "00", 0})},
		{"corner: dualpi2 bare step_thresh is microseconds (W54)", parseDualpi2Qopt, "step_thresh 10",
			ok("", aqmAttr{xtcpnl.TcaDualpi2StepThreshUs, "0a000000", 0}, absent(xtcpnl.TcaDualpi2StepThreshPkts))},
		{"corner: dualpi2 step_thresh 10p is packets (W54)", parseDualpi2Qopt, "step_thresh 10p",
			ok("", aqmAttr{xtcpnl.TcaDualpi2StepThreshPkts, "0a000000", 0})},
		{"corner: dualpi2 step_thresh 0 is not sent (W54)", parseDualpi2Qopt, "step_thresh 0",
			ok("", absent(xtcpnl.TcaDualpi2StepThreshUs))},
		{"negative: dualpi2 coupling_factor 256", parseDualpi2Qopt, "coupling_factor 256", bad("Illegal \"coupling_factor\"\n")},
		{"negative: dualpi2 step_thresh 10q", parseDualpi2Qopt, "step_thresh 10q", bad("Illegal \"step_thresh\"\n")},
		{"negative: plug unknown word", parsePlugQopt, "bogus",
			bad("plug: unknown parameter \"bogus\"\nUsage: ... plug [block | release | release_indefinite | limit NUMBER]\n")},
		{"negative: skbprio bad limit", parseSkbprioQopt, "limit zz", bad("skbprio: Illegal \"limit\" value:\"zz\"\n")},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var errb bytes.Buffer
			r := &runner{stderr: &errb, core: tcCore{clockFactor: 1, tickInUsec: 1}}
			args := strings.Fields(tc.args)
			for i, a := range args {
				if a == "''" {
					args[i] = ""
				}
			}
			opts, err := tc.parse(r, args, "d0")
			var ec exitCode
			got := outOK
			switch {
			case err == nil:
			case errors.Is(err, errKindParse):
				got = outParse
			case errors.As(err, &ec) && ec == -1:
				got = outExit
			default:
				t.Fatalf("unexpected err %v", err)
			}
			if got != tc.expected.outcome {
				t.Fatalf("outcome %s (%v), want %s; stderr %q", got, err, tc.expected.outcome, errb.String())
			}
			if errb.String() != tc.expected.stderr {
				t.Errorf("stderr %q, want %q", errb.String(), tc.expected.stderr)
			}
			if r.nlFlags != tc.expected.flags {
				t.Errorf("nlFlags %#x, want %#x", r.nlFlags, tc.expected.flags)
			}
			if got != outOK {
				return
			}
			checkAqmAttrs(t, opts, tc.expected.attrs)
		})
	}
}

// checkAqmAttrs builds opts and checks the TCA_OPTIONS members.
func checkAqmAttrs(t *testing.T, opts func(*xtcpnl.AttrBuilder) error, want []aqmAttr) {
	t.Helper()
	ab := xtcpnl.NewAttrBuilder(make([]byte, 8192))
	if err := opts(&ab); err != nil {
		t.Fatal(err)
	}
	b := ab.Bytes()
	if len(b) < 4 {
		t.Fatalf("no TCA_OPTIONS: %x", b)
	}
	tb, err := xtcpnl.ParseAttrTable(b[4:], 32)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range want {
		v := tb.Bytes(w.t)
		switch {
		case w.hex == "-":
			if tb.Has(w.t) {
				t.Errorf("attr %d present: %x", w.t, v)
			}
		case w.off > 0:
			if len(v) <= w.off || hex.EncodeToString(v[w.off:w.off+1]) != w.hex {
				t.Errorf("attr %d byte %d: %x, want %s", w.t, w.off, v, w.hex)
			}
		case hex.EncodeToString(v) != w.hex:
			t.Errorf("attr %d = %x, want %s", w.t, v, w.hex)
		}
	}
}

// TestRedEvalIdleDamping is tc_red_eval_idle_damping's stab: entry 0 is 0,
// 255 is 31, and the clamp at 31. The xmit time is at least one tick, so
// an entry is at most 254*ln 2 and the u8 store before the clamp never
// wraps.
//
// go test -tags gotc_write ./internal/gotc/ -run TestRedEvalIdleDamping
func TestRedEvalIdleDamping(t *testing.T) {
	tests := []struct {
		description      string
		wlog             int
		avpkt, bps       uint32
		expectedClog     int
		expectedEntry1   uint8
		expectedEntry254 uint8
	}{
		{"positive: red's tcaqm fixture (Wlog 9, avpkt 1000, 10Mbit)", 9, 1000, 1250000, 0, 0, 0},
		{"boundary: the one-tick xmit floor: clog 0, entry 1 is 0, entry 254 clamps at 31", 1, 1, 0xffffffff, 0, 0, 31},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			r := &runner{core: tcCore{clockFactor: 1, tickInUsec: 1}}
			var sb redStab
			clog := r.redEvalIdleDamping(tc.wlog, tc.avpkt, tc.bps, &sb)
			if sb[0] != 0 || sb[255] != 31 {
				t.Errorf("ends %d %d, want 0 31", sb[0], sb[255])
			}
			if tc.expectedClog != 0 && clog != tc.expectedClog {
				t.Errorf("clog %d, want %d", clog, tc.expectedClog)
			}
			if tc.expectedEntry254 != 0 && (sb[1] != tc.expectedEntry1 || sb[254] != tc.expectedEntry254) {
				t.Errorf("entries %d %d, want %d %d", sb[1], sb[254], tc.expectedEntry1, tc.expectedEntry254)
			}
		})
	}
}

// TestCDoubleToU8 is gcc's (unsigned char) of a double, from the probe
// in qw_red.go's comment.
//
// go test -tags gotc_write ./internal/gotc/ -run TestCDoubleToU8
func TestCDoubleToU8(t *testing.T) {
	tests := []struct {
		description string
		in          float64
		expected    uint8
	}{
		{"positive: truncation", 30.9, 30},
		{"boundary: 255.9", 255.9, 255},
		{"boundary: 256.5 wraps to 0", 256.5, 0},
		{"corner: 300 is its low byte", 300, 44},
		{"corner: past int32 is INT_MIN's low byte", 3e9, 0},
		{"negative: -1 is 255", -1, 255},
		{"negative: -300.5 is 212", -300.5, 212},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := cDoubleToU8(tc.in); got != tc.expected {
				t.Errorf("cDoubleToU8(%v) = %d, want %d", tc.in, got, tc.expected)
			}
		})
	}
}

// TestCSscanfDouble is sscanf(s, "%lg", &d) == 1 against glibc (each
// expected value was printed by a C probe on the host): a prefix that
// stops short of a complete number fails, unlike strtod (PR 362 review).
func TestCSscanfDouble(t *testing.T) {
	inf, nan := math.Inf(1), math.NaN()
	tests := []struct {
		description string
		in          string
		expected    float64
		ok          bool
	}{
		{"positive: decimal", "0.02", 0.02, true},
		{"positive: trailing junk after a complete number", "0.02junk", 0.02, true},
		{"positive: exponent", "1e+5", 1e5, true},
		{"positive: exponent then junk", "1e5x", 1e5, true},
		{"positive: hex float", "0X1P-2", 0.25, true},
		{"positive: hex without exponent stops at g", "0x1g", 1, true},
		{"positive: leading space", " 1", 1, true},
		{"boundary: trailing dot", "1.", 1, true},
		{"boundary: leading dot", ".5", 0.5, true},
		{"corner: inf then junk", "infx", inf, true},
		{"corner: infinity", "infinity", inf, true},
		{"corner: -inf", "-inf", math.Inf(-1), true},
		{"corner: nan", "nan", nan, true},
		{"corner: nan(chars)", "nan(1)", nan, true},
		{"negative: bare exponent", "1e", 0, false},
		{"negative: exponent sign only", "1e+", 0, false},
		{"negative: exponent minus only", "1e-", 0, false},
		{"negative: doubled e", "1ee", 0, false},
		{"negative: 0x alone", "0x", 0, false},
		{"negative: hex exponent missing", "0x1p", 0, false},
		{"negative: hex exponent sign only", "0x1p+", 0, false},
		{"negative: hex with no digits", "0x.p1", 0, false},
		{"negative: partial infinity", "infin", 0, false},
		{"negative: partial inf", "in", 0, false},
		{"negative: partial nan", "na", 0, false},
		{"negative: unclosed nan(", "nan(1", 0, false},
		{"negative: dot alone", ".", 0, false},
		{"negative: sign alone", "-", 0, false},
		{"negative: empty", "", 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, ok := cSscanfDouble(tc.in)
			same := got == tc.expected || math.IsNaN(got) && math.IsNaN(tc.expected)
			if ok != tc.ok || (ok && !same) {
				t.Errorf("cSscanfDouble(%q) = %v, %v; want %v, %v", tc.in, got, ok, tc.expected, tc.ok)
			}
		})
	}
}

// TestRedProbabilityScanf holds red, gred and choke to tc's refusal of an
// incomplete probability (sscanf "%lg" fails), and its acceptance of a
// complete one followed by junk (PR 362 review).
func TestRedProbabilityScanf(t *testing.T) {
	kinds := []struct {
		name  string
		parse kindParser
		base  string
	}{
		{"red", parseRedQopt, "limit 400k avpkt 1000 bandwidth 10Mbit"},
		{"gred", parseGredQopt, "limit 60k min 15k max 45k avpkt 1000 bandwidth 10Mbit vq 1"},
		{"choke", parseChokeQopt, "limit 1000 bandwidth 10Mbit"},
	}
	tests := []struct {
		description string
		prob        string
		expected    string // "" for success, else tc's stderr
	}{
		{"negative: bare exponent", "1e", "Illegal \"probability\"\n"},
		{"negative: hex exponent sign only", "0x1p+", "Illegal \"probability\"\n"},
		{"negative: partial infinity", "infin", "Illegal \"probability\"\n"},
		{"positive: trailing junk is accepted", "0.02junk", ""},
	}
	for _, k := range kinds {
		for _, tc := range tests {
			t.Run(k.name+"/"+tc.description, func(t *testing.T) {
				var stderr bytes.Buffer
				r := &runner{stderr: &stderr, core: tcCore{clockFactor: 1, tickInUsec: 1}}
				_, err := k.parse(r, append(strings.Fields(k.base), "probability", tc.prob), "")
				got := stderr.String()
				if tc.expected == "" {
					if err != nil {
						t.Fatalf("err %v, stderr %q; want success", err, got)
					}
					return
				}
				if !errors.Is(err, errKindParse) || got != tc.expected {
					t.Fatalf("err %v, stderr %q; want errKindParse and %q", err, got, tc.expected)
				}
			})
		}
	}
}
