//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math/bits"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/m_pedit.c parse_pedit and its helpers at iproute2 v7.2.0, with
// m_pedit.h; the layered kinds are in aw_pedit_hdr.go. Values are kept as
// tc's x86 host holds them: pack_key32 and its kin store htonl'd words,
// which TcPeditKey.Append writes back in host order.

// peditMaxOffs is MAX_OFFS: pack_key's silent key limit (W220; the kernel
// takes 255).
const peditMaxOffs = 128

// htonl is htonl on a little-endian host.
func htonl(v uint32) uint32 { return bits.ReverseBytes32(v) }

// peditExplain is m_pedit.c explain, which contradicts the parser (W228).
func (r *runner) peditExplain() {
	r.errf("%s", "Usage: ... pedit munge [ex] <MUNGE> [CONTROL]\n"+
		"Where: MUNGE := <RAW>|<LAYERED>\n"+
		"\t<RAW>:= <OFFSETC>[ATC]<CMD>\n \t\tOFFSETC:= offset <offval> <u8|u16|u32>\n"+
		"\t\tATC:= at <atval> offmask <maskval> shift <shiftval>\n"+
		"\t\tNOTE: offval is byte offset, must be multiple of 4\n"+
		"\t\tNOTE: maskval is a 32 bit hex number\n \t\tNOTE: shiftval is a shift value\n"+
		"\t\tCMD:= clear | invert | set <setval> | add <addval> | decrement | retain\n"+
		"\t<LAYERED>:= ip <ipdata> | ip6 <ip6data>\n"+
		" \t\t| udp <udpdata> | tcp <tcpdata> | icmp <icmpdata>\n"+
		"\tCONTROL:= reclassify | pipe | drop | continue | pass |\n"+
		"\t          goto chain <CHAIN_INDEX>\n"+
		"\tNOTE: if 'ex' is set, extended functionality will be supported (kernel >= 4.11)\n"+
		"For Example usage look at the examples directory\n")
}

// peditKey is struct m_pedit_key, parse_munge's tkey: zero for each munge.
type peditKey struct {
	mask, val, off, at, offmask, shift uint32
	htype, cmd                         uint16
}

// peditKeyEx is struct m_pedit_key_ex.
type peditKeyEx struct{ htype, cmd uint16 }

// peditSel is struct m_pedit_sel: the tc_pedit_sel's action and index,
// the keys packed so far, their key_ex and extended.
type peditSel struct {
	action   int32
	index    uint32
	keys     []xtcpnl.TcPeditKey
	keysEx   []peditKeyEx
	extended bool
}

// parsePedit is parse_pedit: `pedit` words (each counted, so `pedit pedit
// ex` is "'ex' must be before first 'munge'", W241, and a bare `p` after a
// key is pedit, W226), munge sections, then the control (dflt pass, before
// index, W243) and the index in base 10 (W247). Any other word ends the
// options and is left for parse_action (W245). Nothing checks for a key:
// `pedit pipe` sends nkeys 0 (W242).
func (r *runner) parsePedit(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	var s peditSel
	ok := 0
loop:
	for len(args) > 0 {
		w := args[0]
		var err error
		switch {
		case matches(w, xtcpnl.TcActKindPedit):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			ok++
			if matches(args[0], "ex") {
				if ok > 1 {
					r.errf("'ex' must be before first 'munge'\n")
					r.peditExplain()
					return nil, false, nil
				}
				s.extended = true
				if args, err = r.nextArg(args); err != nil {
					return nil, false, err
				}
			}
		case matches(w, helpWord):
			r.peditExplain()
			return nil, false, exitCode(-1) // usage (W246)
		case matches(w, "munge"):
			if ok == 0 {
				r.errf("Bad pedit construct (%s)\n", w)
				r.peditExplain()
				return nil, false, nil
			}
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			var good bool
			args, good, err = r.peditMunge(&s, args)
			if err != nil {
				return nil, false, err
			}
			if !good {
				r.errf("Bad pedit construct (%s)\n", argOrNull(args)) // W218
				r.peditExplain()
				return nil, false, nil
			}
			ok++
		default:
			break loop
		}
	}
	if ok == 0 {
		r.peditExplain()
		return nil, false, nil
	}
	args, action, err := r.parseActionControlDflt(args, tcActOK)
	if err != nil {
		return nil, false, err
	}
	s.action = action
	if len(args) > 0 && matches(args[0], "index") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, good := getU32(args[0], 10)
		if !good {
			r.errf("Pedit: Illegal \"index\"\n")
			return nil, false, nil
		}
		s.index = i
		args = args[1:]
	}
	r.peditAddattr(ops, &s, tcaID)
	return args, true, nil
}

