// This is a generated file - do not edit.
//
// Generated from xtcp_netlink_events/v1/xtcp_netlink_events.proto.

// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names
// ignore_for_file: curly_braces_in_flow_control_structures
// ignore_for_file: deprecated_member_use_from_same_package, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_relative_imports
// ignore_for_file: unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use envelopeDescriptor instead')
const Envelope$json = {
  '1': 'Envelope',
  '2': [
    {
      '1': 'row',
      '3': 10,
      '4': 3,
      '5': 11,
      '6': '.xtcp_netlink_events.v1.NetlinkEvent',
      '10': 'row'
    },
  ],
};

/// Descriptor for `Envelope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List envelopeDescriptor = $convert.base64Decode(
    'CghFbnZlbG9wZRI2CgNyb3cYCiADKAsyJC54dGNwX25ldGxpbmtfZXZlbnRzLnYxLk5ldGxpbm'
    'tFdmVudFIDcm93');

@$core.Deprecated('Use netlinkEventDescriptor instead')
const NetlinkEvent$json = {
  '1': 'NetlinkEvent',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'timestamp_ns', '3': 2, '4': 1, '5': 3, '10': 'timestampNs'},
    {'1': 'nlmsg_type', '3': 3, '4': 1, '5': 13, '10': 'nlmsgType'},
    {'1': 'nlmsg_flags', '3': 4, '4': 1, '5': 13, '10': 'nlmsgFlags'},
    {'1': 'nlmsg_seq', '3': 5, '4': 1, '5': 13, '10': 'nlmsgSeq'},
    {'1': 'nlmsg_pid', '3': 6, '4': 1, '5': 13, '10': 'nlmsgPid'},
    {
      '1': 'action',
      '3': 7,
      '4': 1,
      '5': 14,
      '6': '.xtcp_netlink_events.v1.NetlinkEvent.EventAction',
      '10': 'action'
    },
    {'1': 'netns', '3': 8, '4': 1, '5': 9, '10': 'netns'},
    {'1': 'netns_inode', '3': 9, '4': 1, '5': 4, '10': 'netnsInode'},
    {'1': 'nsid', '3': 10, '4': 1, '5': 13, '10': 'nsid'},
    {'1': 'nsid_assigned', '3': 11, '4': 1, '5': 8, '10': 'nsidAssigned'},
    {
      '1': 'link',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.xtcp_netlink_events.v1.LinkEvent',
      '9': 0,
      '10': 'link'
    },
    {
      '1': 'addr',
      '3': 16,
      '4': 1,
      '5': 11,
      '6': '.xtcp_netlink_events.v1.AddrEvent',
      '9': 0,
      '10': 'addr'
    },
    {
      '1': 'route',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.xtcp_netlink_events.v1.RouteEvent',
      '9': 0,
      '10': 'route'
    },
    {
      '1': 'neigh',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.xtcp_netlink_events.v1.NeighEvent',
      '9': 0,
      '10': 'neigh'
    },
    {
      '1': 'rule',
      '3': 19,
      '4': 1,
      '5': 11,
      '6': '.xtcp_netlink_events.v1.RuleEvent',
      '9': 0,
      '10': 'rule'
    },
  ],
  '4': [NetlinkEvent_EventAction$json],
  '8': [
    {'1': 'payload'},
  ],
};

@$core.Deprecated('Use netlinkEventDescriptor instead')
const NetlinkEvent_EventAction$json = {
  '1': 'EventAction',
  '2': [
    {'1': 'EVENT_ACTION_UNSPECIFIED', '2': 0},
    {'1': 'EVENT_ACTION_ADD', '2': 1},
    {'1': 'EVENT_ACTION_DEL', '2': 2},
  ],
};

/// Descriptor for `NetlinkEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List netlinkEventDescriptor = $convert.base64Decode(
    'CgxOZXRsaW5rRXZlbnQSJQoOc2NoZW1hX3ZlcnNpb24YASABKA1SDXNjaGVtYVZlcnNpb24SIQ'
    'oMdGltZXN0YW1wX25zGAIgASgDUgt0aW1lc3RhbXBOcxIdCgpubG1zZ190eXBlGAMgASgNUglu'
    'bG1zZ1R5cGUSHwoLbmxtc2dfZmxhZ3MYBCABKA1SCm5sbXNnRmxhZ3MSGwoJbmxtc2dfc2VxGA'
    'UgASgNUghubG1zZ1NlcRIbCglubG1zZ19waWQYBiABKA1SCG5sbXNnUGlkEkgKBmFjdGlvbhgH'
    'IAEoDjIwLnh0Y3BfbmV0bGlua19ldmVudHMudjEuTmV0bGlua0V2ZW50LkV2ZW50QWN0aW9uUg'
    'ZhY3Rpb24SFAoFbmV0bnMYCCABKAlSBW5ldG5zEh8KC25ldG5zX2lub2RlGAkgASgEUgpuZXRu'
    'c0lub2RlEhIKBG5zaWQYCiABKA1SBG5zaWQSIwoNbnNpZF9hc3NpZ25lZBgLIAEoCFIMbnNpZE'
    'Fzc2lnbmVkEjcKBGxpbmsYDyABKAsyIS54dGNwX25ldGxpbmtfZXZlbnRzLnYxLkxpbmtFdmVu'
    'dEgAUgRsaW5rEjcKBGFkZHIYECABKAsyIS54dGNwX25ldGxpbmtfZXZlbnRzLnYxLkFkZHJFdm'
    'VudEgAUgRhZGRyEjoKBXJvdXRlGBEgASgLMiIueHRjcF9uZXRsaW5rX2V2ZW50cy52MS5Sb3V0'
    'ZUV2ZW50SABSBXJvdXRlEjoKBW5laWdoGBIgASgLMiIueHRjcF9uZXRsaW5rX2V2ZW50cy52MS'
    '5OZWlnaEV2ZW50SABSBW5laWdoEjcKBHJ1bGUYEyABKAsyIS54dGNwX25ldGxpbmtfZXZlbnRz'
    'LnYxLlJ1bGVFdmVudEgAUgRydWxlIlcKC0V2ZW50QWN0aW9uEhwKGEVWRU5UX0FDVElPTl9VTl'
    'NQRUNJRklFRBAAEhQKEEVWRU5UX0FDVElPTl9BREQQARIUChBFVkVOVF9BQ1RJT05fREVMEAJC'
    'CQoHcGF5bG9hZA==');

