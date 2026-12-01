//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/f_flow.c flow_parse_opt at iproute2 v7.2.0. Its match (an ematch
// tree) waits for increment 21.

// The FLOW_KEY_* indices get_addend tests as if they were bits (W103).
const (
	flowKeySrc     = 0
	flowKeyDst     = 1
	flowKeyNfctSrc = 9
	flowKeyNfctDst = 10
)

// flowExplain is f_flow.c explain.
func (r *runner) flowExplain() {
	r.errf("%s", "Usage: ... flow ...\n"+
		"\n"+
		" [mapping mode]: map key KEY [ OPS ] ...\n"+
		" [hashing mode]: hash keys KEY-LIST ... [ perturb SECS ]\n"+
		"\n"+
		"                 [ divisor NUM ] [ baseclass ID ] [ match EMATCH_TREE ]\n"+
		"                 [ action ACTION_SPEC ]\n"+
		"\n"+
		"KEY-LIST := [ KEY-LIST , ] KEY\n"+
		"KEY      := [ src | dst | proto | proto-src | proto-dst | iif | priority |\n"+
		"              mark | nfct | nfct-src | nfct-dst | nfct-proto-src |\n"+
		"              nfct-proto-dst | rt-classid | sk-uid | sk-gid |\n"+
		"              vlan-tag | rxhash ]\n"+
		"OPS      := [ or NUM | and NUM | xor NUM | rshift NUM | addend NUM ]\n"+
		"ID       := X:Y\n")
}

// flowParseKeys is flow_parse_keys: comma-separated keys, each the first
// flow_keys entry (fkind.go's flowKeys) it is a prefix of, so "p" is
// proto; nkeys counts duplicates (W107). Each comma reached is written to
// NUL before its key is matched, and stays so in argv's memory (W189).
func (r *runner) flowParseKeys(words []string) (keys, nkeys uint32, ok bool) {
	for s := range strings.SplitSeq(words[0], ",") {
		r.mem.nulEach(words, ',', 1+int(nkeys))
		i := 0
		for i < len(flowKeys) && !matches(s, flowKeys[i]) {
			i++
		}
		if i == len(flowKeys) {
			r.errf("Unknown flow key \"%s\"\n", s)
			return 0, 0, false
		}
		keys |= 1 << i
		nkeys++
	}
	return keys, nkeys, true
}

// transferBitop is f_flow.c transfer_bitop.
func transferBitop(mask, xor *uint32, m, x uint32) {
	*xor = x ^ (*xor & m)
	*mask &= m
}

// flowAddend is get_addend: an optional '-', then get_u32 base 0, or, when
// keys holds a "bit" of the address keys' enum values (which src, dst and
// proto-src are, and nfct-src is not: W103), an address whose last 32
// bits are taken, through get_addr, which exits 1 on a bad one (W104).
func (r *runner) flowAddend(arg string, keys uint32) (uint32, bool, error) {
	neg := strings.HasPrefix(arg, "-")
	if neg {
		arg = arg[1:]
	}
	v, ok := getU32(arg, 0)
	if !ok {
		if keys&(flowKeySrc|flowKeyDst|flowKeyNfctSrc|flowKeyNfctDst) == 0 {
			return 0, false, nil
		}
		a, good := getAddr1(arg, unix.AF_UNSPEC)
		if !good {
			r.errf("Error: any valid address is expected rather than \"%s\".\n", arg)
			return 0, false, exitCode(1)
		}
		switch a.family {
		case unix.AF_INET:
			v = binary.BigEndian.Uint32(a.data[0:4])
		case unix.AF_INET6:
			v = binary.BigEndian.Uint32(a.data[12:16])
		default: // all and any: family AF_UNSPEC
			return 0, false, nil
		}
	}
	if neg {
		v = -v
	}
	return v, true, nil
}

// flowU32 is an arm that get_u32s its value: on failure "Illegal \"what\"".
func (r *runner) flowU32(args []string, what string) ([]string, uint32, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, 0, err
	}
	v, ok := getU32(args[0], 0)
	if !ok {
		r.errf("Illegal \"%s\"\n", what)
		return nil, 0, errKindParse
	}
	return args, v, nil
}

