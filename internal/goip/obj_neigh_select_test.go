package goip

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// TestParseNeighSelectors is the W17 half of do_show_or_flush's loop, which
// show and flush share: master, vrf, nomaster, unused, protocol and a prefix.
//
// go test ./internal/goip/ -run TestParseNeighSelectors
func TestParseNeighSelectors(t *testing.T) {
	show, flush := showVerbCst, routeFlushVerbCst
	// base is verb's filter with nothing given.
	base := func(verb string, edit func(s *neighSelectors)) neighSelectors {
		s := neighSelectors{State: neighShowStateMaskCst}
		if verb == flush {
			s.State = neighFlushStateMaskCst
		}
		edit(&s)
		return s
	}
	v4 := func(plen int, b ...byte) inetPrefix { return inetPrefix{family: unix.AF_INET, bitlen: plen, data: b} }
	type want struct {
		sel    neighSelectors
		calls  string
		err    error
		errHas string
	}
	tests := []struct {
		description string
		verb        string
		family      uint8
		args        []string
		expected    want
	}{
		{"positive: show's default state", show, 0, nil, want{sel: base(show, func(*neighSelectors) {})}},
		{"positive: flush's default state", flush, 0, []string{"nomaster"},
			want{sel: base(flush, func(s *neighSelectors) { s.Master = -1 })}},
		{"positive: master looks its name up", show, 0, []string{"master", "br0"},
			want{sel: base(show, func(s *neighSelectors) { s.Master = 5 }), calls: "br0"}},
		{"positive: vrf is a master", show, 0, []string{"vrf", "red"},
			want{sel: base(show, func(s *neighSelectors) { s.Master = 6 }), calls: "red"}},
		{"positive: unused", show, 0, []string{"unused"}, want{sel: base(show, func(s *neighSelectors) { s.Unused = true })}},
		{"positive: protocol by name", show, 0, []string{"protocol", "static"},
			want{sel: base(show, func(s *neighSelectors) { s.Protocol = 4 })}},
		{"positive: a bare prefix sets the family", show, 0, []string{"10.0.0.0/8"},
			want{sel: base(show, func(s *neighSelectors) { s.Pfx, s.Family = v4(8, 10, 0, 0, 0), unix.AF_INET })}},
		{"positive: `to` before the prefix", flush, 0, []string{"to", "10.0.0.0/8"},
			want{sel: base(flush, func(s *neighSelectors) { s.Pfx, s.Family = v4(8, 10, 0, 0, 0), unix.AF_INET })}},
		{"boundary: protocol 0 is no filter", show, 0, []string{"protocol", "0"}, want{sel: base(show, func(*neighSelectors) {})}},
		{"boundary: protocol 255", show, 0, []string{"protocol", "255"},
			want{sel: base(show, func(s *neighSelectors) { s.Protocol = 255 })}},
		{"boundary: protocol 256 is out of range", show, 0, []string{"protocol", "256"},
			want{err: ErrInvalidArgument, errHas: `invalid "protocol"`}},
		{"boundary: a /32", show, 0, []string{"10.0.0.1/32"},
			want{sel: base(show, func(s *neighSelectors) { s.Pfx, s.Family = v4(32, 10, 0, 0, 1), unix.AF_INET })}},
		{"boundary: a /33 is no prefix", show, 0, []string{"10.0.0.1/33"},
			want{err: ErrInvalidArgument, errHas: "prefix is expected"}},
		{"corner: `p` is protocol, which matches()", show, 0, []string{"p", "all"}, want{sel: base(show, func(*neighSelectors) {})}},
		{"corner: `pro` is protocol and `proxy` is not", show, 0, []string{"pro", "3", "proxy"},
			want{sel: base(show, func(s *neighSelectors) { s.Protocol, s.NdmFlags = 3, unix.NTF_PROXY })}},
		{"corner: the last of master and nomaster wins", show, 0, []string{"nomaster", "master", "br0"},
			want{sel: base(show, func(s *neighSelectors) { s.Master = 5 }), calls: "br0"}},
		{"corner: flush nud all leaves NOARP alone", flush, 0, []string{"nud", "all"},
			want{sel: base(flush, func(s *neighSelectors) { s.State, s.StateGiven = ^uint32(unix.NUD_NOARP), true })}},
		{"corner: the last prefix wins", show, 0, []string{"10.0.0.0/8", "to", "10.0.0.1"},
			want{sel: base(show, func(s *neighSelectors) { s.Pfx, s.Family = v4(32, 10, 0, 0, 1), unix.AF_INET })}},
		{"corner: `to help` is help, not a prefix", show, 0, []string{"to", "he"}, want{err: ErrNotImplemented, errHas: "help"}},
		{"negative: the family of the first prefix refuses the second", show, 0, []string{"10.0.0.0/8", "fe80::/10"},
			want{err: ErrInvalidArgument, errHas: "inet prefix is expected"}},
		{"negative: -6 refuses an IPv4 prefix", show, unix.AF_INET6, []string{"10.0.0.0/8"},
			want{err: ErrInvalidArgument, errHas: "inet6 prefix is expected"}},
		{"negative: `maste` is a prefix that isn't one", show, 0, []string{"maste", "br0"},
			want{err: ErrInvalidArgument, errHas: `rather than "maste"`}},
		{"negative: master with no value", show, 0, []string{"master"}, want{err: ErrInvalidArgument, errHas: "Command line is not complete"}},
		{"negative: to with no value", show, 0, []string{"to"}, want{err: ErrInvalidArgument, errHas: "Command line is not complete"}},
		{"negative: a missing master", flush, 0, []string{"master", "nope"},
			want{calls: "nope", err: ErrInvalidArgument, errHas: "Device does not exist"}},
		{"negative: a bridge is no vrf", show, 0, []string{"vrf", "br0"},
			want{calls: "br0", err: ErrInvalidArgument, errHas: "Not a valid VRF name"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var calls []string
			got, err := parseNeighShowArgs(tc.verb, tc.args, tc.family, linkShowTestLookups(&calls))
			if c := strings.Join(calls, " "); c != tc.expected.calls {
				t.Errorf("looked up %q, expected %q", c, tc.expected.calls)
			}
			if tc.expected.err != nil {
				if !errors.Is(err, tc.expected.err) || !strings.Contains(err.Error(), tc.expected.errHas) {
					t.Fatalf("err = %v, expected %v containing %q", err, tc.expected.err, tc.expected.errHas)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.expected.sel) {
				t.Errorf("got %+v, expected %+v", got, tc.expected.sel)
			}
		})
	}
}

// TestNeighKeeps is print_neigh's tests on one reply.
//
// go test ./internal/goip/ -run TestNeighKeeps
func TestNeighKeeps(t *testing.T) {
	n := xtcpnl.NeighInfo{
		Family: unix.AF_INET, Ifindex: 3, State: unix.NUD_STALE, Dst: []byte{10, 0, 0, 1}, Protocol: 4,
		HasCacheInfo: true, CacheInfo: xtcpnl.NdaCacheInfo{Refcnt: 1},
	}
	pfx := func(plen int, b ...byte) inetPrefix { return inetPrefix{family: unix.AF_INET, bitlen: plen, data: b} }
	tests := []struct {
		description string
		edit        func(s *neighSelectors, n *xtcpnl.NeighInfo)
		ifindex     uint32
		expected    bool
	}{
		{"positive: no selector", func(*neighSelectors, *xtcpnl.NeighInfo) {}, 0, true},
		{"positive: every selector matches", func(s *neighSelectors, _ *xtcpnl.NeighInfo) {
			s.Family, s.Pfx, s.Protocol = unix.AF_INET, pfx(24, 10, 0, 0, 0), 4
		}, 3, true},
		{"negative: another family", func(s *neighSelectors, _ *xtcpnl.NeighInfo) { s.Family = unix.AF_INET6 }, 0, false},
		{"negative: another device", func(*neighSelectors, *xtcpnl.NeighInfo) {}, 4, false},
		{"negative: outside the prefix", func(s *neighSelectors, _ *xtcpnl.NeighInfo) { s.Pfx = pfx(24, 10, 0, 1, 0) }, 0, false},
		{"negative: another protocol", func(s *neighSelectors, _ *xtcpnl.NeighInfo) { s.Protocol = 3 }, 0, false},
		{"negative: in use", func(s *neighSelectors, _ *xtcpnl.NeighInfo) { s.Unused = true }, 0, false},
		{"boundary: a /0 keeps everything", func(s *neighSelectors, _ *xtcpnl.NeighInfo) { s.Pfx = pfx(0, 1, 2, 3, 4) }, 0, true},
		{"boundary: a /32 on the next address", func(s *neighSelectors, _ *xtcpnl.NeighInfo) { s.Pfx = pfx(32, 10, 0, 0, 2) }, 0, false},
		{"boundary: a count of 0 is unused", func(s *neighSelectors, n *xtcpnl.NeighInfo) {
			s.Unused, n.CacheInfo.Refcnt = true, 0
		}, 0, true},
		{"corner: unused keeps an entry with no cacheinfo", func(s *neighSelectors, n *xtcpnl.NeighInfo) {
			s.Unused, n.HasCacheInfo = true, false
		}, 0, true},
		{"corner: an entry with no protocol is not protocol 4", func(s *neighSelectors, n *xtcpnl.NeighInfo) {
			s.Protocol, n.Protocol = 4, 0
		}, 0, false},
		{"corner: the master is the kernel's test, not this one", func(s *neighSelectors, _ *xtcpnl.NeighInfo) { s.Master = 9 }, 0, true},
		{"corner: a permanent entry passes show and not flush", func(s *neighSelectors, n *xtcpnl.NeighInfo) {
			s.State, n.State = neighFlushStateMaskCst, unix.NUD_PERMANENT
		}, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			s, n := neighSelectors{State: neighShowStateMaskCst}, n
			tc.edit(&s, &n)
			if got := s.keeps(&n, tc.ifindex); got != tc.expected {
				t.Errorf("keeps = %v, expected %v", got, tc.expected)
			}
		})
	}
}
