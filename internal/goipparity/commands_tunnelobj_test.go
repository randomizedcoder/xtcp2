//go:build goip_write

package goipparity

import (
	"encoding/json"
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

// The W8 rows (ws-breadth-status.md, W8): one matrix row per `ip tunnel`
// and `ip tuntap` show the workbench corpus (tools/nlcapgen
// matrix_tunnel.go, matrix_tuntap.go) ran with rc 0 and netlink in its
// ip.pcap. The rows whose ip.pcap is empty (the ioctl-only shows, such as
// `tunnel show gre1`), the -batch and -p rows and the refused ones stay
// with internal/goip's TestWsTunnelReplay.

const (
	tunobjWsDirCst   = gwWsDir731Cst
	tunobjTunnelCst  = "tunnel"
	tunobjTuntapCst  = "tuntap"
	tunobjModulesCst = "modules"
	tunobjHoldCst    = "tunhold"
	tunobjStopCst    = "tunhold-stop"
	tunobjXnsCst     = "xns"
	// tunobjPrlMaxCst bounds an expanded router loop: a /24's hosts.
	tunobjPrlMaxCst = 256
)

// tunobjRow is the part of a tunnel or tuntap workbench row the W8 rows
// read: gwWsRow, plus the row's fixture and the modules it loaded.
type tunobjRow struct {
	gwWsRow
	Axes struct {
		Fix string `json:"fix"`
	} `json:"axes"`
	Modules []string `json:"modules"`
}

// tunobjAliases are ip's alias objects and their canonical spelling.
var tunobjAliases = map[string]string{
	"tunnel": tunobjTunnelCst, "tunl": tunobjTunnelCst,
	"tuntap": tunobjTuntapCst, "tap": tunobjTuntapCst,
}

// tunobjFixRank orders the fixtures, richest first, for a tie on records.
var tunobjFixRank = map[string]int{
	"ext": 5, "prl16": 4, "tnl6": 3, "tnl4": 2,
	"proc": 3, "xns": 2, "tun": 1,
	"bare": 0,
}

var (
	// tunobjScriptRE is tunHolderScript, the step writing the holder that
	// xtcp2-nlcap tunhold brings with it.
	tunobjScriptRE = regexp.MustCompile(`^printf '%s\\n' 'import fcntl,os,struct,sys,time' .* > /run/tnlholder\.py$`)
	// tunobjKillCst is tunHolderKill.
	tunobjKillCst = "pkill -f '[t]nlholde[r]'; true"
	// tunobjHolderRE is tunHolder(dev, flags).
	tunobjHolderRE = regexp.MustCompile(
		`^setsid python3 /run/tnlholder\.py (\S+) (0x[0-9a-fA-F]+) </dev/null >/dev/null 2>&1 & sleep 1$`)
	// tunobjXnsRE is tunXnsFix's holder: a tap of its own, in a namespace
	// of its own.
	tunobjXnsRE = regexp.MustCompile(
		`^setsid unshare -n sh -c 'ip tuntap add (\S+) mode tap && exec python3 /run/tnlholder\.py (\S+) ` +
			`(0x[0-9a-fA-F]+)' </dev/null >/dev/null 2>&1 & sleep 1$`)
	// tunobjPrlRE is tnlPrl16Fix's router loop.
	tunobjPrlRE = regexp.MustCompile(
		`^i=(\d+); while \[ \$i -lt (\d+) \]; do ip tunnel prl dev (\S+) (prl-\S+) ((?:\d+\.){3})\$i \|\| exit 1; ` +
			`i=\$\(\(i\+1\)\); done$`)
)

// tunobjLoad reads a W8 family's rows, sorted by id, each with its ip.pcap
// record count as floor.
func tunobjLoad(t *testing.T, family string) []tunobjRow {
	t.Helper()
	ents, err := os.ReadDir(filepath.Join(tunobjWsDirCst, family))
	if err != nil {
		t.Fatal(err)
	}
	rows := make([]tunobjRow, 0, len(ents))
	for _, e := range ents {
		dir := filepath.Join(tunobjWsDirCst, family, e.Name())
		var r tunobjRow
		if err := json.Unmarshal([]byte(mustRead(t, filepath.Join(dir, "cmd.json"))), &r); err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		r.floor = gwPcapRecords(t, filepath.Join(dir, "ip.pcap"))
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// tunobjSitBaseCst is the step making a sit device under the fallback's
// name. `ip tunnel add` sends SIOCADDTUNNEL to the mode's fallback device
// (tnl_defname, ip/iptunnel.c:247), sit0 for sit and isatap, and the
// parity guest's fb_tunnels_only_for_init_net=2 leaves a namespace none.
// Any sit device takes the request (ipip6_tunnel_add, net/ipv6/sit.c:1399,
// locates the new tunnel in that device's namespace), so Setup makes one
// first and the corpus's ioctl-made tunnels stay ioctl-made.
const tunobjSitBaseCst = "link add sit0 type sit"

// tunobjTunnelAddRE is an ioctl tunnel add, and its mode.
var tunobjTunnelAddRE = regexp.MustCompile(`^tunnel add \S+ mode (\S+)( |$)`)

// tunobjSetup is a row's modules and pre as Setup: a `modules` step first,
// then gwSetup's ip steps, with the holder steps as tunhold, tunhold-stop
// and the router loop expanded, and tunobjSitBaseCst before the first
// sit or isatap `tunnel add`. The step writing the holder script goes:
// xtcp2-nlcap tunhold brings its own. ok is false for any other step,
// and for a `tunnel add` of another mode.
func tunobjSetup(r *tunobjRow) (setup []string, ok bool) {
	if len(r.Modules) > 0 {
		setup = append(setup, tunobjModulesCst+" "+strings.Join(r.Modules, " "))
	}
	base := false
	for _, p := range r.Pre {
		var s string
		if json.Unmarshal(p, &s) != nil {
			return nil, false
		}
		steps, ok := tunobjStep(s)
		if !ok {
			return nil, false
		}
		for _, st := range steps {
			m := tunobjTunnelAddRE.FindStringSubmatch(st)
			if m == nil {
				continue
			}
			if m[1] != "sit" && m[1] != "isatap" {
				return nil, false
			}
			if !base {
				setup = append(setup, tunobjSitBaseCst)
				base = true
			}
		}
		setup = append(setup, steps...)
	}
	for _, s := range setup {
		if strings.Contains(s, ";") {
			return nil, false
		}
	}
	return setup, true
}

// tunobjStep is one pre entry's Setup steps.
func tunobjStep(s string) ([]string, bool) {
	switch {
	case tunobjScriptRE.MatchString(s):
		return nil, true
	case s == tunobjKillCst:
		return []string{tunobjStopCst}, true
	}
	if m := tunobjHolderRE.FindStringSubmatch(s); m != nil {
		return []string{tunobjHoldCst + " " + m[1] + " " + m[2]}, true
	}
	if m := tunobjXnsRE.FindStringSubmatch(s); m != nil {
		if m[1] != m[2] {
			return nil, false
		}
		return []string{tunobjHoldCst + " " + m[1] + " " + m[3] + " " + tunobjXnsCst}, true
	}
	if m := tunobjPrlRE.FindStringSubmatch(s); m != nil {
		lo, errLo := strconv.Atoi(m[1])
		hi, errHi := strconv.Atoi(m[2])
		if errLo != nil || errHi != nil || lo >= hi || hi > tunobjPrlMaxCst {
			return nil, false
		}
		steps := make([]string, 0, hi-lo)
		for i := lo; i < hi; i++ {
			steps = append(steps, "tunnel prl dev "+m[3]+" "+m[4]+" "+m[5]+strconv.Itoa(i))
		}
		return steps, true
	}
	r := gwWsRow{Pre: []json.RawMessage{mustJSON(s)}}
	return gwSetup(&r)
}

// mustJSON is s as a JSON string.
func mustJSON(s string) json.RawMessage {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return b
}

// tunobjCanon is a workbench cmd as a W8 row's Name: without its leading
// ip, and with an alias object (tunl, tap) spelled as its canonical one,
// since a Name's first non-option word is its section. ok is false for a
// cmd that is not a tunnel or tuntap command.
func tunobjCanon(cmd string) (string, bool) {
	rest, found := strings.CutPrefix(cmd, gwIPPrefixCst)
	if !found {
		return "", false
	}
	f := strings.Fields(rest)
	for i, w := range f {
		if strings.HasPrefix(w, "-") {
			continue
		}
		canon, ok := tunobjAliases[w]
		if !ok {
			return "", false
		}
		f[i] = canon
		return strings.Join(f, " "), true
	}
	return "", false
}

// tunobjKeep is whether a row can be a W8 row: rc 0, netlink in its
// ip.pcap, and a cmd the VM runs as it stands (not -batch, nothing
// the shell expanded), with a Setup. -p is out: W8 refused it, and the numx
// rows have it.
func tunobjKeep(r *tunobjRow) bool {
	if r.Result.RC != 0 || r.floor < 1 || strings.Contains(r.Cmd, "$") {
		return false
	}
	for _, w := range strings.Fields(r.Cmd) {
		if w == "-batch" || w == "-p" {
			return false
		}
	}
	_, ok := tunobjSetup(r)
	return ok
}

// tunobjBetter is whether a beats b for one Name: more records (the richer
// output), then the richer fixture, then the canonical spelling, then the
// lower id.
func tunobjBetter(a, b *tunobjRow) bool {
	if a.floor != b.floor {
		return a.floor > b.floor
	}
	if ra, rb := tunobjFixRank[a.Axes.Fix], tunobjFixRank[b.Axes.Fix]; ra != rb {
		return ra > rb
	}
	ca, _ := tunobjCanon(a.Cmd)
	cb, _ := tunobjCanon(b.Cmd)
	if aCanon, bCanon := ca == strings.TrimPrefix(a.Cmd, gwIPPrefixCst), cb == strings.TrimPrefix(b.Cmd, gwIPPrefixCst); aCanon != bCanon {
		return aCanon
	}
	return a.ID < b.ID
}

// tunobjSelect is the W8 rows: each kept row's Name, and the id of the best
// row spelling it.
func tunobjSelect(rows []tunobjRow) map[string]string {
	best := map[string]*tunobjRow{}
	for i := range rows {
		r := &rows[i]
		name, ok := tunobjCanon(r.Cmd)
		if !ok || !tunobjKeep(r) {
			continue
		}
		if b, dup := best[name]; !dup || tunobjBetter(r, b) {
			best[name] = r
		}
	}
	out := make(map[string]string, len(best))
	for name, r := range best {
		out[name] = r.ID
	}
	return out
}

func TestTunobjSetup(t *testing.T) {
	type result struct {
		setup []string
		ok    bool
	}
	const (
		tunMods = "modules tun"
		holder  = "setsid python3 /run/tnlholder.py tun1 0x5101 </dev/null >/dev/null 2>&1 & sleep 1"
		script  = `printf '%s\n' 'import fcntl,os,struct,sys,time' 'f=os.open("/dev/net/tun",os.O_RDWR)' ` +
			`'fcntl.ioctl(f,0x400454ca,struct.pack("16sH",sys.argv[1].encode(),int(sys.argv[2],0)))' ` +
			`'time.sleep(120)' > /run/tnlholder.py`
		xns = `setsid unshare -n sh -c 'ip tuntap add tap0 mode tap && exec python3 /run/tnlholder.py tap0 0x1002'` +
			` </dev/null >/dev/null 2>&1 & sleep 1`
		prl = `i=10; while [ $i -lt 26 ]; do ip tunnel prl dev isa16 prl-nodefault 192.0.2.$i || exit 1; ` +
			`i=$((i+1)); done`
	)
	tnlMods := []string{"ipip", "ip_gre", "sit", "ip_vti", "ip6_tunnel", "ip6_gre", "ip6_vti"}
	prlSteps := make([]string, 0, 16)
	for i := 10; i < 26; i++ {
		prlSteps = append(prlSteps, "tunnel prl dev isa16 prl-nodefault 192.0.2."+strconv.Itoa(i))
	}
	tests := []struct {
		description string
		modules     []string
		pre         string
		expected    result
	}{
		{"positive: ip steps split, modules first", tnlMods, `["ip link add d0 type dummy && ip link set d0 up"]`,
			result{[]string{"modules ipip ip_gre sit ip_vti ip6_tunnel ip6_gre ip6_vti", "link add d0 type dummy",
				"link set d0 up"}, true}},
		{"positive: the tuntap fixture", []string{"tun"}, `["ip link add d0 address 02:00:00:00:01:01 type dummy && ` +
			`ip link set d0 addrgenmode none","ip tuntap add tap0 mode tap user 1000 group 100 one_queue",` +
			`"ip tuntap add tun1 mode tun multi_queue vnet_hdr","ip tuntap add tap2 mode tap pi"]`,
			result{[]string{tunMods, "link add d0 address 02:00:00:00:01:01 type dummy", "link set d0 addrgenmode none",
				"tuntap add tap0 mode tap user 1000 group 100 one_queue", "tuntap add tun1 mode tun multi_queue vnet_hdr",
				"tuntap add tap2 mode tap pi"}, true}},
		{"positive: a holder becomes tunhold", []string{"tun"}, string(mustJSONList(holder)),
			result{[]string{tunMods, "tunhold tun1 0x5101"}, true}},
		{"positive: the other-netns holder", []string{"tun"}, string(mustJSONList(xns)),
			result{[]string{tunMods, "tunhold tap0 0x1002 xns"}, true}},
		{"positive: the kill step", []string{"tun"}, string(mustJSONList(tunobjKillCst)),
			result{[]string{tunMods, "tunhold-stop"}, true}},
		{"positive: the router loop expands to 16 steps", nil, string(mustJSONList(prl)),
			result{prlSteps, true}},
		{"negative: the script-writing step alone is dropped, not refused", []string{"tun"},
			string(mustJSONList(script)), result{[]string{tunMods}, true}},
		{"negative: an unknown shell step", []string{"tun"}, `["sleep 5"]`, result{nil, false}},
		{"negative: a step tolerating failure", []string{"tun"}, `[["ip link add d0 type dummy",[2]]]`,
			result{nil, false}},
		{"negative: a holder with no flags", []string{"tun"},
			`["setsid python3 /run/tnlholder.py tun1 </dev/null >/dev/null 2>&1 & sleep 1"]`, result{nil, false}},
		{"negative: an xns holder on another device than it made", []string{"tun"}, string(mustJSONList(
			strings.Replace(xns, "exec python3 /run/tnlholder.py tap0", "exec python3 /run/tnlholder.py tap9", 1))),
			result{nil, false}},
		{"negative: a router loop counting down", nil, string(mustJSONList(strings.Replace(prl, "i=10", "i=26", 1))),
			result{nil, false}},
		{"boundary: no pre", []string{"tun"}, `[]`, result{[]string{tunMods}, true}},
		{"boundary: no pre, no modules", nil, `[]`, result{nil, true}},
		{"boundary: a one-router loop", nil, string(mustJSONList(strings.Replace(prl, "-lt 26", "-lt 11", 1))),
			result{[]string{"tunnel prl dev isa16 prl-nodefault 192.0.2.10"}, true}},
		{"corner: two holders on one device stay two steps", []string{"tun"},
			string(mustJSONList(script, "setsid python3 /run/tnlholder.py tap0 0x3002 </dev/null >/dev/null 2>&1 & sleep 1",
				holder, holder)),
			result{[]string{tunMods, "tunhold tap0 0x3002", "tunhold tun1 0x5101", "tunhold tun1 0x5101"}, true}},
		{"corner: a step with ; is refused (the driver's step separator)", nil, `["ip link add d0 type dummy; true"]`,
			result{nil, false}},
		{"positive: a sit tunnel add gets sit0 first", nil,
			`["ip tunnel add sit2 mode sit remote 198.51.100.8 local 192.0.2.1 ttl 16"]`,
			result{[]string{"link add sit0 type sit", "tunnel add sit2 mode sit remote 198.51.100.8 local 192.0.2.1 ttl 16"},
				true}},
		{"negative: a tunnel add of a mode with no base step", nil, `["ip tunnel add g1 mode gre remote 198.51.100.2"]`,
			result{nil, false}},
		{"corner: sit0 once, before the first of two adds", nil,
			`["ip link add d0 type dummy","ip tunnel add sit2 mode sit","ip tunnel add isa1 mode isatap local 192.0.2.1"]`,
			result{[]string{"link add d0 type dummy", "link add sit0 type sit", "tunnel add sit2 mode sit",
				"tunnel add isa1 mode isatap local 192.0.2.1"}, true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			r := tunobjRow{Modules: tt.modules}
			if err := json.Unmarshal([]byte(tt.pre), &r.Pre); err != nil {
				t.Fatal(err)
			}
			s, ok := tunobjSetup(&r)
			if ok != tt.expected.ok || !slices.Equal(s, tt.expected.setup) {
				t.Errorf("tunobjSetup = %q, %v; expected %q, %v", s, ok, tt.expected.setup, tt.expected.ok)
			}
		})
	}
}

// mustJSONList is the pre steps as a JSON list.
func mustJSONList(steps ...string) []byte {
	b, err := json.Marshal(steps)
	if err != nil {
		panic(err)
	}
	return b
}

func TestTunobjCanon(t *testing.T) {
	type result struct {
		name string
		ok   bool
	}
	tests := []struct {
		description string
		cmd         string
		expected    result
	}{
		{"positive: canonical tunnel", "ip tunnel show", result{"tunnel show", true}},
		{"positive: the tunl alias", "ip tunl show", result{"tunnel show", true}},
		{"positive: the tap alias", "ip tap show", result{"tuntap show", true}},
		{"positive: options kept in place", "ip -6 -j tunl show", result{"-6 -j tunnel show", true}},
		{"negative: another object", "ip link show", result{"", false}},
		{"negative: an abbreviation that is not an alias", "ip tu show", result{"", false}},
		{"negative: not an ip command", "tc qdisc show", result{"", false}},
		{"boundary: the object alone", "ip tuntap", result{"tuntap", true}},
		{"boundary: options alone", "ip -6 -j", result{"", false}},
		{"corner: a device named tap is not respelled", "ip tuntap show dev tap", result{"tuntap show dev tap", true}},
		{"corner: the tap alias with no verb", "ip -j tap", result{"-j tuntap", true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			name, ok := tunobjCanon(tt.cmd)
			if (result{name, ok}) != tt.expected {
				t.Errorf("tunobjCanon(%q) = %q, %v; expected %q, %v", tt.cmd, name, ok, tt.expected.name, tt.expected.ok)
			}
		})
	}
}

func TestTunobjSelect(t *testing.T) {
	type row struct {
		id, cmd, fix string
		rc, floor    int
	}
	mk := func(rows []row) []tunobjRow {
		out := make([]tunobjRow, len(rows))
		for i, r := range rows {
			out[i].ID, out[i].Cmd, out[i].Axes.Fix, out[i].Result.RC, out[i].floor = r.id, r.cmd, r.fix, r.rc, r.floor
		}
		return out
	}
	tests := []struct {
		description string
		rows        []row
		expected    map[string]string
	}{
		{"positive: one row per cmd", []row{
			{"ec-1", "ip tunnel show", "tnl4", 0, 7}, {"ec-2", "ip -6 tunnel show", "tnl6", 0, 6},
		}, map[string]string{"tunnel show": "ec-1", "-6 tunnel show": "ec-2"}},
		{"positive: the most records win", []row{
			{"ec-1", "ip tunnel show", "bare", 0, 5}, {"ec-3", "ip tunnel show", "tnl4", 0, 7},
			{"ec-64", "ip tunnel show", "tnl6", 0, 5}, {"ec-66", "ip tunnel show", "ext", 0, 5},
		}, map[string]string{"tunnel show": "ec-3"}},
		{"positive: proc beats xns and tun on a tie", []row{
			{"ec-09", "ip -d tuntap show", "tun", 0, 4}, {"ec-15", "ip -d tuntap show", "proc", 0, 4},
			{"ec-18", "ip -d tuntap show", "xns", 0, 4},
		}, map[string]string{"-d tuntap show": "ec-15"}},
		{"negative: rc != 0", []row{{"ng-1", "ip tunnel show nosuch", "tnl4", 1, 2}}, map[string]string{}},
		{"negative: an empty pcap (ioctl-only)", []row{{"ec-4", "ip tunnel show gre1", "tnl4", 0, 0}},
			map[string]string{}},
		{"negative: batch", []row{{"ec-5", "ip -batch b.txt", "tnl4", 0, 13}}, map[string]string{}},
		{"negative: -p", []row{{"ec-6", "ip -p tunnel show", "tnl4", 0, 7}}, map[string]string{}},
		{"negative: a shell-expanded cmd", []row{{"ec-7", "ip tunnel show $d", "tnl4", 0, 7}}, map[string]string{}},
		{"negative: another object", []row{{"ec-8", "ip link show", "tnl4", 0, 7}}, map[string]string{}},
		{"boundary: one record counts as netlink", []row{{"ec-9", "ip tunnel list", "tnl4", 0, 1}},
			map[string]string{"tunnel list": "ec-9"}},
		{"boundary: no rows", nil, map[string]string{}},
		{"corner: an alias loses to its canonical twin", []row{
			{"ec-05", "ip tunl show", "tnl4", 0, 7}, {"ec-09", "ip tunnel show", "tnl4", 0, 7},
		}, map[string]string{"tunnel show": "ec-09"}},
		{"corner: an alias with no twin is kept, respelled", []row{{"ec-8", "ip tap", "tun", 0, 4}},
			map[string]string{"tuntap": "ec-8"}},
		{"corner: a tie on records and fixture goes to the lowest id", []row{
			{"pw-2", "ip tunnel show", "tnl4", 0, 7}, {"ec-2", "ip tunnel show", "tnl4", 0, 7},
		}, map[string]string{"tunnel show": "ec-2"}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got := tunobjSelect(mk(tt.rows))
			if len(got) != len(tt.expected) {
				t.Fatalf("tunobjSelect = %v; expected %v", got, tt.expected)
			}
			for name, id := range tt.expected {
				if got[name] != id {
					t.Errorf("tunobjSelect[%q] = %q; expected %q (all: %v)", name, got[name], id, got)
				}
			}
		})
	}
}

// TestIpTunnelObjectMatrixRows pins the W8 rows (ws-breadth-status.md, W8)
// to the corpus: one row per tunobjSelect pick, on its corpus row's setup,
// and none of the rows the pick leaves out.
//
// go test -tags goip_write ./internal/goipparity/ -run TestIpTunnelObjectMatrixRows
func TestIpTunnelObjectMatrixRows(t *testing.T) {
	type family struct {
		name                            string
		picks                           int
		ioctlOnly, refused, batch, pipe int
	}
	families := []family{
		{tunobjTunnelCst, 82, 38, 27, 8, 2},
		{tunobjTuntapCst, 26, 0, 6, 4, 0},
	}
	all := Commands()
	bySlug := map[string]Command{}
	for _, c := range all {
		bySlug[c.Slug] = c
	}
	var mine []Command
	for _, c := range all {
		if strings.HasPrefix(c.Slug, gwSlug(tunobjTunnelCst)+"_") || strings.HasPrefix(c.Slug, gwSlug(tunobjTuntapCst)+"_") {
			mine = append(mine, c)
		}
	}
	corpus := map[string]*tunobjRow{}
	for _, fam := range families {
		rows := tunobjLoad(t, fam.name)
		pick := tunobjSelect(rows)
		for i := range rows {
			corpus[gwSlug(rows[i].ID)] = &rows[i]
		}
		t.Run("positive: the "+fam.name+" rows equal the pick", func(t *testing.T) {
			if len(pick) != fam.picks {
				t.Errorf("%d picks; expected %d", len(pick), fam.picks)
			}
			for name, id := range pick {
				c, ok := bySlug[gwSlug(id)]
				if !ok {
					t.Errorf("%s (%s): no row", id, name)
					continue
				}
				if c.Name != name {
					t.Errorf("%s: Name %q; expected %q", c.Slug, c.Name, name)
				}
			}
			n := 0
			for _, c := range mine {
				if strings.HasPrefix(c.Slug, gwSlug(fam.name)+"_") {
					n++
				}
			}
			if n != fam.picks {
				t.Errorf("%d %s rows; expected %d", n, fam.name, fam.picks)
			}
		})
		t.Run("negative: no "+fam.name+" row the pick leaves out", func(t *testing.T) {
			var ioctlOnly, refused, batch, pipe int
			for i := range rows {
				r := &rows[i]
				words := strings.Fields(r.Cmd)
				switch {
				case r.Result.RC != 0:
					refused++
				case slices.Contains(words, "-batch"):
					batch++
				case slices.Contains(words, "-p"):
					pipe++
				case r.floor == 0:
					ioctlOnly++
				default:
					continue
				}
				if _, ok := bySlug[gwSlug(r.ID)]; ok {
					t.Errorf("%s (%s): a row, but the pick leaves it out", r.ID, r.Cmd)
				}
			}
			if got := [4]int{ioctlOnly, refused, batch, pipe}; got != [4]int{fam.ioctlOnly, fam.refused, fam.batch, fam.pipe} {
				t.Errorf("ioctl-only, refused, batch, -p = %v; expected %v", got,
					[4]int{fam.ioctlOnly, fam.refused, fam.batch, fam.pipe})
			}
		})
	}
	t.Run("positive: each row's setup is its corpus row's", func(t *testing.T) {
		for _, c := range mine {
			r, ok := corpus[c.Slug]
			if !ok {
				t.Errorf("%s: no corpus row", c.Slug)
				continue
			}
			want, ok := tunobjSetup(r)
			if !ok || !slices.Equal(c.Setup, want) {
				t.Errorf("%s: Setup %q; expected %q", c.Slug, c.Setup, want)
			}
			if !c.Implemented || c.Write || c.Proto != "" {
				t.Errorf("%s: Implemented %v, Write %v, Proto %q; expected a route read goip runs", c.Slug,
					c.Implemented, c.Write, c.Proto)
			}
		}
	})
	t.Run("boundary: 1 <= Floor <= the corpus ip.pcap's records", func(t *testing.T) {
		for _, c := range mine {
			if r := corpus[c.Slug]; r != nil && (c.Floor < 1 || c.Floor > r.floor) {
				t.Errorf("%s: Floor %d; expected 1..%d", c.Slug, c.Floor, r.floor)
			}
		}
	})
	t.Run("corner: the holder rows", func(t *testing.T) {
		var holders []string
		for _, c := range mine {
			held := slices.ContainsFunc(c.Setup, func(s string) bool { return strings.HasPrefix(s, tunobjHoldCst+" ") })
			if held {
				holders = append(holders, c.Name)
			}
			if held != (c.Section() == tunobjTuntapCst && slices.Contains(c.Args, "-d")) {
				t.Errorf("%s: holders %v; expected them exactly on the tuntap -d rows", c.Slug, held)
			}
			if held && (len(c.Setup) < 2 || c.Setup[1] != tunobjStopCst) {
				t.Errorf("%s: Setup %q; expected %s right after modules", c.Slug, c.Setup, tunobjStopCst)
			}
		}
		if len(holders) != 6 {
			t.Errorf("holder rows %q; expected 6, the proc fixture's", holders)
		}
	})
	t.Run("corner: no alias section", func(t *testing.T) {
		for _, c := range mine {
			if s := c.Section(); s != tunobjTunnelCst && s != tunobjTuntapCst {
				t.Errorf("%s: section %q", c.Slug, s)
			}
		}
	})
	t.Run("positive: every row gated", func(t *testing.T) {
		al, err := nlparity.EmbeddedAllowlist()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range mine {
			if !al.IsGated(c.Name) {
				t.Errorf("%s (%s): not in gated_commands", c.Slug, c.Name)
			}
		}
	})
	t.Run("corner: no Name another row has", func(t *testing.T) {
		seen := map[string]string{}
		for _, c := range all {
			if prev, dup := seen[c.Name]; dup {
				t.Errorf("%q: %s and %s", c.Name, prev, c.Slug)
			}
			seen[c.Name] = c.Slug
		}
	})
}