// parseFlowFopt is f_flow.c flow_parse_opt: the nest is always sent, the
// attributes in argv order, then MODE (always, so a change resets a hash
// filter to map, W108), then MASK and XOR unless they are the identity
// (W109).
func parseFlowFopt(r *runner, m *fmod) error {
	if m.a.hasHandle {
		v, ok := getU32(m.handle, 0)
		if !ok {
			r.errf("Illegal \"handle\"\n")
			return errKindParse
		}
		m.w.Handle = v
	}
	tail := m.ops.begin(fwBound, xtcpnl.TcaOptions)
	f := flowState{mask: ^uint32(0), mode: xtcpnl.FlowModeMap}
	args := m.rest
	for len(args) > 0 {
		next, step, err := r.flowWord(m, &f, args)
		if err != nil {
			return err
		}
		args = next
		if step {
			args = args[1:]
		}
	}
	if f.nkeys > 1 && f.mode != xtcpnl.FlowModeHash {
		r.errf("Invalid mode \"map\" for multiple keys\n")
		return errKindParse
	}
	m.ops.u32(fwBound, xtcpnl.TcaFlowMode, f.mode)
	if f.mask != ^uint32(0) || f.xor != 0 {
		m.ops.u32(fwBound, xtcpnl.TcaFlowMask, f.mask)
		m.ops.u32(fwBound, xtcpnl.TcaFlowXor, f.xor)
	}
	m.ops.end(tail)
	return nil
}

// flowState is flow_parse_opt's locals.
type flowState struct {
	mask, xor   uint32
	keys, nkeys uint32
	mode        uint32
}

// flowWord is one pass of flow_parse_opt's loop, its tests in tc's order
// ("h" is hash, "p" perturb). step is the loop's argv++ at the bottom,
// which the police, action and match arms skip.
func (r *runner) flowWord(m *fmod, f *flowState, args []string) (rest []string, step bool, err error) {
	a := args[0]
	var v uint32
	switch {
	case matches(a, "map"):
		f.mode = xtcpnl.FlowModeMap
	case matches(a, "hash"):
		f.mode = xtcpnl.FlowModeHash
	case matches(a, "keys"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		var ok bool
		if f.keys, f.nkeys, ok = r.flowParseKeys(args); !ok {
			return nil, false, errKindParse
		}
		m.ops.u32(fwBound, xtcpnl.TcaFlowKeys, f.keys)
	case matches(a, "and"):
		if args, v, err = r.flowU32(args, "mask"); err != nil { // W106
			return nil, false, err
		}
		transferBitop(&f.mask, &f.xor, v, 0)
	case matches(a, "or"):
		if args, v, err = r.flowU32(args, "or"); err != nil {
			return nil, false, err
		}
		transferBitop(&f.mask, &f.xor, ^v, v)
	case matches(a, "xor"):
		if args, v, err = r.flowU32(args, "xor"); err != nil {
			return nil, false, err
		}
		transferBitop(&f.mask, &f.xor, ^uint32(0), v)
	case matches(a, "rshift"), matches(a, "divisor"), matches(a, wordPerturb):
		t, what := xtcpnl.TcaFlowRshift, "rshift"
		switch {
		case matches(a, "divisor"):
			t, what = xtcpnl.TcaFlowDivisor, "divisor"
		case matches(a, wordPerturb):
			t, what = xtcpnl.TcaFlowPerturb, wordPerturb
		}
		if args, v, err = r.flowU32(args, what); err != nil {
			return nil, false, err
		}
		m.ops.u32(fwBound, t, v)
	case matches(a, "addend"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		v, ok, err := r.flowAddend(args[0], f.keys)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			r.errf("Illegal \"addend\"\n")
			return nil, false, errKindParse
		}
		m.ops.u32(fwBound, xtcpnl.TcaFlowAddend, v)
	case matches(a, "baseclass"):
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		c, ok := tcClassid(args[0])
		if !ok || c&0xFFFF == 0 {
			r.errf("Illegal \"baseclass\"\n")
			return nil, false, errKindParse
		}
		m.ops.u32(fwBound, xtcpnl.TcaFlowBaseclass, c)
	default:
		return r.flowTail(m, args)
	}
	return args, true, nil
}

// flowTail is flow_parse_opt's last arms: police, action, match, help and
// the unknown word.
func (r *runner) flowTail(m *fmod, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case matches(a, "police"):
		rest, err := r.policeArm(m, args, xtcpnl.TcaFlowPolice)
		if err != nil {
			return nil, false, err
		}
		return rest, false, nil
	case matches(a, wordAction):
		v, err := r.nextArg(args)
		if err != nil {
			return nil, false, err
		}
		rest, ok, err := r.parseAction(m, v, xtcpnl.TcaFlowAct)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			r.errf("Illegal \"action\"\n")
			return nil, false, errKindParse
		}
		return rest, false, nil
	case matches(a, "match"):
		rest, err := r.emMatchArm(m, args, xtcpnl.TcaFlowEmatches)
		return rest, false, err
	case matches(a, helpWord):
		r.flowExplain()
		return nil, false, errKindParse
	}
	r.errf("What is \"%s\"?\n", a)
	r.flowExplain()
	return nil, false, errKindParse
}
