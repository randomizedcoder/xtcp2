//go:build gotc_write

package xtcpnl

import (
	"encoding/hex"
	"errors"
	"testing"

	"golang.org/x/sys/unix"
)

const tdTcfwrite = "testdata/7_3_1/ws/tcfwrite/"

// The tcm_info of a filter: prio in the high half, the htons'd protocol in
// the low.
const (
	tcInfoIP  = 0x0008 // htons(ETH_P_IP)
	tcInfoAll = 0x0300 // htons(ETH_P_ALL)
	tcBlock   = 0xFFFFFFFF
	tcIngress = 0xFFFFFFF2
	tcEgress  = 0xFFFFFFF3
)

// tcGactOne is one action of a filter's table as m_action.c parse_action
// lays it out: the prio nest, KIND "gact", OPTIONS|NLA_F_NESTED with
// PARMS, then extra attributes (cookie, hw_stats, flags).
func tcGactOne(ab *AttrBuilder, prio uint16, action int32, extra func(*AttrBuilder) error) error {
	return tcNest(prio, func(ab *AttrBuilder) error {
		if err := ab.PutString(TcaActKind, TcActKindGact); err != nil {
			return err
		}
		if err := tcNest(TcaActOptions|unix.NLA_F_NESTED, func(ab *AttrBuilder) error {
			return ab.PutBytes(TcaGactParms, TcGact{Action: action}.Append(nil))
		})(ab); err != nil {
			return err
		}
		if extra != nil {
			return extra(ab)
		}
		return nil
	})(ab)
}

// tcMatchallAct is a matchall's TCA_OPTIONS holding one gact action.
func tcMatchallAct(action int32, extra func(*AttrBuilder) error) func(*AttrBuilder) error {
	return tcNest(TcaOptions, func(ab *AttrBuilder) error {
		return tcNest(TcaMatchallAct, func(ab *AttrBuilder) error { return tcGactOne(ab, 1, action, extra) })(ab)
	})
}

