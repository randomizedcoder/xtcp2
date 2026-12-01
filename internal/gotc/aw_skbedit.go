//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_skbedit.c parse_skbedit at iproute2 v7.2.0.

// The SKBEDIT_F_* bits parse_skbedit keeps for itself.
const (
	skbeditFPriority     = 0x1
	skbeditFQueueMapping = 0x2
	skbeditFMark         = 0x4
	skbeditFPtype        = 0x8
	skbeditFMask         = 0x10
)

// skbeditExplain is m_skbedit.c explain.
func (r *runner) skbeditExplain() {
	r.errf("%s", "Usage: ... skbedit <[QM] [PM] [MM] [PT] [IF]>\n"+
		"QM = queue_mapping QUEUE_MAPPING\n"+
		"PM = priority PRIORITY\n"+
		"MM = mark MARK[/MASK]\n"+
		"PT = ptype PACKETYPE\n"+
		"IF = inheritdsfield\n"+
		"PACKETYPE = is one of:\n"+
		"  host, otherhost, broadcast, multicast\n"+
		"QUEUE_MAPPING = device transmit queue to use\n"+
		"PRIORITY = classID to assign to priority field\n"+
		"MARK = firewall mark to set\n"+
		"MASK = mask applied to firewall mark (0xffffffff by default)\n"+
		"note: inheritdsfield maps DS field to skb->priority\n")
}

// skbeditArgs is parse_skbedit's locals.
type skbeditArgs struct {
	ok                   int
	flags                uint32
	queueMapping, ptype  uint16
	priority, mark, mask uint32
	pureFlags            uint64
	sel                  xtcpnl.TcGen
}

// parseSkbedit is parse_skbedit. A second mark keeps the first's mask
// (W174); priority is get_tc_classid, so hex (W174); the control word and
// index are read once, after the keywords, in that order (W175); `p` is
// priority (W170).
func (r *runner) parseSkbedit(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	a := skbeditArgs{}
	args, done, err := r.skbeditLoop(&a, args)
	if err != nil || done {
		return nil, false, err
	}
	if args, a.sel.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	if len(args) > 0 && matches(args[0], "index") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, ok := getU32(args[0], 10)
		if !ok {
			r.errf("skbedit: Illegal \"index\"\n")
			return nil, false, nil
		}
		a.sel.Index = i
		args = args[1:]
		a.ok++
	}
	if a.ok == 0 {
		r.skbeditExplain()
		return nil, false, nil
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaSkbeditParms, a.sel.Append(nil))
	if a.flags&skbeditFQueueMapping != 0 {
		ops.put(maxMsg, xtcpnl.TcaSkbeditQueueMapping, binary.LittleEndian.AppendUint16(nil, a.queueMapping))
	}
	if a.flags&skbeditFPriority != 0 {
		ops.u32(maxMsg, xtcpnl.TcaSkbeditPriority, a.priority)
	}
	if a.flags&skbeditFMark != 0 {
		ops.u32(maxMsg, xtcpnl.TcaSkbeditMark, a.mark)
	}
	if a.flags&skbeditFMask != 0 {
		ops.u32(maxMsg, xtcpnl.TcaSkbeditMask, a.mask)
	}
	if a.flags&skbeditFPtype != 0 {
		ops.put(maxMsg, xtcpnl.TcaSkbeditPtype, binary.LittleEndian.AppendUint16(nil, a.ptype))
	}
	if a.pureFlags != 0 {
		ops.put(maxMsg, xtcpnl.TcaSkbeditFlags, binary.LittleEndian.AppendUint64(nil, a.pureFlags))
	}
	ops.end(nest)
	return args, true, nil
}

// skbeditLoop is parse_skbedit's keyword loop: done is a return -1.
func (r *runner) skbeditLoop(a *skbeditArgs, args []string) (rest []string, done bool, err error) {
	for len(args) > 0 {
		w := args[0]
		switch {
		case matches(w, "queue_mapping"):
			a.flags |= skbeditFQueueMapping
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			v, ok := getUnsigned(args[0], 10)
			if !ok || v > math.MaxUint16 {
				r.errf("Illegal queue_mapping\n")
				return nil, true, nil
			}
			a.queueMapping = uint16(v)
			a.ok++
		case matches(w, "priority"):
			a.flags |= skbeditFPriority
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			v, ok := tcClassid(args[0])
			if !ok {
				r.errf("Illegal priority\n")
				return nil, true, nil
			}
			a.priority = v
			a.ok++
		case matches(w, "mark"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			mark, mask, slash := strings.Cut(args[0], "/")
			if slash {
				r.mem.nul(args, len(mark)) // m_skbedit.c:86, never put back
			}
			a.flags |= skbeditFMark
			v, ok := getU32(mark, 0)
			if !ok {
				r.errf("Illegal mark\n")
				return nil, true, nil
			}
			a.mark = v
			if slash {
				m, ok := getU32(mask, 0)
				if !ok {
					r.errf("Illegal mask\n")
					return nil, true, nil
				}
				a.mask = m
				a.flags |= skbeditFMask
			}
			a.ok++
		case matches(w, "ptype"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			p, ok := skbeditPtypeA2N(args[0])
			if !ok {
				r.errf("Illegal ptype (%s)\n", args[0])
				return nil, true, nil
			}
			a.ptype = p
			a.flags |= skbeditFPtype
			a.ok++
		case matches(w, "inheritdsfield"):
			a.pureFlags |= xtcpnl.SkbeditFInheritDsfield
			a.ok++
		case matches(w, helpWord):
			r.skbeditExplain()
			return nil, false, exitCode(-1)
		default:
			return args, false, nil
		}
		args = args[1:]
	}
	return args, false, nil
}

// skbeditPtypeA2N is the ptype arm's matches, in tc's order: host,
// broadcast, multicast, otherhost.
func skbeditPtypeA2N(s string) (uint16, bool) {
	for i, n := range skbeditPtypes {
		if matches(s, n) {
			return uint16(i), true
		}
	}
	return 0, false
}
