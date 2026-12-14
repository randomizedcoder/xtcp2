package xtcp

import (
	"cmp"
	"log"
	"math"
	"slices"
)

// The caps on what a tenant can cost the collector: -maxDumpBytes and
// -maxRecordsPerNetns bound one namespace's dump per poll, -maxNetns bounds
// the namespaces tracked. Each drop is counted, so a namespace past a cap
// costs a metric rather than the collector's CPU or memory. 0 turns a cap off.

// Label names of the cap metrics.
const (
	promLabelReasonCst = "reason"
	promLabelLevelCst  = "level"
)

// Reasons for xtcp_dump_dropped_total.
const (
	dumpDropBytesCst   = "bytes"
	dumpDropRecordsCst = "records"
)

// Reasons for xtcp_netns_dropped_total.
const (
	netnsDropMaxNetnsCst   = "max_netns"
	netnsDropOwnerQuotaCst = "owner_quota"
	netnsDropAddRateCst    = "add_rate"
)

// dumpTruncated counts a dump cut short by the cap named by reason, and logs
// it. Callers make it once per dump, so it is at most one line per
// namespace per poll.
func (x *XTCP) dumpTruncated(reason string, fd int, limit uint64) {
	if x.pDumpDropped != nil {
		x.pDumpDropped.WithLabelValues(reason).Inc()
	}
	inode, _ := x.fdToNsMap.Load(fd)
	log.Printf("dump truncated: fd:%d inode:%v cap:%s=%d; the rest of this poll's dump is dropped", fd, inode, reason, limit)
}

// sortByQueue orders candidates by their place in the waiting queue, then
// pid and inode. One not yet queued arrived this reconcile: behind every
// waiting one.
func sortByQueue(candidates []nsIdentity, waiting map[uint64]uint64) {
	place := func(inode uint64) uint64 {
		if s, ok := waiting[inode]; ok {
			return s
		}
		return math.MaxUint64
	}
	slices.SortFunc(candidates, func(a, b nsIdentity) int {
		return cmp.Or(cmp.Compare(place(a.inode), place(b.inode)),
			cmp.Compare(a.pid, b.pid), cmp.Compare(a.inode, b.inode))
	})
}

// noProcessOwnerCst is the -maxNetnsPerOwner owner of every namespace that
// has neither a process nor a bind mount. Not a cgroup path, so it cannot
// collide with a real owner.
const noProcessOwnerCst = "(no process)"

// quotaOwner returns the owner id counts against for -maxNetnsPerOwner, or
// exempt when it counts against none:
//
//   - a namespace with a process: that process's owner (id.owner);
//   - a bind-mounted namespace with no process: exempt. Only the host can
//     create those mounts;
//   - a namespace listns reported with neither (held by an open fd, or a
//     mount outside the directories scanned): noProcessOwnerCst. A tenant
//     with a user namespace can create these without limit, so together
//     they get one owner's share.
//
// Without a listns id (the /proc scan) a pid-less namespace always came from
// a bind mount.
func quotaOwner(id nsIdentity) (owner string, exempt bool) {
	switch {
	case id.pid > 0:
		return id.owner, false
	case id.nsID != 0 && id.path == "":
		return noProcessOwnerCst, false
	default:
		return "", true
	}
}

// admitLimits are the admission caps; 0 turns one off.
type admitLimits struct {
	maxNetns    uint32 // -maxNetns: tracked namespaces
	maxPerOwner uint32 // -maxNetnsPerOwner: tracked namespaces per owner
	maxAdds     uint32 // -maxNetnsAddsPerReconcile: adds per reconcile
	self        uint64 // xtcp2's own namespace, always admitted
}

func (l admitLimits) any() bool { return l.maxNetns != 0 || l.maxPerOwner != 0 || l.maxAdds != 0 }

// admitDrops counts the candidates each cap left out.
type admitDrops struct {
	maxNetns, ownerQuota, addRate int
}

func (d admitDrops) total() int { return d.maxNetns + d.ownerQuota + d.addRate }

