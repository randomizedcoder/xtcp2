// tools/nfsreplay/corpus_test.go
//
// The committed corpus, pkg/nfswire/testdata/<kernel>.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestCorpus indexes the committed corpus and checks it: the manifest and
// the indexes are what this code writes; in every capture the RPC messages
// tile each connection's two directions, the frames' bytes are accounted for
// exactly, every call has its reply, and every message has a phase.
func TestCorpus(t *testing.T) {
	root := filepath.Join("..", "..", "pkg", "nfswire", "testdata")
	manifests, err := filepath.Glob(filepath.Join(root, "*", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifests) == 0 {
		t.Skip("no corpus is checked in")
	}
	for _, manifestPath := range manifests {
		dir := filepath.Dir(manifestPath)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			committed, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			var m manifest
			if err := json.Unmarshal(committed, &m); err != nil {
				t.Fatal(err)
			}
			g, err := generate(dir, m.Kernel, m.SourceCommit)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range g.names {
				want, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(want, g.files[name]) {
					t.Errorf("%s is stale: run nfsreplay index -dir %s -kernel %s -source-commit %s", name, dir, m.Kernel, m.SourceCommit)
				}
			}
			_, captures, err := buildManifest(dir, m.Kernel, m.SourceCommit)
			if err != nil {
				t.Fatal(err)
			}
			if len(captures) != len(m.Captures) {
				t.Fatalf("%d captures indexed, %d in the manifest", len(captures), len(m.Captures))
			}
			for _, c := range captures {
				t.Run(c.name, func(t *testing.T) {
					checkTiling(t, c)
					checkFrames(t, c)
					checkPairing(t, c)
				})
			}
		})
	}
}

// checkTiling: on every TCP direction the messages follow one another from
// offset 4, each 4-byte record header in front of its message.
func checkTiling(t *testing.T, c *capture) {
	t.Helper()
	type side struct {
		stream int
		dir    string
	}
	next := map[side]int{}
	for i, m := range c.messages {
		if m.Transport != "tcp" {
			continue
		}
		s := side{m.Stream, m.Dir}
		if want, seen := next[s]; seen && m.Offset != want {
			t.Fatalf("message %d: stream %d %s has it at offset %d, where the last one ended (%d)", i, m.Stream, m.Dir, m.Offset, want)
		} else if !seen && m.Offset != 4 {
			t.Fatalf("message %d: stream %d %s begins at offset %d, not 4", i, m.Stream, m.Dir, m.Offset)
		}
		next[s] = m.Offset + m.Length + 4
	}
}

// checkFrames: the bytes the index attributes to each frame are the bytes of
// that frame's payload on the RPC streams, so that a proxy cutting at an
// injection point sees the message the index means.
func checkFrames(t *testing.T, c *capture) {
	t.Helper()
	packets, err := readCapturePackets(c)
	if err != nil {
		t.Fatal(err)
	}
	rpc := map[connKey]bool{}
	for _, s := range c.streams {
		if s.isRPC() {
			rpc[connKeyOf(s.initiator, s.responder)] = true
		}
	}
	carried := map[int]int{}
	for _, p := range packets {
		seg, ok, err := parseSegment(p.frame, c.linkType, p.data)
		if err != nil {
			t.Fatal(err)
		}
		if ok && rpc[connKeyOf(seg.src, seg.dst)] {
			carried[p.frame] += len(seg.payload)
		}
	}
	indexed := map[int]int{}
	for _, m := range c.messages {
		if m.Transport == "udp" {
			// a datagram is a message, header included
			indexed[m.Frame] += m.Length
		}
	}
	for _, s := range c.streams {
		if s.udp {
			continue
		}
		for _, d := range []*direction{s.c2s, s.s2c} {
			if d == nil {
				continue
			}
			for _, span := range d.spans {
				indexed[span.frame] += span.to - span.from
			}
		}
	}
	for frame, n := range carried {
		if indexed[frame] != n {
			t.Fatalf("frame %d carries %d bytes of RPC; the index places %d there", frame, n, indexed[frame])
		}
	}
	for frame := range indexed {
		if carried[frame] == 0 {
			t.Fatalf("the index places %d bytes in frame %d, which carries no RPC", indexed[frame], frame)
		}
	}
}

