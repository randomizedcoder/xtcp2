# Plan: Windows TCP collection for xtcp2

Status: **proposed** 2027-01-02. Nothing in it has started. The design is
[design-windows-tcp-collection.md](design-windows-tcp-collection.md) and the
state of the work is in
[progress-windows-tcp-collection.md](progress-windows-tcp-collection.md).

## Order of work

Work is packaged as pull requests, in this order:

| # | Pull request | Delivers | Needs |
|---|------|---|---|
| 1 | `record`: process fields | The three fields in the record, on every output | The design of [process fields](design-process-fields.md) accepted |
| 2 | `linux-procscan` | PID, name and start time on Linux rows | PR 1 |
| 3 | `wintcp-table` | The Windows TCP table as rows, on any OS | A Windows machine for one day |
| 4 | `xtcp2-win-records` | Windows rows in the same table as Linux and macOS | PR 3 |
| 5 | `wintcp-estats` | 23 more fields on Windows rows, elevated | An administrator account on the machine |
| 6 | `estats-rest` | The last 8: queues, windows, bandwidth and microsecond RTT | PR 5 |
| 7 | `windows-service` | A service and a scheduled task | PR 5, and a decision to run it |

PR 2 can follow PR 4 if the Linux scan is wanted later; nothing in PRs 3–6
depends on it.

## PR 1: process fields in the shared record

Goal: every row can name the process that owns its socket.

Tasks:

- Three fields in `proto/xtcp_flat_record/v1/xtcp_flat_record.proto`:
  `proc_pid` 330, `proc_name` 331, `proc_start_time_ns` 332, then
  `nix run .#regen-protos`.
- The Parquet schema and `recordfmt.AllColumns()`.
- Fresh-install ClickHouse DDL and the migration
  `process-columns.sql`, modelled on `platform-columns.sql`.
- `pkg/bsdtcp.Map` fills `proc_pid` from `so_e_pid`, else `so_last_pid`.
- Coverage entries in the golden fixture for the new fields.
- `docs/record-versioning.md`, `docs/parquet-format.md`,
  `docs/protobuf-formats.md` and a CHANGELOG entry.

Verification: `go test` for `pkg/bsdtcp`, `pkg/recordfmt` and `pkg/xtcp`,
with and without `dest_s3parquet`; the schema-version and proto checks; the
migration applied once against a local ClickHouse 25.3 container, and
applied twice to prove it is idempotent.

Done when a macOS poll writes a PID on every row that has one, and a
ClickHouse query groups rows by `platform`, `proc_name`.

## PR 2: the Linux process scan

Goal: the same three fields on Linux rows.

Tasks:

- `pkg/xtcp/procscan`: walk `/proc/<pid>/fd`, read each link, build the
  inode-to-process map; `-procScan` and `-procScanInterval` flags.
- Publish the map whole after each scan; one scan before the first poll,
  with a time budget.
- Lookup for `inet_diag_msg_inode` in a helper, so `Deserialize` stays
  within its statement limit.
- Table-driven tests on a synthetic `/proc` tree through `procRoot`.

Verification: the tests above; a run on a Linux host compared with
`ss -tanp` for ten sockets; the scan timed on a host with many processes.

Done when the PIDs agree with `ss -p` and the poll's own duration does not
change.

## PR 3: the Windows TCP table

Goal: the table is read correctly and its translation is tested on Linux.

Tasks:

- `pkg/wintcp`: `abi_windows.go` with the structures and compile-time size
  asserts; `table_windows.go`; `decode.go`, pure.
- The state table and the mapping of the eleven table fields in `map.go`.
- `-dump` mode in `cmd/xtcp2-win`: one poll printed as JSON lines.
- `GOOS=windows go vet` and a cross-build in `lint-baseline`; a Nix package.
- Run checks 1 to 4, 7, 8 and 10 on the Windows machine, and save one dump
  as `pkg/wintcp/testdata/windows11-*.jsonl`.

