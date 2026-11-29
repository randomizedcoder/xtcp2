//go:build gotc_write

package xtcpnl

import (
	"encoding/binary"
	"encoding/hex"
	"testing"

	"golang.org/x/sys/unix"
)

const tdTcswrite = "testdata/7_3_1/ws/tcswrite/"

// tcSwriteCaptured is the first qdisc or class write in a tcswrite row's
// capture.
func tcSwriteCaptured(t testing.TB, id string) []byte {
	t.Helper()
	return tcWriteCapturedIn(t, tdTcswrite, id)
}

// tcWriteCapturedIn is the first qdisc or class write in the capture of
// row id under the corpus directory dir.
func tcWriteCapturedIn(t testing.TB, dir, id string) []byte {
	t.Helper()
	for _, m := range pcapNlMsgs(t, dir+id+"/ip.pcap") {
		if m.h.Flags&unix.NLM_F_REQUEST == 0 || !IsAdmittedWriteType(m.h.Type) {
			continue
		}
		b := make([]byte, NlMsgHdrSizeCst, NlMsgHdrSizeCst+len(m.body))
		binary.LittleEndian.PutUint32(b[0:], uint32(NlMsgHdrSizeCst+len(m.body)))
		binary.LittleEndian.PutUint16(b[4:], m.h.Type)
		binary.LittleEndian.PutUint16(b[6:], m.h.Flags)
		return append(b, m.body...)
	}
	t.Fatalf("%s: no tc write in the capture", id)
	return nil
}

// tcNest is a TCA_OPTIONS-style nest of type atype around fill.
func tcNest(atype uint16, fill func(*AttrBuilder) error) func(*AttrBuilder) error {
	return func(ab *AttrBuilder) error {
		m, err := ab.BeginNest(atype)
		if err != nil {
			return err
		}
		if err := fill(ab); err != nil {
			return err
		}
		return ab.EndNest(m)
	}
}

