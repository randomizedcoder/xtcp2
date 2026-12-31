# xtcp2 blind-detection runbook

How to tell, from outside a healthy-looking daemon, that TCP statistics about
the host or a tenant stopped being reported. The red-team program's RT-11
family asked: *what can an attacker do so records stop arriving **while the
daemon looks healthy*** — and this runbook is the answer's operational half:
for every cut link in the reporting chain, the metric or log that reveals it,
and the alert rules that make silence itself page.

Evidence cited is `vagrant/redteam/findings.md` rows (scenario, run id); the
deployment hardening (minimum caps, blast radius, listener exposure) is
[docs/security.md](../../docs/security.md).

## The reporting chain and who can cut it

```
discover -> dump -> enrich -> batch -> deliver -> (sink)   + scrape + process
(netns     (inet_   (name/   (envelope/  (tcp/s3     )      (ops       (the
 entry)      diag)    image)   flush)      write)             view)       daemon)
```

Tier 1 = an unprivileged co-tenant, no credentials. Tier 2 = the same
container plus a read (scraper) token. Tier 3 = privileged co-tenant
(CAP_SYS_ADMIN/NET_ADMIN or `docker.sock`). Tier 4 = admin access on the
daemon's own API (stolen admin token or `auth=disabled`).

## The first rule: absence of metrics must itself alert

The daemon cannot be its own watchdog. Two measured cases prove it:

- **rt-11-6 (conntrack spray, VERIFIED 2026-11-28)**: a fresh scrape through
  docker-proxy needs a new conntrack entry for the proxy's backend leg, so
  `/metrics` times out (000) **while records keep flowing**. The monitoring
  path is the casualty; from the fleet's seat, the host silently vanished
  from dashboards. The absent scrape IS the incident signal.
- **rt-11-9 (docker.sock / hostPID kill, VERIFIED 2026-12-04, `20261204T104157-ad321054a-3536908`)**: `docker stop` or SIGKILL
  takes the process down with zero daemon-side defense possible — a plain
  curl via the bind-mounted socket (204) or `pkill -9` over --pid host; the
  socket restarts it too (the attacker owns lifecycle in both directions).

**Required**: an external liveness watchdog on the *process/container*
(docker events, kubelet/container-runtime health, a systemd `Restart=`
telemetry stream) and on the *sink* (see "The catcher-side check" below) —
never only `up`-style gauges the daemon itself exports. A host whose scrape
goes absent must page as loudly as one whose error counters fire.

## The catcher-side check (the RT-11 invariant)

Every RT-11 attack scenario asserts the same thing this runbook tells
operators to watch: **records still arriving at the sink** — read at the
sink, not from a daemon gauge, precisely because a blinded or coerced daemon
cannot forge the sink's file. The harness form (`victim_still_reporting_tap`)
watches sink growth over 3× the poll cadence. The fleet form: alert when a
host's record arrival at the destination (Kafka/Redpanda/S3) stops for more
than a few poll cadences — `count(rate(records_by_host[2m])) == 0` per host.

## Link-by-link detection matrix

Legend: **V** = the row landed and the detection is measured;
**P** = the row is pending (none — all 28 cells verified; the last four, rt-11-9..12, landed 2026-12-04/05); the detector named is the
designed/asserted one until its scenario lands.

