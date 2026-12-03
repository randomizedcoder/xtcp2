//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/tc_filter.c tc_filter_modify at iproute2 v7.2.0: `tc filter add`,
// change, replace and delete, and `tc chain add` and delete, which go
// through it too; the kinds' parse_fopt are fw_*.go, and the action frame
// with gact is act_parse.go. Dry-run, as the qdisc writes (qwrite.go).

// maxMsg is MAX_MSG (tc/tc_util.h:5), the maxlen most parse_fopt and
// parse_action pass to addattr_l.
const maxMsg = xtcpnl.TcFilterWriteBufCst

// fwBound is the 4096 maxlen fw, route and flow pass to addattr_l and
// addattr_nest instead of MAX_MSG (W97).
const fwBound = 4096

// tcReqHdr is sizeof(struct nlmsghdr) + sizeof(struct tcmsg): what
// addattr_l's maxlen counts before the attributes.
const tcReqHdr = xtcpnl.NlMsgHdrSizeCst + xtcpnl.TcMsgSizeCst

// tcaReqHdr is sizeof(struct nlmsghdr) + sizeof(struct tcamsg): what it
// counts in a `tc actions` request.
const tcaReqHdr = xtcpnl.NlMsgHdrSizeCst + xtcpnl.TcaMsgSizeCst

// ethPAllBE is htons(ETH_P_ALL), the protocol an add or replace sends when
// none is given.
var ethPAllBE = bits.ReverseBytes16(unix.ETH_P_ALL)

// errAddattrBound is an addattr_l past its maxlen found only at replay,
// where fops' running length (tracked as each call is recorded, which
// prints tc's message and drops the attribute, W97, W248, W293, W307) and
// the request disagree; gotc refuses it rather than send what tc would not.
var errAddattrBound = errors.New("addattr_l exceeded its bound")

// errAddrawBound is errAddattrBound for addraw_l (W151).
var errAddrawBound = errors.New("addraw_l exceeded its bound")

// filterWrite is do_filter's write verbs.
func (r *runner) filterWrite(verb string, args []string) error {
	switch {
	case matches(verb, "add"):
		return r.filterModify(unix.RTM_NEWTFILTER, unix.NLM_F_EXCL|unix.NLM_F_CREATE, args)
	case matches(verb, "change"):
		return r.filterModify(unix.RTM_NEWTFILTER, 0, args)
	case matches(verb, "replace"):
		return r.filterModify(unix.RTM_NEWTFILTER, unix.NLM_F_CREATE, args) // no NLM_F_REPLACE
	}
	return r.filterModify(unix.RTM_DELTFILTER, 0, args)
}

// chainWrite is do_chain's write verbs.
func (r *runner) chainWrite(verb string, args []string) error {
	if matches(verb, "add") {
		return r.filterModify(unix.RTM_NEWCHAIN, unix.NLM_F_EXCL|unix.NLM_F_CREATE, args)
	}
	return r.filterModify(unix.RTM_DELCHAIN, 0, args)
}

// fmod is what tc_filter_modify gathers: the request, and what its loop
// read that the kind's parse_fopt needs.
type fmod struct {
	w      xtcpnl.TcWrite
	a      filterArgs
	kind   string // k: the kind word's first 15 bytes
	named  bool   // a kind word was given (q != NULL)
	rest   []string
	ops    fops
	handle string // fhandle; "" with hasHandle false is NULL
	// standalone is a `tc actions` request, which parse_action writes into
	// with no filter around it.
	standalone bool
}

