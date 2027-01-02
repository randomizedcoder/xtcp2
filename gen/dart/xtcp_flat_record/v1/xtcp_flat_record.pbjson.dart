// This is a generated file - do not edit.
//
// Generated from xtcp_flat_record/v1/xtcp_flat_record.proto.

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
      '6': '.xtcp_flat_record.v1.XtcpFlatRecord',
      '10': 'row'
    },
  ],
};

/// Descriptor for `Envelope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List envelopeDescriptor = $convert.base64Decode(
    'CghFbnZlbG9wZRI1CgNyb3cYCiADKAsyIy54dGNwX2ZsYXRfcmVjb3JkLnYxLlh0Y3BGbGF0Um'
    'Vjb3JkUgNyb3c=');

@$core.Deprecated('Use xtcpFlatRecordDescriptor instead')
const XtcpFlatRecord$json = {
  '1': 'XtcpFlatRecord',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'daemon_version', '3': 2, '4': 1, '5': 9, '10': 'daemonVersion'},
    {'1': 'platform', '3': 3, '4': 1, '5': 9, '10': 'platform'},
    {'1': 'kernel_version', '3': 4, '4': 1, '5': 9, '10': 'kernelVersion'},
    {'1': 'timestamp_ns', '3': 10, '4': 1, '5': 3, '10': 'timestampNs'},
    {'1': 'hostname', '3': 20, '4': 1, '5': 9, '10': 'hostname'},
    {'1': 'location', '3': 21, '4': 1, '5': 9, '10': 'location'},
    {'1': 'agent_id', '3': 22, '4': 1, '5': 9, '10': 'agentId'},
    {'1': 'host_boot_id', '3': 23, '4': 1, '5': 9, '10': 'hostBootId'},
    {'1': 'collection_id', '3': 24, '4': 1, '5': 9, '10': 'collectionId'},
    {
      '1': 'treatment_state_revision',
      '3': 25,
      '4': 1,
      '5': 4,
      '10': 'treatmentStateRevision'
    },
    {
      '1': 'treatment_assignment_id',
      '3': 26,
      '4': 1,
      '5': 9,
      '10': 'treatmentAssignmentId'
    },
    {
      '1': 'treatment_generation',
      '3': 27,
      '4': 1,
      '5': 4,
      '10': 'treatmentGeneration'
    },
    {
      '1': 'treatment_applied_timestamp_ns',
      '3': 28,
      '4': 1,
      '5': 3,
      '10': 'treatmentAppliedTimestampNs'
    },
    {
      '1': 'treatment_algorithm_exposed',
      '3': 29,
      '4': 1,
      '5': 8,
      '10': 'treatmentAlgorithmExposed'
    },
    {'1': 'netns', '3': 30, '4': 1, '5': 9, '10': 'netns'},
    {'1': 'netns_inode', '3': 31, '4': 1, '5': 4, '10': 'netnsInode'},
    {'1': 'nsid', '3': 32, '4': 1, '5': 13, '10': 'nsid'},
    {'1': 'nsid_assigned', '3': 33, '4': 1, '5': 8, '10': 'nsidAssigned'},
    {'1': 'container_id', '3': 40, '4': 1, '5': 9, '10': 'containerId'},
    {
      '1': 'container_runtime',
      '3': 41,
      '4': 1,
      '5': 9,
      '10': 'containerRuntime'
    },
    {'1': 'container_name', '3': 42, '4': 1, '5': 9, '10': 'containerName'},
    {'1': 'container_image', '3': 43, '4': 1, '5': 9, '10': 'containerImage'},
    {'1': 'label', '3': 50, '4': 1, '5': 9, '10': 'label'},
    {'1': 'tag', '3': 51, '4': 1, '5': 9, '10': 'tag'},
    {'1': 'record_counter', '3': 60, '4': 1, '5': 4, '10': 'recordCounter'},
    {'1': 'socket_fd', '3': 61, '4': 1, '5': 4, '10': 'socketFd'},
    {'1': 'netlinker_id', '3': 62, '4': 1, '5': 4, '10': 'netlinkerId'},
    {'1': 'uplink1_ifname', '3': 100, '4': 1, '5': 9, '10': 'uplink1Ifname'},
    {
      '1': 'uplink1_nic_driver',
      '3': 101,
      '4': 1,
      '5': 9,
      '10': 'uplink1NicDriver'
    },
    {
      '1': 'uplink1_nic_model',
      '3': 102,
      '4': 1,
      '5': 9,
      '10': 'uplink1NicModel'
    },
    {
      '1': 'uplink1_nic_pci_vendor',
      '3': 103,
      '4': 1,
      '5': 13,
      '10': 'uplink1NicPciVendor'
    },
    {
      '1': 'uplink1_nic_pci_device',
      '3': 104,
      '4': 1,
      '5': 13,
      '10': 'uplink1NicPciDevice'
    },
    {
      '1': 'uplink1_nic_bus_info',
      '3': 105,
      '4': 1,
      '5': 9,
      '10': 'uplink1NicBusInfo'
    },
    {
      '1': 'uplink1_nic_speed_mbps',
      '3': 106,
      '4': 1,
      '5': 13,
      '10': 'uplink1NicSpeedMbps'
    },
    {
      '1': 'uplink1_nic_fw_version',
      '3': 107,
      '4': 1,
      '5': 9,
      '10': 'uplink1NicFwVersion'
    },
    {
      '1': 'uplink1_lldp_chassis_name',
      '3': 120,
      '4': 1,
      '5': 9,
      '10': 'uplink1LldpChassisName'
    },
    {
      '1': 'uplink1_lldp_chassis_id',
      '3': 121,
      '4': 1,
      '5': 9,
      '10': 'uplink1LldpChassisId'
    },
    {
      '1': 'uplink1_lldp_mgmt_ip',
      '3': 122,
      '4': 1,
      '5': 9,
      '10': 'uplink1LldpMgmtIp'
    },
    {
      '1': 'uplink1_lldp_port_id',
      '3': 123,
      '4': 1,
      '5': 9,
      '10': 'uplink1LldpPortId'
    },
    {
      '1': 'uplink1_lldp_port_descr',
      '3': 124,
      '4': 1,
      '5': 9,
      '10': 'uplink1LldpPortDescr'
    },
    {'1': 'uplink2_ifname', '3': 200, '4': 1, '5': 9, '10': 'uplink2Ifname'},
    {
      '1': 'uplink2_nic_driver',
      '3': 201,
      '4': 1,
      '5': 9,
      '10': 'uplink2NicDriver'
    },
    {
      '1': 'uplink2_nic_model',
      '3': 202,
      '4': 1,
      '5': 9,
      '10': 'uplink2NicModel'
    },
    {
      '1': 'uplink2_nic_pci_vendor',
      '3': 203,
      '4': 1,
      '5': 13,
      '10': 'uplink2NicPciVendor'
    },
    {
      '1': 'uplink2_nic_pci_device',
      '3': 204,
      '4': 1,
      '5': 13,
      '10': 'uplink2NicPciDevice'
    },
    {
      '1': 'uplink2_nic_bus_info',
      '3': 205,
      '4': 1,
      '5': 9,
      '10': 'uplink2NicBusInfo'
    },
    {
      '1': 'uplink2_nic_speed_mbps',
      '3': 206,
      '4': 1,
      '5': 13,
      '10': 'uplink2NicSpeedMbps'
    },
    {
      '1': 'uplink2_nic_fw_version',
      '3': 207,
      '4': 1,
      '5': 9,
      '10': 'uplink2NicFwVersion'
    },
    {
      '1': 'uplink2_lldp_chassis_name',
      '3': 220,
      '4': 1,
      '5': 9,
      '10': 'uplink2LldpChassisName'
    },
    {
      '1': 'uplink2_lldp_chassis_id',
      '3': 221,
      '4': 1,
      '5': 9,
      '10': 'uplink2LldpChassisId'
    },
    {
      '1': 'uplink2_lldp_mgmt_ip',
      '3': 222,
      '4': 1,
      '5': 9,
      '10': 'uplink2LldpMgmtIp'
    },
    {
      '1': 'uplink2_lldp_port_id',
      '3': 223,
      '4': 1,
      '5': 9,
      '10': 'uplink2LldpPortId'
    },
    {
      '1': 'uplink2_lldp_port_descr',
      '3': 224,
      '4': 1,
      '5': 9,
      '10': 'uplink2LldpPortDescr'
    },
    {
      '1': 'enrich_socket_interface_name',
      '3': 300,
      '4': 1,
      '5': 9,
      '10': 'enrichSocketInterfaceName'
    },
    {
      '1': 'enrich_socket_dest_locality',
      '3': 310,
      '4': 1,
      '5': 14,
      '6': '.xtcp_flat_record.v1.XtcpFlatRecord.Locality',
      '10': 'enrichSocketDestLocality'
    },
    {
      '1': 'enrich_socket_dest_egress_ifindex',
      '3': 311,
      '4': 1,
      '5': 13,
      '10': 'enrichSocketDestEgressIfindex'
    },
    {
      '1': 'enrich_socket_dest_egress_ifname',
      '3': 312,
      '4': 1,
      '5': 9,
      '10': 'enrichSocketDestEgressIfname'
    },
    {
      '1': 'enrich_socket_dest_asn',
      '3': 320,
      '4': 1,
      '5': 4,
      '10': 'enrichSocketDestAsn'
    },
    {
      '1': 'enrich_socket_dest_next_hop_asn',
      '3': 321,
      '4': 1,
      '5': 4,
      '10': 'enrichSocketDestNextHopAsn'
    },
    {
      '1': 'enrich_socket_dest_network_owner',
      '3': 322,
      '4': 1,
      '5': 9,
      '10': 'enrichSocketDestNetworkOwner'
    },
    {
      '1': 'inet_diag_msg_family',
      '3': 1001,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgFamily'
    },
    {
      '1': 'inet_diag_msg_state',
      '3': 1002,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgState'
    },
    {
      '1': 'inet_diag_msg_timer',
      '3': 1003,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgTimer'
    },
    {
      '1': 'inet_diag_msg_retrans',
      '3': 1004,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgRetrans'
    },
    {
      '1': 'inet_diag_msg_socket_source_port',
      '3': 1005,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgSocketSourcePort'
    },
    {
      '1': 'inet_diag_msg_socket_destination_port',
      '3': 1006,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgSocketDestinationPort'
    },
    {
      '1': 'inet_diag_msg_socket_source',
      '3': 1007,
      '4': 1,
      '5': 12,
      '10': 'inetDiagMsgSocketSource'
    },
    {
      '1': 'inet_diag_msg_socket_destination',
      '3': 1008,
      '4': 1,
      '5': 12,
      '10': 'inetDiagMsgSocketDestination'
    },
    {
      '1': 'inet_diag_msg_socket_interface',
      '3': 1009,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgSocketInterface'
    },
    {
      '1': 'inet_diag_msg_socket_cookie',
      '3': 1010,
      '4': 1,
      '5': 4,
      '10': 'inetDiagMsgSocketCookie'
    },
    {
      '1': 'inet_diag_msg_expires',
      '3': 1013,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgExpires'
    },
    {
      '1': 'inet_diag_msg_rqueue',
      '3': 1014,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgRqueue'
    },
    {
      '1': 'inet_diag_msg_wqueue',
      '3': 1015,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgWqueue'
    },
    {
      '1': 'inet_diag_msg_uid',
      '3': 1016,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgUid'
    },
    {
      '1': 'inet_diag_msg_inode',
      '3': 1017,
      '4': 1,
      '5': 13,
      '10': 'inetDiagMsgInode'
    },
    {'1': 'mem_info_rmem', '3': 1101, '4': 1, '5': 13, '10': 'memInfoRmem'},
    {'1': 'mem_info_wmem', '3': 1102, '4': 1, '5': 13, '10': 'memInfoWmem'},
    {'1': 'mem_info_fmem', '3': 1103, '4': 1, '5': 13, '10': 'memInfoFmem'},
    {'1': 'mem_info_tmem', '3': 1104, '4': 1, '5': 13, '10': 'memInfoTmem'},
    {'1': 'tcp_info_state', '3': 1201, '4': 1, '5': 13, '10': 'tcpInfoState'},
    {
      '1': 'tcp_info_ca_state',
      '3': 1202,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoCaState'
    },
    {
      '1': 'tcp_info_retransmits',
      '3': 1203,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRetransmits'
    },
    {'1': 'tcp_info_probes', '3': 1204, '4': 1, '5': 13, '10': 'tcpInfoProbes'},
    {
      '1': 'tcp_info_backoff',
      '3': 1205,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoBackoff'
    },
    {
      '1': 'tcp_info_options',
      '3': 1206,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoOptions'
    },
    {
      '1': 'tcp_info_snd_wscale',
      '3': 1207,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoSndWscale'
    },
    {
      '1': 'tcp_info_rcv_wscale',
      '3': 1208,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRcvWscale'
    },
    {
      '1': 'tcp_info_delivery_rate_app_limited',
      '3': 1209,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDeliveryRateAppLimited'
    },
    {
      '1': 'tcp_info_fastopen_client_fail',
      '3': 1210,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoFastopenClientFail'
    },
    {'1': 'tcp_info_rto', '3': 1215, '4': 1, '5': 13, '10': 'tcpInfoRto'},
    {'1': 'tcp_info_ato', '3': 1216, '4': 1, '5': 13, '10': 'tcpInfoAto'},
    {
      '1': 'tcp_info_snd_mss',
      '3': 1217,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoSndMss'
    },
    {
      '1': 'tcp_info_rcv_mss',
      '3': 1218,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRcvMss'
    },
    {
      '1': 'tcp_info_unacked',
      '3': 1219,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoUnacked'
    },
    {'1': 'tcp_info_sacked', '3': 1220, '4': 1, '5': 13, '10': 'tcpInfoSacked'},
    {'1': 'tcp_info_lost', '3': 1221, '4': 1, '5': 13, '10': 'tcpInfoLost'},
    {
      '1': 'tcp_info_retrans',
      '3': 1222,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRetrans'
    },
    {
      '1': 'tcp_info_fackets',
      '3': 1223,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoFackets'
    },
    {
      '1': 'tcp_info_last_data_sent',
      '3': 1224,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoLastDataSent'
    },
    {
      '1': 'tcp_info_last_ack_sent',
      '3': 1225,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoLastAckSent'
    },
    {
      '1': 'tcp_info_last_data_recv',
      '3': 1226,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoLastDataRecv'
    },
    {
      '1': 'tcp_info_last_ack_recv',
      '3': 1227,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoLastAckRecv'
    },
    {'1': 'tcp_info_pmtu', '3': 1228, '4': 1, '5': 13, '10': 'tcpInfoPmtu'},
    {
      '1': 'tcp_info_rcv_ssthresh',
      '3': 1229,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRcvSsthresh'
    },
    {'1': 'tcp_info_rtt', '3': 1230, '4': 1, '5': 13, '10': 'tcpInfoRtt'},
    {'1': 'tcp_info_rttvar', '3': 1231, '4': 1, '5': 13, '10': 'tcpInfoRttvar'},
    {
      '1': 'tcp_info_snd_ssthresh',
      '3': 1232,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoSndSsthresh'
    },
    {
      '1': 'tcp_info_snd_cwnd',
      '3': 1233,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoSndCwnd'
    },
    {'1': 'tcp_info_advmss', '3': 1234, '4': 1, '5': 13, '10': 'tcpInfoAdvmss'},
    {
      '1': 'tcp_info_reordering',
      '3': 1235,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoReordering'
    },
    {
      '1': 'tcp_info_rcv_rtt',
      '3': 1236,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRcvRtt'
    },
    {
      '1': 'tcp_info_rcv_space',
      '3': 1237,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRcvSpace'
    },
    {
      '1': 'tcp_info_total_retrans',
      '3': 1238,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoTotalRetrans'
    },
    {
      '1': 'tcp_info_pacing_rate',
      '3': 1239,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoPacingRate'
    },
    {
      '1': 'tcp_info_max_pacing_rate',
      '3': 1240,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoMaxPacingRate'
    },
    {
      '1': 'tcp_info_bytes_acked',
      '3': 1241,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoBytesAcked'
    },
    {
      '1': 'tcp_info_bytes_received',
      '3': 1242,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoBytesReceived'
    },
    {
      '1': 'tcp_info_segs_out',
      '3': 1243,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoSegsOut'
    },
    {
      '1': 'tcp_info_segs_in',
      '3': 1244,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoSegsIn'
    },
    {
      '1': 'tcp_info_notsent_bytes',
      '3': 1245,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoNotsentBytes'
    },
    {
      '1': 'tcp_info_min_rtt',
      '3': 1246,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoMinRtt'
    },
    {
      '1': 'tcp_info_data_segs_in',
      '3': 1247,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDataSegsIn'
    },
    {
      '1': 'tcp_info_data_segs_out',
      '3': 1248,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDataSegsOut'
    },
    {
      '1': 'tcp_info_delivery_rate',
      '3': 1249,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoDeliveryRate'
    },
    {
      '1': 'tcp_info_busy_time',
      '3': 1250,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoBusyTime'
    },
    {
      '1': 'tcp_info_rwnd_limited',
      '3': 1251,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoRwndLimited'
    },
    {
      '1': 'tcp_info_sndbuf_limited',
      '3': 1252,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoSndbufLimited'
    },
    {
      '1': 'tcp_info_delivered',
      '3': 1253,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDelivered'
    },
    {
      '1': 'tcp_info_delivered_ce',
      '3': 1254,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDeliveredCe'
    },
    {
      '1': 'tcp_info_bytes_sent',
      '3': 1255,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoBytesSent'
    },
    {
      '1': 'tcp_info_bytes_retrans',
      '3': 1256,
      '4': 1,
      '5': 4,
      '10': 'tcpInfoBytesRetrans'
    },
    {
      '1': 'tcp_info_dsack_dups',
      '3': 1257,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDsackDups'
    },
    {
      '1': 'tcp_info_reord_seen',
      '3': 1258,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoReordSeen'
    },
    {
      '1': 'tcp_info_rcv_ooopack',
      '3': 1259,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRcvOoopack'
    },
    {
      '1': 'tcp_info_snd_wnd',
      '3': 1260,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoSndWnd'
    },
    {
      '1': 'tcp_info_rcv_wnd',
      '3': 1261,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoRcvWnd'
    },
    {'1': 'tcp_info_rehash', '3': 1262, '4': 1, '5': 13, '10': 'tcpInfoRehash'},
    {
      '1': 'tcp_info_total_rto',
      '3': 1263,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoTotalRto'
    },
    {
      '1': 'tcp_info_total_rto_recoveries',
      '3': 1264,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoTotalRtoRecoveries'
    },
    {
      '1': 'tcp_info_total_rto_time',
      '3': 1265,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoTotalRtoTime'
    },
    {
      '1': 'tcp_info_received_ce',
      '3': 1266,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoReceivedCe'
    },
    {
      '1': 'tcp_info_delivered_e1_bytes',
      '3': 1267,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDeliveredE1Bytes'
    },
    {
      '1': 'tcp_info_delivered_e0_bytes',
      '3': 1268,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDeliveredE0Bytes'
    },
    {
      '1': 'tcp_info_delivered_ce_bytes',
      '3': 1269,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoDeliveredCeBytes'
    },
    {
      '1': 'tcp_info_received_e1_bytes',
      '3': 1270,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoReceivedE1Bytes'
    },
    {
      '1': 'tcp_info_received_e0_bytes',
      '3': 1271,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoReceivedE0Bytes'
    },
    {
      '1': 'tcp_info_received_ce_bytes',
      '3': 1272,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoReceivedCeBytes'
    },
    {
      '1': 'tcp_info_ecn_mode',
      '3': 1273,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoEcnMode'
    },
    {
      '1': 'tcp_info_accecn_opt_seen',
      '3': 1274,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoAccecnOptSeen'
    },
    {
      '1': 'tcp_info_accecn_fail_mode',
      '3': 1275,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoAccecnFailMode'
    },
    {
      '1': 'tcp_info_options2',
      '3': 1276,
      '4': 1,
      '5': 13,
      '10': 'tcpInfoOptions2'
    },
    {'1': 'inet_diag_cong', '3': 1300, '4': 1, '5': 9, '10': 'inetDiagCong'},
    {
      '1': 'inet_diag_cong_enum',
      '3': 1301,
      '4': 1,
      '5': 14,
      '6': '.xtcp_flat_record.v1.XtcpFlatRecord.CongestionAlgorithm',
      '10': 'inetDiagCongEnum'
    },
    {'1': 'inet_diag_tos', '3': 1401, '4': 1, '5': 13, '10': 'inetDiagTos'},
    {
      '1': 'inet_diag_tclass',
      '3': 1402,
      '4': 1,
      '5': 13,
      '10': 'inetDiagTclass'
    },
    {
      '1': 'sk_mem_info_rmem_alloc',
      '3': 1501,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoRmemAlloc'
    },
    {
      '1': 'sk_mem_info_rcvbuf',
      '3': 1502,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoRcvbuf'
    },
    {
      '1': 'sk_mem_info_wmem_alloc',
      '3': 1503,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoWmemAlloc'
    },
    {
      '1': 'sk_mem_info_sndbuf',
      '3': 1504,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoSndbuf'
    },
    {
      '1': 'sk_mem_info_fwd_alloc',
      '3': 1505,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoFwdAlloc'
    },
    {
      '1': 'sk_mem_info_wmem_queued',
      '3': 1506,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoWmemQueued'
    },
    {
      '1': 'sk_mem_info_optmem',
      '3': 1507,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoOptmem'
    },
    {
      '1': 'sk_mem_info_backlog',
      '3': 1508,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoBacklog'
    },
    {
      '1': 'sk_mem_info_drops',
      '3': 1509,
      '4': 1,
      '5': 13,
      '10': 'skMemInfoDrops'
    },
    {
      '1': 'inet_diag_shutdown',
      '3': 1600,
      '4': 1,
      '5': 13,
      '10': 'inetDiagShutdown'
    },
    {
      '1': 'vegas_info_enabled',
      '3': 1701,
      '4': 1,
      '5': 13,
      '10': 'vegasInfoEnabled'
    },
    {
      '1': 'vegas_info_rttcnt',
      '3': 1702,
      '4': 1,
      '5': 13,
      '10': 'vegasInfoRttcnt'
    },
    {'1': 'vegas_info_rtt', '3': 1703, '4': 1, '5': 13, '10': 'vegasInfoRtt'},
    {
      '1': 'vegas_info_minrtt',
      '3': 1704,
      '4': 1,
      '5': 13,
      '10': 'vegasInfoMinrtt'
    },
    {
      '1': 'dctcp_info_enabled',
      '3': 1801,
      '4': 1,
      '5': 13,
      '10': 'dctcpInfoEnabled'
    },
    {
      '1': 'dctcp_info_ce_state',
      '3': 1802,
      '4': 1,
      '5': 13,
      '10': 'dctcpInfoCeState'
    },
    {
      '1': 'dctcp_info_alpha',
      '3': 1803,
      '4': 1,
      '5': 13,
      '10': 'dctcpInfoAlpha'
    },
    {
      '1': 'dctcp_info_ab_ecn',
      '3': 1804,
      '4': 1,
      '5': 13,
      '10': 'dctcpInfoAbEcn'
    },
    {
      '1': 'dctcp_info_ab_tot',
      '3': 1805,
      '4': 1,
      '5': 13,
      '10': 'dctcpInfoAbTot'
    },
    {'1': 'bbr_info_bw_lo', '3': 1901, '4': 1, '5': 13, '10': 'bbrInfoBwLo'},
    {'1': 'bbr_info_bw_hi', '3': 1902, '4': 1, '5': 13, '10': 'bbrInfoBwHi'},
    {
      '1': 'bbr_info_min_rtt',
      '3': 1903,
      '4': 1,
      '5': 13,
      '10': 'bbrInfoMinRtt'
    },
    {
      '1': 'bbr_info_pacing_gain',
      '3': 1904,
      '4': 1,
      '5': 13,
      '10': 'bbrInfoPacingGain'
    },
    {
      '1': 'bbr_info_cwnd_gain',
      '3': 1905,
      '4': 1,
      '5': 13,
      '10': 'bbrInfoCwndGain'
    },
    {
      '1': 'inet_diag_class_id',
      '3': 2001,
      '4': 1,
      '5': 13,
      '10': 'inetDiagClassId'
    },
    {
      '1': 'inet_diag_sockopt',
      '3': 2002,
      '4': 1,
      '5': 13,
      '10': 'inetDiagSockopt'
    },
    {
      '1': 'inet_diag_cgroup_id',
      '3': 2003,
      '4': 1,
      '5': 4,
      '10': 'inetDiagCgroupId'
    },
  ],
  '4': [XtcpFlatRecord_Locality$json, XtcpFlatRecord_CongestionAlgorithm$json],
  '9': [
    {'1': 301, '2': 302},
    {'1': 302, '2': 303},
    {'1': 1011, '2': 1012},
    {'1': 1012, '2': 1013},
    {'1': 1018, '2': 1019},
    {'1': 1019, '2': 1020},
    {'1': 2103, '2': 2104},
  ],
  '10': [
    'inet_diag_msg_socket_dest_asn',
    'inet_diag_msg_socket_next_hop_asn',
    'inet_diag_msg_socket_dest_network_owner',
    'inet_diag_msg_socket_dest_locality',
    'enrich_socket_next_hop_asn',
    'tcp_info_send_scale',
    'tcp_info_rcv_scale',
    'tcp_info_fast_open_client_failed',
    'tcp_info_rtt_var',
    'tcp_info_adv_mss',
    'tcp_info_not_sent_bytes',
    'sk_mem_info_rcv_buf',
    'sk_mem_info_snd_buf',
    'vegas_info_rtt_cnt',
    'vegas_info_min_rtt',
    'congestion_algorithm_string',
    'congestion_algorithm_enum',
    'type_of_service',
    'traffic_class',
    'shutdown_state',
    'class_id',
    'sock_opt',
    'c_group'
  ],
};

