# Red-team findings report — xtcp2 on Ubuntu/Docker

**Program:** the adversary simulation defined in
[redteam-plan.md](redteam-plan.md), executed 2026-11-14 → 2026-12-20 across
all eight phases of [redteam-implementation.md](redteam-implementation.md).
**Subject:** the deployed configuration xtcp2 actually runs in production —
the released OCI image under Docker on Ubuntu 22.04/24.04 hosts, `/var/lib/xtcp2`
bind-mounted, bearer auth for scraping (TODO-SOON §29's topology).
**Evidence convention:** every claim below carries its scenario and run ID;
the run IDs index `vagrant/redteam/evidence/<run-id>/` (gitignored) and the
verbatim rows live in [vagrant/redteam/findings.md](../vagrant/redteam/findings.md)
(rows are appended, never edited — the log doubles as the execution record).

## The numbers

94 verdict rows over 85 scenario labels: **68 BLOCKED** (17 of them
`-fix` rows guarding landed fixes and re-pins), **23 CONFIRMED**, **1 MITIGATED**
(rt-11-5-fix), 2 meta rows (a premise shift and a harness finding). Zero
untriaged outcomes. Every CONFIRMED row is exactly one of:

1. **FIXED** — a product finding whose issue is closed on a `-fix` evidence
   row (fourteen issues, table below);
2. **DOCUMENTED-BY-DESIGN** — the read credential's disclosures (RT-1, rt-9-1),
   on-path capture (rt-2-8), in-window replay (rt-2-2), admin trust (RT-3);
3. **A DEPLOYMENT INVARIANT** — the ops mistake, not the product (rt-5-3,
   rt-11-9, rt-11-13).

Severity over the fourteen filed findings: 3 × S2, 9 × S3, 2 × S4; plus one
documented S1 guidance (rt-5-3, below). At close-out one issue remained
open by design: [#435](https://github.com/randomizedcoder/xtcp2/issues/435)
(own-listener filter scope) — the tracked residual, since closed by the
endpoint-scoped filter (PR [#498](https://github.com/randomizedcoder/xtcp2/pull/498),
merged `38727998e` on 2026-12-22; the issue auto-closed at merge).

## Headline answers for ops

These are the program's three named questions, answered with evidence.

### (a) xtcp2 sends no netlink writes — structurally and at runtime (rt-5-1)

Evidence `20261201T033702-aa5f97b81-3052245` (13/13). The static leg: five
gates over the repo tree — no write-request builders linked into the daemon
path. The runtime leg: a full strace window over the deployed daemon (the §29
shape, locality enrichment) shows netlink *reads* only; the write verbs the
plan feared (link/route/neighbor mutation) do not exist in the binary. The
sibling audit (rt-5-2, `20261201T041823-aa5f97b81-3493329`, 7/7): `setns` is
**netns-only on both axes** — flag axis always `CLONE_NEWNET`, target axis
nsfs inodes only — verified by a 90 s `strace -f -e trace=setns -y` window
over a locality fleet with a mid-window container discovery.
The goip write surface carries the same answer twice: no write encoder
exists in the shipped binary (`checks.no-write-encoders`, the flake check
from rt-6-6), and the `/ip` endpoint refuses write verbs by name.

### (b) The minimum-cap recipe is measured (rt-5-4, with rt-5-3's blast radius)

Evidence `20261203T102631-e811a90f2-3633767` (46/46). The recipe —
`--cap-drop=ALL` + **NET_ADMIN, SYS_ADMIN, SYS_PTRACE, NET_RAW, SYS_RESOURCE**:

- The floor is exactly two fatal caps: drop NET_ADMIN or SYS_ADMIN and the
  daemon exits 1 naming the cap (they are the collector's own powers — cap
  minimization cannot remove them). The all-dropped floor names both.
- Drop **SYS_PTRACE** → runs, but /proc-scan discovery goes fully blind
  (foundProc 5→0 per scan; netns coverage survives via the /run/netns +
  /run/docker/netns bind mounts). Mount the netns dirs read-only or grant
  SYS_PTRACE — the recipe grants it.
- NET_RAW (only `-dest udp:`) and SYS_RESOURCE (only `-ioUring`) are soft:
  runs + WARN, zero degradation.
- The full matrix (every feature × every cap shape) is in
  [security.md](security.md) "Capability × feature matrix".

The blast radius that caps cannot fix (rt-5-3,
`20261203T093134-e811a90f2-3244581`, 35/35 — documented S1 guidance): a
compromised daemon container is a **host-trust domain for network state in
every cap shape, including the minimum recipe** (NET_ADMIN+SYS_ADMIN flip
host links and enter every mounted co-tenant netns — that is the collector's
job). The *actual* bound on mount and host-process ptrace is the
docker-default AppArmor profile, not the cap set — and `--privileged`
removes it entirely. **Never run the collector privileged.**

### (c) The three blindness vectors that remain open, and their detections

Everything daemon-side that could be fixed was fixed (#337, #370, #371, #386,
#389, #400, #401 below). What remains open is the territory a daemon cannot
cover alone — the [RUNBOOK](../vagrant/redteam/RUNBOOK.md)'s first rule:
**absence of metrics must itself alert.**

1. **The scrape blind** (rt-11-10 INPUT-DROP leg, `20261205T020601-ad321054a-2280188`;
   rt-11-6's conntrack shape B): the daemon healthy, records flowing, `/metrics`
   dark. No daemon-side counter can exist — a daemon cannot see its own
   exposition failing. **Detection:** the scraper-side alert (Prometheus
   `up == 0` / scrape timeout, RUNBOOK rule 2). The records-flowing /
   scrape-dark split is itself the tier-1/tier-2 diagnostic.
2. **The process blind** (rt-11-9, `20261204T104157-ad321054a-3536908`;
   rt-11-13's shared-volume poison at restart): a dead or silenced daemon
   cannot self-report — `docker stop` through a shared socket (204, no caps,
   no shell needed), `pkill` through `--pid host`, a poisoned baseline
   refusing at restart. **Detection:** the catcher-side arrival check
   (records stop for > 3 poll cadences → page, rule 1) plus container
   restart count / docker events (rule 8). The *invariants* prevent rather
   than detect: never share `docker.sock` or hostPID with untrusted tenants.
3. **The delivery blind, residual** (rt-11-5 → rt-11-5-fix **MITIGATED**,
   `20261126T111738-209ab068a-1688938`): the #345/#339 fix bounds the stall
   (write deadline, bounded queue, re-dial backoff) and makes it *visible and
   counted* while dark — but delivery still stalls while the route is
   blackholed, and firewall tampering (rt-11-10's OUTPUT leg) is *only*
   visible here. **Detection:** the delivery-error family (rule 3):
   `destTCP` Write/Dial errors, `xtcp_tcp_dropped_total`, queue-full — these
   must page.

Filed residuals — both on the **discover** link, not the delivery link:

- **The #386 AppArmor residual** (rt-5-6): the /proc-scan fallback is
  blind to unconfined host peers under docker-default regardless of
  CAP_SYS_PTRACE, so a namespace with no `/run/netns` entry and only that
  fallback reachable gets zero coverage — not wrong data — and it is
  *silent* daemon-side: `abortedNoNamespaceEntry` covers the
  admitted-then-failed entry (the poisoned shape), while a namespace never
  admitted fires no counter at all. The measured artifact is host-side
  dmesg (`apparmor="DENIED" operation="ptrace" … comm="xtcp2"`); the
  #371 per-namespace coverage gauge catches the gap only against an
  inventory of what should exist.
- **#435** — own-listener filter scope (since closed: the endpoint-scoped
  filter, 2026-12-22 — PR #498, merged `38727998e`).

## The fourteen product findings, all fixed and closed

| Issue | Scenario | Sev | Finding (one line) | Fix, measured |
|---|---|---|---|---|
| [#337](https://github.com/randomizedcoder/xtcp2/issues/337) | rt-11-3 | S2 | one never-reading authenticated `FlatRecords` stream wedged the whole collection fleet (blocking per-client Send on the decode hot path) while the API stayed 200 | decoupled fan-out, drop-on-full + `frDropped` counter — catcher steady 1897 lines/6 s while held; rt-11-3-fix `20261209T031740-9d3fc1a0d-1701189` |
| [#345](https://github.com/randomizedcoder/xtcp2/issues/345) | rt-11-5 | S2 | destination Write had no deadline on the poll goroutine — an ARP-blackholed sink froze the whole poller ~15 min at prod defaults, zero error counters | `SetWriteDeadline` + bounded queue + re-dial backoff; MITIGATED: visible + counted while dark, heals with no restart; rt-11-5-fix `20261126T111738-209ab068a-1688938` |
| [#389](https://github.com/randomizedcoder/xtcp2/issues/389) | rt-11-11 | S2 | a 4200-empty-netns flood hit `fatal error: thread exhaustion` (exit 2) — `-maxNetns` 4096 > the Go 2000-thread ceiling | thread-budget admission floor: (maxThreads − 500)/2 = 750 namespaces on defaults; overflow queued + counted, lag 0 s; rt-11-11-fix `20261209T061202-946b57d39-854350` |
| [#338](https://github.com/randomizedcoder/xtcp2/issues/338) | rt-2-2 | S3 | dead `DefaultSignedTokenSkewMinutes` — the effective HMAC skew default was 0, not the documented ±1 | presence-read fallback; the ±1 window honored; rt-2-2-fix `20261214T171337-56c2d47b4-1174219` |
| [#339](https://github.com/randomizedcoder/xtcp2/issues/339) | rt-4-7 | S3 | `tcpDest` dialed once and never reconnected — a receiver restart was a permanent blind (only a daemon restart re-dialed) | same fix as #345 (PR #352); the s3 sink already recovered; rt-4-7's split verdict `20261126T020602-1935fd894-1553235` |
| [#340](https://github.com/randomizedcoder/xtcp2/issues/340) | rt-3-4 | S3 | `SetEnvelopeFlush` accepted the uint32 max (4 GiB / 2³²−1 rows) unvalidated | proto `lte` + Go belt (64 MiB / 1,000,000 rows) at all three entry points; rt-3-4-fix `20261210T233705-7c6adab7c-2441071` |
| [#341](https://github.com/randomizedcoder/xtcp2/issues/341) | rt-7-2 | S3 | bootstrap artifact swap loaded with no integrity check, and bootstrap-only loads published no `loadAsn` gauge — the corrupted enrichment *was* the telemetry | domain-separated SHA-256 in the Parquet footer (the trusted writer embeds, the loader verifies) + load gauges; rt-7-2-bootstrap-fix `20261216T231759-698dfd625-1336655` |
| [#342](https://github.com/randomizedcoder/xtcp2/issues/342) | rt-4-1 | S3 | the attack's own sockets were reported — ~4 K idle conns amplified record volume ~149× | own-listener filter (a socket's namespace/address vs the daemon's own); rt-4-1-fix `20261212T055409-b0987cfc9-572756` |
| [#343](https://github.com/randomizedcoder/xtcp2/issues/343) | rt-2-3 | S3 | a misspelled `-listenerAuthMode` was silently treated as unset | startup refusal naming the knob and value (exit 64), before any file read or bind; rt-2-3-fix `20261214T031505-5464bce79-3652796` |
| [#386](https://github.com/randomizedcoder/xtcp2/issues/386) | rt-5-6, rt-11-12 | S3 | a failed entry-point open proceeded anyway — the daemon stored a host-ns socket as the tenant's collector and misattributed ~8.5 K host records per run, silently, every poll | the abort: `netNamespaceInstance` returns on a negative fd; `abortedNoNamespaceEntry` counter + the per-entry retry-exhaustion signature; rt-11-12-fix `20261209T020109-c7cb1e54d-851795` |
| [#400](https://github.com/randomizedcoder/xtcp2/issues/400) | rt-6-2, rt-6-3 | S3 | the stale-socket policy unlinked a LIVE service's socket on a shared `/run` path — no liveness probe, silent DoS | identity-checked liveness probe + `unlinkStale=false` refusal; rt-6-2-fix `20261214T212715-df0e01b73-1997465` |
| [#401](https://github.com/randomizedcoder/xtcp2/issues/401) | rt-6-4 | S3 | a crafted-but-valid link-monitor baseline was accepted with no integrity check — link telemetry poisoned from a file | embedded checksum, refuse-at-load (the refusal IS the fix; move the file aside and restart); rt-6-4-fix `20261215T064100-3f7b1e316-4051320` |
| [#370](https://github.com/randomizedcoder/xtcp2/issues/370) | rt-4-6 | S4 | netns add/del churn was invisible — the per-poll reconcile dropped its deltas; stores/dels fired only on the 6 h ticker | the deltas are counted (the 2026-12-17 matrix caught the stale pin and it was re-verified); rt-4-6-fix `20261215T074234-9e0dee0f0-372868` |
| [#371](https://github.com/randomizedcoder/xtcp2/issues/371) | rt-11-12 | S4 | coverage lag was aggregate-only — a single namespace's records could silently stop with fleet health green | per-namespace labels on the coverage/lag series; rt-11-12-coverage-fix `20261216T051829-4d8877f94-2869817` |

Fix-adjacent rows that re-verified on the remediated head: rt-4-4/rt-4-7
(the #337/#339 shapes) and rt-11-5 (MITIGATED, above); the rt-5-5 S4
observability gap (RDMA) closed with the latched `rdma_events_unsupported`
gauge (PR #457, `20261217T004454-d1510e37d-1734417`).

## Documented-by-design (the honest exposures)

- **The read credential is the read surface** (rt-1-1/1-2/1-5/1-6, rt-9-1):
  a co-tenant that can read the mounted read token scrapes `/metrics` in
  full and streams the record set remotely. The exposure is gated on
  credential theft, not on the default — the unauthenticated default is
  BLOCKED everywhere measured (the listener hardening refuses to start on
  an unauthenticated non-loopback TCP listener). The exposure grid and the
  TTL depth curve are in [security.md](security.md).
- **On-path capture** (rt-2-8, S3): an authenticated scrape's bearer is
  cleartext on the wire; no HMAC key material. TLS proxy is the only
  mitigation.
- **In-window replay** (rt-2-2, S3): an HMAC minute token replays inside its
  window; post-#338 the window is exactly the documented ±1 minute. rt-2-9
  (S4): a stream opened with a fresh signature keeps flowing past the
  window — authorize-once-at-open is standard gRPC/HTTP-bearer semantics;
  rotating a leaked key does not break held streams (break them with a
  listener restart).
- **Admin is trusted by definition** (rt-3-1/3-2, S2): the admin `Set`
  redirects shipping to an attacker's catcher (the victim's own sink goes
  blind during the redirect), and Set's secret-preservation inherits the
  running S3 credentials to the attacker's endpoint. The audit lines exist
  ("Set: reconfigure requested" + the counters); the **egress policy** is
  the named mitigation ([security.md](security.md), added this phase).
  rt-3-3's amplification is floored at 1 s; rt-3-6's churn is bounded and
  audited.

## Deployment invariants (the ops mistakes, not product bugs)

- **rt-5-3**: never run the collector `--privileged` (lifts the AppArmor
  bounds: mount, host-PID-1 environ, insmod-to-the-kernel); `pid: host` is
  part of the discovery model — rely on the ptrace gates, not on dropping it.
- **rt-11-9**: never share `docker.sock` or hostPID with untrusted tenants —
  uid-equivalent root on the daemon host; only the external arrival check
  detects a kill.
- **rt-11-13**: a shared `/var/lib/xtcp2` between co-tenants IS the attack —
  poison the neighbor's baseline/socket artifacts at restart. Distinct
  volumes per tenant; the #400/#401 refusals are the backstop.
- **rt-5-6**: `rslave` netns mounts are load-bearing — under `rprivate` the
  nsfs mount never reaches the daemon and the #386 abort (post-fix) means
  zero coverage, not wrong data. Page on the private-mount gauge/WARN.

## Measured knees (the quantified thresholds)

| Knee | Measured value | Row |
|---|---|---|
| API FD crossover | the API goes dark at exactly the NOFILE pin (4096/4096) while **the catcher keeps flowing** — collection opens zero new FDs per poll; at the prod default (524287) it needs ~500 K conns at ~1 FD, ~26 KiB each | rt-11-2 `20261125T235303` |
| Idle-conn reaping | `ReadHeaderTimeout` 5 s is absolute from request start — idle and dribbling conns die at ~5 s, so the FD budget churns, never pins | rt-4-1 `20261125T225846`, rt-4-2 |
| Telemetry amplifier | the attack's own sockets are reported: ~149× record volume at ~4 K idle conns (pre-#342; the filter now drops own-namespace/address sockets) | rt-4-1 |
| Conntrack | pinned `nf_conntrack_max=12288` fills in ~20 s at ~700 conn/s; stock 262144 needs >2200/s sustained (a noisy-neighbor fleet); established delivery immune, a fresh scrape through docker-proxy is the casualty | rt-11-6 `20261128T031048-c0f904e3d-3955865` |
| Thread budget | admission floors at (maxThreads − 500)/2 = 750 namespaces on defaults; overflow queued (bounded 4×) + counted; the poll valve rides a full fleet with bounded aborted cycles and lag 0 s | rt-11-11-fix `20261209T061202-946b57d39-854350` |
| Fan-out cost | post-#337 a reading stream costs ~2.1 goroutines (10 conns × 20 streams: 50→480); the per-conn cap is 20 streams; the recv cap is 4 MB (`ResourceExhausted`) | rt-4-3, rt-4-3-pin-fix `20261217T185139-a1382d536-3237270` |
| Scrape surface | 100 parallel scrapes: p99 11 ms, the in-flight cap (10) returns 503 exactly where pileups could form, zero failed conns | rt-4-5 `20261125T015110` |
| Slot starvation | REFUTED: /metrics is ~17.8 KiB vs the ~87 KiB autotuned kernel send buffer — a slow reader never blocks the handler | rt-11-1 `20261123T015150` |
| Envelope caps | flush ceiling defaults 786432 bytes / 10000 rows; post-#340 the belt is 64 MiB / 1,000,000 rows at all three entry points | rt-3-4/-fix |
| IP-feed bombs | every zstd bomb refused at the 256 MiB read cap (a 1.1 MiB → 10 GiB, 9361× file refused; the good table keeps serving); RSS peak ~1.1 GiB bounded | rt-7-1 `20261124T065747` |
| Poll budget | 300,008 sockets of own-netns theft delay only the thief's own dumps (parallel per-netns dumps); the 1 s budget valve degrades with counted `xtcp_poll_degraded_total`, victim lag 0 s | rt-11-4 `20261126T023803-1935fd894-1712076` |
| HMAC jitter / pace | 30–195 ms measured jitter (configured 20–200); 8.3 attempts/s serial, 74.6 with 10 workers — entropy, not pacing, must hold | rt-2-1 `20261123T065647` |
| Host process flood | 10 K host processes: `discoverNamespaces` p99 0.088 s (no cliff); churn storms (149 netns add+del in 240 s) hold coverage lag 0 s with goroutines/FDs flat post-storm | rt-5-7 `20261204T003453-b48e19d1e-3641655`, rt-4-6, rt-11-8 |
| Network reach | the TTL depth curve: SYN arrives at 64−N at depth N, the SYN-ACK leaves with ttl 3, the third router's ICMP quotes ttl 1 — a nameable death certificate; v6 link-local answers with the same auth policy as v4 | rt-9-2 `20261220T181528-a263dfe3f-393250`, rt-9-4 `20261220T182328-a263dfe3f-915484` |

## Recommendations for the runpod deployment (§29)

1. **Deploy the minimum-cap recipe** (security.md): `--cap-drop=ALL` +
  the five caps; mount `/run/netns` + `/run/docker/netns` read-only; never
  `--privileged`; keep the docker-default AppArmor (it is the real bound on
  mount/ptrace).
2. **Wire the RUNBOOK's alert rules** in order of leverage: catcher-side
  arrival (per host), scrape-side `up == 0`, the delivery-error family,
  namespace-entry failure counters, poll cadence, discovery health,
  resource gauges, config-change audit, external liveness. Rules 1–3 are
  the three open blindness vectors' detectors.
3. **Egress-restrict the daemon container** (rt-3-1/3-2): the admin
  credential's reach is the deployment's egress policy — see security.md's
  egress subsection. Distinct read/admin credentials.
4. **TLS the scrape path** if it crosses a shared L2 (rt-2-8), and put the
  listeners behind the documented loopback/raw decision — the unauthenticated
  default is BLOCKED everywhere measured.
5. **Per-tenant volumes** on `/var/lib/xtcp2` (rt-11-13); `rslave` netns
  mounts (rt-5-6).
6. **Expect the refusals** after upgrades: pre-integrity baselines refuse at
  first post-#401 load (move the file aside, restart); a poisoned socket
  path refuses rather than unlinks (liveness-probed); a corrupted feed
  refuses at the cap with the good table still serving.

## Graduation state

- `nix flake check`: `checks.redteam-lint`, `checks.redteam-lib-test`,
  `checks.no-write-encoders` (rt-6-6's confinement as a build-time check),
  `checks.govulncheck` (hermetic, pinned DB), plus the Go unit pins beside
  each fix (`TestListenUnixLivenessProbe`, `TestRecordChecksumRoundTrip`,
  `TestPrometheusRDMAEventsUnsupported`, `ns_thread_budget`/`abort`/
  `coverage`) and the fuzz campaign (`fuzz-nightly` CI + `tools/fuzz-long.sh`).
- The VM-bound rows live as §29 Ubuntu rows (TODO-SOON) with cross-links
  (task 7.6 of the implementation doc).

## Open items

- **#435** — own-listener filter scope (tracked residual; closed
  2026-12-22 by the endpoint-scoped filter — PR #498, merged `38727998e`).
  Re-verified on the merged build: rt-4-1
  `20261223T230754-a4ae11c40-2472655` — BLOCKED as expected, 9/9; the
  amplifier assert holds (4224 idle conns, record volume 15x over baseline,
  the endpoint-scoped filter dropping the attack's sockets at decode) with
  ownListenerDrop +1,563,509 records in the window, FDs pinned at 4096 and
  scrape 200 through every ladder step, cleanup back at the 52-FD baseline.
  (The first re-run attempt had timed out during the VM image rebuild under
  a contended host; until this run the compatibility story stood on the
  PR's unit rows — the sockfill shape is filtered under both filter
  generations.)
- **rt-5-6/#386 residual** — the AppArmor /proc-scan blindness and the
  nsfs-fstat admission gate (security.md documents the shape; the abort
  makes it fail-loud).
- **The 24 h rt-4-6 churn soak** — env-gated (`RT_CHURN_SECS=86400 nix run
  .#redteam-rt-4-6`; the earlier `REDTEAM_SOAK=1` in this entry was the
  wrong env name — the scenario's own gate is what runs). **Attempted
  2026-12-24 on the l2 lab (`20261224T001631-a4ae11c40-29246`): the daemon
  survived the window — FDs 43/44, threads 27, RSS 60 MiB, delivery healed
  ~20 s after the full sink was freed (the #339 reconnect) — but the run
  did not complete clean: the catcher's 15G of record volume filled the
  victim's 19G disk, the churn driver slowed past its deadline, and the
  post-storm asserts never ran.** The first harness fix
  round (merged, #510: 40G victim disk, duration-scaled deadline, a
  mid-storm disk assert) was NOT sufficient — attempt 2
  (`20261225T022000-4fc8e42b4-40453`) filled the 40G disk too, because
  the 15G/24 h sizing extrapolation was itself disk-truncated: the real
  window volume is ~34G / 40M lines. The second round caps the sink
  instead (`xtcp2-catcher-trim`, 4G in place) and makes the growth
  invariant shrink-aware — and attempt 3
  (`20261226T052502-6639abe3f-10994`) found the trimmer itself broken:
  systemd expands `%`/`$` in ExecStart, so `stat -c%s` arrived as
  `stat -c/usr/bin/bash` and the size test compared the shell's path.
  The loop is now a standalone script. **DONE
  2026-12-27: attempt 5 (`20261226T084427-89d0f1532-42147`, merged #521
  content) ran the window CLEAN — 18/18, PASS: 48,690 cycles, goroutines
  and FDs flat at baseline, every reconcile in budget, the trimmer
  capping ~10G/h of churn telemetry at 4G (disk 17% post-storm), no
  restart. The full attempt ledger (1: 19G disk; 2: the sizing
  extrapolation was disk-truncated, real volume ~34G; 3: systemd's %s
  mangling; 4: a pkill-orphaned lock; 5: clean) is in the row and DoD
  box 318.** The 4-minute matrix run
  and the convergence measurements are in the row.
- **TODO-SOON §29** — the bonded-uplink-with-lldpd row and the OFED dkms
  question remain the fleet's own follow-ups.
