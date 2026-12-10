package xtcpnl

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

// TestMacsecLinkInfoData decodes and encodes the macsec IFLA_INFO_DATA
// (ip/ipmacsec.c macsec_parse_opt and macsec_print_opt). The decode keeps
// the first attribute of a type, as parse_rtattr does
// (lib/libnetlink.c:1549); the encode writes each attribute in order.
//
// go test ./pkg/xtcpnl/ -run TestMacsecLinkInfoData
func TestMacsecLinkInfoData(t *testing.T) {
	render := func(m *MacsecLinkInfo) string {
		if m == nil {
			return "nil"
		}
		f := make([]string, 0, len(m.Attr))
		for typ, v := range m.Attr {
			if v != nil {
				f = append(f, fmt.Sprintf("%d=%x", typ, v))
			}
		}
		return "{" + strings.Join(f, " ") + "}"
	}
	tests := []struct {
		description string
		nest        []byte
		expected    string
	}{
		{"positive: port and protect", cat(rtattr(IflaMacsecPort, []byte{0, 1}), rtattr(IflaMacsecProtect, []byte{1})),
			"{2=0001 8=01}"},
		{"negative: a nil nest is nil", nil, "nil"},
		{"boundary: an empty nest is no attribute", []byte{}, "{}"},
		{"boundary: IFLA_MACSEC_OFFLOAD, the last type kept", rtattr(IflaMacsecOffload, []byte{2}), "{15=02}"},
		{"corner: a type past IFLA_MACSEC_MAX is dropped", rtattr(IflaMacsecMax+1, []byte{1}), "{}"},
		{"corner: the first of a repeated type wins", cat(rtattr(IflaMacsecES, []byte{1}), rtattr(IflaMacsecES, []byte{0})),
			"{10=01}"},
		{"corner: an empty payload is present", rtattr(IflaMacsecSCB, nil), "{11=}"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := render(ParseMacsecLinkInfoData(tt.nest)); got != tt.expected {
				t.Errorf("got %s, expected %s", got, tt.expected)
			}
		})
	}

	enc := []struct {
		description string
		attrs       []MacsecLinkAttr
		expected    string
	}{
		{"positive: port 1 then a u8, in order",
			[]MacsecLinkAttr{{IflaMacsecPort, []byte{0, 1}}, {IflaMacsecEncrypt, []byte{1}}}, "0600020000010000" + "0500070001000000"},
		{"negative: none is a nil nest", nil, ""},
		{"boundary: an 8-byte SCI needs no pad", []MacsecLinkAttr{{IflaMacsecSCI, []byte{2, 0, 0, 0, 0, 0x10, 0, 1}}},
			"0c0001000200000000100001"},
		{"corner: an empty payload is the header alone", []MacsecLinkAttr{{IflaMacsecSCB, nil}}, "04000b00"},
	}
	for _, tt := range enc {
		t.Run(tt.description, func(t *testing.T) {
			b, err := EncodeMacsecInfoData(tt.attrs)
			if err != nil {
				t.Fatal(err)
			}
			if got := hex.EncodeToString(b); got != tt.expected {
				t.Errorf("got %s, expected %s", got, tt.expected)
			}
		})
	}
}
