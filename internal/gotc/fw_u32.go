//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math/bits"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/f_u32.c u32_parse_opt at iproute2 v7.2.0, with its selectors
// (parse_selector and the per-protocol parsers), pack_key, parse_offset,
// parse_hashkey and the sample hash. Keys are held host-order, as
// xtcpnl.TcU32Key keeps them; pack_key's tests on network-order words
// give the same answers bit for bit.

// u32MaxKeys is u32_parse_opt's keys[128].
const u32MaxKeys = 128

// u32SampleKeys is the sample's sel2 keys[4]: one selector packs at most
// four keys (an ip6 address /128), so it never overruns.
const u32SampleKeys = 4

// u32Explain is f_u32.c explain (W94).
func (r *runner) u32Explain() {
	r.errf("%s", "Usage: ... u32 [ match SELECTOR ... ] [ link HTID ] [ classid CLASSID ]\n"+
		"               [ action ACTION_SPEC ] [ offset OFFSET_SPEC ]\n"+
		"               [ ht HTID ] [ hashkey HASHKEY_SPEC ]\n"+
		"               [ sample SAMPLE ] [skip_hw | skip_sw]\n"+
		"or         u32 divisor DIVISOR\n"+
		"\n"+
		"Where: SELECTOR := SAMPLE SAMPLE ...\n"+
		"       SAMPLE := { ip | ip6 | udp | tcp | icmp | u{32|16|8} | mark }\n"+
		"                 SAMPLE_ARGS [ divisor DIVISOR ]\n"+
		"       FILTERID := X:Y:Z\n"+
		"\nNOTE: CLASSID is parsed at hexadecimal input.\n")
}

// u32Sel is a tc_u32_sel being filled, with its key array's size.
type u32Sel struct {
	xtcpnl.TcU32Sel
	max int
}

// packKey is pack_key: a key at the same off and offmask merges with the
// one there (refused when they disagree under both masks); a new key needs
// room and a four-byte-aligned off.
func (s *u32Sel) packKey(key, mask uint32, off, offmask int32) bool {
	key &= mask
	for i := range s.Keys {
		k := &s.Keys[i]
		if k.Off == off && k.Offmask == offmask {
			if (key^k.Val)&(mask&k.Mask) != 0 {
				return false
			}
			k.Val |= key
			k.Mask |= mask
			return true
		}
	}
	if len(s.Keys) >= s.max || off%4 != 0 {
		return false
	}
	s.Keys = append(s.Keys, xtcpnl.TcU32Key{Val: key, Mask: mask, Off: off, Offmask: offmask})
	s.NKeys++
	return true
}

// packKey16 is pack_key16: shifted up only at an aligned off, so at off 1
// or 3 the low half is matched (W78).
func (s *u32Sel) packKey16(key, mask uint32, off, offmask int32) bool {
	if key > 0xFFFF || mask > 0xFFFF {
		return false
	}
	if off&3 == 0 {
		key <<= 16
		mask <<= 16
	}
	return s.packKey(key, mask, off&^3, offmask)
}

// packKey8 is pack_key8.
func (s *u32Sel) packKey8(key, mask uint32, off, offmask int32) bool {
	if key > 0xFF || mask > 0xFF {
		return false
	}
	sh := uint(24 - 8*(off&3))
	key <<= sh
	mask <<= sh
	return s.packKey(key, mask, off&^3, offmask)
}

// parseAt is parse_at: "nexthdr+N" in one word, or a prefix of "nexthdr+"
// and then N, sets offmask -1; N is get_integer base 0.
func (r *runner) parseAt(args []string, off, offmask *int32) ([]string, bool, error) {
	if len(args) == 0 {
		return nil, false, nil
	}
	p := args[0]
	const nh = "nexthdr+"
	switch {
	case len(p) > len(nh) && p[:len(nh)] == nh:
		*offmask = -1
		p = p[len(nh):]
	case matches(p, nh):
		var err error
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		*offmask = -1
		p = args[0]
	}
	v, ok := getInteger(p, 0)
	if !ok {
		return nil, false, nil
	}
	*off = v
	return args[1:], true, nil
}

