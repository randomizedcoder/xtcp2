//go:build goip_write

package parityrun

import (
	"errors"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/goipparity"
)

// fake records the commands it is given and answers from rcs: the first key a
// command contains gives its exit status, and 0 is for the rest.
type fake struct {
	rcs  []answer
	ran  []string
	fail string // a command holding this can't be run
}

type answer struct {
	part string
	rc   int
}

var errFake = errors.New("fake: cannot run")

func (f *fake) Run(command string, _ time.Duration) (int, string, error) {
	f.ran = append(f.ran, command)
	if f.fail != "" && strings.Contains(command, f.fail) {
		return NoExit, "", errFake
	}
	for _, a := range f.rcs {
		if strings.Contains(command, a.part) {
			return a.rc, "said " + a.part, nil
		}
	}
	if command == ipDirCommand {
		return 0, "/pin/bin\n", nil
	}
	return 0, "", nil
}

func testRunner(f *fake, keepGoing bool) *Runner {
	cfg := Config{ReadNS: "goipp", Dev: "goip0", CaptureDir: "/cap", KeepGoing: keepGoing}
	return New(cfg, f, nil, io.Discard)
}

func noProgress(int, string) error { return nil }

func line(s string) *string { return &s }

const (
	nsAdd  = "xtcp2-nlcap ns-add goipw"
	settle = "xtcp2-nlcap wait-linkwatch goipw 5"
	d0     = "xtcp2-nlcap topo goipw parity link add d0 type dummy"
)

// Run the generated shell with identical failure statuses and diagnostics.
// Only an actual request should distinguish a write from a parse refusal.
func TestReadBatchWrites(t *testing.T) {
	const refused = "batch: rc 1\nbatch: Command failed -:1"
	for _, tc := range []struct {
		description   string
		setup, action string
		expected      string
	}{
		{"refused before writing", "", ":", refused},
		{"request despite failure", "", `echo request >"$GOIP_WRITE_OUT"`, refused + "\nbatch: unexpected write"},
		{"retry discards the previous attempt", "echo stale >b.goip.write", ":", refused},
	} {
		t.Run(tc.description, func(t *testing.T) {
			t.Chdir(t.TempDir())
			c := goipparity.Command{Slug: "b", Batch: []string{"fou add ipproto 4"}}
			batch := readCommand(c, side{name: goipparity.SideGoip, command: "goip -force -batch -"})
			cmd := tc.setup + "\n" + `goip() { ` + tc.action + `; echo "Command failed -:1" >&2; return 1; }; ` + batch
			rc, out, err := (Shell{Scratch: "out"}).Run(cmd, commandLimit)
			if err != nil || rc != 0 || out != tc.expected {
				t.Fatalf("got rc %d, %q, %v, want 0, %q, nil", rc, out, err, tc.expected)
			}
		})
	}
}

