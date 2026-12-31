package render

import (
	"math"
	"testing"
)

// TestUnitsNum checks print_num, whose expected values the C function
// printed when compiled on its own.
//
//	go test ./internal/goip/render/ -run TestUnitsNum
func TestUnitsNum(t *testing.T) {
	human, iec := Units{Human: true}, Units{Human: true, IEC: true}
	tests := []struct {
		description string
		units       Units
		width       int
		v           uint64
		expected    string
	}{
		{"negative: no option prints the count", Units{}, 1, 123456, "123456 "},
		{"negative: -iec alone changes nothing", Units{IEC: true}, 1, 123456, "123456 "},
		{"negative: a count under the base has no unit", human, 1, 0, "0 "},
		{"boundary: 999", human, 1, 999, "999 "},
		{"boundary: 1000", human, 1, 1000, "1.00k "},
		{"boundary: -iec leaves 1000 alone", iec, 1, 1000, "1000 "},
		{"boundary: -iec 1023", iec, 1, 1023, "1023 "},
		{"boundary: -iec 1024", iec, 1, 1024, "1.00ki "},
		{"positive: 1023", human, 1, 1023, "1.02k "},
		{"positive: 1048576", human, 1, 1048576, "1.05M "},
		{"positive: -iec 1048576", iec, 1, 1048576, "1.00Mi "},
		{"boundary: 9995 rounds down, as its double is below", human, 1, 9995, "9.99k "},
		{"corner: 9999 keeps two digits and gains one", human, 1, 9999, "10.00k "},
		{"corner: 99999 likewise", human, 1, 99999, "100.0k "},
		{"boundary: 999499", human, 1, 999499, "999k "},
		{"corner: 999500 rounds to 1000k, not 1.00M (NF2)", human, 1, 999500, "1000k "},
		{"corner: 999999 too", human, 1, 999999, "1000k "},
		{"boundary: 1000000", human, 1, 1000000, "1.00M "},
		{"positive: -iec 9999", iec, 1, 9999, "9.76ki "},
		{"positive: -iec 99999", iec, 1, 99999, "97.7ki "},
		{"corner: -iec 1048575 is 1024ki (NF2)", iec, 1, 1048575, "1024ki "},
		{"boundary: max u64", human, 1, math.MaxUint64, "18.4E "},
		{"boundary: -iec max u64", iec, 1, math.MaxUint64, "16.0Ei "},
		{"positive: right-aligned in the column", human, 10, 1500, "     1.50k "},
		{"boundary: wider than the column", human, 3, 1500, "1.50k "},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := tc.units.num(tc.width, tc.v); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// TestStatsColsHuman checks that -h leaves the columns at their headings'
// widths, where a plain count widens them.
//
//	go test ./internal/goip/render/ -run TestStatsColsHuman
func TestStatsColsHuman(t *testing.T) {
	tests := []struct {
		description string
		units       Units
		v           uint64
		expected    int
	}{
		{"positive: a wide count widens its column", Units{}, 12345678901, 11},
		{"negative: -iec alone still widens", Units{IEC: true}, 12345678901, 11},
		{"negative: -h does not", Units{Human: true}, 12345678901, colWidthLabel},
		{"boundary: a count as wide as the heading", Units{}, 1234567890, colWidthLabel},
		{"boundary: zero", Units{}, 0, colWidthLabel},
		{"corner: -h and max u64", Units{Human: true}, math.MaxUint64, colWidthLabel},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			c := initialStatsCols(tc.units)
			c.size(tc.v)
			if got := c.width[0]; got != tc.expected {
				t.Errorf("width %d, want %d", got, tc.expected)
			}
		})
	}
}
