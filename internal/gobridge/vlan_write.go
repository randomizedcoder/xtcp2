//go:build gobridge_write

package gobridge

// The vlan writes (increment 27): vlan add and del (vlan_modify, vlan.c:156-264),
// vlan set (vlan_option_set, 266-401) and vlan global set
// (vlan_global_option_set, 403-575). Until their encoders land (27P, 27W)
// the tagged build refuses them by name, as write_off.go does.

// vlanModify is vlan_modify's add and delete.
func (r *runner) vlanModify(word string, _ []string) error { return r.refuse("vlan " + word)(nil) }

// vlanSet is vlan_option_set.
func (r *runner) vlanSet([]string) error { return r.refuse("vlan set")(nil) }

// vlanGlobalSet is vlan_global_option_set.
func (r *runner) vlanGlobalSet([]string) error { return r.refuse("vlan global set")(nil) }