@$core.Deprecated('Use linkEventDescriptor instead')
const LinkEvent$json = {
  '1': 'LinkEvent',
  '2': [
    {'1': 'ifi_index', '3': 2100, '4': 1, '5': 5, '10': 'ifiIndex'},
    {'1': 'ifi_flags', '3': 2101, '4': 1, '5': 13, '10': 'ifiFlags'},
    {'1': 'ifi_change', '3': 2102, '4': 1, '5': 13, '10': 'ifiChange'},
    {'1': 'ifi_type', '3': 2103, '4': 1, '5': 13, '10': 'ifiType'},
    {'1': 'ifla_ifname', '3': 2110, '4': 1, '5': 9, '10': 'iflaIfname'},
    {'1': 'ifla_operstate', '3': 2111, '4': 1, '5': 13, '10': 'iflaOperstate'},
    {
      '1': 'has_ifla_operstate',
      '3': 2112,
      '4': 1,
      '5': 8,
      '10': 'hasIflaOperstate'
    },
    {'1': 'ifla_carrier', '3': 2113, '4': 1, '5': 13, '10': 'iflaCarrier'},
    {
      '1': 'has_ifla_carrier',
      '3': 2114,
      '4': 1,
      '5': 8,
      '10': 'hasIflaCarrier'
    },
    {'1': 'ifla_mtu', '3': 2115, '4': 1, '5': 13, '10': 'iflaMtu'},
    {'1': 'has_ifla_mtu', '3': 2116, '4': 1, '5': 8, '10': 'hasIflaMtu'},
    {'1': 'ifla_address', '3': 2117, '4': 1, '5': 12, '10': 'iflaAddress'},
    {'1': 'ifla_broadcast', '3': 2118, '4': 1, '5': 12, '10': 'iflaBroadcast'},
    {
      '1': 'ifla_permaddress',
      '3': 2119,
      '4': 1,
      '5': 12,
      '10': 'iflaPermaddress'
    },
    {'1': 'ifla_qdisc', '3': 2120, '4': 1, '5': 9, '10': 'iflaQdisc'},
    {'1': 'ifla_ifalias', '3': 2121, '4': 1, '5': 9, '10': 'iflaIfalias'},
    {'1': 'ifla_proto_down', '3': 2122, '4': 1, '5': 13, '10': 'iflaProtoDown'},
    {
      '1': 'has_ifla_proto_down',
      '3': 2123,
      '4': 1,
      '5': 8,
      '10': 'hasIflaProtoDown'
    },
    {
      '1': 'ifla_proto_down_reason',
      '3': 2124,
      '4': 1,
      '5': 13,
      '10': 'iflaProtoDownReason'
    },
    {
      '1': 'has_ifla_proto_down_reason',
      '3': 2125,
      '4': 1,
      '5': 8,
      '10': 'hasIflaProtoDownReason'
    },
    {
      '1': 'has_ifla_proto_down_reason_value',
      '3': 2126,
      '4': 1,
      '5': 8,
      '10': 'hasIflaProtoDownReasonValue'
    },
    {'1': 'ifla_link', '3': 2127, '4': 1, '5': 5, '10': 'iflaLink'},
    {'1': 'has_ifla_link', '3': 2128, '4': 1, '5': 8, '10': 'hasIflaLink'},
    {'1': 'ifla_master', '3': 2129, '4': 1, '5': 5, '10': 'iflaMaster'},
    {
      '1': 'ifla_link_netnsid',
      '3': 2130,
      '4': 1,
      '5': 5,
      '10': 'iflaLinkNetnsid'
    },
    {
      '1': 'has_ifla_link_netnsid',
      '3': 2131,
      '4': 1,
      '5': 8,
      '10': 'hasIflaLinkNetnsid'
    },
    {'1': 'ifla_linkmode', '3': 2132, '4': 1, '5': 13, '10': 'iflaLinkmode'},
    {
      '1': 'has_ifla_linkmode',
      '3': 2133,
      '4': 1,
      '5': 8,
      '10': 'hasIflaLinkmode'
    },
    {'1': 'ifla_txqlen', '3': 2134, '4': 1, '5': 13, '10': 'iflaTxqlen'},
    {'1': 'has_ifla_txqlen', '3': 2135, '4': 1, '5': 8, '10': 'hasIflaTxqlen'},
    {'1': 'ifla_group', '3': 2136, '4': 1, '5': 13, '10': 'iflaGroup'},
    {'1': 'has_ifla_group', '3': 2137, '4': 1, '5': 8, '10': 'hasIflaGroup'},
    {'1': 'ifla_event', '3': 2138, '4': 1, '5': 13, '10': 'iflaEvent'},
    {'1': 'has_ifla_event', '3': 2139, '4': 1, '5': 8, '10': 'hasIflaEvent'},
    {'1': 'ifla_info_kind', '3': 2140, '4': 1, '5': 9, '10': 'iflaInfoKind'},
    {
      '1': 'ifla_info_slave_kind',
      '3': 2141,
      '4': 1,
      '5': 9,
      '10': 'iflaInfoSlaveKind'
    },
    {
      '1': 'has_ifla_linkinfo',
      '3': 2142,
      '4': 1,
      '5': 8,
      '10': 'hasIflaLinkinfo'
    },
    {
      '1': 'has_ifla_info_data',
      '3': 2143,
      '4': 1,
      '5': 8,
      '10': 'hasIflaInfoData'
    },
    {
      '1': 'has_ifla_info_slave_data',
      '3': 2144,
      '4': 1,
      '5': 8,
      '10': 'hasIflaInfoSlaveData'
    },
    {'1': 'ifla_altname', '3': 2150, '4': 3, '5': 9, '10': 'iflaAltname'},
    {'1': 'ifla_vrf_table', '3': 2151, '4': 1, '5': 13, '10': 'iflaVrfTable'},
    {
      '1': 'has_ifla_vrf_table',
      '3': 2152,
      '4': 1,
      '5': 8,
      '10': 'hasIflaVrfTable'
    },
    {
      '1': 'ifla_vrf_port_table',
      '3': 2153,
      '4': 1,
      '5': 13,
      '10': 'iflaVrfPortTable'
    },
    {
      '1': 'has_ifla_vrf_port_table',
      '3': 2154,
      '4': 1,
      '5': 8,
      '10': 'hasIflaVrfPortTable'
    },
    {'1': 'has_ifla_stats', '3': 2155, '4': 1, '5': 8, '10': 'hasIflaStats'},
    {'1': 'stats_is64', '3': 2156, '4': 1, '5': 8, '10': 'statsIs64'},
    {'1': 'stats_fields', '3': 2157, '4': 1, '5': 13, '10': 'statsFields'},
    {
      '1': 'ifla_carrier_changes',
      '3': 2158,
      '4': 1,
      '5': 13,
      '10': 'iflaCarrierChanges'
    },
    {
      '1': 'has_ifla_carrier_changes',
      '3': 2159,
      '4': 1,
      '5': 8,
      '10': 'hasIflaCarrierChanges'
    },
    {
      '1': 'ifla_carrier_up_count',
      '3': 2160,
      '4': 1,
      '5': 13,
      '10': 'iflaCarrierUpCount'
    },
    {
      '1': 'has_ifla_carrier_up_count',
      '3': 2161,
      '4': 1,
      '5': 8,
      '10': 'hasIflaCarrierUpCount'
    },
    {
      '1': 'ifla_carrier_down_count',
      '3': 2162,
      '4': 1,
      '5': 13,
      '10': 'iflaCarrierDownCount'
    },
    {
      '1': 'has_ifla_carrier_down_count',
      '3': 2163,
      '4': 1,
      '5': 8,
      '10': 'hasIflaCarrierDownCount'
    },
  ],
};

