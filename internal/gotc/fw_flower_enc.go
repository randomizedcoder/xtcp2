//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// f_flower.c's enc keys at iproute2 v7.2.0: the enc addresses, key id,
// port and tos/ttl (:2169-2228), the option wrappers
// flower_parse_enc_opts_{geneve,vxlan,erspan,gtp,pfcp} (:1256-1465) and
// their option parsers (:1012-1231), flower_parse_matching_flags (:222),
// and the chain's last links, action and cfm.
//
// The wrappers copy argv into two FLOWER_OPTS_MAX buffers. Where tc then
// writes past one, gotc refuses by name at that point, since tc aborts
// there (fortify, rc 134) or writes over its stack: W383 (geneve's bound
// is on the input, the default mask is longer), W384 (the others' `>`
// lets 4096 bytes and the NUL through), W385 (erspan's strchr(':') is
// NULL), W386 (erspan's default mask is built before any check) and W387
// (gtp's strlen of a NULL token).

// flowerOptsMax is FLOWER_OPTS_MAX, each option buffer's size.
const flowerOptsMax = 4096

// erspanMaskTail is what flower_parse_enc_opts_erspan appends to the key's
// version for its default mask (W392).
const erspanMaskTail = ":0xffffffff:0xff:0xff"

var (
	flowerEncDst = flowerAddrTypes{xtcpnl.TcaFlowerKeyEncIPv4Dst, xtcpnl.TcaFlowerKeyEncIPv4DstMsk,
		xtcpnl.TcaFlowerKeyEncIPv6Dst, xtcpnl.TcaFlowerKeyEncIPv6DstMsk}
	flowerEncSrc = flowerAddrTypes{xtcpnl.TcaFlowerKeyEncIPv4Src, xtcpnl.TcaFlowerKeyEncIPv4SrcMsk,
		xtcpnl.TcaFlowerKeyEncIPv6Src, xtcpnl.TcaFlowerKeyEncIPv6SrcMsk}
)

// flowerEncArm is the chain from enc_dst_ip to enc_ttl. The addresses are
// flower_parse_ip_addr with eth_type 0: either family, whatever the
// protocol.
func flowerEncArm(r *runner, m *fmod, st *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case matches(a, "enc_dst_ip"):
		return r.flowerVal(args, "enc_dst_ip", func(v []string) (bool, error) {
			return r.flowerParseIPAddr(m, v[0], 0, flowerEncDst)
		})
	case matches(a, "enc_src_ip"):
		return r.flowerVal(args, "enc_src_ip", func(v []string) (bool, error) {
			return r.flowerParseIPAddr(m, v[0], 0, flowerEncSrc)
		})
	case matches(a, "enc_key_id"):
		return r.flowerVal(args, "enc_key_id", func(v []string) (bool, error) {
			return putBe32(&m.ops, v[0], 10, xtcpnl.TcaFlowerKeyEncKeyID), nil
		})
	case matches(a, "enc_dst_port"):
		return r.flowerVal(args, "enc_dst_port", func(v []string) (bool, error) {
			return putBe16(&m.ops, v[0], 10, xtcpnl.TcaFlowerKeyEncUDPDstPort), nil
		})
	case matches(a, "enc_tos"):
		return r.flowerVal(args, "enc_tos", func(v []string) (bool, error) {
			return flowerTosTTL(&m.ops, v[0], xtcpnl.TcaFlowerKeyEncIPTos, xtcpnl.TcaFlowerKeyEncIPTosMask), nil
		})
	case matches(a, "enc_ttl"):
		return r.flowerVal(args, "enc_ttl", func(v []string) (bool, error) {
			return flowerTosTTL(&m.ops, v[0], xtcpnl.TcaFlowerKeyEncIPTTL, xtcpnl.TcaFlowerKeyEncIPTTLMask), nil
		})
	}
	return flowerEncOptsArm(r, m, st, args)
}

