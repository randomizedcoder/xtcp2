//go:build gobridge_write

package xtcpnl

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

const tdBrVlanWrite = "testdata/7_3_1/ws/brvlanwrite/"

// brVlanWrites are the RTM_SETLINK, RTM_DELLINK and RTM_NEWVLAN requests in
// a capture, each a whole message, in order.
func brVlanWrites(t testing.TB, path string) [][]byte {
	t.Helper()
	var out [][]byte
	for _, m := range pcapNlMsgs(t, path) {
		switch m.h.Type {
		case unix.RTM_SETLINK, unix.RTM_DELLINK, unix.RTM_NEWVLAN:
		default:
			continue
		}
		if m.h.Flags&unix.NLM_F_REQUEST == 0 {
			continue
		}
		b := make([]byte, NlMsgHdrSizeCst, NlMsgHdrSizeCst+len(m.body))
		binary.LittleEndian.PutUint32(b[0:], uint32(NlMsgHdrSizeCst+len(m.body)))
		binary.LittleEndian.PutUint16(b[4:], m.h.Type)
		binary.LittleEndian.PutUint16(b[6:], m.h.Flags)
		out = append(out, append(b, m.body...))
	}
	return out
}

// brVlanModifyFromRequest decodes a vlan add or del with ParseBridgeLink.
func brVlanModifyFromRequest(t testing.TB, req []byte) BrVlanModify {
	t.Helper()
	l, err := ParseBridgeLink(req[NlMsgHdrSizeCst:])
	if err != nil {
		t.Fatalf("ParseBridgeLink: %v", err)
	}
	m := BrVlanModify{Ifindex: l.Index}
	m.Flags, _ = l.AFSpec.U16(IflaBridgeFlags)
	for _, v := range l.Vlans {
		m.Vlans = append(m.Vlans, BrVlanVinfo{Flags: v.Flags, Vid: v.Vid})
	}
	for _, tu := range l.Tunnels {
		var x BrVlanTunnel
		x.ID, _ = tu.Attrs.U32(IflaBridgeVlanTunnelID)
		x.Vid, _ = tu.Attrs.U16(IflaBridgeVlanTunnelVid)
		x.Flags, _ = tu.Attrs.U16(IflaBridgeVlanTunnelFlags)
		m.Tunnels = append(m.Tunnels, x)
	}
	return m
}

// brVlanOptsFromRequest decodes a vlan set or global set: the br_vlan_msg,
// its one nest, and the nest's attributes in wire order.
func brVlanOptsFromRequest(t testing.TB, req []byte) BrVlanOpts {
	t.Helper()
	body := req[NlMsgHdrSizeCst:]
	if len(body) < BrVlanMsgSizeCst || body[0] != unix.AF_BRIDGE {
		t.Fatalf("not a PF_BRIDGE br_vlan_msg: %x", body)
	}
	o := BrVlanOpts{Ifindex: binary.LittleEndian.Uint32(body[4:8])}
	nests := 0
	err := WalkRTAttrs(body[BrVlanMsgSizeCst:], func(atype uint16, val []byte) {
		nests++
		o.Global = atype == BridgeVlandbGlobalOptions
		if werr := WalkRTAttrs(val, func(typ uint16, v []byte) {
			o.Opts = append(o.Opts, BrVlanOpt{Type: typ, Val: append([]byte(nil), v...)})
		}); werr != nil {
			t.Fatalf("the nest: %v", werr)
		}
	})
	if err != nil || nests != 1 {
		t.Fatalf("%d nests (%v), want one", nests, err)
	}
	return o
}

// brVlanLast is the last value of each option type, as nla_parse keeps it.
func brVlanLast(opts []BrVlanOpt) map[uint16][]byte {
	last := map[uint16][]byte{}
	for _, o := range opts {
		last[o.Type] = o.Val
	}
	return last
}

// brLeUint reads a little-endian value of 1, 2, 4 or 8 bytes.
func brLeUint(b []byte) uint64 {
	var v uint64
	for i := len(b) - 1; i >= 0; i-- {
		v = v<<8 | uint64(b[i])
	}
	return v
}

// brVidSpan is the vids a request names: one, or a RANGE_BEGIN..RANGE_END
// pair.
func brVidSpan(first, last uint16) []uint16 {
	var out []uint16
	for v := uint32(first); v <= uint32(last); v++ {
		out = append(out, uint16(v))
	}
	return out
}

