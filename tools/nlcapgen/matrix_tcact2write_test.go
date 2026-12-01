package main

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
)

// TestTcAct2WriteSpace pins the second action write space (gotc 23C): each
// kind's verb grid and keywords, the bpf filter's verbs, a row for every
// lead, the eBPF refusals, the size bounds and the batches.
//
// go test ./tools/nlcapgen/ -run TestTcAct2WriteSpace
func TestTcAct2WriteSpace(t *testing.T) {
	rows, err := matrixRows(families["tcact2write"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	const want = 418
	if len(rows) != want {
		t.Errorf("%d rows, want %d", len(rows), want)
	}
	fixes := map[string]bool{}
	byCmd := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "tcact2write/") {
			t.Errorf("%s: not in tcact2write/", r.ID)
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

	// Every kind has the full verb grid.
	for _, k := range tcA2Kinds {
		for _, verb := range []string{"actions add action ", "actions change action ", "actions replace action "} {
			if !has(verb + k + " ") {
				t.Errorf("%s: no %q row", k, verb)
			}
		}
		for _, sub := range []string{"actions delete action " + k + " index 1", "actions flush action " + k, "matchall action " + k} {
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

	// A row for every lead, W216-W320. W294 alone has none: its outcome
	// is an uninitialised stack value, so gotc's unit test pins it.
	for n := 216; n <= 320; n++ {
		if n == 294 {
			continue
		}
		p := "w" + strconv.Itoa(n)
		var found bool
		for f := range fixes {
			found = found || f == p || strings.HasPrefix(f, p+"-")
		}
		if !found {
			t.Errorf("lead W%d: no row", n)
		}
	}
	if fixes["w294"] {
		t.Error("lead W294: a row, but its outcome isn't reproducible")
	}

	tests := []struct {
		description string
		sub         string // a substring some row's command (or pre step) holds
		expected    bool
	}{
		// pedit: raw offsets and every command.
		{"positive: pedit u8", "offset 0 u8 set 0x1", true},
		{"positive: pedit u16", "offset 2 u16 set 0x1", true},
		{"positive: pedit u32 at", "u32 at 0 f 2 set", true},
		{"positive: pedit clear", "u32 clear", true},
		{"positive: pedit invert", "u32 invert", true},
		{"positive: pedit preserve", "u32 preserve", true},
		{"positive: pedit retain", "retain 0xff00", true},
		{"positive: pedit ex add", "pedit ex munge offset 12 u32 add 1", true},
		{"positive: pedit decrement", "ip ttl decrement", true},
		// pedit: every layered field.
		{"positive: ip src", "munge ip src set", true},
		{"positive: ip dst", "munge ip dst set", true},
		{"positive: ip tos", "ip tos set", true},
		{"positive: ip dsfield", "ip dsfield set", true},
		{"positive: ip ihl", "ip ihl set", true},
		{"positive: ip protocol", "ip protocol set", true},
		{"positive: ip precedence", "ip precedence set", true},
		{"positive: ip nofrag", "ip nofrag set", true},
		{"positive: ip firstfrag", "ip firstfrag set", true},
		{"positive: ip ce", "ip ce set", true},
		{"positive: ip df", "ip df set", true},
		{"positive: ip mf", "ip mf set", true},
		{"positive: ip dport", "munge ip dport set 80", true},
		{"positive: ip sport", "munge ip sport set 53", true},
		{"positive: ip icmp_type", "ip icmp_type set 8", true},
		{"positive: ip6 src", "ip6 src set 2001:db8::1", true},
		{"positive: ip6 flow_lbl", "ip6 flow_lbl set 0x12345", true},
		{"positive: ip6 payload_len", "ip6 payload_len", true},
		{"positive: ip6 nexthdr", "ip6 nexthdr", true},
		{"positive: ip6 hoplimit", "ip6 hoplimit set", true},
		{"positive: ip6 traffic_class", "ip6 traffic_class", true},
		{"positive: tcp sport", "tcp sport", true},
		{"positive: tcp dport", "tcp dport set 443", true},
		{"positive: tcp flags", "tcp flags", true},
		{"positive: udp sport", "udp sport set 53 index", true},
		{"positive: udp dport", "udp dport", true},
		{"positive: eth dst", "eth dst set 02:00:00:00:00:09", true},
		{"positive: eth src", "eth src set", true},
		{"positive: eth type", "eth type set 0x0800", true},
		// tunnel_key.
		{"positive: tunnel_key v4 with every scalar", "id 7 dst_port 4789 tos 0x10 ttl 64", true},
		{"positive: tunnel_key v6", "src_ip 2001:db8::1 dst_ip 2001:db8::2", true},
		{"positive: tunnel_key nocsum nofrag", "nocsum nofrag", true},
		{"positive: tunnel_key csum", "id 7 csum index", true},
		{"positive: tunnel_key geneve several", "0103:81:00a000b0,0104:82", true},
		{"positive: tunnel_key vxlan", "vxlan_opts 4660", true},
		{"positive: tunnel_key erspan v1", "erspan_opts 1:12:0:0", true},
		{"positive: tunnel_key erspan v2", "erspan_opts 2:0:1:7", true},
		{"positive: tunnel_key unset", "tunnel_key unset", true},
		// ife.
		{"positive: ife encode with type and MACs", "type 0xED3E dst 02:00:00:00:00:01 src 02:00:00:00:00:02 use mark 7", true},
		{"positive: ife allow each", "allow mark allow prio allow tcindex", true},
		{"positive: ife use prio and tcindex", "use prio 5 use tcindex 3", true},
		{"positive: ife decode", "ife decode index 1", true},
		// ct.
		{"positive: ct commit force", "ct commit force", true},
		{"positive: ct clear", "ct clear index", true},
		{"positive: ct zone mark label", "zone 404 mark 0x42/0xf0 label", true},
		{"positive: ct nat src v4 range ports", "nat src addr 10.0.0.1-10.0.0.9 port 1000-2000", true},
		{"positive: ct nat dst v6", "nat dst addr 2001:db8::1", true},
		{"positive: ct nat v6 range", "2001:db8::1-2001:db8::9 port 80-90", true},
		{"positive: ct helper v4", "helper ipv4-tcp-ftp", true},
		{"positive: ct helper v6", "helper ipv6-tcp-ftp", true},
		// gate.
		{"positive: gate every scalar", "priority 2 clockid CLOCK_TAI base-time 200000000000ns cycle-time 300000000ns cycle-time-ext 1000ns", true},
		{"positive: gate ipv and maxoctets", "open 100000000ns 3 8000", true},
		{"positive: gate size suffix", "3 8k", true},
		{"positive: gate CLOCK_REALTIME", "clockid CLOCK_REALTIME", true},
		{"positive: gate CLOCK_MONOTONIC", "clockid CLOCK_MONOTONIC", true},
		{"positive: gate CLOCK_BOOTTIME", "clockid CLOCK_BOOTTIME", true},
		{"positive: gate clockid without the prefix", "clockid tai", true},
		{"positive: gate flags", "gate flags 1", true},
		// bpf.
		{"positive: bpf bytecode", "bpf bytecode '" + tcA2Prog + "'", true},
		{"positive: bpf bc", "bpf bc '", true},
		{"positive: bpf run", "bpf run bytecode", true},
		{"positive: bpf bytecode-file", "bpf bytecode-file bpf.txt", true},
		{"positive: bpf bcf", "bpf bcf bpf.txt", true},
		{"positive: bpf filter classid", "bpf bytecode '" + tcA2Prog + "' classid 1:1", true},
		{"positive: bpf filter da skip_hw", "da skip_hw", true},
		{"positive: bpf filter action", "bpf bytecode '1,6 0 0 4294967295' action gact pass", true},
		{"positive: bpf filter police", "bpf bytecode '1,6 0 0 4294967295' police rate", true},
		{"positive: bpf filter change", "filter change dev d0 ingress pref 1 protocol ip handle 1 bpf", true},
		{"positive: bpf filter replace", "filter replace dev d0 ingress pref 1 protocol ip handle 1 bpf", true},
		{"positive: bpf filter delete", "filter delete dev d0 ingress pref 1 protocol ip handle 1 bpf", true},
		// eBPF only as refusals.
		{"negative: eBPF object-file", "bpf object-file nosuch.o", true},
		{"negative: eBPF object-pinned", "bpf object-pinned /sys/fs/bpf/nosuch", true},
		{"negative: eBPF pinned in a filter", "bpf pinned /sys/fs/bpf/nosuch", true},
		// Boundaries.
		{"boundary: 128 pedit keys", "pedit" + tcA2Keys(128) + " index 1", true},
		{"boundary: 129 pedit keys", "pedit" + tcA2Keys(129) + " index 1", true},
		{"boundary: 30 gate entries", "gate" + tcA2Entries(30) + " index 1", true},
		{"boundary: 31 gate entries", "gate" + tcA2Entries(31) + " index 1", true},
		{"boundary: 40 gate entries", "gate" + tcA2Entries(40) + " index 1", true},
		{"boundary: 2038 bpf instructions", tcA2FileN(2038, 2038), true},
		{"boundary: 2039 bpf instructions", tcA2FileN(2039, 2039), true},
		{"boundary: 2042 bpf instructions", tcA2FileN(2042, 2042), true},
		{"boundary: 4097 bpf instructions", tcA2FileN(4097, 4097), true},
		{"boundary: the 62-byte nat range", tcA2Nat62 + " index", true},
		{"boundary: the 63-byte nat range", tcA2Nat63 + " index", true},
		{"boundary: interval at the u32 limit", "open 4294967295 -1", true},
		{"boundary: interval past it", "open 4294967296 -1", true},
		{"boundary: tos 255", "tos 255 ttl 255", true},
		{"boundary: tos 256", "tos 256", true},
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

	// The eBPF rows are refusals, never positive writes.
	for _, r := range rows {
		for _, w := range []string{"object-file", "object-pinned", " pinned ", "bpf o ", "bpf p ", "bpf f ", " obj "} {
			if strings.Contains(r.Cmd, w) && r.Expect.RefusedBy == refNone {
				t.Errorf("%s: an eBPF form %q as a positive write", r.ID, w)
			}
		}
	}

	// The batches carry their lines, with -force where the lead needs it.
	batches := []struct {
		description string
		fix         string
		force       bool
	}{
		{"corner: W232's MAC colons", "w232-batch", false},
		{"corner: W265's strtok NULs", "w265-batch", false},
		{"corner: W291's slashes", "w291-batch", false},
		{"corner: bytecode-file in a batch", "bpf-batch", false},
		{"corner: W268's usage exit ends -force", "w268-force", true},
		{"corner: W250's exit(1) ends -force", "w250-force", true},
		{"corner: a -1 return carries on", "ct-force", true},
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

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["tcact2write"](), matrixOpts{Seed: 1})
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