// flowerEncOptsArm is the chain from geneve_opts to cfm: geneve, vxlan and
// erspan by matches(), gtp, pfcp and enc_flags by strcmp, then action
// (matches()) and cfm (strcmp), which leave argv where their parser
// stopped.
func flowerEncOptsArm(r *runner, m *fmod, st *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case matches(a, "geneve_opts"):
		return r.flowerVal(args, "geneve_opts", func(v []string) (bool, error) {
			return r.flowerGeneve(m, v)
		})
	case matches(a, "vxlan_opts"):
		return r.flowerVal(args, "vxlan_opts", func(v []string) (bool, error) {
			return r.flowerVxlan(m, v)
		})
	case matches(a, "erspan_opts"):
		return r.flowerVal(args, "erspan_opts", func(v []string) (bool, error) {
			return r.flowerErspan(m, v)
		})
	case a == "gtp_opts":
		return r.flowerVal(args, "gtp_opts", func(v []string) (bool, error) {
			return r.flowerGtp(m, v)
		})
	case a == "pfcp_opts":
		return r.flowerVal(args, "pfcp_opts", func(v []string) (bool, error) {
			return r.flowerPfcp(m, v)
		})
	case a == "enc_flags":
		return r.flowerVal(args, "enc_flags", func(v []string) (bool, error) {
			return r.flowerParseFlags(v, true, &st.dstFlags, &st.dstFlagsMask), nil
		})
	case matches(a, wordAction):
		rest, err := r.flowerAction(m, args)
		return rest, true, err
	case a == "cfm":
		v, err := r.nextArg(args)
		if err != nil {
			return nil, true, err
		}
		rest, err := r.flowerCfm(m, st, v)
		return rest, true, err
	}
	return nil, false, nil
}

// flowerAction is the action arm: NEXT_ARG, parse_action into
// TCA_FLOWER_ACT, `Illegal "action"` on its failure; the words after the
// actions go back to the loop, so a key after them is an action kind
// (W339) and a second action is a second table (W347).
func (r *runner) flowerAction(m *fmod, args []string) ([]string, error) {
	v, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	rest, ok, err := r.parseAction(m, v, xtcpnl.TcaFlowerAct)
	if err != nil {
		return nil, err
	}
	if !ok {
		r.errf("Illegal \"action\"\n")
		return nil, errKindParse
	}
	return rest, nil
}

// flowerParseFlags is flower_parse_matching_flags: strtok "/" over the
// word, whose NULs stay (W406); each token, after an optional "no", is a
// flags_str name of the type by strcmp, which no clears and anything else
// sets in mtf, and always sets in mask, so repeats OR together (W352). An
// empty word or "/" has no tokens and is no change (W356).
func (r *runner) flowerParseFlags(v []string, enc bool, mtf, mask *uint32) bool {
	w := v[0]
	for i := 0; ; {
		tok, _, nul, next, ok := strtok(w, i, "/")
		if !ok {
			return true
		}
		r.tokNul(v, nul)
		name, no := strings.CutPrefix(tok, "no")
		f, found := flowerFlagByName(name, enc)
		if !found {
			return false
		}
		if no {
			*mtf &^= f
		} else {
			*mtf |= f
		}
		*mask |= f
		i = next
	}
}

// flowerFlagByName is flags_str's entry of the type with the name.
func flowerFlagByName(name string, enc bool) (uint32, bool) {
	for _, f := range flowerFlagsStr {
		if f.enc == enc && f.name == name {
			return f.flag, true
		}
	}
	return 0, false
}

// flowerOptsOverflow is a refusal by name of an option tc copies past its
// FLOWER_OPTS_MAX buffer.
func flowerOptsOverflow(kind, what, lead string) error {
	return fmt.Errorf("%w: flower %s %s overflows tc's %d-byte buffer (%s)",
		errNotImplemented, kind, what, flowerOptsMax, lead)
}