/// Descriptor for `LinkEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List linkEventDescriptor = $convert.base64Decode(
    'CglMaW5rRXZlbnQSHAoJaWZpX2luZGV4GLQQIAEoBVIIaWZpSW5kZXgSHAoJaWZpX2ZsYWdzGL'
    'UQIAEoDVIIaWZpRmxhZ3MSHgoKaWZpX2NoYW5nZRi2ECABKA1SCWlmaUNoYW5nZRIaCghpZmlf'
    'dHlwZRi3ECABKA1SB2lmaVR5cGUSIAoLaWZsYV9pZm5hbWUYvhAgASgJUgppZmxhSWZuYW1lEi'
    'YKDmlmbGFfb3BlcnN0YXRlGL8QIAEoDVINaWZsYU9wZXJzdGF0ZRItChJoYXNfaWZsYV9vcGVy'
    'c3RhdGUYwBAgASgIUhBoYXNJZmxhT3BlcnN0YXRlEiIKDGlmbGFfY2FycmllchjBECABKA1SC2'
    'lmbGFDYXJyaWVyEikKEGhhc19pZmxhX2NhcnJpZXIYwhAgASgIUg5oYXNJZmxhQ2FycmllchIa'
    'CghpZmxhX210dRjDECABKA1SB2lmbGFNdHUSIQoMaGFzX2lmbGFfbXR1GMQQIAEoCFIKaGFzSW'
    'ZsYU10dRIiCgxpZmxhX2FkZHJlc3MYxRAgASgMUgtpZmxhQWRkcmVzcxImCg5pZmxhX2Jyb2Fk'
    'Y2FzdBjGECABKAxSDWlmbGFCcm9hZGNhc3QSKgoQaWZsYV9wZXJtYWRkcmVzcxjHECABKAxSD2'
    'lmbGFQZXJtYWRkcmVzcxIeCgppZmxhX3FkaXNjGMgQIAEoCVIJaWZsYVFkaXNjEiIKDGlmbGFf'
    'aWZhbGlhcxjJECABKAlSC2lmbGFJZmFsaWFzEicKD2lmbGFfcHJvdG9fZG93bhjKECABKA1SDW'
    'lmbGFQcm90b0Rvd24SLgoTaGFzX2lmbGFfcHJvdG9fZG93bhjLECABKAhSEGhhc0lmbGFQcm90'
    'b0Rvd24SNAoWaWZsYV9wcm90b19kb3duX3JlYXNvbhjMECABKA1SE2lmbGFQcm90b0Rvd25SZW'
    'Fzb24SOwoaaGFzX2lmbGFfcHJvdG9fZG93bl9yZWFzb24YzRAgASgIUhZoYXNJZmxhUHJvdG9E'
    'b3duUmVhc29uEkYKIGhhc19pZmxhX3Byb3RvX2Rvd25fcmVhc29uX3ZhbHVlGM4QIAEoCFIbaG'
    'FzSWZsYVByb3RvRG93blJlYXNvblZhbHVlEhwKCWlmbGFfbGluaxjPECABKAVSCGlmbGFMaW5r'
    'EiMKDWhhc19pZmxhX2xpbmsY0BAgASgIUgtoYXNJZmxhTGluaxIgCgtpZmxhX21hc3RlchjREC'
    'ABKAVSCmlmbGFNYXN0ZXISKwoRaWZsYV9saW5rX25ldG5zaWQY0hAgASgFUg9pZmxhTGlua05l'
    'dG5zaWQSMgoVaGFzX2lmbGFfbGlua19uZXRuc2lkGNMQIAEoCFISaGFzSWZsYUxpbmtOZXRuc2'
    'lkEiQKDWlmbGFfbGlua21vZGUY1BAgASgNUgxpZmxhTGlua21vZGUSKwoRaGFzX2lmbGFfbGlu'
    'a21vZGUY1RAgASgIUg9oYXNJZmxhTGlua21vZGUSIAoLaWZsYV90eHFsZW4Y1hAgASgNUgppZm'
    'xhVHhxbGVuEicKD2hhc19pZmxhX3R4cWxlbhjXECABKAhSDWhhc0lmbGFUeHFsZW4SHgoKaWZs'
    'YV9ncm91cBjYECABKA1SCWlmbGFHcm91cBIlCg5oYXNfaWZsYV9ncm91cBjZECABKAhSDGhhc0'
    'lmbGFHcm91cBIeCgppZmxhX2V2ZW50GNoQIAEoDVIJaWZsYUV2ZW50EiUKDmhhc19pZmxhX2V2'
    'ZW50GNsQIAEoCFIMaGFzSWZsYUV2ZW50EiUKDmlmbGFfaW5mb19raW5kGNwQIAEoCVIMaWZsYU'
    'luZm9LaW5kEjAKFGlmbGFfaW5mb19zbGF2ZV9raW5kGN0QIAEoCVIRaWZsYUluZm9TbGF2ZUtp'
    'bmQSKwoRaGFzX2lmbGFfbGlua2luZm8Y3hAgASgIUg9oYXNJZmxhTGlua2luZm8SLAoSaGFzX2'
    'lmbGFfaW5mb19kYXRhGN8QIAEoCFIPaGFzSWZsYUluZm9EYXRhEjcKGGhhc19pZmxhX2luZm9f'
    'c2xhdmVfZGF0YRjgECABKAhSFGhhc0lmbGFJbmZvU2xhdmVEYXRhEiIKDGlmbGFfYWx0bmFtZR'
    'jmECADKAlSC2lmbGFBbHRuYW1lEiUKDmlmbGFfdnJmX3RhYmxlGOcQIAEoDVIMaWZsYVZyZlRh'
    'YmxlEiwKEmhhc19pZmxhX3ZyZl90YWJsZRjoECABKAhSD2hhc0lmbGFWcmZUYWJsZRIuChNpZm'
    'xhX3ZyZl9wb3J0X3RhYmxlGOkQIAEoDVIQaWZsYVZyZlBvcnRUYWJsZRI1ChdoYXNfaWZsYV92'
    'cmZfcG9ydF90YWJsZRjqECABKAhSE2hhc0lmbGFWcmZQb3J0VGFibGUSJQoOaGFzX2lmbGFfc3'
    'RhdHMY6xAgASgIUgxoYXNJZmxhU3RhdHMSHgoKc3RhdHNfaXM2NBjsECABKAhSCXN0YXRzSXM2'
    'NBIiCgxzdGF0c19maWVsZHMY7RAgASgNUgtzdGF0c0ZpZWxkcxIxChRpZmxhX2NhcnJpZXJfY2'
    'hhbmdlcxjuECABKA1SEmlmbGFDYXJyaWVyQ2hhbmdlcxI4ChhoYXNfaWZsYV9jYXJyaWVyX2No'
    'YW5nZXMY7xAgASgIUhVoYXNJZmxhQ2FycmllckNoYW5nZXMSMgoVaWZsYV9jYXJyaWVyX3VwX2'
    'NvdW50GPAQIAEoDVISaWZsYUNhcnJpZXJVcENvdW50EjkKGWhhc19pZmxhX2NhcnJpZXJfdXBf'
    'Y291bnQY8RAgASgIUhVoYXNJZmxhQ2FycmllclVwQ291bnQSNgoXaWZsYV9jYXJyaWVyX2Rvd2'
    '5fY291bnQY8hAgASgNUhRpZmxhQ2FycmllckRvd25Db3VudBI9ChtoYXNfaWZsYV9jYXJyaWVy'
    'X2Rvd25fY291bnQY8xAgASgIUhdoYXNJZmxhQ2FycmllckRvd25Db3VudA==');

