//go:build goip_write

package goipparity

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// The W11 rows (ws-breadth-status.md, W11, "link and addr writes"): one
// matrix row per link or address write the workbench corpus ran with ip rc
// 0, or 2 for a request the kernel refused, and netlink in its ip.pcap,
// whose goipcov-style signature no other row has, whose family's replay
// golden finds goip the same, and whose fixture the driver can build. They
// generalise the GW link rows (commands_gw_test.go), picked by keyword
// form, to every signature, as W10's rd rows did for the reads. Their slugs
// begin wr_, since runGwMatrix owns every gw_ slug of the link families.
//
// W12 (ws-breadth-status.md, W12, "neigh and nexthop writes") adds the
// neighbour and nexthop write families under the same rules, slugs and
// tests, less the neighbour rows that race the kernel's timers
// (wrTimerRace).

// wrFamilies are the W11 and W12 families, each read from whichever
// corpus root holds it.
var wrFamilies = []string{
	"linkset", "linkadd", "linkattr", "linkpd", "linkprop", "kwlink", "addr4", "addr6", "linkaddrx",
	"neigh4", "neigh6", "nh4", "nh6", "nhgrp", "v730nh", "nhstats", "nbnhx",
}

// wrSlugPrefixCst begins every W11 row's slug.
const wrSlugPrefixCst = "wr_"

// wrVerbs are the words after the object that make a W11 or W12 write.
// flush is not one: it is a dump and a delete per entry, not a request of
// the row's. chg is ip neigh's change (ip/ipneigh.c do_ipneigh).
var wrVerbs = map[string]bool{
	"add": true, "set": true, "del": true, "delete": true, "change": true, "chg": true, "replace": true,
	"property": true,
}

// wrObjects are the object spellings a W11 row takes, and the section each
// is respelled to, so a row runs under its section's name (ip's matches()
// takes the same prefixes).
var wrObjects = map[string]string{
	"link": "link", "l": "link", "li": "link", "lin": "link",
	"addr": "addr", "a": "addr", "ad": "addr", "address": "addr",
	"neigh": "neigh", "neighbor": "neigh", "neighbour": "neigh",
	"nexthop": "nexthop", "nex": "nexthop",
}

// wrTimerStates are the nud words, and the flags, whose entry the kernel
// moves on by timer (neigh_timer_handler, net/core/neighbour.c): a probe
// or a delay runs out, an incomplete entry fails. A use or managed entry
// is sent to resolution at once (neigh_event_send).
var wrTimerStates = map[string]bool{
	"delay": true, "probe": true, "incomplete": true, "use": true, "managed": true,
}

// wrTimerRace is whether a neighbour row changes, replaces or deletes an
// entry its own setup made in a timer-driven state: the entry may have
// moved on by the time each side's command runs, and ip_a's and ip_b's rc
// could differ. The request bytes are the same either way, so a row that
// only writes such a state is kept.
func wrTimerRace(r *rdRow) bool {
	name, ok := wrName(r.Cmd)
	if !ok {
		return false
	}
	f := strings.Fields(name)
	i := slices.Index(f, "neigh")
	if i < 0 || i+2 >= len(f) || f[i+1] == "add" {
		return false
	}
	dst := wrNeighDst(f[i+2:])
	steps, _ := rdSetup(r)
	for _, st := range steps {
		w := strings.Fields(st)
		j := slices.Index(w, "neigh")
		if j < 0 || j+2 >= len(w) || wrNeighDst(w[j+2:]) != dst {
			continue
		}
		for k, word := range w[j+2:] {
			if wrTimerStates[word] && (word == "use" || word == "managed" || (k > 0 && w[j+1+k] == "nud")) {
				return true
			}
		}
	}
	return false
}

// wrNeighDst is the destination of an ip neigh write's arguments: the
// first word no keyword takes, after an optional to.
func wrNeighDst(args []string) string {
	takes := map[string]bool{"lladdr": true, "lla": true, "nud": true, "dev": true, "protocol": true, "proto": true}
	for k := 0; k < len(args); k++ {
		switch w := args[k]; {
		case takes[w]:
			k++
		case w == "to":
		case w == "proxy" || w == "router" || w == "use" || w == "managed" || w == "extern_learn" || w == "extern_valid":
		default:
			return w
		}
	}
	return ""
}

// wrSlug is a workbench id's W11 slug: wr_, then the id with its / and - as
// _.
func wrSlug(id string) string {
	return wrSlugPrefixCst + strings.TrimPrefix(gwSlug(id), gwSlugPrefixCst)
}

// wrMine is whether a row is a W11 row.
func wrMine(slug string) bool {
	return strings.HasPrefix(slug, wrSlugPrefixCst)
}

// wrCorpusDir is the workbench row directory a W11 slug names.
func wrCorpusDir(t *testing.T, slug string) string {
	t.Helper()
	for _, fam := range wrFamilies {
		if !strings.HasPrefix(slug, wrSlug(fam)+"_") {
			continue
		}
		dir := filepath.Join(rdRoot(t, fam), fam)
		ents, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			if wrSlug(fam+"/"+e.Name()) == slug {
				return filepath.Join(dir, e.Name())
			}
		}
	}
	t.Fatalf("%s: no workbench row", slug)
	return ""
}

