//go:build gobridge_write

package xtcpnl

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const (
	tdBrFdbWrite = "testdata/7_3_1/ws/brfdbwrite/"
	tdFdbBr730   = "testdata/7_3_0/ws/fdbbr/"
	tdFdbVx730   = "testdata/7_3_0/ws/fdbvx/"
)

// brFdbHdr is the 16-byte nlmsghdr plus the 12-byte ndmsg a request starts
// with.
const brFdbHdr = NlMsgHdrSizeCst + NdMsgSizeCst

// brFdbAttrs walks a built request's attributes after the ndmsg, keeping
// each type (with NLA_F_NESTED cleared) and payload in wire order.
func brFdbAttrs(t testing.TB, req []byte) (types []uint16, vals [][]byte) {
	t.Helper()
	if len(req) < brFdbHdr {
		t.Fatalf("request of %d bytes", len(req))
	}
	if err := WalkRTAttrsRaw(req[brFdbHdr:], func(typ uint16, v []byte) {
		types = append(types, typ&^unix.NLA_F_NESTED)
		vals = append(vals, append([]byte(nil), v...))
	}); err != nil {
		t.Fatalf("walk: %v", err)
	}
	return types, vals
}

func TestBrFdbWriteEncode(t *testing.T) {
	mac := [6]byte{2, 0, 0, 0, 0, 1}
	const createExcl = unix.NLM_F_CREATE | unix.NLM_F_EXCL
	type want struct {
		err       error
		nlFlags   uint16
		types     []uint16
		length    int
		portBytes []byte
		dstLen    int
	}
	tests := []struct {
		description string
		modify      *BrFdbModify
		flush       *BrFdbFlush
		msgType     uint16
		nlFlags     uint16
		expected    want
	}{
		// Positive.
		{
			description: "positive: a static add on a port, LLADDR then VLAN",
			modify:      &BrFdbModify{State: 0x42, Flags: unix.NTF_MASTER, Ifindex: 3, LLAddr: mac, Vlan: 10, HasVlan: true},
			msgType:     unix.RTM_NEWNEIGH, nlFlags: createExcl,
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | createExcl,
				types: []uint16{unix.NDA_LLADDR, unix.NDA_VLAN}, length: brFdbHdr + 12 + 8},
		},
		{
			description: "positive: a vxlan entry in the C's order, PORT big-endian",
			modify: &BrFdbModify{State: unix.NUD_NOARP | unix.NUD_PERMANENT, Flags: unix.NTF_SELF, Ifindex: 7, LLAddr: mac,
				Dst: bytes.Repeat([]byte{0x20}, 16), HasDst: true, Port: 4790, VNI: 100, HasVNI: true,
				SrcVNI: 200, HasSrcVNI: true, Via: 5},
			msgType: unix.RTM_NEWNEIGH, nlFlags: unix.NLM_F_CREATE | unix.NLM_F_APPEND,
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | unix.NLM_F_CREATE | unix.NLM_F_APPEND,
				types:     []uint16{unix.NDA_LLADDR, unix.NDA_DST, unix.NDA_PORT, unix.NDA_VNI, unix.NDA_SRC_VNI, unix.NDA_IFINDEX},
				portBytes: []byte{0x12, 0xb6}, dstLen: 16},
		},
		{
			description: "positive: the ext nest is last",
			modify:      &BrFdbModify{State: 0x42, Flags: unix.NTF_MASTER, Ifindex: 3, LLAddr: mac, Notify: 3, HasNotify: true, NoRefresh: true},
			msgType:     unix.RTM_NEWNEIGH, nlFlags: unix.NLM_F_CREATE | unix.NLM_F_REPLACE,
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | unix.NLM_F_CREATE | unix.NLM_F_REPLACE,
				types: []uint16{unix.NDA_LLADDR, NdaFdbExtAttrs}, length: brFdbHdr + 12 + 4 + 8 + 4},
		},
		{
			description: "positive: a delete has no flags",
			modify:      &BrFdbModify{State: 0x82, Flags: unix.NTF_MASTER, Ifindex: 3, LLAddr: mac},
			msgType:     unix.RTM_DELNEIGH, nlFlags: 0,
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK, types: []uint16{unix.NDA_LLADDR}},
		},
		{
			description: "positive: a flush in the C's order, masks last",
			flush: &BrFdbFlush{State: unix.NUD_NOARP, Flags: unix.NTF_MASTER, Ifindex: 2, Brport: 3, HasBrport: true,
				Vlan: 10, HasVlan: true, SrcVNI: 300, HasSrcVNI: true, NhID: 10, VNI: 200, HasVNI: true, Port: 4790,
				Dst: []byte{192, 0, 2, 1}, HasDst: true, FlagsMask: NtfSticky, StateMask: unix.NUD_NOARP | unix.NUD_PERMANENT},
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | unix.NLM_F_BULK,
				types: []uint16{unix.NDA_IFINDEX, unix.NDA_VLAN, unix.NDA_SRC_VNI, NdaNhID, unix.NDA_VNI, unix.NDA_PORT,
					unix.NDA_DST, NdaNdmFlagsMask, NdaNdmStateMask},
				portBytes: []byte{0x12, 0xb6}, dstLen: 4},
		},
		// Negative.
		{
			description: "negative: a link type is refused",
			modify:      &BrFdbModify{LLAddr: mac},
			msgType:     unix.RTM_NEWLINK, nlFlags: createExcl,
			expected: want{err: ErrBrFdbType},
		},
		{
			description: "negative: NEWNEIGH without CREATE is not a flag set do_fdb sends",
			modify:      &BrFdbModify{LLAddr: mac},
			msgType:     unix.RTM_NEWNEIGH, nlFlags: 0,
			expected: want{err: ErrBrFdbType},
		},
		{
			description: "negative: DELNEIGH with flags is refused (the flush builder owns BULK)",
			modify:      &BrFdbModify{LLAddr: mac},
			msgType:     unix.RTM_DELNEIGH, nlFlags: unix.NLM_F_BULK,
			expected: want{err: ErrBrFdbType},
		},
		// Boundary.
		{
			description: "boundary: the widest modify fits the 256-byte buffer",
			modify: &BrFdbModify{State: 0x42, Flags: unix.NTF_SELF, Ifindex: 7, LLAddr: mac, Dst: make([]byte, 16), HasDst: true,
				Vlan: 4094, HasVlan: true, NhID: 1, Port: 65535, VNI: 16777215, HasVNI: true, SrcVNI: 1, HasSrcVNI: true,
				Via: 9, Notify: 3, HasNotify: true, NoRefresh: true},
			msgType: unix.RTM_NEWNEIGH, nlFlags: createExcl,
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | createExcl,
				types: []uint16{unix.NDA_LLADDR, unix.NDA_DST, unix.NDA_VLAN, NdaNhID, unix.NDA_PORT, unix.NDA_VNI,
					unix.NDA_SRC_VNI, unix.NDA_IFINDEX, NdaFdbExtAttrs},
				length: brFdbHdr + 12 + 20 + 8 + 8 + 8 + 8 + 8 + 8 + 16, dstLen: 16, portBytes: []byte{0xff, 0xff}},
		},
		{
			description: "boundary: an empty DST is a 4-byte NDA_DST (B121)",
			modify:      &BrFdbModify{State: 0x82, Flags: unix.NTF_SELF, Ifindex: 7, LLAddr: mac, HasDst: true},
			msgType:     unix.RTM_NEWNEIGH, nlFlags: createExcl,
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | createExcl,
				types: []uint16{unix.NDA_LLADDR, unix.NDA_DST}, length: brFdbHdr + 12 + 4},
		},
		// Corner.
		{
			description: "corner: NhID, Port and Via of 0 are not sent; VNI 0 with its bit is",
			modify:      &BrFdbModify{State: 0x82, Flags: unix.NTF_SELF, Ifindex: 7, LLAddr: mac, HasVNI: true},
			msgType:     unix.RTM_NEWNEIGH, nlFlags: createExcl,
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | createExcl,
				types: []uint16{unix.NDA_LLADDR, unix.NDA_VNI}},
		},
		{
			description: "corner: a flush with no filters is the header and ndmsg alone",
			flush:       &BrFdbFlush{Flags: unix.NTF_SELF, Ifindex: 2},
			expected:    want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | unix.NLM_F_BULK, length: brFdbHdr},
		},
		{
			description: "corner: inactive alone is a nest holding notify 2",
			modify:      &BrFdbModify{State: 0x42, Flags: unix.NTF_MASTER, Ifindex: 3, LLAddr: mac, Notify: 2, HasNotify: true},
			msgType:     unix.RTM_NEWNEIGH, nlFlags: createExcl,
			expected: want{nlFlags: unix.NLM_F_REQUEST | unix.NLM_F_ACK | createExcl,
				types: []uint16{unix.NDA_LLADDR, NdaFdbExtAttrs}, length: brFdbHdr + 12 + 4 + 8},
		},
	}
	for i := range tests {
		tc := &tests[i]
		t.Run(tc.description, func(t *testing.T) {
			var req []byte
			var err error
			if tc.flush != nil {
				req, err = BuildBrFdbFlushWriteRequest(tc.flush, 9)
			} else {
				req, err = BuildBrFdbWriteRequest(tc.modify, tc.msgType, tc.nlFlags, 9)
			}
			if !errors.Is(err, tc.expected.err) {
				t.Fatalf("err %v, want %v", err, tc.expected.err)
			}
			if err != nil {
				if req != nil {
					t.Errorf("built %d bytes on error", len(req))
				}
				return
			}
			if got := binary.LittleEndian.Uint16(req[6:8]); got != tc.expected.nlFlags {
				t.Errorf("nlmsg flags %#x, want %#x", got, tc.expected.nlFlags)
			}
			if got := int(binary.LittleEndian.Uint32(req[0:4])); got != len(req) {
				t.Errorf("nlmsg_len %d, len %d", got, len(req))
			}
			if tc.expected.length != 0 && len(req) != tc.expected.length {
				t.Errorf("length %d, want %d", len(req), tc.expected.length)
			}
			if len(req) > NlMsgHdrSizeCst+NdMsgSizeCst+BrFdbWriteBufCst {
				t.Errorf("length %d past the C's buffer", len(req))
			}
			types, vals := brFdbAttrs(t, req)
			if !equalU16s(types, tc.expected.types) {
				t.Errorf("attribute order %v, want %v", types, tc.expected.types)
			}
			for i, typ := range types {
				switch typ {
				case unix.NDA_PORT:
					if !bytes.Equal(vals[i], tc.expected.portBytes) {
						t.Errorf("PORT % x, want % x", vals[i], tc.expected.portBytes)
					}
				case unix.NDA_DST:
					if len(vals[i]) != tc.expected.dstLen {
						t.Errorf("DST of %d bytes, want %d", len(vals[i]), tc.expected.dstLen)
					}
				}
			}
			// ParseNeigh is the decode oracle: the header and every field
			// it models come back as built.
			ni, perr := ParseNeigh(req[NlMsgHdrSizeCst:])
			if perr != nil {
				t.Fatalf("ParseNeigh: %v", perr)
			}
			if m := tc.modify; m != nil {
				if ni.Family != unix.AF_BRIDGE || ni.Ifindex != m.Ifindex || ni.State != m.State || ni.Flags != m.Flags ||
					!bytes.Equal(ni.LLAddr, m.LLAddr[:]) || ni.HasVlan != m.HasVlan || ni.Vlan != m.Vlan ||
					ni.Port != m.Port || ni.HasVni != m.HasVNI || ni.Vni != m.VNI || ni.HasSrcVni != m.HasSrcVNI ||
					ni.SrcVni != m.SrcVNI || ni.Via != m.Via || ni.NhID != m.NhID ||
					ni.HasFdbNotify != m.HasNotify || ni.FdbNotify != m.Notify || ni.FdbDontRefresh != m.NoRefresh {
					t.Errorf("ParseNeigh %+v differs from %+v", ni, *m)
				}
			}
		})
	}
}

