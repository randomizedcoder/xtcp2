//go:build goip_write

package goipparity

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// driverScriptCst is the parity driver, whose setup_step runs every Setup
// step.
const driverScriptCst = "../../nix/microvms/scripts/goip-parity.exp"

// driverKeywords are the Setup step forms of the driver's own, beside the
// ip objects: the words the row generators write first. TestSetupStepForms
// holds it equal to the driver's setup_keywords and setup_step's arms.
var driverKeywords = []string{"try", "sysctl", "netnsid", "peer", "tcp", "hmac", "modules", "tunhold",
	"tunhold-stop", "mrt", "smcroute"}

// ipObjects is ip.c's cmds table in its order (iproute2 v7.3.0, ip/ip.c
// :84-120). ip runs the first object the word is a prefix of, with
// matches(), so `l` is link and `l2` l2tp.
var ipObjects = []string{"address", "addrlabel", "maddress", "route", "rule", "neighbor", "neighbour", "ntable",
	"ntbl", "link", "l2tp", "fou", "ila", "macsec", "tunnel", "tunl", "tuntap", "tap", "token", "tcpmetrics",
	"tcp_metrics", "monitor", "xfrm", "mroute", "mrule", "netns", "netconf", "vrf", "sr", "nexthop", "mptcp",
	"ioam", "help", "stats"}

// ipObject is the object ip resolves word to, or "" for none. An empty
// word matches nothing, as matches() returns no match for one.
func ipObject(word string) string {
	if word == "" {
		return ""
	}
	for _, o := range ipObjects {
		if strings.HasPrefix(o, word) {
			return o
		}
	}
	return ""
}

// setupStepForm checks one Setup step: a driver keyword with its words, a
// `try` of a step that is not itself a try, or an ip object after ip's
// options (`-f FAMILY` with its value).
func setupStepForm(step string, keywords []string) error {
	f := strings.Fields(step)
	if len(f) == 0 {
		return fmt.Errorf("an empty step")
	}
	if f[0] == "try" {
		if len(f) == 1 {
			return fmt.Errorf("a bare try: %q", step)
		}
		if f[1] == "try" {
			return fmt.Errorf("a try inside a try: %q", step)
		}
		f = f[1:]
	}
	if f[0] != "try" && slices.Contains(keywords, f[0]) {
		return nil
	}
	for len(f) > 1 && strings.HasPrefix(f[0], "-") {
		if (f[0] == "-f" || f[0] == "-family") && len(f) > 2 {
			f = f[1:] // the family is the option's value
		}
		f = f[1:]
	}
	if ipObject(f[0]) == "" {
		return fmt.Errorf("no driver form for %q", step)
	}
	return nil
}

var (
	reDriverKeywords = regexp.MustCompile(`(?m)^set setup_keywords \{([^}]*)\}`)
	reDriverArm      = regexp.MustCompile(`\[lindex \$step 0\] eq "([a-z-]+)"`)
)

// driverForms reads the driver's setup_keywords list and the keywords
// setup_step's arms test, in file order.
func driverForms(script string) (keywords, arms []string, err error) {
	m := reDriverKeywords.FindStringSubmatch(script)
	if m == nil {
		return nil, nil, fmt.Errorf("no setup_keywords list")
	}
	keywords = strings.Fields(m[1])
	start := strings.Index(script, "proc setup_step {")
	if start < 0 {
		return nil, nil, fmt.Errorf("no setup_step")
	}
	body := script[start:]
	if end := strings.Index(body, "\n}\n"); end >= 0 {
		body = body[:end]
	}
	for _, a := range reDriverArm.FindAllStringSubmatch(body, -1) {
		arms = append(arms, a[1])
	}
	return keywords, arms, nil
}

// formsInSync reports the first keyword one list has and another lacks.
func formsInSync(goSide, keywords, arms []string) error {
	for _, l := range []struct {
		name string
		from []string
		to   []string
		toN  string
	}{
		{"the Go side", goSide, keywords, "setup_keywords"},
		{"setup_keywords", keywords, goSide, "the Go side"},
		{"setup_keywords", keywords, arms, "setup_step's arms"},
		{"setup_step's arms", arms, keywords, "setup_keywords"},
	} {
		for _, k := range l.from {
			if !slices.Contains(l.to, k) {
				return fmt.Errorf("%s has %q and %s lacks it", l.name, k, l.toN)
			}
		}
	}
	return nil
}

