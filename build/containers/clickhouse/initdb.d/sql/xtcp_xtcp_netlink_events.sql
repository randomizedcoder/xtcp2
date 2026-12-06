--
-- Recreate xtcp_xtcp_netlink_events.sql
--

-- Kafka Topic --> Kakfa Table Engine --> Materialized View -> MergeTree Table

-- The rtnetlink events export (docs/netlink/events-export.md, Tier EXC): one
-- row per rtnetlink notification the events listeners saw, on the root
-- namespace and every discovered in-namespace listener alike (the
-- -eventsEnable/-eventsDest producer). The row type is the proto's
-- NetlinkEvent (proto/xtcp_netlink_events/v1/xtcp_netlink_events.proto,
-- synced to format_schemas/ by regen-protos); the oneof payloads map to
-- Tuple columns - the container probe's measured answer (V407):
--   * the oneof is transparent: its members are ordinary fields (link, addr,
--     route, neigh, rule);
--   * a nested message maps to a Tuple whose subcolumns are matched to the
--     message's fields BY NAME - the kernel member spelling passes through;
--   * the absent members read as the default Tuple (zero/empty subcolumns),
--     indistinguishable from an all-default payload - disambiguate with
--     nlmsg_type, never the value (the record path's no-Nullable stance);
--   * a Tuple may carry a subset: proto-side extras are skipped, so adding a
--     field to a family message (a free slot, no renumber) is NOT an epoch
--     bump - the record's own evolution rule.
--   * bytes -> String (raw octets: an IPv6 is 16 raw bytes); enums map by
--     numeric value (the labels are display-only).
--
-- The column set of this file and of xtcp_xtcp_netlink_events_kafka.sql is
-- identical except timestamp_ns (DateTime64 here, raw Int64 there) - keep the
-- two in step, as the record's _v2 table and its Kafka table are.
--
-- Versioning: the events never had a schema_version-less producer, so the
-- table starts unversioned-suffixed. When epoch 2 arrives, follow the record
-- path's recipe: add xtcp_netlink_events_v2 with its own full DDL + MV
-- (AS _v1 only if nothing was renamed), re-declare this name as a Merge view
-- over ^xtcp_netlink_events_v[0-9]+$ AS the newest table, and leave this
-- epoch-1 DDL frozen below (the record's xtcp_xtcp_flat_records.sql header
-- documents the same recipe).

DROP TABLE IF EXISTS xtcp.xtcp_netlink_events;

CREATE TABLE IF NOT EXISTS xtcp.xtcp_netlink_events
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
    timestamp_ns    DateTime64(9,'UTC') CODEC(DoubleDelta, LZ4),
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
  ENGINE = MergeTree
  ORDER BY (timestamp_ns, netns, netns_inode)
  TTL toDateTime(timestamp_ns) + INTERVAL 1 MONTH DELETE;

-- end
