//go:build gotc_write

package gotc

import (
	"bytes"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// emRaw is addraw_l's bytes: zero padded to four, the padding inside the
// enclosing nest's length.
func emRaw(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// emM is one match's payload: its tcf_ematch_hdr, then each raw part.
func emM(kind, flags uint16, parts ...[]byte) []byte {
	b := xtcpnl.TcfEmatchHdr{Kind: kind, Flags: flags}.Append(nil)
	for _, p := range parts {
		b = append(b, emRaw(p)...)
	}
	return b
}

// emCont is a container match pointing at ref.
func emCont(flags uint16, ref uint32) []byte { return emM(xtcpnl.TcfEmKindContainer, flags, le32(ref)) }

// emCmpM is a cmp match.
func emCmpM(flags uint16, c xtcpnl.TcfEmCmp) []byte {
	return emM(xtcpnl.TcfEmKindCmp, flags, c.Append(nil))
}

// emNbyteM is an nbyte match: the struct, then the needle as its own raw.
func emNbyteM(flags uint16, off, n uint16, layer uint8, needle []byte) []byte {
	return emM(xtcpnl.TcfEmKindNbyte, flags, xtcpnl.TcfEmNbyte{Off: off, Len: n, Layer: layer}.Append(nil), needle)
}

// emMetaM is a meta match: the raw header, then TCA_EM_META_HDR (left,
// right) and the two values as attributes.
func emMetaM(left, right xtcpnl.TcfMetaVal, lv, rv []byte) []byte {
	return cat(emM(xtcpnl.TcfEmKindMeta, 0), attr(xtcpnl.TcaEmMetaHdr, right.Append(left.Append(nil))),
		attr(xtcpnl.TcaEmMetaLvalue, lv), attr(xtcpnl.TcaEmMetaRvalue, rv))
}

// emTreeA is a tca_id nest: HDR with nmatches, then LIST with matches
// 1..n, none flagged NLA_F_NESTED (addattr_nest).
func emTreeA(tcaID uint16, ms ...[]byte) []byte {
	list := make([]byte, 0, 64*len(ms))
	idx := uint16(0)
	for _, m := range ms {
		idx++
		list = append(list, attr(idx, m)...)
	}
	return attr(tcaID, cat(attr(xtcpnl.TcaEmatchTreeHdr, xtcpnl.TcfEmatchTreeHdr{NMatches: idx}.Append(nil)),
		attr(xtcpnl.TcaEmatchTreeList, list)))
}

// u8eq is cmp(u8 at off eq val): layer defaults to network.
func u8eq(off uint16, val uint32) xtcpnl.TcfEmCmp {
	return xtcpnl.TcfEmCmp{Val: val, Off: off, Align: xtcpnl.TcfEmAlignU8, Layer: 1}
}

// emExprUsage is m_ematch.c's EXPR usage.
const emExprUsage = "Usage: EXPR\n" +
	"where: EXPR  := TERM [ { and | or } EXPR ]\n" +
	"       TERM  := [ not ] { MATCH | '(' EXPR ')' }\n" +
	"       MATCH := module '(' ARGS ')'\n" +
	"       ARGS := ARG1 ARG2 ...\n" +
	"\n" +
	"Example: a(x y) and not (b(x) or c(x y z))\n"

// emBasicUsage is f_basic.c's explain.
const emBasicUsage = "Usage: ... basic [ match EMATCH_TREE ]\n" +
	"                 [ action ACTION_SPEC ] [ classid CLASSID ]\n" +
	"\n" +
	"Where:\tSELECTOR := SAMPLE SAMPLE ...\n" +
	"\tFILTERID := X:Y:Z\n" +
	"\tACTION_SPEC := ... look at individual actions\n" +
	"\n" +
	"NOTE: CLASSID is parsed as hexadecimal input.\n"

// TestGotcEmatchWrite is parse_ematch and its modules under basic, cgroup
// and flow (gotc 21W): the tree tc lays out, its messages, and each lead,
// with the state a batch carries from line to line.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcEmatchWrite
func TestGotcEmatchWrite(t *testing.T) {
	d0 := []Reply{rep(linkMsg(2, "d0")), rep(ack())}
	d1 := []Reply{rep(linkMsg(3, "d1")), rep(ack())}
	both := rep(linkMsg(2, "d0"), linkMsg(3, "d1"), done())
	basic := func(words ...string) []string {
		return append([]string{"filter", "add", "dev", "d0", "ingress", "pref", "1", "protocol", "all", "handle", "1", "basic"}, words...)
	}
	flow := func(words ...string) []string {
		return append([]string{"filter", "add", "dev", "d1", "parent", "1:", "pref", "30", "protocol", "ip", "handle", "1", "flow"}, words...)
	}
	const ingressAll = 0x00010300 // pref 1, htons(ETH_P_ALL)
	bf := func(attrs ...[]byte) *sentFilter {
		return &sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: tcHClsactIngress,
			attrs: cat(kind("basic"), opts(attrs...))}, ingressAll}
	}
	be := func(ms ...[]byte) []byte { return emTreeA(xtcpnl.TcaBasicEmatches, ms...) }
	cls11 := u32a(xtcpnl.TcaBasicClassid, 0x10001)
	xs := func(n int) string { return strings.Repeat("x", n) }
	// nest is n separate ( words around one cmp, then n ), then a classid:
	// each ( holds two parser states (invert and the paren).
	nest := func(n int) []string {
		w := make([]string, 0, 2*n+4)
		w = append(w, "match")
		for range n {
			w = append(w, "(")
		}
		w = append(w, "cmp(u8 at 0 eq 1)")
		for range n {
			w = append(w, ")")
		}
		return basic(append(w, "classid", "1:1")...)
	}
	canid := func(n int) string { return "canid(" + strings.Repeat("sff 0x123 ", n) + ")" }
	canidRules := func(n int) []byte {
		var b []byte
		for range n {
			b = xtcpnl.CanFilter{ID: 0x123, Mask: xtcpnl.CanSffMask | xtcpnl.CanEffFlag}.Append(b)
		}
		return b
	}
	tests := []struct {
		description string
		args        []string
		stdin       string
		replies     []Reply
		stderr      string // exact, or with errHas a substring
		errHas      bool
		rc          int
		reqs        int
		expected    *sentFilter // the last request
	}{
		{"positive: basic cmp then classid, in argv order",
			basic("match", "cmp(u8 at 0 layer 1 eq 8)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emCmpM(0, xtcpnl.TcfEmCmp{Val: 8, Align: xtcpnl.TcfEmAlignU8, Layer: 1})), cls11)},
		{"positive: cgroup u32 then gact pass",
			[]string{"filter", "add", "dev", "d0", "egress", "pref", "1", "protocol", "all", "handle", "1", "cgroup",
				"match", "u32(u16 0x1122 0xffff at 0)", "action", "pass"}, "", d0, "", false, 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: tcHClsactEgress,
				attrs: cat(kind("cgroup"), opts(
					emTreeA(xtcpnl.TcaCgroupEmatches, emM(xtcpnl.TcfEmKindU32, 0, xtcpnl.TcU32Key{Mask: 0xffff0000, Val: 0x11220000}.Append(nil))),
					attr(xtcpnl.TcaCgroupAct, fwGact(1, tcActOK))))}, ingressAll}},
		{"positive: flow match is EMATCHES(11) where argv puts it, MODE last",
			flow("hash", "keys", "dst", "divisor", "8", "match", "cmp(u8 at 0 eq 1)", "action", "drop"), "", d1, "", false, 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 3, handle: 1, parent: 0x10000,
				attrs: cat(kind("flow"), opts(u32a(xtcpnl.TcaFlowKeys, 2), u32a(xtcpnl.TcaFlowDivisor, 8),
					emTreeA(xtcpnl.TcaFlowEmatches, emCmpM(0, u8eq(0, 1))),
					attr(xtcpnl.TcaFlowAct, fwGact(1, tcActShot)), u32a(xtcpnl.TcaFlowMode, xtcpnl.FlowModeHash)))},
				30<<16 | infoIPPref}},
		{"positive: cmp's full keyword set",
			basic("match", "cmp(u16 at 3 layer 2 mask 0xff00 trans gt 20)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emCmpM(0, xtcpnl.TcfEmCmp{Val: 20, Mask: 0xff00, Off: 3, Align: xtcpnl.TcfEmAlignU16,
				Flags: xtcpnl.TcfEmCmpTrans, Layer: 2, Opnd: xtcpnl.TcfEmOpndGt})), cls11)},
		{"positive: nbyte, needle at offset and layer",
			basic("match", `nbyte("ababa" at 12 layer 1)`, "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emNbyteM(0, 12, 5, 1, []byte("ababa"))), cls11)},
		{"positive: u32 u8 at nexthdr+5: the byte shifted into place, offmask -1",
			basic("match", "u32(u8 0x12 0xff at nexthdr+5)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emM(xtcpnl.TcfEmKindU32, 0, xtcpnl.TcU32Key{Mask: 0x00ff0000, Val: 0x00120000, Off: 4, Offmask: -1}.Append(nil))), cls11)},
		{"positive: meta, id with shift and mask against a number",
			basic("match", "meta(priority shift 1 mask 0xf gt 2)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emMetaM(xtcpnl.TcfMetaVal{Kind: xtcpnl.TcfMetaTypeInt<<12 | 6, Shift: 1, Op: xtcpnl.TcfEmOpndGt},
				xtcpnl.TcfMetaVal{Kind: xtcpnl.TcfMetaTypeInt << 12}, le32(0xf), le32(2))), cls11)},
		{"positive: canid sff and eff with a mask",
			basic("match", "canid(sff 0x123 eff 0x1234:0xffff)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emM(xtcpnl.TcfEmKindCanid, 0, cat(
				xtcpnl.CanFilter{ID: 0x123, Mask: xtcpnl.CanSffMask | xtcpnl.CanEffFlag}.Append(nil),
				xtcpnl.CanFilter{ID: 0x1234 | xtcpnl.CanEffFlag, Mask: 0xffff | xtcpnl.CanEffFlag}.Append(nil)))), cls11)},
		{"positive: A and (B or not (C)) and (D): flatten's order, refs and flags",
			basic("match", "cmp(u8 at 0 eq 1) and (cmp(u8 at 1 eq 2) or not (cmp(u8 at 2 eq 3))) and (cmp(u8 at 3 eq 4))", "classid", "1:1"),
			"", d0, "", false, 0, 2,
			bf(be(emCmpM(xtcpnl.TcfEmRelAnd, u8eq(0, 1)), emCont(xtcpnl.TcfEmRelAnd, 3), emCont(0, 6),
				emCmpM(xtcpnl.TcfEmRelOr, u8eq(1, 2)), emCont(xtcpnl.TcfEmInvert, 5),
				emCmpM(0, u8eq(2, 3)), emCmpM(0, u8eq(3, 4))), cls11)},
		{"negative: ipt is refused by name (W152)",
			basic("match", "ipt(-m mark --mark 1)", "classid", "1:1"), "", d0,
			"gotc: not implemented: tc filter write of ematch kind ipt\n", false, 255, 1, nil},
		{"negative: ipset is refused by name",
			basic("match", "ipset(foo src)", "classid", "1:1"), "", d0,
			"gotc: not implemented: tc filter write of ematch kind ipset\n", false, 255, 1, nil},
		{"negative: a syntax error: the Parse error block, then Illegal \"ematch\"",
			basic("match", "cmp(", "classid", "1:1"), "", d0,
			"Parse error: syntax error\n... cmp( classid >>1:1<< ...\n" + emExprUsage + "Illegal \"ematch\"\n", false, 1, 1, nil},
		{"negative: an unknown kind",
			basic("match", "foo(x)", "classid", "1:1"), "", d0, "Unknown ematch \"foo\"\nIllegal \"ematch\"\n", false, 1, 1, nil},
		{"negative: a tree that ends the line is put back: What is (F25)",
			basic("match", "cmp(u8 at 0 eq 1)"), "", d0, "What is \"cmp(u8 at 0 eq 1)\"?\n" + emBasicUsage, false, 1, 1, nil},
		{"negative: a trailing police is NEXT_ARG's exit, before parse_police",
			basic("match", "cmp(u8 at 0 eq 1)", "police"), "", d0, "Command line is not complete. Try option \"help\"\n", false, 255, 1, nil},
		{"negative: cgroup's trailing police is NEXT_ARG's exit",
			[]string{"filter", "add", "dev", "d0", "egress", "pref", "1", "protocol", "all", "handle", "1", "cgroup", "police"}, "", d0,
			"Command line is not complete. Try option \"help\"\n", false, 255, 1, nil},
		{"negative: police rate with no value is incomplete (police is live, 22W)",
			basic("police", "rate"), "", d0, "Command line is not complete. Try option \"help\"\n", false, 255, 1, nil},
		{"boundary: a quoted run of 511 bytes is sent",
			basic("match", `nbyte("`+xs(511)+`" at 0)`, "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emNbyteM(0, 0, 511, 1, []byte(xs(511)))), cls11)},
		{"boundary: a quoted run of 512 bytes is sent",
			basic("match", `nbyte("`+xs(512)+`" at 0)`, "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emNbyteM(0, 0, 512, 1, []byte(xs(512)))), cls11)},
		{"boundary: a quoted run of 513 bytes writes past strbuf: refused (W123)",
			basic("match", `nbyte("`+xs(513)+`" at 0)`, "classid", "1:1"), "", d0,
			"gotc: not implemented: tc ematch quoted run past strbuf (W123)\n", false, 255, 1, nil},
		{"boundary: 4995 nested parens fit bison's 10000 states: parsed, then past the 16384 bound: tc's errors, and what fit is sent (W151)",
			nest(4995), "", d0, "addraw_l ERROR: message exceeded bound of 16384\naddattr_l ERROR: message exceeded bound of 16384\n", true, 0, 2, nil},
		{"boundary: 4996 nested parens exhaust YYMAXDEPTH: tc 7.2.0's stderr, byte for byte",
			nest(4996), "", d0, "Parse error: memory exhausted\n... " + strings.Repeat("( ", 4996) + ">>cmp(u8 at 0 eq 1)<< ...\n" +
				emExprUsage + "Illegal \"ematch\"\n", false, 1, 1, nil},
		{"boundary: an escape after 512 bytes grows strbuf by 512: a 513-byte needle is sent",
			basic("match", `nbyte("`+xs(512)+`\x41" at 0)`, "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emNbyteM(0, 0, 513, 1, []byte(xs(512)+"A"))), cls11)},
		{"corner: growing strbuf under an earlier quoted token is refused (W124)",
			basic("match", `nbyte("ab" at 0) or nbyte("`+xs(511)+`\x41\x42" at 0)`, "classid", "1:1"), "", d0,
			"gotc: not implemented: tc ematch strbuf realloc under a quoted token (W124)\n", false, 255, 1, nil},
		{"boundary: a 4095-byte needle fills len's 12 bits",
			basic("match", "nbyte("+xs(4095)+" at 0)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emNbyteM(0, 0, 4095, 1, []byte(xs(4095)))), cls11)},
		{"boundary: a 4096-byte needle sends len 0, layer kept (W136)",
			basic("match", "nbyte("+xs(4096)+" at 0)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emNbyteM(0, 0, 0, 1, []byte(xs(4096)))), cls11)},
		{"boundary: a 4097-byte needle at layer link sends len 1, layer 0: the overflow stays out of layer (W136)",
			basic("match", "nbyte("+xs(4097)+" at 0 layer link)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emNbyteM(0, 0, 1, 0, []byte(xs(4097)))), cls11)},
		{"boundary: canid with 400 rules is sent",
			basic("match", canid(400), "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emM(xtcpnl.TcfEmKindCanid, 0, canidRules(400))), cls11)},
		{"boundary: canid with 401 rules is tc's refusal",
			basic("match", canid(401), "classid", "1:1"), "", d0,
			"canid: Too many arguments on input\n\n... >>canid(sff 0x123 sff 0x123 ", true, 1, 1, nil},
		{"corner: every quoted token shares strbuf: the first needle is xyc (W124)",
			basic("match", `nbyte("abc" at 0) or nbyte("xy" at 0)`, "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emNbyteM(xtcpnl.TcfEmRelOr, 0, 3, 1, []byte("xyc")), emNbyteM(0, 0, 2, 1, []byte("xy"))), cls11)},
		{"corner: u16 at an odd offset is not shifted: bytes 2-3 (W133)",
			basic("match", "u32(u16 0x1122 0xffff at 1)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emM(xtcpnl.TcfEmKindU32, 0, xtcpnl.TcU32Key{Mask: 0xffff, Val: 0x1122}.Append(nil))), cls11)},
		{"corner: layer reads its first letter: tcp is transport, lnk is link (W137)",
			basic("match", "cmp(u8 at 0 layer tcp eq 1) and nbyte(a at 0 layer lnk)", "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emCmpM(xtcpnl.TcfEmRelAnd, xtcpnl.TcfEmCmp{Val: 1, Align: xtcpnl.TcfEmAlignU8, Layer: 2}),
				emNbyteM(0, 0, 1, 0, []byte("a"))), cls11)},
		{"corner: meta with the value on the right keeps INT|DEV against VAR|VALUE (W130)",
			basic("match", `meta(dev eq "eth0")`, "classid", "1:1"), "", d0, "", false, 0, 2,
			bf(be(emMetaM(xtcpnl.TcfMetaVal{Kind: xtcpnl.TcfMetaTypeInt<<12 | 5},
				xtcpnl.TcfMetaVal{Kind: xtcpnl.TcfMetaTypeVar<<12 | xtcpnl.TcfMetaIDValue}, le32(0), []byte("eth0"))), cls11)},
		{"corner: an unterminated string after a tree, in a batch: the old tree is resent (W128)",
			[]string{"-batch", "-"},
			"filter add dev d1 parent 1: pref 2 protocol ip handle 2 basic match \"cmp(u8 at 0 eq 1)\" classid 1:1\n" +
				"filter add dev d1 parent 1: pref 30 protocol ip handle 1 flow keys dst divisor 8 match '\"' hash\n",
			[]Reply{both, rep(ack()), rep(ack())}, "", false, 0, 3,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 3, handle: 1, parent: 0x10000,
				attrs: cat(kind("flow"), opts(u32a(xtcpnl.TcaFlowKeys, 2), u32a(xtcpnl.TcaFlowDivisor, 8),
					emTreeA(xtcpnl.TcaFlowEmatches, emCmpM(0, u8eq(0, 1))), u32a(xtcpnl.TcaFlowMode, xtcpnl.FlowModeHash)))},
				30<<16 | infoIPPref}},
		{"corner: line 1's leftover not starts line 2's tree, which is sent inverted (W129)",
			[]string{"-force", "-batch", "-"},
			"filter add dev d0 ingress pref 1 protocol all handle 1 basic match \"cmp(u8 at 0 eq 1)\" \"x not\"\n" +
				"filter add dev d0 ingress pref 2 protocol all handle 2 basic match \"cmp(u8 at 0 eq 2)\" classid 1:1\n",
			[]Reply{links(), rep(ack())}, "What is \"x not\"?\n" + emBasicUsage + "Command failed -:1\n", false, 1, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 2, parent: tcHClsactIngress,
				attrs: cat(kind("basic"), opts(be(emCmpM(xtcpnl.TcfEmInvert, u8eq(0, 2))), cls11))}, 2<<16 | 0x0300}},
		{"corner: basic with no words sends no TCA_OPTIONS (W148)",
			basic(), "", d0, "", false, 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: tcHClsactIngress,
				attrs: kind("basic")}, ingressAll}},
		{"corner: handle 08 on del is strtol's 0: the whole prio goes (W147)",
			[]string{"filter", "del", "dev", "d0", "ingress", "pref", "1", "protocol", "all", "handle", "08", "basic"}, "", d0, "", false, 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_DELTFILTER, flags: fReq, ifindex: 2, parent: tcHClsactIngress,
				attrs: kind("basic")}, ingressAll}},
		{"corner: and after flow's match is read as the tree's operator (W146)",
			flow("map", "key", "mark", "divisor", "16", "match", "cmp(u8 at 0 eq 1)", "and", "0xff"), "", d1,
			"Parse error: syntax error\n... cmp(u8 at 0 eq 1) and >>0xff<< ...\n" + emExprUsage + "Illegal \"ematch\"\n", false, 1, 1, nil},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			src := &fakeSource{replies: tc.replies}
			var out, errb bytes.Buffer
			rc := run(config{src: src, stdin: strings.NewReader(tc.stdin), sys: shareSys(t)}, tc.args, &out, &errb)
			okErr := errb.String() == tc.stderr
			if tc.errHas {
				okErr = strings.Contains(errb.String(), tc.stderr)
			}
			if rc != tc.rc || !okErr || len(src.reqs) != tc.reqs {
				t.Fatalf("rc %d reqs %d stdout %q stderr %q; want rc %d reqs %d stderr %q",
					rc, len(src.reqs), out.String(), errb.String(), tc.rc, tc.reqs, tc.stderr)
			}
			if tc.expected == nil {
				return
			}
			got := lastFilter(t, src.reqs)
			e := tc.expected
			if got.typ != e.typ || got.flags != e.flags || got.ifindex != e.ifindex || got.handle != e.handle ||
				got.parent != e.parent || got.info != e.info || !bytes.Equal(got.attrs, e.attrs) {
				t.Errorf("sent %+v info %#x\n attrs % x\nwant %+v info %#x\n attrs % x",
					got.sentWrite, got.info, got.attrs, e.sentWrite, e.info, e.attrs)
			}
		})
	}
}