// filterModify is tc_filter_modify.
func (r *runner) filterModify(cmd uint16, flags int, args []string) error {
	m := &fmod{w: xtcpnl.TcWrite{MsgType: cmd, Flags: uint16(flags | unix.NLM_F_ACK)}}
	protocol := uint16(0)
	if cmd == unix.RTM_NEWTFILTER && flags&unix.NLM_F_CREATE != 0 {
		protocol = ethPAllBE
	}
	done, err := r.filterModifyArgs(m, args)
	if err != nil || done {
		return err
	}
	if m.a.protoSet {
		protocol = m.a.protocol
	}
	m.handle = m.a.handle
	m.w.Parent = m.a.parent
	// tcm_info = TC_H_MAKE(prio << 16, protocol): protocol is the htons'd
	// value, so its bytes are the ethertype's big-endian ones.
	m.w.Info = m.a.prio<<16 | uint32(protocol)
	m.w.Chain, m.w.ChainSet = m.a.chain, m.a.chainSet
	m.w.Kind = m.kind
	if m.a.dev != "" {
		i, err := r.devIndex(m.a.dev)
		if err != nil {
			return err
		}
		m.w.Ifindex = cint.Int(i)
	} else {
		if err := r.initMap(); err != nil {
			return err
		}
		if m.a.blockIndex != 0 {
			m.w.Ifindex = cint.Int(xtcpnl.TcmIfindexMagicBlock)
			m.w.Parent = m.a.blockIndex // tcm_block_index aliases tcm_parent (W67)
		}
	}
	if m.named {
		m.ops.errf = r.errf
		m.ops.n = filterFrameLen(&m.w)
		if err := r.parseFoptWrite(m); err != nil {
			return err
		}
	} else if m.a.hasHandle {
		r.errf("Must specify filter type when using \"handle\"\n")
		return retCode(-1)
	}
	// With no kind the loop only ends at the last word, so tc's
	// "Garbage instead of arguments" never prints (W69).
	m.w.Opts = m.ops.replay
	err = r.sendWrite(&m.w)
	var rc retCode
	if errors.As(err, &rc) && rc == 2 {
		r.errf("We have an error talking to the kernel\n") // rtnl_talk's < 0
	}
	return err
}

// filterModifyArgs is tc_filter_modify's loop: filter.go's shared words in
// tc_filter_get's form, then estimator and help; the first other word is
// the kind, which ends it. done is help's return 0.
func (r *runner) filterModifyArgs(m *fmod, args []string) (done bool, err error) {
	for len(args) > 0 {
		rest, handled, err := r.filterWord(&m.a, args, true)
		switch {
		case err != nil:
			return false, err
		case handled:
			args = rest
			continue
		case matches(args[0], wordEstimator):
			at, err := r.parseEstimator(args, &m.w.Est)
			if err != nil {
				return false, err
			}
			args = at[1:]
			continue
		case matches(args[0], helpWord):
			r.filterUsage()
			return true, nil
		}
		m.kind, m.named, m.rest = truncKind(args[0]), true, args[1:]
		return false, nil
	}
	return false, nil
}

// foptParser is a filter_util's parse_fopt: it reads m.rest, may set
// m.w.Handle from m.handle, and records its attributes in m.ops. It
// returns errKindParse for the parser's -1 (tc_filter_modify's return 1),
// or an exitCode for invarg and the like.
type foptParser func(r *runner, m *fmod) error

// foptParsers are the parse_fopts gotc clones: increment 20's kinds,
// increment 21's basic and cgroup with their ematch trees, and increment
// 24's flower, which `tc chain add ... flower` templates reach too.
var foptParsers = map[string]foptParser{
	xtcpnl.TcFKindBasic:    parseBasicFopt,
	xtcpnl.TcFKindCgroup:   parseCgroupFopt,
	xtcpnl.TcFKindU32:      parseU32Fopt,
	xtcpnl.TcFKindFw:       parseFwFopt,
	xtcpnl.TcFKindRoute:    parseRouteFopt,
	xtcpnl.TcFKindFlow:     parseFlowFopt,
	xtcpnl.TcFKindMatchall: parseMatchallFopt,
	xtcpnl.TcFKindBpf:      parseBpfFopt,
	xtcpnl.TcFKindFlower:   parseFlowerFopt,
}