// argOrNull is *argv as glibc's printf %s prints it: "(null)" past argv's
// end.
func argOrNull(args []string) string {
	if len(args) == 0 {
		return wordNull
	}
	return args[0]
}

// peditAddattr is parse_pedit's attributes: PARMS, or PARMS_EX and
// pedit_keys_ex_addattr, each addattr's result ignored (W248).
func (r *runner) peditAddattr(ops *fops, s *peditSel, tcaID uint16) {
	nkeys, _ := cint.U8(len(s.keys)) // at most MAX_OFFS
	sel := xtcpnl.TcPeditSel{TcGen: xtcpnl.TcGen{Index: s.index, Action: s.action}, Nkeys: nkeys, Keys: s.keys}
	nest := ops.begin(maxMsg, tcaID)
	if !s.extended {
		ops.put(maxMsg, xtcpnl.TcaPeditParms, sel.Append(nil))
	} else {
		ops.put(maxMsg, xtcpnl.TcaPeditParmsEx, sel.Append(nil))
		peditKeysExAddattr(ops, s)
	}
	ops.end(nest)
}

// peditKeysExAddattr is pedit_keys_ex_addattr: a KEY_EX nest per key, and
// a failed addattr16 returns -1 there, with that nest and KEYS_EX left
// open, as tc leaves them.
func peditKeysExAddattr(ops *fops, s *peditSel) {
	put16 := func(t, v uint16) bool {
		n := len(ops.ops)
		ops.put(maxMsg, t, binary.LittleEndian.AppendUint16(nil, v))
		return len(ops.ops) > n
	}
	keys := ops.begin(maxMsg, xtcpnl.TcaPeditKeysEx|unix.NLA_F_NESTED)
	for _, k := range s.keysEx {
		key := ops.begin(maxMsg, xtcpnl.TcaPeditKeyEx|unix.NLA_F_NESTED)
		if !put16(xtcpnl.TcaPeditKeyExHtype, k.htype) || !put16(xtcpnl.TcaPeditKeyExCmd, k.cmd) {
			return
		}
		ops.end(key)
	}
	ops.end(keys)
}

// peditMunge is parse_munge: args starts at the word after munge. rest is
// parse_pedit's argv after it: on the offset path parse_offset's write-back
// whether or not it failed, on a layered failure the kind word, so tc's
// "Bad pedit construct" names a word that depends on where it failed
// (W218), and every layered failure first prints "bad pedit parsing"
// (W219).
func (r *runner) peditMunge(s *peditSel, args []string) (rest []string, ok bool, err error) {
	var k peditKey
	if matches(args[0], "offset") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		return r.peditOffset(s, &k, args)
	}
	h := peditHdrs[args[0]]
	at := args
	if args, err = r.nextArg(args); err != nil {
		return nil, false, err // a kind as the last word (W230)
	}
	if h == nil {
		// pedit_parse_nopopt: two spaces, and it names the next word (W230).
		r.errf("Unknown action  hence option \"%s\" is unparsable\n", args[0])
		r.errf("bad pedit parsing\n")
		return at, false, nil
	}
	rest, ok, err = r.peditLayer(h, s, &k, args)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		r.errf("bad pedit parsing\n")
		return at, false, nil
	}
	return rest, true, nil
}

// peditOffset is parse_offset: args starts at the offset, get_integer in
// base 0, so -4 is 0xfffffffc (W235); then u32, u16 or u8 by prefix (`u`
// is u32, `u1` u16, W227) and the positional `at A M S` (the man page's
// keywords are refused, W216; `a` is at, W227), offmask in base 16 and the
// others base 0 (W217). An early failure keeps parse_munge's argv at the
// offset.
func (r *runner) peditOffset(s *peditSel, k *peditKey, args []string) (rest []string, ok bool, err error) {
	at := args
	off, good := getInteger(args[0], 0)
	if !good {
		return at, false, nil
	}
	k.off = cint.Bits(off)
	args = args[1:]
	if len(args) == 0 {
		return at, false, nil
	}
	var ln, retain uint32
	switch {
	case matches(args[0], "u32"):
		ln, retain = 4, ru32
	case matches(args[0], "u16"):
		ln, retain = 2, ru16
	case matches(args[0], "u8"):
		ln, retain = 1, ru8
	default:
		return at, false, nil
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, err
	}
	if matches(args[0], "at") {
		dst := [...]*uint32{&k.at, &k.offmask, &k.shift}
		for i, base := range [...]uint64{0, 16, 0} {
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			v, good := getU32(args[0], base)
			if !good {
				return at, false, nil
			}
			*dst[i] = v
		}
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
	}
	return r.peditCmd(s, k, args, ln, peditTU32, retain, 0)
}

