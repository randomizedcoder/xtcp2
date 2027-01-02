# Design: the Linux process scan (`/proc/<pid>/fd`)

Status: **proposed** 2027-01-02, not implemented. It is stage 2 of
[process identity in the record](design-process-fields.md), which defines the
three fields and their meaning on every system. This document covers the one
expensive part of that work, so it is mostly about cost: how the scan is
bounded, and how that is tested.

The scan is delivered switched off (`-procScan`). It becomes the default when
the performance tests in this document pass.

## Table of contents

- [Why there is a scan](#why-there-is-a-scan)
- [What it produces](#what-it-produces)
- [The scan, step by step](#the-scan-step-by-step)
- [Where the cost is, and what bounds it](#where-the-cost-is-and-what-bounds-it)
- [Correctness](#correctness)
- [Flags and metrics](#flags-and-metrics)
- [Performance testing](#performance-testing)
- [Tests](#tests)
- [Alternatives considered](#alternatives-considered)

## Why there is a scan

Linux reports which user owns a TCP socket (`inet_diag_msg_uid`) and which
inode it is (`inet_diag_msg_inode`), and no process. No other API reports the
process either. The only source is `/proc`: a socket held by a process
appears in `/proc/<pid>/fd` as a link whose target is `socket:[<inode>]`. The
scan matches that inode against the inode the record already carries.

`ss -p` finds the same information the same way. The difference is that
`xtcp2` runs all the time, so the scan has to be cheap enough to repeat.

## What it produces

An inode-to-process map:

| Key | Value |
|---|---|
| Socket inode | PID, short name (`comm`), process start time in nanoseconds |

- One map is published at a time. A poll reads the map that is current when
  it starts and finishes with it, even if a newer one is published meanwhile.
- The map has one entry per socket that has an owner, so its size grows with
  the number of sockets, not with the number of descriptors. A host with
  50,000 sockets has a map of a few megabytes at most.
- The map also records when its scan started and ended, for metrics.

A poll uses the map with one lookup per record, by `inet_diag_msg_inode`. A
socket with inode 0, which `inet_diag` reports for a `TIME_WAIT` connection,
is not looked up.

## The scan, step by step

One background goroutine runs the scan; a poll never runs it.

1. **List the processes.** The numeric entries of `/proc`. The scan shares
   the `/proc` root with namespace discovery (`procRoot` in `pkg/xtcp`), and
   nothing else: that walk reads one link per process, this one reads up to
   one link per descriptor.
2. **For each process, list its descriptors.** One directory listing of
   `/proc/<pid>/fd`.
3. **Read each descriptor's link.** One `readlinkat` per descriptor. A link
   of the form `socket:[<inode>]` whose inode is wanted is recorded; every
   other link, a pipe, a file, an anonymous inode, is forgotten at once.
4. **Read the process once.** The first socket found in a process triggers
   one read of `comm` for the name and one of `stat` for the start time. A
   process with fifty sockets is read once, not fifty times.
5. **Publish.** The finished map replaces the current one in a single
   pointer store.

The whole scan is sequential. It takes no lock that a poll also takes.

### Which inodes are wanted

After the first poll, the daemon keeps the set of socket inodes from its
latest poll of every network namespace it polls, and the scan records only
those. Before the first poll there is no set, so the first scan records every
socket it finds, and the next scan trims the map.

The set bounds the map's size. Without it, every UNIX-domain and netlink
socket on the host would be kept as well, because they appear as
`socket:[inode]` links too. It does not reduce the number of links read.

### When it runs

- **Interval.** A new scan starts `-procScanInterval` after the previous one
  finished, 60 s by default. A slow scan therefore cannot overlap itself.
- **First scan.** It starts with the daemon, before the first poll, so that
  early records already carry PIDs.
- **Shutdown.** A scan in progress is cancelled when the daemon stops.

## Where the cost is, and what bounds it

The cost is one system call per descriptor on the host. Everything else is
small:

| Step | Cost per | Grows with |
|---|---|---|
| List processes | 1 directory read | processes |
| List descriptors | 1 directory read | processes |
| Read links | 1 `readlink` each | **descriptors** |
| Read the process | 2 file reads | processes that own a socket |
| Publish | 1 pointer store | scans |

On the development host there are 867 processes, 8,849 descriptors and 1,553
sockets. A `readlink` costs on the order of a microsecond, so a scan there is
expected to take tens of milliseconds. That is measured before anything else.

Four things bound the cost, and none of them skips work:

1. **The interval.** A scan every 60 s costs its duration divided by 60 s. A
   50 ms scan is 0.08% of one core, averaged.
2. **A time budget per scan.** If a scan reaches `-procScanBudget` (5 s by
   default), it stops and publishes what it has, and a metric says that it
   was cut short. This protects very large hosts and slow or overloaded ones.
3. **Bounded memory.** Only wanted inodes are kept.
4. **A low priority.** The scan's thread runs at the lowest nice value the
   process is allowed, so that it yields to the poll.

No process is skipped. The next section explains why.

## Correctness

- **Every process is visited.** Scanning only processes that run as the
  socket's user would be cheaper and is wrong. A socket-activated service's
  listener is created by root and held by a service running as another user.
  Its socket reports UID 0, and the service is the owner to report.
- **A stale map cannot attribute a socket to the wrong process.** Linux gives
  socket inodes from a counter that does not reuse a number until it wraps.
  `inet_diag` reports the low 32 bits. Even at 10,000 new sockets a second
  those take about five days to wrap, far longer than one interval.
- **A socket with no owner yet.** A socket created after the last scan has no
  PID for at most one interval. The row is written with the PID empty, which
  is the record's meaning for "not exported".
- **A process that exits during the scan.** Its directory listing or links
  fail with `ENOENT`. The process is skipped and counted. It is normal on a
  busy host, and it is not an error.
- **A process the collector may not read.** `xtcp2` runs as root. If it does
  not, the descriptors of other users' processes fail with `EACCES`; the
  process is skipped and counted, and the metric makes the gap visible.
- **A socket held by several processes.** After a fork, parent and child hold
  the same descriptor, and for a socket-activated service PID 1 and the
  service both hold the listener. The owner is the holder with the lowest
  PID other than 1, and PID 1 only when it is the only holder.
- **Namespaces.** PIDs are the host's PIDs, as `/proc` numbers them, for
  sockets in every network namespace. A socket inside a container is
  reported with the container process's host PID.
- **The start time.** `stat` field 22 is in clock ticks since boot. The scan
  reads the boot time from `btime` in `/proc/stat` once, and writes
  nanoseconds since the epoch.

## Flags and metrics

| Flag | Default | Meaning |
|---|---|---|
| `-procScan` | `false` | Run the scan. Becomes `true` when the performance tests pass. |
| `-procScanInterval` | `60s` | Time between the start of one scan and the start of the next. |
| `-procScanBudget` | `5s` | Stop a scan after this long and publish what it has. |

Metric names follow the daemon's existing naming. The scan reports:

| Metric | Use |
|---|---|
| Scans started, scans cut short by the budget | Is the budget being hit? |
| Scan duration | Against the budgets below |
| Descriptors read, sockets matched | The unit cost, and the map's size |
| Processes skipped for `ENOENT` and for `EACCES` | Churn, and a collector without root |
| Sockets with a PID, as a share of those with an inode | Coverage. Should be close to all of them |

Each scan also writes one log line at debug level with the same numbers.

## Performance testing

The scan merges switched off. Switching it on by default is earned by
measurement, in this order.

### Budgets

These are proposed targets. A measurement that misses one changes the design
or the interval, and the reason is recorded in the
[progress document](progress-windows-tcp-collection.md), which tracks this
work end to end.

| # | Budget | Target |
|---|---|---|
| B1 | Cost per descriptor read, in the benchmark | at most 5 µs |
| B2 | One scan of the development host (8,849 descriptors) | at most 50 ms |
| B3 | One scan of a synthetic host with 100,000 descriptors | at most 0.5 s |
| B4 | CPU averaged over time, at the default interval | at most 0.1% of one core |
| B5 | Memory | at most 64 bytes per socket in the map, plus 1 MiB |
| B6 | Poll latency with the scan on against off | the 50th and 99th percentiles within run-to-run noise |
| B7 | Memory after 24 hours with the scan on | no growth |
| B8 | One scan while 100 processes exit per second | at most three times B2, and no error |
| B9 | The first scan, with a cold page cache | at most twice B2 |
| B10 | A scan cut short by the budget | publishes a usable map and reports that it was cut |

B6 is the one that matters most: the scan must not slow a poll down. B8 and
B9 are the cases a quiet desktop never shows and a busy server has all day.

### Method

1. **Unit cost.** A Go benchmark runs the scan over a synthetic `/proc` tree
   in a temporary directory, with 1,000, 10,000 and 100,000 descriptors, half
   of them sockets. It reports nanoseconds per descriptor read (B1, B3). It
   runs in the normal test suite, so a regression is seen in every change.
2. **A real host.** The same benchmark runs against the real `/proc` when
   the tests run as root (B2). It is skipped otherwise, and the nix check
   that runs it as root does not allow the skip.
3. **A/B in the soak harness.** The daemon runs twice in the QEMU microVM
   harness described in
   [stability-testing.md](stability-testing.md), once with the scan off and
   once with it on at the default interval, for 24 hours each with the
   normal stability load. The comparison covers poll latency (B6), CPU (B4),
   memory (B5, B7) and every existing stability result, which must not
   change.
4. **Churn.** A test process forks and exits children at 100 per second
   while a scan runs, in the microVM (B8).
5. **Cold start.** The microVM starts with the scan on and its first scan is
   timed before anything else has read `/proc` (B9).
6. **Large hosts.** If a host with more than 5,000 processes is available, B2
   is measured on it as well. Otherwise the synthetic tree stands in, and
   the budget flag protects real hosts.

Benchmarks are compared with `benchstat` and the numbers are kept in the
progress document with the date and the host.

### Gate

The scan becomes the default when B1 to B10 pass on the development host and
in the microVM harness, with the two 24-hour runs complete. Until then it is
opt-in, and a user who turns it on sees the scan's metrics.

## Tests

Every test is table-driven. Each row has a `description`, an input built
from a synthetic `/proc` tree, and `expected`: the map the scan must produce,
or the error it must report. The four kinds of case are all present.

| Kind | Description | Expected |
|---|---|---|
| Positive | A socket held by one process | PID, name and start time of that process |
| Positive | Two sockets held by one process | Both mapped; `comm` and `stat` read once |
| Positive | A listener held by PID 1 and by a service | The service's PID |
| Positive | A listener held by PID 1 alone | PID 1 |
| Negative | A process with no sockets | Nothing recorded |
| Negative | A descriptor that is a pipe, a file or an anonymous inode | Ignored |
| Negative | A socket whose inode is not wanted | Not recorded, and the map stays small |
| Negative | Inode 0 (`TIME_WAIT`) | Never looked up |
| Negative | A process directory unreadable (`EACCES`) | Skipped and counted; no error |
| Negative | A link that fails with `ENOENT` | Skipped and counted; no error |
| Boundary | A name of exactly 15 bytes | All 15 bytes kept |
| Boundary | A name of 15 bytes that ends in the middle of a UTF-8 character | The incomplete sequence dropped |
| Boundary | Start time of 0 ticks | The boot time, which is not zero |
| Boundary | An inode of 2³²−1 | Matched on its low 32 bits |
| Boundary | A scan that reaches its budget | Partial map published; cut-short metric incremented |
| Boundary | A scan that ends exactly one interval before the next starts | No overlap; the next starts |
| Corner | A process that exits between listing and reading | Skipped; no error |
| Corner | A descriptor closed between listing and reading | Skipped; no error |
| Corner | A socket held by a parent and a forked child | The parent, which has the lower PID |
| Corner | A socket passed to a process of another user | That process, because every process is visited |
| Corner | An empty `/proc` | An empty map, and no error |
| Corner | The map replaced while a poll is reading it | The poll finishes on the map it started with |

## Alternatives considered

| Option | Why not |
|---|---|
| Scan inside each poll | The poll's duration would grow with the size of the host. |
| Scan only processes running as the socket's user | Misses the socket-activated service, whose socket is created by root and held by another user. |
| Run `ss -p` and parse its output | The same scan, plus a process launch and text parsing, and a dependency on iproute2's output format. |
| An eBPF program that records the PID when a socket is created | Needs a BPF loader, a privilege model and kernel-version testing, for the same result. A later optimisation if the scan proves too slow on large hosts. |
| `fanotify` or `inotify` on `/proc` | Neither reports descriptor creation for other processes' sockets. |
| Cache the descriptor listing per process and re-read only when it changes | No cheap signal says when a process's descriptor table changed. |
