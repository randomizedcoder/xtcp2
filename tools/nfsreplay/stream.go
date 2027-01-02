// tools/nfsreplay/stream.go
//
// The TCP connections and UDP conversations of a capture, rebuilt in capture
// order into the byte streams the RPC messages are found in.
package main

import (
	"fmt"
	"sort"
)

// markerPort is the port the capture's phase markers go to; nothing listens
// on it (nix/kernel/nfs-capture.nix and its workload.sh).
const markerPort = 65530

// marker is one phase marker: the datagram the workload sends before a step,
// naming it.
type marker struct {
	frame int
	text  string
}

// span says which frame carries the bytes [from, to) of a direction.
type span struct {
	from, to int
	frame    int
}

// direction is one way of a stream.
type direction struct {
	// TCP: the segments as collected, until rebuildTCP has laid them out.
	segments []segment
	// TCP: the payload bytes in sequence order.
	data  []byte
	spans []span
	// UDP: the datagrams, each a message of its own.
	datagrams []segment
}

// frameAt returns the frame carrying the byte at offset off.
func (d *direction) frameAt(off int) int {
	for _, s := range d.spans {
		if off < s.to {
			return s.frame
		}
	}
	if n := len(d.spans); n > 0 {
		return d.spans[n-1].frame
	}
	return 0
}

// rebuildTCP lays a direction's segments out in sequence order. The capture
// was taken on a loopback with nothing between the two ends, so the bytes
// arrive in order; a retransmission repeats bytes already laid out and is
// dropped, and a hole is an error, since every offset after it would be
// wrong.
func (d *direction) rebuildTCP() error {
	base, haveBase := uint32(0), false
	for _, seg := range d.segments {
		if len(seg.payload) > 0 {
			base, haveBase = seg.seq, true
			break
		}
	}
	if !haveBase {
		return nil
	}
	ordered := append([]segment(nil), d.segments...)
	offset := func(s segment) int64 { return int64(int32(s.seq - base)) }
	// data captured before the base segment, out of order, lies at a
	// negative offset: move the base back to the earliest data
	lowest := int64(0)
	for _, seg := range ordered {
		if len(seg.payload) > 0 && offset(seg) < lowest {
			lowest = offset(seg)
		}
	}
	base += uint32(int32(lowest))
	sort.SliceStable(ordered, func(i, j int) bool { return offset(ordered[i]) < offset(ordered[j]) })
	var pos int64
	for _, seg := range ordered {
		n := int64(len(seg.payload))
		if n == 0 {
			continue
		}
		o := offset(seg)
		if o+n <= pos {
			continue
		}
		if o > pos {
			return fmt.Errorf("%d bytes missing before offset %d", o-pos, pos)
		}
		start := len(d.data)
		d.data = append(d.data, seg.payload[pos-o:]...)
		pos = o + n
		d.spans = append(d.spans, span{from: start, to: len(d.data), frame: seg.frame})
	}
	d.segments = nil
	return nil
}

// stream is one TCP connection or one UDP conversation. The initiator opened
// it and is the client in every capture here: its bytes are c2s, the
// responder's s2c.
type stream struct {
	id  int
	udp bool
	// segments and synFrom are the collected packets, until finish runs.
	segments  []segment
	synFrom   *endpoint
	initiator endpoint
	// responder is the other end: the server, whose ports the replay binds.
	responder endpoint
	c2s, s2c  *direction
}

func (s *stream) add(seg segment) {
	if seg.syn && s.synFrom == nil {
		src := seg.src
		s.synFrom = &src
	}
	s.segments = append(s.segments, seg)
}

// finish names the two ends and lays out the bytes. A connection's initiator
// is the side whose SYN was captured; a UDP conversation's, the sender of
// its first datagram, which is the client's request.
func (s *stream) finish(first endpoint) error {
	s.initiator = first
	if s.synFrom != nil {
		s.initiator = *s.synFrom
	}
	bySender := map[endpoint]*direction{}
	for _, seg := range s.segments {
		dir := bySender[seg.src]
		if dir == nil {
			dir = &direction{}
			bySender[seg.src] = dir
		}
		if s.udp {
			dir.datagrams = append(dir.datagrams, seg)
		} else {
			dir.segments = append(dir.segments, seg)
		}
	}
	s.responder = s.segments[0].dst
	s.segments = nil
	for src, dir := range bySender {
		if !s.udp {
			if err := dir.rebuildTCP(); err != nil {
				return fmt.Errorf("stream %d, %s: %w", s.id, src, err)
			}
		}
		if src == s.initiator {
			s.c2s = dir
		} else {
			s.s2c = dir
			s.responder = src
		}
	}
	return nil
}

// connKey identifies a connection or a conversation by its two ends,
// whichever way each packet was going.
type connKey struct{ a, b endpoint }

func endpointLess(x, y endpoint) bool {
	for i := 0; i < 4; i++ {
		if x.ip[i] != y.ip[i] {
			return x.ip[i] < y.ip[i]
		}
	}
	return x.port < y.port
}

func connKeyOf(x, y endpoint) connKey {
	if endpointLess(y, x) {
		x, y = y, x
	}
	return connKey{a: x, b: y}
}

func (e endpoint) String() string {
	return fmt.Sprintf("%d.%d.%d.%d:%d", e.ip[0], e.ip[1], e.ip[2], e.ip[3], e.port)
}

// buildStreams groups the packets into streams, numbered in order of first
// packet, and collects the markers.
func buildStreams(packets []packet, linkType uint32) (streams []*stream, markers []marker, err error) {
	byConn := map[connKey]*stream{}
	for _, p := range packets {
		seg, ok, err := parseSegment(p.frame, linkType, p.data)
		if err != nil {
			return nil, nil, fmt.Errorf("frame %d: %w", p.frame, err)
		}
		if !ok {
			continue
		}
		if !seg.tcp && seg.dst.port == markerPort {
			markers = append(markers, marker{frame: p.frame, text: string(seg.payload)})
			continue
		}
		key := connKeyOf(seg.src, seg.dst)
		s := byConn[key]
		if s == nil {
			s = &stream{id: len(streams), udp: !seg.tcp}
			byConn[key] = s
			streams = append(streams, s)
		}
		s.add(seg)
	}
	for _, s := range streams {
		first := s.segments[0].src
		if err := s.finish(first); err != nil {
			return nil, nil, err
		}
	}
	return streams, markers, nil
}
