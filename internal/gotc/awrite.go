//go:build gotc_write

package gotc

import (
	"errors"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/m_action.c's write verbs at iproute2 v7.2.0: tc_action_modify (add,
// change, replace), tc_action_gd(RTM_DELACTION) (delete) and
// tc_act_list_or_flush(RTM_DELACTION) (flush). Dry-run, as the qdisc and
// filter writes (qwrite.go, fwrite.go): a replay matches each request with
// tc's, and the kernel socket writes it to GOTC_WRITE_OUT.

// actionModify is tc_action_modify(RTM_NEWACTION, flags): args starts at
// the verb, which it skips; parse_action fills TCA_ACT_TAB, whose length
// tc_action_modify sets itself after, so a table parse_action leaves open
// (a new command before any action, W177) is sent closed. rest is what
// parse_action left: the first flowid, classid or new command, which
// do_action then reads as a command (W176).
func (r *runner) actionModify(flags int, args []string) (rest []string, err error) {
	m := &fmod{standalone: true}
	m.ops.hdr, m.ops.errf = tcaReqHdr, r.errf
	rest, ok, err := r.parseAction(m, args[1:], xtcpnl.TcaRootTab)
	if err != nil {
		return nil, err
	}
	if !ok {
		r.errf("Illegal \"action\"\n")
		return nil, retCode(-1)
	}
	req, berr := xtcpnl.BuildTcActionWriteRequest(unix.RTM_NEWACTION, uint16(flags|unix.NLM_F_ACK), r.nextSeq(),
		func(ab *xtcpnl.AttrBuilder) error { return m.ops.replay(ab) })
	if err := r.actTalk(req, berr); err != nil {
		var rc retCode
		if errors.As(err, &rc) {
			r.errf("We have an error talking to the kernel\n")
			return nil, retCode(-1)
		}
		return nil, err
	}
	return rest, nil
}

// actionDelete is do_action's delete arm, then tc_action_gd(RTM_DELACTION):
// the get's words (actGDRefs: `index 0` sends no INDEX, W178, and there is
// no 32-action bound, W179). A failed talk returns 1 with argv as it was
// after "delete", so do_action reads the next word, usually "action", as a
// command (W187).
func (r *runner) actionDelete(args []string) (rest []string, err error) {
	args = args[1:]
	acts, ret, err := r.actGDRefs(args, "delete")
	if err != nil {
		return nil, err
	}
	if ret < 0 {
		return nil, retCode(-1)
	}
	req, berr := xtcpnl.BuildTcActionWriteRequest(unix.RTM_DELACTION, unix.NLM_F_ACK, r.nextSeq(),
		func(ab *xtcpnl.AttrBuilder) error { return xtcpnl.PutTcActDeleteTab(ab, acts) })
	if err := r.actTalk(req, berr); err != nil {
		var rc retCode
		if errors.As(err, &rc) {
			r.errf("We have an error talking to the kernel\n")
			return args, nil
		}
		return nil, err
	}
	return nil, nil
}

// actionFlush is do_action's flush arm, then
// tc_act_list_or_flush(RTM_DELACTION): two words or fewer is act_usage;
// the word after "flush" is skipped whatever it is (W181); a kind tc does
// not link is "bad action" and rc 0 with nothing sent (W182); since is sent
// as TIME_DELTA, which the kernel's flush ignores (W180). A failed talk is
// "We have an error flushing" and 1.
func (r *runner) actionFlush(args []string) error {
	if len(args) <= 2 {
		return r.actUsage()
	}
	k, since, ok, err := r.actListArgs(args[2:])
	if err != nil || !ok {
		return err
	}
	req, berr := xtcpnl.BuildTcActionWriteRequest(unix.RTM_DELACTION, unix.NLM_F_ROOT|unix.NLM_F_ACK, r.nextSeq(),
		func(ab *xtcpnl.AttrBuilder) error { return xtcpnl.PutTcActFlushAttrs(ab, k, r.brief > 0, since) })
	if err := r.actTalk(req, berr); err != nil {
		var rc retCode
		if errors.As(err, &rc) {
			r.errf("We have an error flushing\n")
			return retCode(1)
		}
		return err
	}
	return nil
}

// actTalk delivers an action write as sendWrite does a filter's; a kernel
// error is retCode(2), rtnl_talk's < 0, which each verb words its own way.
func (r *runner) actTalk(req []byte, berr error) error { return r.deliverWrite(req, berr) }
