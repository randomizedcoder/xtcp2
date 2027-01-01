// tools/nfsreplay/content_test.go

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"testing"
)

func dataOf(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

// at is DATA at OFF in a file.
func at(off uint64, data []byte) func(*fileContent) {
	return func(f *fileContent) {
		f.add(off, data, true)
	}
}

func TestFileContentRead(t *testing.T) {
	// two recorded ranges: [0, 16) and [16, 32)
	some := func(f *fileContent) {
		f.add(0, dataOf(0x10, 16), true)
		f.add(16, dataOf(0x30, 16), true)
	}
	later := func(f *fileContent) { f.add(16, dataOf(0x30, 16), true) }
	tests := []struct {
		name    string
		build   func(*fileContent)
		off     uint64
		count   int
		want    []byte
		wantEOF bool
		ok      bool
	}{
		{"a recorded range", some, 4, 8, dataOf(0x10, 8), false, true},
		{"across two ranges", some, 12, 8, join(dataOf(0x10, 4), dataOf(0x30, 4)), false, true},
		{"ending at the file's end", some, 16, 16, dataOf(0x30, 16), true, true},
		{"asking past the file's end", some, 8, 100, join(dataOf(0x10, 8), dataOf(0x30, 16)), true, true},
		{"at the file's end", some, 32, 16, []byte{}, true, true},
		{"before any recorded byte", later, 0, 4, nil, false, false},
		{"over an unrecorded byte", later, 8, 16, nil, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := &fileContent{}
			tc.build(f)
			got, eof, ok := f.read(tc.off, tc.count)
			if ok != tc.ok || eof != tc.wantEOF || !bytes.Equal(got, tc.want) {
				t.Fatalf("read %d bytes at %d: %d bytes, eof %v, ok %v; want %d bytes, eof %v, ok %v", tc.count, tc.off, len(got), eof, ok, len(tc.want), tc.wantEOF, tc.ok)
			}
		})
	}
}

func TestFileContentMergesOutOfOrder(t *testing.T) {
	f := &fileContent{}
	f.add(32, dataOf(0x30, 16), true)
	f.add(0, dataOf(0x10, 16), true)
	if got, _, ok := f.read(0, 48); ok {
		t.Fatalf("a gap was served: %x", got)
	}
	// a run in the middle arrives, overlapping its neighbors
	f.add(12, dataOf(0x20, 24), true)
	if len(f.segs) != 1 {
		t.Fatalf("%d extents, want 1 merged", len(f.segs))
	}
	if got, eof, ok := f.read(0, 48); !ok || !eof || len(got) != 48 {
		t.Fatalf("read %d bytes, eof %v, ok %v", len(got), eof, ok)
	}
	if !bytes.Equal(f.segs[0].data[12:36], dataOf(0x20, 24)) {
		t.Fatalf("the later bytes did not win: %x", f.segs[0].data)
	}
}

func TestPureReadCompound(t *testing.T) {
	handle := fh(16, 7)
	read := func(off uint32, count uint32) []byte {
		return join(u32(opRead), fh(16, 0xaa), u32(0), u32(off), u32(count))
	}
	tests := []struct {
		name   string
		args   []byte
		wantFH []byte
		reads  int
		ok     bool
	}{
		{"SEQUENCE, PUTFH and a READ", compoundWith(join(u32(opPutfh), opaque(handle), read(4096, 8192))), handle, 1, true},
		{"SEQUENCE, PUTFH and three READs", compoundWith(join(u32(opPutfh), opaque(handle), read(0, 1), read(1, 2), read(3, 4))), handle, 3, true},
		{"SEQUENCE and a READ, no PUTFH", compoundWith(read(0, 1)), nil, 1, true},
		{"SEQUENCE alone", compoundWith(nil), nil, 0, false},
		{"a GETATTR follows", compoundWith(join(u32(opPutfh), opaque(handle), read(0, 1), u32(9), u32(0), u32(0))), nil, 0, false},
		{"two PUTFHs", compoundWith(join(u32(opPutfh), opaque(handle), u32(opPutfh), opaque(handle))), nil, 0, false},
		{"a READ cut short", compoundWith(read(0, 1)[:20]), nil, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotFH, reads, ok := pureReadCompound(tc.args)
			if ok != tc.ok || len(reads) != tc.reads || !bytes.Equal(gotFH, tc.wantFH) {
				t.Fatalf("handle %x, %d reads, ok %v", gotFH, len(reads), ok)
			}
		})
	}
	t.Run("the reads' offsets and counts", func(t *testing.T) {
		_, reads, ok := pureReadCompound(compoundWith(join(read(1<<20, 4096), read(0xffffffff, 7))))
		if !ok || reads[0].off != 1<<20 || reads[0].count != 4096 || reads[1].off != 0xffffffff || reads[1].count != 7 {
			t.Fatalf("%+v", reads)
		}
	})
}

