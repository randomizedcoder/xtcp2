package render

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// TestMacsecLinkData renders macsec_print_opt (ip/ipmacsec.c:1217-1316)
// over decoded IFLA_INFO_DATA nests, text and -j. The kernel's full nest
// for `ip link add link d0 ms0 type macsec port 1` is the
// macsec/link-add row's; the rest are edges no capture holds.
//
// go test ./internal/goip/render/ -run TestMacsecLinkData
func TestMacsecLinkData(t *testing.T) {
	sci := nla(xtcpnl.IflaMacsecSCI, []byte{2, 0, 0, 0, 0, 0x10, 0, 1})
	cipher := func(id uint64) []byte {
		return nla(xtcpnl.IflaMacsecCipherSuite, binary.LittleEndian.AppendUint64(nil, id))
	}
	full := bytes.Join([][]byte{
		sci, cipher(xtcpnl.MacsecCipherGCMAES128),
		nlaU8(xtcpnl.IflaMacsecICVLen, 16), nlaU8(xtcpnl.IflaMacsecEncodingSA, 0),
		nlaU8(xtcpnl.IflaMacsecEncrypt, 0), nlaU8(xtcpnl.IflaMacsecProtect, 1),
		nlaU8(xtcpnl.IflaMacsecIncSCI, 1), nlaU8(xtcpnl.IflaMacsecES, 0), nlaU8(xtcpnl.IflaMacsecSCB, 0),
		nlaU8(xtcpnl.IflaMacsecReplayProtect, 0), nlaU8(xtcpnl.IflaMacsecValidation, 2),
		nlaU8(xtcpnl.IflaMacsecOffload, 0),
	}, nil)
	tests := []struct {
		description string
		nest        []byte
		expected    string // the text, its trailing space, "| " and the JSON
	}{
		{"positive: the kernel's nest for port 1, in print_opt's order, not the wire's", full,
			"sci 0200000000100001 protect on cipher GCM-AES-128 icvlen 16 encodingsa 0 validate strict offload off " +
				"encrypt off send_sci on end_station off scb off replay off " +
				`| {"sci":"0200000000100001","protect":true,"cipher_suite":"GCM-AES-128","icv_len":16,"encoding_sa":0,` +
				`"validation":"strict","offload":"off","encrypt":false,"inc_sci":true,"es":false,"scb":false,"replay_protect":false}`},
		{"positive: replay on window 32", append(nlaU8(xtcpnl.IflaMacsecReplayProtect, 1), nlaU32(xtcpnl.IflaMacsecWindow, 32)...),
			`replay on window 32 | {"replay_protect":true,"window":32}`},
		{"negative: an empty nest prints nothing, an empty object", []byte{}, "| {}"},
		{"boundary: window 2147483648, unsigned since 7.4.0 (MS4)", nlaU32(xtcpnl.IflaMacsecWindow, 1<<31),
			`window 2147483648 | {"window":2147483648}`},
		{"boundary: window 4294967295, the largest", nlaU32(xtcpnl.IflaMacsecWindow, 1<<32-1),
			`window 4294967295 | {"window":4294967295}`},
		{"boundary: window 2147483647, INT_MAX, prints as itself", nlaU32(xtcpnl.IflaMacsecWindow, 1<<31-1),
			`window 2147483647 | {"window":2147483647}`},
		{"corner: values past the tables are (unknown)",
			bytes.Join([][]byte{cipher(1), nlaU8(xtcpnl.IflaMacsecValidation, 3), nlaU8(xtcpnl.IflaMacsecOffload, 3)}, nil),
			`cipher (unknown) validate (unknown) offload (unknown) | {"cipher_suite":"(unknown)","validation":"(unknown)","offload":"(unknown)"}`},
		{"corner: the first of a repeated attribute wins, as parse_rtattr keeps it",
			append(nlaU8(xtcpnl.IflaMacsecEncrypt, 1), nlaU8(xtcpnl.IflaMacsecEncrypt, 0)...),
			`encrypt on | {"encrypt":true}`},
		{"corner: the default cipher's old id is GCM-AES-128", cipher(xtcpnl.MacsecCipherDefault),
			`cipher GCM-AES-128 | {"cipher_suite":"GCM-AES-128"}`},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			k := macsecLinkData(xtcpnl.ParseMacsecLinkInfoData(tc.nest))
			j, err := json.Marshal(k)
			if err != nil {
				t.Fatal(err)
			}
			if got := k.Text() + "| " + string(j); got != tc.expected {
				t.Errorf("got  %s\nwant %s", got, tc.expected)
			}
		})
	}
	t.Run("negative: a nil nest is an empty object", func(t *testing.T) {
		if got := macsecLinkData(nil).Text(); got != "" {
			t.Errorf("got %q", got)
		}
	})
}
