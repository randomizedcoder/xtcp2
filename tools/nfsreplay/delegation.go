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

const (
	opGetDirDelegation = 46
	// dirDelegationLen is GET_DIR_DELEGATION's opcode and arguments: a
	// boolean, a bitmap, two times and two bitmaps
	dirDelegationLen = 4 + 4 + 8 + 12 + 12 + 8 + 8
)

// dirDelegationAt is where GET_DIR_DELEGATION sits in ARGS when the compound
// is SEQUENCE, PUTFH, GET_DIR_DELEGATION: the request the client makes of a
// directory's attributes when it wants a delegation. -1 for any other.
func dirDelegationAt(args []byte) int {
	opsOff, seqArgs, minor, ok := compoundLayout(args)
	if !ok || seqArgs < 0 {
		return -1
	}
	p := opsOff + 4 + seqArgsLen(minor)
	handle, ok := handleAt(args, p)
	if !ok {
		return -1
	}
	g := p + 8 + pad4(len(handle))
	if g+dirDelegationLen > len(args) || be32(args[g:g+4]) != opGetDirDelegation {
		return -1
	}
	return g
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
	if len(raw) < pos+12 || be32(raw[pos:pos+4]) != opGetDirDelegation || be32(raw[pos+4:pos+12]) != 0 {
		return nil
	}
	start := pos
	// GET_DIR_DELEGATION4resok: the status, GDD4_OK, a verifier, the state
	// id, and three bitmaps
	pos += 8 + 4 + 8 + 16
	for range 3 {
		if len(raw) < pos+4 {
			return nil
		}
		n := int(be32(raw[pos : pos+4]))
		if n > 16 || len(raw) < pos+4+4*n {
			return nil
		}
		pos += 4 + 4*n
	}
	return raw[start:pos]
}

// withDirDelegation is REPLY, to a compound that asked for a directory
// delegation, with GRANT (a recorded one) as that operation's result, after
// PUTFH's. A reply that already has one is returned as it is; one with no
// result to give in place of it is nil.
func withDirDelegation(reply, grant []byte) []byte {
	if len(grant) == 0 || len(reply) < 32 || be32(reply[4:8]) != 1 || be32(reply[8:12]) != 0 {
		return nil
	}
	verf := int(be32(reply[16:20]))
	pos := 20 + pad4(verf)
	// the accept status, then the COMPOUND4res: its status, its tag
	if verf > 1<<16 || len(reply) < pos+16 || be32(reply[pos:pos+8]) != 0 {
		return nil
	}
	tag := int(be32(reply[pos+8 : pos+12]))
	if tag > 1<<16 {
		return nil
	}
	numops := pos + 12 + pad4(tag)
	// the results: SEQUENCE's, PUTFH's
	pos = numops + 4 + 44 + 8
	if len(reply) < pos+8 {
		return nil
	}
	switch be32(reply[pos : pos+4]) {
	case opGetDirDelegation:
		return reply
	case 9: // GETATTR
		n := be32(reply[numops : numops+4])
		if n == 0 || n == 1<<32-1 {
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
