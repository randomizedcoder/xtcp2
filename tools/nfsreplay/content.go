// tools/nfsreplay/content.go
//
// The files a capture's READ replies hold. A client reads a file in whatever
// sizes its readahead settles on, so a read's shape is not necessarily the
// capture's; its bytes are.

package main

import (
	"encoding/binary"
	"sort"
)

// opRead is READ's opcode (RFC 7530, section 18.25).
const opRead = 25

// readArg is one READ of a compound: where it starts and how much it asks for.
type readArg struct {
	off   uint64
	count uint32
}

// extent is a contiguous stretch of a file's bytes, as recorded READ replies gave it.
type extent struct {
	off  uint64
	data []byte
}

// fileContent is a file as the capture's READ replies hold it.
type fileContent struct {
	// segs are in order of offset and none overlaps or touches another
	segs []extent
	// size is the end of the last byte recorded
	size uint64
	// completeEnd distinguishes a recorded EOF from a partial capture.
	completeEnd bool
	// attrs are the post-operation attributes of the last READ reply the
	// capture holds for the file: the attributes_follow flag and, when it
	// is set, the fattr3 (NFSv3); nil when none was recorded
	attrs []byte
}

func be64(b []byte) uint64 { return binary.BigEndian.Uint64(b) }

// add merges DATA at OFF into the file.
func (f *fileContent) add(off uint64, data []byte, eof bool) {
	end := off + uint64(len(data))
	if end < off {
		return
	}
	// A zero-byte read beyond EOF does not establish the file size.
	if len(data) == 0 {
		if off == f.size && eof {
			f.completeEnd = true
		}
		return
	}
	if end > f.size {
		f.size, f.completeEnd = end, eof
	} else if end == f.size && eof {
		f.completeEnd = true
	}
	// the segments the extent touches: those ending at or after its start and
	// beginning at or before its end
	first := sort.Search(len(f.segs), func(i int) bool { return f.segs[i].off+uint64(len(f.segs[i].data)) >= off })
	last := first
	for last < len(f.segs) && f.segs[last].off <= end {
		last++
	}
	start := off
	if first < last && f.segs[first].off < start {
		start = f.segs[first].off
	}
	if last > first {
		if e := f.segs[last-1].off + uint64(len(f.segs[last-1].data)); e > end {
			end = e
		}
	}
	merged := make([]byte, end-start)
	for _, sg := range f.segs[first:last] {
		copy(merged[sg.off-start:], sg.data)
	}
	copy(merged[off-start:], data)
	segs := make([]extent, 0, len(f.segs)-(last-first)+1)
	segs = append(segs, f.segs[:first]...)
	segs = append(segs, extent{start, merged})
	segs = append(segs, f.segs[last:]...)
	f.segs = segs
}

// read returns up to COUNT bytes at OFF and whether they end at the file's
// end. ok is false when the capture holds no byte of some part of the range.
func (f *fileContent) read(off uint64, count int) (data []byte, eof, ok bool) {
	if off >= f.size {
		return nil, f.completeEnd, f.completeEnd
	}
	remaining := f.size - off
	n := min(uint64(count), remaining)
	if uint64(count) > remaining && !f.completeEnd {
		return nil, false, false
	}
	eof = f.completeEnd && n == remaining
	// add coalesces adjacent extents. A covered range is always in one.
	for _, sg := range f.segs {
		if off < sg.off {
			break
		}
		start := off - sg.off
		if start < uint64(len(sg.data)) && n <= uint64(len(sg.data))-start {
			return sg.data[start : start+n], eof, true
		}
	}
	return nil, false, false
}

type readResult struct {
	data []byte
	eof  bool
	// attrs are the result's post-operation attributes as recorded: the
	// attributes_follow flag and, when it is set, the fattr3 (READ3resok)
	attrs []byte
}

const procRead3 = 6

func read3Args(args []byte) ([]byte, readArg, bool) {
	end := opaqueEnd(args, 0)
	if end == 0 || end+12 != len(args) || be32(args) == 0 {
		return nil, readArg{}, false
	}
	return args[4 : 4+int(be32(args))], readArg{be64(args[end:]), be32(args[end+8:])}, true
}

func read3Result(res []byte) (readResult, bool) {
	if len(res) < 8 || be32(res) != 0 {
		return readResult{}, false
	}
	pos := 8
	switch be32(res[4:]) {
	case 0:
	case 1:
		pos += 84 // post_op_attr contains fattr3
	default:
		return readResult{}, false
	}
	if len(res) < pos+12 {
		return readResult{}, false
	}
	count, eof, size := be32(res[pos:]), be32(res[pos+4:]), be32(res[pos+8:])
	data := res[pos+12:]
	if count != size || eof > 1 || uint64(size) > uint64(len(data)) || pad4(int(size)) != len(data) {
		return readResult{}, false
	}
	return readResult{data: data[:size], eof: eof == 1, attrs: res[4:pos]}, true
}

