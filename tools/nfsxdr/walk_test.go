package nfsxdr

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// walkSpec holds a type of each kind, small enough to write bytes for.
const walkSpec = `
enum color { RED = 1, GREEN = 2, BLUE = 3 };
typedef unsigned int uint32_t;
struct pair { int a; uint32_t b; };
typedef opaque digest[4];
typedef string label<8>;
typedef int nums<3>;
typedef int many[2];
struct opts { pair *p; int tail; };
struct flag { bool on; int x; };
union chosen switch (int which) { case 1: int one; case 2: hyper two; default: void; };
union nodeless switch (int which) { case 1: int one; };
struct node { int v; node *next; };
struct chain { chain *next; };
union bycolor switch (color c) { case RED: int r; case GREEN: int g; default: void; };
`

func walkSchema(t *testing.T) *Spec {
	t.Helper()
	s := NewSpec("test")
	if err := s.Parse(walkSpec); err != nil {
		t.Fatal(err)
	}
	return s
}

// fromHex makes bytes of a string of hexadecimal digits.
func fromHex(t *testing.T, s string) []byte {
	t.Helper()
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' {
			return -1
		}
		return r
	}, s)
	if len(s)%2 != 0 {
		t.Fatalf("hex %q has an odd number of digits", s)
	}
	b := make([]byte, len(s)/2)
	for i := range b {
		var v byte
		if _, err := fmt.Sscanf(s[2*i:2*i+2], "%x", &v); err != nil {
			t.Fatalf("hex %q: %v", s, err)
		}
		b[i] = v
	}
	return b
}

// sketch describes a walked value: where it is and how long, its value
// (by name for an enum), its bytes, and its parts likewise.
func sketch(f *Field) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s@%d+%d", f.Name, f.Off, f.Len)
	switch f.Kind {
	case KindEnum:
		fmt.Fprintf(&b, "=%d", f.Value)
		if f.Label != "" {
			fmt.Fprintf(&b, " %s", f.Label)
		}
	case KindInt, KindBool, KindHyper, KindFloat, KindDouble, KindUnion, KindVarArray, KindOptional:
		fmt.Fprintf(&b, "=%d", f.Value)
		if f.Kind == KindUnion && f.Label != "" {
			fmt.Fprintf(&b, " %s", f.Label)
		}
	case KindFixedOpaque:
		fmt.Fprintf(&b, "=%q", f.Bytes)
	case KindVarOpaque:
		fmt.Fprintf(&b, "=%d %q", f.Value, f.Bytes)
	case KindVoid, KindFixedArray, KindStruct, KindRef:
		// nothing but the parts that follow
	}
	if len(f.Kids) > 0 {
		b.WriteString("{")
		for i, k := range f.Kids {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString(sketch(k))
		}
		b.WriteString("}")
	}
	return b.String()
}