// brReadbackVlans is ifindex's vid flags in a `bridge vlan show` capture, a
// compressed range expanded.
func brReadbackVlans(t testing.TB, path string, ifindex int32) (map[uint16]uint16, bool) {
	t.Helper()
	l, ok := brReadbackPort(t, path, ifindex)
	if !ok {
		return nil, false
	}
	out := map[uint16]uint16{}
	var begin uint16
	for _, v := range l.Vlans {
		switch {
		case v.Flags&BridgeVlanInfoRangeBegin != 0:
			begin = v.Vid
		case v.Flags&BridgeVlanInfoRangeEnd != 0:
			for _, x := range brVidSpan(begin, v.Vid) {
				out[x] = v.Flags &^ BridgeVlanInfoRangeEnd
			}
		default:
			out[v.Vid] = v.Flags
		}
	}
	return out, true
}

// brReadbackTunnels is ifindex's vid-to-tunnel-id map in a `bridge vlan
// tunnelshow` capture.
func brReadbackTunnels(t testing.TB, path string, ifindex int32) map[uint16]uint32 {
	t.Helper()
	out := map[uint16]uint32{}
	l, ok := brReadbackPort(t, path, ifindex)
	if !ok {
		return out
	}
	var bVid uint16
	var bID uint32
	for _, tu := range l.Tunnels {
		id, _ := tu.Attrs.U32(IflaBridgeVlanTunnelID)
		vid, _ := tu.Attrs.U16(IflaBridgeVlanTunnelVid)
		fl, _ := tu.Attrs.U16(IflaBridgeVlanTunnelFlags)
		switch {
		case fl&BridgeVlanInfoRangeBegin != 0:
			bVid, bID = vid, id
		case fl&BridgeVlanInfoRangeEnd != 0:
			for _, x := range brVidSpan(bVid, vid) {
				out[x] = bID + uint32(x-bVid)
			}
		default:
			out[vid] = id
		}
	}
	return out
}

// brReadbackNests is every BRIDGE_VLANDB nest of kind for ifindex in an
// RTM_NEWVLAN dump capture.
func brReadbackNests(t testing.TB, path string, ifindex uint32, kind uint16) []AttrTable {
	t.Helper()
	var out []AttrTable
	for _, m := range pcapNlMsgs(t, path) {
		if m.h.Type != unix.RTM_NEWVLAN {
			continue
		}
		v, err := ParseBrVlanTables(m.body)
		if err != nil {
			t.Fatalf("readback: %v", err)
		}
		if v.Ifindex != ifindex {
			continue
		}
		for i, k := range v.Kinds {
			if k == kind {
				out = append(out, v.Tables[i])
			}
		}
	}
	return out
}

// brNestFor is the nest whose vid or range covers vid.
func brNestFor(nests []AttrTable, vid uint16, entry bool) (AttrTable, bool) {
	for _, n := range nests {
		var lo, hi uint16
		if entry {
			b := n.Bytes(BridgeVlandbEntryInfo)
			if len(b) < BridgeVlanInfoSizeCst {
				continue
			}
			lo = binary.LittleEndian.Uint16(b[2:4])
		} else {
			lo, _ = n.U16(BridgeVlandbGoptsID)
		}
		hi = lo
		rangeType := uint16(BridgeVlandbGoptsRange)
		if entry {
			rangeType = BridgeVlandbEntryRange
		}
		if r, ok := n.U16(rangeType); ok {
			hi = r
		}
		if vid >= lo && vid <= hi {
			return n, true
		}
	}
	return AttrTable{}, false
}

// brVlanReadbackWant are the accepted rows whose readback holds another
// value than the one sent, by option type, each for a reason the kernel
// gives (upstream/iproute2-bridge-write.md, increment 27).
var brVlanReadbackWant = map[string]map[uint16]uint64{
	"ec-107": {BridgeVlandbGoptsMcastQueryIntvl: 100},                // K43: clamped to 1 s
	"ec-108": {BridgeVlandbGoptsMcastQueryIntvl: 8640000},            // K43: clamped to 86400 s
	"ec-109": {BridgeVlandbGoptsMcastStartupQueryIntvl: 100},         // K43
	"ec-110": {BridgeVlandbGoptsMcastMembershipIntvl: 1844674407370}, // K44
	"ec-111": {BridgeVlandbGoptsMcastSnooping: 1},                    // a bool
}

