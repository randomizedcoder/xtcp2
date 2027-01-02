-- Add proc_pid, proc_name and proc_start_time_ns to epoch 2. See
-- docs/design-process-fields.md.
-- Pause ALL producers, verify zero committed consumer lag on every partition,
-- install the updated format schema (25.3 needs the nested variant described
-- in docs/record-versioning.md), then run with clickhouse-client
-- --multiquery (stop on first error). Keep producers paused until verification.
-- Match the SETTINGS below to SHOW CREATE TABLE xtcp.xtcp_flat_records_kafka.
-- The staging table has no materialized views and cannot drain the topic.

-- Require the shipped layout, including the error sink. EXCHANGE requires
-- Atomic. Keep the four views attached to the live name throughout the swap.
SELECT throwIf(count() != 1, 'Expected an Atomic xtcp database')
FROM system.databases WHERE name = 'xtcp' AND engine = 'Atomic';

SELECT throwIf(count() != 5, 'Check the Merge table, all three epoch tables and the error sink')
FROM system.tables WHERE database = 'xtcp' AND
    ((name = 'xtcp_flat_records' AND engine = 'Merge') OR
     (name IN ('xtcp_flat_records_v0', 'xtcp_flat_records_v1', 'xtcp_flat_records_v2',
               'xtcp_flat_records_errors') AND engine LIKE '%MergeTree'));

SELECT throwIf(count() != 1, 'Restore the Kafka table and all four materialized views before upgrading')
FROM system.tables WHERE database = 'xtcp' AND name = 'xtcp_flat_records_kafka' AND engine = 'Kafka'
  AND hasAll(dependencies_table, ['xtcp_flat_records_v0_mv', 'xtcp_flat_records_v1_mv',
                                  'xtcp_flat_records_v2_mv', 'xtcp_flat_records_errors_mv']);

SELECT throwIf(count() != 6, 'Apply platform-columns.sql before upgrading')
FROM system.columns WHERE database = 'xtcp'
  AND table IN ('xtcp_flat_records_v2', 'xtcp_flat_records_kafka', 'xtcp_flat_records')
  AND name IN ('platform', 'kernel_version');

SELECT throwIf(count() != 0,
    'Existing proc columns must be UInt32, LowCardinality(String) and Int64')
FROM system.columns WHERE database = 'xtcp'
  AND table IN ('xtcp_flat_records_v2', 'xtcp_flat_records_kafka', 'xtcp_flat_records')
  AND ((name = 'proc_pid' AND type != 'UInt32')
    OR (name = 'proc_name' AND type != 'LowCardinality(String)')
    OR (name = 'proc_start_time_ns' AND type != 'Int64'));

SELECT throwIf(count() != 0, 'Check for schema drift between Kafka and epoch 2 before upgrading')
FROM (
    SELECT name FROM system.columns
    WHERE database = 'xtcp' AND table IN ('xtcp_flat_records_v2', 'xtcp_flat_records_kafka')
      AND name NOT IN ('proc_pid', 'proc_name', 'proc_start_time_ns')
    GROUP BY name HAVING count() != 2 OR (name != 'timestamp_ns' AND uniqExact(type) != 1)
);

-- Refresh the in-process descriptor before any new consumer can use it.
SYSTEM DROP FORMAT SCHEMA CACHE FOR Protobuf;

-- The storage tables gain the columns first. That step is safe to repeat, and
-- a rerun after a failure below continues from here.
ALTER TABLE xtcp.xtcp_flat_records_v2
    ADD COLUMN IF NOT EXISTS proc_pid UInt32 AFTER enrich_socket_interface_name,
    ADD COLUMN IF NOT EXISTS proc_name LowCardinality(String) AFTER proc_pid,
    ADD COLUMN IF NOT EXISTS proc_start_time_ns Int64 AFTER proc_name;
ALTER TABLE xtcp.xtcp_flat_records
    ADD COLUMN IF NOT EXISTS proc_pid UInt32 AFTER enrich_socket_interface_name,
    ADD COLUMN IF NOT EXISTS proc_name LowCardinality(String) AFTER proc_pid,
    ADD COLUMN IF NOT EXISTS proc_start_time_ns Int64 AFTER proc_name;

-- ClickHouse 25.3 cannot ADD COLUMN to Kafka. Rebuild the Kafka table from
-- epoch 2, which now holds the columns in the record's field-number order.
CREATE TABLE xtcp.xtcp_flat_records_kafka_process_swap
ENGINE = Kafka
SETTINGS
  kafka_broker_list = 'redpanda-0:9092',
  kafka_topic_list = 'xtcp',
  kafka_group_name = 'xtcp',
  kafka_schema = 'xtcp_flat_record.proto:XtcpFlatRecord',
  kafka_format = 'ProtobufList',
  kafka_max_rows_per_message = 10000,
  kafka_num_consumers = 1,
  kafka_thread_per_consumer = 0,
  kafka_skip_broken_messages = 0,
  kafka_handle_error_mode = 'stream',
  kafka_max_block_size = 1024,
  kafka_poll_max_batch_size = 16,
  kafka_flush_interval_ms = 2000
EMPTY AS SELECT
    * REPLACE(toUnixTimestamp64Nano(timestamp_ns) AS timestamp_ns)
FROM xtcp.xtcp_flat_records_v2;

SELECT throwIf(count() != 2 OR uniqExact(engine_full) != 1,
    'Kafka settings differ. Check the staging table and copy the live SETTINGS before retrying')
FROM system.tables WHERE database = 'xtcp'
  AND name IN ('xtcp_flat_records_kafka', 'xtcp_flat_records_kafka_process_swap');

EXCHANGE TABLES xtcp.xtcp_flat_records_kafka AND xtcp.xtcp_flat_records_kafka_process_swap;
DROP TABLE xtcp.xtcp_flat_records_kafka_process_swap SYNC;
