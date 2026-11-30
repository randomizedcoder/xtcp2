package main

import (
	"slices"
	"strconv"
	"strings"
)

// The ematch write space (gotc 21C): `tc filter add|change|replace|del`
// of basic and cgroup, and flow's `match`, with tc's ematch grammar and
// the cmp, nbyte, u32, meta and canid modules, in one corpus directory,
// ws/tcematch.
//
// tc's side is tc/f_basic.c, f_cgroup.c and f_flow.c's parse_fopt,
// m_ematch.c's parse_ematch with the bison grammar (emp_ematch.y) and the
// flex lexer (emp_ematch.l), and each module's parse_eopt in
// tc/em_<kind>.c, at v7.2.0. The kernel's side is net/sched/cls_basic.c,
// cls_cgroup.c, cls_flow.c, ematch.c and em_<kind>.c.
//
// Each write is the captured command, its setup in Pre, and a readback
// (`tc -d filter show`) records what the kernel kept. The rows pin the
// plan's leads (docs/netlink/upstream/iproute2-tc-ematch-write.md,
// W123-W155): a quoted run past strbuf's 512 bytes (W123), every quoted
// token sharing strbuf (W124), meta's mask walk testing the pointer
// (W125), a 63-byte kind left unterminated (W126), a word of 8191 bytes
// (W127; the hang itself is pinned in gotc's tests, a capture cannot end),
// the root kept from the previous line (W128), the lexer's leftover text
// and start condition carried to the next line (W129), meta's value on
// the right skipping the type adoption (W130), u32's nexthdr+ as two
// words (W131) and with junk (W132), u16 at an odd offset (W133), u32's
// values with no range check (W134), cmp, nbyte and meta narrowing
// (W135), the 12-bit needle length (W136), parse_layer reading one
// character (W137), cmp's nbyte message (W138), meta's usage naming ids
// that don't exist (W139), the messages' trailing newlines and canid's
// 400-rule cap (W140), the escapes (W141), a raw newline in a string
// (W142), bstrtoul's trailing junk (W144), canid's unchecked ids (W145),
// flow's operators after match (W146), basic and cgroup's strtol handle
// (W147), basic with no words (W148), a trailing word with no value
// (W149), explain and help (W150), a tree past MAX_MSG (W151), ipt
// aborting tc (W152) and ipset's lookup (W155). F25 (the undo after a
// tree that ends the line), W95 (repeated attributes) and W97 (flow's
// 4096 bound) are extended here.
//
// gotc refuses by name what waits for a later increment: police, every
// action but gact, and the ematch kinds ipset and ipt. It refuses W123,
// W124's realloc, W125, W126 and W128's container case, where tc reads or
// writes memory it doesn't own or never ends.
//
// Writes are plain only. Determinism: explicit prefs and handles, fixed
// MACs, no packets.

// tcEmatchModules are the qdisc, classifier, ematch and action modules
// the rows use.
var tcEmatchModules = []string{
	"sch_htb", "sch_ingress",
	"cls_basic", "cls_cgroup", "cls_flow",
	"em_canid", "em_cmp", "em_ipset", "em_meta", "em_nbyte", "em_u32",
	"act_gact", "act_police",
}

// The command heads: basic on d0's ingress, cgroup on d0's egress and
// flow on d1's htb, each pref 1 (flow 30) handle 1.
const (
	tcEmB = tcFwI + "pref 1 protocol all handle 1 basic "
	tcEmC = tcFwE + "pref 1 protocol all handle 1 cgroup "
	tcEmF = tcFwP + "pref 30 protocol ip handle 1 flow hash keys dst divisor 8 "
)

// tcEmMetaAll is one meta match per id in em_meta.c's table, ANDed.
var tcEmMetaAll = func() string {
	ids := []string{
		"random", "loadavg_1", "loadavg_5", "loadavg_15", "priority", "protocol", "pkt_type", "pkt_len",
		"data_len", "mac_len", "nf_mark", "fwmark", "tc_index", "rt_classid", "rt_iif", "vlan", "sk_family",
		"sk_state", "sk_reuse", "sk_refcnt", "sk_shutdown", "sk_proto", "sk_type", "sk_rcvbuf", "sk_rmem",
		"sk_wmem", "sk_omem", "sk_wmem_queue", "sk_snd_queue", "sk_rcv_queue", "sk_err_queue", "sk_fwd_alloc",
		"sk_sndbuf", "dev", "sk_bind_if",
	}
	m := make([]string, len(ids))
	for i, id := range ids {
		m[i] = "meta(" + id + " eq " + strconv.Itoa(i) + ")"
	}
	return strings.Join(m, " and ")
}()

// tcEmCanid is a canid match of n sff rules, as separate words, the
// parentheses quoted for the shell.
func tcEmCanid(n int) string {
	return "'canid('" + strings.Repeat(" sff 0x123", n) + " ')'"
}

// tcEmNbyte is an nbyte match of an n-byte quoted needle at offset 0.
func tcEmNbyte(n int) string {
	return `nbyte("` + strings.Repeat("x", n) + `" at 0)`
}

// tcEmNbyteBare is an nbyte match of an n-byte unquoted needle: a bare
// word is strdup'd, so it never touches strbuf (W123).
func tcEmNbyteBare(n int) string {
	return "nbyte(" + strings.Repeat("x", n) + " at 0)"
}

