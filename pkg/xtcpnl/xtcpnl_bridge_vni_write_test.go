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

// TestBrVniWriteEncode pins BuildBrVniWriteRequest's layout (gobridge 28P):
// vni_modify's tunnel_msg and one ENTRY nest per item, decoded back with
// ParseTunnelMsg.
func TestBrVniWriteEncode(t *testing.T) {
	g4 := []byte{239, 1, 1, 1}
	g6 := []byte{0xff, 0x05, 15: 1}
	full := func(n int) []BrVniEntry {
		es := make([]BrVniEntry, n)
		for i := range es {
			es[i] = BrVniEntry{Start: uint32(100 + i)}
		}
		return es
	}
	type want struct {
		err     error
		length  int
		entries int
		// first is the first entry's children: type and value, in order.
		first []vniAttr
	}
	tests := []struct {
		description string
		m           BrVniModify
		msgType     uint16
		expected    want
	}{
		{"positive: one vni", BrVniModify{Ifindex: 7, Entries: []BrVniEntry{{Start: 10}}}, unix.RTM_NEWTUNNEL,
			want{length: 16 + 8 + 12, entries: 1, first: []vniAttr{{VxlanVnifilterEntryStart, le32(10)}}}},
		{"positive: a range with an IPv6 group, in C's order", BrVniModify{Ifindex: 7, Entries: []BrVniEntry{
			{Start: 10, End: 20, HasEnd: true, GroupType: VxlanVnifilterEntryGroup6, Group: g6, HasGroup: true}}},
			unix.RTM_DELTUNNEL, want{length: 16 + 8 + 4 + 8 + 8 + 20, entries: 1, first: []vniAttr{
				{VxlanVnifilterEntryStart, le32(10)}, {VxlanVnifilterEntryEnd, le32(20)}, {VxlanVnifilterEntryGroup6, g6}}}},
		{"positive: a list", BrVniModify{Entries: []BrVniEntry{{Start: 10}, {Start: 20, End: 22, HasEnd: true}, {Start: 30}}},
			unix.RTM_NEWTUNNEL, want{length: 16 + 8 + 12 + 20 + 12, entries: 3, first: []vniAttr{{VxlanVnifilterEntryStart, le32(10)}}}},
		{"positive: an IPv4 group", BrVniModify{Entries: []BrVniEntry{
			{Start: 10, GroupType: VxlanVnifilterEntryGroup, Group: g4, HasGroup: true}}}, unix.RTM_NEWTUNNEL,
			want{length: 16 + 8 + 20, entries: 1, first: []vniAttr{{VxlanVnifilterEntryStart, le32(10)}, {VxlanVnifilterEntryGroup, g4}}}},
		{"negative: a wrong type", BrVniModify{Entries: []BrVniEntry{{Start: 10}}}, unix.RTM_NEWLINK, want{err: ErrBrVniType}},
		{"negative: GETTUNNEL is no write", BrVniModify{Entries: []BrVniEntry{{Start: 10}}}, unix.RTM_GETTUNNEL, want{err: ErrBrVniType}},
		{"negative: no entries is still sent (B109)", BrVniModify{Ifindex: 7}, unix.RTM_NEWTUNNEL, want{length: 24}},
		{"boundary: the widest numbers, little-endian", BrVniModify{Entries: []BrVniEntry{
			{Start: 0xffffffff, End: 0xffffffff, HasEnd: true}}}, unix.RTM_DELTUNNEL,
			want{length: 16 + 8 + 20, entries: 1, first: []vniAttr{
				{VxlanVnifilterEntryStart, le32(0xffffffff)}, {VxlanVnifilterEntryEnd, le32(0xffffffff)}}}},
		{"boundary: 83 full entries and an empty one (B110)", BrVniModify{Entries: append(full(83), BrVniEntry{NoStart: true})},
			unix.RTM_NEWTUNNEL, want{length: 24 + 83*12 + 4, entries: 84, first: []vniAttr{{VxlanVnifilterEntryStart, le32(100)}}}},
		{"boundary: seven empty nests fill 1048 bytes exactly (B110)", BrVniModify{Entries: append(full(83),
			BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true},
			BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true})},
			unix.RTM_NEWTUNNEL, want{length: 1048, entries: 90, first: []vniAttr{{VxlanVnifilterEntryStart, le32(100)}}}},
		{"boundary: one more nest is past the buffer", BrVniModify{Entries: append(full(83),
			BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true},
			BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true}, BrVniEntry{NoStart: true})},
			unix.RTM_NEWTUNNEL, want{err: ErrAttrNoSpace}},
		{"corner: type 0 with no payload (B111)", BrVniModify{Entries: []BrVniEntry{{Start: 10, HasGroup: true}}},
			unix.RTM_NEWTUNNEL, want{length: 16 + 8 + 16, entries: 1, first: []vniAttr{{VxlanVnifilterEntryStart, le32(10)}, {0, []byte{}}}}},
		{"corner: a refused START is not laid out", BrVniModify{Entries: []BrVniEntry{{Start: 10, NoStart: true}}}, unix.RTM_NEWTUNNEL,
			want{length: 28, entries: 1, first: []vniAttr{}}},
		{"corner: a refused START keeps a type-0 group that fits (B110)", BrVniModify{Entries: []BrVniEntry{
			{Start: 10, NoStart: true, HasGroup: true}}}, unix.RTM_NEWTUNNEL,
			want{length: 24 + 8, entries: 1, first: []vniAttr{{0, []byte{}}}}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			b, err := BuildBrVniWriteRequest(&tc.m, tc.msgType, 9)
			if !errors.Is(err, tc.expected.err) {
				t.Fatalf("err %v, want %v", err, tc.expected.err)
			}
			if err != nil {
				return
			}
			if len(b) != tc.expected.length {
				t.Errorf("%d bytes, want %d", len(b), tc.expected.length)
			}
			if len(b) < NlMsgHdrSizeCst+TunnelMsgSizeCst {
				t.Fatalf("%d bytes, shorter than the headers", len(b))
			}
			if got := binary.LittleEndian.Uint32(b[0:4]); int(got) != len(b) {
				t.Errorf("nlmsg_len %d, want %d", got, len(b))
			}
			if got := binary.LittleEndian.Uint16(b[4:6]); got != tc.msgType {
				t.Errorf("type %d, want %d", got, tc.msgType)
			}
			if got := binary.LittleEndian.Uint16(b[6:8]); got != unix.NLM_F_REQUEST|unix.NLM_F_ACK {
				t.Errorf("flags %#x, want REQUEST|ACK", got)
			}
			body := b[NlMsgHdrSizeCst:]
			m, err := ParseTunnelMsg(body)
			if err != nil {
				t.Fatal(err)
			}
			if m.Family != unix.AF_BRIDGE || m.Ifindex != tc.m.Ifindex {
				t.Errorf("family %d ifindex %d, want %d %d", m.Family, m.Ifindex, unix.AF_BRIDGE, tc.m.Ifindex)
			}
			if len(m.Entries) != tc.expected.entries {
				t.Fatalf("%d entries, want %d", len(m.Entries), tc.expected.entries)
			}
			// Each ENTRY carries NLA_F_NESTED; its children do not.
			var nests, children []vniAttr
			if err := WalkRTAttrsRaw(body[TunnelMsgSizeCst:], func(raw uint16, val []byte) {
				nests = append(nests, vniAttr{raw, val})
			}); err != nil {
				t.Fatal(err)
			}
			for i, n := range nests {
				if n.t != VxlanVnifilterEntry|unix.NLA_F_NESTED {
					t.Errorf("nest %d type %#x, want ENTRY|NESTED", i, n.t)
				}
			}
			if len(nests) == 0 {
				return
			}
			if err := WalkRTAttrsRaw(nests[0].v, func(raw uint16, val []byte) {
				children = append(children, vniAttr{raw, val})
			}); err != nil {
				t.Fatal(err)
			}
			if len(children) != len(tc.expected.first) {
				t.Fatalf("first entry %v, want %v", children, tc.expected.first)
			}
			for i, c := range children {
				w := tc.expected.first[i]
				if c.t != w.t || !bytes.Equal(c.v, w.v) {
					t.Errorf("child %d = %#x %x, want %#x %x", i, c.t, c.v, w.t, w.v)
				}
			}
		})
	}
}

