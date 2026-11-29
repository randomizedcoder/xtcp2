package xtcpnl

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"testing"
)

// TestTcAencodeRoundTrip is decode(Append(x)) == x for the increment-16
// write structs (gotc 19P), with Append leaving the slice's head alone,
// and each decoder's length check on a struct one byte short.
//
// go test ./pkg/xtcpnl/ -run TestTcAencodeRoundTrip
func TestTcAencodeRoundTrip(t *testing.T) {
	type enc interface{ Append([]byte) []byte }
	type expected struct {
		size int
	}
	tests := []struct {
		description string
		x           enc
		decode      func([]byte) (any, error)
		expected    expected
	}{
		{"positive: tc_red_qopt", TcRedQopt{Limit: 400000, QthMin: 30000, QthMax: 90000, Wlog: 9, Plog: 22,
			ScellLog: 13, Flags: 3}, func(b []byte) (any, error) { return DecodeTcRedQopt(b) },
			expected{TcRedQoptSizeCst}},
		{"positive: tc_gred_qopt", TcGredQopt{Limit: 61440, QthMin: 15360, QthMax: 46080, DP: 1, Wlog: 9, Plog: 21,
			ScellLog: 13, Prio: 2}, func(b []byte) (any, error) { return DecodeTcGredQopt(b) },
			expected{TcGredQoptSizeCst}},
		{"positive: tc_gred_sopt with grio", TcGredSopt{DPs: 4, DefDP: 0, Grio: 1, Flags: 3},
			func(b []byte) (any, error) { return DecodeTcGredSopt(b) }, expected{TcGredSoptSizeCst}},
		{"positive: tc_sfb_qopt", TcSfbQopt{RehashInterval: 600000, WarmupTime: 60000, Max: 25, BinSize: 20,
			Increment: 32768, Decrement: 3276, Limit: 100, PenaltyRate: 10, PenaltyBurst: 20},
			func(b []byte) (any, error) { return DecodeTcSfbQopt(b) }, expected{TcSfbQoptSizeCst}},
		{"positive: tc_plug_qopt limit", TcPlugQopt{Action: TcqPlugLimitCst, Limit: 1000},
			func(b []byte) (any, error) { return DecodeTcPlugQopt(b) }, expected{TcPlugQoptSizeCst}},
		{"boundary: tc_gred_qopt at every maximum", TcGredQopt{Limit: math.MaxUint32, QthMin: math.MaxUint32,
			QthMax: math.MaxUint32, DP: math.MaxUint32, Backlog: math.MaxUint32, Qave: math.MaxUint32,
			Forced: math.MaxUint32, Early: math.MaxUint32, Other: math.MaxUint32, Pdrop: math.MaxUint32,
			Wlog: math.MaxUint8, Plog: math.MaxUint8, ScellLog: math.MaxUint8, Prio: math.MaxUint8,
			Packets: math.MaxUint32, Bytesin: math.MaxUint32},
			func(b []byte) (any, error) { return DecodeTcGredQopt(b) }, expected{TcGredQoptSizeCst}},
		{"boundary: the zero tc_red_qopt", TcRedQopt{},
			func(b []byte) (any, error) { return DecodeTcRedQopt(b) }, expected{TcRedQoptSizeCst}},
		{"corner: tc_plug_qopt with a negative action (an int in C)", TcPlugQopt{Action: math.MinInt32, Limit: 7},
			func(b []byte) (any, error) { return DecodeTcPlugQopt(b) }, expected{TcPlugQoptSizeCst}},
		{"corner: tc_gred_sopt pad bytes kept", TcGredSopt{DPs: 16, DefDP: 15, Pad1: 0xbeef},
			func(b []byte) (any, error) { return DecodeTcGredSopt(b) }, expected{TcGredSoptSizeCst}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			b := tc.x.Append([]byte{0xaa})
			if len(b)-1 != tc.expected.size {
				t.Fatalf("Append wrote %d bytes, want %d", len(b)-1, tc.expected.size)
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
			// negative: one byte short is ErrTcShort.
			if _, err := tc.decode(b[1 : len(b)-1]); !errors.Is(err, ErrTcShort) {
				t.Errorf("one byte short: err %v, want ErrTcShort", err)
			}
		})
	}
}

// TestAppendNlaBitfield32 is red's TCA_RED_FLAGS layout: value, then
// selector, little-endian.
//
// go test ./pkg/xtcpnl/ -run TestAppendNlaBitfield32
func TestAppendNlaBitfield32(t *testing.T) {
	tests := []struct {
		description     string
		value, selector uint32
		expected        []byte
	}{
		{"positive: red harddrop|adaptive under every flag", 0x0a, 0x0f, []byte{0x0a, 0, 0, 0, 0x0f, 0, 0, 0}},
		{"boundary: zero", 0, 0, make([]byte, 8)},
		{"corner: the value is not masked by the selector", 0xff, 0x01, []byte{0xff, 0, 0, 0, 0x01, 0, 0, 0}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got := AppendNlaBitfield32(nil, tc.value, tc.selector)
			if !bytes.Equal(got, tc.expected) {
				t.Errorf("% x, want % x", got, tc.expected)
			}
			if d := DecodeNlaBitfield32(got); d.Value != tc.value || d.Selector != tc.selector {
				t.Errorf("round trip %+v", d)
			}
		})
	}
}
