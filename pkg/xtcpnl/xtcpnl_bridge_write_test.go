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

const tdBrLinkWrite = "testdata/7_3_1/ws/brlinkwrite/"

// brSetlinks are the RTM_SETLINK requests in a capture, each a whole
// message (header included), in order.
func brSetlinks(t testing.TB, path string) [][]byte {
	t.Helper()
	var out [][]byte
	for _, m := range pcapNlMsgs(t, path) {
		if m.h.Type != unix.RTM_SETLINK || m.h.Flags&unix.NLM_F_REQUEST == 0 {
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

// brProtinfoFields are BrPortProtinfo's fields by attribute type, for the
// decoder and the readback check.
func brProtinfoFields(p *BrPortProtinfo) (u8 map[uint16]*BrU8, u16 map[uint16]*BrU16, u32 map[uint16]*BrU32) {
	u8 = map[uint16]*BrU8{
		unix.IFLA_BRPORT_GUARD: &p.Guard, unix.IFLA_BRPORT_MODE: &p.Mode, unix.IFLA_BRPORT_FAST_LEAVE: &p.FastLeave,
		unix.IFLA_BRPORT_PROTECT: &p.Protect, unix.IFLA_BRPORT_UNICAST_FLOOD: &p.UnicastFlood,
		unix.IFLA_BRPORT_MULTICAST_ROUTER: &p.McastRouter, unix.IFLA_BRPORT_MCAST_FLOOD: &p.McastFlood,
		unix.IFLA_BRPORT_BCAST_FLOOD: &p.BcastFlood, unix.IFLA_BRPORT_MCAST_TO_UCAST: &p.McastToUcast,
		unix.IFLA_BRPORT_LEARNING: &p.Learning, unix.IFLA_BRPORT_LEARNING_SYNC: &p.LearningSync,
		unix.IFLA_BRPORT_STATE: &p.State, unix.IFLA_BRPORT_NEIGH_SUPPRESS: &p.NeighSuppress,
		unix.IFLA_BRPORT_NEIGH_VLAN_SUPPRESS: &p.NeighVlanSupp, IflaBrportNeighForwardGrat: &p.NeighFwdGrat,
		unix.IFLA_BRPORT_VLAN_TUNNEL: &p.VlanTunnel, unix.IFLA_BRPORT_ISOLATED: &p.Isolated,
		unix.IFLA_BRPORT_LOCKED: &p.Locked, unix.IFLA_BRPORT_MAB: &p.Mab,
	}
	u16 = map[uint16]*BrU16{unix.IFLA_BRPORT_PRIORITY: &p.Priority}
	u32 = map[uint16]*BrU32{
		unix.IFLA_BRPORT_MCAST_MAX_GROUPS: &p.McastMaxGroups, unix.IFLA_BRPORT_COST: &p.Cost,
		unix.IFLA_BRPORT_BACKUP_PORT: &p.BackupPort, unix.IFLA_BRPORT_BACKUP_NHID: &p.BackupNhid,
	}
	return u8, u16, u32
}

// brWriteFromRequest decodes a captured SETLINK into the BrLinkWrite that
// would build it, through ParseBridgeLink.
func brWriteFromRequest(t testing.TB, req []byte) BrLinkWrite {
	t.Helper()
	l, err := ParseBridgeLink(req[NlMsgHdrSizeCst:])
	if err != nil {
		t.Fatalf("ParseBridgeLink: %v", err)
	}
	w := BrLinkWrite{Ifindex: l.Index}
	if l.Attrs.Has(IflaProtinfoCst) {
		p := &BrPortProtinfo{}
		u8, u16, u32 := brProtinfoFields(p)
		for typ, f := range u8 {
			f.V, f.Set = l.Port.U8(typ)
		}
		for typ, f := range u16 {
			f.V, f.Set = l.Port.U16(typ)
		}
		for typ, f := range u32 {
			f.V, f.Set = l.Port.U32(typ)
		}
		w.Protinfo = p
		w.AfSpec.Flags, _ = l.AFSpec.U16(IflaBridgeFlags)
		w.AfSpec.Mode.V, w.AfSpec.Mode.Set = l.AFSpec.U16(IflaBridgeMode)
	}
	if len(l.Mst) > 0 {
		e := &BrMstEntry{}
		e.Msti, _ = l.Mst[0].Attrs.U16(IflaBridgeMstEntryMsti)
		e.State, _ = l.Mst[0].Attrs.U8(IflaBridgeMstEntryState)
		w.Mst = e
	}
	return w
}

// brSameRequest compares two requests with seq and pid left out.
func brSameRequest(got, want []byte) bool {
	if len(got) != len(want) || len(got) < NlMsgHdrSizeCst {
		return false
	}
	return bytes.Equal(got[:8], want[:8]) && bytes.Equal(got[NlMsgHdrSizeCst:], want[NlMsgHdrSizeCst:])
}

// brReadbackPort is the AF_BRIDGE RTM_NEWLINK for ifindex in a readback
// capture.
func brReadbackPort(t testing.TB, path string, ifindex int32) (BridgeLink, bool) {
	t.Helper()
	for _, m := range pcapNlMsgs(t, path) {
		if m.h.Type != unix.RTM_NEWLINK || len(m.body) < IfInfomsgSizeCst || m.body[0] != unix.AF_BRIDGE {
			continue
		}
		l, err := ParseBridgeLink(m.body)
		if err == nil && l.Index == ifindex {
			return l, true
		}
	}
	return BridgeLink{}, false
}

// brReadbackExempt are the accepted rows whose readback does not hold the
// value sent, each for a reason the kernel gives.
var brReadbackExempt = map[string]string{
	"ec-066": "K23: br0 has no port, so br_setlink drops PROTINFO; the cost is acked and not kept",
}

// TestWsBrLinkWrite is the O2-O4 oracle for ws/brlinkwrite: every
// captured SETLINK decodes and BuildBrLinkWriteRequest rebuilds it byte
// for byte (O3); each accepted write's readback holds what it sent, from the
// kernel's own dump (O4); a refusal by bridge sends no SETLINK, and a kernel
// refusal exactly one (O2).
func TestWsBrLinkWrite(t *testing.T) {
	ents, err := os.ReadDir(tdBrLinkWrite)
	if err != nil {
		t.Fatal(err)
	}
	var rebuilt, readback int
	for _, e := range ents {
		id := e.Name()
		dir := filepath.Join(tdBrLinkWrite, id)
		row := wsLoadRow(t, dir)
		reqs := brSetlinks(t, filepath.Join(dir, "ip.pcap"))
		batch := row.Axes["batch"] != ""
		t.Run(id, func(t *testing.T) {
			switch {
			case row.Expect.RefusedBy == wsRefusedAckFail && !batch && len(reqs) != 0:
				t.Errorf("refused by bridge, yet %d SETLINK sent", len(reqs))
			case row.Expect.RefusedBy == wsRefusedKernel && !batch && row.Expect.Errno != "ENODEV" && len(reqs) != 1:
				t.Errorf("refused by the kernel after %d SETLINK, want 1", len(reqs))
			case row.Expect.RefusedBy == wsRefusedNone && len(reqs) != 1:
				t.Errorf("accepted with %d SETLINK, want 1", len(reqs))
			}
			for _, req := range reqs {
				w := brWriteFromRequest(t, req)
				got, err := BuildBrLinkWriteRequest(&w, 0)
				if err != nil {
					t.Fatalf("BuildBrLinkWriteRequest: %v", err)
				}
				if !brSameRequest(got, req) {
					t.Errorf("rebuilt\n got  %x\n want %x", got, req)
				}
				rebuilt++
			}
			if row.Expect.RefusedBy != wsRefusedNone || len(reqs) != 1 {
				return
			}
			if why, ok := brReadbackExempt[id]; ok {
				t.Logf("readback not checked: %s", why)
				return
			}
			w := brWriteFromRequest(t, reqs[0])
			if w.Mst != nil {
				brCheckMstReadback(t, filepath.Join(dir, "netlink_route_mst.pcap"), w)
			} else {
				brCheckLinkReadback(t, filepath.Join(dir, "netlink_route_link.pcap"), w)
			}
			readback++
		})
	}
	// 92 accepted, 24 kernel refusals and the two -force batches' one each.
	if rebuilt != 118 || readback != 91 {
		t.Errorf("%d requests rebuilt, %d readbacks checked; want 118 and 91", rebuilt, readback)
	}
}

// brCheckLinkReadback: each PROTINFO attribute sent is in the port's dump
// with the same value, bar what the kernel itself changes or drops:
//
//   - IFLA_BRPORT_LEARNING_SYNC is never in the dump: the software bridge
//     neither reads nor reports it (K27).
//   - IFLA_BRPORT_STATE blocking (4) reads back forwarding (3): with STP off,
//     br_port_state_selection makes a designated port forward (K28).
//   - IFLA_BRPORT_BACKUP_PORT 0 (nobackup_port) reads back absent.
func brCheckLinkReadback(t *testing.T, path string, w BrLinkWrite) {
	t.Helper()
	l, ok := brReadbackPort(t, path, w.Ifindex)
	if !ok {
		t.Fatalf("no AF_BRIDGE dump entry for ifindex %d", w.Ifindex)
	}
	u8, u16, u32 := brProtinfoFields(w.Protinfo)
	for typ, f := range u8 {
		v, ok := l.Port.U8(typ)
		want := f.V
		switch {
		case !f.Set:
			continue
		case typ == unix.IFLA_BRPORT_LEARNING_SYNC:
			if ok {
				t.Errorf("IFLA_BRPORT_LEARNING_SYNC in the dump (%d); K27 says the bridge never reports it", v)
			}
			continue
		case typ == unix.IFLA_BRPORT_STATE && f.V == brStateBlocking:
			want = brStateForwarding // K28
		}
		if !ok || v != want {
			t.Errorf("IFLA_BRPORT %d: sent %d, readback %d (present %t), want %d", typ, f.V, v, ok, want)
		}
	}
	for typ, f := range u16 {
		if v, ok := l.Port.U16(typ); f.Set && (!ok || v != f.V) {
			t.Errorf("IFLA_BRPORT %d: sent %d, readback %d (present %t)", typ, f.V, v, ok)
		}
	}
	for typ, f := range u32 {
		v, ok := l.Port.U32(typ)
		switch {
		case !f.Set:
		case typ == unix.IFLA_BRPORT_BACKUP_PORT && f.V == 0:
			if ok {
				t.Errorf("nobackup_port: BACKUP_PORT %d still in the dump", v)
			}
		case !ok || v != f.V:
			t.Errorf("IFLA_BRPORT %d: sent %d, readback %d (present %t)", typ, f.V, v, ok)
		}
	}
}

// brCheckMstReadback: the MSTI's state is the one sent, or, for an MSTI no
// VLAN maps to (anything but the fixture's 5), the port has no such entry
// (K24).
func brCheckMstReadback(t *testing.T, path string, w BrLinkWrite) {
	t.Helper()
	l, ok := brReadbackPort(t, path, w.Ifindex)
	if !ok {
		t.Fatalf("no AF_BRIDGE dump entry for ifindex %d", w.Ifindex)
	}
	for _, e := range l.Mst {
		if msti, _ := e.Attrs.U16(IflaBridgeMstEntryMsti); msti == w.Mst.Msti {
			if st, _ := e.Attrs.U8(IflaBridgeMstEntryState); st != w.Mst.State {
				t.Errorf("MSTI %d: sent state %d, readback %d", msti, w.Mst.State, st)
			}
			return
		}
	}
	if w.Mst.Msti == brMstMappedMsti {
		t.Errorf("MSTI %d: not in the readback", w.Mst.Msti)
	}
}

// BR_STATE_FORWARDING and BR_STATE_BLOCKING (include/uapi/linux/if_bridge.h).
const (
	brStateForwarding = 3
	brStateBlocking   = 4
)

// brMstMappedMsti is the MSTI the brmst fixture maps vid 10 to.
const brMstMappedMsti = 5

// attrHdr is an attribute header's raw type, for the NESTED checks.
func attrHdr(b []byte) uint16 { return binary.LittleEndian.Uint16(b[2:4]) }

// TestBrLinkWriteEncode pins BuildBrLinkWriteRequest's layout: each field
// round-trips through ParseBridgeLink, the empty and widest cases, the
// gate, and C's NLA_F_NESTED conventions.
func TestBrLinkWriteEncode(t *testing.T) {
	full := BrPortProtinfo{}
	u8, u16, u32 := brProtinfoFields(&full)
	for _, f := range u8 {
		*f = BrU8{Set: true, V: 1}
	}
	for _, f := range u16 {
		*f = BrU16{Set: true, V: 0xffff}
	}
	for _, f := range u32 {
		*f = BrU32{Set: true, V: 0xffffffff}
	}
	type want struct {
		err      error
		attrsLen int    // bytes after the ifinfomsg; -1 unchecked
		first    uint16 // the first attribute's raw type
	}
	tests := []struct {
		description string
		w           BrLinkWrite
		expected    want
	}{
		{"positive: one u8 is a PROTINFO of one attribute", BrLinkWrite{Ifindex: 4, Protinfo: &BrPortProtinfo{Mode: BrU8{true, 1}}},
			want{attrsLen: 12, first: IflaProtinfoCst | unix.NLA_F_NESTED}},
		{"positive: flags and mode follow PROTINFO", BrLinkWrite{Ifindex: 4, Protinfo: &BrPortProtinfo{},
			AfSpec: BrAfSpecFlags{Flags: 2, Mode: BrU16{true, 1}}}, want{attrsLen: 4 + 20, first: IflaProtinfoCst | unix.NLA_F_NESTED}},
		{"positive: an MST entry", BrLinkWrite{Ifindex: 4, Mst: &BrMstEntry{Msti: 5, State: 3}},
			want{attrsLen: 28, first: IflaAfSpecCst}},
		{"negative: neither PROTINFO nor MST", BrLinkWrite{Ifindex: 4}, want{err: ErrBrLinkWriteEmpty, attrsLen: -1}},
		{"boundary: an empty PROTINFO is a 4-byte nest (B82)", BrLinkWrite{Ifindex: 4, Protinfo: &BrPortProtinfo{}},
			want{attrsLen: 4, first: IflaProtinfoCst | unix.NLA_F_NESTED}},
		{"boundary: every field at its widest", BrLinkWrite{Ifindex: 4, Protinfo: &full, AfSpec: BrAfSpecFlags{Flags: 3, Mode: BrU16{true, 1}}},
			want{attrsLen: 216, first: IflaProtinfoCst | unix.NLA_F_NESTED}},
		{"corner: flags 0 with no mode sends no AF_SPEC", BrLinkWrite{Ifindex: 4, Protinfo: &BrPortProtinfo{}, AfSpec: BrAfSpecFlags{}},
			want{attrsLen: 4, first: IflaProtinfoCst | unix.NLA_F_NESTED}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			req, err := BuildBrLinkWriteRequest(&tc.w, 1)
			if !errors.Is(err, tc.expected.err) {
				t.Fatalf("err %v, want %v", err, tc.expected.err)
			}
			if err != nil {
				return
			}
			if got := binary.LittleEndian.Uint16(req[4:6]); got != unix.RTM_SETLINK {
				t.Errorf("type %d, want RTM_SETLINK", got)
			}
			if got := binary.LittleEndian.Uint16(req[6:8]); got != unix.NLM_F_REQUEST|unix.NLM_F_ACK {
				t.Errorf("flags %#x, want REQUEST|ACK", got)
			}
			attrs := req[NlMsgHdrSizeCst+IfInfomsgSizeCst:]
			if req[NlMsgHdrSizeCst] != unix.AF_BRIDGE || len(attrs) != tc.expected.attrsLen || attrHdr(attrs) != tc.expected.first {
				t.Fatalf("family %d, %d attribute bytes, first type %#x; want AF_BRIDGE, %d, %#x",
					req[NlMsgHdrSizeCst], len(attrs), attrHdr(attrs), tc.expected.attrsLen, tc.expected.first)
			}
			// decode(Append(x)) == x
			back := brWriteFromRequest(t, req)
			if !brSameWrite(back, tc.w) {
				t.Errorf("round trip\n got  %+v\n want %+v", back, tc.w)
			}
		})
	}

	// Each field alone round-trips, at its own width.
	for typ, f := range u8 {
		one := BrPortProtinfo{}
		o8, _, _ := brProtinfoFields(&one)
		*o8[typ] = *f
		brRoundTrip(t, BrLinkWrite{Ifindex: 7, Protinfo: &one}, 12)
	}
	for typ, f := range u16 {
		one := BrPortProtinfo{}
		_, o16, _ := brProtinfoFields(&one)
		*o16[typ] = *f
		brRoundTrip(t, BrLinkWrite{Ifindex: 7, Protinfo: &one}, 12)
	}
	for typ, f := range u32 {
		one := BrPortProtinfo{}
		_, _, o32 := brProtinfoFields(&one)
		*o32[typ] = *f
		brRoundTrip(t, BrLinkWrite{Ifindex: 7, Protinfo: &one}, 12)
	}

	// The NESTED conventions: PROTINFO and MST_ENTRY flagged, AF_SPEC and
	// BRIDGE_MST not.
	req, err := BuildBrLinkWriteRequest(&BrLinkWrite{Ifindex: 4, Mst: &BrMstEntry{Msti: 5, State: 3}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	a := req[NlMsgHdrSizeCst+IfInfomsgSizeCst:]
	if attrHdr(a) != IflaAfSpecCst || attrHdr(a[4:]) != IflaBridgeMst || attrHdr(a[8:]) != IflaBridgeMstEntry|unix.NLA_F_NESTED {
		t.Errorf("mst nests %#x %#x %#x, want AF_SPEC, BRIDGE_MST, MST_ENTRY|NESTED", attrHdr(a), attrHdr(a[4:]), attrHdr(a[8:]))
	}
	req, err = BuildBrLinkWriteRequest(&BrLinkWrite{Ifindex: 4, Protinfo: &BrPortProtinfo{}, AfSpec: BrAfSpecFlags{Flags: 1}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	a = req[NlMsgHdrSizeCst+IfInfomsgSizeCst:]
	if attrHdr(a) != IflaProtinfoCst|unix.NLA_F_NESTED || attrHdr(a[4:]) != IflaAfSpecCst {
		t.Errorf("link nests %#x %#x, want PROTINFO|NESTED then AF_SPEC", attrHdr(a), attrHdr(a[4:]))
	}
}

// TestBridgeWriteAdmittedBuild lays an RTM_NEWVLAN out through the write
// gate (TestBridgeWriteAdmitted is the gate's untagged half).
func TestBridgeWriteAdmittedBuild(t *testing.T) {
	type want struct {
		len   int
		flags uint16
		err   error
	}
	tests := []struct {
		description string
		msgType     uint16
		hdr         int
		expected    want
	}{
		{"boundary: a bare br_vlan_msg is a 24-byte REQUEST|ACK", unix.RTM_NEWVLAN, 8, want{24, unix.NLM_F_REQUEST | unix.NLM_F_ACK, nil}},
		{"positive: vlan add's RTM_SETLINK", unix.RTM_SETLINK, 16, want{32, unix.NLM_F_REQUEST | unix.NLM_F_ACK, nil}},
		{"negative: RTM_DELVLAN is refused at the gate", unix.RTM_DELVLAN, 8, want{0, 0, ErrNotAnAdmittedWrite}},
		{"corner: a 4-byte header for RTM_NEWVLAN is refused", unix.RTM_NEWVLAN, 4, want{0, 0, ErrBadFamilyHdr}},
		{"boundary: a bare tunnel_msg is a 24-byte REQUEST|ACK", unix.RTM_NEWTUNNEL, 8, want{24, unix.NLM_F_REQUEST | unix.NLM_F_ACK, nil}},
		{"positive: vni del's RTM_DELTUNNEL", unix.RTM_DELTUNNEL, 8, want{24, unix.NLM_F_REQUEST | unix.NLM_F_ACK, nil}},
		{"negative: RTM_GETTUNNEL is refused at the gate", unix.RTM_GETTUNNEL, 8, want{0, 0, ErrNotAnAdmittedWrite}},
		{"corner: a 4-byte header for RTM_DELTUNNEL is refused", unix.RTM_DELTUNNEL, 4, want{0, 0, ErrBadFamilyHdr}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			req, err := BuildWriteRequest(tc.msgType, unix.NLM_F_ACK, 1, make([]byte, tc.hdr), nil)
			got := want{len(req), 0, err}
			if err == nil {
				got.flags = binary.LittleEndian.Uint16(req[6:8])
			}
			if got.len != tc.expected.len || got.flags != tc.expected.flags || !errors.Is(err, tc.expected.err) {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
		})
	}
}

func brRoundTrip(t *testing.T, w BrLinkWrite, attrsLen int) {
	t.Helper()
	req, err := BuildBrLinkWriteRequest(&w, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(req) - NlMsgHdrSizeCst - IfInfomsgSizeCst; got != attrsLen {
		t.Errorf("%+v: %d attribute bytes, want %d", *w.Protinfo, got, attrsLen)
	}
	if back := brWriteFromRequest(t, req); !brSameWrite(back, w) {
		t.Errorf("round trip\n got  %+v\n want %+v", *back.Protinfo, *w.Protinfo)
	}
}

// brSameWrite compares two writes by value.
func brSameWrite(a, b BrLinkWrite) bool {
	if a.Ifindex != b.Ifindex || a.AfSpec != b.AfSpec || (a.Protinfo == nil) != (b.Protinfo == nil) || (a.Mst == nil) != (b.Mst == nil) {
		return false
	}
	if a.Protinfo != nil && *a.Protinfo != *b.Protinfo {
		return false
	}
	return a.Mst == nil || *a.Mst == *b.Mst
}

// BenchmarkBuildBrLinkWriteRequest is a typical link set: three port
// attributes.
func BenchmarkBuildBrLinkWriteRequest(b *testing.B) {
	w := BrLinkWrite{Ifindex: 4, Protinfo: &BrPortProtinfo{Mode: BrU8{true, 1}, Cost: BrU32{true, 9}, Priority: BrU16{true, 4}}}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildBrLinkWriteRequest(&w, 1); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkBrWsDecode decodes one captured SETLINK.
func BenchmarkBrWsDecode(b *testing.B) {
	reqs := brSetlinks(b, tdBrLinkWrite+"ec-091/ip.pcap")
	if len(reqs) != 1 {
		b.Fatalf("%d requests", len(reqs))
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := ParseBridgeLink(reqs[0][NlMsgHdrSizeCst:]); err != nil {
			b.Fatal(err)
		}
	}
}
