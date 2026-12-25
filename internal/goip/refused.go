package goip

import (
	"errors"
	"io"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/tnlsys"
)

// refusedError is a refusal Run prints in its own words. It is an
// ErrNotImplemented, so Probe classes it with an object's refusals.
type refusedError struct{ msg string }

func (e *refusedError) Error() string { return e.msg }
func (e *refusedError) Unwrap() error { return ErrNotImplemented }

// apply records what the option loop read.
func (c *runCtx) apply(o *options) {
	c.family = o.family
	c.json, c.brief, c.oneline = o.json, o.brief, o.oneline
	c.showStats, c.showDetails = o.showStats, o.showDetails
	c.flushLoops, c.haveFlushLoops = o.flushLoops, o.haveFlushLoops
	c.timestamp, c.timestampShort = o.timestamp, o.timestampShort
}

// resolveInvocation is the object args name, once the options in c are
// known to be ones goip serves for it. Run and Probe share it.
func resolveInvocation(c *runCtx, args []string) (object, error) {
	if msg := statsCountMsg(c.showStats); msg != "" && !wideStatsObject(args) {
		return object{}, &refusedError{msg}
	}
	if len(args) == 0 {
		return object{}, ErrNoObject
	}
	obj, err := lookupObject(args[0])
	if err != nil {
		return object{}, err
	}
	// ip renders -brief and -oneline for objects goip does not. Refusing by
	// name keeps a dropped flag from looking like a render divergence.
	if msg := familyMsg(c.family, &obj); msg != "" {
		return object{}, &refusedError{msg}
	}
	if msg := outputModeMsg(c, &obj); msg != "" {
		return object{}, &refusedError{msg}
	}
	return obj, nil
}

// errHelpShown is `ip help`'s exit(-1): the usage is already on stderr.
var errHelpShown = errors.New("usage")

// runHelp is do_help (ip/ip.c), which ignores its arguments.
func runHelp(c *runCtx, _ []string) error {
	if _, err := io.WriteString(c.errOut, usage); err != nil {
		return err
	}
	return errHelpShown
}

// Probe runs args as Run does, against a source that holds nothing, and
// returns the error Run would report. ErrNotImplemented means goip refuses
// the form; ErrNoReplay means it got as far as asking for a reply.
//
// It opens no socket and prints nothing. A refusal goip makes only after
// reading a reply is not seen. Forms that read a file or /proc (maddress
// show, netns list) still do.
func Probe(args []string) error {
	o, rest, err := parseOptions(args)
	if err != nil {
		return err
	}
	if o.help {
		return nil
	}
	c := newRunCtx(strings.NewReader(""), io.Discard, io.Discard)
	c.apply(&o)
	obj, err := resolveInvocation(c, rest)
	if err != nil {
		return err
	}
	c.src, c.sys = &ReplaySource{}, &tnlsys.Snapshot{}
	return obj.run(c, rest[1:])
}
