// tools/nfsreplay/stream_test.go
package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestRebuildTCP(t *testing.T) {
	seg := func(frame int, seq uint32, payload string) segment {
		return segment{frame: frame, seq: seq, payload: []byte(payload)}
	}
	tests := []struct {
		name      string
		segments  []segment
		wantData  string
		wantSpans []span
		wantErr   string
	}{
		{"in order", []segment{seg(1, 100, "abc"), seg(2, 103, "defgh")}, "abcdefgh", []span{{0, 3, 1}, {3, 8, 2}}, ""},
		{"no data", []segment{seg(1, 100, "")}, "", nil, ""},
		{"retransmission", []segment{seg(1, 100, "abc"), seg(2, 103, "def"), seg(3, 103, "def")}, "abcdef", []span{{0, 3, 1}, {3, 6, 2}}, ""},
		{"longer retransmission", []segment{seg(1, 100, "abc"), seg(2, 103, "de"), seg(3, 100, "abcdef")}, "abcdef", []span{{0, 3, 1}, {3, 6, 3}}, ""},
		{"captured out of order", []segment{seg(1, 103, "def"), seg(2, 100, "abc")}, "abcdef", []span{{0, 3, 2}, {3, 6, 1}}, ""},
		{"gap", []segment{seg(1, 100, "abc"), seg(2, 107, "xyz")}, "", nil, "4 bytes missing before offset 3"},
		{"sequence wrap", []segment{seg(1, 0xfffffff0, "abc"), seg(2, 0xfffffff3, "def")}, "abcdef", []span{{0, 3, 1}, {3, 6, 2}}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := &direction{segments: tc.segments}
			err := d.rebuildTCP()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(d.data) != tc.wantData || !reflect.DeepEqual(d.spans, tc.wantSpans) {
				t.Fatalf("data %q spans %v, want %q %v", d.data, d.spans, tc.wantData, tc.wantSpans)
			}
			for off := 0; off < len(d.data); off++ {
				frame := 0
				for _, s := range tc.wantSpans {
					if off >= s.from && off < s.to {
						frame = s.frame
					}
				}
				if d.frameAt(off) != frame {
					t.Fatalf("frameAt(%d) = %d, want %d", off, d.frameAt(off), frame)
				}
			}
		})
	}
}

func TestBuildStreams(t *testing.T) {
	mountd := endpoint{ip: loop, port: 3000}
	kerberos := endpoint{ip: loop, port: 88}
	syn := packet{2, sll(tcp(client, nfsd, 1000, flagSYN, nil))}
	synAck := packet{3, sll(tcp(nfsd, client, 5000, flagSYNACK, nil))}
	hello := packet{4, sll(tcp(client, nfsd, 1001, flagACK, []byte("hello")))}
	hi := packet{5, sll(tcp(nfsd, client, 5001, flagACK, []byte("hi")))}
	tests := []struct {
		name        string
		packets     []packet
		wantStreams int
		wantMarkers []marker
		check       func(t *testing.T, streams []*stream)
		wantErr     string
	}{
		{"one connection and one conversation", []packet{
			{1, sll(udp(markerS, markerD, []byte("mount")))}, syn, synAck, hello, hi,
			{6, sll(udp(client, mountd, []byte("mnt")))}, {7, sll(udp(mountd, client, []byte("ok")))},
		}, 2, []marker{{1, "mount"}}, func(t *testing.T, s []*stream) {
			conn, conv := s[0], s[1]
			if conn.udp || conn.initiator != client || conn.responder != nfsd || string(conn.c2s.data) != "hello" || string(conn.s2c.data) != "hi" {
				t.Fatalf("connection %+v", conn)
			}
			if !conv.udp || conv.initiator != client || conv.responder != mountd || len(conv.c2s.datagrams) != 1 || string(conv.s2c.datagrams[0].payload) != "ok" {
				t.Fatalf("conversation %+v", conv)
			}
			if ports := serverPorts(&capture{streams: s}); len(ports["tcp"]) != 1 || !ports["tcp"][2049] || len(ports["udp"]) != 1 || !ports["udp"][3000] {
				t.Fatalf("server ports %v", ports)
			}
		}, ""},
		{"no SYN was captured", []packet{hello, hi}, 1, nil, func(t *testing.T, s []*stream) {
			if s[0].initiator != client || string(s[0].c2s.data) != "hello" {
				t.Fatalf("the first packet's sender should be the initiator: %+v", s[0])
			}
		}, ""},
		{"a server that never answered", []packet{syn, synAck, hello}, 1, nil, func(t *testing.T, s []*stream) {
			// the server's direction exists, for its SYN-ACK, but holds no bytes
			if s[0].s2c == nil || len(s[0].s2c.data) != 0 || s[0].responder != nfsd {
				t.Fatalf("stream %+v", s[0])
			}
		}, ""},
		{"a hole in the stream", []packet{
			syn, synAck, hello,
			{5, sll(tcp(nfsd, client, 5001, flagACK, []byte("hi")))},
			{6, sll(tcp(nfsd, client, 5010, flagACK, []byte("late")))},
		}, 0, nil, nil, "bytes missing before offset"},
		{"kerberos is not RPC", []packet{
			{1, sll(udp(client, kerberos, []byte{0, 0, 0, 0xbe, 0x0a, 0x01}))},
			{2, sll(udp(kerberos, client, []byte{0, 0, 0, 0x11, 0x0b}))},
		}, 1, nil, func(t *testing.T, s []*stream) {
			if s[0].isRPC() {
				t.Fatal("a Kerberos exchange parsed as RPC")
			}
		}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for i := range tc.packets {
				tc.packets[i].frame = i + 1
			}
			streams, markers, err := buildStreams(tc.packets, linkLinuxSLL)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(streams) != tc.wantStreams {
				t.Fatalf("%d streams, want %d", len(streams), tc.wantStreams)
			}
			if !reflect.DeepEqual(markers, tc.wantMarkers) {
				t.Fatalf("markers %v, want %v", markers, tc.wantMarkers)
			}
			if tc.check != nil {
				tc.check(t, streams)
			}
		})
	}
}
