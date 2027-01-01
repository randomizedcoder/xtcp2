// tools/nfsreplay/pcap.go
//
// The classic pcap format, and the parts of its packets the index needs:
// IPv4 carrying TCP or UDP, with just enough of each to rebuild the byte
// streams and find the RPC messages in them.
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Link-layer types of the captures: tcpdump on a Linux loopback (the NULL
// header or the "cooked" ones), and Ethernet for a capture taken elsewhere.
const (
	linkNull      = 0
	linkEthernet  = 1
	linkLinuxSLL  = 113
	linkLinuxSLL2 = 276
)

var ethertypeIPv4 = []byte{0x08, 0x00}

// packet is one captured frame, in capture order.
type packet struct {
	frame int // 1-based, as tshark numbers frames
	data  []byte
}

// readPcap reads a classic pcap file, tcpdump's default format. The byte
// order and the timestamp unit come from the magic number; the timestamps
// themselves are not used, since the frame order is the capture's order.
func readPcap(r io.Reader) (linkType uint32, packets []packet, err error) {
	var header [24]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, fmt.Errorf("pcap header: %w", err)
	}
	var order binary.ByteOrder = binary.BigEndian
	switch binary.BigEndian.Uint32(header[0:4]) {
	case 0xa1b2c3d4, 0xa1b23c4d:
	case 0xd4c3b2a1, 0x4d3cb2a1:
		order = binary.LittleEndian
	default:
		return 0, nil, fmt.Errorf("not a pcap file: magic %08x", binary.BigEndian.Uint32(header[0:4]))
	}
	linkType = order.Uint32(header[20:24])
	var record [16]byte
	for {
		if _, err := io.ReadFull(r, record[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return linkType, packets, nil
			}
			return 0, nil, fmt.Errorf("record %d header: %w", len(packets)+1, err)
		}
		n := int(order.Uint32(record[8:12]))
		if n > 1<<24 {
			return 0, nil, fmt.Errorf("record %d: implausible captured length %d", len(packets)+1, n)
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(r, data); err != nil {
			return 0, nil, fmt.Errorf("record %d data: %w", len(packets)+1, err)
		}
		packets = append(packets, packet{frame: len(packets) + 1, data: data})
	}
}

// endpoint is an address and a port.
type endpoint struct {
	ip   [4]byte
	port uint16
}

// segment is one TCP or UDP payload as captured: the unit the streams are
// rebuilt from.
type segment struct {
	frame    int
	src, dst endpoint
	tcp      bool
	seq      uint32 // TCP only
	syn      bool   // TCP only: a SYN without an ACK, which the side opening the connection sends
	payload  []byte
}

// parseSegment strips the link, IP and transport headers of one frame. ok is
// false for anything that is not an unfragmented IPv4 packet carrying TCP or
// UDP.
func parseSegment(frame int, linkType uint32, data []byte) (seg segment, ok bool, err error) {
	var ip []byte
	switch linkType {
	case linkNull:
		if len(data) < 4 {
			return segment{}, false, nil
		}
		// the family is a host-order int32: 2 is AF_INET in either byte order
		if data[0] != 2 && data[3] != 2 {
			return segment{}, false, nil
		}
		ip = data[4:]
	case linkEthernet:
		if len(data) < 14 || !bytes.Equal(data[12:14], ethertypeIPv4) {
			return segment{}, false, nil
		}
		ip = data[14:]
	case linkLinuxSLL:
		if len(data) < 16 || !bytes.Equal(data[14:16], ethertypeIPv4) {
			return segment{}, false, nil
		}
		ip = data[16:]
	case linkLinuxSLL2:
		if len(data) < 20 || !bytes.Equal(data[0:2], ethertypeIPv4) {
			return segment{}, false, nil
		}
		ip = data[20:]
	default:
		return segment{}, false, fmt.Errorf("unsupported link-layer type %d", linkType)
	}

	if len(ip) < 20 || ip[0]>>4 != 4 {
		return segment{}, false, nil
	}
	ihl := int(ip[0]&0x0f) * 4
	if ihl < 20 || len(ip) < ihl {
		return segment{}, false, nil
	}
	// the captured frame can be longer than the datagram (a trailer)
	if total := int(binary.BigEndian.Uint16(ip[2:4])); total >= ihl && total <= len(ip) {
		ip = ip[:total]
	}
	// a fragment other than the first carries no transport header
	if binary.BigEndian.Uint16(ip[6:8])&0x3fff != 0 {
		return segment{}, false, nil
	}
	seg = segment{frame: frame}
	copy(seg.src.ip[:], ip[12:16])
	copy(seg.dst.ip[:], ip[16:20])
	transport := ip[ihl:]
	switch ip[9] {
	case 6: // TCP
		if len(transport) < 20 {
			return segment{}, false, nil
		}
		offset := int(transport[12]>>4) * 4
		if offset < 20 || len(transport) < offset {
			return segment{}, false, nil
		}
		seg.tcp = true
		seg.src.port = binary.BigEndian.Uint16(transport[0:2])
		seg.dst.port = binary.BigEndian.Uint16(transport[2:4])
		seg.seq = binary.BigEndian.Uint32(transport[4:8])
		flags := transport[13]
		seg.syn = flags&0x02 != 0 && flags&0x10 == 0
		seg.payload = transport[offset:]
	case 17: // UDP
		if len(transport) < 8 {
			return segment{}, false, nil
		}
		seg.src.port = binary.BigEndian.Uint16(transport[0:2])
		seg.dst.port = binary.BigEndian.Uint16(transport[2:4])
		seg.payload = transport[8:]
		if length := int(binary.BigEndian.Uint16(transport[4:6])) - 8; length >= 0 && length <= len(seg.payload) {
			seg.payload = seg.payload[:length]
		}
	default:
		return segment{}, false, nil
	}
	return seg, true, nil
}