Verification: the pure tests with the saved dump as a fixture; the C size
check compiled on the machine; `netstat -ano` against the dump.

Done when the checks match their expected answers, or the design is amended
where they do not, and the fixture round-trips through `decode.go`.

## PR 4: Windows records

Goal: Windows rows land in `xtcp.xtcp_flat_records`.

Tasks:

- `cmd/xtcp2-win`: `-count`, `-frequency`, `-marshal`, `-dest`, `-capture`
  and `-replay`, the same flags as `xtcp2-mac`.
- Host facts: `platform`, `kernel_version`, `hostname`, `host_boot_id`.
- The cookie, hashed as the design describes.
- `process_windows.go`: the Tool Help snapshot and `GetProcessTimes`.
- `docs/windows-install.md`: copying the program, running it, the
  privilege each part needs, and removing it from a borrowed machine.

Verification: one poll written as JSON lines and as ProtobufList, loaded by
the existing `cmd/xtcp2` path into a local ClickHouse; rows visible next to
Linux and macOS rows in one query.

Done when the "which application is talking to what" query
(`platform`, `proc_name`, destination, bytes) answers for all three systems.

## PR 5: EStats

Goal: 23 more fields on Windows rows, the direct and approximate mappings
of Data, SndCong and Path.

Tasks:

- `estats_windows.go`: read Data, SndCong and Path; enable them on
  connections that lack them, when the process is elevated.
- A status per category and per socket in the snapshot.
- The direct mappings from the design's table, with 64-bit intermediates.
- A count of sockets without statistics in the poll's log line.
- Run checks 5, 6, 9 and 11.

Verification: the pure tests for each mapping, including values that do not
fit; the `SIO_TCP_INFO` comparison on a socket the test owns.

Done when `tcp_info_rtt`, `tcp_info_snd_cwnd` and `tcp_info_bytes_acked`
agree with `SIO_TCP_INFO` on the test connection, and a socket whose
statistics were never enabled has zero in those fields.

## PR 6: the remaining categories

Goal: the remaining 8 fields, from SendBuff, Rec, ObsRec, Bandwidth and
FineRtt.

Tasks: the four queue and window fields, `tcp_info_delivery_rate`, and
microsecond `tcp_info_min_rtt` from FineRtt where the Windows version has
it. Each category is added only after its numbers are checked on the
machine.

## PR 7: a Windows service

Goal: collection that survives logout and starts at boot, as `xtcp2-macd`
does on macOS. It needs the design of PR 5 to run elevated, and a decision
on which account runs it.

## Milestones

| Milestone | Reached by | Evidence |
|---|---|---|
| Windows rows exist | PR 3 and PR 4 | A fixture from the machine, and one poll in ClickHouse |
| The question is answered on all systems | PR 1 to PR 4 | One query grouping by `platform` and `proc_name` |
| Windows rows are as complete as macOS rows | PR 5 and PR 6 | Field coverage count next to the macOS count |
| Windows runs unattended | PR 7 | Rows after a reboot |

## Risks

| Risk | Effect | Response |
|---|---|---|
| The only Windows machine is a borrowed laptop | A few days of access, ever | PR 3 captures a fixture first, so PRs 4 to 6 are developed on Linux against it |
| EStats need an administrator and per-connection enabling | PR 5 needs elevation; counters start late | The table part ships first; enabling happens at discovery; the status is kept per category |
| EStats times are in milliseconds | Coarser than Linux rows | Stated in the design; FineRtt gives microseconds in PR 6 |
| Headers on the machine differ from mingw-w64 | A misread structure | The C size check is compiled on the machine before the first dump is trusted |
| A `TIME_WAIT` row has PID 0 | No process on those rows | By design; the row is still written |
| A different answer to a check | The mapping changes | The check's result is recorded in the progress document before the next PR |
| Process names are identifying | Privacy | Local files only; no path; stated in `windows-install.md` |
