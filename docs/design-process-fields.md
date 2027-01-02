# Design: process identity in `XtcpFlatRecord`

Status: **proposed** 2027-01-02, not implemented. It is designed once for
Linux, macOS and Windows, so that all three fill the same fields with the same
meaning. It is delivered in stages: what is free comes first, and the one
expensive part, the Linux `/proc` scan, has its own design in
[design-linux-proc-scan.md](design-linux-proc-scan.md).

Decisions taken on 2027-01-02:

- The fields have short names: `proc_pid`, `proc_name`, `proc_start_time_ns`.
- `xtcp2-macd` is extended to resolve process names for the macOS collector.
- Work is staged, simplest first. The Linux scan is not enabled by default
  until its performance tests pass.
- **Stage 1 is the next work:** the schema change, the macOS PID and the
  Windows values. The schema is changed once, now, so that no later stage
  needs another change.

## Why

The most useful question a desktop user asks of this data is "which
application is talking to what". No collector can answer it today:

- **macOS** gives the kernel's answer and the mapper drops it. `xsocket_n`
  carries `so_last_pid` and `so_e_pid`, and `pkg/bsdtcp` decodes both
  (`Socket.LastPID`, `Socket.EPID`), but `Map` has nowhere to put them. A poll
  of one Mac on 2027-01-02 had `last_pid` set on all 105 of its sockets.
- **Windows** gives it in the TCP table: every row of the owner-PID table
  carries `dwOwningPid`.
- **Linux** does not give it. `inet_diag_msg` carries the owning UID
  (`idiag_uid`) and the socket inode (`idiag_inode`) and no PID. The PID can
  only be found by scanning `/proc/<pid>/fd` for a link to `socket:[inode]`,
  which is what `ss -p` does.

## The fields

| Field | # | Type | Meaning | Zero or empty means |
|---|---|---|---|---|
| `proc_pid` | 303 | `uint32` | The process that owns the socket, numbered as the collector's OS numbers it. | Not exported. |
| `proc_name` | 304 | `string` | A short name for that process: Linux `comm` (at most 15 bytes), macOS `pbi_name` (at most 31 bytes), the Windows image file name. Never a path. | Not exported. |
| `proc_start_time_ns` | 305 | `int64` | When that process started, in nanoseconds since the epoch. It tells apart two processes that had the same PID. | Not exported. |

The three are independent. A collector may know the PID without the name, and
then writes the PID and leaves the other two empty.

Left out on purpose:

- **The executable's path and its arguments.** They carry user names and
  secrets. The file name is enough to recognise an application.
- **The process user on Windows.** Windows has no UID in the table, and the
  record already has `inet_diag_msg_uid` for the other two systems.

## One meaning on every system

The systems report the owner in different ways, so five rules keep the fields
comparable:

1. **The owner is the process the operating system reports for the socket.**
   Each system has one source for it, listed below. No collector guesses.
2. **A socket with no owner has all three fields empty.** On every system a
   `TIME_WAIT` connection has no owner.
3. **A name is a short name, as the system reports it.** It is never a path,
   even when the system's API offers one. Bytes that are not valid UTF-8 are
   dropped.
4. **The start time is that of the process, not of the socket.** It comes from
   the same lookup as the name.
5. **A value is what the collector last saw.** A process may have exited since
   the lookup. The record is a history of what was true when it was read.

Two differences are real and are recorded rather than hidden:

