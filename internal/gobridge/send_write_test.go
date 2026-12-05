//go:build gobridge_write

package gobridge

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// setlinkReq is a bare RTM_SETLINK for PF_BRIDGE ifindex, REQUEST|ACK:
// 16 bytes of nlmsghdr and 16 of ifinfomsg.
func setlinkReq(t *testing.T, seq, ifindex uint32) []byte {
	t.Helper()
	ifi := make([]byte, 16)
	ifi[0] = unix.AF_BRIDGE
	copy(ifi[4:8], u32(ifindex))
	req, err := xtcpnl.BuildWriteRequest(unix.RTM_SETLINK, unix.NLM_F_ACK, seq, ifi, nil)
	if err != nil {
		t.Fatalf("BuildWriteRequest: %v", err)
	}
	return req
}

// ackTLV is an NLMSG_ERROR with errno and an extack message, capped.
func ackTLV(errno unix.Errno, msg string) Msg {
	body := cat(u32(negErrno(errno)), make([]byte, nlHeaderLen),
		at(unix.NLMSGERR_ATTR_MSG, append([]byte(msg), 0)...))
	return Msg{Type: unix.NLMSG_ERROR, Flags: unix.NLM_F_ACK_TLVS | unix.NLM_F_CAPPED, Body: body}
}

// TestGobridgeWriteOut is deliverWrite: the kernel socket's path goes to
// GOBRIDGE_WRITE_OUT or is ErrWriteNotApplied, never to the socket (fd -1
// would fail the send); a replay answers with the recorded ack and leaves
// the file alone.
func TestGobridgeWriteOut(t *testing.T) {
	ptr := func(s string) *string { return &s }
	unwritable := filepath.Join(t.TempDir(), "nonexistent", "x")
	type want struct {
		err    error    // errors.Is; nil for success
		rc     int      // retCode, when err is nil and the write NAKed; 0 otherwise
		stderr string   // the NAK's report
		file   []uint32 // the seqs the file holds, in order; nil: file untouched
	}
	tests := []struct {
		description string
		env         *string // GOBRIDGE_WRITE_OUT: nil unset, "f" the test's file
		junk        bool    // the file starts with junk
		live        bool    // a LiveSource, else a replay
		replies     []Reply
		seqs        []uint32 // one write each
		buildErr    error
		expected    want
	}{
		// Positive.
		{"positive: a live write goes to the file, not the socket", ptr("f"), false, true, nil,
			[]uint32{1}, nil, want{file: []uint32{1}}},
		{"positive: a batch's writes append in order", ptr("f"), false, true, nil,
			[]uint32{1, 2, 3}, nil, want{file: []uint32{1, 2, 3}}},
		{"positive: a replay ack is success", nil, false, false, []Reply{rep(nlErr(0))},
			[]uint32{1}, nil, want{}},
		// Negative.
		{"negative: GOBRIDGE_WRITE_OUT unset is ErrWriteNotApplied", nil, false, true, nil,
			[]uint32{1}, nil, want{err: ErrWriteNotApplied}},
		{"negative: GOBRIDGE_WRITE_OUT empty is ErrWriteNotApplied", ptr(""), false, true, nil,
			[]uint32{1}, nil, want{err: ErrWriteNotApplied}},
		{"negative: an unwritable path is gobridge's error", &unwritable, false, true, nil,
			[]uint32{1}, nil, want{err: fs.ErrNotExist}},
		{"negative: a replay NAK is -1 with rtnl_talk's report", nil, false, false, []Reply{rep(nlErr(unix.EOPNOTSUPP))},
			[]uint32{1}, nil, want{rc: -1, stderr: "RTNETLINK answers: Operation not supported\n"}},
		{"negative: a replay extack NAK prints the extack instead", nil, false, false,
			[]Reply{rep(ackTLV(unix.EBUSY, "Can't modify MST state when MST is disabled"))},
			[]uint32{1}, nil, want{rc: -1, stderr: "Error: Can't modify MST state when MST is disabled.\n"}},
		{"negative: a build error is not implemented, nothing written", ptr("f"), false, true, nil,
			[]uint32{1}, xtcpnl.ErrNotAnAdmittedWrite, want{err: errNotImplemented}},
		// Boundary.
		{"boundary: the run's first write truncates junk", ptr("f"), true, true, nil,
			[]uint32{7}, nil, want{file: []uint32{7}}},
		// Corner.
		{"corner: a replay never touches the file, even with the variable set", ptr("f"), true, false,
			[]Reply{rep(nlErr(0))}, []uint32{1}, nil, want{file: []uint32{}}},
		{"corner: a replay with nothing scripted returns the source's error", nil, false, false, nil,
			[]uint32{1}, nil, want{err: errScript}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "w.bin")
			junk := []byte("junk from an earlier run")
			if tc.junk {
				if err := os.WriteFile(path, junk, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			switch {
			case tc.env == nil:
				t.Setenv(writeOutEnvCst, "")
				if err := os.Unsetenv(writeOutEnvCst); err != nil {
					t.Fatal(err)
				}
			case *tc.env == "f":
				t.Setenv(writeOutEnvCst, path)
			default:
				t.Setenv(writeOutEnvCst, *tc.env)
			}
			var errb bytes.Buffer
			r := &runner{stderr: &errb}
			if tc.live {
				r.src = &LiveSource{fd: -1}
			} else {
				r.src = &fakeSource{replies: tc.replies}
			}
			var err error
			for _, seq := range tc.seqs {
				if err = r.deliverWrite(setlinkReq(t, seq, 4), tc.buildErr); err != nil {
					break
				}
			}

			var rc retCode
			switch {
			case tc.expected.err != nil:
				if !errors.Is(err, tc.expected.err) {
					t.Fatalf("err %v, want %v", err, tc.expected.err)
				}
			case tc.expected.rc != 0:
				if !errors.As(err, &rc) || int(rc) != tc.expected.rc {
					t.Fatalf("err %v, want retCode(%d)", err, tc.expected.rc)
				}
			case err != nil:
				t.Fatalf("err %v, want nil", err)
			}
			if errb.String() != tc.expected.stderr {
				t.Errorf("stderr %q, want %q", errb.String(), tc.expected.stderr)
			}

			got, rerr := os.ReadFile(path)
			switch {
			case tc.expected.file == nil:
				if !errors.Is(rerr, fs.ErrNotExist) {
					t.Errorf("file %q %v, want none", got, rerr)
				}
			case len(tc.expected.file) == 0:
				if !bytes.Equal(got, junk) {
					t.Errorf("file %q, want the junk untouched", got)
				}
			default:
				var wantb []byte
				for _, s := range tc.expected.file {
					wantb = append(wantb, setlinkReq(t, s, 4)...)
				}
				if !bytes.Equal(got, wantb) {
					t.Errorf("file\n got  %x\n want %x", got, wantb)
				}
			}
		})
	}
}
