//go:build gotc_write

package gotc

import (
	"fmt"
	"math"
	"strconv"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The filter side of tc's actions at iproute2 v7.2.0: m_action.c
// parse_action (each action's prio nest, kind, options, cookie, hw_stats
// and flags), tc_util.c action_a2n and parse_action_control, and m_gact.c
// parse_gact. Every other action kind is refused by name until the
// actions increment; an unknown name is get_action_kind's fallback to
// gact's parser, with the name kept as TCA_ACT_KIND (W114).

// tcCookieMax is TC_COOKIE_MAX_SIZE.
const tcCookieMax = 16

// The TCA_ACT_FLAGS bits.
const (
	tcaActFlagsNoPercpu = 1 << 0
	tcaActFlagsSkipHw   = 1 << 1
	tcaActFlagsSkipSw   = 1 << 2
)

// The PGACT_* random types.
const (
	pgactNetrand = 1
	pgactDeterm  = 2
)

// actionA2N is action_a2n with allow_num false: the first control word arg
// is a prefix of, in tc's order.
func actionA2N(arg string) (int32, bool) {
	for _, c := range [...]struct {
		a string
		n int32
	}{
		{"continue", tcActUnspec}, {wordDrop, tcActShot}, {"shot", tcActShot}, {"pass", tcActOK},
		{"ok", tcActOK}, {"reclassify", tcActReclassify}, {"pipe", tcActPipe},
		{"goto", tcActGotoChain}, {"jump", tcActJump}, {"trap", tcActTrap},
	} {
		if matches(arg, c.a) {
			return c.n, true
		}
	}
	return 0, false
}

// parseActionControl is parse_action_control(…, allow_num false): a
// control word, with goto's "chain N" and jump's count, and the step past
// it. ok false is its -1, after its message.
func (r *runner) parseActionControl(args []string) (rest []string, result int32, ok bool, err error) {
	if len(args) == 0 {
		return nil, 0, false, nil
	}
	result, found := actionA2N(args[0])
	if !found {
		r.errf("Bad action type %s\n", args[0])
		return nil, 0, false, nil
	}
	switch result {
	case tcActGotoChain:
		if len(args) < 2 {
			return nil, 0, false, r.incomplete()
		}
		args = args[1:]
		if !matches(args[0], "chain") {
			r.errf("\"chain index\" expected\n")
			return nil, 0, false, nil
		}
		if len(args) < 2 {
			return nil, 0, false, r.incomplete()
		}
		args = args[1:]
		idx, ok := getU32(args[0], 10)
		if !ok || idx > tcActExtValMask {
			r.errf("Illegal \"chain index\"\n")
			return nil, 0, false, nil
		}
		result |= int32(idx)
	case tcActJump:
		if len(args) < 2 {
			return nil, 0, false, r.incomplete()
		}
		args = args[1:]
		cnt, ok := getU32(args[0], 10)
		if !ok || cnt > tcActExtValMask {
			r.errf("Invalid \"jump count\" (%s)\n", args[0])
			return nil, 0, false, nil
		}
		result |= int32(cnt) // W115: 0 and 512 pass
	}
	return args[1:], result, true, nil
}

// newCmd is m_action.c new_cmd: a word that starts the next tc command,
// tested before the control words, so "d" is delete, not drop (W116).
func newCmd(w string) bool {
	return matches(w, "change") || matches(w, "replace") || matches(w, "delete") ||
		matches(w, "get") || matches(w, "add")
}

// actionCookie is parse_action's act_ck: set by a cookie and never reset,
// so every later action of the same list sends it too (W112).
type actionCookie struct {
	b [tcCookieMax]byte
	n int
}

// parseAction is parse_action(&argc, &argv, tcaID, n): args starts after
// the kind's wordAction word. It records the action table in m.ops and
// returns the words after it: the first flowid or classid, or a new_cmd
// word. ok false is its -1 (after "parse_action: bad value").
func (r *runner) parseAction(m *fmod, args []string, tcaID uint16) (rest []string, ok bool, err error) {
	if len(args) == 0 {
		return nil, false, nil
	}
	tab := m.ops.begin(maxMsg, tcaID)
	var ck actionCookie
	prio, done, eap := 0, 0, false
loop:
	for len(args) > 0 {
		w := args[0]
		switch {
		case w == wordAction:
			args, eap = args[1:], true
		case w == wordFlowid, w == wordClassid:
			break loop
		case w == helpWord:
			return nil, false, nil
		case newCmd(w):
			if done == 0 {
				return args, true, nil // goto done: the table's nest is left open
			}
			break loop
		default:
			eap = false
			prio++
			next, good, err := r.parseOneAction(m, args, prio, &ck)
			if err != nil || !good {
				return nil, false, err
			}
			args = next
			done++
		}
	}
	if eap {
		r.errf("bad action empty %d\n", 1)
		r.badActionValue(args)
		return nil, false, nil
	}
	m.ops.end(tab)
	return args, true, nil
}

// badActionValue is parse_action's bad_val message: argc and *argv, whose
// NULL past the last word glibc prints as wordNull (W111).
func (r *runner) badActionValue(args []string) {
	w := wordNull
	if len(args) > 0 {
		w = args[0]
	}
	r.errf("parse_action: bad value (%d:%s)!\n", len(args), w)
}

// parseOneAction is one pass of parse_action's else arm: the kind (gact
// for a control word), its prio nest with TCA_ACT_KIND and the kind's
// options, then cookie, hw_stats, no_percpu and the skip flags, in that
// fixed order (W117). ok false with a nil error is its goto bad_val.
func (r *runner) parseOneAction(m *fmod, args []string, prio int, ck *actionCookie) (rest []string, ok bool, err error) {
	k := xtcpnl.TcActKindGact
	if _, isCtl := actionA2N(args[0]); !isCtl {
		k = truncKind(args[0])
	}
	if k != xtcpnl.TcActKindGact && linkedActKinds[k] {
		return nil, false, fmt.Errorf("%w: tc filter action kind %s", errNotImplemented, k)
	}
	if prio > math.MaxUint16 {
		return nil, false, fmt.Errorf("%w: action prio %d past a u16 attribute type", errNotImplemented, prio)
	}
	nest := m.ops.begin(maxMsg, uint16(prio))
	m.ops.str(maxMsg, xtcpnl.TcaActKind, k)
	kindAt := args
	args, ok, err = r.parseGact(m, args, xtcpnl.TcaActOptions|unix.NLA_F_NESTED)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		// parse_gact writes argc and argv back only on success.
		r.errf("bad action parsing\n")
		r.badActionValue(kindAt)
		return nil, false, nil
	}
	if len(args) > 0 && args[0] == "cookie" {
		if len(args) < 2 {
			return nil, false, r.incomplete()
		}
		v := args[1]
		if len(v) > tcCookieMax*2 {
			return nil, false, r.invarg(strconv.Itoa(len(v))+" Max allowed size "+strconv.Itoa(tcCookieMax*2), v)
		}
		if len(v)%2 != 0 || !hex2mem(v, ck.b[:len(v)/2]) {
			return nil, false, r.invarg("cookie must be a hex string\n", v)
		}
		ck.n = len(v) / 2
		args = args[2:]
	}
	if ck.n > 0 {
		m.ops.put(maxMsg, xtcpnl.TcaActCookie, append([]byte(nil), ck.b[:ck.n]...))
	}
	if len(args) > 0 && matches(args[0], "hw_stats") {
		if len(args) < 2 {
			return nil, false, r.incomplete()
		}
		hw, ok := hwStatsA2N(args[1])
		if !ok {
			return nil, false, r.invarg("value is invalid\n", args[1])
		}
		m.ops.put(maxMsg, xtcpnl.TcaActHwStats, xtcpnl.AppendNlaBitfield32(nil, hw, hw))
		args = args[2:]
	}
	var flag uint32
	if len(args) > 0 && args[0] == "no_percpu" {
		flag |= tcaActFlagsNoPercpu
		args = args[1:]
	}
	for range 2 { // "we need to parse twice to fix skip flag out of order"
		switch {
		case len(args) > 0 && args[0] == wordSkipSw:
			flag |= tcaActFlagsSkipSw
			args = args[1:]
		case len(args) > 0 && args[0] == wordSkipHw:
			flag |= tcaActFlagsSkipHw
			args = args[1:]
		}
	}
	if flag != 0 {
		m.ops.put(maxMsg, xtcpnl.TcaActFlags, xtcpnl.AppendNlaBitfield32(nil, flag, flag))
	}
	m.ops.end(nest)
	return args, true, nil
}

