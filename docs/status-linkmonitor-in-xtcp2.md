# Status: go-link-monitor inside xtcp2

Tracks [design-linkmonitor-in-xtcp2.md](design-linkmonitor-in-xtcp2.md). Branch `feat/linkmonitor-http-library`, from main 20d2e449.

## Phases

| Phase | Scope | State |
|---|---|---|
| P1 | `pkg/linkmonitor/linkmonitorhttp` from `cmd/go-link-monitor`, no behaviour change | done (d730ba5f) |
| P2 | Prometheus server under the xtcp2 lifecycle; SIGUSR1 rebaseline | done |
| P3 | Detail paths in xtcp2; ten new `LinkMonitorConfig` fields, flags and env vars | done |
| P4 | Monitor and on-demand mode on by default; degrade on failure; NixOS module options, `StateDirectory`, `ExecReload` | done |
| P5 | Unit tables, benchmark, `vm-xtcp2-linkmonitor` | done, except the `vm-all` rerun and the items under TODO |
| P6 | Design, status and the doc updates | done |

## Progress log

| Date | Change | Evidence |
|---|---|---|
| 2026-10-21 | P1: route model, registries, refresh and mode metrics moved to `linkmonitorhttp`; go-link-monitor switched to it | `go test ./pkg/linkmonitor/... ./cmd/go-link-monitor` pass |
| 2026-10-21 | P2–P4: `startPromServer`/`servePromHandler` (bind first, drain 3 s, close), late-bound `linkMonitorRoutes`, SIGUSR1, `LinkMonitorHandler`, `Paths.Validate`, degrade in `runLinkMonitor`, defaults on and on-demand, module options | `go test` (and `-race`) of `./cmd/xtcp2 ./pkg/xtcp ./pkg/linkmonitor/... ./cmd/go-link-monitor` pass; goldens regenerated, diff is the intended flags only |
| 2026-10-21 | P5: `nix/tests/xtcp2-linkmonitor.nix` wired as `checks.vm-xtcp2-linkmonitor` (in `vm-all`) and `test-xtcp2-linkmonitor-vm` | `nix build path:.#test-xtcp2-linkmonitor-vm` (guest script through shellcheck, guest image built, not booted) |
| 2026-10-21 | User booted `test-xtcp2-linkmonitor-vm` on `l` at 46176add: 7 sentinels pass. The guest had no NIC (count 0), so a virtio NIC and a MISSING step were added | VC021, VC022 in [VM-CHECKS-STATUS](../nix/VM-CHECKS-STATUS.md) |
| 2026-10-21 | User reran `test-xtcp2-linkmonitor-vm` on `l` at 5e459f79: 8 sentinels pass with `expected_up_links=1`; eth0 down was seen in about 1 s and the recovery in about 1 s | VC023 |
| 2026-10-21 | After #275: signals routed before flag parsing; `TestSignalProcess` sends real signals to a child (Go drops an early SIGUSR1; an early SIGTERM skipped the graceful shutdown) | `go test -race -count=30 -run TestSignalProcess ./cmd/xtcp2` and `go test ./cmd/xtcp2` pass |
| 2026-10-21 | `BenchmarkPromScrapeLinkMonitor` | [F1](#findings) |
| 2026-10-21 | Nix gates | `checks.{go-vet,lint-baseline,go-sec,xtcp2-exec,test-linkmonitor}` pass (lint-baseline after one misspelling fix) |
| 2026-11-04 | Prod fleet check of `runpodinc/xtcp2:v2.0.0` (upstream v0.2.0, 0a4c8a26): 105 hosts, all running and healthy, 0 errors. Baseline file written on 27; `up_links_delta` in VictoriaMetrics on the same 27, all 0 | [F2](#findings), [F3](#findings); fleet-snapshots `analysis/xtcp2/xtcp2-v2-health-check.md` |
| 2026-11-04 | F2/F3 fixes, test first: `bonding_masters` skipped; kernel-unsupported RDMA events fall back to polled state and are reported once | `go test ./pkg/linkmonitor/...` (and `-race` on the package), `./pkg/xtcp ./cmd/xtcp2` with `-checklinkname=0`, `checks.lint-baseline` pass; each fix reverted as a mutant turns its table red (5, 1, 3 and 4 rows) |

## Deviations from the plan

- **Interface paths.** The plan's table listed `<promPath>/<interface>`. go-link-monitor has no such path: interfaces sit under a category (`/metrics/<category>/<iface>`) and under `/metrics-all/<iface>`, which stops an interface named like a category from shadowing it. xtcp2 copies that.
- **Flag names.** `-linkMonitorErrorsWindow`, `-linkMonitorErrorsClasses` and `-linkMonitorErrorsExclude`, not `-linkMonitorError*`, to match go-link-monitor's `-errors.window`, `-errors.classes` and `-errors.exclude`. `-linkMonitorMetricsInterfacePaths` matches `-metrics.interface-paths`.
- **`refreshing` kept.** The detail paths use the scoped per-path refresh. The old whole-monitor `refreshing` wrapper stays for the opt-in detail-on-`/metrics` exposures (`-linkMonitorMetricsAll`, core patterns), which have no per-category scope.
- **Shutdown grace.** 3 s, not 5 s. It fits inside systemd's stop timeout with the other workers' drain, and the VM check holds the whole stop to 5 s.
- **Serve error.** A serve error after startup still exits through `fatalf`, as before; only the bind moved to startup. A failed metrics listener with a running daemon is worse than a restart under systemd.
- **gRPC when down.** No new code: once `Run` has returned, `GetStatus` reports `running=false`, and `Rebaseline` and `Resync` return `Unavailable` through the existing `ErrNotRunning` mapping.
- **SIGUSR1 test.** Covered in-process (`TestAwaitSignalAndShutdown_sigusr1`, `TestLinkMonitorRoutes`), by real signals to a child process (`TestSignalProcess`, added after the merge) and in the VM (`systemctl reload`).

## Test matrix

| Test | Category | Expected | State |
|---|---|---|---|
| default `/metrics` | positive | summary, mode gauge, up gauge; no detail families | VM PATHS |
| `/metrics/<category>`, `/metrics/link/lo`, `/metrics-all`, `/metrics-all/lo` | positive | 200 | unit `TestLinkMonitorHandler`, VM PATHS |
| baseline 0600 in 0750 `/var/lib/xtcp2` | positive | modes as stated | VM BASELINE |
| restart keeps the count | positive | same `recorded_at` and a count of 1 | VM BASELINE, PERSIST |
| SIGUSR1 / `systemctl reload` | positive | new `recorded_at` | unit, VM RELOAD |
| on-demand refresh counter on `/metrics` | positive | registered on demand, not on poll | unit `TestLinkMonitorPromMetrics`, VM PATHS |
| monitor disabled | negative | no handler, routes 404, SIGUSR1 "disabled" | unit |
| `/ip`, `/i` by default | negative | 404 | unit, VM PATHS |
| unknown interface or category | negative | 404 | unit, VM PATHS |
| path collisions (promPath, health, pprof, category, `/ip`) | negative | startup error naming the path | unit `TestPathsValidate`, `TestLinkMonitorHandler` |
| corrupt `{bad` baseline | negative | no exit; up 0, failed 1, paths 503, file unchanged | unit `TestRunLinkMonitorDegrades`, VM CORRUPT |
| locked baseline | negative | same as corrupt | unit |
| bind failure, port in use, bad auth | negative | startup error, no worker | unit `TestStartPromServer` |
| baseline 64 KiB + 1 | boundary | corrupt, degrades | unit |
| `-linkMonitorOnDemandWait=10s` | boundary | config error; under 10 s accepted | unit `TestLinkMonitorSettingsDetail` |
| request stalled past the grace | boundary | server closed, worker returns | unit `TestServePromHandler` |
| clean stop | boundary | within 5 s, `Result=success` | VM STOP |
| a counted link goes down, then up | negative | `up_links_delta -1` and `problems >= 1`, then delta 0; the baseline is unchanged | VM MISSING (about 1 s each way, VC023) |
| `promPath=/` | corner | no mux panic, no link routes | unit |
| failed monitor, unknown path | corner | 503 | unit |
| signals before and after routing | negative / positive / corner | before `Notify`: SIGUSR1 dropped, SIGTERM kills; after: each signal queued; full handler: rebaseline, then cancel and exit 0 | unit `TestSignalProcess` (child process) |
| `LINK_MONITOR=false` over the default | corner | monitor off | unit flags table |
| set-but-empty optional env vars | corner | "none", not default | unit flags table |
| daemon detached (soft restart) | corner | 404, SIGUSR1 "no daemon running" | unit `TestLinkMonitorRoutes` |
| UDS Prometheus listener | corner | paths over the socket | unit `TestStartPromServer` |

## Findings

Performance and production findings, appended as measured.

**F1. promPath scrape cost, `BenchmarkPromScrapeLinkMonitor` (2026-10-21).**
- **Command:** `go test -ldflags=-checklinkname=0 -run '^$' -bench BenchmarkPromScrapeLinkMonitor -benchtime=1s -count=10 -cpu 1 ./pkg/xtcp/`
- **Host:** `l`, 24 CPUs, Go from nixpkgs.
- **Noise:** the host was busy with another session's nix build, at load 27–42. Medians are reported, and the three cases interleave across the 10 counts, so their ratios hold better than the absolute values.
- **What is measured:** a fresh xtcp2 registry, `InitPromethus` series only (no Go or process collectors), served through `promhttp`. The off case is therefore smaller than a production `/metrics`, and the absolute added cost is the number that carries over.

| Case | median ns/op | min–max | B/op | allocs/op | body |
|---|---|---|---|---|---|
| monitor off | 30,289 | 21,822–34,408 | 36,451 | 67 | ~0.3 KB |
| monitor built, not running | 47,798 | 39,322–51,954 | 44,792 | 150 | ~1.2 KB |
| monitor running, on demand (this host's links) | 72,575 | 64,474–79,980 | 48,746 | 208 | ~1.7 KB |

- **Added cost:** the default monitor adds about 42 µs, 12 KB and 141 allocations to each `/metrics` scrape on this host. At a 15 s scrape interval that is about 3 µs of CPU per second.
- **No collection:** a promPath scrape never triggers a refresh in on-demand mode (the summary reads the published snapshot), so this cost doesn't grow with the collectors.
- **Guard:** the benchmark stays in `pkg/xtcp`; rerun it on any change to the summary or to promPath registration.
- **Detail paths:** their cost is go-link-monitor's, already measured by `BenchmarkSummaryHTTP`, `BenchmarkCategoryCollect`, `BenchmarkInterfaceHTTP` and `BenchmarkOnDemand*` in `pkg/linkmonitor`.

**F2. Baseline missing on 78 of 105 prod hosts (2026-11-04).**
- **Check:** `/var/lib/xtcp2/link-monitor-baseline.json` and `/metrics/link` on every v2 host, via fleet-snapshots `scripts/fleet-xtcp2/xtcp2-spot-check.sh`. Where the file exists it was written 30–31 s after the container start (the settle window), mode 0600, and `up_links` equals `baseline_up_links`. One host's file predates its container, kept across a re-create as designed.
- **What is broken:** with no baseline there is no `up_links_delta`, so a link going down can't alert on 78 hosts; `collection_healthy` and `baseline_ready` stay 0. Every one of the 78 has RDMA devices.

| Hosts | RDMA | `ib_core` | bonding loaded | `up_links` | Baseline |
|---|---|---|---|---|---|
| 22 | none | stock | 16 yes, 6 no | yes | written |
| 5 | `mlx5_N` | OFED 25.10 dkms | no | yes | written |
| 26 | `rocep*`, `irdma*`, `roceo*` | stock | no | yes | missing |
| 42 | `irdma*`, `rocep*`, `ibp*` | stock | yes | absent | missing |
| 10 | `mlx5_N`, `mlx5_bond_N` | OFED 25.10 dkms | yes | absent | missing |

- **Cause 1, RDMA events (68 hosts):** the stock Ubuntu 6.8.0-147 `ib_core` answers the RDMA netlink event subscription with `operation not supported`; the OFED dkms `ib_core` supports it. `countReady` (`pkg/linkmonitor/lifecycle_counts.go`) and `publicationHealth` (`freshness.go`) require RDMA events whenever an RDMA device is required, so the count is never ready and the baseline is never recorded.
- **Cause 2, `bonding_masters` (52 hosts):** `rdmaFilesystem.netdevices` (`rdma_association_linux.go`) treats every `/sys/class/net` entry as a netdev. With the bonding module loaded, `bonding_masters` is a regular file, `ifindex` fails with `not a directory`, and the whole inventory reconciliation fails, so not even `up_links` is published. Hosts without RDMA never run this path, which is why 16 of them have bonding and are healthy.
- **Fixing:** cause 2 alone heals the 10 OFED hosts; the other 68 need cause 1 fixed as well.

**F3. Log noise on the fleet (2026-11-04, 6 h of logs on 104 hosts).**
- `RDMA event coverage unavailable error="operation not supported"`: 63k lines on 89 hosts, every 30 s. It also fires on hosts without RDMA devices, where it changes nothing.
- `link inventory reconciliation failed error="open /sys/class/net/bonding_masters/ifindex: not a directory"`: 36k lines on 52 hosts (F2 cause 2).
- `linuxio: interrupted dump`: 3k lines on 52 hosts; `RDMA topology changed during inventory`: 2.6k on 30.
- **Detail paths are large on RDMA hosts:** `/metrics/driver` 13,481 series and `/metrics-all` 14,833 on one RoCE host, against 4,815 on an InfiniBand host and 733 without RDMA. vmagent scrapes only `/metrics` (the summary), so this is cost on demand only.

## TODO

- [ ] **User:** boot `vm-all` on `l`. `vm-xtcp2-linkmonitor` passed 8 sentinels (VC023). The default-on monitor changes every lifecycle guest's xtcp2 and `vm-linkmonitor-embedding`'s xtcp2 stage; watch for extra series in metric audits and for log lines from a monitor in a guest without links or a writable `/var/lib/xtcp2`.
- [ ] `ProtectSystem=strict` with `ReadWritePaths=/var/lib/xtcp2` in the NixOS unit, once the VM checks cover every path xtcp2 writes (`-capturePath`, Unix sockets, file destinations).
- [ ] go-link-monitor's own exposure validation could use `linkmonitorhttp.Paths.Validate` too, so both binaries share one collision rule.
- [ ] `LinkMonitorService`'s request metrics go to xtcp2's registry only; go-link-monitor tees them to its detail paths. Decide whether xtcp2 should do the same.
- [x] Early signals. The premise was wrong: Go drops a SIGUSR1 sent before any `signal.Notify`, it doesn't kill the process. The real gap was SIGTERM, which before `Notify` exits at once with no graceful shutdown. `runMain` now routes the signals before parsing flags, and only the loop runs in a goroutine; `TestSignalProcess` covers both, with real signals sent to a child.
- [ ] `/metrics-all`: when [design-summary-metrics.md](design-summary-metrics.md) is implemented, merge xtcp2's full registry into the same path (see the design's forward note).
- [ ] A `link_monitor` config block without `collection_mode` keeps `poll`; consider making the library default `on-demand` too, so every entry point agrees.
- [ ] Load test: point `nix/tests/linkmonitor_http.py --url` at xtcp2's listener in a guest, as was done for go-link-monitor.
- [x] **F2 cause 2:** `rdmaFilesystem.netdevices` skips `/sys/class/net` entries whose `ifindex` open fails with `ENOTDIR` (`bonding_masters`, or a link to a file); a real netdev missing `ifindex` or a dangling link still fails the walk. `TestRDMANetdevicesTable`.
- [x] **F2 cause 1:** `EOPNOTSUPP` / `EPROTONOSUPPORT` from the event source now mean "unavailable", like `ErrUnavailable` (`rdmaEventsUnavailable`): never reopened, and `reducer.rdmaEventsUnsupported` lets fresh polled RDMA state satisfy `countReady` and `publicationHealth`. Polled state still expires at 45 s, so a stalled poller stays unhealthy. The gap stays visible as `rdma_events` collector support `unsupported` on `/metrics/collection`, so no new gauge. `TestRDMAEventUnsupportedKernel`, `TestCountReadyRDMAEvents`, new `TestRDMAHealth` rows; `TestRDMAEnabledLifecycle/native` now expects health on polled state. **rt-5-5 (2026-12-08) falsified the "so no new gauge" premise**: the `collector_support` rows need a *committed RDMA port*, and on the refusing kernels (stock Ubuntu 6.8 `ib_core`) none ever commits — every `rdma_*` collector stayed `unknown`, `/metrics/rdma` served no per-port data, zero errors, zero problems, while `rdma_events_backend_info{backend="netlink"} 1` claimed the path. The refusal is now scrapeable: `rdma_events_unsupported{backend="netlink"} 1` (the latched flag on the reducer, published through the snapshot; `TestPrometheusRDMAEventsUnsupported`), so an operator with soft-RoCE sees the no-op.
- [x] **F3:** a kernel without events is reported once, not every 30 s, because the source is no longer reopened (`TestRDMAEventUnsupportedKernel` counts reports). Hosts without RDMA devices still log it once at startup.
- [x] **Learn deadline.** Nothing bounded the wait in `lifecycle.learn` for `countReady`, so any condition that never clears (a stuck RDMA port, a hardware fault) blocked the baseline, and every alert on the host, forever. `Config.LearnDeadline` (default 5 min, 0 = the old behaviour; xtcp2 `-linkMonitorLearnDeadline` / `LINK_MONITOR_LEARN_DEADLINE` / `link_monitor.learn_deadline = 28`, go-link-monitor `-learn-deadline`): past it, with a complete inventory in the current epoch, the visible up count becomes a provisional baseline, published with `baseline_ready 1` and the sparse `baseline_provisional 1`; normal learning replaces it and saves. The owner loop wakes at the deadline, so on-demand mode doesn't wait for the hourly resync. **Deviation from the proposal:** the provisional baseline is in memory only, not `"provisional": true` in the file, because the strict baseline codec rejects unknown keys and a rollback to v2.0.0 would then fail to load it. Trade-off: a link already down at the deadline isn't counted until the learned baseline. Tables: `TestLifecycleLearnDeadline`, `TestLearnDeadlineWakeup`, `TestLearnDeadlineUpgrade`, `TestLearnDeadlineConfig`, `TestPrometheusBaselineProvisional`; mutant-checked (the `lastResync.Present` guard is equivalent to the epoch guard, kept to match `countReady`).
- [ ] gRPC `Health` and `linkmonitorctl status` don't carry `baseline_provisional` yet; add the field if operators use `ctl` rather than metrics.
- [ ] Once the F2 fixes ship, re-run the fleet check (`nix run .#check-xtcp2-v2` in fleet-snapshots) and expect a baseline on every host.
- [ ] Ubuntu VM coverage for F2: see TODO-SOON §29.
- [ ] Reconfigure re-exec and standalone-coexist cases have no automated test. The first is covered by the late-bound attach/detach unit rows and the baseline lock's release on `Run` return; the second by distinct default files.
