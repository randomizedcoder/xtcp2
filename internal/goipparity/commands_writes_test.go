//go:build goip_write

package goipparity

import (
	"encoding/json"
	"fmt"
	"maps"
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
// neighbor and nexthop write families under the same rules, slugs and
// tests, less the neighbor rows that race the kernel's timers
// (wrTimerRace).
//
// W13 (ws-breadth-status.md, W13, "route writes") adds the route write
// families with plain setups, less the IPv6 routes whose setup made them
// with an expiry (wrRouteExpiryRace). fibt and fibnh, whose setups are
// list-form steps, wait for the driver to tolerate a step's failure.
//
// W14 (ws-breadth-status.md, W14, "rule writes") adds the rule and mrule
// write families: rule4, rule6, kwrule, rulex, mrule and fibrule's rows
// with plain setups.

// wrBaseFamilies are the W11, W12, W13 and W14 families, each read from
// whichever corpus root holds it; wrPick picks them strict.
var wrBaseFamilies = []string{
	"linkset", "linkadd", "linkattr", "linkpd", "linkprop", "kwlink", "addr4", "addr6", "linkaddrx",
	"neigh4", "neigh6", "nh4", "nh6", "nhgrp", "v730nh", "nhstats", "nbnhx",
	"route4", "route6", "kwroute4", "kwroute6", "rtx", "lwtroute4", "lwtroute6", "lwthop", "lwtxhop", "lwtxreq",
	"lwtenchop", "seg6route4", "seg6route6", "seg6local", "ila", "xfrm", "bpfroute", "ioam6route", "rplroute", "mpls",
	"rule4", "rule6", "kwrule", "rulex", "mrule", "fibrule",
}

// wrLaterWaves are the families each wave after W14 added, in wave order.
// W15 added the kselftest fib families, whose list-form setups the driver
// runs as try steps, and fibx. W16 added the ip xfrm families, xfrmobj
// and xfrmx; the base family xfrm is the route encap.
var wrLaterWaves = [][]string{
	{"fibt", "fibnh", "fibx"}, // W15
	{"xfrmobj", "xfrmx"},      // W16
}

// wrFamilies are every write family: the base ones, then each later wave's.
var wrFamilies = append(slices.Clone(wrBaseFamilies), slices.Concat(wrLaterWaves...)...)

// wrPick is the write rows, wave by wave. The W11-W14 families are picked
// first, strict (rdRow.strict), as they were when their rows were gated.
// Each later wave then picks with tolerated setups over every family, its
// own and the earlier ones' list-form rows, and takes only the signatures
// no earlier pick has. A new family whose ids sort first (fibnh before
// nh6) or a tolerated setup newly admitted (fibrule's list-form rows
// before rule4's) therefore can't take a gated row's signature.
func wrPick(rows []rdRow, notSame, taken map[string]bool) map[string]string {
	later := map[string]bool{}
	for _, fams := range wrLaterWaves {
		for _, f := range fams {
			later[f] = true
		}
	}
	base := make([]rdRow, 0, len(rows))
	for _, r := range rows {
		if fam, _, _ := strings.Cut(r.ID, "/"); !later[fam] {
			r.strict = true
			base = append(base, r)
		}
	}
	taken = maps.Clone(taken)
	out := map[string]string{}
	add := func(p map[string]string) {
		for name, id := range p {
			out[name] = id
			taken[name] = true
			taken[rdSignature(strings.Fields(name))] = true
		}
	}
	add(wrSelect(base, notSame, taken))
	upTo := map[string]bool{}
	for _, fams := range wrLaterWaves {
		for _, f := range fams {
			upTo[f] = true
		}
		wave := make([]rdRow, 0, len(rows))
		for _, r := range rows {
			if fam, _, _ := strings.Cut(r.ID, "/"); !later[fam] || upTo[fam] {
				wave = append(wave, r)
			}
		}
		add(wrSelect(wave, notSame, taken))
	}
	return out
}

// wrSlugPrefixCst begins every W11 row's slug.
const wrSlugPrefixCst = "wr_"

// wrVerbs are the words after the object that make a W11, W12 or W13
// write. flush is not one: it is a dump and a delete per entry, not a
// request of the row's. chg is ip neigh's change (ip/ipneigh.c
// do_ipneigh). append, prepend and test are ip route's (do_iproute); test
// is a NEWROUTE with NLM_F_EXCL alone.
var wrVerbs = map[string]bool{
	"add": true, "set": true, "del": true, "delete": true, "change": true, "chg": true, "replace": true,
	"property": true, "append": true, "prepend": true, "test": true,
}

// wrObjects are the object spellings a W11 row takes, and the section each
// is respelled to, so a row runs under its section's name (ip's matches()
// takes the same prefixes). ip.c's cmds[] has route before rule, so r, ro
// and rou are route and only ru and rul are rule.
var wrObjects = map[string]string{
	"link": "link", "l": "link", "li": "link", "lin": "link",
	"addr": "addr", "a": "addr", "ad": "addr", "address": "addr",
	"neigh": "neigh", "neighbor": "neigh",
	"nexthop": "nexthop", "nex": "nexthop",
	"route": "route", "r": "route", "ro": "route", "rou": "route", "rout": "route",
	"rule": "rule", "ru": "rule", "rul": "rule",
	"mrule": "mrule",
}

// wrXfrmCst is the xfrm object (W16), the one object whose verb follows a
// sub-object. It is its own section, under the name ip's xfrm rows already
// use; its rows are NETLINK_XFRM (rdProto).
const wrXfrmCst = "xfrm"

// wrXfrmObjects are the sub-objects a W16 row writes: ip xfrm state (sa is
// its alias, ip/ipxfrm.c do_xfrm) and ip xfrm policy. monitor is a read.
var wrXfrmObjects = map[string]bool{"state": true, "sa": true, "policy": true}

// wrXfrmVerbs are the xfrm writes W16 takes (ip/xfrm_state.c
// do_xfrm_state, ip/xfrm_policy.c do_xfrm_policy). deleteall is a dump and
// a delete per entry, as flush is for the rtnetlink objects, but each W16
// deleteall row's setup leaves one entry, so it is one write. allocspi is
// out (goip doesn't print the larval SA the kernel returns), and so are
// flush, set and setdefault, whose hand rows cover them.
var wrXfrmVerbs = map[string]bool{"add": true, "update": true, "delete": true, "deleteall": true}

// wrProto is the Proto a W11-W16 row must carry: ProtoXfrmCst for an xfrm
// row (W16), whose writes are NETLINK_XFRM, and "" (rtnetlink) for the
// rest.
func wrProto(c *Command) string {
	if c.Section() == wrXfrmCst {
		return ProtoXfrmCst
	}
	return ""
}

// wrTimerStates are the nud words, and the flags, whose entry the kernel
// moves on by timer (neigh_timer_handler in net/core/): a probe
// or a delay runs out, an incomplete entry fails. A use or managed entry
// is sent to resolution at once (neigh_event_send).
var wrTimerStates = map[string]bool{
	"delay": true, "probe": true, "incomplete": true, "use": true, "managed": true,
}

// wrTimerRace is whether a neighbor row changes, replaces or deletes an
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

// wrRouteRaceVerbs are the route verbs that act on a route already there,
// as wrName admits them (wrVerbs): del and chg as well as the full words.
var wrRouteRaceVerbs = map[string]bool{"del": true, "delete": true, "change": true, "chg": true, "replace": true}

// wrRouteExpirySoonCst is the expiry, in seconds, under which an add-like
// write races too: fibt's fib6_gc_test sets 5 s, while the 300 s of W13's
// rtx/k10-append-dup-expires outlasts every side.
const wrRouteExpirySoonCst = 60

// wrRouteExpiryRace is whether a route row writes an IPv6 prefix its own
// setup made with expires: the kernel's gc may reap the route between the
// sides' runs, and their rc could differ. A delete, change or replace
// finds it or not, whatever the expiry. An add, append, prepend or test
// meets it (EEXIST) or not when it expires within wrRouteExpirySoonCst. A
// row that only writes expires is kept: its request bytes are the same
// either way. IPv4 ignores expires (W13's K4), so an IPv4 setup races
// nothing. A tolerated setup step counts as its step.
func wrRouteExpiryRace(r *rdRow) bool {
	name, ok := wrName(r.Cmd)
	if !ok {
		return false
	}
	f := strings.Fields(name)
	i := ipObjectIndex(f)
	if i+2 >= len(f) || wrObjects[f[i]] != "route" {
		return false
	}
	dst := wrRouteDst(f[i+2:])
	steps, _ := rdSetup(r)
	for _, st := range steps {
		w := strings.Fields(strings.TrimPrefix(st, rdTryCst))
		j := ipObjectIndex(w)
		if j+2 >= len(w) || wrObjects[w[j]] != "route" || wrRouteDst(w[j+2:]) != dst {
			continue
		}
		v6 := slices.Contains(w[:j], "-6") || strings.Contains(dst, ":")
		k := slices.Index(w, "expires")
		if !v6 || k <= j || k+1 >= len(w) {
			continue
		}
		if wrRouteRaceVerbs[f[i+1]] {
			return true
		}
		if secs, err := strconv.Atoi(w[k+1]); err == nil && secs < wrRouteExpirySoonCst {
			return true
		}
	}
	return false
}

// wrRouteValueWords are the ip route keywords that take the next word
// (iproute_modify), the metrics among them a lock first.
var wrRouteValueWords = map[string]bool{
	"via": true, "dev": true, "oif": true, "src": true, "from": true, "metric": true, "priority": true,
	"preference": true, "table": true, "vrf": true, "proto": true, "protocol": true, "scope": true, "tos": true,
	"dsfield": true, "realm": true, "realms": true, "mtu": true, "advmss": true, "window": true, "rtt": true,
	"rttvar": true, "cwnd": true, "initcwnd": true, "initrwnd": true, "ssthresh": true, "reordering": true,
	"hoplimit": true, "quickack": true, "congctl": true, "rto_min": true, "fastopen_no_cookie": true,
	"expires": true, "pref": true, "nhid": true, "as": true, "ttl-propagate": true, "features": true,
}

// wrRouteTypes are the type words ip route takes before the prefix
// (rtnl_rtntype_a2n).
var wrRouteTypes = map[string]bool{
	"unicast": true, "local": true, "broadcast": true, "multicast": true, "throw": true, "unreachable": true,
	"prohibit": true, "blackhole": true, "nat": true, "anycast": true, "xresolve": true,
}

// wrRouteDst is the prefix of an ip route write's arguments: the first
// word no keyword takes, after an optional to and type, up to the first
// nexthop or encap.
func wrRouteDst(args []string) string {
	for k := 0; k < len(args); k++ {
		switch w := args[k]; {
		case wrRouteValueWords[w]:
			k++
			if k+1 < len(args) && args[k] == "lock" {
				k++
			}
		case w == "to" || wrRouteTypes[w] || w == "onlink":
		case w == "nexthop" || w == "encap":
			return ""
		default:
			return w
		}
	}
	return ""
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
		if w == wrXfrmCst {
			// xfrm's verb follows its sub-object (ip/ipxfrm.c do_xfrm).
			if i+2 >= len(f) || !wrXfrmObjects[f[i+1]] || !wrXfrmVerbs[f[i+2]] {
				return "", false
			}
			return strings.Join(f, " "), true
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
// (goip-parity-veth-dad-race). The link object is matched as ip matches it
// (wrLinkWord: the kselftests spell it `li`), and an up the setup
// tolerates gets a tolerated addrgenmode.
func wrSetup(r *rdRow) ([]string, bool) {
	steps, ok := rdSetup(r)
	if !ok {
		return nil, false
	}
	veth := map[string]bool{}
	var out []string
	for _, s := range steps {
		body, tried := strings.CutPrefix(s, rdTryCst)
		f := strings.Fields(body)
		if len(f) >= 3 && wrLinkWord(f[0]) && f[1] == "add" && slices.Contains(f, "veth") {
			dev := f[2]
			if (dev == "name" || dev == "dev") && len(f) >= 4 {
				dev = f[3]
			}
			veth[dev] = true
			if peer := wrVethPeer(f); peer != "" {
				veth[peer] = true
			}
		}
		if dev, ok := wrUpDev(f); ok && veth[dev] {
			gen := "link set " + dev + " addrgenmode none"
			if !slices.Contains(out, gen) && !slices.Contains(out, rdTryCst+gen) {
				if tried {
					gen = rdTryCst + gen
				}
				out = append(out, gen)
			}
		}
		out = append(out, s)
	}
	return out, true
}

// wrLinkWord is whether ip takes word as the link object: link or a prefix
// of it that no earlier object in ip.c's table has (l, li, lin).
func wrLinkWord(word string) bool {
	return ipObject(word) == "link"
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
	if len(f) < 4 || !wrLinkWord(f[0]) || f[1] != "set" || f[len(f)-1] != "up" {
		return "", false
	}
	if f[2] == "dev" {
		return f[3], len(f) == 5
	}
	return f[2], len(f) == 4
}

// wrCmdMaxCst is the longest cmd a row can have. The parity driver types
// each side's command line into the guest's serial console, wrapped in its
// markers and the capture helper; W13's 253-hop multipath add (7753 bytes,
// about 8 KB on the wire) never finished there and wedged the console for
// every row after it. The next longest row is 1297 bytes.
const wrCmdMaxCst = 4096

// wrKeep is whether a row can be a W11, W12 or W13 row: ip rc 0 or 2,
// netlink in its ip.pcap, a cmd the VM runs as it stands (not -batch,
// nothing the shell expanded, no longer than wrCmdMaxCst), replayed the
// same, no timer or expiry race, with a Setup.
func wrKeep(r *rdRow, notSame map[string]bool) bool {
	if !slices.Contains(gwRcs[:], r.Result.RC) || r.floor < 1 || strings.Contains(r.Cmd, "$") || notSame[r.ID] {
		return false
	}
	if len(r.Cmd) > wrCmdMaxCst {
		return false
	}
	if slices.Contains(strings.Fields(r.Cmd), "-batch") || wrTimerRace(r) || wrRouteExpiryRace(r) {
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
// works), for regenerating the block after a corpus change: NAME.rows,
// NAME.xfrm (W16's NETLINK_XFRM rows) and NAME.vars.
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
	pick := wrPick(rows, rdNotSame(t), wrTaken())
	ids := make([]string, 0, len(pick))
	for _, id := range pick {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var varsOut strings.Builder
	// The xfrm rows (W16) go to NAME.xfrm: they belong after the genl
	// rows, at the table's end (TestGenlStandInRows).
	rowsOut := map[string]*strings.Builder{"": {}, ProtoXfrmCst: {}}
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
		proto := rdProto(name)
		b := rowsOut[proto]
		fmt.Fprintf(b, "\t{Name: %q, Slug: %q, Floor: %d, Implemented: true, Write: true", name, wrSlug(id), r.floor)
		if proto == ProtoXfrmCst {
			fmt.Fprintf(b, ", Proto: ProtoXfrmCst")
		}
		if v != "" {
			fmt.Fprintf(b, ", Setup: %s", v)
		}
		fmt.Fprintf(b, "},\n")
	}
	// The files go under $WR_DUMP's directory, opened as a root, so a
	// stem holding ".." cannot write outside it.
	root, err := os.OpenRoot(filepath.Dir(out))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	stem := filepath.Base(out)
	for proto, ext := range map[string]string{"": ".rows", ProtoXfrmCst: ".xfrm"} {
		if err := root.WriteFile(stem+ext, []byte(rowsOut[proto].String()), 0o600); err != nil {
			t.Fatal(err)
		}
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
		{"negative: another object (changed in W16: xfrm is one now)", "ip mroute add 1", result{"", false}},
		{"positive: an xfrm state add (W16)", "ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 1",
			result{"xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 1", true}},
		{"positive: sa is state's alias (W16)", "ip xfrm sa update src 192.0.2.1 dst 192.0.2.2 proto esp spi 1",
			result{"xfrm sa update src 192.0.2.1 dst 192.0.2.2 proto esp spi 1", true}},
		{"positive: an xfrm policy update (W16)", "ip xfrm policy update src 10.0.0.0/24 dst 10.0.1.0/24 dir out",
			result{"xfrm policy update src 10.0.0.0/24 dst 10.0.1.0/24 dir out", true}},
		{"positive: deleteall (W16)", "ip xfrm state deleteall proto esp", result{"xfrm state deleteall proto esp", true}},
		{"negative: xfrm monitor is a read (W16)", "ip xfrm monitor", result{"", false}},
		{"negative: an xfrm list (W16)", "ip xfrm state list", result{"", false}},
		{"negative: allocspi stays out (W16)", "ip xfrm state allocspi src 192.0.2.1 dst 192.0.2.2 proto esp min 1 max 2",
			result{"", false}},
		{"negative: an xfrm flush (W16)", "ip xfrm policy flush", result{"", false}},
		{"negative: setdefault stays out (W16)", "ip xfrm policy setdefault in block", result{"", false}},
		{"boundary: xfrm with no sub-object (W16)", "ip xfrm", result{"", false}},
		{"boundary: a sub-object with no verb (W16)", "ip xfrm state", result{"", false}},
		{"corner: an option before xfrm (W16)", "ip -6 xfrm state add src 2001:db8::1 dst 2001:db8::2 proto esp spi 1",
			result{"-6 xfrm state add src 2001:db8::1 dst 2001:db8::2 proto esp spi 1", true}},
		{"corner: an unknown sub-object (W16)", "ip xfrm frob add", result{"", false}},
		{"corner: the verb is one word later than other objects' (W16)", "ip xfrm add state", result{"", false}},
		{"positive: a rule add (W14)", "ip rule add from 192.0.2.0/24 table 10", result{"rule add from 192.0.2.0/24 table 10", true}},
		{"corner: ru and rul are rule, r is route (W14)", "ip -6 ru del pref 100", result{"-6 rule del pref 100", true}},
		{"positive: an mrule add (W14)", "ip mrule add table 10 pref 100", result{"mrule add table 10 pref 100", true}},
		{"negative: mrule flush is no write verb (W14)", "ip mrule flush", result{"", false}},
		{"negative: rule show is a read (W14)", "ip rule show", result{"", false}},
		{"positive: a route add (W13)", "ip route add 192.0.2.0/24 dev d0", result{"route add 192.0.2.0/24 dev d0", true}},
		{"corner: ro and r are route (W13)", "ip -6 ro del 2001:db8::/64 dev d0", result{"-6 route del 2001:db8::/64 dev d0", true}},
		{"positive: append, prepend and test are route writes (W13)", "ip r test 198.51.100.0/24 dev d0",
			result{"route test 198.51.100.0/24 dev d0", true}},
		{"negative: a route get", "ip route get 198.51.100.1", result{"", false}},
		{"negative: a route flush", "ip -6 route flush dev d0", result{"", false}},
		{"negative: -f before the object is not read past", "ip -f inet6 route add 2001:db8::/64 dev d0", result{"", false}},
		{"negative: not ip", "bridge link set dev d0 cost 5", result{"", false}},
		{"boundary: the object alone", "ip link", result{"", false}},
		{"corner: the shortest spellings", "ip a del 192.0.2.1/24 dev d0", result{"addr del 192.0.2.1/24 dev d0", true}},
		{"corner: options only", "ip -4 -s", result{"", false}},
		{"positive: a neigh add (W12)", "ip -4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 dev d0",
			result{"-4 neigh add 192.0.2.1 lladdr 02:00:00:00:00:01 dev d0", true}},
		{"positive: neighbor respelled neigh", "ip neighbor del 192.0.2.1 dev d0", result{"neigh del 192.0.2.1 dev d0", true}},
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
		{"positive: the route dummy fixture is unchanged, its addrgenmode kept once (W13)", nil,
			[]string{"ip link add d0 type dummy && ip link set d0 addrgenmode none && ip link set d0 up && ip addr add 192.0.2.10/24 dev d0"},
			result{[]string{"link add d0 type dummy", "link set d0 addrgenmode none", "link set d0 up", "addr add 192.0.2.10/24 dev d0"}, true}},
		{"positive: an encap family's modules are a step (W13)", []string{"mpls_router", "mpls_iptunnel"}, []string{"ip link add d0 type dummy"},
			result{[]string{"modules mpls_router mpls_iptunnel", "link add d0 type dummy"}, true}},
		{"negative: a list-form pre tolerating 0 is refused (W13; W15 admits [1, 2, 255])", nil,
			[]string{`["ip route del 198.51.100.0/24", [0, 2]]`}, result{nil, false}},
		{"positive: li add and up gain addrgenmode (W15)", nil,
			[]string{"ip li add v1 type veth peer name v2 && ip li set v1 up"},
			result{[]string{"li add v1 type veth peer name v2", "link set v1 addrgenmode none", "li set v1 up"}, true}},
		{"positive: l and lin are link (W15)", nil,
			[]string{"ip l add v1 type veth peer name v2 && ip lin set v2 up"},
			result{[]string{"l add v1 type veth peer name v2", "link set v2 addrgenmode none", "lin set v2 up"}, true}},
		{"positive: a tolerated up gains a tolerated addrgenmode (W15)", nil,
			[]string{"ip li add v1 type veth peer name v2", `["ip li set v1 up",[1,2,255]]`},
			result{[]string{"li add v1 type veth peer name v2", "try link set v1 addrgenmode none", "try li set v1 up"}, true}},
		{"negative: l2tp is not link (W15)", nil,
			[]string{"ip link add v1 type veth peer name v2 && ip l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap ip local 192.0.2.1 remote 192.0.2.2"},
			result{[]string{"link add v1 type veth peer name v2",
				"l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap ip local 192.0.2.1 remote 192.0.2.2"}, true}},
		{"negative: a dummy made with li gains nothing (W15)", nil, []string{"ip li add d0 type dummy && ip li set d0 up"},
			result{[]string{"li add d0 type dummy", "li set d0 up"}, true}},
		{"negative: a refused tolerated step still refuses the setup (W15)", nil, []string{`["echo x",[1]]`},
			result{nil, false}},
		{"boundary: link spelled out is unchanged (W15)", nil,
			[]string{"ip link add v1 type veth peer name v2 && ip link set v1 up"},
			result{[]string{"link add v1 type veth peer name v2", "link set v1 addrgenmode none", "link set v1 up"}, true}},
		{"corner: up before add is not yet a veth (W15)", nil,
			[]string{`["ip li set v1 up",[1]]`, "ip li add v1 type veth peer name v2"},
			result{[]string{"try li set v1 up", "li add v1 type veth peer name v2"}, true}},
		{"corner: the peer brought up via dev, li spelled (W15)", nil,
			[]string{"ip li add v1 type veth peer name v2 && ip li set dev v2 up"},
			result{[]string{"li add v1 type veth peer name v2", "link set v2 addrgenmode none", "li set dev v2 up"}, true}},
		{"corner: a veth set up with more words is no bare up", nil,
			[]string{"ip link add n0 type veth peer name p0 && ip link set n0 mtu 1400 up"},
			result{[]string{"link add n0 type veth peer name p0", "link set n0 mtu 1400 up"}, true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r := rdRow{Modules: tt.modules}
			for _, p := range tt.pre {
				if strings.HasPrefix(p, "[") {
					r.Pre = append(r.Pre, json.RawMessage(p))
					continue
				}
				r.Pre = append(r.Pre, mustJSON(p))
			}
			s, ok := wrSetup(&r)
			if ok != tt.expected.ok || !slices.Equal(s, tt.expected.setup) {
				t.Errorf("wrSetup = %q, %v; expected %q, %v", s, ok, tt.expected.setup, tt.expected.ok)
			}
		})
	}
}

// TestWrPickW15 pins W15's pass of wrPick on the real corpus: the rows it
// takes through tolerated setups, and the ones it leaves.
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrPickW15
func TestWrPickW15(t *testing.T) {
	rows := rdLoad(t, wrFamilies)
	pick := wrPick(rows, rdNotSame(t), wrTaken())
	picked := map[string]string{}
	for name, id := range pick {
		picked[id] = name
	}
	cmds := map[string]Command{}
	for _, c := range Commands() {
		cmds[c.Slug] = c
	}
	type result struct {
		picked  bool
		section string // the Name's object, "" when not picked
		setup   string // a fact about the Setup: "try", the first step, or a step count
	}
	tries := func(c Command) string {
		for _, s := range c.Setup {
			if strings.HasPrefix(s, rdTryCst) {
				return "try"
			}
		}
		return "no try"
	}
	tests := []struct {
		description string
		id          string
		fact        func(c Command) string
		expected    result
	}{
		{"positive: a fibt route append, its setup tolerated", "fibt/ipv4_route_test-015", tries, result{true, "route", "try"}},
		{"positive: a fibnh resilient replace", "fibnh/basic_res-009", tries, result{true, "nexthop", "try"}},
		{"positive: a list-form fibrule rule add", "fibrule/fib_rule4_test-005", tries, result{true, "rule", "try"}},
		{"positive: an rc 2 (EEXIST) nexthop add", "fibnh/basic-005", tries, result{true, "nexthop", "try"}},
		{"positive: a fibx lead, plain setup", "fibx/fx1-res-buckets-dup", tries, result{true, "nexthop", "no try"}},
		{"negative: rc 255", "fibnh/ipv4_fcnal_runtime-024", nil, result{}},
		{"negative: a nexthop flush", "fibnh/basic-026", nil, result{}},
		{"negative: a signature an earlier wave has", "fibx/fx3-res-buckets-only", nil, result{}},
		{"boundary: the longest setup, 114 steps", "fibt/ipv4_route_test-078",
			func(c Command) string { return strconv.Itoa(len(c.Setup)) }, result{true, "route", "114"}},
		{"corner: a vrf row loads vrf first", "fibt/ipv4_del_addr_test-001",
			func(c Command) string { return c.Setup[0] }, result{true, "route", "modules dummy vrf"}},
		{"corner: veth and vrf both", "fibt/ipv4_route_test-076",
			func(c Command) string { return c.Setup[0] }, result{true, "route", "modules dummy veth vrf"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var got result
			if name, ok := picked[tt.id]; ok {
				got.picked = true
				for w := range strings.FieldsSeq(name) {
					if !strings.HasPrefix(w, "-") {
						got.section = w
						break
					}
				}
				c, ok := cmds[wrSlug(tt.id)]
				if !ok {
					t.Fatalf("%s picked but no row %s", tt.id, wrSlug(tt.id))
				}
				got.setup = tt.fact(c)
			}
			if got != tt.expected {
				t.Errorf("%s: got %+v, expected %+v", tt.id, got, tt.expected)
			}
		})
	}
}

// TestWrLinkWord pins wrLinkWord: the words ip takes as the link object.
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrLinkWord
func TestWrLinkWord(t *testing.T) {
	tests := []struct {
		description string
		word        string
		expected    bool
	}{
		{"positive: the full word", "link", true},
		{"positive: l", "l", true},
		{"positive: li", "li", true},
		{"positive: lin", "lin", true},
		{"negative: l2tp is another object", "l2tp", false},
		{"negative: addr", "addr", false},
		{"negative: route", "route", false},
		{"negative: longer than link", "links", false},
		{"boundary: empty", "", false},
		{"corner: ip is case-sensitive", "LINK", false},
		{"corner: an option", "-6", false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := wrLinkWord(tt.word); got != tt.expected {
				t.Errorf("wrLinkWord(%q) = %v, expected %v", tt.word, got, tt.expected)
			}
		})
	}
}

// TestWrTimerRace pins the W12 neighbor timer-race rule and wrNeighDst.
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
		{"negative: not a neighbor write", "ip nexthop del id 1", []string{"ip nexthop add id 1 dev d0"}, false},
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

// TestWrRouteExpiryRace pins the W13 rule that leaves out a route write
// racing the kernel's expiry of its own setup's IPv6 route, and wrRouteDst,
// the prefix it compares (U2).
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrRouteExpiryRace
func TestWrRouteExpiryRace(t *testing.T) {
	const made = "ip -6 route add 2001:db8:1::/64 dev d0 expires 30"
	tests := []struct {
		description string
		cmd         string
		pre         []string
		expected    bool
	}{
		{"positive: del of a prefix made with expires", "ip -6 route del 2001:db8:1::/64 dev d0", []string{made}, true},
		{"positive: replace of the same prefix", "ip -6 route replace 2001:db8:1::/64 dev d0 metric 5", []string{made}, true},
		{"positive: change of the same prefix", "ip -6 route change 2001:db8:1::/64 dev d0 mtu 1400", []string{made}, true},
		{"positive: an IPv6 prefix without -6, expires after a metric", "ip route del 2001:db8:1::/64",
			[]string{"ip route add 2001:db8:1::/64 dev d0 mtu lock 1400 expires 60"}, true},
		{"positive: an add of the same prefix, expiring in 30 s, meets it or not (changed in W15)",
			"ip -6 route add 2001:db8:1::/64 dev d0 metric 5", []string{made}, true},
		{"positive: fib6_gc_test's shape, the expiring route a tolerated step (W15)", "ip -6 route add 2001:db8:1::/64 dev d0",
			[]string{`["ip -6 route add 2001:db8:1::/64 dev d0 expires 5",[1,2,255]]`}, true},
		{"negative: an append of a prefix expiring in 300 s (rtx/k10-append-dup-expires) outlasts the sides (W15)",
			"ip -6 route append 2001:db8:1::/64 via 2001:db8:1::1 dev d0",
			[]string{"ip -6 route add 2001:db8:1::/64 via 2001:db8:1::1 dev d0 expires 300"}, false},
		{"negative: no expires in the setup", "ip -6 route del 2001:db8:1::/64 dev d0", []string{"ip -6 route add 2001:db8:1::/64 dev d0"}, false},
		{"negative: IPv4 ignores expires (K4)", "ip -4 route del 198.51.100.0/24 dev d0",
			[]string{"ip -4 route add 198.51.100.0/24 dev d0 expires 30"}, false},
		{"negative: not a route write", "ip -6 addr del 2001:db8:1::1/64 dev d0", []string{made}, false},
		{"boundary: the same address, another prefix length", "ip -6 route del 2001:db8:1::/65 dev d0", []string{made}, false},
		{"boundary: no pre", "ip -6 route del 2001:db8:1::/64 dev d0", nil, false},
		{"boundary: an add after expires 59 races (W15)", "ip -6 route add 2001:db8:1::/64 dev d0",
			[]string{"ip -6 route add 2001:db8:1::/64 dev d0 expires 59"}, true},
		{"boundary: an add after expires 60 doesn't (W15)", "ip -6 route add 2001:db8:1::/64 dev d0",
			[]string{"ip -6 route add 2001:db8:1::/64 dev d0 expires 60"}, false},
		{"corner: the gc_interval sysctl alone, with no expiring route (W15)", "ip -6 route add 2001:db8:1::/64 dev d0",
			[]string{"sysctl -qw net.ipv6.route.gc_interval=5"}, false},
		{"corner: ro, and -6 before the object", "ip -6 ro del 2001:db8:1::/64 dev d0", []string{made}, true},
		{"positive: chg is change, which races whatever the expiry", "ip -6 route chg 2001:db8:1::/64 dev d0 mtu 1400",
			[]string{"ip -6 route add 2001:db8:1::/64 dev d0 expires 300"}, true},
		{"negative: an abbreviated verb is no write row (wrName)", "ip -6 route d 2001:db8:1::/64 dev d0",
			[]string{"ip -6 route add 2001:db8:1::/64 dev d0 expires 300"}, false},
		{"corner: -f inet6 and its value before the setup's object", "ip -6 route del 2001:db8:1::/64 dev d0",
			[]string{"ip -f inet6 route add 2001:db8:1::/64 dev d0 expires 300"}, true},
		{"corner: expires as the setup's last word has no value", "ip -6 route del 2001:db8:1::/64 dev d0",
			[]string{"ip -6 route add 2001:db8:1::/64 dev d0 expires"}, false},
		{"corner: the expiring route is one step of a chain", "ip -6 route del to unreachable 2001:db8:1::/64",
			[]string{"ip link add d0 type dummy && ip -6 route add unreachable 2001:db8:1::/64 expires 30"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r := rdRow{}
			r.Cmd = tt.cmd
			for _, p := range tt.pre {
				if strings.HasPrefix(p, "[") {
					r.Pre = append(r.Pre, json.RawMessage(p))
					continue
				}
				r.Pre = append(r.Pre, mustJSON(p))
			}
			if got := wrRouteExpiryRace(&r); got != tt.expected {
				t.Errorf("wrRouteExpiryRace(%q, %q) = %v; expected %v", tt.cmd, tt.pre, got, tt.expected)
			}
		})
	}
	dsts := []struct {
		description string
		args        string
		expected    string
	}{
		{"positive: the prefix first", "198.51.100.0/24 dev d0", "198.51.100.0/24"},
		{"positive: after to and a type", "to unreachable 2001:db8:2::7/128 table 255", "2001:db8:2::7/128"},
		{"positive: after keywords and their values", "table 10 metric 5 proto static 198.51.100.0/24", "198.51.100.0/24"},
		{"corner: a locked metric skips the lock and its value", "mtu lock 1400 default via 192.0.2.1", "default"},
		{"corner: onlink takes no value", "onlink 198.51.100.0/24 via 192.0.2.1", "198.51.100.0/24"},
		{"negative: a nexthop before any prefix", "nexthop via 192.0.2.1 198.51.100.0/24", ""},
		{"boundary: no words", "", ""},
		{"boundary: a keyword with no value", "dev", ""},
	}
	for _, tt := range dsts {
		t.Run("wrRouteDst: "+tt.description, func(t *testing.T) {
			if got := wrRouteDst(strings.Fields(tt.args)); got != tt.expected {
				t.Errorf("wrRouteDst(%q) = %q; expected %q", tt.args, got, tt.expected)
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
	const rt = "ip link add d0 type dummy && ip link set d0 addrgenmode none && ip link set d0 up && ip addr add 192.0.2.10/24 dev d0"
	notSame := map[string]bool{"linkattr/xdp-not-last": true}
	taken := map[string]bool{
		"addr add 192.0.2.9/24 dev d0 label d0:hand":                                                     true,
		rdSignature(strings.Fields("link set dev d0 gso_max_size 32768")):                                true,
		rdSignature(strings.Fields("nexthop add id 100 group 21/22 type resilient buckets 8")):           true,
		rdSignature(strings.Fields("route add 203.0.113.0/24 dev d0 metric 9")):                          true,
		rdSignature(strings.Fields("rule add pref 200 from 198.51.100.0/24 table 8")):                    true,
		rdSignature(strings.Fields("xfrm state delete src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100")): true,
	}
	const xfSA = `ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 enc "cbc(aes)" 0x0123456789abcdef0123456789abcdef`
	const xfPol = "ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 dir out"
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
		{"positive: an rc 0 IPv4 route add on the route fixture (W13)", []row{{"route4/bd-001", "ip -4 route add 0.0.0.0/0 table 255 dev d0", 0, 4, rt, nil}},
			map[string]string{"-4 route add 0.0.0.0/0 table 255 dev d0": "route4/bd-001"}},
		{"positive: a duplicate route add, the kernel's EEXIST (rc 2, W13)", []row{{"route4/dup-1", "ip -4 route add 198.51.100.0/24 dev d0", 2, 4, rt,
			[]string{"ip -4 route add 198.51.100.0/24 dev d0"}}}, map[string]string{"-4 route add 198.51.100.0/24 dev d0": "route4/dup-1"}},
		{"positive: the append verb (W13)", []row{{"route4/ec-003", "ip -4 route append 198.51.100.0/24 via 192.0.2.1", 0, 2, rt, nil}},
			map[string]string{"-4 route append 198.51.100.0/24 via 192.0.2.1": "route4/ec-003"}},
		{"positive: the prepend verb (W13)", []row{{"route6/ec-004", "ip -6 route prepend 2001:db8:2::/64 via 2001:db8:1::1", 0, 2, rt, nil}},
			map[string]string{"-6 route prepend 2001:db8:2::/64 via 2001:db8:1::1": "route6/ec-004"}},
		{"corner: ro and r are the route object (W13)", []row{
			{"route4/ec-010", "ip ro add 198.51.100.0/24 dev d0", 0, 4, rt, nil},
			{"route4/ec-011", "ip r del 198.51.100.0/24 dev d0", 2, 4, rt, nil},
		}, map[string]string{"route add 198.51.100.0/24 dev d0": "route4/ec-010", "route del 198.51.100.0/24 dev d0": "route4/ec-011"}},
		{"corner: the test verb (W13)", []row{{"rtx/k3-test-v6", "ip -6 route test 2001:db8:2::/64 dev d0", 0, 4, rt, nil}},
			map[string]string{"-6 route test 2001:db8:2::/64 dev d0": "rtx/k3-test-v6"}},
		{"negative: ip's own refusal after the lookup (rc 1, W13)", []row{{"rtx/rt10-dev-missing", "ip route add 198.51.100.0/24 dev nosuch", 1, 2, rt, nil}},
			map[string]string{}},
		{"negative: a del of the IPv6 route its setup made with expires (W13)", []row{{"route6/rn1-016", "ip -6 route del 2001:db8:2::7/128 dev d0", 0, 4, rt,
			[]string{"ip -6 route add 2001:db8:2::7/128 expires 60 dev d0"}}}, map[string]string{}},
		{"boundary: an expiring setup route on another prefix races nothing (W13)", []row{{"route6/rn1-017", "ip -6 route del 2001:db8:3::/64 dev d0", 0, 4, rt,
			[]string{"ip -6 route add 2001:db8:2::/64 expires 60 dev d0 && ip -6 route add 2001:db8:3::/64 dev d0"}}},
			map[string]string{"-6 route del 2001:db8:3::/64 dev d0": "route6/rn1-017"}},
		{"positive: a row that only writes expires is kept (W13)", []row{{"route6/ec-020", "ip -6 route add 2001:db8:2::/64 expires 30 dev d0", 0, 4, rt, nil}},
			map[string]string{"-6 route add 2001:db8:2::/64 expires 30 dev d0": "route6/ec-020"}},
		{"negative: flush and get are no write verbs (W13)", []row{
			{"route4/ec-030", "ip route flush dev d0", 0, 4, rt, nil},
			{"route4/ec-031", "ip route get 198.51.100.1", 0, 2, rt, nil},
		}, map[string]string{}},
		{"negative: a list-form pre (fibt's, W13)", []row{{"fibt/t-001", "ip route add 198.51.100.0/24 dev d0", 0, 4, rt,
			[]string{`["ip route del 198.51.100.0/24", [0, 2]]`}}}, map[string]string{}},
		{"negative: a cmd past the console bound (W13)", []row{{"rtx/rt2-via-253", "ip route add 198.51.100.0/24 " + strings.Repeat("x", wrCmdMaxCst), 0, 4, rt, nil}},
			map[string]string{}},
		{"boundary: a cmd at the console bound is kept (W13)", []row{{"rtx/rt1-nh-500",
			"ip route add 198.51.100.0/24 dev d0 congctl " + strings.Repeat("c", wrCmdMaxCst-len("ip route add 198.51.100.0/24 dev d0 congctl ")), 0, 4, rt, nil}},
			map[string]string{"route add 198.51.100.0/24 dev d0 congctl " + strings.Repeat("c", wrCmdMaxCst-len("ip route add 198.51.100.0/24 dev d0 congctl ")): "rtx/rt1-nh-500"}},
		{"negative: a signature a gw_ route row has (W13)", []row{{"route4/ec-040", "ip route add 203.0.113.0/24 dev d0 metric 7", 0, 4, rt, nil}},
			map[string]string{}},
		{"positive: an rc 0 IPv4 rule add (W14)", []row{{"rule4/pw-001", "ip -4 rule add from 198.51.100.0/24 pref 100 table 10", 0, 2, rt, nil}},
			map[string]string{"-4 rule add from 198.51.100.0/24 pref 100 table 10": "rule4/pw-001"}},
		{"positive: an IPv6 rule del (W14)", []row{{"rule6/rn1-001", "ip -6 rule del pref 100", 0, 2, rt,
			[]string{"ip -6 rule add pref 100 table 10"}}},
			map[string]string{"-6 rule del pref 100": "rule6/rn1-001"}},
		{"positive: an EEXIST duplicate (rc 2, W14)", []row{{"rule4/dup-1", "ip -4 rule add pref 100 table 10", 2, 2, rt,
			[]string{"ip -4 rule add pref 100 table 10"}}},
			map[string]string{"-4 rule add pref 100 table 10": "rule4/dup-1"}},
		{"positive: an mrule add, its own section (W14)", []row{{"mrule/add", "ip mrule add table 10 pref 100", 0, 2, "", nil}},
			map[string]string{"mrule add table 10 pref 100": "mrule/add"}},
		{"corner: ru is rule (W14)", []row{{"rule4/ec-090", "ip ru add pref 7 table 10", 0, 2, rt, nil}},
			map[string]string{"rule add pref 7 table 10": "rule4/ec-090"}},
		{"negative: ip's invarg (rc 255) and the bare add (rc 1, W14)", []row{
			{"rule4/ng-001", "ip -4 rule add pref x", 255, 0, rt, nil},
			{"rule4/ec-001", "ip -4 rule add", 1, 0, rt, nil},
		}, map[string]string{}},
		{"negative: l3mdev with a table is rc 22 (W14)", []row{{"rulex/ir5-l3mdev-table-main", "ip rule add pref 100 table main l3mdev", 22, 0, rt, nil}},
			map[string]string{}},
		{"negative: mrule flush and rule show are no writes (W14)", []row{
			{"mrule/flush", "ip mrule flush", 0, 2, "", nil},
			{"rule4/sh-001", "ip rule show", 0, 2, rt, nil},
		}, map[string]string{}},
		{"negative: a list-form fibrule pre (W14)", []row{{"fibrule/t-001", "ip rule add pref 100 table 10", 0, 2, rt,
			[]string{`["ip rule del pref 100", [0, 2]]`}}}, map[string]string{}},
		{"negative: a signature a hand rule row has (W14)", []row{{"rule4/ec-091", "ip rule add pref 300 from 192.0.2.0/24 table 9", 0, 2, rt, nil}},
			map[string]string{}}, {"positive: an xfrm state add with an aead; the Name keeps the quotes (W16)", []row{{"xfrmobj/state-add-aead",
			`ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x101 aead "rfc4106(gcm(aes))" 0x0123456789abcdef0123456789abcdef01234567 128`, 0, 2, "", nil}},
			map[string]string{`xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x101 aead "rfc4106(gcm(aes))" 0x0123456789abcdef0123456789abcdef01234567 128`: "xfrmobj/state-add-aead"}},
		{"positive: a policy update on the policy its pre made (W16)", []row{{"xfrmobj/policy-update",
			"ip xfrm policy update src 10.0.0.0/24 dst 10.0.1.0/24 dir out priority 7", 0, 2, xfPol, nil}},
			map[string]string{"xfrm policy update src 10.0.0.0/24 dst 10.0.1.0/24 dir out priority 7": "xfrmobj/policy-update"}},
		{"positive: a duplicate SA add, the kernel's EEXIST (rc 2, W16)", []row{{"xfrmobj/err-state-dup", xfSA, 2, 2, xfSA, nil}},
			map[string]string{xfSA[len("ip "):]: "xfrmobj/err-state-dup"}},
		{"positive: an xfrmx lead row (W16)", []row{{"xfrmx/xw2-seq-hi-no-esn",
			`ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x140 replay-seq-hi 5 enc "cbc(aes)" 0x0123456789abcdef0123456789abcdef`, 0, 2, "", nil}},
			map[string]string{`xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x140 replay-seq-hi 5 enc "cbc(aes)" 0x0123456789abcdef0123456789abcdef`: "xfrmx/xw2-seq-hi-no-esn"}},
		{"negative: ip's refusal of an xfrm word (rc 255, W16)", []row{{"xfrmobj/err-flag",
			`ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x112 flag bogus enc "cbc(aes)" 0x0123456789abcdef0123456789abcdef`, 255, 0, "", nil}},
			map[string]string{}},
		{"negative: a signature a hand xfrm row has (W16)", []row{{"xfrmobj/state-del",
			"ip xfrm state delete src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100", 0, 2, xfSA, nil}},
			map[string]string{}},
		{"negative: allocspi and flush are no write verbs (W16)", []row{
			{"xfrmx/xw4-allocspi-min-eq-max", "ip xfrm state allocspi src 192.0.2.1 dst 192.0.2.2 proto esp min 0x300 max 0x300", 0, 2, "", nil},
			{"xfrmobj/flush", "ip xfrm state flush", 0, 2, xfSA, nil},
		}, map[string]string{}},
		{"boundary: deleteall is a write verb (W16)", []row{{"xfrmobj/deleteall", "ip xfrm state deleteall proto esp", 0, 6, xfSA, nil}},
			map[string]string{"xfrm state deleteall proto esp": "xfrmobj/deleteall"}},
		{"corner: an xfrm sub-object with no verb is no write (W16)", []row{{"xfrmobj/bare", "ip xfrm state", 0, 2, "", nil}},
			map[string]string{}},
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

// TestWrProto pins wrProto, the Proto a write row must carry: XFRM for
// the xfrm section (W16), none for the route family.
//
// go test -tags goip_write ./internal/goipparity/ -run TestWrProto
func TestWrProto(t *testing.T) {
	tests := []struct {
		description string
		name        string
		expected    string
	}{
		{"positive: an xfrm state add is XFRM", "xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100", ProtoXfrmCst},
		{"positive: an xfrm policy update is XFRM", "xfrm policy update src 10.0.0.0/24 dst 10.0.1.0/24 dir out", ProtoXfrmCst},
		{"negative: a route add carries none", "route add 198.51.100.0/24 dev d0", ""},
		{"negative: a link set carries none", "link set dev d0 mtu 1400", ""},
		{"boundary: deleteall with no filter is XFRM", "xfrm state deleteall", ProtoXfrmCst},
		{"corner: an option before the object", "-6 xfrm state add src 2001:db8::1 dst 2001:db8::2 proto esp spi 0x1", ProtoXfrmCst},
		{"corner: the route encap family's xfrm word is a route", "route add 198.51.100.0/24 encap xfrm if_id 1 dev d0", ""},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			c := withArgs([]Command{{Name: tc.name}})[0]
			if got := wrProto(&c); got != tc.expected {
				t.Errorf("wrProto(%q) = %q (section %q); expected %q", tc.name, got, c.Section(), tc.expected)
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
		{"positive: a W13 route4 row, the lookup and the write", "route4/bd-001", struct{ rc, floor int }{0, 4}},
		{"positive: a W13 route6 row", "route6/bd-001", struct{ rc, floor int }{0, 4}},
		{"positive: a W13 rtx lead (7.3.1)", "rtx/rt4-table-10-1000", struct{ rc, floor int }{0, 4}},
		{"positive: kwroute6's vrf row, two lookups", "kwroute6/ec-004", struct{ rc, floor int }{0, 6}},
		{"negative: a route duplicate is the kernel's EEXIST", "route4/dup-1", struct{ rc, floor int }{2, 4}},
		{"negative: a missing dev is the lookup's ENODEV (RT10)", "rtx/rt10-dev-missing", struct{ rc, floor int }{1, 2}},
		{"boundary: a route add with no dev sends no lookup", "route4/pw-006", struct{ rc, floor int }{0, 2}},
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

// TestWritesMatrixRows pins the W11-W15 rows
// (ws-breadth-status.md, W11-W15) to the corpus (U4): one row per wrSelect pick, on its corpus
// row's setup at its ip.pcap's record count, gated, and none of the writes
// those waves leave out.
//
// go test -tags goip_write ./internal/goipparity/ -run TestWritesMatrixRows
func TestWritesMatrixRows(t *testing.T) {
	// picks are the rows per family.
	picks := map[string]int{
		"addr4": 97, "addr6": 90, "linkadd": 101, "linkaddrx": 24, "linkattr": 12, "linkpd": 11, "linkprop": 13,
		"linkset": 109,
		// W12.
		"nbnhx": 23, "neigh4": 98, "neigh6": 100, "nh4": 45, "nh6": 46, "nhgrp": 43, "nhstats": 1, "v730nh": 1,
		// W13.
		"route4": 164, "route6": 126, "rtx": 34, "kwroute6": 1, "ioam6route": 1, "rplroute": 1, "mpls": 1,
		// W14: kwrule's one row is gw_kwrule_ec_001's already.
		"rule4": 171, "rule6": 170, "rulex": 32, "fibrule": 9, "mrule": 6,
	}
	// W15: the kselftest fib families through tolerated setups, fibrule's
	// list-form rows among them, and the fibx leads (wrPick's second pass).
	picks["fibrule"] += 8
	picks["fibt"], picks["fibnh"], picks["fibx"] = 77, 46, 7
	// W16: the xfrm writes, NETLINK_XFRM, after the genl rows.
	picks["xfrmobj"], picks["xfrmx"] = 24, 11
	const total = 457 + 357 + 328 + 388 + 138 + 35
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
	pick := wrPick(rows, rdNotSame(t), wrTaken())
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
			if !c.Implemented || !c.Write || c.Proto != wrProto(c) {
				t.Errorf("%s: Implemented %v, Write %v, Proto %q; expected a write goip runs, Proto %q", c.Slug,
					c.Implemented, c.Write, c.Proto, wrProto(c))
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
			"rtx/rt1-nh-508",                 // W13: ack then fail, ip's parse_nexthops bound (rc 1)
			"rtx/rt1-nh-507",                 // W13: a cmd past wrCmdMaxCst
			"rtx/rt2-via-253",                // W13: a cmd past wrCmdMaxCst
			"rtx/rt10-dev-missing",           // W13: the lookup's ENODEV (rc 1)
			"rtx/rt3-mx-window-31",           // W13: goip refuses, ip drops metrics past mxbuf
			"rtx/rt3-mx-congctl-long",        // W13: goip refuses, ip drops metrics past mxbuf
			"rtx/rt6-features-last",          // W13: ip refuses before sending (rc 255)
			"route6/rn1-016",                 // W13: a del of the route the setup made with expires
			"fibnh/ipv4_fcnal_runtime-024",   // W15: ip refuses before sending (rc 255)
			"fibx/fx2-idle-over",             // W15: ip refuses the timer (rc 255)
			"fibx/kf3-idle-on-mpath",         // W15: ip refuses the word (rc 255)
			"fibnh/basic-026",                // W15: flush is no write verb
			"fibnh/basic_res-021",            // W15: a bucket list, and rc 255
			"fibx/fx3-res-buckets-only",      // W15: an earlier wave's row has its signature
			"rulex/ir1-type-bogus",           // W14: ip refuses before sending (rc 255)
			"rulex/ir5-l3mdev-table-main",    // W14: ip's -EINVAL (rc 22)
			"rulex/ir4-to-v4-on-v6",          // W14: get_prefix's exit(1)
			"rulex/ir2-h",                    // W14: the usage (rc 255)
			"mrule/flush",                    // W14: flush is no write verb
			"kwrule/ec-001",                  // W14: gw_kwrule_ec_001 has its Name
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
	t.Run("corner: each row's section is link, addr, neigh, nexthop, route, rule, mrule or xfrm", func(t *testing.T) {
		sections := []string{"link", "addr", "neigh", "nexthop", "route", "rule", "mrule", wrXfrmCst}
		for i := range mine {
			c := &mine[i]
			if s := c.Section(); !slices.Contains(sections, s) {
				t.Errorf("%s: section %q", c.Slug, s)
			}
		}
	})
}
