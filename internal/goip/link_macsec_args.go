//go:build goip_write

package goip

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// This file is macsec_parse_opt (ip/ipmacsec.c:1343-1533, iproute2
// v7.2.0, unchanged at v7.3.0): the argv after `type macsec`, turned into
// IFLA_MACSEC_* attributes in the order its addattr calls append them,
// which xtcpnl.EncodeMacsecInfoData writes.
//
// First get_sci_portaddr, port alone enough and all of it optional; then
// each keyword by strcmp. The on/off and one-of values and the final
// checks return -1, status 1; invarg, duparg, duparg2 and NEXT_ARG's
// incomplete_command exit(-1), 255. The cipher, the ICV length, the window
// and replay, and the encoding SA are held until the loop ends and
// appended last.

const kindMacsecCst = "macsec"

// macsecLinkUsageCst is usage(), which an unknown word prints after its
// line (ip/ipmacsec.c:1325-1341).
const macsecLinkUsageCst = "Usage: ... macsec [ [ address <lladdr> ] port { 1..2^16-1 } | sci <u64> ]\n" +
	"                  [ cipher { default | gcm-aes-128 | gcm-aes-256 | gcm-aes-xpn-128 | gcm-aes-xpn-256 } ]\n" +
	"                  [ icvlen { 8..16 } ]\n" +
	"                  [ encrypt { on | off } ]\n" +
	"                  [ send_sci { on | off } ]\n" +
	"                  [ end_station { on | off } ]\n" +
	"                  [ scb { on | off } ]\n" +
	"                  [ protect { on | off } ]\n" +
	"                  [ replay { on | off} window { 0..2^32-1 } ]\n" +
	"                  [ validate { strict | check | disabled } ]\n" +
	"                  [ encodingsa { 0..3 } ]\n" +
	"                  [ offload { mac | phy | off } ]"

// The ICV length's range, MACSEC_MIN_ICV_LEN and MACSEC_STD_ICV_LEN.
const (
	macsecMinICVLenCst = 8
	macsecStdICVLenCst = 16
)

// macsecCipherWords are the cipher's strcmp values, each name in either
// case.
var macsecCipherWords = map[string]uint64{
	addrDefaultGroupCst: xtcpnl.MacsecCipherDefault,
	"gcm-aes-128":       xtcpnl.MacsecCipherGCMAES128,
	"GCM-AES-128":       xtcpnl.MacsecCipherGCMAES128,
	"gcm-aes-256":       xtcpnl.MacsecCipherGCMAES256,
	"GCM-AES-256":       xtcpnl.MacsecCipherGCMAES256,
	"gcm-aes-xpn-128":   xtcpnl.MacsecCipherGCMAESXPN128,
	"GCM-AES-XPN-128":   xtcpnl.MacsecCipherGCMAESXPN128,
	"gcm-aes-xpn-256":   xtcpnl.MacsecCipherGCMAESXPN256,
	"GCM-AES-XPN-256":   xtcpnl.MacsecCipherGCMAESXPN256,
}

// macsecValidateNames is validate_str, in enum macsec_validation_type's
// order.
var macsecValidateNames = []string{"disabled", "check", "strict"}

// macsecFlagAttrs are the on/off words addattr8 appends at once.
var macsecFlagAttrs = map[string]uint16{
	"encrypt":     xtcpnl.IflaMacsecEncrypt,
	"send_sci":    xtcpnl.IflaMacsecIncSCI,
	"end_station": xtcpnl.IflaMacsecES,
	"scb":         xtcpnl.IflaMacsecSCB,
	"protect":     xtcpnl.IflaMacsecProtect,
}

// macsecLinkOpts is macsec_parse_opt's locals: what the loop holds back.
type macsecLinkOpts struct {
	attrs        []xtcpnl.MacsecLinkAttr
	cipher       uint64
	icvLen       uint8
	encodingSA   uint8
	window       uint32
	windowSet    bool
	replay       int // -1 unset, else 0 or 1
	es, scb, sci bool
}

// macsecLinkData is macsec_parse_opt for `type macsec`'s words.
func macsecLinkData(errOut io.Writer, rest []string) ([]byte, error) {
	attrs, err := parseMacsecLinkArgs(errOut, rest)
	if err != nil {
		return nil, err
	}
	return xtcpnl.EncodeMacsecInfoData(attrs)
}

// parseMacsecLinkArgs is macsec_parse_opt: the attributes in wire order.
// errOut takes parse_one_of's prefix warning for offload.
func parseMacsecLinkArgs(errOut io.Writer, args []string) ([]xtcpnl.MacsecLinkAttr, error) {
	o := macsecLinkOpts{encodingSA: macsecUnsetCst, replay: -1}
	sciAttr, rest, err := macsecLinkSci(args)
	if err != nil {
		return nil, err
	}
	if sciAttr != nil {
		o.attrs = append(o.attrs, *sciAttr)
	}
	for i := 0; i < len(rest); i++ {
		if i, err = o.word(errOut, rest, i); err != nil {
			return nil, err
		}
	}
	return o.finish()
}

