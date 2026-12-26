package render

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// TestLinkJSONKeyOrder is print_linkinfo's order: the detail run, the alias,
// the counters and the altnames last. A capture's own JSON comparison
// ignores order, so this is what holds it.
//
// go test ./internal/goip/render/ -run TestLinkJSONKeyOrder
func TestLinkJSONKeyOrder(t *testing.T) {
	stats := &xtcpnl.RtnlLinkStats64{}
	full := xtcpnl.LinkInfo{Index: 4, Name: "d0", AltNames: []string{"alt"}, IfAlias: "up", Stats: stats, StatsIs64: true}
	full.Detail.Promiscuity = xtcpnl.U32Attr{Present: true}
	tests := []struct {
		description string
		view        func() any
		expected    []string // keys in the order they must come
		absent      string
	}{
		{"positive: -s -d -j link", func() any {
			return LinkViewOf(full, fakeNames{}).WithDetail(full, true, fakeNames{}, 1).WithAlias(full).WithStats(full, 1)
		}, []string{"flags", "promiscuity", "ifalias", "stats64", "altnames"}, "addr_info"},
		{"boundary: no option", func() any { return LinkViewOf(full, fakeNames{}) },
			[]string{"flags", "altnames"}, "promiscuity"},
		{"corner: address puts addr_info after altnames, and the counters last", func() any {
			return AddrGroupView{LinkView: LinkViewOf(full, fakeNames{}), AddrInfo: []AddrView{}}.WithStats(full, 1)
		}, []string{"altnames", "addr_info", "stats64"}, "promiscuity"},
		{"corner: -0 has no addr_info", func() any { return AddrGroupView{LinkView: LinkViewOf(full, fakeNames{})} },
			[]string{"altnames"}, "addr_info"},
		{"negative: no altname, no key", func() any { return LinkViewOf(xtcpnl.LinkInfo{Index: 4, Name: "d0"}, fakeNames{}) },
			[]string{"flags"}, "altnames"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			b, err := json.Marshal(tt.view())
			if err != nil {
				t.Fatal(err)
			}
			at := -1
			for _, k := range tt.expected {
				i := strings.Index(string(b), `"`+k+`":`)
				if i <= at {
					t.Errorf("%q at %d, want it after %d in %s", k, i, at, b)
				}
				at = i
			}
			if strings.Contains(string(b), `"`+tt.absent+`":`) {
				t.Errorf("%q in %s", tt.absent, b)
			}
		})
	}
}
