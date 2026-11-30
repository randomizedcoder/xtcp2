//go:build gotc_write

package gotc

import (
	"encoding/binary"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/m_nat.c parse_nat and parse_nat_args at iproute2 v7.2.0.

// natExplain is m_nat.c explain.
func (r *runner) natExplain() {
	r.errf("%s", "Usage: ... nat NAT\n"+
		"NAT := DIRECTION OLD NEW\n"+
		"DIRECTION := { ingress | egress }\n"+
		"OLD := PREFIX\n"+
		"NEW := ADDRESS\n")
}

// parseNat is parse_nat: each word nat is a prefix of starts another
// DIRECTION OLD NEW, whose flags are ORed into the first's (W193); a bad
// one is reported by its direction word, as parse_nat_args writes argv
// back only on success (W192); `index` straight after nat skips the
// control word.
func (r *runner) parseNat(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	var sel xtcpnl.TcNat
	ok := 0
	var err error
	skip := false
loop:
	for len(args) > 0 {
		switch {
		case matches(args[0], xtcpnl.TcActKindNat):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if args[0] == wordIndex {
				skip = true
				break loop
			}
			rest, good, err := r.natArgs(args, &sel)
			if err != nil {
				return nil, false, err
			}
			if !good {
				r.errf("Illegal nat construct (%s)\n", args[0])
				r.natExplain()
				return nil, false, nil
			}
			args = rest
			ok++
		case matches(args[0], helpWord):
			r.natExplain()
			return nil, false, exitCode(-1)
		default:
			break loop
		}
	}
	if !skip {
		if ok == 0 {
			r.natExplain()
			return nil, false, nil
		}
		if args, sel.Action, err = r.parseActionControlDflt(args, tcActOK); err != nil {
			return nil, false, err
		}
		skip = len(args) > 0 && matches(args[0], wordIndex)
	}
	if skip {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, good := getU32(args[0], 10)
		if !good {
			r.errf("Nat: Illegal \"index\"\n")
			return nil, false, nil
		}
		sel.Index = i
		args = args[1:]
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaNatParms, sel.Append(nil))
	ops.end(nest)
	return args, true, nil
}

// natArgs is parse_nat_args: egress or ingress by prefix, OLD by
// get_prefix_1 (its mask ~0 << (32 - bitlen) in 64 bits, so /0 is 0), and
// NEW by get_prefix_1 too, its length dropped (W194). Both are legacy
// IPv4 (W195).
func (r *runner) natArgs(args []string, sel *xtcpnl.TcNat) (rest []string, ok bool, err error) {
	switch {
	case matches(args[0], "egress"):
		sel.Flags |= xtcpnl.TcaNatFlagEgress
	case !matches(args[0], "ingress"):
		return nil, false, nil
	}
	if args, err = r.nextArg(args); err != nil {
		return nil, false, err
	}
	old, good := getPrefix1(args[0], unix.AF_INET)
	if !good {
		return nil, false, nil
	}
	copy(sel.OldAddr[:], old.data[:4])
	binary.BigEndian.PutUint32(sel.Mask[:], cint.Low32(^uint64(0)<<(32-old.bitlen)))
	if args, err = r.nextArg(args); err != nil {
		return nil, false, err
	}
	nw, good := getPrefix1(args[0], unix.AF_INET)
	if !good {
		return nil, false, nil
	}
	copy(sel.NewAddr[:], nw.data[:4])
	return args[1:], true, nil
}