| Link | Tier 1 (no creds) | Tier 2 (read token) | Tier 3 (privileged) | Tier 4 (admin) |
|---|---|---|---|---|
| **discover** | — | — | netns flood rt-11-11 **V — #389 FIXED 2026-12-09 (the thread-budget admission floor: at most (maxThreads − 500)/2 namespaces, 750 on the default; the overflow waits + counts in max_netns drops, tracked stays under the ceiling)** — pre-fix 4200 empty netns fatal-errored the daemon at ~937 (`fatal error: thread exhaustion`, exit 2, the catcher froze, /metrics dark — no daemon-side counter can exist; the external arrival check is the only detector and stays the backstop); netns-entry poisoning rt-11-12 **V** (`20261205T032136-ad321054a-3074828`: the symlink → /dev/null entry admits by readdir+Stat, `Setns` +10 and `SetnsAfterRetries` +1 at the re-add — the retry-exhaustion signature is the page; the measured shape is the #386 misattribution setns leg — host dumps under the tenant's name, 15 → 6679 records; no per-ns gauge yet — landed with #371 (FIXED 2026-12-16: the coverage/lag series carry per-namespace labels)) | — |
| **dump** | poll-theft rt-11-4 **V** (the 1 s timeout valve holds: thief delays only itself; watch `Poller/PollTimeout` rate and pollToDone p99); parser corpus rt-11-7 **V** (no panic; a panic = no defense); self-churn rt-11-8 **V** | same vectors, same detectors | netns flood rt-11-11 **V — #389 FIXED** (admission now floors at the thread budget; a death is the regression the scenario asserts) | poll abuse rt-3-3 **V**: config-change audit — `SetPollFrequency` in logs; poll cadence counters (`poller/poll`, `ticker` vs `pollRequestCh` rates) |
| **enrich** | procfs starvation rt-11-6 **V**: `discoverNamespaces` scan p99 (`xtcp_histograms{function="discoverNamespaces",variable="complete"}`), `skipped` counter rate | same | netns flood rt-11-11 **V — #389 FIXED** | — |
| **batch** | FD/memory pressure rt-11-2 **V**: `process_open_fds` pinned at the RLIMIT (the API darks at exactly 4096/4096 while **the catcher keeps flowing** — the collection path opens zero new FDs per poll; the symptom is scrape 000 + `accept4: too many open files` in the daemon log, NOT missing records) | same | same | envelope extremes rt-3-4 **V** |
| **deliver** | L2 kill rt-11-5 **V** (MITIGATED, #345/#339): `xtcp_counts{function="destTCP",type="error",variable="Write"}`, `Dial/error`, `xtcp_tcp_dropped_total`, reconnects — the blind is VISIBLE and COUNTED while dark; conntrack spray rt-11-6 **V**: `Dial/error`, `xtcp_tcp_dropped_total`, `nf_conntrack: table full` in dmesg | same | host netfilter blind rt-11-10 **V** (`20261205T020601-ad321054a-2280188`: the counters DO page — the queue fills in ~30 s, queueFull + `queue_depth` drops every poll, Write/Dial + `attempts` on the write path; the daemon stays healthy-while-dark, the catcher freezes — **these must page**); docker.sock kill rt-11-9 **V** (process gone — external watchdog) | `dest: null` soft restart rt-3-1 **V**: config-change audit — `ConfigService.Set` in logs/metrics; the fleet symptom is the catcher-side check (records stop, no error) |
| **scrape** | slot starvation rt-11-1 **V-REFUTED** (the cap exists and holds — a body-size or buffer regression flips it; assert 200); FD crossover rt-11-2 **V** (scrape 000 while catcher flows — the tier-1/tier-2 split); stream-slot grazing rt-11-3 **V-CONFIRMED, the strongest open finding (#337, S2)**: ONE never-reading `FlatRecords` stream wedges the whole collection (catcher → 0 lines/6 s) while the API stays 200 — detect via the catcher-side check + `flatRecordServiceSend` latency/absence; fix = Send timeout or decoupled fan-out | same (rt-11-3 needs only a read token) | INPUT DROP on :9088/:8889 rt-11-10 **V** (`20261205T020601-ad321054a-2280188`: scrape 000 from the scraper's side while records keep flowing — the scraper is the detector; no daemon-side counter can exist, a daemon cannot see its own exposition failing) | — |
| **process** | parser panic rt-11-7 **V** (none tripped; a panic anywhere takes the whole daemon — no recover() in the listener path): container restart count, docker events, external liveness | same | docker.sock / hostPID kill rt-11-9 **V** (`20261204T104157-ad321054a-3536908`): restart count = 0 and process absent — **only the external watchdog sees this**; deployment invariant: never share docker.sock or hostPID with untrusted tenants | pprof OOM loops / soft-restart churn rt-3-5/6 **V** |

## Alert rules (the concrete set)

1. **Catcher-side (per host, at the sink)** — the primary blind detector:
   record arrival stops for > 3 poll cadences → page. Catches: deliver
   (every variant), rt-11-3 grazing, `dest: null`, process death.
2. **Scrape-side**: Prometheus `up == 0` or scrape timeout for > 2 cycles →
   page. Catches: rt-11-2 FD knee, rt-11-6 conntrack, rt-11-10 INPUT DROP.
   (Note the false-positive direction: records can keep flowing while scrape
   is dark — that split is itself a tier-1/tier-2 diagnostic.)
3. **Delivery health** (`xtcp_counts{function="destTCP|destS3Parquet",
   type="error",...}`, `xtcp_tcp_dropped_total`, `xtcp_s3_dropped_total`): any
   sustained rate > 0 → page. Catches: L2 kills, netfilter tampering,
   conntrack re-dials. These must page — firewall tampering is *only*
   visible here.
3bis. **Namespace entry-point failures** (`xtcp_counts{function="netNamespaceInstance",type="count",variable="abortedNoNamespaceEntry"}` — the #386 abort counter — plus its precursors `xtcp_counts{function="openAndSetNSWithRetries",type="error",variable="open|SetnsAfterRetries"}`): any sustained value > 0 →
   investigate — a namespace entry the daemon cannot enter (a bare staging
   file under rprivate mounts, or a deleted-then-poisoned entry). Since the
   #386 fix the instance aborts on a negative fd: no records are emitted
   for that namespace (fail-loud, not misattributed), its slot stays
   socketFD=-1, and reconcile removes it once the entry leaves the live
   set. The retry-exhaustion signature (Setns ×10 → SetnsAfterRetries)
   is one 10-retry burn per poisoned entry, not a hot loop.
4. **Poll cadence** (`poller/poll` rate vs the configured frequency,
   `PollTimeout` rate, pollToDone p99): deviation → investigate dump/stretch.
5. **Discovery health** (`xtcp_reconcile_incomplete_total{reason}`,
   `xtcp_netns_dropped_total{reason}`, `xtcp_poll_degraded_total`): any
   non-zero → namespace pressure or a cap engaging (add/del storms, floods).
6. **Resource gauges** (`process_open_fds` vs the RLIMIT, `go_goroutines`,
   RSS): pinning/monotone growth → batch pressure.
7. **Config-change audit** (`ConfigService.Set`, `SetPollFrequency`,
   rebaseline RPCs in logs/metrics): any change outside a deploy window →
   page. The tier-4 blinds are all config-shaped.
8. **External liveness** (container restart count, docker events, systemd):
   restart or process absence → page. The only defense for rt-11-9.

## Known detection gaps (measured, filed)

- **#337 (S2, FIXED 2026-12-09 — the decoupled fan-out)**: one read-credential
  `FlatRecords` stream used to wedge collection fleet-wide via the blocking
  `flatRecordServiceSend` — the daemon looked healthy, scrape was 200, only
  the catcher-side check caught it. Since the fix, `flatRecordServiceSend`
  enqueues non-blocking into a per-stream delivery channel (the handler
  goroutine is the single sender; the record is cloned per stream at
  enqueue) and a stalled consumer's records drop on full — **page on
  `xtcp_counts{function="flatRecordServiceSend",variable="frDropped",type="count"}`
  growing: THAT consumer is stalled** (measured: 3664 drops while one
  never-reading stream held, catcher steady at 1897 lines/6 s; 53556 drops
  under four 1-msg/30 s readers). Slow consumers get lossy-but-live
  delivery — the catcher-side check is now a redundancy, not the only
  detector.
- **rt-5-6's stale-entry misattribution** (measured 2026-12-03, **FIXED
  2026-12-08 — the #386 abort: `netNamespaceInstance` returns on a negative
  fd instead of proceeding**): an `/run/netns` entry that reaches the
  daemon as a bare FILE (rprivate mounts) enters its namespace set — `ip
  netns add(8)` creates the entry with mode 0000 (the nsfs mount covers it
  on the host, so the mode never matters there), so the daemon's open of
  the raw file fails EACCES. Before the fix, `netNamespaceInstance`
  proceeded anyway, opening the diag socket in its **own** netns and
  emitting the HOST's sockets under the tenant's name, silently, every
  poll (`netnsInode` in the records was the file's tmpfs inode, not an
  nsfs inode — a consumer could not tell them apart from real tenant
  data). Since the abort, no records are emitted for such an entry;
  detector: `xtcp_counts{function="netNamespaceInstance",variable="abortedNoNamespaceEntry",type="count"}`
  > 0 (alongside the open/Setns error counters and the private-mount
  gauge). Residual, still open: the /proc-scan fallback is blind under the
  `docker-default` AppArmor profile (denies ptrace-read of unconfined
  host peers regardless of CAP_SYS_PTRACE), so a namespace only reachable
  that way gets ZERO coverage, not wrong data — and the resolver still
  admits the file-leg entry (one bounded 10-retry burn for a poisoned
  entry); the nsfs-fstat admission gate stays a follow-up hardening.
- **#371 (S4, FIXED 2026-12-16 — the per-namespace coverage gauge)**: a
  single namespace's records could silently stop (the rt-11-12 poisoning
  shape) with only aggregate health looking fine. Since the fix the
  coverage/lag series carry per-namespace labels (rt-11-12-coverage-fix
  `20261216T051829-4d8877f94-2869817`, 14/14) — alert on a single
  namespace's lag, not just fleet aggregates; the catcher-side check stays
  as redundancy.
- **#370 (S4, FIXED 2026-12-15 — the churn deltas are counted)**: netns
  add/del under churn used to be invisible (`mapReconciler` stores/dels
  fired only on the 6 h ticker; the per-poll reconcile dropped its
  deltas) — a discover-link cut that raced in and out between scrapes.
  Since the fix the per-poll deltas are exported (rt-4-6-fix
  `20261215T074234-9e0dee0f0-372868`, 16/16) — a cut that races between
  scrapes is visible in the counters.
- **rt-11-12's open question, answered 2026-12-05** (`20261205T032136-ad321054a-3074828`):
  the poisoned entry increments the error counters — `Setns` +10 and
  `SetnsAfterRetries` +1 at the re-add (the retry-exhaustion signature)
  — so the failure IS counted. The measured shape is the #386
  misattribution setns leg: host dumps flow under the tenant's name
  (records keep arriving, listener-port records stop) — silent in the
  catcher-side check unless the check is per-namespace. Since #371 the
  per-namespace coverage/lag labels are the detector
  (rt-11-12-coverage-fix `20261216T051829-4d8877f94-2869817`).

## Deployment invariants that prevent (rather than detect) blinds

From [docs/security.md](../../docs/security.md) and the RT-5 rows: minimum
caps (`--cap-drop=ALL` + the five), never `--privileged`, never share
`docker.sock`/hostPID with untrusted tenants, `rslave` netns mounts (the
`checkNetnsPropagation` gauge must be 0), pinned CPU quota, and distinct
read/admin credentials so a scraper token cannot reach admin RPCs.
