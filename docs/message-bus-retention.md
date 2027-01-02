# Message bus retention

xtcp2 can send records to Kafka/Redpanda, NATS, NSQ or Valkey. The bus is a buffer between xtcp2 and the consumer (usually ClickHouse), not the long-term store. Once the consumer has read a message, the copy on the bus only uses disk.

**Set a short retention before you deploy. We suggest 24 hours.** The defaults keep data for a week, or forever.

## Table of contents

- [Defaults](#defaults)
- [Choosing a value](#choosing-a-value)
- [Kafka and Redpanda](#kafka-and-redpanda)
- [NATS](#nats)
- [NSQ](#nsq)
- [Valkey](#valkey)
- [What to monitor](#what-to-monitor)
- [See also](#see-also)

## Defaults

| Bus | Kept by default | What to do |
|---|---|---|
| Redpanda | 7 days, no size limit | Set `retention.ms`, `retention.bytes` and `segment.ms` |
| Apache Kafka | 7 days, no size limit | Same |
| NATS (core) | Nothing: subscribers that are offline miss the data | Nothing to set; use JetStream if you need a buffer |
| NATS JetStream | **Forever**, no size limit on the stream | Set `--max-age` and `--max-bytes` |
| NSQ | Until every channel has consumed it, with no time limit | Monitor the backlog; remove unused channels |
| Valkey pub/sub | Nothing: subscribers that are offline miss the data | Nothing to set |

## Choosing a value

Retention is how long the consumer can be down before you lose data. Pick the longest outage you want to survive, then check that it fits on the disk.

- **24 hours** is a good start: it covers an overnight outage.
- **72 hours** covers a weekend with nobody on call.
- **Less than 1 hour** suits tests. Our own ClickHouse microVM tests use 10 minutes.

To estimate the disk: in our stress test, zstd-compressed records took about 40 bytes each on Redpanda. That load is synthetic and repetitive, so measure your own traffic.

| Records per second | 24 hours | 7 days |
|---|---|---|
| 3,000 | 10 GB | 73 GB |
| 30,000 | 104 GB | 726 GB |

Multiply by the replication factor. Only the Kafka destination compresses; NATS and NSQ receive the marshalled bytes as they are, so expect them to need more.

Set a size limit as well as a time limit. Time alone does not protect the disk if the record rate jumps.

**Size the limit from your own rate.** The limit that is reached first wins, so one that is too small quietly shortens the retention. The 10 GiB in the examples below holds about 24 hours at 3,000 compressed records per second, but only about 2.5 hours at 30,000. Work out your daily volume, then add some headroom.

## Kafka and Redpanda

**Create the topic before starting xtcp2.** xtcp2 allows the broker to auto-create a missing topic, and an auto-created topic gets the broker's defaults.

Redpanda, 24 hours or 10 GiB per partition, whichever comes first (change 10 GiB to [suit your rate](#choosing-a-value)):

```sh
rpk topic create xtcp --partitions 1 --replicas 1 \
  -c retention.ms=86400000 \
  -c retention.bytes=10737418240 \
  -c segment.ms=3600000
```

For a topic that already exists:

```sh
rpk topic alter-config xtcp \
  --set retention.ms=86400000 \
  --set retention.bytes=10737418240 \
  --set segment.ms=3600000
```

Always check the result. `rpk topic alter-config` can exit 0 even when it failed:

```sh
rpk topic describe xtcp -c | grep -E '^(retention|segment)\.'
```

To change the default for every topic on a Redpanda cluster that does not set its own:

```sh
rpk cluster config set log_retention_ms 86400000
```

Apache Kafka uses the same topic settings, through `kafka-topics.sh --config` and `kafka-configs.sh --alter --add-config`.

### Why `segment.ms` matters

A partition is a series of segment files, and Redpanda only deletes closed ones. A segment closes when it is full (`segment.bytes`: 128 MiB on Redpanda, 1 GiB on Kafka) or old enough (`segment.ms`: 14 days on Redpanda, 7 days on Kafka). On a quiet topic, a segment can stay open long past your retention. `segment.ms=3600000` closes it every hour.

Changing `segment.bytes` does not affect the segment that is already open, so set it when you create the topic.

## NATS

xtcp2 publishes with core NATS, to the subject named by `-topic`. Core NATS stores nothing, so records sent while the consumer is offline are lost.

To buffer them, create a JetStream stream on that subject. It captures what xtcp2 publishes, with no change to xtcp2. JetStream keeps messages forever by default, so set a time and a size limit here too. These examples use 24 hours or 10 GiB, whichever comes first. JetStream receives uncompressed records, so 10 GiB holds less time than it does on Kafka: [measure your traffic](#choosing-a-value) and raise it to match.

```sh
nats stream add XTCP --subjects xtcp \
  --retention limits --discard old \
  --max-age 24h --max-bytes 10GiB --defaults
```

For a stream that already exists:

```sh
nats stream edit XTCP --max-age 24h --max-bytes 10GiB
```

- **Always set the limits.** With `--defaults` alone, age, size and message count are all unlimited.
- **Keep `--discard old`.** xtcp2 does not wait for a JetStream acknowledgement. With `--discard new`, a full stream rejects new records and xtcp2 still counts them as sent.
- **`--retention work`** deletes each message once it is acknowledged. It suits a single consumer. Keep `--max-age` and `--max-bytes`, because an offline consumer acknowledges nothing.

### Reading JetStream from ClickHouse

Use ClickHouse's `NATS` table engine with the same columns as the Kafka table. We test this with `microvm-x86_64-nats-pipeline-stress`. Create the stream and a pull consumer first:

```sh
nats consumer add XTCP clickhouse --pull --ack explicit \
  --deliver all --wait 60s --defaults
```

```sql
ENGINE = NATS
SETTINGS
  nats_url = 'nats:4222',
  nats_stream = 'XTCP',
  nats_consumer_name = 'clickhouse',
  nats_subjects = 'xtcp',
  nats_format = 'ProtobufList',
  nats_schema = 'xtcp_flat_record.proto:XtcpFlatRecord',
  nats_handle_error_mode = 'stream';
```

- **Use ClickHouse 26.12 or later.** We tested 26.7.38.18 and 26.12.13.5. With 26.7, ClickHouse reconnected after a NATS restart but read nothing until the table was detached and attached again. It also failed to store multi-row messages with `nats_handle_error_mode = 'stream'`.
- **`_error` is NULL when a message parsed**, where the Kafka engine gives an empty string. Views copied from the Kafka setup must test `ifNull(_error, '') = ''`; `length(_error) = 0` silently drops every row.

## NSQ

NSQ has no time-based retention. It deletes a message once each channel has consumed it, so a healthy setup stays small. The backlog grows, in memory and then on disk, when:

- a consumer is offline or too slow
- a channel is no longer used but still exists
- the topic has no channels yet, because `nsqd` holds the messages for the first one

Create the channel before starting xtcp2, delete channels you stop using, and alert on depth. If losing data is better than using disk, add `#ephemeral` to the topic name (`-topic 'xtcp#ephemeral'`): `nsqd` then drops messages beyond `--mem-queue-size` instead of writing them to disk.

## Valkey

xtcp2 uses `PUBLISH`, which stores nothing. There is no retention to set, and records sent while no subscriber is connected are lost. Use another bus if you need a buffer.

## What to monitor

- **Disk use** on the bus. A full disk stops ingestion for everything on that broker.
- **Consumer lag** (Kafka/Redpanda), pending messages (JetStream) or channel depth (NSQ). Alert well before the lag reaches your retention: past that point, unread data is deleted.

## See also

- [Output formats & destinations](output-and-destinations.md): configuring each destination.
- [Operations](operations.md): the Redpanda → ClickHouse pipeline.
- Vendor docs: [Redpanda disk use](https://docs.redpanda.com/current/manage/cluster-maintenance/disk-utilization/), [Kafka topic settings](https://kafka.apache.org/41/configuration/topic-configs/), [JetStream streams](https://docs.nats.io/nats-concepts/jetstream/streams), [NSQ design](https://nsq.io/overview/design.html), [Valkey pub/sub](https://valkey.io/topics/pubsub/).