@$core.Deprecated('Use addrEventDescriptor instead')
const AddrEvent$json = {
  '1': 'AddrEvent',
  '2': [
    {'1': 'ifa_family', '3': 2200, '4': 1, '5': 13, '10': 'ifaFamily'},
    {'1': 'ifa_prefixlen', '3': 2201, '4': 1, '5': 13, '10': 'ifaPrefixlen'},
    {'1': 'ifa_scope', '3': 2202, '4': 1, '5': 13, '10': 'ifaScope'},
    {'1': 'ifa_index', '3': 2203, '4': 1, '5': 13, '10': 'ifaIndex'},
    {'1': 'ifa_flags', '3': 2204, '4': 1, '5': 13, '10': 'ifaFlags'},
    {'1': 'ifa_address', '3': 2210, '4': 1, '5': 12, '10': 'ifaAddress'},
    {'1': 'ifa_local', '3': 2211, '4': 1, '5': 12, '10': 'ifaLocal'},
    {'1': 'ifa_label', '3': 2212, '4': 1, '5': 9, '10': 'ifaLabel'},
    {'1': 'ifa_broadcast', '3': 2213, '4': 1, '5': 12, '10': 'ifaBroadcast'},
    {'1': 'ifa_proto', '3': 2214, '4': 1, '5': 13, '10': 'ifaProto'},
    {'1': 'has_ifa_proto', '3': 2215, '4': 1, '5': 8, '10': 'hasIfaProto'},
    {'1': 'ifa_rt_priority', '3': 2216, '4': 1, '5': 13, '10': 'ifaRtPriority'},
    {
      '1': 'has_ifa_rt_priority',
      '3': 2217,
      '4': 1,
      '5': 8,
      '10': 'hasIfaRtPriority'
    },
    {'1': 'ifa_anycast', '3': 2218, '4': 1, '5': 12, '10': 'ifaAnycast'},
    {'1': 'ifa_multicast', '3': 2219, '4': 1, '5': 12, '10': 'ifaMulticast'},
    {'1': 'ifa_mc_users', '3': 2220, '4': 1, '5': 13, '10': 'ifaMcUsers'},
    {'1': 'has_ifa_mc_users', '3': 2221, '4': 1, '5': 8, '10': 'hasIfaMcUsers'},
    {
      '1': 'has_ifa_cacheinfo',
      '3': 2222,
      '4': 1,
      '5': 8,
      '10': 'hasIfaCacheinfo'
    },
    {'1': 'ifa_prefered', '3': 2223, '4': 1, '5': 13, '10': 'ifaPrefered'},
    {'1': 'ifa_valid', '3': 2224, '4': 1, '5': 13, '10': 'ifaValid'},
    {'1': 'ifa_cstamp', '3': 2225, '4': 1, '5': 13, '10': 'ifaCstamp'},
    {'1': 'ifa_tstamp', '3': 2226, '4': 1, '5': 13, '10': 'ifaTstamp'},
  ],
};

/// Descriptor for `AddrEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List addrEventDescriptor = $convert.base64Decode(
    'CglBZGRyRXZlbnQSHgoKaWZhX2ZhbWlseRiYESABKA1SCWlmYUZhbWlseRIkCg1pZmFfcHJlZm'
    'l4bGVuGJkRIAEoDVIMaWZhUHJlZml4bGVuEhwKCWlmYV9zY29wZRiaESABKA1SCGlmYVNjb3Bl'
    'EhwKCWlmYV9pbmRleBibESABKA1SCGlmYUluZGV4EhwKCWlmYV9mbGFncxicESABKA1SCGlmYU'
    'ZsYWdzEiAKC2lmYV9hZGRyZXNzGKIRIAEoDFIKaWZhQWRkcmVzcxIcCglpZmFfbG9jYWwYoxEg'
    'ASgMUghpZmFMb2NhbBIcCglpZmFfbGFiZWwYpBEgASgJUghpZmFMYWJlbBIkCg1pZmFfYnJvYW'
    'RjYXN0GKURIAEoDFIMaWZhQnJvYWRjYXN0EhwKCWlmYV9wcm90bximESABKA1SCGlmYVByb3Rv'
    'EiMKDWhhc19pZmFfcHJvdG8YpxEgASgIUgtoYXNJZmFQcm90bxInCg9pZmFfcnRfcHJpb3JpdH'
    'kYqBEgASgNUg1pZmFSdFByaW9yaXR5Ei4KE2hhc19pZmFfcnRfcHJpb3JpdHkYqREgASgIUhBo'
    'YXNJZmFSdFByaW9yaXR5EiAKC2lmYV9hbnljYXN0GKoRIAEoDFIKaWZhQW55Y2FzdBIkCg1pZm'
    'FfbXVsdGljYXN0GKsRIAEoDFIMaWZhTXVsdGljYXN0EiEKDGlmYV9tY191c2VycxisESABKA1S'
    'CmlmYU1jVXNlcnMSKAoQaGFzX2lmYV9tY191c2VycxitESABKAhSDWhhc0lmYU1jVXNlcnMSKw'
    'oRaGFzX2lmYV9jYWNoZWluZm8YrhEgASgIUg9oYXNJZmFDYWNoZWluZm8SIgoMaWZhX3ByZWZl'
    'cmVkGK8RIAEoDVILaWZhUHJlZmVyZWQSHAoJaWZhX3ZhbGlkGLARIAEoDVIIaWZhVmFsaWQSHg'
    'oKaWZhX2NzdGFtcBixESABKA1SCWlmYUNzdGFtcBIeCgppZmFfdHN0YW1wGLIRIAEoDVIJaWZh'
    'VHN0YW1w');

@$core.Deprecated('Use routeEventDescriptor instead')
const RouteEvent$json = {
  '1': 'RouteEvent',
  '2': [
    {'1': 'rtm_family', '3': 2300, '4': 1, '5': 13, '10': 'rtmFamily'},
    {'1': 'rtm_dst_len', '3': 2301, '4': 1, '5': 13, '10': 'rtmDstLen'},
    {'1': 'rtm_src_len', '3': 2302, '4': 1, '5': 13, '10': 'rtmSrcLen'},
    {'1': 'rtm_tos', '3': 2303, '4': 1, '5': 13, '10': 'rtmTos'},
    {'1': 'rtm_table', '3': 2304, '4': 1, '5': 13, '10': 'rtmTable'},
    {'1': 'rtm_scope', '3': 2305, '4': 1, '5': 13, '10': 'rtmScope'},
    {'1': 'rtm_type', '3': 2306, '4': 1, '5': 13, '10': 'rtmType'},
    {'1': 'rtm_protocol', '3': 2307, '4': 1, '5': 13, '10': 'rtmProtocol'},
    {'1': 'rtm_flags', '3': 2308, '4': 1, '5': 13, '10': 'rtmFlags'},
    {'1': 'rta_dst', '3': 2310, '4': 1, '5': 12, '10': 'rtaDst'},
    {'1': 'rta_src', '3': 2311, '4': 1, '5': 12, '10': 'rtaSrc'},
    {'1': 'rta_gateway', '3': 2312, '4': 1, '5': 12, '10': 'rtaGateway'},
    {'1': 'rta_prefsrc', '3': 2313, '4': 1, '5': 12, '10': 'rtaPrefsrc'},
    {'1': 'rta_oif', '3': 2314, '4': 1, '5': 13, '10': 'rtaOif'},
    {'1': 'rta_iif', '3': 2315, '4': 1, '5': 13, '10': 'rtaIif'},
    {'1': 'rta_priority', '3': 2316, '4': 1, '5': 13, '10': 'rtaPriority'},
    {
      '1': 'has_rta_priority',
      '3': 2317,
      '4': 1,
      '5': 8,
      '10': 'hasRtaPriority'
    },
    {'1': 'rta_pref', '3': 2318, '4': 1, '5': 13, '10': 'rtaPref'},
    {'1': 'has_rta_pref', '3': 2319, '4': 1, '5': 8, '10': 'hasRtaPref'},
    {'1': 'rta_mark', '3': 2320, '4': 1, '5': 13, '10': 'rtaMark'},
    {'1': 'rta_uid', '3': 2321, '4': 1, '5': 13, '10': 'rtaUid'},
    {'1': 'has_rta_uid', '3': 2322, '4': 1, '5': 8, '10': 'hasRtaUid'},
    {'1': 'rta_flow', '3': 2323, '4': 1, '5': 13, '10': 'rtaFlow'},
    {'1': 'has_rta_flow', '3': 2324, '4': 1, '5': 8, '10': 'hasRtaFlow'},
    {'1': 'rta_expires', '3': 2325, '4': 1, '5': 4, '10': 'rtaExpires'},
    {'1': 'has_rta_expires', '3': 2326, '4': 1, '5': 8, '10': 'hasRtaExpires'},
    {
      '1': 'rta_ttl_propagate',
      '3': 2327,
      '4': 1,
      '5': 13,
      '10': 'rtaTtlPropagate'
    },
    {
      '1': 'has_rta_ttl_propagate',
      '3': 2328,
      '4': 1,
      '5': 8,
      '10': 'hasRtaTtlPropagate'
    },
    {'1': 'rta_nh_id', '3': 2329, '4': 1, '5': 13, '10': 'rtaNhId'},
    {
      '1': 'has_rta_multipath',
      '3': 2330,
      '4': 1,
      '5': 8,
      '10': 'hasRtaMultipath'
    },
    {'1': 'has_rta_via', '3': 2331, '4': 1, '5': 8, '10': 'hasRtaVia'},
    {'1': 'has_rta_metrics', '3': 2332, '4': 1, '5': 8, '10': 'hasRtaMetrics'},
    {
      '1': 'has_rta_cacheinfo',
      '3': 2333,
      '4': 1,
      '5': 8,
      '10': 'hasRtaCacheinfo'
    },
    {
      '1': 'has_rta_mfc_stats',
      '3': 2334,
      '4': 1,
      '5': 8,
      '10': 'hasRtaMfcStats'
    },
    {'1': 'has_rta_newdst', '3': 2335, '4': 1, '5': 8, '10': 'hasRtaNewdst'},
    {'1': 'has_rta_encap', '3': 2336, '4': 1, '5': 8, '10': 'hasRtaEncap'},
  ],
};

