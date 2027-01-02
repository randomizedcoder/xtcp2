package main

import (
	"bytes"
	"testing"
)

// delegationArgs is GET_DIR_DELEGATION's opcode and arguments, as the Linux
// client sends them: all zero.
func delegationArgs() []byte {
	args := make([]byte, 44)
	put32(args[0:4], opGetDirDelegation)
	return args
}

// grantStub is a granted GET_DIR_DELEGATION result: the status, GDD4_OK, a
// verifier, a state id and three bitmaps.
func grantStub() []byte {
	return join(u32(opGetDirDelegation), u32(0), u32(0), fh(8, 1), fh(16, 2), u32(1), u32(7), u32(1), u32(8), u32(0))
}

func TestDirDelegationAt(t *testing.T) {
	handle := fh(16, 7)
	tests := []struct {
		name string
		args []byte
		want int
	}{
		{"SEQUENCE, PUTFH, GET_DIR_DELEGATION", compoundWith(u32(opPutfh), opaque(handle), delegationArgs()), 48 + 8 + 16},
		{"SEQUENCE, PUTFH, GET_DIR_DELEGATION, GETATTR", compoundWith(u32(opPutfh), opaque(handle), delegationArgs(), u32(9), u32(0), u32(0)), 48 + 8 + 16},
		{"no request", compoundWith(u32(opPutfh), opaque(handle), u32(9)), -1},
		{"not after PUTFH", compoundWith(delegationArgs()), -1},
		{"cut short", compoundWith(u32(opPutfh), opaque(handle), delegationArgs()[:20]), -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, _, ok := dirDelegation(tc.args)
			if !ok {
				got = -1
			}
			if got != tc.want {
				t.Fatalf("at %d, want %d", got, tc.want)
			}
		})
	}
}

func TestMatchKeysDirDelegation(t *testing.T) {
	handle := fh(16, 7)
	a0, _ := matchKeys(progNFS, 4, 1, compoundWith(u32(opPutfh), opaque(handle), u32(9), u32(2), u32(1), u32(2)))
	b0, _ := matchKeys(progNFS, 4, 1, compoundWith(u32(opPutfh), opaque(handle), delegationArgs(), u32(9), u32(2), u32(1), u32(2)))
	if a0 == "" || a0 != b0 {
		t.Fatalf("a request for a delegation is keyed apart from the compound without it")
	}
}

// servedCompound is a successful RPC reply to compoundWith's shape: the
// SEQUENCE result, then RESULTS.
func servedCompound(xid, sequenceID uint32, results ...[]byte) []byte {
	out := make([]byte, 24)
	put32(out[0:4], xid)
	put32(out[4:8], 1)
	out = append(out, 0, 0, 0, 0) // the compound's status
	out = append(out, 0, 0, 0, 0) // the empty tag
	out = append(out, u32(uint32(len(results)+1))...)
	out = append(out, u32(opSequence)...)
	out = append(out, u32(0)...)
	out = append(out, fh(16, 7)...)
	out = append(out, u32(sequenceID)...)
	out = append(out, u32(0)...)
	out = append(out, u32(0)...)
	out = append(out, u32(0)...)
	out = append(out, u32(0)...)
	for _, r := range results {
		out = append(out, r...)
	}
	return out
}

func TestWithDirDelegation(t *testing.T) {
	putfh := join(u32(opPutfh), u32(0))
	getattr := join(u32(9), u32(0), u32(1), u32(5))
	plain := servedCompound(1, 5, putfh, getattr)
	granted := servedCompound(1, 5, putfh, grantStub(), getattr)
	tests := []struct {
		name   string
		reply  []byte
		grant  []byte
		want   []byte
		wantOK bool
	}{
		{"a grant is inserted after PUTFH's result", plain, grantStub(), granted, true},
		{"a reply with a grant is kept", granted, grantStub(), granted, true},
		{"no grant recorded", plain, nil, nil, false},
		{"no result follows PUTFH's", servedCompound(1, 5, putfh), grantStub(), nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := adaptDelegation(tc.reply, tc.grant, true)
			if (got != nil) != tc.wantOK || !bytes.Equal(got, tc.want) {
				t.Fatalf("got %d bytes, want %d", len(got), len(tc.want))
			}
		})
	}
}

// TestCorpusDelegation checks the corpus holds a granted delegation, and that
// the result read from it parses as one.
func TestCorpusDelegation(t *testing.T) {
	for _, c := range corpusCaptures(t) {
		if c.name != "nfsv41-sys" {
			continue
		}
		table := newTable(c, -1)
		if table.delegation == nil {
			t.Fatal("no granted delegation in the capture")
		}
		if be32(table.delegation[:4]) != opGetDirDelegation || be32(table.delegation[4:8]) != 0 {
			t.Fatalf("not a grant: %x", table.delegation[:8])
		}
	}
}

func TestDelegationBitmaps(t *testing.T) {
	prefix := join(u32(opPutfh), opaque(fh(8, 1)), u32(46), u32(0))
	for _, tc := range []struct {
		description string
		args        []byte
		expected    bool
	}{
		{"empty bitmaps", make([]byte, 36), true},
		{"variable word counts", join(u32(2), u32(3), u32(4), make([]byte, 24), u32(0), u32(1), u32(5)), true},
		{"missing delay", make([]byte, 24), false},
		{"truncated last bitmap", join(make([]byte, 32), u32(1)), false},
	} {
		t.Run(tc.description, func(t *testing.T) {
			args := compoundWith(prefix, tc.args)
			_, end, ok := dirDelegation(args)
			if ok != tc.expected || (ok && end != len(args)) {
				t.Fatalf("end %d of %d, valid %v", end, len(args), ok)
			}
		})
	}
}
