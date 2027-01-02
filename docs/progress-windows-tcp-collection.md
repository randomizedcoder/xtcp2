# Progress: Windows TCP collection for xtcp2

Status: **designs proposed, implementation not started** (2027-01-02).

This document tracks the work end to end: the process fields, the Linux scan,
the macOS daemon change and the Windows collector. The designs are
[design-windows-tcp-collection.md](design-windows-tcp-collection.md),
[design-process-fields.md](design-process-fields.md) and
[design-linux-proc-scan.md](design-linux-proc-scan.md), and the order of work
is in [plan-windows-tcp-collection.md](plan-windows-tcp-collection.md).

## Pull requests

| PR | Name | Status | Branch, PR | Notes |
|---|---|---|---|---|
| 1 | Process fields in the record, and the macOS PID | In review, 2027-01-02 | `feat/record-process-fields`, #563 | Design in #561; the fields take slots 303–305 |
| 2 | Windows TCP table (`pkg/wintcp`, ABI table test, `-dump`) | Not started | | Needs the Windows machine for one day |
| 3 | Windows records (`cmd/xtcp2-win`) | Not started | | |
| 4 | Linux process scan, off by default | Not started | | Needs its performance tests |
| 4b | Linux process scan on by default | Not started | | After the ten budgets pass |
| 5 | macOS names through `xtcp2-macd` | Not started | | |
| 6 | EStats: Data, SndCong and Path | Not started | | Needs an administrator account |
| 7 | EStats: remaining categories | Not started | | |
| 8 | Windows service | Not started | | |

## Checks on the Windows machine

