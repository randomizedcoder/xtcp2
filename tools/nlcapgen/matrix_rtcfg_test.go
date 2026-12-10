package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestRtcfgFamilies holds the W1 families' rows to what each pins.
func TestRtcfgFamilies(t *testing.T) {
	fams := map[string]func() []row{
		"addrlabel": addrlabelFamily, "ntable": ntableFamily, "netconf": netconfFamily,
		"token": tokenFamily, "nsid": nsidFamily,
	}
	byID := map[string]row{}
	for name, fn := range fams {
		rows := fn()
		if err := checkRows(rows); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		classes := map[string]int{}
		for _, r := range rows {
			if !strings.HasPrefix(r.ID, name+"/") {
				t.Errorf("%s: row %s is outside its family", name, r.ID)
			}
			classes[strings.SplitN(r.Desc, ":", 2)[0]]++
			byID[r.ID] = r
		}
		for _, c := range []string{"positive", "negative", "boundary", "corner"} {
			if classes[c] == 0 {
				t.Errorf("%s has no %s row", name, c)
			}
		}
	}
	rc := func(r row) string {
		if r.Expect.RC == nil {
			return "-"
		}
		return fmt.Sprint(*r.Expect.RC)
	}
	cases := []struct {
		description string
		id          string
		expected    string // cmd, rc, refuser, errno, readbacks
	}{
		// positive
		{"positive: the default addrlabel table", "addrlabel/list", "ip addrlabel list|0|none||"},
		{"positive: an add reads the table back", "addrlabel/add", "ip addrlabel add prefix 2001:db8::/32 label 100|0|none||list"},
		{"positive: a per-device ntable change reads the device back", "ntable/chg-queue", "ip ntable change name arp_cache dev d0 queue 7|0|none||dev"},
		{"positive: a token set reads it back", "token/set", "ip token set ::1:2 dev v0|0|none||get"},
		{"positive: list-id with two peers", "nsid/list", "ip netns list-id|0|none||"},
		// negative
		{"negative: an IPv4 addrlabel prefix fails kernel policy (RA2)", "addrlabel/err-add-v4",
			"ip addrlabel add prefix 10.0.0.0/8 label 5|2|kernel|ERANGE|list"},
		{"negative: a table-level ntable change outside init_net", "ntable/err-chg-thresh-netns",
			"ip ntable change name arp_cache thresh1 1|2|kernel|ENOENT|table"},
		{"negative: netconf dev all is a device lookup the kernel refuses", "netconf/err-dev-all", "ip -6 netconf show dev all|1|kernel|ENODEV|"},
		{"negative: a token on lo", "token/err-set-lo", "ip token set ::1 dev lo|2|kernel|EINVAL|"},
		{"negative: nsid -1 names (null) (RS1)", "nsid/err-list-nsid-neg", "ip netns list-id nsid -1|255|ack-then-fail||"},
		// boundary
		{"boundary: label 0xfffffffe reads back as JSON", "addrlabel/label-max",
			"ip addrlabel add prefix 2001:db8:1::/48 label 0xfffffffe|0|none||json"},
		{"boundary: queue 4294967295 is acked (RT5)", "ntable/chg-queue-max",
			"ip ntable change name arp_cache dev d0 queue 4294967295|0|none||dev"},
		{"boundary: nsid 2147483647", "nsid/set-max", "ip netns set $(cat " + nsidKey + "a) 2147483647|0|none||list"},
		// corner
		{"corner: del with the wrong label deletes (RA1)", "addrlabel/del-wrong-label",
			"ip addrlabel del prefix 2001:db8::/32 label 7|0|none||list"},
		{"corner: -j -4 netconf with a dev prints text (RN1)", "netconf/json-dev-lo", "ip -j -4 netconf show dev lo|0|none||"},
		{"corner: the second token dev is dropped (RK1)", "token/two-devs", "ip token set ::5 dev v0 dev v1|0|none||list"},
		{"corner: JSON drops current-nsid unassigned (RS6)", "nsid/json-list-target", "ip -j netns list-id target-nsid 7|0|none||"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			var rbs []string
			for _, rb := range r.Readback {
				rbs = append(rbs, rb.Name)
			}
			got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy), r.Expect.Errno, strings.Join(rbs, ",")}, "|")
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	props := []struct {
		description string
		check       func(r row) bool
	}{
		{"positive: every netconf row loads mpls_router, so the dump is the same on every boot", func(r row) bool {
			return !strings.HasPrefix(r.ID, "netconf/") || (len(r.Modules) == 1 && r.Modules[0] == "mpls_router")
		}},
		{"positive: a peer's pid comes from its own pre step's file", func(r row) bool {
			return !strings.Contains(r.Cmd, nsidKey) || (len(r.Pre) == 1 && strings.Contains(r.Pre[0].Cmd, "peer() {"))
		}},
		{"negative: a row refused before the wire reads nothing that needs a write", func(r row) bool {
			return r.Expect.RefusedBy != refIproute2 || r.Expect.Match == nil
		}},
		{"corner: every setup is outside the capture, in at most two steps", func(r row) bool { return len(r.Pre) <= 2 }},
		{"corner: every nsid row runs alone, so list-id sees no other row's namespace", func(r row) bool {
			return !strings.HasPrefix(r.ID, "nsid/") || r.Serial
		}},
	}
	for _, p := range props {
		t.Run(p.description, func(t *testing.T) {
			for id, r := range byID {
				if !p.check(r) {
					t.Errorf("%s: %s", id, r.Cmd)
				}
			}
		})
	}
	counts := map[string]int{"addrlabel": 41, "ntable": 30, "netconf": 24, "token": 29, "nsid": 26}
	for name, want := range counts {
		if got := len(fams[name]()); got != want {
			t.Errorf("%s: %d rows, want %d", name, got, want)
		}
	}
}

// TestNsidPeers holds the peer helper's shell to its contract.
func TestNsidPeers(t *testing.T) {
	cases := []struct {
		description string
		got         string
		expected    string
	}{
		{"positive: one peer per name, in order", nsidPeers("a", "b")[strings.LastIndex(nsidPeers("a", "b"), "}"):], "}; peer a; peer b"},
		{"boundary: no names defines the function only", nsidPeers()[strings.LastIndex(nsidPeers(), "}"):], "}"},
		{"corner: the pid file is keyed by the namespace's inode", nsidPid("a"),
			"$(cat /tmp/nlcap-nsid-$(readlink /proc/self/ns/net | tr -dc 0-9)-a)"},
		{"negative: the peer leaves no output on the step's stdout", fmt.Sprint(strings.Contains(nsidPeers("a"), ">/dev/null 2>&1 &")), "true"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.expected {
				t.Errorf("got %q, want %q", tc.got, tc.expected)
			}
		})
	}
}
