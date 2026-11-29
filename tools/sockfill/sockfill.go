// sockfill holds TCP sockets open in its network namespace, for tests that
// need a namespace with a known, large socket table (the socket-scale microVM).
//
// Modes:
//
//	-pairs N   open N loopback connections (2N sockets: the client end and
//	           the accepted end), print SOCKFILL_READY, and hold them until
//	           SIGTERM/SIGINT. Clients are spread over ceil(N/-perPort)
//	           listener ports so the ephemeral range doesn't run out; set
//	           net.ipv4.ip_local_port_range wide enough for -perPort.
//	-listen A  listen on A and never accept (a SYN flood target: half-open
//	           connections stay in SYN_RECV). The backlog is the namespace's
//	           net.core.somaxconn.
//	-remote A N dial N connections to the remote address A and hold them
//	           idle (no accept needed on this side, no data either way) —
//	           the connection-exhaustion ladder shape (rt-4-1). Like -pairs,
//	           keepalive is off and exit resets with SO_LINGER 0.
//	-spray A  spray short-lived connections to A (host:port): dial, close
//	           cleanly, immediately, forever (well: -duration / -total). A
//	           clean close leaves each flow's entry in conntrack TIME_WAIT
//	           (~120s) on the host — the noisy-neighbor shape (rt-11-6): the
//	           table fills while entries linger, and every NEW flow on the
//	           host is dropped ("nf_conntrack: table full") while
//	           established ones keep their entries. Unlike the other modes
//	           nothing is held, so this is not a memory/FD attack — it is
//	           a conntrack-slot attack.
//
// Keepalive is off on every connection, so the sockets stay idle and
// established for as long as they are held.
//
// On exit every socket is closed with SO_LINGER 0, so it is reset rather than
// left in TIME_WAIT: TIME_WAIT sockets stay in the host-wide TCP table and
// would skew the next measurement.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	defaultPerPort    = 50000
	defaultListenBase = 2000
	defaultDialers    = 128
	fdMargin          = 256

	// noKeepAlive turns off the TCP keepalive Go enables by default (15s
	// idle, 15s interval, 9 probes). At 500k connections that is ~33k
	// probes a second of background traffic; probes lost while the host is
	// busy (a full dump of the table) reset idle connections to CLOSE.
	noKeepAlive = -1
)

// listenersNeeded is how many listener ports N client connections need when
// one port can take perPort of them.
func listenersNeeded(pairs, perPort int) int {
	if pairs <= 0 || perPort <= 0 {
		return 0
	}
	return (pairs + perPort - 1) / perPort
}

// fdsNeeded is the RLIMIT_NOFILE pairs mode needs: two fds per pair, one per
// listener, and a margin.
func fdsNeeded(pairs, perPort int) uint64 {
	return uint64(2*pairs+listenersNeeded(pairs, perPort)) + fdMargin
}

// raiseNofile lifts the soft (and, if needed, hard) RLIMIT_NOFILE to need.
func raiseNofile(need uint64) error {
	var r unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &r); err != nil {
		return err
	}
	if r.Cur >= need {
		return nil
	}
	r.Cur = need
	if r.Max < need {
		r.Max = need
	}
	return unix.Setrlimit(unix.RLIMIT_NOFILE, &r)
}

// filler holds every socket it opened.
type filler struct {
	mu        sync.Mutex
	listeners []net.Listener
	conns     []*net.TCPConn
}

func (f *filler) add(c net.Conn) {
	tc, ok := c.(*net.TCPConn)
	if !ok {
		closeQuiet(c)
		return
	}
	f.mu.Lock()
	f.conns = append(f.conns, tc)
	f.mu.Unlock()
}

// count is the number of connection sockets held (both ends).
func (f *filler) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.conns)
}

// fill opens pairs loopback connections on host, over listener ports from
// base. It returns once every client is connected and every connection
// accepted.
func (f *filler) fill(ctx context.Context, host string, base, pairs, perPort, dialers int) error {
	n := listenersNeeded(pairs, perPort)
	addrs := make([]string, 0, n)
	accepted := make(chan error, n)
	for i := 0; i < n; i++ {
		lc := net.ListenConfig{KeepAlive: noKeepAlive}
		l, err := lc.Listen(ctx, "tcp4", net.JoinHostPort(host, strconv.Itoa(base+i)))
		if err != nil {
			return fmt.Errorf("listen %d: %w", base+i, err)
		}
		f.listeners = append(f.listeners, l)
		addrs = append(addrs, l.Addr().String())
		want := min(perPort, pairs-i*perPort)
		go func() {
			for j := 0; j < want; j++ {
				c, err := l.Accept()
				if err != nil {
					accepted <- err
					return
				}
				f.add(c)
			}
			accepted <- nil
		}()
	}

	jobs := make(chan string)
	errs := make(chan error, dialers)
	var wg sync.WaitGroup
	for w := 0; w < dialers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := net.Dialer{KeepAlive: noKeepAlive}
			for a := range jobs {
				c, err := d.DialContext(ctx, "tcp4", a)
				if err != nil {
					errs <- fmt.Errorf("dial %s: %w", a, err)
					return
				}
				f.add(c)
			}
		}()
	}
	var dialErr error
