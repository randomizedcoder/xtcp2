package goip

import (
	"encoding/binary"
	"errors"
	"math"
	"net/netip"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// This file transcribes the libc and lib/utils.c number and address readers
// the write path's argv parsing goes through: strtoul/strtol, get_u8/u16/u32,
// get_s32, get_integer, atoi, get_index (ip/iplink_bond.c), get_addr_1 for AF_INET
// and AF_INET6, and ll_addr_a2n (lib/ll_addr.c).
//
// strconv is not a substitute, and the differences are all inputs a user can
// type. strtoul skips leading whitespace, takes a sign, and negates an
// unsigned result instead of refusing it: `get_u32("-0")` is 0 and
// `get_u8(" 7")` is 7, where strconv.ParseUint rejects both. Base 0 reads
// "010" as octal 8. get_addr_ipv4 reads each part with strtoul base 0 too,
// so `10.010.0.1` is 10.8.0.1 and `10.1` is 10.1.0.0. A write request built
// from a different reading of the same argv is a different request, and the
// byte comparison would show it.

// cIsSpace is isspace(3) in the C locale.
func cIsSpace(c byte) bool {
	return c == ' ' || (c >= '\t' && c <= '\r')
}

func cDigitVal(c byte) uint64 {
	switch {
	case c >= '0' && c <= '9':
		return uint64(c - '0')
	case c >= 'a' && c <= 'z':
		return uint64(c-'a') + 10
	case c >= 'A' && c <= 'Z':
		return uint64(c-'A') + 10
	}
	return math.MaxUint64
}

// cStrtoulResult is what strtoul hands back: the value, how much of the input
// it consumed (end, the endptr offset; 0 when no digits were read, as strtoul
// sets endptr to nptr), and whether it overflowed (ERANGE, value ULONG_MAX).
type cStrtoulResult struct {
	val      uint64
	end      int
	overflow bool
	neg      bool
}

// cNumberBase returns the radix and prefix length after whitespace and sign.
// iproute2's _GNU_SOURCE selects glibc's C23 parser, which accepts 0b and
// 0B in base 0. Both binary and hex prefixes require a digit after them.
func cNumberBase(s string, base int) (uint64, int) {
	if len(s) >= 3 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			if (base == 0 || base == 16) && cDigitVal(s[2]) < 16 {
				return 16, 2
			}
		case 'b', 'B':
			if base == 0 && cDigitVal(s[2]) < 2 {
				return 2, 2
			}
		}
	}
	switch {
	case base == 16:
		return 16, 0
	case base == 8 || (base == 0 && strings.HasPrefix(s, "0")):
		return 8, 0
	default:
		return 10, 0
	}
}

// cStrtoul is glibc's strtoul on a 64-bit long. base is 0, 8, 10 or 16;
// any other base converts nothing (end 0), as strtoul does for a base it
// refuses with EINVAL, so a caller's bad base fails rather than reads
// decimal.
func cStrtoul(s string, base int) cStrtoulResult {
	switch base {
	case 0, 8, 10, 16:
	default:
		return cStrtoulResult{}
	}
	i := 0
	for i < len(s) && cIsSpace(s[i]) {
		i++
	}
	neg := false
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		neg = s[i] == '-'
		i++
	}
	ubase, prefix := cNumberBase(s[i:], base)
	i += prefix

	start := i
	var r cStrtoulResult
	for i < len(s) {
		d := cDigitVal(s[i])
		if d >= ubase {
			break
		}
		if !r.overflow {
			if r.val > (math.MaxUint64-d)/ubase {
				r.overflow = true
			} else {
				r.val = r.val*ubase + d
			}
		}
		i++
	}
	if i == start {
		return cStrtoulResult{}
	}
	r.end = i
	r.neg = neg
	if r.overflow {
		r.val = math.MaxUint64
	} else if neg {
		r.val = -r.val
	}
	return r
}

