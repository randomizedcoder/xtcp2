//go:build gotc_write

package gotc

import (
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc/m_sample.c parse_sample at iproute2 v7.2.0.

// sampleExplain is m_sample.c explain.
func (r *runner) sampleExplain() {
	r.errf("%s", "Usage: sample SAMPLE_CONF\n"+
		"where:\n"+
		"\tSAMPLE_CONF := SAMPLE_PARAMS | SAMPLE_INDEX\n"+
		"\tSAMPLE_PARAMS := rate RATE group GROUP [trunc SIZE] [SAMPLE_INDEX]\n"+
		"\tSAMPLE_INDEX := index INDEX\n"+
		"\tRATE := The ratio of packets observed at the data source to the samples generated.\n"+
		"\tGROUP := the psample sampling group\n"+
		"\tSIZE := the truncation size\n"+
		"\tINDEX := integer index of the sample action\n")
}

// sampleUsage is m_sample.c usage: exit(-1), which ends a -force batch
// (W201).
func (r *runner) sampleUsage() error {
	r.sampleExplain()
	return exitCode(-1)
}

// missarg is lib/utils.c missarg: exit(-1).
func (r *runner) missarg(key string) error {
	r.errf("Error: argument \"%s\" is required\n", key)
	return exitCode(-1)
}

// sampleArgs is parse_sample's locals.
type sampleArgs struct {
	p                           xtcpnl.TcGen
	trunc, group, rate          uint32
	truncSet, groupSet, rateSet bool
}

// parseSample is parse_sample: the bare kind is missarg("sample count")
// (W211); an index skips the rate and group checks (W212).
func (r *runner) parseSample(ops *fops, args []string, tcaID uint16) ([]string, bool, error) {
	if len(args) <= 1 {
		return nil, false, r.missarg("sample count")
	}
	args = args[1:]
	var a sampleArgs
	args, err := r.sampleLoop(&a, args)
	if err != nil {
		return nil, false, err
	}
	if args, a.p.Action, err = r.parseActionControlDflt(args, tcActPipe); err != nil {
		return nil, false, err
	}
	args, done, err := r.actIndex(args, &a.p.Index, "sample: Illegal \"index\"\n")
	if err != nil || done {
		return nil, false, err
	}
	if a.p.Index == 0 && !a.groupSet {
		r.errf("param \"group\" not set\n")
		return nil, false, r.sampleUsage()
	}
	if a.p.Index == 0 && !a.rateSet {
		r.errf("param \"rate\" not set\n")
		return nil, false, r.sampleUsage()
	}
	nest := ops.begin(maxMsg, tcaID)
	ops.put(maxMsg, xtcpnl.TcaSampleParms, a.p.Append(nil))
	if a.rateSet {
		ops.u32(maxMsg, xtcpnl.TcaSampleRate, a.rate)
	}
	if a.groupSet {
		ops.u32(maxMsg, xtcpnl.TcaSamplePsampleGroup, a.group)
	}
	if a.truncSet {
		ops.u32(maxMsg, xtcpnl.TcaSampleTruncSize, a.trunc)
	}
	ops.end(nest)
	return args, true, nil
}

// sampleLoop is parse_sample's keyword loop; each bad value is its message
// and usage's exit(-1).
func (r *runner) sampleLoop(a *sampleArgs, args []string) ([]string, error) {
	var err error
	for len(args) > 0 {
		w := args[0]
		var dst *uint32
		var set *bool
		var msg string
		switch {
		case matches(w, "rate"):
			dst, set, msg = &a.rate, &a.rateSet, "Illegal rate %s\n"
		case matches(w, "group"):
			dst, set, msg = &a.group, &a.groupSet, "Illegal group num %s\n"
		case matches(w, "trunc"):
			dst, set, msg = &a.trunc, &a.truncSet, "Illegal truncation size %s\n"
		case matches(w, helpWord):
			return nil, r.sampleUsage()
		default:
			return args, nil
		}
		if args, err = r.nextArg(args); err != nil {
			return nil, err
		}
		v, ok := getU32(args[0], 10)
		if !ok {
			r.errf(msg, args[0])
			return nil, r.sampleUsage()
		}
		*dst, *set = v, true
		args = args[1:]
	}
	return args, nil
}
