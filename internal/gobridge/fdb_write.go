//go:build gobridge_write

package gobridge

// The fdb writes at iproute2 v7.2.0 (bridge/fdb.c): fdb add, append, replace
// (RTM_NEWNEIGH) and del (RTM_DELNEIGH), all fdb_modify (451-627), and fdb
// flush (RTM_DELNEIGH with NLM_F_BULK), fdb_flush (747-944). The leads are
// in upstream/iproute2-bridge-write.md, increment 29.
//
// Increment 29X: still refused by name in the tagged build too, until 29W
// lays the requests out.

// fdbModify is fdb_modify: add, append, replace and delete, echoing the
// word as typed.
func (r *runner) fdbModify(word string, _ []string) error { return r.refuse("fdb " + word)(nil) }

// fdbFlush is fdb_flush.
func (r *runner) fdbFlush([]string) error { return r.refuse("fdb flush")(nil) }