// tcematchSpace: basic, cgroup and flow's match over the ematch grammar
// and its five modules.
func tcematchSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	add := func(kind brKind, fix string, r readback, words string, pre []string) {
		val := bc(kind, fix, words, pre)
		cmds = append(cmds, val)
		rb[val.Name] = []readback{r}
	}
	// b is a basic row on d0's ingress: tcEmB, then "match 'tree'" and
	// the tail.
	b := func(kind brKind, fix, tree, tail string) {
		add(kind, fix, tcFwRbI, strings.TrimSpace(tcEmB+"match '"+tree+"' "+tail), tcFwriteBase)
	}
	base := tcFwriteBase

	// The grammar: AND, OR, NOT in any case, nesting (the flatten order),
	// a tree over several words, the tokens with no space between them,
	// and a second match.
	b(brPos, "g-and", "cmp(u8 at 0 eq 1) and cmp(u8 at 1 eq 2)", "classid 1:1")
	b(brPos, "g-or", "cmp(u8 at 0 eq 1) or cmp(u8 at 1 eq 2)", "classid 1:1")
	b(brPos, "g-not", "not cmp(u8 at 0 eq 1)", "classid 1:1")
	b(brPos, "g-case", "cmp(u8 at 0 eq 1) AND cmp(u8 at 1 eq 2) oR NoT cmp(u8 at 2 eq 3)", "classid 1:1")
	b(brPos, "g-chain", "cmp(u8 at 0 eq 1) and cmp(u8 at 1 eq 2) or cmp(u8 at 2 eq 3) and not cmp(u8 at 3 eq 4)", "classid 1:1")
	b(brPos, "g-nest", "cmp(u8 at 0 eq 1) and (cmp(u8 at 1 eq 2) or not (cmp(u8 at 2 eq 3))) and (cmp(u8 at 3 eq 4))",
		"classid 1:1")
	b(brPos, "g-deep", "((((cmp(u8 at 0 eq 1)))))", "classid 1:1")
	b(brPos, "g-first", "(cmp(u8 at 0 eq 1) or cmp(u8 at 1 eq 2)) and cmp(u8 at 2 eq 3)", "classid 1:1")
	b(brPos, "g-notnest", "not (cmp(u8 at 0 eq 1) and cmp(u8 at 1 eq 2))", "action pass")
	b(brPos, "g-tight", "cmp(u8 at 0 eq 1)and(cmp(u8 at 1 eq 2))or(not(cmp(u8 at 2 eq 3)))", "classid 1:1")
	b(brPos, "g-space", "  ( cmp ( u8 at 0 eq 1 ) )  ", "classid 1:1")
	add(brPos, "g-words", tcFwRbI, tcEmB+"match 'cmp(u8' at 0 eq '1)' and not 'cmp(u8' at 1 eq '2)' classid 1:1", base)
	add(brPos, "g-words2", tcFwRbI, tcEmB+"match '(' 'cmp(u8' at 0 eq '1)' or 'cmp(u8' at 1 eq '2)' ')' action pass", base)
	add(brCorner, "g-two", tcFwRbI, tcEmB+"match 'cmp(u8 at 0 eq 1)' match 'cmp(u8 at 1 eq 2)' classid 1:1", base)
	add(brPos, "g-first-word", tcFwRbI, tcEmB+"classid 1:1 match 'cmp(u8 at 0 eq 1)' action pass", base)
	add(brPos, "g-flowid", tcFwRbI, tcEmB+"match 'cmp(u8 at 0 eq 1)' flowid 1:2", base)
	add(brPos, "g-act", tcFwRbI, tcEmB+"match 'cmp(u8 at 0 eq 1)' action drop action pass", base)
	add(brPos, "g-actcls", tcFwRbI, tcEmB+"match 'cmp(u8 at 0 eq 1)' action drop classid 1:1", base)
	add(brCorner, "g-prefix", tcFwRbI, tcEmB+"m 'cmp(u8 at 0 eq 1)' c 1:1", base)
	add(brCorner, "g-empty-word", tcFwRbI, tcEmB+`match "" 'cmp(u8 at 0 eq 1)' "" classid 1:1`, base)
	add(brCorner, "g-quoted-kind", tcFwRbI, tcEmB+`match '"cmp"(u8 at 0 eq 1)' classid 1:1`, base)
	add(brCorner, "g-mid-quote", tcFwRbI, tcEmB+`match 'cmp(u8 at 0 eq 1"2")' classid 1:1`, base)

	// cmp: each keyword.
	b(brPos, "cmp-0", "cmp(u8 at 0 layer 1 eq 8)", "classid 1:1")
	b(brPos, "cmp-u16", "cmp(u16 at 2 layer network mask 0xff00 trans gt 20)", "classid 1:1")
	b(brPos, "cmp-u32", "cmp(u32 at 12 layer transport mask 0xffffffff lt 0x10000)", "action pass")
	b(brPos, "cmp-link", "cmp(u8 at 0 layer link eq 2)", "flowid 1:2")
	b(brPos, "cmp-l0", "cmp(u16 at 12 layer 0 eq 0x0800)", "classid 1:1")
	b(brPos, "cmp-l2", "cmp(u8 at 9 layer 2 trans eq 6)", "classid 1:1")
	b(brPos, "cmp-order", "cmp(u8 eq 1 at 3 trans mask 0xf layer 1)", "classid 1:1")
	b(brPos, "cmp-again", "cmp(u8 at 1 at 2 eq 3 eq 4)", "classid 1:1")
	b(brPos, "cmp-oct", "cmp(u8 at 010 eq 0x10)", "classid 1:1")

	// nbyte: needles bare and quoted, every escape, at and layer.
	b(brPos, "nbyte-0", `nbyte("abc" at 0)`, "classid 1:1")
	b(brPos, "nbyte-bare", "nbyte(abc at 4 layer transport)", "classid 1:1")
	b(brPos, "nbyte-layer", `nbyte("ababa" at 12 layer 1)`, "classid 1:1")
	b(brPos, "nbyte-esc", `nbyte("\x41\101\n\r\t\v\b\f\a\\\"\z\x4\7" at 0 layer 2)`, "classid 1:1")
	b(brPos, "nbyte-oct", `nbyte("\0\00\000\377" at 0)`, "classid 1:1")
	b(brPos, "nbyte-hex", `nbyte("\xff\x0\xAb\x7fz" at 0)`, "classid 1:1")
	b(brPos, "nbyte-space", `nbyte("a b  c" at 0)`, "classid 1:1")
	b(brPos, "nbyte-paren", `nbyte("(and)" at 0)`, "classid 1:1")
	add(brPos, "nbyte-words", tcFwRbI, tcEmB+`match 'nbyte("a' 'b"' at '1)' classid 1:1`, base)

	// u32: each alignment, nexthdr+, a negative offset.
	b(brPos, "u32-0", "u32(u32 0x0a000001 0xffffffff at 12)", "classid 1:1")
	b(brPos, "u32-u16", "u32(u16 0x1122 0xffff at 2)", "classid 1:1")
	b(brPos, "u32-u16-0", "u32(u16 0x1122 0xffff at 4)", "classid 1:1")
	b(brPos, "u32-u8", "u32(u8 0x11 0xff at 3)", "classid 1:1")
	b(brPos, "u32-u8-0", "u32(u8 0x11 0xf0 at 8)", "classid 1:1")
	b(brPos, "u32-nh", "u32(u16 0x1122 0xffff at nexthdr+4)", "classid 1:1")
	b(brPos, "u32-nh8", "u32(u8 6 0xff at nexthdr+9)", "classid 1:1")
	b(brPos, "u32-mask", "u32(u32 0xffffffff 0x0000ff00 at 0)", "classid 1:1")

	// meta: every id, shift and mask, VAR and INT on each side.
	b(brPos, "meta-all", tcEmMetaAll, "classid 1:1")
	b(brPos, "meta-0", "meta(priority eq 5)", "classid 1:1")
	b(brPos, "meta-gt", "meta(nf_mark gt 24)", "classid 1:1")
	b(brPos, "meta-mask", "meta(fwmark mask 0xff lt 3)", "classid 1:1")
	b(brPos, "meta-shift", "meta(priority shift 1 mask 0xf0 eq 3)", "classid 1:1")
	b(brPos, "meta-var", `meta("d0" eq dev)`, "classid 1:1")
	b(brPos, "meta-var-bind", `meta("d1" eq sk_bind_if)`, "classid 1:1")
	b(brPos, "meta-devint", "meta(dev eq 2)", "classid 1:1")
	b(brPos, "meta-ids", "meta(priority eq nf_mark)", "classid 1:1")
	b(brPos, "meta-idmask", "meta(priority mask 0xff eq tc_index shift 2 mask 0xf)", "classid 1:1")
	b(brPos, "meta-left", "meta(5 lt priority)", "classid 1:1")
	b(brPos, "meta-devs", "meta(dev eq sk_bind_if)", "classid 1:1")
	b(brPos, "meta-shift8", "meta(priority shift 8 eq 1)", "action pass")

	// canid: sff and eff, with and without masks.
	b(brPos, "canid-0", "canid(sff 0x123 sff 0x124 sff 0x125:0xf)", "classid 1:1")
	b(brPos, "canid-eff", "canid(eff 0x1234567 eff 0x1:0x1fffffff)", "classid 1:1")
	b(brPos, "canid-mix", "canid(sff 0x7ff:0x700 eff 0x12345678 sff 0)", "classid 1:1")

	// Modules mixed in one tree.
	b(brPos, "mixed", `cmp(u8 at 0 eq 1) and nbyte("ab" at 2) or u32(u8 1 0xff at 3) and not meta(priority eq 1) or canid(sff 0x1)`,
		"classid 1:1")

	// basic: every verb, a block, htb, the handle forms.
	bPre := tcFwritePre("tc " + tcEmB + "match 'cmp(u8 at 0 eq 1)' classid 1:1")
	for _, verb := range []string{"change", "replace"} {
		add(brPos, "b-"+verb, tcFwRbI, "filter "+verb+" dev d0 ingress pref 1 protocol all handle 1 basic"+
			" match 'cmp(u8 at 0 eq 2)' classid 1:2", bPre)
	}
	for _, verb := range []string{"del", "delete"} {
		add(brPos, "b-"+verb, tcFwRbI, "filter "+verb+" dev d0 ingress pref 1 protocol all handle 1 basic", bPre)
	}
	add(brPos, "b-replace-new", tcFwRbI, "filter replace dev d0 ingress pref 2 protocol all handle 2 basic"+
		" match 'cmp(u8 at 0 eq 2)' classid 1:2", bPre)
	add(brPos, "b-nohandle", tcFwRbI, tcFwI+"pref 1 protocol all basic match 'cmp(u8 at 0 eq 1)' classid 1:1", base)
	add(brPos, "b-cls", tcFwRbI, tcEmB+"classid 1:1", base)
	add(brPos, "b-act", tcFwRbI, tcEmB+"action pass", base)
	add(brPos, "b-block", tcFwRbBlock, "filter add block 10 pref 1 protocol all handle 1 basic match 'cmp(u8 at 0 eq 1)' classid 1:1", base)
	add(brPos, "b-htb", tcFwRbP, tcFwP+"pref 2 protocol ip handle 2 basic match 'u32(u8 6 0xff at 9)' classid 1:1", base)
	add(brPos, "b-egress", tcFwRbE, tcFwE+"pref 3 protocol ip handle 3 basic match 'meta(priority eq 1)' action drop", base)
	add(brPos, "b-chain", tcFwRbC7, tcFwI+"chain 7 pref 1 protocol all handle 1 basic match 'cmp(u8 at 0 eq 1)' action pass", base)
	add(brPos, "b-hex", tcFwRbI, tcFwI+"pref 1 protocol all handle 0x10 basic classid 1:1", base)

	// cgroup: every verb, each module, an empty nest.
	c := func(kind brKind, fix, words string, pre []string) { add(kind, fix, tcFwRbE, tcEmC+words, pre) }
	c(brPos, "c-0", "action pass", base)
	c(brPos, "c-cmp", "match 'cmp(u8 at 0 eq 1)' action drop", base)
	c(brPos, "c-u32", "match 'u32(u16 0x1122 0xffff at 2)' action pass", base)
	c(brPos, "c-nbyte", `match 'nbyte("abc" at 0 layer 2)' action pass`, base)
	c(brPos, "c-meta", "match 'meta(priority eq 1) or meta(nf_mark gt 2)' action pass", base)
	c(brPos, "c-canid", "match 'canid(sff 0x123 eff 0x1234)' action pass", base)
	c(brPos, "c-nest", "match 'not (cmp(u8 at 0 eq 1) or u32(u8 1 0xff at 1))' action pass", base)
	c(brPos, "c-empty", "", base)
	c(brPos, "c-match-only", "match 'cmp(u8 at 0 eq 1)' action pass action drop", base)
	cPre := tcFwritePre("tc " + tcEmC + "match 'cmp(u8 at 0 eq 1)' action pass")
	add(brPos, "c-replace", tcFwRbE, "filter replace dev d0 egress pref 1 protocol all handle 1 cgroup"+
		" match 'cmp(u8 at 0 eq 2)' action drop", cPre)
	add(brPos, "c-delpref", tcFwRbE, "filter del dev d0 egress pref 1", cPre)
	add(brCorner, "c-readd", tcFwRbE, tcFwE+"pref 1 protocol all handle 1 cgroup action drop", cPre)
	add(brPos, "c-block", tcFwRbBlock, "filter add block 10 pref 1 protocol all handle 1 cgroup match 'cmp(u8 at 0 eq 1)' action pass", base)

	// flow's match.
	fl := func(kind brKind, fix, words string, pre []string) { add(kind, fix, tcFwRbP, tcEmF+words, pre) }
	fl(brPos, "f-0", "match 'cmp(u8 at 0 layer 1 eq 8)' action drop", base)
	fl(brPos, "f-meta", "match 'meta(priority eq 1)' baseclass 1:1", base)
	fl(brPos, "f-u32", "match 'u32(u16 0x1122 0xffff at 2) and not canid(sff 1)' perturb 10", base)
	fl(brPos, "f-first", "baseclass 1:1 match 'nbyte(\"ab\" at 0)'  action pass", base)
	add(brPos, "f-map", tcFwRbP, tcFwP+"pref 31 protocol ip handle 2 flow map key mark divisor 16"+
		" match 'cmp(u8 at 0 eq 1)' baseclass 1:1", base)
	add(brPos, "f-ops", tcFwRbP, tcFwP+"pref 31 protocol ip handle 2 flow map key mark and 0xff"+
		" match 'cmp(u8 at 0 eq 1)' divisor 16", base)
	fPre := tcFwritePre("tc " + tcEmF + "match 'cmp(u8 at 0 eq 1)' baseclass 1:1")
	for _, verb := range []string{"change", "replace"} {
		add(brPos, "f-"+verb, tcFwRbP, "filter "+verb+" dev d1 parent 1: pref 30 protocol ip handle 1 flow"+
			" hash keys src divisor 8 match 'cmp(u8 at 0 eq 2)' baseclass 1:2", fPre)
	}
	add(brCorner, "f-change-nomatch", tcFwRbP, "filter change dev d1 parent 1: pref 30 protocol ip handle 1 flow"+
		" hash keys src divisor 8 baseclass 1:2", fPre)
	add(brPos, "f-del", tcFwRbP, "filter del dev d1 parent 1: pref 30 protocol ip handle 1 flow", fPre)

	// The plan's leads that tc sends.
	b(brBoundary, "w123-511", tcEmNbyte(511), "classid 1:1")
	b(brBoundary, "w123-512", tcEmNbyte(512), "classid 1:1")
	b(brBoundary, "w123-513", tcEmNbyte(513), "classid 1:1")
	b(brCorner, "w124", `nbyte("abc" at 0) or nbyte("xy" at 0)`, "classid 1:1")
	b(brCorner, "w124-meta", `meta("d0abc" eq dev) or nbyte("xy" at 0)`, "classid 1:1")
	b(brCorner, "w131", "u32(u8 6 0xff at nexthdr+ 4)", "classid 1:1")
	b(brCorner, "w132", "u32(u8 6 0xff at nexthdr+abc)", "classid 1:1")
	b(brCorner, "w132-q", `u32(u8 6 0xff at "nexthdr+4")`, "classid 1:1")
	b(brCorner, "w133", "u32(u16 0x1122 0xffff at 1)", "classid 1:1")
	b(brCorner, "w133-3", "u32(u16 0x1122 0xffff at 3)", "classid 1:1")
	b(brCorner, "w133-u8", "u32(u8 0x11 0xff at 6)", "classid 1:1")
	b(brBoundary, "w134", "u32(u32 0x100000001 0xffffffff at 0)", "classid 1:1")
	b(brBoundary, "w134-at", "u32(u32 1 0xffffffff at 0x100000000)", "classid 1:1")
	b(brBoundary, "w135-cmp", "cmp(u8 at 65536 eq 300)", "classid 1:1")
	b(brBoundary, "w135-mask", "cmp(u16 at 0 mask 0x100000000 eq 1)", "classid 1:1")
	b(brBoundary, "w135-neg", "cmp(u8 at 0 eq -2)", "classid 1:1")
	b(brBoundary, "w135-shift", "meta(priority shift 256 eq 1)", "classid 1:1")
	b(brBoundary, "w135-mmask", "meta(priority mask 0x100000000 eq 1)", "classid 1:1")
	b(brBoundary, "w135-nbyte", "nbyte(ab at 65537)", "classid 1:1")
	b(brBoundary, "w136-4095", tcEmNbyteBare(4095), "classid 1:1")
	b(brBoundary, "w136-4096", tcEmNbyteBare(4096), "classid 1:1")
	b(brBoundary, "w136-4097", tcEmNbyteBare(4097), "classid 1:1")
	b(brCorner, "w137", "cmp(u8 at 0 layer nonsense eq 1)", "classid 1:1")
	b(brCorner, "w137-tcp", "cmp(u8 at 0 layer tcp eq 1) and nbyte(a at 0 layer lnk)", "classid 1:1")
	b(brCorner, "w130-vv", `meta("a" eq "b")`, "classid 1:1")
	b(brCorner, "w142", "nbyte(\"a\nb\" at 0)", "classid 1:1")
	b(brCorner, "w144", "cmp(u8 at 12abc eq 1zz) and u32(u8 1 0xff at 4x)", "classid 1:1")
	b(brCorner, "w145", "canid(sff 0x80000123 sff 0x12g eff -1)", "classid 1:1")
	add(brBoundary, "w140-400", tcFwRbI, tcEmB+"match "+tcEmCanid(400)+" classid 1:1", base)
	add(brCorner, "w147", tcFwRbI, tcFwI+"pref 1 protocol all handle 08 basic classid 1:1", base)
	add(brCorner, "w147-colon", tcFwRbI, tcFwI+"pref 1 protocol all handle 1:2 basic classid 1:1", base)
	add(brCorner, "w147-neg", tcFwRbI, tcFwI+"pref 1 protocol all handle -1 basic classid 1:1", base)
	add(brCorner, "w147-foo", tcFwRbI, tcFwI+"pref 1 protocol all handle foo basic classid 1:1", base)
	two := tcFwritePre("tc "+tcEmB+"classid 1:1", "tc "+tcFwI+"pref 1 protocol all handle 2 basic classid 1:2")
	add(brCorner, "w147-cg", tcFwRbE, tcFwE+"pref 1 protocol all handle 0x1zz cgroup action pass", base)
	add(brCorner, "w95", tcFwRbI, tcEmB+"classid 1:1 classid 1:2 match 'cmp(u8 at 0 eq 1)' match 'cmp(u8 at 0 eq 2)'"+
		" action drop", base)
	add(brCorner, "w97", tcFwRbP, tcFwP+"pref 32 protocol ip handle 3 flow hash keys dst match "+tcEmCanid(300)+" or "+
		tcEmCanid(300)+" divisor 8 baseclass 1:1", base)

	// What gotc refuses by name; tc's answer is recorded.
	add(brPos, "out-police", tcFwRbI, tcEmB+"match 'cmp(u8 at 0 eq 1)' police rate 1mbit burst 10k drop", base)
	add(brPos, "out-police-act", tcFwRbI, tcEmB+"police rate 1mbit burst 10k drop action pass", base)
	add(brPos, "out-cg-police", tcFwRbE, tcEmC+"police rate 1mbit burst 10k drop", base)

	// Batches: two filters; the lexer's leftover NOT (W129); the root
	// kept for an empty tree (W128); strbuf read by the next line's
	// quoted kind (W124).
	batch := func(kind brKind, fix, name string, r readback, opts string, lines ...string) {
		cmds = append(cmds, bb(kind, fix, name, opts, false, batchFile(lines...), base))
		rb[cmds[len(cmds)-1].Name] = []readback{r}
	}
	batch(brPos, "batch", "two", tcFwRbI, "",
		tcEmB+`match "cmp(u8 at 0 eq 1)" classid 1:1`,
		tcFwI+`pref 2 protocol all handle 2 basic match 'nbyte("ab" at 0) and u32(u8 1 0xff at 0)' classid 1:2`)
	batch(brPos, "batch3", "three", tcFwRbE, "",
		tcEmC+`match "cmp(u8 at 0 eq 1)" action pass`,
		"filter replace dev d0 egress pref 1 protocol all handle 1 cgroup match 'meta(priority eq 2)' action drop",
		tcFwE+`pref 2 protocol all handle 2 basic match "canid(sff 1)" action pass`)
	batch(brCorner, "w128", "stale-root", tcFwRbP, "",
		tcFwP+`pref 2 protocol ip handle 2 basic match "cmp(u8 at 0 eq 1)" classid 1:1`,
		tcFwP+`pref 30 protocol ip handle 1 flow keys dst divisor 8 match '"' hash`)
	batch(brCorner, "w124-batch", "strbuf-kind", tcFwRbI, "",
		tcEmB+`match 'nbyte("cmp" at 0)' classid 1:1`,
		tcFwI+`pref 2 protocol all handle 2 basic match '"cmp"(u8 at 0 eq 1)' classid 1:2`)

	// tc looks the device up before parse_fopt, so its own refusals come
	// after an acknowledged request.
	ack1 := expect{RC: intp(1), RefusedBy: refAckThenFail}
	ack255 := expect{RC: intp(255), RefusedBy: refAckThenFail}
	k := func(errno string) expect { return expect{RC: intp(2), Errno: errno, RefusedBy: refKernel} }
	// tcCrash is tc killed by a signal (128 plus the signal) after its
	// device lookup was acknowledged.
	tcCrash := func(rc int) expect { return expect{RC: intp(rc), RefusedBy: refAckThenFail} }
	bB := func(fix, tree, tail string, exp expect, why string) badValue {
		return brBad(fix, strings.TrimSpace(tcEmB+"match '"+tree+"' "+tail), base, exp, why)
	}
	bad := []badValue{
		// The grammar's refusals: Parse error, then Illegal "ematch".
		bB("g-open", "cmp(u8 at 0 eq 1", "classid 1:1", ack1, "an unclosed match: Parse error, Illegal \"ematch\""),
		bB("g-noargs", "cmp()", "classid 1:1", ack1, "args need one ATTRIBUTE: Parse error"),
		bB("g-lead-and", "and cmp(u8 at 0 eq 1)", "classid 1:1", ack1, "a leading AND: Parse error"),
		bB("g-trail-and", "cmp(u8 at 0 eq 1) and", "classid 1:1", ack1, "a trailing AND reads classid as a kind: Parse error"),
		bB("g-paren", "(cmp(u8 at 0 eq 1)", "classid 1:1", ack1, "an unclosed parenthesis: Parse error"),
		bB("g-empty-paren", "()", "classid 1:1", ack1, "an empty parenthesis: Parse error"),
		bB("g-notnot", "not not cmp(u8 at 0 eq 1)", "classid 1:1", ack1, "invert takes one NOT: Parse error"),
		bB("g-kw-arg", "nbyte(or at 0)", "classid 1:1", ack1, "or is a token, even inside args: Parse error"),
		bB("g-nokind", "(u8 at 0)", "classid 1:1", ack1, "a parenthesis of words is not an expr: Parse error"),
		bB("g-two", "cmp(u8 at 0 eq 1)", "'cmp(u8 at 1 eq 2)' classid 1:1", ack1,
			"two matches with no relation: the second is look-ahead, then What is \"cmp(u8 at 1 eq 2)\"?"),
		bB("g-same-word", "cmp(u8 at 0 eq 1) cmp(u8 at 1 eq 2)", "classid 1:1", ack1,
			"the look-ahead came from the tree's own word, so the undo points at the tree: What is"),
		brBad("g-empty", tcEmB+`match "" classid 1:1`, base, ack1, "an empty word is skipped: classid is a kind, Parse error"),
		brBad("g-nomatch", tcEmB+"match", base, ack255, "match with no value: NEXT_ARG, rc 255 (W149)"),
		bB("unknown", "foo(bar)", "classid 1:1", ack1, "a kind not in the map: Unknown ematch"),
		bB("text", `text(kmp "abc" from 0 to 10)`, "classid 1:1", ack1, "tc has no text module: Unknown ematch"),
		bB("w126", strings.Repeat("a", 64)+"(x)", "classid 1:1", ack1, "a 64-byte kind is read unterminated (W126; gotc refuses)"),
		bB("w126-63", strings.Repeat("a", 63)+"(x)", "classid 1:1", ack1, "a 63-byte kind is read unterminated (W126; gotc refuses)"),
		bB("w126-62", strings.Repeat("a", 62)+"(x)", "classid 1:1", ack1, "a 62-byte kind fits: Unknown ematch"),
		// F25: a tree that ends the line.
		brBad("f25", tcEmB+"match 'cmp(u8 at 0 eq 1)'", base, ack1, "the undo puts the tree back: What is \"cmp(...)\"? (F25)"),
		brBad("f25-cg", tcEmC+"match 'cmp(u8 at 0 eq 1)'", base, ack1, "cgroup's F25"),
		brBad("f25-flow", tcEmF+"match 'cmp(u8 at 0 eq 1)'", base, ack1, "flow's F25: What is"),
		// cmp.
		bB("cmp-align", "cmp(u64 at 0 eq 1)", "classid 1:1", ack1, "cmp: invalid alignment"),
		bB("cmp-at", "cmp(u8 at)", "classid 1:1", ack1, "cmp: missing argument"),
		bB("cmp-off", "cmp(u8 at x eq 1)", "classid 1:1", ack1, "cmp: invalid offset, must be numeric"),
		bB("cmp-layer", "cmp(u8 at 0 layer 3 eq 1)", "classid 1:1", ack1, "cmp: illegal layer, must be in 0..2"),
		bB("cmp-layer-x", "cmp(u8 at 0 layer x eq 1)", "classid 1:1", ack1, "cmp: invalid layer"),
		bB("cmp-mask", "cmp(u8 at 0 mask zz eq 1)", "classid 1:1", ack1, "cmp: invalid mask"),
		bB("cmp-val", "cmp(u8 at 0 eq zz)", "classid 1:1", ack1, "cmp: invalid value"),
		bB("cmp-noval", "cmp(u8 at 0)", "classid 1:1", ack1, "cmp: offset and value required"),
		bB("cmp-nooff", "cmp(u8 eq 1)", "classid 1:1", ack1, "cmp: offset and value required"),
		bB("cmp-eq", "cmp(u8 at 0 eq)", "classid 1:1", ack1, "cmp: missing argument"),
		bB("w135-m1", "cmp(u8 at 0 eq -1)", "classid 1:1", ack1, "-1 is ULONG_MAX: cmp: invalid value (W135)"),
		bB("w138", "cmp(u8 at 0 foo 1 eq 1)", "classid 1:1", ack1, "cmp's error says nbyte: unknown parameter (W138)"),
		// nbyte.
		bB("nbyte-empty", `nbyte("" at 0)`, "classid 1:1", ack1, "nbyte: needle length is 0"),
		bB("nbyte-noat", "nbyte(abc)", "classid 1:1", ack1, "nbyte: offset required"),
		bB("nbyte-layer", "nbyte(abc at 0 layer 9)", "classid 1:1", ack1, "nbyte: illegal layer"),
		bB("nbyte-param", "nbyte(abc at 0 foo)", "classid 1:1", ack1, "nbyte: unknown parameter"),
		bB("nbyte-off", "nbyte(abc at zz)", "classid 1:1", ack1, "nbyte: invalid offset"),
		bB("nbyte-at", "nbyte(abc at)", "classid 1:1", ack1, "nbyte: missing argument"),
		// u32.
		bB("u32-align", "u32(u64 1 1 at 0)", "classid 1:1", ack1, "u32: invalid alignment"),
		bB("u32-key", "u32(u8)", "classid 1:1", ack1, "u32: missing key"),
		bB("u32-badkey", "u32(u8 zz 0xff at 0)", "classid 1:1", ack1, "u32: invalid key, must be numeric"),
		bB("u32-mask", "u32(u8 1)", "classid 1:1", ack1, "u32: missing mask"),
		bB("u32-badmask", "u32(u8 1 zz at 0)", "classid 1:1", ack1, "u32: invalid mask, must be numeric"),
		bB("u32-at", "u32(u8 1 0xff)", "classid 1:1", ack1, "u32: missing \"at\""),
		bB("u32-noat", "u32(u8 1 0xff of 0)", "classid 1:1", ack1, "u32: missing \"at\""),
		bB("u32-off", "u32(u8 1 0xff at)", "classid 1:1", ack1, "u32: missing offset"),
		bB("u32-nhoff", "u32(u8 1 0xff at nexthdr+)", "classid 1:1", ack1, "u32: missing offset after nexthdr+"),
		bB("u32-badoff", "u32(u8 1 0xff at zz)", "classid 1:1", ack1, "u32: invalid offset"),
		bB("u32-trailer", "u32(u8 1 0xff at 0 x)", "classid 1:1", ack1, "u32: unexpected trailer"),
		bB("u32-key8", "u32(u8 0x100 0xff at 0)", "classid 1:1", ack1, "Illegal key (>0xFF)"),
		bB("u32-mask8", "u32(u8 1 0x100 at 0)", "classid 1:1", ack1, "Illegal mask (>0xFF)"),
		bB("u32-key16", "u32(u16 0x10000 0xffff at 0)", "classid 1:1", ack1, "Illegal key (>0xFFFF)"),
		bB("u32-mask16", "u32(u16 1 0x10000 at 0)", "classid 1:1", ack1, "Illegal mask (>0xFFFF)"),
		bB("u32-align32", "u32(u32 1 0xffffffff at 2)", "classid 1:1", ack1, "u32: invalid offset alignment"),
		// meta.
		bB("meta-none", "meta()", "classid 1:1", ack1, "args need one ATTRIBUTE: Parse error"),
		bB("meta-list", "meta(list)", "classid 1:1", ack1, "meta(list) prints the table and fails"),
		bB("meta-op", "meta(priority)", "classid 1:1", ack1, "meta: missing operand"),
		bB("meta-ne", "meta(priority ne 1)", "classid 1:1", ack1, "meta: invalid operand"),
		bB("meta-rval", "meta(priority eq)", "classid 1:1", ack1, "meta: missing rvalue"),
		bB("meta-trailer", "meta(priority eq 1 2)", "classid 1:1", ack1, "meta: unexpected trailer"),
		bB("meta-shift", "meta(priority shift)", "classid 1:1", ack1, "meta: missing argument"),
		bB("meta-badshift", "meta(priority shift zz eq 1)", "classid 1:1", ack1, "meta: invalid shift, must be numeric"),
		bB("meta-badmask", "meta(priority mask zz eq 1)", "classid 1:1", ack1, "meta: invalid mask, must be numeric"),
		bB("meta-id", "meta(foo eq 1)", "classid 1:1", ack1, "meta: unknown meta id, with its own newline (W140)"),
		bB("meta-compat", `meta(priority eq "x" )`, "classid 1:1", k("EINVAL"),
			"a value on the right skips the adoption: INT against VAR (W130)"),
		bB("w130", `meta(dev eq "d0")`, "classid 1:1", k("EINVAL"),
			"the usage's own form sends INT|DEV against VAR|VALUE (W130)"),
		bB("w125", `meta("x" eq priority)`, "classid 1:1", k("ENOTSUP"),
			"is_compatible walks past priority's mask into .rodata and finds a v: VAR priority, Operation not supported (W125; gotc refuses)"),
		bB("w139", "meta(indev eq 1)", "classid 1:1", ack1, "the usage's indev is no id (W139)"),
		bB("w139-tc", "meta(tcindex mask 0xf0 eq 0xf0)", "classid 1:1", ack1, "the usage's tcindex is no id (W139)"),
		bB("meta-ids-bad", "meta(dev eq priority shift 1 mask 2 3)", "classid 1:1", ack1, "meta: unexpected trailer"),
		// canid.
		bB("canid-none", "canid()", "classid 1:1", ack1, "args need one ATTRIBUTE: Parse error"),
		bB("canid-key", "canid(xff 1)", "classid 1:1", ack1, "canid: invalid key"),
		bB("canid-arg", "canid(sff)", "classid 1:1", ack1, "canid: missing argument"),
		bB("w140-canid", "canid(sff zz)", "classid 1:1", ack1, "Improperly formed CAN ID & mask, with its own newline (W140)"),
		brBad("w140-401", tcEmB+"match "+tcEmCanid(401)+" classid 1:1", base, ack1,
			"canid: Too many arguments on input, at 401 rules (W140)"),
		// The escapes.
		bB("w141-oct", `nbyte("\400" at 0)`, "classid 1:1", ack1, "octal escape sequence out of range"),
		bB("w141-9", `nbyte("\9" at 0)`, "classid 1:1", ack1, "invalid octale escape sequence (W141)"),
		bB("w141-0123", `nbyte("\0123" at 0)`, "classid 1:1", ack1, "\\0123 is the longer \\\\[0-9]+ match (W141)"),
		bB("str-open", `nbyte("abc at 0)`, "classid 1:1", ack1, "an unterminated string eats the line: Parse error"),
		// The leads tc refuses.
		bB("w135-nbyte-neg", "nbyte(ab at -1)", "classid 1:1", ack1, "nbyte: invalid offset"),
		bB("w136-0", `nbyte(""""at 0)`, "classid 1:1", ack1, "two empty strings: nbyte: needle length is 0"),
		bB("w146", "cmp(u8 at 0 eq 1)", "and 0xff", ack1, "and after a tree is AND: Parse error (W146)"),
		brBad("w146-flow", tcFwP+"pref 31 protocol ip handle 2 flow map key mark divisor 16 match 'cmp(u8 at 0 eq 1)' and 0xff",
			base, ack1, "flow's and after match is the grammar's AND: Parse error (W146)"),
		brBad("w148", tcFwI+"pref 1 protocol all handle 1 basic", base, k("EINVAL"),
			"basic with no words sends no TCA_OPTIONS (W148)"),
		brBad("w149-cls", tcEmB+"classid", base, ack255, "classid with no value: NEXT_ARG (W149)"),
		brBad("w149-act", tcEmB+"action", base, ack255, "action with no value: NEXT_ARG (W149)"),
		brBad("w149-cg", tcEmC+"match", base, ack255, "cgroup's match with no value (W149)"),
		brBad("w149-flow", tcEmF+"match", base, ack255, "flow's match with no value (W149)"),
		brBad("w150", tcEmB+"help", base, ack1, "basic explain, copied from u32 (W150)"),
		brBad("w150-h", tcEmB+"h", base, ack1, "help is exact: What is \"h\"? (W150)"),
		brBad("w150-cg", tcEmC+"help", base, ack1, "cgroup explain (W150)"),
		brBad("w150-cls", tcEmB+"classid zz", base, ack1, "Illegal \"classid\""),
		brBad("w150-cg-cls", tcEmC+"classid 1:1", base, ack1, "cgroup has no classid: What is \"classid\"?"),
		brBad("w151", tcEmB+"match "+strings.Repeat(tcEmCanid(400)+" or ", 5)+tcEmCanid(400)+" classid 1:1", base, k("EINVAL"),
			"a tree past MAX_MSG: addraw errors, truncated matches sent (W151)"),
		brBad("w127-late", tcEmB+"match 'cmp(u8 at 0 eq 1)' "+strings.Repeat("x", 8191)+" classid 1:1", base, ack1,
			"match argument too long. for the look-ahead word: EOF, then What is \"cmp(...)\"? (W127)"),
		brBad("w127-8190", tcEmB+"match 'cmp(u8 at 0 eq 1)' "+strings.Repeat("x", 8190)+" classid 1:1", base, ack1,
			"an 8190-byte look-ahead word is read: What is \"xxx...\"? (W127's contrast)"),
		bB("w124-args", `cmp("u8" at "0" eq "1")`, "classid 1:1", ack1,
			"each quoted arg overwrites strbuf: \"u8\" reads \"18\", cmp: invalid alignment (W124)"),
		bB("w124-kind", `nbyte("cmpzz" at 0) or "cmp"(u8 at 0 eq 1)`, "classid 1:1", ack1,
			"the quoted kind is read to strbuf's NUL: Unknown ematch \"cmpzz\" (W124)"),
		bB("w123-esc", `nbyte("`+strings.Repeat("x", 510)+`\x41`+strings.Repeat("y", 40)+`" at 0)`, "classid 1:1", tcCrash(134),
			"an escape at 511 then a 40-byte run: memcpy past strbuf, malloc(): invalid size, SIGABRT (W123; gotc refuses)"),
		bB("w124-realloc", `nbyte("abc" at 0) or `+tcEmNbyte(600), "classid 1:1", tcCrash(139),
			"a 600-byte string past strbuf: SIGSEGV (W123, W124; gotc refuses)"),
		brBad("b-change-new", "filter change dev d0 ingress pref 1 protocol all handle 3 basic classid 1:2", bPre, k("ENOENT"),
			"change of a handle that doesn't exist: Need both RTM_NEWTFILTER and NLM_F_CREATE"),
		brBad("c-change", "filter change dev d0 egress pref 1 protocol all handle 1 cgroup match 'cmp(u8 at 0 eq 2)' action drop",
			cPre, k("ENOENT"), "cgroup's get returns NULL, so change finds nothing (K2)"),
		brBad("c-del", "filter del dev d0 egress pref 1 protocol all handle 1 cgroup", cPre, k("ENOENT"),
			"cgroup's get returns NULL: Specified filter handle not found (K2)"),
		brBad("c-add-again", tcFwE+"pref 1 protocol all handle 2 cgroup action drop", cPre, k("ENOENT"),
			"a second cgroup handle in one prio (K2)"),
		brBad("c-nohandle", tcFwE+"pref 2 protocol all cgroup action pass", base, k("EINVAL"), "cgroup needs a handle"),
		brBad("w147-del", tcFwI+"pref 1 protocol all handle 08 basic", two, k("EINVAL"),
			"handle 08 is 0: a delete of the whole prio with a kind, refused (W147)"),
		brBad("w152", tcEmB+"match 'ipt(-m mark --mark 1)' classid 1:1", base, tcCrash(134),
			"ipt: free(): invalid size, SIGABRT (W152; refused by name)"),
		brBad("w155", tcEmB+"match 'ipset(foo src)' classid 1:1", base, ack1, "an unknown set (W155; refused by name)"),
		brBad("w155-ok", tcEmB+"match 'ipset(foo src,dst)' classid 1:1", base, ack1, "an unknown set (refused by name)"),
		bbBad("w129", "leftover", "-force", false, batchFile(
			tcEmB+`match "cmp(u8 at 0 eq 1)" "x not"`,
			tcFwI+`pref 2 protocol all handle 2 basic match "cmp(u8 at 0 eq 2)" classid 1:1`), base, ack1,
			"line 1's look-ahead word leaves \" not\" in flex's buffer: line 2 is sent inverted (W129)"),
		bbBad("w129-str", "open-string", "-force", false, batchFile(
			tcEmB+`match '"abc'`,
			tcFwI+`pref 2 protocol all handle 2 basic match "cmp(u8 at 0 eq 2)" classid 1:1`), base, ack1,
			"line 1 ends inside a string: line 2 starts in <lexstr> (W129)"),
		bbBad("w129-stop", "no-force", "", false, batchFile(
			tcEmB+`match "cmp(u8 at 0 eq 1)" "x not"`,
			tcFwI+`pref 2 protocol all handle 2 basic match "cmp(u8 at 0 eq 2)" classid 1:1`), base, ack1,
			"without -force the batch stops at line 1"),
	}
	sp := &space{
		Name: "tcematch",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  slices.Clone(bad),
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		r := tcBuildMods(tcEmatchModules, vals)
		r.Readback = rb[vals[len(vals)-1].Name]
		return r
	}
	return sp
}
