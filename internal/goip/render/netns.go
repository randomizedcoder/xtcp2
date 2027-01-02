package render

import "strconv"

// NetnsView is one `ip netns list` entry (netns_list, ip/ipnetns.c); ID is
// nil for a namespace this one has given no nsid.
type NetnsView struct {
	Name string `json:"name"`
	ID   *int32 `json:"id,omitempty"`
	// Cookie is nil where the kernel has no NS_GET_ID (before Linux 6.18).
	Cookie *uint64 `json:"cookie,omitempty"`
	// Details is -d, under which the line has the cookie; -j always does.
	Details bool `json:"-"`
}

// Text is the entry's line.
func (v *NetnsView) Text() string {
	s := v.Name
	if v.ID != nil {
		s += " (id: " + strconv.FormatInt(int64(*v.ID), 10) + ")"
	}
	if v.Details && v.Cookie != nil {
		s += " (cookie: " + strconv.FormatUint(*v.Cookie, 10) + ")"
	}
	return s + "\n"
}

// NetnsCookieView is `ip netns cookie` (netns_cookie, ip/ipnetns.c).
type NetnsCookieView struct {
	Cookie uint64 `json:"cookie"`
}

// Text is the cookie's line.
func (v *NetnsCookieView) Text() string {
	return strconv.FormatUint(v.Cookie, 10) + "\n"
}
