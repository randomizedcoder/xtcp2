# Plan: Windows TCP collection for xtcp2

Status: **proposed** 2027-01-02. PR 1 is accepted and is the next work:
the schema is changed once, now, so that no later stage needs another change.
Nothing has started. The designs are
[design-windows-tcp-collection.md](design-windows-tcp-collection.md),
[design-process-fields.md](design-process-fields.md) and
[design-linux-proc-scan.md](design-linux-proc-scan.md). The state of the work
is in [progress-windows-tcp-collection.md](progress-windows-tcp-collection.md).

## Order of work

Work is packaged as pull requests. The first three are the simple option that
can be done now: they add no scanning and need no new privilege. Each later
one is an extra capability with a trigger that says when it makes sense.

### Now

| # | Pull request | Delivers | Needs |
|---|------|---|---|
| 1 | `record`: process fields | The three fields in the record on every output, and the PID on macOS rows | The design of [process fields](design-process-fields.md) accepted |
| 2 | `wintcp-table` | The Windows TCP table read, translated and tested on Linux, with its ABI table test | The flake's mingw-w64 compiler; a Windows machine for one day |
| 3 | `xtcp2-win-records` | Windows rows in the same table as Linux and macOS, with PID, name and start time | PR 1 and PR 2 |

After PR 3, the question "which application is talking to what" is answered
on macOS (by PID) and on Windows (by PID and name).

### Later, each when its trigger is met

| # | Pull request | Delivers | Trigger |
|---|------|---|---|
| 4 | `linux-procscan` | PID, name and start time on Linux rows, switched off by default | The [scan design](design-linux-proc-scan.md) accepted |
| 4b | `linux-procscan-default` | The scan switched on by default | The scan's ten performance budgets pass |
| 5 | `macd-procnames` | Names and start times on macOS rows | PR 1; the daemon change accepted |
| 6 | `wintcp-estats` | 23 more fields on Windows rows, run as administrator | PR 3; an administrator account on the Windows machine |
| 7 | `estats-rest` | The last 8 fields, from the other four categories | PR 6 |
| 8 | `windows-service` | A service, so collection survives logout and starts at boot | PR 6, and a decision on which account runs it |

PRs 4 to 8 are independent of one another. They can be done in any order or
not at all.

## PR 1: process fields in the shared record

Goal: the record can name the process that owns its socket, on every output
and in ClickHouse, and macOS rows carry the PID. Windows fills the other two
fields in PR 3; the schema for them is created here.

Tasks:

- Three fields in `proto/xtcp_flat_record/v1/xtcp_flat_record.proto`:
  `proc_pid` 330, `proc_name` 331, `proc_start_time_ns` 332, then
  `nix run .#regen-protos`, which also regenerates the other languages'
  bindings under `gen/` and the two copies of the schema.
- The Parquet schema and its conversion, and `recordfmt.AllColumns()` so CSV
  gains the three columns.
- The fresh-install DDL: `xtcp_xtcp_flat_records.sql` and
  `xtcp_xtcp_flat_records_kafka.sql` under `build/containers/clickhouse/initdb.d/`.
- The migration `build/containers/clickhouse/sql/migrations/process-columns.sql`
  and its test `process_columns_test.go`, both modelled on the `platform`
  versions.
- `pkg/bsdtcp.Map` fills `proc_pid` from `so_e_pid`, else `so_last_pid`.
- The three fields in the golden coverage table in `pkg/goldenrec`, and the
  fixture under `pkg/xtcp/testdata/golden` captured again.
- `docs/record-versioning.md`, `docs/parquet-format.md`,
  `docs/protobuf-formats.md` and a CHANGELOG entry.

Verification: the table-driven tests for the macOS PID (positive, negative,
boundary, corner) and for the migration; `go test` for `pkg/bsdtcp`,
`pkg/recordfmt` and `pkg/xtcp`, with and without `dest_s3parquet`; the
schema-version and proto checks; the migration applied once against a local
ClickHouse 25.3 container and then a second time to prove it is idempotent;
record size and encode time measured before and after for each output format.

Done when a macOS poll writes a PID on every row that has an owner, a
ClickHouse query groups rows by `platform`, `proc_pid` and `proc_name`, and
the schema is final for the later stages.

## PR 2: the Windows TCP table

Goal: the table is read correctly and its translation is tested on Linux.

Tasks:

- `pkg/wintcp`: `abi_windows.go` with the Go copies of the Windows
  structures; `table_windows.go`; `decode.go`, pure.