// u32KeyMask is parse_u32/u16/u8's KEY MASK [at OFF]: key get_u32 base
// 0, mask base 16 (W84).
func (r *runner) u32KeyMask(args []string, off, offmask int32, narrow bool) (rest []string, key, mask uint32, o, om int32, ok bool, err error) {
	if len(args) < 2 {
		return nil, 0, 0, 0, 0, false, nil
	}
	if key, ok = getU32(args[0], 0); !ok {
		return nil, 0, 0, 0, 0, false, nil
	}
	if mask, ok = getU32(args[1], 16); !ok {
		return nil, 0, 0, 0, 0, false, nil
	}
	args = args[2:]
	if narrow && (key > 0xFF || mask > 0xFF) {
		return nil, 0, 0, 0, 0, false, nil
	}
	if len(args) > 0 && args[0] == "at" {
		if args, err = r.nextArg(args); err != nil {
			return nil, 0, 0, 0, 0, false, err
		}
		if args, ok, err = r.parseAt(args, &off, &offmask); err != nil || !ok {
			return nil, 0, 0, 0, 0, false, err
		}
	}
	return args, key, mask, off, offmask, true, nil
}

// parseU32Key is parse_u32, parse_u16 or parse_u8 (width 32, 16, 8).
func (r *runner) parseU32Key(s *u32Sel, args []string, width int, off, offmask int32) ([]string, bool, error) {
	rest, key, mask, o, om, ok, err := r.u32KeyMask(args, off, offmask, width == 8)
	if err != nil || !ok {
		return nil, false, err
	}
	switch width {
	case 32:
		ok = s.packKey(key, mask, o, om)
	case 16:
		ok = s.packKey16(key, mask, o, om)
	default:
		ok = s.packKey8(key, mask, o, om)
	}
	return rest, ok, nil
}

// parseIPAddr is parse_ip_addr and parse_ip6_addr: a prefix, at OFF, and
// its words packed with the prefix's mask (an IPv4 /0 packs a zero-mask
// key; an IPv6 /0 packs none).
func (r *runner) parseIPAddr(s *u32Sel, args []string, off int32, family uint8) ([]string, bool, error) {
	if len(args) < 1 {
		return nil, false, nil
	}
	p, ok := getPrefix1(args[0], family)
	if !ok {
		return nil, false, nil
	}
	args = args[1:]
	var offmask int32
	if len(args) > 0 && args[0] == "at" {
		var err error
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		if args, ok, err = r.parseAt(args, &off, &offmask); err != nil || !ok {
			return nil, false, err
		}
	}
	word := func(i int) uint32 { return binary.BigEndian.Uint32(p.data[4*i:]) }
	if family == unix.AF_INET {
		var mask uint32
		if p.bitlen != 0 {
			mask = ^uint32(0) << (32 - p.bitlen)
		}
		return args, s.packKey(word(0), mask, off, offmask), nil
	}
	for i := 0; i < p.bitlen; i += 32 {
		mask := ^uint32(0)
		if i+31 >= p.bitlen {
			mask <<= 32 - (p.bitlen - i)
		}
		if !s.packKey(word(i/32), mask, off+int32(4*(i/32)), offmask) {
			return nil, false, nil
		}
	}
	return args, true, nil
}

// parseIP6Class is parse_ip6_class: the traffic class, shifted to bit 20
// of the first word.
func (s *u32Sel) parseIP6Class(args []string) ([]string, bool) {
	if len(args) < 2 {
		return nil, false
	}
	key, ok := getU32(args[0], 0)
	if !ok {
		return nil, false
	}
	mask, ok := getU32(args[1], 16)
	if !ok || key > 0xFF || mask > 0xFF {
		return nil, false
	}
	return args[2:], s.packKey(key<<20, mask<<20, 0, 0)
}

