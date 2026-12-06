--
-- Recreate xtcp_xtcp_netlink_events_mv.sql
--

-- Kafka Topic --> Kakfa Table Engine --> Materialized View -> MergeTree Table

-- https://clickhouse.com/docs/en/integrations/kafka/kafka-table-engine#6-create-the-materialized-view
-- The events' own MV: the engine table's rows (already the events topic's,
-- never the record's xtcp topic) into the MergeTree table. The engine table
-- and xtcp_netlink_events share the column names, so the record's
-- current-epoch MV form applies: fromUnixTimestamp64Nano for the raw Int64
-- timestamp_ns, then * EXCEPT (timestamp_ns). A `CREATE MATERIALIZED VIEW
-- ... TO table` inserts the SELECT's result columns into the target by NAME
-- (INSERT semantics), not by position.
--
-- Single-epoch filtering: WHERE schema_version = 1, the XtcpNetlinkEvents
-- constant's current epoch. A future epoch routes to its own table + MV
-- (the record's per-version fan-out pattern); rows of an epoch this DDL
-- predates are dropped rather than misread. 0 = a pre-versioning producer
-- that never set the field - none ever shipped, dropped the same way.
--
-- The Tuple payload columns pass through by name: the engine table and the
-- MergeTree declare them identically, subcolumns included.

DROP VIEW IF EXISTS xtcp.xtcp_netlink_events_mv;

CREATE MATERIALIZED VIEW xtcp.xtcp_netlink_events_mv TO xtcp.xtcp_netlink_events
  AS SELECT
    fromUnixTimestamp64Nano(timestamp_ns) AS timestamp_ns,
    * EXCEPT (timestamp_ns)
  FROM xtcp.xtcp_netlink_events_kafka
  WHERE length(_error) == 0 AND schema_version = 1;

-- end
