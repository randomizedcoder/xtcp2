// This is a generated file - do not edit.
//
// Generated from xtcp_netlink_events/v1/xtcp_netlink_events.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports

import 'dart:core' as $core;

import 'package:fixnum/fixnum.dart' as $fixnum;
import 'package:protobuf/protobuf.dart' as $pb;

import 'xtcp_netlink_events.pbenum.dart';

export 'package:protobuf/protobuf.dart' show GeneratedMessageGenericExtensions;

export 'xtcp_netlink_events.pbenum.dart';

/// Envelope is the protobufList wrapper for batch inserts into ClickHouse
/// https://clickhouse.com/docs/en/interfaces/formats#protobuflist
class Envelope extends $pb.GeneratedMessage {
  factory Envelope({
    $core.Iterable<NetlinkEvent>? row,
  }) {
    final result = Envelope._();
    if (row != null) result.row.addAll(row);
    return result;
  }

  Envelope._();

  factory Envelope.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Envelope()..mergeFromBuffer(data, registry);
  factory Envelope.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      Envelope()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'Envelope',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'xtcp_netlink_events.v1'),
      createEmptyInstance: Envelope.$_createMessage)
    ..pPM<NetlinkEvent>(10, _omitFieldNames ? '' : 'row',
        subBuilder: NetlinkEvent.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Envelope clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  Envelope copyWith(void Function(Envelope) updates) =>
      super.copyWith((message) => updates(message as Envelope)) as Envelope;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use Envelope() / Envelope.new instead')
  static Envelope create() => Envelope._();
  static $pb.GeneratedMessage $_createMessage() => Envelope._();
  @$core.override
  Envelope createEmptyInstance() => Envelope._();
  @$core.pragma('dart2js:noInline')
  static Envelope getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<Envelope>(Envelope.$_createMessage);
  static Envelope? _defaultInstance;

  @$pb.TagNumber(10)
  $pb.PbList<NetlinkEvent> get row => $_getList(0);
}

enum NetlinkEvent_Payload { link, addr, route, neigh, rule, notSet }

/// NetlinkEvent is one rtnetlink notification: the nlmsghdr fields the
/// listener saw, the netns it arrived on, and the decoded family payload.
class NetlinkEvent extends $pb.GeneratedMessage {
  factory NetlinkEvent({
    $core.int? schemaVersion,
    $fixnum.Int64? timestampNs,
    $core.int? nlmsgType,
    $core.int? nlmsgFlags,
    $core.int? nlmsgSeq,
    $core.int? nlmsgPid,
    NetlinkEvent_EventAction? action,
    $core.String? netns,
    $fixnum.Int64? netnsInode,
    $core.int? nsid,
    $core.bool? nsidAssigned,
    LinkEvent? link,
    AddrEvent? addr,
    RouteEvent? route,
    NeighEvent? neigh,
    RuleEvent? rule,
  }) {
    final result = NetlinkEvent._();
    if (schemaVersion != null) result.schemaVersion = schemaVersion;
    if (timestampNs != null) result.timestampNs = timestampNs;
    if (nlmsgType != null) result.nlmsgType = nlmsgType;
    if (nlmsgFlags != null) result.nlmsgFlags = nlmsgFlags;
    if (nlmsgSeq != null) result.nlmsgSeq = nlmsgSeq;
    if (nlmsgPid != null) result.nlmsgPid = nlmsgPid;
    if (action != null) result.action = action;
    if (netns != null) result.netns = netns;
    if (netnsInode != null) result.netnsInode = netnsInode;
    if (nsid != null) result.nsid = nsid;
    if (nsidAssigned != null) result.nsidAssigned = nsidAssigned;
    if (link != null) result.link = link;
    if (addr != null) result.addr = addr;
    if (route != null) result.route = route;
    if (neigh != null) result.neigh = neigh;
    if (rule != null) result.rule = rule;
    return result;
  }

  NetlinkEvent._();

  factory NetlinkEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      NetlinkEvent()..mergeFromBuffer(data, registry);
  factory NetlinkEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      NetlinkEvent()..mergeFromJson(json, registry);