// hwStatsA2N is parse_hw_stats's table, by prefix: immediate, delayed,
// disabled (no bit).
func hwStatsA2N(s string) (uint32, bool) {
	switch {
	case matches(s, "immediate"):
		return xtcpnl.TcaActHwStatsImmediate, true
	case matches(s, "delayed"):
		return xtcpnl.TcaActHwStatsDelayed, true
	case matches(s, "disabled"):
		return 0, true
	}
	return 0, false
}

// hex2mem is lib/utils.c hex2mem: two hex digits per byte.
func hex2mem(s string, mem []byte) bool {
	for i := range mem {
		hi, lo := hexVal(s[2*i]), hexVal(s[2*i+1])
		if hi < 0 || lo < 0 {
			return false
		}
		mem[i] = byte(hi<<4 | lo)
	}
	return true
}

// gactExplain is m_gact.c explain, with CONFIG_GACT_PROB.
func (r *runner) gactExplain() {
	r.errf("%s", "Usage: ... gact <ACTION> [RAND] [INDEX]\n"+
		"Where: \tACTION := reclassify | drop | continue | pass | pipe |\n"+
		"       \t          goto chain <CHAIN_INDEX> | jump <JUMP_COUNT>\n"+
		"\tRAND := random <RANDTYPE> <ACTION> <VAL>\n"+
		"\tRANDTYPE := netrand | determ\n"+
		"\tVAL : = value not exceeding 10000\n"+
		"\tJUMP_COUNT := Absolute jump from start of action list\n"+
		"\tINDEX := index value used\n"+
		"\n")
}