/// Descriptor for `RouteEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List routeEventDescriptor = $convert.base64Decode(
    'CgpSb3V0ZUV2ZW50Eh4KCnJ0bV9mYW1pbHkY/BEgASgNUglydG1GYW1pbHkSHwoLcnRtX2RzdF'
    '9sZW4Y/REgASgNUglydG1Ec3RMZW4SHwoLcnRtX3NyY19sZW4Y/hEgASgNUglydG1TcmNMZW4S'
    'GAoHcnRtX3Rvcxj/ESABKA1SBnJ0bVRvcxIcCglydG1fdGFibGUYgBIgASgNUghydG1UYWJsZR'
    'IcCglydG1fc2NvcGUYgRIgASgNUghydG1TY29wZRIaCghydG1fdHlwZRiCEiABKA1SB3J0bVR5'
    'cGUSIgoMcnRtX3Byb3RvY29sGIMSIAEoDVILcnRtUHJvdG9jb2wSHAoJcnRtX2ZsYWdzGIQSIA'
    'EoDVIIcnRtRmxhZ3MSGAoHcnRhX2RzdBiGEiABKAxSBnJ0YURzdBIYCgdydGFfc3JjGIcSIAEo'
    'DFIGcnRhU3JjEiAKC3J0YV9nYXRld2F5GIgSIAEoDFIKcnRhR2F0ZXdheRIgCgtydGFfcHJlZn'
    'NyYxiJEiABKAxSCnJ0YVByZWZzcmMSGAoHcnRhX29pZhiKEiABKA1SBnJ0YU9pZhIYCgdydGFf'
    'aWlmGIsSIAEoDVIGcnRhSWlmEiIKDHJ0YV9wcmlvcml0eRiMEiABKA1SC3J0YVByaW9yaXR5Ei'
    'kKEGhhc19ydGFfcHJpb3JpdHkYjRIgASgIUg5oYXNSdGFQcmlvcml0eRIaCghydGFfcHJlZhiO'
    'EiABKA1SB3J0YVByZWYSIQoMaGFzX3J0YV9wcmVmGI8SIAEoCFIKaGFzUnRhUHJlZhIaCghydG'
    'FfbWFyaxiQEiABKA1SB3J0YU1hcmsSGAoHcnRhX3VpZBiREiABKA1SBnJ0YVVpZBIfCgtoYXNf'
    'cnRhX3VpZBiSEiABKAhSCWhhc1J0YVVpZBIaCghydGFfZmxvdxiTEiABKA1SB3J0YUZsb3cSIQ'
    'oMaGFzX3J0YV9mbG93GJQSIAEoCFIKaGFzUnRhRmxvdxIgCgtydGFfZXhwaXJlcxiVEiABKARS'
    'CnJ0YUV4cGlyZXMSJwoPaGFzX3J0YV9leHBpcmVzGJYSIAEoCFINaGFzUnRhRXhwaXJlcxIrCh'
    'FydGFfdHRsX3Byb3BhZ2F0ZRiXEiABKA1SD3J0YVR0bFByb3BhZ2F0ZRIyChVoYXNfcnRhX3R0'
    'bF9wcm9wYWdhdGUYmBIgASgIUhJoYXNSdGFUdGxQcm9wYWdhdGUSGwoJcnRhX25oX2lkGJkSIA'
    'EoDVIHcnRhTmhJZBIrChFoYXNfcnRhX211bHRpcGF0aBiaEiABKAhSD2hhc1J0YU11bHRpcGF0'
    'aBIfCgtoYXNfcnRhX3ZpYRibEiABKAhSCWhhc1J0YVZpYRInCg9oYXNfcnRhX21ldHJpY3MYnB'
    'IgASgIUg1oYXNSdGFNZXRyaWNzEisKEWhhc19ydGFfY2FjaGVpbmZvGJ0SIAEoCFIPaGFzUnRh'
    'Q2FjaGVpbmZvEioKEWhhc19ydGFfbWZjX3N0YXRzGJ4SIAEoCFIOaGFzUnRhTWZjU3RhdHMSJQ'
    'oOaGFzX3J0YV9uZXdkc3QYnxIgASgIUgxoYXNSdGFOZXdkc3QSIwoNaGFzX3J0YV9lbmNhcBig'
    'EiABKAhSC2hhc1J0YUVuY2Fw');