func TestRowCommands(t *testing.T) {
	tests := []struct {
		description string
		row         goipparity.Command
		expected    []string
	}{
		{"positive: a read row in the shared topology",
			goipparity.Command{Slug: "s", Floor: 3, Implemented: true, Args: []string{"link", "show"}},
			[]string{
				"xtcp2-nlcap capio --proto route goipp parity s.ip_a 3 'ip link show' s.ip_a.out",
				"xtcp2-nlcap capio --proto route goipp parity s.goip 3 'goip link show' s.goip.out",
				"xtcp2-nlcap capio --proto route goipp parity s.ip_b 3 'ip link show' s.ip_b.out",
			}},
		{"positive: a read row with a Setup builds one namespace for its three sides",
			goipparity.Command{Slug: "s", Floor: 2, Implemented: true, NeedsDev: true, Proto: "generic",
				Setup: []string{"link add d0 type dummy"}, Args: []string{"show", "dev"}},
			[]string{
				nsAdd, d0, settle,
				"xtcp2-nlcap capio --proto generic goipw parity s.ip_a 2 'ip show dev goip0' s.ip_a.out",
				"xtcp2-nlcap capio --proto generic goipw parity s.goip 2 'goip show dev goip0' s.goip.out",
				"xtcp2-nlcap capio --proto generic goipw parity s.ip_b 2 'ip show dev goip0' s.ip_b.out",
			}},
		{"positive: a write row makes a namespace per side, and goip's floor is two lower",
			goipparity.Command{Slug: "w", Floor: 4, Implemented: true, Write: true,
				Setup: []string{"link add d0 type dummy"}, Args: []string{"link", "del", "d0"}},
			[]string{
				nsAdd, d0, settle, "xtcp2-nlcap write --proto route goipw parity w.ip_a 4 'ip link del d0'",
				nsAdd, d0, settle, "xtcp2-nlcap write --proto route goipw parity w.goip 2 'GOIP_WRITE_OUT=/cap/w.goip.write goip link del d0'",
				nsAdd, d0, settle, "xtcp2-nlcap write --proto route goipw parity w.ip_b 4 'ip link del d0'",
			}},
		{"corner: a write row's stdin goes through a pipe, with no terminal",
			goipparity.Command{Slug: "w", Floor: 4, Implemented: true, Write: true, Stdin: line("abc"), Args: []string{"sr"}},
			[]string{
				nsAdd, settle, "xtcp2-nlcap write --proto route goipw parity w.ip_a 4 'echo abc | setsid -w ip sr'",
				nsAdd, settle, "xtcp2-nlcap write --proto route goipw parity w.goip 2 'echo abc | GOIP_WRITE_OUT=/cap/w.goip.write setsid -w goip sr'",
				nsAdd, settle, "xtcp2-nlcap write --proto route goipw parity w.ip_b 4 'echo abc | setsid -w ip sr'",
			}},
		{"boundary: a blank stdin line is still a pipe",
			goipparity.Command{Slug: "w", Floor: 2, Implemented: true, Write: true, Stdin: line(""), Args: []string{"sr"}},
			[]string{
				nsAdd, settle, "xtcp2-nlcap write --proto route goipw parity w.ip_a 2 'echo  | setsid -w ip sr'",
				nsAdd, settle, "xtcp2-nlcap write --proto route goipw parity w.goip 0 'echo  | GOIP_WRITE_OUT=/cap/w.goip.write setsid -w goip sr'",
				nsAdd, settle, "xtcp2-nlcap write --proto route goipw parity w.ip_b 2 'echo  | setsid -w ip sr'",
			}},
		{"positive: a batch row's lines go in on stdin and its status to stdout",
			goipparity.Command{Slug: "b", Floor: 1, Implemented: true, Args: []string{"-batch", "-"}, Batch: []string{"link show", `a\b`}},
			[]string{
				`xtcp2-nlcap capio --proto route goipp parity b.ip_a 1 'printf "%s\n" "link show" "a\\b" | ip -batch - 2>b.ip_a.berr; echo "batch: rc $?"; sed -n "s/^Command failed/batch: &/p" b.ip_a.berr' b.ip_a.out`,
				`xtcp2-nlcap capio --proto route goipp parity b.goip 1 'export GOIP_WRITE_OUT=b.goip.write; : >"$GOIP_WRITE_OUT" || exit 1; printf "%s\n" "link show" "a\\b" | goip -batch - 2>b.goip.berr; echo "batch: rc $?"; sed -n "s/^Command failed/batch: &/p" b.goip.berr; if [ -s "$GOIP_WRITE_OUT" ]; then echo "batch: unexpected write"; fi' b.goip.out`,
				`xtcp2-nlcap capio --proto route goipp parity b.ip_b 1 'printf "%s\n" "link show" "a\\b" | ip -batch - 2>b.ip_b.berr; echo "batch: rc $?"; sed -n "s/^Command failed/batch: &/p" b.ip_b.berr' b.ip_b.out`,
			}},
		{"corner: a row that starts in another namespace",
			goipparity.Command{Slug: "f", Floor: 1, Implemented: true, From: "p1", Args: []string{"-n", "goipw", "link"}},
			[]string{
				"xtcp2-nlcap capio --proto route goipp parity f.ip_a 1 'ip netns exec p1 ip -n goipw link' f.ip_a.out",
				"xtcp2-nlcap capio --proto route goipp parity f.goip 1 'ip netns exec p1 goip -n goipw link' f.goip.out",
				"xtcp2-nlcap capio --proto route goipp parity f.ip_b 1 'ip netns exec p1 ip -n goipw link' f.ip_b.out",
			}},
		{"corner: ip stands in for goip, even for a write",
			goipparity.Command{Slug: "i", Floor: 1, IPStandIn: true, Write: true, Args: []string{"fou"}},
			[]string{
				"xtcp2-nlcap capio --proto route goipp parity i.ip_a 1 'ip fou' i.ip_a.out",
				"xtcp2-nlcap capio --proto route goipp parity i.goip 1 'ip fou' i.goip.out",
				"xtcp2-nlcap capio --proto route goipp parity i.ip_b 1 'ip fou' i.ip_b.out",
			}},
		{"positive: a monitor row, whose last pattern keeps its trailing space",
			goipparity.Command{Slug: "m", Implemented: true, Monitor: true, Canary: "c0", Args: []string{"monitor", "nsid"},
				Trigger: "ip link set r0 up", Until: []string{"a", "nsid 3 "}},
			[]string{
				ipDirCommand, goipMonCommand,
				nsAdd, settle, `xtcp2-nlcap mon goipw parity m.ip_a 'NLCAP_IP_BIN=/pin/bin NLCAP_MON_BIN=/pin/bin xtcp2-nl-ipmon c0 "monitor nsid" "ip link set r0 up" "a" "nsid 3 "'`,
				nsAdd, settle, `xtcp2-nlcap mon goipw parity m.goip 'NLCAP_IP_BIN=/pin/bin NLCAP_MON_BIN=/run/goip-parity-mon xtcp2-nl-ipmon c0 "monitor nsid" "ip link set r0 up" "a" "nsid 3 "'`,
				nsAdd, settle, `xtcp2-nlcap mon goipw parity m.ip_b 'NLCAP_IP_BIN=/pin/bin NLCAP_MON_BIN=/pin/bin xtcp2-nl-ipmon c0 "monitor nsid" "ip link set r0 up" "a" "nsid 3 "'`,
			}},
		{"positive: a monitor file row",
			goipparity.Command{Slug: "r", Implemented: true, Monfile: true, Knob: 1, Args: []string{"monitor", "file", "x.nl"}},
			[]string{
				ipDirCommand, "test -r /cap/x.nl",
				nsAdd, settle, "xtcp2-nlcap mon goipw parity r.ip_a '/pin/bin/ip -d monitor file x.nl'",
				nsAdd, settle, "xtcp2-nlcap mon goipw parity r.goip 'GOIP_IP730=1 goip -d monitor file x.nl'",
				nsAdd, settle, "xtcp2-nlcap mon goipw parity r.ip_b '/pin/bin/ip -d monitor file x.nl'",
			}},
		{"negative: a row goip does not implement runs nothing",
			goipparity.Command{Slug: "n", Name: "n", Args: []string{"n"}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			f := &fake{}
			if _, err := testRunner(f, false).Run([]goipparity.Command{tt.row}, noProgress); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(f.ran, tt.expected) {
				t.Errorf("ran\n%s\nexpected\n%s", strings.Join(f.ran, "\n"), strings.Join(tt.expected, "\n"))
			}
		})
	}
}

