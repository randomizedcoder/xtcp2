// Package daemon is the privilege-separation boundary of the macOS
// collector. net.inet.tcp.pcblist_n lists nothing for an unprivileged
// caller on macOS 27, so the one privileged read lives in a small daemon
// (cmd/xtcp2-macd) that runs as root and does nothing else; the collector
// (cmd/xtcp2-mac) fetches from it as an ordinary user and keeps the parsing,
// mapping and shipping on its own side.
//
// The wire format is deliberately dull: the client sends one byte, the
// protocol version, and the server answers with a fixed header and the raw
// sysctl reply, byte for byte as the kernel produced it. The daemon holds no
// parser and the client parses with the code the fixtures test.
package daemon

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// ProtocolVersion is the one byte a client sends before a reply.
const ProtocolVersion byte = 1

// Frame status codes.
const (
	// StatusOK: the payload is one raw pcblist_n reply, read at ReadAt.
	StatusOK uint32 = 0
	// StatusReadFailed: the privileged read failed; the payload is why.
	StatusReadFailed uint32 = 1
	// StatusBadRequest: the request was not one byte holding ProtocolVersion.
	StatusBadRequest uint32 = 2
	// StatusRefused: the caller is not on the daemon's access list.
	StatusRefused uint32 = 3
	// StatusUnprivileged: the daemon itself is not root, so the kernel
	// would show it an empty list. It says so instead of passing that on.
	StatusUnprivileged uint32 = 4
)

const (
	magic     = "XTMD" // a reply from something else on that path fails fast
	headerLen = 4 + 4 + 4 + 8 + 4
	// MaxPayload bounds what a client will read. The reply is 48 bytes plus
	// 616 per PCB, so a host with a million TCP sockets stays far below it.
	MaxPayload = 1 << 30
)

// Errors of the wire format.
var (
	ErrBadMagic   = errors.New("xtcp2-macd reply: not an xtcp2-macd reply")
	ErrBadVersion = errors.New("xtcp2-macd reply: protocol version")
	ErrTooLarge   = errors.New("xtcp2-macd reply: length above the cap")
)

// Frame is one reply: a status, when the daemon read the sysctl, and the
// payload. With StatusOK the payload is the raw reply; with any other status
// it is a UTF-8 message saying what went wrong.
type Frame struct {
	Status uint32
	ReadAt time.Time
	Body   []byte
}

// Error is a reply with a non-OK status, as the client sees it.
type Error struct {
	Status  uint32
	Message string
}

func (e *Error) Error() string {
	return fmt.Sprintf("xtcp2-macd: %s (status %d)", e.Message, e.Status)
}

// Is lets errors.Is(err, daemon.ErrRefused) match the status.
func (e *Error) Is(target error) bool {
	t, ok := target.(*statusError)
	return ok && t.status == e.Status
}

type statusError struct {
	status uint32
	name   string
}

func (e *statusError) Error() string { return e.name }

// ErrRefused, ErrReadFailed, ErrBadRequest and ErrUnprivileged are what
// errors.Is matches against the status of a failed fetch. A Reader that
// returns an error wrapping ErrUnprivileged gets StatusUnprivileged.
var (
	ErrRefused      = &statusError{StatusRefused, "xtcp2-macd refused the caller"}
	ErrReadFailed   = &statusError{StatusReadFailed, "xtcp2-macd could not read the PCB list"}
	ErrBadRequest   = &statusError{StatusBadRequest, "xtcp2-macd did not understand the request"}
	ErrUnprivileged = &statusError{StatusUnprivileged, "xtcp2-macd is not running as root"}
)

// WriteRequest sends the client's one byte.
func WriteRequest(w io.Writer) error {
	_, err := w.Write([]byte{ProtocolVersion})
	return err
}

// ReadRequest reads the client's one byte.
func ReadRequest(r io.Reader) error {
	var b [1]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return err
	}
	if b[0] != ProtocolVersion {
		return fmt.Errorf("%w: %d", ErrBadVersion, b[0])
	}
	return nil
}

// WriteFrame writes one reply.
func WriteFrame(w io.Writer, f Frame) error {
	var h [headerLen]byte
	copy(h[0:], magic)
	binary.LittleEndian.PutUint32(h[4:], uint32(ProtocolVersion))
	binary.LittleEndian.PutUint32(h[8:], f.Status)
	if !f.ReadAt.IsZero() {
		binary.LittleEndian.PutUint64(h[12:], uint64(f.ReadAt.UnixNano()))
	}
	binary.LittleEndian.PutUint32(h[20:], uint32(len(f.Body)))
	if _, err := w.Write(h[:]); err != nil {
		return err
	}
	_, err := w.Write(f.Body)
	return err
}

// ReadFrame reads one reply. A zero read time is kept as the zero Time.
func ReadFrame(r io.Reader) (Frame, error) {
	var h [headerLen]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return Frame{}, err
	}
	if string(h[:4]) != magic {
		return Frame{}, ErrBadMagic
	}
	if v := binary.LittleEndian.Uint32(h[4:]); v != uint32(ProtocolVersion) {
		return Frame{}, fmt.Errorf("%w: %d", ErrBadVersion, v)
	}
	f := Frame{Status: binary.LittleEndian.Uint32(h[8:])}
	if ns := binary.LittleEndian.Uint64(h[12:]); ns != 0 {
		f.ReadAt = time.Unix(0, int64(ns))
	}
	n := binary.LittleEndian.Uint32(h[20:])
	if n > MaxPayload {
		return Frame{}, fmt.Errorf("%w: %d bytes", ErrTooLarge, n)
	}
	if n > 0 {
		f.Body = make([]byte, n)
		if _, err := io.ReadFull(r, f.Body); err != nil {
			return Frame{}, err
		}
	}
	return f, nil
}
