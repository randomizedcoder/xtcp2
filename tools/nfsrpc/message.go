package nfsrpc

import (
	"errors"
	"fmt"
)

// The constants of the RPC message header (RFC 5531 section 9), by the
// numbers the wire carries.
const (
	msgTypeCall  = 0
	msgTypeReply = 1

	// RPCVersion is the only RPC version the wire has.
	RPCVersion = 2

	// Authentication flavors (RFC 5531 section 8.2).
	AuthNone = 0
	AuthSys  = 1

	// reply_stat: whether the server accepted the call or denied it.
	Accepted = 0
	Denied   = 1

	// accept_stat, for an accepted call.
	Success      = 0
	ProgUnavail  = 1
	ProgMismatch = 2
	ProcUnavail  = 3
	GarbageArgs  = 4
	SystemErr    = 5

	// reject_stat, for a denied call.
	RPCMismatch = 0
	AuthError   = 1

	// auth_stat, for a denied call with an authentication error.
	AuthBadcred      = 1
	AuthRejectedCred = 2
	AuthBadverf      = 3
	AuthRejectedVerf = 4
	AuthTooweak      = 5
	AuthInvalidResp  = 7
	AuthFailed       = 8
)

// Credential is a call's authentication: its flavor and, for AUTH_SYS, the
// fields of RFC 1831 Appendix A's authsys_parms. The zero value is
// AUTH_NONE, which authenticates as nobody in particular.
type Credential struct {
	Flavor uint32
	// AUTH_SYS's fields.
	Stamp       uint32
	Machinename string
	UID, GID    uint32
	GIDs        []uint32
}

// Sys returns an AUTH_SYS credential.
func Sys(stamp uint32, machinename string, uid, gid uint32, gids ...uint32) Credential {
	return Credential{
		Flavor: AuthSys, Stamp: stamp, Machinename: machinename,
		UID: uid, GID: gid, GIDs: gids,
	}
}

// body returns the credential's body in the wire form of its flavor.
func (c Credential) body() []byte {
	if c.Flavor != AuthSys {
		return nil
	}
	b := make([]byte, 0, 20+len(c.Machinename)+4*len(c.GIDs))
	b = u32(b, c.Stamp)
	b = opaque(b, []byte(c.Machinename))
	b = u32(b, c.UID)
	b = u32(b, c.GID)
	b = u32(b, uint32(len(c.GIDs)))
	for _, g := range c.GIDs {
		b = u32(b, g)
	}
	return b
}

// Call is one RPC call before its XID: what it asks of the server, and the
// arguments in the program's own wire form.
type Call struct {
	Program, Version, Proc uint32
	Auth                   Credential
	Args                   []byte
}

// Marshal returns the call on the wire.
func (c Call) Marshal(xid uint32) []byte {
	return MarshalWire(xid, c.wire())
}

