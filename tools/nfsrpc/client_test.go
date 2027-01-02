package nfsrpc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// The test client's budget: long enough for a loopback, short enough that
// the rows that wait for silence finish quickly.
const testTimeout = 150 * time.Millisecond

// acceptedTo is a reply to the call of XID: accepted, with RESULTS as hex.
func acceptedTo(call []byte, results string) []byte {
	return append(append([]byte{}, call[:4]...),
		hx("00000001 00000000 00000000 00000000 00000000 "+results)...)
}

// testCall is one call: NFSv3's GETATTR, by a root with no extra groups.
func testCall() Call {
	return Call{
		Program: 100003, Version: 3, Proc: 1,
		Auth: Sys(1, "cap", 0, 0),
		Args: hx("00000004 01020304"),
	}
}

// testClient is a client for the server at ADDR, with a fixed XID.
func testClient(network, addr string) *Client {
	return &Client{
		Network: network, Addr: addr, Timeout: testTimeout,
		NewXID: func() uint32 { return 0x0a0b0c0d },
	}
}

// udpServer answers each datagram with what HANDLER says for the Nth one
// received: the datagrams to send back, or none to drop it.
func udpServer(t *testing.T, handler func(n int32, req []byte) (replies [][]byte)) (addr string, received *atomic.Int32) {
	t.Helper()
	pc, err := new(net.ListenConfig).ListenPacket(context.Background(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pc.Close(); err != nil {
			t.Error(err)
		}
	})
	received = &atomic.Int32{}
	go func() {
		buf := make([]byte, udpReplyBuffer)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			for _, r := range handler(received.Add(1), buf[:n]) {
				if _, err := pc.WriteTo(r, from); err != nil {
					return
				}
			}
		}
	}()
	return pc.LocalAddr().String(), received
}

// request is one record as a server read it: the header's word and the
// message.
type request struct {
	word uint32
	msg  []byte
}

// tcpServer accepts one connection, reads one record as the client wrote
// it, and writes what HANDLER says — raw bytes, fragments and all — before
// closing.
func tcpServer(t *testing.T, handler func(word uint32, msg []byte) (writes [][]byte)) (addr string, got *atomic.Pointer[request]) {
	t.Helper()
	l, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	got = &atomic.Pointer[request]{}
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() {
			if cerr := conn.Close(); cerr != nil {
				return
			}
		}()
		var header [4]byte
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return
		}
		word := binary.BigEndian.Uint32(header[:])
		msg := make([]byte, word&^recordLast)
		if _, err := io.ReadFull(conn, msg); err != nil {
			return
		}
		got.Store(&request{word: word, msg: msg})
		for _, w := range handler(word, msg) {
			if _, err := conn.Write(w); err != nil {
				return
			}
		}
	}()
	return l.Addr().String(), got
}

// fragment splits MSG into records' fragments of LEN bytes each, the last
// one marked.
func fragment(msg []byte, lens ...int) (out [][]byte) {
	var header [4]byte
	for _, n := range lens {
		last := uint32(0)
		if n >= len(msg) {
			n, last = len(msg), recordLast
		}
		binary.BigEndian.PutUint32(header[:], last|uint32(n))
		out = append(out, append(append([]byte{}, header[:]...), msg[:n]...))
		msg = msg[n:]
	}
	if len(msg) != 0 {
		panic("fragment: the lengths do not cover the message")
	}
	return out
}