// flowerGeneve is flower_parse_enc_opts_geneve. strsep "," splits the
// argv word, and its NULs stay (W406). Each option's '/' is cut for the
// checks and put back after them: the key must be CLASS:TYPE:DATA, each
// part non-empty (flower_check_enc_opt_key), and without a mask the mask
// is "ffff:ff:" and an f for each DATA character. The key and mask
// strings are then parsed as tunnel_key's are, but with strsep, so an
// empty mask field is skipped and still counted. Neither nest has
// NLA_F_NESTED (W389).
//
// The bound tests are on the option, not on what is written (W383): a
// key option that ends exactly at byte 4096 writes its NUL past the
// buffer, and a default mask is 4 or more bytes longer than its option.
func (r *runner) flowerGeneve(m *fmod, v []string) (bool, error) {
	w := v[0]
	var keys, masks []string
	keyLen, maskLen, off := 0, 0, 0
	for _, tok := range strings.Split(w, ",") {
		if off+len(tok) < len(w) {
			r.mem.nul(v, off+len(tok))
		}
		key, mask, slash := strings.Cut(tok, "/")
		fail := func() (bool, error) {
			if slash {
				r.mem.nul(v, off+len(key))
			}
			return false, nil
		}
		if keyLen+len(key) > flowerOptsMax || !flowerCheckEncOptKey(key) {
			return fail()
		}
		if keyLen+len(key) == flowerOptsMax {
			return false, flowerOptsOverflow("geneve_opts", "key", "W383")
		}
		keys = append(keys, key)
		keyLen += len(key) + 1
		if !slash {
			if maskLen+len(key) > flowerOptsMax {
				return fail()
			}
			dataLen := len(key) - strings.LastIndexByte(key, ':') // strlen(rindex(token, ':'))
			if maskLen+7+dataLen >= flowerOptsMax {
				return false, flowerOptsOverflow("geneve_opts", "default mask", "W383")
			}
			masks = append(masks, "ffff:ff:"+strings.Repeat("f", dataLen-1))
			maskLen += 8 + dataLen
		} else {
			if maskLen+len(mask) > flowerOptsMax {
				return fail()
			}
			if maskLen+len(mask) == flowerOptsMax {
				return false, flowerOptsOverflow("geneve_opts", "mask", "W383")
			}
			masks = append(masks, mask)
			maskLen += len(mask) + 1
		}
		off += len(tok) + 1
	}
	if !r.flowerGeneveNest(&m.ops, xtcpnl.TcaFlowerKeyEncOpts, strings.Join(keys, ",")) {
		return false, nil
	}
	return r.flowerGeneveNest(&m.ops, xtcpnl.TcaFlowerKeyEncOptsMask, strings.Join(masks, ",")), nil
}

// flowerCheckEncOptKey is flower_check_enc_opt_key: exactly two colons,
// with something before, between and after them.
func flowerCheckEncOptKey(key string) bool {
	f := strings.Split(key, ":")
	return len(f) == 3 && f[0] != "" && f[1] != "" && f[2] != ""
}

// flowerGeneveNest is the ENC_OPTS or ENC_OPTS_MASK nest around
// flower_parse_geneve_opts: an option nest per strsep "," token.
func (r *runner) flowerGeneveNest(ops *fops, t uint16, s string) bool {
	nest := ops.begin(maxMsg, t)
	for _, opt := range strings.Split(s, ",") {
		if !r.flowerGeneveOpt(ops, opt) {
			return false
		}
	}
	ops.end(nest)
	return true
}

// flowerGeneveOpt is flower_parse_geneve_opt: CLASS (be16, base 16), TYPE
// (u8, base 16) and DATA (len/2 bytes of hex2mem, so an odd nibble is
// dropped, W388), strsep ':' fields of which an empty one is skipped; a
// fourth field, empty or not, is `Unknown "geneve_opts" type` (W390).
func (r *runner) flowerGeneveOpt(ops *fops, opt string) bool {
	nest := ops.begin(maxMsg, xtcpnl.TcaFlowerKeyEncOptsGeneve)
	for i, tok := range strings.Split(opt, ":") {
		n := uint16(i + 1)
		ok := true
		switch {
		case n > xtcpnl.TcaFlowerKeyEncOptGeneveData:
			r.errf("Unknown \"geneve_opts\" type\n")
			return false
		case tok == "":
		case n == xtcpnl.TcaFlowerKeyEncOptGeneveClass:
			ok = putBe16(ops, tok, 16, n)
		case n == xtcpnl.TcaFlowerKeyEncOptGeneveType:
			ok = putU8(ops, tok, 16, n)
		default:
			b := make([]byte, len(tok)/2)
			if ok = hex2mem(tok, b); ok {
				ops.put(maxMsg, n, b)
			}
		}
		if !ok {
			return false
		}
	}
	ops.end(nest)
	return true
}

// flowerOptsSplit is the vxlan, gtp and pfcp wrappers' first half: the
// '/' is NULed in argv and stays (W406); a mask over 4096 bytes or a key
// over 4096 bytes is -1, and one of exactly 4096 is copied with its NUL
// past the buffer (W384). With no '/', the mask is dflt.
func (r *runner) flowerOptsSplit(v []string, kind, dflt string) (key, mask string, ok bool, err error) {
	key, mask, slash := strings.Cut(v[0], "/")
	if slash {
		r.mem.nul(v, len(key))
		if len(mask) > flowerOptsMax {
			return "", "", false, nil
		}
		if len(mask) == flowerOptsMax {
			return "", "", false, flowerOptsOverflow(kind, "mask", "W384")
		}
	} else {
		mask = dflt
	}
	if len(key) > flowerOptsMax {
		return "", "", false, nil
	}
	if len(key) == flowerOptsMax {
		return "", "", false, flowerOptsOverflow(kind, "key", "W384")
	}
	return key, mask, true, nil
}

