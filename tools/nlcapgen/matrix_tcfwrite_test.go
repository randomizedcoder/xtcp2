package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestTcFwriteSpace pins the filter write rows (gotc 20C): every kind's
// adds, change, replace and delete, chain add and del, a block filter, the
// gact words, the leads, the refusals by name and two batches.
//
// go test ./tools/nlcapgen/ -run TestTcFwriteSpace
func TestTcFwriteSpace(t *testing.T) {
	rows, err := matrixRows(families["tcfwrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 183 {
		t.Errorf("%d rows, want 183 (119 commands plain, 64 negatives)", len(rows))
	}
	byCmd := map[string]row{}
	fixes := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "tcfwrite/") {
			t.Errorf("%s: not in tcfwrite/", r.ID)
		}
		if r.InitNS || r.Serial || r.Proto != "route" {
			t.Errorf("%s: initns %t serial %t proto %q", r.ID, r.InitNS, r.Serial, r.Proto)
		}
		for _, m := range r.Modules {
			if !tdcGuestModules[m] {
				t.Errorf("%s: module %s is not one the guest has", r.ID, m)
			}
		}
		// Every write targets d0, d1, block 10 or (W75's if1junk) the
		// row's own lo, made in the row's own namespace.
		if w := tcAwriteWords(r); strings.Contains(w, "dev lo") || strings.Contains(r.Cmd, "-netns") {
			t.Errorf("%s: writes outside its dummies: %q", r.ID, r.Cmd)
		}
		// chain help and filter help write nothing, so read nothing back.
		if r.Expect.RefusedBy == refNone && len(r.Readback) == 0 && !strings.HasSuffix(r.Cmd, " help") {
			t.Errorf("%s: a positive write with no readback", r.ID)
		}
		k := r.Cmd + "|" + r.Axes["fix"]
		if _, dup := byCmd[k]; dup {
			t.Errorf("%s: %q twice", r.ID, k)
		}
		byCmd[k] = r
		fixes[r.Axes["fix"]] = true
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
		{"positive: u32 ip selectors", "match ip tos 0x10 0xff match ip protocol 6 0xff", true},
		{"positive: u32 ip6 selectors", "match ip6 flowlabel 0x12345 0xfffff", true},
		{"positive: u32 nexthdr+", "at nexthdr+13", true},
		{"positive: u32 ether", "match ether src aa:bb:cc:dd:ee:ff", true},
		{"positive: u32 hash table", "handle 2: u32 divisor 16", true},
		{"positive: u32 hashkey and link", "hashkey mask 0x000000ff at 12 link 2:", true},
		{"positive: u32 sample", "sample ip src 10.0.0.1/32 divisor 16 match", true},
		{"positive: u32 offset eat", "offset at 0 mask 0x0f00 shift 6 plus 0 eat", true},
		{"positive: u32 order, indev, skip_hw", "order 10 indev d1 skip_hw", true},
		{"positive: fw mask", "handle 6/0xff fw", true},
		{"positive: fw estimator", "estimator 1s 8s", true},
		{"positive: route fromif", "route fromif d0 to 3", true},
		{"positive: route realm name", "route from cosmos", true},
		{"positive: flow hash", "flow hash keys src,dst,proto,proto-src,proto-dst", true},
		{"positive: flow map ops", "map key priority and 0xff or 0x10 xor 0x1 rshift 2 addend 3", true},
		{"positive: matchall default protocol", "pref 3 handle 3 matchall", true},
		{"positive: gact goto chain", "action goto chain 5", true},
		{"positive: gact cookie", "cookie aabbccdd", true},
		{"positive: gact hw_stats", "hw_stats delayed", true},
		{"positive: chain add", "chain add dev d0 ingress chain 5", true},
		{"positive: chain del", "chain del dev d0 ingress chain 9", true},
		{"positive: block", "filter add block 10", true},
		{"positive: delete with no kind", "filter delete dev d0 egress pref 1", true},
		{"lead: W64 empty kind", `protocol all ""`, true},
		{"lead: W65 dev cut", "dev abcdefghijklmnopq", true},
		{"lead: W66 no dev", "filter add pref 1", true},
		{"lead: W67 block over parent", "block 10 parent 1:", true},
		{"lead: W68 pref 0 then 5", "pref 0 pref 5", true},
		{"lead: W70 dev before parse_fopt", "dev nosuch ingress pref 1 u32 bogus", true},
		{"lead: W71 kind cut", "matchallmatchallxx", true},
		{"lead: W72 estimator invarg", "estimator zz 1s", true},
		{"lead: W73 chain help", "chain help", true},
		{"lead: W74 classid wraps", "classid 100000001", true},
		{"lead: W75 if%u fallback", "dev if1junk", true},
		{"lead: W76 handle narrowed", "handle 100000800::5", true},
		{"lead: W77 ht empty", `ht ""`, true},
		{"lead: W78 u16 odd offset", "match u16 0x1234 0xffff at 1", true},
		{"lead: W79 nofrag last", "match ip nofrag", true},
		{"lead: W80 ip6 icmp_code", "match ip6 icmp_code 0 0xff", true},
		{"lead: W81 mark", "match mark 0x10 0xff match", true},
		{"lead: W83 mark without mask", "match mark 5", true},
		{"lead: W84 mask base", "match u32 1 255", true},
		{"lead: W85 ether trailing", "aa:bb:cc:dd:ee:ffzz", true},
		{"lead: W86 offset plus", "offset plus 70000", true},
		{"lead: W87 offset at", "offset at 65538", true},
		{"lead: W88 shift", "shift 258", true},
		{"lead: W89 hashkey at", "at 65536 link 2:", true},
		{"lead: W91 ht node", "ht 2:3:4", true},
		{"lead: W92 order", "order 0x1005", true},
		{"lead: W93 indev", "indev abcdefghijklmnopqr", true},
		{"lead: W95 repeated classid", "classid 1:1 classid 1:2", true},
		{"lead: W96 fw mask dropped", "handle 5/0xff fw", true},
		{"lead: W98 route order", "order 200", true},
		{"lead: W101 skip_sw last", "matchall skip_sw", true},
		{"lead: W102 skip_sw after action", "action drop skip_sw", true},
		{"lead: W103 proto-src addend accepted", "key proto-src addend", true},
		{"lead: W103 nfct-src addend", "key nfct-src addend", true},
		{"lead: W104 addend foo", "addend foo", true},
		{"lead: W105 addend first", "map addend 10.0.0.1 key src", true},
		{"lead: W106 and", "and zz", true},
		{"lead: W107 src,src", "key src,src", true},
		{"lead: W108 change sends MODE", "handle 1 flow divisor 16", true},
		{"lead: W109 identity mask", "and 0xffffffff", true},
		{"lead: W110 uninitialised probability", "pass abc", true},
		{"lead: W111 action action", "action drop action", true},
		{"lead: W112 sticky cookie", "cookie aabb action pass", true},
		{"lead: W113 33 actions", strings.Repeat("action pass ", 32) + "action pass", true},
		{"lead: W114 fallback kind", "cookie aa index 5", true},
		{"lead: W115 jump 0", "action jump 0", true},
		{"lead: W116 d", "action d", true},
		{"lead: W117 act", "action drop act pass", true},
		{"lead: W118 index then random", "index 5 random", true},
		{"lead: W119 empty cookie", `cookie ""`, true},
		{"lead: W120 probability message", "pass 10001", true},
		{"lead: W121 -force batch", "-force -batch b.txt", true},
		{"lead: W122 realm cache", "from cosmos to 3 from cosmos", true},
		{"lead: F5 strtol handle", "handle 0x10zz", true},
		{"lead: F6 trailing text", "handle 800::5x", true},
		{"boundary: pref 0xffff", "pref 0xffff", true},
		{"boundary: pref 0x10000", "pref 0x10000", true},
		{"refused by name: police", "police rate 1mbit", true},
		{"refused by name: mirred", "action mirred", true},
		{"refused by name: flower", "flower dst_ip", true},
		{"refused by name: flow match", "divisor 8 match", true},
		{"negative: no show command is captured", "filter show", false},
		{"negative: no actions-object write", "tc actions", false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := has(tc.sub); got != tc.expected {
				t.Errorf("a row with %q: %t, want %t", tc.sub, got, tc.expected)
			}
		})
	}

	// Every kind has adds, change, replace and delete.
	for _, kind := range []string{"u32", "fw", "route", "flow"} {
		for _, verb := range []string{"-0", "-change", "-replace", "-del"} {
			if kind == "u32" && verb == "-0" {
				continue
			}
			if !fixes[kind+verb] {
				t.Errorf("%s has no %s row", kind, verb)
			}
		}
	}
	for _, fix := range []string{"u32-0", "u32-delete", "m-0", "m-del", "ng:m-change", "ng:m-replace"} {
		if !fixes[fix] && !fixes[strings.TrimPrefix(fix, "ng:")] {
			t.Errorf("no %s row", fix)
		}
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["tcfwrite"](), matrixOpts{Seed: 1})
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
