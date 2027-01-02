# Operations

This document covers running the end-to-end xtcp2 → Redpanda (Kafka) → ClickHouse pipeline locally with the docker-compose stack, and querying the data once it's flowing. For a hermetic, reproducible version of this pipeline (used in CI), see the [integration testing](integration-testing.md) microVM flavors instead.

## Table of contents

- [The docker-compose stack](#the-docker-compose-stack)
- [Redpanda](#redpanda)
- [ClickHouse](#clickhouse)
- [Link monitor baseline](#link-monitor-baseline)
- [Inspecting images](#inspecting-images)
- [References](#references)

## The docker-compose stack

A legacy `Makefile` at the repo root drives a Docker-based pipeline (separate from the Nix build system, which is what developers use day to day — see [CONTRIBUTING.md](../CONTRIBUTING.md)):

```sh
make build_and_deploy   # build the containers and start the stack
make deploy             # start the stack if already built
make down               # stop and remove the containers
make ch                 # open a clickhouse-client shell
make followxtcp         # follow the xtcp2 container logs
```

Run `cat Makefile` for the full target list (proto checks, dependency updates, volume clearing, etc.).

## Redpanda

Redpanda ships an admin console for inspecting the Kafka topic xtcp2 produces to:

- Console: <http://localhost:8085/>
- The `xtcp` topic: <http://localhost:8085/topics/xtcp?p=-1&s=50&o=-1#messages>

Redpanda keeps messages for 7 days by default, which can fill the disk. See [message bus retention](message-bus-retention.md) for shorter settings.

## ClickHouse

Open a client shell in the ClickHouse container:

```sh
docker exec -ti xtcp-clickhouse-1 clickhouse-client
```

```
5d1ddc0e72b5 :) use xtcp
5d1ddc0e72b5 :) show tables

   ┌─name────────────────────┐
1. │ xtcp_flat_records_kafka │
2. │ xtcp_records            │
3. │ xtcp_records_mv         │
   └─────────────────────────┘
```

The `*_kafka` table is a Kafka table engine consuming the topic; a materialized view (`*_mv`) forwards rows into the destination table. Server logs live in the container:

```sh
docker exec -ti xtcp-clickhouse-1 tail -f /var/log/clickhouse-server/clickhouse-server.err.log
```

ClickHouse troubleshooting queries: <https://clickhouse.com/docs/knowledgebase/useful-queries-for-troubleshooting>

## Link monitor baseline

xtcp2 runs the link monitor by default ([design](design-linkmonitor-in-xtcp2.md)). It records how many links should be up in `/var/lib/xtcp2/link-monitor-baseline.json` (`-linkMonitorBaselineFile`), so the count survives restarts and reboots. The NixOS module creates `/var/lib/xtcp2` 0750 through `StateDirectory`; the file is 0600.

| Task | Command |
|---|---|
| Relearn the count after a planned link change | `systemctl reload xtcp2` (SIGUSR1), or `xtcp2ctl link rebaseline -reason "…"` |
| Check the monitor | `curl -s --unix-socket /run/xtcp2/metrics.sock -H "Authorization: Bearer $(cat <token file>)" http://xtcp2/metrics \| grep -E '^go_link_monitor_\|linkMonitor'` |
| Read the recorded count | `jq . /var/lib/xtcp2/link-monitor-baseline.json` |
| Turn the monitor off | `-linkMonitor=false`, `LINK_MONITOR=false` or `services.xtcp2.linkMonitor.enable = false` |

**No file after a few minutes.** The file is written only once the count is ready (every source healthy, then the settle interval). If that doesn't happen within `-linkMonitorLearnDeadline` (5 min), the monitor uses the visible up count as a provisional baseline, so `up_links_delta` still reports, and sets `go_link_monitor_baseline_provisional 1`. That baseline lives in memory only: no file is written until the count becomes ready. If it stays provisional, `/metrics/collection` shows which source isn't healthy.

**When the monitor is down.** A corrupt, oversized (over 64 KiB), integrity-refused or locked baseline stops only the link monitor. xtcp2 keeps collecting and stays ready, `xtcp_gauges{function="linkMonitor",variable="up"}` reads 0, `xtcp_counts{function="linkMonitor",variable="failed"}` counts the failure, and the link monitor paths answer 503. The journal names the cause. To recover:

1. Read the error: `journalctl -u xtcp2 | grep -i "link monitor"`.
2. If the file is locked, find the other owner. Most often it's a standalone go-link-monitor pointed at the same file; give each its own file.
3. If the file is corrupt **or the integrity check failed** (a record without the checksum xtcp2 itself writes — a baseline from before the checksum existed, an edited file, or a poison attempt), move it aside (`mv /var/lib/xtcp2/link-monitor-baseline.json{,.bad}`), then `systemctl restart xtcp2`. The monitor relearns the count once the links have held for the settle interval (`-linkMonitorSettle`, 30 s).

`xtcp2ctl link rebaseline` and SIGUSR1 are **not** recovery for this: they relearn through a *running* monitor, and once the monitor is down the control RPC answers `Unavailable` (SIGUSR1 is logged and ignored). A refused baseline is recovered only by moving the file aside and restarting.

xtcp2 never rewrites a file it couldn't read, so the bad file is kept for inspection.

## ASN bootstrap and cache artifacts

With `-enrichAsn`, the daemon tries `-ipmetaCachePath`'s current and previous
cache, then `-ipmetaBootstrapPath`, then the live `-asnDbPath` at startup. The
cache and bootstrap candidates are **ours** — written by the daemon's own cache
publish or the `ipmeta-bootstrap` tool — so their load is verified: the Parquet
footer must carry `xtcp2-ipmeta-checksum` and the digest must match the rows.
Anything else is refused (`initAsnEnricher/bootstrap` error, the journal names
`ASN bootstrap artifact rejected`). The live `-asnDbPath` keeps the plain load:
the collector writes its own format.

The check is **integrity, not authenticity** — a swap that recomputes the digest
still loads. What actually pins the artifact is where it comes from: a Nix
deploy builds it from `nix/ipmeta-bootstrap-lock.json` into a read-only store
path; a file-based deploy should at minimum mount the bootstrap read-only.

**Upgrading onto the checksum (the one-time refusal).** The first restart of this
build rejects every ASN artifact written before the checksum existed: both
cache generations (`current` and `previous`, written by an older daemon's
publish) and a file-based bootstrap baked by the older `ipmeta-bootstrap` tool
carry no `xtcp2-ipmeta-checksum`, so each is refused (`ASN <source> artifact
rejected` in the journal, `initAsnEnricher/<source>` error count). This is a
one-time, expected refusal, and what it costs depends on the live path: with
`-asnDbPath` available, enrichment recovers at the first live load and the
publish writes a fresh checksummed cache over the refused one; **without a
live artifact (the file-based deploy shape), enrichment starts empty** — the
trusted artifacts are exactly the thing that was refused.

**Before restarting, stage a checksummed bootstrap** so the refusal never
leaves the table empty:

```sh
# from the NEW build (the ipmeta-bootstrap that writes the checksum), on a
# trusted input: the collector artifact the operator already trusts —
# never the legacy cache file, and never the file being replaced
ipmeta-bootstrap -in <trusted collector artifact.parquet> \
  -out <ipmetaBootstrapPath>
# then restart, and confirm the table in force:
#   xtcp_gauges{function="loadAsn",variable="source",type="bootstrap"} 1
#   xtcp_gauges{function="loadAsn",variable="prefixes"} > 0
```

A Nix deploy needs none of this: the image build bakes the checksummed
bootstrap from `nix/ipmeta-bootstrap-lock.json` (a pinned input, a read-only
store path). The refused legacy cache needs no action — the next successful
live load replaces it — but the refused legacy bootstrap stays refused until
replaced, because a file-based bootstrap never rewrites itself.

**To recover from a refused bootstrap/cache** (a file from before the checksum
existed, an edited file, or a poison attempt): replace the file with an
`ipmeta-bootstrap` output (`ipmeta-bootstrap -in <collector artifact.parquet>
-out /var/lib/xtcp2/asn/bootstrap.lookup.parquet.zst`), then restart. A refused
candidate is never loaded, so the daemon keeps collecting — enrichment answers
miss until a valid artifact or the live path loads. `xtcp_gauges{function=
"loadAsn",variable="source",type=…}` names the artifact in force
(`current`/`previous`/`bootstrap`/`live`), and the `prefixes`/`loadedAt` gauges
are published for every load, bootstrap-only included.

## Inspecting images

[`dive`](https://github.com/wagoodman/dive) is handy for inspecting the layers of the built images:

```sh
dive randomizedcoder/xtcp_clickhouse
```

## References

Background reading collected during development:

- Dynamic protobuf in Go — <https://vincent.bernat.ch/en/blog/2023-dynamic-protobuf-golang>
- [vtprotobuf](https://github.com/planetscale/vtprotobuf)
- [protodelim](https://pkg.go.dev/google.golang.org/protobuf/encoding/protodelim) — length-delimited protobuf framing
- ClickHouse + Kafka engine latency/throughput — <https://www.mux.com/blog/latency-and-throughput-tradeoffs-of-clickhouse-kafka-table-engine>
- ClickHouse Kafka engine — <https://altinity.com/blog/kafka-engine-the-story-continues>

## See also

- [Output formats & destinations](output-and-destinations.md) — the protobufList format ClickHouse consumes.
- [protobufList migration](protobuflist-migration.md) — the batch wire format in depth.
- [Integration testing](integration-testing.md) — the reproducible microVM pipeline.
