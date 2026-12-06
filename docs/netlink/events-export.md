# Kernel network events: the export path

## Status

**Last updated:** 2026-12-04

**Summary:**
- This is [TODO-SOON.md](../../TODO-SOON.md) §14: parsed events stay inside
  `pkg/xtcpnl`, and they cannot ride the record stream — `XtcpFlatRecord` is
  strictly one row per socket, and a link going down is not a socket.
- Everything upstream of an export already exists, verified in the tree:
  1. **The parsers.** `ParseRtnetlinkEvent`
    (`pkg/xtcpnl/xtcpnl_rtnetlink_events.go:142`) decodes the five families —
    link, addr, route, neigh and rule (`:60-77`) — with the pcap fixtures the
    events arc captured ([goip-parity-events.md](goip-parity-events.md), Tiers
    EC–EG, V377–V401).
  2. **The listener.** `pkg/rtnlmon` (`rtnlmon_linux.go:138`, drain-then-dump,
    the ENOBUFS resync) runs the feed, proven live by the self-test's
    `XTCP2_SELF_TEST_RTNL_EVENTS` flavor (`nix/microvms/self-test.nix:108`).
  3. **The first consumer.** `-localityEvents` folds events into the locality
    snapshot (`pkg/xtcp/enrich_locality_listen.go`, config
    `locality_events_enable = 247`, off by default) — the shape a second
    consumer copies.
  4. **The destination machinery.** The `Destination` interface and its
    registry (`pkg/xtcp/destinations_core.go:18-40`), the record path's own
    envelope batching — flush on `rows_cap`, `size_cap` and the cycle end
    (`pkg/xtcp/deserialize.go:300-330`), the bounded drop-oldest queue
    (`pkg/xtcp/destinations_queue.go`), and the s3 staleness timer
    (`s3FlushControl.interval`, the only flush that is time-armed today).
  5. **The sink machinery.** The ClickHouse DDL directory
    (`build/containers/clickhouse/initdb.d/sql/`), the Kafka engine table with
    the ProtobufList row type (`xtcp_xtcp_flat_records_kafka.sql:322`,
    `kafka_schema = 'xtcp_flat_record.proto:XtcpFlatRecord'`), the per-version
    MV fan-out (`xtcp_xtcp_flat_records_mv.sql`), the errors MV, and the
    `clickhouse-pipeline` self-test flavor that proves the whole path
    (`XTCP2_SELF_TEST_CLICKHOUSE_RECORDS`, `_SCHEMA_VERSION`, the `ENRICH_*`
    set, `self-test.nix:52-77`).
- What is missing is exactly §14's list: a proto representation (five families,
  the 2100–2500 blocks — §14 names four; `fib_rule_hdr` → 2500 is the fifth,
  added after §14 was written), a ClickHouse table + MV, and a destination whose
  batching and flush policy is **measured, not copied** — events are bursty and
  low-volume, the opposite shape to the steady per-poll record stream.
- Progress is in [events-export-status.md](events-export-status.md).

## Contents

