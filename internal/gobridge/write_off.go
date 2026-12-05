//go:build !gobridge_write

package gobridge

// Without gobridge_write gobridge cannot lay out a write: link set and mst
// set are refused by name, as every other bridge write is (send_write.go is
// the tagged build's).

// writesBuilt is whether this build lays out link and mst writes.
const writesBuilt = false