// admitNamespaces applies the admission caps to the live, untracked
// candidates, given tracked namespaces already holding slots and owners,
// the tracked count per owner (updated in place; nil when the owner quota
// is off). A tracked namespace keeps its slot until it dies: evicting by
// any key a tenant can influence (a pid wraps; a namespace's scanned pid
// changes) would let it push monitored workloads out. Waiting candidates
// are considered in the order reconcile first saw them (waiting,
// maintained by queueWaiting), then by pid and inode, and xtcp2's own
// namespace always gets in. A candidate is left out by -maxNetns when
// every slot is taken, by the add rate once this reconcile has added
// maxAdds, and by the owner quota when its owner has maxPerOwner tracked.
// Bind-mounted namespaces with no process have no owner and are exempt from
// the quota: tenants can't create host bind mounts. A namespace with neither
// a process nor a bind mount (held by an open fd, which a tenant can
// arrange) is charged to one shared owner, noProcessOwnerCst (quotaOwner).
// It returns the candidates to add and what each cap left out.
//
// The owner is nsdiscover.Resolver.Owner: the cgroup path cut at the
// runtime's container component.
func admitNamespaces(candidates []nsIdentity, tracked int, owners map[string]int, lim admitLimits, waiting map[uint64]uint64) (admit []nsIdentity, drops admitDrops) {
	if !lim.any() {
		return candidates, drops
	}
	sortByQueue(candidates, waiting)
	admit = candidates[:0:0]
	adds := 0
	for _, id := range candidates {
		if id.inode == lim.self {
			admit = append(admit, id)
			tracked++
			adds++
			continue
		}
		owner, exempt := quotaOwner(id)
		switch {
		case lim.maxNetns != 0 && tracked >= int(lim.maxNetns):
			drops.maxNetns++
		case lim.maxAdds != 0 && adds >= int(lim.maxAdds):
			drops.addRate++
		case lim.maxPerOwner != 0 && !exempt && owners[owner] >= int(lim.maxPerOwner):
			drops.ownerQuota++
		default:
			admit = append(admit, id)
			tracked++
			adds++
			if lim.maxPerOwner != 0 && !exempt {
				owners[owner]++
			}
		}
	}
	return admit, drops
}

// queueWaiting updates the -maxNetns queue after a reconcile: a candidate
// left out keeps its place, or joins at the back with the next sequence;
// one admitted or gone leaves the queue. Candidates first seen in the same
// reconcile share a sequence and are ordered by pid. It returns the queue
// and the sequence counter, both owned by reconcile.
//
// maxQueue (0: unbounded) caps the queue: waiters keep their places, and
// new arrivals past it aren't queued (overflow), so the namespaces a
// reconcile keeps reporting past its scan cap stay bounded. A candidate
// skip accepts (nil: none) isn't queued, or leaves the queue.
func queueWaiting(waiting map[uint64]uint64, seq uint64, candidates, admit []nsIdentity, maxQueue int, skip func(nsIdentity) bool) (next map[uint64]uint64, nextSeq uint64, overflow int) {
	if len(candidates) == len(admit) {
		clear(waiting)
		return waiting, seq, 0
	}
	admitted := make(map[uint64]struct{}, len(admit))
	for _, id := range admit {
		admitted[id.inode] = struct{}{}
	}
	next = make(map[uint64]uint64, len(candidates)-len(admit))
	seq++
	for i := range candidates {
		id := candidates[i]
		if _, in := admitted[id.inode]; in || (skip != nil && skip(id)) {
			admitted[id.inode] = struct{}{} // not queued below either
			continue
		}
		if s, ok := waiting[id.inode]; ok {
			next[id.inode] = s
		}
	}
	for _, id := range candidates {
		if _, in := admitted[id.inode]; in {
			continue
		}
		if _, ok := next[id.inode]; ok {
			continue
		}
		if maxQueue > 0 && len(next) >= maxQueue {
			overflow++
			continue
		}
		next[id.inode] = seq
	}
	return next, seq, overflow
}
