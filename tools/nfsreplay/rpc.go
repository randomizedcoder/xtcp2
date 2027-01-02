// tools/nfsreplay/rpc.go
//
// The RPC messages in the streams: ONC RPC record marking on TCP, the call
// and reply headers, and the keys a request is matched to its recorded
// reply by.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// The RPC programs of an NFS mount.
const (
	progPortmap = 100000
	progNFS     = 100003
	progMountd  = 100005
	progNLM     = 100021
	progStatd   = 100024
)

// NFSv4.1 operations, as far as the keys need them.
const (
	opPutfh    = 22
	opSequence = 53
)

// RPCSEC_GSS: its credential flavor, its procedures and its services.
const (
	rpcGSS          = 6
	gssProcData     = 0
	gssSvcNone      = 1
	gssSvcIntegrity = 2
	gssSvcPrivacy   = 3
)

// How a message is protected by RPCSEC_GSS, which changes its layout: with
// the integrity service a length, the sequence number and a checksum
// surround the payload; with privacy the payload is encrypted.
const (
	wrappedIntegrity = "integrity"
	wrappedPrivacy   = "privacy"
)

// seqArgsLen is the length of SEQUENCE4args, the same in every minor
// version: the session id, which is a fixed 16 bytes on the wire with no
// length, and four words — the sequence number, the slot, the highest slot
// and cachethis (RFC 5661 section 18.46.1; RFC 8881 keeps it for minor
// version 2, and the kernel's encode_sequence writes the same). An earlier
// version of the replay, and its fixtures, had minor version 2 appending a
// client id and flags; no protocol or kernel does.
const seqArgsLen = 32

// rpcMsg is one RPC message, as far as the replay needs to read it.
type rpcMsg struct {
	xid  uint32
	call bool
	// calls: the program, version and procedure, and the arguments, which
	// begin after the credentials and the verifier.
	prog, vers, proc uint32
	args             []byte
	argsOff          int
	// replies: where the results begin, for an accepted reply, and their
	// length when bounded: 0 is to the end of the message, -1 is none,
	// as the payload is encrypted.
	resultsOff int
	resultsLen int
	// replies: 0 is accepted and 1 denied; an accepted reply carries a state.
	replyStat  uint32
	acceptStat uint32
	// wrapped names the RPCSEC_GSS protection of the payload, or is empty
	// for none: a call's from its credentials, a reply's from its call. With
	// the integrity service, args and the results are the clear payload.
	wrapped string
}

func be32(b []byte) uint32 { return binary.BigEndian.Uint32(b) }

func put32(b []byte, v uint32) { binary.BigEndian.PutUint32(b, v) }

// u32 is V, big-endian.
func u32(v uint32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, v)
	return b
}

func pad4(n int) int { return (n + 3) &^ 3 }

// parseRPC reads a call or a reply header. For a call, args is everything
// after the verifier.
func parseRPC(b []byte) (rpcMsg, error) {
	if len(b) < 12 {
		return rpcMsg{}, fmt.Errorf("%d bytes: shorter than an RPC header", len(b))
	}
	m := rpcMsg{xid: be32(b[0:4])}
	switch be32(b[4:8]) {
	case 0:
		m.call = true
		if len(b) < 24 {
			return rpcMsg{}, fmt.Errorf("xid %08x: call header ends early", m.xid)
		}
		if be32(b[8:12]) != 2 {
			return rpcMsg{}, fmt.Errorf("xid %08x: RPC version %d", m.xid, be32(b[8:12]))
		}
		m.prog, m.vers, m.proc = be32(b[12:16]), be32(b[16:20]), be32(b[20:24])
		off := 24
		for range 2 { // the credentials, then the verifier
			if len(b) < off+8 {
				return rpcMsg{}, fmt.Errorf("xid %08x: call header ends early", m.xid)
			}
			n := int(be32(b[off+4 : off+8]))
			if n > 1<<16 {
				return rpcMsg{}, fmt.Errorf("xid %08x: %d-byte opaque", m.xid, n)
			}
			off += 8 + pad4(n)
			if len(b) < off {
				return rpcMsg{}, fmt.Errorf("xid %08x: call header ends early", m.xid)
			}
		}
		m.args, m.argsOff = b[off:], off
		if len(b) >= 48 && be32(b[24:28]) == rpcGSS {
			// the credentials' body: version, procedure, sequence number, service
			m.args, m.wrapped = unwrap(b[off:], be32(b[36:40]), be32(b[44:48]))
		}
	case 1:
		m.replyStat = be32(b[8:12])
		if m.replyStat == 0 {
			if len(b) < 20 {
				return rpcMsg{}, fmt.Errorf("xid %08x: accepted reply header ends early", m.xid)
			}
			n := int(be32(b[16:20]))
			off := 20 + pad4(n)
			if n > 1<<16 || len(b) < off+4 {
				return rpcMsg{}, fmt.Errorf("xid %08x: reply header ends early", m.xid)
			}
			m.acceptStat = be32(b[off : off+4])
			m.resultsOff = off + 4
			m.resultsLen = len(b) - m.resultsOff
		}
	default:
		return rpcMsg{}, fmt.Errorf("xid %08x: message type %d", m.xid, be32(b[4:8]))
	}
	return m, nil
}

