package main

import (
	"bytes"
	"encoding/hex"
	"math/bits"
	"testing"

	"github.com/randomizedcoder/xtcp2/tools/nfsrpc"
	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

func TestRng(t *testing.T) {
	rows := []struct {
		description string
		seed        uint64
		// want is the generator's first four values: splitmix64, as
		// the reference algorithm gives them for the seed.
		want []uint64
	}{
		{"boundary: seed 0", 0, []uint64{0xe220a8397b1dcdaf, 0x6e789e6aa1b965f4, 0x6c45d188009454f, 0xf88bb8a8724c81ec}},
		{"a seed", 12345, []uint64{0x22118258a9d111a0}},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			r := newRng(row.seed)
			for i, w := range row.want {
				if got := r.next(); got != w {
					t.Errorf("value %d = %#x, want %#x", i, got, w)
				}
			}
		})
	}
	t.Run("nextN stays in 0..N-1, every residue reached", func(t *testing.T) {
		r := newRng(9)
		seen := map[uint64]bool{}
		for i := 0; i < 2000; i++ {
			v := r.nextN(7)
			if v >= 7 {
				t.Fatalf("nextN(7) = %d", v)
			}
			seen[v] = true
		}
		if len(seen) != 7 {
			t.Errorf("nextN(7) reached %d residues over 2000 draws", len(seen))
		}
	})
}

func TestFlatten(t *testing.T) {
	tree := &nfsxdr.Field{Name: "a", Kids: []*nfsxdr.Field{
		{Name: "b", Kids: []*nfsxdr.Field{{Name: "d"}}},
		{Name: "c"},
	}}
	names := make([]string, 0, 4)
	for _, f := range flatten(tree) {
		names = append(names, f.Name)
	}
	if got, want := names, []string{"a", "b", "d", "c"}; len(got) != len(want) {
		t.Errorf("flatten = %v, want %v", got, want)
	}
}

func TestOpsFor(t *testing.T) {
	rows := []struct {
		description string
		field       nfsxdr.Field
		argsLen     int
		want        []string
	}{
		{"boundary: a void value takes no change", nfsxdr.Field{Kind: nfsxdr.KindVoid}, 8, nil},
		{"a word at the end cannot be truncated", nfsxdr.Field{Kind: nfsxdr.KindInt, Off: 4, Len: 4}, 8,
			[]string{opWordMax, opWordZero, opWordUp, opWordBit}},
		{"a word before the end can be cut off", nfsxdr.Field{Kind: nfsxdr.KindInt, Off: 0, Len: 4}, 8,
			[]string{opTruncate, opWordMax, opWordZero, opWordUp, opWordBit}},
		{"a count", nfsxdr.Field{Kind: nfsxdr.KindVarOpaque, Off: 0, Len: 4}, 8,
			[]string{opTruncate, opCountUp, opCountMax}},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			got := opsFor(&row.field, row.argsLen)
			if len(got) == 0 && len(row.want) == 0 {
				return
			}
			if len(got) != len(row.want) {
				t.Errorf("opsFor = %v, want %v", got, row.want)
				return
			}
			for i := range got {
				if got[i] != row.want[i] {
					t.Errorf("opsFor = %v, want %v", got, row.want)
				}
			}
		})
	}
}

func TestApplyFieldOp(t *testing.T) {
	rows := []struct {
		description string
		op          string
		field       nfsxdr.Field
		args        string
		want        string
	}{
		{"truncate cuts at the value's end", opTruncate, nfsxdr.Field{Off: 4, Len: 4}, "00000004 11111111 22222222", "00000004 11111111"},
		{"count+1", opCountUp, nfsxdr.Field{Off: 0, Len: 4, Kind: nfsxdr.KindVarOpaque}, "00000001 aabbccdd", "00000002 aabbccdd"},
		{"boundary: count+1 wraps", opCountUp, nfsxdr.Field{Off: 0, Len: 4, Kind: nfsxdr.KindVarOpaque}, "ffffffff aabbccdd", "00000000 aabbccdd"},
		{"count-max", opCountMax, nfsxdr.Field{Off: 0, Len: 4, Kind: nfsxdr.KindVarArray}, "00000001 aabbccdd", "7fffffff aabbccdd"},
		{"word-max", opWordMax, nfsxdr.Field{Off: 4, Len: 4, Kind: nfsxdr.KindEnum}, "00000001 00000005", "00000001 ffffffff"},
		{"word-zero", opWordZero, nfsxdr.Field{Off: 4, Len: 4, Kind: nfsxdr.KindEnum}, "00000001 00000005", "00000001 00000000"},
		{"word+1", opWordUp, nfsxdr.Field{Off: 4, Len: 4, Kind: nfsxdr.KindEnum}, "00000001 00000005", "00000001 00000006"},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			got := applyFieldOp(newRng(1), row.op, &row.field, hx(row.args))
			if !bytes.Equal(got, hx(row.want)) {
				t.Errorf("args = %x, want %x", got, hx(row.want))
			}
		})
	}
	t.Run("word-bit flips exactly one bit", func(t *testing.T) {
		for seed := uint64(0); seed < 40; seed++ {
			f := nfsxdr.Field{Off: 0, Len: 4, Kind: nfsxdr.KindInt}
			got := applyFieldOp(newRng(seed), opWordBit, &f, hx("00000000"))
			v := be32(got)
			if v == 0 || v&(v-1) != 0 {
				t.Fatalf("seed %d: word-bit gave %08x, not one bit", seed, v)
			}
		}
	})
}

