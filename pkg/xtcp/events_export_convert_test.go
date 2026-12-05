package xtcp

import (
	"os"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_netlink_events"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// The EXP round-trip gate (docs/netlink/events-export.md, EXP-T02): every
// committed event pcap and every crafted monitor file, parsed, converted,
// marshaled and unmarshalled — the wire shape proven against real kernel
// bytes, not synthetic ones. The walk is the EXM test's own: manual, not
// WalkNlMsgsHdr, because the latter's seq filter drops exactly the
// userspace-caused notifications; a zero nlmsghdr is the datagram's padding.
//
// The comparison is proto.Equal over the whole converted message, so any
// field the converter sets that the wire cannot carry back fails here.

// eventsRoundTrip walks one capture file's pcap records.
func eventsRoundTripPcap(t *testing.T, path string, count *[5]int) {
	t.Helper()
	bs, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatalf("read %s: %v", path, rerr)
	}
	_, recs, perr := xtcpnl.ParseNetlinkPcap(bs)
	if perr != nil {
		t.Fatalf("parse %s: %v", path, perr)
	}
	for _, r := range recs {
		_, body, nerr := r.NetlinkPayload()
		if nerr != nil {
			t.Fatalf("%s: %v", path, nerr)
		}
		eventsRoundTripDatagram(t, path, body, count)
	}
}

// eventsRoundTripNl walks one crafted monitor file: `nlcapgen monfile`'s
// stream — the nlmsghdr, the body, zero padding to the 4-byte boundary, the
// shape `ip monitor file`'s rtnl_from_file walks.
func eventsRoundTripNl(t *testing.T, path string, count *[5]int) {
	t.Helper()
	bs, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatalf("read %s: %v", path, rerr)
	}
	eventsRoundTripDatagram(t, path, bs, count)
}

func eventsRoundTripDatagram(t *testing.T, path string, body []byte, count *[5]int) {
	t.Helper()
	for len(body) >= xtcpnl.NlMsgHdrSizeCst {
		var h xtcpnl.NlMsgHdr
		if _, derr := xtcpnl.DeserializeNlMsgHdr(body, &h); derr != nil {
			t.Fatalf("%s: %v", path, derr)
		}
		if int(h.Len) < xtcpnl.NlMsgHdrSizeCst {
			break // padding
		}
		if int(h.Len) > len(body) {
			t.Fatalf("%s: message len %d inside a %d-byte stream", path, h.Len, len(body))
		}
		if xtcpnl.IsRtnetlinkEventType(h.Type) && xtcpnl.IsRtnetlinkNotification(h) {
			ev, perr := xtcpnl.ParseRtnetlinkEvent(h.Type, body[xtcpnl.NlMsgHdrSizeCst:h.Len])
			if perr != nil {
				t.Fatalf("%s: ParseRtnetlinkEvent: %v", path, perr)
			}
			want, cerr := ConvertNetlinkEvent(h, ev, 1790381615_000000000, "test", 42, 7, true)
			if cerr != nil {
				t.Fatalf("%s: ConvertNetlinkEvent: %v", path, cerr)
			}
			wire, merr := proto.Marshal(want)
			if merr != nil {
				t.Fatalf("%s: Marshal: %v", path, merr)
			}
			got := &xtcp_netlink_events.NetlinkEvent{}
			if uerr := proto.Unmarshal(wire, got); uerr != nil {
				t.Fatalf("%s: Unmarshal: %v", path, uerr)
			}
			if !proto.Equal(got, want) {
				t.Fatalf("%s: round trip differs\n got=%v\nwant=%v", path, got, want)
			}
			switch want.Payload.(type) {
			case *xtcp_netlink_events.NetlinkEvent_Link:
				count[0]++
			case *xtcp_netlink_events.NetlinkEvent_Addr:
				count[1]++
			case *xtcp_netlink_events.NetlinkEvent_Route:
				count[2]++
			case *xtcp_netlink_events.NetlinkEvent_Neigh:
				count[3]++
			case *xtcp_netlink_events.NetlinkEvent_Rule:
				count[4]++
			}
		}
		adv := int(h.Len) + (4-int(h.Len)%4)%4
		if adv > len(body) {
			adv = len(body)
		}
		body = body[adv:]
	}
}