// unwrap says how a call's arguments are protected, from the procedure and
// the service in its RPCSEC_GSS credentials, and for the integrity service
// returns the clear payload among them: the arguments as received are a
// length, the sequence number, the payload and a checksum. The procedures
// other than DATA carry no program arguments, and are left as they are.
func unwrap(args []byte, proc, svc uint32) (payload []byte, wrapped string) {
	if proc != gssProcData {
		return args, ""
	}
	switch svc {
	case gssSvcPrivacy:
		return args, wrappedPrivacy
	case gssSvcIntegrity:
		if len(args) >= 8 {
			if n := int(be32(args[:4])); n >= 4 && 8+n <= len(args) {
				args = args[8 : 4+n]
			}
		}
		return args, wrappedIntegrity
	}
	return args, ""
}

// wrapResults finds the results of an RPCSEC_GSS reply. With the integrity
// service they are the clear payload after a length and the sequence number,
// and a checksum follows them; with privacy they are encrypted, and none are
// exposed.
func wrapResults(m *rpcMsg, raw []byte, svc string) {
	switch svc {
	case wrappedIntegrity:
		off := m.resultsOff
		if len(raw) >= off+8 {
			if n := int(be32(raw[off : off+4])); n >= 4 && off+4+n <= len(raw) {
				m.resultsOff = off + 8
				m.resultsLen = n - 4
			}
		}
	case wrappedPrivacy:
		m.resultsLen = -1
	}
}

// statusFirst says whether a program's results begin with a status word.
// Portmapper results are a port and the NULL procedures have no results.
func statusFirst(prog, proc uint32) bool {
	if proc == 0 || prog == progPortmap {
		return false
	}
	switch prog {
	case progNFS, progMountd, progNLM, progStatd:
		return true
	}
	return false
}

// firstRecordEnd frames the first RPC record of a TCP direction leniently,
// fragments included; ok is false when it is incomplete.
func firstRecordEnd(data []byte) (end int, ok bool) {
	pos := 0
	for {
		if len(data)-pos < 4 {
			return 0, false
		}
		h := be32(data[pos : pos+4])
		pos += 4 + int(h&0x7fffffff)
		if pos > len(data) {
			return 0, false
		}
		if h&0x80000000 != 0 {
			return pos, true
		}
	}
}

// recordBody is the RPC message of the first record of data, its fragments'
// headers removed.
func recordBody(data []byte, end int) []byte {
	body := make([]byte, 0, end)
	for pos := 0; pos < end; {
		n := int(be32(data[pos:pos+4]) & 0x7fffffff)
		body = append(body, data[pos+4:pos+4+n]...)
		pos += 4 + n
	}
	return body
}

// recordRange is the byte range of one RPC message in a TCP direction.
type recordRange struct {
	from, to int
}