// parseFoptWrite is q->parse_fopt(q, fhandle, argc, argv, &req.n): a kind
// tc links that gotc does not parse yet is refused by name; one tc does
// not link is get_filter_kind's stub, parse_nofopt.
func (r *runner) parseFoptWrite(m *fmod) error {
	p, ok := foptParsers[m.kind]
	if !ok {
		if tcBuiltinFilters[m.kind] {
			return fmt.Errorf("%w: tc filter write of kind %s", errNotImplemented, m.kind)
		}
		return r.parseNofopt(m)
	}
	if err := p(r, m); err != nil {
		if errors.Is(err, errKindParse) {
			return retCode(1)
		}
		return err
	}
	return nil
}

// parseNofopt is tc.c parse_nofopt, the stub's parser: no options, and a
// handle as get_u32 base 16.
func (r *runner) parseNofopt(m *fmod) error {
	if len(m.rest) > 0 {
		r.errf("Unknown filter \"%s\", hence option \"%s\" is unparsable\n", m.kind, m.rest[0])
		return retCode(1)
	}
	if m.a.hasHandle {
		h, ok := getU32(m.handle, 16)
		if !ok {
			r.errf("Unparsable filter ID \"%s\"\n", m.handle)
			return retCode(1)
		}
		m.w.Handle = h
	}
	return nil
}

// fopKind is what one recorded addattr call does.
type fopKind uint8

const (
	fopPut   fopKind = iota // addattr_l
	fopBegin                // addattr_nest
	fopEnd                  // addattr_nest_end of the nest at begin
	fopRaw                  // addraw_l: the bytes, no attribute header
)

// fop is one addattr call, with its maxlen.
type fop struct {
	kind   fopKind
	t      uint16
	b      []byte
	maxlen int
	begin  int // fopEnd: the index of its fopBegin
	// failed is a fopBegin past its maxlen: addattr_nest's addattr_l
	// printed its error and wrote no header, and the nest it returns is the
	// tail, which its end patches (W293).
	failed bool
}

// fops records a parse_fopt's addattr calls in the order it makes them,
// replayed into the request after TCA_CHAIN and TCA_KIND. A nest never
// ended keeps addattr_nest's rta_len of 4, as tc leaves it.
//
// n is the attributes' length so far, as tc's nlmsg_len less hdr: each
// call is held to its maxlen when it is recorded, as tc's addattr_l is
// when it is made, so a call past it prints tc's "addattr_l ERROR" at that
// point and is dropped, and tc's ignored -1 is copied (W97, W248, W307).
type fops struct {
	ops []fop
	// hdr is what addattr_l's maxlen counts before the attributes: 0 is a
	// filter's nlmsghdr and tcmsg (tcReqHdr), and a standalone action's is
	// nlmsghdr and tcamsg (tcaReqHdr).
	hdr int
	n   int
	// errf prints a bound's message; nil prints nothing.
	errf func(format string, a ...any)
}

// reqHdr is f.hdr, or tcReqHdr when unset.
func (f *fops) reqHdr() int {
	if f.hdr == 0 {
		return tcReqHdr
	}
	return f.hdr
}

// fits is addattr_l's test for an attribute of alen payload bytes:
// NLMSG_ALIGN(nlmsg_len) + RTA_ALIGN(RTA_LENGTH(alen)) > maxlen fails,
// after "addattr_l ERROR: message exceeded bound of maxlen".
func (f *fops) fits(maxlen, alen int) bool {
	l := xtcpnl.RTAttrSizeCst + alen
	if f.reqHdr()+f.n+l+xtcpnl.FourByteAlignPadding(l) > maxlen {
		if f.errf != nil {
			f.errf("addattr_l ERROR: message exceeded bound of %d\n", maxlen)
		}
		return false
	}
	f.n += l + xtcpnl.FourByteAlignPadding(l)
	return true
}

// put is addattr_l(n, maxlen, t, b, len(b)).
func (f *fops) put(maxlen int, t uint16, b []byte) {
	if f.fits(maxlen, len(b)) {
		f.ops = append(f.ops, fop{kind: fopPut, t: t, b: b, maxlen: maxlen})
	}
}