@$core.Deprecated('Use neighEventDescriptor instead')
const NeighEvent$json = {
  '1': 'NeighEvent',
  '2': [
    {'1': 'ndm_family', '3': 2400, '4': 1, '5': 13, '10': 'ndmFamily'},
    {'1': 'ndm_ifindex', '3': 2401, '4': 1, '5': 5, '10': 'ndmIfindex'},
    {'1': 'ndm_state', '3': 2402, '4': 1, '5': 13, '10': 'ndmState'},
    {'1': 'ndm_flags', '3': 2403, '4': 1, '5': 13, '10': 'ndmFlags'},
    {'1': 'ndm_type', '3': 2404, '4': 1, '5': 13, '10': 'ndmType'},
    {'1': 'nda_dst', '3': 2410, '4': 1, '5': 12, '10': 'ndaDst'},
    {'1': 'nda_lladdr', '3': 2411, '4': 1, '5': 12, '10': 'ndaLladdr'},
    {'1': 'nda_flags_ext', '3': 2412, '4': 1, '5': 13, '10': 'ndaFlagsExt'},
    {
      '1': 'has_nda_cacheinfo',
      '3': 2413,
      '4': 1,
      '5': 8,
      '10': 'hasNdaCacheinfo'
    },
    {'1': 'nda_confirmed', '3': 2414, '4': 1, '5': 13, '10': 'ndaConfirmed'},
    {'1': 'nda_used', '3': 2415, '4': 1, '5': 13, '10': 'ndaUsed'},
    {'1': 'nda_updated', '3': 2416, '4': 1, '5': 13, '10': 'ndaUpdated'},
    {'1': 'nda_refcnt', '3': 2417, '4': 1, '5': 13, '10': 'ndaRefcnt'},
    {'1': 'nda_probes', '3': 2418, '4': 1, '5': 13, '10': 'ndaProbes'},
    {'1': 'has_nda_probes', '3': 2419, '4': 1, '5': 8, '10': 'hasNdaProbes'},
    {'1': 'nda_master', '3': 2420, '4': 1, '5': 13, '10': 'ndaMaster'},
    {'1': 'has_nda_master', '3': 2421, '4': 1, '5': 8, '10': 'hasNdaMaster'},
    {'1': 'nda_vlan', '3': 2422, '4': 1, '5': 13, '10': 'ndaVlan'},
    {'1': 'has_nda_vlan', '3': 2423, '4': 1, '5': 8, '10': 'hasNdaVlan'},
    {'1': 'nda_port', '3': 2424, '4': 1, '5': 13, '10': 'ndaPort'},
    {'1': 'has_nda_port', '3': 2425, '4': 1, '5': 8, '10': 'hasNdaPort'},
    {'1': 'nda_vni', '3': 2426, '4': 1, '5': 13, '10': 'ndaVni'},
    {'1': 'has_nda_vni', '3': 2427, '4': 1, '5': 8, '10': 'hasNdaVni'},
    {'1': 'nda_src_vni', '3': 2428, '4': 1, '5': 13, '10': 'ndaSrcVni'},
    {'1': 'has_nda_src_vni', '3': 2429, '4': 1, '5': 8, '10': 'hasNdaSrcVni'},
    {'1': 'nda_ifindex', '3': 2430, '4': 1, '5': 13, '10': 'ndaIfindex'},
    {'1': 'has_nda_ifindex', '3': 2431, '4': 1, '5': 8, '10': 'hasNdaIfindex'},
    {'1': 'nda_nh_id', '3': 2432, '4': 1, '5': 13, '10': 'ndaNhId'},
    {'1': 'has_nda_nh_id', '3': 2433, '4': 1, '5': 8, '10': 'hasNdaNhId'},
    {'1': 'nda_fdb_notify', '3': 2434, '4': 1, '5': 13, '10': 'ndaFdbNotify'},
    {
      '1': 'has_nda_fdb_notify',
      '3': 2435,
      '4': 1,
      '5': 8,
      '10': 'hasNdaFdbNotify'
    },
    {
      '1': 'nda_fdb_dont_refresh',
      '3': 2436,
      '4': 1,
      '5': 8,
      '10': 'ndaFdbDontRefresh'
    },
    {'1': 'nda_protocol', '3': 2437, '4': 1, '5': 13, '10': 'ndaProtocol'},
    {
      '1': 'has_nda_protocol',
      '3': 2438,
      '4': 1,
      '5': 8,
      '10': 'hasNdaProtocol'
    },
    {
      '1': 'nda_link_netnsid',
      '3': 2439,
      '4': 1,
      '5': 5,
      '10': 'ndaLinkNetnsid'
    },
    {
      '1': 'has_nda_link_netnsid',
      '3': 2440,
      '4': 1,
      '5': 8,
      '10': 'hasNdaLinkNetnsid'
    },
  ],
};

/// Descriptor for `NeighEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List neighEventDescriptor = $convert.base64Decode(
    'CgpOZWlnaEV2ZW50Eh4KCm5kbV9mYW1pbHkY4BIgASgNUgluZG1GYW1pbHkSIAoLbmRtX2lmaW'
    '5kZXgY4RIgASgFUgpuZG1JZmluZGV4EhwKCW5kbV9zdGF0ZRjiEiABKA1SCG5kbVN0YXRlEhwK'
    'CW5kbV9mbGFncxjjEiABKA1SCG5kbUZsYWdzEhoKCG5kbV90eXBlGOQSIAEoDVIHbmRtVHlwZR'
    'IYCgduZGFfZHN0GOoSIAEoDFIGbmRhRHN0Eh4KCm5kYV9sbGFkZHIY6xIgASgMUgluZGFMbGFk'
    'ZHISIwoNbmRhX2ZsYWdzX2V4dBjsEiABKA1SC25kYUZsYWdzRXh0EisKEWhhc19uZGFfY2FjaG'
    'VpbmZvGO0SIAEoCFIPaGFzTmRhQ2FjaGVpbmZvEiQKDW5kYV9jb25maXJtZWQY7hIgASgNUgxu'
    'ZGFDb25maXJtZWQSGgoIbmRhX3VzZWQY7xIgASgNUgduZGFVc2VkEiAKC25kYV91cGRhdGVkGP'
    'ASIAEoDVIKbmRhVXBkYXRlZBIeCgpuZGFfcmVmY250GPESIAEoDVIJbmRhUmVmY250Eh4KCm5k'
    'YV9wcm9iZXMY8hIgASgNUgluZGFQcm9iZXMSJQoOaGFzX25kYV9wcm9iZXMY8xIgASgIUgxoYX'
    'NOZGFQcm9iZXMSHgoKbmRhX21hc3Rlchj0EiABKA1SCW5kYU1hc3RlchIlCg5oYXNfbmRhX21h'
    'c3Rlchj1EiABKAhSDGhhc05kYU1hc3RlchIaCghuZGFfdmxhbhj2EiABKA1SB25kYVZsYW4SIQ'
    'oMaGFzX25kYV92bGFuGPcSIAEoCFIKaGFzTmRhVmxhbhIaCghuZGFfcG9ydBj4EiABKA1SB25k'
    'YVBvcnQSIQoMaGFzX25kYV9wb3J0GPkSIAEoCFIKaGFzTmRhUG9ydBIYCgduZGFfdm5pGPoSIA'
    'EoDVIGbmRhVm5pEh8KC2hhc19uZGFfdm5pGPsSIAEoCFIJaGFzTmRhVm5pEh8KC25kYV9zcmNf'
    'dm5pGPwSIAEoDVIJbmRhU3JjVm5pEiYKD2hhc19uZGFfc3JjX3ZuaRj9EiABKAhSDGhhc05kYV'
    'NyY1ZuaRIgCgtuZGFfaWZpbmRleBj+EiABKA1SCm5kYUlmaW5kZXgSJwoPaGFzX25kYV9pZmlu'
    'ZGV4GP8SIAEoCFINaGFzTmRhSWZpbmRleBIbCgluZGFfbmhfaWQYgBMgASgNUgduZGFOaElkEi'
    'IKDWhhc19uZGFfbmhfaWQYgRMgASgIUgpoYXNOZGFOaElkEiUKDm5kYV9mZGJfbm90aWZ5GIIT'
    'IAEoDVIMbmRhRmRiTm90aWZ5EiwKEmhhc19uZGFfZmRiX25vdGlmeRiDEyABKAhSD2hhc05kYU'
    'ZkYk5vdGlmeRIwChRuZGFfZmRiX2RvbnRfcmVmcmVzaBiEEyABKAhSEW5kYUZkYkRvbnRSZWZy'
    'ZXNoEiIKDG5kYV9wcm90b2NvbBiFEyABKA1SC25kYVByb3RvY29sEikKEGhhc19uZGFfcHJvdG'
    '9jb2wYhhMgASgIUg5oYXNOZGFQcm90b2NvbBIpChBuZGFfbGlua19uZXRuc2lkGIcTIAEoBVIO'
    'bmRhTGlua05ldG5zaWQSMAoUaGFzX25kYV9saW5rX25ldG5zaWQYiBMgASgIUhFoYXNOZGFMaW'
    '5rTmV0bnNpZA==');

