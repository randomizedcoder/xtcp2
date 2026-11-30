//go:build gotc_write

package gotc

import (
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_csum.c parse_csum and parse_csum_args at iproute2 v7.2.0.

// csumExplain is m_csum.c explain.
func (r *runner) csumExplain() {
	r.errf("%s", "Usage: ... csum <UPDATE>\n"+
		"Where: UPDATE := <TARGET> [<UPDATE>]\n"+
		"       TARGET := { ip4h | icmp | igmp | tcp | udp | udplite | sctp | <SWEETS> }\n"+
		"       SWEETS := { and | or | '+' }\n")
}

// parseCsum is parse_csum: each word csum is a prefix of starts another
// list (so `c` does), and `index` straight after it jumps past the empty
// list check and the control word (W173). parse_csum_args never fails, so
// "Illegal csum construct (%s)" cannot be reached.
func (r *runner) parseCsum(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	var sel xtcpnl.TcActInt
	ok := 0
	var err error
	skip := false
loop:
	for len(args) > 0 {
		switch {
		case matches(args[0], xtcpnl.TcActKindCsum):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if args[0] == wordIndex {
				skip = true
				break loop
			}
			args = csumArgs(args, &sel.V)
			ok++
		case matches(args[0], helpWord):
			r.csumExplain()
			return nil, false, exitCode(-1)
		default:
			break loop
		}
	}
	if !skip {
		if ok == 0 {
			r.csumExplain()
			return nil, false, nil
		}
		if sel.V == 0 {
			r.errf("Illegal csum construct, empty <UPDATE> list\n")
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
			r.errf("Illegal \"index\" (%s) <csum>\n", args[0])
			return nil, false, nil
		}
		sel.Index = i
		args = args[1:]
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaCsumParms, sel.Append(nil))
	ops.end(nest)
	return args, true, nil
}

// csumArgs is parse_csum_args: update targets by prefix, in tc's order (so
// `i` is iph and `u` is udp, W170), with and, or and + skipped; it stops
// at the first other word.
func csumArgs(args []string, flags *uint32) []string {
	for ; len(args) > 0; args = args[1:] {
		w := args[0]
		switch {
		case matches(w, "iph"), matches(w, "ip4h"), matches(w, "ipv4h"):
			*flags |= xtcpnl.TcaCsumUpdateFlagIPv4Hdr
		case matches(w, "icmp"):
			*flags |= xtcpnl.TcaCsumUpdateFlagICMP
		case matches(w, "igmp"):
			*flags |= xtcpnl.TcaCsumUpdateFlagIGMP
		case matches(w, "tcp"):
			*flags |= xtcpnl.TcaCsumUpdateFlagTCP
		case matches(w, "udp"):
			*flags |= xtcpnl.TcaCsumUpdateFlagUDP
		case matches(w, "udplite"):
			*flags |= xtcpnl.TcaCsumUpdateFlagUDPLite
		case matches(w, "sctp"):
			*flags |= xtcpnl.TcaCsumUpdateFlagSCTP
		case matches(w, "and"), matches(w, "or"), matches(w, "+"):
		default:
			return args
		}
	}
	return args
}