func TestEventsExportConvertRoundTrip(t *testing.T) {
	var count [5]int
	for _, pattern := range []string{
		"../xtcpnl/testdata/7_1_4/netlink_route_events*.pcap",
		"../xtcpnl/testdata/7_3_1/ws/ev/*/ip.pcap",
		"../xtcpnl/testdata/7_3_1/ws-ip730/ev/*/ip.pcap",
		"../../internal/goip/testdata/monitor/*.nl",
	} {
		found, gerr := filepath.Glob(pattern)
		if gerr != nil {
			t.Fatal(gerr)
		}
		if len(found) == 0 {
			t.Fatalf("%s: no files", pattern)
		}
		for _, f := range found {
			if filepath.Ext(f) == ".nl" {
				eventsRoundTripNl(t, f, &count)
			} else {
				eventsRoundTripPcap(t, f, &count)
			}
		}
	}
	// All five families round-trip, and the totals are the corpora's own:
	// the 7.1.4 oneshot's 355 events (66+125+44+120) plus the 66 ev rows'
	// notifications plus the crafted blobs' — the exact totals pinned so a
	// corpus change that moves the coverage fails here. The .nl blobs are
	// link-heavy by construction (the bond partner states, the metrics
	// shapes), which is why link leads and rule trails (the two crafted
	// rule specs' pairs).
	want := [5]int{458, 165, 303, 107, 10}
	for i, w := range want {
		if count[i] != w {
			t.Errorf("family %d: %d round-tripped, want %d", i, count[i], w)
		}
	}
	t.Logf("round trip: %d link, %d addr, %d route, %d neigh, %d rule",
		count[0], count[1], count[2], count[3], count[4])
}

// eventsFromPcap parses the notifications out of one pcap, in stream order.
func eventsFromPcap(t *testing.T, path string) []any {
	t.Helper()
	bs, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatalf("read %s: %v", path, rerr)
	}
	_, recs, perr := xtcpnl.ParseNetlinkPcap(bs)
	if perr != nil {
		t.Fatalf("parse %s: %v", path, perr)
	}
	var out []any
	for _, r := range recs {
		var h xtcpnl.NlMsgHdr
		_, body, nerr := r.NetlinkPayload()
		if nerr != nil {
			t.Fatalf("%s: %v", path, nerr)
		}
		if _, derr := xtcpnl.DeserializeNlMsgHdr(body, &h); derr != nil {
			t.Fatalf("%s: %v", path, derr)
		}
		if !xtcpnl.IsRtnetlinkEventType(h.Type) || !xtcpnl.IsRtnetlinkNotification(h) {
			continue
		}
		ev, perr := xtcpnl.ParseRtnetlinkEvent(h.Type, body[xtcpnl.NlMsgHdrSizeCst:h.Len])
		if perr != nil {
			t.Fatalf("%s: ParseRtnetlinkEvent: %v", path, perr)
		}
		out = append(out, ev)
	}
	return out
}

