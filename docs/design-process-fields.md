# Design: process identity in `XtcpFlatRecord`

Status: **proposed** 2027-01-02, not implemented. It comes before the
[Windows collector](design-windows-tcp-collection.md), because both that
collector and the macOS one have a process ID to report and the record has no
field for it.

## Why

The most useful question a desktop user asks of this data is "which
application is talking to what". None of the three collectors can answer it
today, for a different reason each:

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

Adding the fields once, before either mapping is written, avoids reworking
both.

## The fields

| Field | # | Type | Meaning | Zero or empty means |
|---|---|---|---|---|
| `proc_pid` | 330 | `uint32` | The process that owns the socket, numbered as the collector's OS numbers it. | Not exported. |
| `proc_name` | 331 | `string` | A short name for that process: Linux `comm` (at most 15 bytes), macOS `pbi_name` (at most 31 bytes), the Windows image file name. Never a path. | Not exported. |
| `proc_start_time_ns` | 332 | `int64` | When that process started, in nanoseconds since the epoch. It tells apart two processes that had the same PID. | Not exported. |

Left out on purpose:

- **The executable's path and its arguments.** They carry user names and
  secrets. The file name is enough to recognise an application.
- **The process user on Windows.** Windows has no UID in the table, and the
  record already has `inet_diag_msg_uid` for the other two systems.
- **A second PID on macOS.** `so_last_pid` is the creating process and
  `so_e_pid` is only set for a delegated socket, one created on behalf of
  another process. One owner is reported: `so_e_pid` when it is set, otherwise
  `so_last_pid`.

## Numbering and schema

The record's enrichment block is the 300s, in groups of ten: 300 is the
interface name, 310–312 the destination's locality and egress interface,
320–322 its network owner. The process fields take the next free group,
330–332.

Adding fields in free slots does not bump the schema epoch, by the rule in
[record-versioning.md](record-versioning.md), so no new table is needed.
Rows written before carry zero, an empty name and zero.

The work is the same as for `platform` and `kernel_version` in #547, plus one
new migration:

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
   on `platform-columns.sql`: the precondition checks, columns added to the
   MergeTree tables, the Kafka table exchanged atomically. It requires
   `platform-columns.sql` to have been applied.
6. `docs/record-versioning.md`, `docs/parquet-format.md` and
   `docs/protobuf-formats.md`.

Process names identify a host's software as hostnames do. They are no more
sensitive than what the record already carries, and they are not paths.

## Where each system gets them

| | Linux | macOS | Windows |
|---|---|---|---|
| PID | `/proc/<pid>/fd` scan, matched on the socket inode | `so_e_pid`, else `so_last_pid` | `dwOwningPid` in the TCP table |
| Name | `/proc/<pid>/comm` | `proc_pidinfo(PROC_PIDTBSDINFO)` → `pbi_name` | Tool Help snapshot (`Process32FirstW`/`NextW`), file name of `szExePath` |
| Start time | `/proc/<pid>/stat`, field 22, clock ticks since boot | The same call: `pbi_start_tvsec`, `pbi_start_tvusec` | `GetProcessTimes`, on a handle with `PROCESS_QUERY_LIMITED_INFORMATION` |
| Privilege | Root, for other users' processes; `xtcp2` runs as root | PID: none, it comes from the kernel. Name and start: the same UID or root | Table: none. Names of elevated processes: to check |

What is verified on macOS (2027-01-02, macOS 27.3.1, as a user in group
`admin`):

- **The PID is there unprivileged.** A poll through `xtcp2-macd` had
  `last_pid` set on all 105 sockets and `e_pid` set on none. In XNU,
  `socreate` always stores the creating process in `last_pid`
  (`uipc_socket.c:560`) and stores `e_pid` only for a delegated socket
  (`uipc_socket.c:567-569`). A socket accepted from a listener inherits both
  from the listener (`uipc_socket2.c:384-388`), so it reports the listening
  process. In a pre-forked server that is the parent, not the worker that
  owns the accepted socket.
- **The name and start time are not.** `proc_pidinfo(PROC_PIDTBSDINFO)` called
  by that user returned the name and start time of the user's own processes
  and refused every root process with `EPERM`. The gate is
  `proc_security_policy` (`bsd/kern/proc_info.c`): the caller needs
  `PRIV_GLOBAL_PROC_INFO`, which is root, or the process's own UID.

So a macOS collector run unprivileged reports every PID, and the names of its
own processes only. To name root's processes the root daemon has to look them
up: `xtcp2-macd` gains a request that resolves a list of PIDs to name and
start time, and `xtcp2-mac` calls it when the daemon offers it. The sysctl
request and its reply are unchanged.

## The Linux scan

The scan walks `/proc/<pid>/fd` and reads each link; a socket's link is
`socket:[<inode>]`. The inode is matched against `inet_diag_msg_inode`, which
the Linux record already carries.

- **Cost.** One `readlink` per open file descriptor. The development host has
  867 processes and 8,849 descriptors, of which 1,553 are sockets. A shell
  sweep of them took 123 ms. A large server has more, so the scan never runs
  inside a poll: a background goroutine rebuilds the map every
  `-procScanInterval` (default 60 s) and publishes it whole.
- **First poll.** One scan runs before the first poll, so a daemon's first
  records carry PIDs. If the scan takes longer than a budget it publishes what
  it has.
- **A new socket** has no PID until the next scan, at most one interval.
- **A stale map cannot misattribute a socket.** Socket inodes come from a
  counter that does not reuse a number until it wraps. Even at 10,000 new
  sockets a second the low 32 bits that `inet_diag` reports take about five
  days to wrap, far longer than the interval.
- **A socket open in several processes.** Listeners under socket activation
  are held by PID 1 and by the service. The owner is the process with the
  lowest PID other than 1, and PID 1 only when it is the only one.
- **PIDs are host PIDs**, as the daemon's own process table numbers them, also
  for sockets in other network namespaces. The record's name for the
  namespace is unchanged.

The synthetic `/proc` tree that `procRoot` (`pkg/xtcp/init.go`) selects makes
the scan testable on any host.

## Tests

Table-driven, as the macOS mapping tests are: each case has a `description`,
one input and `expected`, the fields that must be set. Cases:

- Linux: a socket in one process, in two, in PID 1 and a service, in none; a
  descriptor that is not a socket; a process that exits between the scan and
  the poll.
- macOS: `e_pid` set, only `last_pid` set, neither; a PID with no readable
  name, which leaves the name empty and keeps the PID.
- Windows: PID 0 (`TIME_WAIT`), PID 4, a PID missing from the process snapshot.
- Start time: Linux ticks to nanoseconds, the macOS seconds and microseconds
  as one value, a zero that stays zero.

## Decisions to make

1. **Field names.** `proc_pid`, `proc_name`, `proc_start_time_ns` are short.
   The alternative is the enrichment prefix the record uses elsewhere,
   `enrich_socket_owner_pid` and so on.
2. **The Linux scan on by default?** It adds a background walk of `/proc`
   every minute and the names of processes to every record. On by default
   with `-procScan=false` to turn it off is proposed, since a collector that
   reports PIDs on two systems and not on the third answers the question for
   only part of a fleet.
3. **The macOS daemon's name lookup in the same PR or a later one.** Proposed:
   the same PR for the fields and the PID on both systems, the daemon request
   and the Linux scan as a second PR.
