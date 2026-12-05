package cint

import (
	"math"
	"testing"
)

// TestBitsInt is the C int and u32 round trip: Bits is (__u32)int and Int
// is (int)__u32.
//
// go test ./pkg/cint/ -run TestBitsInt
func TestBitsInt(t *testing.T) {
	tests := []struct {
		description string
		n           int32
		expected    uint32
	}{
		{"positive: a small int", 7, 7},
		{"positive: an ifindex", 4096, 4096},
		{"negative: -1 is all ones", -1, math.MaxUint32},
		{"negative: -2", -2, math.MaxUint32 - 1},
		{"boundary: zero", 0, 0},
		{"boundary: MaxInt32", math.MaxInt32, math.MaxInt32},
		{"boundary: MinInt32 is the sign bit", math.MinInt32, 1 << 31},
		{"corner: MinInt32+1", math.MinInt32 + 1, 1<<31 + 1},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := Bits(tt.n); got != tt.expected {
				t.Fatalf("Bits(%d) = %#x, expected %#x", tt.n, got, tt.expected)
			}
			if got := Int(tt.expected); got != tt.n {
				t.Fatalf("Int(%#x) = %d, expected %d", tt.expected, got, tt.n)
			}
		})
	}
}

// TestLow32 is (__u32) of a u64.
//
// go test ./pkg/cint/ -run TestLow32
func TestLow32(t *testing.T) {
	tests := []struct {
		description string
		v           uint64
		expected    uint32
	}{
		{"positive: fits", 1234, 1234},
		{"negative: high bits dropped", 1<<32 + 5, 5},
		{"boundary: MaxUint32", math.MaxUint32, math.MaxUint32},
		{"boundary: 1<<32 is zero", 1 << 32, 0},
		{"corner: MaxUint64", math.MaxUint64, math.MaxUint32},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := Low32(tt.v); got != tt.expected {
				t.Fatalf("Low32(%#x) = %#x, expected %#x", tt.v, got, tt.expected)
			}
		})
	}
}

// TestLongToInt is (int)long and (__u32)long: the low 32 bits, as a C int
// and as their bits.
//
// go test ./pkg/cint/ -run TestLongToInt
func TestLongToInt(t *testing.T) {
	tests := []struct {
		description string
		l           int64
		expected    int32
	}{
		{"positive: fits", 42, 42},
		{"negative: fits", -42, -42},
		{"boundary: MaxInt32", math.MaxInt32, math.MaxInt32},
		{"boundary: MaxInt32+1 wraps to MinInt32", math.MaxInt32 + 1, math.MinInt32},
		{"corner: MaxInt64 is -1", math.MaxInt64, -1},
		{"corner: MinInt64 is 0", math.MinInt64, 0},
		{"corner: 1<<32 is 0", 1 << 32, 0},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := LongToInt(tt.l); got != tt.expected {
				t.Fatalf("LongToInt(%d) = %d, expected %d", tt.l, got, tt.expected)
			}
			if got := LongBits(tt.l); got != Bits(tt.expected) {
				t.Fatalf("LongBits(%d) = %#x, expected %#x", tt.l, got, Bits(tt.expected))
			}
		})
	}
}

// TestInt64 is the checked u64-to-s64 conversions, positive and negated.
//
// go test ./pkg/cint/ -run TestInt64
func TestInt64(t *testing.T) {
	type result struct {
		n  int64
		ok bool
	}
	tests := []struct {
		description string
		neg         bool
		v           uint64
		expected    result
	}{
		{"positive: fits", false, 9, result{9, true}},
		{"positive: negated", true, 9, result{-9, true}},
		{"boundary: MaxInt64", false, math.MaxInt64, result{math.MaxInt64, true}},
		{"boundary: MaxInt64+1 refused", false, 1 << 63, result{0, false}},
		{"boundary: -(1<<63) is MinInt64", true, 1 << 63, result{math.MinInt64, true}},
		{"negative: -(1<<63 + 1) refused", true, 1<<63 + 1, result{0, false}},
		{"corner: -0", true, 0, result{0, true}},
		{"corner: MaxUint64 refused", false, math.MaxUint64, result{0, false}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			f := Int64
			if tt.neg {
				f = NegInt64
			}
			n, ok := f(tt.v)
			if got := (result{n, ok}); got != tt.expected {
				t.Fatalf("got %+v, expected %+v", got, tt.expected)
			}
		})
	}
}