// scanHhx is one sscanf %hhx conversion: leading space, a sign, an
// optional 0x, hex digits read as strtoul would, the value cut to a byte
// (so "1ff" is ff and "-1" is ff, W85). ok false is no digit.
func scanHhx(s string) (byte, string, bool) {
	v, rest, ok := strtoul(s, 16)
	if !ok {
		return 0, s, false
	}
	return byte(v), rest, true
}

// parseEtherAddr is parse_ether_addr: sscanf's six %hhx and the colons
// between them, anything after the sixth ignored (W85), then at OFF and
// six pack_key8s.
func (r *runner) parseEtherAddr(s *u32Sel, args []string, off int32) ([]string, bool, error) {
	if len(args) < 1 {
		return nil, false, nil
	}
	var addr [6]byte
	in := args[0]
	for i := range addr {
		if i > 0 {
			if in == "" || in[0] != ':' {
				r.errf("parse_ether_addr: improperly formed address '%s'\n", args[0])
				return nil, false, nil
			}
			in = in[1:]
		}
		b, rest, ok := scanHhx(in)
		if !ok {
			r.errf("parse_ether_addr: improperly formed address '%s'\n", args[0])
			return nil, false, nil
		}
		addr[i], in = b, rest
	}
	args = args[1:]
	var offmask int32
	if len(args) > 0 && args[0] == "at" {
		var err error
		var ok bool
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		if args, ok, err = r.parseAt(args, &off, &offmask); err != nil || !ok {
			return nil, false, err
		}
	}
	for i, b := range addr {
		if !s.packKey8(uint32(b), 0xFF, off+int32(i), offmask) {
			return nil, false, nil
		}
	}
	return args, true, nil
}

// u32Field is one word of a protocol's selector table: the parser and its
// fixed off and offmask.
type u32Field struct {
	name    string
	prefix  bool // matches() rather than strcmp
	width   int  // 32, 16 or 8 for parse_u32/u16/u8; 0 for the others
	off     int32
	offmask int32
	flag    [2]uint32 // a no-value ip flag's key and mask (pack_key16 at off 6)
	addr    uint8     // parse_ip_addr (AF_INET) or parse_ip6_addr (AF_INET6)
	class   bool      // parse_ip6_class
}

// The selector tables, in each parser's test order.
var (
	u32IPFields = []u32Field{
		{name: wordSrc, addr: unix.AF_INET, off: 12}, {name: wordDst, addr: unix.AF_INET, off: 16},
		{name: wordTos, width: 8, off: 1}, {name: "dsfield", prefix: true, width: 8, off: 1},
		{name: wordPrecedence, prefix: true, width: 8, off: 1},
		{name: "ihl", width: 8}, {name: wordProtocol, width: 8, off: 9},
		{name: wordNofrag, flag: [2]uint32{0, 0x3FFF}}, {name: wordFirstfrag, flag: [2]uint32{0x2000, 0x3FFF}},
		{name: "df", flag: [2]uint32{0x4000, 0x4000}}, {name: "mf", flag: [2]uint32{0x2000, 0x2000}},
		{name: wordDport, width: 16, off: 22}, {name: wordSport, width: 16, off: 20},
		{name: wordIcmpType, width: 8, off: 20}, {name: wordIcmpCode, width: 8, off: 21},
	}
	u32IP6Fields = []u32Field{
		{name: wordSrc, addr: unix.AF_INET6, off: 8}, {name: wordDst, addr: unix.AF_INET6, off: 24},
		{name: "priority", class: true}, {name: wordProtocol, width: 8, off: 6},
		{name: "flowlabel", width: 32}, {name: wordDport, width: 16, off: 42}, {name: wordSport, width: 16, off: 40},
		{name: wordIcmpType, width: 8, off: 40},
		{name: wordIcmpCode, width: 8, off: 41, offmask: 1}, // offmask 1, every other field 0 (W80)
	}
	u32UDPFields = []u32Field{
		{name: wordSrc, width: 16, offmask: -1}, {name: wordDst, width: 16, off: 2, offmask: -1},
	}
	u32ICMPFields = []u32Field{
		{name: wordType, width: 8, offmask: -1}, {name: "code", width: 8, off: 1, offmask: -1},
	}
)