// flowerVxlan is flower_parse_enc_opts_vxlan: ENC_OPTS and the mask, each
// with NLA_F_NESTED around a VXLAN nest (NLA_F_NESTED) of GBP, get_u32
// base 0, unchecked against the kernel's 0x0048ffff (W394). The mask
// defaults to 0xffffffff.
func (r *runner) flowerVxlan(m *fmod, v []string) (bool, error) {
	key, mask, ok, err := r.flowerOptsSplit(v, "vxlan_opts", "0xffffffff")
	if !ok || err != nil {
		return false, err
	}
	for _, p := range []struct {
		t uint16
		s string
	}{{xtcpnl.TcaFlowerKeyEncOpts, key}, {xtcpnl.TcaFlowerKeyEncOptsMask, mask}} {
		encap := m.ops.begin(maxMsg, p.t|nlaFNested)
		nest := m.ops.begin(maxMsg, xtcpnl.TcaFlowerKeyEncOptsVxlan|nlaFNested)
		gbp, ok := getU32(p.s, 0)
		if !ok {
			return false, nil
		}
		m.ops.u32(maxMsg, xtcpnl.TcaFlowerKeyEncOptVxlanGbp, gbp)
		m.ops.end(nest)
		m.ops.end(encap)
	}
	return true, nil
}

// flowerErspan is flower_parse_enc_opts_erspan. With a '/', as vxlan's.
// Without one, the default mask is the key up to its first ':' and
// erspanMaskTail, built before any length check: no ':' is tc's memcpy of
// NULL minus the word (W385), and a ':' at byte 4075 or later runs it past
// the mask buffer (W386).
func (r *runner) flowerErspan(m *fmod, v []string) (bool, error) {
	w := v[0]
	dflt := ""
	if !strings.Contains(w, "/") {
		idx := strings.IndexByte(w, ':')
		if idx < 0 {
			return false, fmt.Errorf("%w: flower erspan_opts %q has no ':' (tc's memcpy length is NULL minus the word, W385)",
				errNotImplemented, w)
		}
		if idx+len(erspanMaskTail)+1 > flowerOptsMax {
			return false, flowerOptsOverflow("erspan_opts", "default mask", "W386")
		}
		dflt = w[:idx] + erspanMaskTail
	}
	key, mask, ok, err := r.flowerOptsSplit(v, "erspan_opts", dflt)
	if !ok || err != nil {
		return false, err
	}
	return r.flowerOptPair(&m.ops, key, mask, flowerErspanOpt)
}

// flowerOptParser is an option parser over its key or mask copy: false
// is -1, an error a refusal by name.
type flowerOptParser func(r *runner, ops *fops, s string) (bool, error)

// flowerOptPair is the erspan, gtp and pfcp wrappers' second half: an
// ENC_OPTS nest (NLA_F_NESTED) around the key's option, then an
// ENC_OPTS_MASK nest around the mask's. Both are parsed from copies, so
// their strsep NULs never reach argv.
func (r *runner) flowerOptPair(ops *fops, key, mask string, parse flowerOptParser) (bool, error) {
	for _, p := range []struct {
		t uint16
		s string
	}{{xtcpnl.TcaFlowerKeyEncOpts, key}, {xtcpnl.TcaFlowerKeyEncOptsMask, mask}} {
		encap := ops.begin(maxMsg, p.t|nlaFNested)
		if ok, err := parse(r, ops, p.s); !ok || err != nil {
			return false, err
		}
		ops.end(encap)
	}
	return true, nil
}

