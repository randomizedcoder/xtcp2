package goip

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
)

// ipObjectsCst is ip/ip.c's cmds[] in 7.3.0, transcribed apart from objects.
const ipObjectsCst = "address addrlabel maddress route rule neighbor BRITISH ntable ntbl link l2tp " +
	"fou ila macsec tunnel tunl tuntap tap token tcpmetrics tcp_metrics monitor xfrm mroute mrule " +
	"netns netconf vrf sr nexthop mptcp ioam help stats"

// ipObjects is ipObjectsCst with the alias row spelled as objects spells it.
func ipObjects(t *testing.T) []string {
	t.Helper()
	for i := range objects {
		if objects[i].aliasOf == "neighbor" {
			return strings.Fields(strings.Replace(ipObjectsCst, "BRITISH", objects[i].name, 1))
		}
	}
	t.Fatal("no alias of neighbor")
	return nil
}

// TestObjectOrder holds the object table to ip.c's, row for row.
//
// go test ./internal/goip/ -run TestObjectOrder
func TestObjectOrder(t *testing.T) {
	got := make([]string, len(objects))
	for i := range objects {
		got[i] = objects[i].name
	}
	if want := ipObjects(t); !slices.Equal(got, want) {
		t.Errorf("object order\n got %q\nwant %q", got, want)
	}
}

// TestObjectAbbreviations checks which object a word means.
//
// go test ./internal/goip/ -run TestObjectAbbreviations
func TestObjectAbbreviations(t *testing.T) {
	tests := []struct {
		description string
		arg         string
		expected    string
		err         error
	}{
		{description: "positive: a is address", arg: "a", expected: "address"},
		{description: "positive: r is route, before rule", arg: "r", expected: "route"},
		{description: "positive: m is maddress, before macsec and monitor", arg: "m", expected: "maddress"},
		{description: "positive: t is tunnel, before token", arg: "t", expected: "tunnel"},
		{description: "positive: s is sr, before stats", arg: "s", expected: "sr"},
		{description: "positive: h is help", arg: "h", expected: "help"},
		{description: "negative: a word of no object", arg: "frob", err: ErrUnknownObject},
		{description: "negative: case matters", arg: "Help", err: ErrUnknownObject},
		{description: "negative: an empty word", arg: "", err: ErrUnknownObject},
		{description: "boundary: the whole word", arg: "stats", expected: "stats"},
		{description: "boundary: one letter past the word", arg: "statsx", err: ErrUnknownObject},
		{description: "boundary: the shortest nexthop", arg: "nex", expected: "nexthop"},
		{description: "boundary: two letters are neighbor", arg: "ne", expected: "neighbor"},
		{description: "corner: tcp folds to the canonical spelling", arg: "tcp", expected: "tcp_metrics"},
		{description: "corner: mr is mroute, before mrule", arg: "mr", expected: "mroute"},
		{description: "corner: tun is tunnel, before tunl and tuntap", arg: "tun", expected: "tunnel"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, err := ObjectOf([]string{tt.arg})
			if got != tt.expected || !errors.Is(err, tt.err) {
				t.Errorf("ObjectOf(%q) = %q, %v; expected %q, %v", tt.arg, got, err, tt.expected, tt.err)
			}
		})
	}
	t.Run("corner: every prefix of every object is ip.c's first match", func(t *testing.T) {
		names := ipObjects(t)
		for _, n := range names {
			for l := 1; l <= len(n); l++ {
				want := slices.IndexFunc(names, func(s string) bool { return strings.HasPrefix(s, n[:l]) })
				if got := objectIndex(n[:l]); got != want {
					t.Errorf("%q is row %d, expected %d (%s)", n[:l], got, want, names[want])
				}
			}
		}
	})
}

