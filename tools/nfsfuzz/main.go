// Command nfsfuzz sends requests to a kernel nfsd: the capture corpus's
// own calls as they were sent, hand-crafted requests known to be bad, and
// seeded mutations of both, one field at a time. It is the server side of
// the NFS fuzzing (docs/nfs/analysis-plan.md, N6-T02): the kernel's nfsd is
// the system under test, and this is what talks to it.
//
//	nfsfuzz run -addr 127.0.0.1:2049 -case seeds -seeds DIR [-out FILE]
//
// What nfsd did with each request is counted by the class of its reply and
// written to the file: a request's bytes come from the capture corpus
// (nfsreplay seeds), and a mutation is chosen by a seeded generator, so a
// run is repeated by its case and seed alone.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/randomizedcoder/xtcp2/tools/nfsrpc"
	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

// class is what nfsd did with one request, as its reply says — or its
// silence.
type class int

const (
	// okNFS: the procedure ran and its status is 0.
	okNFS class = iota
	// errorNFS: the procedure ran and answered with an NFS status.
	errorNFS
	// garbage: the server could not decode the arguments.
	garbage
	// unavailable: the program, version or procedure is not the server's.
	unavailable
	// denied: the credential was refused.
	denied
	// malformed: a reply that is not a reply to the call.
	malformed
	// dropped: no reply — the server closed the connection or stayed
	// silent, which is its answer to a call whose header it cannot read.
	dropped
	numClasses
)

var classNames = [...]string{"ok", "error", "garbage", "unavailable", "denied", "malformed", "dropped"}

func (c class) String() string {
	if c < 0 || c >= numClasses {
		return fmt.Sprintf("class(%d)", int(c))
	}
	return classNames[c]
}

// classify reads a class from a reply, and the NFS status it carries when
// it has one: the first word of the results, in NFSv3 and in a COMPOUND
// alike.
func classify(r nfsrpc.Reply, err error) (class, uint32) {
	switch {
	case err != nil && (errors.Is(err, nfsrpc.ErrNoReply) || errors.Is(err, io.EOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE)):
		return dropped, 0
	case err != nil:
		return malformed, 0
	case r.Denied:
		return denied, 0
	case r.AcceptStat == nfsrpc.GarbageArgs:
		return garbage, 0
	case r.AcceptStat != nfsrpc.Success:
		return unavailable, 0
	case len(r.Results) >= 4 && be32(r.Results) != 0:
		return errorNFS, be32(r.Results)
	}
	return okNFS, 0
}

func be32(b []byte) uint32 {
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func put32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
}

// stats counts what nfsd did, per class, with the NFS statuses seen, the
// mutations by their change, and a row per request where one is kept.
type stats struct {
	counts [numClasses]int
	// statuses counts the NFS statuses of the errors.
	statuses map[uint32]int
	// byOp counts the mutations, by their change.
	byOp map[string]int
	// rows say what became of each request, in order.
	rows []string
}

func newStats() *stats {
	return &stats{statuses: map[uint32]int{}, byOp: map[string]int{}}
}

func (s *stats) add(c class, status uint32, row string) {
	s.counts[c]++
	if status != 0 {
		s.statuses[status]++
	}
	if row != "" {
		s.rows = append(s.rows, fmt.Sprintf("%-11s %s", c, row))
	}
}

// String is the counts, by class.
func (s *stats) String() string {
	parts := make([]string, numClasses)
	for c := range s.counts {
		parts[c] = fmt.Sprintf("%s=%d", classNames[c], s.counts[c])
	}
	return strings.Join(parts, " ")
}

// write puts the counts, the statuses, the mutations and the rows in FILE.
func (s *stats) write(file string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "class counts: %s\n", s)
	statuses := make([]int, 0, len(s.statuses))
	for st := range s.statuses {
		statuses = append(statuses, int(st))
	}
	sort.Ints(statuses)
	for _, st := range statuses {
		fmt.Fprintf(&b, "status %d: %d\n", st, s.statuses[uint32(st)])
	}
	ops := make([]string, 0, len(s.byOp))
	for op := range s.byOp {
		ops = append(ops, op)
	}
	sort.Strings(ops)
	for _, op := range ops {
		fmt.Fprintf(&b, "mutation %-10s %d\n", op, s.byOp[op])
	}
	if len(s.rows) > 0 {
		b.WriteString("requests:\n")
		for _, r := range s.rows {
			b.WriteString(r)
			b.WriteByte('\n')
		}
	}
	return os.WriteFile(file, []byte(b.String()), 0o600)
}

// sender sends one request at a time to the server, each over its own
// connection, and says what became of it.
type sender struct {
	client *nfsrpc.Client
}

// send sends CALL, its credential as the wire has it, and returns its
// class and NFS status.
func (s *sender) send(ctx context.Context, call nfsrpc.WireCall) (class, uint32) {
	reply, err := s.client.ExchangeWire(ctx, call)
	return classify(reply, err)
}

// seed is one request of the corpus, by name.
type seed struct {
	name string
	call nfsrpc.WireCall
}

