package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestLinkaddrxFamily(t *testing.T) {
	rows := linkaddrxFamily()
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
	cases := []struct {
		description string
		id          string
		expected    string // cmd|rc|refuser|errno|modules|readback
	}{
		{"positive: nodad after the address", "linkaddrx/aw1-nodad-last",
			"ip addr add 2001:db8::1/64 dev d0 nodad|0|none|||ip -d address show dev d0"},
		{"positive: index 7", "linkaddrx/lw3-index",
			"ip link add d1 index 7 type dummy|0|none|||ip -d link show"},
		{"negative: a duplicate mtu is ip's invalid argument", "linkaddrx/lw1-mtu-dup-pos",
			"ip link set dev d0 mtu 1400 mtu 1300|255|iproute2|||ip -d link show"},
		{"negative: a 7-byte address on set is refused after the GETLINK", "linkaddrx/lw6-addr-set-7",
			"ip link set dev d0 address 00:11:22:33:44:55:66|1|ack-then-fail|||ip -d link show"},
		{"negative: /33 is ip's", "linkaddrx/aw4-plen-33",
			"ip addr add 192.0.2.1/33 dev d0|1|iproute2|||ip -d address show dev d0"},
		{"negative: master nosuch is the kernel's ENODEV (AW8)", "linkaddrx/aw8-master-nosuch",
			"ip link set dev d0 master nosuch|255|kernel|ENODEV||ip -d link show"},
		{"boundary: mtu -1 is the kernel's EINVAL (LW1)", "linkaddrx/lw1-mtu-neg1",
			"ip link set dev d0 mtu -1|2|kernel|EINVAL||ip -d link show"},
		{"boundary: group 2^31 is ip's (LW2)", "linkaddrx/lw2-group-2g",
			"ip link set dev d0 group 2147483648|255|iproute2|||ip -d link show"},
		{"corner: txqlen -1 is the kernel's ERANGE (LW1)", "linkaddrx/lw1-txqlen-dup",
			"ip link set dev d0 txqlen -1 txqlen 50|2|kernel|ERANGE||ip -d link show"},
		{"corner: the partial altname apply is EEXIST (LW8)", "linkaddrx/lw8-prop-partial",
			"ip link property add dev d0 altname a1 altname d0|2|kernel|EEXIST||ip -d link show"},
		{"corner: a vlan row loads 8021q (LW10)", "linkaddrx/lw10-qos-ingress-9",
			"ip link add link d0 name v11 type vlan id 11 ingress-qos-map 9:1|0|none||8021q|ip -d link show"},
		{"corner: add any is the kernel's ENOTSUP (AW5)", "linkaddrx/aw5-any",
			"ip addr add any dev d0|2|kernel|ENOTSUP||ip -d address show dev d0"},
		{"corner: brd + with no local is the kernel's EINVAL (AW3)", "linkaddrx/aw3-brd-plus-nolocal",
			"ip -4 addr add brd + dev d0|2|kernel|EINVAL||ip -d address show dev d0"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			rb := ""
			if len(r.Readback) > 0 {
				rb = r.Readback[0].Cmd
			}
			got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy), r.Expect.Errno,
				strings.Join(r.Modules, ","), rb}, "|")
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: every row's first step is the d0 fixture", func(t *testing.T) {
		for _, r := range rows {
			if len(r.Pre) == 0 || r.Pre[0].Cmd != linkaddrxSetup {
				t.Errorf("%s: pre %v", r.ID, r.Pre)
			}
		}
	})
	t.Run("corner: the macvlan rows' second step makes mv0", func(t *testing.T) {
		for _, id := range []string{"linkaddrx/lw5-macaddr-70", "linkaddrx/lw5-macaddr-100"} {
			r := byID[id]
			if len(r.Pre) != 2 || !strings.Contains(r.Pre[1].Cmd, "type macvlan mode source") {
				t.Errorf("%s: pre %v", id, r.Pre)
			}
		}
	})
	t.Run("boundary: the row count", func(t *testing.T) {
		if n := len(byID); n != 46 {
			t.Errorf("%d rows, want 46", n)
		}
	})
}

func TestLinkaddrxMACs(t *testing.T) {
	tests := []struct {
		description string
		n           int
		expected    string // count|first|last
	}{
		{"boundary: none", 0, "0||"},
		{"positive: one", 1, "1|02:00:00:00:00:00|02:00:00:00:00:00"},
		{"boundary: the low byte wraps at 256", 257, "257|02:00:00:00:00:00|02:00:00:00:01:00"},
		{"corner: 100, LW5's row", 100, "100|02:00:00:00:00:00|02:00:00:00:00:63"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			s := linkaddrxMACs(tc.n)
			var macs []string
			if s != "" {
				macs = strings.Split(s, " ")
			}
			first, last := "", ""
			if len(macs) > 0 {
				first, last = macs[0], macs[len(macs)-1]
			}
			if got := fmt.Sprintf("%d|%s|%s", len(macs), first, last); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}
