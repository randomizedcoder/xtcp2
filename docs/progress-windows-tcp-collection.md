# Progress: Windows TCP collection for xtcp2

Status: **design proposed, implementation not started** (2027-01-02).

The design is [design-windows-tcp-collection.md](design-windows-tcp-collection.md),
the order of work is [plan-windows-tcp-collection.md](plan-windows-tcp-collection.md),
and the record change they depend on is
[design-process-fields.md](design-process-fields.md).

## Pull requests

| PR | Name | Status | Branch, PR | Notes |
|---|---|---|---|---|
| 1 | Process fields in the shared record | Not started | | |
| 2 | Linux process scan | Not started | | |
| 3 | Windows TCP table (`pkg/wintcp`, `-dump`) | Not started | | Needs the Windows machine |
| 4 | Windows records (`cmd/xtcp2-win`) | Not started | | |
| 5 | EStats, Data, SndCong and Path | Not started | | Needs an administrator account |
| 6 | EStats, remaining categories | Not started | | |
| 7 | Windows service | Not started | | |

## Checks on the Windows machine

None has run. The expected answers and the methods are in the design's
[checks section](design-windows-tcp-collection.md#checks-to-run-on-a-windows-machine).
Record the measured answer here; a different answer changes the design
before the next PR starts.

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

## What is established so far

| Date | Finding | How it was established |
|---|---|---|
| 2027-01-02 | `GetExtendedTcpTable`'s `BASIC_*` table classes are unsupported with `AF_INET6`; they return `ERROR_NOT_SUPPORTED` | Microsoft's page for the function |
| 2027-01-02 | Every EStats member the design names exists, and the nine structures have the sizes the design lists, on amd64 | A C program with `_Static_assert` compiled for mingw-w64 14.0.0 |
| 2027-01-02 | Enabling EStats is limited to administrators; data is valid only when `EnableCollection` is TRUE | Microsoft's pages for `SetPerTcpConnectionEStats` and `GetPerTcpConnectionEStats` |
| 2027-01-02 | `golang.org/x/sys/windows` v0.49.0 binds none of `GetExtendedTcpTable`, the EStats functions or their structures; the collector declares them itself | The module source in the Go module cache |
| 2027-01-02 | macOS has the owning PID in the kernel's socket list: `so_last_pid` was set on all 105 sockets of one poll, `so_e_pid` on none | A poll on macOS 27.3.1 |
| 2027-01-02 | An unprivileged `proc_pidinfo` call names only the caller's own processes; root's are refused with `EPERM` | A probe program on macOS 27.3.1 |
| 2027-01-02 | Linux has no PID in `inet_diag`; the development host has 867 processes, 8,849 descriptors and 1,553 sockets | Reading the kernel's header and a sweep of `/proc` |

## Decisions

| Date | Decision | Where |
|---|---|---|
| 2027-01-02 | Process fields go into the record first, as `proc_pid` 330, `proc_name` 331 and `proc_start_time_ns` 332. No schema epoch bump. | design-process-fields.md |
| 2027-01-02 | The Windows collector is `cmd/xtcp2-win` with its library in `pkg/wintcp`, the layout of the macOS collector. | design-windows-tcp-collection.md |
| 2027-01-02 | The TCP table comes first and needs no privilege. EStats come second, elevated, three categories before the rest. | design-windows-tcp-collection.md |
| 2027-01-02 | A field the system does not supply stays zero. A read that failed is never written as a measured zero. | design-windows-tcp-collection.md |
| 2027-01-02 | On Windows the cookie is a hash of the boot identifier and the connection's identity, because Windows has no kernel socket address. | design-windows-tcp-collection.md |

## Open questions

1. Field names: `proc_pid` or the record's `enrich_socket_owner_pid` style.
2. Is the Linux process scan on by default?
3. Is the macOS daemon's name lookup for root's processes in PR 1 or a later PR?
4. When is the Windows machine available, and does it have an administrator account for PR 5?