// gactUsage is m_gact.c usage: explain, then exit(-1), which ends a
// -force batch too (W121).
func (r *runner) gactUsage() error {
	r.gactExplain()
	return exitCode(-1)
}

// parseGact is m_gact.c parse_gact: args starts at the kind word (a
// control word, "gact", or the unknown name gact stands in for). ok false
// is its -1.
func (r *runner) parseGact(m *fmod, args []string, tcaID uint16) (rest []string, ok bool, err error) {
	var p xtcpnl.TcGact
	var pp xtcpnl.TcGactP
	rd := false
	if matches(args[0], xtcpnl.TcActKindGact) {
		if len(args) < 2 {
			return nil, false, r.incomplete()
		}
		args = args[1:]
	}
	skip := matches(args[0], "index")
	if !skip {
		var good bool
		args, p.Action, good, err = r.parseActionControl(args)
		if err != nil {
			return nil, false, err
		}
		if !good {
			return nil, false, r.gactUsage()
		}
		if len(args) > 0 {
			switch {
			case matches(args[0], "random"):
				args, ok, err = r.parseGactRandom(args, &pp)
				if err != nil || !ok {
					return args, false, err
				}
				rd = true
			case matches(args[0], helpWord):
				return nil, false, r.gactUsage()
			}
		}
	}
	if skip || len(args) > 0 {
		switch {
		case skip || matches(args[0], "index"):
			if len(args) < 2 {
				return nil, false, r.incomplete()
			}
			idx, good := getU32(args[1], 10)
			if !good {
				r.errf("Illegal \"index\"\n")
				return args[1:], false, nil
			}
			p.Index = idx
			args = args[2:]
		case matches(args[0], helpWord):
			return nil, false, r.gactUsage()
		}
	}
	nest := m.ops.begin(maxMsg, tcaID)
	m.ops.put(maxMsg, xtcpnl.TcaGactParms, p.Append(nil))
	if rd {
		m.ops.put(maxMsg, xtcpnl.TcaGactProb, pp.Append(nil))
	}
	m.ops.end(nest)
	return args, true, nil
}

// parseGactRandom is parse_gact's random arm: the type, the control and
// the probability. A probability get_u16 refuses makes tc print pp.pval,
// which nothing has set: the stack's bytes (W110), so gotc refuses it.
func (r *runner) parseGactRandom(args []string, pp *xtcpnl.TcGactP) ([]string, bool, error) {
	if len(args) < 2 {
		return nil, false, r.incomplete()
	}
	args = args[1:]
	switch {
	case matches(args[0], "netrand"):
		pp.Ptype = pgactNetrand
	case matches(args[0], "determ"):
		pp.Ptype = pgactDeterm
	default:
		r.errf("Illegal \"random type\"\n")
		return args, false, nil
	}
	if len(args) < 2 {
		return nil, false, r.incomplete()
	}
	args = args[1:]
	rest, paction, good, err := r.parseActionControl(args)
	if err != nil {
		return nil, false, err
	}
	if !good {
		return nil, false, r.gactUsage()
	}
	pp.Paction = paction
	if len(rest) == 0 {
		return nil, false, fmt.Errorf("%w: gact random with no probability prints an uninitialised tc_gact_p (W110)", errNotImplemented)
	}
	v, good := getU16(rest[0], 10)
	if !good {
		return nil, false, fmt.Errorf("%w: gact random probability %q prints an uninitialised tc_gact_p (W110)",
			errNotImplemented, rest[0])
	}
	pp.Pval = v
	if v > 10000 {
		r.errf("Illegal probability val  0x%x\n", v) // two spaces, and hex (W120)
		return rest, false, nil
	}
	return rest[1:], true, nil
}
