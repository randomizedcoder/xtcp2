package gobridge

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// reqHdr is a bare nlmsghdr of the type, the length isGetRequest needs.
func reqHdr(typ uint16) []byte {
	b := make([]byte, nlHeaderLen)
	binary.LittleEndian.PutUint32(b[0:4], nlHeaderLen)
	binary.LittleEndian.PutUint16(b[4:6], typ)
	return b
}

// TestGobridgeIsGetRequest is the kernel socket's guard: only RTM_GET*
// goes out, whatever the build.
func TestGobridgeIsGetRequest(t *testing.T) {
	tests := []struct {
		description string
		req         []byte
		expected    bool
	}{
		// Positive: every get gobridge's reads send.
		{"positive: RTM_GETLINK (ll_init_map, link and mst show)", reqHdr(unix.RTM_GETLINK), true},
		{"positive: RTM_GETNEIGH (fdb show and get)", reqHdr(unix.RTM_GETNEIGH), true},
		{"positive: RTM_GETMDB (mdb show and get)", reqHdr(unix.RTM_GETMDB), true},
		{"positive: RTM_GETVLAN (vlan show -d, global show)", reqHdr(unix.RTM_GETVLAN), true},
		{"positive: RTM_GETTUNNEL (vni show)", reqHdr(unix.RTM_GETTUNNEL), true},
		// Negative: the writes bridge sends.
		{"negative: RTM_SETLINK (link set, mst set)", reqHdr(unix.RTM_SETLINK), false},
		{"negative: RTM_NEWNEIGH (fdb add)", reqHdr(unix.RTM_NEWNEIGH), false},
		{"negative: RTM_DELMDB (mdb del)", reqHdr(unix.RTM_DELMDB), false},
		{"negative: RTM_NEWVLAN (vlan global set)", reqHdr(unix.RTM_NEWVLAN), false},
		// Boundary.
		{"boundary: type 0 is under RTM_BASE", reqHdr(0), false},
		{"boundary: type 0xffff (3 mod 4)", reqHdr(0xffff), false},
		{"boundary: type 0xfffe (2 mod 4) passes the arithmetic", reqHdr(0xfffe), true},
		{"boundary: RTM_BASE-2 (14) is 2 mod 4 but under RTM_BASE", reqHdr(unix.RTM_BASE - 2), false},
		// Corner.
		{"corner: a request one byte short of a header", make([]byte, nlHeaderLen-1), false},
		{"corner: an empty request", nil, false},
		{"corner: NLMSG_DONE (3)", reqHdr(unix.NLMSG_DONE), false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			if got := isGetRequest(tc.req); got != tc.expected {
				t.Errorf("isGetRequest = %t, want %t", got, tc.expected)
			}
		})
	}
}

// TestGobridgeLiveTalkRefusesWrites is the guard in LiveSource.Talk: a
// write is refused before the send. The fd is -1, so a send would fail
// with EBADF instead of the refusal.
func TestGobridgeLiveTalkRefusesWrites(t *testing.T) {
	tests := []struct {
		description string
		req         []byte
		expected    string // a substring of the error
	}{
		{"positive: RTM_GETLINK reaches the send (EBADF on fd -1)", reqHdr(unix.RTM_GETLINK), "send:"},
		{"negative: RTM_SETLINK is refused unsent", reqHdr(unix.RTM_SETLINK), "refusing to send"},
		{"negative: RTM_DELNEIGH is refused unsent", reqHdr(unix.RTM_DELNEIGH), "refusing to send"},
		{"boundary: a short request is refused unsent", make([]byte, 4), "refusing to send"},
		{"corner: an empty request is refused unsent", nil, "refusing to send"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			s := &LiveSource{fd: -1}
			_, err := s.Talk(tc.req)
			if !errors.Is(err, errLive) || !strings.Contains(err.Error(), tc.expected) {
				t.Errorf("Talk = %v, want errLive containing %q", err, tc.expected)
			}
		})
	}
}

