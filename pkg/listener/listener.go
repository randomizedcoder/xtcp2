// Package listener builds the network listeners the xtcp2 gRPC, Prometheus and
// healthcheck endpoints are served on, for both TCP and unix domain sockets.
//
// It converts an xtcp_config.ListenerEndpoint into a concrete net.Listener,
// applying the IPv4 TTL / IPv6 hop-limit socket options for TCP and, for unix
// sockets, the parent-directory check, the stale-socket unlink policy (a
// connect probe proves nothing live answers at the path before it is
// unlinked — a live listener is refused, not replaced) and the socket mode
// (DefaultUnixSocketMode, 0o600). A unix listener returned from
// Listen unlinks its own path on Close, once, and only if the path is still a
// socket.
package listener

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_config"
	"github.com/randomizedcoder/xtcp2/pkg/ipsockopt"
)

const (
	NetworkTCP  = "tcp"
	NetworkUnix = "unix"

	DefaultUnixSocketMode os.FileMode = 0o600
)

type Endpoint struct {
	Network               string
	Address               string
	UnixSocketMode        os.FileMode
	UnlinkStaleUnixSocket bool
}

func ParseNetwork(s string) (xtcp_config.ListenerNetwork, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "unspecified":
		return xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNSPECIFIED, nil
	case NetworkTCP:
		return xtcp_config.ListenerNetwork_LISTENER_NETWORK_TCP, nil
	case NetworkUnix:
		return xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNIX, nil
	default:
		return xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNSPECIFIED, fmt.Errorf("unsupported listener network %q", s)
	}
}

func NetworkString(n xtcp_config.ListenerNetwork, defaultNetwork string) (string, error) {
	switch n {
	case xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNSPECIFIED:
		if defaultNetwork == "" {
			return NetworkTCP, nil
		}
		return defaultNetwork, nil
	case xtcp_config.ListenerNetwork_LISTENER_NETWORK_TCP:
		return NetworkTCP, nil
	case xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNIX:
		return NetworkUnix, nil
	default:
		return "", fmt.Errorf("unsupported listener network %s", n.String())
	}
}

func EndpointFromProto(ep *xtcp_config.ListenerEndpoint, defaultNetwork, defaultAddress string) (Endpoint, error) {
	network := defaultNetwork
	address := defaultAddress
	mode := DefaultUnixSocketMode
	unlinkStale := true

	if ep != nil {
		var err error
		network, err = NetworkString(ep.GetNetwork(), defaultNetwork)
		if err != nil {
			return Endpoint{}, err
		}
		if ep.GetAddress() != "" {
			address = ep.GetAddress()
		}
		if ep.GetUnixSocketMode() != 0 {
			mode = os.FileMode(ep.GetUnixSocketMode())
		}
		unlinkStale = ep.GetUnlinkStaleUnixSocket()
	}
	if network == "" {
		network = NetworkTCP
	}
	if address == "" {
		return Endpoint{}, fmt.Errorf("%s listener address is empty", network)
	}
	return Endpoint{
		Network:               network,
		Address:               address,
		UnixSocketMode:        mode,
		UnlinkStaleUnixSocket: unlinkStale,
	}, nil
}

func ProtoEndpoint(networkValue, address string, unixSocketMode uint, unlinkStale bool) (*xtcp_config.ListenerEndpoint, error) {
	network, err := ParseNetwork(networkValue)
	if err != nil {
		return nil, err
	}
	if network == xtcp_config.ListenerNetwork_LISTENER_NETWORK_UNSPECIFIED && address == "" {
		return nil, nil
	}
	return &xtcp_config.ListenerEndpoint{
		Network:               network,
		Address:               address,
		UnixSocketMode:        uint32(unixSocketMode),
		UnlinkStaleUnixSocket: unlinkStale,
	}, nil
}

func Listen(ctx context.Context, ep Endpoint, ipv4TTL, ipv6HopLimit uint32) (net.Listener, error) {
	switch ep.Network {
	case NetworkTCP:
		lc := net.ListenConfig{Control: ipsockopt.Control(ipv4TTL, ipv6HopLimit)}
		return lc.Listen(ctx, NetworkTCP, ep.Address)
	case NetworkUnix:
		return listenUnix(ctx, ep)
	default:
		return nil, fmt.Errorf("unsupported listener network %q", ep.Network)
	}
}

// unixProbeTimeout bounds the liveness probe's connect. A stale socket is
// refused by the kernel immediately, and a live one accepts just as fast; the
// bound only matters for a live listener with a full backlog, where the
// connect blocks — and that answer ("cannot prove it dead") is treated as
// live too, so the timeout is on the refusing side, not the unlinking side.
const unixProbeTimeout = 500 * time.Millisecond