  static const $core.Map<$core.int, NetlinkEvent_Payload>
      _NetlinkEvent_PayloadByTag = {
    15: NetlinkEvent_Payload.link,
    16: NetlinkEvent_Payload.addr,
    17: NetlinkEvent_Payload.route,
    18: NetlinkEvent_Payload.neigh,
    19: NetlinkEvent_Payload.rule,
    0: NetlinkEvent_Payload.notSet
  };
  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'NetlinkEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'xtcp_netlink_events.v1'),
      createEmptyInstance: NetlinkEvent.$_createMessage)
    ..oo(0, [15, 16, 17, 18, 19])
    ..aI(1, _omitFieldNames ? '' : 'schemaVersion',
        fieldType: $pb.PbFieldType.OU3)
    ..aInt64(2, _omitFieldNames ? '' : 'timestampNs')
    ..aI(3, _omitFieldNames ? '' : 'nlmsgType', fieldType: $pb.PbFieldType.OU3)
    ..aI(4, _omitFieldNames ? '' : 'nlmsgFlags', fieldType: $pb.PbFieldType.OU3)
    ..aI(5, _omitFieldNames ? '' : 'nlmsgSeq', fieldType: $pb.PbFieldType.OU3)
    ..aI(6, _omitFieldNames ? '' : 'nlmsgPid', fieldType: $pb.PbFieldType.OU3)
    ..aE<NetlinkEvent_EventAction>(7, _omitFieldNames ? '' : 'action',
        enumValues: NetlinkEvent_EventAction.values)
    ..aOS(8, _omitFieldNames ? '' : 'netns')
    ..a<$fixnum.Int64>(
        9, _omitFieldNames ? '' : 'netnsInode', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aI(10, _omitFieldNames ? '' : 'nsid', fieldType: $pb.PbFieldType.OU3)
    ..aOB(11, _omitFieldNames ? '' : 'nsidAssigned')
    ..aOM<LinkEvent>(15, _omitFieldNames ? '' : 'link',
        subBuilder: LinkEvent.$_createMessage)
    ..aOM<AddrEvent>(16, _omitFieldNames ? '' : 'addr',
        subBuilder: AddrEvent.$_createMessage)
    ..aOM<RouteEvent>(17, _omitFieldNames ? '' : 'route',
        subBuilder: RouteEvent.$_createMessage)
    ..aOM<NeighEvent>(18, _omitFieldNames ? '' : 'neigh',
        subBuilder: NeighEvent.$_createMessage)
    ..aOM<RuleEvent>(19, _omitFieldNames ? '' : 'rule',
        subBuilder: RuleEvent.$_createMessage)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  NetlinkEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  NetlinkEvent copyWith(void Function(NetlinkEvent) updates) =>
      super.copyWith((message) => updates(message as NetlinkEvent))
          as NetlinkEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use NetlinkEvent() / NetlinkEvent.new instead')
  static NetlinkEvent create() => NetlinkEvent._();
  static $pb.GeneratedMessage $_createMessage() => NetlinkEvent._();
  @$core.override
  NetlinkEvent createEmptyInstance() => NetlinkEvent._();
  @$core.pragma('dart2js:noInline')
  static NetlinkEvent getDefault() =>
      _defaultInstance ??= $pb.GeneratedMessage.$_defaultFor<NetlinkEvent>(
          NetlinkEvent.$_createMessage);
  static NetlinkEvent? _defaultInstance;

  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  NetlinkEvent_Payload whichPayload() =>
      _NetlinkEvent_PayloadByTag[$_whichOneof(0)]!;
  @$pb.TagNumber(15)
  @$pb.TagNumber(16)
  @$pb.TagNumber(17)
  @$pb.TagNumber(18)
  @$pb.TagNumber(19)
  void clearPayload() => $_clearField($_whichOneof(0));

  /// ---- the wire (1-7) -------------------------------------------------------
  /// Record format epoch, the record path's schema_version rule. 0 = absent
  /// on the wire (a pre-versioning producer), 1 = this layout.
  @$pb.TagNumber(1)
  $core.int get schemaVersion => $_getIZ(0);
  @$pb.TagNumber(1)
  set schemaVersion($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(1)
  $core.bool hasSchemaVersion() => $_has(0);
  @$pb.TagNumber(1)
  void clearSchemaVersion() => $_clearField(1);

  /// The listener's receive time for the datagram that carried this
  /// notification, epoch nanoseconds. The record path's timestamp_ns rule:
  /// ClickHouse converts it to DateTime64(9,'UTC') fromUnixTimestamp64Nano.
  @$pb.TagNumber(2)
  $fixnum.Int64 get timestampNs => $_getI64(1);
  @$pb.TagNumber(2)
  set timestampNs($fixnum.Int64 value) => $_setInt64(1, value);
  @$pb.TagNumber(2)
  $core.bool hasTimestampNs() => $_has(1);
  @$pb.TagNumber(2)
  void clearTimestampNs() => $_clearField(2);

  /// The raw nlmsghdr fields (linux/netlink.h), unfiltered: nlmsg_type is
  /// the RTM_* constant and nlmsg_flags is what IsRtnetlinkNotification
  /// tested; a consumer that wants the kernel's exact message keeps it.
  @$pb.TagNumber(3)
  $core.int get nlmsgType => $_getIZ(2);
  @$pb.TagNumber(3)
  set nlmsgType($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(3)
  $core.bool hasNlmsgType() => $_has(2);
  @$pb.TagNumber(3)
  void clearNlmsgType() => $_clearField(3);

  @$pb.TagNumber(4)
  $core.int get nlmsgFlags => $_getIZ(3);
  @$pb.TagNumber(4)
  set nlmsgFlags($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(4)
  $core.bool hasNlmsgFlags() => $_has(3);
  @$pb.TagNumber(4)
  void clearNlmsgFlags() => $_clearField(4);

  @$pb.TagNumber(5)
  $core.int get nlmsgSeq => $_getIZ(4);
  @$pb.TagNumber(5)
  set nlmsgSeq($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(5)
  $core.bool hasNlmsgSeq() => $_has(4);
  @$pb.TagNumber(5)
  void clearNlmsgSeq() => $_clearField(5);

  @$pb.TagNumber(6)
  $core.int get nlmsgPid => $_getIZ(5);
  @$pb.TagNumber(6)
  set nlmsgPid($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(6)
  $core.bool hasNlmsgPid() => $_has(5);
  @$pb.TagNumber(6)
  void clearNlmsgPid() => $_clearField(6);

  /// The add-or-remove sense, derived from nlmsg_type the parser's
  /// EventAction does.
  @$pb.TagNumber(7)
  NetlinkEvent_EventAction get action => $_getN(6);
  @$pb.TagNumber(7)
  set action(NetlinkEvent_EventAction value) => $_setField(7, value);
  @$pb.TagNumber(7)
  $core.bool hasAction() => $_has(6);
  @$pb.TagNumber(7)
  void clearAction() => $_clearField(7);

  /// ---- the netns provenance (8-11), the record's own fields ---------------
  /// The XtcpFlatRecord.netns/netns_inode/nsid/nsid_assigned contract,
  /// prefix-copied so an event row and a socket row from the same namespace
  /// join on the same key. netns is the display name, netns_inode the
  /// stable identity (the record's own rule).
  @$pb.TagNumber(8)
  $core.String get netns => $_getSZ(7);
  @$pb.TagNumber(8)
  set netns($core.String value) => $_setString(7, value);
  @$pb.TagNumber(8)
  $core.bool hasNetns() => $_has(7);
  @$pb.TagNumber(8)
  void clearNetns() => $_clearField(8);

  @$pb.TagNumber(9)
  $fixnum.Int64 get netnsInode => $_getI64(8);
  @$pb.TagNumber(9)
  set netnsInode($fixnum.Int64 value) => $_setInt64(8, value);
  @$pb.TagNumber(9)
  $core.bool hasNetnsInode() => $_has(8);
  @$pb.TagNumber(9)
  void clearNetnsInode() => $_clearField(9);

  @$pb.TagNumber(10)
  $core.int get nsid => $_getIZ(9);
  @$pb.TagNumber(10)
  set nsid($core.int value) => $_setUnsignedInt32(9, value);
  @$pb.TagNumber(10)
  $core.bool hasNsid() => $_has(9);
  @$pb.TagNumber(10)
  void clearNsid() => $_clearField(10);

  @$pb.TagNumber(11)
  $core.bool get nsidAssigned => $_getBF(10);
  @$pb.TagNumber(11)
  set nsidAssigned($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(11)
  $core.bool hasNsidAssigned() => $_has(10);
  @$pb.TagNumber(11)
  void clearNsidAssigned() => $_clearField(11);

  @$pb.TagNumber(15)
  LinkEvent get link => $_getN(11);
  @$pb.TagNumber(15)
  set link(LinkEvent value) => $_setField(15, value);
  @$pb.TagNumber(15)
  $core.bool hasLink() => $_has(11);
  @$pb.TagNumber(15)
  void clearLink() => $_clearField(15);
  @$pb.TagNumber(15)
  LinkEvent ensureLink() => $_ensure(11);

  @$pb.TagNumber(16)
  AddrEvent get addr => $_getN(12);
  @$pb.TagNumber(16)
  set addr(AddrEvent value) => $_setField(16, value);
  @$pb.TagNumber(16)
  $core.bool hasAddr() => $_has(12);
  @$pb.TagNumber(16)
  void clearAddr() => $_clearField(16);
  @$pb.TagNumber(16)
  AddrEvent ensureAddr() => $_ensure(12);

  @$pb.TagNumber(17)
  RouteEvent get route => $_getN(13);
  @$pb.TagNumber(17)
  set route(RouteEvent value) => $_setField(17, value);
  @$pb.TagNumber(17)
  $core.bool hasRoute() => $_has(13);
  @$pb.TagNumber(17)
  void clearRoute() => $_clearField(17);
  @$pb.TagNumber(17)
  RouteEvent ensureRoute() => $_ensure(13);

  @$pb.TagNumber(18)
  NeighEvent get neigh => $_getN(14);
  @$pb.TagNumber(18)
  set neigh(NeighEvent value) => $_setField(18, value);
  @$pb.TagNumber(18)
  $core.bool hasNeigh() => $_has(14);
  @$pb.TagNumber(18)
  void clearNeigh() => $_clearField(18);
  @$pb.TagNumber(18)
  NeighEvent ensureNeigh() => $_ensure(14);

  @$pb.TagNumber(19)
  RuleEvent get rule => $_getN(15);
  @$pb.TagNumber(19)
  set rule(RuleEvent value) => $_setField(19, value);
  @$pb.TagNumber(19)
  $core.bool hasRule() => $_has(15);
  @$pb.TagNumber(19)
  void clearRule() => $_clearField(19);
  @$pb.TagNumber(19)
  RuleEvent ensureRule() => $_ensure(15);
}

/// LinkEvent is an RTM_NEWLINK/RTM_DELLINK notification: the ifinfomsg block.
/// Header fields (struct ifinfomsg, if_link.h); attributes lowercased
/// (enum IFLA_*, if_link.h). The ifi_ family field is absent because the
/// parser does not carry it — the message mirrors the struct, and LinkInfo
/// has no Family member.
class LinkEvent extends $pb.GeneratedMessage {
  factory LinkEvent({
    $core.int? ifiIndex,
    $core.int? ifiFlags,
    $core.int? ifiChange,
    $core.int? ifiType,
    $core.String? iflaIfname,
    $core.int? iflaOperstate,
    $core.bool? hasIflaOperstate_2112,
    $core.int? iflaCarrier,
    $core.bool? hasIflaCarrier_2114,
    $core.int? iflaMtu,
    $core.bool? hasIflaMtu_2116,
    $core.List<$core.int>? iflaAddress,
    $core.List<$core.int>? iflaBroadcast,
    $core.List<$core.int>? iflaPermaddress,
    $core.String? iflaQdisc,
    $core.String? iflaIfalias,
    $core.int? iflaProtoDown,
    $core.bool? hasIflaProtoDown_2123,
    $core.int? iflaProtoDownReason,
    $core.bool? hasIflaProtoDownReason_2125,
    $core.bool? hasIflaProtoDownReasonValue,
    $core.int? iflaLink,
    $core.bool? hasIflaLink_2128,
    $core.int? iflaMaster,
    $core.int? iflaLinkNetnsid,
    $core.bool? hasIflaLinkNetnsid_2131,
    $core.int? iflaLinkmode,
    $core.bool? hasIflaLinkmode_2133,
    $core.int? iflaTxqlen,
    $core.bool? hasIflaTxqlen_2135,
    $core.int? iflaGroup,
    $core.bool? hasIflaGroup_2137,
    $core.int? iflaEvent,
    $core.bool? hasIflaEvent_2139,
    $core.String? iflaInfoKind,
    $core.String? iflaInfoSlaveKind,
    $core.bool? hasIflaLinkinfo,
    $core.bool? hasIflaInfoData,
    $core.bool? hasIflaInfoSlaveData,
    $core.Iterable<$core.String>? iflaAltname,
    $core.int? iflaVrfTable,
    $core.bool? hasIflaVrfTable_2152,
    $core.int? iflaVrfPortTable,
    $core.bool? hasIflaVrfPortTable_2154,
    $core.bool? hasIflaStats,
    $core.bool? statsIs64,
    $core.int? statsFields,
    $core.int? iflaCarrierChanges,
    $core.bool? hasIflaCarrierChanges_2159,
    $core.int? iflaCarrierUpCount,
    $core.bool? hasIflaCarrierUpCount_2161,
    $core.int? iflaCarrierDownCount,
    $core.bool? hasIflaCarrierDownCount_2163,
  }) {
    final result = LinkEvent._();
    if (ifiIndex != null) result.ifiIndex = ifiIndex;
    if (ifiFlags != null) result.ifiFlags = ifiFlags;
    if (ifiChange != null) result.ifiChange = ifiChange;
    if (ifiType != null) result.ifiType = ifiType;
    if (iflaIfname != null) result.iflaIfname = iflaIfname;
    if (iflaOperstate != null) result.iflaOperstate = iflaOperstate;
    if (hasIflaOperstate_2112 != null)
      result.hasIflaOperstate_2112 = hasIflaOperstate_2112;
    if (iflaCarrier != null) result.iflaCarrier = iflaCarrier;
    if (hasIflaCarrier_2114 != null)
      result.hasIflaCarrier_2114 = hasIflaCarrier_2114;
    if (iflaMtu != null) result.iflaMtu = iflaMtu;
    if (hasIflaMtu_2116 != null) result.hasIflaMtu_2116 = hasIflaMtu_2116;
    if (iflaAddress != null) result.iflaAddress = iflaAddress;
    if (iflaBroadcast != null) result.iflaBroadcast = iflaBroadcast;
    if (iflaPermaddress != null) result.iflaPermaddress = iflaPermaddress;
    if (iflaQdisc != null) result.iflaQdisc = iflaQdisc;
    if (iflaIfalias != null) result.iflaIfalias = iflaIfalias;
    if (iflaProtoDown != null) result.iflaProtoDown = iflaProtoDown;
    if (hasIflaProtoDown_2123 != null)
      result.hasIflaProtoDown_2123 = hasIflaProtoDown_2123;
    if (iflaProtoDownReason != null)
      result.iflaProtoDownReason = iflaProtoDownReason;
    if (hasIflaProtoDownReason_2125 != null)
      result.hasIflaProtoDownReason_2125 = hasIflaProtoDownReason_2125;
    if (hasIflaProtoDownReasonValue != null)
      result.hasIflaProtoDownReasonValue = hasIflaProtoDownReasonValue;
    if (iflaLink != null) result.iflaLink = iflaLink;
    if (hasIflaLink_2128 != null) result.hasIflaLink_2128 = hasIflaLink_2128;
    if (iflaMaster != null) result.iflaMaster = iflaMaster;
    if (iflaLinkNetnsid != null) result.iflaLinkNetnsid = iflaLinkNetnsid;
    if (hasIflaLinkNetnsid_2131 != null)
      result.hasIflaLinkNetnsid_2131 = hasIflaLinkNetnsid_2131;
    if (iflaLinkmode != null) result.iflaLinkmode = iflaLinkmode;
    if (hasIflaLinkmode_2133 != null)
      result.hasIflaLinkmode_2133 = hasIflaLinkmode_2133;
    if (iflaTxqlen != null) result.iflaTxqlen = iflaTxqlen;
    if (hasIflaTxqlen_2135 != null)
      result.hasIflaTxqlen_2135 = hasIflaTxqlen_2135;
    if (iflaGroup != null) result.iflaGroup = iflaGroup;
    if (hasIflaGroup_2137 != null) result.hasIflaGroup_2137 = hasIflaGroup_2137;
    if (iflaEvent != null) result.iflaEvent = iflaEvent;
    if (hasIflaEvent_2139 != null) result.hasIflaEvent_2139 = hasIflaEvent_2139;
    if (iflaInfoKind != null) result.iflaInfoKind = iflaInfoKind;
    if (iflaInfoSlaveKind != null) result.iflaInfoSlaveKind = iflaInfoSlaveKind;
    if (hasIflaLinkinfo != null) result.hasIflaLinkinfo = hasIflaLinkinfo;
    if (hasIflaInfoData != null) result.hasIflaInfoData = hasIflaInfoData;
    if (hasIflaInfoSlaveData != null)
      result.hasIflaInfoSlaveData = hasIflaInfoSlaveData;
    if (iflaAltname != null) result.iflaAltname.addAll(iflaAltname);
    if (iflaVrfTable != null) result.iflaVrfTable = iflaVrfTable;
    if (hasIflaVrfTable_2152 != null)
      result.hasIflaVrfTable_2152 = hasIflaVrfTable_2152;
    if (iflaVrfPortTable != null) result.iflaVrfPortTable = iflaVrfPortTable;
    if (hasIflaVrfPortTable_2154 != null)
      result.hasIflaVrfPortTable_2154 = hasIflaVrfPortTable_2154;
    if (hasIflaStats != null) result.hasIflaStats = hasIflaStats;
    if (statsIs64 != null) result.statsIs64 = statsIs64;
    if (statsFields != null) result.statsFields = statsFields;
    if (iflaCarrierChanges != null)
      result.iflaCarrierChanges = iflaCarrierChanges;
    if (hasIflaCarrierChanges_2159 != null)
      result.hasIflaCarrierChanges_2159 = hasIflaCarrierChanges_2159;
    if (iflaCarrierUpCount != null)
      result.iflaCarrierUpCount = iflaCarrierUpCount;
    if (hasIflaCarrierUpCount_2161 != null)
      result.hasIflaCarrierUpCount_2161 = hasIflaCarrierUpCount_2161;
    if (iflaCarrierDownCount != null)
      result.iflaCarrierDownCount = iflaCarrierDownCount;
    if (hasIflaCarrierDownCount_2163 != null)
      result.hasIflaCarrierDownCount_2163 = hasIflaCarrierDownCount_2163;
    return result;
  }

  LinkEvent._();

  factory LinkEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LinkEvent()..mergeFromBuffer(data, registry);
  factory LinkEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      LinkEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'LinkEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'xtcp_netlink_events.v1'),
      createEmptyInstance: LinkEvent.$_createMessage)
    ..aI(2100, _omitFieldNames ? '' : 'ifiIndex')
    ..aI(2101, _omitFieldNames ? '' : 'ifiFlags',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2102, _omitFieldNames ? '' : 'ifiChange',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2103, _omitFieldNames ? '' : 'ifiType', fieldType: $pb.PbFieldType.OU3)
    ..aOS(2110, _omitFieldNames ? '' : 'iflaIfname')
    ..aI(2111, _omitFieldNames ? '' : 'iflaOperstate',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2112, _omitFieldNames ? '' : 'hasIflaOperstate')
    ..aI(2113, _omitFieldNames ? '' : 'iflaCarrier',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2114, _omitFieldNames ? '' : 'hasIflaCarrier')
    ..aI(2115, _omitFieldNames ? '' : 'iflaMtu', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2116, _omitFieldNames ? '' : 'hasIflaMtu')
    ..a<$core.List<$core.int>>(
        2117, _omitFieldNames ? '' : 'iflaAddress', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2118, _omitFieldNames ? '' : 'iflaBroadcast', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2119, _omitFieldNames ? '' : 'iflaPermaddress', $pb.PbFieldType.OY)
    ..aOS(2120, _omitFieldNames ? '' : 'iflaQdisc')
    ..aOS(2121, _omitFieldNames ? '' : 'iflaIfalias')
    ..aI(2122, _omitFieldNames ? '' : 'iflaProtoDown',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2123, _omitFieldNames ? '' : 'hasIflaProtoDown')
    ..aI(2124, _omitFieldNames ? '' : 'iflaProtoDownReason',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2125, _omitFieldNames ? '' : 'hasIflaProtoDownReason')
    ..aOB(2126, _omitFieldNames ? '' : 'hasIflaProtoDownReasonValue')
    ..aI(2127, _omitFieldNames ? '' : 'iflaLink')
    ..aOB(2128, _omitFieldNames ? '' : 'hasIflaLink')
    ..aI(2129, _omitFieldNames ? '' : 'iflaMaster')
    ..aI(2130, _omitFieldNames ? '' : 'iflaLinkNetnsid')
    ..aOB(2131, _omitFieldNames ? '' : 'hasIflaLinkNetnsid')
    ..aI(2132, _omitFieldNames ? '' : 'iflaLinkmode',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2133, _omitFieldNames ? '' : 'hasIflaLinkmode')
    ..aI(2134, _omitFieldNames ? '' : 'iflaTxqlen',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2135, _omitFieldNames ? '' : 'hasIflaTxqlen')
    ..aI(2136, _omitFieldNames ? '' : 'iflaGroup',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2137, _omitFieldNames ? '' : 'hasIflaGroup')
    ..aI(2138, _omitFieldNames ? '' : 'iflaEvent',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2139, _omitFieldNames ? '' : 'hasIflaEvent')
    ..aOS(2140, _omitFieldNames ? '' : 'iflaInfoKind')
    ..aOS(2141, _omitFieldNames ? '' : 'iflaInfoSlaveKind')
    ..aOB(2142, _omitFieldNames ? '' : 'hasIflaLinkinfo')
    ..aOB(2143, _omitFieldNames ? '' : 'hasIflaInfoData')
    ..aOB(2144, _omitFieldNames ? '' : 'hasIflaInfoSlaveData')
    ..pPS(2150, _omitFieldNames ? '' : 'iflaAltname')
    ..aI(2151, _omitFieldNames ? '' : 'iflaVrfTable',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2152, _omitFieldNames ? '' : 'hasIflaVrfTable')
    ..aI(2153, _omitFieldNames ? '' : 'iflaVrfPortTable',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2154, _omitFieldNames ? '' : 'hasIflaVrfPortTable')
    ..aOB(2155, _omitFieldNames ? '' : 'hasIflaStats')
    ..aOB(2156, _omitFieldNames ? '' : 'statsIs64')
    ..aI(2157, _omitFieldNames ? '' : 'statsFields',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2158, _omitFieldNames ? '' : 'iflaCarrierChanges',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2159, _omitFieldNames ? '' : 'hasIflaCarrierChanges')
    ..aI(2160, _omitFieldNames ? '' : 'iflaCarrierUpCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2161, _omitFieldNames ? '' : 'hasIflaCarrierUpCount')
    ..aI(2162, _omitFieldNames ? '' : 'iflaCarrierDownCount',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2163, _omitFieldNames ? '' : 'hasIflaCarrierDownCount')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LinkEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  LinkEvent copyWith(void Function(LinkEvent) updates) =>
      super.copyWith((message) => updates(message as LinkEvent)) as LinkEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use LinkEvent() / LinkEvent.new instead')
  static LinkEvent create() => LinkEvent._();
  static $pb.GeneratedMessage $_createMessage() => LinkEvent._();
  @$core.override
  LinkEvent createEmptyInstance() => LinkEvent._();
  @$core.pragma('dart2js:noInline')
  static LinkEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<LinkEvent>(LinkEvent.$_createMessage);
  static LinkEvent? _defaultInstance;

  /// ---- ifinfomsg (2100s, if_link.h) ------------------------------------------
  /// Free: 2105-2109.
  @$pb.TagNumber(2100)
  $core.int get ifiIndex => $_getIZ(0);
  @$pb.TagNumber(2100)
  set ifiIndex($core.int value) => $_setSignedInt32(0, value);
  @$pb.TagNumber(2100)
  $core.bool hasIfiIndex() => $_has(0);
  @$pb.TagNumber(2100)
  void clearIfiIndex() => $_clearField(2100);

  @$pb.TagNumber(2101)
  $core.int get ifiFlags => $_getIZ(1);
  @$pb.TagNumber(2101)
  set ifiFlags($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2101)
  $core.bool hasIfiFlags() => $_has(1);
  @$pb.TagNumber(2101)
  void clearIfiFlags() => $_clearField(2101);

  @$pb.TagNumber(2102)
  $core.int get ifiChange => $_getIZ(2);
  @$pb.TagNumber(2102)
  set ifiChange($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(2102)
  $core.bool hasIfiChange() => $_has(2);
  @$pb.TagNumber(2102)
  void clearIfiChange() => $_clearField(2102);

  @$pb.TagNumber(2103)
  $core.int get ifiType => $_getIZ(3);
  @$pb.TagNumber(2103)
  set ifiType($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(2103)
  $core.bool hasIfiType() => $_has(3);
  @$pb.TagNumber(2103)
  void clearIfiType() => $_clearField(2103);

  /// ---- IFLA_* attributes (2110s, if_link.h enum) ----------------------------
  /// Free: 2104-2109, 2113+2114 after the pair rule, 2145-2149, 2158+.
  @$pb.TagNumber(2110)
  $core.String get iflaIfname => $_getSZ(4);
  @$pb.TagNumber(2110)
  set iflaIfname($core.String value) => $_setString(4, value);
  @$pb.TagNumber(2110)
  $core.bool hasIflaIfname() => $_has(4);
  @$pb.TagNumber(2110)
  void clearIflaIfname() => $_clearField(2110);

  @$pb.TagNumber(2111)
  $core.int get iflaOperstate => $_getIZ(5);
  @$pb.TagNumber(2111)
  set iflaOperstate($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(2111)
  $core.bool hasIflaOperstate() => $_has(5);
  @$pb.TagNumber(2111)
  void clearIflaOperstate() => $_clearField(2111);

  @$pb.TagNumber(2112)
  $core.bool get hasIflaOperstate_2112 => $_getBF(6);
  @$pb.TagNumber(2112)
  set hasIflaOperstate_2112($core.bool value) => $_setBool(6, value);
  @$pb.TagNumber(2112)
  $core.bool hasHasIflaOperstate_2112() => $_has(6);
  @$pb.TagNumber(2112)
  void clearHasIflaOperstate_2112() => $_clearField(2112);

  @$pb.TagNumber(2113)
  $core.int get iflaCarrier => $_getIZ(7);
  @$pb.TagNumber(2113)
  set iflaCarrier($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(2113)
  $core.bool hasIflaCarrier() => $_has(7);
  @$pb.TagNumber(2113)
  void clearIflaCarrier() => $_clearField(2113);

  @$pb.TagNumber(2114)
  $core.bool get hasIflaCarrier_2114 => $_getBF(8);
  @$pb.TagNumber(2114)
  set hasIflaCarrier_2114($core.bool value) => $_setBool(8, value);
  @$pb.TagNumber(2114)
  $core.bool hasHasIflaCarrier_2114() => $_has(8);
  @$pb.TagNumber(2114)
  void clearHasIflaCarrier_2114() => $_clearField(2114);

  @$pb.TagNumber(2115)
  $core.int get iflaMtu => $_getIZ(9);
  @$pb.TagNumber(2115)
  set iflaMtu($core.int value) => $_setUnsignedInt32(9, value);
  @$pb.TagNumber(2115)
  $core.bool hasIflaMtu() => $_has(9);
  @$pb.TagNumber(2115)
  void clearIflaMtu() => $_clearField(2115);

  @$pb.TagNumber(2116)
  $core.bool get hasIflaMtu_2116 => $_getBF(10);
  @$pb.TagNumber(2116)
  set hasIflaMtu_2116($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(2116)
  $core.bool hasHasIflaMtu_2116() => $_has(10);
  @$pb.TagNumber(2116)
  void clearHasIflaMtu_2116() => $_clearField(2116);

  @$pb.TagNumber(2117)
  $core.List<$core.int> get iflaAddress => $_getN(11);
  @$pb.TagNumber(2117)
  set iflaAddress($core.List<$core.int> value) => $_setBytes(11, value);
  @$pb.TagNumber(2117)
  $core.bool hasIflaAddress() => $_has(11);
  @$pb.TagNumber(2117)
  void clearIflaAddress() => $_clearField(2117);

  @$pb.TagNumber(2118)
  $core.List<$core.int> get iflaBroadcast => $_getN(12);
  @$pb.TagNumber(2118)
  set iflaBroadcast($core.List<$core.int> value) => $_setBytes(12, value);
  @$pb.TagNumber(2118)
  $core.bool hasIflaBroadcast() => $_has(12);
  @$pb.TagNumber(2118)
  void clearIflaBroadcast() => $_clearField(2118);

  @$pb.TagNumber(2119)
  $core.List<$core.int> get iflaPermaddress => $_getN(13);
  @$pb.TagNumber(2119)
  set iflaPermaddress($core.List<$core.int> value) => $_setBytes(13, value);
  @$pb.TagNumber(2119)
  $core.bool hasIflaPermaddress() => $_has(13);
  @$pb.TagNumber(2119)
  void clearIflaPermaddress() => $_clearField(2119);

  @$pb.TagNumber(2120)
  $core.String get iflaQdisc => $_getSZ(14);
  @$pb.TagNumber(2120)
  set iflaQdisc($core.String value) => $_setString(14, value);
  @$pb.TagNumber(2120)
  $core.bool hasIflaQdisc() => $_has(14);
  @$pb.TagNumber(2120)
  void clearIflaQdisc() => $_clearField(2120);

  @$pb.TagNumber(2121)
  $core.String get iflaIfalias => $_getSZ(15);
  @$pb.TagNumber(2121)
  set iflaIfalias($core.String value) => $_setString(15, value);
  @$pb.TagNumber(2121)
  $core.bool hasIflaIfalias() => $_has(15);
  @$pb.TagNumber(2121)
  void clearIflaIfalias() => $_clearField(2121);

  @$pb.TagNumber(2122)
  $core.int get iflaProtoDown => $_getIZ(16);
  @$pb.TagNumber(2122)
  set iflaProtoDown($core.int value) => $_setUnsignedInt32(16, value);
  @$pb.TagNumber(2122)
  $core.bool hasIflaProtoDown() => $_has(16);
  @$pb.TagNumber(2122)
  void clearIflaProtoDown() => $_clearField(2122);

  @$pb.TagNumber(2123)
  $core.bool get hasIflaProtoDown_2123 => $_getBF(17);
  @$pb.TagNumber(2123)
  set hasIflaProtoDown_2123($core.bool value) => $_setBool(17, value);
  @$pb.TagNumber(2123)
  $core.bool hasHasIflaProtoDown_2123() => $_has(17);
  @$pb.TagNumber(2123)
  void clearHasIflaProtoDown_2123() => $_clearField(2123);

  @$pb.TagNumber(2124)
  $core.int get iflaProtoDownReason => $_getIZ(18);
  @$pb.TagNumber(2124)
  set iflaProtoDownReason($core.int value) => $_setUnsignedInt32(18, value);
  @$pb.TagNumber(2124)
  $core.bool hasIflaProtoDownReason() => $_has(18);
  @$pb.TagNumber(2124)
  void clearIflaProtoDownReason() => $_clearField(2124);

  @$pb.TagNumber(2125)
  $core.bool get hasIflaProtoDownReason_2125 => $_getBF(19);
  @$pb.TagNumber(2125)
  set hasIflaProtoDownReason_2125($core.bool value) => $_setBool(19, value);
  @$pb.TagNumber(2125)
  $core.bool hasHasIflaProtoDownReason_2125() => $_has(19);
  @$pb.TagNumber(2125)
  void clearHasIflaProtoDownReason_2125() => $_clearField(2125);

  @$pb.TagNumber(2126)
  $core.bool get hasIflaProtoDownReasonValue => $_getBF(20);
  @$pb.TagNumber(2126)
  set hasIflaProtoDownReasonValue($core.bool value) => $_setBool(20, value);
  @$pb.TagNumber(2126)
  $core.bool hasHasIflaProtoDownReasonValue() => $_has(20);
  @$pb.TagNumber(2126)
  void clearHasIflaProtoDownReasonValue() => $_clearField(2126);

  @$pb.TagNumber(2127)
  $core.int get iflaLink => $_getIZ(21);
  @$pb.TagNumber(2127)
  set iflaLink($core.int value) => $_setSignedInt32(21, value);
  @$pb.TagNumber(2127)
  $core.bool hasIflaLink() => $_has(21);
  @$pb.TagNumber(2127)
  void clearIflaLink() => $_clearField(2127);

  @$pb.TagNumber(2128)
  $core.bool get hasIflaLink_2128 => $_getBF(22);
  @$pb.TagNumber(2128)
  set hasIflaLink_2128($core.bool value) => $_setBool(22, value);
  @$pb.TagNumber(2128)
  $core.bool hasHasIflaLink_2128() => $_has(22);
  @$pb.TagNumber(2128)
  void clearHasIflaLink_2128() => $_clearField(2128);

  @$pb.TagNumber(2129)
  $core.int get iflaMaster => $_getIZ(23);
  @$pb.TagNumber(2129)
  set iflaMaster($core.int value) => $_setSignedInt32(23, value);
  @$pb.TagNumber(2129)
  $core.bool hasIflaMaster() => $_has(23);
  @$pb.TagNumber(2129)
  void clearIflaMaster() => $_clearField(2129);

  @$pb.TagNumber(2130)
  $core.int get iflaLinkNetnsid => $_getIZ(24);
  @$pb.TagNumber(2130)
  set iflaLinkNetnsid($core.int value) => $_setSignedInt32(24, value);
  @$pb.TagNumber(2130)
  $core.bool hasIflaLinkNetnsid() => $_has(24);
  @$pb.TagNumber(2130)
  void clearIflaLinkNetnsid() => $_clearField(2130);

  @$pb.TagNumber(2131)
  $core.bool get hasIflaLinkNetnsid_2131 => $_getBF(25);
  @$pb.TagNumber(2131)
  set hasIflaLinkNetnsid_2131($core.bool value) => $_setBool(25, value);
  @$pb.TagNumber(2131)
  $core.bool hasHasIflaLinkNetnsid_2131() => $_has(25);
  @$pb.TagNumber(2131)
  void clearHasIflaLinkNetnsid_2131() => $_clearField(2131);

  @$pb.TagNumber(2132)
  $core.int get iflaLinkmode => $_getIZ(26);
  @$pb.TagNumber(2132)
  set iflaLinkmode($core.int value) => $_setUnsignedInt32(26, value);
  @$pb.TagNumber(2132)
  $core.bool hasIflaLinkmode() => $_has(26);
  @$pb.TagNumber(2132)
  void clearIflaLinkmode() => $_clearField(2132);

  @$pb.TagNumber(2133)
  $core.bool get hasIflaLinkmode_2133 => $_getBF(27);
  @$pb.TagNumber(2133)
  set hasIflaLinkmode_2133($core.bool value) => $_setBool(27, value);
  @$pb.TagNumber(2133)
  $core.bool hasHasIflaLinkmode_2133() => $_has(27);
  @$pb.TagNumber(2133)
  void clearHasIflaLinkmode_2133() => $_clearField(2133);

  @$pb.TagNumber(2134)
  $core.int get iflaTxqlen => $_getIZ(28);
  @$pb.TagNumber(2134)
  set iflaTxqlen($core.int value) => $_setUnsignedInt32(28, value);
  @$pb.TagNumber(2134)
  $core.bool hasIflaTxqlen() => $_has(28);
  @$pb.TagNumber(2134)
  void clearIflaTxqlen() => $_clearField(2134);

  @$pb.TagNumber(2135)
  $core.bool get hasIflaTxqlen_2135 => $_getBF(29);
  @$pb.TagNumber(2135)
  set hasIflaTxqlen_2135($core.bool value) => $_setBool(29, value);
  @$pb.TagNumber(2135)
  $core.bool hasHasIflaTxqlen_2135() => $_has(29);
  @$pb.TagNumber(2135)
  void clearHasIflaTxqlen_2135() => $_clearField(2135);

  @$pb.TagNumber(2136)
  $core.int get iflaGroup => $_getIZ(30);
  @$pb.TagNumber(2136)
  set iflaGroup($core.int value) => $_setUnsignedInt32(30, value);
  @$pb.TagNumber(2136)
  $core.bool hasIflaGroup() => $_has(30);
  @$pb.TagNumber(2136)
  void clearIflaGroup() => $_clearField(2136);

  @$pb.TagNumber(2137)
  $core.bool get hasIflaGroup_2137 => $_getBF(31);
  @$pb.TagNumber(2137)
  set hasIflaGroup_2137($core.bool value) => $_setBool(31, value);
  @$pb.TagNumber(2137)
  $core.bool hasHasIflaGroup_2137() => $_has(31);
  @$pb.TagNumber(2137)
  void clearHasIflaGroup_2137() => $_clearField(2137);

  @$pb.TagNumber(2138)
  $core.int get iflaEvent => $_getIZ(32);
  @$pb.TagNumber(2138)
  set iflaEvent($core.int value) => $_setUnsignedInt32(32, value);
  @$pb.TagNumber(2138)
  $core.bool hasIflaEvent() => $_has(32);
  @$pb.TagNumber(2138)
  void clearIflaEvent() => $_clearField(2138);

  @$pb.TagNumber(2139)
  $core.bool get hasIflaEvent_2139 => $_getBF(33);
  @$pb.TagNumber(2139)
  set hasIflaEvent_2139($core.bool value) => $_setBool(33, value);
  @$pb.TagNumber(2139)
  $core.bool hasHasIflaEvent_2139() => $_has(33);
  @$pb.TagNumber(2139)
  void clearHasIflaEvent_2139() => $_clearField(2139);

  @$pb.TagNumber(2140)
  $core.String get iflaInfoKind => $_getSZ(34);
  @$pb.TagNumber(2140)
  set iflaInfoKind($core.String value) => $_setString(34, value);
  @$pb.TagNumber(2140)
  $core.bool hasIflaInfoKind() => $_has(34);
  @$pb.TagNumber(2140)
  void clearIflaInfoKind() => $_clearField(2140);

  @$pb.TagNumber(2141)
  $core.String get iflaInfoSlaveKind => $_getSZ(35);
  @$pb.TagNumber(2141)
  set iflaInfoSlaveKind($core.String value) => $_setString(35, value);
  @$pb.TagNumber(2141)
  $core.bool hasIflaInfoSlaveKind() => $_has(35);
  @$pb.TagNumber(2141)
  void clearIflaInfoSlaveKind() => $_clearField(2141);

  @$pb.TagNumber(2142)
  $core.bool get hasIflaLinkinfo => $_getBF(36);
  @$pb.TagNumber(2142)
  set hasIflaLinkinfo($core.bool value) => $_setBool(36, value);
  @$pb.TagNumber(2142)
  $core.bool hasHasIflaLinkinfo() => $_has(36);
  @$pb.TagNumber(2142)
  void clearHasIflaLinkinfo() => $_clearField(2142);

  @$pb.TagNumber(2143)
  $core.bool get hasIflaInfoData => $_getBF(37);
  @$pb.TagNumber(2143)
  set hasIflaInfoData($core.bool value) => $_setBool(37, value);
  @$pb.TagNumber(2143)
  $core.bool hasHasIflaInfoData() => $_has(37);
  @$pb.TagNumber(2143)
  void clearHasIflaInfoData() => $_clearField(2143);

  @$pb.TagNumber(2144)
  $core.bool get hasIflaInfoSlaveData => $_getBF(38);
  @$pb.TagNumber(2144)
  set hasIflaInfoSlaveData($core.bool value) => $_setBool(38, value);
  @$pb.TagNumber(2144)
  $core.bool hasHasIflaInfoSlaveData() => $_has(38);
  @$pb.TagNumber(2144)
  void clearHasIflaInfoSlaveData() => $_clearField(2144);

  @$pb.TagNumber(2150)
  $pb.PbList<$core.String> get iflaAltname => $_getList(39);

  @$pb.TagNumber(2151)
  $core.int get iflaVrfTable => $_getIZ(40);
  @$pb.TagNumber(2151)
  set iflaVrfTable($core.int value) => $_setUnsignedInt32(40, value);
  @$pb.TagNumber(2151)
  $core.bool hasIflaVrfTable() => $_has(40);
  @$pb.TagNumber(2151)
  void clearIflaVrfTable() => $_clearField(2151);

  @$pb.TagNumber(2152)
  $core.bool get hasIflaVrfTable_2152 => $_getBF(41);
  @$pb.TagNumber(2152)
  set hasIflaVrfTable_2152($core.bool value) => $_setBool(41, value);
  @$pb.TagNumber(2152)
  $core.bool hasHasIflaVrfTable_2152() => $_has(41);
  @$pb.TagNumber(2152)
  void clearHasIflaVrfTable_2152() => $_clearField(2152);

  @$pb.TagNumber(2153)
  $core.int get iflaVrfPortTable => $_getIZ(42);
  @$pb.TagNumber(2153)
  set iflaVrfPortTable($core.int value) => $_setUnsignedInt32(42, value);
  @$pb.TagNumber(2153)
  $core.bool hasIflaVrfPortTable() => $_has(42);
  @$pb.TagNumber(2153)
  void clearIflaVrfPortTable() => $_clearField(2153);

  @$pb.TagNumber(2154)
  $core.bool get hasIflaVrfPortTable_2154 => $_getBF(43);
  @$pb.TagNumber(2154)
  set hasIflaVrfPortTable_2154($core.bool value) => $_setBool(43, value);
  @$pb.TagNumber(2154)
  $core.bool hasHasIflaVrfPortTable_2154() => $_has(43);
  @$pb.TagNumber(2154)
  void clearHasIflaVrfPortTable_2154() => $_clearField(2154);

  @$pb.TagNumber(2155)
  $core.bool get hasIflaStats => $_getBF(44);
  @$pb.TagNumber(2155)
  set hasIflaStats($core.bool value) => $_setBool(44, value);
  @$pb.TagNumber(2155)
  $core.bool hasHasIflaStats() => $_has(44);
  @$pb.TagNumber(2155)
  void clearHasIflaStats() => $_clearField(2155);

  @$pb.TagNumber(2156)
  $core.bool get statsIs64 => $_getBF(45);
  @$pb.TagNumber(2156)
  set statsIs64($core.bool value) => $_setBool(45, value);
  @$pb.TagNumber(2156)
  $core.bool hasStatsIs64() => $_has(45);
  @$pb.TagNumber(2156)
  void clearStatsIs64() => $_clearField(2156);

  @$pb.TagNumber(2157)
  $core.int get statsFields => $_getIZ(46);
  @$pb.TagNumber(2157)
  set statsFields($core.int value) => $_setUnsignedInt32(46, value);
  @$pb.TagNumber(2157)
  $core.bool hasStatsFields() => $_has(46);
  @$pb.TagNumber(2157)
  void clearStatsFields() => $_clearField(2157);

  @$pb.TagNumber(2158)
  $core.int get iflaCarrierChanges => $_getIZ(47);
  @$pb.TagNumber(2158)
  set iflaCarrierChanges($core.int value) => $_setUnsignedInt32(47, value);
  @$pb.TagNumber(2158)
  $core.bool hasIflaCarrierChanges() => $_has(47);
  @$pb.TagNumber(2158)
  void clearIflaCarrierChanges() => $_clearField(2158);

  @$pb.TagNumber(2159)
  $core.bool get hasIflaCarrierChanges_2159 => $_getBF(48);
  @$pb.TagNumber(2159)
  set hasIflaCarrierChanges_2159($core.bool value) => $_setBool(48, value);
  @$pb.TagNumber(2159)
  $core.bool hasHasIflaCarrierChanges_2159() => $_has(48);
  @$pb.TagNumber(2159)
  void clearHasIflaCarrierChanges_2159() => $_clearField(2159);

  @$pb.TagNumber(2160)
  $core.int get iflaCarrierUpCount => $_getIZ(49);
  @$pb.TagNumber(2160)
  set iflaCarrierUpCount($core.int value) => $_setUnsignedInt32(49, value);
  @$pb.TagNumber(2160)
  $core.bool hasIflaCarrierUpCount() => $_has(49);
  @$pb.TagNumber(2160)
  void clearIflaCarrierUpCount() => $_clearField(2160);

  @$pb.TagNumber(2161)
  $core.bool get hasIflaCarrierUpCount_2161 => $_getBF(50);
  @$pb.TagNumber(2161)
  set hasIflaCarrierUpCount_2161($core.bool value) => $_setBool(50, value);
  @$pb.TagNumber(2161)
  $core.bool hasHasIflaCarrierUpCount_2161() => $_has(50);
  @$pb.TagNumber(2161)
  void clearHasIflaCarrierUpCount_2161() => $_clearField(2161);

  @$pb.TagNumber(2162)
  $core.int get iflaCarrierDownCount => $_getIZ(51);
  @$pb.TagNumber(2162)
  set iflaCarrierDownCount($core.int value) => $_setUnsignedInt32(51, value);
  @$pb.TagNumber(2162)
  $core.bool hasIflaCarrierDownCount() => $_has(51);
  @$pb.TagNumber(2162)
  void clearIflaCarrierDownCount() => $_clearField(2162);

  @$pb.TagNumber(2163)
  $core.bool get hasIflaCarrierDownCount_2163 => $_getBF(52);
  @$pb.TagNumber(2163)
  set hasIflaCarrierDownCount_2163($core.bool value) => $_setBool(52, value);
  @$pb.TagNumber(2163)
  $core.bool hasHasIflaCarrierDownCount_2163() => $_has(52);
  @$pb.TagNumber(2163)
  void clearHasIflaCarrierDownCount_2163() => $_clearField(2163);
}

/// AddrEvent is an RTM_NEWADDR/RTM_DELADDR notification: the ifaddrmsg block
/// (struct ifaddrmsg, if_addr.h; enum IFA_*, if_addr.h).
class AddrEvent extends $pb.GeneratedMessage {
  factory AddrEvent({
    $core.int? ifaFamily,
    $core.int? ifaPrefixlen,
    $core.int? ifaScope,
    $core.int? ifaIndex,
    $core.int? ifaFlags,
    $core.List<$core.int>? ifaAddress,
    $core.List<$core.int>? ifaLocal,
    $core.String? ifaLabel,
    $core.List<$core.int>? ifaBroadcast,
    $core.int? ifaProto,
    $core.bool? hasIfaProto_2215,
    $core.int? ifaRtPriority,
    $core.bool? hasIfaRtPriority_2217,
    $core.List<$core.int>? ifaAnycast,
    $core.List<$core.int>? ifaMulticast,
    $core.int? ifaMcUsers,
    $core.bool? hasIfaMcUsers_2221,
    $core.bool? hasIfaCacheinfo,
    $core.int? ifaPrefered,
    $core.int? ifaValid,
    $core.int? ifaCstamp,
    $core.int? ifaTstamp,
  }) {
    final result = AddrEvent._();
    if (ifaFamily != null) result.ifaFamily = ifaFamily;
    if (ifaPrefixlen != null) result.ifaPrefixlen = ifaPrefixlen;
    if (ifaScope != null) result.ifaScope = ifaScope;
    if (ifaIndex != null) result.ifaIndex = ifaIndex;
    if (ifaFlags != null) result.ifaFlags = ifaFlags;
    if (ifaAddress != null) result.ifaAddress = ifaAddress;
    if (ifaLocal != null) result.ifaLocal = ifaLocal;
    if (ifaLabel != null) result.ifaLabel = ifaLabel;
    if (ifaBroadcast != null) result.ifaBroadcast = ifaBroadcast;
    if (ifaProto != null) result.ifaProto = ifaProto;
    if (hasIfaProto_2215 != null) result.hasIfaProto_2215 = hasIfaProto_2215;
    if (ifaRtPriority != null) result.ifaRtPriority = ifaRtPriority;
    if (hasIfaRtPriority_2217 != null)
      result.hasIfaRtPriority_2217 = hasIfaRtPriority_2217;
    if (ifaAnycast != null) result.ifaAnycast = ifaAnycast;
    if (ifaMulticast != null) result.ifaMulticast = ifaMulticast;
    if (ifaMcUsers != null) result.ifaMcUsers = ifaMcUsers;
    if (hasIfaMcUsers_2221 != null)
      result.hasIfaMcUsers_2221 = hasIfaMcUsers_2221;
    if (hasIfaCacheinfo != null) result.hasIfaCacheinfo = hasIfaCacheinfo;
    if (ifaPrefered != null) result.ifaPrefered = ifaPrefered;
    if (ifaValid != null) result.ifaValid = ifaValid;
    if (ifaCstamp != null) result.ifaCstamp = ifaCstamp;
    if (ifaTstamp != null) result.ifaTstamp = ifaTstamp;
    return result;
  }

  AddrEvent._();

  factory AddrEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddrEvent()..mergeFromBuffer(data, registry);
  factory AddrEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      AddrEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'AddrEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'xtcp_netlink_events.v1'),
      createEmptyInstance: AddrEvent.$_createMessage)
    ..aI(2200, _omitFieldNames ? '' : 'ifaFamily',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2201, _omitFieldNames ? '' : 'ifaPrefixlen',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2202, _omitFieldNames ? '' : 'ifaScope',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2203, _omitFieldNames ? '' : 'ifaIndex',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2204, _omitFieldNames ? '' : 'ifaFlags',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$core.List<$core.int>>(
        2210, _omitFieldNames ? '' : 'ifaAddress', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2211, _omitFieldNames ? '' : 'ifaLocal', $pb.PbFieldType.OY)
    ..aOS(2212, _omitFieldNames ? '' : 'ifaLabel')
    ..a<$core.List<$core.int>>(
        2213, _omitFieldNames ? '' : 'ifaBroadcast', $pb.PbFieldType.OY)
    ..aI(2214, _omitFieldNames ? '' : 'ifaProto',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2215, _omitFieldNames ? '' : 'hasIfaProto')
    ..aI(2216, _omitFieldNames ? '' : 'ifaRtPriority',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2217, _omitFieldNames ? '' : 'hasIfaRtPriority')
    ..a<$core.List<$core.int>>(
        2218, _omitFieldNames ? '' : 'ifaAnycast', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2219, _omitFieldNames ? '' : 'ifaMulticast', $pb.PbFieldType.OY)
    ..aI(2220, _omitFieldNames ? '' : 'ifaMcUsers',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2221, _omitFieldNames ? '' : 'hasIfaMcUsers')
    ..aOB(2222, _omitFieldNames ? '' : 'hasIfaCacheinfo')
    ..aI(2223, _omitFieldNames ? '' : 'ifaPrefered',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2224, _omitFieldNames ? '' : 'ifaValid',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2225, _omitFieldNames ? '' : 'ifaCstamp',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2226, _omitFieldNames ? '' : 'ifaTstamp',
        fieldType: $pb.PbFieldType.OU3)
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddrEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  AddrEvent copyWith(void Function(AddrEvent) updates) =>
      super.copyWith((message) => updates(message as AddrEvent)) as AddrEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use AddrEvent() / AddrEvent.new instead')
  static AddrEvent create() => AddrEvent._();
  static $pb.GeneratedMessage $_createMessage() => AddrEvent._();
  @$core.override
  AddrEvent createEmptyInstance() => AddrEvent._();
  @$core.pragma('dart2js:noInline')
  static AddrEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<AddrEvent>(AddrEvent.$_createMessage);
  static AddrEvent? _defaultInstance;

  /// ---- ifaddrmsg (2200s, if_addr.h) -----------------------------------------
  /// Free: 2205-2209, 2227+.
  @$pb.TagNumber(2200)
  $core.int get ifaFamily => $_getIZ(0);
  @$pb.TagNumber(2200)
  set ifaFamily($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(2200)
  $core.bool hasIfaFamily() => $_has(0);
  @$pb.TagNumber(2200)
  void clearIfaFamily() => $_clearField(2200);

  @$pb.TagNumber(2201)
  $core.int get ifaPrefixlen => $_getIZ(1);
  @$pb.TagNumber(2201)
  set ifaPrefixlen($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2201)
  $core.bool hasIfaPrefixlen() => $_has(1);
  @$pb.TagNumber(2201)
  void clearIfaPrefixlen() => $_clearField(2201);

  @$pb.TagNumber(2202)
  $core.int get ifaScope => $_getIZ(2);
  @$pb.TagNumber(2202)
  set ifaScope($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(2202)
  $core.bool hasIfaScope() => $_has(2);
  @$pb.TagNumber(2202)
  void clearIfaScope() => $_clearField(2202);

  @$pb.TagNumber(2203)
  $core.int get ifaIndex => $_getIZ(3);
  @$pb.TagNumber(2203)
  set ifaIndex($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(2203)
  $core.bool hasIfaIndex() => $_has(3);
  @$pb.TagNumber(2203)
  void clearIfaIndex() => $_clearField(2203);

  @$pb.TagNumber(2204)
  $core.int get ifaFlags => $_getIZ(4);
  @$pb.TagNumber(2204)
  set ifaFlags($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(2204)
  $core.bool hasIfaFlags() => $_has(4);
  @$pb.TagNumber(2204)
  void clearIfaFlags() => $_clearField(2204);

  /// ---- IFA_* attributes (2210s, if_addr.h enum) -----------------------------
  @$pb.TagNumber(2210)
  $core.List<$core.int> get ifaAddress => $_getN(5);
  @$pb.TagNumber(2210)
  set ifaAddress($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(2210)
  $core.bool hasIfaAddress() => $_has(5);
  @$pb.TagNumber(2210)
  void clearIfaAddress() => $_clearField(2210);

  @$pb.TagNumber(2211)
  $core.List<$core.int> get ifaLocal => $_getN(6);
  @$pb.TagNumber(2211)
  set ifaLocal($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(2211)
  $core.bool hasIfaLocal() => $_has(6);
  @$pb.TagNumber(2211)
  void clearIfaLocal() => $_clearField(2211);

  @$pb.TagNumber(2212)
  $core.String get ifaLabel => $_getSZ(7);
  @$pb.TagNumber(2212)
  set ifaLabel($core.String value) => $_setString(7, value);
  @$pb.TagNumber(2212)
  $core.bool hasIfaLabel() => $_has(7);
  @$pb.TagNumber(2212)
  void clearIfaLabel() => $_clearField(2212);

  @$pb.TagNumber(2213)
  $core.List<$core.int> get ifaBroadcast => $_getN(8);
  @$pb.TagNumber(2213)
  set ifaBroadcast($core.List<$core.int> value) => $_setBytes(8, value);
  @$pb.TagNumber(2213)
  $core.bool hasIfaBroadcast() => $_has(8);
  @$pb.TagNumber(2213)
  void clearIfaBroadcast() => $_clearField(2213);

  @$pb.TagNumber(2214)
  $core.int get ifaProto => $_getIZ(9);
  @$pb.TagNumber(2214)
  set ifaProto($core.int value) => $_setUnsignedInt32(9, value);
  @$pb.TagNumber(2214)
  $core.bool hasIfaProto() => $_has(9);
  @$pb.TagNumber(2214)
  void clearIfaProto() => $_clearField(2214);

  @$pb.TagNumber(2215)
  $core.bool get hasIfaProto_2215 => $_getBF(10);
  @$pb.TagNumber(2215)
  set hasIfaProto_2215($core.bool value) => $_setBool(10, value);
  @$pb.TagNumber(2215)
  $core.bool hasHasIfaProto_2215() => $_has(10);
  @$pb.TagNumber(2215)
  void clearHasIfaProto_2215() => $_clearField(2215);

  @$pb.TagNumber(2216)
  $core.int get ifaRtPriority => $_getIZ(11);
  @$pb.TagNumber(2216)
  set ifaRtPriority($core.int value) => $_setUnsignedInt32(11, value);
  @$pb.TagNumber(2216)
  $core.bool hasIfaRtPriority() => $_has(11);
  @$pb.TagNumber(2216)
  void clearIfaRtPriority() => $_clearField(2216);

  @$pb.TagNumber(2217)
  $core.bool get hasIfaRtPriority_2217 => $_getBF(12);
  @$pb.TagNumber(2217)
  set hasIfaRtPriority_2217($core.bool value) => $_setBool(12, value);
  @$pb.TagNumber(2217)
  $core.bool hasHasIfaRtPriority_2217() => $_has(12);
  @$pb.TagNumber(2217)
  void clearHasIfaRtPriority_2217() => $_clearField(2217);

  @$pb.TagNumber(2218)
  $core.List<$core.int> get ifaAnycast => $_getN(13);
  @$pb.TagNumber(2218)
  set ifaAnycast($core.List<$core.int> value) => $_setBytes(13, value);
  @$pb.TagNumber(2218)
  $core.bool hasIfaAnycast() => $_has(13);
  @$pb.TagNumber(2218)
  void clearIfaAnycast() => $_clearField(2218);

  @$pb.TagNumber(2219)
  $core.List<$core.int> get ifaMulticast => $_getN(14);
  @$pb.TagNumber(2219)
  set ifaMulticast($core.List<$core.int> value) => $_setBytes(14, value);
  @$pb.TagNumber(2219)
  $core.bool hasIfaMulticast() => $_has(14);
  @$pb.TagNumber(2219)
  void clearIfaMulticast() => $_clearField(2219);

  @$pb.TagNumber(2220)
  $core.int get ifaMcUsers => $_getIZ(15);
  @$pb.TagNumber(2220)
  set ifaMcUsers($core.int value) => $_setUnsignedInt32(15, value);
  @$pb.TagNumber(2220)
  $core.bool hasIfaMcUsers() => $_has(15);
  @$pb.TagNumber(2220)
  void clearIfaMcUsers() => $_clearField(2220);

  @$pb.TagNumber(2221)
  $core.bool get hasIfaMcUsers_2221 => $_getBF(16);
  @$pb.TagNumber(2221)
  set hasIfaMcUsers_2221($core.bool value) => $_setBool(16, value);
  @$pb.TagNumber(2221)
  $core.bool hasHasIfaMcUsers_2221() => $_has(16);
  @$pb.TagNumber(2221)
  void clearHasIfaMcUsers_2221() => $_clearField(2221);

  @$pb.TagNumber(2222)
  $core.bool get hasIfaCacheinfo => $_getBF(17);
  @$pb.TagNumber(2222)
  set hasIfaCacheinfo($core.bool value) => $_setBool(17, value);
  @$pb.TagNumber(2222)
  $core.bool hasHasIfaCacheinfo() => $_has(17);
  @$pb.TagNumber(2222)
  void clearHasIfaCacheinfo() => $_clearField(2222);

  @$pb.TagNumber(2223)
  $core.int get ifaPrefered => $_getIZ(18);
  @$pb.TagNumber(2223)
  set ifaPrefered($core.int value) => $_setUnsignedInt32(18, value);
  @$pb.TagNumber(2223)
  $core.bool hasIfaPrefered() => $_has(18);
  @$pb.TagNumber(2223)
  void clearIfaPrefered() => $_clearField(2223);

  @$pb.TagNumber(2224)
  $core.int get ifaValid => $_getIZ(19);
  @$pb.TagNumber(2224)
  set ifaValid($core.int value) => $_setUnsignedInt32(19, value);
  @$pb.TagNumber(2224)
  $core.bool hasIfaValid() => $_has(19);
  @$pb.TagNumber(2224)
  void clearIfaValid() => $_clearField(2224);

  @$pb.TagNumber(2225)
  $core.int get ifaCstamp => $_getIZ(20);
  @$pb.TagNumber(2225)
  set ifaCstamp($core.int value) => $_setUnsignedInt32(20, value);
  @$pb.TagNumber(2225)
  $core.bool hasIfaCstamp() => $_has(20);
  @$pb.TagNumber(2225)
  void clearIfaCstamp() => $_clearField(2225);

  @$pb.TagNumber(2226)
  $core.int get ifaTstamp => $_getIZ(21);
  @$pb.TagNumber(2226)
  set ifaTstamp($core.int value) => $_setUnsignedInt32(21, value);
  @$pb.TagNumber(2226)
  $core.bool hasIfaTstamp() => $_has(21);
  @$pb.TagNumber(2226)
  void clearIfaTstamp() => $_clearField(2226);
}

/// RouteEvent is an RTM_NEWROUTE/RTM_DELROUTE notification: the rtmsg block
/// (struct rtmsg, rtnetlink.h; enum RTA_*, rtnetlink.h). The nested payloads
/// (multipath, via, metrics, cacheinfo, mfc stats, mpls newdst, encap) are
/// presence bits at v1 — see the file header's scope note.
class RouteEvent extends $pb.GeneratedMessage {
  factory RouteEvent({
    $core.int? rtmFamily,
    $core.int? rtmDstLen,
    $core.int? rtmSrcLen,
    $core.int? rtmTos,
    $core.int? rtmTable,
    $core.int? rtmScope,
    $core.int? rtmType,
    $core.int? rtmProtocol,
    $core.int? rtmFlags,
    $core.List<$core.int>? rtaDst,
    $core.List<$core.int>? rtaSrc,
    $core.List<$core.int>? rtaGateway,
    $core.List<$core.int>? rtaPrefsrc,
    $core.int? rtaOif,
    $core.int? rtaIif,
    $core.int? rtaPriority,
    $core.bool? hasRtaPriority_2317,
    $core.int? rtaPref,
    $core.bool? hasRtaPref_2319,
    $core.int? rtaMark,
    $core.int? rtaUid,
    $core.bool? hasRtaUid_2322,
    $core.int? rtaFlow,
    $core.bool? hasRtaFlow_2324,
    $fixnum.Int64? rtaExpires,
    $core.bool? hasRtaExpires_2326,
    $core.int? rtaTtlPropagate,
    $core.bool? hasRtaTtlPropagate_2328,
    $core.int? rtaNhId,
    $core.bool? hasRtaMultipath,
    $core.bool? hasRtaVia,
    $core.bool? hasRtaMetrics,
    $core.bool? hasRtaCacheinfo,
    $core.bool? hasRtaMfcStats,
    $core.bool? hasRtaNewdst,
    $core.bool? hasRtaEncap,
  }) {
    final result = RouteEvent._();
    if (rtmFamily != null) result.rtmFamily = rtmFamily;
    if (rtmDstLen != null) result.rtmDstLen = rtmDstLen;
    if (rtmSrcLen != null) result.rtmSrcLen = rtmSrcLen;
    if (rtmTos != null) result.rtmTos = rtmTos;
    if (rtmTable != null) result.rtmTable = rtmTable;
    if (rtmScope != null) result.rtmScope = rtmScope;
    if (rtmType != null) result.rtmType = rtmType;
    if (rtmProtocol != null) result.rtmProtocol = rtmProtocol;
    if (rtmFlags != null) result.rtmFlags = rtmFlags;
    if (rtaDst != null) result.rtaDst = rtaDst;
    if (rtaSrc != null) result.rtaSrc = rtaSrc;
    if (rtaGateway != null) result.rtaGateway = rtaGateway;
    if (rtaPrefsrc != null) result.rtaPrefsrc = rtaPrefsrc;
    if (rtaOif != null) result.rtaOif = rtaOif;
    if (rtaIif != null) result.rtaIif = rtaIif;
    if (rtaPriority != null) result.rtaPriority = rtaPriority;
    if (hasRtaPriority_2317 != null)
      result.hasRtaPriority_2317 = hasRtaPriority_2317;
    if (rtaPref != null) result.rtaPref = rtaPref;
    if (hasRtaPref_2319 != null) result.hasRtaPref_2319 = hasRtaPref_2319;
    if (rtaMark != null) result.rtaMark = rtaMark;
    if (rtaUid != null) result.rtaUid = rtaUid;
    if (hasRtaUid_2322 != null) result.hasRtaUid_2322 = hasRtaUid_2322;
    if (rtaFlow != null) result.rtaFlow = rtaFlow;
    if (hasRtaFlow_2324 != null) result.hasRtaFlow_2324 = hasRtaFlow_2324;
    if (rtaExpires != null) result.rtaExpires = rtaExpires;
    if (hasRtaExpires_2326 != null)
      result.hasRtaExpires_2326 = hasRtaExpires_2326;
    if (rtaTtlPropagate != null) result.rtaTtlPropagate = rtaTtlPropagate;
    if (hasRtaTtlPropagate_2328 != null)
      result.hasRtaTtlPropagate_2328 = hasRtaTtlPropagate_2328;
    if (rtaNhId != null) result.rtaNhId = rtaNhId;
    if (hasRtaMultipath != null) result.hasRtaMultipath = hasRtaMultipath;
    if (hasRtaVia != null) result.hasRtaVia = hasRtaVia;
    if (hasRtaMetrics != null) result.hasRtaMetrics = hasRtaMetrics;
    if (hasRtaCacheinfo != null) result.hasRtaCacheinfo = hasRtaCacheinfo;
    if (hasRtaMfcStats != null) result.hasRtaMfcStats = hasRtaMfcStats;
    if (hasRtaNewdst != null) result.hasRtaNewdst = hasRtaNewdst;
    if (hasRtaEncap != null) result.hasRtaEncap = hasRtaEncap;
    return result;
  }

  RouteEvent._();

  factory RouteEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RouteEvent()..mergeFromBuffer(data, registry);
  factory RouteEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RouteEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RouteEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'xtcp_netlink_events.v1'),
      createEmptyInstance: RouteEvent.$_createMessage)
    ..aI(2300, _omitFieldNames ? '' : 'rtmFamily',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2301, _omitFieldNames ? '' : 'rtmDstLen',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2302, _omitFieldNames ? '' : 'rtmSrcLen',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2303, _omitFieldNames ? '' : 'rtmTos', fieldType: $pb.PbFieldType.OU3)
    ..aI(2304, _omitFieldNames ? '' : 'rtmTable',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2305, _omitFieldNames ? '' : 'rtmScope',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2306, _omitFieldNames ? '' : 'rtmType', fieldType: $pb.PbFieldType.OU3)
    ..aI(2307, _omitFieldNames ? '' : 'rtmProtocol',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2308, _omitFieldNames ? '' : 'rtmFlags',
        fieldType: $pb.PbFieldType.OU3)
    ..a<$core.List<$core.int>>(
        2310, _omitFieldNames ? '' : 'rtaDst', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2311, _omitFieldNames ? '' : 'rtaSrc', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2312, _omitFieldNames ? '' : 'rtaGateway', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2313, _omitFieldNames ? '' : 'rtaPrefsrc', $pb.PbFieldType.OY)
    ..aI(2314, _omitFieldNames ? '' : 'rtaOif', fieldType: $pb.PbFieldType.OU3)
    ..aI(2315, _omitFieldNames ? '' : 'rtaIif', fieldType: $pb.PbFieldType.OU3)
    ..aI(2316, _omitFieldNames ? '' : 'rtaPriority',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2317, _omitFieldNames ? '' : 'hasRtaPriority')
    ..aI(2318, _omitFieldNames ? '' : 'rtaPref', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2319, _omitFieldNames ? '' : 'hasRtaPref')
    ..aI(2320, _omitFieldNames ? '' : 'rtaMark', fieldType: $pb.PbFieldType.OU3)
    ..aI(2321, _omitFieldNames ? '' : 'rtaUid', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2322, _omitFieldNames ? '' : 'hasRtaUid')
    ..aI(2323, _omitFieldNames ? '' : 'rtaFlow', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2324, _omitFieldNames ? '' : 'hasRtaFlow')
    ..a<$fixnum.Int64>(
        2325, _omitFieldNames ? '' : 'rtaExpires', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(2326, _omitFieldNames ? '' : 'hasRtaExpires')
    ..aI(2327, _omitFieldNames ? '' : 'rtaTtlPropagate',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2328, _omitFieldNames ? '' : 'hasRtaTtlPropagate')
    ..aI(2329, _omitFieldNames ? '' : 'rtaNhId', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2330, _omitFieldNames ? '' : 'hasRtaMultipath')
    ..aOB(2331, _omitFieldNames ? '' : 'hasRtaVia')
    ..aOB(2332, _omitFieldNames ? '' : 'hasRtaMetrics')
    ..aOB(2333, _omitFieldNames ? '' : 'hasRtaCacheinfo')
    ..aOB(2334, _omitFieldNames ? '' : 'hasRtaMfcStats')
    ..aOB(2335, _omitFieldNames ? '' : 'hasRtaNewdst')
    ..aOB(2336, _omitFieldNames ? '' : 'hasRtaEncap')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RouteEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RouteEvent copyWith(void Function(RouteEvent) updates) =>
      super.copyWith((message) => updates(message as RouteEvent)) as RouteEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RouteEvent() / RouteEvent.new instead')
  static RouteEvent create() => RouteEvent._();
  static $pb.GeneratedMessage $_createMessage() => RouteEvent._();
  @$core.override
  RouteEvent createEmptyInstance() => RouteEvent._();
  @$core.pragma('dart2js:noInline')
  static RouteEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RouteEvent>(RouteEvent.$_createMessage);
  static RouteEvent? _defaultInstance;

  /// ---- rtmsg (2300s, rtnetlink.h) -------------------------------------------
  /// Free: 2309, 2337+.
  @$pb.TagNumber(2300)
  $core.int get rtmFamily => $_getIZ(0);
  @$pb.TagNumber(2300)
  set rtmFamily($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(2300)
  $core.bool hasRtmFamily() => $_has(0);
  @$pb.TagNumber(2300)
  void clearRtmFamily() => $_clearField(2300);

  @$pb.TagNumber(2301)
  $core.int get rtmDstLen => $_getIZ(1);
  @$pb.TagNumber(2301)
  set rtmDstLen($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2301)
  $core.bool hasRtmDstLen() => $_has(1);
  @$pb.TagNumber(2301)
  void clearRtmDstLen() => $_clearField(2301);

  @$pb.TagNumber(2302)
  $core.int get rtmSrcLen => $_getIZ(2);
  @$pb.TagNumber(2302)
  set rtmSrcLen($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(2302)
  $core.bool hasRtmSrcLen() => $_has(2);
  @$pb.TagNumber(2302)
  void clearRtmSrcLen() => $_clearField(2302);

  @$pb.TagNumber(2303)
  $core.int get rtmTos => $_getIZ(3);
  @$pb.TagNumber(2303)
  set rtmTos($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(2303)
  $core.bool hasRtmTos() => $_has(3);
  @$pb.TagNumber(2303)
  void clearRtmTos() => $_clearField(2303);

  @$pb.TagNumber(2304)
  $core.int get rtmTable => $_getIZ(4);
  @$pb.TagNumber(2304)
  set rtmTable($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(2304)
  $core.bool hasRtmTable() => $_has(4);
  @$pb.TagNumber(2304)
  void clearRtmTable() => $_clearField(2304);

  @$pb.TagNumber(2305)
  $core.int get rtmScope => $_getIZ(5);
  @$pb.TagNumber(2305)
  set rtmScope($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(2305)
  $core.bool hasRtmScope() => $_has(5);
  @$pb.TagNumber(2305)
  void clearRtmScope() => $_clearField(2305);

  @$pb.TagNumber(2306)
  $core.int get rtmType => $_getIZ(6);
  @$pb.TagNumber(2306)
  set rtmType($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(2306)
  $core.bool hasRtmType() => $_has(6);
  @$pb.TagNumber(2306)
  void clearRtmType() => $_clearField(2306);

  @$pb.TagNumber(2307)
  $core.int get rtmProtocol => $_getIZ(7);
  @$pb.TagNumber(2307)
  set rtmProtocol($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(2307)
  $core.bool hasRtmProtocol() => $_has(7);
  @$pb.TagNumber(2307)
  void clearRtmProtocol() => $_clearField(2307);

  @$pb.TagNumber(2308)
  $core.int get rtmFlags => $_getIZ(8);
  @$pb.TagNumber(2308)
  set rtmFlags($core.int value) => $_setUnsignedInt32(8, value);
  @$pb.TagNumber(2308)
  $core.bool hasRtmFlags() => $_has(8);
  @$pb.TagNumber(2308)
  void clearRtmFlags() => $_clearField(2308);

  /// ---- RTA_* attributes (2310s, rtnetlink.h enum) ----------------------------
  @$pb.TagNumber(2310)
  $core.List<$core.int> get rtaDst => $_getN(9);
  @$pb.TagNumber(2310)
  set rtaDst($core.List<$core.int> value) => $_setBytes(9, value);
  @$pb.TagNumber(2310)
  $core.bool hasRtaDst() => $_has(9);
  @$pb.TagNumber(2310)
  void clearRtaDst() => $_clearField(2310);

  @$pb.TagNumber(2311)
  $core.List<$core.int> get rtaSrc => $_getN(10);
  @$pb.TagNumber(2311)
  set rtaSrc($core.List<$core.int> value) => $_setBytes(10, value);
  @$pb.TagNumber(2311)
  $core.bool hasRtaSrc() => $_has(10);
  @$pb.TagNumber(2311)
  void clearRtaSrc() => $_clearField(2311);

  @$pb.TagNumber(2312)
  $core.List<$core.int> get rtaGateway => $_getN(11);
  @$pb.TagNumber(2312)
  set rtaGateway($core.List<$core.int> value) => $_setBytes(11, value);
  @$pb.TagNumber(2312)
  $core.bool hasRtaGateway() => $_has(11);
  @$pb.TagNumber(2312)
  void clearRtaGateway() => $_clearField(2312);

  @$pb.TagNumber(2313)
  $core.List<$core.int> get rtaPrefsrc => $_getN(12);
  @$pb.TagNumber(2313)
  set rtaPrefsrc($core.List<$core.int> value) => $_setBytes(12, value);
  @$pb.TagNumber(2313)
  $core.bool hasRtaPrefsrc() => $_has(12);
  @$pb.TagNumber(2313)
  void clearRtaPrefsrc() => $_clearField(2313);

  @$pb.TagNumber(2314)
  $core.int get rtaOif => $_getIZ(13);
  @$pb.TagNumber(2314)
  set rtaOif($core.int value) => $_setUnsignedInt32(13, value);
  @$pb.TagNumber(2314)
  $core.bool hasRtaOif() => $_has(13);
  @$pb.TagNumber(2314)
  void clearRtaOif() => $_clearField(2314);

  @$pb.TagNumber(2315)
  $core.int get rtaIif => $_getIZ(14);
  @$pb.TagNumber(2315)
  set rtaIif($core.int value) => $_setUnsignedInt32(14, value);
  @$pb.TagNumber(2315)
  $core.bool hasRtaIif() => $_has(14);
  @$pb.TagNumber(2315)
  void clearRtaIif() => $_clearField(2315);

  @$pb.TagNumber(2316)
  $core.int get rtaPriority => $_getIZ(15);
  @$pb.TagNumber(2316)
  set rtaPriority($core.int value) => $_setUnsignedInt32(15, value);
  @$pb.TagNumber(2316)
  $core.bool hasRtaPriority() => $_has(15);
  @$pb.TagNumber(2316)
  void clearRtaPriority() => $_clearField(2316);

  @$pb.TagNumber(2317)
  $core.bool get hasRtaPriority_2317 => $_getBF(16);
  @$pb.TagNumber(2317)
  set hasRtaPriority_2317($core.bool value) => $_setBool(16, value);
  @$pb.TagNumber(2317)
  $core.bool hasHasRtaPriority_2317() => $_has(16);
  @$pb.TagNumber(2317)
  void clearHasRtaPriority_2317() => $_clearField(2317);

  @$pb.TagNumber(2318)
  $core.int get rtaPref => $_getIZ(17);
  @$pb.TagNumber(2318)
  set rtaPref($core.int value) => $_setUnsignedInt32(17, value);
  @$pb.TagNumber(2318)
  $core.bool hasRtaPref() => $_has(17);
  @$pb.TagNumber(2318)
  void clearRtaPref() => $_clearField(2318);

  @$pb.TagNumber(2319)
  $core.bool get hasRtaPref_2319 => $_getBF(18);
  @$pb.TagNumber(2319)
  set hasRtaPref_2319($core.bool value) => $_setBool(18, value);
  @$pb.TagNumber(2319)
  $core.bool hasHasRtaPref_2319() => $_has(18);
  @$pb.TagNumber(2319)
  void clearHasRtaPref_2319() => $_clearField(2319);

  @$pb.TagNumber(2320)
  $core.int get rtaMark => $_getIZ(19);
  @$pb.TagNumber(2320)
  set rtaMark($core.int value) => $_setUnsignedInt32(19, value);
  @$pb.TagNumber(2320)
  $core.bool hasRtaMark() => $_has(19);
  @$pb.TagNumber(2320)
  void clearRtaMark() => $_clearField(2320);

  @$pb.TagNumber(2321)
  $core.int get rtaUid => $_getIZ(20);
  @$pb.TagNumber(2321)
  set rtaUid($core.int value) => $_setUnsignedInt32(20, value);
  @$pb.TagNumber(2321)
  $core.bool hasRtaUid() => $_has(20);
  @$pb.TagNumber(2321)
  void clearRtaUid() => $_clearField(2321);

  @$pb.TagNumber(2322)
  $core.bool get hasRtaUid_2322 => $_getBF(21);
  @$pb.TagNumber(2322)
  set hasRtaUid_2322($core.bool value) => $_setBool(21, value);
  @$pb.TagNumber(2322)
  $core.bool hasHasRtaUid_2322() => $_has(21);
  @$pb.TagNumber(2322)
  void clearHasRtaUid_2322() => $_clearField(2322);

  @$pb.TagNumber(2323)
  $core.int get rtaFlow => $_getIZ(22);
  @$pb.TagNumber(2323)
  set rtaFlow($core.int value) => $_setUnsignedInt32(22, value);
  @$pb.TagNumber(2323)
  $core.bool hasRtaFlow() => $_has(22);
  @$pb.TagNumber(2323)
  void clearRtaFlow() => $_clearField(2323);

  @$pb.TagNumber(2324)
  $core.bool get hasRtaFlow_2324 => $_getBF(23);
  @$pb.TagNumber(2324)
  set hasRtaFlow_2324($core.bool value) => $_setBool(23, value);
  @$pb.TagNumber(2324)
  $core.bool hasHasRtaFlow_2324() => $_has(23);
  @$pb.TagNumber(2324)
  void clearHasRtaFlow_2324() => $_clearField(2324);

  @$pb.TagNumber(2325)
  $fixnum.Int64 get rtaExpires => $_getI64(24);
  @$pb.TagNumber(2325)
  set rtaExpires($fixnum.Int64 value) => $_setInt64(24, value);
  @$pb.TagNumber(2325)
  $core.bool hasRtaExpires() => $_has(24);
  @$pb.TagNumber(2325)
  void clearRtaExpires() => $_clearField(2325);

  @$pb.TagNumber(2326)
  $core.bool get hasRtaExpires_2326 => $_getBF(25);
  @$pb.TagNumber(2326)
  set hasRtaExpires_2326($core.bool value) => $_setBool(25, value);
  @$pb.TagNumber(2326)
  $core.bool hasHasRtaExpires_2326() => $_has(25);
  @$pb.TagNumber(2326)
  void clearHasRtaExpires_2326() => $_clearField(2326);

  @$pb.TagNumber(2327)
  $core.int get rtaTtlPropagate => $_getIZ(26);
  @$pb.TagNumber(2327)
  set rtaTtlPropagate($core.int value) => $_setUnsignedInt32(26, value);
  @$pb.TagNumber(2327)
  $core.bool hasRtaTtlPropagate() => $_has(26);
  @$pb.TagNumber(2327)
  void clearRtaTtlPropagate() => $_clearField(2327);

  @$pb.TagNumber(2328)
  $core.bool get hasRtaTtlPropagate_2328 => $_getBF(27);
  @$pb.TagNumber(2328)
  set hasRtaTtlPropagate_2328($core.bool value) => $_setBool(27, value);
  @$pb.TagNumber(2328)
  $core.bool hasHasRtaTtlPropagate_2328() => $_has(27);
  @$pb.TagNumber(2328)
  void clearHasRtaTtlPropagate_2328() => $_clearField(2328);

  @$pb.TagNumber(2329)
  $core.int get rtaNhId => $_getIZ(28);
  @$pb.TagNumber(2329)
  set rtaNhId($core.int value) => $_setUnsignedInt32(28, value);
  @$pb.TagNumber(2329)
  $core.bool hasRtaNhId() => $_has(28);
  @$pb.TagNumber(2329)
  void clearRtaNhId() => $_clearField(2329);

  @$pb.TagNumber(2330)
  $core.bool get hasRtaMultipath => $_getBF(29);
  @$pb.TagNumber(2330)
  set hasRtaMultipath($core.bool value) => $_setBool(29, value);
  @$pb.TagNumber(2330)
  $core.bool hasHasRtaMultipath() => $_has(29);
  @$pb.TagNumber(2330)
  void clearHasRtaMultipath() => $_clearField(2330);

  @$pb.TagNumber(2331)
  $core.bool get hasRtaVia => $_getBF(30);
  @$pb.TagNumber(2331)
  set hasRtaVia($core.bool value) => $_setBool(30, value);
  @$pb.TagNumber(2331)
  $core.bool hasHasRtaVia() => $_has(30);
  @$pb.TagNumber(2331)
  void clearHasRtaVia() => $_clearField(2331);

  @$pb.TagNumber(2332)
  $core.bool get hasRtaMetrics => $_getBF(31);
  @$pb.TagNumber(2332)
  set hasRtaMetrics($core.bool value) => $_setBool(31, value);
  @$pb.TagNumber(2332)
  $core.bool hasHasRtaMetrics() => $_has(31);
  @$pb.TagNumber(2332)
  void clearHasRtaMetrics() => $_clearField(2332);

  @$pb.TagNumber(2333)
  $core.bool get hasRtaCacheinfo => $_getBF(32);
  @$pb.TagNumber(2333)
  set hasRtaCacheinfo($core.bool value) => $_setBool(32, value);
  @$pb.TagNumber(2333)
  $core.bool hasHasRtaCacheinfo() => $_has(32);
  @$pb.TagNumber(2333)
  void clearHasRtaCacheinfo() => $_clearField(2333);

  @$pb.TagNumber(2334)
  $core.bool get hasRtaMfcStats => $_getBF(33);
  @$pb.TagNumber(2334)
  set hasRtaMfcStats($core.bool value) => $_setBool(33, value);
  @$pb.TagNumber(2334)
  $core.bool hasHasRtaMfcStats() => $_has(33);
  @$pb.TagNumber(2334)
  void clearHasRtaMfcStats() => $_clearField(2334);

  @$pb.TagNumber(2335)
  $core.bool get hasRtaNewdst => $_getBF(34);
  @$pb.TagNumber(2335)
  set hasRtaNewdst($core.bool value) => $_setBool(34, value);
  @$pb.TagNumber(2335)
  $core.bool hasHasRtaNewdst() => $_has(34);
  @$pb.TagNumber(2335)
  void clearHasRtaNewdst() => $_clearField(2335);

  @$pb.TagNumber(2336)
  $core.bool get hasRtaEncap => $_getBF(35);
  @$pb.TagNumber(2336)
  set hasRtaEncap($core.bool value) => $_setBool(35, value);
  @$pb.TagNumber(2336)
  $core.bool hasHasRtaEncap() => $_has(35);
  @$pb.TagNumber(2336)
  void clearHasRtaEncap() => $_clearField(2336);
}

/// NeighEvent is an RTM_NEWNEIGH/RTM_DELNEIGH notification: the ndmsg block
/// (struct ndmsg, neighbour.h; enum NDA_*, neighbour.h).
class NeighEvent extends $pb.GeneratedMessage {
  factory NeighEvent({
    $core.int? ndmFamily,
    $core.int? ndmIfindex,
    $core.int? ndmState,
    $core.int? ndmFlags,
    $core.int? ndmType,
    $core.List<$core.int>? ndaDst,
    $core.List<$core.int>? ndaLladdr,
    $core.int? ndaFlagsExt,
    $core.bool? hasNdaCacheinfo,
    $core.int? ndaConfirmed,
    $core.int? ndaUsed,
    $core.int? ndaUpdated,
    $core.int? ndaRefcnt,
    $core.int? ndaProbes,
    $core.bool? hasNdaProbes_2419,
    $core.int? ndaMaster,
    $core.bool? hasNdaMaster_2421,
    $core.int? ndaVlan,
    $core.bool? hasNdaVlan_2423,
    $core.int? ndaPort,
    $core.bool? hasNdaPort_2425,
    $core.int? ndaVni,
    $core.bool? hasNdaVni_2427,
    $core.int? ndaSrcVni,
    $core.bool? hasNdaSrcVni_2429,
    $core.int? ndaIfindex,
    $core.bool? hasNdaIfindex_2431,
    $core.int? ndaNhId,
    $core.bool? hasNdaNhId_2433,
    $core.int? ndaFdbNotify,
    $core.bool? hasNdaFdbNotify_2435,
    $core.bool? ndaFdbDontRefresh,
    $core.int? ndaProtocol,
    $core.bool? hasNdaProtocol_2438,
    $core.int? ndaLinkNetnsid,
    $core.bool? hasNdaLinkNetnsid_2440,
  }) {
    final result = NeighEvent._();
    if (ndmFamily != null) result.ndmFamily = ndmFamily;
    if (ndmIfindex != null) result.ndmIfindex = ndmIfindex;
    if (ndmState != null) result.ndmState = ndmState;
    if (ndmFlags != null) result.ndmFlags = ndmFlags;
    if (ndmType != null) result.ndmType = ndmType;
    if (ndaDst != null) result.ndaDst = ndaDst;
    if (ndaLladdr != null) result.ndaLladdr = ndaLladdr;
    if (ndaFlagsExt != null) result.ndaFlagsExt = ndaFlagsExt;
    if (hasNdaCacheinfo != null) result.hasNdaCacheinfo = hasNdaCacheinfo;
    if (ndaConfirmed != null) result.ndaConfirmed = ndaConfirmed;
    if (ndaUsed != null) result.ndaUsed = ndaUsed;
    if (ndaUpdated != null) result.ndaUpdated = ndaUpdated;
    if (ndaRefcnt != null) result.ndaRefcnt = ndaRefcnt;
    if (ndaProbes != null) result.ndaProbes = ndaProbes;
    if (hasNdaProbes_2419 != null) result.hasNdaProbes_2419 = hasNdaProbes_2419;
    if (ndaMaster != null) result.ndaMaster = ndaMaster;
    if (hasNdaMaster_2421 != null) result.hasNdaMaster_2421 = hasNdaMaster_2421;
    if (ndaVlan != null) result.ndaVlan = ndaVlan;
    if (hasNdaVlan_2423 != null) result.hasNdaVlan_2423 = hasNdaVlan_2423;
    if (ndaPort != null) result.ndaPort = ndaPort;
    if (hasNdaPort_2425 != null) result.hasNdaPort_2425 = hasNdaPort_2425;
    if (ndaVni != null) result.ndaVni = ndaVni;
    if (hasNdaVni_2427 != null) result.hasNdaVni_2427 = hasNdaVni_2427;
    if (ndaSrcVni != null) result.ndaSrcVni = ndaSrcVni;
    if (hasNdaSrcVni_2429 != null) result.hasNdaSrcVni_2429 = hasNdaSrcVni_2429;
    if (ndaIfindex != null) result.ndaIfindex = ndaIfindex;
    if (hasNdaIfindex_2431 != null)
      result.hasNdaIfindex_2431 = hasNdaIfindex_2431;
    if (ndaNhId != null) result.ndaNhId = ndaNhId;
    if (hasNdaNhId_2433 != null) result.hasNdaNhId_2433 = hasNdaNhId_2433;
    if (ndaFdbNotify != null) result.ndaFdbNotify = ndaFdbNotify;
    if (hasNdaFdbNotify_2435 != null)
      result.hasNdaFdbNotify_2435 = hasNdaFdbNotify_2435;
    if (ndaFdbDontRefresh != null) result.ndaFdbDontRefresh = ndaFdbDontRefresh;
    if (ndaProtocol != null) result.ndaProtocol = ndaProtocol;
    if (hasNdaProtocol_2438 != null)
      result.hasNdaProtocol_2438 = hasNdaProtocol_2438;
    if (ndaLinkNetnsid != null) result.ndaLinkNetnsid = ndaLinkNetnsid;
    if (hasNdaLinkNetnsid_2440 != null)
      result.hasNdaLinkNetnsid_2440 = hasNdaLinkNetnsid_2440;
    return result;
  }

  NeighEvent._();

  factory NeighEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      NeighEvent()..mergeFromBuffer(data, registry);
  factory NeighEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      NeighEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'NeighEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'xtcp_netlink_events.v1'),
      createEmptyInstance: NeighEvent.$_createMessage)
    ..aI(2400, _omitFieldNames ? '' : 'ndmFamily',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2401, _omitFieldNames ? '' : 'ndmIfindex')
    ..aI(2402, _omitFieldNames ? '' : 'ndmState',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2403, _omitFieldNames ? '' : 'ndmFlags',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2404, _omitFieldNames ? '' : 'ndmType', fieldType: $pb.PbFieldType.OU3)
    ..a<$core.List<$core.int>>(
        2410, _omitFieldNames ? '' : 'ndaDst', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2411, _omitFieldNames ? '' : 'ndaLladdr', $pb.PbFieldType.OY)
    ..aI(2412, _omitFieldNames ? '' : 'ndaFlagsExt',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2413, _omitFieldNames ? '' : 'hasNdaCacheinfo')
    ..aI(2414, _omitFieldNames ? '' : 'ndaConfirmed',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2415, _omitFieldNames ? '' : 'ndaUsed', fieldType: $pb.PbFieldType.OU3)
    ..aI(2416, _omitFieldNames ? '' : 'ndaUpdated',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2417, _omitFieldNames ? '' : 'ndaRefcnt',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2418, _omitFieldNames ? '' : 'ndaProbes',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2419, _omitFieldNames ? '' : 'hasNdaProbes')
    ..aI(2420, _omitFieldNames ? '' : 'ndaMaster',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2421, _omitFieldNames ? '' : 'hasNdaMaster')
    ..aI(2422, _omitFieldNames ? '' : 'ndaVlan', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2423, _omitFieldNames ? '' : 'hasNdaVlan')
    ..aI(2424, _omitFieldNames ? '' : 'ndaPort', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2425, _omitFieldNames ? '' : 'hasNdaPort')
    ..aI(2426, _omitFieldNames ? '' : 'ndaVni', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2427, _omitFieldNames ? '' : 'hasNdaVni')
    ..aI(2428, _omitFieldNames ? '' : 'ndaSrcVni',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2429, _omitFieldNames ? '' : 'hasNdaSrcVni')
    ..aI(2430, _omitFieldNames ? '' : 'ndaIfindex',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2431, _omitFieldNames ? '' : 'hasNdaIfindex')
    ..aI(2432, _omitFieldNames ? '' : 'ndaNhId', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2433, _omitFieldNames ? '' : 'hasNdaNhId')
    ..aI(2434, _omitFieldNames ? '' : 'ndaFdbNotify',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2435, _omitFieldNames ? '' : 'hasNdaFdbNotify')
    ..aOB(2436, _omitFieldNames ? '' : 'ndaFdbDontRefresh')
    ..aI(2437, _omitFieldNames ? '' : 'ndaProtocol',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2438, _omitFieldNames ? '' : 'hasNdaProtocol')
    ..aI(2439, _omitFieldNames ? '' : 'ndaLinkNetnsid')
    ..aOB(2440, _omitFieldNames ? '' : 'hasNdaLinkNetnsid')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  NeighEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  NeighEvent copyWith(void Function(NeighEvent) updates) =>
      super.copyWith((message) => updates(message as NeighEvent)) as NeighEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use NeighEvent() / NeighEvent.new instead')
  static NeighEvent create() => NeighEvent._();
  static $pb.GeneratedMessage $_createMessage() => NeighEvent._();
  @$core.override
  NeighEvent createEmptyInstance() => NeighEvent._();
  @$core.pragma('dart2js:noInline')
  static NeighEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<NeighEvent>(NeighEvent.$_createMessage);
  static NeighEvent? _defaultInstance;

  /// ---- ndmsg (2400s, neighbour.h) -------------------------------------------
  /// Free: 2405-2409, 2441+.
  @$pb.TagNumber(2400)
  $core.int get ndmFamily => $_getIZ(0);
  @$pb.TagNumber(2400)
  set ndmFamily($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(2400)
  $core.bool hasNdmFamily() => $_has(0);
  @$pb.TagNumber(2400)
  void clearNdmFamily() => $_clearField(2400);

  @$pb.TagNumber(2401)
  $core.int get ndmIfindex => $_getIZ(1);
  @$pb.TagNumber(2401)
  set ndmIfindex($core.int value) => $_setSignedInt32(1, value);
  @$pb.TagNumber(2401)
  $core.bool hasNdmIfindex() => $_has(1);
  @$pb.TagNumber(2401)
  void clearNdmIfindex() => $_clearField(2401);

  @$pb.TagNumber(2402)
  $core.int get ndmState => $_getIZ(2);
  @$pb.TagNumber(2402)
  set ndmState($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(2402)
  $core.bool hasNdmState() => $_has(2);
  @$pb.TagNumber(2402)
  void clearNdmState() => $_clearField(2402);

  @$pb.TagNumber(2403)
  $core.int get ndmFlags => $_getIZ(3);
  @$pb.TagNumber(2403)
  set ndmFlags($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(2403)
  $core.bool hasNdmFlags() => $_has(3);
  @$pb.TagNumber(2403)
  void clearNdmFlags() => $_clearField(2403);

  @$pb.TagNumber(2404)
  $core.int get ndmType => $_getIZ(4);
  @$pb.TagNumber(2404)
  set ndmType($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(2404)
  $core.bool hasNdmType() => $_has(4);
  @$pb.TagNumber(2404)
  void clearNdmType() => $_clearField(2404);

  /// ---- NDA_* attributes (2410s, neighbour.h enum) -----------------------------
  @$pb.TagNumber(2410)
  $core.List<$core.int> get ndaDst => $_getN(5);
  @$pb.TagNumber(2410)
  set ndaDst($core.List<$core.int> value) => $_setBytes(5, value);
  @$pb.TagNumber(2410)
  $core.bool hasNdaDst() => $_has(5);
  @$pb.TagNumber(2410)
  void clearNdaDst() => $_clearField(2410);

  @$pb.TagNumber(2411)
  $core.List<$core.int> get ndaLladdr => $_getN(6);
  @$pb.TagNumber(2411)
  set ndaLladdr($core.List<$core.int> value) => $_setBytes(6, value);
  @$pb.TagNumber(2411)
  $core.bool hasNdaLladdr() => $_has(6);
  @$pb.TagNumber(2411)
  void clearNdaLladdr() => $_clearField(2411);

  @$pb.TagNumber(2412)
  $core.int get ndaFlagsExt => $_getIZ(7);
  @$pb.TagNumber(2412)
  set ndaFlagsExt($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(2412)
  $core.bool hasNdaFlagsExt() => $_has(7);
  @$pb.TagNumber(2412)
  void clearNdaFlagsExt() => $_clearField(2412);

  @$pb.TagNumber(2413)
  $core.bool get hasNdaCacheinfo => $_getBF(8);
  @$pb.TagNumber(2413)
  set hasNdaCacheinfo($core.bool value) => $_setBool(8, value);
  @$pb.TagNumber(2413)
  $core.bool hasHasNdaCacheinfo() => $_has(8);
  @$pb.TagNumber(2413)
  void clearHasNdaCacheinfo() => $_clearField(2413);

  @$pb.TagNumber(2414)
  $core.int get ndaConfirmed => $_getIZ(9);
  @$pb.TagNumber(2414)
  set ndaConfirmed($core.int value) => $_setUnsignedInt32(9, value);
  @$pb.TagNumber(2414)
  $core.bool hasNdaConfirmed() => $_has(9);
  @$pb.TagNumber(2414)
  void clearNdaConfirmed() => $_clearField(2414);

  @$pb.TagNumber(2415)
  $core.int get ndaUsed => $_getIZ(10);
  @$pb.TagNumber(2415)
  set ndaUsed($core.int value) => $_setUnsignedInt32(10, value);
  @$pb.TagNumber(2415)
  $core.bool hasNdaUsed() => $_has(10);
  @$pb.TagNumber(2415)
  void clearNdaUsed() => $_clearField(2415);

  @$pb.TagNumber(2416)
  $core.int get ndaUpdated => $_getIZ(11);
  @$pb.TagNumber(2416)
  set ndaUpdated($core.int value) => $_setUnsignedInt32(11, value);
  @$pb.TagNumber(2416)
  $core.bool hasNdaUpdated() => $_has(11);
  @$pb.TagNumber(2416)
  void clearNdaUpdated() => $_clearField(2416);

  @$pb.TagNumber(2417)
  $core.int get ndaRefcnt => $_getIZ(12);
  @$pb.TagNumber(2417)
  set ndaRefcnt($core.int value) => $_setUnsignedInt32(12, value);
  @$pb.TagNumber(2417)
  $core.bool hasNdaRefcnt() => $_has(12);
  @$pb.TagNumber(2417)
  void clearNdaRefcnt() => $_clearField(2417);

  @$pb.TagNumber(2418)
  $core.int get ndaProbes => $_getIZ(13);
  @$pb.TagNumber(2418)
  set ndaProbes($core.int value) => $_setUnsignedInt32(13, value);
  @$pb.TagNumber(2418)
  $core.bool hasNdaProbes() => $_has(13);
  @$pb.TagNumber(2418)
  void clearNdaProbes() => $_clearField(2418);

  @$pb.TagNumber(2419)
  $core.bool get hasNdaProbes_2419 => $_getBF(14);
  @$pb.TagNumber(2419)
  set hasNdaProbes_2419($core.bool value) => $_setBool(14, value);
  @$pb.TagNumber(2419)
  $core.bool hasHasNdaProbes_2419() => $_has(14);
  @$pb.TagNumber(2419)
  void clearHasNdaProbes_2419() => $_clearField(2419);

  @$pb.TagNumber(2420)
  $core.int get ndaMaster => $_getIZ(15);
  @$pb.TagNumber(2420)
  set ndaMaster($core.int value) => $_setUnsignedInt32(15, value);
  @$pb.TagNumber(2420)
  $core.bool hasNdaMaster() => $_has(15);
  @$pb.TagNumber(2420)
  void clearNdaMaster() => $_clearField(2420);

  @$pb.TagNumber(2421)
  $core.bool get hasNdaMaster_2421 => $_getBF(16);
  @$pb.TagNumber(2421)
  set hasNdaMaster_2421($core.bool value) => $_setBool(16, value);
  @$pb.TagNumber(2421)
  $core.bool hasHasNdaMaster_2421() => $_has(16);
  @$pb.TagNumber(2421)
  void clearHasNdaMaster_2421() => $_clearField(2421);

  @$pb.TagNumber(2422)
  $core.int get ndaVlan => $_getIZ(17);
  @$pb.TagNumber(2422)
  set ndaVlan($core.int value) => $_setUnsignedInt32(17, value);
  @$pb.TagNumber(2422)
  $core.bool hasNdaVlan() => $_has(17);
  @$pb.TagNumber(2422)
  void clearNdaVlan() => $_clearField(2422);

  @$pb.TagNumber(2423)
  $core.bool get hasNdaVlan_2423 => $_getBF(18);
  @$pb.TagNumber(2423)
  set hasNdaVlan_2423($core.bool value) => $_setBool(18, value);
  @$pb.TagNumber(2423)
  $core.bool hasHasNdaVlan_2423() => $_has(18);
  @$pb.TagNumber(2423)
  void clearHasNdaVlan_2423() => $_clearField(2423);

  @$pb.TagNumber(2424)
  $core.int get ndaPort => $_getIZ(19);
  @$pb.TagNumber(2424)
  set ndaPort($core.int value) => $_setUnsignedInt32(19, value);
  @$pb.TagNumber(2424)
  $core.bool hasNdaPort() => $_has(19);
  @$pb.TagNumber(2424)
  void clearNdaPort() => $_clearField(2424);

  @$pb.TagNumber(2425)
  $core.bool get hasNdaPort_2425 => $_getBF(20);
  @$pb.TagNumber(2425)
  set hasNdaPort_2425($core.bool value) => $_setBool(20, value);
  @$pb.TagNumber(2425)
  $core.bool hasHasNdaPort_2425() => $_has(20);
  @$pb.TagNumber(2425)
  void clearHasNdaPort_2425() => $_clearField(2425);

  @$pb.TagNumber(2426)
  $core.int get ndaVni => $_getIZ(21);
  @$pb.TagNumber(2426)
  set ndaVni($core.int value) => $_setUnsignedInt32(21, value);
  @$pb.TagNumber(2426)
  $core.bool hasNdaVni() => $_has(21);
  @$pb.TagNumber(2426)
  void clearNdaVni() => $_clearField(2426);

  @$pb.TagNumber(2427)
  $core.bool get hasNdaVni_2427 => $_getBF(22);
  @$pb.TagNumber(2427)
  set hasNdaVni_2427($core.bool value) => $_setBool(22, value);
  @$pb.TagNumber(2427)
  $core.bool hasHasNdaVni_2427() => $_has(22);
  @$pb.TagNumber(2427)
  void clearHasNdaVni_2427() => $_clearField(2427);

  @$pb.TagNumber(2428)
  $core.int get ndaSrcVni => $_getIZ(23);
  @$pb.TagNumber(2428)
  set ndaSrcVni($core.int value) => $_setUnsignedInt32(23, value);
  @$pb.TagNumber(2428)
  $core.bool hasNdaSrcVni() => $_has(23);
  @$pb.TagNumber(2428)
  void clearNdaSrcVni() => $_clearField(2428);

  @$pb.TagNumber(2429)
  $core.bool get hasNdaSrcVni_2429 => $_getBF(24);
  @$pb.TagNumber(2429)
  set hasNdaSrcVni_2429($core.bool value) => $_setBool(24, value);
  @$pb.TagNumber(2429)
  $core.bool hasHasNdaSrcVni_2429() => $_has(24);
  @$pb.TagNumber(2429)
  void clearHasNdaSrcVni_2429() => $_clearField(2429);

  @$pb.TagNumber(2430)
  $core.int get ndaIfindex => $_getIZ(25);
  @$pb.TagNumber(2430)
  set ndaIfindex($core.int value) => $_setUnsignedInt32(25, value);
  @$pb.TagNumber(2430)
  $core.bool hasNdaIfindex() => $_has(25);
  @$pb.TagNumber(2430)
  void clearNdaIfindex() => $_clearField(2430);

  @$pb.TagNumber(2431)
  $core.bool get hasNdaIfindex_2431 => $_getBF(26);
  @$pb.TagNumber(2431)
  set hasNdaIfindex_2431($core.bool value) => $_setBool(26, value);
  @$pb.TagNumber(2431)
  $core.bool hasHasNdaIfindex_2431() => $_has(26);
  @$pb.TagNumber(2431)
  void clearHasNdaIfindex_2431() => $_clearField(2431);

  @$pb.TagNumber(2432)
  $core.int get ndaNhId => $_getIZ(27);
  @$pb.TagNumber(2432)
  set ndaNhId($core.int value) => $_setUnsignedInt32(27, value);
  @$pb.TagNumber(2432)
  $core.bool hasNdaNhId() => $_has(27);
  @$pb.TagNumber(2432)
  void clearNdaNhId() => $_clearField(2432);

  @$pb.TagNumber(2433)
  $core.bool get hasNdaNhId_2433 => $_getBF(28);
  @$pb.TagNumber(2433)
  set hasNdaNhId_2433($core.bool value) => $_setBool(28, value);
  @$pb.TagNumber(2433)
  $core.bool hasHasNdaNhId_2433() => $_has(28);
  @$pb.TagNumber(2433)
  void clearHasNdaNhId_2433() => $_clearField(2433);

  @$pb.TagNumber(2434)
  $core.int get ndaFdbNotify => $_getIZ(29);
  @$pb.TagNumber(2434)
  set ndaFdbNotify($core.int value) => $_setUnsignedInt32(29, value);
  @$pb.TagNumber(2434)
  $core.bool hasNdaFdbNotify() => $_has(29);
  @$pb.TagNumber(2434)
  void clearNdaFdbNotify() => $_clearField(2434);

  @$pb.TagNumber(2435)
  $core.bool get hasNdaFdbNotify_2435 => $_getBF(30);
  @$pb.TagNumber(2435)
  set hasNdaFdbNotify_2435($core.bool value) => $_setBool(30, value);
  @$pb.TagNumber(2435)
  $core.bool hasHasNdaFdbNotify_2435() => $_has(30);
  @$pb.TagNumber(2435)
  void clearHasNdaFdbNotify_2435() => $_clearField(2435);

  @$pb.TagNumber(2436)
  $core.bool get ndaFdbDontRefresh => $_getBF(31);
  @$pb.TagNumber(2436)
  set ndaFdbDontRefresh($core.bool value) => $_setBool(31, value);
  @$pb.TagNumber(2436)
  $core.bool hasNdaFdbDontRefresh() => $_has(31);
  @$pb.TagNumber(2436)
  void clearNdaFdbDontRefresh() => $_clearField(2436);

  @$pb.TagNumber(2437)
  $core.int get ndaProtocol => $_getIZ(32);
  @$pb.TagNumber(2437)
  set ndaProtocol($core.int value) => $_setUnsignedInt32(32, value);
  @$pb.TagNumber(2437)
  $core.bool hasNdaProtocol() => $_has(32);
  @$pb.TagNumber(2437)
  void clearNdaProtocol() => $_clearField(2437);

  @$pb.TagNumber(2438)
  $core.bool get hasNdaProtocol_2438 => $_getBF(33);
  @$pb.TagNumber(2438)
  set hasNdaProtocol_2438($core.bool value) => $_setBool(33, value);
  @$pb.TagNumber(2438)
  $core.bool hasHasNdaProtocol_2438() => $_has(33);
  @$pb.TagNumber(2438)
  void clearHasNdaProtocol_2438() => $_clearField(2438);

  @$pb.TagNumber(2439)
  $core.int get ndaLinkNetnsid => $_getIZ(34);
  @$pb.TagNumber(2439)
  set ndaLinkNetnsid($core.int value) => $_setSignedInt32(34, value);
  @$pb.TagNumber(2439)
  $core.bool hasNdaLinkNetnsid() => $_has(34);
  @$pb.TagNumber(2439)
  void clearNdaLinkNetnsid() => $_clearField(2439);

  @$pb.TagNumber(2440)
  $core.bool get hasNdaLinkNetnsid_2440 => $_getBF(35);
  @$pb.TagNumber(2440)
  set hasNdaLinkNetnsid_2440($core.bool value) => $_setBool(35, value);
  @$pb.TagNumber(2440)
  $core.bool hasHasNdaLinkNetnsid_2440() => $_has(35);
  @$pb.TagNumber(2440)
  void clearHasNdaLinkNetnsid_2440() => $_clearField(2440);
}

/// RuleEvent is an RTM_NEWRULE/RTM_DELRULE notification: the fib_rule_hdr
/// block (struct fib_rule_hdr, fib_rules.h; enum FRA_*, fib_rules.h). Table is
/// frh_get_table's result — FRA_TABLE when present, else the 8-bit header
/// field, kept beside raw_table so the two can disagree above 255.
class RuleEvent extends $pb.GeneratedMessage {
  factory RuleEvent({
    $core.int? family,
    $core.int? srcLen,
    $core.int? dstLen,
    $core.int? tos,
    $core.int? action,
    $core.int? flags,
    $core.int? table,
    $core.int? rawTable,
    $core.int? fraPriority,
    $core.bool? hasFraPriority_2511,
    $core.List<$core.int>? fraSrc,
    $core.List<$core.int>? fraDst,
    $core.int? fraFwmark,
    $core.bool? hasFraFwmark_2515,
    $core.int? fraFwmask,
    $core.bool? hasFraFwmask_2517,
    $core.String? fraIifname,
    $core.bool? hasFraIifname_2519,
    $core.String? fraOifname,
    $core.bool? hasFraOifname_2521,
    $core.int? fraL3mdev,
    $core.bool? hasFraL3mdev_2523,
    $core.int? fraUidRangeStart,
    $core.int? fraUidRangeEnd,
    $core.bool? hasFraUidRange,
    $core.int? fraIpProto,
    $core.bool? hasFraIpProto_2528,
    $core.int? fraSportRangeStart,
    $core.int? fraSportRangeEnd,
    $core.bool? hasFraSportRange,
    $core.int? fraSportMask,
    $core.bool? hasFraSportMask_2533,
    $core.int? fraDportRangeStart,
    $core.int? fraDportRangeEnd,
    $core.bool? hasFraDportRange,
    $core.int? fraDportMask,
    $core.bool? hasFraDportMask_2538,
    $fixnum.Int64? fraTunId,
    $core.bool? hasFraTunId_2540,
    $core.int? fraSuppressPrefixlen,
    $core.bool? hasFraSuppressPrefixlen_2542,
    $core.int? fraSuppressIfgroup,
    $core.bool? hasFraSuppressIfgroup_2544,
    $core.int? fraFlow,
    $core.bool? hasFraFlow_2546,
    $core.List<$core.int>? rtaGateway,
    $core.bool? hasRtaGateway_2548,
    $core.int? fraGoto,
    $core.bool? hasFraGoto_2550,
    $core.int? fraProtocol,
    $core.bool? hasFraProtocol_2552,
    $core.int? fraDscp,
    $core.bool? hasFraDscp_2554,
    $core.int? fraDscpMask,
    $core.bool? hasFraDscpMask_2556,
    $core.int? fraFlowlabel,
    $core.bool? hasFraFlowlabel_2558,
    $core.int? fraFlowlabelMask,
    $core.bool? hasFraFlowlabelMask_2560,
  }) {
    final result = RuleEvent._();
    if (family != null) result.family = family;
    if (srcLen != null) result.srcLen = srcLen;
    if (dstLen != null) result.dstLen = dstLen;
    if (tos != null) result.tos = tos;
    if (action != null) result.action = action;
    if (flags != null) result.flags = flags;
    if (table != null) result.table = table;
    if (rawTable != null) result.rawTable = rawTable;
    if (fraPriority != null) result.fraPriority = fraPriority;
    if (hasFraPriority_2511 != null)
      result.hasFraPriority_2511 = hasFraPriority_2511;
    if (fraSrc != null) result.fraSrc = fraSrc;
    if (fraDst != null) result.fraDst = fraDst;
    if (fraFwmark != null) result.fraFwmark = fraFwmark;
    if (hasFraFwmark_2515 != null) result.hasFraFwmark_2515 = hasFraFwmark_2515;
    if (fraFwmask != null) result.fraFwmask = fraFwmask;
    if (hasFraFwmask_2517 != null) result.hasFraFwmask_2517 = hasFraFwmask_2517;
    if (fraIifname != null) result.fraIifname = fraIifname;
    if (hasFraIifname_2519 != null)
      result.hasFraIifname_2519 = hasFraIifname_2519;
    if (fraOifname != null) result.fraOifname = fraOifname;
    if (hasFraOifname_2521 != null)
      result.hasFraOifname_2521 = hasFraOifname_2521;
    if (fraL3mdev != null) result.fraL3mdev = fraL3mdev;
    if (hasFraL3mdev_2523 != null) result.hasFraL3mdev_2523 = hasFraL3mdev_2523;
    if (fraUidRangeStart != null) result.fraUidRangeStart = fraUidRangeStart;
    if (fraUidRangeEnd != null) result.fraUidRangeEnd = fraUidRangeEnd;
    if (hasFraUidRange != null) result.hasFraUidRange = hasFraUidRange;
    if (fraIpProto != null) result.fraIpProto = fraIpProto;
    if (hasFraIpProto_2528 != null)
      result.hasFraIpProto_2528 = hasFraIpProto_2528;
    if (fraSportRangeStart != null)
      result.fraSportRangeStart = fraSportRangeStart;
    if (fraSportRangeEnd != null) result.fraSportRangeEnd = fraSportRangeEnd;
    if (hasFraSportRange != null) result.hasFraSportRange = hasFraSportRange;
    if (fraSportMask != null) result.fraSportMask = fraSportMask;
    if (hasFraSportMask_2533 != null)
      result.hasFraSportMask_2533 = hasFraSportMask_2533;
    if (fraDportRangeStart != null)
      result.fraDportRangeStart = fraDportRangeStart;
    if (fraDportRangeEnd != null) result.fraDportRangeEnd = fraDportRangeEnd;
    if (hasFraDportRange != null) result.hasFraDportRange = hasFraDportRange;
    if (fraDportMask != null) result.fraDportMask = fraDportMask;
    if (hasFraDportMask_2538 != null)
      result.hasFraDportMask_2538 = hasFraDportMask_2538;
    if (fraTunId != null) result.fraTunId = fraTunId;
    if (hasFraTunId_2540 != null) result.hasFraTunId_2540 = hasFraTunId_2540;
    if (fraSuppressPrefixlen != null)
      result.fraSuppressPrefixlen = fraSuppressPrefixlen;
    if (hasFraSuppressPrefixlen_2542 != null)
      result.hasFraSuppressPrefixlen_2542 = hasFraSuppressPrefixlen_2542;
    if (fraSuppressIfgroup != null)
      result.fraSuppressIfgroup = fraSuppressIfgroup;
    if (hasFraSuppressIfgroup_2544 != null)
      result.hasFraSuppressIfgroup_2544 = hasFraSuppressIfgroup_2544;
    if (fraFlow != null) result.fraFlow = fraFlow;
    if (hasFraFlow_2546 != null) result.hasFraFlow_2546 = hasFraFlow_2546;
    if (rtaGateway != null) result.rtaGateway = rtaGateway;
    if (hasRtaGateway_2548 != null)
      result.hasRtaGateway_2548 = hasRtaGateway_2548;
    if (fraGoto != null) result.fraGoto = fraGoto;
    if (hasFraGoto_2550 != null) result.hasFraGoto_2550 = hasFraGoto_2550;
    if (fraProtocol != null) result.fraProtocol = fraProtocol;
    if (hasFraProtocol_2552 != null)
      result.hasFraProtocol_2552 = hasFraProtocol_2552;
    if (fraDscp != null) result.fraDscp = fraDscp;
    if (hasFraDscp_2554 != null) result.hasFraDscp_2554 = hasFraDscp_2554;
    if (fraDscpMask != null) result.fraDscpMask = fraDscpMask;
    if (hasFraDscpMask_2556 != null)
      result.hasFraDscpMask_2556 = hasFraDscpMask_2556;
    if (fraFlowlabel != null) result.fraFlowlabel = fraFlowlabel;
    if (hasFraFlowlabel_2558 != null)
      result.hasFraFlowlabel_2558 = hasFraFlowlabel_2558;
    if (fraFlowlabelMask != null) result.fraFlowlabelMask = fraFlowlabelMask;
    if (hasFraFlowlabelMask_2560 != null)
      result.hasFraFlowlabelMask_2560 = hasFraFlowlabelMask_2560;
    return result;
  }

  RuleEvent._();

  factory RuleEvent.fromBuffer($core.List<$core.int> data,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RuleEvent()..mergeFromBuffer(data, registry);
  factory RuleEvent.fromJson($core.String json,
          [$pb.ExtensionRegistry registry = $pb.ExtensionRegistry.EMPTY]) =>
      RuleEvent()..mergeFromJson(json, registry);

  static final $pb.BuilderInfo _i = $pb.BuilderInfo(
      _omitMessageNames ? '' : 'RuleEvent',
      package: const $pb.PackageName(
          _omitMessageNames ? '' : 'xtcp_netlink_events.v1'),
      createEmptyInstance: RuleEvent.$_createMessage)
    ..aI(2500, _omitFieldNames ? '' : 'family', fieldType: $pb.PbFieldType.OU3)
    ..aI(2501, _omitFieldNames ? '' : 'srcLen', fieldType: $pb.PbFieldType.OU3)
    ..aI(2502, _omitFieldNames ? '' : 'dstLen', fieldType: $pb.PbFieldType.OU3)
    ..aI(2503, _omitFieldNames ? '' : 'tos', fieldType: $pb.PbFieldType.OU3)
    ..aI(2504, _omitFieldNames ? '' : 'action', fieldType: $pb.PbFieldType.OU3)
    ..aI(2505, _omitFieldNames ? '' : 'flags', fieldType: $pb.PbFieldType.OU3)
    ..aI(2506, _omitFieldNames ? '' : 'table', fieldType: $pb.PbFieldType.OU3)
    ..aI(2507, _omitFieldNames ? '' : 'rawTable',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2510, _omitFieldNames ? '' : 'fraPriority',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2511, _omitFieldNames ? '' : 'hasFraPriority')
    ..a<$core.List<$core.int>>(
        2512, _omitFieldNames ? '' : 'fraSrc', $pb.PbFieldType.OY)
    ..a<$core.List<$core.int>>(
        2513, _omitFieldNames ? '' : 'fraDst', $pb.PbFieldType.OY)
    ..aI(2514, _omitFieldNames ? '' : 'fraFwmark',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2515, _omitFieldNames ? '' : 'hasFraFwmark')
    ..aI(2516, _omitFieldNames ? '' : 'fraFwmask',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2517, _omitFieldNames ? '' : 'hasFraFwmask')
    ..aOS(2518, _omitFieldNames ? '' : 'fraIifname')
    ..aOB(2519, _omitFieldNames ? '' : 'hasFraIifname')
    ..aOS(2520, _omitFieldNames ? '' : 'fraOifname')
    ..aOB(2521, _omitFieldNames ? '' : 'hasFraOifname')
    ..aI(2522, _omitFieldNames ? '' : 'fraL3mdev',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2523, _omitFieldNames ? '' : 'hasFraL3mdev')
    ..aI(2524, _omitFieldNames ? '' : 'fraUidRangeStart',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2525, _omitFieldNames ? '' : 'fraUidRangeEnd',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2526, _omitFieldNames ? '' : 'hasFraUidRange')
    ..aI(2527, _omitFieldNames ? '' : 'fraIpProto',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2528, _omitFieldNames ? '' : 'hasFraIpProto')
    ..aI(2529, _omitFieldNames ? '' : 'fraSportRangeStart',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2530, _omitFieldNames ? '' : 'fraSportRangeEnd',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2531, _omitFieldNames ? '' : 'hasFraSportRange')
    ..aI(2532, _omitFieldNames ? '' : 'fraSportMask',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2533, _omitFieldNames ? '' : 'hasFraSportMask')
    ..aI(2534, _omitFieldNames ? '' : 'fraDportRangeStart',
        fieldType: $pb.PbFieldType.OU3)
    ..aI(2535, _omitFieldNames ? '' : 'fraDportRangeEnd',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2536, _omitFieldNames ? '' : 'hasFraDportRange')
    ..aI(2537, _omitFieldNames ? '' : 'fraDportMask',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2538, _omitFieldNames ? '' : 'hasFraDportMask')
    ..a<$fixnum.Int64>(
        2539, _omitFieldNames ? '' : 'fraTunId', $pb.PbFieldType.OU6,
        defaultOrMaker: $fixnum.Int64.ZERO)
    ..aOB(2540, _omitFieldNames ? '' : 'hasFraTunId')
    ..aI(2541, _omitFieldNames ? '' : 'fraSuppressPrefixlen',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2542, _omitFieldNames ? '' : 'hasFraSuppressPrefixlen')
    ..aI(2543, _omitFieldNames ? '' : 'fraSuppressIfgroup',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2544, _omitFieldNames ? '' : 'hasFraSuppressIfgroup')
    ..aI(2545, _omitFieldNames ? '' : 'fraFlow', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2546, _omitFieldNames ? '' : 'hasFraFlow')
    ..a<$core.List<$core.int>>(
        2547, _omitFieldNames ? '' : 'rtaGateway', $pb.PbFieldType.OY)
    ..aOB(2548, _omitFieldNames ? '' : 'hasRtaGateway')
    ..aI(2549, _omitFieldNames ? '' : 'fraGoto', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2550, _omitFieldNames ? '' : 'hasFraGoto')
    ..aI(2551, _omitFieldNames ? '' : 'fraProtocol',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2552, _omitFieldNames ? '' : 'hasFraProtocol')
    ..aI(2553, _omitFieldNames ? '' : 'fraDscp', fieldType: $pb.PbFieldType.OU3)
    ..aOB(2554, _omitFieldNames ? '' : 'hasFraDscp')
    ..aI(2555, _omitFieldNames ? '' : 'fraDscpMask',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2556, _omitFieldNames ? '' : 'hasFraDscpMask')
    ..aI(2557, _omitFieldNames ? '' : 'fraFlowlabel',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2558, _omitFieldNames ? '' : 'hasFraFlowlabel')
    ..aI(2559, _omitFieldNames ? '' : 'fraFlowlabelMask',
        fieldType: $pb.PbFieldType.OU3)
    ..aOB(2560, _omitFieldNames ? '' : 'hasFraFlowlabelMask')
    ..hasRequiredFields = false;

  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RuleEvent clone() => deepCopy();
  @$core.Deprecated('See https://github.com/google/protobuf.dart/issues/998.')
  RuleEvent copyWith(void Function(RuleEvent) updates) =>
      super.copyWith((message) => updates(message as RuleEvent)) as RuleEvent;

  @$core.override
  $pb.BuilderInfo get info_ => _i;

  @$core.pragma('dart2js:noInline')
  @$core.Deprecated('Use RuleEvent() / RuleEvent.new instead')
  static RuleEvent create() => RuleEvent._();
  static $pb.GeneratedMessage $_createMessage() => RuleEvent._();
  @$core.override
  RuleEvent createEmptyInstance() => RuleEvent._();
  @$core.pragma('dart2js:noInline')
  static RuleEvent getDefault() => _defaultInstance ??=
      $pb.GeneratedMessage.$_defaultFor<RuleEvent>(RuleEvent.$_createMessage);
  static RuleEvent? _defaultInstance;

  /// ---- fib_rule_hdr (2500s, fib_rules.h) ------------------------------------
  /// Free: 2508-2509, 2560+.
  @$pb.TagNumber(2500)
  $core.int get family => $_getIZ(0);
  @$pb.TagNumber(2500)
  set family($core.int value) => $_setUnsignedInt32(0, value);
  @$pb.TagNumber(2500)
  $core.bool hasFamily() => $_has(0);
  @$pb.TagNumber(2500)
  void clearFamily() => $_clearField(2500);

  @$pb.TagNumber(2501)
  $core.int get srcLen => $_getIZ(1);
  @$pb.TagNumber(2501)
  set srcLen($core.int value) => $_setUnsignedInt32(1, value);
  @$pb.TagNumber(2501)
  $core.bool hasSrcLen() => $_has(1);
  @$pb.TagNumber(2501)
  void clearSrcLen() => $_clearField(2501);

  @$pb.TagNumber(2502)
  $core.int get dstLen => $_getIZ(2);
  @$pb.TagNumber(2502)
  set dstLen($core.int value) => $_setUnsignedInt32(2, value);
  @$pb.TagNumber(2502)
  $core.bool hasDstLen() => $_has(2);
  @$pb.TagNumber(2502)
  void clearDstLen() => $_clearField(2502);

  @$pb.TagNumber(2503)
  $core.int get tos => $_getIZ(3);
  @$pb.TagNumber(2503)
  set tos($core.int value) => $_setUnsignedInt32(3, value);
  @$pb.TagNumber(2503)
  $core.bool hasTos() => $_has(3);
  @$pb.TagNumber(2503)
  void clearTos() => $_clearField(2503);

  @$pb.TagNumber(2504)
  $core.int get action => $_getIZ(4);
  @$pb.TagNumber(2504)
  set action($core.int value) => $_setUnsignedInt32(4, value);
  @$pb.TagNumber(2504)
  $core.bool hasAction() => $_has(4);
  @$pb.TagNumber(2504)
  void clearAction() => $_clearField(2504);

  @$pb.TagNumber(2505)
  $core.int get flags => $_getIZ(5);
  @$pb.TagNumber(2505)
  set flags($core.int value) => $_setUnsignedInt32(5, value);
  @$pb.TagNumber(2505)
  $core.bool hasFlags() => $_has(5);
  @$pb.TagNumber(2505)
  void clearFlags() => $_clearField(2505);

  @$pb.TagNumber(2506)
  $core.int get table => $_getIZ(6);
  @$pb.TagNumber(2506)
  set table($core.int value) => $_setUnsignedInt32(6, value);
  @$pb.TagNumber(2506)
  $core.bool hasTable() => $_has(6);
  @$pb.TagNumber(2506)
  void clearTable() => $_clearField(2506);

  @$pb.TagNumber(2507)
  $core.int get rawTable => $_getIZ(7);
  @$pb.TagNumber(2507)
  set rawTable($core.int value) => $_setUnsignedInt32(7, value);
  @$pb.TagNumber(2507)
  $core.bool hasRawTable() => $_has(7);
  @$pb.TagNumber(2507)
  void clearRawTable() => $_clearField(2507);

  /// ---- FRA_* attributes (2510s, fib_rules.h enum) -----------------------------
  @$pb.TagNumber(2510)
  $core.int get fraPriority => $_getIZ(8);
  @$pb.TagNumber(2510)
  set fraPriority($core.int value) => $_setUnsignedInt32(8, value);
  @$pb.TagNumber(2510)
  $core.bool hasFraPriority() => $_has(8);
  @$pb.TagNumber(2510)
  void clearFraPriority() => $_clearField(2510);

  @$pb.TagNumber(2511)
  $core.bool get hasFraPriority_2511 => $_getBF(9);
  @$pb.TagNumber(2511)
  set hasFraPriority_2511($core.bool value) => $_setBool(9, value);
  @$pb.TagNumber(2511)
  $core.bool hasHasFraPriority_2511() => $_has(9);
  @$pb.TagNumber(2511)
  void clearHasFraPriority_2511() => $_clearField(2511);

  @$pb.TagNumber(2512)
  $core.List<$core.int> get fraSrc => $_getN(10);
  @$pb.TagNumber(2512)
  set fraSrc($core.List<$core.int> value) => $_setBytes(10, value);
  @$pb.TagNumber(2512)
  $core.bool hasFraSrc() => $_has(10);
  @$pb.TagNumber(2512)
  void clearFraSrc() => $_clearField(2512);

  @$pb.TagNumber(2513)
  $core.List<$core.int> get fraDst => $_getN(11);
  @$pb.TagNumber(2513)
  set fraDst($core.List<$core.int> value) => $_setBytes(11, value);
  @$pb.TagNumber(2513)
  $core.bool hasFraDst() => $_has(11);
  @$pb.TagNumber(2513)
  void clearFraDst() => $_clearField(2513);

  @$pb.TagNumber(2514)
  $core.int get fraFwmark => $_getIZ(12);
  @$pb.TagNumber(2514)
  set fraFwmark($core.int value) => $_setUnsignedInt32(12, value);
  @$pb.TagNumber(2514)
  $core.bool hasFraFwmark() => $_has(12);
  @$pb.TagNumber(2514)
  void clearFraFwmark() => $_clearField(2514);

  @$pb.TagNumber(2515)
  $core.bool get hasFraFwmark_2515 => $_getBF(13);
  @$pb.TagNumber(2515)
  set hasFraFwmark_2515($core.bool value) => $_setBool(13, value);
  @$pb.TagNumber(2515)
  $core.bool hasHasFraFwmark_2515() => $_has(13);
  @$pb.TagNumber(2515)
  void clearHasFraFwmark_2515() => $_clearField(2515);

  @$pb.TagNumber(2516)
  $core.int get fraFwmask => $_getIZ(14);
  @$pb.TagNumber(2516)
  set fraFwmask($core.int value) => $_setUnsignedInt32(14, value);
  @$pb.TagNumber(2516)
  $core.bool hasFraFwmask() => $_has(14);
  @$pb.TagNumber(2516)
  void clearFraFwmask() => $_clearField(2516);

  @$pb.TagNumber(2517)
  $core.bool get hasFraFwmask_2517 => $_getBF(15);
  @$pb.TagNumber(2517)
  set hasFraFwmask_2517($core.bool value) => $_setBool(15, value);
  @$pb.TagNumber(2517)
  $core.bool hasHasFraFwmask_2517() => $_has(15);
  @$pb.TagNumber(2517)
  void clearHasFraFwmask_2517() => $_clearField(2517);

  @$pb.TagNumber(2518)
  $core.String get fraIifname => $_getSZ(16);
  @$pb.TagNumber(2518)
  set fraIifname($core.String value) => $_setString(16, value);
  @$pb.TagNumber(2518)
  $core.bool hasFraIifname() => $_has(16);
  @$pb.TagNumber(2518)
  void clearFraIifname() => $_clearField(2518);

  @$pb.TagNumber(2519)
  $core.bool get hasFraIifname_2519 => $_getBF(17);
  @$pb.TagNumber(2519)
  set hasFraIifname_2519($core.bool value) => $_setBool(17, value);
  @$pb.TagNumber(2519)
  $core.bool hasHasFraIifname_2519() => $_has(17);
  @$pb.TagNumber(2519)
  void clearHasFraIifname_2519() => $_clearField(2519);

  @$pb.TagNumber(2520)
  $core.String get fraOifname => $_getSZ(18);
  @$pb.TagNumber(2520)
  set fraOifname($core.String value) => $_setString(18, value);
  @$pb.TagNumber(2520)
  $core.bool hasFraOifname() => $_has(18);
  @$pb.TagNumber(2520)
  void clearFraOifname() => $_clearField(2520);

  @$pb.TagNumber(2521)
  $core.bool get hasFraOifname_2521 => $_getBF(19);
  @$pb.TagNumber(2521)
  set hasFraOifname_2521($core.bool value) => $_setBool(19, value);
  @$pb.TagNumber(2521)
  $core.bool hasHasFraOifname_2521() => $_has(19);
  @$pb.TagNumber(2521)
  void clearHasFraOifname_2521() => $_clearField(2521);

  @$pb.TagNumber(2522)
  $core.int get fraL3mdev => $_getIZ(20);
  @$pb.TagNumber(2522)
  set fraL3mdev($core.int value) => $_setUnsignedInt32(20, value);
  @$pb.TagNumber(2522)
  $core.bool hasFraL3mdev() => $_has(20);
  @$pb.TagNumber(2522)
  void clearFraL3mdev() => $_clearField(2522);

  @$pb.TagNumber(2523)
  $core.bool get hasFraL3mdev_2523 => $_getBF(21);
  @$pb.TagNumber(2523)
  set hasFraL3mdev_2523($core.bool value) => $_setBool(21, value);
  @$pb.TagNumber(2523)
  $core.bool hasHasFraL3mdev_2523() => $_has(21);
  @$pb.TagNumber(2523)
  void clearHasFraL3mdev_2523() => $_clearField(2523);

  @$pb.TagNumber(2524)
  $core.int get fraUidRangeStart => $_getIZ(22);
  @$pb.TagNumber(2524)
  set fraUidRangeStart($core.int value) => $_setUnsignedInt32(22, value);
  @$pb.TagNumber(2524)
  $core.bool hasFraUidRangeStart() => $_has(22);
  @$pb.TagNumber(2524)
  void clearFraUidRangeStart() => $_clearField(2524);

  @$pb.TagNumber(2525)
  $core.int get fraUidRangeEnd => $_getIZ(23);
  @$pb.TagNumber(2525)
  set fraUidRangeEnd($core.int value) => $_setUnsignedInt32(23, value);
  @$pb.TagNumber(2525)
  $core.bool hasFraUidRangeEnd() => $_has(23);
  @$pb.TagNumber(2525)
  void clearFraUidRangeEnd() => $_clearField(2525);

  @$pb.TagNumber(2526)
  $core.bool get hasFraUidRange => $_getBF(24);
  @$pb.TagNumber(2526)
  set hasFraUidRange($core.bool value) => $_setBool(24, value);
  @$pb.TagNumber(2526)
  $core.bool hasHasFraUidRange() => $_has(24);
  @$pb.TagNumber(2526)
  void clearHasFraUidRange() => $_clearField(2526);

  @$pb.TagNumber(2527)
  $core.int get fraIpProto => $_getIZ(25);
  @$pb.TagNumber(2527)
  set fraIpProto($core.int value) => $_setUnsignedInt32(25, value);
  @$pb.TagNumber(2527)
  $core.bool hasFraIpProto() => $_has(25);
  @$pb.TagNumber(2527)
  void clearFraIpProto() => $_clearField(2527);

  @$pb.TagNumber(2528)
  $core.bool get hasFraIpProto_2528 => $_getBF(26);
  @$pb.TagNumber(2528)
  set hasFraIpProto_2528($core.bool value) => $_setBool(26, value);
  @$pb.TagNumber(2528)
  $core.bool hasHasFraIpProto_2528() => $_has(26);
  @$pb.TagNumber(2528)
  void clearHasFraIpProto_2528() => $_clearField(2528);

  @$pb.TagNumber(2529)
  $core.int get fraSportRangeStart => $_getIZ(27);
  @$pb.TagNumber(2529)
  set fraSportRangeStart($core.int value) => $_setUnsignedInt32(27, value);
  @$pb.TagNumber(2529)
  $core.bool hasFraSportRangeStart() => $_has(27);
  @$pb.TagNumber(2529)
  void clearFraSportRangeStart() => $_clearField(2529);

  @$pb.TagNumber(2530)
  $core.int get fraSportRangeEnd => $_getIZ(28);
  @$pb.TagNumber(2530)
  set fraSportRangeEnd($core.int value) => $_setUnsignedInt32(28, value);
  @$pb.TagNumber(2530)
  $core.bool hasFraSportRangeEnd() => $_has(28);
  @$pb.TagNumber(2530)
  void clearFraSportRangeEnd() => $_clearField(2530);

  @$pb.TagNumber(2531)
  $core.bool get hasFraSportRange => $_getBF(29);
  @$pb.TagNumber(2531)
  set hasFraSportRange($core.bool value) => $_setBool(29, value);
  @$pb.TagNumber(2531)
  $core.bool hasHasFraSportRange() => $_has(29);
  @$pb.TagNumber(2531)
  void clearHasFraSportRange() => $_clearField(2531);

  @$pb.TagNumber(2532)
  $core.int get fraSportMask => $_getIZ(30);
  @$pb.TagNumber(2532)
  set fraSportMask($core.int value) => $_setUnsignedInt32(30, value);
  @$pb.TagNumber(2532)
  $core.bool hasFraSportMask() => $_has(30);
  @$pb.TagNumber(2532)
  void clearFraSportMask() => $_clearField(2532);

  @$pb.TagNumber(2533)
  $core.bool get hasFraSportMask_2533 => $_getBF(31);
  @$pb.TagNumber(2533)
  set hasFraSportMask_2533($core.bool value) => $_setBool(31, value);
  @$pb.TagNumber(2533)
  $core.bool hasHasFraSportMask_2533() => $_has(31);
  @$pb.TagNumber(2533)
  void clearHasFraSportMask_2533() => $_clearField(2533);

  @$pb.TagNumber(2534)
  $core.int get fraDportRangeStart => $_getIZ(32);
  @$pb.TagNumber(2534)
  set fraDportRangeStart($core.int value) => $_setUnsignedInt32(32, value);
  @$pb.TagNumber(2534)
  $core.bool hasFraDportRangeStart() => $_has(32);
  @$pb.TagNumber(2534)
  void clearFraDportRangeStart() => $_clearField(2534);

  @$pb.TagNumber(2535)
  $core.int get fraDportRangeEnd => $_getIZ(33);
  @$pb.TagNumber(2535)
  set fraDportRangeEnd($core.int value) => $_setUnsignedInt32(33, value);
  @$pb.TagNumber(2535)
  $core.bool hasFraDportRangeEnd() => $_has(33);
  @$pb.TagNumber(2535)
  void clearFraDportRangeEnd() => $_clearField(2535);

  @$pb.TagNumber(2536)
  $core.bool get hasFraDportRange => $_getBF(34);
  @$pb.TagNumber(2536)
  set hasFraDportRange($core.bool value) => $_setBool(34, value);
  @$pb.TagNumber(2536)
  $core.bool hasHasFraDportRange() => $_has(34);
  @$pb.TagNumber(2536)
  void clearHasFraDportRange() => $_clearField(2536);

  @$pb.TagNumber(2537)
  $core.int get fraDportMask => $_getIZ(35);
  @$pb.TagNumber(2537)
  set fraDportMask($core.int value) => $_setUnsignedInt32(35, value);
  @$pb.TagNumber(2537)
  $core.bool hasFraDportMask() => $_has(35);
  @$pb.TagNumber(2537)
  void clearFraDportMask() => $_clearField(2537);

  @$pb.TagNumber(2538)
  $core.bool get hasFraDportMask_2538 => $_getBF(36);
  @$pb.TagNumber(2538)
  set hasFraDportMask_2538($core.bool value) => $_setBool(36, value);
  @$pb.TagNumber(2538)
  $core.bool hasHasFraDportMask_2538() => $_has(36);
  @$pb.TagNumber(2538)
  void clearHasFraDportMask_2538() => $_clearField(2538);

  @$pb.TagNumber(2539)
  $fixnum.Int64 get fraTunId => $_getI64(37);
  @$pb.TagNumber(2539)
  set fraTunId($fixnum.Int64 value) => $_setInt64(37, value);
  @$pb.TagNumber(2539)
  $core.bool hasFraTunId() => $_has(37);
  @$pb.TagNumber(2539)
  void clearFraTunId() => $_clearField(2539);

  @$pb.TagNumber(2540)
  $core.bool get hasFraTunId_2540 => $_getBF(38);
  @$pb.TagNumber(2540)
  set hasFraTunId_2540($core.bool value) => $_setBool(38, value);
  @$pb.TagNumber(2540)
  $core.bool hasHasFraTunId_2540() => $_has(38);
  @$pb.TagNumber(2540)
  void clearHasFraTunId_2540() => $_clearField(2540);

  @$pb.TagNumber(2541)
  $core.int get fraSuppressPrefixlen => $_getIZ(39);
  @$pb.TagNumber(2541)
  set fraSuppressPrefixlen($core.int value) => $_setUnsignedInt32(39, value);
  @$pb.TagNumber(2541)
  $core.bool hasFraSuppressPrefixlen() => $_has(39);
  @$pb.TagNumber(2541)
  void clearFraSuppressPrefixlen() => $_clearField(2541);

  @$pb.TagNumber(2542)
  $core.bool get hasFraSuppressPrefixlen_2542 => $_getBF(40);
  @$pb.TagNumber(2542)
  set hasFraSuppressPrefixlen_2542($core.bool value) => $_setBool(40, value);
  @$pb.TagNumber(2542)
  $core.bool hasHasFraSuppressPrefixlen_2542() => $_has(40);
  @$pb.TagNumber(2542)
  void clearHasFraSuppressPrefixlen_2542() => $_clearField(2542);

  @$pb.TagNumber(2543)
  $core.int get fraSuppressIfgroup => $_getIZ(41);
  @$pb.TagNumber(2543)
  set fraSuppressIfgroup($core.int value) => $_setUnsignedInt32(41, value);
  @$pb.TagNumber(2543)
  $core.bool hasFraSuppressIfgroup() => $_has(41);
  @$pb.TagNumber(2543)
  void clearFraSuppressIfgroup() => $_clearField(2543);

  @$pb.TagNumber(2544)
  $core.bool get hasFraSuppressIfgroup_2544 => $_getBF(42);
  @$pb.TagNumber(2544)
  set hasFraSuppressIfgroup_2544($core.bool value) => $_setBool(42, value);
  @$pb.TagNumber(2544)
  $core.bool hasHasFraSuppressIfgroup_2544() => $_has(42);
  @$pb.TagNumber(2544)
  void clearHasFraSuppressIfgroup_2544() => $_clearField(2544);

  @$pb.TagNumber(2545)
  $core.int get fraFlow => $_getIZ(43);
  @$pb.TagNumber(2545)
  set fraFlow($core.int value) => $_setUnsignedInt32(43, value);
  @$pb.TagNumber(2545)
  $core.bool hasFraFlow() => $_has(43);
  @$pb.TagNumber(2545)
  void clearFraFlow() => $_clearField(2545);

  @$pb.TagNumber(2546)
  $core.bool get hasFraFlow_2546 => $_getBF(44);
  @$pb.TagNumber(2546)
  set hasFraFlow_2546($core.bool value) => $_setBool(44, value);
  @$pb.TagNumber(2546)
  $core.bool hasHasFraFlow_2546() => $_has(44);
  @$pb.TagNumber(2546)
  void clearHasFraFlow_2546() => $_clearField(2546);

  @$pb.TagNumber(2547)
  $core.List<$core.int> get rtaGateway => $_getN(45);
  @$pb.TagNumber(2547)
  set rtaGateway($core.List<$core.int> value) => $_setBytes(45, value);
  @$pb.TagNumber(2547)
  $core.bool hasRtaGateway() => $_has(45);
  @$pb.TagNumber(2547)
  void clearRtaGateway() => $_clearField(2547);

  @$pb.TagNumber(2548)
  $core.bool get hasRtaGateway_2548 => $_getBF(46);
  @$pb.TagNumber(2548)
  set hasRtaGateway_2548($core.bool value) => $_setBool(46, value);
  @$pb.TagNumber(2548)
  $core.bool hasHasRtaGateway_2548() => $_has(46);
  @$pb.TagNumber(2548)
  void clearHasRtaGateway_2548() => $_clearField(2548);

  @$pb.TagNumber(2549)
  $core.int get fraGoto => $_getIZ(47);
  @$pb.TagNumber(2549)
  set fraGoto($core.int value) => $_setUnsignedInt32(47, value);
  @$pb.TagNumber(2549)
  $core.bool hasFraGoto() => $_has(47);
  @$pb.TagNumber(2549)
  void clearFraGoto() => $_clearField(2549);

  @$pb.TagNumber(2550)
  $core.bool get hasFraGoto_2550 => $_getBF(48);
  @$pb.TagNumber(2550)
  set hasFraGoto_2550($core.bool value) => $_setBool(48, value);
  @$pb.TagNumber(2550)
  $core.bool hasHasFraGoto_2550() => $_has(48);
  @$pb.TagNumber(2550)
  void clearHasFraGoto_2550() => $_clearField(2550);

  @$pb.TagNumber(2551)
  $core.int get fraProtocol => $_getIZ(49);
  @$pb.TagNumber(2551)
  set fraProtocol($core.int value) => $_setUnsignedInt32(49, value);
  @$pb.TagNumber(2551)
  $core.bool hasFraProtocol() => $_has(49);
  @$pb.TagNumber(2551)
  void clearFraProtocol() => $_clearField(2551);

  @$pb.TagNumber(2552)
  $core.bool get hasFraProtocol_2552 => $_getBF(50);
  @$pb.TagNumber(2552)
  set hasFraProtocol_2552($core.bool value) => $_setBool(50, value);
  @$pb.TagNumber(2552)
  $core.bool hasHasFraProtocol_2552() => $_has(50);
  @$pb.TagNumber(2552)
  void clearHasFraProtocol_2552() => $_clearField(2552);

  @$pb.TagNumber(2553)
  $core.int get fraDscp => $_getIZ(51);
  @$pb.TagNumber(2553)
  set fraDscp($core.int value) => $_setUnsignedInt32(51, value);
  @$pb.TagNumber(2553)
  $core.bool hasFraDscp() => $_has(51);
  @$pb.TagNumber(2553)
  void clearFraDscp() => $_clearField(2553);

  @$pb.TagNumber(2554)
  $core.bool get hasFraDscp_2554 => $_getBF(52);
  @$pb.TagNumber(2554)
  set hasFraDscp_2554($core.bool value) => $_setBool(52, value);
  @$pb.TagNumber(2554)
  $core.bool hasHasFraDscp_2554() => $_has(52);
  @$pb.TagNumber(2554)
  void clearHasFraDscp_2554() => $_clearField(2554);

  @$pb.TagNumber(2555)
  $core.int get fraDscpMask => $_getIZ(53);
  @$pb.TagNumber(2555)
  set fraDscpMask($core.int value) => $_setUnsignedInt32(53, value);
  @$pb.TagNumber(2555)
  $core.bool hasFraDscpMask() => $_has(53);
  @$pb.TagNumber(2555)
  void clearFraDscpMask() => $_clearField(2555);

  @$pb.TagNumber(2556)
  $core.bool get hasFraDscpMask_2556 => $_getBF(54);
  @$pb.TagNumber(2556)
  set hasFraDscpMask_2556($core.bool value) => $_setBool(54, value);
  @$pb.TagNumber(2556)
  $core.bool hasHasFraDscpMask_2556() => $_has(54);
  @$pb.TagNumber(2556)
  void clearHasFraDscpMask_2556() => $_clearField(2556);

  @$pb.TagNumber(2557)
  $core.int get fraFlowlabel => $_getIZ(55);
  @$pb.TagNumber(2557)
  set fraFlowlabel($core.int value) => $_setUnsignedInt32(55, value);
  @$pb.TagNumber(2557)
  $core.bool hasFraFlowlabel() => $_has(55);
  @$pb.TagNumber(2557)
  void clearFraFlowlabel() => $_clearField(2557);

  @$pb.TagNumber(2558)
  $core.bool get hasFraFlowlabel_2558 => $_getBF(56);
  @$pb.TagNumber(2558)
  set hasFraFlowlabel_2558($core.bool value) => $_setBool(56, value);
  @$pb.TagNumber(2558)
  $core.bool hasHasFraFlowlabel_2558() => $_has(56);
  @$pb.TagNumber(2558)
  void clearHasFraFlowlabel_2558() => $_clearField(2558);

  @$pb.TagNumber(2559)
  $core.int get fraFlowlabelMask => $_getIZ(57);
  @$pb.TagNumber(2559)
  set fraFlowlabelMask($core.int value) => $_setUnsignedInt32(57, value);
  @$pb.TagNumber(2559)
  $core.bool hasFraFlowlabelMask() => $_has(57);
  @$pb.TagNumber(2559)
  void clearFraFlowlabelMask() => $_clearField(2559);

  @$pb.TagNumber(2560)
  $core.bool get hasFraFlowlabelMask_2560 => $_getBF(58);
  @$pb.TagNumber(2560)
  set hasFraFlowlabelMask_2560($core.bool value) => $_setBool(58, value);
  @$pb.TagNumber(2560)
  $core.bool hasHasFraFlowlabelMask_2560() => $_has(58);
  @$pb.TagNumber(2560)
  void clearHasFraFlowlabelMask_2560() => $_clearField(2560);
}

const $core.bool _omitFieldNames =
    $core.bool.fromEnvironment('protobuf.omit_field_names');
const $core.bool _omitMessageNames =
    $core.bool.fromEnvironment('protobuf.omit_message_names');