func equalU16s(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// brFdbWrites are the RTM_NEWNEIGH and RTM_DELNEIGH requests in a capture,
// each a whole message, in order.
func brFdbWrites(t testing.TB, path string) [][]byte {
	t.Helper()
	var out [][]byte
	for _, m := range pcapNlMsgs(t, path) {
		switch m.h.Type {
		case unix.RTM_NEWNEIGH, unix.RTM_DELNEIGH:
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

// brFdbIsFlush reports whether a request is fdb_flush's: RTM_DELNEIGH with
// NLM_F_BULK. The type decides, as NLM_F_BULK is NLM_F_EXCL's bit (0x200),
// which every `fdb add` carries.
func brFdbIsFlush(typ, flags uint16) bool {
	return typ == unix.RTM_DELNEIGH && flags&unix.NLM_F_BULK != 0
}

// brFdbRebuild decodes a captured fdb write, with ParseNeigh for the fields
// it models and a raw walk for presence and the flush masks, and rebuilds
// it with the builder fdb_modify or fdb_flush would use.
func brFdbRebuild(t testing.TB, req []byte) []byte {
	t.Helper()
	ni, err := ParseNeigh(req[NlMsgHdrSizeCst:])
	if err != nil {
		t.Fatalf("ParseNeigh: %v", err)
	}
	types, vals := brFdbAttrs(t, req)
	has := map[uint16][]byte{}
	for i, typ := range types {
		has[typ] = vals[i]
	}
	_, hasDst := has[unix.NDA_DST]
	typ := binary.LittleEndian.Uint16(req[4:6])
	flags := binary.LittleEndian.Uint16(req[6:8])
	if brFdbIsFlush(typ, flags) {
		f := BrFdbFlush{State: ni.State, Flags: ni.Flags, Ifindex: ni.Ifindex,
			Brport: ni.Via, HasBrport: ni.HasVia, Vlan: ni.Vlan, HasVlan: ni.HasVlan,
			SrcVNI: ni.SrcVni, HasSrcVNI: ni.HasSrcVni, NhID: ni.NhID, VNI: ni.Vni, HasVNI: ni.HasVni,
			Port: ni.Port, Dst: ni.Dst, HasDst: hasDst}
		if v, ok := has[NdaNdmFlagsMask]; ok && len(v) == 1 {
			f.FlagsMask = v[0]
		}
		if v, ok := has[NdaNdmStateMask]; ok && len(v) == 2 {
			f.StateMask = binary.LittleEndian.Uint16(v)
		}
		got, err := BuildBrFdbFlushWriteRequest(&f, 0)
		if err != nil {
			t.Fatalf("rebuild flush: %v", err)
		}
		return got
	}
	m := BrFdbModify{State: ni.State, Flags: ni.Flags, Ifindex: ni.Ifindex, Dst: ni.Dst, HasDst: hasDst,
		Vlan: ni.Vlan, HasVlan: ni.HasVlan, NhID: ni.NhID, Port: ni.Port, VNI: ni.Vni, HasVNI: ni.HasVni,
		SrcVNI: ni.SrcVni, HasSrcVNI: ni.HasSrcVni, Via: ni.Via,
		Notify: ni.FdbNotify, HasNotify: ni.HasFdbNotify, NoRefresh: ni.FdbDontRefresh}
	copy(m.LLAddr[:], ni.LLAddr)
	got, err := BuildBrFdbWriteRequest(&m, typ, flags&^(unix.NLM_F_REQUEST|unix.NLM_F_ACK), 0)
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	return got
}

// brFdbReadbackExempt are accepted single writes whose readback does not
// show what was sent, each for the kernel reason the doc gives.
var brFdbReadbackExempt = map[string]string{
	"ec-072": "K62: the DST lacks the remote's port, so the delete matches nothing and acks",
	"ec-074": "K62: no such remote, acked",
	"ec-073": "the zero MAC keeps its other remote, 192.0.2.1",
	"ec-071": "K63: a REPLACE on the nexthop entry is a no-op",
	"ec-023": "K56: d1's own MAC moves to d2 on vid 10; the vid-0 local entry stays on d1",
}

// brFdbReadbackEntries are the fdb entries of a readback capture.
func brFdbReadbackEntries(t testing.TB, path string) []NeighInfo {
	t.Helper()
	var out []NeighInfo
	for _, m := range pcapNlMsgs(t, path) {
		if m.h.Type != unix.RTM_NEWNEIGH || len(m.body) < NdMsgSizeCst || m.body[0] != unix.AF_BRIDGE {
			continue
		}
		if ni, err := ParseNeigh(m.body); err == nil {
			out = append(out, ni)
		}
	}
	return out
}

// brFdbHasEntry reports whether entries hold the request's MAC on its
// device, in its VLAN when it sent one to a bridge, at its DST when it
// sent one to a vxlan. The bridge ignores DST (B121), and vxlan ignores
// VLAN (K64).
func brFdbHasEntry(entries []NeighInfo, req *NeighInfo, vxlan bool) bool {
	for i := range entries {
		e := &entries[i]
		if !bytes.Equal(e.LLAddr, req.LLAddr) || e.Ifindex != req.Ifindex {
			continue
		}
		if req.HasVlan && !vxlan && (!e.HasVlan || e.Vlan != req.Vlan) {
			continue
		}
		if vxlan && len(req.Dst) > 0 && !bytes.Equal(e.Dst, req.Dst) {
			continue
		}
		return true
	}
	return false
}

// TestWsBrFdbWrite is the O2-O4 oracle for ws/brfdbwrite, and the O3 one
// for 7_3_0's fdbbr and fdbvx: every captured fdb write decodes and its
// builder rebuilds it byte for byte; bridge's own refusals send no write;
// each accepted single add, append or replace leaves its entry in the
// readback, and each delete removes it.
func TestWsBrFdbWrite(t *testing.T) {
	var rebuilt, readback int
	for _, td := range []string{tdBrFdbWrite, tdFdbBr730, tdFdbVx730} {
		ents, err := os.ReadDir(td)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			id := e.Name()
			dir := filepath.Join(td, id)
			row := wsLoadRow(t, dir)
			reqs := brFdbWrites(t, filepath.Join(dir, "ip.pcap"))
			batch := row.Axes["batch"] != "" || strings.Contains(row.Cmd, "-batch")
			t.Run(filepath.Base(td)+"/"+id, func(t *testing.T) {
				for _, req := range reqs {
					if got := brFdbRebuild(t, req); !brSameRequest(got, req) {
						t.Errorf("rebuilt\n got  %x\n want %x", got, req)
					}
					rebuilt++
				}
				if td != tdBrFdbWrite || batch {
					return
				}
				switch {
				case row.Expect.RefusedBy == wsRefusedAckFail && len(reqs) != 0:
					t.Errorf("refused by bridge, yet %d writes sent", len(reqs))
				case row.Expect.RefusedBy == wsRefusedKernel && row.Expect.Errno != "ENODEV" && len(reqs) != 1:
					t.Errorf("refused by the kernel after %d writes, want 1", len(reqs))
				case row.Expect.RefusedBy == wsRefusedKernel && row.Expect.Errno == "ENODEV" && len(reqs) != 0:
					t.Errorf("the device lookup sent %d writes, want 0", len(reqs))
				case row.Expect.RefusedBy == wsRefusedNone && len(reqs) != 1:
					t.Errorf("accepted with %d writes, want 1", len(reqs))
				}
				if row.Expect.RefusedBy != wsRefusedNone || len(reqs) != 1 || brFdbReadbackExempt[id] != "" {
					return
				}
				if brFdbIsFlush(binary.LittleEndian.Uint16(reqs[0][4:6]), binary.LittleEndian.Uint16(reqs[0][6:8])) {
					return // flushes: their readbacks are B115-B118's evidence, read in the doc
				}
				ni, _ := ParseNeigh(reqs[0][NlMsgHdrSizeCst:])
				entries := brFdbReadbackEntries(t, filepath.Join(dir, "netlink_route_fdb.pcap"))
				vxlan := strings.Contains(row.Cmd, " dev vx0") && !strings.Contains(row.Cmd, " master")
				present := brFdbHasEntry(entries, &ni, vxlan)
				isDel := binary.LittleEndian.Uint16(reqs[0][4:6]) == unix.RTM_DELNEIGH
				if isDel == present {
					t.Errorf("readback: entry present=%v after %q", present, row.Cmd)
				}
				readback++
			})
		}
	}
	// Every fdb write in brfdbwrite (single rows, kernel refusals that
	// send, and batches) and in 7_3_0's fdbbr and fdbvx; the readbacks are
	// brfdbwrite's accepted single adds, appends, replaces and deletes, less
	// the flushes and brFdbReadbackExempt.
	if rebuilt != 392 || readback != 88 {
		t.Errorf("%d requests rebuilt, %d readbacks checked; want 392 and 88", rebuilt, readback)
	}
}

func BenchmarkBuildBrFdbWriteRequest(b *testing.B) {
	m := &BrFdbModify{State: 0x42, Flags: unix.NTF_SELF, Ifindex: 7, LLAddr: [6]byte{2, 0, 0, 0, 0, 1},
		Dst: []byte{192, 0, 2, 5}, HasDst: true, Port: 4790, VNI: 200, HasVNI: true, Via: 5}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildBrFdbWriteRequest(m, unix.RTM_NEWNEIGH, unix.NLM_F_CREATE|unix.NLM_F_EXCL, 1); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuildBrFdbFlushWriteRequest(b *testing.B) {
	f := &BrFdbFlush{State: unix.NUD_NOARP, Flags: unix.NTF_MASTER, Ifindex: 2, Brport: 3, HasBrport: true,
		Vlan: 10, HasVlan: true, StateMask: unix.NUD_NOARP | unix.NUD_PERMANENT}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildBrFdbFlushWriteRequest(f, 1); err != nil {
			b.Fatal(err)
		}
	}
}
