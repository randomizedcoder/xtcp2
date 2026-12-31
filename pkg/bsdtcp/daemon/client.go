package daemon

import (
	"context"
	"fmt"
	"net"
	"time"
)

// Client fetches replies from the daemon over its unix socket. It is safe
// for concurrent use: every Fetch is its own connection.
type Client struct {
	// Socket is the daemon's unix socket path.
	Socket string
	// Timeout bounds one fetch; zero is 10 seconds.
	Timeout time.Duration
}

// Fetch performs one request/reply cycle and returns the raw sysctl reply
// and when the daemon read it. A reply with a non-OK status is an *Error,
// which errors.Is tells apart with ErrRefused, ErrReadFailed and
// ErrBadRequest.
func (c *Client) Fetch(ctx context.Context) (raw []byte, readAt time.Time, err error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DefaultDeadline
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", c.Socket)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("xtcp2-macd at %s: %w", c.Socket, err)
	}
	// A close that fails after a good reply is a fetch that did not end
	// cleanly, and is reported as such; after a failure it adds nothing.
	defer func() {
		if cerr := conn.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("xtcp2-macd at %s: close: %w", c.Socket, cerr)
		}
	}()
	if dl, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(dl); err != nil {
			return nil, time.Time{}, fmt.Errorf("xtcp2-macd at %s: %w", c.Socket, err)
		}
	}

	if err := WriteRequest(conn); err != nil {
		return nil, time.Time{}, fmt.Errorf("xtcp2-macd at %s: %w", c.Socket, err)
	}
	f, err := ReadFrame(conn)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("xtcp2-macd at %s: %w", c.Socket, err)
	}
	if f.Status != StatusOK {
		return nil, f.ReadAt, &Error{Status: f.Status, Message: string(f.Body)}
	}
	return f.Body, f.ReadAt, nil
}
