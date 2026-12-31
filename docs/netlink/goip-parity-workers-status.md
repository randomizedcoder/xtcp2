# goip parity: a concurrent matrix — status

Tracker for [goip-parity-workers.md](goip-parity-workers.md). Phase 0 (measure) is
done except for the module barrier list, and phase 1 (the guest runner) is done.

**Next action:** phase 2, isolation: a worker's own namespaces, and the module barrier
list.

| Phase | State |
|---|---|
| 0. Measure | done (#533, #536), except the module barrier list |
| 1. Guest runner | done; same verdicts, full matrix in 1 h 22 min |
| 2. Isolation | not started; the copies test shows the namespaces work for the sample |
| 3. Workers | not started |
| 4. Scale to 10 | not started; first figures below, to repeat on an idle `l2` |

## Phase 1: the guest runner

The row loop moved out of `nix/microvms/scripts/goip-parity.exp`, where every
step crossed the serial console, into `cmd/goip-parity-run` and
`internal/parityrun`, which run in the guest. The expect script still boots the
VM, does the shared setup, compares and collects the evidence. Older wave docs
that mention `setup_step` in the expect script describe the state before this.

### Same commands, same verdicts

The timing log lists every command with its exit status. The old driver's log is
the reference:

| Run | Lines compared | Different | Verdicts |
|---|---:|---:|---|
| Sample, 3 rounds | 2,254 each | 0 | same |
| Monitor, batch, `try` and `kselftest` rows (212) | 18,597 | 12 | same |
| Full matrix | 93,953 | 12 | same |

The 12 are one difference: 4 monitor rows, 3 sides each, where the old driver
dropped a trailing space from the last pattern the capture waits for.

### Full runs

2026-12-29 on `l2`, all 3867 rows, one after the other, the gate's VM (2 vCPUs):

| `--timing` | Rows passed | Verdict | Wall time | Phase 0 |
|---|---:|---|---:|---:|
| on | 3867 of 3867 | clean | 1 h 22 min | 3 h 00 min |
| off | 3867 of 3867 | clean | 1 h 22 min | 2 h 11 min |

**How much of this is the runner is not settled.** The old and new full runs were
not taken in turn, and `l2`'s load changed. What bounds it:

- In the reference log the console took 1,809 s, about 30 min. That part is gone.
- The sample, in turn, wall time with boot: 278, 226, 275 s before and 271, 219,
  219 s after, a mean of 9% less. Commands got a little slower in the guest, which
  took back part of the console's share. The cause is not known.
- The monitor, batch, `try` and `kselftest` rows, one round: 1,405 s before, 629 s
  after.

### Where a full run's time goes

`--timing`, 4,844.9 s, 90,177 commands, 100% accounted for. The largest parts:

| Part | Share |
|---|---:|
| Waiting for link state to settle | 16.0% |
| Write rows: starting `tcpdump` and waiting until it captures | 14.7% |
| Setup steps: `ip` itself | 13.3% |
| Setup steps: starting the helper | 10.6% |
| Read rows: starting `tcpdump` | 5.1% |
| `modprobe` when making a namespace | 4.5% |
| Write rows: sentinel after the capture | 4.5% |
| Write rows: stopping `tcpdump` | 3.3% |
| Write rows: the command under test | 2.3% |

| Rows | Count | Share | Mean |
|---|---:|---:|---:|
| write | 2,847 | 78.4% | 1.34 s |
| read | 988 | 18.9% | 0.93 s |
| monitor | 15 | 0.6% | |
| monitor file | 17 | 0.2% | |

The slowest row takes 9.3 s (`wr_nbnhx_nh5_group_125`, 132 steps), so one late row
cannot hold up 10 workers for long. Comparing takes 46 s and packing the evidence
40 s; workers do not shorten those.

### Broken runners are caught

Three broken builds, not committed, on the sample:

| Change | Result |
|---|---|
| The runner kills itself at the 30th row | the run fails: `late part is dead, with no result` |
| `ip_a` and `goip` swapped in write rows | 54 of 111 rows fail |
| `goip`'s side loses the last setup step of 48 rows | 15 rows fail, the run fails |

**Verdicts alone can miss a skipped step.** In the last build 33 of the 48 rows
still passed, because the step did not change what the row compares. The command
comparison above is what shows that the runner skips nothing.

### Copies still work

`--preview` now reads the runner's log in the guest. One run of the sample, one
run per shape:

| vCPUs x copies | Finished | Time | Phase 0 |
|---|---:|---:|---:|
| 16 x 1 | 1 of 1 | 181.7 s | 145.6 s |
| 16 x 10 | 10 of 10 | 344.2 s | 171.2 s |
| 2 x 1 | 1 of 1 | 141.8 s | 131.3 s |

- The only commands that ended differently are the same two sysctl writes as in
  phase 0.
- **These times say nothing about scaling.** Another job on `l2` was using about 15
  of its 24 cores, so 10 copies on 16 vCPUs could not get the CPUs they need. The
  5.3x here is not comparable with phase 0's 8.5x; that needs a run on an idle
  `l2`.
## Phase 0: results

All on `l2`. The sample is sections `sr,macsec,l2tp,tcp_metrics`: 111 rows, 2,231
console commands.

### The cache was the largest cost

The parity guest mounted `/nix/store` over 9p without a cache, so each program
start read its files from the host again. `cache=loose` (#533) fixed it.

| Run | Before | After |
|---|---:|---:|
| Sample, mean of 3 | 797 s | 202 s |
| Full matrix | about 8.5 h (other host, 3867 rows) | 1 h 54 min (3829 rows) |

### Where the rest goes

`--timing`, sample, 182.5 s in the guest, 100% accounted for:

| Part | Share |
|---|---:|
| Console: host time minus guest time, about 20 ms a command | 24.5% |
| Starting `tcpdump` and waiting until it captures | 16.2% |
| Setup steps: the helper's start and exit, and `ip` itself | 15.5% |
| Waiting for link state to settle | 10.8% |
| Sentinel after each capture | 5.3% |
| `modprobe` when making a namespace | 3.3% |
| The `ip` and `goip` commands under test | 2.7% |
| Everything else | 21.7% |

- A setup step costs about 41 ms, 20 of them console. It was 138 ms.
- A write row takes 2.1 s for its three sides, a read row 1.1 s.
- Most of the time is many small processes starting. A runner that starts fewer
  gains on top of the figures below.
- `--timing` adds 2.4% (3 runs with, 3 without). Verdicts were identical.

### Copies

`--preview` replays the run's own commands in the guest, without the console.
Each copy has its own network, mount and PID namespaces.

| Copies | 16 vCPUs | Throughput | 2 vCPUs | Throughput |
|---:|---:|---:|---:|---:|
| 1 | 145.6 s | 1.0x | 131.3 s | 1.0x |
| 2 | 147.4 s | 2.0x | 135.1 s | 1.9x |
| 4 | 152.6 s | 3.8x | 177.5 s | 3.0x |
| 6 | 154.5 s | 5.7x | 232.9 s | 3.4x |
| 8 | 159.4 s | 7.3x | 291.1 s | 3.6x |
| 10 | 171.2 s | 8.5x | 351.1 s | 3.7x |

- **The kernel's shared locks do not stop 10 workers in one VM.** Sharding over
  two VMs is not needed to get there.
- Without the console, one copy takes 25% less time than the same run did over it
  (194.3 s).
- With 16 vCPUs, the link-state wait grows the most from 1 to 10 copies in
  absolute time, 22.6 s to 28.1 s.
- Every copy finished. Two commands ended differently from the serial run, in
  every copy: the writes to `net.core.fb_tunnels_only_for_init_net`, which exists
  only in the first namespace. The design already sets it before workers start.

**What this does not show:** the replay compares exit statuses, not captures, so
it says nothing about verdicts. It is one run per shape, all copies run the same
rows in step, and the sample has no monitor rows. Barriers and the exclusive
group will take some of the gain.

### Check of the timing itself

A runner with a 200 ms sleep added before `ip netns add` (not committed) moved
that phase from 5.7 ms to 212.5 ms over 215 calls. The run got 46 s longer, and
45 s of that is in this phase.

### Full runs

2026-12-29, all 3867 rows, one after the other, the gate's VM (2 vCPUs):

| `--timing` | Rows passed | Verdict | Wall time |
|---|---:|---|---:|
| off | 3867 of 3867 | clean | 2 h 11 min |
| on | 3867 of 3867 | clean | 3 h 00 min |

Both have the same verdicts as W21's run on `l`.

- **The two times do not give the cost of `--timing`.** `l2` was busy with other
  work (load about 20) during the second run. The sample's 2.4%, measured with
  runs in turn, is the figure to use.
- **This run has no full breakdown.** The guest's part of the timing log
  did not survive the console, so the report covers 17.4% of the time. One long
  transfer makes the kernel print a soft lockup warning into it. The driver now
  reads the log in small, checked pieces. With a log of 282,003 stamps the old way
  failed with the same error, and the new way brought all of it back.
  The breakdown from phase 1 is [above](#where-a-full-runs-time-goes).
- What the host's part of the log does show: write rows are 79% of the time, read
  rows 19%. The slowest row takes 34 s, so a late long row cannot hold up 10
  workers for long.
- **Known, not fixed here:** `WARNING: the capture blob did not decode` on every
  full run. The kernel prints RCU stall warnings into the blob while the console
  is busy sending it. Verdicts are decided in the guest, so they are not affected.
  One such warning also split a row's name in the first run's log.

## Open before workers

| Item | Why |
|---|---|
| Module barrier list | which module loads change what other namespaces print; not measured yet |
| Monitor and monitor-file rows (32) | `ip monitor`'s first query can fail while other rows add and delete namespaces ([NS1](upstream/kernel-getnsid-einval-under-netns-churn.md)); they join the exclusive group |
| `ntable` rows (19) | kernel-wide counters; exclusive group, as designed |

## Decisions

| Date | Decision |
|---|---|
| 2026-12-28 | Run on `l2`; aim for 10 workers |
| 2026-12-29 | Merge the cache fix first and alone (#533) |
| 2026-12-29 | Measure 1 to 10 copies before the module barrier list |

## How to repeat

```sh
nix run .#microvm-x86_64-goip-parity -- --section sr,macsec --timing --out DIR
nix run .#microvm-x86_64-goip-parity-wide -- --section sr,macsec \
  --timing --preview 16x1,16x10,2x1,2x4 --out DIR
nix run .#goip-parity-timing -- DIR/timing.log
```

`--preview` takes vCPUs x copies. The `-wide` VM has 16 vCPUs and 12 GiB; the
gate's VM keeps its size.