func TestApplyByteOp(t *testing.T) {
	rows := []struct {
		description string
		op          string
		args        string
		check       func(t *testing.T, before, after []byte)
	}{
		{"byte-bit flips one bit", opByteBit, "01020304", func(t *testing.T, before, after []byte) {
			diff := 0
			for i := range before {
				diff += bits.OnesCount8(before[i] ^ after[i])
			}
			if len(after) != len(before) || diff != 1 {
				t.Errorf("bits changed = %d, length %d -> %d", diff, len(before), len(after))
			}
		}},
		{"boundary: byte-bit of nothing changes nothing", opByteBit, "", func(t *testing.T, before, after []byte) {
			if len(after) != 0 {
				t.Errorf("length %d", len(after))
			}
		}},
		{"byte-swap keeps the bytes", opSwap, "0102030405", func(t *testing.T, before, after []byte) {
			if !sameMultiset(before, after) {
				t.Errorf("bytes changed: %x -> %x", before, after)
			}
		}},
		{"extend adds four zero bytes", opExtend, "0102", func(t *testing.T, before, after []byte) {
			if !bytes.Equal(after, hx("010200000000")) {
				t.Errorf("args = %x", after)
			}
		}},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			before := hx(row.args)
			after := applyByteOp(newRng(3), row.op, append([]byte{}, before...))
			row.check(t, before, after)
		})
	}
}

func sameMultiset(a, b []byte) bool {
	var ca, cb [256]int
	for i := range a {
		ca[a[i]]++
	}
	for i := range b {
		cb[b[i]]++
	}
	return ca == cb
}

// TestMutateKeepsHeader runs the generator over sound requests: a
// mutation changes the arguments alone, and changes them unless the change
// can be the identity (a swap of equal bytes, a flip in void arguments).
func TestMutateKeepsHeader(t *testing.T) {
	schemas, err := nfsxdr.Load()
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]nfsrpc.WireCall{
		"getattr3":  request(3, procGetattr, opaque(seq(16))),
		"compound4": request(4, procCompound, compound(1, 2, [][]byte{putfh(16, 0x33), getattr()})),
		"null3":     request(3, procNull, nil),
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			r := newRng(5)
			changed := 0
			for i := 0; i < 300; i++ {
				m := mutate(r, schemas, call)
				if m.call.Program != call.Program || m.call.Version != call.Version || m.call.Proc != call.Proc ||
					m.call.Flavor != call.Flavor || !bytes.Equal(m.call.Credential, call.Credential) {
					t.Fatalf("mutation %s changed the header: %+v", m.op, m.call)
				}
				if !bytes.Equal(m.call.Args, call.Args) {
					changed++
				} else if m.op != opSwap && len(call.Args) > 0 {
					t.Fatalf("mutation %s left the arguments as they were", m.op)
				}
			}
			if len(call.Args) > 0 && changed < 250 {
				t.Errorf("only %d of 300 mutations changed the arguments", changed)
			}
		})
	}
	t.Run("void arguments take the byte-level changes alone", func(t *testing.T) {
		if walkArgs(schemas, request(3, procNull, nil)) != nil {
			t.Error("NULL's arguments walked as a value")
		}
		if walkArgs(schemas, request(99, procNull, nil)) != nil {
			t.Error("an unknown version's arguments walked")
		}
		if walkArgs(schemas, request(3, procGetattr, hx("00000004"))) != nil {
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
		r := newRng(seed)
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

// seq is N bytes of 0, 1, 2, ...: a value whose bytes a swap changes.
func seq(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}
