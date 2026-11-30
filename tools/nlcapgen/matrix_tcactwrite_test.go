package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestTcActWriteSpace pins the action write rows (gotc 22C): each kind's
// verb grid, its keywords, the frame words, the leads, the increment-23
// refusals by name and the batches.
//
// go test ./tools/nlcapgen/ -run TestTcActWriteSpace
func TestTcActWriteSpace(t *testing.T) {
	rows, err := matrixRows(families["tcactwrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	const want = 363
	if len(rows) != want {
		t.Errorf("%d rows, want %d", len(rows), want)
	}
	fixes := map[string]bool{}
	byCmd := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "tcactwrite/") {
			t.Errorf("%s: not in tcactwrite/", r.ID)
		}
		if r.InitNS || r.Serial || r.Proto != "route" {
			t.Errorf("%s: initns %t serial %t proto %q", r.ID, r.InitNS, r.Serial, r.Proto)
		}
		for _, m := range r.Modules {
			if !tdcGuestModules[m] {
				t.Errorf("%s: module %s is not one the guest has", r.ID, m)
			}
		}
		// Every write targets d0, d1 or block 10, made in the row's own
		// namespace.
		all := r.Cmd + "\n" + strings.Join(preCmds(r), "\n")
		if strings.Contains(all, "dev lo") || strings.Contains(all, "-netns") || strings.Contains(all, "dev eth") {
			t.Errorf("%s: writes outside its dummies: %q", r.ID, r.Cmd)
		}
		if r.Expect.RefusedBy == refNone && len(r.Readback) == 0 {
			t.Errorf("%s: a positive write with no readback", r.ID)
		}
		// Increment 23's kinds appear only in their own out- rows, one
		// each: tc and the kernel accept them, and gotc refuses them by
		// name, so no other row may depend on them.
		for _, k := range []string{"pedit", "tunnel_key", "ife", " ct ", "gate", "action bpf"} {
			if strings.Contains(r.Cmd+" ", k) && !strings.HasPrefix(r.Axes["fix"], "out-") {
				t.Errorf("%s: increment-23 kind %q outside an out- row", r.ID, strings.TrimSpace(k))
			}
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

	// Every kind has the full verb grid: add, change, replace (of an
	// action that exists and of a new one), delete and flush.
	for _, k := range tcAwKinds {
		for _, verb := range []string{"actions add action ", "actions change action ", "actions replace action "} {
			if !has(verb + strings.Fields(tcAwOne[k])[0]) {
				t.Errorf("%s: no %q row", k, verb)
			}
		}
		for _, sub := range []string{"actions delete action " + k + " index 1", "actions flush action " + k} {
			if !has(sub) {
				t.Errorf("%s: no %q row", k, sub)
			}
		}
	}
	for _, fix := range []string{"v-add", "v-change", "v-replace", "v-replace-new", "v-delete", "v-flush"} {
		if !fixes[fix] {
			t.Errorf("no %s row", fix)
		}
	}

	tests := []struct {
		description string
		sub         string // a substring some row's command (or batch file) holds
		expected    bool
	}{
		// police: every keyword.
		{"positive: police rate burst mtu", "police rate 1mbit burst 10k mtu 2k", true},
		{"positive: police peakrate", "peakrate 2mbit", true},
		{"positive: police cell forms", "burst 10k/8 mtu 2k/8", true},
		{"positive: police overhead linklayer mpu", "overhead 20 linklayer atm mpu 64", true},
		{"positive: police conform-exceed slash", "conform-exceed drop/pipe", true},
		{"positive: police conform-exceed one word", "conform-exceed continue", true},
		{"positive: police pps", "pkts_rate 1000 pkts_burst 100", true},
		{"positive: police past 32 bits", "rate 40gbit", true},
		{"positive: police avrate refused", "avrate 1mbit", true},
		// mirred.
		{"positive: mirred egress mirror", "mirred egress mirror dev d1", true},
		{"positive: mirred egress redirect", "mirred egress redirect dev d1", true},
		{"positive: mirred ingress redirect", "mirred ingress redirect dev d1", true},
		{"positive: mirred ingress mirror", "mirred ingress mirror dev d1", true},
		{"positive: mirred blockid", "redirect blockid 10", true},
		// skbedit.
		{"positive: skbedit queue_mapping", "skbedit queue_mapping 3", true},
		{"positive: skbedit priority", "skbedit priority 1:2", true},
		{"positive: skbedit mark mask", "skbedit mark 0x10/0xff", true},
		{"positive: skbedit ptype", "skbedit ptype otherhost", true},
		{"positive: skbedit inheritdsfield", "skbedit inheritdsfield", true},
		// vlan.
		{"positive: vlan push with protocol and priority", "vlan push id 100 protocol 802.1ad priority 3", true},
		{"positive: vlan pop", "vlan pop", true},
		{"positive: vlan modify", "vlan modify id 200", true},
		{"positive: vlan push_eth", "vlan push_eth dst_mac", true},
		{"positive: vlan pop_eth", "vlan pop_eth", true},
		// csum: each flag.
		{"positive: csum iph", "csum iph index", true},
		{"positive: csum icmp", "csum icmp", true},
		{"positive: csum igmp", "csum igmp", true},
		{"positive: csum udplite", "csum udplite", true},
		{"positive: csum sctp", "csum sctp", true},
		{"positive: csum and", "csum iph and tcp", true},
		// nat.
		{"positive: nat ingress prefix", "nat ingress 10.0.0.0/24", true},
		{"positive: nat egress host", "nat egress 10.1.2.3 10.4.5.6", true},
		{"positive: nat default", "nat ingress default", true},
		// simple.
		{"positive: simple sdata", "simple sdata hello", true},
		// connmark and ctinfo.
		{"positive: connmark zone", "connmark zone 5", true},
		{"positive: ctinfo dscp with statemask", "ctinfo dscp 0xfc000000 0x01000000", true},
		{"positive: ctinfo cpmark and zone", "ctinfo cpmark 0xffffffff zone 3", true},
		// sample.
		{"positive: sample rate group trunc", "sample rate 100 group 5 trunc 64", true},
		// skbmod.
		{"positive: skbmod set dmac smac", "skbmod set dmac 02:00:00:00:00:01 set smac", true},
		{"positive: skbmod etype", "skbmod set etype 0x800", true},
		{"positive: skbmod swap mac", "skbmod swap mac", true},
		{"positive: skbmod ecn", "skbmod ecn", true},
		// mpls.
		{"positive: mpls push tc ttl", "mpls push label 100 tc 3 ttl 64", true},
		{"positive: mpls bos and protocol", "protocol mpls_mc label 100 bos 0", true},
		{"positive: mpls mac_push", "mpls mac_push label 300", true},
		{"positive: mpls modify", "mpls modify label 200", true},
		{"positive: mpls dec_ttl", "mpls dec_ttl", true},
		{"positive: mpls pop", "mpls pop protocol ipv6", true},
		// The frame.
		{"positive: cookie", "cookie 0102030405060708090a0b0c0d0e0f10", true},
		{"positive: hw_stats immediate", "hw_stats immediate", true},
		{"positive: hw_stats delayed", "hw_stats delayed", true},
		{"positive: hw_stats disabled", "hw_stats disabled", true},
		{"positive: no_percpu", "no_percpu", true},
		{"positive: skip_sw", "index 1 skip_sw", true},
		{"positive: skip_hw", "skip_sw skip_hw", true},
		{"positive: several kinds in one add", "action mirred egress redirect dev d1 index 1 action skbedit", true},
		{"positive: a delete of two", "actions delete action gact index 1 action gact index 2", true},
		{"positive: del abbreviated", "actions del action gact", true},
		// In filters.
		{"positive: matchall with each kind", "matchall action mpls pop", true},
		{"positive: u32 with actions", "u32 match ip src 10.0.0.0/8 action skbedit", true},
		{"positive: filter police basic", "basic police rate 1mbit", true},
		{"positive: filter police cgroup", "cgroup police rate 1mbit", true},
		{"positive: filter police fw", "fw police rate 1mbit", true},
		{"positive: filter police route", "route to 5 police", true},
		{"positive: filter police u32", "u32 match ip src 10.0.0.0/8 police", true},
		{"positive: filter police flow", "divisor 8 police rate 1mbit", true},
		{"positive: filter binds an action", "matchall action police index 1", true},
		// Boundaries.
		{"boundary: 32 actions", tcAwRange("gact pass", 1, 32), true},
		{"boundary: 33 actions", tcAwRange("gact pass", 1, 33), true},
		{"boundary: a delete of 33", "actions delete" + tcAwRange("gact", 1, 33), true},
		{"boundary: sdata 30", "sdata " + tcAwSdata(30) + " ", true},
		{"boundary: sdata 31", "sdata " + tcAwSdata(31) + " ", true},
		{"boundary: sdata 32", "sdata " + tcAwSdata(32) + " ", true},
		{"boundary: sdata 33", "sdata " + tcAwSdata(33) + " ", true},
		{"boundary: mtu 256", "mtu 256", true},
		{"boundary: mpu 65535", "mpu 65535", true},
		{"boundary: vlan id 0", "vlan push id 0", true},
		{"boundary: vlan id 4094", "vlan push id 4094", true},
		{"boundary: queue_mapping 65535", "queue_mapping 65535", true},
		{"boundary: zone 65535", "zone 65535", true},
		{"boundary: sample at u32 max", "rate 4294967295 group 4294967295 trunc 4294967295", true},
		{"boundary: mpls label 20 bits", "label 1048575", true},
		{"boundary: mpls label past 20 bits", "label 1048576", true},
		{"boundary: nat /0", "0.0.0.0/0", true},
		// Leads.
		{"lead: W156", "police rate 1mbit index 1", true},
		{"lead: W157", "burst 10k trap", true},
		{"lead: W158", "redirect dev d1 pipe", true},
		{"lead: W159", "egress bogus egress", true},
		{"lead: W160", "blockid 0", true},
		{"lead: W161", "dev d1 blockid 5", true},
		{"lead: W162 missing device", "dev nosuch", true},
		{"lead: W162 junk ifindex", "dev if3junk", true},
		{"lead: W163", "mpu 65536", true},
		{"lead: W163 no rate", "pkts_burst 100 mpu 64 overhead 4", true},
		{"lead: W164", "mtu 255", true},
		{"lead: W164 cell", "burst 10k/1", true},
		{"lead: W165", "mtu 4294967295", true},
		{"lead: W166 rate 0", "rate 0 rate 1mbit", true},
		{"lead: W166 tiny", "rate 7bit", true},
		{"lead: W166 nan", "rate nan", true},
		{"lead: W167", "pkts_rate 1 pkts_burst 1000", true},
		{"lead: W168", "conform-exceed drop pass", true},
		{"lead: W169 goto", "conform-exceed goto/pass", true},
		{"lead: W169 bad", "conform-exceed foo/pass", true},
		{"lead: W170 p", "burst 10k p 2mbit", true},
		{"lead: W170 hw_stats d", "hw_stats d", true},
		{"lead: W171 base 0", "vlan push id 010", true},
		{"lead: W171 4095", "vlan push id 4095", true},
		{"lead: W172 short MAC", "dst_mac aa src_mac 1.2.3.4", true},
		{"lead: W173", "csum index 5", true},
		{"lead: W174 hex priority", "skbedit priority 10 ", true},
		{"lead: W174 mark twice", "mark 5/0xff mark 6", true},
		{"lead: W175", "skbedit mark 1 index 5 pipe", true},
		{"lead: W176", "actions add action drop flowid 1:1", true},
		{"lead: W177", "actions add action get", true},
		{"lead: W178", "delete action gact index 0", true},
		{"lead: W180", "since 1000", true},
		{"lead: W181", "actions flush foo gact", true},
		{"lead: W182", "flush action nosuch", true},
		{"lead: W183", "skip_sw skip_hw", true},
		{"lead: W184", "burst 10x", true},
		{"lead: W184 cell", "burst 10k/x", true},
		{"lead: W189", "simple sdata hi index 7", true},
		{"lead: W190", "simple sdata x index 5 drop", true},
		{"lead: W192", "10.0.0.0/33", true},
		{"lead: W193", "nat egress 10.0.0.0/8 2.0.0.0 nat ingress", true},
		{"lead: W194", "1.2.3.4/16", true},
		{"lead: W195", "010.0.0.1 10.1", true},
		{"lead: W196", "00:00:00:01:junk", true},
		{"lead: W197", "swap mac index 1", true},
		{"lead: W198", "set etype 0 ", true},
		{"lead: W200", "index 010", true},
		{"lead: W203", "mpls mac_push index 1", true},
		{"lead: W204", "pop protocol 0", true},
		{"lead: W205", "mpls ind 5", true},
		{"lead: W206", "label 5 t 64", true},
		{"lead: W207", "push label 3 ", true},
		{"lead: W208", "0x1junk", true},
		{"lead: W209", "cpmark 0 ", true},
		{"lead: W210", "ctinfo c dscp", true},
		{"lead: W212", "sample rate 5 index 3", true},
		{"lead: W213", "simple index 5", true},
		{"lead: W215", "goto chain x", true},
		// Increment 23, refused by name.
		{"lead: W187", "actions delete action gact index 7", true},
		{"lead: W188", "burst 10k avrate 1mbit", true},
		{"corner: avrate alone", "police avrate 1mbit index 1", true},
		{"corner: police with no rate", "add action police index 1", true},
		{"corner: ctinfo with no mode", "add action ctinfo index 1", true},
		{"refused: pedit", "pedit ex munge", true},
		{"refused: tunnel_key", "tunnel_key unset", true},
		{"refused: ife", "ife encode", true},
		{"refused: ct", "ct commit", true},
		{"refused: gate", "gate base-time", true},
		{"refused: bpf", "bpf bytecode", true},
		// Negatives.
		{"negative: no show or list command is captured", "actions ls", false},
		{"negative: no get command is captured", "actions get", false},
		{"negative: no host device", "dev eth0", false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := has(tc.sub); got != tc.expected {
				t.Errorf("a row with %q: %t, want %t", tc.sub, got, tc.expected)
			}
		})
	}

	// A bare kind word is its own row (W191, W211).
	for _, bare := range []string{"tc actions add action simple", "tc actions add action sample", "tc actions add action nat"} {
		var found bool
		for _, r := range rows {
			found = found || r.Cmd == bare
		}
		if !found {
			t.Errorf("lead W191/W211: no row %q", bare)
		}
	}

	// The batches carry their lines, with -force where the lead needs
	// it.
	batches := []struct {
		description string
		fix         string
		force       bool
	}{
		{"corner: W189's leftover line buffer", "w189-batch", false},
		{"corner: W185's usage exit ends -force", "w185", true},
		{"corner: W201's mpls exit ends -force", "w201", true},
		{"corner: a -1 return carries on", "w185-ret", true},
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
				if n := strings.Count(strings.Join(preCmds(r), "\n")+r.Cmd, "actions "); n < 2 {
					t.Errorf("%s: %d lines, want 2 or more", r.ID, n)
				}
			}
			if !found {
				t.Errorf("no %s row", tc.fix)
			}
		})
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["tcactwrite"](), matrixOpts{Seed: 1})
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