// TestBuildTcFilterWrite is the filter frame (TCA_CHAIN, TCA_KIND, the
// kind's attributes, TCA_RATE), the tcmsg of a device, block and chain
// write, and the u32, fw, route, flow, matchall and gact layouts, through
// BuildTcWriteRequest, against the requests tc sent for tcfwrite rows
// (gotc 20P): tc/tc_filter.c, f_{u32,fw,route,flow,matchall}.c, m_action.c
// and m_gact.c at v7.2.0.
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run TestBuildTcFilterWrite
func TestBuildTcFilterWrite(t *testing.T) {
	f := func(parent, info, handle uint32, kind string, opts func(*AttrBuilder) error) TcWrite {
		return TcWrite{MsgType: unix.RTM_NEWTFILTER, Flags: tcAdd, Parent: parent, Info: info, Handle: handle,
			Kind: kind, Opts: opts}
	}
	u32Keys := []TcU32Key{
		{Mask: 0xffffffff, Val: 0xc0a80101, Off: 16},
		{Mask: 0x00ff0000, Val: 0x00100000, Off: 0},
		{Mask: 0x00ff0000, Val: 0x00060000, Off: 8},
		{Mask: 0xffffffff, Val: 0x005001bb, Off: 20},
	}
	tests := []struct {
		description string
		id          string
		w           TcWrite
		expected    string // "match" or "differ"
	}{
		{"positive: u32 CLASSID, then SEL with merged keys and TERMINAL", "ec-002",
			f(tcIngress, 2<<16|tcInfoIP, 0x80000005, "u32", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				if err := ab.PutU32(TcaU32Classid, 0x10001); err != nil {
					return err
				}
				return ab.PutBytes(TcaU32Sel, TcU32Sel{Flags: TcU32Terminal, NKeys: 4, Keys: u32Keys}.Append(nil))
			})), "match"},
		{"positive: u32 hash table DIVISOR", "ec-013",
			f(tcIngress, 9<<16|tcInfoIP, 0x00200000, "u32", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return ab.PutU32(TcaU32Divisor, 16)
			})), "match"},
		{"positive: fw MASK first, then the action", "ec-024",
			f(0x10000, 11<<16|tcInfoIP, 6, "fw", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				if err := ab.PutU32(TcaFwMask, 0xff); err != nil {
					return err
				}
				return tcNest(TcaFwAct, func(ab *AttrBuilder) error { return tcGactOne(ab, 1, 0, nil) })(ab)
			})), "match"},
		{"positive: fw with an estimator: RATE after the options", "ec-027", func() TcWrite {
			w := f(0x10000, 14<<16|tcInfoIP, 9, "fw", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return ab.PutU32(TcaFwClassid, 0x10001)
			}))
			w.Est = TcEstimator{Interval: 0, EwmaLog: 3}
			return w
		}(), "match"},
		{"positive: route FROM, TO, CLASSID in argv order and tc's handle", "ec-031",
			f(0x10000, 20<<16|tcInfoIP, 0x00010002, "route", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaRoute4From, 1}, tcKV{TcaRoute4To, 2}, tcKV{TcaRoute4Classid, 0x10001})
			})), "match"},
		{"positive: flow KEYS, DIVISOR, PERTURB, BASECLASS, then MODE", "ec-039",
			f(0x10000, 30<<16|tcInfoIP, 1, "flow", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaFlowKeys, 0x1f}, tcKV{TcaFlowDivisor, 1024}, tcKV{TcaFlowPerturb, 10},
					tcKV{TcaFlowBaseclass, 0x10001}, tcKV{TcaFlowMode, FlowModeHash})
			})), "match"},
		{"positive: matchall CLASSID, the action, then FLAGS", "ec-049",
			f(tcEgress, 2<<16|tcInfoAll, 2, "matchall", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				if err := ab.PutU32(TcaMatchallClassid, 0x10001); err != nil {
					return err
				}
				if err := tcNest(TcaMatchallAct, func(ab *AttrBuilder) error { return tcGactOne(ab, 1, 0, nil) })(ab); err != nil {
					return err
				}
				return ab.PutU32(TcaMatchallFlags, TcaClsFlagsSkipHw)
			})), "match"},
		{"positive: gact COOKIE after the options", "ec-067",
			f(tcEgress, 1<<16|tcInfoAll, 1, "matchall", tcMatchallAct(0, func(ab *AttrBuilder) error {
				return ab.PutBytes(TcaActCookie, []byte{0xaa, 0xbb, 0xcc, 0xdd})
			})), "match"},
		{"positive: gact HW_STATS delayed as a bitfield32", "ec-069",
			f(tcEgress, 1<<16|tcInfoAll, 1, "matchall", tcMatchallAct(0, func(ab *AttrBuilder) error {
				return ab.PutBytes(TcaActHwStats, AppendNlaBitfield32(nil, TcaActHwStatsDelayed, TcaActHwStatsDelayed))
			})), "match"},
		{"positive: chain add: NEWCHAIN, TCA_CHAIN only", "ec-073",
			TcWrite{MsgType: unix.RTM_NEWCHAIN, Flags: tcAdd, Parent: tcIngress, Chain: 5, ChainSet: true}, "match"},
		{"boundary: a block filter: ifindex TCM_IFINDEX_MAGIC_BLOCK, the block in tcm_parent", "ec-075", func() TcWrite {
			w := f(10, 1<<16|tcInfoAll, 1, "matchall", tcMatchallAct(0, nil))
			w.Ifindex = int32(-1)
			return w
		}(), "match"},
		{"corner: TCA_CHAIN comes before TCA_KIND", "ec-076", func() TcWrite {
			w := f(tcIngress, 1<<16|tcInfoAll, 1, "matchall", tcMatchallAct(0, nil))
			w.Chain, w.ChainSet = 7, true
			return w
		}(), "match"},
		{"corner: a delete with no kind and no options", "ec-052",
			TcWrite{MsgType: unix.RTM_DELTFILTER, Flags: tcChange, Parent: tcEgress}, "match"},
		{"negative: route's attributes in another order differ", "ec-031",
			f(0x10000, 20<<16|tcInfoIP, 0x00010002, "route", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaRoute4To, 2}, tcKV{TcaRoute4From, 1}, tcKV{TcaRoute4Classid, 0x10001})
			})), "differ"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			want := tcWriteCapturedIn(t, tdTcfwrite, tc.id)
			w := tc.w
			if w.Ifindex == 0 {
				w.Ifindex = tcCapturedIfindex(want)
			}
			got, err := BuildTcWriteRequest(&w, 0)
			if err != nil {
				t.Fatal(err)
			}
			if same := tcSameRequest(got, want); same != (tc.expected == "match") {
				t.Errorf("expected %s\n got %s\nwant %s", tc.expected, hex.EncodeToString(got), hex.EncodeToString(want))
			}
		})
	}
}