// word is one pass of macsec_parse_opt's loop over rest[i], the index of
// its last word read.
func (o *macsecLinkOpts) word(errOut io.Writer, rest []string, i int) (int, error) {
	key := rest[i]
	if attr, ok := macsecFlagAttrs[key]; ok {
		return o.flag(rest, i, attr)
	}
	switch key {
	case "cipher", "icvlen", routeWindowKeywordCst:
		return o.held(rest, i)
	case "replay":
		i, err := macsecLinkNext(rest, i)
		if err != nil {
			return i, err
		}
		on, err := parseOnOff(key, rest[i])
		if err != nil {
			return i, err
		}
		o.replay = 0
		if on {
			o.replay = 1
		}
		return i, nil
	case "validate":
		i, err := macsecLinkNext(rest, i)
		if err != nil {
			return i, err
		}
		// parse_one_of_deprecated: matches, with no warning.
		for n, name := range macsecValidateNames {
			if matchesPrefix(rest[i], name) {
				o.put8(xtcpnl.IflaMacsecValidation, uint8(n))
				return i, nil
			}
		}
		return i, fmt.Errorf("%w: Error: argument of \"validate\" must be one of \"disabled\", \"check\", \"strict\", not %q",
			ErrInvalidArgument, rest[i])
	case "encodingsa":
		if o.encodingSA != macsecUnsetCst {
			return i, linkUsage(duparg2Err(key, key))
		}
		i, err := macsecLinkNext(rest, i)
		if err != nil {
			return i, err
		}
		an, ok := getU8(rest[i], 0)
		if !ok || an > 3 {
			return i, linkUsage(invargErr("expected an { 0..3 }", rest[i]))
		}
		o.encodingSA = an
		return i, nil
	case macsecOffloadCst:
		i, err := macsecLinkNext(rest, i)
		if err != nil {
			return i, err
		}
		n, err := parseOneOfWarn(errOut, key, rest[i], macsecOffloadNames)
		if err != nil {
			return i, err
		}
		o.put8(xtcpnl.IflaMacsecOffload, uint8(n))
		return i, nil
	}
	return i, fmt.Errorf("%w: macsec: unknown command %q?\n%s", ErrInvalidArgument, key, macsecLinkUsageCst)
}

// held is the words whose values wait for the loop's end: cipher,
// icvlen and window.
func (o *macsecLinkOpts) held(rest []string, i int) (int, error) {
	key := rest[i]
	i, err := macsecLinkNext(rest, i)
	if err != nil {
		return i, err
	}
	v := rest[i]
	switch key {
	case "cipher":
		if o.cipher != 0 {
			return i, linkUsage(dupargErr(key, v))
		}
		id, ok := macsecCipherWords[v]
		if !ok {
			return i, linkUsage(invargErr("expected: default, gcm-aes-128, gcm-aes-256, gcm-aes-xpn-128 or gcm-aes-xpn-256", v))
		}
		o.cipher = id
	case "icvlen":
		if o.icvLen != 0 {
			return i, linkUsage(dupargErr(key, v))
		}
		// get_icvlen (ip/ipmacsec.c:150-161).
		n, ok := getU8(v, 10)
		if !ok {
			return i, linkUsage(invargErr("expected ICV length", v))
		}
		if n < macsecMinICVLenCst || n > macsecStdICVLenCst {
			return i, linkUsage(invargErr("ICV length must be in the range {8..16}", v))
		}
		o.icvLen = n
	default:
		// window: get_u32 base 0.
		n, ok := getU32(v, 0)
		if !ok {
			return i, linkUsage(invargErr("expected replay window size", v))
		}
		o.window, o.windowSet = n, true
	}
	return i, nil
}

// flag is an on/off word that addattr8 appends at once; send_sci,
// end_station and scb are kept for check_txsc_flags too.
func (o *macsecLinkOpts) flag(rest []string, i int, attr uint16) (int, error) {
	key := rest[i]
	i, err := macsecLinkNext(rest, i)
	if err != nil {
		return i, err
	}
	on, err := parseOnOff(key, rest[i])
	if err != nil {
		return i, err
	}
	switch attr {
	case xtcpnl.IflaMacsecIncSCI:
		o.sci = on
	case xtcpnl.IflaMacsecES:
		o.es = on
	case xtcpnl.IflaMacsecSCB:
		o.scb = on
	}
	var v uint8
	if on {
		v = 1
	}
	o.put8(attr, v)
	return i, nil
}

func (o *macsecLinkOpts) put8(attr uint16, v uint8) {
	o.attrs = append(o.attrs, xtcpnl.MacsecLinkAttr{Type: attr, Value: []byte{v}})
}

