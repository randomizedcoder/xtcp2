package xtcpnl

import (
	"encoding/hex"
	"errors"
	"math"
	"reflect"
	"testing"
)

// TestTcFencodeRoundTrip is decode(Append(x)) == x for the filter write
// structs (gotc 20P), with Append leaving the slice's head alone, and each
// decoder's length check on a struct one byte short.
//
// go test ./pkg/xtcpnl/ -run TestTcFencodeRoundTrip
func TestTcFencodeRoundTrip(t *testing.T) {
	type enc interface{ Append([]byte) []byte }
	keys := func(n int) []TcU32Key {
		k := make([]TcU32Key, n)
		for i := range k {
			k[i] = TcU32Key{Mask: 0xff000000, Val: uint32(i) << 24, Off: 12, Offmask: 0}
		}
		return k
	}
	tests := []struct {
		description string
		x           enc
		decode      func([]byte) (any, error)
		expected    int // the bytes Append writes
	}{
		{"positive: tc_u32_key, mask and val big-endian", TcU32Key{Mask: 0xff000000, Val: 0x0a000000, Off: 12},
			func(b []byte) (any, error) { return DecodeTcU32Key(b) }, TcU32KeySizeCst},
		{"positive: tc_u32_sel with one key", TcU32Sel{Flags: 1, NKeys: 1, Keys: keys(1)},
			func(b []byte) (any, error) { return DecodeTcU32Sel(b) }, TcU32SelSizeCst + TcU32KeySizeCst},
		{"positive: tc_u32_sel's offset and hash fields", TcU32Sel{Offshift: 6, NKeys: 1, Offmask: 0x0f00, Off: 4,
			Offoff: -2, Hoff: 12, Hmask: 0x000000ff, Keys: keys(1)},
			func(b []byte) (any, error) { return DecodeTcU32Sel(b) }, TcU32SelSizeCst + TcU32KeySizeCst},
		{"positive: tc_u32_mark", TcU32Mark{Val: 0x10, Mask: 0xff},
			func(b []byte) (any, error) { return DecodeTcU32Mark(b) }, TcU32MarkSizeCst},
		{"boundary: tc_u32_sel with f_u32.c's 128 keys", TcU32Sel{NKeys: 128, Keys: keys(128)},
			func(b []byte) (any, error) { return DecodeTcU32Sel(b) }, TcU32SelSizeCst + 128*TcU32KeySizeCst},
		{"boundary: tc_u32_key at every extreme", TcU32Key{Mask: math.MaxUint32, Val: math.MaxUint32,
			Off: math.MinInt32, Offmask: -1}, func(b []byte) (any, error) { return DecodeTcU32Key(b) }, TcU32KeySizeCst},
		{"corner: tc_u32_sel with no keys (u32 divisor's none)", TcU32Sel{Keys: []TcU32Key{}},
			func(b []byte) (any, error) { return DecodeTcU32Sel(b) }, TcU32SelSizeCst},
		{"corner: tc_u32_mark's success kept as given (tc sends stack bytes, W81)", TcU32Mark{Val: 1, Mask: 1,
			Success: 0xdeadbeef}, func(b []byte) (any, error) { return DecodeTcU32Mark(b) }, TcU32MarkSizeCst},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			b := tc.x.Append([]byte{0xaa})
			if len(b)-1 != tc.expected {
				t.Fatalf("Append wrote %d bytes, want %d", len(b)-1, tc.expected)
			}
			if b[0] != 0xaa {
				t.Fatal("Append changed what was already in the slice")
			}
			got, err := tc.decode(b[1:])
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.x) {
				t.Errorf("decode(Append(x)) = %+v, want %+v", got, tc.x)
			}
			// negative: one byte short of the fixed struct is ErrTcShort
			// (every fixed struct here is at least 12 bytes).
			fixed := min(tc.expected, TcU32SelSizeCst)
			if _, err := tc.decode(b[1:fixed]); !errors.Is(err, ErrTcShort) {
				t.Errorf("one byte short: err %v, want ErrTcShort", err)
			}
		})
	}
}

// TestTcGactAppend is gact's PARMS and PROB through ParseTcGact: the
// options nest m_gact.c's parse_gact writes (tc/m_gact.c:146-151), with
// tc_gen's five fields and tc_gact_p laid out little-endian.
//
// go test ./pkg/xtcpnl/ -run TestTcGactAppend
func TestTcGactAppend(t *testing.T) {
	tests := []struct {
		description string
		parms       TcGact
		prob        *TcGactP
		expected    string // the PARMS payload, hex
	}{
		{"positive: drop (TC_ACT_SHOT 2)", TcGact{Action: 2}, nil, "0000000000000000020000000000000000000000"},
		{"positive: an index", TcGact{Index: 7, Action: 0}, nil, "0700000000000000000000000000000000000000"},
		{"positive: random determ drop 10", TcGact{Action: 0}, &TcGactP{Ptype: 2, Pval: 10, Paction: 2},
			"0000000000000000000000000000000000000000"},
		{"boundary: continue is -1 (TC_ACT_UNSPEC)", TcGact{Action: -1}, nil, "0000000000000000ffffffff0000000000000000"},
		{"corner: goto chain 5 (TC_ACT_GOTO_CHAIN|5)", TcGact{Action: 0x20000005}, nil,
			"0000000000000000050000200000000000000000"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			p := tc.parms.Append(nil)
			if len(p) != TcGactSizeCst {
				t.Fatalf("PARMS is %d bytes, want %d", len(p), TcGactSizeCst)
			}
			if got := hex.EncodeToString(p); got != tc.expected {
				t.Errorf("PARMS %s, want %s", got, tc.expected)
			}
			ab := NewAttrBuilder(make([]byte, 64))
			if err := ab.PutBytes(TcaGactParms, p); err != nil {
				t.Fatal(err)
			}
			if tc.prob != nil {
				pp := tc.prob.Append(nil)
				if len(pp) != TcGactPSizeCst {
					t.Fatalf("PROB is %d bytes, want %d", len(pp), TcGactPSizeCst)
				}
				if err := ab.PutBytes(TcaGactProb, pp); err != nil {
					t.Fatal(err)
				}
			}
			g, err := ParseTcGact(ab.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			if !g.HasParms || g.Parms != tc.parms {
				t.Errorf("PARMS round trip %+v, want %+v", g.Parms, tc.parms)
			}
			if (tc.prob != nil) != g.HasProb || (tc.prob != nil && g.Prob != *tc.prob) {
				t.Errorf("PROB round trip %+v (has %t), want %+v", g.Prob, g.HasProb, tc.prob)
			}
		})
	}
}