// u32 appends V to B as four bytes, most significant first.
func u32(b []byte, v uint32) []byte {
	return append(b, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

// be32 reads the word at B, most significant first.
func be32(b []byte) uint32 {
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

// opaque appends V to B as an XDR opaque<>: the length, the bytes and the
// padding to a multiple of four.
func opaque(b, v []byte) []byte {
	b = u32(b, uint32(len(v)))
	b = append(b, v...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// Reply is an RPC reply as far as its header says. It refers to the bytes
// it was parsed from. Exactly one of Accepted and Denied holds, with the
// fields that go with it.
type Reply struct {
	XID uint32
	// Accepted: the server took the call. AcceptStat says whether it ran
	// the procedure: Results holds the results when it did, and Low and
	// High are the versions it has when it does not have the one asked
	// for.
	Accepted   bool
	AcceptStat uint32
	Results    []byte
	Low, High  uint32
	// Denied: the server refused the call. RejectStat is RPCMismatch,
	// with Low and High the RPC versions it speaks, or AuthError, with
	// AuthStat saying why the credential or verifier was refused.
	Denied     bool
	RejectStat uint32
	AuthStat   uint32
}

// ErrMessage is a malformed message: one too short for what it says it
// is, or one that says something other than a reply.
var ErrMessage = errors.New("malformed RPC message")

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMessage, fmt.Sprintf(format, args...))
}

// ParseReply reads a reply from B. A reply that says more than its header
// explains is malformed too: the kernel's nfsd ends an error reply where
// its last field ends.
func ParseReply(b []byte) (Reply, error) {
	r := Reply{}
	if len(b) < 12 {
		return r, malformed("%d bytes, a reply starts with 12", len(b))
	}
	r.XID = be32(b)
	if mt := be32(b[4:]); mt != msgTypeReply {
		return r, malformed("message type %d, a reply's is %d", mt, msgTypeReply)
	}
	var err error
	switch stat := be32(b[8:]); stat {
	case Accepted:
		r.Accepted = true
		err = r.parseAccepted(b[12:])
	case Denied:
		r.Denied = true
		err = r.parseDenied(b[12:])
	default:
		err = malformed("reply_stat %d", stat)
	}
	return r, err
}

// parseAccepted reads an accepted reply from P, which starts at the
// verifier.
func (r *Reply) parseAccepted(p []byte) error {
	n, ok := skipVerf(p)
	if !ok {
		return malformed("%d bytes of a verifier, which runs past the reply", len(p))
	}
	p = p[n:]
	if len(p) < 4 {
		return malformed("%d bytes after the verifier, an accept_stat is 4", len(p))
	}
	r.AcceptStat = be32(p)
	p = p[4:]
	switch r.AcceptStat {
	case Success:
		r.Results = p
		return nil
	case ProgMismatch:
		if len(p) != 8 {
			return malformed("%d bytes after a program mismatch, which carries two versions", len(p))
		}
		r.Low, r.High = be32(p), be32(p[4:])
		return nil
	default:
		if len(p) != 0 {
			return malformed("%d bytes follow accept_stat %d, which carries none", len(p), r.AcceptStat)
		}
		return nil
	}
}

// parseDenied reads a denied reply from P, which starts at reject_stat.
func (r *Reply) parseDenied(p []byte) error {
	if len(p) < 4 {
		return malformed("%d bytes of a denied reply, which carries a reject_stat", len(p))
	}
	r.RejectStat = be32(p)
	p = p[4:]
	switch r.RejectStat {
	case RPCMismatch:
		if len(p) != 8 {
			return malformed("%d bytes after an RPC mismatch, which carries two versions", len(p))
		}
		r.Low, r.High = be32(p), be32(p[4:])
		return nil
	case AuthError:
		if len(p) != 4 {
			return malformed("%d bytes after an authentication error, which carries an auth_stat", len(p))
		}
		r.AuthStat = be32(p)
		return nil
	default:
		return malformed("reject_stat %d", r.RejectStat)
	}
}

// skipVerf returns the length of the verifier at P — its flavor, its
// length, and its body padded to a multiple of four — and false when it
// runs past the reply.
func skipVerf(p []byte) (int, bool) {
	if len(p) < 8 {
		return 0, false
	}
	n := uint64(be32(p[4:8]))
	if n > uint64(len(p)-8) {
		return 0, false
	}
	padded := int(n)
	if rem := padded % 4; rem != 0 {
		padded += 4 - rem
	}
	return 8 + padded, true
}

// WireCall is a call as the wire has it: what it asks, its credential's
// flavor and body, and its arguments.
type WireCall struct {
	Program, Version, Proc uint32
	Flavor                 uint32
	Credential             []byte
	Args                   []byte
}

// wire is the call as the wire has it.
func (c Call) wire() WireCall {
	return WireCall{c.Program, c.Version, c.Proc, c.Auth.Flavor, c.Auth.body(), c.Args}
}

// MarshalWire returns the call on the wire as CALL, with the XID and a
// verifier that authenticates nobody.
func MarshalWire(xid uint32, call WireCall) []byte {
	b := make([]byte, 0, 40+len(call.Credential)+len(call.Args))
	b = u32(b, xid)
	b = u32(b, msgTypeCall)
	b = u32(b, RPCVersion)
	b = u32(b, call.Program)
	b = u32(b, call.Version)
	b = u32(b, call.Proc)
	b = u32(b, call.Flavor)
	b = opaque(b, call.Credential)
	b = u32(b, AuthNone)
	b = u32(b, 0)
	return append(b, call.Args...)
}

// ParseCall reads a call from B: a message of the RPC version, with room
// for its credential and verifier. The verifier is skipped, not read: a
// call's is AUTH_NONE's, and anything else is left behind.
func ParseCall(b []byte) (xid uint32, call WireCall, err error) {
	if len(b) < 28 {
		return 0, WireCall{}, malformed("%d bytes, a call header is 28", len(b))
	}
	if mt := be32(b[4:]); mt != msgTypeCall {
		return 0, WireCall{}, malformed("message type %d, a call's is %d", mt, msgTypeCall)
	}
	if v := be32(b[8:]); v != RPCVersion {
		return 0, WireCall{}, malformed("RPC version %d, a call's is %d", v, RPCVersion)
	}
	xid = be32(b)
	call.Program, call.Version, call.Proc = be32(b[12:]), be32(b[16:]), be32(b[20:])
	call.Flavor = be32(b[24:])
	n, ok := skipVerf(b[24:])
	if !ok {
		return 0, WireCall{}, malformed("the credential runs past the call")
	}
	// the credential is its stated length; the padding is not part of it
	call.Credential = b[32 : 32+be32(b[28:32])]
	m, ok := skipVerf(b[24+n:])
	if !ok {
		return 0, WireCall{}, malformed("the verifier runs past the call")
	}
	call.Args = b[24+n+m:]
	return xid, call, nil
}

// Wire is the call as the wire has it: its credential by flavor and body.
func (c Call) Wire() WireCall {
	return c.wire()
}
