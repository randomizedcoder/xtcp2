package main

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/randomizedcoder/xtcp2/tools/nfsmutate"
	"github.com/randomizedcoder/xtcp2/tools/nfsrpc"
	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

// TestMutateKeepsHeader runs the generator over sound requests: a mutation
// changes the arguments alone, and changes them unless the change can be
// the identity (a swap of equal bytes, a flip in void arguments).
func TestMutateKeepsHeader(t *testing.T) {
	schemas, err := nfsxdr.Load()
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]nfsrpc.WireCall{
		"getattr3":  request(3, procGetattr, opaque(fh(16, 0x11))),
		"compound4": request(4, procCompound, compound(1, 2, [][]byte{putfh(16, 0x33), getattr()})),
		"null3":     request(3, procNull, nil),
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			r := nfsmutate.New(5)
			changed := 0
			for i := 0; i < 300; i++ {
				m := mutate(r, schemas, call)
				if m.call.Program != call.Program || m.call.Version != call.Version || m.call.Proc != call.Proc ||
					m.call.Flavor != call.Flavor || !bytes.Equal(m.call.Credential, call.Credential) {
					t.Fatalf("mutation %s changed the header: %+v", m.op, m.call)
				}
				if !bytes.Equal(m.call.Args, call.Args) {
					changed++
				} else if m.op != nfsmutate.OpSwap && len(call.Args) > 0 {
					t.Fatalf("mutation %s left the arguments as they were", m.op)
				}
			}
			if len(call.Args) > 0 && changed < 250 {
				t.Errorf("only %d of 300 mutations changed the arguments", changed)
			}
		})
	}
	t.Run("void arguments take the byte-level changes alone", func(t *testing.T) {
		target := func(c nfsrpc.WireCall) nfsmutate.Target {
			return nfsmutate.Target{Program: c.Program, Version: c.Version, Proc: c.Proc, Bytes: c.Args}
		}
		if nfsmutate.Walk(schemas, target(request(3, procNull, nil))) != nil {
			t.Error("NULL's arguments walked as a value")
		}
		if nfsmutate.Walk(schemas, target(request(99, procNull, nil))) != nil {
			t.Error("an unknown version's arguments walked")
		}
		if nfsmutate.Walk(schemas, target(request(3, procGetattr, hx("00000004")))) != nil {
			t.Error("a handle past the end of the arguments walked")
		}
	})
}

func TestMutateDeterministic(t *testing.T) {
	schemas, err := nfsxdr.Load()
	if err != nil {
		t.Fatal(err)
	}
	call := request(4, procCompound, compound(1, 2, [][]byte{putfh(16, 0x33), getattr()}))
	run := func(seed uint64) (out []string) {
		r := nfsmutate.New(seed)
		for i := 0; i < 500; i++ {
			m := mutate(r, schemas, call)
			out = append(out, m.op+" "+hex.EncodeToString(m.call.Args))
		}
		return out
	}
	if a, b := run(11), run(11); !equalStrings(a, b) {
		t.Error("two runs of seed 11 differ")
	}
	if a, b := run(11), run(12); equalStrings(a, b) {
		t.Error("seeds 11 and 12 gave the same mutations")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
