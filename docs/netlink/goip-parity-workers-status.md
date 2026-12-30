# goip parity: a concurrent matrix — status

Tracker for [goip-parity-workers.md](goip-parity-workers.md). Phase 0 (measure)
is done except for the module barrier list.

**Next action:** decide on phase 1, the guest runner.

| Phase | State |
|---|---|
| 0. Measure | cache fix merged (#533); timing and copies test done; module barrier list open |
| 1. Guest runner | not started |
| 2. Isolation | not started; the copies test shows the namespaces work for the sample |
| 3. Workers | not started |
| 4. Scale to 10 | not started; first figures below |

## Results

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

FULLRUNS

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