// TestBuildTcFilterWriteRefusals is the filter path's own refusals and
// room: a GET is not a write, and the attributes have MAX_MSG less the
// headers.
func TestBuildTcFilterWriteRefusals(t *testing.T) {
	room := TcFilterWriteBufCst - NlMsgHdrSizeCst - TcMsgSizeCst
	fill := func(n int) func(*AttrBuilder) error {
		return func(ab *AttrBuilder) error { return ab.PutBytes(TcaOptions, make([]byte, n)) }
	}
	tests := []struct {
		description string
		w           TcWrite
		expected    error
	}{
		{"negative: RTM_GETTFILTER is not a write", TcWrite{MsgType: unix.RTM_GETTFILTER}, ErrTcWriteType},
		{"negative: RTM_GETCHAIN is not a write", TcWrite{MsgType: unix.RTM_GETCHAIN}, ErrTcWriteType},
		{"boundary: options filling MAX_MSG less the headers fit", TcWrite{MsgType: unix.RTM_NEWTFILTER,
			Opts: fill(room - RTAttrSizeCst)}, nil},
		{"boundary: four bytes more do not (W97's rule: refused, not truncated)", TcWrite{MsgType: unix.RTM_NEWTFILTER,
			Opts: fill(room - RTAttrSizeCst + 4)}, ErrAttrNoSpace},
		{"corner: an empty kind sends no TCA_KIND (W64)", TcWrite{MsgType: unix.RTM_NEWTFILTER}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, err := BuildTcWriteRequest(&tc.w, 0)
			if !errors.Is(err, tc.expected) {
				t.Fatalf("err %v, want %v", err, tc.expected)
			}
			if err == nil && tc.w.Kind == "" && tc.w.Opts == nil && len(got) != NlMsgHdrSizeCst+TcMsgSizeCst {
				t.Errorf("request of %d bytes, want the bare headers", len(got))
			}
		})
	}
}

// tcMatchallActBytes is the payload of tcMatchallAct(action, nil)'s
// TCA_OPTIONS, laid out once, so the allocation test measures the builder,
// not the test's closures.
func tcMatchallActBytes(t testing.TB, action int32) []byte {
	t.Helper()
	ab := NewAttrBuilder(make([]byte, 256))
	if err := tcMatchallAct(action, nil)(&ab); err != nil {
		t.Fatal(err)
	}
	return ab.Bytes()[RTAttrSizeCst:]
}

// TestBuildTcFilterWriteAllocs pins a matchall-with-gact request's
// allocations: the attribute buffer and the laid-out message.
func TestBuildTcFilterWriteAllocs(t *testing.T) {
	opts := tcMatchallActBytes(t, 2)
	w := TcWrite{MsgType: unix.RTM_NEWTFILTER, Flags: tcAdd, Ifindex: 2, Parent: tcEgress, Info: 1<<16 | tcInfoAll,
		Handle: 1, Kind: "matchall", Opts: func(ab *AttrBuilder) error { return ab.PutBytes(TcaOptions, opts) }}
	n := testing.AllocsPerRun(100, func() {
		if _, err := BuildTcWriteRequest(&w, 1); err != nil {
			t.Fatal(err)
		}
	})
	if n > 2 {
		t.Errorf("%v allocations per request, want at most 2", n)
	}
}

// BenchmarkBuildTcFilterWrite is a matchall with one gact action.
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run '^$' -bench BuildTcFilterWrite -benchmem
func BenchmarkBuildTcFilterWrite(b *testing.B) {
	opts := tcMatchallActBytes(b, 2)
	w := TcWrite{MsgType: unix.RTM_NEWTFILTER, Flags: tcAdd, Ifindex: 2, Parent: tcEgress, Info: 1<<16 | tcInfoAll,
		Handle: 1, Kind: "matchall", Opts: func(ab *AttrBuilder) error { return ab.PutBytes(TcaOptions, opts) }}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildTcWriteRequest(&w, 1); err != nil {
			b.Fatal(err)
		}
	}
}
