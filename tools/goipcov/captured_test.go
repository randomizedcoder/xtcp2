//go:build goip_write

package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/goipparity"
)

// sigsOf is countCorpus's signature set for ws rows running cmds.
func sigsOf(t *testing.T, cmds ...string) map[string]bool {
	t.Helper()
	files := map[string]string{}
	names := make([]string, 0, len(cmds))
	for i, c := range cmds {
		f := "7_3_1/ws/x/r" + string(rune('a'+i)) + "/cmd.json"
		files[f] = `{"cmd": "` + c + `"}`
		names = append(names, f)
	}
	_, sigs, err := countCorpus(names, fakeFS(files))
	if err != nil {
		t.Fatalf("countCorpus: %v", err)
	}
	return sigs
}

func TestRowCaptured(t *testing.T) {
	row := func(s string) goipparity.Command {
		return goipparity.Command{Name: s, Args: strings.Fields(s)}
	}
	tests := []struct {
		description string
		row         goipparity.Command
		ws          []string // the cmd of each workbench row
		expected    bool
	}{
		// positive
		{"positive: the same words", row("xfrm state list"), []string{"ip xfrm state list"}, true},
		{"positive: an abbreviated object and global options", row("-6 a show"), []string{"ip -6 address show"}, true},
		{"positive: show, list and lst are one verb", row("addrlabel list"), []string{"ip addrlabel lst"}, true},
		{"positive: a NeedsDev row matches any device",
			goipparity.Command{Name: "addr show dev", Args: []string{"addr", "show", "dev"}, NeedsDev: true},
			[]string{"ip addr show dev d0"}, true},
		{"positive: the program's path does not matter", row("link show"), []string{"/run/current-system/sw/bin/ip link show"}, true},
		{"positive: the options are a set", row("-s -j link show"), []string{"ip -j -s link show"}, true},
		// negative
		{"negative: a different verb", row("l2tp show tunnel"), []string{"ip l2tp add tunnel tunnel_id 1"}, false},
		{"negative: a different object, same verb", row("rule show"), []string{"ip mrule show"}, false},
		{"negative: a different global option", row("-6 route show"), []string{"ip -4 route show"}, false},
		{"negative: another tool's same words", row("link show"), []string{"bridge link show"}, false},
		{"negative: a trailing word the capture lacks", row("link show up"), []string{"ip link show"}, false},
		// boundary
		{"boundary: no workbench rows at all", row("mroute show"), nil, false},
		{"boundary: a bare object", row("netconf"), []string{"ip netconf"}, true},
		// corner
		{"corner: a value-only difference is captured", row("netns set c1set 7"), []string{"ip netns set c1set 9"}, true},
		{"corner: a batch run is not used for matching", row("link show"), []string{"ip -batch f"}, false},
		{"corner: an option's value is not the object",
			row("-n link link show"), []string{"ip -n ns1 link show"}, true},
		{"corner: a word without a digit is a keyword, not a value", row("link show dev lo"), []string{"ip link show dev d0"}, false},
		{"corner: a monitor helper runs no ip argv", row("monitor link"), []string{"xtcp2-nl-ipmon link"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := rowCaptured(tt.row, sigsOf(t, tt.ws...)); got != tt.expected {
				s, _ := signature(tt.row.Argv(rowDevCst))
				t.Errorf("rowCaptured = %v, expected %v (row signature %q, ws %v)", got, tt.expected, s, sigsOf(t, tt.ws...))
			}
		})
	}
}

func TestSignature(t *testing.T) {
	tests := []struct {
		description string
		args        []string
		expected    string
		ok          bool
	}{
		// positive
		{"positive: object canonical, verb normalised", []string{"a", "ls"}, " | address show", true},
		{"positive: lst is show", []string{"addrlabel", "lst"}, " | addrlabel show", true},
		{"positive: values are #", []string{"route", "add", "10.0.0.0/8", "dev", "d0"}, " | route add # dev #", true},
		// negative
		{"negative: no object", []string{"-s"}, "", false},
		{"negative: an unknown object", []string{"frob", "show"}, "", false},
		{"negative: a batch run", []string{"-b", "f"}, "", false},
		// boundary
		{"boundary: empty argv", nil, "", false},
		{"boundary: the object alone", []string{"netconf"}, " | netconf", true},
		// corner
		{"corner: --opt is -opt", []string{"--json", "link"}, "-json | link", true},
		{"corner: only the verb is normalised", []string{"link", "set", "s"}, " | link set s", true},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, ok := signature(tt.args)
			if got != tt.expected || ok != tt.ok {
				t.Errorf("signature(%q) = %q, %v; expected %q, %v", tt.args, got, ok, tt.expected, tt.ok)
			}
		})
	}
}

func TestCaptureRows(t *testing.T) {
	cmds := []goipparity.Command{
		{Name: "link show", Args: []string{"link", "show"}},
		{Name: "link show up", Args: []string{"link", "show", "up"}},
		{Name: "mroute show", Args: []string{"mroute", "show"}},
	}
	captured, uncaptured := captureRows(cmds, sigsOf(t, "ip link show", "ip xfrm state list"))
	tests := []struct {
		description string
		got         any
		expected    any
	}{
		{"positive: a captured row counts under its object", captured["link"], 1},
		{"negative: an uncaptured row is named", uncaptured["link"], []string{"link show up"}},
		{"boundary: an object with no capture lists every row", uncaptured["mroute"], []string{"mroute show"}},
		{"corner: a capture with no row adds nothing", captured["xfrm"], 0},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if !reflect.DeepEqual(tt.got, tt.expected) {
				t.Errorf("got %v, expected %v", tt.got, tt.expected)
			}
		})
	}
}
