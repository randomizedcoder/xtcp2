//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/m_ct.c parse_ct at iproute2 v7.2.0, with lib/inet_proto.c
// inet_proto_a2n for the helper's protocol.

// ctSprintBuf is SPRINT_BUF's size: the nat range parsers strncpy their
// argument into one of these, uninitialised, keeping 63 bytes.
const ctSprintBuf = 64

// ctLabelsSize is m_ct.c LABELS_SIZE.
const ctLabelsSize = 16

// ctHelperBuf is ct_parse_helper's `char f[32], p[32], name[32]`.
const ctHelperBuf = 32

// ctUsage is m_ct.c usage: its text, then exit(-1).
func (r *runner) ctUsage() error {
	r.errf("%s", "Usage: ct clear\n"+
		"\tct commit [force] [zone ZONE] [mark MASKED_MARK] [label MASKED_LABEL] [nat NAT_SPEC] [helper HELPER]\n"+
		"\tct [nat] [zone ZONE]\n"+
		"Where: ZONE is the conntrack zone table number\n"+
		"\tNAT_SPEC is {src|dst} addr addr1[-addr2] [port port1[-port2]]\n"+
		"\tHELPER is family-proto-name such as ipv4-tcp-ftp\n"+
		"\n")
	return exitCode(-1)
}