@$core.Deprecated('Use xtcpFlatRecordDescriptor instead')
const XtcpFlatRecord_Locality$json = {
  '1': 'Locality',
  '2': [
    {'1': 'LOCALITY_UNSPECIFIED', '2': 0},
    {'1': 'LOCALITY_SELF', '2': 1},
    {'1': 'LOCALITY_LOCAL_SUBNET', '2': 2},
    {'1': 'LOCALITY_REMOTE', '2': 3},
  ],
};

@$core.Deprecated('Use xtcpFlatRecordDescriptor instead')
const XtcpFlatRecord_CongestionAlgorithm$json = {
  '1': 'CongestionAlgorithm',
  '2': [
    {'1': 'CONGESTION_ALGORITHM_UNSPECIFIED', '2': 0},
    {'1': 'CONGESTION_ALGORITHM_CUBIC', '2': 1},
    {'1': 'CONGESTION_ALGORITHM_DCTCP', '2': 2},
    {'1': 'CONGESTION_ALGORITHM_VEGAS', '2': 3},
    {'1': 'CONGESTION_ALGORITHM_PRAGUE', '2': 4},
    {'1': 'CONGESTION_ALGORITHM_BBR1', '2': 5},
    {'1': 'CONGESTION_ALGORITHM_BBR2', '2': 6},
    {'1': 'CONGESTION_ALGORITHM_BBR3', '2': 7},
  ],
};

