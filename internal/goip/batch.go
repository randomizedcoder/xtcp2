package goip

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/randomizedcoder/xtcp2/internal/cmdbatch"
	"github.com/randomizedcoder/xtcp2/internal/goip/render"
	"golang.org/x/sys/unix"
)

// `ip -batch FILE` is ip.c's batch over lib/utils.c's do_batch: one process
// and one socket for every line. Each line starts at its object, since the
// options come before -batch only.

// batchCarry is what ip's static variables keep from one batch line to the
// next, by accident (BT1 to BT3, BT13 to BT15 in
// docs/netlink/upstream/iproute2-batch-and-netns.md) or as a cache. It is
// empty in a single command.
type batchCarry struct {
	// link is ipaddress.c's do_link, which `ip link show` sets.
	link bool
	// nexthop is ipnexthop.c's filter, bucketID and bucketNhID the fields of
	// it only the bucket list sets, and flushed its count.
	nexthop              nexthopSelectors
	bucketID, bucketNhID uint32
	flushed              int
	// nhInfo is ipnexthop.c's nh_cache, by id.
	nhInfo map[uint32]nexthopInfo
	// maddrDev is ipmaddr.c's filter.dev.
	maddrDev string
	// xstats is each link kind's xstats_print_attr and filter_index.
	xstats map[*linkXstatsKind]linkXstatsSel
	// netkit is netkit_parse_opt's statics.
	netkit netkitSeen
	// ip6Tables is filter_nlmsg's ip6_multiple_tables.
	ip6Tables bool
	// stats is what each `stats show` has added to show_stats (BT15).
	stats int
	// netns is ipnetns.c's nsid map, nil until it is filled.
	netns netnsMap
}

// nexthopInfo is one nh_cache entry, rendered.
type nexthopInfo struct {
	text string
	view *render.NexthopView
}

// linkXstatsSel is what a kind's parse_ifla_xstats selects: a body's
// attribute and a device, 0 for all.
type linkXstatsSel struct {
	attr    uint16
	ifindex int32
}

// netkitSeen is whether netkit_parse_opt has met `mode` and `peer`, and
// whether it opened a peer nest, in this process.
type netkitSeen struct {
	mode, peer, nest bool
}

// runBatch is batch(): the socket, without strict checking (BT4), then the
// file's lines.
func runBatch(c *runCtx, o *options, stdin io.Reader) int {
	closeSrc, err := c.open(sourceConfig{rcvbuf: o.rcvbuf, batch: true})
	if err != nil {
		c.report(err)
		return ExitUsage
	}
	defer closeSrc()

	in := stdin
	if o.batchFile != "-" {
		f, oerr := os.Open(o.batchFile)
		if oerr != nil {
			c.report(fmt.Errorf("cannot open file %q for reading: %s", o.batchFile, errnoText(oerr)))
			return ExitUsage
		}
		defer func() {
			if cerr := f.Close(); cerr != nil {
				c.report(cerr)
			}
		}()
		in = f
	}
	return c.batchLines(o, cmdbatch.NewReader(in))
}

// batchLines is do_batch's loop.
func (c *runCtx) batchLines(o *options, lines *cmdbatch.Reader) int {
	// freopen made the file stdin, so a command that reads stdin gets the
	// lines after its own.
	c.in = lines.Rest()
	status := ExitOK
	for {
		words, err := lines.Next()
		switch {
		case errors.Is(err, io.EOF):
			return status
		case errors.Is(err, cmdbatch.ErrMissingContinuation):
			c.report(err)
			return status
		case err != nil:
			c.report(err)
			return ExitUsage
		}
		c.apply(o)
		c.showStats += c.carry.stats
		rc, exits := c.runLine(words)
		if exits {
			return rc
		}
		if rc != ExitOK {
			if _, werr := fmt.Fprintf(c.errOut, "Command failed %s:%d\n", o.batchFile, lines.Line()); werr != nil {
				return ExitUsage
			}
			status = ExitUsage
			if !o.force {
				return status
			}
		}
	}
}

// errnoText is strerror of err's errno, or err's own text.
func errnoText(err error) string {
	var errno unix.Errno
	if errors.As(err, &errno) {
		return cStrerror(errno)
	}
	return err.Error()
}
