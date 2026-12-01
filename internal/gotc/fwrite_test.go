//go:build gotc_write

package gotc

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// sentFilter is a filter or chain request read back: sentWrite and
// tcm_info.
type sentFilter struct {
	sentWrite
	info uint32
}

func lastFilter(t *testing.T, reqs [][]byte) sentFilter {
	t.Helper()
	w := lastWrite(t, reqs)
	b := reqs[len(reqs)-1][nlHeaderLen:]
	return sentFilter{sentWrite: w, info: binary.LittleEndian.Uint32(b[16:20])}
}

// opts is a TCA_OPTIONS nest, as the filters send it: no NLA_F_NESTED.
func opts(p ...[]byte) []byte { return attr(xtcpnl.TcaOptions, cat(p...)) }

// u32a is a u32 attribute.
func u32a(t uint16, v uint32) []byte { return attr(t, u32le(v)) }

// fwGact is one action of a filter's table: its prio nest, KIND "gact",
// OPTIONS|NLA_F_NESTED with PARMS, then extra (cookie, flags).
func fwGact(prio uint16, action int32, extra ...[]byte) []byte {
	p := xtcpnl.TcGact{Action: action}.Append(nil)
	return attr(prio, cat(append([][]byte{attr(xtcpnl.TcaActKind, str0("gact")),
		attr(xtcpnl.TcaActOptions|unix.NLA_F_NESTED, attr(xtcpnl.TcaGactParms, p))}, extra...)...))
}

// u32Sel is a TCA_U32_SEL of flags and keys.
func u32SelAttr(flags uint8, s xtcpnl.TcU32Sel, keys ...xtcpnl.TcU32Key) []byte {
	s.Flags, s.NKeys, s.Keys = flags, uint8(len(keys)), keys
	return attr(xtcpnl.TcaU32Sel, s.Append(nil))
}

const (
	fAdd       = fReq | unix.NLM_F_EXCL | unix.NLM_F_CREATE
	infoIPPref = 0x0008 // htons(ETH_P_IP) as tcm_info's low half
	tcmBlock   = 0xFFFFFFFF
)

