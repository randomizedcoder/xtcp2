// Command xtcp2-mac collects TCP socket state on macOS, the BSD counterpart
// of the xtcp2 daemon on Linux.
//
// Where xtcp2 asks the kernel over NETLINK_INET_DIAG, this reads one sysctl,
// net.inet.tcp.pcblist_n, which returns every TCP control block as tagged
// records (pkg/bsdtcp). On macOS 27 the kernel hides the list from
// unprivileged callers — netstat(1) prints no TCP sockets for them either —
// so live collection runs as root. Decoding a capture never needs root and
// works on any OS, which is how the fixture tests run on Linux:
//
//	sudo xtcp2-mac -count 1                       one poll, JSON lines
//	sudo xtcp2-mac -count 0 -frequency 10s        poll until interrupted
//	sudo xtcp2-mac -count 1 -capture pcb.bin      also keep the raw reply
//	xtcp2-mac -replay pcb.bin -marshal summary   decode without a Mac
//	sudo xtcp2-mac -count 0 -marshal protobuflist -dest file:poll.pb
//	                                             the Linux daemon's records, one Envelope per poll
//	xtcp2-mac -layout                            print the record layout
//
// See docs/design-macos-tcp-collection.md for the design, including how the
// decoded fields map onto XtcpFlatRecord for the Linux comparison.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp"
)

// Stamped by the nix build (nix/lib/mkGoBinary.nix).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// cookieRaw is the -cookie value that writes the socket's kernel address into
// the record instead of its hash.
const cookieRaw = "raw"

// Exit codes. The privilege one is distinct so a launchd plist or script can
// tell "needs root" from "broken" without parsing stderr.
const (
	exitOK        = 0
	exitError     = 1
	exitUsage     = 2
	exitPrivilege = 3
)

// genRetries bounds how often a poll re-reads when the PCB list changed
// under it (header and trailer generations disagree).
const genRetries = 3

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type options struct {
	count     int
	frequency time.Duration
	dest      string
	marshal   string
	cookie    string
	capture   string
	replay    string
	daemon    string
	layout    bool
	verbose   bool
	version   bool
}

// liveSource is the platform half: reading a fresh reply on macOS, an error
// everywhere else (source_darwin.go / source_other.go).
type liveSource interface {
	// Read returns one raw pcblist_n reply, when it was read, and the host
	// metadata to stamp it with. On macOS the reply comes from the kernel
	// (root) or from xtcp2-macd (any user).
	Read() (raw []byte, readAt time.Time, host hostMeta, err error)
	// Privileged reports whether an empty reply can be taken at face
	// value. For a reader that is not root the kernel keeps every PCB to
	// itself while still announcing how many there are, and an empty list
	// is that refusal, not an idle host.
	Privileged() bool
}

// hostMeta is what a poll knows about the machine it ran on.
type hostMeta struct {
	KernelVersion string `json:"kernel_version"`
	OSVersion     string `json:"os_version"`
	BootSession   string `json:"boot_session"`
	Hostname      string `json:"hostname"`
	Hz            int32  `json:"hz"`
	// UptimeMS is the kernel's tcp_now (CLOCK_UPTIME_RAW in milliseconds,
	// truncated to 32 bits) read right after the reply arrived; 0 when
	// unknown. It dates the TCP timer deadlines in the reply.
	UptimeMS uint32 `json:"uptime_ms"`
}

