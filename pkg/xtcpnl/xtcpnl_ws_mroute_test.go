package xtcpnl

// The W2 rows' O3/O4 (tools/nlcapgen matrix_mroute.go): ip mroute and ip
// mrule. Every RTM_NEWROUTE (multicast family) and RTM_NEWRULE reply in a
// row's ip.pcap and readback captures decodes through ParseNewRoute and
// ParseRule, and each entry ip printed, text or JSON, equals a decoded one:
// the (S,G), the number of oifs, the table, the -s counters; the rule's
// preference and table.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// mrtTableNames are rt_tables' names for the tables these rows print.
var mrtTableNames = map[uint32]string{253: "default", 254: "main", 255: "local"}

func mrtTableName(t uint32) string {
	if n, ok := mrtTableNames[t]; ok {
		return n
	}
	return strconv.FormatUint(uint64(t), 10)
}

// mrouteKey is an entry as the oracle compares it: "(S,G) oifs=N" and the
// table when ip printed one.
func mrouteKey(r *RouteInfo, withTable bool) string {
	k := fmt.Sprintf("(%s,%s) oifs=%d", net.IP(r.Src), net.IP(r.Dst), len(r.Multipath))
	if withTable {
		k += " table=" + mrtTableName(r.Table)
	}
	return k
}

var (
	mrouteLineRE  = regexp.MustCompile(`^\(([^,]+),([^)]+)\)\s+Iif: (\S+)\s+(?:Oifs: (.*?)\s+)?State: (\S+)(?: Table: (\S+))?\s*$`)
	mrouteStatsRE = regexp.MustCompile(`^  (\d+) packets, (\d+) bytes(?:, Age \S+)?$`)
)

// mrouteText reads ip's text dump into keys and, with -s, the counters.
func mrouteText(out string) (keys, stats []string, err error) {
	for _, l := range rtcfgLinesW2(out) {
		if m := mrouteStatsRE.FindStringSubmatch(l); m != nil {
			stats = append(stats, m[1]+"/"+m[2])
			continue
		}
		m := mrouteLineRE.FindStringSubmatch(l)
		if m == nil {
			return nil, nil, fmt.Errorf("unexpected line %q", l)
		}
		k := fmt.Sprintf("(%s,%s) oifs=%d", m[1], m[2], len(strings.Fields(m[4])))
		if m[6] != "" {
			k += " table=" + m[6]
		}
		keys = append(keys, k)
	}
	return keys, stats, nil
}