// cGetUnsigned is the shared body of get_u8, get_u16 and get_u32: the whole
// argument must be consumed, ULONG_MAX with ERANGE is refused, and so is a
// value above max. A negative argument is strtoul's wrapped value, so "-1"
// fails the max test and "-0" is 0.
func cGetUnsigned(arg string, base int, maxVal uint64) (uint64, bool) {
	if arg == "" {
		return 0, false
	}
	r := cStrtoul(arg, base)
	if r.end == 0 || r.end != len(arg) || r.overflow || r.val > maxVal {
		return 0, false
	}
	return r.val, true
}

func getU8(arg string, base int) (uint8, bool) {
	v, ok := cGetUnsigned(arg, base, math.MaxUint8)
	if !ok {
		return 0, false
	}
	return cint.U8From64(v)
}

func getU16(arg string, base int) (uint16, bool) {
	v, ok := cGetUnsigned(arg, base, math.MaxUint16)
	if !ok {
		return 0, false
	}
	return cint.U16From64(v)
}

func getU32(arg string, base int) (uint32, bool) {
	v, ok := cGetUnsigned(arg, base, math.MaxUint32)
	if !ok {
		return 0, false
	}
	return cint.U32From64(v)
}

// getU64 is get_u64: strtoull, the whole argument, ULLONG_MAX with ERANGE
// refused. With no maximum below it, "-1" is all ones, as strtoull wraps it.
func getU64(arg string, base int) (uint64, bool) {
	return cGetUnsigned(arg, base, math.MaxUint64)
}

// getLong is get_long: strtol, the whole argument, no ERANGE.
func getLong(arg string, base int) (int64, bool) {
	if arg == "" {
		return 0, false
	}
	r := cStrtoul(arg, base)
	if r.end == 0 || r.end != len(arg) {
		return 0, false
	}
	// strtol's range: the magnitude before the sign is applied.
	mag := r.val
	if r.neg && !r.overflow {
		mag = -r.val
	}
	switch {
	case r.overflow:
		return 0, false
	case r.neg:
		return cint.NegInt64(mag)
	}
	return cint.Int64(mag)
}

// cAtoi is glibc's atoi: (int)strtol(s, NULL, 10). It reads the longest
// prefix of space, a sign and decimal digits, so "3x" is 3 and "abc" is 0.
// strtol clamps to the long range, and the cast to int keeps the low 32 bits,
// so LONG_MAX reads as -1 and LONG_MIN as 0. The result is int64 so that the
// wrap is arithmetic rather than a narrowing conversion.
func cAtoi(s string) int64 {
	i := 0
	for i < len(s) && cIsSpace(s[i]) {
		i++
	}
	start := i
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	digits := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == digits {
		return 0
	}
	// ParseInt clamps an out-of-range value to the int64 bounds, as strtol
	// clamps to LONG_MIN and LONG_MAX, and reports ErrRange, which atoi
	// ignores.
	v, err := strconv.ParseInt(s[start:i], 10, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0
	}
	v &= math.MaxUint32
	if v > math.MaxInt32 {
		v -= 1 << 32
	}
	return v
}

// getInteger is get_integer: get_long, then the int range.
func getInteger(arg string, base int) (int, bool) {
	v, ok := getLong(arg, base)
	if !ok || v < math.MinInt32 || v > math.MaxInt32 {
		return 0, false
	}
	return int(v), true
}

// The names get_addr_1 reads as the unspecified address.
const (
	addrNameDefaultCst = "default"
	addrNameAllCst     = "all"
	addrNameAnyCst     = "any"
)

// getAddrIPv4Parts is get_addr_ipv4 (lib/utils.c): up to four parts split on
// '.', each read by strtoul base 0 and at most 255. Missing trailing parts
// are zero, so "10" is 10.0.0.0.
func getAddrIPv4Parts(cp string) (netip.Addr, bool) {
	var b [4]byte
	for i := 0; i < 4; i++ {
		r := cStrtoul(cp, 0)
		if r.end == 0 || r.val > 255 {
			return netip.Addr{}, false
		}
		b[i] = byte(r.val)
		rest := cp[r.end:]
		if rest == "" {
			return netip.AddrFrom4(b), true
		}
		if i == 3 || rest[0] != '.' {
			return netip.Addr{}, false
		}
		cp = rest[1:]
	}
	return netip.Addr{}, false
}