// TestGotcFilterWrite is tc_filter_modify (gotc 20W): the verbs, the loop
// and its checks, each kind's parse_fopt, the action frame and gact, and
// the leads.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcFilterWrite
func TestGotcFilterWrite(t *testing.T) {
	d0 := []Reply{rep(linkMsg(2, "d0")), rep(ack())}
	ip10 := xtcpnl.TcU32Key{Mask: 0xff000000, Val: 0x0a000000, Off: 12}
	ingress := []string{"filter", "add", "dev", "d0", "ingress"}
	with := func(words ...string) []string { return append(append([]string{}, ingress...), words...) }
	m := func(words ...string) []string {
		return append([]string{"filter", "add", "dev", "d0", "egress", "pref", "1", "protocol", "all", "handle", "1", "matchall"}, words...)
	}
	const egressAll = 0x00010300 // pref 1, htons(ETH_P_ALL)
	tests := []struct {
		description string
		args        []string
		replies     []Reply
		stderr      string
		rc          int
		reqs        int
		expected    *sentFilter
	}{
		{"positive: u32 match and classid: CLASSID in the loop, SEL with TERMINAL after it",
			with("pref", "1", "protocol", "ip", "u32", "match", "ip", "src", "10.0.0.0/8", "classid", "1:1"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, parent: tcHClsactIngress,
				attrs: cat(kind("u32"), opts(u32a(xtcpnl.TcaU32Classid, 0x10001), u32SelAttr(xtcpnl.TcU32Terminal, xtcpnl.TcU32Sel{}, ip10)))},
				1<<16 | infoIPPref}},
		{"positive: a u32 hash table: handle 2: and DIVISOR",
			with("pref", "3", "protocol", "ip", "handle", "2:", "u32", "divisor", "16"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 0x00200000, parent: tcHClsactIngress,
				attrs: cat(kind("u32"), opts(u32a(xtcpnl.TcaU32Divisor, 16)))}, 3<<16 | infoIPPref}},
		{"positive: fw HANDLE/MASK: MASK first, then CLASSID",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "pref", "10", "protocol", "ip", "handle", "6/0xff", "fw", "classid", "1:1"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 6, parent: 0x10000,
				attrs: cat(kind("fw"), opts(u32a(xtcpnl.TcaFwMask, 0xff), u32a(xtcpnl.TcaFwClassid, 0x10001)))}, 10<<16 | infoIPPref}},
		{"positive: route from and to set the handle tc computes",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "pref", "20", "protocol", "ip", "route", "from", "1", "to", "2", "classid", "1:1"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 0x00010002, parent: 0x10000,
				attrs: cat(kind("route"), opts(u32a(xtcpnl.TcaRoute4From, 1), u32a(xtcpnl.TcaRoute4To, 2), u32a(xtcpnl.TcaRoute4Classid, 0x10001)))},
				20<<16 | infoIPPref}},
		{"positive: flow hash: KEYS, DIVISOR, then MODE",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "pref", "30", "protocol", "ip", "handle", "1", "flow", "hash", "keys", "src,dst", "divisor", "1024"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: 0x10000,
				attrs: cat(kind("flow"), opts(u32a(xtcpnl.TcaFlowKeys, 3), u32a(xtcpnl.TcaFlowDivisor, 1024), u32a(xtcpnl.TcaFlowMode, xtcpnl.FlowModeHash)))},
				30<<16 | infoIPPref}},
		{"positive: matchall gact drop: the action table",
			m("action", "drop"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: tcHClsactEgress,
				attrs: cat(kind("matchall"), opts(attr(xtcpnl.TcaMatchallAct, fwGact(1, tcActShot))))}, egressAll}},
		{"positive: goto chain 5 is TC_ACT_GOTO_CHAIN|5",
			m("action", "goto", "chain", "5"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: tcHClsactEgress,
				attrs: cat(kind("matchall"), opts(attr(xtcpnl.TcaMatchallAct, fwGact(1, tcActGotoChain|5))))}, egressAll}},
		{"positive: chain add: NEWCHAIN with CHAIN and protocol 0",
			[]string{"chain", "add", "dev", "d0", "ingress", "chain", "5"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWCHAIN, flags: fAdd, ifindex: 2, parent: tcHClsactIngress,
				attrs: u32a(xtcpnl.TcaChain, 5)}, 0}},
		{"positive: delete with no kind sends pref only",
			[]string{"filter", "del", "dev", "d0", "ingress", "pref", "1"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_DELTFILTER, flags: fReq, ifindex: 2, parent: tcHClsactIngress}, 1 << 16}},
		{"positive: replace is CREATE alone and defaults protocol all",
			[]string{"filter", "replace", "dev", "d0", "egress", "pref", "1", "handle", "1", "matchall", "action", "pass"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fReq | unix.NLM_F_CREATE, ifindex: 2, handle: 1, parent: tcHClsactEgress,
				attrs: cat(kind("matchall"), opts(attr(xtcpnl.TcaMatchallAct, fwGact(1, tcActOK))))}, egressAll}},
		{"positive: change keeps protocol 0",
			[]string{"filter", "change", "dev", "d0", "egress", "pref", "1", "handle", "1", "matchall", "action", "pass"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fReq, ifindex: 2, handle: 1, parent: tcHClsactEgress,
				attrs: cat(kind("matchall"), opts(attr(xtcpnl.TcaMatchallAct, fwGact(1, tcActOK))))}, 1 << 16}},
		{"negative: fw police rate with no burst is W156's inverted message, after the device",
			with("pref", "1", "handle", "5", "fw", "police", "rate", "1mbit"),
			d0[:1], "'burst' requires 'rate'.\nIllegal \"police\"\n", 1, 1, nil},
		{"negative: an increment-23 action is refused by name", m("action", "pedit", "ex", "munge", "ip", "ttl", "set", "10"),
			d0[:1], notImpl + "tc filter action kind pedit\n", 255, 1, nil},
		{"negative: flower on a missing device is nodev first", []string{"filter", "add", "dev", "nosuch", "ingress", "flower"},
			[]Reply{rep(nlErr(unix.ENODEV))}, "Cannot find device \"nosuch\"\n", 1, 1, nil},
		{"negative: flow addend foo is get_addr's exit 1 (W104)",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "handle", "5", "flow", "map", "key", "src", "addend", "foo"},
			d0[:1], "Error: any valid address is expected rather than \"foo\".\n", 1, 1, nil},
		{"negative: an unknown action is gact's: Bad action type and usage, 255 (W114)", m("action", "foo"), d0[:1],
			"Bad action type foo\n" + gactExplainText, 255, 1, nil},
		{"negative: a kernel error prints tc_filter_modify's line", m("action", "drop"),
			[]Reply{rep(linkMsg(2, "d0")), rep(nlErr(unix.EEXIST))},
			"RTNETLINK answers: File exists\nWe have an error talking to the kernel\n", 2, 2, nil},
		{"negative: an empty kind sends no TCA_KIND (W64)", []string{"filter", "add", "dev", "d0", "ingress", ""}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, parent: tcHClsactIngress}, 0x0300}},
		{"boundary: pref 0xffff is accepted",
			[]string{"filter", "add", "dev", "d0", "egress", "pref", "0xffff", "protocol", "all", "handle", "1", "matchall", "action", "pass"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: tcHClsactEgress,
				attrs: cat(kind("matchall"), opts(attr(xtcpnl.TcaMatchallAct, fwGact(1, tcActOK))))}, 0xffff<<16 | 0x0300}},
		{"boundary: pref 0x10000 is invarg", []string{"filter", "add", "dev", "d0", "egress", "pref", "0x10000", "matchall"}, nil,
			"Error: argument \"0x10000\" is wrong: invalid priority value\n", 255, 0, nil},
		{"boundary: offset plus 70000 is 4464 in the u16 (W86)",
			with("pref", "1", "protocol", "ip", "u32", "match", "ip", "protocol", "6", "0xff", "offset", "plus", "70000"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, parent: tcHClsactIngress,
				attrs: cat(kind("u32"), opts(u32SelAttr(xtcpnl.TcU32Offset, xtcpnl.TcU32Sel{Off: 4464},
					xtcpnl.TcU32Key{Mask: 0x00ff0000, Val: 0x00060000, Off: 8})))}, 1<<16 | infoIPPref}},
		{"boundary: route order 200 is 72 in the handle (W98)",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "pref", "22", "protocol", "ip", "route", "to", "4", "order", "200"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 0xFFFF4804, parent: 0x10000,
				attrs: cat(kind("route"), opts(u32a(xtcpnl.TcaRoute4To, 4)))}, 22<<16 | infoIPPref}},
		{"corner: ht 1:2:3 with no filter handle is accepted (W91)",
			with("pref", "1", "protocol", "ip", "u32", "ht", "1:2:3", "classid", "1:1"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, parent: tcHClsactIngress,
				attrs: cat(kind("u32"), opts(u32a(xtcpnl.TcaU32Classid, 0x10001), u32a(xtcpnl.TcaU32Hash, 0x00102000)))}, 1<<16 | infoIPPref}},
		{"corner: ht 1:2:3 with a filter handle is refused (W91)",
			with("pref", "1", "protocol", "ip", "handle", "1:2:5", "u32", "ht", "1:2:3"), d0[:1], "\"ht\" must be a hash table.\n", 1, 1, nil},
		{"corner: u16 at offset 1 matches bytes 2-3 (W78)",
			with("pref", "1", "protocol", "ip", "u32", "match", "u16", "0x1234", "0xffff", "at", "1"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, parent: tcHClsactIngress,
				attrs: cat(kind("u32"), opts(u32SelAttr(0, xtcpnl.TcU32Sel{}, xtcpnl.TcU32Key{Mask: 0xffff, Val: 0x1234})))}, 1<<16 | infoIPPref}},
		{"corner: the cookie sticks to the next action (W112)", m("action", "drop", "cookie", "aabb", "action", "pass"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: tcHClsactEgress,
				attrs: cat(kind("matchall"), opts(attr(xtcpnl.TcaMatchallAct, cat(
					fwGact(1, tcActShot, attr(xtcpnl.TcaActCookie, []byte{0xaa, 0xbb})),
					fwGact(2, tcActOK, attr(xtcpnl.TcaActCookie, []byte{0xaa, 0xbb}))))))}, egressAll}},
		{"corner: skip_sw after an action is the action's flag (W102)", m("action", "drop", "skip_sw"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 1, parent: tcHClsactEgress,
				attrs: cat(kind("matchall"), opts(attr(xtcpnl.TcaMatchallAct,
					fwGact(1, tcActShot, attr(xtcpnl.TcaActFlags, xtcpnl.AppendNlaBitfield32(nil, 4, 4))))))}, egressAll}},
		{"corner: proto-src passes the addend test (W103)",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "handle", "5", "flow", "map", "key", "proto-src", "addend", "10.0.0.1"}, d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, handle: 5, parent: 0x10000,
				attrs: cat(kind("flow"), opts(u32a(xtcpnl.TcaFlowKeys, 1<<3), u32a(xtcpnl.TcaFlowAddend, 0x0a000001), u32a(xtcpnl.TcaFlowMode, xtcpnl.FlowModeMap)))},
				0x0300}},
		{"corner: nfct-src fails it (W103)",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "handle", "5", "flow", "map", "key", "nfct-src", "addend", "10.0.0.1"},
			d0[:1], "Illegal \"addend\"\n", 1, 1, nil},
		{"corner: a gact probability get_u16 refuses is refused (W110)", m("action", "drop", "random", "determ", "pass", "abc"), d0[:1],
			notImpl + "gact random probability \"abc\" prints an uninitialised tc_gact_p (W110)\n", 255, 1, nil},
		{"corner: mark's success is sent as zero (W81)",
			with("pref", "1", "protocol", "ip", "u32", "match", "mark", "1", "0xff", "classid", "1:1"), d0, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: 2, parent: tcHClsactIngress,
				attrs: cat(kind("u32"), opts(attr(xtcpnl.TcaU32Mark, xtcpnl.TcU32Mark{Val: 1, Mask: 0xff}.Append(nil)),
					u32a(xtcpnl.TcaU32Classid, 0x10001), u32SelAttr(xtcpnl.TcU32Terminal, xtcpnl.TcU32Sel{})))},
				1<<16 | infoIPPref}},
		{"corner: mark as the last words is NEXT_ARG's exit (W82)",
			with("pref", "1", "protocol", "ip", "u32", "match", "mark", "1", "0xff"), d0[:1],
			"Command line is not complete. Try option \"help\"\n", 255, 1, nil},
		{"negative: fw's trailing police is NEXT_ARG's exit, before parse_police",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "handle", "5", "fw", "police"}, d0[:1], "Command line is not complete. Try option \"help\"\n", 255, 1, nil},
		{"negative: route's trailing police is NEXT_ARG's exit",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "pref", "22", "protocol", "ip", "route", "police"}, d0[:1], "Command line is not complete. Try option \"help\"\n", 255, 1, nil},
		{"negative: u32's trailing police is NEXT_ARG's exit",
			with("pref", "1", "protocol", "ip", "u32", "police"), d0[:1], "Command line is not complete. Try option \"help\"\n", 255, 1, nil},
		{"negative: flow's trailing police is NEXT_ARG's exit",
			[]string{"filter", "add", "dev", "d0", "parent", "1:", "handle", "5", "flow", "police"}, d0[:1], "Command line is not complete. Try option \"help\"\n", 255, 1, nil},
		{"boundary: fw past its 4096 bound: tc's error per classid that does not fit, and the 506 that do are sent (W97)", func() []string {
			a := make([]string, 0, 9+2*520)
			a = append(a, "filter", "add", "dev", "d0", "parent", "1:", "handle", "5", "fw")
			for range 520 {
				a = append(a, "classid", "1:1")
			}
			return a
		}(), d0, strings.Repeat("addattr_l ERROR: message exceeded bound of 4096\n", 520-506), 0, 2, nil},
		{"corner: block 5 overwrites parent 1: (W67)",
			[]string{"filter", "add", "block", "5", "parent", "1:", "pref", "2", "handle", "2", "matchall", "action", "pass"},
			[]Reply{rep(done()), rep(ack())}, "", 0, 2,
			&sentFilter{sentWrite{typ: unix.RTM_NEWTFILTER, flags: fAdd, ifindex: tcmBlock, handle: 2, parent: 5,
				attrs: cat(kind("matchall"), opts(attr(xtcpnl.TcaMatchallAct, fwGact(1, tcActOK))))}, 2<<16 | 0x0300}},
		{"corner: action d is delete, not drop (W116)", m("action", "d"), d0[:1],
			"What is \"d\"?\n" + matchallExplainText, 1, 1, nil},
		{"corner: action action is bad action empty and (null) (W111)", m("action", "drop", "action"), d0[:1],
			"bad action empty 1\nparse_action: bad value (0:(null))!\nIllegal \"action\"\n", 1, 1, nil},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			src := &fakeSource{replies: tc.replies}
			var out, errb bytes.Buffer
			rc := run(config{src: src, stdin: strings.NewReader(""), sys: emptySys(t)}, tc.args, &out, &errb)
			if rc != tc.rc || errb.String() != tc.stderr || len(src.reqs) != tc.reqs || out.String() != "" {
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

const matchallExplainText = "Usage: ... matchall [skip_sw | skip_hw]\n" +
	"                 [ action ACTION_SPEC ] [ classid CLASSID ]\n" +
	"\n" +
	"Where: SELECTOR := SAMPLE SAMPLE ...\n" +
	"       FILTERID := X:Y:Z\n" +
	"       ACTION_SPEC := ... look at individual actions\n" +
	"\n" +
	"NOTE: CLASSID is parsed as hexadecimal input.\n"

const gactExplainText = "Usage: ... gact <ACTION> [RAND] [INDEX]\n" +
	"Where: \tACTION := reclassify | drop | continue | pass | pipe |\n" +
	"       \t          goto chain <CHAIN_INDEX> | jump <JUMP_COUNT>\n" +
	"\tRAND := random <RANDTYPE> <ACTION> <VAL>\n" +
	"\tRANDTYPE := netrand | determ\n" +
	"\tVAL : = value not exceeding 10000\n" +
	"\tJUMP_COUNT := Absolute jump from start of action list\n" +
	"\tINDEX := index value used\n" +
	"\n"
