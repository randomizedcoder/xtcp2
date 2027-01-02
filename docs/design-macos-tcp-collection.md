# Design: macOS TCP socket collection for xtcp2 (`xtcp2-mac`)

Status: **implemented and merged.** The collector (#538), the byte-order fixes (#541, #543), the `platform` and `kernel_version` fields (#547) and the record mapping (#551) are all on `main`. `xtcp2-mac` and `xtcp2-macd` run on macOS 13 or later; `docs/macos-install.md` covers installing them. The field-by-field mapping lives in [design-macos-record-mapping.md](design-macos-record-mapping.md).

**xtcp2 only runs on Linux: it reads sockets with the `inet_diag` netlink family, and `pkg/xtcp` does not compile on anything else. This document is the design of the small command `cmd/xtcp2-mac`, which runs on an Apple Mac, reads every TCP socket the kernel has from one `sysctl` (`net.inet.tcp.pcblist_n`), turns each into the same `XtcpFlatRecord` the Linux daemon produces, and ships it through the same `Envelope`/ProtobufList path to ClickHouse — so Mac and Linux rows land in one table and can be compared with one query. The BSD TCP stack does not expose most of what `struct tcp_info` carries, so the record is mostly zeros; the centerpiece of this document is the field-by-field mapping table that says, for every `XtcpFlatRecord` field, which BSD field fills it, how it is converted, and how good the approximation is. It is the Go counterpart of the Rust [bsd-xtcp](https://github.com/randomizedcoder/bsd-xtcp) reader (`tcpstats-reader`), which proved the data source works but writes its own 78-field schema; here the schema is xtcp2's, so nothing downstream changes.**

## Table of contents

- [Background](#background)
- [Goals and non-goals](#goals-and-non-goals)
- [Design](#design)
  - [The data source: `net.inet.tcp.pcblist_n`](#the-data-source-netinettcppcblist_n)
  - [Architecture](#architecture)
  - [The mapping table](#the-mapping-table)
  - [Conversions](#conversions)
  - [Pseudo code](#pseudo-code)
  - [New and extended libraries](#new-and-extended-libraries)
  - [Streaming to ClickHouse](#streaming-to-clickhouse)
  - [Linux side of the comparison](#linux-side-of-the-comparison)
  - [Build and cross-compilation](#build-and-cross-compilation)
- [Running on the Mac](#running-on-the-mac)
- [Privilege separation: `xtcp2-macd` and `xtcp2-mac`](#privilege-separation-xtcp2-macd-and-xtcp2-mac)
- [Comparing a Mac with a Linux host](#comparing-a-mac-with-a-linux-host)
- [Implementation plan (PR breakdown)](#implementation-plan-pr-breakdown)
- [Testing strategy](#testing-strategy)
- [Rejected alternatives](#rejected-alternatives)
- [Verification checklist and open questions](#verification-checklist-and-open-questions)
- [See also](#see-also)

## Background

`xtcp2` opens a netlink socket in every network namespace and dumps `inet_diag`; each reply becomes one `XtcpFlatRecord` (`cmd/xtcp2/xtcp_flat_record.proto`): daemon metadata (1–299), daemon-computed enrichment (300–399), and the raw kernel payload (1000+) — `inet_diag_msg`, the ~75 members of `struct tcp_info`, the memory accounting, the congestion-control name. Rows are appended to an `Envelope`, marshaled as length-delimited ProtobufList and delivered to a destination; in production that is Kafka, and ClickHouse's Kafka table + materialized views route rows by `schema_version` into `xtcp.xtcp_flat_records_v2` ([protobuf formats](protobuf-formats.md), [record versioning](record-versioning.md)).

macOS has no `inet_diag` and no `ss`. Its kernel, XNU, is BSD: the same `struct tcpcb`/`struct inpcb` lineage as FreeBSD, and the same bulk-export sysctl that BSD `netstat` uses. Apple's `netstat -an` is built on `net.inet.tcp.pcblist_n`, which returns every TCP protocol control block on the host in one call, as a stream of fixed-size, pointer-free PCB items (616 bytes each on arm64: `xinpcb_n`, `xsocket_n`, two `xsockbuf_n`, `xsockstat_n`, `xtcpcb_n` in 8-byte-rounded slots), each record tagged with its length and kind. It carries the TCP state, sequence numbers, congestion window, ssthresh, send/receive windows and window scale, smoothed RTT and its variance, RTO, MSS, the active timer, the socket's buffers, the owning UID and PID — and it needs no kernel extension. On macOS 27 it does need root: the kernel lists nothing for an unprivileged caller (see *Privilege* below). The Rust `tcpstats-reader` reads it today and was run on a macOS 11 host (its `docs/status/macos.md`).

What the BSD stack does **not** export in that sysctl: per-socket retransmitted byte counts, TCP segment counts, minimum measured RTT, SACK/DSACK state, pacing and delivery rates, busy/rwnd/sndbuf-limited time, the congestion-control algorithm name, and anything cgroup- or namespace-related. Those fields ship as zero, exactly as the Accurate-ECN trailer ships as zero on a pre-7.0 Linux kernel, and consumers disambiguate with the new `platform` field.

## Goals and non-goals

**Goals**

- One record type: the Mac emits `XtcpFlatRecord` at the current epoch (`schema_version = 2`). No new schema, no new table family; Mac rows and Linux rows sit in `xtcp.xtcp_flat_records_v2`.
- Best-effort field parity: every field with a BSD source is filled with a documented conversion; every field without one is zero, with the gap listed here.
- Same delivery path: `-dest`, `-marshal`, `-frequency`, `-location`, `-label`, `-tag` behave as in `xtcp2`, so operators and docs transfer; the ProtobufList `Envelope` is byte-compatible with what ClickHouse reads today.
- Testable on Linux: the parser and the mapping are pure functions with captured fixtures, tested in the normal CI; only the `sysctl` call is Darwin-only.
- Small command: `cmd/xtcp2-mac` is flags, signals, logging and version. Everything else lives in libraries.
- Cross-compiles from the Linux dev shell, like every other binary in the flake.

**Non-goals**

- Network namespaces, containers, cgroups, uplink NIC/LLDP enrichment, the link monitor and the treatment controller. macOS has none of the first four and the controller is Linux-only; the fields stay empty.
- Parity with `getsockopt(TCP_CONNECTION_INFO)` data (byte/packet counters). That call needs the socket's file descriptor in the collector's process, so a system-wide collector cannot use it; see [Rejected alternatives](#rejected-alternatives).
- FreeBSD support. The library is split so a `freebsd` backend can join later (`net.inet.tcp.pcblist`, a different wire format), but nothing here builds it.
- Prometheus, gRPC, `ConfigService`, SIGHUP reconfiguration, `setns` — none apply to a single-namespace host with one sysctl.

## Design

### The data source: `net.inet.tcp.pcblist_n`

`sysctl` on that name returns one buffer:

```
┌──────────────────────────┐
│ struct xinpgen (header) │ xig_len, xig_count, xig_gen, xig_sogen
├──────────────────────────┤
│ xinpcb_n     (XSO_INPCB,  0x10) ─┐
│ xsocket_n    (XSO_SOCKET, 0x01)  │
│ xsockbuf_n   (XSO_RCVBUF, 0x02)  ├── one PCB item, 616 bytes: one inpcb
│ xsockbuf_n   (XSO_SNDBUF, 0x04)  │
│ xsockstat_n  (XSO_STATS,  0x08)  │
│ xtcpcb_n     (XSO_TCPCB,  0x20) ─┘
├──────────────────────────┤
│ …                        │
├──────────────────────────┤
│ struct xinpgen (trailer) │ same xig_gen; xig_sogen equal or higher
└──────────────────────────┘
```

Every record starts with `struct xgen_n { u_int32_t xgn_len; u_int32_t xgn_kind; }`; `xgn_len` includes the 8-byte header, and records are padded to 8 bytes (`ROUNDUP64`). The `_n` structs are the pointer-free export variants (`u_int64_t` for kernel pointers, fixed-width scalars everywhere), so their layout is the same on Apple Silicon and Intel. The slots are in the order `get_pcblist_n` fills them, each starting at an 8-byte boundary.

**What the header and trailer say** (`bsd/netinet/in_pcblist.c`, `get_pcblist_n`, XNU 12377). The kernel takes `ipi_lock` exclusively for the whole walk, so nothing is created or destroyed mid-read and `xig_gen` is the same in the header and the trailer; a difference would mean a kernel that does not lock this way, and the read is retried and then failed, never decoded. `xig_sogen` is different: it is `so_gencnt`, bumped for **every socket created on the system** — a unix socket for an XPC call, a UDP socket for a DNS lookup — and not under that lock, so it is often a little higher in the trailer. It says nothing about the TCP list; the decoder lets it rise and rejects only a fall, which a monotonic counter cannot do.

`xig_count` is `ipi_count`, every PCB on the list, **including closed ones**: a PCB stays there, marked `INPCB_STATE_DEAD`, until the reaper frees it (`in_pcb.c`, `in_pcbdetach`). The body skips those, and sockets whose TCP state is not attached yet, so the body can hold fewer items than announced and that is not a socket missed: `82 sockets (86 announced, 4 closed or not yet attached)`. More items than announced is impossible under the lock and is rejected (`ErrMoreItems`).

What each struct contributes:

| Struct | Fields used | Goes to |
|---|---|---|
| `xsocket_n` | `xso_so` (socket address), `xso_state`, `xso_priority`, `so_uid` | cookie, shutdown state, class id, uid |
| `xsockbuf_n` ×2 | `sb_cc`, `sb_hiwat`, `sb_mbcnt` | rqueue/wqueue, skmeminfo, rcv_ssthresh |
| `xsockstat_n` | `SO_STATS_DATA` byte counts | received, acknowledged and sent bytes |
| `xinpcb_n` | `inp_vflag`, `inp_lport`, `inp_fport`, the `inp_dependladdr`/`inp_dependfaddr` address union (`union in_dependaddr`), `inp_gencnt` | family, ports, addresses |
| `xtcpcb_n` | `t_state`, `t_timer[]`, `t_rxtshift`, `t_rxtcur`, `t_dupacks`, `t_maxseg`, `t_flags`, `t_snd_wnd`, `t_rcv_wnd`, `t_snd_cwnd`, `t_snd_ssthresh`, `t_srtt`, `t_rttvar`, `t_rttmin`, `snd_una`, `snd_nxt`, `snd_max`, `snd_scale`, `rcv_scale` | state, timer, `tcp_info` |

Three scalars come from other sysctls: `kern.clockrate` (`hz`, kept as information: the TCP durations are in milliseconds), `kern.osrelease` (the XNU version, e.g. `23.6.0`) and `kern.bootsessionuuid`.

**Struct layout is pinned, not guessed.** The Rust reader holds hand-derived offsets that its own header says "must be validated on a real macOS host", and its one recorded run reported every socket as `CLOSED`, which is what a wrong `t_state` offset looks like. Here the layout is derived once per SDK and then locked:

- `pkg/bsdtcp/darwin/layout.go` mirrors the five structs from the SDK headers (`<sys/socketvar.h>`, `<netinet/in_pcb.h>`, `<netinet/tcp_var.h>`) as Go structs with explicit `_pad` fields, and decodes with `encoding/binary` at `unsafe.Offsetof` offsets — no pointer casts, no alignment assumption on the `[]byte` — the same convention `pkg/xtcpnl` uses for the Linux structs.
- `pkg/bsdtcp/darwin/layout.c` is a 30-line program that prints `sizeof` and `offsetof` for every field from the SDK headers. Run once on a Mac (`cc -o /tmp/layout layout.c && /tmp/layout > layout_expected.txt`), its output is committed and `TestLayout` asserts the Go mirror against it.
- At run time every record's `xgn_len` is checked against `8 + sizeof(struct)`. A new macOS release that grows a struct fails loudly ("`xtcpcb_n`: expected 8+NNN bytes, kernel sent MMM — layout changed") instead of decoding shifted bytes, which is what a silent offset scheme does.

### Architecture

```
   macOS host                                                    Linux (CI, replay, shipping)
 ────────────────────────────────────────────────            ────────────────────────────────────────────
 cmd/xtcp2-mac
   flags · signals · log · ldflags version

 pkg/bsdtcp (platform-neutral)                                  pkg/bsdtcp
   Poller ──► Source.Collect() ──► []Socket ──► map.ToFlatRecord   replay.fileSource ◄── testdata/<os>-<arch>/*.bin
                │                     (the mapping table)           (any OS)             fixture + sidecar
                │                          │
 pkg/bsdtcp/darwin                           ▼
   sysctlSource (//go:build darwin)        Batcher ──► recordfmt.AppendEnvelopeProtobufList
     sysctl net.inet.tcp.pcblist_n
     sysctl kern.clockrate / osrelease /       │
           bootsessionuuid                     ▼
   ParsePcbListN(buf, hz) ──► []Socket   pkg/destship ──► ClickHouse HTTP · Kafka · tcp · udp · unix · file · stdout
     (pure; tested on Linux)               (extracted from pkg/xtcp, Phase 2)
```

```
cmd/xtcp2-mac/          flags, signals, logging, ldflags version                  (~250 lines)
pkg/bsdtcp/             platform-neutral core
    socket.go           Socket: one socket, normalized units (µs, bytes, Linux enum values)
    map.go              Socket → *xtcp_flat_record.XtcpFlatRecord  — the mapping table, in code
    tables.go           BSD→Linux state/timer/flag tables and the unit conversions
    source.go           Source interface, Poller, generation validation, hz and boot-id reads
    batch.go            Envelope batching (poll end / rows cap / bytes cap) + flush
    replay.go           fileSource: a captured fixture as a Source, on any OS
    testdata/<os>-<arch>/  pcblist_n blob + sidecar JSON (hz, osrelease, product version, arch, time)
    darwin/
        layout.go       Go mirror of xinpgen, xsocket_n, xsockbuf_n, xsockstat_n, xinpcb_n, xtcpcb_n
        layout.c        prints sizeof/offsetof from the SDK headers (run on the Mac, output committed)
        parse.go        Parse(buf []byte) (Snapshot, error)   — pure, tested on Linux
        sysctl.go       unix.SysctlRaw(...) for the four names                    — //go:build darwin
pkg/destship/           destination core extracted from pkg/xtcp (stdlib sinks first, kafka next)
pkg/recordfmt/          existing; also becomes the home of XtcpFlatRecordSchemaVersion
pkg/xtcp/               destinations become adapters over pkg/destship; stamps platform/kernel_version
```

The `Source` abstraction is what keeps the command small and the parser testable:

```go
// Source is one collection pass. darwin.sysctlSource reads the kernel; replay.fileSource
// reads a fixture; both return normalized Sockets and the same Meta.
type Source interface {
    Collect(ctx context.Context) (Snapshot, error)
}

type Snapshot struct {
    At      time.Time // poll start — timestamp_ns on every row
    Gen     uint64    // xinpgen xig_gen of a consistent read
    Count   uint32    // xinpgen xig_count: announced, ≥ len(Sockets)
    Sockets []Socket
}

type Meta struct { // constant for the life of the process; stamped on every row
    Hostname, Location, Label, Tag, DaemonVersion string
    Platform, KernelVersion, BootID                string
}
```

### The mapping table

The mapping is [design-macos-record-mapping.md](design-macos-record-mapping.md), which is what `pkg/bsdtcp/map.go` and `tables.go` implement. Of the 122 payload fields, 21 are exact, 16 are derived, 5 need unit conversion, 1 is a candidate and 79 stay zero. The following rules apply.

- **Family and addresses (1001, 1007, 1008)** use the socket family. A socketless TIME_WAIT PCB with family zero uses `inp_vflag`. A socket accepted from a dual-stack listener by an IPv4 peer is an `AF_INET6` socket with an IPv4-only PCB, and it is reported as Linux reports it: family 10 with a `::ffff:` address.
- **`inet_diag_msg_timer` (1003)** counts the keep timer only when `SO_KEEPALIVE` is set, because XNU arms it on every established socket and Linux does not. **`inet_diag_msg_retrans` (1004)** is `t_rxtshift` only while the retransmit timer is armed.
- **`inet_diag_msg_expires` (1013)** is the deadline against `tcp_now`, read as `CLOCK_UPTIME_RAW` right after the reply arrives.
- **`tcp_info_snd_ssthresh` (1232)** is in bytes and is divided by the MSS; XNU's "not reduced yet" value is reported as unlimited, as Linux reports it.
- **`tcp_info_rcv_ssthresh` (1229)** is zero: `sb_hiwat` is a fixed buffer limit, not a threshold that grows with the connection.
- **`tcp_info_ca_state` (1202)** comes from `t_rxtshift` and `t_dupacks`.
- **Byte counters (1241, 1242, 1255)** use only slot 0 of `xsockstat_n`. Segment counts (1243, 1244) and minimum RTT (1246) stay zero because the socket operation counters and RTO floor measure different quantities.
- **Listener queues (1014, 1015)** hold the completed connection count and backlog limit.
- **`sk_mem_info_*` (1501–1506)** come from the socket buffers' mbuf byte counts, limits and queues.
- **`inet_diag_tclass` (1402)** is bits 20–27 of `inp_flow`, which is in network byte order.
- **`inet_diag_class_id` (2001)** is zero: `xsocket_n` has no priority to read.

Every duration in `xtcpcb_n` is an integer number of milliseconds (`TCP_RETRANSHZ` = 1000), so nothing in the mapping depends on `kern.clockrate.hz`. The `hz` read stays in the JSONL host block as information only. This XNU has `tcp_pacing.c`, but `xtcpcb_n` does not export pacing, so the pacing and rate fields stay zero.
### Pseudo code

```go
// cmd/xtcp2-mac — run
src := newLiveSource()                          // darwin: the sysctl; -daemon: xtcp2-macd; -replay: a file, on any OS
sidecar := bsdtcp.ReadCaptureMeta(flags.Replay) // beside a replay; nil leaves inet_diag_msg_expires 0
mapper := &bsdtcp.Mapper{Meta: meta, RawCookie: flags.Cookie == "raw"}
writer := newRecordWriter(flags.Marshal)        // jsonl, csv or protobuflist; -marshal socket is the field dump
if flags.Replay != "" { flags.Count = 1 }
for poll := 1; flags.Count == 0 || poll <= flags.Count; poll++ {
    raw, readAt, host := readStable(src)        // re-read while the header and trailer generations disagree
    uptime := host.UptimeMS                     // CLOCK_UPTIME_RAW in ms, read by the source after the bytes arrived
    snap := bsdtcp.Parse(raw)                   // the layout check: a record of the wrong length fails by name
    for i := range snap.Sockets {
        row := mapper.Map(&snap.Sockets[i], readAt, uint64(i+1), uptime)
        // no TCP control block: no row, pcblist_no_tcb; a state with no Linux value: TCP_CLOSE, state_unknown
    }
    writer.write(splitEnvelopes(rows))          // one Envelope per poll, split at the daemon's row and byte caps
}

// pkg/bsdtcp — Mapper.Map
if s.TCP == nil { return ErrNoTCB }
family, src, dst := addresses(s)                // AF_INET: 4 bytes then zeros; AF_INET6: 16 bytes, ::ffff: kept
state := linuxState(s.TCP.State)                // TCPS_* to TCP_*
timer, slot := diagTimer(s.TCP.Timer, s.SoOptions) // rexmt 1, persist 4, keep 2 with SO_KEEPALIVE, 2msl 3
expires := idleMS(s.TCP.Timer[slot], tcpNow)    // against tcp_now
if state == TCP_TIME_WAIT { return the inet_diag_msg fields and the cookie alone }
inflight := s.TCP.SndNxt - s.TCP.SndUna         // 32-bit wrap-safe
// the tcp_info, memory, tos/tclass and shutdown rows of the mapping, in segments where Linux reports segments
```

`-capture` writes the raw reply and, beside it, `<capture>.meta.json` with `read_time_ns`, `uptime_ms`, `hostname`, `kernel_version`, `os_version` and `boot_session`. `-replay` emits one poll, reading the sidecar when present and logging once when it is missing. A missing or zero `read_time_ns` uses replay time. The collector uses `uptime_ms` independently to date timers. A capture is the kernel's raw reply and holds the host's addresses, so captures stay out of the repository unless sanitized.
### New and extended libraries

**New**

| Package | Role |
|---|---|
| `pkg/bsdtcp` | the platform-neutral core: `Socket`, the mapping table, the conversions, `Poller`, `Batcher`, `Source`, `replay`. Pure Go; every line tested on Linux. |
| `pkg/bsdtcp/darwin` | the XNU struct mirror, `ParsePcbListN` (pure) and the four `sysctl` reads (`//go:build darwin`). |
| `pkg/destship` | the destination core extracted from `pkg/xtcp` so it no longer needs `*XTCP` (see below). Phase 2. |
| `cmd/xtcp2-mac` | the command. |

**Extended**

| Package | Change | Why |
|---|---|---|
| `pkg/recordfmt` | becomes the home of `XtcpFlatRecordSchemaVersion`; `pkg/xtcp` keeps an alias. | The constant is in `pkg/xtcp`, which does not compile on Darwin. `recordfmt` is already the darwin-clean record package. |
| `pkg/recordfmt` | `AppendEnvelopeProtobufList` and the text marshallers are reused unchanged. | Already darwin-clean (`GOOS=darwin go build ./pkg/recordfmt` passes today). |
| `pkg/destship` ← `pkg/xtcp/destinations_{stdout,file,http,tcp,udp,unix}.go` | the sinks take an `Options` struct and a `Metrics` interface instead of `*XTCP`; `pkg/xtcp` registers adapters, so `xtcp2` behavior and metrics labels do not change. | One implementation of each sink for both collectors; the Kafka sink moves the same way in Phase 2, so the Mac tool produces to the same `xtcp` topic with the same client, rather than a second franz-go client. |
| `pkg/xtcp/deserialize.go` | stamps `platform = "linux"` and `kernel_version = uname -r` on every row. | The comparison needs the discriminator on both sides; and `kernel_version` is what the Accurate-ECN trailer note already asks consumers to know. |
| `cmd/xtcp2/xtcp_flat_record.proto` | adds `string platform = 3` and `string kernel_version = 4`. | Free slots in the metadata block; per the header policy this is **not** an epoch bump. |
| `build/containers/clickhouse` | a migration in the style of `sql/migrations/accecn-columns.sql` adds the two columns to the Kafka table, each `_vN` table and the Merge view; `format_schemas/xtcp_flat_record.proto` is regenerated; a `xtcp_xtcp_flat_records_http.sql` staging table (Null engine) + MV gives the HTTP path its `timestamp_ns Int64` → `DateTime64` hop. | Name-mapped consumers; the Kafka-table column set must match the proto for ProtobufList. |
| `nix/binaries.nix`, `nix/lib/mkGoBinary.nix` | `xtcp2-mac` in `binaryNames`; a `goos`/`goarch` parameter that sets `GOOS`/`GOARCH` and `CGO_ENABLED=0` for cross builds. | `nix build .#xtcp2-mac-aarch64-darwin` and `.#xtcp2-mac-x86_64-darwin`. |
| `docs/README.md` | links this document. | |

### Streaming to ClickHouse

Three routes, in order of when they arrive:

1. **Phase 1 — file and stdout.** `-dest file:poll.pb` writes one ProtobufList `Envelope` per flush; `-dest stdout -marshal jsonl` prints rows for a first look. A `.pb` file is shipped by hand (`scp`) and re-shipped from Linux with `xtcp2-mac -replay poll.pb -dest …` (the Linux build of the same binary), or inserted directly:
   ```sh
   clickhouse-client --format_schema='xtcp_flat_record.proto:XtcpFlatRecord' \
       --query="INSERT INTO xtcp.xtcp_flat_records_http FORMAT ProtobufList" < poll.pb
   ```
2. **Phase 2 — HTTP direct.** `-dest 'http://ch:8123/?query=INSERT%20INTO%20xtcp.xtcp_flat_records_http%20FORMAT%20ProtobufList&format_schema=xtcp_flat_record.proto:XtcpFlatRecord&user=…&password=…'`. The same `http:` sink xtcp2 has, one POST per flush. The staging table exists because the MergeTree tables hold `timestamp_ns` as `DateTime64(9)`, which would read the protobuf int64 as seconds; the staging table keeps it `Int64` and its MV converts with `fromUnixTimestamp64Nano`, exactly like the Kafka MV.
3. **Phase 2 — Kafka.** `-dest kafka:broker:9092` with topic `xtcp` (the franz-go sink after it moves to `pkg/destship`). Mac rows take the identical path as Linux rows — Kafka table, per-epoch MVs, `_v2` — with nothing else to deploy. This is the target route for a fleet of Macs.

Envelope sizing mirrors xtcp2: flush at poll end, or at 10 000 rows / 768 KiB, whichever comes first. A Mac with a few hundred sockets produces one small envelope per poll.

### Linux side of the comparison

Nothing in the Linux daemon's collection changes. Two metadata fields are added (`platform`, `kernel_version`) and stamped in `Deserialize`; the ClickHouse migration adds the columns. Once that is deployed, `SELECT … GROUP BY platform` is the whole comparison. The Linux daemon does not stamp `host_boot_id` today (only the S3/Parquet schema carries it through); stamping it from `/proc/sys/kernel/random/boot_id` is a one-line follow-up, not needed for the comparison.

### Build and cross-compilation

Go needs no SDK for Darwin: `CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build ./cmd/xtcp2-mac` cross-compiles from the dev shell, and the darwin/arm64 linker ad-hoc signs the binary, so a `scp`'d copy runs without Gatekeeper (a file copied by `scp` carries no quarantine attribute). `mkGoBinary` gains a `goos`/`goarch` parameter (defaulting to native) that exports those variables and skips the test phase; `nix build .#xtcp2-mac-aarch64-darwin` produces `result/bin/xtcp2-mac`. Nothing else in the flake changes: the native Linux build of the same package is what CI tests and what `-replay` uses.

## Running on the Mac

```sh
# on the Linux dev host
nix build .#xtcp2-mac-aarch64-darwin          # or .#xtcp2-mac-x86_64-darwin
scp result/bin/xtcp2-mac user@mac:~/

# on the Mac — sudo, no kernel extension, SIP stays on
sudo ./xtcp2-mac -count 1 -capture pcblist_n.bin               # also keep the raw reply
sudo ./xtcp2-mac -count 1 -marshal summary | head               # netstat-shaped table
netstat -anv -p tcp | head                                       # the independent check (also needs sudo now)

# or, on a Mac with nix, from the rsynced checkout
git add -N pkg/bsdtcp cmd/xtcp2-mac nix/darwin.nix            # flakes see tracked files only
nix build .#xtcp2-mac && sudo ./result/bin/xtcp2-mac -count 1 -marshal summary
nix flake check                                                  # unit tests, C-vs-Go layout oracle, -help

# keep it running and ship
./xtcp2-mac -frequency 1s -location lab -tag mac-vs-linux \
    -dest 'http://ch:8123/?query=INSERT%20INTO%20xtcp.xtcp_flat_records_http%20FORMAT%20ProtobufList&format_schema=xtcp_flat_record.proto:XtcpFlatRecord&user=…&password=…'

# record a fixture for the test suite (raw sysctl blob + sidecar), then commit it
./xtcp2-mac -count 1 -capture macos-$(uname -r)-$(uname -m).bin
ls macos-*.bin macos-*.meta.json                  # the sidecar dates the timer deadlines
```

What to check on the first run, in order:

1. **The count.** `-count 1` logs `sockets=N gen=G`; `netstat -an -p tcp | grep -c tcp` should be within a few (TIME_WAIT churn).
2. **The addresses and ports.** Compare a known connection (`curl` something in another terminal) with `netstat -an | grep <port>`.
3. **The state names.** `csv` prints state names; an `ESTABLISHED` curl must read `ESTABLISHED`, a listening sshd `LISTEN`. Every socket reading `CLOSED` is the wrong-`t_state` symptom.
4. **The units.** With a `ping` to the same peer as the yardstick: `tcp_info_rtt` should be the ping RTT within a factor of about two, and a fresh connection's `tcp_info_snd_cwnd` should be a small integer (the initial window in segments), not a large byte count. Either being off by exactly 10× or 1000× is the `hz` question in the checklist.
5. **The mapped-address corner case.** A dual-stack listener bound to `::` accepting an IPv4 client produces `family=10` with a `::ffff:` address, as it does on Linux: the family comes from the socket, which stays `AF_INET6`, and only the PCB is IPv4.

Privilege (verified on macOS 27.3.1, 2026-12-29): the `sysctl` call itself succeeds for every user, but for an unprivileged caller the kernel returns only the 24-byte `xinpgen` header and trailer — no records — while still reporting the true PCB count in `xig_count` (91 at the time of the check; `netstat -an` prints no TCP sockets for that user either, and `lsof -iTCP` only sees the user's own sockets through per-process fd inspection). `xtcp2-mac`, reading the kernel itself as a caller that is not root, treats the empty list as the privilege refusal it is and exits with code 3 rather than reporting an empty host. The inference is made only there: a root caller can legitimately get an empty body with a non-zero `xig_count` (every PCB closed and awaiting the reaper), which is zero sockets and is reported as such, and through `-daemon` the daemon's status says whether it is root (see *Privilege separation*). A launchd daemon running as root is the deployment answer; a privileged helper (`SMJobBless`) is not needed for a root-owned collector. Kernel socket addresses (`xso_so`) are therefore only ever read by root. They leave the host in `inet_diag_msg_socket_cookie` as on Linux; they are what `lsof` uses to join `proc_pidinfo` to the same sysctl, so they are not a new disclosure, and a hashed cookie (`-cookie hash`, FNV-1a with a per-boot salt) is listed as an option in the open questions.

## Privilege separation: `xtcp2-macd` and `xtcp2-mac`

On Linux, xtcp2 is one process whose privilege is scoped rather than separated:
`pkg/xtcp/init_capabilities.go` checks `CAP_NET_ADMIN` and `CAP_SYS_ADMIN` at
startup and the daemon runs without the rest of root's powers. macOS has no
capabilities, and on macOS 27 only one read needs root: `net.inet.tcp.pcblist_n`.
Everything else `xtcp2-mac` touches — `kern.clockrate`, the hostname, the kernel
and OS versions — is readable by any user (verified on macOS 27.3.1). So the
privileged half becomes a daemon of its own, and the collector stays a normal
user process. The pattern is the one `go-link-monitor daemon` and `ctl` already
use in this repository: a unix socket, peer credentials, and an audit line per
request.

```
root — launchd: com.randomizedcoder.xtcp2-macd          user — xtcp2-mac -daemon /var/run/xtcp2-macd.sock
┌────────────────────────────────────────┐            ┌──────────────────────────────────────────────┐
│ cmd/xtcp2-macd                          │            │ cmd/xtcp2-mac                                │
│  accept                                 │  connect   │   fetch a frame  ──► bsdtcp.Parse           │
│  getpeereid → allowed? ── no → close     │◄──────────►│   kern.clockrate, hostname, osversion       │
│  sysctl net.inet.tcp.pcblist_n          │  reply     │   map ──► recordfmt ──► destship             │
│  frame(read time, raw bytes) ───────────┼───────────►│                                              │
│  log uid, pid, bytes                    │            │                                              │
│                                         │            │                                              │
│  no parser · no config · no network     │            │                                              │
│  no files · no flags but the socket     │            │                                              │
└────────────────────────────────────────┘            └──────────────────────────────────────────────┘
          /var/run/xtcp2-macd.sock  root:admin  0660
```

**What crosses the socket.** One request byte (the protocol version, 1), then one
reply: a fixed header and the raw `pcblist_n` bytes, exactly what `-capture`
writes and `-replay` reads. The daemon therefore needs no parser, and the
client parses with the code the fixtures already test on both OSes.

```
reply := magic "XTMD" · version u32 · status u32 · readTimeNano i64 · length u32 · payload[length]
         status 0: payload is the raw reply. status ≠ 0: length is 0 and the
         status names the failure (EPERM from the sysctl, EMFILE, …).
```

The header and trailer are checked by the client, not the daemon: a PCB
generation that moved (it cannot on this kernel; see *The data source*) is
retried by fetching again, up to three times, and then failed. The daemon
stays a byte source.

**A daemon that is not root** (a Homebrew service started without `sudo`, a
manual run) does not pass on the empty list the kernel gives it. It answers
every fetch with status `Unprivileged` and a message, and `xtcp2-mac`
prints that: an empty host is never left for the client to infer from bytes.
The inference that "announced, none listed" means a refusal is made in one
place only, a live read by a caller that is not root.

**Who may connect.** The socket is `root:admin` mode `0660`, so the kernel
already turns away everyone else at `connect`. The daemon then checks the
caller's identity itself from the connection: `getsockopt(LOCAL_PEERCRED)`
returns the peer's uid and every group it belongs to, as they were when it
connected, and `LOCAL_PEERPID` its pid — no name lookup, no cgo. Allowed:
uid 0, a uid listed with `-allow-uid`, or a member of a group listed with
`-allow-group` (default `admin`). The second check is what remains if
something widens the file mode, and it gives the audit log a uid and pid for
every fetch. `admin` is the default because those accounts can already
`sudo`; a dedicated service account is the hardening step for a fleet.

**The daemon's whole surface.** Listen, accept, check the peer, read one sysctl,
write one frame, close. No configuration files, no network, no parser, no
writing to disk. It needs root for exactly one call, and it never passes it on.
`pkg/bsdtcp/daemon` holds the server and client code with the sysctl read
injected as a function, so Linux CI tests the protocol and the access rules
against a fake source; `cmd/xtcp2-macd` is the flag parsing and wiring.

**Deployment.** A launchd system daemon, `KeepAlive` and `RunAtLoad`, logging
to `/var/log/xtcp2-macd.log`, four ways to install it
([macos-install.md](macos-install.md)): a nix-darwin module
(`darwinModules.xtcp2-macd`, `nix/darwin-module.nix`), the bare launchd job
for a Mac with Nix but not nix-darwin (`nix build .#xtcp2-macd-launchd`), a
`.pkg` for a Mac with neither (`nix build .#xtcp2-macd-pkg`, built with
`pkgbuild` in the sandbox; installs the daemon under
`/Library/PrivilegedHelperTools`, `xtcp2-mac` in `/usr/local/bin`, and starts
the job from `postinstall`), and a Homebrew formula
(`packaging/homebrew/Formula/xtcp2-macd.rb`, started with
`sudo brew services start`). Two details that each cost a round trip on the
real host: a job whose `ProgramArguments` name a `/nix/store` path must wait
for the Nix volume at boot (`/bin/wait4path /nix/store && exec …`, what
nix-darwin's `launchd.daemons.<name>.command` does), and the `.pkg`'s copy
under `/Library` needs no wait. The `.pkg` is verified in the sandbox by
listing its xar archive with `xar`, `cpio` and `xmllint` (`pkgutil` is not
permitted there).

**Verified 2026-12-30 on macOS 27.3.1.** `nix build .#xtcp2-macd-pkg`,
`sudo installer -pkg … -target /`; launchd ran the job as root once (`runs
= 1`), the socket came up `root:admin 0660`, and `xtcp2-mac -daemon
/var/run/xtcp2-macd.sock -count 1` as an ordinary user (uid 501) printed the
same table `sudo xtcp2-mac` does (82 sockets), with `fetched uid=501
pid=… bytes=50560` in `/var/log/xtcp2-macd.log`. Started without root on a
`/tmp` socket, the same binary answered `status 4` and the client said so.

Running the collector as root (`sudo xtcp2-mac`) stays: it is the shortest way
to test a build, and `-replay` and `-capture` are unchanged.

## Comparing a Mac with a Linux host

The question the comparison answers is whether two hosts, on the same network, driving the same workload, see the same TCP behavior through xtcp2's lens — and where the BSD export stops being able to say.

1. Run the same workload on both: a long transfer to the same server (an `iperf3 -t 120`, or a large HTTPS download with `curl`), started within a second of each other. Repo tools `tcp_client`/`tcp_server` give a controlled pair.
2. Run the collectors with the same settings: `xtcp2 -frequency 1s -location lab -tag mac-vs-linux -dest kafka:…` on Linux, `xtcp2-mac` with the same flags on the Mac. Both stream to the one `xtcp` topic.
3. Compare per platform:

```sql
-- what each collector saw
SELECT platform, count() AS rows, uniqExact(inet_diag_msg_socket_cookie) AS sockets,
       round(avg(tcp_info_rtt)) AS avg_rtt_us, round(quantile(0.9)(tcp_info_rtt)) AS p90_rtt_us
FROM xtcp.xtcp_flat_records
WHERE tag = 'mac-vs-linux' AND inet_diag_msg_destination_port = 5201   -- the iperf3 control port
GROUP BY platform;

-- cwnd growth and window use during the transfer, per platform, per second
SELECT platform, toStartOfSecond(timestamp_ns) AS t,
       max(tcp_info_snd_cwnd) AS cwnd_seg, max(tcp_info_snd_ssthresh) AS ssthresh,
       max(tcp_info_snd_wnd) AS snd_wnd, max(inet_diag_msg_wqueue) AS wqueue
FROM xtcp.xtcp_flat_records
WHERE tag = 'mac-vs-linux' AND inet_diag_msg_state = 1   -- ESTABLISHED
GROUP BY platform, t ORDER BY t;

-- the BSD gap, made explicit: which fields are populated per platform
SELECT platform,
       countIf(tcp_info_bytes_acked > 0) AS rows_with_bytes, countIf(tcp_info_total_retrans > 0) AS rows_with_retrans,
       countIf(tcp_info_rto > 0) AS rows_with_rto, countIf(tcp_info_snd_cwnd > 0) AS rows_with_cwnd
FROM xtcp.xtcp_flat_records WHERE tag = 'mac-vs-linux' GROUP BY platform;
```

Interpretation rules that keep the comparison honest:

- Compare like with like: filter by `inet_diag_msg_state` and the workload's port; exclude `LISTEN` and `TIME_WAIT` unless those are the subject.
- `tcp_info_rtt` on both platforms is the smoothed RTT in µs; the BSD one has a resolution of 1 ms (`TCP_RETRANSHZ` = 1000; the unit is not a `kern.clockrate.hz` tick), so sub-millisecond differences are noise on the Mac side.
- Zero on the Mac means "not exported". Never average a column across platforms without `countIf(col > 0)` beside it.
- The Mac's socket identity is `xso_so`; Linux's is `sock_gen_cookie`. Both are per-boot identities, so time-series per socket work on either, but the values are not comparable.

## Implementation plan (PR breakdown)

| PR | Scope | Done when |
|---|---|---|
| 1 | `pkg/bsdtcp` core: `Socket`, the mapping table, conversions, `Batcher`, `Poller`, `replay`; synthetic fixtures (one per record kind, both address families, the mapped corner case, every state); table-driven tests for positive, negative, boundary and corner rows per AGENTS.md. | `go test ./pkg/bsdtcp/...` green on Linux; the mapping table in this document and the test cases name the same fields. |
| 2 | `pkg/bsdtcp/darwin`: `layout.go`, `layout.c`, `parse.go`, `sysctl.go`; `cmd/xtcp2-mac` with `stdout`/`file`/`null` sinks, `-count`, `-frequency`, `-capture`, `-replay`; nix `goos`/`goarch` parameter; `nix build .#xtcp2-mac-aarch64-darwin`. **Probe slice landed 2026-12-29:** `pkg/bsdtcp` (`layout.go`, `parse.go`, `socket.go`, `clock.go`), `pkg/bsdtcp/darwin/sysctl.go` + `layout/layout.c`, `cmd/xtcp2-mac` (`-count`/`-frequency`/`-dest`/`-capture`/`-replay`/`-layout`, `-marshal jsonl\|summary`), the macOS nix slice (`nix/darwin.nix`, `aarch64-darwin` in the flake, `goos`/`goarch` in `mkGoBinary`, `xtcp2-mac-{aarch64,x86_64}-darwin` cross builds). The root capture is committed (`testdata/macos-27.3-arm64-root.bin`, 89 PCBs, addresses/PIDs/pointers rewritten to documentation ranges) and decoded by the Linux tests. | Runs on a Mac; the checks pass on the Mac (`nix flake check`: unit tests, layout oracle, `-help`); a real fixture is committed and Linux CI decodes it. |
| 2b | `pkg/bsdtcp/daemon` (server, client, peer-credential access rules; tested on Linux against a fake source), `cmd/xtcp2-macd` (`-socket`, `-allow-uid`, `-allow-group`, `-verbose`), `xtcp2-mac -daemon <path>`, the launchd plist written by Nix. **Landed 2026-12-30**, with the install paths beyond the plist: `nix/darwin-module.nix` (`darwinModules.xtcp2-macd`), `packages.xtcp2-macd-{launchd,pkg}`, the Homebrew formula, and `docs/macos-install.md`. The Linux side gained `checks.test-bsdtcp` and the `xtcp2-macd{,-aarch64-darwin,-x86_64-darwin}` builds. | Unprivileged `xtcp2-mac -daemon …` prints the same table `sudo xtcp2-mac` does; a caller outside `admin` is refused and logged; `nix flake check` on the Mac covers the protocol end to end. |
| 3 | `platform`/`kernel_version`: proto fields, `buf generate`, `recordfmt` constant move, `pkg/xtcp` stamps them, ClickHouse migration + `format_schemas` copy, `docs/record-versioning.md` note. | `nix run .#regen-protos` clean; the Kafka table accepts Linux rows with the two columns populated. |
| 4 | `pkg/destship` extraction (stdout/stderr/file/http/tcp/udp/unix/null), `pkg/xtcp` adapters, `xtcp2-mac` gains `-dest http:`/`tcp:`/…; the HTTP staging table SQL. | `pkg/xtcp` destination tests unchanged and green; a Mac posts to ClickHouse over HTTP. |
| 5 | Kafka sink into `pkg/destship`; `xtcp2-mac -dest kafka:`; the comparison run with the three queries above and a short write-up under `docs/investigations/`. | Mac rows in `xtcp.xtcp_flat_records_v2` through the production MVs. |
| 6 (optional) | `xsockstat_n` counters, TOS/TCLASS, hashed cookie, a `system_profiler` uplink enricher, a `freebsd` backend. | Each behind its own flag; zero by default. |

PR 1 has no Darwin code and no new dependencies; it can be reviewed against this document line by line.

## Testing strategy

- **Parser, on Linux.** `ParsePcbListN` is pure. Tests build buffers record by record (a `makeTagged(kind, body)` helper) and cover: empty list; one connection with every record kind; records out of order; a missing `XSO_TCPCB` (a non-TCP inpcb); unknown kinds skipped by `xgn_len`; truncated header, truncated record, `xgn_len` below 8, `xgn_len` past the buffer; padding to 8 bytes; header/trailer PCB generation; the socket generation rising in the trailer (accepted) and falling (rejected); more items than announced (rejected); fewer items than announced (accepted); each `requireLen` failure naming its struct.
- **Mapping, on Linux.** `pkg/bsdtcp/map_test.go` is table-driven: each row has a `description`, one socket, and `expected`, the map of record fields that must be set. The record's set fields are compared with that map whole, so a field that should stay zero and does not fails by name. The rows cover every XNU state, every timer slot and its precedence, the addresses of IPv4, IPv6, dual-stack and accepted sockets, the units, the segment divisions, a sequence-space wrap, the buffer floors, the counters summed over the traffic classes, the options bits, the `TIME_WAIT` row, the metadata, and the cookie. `TestMapperFixture` maps the root capture to 89 rows with the sshd and DNS listeners on 22 and 53.
- **Layout, on Linux and on the Mac.** `TestLayout` asserts `unsafe.Sizeof`/`Offsetof` of the Go mirror against the committed `layout_expected.txt`; `TestRecordLengths` asserts the `requireLen` table against the same numbers. `layout.c` is run on each new macOS release when the fixture is captured.
- **End to end, on Linux.** `-replay fixture.bin -dest file:` → decode with `recordfmt.NextDelimited` → compare with the fixture's sidecar row count and a committed golden `jsonl`; `-replay` against an `httptest` ClickHouse stub asserts the URL, `Content-Type` and body framing.
- **On the Mac.** The five first-run checks in [Running on the Mac](#running-on-the-mac), plus a 24-hour soak at `-frequency 1s` watching RSS and the generation-retry count (which should stay at zero: the walk is under one lock).
- **Parity with xtcp2.** A golden-record check (`pkg/goldenrec`) that a `Socket` built from a Linux `inet_diag` capture and a `Socket` built from a Mac capture of the *same* five-tuple produce rows equal in the 19 exact fields — the comparison's own regression test.

## Rejected alternatives

- **Wrap the Rust `tcpstats-reader`** (run it, parse its JSON, convert). Two schemas to keep in step, JSON in the hot path, a second toolchain to deploy to the Mac, and the Rust layout offsets are the unverified ones. Reading the same sysctl directly in Go is less code than the converter.
- **`getsockopt(TCP_CONNECTION_INFO)` for the byte/segment counters.** It needs the socket's fd in the calling process. A system-wide collector cannot call it on other processes' sockets (not even as root), so it would only ever enrich the collector's own connections. The `xsockstat_n` record in `pcblist_n` is the only system-wide candidate.
- **A Mac-specific proto message, converted on ingest.** A second schema, a second Kafka table and MVs, and a conversion that drifts. The point of the exercise is one table; the mapping belongs in the collector, where it is unit-tested.
- **A per-record epoch (`schema_version = 3`) for Mac rows.** The record layout is unchanged — only two fields were added in free slots, which the header policy says is not a bump — and a separate epoch would force a third `_vN` table for rows that differ only in which columns are zero. `platform` is the discriminator.
- **Hand-written offset constants** (the Rust approach). Fast to write, impossible to tell from a correct one until a value is visibly wrong, and a struct that grows between releases decodes silently shifted. Mirror structs plus `sizeof` pins plus `xgn_len` checks fail loudly and in one place.
- **A second destination implementation inside `pkg/bsdtcp`.** It would duplicate the franz-go client the moment Kafka is needed. Extracting `pkg/destship` costs one refactor and leaves `xtcp2` behavior unchanged.
- **A setuid `xtcp2-mac`.** It would make the collector root, which is the
  thing being avoided: parsing, mapping and every destination would run
  privileged.
- **XPC or a Mach service for the daemon.** Both need Objective-C or Swift
  through cgo; a unix socket is what Go's `net` package serves natively and
  what every client language speaks.
- **A privileged helper installed with `SMJobBless`.** It requires a signed,
  bundled app; a launchd daemon installed by an administrator is the same
  trust decision without the packaging.
- **The daemon doing the parsing or the shipping.** Every line in the root
  process is attack surface, and shipping means configuration, credentials
  and network access, none of which the read needs.

## Verification checklist and open questions

Items to confirm on a real Mac before the corresponding mapping row is trusted. Each has a test or a log line that pins the answer.

| # | Check | How | Pins |
|---|---|---|---|
| 1 | ~~Struct sizes and offsets for the target SDK~~ **Done.** XNU `xnu-12377.121.6` headers (`_n` structs are PRIVATE, absent from the SDK), `#pragma pack(4)`: `xinpgen` 24, `xsocket_n` 104, `xsockbuf_n` 32, `xsockstat_n` 136, `xinpcb_n` 104, `xtcpcb_n` 204. `layout.c` compiled with `-Wall -Wextra` for arm64 (run) and x86_64 (compiled; no Rosetta) on macOS 27.3.1 and matches `xtcp2-mac -layout` line for line; `nix flake check` on the Mac diffs the two (`checks.aarch64-darwin.bsdtcp-layout`). The Rust offsets in bsd-xtcp disagree with these (e.g. `so_uid` at 36 is really `xso_protocol`) and must not be used. | `layout.c` on each macOS release; a root capture's record lengths | `pkg/bsdtcp/layout.go`, `Parse` |
| 2 | ~~Unit of `t_srtt`/`t_rttvar`/`t_rxtcur`/`t_rttmin` on current XNU~~ **Settled: milliseconds.** `TCP_RETRANSHZ = 1000` (`tcp_var.h:91`), and `tcp_now` is `microuptime()` in ms (`tcp_subr.c:651`). On the Mac, 40 keepalive deadlines read 5.6 s to 7,199,987 ms left against `CLOCK_UPTIME_RAW`, inside the 7,200,000 ms idle time. | — | `TestMapperUnits`, `TestMapperTimers` |
| 3 | ~~Unit of `t_snd_cwnd`~~ **Settled: bytes.** macOS 27.3 root capture: 165 411 on a 1461-byte-MSS connection, 5120 on every listener. | — | `SndCwnd()` |
| 4 | ~~IPv4-mapped sockets: which half of the union holds the v4 address~~ **Settled:** `struct in_addr_4in6` pads with three words and puts the address last (offset 12). Measured 2026-12-30 on macOS 27.3.1 with a `::` listener and an IPv4 client: the listener has `xso_family = AF_INET6`, `inp_vflag = 3`; the socket it accepted has `xso_family = AF_INET6` and `inp_vflag = INP_IPV4` only. The record takes the family from the socket and builds the mapped address. | — | `TestMapperFamilyAndAddresses` |
| 5 | ~~Whether `xsockstat_n` carries live counters~~ **Settled: yes.** 69 of the 89 PCBs in the root capture have non-zero `sox_*` counters; the 20 without are the listeners. Only `SO_STATS_DATA` contributes bytes. | — | `TestMapperCounters` |
| 6 | ~~Whether `xinpcb_n` exports TOS/TCLASS~~ **Settled: TOS yes** (`inp4_ip_tos`: 184 on the interactive ssh flow, 0 elsewhere in the capture). TCLASS: none in the capture. `inp_flow` is the IPv6 flow field in network byte order, and the 26 sockets that have one in the capture hold a flow label with zero traffic-class bits: 16 of the 22 IPv6 PCBs and 10 IPv4-mapped sockets. | — | rows 1401/1402 |
| 7 | ~~Whether the per-socket congestion-control name is reachable at all~~ **Settled: not exported.** `xtcpcb_n` has `cc_send` and `cc_recv`, but `in_pcblist.c:284` zeroes both on the way out, and a system default would be wrong for background sockets, which use another algorithm. `inet_diag_cong` stays 0. | — | `TestMapperSocketFields` |
| 8 | ~~Non-root visibility of `pcblist_n`~~ **Settled:** hidden on macOS 27.3.1 — zero records for a non-root caller, with the count still reported (`testdata/macos-27.3-arm64-unprivileged-empty.bin`). `xso_so` is non-zero on 88 of 88 sockets of a root capture; the record carries a hash of it, never the address. | `sudo ./xtcp2-mac -count 1 -capture` and read `xso_so` | the cookie row; the privilege note |
| 9 | ~~Minimum macOS version that has `so_e_pid` and `xsockstat_n`~~ **Settled: macOS 13.** `xsocket_n` gained `so_gencnt` and `so_flags` between the last macOS 12 tag (xnu-8019.80.24) and macOS 13.0 (xnu-8792.41.9); the other seven structs are identical back to xnu-3248. On an older system the record length check fails by name. | read the headers per SDK | which struct version the mirror targets |

**Open questions**

- **Binary name.** `xtcp2-mac` is proposed for symmetry with `xtcp2ctl`/`xtcp2client`; the library is deliberately BSD-named (`pkg/bsdtcp`) so a FreeBSD backend does not outgrow it. Rename before PR 2 if `xtcp2-bsd` or `xtcp2-darwin` is preferred.
- **`platform` and `kernel_version` as new proto fields.** Recommended in this document because nothing else distinguishes the collectors robustly (`daemon_version` is a build string; `label`/`tag` are operator-set). The alternative is no new fields and a convention (`-tag darwin`), which breaks the first time an operator forgets the tag. Two string fields in single-byte-tag slots cost about nothing on the wire.
- **`so_last_pid` has no home.** `XtcpFlatRecord` carries no PID (Linux `inet_diag` has none either), so the Mac's PID is dropped. A `pid` metadata field would be Mac-only until Linux grows one; it is left out of v1.
- **Cookie hashing.** `xso_so` is a kernel address. Hashing it keeps a stable per-boot identity without exporting addresses; it is a flag, off by default, until check 8 says whether the kernel already zeroes it for unprivileged readers.
- **Poll cadence.** xtcp2 defaults to 10 s; a comparison wants 1 s. The Mac sysctl is one allocation and one copy of a few hundred KB at that rate, so the default can follow xtcp2's and leave the cadence to the experiment.

## See also

- [Protobuf formats](protobuf-formats.md) — the `XtcpFlatRecord` schema and the field-number policy the two new fields follow.
- [Record versioning](record-versioning.md) — why adding fields is not an epoch bump, and how the ClickHouse tables are routed.
- [Output and destinations](output-and-destinations.md) — the `-dest` schemes and marshallers the Mac tool shares.
- [Installing the macOS collector](macos-install.md) — nix-darwin module, launchd job, `.pkg` and Homebrew formula for `xtcp2-macd`; who may fetch and what the failures look like.
- [protobufList migration](protobuflist-migration.md) — the `Envelope` wire format reused unchanged.
- [Metadata enrichment](design-metadata-enrichment.md) — the enrichers that stay off on macOS.
- [bsd-xtcp](https://github.com/randomizedcoder/bsd-xtcp) — the Rust reader; its `docs/design/04-macos-portability.md` and `docs/status/macos.md` record the first `pcblist_n` results.
- XNU headers for the structs above: [`bsd/sys/socketvar.h`](https://github.com/apple-oss-distributions/xnu/blob/main/bsd/sys/socketvar.h) (`xsocket_n`, `xsockbuf_n`, `xsockstat_n`), [`bsd/netinet/in_pcb.h`](https://github.com/apple-oss-distributions/xnu/blob/main/bsd/netinet/in_pcb.h) (`xinpgen`, `xinpcb_n`), [`bsd/netinet/tcp_var.h`](https://github.com/apple-oss-distributions/xnu/blob/main/bsd/netinet/tcp_var.h) (`xtcpcb_n`, `TCPS_*`, `TF_*`).
