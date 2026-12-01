//go:build gotc_write

package gotc

import (
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_bpf.c bpf_parse_opt at iproute2 v7.2.0.

// bpfActExplain is m_bpf.c explain, with bpf_prog_to_default_section of
// BPF_PROG_TYPE_SCHED_ACT.
func (r *runner) bpfActExplain() {
	r.errf("%s", "Usage: ... bpf ... [ index INDEX ]\n"+
		"\n"+
		"BPF use case:\n"+
		" bytecode BPF_BYTECODE\n"+
		" bytecode-file FILE\n"+
		"\n"+
		"eBPF use case:\n"+
		" object-file FILE [ section ACT_NAME ] [ export UDS_FILE ] [ verbose ]\n"+
		" object-pinned FILE\n"+
		"\n"+
		"Where BPF_BYTECODE := 's,c t f k,c t f k,c t f k,...'\n"+
		"c,t,f,k and s are decimals; s denotes number of 4-tuples\n"+
		"\n"+
		"Where FILE points to a file containing the BPF_BYTECODE string,\n"+
		"an ELF file containing eBPF map definitions and bytecode, or a\n"+
		"pinned eBPF program.\n"+
		"\n"+
		"Where ACT_NAME refers to the section name containing the\n"+
		"action (default 'action').\n"+
		"\n"+
		"Where UDS_FILE points to a unix domain socket file in order\n"+
		"to hand off control of all created eBPF maps to an agent.\n"+
		"\n"+
		"Where optionally INDEX points to an existing action, or\n"+
		"explicitly specifies an action index upon creation.\n")
}

// parseBpf is bpf_parse_opt: the nest opens before the loop, which a
// bare kind never reaches (W313); `index` ends the loop, so `bpf index 5`
// sends PARMS alone (W312), and the first word that is no run, help or
// index is the program's mode word (`bpf drop` is "What mode is", W312).
// After the program, any word ends the loop: a second program word is
// left for parse_action (a control, or the next kind). Each program is
// loaded as parsed, its OPS_LEN and OPS written at once.
func (r *runner) parseBpf(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	args, err := r.nextArg(args)
	if err != nil {
		return nil, false, err
	}
	nest := ops.begin(maxMsg, tcaID)
	seenRun := false
loop:
	for len(args) > 0 {
		switch {
		case matches(args[0], "run"):
			if args, err = r.nextArg(args); err != nil {
				return nil, false, err
			}
			if seenRun {
				return nil, false, r.duparg("run", args[0])
			}
		case matches(args[0], helpWord):
			r.bpfActExplain()
			return nil, false, nil
		case matches(args[0], "index"):
			break loop
		case seenRun:
			break loop
		}
		seenRun = true // opt_bpf
		var cfg bpfCfg
		rest, ok, err := r.bpfDoParse(args, &cfg)
		if err != nil || !ok {
			return nil, false, err
		}
		if err := cfg.load(); err != nil {
			return nil, false, err
		}
		ops.put(maxMsg, xtcpnl.TcaActBpfOpsLen, cfg.opsLen())
		ops.put(maxMsg, xtcpnl.TcaActBpfOps, cfg.opsBytes())
		args = rest[1:] // NEXT_ARG_FWD
	}
	var parm xtcpnl.TcGen
	if args, parm.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	if len(args) > 0 && matches(args[0], "index") {
		if args, err = r.nextArg(args); err != nil {
			return nil, false, err
		}
		i, good := getU32(args[0], 10)
		if !good {
			r.errf("bpf: Illegal \"index\"\n")
			return nil, false, nil
		}
		parm.Index = i
		args = args[1:]
	}
	ops.put(maxMsg, xtcpnl.TcaActBpfParms, parm.Append(nil))
	ops.end(nest)
	return args, true, nil
}
