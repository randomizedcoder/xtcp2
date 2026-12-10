package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestW4Families holds the l2tp, fouwrite and ilaobj rows to what each pins.
func TestW4Families(t *testing.T) {
	fams := map[string]func() []row{"l2tp": l2tpFamily, "fouwrite": fouwriteFamily, "ilaobj": ilaobjFamily}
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
			if (r.Proto != "generic" && r.Proto != "generic+route") || len(r.Modules) == 0 {
				t.Errorf("%s: proto %q modules %v", r.ID, r.Proto, r.Modules)
			}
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
		expected    string // cmd|rc|refuser|errno
	}{
		{"positive: a UDP tunnel", "l2tp/add-tunnel", l2tpTunnel + "|0|none|"},
		{"positive: a fou port", "fouwrite/add-ipip", "ip fou add port 5555 ipproto 4|0|none|"},
		{"positive: an ila mapping", "ilaobj/add", "ip ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 dev d0|0|none|"},
		{"negative: a duplicate session in an IP tunnel", "l2tp/err-dup-session-ip", "ip l2tp add session tunnel_id 2 session_id 5 peer_session_id 5|2|kernel|EEXIST"},
		{"negative: no port still sends (FO6)", "fouwrite/err-no-port", "ip fou add ipproto 4|2|kernel|EINVAL"},
		{"negative: no loc still sends, rc 0 (IL3)", "ilaobj/err-no-loc", "ip ila add loc_match 2001:db8:1:9|0||"},
		{"boundary: tunnel_id 4294967295", "l2tp/tunnel-id-max", "ip l2tp add tunnel tunnel_id 4294967295 peer_tunnel_id 1 encap ip local 127.0.0.1 remote 127.0.0.1|0|none|"},
		{"boundary: port 65535", "fouwrite/port-max", "ip fou add port 65535 ipproto 47|0|none|"},
		{"corner: a duplicate UDP session is acked (L2-6)", "l2tp/dup-session-udp", l2tpSess2 + "|0|none|"},
		{"corner: the carried cookie (L2-2)", "l2tp/cookie-carry", "ip l2tp show session|0|none|"},
		{"corner: every ila del exits 0", "ilaobj/del-missing", "ip ila del loc_match 2001:db8:9:9|0||"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy), r.Expect.Errno}, "|")
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	if n := len(byID); n != 81 {
		t.Errorf("%d rows, want 81", n)
	}
}