@$core.Deprecated('Use ruleEventDescriptor instead')
const RuleEvent$json = {
  '1': 'RuleEvent',
  '2': [
    {'1': 'family', '3': 2500, '4': 1, '5': 13, '10': 'family'},
    {'1': 'src_len', '3': 2501, '4': 1, '5': 13, '10': 'srcLen'},
    {'1': 'dst_len', '3': 2502, '4': 1, '5': 13, '10': 'dstLen'},
    {'1': 'tos', '3': 2503, '4': 1, '5': 13, '10': 'tos'},
    {'1': 'action', '3': 2504, '4': 1, '5': 13, '10': 'action'},
    {'1': 'flags', '3': 2505, '4': 1, '5': 13, '10': 'flags'},
    {'1': 'table', '3': 2506, '4': 1, '5': 13, '10': 'table'},
    {'1': 'raw_table', '3': 2507, '4': 1, '5': 13, '10': 'rawTable'},
    {'1': 'fra_priority', '3': 2510, '4': 1, '5': 13, '10': 'fraPriority'},
    {
      '1': 'has_fra_priority',
      '3': 2511,
      '4': 1,
      '5': 8,
      '10': 'hasFraPriority'
    },
    {'1': 'fra_src', '3': 2512, '4': 1, '5': 12, '10': 'fraSrc'},
    {'1': 'fra_dst', '3': 2513, '4': 1, '5': 12, '10': 'fraDst'},
    {'1': 'fra_fwmark', '3': 2514, '4': 1, '5': 13, '10': 'fraFwmark'},
    {'1': 'has_fra_fwmark', '3': 2515, '4': 1, '5': 8, '10': 'hasFraFwmark'},
    {'1': 'fra_fwmask', '3': 2516, '4': 1, '5': 13, '10': 'fraFwmask'},
    {'1': 'has_fra_fwmask', '3': 2517, '4': 1, '5': 8, '10': 'hasFraFwmask'},
    {'1': 'fra_iifname', '3': 2518, '4': 1, '5': 9, '10': 'fraIifname'},
    {'1': 'has_fra_iifname', '3': 2519, '4': 1, '5': 8, '10': 'hasFraIifname'},
    {'1': 'fra_oifname', '3': 2520, '4': 1, '5': 9, '10': 'fraOifname'},
    {'1': 'has_fra_oifname', '3': 2521, '4': 1, '5': 8, '10': 'hasFraOifname'},
    {'1': 'fra_l3mdev', '3': 2522, '4': 1, '5': 13, '10': 'fraL3mdev'},
    {'1': 'has_fra_l3mdev', '3': 2523, '4': 1, '5': 8, '10': 'hasFraL3mdev'},
    {
      '1': 'fra_uid_range_start',
      '3': 2524,
      '4': 1,
      '5': 13,
      '10': 'fraUidRangeStart'
    },
    {
      '1': 'fra_uid_range_end',
      '3': 2525,
      '4': 1,
      '5': 13,
      '10': 'fraUidRangeEnd'
    },
    {
      '1': 'has_fra_uid_range',
      '3': 2526,
      '4': 1,
      '5': 8,
      '10': 'hasFraUidRange'
    },
    {'1': 'fra_ip_proto', '3': 2527, '4': 1, '5': 13, '10': 'fraIpProto'},
    {'1': 'has_fra_ip_proto', '3': 2528, '4': 1, '5': 8, '10': 'hasFraIpProto'},
    {
      '1': 'fra_sport_range_start',
      '3': 2529,
      '4': 1,
      '5': 13,
      '10': 'fraSportRangeStart'
    },
    {
      '1': 'fra_sport_range_end',
      '3': 2530,
      '4': 1,
      '5': 13,
      '10': 'fraSportRangeEnd'
    },
    {
      '1': 'has_fra_sport_range',
      '3': 2531,
      '4': 1,
      '5': 8,
      '10': 'hasFraSportRange'
    },
    {'1': 'fra_sport_mask', '3': 2532, '4': 1, '5': 13, '10': 'fraSportMask'},
    {
      '1': 'has_fra_sport_mask',
      '3': 2533,
      '4': 1,
      '5': 8,
      '10': 'hasFraSportMask'
    },
    {
      '1': 'fra_dport_range_start',
      '3': 2534,
      '4': 1,
      '5': 13,
      '10': 'fraDportRangeStart'
    },
    {
      '1': 'fra_dport_range_end',
      '3': 2535,
      '4': 1,
      '5': 13,
      '10': 'fraDportRangeEnd'
    },
    {
      '1': 'has_fra_dport_range',
      '3': 2536,
      '4': 1,
      '5': 8,
      '10': 'hasFraDportRange'
    },
    {'1': 'fra_dport_mask', '3': 2537, '4': 1, '5': 13, '10': 'fraDportMask'},
    {
      '1': 'has_fra_dport_mask',
      '3': 2538,
      '4': 1,
      '5': 8,
      '10': 'hasFraDportMask'
    },
    {'1': 'fra_tun_id', '3': 2539, '4': 1, '5': 4, '10': 'fraTunId'},
    {'1': 'has_fra_tun_id', '3': 2540, '4': 1, '5': 8, '10': 'hasFraTunId'},
    {
      '1': 'fra_suppress_prefixlen',
      '3': 2541,
      '4': 1,
      '5': 13,
      '10': 'fraSuppressPrefixlen'
    },
    {
      '1': 'has_fra_suppress_prefixlen',
      '3': 2542,
      '4': 1,
      '5': 8,
      '10': 'hasFraSuppressPrefixlen'
    },
    {
      '1': 'fra_suppress_ifgroup',
      '3': 2543,
      '4': 1,
      '5': 13,
      '10': 'fraSuppressIfgroup'
    },
    {
      '1': 'has_fra_suppress_ifgroup',
      '3': 2544,
      '4': 1,
      '5': 8,
      '10': 'hasFraSuppressIfgroup'
    },
    {'1': 'fra_flow', '3': 2545, '4': 1, '5': 13, '10': 'fraFlow'},
    {'1': 'has_fra_flow', '3': 2546, '4': 1, '5': 8, '10': 'hasFraFlow'},
    {'1': 'rta_gateway', '3': 2547, '4': 1, '5': 12, '10': 'rtaGateway'},
    {'1': 'has_rta_gateway', '3': 2548, '4': 1, '5': 8, '10': 'hasRtaGateway'},
    {'1': 'fra_goto', '3': 2549, '4': 1, '5': 13, '10': 'fraGoto'},
    {'1': 'has_fra_goto', '3': 2550, '4': 1, '5': 8, '10': 'hasFraGoto'},
    {'1': 'fra_protocol', '3': 2551, '4': 1, '5': 13, '10': 'fraProtocol'},
    {
      '1': 'has_fra_protocol',
      '3': 2552,
      '4': 1,
      '5': 8,
      '10': 'hasFraProtocol'
    },
    {'1': 'fra_dscp', '3': 2553, '4': 1, '5': 13, '10': 'fraDscp'},
    {'1': 'has_fra_dscp', '3': 2554, '4': 1, '5': 8, '10': 'hasFraDscp'},
    {'1': 'fra_dscp_mask', '3': 2555, '4': 1, '5': 13, '10': 'fraDscpMask'},
    {
      '1': 'has_fra_dscp_mask',
      '3': 2556,
      '4': 1,
      '5': 8,
      '10': 'hasFraDscpMask'
    },
    {'1': 'fra_flowlabel', '3': 2557, '4': 1, '5': 13, '10': 'fraFlowlabel'},
    {
      '1': 'has_fra_flowlabel',
      '3': 2558,
      '4': 1,
      '5': 8,
      '10': 'hasFraFlowlabel'
    },
    {
      '1': 'fra_flowlabel_mask',
      '3': 2559,
      '4': 1,
      '5': 13,
      '10': 'fraFlowlabelMask'
    },
    {
      '1': 'has_fra_flowlabel_mask',
      '3': 2560,
      '4': 1,
      '5': 8,
      '10': 'hasFraFlowlabelMask'
    },
  ],
};

