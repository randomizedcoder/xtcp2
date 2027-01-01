//go:build goip_write

package goipparity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// The W10 rows (ws-breadth-status.md, W10, "reads first"): one matrix row
// per read the workbench corpus ran with rc 0 and netlink in its ip.pcap,
// whose goipcov-style signature no other row has, whose family's replay
// golden finds goip the same, and whose fixture the driver can build.
// They generalise W8's tunobj* pickers (commands_tunnelobj_test.go) to the
// fixtures the read families use: sysctls, the mroute holder, tcp
// connections, an SR HMAC key and seq loops.

// rdFamilies are the W10 families, each read from whichever corpus root
// holds it.
var rdFamilies = []string{
	"routeget4", "routeget6", "routegetx",
	"stats", "ntable", "netconf", "mroute", "mrule", "mptcp", "tcpm", "l2tp", "token",
	"addrlabel", "sr", "vrf", "xfrmobj", "linkprop", "nsid",
}

const (
	rdGoldenGlobCst = "../goip/testdata/ws-*.txt"
	rdSysctlCst     = "sysctl"
	rdMrtCst        = "mrt"
	rdTCPCst        = "tcp"
	rdHmacCst       = "hmac"
	rdProcSysCst    = "/proc/sys/"
	// rdLoopMaxCst bounds an expanded seq loop: vifs-32's 32 devices.
	rdLoopMaxCst = 32
)

// rdRow is the part of a W10 family's workbench row the W10 rows read:
// gwWsRow, plus the modules the row loaded.
type rdRow struct {
	gwWsRow
	Modules []string `json:"modules"`
	// strict refuses a list-form (tolerated) pre entry, as the picker did
	// before W15: the earlier waves' pick runs strict, so W15's tolerated
	// setups can't move a row already gated (wrPick).
	strict bool
}

// rdWriteWords are the words that make a command a write (or no read at
// all): W10 is reads.
var rdWriteWords = map[string]bool{
	"add": true, "del": true, "delete": true, "set": true, "setdefault": true, "flush": true,
	"replace": true, "change": true, "append": true, "prepend": true, "deleteall": true,
	"update": true, "allocspi": true, "monitor": true, "exec": true, "help": true,
	"save": true, "restore": true, "count": true,
}

// rdAliases are the object spellings whose Name would open a section of
// their own, and ip's canonical spelling of each.
var rdAliases = map[string]string{"tcpmetrics": "tcp_metrics"}

// rdProtos are the objects a non-rtnetlink protocol carries.
var rdProtos = map[string]string{
	"xfrm": ProtoXfrmCst, "mptcp": ProtoGenericCst, "l2tp": ProtoGenericCst,
	"tcp_metrics": ProtoGenericCst, "sr": ProtoGenericCst,
}

var (
	// rdMrtScriptRE is matrix_mroute.go's mrtScript, the step writing the
	// holder that xtcp2-nlcap mrt brings with it.
	rdMrtScriptRE = regexp.MustCompile(`^printf '%s\\n' 'import socket,struct,sys,time' .* > ` + rdMrtFileCst + `\.py$`)
	// rdMrtStartRE is mrtStart: the holder's arguments, between its script
	// and its ready file.
	rdMrtStartRE = regexp.MustCompile(`^rm -f ` + rdMrtFileCst + `\.ready; setsid python3 ` + rdMrtFileCst + `\.py ` +
		`([46] \d+ \S+(?: \S+)*?) ` + rdMrtFileCst + `\.ready </dev/null >/dev/null 2>&1 & ` +
		`for i in \$\(seq 50\); do \[ -e ` + rdMrtFileCst + `\.ready \] && exit 0; sleep 0\.1; done; exit 1$`)
	// rdLoopRE is a seq loop of ip steps on d$i.
	rdLoopRE = regexp.MustCompile(`^for i in \$\(seq (\d+) (\d+)\); do (.*) \|\| exit 1; done$`)
	// rdHmacRE is the sr family's key: the secret piped to ip sr hmac set.
	rdHmacRE = regexp.MustCompile(`^printf '([^'\\%]+)\\n' \| ip sr hmac set (\d+) (\S+)$`)
	// rdSysctlRE is a sysctl -w run of KEY=VALUE pairs.
	rdSysctlRE = regexp.MustCompile(`^sysctl -(?:qw|wq) ((?:\S+=\S+ ?)+)$`)
	// rdEchoRE is a /proc/sys write.
	rdEchoRE = regexp.MustCompile(`^echo (\S+) > /proc/sys/(\S+)$`)
	// rdSysctlReadRE is a sysctl read, `sysctl -q KEY`: it changes nothing,
	// so it is no Setup step (fibnh's nexthop_compat_mode check).
	rdSysctlReadRE = regexp.MustCompile(`^sysctl -q [a-z0-9_.]+$`)
	// rdTCPRE is matrix_tcpm.go's connections: one to each address, from
	// the source the kernel picks on lo.
	rdTCPRE = regexp.MustCompile(`^python3 -c 'import socket\nfor f,a in \(((?:\(socket\.AF_INET6?,"[0-9a-f.:]+"\),?)+)\):\n` +
		`    l=socket\.socket\(f\); l\.bind\(\(a,7000\)\); l\.listen\(1\)\n` +
		`    c=socket\.socket\(f\); c\.connect\(\(a,7000\)\); s,_=l\.accept\(\); c\.send\(b"x"\*1000\); s\.recv\(2000\); ` +
		`c\.close\(\); s\.close\(\); l\.close\(\)'$`)
	rdTCPPairRE = regexp.MustCompile(`\(socket\.AF_INET(6?),"([0-9a-f.:]+)"\)`)
	// rdQuotedAlgRE is a quoted xfrm algorithm: enc "cbc(aes)" is enc aes,
	// auth "hmac(sha1)" auth sha1, the kernel's compat names for them
	// (net/xfrm/xfrm_algo.c), since a driver step holds no quote.
	rdQuotedAlgRE = regexp.MustCompile(`"(?:cbc|hmac)\(([a-z0-9]+)\)"`)
)