func TestStep(t *testing.T) {
	type outcome struct {
		rc      int
		ran     []string
		tried   []int
		refused []string
	}
	topo := func(words string) string { return "xtcp2-nlcap topo goipw parity " + words }
	tests := []struct {
		description string
		step        string
		rcs         []answer
		expected    outcome
	}{
		{"positive: an ip step", "link add d0 type dummy", nil, outcome{ran: []string{d0}}},
		{"positive: sysctl", "sysctl net.x 1", nil, outcome{ran: []string{"xtcp2-nlcap sysctl goipw parity net.x 1"}}},
		{"positive: netnsid", "netnsid 7", nil, outcome{ran: []string{topo("netns set goipw 7")}}},
		{"positive: peer with an id", "peer p1 4", []answer{{"del p1", 1}},
			outcome{ran: []string{"ip netns del p1", "ip netns add p1", topo("netns set p1 4")}}},
		{"boundary: peer without one", "peer p1", nil, outcome{ran: []string{"ip netns del p1", "ip netns add p1"}}},
		{"positive: tcp", "tcp 10.0.0.1 10.0.0.2", nil, outcome{ran: []string{"xtcp2-nlcap tcp goipw parity 10.0.0.1 10.0.0.2"}}},
		{"positive: frames", "frames d0 3 64", nil, outcome{ran: []string{"xtcp2-nlcap frames goipw parity d0 3 64"}}},
		{"positive: hmac", "hmac 1 sha256 k", nil, outcome{ran: []string{"xtcp2-nlcap hmac goipw parity 1 sha256 k"}}},
		{"positive: modules, which take no namespace", "modules vrf veth", nil, outcome{ran: []string{"xtcp2-nlcap modules parity vrf veth"}}},
		{"positive: tunhold in its own namespace", "tunhold tap0 0x2 xns", nil, outcome{ran: []string{"xtcp2-nlcap tunhold goipw parity tap0 0x2 xns"}}},
		{"positive: tunhold-stop", "tunhold-stop", nil, outcome{ran: []string{"xtcp2-nlcap tunhold-stop"}}},
		{"positive: mrt", "mrt 4 254 d0 x", nil, outcome{ran: []string{"xtcp2-nlcap mrt goipw parity 4 254 d0 x"}}},
		{"positive: smcroute's line is one word", "smcroute mgroup from d0", nil,
			outcome{ran: []string{"xtcp2-nlcap mroute-start goipw parity 'mgroup from d0'"}}},
		{"negative: a refused ip step is listed", "link add d0 type dummy", []answer{{"topo", 1}},
			outcome{rc: 1, ran: []string{d0}, refused: []string{"ip -n goipw link add d0 type dummy"}}},
		{"negative: an unknown keyword goes to ip, which refuses it", "frob x", []answer{{"frob", 1}},
			outcome{rc: 1, ran: []string{topo("frob x")}, refused: []string{"ip -n goipw frob x"}}},
		{"negative: a word too few", "sysctl net.x", nil, outcome{rc: 1}},
		{"negative: a word too many", "netnsid 1 2", nil, outcome{rc: 1}},
		{"negative: modules with no name", "modules", nil, outcome{rc: 1}},
		{"negative: a peer that can't be made gets no id", "peer p1 4", []answer{{"add p1", 1}},
			outcome{rc: 1, ran: []string{"ip netns del p1", "ip netns add p1"}}},
		{"boundary: an empty step", "", nil, outcome{rc: 1}},
		{"boundary: a bare try", "try", nil, outcome{rc: 1}},
		{"negative: a try inside a try", "try try link del d0", nil, outcome{rc: 1}},
		{"positive: a tolerated failure is recorded and not listed", "try link del d0", []answer{{"topo", 1}},
			outcome{ran: []string{topo("link del d0")}, tried: []int{1}}},
		{"positive: a tolerated success", "try sysctl net.x 1", nil,
			outcome{ran: []string{"xtcp2-nlcap sysctl goipw parity net.x 1"}, tried: []int{0}}},
		{"corner: a tolerated step with no exit code is refused", "try link del d0", []answer{{"topo", NoExit}},
			outcome{rc: 1, ran: []string{topo("link del d0")}}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			f := &fake{rcs: tt.rcs}
			r := testRunner(f, false)
			rc, err := r.step(rowNS, tt.step)
			if err != nil {
				t.Fatal(err)
			}
			got := outcome{rc, f.ran, r.tried, r.res.Refused}
			if !reflect.DeepEqual(got, tt.expected) {
				t.Errorf("got %+v\nexpected %+v", got, tt.expected)
			}
		})
	}
	t.Run("corner: try and the forms are the table's keywords", func(t *testing.T) {
		got := slices.Sorted(maps.Keys(stepForms))
		got = append(got, tryWord)
		slices.Sort(got)
		expected := goipparity.SetupKeywords()
		slices.Sort(expected)
		if !slices.Equal(got, expected) {
			t.Errorf("forms %v, expected %v", got, expected)
		}
	})
}

