//go:build gotc_write

package xtcpnl

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// tcActPutRaw writes TCA_ACT_TAB with a payload as captured: an add's tab
// is parse_action's (gotc 22W), so here it is tc's own bytes, and the case
// checks the header, the tcamsg and the flags around it.
func tcActPutRaw(tab []byte) func(ab *AttrBuilder) error {
	return func(ab *AttrBuilder) error { return ab.PutBytes(TcaRootTab, tab) }
}

func tcActRefs(kind string, n int) []TcActRef {
	acts := make([]TcActRef, n)
	for i := range acts {
		acts[i] = TcActRef{Kind: kind, Index: uint32(i + 1)}
	}
	return acts
}

// TestBuildTcActionWriteRequest is each do_action write verb against the
// request tc 7.2.0 sent in a tcactwrite row (gotc 22P): add, change and
// replace around tc's own TAB, delete and flush built in full.
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run TestBuildTcActionWriteRequest
func TestBuildTcActionWriteRequest(t *testing.T) {
	const ack = unix.NLM_F_ACK
	tab := func(id string) []byte {
		req := tcActCapturedReq(t, id)
		return tcAttr(t, req[NlMsgHdrSizeCst+TcaMsgSizeCst:], TcaRootTab)
	}
	tests := []struct {
		description string
		id          string // the tcactwrite row whose request is expected
		msgType     uint16
		flags       uint16
		attrs       func(ab *AttrBuilder) error
	}{
		{"positive: add (EXCL|CREATE)", "ec-001", unix.RTM_NEWACTION,
			unix.NLM_F_EXCL | unix.NLM_F_CREATE | ack, tcActPutRaw(tab("ec-001"))},
		{"positive: change (CREATE|REPLACE)", "ec-002", unix.RTM_NEWACTION,
			unix.NLM_F_CREATE | unix.NLM_F_REPLACE | ack, tcActPutRaw(tab("ec-002"))},
		{"positive: replace (CREATE|REPLACE, as change)", "ec-003", unix.RTM_NEWACTION,
			unix.NLM_F_CREATE | unix.NLM_F_REPLACE | ack, tcActPutRaw(tab("ec-003"))},
		{"positive: delete police index 1", "ec-005", unix.RTM_DELACTION, ack,
			func(ab *AttrBuilder) error { return PutTcActDeleteTab(ab, []TcActRef{{"police", 1}}) }},
		{"positive: flush police (NLM_F_ROOT, TAB holding KIND only)", "ec-006", unix.RTM_DELACTION,
			unix.NLM_F_ROOT | ack, func(ab *AttrBuilder) error { return PutTcActFlushAttrs(ab, "police", false, 0) }},
		{"positive: delete gact and police in one request", "ec-234", unix.RTM_DELACTION, ack,
			func(ab *AttrBuilder) error {
				return PutTcActDeleteTab(ab, []TcActRef{{"gact", 1}, {"police", 1}})
			}},
		{"boundary: a delete of 33 actions, every one sent (W179)", "ec-231", unix.RTM_DELACTION, ack,
			func(ab *AttrBuilder) error { return PutTcActDeleteTab(ab, tcActRefs("gact", 33)) }},
		{"corner: delete with index 0 sends no INDEX (W178)", "ng-085", unix.RTM_DELACTION, ack,
			func(ab *AttrBuilder) error { return PutTcActDeleteTab(ab, []TcActRef{{"gact", 0}}) }},
		{"corner: an empty TAB add (`actions add action get`, W177)", "ec-236", unix.RTM_NEWACTION,
			unix.NLM_F_EXCL | unix.NLM_F_CREATE | ack, func(ab *AttrBuilder) error {
				n, err := ab.BeginNest(TcaRootTab)
				if err != nil {
					return err
				}
				return ab.EndNest(n)
			}},
		{"corner: flush since 1000 sends TIME_DELTA (W180)", "ec-237", unix.RTM_DELACTION,
			unix.NLM_F_ROOT | ack, func(ab *AttrBuilder) error { return PutTcActFlushAttrs(ab, "gact", false, 1000) }},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			want := tcActCapturedReq(t, tc.id)
			got, err := BuildTcActionWriteRequest(tc.msgType, tc.flags, 0, tc.attrs)
			if err != nil {
				t.Fatal(err)
			}
			if !tcSameRequest(got, want) {
				t.Errorf("request\n got % x\nwant % x", got, want)
			}
		})
	}
}