func run(args []string, stdout, stderr io.Writer) (code int) {
	// flag.PrintDefaults goes to the FlagSet's output; -help is a request,
	// not an error, so it prints to stdout and exits 0 rather than the
	// flag package's exit 2.
	for _, a := range args {
		switch a {
		case "-help", "--help", "-h":
			var o options
			_, usage := newFlagSet(&o, stdout)
			usage()
			return exitOK
		}
	}
	opts, err := parseArgs(args, stderr)
	if err != nil {
		// The flag package has already printed its own errors; the
		// checks in parseArgs would otherwise exit without a word.
		fmt.Fprintf(stderr, "xtcp2-mac: %v\n", err)
		return exitUsage
	}
	if opts.version {
		fmt.Fprintf(stdout, "xtcp2-mac %s (commit %s, built %s)\n", version, commit, date)
		return exitOK
	}
	if opts.layout {
		if _, err := io.WriteString(stdout, bsdtcp.Layout()); err != nil {
			fmt.Fprintf(stderr, "xtcp2-mac: -layout: %v\n", err)
			return exitError
		}
		return exitOK
	}

	// A run reads one of two things: the replay file, in full and once, or a
	// live source, once per poll.
	var (
		raw        []byte
		live       liveSource
		replayMeta *bsdtcp.CaptureMeta
	)
	switch {
	case opts.replay != "":
		if raw, err = os.ReadFile(opts.replay); err != nil {
			fmt.Fprintf(stderr, "xtcp2-mac: -replay: %v\n", err)
			return exitError
		}
		// The sidecar beside the capture dates the timer deadlines. Without
		// one the records leave inet_diag_msg_expires zero rather than guess.
		if replayMeta, err = bsdtcp.ReadCaptureMeta(opts.replay); err != nil {
			fmt.Fprintf(stderr, "xtcp2-mac: -replay %s: %v\n", opts.replay, err)
			return exitError
		}
		if replayMeta == nil {
			fmt.Fprintf(stderr, "xtcp2-mac: no %s beside %s; inet_diag_msg_expires is 0\n",
				bsdtcp.CaptureMetaPath(opts.replay), opts.replay)
		}
	case opts.daemon != "":
		if live, err = newDaemonSource(opts.daemon); err != nil {
			fmt.Fprintf(stderr, "xtcp2-mac: -daemon: %v\n", err)
			return exitError
		}
	default:
		if live, err = newLiveSource(); err != nil {
			fmt.Fprintf(stderr, "xtcp2-mac: %v\n", err)
			return exitError
		}
	}
	out, closeOut, err := openDest(opts.dest, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "xtcp2-mac: %v\n", err)
		return exitError
	}
	// The output is closed on every way out. A close that fails turns a
	// run that wrote nothing into a failure: the last of a file arrives
	// at close.
	defer func() {
		if cerr := closeOut(); cerr != nil {
			fmt.Fprintf(stderr, "xtcp2-mac: -dest %s: %v\n", opts.dest, cerr)
			if code == exitOK {
				code = exitError
			}
		}
	}()

	switch opts.marshal {
	case marshalJSONL, marshalCSV, marshalProtobufList:
		fmt.Fprintln(stderr, "xtcp2-mac: cookie: "+cookieMode(opts.cookie))
	}

	return pollLoop(opts, raw, live, replayMeta, out, stderr)
}

// cookieMode says, for the log, which cookie the records carry.
func cookieMode(cookie string) string {
	if cookie == cookieRaw {
		return "the socket's kernel address (-cookie raw)"
	}
	return "a hash of the socket's kernel address, salted with the boot session UUID (default)"
}

// readLive reads one reply that holds still and, when asked, saves it as
// the -capture file, with the sidecar that dates its timer deadlines.
func readLive(live liveSource, capture string, stderr io.Writer) ([]byte, time.Time, hostMeta, error) {
	raw, readAt, host, err := readStable(live, stderr)
	if err != nil {
		return nil, readAt, host, err
	}
	if capture != "" {
		// The capture is the host's whole socket list, addresses and owners
		// included: it is made for its owner alone.
		if err := os.WriteFile(capture, raw, 0o600); err != nil {
			return nil, readAt, host, fmt.Errorf("-capture: %w", err)
		}
		meta := bsdtcp.CaptureMeta{
			ReadTimeNS:    readAt.UnixNano(),
			UptimeMS:      host.UptimeMS,
			Hostname:      host.Hostname,
			KernelVersion: host.KernelVersion,
			OSVersion:     host.OSVersion,
			BootSession:   host.BootSession,
		}
		if err := bsdtcp.WriteCaptureMeta(capture, meta); err != nil {
			return nil, readAt, host, fmt.Errorf("-capture: %w", err)
		}
	}
	return raw, readAt, host, nil
}