// TestWsBrVlanWrite is the oracle for ws/brvlanwrite: every captured vlan
// write decodes, and BuildBrVlanModifyRequest or BuildBrVlanOptsRequest
// rebuilds it byte for byte; each accepted write's readback holds what it
// sent (the vid present or gone with its flags, the tunnel mapping, each
// per-vlan option, each global option), bar brVlanReadbackWant; a refusal
// by bridge sends no write, and one by the kernel exactly one.
func TestWsBrVlanWrite(t *testing.T) {
	ents, err := os.ReadDir(tdBrVlanWrite)
	if err != nil {
		t.Fatal(err)
	}
	var rebuilt, readback int
	for _, e := range ents {
		id := e.Name()
		dir := filepath.Join(tdBrVlanWrite, id)
		row := wsLoadRow(t, dir)
		reqs := brVlanWrites(t, filepath.Join(dir, "ip.pcap"))
		batch := row.Axes["batch"] != ""
		t.Run(id, func(t *testing.T) {
			switch {
			case row.Expect.RefusedBy == wsRefusedAckFail && !batch && len(reqs) != 0:
				t.Errorf("refused by bridge, yet %d writes sent", len(reqs))
			case row.Expect.RefusedBy == wsRefusedKernel && !batch && row.Expect.Errno != "ENODEV" && len(reqs) != 1:
				t.Errorf("refused by the kernel after %d writes, want 1", len(reqs))
			case row.Expect.RefusedBy == wsRefusedNone && len(reqs) != 1:
				t.Errorf("accepted with %d writes, want 1", len(reqs))
			}
			for _, req := range reqs {
				var got []byte
				var err error
				if typ := binary.LittleEndian.Uint16(req[4:6]); typ == unix.RTM_NEWVLAN {
					o := brVlanOptsFromRequest(t, req)
					got, err = BuildBrVlanOptsRequest(&o, 0)
				} else {
					m := brVlanModifyFromRequest(t, req)
					got, err = BuildBrVlanModifyRequest(&m, typ, 0)
				}
				if err != nil {
					t.Fatalf("rebuild: %v", err)
				}
				if !brSameRequest(got, req) {
					t.Errorf("rebuilt\n got  %x\n want %x", got, req)
				}
				rebuilt++
			}
			if row.Expect.RefusedBy != wsRefusedNone || len(reqs) != 1 {
				return
			}
			brCheckVlanReadback(t, dir, row, reqs[0], brVlanReadbackWant[id])
			readback++
		})
	}
	// 121 accepted, 46 kernel refusals with a write (the three ENODEV
	// lookups send none), the five partial -force batches' one each, and
	// the rc-234 batch's second line.
	if rebuilt != 173 || readback != 121 {
		t.Errorf("%d requests rebuilt, %d readbacks checked; want 173 and 121", rebuilt, readback)
	}
}