// vniAttr is one rtattr as it is on the wire.
type vniAttr struct {
	t uint16
	v []byte
}

const tdBrVniWrite = "testdata/7_3_1/ws/brvniwrite/"

// brVniWrites are the RTM_NEWTUNNEL and RTM_DELTUNNEL requests in a capture,
// each a whole message, in order.
func brVniWrites(t testing.TB, path string) [][]byte {
	t.Helper()
	var out [][]byte
	for _, m := range pcapNlMsgs(t, path) {
		switch m.h.Type {
		case unix.RTM_NEWTUNNEL, unix.RTM_DELTUNNEL:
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

// brVniModifyFromRequest decodes a vni add or del with ParseTunnelMsg, into
// the entries BuildBrVniWriteRequest takes: START, END (when present), and
// GROUP or GROUP6 kept with its raw type so type 0 and the empty nest (B110,
// B111) round-trip.
func brVniModifyFromRequest(t testing.TB, req []byte) BrVniModify {
	t.Helper()
	tm, err := ParseTunnelMsg(req[NlMsgHdrSizeCst:])
	if err != nil {
		t.Fatalf("ParseTunnelMsg: %v", err)
	}
	m := BrVniModify{Ifindex: tm.Ifindex}
	// WalkRTAttrsRaw keeps every child in wire order, which ParseAttrTable's
	// last-wins map would lose; the builder lays them out in that order.
	for _, raw := range vniNestsRaw(t, req[NlMsgHdrSizeCst+TunnelMsgSizeCst:]) {
		e := BrVniEntry{NoStart: true}
		if werr := WalkRTAttrsRaw(raw, func(typ uint16, v []byte) {
			switch typ {
			case VxlanVnifilterEntryStart:
				e.Start, e.NoStart = binary.LittleEndian.Uint32(v), false
			case VxlanVnifilterEntryEnd:
				e.End, e.HasEnd = binary.LittleEndian.Uint32(v), true
			default: // GROUP, GROUP6, or the type-0 attribute (B111)
				e.GroupType, e.Group, e.HasGroup = typ, append([]byte(nil), v...), true
			}
		}); werr != nil {
			t.Fatalf("nest: %v", werr)
		}
		m.Entries = append(m.Entries, e)
	}
	return m
}

// vniNestsRaw is the body of each VXLAN_VNIFILTER_ENTRY nest, in order.
func vniNestsRaw(t testing.TB, body []byte) [][]byte {
	t.Helper()
	var out [][]byte
	if err := WalkRTAttrsRaw(body, func(raw uint16, val []byte) {
		if raw&^unix.NLA_F_NESTED == VxlanVnifilterEntry {
			out = append(out, val)
		}
	}); err != nil {
		t.Fatalf("nests: %v", err)
	}
	return out
}

// brVniSpan is every vni a request names: each entry's START, or START..END.
func brVniSpan(m BrVniModify) []uint32 {
	var out []uint32
	for _, e := range m.Entries {
		if e.NoStart {
			continue
		}
		end := e.Start
		if e.HasEnd {
			end = e.End
		}
		for v := e.Start; v <= end && v-e.Start < 1<<16; v++ {
			out = append(out, v)
		}
	}
	return out
}

// brVniReadback is ifindex's vni-to-group map in a `bridge vni show`
// capture, a compressed range expanded. A group is GROUP or GROUP6's bytes,
// or nil when the vni has none.
func brVniReadback(t testing.TB, path string, ifindex uint32) map[uint32][]byte {
	t.Helper()
	out := map[uint32][]byte{}
	for _, msg := range pcapNlMsgs(t, path) {
		if msg.h.Type != unix.RTM_NEWTUNNEL {
			continue
		}
		tm, err := ParseTunnelMsg(msg.body)
		if err != nil {
			t.Fatalf("readback: %v", err)
		}
		if tm.Ifindex != ifindex {
			continue
		}
		for _, e := range tm.Entries {
			start, _ := e.Attrs.U32(VxlanVnifilterEntryStart)
			end := start
			if r, ok := e.Attrs.U32(VxlanVnifilterEntryEnd); ok {
				end = r
			}
			var grp []byte
			if g := e.Attrs.Bytes(VxlanVnifilterEntryGroup); g != nil {
				grp = g
			} else if g := e.Attrs.Bytes(VxlanVnifilterEntryGroup6); g != nil {
				grp = g
			}
			for v := start; v <= end && v-start < 1<<16; v++ {
				out[v] = grp
			}
		}
	}
	return out
}

// brVniFdbDsts is every NDA_DST in a `bridge fdb show` capture.
func brVniFdbDsts(t testing.TB, path string) [][]byte {
	t.Helper()
	var out [][]byte
	for _, msg := range pcapNlMsgs(t, path) {
		if msg.h.Type != unix.RTM_NEWNEIGH {
			continue
		}
		ni, err := ParseNeigh(msg.body)
		if err != nil {
			t.Fatalf("fdb readback: %v", err)
		}
		if ni.Dst != nil {
			out = append(out, ni.Dst)
		}
	}
	return out
}

// brVniNotAdded are the accepted rows whose vnis never reach the readback:
// K46's reversed range is acked and adds nothing.
var brVniNotAdded = map[string]bool{"ec-037": true}

// brVniFdbWant are the three fdb-readback rows, by the NDA_DST their result
// holds or has lost (K51, K53). ec-027 keeps both the old and the new remote
// (K53, the 7.3.1 duplicate).
var brVniFdbWant = map[string]struct{ present, absent [][]byte }{
	"ec-015": {present: [][]byte{{10, 0, 0, 50}}},
	"ec-026": {absent: [][]byte{{10, 0, 0, 40}}},
	"ec-027": {present: [][]byte{{10, 0, 0, 40}, {10, 0, 0, 41}}},
}

// TestWsBrVniWrite is the oracle for ws/brvniwrite: every captured vni write
// decodes, and BuildBrVniWriteRequest rebuilds it byte for byte; each
// accepted write's readback holds what it sent (the vni present or gone, its
// group or remote), bar the documented exceptions; a refusal by bridge sends
// no write, and one by the kernel exactly one (the device lookup, B89, none).
func TestWsBrVniWrite(t *testing.T) {
	ents, err := os.ReadDir(tdBrVniWrite)
	if err != nil {
		t.Fatal(err)
	}
	var rebuilt, readback int
	for _, e := range ents {
		id := e.Name()
		dir := filepath.Join(tdBrVniWrite, id)
		row := wsLoadRow(t, dir)
		reqs := brVniWrites(t, filepath.Join(dir, "ip.pcap"))
		batch := row.Axes["batch"] != ""
		t.Run(id, func(t *testing.T) {
			switch {
			case row.Expect.RefusedBy == wsRefusedAckFail && !batch && len(reqs) != 0:
				t.Errorf("refused by bridge, yet %d writes sent", len(reqs))
			case row.Expect.RefusedBy == wsRefusedKernel && !batch && row.Expect.Errno != "ENODEV" && len(reqs) != 1:
				t.Errorf("refused by the kernel after %d writes, want 1", len(reqs))
			case row.Expect.RefusedBy == wsRefusedKernel && !batch && row.Expect.Errno == "ENODEV" && len(reqs) != 0:
				t.Errorf("the device lookup sent %d writes, want 0", len(reqs))
			case row.Expect.RefusedBy == wsRefusedNone && !batch && len(reqs) != 1:
				t.Errorf("accepted with %d writes, want 1", len(reqs))
			}
			for _, req := range reqs {
				m := brVniModifyFromRequest(t, req)
				typ := binary.LittleEndian.Uint16(req[4:6])
				got, err := BuildBrVniWriteRequest(&m, typ, 0)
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
			brCheckVniReadback(t, dir, id, row, reqs[0])
			readback++
		})
	}
	// 54 accepted (one write each) plus the kernel refusals that send a
	// write: the EINVAL/EEXIST/ENOENT/EOPNOTSUPP/Unknown rows and the three
	// B110 bound rows, but not the ENODEV device lookup.
	if rebuilt != 82 || readback != 54 {
		t.Errorf("%d requests rebuilt, %d readbacks checked; want 82 and 54", rebuilt, readback)
	}
}

// brCheckVniReadback checks one accepted write against its readback.
func brCheckVniReadback(t *testing.T, dir, id string, row wsRow, req []byte) {
	t.Helper()
	if len(row.Readback) != 1 {
		t.Fatalf("%d readbacks", len(row.Readback))
	}
	rb := row.Readback[0]
	path := filepath.Join(dir, "netlink_route_"+rb.Name+".pcap")
	m := brVniModifyFromRequest(t, req)
	typ := binary.LittleEndian.Uint16(req[4:6])
	switch rb.Name {
	case "vni":
		got := brVniReadback(t, path, m.Ifindex)
		if brVniNotAdded[id] { // K46: acked, nothing added
			for _, vni := range brVniSpan(m) {
				if _, present := got[vni]; present {
					t.Errorf("vni %d: a reversed range added it", vni)
				}
			}
			return
		}
		for _, e := range m.Entries {
			end := e.Start
			if e.HasEnd {
				end = e.End
			}
			for vni := e.Start; vni <= end && vni-e.Start < 1<<16; vni++ {
				grp, present := got[vni]
				switch {
				case typ == unix.RTM_DELTUNNEL && present:
					t.Errorf("vni %d deleted, still in the readback", vni)
				case typ == unix.RTM_NEWTUNNEL && !present:
					t.Errorf("vni %d added, not in the readback", vni)
				case typ == unix.RTM_NEWTUNNEL && e.HasGroup:
					// B111: an all-zero remote (0.0.0.0, ::) sets no group.
					want := e.Group
					if allZero(e.Group) {
						want = nil
					}
					if !bytes.Equal(grp, want) {
						t.Errorf("vni %d: group %x, sent %x", vni, grp, e.Group)
					}
				}
			}
		}
	case "fdb":
		dsts := brVniFdbDsts(t, path)
		w := brVniFdbWant[id]
		for _, d := range w.present {
			if !containsBytes(dsts, d) {
				t.Errorf("fdb: dst %x not in the readback %x", d, dsts)
			}
		}
		for _, d := range w.absent {
			if containsBytes(dsts, d) {
				t.Errorf("fdb: dst %x still in the readback", d)
			}
		}
	default:
		t.Fatalf("readback %q", rb.Name)
	}
}

// containsBytes reports whether want is in set.
func containsBytes(set [][]byte, want []byte) bool {
	for _, b := range set {
		if bytes.Equal(b, want) {
			return true
		}
	}
	return false
}

// BenchmarkBuildBrVniWriteRequest is a three-item list with a group.
func BenchmarkBuildBrVniWriteRequest(b *testing.B) {
	g := []byte{239, 1, 1, 1}
	m := BrVniModify{Ifindex: 7, Entries: []BrVniEntry{
		{Start: 10, GroupType: VxlanVnifilterEntryGroup, Group: g, HasGroup: true},
		{Start: 20, End: 22, HasEnd: true, GroupType: VxlanVnifilterEntryGroup, Group: g, HasGroup: true},
		{Start: 30, GroupType: VxlanVnifilterEntryGroup, Group: g, HasGroup: true},
	}}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildBrVniWriteRequest(&m, unix.RTM_NEWTUNNEL, 1); err != nil {
			b.Fatal(err)
		}
	}
}