// rpcRecords splits a TCP direction into RPC messages by the record marking
// protocol: each fragment has a 4-byte header whose top bit marks the last
// fragment of a message. A message of more than one fragment is an error:
// the index records where the message's bytes are, and the fragments'
// headers would sit among them.
func rpcRecords(data []byte) ([]recordRange, error) {
	var out []recordRange
	pos := 0
	for pos < len(data) {
		start := pos
		for fragments := 1; ; fragments++ {
			if len(data)-pos < 4 {
				return nil, fmt.Errorf("offset %d: record header ends early", pos)
			}
			h := be32(data[pos : pos+4])
			n := int(h & 0x7fffffff)
			pos += 4 + n
			if pos > len(data) {
				return nil, fmt.Errorf("offset %d: record of %d bytes is truncated", start, n)
			}
			if h&0x80000000 != 0 {
				if fragments > 1 {
					return nil, fmt.Errorf("offset %d: record of %d fragments", start, fragments)
				}
				break
			}
		}
		out = append(out, recordRange{from: start + 4, to: pos})
	}
	return out, nil
}

// matchKeys returns the two keys a call's arguments match recorded calls by.
// key0 is the whole of the arguments; key1 is the part that names the object
// the call is about: its file handle (the first field of every NFSv3, NLM and
// mountd procedure but NULL; for NLM the second, after the cookie), or for an
// NFSv4 compound the file handle and the operation that follow SEQUENCE. A
// request the capture never saw exactly is still answered with a reply of
// the same shape by key1.
//
// In a compound the SEQUENCE arguments' sequence number differs between two
// runs of the client for every call, so it is cleared in both keys.
func matchKeys(prog, vers, proc uint32, args []byte) (key0, key1 string) {
	if prog == progNFS && vers == 4 && proc == 1 {
		return compoundKeys(args)
	}
	key0 = string(args)
	off := 0
	if prog == progNLM {
		// the lock manager's arguments begin with a cookie the caller chooses
		off = opaqueEnd(args, 0)
	}
	if end := opaqueEnd(args, off); end > off {
		return key0, string(args[off:end])
	}
	return key0, key0
}

// opaqueEnd returns where the XDR opaque at off ends, padding included, or
// off when there is no plausible one there. File handles are short.
func opaqueEnd(b []byte, off int) int {
	if len(b) < off+4 {
		return off
	}
	n := int(be32(b[off : off+4]))
	if n > 1024 || off+4+pad4(n) > len(b) {
		return off
	}
	return off + 4 + pad4(n)
}

// compoundLayout finds where a COMPOUND4args's operations begin, the
// compound's minor version, and, when the first operation is SEQUENCE,
// where that operation's arguments begin; seqArgs is -1 when it is not.
func compoundLayout(args []byte) (opsOff, seqArgs int, minor uint32, ok bool) {
	if len(args) < 12 {
		return 0, -1, 0, false
	}
	tag := int(be32(args[0:4]))
	opsOff = 4 + pad4(tag) + 8
	if tag > 1<<16 || opsOff+4 > len(args) {
		return 0, -1, 0, false
	}
	minor = be32(args[opsOff-8 : opsOff-4])
	seqArgs = -1
	if be32(args[opsOff:opsOff+4]) == opSequence {
		seqArgs = opsOff + 4
	}
	return opsOff, seqArgs, minor, true
}

func compoundKeys(args []byte) (key0, key1 string) {
	opsOff, seqArgs, _, ok := compoundLayout(args)
	if !ok {
		return string(args), string(args)
	}
	masked := append([]byte(nil), args...)
	maskOwners(masked)
	if g, end, ok := dirDelegation(masked); ok {
		// the key is of the compound without the request for a delegation
		// (delegation.go)
		masked = append(masked[:g], masked[end:]...)
		if n := be32(masked[opsOff-4 : opsOff]); n > 0 {
			put32(masked[opsOff-4:opsOff], n-1)
		}
	}
	if seqArgs >= 0 && seqArgs+seqArgsLen <= len(masked) {
		// after the session id: the sequence number, the slot, the highest
		// slot and cachethis, which the client chooses per RPC
		copy(masked[seqArgs+16:seqArgs+seqArgsLen], make([]byte, seqArgsLen-16))
	}
	return string(masked), compoundKey1(masked, opsOff, seqArgs)
}