// brCheckVlanReadback checks one accepted write against its readback.
func brCheckVlanReadback(t *testing.T, dir string, row wsRow, req []byte, want map[uint16]uint64) {
	t.Helper()
	if len(row.Readback) != 1 {
		t.Fatalf("%d readbacks", len(row.Readback))
	}
	rb := row.Readback[0]
	path := filepath.Join(dir, "netlink_route_"+rb.Name+".pcap")
	typ := binary.LittleEndian.Uint16(req[4:6])
	switch rb.Name {
	case "vlan":
		m := brVlanModifyFromRequest(t, req)
		got, ok := brReadbackVlans(t, path, m.Ifindex)
		if !ok {
			t.Fatalf("no AF_BRIDGE dump entry for ifindex %d", m.Ifindex)
		}
		first, last := m.Vlans[0].Vid, m.Vlans[len(m.Vlans)-1].Vid
		flags := m.Vlans[0].Flags & (BridgeVlanInfoPvid | BridgeVlanInfoUntagged)
		for _, vid := range brVidSpan(first, last) {
			f, present := got[vid]
			switch {
			case typ == unix.RTM_DELLINK && present:
				t.Errorf("vid %d deleted, still in the readback", vid)
			case typ == unix.RTM_SETLINK && !present:
				t.Errorf("vid %d added, not in the readback", vid)
			case typ == unix.RTM_SETLINK && f&(BridgeVlanInfoPvid|BridgeVlanInfoUntagged) != flags:
				t.Errorf("vid %d: flags %#x, sent %#x", vid, f, flags)
			}
		}
	case "tunnel":
		m := brVlanModifyFromRequest(t, req)
		got := brReadbackTunnels(t, path, m.Ifindex)
		if len(m.Tunnels) == 0 { // a delete without tunnel_info: the vid and its mapping go
			for _, v := range m.Vlans {
				if id, ok := got[v.Vid]; ok {
					t.Errorf("vid %d deleted, still mapped to %d", v.Vid, id)
				}
			}
			return
		}
		t0, tn := m.Tunnels[0], m.Tunnels[len(m.Tunnels)-1]
		for _, vid := range brVidSpan(t0.Vid, tn.Vid) {
			id, ok := got[vid]
			switch {
			case typ == unix.RTM_DELLINK && ok:
				t.Errorf("vid %d unmapped, still mapped to %d", vid, id)
			case typ == unix.RTM_SETLINK && (!ok || id != t0.ID+uint32(vid-t0.Vid)):
				t.Errorf("vid %d: mapped to %d (present %t), sent %d", vid, id, ok, t0.ID+uint32(vid-t0.Vid))
			}
		}
	case "opts", "global":
		o := brVlanOptsFromRequest(t, req)
		last := brVlanLast(o.Opts)
		kind, idType, rangeType := uint16(BridgeVlandbEntry), uint16(BridgeVlandbEntryInfo), uint16(BridgeVlandbEntryRange)
		if o.Global {
			kind, idType, rangeType = BridgeVlandbGlobalOptions, BridgeVlandbGoptsID, BridgeVlandbGoptsRange
		}
		first := uint16(brLeUint(last[idType]))
		if !o.Global {
			first = binary.LittleEndian.Uint16(last[idType][2:4])
		}
		end := first
		if r, ok := last[rangeType]; ok {
			end = uint16(brLeUint(r))
		}
		nests := brReadbackNests(t, path, o.Ifindex, kind)
		for _, vid := range brVidSpan(first, end) {
			n, ok := brNestFor(nests, vid, !o.Global)
			if !ok {
				t.Fatalf("vid %d: not in the readback", vid)
			}
			for typ, val := range last {
				if typ == idType || typ == rangeType {
					continue
				}
				sent := brLeUint(val)
				if w, ok := want[typ]; ok {
					sent = w
				}
				b := n.Bytes(typ)
				if len(b) != len(val) || brLeUint(b) != sent {
					t.Errorf("vid %d option %d: readback %x, want %d", vid, typ, b, sent)
				}
			}
		}
	default:
		t.Fatalf("readback %q", rb.Name)
	}
}

