package xtcpnl

// The W1 rows' O3/O4 (tools/nlcapgen matrix_rtcfg.go): ip addrlabel,
// ntable, netconf, token and netns list-id. Every reply of the family's
// type in a row's ip.pcap and readback captures decodes through its parser
// (ParseNewAddrLabel, ParseNewNeighTbl, ParseNewNetconf, ParseLinkToken,
// ParseNsid). Where the capture is a list and ip printed it, the output is
// held to the decoded replies: each printed entry, in order, equals a
// decoded one, so a parser that misreads a width or drops an attribute
// fails here as well as in its unit tests.

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// rtcfgCapture is one capture of a row and the output ip printed for it.
type rtcfgCapture struct {
	pcap, out string
	cmd       string
	list      bool // the command lists, so its output is the replies
}

// rtcfgFamilies is each W1 family's reply type and its list verbs ("" is
// the bare object, which lists).
var rtcfgFamilies = map[string]struct {
	object string
	reply  uint16
	verbs  []string
}{
	"addrlabel": {"addrlabel", unix.RTM_NEWADDRLABEL, []string{"", "list", "show", "lst"}},
	"ntable":    {"ntable", unix.RTM_NEWNEIGHTBL, []string{"", "show"}},
	"netconf":   {"netconf", unix.RTM_NEWNETCONF, []string{"", "show"}},
	"token":     {"token", unix.RTM_NEWLINK, []string{"", "list", "lst", "show", "get"}},
	"nsid":      {"netns", unix.RTM_NEWNSID, []string{"list-id"}},
}

