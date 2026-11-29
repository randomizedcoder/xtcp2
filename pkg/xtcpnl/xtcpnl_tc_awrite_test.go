//go:build gotc_write

package xtcpnl

import (
	"encoding/hex"
	"testing"

	"golang.org/x/sys/unix"
)

const tdTcawrite = "testdata/7_3_1/ws/tcawrite/"

// tcKV is one u32 attribute: its type and value.
type tcKV struct {
	t uint16
	v uint32
}

// tcU32s puts each attribute as a u32, in order.
func tcU32s(ab *AttrBuilder, kv ...tcKV) error {
	for _, a := range kv {
		if err := ab.PutU32(a.t, a.v); err != nil {
			return err
		}
	}
	return nil
}

// tcRedLike is red's or choke's TCA_OPTIONS as q_red.c:181-197 and
// q_choke.c:166-176 lay it out: PARMS, STAB (256 bytes), MAX_P, then, for
// red only, FLAGS as an nla_bitfield32 (value, TC_RED_SUPPORTED_FLAGS).
// The stab bytes are tc_red_eval_idle_damping's output, gotc's job, so the
// test takes them from the capture; the layout is what is under test.
func tcRedLike(q TcRedQopt, stab []byte, maxP uint32, flags *uint32) func(*AttrBuilder) error {
	return tcNest(TcaOptions, func(ab *AttrBuilder) error {
		if err := ab.PutBytes(TcaRedParms, q.Append(nil)); err != nil {
			return err
		}
		if err := ab.PutBytes(TcaRedStab, stab); err != nil {
			return err
		}
		if err := ab.PutU32(TcaRedMaxP, maxP); err != nil {
			return err
		}
		if flags == nil {
			return nil
		}
		return ab.PutBytes(TcaRedFlags, AppendNlaBitfield32(nil, *flags, 0x0f))
	})
}

// tcStab is the 256-byte STAB attribute payload in a captured red/choke
// request: it follows the 4-byte kind header, the options header and PARMS.
func tcStab(t *testing.T, req []byte) []byte {
	t.Helper()
	for i := 36; i+4+256 <= len(req); i += 4 {
		if req[i] == 0x04 && req[i+1] == 0x01 && uint16(req[i+2]) == TcaRedStab && req[i+3] == 0 {
			return req[i+4 : i+4+256]
		}
	}
	t.Fatal("no STAB in the capture")
	return nil
}

