package render

import (
	"encoding/binary"
	"fmt"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// MacsecKindCst is the macsec kind, whose print_opt is macsec_print_opt
// (ip/ipmacsec.c:1217-1316).
const MacsecKindCst = "macsec"

// macsecLinkBytes is the first eight bytes of an attribute's payload, as
// rta_getattr_* copies them; a payload shorter than its type, which the
// kernel never sends, reads as zeros past its end where ip would read past
// the attribute.
func macsecLinkBytes(v []byte) [8]byte {
	var b [8]byte
	copy(b[:], v)
	return b
}

// macsecLinkU8 is rta_getattr_u8.
func macsecLinkU8(v []byte) uint8 {
	return macsecLinkBytes(v)[0]
}

// macsecLinkData is macsec_print_opt over the decoded IFLA_INFO_DATA: sci,
// protect, cipher, icvlen, encodingsa, validate, offload, then the five
// flags and the window, each when present. The text and the JSON name
// three flags differently (send_sci/inc_sci, end_station/es,
// replay/replay_protect), and the window is print_int's %d of a u32, so
// one above INT_MAX prints negative (MS4, docs/netlink/upstream/
// iproute2-macsec.md).
func macsecLinkData(m *xtcpnl.MacsecLinkInfo) *KindData {
	k := &KindData{}
	if m == nil {
		return k
	}
	a := &m.Attr
	if v := a[xtcpnl.IflaMacsecSCI]; v != nil {
		// ntohll(rta_getattr_u64): the payload's bytes, most significant
		// first.
		b := macsecLinkBytes(v)
		s := fmt.Sprintf("%016x", binary.BigEndian.Uint64(b[:]))
		k.add("sci", "sci "+s+" ", s)
	}
	macsecLinkFlag(k, "protect", "protect", a[xtcpnl.IflaMacsecProtect])
	if v := a[xtcpnl.IflaMacsecCipherSuite]; v != nil {
		b := macsecLinkBytes(v)
		name := macsecCipherName(binary.LittleEndian.Uint64(b[:]))
		k.add("cipher_suite", "cipher "+name+" ", name)
	}
	if v := a[xtcpnl.IflaMacsecICVLen]; v != nil {
		n := macsecLinkU8(v)
		k.add("icv_len", fmt.Sprintf("icvlen %d ", n), uint64(n))
	}
	if v := a[xtcpnl.IflaMacsecEncodingSA]; v != nil {
		n := macsecLinkU8(v)
		k.add("encoding_sa", fmt.Sprintf("encodingsa %d ", n), uint64(n))
	}
	if v := a[xtcpnl.IflaMacsecValidation]; v != nil {
		name := macsecValidateName(macsecLinkU8(v))
		k.add("validation", "validate "+name+" ", name)
	}
	if v := a[xtcpnl.IflaMacsecOffload]; v != nil {
		name := macsecOffloadName(macsecLinkU8(v))
		k.add("offload", "offload "+name+" ", name)
	}
	macsecLinkFlag(k, "encrypt", "encrypt", a[xtcpnl.IflaMacsecEncrypt])
	macsecLinkFlag(k, "inc_sci", "send_sci", a[xtcpnl.IflaMacsecIncSCI])
	macsecLinkFlag(k, "es", "end_station", a[xtcpnl.IflaMacsecES])
	macsecLinkFlag(k, "scb", "scb", a[xtcpnl.IflaMacsecSCB])
	macsecLinkFlag(k, "replay_protect", "replay", a[xtcpnl.IflaMacsecReplayProtect])
	if v := a[xtcpnl.IflaMacsecWindow]; v != nil {
		b := macsecLinkBytes(v)
		w := cint.Int(binary.LittleEndian.Uint32(b[:4]))
		k.add("window", fmt.Sprintf("window %d ", w), int64(w))
	}
	return k
}

// macsecLinkFlag is print_flag (ip/ipmacsec.c:644-660): the description
// and on or off as text, a bool under -j, keyed by key, which differs from
// the text's desc for three flags.
func macsecLinkFlag(k *KindData, key, desc string, v []byte) {
	if v == nil {
		return
	}
	on := macsecLinkU8(v) != 0
	k.add(key, desc+" "+macsecOnOff(on)+" ", on)
}