// rtcfgVerb is the object and verb of an ip command line, and whether it
// asked for JSON.
func rtcfgVerb(cmd string) (object, verb string, jsonOut bool) {
	f := strings.Fields(cmd)
	if len(f) > 0 {
		f = f[1:]
	}
	for len(f) > 0 && strings.HasPrefix(f[0], "-") {
		jsonOut = jsonOut || f[0] == "-j"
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

func TestRtcfgVerb(t *testing.T) {
	cases := []struct {
		description string
		cmd         string
		expected    string
	}{
		{"positive: object and verb", "ip addrlabel list", "addrlabel list false"},
		{"positive: -j before the object", "ip -j -4 netconf show dev lo", "netconf show true"},
		{"boundary: the bare object", "ip token", "token  false"},
		{"corner: -s is not JSON", "ip -s ntable show", "ntable show false"},
		{"negative: nothing after ip", "ip", "  false"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			o, v, j := rtcfgVerb(tc.cmd)
			if got := fmt.Sprintf("%s %s %t", o, v, j); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// rtcfgCaptures is a row's captures: ip.pcap, then each readback.
func rtcfgCaptures(t *testing.T, dir string, row wsRow, verbs []string) []rtcfgCapture {
	t.Helper()
	var raw struct {
		Readback []struct{ Name, Cmd, Proto string } `json:"readback"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "cmd.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	isList := func(cmd string) bool {
		_, v, _ := rtcfgVerb(cmd)
		for _, w := range verbs {
			if v == w {
				return true
			}
		}
		return false
	}
	out := make([]rtcfgCapture, 0, 1+len(raw.Readback))
	out = append(out, rtcfgCapture{filepath.Join(dir, "ip.pcap"), filepath.Join(dir, "ip.out"), row.Cmd,
		isList(row.Cmd) && row.Result.RC != nil && *row.Result.RC == 0})
	for _, rb := range raw.Readback {
		proto := rb.Proto
		if proto == "" {
			proto = "route"
		}
		out = append(out, rtcfgCapture{filepath.Join(dir, "netlink_"+proto+"_"+rb.Name+".pcap"),
			filepath.Join(dir, rb.Name+".out"), rb.Cmd, isList(rb.Cmd)})
	}
	return out
}

// rtcfgReplies is every reply of type typ in a capture, and those ip may
// print: ip netns list-id also asks for the nsid of each name under
// /run/netns (an RTM_GETNSID carrying NETNSA_FD), and prints none of those
// answers, so for RTM_NEWNSID the printable replies are the ones answering
// a request with no NETNSA_FD or NETNSA_PID, or are part of a dump
// (NLM_F_MULTI): the lookups go out on a second socket whose sequence
// numbers can equal the dump's.
func rtcfgReplies(t *testing.T, pcap string, typ uint16) (all, printable [][]byte) {
	t.Helper()
	msgs := pcapNlMsgs(t, pcap)
	lookups := map[uint32]bool{}
	for _, m := range msgs {
		if m.h.Type != unix.RTM_GETNSID || m.h.Flags&unix.NLM_F_REQUEST == 0 {
			continue
		}
		if n, err := ParseNsid(m.body); err == nil && (n.HasFD || n.HasPID) {
			lookups[m.h.Seq] = true
		}
	}
	for _, m := range msgs {
		if m.h.Type != typ || m.h.Flags&unix.NLM_F_REQUEST != 0 {
			continue
		}
		all = append(all, m.body)
		if typ != unix.RTM_NEWNSID || m.h.Flags&unix.NLM_F_MULTI != 0 || !lookups[m.h.Seq] {
			printable = append(printable, m.body)
		}
	}
	return all, printable
}

// rtcfgLines is the output's non-empty lines.
func rtcfgLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// glibcNtop6 formats an IPv6 address as glibc's inet_ntop does: like Go,
// except that an address whose first six words are zero and whose seventh
// is not (a deprecated IPv4-compatible address) ends in a dotted quad.
func glibcNtop6(a []byte) string {
	ip := net.IP(a)
	if len(a) == net.IPv6len && binary.BigEndian.Uint64(a[:8]) == 0 && binary.BigEndian.Uint32(a[8:12]) == 0 &&
		binary.BigEndian.Uint16(a[12:14]) != 0 {
		return "::" + net.IP(a[12:16]).String()
	}
	if len(a) == net.IPv6len && ip.To4() != nil {
		// ::ffff:a.b.c.d, which Go prints as a.b.c.d.
		return "::ffff:" + ip.To4().String()
	}
	return ip.String()
}

func TestGlibcNtop6(t *testing.T) {
	cases := []struct {
		description string
		addr        string
		expected    string
	}{
		{"positive: an ordinary address", "2001:db8::1", "2001:db8::1"},
		{"corner: an IPv4-compatible address ends in a dotted quad", "::1:2", "::0.1.0.2"},
		{"boundary: ::1 is not IPv4-compatible (the seventh word is zero)", "::1", "::1"},
		{"boundary: all zeros", "::", "::"},
		{"corner: a v4-mapped address keeps its ::ffff: prefix", "::ffff:0.0.0.0", "::ffff:0.0.0.0"},
		{"negative: low bits set past the seventh word", "::ffff:ffff:ffff:ffff", "::ffff:ffff:ffff:ffff"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if got := glibcNtop6(net.ParseIP(tc.addr).To16()); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// rtcfgCounts is how much the W1 oracle checked.
type rtcfgCounts struct{ replies, entries int }

func TestWsRtcfgCorpus(t *testing.T) {
	counts := map[string]*rtcfgCounts{}
	for fam := range rtcfgFamilies {
		counts[fam] = &rtcfgCounts{}
	}
	for _, dir := range wsRows(t) {
		row := wsLoadRow(t, dir)
		fam, _, _ := strings.Cut(row.ID, "/")
		spec, ok := rtcfgFamilies[fam]
		if !ok || strings.Contains(filepath.ToSlash(dir), "/ws-ip730/") {
			continue
		}
		t.Run(row.Env.Kernel+"/"+row.ID, func(t *testing.T) {
			if row.Result.Status != "OK" {
				return // TestWsCorpusRows fails it
			}
			for _, c := range rtcfgCaptures(t, dir, row, spec.verbs) {
				bodies, dump := rtcfgReplies(t, c.pcap, spec.reply)
				counts[fam].replies += len(bodies)
				if fam == "nsid" {
					// Every reply decodes; only the dump is printed.
					if _, err := rtcfgNsid(bodies, rtcfgCapture{}, ""); err != nil {
						t.Errorf("%s: %v", filepath.Base(c.pcap), err)
					}
					bodies = dump
				}
				out, err := os.ReadFile(c.out)
				if err != nil {
					t.Fatal(err)
				}
				n, err := rtcfgCheck(fam, bodies, c, string(out))
				if err != nil {
					t.Errorf("%s (%s): %v", filepath.Base(c.pcap), c.cmd, err)
				}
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

// rtcfgCheck decodes a capture's replies and, for a list, holds ip's output
// to them. It returns the number of printed entries it compared.
func rtcfgCheck(fam string, bodies [][]byte, c rtcfgCapture, out string) (int, error) {
	switch fam {
	case "addrlabel":
		return rtcfgAddrlabel(bodies, c, out)
	case "ntable":
		return rtcfgNtable(bodies, c, out)
	case "netconf":
		return rtcfgNetconf(bodies, c, out)
	case "token":
		return rtcfgToken(bodies, c, out)
	case "nsid":
		return rtcfgNsid(bodies, c, out)
	}
	return 0, fmt.Errorf("no oracle for %s", fam)
}

var addrlabelLineRE = regexp.MustCompile(`^prefix (\S+)/(\d+) (?:dev \S+ )?label (\d+) $`)

func rtcfgAddrlabel(bodies [][]byte, c rtcfgCapture, out string) (int, error) {
	want := make([]string, 0, len(bodies))
	for _, b := range bodies {
		a, err := ParseNewAddrLabel(b)
		if err != nil {
			return 0, err
		}
		if !a.HasLabel || len(a.Address) != net.IPv6len {
			return 0, fmt.Errorf("an entry with no label or a %d-byte address", len(a.Address))
		}
		want = append(want, fmt.Sprintf("%s/%d %d", glibcNtop6(a.Address), a.Prefixlen, a.Label))
	}
	if !c.list {
		return 0, nil
	}
	var got []string
	if _, _, j := rtcfgVerb(c.cmd); j {
		var arr []struct {
			Address   string `json:"address"`
			Prefixlen int    `json:"prefixlen"`
			Label     uint32 `json:"label"`
		}
		if err := json.Unmarshal([]byte(out), &arr); err != nil {
			return 0, err
		}
		for _, e := range arr {
			got = append(got, fmt.Sprintf("%s/%d %d", e.Address, e.Prefixlen, e.Label))
		}
	} else {
		for _, l := range rtcfgLines(out) {
			m := addrlabelLineRE.FindStringSubmatch(l)
			if m == nil {
				return 0, fmt.Errorf("unexpected line %q", l)
			}
			got = append(got, m[1]+"/"+m[2]+" "+m[3])
		}
	}
	return len(got), rtcfgSame(got, want)
}

// rtcfgSame is got == want, entry by entry.
func rtcfgSame(got, want []string) error {
	if len(got) != len(want) {
		return fmt.Errorf("printed %d entries, decoded %d:\n  printed %q\n  decoded %q", len(got), len(want), got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			return fmt.Errorf("entry %d printed %q, decoded %q", i, got[i], want[i])
		}
	}
	return nil
}

// ntableJSONKeys are the per-table and per-device values ip prints in
// JSON, each with the decoded value it must equal.
func ntableJSONKeys(n *NeighTblInfo) map[string]uint64 {
	p := &n.Parms
	out := map[string]uint64{}
	put := func(k string, has bool, v uint64) {
		if has {
			out[k] = v
		}
	}
	put("thresh1", n.HasThresh1, uint64(n.Thresh1))
	put("thresh2", n.HasThresh2, uint64(n.Thresh2))
	put("thresh3", n.HasThresh3, uint64(n.Thresh3))
	put("gc_interval", n.HasGcInterval, n.GcInterval)
	put("refcnt", p.HasRefcnt, uint64(p.Refcnt))
	put("reachable", p.HasReachableTime, p.ReachableTime)
	put("base_reachable", p.HasBaseReachableTime, p.BaseReachableTime)
	put("retrans", p.HasRetransTime, p.RetransTime)
	put("gc_stale", p.HasGcStaletime, p.GcStaletime)
	put("delay_probe", p.HasDelayProbeTime, p.DelayProbeTime)
	put("queue", p.HasQueueLen, uint64(p.QueueLen))
	put("app_probes", p.HasAppProbes, uint64(p.AppProbes))
	put("ucast_probes", p.HasUcastProbes, uint64(p.UcastProbes))
	put("mcast_probes", p.HasMcastProbes, uint64(p.McastProbes))
	put("mcast_reprobes", p.HasMcastReprobes, uint64(p.McastReprobes))
	put("anycast_delay", p.HasAnycastDelay, p.AnycastDelay)
	put("proxy_delay", p.HasProxyDelay, p.ProxyDelay)
	put("proxy_queue", p.HasProxyQlen, uint64(p.ProxyQlen))
	put("locktime", p.HasLocktime, p.Locktime)
	return out
}

func rtcfgNtable(bodies [][]byte, c rtcfgCapture, out string) (int, error) {
	decoded := make([]NeighTblInfo, 0, len(bodies))
	for _, b := range bodies {
		n, err := ParseNewNeighTbl(b)
		if err != nil {
			return 0, err
		}
		if !n.HasName {
			return 0, fmt.Errorf("a table with no name")
		}
		decoded = append(decoded, n)
	}
	if _, _, j := rtcfgVerb(c.cmd); !c.list || !j {
		return 0, nil // the text form is held by goip's replay
	}
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil {
		return 0, err
	}
	for i, obj := range arr {
		_, hasDev := obj["dev"]
		found := false
		for k := range decoded {
			d := &decoded[k]
			if d.Name != obj["name"] || d.Parms.HasIfindex != hasDev {
				continue
			}
			if ntableMatches(obj, ntableJSONKeys(d)) {
				found = true
				break
			}
		}
		if !found {
			return 0, fmt.Errorf("JSON object %d (%v) matches no decoded table", i, obj)
		}
	}
	return len(arr), nil
}

// ntableMatches is whether every value obj prints that the decoded table
// has equals it.
func ntableMatches(obj map[string]any, want map[string]uint64) bool {
	for k, v := range want {
		g, ok := obj[k].(float64)
		if !ok {
			return false
		}
		if uint64(g) != v {
			return false
		}
	}
	return true
}

var netconfFamilies = map[uint8]string{unix.AF_INET: "inet", unix.AF_INET6: "inet6", unix.AF_MPLS: "mpls"}

func rtcfgNetconf(bodies [][]byte, c rtcfgCapture, out string) (int, error) {
	decoded := make([]NetconfInfo, 0, len(bodies))
	for _, b := range bodies {
		n, err := ParseNewNetconf(b)
		if err != nil {
			return 0, err
		}
		if _, ok := netconfFamilies[n.Family]; !ok {
			return 0, fmt.Errorf("family %d", n.Family)
		}
		decoded = append(decoded, n)
	}
	if !c.list {
		return 0, nil
	}
	// With a dev, ip dumps every device and prints the one asked for, so
	// the printed entries are a subsequence of the dump, in order.
	_, _, j := rtcfgVerb(c.cmd)
	filtered := rtcfgFiltered(c.cmd)
	var printed []string
	if strings.HasPrefix(out, "[") {
		var arr []map[string]any
		if err := json.Unmarshal([]byte(out), &arr); err != nil {
			return 0, err
		}
		for _, obj := range arr {
			printed = append(printed, netconfJSONKey(obj))
		}
	} else {
		if j && !filtered {
			return 0, fmt.Errorf("-j without a dev printed text")
		}
		for _, l := range rtcfgLines(out) {
			printed = append(printed, netconfTextKey(l))
		}
	}
	want := make([]string, 0, len(decoded))
	for i := range decoded {
		want = append(want, netconfDecodedKey(&decoded[i]))
	}
	if !filtered {
		return len(printed), rtcfgSame(printed, want)
	}
	return len(printed), rtcfgSubseq(printed, want)
}

// rtcfgFiltered is whether ip prints only part of what it dumped: a dev
// (netconf, token get) or -0 (netconf: the kernel answers an AF_PACKET
// dump with every family, and ip prints none of them).
func rtcfgFiltered(cmd string) bool {
	c := " " + cmd + " "
	return strings.Contains(c, " dev ") || strings.Contains(c, " -0 ")
}

// rtcfgSubseq is whether printed is a subsequence of want, in order.
func rtcfgSubseq(printed, want []string) error {
	k := 0
	for _, p := range printed {
		for k < len(want) && want[k] != p {
			k++
		}
		if k == len(want) {
			return fmt.Errorf("printed %q is not in the dump %q, in order", p, want)
		}
		k++
	}
	return nil
}

// The netconf keys: the family and every flag, as ip prints them.
var netconfRp = []string{"off", "strict", "loose"}

func netconfDecodedKey(d *NetconfInfo) string {
	k := netconfFamilies[d.Family]
	onoff := func(name string, has bool, v int32) {
		if has {
			k += " " + name + "=" + strconv.FormatBool(v != 0)
		}
	}
	onoff("forwarding", d.HasForwarding, d.Forwarding)
	if d.HasRpFilter && d.RpFilter >= 0 && int(d.RpFilter) < len(netconfRp) {
		k += " rp_filter=" + netconfRp[d.RpFilter]
	}
	onoff("mc_forwarding", d.HasMcForwarding, d.McForwarding)
	onoff("proxy_neigh", d.HasProxyNeigh, d.ProxyNeigh)
	onoff("ignore_routes_with_linkdown", d.HasIgnoreRoutesWithLinkdown, d.IgnoreRoutesWithLinkdown)
	onoff("input", d.HasInput, d.Input)
	return k
}

var netconfFlagNames = []string{"forwarding", "rp_filter", "mc_forwarding", "proxy_neigh", "ignore_routes_with_linkdown", "input"}

func netconfJSONKey(obj map[string]any) string {
	k := fmt.Sprint(obj["family"])
	for _, n := range netconfFlagNames {
		if v, ok := obj[n]; ok {
			k += " " + n + "=" + fmt.Sprint(v)
		}
	}
	return k
}

// netconfTextKey reads a text line: "FAMILY IFNAME name value ...", where
// a value is on/off, or rp_filter's off/strict/loose.
func netconfTextKey(l string) string {
	f := strings.Fields(l)
	if len(f) < 2 {
		return l
	}
	k := f[0]
	for i := 2; i+1 < len(f); i += 2 {
		v := f[i+1]
		if f[i] != "rp_filter" {
			v = strconv.FormatBool(v == "on")
		}
		k += " " + f[i] + "=" + v
	}
	return k
}

var tokenLineRE = regexp.MustCompile(`^token (\S+) dev (\S+)$`)

func rtcfgToken(bodies [][]byte, c rtcfgCapture, out string) (int, error) {
	var want []string
	for _, b := range bodies {
		lt, err := ParseLinkToken(b)
		if err != nil {
			return 0, err
		}
		// print_token's filter: AF_INET6, a real index, neither lo nor NOARP.
		if lt.Family != unix.AF_INET6 || lt.Index == 0 || lt.Flags&(unix.IFF_LOOPBACK|unix.IFF_NOARP) != 0 {
			continue
		}
		if lt.Token == nil {
			return 0, fmt.Errorf("index %d has no IFLA_INET6_TOKEN", lt.Index)
		}
		if len(lt.Token) != net.IPv6len {
			return 0, fmt.Errorf("a %d-byte token", len(lt.Token))
		}
		want = append(want, glibcNtop6(lt.Token))
	}
	if !c.list {
		return 0, nil
	}
	var got []string
	if strings.HasPrefix(out, "[") {
		var arr []struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal([]byte(out), &arr); err != nil {
			return 0, err
		}
		for _, e := range arr {
			got = append(got, e.Token)
		}
	} else {
		for _, l := range rtcfgLines(out) {
			m := tokenLineRE.FindStringSubmatch(l)
			if m == nil {
				return 0, fmt.Errorf("unexpected line %q", l)
			}
			got = append(got, m[1])
		}
	}
	if rtcfgFiltered(c.cmd) {
		return len(got), rtcfgSubseq(got, want)
	}
	return len(got), rtcfgSame(got, want)
}

var nsidLineRE = regexp.MustCompile(`^nsid (\S+) (?:current-nsid (\S+) )?$`)

func nsidWord(has bool, v int32) string {
	if !has {
		return ""
	}
	if v < 0 {
		return "unassigned"
	}
	return strconv.Itoa(int(v))
}

func rtcfgNsid(bodies [][]byte, c rtcfgCapture, out string) (int, error) {
	want := make([]string, 0, len(bodies))
	wantJSON := make([]string, 0, len(bodies))
	for _, b := range bodies {
		n, err := ParseNsid(b)
		if err != nil {
			return 0, err
		}
		if !n.HasNSID {
			return 0, fmt.Errorf("a reply with no NETNSA_NSID")
		}
		want = append(want, nsidWord(n.HasNSID, n.NSID)+" "+nsidWord(n.HasCurrentNSID, n.CurrentNSID))
		// RS6: JSON prints current-nsid only when it is assigned.
		cur := ""
		if n.HasCurrentNSID && n.CurrentNSID >= 0 {
			cur = strconv.Itoa(int(n.CurrentNSID))
		}
		wantJSON = append(wantJSON, nsidWord(n.HasNSID, n.NSID)+" "+cur)
	}
	if !c.list {
		return 0, nil
	}
	var got []string
	if strings.HasPrefix(out, "[") {
		var arr []map[string]any
		if err := json.Unmarshal([]byte(out), &arr); err != nil {
			return 0, err
		}
		for _, e := range arr {
			cur := ""
			if v, ok := e["current-nsid"]; ok {
				cur = fmt.Sprint(v)
			}
			got = append(got, fmt.Sprint(e["nsid"])+" "+cur)
		}
		return len(got), rtcfgSame(got, wantJSON)
	}
	for _, l := range rtcfgLines(out) {
		m := nsidLineRE.FindStringSubmatch(l)
		if m == nil {
			return 0, fmt.Errorf("unexpected line %q", l)
		}
		got = append(got, m[1]+" "+m[2])
	}
	return len(got), rtcfgSame(got, want)
}