// u32 is addattr32, or addattr_l of four bytes.
func (f *fops) u32(maxlen int, t uint16, v uint32) {
	f.put(maxlen, t, binary.LittleEndian.AppendUint32(nil, v))
}

// str is addattr_l of a string and its NUL.
func (f *fops) str(maxlen int, t uint16, s string) {
	f.put(maxlen, t, append([]byte(s), 0))
}

// raw is addraw_l(n, maxlen, b, len(b)): NLMSG_ALIGN(nlmsg_len) +
// NLMSG_ALIGN(len) past maxlen fails, after "addraw_l ERROR: message
// exceeded bound of maxlen".
func (f *fops) raw(maxlen int, b []byte) {
	l := len(b) + xtcpnl.FourByteAlignPadding(len(b))
	if f.reqHdr()+f.n+l > maxlen {
		if f.errf != nil {
			f.errf("addraw_l ERROR: message exceeded bound of %d\n", maxlen)
		}
		return
	}
	f.n += l
	f.ops = append(f.ops, fop{kind: fopRaw, b: b, maxlen: maxlen})
}

// begin is addattr_nest; end takes what it returns.
func (f *fops) begin(maxlen int, t uint16) int {
	ok := f.fits(maxlen, 0)
	f.ops = append(f.ops, fop{kind: fopBegin, t: t, maxlen: maxlen, failed: !ok})
	return len(f.ops) - 1
}

// end is addattr_nest_end of the nest begin opened.
func (f *fops) end(begin int) {
	f.ops = append(f.ops, fop{kind: fopEnd, begin: begin})
}

// replay writes the recorded calls into ab, which already holds what came
// before them; an addattr past its maxlen here is errAddattrBound, which
// only a running length that disagrees with the request can give.
func (f *fops) replay(ab *xtcpnl.AttrBuilder) error {
	marks := make(map[int]xtcpnl.NestMark)
	for i, o := range f.ops {
		switch o.kind {
		case fopEnd:
			err := ab.EndNest(marks[o.begin])
			if f.ops[o.begin].failed && errors.Is(err, xtcpnl.ErrNestNotOpen) {
				continue // nothing was written at the tail: tc's write lands past nlmsg_len
			}
			if err != nil {
				return err
			}
			continue
		case fopRaw:
			// addraw_l's own test and message: NLMSG_ALIGN(len) past maxlen.
			if f.reqHdr()+ab.Len()+len(o.b)+xtcpnl.FourByteAlignPadding(len(o.b)) > o.maxlen {
				return fmt.Errorf("%w of %d", errAddrawBound, o.maxlen)
			}
			if err := ab.PutRaw(o.b); err != nil {
				return err
			}
			continue
		case fopBegin:
			if o.failed {
				marks[i] = ab.Mark()
				continue
			}
		case fopPut:
		}
		alen := xtcpnl.RTAttrSizeCst + len(o.b)
		if f.reqHdr()+ab.Len()+alen+xtcpnl.FourByteAlignPadding(alen) > o.maxlen {
			return fmt.Errorf("%w of %d", errAddattrBound, o.maxlen)
		}
		if o.kind == fopBegin {
			mk, err := ab.BeginNest(o.t)
			if err != nil {
				return err
			}
			marks[i] = mk
			continue
		}
		if err := ab.PutBytes(o.t, o.b); err != nil {
			return err
		}
	}
	return nil
}

// filterFrameLen is what tc_filter_modify adds before parse_fopt: TCA_CHAIN
// when a chain was given and TCA_KIND when the kind word was not empty, as
// putFilterFrame lays them out.
func filterFrameLen(w *xtcpnl.TcWrite) int {
	n := 0
	if w.ChainSet {
		n += xtcpnl.RTAttrSizeCst + 4
	}
	if w.Kind != "" {
		l := xtcpnl.RTAttrSizeCst + len(w.Kind) + 1
		n += l + xtcpnl.FourByteAlignPadding(l)
	}
	return n
}