func readCapturePackets(c *capture) ([]packet, error) {
	f, err := os.Open(c.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	_, packets, err := readPcap(f)
	return packets, err
}

// checkPairing: every call is answered, every reply that carries a status
// has it, and every message is in a phase. A marker need not have messages
// after it: a step the client served from its caches makes no RPC calls.
func checkPairing(t *testing.T, c *capture) {
	t.Helper()
	for i, m := range c.messages {
		if m.Phase == "" {
			t.Fatalf("message %d (frame %d) is in no phase", i, m.Frame)
		}
		call := m
		if !m.rpc.call {
			call = m.call
		}
		if call == nil {
			t.Fatalf("message %d (frame %d) is paired with nothing", i, m.Frame)
		}
		if m.rpc.call && m.reply == nil {
			t.Fatalf("%s at frame %d has no reply", describeProcedure(call), m.Frame)
		}
		// a privacy-protected reply's results are encrypted: no status to read
		if !m.rpc.call && m.State == "ok" && m.Wrapped != wrappedPrivacy && statusFirst(call.rpc.prog, call.rpc.proc) && m.Status == nil {
			t.Fatalf("the reply at frame %d to %s carries no status", m.Frame, describeProcedure(call))
		}
	}
}

func describeProcedure(m *message) string {
	return fmt.Sprintf("program %d version %d proc %d", m.rpc.prog, m.rpc.vers, m.rpc.proc)
}

// corpusCaptures indexes every capture of the committed corpus.
func corpusCaptures(t *testing.T) []*capture {
	t.Helper()
	root := filepath.Join("..", "..", "pkg", "nfswire", "testdata")
	manifests, err := filepath.Glob(filepath.Join(root, "*", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var captures []*capture
	for _, manifestPath := range manifests {
		committed, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatal(err)
		}
		var m manifest
		if err := json.Unmarshal(committed, &m); err != nil {
			t.Fatal(err)
		}
		_, cs, err := buildManifest(filepath.Dir(manifestPath), m.Kernel, m.SourceCommit)
		if err != nil {
			t.Fatal(err)
		}
		captures = append(captures, cs...)
	}
	if len(captures) == 0 {
		t.Skip("no corpus is checked in")
	}
	return captures
}

// TestCorpusSequence checks the layout the replay depends on, over every
// SEQUENCE compound in the corpus: the operation after SEQUENCE's arguments
// is an opcode the protocol defines, and every SEQUENCE reply's sequence
// number is its call's.
func TestCorpusSequence(t *testing.T) {
	const highestOp = 58 // DESTROY_CLIENTID
	for _, c := range corpusCaptures(t) {
		for _, m := range c.messages {
			if !m.rpc.call || m.rpc.prog != progNFS || m.rpc.vers != 4 || m.rpc.proc != 1 || m.reply == nil {
				continue
			}
			_, seqArgs, minor, ok := compoundLayout(m.rpc.args)
			if !ok || seqArgs < 0 {
				continue
			}
			next := seqArgs + seqArgsLen(minor)
			if next > len(m.rpc.args) {
				t.Errorf("%s frame %d: the compound ends inside SEQUENCE's arguments", c.name, m.Frame)
				continue
			}
			// a compound of SEQUENCE alone has nothing after it
			if next+4 > len(m.rpc.args) {
				continue
			}
			if op := be32(m.rpc.args[next : next+4]); op == 0 || op > highestOp {
				t.Errorf("%s frame %d: op %d follows SEQUENCE: the arguments' length is wrong", c.name, m.Frame, op)
			}
			_, key1 := matchKeys(m.rpc.prog, m.rpc.vers, m.rpc.proc, m.rpc.args)
			if first := be32(m.rpc.args[next : next+4]); first == opPutfh {
				// the object of the key is the file handle: it ends where
				// the next operation begins
				end := next + len(key1)
				if end <= next+4 || end > len(m.rpc.args) {
					t.Errorf("%s frame %d: the key's object is %d bytes, from a PUTFH at %d of %d", c.name, m.Frame, len(key1), next, len(m.rpc.args))
				} else if end < len(m.rpc.args) {
					if op := be32(m.rpc.args[end : end+4]); op == 0 || op > highestOp {
						t.Errorf("%s frame %d: op %d follows the key's object", c.name, m.Frame, op)
					}
				}
			}
			// the reply's results: the compound's status, its tag, the
			// number of results, then SEQUENCE's: opcode, status, session
			// id, sequence number
			r := m.reply.rpc
			if r.acceptStat != 0 || len(m.reply.raw) < r.resultsOff+4 {
				continue // rejected: the reply carries its status alone
			}
			if r.resultsLen < 0 {
				continue // sealed
			}
			res := m.reply.raw[r.resultsOff : r.resultsOff+r.resultsLen]
			if be32(res[0:4]) != 0 {
				continue // the compound failed: its status is the whole of its results
			}
			tag := int(be32(res[4:8]))
			pos := 4 + 4 + pad4(tag) + 4
			if len(res) < pos+28 || be32(res[pos:pos+4]) != opSequence || be32(res[pos+4:pos+8]) != 0 {
				t.Errorf("%s frame %d: the reply's first result is not a successful SEQUENCE: %d bytes of results %x; call %x", c.name, m.Frame, len(res), res[:min(len(res), 64)], m.rpc.args[:min(len(m.rpc.args), 48)])
				continue
			}
			want := be32(m.rpc.args[seqArgs+16 : seqArgs+20])
			if got := be32(res[pos+24 : pos+28]); got != want {
				t.Errorf("%s frame %d: reply sequence number %d, the call's %d", c.name, m.Frame, got, want)
			}
		}
	}
}