// TestGobridgeWriteRefusedUntagged is the default build: link set, mst set,
// the vlan writes, the vni writes and the fdb writes are refused by name
// after ll_init_map's one dump, as before increment 26.
func TestGobridgeWriteRefusedUntagged(t *testing.T) {
	if writesBuilt {
		t.Skip("gobridge_write lays out the writes")
	}
	type want struct {
		stderr   string
		rc, reqs int
		stdout   bool // anything printed
	}
	const linkSet = "gobridge: not implemented: bridge link set\n"
	const mstSet = "gobridge: not implemented: bridge mst set\n"
	const vlanSet = "gobridge: not implemented: bridge vlan set\n"
	fdbRefused := func(word string) string { return "gobridge: not implemented: bridge fdb " + word + "\n" }
	tests := []struct {
		description string
		args        string
		expected    want
	}{
		{"positive: link set", "link set dev d1 cost 5", want{linkSet, 255, 1, false}},
		{"positive: mst set", "mst set dev d1 msti 5 state 3", want{mstSet, 255, 1, false}},
		{"positive: vlan add is refused by name", "vlan add dev d1 vid 10", want{"gobridge: not implemented: bridge vlan add\n", 255, 1, false}},
		{"positive: vlan del", "vlan del dev d1 vid 10", want{"gobridge: not implemented: bridge vlan del\n", 255, 1, false}},
		{"positive: vlan set", "vlan set dev d1 vid 10 state 3", want{vlanSet, 255, 1, false}},
		{"positive: vlan global set", "vlan global set dev br0 vid 10 mcast_snooping 1", want{"gobridge: not implemented: bridge vlan global set\n", 255, 1, false}},
		{"positive: vlan a, a prefix, is echoed as typed", "vlan a dev d1 vid 10", want{"gobridge: not implemented: bridge vlan a\n", 255, 1, false}},
		{"negative: link change is set's alias", "link change dev d1 hairpin on", want{linkSet, 255, 1, false}},
		{"negative: a write with bad words is still refused, not parsed", "link set dev d1 bogus", want{linkSet, 255, 1, false}},
		{"negative: vlan show still works", "vlan show", want{"", 0, 2, true}},
		{"boundary: link set with no words", "link set", want{linkSet, 255, 1, false}},
		{"boundary: link s is set by prefix", "link s dev d1", want{linkSet, 255, 1, false}},
		{"boundary: vlan s is show, matched before set", "vlan s", want{"", 0, 2, true}},
		{"boundary: vlan se is set", "vlan se dev d1 vid 10", want{vlanSet, 255, 1, false}},
		{"corner: mst s is set, matched before show (B88)", "mst s dev d1 msti 5 state 3", want{mstSet, 255, 1, false}},
		{"corner: vlan global se is not set: vlan usage (B21)", "vlan global se dev br0 vid 10", want{"", 255, 1, false}},
		{"positive: vni add is refused by name", "vni add dev vx0 vni 10", want{"gobridge: not implemented: bridge vni add\n", 255, 1, false}},
		{"positive: vni del", "vni del dev vx0 vni 10", want{"gobridge: not implemented: bridge vni del\n", 255, 1, false}},
		{"positive: vni delete, del's synonym, is echoed as typed", "vni delete dev vx0 vni 10", want{"gobridge: not implemented: bridge vni delete\n", 255, 1, false}},
		// The fake's second reply is a link dump, which vni show reports
		// line by line, as bridge does: the show path ran and sent its dump.
		{"negative: vni show still works", "vni show", want{strings.Repeat("Unknown vni tunnel rtm msg: 00000028 00000010 00000002\n", 3) +
			"Unknown vni tunnel rtm msg: 0000002c 00000010 00000002\n", 0, 2, true}},
		{"boundary: vni a is no prefix of add (strcmp)", "vni a dev vx0 vni 10", want{"Command \"a\" is unknown, try \"bridge vni help\".\n", 255, 1, false}},
		{"corner: vni help is vni usage", "vni help", want{"", 255, 1, false}},
		{"corner: -force -batch, a refusal ends the batch", "-force -batch -", want{mstSet, 255, 1, false}},
		{"positive: fdb add is refused by name", "fdb add 02:00:00:00:00:01 dev d1", want{fdbRefused("add"), 255, 1, false}},
		{"positive: fdb append", "fdb append 02:00:00:00:00:01 dev d1", want{fdbRefused("append"), 255, 1, false}},
		{"positive: fdb replace", "fdb replace 02:00:00:00:00:01 dev d1", want{fdbRefused("replace"), 255, 1, false}},
		{"positive: fdb del", "fdb del 02:00:00:00:00:01 dev d1", want{fdbRefused("del"), 255, 1, false}},
		{"positive: fdb delete", "fdb delete 02:00:00:00:00:01 dev d1", want{fdbRefused("delete"), 255, 1, false}},
		{"positive: fdb flush", "fdb flush dev br0", want{fdbRefused("flush"), 255, 1, false}},
		// As for vni show: fdb show reports the fake's link dump line by line.
		{"negative: fdb show still works", "fdb show", want{strings.Repeat("Not RTM_NEWNEIGH: 00000028 00000010 00000002\n", 3) +
			"Not RTM_NEWNEIGH: 0000002c 00000010 00000002\n", 0, 2, false}},
		{"negative: fdb with bad words is still refused, not parsed", "fdb add bogus", want{fdbRefused("add"), 255, 1, false}},
		{"boundary: fdb a is add (matched first), echoed as typed", "fdb a 02:00:00:00:00:01 dev d1", want{fdbRefused("a"), 255, 1, false}},
		{"boundary: fdb ap is append", "fdb ap 02:00:00:00:00:01 dev d1", want{fdbRefused("ap"), 255, 1, false}},
		{"boundary: fdb d is delete", "fdb d 02:00:00:00:00:01 dev d1", want{fdbRefused("d"), 255, 1, false}},
		{"boundary: fdb add with no words", "fdb add", want{fdbRefused("add"), 255, 1, false}},
		{"corner: fdb flush is strcmp: fl is unknown", "fdb fl dev br0", want{"Command \"fl\" is unknown, try \"bridge fdb help\".\n", 255, 1, false}},
		{"corner: fdb flush with no words", "fdb flush", want{fdbRefused("flush"), 255, 1, false}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			src := &fakeSource{replies: []Reply{cache(), cache()}}
			var out, errb bytes.Buffer
			cfg := config{src: src, stdin: strings.NewReader("mst set dev d1 msti 5 state 3\nlink show\n")}
			rc := run(cfg, strings.Fields(tc.args), &out, &errb)
			got := want{errb.String(), rc, len(src.reqs), out.Len() != 0}
			if strings.HasPrefix(got.stderr, "Usage: bridge vlan") || strings.HasPrefix(got.stderr, "Usage: bridge vni") {
				got.stderr = "" // the usage text is vlan's and vni's own tests'
			}
			if got != tc.expected {
				t.Errorf("bridge %s\n got  %#v stdout %q\n want %#v", tc.args, got, out.String(), tc.expected)
			}
		})
	}
}

