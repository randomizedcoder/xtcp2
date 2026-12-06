//go:build gobridge_write

package gobridge

// vniModify is vni_modify (bridge/vni.c:82-147), the vni add, del and delete
// writes. Until increment 28's encoder lands (28W) the tagged build refuses
// them by name too, echoing the word as typed.
func (r *runner) vniModify(word string, _ []string) error { return r.refuse("vni " + word)(nil) }
