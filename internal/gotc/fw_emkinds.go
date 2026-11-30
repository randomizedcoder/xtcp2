//go:build gotc_write

package gotc

import (
	"fmt"
	"math"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// The ematch kinds' parse_eopt at iproute2 v7.2.0: tc/em_cmp.c,
// em_nbyte.c, em_u32.c, em_meta.c and em_canid.c, each its C loop and
// messages. em_ipset.c and em_ipt.c are refused by name.

// emUtil is struct ematch_util: the kind's name, its TCF_EM_* number (the
// suggestion map_warning prints), its parse_eopt and print_usage.
type emUtil struct {
	kind  string
	num   int
	parse func(r *runner, m *fmod, c *emCtx, e *emUtil, hdr xtcpnl.TcfEmatchHdr, args *emArg) error
	usage func(r *runner)
}

// emUtils are the ematch_utils tc links, found by get_ematch_kind's dlsym
// of "<kind>_ematch_util": the name exactly, in its case.
var emUtils = map[string]*emUtil{
	emNameCmp:   {kind: emNameCmp, num: xtcpnl.TcfEmKindCmp, parse: emCmpParse, usage: emCmpUsage},
	emNameNbyte: {kind: emNameNbyte, num: xtcpnl.TcfEmKindNbyte, parse: emNbyteParse, usage: emNbyteUsage},
	wordU32:     {kind: wordU32, num: xtcpnl.TcfEmKindU32, parse: emU32Parse, usage: emU32Usage},
	emNameMeta:  {kind: emNameMeta, num: xtcpnl.TcfEmKindMeta, parse: emMetaParse, usage: emMetaUsage},
	emNameCanid: {kind: emNameCanid, num: xtcpnl.TcfEmKindCanid, parse: emCanidParse, usage: emCanidUsage},
	emNameIpset: {kind: emNameIpset, num: xtcpnl.TcfEmKindIpset, parse: emRefusedKind},
	emNameIpt:   {kind: emNameIpt, num: xtcpnl.TcfEmKindIpt, parse: emRefusedKind},
}

// emRefusedKind is ipset and ipt: ipset looks its set up over a socket
// while it parses (W155), and ipt's xtables parse aborts tc (W152).
func emRefusedKind(_ *runner, _ *fmod, _ *emCtx, e *emUtil, _ xtcpnl.TcfEmatchHdr, _ *emArg) error {
	return fmt.Errorf("%w: tc filter write of ematch kind %s", errNotImplemented, e.kind)
}

// emEq is !bstrcmp(b, text).
func (r *runner) emEq(b *emArg, text string) bool {
	return b != nil && string(r.emBytes(b)) == text
}

// emToul is bstrtoul: strtoul base 0 of the string's bytes, trailing junk
// allowed (W144); no digits, "-1" or an overflow is ULONG_MAX.
func (r *runner) emToul(b *emArg) uint64 {
	v, _, ok := strtoul(cstr(string(r.emBytes(b))), 0)
	if !ok {
		return math.MaxUint64
	}
	return v
}

// emLayer is parse_layer: the first character only (W137), else INT_MAX.
func (r *runner) emLayer(b *emArg) uint64 {
	c := byte(0)
	switch {
	case b.quoted:
		c = r.em.strbuf[0]
	case len(b.data) > 0:
		c = b.data[0]
	}
	switch c {
	case 'l':
		return 0 // TCF_LAYER_LINK
	case 'n':
		return 1 // TCF_LAYER_NETWORK
	case 't':
		return 2 // TCF_LAYER_TRANSPORT
	}
	return math.MaxInt32
}

// emLayerMax is TCF_LAYER_MAX.
const emLayerMax = 2

// emLayerArg is the layer arm cmp and nbyte share: parse_layer, else
// bstrtoul, then the range test.
func (r *runner) emLayerArg(b *emArg, perr func(*emArg, string, ...any) error, kind string) (uint64, error) {
	layer := r.emLayer(b)
	if layer == math.MaxInt32 {
		if layer = r.emToul(b); layer == math.MaxUint64 {
			return 0, perr(b, kind+": invalid layer")
		}
	}
	if layer > emLayerMax {
		return 0, perr(b, kind+": illegal layer, must be in 0..%d", emLayerMax)
	}
	return layer, nil
}

func emCmpUsage(r *runner) {
	r.errf("Usage: cmp(ALIGN at OFFSET [ ATTRS ] { eq | lt | gt } VALUE)\n"+
		"where: ALIGN  := { u8 | u16 | u32 }\n"+
		"       ATTRS  := [ layer LAYER ] [ mask MASK ] [ trans ]\n"+
		"       LAYER  := { link | network | transport | 0..%d }\n"+
		"\n"+
		"Example: cmp(u16 at 3 layer 2 mask 0xff00 gt 20)\n", emLayerMax)
}

// emCmpParse is cmp_parse_eopt. Each value is an unsigned long narrowed to
// its field with no range test (W135); an unknown word is "nbyte: unknown
// parameter" (W138).
func emCmpParse(r *runner, m *fmod, c *emCtx, e *emUtil, hdr xtcpnl.TcfEmatchHdr, args *emArg) error {
	perr := func(carg *emArg, f string, a ...any) error { return r.emParseError(c, "", args, carg, e, f, a...) }
	var cmp xtcpnl.TcfEmCmp
	switch {
	case r.emEq(args, "u8"):
		cmp.Align = xtcpnl.TcfEmAlignU8
	case r.emEq(args, "u16"):
		cmp.Align = xtcpnl.TcfEmAlignU16
	case r.emEq(args, wordU32):
		cmp.Align = xtcpnl.TcfEmAlignU32
	default:
		return perr(args, "cmp: invalid alignment")
	}
	var offset, mask, value uint64
	layer := uint64(1) // TCF_LAYER_NETWORK
	offsetSet, valueSet := false, false
	a := args.next
	for ; a != nil; a = a.next {
		switch {
		case r.emEq(a, "at"):
			if a.next == nil {
				return perr(a, "cmp: missing argument")
			}
			a = a.next
			if offset = r.emToul(a); offset == math.MaxUint64 {
				return perr(a, "cmp: invalid offset, must be numeric")
			}
			offsetSet = true
		case r.emEq(a, "layer"):
			if a.next == nil {
				return perr(a, "cmp: missing argument")
			}
			a = a.next
			var err error
			if layer, err = r.emLayerArg(a, perr, emNameCmp); err != nil {
				return err
			}
		case r.emEq(a, "mask"):
			if a.next == nil {
				return perr(a, "cmp: missing argument")
			}
			a = a.next
			if mask = r.emToul(a); mask == math.MaxUint64 {
				return perr(a, "cmp: invalid mask")
			}
		case r.emEq(a, "trans"):
			cmp.Flags |= xtcpnl.TcfEmCmpTrans
		case r.emEq(a, "eq"), r.emEq(a, "gt"), r.emEq(a, "lt"):
			switch {
			case r.emEq(a, "eq"):
				cmp.Opnd = xtcpnl.TcfEmOpndEq
			case r.emEq(a, "gt"):
				cmp.Opnd = xtcpnl.TcfEmOpndGt
			default:
				cmp.Opnd = xtcpnl.TcfEmOpndLt
			}
			if a.next == nil {
				return perr(a, "cmp: missing argument")
			}
			a = a.next
			if value = r.emToul(a); value == math.MaxUint64 {
				return perr(a, "cmp: invalid value")
			}
			valueSet = true
		default:
			return perr(a, "nbyte: unknown parameter")
		}
	}
	if !offsetSet || !valueSet {
		return perr(a, "cmp: offset and value required")
	}
	cmp.Val, cmp.Mask = cint.Low32(value), cint.Low32(mask)
	cmp.Off = uint16(offset & 0xFFFF)
	cmp.Layer = uint8(layer)
	m.ops.raw(maxMsg, hdr.Append(nil))
	m.ops.raw(maxMsg, cmp.Append(nil))
	return nil
}

func emNbyteUsage(r *runner) {
	r.errf("Usage: nbyte(NEEDLE at OFFSET [layer LAYER])\n"+
		"where: NEEDLE := { string | \"c-escape-sequence\" }\n"+
		"       OFFSET := int\n"+
		"       LAYER  := { link | network | transport | 0..%d }\n"+
		"\n"+
		"Example: nbyte(\"ababa\" at 12 layer 1)\n", emLayerMax)
}

// emNbyteParse is nbyte_parse_eopt: the needle's length into a 12-bit
// field (W136), the offset narrowed to 16 bits (W135).
func emNbyteParse(r *runner, m *fmod, c *emCtx, e *emUtil, hdr xtcpnl.TcfEmatchHdr, args *emArg) error {
	perr := func(carg *emArg, f string, a ...any) error { return r.emParseError(c, "", args, carg, e, f, a...) }
	needle := args
	if needle.n == 0 {
		return perr(args, "nbyte: needle length is 0")
	}
	var offset uint64
	layer := uint64(1)
	offsetSet := false
	a := args.next
	for ; a != nil; a = a.next {
		switch {
		case r.emEq(a, "at"):
			if a.next == nil {
				return perr(a, "nbyte: missing argument")
			}
			a = a.next
			if offset = r.emToul(a); offset == math.MaxUint64 {
				return perr(a, "nbyte: invalid offset, must be numeric")
			}
			offsetSet = true
		case r.emEq(a, "layer"):
			if a.next == nil {
				return perr(a, "nbyte: missing argument")
			}
			a = a.next
			var err error
			if layer, err = r.emLayerArg(a, perr, emNameNbyte); err != nil {
				return err
			}
		default:
			return perr(a, "nbyte: unknown parameter")
		}
	}
	if !offsetSet {
		return perr(a, "nbyte: offset required")
	}
	nb := xtcpnl.TcfEmNbyte{Off: uint16(offset & 0xFFFF), Len: uint16(needle.n & 0xFFFF), Layer: uint8(layer)}
	m.ops.raw(maxMsg, hdr.Append(nil))
	m.ops.raw(maxMsg, nb.Append(nil))
	m.ops.raw(maxMsg, append([]byte(nil), r.emBytes(needle)...))
	return nil
}

func emU32Usage(r *runner) {
	r.errf("%s", "Usage: u32(ALIGN VALUE MASK at [ nexthdr+ ] OFFSET)\n"+
		"where: ALIGN  := { u8 | u16 | u32 }\n"+
		"\n"+
		"Example: u32(u16 0x1122 0xffff at nexthdr+4)\n")
}

// emU32Parse is u32_parse_eopt: a tc_u32_key, the key and mask shifted
// into the word for u8, and for u16 only at a multiple of four (W133),
// then htonl's 32 bits (W134).
func emU32Parse(r *runner, m *fmod, c *emCtx, e *emUtil, hdr xtcpnl.TcfEmatchHdr, args *emArg) error {
	perr := func(carg *emArg, f string, a ...any) error { return r.emParseError(c, "", args, carg, e, f, a...) }
	var align int
	switch {
	case r.emEq(args, "u8"):
		align = 1
	case r.emEq(args, "u16"):
		align = 2
	case r.emEq(args, wordU32):
		align = 4
	default:
		return perr(args, "u32: invalid alignment")
	}
	a := args.next
	if a == nil {
		return perr(a, "u32: missing key")
	}
	key := r.emToul(a)
	if key == math.MaxUint64 {
		return perr(a, "u32: invalid key, must be numeric")
	}
	if a = a.next; a == nil {
		return perr(a, "u32: missing mask")
	}
	mask := r.emToul(a)
	if mask == math.MaxUint64 {
		return perr(a, "u32: invalid mask, must be numeric")
	}
	if a = a.next; a == nil || !r.emEq(a, "at") {
		return perr(a, "u32: missing \"at\"")
	}
	if a = a.next; a == nil {
		return perr(a, "u32: missing offset")
	}
	offset, offmask, a, err := r.emU32Offset(a, perr)
	if err != nil {
		return err
	}
	if offset == math.MaxUint64 {
		return perr(a, "u32: invalid offset")
	}
	if a.next != nil {
		return perr(a.next, "u32: unexpected trailer")
	}
	switch align {
	case 1:
		if key > 0xFF {
			return perr(a, "Illegal key (>0xFF)")
		}
		if mask > 0xFF {
			return perr(a, "Illegal mask (>0xFF)")
		}
		key <<= 24 - (offset&3)*8
		mask <<= 24 - (offset&3)*8
		offset &^= 3
	case 2:
		if key > 0xFFFF {
			return perr(a, "Illegal key (>0xFFFF)")
		}
		if mask > 0xFFFF {
			return perr(a, "Illegal mask (>0xFFFF)")
		}
		if offset&3 == 0 {
			key <<= 16
			mask <<= 16
		}
		offset &^= 3
	}
	if offset%4 != 0 {
		return perr(a, "u32: invalid offset alignment, must be aligned to 4.")
	}
	k := xtcpnl.TcU32Key{
		Mask: cint.Low32(mask), Val: cint.Low32(key) & cint.Low32(mask),
		Off: cint.Int(cint.Low32(offset)), Offmask: offmask,
	}
	m.ops.raw(maxMsg, hdr.Append(nil))
	m.ops.raw(maxMsg, k.Append(nil))
	return nil
}

// emU32Offset is u32's OFFSET: `nexthdr+N` in one word sets offmask and
// strtouls N unchecked (W132); `nexthdr+` then N in the next word leaves
// offmask 0 (W131); anything else is the absolute offset. at is the word
// the offset came from.
func (r *runner) emU32Offset(a *emArg, perr func(*emArg, string, ...any) error) (offset uint64, offmask int32, at *emArg, err error) {
	const nh = "nexthdr+"
	switch b := r.emBytes(a); {
	case len(b) > len(nh) && string(b[:len(nh)]) == nh:
		s, err := r.emNexthdr(a)
		if err != nil {
			return 0, 0, a, err
		}
		offset, _, _ = strtoul(s, 0) // unchecked: junk is 0 (W132)
		return offset, -1, a, nil
	case string(b) == nh:
		if a = a.next; a == nil {
			return 0, 0, nil, perr(nil, "u32: missing offset")
		}
	}
	return r.emToul(a), 0, a, nil
}

// emNexthdr is the C string strncpy(buf, data+8, len-8+1) leaves: a quoted
// string's copy takes strbuf's byte past its length, and with no NUL in
// what it copies buf is unterminated (W132).
func (r *runner) emNexthdr(a *emArg) (string, error) {
	if !a.quoted {
		return cstr(string(a.data[8:])), nil
	}
	if a.n >= r.em.strKnown {
		return "", emRefuse("nexthdr+ read past strbuf (W132)")
	}
	src := r.em.strbuf[8 : a.n+1]
	for i, ch := range src {
		if ch == 0 {
			return string(src[:i]), nil
		}
	}
	return "", emRefuse("nexthdr+ copy left unterminated (W132)")
}

// emMetaEntry is a meta_table row.
type emMetaEntry struct {
	id   uint16
	kind string
	mask string // the types the id takes: i INT, v VAR
	desc string
}

// emMetaTable is em_meta.c meta_table in its order, the sections id 0;
// metaNames (ematch.go) is its ids and names for the read side.
var emMetaTable = []emMetaEntry{
	{0, "Generic", "", ""},
	{1, wordRandom, "i", "Random value (32 bit)"},
	{2, "loadavg_1", "i", "Load average in last minute"},
	{3, "loadavg_5", "i", "Load average in last 5 minutes"},
	{4, "loadavg_15", "i", "Load average in last 15 minutes"},
	{0, "Interfaces", "", ""},
	{5, "dev", "iv", "Device the packet is on"},
	{0, "Packet attributes", "", ""},
	{6, "priority", "i", "Priority of packet"},
	{7, "protocol", "i", "Link layer protocol"},
	{8, "pkt_type", "i", "Packet type (uni|multi|broad|...)cast"},
	{9, "pkt_len", "i", "Length of packet"},
	{10, "data_len", "i", "Length of data in packet"},
	{11, "mac_len", "i", "Length of link layer header"},
	{0, "Netfilter", "", ""},
	{12, "nf_mark", "i", "Netfilter mark"},
	{12, wordFwmark, "i", "Alias for nf_mark"},
	{0, "Traffic Control", "", ""},
	{13, "tc_index", "i", "TC Index"},
	{0, "Routing", "", ""},
	{14, "rt_classid", "i", "Routing ClassID (cls_route)"},
	{15, "rt_iif", "i", "Incoming interface index"},
	{46, "vlan", "i", "Vlan tag"},
	{0, "Sockets", "", ""},
	{16, "sk_family", "i", "Address family"},
	{17, "sk_state", "i", "State"},
	{18, "sk_reuse", "i", "Reuse Flag"},
	{19, "sk_bind_if", "iv", "Bound interface"},
	{20, "sk_refcnt", "i", "Reference counter"},
	{21, "sk_shutdown", "i", "Shutdown mask"},
	{22, "sk_proto", "i", "Protocol"},
	{23, "sk_type", "i", "Type"},
	{24, "sk_rcvbuf", "i", "Receive buffer size"},
	{25, "sk_rmem", "i", "RMEM"},
	{26, "sk_wmem", "i", "WMEM"},
	{27, "sk_omem", "i", "OMEM"},
	{28, "sk_wmem_queue", "i", "WMEM queue"},
	{30, "sk_snd_queue", "i", "Send queue length"},
	{29, "sk_rcv_queue", "i", "Receive queue length"},
	{31, "sk_err_queue", "i", "Error queue length"},
	{32, "sk_fwd_alloc", "i", "Forward allocations"},
	{33, "sk_sndbuf", "i", "Send buffer size"},
}

func emMetaUsage(r *runner) {
	r.errf("%s", "Usage: meta(OBJECT { eq | lt | gt } OBJECT)\n"+
		"where: OBJECT  := { META_ID | VALUE }\n"+
		"       META_ID := id [ shift SHIFT ] [ mask MASK ]\n"+
		"\n"+
		"Example: meta(nf_mark gt 24)\n"+
		"         meta(indev shift 1 eq \"ppp\")\n"+
		"         meta(tcindex mask 0xf0 eq 0xf0)\n"+
		"\n"+
		"For a list of meta identifiers, use meta(list).\n")
}

// emMetaListIDs is list_meta_ids.
func (r *runner) emMetaListIDs() {
	const rule = "--------------------------------------------------------"
	r.errf("%s\n  ID               Type       Description\n%s", rule, rule)
	for _, e := range emMetaTable {
		if e.id == 0 {
			r.errf("\n%s:\n", e.kind)
			continue
		}
		types := "INT"
		if e.mask == "iv" {
			types = "INT,VAR"
		}
		r.errf("  %-16s %-10s %s\n", e.kind, types, e.desc)
	}
	r.errf("%s\n", rule)
}

// TCF_META_TYPE and TCF_META_ID of a kind.
func emMetaType(kind uint16) uint16 { return kind >> 12 & 0xF }
func emMetaID(kind uint16) uint16   { return kind & 0x7FF }

// emMetaObj is parse_object's obj and *dst: a quoted string's bstr, or a
// number (an INT value, or an id's mask).
type emMetaObj struct {
	val xtcpnl.TcfMetaVal
	str *emArg
	num uint64
}

// emMetaCompatible is is_compatible: the first entry with what's id, its
// mask walked for needed's type. The walk tests p, not *p, so past the
// mask's NUL it reads on through .rodata (W125).
func emMetaCompatible(what, needed uint16) (bool, error) {
	for _, e := range emMetaTable {
		if e.id != emMetaID(what) {
			continue
		}
		for i := 0; i < len(e.mask); i++ {
			t := uint16(xtcpnl.TcfMetaTypeInt)
			if e.mask[i] == 'v' {
				t = xtcpnl.TcfMetaTypeVar
			}
			if t == emMetaType(needed) {
				return true, nil
			}
		}
		return false, emRefuse("meta mask walk past its NUL (W125)")
	}
	return false, nil
}

// emMetaAdopt is parse_object's compatibility block for a right operand
// that is an id: a side that is an id takes the other's type when its
// mask allows it.
func emMetaAdopt(left, right *xtcpnl.TcfMetaVal) (bool, error) {
	if emMetaType(right.Kind) == emMetaType(left.Kind) {
		return true, nil
	}
	adoptL, adoptR := emMetaID(left.Kind) != 0, emMetaID(right.Kind) != 0
	overwrite := func(src, dst uint16) uint16 { return emMetaType(dst)<<12 | emMetaID(src) }
	tryL := func() (bool, error) {
		ok, err := emMetaCompatible(left.Kind, right.Kind)
		if ok {
			left.Kind = overwrite(left.Kind, right.Kind)
		}
		return ok, err
	}
	tryR := func() (bool, error) {
		ok, err := emMetaCompatible(right.Kind, left.Kind)
		if ok {
			right.Kind = overwrite(right.Kind, left.Kind)
		}
		return ok, err
	}
	switch {
	case adoptL && !adoptR:
		return tryL()
	case adoptR && !adoptL:
		return tryR()
	case adoptL && adoptR:
		if ok, err := tryL(); ok || err != nil {
			return ok, err
		}
		return tryR()
	}
	return false, nil
}

// emMetaObject is parse_object: a quoted string is a VAR value and a
// number an INT one, each returning before the compatibility block, so a
// value on the right is never adopted (W130); an id takes its first type,
// then shift and mask. nil next with fail false is the end of args.
func (r *runner) emMetaObject(c *emCtx, e *emUtil, args, arg *emArg, obj *emMetaObj, left *xtcpnl.TcfMetaVal) (*emArg, error) {
	perr := func(carg *emArg, f string, a ...any) error { return r.emParseError(c, "", args, carg, e, f, a...) }
	if arg.quoted {
		obj.val.Kind = xtcpnl.TcfMetaTypeVar << 12
		obj.str = arg
		return arg.next, nil
	}
	if num := r.emToul(arg); num != math.MaxUint64 {
		obj.val.Kind = xtcpnl.TcfMetaTypeInt << 12
		obj.num = num
		return arg.next, nil
	}
	var entry *emMetaEntry
	for i := range emMetaTable {
		if emMetaTable[i].id != 0 && r.emEq(arg, emMetaTable[i].kind) {
			entry = &emMetaTable[i]
			break
		}
	}
	if entry == nil {
		return nil, perr(arg, "meta: unknown meta id\n") // its own newline too (W140)
	}
	obj.val.Kind = entry.id | xtcpnl.TcfMetaTypeInt<<12 // every mask starts with i
	if left != nil {
		ok, err := emMetaAdopt(left, &obj.val)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, perr(arg, "lvalue and rvalue are not compatible.")
		}
	}
	a := arg.next
	for a != nil {
		switch {
		case r.emEq(a, "shift"):
			if a.next == nil {
				return nil, perr(a, "meta: missing argument")
			}
			a = a.next
			shift := r.emToul(a)
			if shift == math.MaxUint64 {
				return nil, perr(a, "meta: invalid shift, must be numeric")
			}
			obj.val.Shift = uint8(shift & 0xFF) // W135
			a = a.next
		case r.emEq(a, "mask"):
			if a.next == nil {
				return nil, perr(a, "meta: missing argument")
			}
			a = a.next
			mask := r.emToul(a)
			if mask == math.MaxUint64 {
				return nil, perr(a, "meta: invalid mask, must be numeric")
			}
			obj.num = mask
			a = a.next
		default:
			return a, nil
		}
	}
	return nil, nil
}

