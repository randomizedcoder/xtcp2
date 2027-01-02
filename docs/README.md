# xtcp2 documentation

This is the documentation hub for **xtcp2**, a Linux network observability suite for TCP socket diagnostics, network-state inspection, Ethernet/RDMA port health, and enriched telemetry. xtcp2 observes by default and changes nothing on the host; the one exception is the opt-in, human-reviewed [TCP route treatment controller](tcp-controller.md), which an operator has to deploy and enable and whose actuator only ever touches routes it owns. If you just want the feature summary or to build and run it, start with the [top-level README](../README.md). This hub explains *how it works* and links to detailed feature documentation.

## Table of contents

- [Background](#background)
- [Design philosophy](#design-philosophy)
- [Core features](#core-features)
- [For developers](#for-developers)
- [Operations](#operations)

## Background

The Linux kernel exposes detailed TCP socket diagnostics over a netlink socket family called `inet_diag` (`sock_diag`) — the same mechanism `ss --info` uses. Compared to parsing `/proc/net/tcp`, netlink is far cheaper and carries structured per-socket attributes: the full `tcp_info` struct, the congestion-control algorithm and its private state (BBR, DCTCP, Vegas), socket memory accounting, cgroup and class IDs, and more.

xtcp2 issues `inet_diag` dump requests and turns each reply into a flat protobuf record. Crucially, a netlink socket only sees the network namespace it was opened in, so to observe containers xtcp2 enters each namespace with `setns(CLONE_NEWNET)` and opens a socket there. The kernel also offers `NDIAG_FLAG_LISTEN_ALL_NSID` for cross-namespace listening sockets — see the [netlink_diag.h definition](https://github.com/torvalds/linux/blob/master/include/uapi/linux/netlink_diag.h) — but the per-namespace-socket approach is what gives xtcp2 a consistent view of every TCP socket in every namespace.

This project is a complete rewrite of the original [xtcp](https://github.com/randomizedcoder/xtcp), keeping the concept but rebuilding the internals for throughput and namespace coverage.

## Design philosophy

- **Build-tagged destinations and enrichment.** Heavy destination libraries (Kafka, NATS, NSQ, Valkey, S3/Parquet) and ASN/locality enrichment are gated behind build tags so you can compile a binary with the features you need. Stdlib destinations, including stdout/stderr, files, TCP, HTTP(S), UDP, Unix sockets, and null, are always compiled in. See [build flavors](build-flavors.md).
- **Pooled allocations.** Packet buffers, netlink headers, and protobuf `Envelope` / `XtcpFlatRecord` messages are recycled through type-safe `sync.Pool` wrappers (`pkg/xsync`) to keep GC pressure low under high socket counts.
- **Parallelism per namespace.** Each socket has one receiver and configurable parallel decoders (`-netlinkers`) so parsing can scale with flow counts.
- **Optional `io_uring`.** On Linux 6.1+ an opt-in `io_uring` path reads netlink with one multishot recv per socket, reaping completions in batches.
- **Fail fast and loud.** The daemon verifies its Linux capabilities at startup and refuses to run (with a precise message) when a hard requirement is missing.

## Core features

Each feature has a dedicated document with its own table of contents and component breakdown.

### [Reviewed TCP route treatments](tcp-controller.md)

An optional controller uses ClickHouse evidence and PostgreSQL state to propose
destination-specific TCP treatments, run human-reviewed canaries, and withdraw
failed trials. Agents persist protobuf-text journals and reconcile owned routes;
an independent watchdog enforces trial expiry. Route application is disabled by
default. The controller has its own mTLS listener and operator client.

### [Netlink TCP collection](netlink/collection.md)
Reads TCP socket state from the kernel via the `inet_diag` netlink interface. A registry of 13 attribute deserializers (`info`, `cong`, `meminfo`, `skmem`, `bbr`, `dctcp`, `vegas`, `tos`, `tc`, `shut`, `classid`, `cgroup`, `sockopt`) decodes each socket's attributes into a flat record; you choose which to decode with `-deserializers`.

All netlink documentation lives together in **[docs/netlink/](netlink/)** — the production read path, the coverage audit against `vishvananda/netlink`, the expansion roadmap, and its status tracker.

### [Multi-namespace visibility](network-namespaces.md)
Combines `/proc/<pid>/ns/net` discovery with bind-mounted namespaces under `/run/netns/` and `/run/docker/netns/`, deduplicating by inode. It opens a socket in each namespace via `setns` and reconciles container/pod churn before polls by default, with a background fallback. Visibility depends on accessible processes, mounts, and capabilities.

### [Native Go network inspection](netlink/README.md)

`goip` and `pkg/xtcpnl` provide native Go inspection of links, addresses, routes, neighbors, rules, and other supported iproute2 objects. `goip-parity` checks kernel requests and command output against `ip`; see [coverage status](netlink/coverage-status.md). Implemented write verbs generate dry-run request files only. The [network-control API](design-network-control-grpc.md) is a future design, not an available kernel-mutation service.

### [Ethernet/RDMA statistics and link health](../cmd/go-link-monitor/README.md)

`go-link-monitor` collects netdev, ethtool driver/PHY, RDMA, and host protocol statistics. It tracks a persisted up-link baseline, speed/duplex/width, flaps, errors, and collector health, exposing a sparse problem summary and detailed Prometheus category/interface paths. It is also [embedded in xtcp2 and enabled by default](design-linkmonitor-in-xtcp2.md). Optional read-only [goip HTTP paths](../cmd/go-link-monitor/IP-ARGV-PATHS-DESIGN.md) support remote inspection. Alerting systems consume the signals; the monitor does not perform remediation. The only xtcp2 component that changes host state is the opt-in [treatment controller](tcp-controller.md), and it does so only after operator review.

### [Metadata enrichment](design-metadata-enrichment.md)

Socket records can carry container/namespace identity, NIC and LLDP uplink context, [destination locality and interface names](locality-enrichment.md), and [destination network owner/representative ASN](ipfeed-asn-enrichment.md). ASN/locality need matching build flavors as well as runtime enablement. Current ASNs are provider mappings, not verified per-prefix BGP origins; BGP RIB/MRT and next-hop ASN remain future work.

The [IP-feed collector](../cmd/ipfeed-collector/README.md) produces lookup artifacts. [Bootstrap and cache support](status-embedded-ipmeta-bootstrap.md) lets the daemon start from an existing artifact and retain the last good lookup table while live data refreshes. Collector artifacts contain richer provider/service/region/provenance metadata than the fields copied into socket records.

### [Polling & batching](polling-and-batching.md)
A poll loop dumps every namespace on a fixed interval, deserializes the replies into an in-memory protobuf `Envelope`, and flushes that batch to the destination when it crosses a row-count or byte-size threshold.

### [Output formats & destinations](output-and-destinations.md)
Seven marshallers (`protobufList`, `protoJson`, `protoText`, `msgpack`, `jsonl`, `csv`, `tsv`) and pluggable destinations: stdout/stderr, files, TCP, HTTP(S), UDP, Unix stream/datagram, null, Kafka with schema-registry support, NATS, NSQ, Valkey, and S3/Parquet. Includes the protobufList batch format used for ClickHouse ingestion and the separate S3 record-to-Parquet path.

### [Message bus retention](message-bus-retention.md)
How long Kafka/Redpanda, NATS, NSQ and Valkey keep records by default, and how to set a shorter retention (24 hours suggested) so the bus does not fill its disk.

### [gRPC API](grpc-api.md)
gRPC is served on a listener configured for it, by convention `/run/xtcp2/grpc.sock`, with bearer/HMAC authentication ([listeners](security.md#listeners)). `ConfigService` reads/changes daemon configuration, `XTCPFlatRecordService` streams/polls live records, and `LinkMonitorService` administers monitoring. Clients include `xtcp2client`, `xtcp2ctl`, and vendored `grpcurl`.

### [Listener security](security.md)

Current TCP/UDS, TTL/hop-limit, bearer/HMAC, and read/admin protections, with defaults, tradeoffs, recommended deployment profiles, secret handling, and verification examples. Authentication is off by default; native TLS and the connection/accept-rate limits proposed in the earlier design are not implemented.

### [Security advisory: `ConfigService.Set` filesystem writes](security-hardening/security-vulnerability-configservice-set-fs-write.md)

`Set` re-executes the daemon with an attacker-chosen config and, absent path validation, becomes a root file-write primitive (`file:` destinations, `capture_path`, `baseline_file`, `ipmeta_cache_path`, unix listeners). The advisory maps every primitive, documents the container deployment and its permission model (runtime settings → Linux primitives, what `NET_ADMIN`+`SYS_ADMIN` really grant, what is restricted/filtered), checks the classic container-escape path idioms target-by-target, and lays out the layered fix: build-time elimination, protovalidate path rules, a runtime path policy with frozen fields, a universal validating interceptor, Landlock self-confinement, a chrooted state-writer process split, and privilege brokers that take the capabilities and `docker.sock` out of the collector. The [hardening plan](security-hardening/plan-configservice-set-hardening.md) tracks the workstreams; the [implementation plan](security-hardening/implementation-plan.md) sequences the phases and PRs; the phase drill-downs go deep: [phase 1](security-hardening/phase-1-code-hardening.md) (build tags, proto validators, path policy, interceptor, audit, CI gates, a startup confinement check), [phase 2](security-hardening/phase-2-kernel-confinement.md) (Landlock self-confinement, full test matrices), [phase 3](security-hardening/phase-3-writer-split.md) (the writer-process split with its path-free proto protocol and the complete write inventory), [phase 4](security-hardening/phase-4-egress-fleet-lockdown.md) (egress pinning, escape-hatch removal, v1.x retirement, standing CI gates), and [phase 5](security-hardening/phase-5-privilege-brokers.md) (netlink and Docker brokers with typed, validated APIs; per-process seccomp and AppArmor profiles).

### [Observability](observability.md)
Prometheus metrics, Go `pprof` endpoints, optional Pyroscope continuous profiling, and the startup capability check that explains exactly which Linux capabilities are required.

The [metrics reference](metrics.md) lists every series xtcp2 exports, which ones are on by default, and the per-record ones `-debugPrometheus` adds.

### [Performance](performance.md)
The optional `io_uring` reader/writer path, the `pkg/xsync` typed `sync.Pool` / `sync.Map` wrappers, netlinker parallelism, and runtime knobs (`GOMAXPROCS`, OS thread cap).

### [Testing & quality](testing-and-quality.md)
Captured netlink `.pcap` fixtures across kernel versions validate typed deserializers alongside parity checks, unit/race tests, benchmarks, and microVM lifecycle scenarios. See the [quality report](quality-report.md) for recorded measurements.

## For developers

See **[CONTRIBUTING.md](../CONTRIBUTING.md)** for the development environment, the full set of Nix build/test targets, the automated test suite (unit, race, per-flavor, and microVM integration tests), linting tiers, and protobuf regeneration. Related references:

- [Performance optimizations](performance-optimizations.md) — the profile-driven optimization roadmap (candidate improvements, effort, and trade-offs).
- [Protobuf formats](protobuf-formats.md) — the config/data/ClickHouse schemas, generated code, and how to regenerate.
- [Parquet format](parquet-format.md) — the S3/Parquet layout and schema, for data teams consuming the export.
- [Listener security hardening](design-listener-security-hardening.md) — historical design, including unimplemented proposals; use the [security guide](security.md) for current behavior and deployment recommendations.
- [Red-team plan](redteam-plan.md) — adversary simulation for xtcp2 in a container on Ubuntu 24.04: attack-surface inventory, scenario catalog (recon, auth, admin abuse, DoS, host/netlink assurance, UDS, artifacts, parsers), and the Vagrant/libvirt harness that runs the scenarios from this repo.
- [Red-team implementation](redteam-implementation.md) — execution companion to the red-team plan: harness architecture, per-phase tasks with definition of done, cross-cutting workstreams, effort estimates, risks, and the program-level exit criteria.
- [Red-team harness build plan](redteam-harness.md) — concrete Phase 0 wiring into flake.nix and nix/: what the existing infra already provides (verified), design decisions, the nix/redteam.nix and vagrant/ file specs, the rt-1-1 walkthrough, and the commit-by-commit build sequence.
- [Fleet jitter & upload backoff](design-jitter-and-backoff.md) — thundering-herd avoidance: poll jitter, jittered S3 flush (size + time), and jittered proportional upload retry, for fleet-scale (5–10k machine) deployments.
- [The link monitor in xtcp2](design-linkmonitor-in-xtcp2.md) — go-link-monitor's features inside xtcp2, on by default: the persisted expected up-link count in `/var/lib/xtcp2`, the detail paths on the Prometheus listener, the lifecycle under xtcp2's context, SIGUSR1/reload, and the degrade-not-exit failure mode; progress in its [status doc](status-linkmonitor-in-xtcp2.md).
- [rocm-ernic NICs in the VMs](design-rocm-ernic-nics.md) — plan: pin the emulated ionic NIC to upstream rocm-ernic by rev and narHash, one data-driven nix layer for ernic NICs, and VMs with virtio, e1000e and ionic NICs together (the golden uplinks first).
- [rocm-ernic verification, round 2](design-rocm-ernic-tests.md) — plan: the emulator's fault counts as an exact witness for guest counters and xtcp2's TCP segment counters, the egress-by-metric fix, the two capture flakes, and the uplink corner cases.
- [Summary metrics](design-summary-metrics.md) — proposed 15-series `/metrics` (a self-computed `xtcp2_healthy` gauge plus throughput, delivery, error and resource counters, destination-generic) with full detail moved to `/metrics-all`, plus follow-ups found reviewing the fleet dashboard.
- [Namespace discovery & reconciliation](design-namespace-discovery-and-reconcile.md) — design history and discovery analysis; the [namespace guide](network-namespaces.md) describes current combined `/proc`/bind-mount discovery and pre-poll/background reconciliation.
- [Investigations](investigations/) — write-ups of production problems with evidence, hypotheses and reproduction plans; currently [records dropped after the poll-end flush](investigations/envelope-post-flush-drop.md) (~19% of prod records).
- [Socket analysis](socket-analysis.md) — finding RTT bands and other socket groupings by clustering (data-team methodology).
- [Netlink documentation](netlink/) — the whole netlink cluster: the [production read path](netlink/collection.md), the [coverage audit](netlink/parsing-comparison.md) against `vishvananda/netlink`, the [expansion roadmap](netlink/coverage-expansion.md) (read-only constraint, target subpackage layout, generalising the `nlmon` capture harness to every protocol family, the multicast listener), and its [status tracker](netlink/coverage-status.md).
- [One inet_diag dump for every namespace](kernel/inet-diag-all-netns.md) — why per-namespace dumps each walk the host's whole TCP table, and where an all-namespace dump would go in the kernel.
- [How xtcp2 collects TCP sockets from every namespace today](kernel/netns-collection-today.md) — the ten steps of userspace discovery, `setns()` and per-namespace dumps that the all-namespace dump would replace, and the eight ways a userspace copy of the kernel's namespace set goes wrong.
- [The first IPv6 neighbor solicitation after veth link-up](kernel/veth-linkup-nd-loss.md) — why about one fresh veth pair in eight stalls its first IPv6 packet for 1 s, two workarounds, and an upstream idea.
- [Non-blocking netlink](netlink/nonblocking.md) — replacing the blocking `recvmsg` read path, and why it bounds OS-thread scaling.
- [macOS TCP collection (`xtcp2-mac`)](design-macos-tcp-collection.md) — design: a small Darwin binary that reads every TCP socket from `net.inet.tcp.pcblist_n`, maps the BSD fields onto `XtcpFlatRecord` (field-by-field mapping table, units and state conversions, what stays zero), and ships it down the same Envelope/ClickHouse path so a Mac can be compared with a Linux host in one table.
- [Installing the macOS collector (`xtcp2-macd`)](macos-install.md) — the privileged reader that hands `net.inet.tcp.pcblist_n` to the unprivileged collector: the nix-darwin module, the bare launchd job, the `.pkg` installer and the Homebrew formula, who may fetch, and the failure table.
- [Windows TCP collection (`xtcp2-win`)](design-windows-tcp-collection.md) — proposed design: the IP Helper TCP table read unprivileged for endpoints, state and owning PID, extended statistics (EStats) read elevated for RTT, congestion window and counters, the mapping onto `XtcpFlatRecord`, and thirteen checks to run on the first Windows machine; nothing implemented yet.
- [Plan: Windows TCP collection](plan-windows-tcp-collection.md) — three pull requests that can be done now (process fields, the Windows table, Windows rows), then five extra capabilities with the trigger for each.
- [Progress: Windows TCP collection](progress-windows-tcp-collection.md) — the state of each pull request, the thirteen Windows checks, the ten Linux scan performance budgets, findings and decisions.
- [Process identity in the record](design-process-fields.md) — proposed `proc_pid`, `proc_name` and `proc_start_time_ns` fields with one meaning on Linux, macOS and Windows, delivered in stages: what is free first, the Linux scan second, macOS names third.
- [Design: the Linux process scan](design-linux-proc-scan.md) — the background walk of `/proc/<pid>/fd` that finds the process for each socket: how its cost is bounded, its ten performance budgets and how they are tested, and its table-driven tests.
- [Build flavors](build-flavors.md) — the build-variant × destination-flavor matrix.
- [Integration testing](integration-testing.md) — the QEMU microVM test harness.
- [Stability & soak testing](stability-testing.md) — the soak/perf testing campaign: methods, bugs found & fixed, the OS-thread scaling model, soak results, and operator guidance (`-netlinkers` / `-maxThreads`).
- [Static analysis](static-analysis.md) — every outstanding linter finding with a diagnosis and a fix per class, what counts as a fix versus a suppression, and how to tell a regression from inherited debt when every tier is red at baseline.
- [Quality report](quality-report.md) — auto-generated linter/coverage status.
- [protobufList migration](protobuflist-migration.md) — deep dive on the batch wire format.

## Operations

See [operations](operations.md) for running the end-to-end ClickHouse / Redpanda pipeline with docker-compose and for querying the resulting data.
