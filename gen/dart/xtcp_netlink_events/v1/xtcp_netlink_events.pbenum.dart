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

import 'package:protobuf/protobuf.dart' as $pb;

/// The add-or-remove sense of an RTM_NEW*/RTM_DEL* pair, the parser's
/// EventAction enum (pkg/xtcpnl/xtcpnl_rtnetlink_events.go:31).
class NetlinkEvent_EventAction extends $pb.ProtobufEnum {
  static const NetlinkEvent_EventAction EVENT_ACTION_UNSPECIFIED =
      NetlinkEvent_EventAction._(
          0, _omitEnumNames ? '' : 'EVENT_ACTION_UNSPECIFIED');
  static const NetlinkEvent_EventAction EVENT_ACTION_ADD =
      NetlinkEvent_EventAction._(1, _omitEnumNames ? '' : 'EVENT_ACTION_ADD');
  static const NetlinkEvent_EventAction EVENT_ACTION_DEL =
      NetlinkEvent_EventAction._(2, _omitEnumNames ? '' : 'EVENT_ACTION_DEL');

  static const $core.List<NetlinkEvent_EventAction> values =
      <NetlinkEvent_EventAction>[
    EVENT_ACTION_UNSPECIFIED,
    EVENT_ACTION_ADD,
    EVENT_ACTION_DEL,
  ];

  static final $core.List<NetlinkEvent_EventAction?> _byValue =
      $pb.ProtobufEnum.$_initByValueList(values, 2);
  static NetlinkEvent_EventAction? valueOf($core.int value) =>
      value < 0 || value >= _byValue.length ? null : _byValue[value];

  const NetlinkEvent_EventAction._(super.value, super.name);
}

const $core.bool _omitEnumNames =
    $core.bool.fromEnvironment('protobuf.omit_enum_names');
