# goip parity: a concurrent matrix

**Status: phase 1 is built: the row loop runs in the guest, one row at a time. No
worker is built yet.** Results and progress:
[goip-parity-workers-status.md](goip-parity-workers-status.md).

The full parity matrix took about 8 hours when this was written, and takes about
2 since the cache fix in #533. One VM runs one row at a
time. This document proposes a work queue and a configurable number of workers
inside that VM, each in its own namespaces.

## Summary

- **The idea holds.** Netlink sockets, interface indexes and the `nlmon` tap are
  all per network namespace, so two workers cannot appear in each other's
  captures.
- **A network namespace alone is not enough.** Rows also share names in
  `/run/netns`, files in `/tmp`, and `/proc`. Each worker needs a private
  **network, mount and PID** namespace. The rows then run unchanged.
- **Workers could not come first.** Every step used to be typed into one serial
  console, so N workers would have queued for it. Phase 1 moved the row loop into
  the guest. What that alone saves is in the
  [status](goip-parity-workers-status.md#phase-1-the-guest-runner).
- **The target is 10 workers, on the second host `l2`**, with 4 as a step on the
  way. `l2` has the CPUs for it. Kernel work that is serialized across all
  namespaces could have stopped x10, but 10 copies of a 111-row sample reached 8.5
  times the throughput of one. Two VMs with 5 workers each stay the fallback.
- **The verdict must not change.** One worker stays the reference, and a
  concurrent run counts as a gate only after it has matched the serial verdict
  row for row.

## How a run worked before phase 1

```
host                                      guest (2 vCPUs, 1 GiB)
goip-parity.exp  -- serial console -->    xtcp2-nlcap: make netns, capture, wait
  one step, wait, next step               ip, then goip, then ip again
                 <-- tar over serial --   goip-parity compare (once, at the end)
```

- The table comes from `goip-parity commands`. Each row is captured three times,
  back to back: `ip_a`, `goip`, `ip_b`. The two `ip` runs show what changes by
  itself.
- Read rows with no setup share the namespace `goipp`. All other rows use
  `goipw`; write and monitor rows rebuild it for every side.
- Table order matters: some kernel modules change what later rows print, so
  those rows come last.

| Table (W21) | Rows |
|---|---:|
| route writes | 2662 |
| route reads | 883 |
| generic netlink writes / reads | 116 / 101 |
| xfrm writes / reads | 69 / 36 |
| **Total** | **3867** |

3314 rows have a setup. Over all sides that is 59,365 setup steps, up to 132 in
one row.

## Where the time goes

> **Corrected 2026-12-29.** The figures below are from before #533. The main cause
> was not the serial console: the guest read `/nix/store` over 9p without a cache,
> so each program start went back to the host. The console is about a quarter of
> what is left. See the [status doc](goip-parity-workers-status.md#phase-0-results).

Measured from the pcap timestamps of the last complete run (W20, 28,358 s from
first to last capture) and by watching the W21 run.

| Measurement | Value |
|---|---|
| `ip` and `goip` exchanging netlink messages, all 10,150 captures | 8 s in total |
| Write side, time to the next side | about 2.00 s + 0.138 s per setup step |
| Read side, time to the next side (median) | 0.83 s |
| Slowdown from the start to the end of the table | none seen |
| Waiting for link state to settle, first 8,450 waits | 749 s; 8,069 waits took 0 s |
| Guest vCPUs during a slow row | 10–17% of a CPU each |
| QEMU's main thread | 83% of a CPU over the run |

So nearly all of the time is overhead around the commands, and the guest is
mostly idle during it. The busy QEMU main thread suggests the serial console,
but that is **not proven**. How the 2.00 s and the 0.138 s divide between
console, process starts and kernel waits is the first thing to measure
(phase 0).

A perfect split of 28,358 s would be about 2 h on 4 workers and 47 min on 10.
Those are limits, not forecasts.

## What collides, and what does not

### Already separate in each network namespace

Netlink sockets and port ids, the `nlmon` tap, interface indexes, namespace ids,
routes, rules, addresses, and links.

### Separate only with a mount or PID namespace too

| Shared today | Example | Fix |
|---|---|---|
| Names in `/run/netns` | every write row uses `goipw`; `netns list` rows print every name | private mount namespace with its own `/run/netns` |
| Fixed paths | `/tmp/nlcap*`, `/run/goip-parity-mon`, `/run/tnlholder.py` | private `/tmp`; private mounts for those `/run` paths |
| All processes | `ip tuntap show` reads every `/proc/PID/fd`; `netns pids`; `netns identify 1` | private PID namespace with its own `/proc` |
| Helpers stopped in bulk | `tunhold-stop` ends all holders | follows from the two above |

`vrf pids` reads the cgroup tree, which none of these separates. Those rows need
a check: either a cgroup namespace or the exclusive group below.

### Shared by the whole kernel

No namespace helps here, so the scheduler has to.

| Shared | Effect | Handling |
|---|---|---|
| Loaded modules | a module loaded for one row changes another's output (`mpls_router` adds MPLS entries); generic netlink family ids depend on load order | barriers, see "Order" |
| Neighbor tables, before 7.4 | entry counts and statistics in `ip ntable show` are totals for all namespaces. Per namespace since `cda2962b6e2b` (7.4-rc1), which the VM's kernel predates | exclusive group: 19 table rows involve `ntable` |
| `ip monitor`'s first namespace query | can fail while other rows add and delete namespaces ([NS1](upstream/kernel-getnsid-einval-under-netns-churn.md)), found on the capture workbench | exclusive group: 32 monitor and monitor-file rows |
| Sysctls that exist only in the first namespace | `net.core.fb_tunnels_only_for_init_net` | set once, before workers start |
| `rtnl_mutex` | one lock for almost all link and address changes; per-namespace RTNL is still a debug option | limits speedup |
| Namespace teardown | one worker thread in the kernel, with RCU waits; write rows delete a namespace per side | limits speedup |
| Link-state events | non-urgent events are limited to about one batch per second, for all namespaces | may lengthen settle waits |
| CPU time | bonding, duplicate address detection and monitor rows wait on timers; `tcpdump` start has a 10 s limit | more vCPUs; watch for missed floors |

More vCPUs help only the last row. RTNL, teardown and link events are limits of
one kernel, so they could have stopped x10 in one VM. Measured in phase 0, they do
not: 10 copies of the sample reach 8.5 times the throughput of one.

## Where it runs

`l2`, not the development machine. Checked 2026-12-28:

| | `l2` |
|---|---|
| CPU | Threadripper PRO 3945WX, 12 cores / 24 threads (same model as `l`) |
| Isolated CPUs | none; the old benchmark profile that isolated 4–23 is disabled |
| Memory | 125 GB, about 64 GB free |
| In use by its services | 1–2 CPUs |
| KVM | available to the user |
| Ports 12055 and 12056 | free |

- **Starting size for 10 workers:** 16 vCPUs and 8 GiB. That leaves 8 threads for
  the services on `l2`. Phase 4 tunes both numbers.
- **Build on `l`, run on `l2`:** copy the built runner with
  `nix copy --to ssh://l2`. The checkout on `l2` is on another branch with
  uncommitted work, so the run must not use it.
- **`--changed-since` runs on `l`,** because it reads the working tree. Its answer
  goes to `l2` as `--section`.
- `l2` and `l` run different host kernels. That does not affect results: the rows
  run on the VM's kernel, which is part of the build.

This already helps before any worker exists: today's serial matrix can run on
`l2` unchanged, which frees `l`.

## Design

### Overview

```
goip-parity.exp (host): boot, start the runner, collect the report
        |
goip-parity-run --workers N (guest)
        |-- queue: rows in table order, with barriers
        |-- worker 1: net + mount + PID namespace, runs one row at a time
        |-- worker 2: ...
        `-- worker N
        |
goip-parity compare (guest, unchanged, after every worker has finished)
```

### The runner

Built in phase 1, with one worker:

- A Go program, `cmd/goip-parity-run`. It is separate from `cmd/goip-parity`,
  which must never open a socket (`TestParityCannotOpenASocket`).
- It **calls the existing `xtcp2-nlcap`** for namespaces and captures. That
  script holds hard-won capture details, and rewriting it at the same time would
  mix two risks.
- It holds the row logic the driver had: the five row kinds (read, write, monitor,
  monitor file, batch) and the setup keywords (`try`, `sysctl`, `netnsid`,
  `peer`, `tcp`, `frames`, `hmac`, `modules`, `tunhold`, `tunhold-stop`, `mrt`,
  `smcroute`). `TestSetupStepForms` holds the table to that list.
- The expect driver keeps booting, starting, timing out and collecting. Its row
  loop is gone, so there are not two copies.
- The driver calls it twice: `early`, the rows up to the first one that is not a
  route row, then the driver's late setup, then `late`, the rest. That is the
  first barrier phase 3 needs.
- It runs in the background and the driver waits for it 30 s at a time, so no
  console read is long. It writes its result file only when it finishes. No file
  means the run fails.
- Each command is the text the driver typed, run with `bash -c` in its own process
  group, with output to a file. A pipe would keep the runner waiting for helpers
  that outlive their step (`tunhold`, `mrt`).
- `goip-parity-run rows -dry-run -timing FILE` logs a part's commands and runs none.

### A worker

- The runner starts itself again as a child with new network, mount and PID
  namespaces. The child mounts its own `/proc`, `/sys`, `/tmp` and `/run/netns`.
- There is no user namespace: loading modules needs real root.
- The child is PID 1 in its namespace, so it must reap orphans. In return, ending
  it ends every helper it left behind.
- Captures go to one directory that all workers can write. File names already
  start with the row's slug, which is unique. The one appended file, the
  `topology` transcript, becomes one per worker.

### The queue

- **One item is one row, all three sides, on one worker.** Splitting the sides
  would break the `ip`/`goip`/`ip` comparison.
- Workers take the next row when free, so one 132-step row does not hold up the
  rest.
- `--workers N` is passed through from
  `nix run .#microvm-x86_64-goip-parity`, with `1` as the default until phase 3
  is accepted. vCPUs and memory rise with N.
- `--section` and `--changed-since` choose rows as they do now, before the queue.

### Order

A barrier means: finish everything before it, load the module, then go on.

- The first version puts a barrier wherever the driver already relies on order
  (`mpls_router`, and the late setup before the generic netlink rows) and before
  each module whose load is visible from another namespace.
- Phase 0 produces that second list by comparing `ip` output before and after
  each `modprobe`.
- Loading every module at the start would remove the barriers, but it changes
  what earlier rows print, so it needs its own comparison. Not in the first
  version.
- **Exclusive group:** rows that read kernel-wide state run on one worker, with
  the others idle. It starts with the `ntable`, monitor and monitor-file rows. A field on the table row
  marks them, with a written reason.

### Failures

| Event | Result |
|---|---|
| A capture misses its floor | reported as today; the row fails |
| A row exceeds its time limit | worker is ended and replaced; the row is reported as timed out |
| A worker dies | its row is reported missing, never dropped |
| The runner dies | the driver fails the run |
| A row fails in a concurrent run | it is run again alone, and **both** results are printed |

A row that fails with others and passes alone still fails the run. It is listed
as a flake, because hiding it would hide a missing entry in the tables above.

The report keeps table order whatever order rows finish in, and adds the worker
count, each row's worker and its duration.

## Alternatives

| | Workers in one VM (proposed) | N VMs, each with a share of the table |
|---|---|---|
| Kernel-wide state | shared; needs barriers and the exclusive group | nothing shared |
| RTNL and teardown limits | apply | do not apply |
| Cost | one boot, more vCPUs | a boot and at least 1 GiB for each |
| New work | guest runner, worker namespaces | `--shard i/n`, free port selection (12055 and 12056 are fixed), report merging |
| Console bottleneck | removed | remains in each VM unless the runner is done too |

The guest runner helps both. If x10 in one VM hits the RTNL or teardown limit,
`l2` can hold two VMs with 5 workers each, and the only new work is sharding.

**Prior art:** the capture workbench (`nix/microvms/workbench`) already runs 8 rows
at once, one network namespace each, and keeps some rows `serial`.

Also considered:

- **N serial consoles into one VM:** keeps the slow path and adds port handling.
- **Reusing a namespace between write sides:** saves teardown, but leftover state
  could make a wrong row pass.

## Phases

Each phase is its own PR, and each can be the last if the gain is good enough.

| Phase | Work | Done when |
|---|---|---|
| 0. Measure | time stamps inside a write side; module visibility list; one serial run on `l2` | the 2.00 s and 0.138 s are explained |
| 1. Guest runner | `goip-parity-run`, one worker, no new namespaces | same verdict on every row as the serial driver, on the full table |
| 2. Isolation | worker namespaces, still one worker | same verdicts again |
| 3. Workers | queue, barriers, exclusive group, `--workers 4` | acceptance below, at 4 |
| 4. Scale to 10 | time at 1, 2, 4, 6, 8 and 10 workers on `l2`; sharding if one VM levels off before 10 | acceptance below, at 10 |

**Stop rule:** if phase 0 shows that kernel waits, not the console, make up most
of the 2.00 s, skip to comparing with sharded VMs before building phase 3.

## Acceptance for workers

1. The run gives the same verdict on every row as `--workers 1`, with the full row
   count and `UNGATED_CLEAN`.
2. Two clean full runs in a row at that count.
3. One clean run with the rows shuffled between barriers. This finds order
   dependence that table order hides.
4. The mutants from the last wave are still caught.
5. No new allowlist entry whose reason is concurrency.

Until then the serial run stays the gate, and concurrent runs are for quick
feedback only.

## Tests

Table-driven, each row with `description` and `expected`.

| Class | Examples |
|---|---|
| positive | 3 workers and 10 rows: each row runs once; report in table order; each setup keyword gives the expected command |
| negative | unknown setup keyword; worker exits mid-row; `--workers 0`, `-1` and `x` |
| boundary | 1 worker; more workers than rows; empty queue; a barrier as first and as last item |
| corner | two barriers together; an exclusive row next to a barrier; time limit reached during setup; a row that fails with others and passes alone |

The queue takes the row function as a parameter, so these tests need no VM and
run under the race detector. One VM test checks isolation: two workers each
create `goipw`, and neither sees the other's names, processes or messages.

## Risks

| Risk | Answer |
|---|---|
| Shared kernel state not listed here | shuffled run; flakes fail the run |
| The Go port changes what a row does | phase 1 changes nothing else; its commands and exit statuses are compared with the old driver's on the full table |
| Timer-based rows fail under load | per-row durations in the report; exclusive group |
| Smaller gain than hoped | phases 0 and 1 come first and are useful alone |

An iproute2 or kernel bug found on the way gets its own file in
[upstream/](upstream/README.md), as usual.

## Decisions

| Date | Decision |
|---|---|
| 2026-12-28 | Run on `l2`; aim for 10 workers |
| 2026-12-29 | One VM is enough for 10 workers, by the copies test; sharding stays a fallback |

## Open question

Should a concurrent run replace the serial run as the merge gate once accepted,
or should a serial run stay as an occasional check?