// emMetaDump is dump_value: an INT's u32, a VAR value's bytes, and nothing
// for a VAR id.
func (r *runner) emMetaDump(m *fmod, tlv uint16, obj *emMetaObj) {
	switch emMetaType(obj.val.Kind) {
	case xtcpnl.TcfMetaTypeInt:
		m.ops.u32(maxMsg, tlv, cint.Low32(obj.num))
	case xtcpnl.TcfMetaTypeVar:
		if emMetaID(obj.val.Kind) == xtcpnl.TcfMetaIDValue && obj.str != nil {
			m.ops.put(maxMsg, tlv, append([]byte(nil), r.emBytes(obj.str)...))
		}
	}
}

// emMetaParse is meta_parse_eopt: the raw header, then TCA_EM_META_HDR
// and the two values as attributes.
func emMetaParse(r *runner, m *fmod, c *emCtx, e *emUtil, hdr xtcpnl.TcfEmatchHdr, args *emArg) error {
	perr := func(carg *emArg, f string, a ...any) error { return r.emParseError(c, "", args, carg, e, f, a...) }
	if r.emEq(args, "list") {
		r.emMetaListIDs()
		return errEmatch
	}
	var left, right emMetaObj
	a, err := r.emMetaObject(c, e, args, args, &left, nil)
	if err != nil {
		return err
	}
	if a == nil {
		return perr(args, "meta: missing operand")
	}
	var opnd uint8
	switch {
	case r.emEq(a, "eq"):
		opnd = xtcpnl.TcfEmOpndEq
	case r.emEq(a, "gt"):
		opnd = xtcpnl.TcfEmOpndGt
	case r.emEq(a, "lt"):
		opnd = xtcpnl.TcfEmOpndLt
	default:
		return perr(a, "meta: invalid operand")
	}
	left.val.Op = opnd
	if a.next == nil {
		return perr(args, "meta: missing rvalue")
	}
	if a, err = r.emMetaObject(c, e, args, a.next, &right, &left.val); err != nil {
		return err
	}
	if a != nil {
		return perr(a, "meta: unexpected trailer")
	}
	m.ops.raw(maxMsg, hdr.Append(nil))
	m.ops.put(maxMsg, xtcpnl.TcaEmMetaHdr, right.val.Append(left.val.Append(nil)))
	r.emMetaDump(m, xtcpnl.TcaEmMetaLvalue, &left)
	r.emMetaDump(m, xtcpnl.TcaEmMetaRvalue, &right)
	return nil
}