// parseFields is parse_ip, parse_ip6, parse_udp (and tcp) and parse_icmp:
// at least two words, then the field's parser. A flag word with no value
// still needs two words left, so "match ip nofrag" as the last words
// fails (W79).
func (r *runner) parseFields(s *u32Sel, args []string, fields []u32Field) ([]string, bool, error) {
	if len(args) < 2 {
		return nil, false, nil
	}
	w := args[0]
	for _, f := range fields {
		if (f.prefix && !matches(w, f.name)) || (!f.prefix && w != f.name) {
			continue
		}
		if f.flag != [2]uint32{} {
			return args[1:], s.packKey16(f.flag[0], f.flag[1], 6, 0), nil
		}
		args = args[1:] // NEXT_ARG, with argc already at least 2
		switch {
		case f.addr != 0:
			return r.parseIPAddr(s, args, f.off, f.addr)
		case f.class:
			rest, ok := s.parseIP6Class(args)
			return rest, ok, nil
		}
		return r.parseU32Key(s, args, f.width, f.off, f.offmask)
	}
	return nil, false, nil
}

// parseMark is parse_mark: a missing mask is missarg's exit (W83), and
// NEXT_ARG after the mask exits when it is the last word (W82). tc never
// sets success and sends its stack's bytes there (W81); gotc sends zero.
func (r *runner) parseMark(m *fmod, args []string) ([]string, bool, error) {
	if len(args) <= 1 {
		r.errf("Error: argument \"mark\" is required\n")
		return nil, false, exitCode(-1)
	}
	var mk xtcpnl.TcU32Mark
	var ok bool
	if mk.Val, ok = getU32(args[0], 0); !ok {
		r.errf("Illegal \"mark\" value\n")
		return nil, false, nil
	}
	args = args[1:]
	if mk.Mask, ok = getU32(args[0], 0); !ok {
		r.errf("Illegal \"mark\" mask\n")
		return nil, false, nil
	}
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	if mk.Val&mk.Mask != mk.Val {
		r.errf("Illegal \"mark\" (impossible combination)\n")
		return nil, false, nil
	}
	m.ops.put(maxMsg, xtcpnl.TcaU32Mark, mk.Append(nil))
	return args, true, nil
}

// parseSelector is parse_selector: the selector word by prefix, in tc's
// order (so "i" is ip).
func (r *runner) parseSelector(m *fmod, s *u32Sel, args []string) ([]string, bool, error) {
	if len(args) == 0 {
		return nil, false, nil
	}
	w := args[0]
	sels := []struct {
		name string
		run  func(a []string) ([]string, bool, error)
	}{
		{wordU32, func(a []string) ([]string, bool, error) { return r.parseU32Key(s, a, 32, 0, 0) }},
		{"u16", func(a []string) ([]string, bool, error) { return r.parseU32Key(s, a, 16, 0, 0) }},
		{"u8", func(a []string) ([]string, bool, error) { return r.parseU32Key(s, a, 8, 0, 0) }},
		{"ip", func(a []string) ([]string, bool, error) { return r.parseFields(s, a, u32IPFields) }},
		{"ip6", func(a []string) ([]string, bool, error) { return r.parseFields(s, a, u32IP6Fields) }},
		{"udp", func(a []string) ([]string, bool, error) { return r.parseFields(s, a, u32UDPFields) }},
		{"tcp", func(a []string) ([]string, bool, error) { return r.parseFields(s, a, u32UDPFields) }},
		{wordICMP, func(a []string) ([]string, bool, error) { return r.parseFields(s, a, u32ICMPFields) }},
		{wordMark, func(a []string) ([]string, bool, error) { return r.parseMark(m, a) }},
		{"ether", func(a []string) ([]string, bool, error) { return r.parseEther(s, a) }},
	}
	for _, sel := range sels {
		if matches(w, sel.name) {
			a, err := r.nextArg(args)
			if err != nil {
				return nil, false, err
			}
			return sel.run(a)
		}
	}
	return nil, false, nil
}

