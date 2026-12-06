// Command events-probe reads an events-export destination file — the
// varint-framed Envelope messages the daemon's -eventsEnable producer
// flushes (the ProtobufList wire, pkg/recordfmt's delimited pair) — and
// prints one line per row, for the microVM self-test's EVENTS_EXPORT check:
//
//	EVENTS_EVENT link <add|del> ifindex=N ifname=X <up|down> netns=S
//	EVENTS_EVENT addr <add|del> ifindex=N addr=A/P netns=S
//	EVENTS_EVENT route <add|del> table=T dst=A/L oif=N netns=S
//	EVENTS_EVENT neigh <add|del> ifindex=N dst=A netns=S
//	EVENTS_EVENT rule <add|del> table=T prio=P netns=S
//	EVENTS_EOF envelopes=N rows=N
//
// A torn tail frame (the daemon mid-Write when this read a snapshot of the
// file) prints EVENTS_TRUNC instead of failing: the check polls, so a later
// read sees the complete frame. Any other decode error fails the run.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"

	"golang.org/x/sys/unix"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_netlink_events"
	"github.com/randomizedcoder/xtcp2/pkg/recordfmt"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("events-probe", flag.ContinueOnError)
	fs.SetOutput(stderr)
	file := fs.String("file", "", "the events destination file the daemon's -eventsEnable producer flushes")
	if err := fs.Parse(args); err != nil || *file == "" {
		if err == nil {
			err = fmt.Errorf("-file is required")
		}
		fmt.Fprintf(stderr, "events-probe: %v\n", err)
		return 1
	}
	bs, err := os.ReadFile(*file)
	if err != nil {
		fmt.Fprintf(stderr, "events-probe: %v\n", err)
		return 1
	}
	envelopes, rows := 0, 0
	for len(bs) > 0 {
		msg, rest, err := recordfmt.NextDelimited(bs)
		if err != nil {
			// Only a torn tail frame is tolerated: a short prefix (the
			// varint present, the body cut mid-Write) with nothing after it.
			fmt.Fprintf(stdout, "EVENTS_TRUNC envelopes=%d rows=%d\n", envelopes, rows)
			return 0
		}
		e := &xtcp_netlink_events.Envelope{}
		if err := e.UnmarshalVT(msg); err != nil {
			fmt.Fprintf(stderr, "events-probe: envelope %d: %v\n", envelopes, err)
			return 1
		}
		envelopes++
		for _, r := range e.Row {
			fmt.Fprintln(stdout, "EVENTS_EVENT "+eventString(r))
			rows++
		}
		bs = rest
	}
	fmt.Fprintf(stdout, "EVENTS_EOF envelopes=%d rows=%d\n", envelopes, rows)
	return 0
}

// eventString renders one row the rtnlmon-probe way (tools/rtnlmon-probe's
// own print grammar, plus the netns label the export stamps per row), so
// the check's greps read the same shape in both probes.
func eventString(r *xtcp_netlink_events.NetlinkEvent) string {
	netns := " netns=" + r.GetNetns()
	switch p := r.GetPayload().(type) {
	case *xtcp_netlink_events.NetlinkEvent_Link:
		l := p.Link
		state := "down"
		if l.GetIfiFlags()&unix.IFF_UP != 0 {
			state = "up"
		}
		return fmt.Sprintf("link %s ifindex=%d ifname=%s %s%s",
			actionString(r.GetAction()), l.GetIfiIndex(), l.GetIflaIfname(), state, netns)
	case *xtcp_netlink_events.NetlinkEvent_Addr:
		a := p.Addr
		raw := a.GetIfaLocal()
		if len(raw) == 0 {
			raw = a.GetIfaAddress()
		}
		return fmt.Sprintf("addr %s ifindex=%d addr=%s%s",
			actionString(r.GetAction()), a.GetIfaIndex(), addrString(raw, a.GetIfaFamily(), a.GetIfaPrefixlen()), netns)
	case *xtcp_netlink_events.NetlinkEvent_Route:
		ro := p.Route
		return fmt.Sprintf("route %s table=%d dst=%s/%d oif=%d%s",
			actionString(r.GetAction()), ro.GetRtmTable(),
			ipString(ro.GetRtaDst(), ro.GetRtmFamily()), ro.GetRtmDstLen(), ro.GetRtaOif(), netns)
	case *xtcp_netlink_events.NetlinkEvent_Neigh:
		n := p.Neigh
		return fmt.Sprintf("neigh %s ifindex=%d dst=%s%s",
			actionString(r.GetAction()), n.GetNdmIfindex(), ipString(n.GetNdaDst(), n.GetNdmFamily()), netns)
	case *xtcp_netlink_events.NetlinkEvent_Rule:
		ru := p.Rule
		return fmt.Sprintf("rule %s table=%d prio=%d%s",
			actionString(r.GetAction()), ru.GetTable(), ru.GetFraPriority(), netns)
	default:
		return fmt.Sprintf("unknown %T%s", r.GetPayload(), netns)
	}
}

func actionString(a xtcp_netlink_events.NetlinkEvent_EventAction) string {
	if a == xtcp_netlink_events.NetlinkEvent_EVENT_ACTION_DEL {
		return "del"
	}
	return "add"
}

// addrString is IFA_LOCAL when present, as `ip` prints it, else IFA_ADDRESS
// — rtnlmon-probe's own rule.
func addrString(raw []byte, family uint32, prefixlen uint32) string {
	return fmt.Sprintf("%s/%d", ipString(raw, family), prefixlen)
}

// ipString prints raw as an address; an absent destination (a default
// route) is the family's zero address. The family field is the proto's
// uint32 (the kernel's __u8 widened).
func ipString(raw []byte, family uint32) string {
	if len(raw) == 0 {
		if family == unix.AF_INET6 {
			return "::"
		}
		return "0.0.0.0"
	}
	if ip, ok := netip.AddrFromSlice(raw); ok {
		return ip.String()
	}
	return fmt.Sprintf("%x", raw)
}
