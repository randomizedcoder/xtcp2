// tools/nfsreplay/pcap_test.go
package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func TestReadPcap(t *testing.T) {
	frames := []packet{{frame: 1, data: []byte("abc")}, {frame: 2, data: []byte("wxyz")}}
	t.Run("little endian", func(t *testing.T) {
		linkType, packets, err := readPcap(bytes.NewReader(pcap(frames...)))
		if err != nil || linkType != linkLinuxSLL || len(packets) != 2 {
			t.Fatalf("link type %d, %d packets, err %v", linkType, len(packets), err)
		}
		for i, p := range packets {
			if p.frame != i+1 || !bytes.Equal(p.data, frames[i].data) {
				t.Errorf("packet %d: frame %d data %q", i, p.frame, p.data)
			}
		}
	})
	t.Run("big endian", func(t *testing.T) {
		linkType, packets, err := readPcap(bytes.NewReader(pcapWith(binary.BigEndian, frames...)))
		if err != nil || linkType != linkLinuxSLL || len(packets) != 2 || string(packets[1].data) != "wxyz" {
			t.Fatalf("link type %d, %d packets, err %v", linkType, len(packets), err)
		}
	})
	t.Run("truncated file", func(t *testing.T) {
		data := pcap(frames...)
		// a file of the header alone is a valid, empty capture
		for _, n := range []int{2, 10, 23, 24, 30, len(data) - 2} {
			_, _, err := readPcap(bytes.NewReader(data[:n]))
			if (err == nil) != (n == 24) {
				t.Errorf("%d bytes: err %v", n, err)
			}
		}
	})
	t.Run("not a pcap", func(t *testing.T) {
		if _, _, err := readPcap(bytes.NewReader([]byte("\x0a\x0d\x0d\x0a"))); err == nil {
			t.Fatal("no error for a pcapng magic")
		}
	})
	t.Run("empty", func(t *testing.T) {
		_, packets, err := readPcap(bytes.NewReader(pcap()))
		if err != nil || len(packets) != 0 {
			t.Fatalf("%d packets, err %v", len(packets), err)
		}
	})
}

func TestParseSegment(t *testing.T) {
	syn := tcp(client, nfsd, 1000, flagSYN, nil)
	data := tcp(nfsd, client, 5000, flagACK, []byte("hello"))
	datagram := udp(client, nfsd, []byte("req"))
	eth := func(ip []byte) []byte { return join(make([]byte, 12), []byte{0x08, 0x00}, ip) }
	nullLE := func(ip []byte) []byte { return join([]byte{2, 0, 0, 0}, ip) }
	nullBE := func(ip []byte) []byte { return join([]byte{0, 0, 0, 2}, ip) }
	sll2 := func(ip []byte) []byte {
		h := make([]byte, 20)
		h[0], h[1] = 0x08, 0x00
		return join(h, ip)
	}
	v6 := udp(client, nfsd, []byte("x"))
	v6[0] = 0x60 // the version nibble: 6
	truncatedIP := syn[:10]
	badIHL := append([]byte(nil), syn...)
	badIHL[0] = 0x4f // claims 60 bytes of header
	// a frame longer than its datagram: 4 bytes of trailer
	trailer := append(append([]byte(nil), data...), 1, 2, 3, 4)
	fragment := tcp(nfsd, client, 5000, flagACK, []byte("hello"))
	fragment[6] = 0x00
	fragment[7] = 0x01 // fragment offset 1: not the first
	shortTCP := tcp(nfsd, client, 5000, flagACK, nil)[:20+19]
	udpLength := udp(client, nfsd, []byte("request"))
	udpLength[24] = 0
	udpLength[25] = 10 // the length field says 2 bytes of payload
	tests := []struct {
		name     string
		linkType uint32
		frame    []byte
		want     func(segment) bool
		wantErr  error
	}{
		{"sll tcp data", linkLinuxSLL, sll(data), func(s segment) bool {
			return s.tcp && s.src.port == 2049 && s.dst.port == 40000 && string(s.payload) == "hello"
		}, nil},
		{"sll tcp syn", linkLinuxSLL, sll(syn), func(s segment) bool { return s.tcp && s.syn && s.seq == 1000 && len(s.payload) == 0 }, nil},
		{"sll2 tcp", linkLinuxSLL2, sll2(data), func(s segment) bool { return s.tcp && string(s.payload) == "hello" }, nil},
		{"ethernet", linkEthernet, eth(datagram), func(s segment) bool { return !s.tcp && string(s.payload) == "req" }, nil},
		{"null little endian", linkNull, nullLE(data), func(s segment) bool { return s.tcp && string(s.payload) == "hello" }, nil},
		{"null big endian", linkNull, nullBE(data), func(s segment) bool { return s.tcp && string(s.payload) == "hello" }, nil},
		{"null not ipv4", linkNull, join([]byte{10, 0, 0, 0}, data), func(s segment) bool { return false }, nil},
		{"synack is not syn", linkLinuxSLL, sll(tcp(nfsd, client, 0, flagSYNACK, nil)), func(s segment) bool { return s.tcp && !s.syn }, nil},
		{"trailer trimmed", linkLinuxSLL, sll(trailer), func(s segment) bool { return string(s.payload) == "hello" }, nil},
		{"not ip", linkLinuxSLL, join(make([]byte, 14), []byte{0x86, 0xdd}, data), func(s segment) bool { return false }, nil},
		{"ipv6 protocol", linkLinuxSLL, sll(v6), func(s segment) bool { return false }, nil},
		{"truncated ip", linkLinuxSLL, sll(truncatedIP), func(s segment) bool { return false }, nil},
		{"bad ihl", linkLinuxSLL, sll(badIHL), func(s segment) bool { return false }, nil},
		{"fragment", linkLinuxSLL, sll(fragment), func(s segment) bool { return false }, nil},
		{"short tcp", linkLinuxSLL, sll(shortTCP), func(s segment) bool { return false }, nil},
		{"udp length field", linkLinuxSLL, sll(udpLength), func(s segment) bool { return !s.tcp && string(s.payload) == "re" }, nil},
		{"empty frame", linkLinuxSLL, nil, func(s segment) bool { return false }, nil},
		{"other protocol", linkLinuxSLL, sll(ipv4(loop, loop, 1, []byte("icmp"))), func(s segment) bool { return false }, nil},
		{"unsupported link type", 105, data, nil, errors.New("unsupported")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			seg, parsed, err := parseSegment(1, tc.linkType, tc.frame)
			if tc.wantErr != nil {
				if err == nil {
					t.Fatalf("no error, got %+v", seg)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if parsed != tc.want(seg) {
				t.Fatalf("parsed %v, segment %+v", parsed, seg)
			}
		})
	}
}