// parseEther is parse_ether: src at -8, dst at -14.
func (r *runner) parseEther(s *u32Sel, args []string) ([]string, bool, error) {
	if len(args) < 2 {
		return nil, false, nil
	}
	switch args[0] {
	case wordSrc:
		return r.parseEtherAddr(s, args[1:], -8)
	case wordDst:
		return r.parseEtherAddr(s, args[1:], -14)
	}
	r.errf("Unknown match: ether %s\n", args[0])
	return nil, false, nil
}

// parseOffset is parse_offset: plus into the u16 off (W86), at into the
// short offoff after an even test on the int (W87), shift into the u8
// offshift (W88), mask as get_be16 base 16, and eat.
func (r *runner) parseOffset(s *u32Sel, args []string) ([]string, bool, error) {
	for len(args) > 0 {
		w := args[0]
		var err error
		switch {
		case matches(w, "plus"), matches(w, "at"), matches(w, "shift"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			v, ok := getInteger(args[0], 0)
			if !ok {
				return nil, false, nil
			}
			switch {
			case matches(w, "plus"):
				s.Off = uint16(cint.Bits(v) & 0xFFFF)
				s.Flags |= xtcpnl.TcU32Offset
			case matches(w, "at"):
				s.Offoff = cint.Short(uint16(cint.Bits(v) & 0xFFFF))
				if v%2 != 0 {
					r.errf("offset \"at\" must be even\n")
					return nil, false, nil
				}
				s.Flags |= xtcpnl.TcU32VarOffset
			default:
				s.Offshift = uint8(cint.Bits(v) & 0xFF)
				s.Flags |= xtcpnl.TcU32VarOffset
			}
		case matches(w, "mask"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			v, ok := getU16(args[0], 16)
			if !ok {
				return nil, false, nil
			}
			s.Offmask = v
			s.Flags |= xtcpnl.TcU32VarOffset
		case matches(w, "eat"):
			s.Flags |= xtcpnl.TcU32Eat
		default:
			return args, true, nil
		}
		args = args[1:]
	}
	return args, true, nil
}

// parseHashkey is parse_hashkey: mask as get_be32 base 16, at into the
// short hoff after a %4 test on the int (W89).
func (r *runner) parseHashkey(s *u32Sel, args []string) ([]string, bool, error) {
	for len(args) > 0 {
		w := args[0]
		var err error
		switch {
		case matches(w, "mask"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			v, ok := getU32(args[0], 16)
			if !ok {
				return nil, false, nil
			}
			s.Hmask = v
		case matches(w, "at"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			v, ok := getInteger(args[0], 0)
			if !ok || v%4 != 0 {
				return nil, false, nil
			}
			s.Hoff = cint.Short(uint16(cint.Bits(v) & 0xFFFF))
		default:
			return args, true, nil
		}
		args = args[1:]
	}
	return args, true, nil
}

// u32HashFold is u32_hash_fold: the key's masked value, shifted down past
// the mask's trailing zeros.
func u32HashFold(k xtcpnl.TcU32Key) uint32 {
	var fshift uint
	if k.Mask != 0 {
		fshift = uint(bits.TrailingZeros32(k.Mask))
	}
	return (k.Val & k.Mask) >> fshift
}

// validDivisor is u32's divisor test: a power of two from 1 to 256.
func validDivisor(d uint32) bool { return d != 0 && d <= 0x100 && (d-1)&d == 0 }

// u32State is u32_parse_opt's locals.
type u32State struct {
	sel                u32Sel
	selOK, terminal    bool
	sampleOK           bool
	htid, order, flags uint32
	hasHandle          bool
}

// parseU32Fopt is f_u32.c u32_parse_opt.
func parseU32Fopt(r *runner, m *fmod) error {
	st := u32State{sel: u32Sel{max: u32MaxKeys}, hasHandle: m.a.hasHandle}
	if m.a.hasHandle {
		h, ok := getU32Handle(m.handle)
		if !ok {
			r.errf("Illegal filter ID\n")
			return errKindParse
		}
		m.w.Handle = h
	}
	args := m.rest
	if len(args) == 0 {
		return nil
	}
	tail := m.ops.begin(maxMsg, xtcpnl.TcaOptions)
	for len(args) > 0 {
		next, step, err := r.u32Word(m, &st, args)
		if err != nil {
			return err
		}
		args = next
		if step {
			args = args[1:]
		}
	}
	return r.u32Finish(m, &st, tail)
}

// u32Finish is u32_parse_opt after its loop: TERMINAL for an action,
// order ORed into the handle (W92), then HASH, SEL and FLAGS.
func (r *runner) u32Finish(m *fmod, st *u32State, tail int) error {
	if st.terminal {
		st.sel.Flags |= xtcpnl.TcU32Terminal
	}
	if st.order != 0 {
		if node := m.w.Handle & 0xFFF; node != 0 && st.order != node {
			r.errf("\"order\" contradicts \"handle\"\n")
			return errKindParse
		}
		m.w.Handle |= st.order
	}
	if st.htid != 0 {
		m.ops.u32(maxMsg, xtcpnl.TcaU32Hash, st.htid)
	}
	if st.selOK {
		m.ops.put(maxMsg, xtcpnl.TcaU32Sel, st.sel.Append(nil))
	}
	if st.flags != 0 {
		if st.flags == xtcpnl.TcaClsFlagsSkipHw|xtcpnl.TcaClsFlagsSkipSw {
			r.errf("skip_hw and skip_sw are mutually exclusive\n")
			return errKindParse
		}
		m.ops.u32(maxMsg, xtcpnl.TcaU32Flags, st.flags)
	}
	m.ops.end(tail)
	return nil
}

// u32Fail is an arm's message and -1.
func (r *runner) u32Fail(msg string) ([]string, bool, error) {
	r.errf("%s", msg)
	return nil, false, errKindParse
}

// u32Word is one pass of u32_parse_opt's loop, its tests in tc's order.
// step is the loop's argv++ at the bottom, which the match, offset,
// hashkey, sample, action and police arms skip.
func (r *runner) u32Word(m *fmod, st *u32State, args []string) ([]string, bool, error) {
	w := args[0]
	var err error
	var ok bool
	switch {
	case matches(w, "match"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		if args, ok, err = r.parseSelector(m, &st.sel, args); err != nil {
			return nil, false, err
		}
		if !ok {
			return r.u32Fail("Illegal \"match\"\n")
		}
		st.selOK = true
		return args, false, nil
	case matches(w, "offset"), matches(w, "hashkey"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		if matches(w, "offset") {
			if args, ok, err = r.parseOffset(&st.sel, args); err != nil {
				return nil, false, err
			}
			if !ok {
				return r.u32Fail("Illegal \"offset\"\n")
			}
			return args, false, nil
		}
		if args, ok, err = r.parseHashkey(&st.sel, args); err != nil {
			return nil, false, err
		}
		if !ok {
			return r.u32Fail("Illegal \"hashkey\"\n")
		}
		return args, false, nil
	case matches(w, wordClassid) || w == wordFlowid:
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		c, ok := tcClassid(args[0])
		if !ok {
			return r.u32Fail("Illegal \"classid\"\n")
		}
		m.ops.u32(maxMsg, xtcpnl.TcaU32Classid, c)
		st.sel.Flags |= xtcpnl.TcU32Terminal
	case matches(w, "divisor"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		d, ok := getUnsigned(args[0], 0)
		if !ok || !validDivisor(d) {
			return r.u32Fail("Illegal \"divisor\"\n")
		}
		m.ops.u32(maxMsg, xtcpnl.TcaU32Divisor, d)
	case matches(w, "order"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		if st.order, ok = getU32(args[0], 0); !ok {
			return r.u32Fail("Illegal \"order\"\n")
		}
	default:
		return r.u32Word2(m, st, args)
	}
	return args, true, nil
}

// u32Word2 is the rest of the loop's arms: link, ht, sample, indev,
// action, police, the skip flags, help and the unknown word.
func (r *runner) u32Word2(m *fmod, st *u32State, args []string) ([]string, bool, error) {
	w := args[0]
	var err error
	switch {
	case w == "link":
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		id, ok := getU32Handle(args[0])
		if !ok {
			return r.u32Fail("Illegal \"link\"\n")
		}
		if id != 0 && id&0xFFF != 0 {
			return r.u32Fail("\"link\" must be a hash table.\n")
		}
		m.ops.u32(maxMsg, xtcpnl.TcaU32Link, id)
	case w == "ht":
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		ht, ok := getU32Handle(args[0])
		if !ok {
			return r.u32Fail("Illegal \"ht\"\n")
		}
		// Tests the filter's handle string, not ht: a local renamed in
		// 82e6efe2 (W91). A link's test is right.
		if st.hasHandle && ht&0xFFF != 0 {
			return r.u32Fail("\"ht\" must be a hash table.\n")
		}
		if st.sampleOK {
			st.htid = st.htid&0xFF000 | ht&0xFFF00000
		} else {
			st.htid = ht & 0xFFFFF000
		}
	case w == "sample":
		return r.u32Sample(m, st, args)
	case w == wordIndev:
		args = args[1:]
		if len(args) < 1 {
			return r.u32Fail("Illegal indev\n")
		}
		m.ops.str(maxMsg, xtcpnl.TcaU32Indev, cutName(args[0], ifNameSize)) // ind[IFNAMSIZ+1] (W93)
	case matches(w, wordAction):
		v, err := r.nextArg(args)
		if err != nil {
			return nil, false, err
		}
		rest, ok, err := r.parseAction(m, v, xtcpnl.TcaU32Act)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return r.u32Fail("Illegal \"action\"\n")
		}
		st.terminal = true
		return rest, false, nil
	case matches(w, "police"):
		rest, err := r.policeArm(m, args, xtcpnl.TcaU32Police)
		if err != nil {
			return nil, false, err
		}
		st.terminal = true // terminal_ok++
		return rest, false, nil
	case w == wordSkipHw:
		st.flags |= xtcpnl.TcaClsFlagsSkipHw
	case w == wordSkipSw:
		st.flags |= xtcpnl.TcaClsFlagsSkipSw
	case w == helpWord:
		r.u32Explain()
		return nil, false, errKindParse
	default:
		r.errf("What is \"%s\"?\n", w)
		r.u32Explain()
		return nil, false, errKindParse
	}
	return args, true, nil
}

// u32Sample is the sample arm: one selector into a four-key sel2 (its mark
// lands in the request), exactly one key, an optional divisor whose
// NEXT_ARG exits as the last words (W90), then the bucket into htid.
func (r *runner) u32Sample(m *fmod, st *u32State, args []string) ([]string, bool, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	sel2 := u32Sel{max: u32SampleKeys}
	args, ok, err := r.parseSelector(m, &sel2, args)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return r.u32Fail("Illegal \"sample\"\n")
	}
	if sel2.NKeys != 1 {
		return r.u32Fail("\"sample\" must contain exactly ONE key.\n")
	}
	divisor := uint32(0x100)
	if len(args) > 0 && args[0] == "divisor" {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		d, ok := getUnsigned(args[0], 0)
		if !ok || !validDivisor(d) {
			return r.u32Fail("Illegal sample \"divisor\"\n")
		}
		divisor = d
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
	}
	hash := u32HashFold(sel2.Keys[0])
	st.htid = (hash%divisor)<<12 | st.htid&0xFFF00000
	st.sampleOK = true
	return args, false, nil
}
