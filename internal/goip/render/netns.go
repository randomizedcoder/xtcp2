package render

import "strconv"

// NetnsView is one `ip netns list` entry (netns_list, ip/ipnetns.c); ID is
// nil for a namespace this one has given no nsid.
type NetnsView struct {
	Name string `json:"name"`
	ID   *int32 `json:"id,omitempty"`
}

// Text is the entry's line.
func (v *NetnsView) Text() string {
	if v.ID == nil {
		return v.Name + "\n"
	}
	return v.Name + " (id: " + strconv.FormatInt(int64(*v.ID), 10) + ")\n"
}
