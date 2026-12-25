package goip

import (
	"errors"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/goip/model"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// routeSelectVrfs is a vrfTabler: red's table is 10 and nothing else is a VRF.
func routeSelectVrfs(name string) (uint32, error) {
	switch name {
	case "red":
		return 10, nil
	case "broken":
		return 0, unix.EIO
	}
	return 0, nil
}

// TestRouteSelectParse is the selectors TestParseRouteShowArgs leaves out.
//
// go test ./internal/goip/ -run TestRouteSelectParse
func TestRouteSelectParse(t *testing.T) {
	const notLocal = ^uint64(1<<unix.RTN_LOCAL | 1<<unix.RTN_BROADCAST)
	type want struct {
		sel    routeSelectors
		err    error
		errHas string
	}
	main := func(f func(s *routeSelectors)) want {
		s := routeSelectors{Table: unix.RT_TABLE_MAIN}
		f(&s)
		return want{sel: s}
	}
	bad := func(has string) want { return want{err: ErrInvalidArgument, errHas: has} }
	tests := []struct {
		description string
		args        string
		family      uint8
		expected    want
	}{
		{"positive: vrf sets its table and drops local and broadcast", "vrf red", 0,
			want{sel: routeSelectors{Table: 10, TypeMask: notLocal}}},
		{"positive: tos", "tos 0x10", 0, main(func(s *routeSelectors) { s.Tos, s.TosMask = 0x10, true })},
		{"positive: scope by name", "scope link", 0, main(func(s *routeSelectors) { s.Scope, s.ScopeMask = 253, true })},
		{"positive: type by name", "type blackhole", 0, main(func(s *routeSelectors) { s.TypeMask = 1 << unix.RTN_BLACKHOLE })},
		{"positive: iif and dev are apart", "iif lo dev d0", 0,
			main(func(s *routeSelectors) { s.Iif, s.IifSet, s.Dev, s.DevSet = "lo", true, "d0", true })},
		{"positive: mark and metric", "mark 1 metric 2", 0,
			main(func(s *routeSelectors) { s.Mark, s.MarkMask, s.Metric, s.MetricMask = 1, true, 2, true })},
		{"positive: via and src", "via 10.0.0.0/8 src 10.1.0.0/16", 0,
			main(func(s *routeSelectors) { s.Via, s.PrefSrc = v4Dst(10, 0, 8, true), v4Dst(10, 1, 16, true) })},
		{"positive: via with a family word", "via inet6 2001:db8::/32", unix.AF_INET,
			main(func(s *routeSelectors) { s.Via = v6Dst(0x20, 1, 0x0d, 0xb8, 32) })},
		{"positive: from root and from match", "from root 10.0.0.0/8 from match 10.1.0.0/16", 0,
			main(func(s *routeSelectors) { s.SrcRoot, s.SrcMatch = v4Dst(10, 0, 8, true), v4Dst(10, 1, 16, true) })},
		{"positive: both realms", "realms 3/4", 0,
			main(func(s *routeSelectors) { s.Realms, s.RealmsMask = 3<<16|4, 0xFFFFFFFF })},
		{"boundary: metric 0 is a filter", "metric 0", 0, main(func(s *routeSelectors) { s.MetricMask = true })},
		{"boundary: the largest metric", "metric 4294967295", 0,
			main(func(s *routeSelectors) { s.Metric, s.MetricMask = 4294967295, true })},
		{"boundary: a metric past u32", "metric 4294967296", 0, bad(`"metric" value is invalid`)},
		{"boundary: tos 256", "tos 256", 0, bad("TOS value is invalid")},
		{"boundary: type 31 is the last bit", "type 31", 0, main(func(s *routeSelectors) { s.TypeMask = 1 << 31 })},
		{"boundary: type 256", "type 256", 0, bad("node type value is invalid")},
		{"corner: type 33 is unicast (RSH2)", "type 33", 0, main(func(s *routeSelectors) { s.TypeMask = 1 << unix.RTN_UNICAST })},
		{"corner: `v` is vrf, not via", "v red", 0, want{sel: routeSelectors{Table: 10, TypeMask: notLocal}}},
		{"corner: `c` is cached and takes no value", "c dev d0", 0,
			main(func(s *routeSelectors) { s.Cloned, s.Dev, s.DevSet = true, "d0", true })},
		{"corner: a table after vrf keeps the type mask", "vrf red table main", 0,
			main(func(s *routeSelectors) { s.TypeMask = notLocal })},
		{"corner: scope all clears an earlier one", "scope link scope all", 0, main(func(*routeSelectors) {})},
		{"corner: a lone realm leaves FROM out of the mask", "realms 4", 0,
			main(func(s *routeSelectors) { s.Realms, s.RealmsMask = 4, 0xFFFF })},
		{"corner: `FROM/` leaves TO out", "realms 3/", 0,
			main(func(s *routeSelectors) { s.Realms, s.RealmsMask = 3<<16, 0xFFFF0000 })},
		{"corner: table unspec is every table", "table unspec", 0, want{}},
		{"negative: not a VRF", "vrf d0", 0, bad("Invalid VRF")},
		{"negative: a failed VRF lookup", "vrf broken", 0, want{err: unix.EIO}},
		{"negative: `pref` is no keyword", "pref 9", 0, bad(`rather than "pref"`)},
		{"negative: a bad scope", "scope x", 0, bad(`invalid "scope"`)},
		{"negative: a bad mark", "mark x", 0, bad("invalid mark value")},
		{"negative: bad realms", "realms x", 0, bad("invalid realms")},
		{"negative: via's family word with no address", "via inet", 0, bad("Command line is not complete")},
		{"negative: an IPv4 via under -6", "via 10.0.0.1", unix.AF_INET6, bad("inet6 prefix is expected")},
		{"negative: from with no value", "from root", 0, bad("Command line is not complete")},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, err := parseRouteShowArgs(strings.Fields(tc.args), tc.family, routeSelectVrfs)
			if tc.expected.err != nil {
				if !errors.Is(err, tc.expected.err) || !strings.Contains(err.Error(), tc.expected.errHas) {
					t.Fatalf("err = %v, expected %v containing %q", err, tc.expected.err, tc.expected.errHas)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.expected.sel {
				t.Errorf("got %+v\nexpected %+v", got, tc.expected.sel)
			}
		})
	}
}

// TestRouteSelectKeep is filter_nlmsg on one route.
//
// go test ./internal/goip/ -run TestRouteSelectKeep
func TestRouteSelectKeep(t *testing.T) {
	const ifLo, ifD0 = 1, 2
	full := model.Route{Family: unix.AF_INET, Table: unix.RT_TABLE_MAIN, Type: unix.RTN_UNICAST, Scope: 253, Tos: 0x10,
		Protocol: 4, DstLen: 16, Dst: []byte{10, 1, 0, 0}, SrcLen: 8, Src: []byte{172, 0, 0, 0}, Gateway: []byte{10, 0, 0, 1},
		PrefSrc: []byte{10, 0, 0, 2}, Oif: ifD0, Iif: ifLo, Priority: 50, HasPriority: true, Mark: 7, Flow: 3<<16 | 4, HasFlow: true}
	bare := model.Route{Family: unix.AF_INET, Table: unix.RT_TABLE_MAIN, Type: unix.RTN_BLACKHOLE}
	via6 := bare
	via6.Via = &xtcpnl.RtVia{Family: unix.AF_INET6, Addr: []byte{0x20, 1, 0x0d, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}}
	multipath := bare
	multipath.Multipath = []xtcpnl.RouteNextHop{{Ifindex: ifD0, Gateway: []byte{10, 0, 0, 1}}}
	cloned := full
	cloned.Flags = unix.RTM_F_CLONED
	local := bare
	local.Type = unix.RTN_LOCAL
	tests := []struct {
		description string
		args        string
		route       model.Route
		expected    bool
	}{
		{"positive: every selector matches", "scope link type unicast tos 0x10 proto static via 10.0.0.1 src 10.0.0.2 " +
			"metric 50 mark 7 realms 3/4 iif lo dev d0 from 172.0.0.0/8 10.1.0.0/16", full, true},
		{"positive: via and src take a prefix", "via 10.0.0.0/8 src 10.0.0.0/24", full, true},
		{"positive: via matches RTA_VIA", "via inet6 2001:db8::1", via6, true},
		{"positive: cached keeps a cloned route", "cached", cloned, true},
		{"positive: from root holds a longer source", "from root 172.0.0.0/7", full, true},
		{"negative: another scope", "scope host", full, false},
		{"negative: another type", "type blackhole", full, false},
		{"negative: another tos", "tos 4", full, false},
		{"negative: another gateway", "via 10.0.0.2", full, false},
		{"negative: a gateway on a route with none", "via 10.0.0.1", bare, false},
		{"negative: via's family is RTA_VIA's", "via 10.0.0.1", via6, false},
		{"negative: another source address", "src 10.0.0.3", full, false},
		{"negative: another metric", "metric 51", full, false},
		{"negative: another iif", "iif d0", full, false},
		{"negative: another realm", "realms 3/5", full, false},
		{"negative: cached drops the rest", "cached", full, false},
		{"negative: a cloned route without cached", "", cloned, false},
		{"negative: vrf drops a local route", "vrf red table main", local, false},
		{"negative: from an unsourced route", "from 172.0.0.0/8", bare, false},
		{"boundary: metric 0 keeps a route with none", "metric 0", bare, true},
		{"boundary: via 0.0.0.0 keeps a route with no gateway", "via 0.0.0.0", bare, true},
		{"boundary: from match a /32 holds the /8", "from match 172.0.0.1", full, true},
		{"boundary: from exact is the length too", "from 172.0.0.0/9", full, false},
		{"corner: a lone realm compares TO only", "realms 4", full, true},
		{"corner: `realms 3/` compares FROM only", "realms 3/", full, true},
		{"corner: `via default` filters nothing", "via default", full, true},
		{"corner: via does not look at multipath hops (RSH3)", "via 10.0.0.1", multipath, false},
	}
	index := map[string]uint32{"lo": ifLo, "d0": ifD0}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			sel, err := parseRouteShowArgs(strings.Fields(tc.args), unix.AF_UNSPEC, routeSelectVrfs)
			if err != nil {
				t.Fatal(err)
			}
			sel.iif = index[sel.Iif]
			got := len(routeFilter([]model.Route{tc.route}, unix.AF_UNSPEC, sel.Table, index[sel.Dev], &sel)) == 1
			if got != tc.expected {
				t.Errorf("kept %v, expected %v", got, tc.expected)
			}
		})
	}
}