/// Descriptor for `XtcpFlatRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List xtcpFlatRecordDescriptor = $convert.base64Decode(
    'Cg5YdGNwRmxhdFJlY29yZBIlCg5zY2hlbWFfdmVyc2lvbhgBIAEoDVINc2NoZW1hVmVyc2lvbh'
    'IlCg5kYWVtb25fdmVyc2lvbhgCIAEoCVINZGFlbW9uVmVyc2lvbhIaCghwbGF0Zm9ybRgDIAEo'
    'CVIIcGxhdGZvcm0SJQoOa2VybmVsX3ZlcnNpb24YBCABKAlSDWtlcm5lbFZlcnNpb24SIQoMdG'
    'ltZXN0YW1wX25zGAogASgDUgt0aW1lc3RhbXBOcxIaCghob3N0bmFtZRgUIAEoCVIIaG9zdG5h'
    'bWUSGgoIbG9jYXRpb24YFSABKAlSCGxvY2F0aW9uEhkKCGFnZW50X2lkGBYgASgJUgdhZ2VudE'
    'lkEiAKDGhvc3RfYm9vdF9pZBgXIAEoCVIKaG9zdEJvb3RJZBIjCg1jb2xsZWN0aW9uX2lkGBgg'
    'ASgJUgxjb2xsZWN0aW9uSWQSOAoYdHJlYXRtZW50X3N0YXRlX3JldmlzaW9uGBkgASgEUhZ0cm'
    'VhdG1lbnRTdGF0ZVJldmlzaW9uEjYKF3RyZWF0bWVudF9hc3NpZ25tZW50X2lkGBogASgJUhV0'
    'cmVhdG1lbnRBc3NpZ25tZW50SWQSMQoUdHJlYXRtZW50X2dlbmVyYXRpb24YGyABKARSE3RyZW'
    'F0bWVudEdlbmVyYXRpb24SQwoedHJlYXRtZW50X2FwcGxpZWRfdGltZXN0YW1wX25zGBwgASgD'
    'Uht0cmVhdG1lbnRBcHBsaWVkVGltZXN0YW1wTnMSPgobdHJlYXRtZW50X2FsZ29yaXRobV9leH'
    'Bvc2VkGB0gASgIUhl0cmVhdG1lbnRBbGdvcml0aG1FeHBvc2VkEhQKBW5ldG5zGB4gASgJUgVu'
    'ZXRucxIfCgtuZXRuc19pbm9kZRgfIAEoBFIKbmV0bnNJbm9kZRISCgRuc2lkGCAgASgNUgRuc2'
    'lkEiMKDW5zaWRfYXNzaWduZWQYISABKAhSDG5zaWRBc3NpZ25lZBIhCgxjb250YWluZXJfaWQY'
    'KCABKAlSC2NvbnRhaW5lcklkEisKEWNvbnRhaW5lcl9ydW50aW1lGCkgASgJUhBjb250YWluZX'
    'JSdW50aW1lEiUKDmNvbnRhaW5lcl9uYW1lGCogASgJUg1jb250YWluZXJOYW1lEicKD2NvbnRh'
    'aW5lcl9pbWFnZRgrIAEoCVIOY29udGFpbmVySW1hZ2USFAoFbGFiZWwYMiABKAlSBWxhYmVsEh'
    'AKA3RhZxgzIAEoCVIDdGFnEiUKDnJlY29yZF9jb3VudGVyGDwgASgEUg1yZWNvcmRDb3VudGVy'
    'EhsKCXNvY2tldF9mZBg9IAEoBFIIc29ja2V0RmQSIQoMbmV0bGlua2VyX2lkGD4gASgEUgtuZX'
    'RsaW5rZXJJZBIlCg51cGxpbmsxX2lmbmFtZRhkIAEoCVINdXBsaW5rMUlmbmFtZRIsChJ1cGxp'
    'bmsxX25pY19kcml2ZXIYZSABKAlSEHVwbGluazFOaWNEcml2ZXISKgoRdXBsaW5rMV9uaWNfbW'
    '9kZWwYZiABKAlSD3VwbGluazFOaWNNb2RlbBIzChZ1cGxpbmsxX25pY19wY2lfdmVuZG9yGGcg'
    'ASgNUhN1cGxpbmsxTmljUGNpVmVuZG9yEjMKFnVwbGluazFfbmljX3BjaV9kZXZpY2UYaCABKA'
    '1SE3VwbGluazFOaWNQY2lEZXZpY2USLwoUdXBsaW5rMV9uaWNfYnVzX2luZm8YaSABKAlSEXVw'
    'bGluazFOaWNCdXNJbmZvEjMKFnVwbGluazFfbmljX3NwZWVkX21icHMYaiABKA1SE3VwbGluaz'
    'FOaWNTcGVlZE1icHMSMwoWdXBsaW5rMV9uaWNfZndfdmVyc2lvbhhrIAEoCVITdXBsaW5rMU5p'
    'Y0Z3VmVyc2lvbhI5Chl1cGxpbmsxX2xsZHBfY2hhc3Npc19uYW1lGHggASgJUhZ1cGxpbmsxTG'
    'xkcENoYXNzaXNOYW1lEjUKF3VwbGluazFfbGxkcF9jaGFzc2lzX2lkGHkgASgJUhR1cGxpbmsx'
    'TGxkcENoYXNzaXNJZBIvChR1cGxpbmsxX2xsZHBfbWdtdF9pcBh6IAEoCVIRdXBsaW5rMUxsZH'
    'BNZ210SXASLwoUdXBsaW5rMV9sbGRwX3BvcnRfaWQYeyABKAlSEXVwbGluazFMbGRwUG9ydElk'
    'EjUKF3VwbGluazFfbGxkcF9wb3J0X2Rlc2NyGHwgASgJUhR1cGxpbmsxTGxkcFBvcnREZXNjch'
    'ImCg51cGxpbmsyX2lmbmFtZRjIASABKAlSDXVwbGluazJJZm5hbWUSLQoSdXBsaW5rMl9uaWNf'
    'ZHJpdmVyGMkBIAEoCVIQdXBsaW5rMk5pY0RyaXZlchIrChF1cGxpbmsyX25pY19tb2RlbBjKAS'
    'ABKAlSD3VwbGluazJOaWNNb2RlbBI0ChZ1cGxpbmsyX25pY19wY2lfdmVuZG9yGMsBIAEoDVIT'
    'dXBsaW5rMk5pY1BjaVZlbmRvchI0ChZ1cGxpbmsyX25pY19wY2lfZGV2aWNlGMwBIAEoDVITdX'
    'BsaW5rMk5pY1BjaURldmljZRIwChR1cGxpbmsyX25pY19idXNfaW5mbxjNASABKAlSEXVwbGlu'
    'azJOaWNCdXNJbmZvEjQKFnVwbGluazJfbmljX3NwZWVkX21icHMYzgEgASgNUhN1cGxpbmsyTm'
    'ljU3BlZWRNYnBzEjQKFnVwbGluazJfbmljX2Z3X3ZlcnNpb24YzwEgASgJUhN1cGxpbmsyTmlj'
    'RndWZXJzaW9uEjoKGXVwbGluazJfbGxkcF9jaGFzc2lzX25hbWUY3AEgASgJUhZ1cGxpbmsyTG'
    'xkcENoYXNzaXNOYW1lEjYKF3VwbGluazJfbGxkcF9jaGFzc2lzX2lkGN0BIAEoCVIUdXBsaW5r'
    'MkxsZHBDaGFzc2lzSWQSMAoUdXBsaW5rMl9sbGRwX21nbXRfaXAY3gEgASgJUhF1cGxpbmsyTG'
    'xkcE1nbXRJcBIwChR1cGxpbmsyX2xsZHBfcG9ydF9pZBjfASABKAlSEXVwbGluazJMbGRwUG9y'
    'dElkEjYKF3VwbGluazJfbGxkcF9wb3J0X2Rlc2NyGOABIAEoCVIUdXBsaW5rMkxsZHBQb3J0RG'
    'VzY3ISQAocZW5yaWNoX3NvY2tldF9pbnRlcmZhY2VfbmFtZRisAiABKAlSGWVucmljaFNvY2tl'
    'dEludGVyZmFjZU5hbWUSbAobZW5yaWNoX3NvY2tldF9kZXN0X2xvY2FsaXR5GLYCIAEoDjIsLn'
    'h0Y3BfZmxhdF9yZWNvcmQudjEuWHRjcEZsYXRSZWNvcmQuTG9jYWxpdHlSGGVucmljaFNvY2tl'
    'dERlc3RMb2NhbGl0eRJJCiFlbnJpY2hfc29ja2V0X2Rlc3RfZWdyZXNzX2lmaW5kZXgYtwIgAS'
    'gNUh1lbnJpY2hTb2NrZXREZXN0RWdyZXNzSWZpbmRleBJHCiBlbnJpY2hfc29ja2V0X2Rlc3Rf'
    'ZWdyZXNzX2lmbmFtZRi4AiABKAlSHGVucmljaFNvY2tldERlc3RFZ3Jlc3NJZm5hbWUSNAoWZW'
    '5yaWNoX3NvY2tldF9kZXN0X2FzbhjAAiABKARSE2VucmljaFNvY2tldERlc3RBc24SRAofZW5y'
    'aWNoX3NvY2tldF9kZXN0X25leHRfaG9wX2FzbhjBAiABKARSGmVucmljaFNvY2tldERlc3ROZX'
    'h0SG9wQXNuEkcKIGVucmljaF9zb2NrZXRfZGVzdF9uZXR3b3JrX293bmVyGMICIAEoCVIcZW5y'
    'aWNoU29ja2V0RGVzdE5ldHdvcmtPd25lchIwChRpbmV0X2RpYWdfbXNnX2ZhbWlseRjpByABKA'
    '1SEWluZXREaWFnTXNnRmFtaWx5Ei4KE2luZXRfZGlhZ19tc2dfc3RhdGUY6gcgASgNUhBpbmV0'
    'RGlhZ01zZ1N0YXRlEi4KE2luZXRfZGlhZ19tc2dfdGltZXIY6wcgASgNUhBpbmV0RGlhZ01zZ1'
    'RpbWVyEjIKFWluZXRfZGlhZ19tc2dfcmV0cmFucxjsByABKA1SEmluZXREaWFnTXNnUmV0cmFu'
    'cxJGCiBpbmV0X2RpYWdfbXNnX3NvY2tldF9zb3VyY2VfcG9ydBjtByABKA1SG2luZXREaWFnTX'
    'NnU29ja2V0U291cmNlUG9ydBJQCiVpbmV0X2RpYWdfbXNnX3NvY2tldF9kZXN0aW5hdGlvbl9w'
    'b3J0GO4HIAEoDVIgaW5ldERpYWdNc2dTb2NrZXREZXN0aW5hdGlvblBvcnQSPQobaW5ldF9kaW'
    'FnX21zZ19zb2NrZXRfc291cmNlGO8HIAEoDFIXaW5ldERpYWdNc2dTb2NrZXRTb3VyY2USRwog'
    'aW5ldF9kaWFnX21zZ19zb2NrZXRfZGVzdGluYXRpb24Y8AcgASgMUhxpbmV0RGlhZ01zZ1NvY2'
    'tldERlc3RpbmF0aW9uEkMKHmluZXRfZGlhZ19tc2dfc29ja2V0X2ludGVyZmFjZRjxByABKA1S'
    'GmluZXREaWFnTXNnU29ja2V0SW50ZXJmYWNlEj0KG2luZXRfZGlhZ19tc2dfc29ja2V0X2Nvb2'
    'tpZRjyByABKARSF2luZXREaWFnTXNnU29ja2V0Q29va2llEjIKFWluZXRfZGlhZ19tc2dfZXhw'
    'aXJlcxj1ByABKA1SEmluZXREaWFnTXNnRXhwaXJlcxIwChRpbmV0X2RpYWdfbXNnX3JxdWV1ZR'
    'j2ByABKA1SEWluZXREaWFnTXNnUnF1ZXVlEjAKFGluZXRfZGlhZ19tc2dfd3F1ZXVlGPcHIAEo'
    'DVIRaW5ldERpYWdNc2dXcXVldWUSKgoRaW5ldF9kaWFnX21zZ191aWQY+AcgASgNUg5pbmV0RG'
    'lhZ01zZ1VpZBIuChNpbmV0X2RpYWdfbXNnX2lub2RlGPkHIAEoDVIQaW5ldERpYWdNc2dJbm9k'
    'ZRIjCg1tZW1faW5mb19ybWVtGM0IIAEoDVILbWVtSW5mb1JtZW0SIwoNbWVtX2luZm9fd21lbR'
    'jOCCABKA1SC21lbUluZm9XbWVtEiMKDW1lbV9pbmZvX2ZtZW0YzwggASgNUgttZW1JbmZvRm1l'
    'bRIjCg1tZW1faW5mb190bWVtGNAIIAEoDVILbWVtSW5mb1RtZW0SJQoOdGNwX2luZm9fc3RhdG'
    'UYsQkgASgNUgx0Y3BJbmZvU3RhdGUSKgoRdGNwX2luZm9fY2Ffc3RhdGUYsgkgASgNUg50Y3BJ'
    'bmZvQ2FTdGF0ZRIxChR0Y3BfaW5mb19yZXRyYW5zbWl0cxizCSABKA1SEnRjcEluZm9SZXRyYW'
    '5zbWl0cxInCg90Y3BfaW5mb19wcm9iZXMYtAkgASgNUg10Y3BJbmZvUHJvYmVzEikKEHRjcF9p'
    'bmZvX2JhY2tvZmYYtQkgASgNUg50Y3BJbmZvQmFja29mZhIpChB0Y3BfaW5mb19vcHRpb25zGL'
    'YJIAEoDVIOdGNwSW5mb09wdGlvbnMSLgoTdGNwX2luZm9fc25kX3dzY2FsZRi3CSABKA1SEHRj'
    'cEluZm9TbmRXc2NhbGUSLgoTdGNwX2luZm9fcmN2X3dzY2FsZRi4CSABKA1SEHRjcEluZm9SY3'
    'ZXc2NhbGUSSgoidGNwX2luZm9fZGVsaXZlcnlfcmF0ZV9hcHBfbGltaXRlZBi5CSABKA1SHXRj'
    'cEluZm9EZWxpdmVyeVJhdGVBcHBMaW1pdGVkEkEKHXRjcF9pbmZvX2Zhc3RvcGVuX2NsaWVudF'
    '9mYWlsGLoJIAEoDVIZdGNwSW5mb0Zhc3RvcGVuQ2xpZW50RmFpbBIhCgx0Y3BfaW5mb19ydG8Y'
    'vwkgASgNUgp0Y3BJbmZvUnRvEiEKDHRjcF9pbmZvX2F0bxjACSABKA1SCnRjcEluZm9BdG8SKA'
    'oQdGNwX2luZm9fc25kX21zcxjBCSABKA1SDXRjcEluZm9TbmRNc3MSKAoQdGNwX2luZm9fcmN2'
    'X21zcxjCCSABKA1SDXRjcEluZm9SY3ZNc3MSKQoQdGNwX2luZm9fdW5hY2tlZBjDCSABKA1SDn'
    'RjcEluZm9VbmFja2VkEicKD3RjcF9pbmZvX3NhY2tlZBjECSABKA1SDXRjcEluZm9TYWNrZWQS'
    'IwoNdGNwX2luZm9fbG9zdBjFCSABKA1SC3RjcEluZm9Mb3N0EikKEHRjcF9pbmZvX3JldHJhbn'
    'MYxgkgASgNUg50Y3BJbmZvUmV0cmFucxIpChB0Y3BfaW5mb19mYWNrZXRzGMcJIAEoDVIOdGNw'
    'SW5mb0ZhY2tldHMSNQoXdGNwX2luZm9fbGFzdF9kYXRhX3NlbnQYyAkgASgNUhN0Y3BJbmZvTG'
    'FzdERhdGFTZW50EjMKFnRjcF9pbmZvX2xhc3RfYWNrX3NlbnQYyQkgASgNUhJ0Y3BJbmZvTGFz'
    'dEFja1NlbnQSNQoXdGNwX2luZm9fbGFzdF9kYXRhX3JlY3YYygkgASgNUhN0Y3BJbmZvTGFzdE'
    'RhdGFSZWN2EjMKFnRjcF9pbmZvX2xhc3RfYWNrX3JlY3YYywkgASgNUhJ0Y3BJbmZvTGFzdEFj'
    'a1JlY3YSIwoNdGNwX2luZm9fcG10dRjMCSABKA1SC3RjcEluZm9QbXR1EjIKFXRjcF9pbmZvX3'
    'Jjdl9zc3RocmVzaBjNCSABKA1SEnRjcEluZm9SY3ZTc3RocmVzaBIhCgx0Y3BfaW5mb19ydHQY'
    'zgkgASgNUgp0Y3BJbmZvUnR0EicKD3RjcF9pbmZvX3J0dHZhchjPCSABKA1SDXRjcEluZm9SdH'
    'R2YXISMgoVdGNwX2luZm9fc25kX3NzdGhyZXNoGNAJIAEoDVISdGNwSW5mb1NuZFNzdGhyZXNo'
    'EioKEXRjcF9pbmZvX3NuZF9jd25kGNEJIAEoDVIOdGNwSW5mb1NuZEN3bmQSJwoPdGNwX2luZm'
    '9fYWR2bXNzGNIJIAEoDVINdGNwSW5mb0Fkdm1zcxIvChN0Y3BfaW5mb19yZW9yZGVyaW5nGNMJ'
    'IAEoDVIRdGNwSW5mb1Jlb3JkZXJpbmcSKAoQdGNwX2luZm9fcmN2X3J0dBjUCSABKA1SDXRjcE'
    'luZm9SY3ZSdHQSLAoSdGNwX2luZm9fcmN2X3NwYWNlGNUJIAEoDVIPdGNwSW5mb1JjdlNwYWNl'
    'EjQKFnRjcF9pbmZvX3RvdGFsX3JldHJhbnMY1gkgASgNUhN0Y3BJbmZvVG90YWxSZXRyYW5zEj'
    'AKFHRjcF9pbmZvX3BhY2luZ19yYXRlGNcJIAEoBFIRdGNwSW5mb1BhY2luZ1JhdGUSNwoYdGNw'
    'X2luZm9fbWF4X3BhY2luZ19yYXRlGNgJIAEoBFIUdGNwSW5mb01heFBhY2luZ1JhdGUSMAoUdG'
    'NwX2luZm9fYnl0ZXNfYWNrZWQY2QkgASgEUhF0Y3BJbmZvQnl0ZXNBY2tlZBI2Chd0Y3BfaW5m'
    'b19ieXRlc19yZWNlaXZlZBjaCSABKARSFHRjcEluZm9CeXRlc1JlY2VpdmVkEioKEXRjcF9pbm'
    'ZvX3NlZ3Nfb3V0GNsJIAEoDVIOdGNwSW5mb1NlZ3NPdXQSKAoQdGNwX2luZm9fc2Vnc19pbhjc'
    'CSABKA1SDXRjcEluZm9TZWdzSW4SNAoWdGNwX2luZm9fbm90c2VudF9ieXRlcxjdCSABKA1SE3'
    'RjcEluZm9Ob3RzZW50Qnl0ZXMSKAoQdGNwX2luZm9fbWluX3J0dBjeCSABKA1SDXRjcEluZm9N'
    'aW5SdHQSMQoVdGNwX2luZm9fZGF0YV9zZWdzX2luGN8JIAEoDVIRdGNwSW5mb0RhdGFTZWdzSW'
    '4SMwoWdGNwX2luZm9fZGF0YV9zZWdzX291dBjgCSABKA1SEnRjcEluZm9EYXRhU2Vnc091dBI0'
    'ChZ0Y3BfaW5mb19kZWxpdmVyeV9yYXRlGOEJIAEoBFITdGNwSW5mb0RlbGl2ZXJ5UmF0ZRIsCh'
    'J0Y3BfaW5mb19idXN5X3RpbWUY4gkgASgEUg90Y3BJbmZvQnVzeVRpbWUSMgoVdGNwX2luZm9f'
    'cnduZF9saW1pdGVkGOMJIAEoBFISdGNwSW5mb1J3bmRMaW1pdGVkEjYKF3RjcF9pbmZvX3NuZG'
    'J1Zl9saW1pdGVkGOQJIAEoBFIUdGNwSW5mb1NuZGJ1ZkxpbWl0ZWQSLQoSdGNwX2luZm9fZGVs'
    'aXZlcmVkGOUJIAEoDVIQdGNwSW5mb0RlbGl2ZXJlZBIyChV0Y3BfaW5mb19kZWxpdmVyZWRfY2'
    'UY5gkgASgNUhJ0Y3BJbmZvRGVsaXZlcmVkQ2USLgoTdGNwX2luZm9fYnl0ZXNfc2VudBjnCSAB'
    'KARSEHRjcEluZm9CeXRlc1NlbnQSNAoWdGNwX2luZm9fYnl0ZXNfcmV0cmFucxjoCSABKARSE3'
    'RjcEluZm9CeXRlc1JldHJhbnMSLgoTdGNwX2luZm9fZHNhY2tfZHVwcxjpCSABKA1SEHRjcElu'
    'Zm9Ec2Fja0R1cHMSLgoTdGNwX2luZm9fcmVvcmRfc2VlbhjqCSABKA1SEHRjcEluZm9SZW9yZF'
    'NlZW4SMAoUdGNwX2luZm9fcmN2X29vb3BhY2sY6wkgASgNUhF0Y3BJbmZvUmN2T29vcGFjaxIo'
    'ChB0Y3BfaW5mb19zbmRfd25kGOwJIAEoDVINdGNwSW5mb1NuZFduZBIoChB0Y3BfaW5mb19yY3'
    'Zfd25kGO0JIAEoDVINdGNwSW5mb1JjdlduZBInCg90Y3BfaW5mb19yZWhhc2gY7gkgASgNUg10'
    'Y3BJbmZvUmVoYXNoEiwKEnRjcF9pbmZvX3RvdGFsX3J0bxjvCSABKA1SD3RjcEluZm9Ub3RhbF'
    'J0bxJBCh10Y3BfaW5mb190b3RhbF9ydG9fcmVjb3ZlcmllcxjwCSABKA1SGXRjcEluZm9Ub3Rh'
    'bFJ0b1JlY292ZXJpZXMSNQoXdGNwX2luZm9fdG90YWxfcnRvX3RpbWUY8QkgASgNUhN0Y3BJbm'
    'ZvVG90YWxSdG9UaW1lEjAKFHRjcF9pbmZvX3JlY2VpdmVkX2NlGPIJIAEoDVIRdGNwSW5mb1Jl'
    'Y2VpdmVkQ2USPQobdGNwX2luZm9fZGVsaXZlcmVkX2UxX2J5dGVzGPMJIAEoDVIXdGNwSW5mb0'
    'RlbGl2ZXJlZEUxQnl0ZXMSPQobdGNwX2luZm9fZGVsaXZlcmVkX2UwX2J5dGVzGPQJIAEoDVIX'
    'dGNwSW5mb0RlbGl2ZXJlZEUwQnl0ZXMSPQobdGNwX2luZm9fZGVsaXZlcmVkX2NlX2J5dGVzGP'
    'UJIAEoDVIXdGNwSW5mb0RlbGl2ZXJlZENlQnl0ZXMSOwoadGNwX2luZm9fcmVjZWl2ZWRfZTFf'
    'Ynl0ZXMY9gkgASgNUhZ0Y3BJbmZvUmVjZWl2ZWRFMUJ5dGVzEjsKGnRjcF9pbmZvX3JlY2Vpdm'
    'VkX2UwX2J5dGVzGPcJIAEoDVIWdGNwSW5mb1JlY2VpdmVkRTBCeXRlcxI7Chp0Y3BfaW5mb19y'
    'ZWNlaXZlZF9jZV9ieXRlcxj4CSABKA1SFnRjcEluZm9SZWNlaXZlZENlQnl0ZXMSKgoRdGNwX2'
    'luZm9fZWNuX21vZGUY+QkgASgNUg50Y3BJbmZvRWNuTW9kZRI3Chh0Y3BfaW5mb19hY2NlY25f'
    'b3B0X3NlZW4Y+gkgASgNUhR0Y3BJbmZvQWNjZWNuT3B0U2VlbhI5Chl0Y3BfaW5mb19hY2NlY2'
    '5fZmFpbF9tb2RlGPsJIAEoDVIVdGNwSW5mb0FjY2VjbkZhaWxNb2RlEisKEXRjcF9pbmZvX29w'
    'dGlvbnMyGPwJIAEoDVIPdGNwSW5mb09wdGlvbnMyEiUKDmluZXRfZGlhZ19jb25nGJQKIAEoCV'
    'IMaW5ldERpYWdDb25nEmcKE2luZXRfZGlhZ19jb25nX2VudW0YlQogASgOMjcueHRjcF9mbGF0'
    'X3JlY29yZC52MS5YdGNwRmxhdFJlY29yZC5Db25nZXN0aW9uQWxnb3JpdGhtUhBpbmV0RGlhZ0'
    'NvbmdFbnVtEiMKDWluZXRfZGlhZ190b3MY+QogASgNUgtpbmV0RGlhZ1RvcxIpChBpbmV0X2Rp'
    'YWdfdGNsYXNzGPoKIAEoDVIOaW5ldERpYWdUY2xhc3MSMwoWc2tfbWVtX2luZm9fcm1lbV9hbG'
    'xvYxjdCyABKA1SEnNrTWVtSW5mb1JtZW1BbGxvYxIsChJza19tZW1faW5mb19yY3ZidWYY3gsg'
    'ASgNUg9za01lbUluZm9SY3ZidWYSMwoWc2tfbWVtX2luZm9fd21lbV9hbGxvYxjfCyABKA1SEn'
    'NrTWVtSW5mb1dtZW1BbGxvYxIsChJza19tZW1faW5mb19zbmRidWYY4AsgASgNUg9za01lbUlu'
    'Zm9TbmRidWYSMQoVc2tfbWVtX2luZm9fZndkX2FsbG9jGOELIAEoDVIRc2tNZW1JbmZvRndkQW'
    'xsb2MSNQoXc2tfbWVtX2luZm9fd21lbV9xdWV1ZWQY4gsgASgNUhNza01lbUluZm9XbWVtUXVl'
    'dWVkEiwKEnNrX21lbV9pbmZvX29wdG1lbRjjCyABKA1SD3NrTWVtSW5mb09wdG1lbRIuChNza1'
    '9tZW1faW5mb19iYWNrbG9nGOQLIAEoDVIQc2tNZW1JbmZvQmFja2xvZxIqChFza19tZW1faW5m'
    'b19kcm9wcxjlCyABKA1SDnNrTWVtSW5mb0Ryb3BzEi0KEmluZXRfZGlhZ19zaHV0ZG93bhjADC'
    'ABKA1SEGluZXREaWFnU2h1dGRvd24SLQoSdmVnYXNfaW5mb19lbmFibGVkGKUNIAEoDVIQdmVn'
    'YXNJbmZvRW5hYmxlZBIrChF2ZWdhc19pbmZvX3J0dGNudBimDSABKA1SD3ZlZ2FzSW5mb1J0dG'
    'NudBIlCg52ZWdhc19pbmZvX3J0dBinDSABKA1SDHZlZ2FzSW5mb1J0dBIrChF2ZWdhc19pbmZv'
    'X21pbnJ0dBioDSABKA1SD3ZlZ2FzSW5mb01pbnJ0dBItChJkY3RjcF9pbmZvX2VuYWJsZWQYiQ'
    '4gASgNUhBkY3RjcEluZm9FbmFibGVkEi4KE2RjdGNwX2luZm9fY2Vfc3RhdGUYig4gASgNUhBk'
    'Y3RjcEluZm9DZVN0YXRlEikKEGRjdGNwX2luZm9fYWxwaGEYiw4gASgNUg5kY3RjcEluZm9BbH'
    'BoYRIqChFkY3RjcF9pbmZvX2FiX2VjbhiMDiABKA1SDmRjdGNwSW5mb0FiRWNuEioKEWRjdGNw'
    'X2luZm9fYWJfdG90GI0OIAEoDVIOZGN0Y3BJbmZvQWJUb3QSJAoOYmJyX2luZm9fYndfbG8Y7Q'
    '4gASgNUgtiYnJJbmZvQndMbxIkCg5iYnJfaW5mb19id19oaRjuDiABKA1SC2JickluZm9Cd0hp'
    'EigKEGJicl9pbmZvX21pbl9ydHQY7w4gASgNUg1iYnJJbmZvTWluUnR0EjAKFGJicl9pbmZvX3'
    'BhY2luZ19nYWluGPAOIAEoDVIRYmJySW5mb1BhY2luZ0dhaW4SLAoSYmJyX2luZm9fY3duZF9n'
    'YWluGPEOIAEoDVIPYmJySW5mb0N3bmRHYWluEiwKEmluZXRfZGlhZ19jbGFzc19pZBjRDyABKA'
    '1SD2luZXREaWFnQ2xhc3NJZBIrChFpbmV0X2RpYWdfc29ja29wdBjSDyABKA1SD2luZXREaWFn'
    'U29ja29wdBIuChNpbmV0X2RpYWdfY2dyb3VwX2lkGNMPIAEoBFIQaW5ldERpYWdDZ3JvdXBJZC'
    'JnCghMb2NhbGl0eRIYChRMT0NBTElUWV9VTlNQRUNJRklFRBAAEhEKDUxPQ0FMSVRZX1NFTEYQ'
    'ARIZChVMT0NBTElUWV9MT0NBTF9TVUJORVQQAhITCg9MT0NBTElUWV9SRU1PVEUQAyKZAgoTQ2'
    '9uZ2VzdGlvbkFsZ29yaXRobRIkCiBDT05HRVNUSU9OX0FMR09SSVRITV9VTlNQRUNJRklFRBAA'
    'Eh4KGkNPTkdFU1RJT05fQUxHT1JJVEhNX0NVQklDEAESHgoaQ09OR0VTVElPTl9BTEdPUklUSE'
    '1fRENUQ1AQAhIeChpDT05HRVNUSU9OX0FMR09SSVRITV9WRUdBUxADEh8KG0NPTkdFU1RJT05f'
    'QUxHT1JJVEhNX1BSQUdVRRAEEh0KGUNPTkdFU1RJT05fQUxHT1JJVEhNX0JCUjEQBRIdChlDT0'
    '5HRVNUSU9OX0FMR09SSVRITV9CQlIyEAYSHQoZQ09OR0VTVElPTl9BTEdPUklUSE1fQkJSMxAH'
    'SgYIrQIQrgJKBgiuAhCvAkoGCPMHEPQHSgYI9AcQ9QdKBgj6BxD7B0oGCPsHEPwHSgYItxAQuB'
    'BSHWluZXRfZGlhZ19tc2dfc29ja2V0X2Rlc3RfYXNuUiFpbmV0X2RpYWdfbXNnX3NvY2tldF9u'
    'ZXh0X2hvcF9hc25SJ2luZXRfZGlhZ19tc2dfc29ja2V0X2Rlc3RfbmV0d29ya19vd25lclIiaW'
    '5ldF9kaWFnX21zZ19zb2NrZXRfZGVzdF9sb2NhbGl0eVIaZW5yaWNoX3NvY2tldF9uZXh0X2hv'
    'cF9hc25SE3RjcF9pbmZvX3NlbmRfc2NhbGVSEnRjcF9pbmZvX3Jjdl9zY2FsZVIgdGNwX2luZm'
    '9fZmFzdF9vcGVuX2NsaWVudF9mYWlsZWRSEHRjcF9pbmZvX3J0dF92YXJSEHRjcF9pbmZvX2Fk'
    'dl9tc3NSF3RjcF9pbmZvX25vdF9zZW50X2J5dGVzUhNza19tZW1faW5mb19yY3ZfYnVmUhNza1'
    '9tZW1faW5mb19zbmRfYnVmUhJ2ZWdhc19pbmZvX3J0dF9jbnRSEnZlZ2FzX2luZm9fbWluX3J0'
    'dFIbY29uZ2VzdGlvbl9hbGdvcml0aG1fc3RyaW5nUhljb25nZXN0aW9uX2FsZ29yaXRobV9lbn'
    'VtUg90eXBlX29mX3NlcnZpY2VSDXRyYWZmaWNfY2xhc3NSDnNodXRkb3duX3N0YXRlUghjbGFz'
    'c19pZFIIc29ja19vcHRSB2NfZ3JvdXA=');

