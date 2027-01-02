package main

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"

	"github.com/randomizedcoder/xtcp2/tools/nfsmutate"
	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

// The reply side of the wire mutation (docs/nfs/analysis-plan.md, N6-T03):
// the replay server is the proxy between the kernel NFS client and the
// capture's replies, and the mutator changes a reply on its way out. Only a
// reply's results are changed — its RPC header is left as the capture had
// it — so the client's RPC layer takes the reply and hands what follows to
// the NFS decoders: that is the surface being fuzzed, the client's reading
// of a server's answers.
//
// Two kinds of change. A shape is a hand-crafted one, applied to every reply
// it fits, for a known-bad answer the client must refuse cleanly; and the
// seeded change is one field of the results, read by the walker's definition
// of the procedure, or one byte of them, applied to one reply in RATE,
// chosen by the request's own bytes: the same request is changed the same
// way in every run of a seed, whatever the client's timing.

// The shapes, by name.
const (
	// shapeShortReaddir cuts a READDIR reply's results short, inside its
	// list of entries: the list the client is told to expect is longer
	// than the bytes that carry it.
	shapeShortReaddir = "short-readdir"
	// shapeStatusUnknown sets a reply's NFS status to a value no protocol
	// defines, so the client's mapping of a status to an errno is asked
	// about one it has never seen.
	shapeStatusUnknown = "status-unknown"
)

// statusUnknown is the status shapeStatusUnknown writes: large, positive
// as a signed word, and defined by no version of the protocol.
const statusUnknown = 0x7fffffff

// shapes are the hand-crafted changes to a reply.
var shapes = []string{shapeShortReaddir, shapeStatusUnknown}

// readdirProcs are the NFSv3 procedures whose results are a directory
// listing (RFC 1813 section 3), by number.
var readdirProcs = map[uint32]bool{17: true, 20: true}

// mutationOptions says which replies are changed, and how.
type mutationOptions struct {
	// Shape is a hand-crafted change, by name, applied to every reply it
	// fits; empty for none.
	Shape string
	// Seed chooses the seeded changes, and Rate is the share of replies
	// that take one — one in Rate; 0 for none.
	Seed uint64
	Rate uint64
	// Arm is a token: nothing is changed until a request's arguments hold
	// it, so a client can mount unopposed and ask for the changes after —
	// the first request naming it arms the mutator, itself unopposed.
	// Empty: armed from the first reply.
	Arm string
}

// mutator changes replies before the client reads them. What became of
// each is counted through count, the server's own locked counters.
type mutator struct {
	schemas *nfsxdr.Schemas
	shape   string
	seed    uint64
	rate    uint64
	arm     []byte

	mu      sync.Mutex
	armed   bool
	count   func(name string)
	logf    func(format string, args ...any)
	verbose bool
}

// newMutator is the mutator of OPTIONS, or nil when it changes nothing: no
// shape and no rate.
func newMutator(o mutationOptions, count func(string), logf func(string, ...any), verbose bool) (*mutator, error) {
	// a seed with no rate to apply it at is a mistake to hear of, not a
	// request to change nothing
	if o.Rate == 0 && o.Seed != 0 {
		return nil, fmt.Errorf("a mutation seed needs a rate")
	}
	if o.Shape == "" && o.Rate == 0 {
		return nil, nil
	}
	if o.Shape != "" && !knownShape(o.Shape) {
		return nil, fmt.Errorf("unknown reply shape %q: one of %s", o.Shape, strings.Join(shapes, ", "))
	}
	schemas, err := nfsxdr.Load()
	if err != nil {
		return nil, err
	}
	return &mutator{schemas: schemas, shape: o.Shape, seed: o.Seed, rate: o.Rate, arm: []byte(o.Arm),
		armed: o.Arm == "", count: count, logf: logf, verbose: verbose}, nil
}

func knownShape(s string) bool {
	for _, k := range shapes {
		if k == s {
			return true
		}
	}
	return false
}

// armedFor says whether REQ's reply is to be changed; the first request
// whose arguments hold the arm token arms the mutator, and is not changed.
func (m *mutator) armedFor(req rpcMsg) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.armed {
		return true
	}
	if len(m.arm) == 0 || !bytes.Contains(req.args, m.arm) {
		return false
	}
	m.armed = true
	m.count("armed")
	return false
}

// resultsOffset is where a reply's results begin: after the header of an
// accepted reply with the null verifier and the success status, the shape
// every reply the server serves has. A reply of any other shape is not
// changed: its bytes are not a procedure's results.
func resultsOffset(reply []byte) (int, bool) {
	if len(reply) < 24 || be32(reply[4:8]) != 1 || be32(reply[8:12]) != 0 ||
		be32(reply[12:16]) != 0 || be32(reply[16:20]) != 0 || be32(reply[20:24]) != 0 {
		return 0, false
	}
	return 24, true
}

