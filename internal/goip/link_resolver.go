package goip

import (
	"errors"
	"syscall"

	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// linkResolver is ll_name_to_index: the ifindex for a name, 0 for none.
type linkResolver func(name string) (int32, error)

// linkResolver is ll_name_to_index (lib/ll_map.c:353-371): the cache, then
// ll_link_get, then the "ifN" spelling.
//
// The cache is the run's one ll_map, which ll_index_to_name reads too, so
// `ip link set la1 master bond0 type bond_slave …` costs one get per
// distinct name, `ip addr show master bond0` does not fetch bond0 again by
// index, and a batch's later lines send nothing for a name already seen.
//
// Any errno from the get is a miss, because ll_link_get returns 0 for every
// failure and suppresses the message. if_nametoindex, tried next in `ip`,
// is an ioctl on the same namespace's device table, so after a refused get
// it is skipped here. A failure that is not a kernel answer (a broken
// socket, a replay with no matching request) is returned.
func (c *runCtx) linkResolver(svc *service.Service) linkResolver {
	return newLinkNameResolver(svc, c.lltab)
}

// newLinkNameResolver is linkResolver over any table.
func newLinkNameResolver(svc *service.Service, tab *LLTab) linkResolver {
	return func(name string) (int32, error) {
		if idx := tab.NameToIndex(name); idx != 0 {
			return idx, nil
		}
		l, err := svc.LinkByName(name)
		var errno syscall.Errno
		switch {
		case err == nil:
			tab.Fill([]xtcpnl.LinkInfo{xtcpnl.LinkInfo(l)})
			return l.Index, nil
		case errors.As(err, &errno):
			return cint.Int(llIdxA2N(name)), nil
		default:
			return 0, err
		}
	}
}