// TestEventsExportConvertSpotPins guards the converter's mapping against
// itself: the round trip above proves the wire, but a mapping bug would
// survive it (both directions carry the same wrong field). One event per
// family, from a corpus row each, with the struct's own values compared
// directly — a converter edit that swaps or drops a field fails here even
// though the wire round-trip stays green.
func TestEventsExportConvertSpotPins(t *testing.T) {
	// link: the carrier row — the operstate/carrier presence pair is the
	// row's whole point.
	link := eventsFromPcap(t, "../xtcpnl/testdata/7_3_1/ws/ev/evlink-carrier/ip.pcap")
	{
		var le *xtcpnl.LinkEvent
		for _, ev := range link {
			if e, ok := ev.(xtcpnl.LinkEvent); ok {
				le = &e
				break
			}
		}
		if le == nil {
			t.Fatal("evlink-carrier: no link event")
		}
		got := ConvertLinkEvent(&le.Link)
		if got.IflaIfname != le.Link.Name || got.IfiIndex != le.Link.Index {
			t.Errorf("link: name %q/%d against %q/%d", got.IflaIfname, got.IfiIndex, le.Link.Name, le.Link.Index)
		}
		if got.IflaOperstate != uint32(le.Link.OperState) || got.HasIflaOperstate != le.Link.HasOperState {
			t.Errorf("link: operstate %d/%t against %d/%t", got.IflaOperstate, got.HasIflaOperstate, le.Link.OperState, le.Link.HasOperState)
		}
		if got.IflaCarrier != uint32(le.Link.Carrier) || got.HasIflaCarrier != le.Link.HasCarrier {
			t.Errorf("link: carrier %d/%t against %d/%t", got.IflaCarrier, got.HasIflaCarrier, le.Link.Carrier, le.Link.HasCarrier)
		}
		if got.IflaMtu != le.Link.MTU || got.HasIflaMtu != le.Link.HasMTU {
			t.Errorf("link: mtu %d/%t against %d/%t", got.IflaMtu, got.HasIflaMtu, le.Link.MTU, le.Link.HasMTU)
		}
		if got.IflaInfoKind != le.Link.Kind || got.HasIflaLinkinfo != le.Link.HasLinkInfo {
			t.Errorf("link: kind %q/%t against %q/%t", got.IflaInfoKind, got.HasIflaLinkinfo, le.Link.Kind, le.Link.HasLinkInfo)
		}
	}

	// addr: the DAD row — the second RTM_NEWADDR is the tentative->final
	// transition, and the cacheinfo lifetimes are the payload.
	addr := eventsFromPcap(t, "../xtcpnl/testdata/7_3_1/ws/ev/evaddr-dad/ip.pcap")
	{
		var ae *xtcpnl.AddrEvent
		for _, ev := range addr {
			if e, ok := ev.(xtcpnl.AddrEvent); ok {
				ae = &e
				break
			}
		}
		if ae == nil {
			t.Fatal("evaddr-dad: no addr event")
		}
		got := ConvertAddrEvent(&ae.Addr)
		if got.IfaFamily != uint32(ae.Addr.Family) || got.IfaPrefixlen != uint32(ae.Addr.Prefixlen) {
			t.Errorf("addr: family %d/%d against %d/%d", got.IfaFamily, got.IfaPrefixlen, ae.Addr.Family, ae.Addr.Prefixlen)
		}
		if got.IfaAddress == nil || string(got.IfaAddress) != string(ae.Addr.Address) {
			t.Errorf("addr: address %x against %x", got.IfaAddress, ae.Addr.Address)
		}
		if got.HasIfaCacheinfo != ae.Addr.HasCacheInfo {
			t.Errorf("addr: has cacheinfo %t against %t", got.HasIfaCacheinfo, ae.Addr.HasCacheInfo)
		}
		if got.IfaPrefered != ae.Addr.CacheInfo.Preferred || got.IfaValid != ae.Addr.CacheInfo.Valid {
			t.Errorf("addr: lifetimes %d/%d against %d/%d", got.IfaPrefered, got.IfaValid, ae.Addr.CacheInfo.Preferred, ae.Addr.CacheInfo.Valid)
		}
	}

	// route: the onlink row — rta_oif, the header's protocol.
	route := eventsFromPcap(t, "../xtcpnl/testdata/7_3_1/ws/ev/evroute-onlink/ip.pcap")
	{
		var re *xtcpnl.RouteEvent
		for _, ev := range route {
			if e, ok := ev.(xtcpnl.RouteEvent); ok {
				re = &e
				break
			}
		}
		if re == nil {
			t.Fatal("evroute-onlink: no route event")
		}
		got := ConvertRouteEvent(&re.Route)
		if got.RtmProtocol != uint32(re.Route.Protocol) || got.RtmScope != uint32(re.Route.Scope) {
			t.Errorf("route: protocol/scope %d/%d against %d/%d", got.RtmProtocol, got.RtmScope, re.Route.Protocol, re.Route.Scope)
		}
		if got.RtaOif != re.Route.Oif {
			t.Errorf("route: oif %d against %d", got.RtaOif, re.Route.Oif)
		}
		if got.RtaDst == nil || string(got.RtaDst) != string(re.Route.Dst) {
			t.Errorf("route: dst %x against %x", got.RtaDst, re.Route.Dst)
		}
		if got.HasRtaPriority != re.Route.HasPriority {
			t.Errorf("route: has priority %t against %t", got.HasRtaPriority, re.Route.HasPriority)
		}
	}

	// neigh: the v4 row — the state flags and the lladdr.
	neigh := eventsFromPcap(t, "../xtcpnl/testdata/7_3_1/ws/ev/evneigh-v4/ip.pcap")
	{
		var ne *xtcpnl.NeighEvent
		for _, ev := range neigh {
			if e, ok := ev.(xtcpnl.NeighEvent); ok {
				ne = &e
				break
			}
		}
		if ne == nil {
			t.Fatal("evneigh-v4: no neigh event")
		}
		got := ConvertNeighEvent(&ne.Neigh)
		if got.NdmState != uint32(ne.Neigh.State) || got.NdmFamily != uint32(ne.Neigh.Family) {
			t.Errorf("neigh: state/family %d/%d against %d/%d", got.NdmState, got.NdmFamily, ne.Neigh.State, ne.Neigh.Family)
		}
		if got.NdaDst == nil || string(got.NdaDst) != string(ne.Neigh.Dst) {
			t.Errorf("neigh: dst %x against %x", got.NdaDst, ne.Neigh.Dst)
		}
		if got.NdaLladdr == nil || string(got.NdaLladdr) != string(ne.Neigh.LLAddr) {
			t.Errorf("neigh: lladdr %x against %x", got.NdaLladdr, ne.Neigh.LLAddr)
		}
	}

	// rule: the v4 row — the header's action and the priority.
	rule := eventsFromPcap(t, "../xtcpnl/testdata/7_3_1/ws/ev/evrule-v4/ip.pcap")
	{
		var ru *xtcpnl.RuleEvent
		for _, ev := range rule {
			if e, ok := ev.(xtcpnl.RuleEvent); ok {
				ru = &e
				break
			}
		}
		if ru == nil {
			t.Fatal("evrule-v4: no rule event")
		}
		got := ConvertRuleEvent(&ru.Rule)
		if got.Action != uint32(ru.Rule.Action) || got.Table != ru.Rule.Table {
			t.Errorf("rule: action/table %d/%d against %d/%d", got.Action, got.Table, ru.Rule.Action, ru.Rule.Table)
		}
		if got.FraPriority != ru.Rule.Priority || got.HasFraPriority != ru.Rule.HasPriority {
			t.Errorf("rule: priority %d/%t against %d/%t", got.FraPriority, got.HasFraPriority, ru.Rule.Priority, ru.Rule.HasPriority)
		}
	}
}
