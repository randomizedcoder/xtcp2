package daemon

import (
	"errors"
	"fmt"
	"os/user"
	"strconv"
)

// errNoPeerCred is what a platform without peer credentials gets: the
// daemon refuses every caller rather than serve unattributed.
var errNoPeerCred = errors.New("peer credentials: not supported on this platform")

// AccessPolicy is who may fetch: root always, every uid listed, and every
// member of every group listed. Groups are named, not numbered, so the
// command line and the launchd plist carry no gid that differs between
// hosts; the names are resolved once, at startup, when a typo should fail.
type AccessPolicy struct {
	UIDs   []int
	Groups []string

	// AllowRoot is the uid 0 rule. It exists so a test running as root can
	// exercise the refusal path; production leaves it true.
	AllowRoot bool

	gids       map[int]bool
	primaryGID int // the first group: the one that owns the socket
}

// NewAccessPolicy resolves the group names.
func NewAccessPolicy(groups []string, uids []int) (*AccessPolicy, error) {
	p := &AccessPolicy{UIDs: uids, Groups: groups, AllowRoot: true, gids: map[int]bool{}}
	for i, g := range groups {
		grp, err := user.LookupGroup(g)
		if err != nil {
			return nil, fmt.Errorf("access group %q: %w", g, err)
		}
		gid, err := strconv.Atoi(grp.Gid)
		if err != nil {
			return nil, fmt.Errorf("access group %q: gid %q: %w", g, grp.Gid, err)
		}
		p.gids[gid] = true
		if i == 0 {
			p.primaryGID = gid
		}
	}
	return p, nil
}

// PrimaryGroupGID is the gid of the first group, which is also the group
// that owns the socket. Zero when no group is configured.
func (p *AccessPolicy) PrimaryGroupGID() int { return p.primaryGID }

// PeerCred is the caller's identity as the kernel reports it at connect
// time: the uid and every group it belongs to (the primary gid included),
// and the pid for the audit log.
type PeerCred struct {
	PID    int
	UID    int
	GID    int
	Groups []int
}

// Allowed reports whether the credential passes the policy.
func (p *AccessPolicy) Allowed(c PeerCred) bool {
	if p.AllowRoot && c.UID == 0 {
		return true
	}
	for _, uid := range p.UIDs {
		if c.UID == uid {
			return true
		}
	}
	if p.gids[c.GID] {
		return true
	}
	for _, gid := range c.Groups {
		if p.gids[gid] {
			return true
		}
	}
	return false
}
