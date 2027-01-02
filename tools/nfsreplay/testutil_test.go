// tools/nfsreplay/testutil_test.go
//
// Packets and pcap files built in memory for the tests.
package main

import (
	"encoding/binary"
	"math/rand"
	"testing"
)

func must[T any](t *testing.T, v T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return v
}

func join(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// ipv4 wraps a payload in an IPv4 header without options. The checksum is
// left zero: nothing in the replay reads it.
func ipv4(src, dst [4]byte, protocol byte, payload []byte) []byte {
	h := make([]byte, 20)
	h[0] = 0x45
	binary.BigEndian.PutUint16(h[2:4], uint16(20+len(payload)))
	h[8] = 64
	h[9] = protocol
	copy(h[12:16], src[:])
	copy(h[16:20], dst[:])
	return join(h, payload)
}

func tcp(src, dst endpoint, seq uint32, flags byte, payload []byte) []byte {
	h := make([]byte, 20)
	binary.BigEndian.PutUint16(h[0:2], src.port)
	binary.BigEndian.PutUint16(h[2:4], dst.port)
	binary.BigEndian.PutUint32(h[4:8], seq)
	binary.BigEndian.PutUint32(h[8:12], 1)
	h[12] = 5 << 4
	h[13] = flags
	binary.BigEndian.PutUint16(h[14:16], 65535)
	return ipv4(src.ip, dst.ip, 6, join(h, payload))
}

// tcpFlags: SYN, SYN|ACK and PSH|ACK.
const (
	flagSYN    = 0x02
	flagSYNACK = 0x12
	flagACK    = 0x10
)

func udp(src, dst endpoint, payload []byte) []byte {
	h := make([]byte, 8)
	binary.BigEndian.PutUint16(h[0:2], src.port)
	binary.BigEndian.PutUint16(h[2:4], dst.port)
	binary.BigEndian.PutUint16(h[4:6], uint16(8+len(payload)))
	return ipv4(src.ip, dst.ip, 17, join(h, payload))
}

// sll wraps a frame in the Linux cooked header of tcpdump -i any.
func sll(ip []byte) []byte {
	h := make([]byte, 16)
	h[0], h[1] = 0, 1 // sent by us
	binary.BigEndian.PutUint16(h[14:16], 0x0800)
	return join(h, ip)
}

// pcap writes a pcap file of SLL frames in the given byte order.
func pcapWith(order binary.ByteOrder, frames ...packet) []byte {
	// the magic number is written in the file's byte order
	var header [4]byte
	order.PutUint32(header[:], 0xa1b2c3d4)
	out := header[:]
	for _, v := range []uint32{2 | 4<<16 /* version major, minor */, 0, 0, 65535, linkLinuxSLL} {
		var w [4]byte
		order.PutUint32(w[:], v)
		out = append(out, w[:]...)
	}
	for _, f := range frames {
		for _, v := range []uint32{0, uint32(f.frame), uint32(len(f.data)), uint32(len(f.data))} {
			var w [4]byte
			order.PutUint32(w[:], v)
			out = append(out, w[:]...)
		}
		out = append(out, f.data...)
	}
	return out
}

func pcap(frames ...packet) []byte { return pcapWith(binary.LittleEndian, frames...) }

var (
	loop    = [4]byte{127, 0, 0, 1}
	client  = endpoint{ip: loop, port: 40000}
	nfsd    = endpoint{ip: loop, port: 2049}
	markerS = endpoint{ip: loop, port: 40001}
	markerD = endpoint{ip: loop, port: markerPort}
)

// framed puts an RPC message into a single TCP record.
func framed(msg []byte) []byte {
	return join(u32(0x80000000|uint32(len(msg))), msg)
}

func xid() uint32 { return rand.Uint32() }

// callHeader is an RPC call with AUTH_SYS credentials and a null verifier.
func callHeader(x uint32, prog, vers, proc uint32, args []byte) []byte {
	// AUTH_SYS: the stamp, the machine name, uid, gid and no group list
	creds := join(u32(1), u32(24), u32(0), opaque([]byte("cap")), u32(1234), u32(5678), u32(0))
	return join(u32(x), u32(0), u32(2), u32(prog), u32(vers), u32(proc), creds, u32(0), u32(0), args)
}

// replyHeader is an accepted RPC reply with a null verifier; results follow.
func replyHeader(x uint32, results []byte) []byte {
	return join(u32(x), u32(1), u32(0), u32(0), u32(0), u32(0), results)
}

// deniedReply is a denied RPC reply (a failed authentication).
func deniedReply(x uint32) []byte {
	return join(u32(x), u32(1), u32(1), u32(1), u32(1)) // denied, AUTH_ERROR, no reason given
}

// opaque is an XDR opaque<>: the length, the bytes and the padding.
func opaque(b []byte) []byte {
	return join(u32(uint32(len(b))), b, make([]byte, pad4(len(b))-len(b)))
}

// fh is n bytes of file handle, without its XDR length.

func fh(n int, fill byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = fill
	}
	return b
}

