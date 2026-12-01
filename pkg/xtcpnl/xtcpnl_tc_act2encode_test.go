package xtcpnl

import (
	"bytes"
	"math"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

const tdTcact2write = "testdata/7_3_1/ws/tcact2write/"

// tcAct2Struct decodes the struct one attribute of a kind's options
// carries, returning that attribute's type with the struct, so that
// Append(decode(opts)) can be held against the attribute tc sent.
type tcAct2Struct struct {
	attr   func(t testing.TB, opts []byte) uint16
	decode func(t testing.TB, opts []byte) tcActEnc
}

// tcBpfInsns is a cBPF program as one encoder: the instructions laid out
// back to back, as OPS carries them.
type tcBpfInsns []TcBpfInsn

func (p tcBpfInsns) Append(b []byte) []byte {
	for _, x := range p {
		b = x.Append(b)
	}
	return b
}

func tcAct2Structs() map[string]tcAct2Struct {
	must := func(t testing.TB, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	fixed := func(a uint16) func(testing.TB, []byte) uint16 {
		return func(testing.TB, []byte) uint16 { return a }
	}
	// ops reads OPS_LEN instructions from OPS, as the read side does.
	ops := func(lenAttr, opsAttr uint16) func(t testing.TB, o []byte) tcActEnc {
		return func(t testing.TB, o []byte) tcActEnc {
			n := tcAttr(t, o, lenAttr)
			if len(n) != 2 {
				t.Fatalf("OPS_LEN is % x", n)
			}
			p := ParseTcBpfOps(tcAttr(t, o, opsAttr), uint16(n[0])|uint16(n[1])<<8)
			if p.Short {
				t.Fatal("OPS is shorter than OPS_LEN")
			}
			return tcBpfInsns(p.Insns)
		}
	}
	return map[string]tcAct2Struct{
		"pedit": {
			attr: func(t testing.TB, o []byte) uint16 {
				if tcAttr(t, o, TcaPeditParms) == nil {
					return TcaPeditParmsEx
				}
				return TcaPeditParms
			},
			decode: func(t testing.TB, o []byte) tcActEnc {
				p, err := ParseTcPedit(o)
				must(t, err)
				if p.KeysShort {
					t.Fatal("pedit's keys run past PARMS")
				}
				return TcPeditSel{TcGen: p.P, Nkeys: p.Nkeys, Flags: p.Flags, Keys: p.Keys}
			},
		},
		"tunnel_key": {attr: fixed(TcaTunnelKeyParms), decode: func(t testing.TB, o []byte) tcActEnc {
			p, err := ParseTcTunnelKey(o)
			must(t, err)
			return TcTunnelKey{TcGen: p.P, TAction: p.TAction}
		}},
		"ife": {attr: fixed(TcaIfeParms), decode: func(t testing.TB, o []byte) tcActEnc {
			p, err := ParseTcIfe(o)
			must(t, err)
			return TcIfe{TcGen: p.P, Flags: p.Flags}
		}},
		"bpf-ops":     {attr: fixed(TcaActBpfOps), decode: ops(TcaActBpfOpsLen, TcaActBpfOps)},
		"cls-bpf-ops": {attr: fixed(TcaBpfOps), decode: ops(TcaBpfOpsLen, TcaBpfOps)},
	}
}

// tcFilterCapturedOptions is the TCA_OPTIONS of a row's first
// RTM_NEWTFILTER request.
func tcFilterCapturedOptions(t testing.TB, dir, id string) []byte {
	t.Helper()
	for _, m := range pcapNlMsgs(t, dir+id+"/ip.pcap") {
		if m.h.Flags&unix.NLM_F_REQUEST == 0 || m.h.Type != unix.RTM_NEWTFILTER {
			continue
		}
		opts := tcAttr(t, m.body[TcMsgSizeCst:], TcaOptions)
		if opts == nil {
			t.Fatalf("%s: no TCA_OPTIONS", id)
		}
		return opts
	}
	t.Fatalf("%s: no filter write in the capture", id)
	return nil
}

// TestAppendTcAct2Structs is the structs of increment 13's kinds against
// tc (gotc 23P): each captured payload decoded by the read side and laid
// out again by Append is the bytes tc 7.2.0 sent, padding included. The
// hand-built rows are decode(Append(x)) == x.
//
// go test ./pkg/xtcpnl/ -run TestAppendTcAct2Structs
func TestAppendTcAct2Structs(t *testing.T) {
	structs := tcAct2Structs()
	captured := []struct {
		description string
		id          string // the tcact2write row
		kind        string
		filter      bool // the row is a filter write: the struct is in TCA_OPTIONS
		expected    int  // the attribute's payload length
	}{
		{"positive: pedit munge offset 12 u32 set 0x1 (PARMS, one key)", "ec-001", "pedit", false, TcPeditSelSizeCst + TcPeditKeySizeCst},
		{"positive: pedit with two raw keys", "ec-047", "pedit", false, TcPeditSelSizeCst + 2*TcPeditKeySizeCst},
		{"positive: pedit ex munge ip src (PARMS_EX)", "ec-065", "pedit", false, TcPeditSelSizeCst + TcPeditKeySizeCst},
		{"positive: pedit ex munge ip6 src, four keys", "ec-069", "pedit", false, TcPeditSelSizeCst + 4*TcPeditKeySizeCst},
		{"positive: pedit at/offmask/shift (W216's positional form)", "ec-089", "pedit", false, TcPeditSelSizeCst + TcPeditKeySizeCst},
		{"positive: tunnel_key set v4 with every scalar", "ec-112", "tunnel_key", false, TcTunnelKeySizeCst},
		{"positive: tunnel_key unset", "ec-007", "tunnel_key", false, TcTunnelKeySizeCst},
		{"positive: ife encode with type, dst, src and use mark", "ec-132", "ife", false, TcIfeSizeCst},
		{"positive: ife decode", "ec-135", "ife", false, TcIfeSizeCst},
		{"positive: bpf action, the four-instruction program", "ec-213", "bpf-ops", false, 4 * TcBpfInsnSizeCst},
		{"positive: bpf filter, the four-instruction program", "ec-239", "cls-bpf-ops", true, 4 * TcBpfInsnSizeCst},
		{"positive: bpf filter from bytecode-file", "ec-247", "cls-bpf-ops", true, 4 * TcBpfInsnSizeCst},
		{"negative: tunnel_key with no set/unset sends t_action 0 (W253)", "ng-048", "tunnel_key", false, TcTunnelKeySizeCst},
		{"boundary: pedit with 128 keys (W220)", "ec-088", "pedit", false, TcPeditSelSizeCst + 128*TcPeditKeySizeCst},
		{"boundary: bpf action with 2038 instructions (W307)", "ec-222", "bpf-ops", false, 2038 * TcBpfInsnSizeCst},
		{"boundary: tunnel_key tos 255 ttl 255", "ec-124", "tunnel_key", false, TcTunnelKeySizeCst},
		{"corner: ife's tail padding as tc zeroes it (W275)", "ec-133", "ife", false, TcIfeSizeCst},
		{"corner: ife index alone, flags 0 (W267)", "ec-138", "ife", false, TcIfeSizeCst},
		{"corner: pedit eth dst invert, two keys of 0xff (W223)", "ec-091", "pedit", false, TcPeditSelSizeCst + 2*TcPeditKeySizeCst},
		{"corner: bpf header 65537 wraps to one instruction (W308)", "ec-223", "bpf-ops", false, TcBpfInsnSizeCst},
		{"corner: bpf fields wrap (W309)", "ec-225", "bpf-ops", false, TcBpfInsnSizeCst},
	}
	for _, tc := range captured {
		t.Run(tc.description, func(t *testing.T) {
			s := structs[tc.kind]
			var opts []byte
			if tc.filter {
				opts = tcFilterCapturedOptions(t, tdTcact2write, tc.id)
			} else {
				opts = tcActCapturedOptionsIn(t, tdTcact2write, tc.id)
			}
			want := tcAttr(t, opts, s.attr(t, opts))
			if len(want) != tc.expected {
				t.Fatalf("tc's attribute is %d bytes, want %d", len(want), tc.expected)
			}
			if got := s.decode(t, opts).Append(nil); !bytes.Equal(got, want) {
				t.Errorf("Append(decode(attr)) = % x\ntc sent                 % x", got, want)
			}
		})
	}

	gen := TcGen{Index: 7, Capab: 1, Action: 3 /* TC_ACT_PIPE */, Refcnt: 2, Bindcnt: 3}
	maxGen := TcGen{Index: math.MaxUint32, Capab: math.MaxUint32, Action: math.MinInt32,
		Refcnt: math.MaxInt32, Bindcnt: -1}
	key := TcPeditKey{Mask: 0xff00ffff, Val: 0x00400000, Off: 8, At: 4, Offmask: 0xf, Shift: 2}
	maxKey := TcPeditKey{Mask: math.MaxUint32, Val: math.MaxUint32, Off: math.MaxUint32, At: math.MaxUint32,
		Offmask: math.MaxUint32, Shift: math.MaxUint32}
	keys128 := make([]TcPeditKey, 128)
	for i := range keys128 {
		keys128[i] = TcPeditKey{Mask: uint32(i), Val: 1, Off: uint32(4 * i)}
	}
	roundTrip := []struct {
		description string
		kind        string
		x           tcActEnc
		expected    int // the bytes Append writes
	}{
		{"positive: tc_pedit_sel with one key", "pedit", TcPeditSel{TcGen: gen, Nkeys: 1, Keys: []TcPeditKey{key}},
			TcPeditSelSizeCst + TcPeditKeySizeCst},
		{"positive: tc_tunnel_key set", "tunnel_key", TcTunnelKey{TcGen: gen, TAction: TcaTunnelKeyActSet}, TcTunnelKeySizeCst},
		{"positive: tc_ife encode", "ife", TcIfe{TcGen: gen, Flags: IfeEncode}, TcIfeSizeCst},
		{"positive: a cBPF program of two instructions", "bpf-ops", tcBpfInsns{{Code: 0x28, K: 12}, {Code: 6, Jt: 1, Jf: 2,
			K: 0x40000}}, 2 * TcBpfInsnSizeCst},
		{"negative: tunnel_key's t_action 0, sent when neither set nor unset is given (W253)", "tunnel_key",
			TcTunnelKey{TcGen: gen}, TcTunnelKeySizeCst},
		{"boundary: tc_pedit_sel with 128 keys (tc's MAX_OFFS)", "pedit", TcPeditSel{Nkeys: 128, Keys: keys128},
			TcPeditSelSizeCst + 128*TcPeditKeySizeCst},
		{"boundary: every pedit field at its extreme", "pedit", TcPeditSel{TcGen: maxGen, Nkeys: 1, Flags: math.MaxUint8,
			Keys: []TcPeditKey{maxKey}}, TcPeditSelSizeCst + TcPeditKeySizeCst},
		{"boundary: tunnel_key's t_action at its extremes", "tunnel_key", TcTunnelKey{TcGen: maxGen, TAction: math.MinInt32},
			TcTunnelKeySizeCst},
		{"boundary: ife flags, all 16 bits", "ife", TcIfe{TcGen: maxGen, Flags: math.MaxUint16}, TcIfeSizeCst},
		{"boundary: a sock_filter with every field at its extreme", "bpf-ops", tcBpfInsns{{Code: math.MaxUint16,
			Jt: math.MaxUint8, Jf: math.MaxUint8, K: math.MaxUint32}}, TcBpfInsnSizeCst},
		{"corner: zero tc_pedit_sel, no keys", "pedit", TcPeditSel{}, TcPeditSelSizeCst},
		{"corner: zero tc_tunnel_key", "tunnel_key", TcTunnelKey{}, TcTunnelKeySizeCst},
		{"corner: zero tc_ife", "ife", TcIfe{}, TcIfeSizeCst},
		{"corner: a zero sock_filter", "bpf-ops", tcBpfInsns{{}}, TcBpfInsnSizeCst},
	}
	for _, tc := range roundTrip {
		t.Run(tc.description, func(t *testing.T) {
			s := structs[tc.kind]
			b := tc.x.Append([]byte{0xaa})
			if len(b)-1 != tc.expected {
				t.Fatalf("Append wrote %d bytes, want %d", len(b)-1, tc.expected)
			}
			if b[0] != 0xaa {
				t.Fatal("Append changed what was already in the slice")
			}
			if tcAllZero(tc.x) && !bytes.Equal(b[1:], make([]byte, tc.expected)) {
				t.Errorf("zero struct laid out as % x, want all zero", b[1:])
			}
			ab := NewAttrBuilder(make([]byte, 4096))
			if tc.kind == "bpf-ops" {
				n := len(tc.x.(tcBpfInsns))
				if err := ab.PutU16(TcaActBpfOpsLen, uint16(n)); err != nil {
					t.Fatal(err)
				}
			}
			if err := ab.PutBytes(s.attr(t, nil), b[1:]); err != nil {
				t.Fatal(err)
			}
			if got := s.decode(t, ab.Bytes()); !reflect.DeepEqual(got, tc.x) {
				t.Errorf("decode(Append(x)) = %+v, want %+v", got, tc.x)
			}
		})
	}
}

// tcAllZero is whether x is its type's zero value, a program counting as
// zero when each of its instructions is.
func tcAllZero(x tcActEnc) bool {
	if p, ok := x.(tcBpfInsns); ok {
		for _, i := range p {
			if i != (TcBpfInsn{}) {
				return false
			}
		}
		return true
	}
	return reflect.ValueOf(x).IsZero()
}

// TestAppendTcAct2StructsEdges is what the struct table does not show:
// Append into a full slice, ife's padding, pedit's key count against its
// keys, and an instruction's host byte order.
//
// go test ./pkg/xtcpnl/ -run TestAppendTcAct2StructsEdges
func TestAppendTcAct2StructsEdges(t *testing.T) {
	tests := []struct {
		description string
		got         []byte
		expected    []byte
	}{
		{"negative: a full destination grows and keeps its bytes",
			TcTunnelKey{TAction: 1}.Append([]byte("abc")),
			append(append([]byte("abc"), make([]byte, TcGactSizeCst)...), 1, 0, 0, 0)},
		{"boundary: pedit's 2 bytes of padding after nkeys and flags are zero",
			TcPeditSel{Nkeys: 1, Flags: 2}.Append(nil),
			append(make([]byte, TcGactSizeCst), 1, 2, 0, 0)},
		{"corner: TcIfe{Flags: 1} is 24 bytes, the last two zero (W275)",
			TcIfe{Flags: 1}.Append(nil),
			append(make([]byte, TcGactSizeCst), 1, 0, 0, 0)},
		{"corner: Nkeys is sent as given, not counted from Keys",
			TcPeditSel{Nkeys: 3}.Append(nil),
			append(make([]byte, TcGactSizeCst), 3, 0, 0, 0)},
		{"corner: sock_filter is host order: code, jt, jf, then k",
			TcBpfInsn{Code: 0x0102, Jt: 3, Jf: 4, K: 0x05060708}.Append(nil),
			[]byte{0x02, 0x01, 3, 4, 0x08, 0x07, 0x06, 0x05}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if !bytes.Equal(tc.got, tc.expected) {
				t.Errorf("got % x, want % x", tc.got, tc.expected)
			}
		})
	}
}

// BenchmarkAppendTcPeditSel lays out pedit's largest selector, 128 keys.
func BenchmarkAppendTcPeditSel(b *testing.B) {
	s := TcPeditSel{Nkeys: 128, Keys: make([]TcPeditKey, 128)}
	buf := make([]byte, 0, TcPeditSelSizeCst+128*TcPeditKeySizeCst)
	b.ReportAllocs()
	for b.Loop() {
		buf = s.Append(buf[:0])
	}
}