// TestGobridgeLiveSourceSockopts holds the live socket to bridge's: extended
// acks (rtnl_open) and strict dump checking (rtnl_set_strict_dump). Without
// the second, 29L found the kernel ignoring `fdb show br br0`'s NDA_MASTER
// and dumping a non-port's own entries.
func TestGobridgeLiveSourceSockopts(t *testing.T) {
	s, err := NewLiveSource()
	if err != nil {
		t.Skipf("no NETLINK_ROUTE socket here: %v", err)
	}
	defer func() {
		if cerr := s.Close(); cerr != nil {
			t.Error(cerr)
		}
	}()
	tests := []struct {
		description string
		opt         int
		expected    int
	}{
		{"positive: extended acks", unix.NETLINK_EXT_ACK, 1},
		{"positive: strict dump checking", unix.NETLINK_GET_STRICT_CHK, 1},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			v, err := unix.GetsockoptInt(s.fd, unix.SOL_NETLINK, tc.opt)
			if err != nil {
				t.Fatalf("getsockopt: %v", err)
			}
			if v != tc.expected {
				t.Errorf("option %d = %d, want %d", tc.opt, v, tc.expected)
			}
		})
	}
	if !s.strict {
		t.Error("strict false after a successful NETLINK_GET_STRICT_CHK")
	}
}