// TestHelpObject checks `ip help`: usage on stderr, exit 255.
//
// go test ./internal/goip/ -run TestHelpObject
func TestHelpObject(t *testing.T) {
	tests := []struct {
		description string
		args        []string
		expected    int
		stderr      bool
	}{
		{"positive: help", []string{"help"}, ExitMinusOne, true},
		{"negative: a longer word is no object", []string{"helpx"}, ExitUsage, false},
		{"boundary: its first letter", []string{"h"}, ExitMinusOne, true},
		{"corner: do_help ignores its arguments", []string{"help", "frob"}, ExitMinusOne, true},
	}
	t.Setenv("GOIP_REPLAY", addrShowDir+"v6_dadfailed/netlink_route_getaddr.pcap")
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			var out, errOut bytes.Buffer
			got := Run(tt.args, &out, &errOut)
			if got != tt.expected || out.Len() != 0 || (errOut.String() == usage) != tt.stderr {
				t.Errorf("Run(%q) = %d, stdout %q, stderr %q; expected %d", tt.args, got, out.String(), errOut.String(), tt.expected)
			}
		})
	}
}

// TestProbe checks which error a form gets with nothing to read.
//
// go test ./internal/goip/ -run TestProbe
func TestProbe(t *testing.T) {
	tests := []struct {
		description string
		args        string
		expected    error
		// served is any outcome that is not a refusal.
		served bool
	}{
		{description: "positive: a served form asks for a reply", args: "link show", expected: ErrNoReplay},
		{description: "positive: a served selector", args: "route show table all", expected: ErrNoReplay},
		{description: "positive: an empty address dump", args: "-br addr showdump", expected: nil},
		{description: "positive: an empty route dump with an abbreviated verb", args: "-j route showd", expected: nil},
		{description: "positive: -help ends the options", args: "-help", expected: nil},
		{description: "negative: an option with no render", args: "-resolve link show", expected: ErrNotImplemented},
		{description: "negative: an unknown option is not a refusal", args: "-frob link show", served: true},
		{description: "negative: an unknown object", args: "frob show", expected: ErrUnknownObject},
		{description: "negative: an unknown xfrm object", args: "xfrm frob", expected: ErrXfrmUsage},
		{description: "boundary: no arguments", args: "", expected: ErrNoObject},
		{description: "boundary: one -s is served", args: "-s link show", expected: ErrNoReplay},
		{description: "boundary: so are two", args: "-s -s link show", expected: ErrNoReplay},
		{description: "corner: an option missing its value is not a refusal", args: "-loops", served: true},
		{description: "corner: a family no object serves", args: "-B link show", expected: ErrNotImplemented},
		{description: "positive: a batch is served, and its file is not read", args: "-batch /nonexistent", expected: nil},
		{description: "negative: netns exec runs a program", args: "netns exec x true", expected: ErrNotImplemented},
		{description: "boundary: netns list asks nothing without names", args: "netns list", served: true},
		{description: "corner: netns monitor does not wait", args: "netns monitor", expected: ErrNoReplay},
		{description: "corner: netns pids opens no namespace", args: "netns pids nosuch", expected: ErrNoReplay},
		{description: "corner: netns identify reads no /proc", args: "netns identify", expected: ErrNoReplay},
		{description: "corner: nor does netns cookie", args: "netns cookie", expected: ErrNoReplay},
		{description: "corner: nor does vrf identify", args: "vrf identify", expected: ErrNoReplay},
		{description: "corner: -n enters nothing", args: "-n nosuch link show", expected: ErrNoReplay},
		{description: "corner: a second -s where ip reads one", args: "-s -s tunnel show", served: true},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			err := Probe(strings.Fields(tt.args))
			if tt.served {
				if errors.Is(err, ErrNotImplemented) {
					t.Errorf("Probe(%q) = %v, expected no refusal", tt.args, err)
				}
				return
			}
			if !errors.Is(err, tt.expected) {
				t.Errorf("Probe(%q) = %v, expected %v", tt.args, err, tt.expected)
			}
		})
	}
}