feed:
	for i := 0; i < pairs; i++ {
		select {
		case jobs <- addrs[i/perPort]:
		case dialErr = <-errs:
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if dialErr == nil {
		select {
		case dialErr = <-errs:
		default:
		}
	}
	if dialErr != nil {
		return dialErr
	}
	for i := 0; i < n; i++ {
		if err := <-accepted; err != nil {
			return fmt.Errorf("accept: %w", err)
		}
	}
	return nil
}

// fillRemote dials n connections to addr and holds them. Unlike loopback
// pairs mode the far end is another host's listener, so one socket per
// connection. It returns once every dial succeeded.
func (f *filler) fillRemote(ctx context.Context, addr string, n, dialers int) error {
	if dialers <= 0 {
		return errors.New("-dialers must be positive")
	}
	if err := raiseNofile(uint64(n) + fdMargin); err != nil {
		return fmt.Errorf("RLIMIT_NOFILE %d: %w", n, err)
	}
	jobs := make(chan struct{})
	errs := make(chan error, dialers)
	var wg sync.WaitGroup
	for w := 0; w < dialers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := net.Dialer{KeepAlive: noKeepAlive}
			for range jobs {
				c, err := d.DialContext(ctx, "tcp4", addr)
				if err != nil {
					errs <- fmt.Errorf("dial %s: %w", addr, err)
					return
				}
				f.add(c)
			}
		}()
	}
	var dialErr error
