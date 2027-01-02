package nfsmutate

import (
	"bytes"
	"encoding/hex"
	"math/bits"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

func TestRng(t *testing.T) {
	rows := []struct {
		description string
		seed        uint64
		// expected is the generator's first values: splitmix64, as the
		// reference algorithm gives them for the seed.
		expected []uint64
	}{
		{"boundary: seed 0", 0, []uint64{0xe220a8397b1dcdaf, 0x6e789e6aa1b965f4, 0x6c45d188009454f, 0xf88bb8a8724c81ec}},
		{"a seed", 12345, []uint64{0x22118258a9d111a0}},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			r := New(row.seed)
			for i, want := range row.expected {
				if got := r.Next(); got != want {
					t.Errorf("value %d = %#x, want %#x", i, got, want)
				}
			}
		})
	}
	t.Run("NextN stays in 0..N-1, every residue reached", func(t *testing.T) {
		r := New(9)
		seen := map[uint64]bool{}
		for i := 0; i < 2000; i++ {
			v := r.NextN(7)
			if v >= 7 {
				t.Fatalf("NextN(7) = %d", v)
			}
			seen[v] = true
		}
		if len(seen) != 7 {
			t.Errorf("NextN(7) reached %d residues over 2000 draws", len(seen))
		}
	})
}

func TestFlatten(t *testing.T) {
	tree := &nfsxdr.Field{Name: "a", Kids: []*nfsxdr.Field{
		{Name: "b", Kids: []*nfsxdr.Field{{Name: "d"}}},
		{Name: "c"},
	}}
	names := make([]string, 0, 4)
	for _, f := range Flatten(tree) {
		names = append(names, f.Name)
	}
	if got, want := strings.Join(names, ","), "a,b,d,c"; got != want {
		t.Errorf("Flatten = %s, want %s", got, want)
	}
	if Flatten(nil) != nil {
		t.Error("Flatten(nil) is not nil")
	}
}

func TestOpsFor(t *testing.T) {
	rows := []struct {
		description string
		field       nfsxdr.Field
		length      int
		expected    []string
	}{
		{"boundary: a void value takes no change", nfsxdr.Field{Kind: nfsxdr.KindVoid}, 8, nil},
		{"a word at the end cannot be truncated", nfsxdr.Field{Kind: nfsxdr.KindInt, Off: 4, Len: 4}, 8,
			[]string{OpWordMax, OpWordZero, OpWordUp, OpWordBit}},
		{"a word before the end can be cut off", nfsxdr.Field{Kind: nfsxdr.KindInt, Off: 0, Len: 4}, 8,
			[]string{OpTruncate, OpWordMax, OpWordZero, OpWordUp, OpWordBit}},
		{"a count", nfsxdr.Field{Kind: nfsxdr.KindVarOpaque, Off: 0, Len: 4}, 8,
			[]string{OpTruncate, OpCountUp, OpCountMax}},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			got := OpsFor(&row.field, row.length)
			if strings.Join(got, ",") != strings.Join(row.expected, ",") {
				t.Errorf("OpsFor = %v, want %v", got, row.expected)
			}
		})
	}
}