// TestBuildTcActionWriteRequestRefusals is the builder's refusals and its
// bound: the type check, the MAX_MSG room to the byte, and the header.
//
// go test -tags gotc_write ./pkg/xtcpnl/ -run TestBuildTcActionWriteRequestRefusals
func TestBuildTcActionWriteRequestRefusals(t *testing.T) {
	fill := func(n int) func(ab *AttrBuilder) error {
		return func(ab *AttrBuilder) error { return ab.PutBytes(TcaRootTab, make([]byte, n)) }
	}
	tests := []struct {
		description string
		msgType     uint16
		attrs       func(ab *AttrBuilder) error
		expected    error
		expectedLen int // nlmsg_len when built
	}{
		{"negative: RTM_GETACTION belongs on BuildTcActionGet", unix.RTM_GETACTION, nil, ErrTcActionWriteType, 0},
		{"negative: RTM_NEWTFILTER belongs on BuildTcWriteRequest", unix.RTM_NEWTFILTER, nil, ErrTcActionWriteType, 0},
		{"negative: an error from attrs is returned", unix.RTM_NEWACTION,
			func(*AttrBuilder) error { return ErrAttrTooLong }, ErrAttrTooLong, 0},
		{"boundary: a TAB filling MAX_MSG to the byte", unix.RTM_NEWACTION,
			fill(TcActWriteRoomCst - RTAttrSizeCst), nil, TcActMaxMsgCst},
		{"boundary: one byte over MAX_MSG (addattr_l ERROR in tc)", unix.RTM_NEWACTION,
			fill(TcActWriteRoomCst - RTAttrSizeCst + 1), ErrAttrNoSpace, 0},
		{"corner: no attributes is the 20-byte header and tcamsg", unix.RTM_DELACTION, nil, nil, tcaReqHdrCst},
		{"corner: the header is tcamsg (4), not tcmsg (20)", unix.RTM_NEWACTION, fill(0), nil,
			tcaReqHdrCst + RTAttrSizeCst},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, err := BuildTcActionWriteRequest(tc.msgType, 0, 1, tc.attrs)
			if tc.expected != nil {
				if !errors.Is(err, tc.expected) || got != nil {
					t.Fatalf("got (%d bytes, %v), want (nil, %v)", len(got), err, tc.expected)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != tc.expectedLen || FamilyHdrLen(tc.msgType) != TcaMsgSizeCst {
				t.Errorf("len %d (FamilyHdrLen %d), want %d (4)", len(got), FamilyHdrLen(tc.msgType), tc.expectedLen)
			}
			if got[NlMsgHdrSizeCst] != unix.AF_UNSPEC {
				t.Errorf("tca_family = %d, want AF_UNSPEC", got[NlMsgHdrSizeCst])
			}
		})
	}
	// PutTcActDeleteTab cuts a kind to 15 bytes, as tc's strncpy does.
	t.Run("corner: a 16-byte kind is sent as its first 15", func(t *testing.T) {
		got, err := BuildTcActionWriteRequest(unix.RTM_DELACTION, 0, 1, func(ab *AttrBuilder) error {
			return PutTcActDeleteTab(ab, []TcActRef{{strings.Repeat("k", 16), 1}})
		})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(got), strings.Repeat("k", 16)) || !strings.Contains(string(got), strings.Repeat("k", 15)) {
			t.Errorf("request % x", got)
		}
	})
}

// TestBuildTcActionWriteAllocs pins the allocations per request: the
// attribute buffer and the laid-out message.
func TestBuildTcActionWriteAllocs(t *testing.T) {
	acts := []TcActRef{{"gact", 1}}
	attrs := func(ab *AttrBuilder) error { return PutTcActDeleteTab(ab, acts) }
	n := testing.AllocsPerRun(100, func() {
		if _, err := BuildTcActionWriteRequest(unix.RTM_DELACTION, unix.NLM_F_ACK, 1, attrs); err != nil {
			t.Fatal(err)
		}
	})
	if n > 2 {
		t.Errorf("%v allocations per request, want at most 2", n)
	}
}

// BenchmarkBuildTcActionWriteRequest builds a one-action delete.
func BenchmarkBuildTcActionWriteRequest(b *testing.B) {
	acts := []TcActRef{{"gact", 1}}
	attrs := func(ab *AttrBuilder) error { return PutTcActDeleteTab(ab, acts) }
	b.ReportAllocs()
	for b.Loop() {
		if _, err := BuildTcActionWriteRequest(unix.RTM_DELACTION, unix.NLM_F_ACK, 1, attrs); err != nil {
			b.Fatal(err)
		}
	}
}
