//go:build goip_write

package goip

import (
	"fmt"

	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// `ip neigh flush` is do_show_or_flush's flush arm (ip/ipneigh.c:506-650):
// the listing's argument loop and link dump, then rounds of a neighbor dump
// whose kept replies print_neigh copies into RTM_DELNEIGH, flagged
// NLM_F_REQUEST alone, each at the next seq, sent in as many 3584-byte
// datagrams as they need, until a dump matches nothing. A dump that fails is
// "Flush terminated", exit 1.
//
// goip sends the link dump and the neighbor dumps and writes the copies to
// GOIP_WRITE_OUT, as route flush does: its round 2 skips every entry it has
// already copied, and GOIP_WRITE_OUT is checked at the first copy, so a flush
// with nothing to delete sends what `ip` sends and needs no hook.

// neighFlushKey is a neighbor entry as the kernel finds it to delete: by
// family, device, proxy table and destination. The bytes are not, because
// NDA_CACHEINFO's ages move between two dumps.
type neighFlushKey struct {
	family  uint8
	proxy   bool
	ifindex int32
	dst     string
}

// neighFlushResult is what a flush would have sent: its write datagrams, in
// order, and how many neighbor dumps it sent.
type neighFlushResult struct {
	datagrams [][]byte
	dumps     int
}

// neighFlush runs `ip neigh flush` and writes its RTM_DELNEIGH copies to
// GOIP_WRITE_OUT. Nothing copied, nothing written.
func neighFlush(c *runCtx, args []string) error {
	r, err := runNeighFlush(c, args)
	if err != nil {
		return err
	}
	if len(r.datagrams) > 0 {
		return c.writeRequests(joinDatagrams(r.datagrams))
	}
	return nil
}

// runNeighFlush is the flush arm. The refusal of no arguments comes before
// the loop (:516-519); the loop is the listing's. ll_init_map runs after it, and `dev` is resolved out of
// its cache, as neighShow resolves it. -j changes nothing.
func runNeighFlush(c *runCtx, args []string) (neighFlushResult, error) {
	var r neighFlushResult
	// iproute2 ends the line with a period; Go error strings do not.
	if len(args) == 0 {
		return r, fmt.Errorf("%w: Flush requires arguments", ErrInvalidArgument)
	}
	svc := service.New(c.src, c.nextSeq)
	sel, err := parseNeighShowArgs(routeFlushVerbCst, args, c.family, addrShowLookups(c, svc, c.family))
	if err != nil {
		return r, err
	}

	links, err := svc.NeighborLinks()
	if err != nil {
		return r, fmt.Errorf("%w: Dump terminated: %w", ErrDumpTerminated, err)
	}
	decoded := make([]xtcpnl.LinkInfo, len(links))
	for i := range links {
		decoded[i] = xtcpnl.LinkInfo(links[i])
	}
	c.lltab.Fill(decoded)
	var index int32
	if sel.DevSet {
		if index, err = neighDevIndex(c, sel.Dev); err != nil {
			return r, err
		}
	}

	copied := map[neighFlushKey]bool{}
	buf := newFlushBuf()
	for round := 0; ; {
		bodies, derr := svc.NeighborBodies(sel.Family, sel.dumpFilter(uint32(index)))
		if derr != nil {
			return r, fmt.Errorf("%w: %w", ErrNeighFlushTerminated, derr)
		}
		r.dumps++
		flushed, preview, cerr := neighFlushRound(c, bodies, &sel, uint32(index), copied, &buf)
		if cerr != nil {
			return r, cerr
		}
		if flushed == 0 {
			return r, routeFlushDone(c.out, c.stats(), round)
		}
		if round == 0 && !c.canWriteRequests() {
			return neighFlushResult{}, ErrWriteNotApplied
		}
		if len(preview) > 0 {
			if err := c.asText(func() error { return writeNeighs(c, preview) }); err != nil {
				return r, err
			}
		}
		round++
		buf.end()
		r.datagrams = buf.datagrams
		if c.stats() {
			if _, werr := fmt.Fprintf(c.out, "\n*** Round %d, deleting %d entries ***\n", round, flushed); werr != nil {
				return r, werr
			}
		}
	}
}

// neighFlushRound copies one dump's kept replies into buf and returns how many
// it copied and any entries to preview. It uses the listing's filters. The
// state mask loses NUD_FAILED after round 1 (:641), which changes nothing
// here because an entry kept in round 1 is skipped as copied.
func neighFlushRound(c *runCtx, bodies [][]byte, sel *neighSelectors, index uint32, copied map[neighFlushKey]bool,
	buf *flushBuf) (int, []render.NeighView, error) {
	seen := map[neighFlushKey]bool{}
	n := 0
	var views []render.NeighView
	f := render.NeighShowFilter{IndexSet: index != 0, Stats: c.stats()}
	for _, body := range bodies {
		ni, err := xtcpnl.ParseNeigh(body)
		if err != nil {
			return 0, nil, fmt.Errorf("goip: decode RTM_NEWNEIGH: %w", err)
		}
		if !sel.keeps(&ni, index) {
			continue
		}
		k := neighFlushKey{family: ni.Family, proxy: ni.Flags&unix.NTF_PROXY != 0, ifindex: ni.Ifindex, dst: string(ni.Dst)}
		if copied[k] {
			continue
		}
		// The copy rule (:369-382): the reply whole, as RTM_DELNEIGH,
		// flagged NLM_F_REQUEST alone, at the next seq.
		msg, err := xtcpnl.BuildWriteRequest(unix.RTM_DELNEIGH, 0, c.nextSeq(),
			body[:xtcpnl.NdMsgSizeCst], body[xtcpnl.NdMsgSizeCst:])
		if err != nil {
			return 0, nil, fmt.Errorf("goip: build neigh flush: %w", err)
		}
		if err := buf.add(msg); err != nil {
			// ipneigh.c uses the British spelling in this diagnostic.
			return 0, nil, flushTooBig("Neigh"+"bour", err, ErrNeighFlushTerminated)
		}
		seen[k] = true
		n++
		if c.printsFlushed() {
			views = append(views, render.NeighViewOf(ni, c.lltab, f))
		}
	}
	for k := range seen {
		copied[k] = true
	}
	return n, views, nil
}
