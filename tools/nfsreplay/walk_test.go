package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

// nfsPayload is the NFS-level payload of M — a call's arguments, or an
// accepted reply's results — and false for a message without one: a
// rejected or denied reply, or an encrypted one.
func nfsPayload(m *message) ([]byte, bool) {
	if m.rpc.wrapped == wrappedPrivacy {
		return nil, false
	}
	if m.rpc.call {
		return m.rpc.args, true
	}
	if m.rpc.acceptStat != 0 || m.rpc.resultsLen < 0 {
		return nil, false
	}
	return m.raw[m.rpc.resultsOff : m.rpc.resultsOff+m.rpc.resultsLen], true
}

// tiled says whether F's parts lie end to end, from where F begins to
// where it ends, each of them tiled so in turn.
func tiled(f *nfsxdr.Field) error {
	switch f.Kind {
	case nfsxdr.KindStruct, nfsxdr.KindFixedArray, nfsxdr.KindVarArray, nfsxdr.KindOptional, nfsxdr.KindUnion:
	default:
		if len(f.Kids) != 0 {
			return fmt.Errorf("%s (%s): a value with parts", f.Name, f.Type)
		}
		return nil
	}
	// a variable array's first part follows its count, and an optional's
	// its boolean; a union's first part is its discriminant
	end := f.Off
	if f.Kind == nfsxdr.KindVarArray || f.Kind == nfsxdr.KindOptional {
		end += 4
	}
	for _, k := range f.Kids {
		if k.Off != end {
			return fmt.Errorf("%s: part %s is at %d, where %d is the next unwalked byte", pathOf(f), k.Name, k.Off, end)
		}
		if err := tiled(k); err != nil {
			return err
		}
		end += k.Len
	}
	if end != f.Off+f.Len {
		return fmt.Errorf("%s: its parts end at %d, its length says %d", pathOf(f), end, f.Off+f.Len)
	}
	return nil
}

// pathOf names F the way a walk error does.
func pathOf(f *nfsxdr.Field) string {
	if f.Name != "" {
		return f.Name
	}
	return f.Type
}

// gssExchange says whether M is a NULL call that opens an RPCSEC_GSS
// context — its argument bytes and its reply's results are the tokens of
// that exchange (RFC 2203 section 5.2), not program arguments — or that
// call's reply. The kernel client opens a context this way before its
// first program call.
func gssExchange(m *message) bool {
	c := m
	if !m.rpc.call {
		if c = m.call; c == nil {
			return false
		}
	}
	if c.rpc.proc != 0 || len(c.raw) < 40 || be32(c.raw[24:28]) != rpcGSS {
		return false
	}
	return be32(c.raw[36:40]) != gssProcData
}

// TestCorpusWalk walks every call and every reply of the corpus by the
// published definitions of its procedure (tools/nfsxdr): the check on
// both the definitions and the walker, since the capture's bytes are the
// protocol as the kernel speaks it. A reply under RPCSEC_GSS integrity
// is walked as the clear payload the tool reads it as; an encrypted one,
// and a context exchange's tokens, are not program bytes and are only
// counted.
func TestCorpusWalk(t *testing.T) {
	schemas, err := nfsxdr.Load()
	if err != nil {
		t.Fatal(err)
	}
	var total struct{ walked, private, tokens int }
	for _, c := range corpusCaptures(t) {
		var fails []string
		walked, payloads, private, tokens := 0, 0, 0, 0
		perProc := map[string]int{}
		for _, m := range c.messages {
			if gssExchange(m) {
				tokens++
				continue
			}
			p, ok := nfsPayload(m)
			if !ok {
				private++
				continue
			}
			payloads++
			call := m.call
			if m.rpc.call {
				call = m
			}
			proc, err := schemas.Procedure(call.rpc.prog, call.rpc.vers, call.rpc.proc)
			if err != nil {
				fails = append(fails, fmt.Sprintf("frame %d: %v", m.Frame, err))
				continue
			}
			typeName := proc.Args
			side := "call"
			if !m.rpc.call {
				typeName, side = proc.Results, "reply"
			}
			f, err := proc.Spec.Walk(typeName, p)
			if err != nil {
				fails = append(fails, fmt.Sprintf("frame %d, %s %s: %v", m.Frame, side, proc.Name, err))
				continue
			}
			if err := tiled(f); err != nil {
				fails = append(fails, fmt.Sprintf("frame %d, %s %s: %v", m.Frame, side, proc.Name, err))
				continue
			}
			walked++
			perProc[proc.Name]++
		}
		if len(fails) > 0 {
			shown := fails
			if len(shown) > 6 {
				shown = shown[:6]
			}
			t.Errorf("%s: %d of %d payloads walked; %d failures, the first:\n  %s",
				c.name, walked, payloads, len(fails), strings.Join(shown, "\n  "))
		}
		total.walked += walked
		total.private += private
		total.tokens += tokens
		t.Logf("%s: %d payloads walked over %d procedures; %d encrypted, %d context-exchange messages",
			c.name, walked, len(perProc), private, tokens)
	}
	t.Logf("corpus: %d payloads walked; %d encrypted, %d context-exchange messages", total.walked, total.private, total.tokens)
	// the corpus is committed, so a count this far below what it holds
	// says payloads were skipped rather than walked
	if total.walked < 1900 {
		t.Errorf("%d payloads walked over the corpus, expected at least 1900", total.walked)
	}
}

// TestSequenceArgsLenAgainstDefinition checks the replay's hand-written
// layout constant against both protocol definitions: RFC 5662's NFSv4.1
// SEQUENCE4args and RFC 7863's NFSv4.2 SEQUENCE4args. The separate v4.2
// definition matters because the earlier fixture repeated the replay's
// mistaken belief that v4.2 appended a client id and flags.
func TestSequenceArgsLenAgainstDefinition(t *testing.T) {
	schemas, err := nfsxdr.Load()
	if err != nil {
		t.Fatal(err)
	}
	v42XDR, err := os.ReadFile("testdata/rfc7863-sequence.x")
	if err != nil {
		t.Fatal(err)
	}
	v42 := nfsxdr.NewSpec("nfs4.2 sequence")
	if err := v42.Parse(string(v42XDR)); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		description string
		minor       uint32
		definition  *nfsxdr.Spec
		expected    int
	}{
		{"NFSv4.1 from RFC 5662", 1, schemas.NFS4, 32},
		{"NFSv4.2 from RFC 7863", 2, v42, 32},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			args := compoundMinor(row.minor, 5, fh(32, 0xaa))
			_, seqArgs, _, ok := compoundLayout(args)
			if !ok || seqArgs < 0 {
				t.Fatal("no SEQUENCE in the compound")
			}
			f, err := row.definition.WalkAt("SEQUENCE4args", args, seqArgs)
			if err != nil {
				t.Fatal(err)
			}
			if f.Len != row.expected || seqArgsLen != row.expected {
				t.Errorf("SEQUENCE4args length = %d by definition, %d by replay; want %d",
					f.Len, seqArgsLen, row.expected)
			}
			if next := seqArgs + f.Len; next+4 > len(args) || be32(args[next:next+4]) != opPutfh {
				t.Error("PUTFH does not follow SEQUENCE by the definition's length")
			}
			if next := seqArgs + seqArgsLen; next+4 > len(args) || be32(args[next:next+4]) != opPutfh {
				t.Error("PUTFH does not follow SEQUENCE by the replay's length")
			}
		})
	}
}
