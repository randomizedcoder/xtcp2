package main

import (
	"testing"
)

// lookup3 is an NFSv3 LOOKUP of NAME in the directory HANDLE.
func lookup3(handle []byte, name string) []byte {
	return join(opaque(handle), opaque([]byte(name)))
}

// compoundOp is a v4.1 compound of SEQUENCE, PUTFH HANDLE and the operation
// OP with ARGS, shaped as compoundMinor is.
func compoundOp(handle []byte, op uint32, args ...[]byte) []byte {
	ops := join(u32(opSequence), sequence(7, 5), u32(opPutfh), opaque(handle), u32(op), join(args...))
	return join(u32(3), []byte("tag\x00"), u32(1), u32(3), ops)
}

const (
	opLookup  = 15 // RFC 8881 section 15.2, LOOKUP
	opREADDIR = 26 // RFC 8881 section 15.2, READDIR
)

func TestSelective(t *testing.T) {
	dir := fh(32, 0xaa)
	rows := []struct {
		description string
		prog, vers  uint32
		proc        uint32
		args        []byte
		// want: the arguments select an object beyond their handle
		want bool
	}{
		{"NFSv3 LOOKUP names an object", progNFS, 3, 3, lookup3(dir, "a"), true},
		{"NFSv3 GETATTR is about the handle alone", progNFS, 3, 1, opaque(dir), false},
		{"NFSv3 ACCESS is about the handle alone", progNFS, 3, 4, join(opaque(dir), u32(0x3f)), false},
		{"NFSv3 READDIR selects a page", progNFS, 3, 16, join(opaque(dir), fh(8, 0), fh(8, 0), u32(4096)), true},
		{"NFSv3 READDIRPLUS selects a page", progNFS, 3, 17, join(opaque(dir), fh(8, 0), fh(8, 0), u32(8192), u32(32768)), true},
		{"NFSv3 READDIR of another page is still selective", progNFS, 3, 16, join(opaque(dir), fh(8, 0x11), fh(8, 0), u32(4096)), true},
		{"v4.1 PUTFH, LOOKUP names an object", progNFS, 4, 1, compoundOp(dir, opLookup, opaque([]byte("a"))), true},
		{"v4.1 PUTFH, GETATTR is about the handle alone", progNFS, 4, 1, compoundOp(dir, 51, u32(0), u32(0)), false},
		{"v4.1 PUTFH, READDIR selects a page", progNFS, 4, 1, compoundOp(dir, opREADDIR, fh(8, 0), fh(8, 0), u32(0), u32(0), u32(0)), true},
		{"boundary: arguments the definitions cannot read are matched as they were", progNFS, 3, 3, lookup3(dir, "a")[:20], false},
		{"boundary: a procedure the definitions do not have", 4000123, 1, 1, fh(8, 1), false},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			if got := selective(row.prog, row.vers, row.proc, row.args); got != row.want {
				t.Errorf("selective = %t, want %t", got, row.want)
			}
		})
	}
}

// TestAnswerNameSelectsExactly: a lookup of a name the capture never asked
// about is not answered with another name's reply -- the client would find
// an inode whose file id is not the one its handle names -- while a call
// about the handle alone still borrows a record of the same object.
func TestAnswerNameSelectsExactly(t *testing.T) {
	dir, file := fh(32, 0xaa), fh(32, 0xbb)
	lookupA := callHeader(1, progNFS, 3, 3, lookup3(dir, "a"))
	lookupB := callHeader(2, progNFS, 3, 3, lookup3(dir, "b"))
	c := recorded(
		rec{"mount", lookupA, nfsReply(0, opaque(file)...)},
		rec{"mount", getattr(dir), nfsReply(0, fh(84, 0x11)...)},
	)
	rows := []struct {
		description string
		call        []byte
		// wantLevel: how the call is matched
		wantLevel matchLevel
	}{
		{"a lookup the capture recorded", lookupA, matchExact},
		{"negative: a lookup of a name the capture never asked about", lookupB, matchNone},
		{"a GETATTR of a handle never asked about takes a record of the procedure, as before: its object is the handle alone", callHeader(3, progNFS, 3, 1, opaque(fh(32, 0xcc))), matchProgram},
		{"a GETATTR of the recorded handle", getattr(dir), matchExact},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			table := newTable(c, -1)
			req, err := parseRPC(row.call)
			if err != nil {
				t.Fatal(err)
			}
			_, level := table.answer(req)
			if level != row.wantLevel {
				t.Errorf("matched at %v, want %v", levelNames[level], levelNames[row.wantLevel])
			}
		})
	}
}

// TestAnswerCompoundLookupSelectsExactly is TestAnswerNameSelectsExactly
// for v4.1: a compound's lookup of another name is not answered with a
// recorded compound's reply.
func TestAnswerCompoundLookupSelectsExactly(t *testing.T) {
	dir := fh(32, 0xaa)
	lookupA := callHeader(1, progNFS, 4, 1, compoundOp(dir, opLookup, opaque([]byte("a"))))
	lookupB := callHeader(2, progNFS, 4, 1, compoundOp(dir, opLookup, opaque([]byte("b"))))
	c := recorded(rec{"mount", lookupA, nfsReply(0, u32(0)...)})
	for _, row := range []struct {
		description string
		call        []byte
		wantLevel   matchLevel
	}{
		{"the recorded compound", lookupA, matchExact},
		{"negative: the compound of another name", lookupB, matchNone},
	} {
		t.Run(row.description, func(t *testing.T) {
			req, err := parseRPC(row.call)
			if err != nil {
				t.Fatal(err)
			}
			_, level := newTable(c, -1).answer(req)
			if level != row.wantLevel {
				t.Errorf("matched at %v, want %v", levelNames[level], levelNames[row.wantLevel])
			}
		})
	}
}
