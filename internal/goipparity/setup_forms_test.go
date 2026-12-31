//go:build goip_write

package goipparity

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The ways a Setup step or the driver's forms are refused.
var (
	errEmptyStep    = errors.New("an empty step")
	errBareTry      = errors.New("a bare try")
	errNestedTry    = errors.New("a try inside a try")
	errNoDriverForm = errors.New("no driver form")
)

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

// ipObjectIndex is the index of the word after ip's leading options in f:
// each word starting with "-", and -f or -family with its value. It stops
// at f's last word, so a step of options alone ends on an option, which
// ipObject then refuses.
func ipObjectIndex(f []string) int {
	i := 0
	for i < len(f)-1 && strings.HasPrefix(f[i], "-") {
		if (f[i] == "-f" || f[i] == "-family") && i < len(f)-2 {
			i++ // the family is the option's value
		}
		i++
	}
	return i
}

// setupStepForm checks one Setup step: a driver keyword with its words, a
// `try` of a step that is not itself a try, or an ip object after ip's
// options (`-f FAMILY` with its value).
func setupStepForm(step string, keywords []string) error {
	f := strings.Fields(step)
	if len(f) == 0 {
		return errEmptyStep
	}
	if f[0] == "try" {
		if len(f) == 1 {
			return fmt.Errorf("%w: %q", errBareTry, step)
		}
		if f[1] == "try" {
			return fmt.Errorf("%w: %q", errNestedTry, step)
		}
		f = f[1:]
	}
	if slices.Contains(keywords, f[0]) {
		return nil
	}
	if ipObject(f[ipObjectIndex(f)]) == "" {
		return fmt.Errorf("%w for %q", errNoDriverForm, step)
	}
	return nil
}

func TestSetupStepForms(t *testing.T) {
	keywords := SetupKeywords()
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
	t.Run("corner: every Setup step of the real table has a driver form and no shell syntax", func(t *testing.T) {
		n := 0
		for _, c := range Commands() {
			for _, step := range c.Setup {
				n++
				if err := setupStepForm(step, keywords); err != nil {
					t.Errorf("%s: %v", c.Slug, err)
				}
				if strings.ContainsAny(step, rdShellCharsCst) {
					t.Errorf("%s: step %q holds one of %q", c.Slug, step, rdShellCharsCst)
				}
			}
		}
		if n == 0 {
			t.Error("no Setup steps read")
		}
	})
}

func TestIPObjectIndex(t *testing.T) {
	tests := []struct {
		description string
		step        string
		expected    int
	}{
		{"positive: no options", "link add d0 type dummy", 0},
		{"positive: one option", "-6 route add 2001:db8::/64 dev d0", 1},
		{"positive: -f takes its value", "-f inet6 route show", 2},
		{"positive: -family takes its value", "-family mpls route show", 2},
		{"negative: a word after the object is not skipped", "route add -6", 0},
		{"boundary: empty", "", 0},
		{"boundary: one option alone stops on it", "-6", 0},
		{"corner: -f with no value after it stops on its last word", "-f inet6", 1},
		{"corner: options before -f", "-d -f inet route show", 3},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := ipObjectIndex(strings.Fields(tc.step)); got != tc.expected {
				t.Errorf("ipObjectIndex(%q) = %d, expected %d", tc.step, got, tc.expected)
			}
		})
	}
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
