//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// f_flower.c's ct keys and indev at iproute2 v7.2.0: flower_parse_ct_state
// (:395), flower_parse_ct_zone and flower_parse_u16 (:264), ct_mark
// (flower_parse_u32, shared with m_ct.c's as ctMark) and ct_label
// (flower_parse_ct_labels, shared as ctLabels).

// flowerCtLabelAttrs is flower_parse_ct_labels': flower's attributes, and
// messages with no "ct: " (W379).
var flowerCtLabelAttrs = ctLabelTypes{xtcpnl.TcaFlowerKeyCtLabels, xtcpnl.TcaFlowerKeyCtLabelsMask, ""}

// flowerCtArm is the chain from ct_state to indev.
func flowerCtArm(r *runner, m *fmod, _ *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case matches(a, "ct_state"):
		return r.flowerVal(args, "ct_state", func(v []string) (bool, error) {
			return flowerCtState(&m.ops, v[0]), nil
		})
	case matches(a, "ct_zone"):
		return r.flowerVal(args, "ct_zone", func(v []string) (bool, error) {
			return r.flowerU16(&m.ops, v, xtcpnl.TcaFlowerKeyCtZone, xtcpnl.TcaFlowerKeyCtZoneMask, false), nil
		})
	case matches(a, "ct_mark"):
		return r.flowerVal(args, "ct_mark", func(v []string) (bool, error) {
			return r.ctMark(&m.ops, v, xtcpnl.TcaFlowerKeyCtMark, xtcpnl.TcaFlowerKeyCtMarkMask), nil
		})
	case matches(a, "ct_label"):
		// Every failure past the length is invarg, so `Illegal "ct_label"`
		// can't print (W379).
		return r.flowerVal(args, "ct_label", func(v []string) (bool, error) {
			return true, r.ctLabels(&m.ops, v, flowerCtLabelAttrs)
		})
	case matches(a, wordIndev):
		return r.flowerVal(args, "", func(v []string) (bool, error) {
			// Only the name's form is checked; a device that doesn't
			// exist is the kernel's ENODEV (W344).
			if !checkIfname(v[0]) {
				return false, r.invarg("\"indev\" not a valid ifname", v[0])
			}
			m.ops.str(maxMsg, xtcpnl.TcaFlowerIndev, v[0])
			return true, nil
		})
	}
	return nil, false, nil
}

// checkIfname is lib/utils.c check_ifname: not empty, under IFNAMSIZ, no
// '/' and no isspace.
func checkIfname(name string) bool {
	if name == "" || len(name) >= ifnamsiz {
		return false
	}
	return !strings.ContainsAny(name, "/ \t\n\v\f\r")
}

// ifnamsiz is IFNAMSIZ (if.h).
const ifnamsiz = 16

// flowerCtState is flower_parse_ct_state: a run of +flag and -flag, each
// flag matched by its first three bytes; a '-' only adds to the mask, so
// `+trk-trk` is +trk (W382); "" is 0/0 (W356). CT_STATE and its mask are
// host-order u16s.
func flowerCtState(ops *fops, s string) bool {
	var flags, mask uint16
	for s != "" {
		p := s[0] == '+'
		if !p && s[0] != '-' {
			return false
		}
		found := false
		for _, cs := range flowerCtStates {
			if strings.HasPrefix(s[1:], cs.name) {
				if p {
					flags |= cs.flag
				}
				mask |= cs.flag
				s = s[1+len(cs.name):]
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	ops.put(maxMsg, xtcpnl.TcaFlowerKeyCtState, binary.LittleEndian.AppendUint16(nil, flags))
	ops.put(maxMsg, xtcpnl.TcaFlowerKeyCtStateMask, binary.LittleEndian.AppendUint16(nil, mask))
	return true
}

// flowerU16 is flower_parse_u16: VALUE[/MASK], each get_u16 base 0, the
// mask all ones without one; be htons both. The NUL at the '/' is never
// put back (W406).
func (r *runner) flowerU16(ops *fops, args []string, t, mt uint16, be bool) bool {
	v, msk, slash := strings.Cut(args[0], "/")
	if slash {
		r.mem.nul(args, len(v))
	}
	val, ok := getU16(v, 0)
	if !ok {
		return false
	}
	mask := uint16(0xffff)
	if slash {
		if mask, ok = getU16(msk, 0); !ok {
			return false
		}
	}
	put := binary.LittleEndian.AppendUint16
	if be {
		put = binary.BigEndian.AppendUint16
	}
	ops.put(maxMsg, t, put(nil, val))
	ops.put(maxMsg, mt, put(nil, mask))
	return true
}