func TestRunOutcome(t *testing.T) {
	read := goipparity.Command{Slug: "r", Floor: 1, Implemented: true, Args: []string{"r"}}
	readSetup := goipparity.Command{Slug: "s", Floor: 1, Implemented: true, Args: []string{"s"}, Setup: []string{"link add d0 type dummy"}}
	write := goipparity.Command{Slug: "w", Floor: 3, Implemented: true, Write: true, Args: []string{"w"}, Setup: []string{"try link del d9"}}
	mon := goipparity.Command{Slug: "m", Implemented: true, Monitor: true, Canary: "c0", Args: []string{"monitor"}, Until: []string{"a"}}
	replay := goipparity.Command{Slug: "f", Implemented: true, Monfile: true, Args: []string{"monitor", "file", "x.nl"}}
	oks := []Try{{"w", "ip_a", []int{0}}, {"w", "goip", []int{0}}, {"w", "ip_b", []int{0}}}
	tests := []struct {
		description string
		rows        []goipparity.Command
		rcs         []answer
		keepGoing   bool
		expected    Result
	}{
		{"boundary: no rows", nil, nil, false, Result{}},
		{"positive: two rows", []goipparity.Command{read, write}, nil, false, Result{Rows: 2, Tries: oks}},
		{"negative: a missed floor stops the run", []goipparity.Command{read, write}, []answer{{"r.goip", 1}}, false,
			Result{Rows: 1, Stopped: true, Missed: []Missed{{"parity/r.goip", "said r.goip"}}}},
		{"corner: and with KeepGoing it does not", []goipparity.Command{read, write}, []answer{{"r.goip", 1}}, true,
			Result{Rows: 2, Missed: []Missed{{"parity/r.goip", "said r.goip"}}, Tries: oks}},
		{"negative: a refused step skips a read row whole", []goipparity.Command{readSetup}, []answer{{"topo", 1}}, false,
			Result{Rows: 1, SetupRefused: []string{"s"}, Refused: []string{"ip -n goipw link add d0 type dummy"}}},
		{"boundary: a try that fails on every side", []goipparity.Command{write}, []answer{{"topo", 1}}, false,
			Result{Rows: 1, Tries: []Try{{"w", "ip_a", []int{1}}, {"w", "goip", []int{1}}, {"w", "ip_b", []int{1}}}}},
		{"negative: a timed-out capture is missed", []goipparity.Command{read}, []answer{{"r.ip_a", NoExit}}, true,
			Result{Rows: 1, Missed: []Missed{{"parity/r.ip_a", "said r.ip_a"}}}},
		{"negative: no ip for a monitor row", []goipparity.Command{mon}, []answer{{"dirname", 1}}, false,
			Result{Rows: 1, Stopped: true, Missed: []Missed{{"parity/m", "no ip on the guest PATH"}}}},
		{"negative: no goip for a monitor row", []goipparity.Command{mon}, []answer{{"mkdir", 1}}, false,
			Result{Rows: 1, Stopped: true, Missed: []Missed{{"parity/m", "no goip on the guest PATH"}}}},
		{"negative: a monitor file that is not there", []goipparity.Command{replay}, []answer{{"test -r", 1}}, false,
			Result{Rows: 1, Stopped: true, Missed: []Missed{{"parity/f", "the input x.nl is not readable"}}}},
		{"corner: a row goip lacks counts as run", []goipparity.Command{{Slug: "n", Name: "no such"}}, nil, false,
			Result{Rows: 1, Skipped: []string{"n (no such)"}}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, err := testRunner(&fake{rcs: tt.rcs}, tt.keepGoing).Run(tt.rows, noProgress)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(*got, tt.expected) {
				t.Errorf("got %+v\nexpected %+v", *got, tt.expected)
			}
		})
	}
	t.Run("corner: a refused step skips only its side", func(t *testing.T) {
		row := write
		row.Setup = []string{"link add d0 type dummy"}
		f := &onceRefused{}
		got, err := New(Config{}, f, nil, io.Discard).Run([]goipparity.Command{row}, noProgress)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.SetupRefused, []string{"w.goip"}) || f.writes != 2 {
			t.Errorf("refused %v with %d writes, expected [w.goip] with 2", got.SetupRefused, f.writes)
		}
	})
}