// rdMrtFileCst is the mroute holder's files' stem, as a regexp: named for
// the namespace's inode, so each namespace has its own.
const rdMrtFileCst = `/run/nlcap-mrt\.\$\(readlink /proc/self/ns/net \| tr -dc 0-9\)`

// rdTCPSource4Cst is the source the kernel picks for a connection to a
// 127/8 address on lo: lo's primary address. An IPv6 one is from the
// address itself, the only one on lo that matches it.
const rdTCPSource4Cst = "127.0.0.1"

// rdRoot is the corpus root holding family.
func rdRoot(t *testing.T, family string) string {
	t.Helper()
	for _, root := range []string{gwWsDirCst, gwWsDir731Cst} {
		if st, err := os.Stat(filepath.Join(root, family)); err == nil && st.IsDir() {
			return root
		}
	}
	t.Fatalf("%s: in no corpus root", family)
	return ""
}

// rdLoad reads the families' rows, sorted by id, each with its ip.pcap
// record count as floor.
func rdLoad(t *testing.T, families []string) []rdRow {
	t.Helper()
	var rows []rdRow
	for _, fam := range families {
		dir := filepath.Join(rdRoot(t, fam), fam)
		ents, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			var r rdRow
			if err := json.Unmarshal([]byte(mustRead(t, filepath.Join(dir, e.Name(), "cmd.json"))), &r); err != nil {
				t.Fatalf("%s: %v", e.Name(), err)
			}
			r.floor = gwPcapRecords(t, filepath.Join(dir, e.Name(), "ip.pcap"))
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// rdNotSame is the set of row ids some replay golden lists: those goip does
// not replay the same.
func rdNotSame(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(rdGoldenGlobCst)
	if err != nil || len(files) == 0 {
		t.Fatalf("no replay goldens: %v", err)
	}
	out := map[string]bool{}
	for _, f := range files {
		for _, l := range strings.Split(mustRead(t, f), "\n") {
			w := strings.Fields(l)
			if len(w) < 2 || strings.HasPrefix(l, "#") || w[1] == "same" {
				continue
			}
			out[strings.TrimSuffix(w[0], "/ip")] = true
		}
	}
	for _, id := range rd740 {
		delete(out, id)
	}
	return out
}

// rd740 are the rows 7.4.0 runs another way than the ip that captured them,
// and goip with it: they stay in the matrix, whose ip is 7.4.0.
var rd740 = []string{"l2tp/show-filter", "l2tp/show-stats", "xfrm/ng-001", "xfrmobj/gre-key-filter", "xfrmobj/output-mark-0"}

// rdSetup is a row's modules and pre as Setup: a `modules` step first,
// then each pre entry's steps (rdEntry). A list-form entry, `[cmd, rcs]`,
// tolerates the exit codes rcs: its steps become the driver's `try` steps,
// its reads dropped (rdTry); a strict row refuses one. ok is false when an
// entry has no driver form,
// has another shape, tolerates an exit code outside rdTolRcs, or leaves a
// step the guest shell would split or mis-read (rdShellCharsCst).
func rdSetup(r *rdRow) (setup []string, ok bool) {
	if len(r.Modules) > 0 {
		setup = append(setup, tunobjModulesCst+" "+strings.Join(r.Modules, " "))
	}
	for _, p := range r.Pre {
		s, rcs, isList, ok := rdTolerated(p)
		if !ok || (isList && r.strict) {
			return nil, false
		}
		steps, ok := rdEntry(s)
		if !ok {
			return nil, false
		}
		if len(rcs) > 0 {
			for _, rc := range rcs {
				if !rdTolRcs[rc] {
					return nil, false
				}
			}
			steps = rdTry(steps)
		}
		setup = append(setup, steps...)
	}
	for _, s := range setup {
		if strings.ContainsAny(s, rdShellCharsCst) {
			return nil, false
		}
	}
	return setup, true
}

// rdShellCharsCst are the characters no Setup step may hold. The driver
// pastes each step into a guest shell command line (vmlib::run_out), so any
// of them would split it, quote it, expand it, pipe it or redirect it.
const rdShellCharsCst = ";\"'$`|&<>\\\n"

// rdTryCst is the driver's tolerated step form (internal/parityrun).
const rdTryCst = "try "

// rdTolRcs are the exit codes a tolerated entry may list: ip's own failure
// (1), the kernel's refusal (2) and invarg's (255), the kselftest rows'
// [1, 2, 255]. The driver's try can't tell them apart: xtcp2-nlcap topo
// exits 1 for any ip failure.
var rdTolRcs = map[int]bool{1: true, 2: true, 255: true}

// rdTolerated is one pre entry: a plain string, or the list form [cmd, rcs]
// (isList), whose cmd may exit with any of rcs. ok is false for any other
// shape: null, an object, a list of another length, a cmd that is not a
// non-empty string, or rcs that are not exit codes.
func rdTolerated(raw json.RawMessage) (cmd string, rcs []int, isList, ok bool) {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", nil, false, false
	}
	if json.Unmarshal(raw, &cmd) == nil {
		return cmd, nil, false, true
	}
	var l []json.RawMessage
	if json.Unmarshal(raw, &l) != nil || len(l) != 2 {
		return "", nil, false, false
	}
	if json.Unmarshal(l[0], &cmd) != nil || cmd == "" || json.Unmarshal(l[1], &rcs) != nil || rcs == nil {
		return "", nil, false, false
	}
	for _, rc := range rcs {
		if rc < 0 || rc > 255 {
			return "", nil, false, false
		}
	}
	return cmd, rcs, true, true
}

// rdReadVerbs are the verbs whose step a tolerated entry drops: a read
// changes nothing, so running it costs a round trip for no state. A word
// that is also a prefix of an rdWriteVerbs verb (`s`: set, save or show by
// object) is kept: running a read is harmless, skipping a write is not.
var (
	rdReadVerbs  = []string{"show", "list", "lst", "get", "help", "bucket"}
	rdWriteVerbs = []string{"add", "append", "change", "chg", "replace", "prepend", "delete", "del", "set",
		"flush", "save", "restore", "test"}
)

// rdReadStep is whether an ip Setup step reads only: an object, then a verb
// that is a prefix of a read verb and of no write verb.
func rdReadStep(step string) bool {
	f := strings.Fields(step)
	f = f[ipObjectIndex(f):]
	if len(f) < 2 || ipObject(f[0]) == "" {
		return false
	}
	prefixOf := func(verbs []string) bool {
		return slices.ContainsFunc(verbs, func(v string) bool { return strings.HasPrefix(v, f[1]) })
	}
	return prefixOf(rdReadVerbs) && !prefixOf(rdWriteVerbs)
}

// rdTry is a tolerated entry's steps as try steps, its reads dropped.
func rdTry(steps []string) []string {
	out := make([]string, 0, len(steps))
	for _, s := range steps {
		if !rdReadStep(s) {
			out = append(out, rdTryCst+s)
		}
	}
	return out
}

// rdEntry is one pre entry's Setup steps: the mroute holder as mrt, a seq
// loop expanded, the SR key as hmac, or else each " && " step (rdStep).
func rdEntry(s string) ([]string, bool) {
	switch {
	case rdMrtScriptRE.MatchString(s):
		return nil, true
	case rdMrtStartRE.MatchString(s):
		return []string{rdMrtCst + " " + rdMrtStartRE.FindStringSubmatch(s)[1]}, true
	}
	if m := rdHmacRE.FindStringSubmatch(s); m != nil {
		return []string{rdHmacCst + " " + m[2] + " " + m[3] + " " + m[1]}, true
	}
	if m := rdLoopRE.FindStringSubmatch(s); m != nil {
		lo, errLo := strconv.Atoi(m[1])
		hi, errHi := strconv.Atoi(m[2])
		if errLo != nil || errHi != nil || lo > hi || hi-lo+1 > rdLoopMaxCst {
			return nil, false
		}
		var out []string
		for i := lo; i <= hi; i++ {
			steps, ok := rdSteps(strings.ReplaceAll(m[3], "$i", strconv.Itoa(i)))
			if !ok {
				return nil, false
			}
			out = append(out, steps...)
		}
		return out, true
	}
	return rdSteps(s)
}

// rdSteps is a " && " chain's steps.
func rdSteps(s string) ([]string, bool) {
	var out []string
	for _, step := range strings.Split(s, gwStepSepCst) {
		steps, ok := rdStep(strings.TrimSpace(step))
		if !ok {
			return nil, false
		}
		out = append(out, steps...)
	}
	return out, true
}

// rdStep is one shell step's Setup steps: an ip step without its ip (a
// quoted xfrm algorithm as its compat name), a sysctl or /proc/sys write
// as sysctl KEY VALUE, or the tcp connections as tcp SERVER CLIENT.
func rdStep(s string) ([]string, bool) {
	if rest, ok := strings.CutPrefix(s, gwIPPrefixCst); ok {
		return []string{rdQuotedAlgRE.ReplaceAllString(rest, "$1")}, true
	}
	if m := rdSysctlRE.FindStringSubmatch(s); m != nil {
		var out []string
		for _, kv := range strings.Fields(m[1]) {
			k, v, _ := strings.Cut(kv, "=")
			out = append(out, rdSysctlCst+" "+k+" "+v)
		}
		return out, true
	}
	if rdSysctlReadRE.MatchString(s) {
		return nil, true
	}
	if m := rdEchoRE.FindStringSubmatch(s); m != nil {
		return []string{rdSysctlCst + " " + strings.ReplaceAll(m[2], "/", ".") + " " + m[1]}, true
	}
	if m := rdTCPRE.FindStringSubmatch(s); m != nil {
		var out []string
		for _, p := range rdTCPPairRE.FindAllStringSubmatch(m[1], -1) {
			src := rdTCPSource4Cst
			if p[1] == "6" {
				src = p[2]
			}
			out = append(out, rdTCPCst+" "+p[2]+" "+src)
		}
		return out, true
	}
	return nil, false
}

// rdName is a workbench cmd as a W10 row's Name: without its leading ip,
// an alias object respelled. ok is false for a cmd that is not ip's.
func rdName(cmd string) (string, bool) {
	rest, found := strings.CutPrefix(cmd, gwIPPrefixCst)
	if !found {
		return "", false
	}
	f := strings.Fields(rest)
	for i, w := range f {
		if strings.HasPrefix(w, "-") {
			continue
		}
		if canon, ok := rdAliases[w]; ok {
			f[i] = canon
		}
		break
	}
	return strings.Join(f, " "), true
}

// rdSignature is what two commands share when one covers the other, as
// goipcov's signature has it: the options as a set, then the object and
// the words after it, show, list and lst as show and every word with a
// digit in it (a value) as #.
func rdSignature(args []string) string {
	var opts, words []string
	for _, a := range args {
		if len(words) == 0 && strings.HasPrefix(a, "-") {
			opts = append(opts, "-"+strings.TrimLeft(a, "-"))
			continue
		}
		switch {
		case len(words) == 0:
			if canon, ok := rdAliases[a]; ok {
				a = canon
			}
		case len(words) == 1 && a != "" && (isPrefix(a, "show") || isPrefix(a, "list") || isPrefix(a, "lst")):
			a = "show"
		case strings.ContainsAny(a, "0123456789"):
			a = "#"
		}
		words = append(words, a)
	}
	sort.Strings(opts)
	return strings.Join(opts, " ") + " | " + strings.Join(words, " ")
}

// isPrefix is whether a is a prefix of word, as ip's matches() takes it.
func isPrefix(a, word string) bool {
	return strings.HasPrefix(word, a)
}

// rdKeep is whether a row can be a W10 row: rc 0, netlink in its ip.pcap,
// a read the VM runs as it stands (not -batch, nothing the shell
// expanded), not -p, which W10 refused (numx has those), replayed the same, with a Setup.
func rdKeep(r *rdRow, notSame map[string]bool) bool {
	if r.Result.RC != 0 || r.floor < 1 || strings.Contains(r.Cmd, "$") || notSame[r.ID] {
		return false
	}
	for _, w := range strings.Fields(r.Cmd) {
		if w == "-batch" || w == "-p" || rdWriteWords[w] {
			return false
		}
	}
	_, ok := rdSetup(r)
	return ok
}

// rdBetter is whether a beats b for one signature: more records (the
// richer output), then the lower id.
func rdBetter(a, b *rdRow) bool {
	if a.floor != b.floor {
		return a.floor > b.floor
	}
	return a.ID < b.ID
}

// rdSelect is the W10 rows: for each signature no row in taken has, the
// best kept row, as its Name and id. taken holds the other rows' Names and
// signatures.
func rdSelect(rows []rdRow, notSame, taken map[string]bool) map[string]string {
	best := map[string]*rdRow{}
	for i := range rows {
		r := &rows[i]
		name, ok := rdName(r.Cmd)
		if !ok || taken[name] || !rdKeep(r, notSame) {
			continue
		}
		sig := rdSignature(strings.Fields(name))
		if taken[sig] {
			continue
		}
		if b, dup := best[sig]; !dup || rdBetter(r, b) {
			best[sig] = r
		}
	}
	out := make(map[string]string, len(best))
	for _, r := range best {
		name, _ := rdName(r.Cmd)
		out[name] = r.ID
	}
	return out
}

// rdSlugPrefixCst begins every W10 row's slug, apart from the GW rows'
// gw_, whose per-family harnesses (runGwMatrix) own every gw_ slug of
// their families, linkprop's among them.
const rdSlugPrefixCst = "rd_"

// rdSlug is a workbench id's W10 slug: rd_, then the id with its / and - as
// _.
func rdSlug(id string) string {
	return rdSlugPrefixCst + strings.TrimPrefix(gwSlug(id), gwSlugPrefixCst)
}

// rdCorpusDir is the workbench row directory a W10 slug names.
func rdCorpusDir(t *testing.T, slug string) string {
	t.Helper()
	for _, fam := range rdFamilies {
		if !strings.HasPrefix(slug, rdSlug(fam)+"_") {
			continue
		}
		dir := filepath.Join(rdRoot(t, fam), fam)
		ents, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			if rdSlug(fam+"/"+e.Name()) == slug {
				return filepath.Join(dir, e.Name())
			}
		}
	}
	t.Fatalf("%s: no workbench row", slug)
	return ""
}