func TestMrouteText(t *testing.T) {
	cases := []struct {
		description string
		out         string
		expected    string
	}{
		{"positive: one entry with two oifs", "(10.0.0.1,239.1.1.1)             Iif: d0         Oifs: d1 d2  State: resolved\n",
			"[(10.0.0.1,239.1.1.1) oifs=2] []"},
		{"positive: -s counters", "(10.0.0.1,239.1.1.1)  Iif: d0  Oifs: d1  State: resolved\n  0 packets, 0 bytes, Age 0.18\n",
			"[(10.0.0.1,239.1.1.1) oifs=1] [0/0]"},
		{"corner: a table printed", "(2001:db8::1,ff0e::1)  Iif: d0  Oifs: d1 d2  State: resolved Table: 100\n",
			"[(2001:db8::1,ff0e::1) oifs=2 table=100] []"},
		{"boundary: nothing", "", "[] []"},
		{"negative: a line that is not an entry", "garbage\n", "error"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			k, s, err := mrouteText(tc.out)
			got := fmt.Sprintf("%v %v", k, s)
			if err != nil {
				got = "error"
			}
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// rtcfgLinesW2 is the output's non-empty lines.
func rtcfgLinesW2(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// mrtCounts is how much the W2 oracle checked.
type mrtCounts struct{ replies, entries int }

func TestWsMrouteCorpus(t *testing.T) {
	counts := map[string]*mrtCounts{"mroute": {}, "mrule": {}}
	for _, dir := range wsRows(t) {
		row := wsLoadRow(t, dir)
		fam, _, _ := strings.Cut(row.ID, "/")
		if counts[fam] == nil || strings.Contains(filepath.ToSlash(dir), "/ws-ip730/") {
			continue
		}
		t.Run(row.Env.Kernel+"/"+row.ID, func(t *testing.T) {
			if row.Result.Status != "OK" {
				return // TestWsCorpusRows fails it
			}
			var raw struct {
				Readback []struct{ Name, Cmd string } `json:"readback"`
			}
			data, err := os.ReadFile(filepath.Join(dir, "cmd.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &raw); err != nil {
				t.Fatal(err)
			}
			type capture struct{ pcap, out, cmd string }
			caps := []capture{{"ip.pcap", "ip.out", row.Cmd}}
			for _, rb := range raw.Readback {
				caps = append(caps, capture{"netlink_route_" + rb.Name + ".pcap", rb.Name + ".out", rb.Cmd})
			}
			for i, c := range caps {
				list := i > 0 || (row.Result.RC != nil && *row.Result.RC == 0 && mrtListCmd(c.cmd))
				out, err := os.ReadFile(filepath.Join(dir, c.out))
				if err != nil {
					t.Fatal(err)
				}
				n, replies, err := mrtCheck(t, fam, filepath.Join(dir, c.pcap), c.cmd, string(out), list)
				if err != nil {
					t.Errorf("%s (%s): %v", c.pcap, c.cmd, err)
				}
				counts[fam].replies += replies
				counts[fam].entries += n
			}
		})
	}
	for fam, c := range counts {
		t.Logf("%s: decoded %d replies, held %d printed entries to them", fam, c.replies, c.entries)
		if c.replies == 0 || c.entries == 0 {
			t.Errorf("%s: checked nothing: are its rows under testdata/*/ws?", fam)
		}
	}
}

// mrtListCmd is whether a command lists (show, list, lst, or no verb).
func mrtListCmd(cmd string) bool {
	_, v, _ := rtcfgVerbW2(cmd)
	return v == "" || v == "show" || v == "list" || v == "lst"
}

// rtcfgVerbW2 is the object and verb of an ip command line, and whether it
// asked for JSON.
func rtcfgVerbW2(cmd string) (object, verb string, jsonOut bool) {
	f := strings.Fields(cmd)
	if len(f) > 0 {
		f = f[1:]
	}
	for len(f) > 0 && strings.HasPrefix(f[0], "-") {
		jsonOut = jsonOut || f[0] == "-j"
		if f[0] == "-f" && len(f) > 1 {
			f = f[1:]
		}
		f = f[1:]
	}
	if len(f) > 0 {
		object, f = f[0], f[1:]
	}
	if len(f) > 0 {
		verb = f[0]
	}
	return object, verb, jsonOut
}

// mrtCheck decodes a capture's replies and, for a list, holds ip's output
// to them: the entries printed, in order, are a subsequence of the decoded
// ones (ip filters iif, from, to and the table on its side).
func mrtCheck(t *testing.T, fam, pcap, cmd, out string, list bool) (entries, replies int, err error) {
	t.Helper()
	typ := uint16(unix.RTM_NEWROUTE)
	if fam == "mrule" {
		typ = unix.RTM_NEWRULE
	}
	var want, wantStats []string
	withTable := strings.Contains(out, "Table: ")
	for _, m := range pcapNlMsgs(t, pcap) {
		if m.h.Type != typ || m.h.Flags&unix.NLM_F_REQUEST != 0 {
			continue
		}
		replies++
		if fam == "mrule" {
			r, err := ParseRule(m.body)
			if err != nil {
				return 0, replies, err
			}
			want = append(want, fmt.Sprintf("%d %s", r.Priority, mrtTableName(r.Table)))
			continue
		}
		r, err := ParseNewRoute(m.body)
		if err != nil {
			return 0, replies, err
		}
		if r.Family != RtnlFamilyIpmrCst && r.Family != RtnlFamilyIp6mrCst {
			return 0, replies, fmt.Errorf("family %d", r.Family)
		}
		want = append(want, mrouteKey(&r, withTable))
		if r.MfcStats != nil {
			wantStats = append(wantStats, fmt.Sprintf("%d/%d", r.MfcStats.Packets, r.MfcStats.Bytes))
		}
	}
	if !list {
		return 0, replies, nil
	}
	_, _, j := rtcfgVerbW2(cmd)
	var got, gotStats []string
	switch {
	case fam == "mrule" && j:
		var arr []struct {
			Priority uint32 `json:"priority"`
			Table    string `json:"table"`
		}
		if err := json.Unmarshal([]byte(out), &arr); err != nil {
			return 0, replies, err
		}
		for _, e := range arr {
			got = append(got, fmt.Sprintf("%d %s", e.Priority, e.Table))
		}
	case fam == "mrule":
		for _, l := range rtcfgLinesW2(out) {
			pref, rest, ok := strings.Cut(l, ":\t")
			f := strings.Fields(rest)
			i := slices.Index(f, "lookup")
			if !ok || i < 0 || i+1 >= len(f) {
				return 0, replies, fmt.Errorf("unexpected line %q", l)
			}
			got = append(got, pref+" "+f[i+1])
		}
	case j:
		var arr []struct {
			Src       string           `json:"src"`
			Dst       string           `json:"dst"`
			Multipath []map[string]any `json:"multipath"`
			Packets   *uint64          `json:"packets"`
			Bytes     *uint64          `json:"bytes"`
		}
		if err := json.Unmarshal([]byte(out), &arr); err != nil {
			return 0, replies, err
		}
		for _, e := range arr {
			got = append(got, fmt.Sprintf("(%s,%s) oifs=%d", e.Src, e.Dst, len(e.Multipath)))
			if e.Packets != nil && e.Bytes != nil {
				gotStats = append(gotStats, fmt.Sprintf("%d/%d", *e.Packets, *e.Bytes))
			}
		}
	default:
		got, gotStats, err = mrouteText(out)
		if err != nil {
			return 0, replies, err
		}
	}
	if err := rtcfgSubseqW2(got, want); err != nil {
		return 0, replies, err
	}
	if len(gotStats) > 0 {
		if err := rtcfgSubseqW2(gotStats, wantStats); err != nil {
			return 0, replies, fmt.Errorf("counters: %w", err)
		}
	}
	return len(got), replies, nil
}

// rtcfgSubseqW2 is whether printed is a subsequence of want, in order.
func rtcfgSubseqW2(printed, want []string) error {
	k := 0
	for _, p := range printed {
		for k < len(want) && want[k] != p {
			k++
		}
		if k == len(want) {
			return fmt.Errorf("printed %q is not among the decoded %q, in order", p, want)
		}
		k++
	}
	return nil
}
