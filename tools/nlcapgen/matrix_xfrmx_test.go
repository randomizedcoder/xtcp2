package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestXfrmxFamily(t *testing.T) {
	rows := xfrmxFamily()
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	classes := map[string]int{}
	byID := map[string]row{}
	for _, r := range rows {
		classes[strings.SplitN(r.Desc, ":", 2)[0]]++
		byID[r.ID] = r
	}
	for _, c := range []string{"positive", "negative", "boundary", "corner"} {
		if classes[c] == 0 {
			t.Errorf("no %s row", c)
		}
	}
	rc := func(r row) string {
		if r.Expect.RC == nil {
			return "-"
		}
		return fmt.Sprint(*r.Expect.RC)
	}
	tests := []struct {
		description string
		id          string
		expected    string // cmd|rc|refuser|errno|readbacks
	}{
		{"positive: the ESN control sends the high word (XW2)", "xfrmx/xw2-seq-hi-esn",
			"ip xfrm state add " + xfSD + " proto esp spi 0x142 flag esn replay-window 64 replay-seq-hi 5 " + xfEnc +
				"|0|none||ip xfrm state list"},
		{"positive: an index of the right direction reads the policy back (XW5)", "xfrmx/xw5-index-right-dir",
			"ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 dir out index 9|0|none||ip xfrm policy list"},
		{"negative: an unknown policy word is ip's duparg (XW1)", "xfrmx/xw1-policy-unknown-word",
			"ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 dir out frob|255|iproute2||"},
		{"negative: allocspi min above max is ip's exit 1 (XW4)", "xfrmx/xw4-allocspi-min-gt-max",
			"ip xfrm state allocspi " + xfSD + " proto esp min 0x300 max 0x200|1|iproute2||"},
		{"negative: an index of the wrong direction is the kernel's EINVAL (XW5)", "xfrmx/xw5-index-wrong-dir",
			"ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 dir out index 8|2|kernel|EINVAL|"},
		{"boundary: the repeated if_id (XW3)", "xfrmx/xw3-if-id-dup",
			"ip xfrm state add " + xfSD + " proto esp spi 0x150 if_id 1 if_id 2 " + xfEnc + "|0|none||ip xfrm state list"},
		{"corner: the high replay word without esn (XW2)", "xfrmx/xw2-seq-hi-no-esn",
			"ip xfrm state add " + xfSD + " proto esp spi 0x140 replay-seq-hi 5 " + xfEnc + "|0|none||ip xfrm state list"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			rbs := make([]string, 0, len(r.Readback))
			for _, rb := range r.Readback {
				rbs = append(rbs, rb.Cmd)
			}
			got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy), r.Expect.Errno,
				strings.Join(rbs, ",")}, "|")
			if got != tc.expected {
				t.Errorf("got %q, expected %q", got, tc.expected)
			}
		})
	}
	pres := []struct {
		description string
		id          string
		expected    []string
	}{
		{"positive: an update row makes the SA first", "xfrmx/state-update-mark",
			[]string{"ip xfrm state add " + xfSD + " proto esp spi 0x100 reqid 1 mode tunnel mark 7 mask 0xff " + xfEnc}},
		{"positive: a policy deleteall row makes the policy first", "xfrmx/policy-deleteall-dir", []string{xfPol}},
		{"negative: an add row starts from an empty SAD", "xfrmx/xw3-tfcpad-dup", nil},
		{"corner: deleteall with no filter has one SA to delete", "xfrmx/state-deleteall", []string{xfESP}},
	}
	for _, tc := range pres {
		t.Run(tc.description, func(t *testing.T) {
			var got []string
			for _, p := range byID[tc.id].Pre {
				got = append(got, p.Cmd)
			}
			if strings.Join(got, ";") != strings.Join(tc.expected, ";") {
				t.Errorf("got %q, expected %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: every row is NETLINK_XFRM with xfrmobj's modules", func(t *testing.T) {
		for _, r := range rows {
			if r.Proto != "xfrm" || strings.Join(r.Modules, " ") != "xfrm_user esp4 esp6 ah4 ah6" {
				t.Errorf("%s: proto %q modules %v", r.ID, r.Proto, r.Modules)
			}
		}
	})
	t.Run("corner: no row needs the shell to build its words", func(t *testing.T) {
		for _, r := range rows {
			if strings.Contains(r.Cmd, "$") {
				t.Errorf("%s: %s", r.ID, r.Cmd)
			}
		}
	})
	t.Run("boundary: the row count", func(t *testing.T) {
		if n := len(byID); n != len(rows) || n != 18 {
			t.Errorf("%d ids of %d rows, expected 18", n, len(rows))
		}
	})
}