// pollLoop reads, decodes and writes one reply per poll. A replay is one
// fixed reply, raw, with no live source; replayMeta is the sidecar beside
// it, or nil when there is none.
func pollLoop(opts options, raw []byte, live liveSource, replayMeta *bsdtcp.CaptureMeta, out io.Writer, stderr io.Writer) int {
	var (
		rw     *recordWriter
		mapper *bsdtcp.Mapper
	)
	switch opts.marshal {
	case marshalJSONL, marshalCSV, marshalProtobufList:
		rw = newRecordWriter(opts.marshal)
		mapper = &bsdtcp.Mapper{RawCookie: opts.cookie == "raw"}
	}
	for poll := 1; opts.count == 0 || poll <= opts.count; poll++ {
		var (
			readAt time.Time
			host   hostMeta
		)
		// A replay is one fixed reply: -count repeats it verbatim, which is
		// only useful with -frequency to exercise a consumer.
		// A replay is one fixed reply: it is written once, whatever -count is.
		if live == nil && poll > 1 && opts.count != 0 {
			break
		}
		ts := time.Now().UTC()
		switch {
		case live != nil:
			var err error
			if raw, readAt, host, err = readLive(live, opts.capture, stderr); err != nil {
				fmt.Fprintf(stderr, "xtcp2-mac: poll %d: %v\n", poll, err)
				return exitError
			}
			// A live poll is stamped with when the reply was read, not when
			// this process got to it.
			ts = readAt.UTC()
		case replayMeta != nil:
			// A replay with its sidecar is stamped as the live poll was.
			ts = time.Unix(0, replayMeta.ReadTimeNS).UTC()
			host = hostMeta{
				Hostname:      replayMeta.Hostname,
				KernelVersion: replayMeta.KernelVersion,
				OSVersion:     replayMeta.OSVersion,
				BootSession:   replayMeta.BootSession,
				UptimeMS:      replayMeta.UptimeMS,
			}
		}

		snap, err := bsdtcp.Parse(raw)
		if err != nil {
			fmt.Fprintf(stderr, "xtcp2-mac: poll %d: %v\n", poll, err)
			return exitError
		}
		if live != nil && len(snap.Sockets) == 0 && !live.Privileged() {
			// The kernel still announces how many PCBs it holds (xig_count)
			// while handing over none, so an empty list from a caller without
			// privilege is that, and not an idle host. A Mac polled over ssh
			// always has at least that connection, either way.
			fmt.Fprintf(stderr, "xtcp2-mac: poll %d: %v (kernel reports %d PCBs)\n", poll, errPrivilege, snap.Header.Count)
			return exitPrivilege
		}
		if opts.verbose {
			fmt.Fprintf(stderr, "poll %d: %d bytes, %s\n",
				poll, len(raw), pcbSummary(len(snap.Sockets), snap.Header.Count))
		}
		pm := pollMeta{
			Time:      ts,
			Poll:      poll,
			Host:      host,
			Header:    snap.Header,
			Trailer:   snap.Trailer,
			Replay:    live == nil,
			Bytes:     len(raw),
			Frequency: opts.frequency,
		}
		switch opts.marshal {
		case "socket":
			err = writeJSONL(out, pm, snap.Sockets)
		case "summary":
			err = writeSummary(out, pm, snap.Sockets)
		default:
			mapper.Meta = bsdtcp.Meta{
				DaemonVersion: version,
				Hostname:      host.Hostname,
				Platform:      "darwin",
				KernelVersion: host.KernelVersion,
				BootID:        host.BootSession,
			}
			var noTCB, unknown uint64
			noTCB, unknown, err = rw.write(out, mapper, snap.Sockets, ts, host.UptimeMS)
			if err == nil && noTCB > 0 {
				fmt.Fprintf(stderr, "xtcp2-mac: poll %d: %d sockets without a TCP control block (pcblist_no_tcb)\n", poll, noTCB)
			}
			if err == nil && unknown > 0 {
				fmt.Fprintf(stderr, "xtcp2-mac: poll %d: %d sockets in a state with no Linux value (state_unknown)\n", poll, unknown)
			}
		}
		if err != nil {
			fmt.Fprintf(stderr, "xtcp2-mac: %v\n", err)
			return exitError
		}

		if opts.frequency > 0 && (opts.count == 0 || poll < opts.count) {
			time.Sleep(opts.frequency)
		}
	}
	return exitOK
}

func parseArgs(args []string, stderr io.Writer) (options, error) {
	var o options
	fs, usage := newFlagSet(&o, stderr)
	fs.Usage = usage
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if o.count < 0 {
		return o, fmt.Errorf("-count must be 0 or more")
	}
	if o.frequency < 0 {
		return o, fmt.Errorf("-frequency must not be negative")
	}
	switch o.marshal {
	case "socket", "summary", marshalJSONL, marshalCSV, marshalProtobufList:
	default:
		return o, fmt.Errorf("-marshal must be socket, summary, jsonl, csv or protobuflist")
	}
	switch o.cookie {
	case "hash", cookieRaw:
	default:
		return o, fmt.Errorf("-cookie must be hash or raw")
	}
	if o.cookie == cookieRaw && o.marshal != marshalJSONL && o.marshal != marshalCSV && o.marshal != marshalProtobufList {
		return o, fmt.Errorf("-cookie applies to the record formats: jsonl, csv or protobuflist")
	}
	if o.replay != "" && o.capture != "" {
		return o, fmt.Errorf("-capture needs a live poll, not -replay")
	}
	if o.replay != "" && o.daemon != "" {
		return o, fmt.Errorf("-replay and -daemon are two different sources; one per run")
	}
	return o, nil
}

