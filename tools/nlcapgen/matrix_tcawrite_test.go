package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestTcAwriteSpace pins the AQM write rows (gotc 19C): every
// increment-16 kind's add bodies, change, replace and delete on each, the
// leads, a batch and the refusals.
//
// go test ./tools/nlcapgen/ -run TestTcAwriteSpace
func TestTcAwriteSpace(t *testing.T) {
	rows, err := matrixRows(families["tcawrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 160 {
		t.Errorf("%d rows, want 160 (132 commands plain, 28 negatives)", len(rows))
	}
	byCmd := map[string]row{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "tcawrite/") {
			t.Errorf("%s: not in tcawrite/", r.ID)
		}
		if r.InitNS || r.Serial || r.Proto != "route" {
			t.Errorf("%s: initns %t serial %t proto %q", r.ID, r.InitNS, r.Serial, r.Proto)
		}
		for _, m := range r.Modules {
			if !tdcGuestModules[m] {
				t.Errorf("%s: module %s is not one the guest has", r.ID, m)
			}
		}
		// Every write targets d0 or d1, made in the row's own namespace.
		if w := tcAwriteWords(r); strings.Contains(w, "dev lo") || strings.Contains(r.Cmd, "-netns") {
			t.Errorf("%s: writes outside its dummies: %q", r.ID, r.Cmd)
		}
		if r.Expect.RefusedBy == refNone && len(r.Readback) == 0 {
			t.Errorf("%s: a positive write with no readback", r.ID)
		}
		k := r.Cmd + "|" + r.Axes["fix"]
		if _, dup := byCmd[k]; dup {
			t.Errorf("%s: %q twice", r.ID, k)
		}
		byCmd[k] = r
	}
	has := func(sub string) bool {
		for _, r := range rows {
			if strings.Contains(r.Cmd, sub) {
				return true
			}
		}
		return false
	}

	tests := []struct {
		description string
		sub         string // a substring some row's command holds
		expected    bool
	}{
		{"positive: red flags and probability", "probability 0.02 ecn harddrop", true},
		{"positive: red qevents", "qevent early_drop block 10 qevent mark block 11", true},
		{"positive: gred setup with grio", "gred setup vqs 8 default 7 grio", true},
		{"positive: gred per-DP", "vq 0 prio 1 probability 0.02 ecn", true},
		{"positive: choke", "choke limit 1000 bandwidth 10Mbit ecn min 100 max 300 burst 200", true},
		{"positive: sfb penalties", "sfb penalty_rate 10 penalty_burst 20", true},
		{"positive: codel ce_threshold", "ecn ce_threshold 2ms", true},
		{"positive: pie no_dq_rate_estimator", "no_dq_rate_estimator", true},
		{"positive: fq_pie memory_limit", "memory_limit 16Mb", true},
		{"positive: hhf non_hh_weight", "non_hh_weight 4", true},
		{"positive: cake every preset", "cake interplanetary", true},
		{"positive: cake framing", "pppoe-ptm conservative", true},
		{"positive: cake_mq", "root handle 1: cake_mq diffserv4", true},
		{"positive: dualpi2 auto-config", "max_rtt 50ms typical_rtt 10ms", true},
		{"positive: dualpi2 packets", "step_thresh 30p", true},
		{"positive: plug release_indefinite", "plug release_indefinite", true},
		{"positive: skbprio", "skbprio limit 100", true},
		{"positive: delete", "qdisc delete dev d1 root", true},
		{"lead: W42 prio 300", "vq 1 prio 300", true},
		{"lead: W43 probability 1", "probability 1", true},
		{"lead: W44 choke thresholds wrap", "min 1500000 max 1600000 avpkt 3000", true},
		{"lead: W45 default before vqs", "vqs 4 default 3 vqs 2", true},
		{"lead: W46 ecn before setup", "gred ecn setup", true},
		{"lead: W47 rtt 0", "cake rtt 0", true},
		{"lead: W48 autorate then bandwidth", "autorate-ingress bandwidth 10Mbit", true},
		{"lead: W49 overhead accumulates", "ether-vlan ether-vlan", true},
		{"lead: W50 second preset", "cake lan metro", true},
		{"lead: W51 mpu 0", "ethernet mpu 0", true},
		{"lead: W52 alpha nan", "alpha nan", true},
		{"lead: W53 rtt_max wraps", "typical_rtt 2147.483648s", true},
		{"lead: W54 step_thresh 0", "step_thresh 0", true},
		{"lead: W55 bare percent", "classic_protection %", true},
		{"lead: W56 3*avpkt", "avpkt 1431655766", true},
		{"lead: W57 limit under max", "red limit 10000 min 30000", true},
		{"lead: W58 avpkt 0", "avpkt 0", true},
		{"lead: W59 sfb target wraps", "sfb target 1000000000", true},
		{"lead: W59 sfb help", "sfb help", true},
		{"lead: W60 plug limit kept", "plug limit 100 block", true},
		{"lead: W62 literal backslash-n", "cake overhead 300", true},
		{"lead: W63 overhead narrowed", "cake overhead 4294967296", true},
		{"boundary: W10 time past u32", "target 5000s", true},
		{"boundary: W16 32-bit red bandwidth", "bandwidth 40gbit", true},
		{"corner: zeros mean unset", "codel limit 0 target 0 interval 0", true},
		{"negative: no show command is captured", "qdisc show", false},
		{"negative: no class write (none of the kinds has a class parser)", "class add", false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := has(tc.sub); got != tc.expected {
				t.Errorf("a row with %q: %t, want %t", tc.sub, got, tc.expected)
			}
		})
	}

	// Every kind has add, change, replace and delete.
	fixes := map[string]bool{}
	for _, r := range rows {
		fixes[r.Axes["fix"]] = true
	}
	for _, k := range tcAwriteKinds {
		for _, verb := range []string{"0", "-change", "-replace", "-delete"} {
			if !fixes[k.name+verb] {
				t.Errorf("%s has no %s row", k.name, verb)
			}
		}
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["tcawrite"](), matrixOpts{Seed: 1})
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