// flowerErspanOpt is flower_parse_erspan_opt: an ERSPAN nest (NLA_F_NESTED) of VER, INDEX (be32), DIR and HWID, each
// base 0 and unchecked (W393), an empty field skipped; a fifth field is
// `Unknown "geneve_opts" type` (W391).
func flowerErspanOpt(r *runner, ops *fops, s string) (bool, error) {
	nest := ops.begin(maxMsg, xtcpnl.TcaFlowerKeyEncOptsErspan|nlaFNested)
	for i, tok := range strings.Split(s, ":") {
		n := uint16(i + 1)
		ok := true
		switch {
		case n > xtcpnl.TcaFlowerKeyEncOptErspanHwid:
			r.errf("Unknown \"geneve_opts\" type\n")
			return false, nil
		case tok == "":
		case n == xtcpnl.TcaFlowerKeyEncOptErspanIndex:
			ok = putBe32(ops, tok, 0, n)
		default:
			ok = putU8(ops, tok, 0, n)
		}
		if !ok {
			return false, nil
		}
	}
	ops.end(nest)
	return true, nil
}

// flowerGtp is flower_parse_enc_opts_gtp, the mask "ff:ff" by default.
func (r *runner) flowerGtp(m *fmod, v []string) (bool, error) {
	key, mask, ok, err := r.flowerOptsSplit(v, "gtp_opts", "ff:ff")
	if !ok || err != nil {
		return false, err
	}
	return r.flowerOptPair(&m.ops, key, mask, flowerGtpOpt)
}

// flowerGtpOpt is flower_parse_gtp_opt: a GTP nest (NLA_F_NESTED) of
// PDU_TYPE and QFI, base 16 and unchecked (W396), an empty field skipped,
// a third dropped unread (W387). The loop takes exactly two strsep
// tokens, so an option with no ':' is strlen(NULL) for QFI, which
// segfaults: refused by name once the PDU type has parsed.
func flowerGtpOpt(r *runner, ops *fops, s string) (bool, error) {
	nest := ops.begin(maxMsg, xtcpnl.TcaFlowerKeyEncOptsGtp|nlaFNested)
	f := strings.Split(s, ":")
	for n := xtcpnl.TcaFlowerKeyEncOptGtpPduType; n <= xtcpnl.TcaFlowerKeyEncOptGtpQfi; n++ {
		if int(n) > len(f) {
			return false, fmt.Errorf("%w: flower gtp_opts %q has no QFI (tc's strlen(NULL) segfaults, W387)",
				errNotImplemented, s)
		}
		if tok := f[n-1]; tok != "" && !putU8(ops, tok, 16, n) {
			return false, nil
		}
	}
	ops.end(nest)
	return true, nil
}

// flowerPfcp is flower_parse_enc_opts_pfcp, the mask
// "ff:ffffffffffffffff" by default.
func (r *runner) flowerPfcp(m *fmod, v []string) (bool, error) {
	key, mask, ok, err := r.flowerOptsSplit(v, "pfcp_opts", "ff:ffffffffffffffff")
	if !ok || err != nil {
		return false, err
	}
	return r.flowerOptPair(&m.ops, key, mask, flowerPfcpOpt)
}

// flowerPfcpOpt is flower_parse_pfcp_opt: a PFCP nest (NLA_F_NESTED) of
// TYPE (u8) and SEID (be64), both base 16, an empty field skipped; a third
// field is `Unknown "pfcp_opts" type`.
//
// get_u64 refuses ULLONG_MAX when errno is ERANGE, and nothing resets
// errno, so after a batch line that left ERANGE an all-ones SEID (the
// default mask's) is -1 (W397). Which earlier calls leave ERANGE gotc
// does not track: an all-ones SEID after a failed batch line is refused by
// name.
func flowerPfcpOpt(r *runner, ops *fops, s string) (bool, error) {
	nest := ops.begin(maxMsg, xtcpnl.TcaFlowerKeyEncOptsPfcp|nlaFNested)
	for i, tok := range strings.Split(s, ":") {
		n := uint16(i + 1)
		switch {
		case n > xtcpnl.TcaFlowerKeyEncOptPfcpSeid:
			r.errf("Unknown \"pfcp_opts\" type\n")
			return false, nil
		case tok == "":
		case n == xtcpnl.TcaFlowerKeyEncOptPfcpType:
			if !putU8(ops, tok, 16, n) {
				return false, nil
			}
		default:
			seid, ok := getU64(tok, 16)
			if !ok {
				return false, nil
			}
			if seid == math.MaxUint64 && r.batchFailed {
				return false, fmt.Errorf("%w: flower pfcp_opts SEID %q after a failed batch line (tc's get_u64 reads a stale errno, W397)",
					errNotImplemented, tok)
			}
			ops.put(maxMsg, n, binary.BigEndian.AppendUint64(nil, seid))
		}
	}
	ops.end(nest)
	return true, nil
}