// TestBuildTcAqmWrite is the increment-16 kinds' structs and attribute
// layouts, through BuildTcWriteRequest, against the requests tc sent for
// tcawrite rows (gotc 19P): tc/q_{red,choke,gred,sfb,codel,pie,hhf,cake,
// plug}.c at v7.2.0, with attribute widths from tc's addattr calls.
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run TestBuildTcAqmWrite
func TestBuildTcAqmWrite(t *testing.T) {
	q := func(kind string, opts func(*AttrBuilder) error) TcWrite {
		return TcWrite{MsgType: unix.RTM_NEWQDISC, Flags: tcAdd, Handle: 0x10000, Parent: tcRoot, Kind: kind, Opts: opts}
	}
	var f0, f3 uint32 = 0, TcRedEcn | TcRedHarddrop
	red := TcRedQopt{Limit: 400000, QthMin: 30000, QthMax: 90000, Wlog: 5, Plog: 22, ScellLog: 15}
	choke := TcRedQopt{Limit: 1000, QthMin: 83, QthMax: 250, Wlog: 6, Plog: 23, ScellLog: 16}
	tests := []struct {
		description string
		id          string
		stab        bool // the request carries a STAB taken from the capture
		w           func(stab []byte) TcWrite
		expected    string
	}{
		{"positive: red PARMS, STAB, MAX_P and an empty FLAGS bitfield", "ec-001", true,
			func(s []byte) TcWrite { return q("red", tcRedLike(red, s, 0x051eb851, &f0)) }, "match"},
		{"corner: red ecn harddrop in FLAGS' value, not in PARMS' flags byte", "ec-002", true,
			func(s []byte) TcWrite { return q("red", tcRedLike(red, s, 0x051eb851, &f3)) }, "match"},
		{"positive: choke sends no FLAGS", "ec-015", true,
			func(s []byte) TcWrite { return q("choke", tcRedLike(choke, s, 0x051eb851, nil)) }, "match"},
		{"positive: gred setup sends only DPS", "ec-009", false, func([]byte) TcWrite {
			return q("gred", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return ab.PutBytes(TcaGredDps, TcGredSopt{DPs: 4}.Append(nil))
			}))
		}, "match"},
		{"positive: sfb PARMS with the user's fields", "ec-022", false, func([]byte) TcWrite {
			return q("sfb", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return ab.PutBytes(TcaSfbParms, TcSfbQopt{RehashInterval: 600000, WarmupTime: 60000, Max: 25, BinSize: 20,
					Increment: 0x21, Decrement: 3, Limit: 100, PenaltyRate: 10, PenaltyBurst: 20}.Append(nil))
			}))
		}, "match"},
		{"positive: codel u32s in tc's order (limit, interval, target)", "ec-028", false, func([]byte) TcWrite {
			return q("codel", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaCodelLimit, 500}, tcKV{TcaCodelInterval, 50000}, tcKV{TcaCodelTarget, 4000}, tcKV{TcaCodelEcn, 1}, tcKV{TcaCodelCeThreshold, 2000})
			}))
		}, "match"},
		{"positive: pie u32s, flags as u32 1", "ec-034", false, func([]byte) TcWrite {
			return q("pie", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaPieLimit, 500}, tcKV{TcaPieTupdate, 20000}, tcKV{TcaPieTarget, 10000}, tcKV{TcaPieAlpha, 2}, tcKV{TcaPieBeta, 20}, tcKV{TcaPieEcn, 1}, tcKV{TcaPieBytemode, 1}, tcKV{TcaPieDqRateEstimator, 1})
			}))
		}, "match"},
		{"positive: hhf u32s", "ec-046", false, func([]byte) TcWrite {
			return q("hhf", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaHhfBacklogLimit, 500}, tcKV{TcaHhfQuantum, 1514}, tcKV{TcaHhfHhFlowsLimit, 1024}, tcKV{TcaHhfResetTimeout, 50000}, tcKV{TcaHhfAdmitBytes, 65536}, tcKV{TcaHhfEvictTimeout, 500000}, tcKV{TcaHhfNonHhWeight, 4})
			}))
		}, "match"},
		{"positive: cake ethernet sends OVERHEAD 38 and MPU 84", "ec-062", false, func([]byte) TcWrite {
			return q("cake", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaCakeOverhead, 38}, tcKV{TcaCakeMpu, 84})
			}))
		}, "match"},
		{"boundary: cake lan sends RTT 1000 and TARGET 50", "ec-064", false, func([]byte) TcWrite {
			return q("cake", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaCakeRtt, 1000}, tcKV{TcaCakeTarget, 50})
			}))
		}, "match"},
		{"positive: plug limit as a bare tc_plug_qopt", "ec-089", false, func([]byte) TcWrite {
			return q("plug", tcOpts(TcPlugQopt{Action: TcqPlugLimitCst, Limit: 1000}.Append(nil)))
		}, "match"},
		{"negative: codel attrs swapped differ from tc's bytes", "ec-028", false, func([]byte) TcWrite {
			return q("codel", tcNest(TcaOptions, func(ab *AttrBuilder) error {
				return tcU32s(ab, tcKV{TcaCodelInterval, 50000}, tcKV{TcaCodelLimit, 500}, tcKV{TcaCodelTarget, 4000}, tcKV{TcaCodelEcn, 1}, tcKV{TcaCodelCeThreshold, 2000})
			}))
		}, "differ"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			want := tcWriteCapturedIn(t, tdTcawrite, tc.id)
			var stab []byte
			if tc.stab {
				stab = tcStab(t, want)
			}
			w := tc.w(stab)
			w.Ifindex = tcCapturedIfindex(want)
			got, err := BuildTcWriteRequest(&w, 0)
			if err != nil {
				t.Fatal(err)
			}
			if same := tcSameRequest(got, want); same != (tc.expected == "match") {
				t.Errorf("expected %s\n got %s\nwant %s", tc.expected, hex.EncodeToString(got), hex.EncodeToString(want))
			}
		})
	}
}

// tcCodelOpts is ec-028's TCA_OPTIONS.
func tcCodelOpts(ab *AttrBuilder) error {
	return tcNest(TcaOptions, func(ab *AttrBuilder) error {
		return tcU32s(ab, tcKV{TcaCodelLimit, 500}, tcKV{TcaCodelInterval, 50000}, tcKV{TcaCodelTarget, 4000}, tcKV{TcaCodelEcn, 1}, tcKV{TcaCodelCeThreshold, 2000})
	})(ab)
}

// TestBuildTcAqmWriteAllocs pins a codel request's allocations: the
// attribute buffer and the laid-out message, as for hfsc.
func TestBuildTcAqmWriteAllocs(t *testing.T) {
	w := TcWrite{MsgType: unix.RTM_NEWQDISC, Flags: tcAdd, Ifindex: 2, Handle: 0x10000, Parent: tcRoot,
		Kind: "codel", Opts: tcCodelOpts}
	n := testing.AllocsPerRun(100, func() {
		if _, err := BuildTcWriteRequest(&w, 1); err != nil {
			t.Fatal(err)
		}
	})
	if n > 2 {
		t.Errorf("%v allocations per request, want at most 2", n)
	}
}

// BenchmarkBuildTcAqmWrite is ec-028's codel add.
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run '^$' -bench BuildTcAqmWrite -benchmem
func BenchmarkBuildTcAqmWrite(b *testing.B) {
	w := TcWrite{MsgType: unix.RTM_NEWQDISC, Flags: tcAdd, Ifindex: 2, Handle: 0x10000, Parent: tcRoot,
		Kind: "codel", Opts: tcCodelOpts}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildTcWriteRequest(&w, 1); err != nil {
			b.Fatal(err)
		}
	}
}
