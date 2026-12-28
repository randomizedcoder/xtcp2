//go:build goip_write

package goipparity

import (
	"slices"
	"strings"
	"testing"
)

// TestPrettyLayout checks FacetJSONLayout's elements.
//
// go test -tags goip_write ./internal/goipparity/ -run TestPrettyLayout
func TestPrettyLayout(t *testing.T) {
	tests := []struct {
		description string
		in          string
		expected    []string
	}{
		{"positive: names stay and scalars go", "[ {\n        \"mtu\": 1500,\n        \"up\": true\n    } ]\n",
			[]string{"[ {", "        \"mtu\": _,", "        \"up\": _", "    } ]"}},
		{"positive: an array of strings", "[ {\n        \"flags\": [ \"UP\",\"LOWER_UP\" ]\n    } ]\n",
			[]string{"[ {", "        \"flags\": [ _,_ ]", "    } ]"}},
		{"boundary: an empty list", "[ ]\n", []string{"[ ]"}},
		{"boundary: no output", "", nil},
		{"negative: a compact document", "[{\"mtu\":1500}]\n", nil},
		{"negative: an empty compact one", "[]\n", nil},
		{"negative: text", "1: lo: <LOOPBACK> mtu 65536\n", nil},
		{"negative: a monitor's label", "[LINK]1: lo\n", nil},
		{"negative: 7.4.0's layout", "[{\n        \"mtu\": 1500\n    }]\n", nil},
		{"corner: brackets and an escaped quote in a string", "[ {\n        \"a\": \"x\\\"]: [ {\"\n    } ]\n",
			[]string{"[ {", "        \"a\": _", "    } ]"}},
		{"corner: a negative number and an exponent", "[ -1,2.5e+3,null ]\n", []string{"[ _,_,_ ]"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := prettyLayout(tc.in); !slices.Equal(got, tc.expected) {
				t.Errorf("got %q\nwant %q", got, tc.expected)
			}
		})
	}
}

// TestUnitCounters checks FacetUnits' elements.
//
// go test -tags goip_write ./internal/goipparity/ -run TestUnitCounters
func TestUnitCounters(t *testing.T) {
	const tx = "    TX:  bytes packets errors dropped carrier collsns           \n"
	tests := []struct {
		description string
		in          string
		expected    []string
	}{
		{"positive: -h counters by column", tx + "         1.05M   1.02k      0       0       0       0 \n", []string{"TX:bytes=1.05M", "TX:packets=1.02k"}},
		{"positive: -iec", tx + "        1.00Mi    1023      0       0       0       0 \n", []string{"TX:bytes=1.00Mi"}},
		{"positive: seg6local's counters", "2001:db8::/64 encap seg6local action End packets 1.00k bytes 0 errors 0 dev d0\n", []string{"packets=1.00k"}},
		{"boundary: no fraction", tx + "         1000k     999      0       0       0       0 \n", []string{"TX:bytes=1000k"}},
		{"boundary: a heading with no values", tx, nil},
		{"negative: plain counters give none", tx + "       1048575    1023      0       0       0       0 \n", nil},
		{"negative: a value away from a heading", "    link/ether 1.05M\n", nil},
		{"corner: only the line under the heading", tx + " 1 1 0 0 0 0 \n 1.05M\n", nil},
		{"corner: -s -s's error counters", "    RX errors:  length    crc\n                 1.50k      0 \n", []string{"RX errors:length=1.50k"}},
		{"negative: the capture device's counters", "2: nlmon0: <UP>\n    RX:  bytes packets\n        17.6k      77 \n", nil},
		{"corner: the device after the capture device", "2: nlmon0: <UP>\n    RX:  bytes\n        17.6k \n3: h0: <UP>\n    TX:  bytes\n        1.05M \n", []string{"TX:bytes=1.05M"}},
		{"positive: -o, every part on one line", "5: h2: <UP> mtu 1500\\    RX:  bytes packets \\             0   1.00k \\    TX:  bytes packets \\        10.00M  10.00k \n",
			[]string{"RX:packets=1.00k", "TX:bytes=10.00M", "TX:packets=10.00k"}},
		{"negative: -o with plain counters", "5: h2: <UP>\\    TX:  bytes packets \\      10000000   10000 \n", nil},
		{"boundary: -o ends at a heading, the next link has none", "5: h2: <UP>\\    TX:  bytes \n6: h3: <UP>\\    link/ether 1.05M\n", nil},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := unitCounters(splitLines(tc.in)); !slices.Equal(got, tc.expected) {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// TestDisplayOptionFacets checks that CompareStdout fails a goip that
// ignores -p, -h or -iec, which no other facet sees.
//
// go test -tags goip_write ./internal/goipparity/ -run TestDisplayOptionFacets
func TestDisplayOptionFacets(t *testing.T) {
	const pretty = "[ {\n        \"ifname\": \"d0\",\n        \"flags\": [ \"UP\" ]\n    } ]\n"
	const human = "    RX:  bytes packets\n         1.05M   1.02k \n"
	const humanO = "5: h2: <UP> mtu 1500\\    RX:  bytes packets \\         1.05M   1.02k \n"
	tests := []struct {
		description string
		ip, goip    string
		expected    []StdoutFacet
	}{
		{"positive: the same document", pretty, pretty, nil},
		{"positive: the same counters", human, human, nil},
		{"negative: -p ignored", pretty, "[{\"ifname\":\"d0\",\"flags\":[\"UP\"]}]\n", []StdoutFacet{FacetJSONLayout}},
		{"negative: 7.4.0's layout", pretty, strings.Replace(pretty, "[ \"UP\" ]", "[\"UP\"]", 1), []StdoutFacet{FacetJSONLayout}},
		{"negative: -h ignored", human, "    RX:  bytes packets\n       1048575    1023 \n", []StdoutFacet{FacetUnits}},
		{"negative: base 1000 under -iec", "    RX:  bytes\n        1.00Mi \n", "    RX:  bytes\n        1.05Mi \n", []StdoutFacet{FacetUnits}},
		{"boundary: an empty list, -p ignored", "[ ]\n", "[]\n", []StdoutFacet{FacetJSONLayout}},
		{"corner: only a value differs, which this facet leaves to others", pretty, strings.Replace(pretty, "UP", "DOWN", 1), nil},
		{"positive: the same counters under -o", humanO, humanO, nil},
		{"negative: -h ignored under -o", humanO, strings.NewReplacer("1.05M", "1048575", "1.02k", "1023").Replace(humanO), []StdoutFacet{FacetUnits}},
		{"negative: one suffix lost under -o", humanO, strings.Replace(humanO, "1.02k", "1.02", 1), []StdoutFacet{FacetUnits}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var got []StdoutFacet
			for _, d := range CompareStdout("x", tc.ip, tc.goip) {
				if d.Facet == FacetJSONLayout || d.Facet == FacetUnits {
					got = append(got, d.Facet)
				}
			}
			if !slices.Equal(got, tc.expected) {
				t.Errorf("got %v, want %v", got, tc.expected)
			}
		})
	}
}
