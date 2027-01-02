// tools/nfsreplay/rpc_test.go
package main

import (
	"bytes"
	"testing"
)

func TestParseRPC(t *testing.T) {
	x := xid()
	call := callHeader(x, 100003, 3, 1, []byte("args"))
	badVersion := append([]byte(nil), call...)
	badVersion[8], badVersion[11] = 3, 0
	badType := join(u32(x), u32(7), fh(16, 0))
	tests := []struct {
		name    string
		msg     []byte
		want    rpcMsg
		wantErr bool
	}{
		{"call", call, rpcMsg{xid: x, call: true, prog: 100003, vers: 3, proc: 1, args: []byte("args"), argsOff: 64}, false},
		{"reply accepted", replyHeader(x, u32(2)), rpcMsg{xid: x, replyStat: 0, acceptStat: 0}, false},
		{"reply with a verifier", join(u32(x), u32(1), u32(0), u32(6), u32(8), fh(8, 0), u32(5)), rpcMsg{xid: x, replyStat: 0, acceptStat: 5}, false},
		{"reply denied", deniedReply(x), rpcMsg{xid: x, replyStat: 1}, false},
		{"shorter than a header", call[:20], rpcMsg{}, true},
		{"message type", badType, rpcMsg{}, true},
		{"rpc version", badVersion, rpcMsg{}, true},
		{"call header ends early", call[:24+8+4], rpcMsg{}, true},
		{"huge opaque", join(call[:28], u32(1<<20)), rpcMsg{}, true},
		{"reply header ends early", join(u32(x), u32(1), u32(0), u32(6)), rpcMsg{}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, err := parseRPC(tc.msg)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("no error, parsed %+v", m)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if m.xid != tc.want.xid || m.call != tc.want.call || m.prog != tc.want.prog || m.vers != tc.want.vers ||
				m.proc != tc.want.proc || m.argsOff != tc.want.argsOff || m.replyStat != tc.want.replyStat ||
				m.acceptStat != tc.want.acceptStat || !bytes.Equal(m.args, tc.want.args) {
				t.Fatalf("parsed %+v, want %+v", m, tc.want)
			}
		})
	}
}

