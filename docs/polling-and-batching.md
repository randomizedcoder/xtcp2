# Polling & batching

xtcp2 collects on a fixed cadence rather than continuously. On each tick it dumps every network namespace, deserializes the replies, and accumulates the resulting records into an in-memory protobuf **Envelope** (a batch). The Envelope is flushed to the destination when it crosses a row-count or byte-size threshold — whichever trips first. Batching amortizes per-message overhead at the destination (especially Kafka) and produces predictable, well-sized writes.

## Table of contents

- [The poll loop](#the-poll-loop)
- [Envelopes](#envelopes)
- [Flush thresholds](#flush-thresholds)
- [Timeouts](#timeouts)
- [Configuration](#configuration)
- [See also](#see-also)

## The poll loop

`pkg/xtcp/poller.go` runs the main loop. Driven by a ticker at `-frequency`, each cycle:

1. Issues an `inet_diag` dump across all active namespaces.
2. Deserializes each reply into an `XtcpFlatRecord` (see [netlink collection](netlink/collection.md)).
3. Appends records to the current Envelope.
4. Flushes the Envelope to the destination when a threshold is hit.
5. Reconciles the namespace watcher state (see [network namespaces](network-namespaces.md)).

`-maxLoops` bounds the number of cycles (`0` = run forever), which is mainly useful for tests and one-shot captures.

## Envelopes

The batch container is the `Envelope` message defined in `proto/xtcp_flat_record/v1/xtcp_flat_record.proto` — a wrapper holding a repeated list of `XtcpFlatRecord` rows plus batch metadata. Records are appended to the current Envelope under a lock in `pkg/xtcp/deserialize.go`. Envelopes and records are drawn from `sync.Pool`s (see [performance](performance.md)) so the per-cycle allocation churn stays low.

## Flush thresholds

Two independent caps bound an in-flight Envelope; the first to trip triggers a flush:

- **Row count** (`-envelopeFlushRows`, primary) — cheap and predictable. `0` selects the daemon default of **10000** rows.
- **Byte size** (`-envelopeFlushBytes`, safety net) — caps the Envelope's *uncompressed* proto size. `0` selects the daemon default of **768 KiB**. Note that for Kafka the wire size is typically 3–8× smaller because franz-go compresses after the flush.

Pairing a row cap with a byte cap keeps batches bounded both in count and in memory even when record sizes vary.

Both caps are also tunable at runtime without a restart via `ConfigService.SetEnvelopeFlush` (or `xtcp2ctl set-envelope-flush -threshold-bytes … -threshold-rows …`); the change applies to the next appended record. The admin plane bounds both at 64 MiB / 1,000,000 rows (#340) — above either the RPC is refused. Raising the byte cap increases peak in-flight memory, so keep it well under the container's memory limit. See [gRPC API](./grpc-api.md).

## Per-namespace caps

One namespace's dump is bounded per poll, so a workload with a huge socket table costs a metric, not the collector:

- **Bytes** (`-maxDumpBytes`, default 256 MiB). Packets past the cap are read and drained without being decoded. NLMSG_DONE still ends the dump, so the poll is not held up; the records kept are the dump's first ones. The kernel still builds the rest of the dump.
- **Records** (`-maxRecordsPerNetns`, default 262144). Records past the cap are dropped before their attributes are decoded or enriched.

Each dump cut short adds 1 to `xtcp_dump_dropped_total{reason="bytes"|"records"}` and logs one line naming the namespace's inode. The packets and records dropped are counted in `xtcp_counts{function="Netlinker",variable="dumpBytesCap"}` and `{function="Netlinker",variable="recordsCap"}`. `0` turns a cap off. The caps are startup-only: `ConfigService.Set` keeps the running values. The defaults are deliberately generous and will be revisited against a measured fleet baseline. The namespace count has its own cap, `-maxNetns` ([network namespaces](network-namespaces.md#configuration)).

## Own-listener filter

Sockets on xtcp2's own TCP listeners are not reported — a record whose
endpoints are one of the daemon's bound listener endpoints is dropped
before its attributes are decoded or enriched, and counted in
`xtcp_counts{function="Deserialize",variable="ownListenerDrop"}`. Without
it, a connection to a published listener is the cheapest record amplifier
on the API path — the red team measured ~4K idle connections multiplying
record volume ~149x, every attack socket being itself telemetry (both
sides of each connection: the accepted socket in the daemon's namespace,
the client-side mirror in the attacker's, and the TIME_WAIT churn both
leave behind; issue #342).

Since #435 the filter matches **endpoints, not port numbers**:

- **Server side** — the record's local endpoint (address + port) equals a
  bound listener, and only in xtcp2's own namespace. A same-port server in
  another namespace (a container's HTTPS server while this daemon listens
  on `:443`) is unrelated traffic and is reported.
- **Client side** — the record's remote endpoint equals a bound listener, in
  any namespace. The client-side mirror of a connection to a published
  listener — sitting in the connecting container's namespace — is the
  other half of the amplifier and stays filtered. A **loopback bind**
  (`127.0.0.1`, `::1`) is the exception: loopback is per-namespace, so a
  container's client to its own `127.0.0.1:p` is unrelated and reported.
- A **specific bind** matches its address exactly: an own-namespace socket
  on the same port but a different address is reported. A **wildcard
  bind** (`0.0.0.0`, `::`) matches on the port alone, either side, either
  family — NAT rewrites peer addresses (a Docker port-publish maps
  `host:p` to `container:p`), so an address-exact wildcard match would
  unfilter DNAT'd amplifiers. The price, kept deliberately: under a
  wildcard bind a same-port connection to an unrelated service is dropped
  as before; bind a specific address to avoid it.

`-reportOwnListenerSockets` opts a deployment back into self-observation;
`REPORT_OWN_LISTENER_SOCKETS` does the same from the environment. Unix
listeners produce no inet_diag records and never apply; a daemon with no
TCP listener filters nothing. Dropped records do not count toward
`-maxRecordsPerNetns`: the receiver's header walk runs the same predicate
over the raw bytes, so an attack's sockets cannot use up the cap and push
the namespace's real records out. They are still dumped by the kernel and
read by the daemon; only decoding, enrichment and the cap are spared.

## Socket-count gate

The per-namespace caps bound each dump; `-maxRecordsPerPoll` (default 1,048,576) bounds the whole poll. Before each poll xtcp2 reads every namespace's `/proc/net/sockstat` (TCP `inuse` + `tw`) through an fd opened in that namespace when it was first entered, so the check needs no `setns`. Each read costs a few microseconds: the kernel sums per-CPU counters, so it grows with the CPU count.

When the counts add up to more than the budget, each namespace gets a max-min fair share: namespaces under the share are dumped in full, and only those over it are degraded, lightest step first:

1. **states** — stop asking for TIME_WAIT and SYN_RECV. The kernel drops them before building a record, so a namespace full of TIME_WAIT (or one being SYN-flooded) costs little.
2. **sample** — also split the namespace's sockets into K port shards and ask for one per poll (shard `n mod K` on the gate's n-th poll), with an inet_diag bytecode filter. A socket's shard is set by the larger of its two ports, which is its ephemeral side whichever end it is, so a busy listener's connections spread over every shard, and K polls see each socket once. The K ranges split the namespace's own `net.ipv4.ip_local_port_range` evenly (read through an fd opened in the namespace, only for sampled namespaces; the default 32768–60999 if it can't be read), so a namespace with a widened range spreads as evenly as one with the default. Sockets that share both ports, differing only by address, share a shard; `-maxRecordsPerNetns` still bounds them.

A namespace whose sockstat can't be read is assumed to be at `-maxRecordsPerNetns`. Each degraded namespace-poll adds 1 to `xtcp_poll_degraded_total{level="states"|"sample"}`, a poll that degrades anything logs one line, and `xtcp_poll_sockets` is the total counted. Sockstat doesn't count request sockets (SYN_RECV), so a SYN flood isn't visible to the gate; the per-namespace record cap still applies.

With `-ioUring`, the reads are batched: `-ioUringSockstatBatchSize` (default 64) reads per `io_uring_enter`, run by at most `-ioUringSockstatWorkers` (default 4) kernel io-wq threads, since procfs reads can't be done non-blocking. On a 24-core host, a read costs about 3.3 µs by `pread` and 1.8 µs batched (4096 namespaces: 15 ms and 7 ms per poll). If the ring can't be set up, or a submit fails, xtcp2 falls back to `pread` and counts `xtcp_counts{function="poller",variable="sockstatRing"}`.

Each tracked namespace holds two more fds, its sockstat and its `ip_local_port_range` (besides its netlink socket and its goroutine's saved original namespace); xtcp2 warns at startup if `RLIMIT_NOFILE` is below 4 × `-maxNetns` + 256 (2 × with the gate off). `0` turns the gate off (no sockstat fds, no reads). The settings are startup-only, like the caps above.

`nix run .#microvm-x86_64-socket-scale` exercises the gate against a real kernel: a small namespace's `ss` time as another namespace grows to 500k sockets (shared TCP table, then the other namespace on its own table), xtcp2 with `-maxRecordsPerPoll` below a 500k-socket namespace, a SYN flood against a capped namespace, and one owner creating 2000 namespaces. The sockets come from `tools/sockfill`.

## Timeouts

- `-frequency` (default `10s`) is the interval between dumps.
- `-timeout` (default `5s`) bounds how long a single namespace's dump may take, so one slow or stuck namespace cannot stall the whole cycle. Validation enforces that the poll timeout is shorter than the poll frequency.

## Configuration

| Flag | Default | Purpose |
|---|---|---|
| `-frequency` | `10s` | Interval between dump cycles. |
| `-timeout` | `5s` | Per-namespace dump timeout. |
| `-envelopeFlushRows` | `0` → 10000 | Primary flush cap: rows per Envelope. |
| `-envelopeFlushBytes` | `0` → 768 KiB | Safety-net flush cap: uncompressed Envelope bytes. |
| `-maxLoops` | `0` | Maximum cycles, or `0` for forever. |
| `-maxDumpBytes` | 256 MiB | Bytes of one namespace's dump per poll; `0` = unlimited. `MAX_DUMP_BYTES`. |
| `-maxRecordsPerNetns` | 262144 | Records of one namespace per poll; `0` = unlimited. `MAX_RECORDS_PER_NETNS`. |
| `-maxRecordsPerPoll` | 1048576 | Sockets one poll may ask for, across namespaces; over it, heavy namespaces are degraded. `0` = off. `MAX_RECORDS_PER_POLL`. |
| `-reportOwnListenerSockets` | false | Report sockets on xtcp2's own TCP listeners; default off drops them (the own-listener filter, issues #342/#435). `REPORT_OWN_LISTENER_SOCKETS`. |
| `-ioUringSockstatBatchSize` | 64 | Sockstat reads per io_uring submit (1–1024); with `-ioUring` only. `IO_URING_SOCKSTAT_BATCH_SIZE`. |
| `-ioUringSockstatWorkers` | 4 | Cap on io-wq threads for those reads. `IO_URING_SOCKSTAT_WORKERS`. |

## See also

- [Netlink collection](netlink/collection.md) — where the records in each Envelope come from.
- [Output formats & destinations](output-and-destinations.md) — how a flushed Envelope is marshalled and sent.
- [Performance](performance.md) — Envelope/record pooling.