func TestApplyField(t *testing.T) {
	rows := []struct {
		description string
		op          string
		field       nfsxdr.Field
		buf         string
		expected    string
	}{
		{"truncate cuts at the value's end", OpTruncate, nfsxdr.Field{Off: 4, Len: 4}, "00000004 11111111 22222222", "00000004 11111111"},
		{"count+1", OpCountUp, nfsxdr.Field{Off: 0, Kind: nfsxdr.KindVarOpaque}, "00000001 aabbccdd", "00000002 aabbccdd"},
		{"boundary: count+1 wraps", OpCountUp, nfsxdr.Field{Off: 0, Kind: nfsxdr.KindVarOpaque}, "ffffffff aabbccdd", "00000000 aabbccdd"},
		{"count-max", OpCountMax, nfsxdr.Field{Off: 0, Kind: nfsxdr.KindVarArray}, "00000001 aabbccdd", "7fffffff aabbccdd"},
		{"word-max", OpWordMax, nfsxdr.Field{Off: 4, Kind: nfsxdr.KindEnum}, "00000001 00000005", "00000001 ffffffff"},
		{"word-zero", OpWordZero, nfsxdr.Field{Off: 4, Kind: nfsxdr.KindEnum}, "00000001 00000005", "00000001 00000000"},
		{"word+1", OpWordUp, nfsxdr.Field{Off: 4, Kind: nfsxdr.KindEnum}, "00000001 00000005", "00000001 00000006"},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			before := hx(row.buf)
			got := ApplyField(New(1), row.op, &row.field, before)
			if !bytes.Equal(got, hx(row.expected)) {
				t.Errorf("buf = %x, want %x", got, hx(row.expected))
			}
			if !bytes.Equal(before, hx(row.buf)) {
				t.Errorf("the buffer given was written to: %x", before)
			}
		})
	}
	t.Run("word-bit flips exactly one bit", func(t *testing.T) {
		for seed := uint64(0); seed < 40; seed++ {
			f := nfsxdr.Field{Off: 0, Kind: nfsxdr.KindInt}
			v := be32(ApplyField(New(seed), OpWordBit, &f, hx("00000000")))
			if v == 0 || v&(v-1) != 0 {
				t.Fatalf("seed %d: word-bit gave %08x, not one bit", seed, v)
			}
		}
	})
}

func TestApplyByte(t *testing.T) {
	rows := []struct {
		description string
		op          string
		buf         string
		check       func(t *testing.T, before, after []byte)
	}{
		{"byte-bit flips one bit", OpByteBit, "01020304", func(t *testing.T, before, after []byte) {
			diff := 0
			for i := range before {
				diff += bits.OnesCount8(before[i] ^ after[i])
			}
			if len(after) != len(before) || diff != 1 {
				t.Errorf("bits changed = %d, length %d -> %d", diff, len(before), len(after))
			}
		}},
		{"boundary: byte-bit of nothing changes nothing", OpByteBit, "", func(t *testing.T, before, after []byte) {
			if len(after) != 0 {
				t.Errorf("length %d", len(after))
			}
		}},
		{"byte-swap keeps the bytes", OpSwap, "0102030405", func(t *testing.T, before, after []byte) {
			if !sameMultiset(before, after) {
				t.Errorf("bytes changed: %x -> %x", before, after)
			}
		}},
		{"extend adds four zero bytes", OpExtend, "0102", func(t *testing.T, before, after []byte) {
			if !bytes.Equal(after, hx("010200000000")) {
				t.Errorf("buf = %x", after)
			}
		}},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			before := hx(row.buf)
			after := ApplyByte(New(3), row.op, before)
			row.check(t, before, after)
			if !bytes.Equal(before, hx(row.buf)) {
				t.Errorf("the buffer given was written to: %x", before)
			}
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

// TestWalkByDefinition reads a payload by its procedure's definition: a
// call's arguments and a reply's results, and nothing where there is no
// definition to read by.
func TestWalkByDefinition(t *testing.T) {
	schemas, err := nfsxdr.Load()
	if err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		description string
		target      Target
		// root is the name of the type the payload is read as; empty when
		// it is not read.
		root string
	}{
		{"a call's arguments", Target{Program: 100003, Version: 3, Proc: 1, Bytes: hx("00000010" + strings.Repeat("11", 16))}, "GETATTR3args"},
		{"a reply's results", Target{Program: 100003, Version: 3, Proc: 1, Results: true, Bytes: hx("00000001")}, "GETATTR3res"},
		{"boundary: NULL's arguments", Target{Program: 100003, Version: 3, Proc: 0}, ""},
		{"boundary: an unknown procedure", Target{Program: 100003, Version: 3, Proc: 255, Bytes: hx("00000000")}, ""},
		{"negative: arguments past the end of the payload", Target{Program: 100003, Version: 3, Proc: 1, Bytes: hx("00000004")}, ""},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			f := Walk(schemas, row.target)
			switch {
			case row.root == "" && f != nil:
				t.Errorf("walked as %s, want nothing", f.Type)
			case row.root != "" && f == nil:
				t.Errorf("not walked, want %s", row.root)
			case f != nil && f.Type != row.root:
				t.Errorf("walked as %s, want %s", f.Type, row.root)
			}
		})
	}
}

// hx parses S as hex, spaces ignored.
func hx(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic(err)
	}
	return b
}