// onceRefused refuses the second topo step it sees.
type onceRefused struct{ topos, writes int }

func (o *onceRefused) Run(command string, _ time.Duration) (int, string, error) {
	switch {
	case strings.Contains(command, " topo "):
		o.topos++
		if o.topos == 2 {
			return 1, "", nil
		}
	case strings.Contains(command, " write "):
		o.writes++
	}
	return 0, "", nil
}

type badWriter struct{}

func (badWriter) Write([]byte) (int, error) { return 0, errFake }

func TestRunErrors(t *testing.T) {
	row := []goipparity.Command{{Slug: "w", Floor: 2, Implemented: true, Write: true, Args: []string{"w"},
		Setup: []string{"peer p", "try link del d0"}}}
	badProgress := func(int, string) error { return errFake }
	tests := []struct {
		description string
		ex          *fake
		timing      *Timing
		log         io.Writer
		progress    func(int, string) error
		expected    error
	}{
		{"negative: the namespace can't be made", &fake{rcs: []answer{{"ns-add", 2}}}, nil, io.Discard, noProgress, errNoNamespace},
		{"negative: ns-add can't be run", &fake{fail: "ns-add"}, nil, io.Discard, noProgress, errFake},
		{"negative: a plain step can't be run", &fake{fail: "netns add"}, nil, io.Discard, noProgress, errFake},
		{"negative: a tolerated step can't be run", &fake{fail: "topo"}, nil, io.Discard, noProgress, errFake},
		{"negative: the settle wait can't be run", &fake{fail: "wait-linkwatch"}, nil, io.Discard, noProgress, errFake},
		{"negative: the capture can't be run", &fake{fail: " write "}, nil, io.Discard, noProgress, errFake},
		{"negative: the transcript can't be written", &fake{}, nil, badWriter{}, noProgress, errFake},
		{"negative: the timing log can't be written", &fake{}, NewTiming(badWriter{}), io.Discard, noProgress, errFake},
		{"negative: progress can't be written", &fake{}, nil, io.Discard, badProgress, errFake},
		{"positive: nothing wrong", &fake{}, nil, io.Discard, noProgress, nil},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if _, err := New(Config{}, tt.ex, tt.timing, tt.log).Run(row, tt.progress); !errors.Is(err, tt.expected) {
				t.Errorf("err = %v, expected %v", err, tt.expected)
			}
		})
	}
}

// TestWholeTable runs the real table with nothing behind it: every row must
// give its three captures, each under its own name.
func TestWholeTable(t *testing.T) {
	f := &fake{}
	rows := goipparity.Commands()
	res, err := testRunner(f, false).Run(rows, noProgress)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]int{}
	for _, c := range f.ran {
		w := strings.Fields(c)
		if w[0] != nlcap {
			continue
		}
		switch w[1] {
		case "capio", "write":
			names[w[6]]++
		case "mon":
			names[w[4]]++
		}
	}
	missing := 0
	for i := range rows {
		for _, s := range goipparity.Sides() {
			if names[rows[i].Slug+"."+s] != 1 {
				missing++
			}
		}
	}
	tests := []struct {
		description   string
		got, expected int
	}{
		{"positive: every row is run", res.Rows, len(rows)},
		{"positive: every side of every row is captured once", missing, 3 * len(res.Skipped)},
		{"negative: no step is refused for its form", len(res.SetupRefused), 0},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if tt.got != tt.expected {
				t.Errorf("got %d, expected %d", tt.got, tt.expected)
			}
		})
	}
}
