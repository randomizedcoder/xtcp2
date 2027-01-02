package nfsrpc

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"net"
	"time"
)

// The client's defaults.
const (
	DefaultTimeout  = 2 * time.Second
	DefaultMaxReply = 1 << 20

	// A UDP reply is one datagram. The buffer is past the largest
	// datagram there is (65,507 bytes), so one is never cut short by it.
	udpReplyBuffer = 65536
)

// ErrNoReply is the server's silence past the budget: nothing that replied
// to the call arrived in time.
var ErrNoReply = errors.New("no reply")

// ErrTooLarge is a reply larger than the client reads.
var ErrTooLarge = errors.New("reply too large")

// Client exchanges calls with one server over one transport.
type Client struct {
	// Network is "udp" or "tcp".
	Network string
	// Addr is the server's, host:port.
	Addr string
	// Timeout is how long one attempt waits for the reply.
	Timeout time.Duration
	// Retries is how many datagrams a call is sent as, in all, over UDP;
	// one when zero. A reply to any of them ends the call.
	Retries int
	// MaxReply is the largest reply read, in bytes.
	MaxReply int
	// NewXID makes a fresh XID; random when nil.
	NewXID func() uint32
}

func (c *Client) timeout() time.Duration {
	if c.Timeout == 0 {
		return DefaultTimeout
	}
	return c.Timeout
}

func (c *Client) maxReply() int {
	if c.MaxReply == 0 {
		return DefaultMaxReply
	}
	return c.MaxReply
}

// xid makes a fresh XID, from the caller's source or from the system's.
func (c *Client) xid() (uint32, error) {
	if c.NewXID != nil {
		return c.NewXID(), nil
	}
	var b [4]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		return 0, fmt.Errorf("an XID: %w", err)
	}
	return binary.BigEndian.Uint32(b[:]), nil
}

// Exchange sends the call and returns the reply to it: ErrNoReply when
// the server stays silent for the whole budget.
func (c *Client) Exchange(ctx context.Context, call Call) (Reply, error) {
	return c.ExchangeWire(ctx, call.wire())
}

// ExchangeWire is Exchange for a call as the wire has it: its credential
// by flavor and body, as a capture holds it.
func (c *Client) ExchangeWire(ctx context.Context, call WireCall) (Reply, error) {
	switch c.Network {
	case "udp":
		return c.exchangeUDP(ctx, call)
	case "tcp":
		return c.exchangeTCP(ctx, call)
	case "":
		return Reply{}, errors.New("no network: udp or tcp")
	default:
		return Reply{}, fmt.Errorf("unknown network %q: udp or tcp", c.Network)
	}
}

// dial opens the connection to the server.
func (c *Client) dial(ctx context.Context, network string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, network, c.Addr)
}

func (c *Client) exchangeUDP(ctx context.Context, call WireCall) (reply Reply, err error) {
	conn, err := c.dial(ctx, "udp")
	if err != nil {
		return Reply{}, err
	}
	defer closeRecording(conn, &err)
	xid, err := c.xid()
	if err != nil {
		return Reply{}, err
	}
	msg := MarshalWire(xid, call)
	buf := make([]byte, udpReplyBuffer)
	for sent := 0; ; sent++ {
		if _, err = conn.Write(msg); err != nil {
			return Reply{}, err
		}
		reply, err = readDatagram(conn, buf, be32(msg), c.timeout())
		if !errors.Is(err, ErrNoReply) || sent+1 >= max(c.Retries, 1) {
			return reply, err
		}
	}
}

// closeRecording closes the connection, and lets a failure to do so be
// the exchange's error when nothing else was.
func closeRecording(conn net.Conn, err *error) {
	if cerr := conn.Close(); cerr != nil {
		*err = errors.Join(*err, cerr)
	}
}

// readDatagram reads datagrams until the one that replies to the call whose
// XID is XID, or the timeout.
func readDatagram(conn net.Conn, buf []byte, xid uint32, timeout time.Duration) (Reply, error) {
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return Reply{}, err
	}
	for {
		n, err := conn.Read(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return Reply{}, ErrNoReply
			}
			return Reply{}, err
		}
		// a datagram that is not the reply — too short to be one, or
		// another call's — is left alone
		if n < 4 || be32(buf) != xid {
			continue
		}
		return ParseReply(buf[:n])
	}
}

func (c *Client) exchangeTCP(ctx context.Context, call WireCall) (reply Reply, err error) {
	conn, err := c.dial(ctx, "tcp")
	if err != nil {
		return Reply{}, err
	}
	defer closeRecording(conn, &err)
	xid, err := c.xid()
	if err != nil {
		return Reply{}, err
	}
	msg := MarshalWire(xid, call)
	if err = writeRecord(conn, msg); err != nil {
		return Reply{}, err
	}
	if err = conn.SetReadDeadline(time.Now().Add(c.timeout())); err != nil {
		return Reply{}, err
	}
	var wire []byte
	if wire, err = readRecord(conn, c.maxReply()); err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return Reply{}, ErrNoReply
		}
		return Reply{}, err
	}
	if reply, err = ParseReply(wire); err != nil {
		return Reply{}, err
	}
	if reply.XID != be32(msg) {
		return Reply{}, malformed("a reply to XID %#x, the call's is %#x", reply.XID, be32(msg))
	}
	return reply, nil
}

// A record's header: its length in the low 31 bits, and the last-fragment
// mark in the top one (RFC 5531 section 11).
const recordLast = 1 << 31

// writeRecord writes MSG to the stream as one record: one fragment that
// is the last.
func writeRecord(w io.Writer, msg []byte) error {
	var header [4]byte
	binary.BigEndian.PutUint32(header[:], recordLast|uint32(len(msg)))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	_, err := w.Write(msg)
	return err
}

// readRecord reads one record from the stream, over as many fragments as
// it comes, and fails with ErrTooLarge past MAX bytes.
func readRecord(r io.Reader, limit int) ([]byte, error) {
	var header [4]byte
	msg := make([]byte, 0, 1024)
	for {
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return nil, err
		}
		word := binary.BigEndian.Uint32(header[:])
		n := int(word &^ recordLast)
		if n > limit-len(msg) {
			return nil, fmt.Errorf("%w: a record over %d bytes", ErrTooLarge, limit)
		}
		start := len(msg)
		msg = append(msg, make([]byte, n)...)
		if _, err := io.ReadFull(r, msg[start:]); err != nil {
			return nil, err
		}
		if word&recordLast != 0 {
			return msg, nil
		}
	}
}
