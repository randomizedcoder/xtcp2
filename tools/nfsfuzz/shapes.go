package main

import "github.com/randomizedcoder/xtcp2/tools/nfsrpc"

// The hand-crafted requests (docs/nfs/analysis-plan.md, N6-T02): each is
// malformed in one way a server has to refuse, or is the sound request the
// malformed ones differ from, and each is named by that way. The class and
// status of nfsd's answer to each is part of the shape: the kernel's
// answers, as the first run against the fuzz kernel recorded them, kept
// here as the reference every later run is checked against.

// The NFS program, the procedures, the operations and the statuses the
// shapes use.
const (
	progNFS = 100003

	// NFSv3 procedures (RFC 1813 section 3), by number.
	procNull    = 0
	procGetattr = 1
	procLookup  = 3

	// NFSv4: COMPOUND is procedure 1 (RFC 5662 section 15), and its
	// operations are by number.
	procCompound = 1
	opPutfh      = 22
	opGetattr    = 9

	// NFSv3's file handle is opaque<>, of at most 64 bytes (RFC 1813
	// section 2.4).
	fh3Size = 64

	// NFSv3 statuses (RFC 1813 section 2.6).
	nfs3errBadHandle = 10001
	// NFSv4.1 statuses, by RFC 5662 section 16.2.3's nfsstat4; RFC 5661
	// section 15.1 says what each means.
	nfs4errMinorVersMismatch = 10021
	nfs4errOpIllegal         = 10044
	nfs4errOpNotInSession    = 10071
)

// shape is one hand-crafted request, and the class and NFS status of
// nfsd's answer to it.
type shape struct {
	name       string
	call       nfsrpc.WireCall
	want       class
	wantStatus uint32
}

// request is an NFS call of VERSION's procedure PROC with ARGS, as root
// of the machine named fuzz under AUTH_SYS: what the guest's export admits.
func request(version, proc uint32, args []byte) nfsrpc.WireCall {
	return nfsrpc.Call{
		Program: progNFS, Version: version, Proc: proc,
		Auth: nfsrpc.Sys(0, "fuzz", 0, 0),
		Args: args,
	}.Wire()
}

// shapes are the hand-crafted requests, each named by the way it is
// malformed, and what nfsd answered it.
var shapes = []shape{
	{
		name: "v3-null",
		call: request(3, procNull, nil),
		want: okNFS,
	},
	{
		// NFSv3's handle is an opaque<> the server issues: four bytes
		// are not one of this server's, and the procedure answers
		// NFS3ERR_BADHANDLE
		name:       "v3-getattr-short-handle",
		call:       request(3, procGetattr, opaque(fh(4, 0x11))),
		want:       errorNFS,
		wantStatus: nfs3errBadHandle,
	},
	{
		// no arguments where the procedure's take a handle: the RPC
		// layer cannot decode them
		name: "v3-getattr-no-args",
		call: request(3, procGetattr, nil),
		want: garbage,
	},
	{
		// the handle's length says 64, and eight bytes follow
		name: "v3-getattr-handle-past-end",
		call: request(3, procGetattr, join(u32(fh3Size), fh(8, 0x11))),
		want: garbage,
	},
	{
		// the name's length says 32, and eight bytes follow
		name: "v3-lookup-name-past-end",
		call: request(3, procLookup, join(opaque(fh(fh3Size, 0x11)), u32(32), fh(8, 0x22))),
		want: garbage,
	},
	{
		name: "v3-proc-unknown",
		call: request(3, 255, nil),
		want: unavailable,
	},
	{
		name: "v3-version-unknown",
		call: request(99, procNull, nil),
		want: unavailable,
	},
	{
		name: "v4-null",
		call: request(4, procNull, nil),
		want: okNFS,
	},
	{
		// the count of operations says none: a COMPOUND of zero
		// operations is one the protocol contemplates (RFC 5661
		// section 16.2.4), and it answers NFS4_OK
		name: "v4-compound-empty",
		call: request(4, procCompound, compound(1, 0, nil)),
		want: okNFS,
	},
	{
		// the count says one operation, and its opcode is not one:
		// NFS4ERR_OP_ILLEGAL
		name:       "v4-compound-op-unknown",
		call:       request(4, procCompound, compound(1, 1, [][]byte{u32(0xffffffff)})),
		want:       errorNFS,
		wantStatus: nfs4errOpIllegal,
	},
	{
		// the count says five operations, and the bytes hold one
		name: "v4-compound-ops-past-end",
		call: request(4, procCompound, compound(1, 5, [][]byte{putfh(16, 0x33)})),
		want: garbage,
	},
	{
		// minor version 1 begins every compound with SEQUENCE, and this
		// begins with PUTFH: the operations need a session, and the
		// answer is NFS4ERR_OP_NOT_IN_SESSION (RFC 5661
		// section 15.1.3.5)
		name:       "v4-compound-without-sequence",
		call:       request(4, procCompound, compound(1, 2, [][]byte{putfh(16, 0x33), getattr()})),
		want:       errorNFS,
		wantStatus: nfs4errOpNotInSession,
	},
	{
		name:       "v4-compound-minor-version-unknown",
		call:       request(4, procCompound, compound(9, 1, [][]byte{putfh(16, 0x33)})),
		want:       errorNFS,
		wantStatus: nfs4errMinorVersMismatch,
	},
}

// u32 is V, most significant byte first.
func u32(v uint32) []byte {
	return []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
}

// fh is N bytes of FILL: a file handle's shape without a file behind it.
func fh(n int, fill byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = fill
	}
	return b
}

// join concatenates its parts.
func join(parts ...[]byte) []byte {
	var b []byte
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

// opaque is B as an XDR opaque<>: the length, the bytes, and the padding.
func opaque(b []byte) []byte {
	out := u32(uint32(len(b)))
	out = append(out, b...)
	for len(out)%4 != 0 {
		out = append(out, 0)
	}
	return out
}

// compound is a COMPOUND4args of minor version MINOR: an empty tag, the
// minor version, a count of COUNT operations, and the operations OPS.
func compound(minor, count uint32, ops [][]byte) []byte {
	out := join(u32(0), u32(minor), u32(count))
	for _, op := range ops {
		out = append(out, op...)
	}
	return out
}

// putfh is a PUTFH of N bytes of FILL.
func putfh(n int, fill byte) []byte {
	return join(u32(opPutfh), opaque(fh(n, fill)))
}

// getattr is a GETATTR of no attributes.
func getattr() []byte {
	return join(u32(opGetattr), u32(0))
}
