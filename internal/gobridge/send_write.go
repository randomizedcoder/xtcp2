//go:build gobridge_write

// gobridge_write builds gobridge's writes: link set and mst set (increment
// 26), the vlan writes (increment 27) and the vni writes (increment 28).
// Without the tag gobridge refuses every write (write_off.go), as it did
// before increment 26.

package gobridge

import (
	"errors"
	"fmt"
	"os"
)

// gobridge never applies a write (gobridge.md, increment 26: dry-run, as
// gotc's increment 17 and goip's decision 5). A replay source compares the
// request with bridge's, byte for byte, and answers with the kernel's
// recorded ack; on the kernel socket the request goes to the file
// GOBRIDGE_WRITE_OUT names, and without it gobridge refuses
// (ErrWriteNotApplied).
//
// This is the second copy of gotc's deliverWrite and writeOut (qwrite.go).
// Every gobridge write (link, mst, vlan, and later vni, fdb and mdb) shares
// this one; a third copy would be another binary's, and that one moves them
// to a shared package first.

// ErrWriteNotApplied is a write with no replay and no GOBRIDGE_WRITE_OUT.
var ErrWriteNotApplied = errors.New("gobridge never applies a write; set " + writeOutEnvCst +
	" to receive the request it would send")

// writeOutEnvCst names the file the requests of a run are written to, one
// after another.
const writeOutEnvCst = "GOBRIDGE_WRITE_OUT"

// writesBuilt is whether this build lays out link, mst and vlan writes.
const writesBuilt = true

// deliverWrite sends a built request, or reports the build's error: to a
// replay, which matches it with bridge's and answers with the kernel's
// recorded ack, or, on the kernel socket, to GOBRIDGE_WRITE_OUT. A NAK is
// rtnl_talk failing, and brlink_modify and mst_set return -1 for it (255,
// or "Command failed" in a batch).
func (r *runner) deliverWrite(req []byte, err error) error {
	if err != nil {
		return fmt.Errorf("%w: a request bridge would truncate or cannot be laid out: %w", errNotImplemented, err)
	}
	if _, live := r.src.(*LiveSource); live {
		return r.writeOut(req)
	}
	if _, ok, err := r.talkAnswer(req, nil); err != nil || !ok {
		if err != nil {
			return err
		}
		return retCode(-1)
	}
	return nil
}

// writeOut appends req to GOBRIDGE_WRITE_OUT, which a run's first write
// truncates.
func (r *runner) writeOut(req []byte) error {
	path, ok := os.LookupEnv(writeOutEnvCst)
	if !ok || path == "" {
		return ErrWriteNotApplied
	}
	flag := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if !r.wroteOut {
		flag |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flag, 0o600)
	if err != nil {
		return fmt.Errorf("gobridge: %s: %w", writeOutEnvCst, err)
	}
	_, werr := f.Write(req)
	if err := errors.Join(werr, f.Close()); err != nil {
		return fmt.Errorf("gobridge: %s: %w", writeOutEnvCst, err)
	}
	r.wroteOut = true
	return nil
}
