//go:build !gobridge_write

package gobridge

// Without gobridge_write gobridge cannot lay out a write: link set and mst
// set are refused by name, as every other bridge write is (send_write.go is
// the tagged build's).

// linkWrite refuses do_link's set and change.
func (r *runner) linkWrite([]string) error { return r.refuse("link set")(nil) }

// mstWrite refuses do_mst's set.
func (r *runner) mstWrite([]string) error { return r.refuse("mst set")(nil) }

// writesBuilt is whether this build lays out link and mst writes.
const writesBuilt = false