// wrName is a workbench cmd as a W11 row's Name: without its leading ip,
// the object respelled as its section. ok is false for a cmd that is not
// ip's, or not a link or address write.
func wrName(cmd string) (string, bool) {
	rest, found := strings.CutPrefix(cmd, gwIPPrefixCst)
	if !found {
		return "", false
	}
	f := strings.Fields(rest)
	for i, w := range f {
		if strings.HasPrefix(w, "-") {
			continue
		}
		obj, ok := wrObjects[w]
		if !ok || i+1 >= len(f) || !wrVerbs[f[i+1]] {
			return "", false
		}
		f[i] = obj
		return strings.Join(f, " "), true
	}
	return "", false
}

// wrSetup is a row's Setup: rdSetup's, with `link set X addrgenmode none`
// before each `link set X up` of a veth end the setup made, so the end
// starts no DAD or router solicitation that would race the capture
// (goip-parity-veth-dad-race).
func wrSetup(r *rdRow) ([]string, bool) {
	steps, ok := rdSetup(r)
	if !ok {
		return nil, false
	}
	veth := map[string]bool{}
	var out []string
	for _, s := range steps {
		f := strings.Fields(s)
		if len(f) >= 3 && f[0] == "link" && f[1] == "add" && slices.Contains(f, "veth") {
			dev := f[2]
			if (dev == "name" || dev == "dev") && len(f) >= 4 {
				dev = f[3]
			}
			veth[dev] = true
			if peer := wrVethPeer(f); peer != "" {
				veth[peer] = true
			}
		}
		if dev, ok := wrUpDev(f); ok && veth[dev] && !slices.Contains(out, "link set "+dev+" addrgenmode none") {
			out = append(out, "link set "+dev+" addrgenmode none")
		}
		out = append(out, s)
	}
	return out, true
}

// wrVethPeer is the peer a `link add … type veth peer [name|dev] P` step
// names: the word after peer, or after the name or dev that follows it.
func wrVethPeer(f []string) string {
	i := slices.Index(f, "peer")
	if i < 0 || i+1 >= len(f) {
		return ""
	}
	if (f[i+1] == "name" || f[i+1] == "dev") && i+2 < len(f) {
		return f[i+2]
	}
	return f[i+1]
}

// wrUpDev is the device a `link set [dev] X up` step brings up.
func wrUpDev(f []string) (string, bool) {
	if len(f) < 4 || f[0] != "link" || f[1] != "set" || f[len(f)-1] != "up" {
		return "", false
	}
	if f[2] == "dev" {
		return f[3], len(f) == 5
	}
	return f[2], len(f) == 4
}

// wrKeep is whether a row can be a W11 or W12 row: ip rc 0 or 2, netlink
// in its ip.pcap, a cmd the VM runs as it stands (not -batch, nothing the
// shell expanded), replayed the same, no timer race, with a Setup.
func wrKeep(r *rdRow, notSame map[string]bool) bool {
	if !slices.Contains(gwRcs[:], r.Result.RC) || r.floor < 1 || strings.Contains(r.Cmd, "$") || notSame[r.ID] {
		return false
	}
	if slices.Contains(strings.Fields(r.Cmd), "-batch") || wrTimerRace(r) {
		return false
	}
	_, ok := wrSetup(r)
	return ok
}

// wrSelect is the W11 rows: for each signature no row in taken has, the
// kept row of the lowest id, as its Name and id. taken holds the other
// rows' Names and signatures.
func wrSelect(rows []rdRow, notSame, taken map[string]bool) map[string]string {
	best := map[string]*rdRow{}
	for i := range rows {
		r := &rows[i]
		name, ok := wrName(r.Cmd)
		if !ok || taken[name] || !wrKeep(r, notSame) {
			continue
		}
		sig := rdSignature(strings.Fields(name))
		if taken[sig] {
			continue
		}
		if b, dup := best[sig]; !dup || r.ID < b.ID {
			best[sig] = r
		}
	}
	out := make(map[string]string, len(best))
	for _, r := range best {
		name, _ := wrName(r.Cmd)
		out[name] = r.ID
	}
	return out
}

// wrTaken is every non-W11 row's Name and signature.
func wrTaken() map[string]bool {
	taken := map[string]bool{}
	cmds := Commands()
	for i := range cmds {
		c := &cmds[i]
		if wrMine(c.Slug) {
			continue
		}
		taken[c.Name] = true
		taken[rdSignature(c.Argv("dev0"))] = true
	}
	return taken
}

