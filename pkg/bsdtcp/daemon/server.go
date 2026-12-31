package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Reader is the privileged read: one raw reply, or the error that stopped
// it. The daemon calls it once per request and never looks inside.
type Reader func() (raw []byte, err error)

// Defaults for a Server.
const (
	DefaultSocket   = "/var/run/xtcp2-macd.sock"
	DefaultGroup    = "admin"
	DefaultDeadline = 10 * time.Second
)

// Server serves the raw reply over a unix socket. Its whole surface is the
// listen, the peer check, one Reader call and one write per connection.
type Server struct {
	// Socket is the unix socket path. It is created root-owned, in the
	// group of the first access group, mode 0660; a leftover socket at
	// the path is removed, anything else at the path is an error.
	Socket string
	// Read is the privileged read.
	Read Reader
	// Access decides who is served; root is always served.
	Access *AccessPolicy
	// Log receives one line per connection: the uid and pid, and the
	// outcome. nil means slog.Default().
	Log *slog.Logger
	// Deadline bounds one connection.
	Deadline time.Duration
}

// ErrSocketInUse is what a file that is not a socket at the socket path
// means: the daemon will not unlink something it did not create.
var ErrSocketInUse = errors.New("a file that is not a socket is at the socket path")

// ErrClosed is returned by ListenAndServe when the listener was closed from
// outside, which is how ListenAndServeContext stops it.
var ErrClosed = net.ErrClosed

// ListenAndServeContext listens and serves until ctx is done, then closes
// the listener, waits for the connections in flight and removes the socket.
func (s *Server) ListenAndServeContext(ctx context.Context) error {
	ln, err := s.listen(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err := os.Remove(s.Socket); err != nil && !errors.Is(err, fs.ErrNotExist) {
			s.log().Warn("socket not removed", "socket", s.Socket, "err", err)
		}
	}()

	serveErr := make(chan error, 1)
	go func() { serveErr <- s.serve(ln) }()

	select {
	case <-ctx.Done():
		if err := ln.Close(); err != nil {
			s.log().Warn("listener did not close", "socket", s.Socket, "err", err)
		}
		if err := <-serveErr; err != nil && !errors.Is(err, net.ErrClosed) {
			s.log().Warn("serve ended", "socket", s.Socket, "err", err)
		}
		return nil
	case err := <-serveErr:
		return err
	}
}

// listen creates the socket with its ownership and mode in place before the
// first caller can connect.
func (s *Server) listen(ctx context.Context) (net.Listener, error) {
	path := s.Socket
	// A unix socket address carries the path in a fixed array (104 bytes
	// on macOS); past that the kernel only says "invalid argument".
	if longest := len(unix.RawSockaddrUnix{}.Path) - 1; len(path) > longest {
		return nil, fmt.Errorf("socket path %q is %d bytes; a unix socket path is at most %d", path, len(path), longest)
	}
	if fi, err := os.Stat(path); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("%s: %w", path, ErrSocketInUse)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	// A directory made for the socket admits its owner and the access
	// group; nobody else can reach the socket in any case.
	if err := os.MkdirAll(socketDir(path), 0o750); err != nil {
		return nil, err
	}

	// The socket is born 0660, whatever the umask says: the umask is set
	// for the one listen call and put back at once. It is never widened
	// after the fact, and it is the daemon's own group until the handover
	// below, which for root means root alone (wheel). Who may actually
	// fetch is decided per connection from the caller's credentials, not
	// by the file.
	old := unix.Umask(0o117)
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "unix", path)
	unix.Umask(old)
	if err != nil {
		return nil, err
	}
	// Hand the socket to the access group. Setting the owner to root is
	// only possible for root (and only needed then: the daemon creates the
	// socket as whoever it is); a non-root run, a test or a dry run, only
	// needs the group, and a user that is not in the group keeps the socket
	// to itself rather than failing to start.
	if gid := s.Access.PrimaryGroupGID(); gid != 0 {
		uid := -1
		if os.Geteuid() == 0 {
			uid = 0
		}
		if err := os.Chown(path, uid, gid); err != nil && !errors.Is(err, syscall.EPERM) {
			return nil, closeListener(ln, fmt.Errorf("socket group %s: %w", s.Access.Groups[0], err))
		}
	}
	return ln, nil
}

