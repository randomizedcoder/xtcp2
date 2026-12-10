package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestW7Families holds the tcpm and mptcpwrite rows to what each pins.
func TestW7Families(t *testing.T) {
	fams := map[string]func() []row{"tcpm": tcpmFamily, "mptcpwrite": mptcpwriteFamily}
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
		expected    string // cmd|rc|refuser|errno|proto
	}{
		{"positive: every entry after real connections", "tcpm/show", "ip tcp_metrics show|0|none||generic"},
		{"positive: an endpoint, captured with the route socket for dev", "mptcpwrite/add-subflow", "ip mptcp endpoint add 10.0.0.1 id 1 subflow backup fullmesh|0|none||generic+route"},
		{"negative: an exact miss is ESRCH (TM4)", "tcpm/err-miss", "ip tcp_metrics show 10.9.9.9|2|kernel|ESRCH|generic"},
		{"negative: id 256", "mptcpwrite/err-id-256", "ip mptcp endpoint add 10.0.0.1 id 256|255|||generic+route"},
		{"boundary: no entries", "tcpm/show-empty", "ip tcp_metrics show|0|none||generic"},
		{"boundary: id 255", "mptcpwrite/id-255", "ip mptcp endpoint add 10.0.0.1 id 255 signal|0|none||generic+route"},
		{"corner: -j show ADDR prints text (TM1)", "tcpm/json-addr", "ip -j tcp_metrics show 127.0.0.2|0|none||generic"},
		{"corner: nofullmesh also clears backup (MP8)", "mptcpwrite/change-nofullmesh", "ip mptcp endpoint change id 1 nofullmesh|0|none||generic+route"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			if got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy), r.Expect.Errno, r.Proto}, "|"); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	t.Run("positive: every tcpm row with entries makes its connections in one step", func(t *testing.T) {
		for id, r := range byID {
			if strings.HasPrefix(id, "tcpm/") && len(r.Pre) > 1 {
				t.Errorf("%s has %d steps", id, len(r.Pre))
			}
		}
	})
	if n := len(byID); n != 46 {
		t.Errorf("%d rows, want 46", n)
	}
}