// compoundKey1 is the object of a compound's arguments: from the operation
// after SEQUENCE (whose arguments are the client's own, and differ between
// runs) to the end of the first operation's file handle when it is PUTFH,
// or to the end of its opcode when it is anything else.
// ownerTags are the names the Linux client gives its owners on the wire, each
// followed by values of the boot: the mount's anonymous device number, an
// open owner's uniquifier and creation time, a lock owner's id. No reply
// depends on them.
var ownerTags = []struct {
	tag string
	n   int
}{
	{"open id:", 20},
	{"lock id:", 12},
}

// maskOwners clears the per-boot values in ARGS after each owner name.
func maskOwners(args []byte) {
	for _, o := range ownerTags {
		for off := 0; ; {
			i := bytes.Index(args[off:], []byte(o.tag))
			if i < 0 {
				break
			}
			start := off + i + len(o.tag)
			if start+o.n > len(args) {
				return
			}
			clear(args[start : start+o.n])
			off = start + o.n
		}
	}
}

func compoundKey1(args []byte, opsOff, seqArgs int) string {
	start := opsOff
	if seqArgs >= 0 {
		start = seqArgs + seqArgsLen
	}
	if start > len(args) {
		return ""
	}
	return string(args[start:compoundObjectEnd(args, opsOff, seqArgs)])
}

// compoundObjectEnd is where the object of a compound's key ends: after the
// file handle of the first operation when it is PUTFH, after that operation's
// opcode when it is anything else.
func compoundObjectEnd(args []byte, opsOff, seqArgs int) int {
	start := opsOff
	if seqArgs >= 0 {
		start = seqArgs + seqArgsLen
	}
	if start+4 > len(args) {
		return min(start, len(args))
	}
	if be32(args[start:start+4]) != opPutfh || start+8 > len(args) {
		return start + 4
	}
	n := int(be32(args[start+4 : start+8]))
	if n > 1024 || start+8+pad4(n) > len(args) {
		return start + 8
	}
	return start + 8 + pad4(n)
}

// adaptReply copies a recorded reply for a new request: the xid, and for an
// NFSv4 compound the session, sequence number and slot in SEQUENCE's result.
func adaptReply(reply []byte, xid uint32, reqArgs []byte) []byte {
	out := append([]byte(nil), reply...)
	put32(out[0:4], xid)
	if len(out) < 24 || be32(out[4:8]) != 1 || be32(out[8:12]) != 0 {
		return out
	}
	_, seqArgs, _, ok := compoundLayout(reqArgs)
	if !ok || seqArgs < 0 || seqArgs+32 > len(reqArgs) {
		return out
	}
	verf := int(be32(out[16:20]))
	off := 20 + pad4(verf)
	if verf > 1<<16 || len(out) < off+4 || be32(out[off:off+4]) != 0 {
		return out
	}
	off += 4
	// COMPOUND4res: status, tag, number of results, then SEQUENCE's result.
	// A later operation can fail after SEQUENCE succeeded.
	if len(out) < off+12 {
		return out
	}
	tag := int(be32(out[off+4 : off+8]))
	res := off + 12 + pad4(tag)
	if tag > 1<<16 || len(out) < res+44 || be32(out[res-4:res]) == 0 || be32(out[res:res+4]) != opSequence || be32(out[res+4:res+8]) != 0 {
		return out
	}
	// Keep the server's slot limits and status flags.
	copy(out[res+8:res+32], reqArgs[seqArgs:seqArgs+24])
	return out
}

// unavailableReply answers a call the capture has no record of: accepted,
// with PROG_UNAVAIL as its state, which the client reports as an RPC error.
func unavailableReply(xid uint32) []byte {
	out := make([]byte, 24)
	put32(out[0:4], xid)
	put32(out[4:8], 1)   // reply
	put32(out[8:12], 0)  // accepted
	put32(out[20:24], 1) // PROG_UNAVAIL
	return out
}