func TestSetupStepForms(t *testing.T) {
	b, err := os.ReadFile(driverScriptCst)
	if err != nil {
		t.Fatal(err)
	}
	keywords, arms, err := driverForms(string(b))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("positive: the Go side, setup_keywords and setup_step's arms agree", func(t *testing.T) {
		if err := formsInSync(driverKeywords, keywords, arms); err != nil {
			t.Error(err)
		}
	})
	sync := []struct {
		description string
		goSide      []string
		expected    string // the error, or "" for none
	}{
		{"corner: a keyword the Go side adds and the driver lacks is named", append(slices.Clone(driverKeywords), "frob"),
			`the Go side has "frob" and setup_keywords lacks it`},
		{"negative: a keyword the Go side drops is named", driverKeywords[1:],
			`setup_keywords has "try" and the Go side lacks it`},
	}
	for _, tc := range sync {
		t.Run(tc.description, func(t *testing.T) {
			got := ""
			if err := formsInSync(tc.goSide, keywords, arms); err != nil {
				got = err.Error()
			}
			if got != tc.expected {
				t.Errorf("got %q, expected %q", got, tc.expected)
			}
		})
	}
	tests := []struct {
		description string
		step        string
		expected    string // the error, or "" for a valid step
	}{
		{"positive: an ip object step", "link add d0 type dummy", ""},
		{"positive: an abbreviated object", "li add v1 type veth peer name v2", ""},
		{"positive: an ip option before the object", "-6 route add 2001:db8:2::/64 dev d0", ""},
		{"positive: a driver keyword", "sysctl net.ipv4.ip_forward 1", ""},
		{"positive: another driver keyword", "modules vrf", ""},
		{"positive: a tolerated ip step", "try li del v1", ""},
		{"positive: a tolerated driver keyword", "try sysctl net.ipv4.ip_forward 1", ""},
		{"negative: an unknown keyword", "frob x", `no driver form for "frob x"`},
		{"negative: a tolerated unknown", "try frob x", `no driver form for "try frob x"`},
		{"negative: a try inside a try", "try try li del v1", `a try inside a try: "try try li del v1"`},
		{"negative: a shell command", "echo x", `no driver form for "echo x"`},
		{"boundary: a bare try", "try", `a bare try: "try"`},
		{"boundary: an empty step", "", "an empty step"},
		{"corner: an option alone", "-6", `no driver form for "-6"`},
		{"corner: l2 is l2tp, an object", "l2 add tunnel tunnel_id 1 peer_tunnel_id 1 remote 192.0.2.2", ""},
		{"corner: -f takes the family as its value", "-f mpls route add 100 dev d0", ""},
		{"corner: -f with no object after its value", "-f mpls", `no driver form for "-f mpls"`},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got := ""
			if err := setupStepForm(tc.step, keywords); err != nil {
				got = err.Error()
			}
			if got != tc.expected {
				t.Errorf("got %q, expected %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: every Setup step of the real table has a driver form", func(t *testing.T) {
		n := 0
		for _, c := range Commands() {
			for _, step := range c.Setup {
				n++
				if err := setupStepForm(step, keywords); err != nil {
					t.Errorf("%s: %v", c.Slug, err)
				}
			}
		}
		if n == 0 {
			t.Error("no Setup steps read")
		}
	})
}

func TestIPObject(t *testing.T) {
	tests := []struct {
		description string
		word        string
		expected    string
	}{
		{"positive: the full word", "link", "link"},
		{"positive: l is link, the first object starting with l", "l", "link"},
		{"positive: a is address, ahead of addrlabel", "a", "address"},
		{"negative: a word no object starts with", "frob", ""},
		{"negative: longer than any object", "links", ""},
		{"boundary: empty", "", ""},
		{"corner: l2 is l2tp", "l2", "l2tp"},
		{"corner: n is neighbor, ahead of netns and nexthop", "n", "neighbor"},
		{"corner: ip is case-sensitive", "LINK", ""},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := ipObject(tc.word); got != tc.expected {
				t.Errorf("ipObject(%q) = %q, expected %q", tc.word, got, tc.expected)
			}
		})
	}
}