// TestBuildTcSchedWrite is the increment-15 kinds' structs and nests,
// through BuildTcWriteRequest, against the requests tc sent for tcswrite
// rows (gotc 18P): each struct's Append and each nest's layout as tc's
// parser writes it (tc/q_{multiq,hfsc,ets,mqprio,cbs,etf}.c at v7.2.0).
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run TestBuildTcSchedWrite
func TestBuildTcSchedWrite(t *testing.T) {
	q := func(kind string, opts func(*AttrBuilder) error) TcWrite {
		return TcWrite{MsgType: unix.RTM_NEWQDISC, Flags: tcAdd, Handle: 0x10000, Parent: tcRoot, Kind: kind, Opts: opts}
	}
	// hfsc class (ec-057): rt m1 2mbit d 10ms m2 1mbit, ls m2 3mbit; rates
	// in bytes/s, d in us, RSC before FSC (q_hfsc.c:150-179).
	hc := TcWrite{MsgType: unix.RTM_NEWTCLASS, Flags: tcAdd, Handle: 0x10010, Parent: 0x10000, Kind: "hfsc", Opts: tcHfscCurves}
	mq := TcMqprioQopt{NumTc: 2, PrioTcMap: [16]uint8{0, 0, 1, 1}, Count: [16]uint16{4, 4}, Offset: [16]uint16{0, 4}}
	tests := []struct {
		description string
		id          string
		w           TcWrite
	}{
		{"positive: drr qdisc sends no TCA_OPTIONS", "ec-001", q("drr", nil)},
		{"positive: multiq sends a zeroed tc_multiq_qopt", "ec-009", q("multiq", tcOpts(TcMultiqQopt{}.Append(nil)))},
		{"positive: hfsc qdisc with no default", "ec-013", q("hfsc", tcOpts(TcHfscQopt{}.Append(nil)))},
		{"positive: hfsc default 10", "ec-014", q("hfsc", tcOpts(TcHfscQopt{Defcls: 0x10}.Append(nil)))},
		// ets: TCA_OPTIONS and its lists carry NLA_F_NESTED (K30); bands as a
		// u8, the strict count only when nonzero.
		{"corner: ets nests are flagged", "ec-018", q("ets", tcNest(TcaOptions|unix.NLA_F_NESTED, func(ab *AttrBuilder) error {
			if err := ab.PutU8(TcaEtsNbands, 3); err != nil {
				return err
			}
			if err := ab.PutU8(TcaEtsNstrict, 1); err != nil {
				return err
			}
			if err := tcNest(TcaEtsQuanta|unix.NLA_F_NESTED, func(ab *AttrBuilder) error {
				for _, v := range []uint32{1500, 3000} {
					if err := ab.PutU32(TcaEtsQuantaBand, v); err != nil {
						return err
					}
				}
				return nil
			})(ab); err != nil {
				return err
			}
			return tcNest(TcaEtsPriomap|unix.NLA_F_NESTED, func(ab *AttrBuilder) error {
				for _, v := range []uint8{2, 1, 0} {
					if err := ab.PutU8(TcaEtsPriomapBand, v); err != nil {
						return err
					}
				}
				return nil
			})(ab)
		}))},
		// mqprio: TCA_OPTIONS is a compat nest; tc sets its rta_len from the
		// aligned tail (q_mqprio.c:251), so the 82-byte header counts as 84.
		{"boundary: mqprio header padded to RTA_ALIGN", "ec-025", q("mqprio", func(ab *AttrBuilder) error {
			m, err := ab.BeginNestData(TcaOptions, mq.Append(nil))
			if err != nil {
				return err
			}
			return ab.EndNest(m)
		})},
		{"positive: cbs PARMS in a plain nest", "ec-034", q("cbs", tcNest(TcaOptions, func(ab *AttrBuilder) error {
			return ab.PutBytes(TcaCbsParms, TcCbsQopt{Hicredit: 30, Locredit: -1470, Idleslope: 20000, Sendslope: -980000}.Append(nil))
		}))},
		// etf: CLOCK_TAI is 11; skip_sock_check is TC_ETF_SKIP_SOCK_CHECK (bit 2).
		{"positive: etf PARMS in a hand-made nest", "ec-040", q("etf", tcNest(TcaOptions, func(ab *AttrBuilder) error {
			return ab.PutBytes(TcaEtfParms, TcEtfQopt{Delta: 300000, Clockid: unix.CLOCK_TAI, Flags: 4}.Append(nil))
		}))},
		{"positive: hfsc class curves in a plain nest", "ec-057", hc},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			want := tcSwriteCaptured(t, tc.id)
			w := tc.w
			w.Ifindex = tcCapturedIfindex(want)
			got, err := BuildTcWriteRequest(&w, 0)
			if err != nil {
				t.Fatal(err)
			}
			if !tcSameRequest(got, want) {
				t.Errorf("request differs\n got %s\nwant %s", hex.EncodeToString(got), hex.EncodeToString(want))
			}
		})
	}
}

// tcHfscCurves is ec-057's TCA_OPTIONS: RSC then FSC.
func tcHfscCurves(ab *AttrBuilder) error {
	m, err := ab.BeginNest(TcaOptions)
	if err != nil {
		return err
	}
	if err := ab.PutBytes(TcaHfscRsc, TcServiceCurve{M1: 250000, D: 10000, M2: 125000}.Append(nil)); err != nil {
		return err
	}
	if err := ab.PutBytes(TcaHfscFsc, TcServiceCurve{M2: 375000}.Append(nil)); err != nil {
		return err
	}
	return ab.EndNest(m)
}

// TestBuildTcSchedWriteAllocs pins an hfsc class request's allocations:
// the attribute buffer and the laid-out message, as for pfifo.
func TestBuildTcSchedWriteAllocs(t *testing.T) {
	w := TcWrite{MsgType: unix.RTM_NEWTCLASS, Flags: tcAdd, Ifindex: 2, Handle: 0x10010, Parent: 0x10000,
		Kind: "hfsc", Opts: tcHfscCurves}
	n := testing.AllocsPerRun(100, func() {
		if _, err := BuildTcWriteRequest(&w, 1); err != nil {
			t.Fatal(err)
		}
	})
	if n > 2 {
		t.Errorf("%v allocations per request, want at most 2", n)
	}
}

// BenchmarkBuildTcSchedWrite is ec-057's hfsc class add.
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run '^$' -bench BuildTcSchedWrite -benchmem
func BenchmarkBuildTcSchedWrite(b *testing.B) {
	w := TcWrite{MsgType: unix.RTM_NEWTCLASS, Flags: tcAdd, Ifindex: 2, Handle: 0x10010, Parent: 0x10000,
		Kind: "hfsc", Opts: tcHfscCurves}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildTcWriteRequest(&w, 1); err != nil {
			b.Fatal(err)
		}
	}
}