- [Reference sources](#reference-sources)
- [What the increment delivers](#what-the-increment-delivers)
- [Out of scope](#out-of-scope)
- [Gates every task inherits](#gates-every-task-inherits)
- [Tier EXM: the policy, measured](#tier-exm-the-policy-measured)
- [Tier EXP: the proto](#tier-exp-the-proto)
- [Tier EXD: the destination](#tier-exd-the-destination)
- [Tier EXC: ClickHouse](#tier-exc-clickhouse)
- [Tier EXU: the close](#tier-exu-the-close)
- [Follow-ups after EXC](#follow-ups-after-exc)
- [See also](#see-also)

## Reference sources

- **Linux:** `~/Downloads/linux` (read-only), 7.3.1 — the workbench guest's
  kernel. The struct members the proto mirrors are cited per field.
- **ClickHouse:** the ProtobufList format (the row type, not a wrapper message)
  — `build/containers/clickhouse/clickhouse_protolist_notes.md` and the
  `clickhouse_protolist` proto that pins it.
- **xtcp2:**
  - the parsers and their corpora (`pkg/xtcpnl`, the `7_1_4` oneshot event
    pcaps, `7_3_1/ws/ev/` and `7_3_1/ws-ip730/ev/` — 66 ev rows — and the
    fifteen crafted monitor files at `internal/goip/testdata/monitor/`);
  - the listener (`pkg/rtnlmon`) and its consumer
    (`pkg/xtcp/enrich_locality_listen.go`);
  - the record path (`pkg/xtcp/deserialize.go` — the envelope, the thresholds,
    the epoch; `destinations_*.go` — the registry and the schemes);
  - the proto house style
    (`proto/xtcp_flat_record/v1/xtcp_flat_record.proto` — the header's
    allocation, naming and evolution rules) and the generation
    (`proto/Makefile`, `gen/go/`);
  - the sink (`build/containers/clickhouse/` — the DDL, the compose, the
    self-test flavors at `nix/microvms/self-test.nix`).

## What the increment delivers

Five things, in dependency order:

1. **The policy, measured** (EXM): the constants — flush interval, rows and
   bytes caps, queue depth — sized from the committed event corpora (a real
   boot's event flood, the churn workloads' bursts, the idle gaps, the
   kernel's own datagram batching), not argued. A committed test pins the
   measured shape so a corpus that changes it fails loudly.
2. **The proto** (EXP): `proto/xtcp_netlink_events/v1/` — a message per family
   (kernel member spelling, kernel-source comments, the 2100–2500 blocks), a
   `NetlinkEvent` wrapper (the nlmsghdr fields, the action, the timestamp, the
   netns provenance, a oneof over the five payloads) and the `Envelope` batch
   container; generated Go and the conversion from `ParseRtnetlinkEvent`'s
   structs, round-tripped over every committed event pcap and crafted blob.
3. **The destination** (EXD): a second `rtnlmon` consumer behind
   `-eventsEnable` + `-eventsDest` (off by default, the `-localityEvents`
   precedent), batching into the events envelope and flushing on rows, bytes,
   time or shutdown — the record path's three triggers plus the one it
   genuinely lacks — through the existing `Destination` registry unchanged.
4. **ClickHouse** (EXC): the events table + MV in the DDL directory, the
   events topic + Kafka engine table (the record's topic untouched), the
   ProtobufList row type, the errors MV, and the events' own epoch constant
   with the self-test reading it from the Go constant — the §11 lesson
   applied on day one.
5. **The close** (EXU): §14 RESOLVED with the pointer, the two deferral
   passages unwound
   ([coverage-expansion.md](coverage-expansion.md): "§14 is the deferred
   interaction", [coverage-status.md](coverage-status.md): "the export path is
   unresolved and deliberately unscoped"), and the index rows.

## Out of scope

- **The other notification families.** Nexthop buckets, netconf, prefix,
  stats, nsid, altname-as-linkprop: the parsers and the monitor rows exist
  ([goip-parity-events-status.md](goip-parity-events-status.md), EC2), but
  v1 exports the five families `ParseRtnetlinkEvent` decodes. Each new family
  is a new oneof arm and a new proto block when its parser carries the
  notification shape — the proto surface grows family by family, never twenty
  fields at once.
- **s3parquet.** The parquet writer is schema-bound to `XtcpFlatRecord`
  (`destinations_s3parquet_schema.go`); events on it is its own schema
  decision. The events ride the byte-carrying schemes (file, stdout, udp,
  unixgram, kafka); which of those the tier proves is named in the gate.
- **A shared listener.** `-localityEvents` and `-eventsEnable` each run their
  own `rtnlmon` per monitored namespace. Two sockets per namespace is the
  simple composition; a fan-out Handler is a refactor only if the measurement
  says the second socket costs something real.
- **Events on by default.** Like `-localityEvents` ("making it the default is
  a later one-line change", the §13 close), the flag ships off.
- **`RTM_NEWNDUSEROPT`.** Still no decoder, still out
  ([goip-parity-events.md](goip-parity-events.md) "Out of scope").

## Gates every task inherits

- Both full suites: `go test -count=1 ./...` and
  `go test -count=1 -tags goip_write ./...` (plus every other tag the tree
  grows; `gotc_write` is the standing example).
- `go vet` in both modes; `gofmt` clean; `nix build .#checks.x86_64-linux.<name>
  --no-link` for every check the task touches, and the full battery at the
  tier's close.
- The docs check `python3 nix/tests/goip_docs.py docs .` — new documents are
  indexed, every link resolves, no orphan blobs.
- Upstream trees read-only; kernel claims cited at `file:line`; evidence IDs
  append-only in [events-export-status.md](events-export-status.md).

## Tier EXM: the policy, measured

The record path flushes on `rows_cap`, `size_cap` and the poll cycle
(`deserialize.go:300-330`) — the cycle is the record path's time trigger, and
events have no cycle. The time trigger's constant, and the caps' values, come
from measurement:

#### EXM-T01: the corpora are the workload

The committed event captures hold every shape the producer will see, with
pcap timestamps: the 7.2.0-era oneshot boot flood
(`pkg/xtcpnl/testdata/7_1_4/netlink_route_events*.pcap` — five pcaps, a real
boot's stream), the 66 workbench ev rows at both iproute2 versions (carrier
flaps, DAD, autoconf routes, the canary join, the bucket upkeep), and the
fifteen crafted monitor files (which carry no timestamps — they are EXP's
round-trip inputs, not this measurement's). Measure and record: events per
datagram, the boot flood's total and its peak per-second and per-100 ms
rates, the idle inter-event gaps, the per-event wire size (the pcap body
sizes as the floor; EXP's message set is the shape above it).

**The premise correction (V403):** this tier expected the kernel to batch
notifications into one `recvmsg`. It does not — **one notification per
datagram**, every corpus, both kernel eras, every family (the only shapes a
datagram ever holds beyond its notification are request echoes and dump
replies, which the export filters). The record path flushes per poll cycle;
events have no cycle, and nothing upstream batches for them — the flush
policy is the batching, and the rows cap, not a recvmsg, is what turns a
flood into envelopes.

#### EXM-T02: the constants, and the test that pins them

The flush interval (a lone event must not wait on a cap the quiet never
reaches), the rows and bytes caps (sized above the measured flood peaks),
and the queue-depth question, written as named constants with the measured
numbers in their comments — and a committed test that walks the corpora and
asserts the measured shape the constants cite (peak rates, datagram sizes,
the one-event-per-datagram rule), so a corpus that changes the shape fails
the test rather than silently stranding the constants.

The live confirmation is EXD's gate, not EXM's: the self-test's rtnl flavor
already drives events and an overrun, and EXD extends it to run the
producer and read the boot's own numbers back.

## Tier EXP: the proto

#### EXP-T01: the messages

`proto/xtcp_netlink_events/v1/`, the flat
  record's own style (`xtcp_flat_record.proto` header): payload fields in the
  kernel's exact spelling with a kernel-source comment each; blocks with
  free-slot markers; `reserved` for every retired number and name; the
  envelope as the batch container (`repeated NetlinkEvent row = 10`, the
  record `Envelope`'s own shape).
  - `LinkEvent` — the `ifinfomsg` block (2100): `ifi_family`, `ifi_type`,
    `ifi_index`, `ifi_flags`, `ifi_change`, then the `IFLA_*` attributes
    `LinkInfo` carries (`ifla_operstate` with its presence bool, `ifla_address`,
    `ifla_mtu`, …) — attributes take the lowercased attribute name, the
    `inet_diag_tos` precedent, and presence is an explicit `has_`-prefixed
    bool beside the value: the events' render semantics depend on presence
    (`HasOperState` distinguishes `IF_OPER_UNKNOWN` from absent), the record
    path never needed it, and the Go structs already carry the pair.
  - `AddrEvent` — `ifaddrmsg` + `IFA_*` (2200); `RouteEvent` — `rtmsg` +
    `RTA_*` (2300); `NeighEvent` — `ndmsg` + `NDA_*` (2400); `RuleEvent` —
    `fib_rule_hdr` + `FRA_*` (2500, the family §14 predates).
  - `NetlinkEvent` — the wrapper: `schema_version`, `timestamp_ns`,
    `nlmsg_type`, `nlmsg_flags`, `nlmsg_seq`, `nlmsg_pid`, the derived action
    enum (the `inet_diag_cong_enum` precedent: the raw value carried beside
    it), the netns provenance (the record path's own per-row netns fields),
    and a oneof over the five payloads.
  - The blocks sit above 2047 — three-byte tags, where the record proto
    keeps every field at two. §14 assigns these numbers; the events' low
    volume (EXM's numbers) is what makes the cost immaterial, and that
    reasoning is recorded in the header beside the allocation.
#### EXP-T02: generation and conversion

`buf` builds the Go
  (`gen/go/xtcp_netlink_events`, the Makefile's path); the conversion from
  the `xtcpnl` event structs is a pure function per family; round-trip tests
  walk every committed event pcap and every crafted notification blob —
  parse, convert, marshal, unmarshal, compare — so the wire shape is proven
  against real kernel bytes, not synthetic ones.

## Tier EXD: the destination

#### EXD-T01: the producer

The design is measured against three constraints the plan's first shape did
not survive (the status doc's decision log): a `rtnlmon` consumer per
monitored namespace, on the namespace's own in-namespace thread (the
`-localityEvents` wiring pattern: the injected `run`, the off-by-default
flag). Its Handler no-ops Run's startup Snapshot (the drain-then-dump is
resync state, not events — the export must not emit a namespace's whole
table at startup), and its Event is the header-carrying variant `rtnlmon`
gains for this: an optional interface, the existing walk hands the handler
the `nlmsghdr` it already holds at the dispatch point, so the wrapper's
nlmsg_seq/nlmsg_pid — the originating process's echo, the §13 note's own
trap — reach the export instead of vanishing at the interface. Flush on
rows cap, bytes cap, the time interval (armed like the s3 staleness timer
— the record path's cycle is the only trigger events do not have) and
shutdown; the constants are EXM's.

#### EXD-T02: the config and the flag

`-eventsEnable` with `events_enable`, `-eventsDest` with `events_dest`
(a destinations URL), and the three flush knobs, defaults from EXM. The
record path's flags, config and behavior untouched. The registry's
factories are single-dest — every one reads the record's `-dest` at build
(`newFileDest`, `newKafkaDest`), so a second instance for `-eventsDest`
cannot resolve through the registry as the plan first said: the v1
exporter owns the file sink (the self-test gate's destination), and the
factory generalization is EXC's measured need, not this arc's refactor.
#### EXD-T03: the gate

The self-test's rtnl flavor grows
  `-eventsEnable -eventsDest file://…`: the flavor's events are read back
  from the file, decoded, and compared with what the flavor drove — the live
  confirmation of EXM's constants (the boot's own flood measured through the
  producer, the overrun path included) — and the unit tests use the
  locality listener's injected-run pattern so nothing needs a kernel.

## Tier EXC: ClickHouse

#### EXC-T01: the table

`xtcp_xtcp_netlink_events.sql` in the DDL
  directory: the MergeTree table, name-mapped like the record's
  (`xtcp_xtcp_flat_records.sql`), `schema_version` as the first column, the
  oneof payloads as their own columns (the format's nested-message mapping
  verified against the container before the DDL is written — a probe run, the
  `clickhouse_protolist_notes.md` method).

**The probe ran (V407)** against the VM flavor's own pin
  (clickhouse/clickhouse-server:26.7-alpine, 26.7.38.18) with a crafted
  two-row envelope — the answers, now the DDL's rules:
  - the `oneof` is **transparent**: ClickHouse lists its members as ordinary
    fields (`link`, `addr`, `route`, `neigh`, `rule`); nothing oneof-specific
    reaches the column set.
  - a nested message maps to a **Tuple column** whose subcolumns are matched
    to the message's fields **by name** — the kernel member spelling passes
    straight through, the same name-mapping the flat record rides.
  - a Tuple may carry a **subset** of the message's fields: proto-side
    extras are skipped, so adding a field to a family message (a free slot,
    no renumber) is NOT an epoch bump — the record's own evolution rule.
  - the absent members of the oneof read as the **default Tuple** (zero /
    empty subcolumns) — indistinguishable from an all-default payload, the
    record's no-Nullable stance carried unchanged; disambiguate with the
    message kind (nlmsg_type), never the value.
  - proto `bytes` maps to String (the raw octets; IPv6 = 16 raw bytes);
    enums map **by numeric value**, the CH Enum labels display-only.
  - the epoch starts at a single `_v1`-less table: `xtcp_netlink_events`
    with `schema_version` as the first column. The record needed the
    `_v0/_v1/_v2` fan-out because pre-versioning daemons existed; the
    events never had a schema_version-less producer, so the per-version
    split is added when epoch 2 arrives, the record's own recipe (a `_vN`
    table + MV, the Merge view re-declared).
#### EXC-T02: the epoch and the topic

`XtcpNetlinkEventsSchemaVersion = 1`
  (`pkg/xtcp/schema_version.go` beside the record's, the same evolution
  rules); the events ride their own topic with their own Kafka engine table
  (the record's `xtcp` topic and its consumers untouched — the MV's header
  comment is the pattern), the ProtobufList row type
  `xtcp_netlink_events.proto:NetlinkEvent`, and the errors MV for the parse
  failures.

**Measured specifics (V407):** the topic is `xtcp-events` (the record's
  `-topic`/`topic` pattern grown an `-eventsTopic`/`events_topic` sibling,
  config field 265, the flag default the topic's own constant — the
  record's `topicCst` shape); the engine table's group
  `xtcp_events`; the engine table carries `timestamp_ns` as raw Int64
  nanoseconds (the record's own rule — ingesting a numeric directly into
  DateTime64 would read as seconds) and the MV converts with
  `fromUnixTimestamp64Nano`, the `* EXCEPT (timestamp_ns)` form the record's
  current-epoch MV uses; the flush tuning (kafka_max_block_size 1024 /
  poll 16 / 2 s) is the record's measured recipe, even less binding here —
  the events envelope caps at 64 rows (EXM's own policy).

**The producer side** — the measured factory generalization: the registry's
  factories stay single-dest (the record's `-dest` is untouched); the events
  exporter grows a sink interface of its own — `file:` always, `kafka:` via
  the `dest_kafka` build tag (the same tag the record's kafka destination
  rides), a minimal kgo producer with the events' own broker (from
  `-eventsDest`) and topic, the exporter's own metrics labels, no schema
  registry (the record path's registration is informational only —
  ClickHouse never consults it). Asking for `kafka:` without the tag is a
  startup error naming the tag — the enrichers'
  `checkEnrichersCompiledIn` pattern, not a silent no-op.
#### EXC-T03: the gate

The `clickhouse-pipeline` flavor grows the events
  path end to end: the producer writing to the topic, the engine table and
  MV moving the rows, the table read back and compared with the flavor's
  driven events; the epoch asserted from the Go constant (the
  `XTCP2_SELF_TEST_SCHEMA_VERSION` lesson: one source, no drift — the
  schema-version nix lib grows an `eventsCurrent` parse beside the record's
  `current`).

**Measured specifics (V407):** the driven events carry a unique
  ifname/label (the EXD-T03 gate's own rule — the file's other events
  cannot satisfy the greps); the read-back SELECTs reach into the Tuple
  subcolumns (`link.ifla_ifname`, `addr.ifa_label` — the probe's own
  access shape); the flavor boots the daemon with
  `-eventsEnable -eventsDest kafka:localhost:19092 -eventsTopic
  xtcp-events` beside the record's own `-dest`/`-topic`; the errors MV is
  asserted empty (a parse failure is a red, not noise); the topic is
  created at boot beside the record's (the rpk create line the record's
  setup already has).

## Tier EXU: the close

#### EXU-T01: the record

§14 marked RESOLVED with the arc's evidence
  pointers; [coverage-expansion.md](coverage-expansion.md)'s deferral passage
  ("deciding the proto surface for twenty families is its own design
  document") and [coverage-status.md](coverage-status.md)'s "unresolved and
  deliberately unscoped" unwound to name the export; the versioning rules of
  [record-versioning.md](../record-versioning.md) extended with the events
  table's; the doc index carries the plan and status rows.

## Follow-ups after EXC

- **Fan-out Handler.** One `rtnlmon` feeding both the locality fold and the
  export, if the two sockets ever measure as a cost.
- **Events on by default**, the §13 "later one-line change" pattern.
- **The s3parquet schema decision**, if events on object storage is ever
  asked for.

## See also

- [TODO-SOON.md §14](../../TODO-SOON.md) — the item this plan resolves.
- [goip-parity-events.md](goip-parity-events.md) — the events arc that built
  the parsers, the listener's fixtures and the monitor rows this exports.
- [record-versioning.md](../record-versioning.md) — the record epoch rules the
  events table inherits.
- [coverage-status.md](coverage-status.md) — the parse-surface ledger the
  deferral passages live in.