// peditCmd is parse_cmd: args starts at the command word, by prefix in
// tc's order (invert, set, add, decrement, preserve, clear), then an
// optional retain (`r`, W225). rest is its write-back: args unmoved on an
// early -1, past the command once it reaches the pack, whose result is ok.
func (r *runner) peditCmd(s *peditSel, k *peditKey, args []string, ln uint32, typ int, retain uint32, flags int) (rest []string, ok bool, err error) {
	at := args
	var val, mask [4]uint32
	o := uint32(0xFF)
	switch ln {
	case 2:
		o = 0xFFFF
	case 4:
		o = 0xFFFFFFFF
	}
	w := args[0]
	switch {
	case matches(w, "invert"):
		val[0], mask[0] = o, o // 0xff for eth and ip6, not an inversion (W223)
	case matches(w, "set"), matches(w, "add"):
		if matches(w, "add") {
			k.cmd = xtcpnl.PeditCmdAdd
		}
		if !s.extended && k.cmd != 0 {
			r.errf("Non extended mode. only 'set' command is supported\n")
			return at, false, nil
		}
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		if !r.peditVal(args, &val, typ) {
			return at, false, nil
		}
	case matches(w, "decrement"):
		if flags&peditAllowDec == 0 {
			r.errf("decrement command is not supported for this field\n")
			return at, false, nil
		}
		if !s.extended {
			r.errf("Non extended mode. only 'set' command is supported\n")
			return at, false, nil
		}
		k.cmd = xtcpnl.PeditCmdAdd
		val[0] = retain // decrement by overflow
	case matches(w, "preserve"):
		retain = 0
	case !matches(w, "clear"):
		return at, false, nil
	}
	args = args[1:]
	if len(args) > 0 && matches(args[0], "retain") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		v, good := getU32(args[0], 0)
		if !good {
			return at, false, nil
		}
		retain = v
		args = args[1:]
	}
	if ln > 4 && retain != ru32 {
		r.errf("retain is not supported for fields longer the 32 bits\n") // sic (W222)
		return at, false, nil
	}
	switch typ {
	case peditTMAC:
		var mac [16]byte
		for i, v := range val {
			binary.LittleEndian.PutUint32(mac[4*i:], v)
		}
		return args, r.peditPackMac(s, k, mac[:6]), nil
	case peditTIPv6:
		return args, r.peditPackIPv6(s, k, val), nil
	}
	k.val, k.mask = val[0], mask[0]
	if typ == peditTIPv4 {
		k.val = htonl(k.val)
	}
	switch ln {
	case 1:
		return args, r.peditPack8(retain, s, k), nil
	case 2:
		return args, r.peditPack16(retain, s, k), nil
	}
	return args, r.peditPack32(retain, s, k), nil
}

// peditVal is parse_val: a u32 in base 0; an IPv4 prefix whose length is
// dropped (W233); an IPv6 prefix, any being bytelen 0 and so :: (W234); a
// MAC that ll_addr_a2n must read as exactly six groups, its colons written
// to NUL in argv, which a batch keeps (W232).
func (r *runner) peditVal(args []string, val *[4]uint32, typ int) bool {
	switch typ {
	case peditTU32:
		v, good := getU32(args[0], 0)
		val[0] = v
		return good
	case peditTIPv4:
		p, good := getPrefix1(args[0], unix.AF_INET)
		val[0] = binary.LittleEndian.Uint32(p.data[:4])
		return good
	case peditTIPv6:
		p, good := getPrefix1(args[0], unix.AF_INET6)
		for i := range val {
			val[i] = binary.LittleEndian.Uint32(p.data[4*i:])
		}
		return good
	}
	var mac [16]byte
	_, cut, good := r.llAddrA2N(mac[:6], args[0])
	r.mem.nulEach(args, ':', cut)
	n := cut + 1
	if strings.Contains(args[0], ".") {
		n = 4
	}
	for i := range val {
		val[i] = binary.LittleEndian.Uint32(mac[4*i:])
	}
	return good && n == 6
}

