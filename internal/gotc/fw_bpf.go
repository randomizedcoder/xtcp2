//go:build gotc_write

package gotc

import (
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/f_bpf.c bpf_parse_opt at iproute2 v7.2.0.

// bpfFoptExplain is f_bpf.c explain, with bpf_prog_to_default_section of
// BPF_PROG_TYPE_SCHED_CLS.
func (r *runner) bpfFoptExplain() {
	r.errf("%s", "Usage: ... bpf ...\n"+
		"\n"+
		"BPF use case:\n"+
		" bytecode BPF_BYTECODE\n"+
		" bytecode-file FILE\n"+
		"\n"+
		"eBPF use case:\n"+
		" object-file FILE [ section CLS_NAME ] [ export UDS_FILE ] [ verbose ] [ direct-action ] [ skip_hw | skip_sw ]\n"+
		" object-pinned FILE [ direct-action ] [ skip_hw | skip_sw ]\n"+
		"\n"+
		"Common remaining options:\n"+
		" [ action ACTION_SPEC ]\n"+
		" [ classid CLASSID ]\n"+
		"\n"+
		"Where BPF_BYTECODE := 's,c t f k,c t f k,c t f k,...'\n"+
		"c,t,f,k and s are decimals; s denotes number of 4-tuples\n"+
		"\n"+
		"Where FILE points to a file containing the BPF_BYTECODE string,\n"+
		"an ELF file containing eBPF map definitions and bytecode, or a\n"+
		"pinned eBPF program.\n"+
		"\n"+
		"Where CLS_NAME refers to the section name containing the\n"+
		"classifier (default 'classifier').\n"+
		"\n"+
		"Where UDS_FILE points to a unix domain socket file in order\n"+
		"to hand off control of all created eBPF maps to an agent.\n"+
		"\n"+
		"ACTION_SPEC := ... look at individual actions\n"+
		"NOTE: CLASSID is parsed as hexadecimal input.\n")
}

// parseBpfFopt is f_bpf.c bpf_parse_opt. No words send no TCA_OPTIONS
// (W316); the program is parsed in the loop but loaded after it, so
// OPS_LEN and OPS follow CLASSID, ACT and POLICE in command order, then
// FLAGS_GEN and FLAGS (W317), and with no program word the zeroed cfg is
// an empty bytecode: OPS_LEN 0 and an empty OPS (W315). The prefixes are
// the loop's order: `s` is skip_hw, `f` flowid, `p` police (W318). An
// object file is refused after the whole loop, where tc loads it.
func parseBpfFopt(r *runner, m *fmod) error {
	if err := r.bpfFoptHandle(m); err != nil {
		return err
	}
	args := m.rest
	if len(args) == 0 {
		return nil
	}
	tail := m.ops.begin(maxMsg, xtcpnl.TcaOptions)
	var cfg bpfCfg
	var genFlags, flags uint32
	seenRun := false
	for len(args) > 0 {
		a := args[0]
		var err error
		prog := false
		switch {
		case matches(a, "run"):
			if args, err = r.nextArg(args); err != nil {
				return err
			}
			if seenRun {
				return r.duparg("run", args[0])
			}
			prog = true
		case matches(a, wordClassid) || matches(a, wordFlowid):
			if args, err = r.bpfFoptClassid(m, args); err != nil {
				return err
			}
		case matches(a, "direct-action") || matches(a, "da"):
			flags |= xtcpnl.TcaBpfFlagActDirect
		case matches(a, wordSkipHw):
			genFlags |= xtcpnl.TcaClsFlagsSkipHw
		case matches(a, wordSkipSw):
			genFlags |= xtcpnl.TcaClsFlagsSkipSw
		case matches(a, wordAction):
			if args, err = r.bpfFoptAction(m, args); err != nil {
				return err
			}
			continue
		case matches(a, "police"):
			rest, err := r.policeArm(m, args, xtcpnl.TcaBpfPolice)
			if err != nil {
				return err
			}
			args = rest
			continue
		case matches(a, helpWord):
			r.bpfFoptExplain()
			return errKindParse
		default:
			if seenRun {
				r.errf("What is \"%s\"?\n", a)
				r.bpfFoptExplain()
				return errKindParse
			}
			prog = true
		}
		if prog { // opt_bpf
			seenRun = true
			rest, ok, err := r.bpfDoParse(args, &cfg)
			if err != nil {
				return err
			}
			if !ok {
				r.errf("Unable to parse bpf command line\n")
				return errKindParse
			}
			args = rest
		}
		args = args[1:] // NEXT_ARG_FWD
	}
	if err := cfg.load(); err != nil {
		return err
	}
	m.ops.put(maxMsg, xtcpnl.TcaBpfOpsLen, cfg.opsLen())
	m.ops.put(maxMsg, xtcpnl.TcaBpfOps, cfg.opsBytes())
	if genFlags != 0 {
		m.ops.u32(maxMsg, xtcpnl.TcaBpfFlagsGen, genFlags)
	}
	if flags != 0 {
		m.ops.u32(maxMsg, xtcpnl.TcaBpfFlags, flags)
	}
	m.ops.end(tail)
	return nil
}

// bpfFoptHandle is bpf_parse_opt's handle: get_u32 base 0.
func (r *runner) bpfFoptHandle(m *fmod) error {
	if !m.a.hasHandle {
		return nil
	}
	v, ok := getU32(m.handle, 0)
	if !ok {
		r.errf("Illegal \"handle\"\n")
		return errKindParse
	}
	m.w.Handle = v
	return nil
}

// bpfFoptClassid is the classid and flowid arm: NEXT_ARG, then get_tc_classid
// and TCA_BPF_CLASSID, sent each time the word comes (W317).
func (r *runner) bpfFoptClassid(m *fmod, args []string) ([]string, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	c, ok := tcClassid(args[0])
	if !ok {
		r.errf("Illegal \"classid\"\n")
		return nil, errKindParse
	}
	m.ops.u32(maxMsg, xtcpnl.TcaBpfClassid, c)
	return args, nil
}

// bpfFoptAction is the action arm: NEXT_ARG, then parse_action into
// TCA_BPF_ACT; it returns the words after the actions, already advanced.
func (r *runner) bpfFoptAction(m *fmod, args []string) ([]string, error) {
	v, err := r.nextArg(args)
	if err != nil {
		return nil, err
	}
	rest, ok, err := r.parseAction(m, v, xtcpnl.TcaBpfAct)
	if err != nil {
		return nil, err
	}
	if !ok {
		r.errf("Illegal \"action\"\n")
		return nil, errKindParse
	}
	return rest, nil
}