// loadSeeds reads every seed in DIR, by name: a call as the corpus's client
// sent it.
func loadSeeds(dir string) ([]seed, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.rpc"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	seeds := make([]seed, 0, len(names))
	for _, n := range names {
		b, err := os.ReadFile(n)
		if err != nil {
			return nil, err
		}
		_, c, err := nfsrpc.ParseCall(b)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(n), err)
		}
		seeds = append(seeds, seed{name: filepath.Base(n), call: c})
	}
	return seeds, nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "nfsfuzz: "+err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] != "run" {
		return fmt.Errorf("usage: nfsfuzz run -addr HOST:PORT -case NAME [-seeds DIR -n N -seed S -out FILE]")
	}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	addr := fs.String("addr", "", "the nfsd, host:port")
	network := fs.String("network", "tcp", "tcp or udp")
	name := fs.String("case", "", "seeds, shapes or mutate")
	seedsDir := fs.String("seeds", "", "the seeds' directory (nfsreplay seeds)")
	n := fs.Int("n", 2000, "mutations to send, for the mutate case")
	seed := fs.Uint64("seed", 1, "the mutation generator's seed")
	out := fs.String("out", "", "file to write the statistics to")
	timeout := fs.Duration("timeout", 2*time.Second, "how long to wait for one reply")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *addr == "" || *name == "" {
		return fmt.Errorf("run: -addr and -case are required")
	}
	ctx := context.Background()
	// one connection first: a missing nfsd is reported as that, not as a
	// hundred silent requests
	if err := dialOnce(ctx, *network, *addr); err != nil {
		return fmt.Errorf("the server at %s: %w", *addr, err)
	}
	s := &sender{client: &nfsrpc.Client{Network: *network, Addr: *addr, Timeout: *timeout}}
	st := newStats()
	var err error
	switch *name {
	case "seeds":
		err = runSeeds(ctx, s, *seedsDir, st)
	case "shapes":
		err = runShapes(ctx, s, st)
	case "mutate":
		err = runMutate(ctx, s, *seedsDir, *n, *seed, st)
	default:
		err = fmt.Errorf("unknown case %q: seeds, shapes or mutate", *name)
	}
	if *out != "" {
		if werr := st.write(*out); werr != nil && err == nil {
			err = werr
		}
	}
	if err != nil {
		return err
	}
	fmt.Printf("NFSFUZZ_DONE case=%s %s\n", *name, st)
	return nil
}

// dialOnce checks that the server is there.
func dialOnce(ctx context.Context, network, addr string) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, network, addr)
	if err != nil {
		return err
	}
	if cerr := conn.Close(); cerr != nil {
		return cerr
	}
	return nil
}

// runSeeds sends every seed as it is.
func runSeeds(ctx context.Context, s *sender, dir string, st *stats) error {
	seeds, err := loadSeeds(dir)
	if err != nil {
		return err
	}
	if len(seeds) == 0 {
		return fmt.Errorf("no seeds in %s", dir)
	}
	for _, sd := range seeds {
		cl, status := s.send(ctx, sd.call)
		st.add(cl, status, fmt.Sprintf("%s v%d proc %d status %d", sd.name, sd.call.Version, sd.call.Proc, status))
	}
	// a request the corpus's client sent is a request nfsd can read: every
	// answer to one is a reply that parses
	if st.counts[malformed]+st.counts[dropped] != 0 {
		return fmt.Errorf("%d of %d seeds got no reply that parses", st.counts[malformed]+st.counts[dropped], len(seeds))
	}
	return nil
}

// runShapes sends each hand-crafted request, and fails if nfsd's answer
// is not the class and status the shape is known for.
func runShapes(ctx context.Context, s *sender, st *stats) error {
	for _, sh := range shapes {
		cl, status := s.send(ctx, sh.call)
		st.add(cl, status, fmt.Sprintf("%s: %s status %d", sh.name, cl, status))
		if cl != sh.want || status != sh.wantStatus {
			return fmt.Errorf("%s: nfsd answered %s status %d, not the %s status %d it is known for",
				sh.name, cl, status, sh.want, sh.wantStatus)
		}
	}
	return nil
}

// runMutate sends N seeded mutations of the seeds.
func runMutate(ctx context.Context, s *sender, dir string, n int, seed uint64, st *stats) error {
	seeds, err := loadSeeds(dir)
	if err != nil {
		return err
	}
	if len(seeds) == 0 {
		return fmt.Errorf("no seeds in %s", dir)
	}
	schemas, err := nfsxdr.Load()
	if err != nil {
		return err
	}
	r := newRng(seed)
	for i := 0; i < n; i++ {
		m := mutate(r, schemas, seeds[r.nextN(uint64(len(seeds)))].call)
		cl, status := s.send(ctx, m.call)
		st.add(cl, status, "")
		st.byOp[m.op]++
	}
	// whatever nfsd makes of a changed request, its answer is a reply
	// that parses, or the connection's close
	if st.counts[malformed] != 0 {
		return fmt.Errorf("%d of %d mutations got a reply that does not parse", st.counts[malformed], n)
	}
	return nil
}
