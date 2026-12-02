//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/m_tunnel_key.c parse_tunnel_key at iproute2 v7.2.0.

// tunnelKeyExplain is m_tunnel_key.c explain: it omits tos, ttl, index and
// CONTROL (W266).
func (r *runner) tunnelKeyExplain() {
	r.errf("%s", "Usage: tunnel_key unset\n"+
		"       tunnel_key set <TUNNEL_KEY>\n"+
		"Where TUNNEL_KEY is a combination of:\n"+
		"id <TUNNELID>\n"+
		"src_ip <IP> (mandatory)\n"+
		"dst_ip <IP> (mandatory)\n"+
		"dst_port <UDP_PORT>\n"+
		"geneve_opts | vxlan_opts | erspan_opts <OPTIONS>\n"+
		"csum | nocsum (default is \"csum\")\n"+
		"nofrag\n")
}

// tunnelKeyArgs is parse_tunnel_key's locals.
type tunnelKeyArgs struct {
	parm           xtcpnl.TcTunnelKey
	action         int32
	hasSrc, hasDst bool
	csum, nofrag   bool
}

// parseTunnelKey is parse_tunnel_key. The options nest opens before the
// first NEXT_ARG, so a bare `tunnel_key` is incomplete (W254); the keyword
// loop takes words by prefix in tc's order (`s` set, `d` dst_ip, `t` tos,
// `n` nocsum, `e` erspan_opts; nofrag by strcmp, W255) and each option is
// written as it is read. NO_CSUM is always sent, unset too (W263); no set
// or unset sends t_action 0 (W253); the control word comes before the
// index (W264), which is base 10 (W256).
func (r *runner) parseTunnelKey(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	if !matches(args[0], xtcpnl.TcActKindTunnelKey) {
		return nil, false, nil
	}
	a := tunnelKeyArgs{csum: true}
	tail := ops.begin(maxMsg, tcaID)
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	args, ok, err := r.tunnelKeyLoop(ops, &a, args)
	if err != nil || !ok {
		return nil, false, err
	}
	var noCsum byte
	if !a.csum {
		noCsum = 1
	}
	ops.put(maxMsg, xtcpnl.TcaTunnelKeyNoCsum, []byte{noCsum})
	if a.nofrag {
		ops.put(maxMsg, xtcpnl.TcaTunnelKeyNoFrag, nil)
	}
	if args, a.parm.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	if len(args) > 0 && matches(args[0], "index") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, good := getU32(args[0], 10)
		if !good {
			r.errf("tunnel_key: Illegal \"index\"\n")
			return nil, false, nil
		}
		a.parm.Index = i
		args = args[1:]
	}
	if a.action == xtcpnl.TcaTunnelKeyActSet && (!a.hasSrc || !a.hasDst) {
		r.errf("set needs tunnel_key parameters\n")
		r.tunnelKeyExplain()
		return nil, false, nil
	}
	a.parm.TAction = a.action
	ops.put(maxMsg, xtcpnl.TcaTunnelKeyParms, a.parm.Append(nil))
	ops.end(tail)
	return args, true, nil
}