// compoundWith is a compound of SEQUENCE then each of OPS.
func compoundWith(ops ...[]byte) []byte {
	return join(append([][]byte{u32(0), u32(1), u32(uint32(1 + len(ops))), u32(opSequence), sequence(7, 5, 0)[:32]}, ops...)...)
}

func TestReadReplyRoundTrip(t *testing.T) {
	f := &fileContent{}
	f.add(0, dataOf(0x55, 100), true)
	args := compoundWith(join(u32(opPutfh), opaque(fh(16, 7)), u32(opRead), fh(16, 0xaa), u32(0), u32(0), u32(60), u32(opRead), fh(16, 0xaa), u32(0), u32(60), u32(60)))
	req, err := parseRPC(callHeader(0x1234, progNFS, 4, 1, args))
	if err != nil {
		t.Fatal(err)
	}
	_, seqArgs, _, _ := compoundLayout(args)
	reply := readReply(req, seqArgs, true, []readArg{{0, 60}, {60, 60}}, f)
	parsed, err := parseRPC(reply)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.call || parsed.acceptStat != 0 {
		t.Fatalf("not an accepted reply: %+v", parsed)
	}
	data, ok := readResults(reply, parsed.resultsOff, 2)
	if !ok || len(data) != 2 || !bytes.Equal(data[0].data, dataOf(0x55, 60)) || !bytes.Equal(data[1].data, dataOf(0x55, 40)) {
		t.Fatalf("results %v", ok)
	}
	// the results' sequence number is the call's
	res := reply[parsed.resultsOff:]
	tag := int(be32(res[4:8]))
	if got := be32(res[12+pad4(tag)+24 : 12+pad4(tag)+28]); got != 5 {
		t.Fatalf("sequence number %d in the reply", got)
	}
}

// TestCorpusContent reassembles, from the corpus's READ replies, the files
// the capture workload read whole, and checks each against the digest the
// workload computed.
func TestCorpusContent(t *testing.T) {
	for _, c := range corpusCaptures(t) {
		if c.name != "nfsv41-sys" {
			continue
		}
		table := newTable(c, -1)
		digests := map[string]string{
			"771c3995129ed087c7336651f32a510b009e3c9d2190f13bda69d91dd91a257e": "table.txt",
			"30e14955ebf1352266dc2ff8067e68104607e750abb9d3b36582b8af909fcb58": "hole.bin",
		}
		small := sha256.Sum256([]byte("small\n"))
		digests[hex.EncodeToString(small[:])] = "small.txt"
		seen := map[string]bool{}
		names := make([]string, 0, len(digests))
		for _, name := range digests {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, f := range table.content {
			data, eof, ok := f.read(0, int(f.size))
			if !ok || !eof {
				t.Errorf("a file of %d bytes the capture does not hold whole", f.size)
				continue
			}
			sum := sha256.Sum256(data)
			name, known := digests[hex.EncodeToString(sum[:])]
			if !known {
				continue
			}
			seen[name] = true
		}
		for _, name := range names {
			if !seen[name] {
				t.Errorf("%s is not held whole", name)
			}
		}
	}
}

func TestPartialReadSnapshot(t *testing.T) {
	handle := opaque(fh(8, 1))
	call := func(offset uint32) []byte {
		return callHeader(1, progNFS, 3, 6, join(handle, u32(0), u32(offset), u32(4)))
	}
	reply := func(data string, eof bool) []byte {
		return replyHeader(1, join(u32(0), u32(0), u32(4), u32(bool32(eof)), opaque([]byte(data))))
	}
	c := recorded(rec{"first", call(0), reply("abcd", false)}, rec{"last", call(4), reply("efgh", true)})
	c.markers = []marker{{1, "first"}, {3, "last"}}
	c.frames = 4
	for _, tc := range []struct {
		description string
		boundary    int
		offset      uint32
		expected    matchLevel
	}{
		{"no completed reply", 0, 0, matchNone},
		{"exact record within snapshot", 1, 0, matchExact},
		{"partial data is not EOF", 1, 2, matchNone},
		{"call present but reply missing", 2, 4, matchNone},
		{"both replies available", 3, 2, matchContent},
	} {
		t.Run(tc.description, func(t *testing.T) {
			replayCall(t, newTable(c, tc.boundary), call(tc.offset), tc.expected)
		})
	}
	c.messages[1].LastFrame = 4
	replayCall(t, newTable(c, 1), call(0), matchNone)
}