// probeLiveUnixSocket refuses the stale-socket unlink when a live listener
// answers at path (#400). unlinkStale exists for the crashed-daemon socket —
// a file with nothing listening behind it, which the kernel reports as
// ECONNREFUSED on connect — and the unlink of a LIVE service's socket is the
// rt-6-2 DoS: the victim is orphaned on its unlinked inode while this daemon
// takes the path. A probe that connects proves a listener is live, whatever
// service it belongs to; a refusal proves staleness; anything else (EACCES on
// an unprobeable socket, a timeout on a full backlog) cannot prove the socket
// dead, and the path is left alone — the operator removes it by hand, or the
// deployment stops sharing the parent directory.
//
// The ECONNREFUSED branch is a scope boundary, not a proof of death: a
// healthy service that has bound its socket but has not called listen yet
// answers ECONNREFUSED exactly like a crashed daemon's leftover, and no
// probe can tell them apart. The stale-cleanup guarantee is therefore
// scoped to coordinated startup — one writer per path, a private parent
// directory, or a supervisor that hands the socket over — which is every
// shape xtcp2's own deployment docs recommend.
func probeLiveUnixSocket(ctx context.Context, path string) error {
	c, err := (&net.Dialer{Timeout: unixProbeTimeout}).DialContext(ctx, NetworkUnix, path)
	if err == nil {
		// The close result does not change the verdict: the probe connected,
		// so the path is live and is not being unlinked whatever Close says.
		_ = c.Close() //nolint:errcheck // probe conn; the verdict is already made
		return errors.New("in use by a live listener (probe connected; refusing to unlink — remove the path or stop sharing the directory)")
	}
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return nil // nothing accepting behind the socket: stale, or the startup boundary above
	case errors.Is(err, os.ErrNotExist):
		// The path the Lstat saw is gone, and refusing here — not deferring to
		// removeProbedSocket's re-stat — is the load-bearing choice (#440
		// review): the original inode can reappear between the probe and the
		// re-stat, a service that unlinks and rebinds or kernel inode reuse,
		// and a follow-up stat that succeeds would then authorize removing a
		// file the probe never saw.
		return fmt.Errorf("socket vanished while probing: %w", err)
	default:
		return fmt.Errorf("cannot prove the socket dead (probe: %w); refusing to unlink", err)
	}
}

// removeProbedSocket removes path only when it is still the exact file the
// probe judged dead (#440 review): the path can change between the probe
// and the removal — a socket that vanished, or was replaced by a new one,
// must not authorize removing whatever sits at the path now. Both races
// refuse, fail-loud, and the next bind attempt sees the path's stable
// state. Safe automatic cleanup of a shared path cannot be built from
// these primitives alone; it needs a private parent directory or
// coordinated writers.
func removeProbedSocket(path string, probed os.FileInfo) error {
	st, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("socket vanished while probing: %w", err)
	}
	if !os.SameFile(probed, st) {
		return errors.New("socket changed while probing; refusing to unlink")
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove stale unix listener socket: %w", err)
	}
	return nil
}

func listenUnix(ctx context.Context, ep Endpoint) (net.Listener, error) {
	if ep.Address == "" {
		return nil, fmt.Errorf("unix listener address is empty")
	}
	if parent := filepath.Dir(ep.Address); parent != "." {
		if st, err := os.Stat(parent); err != nil {
			return nil, fmt.Errorf("unix listener parent %q: %w", parent, err)
		} else if !st.IsDir() {
			return nil, fmt.Errorf("unix listener parent %q is not a directory", parent)
		}
	}
	if st, err := os.Lstat(ep.Address); err == nil {
		if st.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("unix listener path %q exists and is not a socket", ep.Address)
		}
		if !ep.UnlinkStaleUnixSocket {
			return nil, fmt.Errorf("unix listener path %q already exists", ep.Address)
		}
		if err := probeLiveUnixSocket(ctx, ep.Address); err != nil {
			return nil, fmt.Errorf("unix listener path %q: %w", ep.Address, err)
		}
		if err := removeProbedSocket(ep.Address, st); err != nil {
			return nil, fmt.Errorf("unix listener path %q: %w", ep.Address, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat unix listener path %q: %w", ep.Address, err)
	}

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, NetworkUnix, ep.Address)
	if err != nil {
		return nil, err
	}
	mode := ep.UnixSocketMode
	if mode == 0 {
		mode = DefaultUnixSocketMode
	}
	if err := os.Chmod(ep.Address, mode); err != nil {
		// The chmod error stays first so errors.Is still matches it: a caller
		// diagnosing "socket came up with the wrong mode" must not have to dig
		// past a close error to find the cause. Join reports the close failure
		// too, which previously vanished and would have left the listener bound
		// to a path this function claims it did not create.
		return nil, errors.Join(fmt.Errorf("chmod unix listener socket %q: %w", ep.Address, err), ln.Close())
	}
	return &unixListener{Listener: ln, path: ep.Address}, nil
}

type unixListener struct {
	net.Listener
	path string
	once sync.Once
}

// Close closes the listener and unlinks its socket path, reporting both.
//
// The unlink error is joined rather than discarded, which is a real behavior
// change and the point of it: a socket that fails to unlink was previously
// invisible, and it leaves behind a path that the next bind trips over with a
// much less obvious "already exists" error at a point far from the cause.
//
// The Lstat guard decides whether to unlink at all, and both of its refusals
// are deliberate non-errors: a path that is already gone is the normal outcome
// when something else cleaned up, and a path that is no longer a socket belongs
// to somebody else and must not be removed. Neither joins anything, so Close
// does not invent an error for a state it is choosing to tolerate.
//
// Be careful what that guard is worth, though, because it is less than it
// looks. net.UnixListener.Close unlinks its own path first, unconditionally and
// whatever is sitting there, and it discards the result of that unlink. So for
// every listener listenUnix built, the path is already gone one line above and
// this guard finds nothing — see the measured rows in
// TestUnixListenerClose_table, where a regular file and another process's
// socket are both removed by the stdlib before the guard is consulted. What is
// left for the Remove here is the case the stdlib's unlink failed, which is
// also the only case the join can report. Narrow, and the narrowness is the
// reason it is reported rather than discarded: it fires when something is
// actually wrong with the directory.
//
// once makes a second Close a no-op here, so the unlink error is reported from
// the call that attempted it and is never doubled — and so a path rebound by
// somebody else between two Closes is not unlinked out from under them.
func (l *unixListener) Close() error {
	err := l.Listener.Close()
	l.once.Do(func() {
		if st, statErr := os.Lstat(l.path); statErr == nil && st.Mode()&os.ModeSocket != 0 {
			err = errors.Join(err, os.Remove(l.path))
		}
	})
	return err
}