func emCanidUsage(r *runner) {
	r.errf("%s", "Usage: canid(IDLIST)\n"+
		"where: IDLIST := IDSPEC [ IDLIST ]\n"+
		"       IDSPEC := { \u2019sff\u2019 CANID | \u2019eff\u2019 CANID }\n"+
		"       CANID := ID[:MASK]\n"+
		"       ID, MASK := hexadecimal number (i.e. 0x123)\n"+
		"Example: canid(sff 0x123 sff 0x124 sff 0x125:0xf)\n")
}

// emCanidRulesMax is EM_CANID_RULES_MAX: the array doubles from 25 while
// it is at most half this, so 400 rules where the kernel takes 500 (W140).
const emCanidRulesMax = 400

// emCanidParse is canid_parse_eopt. Its PARSE_ERR passes the advanced
// iterator as args, so the echo starts at the word it fails on (W140).
func emCanidParse(r *runner, m *fmod, c *emCtx, e *emUtil, hdr xtcpnl.TcfEmatchHdr, args *emArg) error {
	perr := func(at *emArg, f string) error { return r.emParseError(c, "", at, at, e, "%s", f) }
	var raw []byte
	n, capacity := 0, 25
	for a := args; a != nil; a = a.next {
		var eff bool
		switch {
		case r.emEq(a, "sff"):
		case r.emEq(a, "eff"):
			eff = true
		default:
			return perr(a, "canid: invalid key")
		}
		if a = a.next; a == nil {
			return perr(nil, "canid: missing argument")
		}
		s, err := r.emCString(a)
		if err != nil {
			return err
		}
		id, rest, ok := scanHex(s, 0)
		if !ok {
			return perr(a, "canid: Improperly formed CAN ID & mask\n")
		}
		mask := uint32(xtcpnl.CanSffMask)
		if eff {
			mask = xtcpnl.CanEffMask
		}
		if len(rest) > 0 && rest[0] == ':' {
			if v, _, ok := scanHex(rest[1:], 0); ok {
				mask = v
			}
		}
		if n == capacity {
			if capacity > emCanidRulesMax/2 {
				return perr(a, "canid: Too many arguments on input\n")
			}
			capacity *= 2
		}
		f := xtcpnl.CanFilter{ID: id, Mask: mask | xtcpnl.CanEffFlag}
		if eff {
			f.ID |= xtcpnl.CanEffFlag
		}
		raw = f.Append(raw)
		n++
	}
	m.ops.raw(maxMsg, hdr.Append(nil))
	m.ops.raw(maxMsg, raw)
	return nil
}