// apply changes REPLY, the server's answer to REQ, and returns the reply
// the client is given.
func (m *mutator) apply(req rpcMsg, reply []byte) []byte {
	if m == nil || req.prog != progNFS {
		return reply
	}
	if !m.armedFor(req) {
		m.count("left: not armed")
		return reply
	}
	off, ok := resultsOffset(reply)
	if !ok {
		m.count("left: not a successful reply")
		return reply
	}
	results := reply[off:]
	target := nfsmutate.Target{Program: req.prog, Version: req.vers, Proc: req.proc, Results: true, Bytes: results}
	if m.shape != "" {
		if changed, op := m.applyShape(req, target); changed != nil {
			m.count("changed by shape " + m.shape)
			if m.verbose {
				m.logf("xid %08x: reply changed: shape %s (%s)", req.xid, m.shape, op)
			}
			return append(append([]byte{}, reply[:off]...), changed...)
		}
	}
	if m.rate == 0 || m.key(req)%m.rate != 0 {
		m.count("left: not chosen")
		return reply
	}
	if nfsmutate.Walk(m.schemas, target) == nil {
		m.count("left: results not read")
		return reply
	}
	mut := nfsmutate.Mutate(nfsmutate.New(m.key(req)^m.seed), m.schemas, target)
	m.count("mutation " + mut.Op)
	if m.verbose {
		m.logf("xid %08x: reply changed: %s", req.xid, mut.Op)
	}
	return append(append([]byte{}, reply[:off]...), mut.Bytes...)
}

// key is the request's own: the same request has the same key in every run.
func (m *mutator) key(req rpcMsg) uint64 {
	h := fnv.New64a()
	var w [4]byte
	for _, v := range []uint32{req.prog, req.vers, req.proc} {
		put32(w[:], v)
		_, _ = h.Write(w[:])
	}
	_, _ = h.Write(req.args)
	return h.Sum64()
}

// applyShape applies the mutator's shape to a reply's results, and returns
// them changed, with what was done; nil when the shape does not fit them.
func (m *mutator) applyShape(req rpcMsg, target nfsmutate.Target) ([]byte, string) {
	switch m.shape {
	case shapeShortReaddir:
		if req.vers == 3 && readdirProcs[req.proc] {
			return cutShort(target.Bytes), "cut inside the entries"
		}
		if req.vers == 4 && req.proc == 1 && hasType(nfsmutate.Walk(m.schemas, target), "READDIR4res") {
			return cutShort(target.Bytes), "cut inside the entries"
		}
	case shapeStatusUnknown:
		// every status of the results: a procedure's own, or each
		// operation's in a compound -- the client reads the operations'
		// and takes the compound's only for a reply with no results
		// (fs/nfs/nfs4xdr.c, decode_compound_hdr). A results the walker cannot read
		// keeps its first word as its status.
		fields := nfsmutate.Flatten(nfsmutate.Walk(m.schemas, target))
		out := append([]byte{}, target.Bytes...)
		n := 0
		for _, f := range fields {
			if f.Name == "status" && f.Len == 4 && f.Off+4 <= len(out) {
				put32(out[f.Off:], statusUnknown)
				n++
			}
		}
		if n == 0 && len(out) >= 4 {
			put32(out, statusUnknown)
			n = 1
		}
		if n > 0 {
			return out, fmt.Sprintf("%d status set to %d", n, statusUnknown)
		}
	}
	return nil, ""
}

// cutShort cuts RESULTS to three quarters of their length, on a word
// boundary: the entries of a listing are the body of a READDIR reply, and
// the cut falls among them.
func cutShort(results []byte) []byte {
	n := len(results) * 3 / 4
	return results[:n&^3]
}

// hasType says whether TREE holds a value of type NAME.
func hasType(tree *nfsxdr.Field, name string) bool {
	for _, f := range nfsmutate.Flatten(tree) {
		if f.Type == name {
			return true
		}
	}
	return false
}

// seedFor is the seed the mutator is given from the flag's value: none
// where the flag was left at 0 and there is no rate to apply a seed at;
// the generator's default where there is a rate and no seed was given;
// and the value given otherwise -- a seed given without a rate reaches
// the mutator, which says a seed needs a rate.
func seedFor(flag, rate uint64) uint64 {
	if flag == 0 {
		if rate == 0 {
			return 0
		}
		return 1
	}
	return flag
}
