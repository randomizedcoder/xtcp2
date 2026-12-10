package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestW3Families holds the macsec and vrf rows to what each pins.
func TestW3Families(t *testing.T) {
	fams := map[string]func() []row{"macsec": macsecFamily, "vrf": vrfFamily}
	byID := map[string]row{}
	for name, fn := range fams {
		rows := fn()
		if err := checkRows(rows); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		classes := map[string]int{}
		for _, r := range rows {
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
		expected    string // cmd|rc|refuser|errno|readbacks
	}{
		{"positive: a macsec link reads back both ways", "macsec/link-add", "ip link add link d0 ms0 type macsec port 1|0|none||show,link"},
		{"positive: a tx SA reads back the show", "macsec/tx-sa-add", "ip macsec add ms0 tx sa 0 pn 1 on key 01 " + msKey128 + "|0|none||show"},
		{"positive: three VRFs", "vrf/show", "ip vrf show|0|none||"},
		{"negative: the same tx SA twice is EBUSY", "macsec/err-dup-tx-sa", "ip macsec add ms0 tx sa 0 pn 1 on key 01 " + msKey128 + "|2|kernel|EBUSY|show"},
		{"negative: sa 4 after the family lookup", "macsec/err-sa-4", "ip macsec add ms0 tx sa 4 pn 1 on key 01 " + msKey128 + "|255|ack-then-fail||"},
		{"negative: two VRF names (MV2)", "vrf/err-two-names", "ip vrf show vrf0 vrf1|255|iproute2||"},
		{"boundary: window 4294967295 is ip's sentinel (MS3)", "macsec/window-max", "ip link add link d0 ms0 type macsec port 1 replay on window 4294967295|1|||show,link"},
		{"boundary: table 4294967295", "vrf/table-max", "ip vrf show vrf1|0|none||"},
		{"corner: address without port (MS2)", "macsec/address-noport", "ip link add link d0 ms0 type macsec address 02:00:00:00:00:09|0|none||show,link"},
		{"corner: -j vrf show NAME prints text (MV1)", "vrf/json-name", "ip -j vrf show vrf0|0|none||"},
		{"corner: vrf show default after an ignored ENODEV", "vrf/default", "ip vrf show default|0|kernel-ignored|ENODEV|"},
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
		{"positive: every macsec row captures genl and route and loads macsec", func(r row) bool {
			return !strings.HasPrefix(r.ID, "macsec/") || (r.Proto == "generic+route" && len(r.Modules) == 1 && r.Modules[0] == "macsec")
		}},
		{"corner: the macsec parent has a fixed MAC, so the SCI is stable", func(r row) bool {
			return !strings.HasPrefix(r.ID, "macsec/") || len(r.Pre) == 0 || strings.Contains(r.Pre[0].Cmd, "address 02:00:00:00:00:10")
		}},
		{"negative: a del of an SA sets it off first, unless it pins the EBUSY", func(r row) bool {
			return !strings.Contains(r.Cmd, "macsec del") || r.ID == "macsec/err-del-active" || r.ID == "macsec/rx-sc-del" ||
				r.ID == "macsec/err-del-missing" || strings.Contains(r.Pre[len(r.Pre)-1].Cmd, " off")
		}},
		{"boundary: at most two setup steps", func(r row) bool { return len(r.Pre) <= 2 }},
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
	if n := len(macsecFamily()) + len(vrfFamily()); n != 77 {
		t.Errorf("%d rows, want 77", n)
	}
}