// parseCt is parse_ct: the options nest is opened first and each option's
// attributes are added as it is read; a word that is no option ends the
// loop, and only then the control word, so `index` after it is the next
// action's kind (W288). nat's words each need one after them (W276,
// W277). TCA_CT_ACTION and TCA_CT_PARMS close the nest.
func (r *runner) parseCt(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	var sel xtcpnl.TcGen
	var act uint16
	var err error
	nest := ops.begin(maxMsg, tcaID)
	if len(args) > 0 && matches(args[0], xtcpnl.TcActKindCt) {
		args = args[1:]
	}
loop:
	for len(args) > 0 {
		switch {
		case matches(args[0], "zone"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			v, good := getU16(args[0], 0) // ct_parse_u16 with no mask: no '/' split (W290)
			if !good {
				r.errf("ct: Illegal \"zone\"\n")
				return nil, false, nil
			}
			ops.put(maxMsg, xtcpnl.TcaCtZone, binary.LittleEndian.AppendUint16(nil, v))
		case matches(args[0], "nat"):
			var again, ok bool
			if args, again, ok, err = r.ctNat(ops, args, &act); err != nil || !ok {
				return nil, false, err
			}
			if again {
				continue // the word after nat, or after its address, is read again
			}
		case matches(args[0], "clear"):
			act |= xtcpnl.TcaCtActClear
		case matches(args[0], "commit"):
			act |= xtcpnl.TcaCtActCommit
		case matches(args[0], "force"):
			act |= xtcpnl.TcaCtActForce
		case matches(args[0], "index"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			i, good := getU32(args[0], 10)
			if !good {
				r.errf("ct: Illegal \"index\"\n")
				return nil, false, nil
			}
			sel.Index = i
		case matches(args[0], "mark"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if !r.ctMark(ops, args, xtcpnl.TcaCtMark, xtcpnl.TcaCtMarkMask) {
				r.errf("ct: Illegal \"mark\"\n")
				return nil, false, nil
			}
		case matches(args[0], "label"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if err = r.ctLabels(ops, args, ctLabelAttrs); err != nil {
				return nil, false, err
			}
		case matches(args[0], helpWord):
			return nil, false, r.ctUsage()
		case matches(args[0], "helper"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if !ctHelper(ops, args[0]) {
				r.errf("ct: Illegal \"helper\"\n")
				return nil, false, nil
			}
		default:
			break loop
		}
		args = args[1:] // NEXT_ARG_FWD
	}
	if msg := ctCheck(act); msg != "" {
		r.errf("%s", msg)
		return nil, false, nil
	}
	if args, sel.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	ops.put(maxMsg, xtcpnl.TcaCtAction, binary.LittleEndian.AppendUint16(nil, act))
	ops.put(maxMsg, xtcpnl.TcaCtParms, sel.Append(nil))
	ops.end(nest)
	return args, true, nil
}

// ctCheck is parse_ct's checks of the action bits after the loop, in
// tc's order: the message of the first that fails, or "".
func ctCheck(act uint16) string {
	const natDir = xtcpnl.TcaCtActNatSrc | xtcpnl.TcaCtActNatDst
	switch {
	case act&xtcpnl.TcaCtActClear != 0 && act&^xtcpnl.TcaCtActClear != 0:
		return "ct: clear can only be used alone\n"
	case act&xtcpnl.TcaCtActNatSrc != 0 && act&xtcpnl.TcaCtActNatDst != 0:
		return "ct: src and dst nat can't be used together\n"
	case act&xtcpnl.TcaCtActCommit != 0 && act&xtcpnl.TcaCtActNat != 0 && act&natDir == 0:
		return "ct: commit and nat must set src or dst\n"
	case act&xtcpnl.TcaCtActCommit == 0 && act&natDir != 0:
		return "ct: src or dst is only valid if commit is set\n"
	}
	return ""
}

// ctNat is parse_ct's nat arm, args at "nat": src or dst, else the word
// is read again (again); "addr" or usage's exit; the range; then a word
// must follow (W276), port's range if it is "port", else that word is
// read again. ok false is a -1, after its message.
func (r *runner) ctNat(ops *fops, args []string, act *uint16) (rest []string, again, ok bool, err error) {
	*act |= xtcpnl.TcaCtActNat
	if args, err = r.nextArg(args); err != nil {
		return nil, false, false, err
	}
	switch {
	case matches(args[0], wordSrc):
		*act |= xtcpnl.TcaCtActNatSrc
	case matches(args[0], wordDst):
		*act |= xtcpnl.TcaCtActNatDst
	default:
		return args, true, true, nil
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, false, err
	}
	if !matches(args[0], "addr") {
		return nil, false, false, r.ctUsage() // W278
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, false, err
	}
	if err = r.ctNatAddr(ops, args[0]); err != nil {
		return nil, false, false, err
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, false, err
	}
	if !matches(args[0], "port") {
		return args, true, true, nil
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, false, err
	}
	good, err := ctNatPort(ops, args[0])
	if err != nil {
		return nil, false, false, err
	}
	if !good {
		r.errf("ct: Illegal nat port range\n") // W282
		return nil, false, false, nil
	}
	return args, false, true, nil
}

// ctSprintCopy is the nat range parsers' strncpy(buffer, str, 63) into an
// uninitialised SPRINT_BUF: an argument of 63 bytes or more leaves the
// copy unterminated, and tc reads the stack past it (W280).
func ctSprintCopy(s string) error {
	if len(s) >= ctSprintBuf-1 {
		return fmt.Errorf("%w: ct nat argument of %d bytes: tc reads past its unterminated %d-byte copy (W280)",
			errNotImplemented, len(s), ctSprintBuf-1)
	}
	return nil
}

// ctNatAddr is ct_parse_nat_addr_range: addr1[-addr2], each by get_addr,
// whose exit(1) makes "ct: Illegal nat address range" unreachable; the
// second takes the first's family (W279). The family picks IPV4 or IPV6
// attributes, and any, all and default are 0 bytes of IPV6 (W281); with
// no addr2, MAX repeats MIN.
func (r *runner) ctNatAddr(ops *fops, s string) error {
	if err := ctSprintCopy(s); err != nil {
		return err
	}
	a1, a2, two := strings.Cut(s, "-")
	addr, err := r.getAddr(a1, unix.AF_UNSPEC)
	if err != nil {
		return err
	}
	minT, maxT := xtcpnl.TcaCtNatIPv6Min, xtcpnl.TcaCtNatIPv6Max
	if addr.family == unix.AF_INET {
		minT = xtcpnl.TcaCtNatIPv4Min
	}
	ops.put(maxMsg, minT, append([]byte(nil), addr.data[:addr.byteLen()]...))
	if two {
		if addr, err = r.getAddr(a2, addr.family); err != nil {
			return err
		}
	}
	if addr.family == unix.AF_INET {
		maxT = xtcpnl.TcaCtNatIPv4Max
	}
	ops.put(maxMsg, maxT, append([]byte(nil), addr.data[:addr.byteLen()]...))
	return nil
}

// ctNatPort is ct_parse_nat_port_range: port1[-port2], each get_be16 base
// 10, and MAX repeats MIN with no port2. Neither order nor emptiness is
// checked beyond get_u16's (W282).
func ctNatPort(ops *fops, s string) (bool, error) {
	if err := ctSprintCopy(s); err != nil {
		return false, err
	}
	p1, p2, two := strings.Cut(s, "-")
	port, good := getU16(p1, 10)
	if !good {
		return false, nil
	}
	ops.put(maxMsg, xtcpnl.TcaCtNatPortMin, binary.BigEndian.AppendUint16(nil, port))
	if two {
		if port, good = getU16(p2, 10); !good {
			return false, nil
		}
	}
	ops.put(maxMsg, xtcpnl.TcaCtNatPortMax, binary.BigEndian.AppendUint16(nil, port))
	return true, nil
}

// ctMark is ct_parse_mark (ct_parse_u32), and flower's ct_mark
// (flower_parse_u32): VALUE[/MASK], each get_u32 base 0, the mask all
// ones without one, sent as t and mt. The NUL written at the '/' is never
// put back (W291, W406).
func (r *runner) ctMark(ops *fops, args []string, t, mt uint16) bool {
	s := args[0]
	v, m, slash := strings.Cut(s, "/")
	if slash {
		r.mem.nul(args, len(v))
	}
	val, good := getU32(v, 0)
	if !good {
		return false
	}
	mask := ^uint32(0)
	if slash {
		if mask, good = getU32(m, 0); !good {
			return false
		}
	}
	ops.u32(maxMsg, t, val)
	ops.u32(maxMsg, mt, mask)
	return true
}

// ctLabelTypes is what differs between m_ct.c ct_parse_labels and f_flower.c
// flower_parse_ct_labels: the attributes, and the invarg messages' prefix.
type ctLabelTypes struct {
	labels, mask uint16
	prefix       string
}

// ctLabelAttrs is ct's.
var ctLabelAttrs = ctLabelTypes{xtcpnl.TcaCtLabels, xtcpnl.TcaCtLabelsMask, "ct: "}

// ctLabels is ct_parse_labels, and flower_parse_ct_labels with flower's
// attributes and no prefix: LABEL[/MASK] in hex. Either longer than 32
// is invarg naming the label and its length (W285); each sends its length
// halved, so an odd last digit is dropped and "0" sends nothing (W287);
// a bad digit is invarg with a doubled newline (W286). The mask is 16
// bytes of 0xff without one. The NUL written at the '/' is never put back
// (W291).
func (r *runner) ctLabels(ops *fops, args []string, at ctLabelTypes) error {
	s, mask, slash := strings.Cut(args[0], "/")
	if slash {
		r.mem.nul(args, len(s))
	}
	if len(s) > ctLabelsSize*2 || len(mask) > ctLabelsSize*2 {
		return r.invarg(strconv.Itoa(len(s))+" Max allowed size "+strconv.Itoa(ctLabelsSize*2), s)
	}
	labels := make([]byte, len(s)/2)
	if !hex2mem(s, labels) {
		return r.invarg(at.prefix+"labels must be a hex string\n", s)
	}
	ops.put(maxMsg, at.labels, labels)
	lmask := make([]byte, ctLabelsSize)
	if slash {
		lmask = lmask[:len(mask)/2]
		if !hex2mem(mask, lmask) {
			return r.invarg(at.prefix+"labels mask must be a hex string\n", mask)
		}
	} else {
		for i := range lmask {
			lmask[i] = 0xff
		}
	}
	ops.put(maxMsg, at.mask, lmask)
	return nil
}

// ctHelper is ct_parse_helper: under 32 bytes, sscanf's
// "%[^-]-%[^-]-%[^-]" keeping three non-empty fields, so a fourth is
// dropped (W283); the family ipv4 or ipv6; the protocol by
// inet_proto_a2n. FAMILY, PROTO and NAME are added in that order.
func ctHelper(ops *fops, s string) bool {
	if len(s) >= ctHelperBuf {
		return false
	}
	f, p, name, good := scanDash3(s)
	if !good {
		return false
	}
	var family uint8
	switch f {
	case "ipv4":
		family = unix.AF_INET
	case "ipv6":
		family = unix.AF_INET6
	default:
		return false
	}
	proto, good := inetProtoA2N(p)
	if !good {
		return false
	}
	ops.put(maxMsg, xtcpnl.TcaCtHelperFamily, []byte{family})
	ops.put(maxMsg, xtcpnl.TcaCtHelperProto, []byte{proto})
	ops.str(maxMsg, xtcpnl.TcaCtHelperName, name)
	return true
}

// scanDash3 is sscanf(s, "%[^-]-%[^-]-%[^-]", f, p, name) == 3: each
// %[^-] needs at least one byte.
func scanDash3(s string) (f, p, name string, ok bool) {
	field := func() (string, bool) {
		i := strings.IndexByte(s, '-')
		if i < 0 {
			i = len(s)
		}
		w := s[:i]
		s = s[i:]
		return w, w != ""
	}
	sep := func() bool {
		if s == "" || s[0] != '-' {
			return false
		}
		s = s[1:]
		return true
	}
	if f, ok = field(); !ok || !sep() {
		return "", "", "", false
	}
	if p, ok = field(); !ok || !sep() {
		return "", "", "", false
	}
	name, ok = field()
	return f, p, name, ok
}

// inetProtoA2N is inet_proto_a2n: get_u8 base 10 (so 0x6 is no number,
// W284), else getprotobyname of the workbench's /etc/protocols
// (render.ProtoByName). Its static cache holds the canonical name, which
// maps to the number it cached, so it changes no answer.
func inetProtoA2N(s string) (uint8, bool) {
	if v, ok := getU8(s, 10); ok {
		return v, true
	}
	return render.ProtoByName(s)
}
