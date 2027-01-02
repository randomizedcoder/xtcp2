# Design: Windows TCP socket collection for xtcp2 (`xtcp2-win`)

Status: **proposed** 2027-01-02, not implemented. It continues the engineering
design drafted on 2027-01-01 and binds it to the real record and to the
Windows headers. The implementation order is in
[plan-windows-tcp-collection.md](plan-windows-tcp-collection.md) and the state
of the work in [progress-windows-tcp-collection.md](progress-windows-tcp-collection.md).
It requires [process fields](design-process-fields.md) in the record first.

It follows the design of the macOS collector,
[design-macos-tcp-collection.md](design-macos-tcp-collection.md), and this
document describes only where Windows differs. The process fields are stage 1
of [design-process-fields.md](design-process-fields.md).

## Table of contents

- [Background](#background)
- [Goals and non-goals](#goals-and-non-goals)
- [What is verified and what is not](#what-is-verified-and-what-is-not)
- [The data source: `GetExtendedTcpTable`](#the-data-source-getextendedtcptable)
- [The optional data source: per-connection statistics](#the-optional-data-source-per-connection-statistics)
- [Architecture](#architecture)
- [The mapping](#the-mapping)
- [Identity, host facts and the cookie](#identity-host-facts-and-the-cookie)
- [Process fields](#process-fields)
- [Build, CI and running it](#build-ci-and-running-it)
- [Privacy](#privacy)
- [Checks to run on a Windows machine](#checks-to-run-on-a-windows-machine)
- [References](#references)

## Background

`xtcp2` reads TCP sockets with `inet_diag` on Linux and `net.inet.tcp.pcblist_n`
on macOS. On Windows the IP Helper API returns the TCP table for IPv4 and for
IPv6, with the owning PID of every row, and no privilege is documented for
it. For per-connection statistics Windows has a second API, extended
statistics ("EStats"), which has to be enabled on each connection by an
administrator before it collects anything.

So a Windows collector has two levels:

1. **The table, unprivileged.** Endpoints, state and owning PID of every
   connection and listener. It fills the `inet_diag_msg` fields and the
   process fields.
2. **EStats, elevated.** Round-trip time, congestion window, counters and
   queues, for connections the collector has enabled.

The first level answers "which application is talking to what" and is the
first deliverable. The second fills most of the rest of the record.

## Goals and non-goals

Goals:

- The same `XtcpFlatRecord` as the Linux daemon, so Windows rows land in the
  same table. Every row carries `platform = "windows"`.
- Developed and tested on Linux; the translation is a pure function with
  table-driven tests, and only the API calls are Windows-only.
- One executable with no driver, no installer and no network listener.
- A field the system does not supply stays zero, and a read that failed is
  never written as a measured zero.

Non-goals for now: a Windows service, ETW, packet capture, any change to
network configuration, namespaces, the link monitor, an installer, a GUI, and
DuckDB or Arrow integration.

## What is verified and what is not

Nothing has run on Windows yet. The following was checked against
Microsoft's documentation and against the mingw-w64 14.0.0 headers compiled
for amd64 on 2027-01-02:

| Fact | Source |
|---|---|
| `TCP_TABLE_CLASS`: `OWNER_PID_ALL` = 5, `OWNER_MODULE_ALL` = 8; the `BASIC_*` classes do not support IPv6 | `iprtrmib.h`; GetExtendedTcpTable |
| Row layouts and sizes: `MIB_TCPROW_OWNER_PID` 24 bytes, `MIB_TCP6ROW_OWNER_PID` 56, `MIB_TCPROW_OWNER_MODULE` 160, `MIB_TCP6ROW_OWNER_MODULE` 192 | Headers, compiled |
| `MIB_TCP_STATE`: CLOSED 1 … ESTAB 5 … TIME_WAIT 11, DELETE_TCB 12 | `iprtrmib.h` |
| Enabling EStats on a connection can only be done by a member of the Administrators group | SetPerTcpConnectionEStats |
| A category's data is valid only when its `EnableCollection` field is TRUE | GetPerTcpConnectionEStats |
| EStats member names and units: `PATH_ROD_v0` has `SmoothedRtt`, `RttVar`, `CurRto`, `MinRtt` in milliseconds and `CurMss` in bytes; `SND_CONG_ROD_v0` has `CurCwnd` and `CurSsthresh` in bytes | tcpestats.h; the structure pages |

Everything about how the APIs behave on a machine is a check in
[Checks to run on a Windows machine](#checks-to-run-on-a-windows-machine).

## The data source: `GetExtendedTcpTable`

```c
DWORD GetExtendedTcpTable(
    PVOID pTcpTable, PDWORD pdwSize, BOOL bOrder,
    ULONG ulAf, TCP_TABLE_CLASS TableClass, ULONG Reserved);
```

The collector asks for `TCP_TABLE_OWNER_PID_ALL` twice, with `ulAf` =
`AF_INET` and `AF_INET6`. The call follows the usual pattern: a first call
returns the size, the buffer is allocated, and the call is repeated.
`ERROR_INSUFFICIENT_BUFFER` means the table grew in between, which is
handled by retrying a bounded number of times. The reply starts with
`dwNumEntries`.

| Row | IPv4 | IPv6 |
|---|---|---|
| Local address | `dwLocalAddr` | `ucLocalAddr[16]`, `dwLocalScopeId` |
| Local port | `dwLocalPort` | `dwLocalPort` |
| Remote address | `dwRemoteAddr` | `ucRemoteAddr[16]`, `dwRemoteScopeId` |
| Remote port | `dwRemotePort` | `dwRemotePort` |
| State | `dwState` | `dwState` |
| Owner | `dwOwningPid` | `dwOwningPid` |

- **Addresses** are 4 bytes, or 16 bytes as stored, as on Linux. The record
  keeps all 16 bytes with the IPv4 address in the first four.
- **Ports** are expected in the low 16 bits of the DWORD in network byte
  order. Check 2.
- **Scope IDs** of link-local IPv6 addresses are not exported by the record.

The `TCP_TABLE_OWNER_MODULE_*` classes return the same rows with a creation
time (`liCreateTimestamp`) appended. Its documentation ties it to the
"context bind" that created the connection. Check 3 establishes whether it
is populated.

### States

`MIB_TCP_STATE` maps to the Linux state numbers the record uses, by a table
and never by a numeric cast:

| Windows | Value | Linux `inet_diag` | Record value |
|---|---|---|---|
| `MIB_TCP_STATE_CLOSED` | 1 | `TCP_CLOSE` | 7 |
| `MIB_TCP_STATE_LISTEN` | 2 | `TCP_LISTEN` | 10 |
| `MIB_TCP_STATE_SYN_SENT` | 3 | `TCP_SYN_SENT` | 2 |
| `MIB_TCP_STATE_SYN_RCVD` | 4 | `TCP_SYN_RECV` | 3 |
| `MIB_TCP_STATE_ESTAB` | 5 | `TCP_ESTABLISHED` | 1 |
| `MIB_TCP_STATE_FIN_WAIT1` | 6 | `TCP_FIN_WAIT1` | 4 |
| `MIB_TCP_STATE_FIN_WAIT2` | 7 | `TCP_FIN_WAIT2` | 5 |
| `MIB_TCP_STATE_CLOSE_WAIT` | 8 | `TCP_CLOSE_WAIT` | 8 |
| `MIB_TCP_STATE_CLOSING` | 9 | `TCP_CLOSING` | 11 |
| `MIB_TCP_STATE_LAST_ACK` | 10 | `TCP_LAST_ACK` | 9 |
| `MIB_TCP_STATE_TIME_WAIT` | 11 | `TCP_TIME_WAIT` | 6 |
| `MIB_TCP_STATE_DELETE_TCB` | 12 | none | skipped, and counted |

A value outside the table maps to `TCP_CLOSE` and increments `state_unknown`,
as on macOS.

## The optional data source: per-connection statistics

`GetPerTcpConnectionEStats` and `GetPerTcp6ConnectionEStats` return one
category of a connection's extended statistics. There are nine categories:
SynOpts, Data, SndCong, Path, SendBuff, Rec, ObsRec, Bandwidth and FineRtt.
Each has up to three parts:

- **RW**, one byte, `EnableCollection`. `SetPerTcpConnectionEStats` writes it,
  and only an administrator can call that. Statistics are off by default.
- **ROS**, set when the connection is established and fixed afterwards.
- **ROD**, the counters and gauges, read at each poll.

A read can succeed while collection is off, so the collector checks
`EnableCollection` before it uses a category. Three consequences shape the
design:

1. **Counters begin when collection is enabled.** For a connection that was
   established earlier, bytes and segments are counted from that moment.
   The collector records when it enabled each connection, and the mapping
   treats the counters of such a connection as approximate.
2. **A connection disappears between the table read and the statistics
   read.** That is normal churn: the row is written from the table alone.
3. **Enabling is instrumentation, not tuning.** It changes no TCP behaviour.
   The collector enables only what it reads, does not disable what another
   program enabled, and leaves everything as it was when it exits.

The first implementation enables three categories, Data, SndCong and Path,
and adds the others once their behaviour is measured on a machine.

### Structures and sizes on amd64

| Structure | Size | Bytes |
|---|---|---|
| `TCP_ESTATS_DATA_ROD_v0` | 96 | `DataBytesOut`, `DataSegsOut`, `DataBytesIn`, `DataSegsIn`, `SegsOut`, `SegsIn`, `SoftErrors`, `SoftErrorReason`, `SndUna`, `SndNxt`, `SndMax`, `ThruBytesAcked`, `RcvNxt`, `ThruBytesReceived` |
| `TCP_ESTATS_SND_CONG_ROD_v0` | 88 | `SndLimTrans*`, `SndLimTime*`, `SndLimBytes*` for Rwin, Cwnd and Snd; `SlowStart`, `CongAvoid`, `OtherReductions`, `CurCwnd`, `MaxSsCwnd`, `MaxCaCwnd`, `CurSsthresh`, `MaxSsthresh`, `MinSsthresh` |
| `TCP_ESTATS_PATH_ROD_v0` | 160 | 40 ULONGs, from `FastRetran` and `Timeouts` to `SmoothedRtt`, `RttVar`, `MinRtt`, `CurRto`, `CurMss` and `SpuriousRtoDetections` |
| `TCP_ESTATS_SEND_BUFF_ROD_v0` | 32 | `CurRetxQueue`, `MaxRetxQueue`, `CurAppWQueue`, `MaxAppWQueue` |
| `TCP_ESTATS_REC_ROD_v0` | 72 | `CurRwinSent`, `LimRwin`, `CurAppRQueue`, `WinScaleSent` and others |
| `TCP_ESTATS_OBS_REC_ROD_v0` | 16 | `CurRwinRcvd`, `MaxRwinRcvd`, `MinRwinRcvd`, `WinScaleRcvd` |
| `TCP_ESTATS_FINE_RTT_ROD_v0` | 16 | `RttVar`, `MaxRtt`, `MinRtt`, `SumRtt`, in microseconds |
| `TCP_ESTATS_BANDWIDTH_ROD_v0` | 40 | `OutboundBandwidth`, `InboundBandwidth`, in bits per second |
| `TCP_ESTATS_SYN_OPTS_ROS_v0` | 12 | `ActiveOpen`, `MssRcvd`, `MssSent` |

`SIZE_T` is pointer-sized, and the widths differ inside one structure: in
the send-congestion structure `SndLimTimeRwin` is a 32-bit millisecond count
while `SndLimBytesRwin` is pointer-sized. The Go copies therefore mirror the
header field by field, with their sizes asserted at compile time and checked
against a C program on the first Windows machine.

### The test oracle

`SIO_TCP_INFO` returns `TCP_INFO_v0` for a socket the calling process owns:
`RttUs`, `MinRttUs`, `Cwnd`, `SndWnd`, `RcvWnd`, `BytesOut`, `BytesIn`,
`BytesRetrans` and `FastRetrans`, among others. It cannot read other
processes' sockets, so it is not a data source for the collector. It is the
oracle for the EStats checks: the test program owns one end of a connection,
reads both APIs on it, and compares.

## Architecture

The layout follows the macOS collector:

```text
cmd/xtcp2-win/            one poll per run, like xtcp2-mac: -count, -frequency, -marshal,
                         -dest, -capture and -replay
pkg/wintcp/
    table_windows.go     GetExtendedTcpTable: the size query, the retry, the two tables
    estats_windows.go    the EStats calls, per category
    process_windows.go   the process snapshot: PID to image file name and start time
    abi_windows.go       the structures above, with their sizes asserted
    decode.go            the pure table to record conversion, tested on Linux
    map.go               the EStats mapping, tested on Linux
    testdata/            captured tables and a replay sidecar
```

- **The pure half has no Windows imports.** It takes a snapshot of table
  rows and EStats values with a status for each category: not read, not
  enabled, read, or failed. It is tested on Linux with synthetic snapshots
  and with a capture from the first Windows machine.
- **Nothing is synthesized.** No Linux `inet_diag` or `tcp_info` structure is
  built. The translation reads the snapshot and writes the record.
- **The output is shared.** `pkg/recordfmt` produces JSON lines, CSV and
  ProtobufList exactly as for macOS, one `Envelope` per poll.
- **No daemon for the table.** Reading the table and the process list needs
  no privilege, so `xtcp2-win.exe` is run directly. EStats need an
  administrator; the first EStats work runs the command from an elevated
  prompt, and a service is a later decision.

## The mapping

The record has 122 payload fields. With the table alone, 7 are filled:
the family, state, two ports, two addresses and the cookie, plus the three
process fields from the process snapshot. The rest stay zero, which means
"not exported". With EStats enabled, 31 more can be filled: 23 from Data,
SndCong and Path, and 8 from the other categories.

Classes: **D** is direct after a unit conversion, **A** approximate, and
**U** unavailable. Every **D** is checked against `SIO_TCP_INFO` once on a
machine before it is relied on.

### From the table

| Record field | # | Source | Rule | Class |
|---|---|---|---|---|
| `inet_diag_msg_family` | 1001 | `ulAf` | `AF_INET` gives 2, `AF_INET6` gives 10 | D |
| `inet_diag_msg_state` | 1002 | `dwState` | The table above | D |
| `inet_diag_msg_socket_source_port`, `..._destination_port` | 1005, 1006 | `dwLocalPort`, `dwRemotePort` | Low 16 bits, network order | D |
| `inet_diag_msg_socket_source`, `..._destination` | 1007, 1008 | the address | 16 bytes, as on Linux | D |
| `inet_diag_msg_socket_cookie` | 1010 | | [Hashed identity](#identity-host-facts-and-the-cookie) | A |
| `proc_pid` | 303 | `dwOwningPid` | 0 for `TIME_WAIT` and for PID 0 | D |
| `inet_diag_msg_uid`, `inet_diag_msg_inode` | 1016, 1017 | | Windows has neither in the table | U |
| `inet_diag_msg_timer`, `inet_diag_msg_expires`, `inet_diag_msg_retrans` | 1003, 1013, 1004 | | No timer information | U |

### From EStats

| Record field | # | Source | Rule | Class |
|---|---|---|---|---|
| `tcp_info_rto` | 1215 | Path.`CurRto` | ms × 1000 | D |
| `tcp_info_rtt` | 1230 | Path.`SmoothedRtt` | ms × 1000 | D |
| `tcp_info_rttvar` | 1231 | Path.`RttVar` | ms × 1000 | D |
| `tcp_info_min_rtt` | 1246 | Path.`MinRtt` | ms × 1000; FineRtt has microseconds later | D |
| `tcp_info_snd_mss` | 1217 | Path.`CurMss` | bytes | D |
| `tcp_info_snd_cwnd` | 1233 | SndCong.`CurCwnd` | bytes ÷ MSS | A |
| `tcp_info_snd_ssthresh` | 1232 | SndCong.`CurSsthresh` | bytes ÷ MSS | A |
| `tcp_info_unacked` | 1219 | Data.`SndNxt` − `SndUna` | wrap-safe, ÷ MSS | A |
| `tcp_info_bytes_acked` | 1241 | Data.`ThruBytesAcked` | | D |
| `tcp_info_bytes_received` | 1242 | Data.`ThruBytesReceived` | | D |
| `tcp_info_bytes_sent` | 1255 | Data.`DataBytesOut` | | D |
| `tcp_info_segs_out`, `tcp_info_segs_in` | 1243, 1244 | Data.`SegsOut`, `SegsIn` | | D |
| `tcp_info_data_segs_out`, `tcp_info_data_segs_in` | 1248, 1247 | Data.`DataSegsOut`, `DataSegsIn` | | D |
| `tcp_info_total_retrans` | 1238 | Path.`PktsRetrans` | | D |
| `tcp_info_bytes_retrans` | 1256 | Path.`BytesRetrans` | | D |
| `tcp_info_dsack_dups` | 1257 | Path.`DsackDups` | | D |
| `tcp_info_retransmits` | 1203 | Path.`CurTimeoutCount` | An RTO backoff count, as on Linux | A |
| `tcp_info_reord_seen` | 1258 | Path.`NonRecovDaEpisodes` | Non-zero gives 1 | A |
| `tcp_info_busy_time` | 1250 | SndCong.`SndLimTimeRwin` + `Cwnd` + `Snd` | ms × 1,000,000 | A |
| `tcp_info_rwnd_limited` | 1251 | SndCong.`SndLimTimeRwin` | ms × 1,000,000 | A |
| `tcp_info_sndbuf_limited` | 1252 | SndCong.`SndLimTimeSnd` | ms × 1,000,000 | A |
| `tcp_info_delivery_rate` | 1249 | Bandwidth.`OutboundBandwidth` | bits per second ÷ 8 | A |
| `tcp_info_notsent_bytes` | 1245 | SendBuff.`CurAppWQueue` | | D |
| `inet_diag_msg_wqueue` | 1015 | SendBuff.`CurRetxQueue` + `CurAppWQueue` | | A |
| `inet_diag_msg_rqueue` | 1014 | Rec.`CurAppRQueue` | Unread bytes | A |
| `tcp_info_snd_wnd` | 1260 | ObsRec.`CurRwinRcvd` | bytes | D |
| `tcp_info_rcv_wnd` | 1261 | Rec.`CurRwinSent` | bytes | D |
| `tcp_info_snd_wscale`, `tcp_info_rcv_wscale` | 1207, 1208 | Rec.`WinScaleSent`, ObsRec.`WinScaleRcvd` | | D |
| `tcp_info_ca_state` | 1202 | | No Linux state in EStats | U |
| `tcp_info_options` | 1206 | | Timestamps are not exported outside `SIO_TCP_INFO` | U |
| `tcp_info_rcv_space`, `tcp_info_rcv_ssthresh` | 1237, 1229 | | | U |
| `sk_mem_info_*` | 1501–1509 | | `RcvBuf` is only in `SIO_TCP_INFO` | U |

Rules for the whole table:

- **A category that was not read, is not enabled or failed leaves its fields
  zero**, and the poll's log line says how many sockets lacked each category.
- **Counters of a connection enabled after it was established** are flagged
  approximate in the design and reported as measured; whether they start at
  enable time is check 5.
- **The time fields are milliseconds**, so `tcp_info_rtt` is a multiple of
  1000, where Linux reports microseconds.
- **Conversions use 64-bit intermediates** and a result that does not fit its
  field is written as zero, never wrapped.

## Identity, host facts and the cookie

Windows has no kernel address for a socket, so there is nothing to hash for
`inet_diag_msg_socket_cookie`. The cookie is instead a hash of what identifies
the connection on this boot: the boot identifier, then the creation timestamp
from the owner-module table when it is non-zero, otherwise the local and
remote addresses, ports and the PID. A result of 0 is written as 1, so 0 still
means "no identity". The cookie separates two connections that reused one
4-tuple only when the creation timestamp is available (check 3).

| Record field | Source |
|---|---|
| `platform` | `"windows"` |
| `kernel_version` | `RtlGetVersion`, as major, minor and build, for example `10.0.22631` |
| `hostname` | `GetComputerNameExW` with `ComputerNameDnsHostname` |
| `host_boot_id` | The `BootIdentifier` GUID of `NtQuerySystemInformation(SystemBootEnvironmentInformation)`; empty when refused. Check 7. |
| `timestamp_ns` | When the table was read |

Windows reports no socket timer, so `inet_diag_msg_timer` and
`inet_diag_msg_expires` are zero and no clock is needed.

## Process fields

The fields and their meaning on every system are defined in
[design-process-fields.md](design-process-fields.md). Windows fills all three
in stage 1, because each is cheap there:

- **PID.** `dwOwningPid` of the row.
- **Name and start time.** One Tool Help process snapshot per poll
  (`CreateToolhelp32Snapshot` with `TH32CS_SNAPPROCESS`) maps PID to the file
  name part of `szExePath`, and `GetProcessTimes` on a handle opened with
  `PROCESS_QUERY_LIMITED_INFORMATION` gives the start time. Its cost grows
  with the number of processes, not of connections. Check 13 measures it.
- **Names without a path.** The file name part only: `chrome.exe`, not
  `C:\Program Files\...\chrome.exe`, by the rule that a name is never a
  path.
- **PID 0 and PID 4.** They have no entry in the snapshot, and are reported
  as `System Idle Process` and `System`, as Task Manager names them.
- **A start time that cannot be read.** Zero, with the PID and name kept.
- **`TIME_WAIT` rows.** They have PID 0 and no process fields.

An accepted connection reports the process that accepted it. Check 12
confirms that on the machine.

## Build, CI and running it

The collector is pure Go with no cgo and is cross-compiled on Linux:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/xtcp2-win
```

- **Nix.** `packages.x86_64-windows.xtcp2-win`, beside the macOS binaries in
  `nix/binaries.nix`, so the flake builds it on Linux.
- **Linux CI.** `lint-baseline` gains `go vet` with `GOOS=windows` for
  `pkg/wintcp` and `cmd/xtcp2-win`, and a cross-build check. The pure tests
  run with the other Go tests.
- **The ABI table test.** The Go copies of the Windows structures are checked
  against the Windows headers by one table-driven test,
  `pkg/wintcp/abi_table_test.go`. Each row has a `description`, a Go structure
  and field, the C structure and field it mirrors, and `expected`: the field's
  offset, or for one row per structure its size. For every row the test checks
  that `unsafe.Offsetof` on the Go copy equals `expected`, and that the C
  compiler agrees: it writes one `_Static_assert` per row into a small C
  program and compiles it. A wrong row fails to compile and names its
  description. The rows cover the four kinds of case: every field
  (positive), a row with a deliberately wrong value that must fail
  (negative), the first and last field and the exact size of each structure,
  including trailing padding (boundary), and fields of different widths side
  by side (corner).
- **The compiler comes from the flake.** `pkgs.pkgsCross.mingwW64.stdenv.cc`
  in the locked nixpkgs is `x86_64-w64-mingw32-gcc-wrapper-16.2.0`, the
  headers and compiler these sizes were checked with. A `wintcp-abi` check
  in `nix/checks/` puts it on `PATH` and does not allow the C half to be
  skipped. Outside nix, `go test` skips only the C half when the compiler is
  absent, and says so.
- **Windows CI.** A GitHub-hosted `windows-latest` runner runs the Windows
  tests that need no elevation. Tests that enable EStats skip themselves
  when the process is not elevated.
- **On the machine.** Copy `xtcp2-win.exe` and run it from PowerShell; no
  install, no service and no listener. A scheduled task for periodic
  capture is a later step with its own document.

## Privacy

A record names the host, the process that owns each socket, and every peer
that host talks to. That is more revealing than the Linux daemon's output,
which is from servers. The command therefore exports nothing by itself: it
writes to standard output or to `-dest file:<path>`, and what happens to that
file is the operator's decision. The first machine it runs on is a borrowed
laptop: a separate account, test traffic only, and local files removed
afterwards.

## Checks to run on a Windows machine

The first machine is a Windows 11 Home laptop. Each check has an expected
answer; a different answer changes the design, and the result is recorded in
the [progress document](progress-windows-tcp-collection.md).

| # | Check | How | Expected |
|---|---|---|---|
| 1 | Does `TCP_TABLE_OWNER_PID_ALL` list listeners and `TIME_WAIT` rows, for both families? | One poll against `Get-NetTCPConnection` | Yes, with PID 0 on `TIME_WAIT` rows |
| 2 | Port byte order | A connection to a known port | Low 16 bits, network order |
| 3 | Is `liCreateTimestamp` populated on this edition? | One read of the owner-module class | A FILETIME per connection |
| 4 | Does an unprivileged caller see every row and every PID? | The same poll as a standard user and as administrator | The same rows |
| 5 | EStats without elevation, and before enabling | Read Data, SndCong and Path on a test connection | `EnableCollection` FALSE and the values to be ignored |
| 6 | Units, against `SIO_TCP_INFO` on a socket the test owns | Compare `SmoothedRtt` with `RttUs`, `CurCwnd` with `Cwnd` | Equal within a millisecond |
| 7 | The boot identifier from a standard user | `NtQuerySystemInformation`, class 90 | A GUID, the same after every poll |
| 8 | Process names without elevation | A Tool Help snapshot | Most names present; system processes possibly blank |
| 9 | Which EStats categories this Windows version supports | Read each category | Data, SndCong and Path at least |
| 10 | Agreement with the system's own tools | Compare one poll with `netstat -ano` | Same endpoints, states and PIDs |
| 11 | Offload effects on counters | Compare `SegsOut` with a packet capture of one transfer | Equal within resegmentation |
| 12 | Which process an accepted connection reports | A listener in one process, accepted in another | The accepting process's PID |
| 13 | The cost of the process snapshot | Time one Tool Help snapshot on the laptop | A few milliseconds |

## References

- `GetExtendedTcpTable`: <https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getextendedtcptable>
- `MIB_TCPROW_OWNER_PID`: <https://learn.microsoft.com/en-us/windows/win32/api/tcpmib/ns-tcpmib-mib_tcprow_owner_pid>
- `MIB_TCP6ROW_OWNER_PID`: <https://learn.microsoft.com/en-us/windows/win32/api/tcpmib/ns-tcpmib-mib_tcp6row_owner_pid>
- `MIB_TCPROW_OWNER_MODULE`: <https://learn.microsoft.com/en-us/windows/win32/api/tcpmib/ns-tcpmib-mib_tcprow_owner_module>
- `TCP_TABLE_CLASS`: <https://learn.microsoft.com/en-us/windows/win32/api/iprtrmib/ne-iprtrmib-tcp_table_class>
- `SetPerTcpConnectionEStats`: <https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-setpertcpconnectionestats>
- `GetPerTcpConnectionEStats`: <https://learn.microsoft.com/en-us/windows/win32/api/iphlpapi/nf-iphlpapi-getpertcpconnectionestats>
- EStats structures: <https://learn.microsoft.com/en-us/windows/win32/api/tcpestats/>
- `TCP_INFO_v0`: <https://learn.microsoft.com/en-us/windows/win32/api/mstcpip/ns-mstcpip-tcp_info_v0>
- Go bindings to build on: <https://pkg.go.dev/golang.org/x/sys/windows>