func TestExchangeTCP(t *testing.T) {
	rows := []struct {
		description string
		maxReply    int
		handler     func(word uint32, msg []byte) [][]byte
		wantErr     error
		wantResults []byte
	}{
		{
			"positive: one record back, with results",
			0,
			func(_ uint32, msg []byte) [][]byte {
				return fragment(acceptedTo(msg, "00000001deadbeef"), 40)
			},
			nil,
			hx("00000001deadbeef"),
		},
		{
			"corner: the reply comes in two fragments",
			0,
			func(_ uint32, msg []byte) [][]byte {
				return fragment(acceptedTo(msg, "00000001deadbeef"), 7, 40)
			},
			nil,
			hx("00000001deadbeef"),
		},
		{
			"boundary: the reply ends with an empty last fragment",
			0,
			func(_ uint32, msg []byte) [][]byte {
				return fragment(acceptedTo(msg, ""), 36, 0)
			},
			nil,
			[]byte{},
		},
		{
			"negative: a reply over the client's limit",
			64,
			func(_ uint32, msg []byte) [][]byte {
				return fragment(acceptedTo(msg, "00000001"+string(bytes.Repeat([]byte("ab"), 64))), 200)
			},
			ErrTooLarge,
			nil,
		},
		{
			"negative: a reply to another call",
			0,
			func(_ uint32, _ []byte) [][]byte {
				return fragment(acceptedTo(hx("ffffffff"), ""), 36)
			},
			ErrMessage,
			nil,
		},
		{
			"negative: a reply the protocol does not have",
			0,
			func(_ uint32, msg []byte) [][]byte {
				return fragment(append(append([]byte{}, msg[:4]...), hx("00000001 00000007")...), 12)
			},
			ErrMessage,
			nil,
		},
		{
			"negative: the server closes the connection without replying",
			0,
			func(uint32, []byte) [][]byte { return nil },
			io.EOF,
			nil,
		},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			addr, got := tcpServer(t, row.handler)
			c := testClient("tcp", addr)
			c.MaxReply = row.maxReply
			reply, err := c.Exchange(context.Background(), testCall())
			if !errors.Is(err, row.wantErr) {
				t.Fatalf("error = %v, want %v", err, row.wantErr)
			}
			r := got.Load()
			if r == nil {
				t.Fatal("the server read no record")
			}
			// whatever the reply, the call is one record marked last
			call := testCall().Marshal(0x0a0b0c0d)
			if r.word != recordLast|uint32(len(call)) || !bytes.Equal(r.msg, call) {
				t.Errorf("the server read a record of word %#x and %d bytes; want %#x and the call, %d bytes",
					r.word, len(r.msg), recordLast|uint32(len(call)), len(call))
			}
			if row.wantErr == nil {
				if !reply.Accepted || reply.AcceptStat != Success || !bytes.Equal(reply.Results, row.wantResults) {
					t.Errorf("reply = %+v, want accepted with results %x", reply, row.wantResults)
				}
			}
		})
	}
}

func TestExchangeUDP(t *testing.T) {
	rows := []struct {
		description string
		retries     int
		handler     func(n int32, req []byte) (replies [][]byte)
		wantErr     error
		wantSent    int32
	}{
		{
			"positive: one datagram back",
			0,
			func(_ int32, req []byte) [][]byte { return [][]byte{acceptedTo(req, "00000001deadbeef")} },
			nil, 1,
		},
		{
			"corner: another call's reply arrives first",
			0,
			func(_ int32, req []byte) [][]byte {
				return [][]byte{acceptedTo(hx("ffffffff"), ""), acceptedTo(req, "00000001deadbeef")}
			},
			nil, 1,
		},
		{
			"corner: a datagram too short to be a reply arrives first",
			0,
			func(_ int32, req []byte) [][]byte { return [][]byte{{1}, acceptedTo(req, "00000001deadbeef")} },
			nil, 1,
		},
		{
			"boundary: three sends, the first two dropped",
			3,
			func(n int32, req []byte) [][]byte {
				if n < 3 {
					return nil
				}
				return [][]byte{acceptedTo(req, "00000001deadbeef")}
			},
			nil, 3,
		},
		{
			"negative: silence, through every retry",
			2,
			func(int32, []byte) [][]byte { return nil },
			ErrNoReply, 2,
		},
		{
			"negative: a reply the protocol does not have",
			0,
			func(_ int32, req []byte) [][]byte {
				return [][]byte{append(append([]byte{}, req[:4]...), hx("00000001 00000007")...)}
			},
			ErrMessage, 1,
		},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			addr, received := udpServer(t, row.handler)
			c := testClient("udp", addr)
			c.Retries = row.retries
			reply, err := c.Exchange(context.Background(), testCall())
			if !errors.Is(err, row.wantErr) {
				t.Fatalf("error = %v, want %v", err, row.wantErr)
			}
			if n := received.Load(); n != row.wantSent {
				t.Errorf("the server received %d datagrams, want %d", n, row.wantSent)
			}
			if row.wantErr == nil && !bytes.Equal(reply.Results, hx("00000001deadbeef")) {
				t.Errorf("reply = %+v, want accepted with results", reply)
			}
		})
	}
}

func TestExchangeUnknownNetwork(t *testing.T) {
	for _, network := range []string{"", "sctp"} {
		_, err := (&Client{Network: network}).Exchange(context.Background(), testCall())
		if err == nil {
			t.Errorf("network %q: exchanged, want an error", network)
		}
	}
}

// TestXIDsAreFresh checks that a client with no XID source of its own does
// not send every call under one XID.
func TestXIDsAreFresh(t *testing.T) {
	c := &Client{}
	first, err := c.xid()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		x, err := c.xid()
		if err != nil {
			t.Fatal(err)
		}
		if x != first {
			return
		}
	}
	t.Fatalf("nine XIDs of one client were all %#x", first)
}