// getAddrIPv6 is get_addr_1(…, AF_INET6): "default", "all" and "any" are ::;
// an argument with a ':' is inet_pton(AF_INET6), which takes no zone; one
// without is an IPv4 address and refused for AF_INET6.
func getAddrIPv6(name string) (netip.Addr, bool) {
	switch name {
	case addrNameDefaultCst, addrNameAllCst, addrNameAnyCst:
		return netip.IPv6Unspecified(), true
	}
	if strings.IndexByte(name, ':') < 0 {
		return netip.Addr{}, false
	}
	a, err := netip.ParseAddr(name)
	if err != nil || a.Zone() != "" || !a.Is6() {
		return netip.Addr{}, false
	}
	return a, true
}

// Keywords730 is whether the write parsers take the keywords iproute2 7.3.0
// added: nexthop `dst_port` (ad2b2d95), bond `lacp_strict` (30365d09), the
// seg6 encap's `lookup` (144c45b6) and ovpn's `mode` (92f89d0e). Before 7.3.0
// each is refused where the parser's chain ends, as an unknown word.
//
// true, the default and the parity target, takes them; false reproduces
// 7.2.0 and earlier, for the corpora captured with them.
var Keywords730 = true

// LLAddrStrict is whether ll_addr_a2n is iproute2 7.3.0's.
//
// 5faf18f6 "lib: fix warning from ll_addr_a2n", first released in 7.3.0,
// rewrote the hex loop (lib/ll_addr.c:64-85 in 7.3.0). Each part must start
// with a hex digit and end at a ':' or the end of the argument, so the
// trailing garbage sscanf skipped ("0aq", "00:11:") is refused; more parts
// than the buffer holds are refused instead of overrunning it; argv is no
// longer cut at the first ':'; and the refusal names the whole argument
// rather than the failing part.
//
// true, the default and the parity target, is 7.3.0's; false reproduces
// 7.2.0 and earlier, for the corpora captured with them.
var LLAddrStrict = true

// mplsLabelMaxCst is 1 << 20: an MPLS label is 20 bits.
const mplsLabelMaxCst = 1 << 20

// mplsPton is mpls_pton1 (lib/mpls_pton.c): up to xtcpnl.MplsLabelStackMax
// labels split on '/', each strtoul in base 0 below 2^20, stored big-endian
// as label << 12 with the bottom-of-stack bit (0x100) on the last. tooMany
// is the stack running past the limit, where mpls_pton1 prints "too many
// labels" before failing.
func mplsPton(s string) (data []byte, tooMany, ok bool) {
	for range xtcpnl.MplsLabelStackMax {
		r := cStrtoul(s, 0)
		label, fits := cint.U32From64(r.val)
		if r.overflow || !fits || label >= mplsLabelMaxCst || r.end == 0 {
			return nil, false, false
		}
		entry := label << 12
		rest := s[r.end:]
		if rest == "" {
			return binary.BigEndian.AppendUint32(data, entry|1<<8), false, true
		}
		if rest[0] != '/' {
			return nil, false, false
		}
		data = binary.BigEndian.AppendUint32(data, entry)
		s = rest[1:]
	}
	return nil, true, false
}

// rtnlDsfieldA2N is rtnl_dsfield_a2n: a name from the rt_dsfield file
// iproute2 ships, then strtoul base 16 over the whole argument, at most 255.
func rtnlDsfieldA2N(arg string) (uint8, bool) {
	if v, ok := render.DsfieldByName(arg); ok {
		return v, true
	}
	r := cStrtoul(arg, 16)
	if r.end == 0 || r.end != len(arg) || r.val > math.MaxUint8 {
		return 0, false
	}
	return uint8(r.val), true
}

// cStrerror is glibc's strerror for the errnos the loader reports: Go's
// texts are glibc's with the first letter lowered.
func cStrerror(e unix.Errno) string {
	s := e.Error()
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