None has run. The methods and expected answers are in the
[Windows design](design-windows-tcp-collection.md#checks-to-run-on-a-windows-machine).
Record the measured answer here; a different answer changes the design
before the next pull request starts.

| # | Check | Answer expected | Measured | Design changed |
|---|---|---|---|---|
| 1 | Listeners and `TIME_WAIT` rows, both families | Yes, PID 0 on `TIME_WAIT` | Not run | |
| 2 | Port byte order | Low 16 bits, network order | Not run | |
| 3 | `liCreateTimestamp` populated | A FILETIME per connection | Not run | |
| 4 | An unprivileged caller sees every row | Same rows as administrator | Not run | |
| 5 | EStats before enabling, and without elevation | `EnableCollection` FALSE | Not run | |
| 6 | EStats units against `SIO_TCP_INFO` | Equal within a millisecond | Not run | |
| 7 | Boot identifier from a standard user | A GUID, stable | Not run | |
| 8 | Process names without elevation | Most present | Not run | |
| 9 | EStats categories on this Windows version | Data, SndCong and Path at least | Not run | |
| 10 | Agreement with `netstat -ano` | Same endpoints and PIDs | Not run | |
| 11 | Offload effects on segment counters | Equal within resegmentation | Not run | |
| 12 | Which process an accepted connection reports | The accepting process | Not run | |
| 13 | The cost of the process snapshot | A few milliseconds | Not run | |

## Linux scan performance budgets

None has been measured. The method for each is in the
[scan design](design-linux-proc-scan.md#performance-testing). Record the
measured value with the host and the date.

| # | Budget | Target | Measured | Host, date |
|---|---|---|---|---|
| B1 | Cost per descriptor read | at most 5 µs | Not measured | |
| B2 | One scan of the development host | at most 50 ms | Not measured | |
| B3 | One scan of 100,000 descriptors | at most 0.5 s | Not measured | |
| B4 | CPU averaged over time | at most 0.1% of one core | Not measured | |
| B5 | Memory | at most 64 bytes per socket, plus 1 MiB | Not measured | |
| B6 | Poll latency, scan on against off | Within run-to-run noise | Not measured | |
| B7 | Memory after 24 hours | No growth | Not measured | |
| B8 | A scan during churn | At most three times B2 | Not measured | |
| B9 | The first scan, cold cache | At most twice B2 | Not measured | |
| B10 | A scan cut short by the budget | Usable map, reported | Not measured | |

## What is established so far

| Date | Finding | How it was established |
|---|---|---|
| 2027-01-02 | `GetExtendedTcpTable`'s `BASIC_*` table classes are unsupported with `AF_INET6`; they return `ERROR_NOT_SUPPORTED` | Microsoft's page for the function |
| 2027-01-02 | Every EStats member the design names exists, and the nine structures have the sizes the design lists, on amd64 | A C program with `_Static_assert` compiled for mingw-w64 14.0.0 |
| 2027-01-02 | The flake's locked nixpkgs supplies that compiler: `pkgs.pkgsCross.mingwW64.stdenv.cc` is `x86_64-w64-mingw32-gcc-wrapper-16.2.0`, the one the checks were compiled with | `nix eval` on the flake's `nixpkgs` input |
| 2027-01-02 | Within one EStats structure the widths differ: `SndLimTimeRwin` is 32 bits and `SndLimBytesRwin` 64, so a Go copy must mirror the header field by field | The compiler's `offsetof` values |
| 2027-01-02 | Enabling EStats is limited to administrators; data is valid only when `EnableCollection` is TRUE | Microsoft's pages for `SetPerTcpConnectionEStats` and `GetPerTcpConnectionEStats` |
| 2027-01-02 | `golang.org/x/sys/windows` v0.49.0 binds none of `GetExtendedTcpTable`, the EStats functions or their structures; the collector declares them itself | The module source in the Go module cache |
| 2027-01-02 | macOS has the owning PID in the kernel's socket list: `so_last_pid` was set on all 105 sockets of one poll, `so_e_pid` on none | A poll on macOS 27.3.1 |
| 2027-01-02 | An unprivileged `proc_pidinfo` call names only the caller's own processes; root's are refused with `EPERM` | A probe program on macOS 27.3.1 |
| 2027-01-02 | Linux has no PID in `inet_diag`; the development host has 867 processes, 8,849 descriptors and 1,553 sockets | Reading the kernel's header and a sweep of `/proc` |
| 2027-01-02 | Filtering the scan by the socket's UID would miss a socket-activated service, whose socket is created by root and held by another user | Following the `idiag_uid` and `/proc` rules through that case |

## Decisions

| Date | Decision | Where |
|---|---|---|
| 2027-01-02 | Process fields go into the record first, with short names: `proc_pid` 303, `proc_name` 304 and `proc_start_time_ns` 305. No schema epoch bump. | design-process-fields.md |
| 2027-01-02 | The schema is changed once, in PR 1: the three fields cover every later stage. Windows fills the name and start time in PR 3; macOS adds the PID in PR 1. | design-process-fields.md |
| 2027-01-02 | One meaning on every system; the two real differences, accepted connections and shared sockets, are recorded. | design-process-fields.md |
| 2027-01-02 | Work is staged: what is free first, the Linux scan second, macOS names third. | design-process-fields.md |
| 2027-01-02 | `xtcp2-macd` is extended to resolve PIDs for the collector. | design-process-fields.md |
| 2027-01-02 | The Linux scan has its own design, runs outside the poll, visits every process, and is off by default until its ten performance budgets pass. | design-linux-proc-scan.md |
| 2027-01-02 | The Windows collector is `cmd/xtcp2-win` with its library in `pkg/wintcp`, the layout of the macOS collector. | design-windows-tcp-collection.md |
| 2027-01-02 | The TCP table comes first and needs no privilege. EStats come second, elevated. | design-windows-tcp-collection.md |
| 2027-01-02 | A field the system does not supply stays zero. A read that failed is never written as a measured zero. | design-windows-tcp-collection.md |
| 2027-01-02 | On Windows the cookie is a hash of the boot identifier and the connection's identity, because Windows has no kernel socket address. | design-windows-tcp-collection.md |
| 2027-01-02 | The Windows ABI is checked by one table-driven test, compiled with the mingw-w64 toolchain the flake supplies. | design-windows-tcp-collection.md |

## Open questions

1. When is the Windows machine available, and does it have an administrator account for PR 6?
2. Is a host with more than 5,000 processes available for the large-host measurement in PR 4?
3. When is the Mac available for the timing of the daemon request in PR 5?
