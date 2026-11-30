//go:build gotc_write

package xtcpnl

import (
	"bytes"
	"encoding/hex"
	"testing"

	"golang.org/x/sys/unix"
)

const tdTcematch = "testdata/7_3_1/ws/tcematch/"

// emMatch is one match of a tree as m_ematch.c's parse_tree lays it out:
// the index nest, then the header and payload through addraw_l.
type emMatch struct {
	hdr     TcfEmatchHdr
	payload []byte                   // addraw_l'd after the header
	attrs   func(*AttrBuilder) error // meta's attributes after the header
}

// emTree is an ematch tree nest: TCA_EMATCH_TREE_HDR, then the list nest
// of matches 1..n.
func emTree(atype uint16, ms ...emMatch) func(*AttrBuilder) error {
	return tcNest(atype, func(ab *AttrBuilder) error {
		hdr := TcfEmatchTreeHdr{NMatches: uint16(len(ms))}
		if err := ab.PutBytes(TcaEmatchTreeHdr, hdr.Append(nil)); err != nil {
			return err
		}
		return tcNest(TcaEmatchTreeList, func(ab *AttrBuilder) error {
			for i, m := range ms {
				if err := tcNest(uint16(i+1), func(ab *AttrBuilder) error {
					if err := ab.PutRaw(m.hdr.Append(nil)); err != nil {
						return err
					}
					if m.payload != nil {
						if err := ab.PutRaw(m.payload); err != nil {
							return err
						}
					}
					if m.attrs != nil {
						return m.attrs(ab)
					}
					return nil
				})(ab); err != nil {
					return err
				}
			}
			return nil
		})(ab)
	})
}

// emCmp is a cmp match of a byte at off equal to val, tc's defaults
// otherwise (layer network, no mask).
func emCmp(flags uint16, off uint16, val uint32) emMatch {
	return emMatch{hdr: TcfEmatchHdr{Kind: TcfEmKindCmp, Flags: flags},
		payload: TcfEmCmp{Val: val, Off: off, Align: TcfEmAlignU8, Layer: 1}.Append(nil)}
}

// emContainer is a container match pointing at the match of index ref.
func emContainer(flags uint16, ref uint32) emMatch {
	return emMatch{hdr: TcfEmatchHdr{Kind: TcfEmKindContainer, Flags: flags}, payload: appendU32(nil, ref)}
}

// emCanid is a canid match of rules.
func emCanid(rules []CanFilter) emMatch {
	var p []byte
	for _, r := range rules {
		p = r.Append(p)
	}
	return emMatch{hdr: TcfEmatchHdr{Kind: TcfEmKindCanid}, payload: p}
}

// emMeta is a meta match: META_HDR, then each value tc's dump_value sends.
func emMeta(left, right TcfMetaVal, lv, rv []byte) emMatch {
	return emMatch{hdr: TcfEmatchHdr{Kind: TcfEmKindMeta}, attrs: func(ab *AttrBuilder) error {
		if err := ab.PutBytes(TcaEmMetaHdr, right.Append(left.Append(nil))); err != nil {
			return err
		}
		if lv != nil {
			if err := ab.PutBytes(TcaEmMetaLvalue, lv); err != nil {
				return err
			}
		}
		if rv != nil {
			return ab.PutBytes(TcaEmMetaRvalue, rv)
		}
		return nil
	}}
}