// read3Answer serves a non-exact READ3 from recorded data, with the
// post-operation attributes the capture recorded for the file. Never
// substitute another byte range.
//
// The attributes are not optional here. The client learns the size of a
// READ reply's head from the first one a server gives it and sizes every
// later request from it (fs/nfs/nfs3proc.c, read_hdrsize): a reply whose
// head is larger than the learned one has its data where the client does
// not take it from, and the read fails with EIO. A captured reply carries
// the attributes, so a generated one carries them too, whichever the client
// meets first.
func (t *table) read3Answer(req rpcMsg) ([]byte, bool) {
	handle, r, ok := read3Args(req.args)
	file := t.content[string(handle)]
	if !ok || file == nil {
		return nil, false
	}
	data, eof, ok := file.read(r.off, int(r.count))
	if !ok {
		return nil, false
	}
	attrs := file.attrs
	if len(attrs) == 0 {
		attrs = []byte{0, 0, 0, 0} // attributes not followed
	}
	head := 28 + len(attrs) // the attributes_follow flag starts the attributes
	out := make([]byte, head+12+pad4(len(data)))
	put32(out, req.xid)
	put32(out[4:], 1) // accepted RPC reply, null verifier
	// NFS3_OK, the attributes, count, eof, count, the opaque data.
	copy(out[28:], attrs)
	put32(out[head:], uint32(len(data)))
	put32(out[head+4:], bool32(eof))
	put32(out[head+8:], uint32(len(data)))
	copy(out[head+12:], data)
	return out, true
}

// pureReadCompound describes a compound of SEQUENCE, at most one PUTFH and
// READs only, with at least one READ. It returns the handle PUTFH set
// (nil without PUTFH) and the reads. Other compounds return false.
func pureReadCompound(args []byte) (fh []byte, reads []readArg, ok bool) {
	opsOff, seqArgs, _, ok := compoundLayout(args)
	if !ok || seqArgs < 0 {
		return nil, nil, false
	}
	pos := opsOff + 4 + seqArgsLen
	for pos+4 <= len(args) {
		switch be32(args[pos : pos+4]) {
		case opPutfh:
			if fh != nil || len(reads) != 0 || pos+8 > len(args) {
				return nil, nil, false
			}
			n := int(be32(args[pos+4 : pos+8]))
			if n == 0 || n > 1024 || pos+8+pad4(n) > len(args) {
				return nil, nil, false
			}
			fh = args[pos+8 : pos+8+n]
			pos += 8 + pad4(n)
		case opRead:
			// READ4args: the state id, the offset, the count
			if pos+32 > len(args) {
				return nil, nil, false
			}
			reads = append(reads, readArg{be64(args[pos+20 : pos+28]), be32(args[pos+28 : pos+32])})
			pos += 32
		default:
			return nil, nil, false
		}
	}
	return fh, reads, len(reads) > 0 && pos == len(args)
}

// readResults gives the data of each READ result of the RPC reply RAW, a
// successful reply to a pure read compound of N reads. ok is false when the
// results are not that: a failed compound, another operation, or bytes that
// do not parse.
func readResults(raw []byte, resultsOff, n int) (data []readResult, ok bool) {
	pos := resultsOff
	if len(raw) < pos+8 || be32(raw[pos:pos+4]) != 0 {
		return nil, false // the compound failed: it has no results
	}
	tag := int(be32(raw[pos+4 : pos+8]))
	if tag > 1<<16 {
		return nil, false
	}
	pos += 8 + pad4(tag)
	if len(raw) < pos+8 || be32(raw[pos:pos+4]) > uint32(2+n) {
		return nil, false
	}
	// the operations, the first of them SEQUENCE's result
	pos += 4
	if len(raw) < pos+44 || be32(raw[pos:pos+4]) != opSequence || be32(raw[pos+4:pos+8]) != 0 {
		return nil, false
	}
	pos += 44
	if len(raw) >= pos+8 && be32(raw[pos:pos+4]) == opPutfh {
		// PUTFH4res: the status alone
		if be32(raw[pos+4:pos+8]) != 0 {
			return nil, false
		}
		pos += 8
	}
	for range n {
		if len(raw) < pos+16 || be32(raw[pos:pos+4]) != opRead || be32(raw[pos+4:pos+8]) != 0 {
			return nil, false
		}
		size := int(be32(raw[pos+12 : pos+16]))
		if size > 1<<20 || len(raw) < pos+16+pad4(size) {
			return nil, false
		}
		data = append(data, readResult{data: raw[pos+16 : pos+16+size], eof: be32(raw[pos+8:]) == 1})
		pos += 16 + pad4(size)
	}
	return data, pos == len(raw)
}