// TestLongLong is LongLong, a u64's two's-complement bits as an int64,
// and U64Bits, its inverse.
//
// go test ./pkg/cint/ -run TestLongLong
func TestLongLong(t *testing.T) {
	tests := []struct {
		description string
		v           uint64
		expected    int64
	}{
		{"positive: a small counter", 42, 42},
		{"negative: MaxUint64 is -1", math.MaxUint64, -1},
		{"boundary: MaxInt64 stays", math.MaxInt64, math.MaxInt64},
		{"boundary: 1<<63 is MinInt64", 1 << 63, math.MinInt64},
		{"corner: zero", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := LongLong(tt.v); got != tt.expected {
				t.Fatalf("LongLong(%d) = %d, expected %d", tt.v, got, tt.expected)
			}
			if back := U64Bits(tt.expected); back != tt.v {
				t.Fatalf("U64Bits(%d) = %d, expected %d", tt.expected, back, tt.v)
			}
		})
	}
}

// TestShort is (short)v: tc_ratespec's cell_align and tc_sizespec's
// cell_align read off the wire.
//
// go test ./pkg/cint/ -run TestShort
func TestShort(t *testing.T) {
	tests := []struct {
		description string
		v           uint16
		expected    int16
	}{
		{"positive: a small value", 42, 42},
		{"negative: 0xffff is -1", math.MaxUint16, -1},
		{"boundary: MaxInt16 stays", math.MaxInt16, math.MaxInt16},
		{"boundary: 0x8000 is MinInt16", 1 << 15, math.MinInt16},
		{"corner: zero", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := Short(tt.v); got != tt.expected {
				t.Fatalf("Short(%#x) = %d, expected %d", tt.v, got, tt.expected)
			}
		})
	}
}

// TestNarrowInt is U8, U16 and U32 of an int: in range, or false.
//
// go test ./pkg/cint/ -run TestNarrowInt
func TestNarrowInt(t *testing.T) {
	type result struct {
		v  uint64
		ok bool
	}
	narrow := map[string]func(int) result{
		"U8":  func(n int) result { v, ok := U8(n); return result{uint64(v), ok} },
		"U16": func(n int) result { v, ok := U16(n); return result{uint64(v), ok} },
		"U32": func(n int) result { v, ok := U32(n); return result{uint64(v), ok} },
	}
	tests := []struct {
		description string
		fn          string
		n           int
		expected    result
	}{
		{"positive: U8 fits", "U8", 128, result{128, true}},
		{"positive: U16 fits", "U16", 1500, result{1500, true}},
		{"positive: U32 fits", "U32", 70000, result{70000, true}},
		{"negative: U8 of -1", "U8", -1, result{0, false}},
		{"negative: U16 of -1", "U16", -1, result{0, false}},
		{"negative: U32 of -1", "U32", -1, result{0, false}},
		{"boundary: U8 max", "U8", math.MaxUint8, result{math.MaxUint8, true}},
		{"boundary: U8 max+1", "U8", math.MaxUint8 + 1, result{0, false}},
		{"boundary: U16 max", "U16", math.MaxUint16, result{math.MaxUint16, true}},
		{"boundary: U16 max+1", "U16", math.MaxUint16 + 1, result{0, false}},
		{"boundary: U32 max", "U32", math.MaxUint32, result{math.MaxUint32, true}},
		{"boundary: U32 max+1", "U32", math.MaxUint32 + 1, result{0, false}},
		{"corner: zero", "U8", 0, result{0, true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := narrow[tt.fn](tt.n); got != tt.expected {
				t.Fatalf("%s(%d) = %+v, expected %+v", tt.fn, tt.n, got, tt.expected)
			}
		})
	}
}

// TestNarrowU64 is U8From64, U16From64 and U32From64: in range, or false.
//
// go test ./pkg/cint/ -run TestNarrowU64
func TestNarrowU64(t *testing.T) {
	type result struct {
		v  uint64
		ok bool
	}
	narrow := map[string]func(uint64) result{
		"U8":  func(n uint64) result { v, ok := U8From64(n); return result{uint64(v), ok} },
		"U16": func(n uint64) result { v, ok := U16From64(n); return result{uint64(v), ok} },
		"U32": func(n uint64) result { v, ok := U32From64(n); return result{uint64(v), ok} },
	}
	tests := []struct {
		description string
		fn          string
		v           uint64
		expected    result
	}{
		{"positive: U8 fits", "U8", 3, result{3, true}},
		{"positive: U16 fits", "U16", 300, result{300, true}},
		{"positive: U32 fits", "U32", 1 << 20, result{1 << 20, true}},
		{"negative: U8 of MaxUint64", "U8", math.MaxUint64, result{0, false}},
		{"negative: U32 of MaxUint64", "U32", math.MaxUint64, result{0, false}},
		{"boundary: U8 max+1", "U8", math.MaxUint8 + 1, result{0, false}},
		{"boundary: U16 max", "U16", math.MaxUint16, result{math.MaxUint16, true}},
		{"boundary: U16 max+1", "U16", math.MaxUint16 + 1, result{0, false}},
		{"boundary: U32 max", "U32", math.MaxUint32, result{math.MaxUint32, true}},
		{"boundary: U32 max+1", "U32", math.MaxUint32 + 1, result{0, false}},
		{"corner: zero", "U16", 0, result{0, true}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := narrow[tt.fn](tt.v); got != tt.expected {
				t.Fatalf("%sFrom64(%d) = %+v, expected %+v", tt.fn, tt.v, got, tt.expected)
			}
		})
	}
}

