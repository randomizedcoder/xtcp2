package render

import (
	"math"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// TestRouteViewHides is print_route leaving out the token a selector gave.
//
// go test ./internal/goip/render/ -run TestRouteViewHides
func TestRouteViewHides(t *testing.T) {
	v4 := xtcpnl.RouteInfo{Family: unix.AF_INET, Table: unix.RT_TABLE_MAIN, Type: unix.RTN_UNICAST, Scope: unix.RT_SCOPE_LINK,
		Protocol: unix.RTPROT_STATIC, Tos: 0x10, DstLen: 8, Dst: []byte{10, 0, 0, 0}, Gateway: []byte{10, 0, 0, 1},
		PrefSrc: []byte{10, 0, 0, 2}, Priority: 5, HasPriority: true, Flow: 3<<16 | 4, HasFlow: true}
	const all = "10.0.0.0/8 tos 0x10 via 10.0.0.1 proto static scope link src 10.0.0.2 metric 5 realms 3/4 \n"
	tests := []struct {
		description string
		filter      RouteShowFilter
		expected    string
	}{
		{"positive: no selector prints every token", RouteShowFilter{}, all},
		{"positive: tos", RouteShowFilter{TosMask: true},
			"10.0.0.0/8 via 10.0.0.1 proto static scope link src 10.0.0.2 metric 5 realms 3/4 \n"},
		{"positive: scope and metric", RouteShowFilter{ScopeMask: true, MetricMask: true},
			"10.0.0.0/8 tos 0x10 via 10.0.0.1 proto static src 10.0.0.2 realms 3/4 \n"},
		{"positive: realms", RouteShowFilter{RealmsMask: true},
			"10.0.0.0/8 tos 0x10 via 10.0.0.1 proto static scope link src 10.0.0.2 metric 5 \n"},
		{"boundary: a whole via and src address", RouteShowFilter{ViaBitlen: 32, PrefSrcBitlen: 32},
			"10.0.0.0/8 tos 0x10 proto static scope link metric 5 realms 3/4 \n"},
		{"boundary: a /31 hides neither", RouteShowFilter{ViaBitlen: 31, PrefSrcBitlen: 31}, all},
		{"corner: an IPv6 length on an IPv4 route hides neither", RouteShowFilter{ViaBitlen: 128, PrefSrcBitlen: 128}, all},
		{"corner: scope is hidden under -d too", RouteShowFilter{ScopeMask: true, Details: true, Table: unix.RT_TABLE_MAIN},
			"unicast 10.0.0.0/8 tos 0x10 via 10.0.0.1 proto static src 10.0.0.2 metric 5 realms 3/4 \n"},
		{"negative: iif on a route with none changes nothing", RouteShowFilter{IifMask: true}, all},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := RouteViewOf(v4, fakeNames{}, tc.filter).Text(); got != tc.expected {
				t.Errorf("got  %q\nwant %q", got, tc.expected)
			}
		})
	}
	iif := v4
	iif.Iif = math.MaxInt32
	if got := RouteViewOf(iif, fakeNames{}, RouteShowFilter{IifMask: true}).Text(); got != all {
		t.Errorf("iif not hidden: %q", got)
	}
}
