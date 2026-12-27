package jsonw

import (
	"encoding/json"
	"fmt"
	"testing"
)

// linkDoc is an `ip -j link` document of n links.
func linkDoc(tb testing.TB, n int) []byte {
	tb.Helper()
	type link struct {
		Ifindex int      `json:"ifindex"`
		Ifname  string   `json:"ifname"`
		Flags   []string `json:"flags"`
		MTU     int      `json:"mtu"`
		Qdisc   string   `json:"qdisc"`
		State   string   `json:"operstate"`
		Mode    string   `json:"linkmode"`
		Group   string   `json:"group"`
		Address string   `json:"address"`
	}
	links := make([]link, 0, n)
	for i := range n {
		links = append(links, link{i, fmt.Sprintf("dummy%d", i), []string{"BROADCAST", "UP", "LOWER_UP"}, 1500,
			"noqueue", "UNKNOWN", "DEFAULT", "default", "02:00:00:00:00:01"})
	}
	doc, err := json.Marshal(links)
	if err != nil {
		tb.Fatal(err)
	}
	return doc
}

// BenchmarkFormat lays out a 1,000-link document.
//
//	go test ./internal/jsonw/ -bench Format -benchmem
func BenchmarkFormat(b *testing.B) {
	doc := linkDoc(b, 1000)
	for _, bc := range []struct {
		name   string
		pretty bool
	}{{"compact", false}, {"pretty", true}} {
		b.Run(bc.name, func(b *testing.B) {
			b.SetBytes(int64(len(doc)))
			b.ReportAllocs()
			for b.Loop() {
				Format(doc, bc.pretty)
			}
		})
	}
}

// TestFormatAllocs checks that Format allocates per document, not per value.
//
//	go test ./internal/jsonw/ -run TestFormatAllocs
func TestFormatAllocs(t *testing.T) {
	tests := []struct {
		description string
		doc         []byte
		pretty      bool
		expected    float64
	}{
		{"positive: 1000 links, compact", linkDoc(t, 1000), false, 1},
		{"positive: 1000 links under -p, which may grow once", linkDoc(t, 1000), true, 2},
		{"boundary: no links", linkDoc(t, 0), false, 1},
		{"corner: one string is rewritten, which copies that one", []byte(`["a","b","<"]`), false, 2},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := testing.AllocsPerRun(5, func() { Format(tc.doc, tc.pretty) }); got > tc.expected {
				t.Errorf("%v allocations, want %v or fewer", got, tc.expected)
			}
		})
	}
}
