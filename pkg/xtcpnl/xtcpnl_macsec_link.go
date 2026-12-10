package xtcpnl

// The macsec IFLA_INFO_DATA (include/uapi/linux/if_link.h,
// drivers/net/macsec.c macsec_fill_info), which `ip link add ... type
// macsec` writes and `ip -d link show` prints (ip/ipmacsec.c,
// macsec_parse_opt and macsec_print_opt).

const macsecKindCst = "macsec"

// IFLA_MACSEC_*. Type 14 is the pad before the u64s.
const (
	IflaMacsecSCI           uint16 = 1  // u64, network order
	IflaMacsecPort          uint16 = 2  // be16
	IflaMacsecICVLen        uint16 = 3  // u8
	IflaMacsecCipherSuite   uint16 = 4  // u64
	IflaMacsecWindow        uint16 = 5  // u32
	IflaMacsecEncodingSA    uint16 = 6  // u8
	IflaMacsecEncrypt       uint16 = 7  // u8
	IflaMacsecProtect       uint16 = 8  // u8
	IflaMacsecIncSCI        uint16 = 9  // u8
	IflaMacsecES            uint16 = 10 // u8
	IflaMacsecSCB           uint16 = 11 // u8
	IflaMacsecReplayProtect uint16 = 12 // u8
	IflaMacsecValidation    uint16 = 13 // u8
	IflaMacsecOffload       uint16 = 15 // u8
	// IflaMacsecMax is IFLA_MACSEC_MAX, the table parse_rtattr_nested
	// fills for macsec_print_opt.
	IflaMacsecMax uint16 = 15
)

// MacsecLinkInfo is IFLA_INFO_DATA decoded for macsec: each attribute's
// payload by type, the first of a type, as parse_rtattr keeps it
// (lib/libnetlink.c:1549). Attr[t] is nil when type t is absent and
// non-nil, perhaps empty, when present.
type MacsecLinkInfo struct {
	Attr [IflaMacsecMax + 1][]byte
}

// ParseMacsecLinkInfoData decodes IFLA_INFO_DATA for macsec. nil for a nil
// nest. Tolerant as ParseOvpnInfoData is.
func ParseMacsecLinkInfoData(nest []byte) *MacsecLinkInfo {
	if nest == nil {
		return nil
	}
	m := &MacsecLinkInfo{}
	walkNestTolerant(nest, func(atype uint16, val []byte) {
		if atype <= IflaMacsecMax && m.Attr[atype] == nil {
			m.Attr[atype] = append([]byte{}, val...)
		}
	})
	return m
}

// MacsecLinkAttr is one attribute macsec_parse_opt appends to the nest:
// its type and payload, in the order the parser wrote it.
type MacsecLinkAttr struct {
	Type  uint16
	Value []byte
}

// EncodeMacsecInfoData is macsec_parse_opt's IFLA_INFO_DATA: each
// attribute in order, as its addattr calls append them. nil for none.
func EncodeMacsecInfoData(attrs []MacsecLinkAttr) ([]byte, error) {
	if len(attrs) == 0 {
		return nil, nil
	}
	var raw [linkWriteBufCst]byte
	ab := NewAttrBuilder(raw[:])
	for _, a := range attrs {
		if err := ab.PutBytes(a.Type, a.Value); err != nil {
			return nil, err
		}
	}
	return append([]byte(nil), ab.Bytes()...), nil
}