- **An accepted connection.** macOS reports the process that created the
  listening socket, which a child socket inherits
  (`uipc_socket2.c:384-388`). Linux and Windows report the process that holds
  the accepted socket. In a pre-forked server macOS names the parent and the
  other two name the worker. Windows: check 12 in the
  [Windows design](design-windows-tcp-collection.md#checks-to-run-on-a-windows-machine).
- **A socket held by several processes.** Only Linux can report this. The
  owner is the process with the lowest PID other than 1, and PID 1 only when
  it is the only holder. It is what a user expects for a socket-activated
  service, whose listener is held by PID 1 and by the service.

| | Linux | macOS | Windows |
|---|---|---|---|
| PID source | The `/proc` scan, matched on the socket inode | `so_e_pid`, else `so_last_pid` | `dwOwningPid` in the TCP table |
| Name source | `/proc/<pid>/comm` | `proc_pidinfo(PROC_PIDTBSDINFO)` | Tool Help snapshot, file name of `szExePath` |
| Start time source | `/proc/<pid>/stat`, field 22, with the boot time | The same call as the name | `GetProcessTimes` |
| Privilege | Root, for other users' processes; `xtcp2` runs as root | PID: none. Name: the same UID, or root | None expected. Check 8. |
| Cost | A walk over every descriptor of every process | None for the PID; one daemon request per poll for names | One process-list call per poll |

## Stages

| Stage | Delivers | Linux | macOS | Windows |
|---|---|---|---|---|
| 1 | What is free | nothing | PID | PID, name, start time |
| 2 | Linux scan | PID, name, start time | | |
| 3 | macOS names | | name, start time | |

**Stage 1 needs no new scanning and no new privilege.**

- The macOS PID is already decoded; the mapper gains a line.
- The three Windows values come from one process-list call per poll, which is
  how Task Manager builds its own list. Its cost is measured on the first
  Windows machine (check 13).
- The record gains three fields and the schema gains one migration.

**Stage 2 is the Linux scan.** It is the only expensive part: one `readlink`
for every descriptor of every process. It has its own design and a performance
test plan, and it is switched off by default until those tests pass.

**Stage 3 gives macOS names for every process.** Today an unprivileged
collector can name only its own processes, which would make macOS rows
inconsistent with the other two systems. It waits for the daemon change
below, so that macOS reports either every name or none.

To move to a later stage needs only that stage's design to be accepted.
Nothing in stage 1 has to be redone for stages 2 and 3.

## Numbering and schema

The record's enrichment block is the 300s, split by subject: 300–309
describe the socket's own side and 310–349 its destination. Today 300 is the
interface name, 310–312 the destination's locality and egress interface, and
320–322 its network owner. The process that owns a socket is a fact about the
socket, so the process fields take the next free socket-side slots, 303–305.

Adding fields in free slots does not bump the schema epoch, by the rule in
[record-versioning.md](record-versioning.md). Rows written before carry zero,
an empty name and zero.

**No later stage adds a field.** macOS names and the Linux scan write
`proc_name` and `proc_start_time_ns`. The Windows statistics were checked
against the record field by field, and every one of them maps onto a payload
field that exists today; what Windows cannot supply stays zero. So this is
the only schema change the whole plan needs.

The work is the same as for `platform` and `kernel_version` in #547, plus one
new migration. The list was made by tracing where those two fields live:

1. `proto/xtcp_flat_record/v1/xtcp_flat_record.proto`: three fields, then
   `nix run .#regen-protos`, which also rewrites the copies under `cmd/xtcp2/`
   and `build/containers/clickhouse/format_schemas/`.
2. The Parquet schema (`pkg/xtcp/destinations_s3parquet_schema.go`):
   `UInt32`, `BYTE_ARRAY` as UTF-8, `Int64`.
3. `recordfmt.AllColumns()` so CSV gains the three columns.
4. Fresh-install DDL: `proc_pid UInt32`, `proc_name LowCardinality(String)`,
   `proc_start_time_ns Int64` on the epoch-2 and Merge tables and the Kafka
   table.
5. `build/containers/clickhouse/sql/migrations/process-columns.sql`, modelled
   on `platform-columns.sql`: the precondition checks, the Kafka table
   exchanged atomically, columns added to the MergeTree tables. It requires
   `platform-columns.sql` to have been applied. It comes with
   `process_columns_test.go`, modelled on `platform_columns_test.go`.
6. `docs/record-versioning.md`, `docs/parquet-format.md` and
   `docs/protobuf-formats.md`.

Three things in that list are easy to miss:

- **`regen-protos` does more than Go.** It regenerates the bindings for the
  other languages under `gen/`, the daemon's copy of the schema under
  `cmd/xtcp2/`, and the copy ClickHouse reads under `format_schemas/`.
- **The views that move rows from Kafka into storage need no change.** The
  current one selects every column, so a new column flows once the Kafka
  table and the storage table both have it. That is why the migration
  exchanges the Kafka table and leaves the views attached.
- **Two checks guard the schema.** The golden fixture classifies every
  column, so the three fields are added to its table and the fixture is
  captured again. `proto-field-audit` requires a Go writer for every field;
  the macOS mapper is one for the PID, and the Parquet conversion is one for
  all three.

Process names identify a host's software as hostnames do. They are no more
sensitive than what the record already carries, and they are not paths.

## Stage 1 on macOS: the PID

A poll through `xtcp2-macd` had `last_pid` set on all 105 sockets and `e_pid`
set on none. In XNU, `socreate` always stores the creating process in
`last_pid` (`uipc_socket.c:560`) and stores `e_pid` only for a delegated
socket, one created on behalf of another process (`uipc_socket.c:567-569`).
The mapper writes `so_e_pid` when it is set and `so_last_pid` otherwise.

## Stage 1 on Windows: PID, name and start time

The values come from the TCP table and from one Tool Help process snapshot
(`CreateToolhelp32Snapshot` with `TH32CS_SNAPPROCESS`) per poll. The details
are in the
[Windows design](design-windows-tcp-collection.md#process-fields).

## Stage 3 on macOS: names for every process

What is verified on macOS (2027-01-02, macOS 27.3.1, as a user in group
`admin`):

- **The PID is there unprivileged.** See above.
- **The name and start time are not.** `proc_pidinfo(PROC_PIDTBSDINFO)` called
  by that user returned the name and start time of the user's own processes
  and refused every root process with `EPERM`. The gate is
  `proc_security_policy` (`bsd/kern/proc_info.c`): the caller needs
  `PRIV_GLOBAL_PROC_INFO`, which is root, or the process's own UID.

So the root daemon does the lookup. `xtcp2-macd` gains one request:

- **Request.** A list of PIDs, at most 4,096 of them, taken by the collector
  from the distinct PIDs of one poll.
- **Reply.** For each PID, the name and the start time, or a status saying
  why there is none, such as a process that has exited.
- **The daemon stays small.** It resolves the PIDs it is given. It does not
  scan, cache or keep state between requests, and the sysctl request and its
  reply are unchanged.
- **Access.** The same rule as the sysctl request: whoever may read the socket
  list may resolve the PIDs in it.

The collector calls it once per poll, when the daemon offers the request,
and writes the names into the rows it has just built.

## Stage 2 on Linux

One paragraph here; the design is
[design-linux-proc-scan.md](design-linux-proc-scan.md). A background
goroutine walks `/proc/<pid>/fd`, matches each `socket:[inode]` link against
the socket inodes of the poll, and publishes an inode-to-process map as a
whole. A poll only looks up its sockets in the current map, which costs one
map lookup per record. A new socket has no PID until the next scan, at most
one interval later.

## Performance testing

| Stage | What could cost | Test |
|---|---|---|
| 1 | Three more fields per record | Record size and encode time before and after, for each output format. The expected change is a few bytes per row. |
| 1 | One process-list call per poll on Windows | Timed on the first Windows machine (check 13). |
| 2 | The `/proc` walk | The plan in the scan's design: unit cost per descriptor, scan duration at three host sizes, CPU over an interval, memory, and poll latency with the scan off and on in the soak harness. |
| 3 | One daemon request per poll on macOS | Timed on the Mac: one request for the distinct PIDs of a poll. |
| all | Query cost | `proc_name` is `LowCardinality(String)` in ClickHouse, so grouping by it stays cheap. |

The Linux scan is the only part that needs extensive testing, because it is
the only one whose cost grows with the size of the host.

## Tests

Every test is table-driven, as the macOS mapping tests are. Each row has a
`description`, one input and `expected`, the fields that must be set, and the
cases cover positive, negative, boundary and corner cases.

| Area | Positive | Negative | Boundary | Corner |
|---|---|---|---|---|
| macOS PID | `e_pid` set; only `last_pid` set | neither set: PID 0 | PID is the maximum, 2³²−1 | PID 0 stored as "no owner" |
| Windows process | PID in the snapshot | PID missing from the snapshot: PID kept, name empty | PID 4 (`System`), name with no path separator | PID 0 on a `TIME_WAIT` row |
| Windows ABI | each structure's size and field offsets | a row with a wrong expected value must fail | first and last field of each structure | mixed 32-bit and 64-bit fields in one structure |
| Linux scan | socket held by one process | descriptor that is not a socket | name of exactly 15 bytes | process exits during the scan |
| Start time | Linux ticks to nanoseconds | zero stays zero | the macOS maximum, before the year 2262 | nanoseconds beyond the maximum are written as zero |

The Windows ABI test is described in the
[Windows design](design-windows-tcp-collection.md#build-ci-and-running-it),
and the Linux cases in the scan's design.

## Decisions

| Date | Decision |
|---|---|
| 2027-01-02 | Short field names: `proc_pid`, `proc_name`, `proc_start_time_ns`. |
| 2027-01-02 | One meaning on every system, with the two real differences recorded. |
| 2027-01-02 | Staged delivery: free first, the Linux scan second, macOS names third. |
| 2027-01-02 | `xtcp2-macd` is extended to resolve PIDs. |
| 2027-01-02 | The Linux scan has its own design and is off by default until its performance tests pass. |

Open:

1. When the Windows machine and the Mac are each available for the timings
   in [Performance testing](#performance-testing).
