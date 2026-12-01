//go:build gotc_write

package gotc

import (
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_simple.c parse_simple at iproute2 v7.2.0.

// simpMaxData is SIMP_MAX_DATA: the length of TCA_DEF_DATA, whatever the
// string's.
const simpMaxData = 32

// simpleExplain is m_simple.c explain.
func (r *runner) simpleExplain() {
	r.errf("%s", "Usage:... simple [sdata STRING] [index INDEX] [CONTROL]\n"+
		"\tSTRING being an arbitrary string\n"+
		"\tINDEX := optional index value used\n"+
		"\tCONTROL := reclassify|pipe|drop|continue|ok\n")
}

// parseSimple is parse_simple: the usage's order is not the parser's,
// which reads the control word before the index (W190); a bare kind or
// sdata is incomplete (W191); and TCA_DEF_DATA is SIMP_MAX_DATA bytes
// from the string on, whatever its length (W189): the words after it and,
// past them, memory gotc cannot know and sends as zeros.
func (r *runner) parseSimple(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	var sel xtcpnl.TcGen
	var simp []string // argv from simpdata on, nil for none
	ok := 0
	var err error
loop:
	for len(args) > 0 {
		switch {
		case matches(args[0], xtcpnl.TcActKindSimple):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
		case matches(args[0], "sdata"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			ok++
			simp, args = args, args[1:]
		case matches(args[0], helpWord):
			r.simpleExplain()
			return nil, false, exitCode(-1)
		default:
			break loop
		}
	}
	if args, sel.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	if len(args) > 0 && matches(args[0], "index") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, good := getU32(args[0], 10)
		if !good {
			r.errf("simple: Illegal \"index\" (%s)\n", args[0])
			return nil, false, nil
		}
		sel.Index = i
		ok++
		args = args[1:]
	}
	if ok == 0 {
		r.simpleExplain()
		return nil, false, nil
	}
	if simp != nil && len(cstr(simp[0])) > simpMaxData-1 {
		r.errf("simple: Illegal string len %d <%s>\n", len(cstr(simp[0])), cstr(simp[0]))
		return nil, false, nil
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaDefParms, sel.Append(nil))
	if simp != nil {
		data, _ := r.mem.bytesAt(simp, simpMaxData)
		ops.put(maxMsg, xtcpnl.TcaDefData, data)
	}
	ops.end(nest)
	return args, true, nil
}
