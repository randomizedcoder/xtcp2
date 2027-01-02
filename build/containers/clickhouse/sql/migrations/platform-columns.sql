-- Add platform and kernel_version to epoch 2. See docs/record-versioning.md.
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

SELECT throwIf(count() != 2, 'Apply accecn-columns.sql before upgrading')
FROM system.columns WHERE database = 'xtcp' AND table IN ('xtcp_flat_records_v2', 'xtcp_flat_records_kafka')
  AND name = 'tcp_info_options2';

SELECT throwIf(count() != 2, 'Apply nsid-assigned.sql to the epoch-2 and Kafka tables first')
FROM system.columns WHERE database = 'xtcp' AND table IN ('xtcp_flat_records_v2', 'xtcp_flat_records_kafka')
  AND name = 'nsid_assigned';

SELECT throwIf(count() != 16, 'Apply the treatment migration before upgrading')
FROM system.columns WHERE database = 'xtcp' AND table IN ('xtcp_flat_records_v2', 'xtcp_flat_records_kafka')
  AND name IN ('agent_id', 'host_boot_id', 'collection_id', 'treatment_state_revision',
               'treatment_assignment_id', 'treatment_generation', 'treatment_applied_timestamp_ns',
               'treatment_algorithm_exposed');

SELECT throwIf(count() != 0, 'Existing platform and kernel_version columns must be LowCardinality(String)')
FROM system.columns WHERE database = 'xtcp'
  AND table IN ('xtcp_flat_records_v2', 'xtcp_flat_records_kafka', 'xtcp_flat_records')
  AND name IN ('platform', 'kernel_version') AND type != 'LowCardinality(String)';

SELECT throwIf(count() != 0, 'Check for schema drift between Kafka and epoch 2 before upgrading')
FROM (
    SELECT name FROM system.columns
    WHERE database = 'xtcp' AND table IN ('xtcp_flat_records_v2', 'xtcp_flat_records_kafka')
      AND name NOT IN ('platform', 'kernel_version')
    GROUP BY name HAVING count() != 2 OR (name != 'timestamp_ns' AND uniqExact(type) != 1)
);

-- ClickHouse 25.3 cannot ADD COLUMN to Kafka. Derive the exact row types
-- from epoch 2, except for timestamp_ns which is still raw on the wire.
CREATE TABLE xtcp.xtcp_flat_records_kafka_platform_swap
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
    schema_version, daemon_version,
    CAST('', 'LowCardinality(String)') AS platform,
    CAST('', 'LowCardinality(String)') AS kernel_version,
    * EXCEPT (schema_version, daemon_version, platform, kernel_version)
      REPLACE(toUnixTimestamp64Nano(timestamp_ns) AS timestamp_ns)
FROM xtcp.xtcp_flat_records_v2;

SELECT throwIf(count() != 2 OR uniqExact(engine_full) != 1,
    'Kafka settings differ. Check the staging table and copy the live SETTINGS before retrying')
FROM system.tables WHERE database = 'xtcp'
  AND name IN ('xtcp_flat_records_kafka', 'xtcp_flat_records_kafka_platform_swap');

-- Refresh the in-process descriptor before any new consumer can use it.
SYSTEM DROP FORMAT SCHEMA CACHE FOR Protobuf;

ALTER TABLE xtcp.xtcp_flat_records_v2
    ADD COLUMN IF NOT EXISTS platform LowCardinality(String) AFTER daemon_version,
    ADD COLUMN IF NOT EXISTS kernel_version LowCardinality(String) AFTER platform;
ALTER TABLE xtcp.xtcp_flat_records
    ADD COLUMN IF NOT EXISTS platform LowCardinality(String) AFTER daemon_version,
    ADD COLUMN IF NOT EXISTS kernel_version LowCardinality(String) AFTER platform;

EXCHANGE TABLES xtcp.xtcp_flat_records_kafka AND xtcp.xtcp_flat_records_kafka_platform_swap;
DROP TABLE xtcp.xtcp_flat_records_kafka_platform_swap SYNC;