- `abi_table_test.go`: the ABI table described in the
  [Windows design](design-windows-tcp-collection.md#build-ci-and-running-it).
- `nix/checks/wintcp-abi.nix`: runs that test with
  `pkgs.pkgsCross.mingwW64.stdenv.cc` on `PATH`; part of `lint-baseline`.
- The state table and the mapping of the seven table fields in `map.go`.
- `-dump` mode in `cmd/xtcp2-win`: one poll printed as JSON lines.
- `GOOS=windows go vet` and a cross-build in `lint-baseline`; a Nix package.
- Run checks 1 to 4, 7, 8, 10, 12 and 13 on the Windows machine, and save one
  dump as `pkg/wintcp/testdata/windows11-*.jsonl`.

Verification: the table tests with the saved dump as a fixture; the ABI table
against the compiler; `netstat -ano` against the dump.

Done when the checks match their expected answers, or the design is amended
where they do not, and the fixture round-trips through `decode.go`.

## PR 3: Windows records

Goal: Windows rows land in `xtcp.xtcp_flat_records` with their process.

Tasks:

- `cmd/xtcp2-win`: `-count`, `-frequency`, `-marshal`, `-dest`, `-capture`
  and `-replay`, the same flags as `xtcp2-mac`.
- Host facts: `platform`, `kernel_version`, `hostname`, `host_boot_id`.
- The cookie, hashed as the design describes.
- `process_windows.go`: the process snapshot and the start times.
- `docs/windows-install.md`: copying the program, running it, the
  privilege each part needs, and removing it from a borrowed machine.

Verification: one poll written as JSON lines and as ProtobufList, loaded by
the existing `cmd/xtcp2` path into a local ClickHouse; rows visible next to
Linux and macOS rows in one query; the process snapshot timed (check 13).

Done when one query groups rows by `platform`, `proc_name` and destination
for all three systems, with Linux rows present and their process fields
empty.

## PR 4: the Linux process scan

Goal: PID, name and start time on Linux rows, switched off by default. No
schema change: the fields exist from PR 1.

Tasks, in the order of the [scan design](design-linux-proc-scan.md):

- `pkg/xtcp/procscan`: the scan over a `/proc` root, the wanted-inode set,
  the published map and the per-record lookup.
- `-procScan`, `-procScanInterval`, `-procScanBudget`.
- The metrics in the design.
- The table-driven tests on a synthetic `/proc` tree.
- The benchmark at three host sizes, in the normal test suite.
- The two 24-hour A/B runs in the microVM harness, the churn test and the
  cold-start test.

Verification: the tests in the scan design; budgets B1 to B10 measured and
recorded in the progress document with the host and the date; a run on a
Linux host compared with `ss -tanp` for ten sockets.

Done when the PIDs agree with `ss -p` and every budget has a measured value.
PR 4b switches the default only when all ten pass.

## PR 5: macOS names through the daemon

Goal: names and start times on macOS rows, for every process. No schema
change: the fields exist from PR 1.

Tasks:

- `pkg/bsdtcp/daemon`: the request that resolves a list of up to 4,096 PIDs
  with `proc_pidinfo(PROC_PIDTBSDINFO)`, and its reply with a status per
  PID.
- `cmd/xtcp2-macd` and `cmd/xtcp2-mac`: the collector sends the distinct
  PIDs of a poll once per poll, when the daemon offers the request.
- `docs/macos-install.md`: what the daemon can now do.

Verification: table-driven tests for the protocol (a PID that exists, one
that has exited, an empty list, a list over the limit); a run on the Mac
where every PID of a poll gets a name; one request timed.

Done when a macOS poll writes a name for every PID that still exists.

## PR 6: EStats

Goal: 23 more fields on Windows rows, the direct and approximate mappings
of Data, SndCong and Path.

Tasks:

- `estats_windows.go`: read Data, SndCong and Path; enable them on
  connections that lack them, when the process is elevated.
- A status per category and per socket in the snapshot.
- The direct mappings from the design's table, with 64-bit intermediates.
- A count of sockets without statistics in the poll's log line.
- Run checks 5, 6, 9 and 11.

Verification: the table tests for each mapping, including values that do not
fit; the `SIO_TCP_INFO` comparison on a socket the test owns.

Done when `tcp_info_rtt`, `tcp_info_snd_cwnd` and `tcp_info_bytes_acked`
agree with `SIO_TCP_INFO` on the test connection, and a socket whose
statistics were never enabled has zero in those fields.

## PR 7: the remaining EStats categories

Goal: the last 8 fields, from SendBuff, Rec, ObsRec, Bandwidth and FineRtt.

Tasks: the four queue and window fields, `tcp_info_delivery_rate`, and
microsecond `tcp_info_min_rtt` from FineRtt where the Windows version has
it. Each category is added only after its numbers are checked on the
machine.

## PR 8: a Windows service

Goal: collection that survives logout and starts at boot, as `xtcp2-macd`
does on macOS. It needs PR 6 to run elevated, and a decision on which
account runs it.

## Milestones

| Milestone | Reached by | Evidence |
|---|---|---|
| The record can name a process | PR 1 | A macOS poll with a PID on every owned socket |
| Windows rows exist, with their process | PR 2 and PR 3 | A fixture from the machine, and one poll in ClickHouse |
| The question is answered on every system | PR 3, PR 4 and PR 5 | One query grouping by `platform` and `proc_name` with names on all three |
| The Linux scan is safe to leave on | PR 4 | Ten budgets with measured values, and two 24-hour runs |
| Windows rows are as complete as macOS rows | PR 6 and PR 7 | Field coverage count next to the macOS count |
| Windows runs unattended | PR 8 | Rows after a reboot |

## Risks

| Risk | Effect | Response |
|---|---|---|
| The Linux scan costs more than expected | Polls slow down, or CPU is wasted | It is off by default; it never runs inside a poll; ten budgets gate the default; a time budget cuts a scan short |
| The only Windows machine is a borrowed laptop | A few days of access, ever | PR 2 captures a fixture first, so PRs 3 and 6 are developed on Linux against it |
| EStats need an administrator and per-connection enabling | PR 6 needs elevation; counters start late | The table part ships first; enabling happens at discovery; the status is kept per category |
| EStats times are in milliseconds | Coarser than Linux rows | Stated in the design; FineRtt gives microseconds in PR 7 |
| Headers on the machine differ from mingw-w64 | A misread structure | The ABI table is compiled on the machine before the first dump is trusted |
| A `TIME_WAIT` row has PID 0 | No process on those rows | By design; the row is still written |
| A different answer to a check | The mapping changes | The check's result is recorded in the progress document before the next PR |
| Process names are identifying | Privacy | Local files only; no path; stated in `windows-install.md` |