// sequence is SEQUENCE4args: the session id, four words, the client id and
// the flags.
// sequence is SEQUENCE4args of minor version 1: the session id, which is
// 16 bytes on the wire, the sequence number, the slot, the highest slot and
// cachethis.
func sequence(session byte, sequenceID, clientID uint32) []byte {
	sessionID := fh(16, session)
	return join(sessionID, u32(sequenceID), u32(0), u32(0), u32(0))
}

// sequence42 is SEQUENCE4args of minor version 2: minor version 1's, then
// the client id and the flags.
func sequence42(sequenceID, clientID uint32) []byte {
	return join(sequence(7, sequenceID, 0), u32(clientID), u32(0), u32(0))
}

// compound is a COMPOUND4args of minor version MINOR: SEQUENCE, PUTFH and
// GETATTR.
// compoundSlot is compound with SEQUENCE on SLOT: the same shape as
// compoundMinor(1, ...), with the slot chosen.
func compoundSlot(sequenceID, slot uint32, handle []byte) []byte {
	ops := join(u32(opSequence), sequence(7, sequenceID, 0)[:16], u32(sequenceID), u32(slot), u32(0), u32(0), u32(opPutfh), u32(uint32(len(handle))), handle)
	if pad := pad4(len(handle)) - len(handle); pad > 0 {
		ops = append(ops, make([]byte, pad)...)
	}
	ops = append(ops, join(u32(51) /* GETATTR */, u32(0), u32(0))...)
	return join(u32(3), []byte("tag\x00"), u32(1), u32(3), ops)
}

// loneSequence is a compound of SEQUENCE alone, by which the client probes
// a slot.
func loneSequence(sequenceID, slot uint32) []byte {
	return join(u32(0), u32(1), u32(1), u32(opSequence), sequence(7, sequenceID, 0)[:16], u32(sequenceID), u32(slot), u32(0), u32(0))
}

func compoundMinor(minor, sequenceID, clientID uint32, handle []byte) []byte {
	seq := sequence(7, sequenceID, 0)
	if minor >= 2 {
		seq = sequence42(sequenceID, clientID)
	}
	ops := join(u32(opSequence), seq, u32(opPutfh), u32(uint32(len(handle))), handle)
	if pad := pad4(len(handle)) - len(handle); pad > 0 {
		ops = append(ops, make([]byte, pad)...)
	}
	ops = append(ops, join(u32(51) /* GETATTR */, u32(0), u32(0))...)
	return join(u32(3), []byte("tag\x00"), u32(minor), u32(3), ops)
}

func compound(sequenceID, clientID uint32, handle []byte) []byte {
	return compoundMinor(1, sequenceID, clientID, handle)
}

// gssCall is an RPC call with RPCSEC_GSS credentials for the DATA procedure
// under the service, protecting payload its way: with the integrity service
// a length, the sequence number, the payload and a checksum; with privacy the
// payload in an encrypted opaque; with none, the payload as it is.
func gssCall(x uint32, proc, svc uint32, seq uint32, payload []byte) []byte {
	return gssCallVersion(x, 3, proc, svc, seq, payload)
}

// gssCallVersion is gssCall of NFS version VERS.
func gssCallVersion(x, vers, proc, svc uint32, seq uint32, payload []byte) []byte {
	args := payload
	switch svc {
	case gssSvcIntegrity:
		checksum := fh(20, 0x5c)
		args = join(u32(uint32(4+len(payload))), u32(seq), payload, opaque(checksum))
	case gssSvcPrivacy:
		args = opaque(fh(len(payload), 0xee))
	}
	body := join(u32(1), u32(gssProcData), u32(seq), u32(svc), opaque(fh(8, 0x11)))
	creds := join(u32(rpcGSS), u32(uint32(len(body))), body)
	// the verifier carries the MIC of the sequence number
	verifier := join(u32(rpcGSS), u32(28), fh(28, 0x66))
	return join(u32(x), u32(0), u32(2), u32(progNFS), u32(vers), u32(proc), creds, verifier, args)
}

// gssControlCall is an RPCSEC_GSS procedure other than DATA, which carries
// no program arguments of its own protection.
func gssControlCall(x uint32, proc uint32) []byte {
	body := join(u32(1), u32(proc), u32(0), u32(0), opaque(fh(8, 0x11)))
	creds := join(u32(rpcGSS), u32(uint32(len(body))), body)
	return join(u32(x), u32(0), u32(2), u32(progNFS), u32(3), u32(1), creds, u32(0), u32(0), fh(12, 0x33))
}

// gssReply is an accepted RPC reply whose verifier is RPCSEC_GSS, protecting
// its results the way the service does.
func gssReply(x, svc uint32, seq uint32, results []byte) []byte {
	verifier := join(u32(rpcGSS), u32(28), fh(28, 0x66))
	body := results
	switch svc {
	case gssSvcIntegrity:
		body = join(u32(uint32(4+len(results))), u32(seq), results, opaque(fh(20, 0x5c)))
	case gssSvcPrivacy:
		body = opaque(fh(4+len(results), 0xee))
	}
	return join(u32(x), u32(1), u32(0), verifier, u32(0), body)
}
