//go:build !gobridge_write

package gobridge

// Without gobridge_write gobridge cannot lay out a write: link set, mst set,
// the vlan writes, the vni writes and the fdb writes are refused by name, as
// every other bridge write is (send_write.go is the tagged build's).

// linkWrite refuses do_link's set and change.
func (r *runner) linkWrite([]string) error { return r.refuse("link set")(nil) }

// mstWrite refuses do_mst's set.
func (r *runner) mstWrite([]string) error { return r.refuse("mst set")(nil) }

// vlanModify refuses vlan_modify's add and delete, echoing the word as
// typed ("vlan a" for a prefix), as before increment 27.
func (r *runner) vlanModify(word string, _ []string) error { return r.refuse("vlan " + word)(nil) }

// vlanSet refuses vlan_option_set.
func (r *runner) vlanSet([]string) error { return r.refuse("vlan set")(nil) }

// vlanGlobalSet refuses vlan_global_option_set.
func (r *runner) vlanGlobalSet([]string) error { return r.refuse("vlan global set")(nil) }

// vniModify refuses vni_modify's add, del and delete, echoing the word as
// typed, as before increment 28.
func (r *runner) vniModify(word string, _ []string) error { return r.refuse("vni " + word)(nil) }

// fdbModify refuses fdb_modify's add, append, replace and delete, echoing
// the word as typed ("fdb a" for a prefix), as before increment 29.
func (r *runner) fdbModify(word string, _ []string) error { return r.refuse("fdb " + word)(nil) }

// fdbFlush refuses fdb_flush.
func (r *runner) fdbFlush([]string) error { return r.refuse("fdb flush")(nil) }

// writesBuilt is whether this build lays out link, mst, vlan, vni and fdb
// writes.
const writesBuilt = false