// TestBrVlanWriteEncode pins the vlan write builders' layout.
func TestBrVlanWriteEncode(t *testing.T) {
	setlink := func(m BrVlanModify) ([]byte, error) { return BuildBrVlanModifyRequest(&m, unix.RTM_SETLINK, 1) }
	opts := func(o BrVlanOpts) ([]byte, error) { return BuildBrVlanOptsRequest(&o, 1) }
	attrs := func(req []byte, hdr int) []byte { return req[NlMsgHdrSizeCst+hdr:] }
	type want struct {
		err   error
		check func(t *testing.T, req []byte)
	}
	tests := []struct {
		description string
		build       func() ([]byte, error)
		expected    want
	}{
		{"positive: a vid with flags round-trips", func() ([]byte, error) {
			return setlink(BrVlanModify{Ifindex: 4, Vlans: []BrVlanVinfo{{BridgeVlanInfoPvid | BridgeVlanInfoUntagged, 10}}})
		}, want{nil, func(t *testing.T, req []byte) {
			m := brVlanModifyFromRequest(t, req)
			if m.Ifindex != 4 || len(m.Vlans) != 1 || m.Vlans[0] != (BrVlanVinfo{BridgeVlanInfoPvid | BridgeVlanInfoUntagged, 10}) {
				t.Errorf("decoded %+v", m)
			}
		}}},
		{"positive: a range is BEGIN then END", func() ([]byte, error) {
			return setlink(BrVlanModify{Ifindex: 4, Vlans: []BrVlanVinfo{{BridgeVlanInfoRangeBegin, 10}, {BridgeVlanInfoRangeEnd, 20}}})
		}, want{nil, func(t *testing.T, req []byte) {
			m := brVlanModifyFromRequest(t, req)
			if len(m.Vlans) != 2 || m.Vlans[0].Flags != BridgeVlanInfoRangeBegin || m.Vlans[1] != (BrVlanVinfo{BridgeVlanInfoRangeEnd, 20}) {
				t.Errorf("decoded %+v", m.Vlans)
			}
		}}},
		{"positive: a tunnel range is two nests, ID, VID, FLAGS", func() ([]byte, error) {
			return setlink(BrVlanModify{Ifindex: 5, Tunnels: []BrVlanTunnel{{1000, 10, BridgeVlanInfoRangeBegin}, {1010, 20, BridgeVlanInfoRangeEnd}}})
		}, want{nil, func(t *testing.T, req []byte) {
			a := attrs(req, IfInfomsgSizeCst)
			// AF_SPEC(4) TUNNEL_INFO(4) ID(8) VID(8) FLAGS(8), twice.
			if attrHdr(a[4:]) != IflaBridgeVlanTunnelInfo || attrHdr(a[8:]) != IflaBridgeVlanTunnelID ||
				attrHdr(a[16:]) != IflaBridgeVlanTunnelVid || attrHdr(a[24:]) != IflaBridgeVlanTunnelFlags || len(a) != 4+2*28 {
				t.Errorf("layout %x", a)
			}
		}}},
		{"positive: a delete is RTM_DELLINK", func() ([]byte, error) {
			m := BrVlanModify{Ifindex: 4, Vlans: []BrVlanVinfo{{0, 10}}}
			return BuildBrVlanModifyRequest(&m, unix.RTM_DELLINK, 1)
		}, want{nil, func(t *testing.T, req []byte) {
			if binary.LittleEndian.Uint16(req[4:6]) != unix.RTM_DELLINK {
				t.Errorf("type %d", binary.LittleEndian.Uint16(req[4:6]))
			}
		}}},
		{"negative: RTM_NEWLINK is not a vlan add", func() ([]byte, error) {
			m := BrVlanModify{Ifindex: 4, Vlans: []BrVlanVinfo{{0, 10}}}
			return BuildBrVlanModifyRequest(&m, unix.RTM_NEWLINK, 1)
		}, want{ErrBrVlanModifyType, nil}},
		{"negative: VLAN_INFO and TUNNEL_INFO together", func() ([]byte, error) {
			return setlink(BrVlanModify{Ifindex: 4, Vlans: []BrVlanVinfo{{0, 10}}, Tunnels: []BrVlanTunnel{{1, 10, 0}}})
		}, want{ErrBrVlanModifyKind, nil}},
		{"negative: neither", func() ([]byte, error) { return setlink(BrVlanModify{Ifindex: 4}) }, want{ErrBrVlanModifyKind, nil}},
		{"boundary: an option-less set is the header and one nest (B101)", func() ([]byte, error) {
			return opts(BrVlanOpts{Ifindex: 4, Opts: []BrVlanOpt{BrVlanOptInfo(BrVlanVinfo{BridgeVlanInfoOnlyOpts, 10})}})
		}, want{nil, func(t *testing.T, req []byte) {
			if len(req) != NlMsgHdrSizeCst+BrVlanMsgSizeCst+4+8 {
				t.Errorf("%d bytes: %x", len(req), req)
			}
		}}},
		{"boundary: the widest values, little-endian", func() ([]byte, error) {
			return opts(BrVlanOpts{Ifindex: 3, Global: true, Opts: []BrVlanOpt{
				BrVlanOptU16(BridgeVlandbGoptsID, 0xffff),
				BrVlanOptU32(BridgeVlandbGoptsMcastLastMemberCnt, 0xffffffff),
				BrVlanOptU64(BridgeVlandbGoptsMcastMembershipIntvl, 1<<64-1),
			}})
		}, want{nil, func(t *testing.T, req []byte) {
			a := attrs(req, BrVlanMsgSizeCst)[4:]
			wantA := []byte{6, 0, 1, 0, 0xff, 0xff, 0, 0, 8, 0, 6, 0, 0xff, 0xff, 0xff, 0xff,
				12, 0, 10, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
			if !bytes.Equal(a, wantA) {
				t.Errorf("attrs %x, want %x", a, wantA)
			}
		}}},
		{"boundary: the header is br_vlan_msg, PF_BRIDGE and the ifindex", func() ([]byte, error) {
			return opts(BrVlanOpts{Ifindex: 0x01020304, Opts: []BrVlanOpt{BrVlanOptInfo(BrVlanVinfo{0, 1})}})
		}, want{nil, func(t *testing.T, req []byte) {
			if h := req[NlMsgHdrSizeCst : NlMsgHdrSizeCst+BrVlanMsgSizeCst]; !bytes.Equal(h, []byte{unix.AF_BRIDGE, 0, 0, 0, 4, 3, 2, 1}) {
				t.Errorf("header %x", h)
			}
		}}},
		{"corner: the NESTED flags: AF_SPEC and TUNNEL_INFO plain, ENTRY and GLOBAL_OPTIONS flagged", func() ([]byte, error) {
			return setlink(BrVlanModify{Ifindex: 5, Flags: 2, Tunnels: []BrVlanTunnel{{1000, 10, 0}}})
		}, want{nil, func(t *testing.T, req []byte) {
			a := attrs(req, IfInfomsgSizeCst)
			if attrHdr(a) != IflaAfSpecCst || attrHdr(a[4:]) != IflaBridgeFlags || attrHdr(a[12:]) != IflaBridgeVlanTunnelInfo {
				t.Errorf("modify %x", a)
			}
			for _, g := range []bool{false, true} {
				r, err := opts(BrVlanOpts{Ifindex: 3, Global: g})
				if err != nil {
					t.Fatal(err)
				}
				wantT := uint16(BridgeVlandbEntry)
				if g {
					wantT = BridgeVlandbGlobalOptions
				}
				if h := attrHdr(attrs(r, BrVlanMsgSizeCst)); h != wantT|unix.NLA_F_NESTED {
					t.Errorf("global %t: nest %#x", g, h)
				}
			}
		}}},
		{"corner: repeats keep their order (B97)", func() ([]byte, error) {
			return opts(BrVlanOpts{Ifindex: 3, Global: true, Opts: []BrVlanOpt{
				BrVlanOptU16(BridgeVlandbGoptsID, 5), BrVlanOptU16(BridgeVlandbGoptsRange, 10),
				BrVlanOptU16(BridgeVlandbGoptsID, 20), BrVlanOptU16(BridgeVlandbGoptsRange, 10),
			}})
		}, want{nil, func(t *testing.T, req []byte) {
			o := brVlanOptsFromRequest(t, req)
			var got []uint64
			for _, x := range o.Opts {
				got = append(got, uint64(x.Type)<<16|brLeUint(x.Val))
			}
			wantO := []uint64{1<<16 | 5, 2<<16 | 10, 1<<16 | 20, 2<<16 | 10}
			if len(got) != 4 || got[0] != wantO[0] || got[1] != wantO[1] || got[2] != wantO[2] || got[3] != wantO[3] {
				t.Errorf("order %x", got)
			}
		}}},
		{"corner: an option's RTAttrLen pads to four", func() ([]byte, error) { return nil, nil }, want{nil, func(t *testing.T, _ []byte) {
			if n := BrVlanOptU8(1, 1).RTAttrLen(); n != 8 {
				t.Errorf("u8 %d", n)
			}
			if n := BrVlanOptU64(1, 1).RTAttrLen(); n != 12 {
				t.Errorf("u64 %d", n)
			}
		}}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			req, err := tc.build()
			if !errors.Is(err, tc.expected.err) || (err == nil) != (tc.expected.err == nil) {
				t.Fatalf("err %v, want %v", err, tc.expected.err)
			}
			if err != nil {
				if req != nil {
					t.Errorf("a request beside the error: %x", req)
				}
				return
			}
			tc.expected.check(t, req)
		})
	}
}

// BenchmarkBuildBrVlanModifyRequest is a vlan add of a tunnel range.
func BenchmarkBuildBrVlanModifyRequest(b *testing.B) {
	m := BrVlanModify{Ifindex: 5, Tunnels: []BrVlanTunnel{{1000, 10, BridgeVlanInfoRangeBegin}, {1010, 20, BridgeVlanInfoRangeEnd}}}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildBrVlanModifyRequest(&m, unix.RTM_SETLINK, 1); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkBuildBrVlanOptsRequest is a global set of three options.
func BenchmarkBuildBrVlanOptsRequest(b *testing.B) {
	o := BrVlanOpts{Ifindex: 3, Global: true, Opts: []BrVlanOpt{
		BrVlanOptU16(BridgeVlandbGoptsID, 10), BrVlanOptU8(BridgeVlandbGoptsMcastSnooping, 1),
		BrVlanOptU64(BridgeVlandbGoptsMcastQueryIntvl, 12500),
	}}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildBrVlanOptsRequest(&o, 1); err != nil {
			b.Fatal(err)
		}
	}
}
