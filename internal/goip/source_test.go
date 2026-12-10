package goip

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// requestHeaderOfType returns the 16 bytes of an nlmsghdr with nlmsg_type set
// and everything else zero.
//
// Hand-built rather than taken from a builder in internal/goip/req, because
// what ReplaySource.Dump reads out of the request is exactly two bytes and a
// length. Calling a real builder here would make the test depend on the
// request encoder's whole surface to assert a property of the replay source.
func requestHeaderOfType(typ uint16) []byte {
	b := make([]byte, xtcpnl.NlMsgHdrSizeCst)
	binary.LittleEndian.PutUint32(b[0:4], uint32(len(b)))
	binary.LittleEndian.PutUint16(b[4:6], typ)
	binary.LittleEndian.PutUint16(b[6:8], uint16(unix.NLM_F_REQUEST|unix.NLM_F_DUMP))
	return b
}

// TestReplaySourceDumpEmptyVsMissing covers the one thing ReplaySource.Dump
// cannot decide from its reply set alone: whether "no replies" means the dump
// came back empty or the fixture is the wrong capture.
//
// The distinction became reachable with the mesh `ip route show dev veth0`
// capture. That device owns no routes, so the dump is answered by NLMSG_DONE
// alone and the real `ip` prints nothing and exits 0. Before this, every empty
// dump was reported as ErrNoReplay, which made the corpus's only empty answer
// unusable as a fixture and would have done the same to any future one.
//
// The discriminator is the REQUEST: if the capture recorded a request of the
// type the caller is sending, the dump happened. See Dump's doc comment for
// why that is used in preference to deriving the GET type from msgType.
//
// go test ./internal/goip/ -run TestReplaySourceDumpEmptyVsMissing
func TestReplaySourceDumpEmptyVsMissing(t *testing.T) {
	tests := []struct {
		description string
		pcap        string
		request     []byte
		msgType     uint16
		wantLen     int
		wantErr     error
	}{
		{
			// The ordinary case, kept first so a failure below can be read as
			// a failure of the new rule rather than of the walk itself.
			description: "positive: a dump with replies returns every one of them",
			pcap:        routeDevPcap,
			request:     requestHeaderOfType(unix.RTM_GETROUTE),
			msgType:     unix.RTM_NEWROUTE,
			wantLen:     7,
		},
		{
			// The case this rule exists for. Four datagrams in the capture:
			// the by-name RTM_GETLINK, its reply, the RTM_GETROUTE dump
			// request, and NLMSG_DONE. The dump is real and its answer is
			// nothing.
			description: "boundary: an empty dump whose request IS recorded returns no bodies and no error",
			pcap:        routeMeshDevPcap,
			request:     requestHeaderOfType(unix.RTM_GETROUTE),
			msgType:     unix.RTM_NEWROUTE,
			wantLen:     0,
		},
		{
			// The case the old unconditional rule was right about, and which
			// must keep working: this capture is of `route show dev` and holds
			// no neighbor traffic at all, so asking it for neighbors is asking
			// the wrong file.
			description: "negative: a type the capture never carries, with no matching request, is a missing fixture",
			pcap:        routeDevPcap,
			request:     requestHeaderOfType(unix.RTM_GETNEIGH),
			msgType:     unix.RTM_NEWNEIGH,
			wantErr:     ErrNoReplay,
		},
		{
			// A caller with no request bytes to offer gets the old behavior,
			// because without the evidence there is nothing to distinguish the
			// two cases and "missing fixture" is the safer of the two to
			// report.
			description: "negative: a nil request falls back to treating an empty result as missing",
			pcap:        routeMeshDevPcap,
			request:     nil,
			msgType:     unix.RTM_NEWROUTE,
			wantErr:     ErrNoReplay,
		},
		{
			// One byte short of an nlmsghdr. Indexing [4:6] on this would
			// panic, so the length test is load-bearing and not defensive
			// decoration.
			description: "boundary: a request one byte short of an nlmsghdr is treated as absent, not read",
			pcap:        routeMeshDevPcap,
			request:     make([]byte, xtcpnl.NlMsgHdrSizeCst-1),
			msgType:     unix.RTM_NEWROUTE,
			wantErr:     ErrNoReplay,
		},
		{
			// The deliberate limit of the rule, stated rather than left to be
			// discovered. The discriminator is "was THIS request recorded",
			// not "is msgType the reply type for this request" — so a caller
			// that paired a GETROUTE request with a neighbor reply type gets
			// an empty result rather than ErrNoReplay.
			//
			// Tightening it would mean deriving the GET type from msgType,
			// which is sound (RTM_FAM depends on the NEW/DEL/GET/SET grouping,
			// include/uapi/linux/rtnetlink.h:211) but replaces direct evidence
			// with an assumption about the enum's layout. No production caller
			// mismatches the pair; every one of them builds the request and
			// names the reply type in the same statement.
			description: "corner: a mismatched request/msgType pair reports empty rather than missing, by design",
			pcap:        routeMeshDevPcap,
			request:     requestHeaderOfType(unix.RTM_GETROUTE),
			msgType:     unix.RTM_NEWNEIGH,
			wantLen:     0,
		},
		{
			// The first message of the `dev` captures is a single-get, not a
			// dump, and its reply is an RTM_NEWLINK. Included so the two
			// transactions in one capture are both shown to be reachable
			// through the same method.
			description: "positive: the single-get reply in the same capture is reachable by its own type",
			pcap:        routeDevPcap,
			request:     requestHeaderOfType(unix.RTM_GETLINK),
			msgType:     unix.RTM_NEWLINK,
			wantLen:     1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			src, err := OpenReplay(tc.pcap)
			if err != nil {
				t.Fatalf("OpenReplay(%s): %v", tc.pcap, err)
			}
			got, err := src.Dump(tc.request, tc.msgType)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v (got %d bodies)", err, tc.wantErr, len(got))
				}
				if got != nil {
					t.Errorf("bodies = %d, want nil alongside the error", len(got))
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != tc.wantLen {
				t.Errorf("bodies = %d, want %d", len(got), tc.wantLen)
			}
		})
	}
}

