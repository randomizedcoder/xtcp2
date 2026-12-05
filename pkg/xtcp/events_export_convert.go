package xtcp

import (
	"fmt"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_netlink_events"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// The events export's conversion (docs/netlink/events-export.md, Tier EXP):
// a pure function per family, from ParseRtnetlinkEvent's structs to the
// proto messages. The structs are the source of truth — every field mirrored
// here carries the struct's own comment provenance, and the presence pairs
// (has_*) are the struct's Has* members, load-bearing for the events' render
// semantics.
//
// What is deliberately NOT mirrored: the nested payloads the structs decode
// (the forty per-kind link nests, RTA_MULTIPATH, RTA_METRICS, the stats
// blocks) — the proto carries their presence and the file header's scope note
// names the rule. Each is a follow-up block when a need is measured, the
// plan's own "never twenty fields at once".

// ConvertLinkEvent mirrors xtcpnl.LinkInfo's scalar surface.
func ConvertLinkEvent(li *xtcpnl.LinkInfo) *xtcp_netlink_events.LinkEvent {
	if li == nil {
		return nil
	}
	return &xtcp_netlink_events.LinkEvent{
		IfiIndex:                    li.Index,
		IfiFlags:                    li.Flags,
		IfiChange:                   li.Change,
		IfiType:                     uint32(li.Type),
		IflaIfname:                  li.Name,
		IflaOperstate:               uint32(li.OperState),
		HasIflaOperstate:            li.HasOperState,
		IflaCarrier:                 uint32(li.Carrier),
		HasIflaCarrier:              li.HasCarrier,
		IflaMtu:                     li.MTU,
		HasIflaMtu:                  li.HasMTU,
		IflaAddress:                 li.Address,
		IflaBroadcast:               li.Broadcast,
		IflaPermaddress:             li.PermAddress,
		IflaQdisc:                   li.Qdisc,
		IflaIfalias:                 li.IfAlias,
		IflaProtoDown:               uint32(li.ProtoDown),
		HasIflaProtoDown:            li.HasProtoDown,
		IflaProtoDownReason:         li.ProtoDownReason,
		HasIflaProtoDownReason:      li.HasProtoDownReason,
		HasIflaProtoDownReasonValue: li.HasProtoDownReasonValue,
		IflaLink:                    li.Link,
		HasIflaLink:                 li.HasLink,
		IflaMaster:                  li.Master,
		IflaLinkNetnsid:             li.LinkNetnsID,
		HasIflaLinkNetnsid:          li.HasLinkNetnsID,
		IflaLinkmode:                uint32(li.LinkMode),
		HasIflaLinkmode:             li.HasLinkMode,
		IflaTxqlen:                  li.TxQLen,
		HasIflaTxqlen:               li.HasTxQLen,
		IflaGroup:                   li.Group,
		HasIflaGroup:                li.HasGroup,
		IflaEvent:                   li.Event,
		HasIflaEvent:                li.HasEvent,
		IflaInfoKind:                li.Kind,
		IflaInfoSlaveKind:           li.SlaveKind,
		HasIflaLinkinfo:             li.HasLinkInfo,
		HasIflaInfoData:             li.HasInfoData,
		HasIflaInfoSlaveData:        li.HasInfoSlaveData,
		IflaAltname:                 li.AltNames,
		IflaVrfTable:                li.VrfTable.Value,
		HasIflaVrfTable:             li.VrfTable.Present,
		IflaVrfPortTable:            li.VrfPortTable.Value,
		HasIflaVrfPortTable:         li.VrfPortTable.Present,
		HasIflaStats:                li.Stats != nil,
		StatsIs64:                   li.StatsIs64,
		StatsFields:                 uint32(li.StatsFields),
		IflaCarrierChanges:          li.CarrierChanges.Value,
		HasIflaCarrierChanges:       li.CarrierChanges.Present,
		IflaCarrierUpCount:          li.CarrierUpCount.Value,
		HasIflaCarrierUpCount:       li.CarrierUpCount.Present,
		IflaCarrierDownCount:        li.CarrierDownCount.Value,
		HasIflaCarrierDownCount:     li.CarrierDownCount.Present,
	}
}

// ConvertAddrEvent mirrors xtcpnl.AddrInfo.
func ConvertAddrEvent(ai *xtcpnl.AddrInfo) *xtcp_netlink_events.AddrEvent {
	if ai == nil {
		return nil
	}
	return &xtcp_netlink_events.AddrEvent{
		IfaFamily:        uint32(ai.Family),
		IfaPrefixlen:     uint32(ai.Prefixlen),
		IfaScope:         uint32(ai.Scope),
		IfaIndex:         ai.Index,
		IfaFlags:         ai.Flags,
		IfaAddress:       ai.Address,
		IfaLocal:         ai.Local,
		IfaLabel:         ai.Label,
		IfaBroadcast:     ai.Broadcast,
		IfaProto:         uint32(ai.Proto),
		HasIfaProto:      ai.HasProto,
		IfaRtPriority:    ai.RtPriority,
		HasIfaRtPriority: ai.HasRtPriority,
		IfaAnycast:       ai.Anycast,
		IfaMulticast:     ai.Multicast,
		IfaMcUsers:       ai.McUsers,
		HasIfaMcUsers:    ai.HasMcUsers,
		HasIfaCacheinfo:  ai.HasCacheInfo,
		IfaPrefered:      ai.CacheInfo.Preferred,
		IfaValid:         ai.CacheInfo.Valid,
		IfaCstamp:        ai.CacheInfo.Cstamp,
		IfaTstamp:        ai.CacheInfo.Tstamp,
	}
}

// ConvertRouteEvent mirrors xtcpnl.RouteInfo's scalar surface; the nested
// payloads are presence bits.
func ConvertRouteEvent(ri *xtcpnl.RouteInfo) *xtcp_netlink_events.RouteEvent {
	if ri == nil {
		return nil
	}
	return &xtcp_netlink_events.RouteEvent{
		RtmFamily:          uint32(ri.Family),
		RtmDstLen:          uint32(ri.DstLen),
		RtmSrcLen:          uint32(ri.SrcLen),
		RtmTos:             uint32(ri.Tos),
		RtmTable:           ri.Table,
		RtmScope:           uint32(ri.Scope),
		RtmType:            uint32(ri.Type),
		RtmProtocol:        uint32(ri.Protocol),
		RtmFlags:           ri.Flags,
		RtaDst:             ri.Dst,
		RtaSrc:             ri.Src,
		RtaGateway:         ri.Gateway,
		RtaPrefsrc:         ri.PrefSrc,
		RtaOif:             ri.Oif,
		RtaIif:             ri.Iif,
		RtaPriority:        ri.Priority,
		HasRtaPriority:     ri.HasPriority,
		RtaPref:            uint32(ri.Pref),
		HasRtaPref:         ri.HasPref,
		RtaMark:            ri.Mark,
		RtaUid:             ri.UID,
		HasRtaUid:          ri.HasUID,
		RtaFlow:            ri.Flow,
		HasRtaFlow:         ri.HasFlow,
		RtaExpires:         ri.Expires,
		HasRtaExpires:      ri.HasExpires,
		RtaTtlPropagate:    uint32(ri.TTLPropagate),
		HasRtaTtlPropagate: ri.HasTTLPropagate,
		RtaNhId:            ri.NhID,
		HasRtaMultipath:    ri.HasMultipath,
		HasRtaVia:          ri.HasVia,
		HasRtaMetrics:      ri.Metrics != nil,
		HasRtaCacheinfo:    ri.CacheInfo != nil,
		HasRtaMfcStats:     ri.MfcStats != nil,
		HasRtaNewdst:       ri.NewDst != nil,
		HasRtaEncap:        ri.Encap != nil,
	}
}

// ConvertNeighEvent mirrors xtcpnl.NeighInfo.
func ConvertNeighEvent(ni *xtcpnl.NeighInfo) *xtcp_netlink_events.NeighEvent {
	if ni == nil {
		return nil
	}
	return &xtcp_netlink_events.NeighEvent{
		NdmFamily:         uint32(ni.Family),
		NdmIfindex:        ni.Ifindex,
		NdmState:          uint32(ni.State),
		NdmFlags:          uint32(ni.Flags),
		NdmType:           uint32(ni.Type),
		NdaDst:            ni.Dst,
		NdaLladdr:         ni.LLAddr,
		NdaFlagsExt:       ni.FlagsExt,
		HasNdaCacheinfo:   ni.HasCacheInfo,
		NdaConfirmed:      ni.CacheInfo.Confirmed,
		NdaUsed:           ni.CacheInfo.Used,
		NdaUpdated:        ni.CacheInfo.Updated,
		NdaRefcnt:         ni.CacheInfo.Refcnt,
		NdaProbes:         ni.Probes,
		HasNdaProbes:      ni.HasProbes,
		NdaMaster:         ni.Master,
		HasNdaMaster:      ni.HasMaster,
		NdaVlan:           uint32(ni.Vlan),
		HasNdaVlan:        ni.HasVlan,
		NdaPort:           uint32(ni.Port),
		HasNdaPort:        ni.HasPort,
		NdaVni:            ni.Vni,
		HasNdaVni:         ni.HasVni,
		NdaSrcVni:         ni.SrcVni,
		HasNdaSrcVni:      ni.HasSrcVni,
		NdaIfindex:        ni.Via,
		HasNdaIfindex:     ni.HasVia,
		NdaNhId:           ni.NhID,
		HasNdaNhId:        ni.HasNhID,
		NdaFdbNotify:      uint32(ni.FdbNotify),
		HasNdaFdbNotify:   ni.HasFdbNotify,
		NdaFdbDontRefresh: ni.FdbDontRefresh,
		NdaProtocol:       uint32(ni.Protocol),
		HasNdaProtocol:    ni.HasProtocol,
		NdaLinkNetnsid:    ni.LinkNetnsid,
		HasNdaLinkNetnsid: ni.HasLinkNetnsid,
	}
}

// ConvertRuleEvent mirrors xtcpnl.RuleInfo.
func ConvertRuleEvent(ruli *xtcpnl.RuleInfo) *xtcp_netlink_events.RuleEvent {
	if ruli == nil {
		return nil
	}
	return &xtcp_netlink_events.RuleEvent{
		Family:                  uint32(ruli.Family),
		SrcLen:                  uint32(ruli.SrcLen),
		DstLen:                  uint32(ruli.DstLen),
		Tos:                     uint32(ruli.Tos),
		Action:                  uint32(ruli.Action),
		Flags:                   ruli.Flags,
		Table:                   ruli.Table,
		RawTable:                uint32(ruli.RawTable),
		FraPriority:             ruli.Priority,
		HasFraPriority:          ruli.HasPriority,
		FraSrc:                  ruli.Src,
		FraDst:                  ruli.Dst,
		FraFwmark:               ruli.Fwmark,
		HasFraFwmark:            ruli.HasFwmark,
		FraFwmask:               ruli.Fwmask,
		HasFraFwmask:            ruli.HasFwmask,
		FraIifname:              ruli.IifName,
		HasFraIifname:           ruli.HasIifName,
		FraOifname:              ruli.OifName,
		HasFraOifname:           ruli.HasOifName,
		FraL3Mdev:               uint32(ruli.L3mdev),
		HasFraL3Mdev:            ruli.HasL3mdev,
		FraUidRangeStart:        ruli.UidRange.Start,
		FraUidRangeEnd:          ruli.UidRange.End,
		HasFraUidRange:          ruli.HasUidRange,
		FraIpProto:              uint32(ruli.IPProto),
		HasFraIpProto:           ruli.HasIPProto,
		FraSportRangeStart:      uint32(ruli.SportRange.Start),
		FraSportRangeEnd:        uint32(ruli.SportRange.End),
		HasFraSportRange:        ruli.HasSportRange,
		FraSportMask:            uint32(ruli.SportMask),
		HasFraSportMask:         ruli.HasSportMask,
		FraDportRangeStart:      uint32(ruli.DportRange.Start),
		FraDportRangeEnd:        uint32(ruli.DportRange.End),
		HasFraDportRange:        ruli.HasDportRange,
		FraDportMask:            uint32(ruli.DportMask),
		HasFraDportMask:         ruli.HasDportMask,
		FraTunId:                ruli.TunID,
		HasFraTunId:             ruli.HasTunID,
		FraSuppressPrefixlen:    ruli.SuppressPrefixlen,
		HasFraSuppressPrefixlen: ruli.HasSuppressPrefixlen,
		FraSuppressIfgroup:      ruli.SuppressIfgroup,
		HasFraSuppressIfgroup:   ruli.HasSuppressIfgroup,
		FraFlow:                 ruli.Flow,
		HasFraFlow:              ruli.HasFlow,
		RtaGateway:              ruli.Gateway,
		HasRtaGateway:           ruli.HasGateway,
		FraGoto:                 ruli.Goto,
		HasFraGoto:              ruli.HasGoto,
		FraProtocol:             uint32(ruli.Protocol),
		HasFraProtocol:          ruli.HasProtocol,
		FraDscp:                 uint32(ruli.Dscp),
		HasFraDscp:              ruli.HasDscp,
		FraDscpMask:             uint32(ruli.DscpMask),
		HasFraDscpMask:          ruli.HasDscpMask,
		FraFlowlabel:            ruli.Flowlabel,
		HasFraFlowlabel:         ruli.HasFlowlabel,
		FraFlowlabelMask:        ruli.FlowlabelMask,
		HasFraFlowlabelMask:     ruli.HasFlowlabelMask,
	}
}

// ConvertNetlinkEvent wraps one parsed event with the nlmsghdr fields and the
// netns provenance the producer supplies, the record path's own per-row
// netns contract. ev is the value ParseRtnetlinkEvent returned; any other
// value is an error, never a silent drop — the producer's caller filtered
// with IsRtnetlinkNotification already, so anything else is a bug.
func ConvertNetlinkEvent(h xtcpnl.NlMsgHdr, ev any, tsNs int64, netns string, netnsInode, nsid uint64, nsidAssigned bool) (*xtcp_netlink_events.NetlinkEvent, error) {
	out := &xtcp_netlink_events.NetlinkEvent{
		SchemaVersion: XtcpNetlinkEventsSchemaVersion,
		TimestampNs:   tsNs,
		NlmsgType:     uint32(h.Type),
		NlmsgFlags:    uint32(h.Flags),
		NlmsgSeq:      h.Seq,
		NlmsgPid:      h.Pid,
		Netns:         netns,
		NetnsInode:    netnsInode,
		Nsid:          uint32(nsid),
		NsidAssigned:  nsidAssigned,
	}
	switch e := ev.(type) {
	case xtcpnl.LinkEvent:
		out.Action = actionProto(e.Action)
		out.Payload = &xtcp_netlink_events.NetlinkEvent_Link{Link: ConvertLinkEvent(&e.Link)}
	case xtcpnl.AddrEvent:
		out.Action = actionProto(e.Action)
		out.Payload = &xtcp_netlink_events.NetlinkEvent_Addr{Addr: ConvertAddrEvent(&e.Addr)}
	case xtcpnl.RouteEvent:
		out.Action = actionProto(e.Action)
		out.Payload = &xtcp_netlink_events.NetlinkEvent_Route{Route: ConvertRouteEvent(&e.Route)}
	case xtcpnl.NeighEvent:
		out.Action = actionProto(e.Action)
		out.Payload = &xtcp_netlink_events.NetlinkEvent_Neigh{Neigh: ConvertNeighEvent(&e.Neigh)}
	case xtcpnl.RuleEvent:
		out.Action = actionProto(e.Action)
		out.Payload = &xtcp_netlink_events.NetlinkEvent_Rule{Rule: ConvertRuleEvent(&e.Rule)}
	default:
		return nil, fmt.Errorf("xtcp: ConvertNetlinkEvent: unsupported event type %T", ev)
	}
	return out, nil
}

// actionProto maps the parser's EventAction to the proto enum.
func actionProto(a xtcpnl.EventAction) xtcp_netlink_events.NetlinkEvent_EventAction {
	switch a {
	case xtcpnl.EventActionAdd:
		return xtcp_netlink_events.NetlinkEvent_EVENT_ACTION_ADD
	case xtcpnl.EventActionDel:
		return xtcp_netlink_events.NetlinkEvent_EVENT_ACTION_DEL
	default:
		return xtcp_netlink_events.NetlinkEvent_EVENT_ACTION_UNSPECIFIED
	}
}
