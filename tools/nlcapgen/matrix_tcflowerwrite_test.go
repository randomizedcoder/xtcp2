package main

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
)

// TestTcFlowerWriteSpace pins the flower write space (gotc 24C): the read
// fixtures as writes, the verbs and chain templates, every keyword, a row
// for every lead, the (R) refusals, the bounds and the batches.
//
// go test ./tools/nlcapgen/ -run TestTcFlowerWriteSpace
func TestTcFlowerWriteSpace(t *testing.T) {
	rows, err := matrixRows(families["tcflowerwrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	const want = 262
	if len(rows) != want {
		t.Errorf("%d rows, want %d", len(rows), want)
	}
	fixes := map[string]bool{}
	byCmd := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "tcflowerwrite/") {
			t.Errorf("%s: not in tcflowerwrite/", r.ID)
		}
		if r.InitNS || r.Serial || r.Proto != "route" {
			t.Errorf("%s: initns %t serial %t proto %q", r.ID, r.InitNS, r.Serial, r.Proto)
		}
		for _, m := range r.Modules {
			if !tdcGuestModules[m] {
				t.Errorf("%s: module %s is not one the guest has", r.ID, m)
			}
		}
		all := r.Cmd + "\n" + strings.Join(preCmds(r), "\n")
		if strings.Contains(all, "dev lo") || strings.Contains(all, "-netns") || strings.Contains(all, "dev eth") {
			t.Errorf("%s: writes outside its dummies: %q", r.ID, r.Cmd)
		}
		if r.Expect.RefusedBy == refNone && len(r.Readback) == 0 {
			t.Errorf("%s: a positive write with no readback", r.ID)
		}
		k := r.Cmd + "|" + r.Axes["fix"] + "|" + strings.Join(preCmds(r), ";")
		if byCmd[k] {
			t.Errorf("%s: %q twice", r.ID, k)
		}
		byCmd[k] = true
		fixes[r.Axes["fix"]] = true
	}
	has := func(sub string) bool {
		for _, r := range rows {
			if strings.Contains(r.Cmd, sub) || strings.Contains(strings.Join(preCmds(r), "\n"), sub) {
				return true
			}
		}
		return false
	}
	fixHas := func(p string) bool {
		for f := range fixes {
			if f == p || strings.HasPrefix(f, p+"-") {
				return true
			}
		}
		return false
	}

	// A row for every lead, W321-W410. Some leads share another's row
	// (the usage's three, vxlan's dead copy at W384's overflow); W376 was
	// merged into W335 and W370, and W409 is the man page's.
	sharedRow := map[int]string{407: "w357", 408: "w357", 395: "w384"}
	for n := 321; n <= 410; n++ {
		if n == 376 || n == 409 {
			continue
		}
		p := "w" + strconv.Itoa(n)
		if s, ok := sharedRow[n]; ok {
			p = s
		}
		if !fixHas(p) {
			t.Errorf("lead W%d: no row", n)
		}
	}
	for _, k := range []string{"k107", "k108", "k109", "k112"} {
		if !fixHas(k) {
			t.Errorf("kernel note %s: no row", strings.ToUpper(k))
		}
	}
	for _, f := range []string{"fx-l2", "fx-l3", "fx-enc", "fx-ct", "fx-misc",
		"v-change", "v-replace", "v-replace-new", "v-delete", "v-egress", "v-htb", "v-chain", "v-chain-fit", "v-chain-del"} {
		if !fixes[f] {
			t.Errorf("no %s row", f)
		}
	}

	tests := []struct {
		description string
		sub         string // a substring some row's command (or pre step) holds
		expected    bool
	}{
		// L2.
		{"positive: dst_mac and src_mac with a prefix", "src_mac 02:00:00:00:00:01/24", true},
		{"positive: a MAC mask", "dst_mac 02:00:00:00:00:01/ff:ff:ff:ff:ff:00", true},
		{"positive: vlan id and prio", "vlan_id 4094 vlan_prio 7", true},
		{"positive: cvlan", "cvlan_id 2 cvlan_ethtype ip", true},
		{"positive: num_of_vlans", "num_of_vlans 2", true},
		{"positive: arp keys", "arp_sip 10.0.0.1/24 arp_tip 10.0.0.2", true},
		{"positive: arp_op by name", "arp_op reply", true},
		{"positive: pppoe and ppp_proto", "pppoe_sid 65535 ppp_proto ipv6", true},
		{"positive: the old MPLS form", "mpls_label 1048575 mpls_tc 7 mpls_bos 1 mpls_ttl 255", true},
		{"positive: the lse form", "mpls lse depth 1 label 100 tc 3", true},
		{"positive: cfm", "cfm mdl 7 op 255", true},
		{"positive: indev", "indev d1", true},
		{"positive: l2_miss", "l2_miss 0", true},
		{"positive: classid, flowid, hw_tc", "flowid 1:2", true},
		{"positive: skip_hw verbose", "skip_hw verbose", true},
		// L3 and L4.
		{"positive: v4 addresses and ports", "dst_ip 10.0.0.0/8 src_ip 10.1.0.0/16", true},
		{"positive: v6 addresses", "src_ip 2001:db8::/48 dst_ip ::1", true},
		{"positive: a port range", "dst_port 1-65535", true},
		{"positive: a port mask", "src_port 1000/0xff00", true},
		{"positive: tcp_flags", "tcp_flags 0x12/0xff", true},
		{"positive: icmp", "ip_proto icmp type 8 code 0", true},
		{"positive: icmpv6", "ip_proto icmpv6 type 135/255", true},
		{"positive: esp and ah", "ip_proto ah spi 0xffffffff", true},
		{"positive: l2tp", "l2tpv3_sid 4294967295", true},
		{"positive: tos and ttl", "ip_tos 0x10/0xf0 ip_ttl 64", true},
		{"positive: ip_flags", "ip_flags frag/firstfrag", true},
		// ct and enc.
		{"positive: ct state, zone and mark", "ct_state +trk+est ct_zone 65535 ct_mark 0xffffffff/0xffffffff", true},
		{"positive: ct_label with a mask", "ct_label 0102/ffff", true},
		{"positive: enc addresses and scalars", "enc_key_id 100 enc_dst_port 4789 enc_tos 0x10/0xf0 enc_ttl 64", true},
		{"positive: enc v6", "enc_dst_ip 2001:db8::1", true},
		{"positive: geneve with two options and masks", "0103:81:3344556677889900/0fff:ff:ffffffffffffffff", true},
		{"positive: vxlan", "vxlan_opts 1234/0xffff", true},
		{"positive: erspan v1", "erspan_opts 1:12:0:0/1:0xffff:0:0", true},
		{"positive: erspan v2", "erspan_opts 2:0:1:3/2:0:1:0x3f", true},
		{"positive: gtp", "gtp_opts 1:8/ff:ff", true},
		{"positive: pfcp", "pfcp_opts 1:123456789/ff:ffffffffff", true},
		{"positive: enc_flags", "enc_flags tuncsum/notundf", true},
		// Verbs.
		{"positive: change", "filter change dev d0 ingress pref 1 protocol ip handle 1 flower", true},
		{"positive: replace", "filter replace dev d0 ingress pref 1 protocol ip handle 1 flower", true},
		{"positive: delete", "filter delete dev d0 ingress pref 1 protocol ip handle 1 flower", true},
		{"positive: a chain template", "chain add dev d0 ingress chain 1 protocol ip flower", true},
		{"positive: a shared block", "filter add block 10 ", true},
		// Boundaries.
		{"boundary: MAC /49", "/49", true},
		{"boundary: MAC /64", "/64", true},
		{"boundary: MAC /0", "02:00:00:00:00:01/0", true},
		{"boundary: MAC /65", "/65", true},
		{"boundary: mpls depth 7", "mpls lse depth 7 label 1", true},
		{"boundary: mpls depth 8", "mpls lse depth 8 label 1", true},
		{"boundary: cfm mdl 8", "cfm mdl 8", true},
		{"boundary: l2_miss 2", "l2_miss 2", true},
		{"boundary: hw_tc 15", "hw_tc 15", true},
		{"boundary: hw_tc wraps", "hw_tc 4294967297", true},
		{"boundary: ct_label 32 hex", "ct_label " + tcFlwHex(32), true},
		{"boundary: ct_label 34 hex", "ct_label " + tcFlwHex(34), true},
		{"boundary: geneve 124 bytes of DATA", "geneve_opts 0102:80:" + tcFlwHex(248), true},
		{"boundary: geneve 128 bytes of DATA", "geneve_opts 0102:80:" + tcFlwHex(256), true},
		{"boundary: a 4091-char geneve option", "geneve_opts 0102:80:" + tcFlwHex(4083), true},
		{"boundary: a 4096-char geneve option", "geneve_opts 0102:80:" + tcFlwHex(4088), true},
		{"boundary: a 4095-char vxlan option", "vxlan_opts " + tcFlwHex(4095), true},
		{"boundary: a 4096-char vxlan option", "vxlan_opts " + tcFlwHex(4096), true},
		// Negatives.
		{"negative: no show command is the row", "tc filter show", false},
		{"negative: no host device", "dev eth0", false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := has(tc.sub); got != tc.expected {
				t.Errorf("a row with %q: %t, want %t", tc.sub, got, tc.expected)
			}
		})
	}

	// The crash rows are refusals, never positive writes.
	for _, r := range rows {
		f := r.Axes["fix"]
		if (f == "w383" || f == "w385" || f == "w386" || f == "w387" || f == "w387-mask") && r.Expect.RefusedBy == refNone {
			t.Errorf("%s: a crash row as a positive write", r.ID)
		}
	}

	// The batches carry their lines, with -force where the lead needs it.
	batches := []struct {
		description string
		fix         string
		force       bool
	}{
		{"corner: W343's statics", "w343-batch", false},
		{"corner: W406's port and slash NULs", "w406-port", false},
		{"corner: W406's option NULs", "w406-opts", false},
		{"corner: W406's MAC and label NULs", "w406-mac", false},
		{"corner: W406's ip_flags and enc_flags NULs", "w406-flags", false},
		{"corner: get_prefix's exit(1) ends -force", "w405-prefix", true},
		{"corner: invarg's exit(-1) ends -force", "w405-invarg", true},
		{"corner: a -1 return carries on", "w405-return", true},
		{"corner: W397's stale errno", "w397-batch", true},
	}
	for _, tc := range batches {
		t.Run(tc.description, func(t *testing.T) {
			var found bool
			for _, r := range rows {
				if r.Axes["fix"] != tc.fix {
					continue
				}
				found = true
				if !strings.Contains(r.Cmd, "-batch") {
					t.Errorf("%s: not a batch: %q", r.ID, r.Cmd)
				}
				if got := strings.Contains(r.Cmd, "-force"); got != tc.force {
					t.Errorf("%s: -force %t, want %t", r.ID, got, tc.force)
				}
				pre := preCmds(r)
				if n := strings.Count(pre[len(pre)-1], "' '") + 1; n < 2 {
					t.Errorf("%s: %d lines, want 2 or more", r.ID, n)
				}
			}
			if !found {
				t.Errorf("no %s row", tc.fix)
			}
		})
	}

	// Each W406 row's line 2 copies 32 bytes from its sdata word: x, the
	// NUL makeargs writes over getline's '\n', getline's own NUL, then 29
	// bytes of line 1, which must cover every byte line 1 leaves NUL there,
	// or the row shows nothing.
	nulWindows := []struct {
		description string
		fix         string
		nuls        string // the bytes after "flower " that tc NULs
		expected    bool
	}{
		{"boundary: port '-' and the u16 slashes", "w406-port", "-/", true},
		{"boundary: geneve's comma and vxlan's slash", "w406-opts", ",/", true},
		{"boundary: the MAC colons and the label slash", "w406-mac", ":/", true},
		{"boundary: the two flags slashes", "w406-flags", "/", true},
	}
	for _, tc := range nulWindows {
		t.Run(tc.description, func(t *testing.T) {
			for _, r := range rows {
				if r.Axes["fix"] != tc.fix {
					continue
				}
				pre := preCmds(r)
				lines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(pre[len(pre)-1], "printf '%s\\n' '"), "' > b.txt"), "' '")
				if len(lines) != 2 {
					t.Fatalf("%s: %d lines", r.ID, len(lines))
				}
				from := strings.Index(lines[1], "sdata x") + len("sdata ") + 3
				i := strings.Index(lines[0], "flower ") + len("flower ")
				covered := true
				for j := i; j < len(lines[0]); j++ {
					if strings.IndexByte(tc.nuls, lines[0][j]) >= 0 && (j < from || j >= from+29) {
						covered = false
					}
				}
				if covered != tc.expected {
					t.Errorf("%s: window [%d,%d) covers line 1's NULs %t, want %t", r.ID, from, from+29, covered, tc.expected)
				}
			}
		})
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["tcflowerwrite"](), matrixOpts{Seed: 1})
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if err := writeRows(buf, nil, rs); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("two generations differ")
	}
}