// TestRefusesDump is the NLMSG_ERROR half of ReplaySource.doneErr: an error
// answer fails a dump only when its echoed header is a dump request of the
// caller's type, so a refused write elsewhere in a capture fails nothing.
// The positive row is the ws addrlabel/err-list-v4 answer, EOPNOTSUPP to
// `ip -4 addrlabel list`'s RTM_GETADDRLABEL dump.
//
// go test ./internal/goip/ -run TestRefusesDump
func TestRefusesDump(t *testing.T) {
	errBody := func(errno int32, typ, flags uint16) []byte {
		b := make([]byte, 4+xtcpnl.NlMsgHdrSizeCst)
		binary.LittleEndian.PutUint32(b[0:4], uint32(errno))
		binary.LittleEndian.PutUint32(b[4:8], uint32(xtcpnl.NlMsgHdrSizeCst))
		binary.LittleEndian.PutUint16(b[8:10], typ)
		binary.LittleEndian.PutUint16(b[10:12], flags)
		return b
	}
	dumpFlags := uint16(unix.NLM_F_REQUEST | unix.NLM_F_DUMP)
	tests := []struct {
		description string
		body        []byte
		reqType     uint16
		expected    bool
	}{
		{"positive: EOPNOTSUPP to an RTM_GETADDRLABEL dump (ws addrlabel/err-list-v4)",
			errBody(-int32(unix.EOPNOTSUPP), unix.RTM_GETADDRLABEL, dumpFlags), unix.RTM_GETADDRLABEL, true},
		{"negative: a refused write of another type is not this dump's",
			errBody(-int32(unix.EEXIST), unix.RTM_NEWADDRLABEL, unix.NLM_F_REQUEST|unix.NLM_F_ACK), unix.RTM_GETADDRLABEL, false},
		{"negative: a refused single-get of the same type, no NLM_F_DUMP, is not a dump",
			errBody(-int32(unix.ENODEV), unix.RTM_GETLINK, unix.NLM_F_REQUEST), unix.RTM_GETLINK, false},
		{"boundary: a body one byte short of the echoed header is not read",
			errBody(-int32(unix.EOPNOTSUPP), unix.RTM_GETADDRLABEL, dumpFlags)[:4+xtcpnl.NlMsgHdrSizeCst-1], unix.RTM_GETADDRLABEL, false},
		{"corner: NLM_F_ROOT alone is half of NLM_F_DUMP and is not a dump",
			errBody(-int32(unix.EOPNOTSUPP), unix.RTM_GETADDRLABEL, unix.NLM_F_REQUEST|unix.NLM_F_ROOT), unix.RTM_GETADDRLABEL, false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := refusesDump(tc.body, tc.reqType); got != tc.expected {
				t.Errorf("refusesDump = %v, want %v", got, tc.expected)
			}
		})
	}
}

// TestOpenNetlinkSocketOptions reads back the netlink options OpenNetlink sets
// to match rtnl_open, none of which an nlmon capture can show.
//
// go test ./internal/goip/ -run TestOpenNetlinkSocketOptions
func TestOpenNetlinkSocketOptions(t *testing.T) {
	s, err := OpenNetlink()
	if err != nil {
		t.Skipf("no NETLINK_ROUTE socket here: %v", err)
	}
	t.Cleanup(func() {
		if cerr := s.Close(); cerr != nil {
			t.Errorf("Close: %v", cerr)
		}
	})
	tests := []struct {
		description string
		opt         int
		expected    int
	}{
		{"positive: NETLINK_EXT_ACK is on, as lib/libnetlink.c:222 sets it", unix.NETLINK_EXT_ACK, 1},
		{"positive: NETLINK_GET_STRICT_CHK is on, as ip.c sets it", unix.NETLINK_GET_STRICT_CHK, 1},
		{"corner: NETLINK_CAP_ACK stays off, so a refusal echoes the request as ip's does", unix.NETLINK_CAP_ACK, 0},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, gerr := unix.GetsockoptInt(s.fd, unix.SOL_NETLINK, tc.opt)
			if gerr != nil {
				t.Fatalf("getsockopt: %v", gerr)
			}
			if got != tc.expected {
				t.Errorf("option %d = %d, want %d", tc.opt, got, tc.expected)
			}
		})
	}
}