// rdMine is whether a row is a W10 row.
func rdMine(slug string) bool {
	return strings.HasPrefix(slug, rdSlugPrefixCst)
}

// rdTaken is every non-W10 row's Name and signature.
func rdTaken() map[string]bool {
	taken := map[string]bool{}
	cmds := Commands()
	for i := range cmds {
		c := &cmds[i]
		if rdMine(c.Slug) {
			continue
		}
		taken[c.Name] = true
		taken[rdSignature(c.Argv("dev0"))] = true
	}
	return taken
}

// rdProto is a W10 row's Proto, from its object.
func rdProto(name string) string {
	for _, w := range strings.Fields(name) {
		if !strings.HasPrefix(w, "-") {
			return rdProtos[w]
		}
	}
	return ""
}

// TestRdDump writes the W10 picks as commands.go rows and their Setup
// variables to $W10_DUMP's files, for regenerating the blocks after a
// corpus change: NAME.rows, NAME.genl and NAME.xfrm, the route, genl and
// XFRM rows, and NAME.vars.
func TestRdDump(t *testing.T) {
	out := os.Getenv("W10_DUMP")
	if out == "" {
		t.Skip("W10_DUMP unset")
	}
	rows := rdLoad(t, rdFamilies)
	byID := map[string]*rdRow{}
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
	}
	pick := rdSelect(rows, rdNotSame(t), rdTaken())
	ids := make([]string, 0, len(pick))
	for _, id := range pick {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var varsOut strings.Builder
	rowsOut := map[string]*strings.Builder{"": {}, ProtoGenericCst: {}, ProtoXfrmCst: {}}
	vars := map[string]string{}
	seen := map[string]int{}
	for _, id := range ids {
		r := byID[id]
		name, _ := rdName(r.Cmd)
		s, _ := rdSetup(r)
		fam, _, _ := strings.Cut(id, "/")
		fam = strings.TrimRight(fam, "0123456789")
		v := ""
		if len(s) > 0 {
			key := strings.Join(s, "\x00")
			if v = vars[key]; v == "" {
				seen[fam]++
				v = "rd" + strings.ToUpper(fam[:1]) + fam[1:] + "Setup"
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
		fmt.Fprintf(b, "\t{Name: %q, Slug: %q, Floor: 1, Implemented: true", name, rdSlug(id))
		switch proto {
		case ProtoGenericCst:
			fmt.Fprintf(b, ", Proto: ProtoGenericCst")
		case ProtoXfrmCst:
			fmt.Fprintf(b, ", Proto: ProtoXfrmCst")
		}
		if v != "" {
			fmt.Fprintf(b, ", Setup: %s", v)
		}
		fmt.Fprintf(b, "},\n")
	}
	// The files go under $W10_DUMP's directory, opened as a root, so a
	// stem holding ".." cannot write outside it.
	root, err := os.OpenRoot(filepath.Dir(out))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	stem := filepath.Base(out)
	for proto, ext := range map[string]string{"": ".rows", ProtoGenericCst: ".genl", ProtoXfrmCst: ".xfrm"} {
		if err := root.WriteFile(stem+ext, []byte(rowsOut[proto].String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := root.WriteFile(stem+".vars", []byte(varsOut.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d picks, %d setups", len(pick), len(vars))
}

// TestRdSetup pins rdSetup, which decides which workbench reads can be
// matrix rows, and on what.
//
// go test -tags goip_write ./internal/goipparity/ -run TestRdSetup
func TestRdSetup(t *testing.T) {
	type result struct {
		setup []string
		ok    bool
	}
	const (
		mrtFile   = `/run/nlcap-mrt.$(readlink /proc/self/ns/net | tr -dc 0-9)`
		mrtScript = `printf '%s\n' 'import socket,struct,sys,time' 'time.sleep(60)' > ` + mrtFile + `.py`
		mrtStart  = `rm -f ` + mrtFile + `.ready; setsid python3 ` + mrtFile + `.py 4 0 d0,d1,d2 ` +
			`10.0.0.1/239.1.1.1/0/1+2 10.0.0.2/239.1.1.2/1/2 ` + mrtFile + `.ready </dev/null >/dev/null 2>&1 & ` +
			`for i in $(seq 50); do [ -e ` + mrtFile + `.ready ] && exit 0; sleep 0.1; done; exit 1`
		loop = `for i in $(seq 0 2); do ip link add d$i type dummy && ip link set d$i up || exit 1; done`
		tcp  = "python3 -c 'import socket\nfor f,a in ((socket.AF_INET,\"127.0.0.2\"),(socket.AF_INET6,\"::2\")):\n" +
			"    l=socket.socket(f); l.bind((a,7000)); l.listen(1)\n" +
			"    c=socket.socket(f); c.connect((a,7000)); s,_=l.accept(); c.send(b\"x\"*1000); s.recv(2000); " +
			"c.close(); s.close(); l.close()'"
		peer = `peer() { unshare -n sleep 120 >/dev/null 2>&1 & x=$!; }; peer a; ip netns set $(cat /tmp/a) 7`
	)
	loopSteps := func(n int) []string {
		out := make([]string, 0, 2*n)
		for i := range n {
			out = append(out, "link add d"+strconv.Itoa(i)+" type dummy", "link set d"+strconv.Itoa(i)+" up")
		}
		return out
	}
	tests := []struct {
		description string
		modules     []string
		pre         []string
		expected    result
	}{
		{"positive: ip steps split, modules first", []string{"bonding", "mpls_router"},
			[]string{"ip link add d0 type dummy && ip link set d0 up"},
			result{[]string{"modules bonding mpls_router", "link add d0 type dummy", "link set d0 up"}, true}},
		{"positive: a /proc/sys write becomes sysctl", nil, []string{"echo 1 > /proc/sys/net/mpls/conf/d0/input"},
			result{[]string{"sysctl net.mpls.conf.d0.input 1"}, true}},
		{"positive: a sysctl run of two pairs becomes two steps", nil,
			[]string{"sysctl -qw net.ipv4.conf.d0.forwarding=1 net.ipv4.conf.d0.rp_filter=1"},
			result{[]string{"sysctl net.ipv4.conf.d0.forwarding 1", "sysctl net.ipv4.conf.d0.rp_filter 1"}, true}},
		{"positive: the mroute holder becomes mrt, its script dropped", nil, []string{mrtScript, mrtStart},
			result{[]string{"mrt 4 0 d0,d1,d2 10.0.0.1/239.1.1.1/0/1+2 10.0.0.2/239.1.1.2/1/2"}, true}},
		{"positive: tcp connections, from lo's primary address on IPv4", nil, []string{tcp},
			result{[]string{"tcp 127.0.0.2 127.0.0.1", "tcp ::2 ::2"}, true}},
		{"positive: the SR key's pipe becomes hmac", nil, []string{`printf 'secret1\n' | ip sr hmac set 1 sha1`},
			result{[]string{"hmac 1 sha1 secret1"}, true}},
		{"positive: quoted algorithms become their compat names", nil,
			[]string{`ip xfrm state add proto esp spi 0x100 enc "cbc(aes)" 0x01 auth "hmac(sha1)" 0x02`},
			result{[]string{"xfrm state add proto esp spi 0x100 enc aes 0x01 auth sha1 0x02"}, true}},
		{"positive: a seq loop expands", nil, []string{loop}, result{loopSteps(3), true}},
		{"negative: an unknown shell step", nil, []string{"sleep 5"}, result{nil, false}},
		{"negative: the nsid peer function", nil, []string{peer}, result{nil, false}},
		{"negative: an unknown step inside a chain", nil, []string{"ip link add d0 type dummy && true"}, result{nil, false}},
		{"negative: a quoted algorithm of another mode", nil, []string{`ip xfrm state add enc "ecb(aes)" 0x01`},
			result{nil, false}},
		{"boundary: no pre", nil, nil, result{nil, true}},
		{"boundary: no pre, modules alone", []string{"vrf"}, nil, result{[]string{"modules vrf"}, true}},
		{"boundary: a 32-device loop", nil, []string{strings.Replace(loop, "seq 0 2", "seq 0 31", 1)},
			result{loopSteps(32), true}},
		{"boundary: a 33-device loop is refused", nil, []string{strings.Replace(loop, "seq 0 2", "seq 0 32", 1)},
			result{nil, false}},
		{"corner: a step with ; is refused (the driver's step separator)", nil, []string{"ip link add d0 type dummy; true"},
			result{nil, false}},
		{"corner: a loop counting down is refused", nil, []string{strings.Replace(loop, "seq 0 2", "seq 2 0", 1)},
			result{nil, false}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r := rdRow{Modules: tt.modules}
			for _, p := range tt.pre {
				r.Pre = append(r.Pre, mustJSON(p))
			}
			s, ok := rdSetup(&r)
			if ok != tt.expected.ok || !slices.Equal(s, tt.expected.setup) {
				t.Errorf("rdSetup = %q, %v; expected %q, %v", s, ok, tt.expected.setup, tt.expected.ok)
			}
		})
	}
	// W15: the list-form (tolerated) entries, each pre entry raw JSON.
	tolerated := []struct {
		description string
		pre         []string
		strict      bool
		expected    result
	}{
		{"positive: a tolerated ip step (it was refused before W15)", []string{`["ip li del veth1",[1,2,255]]`}, false,
			result{[]string{"try li del veth1"}, true}},
		{"positive: a tolerated kernel refusal alone", []string{`["ip link add d0 type dummy",[2]]`}, false,
			result{[]string{"try link add d0 type dummy"}, true}},
		{"positive: a tolerated sysctl", []string{`["sysctl -qw net.ipv4.ip_forward=1",[1,2,255]]`}, false,
			result{[]string{"try sysctl net.ipv4.ip_forward 1"}, true}},
		{"positive: a tolerated && chain", []string{`["ip a add 192.0.2.1/24 dev d0 && ip l set d0 up",[1]]`}, false,
			result{[]string{"try a add 192.0.2.1/24 dev d0", "try l set d0 up"}, true}},
		{"positive: plain and list form mixed", []string{`"ip link add d0 type dummy"`, `["ip li del v1",[1]]`}, false,
			result{[]string{"link add d0 type dummy", "try li del v1"}, true}},
		{"negative: rcs outside {1,2,255}", []string{`["ip li del v1",[3]]`}, false, result{nil, false}},
		{"negative: rcs holding 0", []string{`["ip li del v1",[0,1]]`}, false, result{nil, false}},
		{"negative: a one-element list", []string{`["ip li del v1"]`}, false, result{nil, false}},
		{"negative: a command that isn't a string", []string{`[1,[1]]`}, false, result{nil, false}},
		{"negative: an object entry", []string{`{"cmd":"ip li del v1"}`}, false, result{nil, false}},
		{"negative: a tolerated step with no driver form", []string{`["echo x > /tmp/f",[1]]`}, false, result{nil, false}},
		{"negative: a tolerated step with ;", []string{`["ip li del v1; ip li del v2",[1]]`}, false, result{nil, false}},
		{"negative: a strict row (the earlier waves' pick) refuses the list form", []string{`["ip li del v1",[1,2,255]]`}, true,
			result{nil, false}},
		{"boundary: empty rcs is a plain step", []string{`["ip li del v1",[]]`}, false, result{[]string{"li del v1"}, true}},
		{"boundary: rcs exactly {1,2,255}", []string{`["ip ro flush 198.51.100.0/24",[1,2,255]]`}, false,
			result{[]string{"try ro flush 198.51.100.0/24"}, true}},
		{"boundary: a strict row takes a plain entry", []string{`"ip link add d0 type dummy"`}, true,
			result{[]string{"link add d0 type dummy"}, true}},
		{"corner: a tolerated route get is dropped", []string{`["ip -6 route get 2001:db8:1::2 oif lo",[1,2,255]]`}, false,
			result{nil, true}},
		{"corner: a tolerated help is dropped", []string{`["ip nexthop help",[1,2,255]]`}, false, result{nil, true}},
		{"corner: a tolerated show is dropped", []string{`["ip -6 ro show table 100",[1]]`}, false, result{nil, true}},
		{"corner: a tolerated ls and a bucket list are dropped", []string{`["ip ro ls vrf red && ip nexthop bucket list id 111",[1]]`},
			false, result{nil, true}},
		{"corner: a tolerated s is kept: link's s is set", []string{`["ip li s v1 up",[1]]`}, false,
			result{[]string{"try li s v1 up"}, true}},
		{"corner: the bare sysctl read is dropped, plain", []string{`"sysctl -q net.ipv4.nexthop_compat_mode"`}, false,
			result{nil, true}},
		{"corner: the bare sysctl read is dropped, tolerated", []string{`["sysctl -q net.ipv4.nexthop_compat_mode",[1]]`}, false,
			result{nil, true}},
		{"corner: a tolerated seq loop", []string{`["for i in $(seq 1 2); do ip li del v$i || exit 1; done",[1]]`}, false,
			result{[]string{"try li del v1", "try li del v2"}, true}},
	}
	for _, tt := range tolerated {
		t.Run(tt.description, func(t *testing.T) {
			r := rdRow{strict: tt.strict}
			for _, p := range tt.pre {
				r.Pre = append(r.Pre, json.RawMessage(p))
			}
			s, ok := rdSetup(&r)
			if ok != tt.expected.ok || !slices.Equal(s, tt.expected.setup) {
				t.Errorf("rdSetup = %q, %v; expected %q, %v", s, ok, tt.expected.setup, tt.expected.ok)
			}
		})
	}
}

// TestRdSetupShellChars pins that rdSetup refuses a step holding any of
// rdShellCharsCst, plain or tolerated, so no row can put shell syntax on
// the guest's command line.
//
// go test -tags goip_write ./internal/goipparity/ -run TestRdSetupShellChars
func TestRdSetupShellChars(t *testing.T) {
	tests := []struct {
		description string
		pre         string // one pre entry, raw JSON
		expected    bool   // rdSetup's ok
	}{
		{"positive: a plain step with none", `"ip link add d0 type dummy"`, true},
		{"positive: a tolerated step with none", `["ip li del v1",[1]]`, true},
		{"positive: an && chain is split before the check", `"ip link add d0 type dummy && ip link set d0 up"`, true},
		{"negative: a semicolon", `"ip link add d0 type dummy; reboot"`, false},
		{"negative: a double quote", `"ip link add d0 alias \"x\" type dummy"`, false},
		{"negative: a single quote", `"ip link add d0 alias 'x' type dummy"`, false},
		{"negative: a dollar", `"ip link add $DEV type dummy"`, false},
		{"negative: a backquote", "\"ip link add `id -u` type dummy\"", false},
		{"negative: a pipe", `"ip link show | sh"`, false},
		{"negative: a background &", `"ip link add d0 type dummy & reboot"`, false},
		{"negative: a redirect out", `"ip link add d0 type dummy > /etc/x"`, false},
		{"negative: a redirect in", `"ip -batch < /etc/x"`, false},
		{"negative: a backslash", `"ip link add d0\\ x type dummy"`, false},
		{"negative: a tolerated backquote", "[\"ip li del `id -u`\",[1]]", false},
		{"negative: a tolerated pipe", `["ip li del v1 | sh",[1,2,255]]`, false},
		{"boundary: an empty step", `""`, false},
		{"corner: || after a step is not an && chain", `"ip li del v1 || true"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r := rdRow{Pre: []json.RawMessage{json.RawMessage(tt.pre)}}
			if s, ok := rdSetup(&r); ok != tt.expected {
				t.Errorf("rdSetup(%s) = %q, %v; expected ok %v", tt.pre, s, ok, tt.expected)
			}
		})
	}
}

// TestRdTolerated pins rdTolerated: a pre entry's plain and list forms.
//
// go test -tags goip_write ./internal/goipparity/ -run TestRdTolerated
func TestRdTolerated(t *testing.T) {
	type result struct {
		cmd    string
		rcs    []int
		isList bool
		ok     bool
	}
	tests := []struct {
		description string
		raw         string
		expected    result
	}{
		{"positive: a plain string", `"ip li add d0 type dummy"`, result{"ip li add d0 type dummy", nil, false, true}},
		{"positive: the list form", `["ip li del v1",[1,2,255]]`, result{"ip li del v1", []int{1, 2, 255}, true, true}},
		{"negative: three elements", `["ip x",[1],"y"]`, result{}},
		{"negative: rcs not a list", `["ip x",1]`, result{}},
		{"negative: an rc out of range", `["ip x",[256]]`, result{}},
		{"negative: a negative rc", `["ip x",[-1]]`, result{}},
		{"negative: an object", `{"cmd":"ip x"}`, result{}},
		{"boundary: an empty list", `[]`, result{}},
		{"boundary: rcs [1] only", `["ip x",[1]]`, result{"ip x", []int{1}, true, true}},
		{"boundary: rcs [255], the largest", `["ip x",[255]]`, result{"ip x", []int{255}, true, true}},
		{"corner: null", `null`, result{}},
		{"corner: an empty command", `["",[1]]`, result{}},
		{"corner: rcs null", `["ip x",null]`, result{}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			cmd, rcs, isList, ok := rdTolerated(json.RawMessage(tt.raw))
			got := result{cmd, rcs, isList, ok}
			if got.cmd != tt.expected.cmd || !slices.Equal(got.rcs, tt.expected.rcs) || got.isList != tt.expected.isList ||
				got.ok != tt.expected.ok {
				t.Errorf("rdTolerated(%s) = %+v, expected %+v", tt.raw, got, tt.expected)
			}
		})
	}
}

// TestRdSelect pins rdSelect over synthetic rows.
//
// go test -tags goip_write ./internal/goipparity/ -run TestRdSelect
func TestRdSelect(t *testing.T) {
	type row struct {
		id, cmd   string
		rc, floor int
	}
	mk := func(rows []row) []rdRow {
		out := make([]rdRow, len(rows))
		for i, r := range rows {
			out[i].ID, out[i].Cmd, out[i].Result.RC, out[i].floor = r.id, r.cmd, r.rc, r.floor
		}
		return out
	}
	notSame := map[string]bool{"vrf/pids": true}
	taken := map[string]bool{"-M route show": true, rdSignature(strings.Fields("mroute show iif v0")): true}
	tests := []struct {
		description string
		rows        []row
		expected    map[string]string
	}{
		{"positive: a same, rc 0, netlink read", []row{{"ntable/show", "ip ntable show", 0, 6}},
			map[string]string{"ntable show": "ntable/show"}},
		{"positive: an alias object is respelled", []row{{"tcpm/alias", "ip tcpmetrics show", 0, 4}},
			map[string]string{"tcp_metrics show": "tcpm/alias"}},
		{"negative: listed in a replay golden", []row{{"vrf/pids", "ip vrf pids red", 0, 2}}, map[string]string{}},
		{"negative: rc != 0", []row{{"ntable/ng-1", "ip ntable show name", 255, 0}}, map[string]string{}},
		{"negative: an empty pcap (ioctl-only)", []row{{"x/ec-1", "ip tunnel show gre1", 0, 0}}, map[string]string{}},
		{"negative: -p", []row{{"x/ec-2", "ip -p route get 192.0.2.1", 0, 4}}, map[string]string{}},
		{"negative: -batch", []row{{"x/ec-3", "ip -batch b.txt", 0, 13}}, map[string]string{}},
		{"negative: a shell-expanded cmd", []row{{"x/ec-4", "ip netns list-id nsid $n", 0, 2}}, map[string]string{}},
		{"negative: a write", []row{{"xfrmobj/setdefault", "ip xfrm policy setdefault in block", 0, 2}},
			map[string]string{}},
		{"negative: a Name another row has", []row{{"mpls/show", "ip -M route show", 0, 5}}, map[string]string{}},
		{"negative: a signature another row has", []row{{"mroute/iif", "ip mroute show iif d0", 0, 6}},
			map[string]string{}},
		{"boundary: one record counts as netlink", []row{{"x/ec-5", "ip addrlabel list", 0, 1}},
			map[string]string{"addrlabel list": "x/ec-5"}},
		{"boundary: no rows", nil, map[string]string{}},
		{"corner: one signature, the most records win", []row{
			{"mroute/empty", "ip mroute show from 10.0.0.9", 0, 2}, {"mroute/from", "ip mroute show from 10.0.0.2", 0, 6},
		}, map[string]string{"mroute show from 10.0.0.2": "mroute/from"}},
		{"corner: one signature, a tie goes to the lowest id", []row{
			{"routeget4/pw-002", "ip route get 192.0.2.9 tos 0x10", 0, 4}, {"routeget4/ec-001", "ip route get 192.0.2.1 tos 0x20", 0, 4},
		}, map[string]string{"route get 192.0.2.1 tos 0x20": "routeget4/ec-001"}},
		{"corner: show and list are one signature", []row{
			{"a/1", "ip token list", 0, 5}, {"a/2", "ip token show", 0, 5},
		}, map[string]string{"token list": "a/1"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got := rdSelect(mk(tt.rows), notSame, taken)
			if len(got) != len(tt.expected) {
				t.Fatalf("rdSelect = %v; expected %v", got, tt.expected)
			}
			for name, id := range tt.expected {
				if got[name] != id {
					t.Errorf("rdSelect[%q] = %q; expected %q (all: %v)", name, got[name], id, got)
				}
			}
		})
	}
}

// TestReadsMatrixRows pins the W10 rows (ws-breadth-status.md, W10) to the
// corpus: one row per rdSelect pick, on its corpus row's setup, and none
// of the reads W10 leaves out.
//
// go test -tags goip_write ./internal/goipparity/ -run TestReadsMatrixRows
func TestReadsMatrixRows(t *testing.T) {
	// picks are the rows per family.
	picks := map[string]int{
		"addrlabel": 2, "l2tp": 2, "linkprop": 5, "mptcp": 6, "mroute": 12, "mrule": 2, "netconf": 13,
		"ntable": 11, "routeget4": 73, "routeget6": 70, "routegetx": 11, "sr": 3, "stats": 48, "tcpm": 4,
		"token": 3, "vrf": 3, "xfrmobj": 5,
	}
	const total = 273
	all := Commands()
	var mine []Command
	index := map[string]int{}
	for i := range all {
		c := &all[i]
		index[c.Slug] = i
		if rdMine(c.Slug) {
			mine = append(mine, *c)
		}
	}
	rows := rdLoad(t, rdFamilies)
	corpus := map[string]*rdRow{}
	for i := range rows {
		corpus[rdSlug(rows[i].ID)] = &rows[i]
	}
	pick := rdSelect(rows, rdNotSame(t), rdTaken())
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
			if c, ok := bySlug[rdSlug(id)]; !ok || c.Name != name {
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
	t.Run("positive: each row's setup, protocol and kind are its corpus row's", func(t *testing.T) {
		for i := range mine {
			c := &mine[i]
			r, ok := corpus[c.Slug]
			if !ok {
				t.Errorf("%s: no corpus row", c.Slug)
				continue
			}
			want, ok := rdSetup(r)
			if !ok || !slices.Equal(c.Setup, want) {
				t.Errorf("%s: Setup %q; expected %q", c.Slug, c.Setup, want)
			}
			if !c.Implemented || c.Write || c.Proto != rdProto(c.Name) {
				t.Errorf("%s: Implemented %v, Write %v, Proto %q; expected a %q read goip runs", c.Slug,
					c.Implemented, c.Write, c.Proto, rdProto(c.Name))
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
				t.Errorf("%s (%s): not gated", c.Slug, c.Name)
			}
		}
	})
	t.Run("negative: the reads W10 leaves out have no row", func(t *testing.T) {
		for _, id := range []string{
			"nsid/list-target", "nsid/json-list-target", "nsid/list-target-nsid", // a peer's nsid
			"xfrmobj/setdefault", // a write
		} {
			if _, ok := index[rdSlug(id)]; ok {
				t.Errorf("%s: a row", id)
			}
		}
		for i := range mine {
			c := &mine[i]
			if slices.Contains(c.Args, "-p") || slices.Contains(c.Args, "-batch") {
				t.Errorf("%s: %q", c.Slug, c.Name)
			}
		}
	})
	t.Run("boundary: 1 <= Floor <= the corpus ip.pcap's records", func(t *testing.T) {
		for i := range mine {
			c := &mine[i]
			if r := corpus[c.Slug]; r != nil && (c.Floor < 1 || c.Floor > r.floor) {
				t.Errorf("%s: Floor %d; expected 1..%d", c.Slug, c.Floor, r.floor)
			}
		}
	})
	t.Run("corner: a row loading mpls_router comes after the MPLS route rows", func(t *testing.T) {
		last := index["mpls_route_get_as"]
		for i := range mine {
			c := &mine[i]
			if len(c.Setup) > 0 && strings.Contains(c.Setup[0], "mpls_router") && index[c.Slug] <= last {
				t.Errorf("%s: at %d, before mpls_route_get_as at %d", c.Slug, index[c.Slug], last)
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
	t.Run("corner: each row's section is one the table had", func(t *testing.T) {
		known := map[string]bool{}
		for i := range all {
			c := &all[i]
			if !rdMine(c.Slug) {
				known[c.Section()] = true
			}
		}
		for i := range mine {
			c := &mine[i]
			if !known[c.Section()] {
				t.Errorf("%s: section %q", c.Slug, c.Section())
			}
		}
	})
}
