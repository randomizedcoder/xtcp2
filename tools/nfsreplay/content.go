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
}

func be64(b []byte) uint64 { return binary.BigEndian.Uint64(b) }

// add merges DATA at OFF into the file.
func (f *fileContent) add(off uint64, data []byte) {
	if len(data) == 0 {
		return
	}
	end := off + uint64(len(data))
	if end > f.size {
		f.size = end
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
	n := uint64(count)
	if off >= f.size {
		n = 0
	} else if remaining := f.size - off; n > remaining {
		n = remaining
	}
	eof = off+uint64(count) >= f.size
	data = make([]byte, n)
	end := off + n
	pos := off
	if n == 0 {
		return data, eof, true
	}
	for _, sg := range f.segs {
		if sg.off+uint64(len(sg.data)) <= pos {
			continue
		}
		if sg.off > pos {
			return nil, false, false
		}
		take := min(uint64(len(sg.data))-(pos-sg.off), end-pos)
		copy(data[pos-off:], sg.data[pos-sg.off:pos-sg.off+take])
		pos += take
		if pos == end {
			return data, eof, true
		}
	}
	return nil, false, false
}

// pureReadCompound describes a compound of SEQUENCE, at most one PUTFH and
// READs only, with at least one READ: the handle PUTFH set (nil when the
// compound kept the session's current one) and the reads. ok is false for any
// other compound, and for one the bytes do not parse as that.
func pureReadCompound(args []byte) (fh []byte, reads []readArg, ok bool) {
	opsOff, seqArgs, minor, ok := compoundLayout(args)
	if !ok || seqArgs < 0 {
		return nil, nil, false
	}
	pos := opsOff + 4 + seqArgsLen(minor)
	for pos+4 <= len(args) {
		switch be32(args[pos : pos+4]) {
		case opPutfh:
			if fh != nil || pos+8 > len(args) {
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
func readResults(raw []byte, resultsOff, n int) (data [][]byte, ok bool) {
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
	if be32(raw[pos:pos+4]) != opSequence || be32(raw[pos+4:pos+8]) != 0 || len(raw) < pos+44 {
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
		if len(raw) < pos+8 || be32(raw[pos:pos+4]) != opRead || be32(raw[pos+4:pos+8]) != 0 {
			return nil, false
		}
		size := int(be32(raw[pos+12 : pos+16]))
		if size > 1<<20 || len(raw) < pos+16+pad4(size) {
			return nil, false
		}
		data = append(data, raw[pos+16:pos+16+size])
		pos += 16 + pad4(size)
	}
	return data, pos == len(raw)
}