@$core.Deprecated('Use flatRecordsRequestDescriptor instead')
const FlatRecordsRequest$json = {
  '1': 'FlatRecordsRequest',
};

/// Descriptor for `FlatRecordsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List flatRecordsRequestDescriptor =
    $convert.base64Decode('ChJGbGF0UmVjb3Jkc1JlcXVlc3Q=');

@$core.Deprecated('Use flatRecordsResponseDescriptor instead')
const FlatRecordsResponse$json = {
  '1': 'FlatRecordsResponse',
  '2': [
    {
      '1': 'xtcp_flat_record',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.xtcp_flat_record.v1.XtcpFlatRecord',
      '10': 'xtcpFlatRecord'
    },
  ],
};

/// Descriptor for `FlatRecordsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List flatRecordsResponseDescriptor = $convert.base64Decode(
    'ChNGbGF0UmVjb3Jkc1Jlc3BvbnNlEk0KEHh0Y3BfZmxhdF9yZWNvcmQYASABKAsyIy54dGNwX2'
    'ZsYXRfcmVjb3JkLnYxLlh0Y3BGbGF0UmVjb3JkUg54dGNwRmxhdFJlY29yZA==');

@$core.Deprecated('Use pollFlatRecordsRequestDescriptor instead')
const PollFlatRecordsRequest$json = {
  '1': 'PollFlatRecordsRequest',
};

/// Descriptor for `PollFlatRecordsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pollFlatRecordsRequestDescriptor =
    $convert.base64Decode('ChZQb2xsRmxhdFJlY29yZHNSZXF1ZXN0');

@$core.Deprecated('Use pollFlatRecordsResponseDescriptor instead')
const PollFlatRecordsResponse$json = {
  '1': 'PollFlatRecordsResponse',
  '2': [
    {
      '1': 'xtcp_flat_record',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.xtcp_flat_record.v1.XtcpFlatRecord',
      '10': 'xtcpFlatRecord'
    },
  ],
};

/// Descriptor for `PollFlatRecordsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pollFlatRecordsResponseDescriptor =
    $convert.base64Decode(
        'ChdQb2xsRmxhdFJlY29yZHNSZXNwb25zZRJNChB4dGNwX2ZsYXRfcmVjb3JkGAEgASgLMiMueH'
        'RjcF9mbGF0X3JlY29yZC52MS5YdGNwRmxhdFJlY29yZFIOeHRjcEZsYXRSZWNvcmQ=');
