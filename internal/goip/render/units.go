package render

import (
	"fmt"
	"strconv"
)

// Units is -h (human_readable) and -iec (use_iec), which print_num reads.
type Units struct{ Human, IEC bool }

// num is print_num (lib/utils.c, 7.3.0): v right-aligned in width and a
// space. The unit is chosen before v is rounded to it, so 999999 is `1000k`
// (NF2 in docs/netlink/upstream/iproute2-number-formats.md).
func (u Units) num(width int, v uint64) string {
	base, suffix := uint64(1000), ""
	if u.IEC {
		base, suffix = 1024, "i"
	}
	if !u.Human || v < base {
		return fmt.Sprintf("%*d ", width, v)
	}
	const prefix = "kMGTPE"
	powi, i := base, 0
	for v/base >= powi && i < len(prefix)-1 {
		powi *= base
		i++
	}
	precision := 2
	for powj := uint64(10); precision > 0 && v/powi >= powj; powj *= 10 {
		precision--
	}
	scaled := strconv.FormatFloat(float64(v)/float64(powi), 'f', precision, 64)
	return fmt.Sprintf("%*s ", width, scaled+prefix[i:i+1]+suffix)
}
