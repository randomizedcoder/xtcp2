// tools/nfsreplay/delegation.go
//
// Directory delegations. The Linux client asks for one, in a directory's
// GETATTR, after it has changed the directory or done an ACCESS on it. The
// capture's client asked only where its workload led it to; another run of
// the same workload may ask elsewhere, as a compound the capture holds no
// record of. Such a request is answered as the compound without the request
// (a record there is), with a recorded grant inserted as its result: a
// refusal fails the whole GETATTR on the client, and a grant it can hold.

package main

const opGetDirDelegation = 46

// bitmapEnd skips an XDR bitmap4, including its word count.
func bitmapEnd(b []byte, pos int) (int, bool) {
	if pos+4 > len(b) {
		return 0, false
	}
	n := be32(b[pos:])
	pos += 4
	if uint64(n)*4 > uint64(len(b)-pos) {
		return 0, false
	}
	return pos + 4*int(n), true
}

// dirDelegation returns the byte range of GET_DIR_DELEGATION when the compound
// is SEQUENCE, PUTFH, GET_DIR_DELEGATION: the request the client makes of a
// directory's attributes when it wants a delegation.
func dirDelegation(args []byte) (start, end int, ok bool) {
	opsOff, seqArgs, minor, ok := compoundLayout(args)
	if !ok || seqArgs < 0 {
		return 0, 0, false
	}
	p := opsOff + 4 + seqArgsLen(minor)
	handle, ok := handleAt(args, p)
	if !ok || be32(args[p:]) != opPutfh {
		return 0, 0, false
	}
	g := p + 8 + pad4(len(handle))
	if g+8 > len(args) || be32(args[g:]) != opGetDirDelegation {
		return 0, 0, false
	}
	// Opcode, signal flag, notification bitmap, two nfstime4 delays,
	// then child and directory attribute bitmaps. All three can be empty.
	pos, ok := bitmapEnd(args, g+8)
	if !ok {
		return 0, 0, false
	}
	pos, ok = bitmapEnd(args, pos+24)
	if !ok {
		return 0, 0, false
	}
	end, ok = bitmapEnd(args, pos)
	return g, end, ok
}

// delegationResult is the granted GET_DIR_DELEGATION result of the reply to M,
// when M asked for one and the reply granted it.
func delegationResult(m *message) []byte {
	if m.reply == nil || m.reply.rpc.acceptStat != 0 || m.reply.rpc.resultsLen < 0 {
		return nil
	}
	raw, pos := m.reply.raw, m.reply.rpc.resultsOff
	if len(raw) < pos+8 || be32(raw[pos:pos+4]) != 0 {
		return nil
	}
	tag := int(be32(raw[pos+4 : pos+8]))
	if tag > 1<<16 {
		return nil
	}
	// the SEQUENCE result, then PUTFH's, then the delegation's
	pos += 8 + pad4(tag) + 4 + 44 + 8
	// the operation's status, then the delegation's own: GDD4_OK
	if len(raw) < pos+12 || be32(raw[pos:]) != opGetDirDelegation || be64(raw[pos+4:]) != 0 {
		return nil
	}
	start := pos
	// GET_DIR_DELEGATION4resok: the status, GDD4_OK, a verifier, the state
	// id, and three bitmaps
	pos += 8 + 4 + 8 + 16
	for range 3 {
		var ok bool
		pos, ok = bitmapEnd(raw, pos)
		if !ok {
			return nil
		}
	}
	return raw[start:pos]
}

// adaptDelegation inserts or removes a granted result when the recorded
// GETATTR and the live request differ by GET_DIR_DELEGATION.
func adaptDelegation(reply, grant []byte, want bool) []byte {
	if len(reply) < 32 || be32(reply[4:8]) != 1 || be32(reply[8:12]) != 0 {
		return nil
	}
	verf := int(be32(reply[16:20]))
	pos := 20 + pad4(verf)
	// the accept status, then the COMPOUND4res: its status, its tag
	if verf > 1<<16 || len(reply) < pos+16 || be32(reply[pos:]) != 0 {
		return nil
	}
	tag := int(be32(reply[pos+8 : pos+12]))
	if tag > 1<<16 {
		return nil
	}
	numops := pos + 12 + pad4(tag)
	// the results: SEQUENCE's, PUTFH's
	pos = numops + 4 + 44 + 8
	if len(reply) < pos+8 || be32(reply[numops+4:]) != opSequence || be32(reply[pos-8:]) != opPutfh {
		return nil
	}
	n := be32(reply[numops:])
	switch be32(reply[pos : pos+4]) {
	case opGetDirDelegation:
		if want {
			return reply
		}
		if n < 4 || len(grant) == 0 || pos+len(grant)+8 > len(reply) || be32(reply[pos+len(grant):]) != 9 {
			return nil
		}
		reply = append(reply[:pos], reply[pos+len(grant):]...)
		put32(reply[numops:], n-1)
		return reply
	case 9: // GETATTR
		if !want {
			return reply
		}
		if len(grant) == 0 || n < 3 || n == 1<<32-1 {
			return nil
		}
		out := append([]byte(nil), reply[:pos]...)
		out = append(out, grant...)
		out = append(out, reply[pos:]...)
		put32(out[numops:numops+4], n+1)
		return out
	}
	return nil
}
