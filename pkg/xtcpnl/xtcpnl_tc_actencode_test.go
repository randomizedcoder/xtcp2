package xtcpnl

import (
	"bytes"
	"encoding/binary"
	"math"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

const tdTcactwrite = "testdata/7_3_1/ws/tcactwrite/"

// tcActCapturedReq is the first action write (RTM_NEWACTION or
// RTM_DELACTION) in a tcactwrite row's capture, as tc 7.2.0 sent it, with
// the nlmsghdr rebuilt so seq and pid read 0.
func tcActCapturedReq(t testing.TB, id string) []byte {
	t.Helper()
	return tcActCapturedReqIn(t, tdTcactwrite, id)
}

// tcActCapturedReqIn is tcActCapturedReq for a row of the corpus in dir.
func tcActCapturedReqIn(t testing.TB, dir, id string) []byte {
	t.Helper()
	for _, m := range pcapNlMsgs(t, dir+id+"/ip.pcap") {
		if m.h.Flags&unix.NLM_F_REQUEST == 0 ||
			(m.h.Type != unix.RTM_NEWACTION && m.h.Type != unix.RTM_DELACTION) {
			continue
		}
		b := make([]byte, NlMsgHdrSizeCst, NlMsgHdrSizeCst+len(m.body))
		binary.LittleEndian.PutUint32(b[0:], uint32(NlMsgHdrSizeCst+len(m.body)))
		binary.LittleEndian.PutUint16(b[4:], m.h.Type)
		binary.LittleEndian.PutUint16(b[6:], m.h.Flags)
		return append(b, m.body...)
	}
	t.Fatalf("%s: no action write in the capture", id)
	return nil
}

// tcAttr is the first attribute of type typ (NLA_F_NESTED masked) in
// attrs, or nil.
func tcAttr(t testing.TB, attrs []byte, typ uint16) []byte {
	t.Helper()
	var out []byte
	if err := WalkRTAttrsRaw(attrs, func(atype uint16, val []byte) {
		if out == nil && atype&^tcNestedFlags == typ {
			out = val
		}
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

// tcActCapturedOptions is the TCA_ACT_OPTIONS of the first action of a
// row's first action write: TAB, order 1, OPTIONS.
func tcActCapturedOptions(t testing.TB, id string) []byte {
	t.Helper()
	return tcActCapturedOptionsIn(t, tdTcactwrite, id)
}

// tcActCapturedOptionsIn is tcActCapturedOptions for a row of the corpus
// in dir.
func tcActCapturedOptionsIn(t testing.TB, dir, id string) []byte {
	t.Helper()
	req := tcActCapturedReqIn(t, dir, id)
	tab := tcAttr(t, req[NlMsgHdrSizeCst+TcaMsgSizeCst:], TcaRootTab)
	opts := tcAttr(t, tcAttr(t, tab, 1), TcaActOptions)
	if opts == nil {
		t.Fatalf("%s: no TCA_ACT_OPTIONS in order 1", id)
	}
	return opts
}

type tcActEnc interface{ Append([]byte) []byte }

// tcActKind decodes a kind's options to its parms struct, with the parms
// attribute's type and the struct's size.
type tcActKind struct {
	name   string
	parms  uint16
	size   int
	decode func(t testing.TB, opts []byte) tcActEnc
}

func tcActKinds() map[string]tcActKind {
	must := func(t testing.TB, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	gen := func(name string, parms uint16, parse func([]byte) (TcGenOpt, error)) tcActKind {
		return tcActKind{name, parms, TcGactSizeCst, func(t testing.TB, o []byte) tcActEnc {
			p, err := parse(o)
			must(t, err)
			return p.P
		}}
	}
	intKind := func(name string, parms uint16, size int, parse func([]byte) (TcActIntOpt, error)) tcActKind {
		return tcActKind{name, parms, size, func(t testing.TB, o []byte) tcActEnc {
			p, err := parse(o)
			must(t, err)
			return p.P
		}}
	}
	return map[string]tcActKind{
		"police": {"police", TcaPoliceTbf, TcPoliceSizeCst, func(t testing.TB, o []byte) tcActEnc {
			p, err := ParseTcPolice(o)
			must(t, err)
			return p.P
		}},
		"mirred": {"mirred", TcaMirredParms, TcMirredSizeCst, func(t testing.TB, o []byte) tcActEnc {
			p, err := ParseTcMirred(o)
			must(t, err)
			return p.P
		}},
		"skbedit": gen("skbedit", TcaSkbeditParms, ParseTcSkbedit),
		"simple":  gen("simple", TcaDefParms, ParseTcSimple),
		"ctinfo":  gen("ctinfo", TcaCtinfoAct, ParseTcCtinfo),
		"sample":  gen("sample", TcaSampleParms, ParseTcSample),
		"vlan":    intKind("vlan", TcaVlanParms, TcVlanSizeCst, ParseTcVlan),
		"csum":    intKind("csum", TcaCsumParms, TcCsumSizeCst, ParseTcCsum),
		"mpls":    intKind("mpls", TcaMplsParms, TcMplsSizeCst, ParseTcMpls),
		"nat": {"nat", TcaNatParms, TcNatSizeCst, func(t testing.TB, o []byte) tcActEnc {
			p, err := ParseTcNat(o)
			must(t, err)
			return p.P
		}},
		"connmark": {"connmark", TcaConnmarkParms, TcConnmarkSizeCst, func(t testing.TB, o []byte) tcActEnc {
			p, err := ParseTcConnmark(o)
			must(t, err)
			return p.P
		}},
		"skbmod": {"skbmod", TcaSkbmodParms, TcSkbmodSizeCst, func(t testing.TB, o []byte) tcActEnc {
			p, err := ParseTcSkbmod(o)
			must(t, err)
			return p.P
		}},
	}
}

// TestAppendTcActStructs is the parms structs of increment 12's kinds
// against tc: each captured PARMS payload decoded by the read side and laid
// out again by Append is the bytes tc 7.2.0 sent, padding included (gotc
// 22P). The hand-built rows are decode(Append(x)) == x.
//
// go test ./pkg/xtcpnl/ -run TestAppendTcActStructs
func TestAppendTcActStructs(t *testing.T) {
	kinds := tcActKinds()
	captured := []struct {
		description string
		id          string // the tcactwrite row
		kind        string
		expected    int // the PARMS payload's length
	}{
		{"positive: police rate and burst", "ec-001", "police", TcPoliceSizeCst},
		{"positive: police with mtu and peakrate (both rate specs)", "ec-074", "police", TcPoliceSizeCst},
		{"positive: mirred egress redirect", "ec-007", "mirred", TcMirredSizeCst},
		{"positive: mirred ingress mirror", "ec-112", "mirred", TcMirredSizeCst},
		{"positive: skbedit mark", "ec-013", "skbedit", TcGactSizeCst},
		{"positive: vlan pop", "ec-019", "vlan", TcVlanSizeCst},
		{"positive: vlan push id 4094", "ec-145", "vlan", TcVlanSizeCst},
		{"positive: csum iph", "ec-025", "csum", TcCsumSizeCst},
		{"positive: csum with all seven flags", "ec-158", "csum", TcCsumSizeCst},
		{"positive: nat ingress 10.0.0.0/8", "ec-031", "nat", TcNatSizeCst},
		{"positive: simple sdata", "ec-037", "simple", TcGactSizeCst},
		{"positive: ctinfo dscp", "ec-049", "ctinfo", TcGactSizeCst},
		{"positive: sample rate and group", "ec-055", "sample", TcGactSizeCst},
		{"positive: skbmod swap mac", "ec-061", "skbmod", TcSkbmodSizeCst},
		{"positive: skbmod set dmac and smac", "ec-198", "skbmod", TcSkbmodSizeCst},
		{"positive: mpls pop", "ec-067", "mpls", TcMplsSizeCst},
		{"positive: mpls push label, tc and ttl", "ec-207", "mpls", TcMplsSizeCst},
		{"boundary: nat egress 0.0.0.0/0 (mask 0)", "ec-167", "nat", TcNatSizeCst},
		{"boundary: connmark zone 65535", "ec-182", "connmark", TcConnmarkSizeCst},
		{"corner: connmark zone 5, tail padding as tc zeroes it (W214)", "ec-043", "connmark", TcConnmarkSizeCst},
		{"corner: skbmod ecn, the u64 after four bytes of padding", "ec-201", "skbmod", TcSkbmodSizeCst},
	}
	for _, tc := range captured {
		t.Run(tc.description, func(t *testing.T) {
			k := kinds[tc.kind]
			opts := tcActCapturedOptions(t, tc.id)
			want := tcAttr(t, opts, k.parms)
			if len(want) != tc.expected {
				t.Fatalf("tc's PARMS is %d bytes, want %d", len(want), tc.expected)
			}
			if got := k.decode(t, opts).Append(nil); !bytes.Equal(got, want) {
				t.Errorf("Append(decode(PARMS)) = % x\ntc sent                 % x", got, want)
			}
		})
	}

	gen := TcGen{Index: 7, Capab: 1, Action: 3 /* TC_ACT_PIPE */, Refcnt: 2, Bindcnt: 3}
	maxGen := TcGen{Index: math.MaxUint32, Capab: math.MaxUint32, Action: math.MinInt32,
		Refcnt: math.MaxInt32, Bindcnt: -1}
	rate := TcRateSpec{CellLog: 3, Linklayer: 1, Overhead: 4, CellAlign: -1, Mpu: 64, Rate: 125000}
	roundTrip := []struct {
		description string
		kind        string
		x           tcActEnc
		expected    int // the bytes Append writes
	}{
		{"positive: tc_police with both rate specs", "police", TcPolice{Index: 1, Action: 1, /* TC_ACT_RECLASSIFY */
			Limit: 2, Burst: 3, Mtu: 2048, Rate: rate, PeakRate: rate, Refcnt: 4, Bindcnt: 5, Capab: 6}, TcPoliceSizeCst},
		{"positive: tc_mirred", "mirred", TcMirred{TcGen: gen, Eaction: 3, Ifindex: 9}, TcMirredSizeCst},
		{"positive: tc_skbedit (tc_gen)", "skbedit", gen, TcGactSizeCst},
		{"positive: tc_vlan", "vlan", TcActInt{TcGen: gen, V: 2}, TcVlanSizeCst},
		{"positive: tc_nat", "nat", TcNat{TcGen: gen, OldAddr: [4]byte{10, 0, 0, 0}, NewAddr: [4]byte{1, 2, 3, 4},
			Mask: [4]byte{255, 0, 0, 0}, Flags: 1}, TcNatSizeCst},
		{"positive: tc_connmark", "connmark", TcConnmark{TcGen: gen, Zone: 5}, TcConnmarkSizeCst},
		{"positive: tc_skbmod", "skbmod", TcSkbmod{TcGen: gen, Flags: 0xf}, TcSkbmodSizeCst},
		{"boundary: police rates of 2^32-1 (tc caps rate at ~0U and sends RATE64 beside it)", "police",
			TcPolice{Rate: TcRateSpec{Rate: math.MaxUint32}, PeakRate: TcRateSpec{Rate: math.MaxUint32}}, TcPoliceSizeCst},
		{"boundary: every field at its extreme", "mirred", TcMirred{TcGen: maxGen, Eaction: math.MinInt32,
			Ifindex: math.MaxUint32}, TcMirredSizeCst},
		{"boundary: csum's update_flags, all 32 bits", "csum", TcActInt{TcGen: maxGen, V: math.MaxUint32}, TcCsumSizeCst},
		{"boundary: skbmod's flags, all 64 bits", "skbmod", TcSkbmod{TcGen: maxGen, Flags: math.MaxUint64}, TcSkbmodSizeCst},
		{"corner: zero tc_police", "police", TcPolice{}, TcPoliceSizeCst},
		{"corner: zero tc_gen (sample)", "sample", TcGen{}, TcGactSizeCst},
		{"corner: zero tc_mpls", "mpls", TcActInt{}, TcMplsSizeCst},
		{"corner: zero tc_nat", "nat", TcNat{}, TcNatSizeCst},
		{"corner: zero tc_connmark", "connmark", TcConnmark{}, TcConnmarkSizeCst},
		{"corner: zero tc_skbmod", "skbmod", TcSkbmod{}, TcSkbmodSizeCst},
	}
	for _, tc := range roundTrip {
		t.Run(tc.description, func(t *testing.T) {
			k := kinds[tc.kind]
			b := tc.x.Append([]byte{0xaa})
			if len(b)-1 != tc.expected {
				t.Fatalf("Append wrote %d bytes, want %d", len(b)-1, tc.expected)
			}
			if b[0] != 0xaa {
				t.Fatal("Append changed what was already in the slice")
			}
			if reflect.ValueOf(tc.x).IsZero() && !bytes.Equal(b[1:], make([]byte, tc.expected)) {
				t.Errorf("zero struct laid out as % x, want all zero", b[1:])
			}
			ab := NewAttrBuilder(make([]byte, 128))
			if err := ab.PutBytes(k.parms, b[1:]); err != nil {
				t.Fatal(err)
			}
			if got := k.decode(t, ab.Bytes()); !reflect.DeepEqual(got, tc.x) {
				t.Errorf("decode(Append(x)) = %+v, want %+v", got, tc.x)
			}
		})
	}
}

// TestAppendTcActStructsEdges is what the struct table does not show:
// Append into a full slice, connmark's padding, and police's 32-bit rate
// as tc caps it beside RATE64.
//
// go test ./pkg/xtcpnl/ -run TestAppendTcActStructsEdges
func TestAppendTcActStructsEdges(t *testing.T) {
	t.Run("negative: a full destination grows and keeps its bytes", func(t *testing.T) {
		dst := make([]byte, 3)
		copy(dst, "abc")
		got := TcMirred{Ifindex: 1}.Append(dst)
		if len(got) != 3+TcMirredSizeCst || string(got[:3]) != "abc" {
			t.Errorf("Append(full) = % x", got)
		}
	})
	t.Run("corner: TcConnmark{Zone: 1} is 24 bytes, the last two zero (W214)", func(t *testing.T) {
		got := TcConnmark{Zone: 1}.Append(nil)
		want := append(make([]byte, TcGactSizeCst), 1, 0, 0, 0)
		if !bytes.Equal(got, want) {
			t.Errorf("got % x, want % x", got, want)
		}
	})
	t.Run("corner: TcSkbmod's flags start at offset 24", func(t *testing.T) {
		got := TcSkbmod{Flags: 1}.Append(nil)
		if got[tcSkbmodFlagsOffCst] != 1 || !bytes.Equal(got[TcGactSizeCst:tcSkbmodFlagsOffCst], []byte{0, 0, 0, 0}) {
			t.Errorf("got % x", got)
		}
	})
	t.Run("boundary: police rate 40gbit is ~0U in tc_police and the full rate in RATE64", func(t *testing.T) {
		opts := tcActCapturedOptions(t, "ec-087")
		p, err := ParseTcPolice(opts)
		if err != nil {
			t.Fatal(err)
		}
		if p.P.Rate.Rate != math.MaxUint32 {
			t.Errorf("tc_police rate = %#x, want 0xffffffff", p.P.Rate.Rate)
		}
		r64 := tcAttr(t, opts, TcaPoliceRate64)
		if len(r64) != 8 || binary.LittleEndian.Uint64(r64) != 5_000_000_000 {
			t.Errorf("RATE64 = % x, want 5e9 bytes/s", r64)
		}
	})
}

// BenchmarkAppendTcPolice lays out the largest of the parms structs.
func BenchmarkAppendTcPolice(b *testing.B) {
	p := TcPolice{Index: 1, Burst: 3, Mtu: 2048, Rate: TcRateSpec{Rate: 125000}}
	buf := make([]byte, 0, TcPoliceSizeCst)
	b.ReportAllocs()
	for b.Loop() {
		buf = p.Append(buf[:0])
	}
}
