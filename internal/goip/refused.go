package goip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/cmdbatch"
	"github.com/randomizedcoder/xtcp2/internal/goip/render"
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
	c.numeric, c.pretty = render.Numeric(o.numeric), o.pretty
	c.units = render.Units{Human: o.human, IEC: o.iec}
	c.lltab.numeric, c.lltab.units = c.numeric, c.units
}

// resolveInvocation is the object args name, once the options in c are
// known to be ones goip serves for it. Run and Probe share it.
func resolveInvocation(c *runCtx, args []string) (object, error) {
	if len(args) == 0 {
		return object{}, ErrNoObject
	}
	obj, err := lookupObject(args[0])
	if err != nil {
		return object{}, err
	}
	if msg := familyMsg(c.family, &obj); msg != "" {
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

// Probe runs args against an empty replay source. ErrNotImplemented means
// goip refuses the form. ErrNoReplay means it asked for a reply, so the
// probe cannot see any refusal that depends on the reply.
//
// For showdump, Probe supplies a valid dump header with no records.
// Probe opens no socket and discards output, ignoring GOIP_WRITE_OUT.
// Forms that read a file or /proc (maddress show, netns list) still do.
func Probe(args []string) error {
	o, rest, err := parseOptions(args)
	if err != nil {
		return err
	}
	if o.help {
		return nil
	}
	c := newRunCtx(nil, io.Discard, io.Discard)
	c.apply(&o)
	if o.batchFile != "" {
		if rc := c.batchLines(&o, cmdbatch.NewReader(strings.NewReader(""))); rc != ExitOK {
			return fmt.Errorf("goip: an empty batch: status %d", rc)
		}
		return nil
	}
	obj, err := resolveInvocation(c, rest)
	if err != nil {
		return err
	}
	c.in = probeInput(obj, rest[1:])
	c.offline = true
	c.capture = io.Discard
	c.src, c.sys = &ReplaySource{}, &tnlsys.Snapshot{}
	return obj.run(c, rest[1:])
}

// probeInput supplies an empty dump for showdump and empty stdin otherwise.
func probeInput(obj object, args []string) io.Reader {
	if len(args) == 0 {
		return bytes.NewReader(nil)
	}
	v, ok := resolveVerb(obj.verbs, args[0])
	if !ok || v.name != showdumpVerb.name {
		return bytes.NewReader(nil)
	}
	switch obj.name {
	case addressObjectCst:
		return bytes.NewReader(binary.NativeEndian.AppendUint32(nil, addrDumpMagicCst))
	case objRouteCst:
		return bytes.NewReader(binary.NativeEndian.AppendUint32(nil, routeDumpMagicCst))
	}
	return bytes.NewReader(nil)
}
