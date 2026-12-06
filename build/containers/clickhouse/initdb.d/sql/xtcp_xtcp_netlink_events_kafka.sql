--
-- Recreate xtcp_xtcp_netlink_events_kafka.sql
--

-- Kafka Topic --> Kakfa Table Engine --> Materialized View -> MergeTree Table

-- The events' OWN topic and engine table (the record's xtcp topic and its
-- consumers are untouched - the record's MV header documents the same
-- separation). Row type: the proto's NetlinkEvent, the Envelope wrapper
-- handled by the ProtobufList framing (the record's own kafka_schema rule:
-- the ROW type, not the Envelope - pointing at Envelope produces
-- NO_COLUMNS_SERIALIZED_TO_PROTOBUF_FIELDS because Envelope only has the
-- single 'row' field; see build/containers/clickhouse/clickhouse_protolist_notes.md).
--
-- Column set = the MergeTree table's except timestamp_ns, carried raw Int64
-- epoch nanoseconds off the protobuf (the daemon stamps true UnixNano()); the
-- MV converts to DateTime64(9) via fromUnixTimestamp64Nano.

DROP TABLE IF EXISTS xtcp.xtcp_netlink_events_kafka;

CREATE TABLE IF NOT EXISTS xtcp.xtcp_netlink_events_kafka
(
    -- ---- format provenance (1) -----------------------------------------------
    -- schema_version is the routing epoch (XtcpNetlinkEventsSchemaVersion,
    -- pkg/xtcp/schema_version.go): 1 = this layout. 0 would be a pre-versioning
    -- producer that never set the field - none ever shipped, so the MV filters
    -- it out rather than routing it anywhere.
    schema_version  UInt32 CODEC(LZ4),
    -- The listener's receive time for the datagram that carried the
    -- notification, epoch nanoseconds. The engine table carries it raw Int64
    -- (protobuf int64) and the MV converts to DateTime64(9,'UTC') via
    -- fromUnixTimestamp64Nano - ingesting a numeric value directly into
    -- DateTime64 would be read as SECONDS, not nanoseconds (the record path's
    -- own rule, xtcp_xtcp_flat_records_kafka.sql).
    timestamp_ns    Int64 CODEC(DoubleDelta, LZ4),
    -- ---- the wire: nlmsghdr (linux/netlink.h) -------------------------------
    -- Unfiltered: nlmsg_type is the RTM_* constant, nlmsg_flags is what the
    -- listener's IsRtnetlinkNotification tested, and nlmsg_seq/nlmsg_pid are
    -- the originating process's echo - rtnlmon hands them to the exporter
    -- through the HandlerHdr interface precisely so they survive here.
    nlmsg_type      UInt32 CODEC(LZ4),
    nlmsg_flags     UInt32 CODEC(LZ4),
    nlmsg_seq       UInt32 CODEC(LZ4),
    nlmsg_pid       UInt32 CODEC(LZ4),
    -- EVENT_ACTION_ADD for RTM_NEW*, EVENT_ACTION_DEL for RTM_DEL* (the
    -- parser's EventAction enum). Mapped by numeric value; the labels are
    -- display-only.
    action          Enum('unspecified'  = 0,
                        'add'          = 1,
                        'del'          = 2
                       ),
    -- ---- the netns provenance (8-11) ----------------------------------------
    -- Prefix-copied from XtcpFlatRecord's own fields so an event row and a
    -- socket row from the same namespace join on the same key: netns is the
    -- display name (the root namespace's "default", the discovered name, or
    -- the netns:[inode] fallback), netns_inode the stable identity.
    netns           String CODEC(ZSTD),
    netns_inode     UInt64 CODEC(ZSTD),
    nsid            UInt32 CODEC(LZ4),
    nsid_assigned   Bool CODEC(LZ4),

    -- ---- payload: RTM_NEWLINK/DELLINK, struct ifinfomsg + IFLA_* (2100s, if_link.h) ----
    link            Tuple(
        ifi_index                        Int32,
        ifi_flags                        UInt32,
        ifi_change                       UInt32,
        ifi_type                         UInt32,
        ifla_ifname                      String,
        ifla_operstate                   UInt32,
        has_ifla_operstate               Bool,
        ifla_carrier                     UInt32,
        has_ifla_carrier                 Bool,
        ifla_mtu                         UInt32,
        has_ifla_mtu                     Bool,
        ifla_address                     String,
        ifla_broadcast                   String,
        ifla_permaddress                 String,
        ifla_qdisc                       String,
        ifla_ifalias                     String,
        ifla_proto_down                  UInt32,
        has_ifla_proto_down              Bool,
        ifla_proto_down_reason           UInt32,
        has_ifla_proto_down_reason       Bool,
        has_ifla_proto_down_reason_value Bool,
        ifla_link                        Int32,
        has_ifla_link                    Bool,
        ifla_master                      Int32,
        ifla_link_netnsid                Int32,
        has_ifla_link_netnsid            Bool,
        ifla_linkmode                    UInt32,
        has_ifla_linkmode                Bool,
        ifla_txqlen                      UInt32,
        has_ifla_txqlen                  Bool,
        ifla_group                       UInt32,
        has_ifla_group                   Bool,
        ifla_event                       UInt32,
        has_ifla_event                   Bool,
        ifla_info_kind                   String,
        ifla_info_slave_kind             String,
        has_ifla_linkinfo                Bool,
        has_ifla_info_data               Bool,
        has_ifla_info_slave_data         Bool,
        ifla_vrf_table                   UInt32,
        has_ifla_vrf_table               Bool,
        ifla_vrf_port_table              UInt32,
        has_ifla_vrf_port_table          Bool,
        has_ifla_stats                   Bool,
        stats_is64                       Bool,
        stats_fields                     UInt32,
        ifla_carrier_changes             UInt32,
        has_ifla_carrier_changes         Bool,
        ifla_carrier_up_count            UInt32,
        has_ifla_carrier_up_count        Bool,
        ifla_carrier_down_count          UInt32,
        has_ifla_carrier_down_count      Bool
    ) CODEC(LZ4),
    -- ---- payload: RTM_NEWADDR/DELADDR, struct ifaddrmsg + IFA_* (2200s, if_addr.h) ----
    addr            Tuple(
        ifa_family          UInt32,
        ifa_prefixlen       UInt32,
        ifa_scope           UInt32,
        ifa_index           UInt32,
        ifa_flags           UInt32,
        ifa_address         String,
        ifa_local           String,
        ifa_label           String,
        ifa_broadcast       String,
        ifa_proto           UInt32,
        has_ifa_proto       Bool,
        ifa_rt_priority     UInt32,
        has_ifa_rt_priority Bool,
        ifa_anycast         String,
        ifa_multicast       String,
        ifa_mc_users        UInt32,
        has_ifa_mc_users    Bool,
        has_ifa_cacheinfo   Bool,
        ifa_prefered        UInt32,
        ifa_valid           UInt32,
        ifa_cstamp          UInt32,
        ifa_tstamp          UInt32
    ) CODEC(LZ4),
    -- ---- payload: RTM_NEWROUTE/DELROUTE, struct rtmsg + RTA_* (2300s, rtnetlink.h) ----
    route           Tuple(
        rtm_family            UInt32,
        rtm_dst_len           UInt32,
        rtm_src_len           UInt32,
        rtm_tos               UInt32,
        rtm_table             UInt32,
        rtm_scope             UInt32,
        rtm_type              UInt32,
        rtm_protocol          UInt32,
        rtm_flags             UInt32,
        rta_dst               String,
        rta_src               String,
        rta_gateway           String,
        rta_prefsrc           String,
        rta_oif               UInt32,
        rta_iif               UInt32,
        rta_priority          UInt32,
        has_rta_priority      Bool,
        rta_pref              UInt32,
        has_rta_pref          Bool,
        rta_mark              UInt32,
        rta_uid               UInt32,
        has_rta_uid           Bool,
        rta_flow              UInt32,
        has_rta_flow          Bool,
        rta_expires           UInt64,
        has_rta_expires       Bool,
        rta_ttl_propagate     UInt32,
        has_rta_ttl_propagate Bool,
        rta_nh_id             UInt32,
        has_rta_multipath     Bool,
        has_rta_via           Bool,
        has_rta_metrics       Bool,
        has_rta_cacheinfo     Bool,
        has_rta_mfc_stats     Bool,
        has_rta_newdst        Bool,
        has_rta_encap         Bool
    ) CODEC(LZ4),
    -- ---- payload: RTM_NEWNEIGH/DELNEIGH, struct ndmsg + NDA_* (2400s, neighbour.h) ----
    neigh           Tuple(
        ndm_family           UInt32,
        ndm_ifindex          Int32,
        ndm_state            UInt32,
        ndm_flags            UInt32,
        ndm_type             UInt32,
        nda_dst              String,
        nda_lladdr           String,
        nda_flags_ext        UInt32,
        has_nda_cacheinfo    Bool,
        nda_confirmed        UInt32,
        nda_used             UInt32,
        nda_updated          UInt32,
        nda_refcnt           UInt32,
        nda_probes           UInt32,
        has_nda_probes       Bool,
        nda_master           UInt32,
        has_nda_master       Bool,
        nda_vlan             UInt32,
        has_nda_vlan         Bool,
        nda_port             UInt32,
        has_nda_port         Bool,
        nda_vni              UInt32,
        has_nda_vni          Bool,
        nda_src_vni          UInt32,
        has_nda_src_vni      Bool,
        nda_ifindex          UInt32,
        has_nda_ifindex      Bool,
        nda_nh_id            UInt32,
        has_nda_nh_id        Bool,
        nda_fdb_notify       UInt32,
        has_nda_fdb_notify   Bool,
        nda_fdb_dont_refresh Bool,
        nda_protocol         UInt32,
        has_nda_protocol     Bool,
        nda_link_netnsid     Int32,
        has_nda_link_netnsid Bool
    ) CODEC(LZ4),
    -- ---- payload: RTM_NEWRULE/DELRULE, struct fib_rule_hdr + FRA_*/RTA_* (2500s, fib_rules.h) ----
    rule            Tuple(
        family                     UInt32,
        src_len                    UInt32,
        dst_len                    UInt32,
        tos                        UInt32,
        action                     UInt32,
        flags                      UInt32,
        table                      UInt32,
        raw_table                  UInt32,
        fra_priority               UInt32,
        has_fra_priority           Bool,
        fra_src                    String,
        fra_dst                    String,
        fra_fwmark                 UInt32,
        has_fra_fwmark             Bool,
        fra_fwmask                 UInt32,
        has_fra_fwmask             Bool,
        fra_iifname                String,
        has_fra_iifname            Bool,
        fra_oifname                String,
        has_fra_oifname            Bool,
        fra_l3mdev                 UInt32,
        has_fra_l3mdev             Bool,
        fra_uid_range_start        UInt32,
        fra_uid_range_end          UInt32,
        has_fra_uid_range          Bool,
        fra_ip_proto               UInt32,
        has_fra_ip_proto           Bool,
        fra_sport_range_start      UInt32,
        fra_sport_range_end        UInt32,
        has_fra_sport_range        Bool,
        fra_sport_mask             UInt32,
        has_fra_sport_mask         Bool,
        fra_dport_range_start      UInt32,
        fra_dport_range_end        UInt32,
        has_fra_dport_range        Bool,
        fra_dport_mask             UInt32,
        has_fra_dport_mask         Bool,
        fra_tun_id                 UInt64,
        has_fra_tun_id             Bool,
        fra_suppress_prefixlen     UInt32,
        has_fra_suppress_prefixlen Bool,
        fra_suppress_ifgroup       UInt32,
        has_fra_suppress_ifgroup   Bool,
        fra_flow                   UInt32,
        has_fra_flow               Bool,
        rta_gateway                String,
        has_rta_gateway            Bool,
        fra_goto                   UInt32,
        has_fra_goto               Bool,
        fra_protocol               UInt32,
        has_fra_protocol           Bool,
        fra_dscp                   UInt32,
        has_fra_dscp               Bool,
        fra_dscp_mask              UInt32,
        has_fra_dscp_mask          Bool,
        fra_flowlabel              UInt32,
        has_fra_flowlabel          Bool,
        fra_flowlabel_mask         UInt32,
        has_fra_flowlabel_mask     Bool
    ) CODEC(LZ4),
)
ENGINE = Kafka
SETTINGS
  kafka_broker_list = 'redpanda-0:9092',
  kafka_topic_list = 'xtcp-events',
  kafka_group_name = 'xtcp_events',
  -- The ROW type, simple unqualified name (no proto package prefix - the
  -- record's own resolver lesson: FindMessageTypeByName wants the name
  -- relative to the file's package; a package-qualified name fails with
  -- BAD_ARGUMENTS and the consumer detaches).
  kafka_schema = 'xtcp_netlink_events.proto:NetlinkEvent',
  kafka_format = 'ProtobufList',
  kafka_max_rows_per_message = 10000,
  kafka_num_consumers = 1,
  kafka_thread_per_consumer = 0,
  kafka_skip_broken_messages = 0,
  kafka_handle_error_mode = 'stream',
  -- The record's own measured flush tuning, even less binding here: the
  -- events envelope caps at 64 rows (EXM's policy), so each kafka message is
  -- one small envelope and the block settings just batch MV flushes.
  kafka_max_block_size = 1024,
  kafka_poll_max_batch_size = 16,
  kafka_flush_interval_ms = 2000;

-- end