// peditPackKey is pack_key: the silent MAX_OFFS limit (W220), and a dead
// non-ex check (W229).
func (r *runner) peditPackKey(s *peditSel, k *peditKey) bool {
	if len(s.keys) >= peditMaxOffs {
		return false
	}
	if k.off%4 != 0 {
		r.errf("offsets MUST be in 32 bit boundaries\n")
		return false
	}
	if !s.extended && (k.htype != xtcpnl.PeditHtypeNetwork || k.cmd != xtcpnl.PeditCmdSet) {
		r.errf("Munge parameters not supported. Use 'pedit ex munge ...'.\n")
		return false
	}
	s.keys = append(s.keys, xtcpnl.TcPeditKey{Mask: k.mask, Val: k.val, Off: k.off, At: k.at, Offmask: k.offmask, Shift: k.shift})
	if s.extended {
		s.keysEx = append(s.keysEx, peditKeyEx{htype: k.htype, cmd: k.cmd})
	}
	return true
}

// peditPack32 is pack_key32.
func (r *runner) peditPack32(retain uint32, s *peditSel, k *peditKey) bool {
	if k.off&3 != 0 {
		r.errf("pack_key32: 32 bit offsets must begin in 32bit boundaries\n")
		return false
	}
	k.val = htonl(k.val & retain)
	k.mask = htonl(k.mask | ^retain)
	return r.peditPackKey(s, k)
}

// peditPack16 is pack_key16.
func (r *runner) peditPack16(retain uint32, s *peditSel, k *peditKey) bool {
	m := [...]uint32{0x0000FFFF, 0xFF0000FF, 0xFFFF0000}
	if k.val > 0xFFFF || k.mask > 0xFFFF {
		r.errf("pack_key16 bad value\n")
		return false
	}
	ind := k.off & 3
	if ind == 3 {
		r.errf("pack_key16 bad index value %d\n", ind)
		return false
	}
	stride := 8 * (2 - ind)
	k.val = htonl((k.val & retain) << stride)
	k.mask = htonl(((k.mask | ^retain) << stride) | m[ind])
	k.off &^= 3
	return r.peditPackKey(s, k)
}

// peditPack8 is pack_key8, whose message has no closing parenthesis
// (W221).
func (r *runner) peditPack8(retain uint32, s *peditSel, k *peditKey) bool {
	m := [...]uint32{0x00FFFFFF, 0xFF00FFFF, 0xFFFF00FF, 0xFFFFFF00}
	if k.val > 0xFF || k.mask > 0xFF {
		r.errf("pack_key8 bad value (val %x mask %x\n", k.val, k.mask)
		return false
	}
	ind := k.off & 3
	stride := 8 * (3 - ind)
	k.val = htonl((k.val & retain) << stride)
	k.mask = htonl(((k.mask | ^retain) << stride) | m[ind])
	k.off &^= 3
	return r.peditPackKey(s, k)
}

// peditPackMac is pack_mac: two keys, each packed even when the first
// failed (ret |=).
func (r *runner) peditPackMac(s *peditSel, k *peditKey, mac []byte) bool {
	switch {
	case k.off&3 == 0:
		k.mask, k.val = 0, binary.BigEndian.Uint32(mac)
		ok := r.peditPack32(ru32, s, k)
		k.off += 4
		k.mask, k.val = 0, uint32(binary.BigEndian.Uint16(mac[4:]))
		return r.peditPack16(ru32, s, k) && ok
	case k.off&1 == 0:
		k.mask, k.val = 0, uint32(binary.BigEndian.Uint16(mac))
		ok := r.peditPack16(ru32, s, k)
		k.off += 4
		k.mask, k.val = 0, binary.BigEndian.Uint32(mac[2:])
		return r.peditPack32(ru32, s, k) && ok
	}
	r.errf("pack_mac: mac offsets must begin in 32bit or 16bit boundaries\n")
	return false
}

// peditPackIPv6 is pack_ipv6: four keys, stopping at the first failure.
func (r *runner) peditPackIPv6(s *peditSel, k *peditKey, ipv6 [4]uint32) bool {
	if k.off&3 != 0 {
		r.errf("pack_ipv6: IPv6 offsets must begin in 32bit boundaries\n")
		return false
	}
	for _, w := range ipv6 {
		k.mask, k.val = 0, htonl(w)
		if !r.peditPack32(ru32, s, k) {
			return false
		}
		k.off += 4
	}
	return true
}