// tunnelKeyLoop is parse_tunnel_key's keyword loop: rest starts at the
// first word it does not know. ok false is a return -1.
func (r *runner) tunnelKeyLoop(ops *fops, a *tunnelKeyArgs, args []string) (rest []string, ok bool, err error) {
	for len(args) > 0 {
		w := args[0]
		switch {
		case matches(w, "unset"), matches(w, "set"):
			if a.action != 0 {
				r.errf("unexpected \"%s\" - action already specified\n", w)
				r.tunnelKeyExplain()
				return nil, false, nil
			}
			a.action = xtcpnl.TcaTunnelKeyActSet
			if matches(w, "unset") {
				a.action = xtcpnl.TcaTunnelKeyActRelease
			}
		case matches(w, "src_ip"), matches(w, "dst_ip"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			src := matches(w, "src_ip")
			if err = r.tunnelKeyAddr(ops, args[0], src); err != nil {
				return nil, false, err
			}
			if src {
				a.hasSrc = true
			} else {
				a.hasDst = true
			}
		case matches(w, "help"):
			r.tunnelKeyExplain()
			return nil, false, exitCode(-1)
		case w == wordNofrag:
			a.nofrag = true
		default:
			var known bool
			if args, known, ok, err = r.tunnelKeyOpt(ops, a, args); err != nil || !ok {
				return nil, false, err
			}
			if !known {
				return args, true, nil
			}
		}
		args = args[1:]
	}
	return args, true, nil
}

// tunnelKeyOpt is the loop's arms from id on, in tc's order: known false
// is the loop's break, ok false a return -1 after its message.
func (r *runner) tunnelKeyOpt(ops *fops, a *tunnelKeyArgs, args []string) (rest []string, known, ok bool, err error) {
	w := args[0]
	var parse func(*fops, []string) bool
	var name string
	switch {
	case matches(w, "id"):
		name, parse = "id", func(o *fops, v []string) bool { return putBe32(o, v[0], 10, xtcpnl.TcaTunnelKeyEncKeyID) }
	case matches(w, "dst_port"):
		name, parse = "dst port", func(o *fops, v []string) bool { return putBe16(o, v[0], 10, xtcpnl.TcaTunnelKeyEncDstPort) }
	case matches(w, "geneve_opts"):
		name, parse = "geneve_opts", r.tunnelKeyGeneveOpts
	case matches(w, "vxlan_opts"):
		name, parse = "vxlan_opts", tunnelKeyVxlanOpt
	case matches(w, "erspan_opts"):
		name, parse = "erspan_opts", r.tunnelKeyErspanOpt
	case matches(w, wordTos):
		name, parse = wordTos, func(o *fops, v []string) bool { return putTosTTL(o, v[0], xtcpnl.TcaTunnelKeyEncTos) }
	case matches(w, wordTTL):
		name, parse = wordTTL, func(o *fops, v []string) bool { return putTosTTL(o, v[0], xtcpnl.TcaTunnelKeyEncTTL) }
	case matches(w, "csum"):
		a.csum = true
		return args, true, true, nil
	case matches(w, "nocsum"):
		a.csum = false
		return args, true, true, nil
	default:
		return args, false, true, nil
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, false, err
	}
	if !parse(ops, args) {
		r.errf("Illegal \"%s\"\n", name)
		return nil, true, false, nil
	}
	return args, true, true, nil
}

// tunnelKeyAddr is tunnel_key_parse_ip_addr: get_addr's exit(1) for a bad
// address, so "Illegal \"src_ip\"" can never print (W250), and the family
// picks the type: any, all and default are AF_UNSPEC's, 0 bytes of
// IPV6_* (W251); a v4 and a v6 address are both sent (W252).
func (r *runner) tunnelKeyAddr(ops *fops, arg string, src bool) error {
	p, err := r.getAddr(arg, unix.AF_UNSPEC)
	if err != nil {
		return err
	}
	t4, t6 := xtcpnl.TcaTunnelKeyEncIPv4Dst, xtcpnl.TcaTunnelKeyEncIPv6Dst
	if src {
		t4, t6 = xtcpnl.TcaTunnelKeyEncIPv4Src, xtcpnl.TcaTunnelKeyEncIPv6Src
	}
	t := t6
	if p.family == unix.AF_INET {
		t = t4
	}
	ops.put(maxMsg, t, append([]byte(nil), p.data[:p.byteLen()]...))
	return nil
}

// putBe16 is get_be16 then addattr16: false is get_be16's failure.
func putBe16(ops *fops, s string, base uint64, t uint16) bool {
	v, ok := getU16(s, base)
	if ok {
		ops.put(maxMsg, t, binary.BigEndian.AppendUint16(nil, v))
	}
	return ok
}

// putBe32 is get_be32 then addattr32.
func putBe32(ops *fops, s string, base uint64, t uint16) bool {
	v, ok := getU32(s, base)
	if ok {
		ops.put(maxMsg, t, binary.BigEndian.AppendUint32(nil, v))
	}
	return ok
}

// putU8 is get_u8 then addattr8.
func putU8(ops *fops, s string, base uint64, t uint16) bool {
	v, ok := getU8(s, base)
	if ok {
		ops.put(maxMsg, t, []byte{v})
	}
	return ok
}

// putTosTTL is tunnel_key_parse_tos_ttl: base 10, and on failure base 16,
// so `1a` is 26 and `010` is 10 (W257).
func putTosTTL(ops *fops, s string, t uint16) bool {
	v, ok := getU8(s, 10)
	if !ok {
		v, ok = getU8(s, 16)
	}
	if ok {
		ops.put(maxMsg, t, []byte{v})
	}
	return ok
}

// strtok is glibc strtok_r over one argv word: each token, the offset of
// the delimiter strtok_r writes a NUL over (-1 at the word's end), and
// where the next call starts. Leading delimiters are skipped, so empty
// fields merge and the fields after them shift (W258, W261).
func strtok(w string, from int, delim string) (tok string, at, nul, next int, ok bool) {
	s := from
	for s < len(w) && strings.IndexByte(delim, w[s]) >= 0 {
		s++
	}
	if s >= len(w) {
		return "", 0, -1, len(w), false
	}
	e := s
	for e < len(w) && strings.IndexByte(delim, w[e]) < 0 {
		e++
	}
	if e == len(w) {
		return w[s:e], s, -1, e, true
	}
	return w[s:e], s, e, e + 1, true
}

// tokNul is strtok_r's NUL at byte k of words[0], which tc never puts back
// and a later batch line can read (W265).
func (r *runner) tokNul(words []string, k int) {
	if k >= 0 {
		r.mem.nul(words, k)
	}
}

// tunnelKeyGeneveOpts is tunnel_key_parse_geneve_opts: ENC_OPTS, without
// NLA_F_NESTED, then a GENEVE nest per ','-token. An empty word sends an
// empty ENC_OPTS (W260).
func (r *runner) tunnelKeyGeneveOpts(ops *fops, words []string) bool {
	nest := ops.begin(maxMsg, xtcpnl.TcaTunnelKeyEncOpts)
	w := words[0]
	for i := 0; ; {
		tok, at, nul, next, ok := strtok(w, i, ",")
		if !ok {
			break
		}
		r.tokNul(words, nul)
		if !r.tunnelKeyGeneveOpt(ops, words, tok, at) {
			return false
		}
		i = next
	}
	ops.end(nest)
	return true
}

// tunnelKeyGeneveOpt is tunnel_key_parse_geneve_opt over the token at byte
// base of words[0]: CLASS (be16, base 16), TYPE (u8, base 16) and DATA,
// each a ':'-token. DATA is len/2 bytes of hex2mem (pairs from the
// start, whatever follows), so an odd last nibble
// is dropped unread and one character is 0 bytes (W259); a fourth field
// fails.
func (r *runner) tunnelKeyGeneveOpt(ops *fops, words []string, opt string, base int) bool {
	nest := ops.begin(maxMsg, xtcpnl.TcaTunnelKeyEncOptsGeneve)
	n := uint16(1)
	for i := 0; ; n++ {
		tok, _, nul, next, ok := strtok(opt, i, ":")
		if !ok {
			break
		}
		if nul >= 0 {
			r.tokNul(words, base+nul)
		}
		switch n {
		case xtcpnl.TcaTunnelKeyEncOptGeneveClass:
			ok = putBe16(ops, tok, 16, n)
		case xtcpnl.TcaTunnelKeyEncOptGeneveType:
			ok = putU8(ops, tok, 16, n)
		case xtcpnl.TcaTunnelKeyEncOptGeneveData:
			b := make([]byte, len(tok)/2)
			if ok = hex2mem(tok, b); ok {
				ops.put(maxMsg, n, b)
			}
		default:
			ok = false
		}
		if !ok {
			return false
		}
		i = next
	}
	ops.end(nest)
	return true
}

// tunnelKeyVxlanOpt is tunnel_key_parse_vxlan_opt: ENC_OPTS and VXLAN,
// both with NLA_F_NESTED, and GBP in base 0.
func tunnelKeyVxlanOpt(ops *fops, words []string) bool {
	encap := ops.begin(maxMsg, xtcpnl.TcaTunnelKeyEncOpts|unix.NLA_F_NESTED)
	nest := ops.begin(maxMsg, xtcpnl.TcaTunnelKeyEncOptsVxlan|unix.NLA_F_NESTED)
	v, ok := getU32(words[0], 0)
	if !ok {
		return false
	}
	ops.u32(maxMsg, xtcpnl.TcaTunnelKeyEncOptVxlanGbp, v)
	ops.end(nest)
	ops.end(encap)
	return true
}

// tunnelKeyErspanOpt is tunnel_key_parse_erspan_opt: VER, INDEX (be32),
// DIR and HWID, each a ':'-token in base 0 (W261); a fifth field fails.
func (r *runner) tunnelKeyErspanOpt(ops *fops, words []string) bool {
	encap := ops.begin(maxMsg, xtcpnl.TcaTunnelKeyEncOpts|unix.NLA_F_NESTED)
	nest := ops.begin(maxMsg, xtcpnl.TcaTunnelKeyEncOptsErspan|unix.NLA_F_NESTED)
	w := words[0]
	n := uint16(1)
	for i := 0; ; n++ {
		tok, _, nul, next, ok := strtok(w, i, ":")
		if !ok {
			break
		}
		r.tokNul(words, nul)
		switch n {
		case xtcpnl.TcaTunnelKeyEncOptErspanVer, xtcpnl.TcaTunnelKeyEncOptErspanDir, xtcpnl.TcaTunnelKeyEncOptErspanHwid:
			ok = putU8(ops, tok, 0, n)
		case xtcpnl.TcaTunnelKeyEncOptErspanIndex:
			ok = putBe32(ops, tok, 0, n)
		default:
			ok = false
		}
		if !ok {
			return false
		}
		i = next
	}
	ops.end(nest)
	ops.end(encap)
	return true
}