// TestWalk walks bytes as a type and checks what is found there, or the
// error that says where the bytes stopped matching.
func TestWalk(t *testing.T) {
	schema := walkSchema(t)
	deep := make([]byte, 4*(maxDepth+8))
	for i := range deep {
		if i%4 == 3 {
			deep[i] = 1 // chain.next, present, at every level
		}
	}
	tests := []struct {
		description string
		typeName    string
		hex         string
		bytes       []byte // in place of hex, when long
		off         int    // for WalkAt; the rows otherwise walk from 0
		at          bool   // walk at off, not the whole buffer
		lookup      bool   // the error is in finding the type, not in the bytes
		expected    string // the value's sketch
		wantErr     string // text the error holds
	}{
		{description: "an int", typeName: "int", hex: "00000005", expected: "@0+4=5"},
		{description: "an int with its high bit set is read as it lies", typeName: "int", hex: "ffffffff", expected: "@0+4=4294967295"},
		{description: "an int cut short", typeName: "int", hex: "000000", wantErr: "byte 0: truncated: 4 bytes wanted, 3 left"},
		{description: "a byte after an int", typeName: "int", hex: "00000005ff", wantErr: "byte 4: 1 bytes follow the value"},
		{description: "an enum's value, named", typeName: "color", hex: "00000002", expected: "@0+4=2 GREEN"},
		{description: "an enum's value, outside its members", typeName: "color", hex: "00000007", expected: "@0+4=7"},
		{description: "a hyper", typeName: "hyper", hex: "00000001 00000002", expected: "@0+8=4294967298"},
		{description: "a float, as its four bytes", typeName: "float", hex: "3f800000", expected: "@0+4=1065353216"},
		{description: "a double, as its eight bytes", typeName: "double", hex: "3ff00000 00000000", expected: "@0+8=4607182418800017408"},
		{description: "a fixed opaque", typeName: "digest", hex: "01020304", expected: `@0+4="\x01\x02\x03\x04"`},
		{description: "a fixed opaque cut short", typeName: "digest", hex: "010203", wantErr: "byte 0: truncated: 4 bytes wanted, 3 left"},
		{description: "a string, padded to a word", typeName: "label", hex: "00000003 61626300", expected: `@0+8=3 "abc"`},
		{description: "a string of no bytes", typeName: "label", hex: "00000000", expected: `@0+4=0 ""`},
		{description: "a string over its bound", typeName: "label", hex: "00000009 61626364", wantErr: "byte 0: 9 bytes, more than the 8 allowed"},
		{description: "a string whose bytes are cut short", typeName: "label", hex: "00000004 6162", wantErr: "byte 0: truncated: 4 bytes wanted, 2 left"},
		{description: "a variable array's elements follow its count", typeName: "nums", hex: "00000002 0000000a 0000000b", expected: "@0+12=2{[0]@4+4=10 [1]@8+4=11}"},
		{description: "a variable array of no elements", typeName: "nums", hex: "00000000", expected: "@0+4=0"},
		{description: "a variable array over its bound", typeName: "nums", hex: "00000004 00000001", wantErr: "byte 0: 4 elements, more than the 3 allowed"},
		{description: "a variable array for more elements than there are bytes", typeName: "nums", hex: "00000003 0000000a", wantErr: "byte 0: truncated: 3 elements of at least 4 bytes, 4 left"},
		{description: "a fixed array", typeName: "many", hex: "00000001 00000002", expected: "@0+8{[0]@0+4=1 [1]@4+4=2}"},
		{description: "a fixed array cut short", typeName: "many", hex: "00000001", wantErr: "byte 0: truncated: 2 elements of at least 4 bytes, 4 left"},
		{description: "an optional that is present", typeName: "opts", hex: "00000001 00000005 00000006 00000007", expected: "@0+16{p@0+12=1{@4+8{a@4+4=5 b@8+4=6}} tail@12+4=7}"},
		{description: "an optional that is absent", typeName: "opts", hex: "00000000 00000007", expected: "@0+8{p@0+4=0 tail@4+4=7}"},
		{description: "an optional's boolean is anything but zero", typeName: "opts", hex: "00000002 00000005 00000006 00000007", expected: "@0+16{p@0+12=2{@4+8{a@4+4=5 b@8+4=6}} tail@12+4=7}"},
		{description: "an optional absent at the last byte", typeName: "opts", hex: "00000000", wantErr: "byte 4: truncated: 4 bytes wanted, 0 left"},
		{description: "a struct's members lie end to end", typeName: "pair", hex: "00000001 ffffffff", expected: "@0+8{a@0+4=1 b@4+4=4294967295}"},
		{description: "a bool member", typeName: "flag", hex: "00000001 00000005", expected: "@0+8{on@0+4=1 x@4+4=5}"},
		{description: "a union's first arm", typeName: "chosen", hex: "00000001 00000009", expected: "@0+8=1{which@0+4=1 one@4+4=9}"},
		{description: "a union's second arm, eight bytes", typeName: "chosen", hex: "00000002 00000000 00000005", expected: "@0+12=2{which@0+4=2 two@4+8=5}"},
		{description: "a union's default arm, void", typeName: "chosen", hex: "00000009", expected: "@0+4=9{which@0+4=9}"},
		{description: "a value with no arm and no default", typeName: "nodeless", hex: "00000005", wantErr: "byte 0: 5 selects no arm and there is no default"},
		{description: "a union on an enum", typeName: "bycolor", hex: "00000001 00000003", expected: "@0+8=1 RED{c@0+4=1 RED r@4+4=3}"},
		{description: "a linked list of three", typeName: "node", hex: "00000001 00000001 00000002 00000001 00000003 00000000", expected: "@0+24{v@0+4=1 next@4+20=1{@8+16{v@8+4=2 next@12+12=1{@16+8{v@16+4=3 next@20+4=0}}}}}"},
		{description: "a list nested past the limit", typeName: "chain", bytes: deep, wantErr: "byte 32768: nested more than 16384 deep"},
		{description: "void takes no bytes", typeName: "void", hex: "", expected: "@0+0"},
		{description: "a byte where void is", typeName: "void", hex: "ff", wantErr: "byte 0: 1 bytes follow the value"},
		{description: "a type that is not defined", typeName: "nosuch", hex: "00", wantErr: "no type nosuch in test", lookup: true},
		{description: "a walk from an offset", typeName: "int", hex: "00000001 00000002", off: 4, at: true, expected: "@4+4=2"},
		{description: "a walk from an offset past the bytes", typeName: "int", hex: "00000001 00000002", off: 12, at: true, wantErr: "byte 12: not within the bytes"},
		{description: "a walk from the byte after the last", typeName: "int", hex: "00000001 00000002", off: 8, at: true, wantErr: "byte 8: truncated: 4 bytes wanted, 0 left"},
		{description: "the parts walked before an error come back with it", typeName: "opts", hex: "00000001 00000005", wantErr: "p.b: byte 8: truncated: 4 bytes wanted, 0 left"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			b := tt.bytes
			if b == nil {
				b = fromHex(t, tt.hex)
			}
			var f *Field
			var err error
			if tt.at {
				f, err = schema.WalkAt(tt.typeName, b, tt.off)
			} else {
				f, err = schema.Walk(tt.typeName, b)
			}
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("walked as %s, expected an error holding %q", sketch(f), tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %q, expected it to hold %q", err, tt.wantErr)
				}
				if tt.lookup {
					return
				}
				var we *WalkError
				if !errors.As(err, &we) {
					t.Fatalf("error %T is not a WalkError: %v", err, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("walk: %v", err)
			}
			if got := sketch(f); got != tt.expected {
				t.Fatalf("walked %s, expected %s", got, tt.expected)
			}
		})
	}
}

// TestWalkPartial checks the tree returned with an error: the values
// whole before it, and the one that failed as far as it got.
func TestWalkPartial(t *testing.T) {
	schema := walkSchema(t)
	// opts.p is present, its pair has a but no b
	f, err := schema.Walk("opts", fromHex(t, "00000001 00000005"))
	if err == nil {
		t.Fatal("walked without error")
	}
	var we *WalkError
	if !errors.As(err, &we) {
		t.Fatalf("error %T is not a WalkError", err)
	}
	if we.Path != "p.b" || we.Off != 8 {
		t.Fatalf("error at %q byte %d, expected p.b byte 8", we.Path, we.Off)
	}
	got := sketch(f)
	// whole values up to the one that failed, which is there as far as it
	// got; the lengths of the values that hold it are not final
	expected := "@0+0{p@0+4=1{@4+0{a@4+4=5 b@8+0=0}}}"
	if got != expected {
		t.Fatalf("the tree so far is %s, expected %s", got, expected)
	}
}