// newFlagSet builds the flag set bound to o, with its output on w, and the
// usage function that goes with it. -help prints the usage to stdout via the
// same FlagSet.
func newFlagSet(o *options, w io.Writer) (*flag.FlagSet, func()) {
	fs := flag.NewFlagSet("xtcp2-mac", flag.ContinueOnError)
	fs.SetOutput(w)
	fs.IntVar(&o.count, "count", 1, "polls to take; 0 means until interrupted")
	fs.DurationVar(&o.frequency, "frequency", 10*time.Second, "time between polls")
	fs.StringVar(&o.dest, "dest", "stdout", "stdout, null, a file path or file:<path> (overwritten)")
	fs.StringVar(&o.marshal, "marshal", marshalJSONL, "jsonl, csv or protobuflist print XtcpFlatRecord rows; socket prints each socket's kernel fields; summary prints a netstat-like table")
	fs.StringVar(&o.cookie, "cookie", "hash", "record cookie: hash of the socket's kernel address (default) or raw (the address itself)")
	fs.StringVar(&o.capture, "capture", "", "also write each raw sysctl reply to this file")
	fs.StringVar(&o.replay, "replay", "", "decode this captured reply instead of reading the sysctl")
	fs.StringVar(&o.daemon, "daemon", "", "fetch each reply from xtcp2-macd on this unix socket path (no root needed)")
	fs.BoolVar(&o.layout, "layout", false, "print the record layout the decoder expects and exit")
	fs.BoolVar(&o.verbose, "verbose", false, "log per-poll counts to stderr")
	fs.BoolVar(&o.version, "version", false, "print the version and exit")
	usage := func() {
		fmt.Fprintf(w, "xtcp2-mac — macOS TCP socket collector (version %s)\n\n", version)
		fmt.Fprintln(w, "Reads net.inet.tcp.pcblist_n and prints every TCP socket as the\nrecords the Linux xtcp2 daemon produces (docs/design-macos-record-mapping.md).\nThe kernel hides the list from unprivileged callers on macOS 27, so a live\npoll needs root or -daemon (xtcp2-macd, run by launchd as root, does the\nprivileged read). Decoding a capture (-replay) works as any user, on any OS.\n\nFlags:")
		fs.PrintDefaults()
	}
	return fs, usage
}

// openDest binds the output stream. stdout and a file are written as each
// poll completes; null discards.
func openDest(dest string, stdout io.Writer) (io.Writer, func() error, error) {
	// file:<path> is the daemon's spelling of a file destination; a bare path
	// is kept for the scripts that already use it.
	dest = strings.TrimPrefix(dest, "file:")
	switch dest {
	case "stdout":
		return stdout, func() error { return nil }, nil
	case "null":
		return io.Discard, func() error { return nil }, nil
	default:
		f, err := os.Create(dest)
		if err != nil {
			return nil, nil, fmt.Errorf("-dest: %w", err)
		}
		return f, f.Close, nil
	}
}

// errPrivilege is what an empty list from a live read means on macOS 27:
// the kernel answered, reported how many PCBs it holds, and listed none
// of them, which is how it treats every unprivileged caller. netstat(1)
// shows the same nothing.
var errPrivilege = errors.New("the kernel returned an empty TCP PCB list; on macOS 27 an unprivileged caller is hidden the list — run as root, or run xtcp2-macd and pass -daemon")

// pcbSummary says how many sockets a reply held against how many PCBs the
// kernel announced. The two differ by what get_pcblist_n skips: closed
// sockets that stay on its list until the reaper frees them, and sockets
// whose TCP state is not attached yet. Neither is a socket anyone could
// use, so neither is one missed.
func pcbSummary(sockets int, announced uint32) string {
	if uint32(sockets) == announced {
		return fmt.Sprintf("%d sockets", sockets)
	}
	return fmt.Sprintf("%d sockets (%d announced, %d closed or not yet attached)",
		sockets, announced, int(announced)-sockets)
}

// readStable reads one reply, re-reading when the PCB list changed during
// the read: the kernel brackets the reply with a generation counter, and
// Parse rejects a reply whose two ends disagree.
func readStable(src liveSource, stderr io.Writer) ([]byte, time.Time, hostMeta, error) {
	var (
		raw    []byte
		readAt time.Time
		host   hostMeta
		err    error
	)
	for attempt := 1; attempt <= genRetries; attempt++ {
		raw, readAt, host, err = src.Read()
		if err != nil {
			return nil, readAt, host, err
		}
		_, perr := bsdtcp.Parse(raw)
		if !errors.Is(perr, bsdtcp.ErrGenMismatch) {
			return raw, readAt, host, nil
		}
		if attempt < genRetries {
			fmt.Fprintf(stderr, "xtcp2-mac: PCB list changed during read (attempt %d/%d): %v\n", attempt, genRetries, perr)
			time.Sleep(50 * time.Millisecond)
		}
	}
	return nil, readAt, host, fmt.Errorf("PCB list kept changing during %d reads", genRetries)
}
