// Package cint holds the integer conversions the netlink code transcribes
// from C: a C int's bits as the u32 the wire carries and back, a long cast
// to an int, and the narrowings of a length or a parsed value into a header
// field.
//
// Each conversion either cannot overflow (a mask, or a guard on both
// bounds that gosec's G115 range check can see) or reports that it would,
// so callers never need to silence the linter.
package cint

import "math"

// Bits is (__u32)n: an int32's two's-complement bits, so -1 is 0xffffffff.
func Bits(n int32) uint32 {
	return uint32(int64(n) & math.MaxUint32)
}

// Int is (int)v: a u32's bits read as a C int, so 0xffffffff is -1. It is
// Bits' inverse.
func Int(v uint32) int32 {
	if v <= math.MaxInt32 {
		return int32(v)
	}
	return -int32(math.MaxUint32-v) - 1
}

// Short is (short)v: a u16's bits read as a C short, so 0xffff is -1.
func Short(v uint16) int16 {
	if v <= math.MaxInt16 {
		return int16(v)
	}
	return -int16(math.MaxUint16-v) - 1
}

// ShortBits is (__u16)n: a short's two's-complement bits, so -1 is 0xffff.
// It is Short's inverse.
func ShortBits(n int16) uint16 {
	return uint16(int32(n) & math.MaxUint16)
}

// SChar is (signed char)v: a byte read as a C signed char, so 0xff is -1.
func SChar(v uint8) int8 {
	if v <= math.MaxInt8 {
		return int8(v)
	}
	return -int8(math.MaxUint8-v) - 1
}

// SCharBits is (__u8)n: a signed char's bits, so -1 is 0xff. It is SChar's
// inverse.
func SCharBits(n int8) uint8 {
	return uint8(int16(n) & math.MaxUint8)
}

// Low32 is (__u32)v: the low 32 bits of a wider unsigned value.
func Low32(v uint64) uint32 {
	return uint32(v & math.MaxUint32)
}

// LongBits is (__u32)l: a long's low 32 bits.
func LongBits(l int64) uint32 {
	return uint32(l & math.MaxUint32)
}

// LongToInt is (int)l: a long's low 32 bits read as a C int, as gcc
// converts it.
func LongToInt(l int64) int32 {
	return Int(LongBits(l))
}

// Int64 is v as an int64; false past MaxInt64.
func Int64(v uint64) (int64, bool) {
	if v > math.MaxInt64 {
		return 0, false
	}
	return int64(v), true
}

// LongLong is (long long)v: a u64's bits read as a C long long, so
// MaxUint64 is -1, as printf's %lld prints a __u64 counter.
func LongLong(v uint64) int64 {
	if v <= math.MaxInt64 {
		return int64(v)
	}
	return -int64(math.MaxUint64-v) - 1
}

// U64Bits is (unsigned long long)l: a long's two's-complement bits, so -1
// is MaxUint64. It is LongLong's inverse.
func U64Bits(l int64) uint64 {
	if l >= 0 {
		return uint64(l)
	}
	return math.MaxUint64 - uint64(-(l + 1))
}

// NegInt64 is -mag as an int64; false past 1<<63, MinInt64's magnitude.
func NegInt64(mag uint64) (int64, bool) {
	if mag == 1<<63 {
		return math.MinInt64, true
	}
	n, ok := Int64(mag)
	return -n, ok
}

// U8 is n as a uint8; false outside [0, MaxUint8].
func U8(n int) (uint8, bool) {
	if n < 0 || n > math.MaxUint8 {
		return 0, false
	}
	return uint8(n), true
}

// U16 is n as a uint16; false outside [0, MaxUint16].
func U16(n int) (uint16, bool) {
	if n < 0 || n > math.MaxUint16 {
		return 0, false
	}
	return uint16(n), true
}

// U32 is n as a uint32; false outside [0, MaxUint32].
func U32(n int) (uint32, bool) {
	if n < 0 || n > math.MaxUint32 {
		return 0, false
	}
	return uint32(n), true
}

// U8From64 is v as a uint8; false past MaxUint8.
func U8From64(v uint64) (uint8, bool) {
	if v > math.MaxUint8 {
		return 0, false
	}
	return uint8(v), true
}

// U16From64 is v as a uint16; false past MaxUint16.
func U16From64(v uint64) (uint16, bool) {
	if v > math.MaxUint16 {
		return 0, false
	}
	return uint16(v), true
}

// U32From64 is v as a uint32; false past MaxUint32.
func U32From64(v uint64) (uint32, bool) {
	if v > math.MaxUint32 {
		return 0, false
	}
	return uint32(v), true
}

// IntToSChar is (signed char)n: an int's low 8 bits read as a signed char,
// as gcc narrows it, so 200 is -56 and 300 is 44.
func IntToSChar(n int32) int8 {
	return SChar(uint8(Bits(n) & math.MaxUint8))
}

// IntToShort is (short)n: an int's low 16 bits read as a short, so 70000 is
// 4464 and 40000 is -25536.
func IntToShort(n int32) int16 {
	return Short(uint16(Bits(n) & math.MaxUint16))
}

// LongToSChar is (signed char)l: a long's low 8 bits read as a signed char.
func LongToSChar(l int64) int8 {
	return SChar(uint8(LongBits(l) & math.MaxUint8))
}

// LongToU16 is (__u16)l: a long's low 16 bits, so -1 is 0xffff and 70000 is
// 4464.
func LongToU16(l int64) uint16 {
	return uint16(LongBits(l) & math.MaxUint16)
}