/// Descriptor for `RuleEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List ruleEventDescriptor = $convert.base64Decode(
    'CglSdWxlRXZlbnQSFwoGZmFtaWx5GMQTIAEoDVIGZmFtaWx5EhgKB3NyY19sZW4YxRMgASgNUg'
    'ZzcmNMZW4SGAoHZHN0X2xlbhjGEyABKA1SBmRzdExlbhIRCgN0b3MYxxMgASgNUgN0b3MSFwoG'
    'YWN0aW9uGMgTIAEoDVIGYWN0aW9uEhUKBWZsYWdzGMkTIAEoDVIFZmxhZ3MSFQoFdGFibGUYyh'
    'MgASgNUgV0YWJsZRIcCglyYXdfdGFibGUYyxMgASgNUghyYXdUYWJsZRIiCgxmcmFfcHJpb3Jp'
    'dHkYzhMgASgNUgtmcmFQcmlvcml0eRIpChBoYXNfZnJhX3ByaW9yaXR5GM8TIAEoCFIOaGFzRn'
    'JhUHJpb3JpdHkSGAoHZnJhX3NyYxjQEyABKAxSBmZyYVNyYxIYCgdmcmFfZHN0GNETIAEoDFIG'
    'ZnJhRHN0Eh4KCmZyYV9md21hcmsY0hMgASgNUglmcmFGd21hcmsSJQoOaGFzX2ZyYV9md21hcm'
    'sY0xMgASgIUgxoYXNGcmFGd21hcmsSHgoKZnJhX2Z3bWFzaxjUEyABKA1SCWZyYUZ3bWFzaxIl'
    'Cg5oYXNfZnJhX2Z3bWFzaxjVEyABKAhSDGhhc0ZyYUZ3bWFzaxIgCgtmcmFfaWlmbmFtZRjWEy'
    'ABKAlSCmZyYUlpZm5hbWUSJwoPaGFzX2ZyYV9paWZuYW1lGNcTIAEoCFINaGFzRnJhSWlmbmFt'
    'ZRIgCgtmcmFfb2lmbmFtZRjYEyABKAlSCmZyYU9pZm5hbWUSJwoPaGFzX2ZyYV9vaWZuYW1lGN'
    'kTIAEoCFINaGFzRnJhT2lmbmFtZRIeCgpmcmFfbDNtZGV2GNoTIAEoDVIJZnJhTDNtZGV2EiUK'
    'Dmhhc19mcmFfbDNtZGV2GNsTIAEoCFIMaGFzRnJhTDNtZGV2Ei4KE2ZyYV91aWRfcmFuZ2Vfc3'
    'RhcnQY3BMgASgNUhBmcmFVaWRSYW5nZVN0YXJ0EioKEWZyYV91aWRfcmFuZ2VfZW5kGN0TIAEo'
    'DVIOZnJhVWlkUmFuZ2VFbmQSKgoRaGFzX2ZyYV91aWRfcmFuZ2UY3hMgASgIUg5oYXNGcmFVaW'
    'RSYW5nZRIhCgxmcmFfaXBfcHJvdG8Y3xMgASgNUgpmcmFJcFByb3RvEigKEGhhc19mcmFfaXBf'
    'cHJvdG8Y4BMgASgIUg1oYXNGcmFJcFByb3RvEjIKFWZyYV9zcG9ydF9yYW5nZV9zdGFydBjhEy'
    'ABKA1SEmZyYVNwb3J0UmFuZ2VTdGFydBIuChNmcmFfc3BvcnRfcmFuZ2VfZW5kGOITIAEoDVIQ'
    'ZnJhU3BvcnRSYW5nZUVuZBIuChNoYXNfZnJhX3Nwb3J0X3JhbmdlGOMTIAEoCFIQaGFzRnJhU3'
    'BvcnRSYW5nZRIlCg5mcmFfc3BvcnRfbWFzaxjkEyABKA1SDGZyYVNwb3J0TWFzaxIsChJoYXNf'
    'ZnJhX3Nwb3J0X21hc2sY5RMgASgIUg9oYXNGcmFTcG9ydE1hc2sSMgoVZnJhX2Rwb3J0X3Jhbm'
    'dlX3N0YXJ0GOYTIAEoDVISZnJhRHBvcnRSYW5nZVN0YXJ0Ei4KE2ZyYV9kcG9ydF9yYW5nZV9l'
    'bmQY5xMgASgNUhBmcmFEcG9ydFJhbmdlRW5kEi4KE2hhc19mcmFfZHBvcnRfcmFuZ2UY6BMgAS'
    'gIUhBoYXNGcmFEcG9ydFJhbmdlEiUKDmZyYV9kcG9ydF9tYXNrGOkTIAEoDVIMZnJhRHBvcnRN'
    'YXNrEiwKEmhhc19mcmFfZHBvcnRfbWFzaxjqEyABKAhSD2hhc0ZyYURwb3J0TWFzaxIdCgpmcm'
    'FfdHVuX2lkGOsTIAEoBFIIZnJhVHVuSWQSJAoOaGFzX2ZyYV90dW5faWQY7BMgASgIUgtoYXNG'
    'cmFUdW5JZBI1ChZmcmFfc3VwcHJlc3NfcHJlZml4bGVuGO0TIAEoDVIUZnJhU3VwcHJlc3NQcm'
    'VmaXhsZW4SPAoaaGFzX2ZyYV9zdXBwcmVzc19wcmVmaXhsZW4Y7hMgASgIUhdoYXNGcmFTdXBw'
    'cmVzc1ByZWZpeGxlbhIxChRmcmFfc3VwcHJlc3NfaWZncm91cBjvEyABKA1SEmZyYVN1cHByZX'
    'NzSWZncm91cBI4ChhoYXNfZnJhX3N1cHByZXNzX2lmZ3JvdXAY8BMgASgIUhVoYXNGcmFTdXBw'
    'cmVzc0lmZ3JvdXASGgoIZnJhX2Zsb3cY8RMgASgNUgdmcmFGbG93EiEKDGhhc19mcmFfZmxvdx'
    'jyEyABKAhSCmhhc0ZyYUZsb3cSIAoLcnRhX2dhdGV3YXkY8xMgASgMUgpydGFHYXRld2F5EicK'
    'D2hhc19ydGFfZ2F0ZXdheRj0EyABKAhSDWhhc1J0YUdhdGV3YXkSGgoIZnJhX2dvdG8Y9RMgAS'
    'gNUgdmcmFHb3RvEiEKDGhhc19mcmFfZ290bxj2EyABKAhSCmhhc0ZyYUdvdG8SIgoMZnJhX3By'
    'b3RvY29sGPcTIAEoDVILZnJhUHJvdG9jb2wSKQoQaGFzX2ZyYV9wcm90b2NvbBj4EyABKAhSDm'
    'hhc0ZyYVByb3RvY29sEhoKCGZyYV9kc2NwGPkTIAEoDVIHZnJhRHNjcBIhCgxoYXNfZnJhX2Rz'
    'Y3AY+hMgASgIUgpoYXNGcmFEc2NwEiMKDWZyYV9kc2NwX21hc2sY+xMgASgNUgtmcmFEc2NwTW'
    'FzaxIqChFoYXNfZnJhX2RzY3BfbWFzaxj8EyABKAhSDmhhc0ZyYURzY3BNYXNrEiQKDWZyYV9m'
    'bG93bGFiZWwY/RMgASgNUgxmcmFGbG93bGFiZWwSKwoRaGFzX2ZyYV9mbG93bGFiZWwY/hMgAS'
    'gIUg9oYXNGcmFGbG93bGFiZWwSLQoSZnJhX2Zsb3dsYWJlbF9tYXNrGP8TIAEoDVIQZnJhRmxv'
    'd2xhYmVsTWFzaxI0ChZoYXNfZnJhX2Zsb3dsYWJlbF9tYXNrGIAUIAEoCFITaGFzRnJhRmxvd2'
    'xhYmVsTWFzaw==');
