package xtcpnl

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

// TestTcEmatchAppend lays out each ematch struct (gotc 21P) and decodes it
// back with the read side's decoder: the bytes are the uapi layout at
// v7.4-rc4, and decode(Append(x)) is x for every value a field can hold.
//
// go test ./pkg/xtcpnl/ -run TestTcEmatchAppend
func TestTcEmatchAppend(t *testing.T) {
	tests := []struct {
		description string
		got         []byte
		expected    string // hex
		roundTrip   func([]byte) (any, error)
		value       any // what roundTrip decodes back; nil when the layout is lossy
	}{
		{"positive: tree header", TcfEmatchTreeHdr{NMatches: 7, ProgID: 0}.Append(nil), "07000000", nil, nil},
		{"positive: match header", TcfEmatchHdr{MatchID: 1, Kind: TcfEmKindNbyte, Flags: TcfEmRelOr | TcfEmInvert}.Append(nil),
			"0100020006000000", func(b []byte) (any, error) { h, _, err := DecodeTcfEmatch(b); return h, err },
			TcfEmatchHdr{MatchID: 1, Kind: TcfEmKindNbyte, Flags: TcfEmRelOr | TcfEmInvert}},
		{"positive: cmp, every field and both packed bytes",
			TcfEmCmp{Val: 20, Mask: 0xff00, Off: 2, Align: TcfEmAlignU16, Flags: TcfEmCmpTrans, Layer: 2, Opnd: TcfEmOpndLt}.Append(nil),
			"1400000000ff0000020012" + "22", func(b []byte) (any, error) { return DecodeTcfEmCmp(b) },
			TcfEmCmp{Val: 20, Mask: 0xff00, Off: 2, Align: TcfEmAlignU16, Flags: TcfEmCmpTrans, Layer: 2, Opnd: TcfEmOpndLt}},
		{"positive: nbyte with its needle", TcfEmNbyte{Off: 12, Len: 5, Layer: 1, Needle: []byte("ababa")}.Append(nil),
			"0c000510" + "6162616261", func(b []byte) (any, error) { return DecodeTcfEmNbyte(b) },
			TcfEmNbyte{Off: 12, Len: 5, Layer: 1, Needle: []byte("ababa")}},
		{"positive: can_filter", CanFilter{ID: 0x80000123, Mask: CanEffMask | CanEffFlag}.Append(nil), "23010080ffffff9f",
			func(b []byte) (any, error) { return DecodeCanFilters(b)[0], nil }, CanFilter{ID: 0x80000123, Mask: 0x9fffffff}},
		{"positive: tcf_meta_hdr, left then right",
			TcfMetaVal{Kind: TcfMetaTypeInt << 12}.Append(TcfMetaVal{Kind: TcfMetaTypeInt<<12 | 6, Shift: 1, Op: TcfEmOpndGt}.Append(nil)),
			"0610010100100000", nil, nil},
		{"boundary: nbyte len 4095 fills the 12 bits (W136)", TcfEmNbyte{Len: 4095, Layer: 1}.Append(nil), "0000ff1f", nil, nil},
		{"boundary: nbyte len 4096 keeps its low 12 bits, 0 (W136)", TcfEmNbyte{Len: 4096, Layer: 1}.Append(nil), "00000010", nil, nil},
		{"boundary: nbyte len 4097 is 1 (W136)", TcfEmNbyte{Len: 4097, Layer: 1}.Append(nil), "00000110", nil, nil},
		{"corner: a cmp field past four bits keeps its low nibble, as a bitfield does",
			TcfEmCmp{Align: 0x11, Layer: 0x13}.Append(nil), "000000000000000000000103", nil, nil},
		{"corner: nbyte layer past four bits keeps its low nibble", TcfEmNbyte{Layer: 0x1f}.Append(nil), "000000f0", nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := hex.EncodeToString(tc.got); got != tc.expected {
				t.Fatalf("got %s, expected %s", got, tc.expected)
			}
			if tc.roundTrip == nil {
				return
			}
			v, err := tc.roundTrip(tc.got)
			if err != nil {
				t.Fatal(err)
			}
			if hex.EncodeToString(appendAny(v)) != hex.EncodeToString(appendAny(tc.value)) {
				t.Errorf("decoded %+v, expected %+v", v, tc.value)
			}
		})
	}
}

