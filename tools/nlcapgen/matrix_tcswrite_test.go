package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestTcSwriteSpace pins the scheduler write rows (gotc 18C): every
// increment-15 kind's add bodies, change, replace and delete on each, the
// classful kinds' classes, the leads, a batch and the refusals.
//
// go test ./tools/nlcapgen/ -run TestTcSwriteSpace
func TestTcSwriteSpace(t *testing.T) {
	rows, err := matrixRows(families["tcswrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 114 {
		t.Errorf("%d rows, want 114 (69 commands plain, 45 negatives)", len(rows))
	}
	byCmd := map[string]row{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "tcswrite/") {
			t.Errorf("%s: not in tcswrite/", r.ID)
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
		if w := tcSwriteWords(r); strings.Contains(w, "dev lo") || strings.Contains(r.Cmd, "-netns") {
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
		{"positive: drr class quantum", "drr quantum 1514", true},
		{"positive: qfq class weight and maxpkt", "qfq weight 30 maxpkt 9000", true},
		{"positive: multiq", "root handle 1: multiq", true},
		{"positive: hfsc default", "root handle 1: hfsc default 10", true},
		{"positive: hfsc m1 d m2", "rt m1 2mbit d 10ms m2 1mbit", true},
		{"positive: hfsc umax dmax rate", "sc umax 1500 dmax 10ms rate 1mbit", true},
		{"positive: ets quanta and priomap", "ets bands 3 strict 1 quanta 1500 3000 priomap 2 1 0", true},
		{"positive: ets class quantum", "ets quantum 2000", true},
		{"positive: mqprio software", "queues 4@0 4@4 hw 0", true},
		{"positive: taprio cycle-time-extension", "cycle-time-extension 1000", true},
		{"positive: taprio txtime-assist", "flags 0x1 txtime-delay 200000", true},
		{"positive: taprio H and R entries", "sched-entry H 01 300000 sched-entry R 02", true},
		{"positive: cbs", "cbs idleslope 20000 sendslope -980000", true},
		{"positive: etf deadline_mode", "deadline_mode", true},
		{"positive: delete", "qdisc delete dev d1 root", true},
		{"positive: class delete", "class delete dev d0 classid 1:10", true},
		{"lead: W27 priomap 256", "priomap 256 1 2", true},
		{"lead: W30 queues twice", "queues 4@0 4@4 queues 4@0 4@4", true},
		{"lead: W31 hw before mode", "hw 0 mode channel", true},
		{"lead: W31 mode before hw", "mode channel hw 0", true},
		{"lead: W32 one min_rate", "min_rate 1mbit hw 1", true},
		{"lead: W33 invarg", "mqprio bogus", true},
		{"lead: W34 base-time", "base-time zz", true},
		{"lead: W35 flags", "flags zz", true},
		{"lead: W36 no num_tc", "taprio map 0 1 queues 1@0", true},
		{"lead: W39 umax wrap", "umax 5000 dmax 100ms", true},
		{"lead: W40 concave m1", "umax 100000 dmax 1us", true},
		{"lead: W41 two errors", "rt m1 bogus m2 1mbit", true},
		{"lead: W41 curve repeat", "rt m2 1mbit sc m2 2mbit", true},
		{"lead: W3 ets bands 0", "ets bands 0 bands 3", true},
		{"boundary: hfsc 32-bit rate", "rt m2 40gbit", true},
		{"corner: K46 drr change without options", "qdisc change dev d0 root handle 1: drr", true},
		{"negative: W26 17 quanta are not captured", "quanta 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1 1", false},
		{"negative: W38 hfsc rate 0 is not captured", "rate 0", false},
		{"negative: no show command is captured", "qdisc show", false},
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
	for _, k := range tcSwriteKinds {
		for _, verb := range []string{"0", "-change", "-replace", "-delete"} {
			if !fixes[k.name+verb] {
				t.Errorf("%s has no %s row", k.name, verb)
			}
		}
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["tcswrite"](), matrixOpts{Seed: 1})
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