// TestShortSChar is the short and signed char round trips: ShortBits and
// Short, SCharBits and SChar.
//
// go test ./pkg/cint/ -run TestShortSChar
func TestShortSChar(t *testing.T) {
	shorts := []struct {
		description string
		n           int16
		expected    uint16
	}{
		{"positive: a cell_align of 7", 7, 7},
		{"negative: -1 is all ones", -1, math.MaxUint16},
		{"boundary: zero", 0, 0},
		{"boundary: MaxInt16", math.MaxInt16, math.MaxInt16},
		{"boundary: MinInt16 is the sign bit", math.MinInt16, 1 << 15},
		{"corner: -2", -2, math.MaxUint16 - 1},
	}
	for _, tt := range shorts {
		t.Run(tt.description, func(t *testing.T) {
			if got := ShortBits(tt.n); got != tt.expected {
				t.Fatalf("ShortBits(%d) = %#x, expected %#x", tt.n, got, tt.expected)
			}
			if got := Short(tt.expected); got != tt.n {
				t.Fatalf("Short(%#x) = %d, expected %d", tt.expected, got, tt.n)
			}
		})
	}
	chars := []struct {
		description string
		n           int8
		expected    uint8
	}{
		{"positive: an interval of 3", 3, 3},
		{"negative: an interval of -2", -2, 0xfe},
		{"boundary: zero", 0, 0},
		{"boundary: MaxInt8", math.MaxInt8, math.MaxInt8},
		{"boundary: MinInt8 is the sign bit", math.MinInt8, 0x80},
		{"corner: -1 is all ones", -1, math.MaxUint8},
	}
	for _, tt := range chars {
		t.Run(tt.description, func(t *testing.T) {
			if got := SCharBits(tt.n); got != tt.expected {
				t.Fatalf("SCharBits(%d) = %#x, expected %#x", tt.n, got, tt.expected)
			}
			if got := SChar(tt.expected); got != tt.n {
				t.Fatalf("SChar(%#x) = %d, expected %d", tt.expected, got, tt.n)
			}
		})
	}
}

// TestCNarrowings is the C narrowings bridge's argument parsers make:
// (signed char) and (short) of an int, (signed char) and (__u16) of a long.
//
// go test ./pkg/cint/ -run TestCNarrowings
func TestCNarrowings(t *testing.T) {
	type want struct {
		schar int8   // IntToSChar(int32(n)) and LongToSChar(n)
		short int16  // IntToShort(int32(n))
		u16   uint16 // LongToU16(n)
	}
	tests := []struct {
		description string
		n           int64
		expected    want
	}{
		{"positive: small values fit", 3, want{3, 3, 3}},
		{"negative: -1 stays -1 signed, 0xffff unsigned", -1, want{-1, -1, 0xffff}},
		{"boundary: 127, 128 and 255 around the char", 128, want{-128, 128, 128}},
		{"boundary: 200 is -56 as a char (B77, B80)", 200, want{-56, 200, 200}},
		{"boundary: 300 is 44 as a char", 300, want{44, 300, 300}},
		{"corner: 40000 is -25536 as a short (B79)", 40000, want{64, -25536, 40000}},
		{"corner: 70000 is 4464 as a short and a u16 (B79, B87)", 70000, want{112, 4464, 4464}},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			n32 := LongToInt(tt.n)
			if got := IntToSChar(n32); got != tt.expected.schar {
				t.Errorf("IntToSChar(%d) = %d, expected %d", n32, got, tt.expected.schar)
			}
			if got := LongToSChar(tt.n); got != tt.expected.schar {
				t.Errorf("LongToSChar(%d) = %d, expected %d", tt.n, got, tt.expected.schar)
			}
			if got := IntToShort(n32); got != tt.expected.short {
				t.Errorf("IntToShort(%d) = %d, expected %d", n32, got, tt.expected.short)
			}
			if got := LongToU16(tt.n); got != tt.expected.u16 {
				t.Errorf("LongToU16(%d) = %d, expected %d", tt.n, got, tt.expected.u16)
			}
		})
	}
}