// appendAny is an ematch value laid out again, so values holding slices
// compare.
func appendAny(v any) []byte {
	switch x := v.(type) {
	case TcfEmatchHdr:
		return x.Append(nil)
	case TcfEmCmp:
		return x.Append(nil)
	case TcfEmNbyte:
		return x.Append(nil)
	case CanFilter:
		return x.Append(nil)
	}
	return nil
}

// TestAttrBuilderPutRaw is addraw_l: the bytes with no header, zero padding
// to four, and a refusal that writes nothing.
//
// go test ./pkg/xtcpnl/ -run TestAttrBuilderPutRaw
func TestAttrBuilderPutRaw(t *testing.T) {
	tests := []struct {
		description string
		room        int
		v           []byte
		expected    string // the buffer after, hex; or the error
	}{
		{"positive: four bytes, no padding", 8, []byte{1, 2, 3, 4}, "01020304"},
		{"positive: eight bytes", 8, []byte{1, 2, 3, 4, 5, 6, 7, 8}, "0102030405060708"},
		{"boundary: exactly the room", 4, []byte{9, 9, 9, 9}, "09090909"},
		{"boundary: nothing to append", 4, nil, ""},
		{"corner: one byte padded with three zeros", 8, []byte{1}, "01000000"},
		{"corner: two bytes padded with two zeros", 8, []byte{1, 2}, "01020000"},
		{"corner: three bytes padded with one zero", 8, []byte{1, 2, 3}, "01020300"},
		{"negative: five bytes need eight", 4, []byte{1, 2, 3, 4, 5}, "no space"},
		{"negative: three bytes need four", 3, []byte{1, 2, 3}, "no space"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			buf := bytes.Repeat([]byte{0xaa}, tc.room)
			ab := NewAttrBuilder(buf)
			err := ab.PutRaw(tc.v)
			if tc.expected == "no space" {
				if !errors.Is(err, ErrAttrNoSpace) {
					t.Fatalf("err %v, expected ErrAttrNoSpace", err)
				}
				if ab.Len() != 0 || !bytes.Equal(buf, bytes.Repeat([]byte{0xaa}, tc.room)) {
					t.Errorf("a refused PutRaw wrote: len %d, buf %x", ab.Len(), buf)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := hex.EncodeToString(ab.Bytes()); got != tc.expected {
				t.Errorf("got %s, expected %s", got, tc.expected)
			}
		})
	}
}

// TestTcEmatchAppendAllocs pins the encoders and PutRaw at no allocation
// into a buffer with room.
func TestTcEmatchAppendAllocs(t *testing.T) {
	buf := make([]byte, 0, 64)
	raw := make([]byte, 64)
	needle := []byte("ababa")
	n := testing.AllocsPerRun(1_000, func() {
		b := TcfEmatchHdr{Kind: TcfEmKindCmp}.Append(buf[:0])
		b = TcfEmCmp{Val: 1, Align: TcfEmAlignU8, Layer: 1}.Append(b)
		b = TcfEmNbyte{Len: 5, Needle: needle}.Append(b)
		b = CanFilter{ID: 1, Mask: CanSffMask}.Append(b)
		b = TcfMetaVal{Kind: 6}.Append(b)
		ab := NewAttrBuilder(raw)
		if err := ab.PutRaw(b[:3]); err != nil {
			t.Fatal(err)
		}
	})
	if n != 0 {
		t.Errorf("%v allocations, expected 0", n)
	}
}

// BenchmarkTcEmatchAppend lays out a cmp match and an nbyte match through
// PutRaw, as parse_tree writes them.
func BenchmarkTcEmatchAppend(b *testing.B) {
	buf := make([]byte, 0, 64)
	raw := make([]byte, 128)
	needle := []byte("ababa")
	b.ReportAllocs()
	for b.Loop() {
		ab := NewAttrBuilder(raw)
		p := TcfEmatchHdr{Kind: TcfEmKindCmp, Flags: TcfEmRelAnd}.Append(buf[:0])
		p = TcfEmCmp{Val: 8, Align: TcfEmAlignU8, Layer: 1}.Append(p)
		if err := ab.PutRaw(p); err != nil {
			b.Fatal(err)
		}
		p = TcfEmatchHdr{Kind: TcfEmKindNbyte}.Append(buf[:0])
		p = TcfEmNbyte{Off: 12, Len: 5, Layer: 1, Needle: needle}.Append(p)
		if err := ab.PutRaw(p); err != nil {
			b.Fatal(err)
		}
	}
}