func TestStatusFirst(t *testing.T) {
	tests := []struct {
		name     string
		prog     uint32
		proc     uint32
		expected bool
	}{
		{"NFS procedure", progNFS, 1, true},
		{"NFS NULL", progNFS, 0, false},
		{"mountd procedure", progMountd, 1, true},
		{"NLM procedure", progNLM, 2, true},
		{"statd procedure", progStatd, 2, true},
		{"portmapper", progPortmap, 3, false},
		{"callback", 0x40000000, 1, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := statusFirst(tc.prog, tc.proc); got != tc.expected {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestRPCRecords(t *testing.T) {
	first, second := []byte("aaaa"), []byte("bbbbbb")
	tests := []struct {
		name     string
		data     []byte
		expected []recordRange
		wantErr  bool
	}{
		{"empty", nil, nil, false},
		{"one", framed(first), []recordRange{{4, 8}}, false},
		{"two", join(framed(first), framed(second)), []recordRange{{4, 8}, {12, 18}}, false},
		{"two fragments", join(u32(4), first, u32(0x80000000|6), second), nil, true},
		{"three fragments", join(u32(1), first[:1], u32(2), first[1:3], u32(0x80000002), first[3:]), nil, true},
		{"header cut", framed(first)[:2], nil, true},
		{"body cut", framed(first)[:7], nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rpcRecords(tc.data)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("no error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != len(tc.expected) {
				t.Fatalf("got %v, want %v", got, tc.expected)
			}
			for i := range got {
				if got[i] != tc.expected[i] {
					t.Fatalf("got %v, want %v", got, tc.expected)
				}
			}
		})
	}
}

func TestMatchKeys(t *testing.T) {
	handleA, handleB := fh(32, 0xaa), fh(32, 0xbb)
	short := []byte{1, 2}
	tests := []struct {
		name     string
		prog     uint32
		vers     uint32
		proc     uint32
		args     []byte
		other    []byte
		sameKey0 bool
		sameKey1 bool
	}{
		{"NULL has no object", progNFS, 3, 0, nil, nil, true, true},
		{"same GETATTR", progNFS, 3, 1, opaque(handleA), opaque(handleA), true, true},
		{"GETATTR with another bitmap", progNFS, 3, 1, opaque(handleA), join(opaque(handleA), u32(1)), false, true},
		{"GETATTR of another file", progNFS, 3, 1, opaque(handleA), opaque(handleB), false, false},
		{"READ at another offset", progNFS, 3, 6, join(opaque(handleA), u32(0)), join(opaque(handleA), u32(4096)), false, true},
		{"NLM lock, another owner", progNLM, 4, 2, join(opaque([]byte("cook")), opaque(handleA), u32(7)), join(opaque([]byte("cook")), opaque(handleA), u32(9)), false, true},
		{"NLM lock, another file", progNLM, 4, 2, join(opaque([]byte("cook")), opaque(handleA), u32(7)), join(opaque([]byte("cook")), opaque(handleB), u32(7)), false, false},
		{"NLM lock, another cookie", progNLM, 4, 2, join(opaque([]byte("cook")), opaque(handleA)), join(opaque([]byte("cake")), opaque(handleA)), false, true},
		{"GETPORT has no handle", progPortmap, 2, 3, u32(progNFS), u32(progMountd), false, false},
		{"COMPOUND, another sequence number", progNFS, 4, 1, compound(1, 5, handleA), compound(99, 5, handleA), true, true},
		{"COMPOUND of minor version 2, another client id", progNFS, 4, 1, compoundMinor(2, 1, 5, handleA), compoundMinor(2, 1, 6, handleA), false, true},
		{"COMPOUND of minor version 2, another file", progNFS, 4, 1, compoundMinor(2, 1, 5, handleA), compoundMinor(2, 1, 5, handleB), false, false},
		{"COMPOUND of minor version 2, another sequence number", progNFS, 4, 1, compoundMinor(2, 1, 5, handleA), compoundMinor(2, 99, 5, handleA), true, true},
		{"COMPOUND, another file", progNFS, 4, 1, compound(1, 5, handleA), compound(1, 5, handleB), false, false},
		{"COMPOUND, another slot", progNFS, 4, 1, compoundSlot(5, 0, handleA), compoundSlot(5, 3, handleA), true, true},
		{"COMPOUND on a slot, another file", progNFS, 4, 1, compoundSlot(5, 0, handleA), compoundSlot(5, 0, handleB), false, false},
		{"COMPOUND of SEQUENCE alone, another slot and count", progNFS, 4, 1, loneSequence(5, 0), loneSequence(6, 2), true, true},
		{"COMPOUND of SEQUENCE alone, another session", progNFS, 4, 1, loneSequence(5, 0), join(loneSequence(5, 0)[:4+12+8], sequence(8, 5, 0)[:16], u32(5), u32(0), u32(0), u32(0)), false, false},
		{"COMPOUND without SEQUENCE", progNFS, 4, 1, join(u32(0), u32(1), u32(1), u32(opPutfh), u32(32), handleA), join(u32(0), u32(1), u32(1), u32(opPutfh), u32(32), handleB), false, false},
		{"too short for a compound", progNFS, 4, 1, short, short, true, true},
		{"too short for a handle", progNFS, 3, 1, short, short, true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a0, a1 := matchKeys(tc.prog, tc.vers, tc.proc, tc.args)
			b0, b1 := matchKeys(tc.prog, tc.vers, tc.proc, tc.other)
			if (a0 == "") != (len(tc.args) == 0) {
				t.Fatalf("key0 %q for args %x", a0, tc.args)
			}
			if (a0 == b0) != tc.sameKey0 || (a1 == b1) != tc.sameKey1 {
				t.Fatalf("same key0 = %v, same key1 = %v; want %v, %v", a0 == b0, a1 == b1, tc.sameKey0, tc.sameKey1)
			}
			if !tc.sameKey0 && tc.sameKey1 && len(a1) > len(a0) {
				t.Fatalf("key1 of %d bytes is not shorter than key0 of %d", len(a1), len(a0))
			}
		})
	}
	t.Run("key0 clears the values of the boot in the owners", func(t *testing.T) {
		// the device number, the uniquifier and the creation time
		open := join([]byte("open id:"), u32(0x10), u32(0), u32(1), u32(0x6c1e7600), u32(0))
		other := join([]byte("open id:"), u32(0x13), u32(0), u32(1), u32(0x456d4600), u32(0))
		// the device number and the lock owner's id
		lock := join([]byte("lock id:"), u32(0x10), u32(0), u32(1))
		otherLock := join([]byte("lock id:"), u32(0x13), u32(0), u32(1))
		args := compoundMinor(1, 5, 0, join(open, lock, u32(7)))
		a0, _ := matchKeys(progNFS, 4, 1, args)
		b0, b1 := matchKeys(progNFS, 4, 1, compoundMinor(1, 5, 0, join(other, otherLock, u32(7))))
		if a0 != b0 || b1 == "" {
			t.Fatalf("same key0 = %v", a0 == b0)
		}
		// a lock owner's id is allocated per boot too
		c0, _ := matchKeys(progNFS, 4, 1, compoundMinor(1, 5, 0, join(open, join([]byte("lock id:"), u32(0x13), u32(0), u32(2)), u32(7))))
		if a0 != c0 {
			t.Fatal("key0 keeps a lock owner's values")
		}
		if bytes.Contains([]byte(a0), []byte("open id:\x00\x00\x00\x10")) {
			t.Fatal("key0 keeps the mount's device number")
		}
	})
	t.Run("key0 clears the sequence number", func(t *testing.T) {
		args := compound(1, 5, handleA)
		key0, _ := matchKeys(progNFS, 4, 1, args)
		off := sequenceOffset(t, args)
		if !bytes.Equal([]byte(key0[off:off+4]), []byte{0, 0, 0, 0}) || !bytes.Equal(args[off:off+4], u32(1)) {
			t.Fatalf("sequence number not cleared: key0 has %x, args have %x", key0[off:off+4], args[off:off+4])
		}
	})
}

// sequenceOffset is where SEQUENCE's sequence number sits in a compound's
// arguments.
func sequenceOffset(t *testing.T, args []byte) int {
	t.Helper()
	_, seqArgs, _, ok := compoundLayout(args)
	if !ok || seqArgs < 0 {
		t.Fatal("no SEQUENCE in the compound")
	}
	return seqArgs + 16
}

func TestAdaptReply(t *testing.T) {
	longTag := "a tag whose length is not a multiple of four"
	tests := []struct {
		name    string
		reply   []byte
		reqArgs []byte
		xid     uint32
		// patched: the reply is a successful compound answering a request
		// with SEQUENCE, so its sequence number is rewritten to the request's
		patched bool
	}{
		{"compound", compoundReply("tag", 7, 0), compound(42, 5, fh(32, 0xaa)), 0xdeadbeef, true},
		{"compound with a long tag", compoundReply(longTag, 7, 0), compound(42, 5, fh(32, 0xaa)), 1, true},
		{"plain reply", replyHeader(7, u32(0)), fh(32, 0xaa), 2, false},
		{"denied reply", deniedReply(7), compound(42, 5, fh(32, 0xaa)), 3, false},
		{"failed compound", compoundReply("tag", 7, 10008), compound(42, 5, fh(32, 0xaa)), 4, false},
		{"truncated reply", compoundReply("tag", 7, 0)[:30], compound(42, 5, fh(32, 0xaa)), 5, false},
		{"garbage", fh(64, 0xff), compound(42, 5, fh(32, 0xaa)), 6, false},
		{"request without SEQUENCE", compoundReply("tag", 7, 0), join(u32(0), u32(1), u32(0)), 7, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := adaptReply(tc.reply, tc.xid, tc.reqArgs)
			if !bytes.Equal(got[:4], u32(tc.xid)) {
				t.Fatalf("xid not patched: %x", got[:4])
			}
			// apart from the xid, whole XDR words may differ: one, the
			// sequence number, or none
			var changed []int
			for i := 4; i+4 <= len(got); i += 4 {
				if !bytes.Equal(got[i:i+4], tc.reply[i:i+4]) {
					changed = append(changed, i)
				}
			}
			if tc.patched && (len(changed) != 1 || !bytes.Equal(got[changed[0]:changed[0]+4], u32(42))) {
				t.Fatalf("words changed after the xid: %v (patched: %v)", changed, tc.patched)
			}
			if !tc.patched && len(changed) != 0 {
				t.Fatalf("words changed after the xid: %v", changed)
			}
		})
	}
}

func TestAdaptReplyPatchesSequenceNumber(t *testing.T) {
	tag := "a tag whose length is not a multiple of four"
	reply := compoundReply(tag, 7, 0)
	args := compound(42, 5, fh(32, 0xaa))
	// results: status, tag, number of results, SEQUENCE: opcode, status, session id, sequence number
	off := 24 + 4 + 4 + pad4(len(tag)) + 4 + 24
	got := adaptReply(reply, 1, args)
	if !bytes.Equal(got[off:off+4], u32(42)) || !bytes.Equal(reply[off:off+4], u32(7)) {
		t.Fatalf("sequence number %x at %d, want 42 (the reply had %x)", got[off:off+4], off, reply[off:off+4])
	}
}

// compoundReply is a successful COMPOUND4res of SEQUENCE, PUTFH and GETATTR,
// when status is 0; otherwise the compound failed and holds its status alone.
func compoundReply(tag string, sequenceID, status uint32) []byte {
	pad := make([]byte, pad4(len(tag))-len(tag))
	if status != 0 {
		return replyHeader(0, join(u32(status), u32(uint32(len(tag))), []byte(tag), pad, u32(0)))
	}
	// SEQUENCE4res: the status, the session id (16 bytes on the wire), the
	// sequence number, the slot, the highest slot, the target highest slot
	// and the status flags
	seq := join(u32(opSequence), u32(0), fh(16, 7), u32(sequenceID), u32(0), u32(0), u32(0), u32(0))
	res := join(u32(opPutfh), u32(0), u32(51), u32(0), fh(8, 0xff))
	results := join(u32(0), u32(uint32(len(tag))), []byte(tag), pad, u32(3), seq, res)
	return replyHeader(0, results)
}

func TestUnavailableReply(t *testing.T) {
	x := xid()
	m, err := parseRPC(unavailableReply(x))
	if err != nil || m.call || m.replyStat != 0 || m.acceptStat != 1 || m.xid != x {
		t.Fatalf("parsed %+v, err %v", m, err)
	}
	if state := acceptStates[m.acceptStat]; state != "prog_unavail" {
		t.Fatalf("state %q", state)
	}
}