// TestWrDump writes the W11 and W12 picks as commands.go rows and their
// Setup variables to $WR_DUMP's files (W11_DUMP, its first name, still
// works), for regenerating the block after a corpus change: NAME.rows and
// NAME.vars.
//
// WR_DUMP=PATH go test -tags goip_write ./internal/goipparity/ -run TestWrDump
func TestWrDump(t *testing.T) {
	out := os.Getenv("WR_DUMP")
	if out == "" {
		out = os.Getenv("W11_DUMP")
	}
	if out == "" {
		t.Skip("WR_DUMP unset")
	}
	rows := rdLoad(t, wrFamilies)
	byID := map[string]*rdRow{}
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
	}
	pick := wrSelect(rows, rdNotSame(t), wrTaken())
	ids := make([]string, 0, len(pick))
	for _, id := range pick {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var varsOut, rowsOut strings.Builder
	vars := map[string]string{}
	seen := map[string]int{}
	for _, id := range ids {
		r := byID[id]
		name, _ := wrName(r.Cmd)
		s, _ := wrSetup(r)
		fam, _, _ := strings.Cut(id, "/")
		v := ""
		if len(s) > 0 {
			key := strings.Join(s, "\x00")
			if v = vars[key]; v == "" {
				seen[fam]++
				v = "wr" + strings.ToUpper(fam[:1]) + fam[1:] + "Setup"
				if seen[fam] > 1 {
					v += strconv.Itoa(seen[fam])
				}
				vars[key] = v
				fmt.Fprintf(&varsOut, "\t%s = []string{\n", v)
				for _, st := range s {
					fmt.Fprintf(&varsOut, "\t\t%q,\n", st)
				}
				fmt.Fprintf(&varsOut, "\t}\n")
			}
		}
		fmt.Fprintf(&rowsOut, "\t{Name: %q, Slug: %q, Floor: %d, Implemented: true, Write: true", name, wrSlug(id), r.floor)
		if v != "" {
			fmt.Fprintf(&rowsOut, ", Setup: %s", v)
		}
		fmt.Fprintf(&rowsOut, "},\n")
	}
	// The files go under $WR_DUMP's directory, opened as a root, so a
	// stem holding ".." cannot write outside it.
	root, err := os.OpenRoot(filepath.Dir(out))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	stem := filepath.Base(out)
	if err := root.WriteFile(stem+".rows", []byte(rowsOut.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile(stem+".vars", []byte(varsOut.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d picks, %d setups", len(pick), len(vars))
}

// TestWrName pins wrName, which decides which workbench cmds are W11
// writes and under which section.
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrName
func TestWrName(t *testing.T) {
	type result struct {
		name string
		ok   bool
	}
	tests := []struct {
		description string
		cmd         string
		expected    result
	}{
		{"positive: a link set", "ip link set dev d0 mtu 1400", result{"link set dev d0 mtu 1400", true}},
		{"positive: address respelled addr, options kept", "ip -6 address add 2001:db8::1/64 dev d0",
			result{"-6 addr add 2001:db8::1/64 dev d0", true}},
		{"positive: a link property add", "ip link property add dev d0 altname a1",
			result{"link property add dev d0 altname a1", true}},
		{"negative: a read", "ip link show dev d0", result{"", false}},
		{"negative: a flush", "ip -4 addr flush dev d0", result{"", false}},
		{"negative: another object", "ip route add 192.0.2.0/24 dev d0", result{"", false}},
		{"negative: not ip", "bridge link set dev d0 cost 5", result{"", false}},
		{"boundary: the object alone", "ip link", result{"", false}},
		{"corner: the shortest spellings", "ip a del 192.0.2.1/24 dev d0", result{"addr del 192.0.2.1/24 dev d0", true}},
		{"corner: options only", "ip -4 -s", result{"", false}},
		{"positive: a neigh add (W12)", "ip -4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 dev d0",
			result{"-4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 dev d0", true}},
		{"positive: neighbour respelled neigh", "ip neighbour del 192.0.2.1 dev d0", result{"neigh del 192.0.2.1 dev d0", true}},
		{"positive: a nexthop replace (W12)", "ip nexthop replace id 10 dev d0", result{"nexthop replace id 10 dev d0", true}},
		{"corner: chg is neigh's change", "ip neigh chg 192.0.2.1 nud stale dev d0", result{"neigh chg 192.0.2.1 nud stale dev d0", true}},
		{"negative: a neigh flush", "ip neigh flush dev d0", result{"", false}},
		{"negative: a nexthop get", "ip nexthop get id 1", result{"", false}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			name, ok := wrName(tt.cmd)
			if name != tt.expected.name || ok != tt.expected.ok {
				t.Errorf("wrName(%q) = %q, %v; expected %q, %v", tt.cmd, name, ok, tt.expected.name, tt.expected.ok)
			}
		})
	}
}

// TestWrSetup pins wrSetup over the W11 families' pre forms (U3).
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrSetup
func TestWrSetup(t *testing.T) {
	type result struct {
		setup []string
		ok    bool
	}
	tests := []struct {
		description string
		modules     []string
		pre         []string
		expected    result
	}{
		{"positive: the dummy fixture", nil, []string{"ip link add d0 type dummy && ip link set d0 up"},
			result{[]string{"link add d0 type dummy", "link set d0 up"}, true}},
		{"positive: an altname pre is a step", nil, []string{"ip link property add dev d0 altname a1"},
			result{[]string{"link property add dev d0 altname a1"}, true}},
		{"positive: a veth end brought up gains addrgenmode none first", nil,
			[]string{"ip link add n0 type veth peer name p0 && ip link set n0 up && ip link set dev p0 up"},
			result{[]string{"link add n0 type veth peer name p0", "link set n0 addrgenmode none", "link set n0 up",
				"link set p0 addrgenmode none", "link set dev p0 up"}, true}},
		{"positive: a veth named by name", nil, []string{"ip link add name n0 mtu 1500 type veth peer name p0 && ip link set n0 up"},
			result{[]string{"link add name n0 mtu 1500 type veth peer name p0", "link set n0 addrgenmode none", "link set n0 up"}, true}},
		{"positive: a veth named by name, its peer brought up", nil,
			[]string{"ip link add name n0 type veth peer name p0 && ip link set p0 up"},
			result{[]string{"link add name n0 type veth peer name p0", "link set p0 addrgenmode none", "link set p0 up"}, true}},
		{"positive: a bare peer name", nil, []string{"ip link add n0 type veth peer p0 && ip link set dev p0 up"},
			result{[]string{"link add n0 type veth peer p0", "link set p0 addrgenmode none", "link set dev p0 up"}, true}},
		{"positive: a module first", []string{"8021q"}, []string{"ip link add d0 type dummy"},
			result{[]string{"modules 8021q", "link add d0 type dummy"}, true}},
		{"negative: a shell step", nil, []string{"sleep 1"}, result{nil, false}},
		{"boundary: no pre", nil, nil, result{nil, true}},
		{"corner: a dummy brought up gains nothing", nil, []string{"ip link add d1 type dummy && ip link set d1 up"},
			result{[]string{"link add d1 type dummy", "link set d1 up"}, true}},
		{"corner: a veth up twice gains addrgenmode once", nil,
			[]string{"ip link add n0 type veth peer name p0 && ip link set n0 up && ip link set n0 up"},
			result{[]string{"link add n0 type veth peer name p0", "link set n0 addrgenmode none", "link set n0 up", "link set n0 up"}, true}},
		{"positive: the neigh veth fixture already has addrgenmode, so nothing is added (W12)", nil,
			[]string{"ip link add d0 type veth peer name d1 && ip link set d0 addrgenmode none && ip link set d1 addrgenmode none && ip link set d0 up && ip link set d1 up"},
			result{[]string{"link add d0 type veth peer name d1", "link set d0 addrgenmode none", "link set d1 addrgenmode none",
				"link set d0 up", "link set d1 up"}, true}},
		{"positive: the nexthop dummy fixture and a seed nexthop (W12)", nil,
			[]string{"ip link add d0 type dummy && ip link set d0 up", "ip nexthop add id 21 via 192.0.2.1 dev d0"},
			result{[]string{"link add d0 type dummy", "link set d0 up", "nexthop add id 21 via 192.0.2.1 dev d0"}, true}},
		{"positive: nhstats' modules first (W12)", []string{"ila", "xfrm_interface"}, []string{"ip link add d0 type dummy"},
			result{[]string{"modules ila xfrm_interface", "link add d0 type dummy"}, true}},
		{"corner: a veth set up with more words is no bare up", nil,
			[]string{"ip link add n0 type veth peer name p0 && ip link set n0 mtu 1400 up"},
			result{[]string{"link add n0 type veth peer name p0", "link set n0 mtu 1400 up"}, true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r := rdRow{Modules: tt.modules}
			for _, p := range tt.pre {
				r.Pre = append(r.Pre, mustJSON(p))
			}
			s, ok := wrSetup(&r)
			if ok != tt.expected.ok || !slices.Equal(s, tt.expected.setup) {
				t.Errorf("wrSetup = %q, %v; expected %q, %v", s, ok, tt.expected.setup, tt.expected.ok)
			}
		})
	}
}

// TestWrTimerRace pins the W12 neighbour timer-race rule and wrNeighDst.
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrTimerRace
func TestWrTimerRace(t *testing.T) {
	tests := []struct {
		description string
		cmd         string
		pre         []string
		expected    bool
	}{
		{"positive: del of an entry made in nud delay", "ip -4 neigh del 192.0.2.1 dev d0",
			[]string{"ip -4 neigh add 192.0.2.1 nud delay dev d0"}, true},
		{"positive: change of an entry made with managed", "ip -6 neigh change 2001:db8::1 lladdr null dev d0",
			[]string{"ip -6 neigh add 2001:db8::1 lladdr null managed dev d0"}, true},
		{"positive: replace of an entry made in nud incomplete, to before the address", "ip neigh replace to 192.0.2.1 nud stale dev d0",
			[]string{"ip neigh add to 192.0.2.1 lla 02:00:00:00:00:01 nud incomplete dev d0"}, true},
		{"negative: the add itself writes the timer state", "ip -4 neigh add 192.0.2.1 nud probe dev d0", nil, false},
		{"negative: the setup's entry is permanent", "ip -4 neigh del 192.0.2.1 dev d0",
			[]string{"ip -4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 nud permanent dev d0"}, false},
		{"negative: not a neighbour write", "ip nexthop del id 1", []string{"ip nexthop add id 1 dev d0"}, false},
		{"boundary: the timer state is on another address", "ip -4 neigh del 192.0.2.2 dev d0",
			[]string{"ip -4 neigh add 192.0.2.1 nud delay dev d0"}, false},
		{"corner: an entry with only an lladdr and a protocol", "ip -4 neigh del 192.0.2.1 dev d0",
			[]string{"ip -4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 protocol 4 dev d0"}, false},
		{"corner: use after other flags", "ip -4 neigh del 192.0.2.1 dev d0",
			[]string{"ip -4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 router use dev d0"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r := rdRow{}
			r.Cmd = tt.cmd
			for _, p := range tt.pre {
				r.Pre = append(r.Pre, mustJSON(p))
			}
			if got := wrTimerRace(&r); got != tt.expected {
				t.Errorf("wrTimerRace(%q, %q) = %v; expected %v", tt.cmd, tt.pre, got, tt.expected)
			}
		})
	}
	dsts := []struct {
		description string
		args        string
		expected    string
	}{
		{"positive: the address first", "192.0.2.1 lladdr 02:00:00:00:00:01 dev d0", "192.0.2.1"},
		{"positive: after keywords and flags", "lladdr 02:00:00:00:00:01 nud stale proxy router 192.0.2.1 dev d0", "192.0.2.1"},
		{"corner: after to", "to 2001:db8::1 dev d0", "2001:db8::1"},
		{"boundary: none", "dev d0 nud stale", ""},
	}
	for _, tt := range dsts {
		t.Run("wrNeighDst: "+tt.description, func(t *testing.T) {
			if got := wrNeighDst(strings.Fields(tt.args)); got != tt.expected {
				t.Errorf("wrNeighDst(%q) = %q; expected %q", tt.args, got, tt.expected)
			}
		})
	}
}

// TestWrSelect pins wrSelect over synthetic rows (U1).
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrSelect
func TestWrSelect(t *testing.T) {
	type row struct {
		id, cmd   string
		rc, floor int
		pre       string
		more      []string // pre entries after pre
	}
	mk := func(rows []row) []rdRow {
		out := make([]rdRow, len(rows))
		for i, r := range rows {
			out[i].ID, out[i].Cmd, out[i].Result.RC, out[i].floor = r.id, r.cmd, r.rc, r.floor
			if r.pre != "" {
				out[i].Pre = append(out[i].Pre, mustJSON(r.pre))
			}
			for _, m := range r.more {
				if strings.HasPrefix(m, "[") {
					out[i].Pre = append(out[i].Pre, json.RawMessage(m))
					continue
				}
				out[i].Pre = append(out[i].Pre, mustJSON(m))
			}
		}
		return out
	}
	const d0 = "ip link add d0 type dummy && ip link set d0 up"
	const veth = "ip link add d0 type veth peer name d1 && ip link set d0 addrgenmode none && ip link set d0 up"
	const nhMembers = "ip nexthop add id 21 via 192.0.2.1 dev d0"
	notSame := map[string]bool{"linkattr/xdp-not-last": true}
	taken := map[string]bool{
		"addr add 192.0.2.9/24 dev d0 label d0:hand":                                           true,
		rdSignature(strings.Fields("link set dev d0 gso_max_size 32768")):                      true,
		rdSignature(strings.Fields("nexthop add id 100 group 21/22 type resilient buckets 8")): true,
	}
	tests := []struct {
		description string
		rows        []row
		expected    map[string]string
	}{
		{"positive: an rc 0, replayed-same row on an ip pre", []row{{"linkset/ec-010", "ip link set dev d0 mtu 1400", 0, 4, d0, nil}},
			map[string]string{"link set dev d0 mtu 1400": "linkset/ec-010"}},
		{"positive: a kernel refusal (rc 2)", []row{{"linkattr/ng-004", "ip link set dev d0 mtu 70000", 2, 4, d0, nil}},
			map[string]string{"link set dev d0 mtu 70000": "linkattr/ng-004"}},
		{"negative: ip refused before sending (rc 255)", []row{{"linkadd/ng-001", "ip link add d1 numtxqueues 0 type dummy", 255, 0, d0, nil}},
			map[string]string{}},
		{"negative: ack then fail (rc 1)", []row{{"addr4/ng-002", "ip -4 addr add 192.0.2.1/24 dev d0 nosuch", 1, 2, d0, nil}},
			map[string]string{}},
		{"negative: listed in a replay golden", []row{{"linkattr/xdp-not-last", "ip link set dev d0 xdp off mtu 1400", 0, 4, d0, nil}},
			map[string]string{}},
		{"negative: a shell-expanded cmd", []row{{"linkattr/ns-001", "ip link set dev d0 netns $$", 0, 4, d0, nil}},
			map[string]string{}},
		{"negative: a non-ip pre step", []row{{"linkset/ec-020", "ip link set dev d0 mtu 1300", 0, 4, "echo hi", nil}},
			map[string]string{}},
		{"negative: a signature another row has", []row{{"linkset/ec-030", "ip link set dev d0 gso_max_size 1024", 0, 4, d0, nil}},
			map[string]string{}},
		{"negative: a Name another row has", []row{{"addr4/ec-099", "ip addr add 192.0.2.9/24 dev d0 label d0:hand", 0, 4, d0, nil}},
			map[string]string{}},
		{"negative: -batch", []row{{"linkset/ec-040", "ip -batch b.txt", 0, 6, d0, nil}}, map[string]string{}},
		{"negative: no netlink in the pcap", []row{{"linkset/ec-050", "ip link set dev d0 mtu 1200", 0, 0, d0, nil}},
			map[string]string{}},
		{"boundary: an empty pre", []row{{"linkadd/ec-001", "ip link add d1 type dummy", 0, 2, "", nil}},
			map[string]string{"link add d1 type dummy": "linkadd/ec-001"}},
		{"boundary: no rows", nil, map[string]string{}},
		{"corner: one signature twice, the lowest id wins", []row{
			{"addr4/pw-002", "ip addr add 192.0.2.2/24 dev d0", 0, 4, d0, nil}, {"addr4/ec-001", "ip addr add 192.0.2.1/24 dev d0", 0, 4, d0, nil},
		}, map[string]string{"addr add 192.0.2.1/24 dev d0": "addr4/ec-001"}},
		{"corner: address and addr are one signature", []row{
			{"addr6/ec-001", "ip -6 address add 2001:db8::1/64 dev d0", 0, 4, d0, nil}, {"linkaddrx/aw1", "ip -6 addr add 2001:db8::2/64 dev d0", 0, 4, d0, nil},
		}, map[string]string{"-6 addr add 2001:db8::1/64 dev d0": "addr6/ec-001"}},
		{"corner: options before the object are a set in any order; --stats is not -s (no abbreviation)", []row{
			{"addr4/ec-002", "ip -s -4 addr add 192.0.2.2/24 dev d0", 0, 4, d0, nil},
			{"addr4/ec-001", "ip -4 -s addr add 192.0.2.1/24 dev d0", 0, 4, d0, nil},
			{"addr4/ec-003", "ip --stats -4 addr add 192.0.2.3/24 dev d0", 0, 4, d0, nil},
		}, map[string]string{"-4 -s addr add 192.0.2.1/24 dev d0": "addr4/ec-001", "--stats -4 addr add 192.0.2.3/24 dev d0": "addr4/ec-003"}},
		{"negative: other options are another signature", []row{
			{"addr4/ec-001", "ip -4 addr add 192.0.2.1/24 dev d0", 0, 4, d0, nil},
			{"addr6/ec-001", "ip -6 addr add 2001:db8::1/64 dev d0", 0, 4, d0, nil},
		}, map[string]string{"-4 addr add 192.0.2.1/24 dev d0": "addr4/ec-001", "-6 addr add 2001:db8::1/64 dev d0": "addr6/ec-001"}},
		{"positive: an rc 0 neigh add on the veth fixture (W12)", []row{{"neigh4/ec-001", "ip -4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 dev d0", 0, 5, veth, nil}},
			map[string]string{"-4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 dev d0": "neigh4/ec-001"}},
		{"positive: a kernel refusal of a duplicate nexthop id (rc 2)", []row{{"nhgrp/dup-1", "ip nexthop add id 100 group 21", 2, 2, d0,
			[]string{nhMembers, "ip nexthop add id 100 group 21"}}},
			map[string]string{"nexthop add id 100 group 21": "nhgrp/dup-1"}},
		{"negative: a neigh ip refused after the lookup (rc 1)", []row{{"neigh4/ng-001", "ip -4 neigh add 192.0.2.1 lladdr zz dev d0", 1, 2, veth, nil}},
			map[string]string{}},
		{"negative: a delete of an entry the setup left in nud delay", []row{{"neigh4/rn1-010", "ip -4 neigh del 192.0.2.1 dev d0", 0, 5, veth,
			[]string{"ip -4 neigh add 192.0.2.1 nud delay dev d0"}}}, map[string]string{}},
		{"negative: a change of an entry the setup gave use", []row{{"neigh4/rn1-035", "ip -4 neigh change to 192.0.2.1 nud stale dev d0", 0, 5, veth,
			[]string{"ip -4 neigh add to 192.0.2.1 lladdr 02:00:00:00:00:01 use dev d0"}}}, map[string]string{}},
		{"positive: an add that writes a timer state is kept", []row{{"neigh4/pw-024", "ip -4 neigh add 192.0.2.1 nud probe dev d0", 0, 5, veth, nil}},
			map[string]string{"-4 neigh add 192.0.2.1 nud probe dev d0": "neigh4/pw-024"}},
		{"boundary: a timer state on another address races nothing", []row{{"neigh4/rn1-011", "ip -4 neigh del 192.0.2.2 dev d0", 0, 5, veth,
			[]string{"ip -4 neigh add 192.0.2.1 nud delay dev d0 && ip -4 neigh add 192.0.2.2 lladdr 02:00:00:00:00:02 dev d0"}}},
			map[string]string{"-4 neigh del 192.0.2.2 dev d0": "neigh4/rn1-011"}},
		{"negative: a list-form pre (fibnh's)", []row{{"fibnh/t-001", "ip nexthop add id 1 dev d0", 0, 2, d0,
			[]string{`["ip nexthop del id 1", [0, 2]]`}}}, map[string]string{}},
		{"negative: a signature a gw_nhgrp row has", []row{{"nhgrp/rn1-001", "ip nexthop add id 100 group 21/22 type resilient buckets 4", 0, 2, d0, nil}},
			map[string]string{}},
		{"corner: chg is a neigh write", []row{{"neigh4/ec-002", "ip neigh chg 192.0.2.1 nud stale dev d0", 0, 5, veth, nil}},
			map[string]string{"neigh chg 192.0.2.1 nud stale dev d0": "neigh4/ec-002"}},
		{"corner: flush is not a write verb", []row{{"neigh4/ec-003", "ip neigh flush dev d0", 0, 5, veth, nil}}, map[string]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got := wrSelect(mk(tt.rows), notSame, taken)
			if len(got) != len(tt.expected) {
				t.Fatalf("wrSelect = %v; expected %v", got, tt.expected)
			}
			for name, id := range tt.expected {
				if got[name] != id {
					t.Errorf("wrSelect[%q] = %q; expected %q (all: %v)", name, got[name], id, got)
				}
			}
		})
	}
}

// TestWrLoad pins the corpus the W11 rows come from (U2): every family
// read, from both corpus roots, each row with its rc and floor.
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrLoad
func TestWrLoad(t *testing.T) {
	rows := rdLoad(t, wrFamilies)
	byID := map[string]*rdRow{}
	perFam := map[string]int{}
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
		fam, _, _ := strings.Cut(rows[i].ID, "/")
		perFam[fam]++
	}
	tests := []struct {
		description string
		id          string
		expected    struct{ rc, floor int }
	}{
		{"positive: a 7.3.0 row, the lookup and the write", "linkset/ec-001", struct{ rc, floor int }{0, 4}},
		{"positive: a 7.3.1 row", "linkaddrx/lw1-mtu-dup", struct{ rc, floor int }{0, 4}},
		{"negative: a row ip refused before sending sends nothing", "linkaddrx/lw2-group-2g", struct{ rc, floor int }{255, 0}},
		{"corner: a kernel refusal", "linkaddrx/lw8-prop-partial", struct{ rc, floor int }{2, 4}},
		{"positive: a W12 neigh row, its lookup, write and replies", "neigh4/rn1-010", struct{ rc, floor int }{0, 5}},
		{"positive: a W12 7.3.1 nexthop lead", "nbnhx/nh13-group-onlink", struct{ rc, floor int }{0, 2}},
		{"positive: nhstats, a 7.3.1 family with modules", "nhstats/ec-006", struct{ rc, floor int }{0, 4}},
		{"negative: ip's own refusal after the dev lookup", "nbnhx/nh2-dev-via6", struct{ rc, floor int }{1, 2}},
		{"boundary: a nexthop with no dev sends no lookup", "nh4/rn1-013", struct{ rc, floor int }{2, 2}},
		{"corner: v730nh, the one 7.3.0-keyword row picked", "v730nh/fdb", struct{ rc, floor int }{0, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r, ok := byID[tt.id]
			if !ok {
				t.Fatalf("%s: not loaded", tt.id)
			}
			if r.Result.RC != tt.expected.rc || r.floor != tt.expected.floor {
				t.Errorf("%s: rc %d floor %d; expected %d, %d", tt.id, r.Result.RC, r.floor, tt.expected.rc, tt.expected.floor)
			}
		})
	}
	t.Run("boundary: every family has rows", func(t *testing.T) {
		for _, fam := range wrFamilies {
			if perFam[fam] == 0 {
				t.Errorf("%s: no rows", fam)
			}
		}
	})
}

// TestWritesMatrixRows pins the W11 and W12 rows (ws-breadth-status.md,
// W11 and W12) to the corpus (U4): one row per wrSelect pick, on its corpus
// row's setup at its ip.pcap's record count, gated, and none of the writes
// W11 and W12 leave out.
//
// go test -tags goip_write ./internal/goipparity/ -run TestWritesMatrixRows
func TestWritesMatrixRows(t *testing.T) {
	// picks are the rows per family.
	picks := map[string]int{
		"addr4": 97, "addr6": 90, "linkadd": 101, "linkaddrx": 24, "linkattr": 12, "linkpd": 11, "linkprop": 13,
		"linkset": 109,
		// W12.
		"nbnhx": 23, "neigh4": 98, "neigh6": 100, "nh4": 45, "nh6": 46, "nhgrp": 43, "nhstats": 1, "v730nh": 1,
	}
	const total = 457 + 357
	all := Commands()
	var mine []Command
	index := map[string]int{}
	for i := range all {
		c := &all[i]
		index[c.Slug] = i
		if wrMine(c.Slug) {
			mine = append(mine, *c)
		}
	}
	rows := rdLoad(t, wrFamilies)
	corpus := map[string]*rdRow{}
	for i := range rows {
		corpus[wrSlug(rows[i].ID)] = &rows[i]
	}
	pick := wrSelect(rows, rdNotSame(t), wrTaken())
	t.Run("positive: the rows equal the pick", func(t *testing.T) {
		if len(pick) != total || len(mine) != total {
			t.Errorf("%d picks, %d rows; expected %d", len(pick), len(mine), total)
		}
		bySlug := map[string]Command{}
		for i := range mine {
			c := &mine[i]
			bySlug[c.Slug] = *c
		}
		perFam := map[string]int{}
		for name, id := range pick {
			fam, _, _ := strings.Cut(id, "/")
			perFam[fam]++
			if c, ok := bySlug[wrSlug(id)]; !ok || c.Name != name {
				t.Errorf("%s: row %q; expected %q", id, c.Name, name)
			}
		}
		for fam, n := range picks {
			if perFam[fam] != n {
				t.Errorf("%s: %d picks; expected %d", fam, perFam[fam], n)
			}
		}
		if len(perFam) != len(picks) {
			t.Errorf("families %v; expected %v", perFam, picks)
		}
	})
	t.Run("positive: each row's setup is its corpus row's, an implemented write", func(t *testing.T) {
		for i := range mine {
			c := &mine[i]
			r, ok := corpus[c.Slug]
			if !ok {
				t.Errorf("%s: no corpus row", c.Slug)
				continue
			}
			want, ok := wrSetup(r)
			if !ok || !slices.Equal(c.Setup, want) {
				t.Errorf("%s: Setup %q; expected %q", c.Slug, c.Setup, want)
			}
			if !c.Implemented || !c.Write || c.Proto != "" {
				t.Errorf("%s: Implemented %v, Write %v, Proto %q; expected an rtnetlink write goip runs", c.Slug,
					c.Implemented, c.Write, c.Proto)
			}
		}
	})
	t.Run("positive: every row gated", func(t *testing.T) {
		al, err := nlparity.EmbeddedAllowlist()
		if err != nil {
			t.Fatal(err)
		}
		for i := range mine {
			c := &mine[i]
			if !al.IsGated(c.Name) {
				t.Errorf("%s (%s): not in gated_commands", c.Slug, c.Name)
			}
		}
	})
	t.Run("negative: the writes W11 leaves out have no row", func(t *testing.T) {
		for _, id := range []string{
			"linkaddrx/lw2-group-2g",         // ip refuses before sending (rc 255)
			"linkaddrx/lw6-addr-set-7",       // ack then fail (rc 1)
			"linkaddrx/aw3-brd-plus-nolocal", // goip refuses: ip's bytes are not reproducible
			"linkaddrx/lw5-macaddr-100",      // goip refuses: the truncated list
			"linkattr/xdp-not-last",          // ip refuses it too (rc 255)
			"nbnhx/nb1-help-alone",           // W12: ip refuses before sending (rc 255)
			"nbnhx/nh2-dev-via6",             // W12: ack then fail (rc 1)
			"nbnhx/nb4-force-batch",          // W12: a -batch row
			"nbnhx/nb5-lladdr-21",            // W12: goip refuses, ip's 21st byte is stack data
			"nbnhx/nh5-id-dropped",           // W12: goip refuses, ip drops attributes past 1048 bytes
			"nbnhx/nh6-nest-1048",            // W12: goip refuses, ip writes past req
			"nbnhx/nh9-flush-dev-id",         // W12: flush is no W12 verb
			"neigh4/rn1-010",                 // W12: a delete of an entry the setup left in nud delay
			"neigh6/rn1-018",                 // W12: a change of an entry the setup made managed
		} {
			if _, ok := index[wrSlug(id)]; ok {
				t.Errorf("%s: a row", id)
			}
		}
		for i := range mine {
			c := &mine[i]
			if slices.Contains(c.Args, "-batch") || strings.Contains(c.Name, "$") {
				t.Errorf("%s: %q", c.Slug, c.Name)
			}
			if r := corpus[c.Slug]; r != nil && !slices.Contains(gwRcs[:], r.Result.RC) {
				t.Errorf("%s: ip rc %d", c.Slug, r.Result.RC)
			}
		}
	})
	t.Run("boundary: each Floor is the corpus ip.pcap's records", func(t *testing.T) {
		for i := range mine {
			c := &mine[i]
			if r := corpus[c.Slug]; r != nil && c.Floor != r.floor {
				t.Errorf("%s: Floor %d; expected %d", c.Slug, c.Floor, r.floor)
			}
		}
	})
	t.Run("corner: disjoint from the GW link forms' rows", func(t *testing.T) {
		gw := map[string]bool{}
		for i := range all {
			if strings.HasPrefix(all[i].Slug, gwSlugPrefixCst) {
				gw[rdSignature(all[i].Argv("dev0"))] = true
			}
		}
		for i := range mine {
			c := &mine[i]
			if gw[rdSignature(c.Argv("dev0"))] {
				t.Errorf("%s: a GW row has its signature", c.Slug)
			}
		}
	})
	t.Run("corner: no Name another row has", func(t *testing.T) {
		seen := map[string]string{}
		for i := range all {
			c := &all[i]
			if prev, dup := seen[c.Name]; dup {
				t.Errorf("%q: %s and %s", c.Name, prev, c.Slug)
			}
			seen[c.Name] = c.Slug
		}
	})
	t.Run("corner: each row's section is link, addr, neigh or nexthop", func(t *testing.T) {
		for i := range mine {
			c := &mine[i]
			if s := c.Section(); s != "link" && s != "addr" && s != "neigh" && s != "nexthop" {
				t.Errorf("%s: section %q", c.Slug, s)
			}
		}
	})
}