// TestBuildTcEmatchWrite is the ematch tree (gotc 21P): each module's
// payload, the flatten order and container refs, and basic, cgroup and
// flow's options, through BuildTcWriteRequest, against the requests tc
// sent for tcematch rows: tc/m_ematch.c, em_{cmp,nbyte,u32,meta,canid}.c
// and f_{basic,cgroup,flow}.c at v7.2.0.
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run TestBuildTcEmatchWrite
func TestBuildTcEmatchWrite(t *testing.T) {
	basic := func(opts func(*AttrBuilder) error) TcWrite {
		return TcWrite{MsgType: unix.RTM_NEWTFILTER, Flags: tcAdd, Parent: tcIngress, Info: 1<<16 | tcInfoAll, Handle: 1,
			Kind: "basic", Opts: opts}
	}
	// basicCls is basic's options: the tree, then CLASSID 1:1.
	basicCls := func(ms ...emMatch) TcWrite {
		return basic(tcNest(TcaOptions, func(ab *AttrBuilder) error {
			if err := emTree(TcaBasicEmatches, ms...)(ab); err != nil {
				return err
			}
			return ab.PutU32(TcaBasicClassid, 0x10001)
		}))
	}
	rules := func(n int, r CanFilter) []CanFilter {
		out := make([]CanFilter, n)
		for i := range out {
			out[i] = r
		}
		return out
	}
	tests := []struct {
		description string
		id          string
		w           TcWrite
		expected    string // "match" or "differ"
	}{
		{"positive: cmp with every keyword: u16, layer, mask, trans, gt", "ec-024", basicCls(emMatch{
			hdr: TcfEmatchHdr{Kind: TcfEmKindCmp},
			payload: TcfEmCmp{Val: 20, Mask: 0xff00, Off: 2, Align: TcfEmAlignU16, Flags: TcfEmCmpTrans, Layer: 1,
				Opnd: TcfEmOpndGt}.Append(nil)}), "match"},
		{"positive: nbyte's escapes, the needle padded by addraw_l", "ec-035", basicCls(emMatch{
			hdr:     TcfEmatchHdr{Kind: TcfEmKindNbyte},
			payload: TcfEmNbyte{Len: 14, Layer: 2, Needle: []byte("AA\n\r\t\v\b\f\a\\\"z\x04\x07")}.Append(nil)}), "match"},
		{"positive: u32's u16 at 2: no shift, offset 0", "ec-042", basicCls(emMatch{
			hdr: TcfEmatchHdr{Kind: TcfEmKindU32}, payload: TcU32Key{Mask: 0xffff, Val: 0x1122}.Append(nil)}), "match"},
		{"positive: u32's nexthdr+4: offmask -1, shifted at an aligned offset", "ec-046", basicCls(emMatch{
			hdr:     TcfEmatchHdr{Kind: TcfEmKindU32},
			payload: TcU32Key{Mask: 0xffff0000, Val: 0x11220000, Off: 4, Offmask: -1}.Append(nil)}), "match"},
		{"positive: meta INT id with shift and mask, INT value", "ec-053", basicCls(emMeta(
			TcfMetaVal{Kind: TcfMetaTypeInt<<12 | 6, Shift: 1}, TcfMetaVal{Kind: TcfMetaTypeInt << 12},
			appendU32(nil, 0xf0), appendU32(nil, 3))), "match"},
		{"positive: meta VAR value on the left adopts dev as VAR", "ec-054", basicCls(emMeta(
			TcfMetaVal{Kind: TcfMetaTypeVar << 12}, TcfMetaVal{Kind: TcfMetaTypeVar<<12 | 5},
			[]byte("d0"), nil)), "match"},
		{"positive: canid's sff rules, default and given masks with EFF_FLAG", "ec-062", basicCls(emCanid([]CanFilter{
			{ID: 0x123, Mask: CanSffMask | CanEffFlag}, {ID: 0x124, Mask: CanSffMask | CanEffFlag},
			{ID: 0x125, Mask: 0xf | CanEffFlag}})), "match"},
		{"positive: nesting flattened pre-order, children at the tail, refs to them", "ec-006", basicCls(
			emCmp(TcfEmRelAnd, 0, 1), emContainer(TcfEmRelAnd, 3), emContainer(0, 6), emCmp(TcfEmRelOr, 1, 2),
			emContainer(TcfEmInvert, 5), emCmp(0, 2, 3), emCmp(0, 3, 4)), "match"},
		{"positive: cgroup's tree, then its action", "ec-080", TcWrite{MsgType: unix.RTM_NEWTFILTER, Flags: tcAdd,
			Parent: tcEgress, Info: 1<<16 | tcInfoAll, Handle: 1, Kind: "cgroup",
			Opts: tcNest(TcaOptions, func(ab *AttrBuilder) error {
				if err := emTree(TcaCgroupEmatches, emCmp(0, 0, 1))(ab); err != nil {
					return err
				}
				return tcNest(TcaCgroupAct, func(ab *AttrBuilder) error { return tcGactOne(ab, 1, 2, nil) })(ab)
			})}, "match"},
		{"positive: flow's EMATCHES in argv order, MODE last", "ec-092", TcWrite{MsgType: unix.RTM_NEWTFILTER, Flags: tcAdd,
			Parent: 0x10000, Info: 30<<16 | tcInfoIP, Handle: 1, Kind: "flow",
			Opts: tcNest(TcaOptions, func(ab *AttrBuilder) error {
				if err := tcU32s(ab, tcKV{TcaFlowKeys, 2}, tcKV{TcaFlowDivisor, 8}); err != nil {
					return err
				}
				if err := emTree(TcaFlowEmatches, emCmp(0, 0, 8))(ab); err != nil {
					return err
				}
				if err := tcNest(TcaFlowAct, func(ab *AttrBuilder) error { return tcGactOne(ab, 1, 2, nil) })(ab); err != nil {
					return err
				}
				return ab.PutU32(TcaFlowMode, FlowModeHash)
			})}, "match"},
		{"boundary: a 4096-byte needle sends len 0 and the whole needle (W136)", "ec-122", basicCls(emMatch{
			hdr:     TcfEmatchHdr{Kind: TcfEmKindNbyte},
			payload: TcfEmNbyte{Len: 4096, Layer: 1, Needle: bytes.Repeat([]byte("x"), 4096)}.Append(nil)}), "match"},
		{"boundary: canid's 400 rules, tc's cap", "ec-130",
			basicCls(emCanid(rules(400, CanFilter{ID: 0x123, Mask: CanSffMask | CanEffFlag}))), "match"},
		{"corner: cgroup with no words sends an empty TCA_OPTIONS", "ec-086", TcWrite{MsgType: unix.RTM_NEWTFILTER,
			Flags: tcAdd, Parent: tcEgress, Info: 1<<16 | tcInfoAll, Handle: 1, Kind: "cgroup",
			Opts: tcNest(TcaOptions, func(*AttrBuilder) error { return nil })}, "match"},
		{"corner: basic with no words sends no TCA_OPTIONS (W148)", "ng-085", basic(nil), "match"},
		{"corner: the shared strbuf: the first needle is xyc (W124)", "ec-105", basicCls(
			emMatch{hdr: TcfEmatchHdr{Kind: TcfEmKindNbyte, Flags: TcfEmRelOr},
				payload: TcfEmNbyte{Len: 3, Layer: 1, Needle: []byte("xyc")}.Append(nil)},
			emMatch{hdr: TcfEmatchHdr{Kind: TcfEmKindNbyte},
				payload: TcfEmNbyte{Len: 2, Layer: 1, Needle: []byte("xy")}.Append(nil)}), "match"},
		{"negative: the first needle as typed (abc) is not what tc sent", "ec-105", basicCls(
			emMatch{hdr: TcfEmatchHdr{Kind: TcfEmKindNbyte, Flags: TcfEmRelOr},
				payload: TcfEmNbyte{Len: 3, Layer: 1, Needle: []byte("abc")}.Append(nil)},
			emMatch{hdr: TcfEmatchHdr{Kind: TcfEmKindNbyte},
				payload: TcfEmNbyte{Len: 2, Layer: 1, Needle: []byte("xy")}.Append(nil)}), "differ"},
		{"negative: a breadth-first flatten differs", "ec-006", basicCls(
			emCmp(TcfEmRelAnd, 0, 1), emContainer(TcfEmRelAnd, 3), emContainer(0, 5), emCmp(TcfEmRelOr, 1, 2),
			emContainer(TcfEmInvert, 6), emCmp(0, 3, 4), emCmp(0, 2, 3)), "differ"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			want := tcWriteCapturedIn(t, tdTcematch, tc.id)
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