// closeListener closes a listener that will not be used, and returns why:
// the failure that closed it, or the close itself if that is the only
// thing that failed.
func closeListener(ln net.Listener, err error) error {
	if cerr := ln.Close(); cerr != nil && err == nil {
		return cerr
	}
	return err
}

// socketDir is the directory of the socket path; "." for a bare name.
func socketDir(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if os.IsPathSeparator(path[i]) {
			if i == 0 {
				return path[:1]
			}
			return path[:i]
		}
	}
	return "."
}

func (s *Server) serve(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.handle(conn)
	}
}

// handle serves one connection: one request, one reply.
func (s *Server) handle(conn net.Conn) {
	defer func() {
		if err := conn.Close(); err != nil {
			s.log().Warn("close failed", "remote", conn.RemoteAddr(), "err", err)
		}
	}()
	deadline := s.Deadline
	if deadline <= 0 {
		deadline = DefaultDeadline
	}
	if err := conn.SetDeadline(time.Now().Add(deadline)); err != nil {
		s.log().Warn("no deadline", "remote", conn.RemoteAddr(), "err", err)
	}

	cred, err := peerCred(conn)
	if err != nil {
		s.log().Warn("connect: no peer credentials", "err", err, "remote", conn.RemoteAddr())
		s.refuse(conn, StatusRefused, "the daemon could not identify the caller")
		return
	}
	if !s.Access.Allowed(cred) {
		s.log().Warn("refused", "uid", cred.UID, "pid", cred.PID, "groups", cred.Groups)
		s.refuse(conn, StatusRefused, "caller is not root, not a listed uid and not in the access group")
		return
	}

	if err := ReadRequest(conn); err != nil {
		s.log().Warn("bad request", "uid", cred.UID, "pid", cred.PID, "err", err)
		s.refuse(conn, StatusBadRequest, "send one byte holding the protocol version")
		return
	}

	start := time.Now()
	raw, rerr := s.Read()
	if rerr != nil {
		status, what := StatusReadFailed, "read failed"
		if errors.Is(rerr, ErrUnprivileged) {
			status, what = StatusUnprivileged, "not root"
		}
		s.log().Error(what, "uid", cred.UID, "pid", cred.PID, "err", rerr)
		s.refuse(conn, status, rerr.Error())
		return
	}
	if err := s.reply(conn, Frame{Status: StatusOK, ReadAt: start, Body: raw}); err != nil {
		return
	}
	s.log().Info("fetched", "uid", cred.UID, "pid", cred.PID, "bytes", len(raw), "took", time.Since(start).Round(time.Microsecond))
}

// reply writes the frame with the PCB list and says whether it arrived: the
// caller logs the fetch only if it did. A write that fails is logged here.
func (s *Server) reply(conn net.Conn, f Frame) error {
	if err := WriteFrame(conn, f); err != nil {
		s.log().Warn("reply failed", "remote", conn.RemoteAddr(), "status", f.Status, "err", err)
		return err
	}
	return nil
}

// refuse writes a frame that carries a failure instead of the list.
// Nothing follows it for this caller, so a write that fails is logged and
// that is all there is to do: the caller is gone, or its end of the socket
// broke.
func (s *Server) refuse(conn net.Conn, status uint32, message string) {
	if err := WriteFrame(conn, Frame{Status: status, ReadAt: time.Now(), Body: []byte(message)}); err != nil {
		s.log().Warn("reply failed", "remote", conn.RemoteAddr(), "status", status, "err", err)
	}
}

func (s *Server) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

// IsRoot reports whether the process can read the PCB list at all. A daemon
// that cannot still serves its socket (so the access rules can be tried),
// but answers every fetch with StatusUnprivileged: the kernel would hand it
// an empty list, and an empty list is exactly what the collector must never
// be left to interpret.
func IsRoot() bool { return os.Geteuid() == 0 }

// SocketOwnerName is "root:<group>" for logs, or "root" with no group.
func (p *AccessPolicy) SocketOwnerName() string {
	if len(p.Groups) == 0 {
		return "root"
	}
	return "root:" + p.Groups[0]
}