feed:
	for i := 0; i < n; i++ {
		select {
		case jobs <- struct{}{}:
		case dialErr = <-errs:
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	if dialErr == nil {
		select {
		case dialErr = <-errs:
		default:
		}
	}
	return dialErr
}

// sprayOpts configures -spray.
type sprayOpts struct {
	addr     string
	rate     int // total conns/sec target; 0 = as fast as possible
	workers  int
	duration time.Duration // stop after this (0 = until SIGTERM/SIGINT)
	total    int           // stop after this many attempts (0 = until duration)
}

// spray dials addr in a tight loop, closing each conn cleanly, until the
// duration/total/ctx bound. Progress lines every 5s and a final
// SOCKFILL_SPRAY_DONE carry the attempted/ok/err counters.
func spray(parent context.Context, o sprayOpts) error {
	if o.workers <= 0 {
		return errors.New("-workers must be positive")
	}
	if o.duration <= 0 && o.total <= 0 {
		return errors.New("-spray needs -duration or -total")
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	if o.duration > 0 {
		stopTimer := time.AfterFunc(o.duration, cancel)
		defer stopTimer.Stop()
	}
	// jobs paces the spray when rate > 0 (one slot per tick); at rate 0
	// the workers loop freely.
	var jobs chan struct{}
	if o.rate > 0 {
		jobs = make(chan struct{})
		go func() {
			t := time.NewTicker(time.Second / time.Duration(o.rate))
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					select {
					case jobs <- struct{}{}:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}
	var attempted, ok, failed atomic.Int64
	var wg sync.WaitGroup
	for w := 0; w < o.workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := net.Dialer{
				KeepAlive: noKeepAlive,
				Timeout:   2 * time.Second, // a table-full SYN drop is a dial timeout, not a hang
			}
			for {
				if jobs != nil {
					select {
					case <-ctx.Done():
						return
					case <-jobs:
					}
				} else if ctx.Err() != nil {
					return
				}
				if o.total > 0 && attempted.Load() >= int64(o.total) {
					return
				}
				attempted.Add(1)
				c, err := d.DialContext(ctx, "tcp4", o.addr)
				if err != nil {
					failed.Add(1)
					continue
				}
				ok.Add(1)
				closeQuiet(c) // clean close: the conntrack entry lingers in TIME_WAIT
			}
		}()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	start := time.Now()
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
report:
	for {
		select {
		case <-done:
			break report
		case <-ctx.Done(): // let in-flight dials finish before the final line
			select {
			case <-done:
			case <-time.After(3 * time.Second):
			}
			break report
		case <-tick.C:
			fmt.Printf("SOCKFILL_SPRAY attempted=%d ok=%d err=%d elapsed=%s\n",
				attempted.Load(), ok.Load(), failed.Load(), time.Since(start).Round(time.Millisecond))
		}
	}
	fmt.Printf("SOCKFILL_SPRAY_DONE attempted=%d ok=%d err=%d elapsed=%s\n",
		attempted.Load(), ok.Load(), failed.Load(), time.Since(start).Round(time.Millisecond))
	return nil
}

// closeQuiet closes c; a close error on teardown changes nothing here.
func closeQuiet(c io.Closer) { _ = c.Close() }

// closeAll resets every connection (SO_LINGER 0: no TIME_WAIT) and closes
// the listeners.
func (f *filler) closeAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		if err := c.SetLinger(0); err != nil {
			fmt.Fprintf(os.Stderr, "sockfill: SO_LINGER: %v\n", err)
		}
		closeQuiet(c)
	}
	f.conns = nil
	for _, l := range f.listeners {
		closeQuiet(l)
	}
	f.listeners = nil
}

func main() {
	pairs := flag.Int("pairs", 0, "loopback connections to open (2 sockets each)")
	perPort := flag.Int("perPort", defaultPerPort, "connections per listener port; must fit the ephemeral port range")
	base := flag.Int("listenBase", defaultListenBase, "first listener port (keep it below the ephemeral range)")
	host := flag.String("host", "127.0.0.1", "loopback address to use")
	dialers := flag.Int("dialers", defaultDialers, "concurrent dialers")
	listen := flag.String("listen", "", "listen on this address and never accept (SYN flood target)")
	remote := flag.String("remote", "", "dial this remote address (host:port) and hold the connections")
	remoteN := flag.Int("remoteN", 0, "connections to hold in -remote mode")
	sprayAddr := flag.String("spray", "", "spray short-lived connections at this address (host:port); each closed cleanly so the conntrack entry lingers in TIME_WAIT")
	sprayRate := flag.Int("sprayRate", 0, "-spray target conns/sec total (0 = as fast as possible)")
	sprayWorkers := flag.Int("sprayWorkers", 16, "-spray concurrent dialers")
	sprayDuration := flag.Duration("sprayDuration", 0, "-spray stop after this long (e.g. 45s)")
	sprayTotal := flag.Int("sprayTotal", 0, "-spray stop after this many attempts (0 = until -sprayDuration)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	err := run(ctx, *pairs, *perPort, *base, *dialers, *host, *listen, *remote, *remoteN, sprayOpts{
		addr:     *sprayAddr,
		rate:     *sprayRate,
		workers:  *sprayWorkers,
		duration: *sprayDuration,
		total:    *sprayTotal,
	})
	stop()
	if err != nil {
		fmt.Fprintf(os.Stderr, "SOCKFILL_ERR %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, pairs, perPort, base, dialers int, host, listen, remote string, remoteN int, sprayO sprayOpts) error {
	f := &filler{}
	defer f.closeAll()
	start := time.Now()
	switch {
	case sprayO.addr != "":
		// spray holds nothing, so the filler teardown is a no-op.
		return spray(ctx, sprayO)
	case remote != "":
		if remoteN <= 0 {
			return errors.New("-remote needs -remoteN > 0")
		}
		if err := f.fillRemote(ctx, remote, remoteN, dialers); err != nil {
			return err
		}
		fmt.Printf("SOCKFILL_READY remote=%s conns=%d elapsed=%s\n",
			remote, f.count(), time.Since(start).Round(time.Millisecond))
	case listen != "":
		lc := net.ListenConfig{KeepAlive: noKeepAlive}
		l, err := lc.Listen(ctx, "tcp4", listen)
		if err != nil {
			return err
		}
		f.listeners = append(f.listeners, l)
		fmt.Printf("SOCKFILL_READY listen=%s\n", l.Addr())
	case pairs > 0:
		if perPort <= 0 || dialers <= 0 {
			return errors.New("-perPort and -dialers must be positive")
		}
		if err := raiseNofile(fdsNeeded(pairs, perPort)); err != nil {
			return fmt.Errorf("RLIMIT_NOFILE %d: %w", fdsNeeded(pairs, perPort), err)
		}
		if err := f.fill(ctx, host, base, pairs, perPort, dialers); err != nil {
			return err
		}
		fmt.Printf("SOCKFILL_READY pairs=%d sockets=%d listeners=%d elapsed=%s\n",
			pairs, f.count(), len(f.listeners), time.Since(start).Round(time.Millisecond))
	default:
		return errors.New("one of -pairs, -listen, or -remote is required")
	}
	<-ctx.Done()
	return nil
}