// finish is macsec_parse_opt after its loop: check_txsc_flags, the
// window's two checks, then the held attributes: the cipher's u64 and
// ICV length when given, the window (only with replay on, so `replay off
// window N` drops it) and replay when replay was given, and the
// encoding SA.
func (o *macsecLinkOpts) finish() ([]xtcpnl.MacsecLinkAttr, error) {
	if o.sci && (o.es || o.scb) || o.es && o.scb {
		return nil, fmt.Errorf("%w: invalid combination of send_sci/end_station/scb", ErrInvalidArgument)
	}
	switch {
	case o.windowSet && o.replay == -1:
		return nil, &ipDiagnostic{
			message: fmt.Sprintf("replay window set, but replay protection not enabled. "+
				"did you mean 'replay on window %d'?", o.window),
			cause: ErrInvalidArgument,
		}
	case !o.windowSet && o.replay == 1:
		return nil, fmt.Errorf("%w: replay protection enabled, but no window set. "+
			"did you mean 'replay on window VALUE'?", ErrInvalidArgument)
	}
	if o.cipher != 0 {
		o.attrs = append(o.attrs, xtcpnl.MacsecLinkAttr{Type: xtcpnl.IflaMacsecCipherSuite,
			Value: binary.LittleEndian.AppendUint64(nil, o.cipher)})
	}
	if o.icvLen != 0 {
		o.put8(xtcpnl.IflaMacsecICVLen, o.icvLen)
	}
	if o.replay != -1 {
		if o.replay == 1 {
			o.attrs = append(o.attrs, xtcpnl.MacsecLinkAttr{Type: xtcpnl.IflaMacsecWindow,
				Value: binary.LittleEndian.AppendUint32(nil, o.window)})
		}
		o.put8(xtcpnl.IflaMacsecReplayProtect, uint8(o.replay))
	}
	if o.encodingSA != macsecUnsetCst {
		o.put8(xtcpnl.IflaMacsecEncodingSA, o.encodingSA)
	}
	return o.attrs, nil
}

// macsecLinkNext is NEXT_ARG in the link's parse_opt: incomplete_command
// exits -1, 255.
func macsecLinkNext(args []string, i int) (int, error) {
	i, err := nextArg(args, i)
	if err != nil {
		return i, linkUsage(err)
	}
	return i, nil
}

// macsecLinkSci is get_sci_portaddr(port_only, optional) and the
// attribute macsec_parse_opt makes of it: sci, port and address read
// until an SCI or a port completes it, or a word that is none of them;
// then a non-zero SCI (sci's, or make_sci's of an address and a port) as
// IFLA_MACSEC_SCI, else the port as IFLA_MACSEC_PORT. An address with no
// port is refused. nil when none of the three was given.
func macsecLinkSci(args []string) (*xtcpnl.MacsecLinkAttr, []string, error) {
	var sci [8]byte
	var addr [macsecAddrLenCst]byte
	var port uint16
	var addrWord string
	var s, p, a bool
	i := 0
loop:
	for ; i < len(args) && !s && !p; i++ {
		var err error
		switch args[i] {
		case "sci":
			// p cannot be set here: a port alone completes it.
			if a {
				return nil, nil, macsecInvarg(invargErr("expected port", args[i]))
			}
			i, err = macsecSciValue(args, i, &sci)
			s = true
		case fouPortCst:
			i, err = macsecPortValue(args, i, &port)
			p = true
		case tcpmAddressCst:
			if i, err = macsecAddrValue(args, i, &addr); err == nil {
				addrWord, a = args[i], true
			}
		default:
			break loop
		}
		if err != nil {
			return nil, nil, err
		}
	}
	if a && !p {
		return nil, nil, &ipDiagnostic{
			message: fmt.Sprintf(`Error: argument "%s" is wrong: expected port after address`, addrWord),
			cause:   macsecInvarg(exitsMinusOne(ErrInvalidArgument)),
		}
	}
	return macsecLinkSciAttr(sci, addr, port, s, p, a), args[i:], nil
}

// macsecLinkSciAttr is the attribute macsec_parse_opt makes of what
// get_sci_portaddr read.
func macsecLinkSciAttr(sci [8]byte, addr [macsecAddrLenCst]byte, port uint16, s, p, a bool) *xtcpnl.MacsecLinkAttr {
	if !s && !p && !a {
		return nil
	}
	if p && a {
		copy(sci[:], addr[:])
		binary.BigEndian.PutUint16(sci[macsecAddrLenCst:], port)
	}
	if sci != [8]byte{} {
		return &xtcpnl.MacsecLinkAttr{Type: xtcpnl.IflaMacsecSCI, Value: sci[:]}
	}
	return &xtcpnl.MacsecLinkAttr{Type: xtcpnl.IflaMacsecPort, Value: binary.BigEndian.AppendUint16(nil, port)}
}
