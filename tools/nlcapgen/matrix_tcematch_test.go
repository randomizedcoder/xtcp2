package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestTcEmatchSpace pins the ematch write rows (gotc 21C): basic and
// cgroup's verbs, flow's match, each grammar form and module keyword, the
// leads, the refusals by name and the batches.
//
// go test ./tools/nlcapgen/ -run TestTcEmatchSpace
func TestTcEmatchSpace(t *testing.T) {
	rows, err := matrixRows(families["tcematch"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 257 {
		t.Errorf("%d rows, want 257 (144 commands plain, 113 negatives)", len(rows))
	}
	byCmd := map[string]row{}
	fixes := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "tcematch/") {
			t.Errorf("%s: not in tcematch/", r.ID)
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
		if w := tcAwriteWords(r); strings.Contains(w, "dev lo") || strings.Contains(r.Cmd, "-netns") {
			t.Errorf("%s: writes outside its dummies: %q", r.ID, r.Cmd)
		}
		if r.Expect.RefusedBy == refNone && len(r.Readback) == 0 {
			t.Errorf("%s: a positive write with no readback", r.ID)
		}
		// A capture cannot end on a row that hangs tc (W127, W128's
		// container case): no word of 8191 bytes or more is the first
		// word of a tree.
		if strings.Contains(r.Cmd, "match '"+strings.Repeat("x", 8191)) {
			t.Errorf("%s: a tree's first word of 8191 bytes hangs tc", r.ID)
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
			if strings.Contains(r.Cmd, sub) || strings.Contains(strings.Join(preCmds(r), "\n"), sub) {
				return true
			}
		}
		return false
	}

	tests := []struct {
		description string
		sub         string // a substring some row's command (or batch file) holds
		expected    bool
	}{
		{"positive: and", "cmp(u8 at 0 eq 1) and cmp(u8 at 1 eq 2)", true},
		{"positive: or", "cmp(u8 at 0 eq 1) or cmp(u8 at 1 eq 2)", true},
		{"positive: not", "'not cmp(u8 at 0 eq 1)'", true},
		{"positive: any case", "AND cmp(u8 at 1 eq 2) oR NoT", true},
		{"positive: nesting", "and (cmp(u8 at 1 eq 2) or not (cmp(u8 at 2 eq 3))) and (cmp(u8 at 3 eq 4))", true},
		{"positive: deep nesting", "((((cmp(u8 at 0 eq 1)))))", true},
		{"positive: no spaces", "cmp(u8 at 0 eq 1)and(cmp(u8 at 1 eq 2))or(not(", true},
		{"positive: a tree over words", "'cmp(u8' at 0 eq '1)' and not", true},
		{"positive: a second match", "match 'cmp(u8 at 0 eq 1)' match 'cmp(u8 at 1 eq 2)'", true},
		{"positive: an empty word skipped", `match "" 'cmp(u8 at 0 eq 1)' ""`, true},
		{"positive: a quoted kind", `'"cmp"(u8 at 0 eq 1)'`, true},
		{"positive: cmp every keyword", "cmp(u16 at 2 layer network mask 0xff00 trans gt 20)", true},
		{"positive: cmp lt and transport", "layer transport mask 0xffffffff lt 0x10000", true},
		{"positive: cmp link", "layer link eq 2", true},
		{"positive: nbyte bare", "nbyte(abc at 4 layer transport)", true},
		{"positive: nbyte escapes", `\x41\101\n\r\t\v\b\f\a\\\"\z`, true},
		{"positive: nbyte octal", `\0\00\000\377`, true},
		{"positive: u32 u8", "u32(u8 0x11 0xff at 3)", true},
		{"positive: u32 u16", "u32(u16 0x1122 0xffff at 2)", true},
		{"positive: u32 u32", "u32(u32 0x0a000001 0xffffffff at 12)", true},
		{"positive: u32 nexthdr+", "at nexthdr+4", true},
		{"positive: meta every id", "meta(sk_fwd_alloc eq 31) and meta(sk_sndbuf eq 32) and meta(dev eq 33) and meta(sk_bind_if eq 34)", true},
		{"positive: meta shift and mask", "meta(priority shift 1 mask 0xf0 eq 3)", true},
		{"positive: meta var left", `meta("d0" eq dev)`, true},
		{"positive: meta two ids", "meta(priority mask 0xff eq tc_index shift 2 mask 0xf)", true},
		{"positive: meta int left", "meta(5 lt priority)", true},
		{"positive: canid sff", "canid(sff 0x123 sff 0x124 sff 0x125:0xf)", true},
		{"positive: canid eff", "canid(eff 0x1234567 eff 0x1:0x1fffffff)", true},
		{"positive: basic in a block", "filter add block 10 pref 1 protocol all handle 1 basic", true},
		{"positive: basic on htb", "handle 2 basic match 'u32(u8 6 0xff at 9)' classid 1:1", true},
		{"positive: basic in chain 7", "chain 7 pref 1 protocol all handle 1 basic", true},
		{"positive: cgroup empty", "handle 1 cgroup", true},
		{"positive: flow match", "flow hash keys dst divisor 8 match", true},
		{"positive: flow map with match", "flow map key mark divisor 16 match", true},
		{"lead: W123 513-byte run", `nbyte("` + strings.Repeat("x", 513) + `"`, true},
		{"lead: W123 escape then run", `\x41` + strings.Repeat("y", 40), true},
		{"lead: W124 shared strbuf", `nbyte("abc" at 0) or nbyte("xy" at 0)`, true},
		{"lead: W124 quoted args", `cmp("u8" at "0" eq "1")`, true},
		{"lead: W124 realloc", `nbyte("abc" at 0) or nbyte("` + strings.Repeat("x", 600), true},
		{"lead: W125 mask walk", `meta("x" eq priority)`, true},
		{"lead: W126 64-byte kind", strings.Repeat("a", 64) + "(x)", true},
		{"lead: W127 too long", strings.Repeat("x", 8191) + " classid", true},
		{"lead: W128 stale root", `match '\''"'\'' hash`, true}, // shq's quoting in the batch file
		{"lead: W129 leftover", `"x not"`, true},
		{"lead: W129 open string", `match '\''"abc'\''`, true},
		{"lead: W130 value on the right", `meta(dev eq "d0")`, true},
		{"lead: W131 nexthdr+ two words", "at nexthdr+ 4", true},
		{"lead: W132 nexthdr+ junk", "at nexthdr+abc", true},
		{"lead: W133 u16 at 1", "u32(u16 0x1122 0xffff at 1)", true},
		{"lead: W134 key over 32 bits", "0x100000001", true},
		{"lead: W135 cmp narrowing", "cmp(u8 at 65536 eq 300)", true},
		{"lead: W135 meta shift", "shift 256", true},
		{"lead: W136 4096-byte needle", "nbyte(" + strings.Repeat("x", 4096) + " at 0)", true},
		{"lead: W137 parse_layer", "layer nonsense", true},
		{"lead: W138 nbyte message", "cmp(u8 at 0 foo 1 eq 1)", true},
		{"lead: W139 indev", "meta(indev eq 1)", true},
		{"lead: W140 400 canid rules", strings.Repeat(" sff 0x123", 400) + " ')'", true},
		{"lead: W140 401 canid rules", strings.Repeat(" sff 0x123", 401) + " ')'", true},
		{"lead: W141 octal", `\0123`, true},
		{"lead: W142 raw newline", "\"a\nb\"", true},
		{"lead: W144 trailing junk", "at 12abc eq 1zz", true},
		{"lead: W145 canid ids", "sff 0x80000123", true},
		{"lead: W146 and after match", "match 'cmp(u8 at 0 eq 1)' and 0xff", true},
		{"lead: W147 handle 08", "handle 08 basic", true},
		{"lead: W148 no words", "pref 1 protocol all handle 1 basic", true},
		{"lead: W149 trailing classid", "handle 1 basic classid", true},
		{"lead: W150 h", "handle 1 basic h", true},
		{"lead: W151 past MAX_MSG", strings.Repeat(" sff 0x123", 400) + " ')' or 'canid('", true},
		{"lead: W152 ipt", "ipt(-m mark --mark 1)", true},
		{"lead: W155 ipset", "ipset(foo src)", true},
		{"lead: F25 tree at the end", "basic match 'cmp(u8 at 0 eq 1)'", true},
		{"lead: W95 repeated classid and match", "classid 1:1 classid 1:2 match", true},
		{"lead: W97 flow bound", "' or 'canid(' sff 0x123", true},
		{"refused by name: police", "police rate 1mbit", true},
		{"refused: text", "text(kmp", true},
		{"negative: no show command is captured", "filter show", false},
		{"negative: no first tree word of 8191 bytes", "match '" + strings.Repeat("x", 8191), false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := has(tc.sub); got != tc.expected {
				t.Errorf("a row with %q: %t, want %t", tc.sub, got, tc.expected)
			}
		})
	}

	// basic and cgroup have add, change, replace and delete; flow match
	// its verbs.
	for _, fix := range []string{
		"cmp-0", "b-change", "b-replace", "b-del", "b-delete",
		"c-0", "ng:c-change", "c-replace", "ng:c-del", "c-delpref",
		"f-0", "f-change", "f-replace", "f-del",
	} {
		if !fixes[strings.TrimPrefix(fix, "ng:")] {
			t.Errorf("no %s row", fix)
		}
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["tcematch"](), matrixOpts{Seed: 1})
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

// preCmds are r's setup commands.
func preCmds(r row) []string {
	out := make([]string, len(r.Pre))
	for i, p := range r.Pre {
		out[i] = p.Cmd
	}
	return out
}
