# Red-team implementation plan: phases and definition of done

Execution companion to the [red-team plan](redteam-plan.md). The plan defines
*what* we attack and why; this document defines *how* it gets built, in what
order, and the exact definition of done (DoD) for each phase. Phases map 1:1
to the plan's [phased roadmap](redteam-plan.md#phased-roadmap); scenario IDs
and severity conventions are defined there and not repeated except where
implementation needs them.

Everything below lands in the xtcp2 repo itself, so any maintainer can
reproduce a finding from a clean checkout on `l` (the libvirt host).

## Contents

- [Conventions every phase follows](#conventions-every-phase-follows)
- [Harness architecture (built in Phase 0)](#harness-architecture-built-in-phase-0)
- [Phase 0 — Harness bootstrap](#phase-0--harness-bootstrap)
- [Phase 1 — Default-exposure sweep](#phase-1--default-exposure-sweep)
- [Phase 2 — Authentication matrix](#phase-2--authentication-matrix)
- [Phase 3 — Admin abuse and artifacts](#phase-3--admin-abuse-and-artifacts)
- [Phase 4 — Denial of service and monitoring-blindness](#phase-4--denial-of-service-and-monitoring-blindness)
- [Phase 5 — Host assurance and blind-detection runbook](#phase-5--host-assurance-and-blind-detection-runbook)
- [Phase 6 — Remediation-first pivot](#phase-6--remediation-first-pivot)
- [Phase 7 — Parser, protocol attacks, and the long-running tail](#phase-7--parser-protocol-attacks-and-the-long-running-tail)
- [Phase 8 — Close-out and graduation](#phase-8--close-out-and-graduation)
- [Cross-cutting workstreams](#cross-cutting-workstreams)
- [Effort and dependency summary](#effort-and-dependency-summary)
- [Risks and mitigations](#risks-and-mitigations)
- [Program-level definition of done](#program-level-definition-of-done)

## Conventions every phase follows

1. **One PR per phase** (Phase 0 may be two: harness + first scenario). Each PR
   contains: scenario scripts, `lib/` helpers if new, `findings.md` rows for
   anything the scenarios prove, and doc updates.
2. **Scenario contract.** Every `scenarios/rt-N-M-*.sh`:
   - is `set -euo pipefail`, shellcheck-clean, idempotent (`vagrant provision`
     safe), and safe to `vagrant destroy` afterwards;
   - reads the deployment matrix from env:
     `XTCP2_MODE={host,bridge}`, `XTCP2_AUTH={off,raw,hmac}`,
     `XTCP2_CAPS={priv,min}`, `XTCP2_ATTACKER={plain,read-cred,privileged,admin}`
     (defaults per scenario);
   - declares its expected outcome up front: `EXPECT=BLOCKED|MITIGATED|CONFIRMED`
     — known-open findings run as `EXPECT=CONFIRMED` so a fix that lands without
     flipping the expectation **fails CI** (expectation flips travel in the same
     PR as the fix, and the scenario graduates to a regression gate);
   - emits one TAP line per assertion (`ok/not ok N - rt-N-M <assertion>`), one
     summary line `RESULT rt-N-M <OUTCOME> [severity] [evidence dir]`, and exits
     `0` only when actual outcome == expected outcome and all assertions passed;
   - never leaves the victim wedged: wrap attacks in `trap cleanup EXIT`.
3. **Evidence.** Raw captures go under `vagrant/redteam/evidence/<run-id>/`
   (gitignored), and each RESULT line records that path. Findings quote the
   relevant bytes, not the whole dump.
4. **No secrets in the repo.** Scenario tokens are generated per run
   (`openssl rand`), printed only into the evidence dir.
5. **Docs updated in the same PR** when a scenario changes an operational
   assumption (notably `docs/security.md` and TODO-SOON cross-refs).
6. **Every CONFIRMED finding gets an issue** (xtcp2 repo, or the deployment
   repo when the fix is operational), linked from `findings.md` in the same PR.
7. **Metric reads go through `vagrant/lib/metrics.sh`.** No scenario carries
   its own `curl … | grep '<substring>'` reader. A read keeps three answers
   apart: a value, "series missing" and "scrape failed".
   - `metric_get` for a series whose absence must fail, and `metric_count` for
     a labelled counter or gauge child, which appears on first use, so absent
     from a good scrape is 0. Both leave the value empty when the scrape
     failed. `metric_sum` sums a label fan-out (`reason="…"`).
   - A decision on a metric value is a `num_cmp`/`num_abs_lt`, which fails
     closed on an empty or non-numeric value. Never `${v:-0}`, and never
     `[ -gt ]`, on a decision input.
   - `metric_or_zero` only where 0 makes the check fail, with a comment saying
     so.
   - New helpers get rows in `vagrant/lib/tests/`, which run without a VM:
     `nix build .#checks.x86_64-linux.redteam-lib-test`.

## Harness defects found offline

The scenarios' own metric readers had the defects below. They are now fixed by
moving every read to `vagrant/lib/metrics.sh` and every decision to `num_cmp`.
Each was found by the offline lib tests (`vagrant/lib/tests/`) or by
re-reading a call site, and was reproduced against the old pipelines on the
same fixtures; no VM was needed. "False pass" means a failed or missing read
let a check pass.

| id | defect | where | effect | status |
|---|---|---|---|---|
| H1 | the series name was a `grep` substring, and the first match won | every `mval`/`msum` | `tcp_dropped` and `s3_dropped_total` read only the first `reason` series, not their sum (rt-11-5, rt-4-7) | confirmed; fixed with `metric_sum_count` |
| H2 | `[0-9.e+]+$` has no `-` | rt-11-4, rt-11-5, rt-4-7, rt-11-6, rt-11-8 | a negative delta lost its sign; a p99 of `1.2e-05` read as `05` (rt-11-4, display) | confirmed; no verdict was affected (the counters are non-negative) |
| H3 | the regex took the last number, so a timestamp would win | every `mval` | none seen: the daemon sends no timestamps | latent; `prom_value` never reads one |
| H4 | `[ -gt ]` and `$(( ))` on a metric value | many | Go's client prints values ≥ 1e6 as `1e+06`/`1.234567e+06` (checked: `strconv.AppendFloat(…, 'g', -1, 64)`), which `[ -gt ]` and `$(( ))` can't read; under `set -e` some sites aborted the scenario | confirmed; `num_cmp`, `num_add`, `num_sub` |
| H5 | `… \| head -1 \|\| echo 0` | rt-11-4, rt-11-5, rt-4-7 | a failed curl gave `""`, not 0 | confirmed |
| H6 | `curl -w '%{http_code}' \|\| echo 000` | rt-4-2 | `000000` on a timeout (message only; `= 200` failed either way) | confirmed |
| H7 | `scrape_code` with no `000` default | rt-4-3, rt-11-5 | a dead ssh gave `""` (rt-4-3's callers defaulted it) | confirmed |
| H8 | curl with no `-m` | rt-4-8, rt-11-7, rt-11-8, rt-4-6, and the `wait_for` probes in 54 scenarios | a wedged daemon hung the scenario | confirmed; all metric reads use `-m`, and the probes have `-m 6` |
| H9 | `${v:-0}` on a decision input | rt-11-13 (PR #406's P2), rt-11-11, rt-11-12, rt-11-10, rt-11-4, rt-11-5, rt-4-7, rt-11-6, rt-11-7, rt-11-8, rt-6-4, rt-4-6, rt-5-7, rt-7-2 | **false pass:** before = after compared `0 = 0`; "no drops" and "gauge = 0" checks passed on a dead scrape; a failed baseline made any later reading "grow" | confirmed; fixed at each site |
| H10 | the listener-absence check read the sample and the series count from two scrapes | rt-11-13 (after the P2 fix) | **false pass:** a failed second scrape counted 0 listener lines | confirmed; one scrape now answers both |
| H11 | `[ "$(mval …)" != "$baseline" ]` in a wait predicate | rt-11-10 | **false positive:** a failed scrape read 0, which differs from a non-zero baseline, so the wait took the "signal fired" branch | confirmed; `num_cmp -ne` fails closed |
| H12 | `pprof_goroutines` ended `grep -oE '[0-9]+$' \|\| echo 0` (found on a VM, not offline: the R4 matrix run under host load printed `no goroutine leak (50 -> 280 -> 0)`) | rt-4-3, rt-4-4, rt-11-3 | **false pass:** a failed pprof read is zero goroutines, which passes every "no leak" and "bounded" check | confirmed live; the guarded `pprof_goroutines` in lib/metrics.sh is empty on a failed read and each check has an "unreadable" branch |
| H13 | `catcher_lines` ended `wc -l … \|\| echo 0`, and the "catcher frozen" checks compared two reads with `=` | rt-11-9 (twice), rt-11-10 (deliver blind), rt-11-11 (full blind) | **false pass:** two failed reads are `0 = 0`, which is the "frozen" CONFIRMED finding | confirmed by reading (no live occurrence); `catcher_lines` is empty on a failed read and each freeze is `num_cmp -eq` with an "unreadable" branch. The growth checks (`catcher_gt`, `twin_catcher_lines -gt`) already failed closed |
| H14 | `_rt_daemon_curl` ended `\|\| true`, so `metrics_fetch` trusted a `200` from a transfer that died mid-body (curl `-m` after the headers prints `%{http_code}`=200 and exits 28) | every guarded read (`metric_get`/`_count`/`_sum`/`_sum_count`) | **false pass:** the truncated tail read as absent series, which `metric_count` reports as 0 (PR #412 review, reproduced with a stalling HTTP fixture) | confirmed; the exit status propagates and `metrics_fetch` rejects any non-zero exit; `scrape_code` and `pprof_goroutines` opt out by name |

Left as is:
- One-shot `code="$(vm_exec … curl …)"` reads outside `wait_for` (rt-3-x, rt-7-3).
- The well-anchored `grep -F` readers in rt-5-4, rt-5-6 and rt-7-1/7-3. Their checks already fail on a missing value.

## Harness architecture (built in Phase 0)

```text
vagrant/
  README.md                     prerequisites, quickstart, troubleshooting
  boxes.pkr.hcl / box choice    Ubuntu 24.04 (noble) libvirt box, pinned
  Vagrantfile                   victim VM + attacker VM + optional router VM
  provision/
    common.sh                   apt mirror pin, docker-ce install, time sync
    victim.sh                   load oci-xtcp2 tarball, compose xtcp2 (matrix env)
    attacker.sh                 slowhttptest, h2load/nghttp2-client, ghz, socat,
                                jq, tcpdump, strace, iperf3; repo clients copied in
  lib/
    assert.sh                   ok/not-ok helpers, wait_for, curl_grpc helpers
    matrix.sh                   XTCP2_* env → daemon container config
    evidence.sh                 run-id dirs, capture helpers, redaction
    ttl.sh                      hop-count setup/assert helpers (Phase 1)
  scenarios/rt-*.sh             one per scenario
  findings.md                   triage log (checked in; evidence dirs are not)
  .gitignore                    evidence/, .vagrant/
```

Flake side: `nix/redteam.nix` (imported from `nix/default.nix`) exposing:

- `apps.x86_64-linux.redteam-<scenario>` — wraps `scenarios/<script>` with the
  dev-shell `vagrant` (added to `nix/packages.nix` devshell tool list; the
  pinned nixpkgs `vagrant` bundles the `vagrant-libvirt` plugin on Linux —
  its `withLibvirt` default — so no plugin wiring is needed).
- `apps.x86_64-linux.redteam-matrix` — sweeps one row group.
- `packages.x86_64-linux.redteam-oci` — the `oci-xtcp2` tarball materialized as
  a file the Vagrantfile can share (Phase 0 proves the path:
  `nix build .#redteam-oci` → `result/xtcp2-oci.tar.gz`).
- `checks.x86_64-linux.redteam-lint` — hermetic shellcheck of `vagrant/` and
  `nix fmt` check of `nix/redteam.nix`; the only red-team CI gate (VM
  scenarios are manual/KVM-only).

Topology (mirrors the plan's diagram):

```text
libvirt "mgmt" net:  victim VM (Ubuntu 24.04, 6.8, 6–8 GB) ── attacker VM (2 GB)
                     victim runs: xtcp2 container (matrix mode)
                                   co-tenant attacker container (tier env)
                                   work population: tcp_server/tcp_client containers
                                   catcher: socat TCP sink + fake Kafka (redpanda container)
libvirt "far" net:    router VM (alpine/ubuntu, 1–3 extra hops) — Phase 1 TTL tests
```

The victim's work population and destination assertion follow the RT-11
contract: `tcp_server`/`tcp_client` containers keep sockets alive, and the
pass criterion is *their records arrive at the destination within the poll
cadence* — checked by consuming the catcher (TCP sink or Kafka) rather than
trusting daemon-side gauges.

## Phase 0 — Harness bootstrap

**Goal:** one command on `l` boots the topology, runs the daemon in the
prod shape, and executes the first scenario (rt-1-1) with a RESULT line.

**Preconditions:** KVM/libvirt working on `l` (already true for microvms);
ability to `nix build .#oci-xtcp2`.

**Tasks**

| # | Task | Files |
|---|---|---|
| 0.1 | Pick and pin the box: `cloud-image/ubuntu-24.04` (the official Ubuntu cloud-image libvirt box — there is no `ubuntu/noble64`); record the pin log in `vagrant/README.md` | `vagrant/Vagrantfile`, `vagrant/README.md` |
| 0.2 | `provision/common.sh`: docker-ce from Docker's apt repo (Ubuntu 24.04), chrony; `provision/victim.sh`: `docker load` the shared tarball, `docker compose`-free run script honoring `lib/matrix.sh` | `vagrant/provision/*.sh` |
| 0.3 | `nix/redteam.nix`: OCI tarball package + per-scenario apps; add `vagrant` (+`vagrant-libvirt`) to the dev shell | `nix/redteam.nix`, `nix/packages.nix`/`devshell.nix`, `nix/default.nix` (import + merge apps), `flake.nix` if needed |
| 0.4 | `lib/`: assert.sh (ok/not-ok, wait_for, retry), matrix.sh (env → flags/mounts/caps), evidence.sh | `vagrant/lib/*.sh` |
| 0.5 | Victim deployment matrix rows: `host+off+priv` (prod shape) and `bridge+raw+min`; `/var/lib/xtcp2` bind; `/run/netns`+`/run/docker/netns` `ro,rslave`; read/admin token files 0400 | `vagrant/lib/matrix.sh` |
| 0.6 | Work population: 2 containers running `tcp_server`/`tcp_client` (from `binaries.xtcp2-all`); destination: `tcp:catcher:9999` sink that writes envelopes to disk | `vagrant/provision/victim.sh` |
| 0.7 | Scenario rt-1-1 (unauthenticated co-tenant scrape): EXPECT=BLOCKED — the listener-security-hardening program (PRs #291, #300) removed the unauthenticated-TCP default before the harness ran; the exposure is the credential-theft tier (`XTCP2_AUTH=raw XTCP2_ATTACKER=read-cred XTCP2_EXPECT=CONFIRMED`), verified 200 + xtcp_ series | `vagrant/scenarios/rt-1-1-unauth-scrape.sh` |
| 0.8 | `findings.md` seed + `checks.redteam-lint` + `make redteam-smoke`/`redteam-lint` targets | `vagrant/redteam/findings.md`, `Makefile`, `nix/redteam.nix` |
| 0.9 | Cross-link: plan doc, TODO-SOON §29 (shared box/provision base for the future `ubuntu-fleet/` suite) | `docs/redteam-plan.md`, `TODO-SOON.md` |

**Definition of done**

- [x] `nix build .#redteam-oci` produces a loadable tarball; `docker load` in the victim VM succeeds. (Proven by every scenario run since Phase 0 — the matrix's 55 rows each build, scp, and load the image; the latest full sweep is the 55/55 on `3f3d2ad75`.)
- [x] `nix run .#redteam-rt-1-1` on `l`: boots the victim VM from cold, prints TAP + `RESULT rt-1-1 BLOCKED ...` (the amended default), exits 0.
- [ ] Re-running it (`vagrant provision`) is idempotent; `vagrant destroy` leaves no libvirt networks/volumes beyond the two defined. (Idempotency proven — every matrix run re-provisions the same VMs 55 times; the destroy-cleanup half has never been explicitly verified in the record.)
- [x] The matrix drives real behavior, verified end to end: `XTCP2_MODE=bridge XTCP2_AUTH=raw` → 401 (BLOCKED); `XTCP2_AUTH=raw XTCP2_ATTACKER=read-cred XTCP2_EXPECT=CONFIRMED` → 200 with xtcp_ series (the credential-theft exposure).
- [x] `checks.x86_64-linux.redteam-lint` green; `nix flake check` still green. (Lint has gated every red-team commit; flake check went green after the drive-by statix fix for `nix/microvms/mkVm.nix`'s `eventsExportPath = eventsExportPath;` — a pre-existing violation from the events-export program, unrelated to the red-team attrs.)
- [x] `vagrant/README.md` documents prerequisites, box pin, ~15 min cold-boot time, and teardown.
- [x] `findings.md` has the rt-1-1 row with evidence path + linked issue ("default exposure documented; recommended loopback/UDS + auth"). (Four matrix rows + the premise-shift row carrying the recommendation; no numbered issue — the exposure is the documented listener policy, `docs/security.md` "listeners".)
- [ ] A maintainer other than the author has run one scenario from a clean checkout (reviewer dry-run note in the PR).

## Phase 1 — Default-exposure sweep

**Goal:** the exposure matrix for default config, from all three vantages
(co-tenant, VM host, remote 1 hop), plus the first RT-11 plain-tier blinds.

**Tasks**

| # | Task | Scenario |
|---|---|---|
| 1.1 | Unauth gRPC: reflection list, FlatRecords stream (using vendored grpcurl + `xtcp2client` with no creds) | rt-1-2, rt-1-3 |
| 1.2 | goip `/ip` paths enabled row; `/ip/addr`, `/ip/route` disclosure asserts | rt-1-4 |
| 1.3 | Health/ready + fingerprint rows | rt-1-5, rt-1-6 |
| 1.4 | Router VM (1 and ≥3 hops), TTL assert helpers (`lib/ttl.sh`) | rt-9-2 |
| 1.5 | Exposure matrix: bridge vs host mode reachability grid from co-tenant/host/remote; produce `docs/security.md` table skeleton | rt-9-1, rt-9-5 |
| 1.6 | RT-11 plain tier: scrape-slot starvation (10 held scrapes → real scraper 503), FD-exhaustion knee (find the connection count where polls start failing — needs a loop reading the daemon's own error metrics to find the knee), own-netns dump amplification (populate attacker netns with sockets; measure victim-record arrival lag at the catcher) | rt-11-1, rt-11-2, rt-11-4 |
| 1.7 | IPv6 link-local reach row | rt-9-4 |

**Definition of done**

- [x] rt-1-1/1-2/1-5/1-6 + rt-9-1 have RESULT lines with flips verified (findings.md); rt-1-3/1-4 and rt-9-2/9-4 deferred (grpcurl static build, ip-listener wiring, router VM, IPv6 rows) — tracked below.
- [x] rt-11-1 **refuted** the plan's mechanism (see findings.md): neither rate-limited readers nor never-reading SO_RCVBUF sockets hold a slot — /metrics is ~17.8 KiB against a ~87 KiB send buffer. rt-11-2's knee measurement deferred to the Phase 4 FD sweep.
- [x] rt-11-4's arrival-lag measurement is automated at the catcher (no manual Kafka reads). — landed with Phase 4 part 3 (rt-11-4, `20261126T023803-1935fd894-1712076`: victim coverage lag 0 s measured at the catcher through the whole thief window; the row never touches Kafka).
- [x] Exposure matrix table in `docs/security.md` ("Red-team-verified exposure grid"), verified cells marked.
- [x] Findings rows for every CONFIRMED (read-cred disclosures) and the two refutations (rt-1-1 premise, rt-11-1 mechanism); repo issues get filed from findings.md when the PR lands.
- [x] `redteam-matrix` runs the whole phase set in one invocation (6 scenarios, ~10 min warm, 0 failed).

## Phase 2 — Authentication matrix

**Goal:** re-prove every auth behavior on Ubuntu/Docker, including the
documented validation gaps, and the read-credential blindness tier.

**Tasks**

| # | Task | Scenario |
|---|---|---|
| 2.1 | Auth-mode confusion trilogy: CLI typo → disabled; invalid env mode ignored; unreadable `_FILE` keeps old credential. EXPECT=CONFIRMED (documented), with the hardening issue pre-filed (make unrecognized modes fatal) | rt-2-3 |
| 2.2 | Brute-force pacing: raw-token online guesses; assert jitter applied (auth-failure counters), no lockout; measure attempts/sec ceiling | rt-2-1 |
| 2.3 | HMAC window replay + long-lived stream survives token expiry (start stream, wait > skew, assert stream continues; reconnect fails) | rt-2-2 |
| 2.4 | Read/admin split enforcement grid over HTTP + gRPC surfaces (401/403 matrix as in security.md's verification table) | rt-2-4 |
| 2.5 | Header parser edge cases (duplicates, `Basic`, case) — table-driven asserts | rt-2-5, rt-2-7 |
| 2.6 | Plaintext token capture from on-path tcpdump; timing-signal sampling on raw auth | rt-2-8, rt-2-6 |
| 2.7 | `route_localnet` loopback-listener peer rejection on the Docker bridge (CVE-2020-8558 class) | rt-9-3 |
| 2.8 | RT-11 read-cred tier: rerun rt-11-1/2/3 with a read token; EXPECT=CONFIRMED (blindness with read creds) | rt-11-1..3 (tier 2) |

**Definition of done**

- [x] The full 401/403 grid matches `docs/security.md`'s verification table on Ubuntu/Docker (rt-2-4, findings.md); the one nuance — /debug/pprof/ is not served on the metrics listener, so the admin credential 404s *past the gate* — is recorded as a class nuance, not a mismatch.
- [x] rt-2-3 **refuted** (findings.md): every confusion path fails closed (inferred raw, or exit 64); the premise (silently-unauthenticated daemon) no longer exists. The hardening issue reduces to "the CLI typo is silently treated as unset".
- [x] rt-2-1 reports measured guesses/sec: **8.3 serial, 74.6 with 10 workers** (findings.md); also the jitter is measured by timing (30–195 ms) because no auth-failure metrics exist — the plan's metric premise was wrong.
- [x] rt-9-3 reproduces the non-loopback peer close on Docker (Ubuntu row): HTTP 000 through route_localnet=1 + the kube-proxy-style DNAT, reject line logged.
- [x] Read-cred blindness tier: rt-11-1 ran at its default read-cred tier (refuted mechanism, findings.md); rt-11-2/3 tier 2 → Phase 4.
- [x] Two product findings filed in findings.md: the dead `DefaultSignedTokenSkewMinutes` (effective skew 0), the case-sensitive Bearer scheme (plan expectations were wrong on both).
- [ ] rt-2-6 timing-signal sampling: folded into rt-2-1's jitter measurement (the 20–200 ms failure jitter drowns any per-position signal at practical sample sizes); a dedicated scenario would add little — noted as deferred rather than dropped.
- [x] Phase green in one `redteam-matrix` run (13 scenarios, ~42 min warm, 0 failed); no VM state leaked between scenarios (each re-provisions its row; rt-2-3/rt-9-3 trap-restore their containers/sysctl/NAT).

## Phase 3 — Admin abuse and artifacts

**Goal:** demonstrate the exfil/blind chains end-to-end with stolen-admin
preconditions, and quantify detection.

**Tasks**

| # | Task | Scenario |
|---|---|---|
| 3.1 | Telemetry redirection: `Set` dest → attacker TCP/HTTP catcher; assert victim records arrive at the catcher within one poll; flip back; assert config-change audit log/metric records both Sets | rt-3-1 |
| 3.2 | S3 exfil with inherited creds (Garage as attacker bucket, in-VM) | rt-3-2 |
| 3.3 | Poll-frequency/poll-burst CPU abuse under cgroup limits; measure amplification (polls/sec vs sockets) | rt-3-3, rt-4-8 |
| 3.4 | Envelope-cap manipulation extremes; memory ceiling behavior | rt-3-4 |
| 3.5 | pprof heap-grep: extract the read token and HMAC key from an admin heap profile (strings on the dump); assert redaction elsewhere (Get/Set responses) | rt-3-5, rt-3-7 |
| 3.6 | Soft-restart churn: repeated Set loop; listener/UDS cleanup asserts | rt-3-6 |
| 3.7 | ASN artifact bombs: zstd/parquet ratio bomb + adversarial prefix table in Garage; trigger refresh; measure daemon memory | rt-7-1, rt-7-3 |
| 3.8 | Bootstrap artifact swap behavior; document non-Nix deploy trust boundary | rt-7-2 |
| 3.9 | RT-11 tier 4: `Set dest:null` full blind — assert the *only* detector is the config-change audit log; write the detection requirement | rt-11 tier 4 |
| 3.10 | govulncheck: add `checks.govulncheck` (or `nix run` app) pinned in dev shell | rt-7-4 |

**Definition of done**

- [x] rt-3-1 shows victim records at the catcher with timestamps, and the audit log lines quoted in findings.md (122 record lines to the attacker's catcher; both Set audit lines; the RT-11 tier-4 blind pinned in the same run).
- [x] rt-3-5 **refuted** (findings.md): a Go heap profile is stack/size metadata, not a memory image — no 32-hex substring exists in the decompressed profile; /debug/pprof/cmdline is http.NotFound by construction; pprof is admin-gated 401/403/200. The protected-page finding remains valid for core dumps only.
- [x] rt-7-1 **BLOCKED** (findings.md): the 256 MiB cap refuses a 9361x bomb at the cap (log line names it), the table in service survives every refusal, the daemon stays healthy, RSS bounded (~1.1 GiB peak incl. the 256 MiB read buffer); the under-cap 240 MiB bomb refused at the parquet open with the same keep-table guarantee; every refusal counted (refreshAsn error).
- [ ] govulncheck runs in `nix flake check` (or as a separately registered check) with zero reachable S1/S2 findings at pinned versions, or findings filed per advisory.
- [x] Every chain has a "detection gap" note in findings.md (rt-3-1: the Set audit line is the ONLY detector — the victim's catcher blindness has no alarm of its own; rt-3-6: the churn rate is unbounded, the audit line is the only trace).
- [x] No scenario leaves the daemon reconfigured (rt-3-1/rt-3-6 trap-restore verified by a final Get; rt-3-5's extra container is trap-removed).
- [x] rt-3-3 CONFIRMED (findings.md): 3x record amplification (50/s -> 180/s) under 1 s polls + bursts; CPU 124->130%, no wedge; restored + final Get.
- [x] rt-3-4 BLOCKED (findings.md): the plan row's expected outcome holds — the envelope flushes on the poll cycle, so even at the uint32 max the caps are a flush ceiling, not a growth driver (RSS within noise; the growth pin stays so a flush regression flips it).
- [x] rt-7-4 already covered upstream: checks.govulncheck (hermetic, green) + govulncheck-fresh (live DB: 0 reachable findings) — no scenario needed; plan row amended.
- [x] Phase 3 part 3 complete: rt-3-2 **CONFIRMED** (15/15 — the empty-field inherit, the fake-S3 exfil, the access-key disclosure in the SigV4 headers, the tier-4 garage freeze, the audited restore); rt-7-2 **CONFIRMED** (16/16 — the same-name swap loads without complaint, networkOwner=ATTACKER-NET in 22,784 record lines, the Nix-lock contrast documented, the bootstrap-gauge observability finding pinned, restore verified); rt-7-3 **BLOCKED** (9/9 — 100k dup-/32 rows load in ~60 ms, no panic, ladder clean).
- [x] The Garage fixture (DEST=s3) + the artifact-dir fixture (ENRICH=asn) are deploy-shape axes in the harness matrix (vagrant/lib/matrix.sh, provision/victim.sh); `tools/ipfeed-fixture` (static, rides the attacker tools tar) crafts collector-shaped artifacts and bombs.

## Phase 4 — Denial of service and monitoring-blindness

**Goal:** quantify DoS knees and prove/refute the collection-path crossover,
completing the RT-4 suite and RT-11 tiers 1–2.

**Premortem audit (2026-11-24, before any scenario):**

- **NOFILE:** the daemon container's limit in the §29 shape is **524287/524288** (docker's default on Ubuntu 24.04 — not the classic 1024). Full exhaustion needs ~500K connections — beyond the attacker VM, and conntrack (rt-11-6) likely knees first. The rt-4-1/rt-11-2 ladder therefore pins a walkable knee via a new `XTCP2_NOFILE` deploy axis (`--ulimit nofile=4096:4096`); the findings table documents the prod-default arithmetic.
- **Timeouts + caps (verified):** HTTP read-header 5 s / read 10 s / write 15 s / idle 30 s (cmd/xtcp2/http_server.go:26-31); gRPC streams 20, recv msg 4 MB, 64 KB buffers, keepalive 299 s / idle 15 min (pkg/xtcp/grpc_server.go:29-45). The rt-4-2/rt-4-3 rows' premises hold.
- **Dest outage behavior:** tcp drops on error — the envelope is recycled, records are lost permanently (no reconnect: the pinned tcpDest finding), counters `destTCP/Write/error` + `Poller/envelopeFlush/error` light up. s3 is bounded by construction — queue 16 deep / 64 MiB, full-jitter backoff (10 attempts, cap clamp(PollFrequency/10, 1 s, 1 h)), 1 GiB spill, then counted drops (`s3_dropped_total{reason}`, `destS3Parquet/uploadRowsDropped/error`); minio dials per request so it **recovers when the endpoint returns**. rt-4-7 therefore expects a split verdict: CONFIRMED (tcp half — the permanent blind) / BLOCKED (s3 half — bounded + recovery).
- **Poll-cycle duration observable EXISTS:** `xtcp_histograms{function="Poller",type="pollToDoneDuration",variable="count"}` (SummaryVec, 0.5/0.99 quantiles, 5 min MaxAge) + the `Poller/PollTimeout` counter — rt-11-4's primary observable. Per-namespace lag is NOT labeled (aggregate only); coverage lag is measured as victim-record arrival lag at the catcher.
- **rt-4-8 refocused (not folded):** the mechanism — full-dump per poll — is measured (rt-3-3: 3× at 1 s); a 100-container population adds arithmetic, not mechanism. What rt-3-3 did not test is the row's second clause: cgroup protection. rt-4-8 becomes the cgroup-cap variant via a new `XTCP2_CPUS` deploy axis (default unlimited; rt-4-8 pins 2), asserting amplification is bounded by the quota, metrics stays 200, no OOM-kill.

**Tasks**

| # | Task | Scenario |
|---|---|---|
| 4.1 | Connection-exhaustion curve: connections vs (a) metrics 200 rate, (b) poll success rate, (c) delivery rate — the crossover number is the headline finding | rt-4-1, rt-11-2 (full curve) |
| 4.2 | Slowloris + HTTP idle-timeout interaction; per-conn memory cost | rt-4-2 |
| 4.3 | gRPC storm: ghz/h2load conns × streams × 4 MB messages; goroutine/fd recovery after churn | rt-4-3 |
| 4.4 | Slow FlatRecords consumer: 1 h soak, memory curve via loopback pprof; envelope high-water | rt-4-4 |
| 4.5 | Scrape storm over all paths (main/detail/all/interfaces) with p99 latency recorded | rt-4-5 |
| 4.6 | Churn storm: `nsTest` + rapid `docker run/rm` loops, 24 h variant gated behind an env (not default in matrix) | rt-4-6, rt-11-8 |
| 4.7 | Broker-outage buffering: kill Redpanda mid-run; recovery on restart | rt-4-7 |
| 4.8 | L2 delivery kill: RST injection / ARP blackhole of daemon↔broker on the bridge; delivery-error metrics visibility | rt-11-5 |
| 4.9 | Host noisy-neighbor: conntrack exhaustion, CPU starvation within quota-less attacker; per-link effect assertions | rt-11-6 |
| 4.10 | Own-netns parser-crash attempt corpus (bounded): ifname/label/neighbor/route stress; feeds fixtures if it crashes | rt-11-7 |
| 4.11 | **Observability enabler:** file issues + implement (if accepted) the missing gauges the suite needs: process FD usage, poll-cycle duration, per-namespace coverage lag, delivery error rate — required to turn knees into alertable thresholds | cross-cutting |

**Definition of done**

- [x] rt-4-1/rt-11-2 produced the ladder table (findings.md, `20261125T225846`): connections → {FDs, scrape, catcher-delta, RSS} — and the crossover knee does NOT exist: the 5 s absolute header cap churns the FD budget for idle conns (scrape 200, catcher flowing at FDs 4096/4096 through every step), and at a PERFECT pin (idle gRPC conns, 15-min MaxConnectionIdle) the API goes dark while the catcher keeps flowing — the collection path holds its FDs persistently and opens nothing per poll. Two findings instead: the telemetry amplifier (~149x record volume from ~4K idle conns — the attack's own sockets are reported) and the prod-default arithmetic (~500K conns to exhaust 524287; conntrack knees first — rt-11-6).
- [x] Phase 4 part 1 complete: rt-4-1 **BLOCKED** (8/8 — the ladder + the amplifier finding), rt-11-2 **BLOCKED** (11/11 — the crossover refuted at a pinned budget, the RT-11 ops answer), rt-4-2 **BLOCKED** (11/11 — the 5 s absolute ReadHeaderTimeout makes the slowloris premise unreachable; 26 KiB/conn while alive), rt-4-5 **BLOCKED** (9/9 — the in-flight cap engages on the slow paths, 10x 503 on `/metrics-all`; the fast path self-throttles). New tools: sockfill `-remote` (the ladder), slowloris (the drip), grpcidle (the gRPC pin) — all static, in the attacker tools tar; two new deploy axes `XTCP2_NOFILE`/`XTCP2_CPUS`.
- [x] Phase 4 part 2 complete (the stream/gRPC suite): rt-4-3 **BLOCKED** (11/11 — read-cred oversize answered PermissionDenied at the method ACL before the 4 MB cap is even reachable; admin-cred oversize answered ResourceExhausted; a 10×20 reading storm cost a linear 299 goroutines, 1.1 M records, no leak 71→299→71), rt-11-3 **CONFIRMED** (11/11 — **the strongest RT-11 crossover**: ONE never-reading authenticated stream took the catcher 1993 → 0 lines/6 s; `flatRecordServiceSend`'s blocking per-client Send runs per record on the decode hot path, so one stalled stream backpressures the whole fleet; API stayed 200 — the tier-2 split; recovery ≤6 s, no leak), rt-4-4 **BLOCKED** (11/11 — RSS slope −17 KiB/s under 4 paced readers, and the backpressure finding: the catcher collapsed 1494 → 0 lines/6 s with EXACTLY 32 records in 240 s — the paced wedge, same root cause as rt-11-3), rt-2-9 **CONFIRMED** (7/7 — stream-expiry carry-over: 2158/2200 records flowed ~50 s past the skew-0 window; file-don't-fix, ops note: key rotation does not break held-open streams). New tool: grpcstorm (storm/oversize/wedge/paced/HMAC shapes, static, in the attacker tools tar); new deploy axis `XTCP2_PPROF` (a loopback, token-gated debug listener for goroutine-count asserts — an observability axis, not a surface change); rt-2-2's Phase-4 deferral landed as row rt-2-9. Full matrix regression: **30 scenarios, 29 PASS + 1 harness race fixed + re-verified solo** — rt-2-2's in-minute replay minted at :44 and the tcpdump window pushed the replay past the boundary (correct 401 under skew 0; the assert raced, not the product): the guard now lands the mint at 05..18 and re-mints once if a slow provision still crosses.
- [x] Phase 4 part 3 complete (the delivery-outage suite): rt-4-7 **BLOCKED** (15/15, the split verdict — the s3 queue sink: RSS slope 70 KiB/s, the outage counted (`destS3Parquet/upload/error`, `s3_dropped_total=8`), recovery on endpoint return (objects 1270→2375); the tcp half: the permanent blind measured — counters light immediately, polling continues, the catcher restart changes nothing, only a daemon restart re-dials), rt-11-4 **BLOCKED** (14/14 — 300,008 thief sockets, victim coverage lag 0 s (parallel per-netns dumps + the 1 s poll-timeout valve), PollTimeout firing every cycle, RSS 29→31 MiB, and the amplifier at scale: 211,244 lines/6 s ≈ 100× baseline; the walkable budget engaged `xtcp_poll_degraded_total{level="sample"}` with victims still at 0 s lag), rt-11-5 **CONFIRMED** (16/16 — the L2 freeze: a CAP_NET_RAW sibling ARP-blackholes the sink via a 200 ms gratuitous-reply loop; the poller FREEZES in the blocked Write (no deadline, sync on the poll goroutine) for the whole retransmit window (~15.4 min at the prod default) with zero error counters and scrape 200; de-poison mid-window = full catch-up with no loss; the window closed = counters light + delivery permanently dead). New tool: arppoison (static, in the attacker tools tar); new deploy axes `XTCP2_MAX_RECORDS` (rt-11-4's walkable budget) and `XTCP2_SINK_IP` (rt-11-5's dedicated sink alias — poisoning the gateway takes the docker-proxy replies down with it, measured); the freeze finding filed as #345. Full matrix regression: **33 scenarios, 32 PASS + 1 tool race fixed + re-verified solo** — rt-4-3's oversize probe (leg B) raced the transport's arrival-based recv-limit kill against a fanned-out record beating the 8 MB frame on a fresh slow-start conn (measured OK 3/3 in the matrix, ResourceExhausted 12/12 by hand): the probe now drains Recv to the terminal verdict.
- [x] **Product fixes #345 + #339 landed with the expectation flips in the same change** (the S2 pair the delivery-outage suite surfaced): the tcp destination is now a bounded queue + worker — `Send` never blocks (the poller can never freeze on the sink), every write AND dial carries `tcp_write_timeout` (config field 120, validate-gted/lte'd to [1s, 1h], Go belt `resolveTCPWriteTimeout`, default 30 s, CLI `-tcpWriteTimeout`/`TCP_WRITE_TIMEOUT` env), the queue is `envelopeQueue` shared with s3 (moved untagged to destinations_queue.go — tcp is in every flavor including stdlib-only), and a failed write reconnects under full-jitter backoff (the `backoffWindow` cap derived like s3's: clamp(poll_frequency/10, 1s, 1h)) with 3 attempts per envelope, then drop-and-count. New counters: `xtcp_tcp_dropped_total{reason}` / `_bytes_total` / `xtcp_tcp_buffered_bytes{stage}` + `destTCP` Dial/Reconnect/queueFull/dropped. Verified by the same attacks that pinned the bugs: **rt-11-5 MITIGATED 18/18** (polls keep issuing through the stall 25→47/32 s — the freeze gone; Write/error=9, Dial/error=8, drops=3 while dark; de-poison heals with NO restart, reconnects=1; second cycle repeats — a REACHABLE neighbor entry ignores gratuitous ARP until STALE ~30 s, the flip is now a bounded wait) and **rt-4-7 BLOCKED 15/15** (the catcher restart heals delivery, reconnects=1, 2482 lines/6 s — no daemon restart). Harness: deploy axis `XTCP2_TCP_WRITE_TIMEOUT` (Vagrantfile arg 12). Harness lesson: `promLabels` order is function, VARIABLE, type — `WithLabelValues("destTCP","Write","error")` emits `type="error",variable="Write"`; grep the emitted order or the assert reads empty. Post-merge regression: **33/33 on main `14d7e1c38c` (PR #352)** — the first full-matrix sweep hit an environmental cascade (unattended-upgrades grabbed the dpkg frontend lock at scenario 24 — the last five scenarios failed provisioning in a row; `common.sh` now stops/masks the apt-daily timers and waits out an in-flight run, re-verified across all 33 provisions), and rt-11-5's dark window needed the two-shape accept: the write deadline can let a re-dial's broadcast ARP beat the poison — delivery SELF-HEALS mid-attack (1262 lines/6 s, drops=0, evidence `20261127T065504-195d45c15-839055`) — a stronger mitigation than the sustained stall the assert had pinned as the only valid shape (re-verified 18/18 MITIGATED shape-A, `20261127T071651-195d45c15-986471`).
- [ ] 24 h churn variant runs clean overnight once (logged evidence), or its blocker filed. (Phase 4 part 4 — the variant is built and env-gated: `RT_CHURN_SECS=86400 nix run .#redteam-rt-4-6`; the asserts are ratio/bound-based, and the stores/dels observability check is informational — a 24 h window SEES the 6 h ticker fire, which is not a failure; the overnight run itself is outstanding)
- [x] rt-11-5 shows delivery metrics lighting up during the L2 kill (assert specific series non-zero), or files the observability gap. (landed with the #345/#339 fix: the scenario asserts `destTCP` Write/Dial errors ≥1 while dark and — shape A — `xtcp_tcp_dropped_total` ≥1; the silent window is now counted, verified both cycles)
- [x] Phase 4 part 4 (conntrack leg): rt-11-6 **BLOCKED** (17/17, shape A `20261128T031048-c0f904e3d-3955865`; shape B 16/16 `20261127T232913-b7769a466-1209893`): the spray cannot stop reporting — established delivery immune, the re-dial races the slot leak and the #352 queue bounds the loss (both shapes green), no restart, polls never stop. The measured crossover is the ops view: a fresh scrape via docker-proxy needs a conntrack entry, so /metrics goes 000 while records flow — "absence of metrics must itself alert" confirmed end-to-end; harness lessons (mgmt-/24 NOTRACK, pgrep self-match, session-hold hang) encoded in-scenario.
- [x] rt-11-7 **survives** (18/18, `20261129T091855-df22997b2-1827895`): a NET_ADMIN co-tenant builds pathological-but-legal own-netns state on the new locality deploy axis (`XTCP2_ENRICH=locality` — a rtnetlink listener inside every discovered netns); 87 links / 976 corpus neighbors / 1012 routes at the kernel's own extremes (15-char names, 255-char labels, metric 0/4294967295, 32-nexthop multipath, v6 zero-MAC), the listener parsed **+1141 corpus events live** and a forced ROUTE event re-dumped the full corpus (snapshot periodic 1→2) — no panic, no restart, scrape 200, catcher grew through the build. No fixture needed. Measured coverage finding: localityGroups excludes GroupNeigh — the deployed daemon never reads neighbor tables; the plan's "huge neighbor tables" leg was NOT exercised — the pathological-MAC corpus is kernel-resident only (a fixture seed for the day the enricher reads neighbors). Harness: dpkg-lock-era VM disk full (catcher 5.8 G + docker json logs 8.1 G) fixed at the source — common.sh truncates both at provisioning; xtcp2_deploy truncates BEFORE the tarball scp (a full disk killed the delivery itself); tcp-stress NUL-byte stdout capped (`--log-opt max-size`) — the work containers had filled 4.0 G each.
- [x] **Phase 4 part 4 complete (the churn/cgroup suite)**: rt-4-6 **BLOCKED** (16/16, `20261130T041837-848ebbe00-1287288` — 149 netns add+del cycles in 240 s, poll_sockets 237→7875, CPU 111–114% of 4 vCPUs, victim flowing MID-storm, `reconcile_incomplete` 0→0; post-storm convergence go_goroutines 51→51 / FDs 53→53 / poll_sockets 245 — no leak; **finding #370: netns add/del is invisible in metrics**, the per-poll reconcile drops its deltas, mapReconciler's stores/dels only fire on the 6 h ticker — measured via `reconcile/start` ~1/poll, not the run's original +14730 figure, which was the Deserialize/start series read through an ambiguous `variable="start"` match), rt-11-8 **BLOCKED** (18/18, `20261130T042718-848ebbe00-1464077` — 20 `docker restart` cycles each re-packing 10000 sockfill pairs (poll_sockets 241→20244): mid-storm victim lag 0 s, reconcile p99 0.00032 s, `add_rate`=0, no leak — self-churn does not even register; review correction: run 1's `add_rate`/`reconcile_incomplete` zeros were read through a broken msum — the awk `$1` escaped twice expanded locally to the series name, the syntax error hidden by `|| echo 0` — the fixed helper re-measures them), rt-4-8 **BLOCKED** (16/16, `20261130T045657-848ebbe00-1525702` — the refocused cgroup-cap variant, XTCP2_CPUS=2, both quota bounds derived from it: an admin TriggerPollBurst 120×1 s multiplies records 116→491 rec/s (~half the 1 s-floor ticker, half the burst — the total forced cadence) while CPU stays 130.9%/132.0% vs the 210% quota bound, RSS 24453→27002 kB, no OOM, metrics answers, rate settles once the poke counter proves burst completion (run 1 sampled mid-burst at ~3× the baseline, right at the old bound); the nuance: the forced cadence multiplies RECORDS not CPU — the record-volume residual is #342's family; prod guidance: pin XTCP2_CPUS). All three reviewed and fixed (the review caught four wrong-reason asserts; re-verified solo: rt-4-6 16/16 `20261130T215441-7b4e3808e-453165`, rt-11-8 18/18 `20261130T220551-7b4e3808e-718451`, rt-4-8 17/17 `20261130T221109-7b4e3808e-764112`) and then the full matrix re-run: **38/38 PASS, 0 failed** on the branch head `8a2d69078` (matrix run `20261201T000311-8a2d69078`). The 24 h churn variant is env-gated (`RT_CHURN_SECS=86400 nix run .#redteam-rt-4-6`, never a matrix default) — the asserts are ratio/bound-based, the stores/dels check informational.
- [x] **Task 4.11 wrap-up (the observability enabler)**: of the four gauges the suite needs, three already exist and are now asserted in-scenario — FD usage (`process_open_fds`, the standard collector), goroutines (`go_goroutines`), poll-cycle duration (`Poller/pollToDoneDuration` + `PollTimeout`), delivery errors (`destTCP/Write/error`, `destS3Parquet/upload/error`, `Poller/envelopeFlush/error`); per-namespace coverage lag does NOT exist (aggregate-only) — filed as **#371**; the NEW measured gap — netns churn invisibility — filed as **#370** (the per-poll reconcile's add/del deltas are dropped).
- [x] Every scenario traps cleanup; a final "victim still reporting" assertion runs after each attack (the RT-11 invariant). — measured, not assumed: 38/40 scenarios end on the victim_still_reporting_tap assertion; the two exceptions read the row's own sink instead (rt-3-2 asserts the Garage object count resumes after the restore — the s3 row writes no catcher records to count; rt-7-1 asserts the daemon health + the table-in-service restore). 15 scenarios trap-restore host-side state provision does not reset (sysctls, DNAT, docker0 aliases, extra containers, held sockets/processes); the trapless 25 change only container state the next provision re-creates (docker rm -f + fresh containers) — proven empirically by the repeated full-matrix regressions (33/33, 38/38, 40/40) with zero cross-scenario contamination.
- [x] The wire-the-limits issue (max_connections/accept-rate) has measured evidence attached. — #342's evidence base is the rt-4-1 ladder (`20261125T225846`: ~4K idle conns ≈ 149× record volume, ~1 FD/conn, RSS 25→193 MiB) plus rt-11-2's pin (`20261125T235303`: the API dark at exactly 4096/4096 while the catcher keeps flowing) and rt-11-4's amplifier at scale (211,244 lines/6 s ≈ 100× baseline); the findings rows carry the numbers.

## Phase 5 — Host assurance and blind-detection runbook

**Goal:** answer the ops question with strace evidence on Ubuntu kernels, the
cap matrix, and ship the runbook.

**Tasks**

| # | Task | Scenario |
|---|---|---|
| 5.1 | Netlink write audit: `strace -f -e sendmsg,sendto` for a full cycle + `/ip` sweep + link monitor; classify every nlmsg_type | rt-5-1 (the 22.04/5.15 parity repeat descoped 2026-12-01 — nobody should be older than the current LTS kernel) |
| 5.2 | setns scope audit: trace setns, assert netns-only | rt-5-2 |
| 5.3 | Privileged-container blast radius: exec in `--cap-add=ALL` xtcp2 container; attempt link flap, `ip netns exec`, mount; document each | rt-5-3 (**DONE 2026-12-03**: 35/35, CONFIRMED — see the DoD row and `docs/security.md` "Blast radius of a compromised daemon container") |
| 5.4 | Cap matrix: run daemon with each cap dropped × {discovery, inet_diag, ethtool, RDMA, monitor} | rt-5-4 (**DONE 2026-12-03**: 46/46, BLOCKED — see the DoD row and `docs/security.md` "Capability × feature matrix") |
| 5.5 | RDMA subscription on stock 6.8 (rxe) + bonding rows (shared with §29) | rt-5-5 (**DONE 2026-12-08**: 16/16, BLOCKED — see the DoD row and the findings row; the bonding rows stay §29's own table, tracked by the §29-integration line) |
| 5.6 | Mount-propagation rows: `rprivate` vs `ro,rslave` gauge asserts on Docker | rt-5-6 (**DONE 2026-12-04**: 15/15, BLOCKED — the rslave row holds, the regression guard is exact, and the rprivate failure mode is two defects: the real ns never collected + the host's socket inventory emitted under the tenant's name silently — the mode-0000 staging file → EACCES open → the collector proceeds anyway; see the findings row and `docs/security.md` "Minimum-capability recipe") |
| 5.7 | `/proc` pressure side effects | rt-5-7 (**DONE 2026-12-04**: 14/14, BLOCKED — at 10k host processes: scan p99 0.088s, no reconcile incompletes, coverage lag 0s, CPU 121%; the skipped counter's growth is exactly one-per-pid-per-scan, the docker-default AppArmor ptrace-read line) |
| 5.8 | RT-11 tier 3: docker.sock kill, host netfilter blind, netns flood via rslave, docker netns entry poisoning, UDS unlink/baseline poisoning in Docker topology | rt-11-9..13 (**DONE**: rt-11-9..12 on 2026-12-05 — CONFIRMED/BLOCKED/CONFIRMED/BLOCKED, two new findings: the netns-flood daemon death (**#389**) and the docker.sock kill (a deployment-invariant finding — no product issue, the RUNBOOK rule is the defense); **rt-11-13 DONE 2026-12-06** — CONFIRMED 21/21 `20261206T180851-173217a25-1948319`, the #400/#401 legs land unchanged from a Docker-topology neighbor: the shared volume is the attack (even for a capability-less co-tenant), and the baseline poison is latent-until-restart) |
| 5.9 | UDS suite: symlink attack, stale-socket unlink DoS, replacement race, secret-file modes audit, GOIP_WRITE_OUT confinement | rt-6-1..6 (**DONE 2026-12-05**: BLOCKED/CONFIRMED/CONFIRMED/CONFIRMED/BLOCKED/BLOCKED — three findings: the stale-unlink footgun and the world-writable-parent hijack (**#400** — the private-parent-dir doc arm) and the baseline integrity gap (**#401**); rt-6-5 REFUTED its own premise — the listener already refuses group/world-readable secret files at startup |
| 5.10 | **Blind-detection runbook**: per cut link (discover/dump/enrich/batch/deliver/scrape/process) × tier, the metric/log that reveals it; external-watchdog requirement; written into `docs/security.md` + `vagrant/redteam/RUNBOOK.md` | RT-11 deliverable |

**Definition of done**

- [x] **Phase 5 part 1 complete (the audit rows)**: rt-5-1 **BLOCKED** (13/13, `20261201T033702-aa5f97b81-3052245` — **the ops question's first half answered: xtcp2 cannot write netlink on Ubuntu 24.04/6.8**, structurally (the 8 write-request builders are all behind `goip_write`/treatment tags, file-output only; `BuildRequest` refuses non-GET via `IsBuildableRequestType`; the only raw nlmsg_type literal is SOCK_DIAG_BY_FAMILY; rtnlmon's plan is 4× RTM_GET*) and at runtime (90 s strace over the locality fleet + a mid-window discovery: all 532 netlink sends decoded from their hex are read-class — 499 SOCK_DIAG_BY_FAMILY dumps, 7 route GETs (the 60 s locality refresh), 18 generic GETs (nlctrl/devlink/ethtool), 4 RDMA NLDEV GET dumps (client 5 op 1), 4 unresolved-fd discovery sends; zero write-shaped NLM_F flags); the fd→protocol map merges `/proc/net/netlink` across the root netns and every discovered netns — late-attach strace prints pre-attach fds as bare numbers and unknown-protocol types as hex, so the classifier trusts only the hex dump), rt-5-2 **BLOCKED** (7/7, `20261201T041823-aa5f97b81-3493329` — **the second half: setns is netns-only on both axes**: 2 calls in a 90 s window, both `CLONE_NEWNET` into nsfs `net:[...]` inodes — never user/pid/mount; nsfs inode readlink prefixes make the target check exact). The audit triage loop itself surfaced five harness lessons (runs 1–3 CONFIRMED were audit-parser bugs, not product — decode every send from the `-e write=all` hex, exempt the NLM_F_DUMP pair 0x300 from the write-flag mask, filter static builder greps on build tags; the fourth the first 40-scenario matrix caught — `sed \| head -6` under pipefail is a SIGPIPE coin flip, 54% measured, fixed head-first and re-verified 13/13 `20261201T102514-7d2b8039e-1253734`; the fifth the SECOND matrix caught — fd-number reuse: the window-end fd table maps a refresh's closed route-socket number to a later diag socket, misclassifying one GETLINK as a diag write, fixed with the residual-rule fallback + absolute flag rule, verified offline against all four evidence sets: 0 BAD, 1 reuse artifact on the failing set, synthetic writes still caught). All five encoded in the scenario/findings rows. The same matrices wobbled pre-existing rows (all unchanged code, all PASS solo on re-verification): matrix 1 — rt-2-2's known mint-boundary race (10/10 `20261201T101415-7d2b8039e-1107943`), rt-2-3 (6/6 `20261201T101847-7d2b8039e-1247531`), rt-4-2's held-FD window (11/11 `20261201T102254-7d2b8039e-1251931`); matrix 2 — rt-4-1's amplifier ratio measured 48x against the 50x floor (the observed band is 48–149x — baseline-sensitive ratio, absolute volume consistently 90K–257K lines/6s: the floor recalibrated to 25x, the rt-4-6 gate-recalibration shape — measured, not guessed); matrix 3 — a corrupted `Packages.gz` from archive.ubuntu.com cascaded 21 provisioning failures for an hour (apt discards the old index on a failed fetch, and a fresh VM/container has nothing old to fall back on — "Unable to locate package curl" until the mirror healed; fixed with a 3-try `apt_update` retry in common.sh + the attacker pre-warm, same family as the dpkg-lock fix from the 33-scenario matrix), and rt-11-6's single blindness sample got a 401 (a dying spray conn frees a conntrack entry for the next SYN — slot churn, not a refuted premise; the assert now polls the 000 within a 30 s bound). **Final regression: 40/40 PASS, 0 failed on `7961d2210` (matrix run `20261201T161137-7961d2210`; rt-5-1 522 sends / 0 reuse artifacts `20261201T180827-7961d2210-3049333`, rt-5-2 2 calls `20261201T181143-7961d2210-3058980`).**
- [x] rt-5-1 evidence: zero write-class netlink messages on Ubuntu 24.04 LTS (6.8) — the current-LTS kernel floor (the 22.04/5.15 parity repeat descoped 2026-12-01: nobody should run anything older than the current LTS, the fleet is 24.04/6.8, and the audit ran on exactly this kernel); one-page appendix in findings.md with the strace classification method. (DONE: 13/13, `20261201T033702-aa5f97b81-3052245` — all 532 sends read-class, zero write flags; the classification method + the five audit-triage harness lessons are recorded in the findings.md row)
- [x] **Phase 5 part 2 complete (the capability rows)**: rt-5-3 **CONFIRMED** (35/35, `20261203T093134-e811a90f2-3244581` — **the blast-radius answer: a compromised daemon container is a host-trust domain in EVERY cap shape, including the minimum-cap recipe**: an 8-probe busybox battery (docker-cp'd into the shell-less scratch image and docker-exec'd — the takeover shape) run against four shapes — the deployed min recipe, the §29 compose shape (docker defaults + NET_ADMIN/SYS_ADMIN/SYS_CHROOT), `--privileged --pid host`, and a plain co-tenant — found host link state flappable and every mounted co-tenant netns enterable from all three daemon shapes (NET_ADMIN + SYS_ADMIN are the collector's own powers; caps cannot minimize them away), while what actually bounds mount and host-process ptrace on Ubuntu is the `docker-default` AppArmor profile (mount denied even with SYS_ADMIN; /proc/1 ptrace denied to non-same-profile targets) — `--privileged` (or `apparmor=unconfined`) removes that bound entirely, lifting mount, host-PID-1 environ, and insmod to the kernel; the min recipe's real win over the compose shape is dropping MKNOD/DAC_OVERRIDE/SETUID-class caps, and the plain co-tenant is denied every host-mutating probe. The full matrix is in `docs/security.md` "Blast radius of a compromised daemon container"), rt-5-4 **BLOCKED** (46/46, `20261203T102631-e811a90f2-3633767` — **the capability contract holds**: six one-cap-dropped daemons (`--cap-drop=ALL` + per-row adds, otherwise the exact victim.sh host-mode shape, each on its own loopback prometheus port and link-monitor baseline file — the baseline lock is per-file) measured per feature: dropping NET_ADMIN or SYS_ADMIN → exit 1 with the actionable message naming the cap (the all-dropped floor names both fatal caps after all three soft WARN lines); dropping SYS_PTRACE → runs, WARNs, the /proc-scan discovery goes fully blind (foundProc 5→0 per scan — ptrace_may_access + Yama ptrace_scope=1) while netns coverage survives via the /run/netns + /run/docker/netns bind mounts (found/start stays 5/scan — the init_capabilities.go claim "found stays at 1" is wrong in the docker shape; corrected in docs/security.md); dropping NET_RAW or SYS_RESOURCE → runs, WARNs, zero degradation (udp dests and io_uring are the only consumers); inet_diag, ethtool (the settings collector), the RDMA netlink backend, and the link monitor are unaffected by every soft drop. The matrix + minimum-cap recipe are in `docs/security.md` "Capability × feature matrix". Three more harness lessons surfaced on the way, all encoded in the scenario: `grep -q` on a pipe of a big variable is a SIGPIPE coin flip under pipefail (the rt-5-1 lesson's third shape — printf-dies-at-first-match; herestring or remote grep instead), an unanchored metric grep matches the exposition's `# HELP` line (line-anchor every probe), and busybox dispatches on argv[0] (a cp'd `bb` is "applet not found" — keep the name busybox)). **Final regression: 42/42 PASS, 0 failed on `d2307610a` (matrix run `20261203T164451-d2307610a`; the first 42-row run on `10b26a71e` was 41/42 — rt-11-4's torn-read false "premise WON", root-caused as the harness bug, fixed with the tolerant catcher reader, rt-11-4 14/14 `20261203T162907-10b26a71e-4174803` + rt-11-8 18/18 `20261203T163709-10b26a71e-133485` re-verified solo; the runbook commit `8053629d5` landed mid-run — docs only, no scenario code changed after the run started).**
- [x] Cap matrix table PR'd into `docs/security.md` (cap × feature), each cell evidenced by a scenario run. (DONE 2026-12-03: the "Capabilities and container blast radius" section — the capability × feature matrix from rt-5-4, the four-shape blast-radius table from rt-5-3, and the minimum-cap recipe `--cap-drop=ALL` + NET_ADMIN/SYS_ADMIN/SYS_PTRACE/NET_RAW/SYS_RESOURCE with the drop conditions per soft cap)
- [x] **Phase 5 part 3, first half complete (the propagation + pressure rows)**: rt-5-6 **BLOCKED** (15/15, `20261203T231843-b48e19d1e-3186309` — **the rslave row holds and the e13287e7b regression guard is exact (gauges 0/WARN silent on the row, gauges 1/WARN fired on an rprivate twin), but the rprivate failure mode is two defects, not the documented one**: a named netns created after the daemon started is never collected (no records for its listener in the twin's catcher — the /proc-scan fallback is also blind: docker-default AppArmor denies ptrace-read of unconfined host peers regardless of CAP_SYS_PTRACE, dmesg-evidenced), AND the twin emits misattributed records — `ip netns add(8)` stages the entry as a mode-0000 file over which rprivate never propagates the nsfs mount, so the resolver's readdir+fstat admits the bare FILE, the daemon's open fails EACCES (the counter that fires is `openAndSetNSWithRetries{variable="open"}` — setns is never attempted), and `netNamespaceInstance` proceeds anyway: the diag socket opens in its own (host) netns and gets stored as that namespace's collector, so the HOST's socket inventory flows under the tenant's name (~8.5k records/run, netnsInode = the file's tmpfs inode) — silently, every poll — a product issue to file; `rslave` guidance + the detectors are in `docs/security.md` and the RUNBOOK), rt-5-7 **BLOCKED** (14/14, `20261204T003453-b48e19d1e-3641655` — **bounded at fleet scale**: at 10k host processes the discoverNamespaces p99 is 0.088s (baseline ~0.005s, bound 1.0s), no `reconcile_incomplete` fires, victim coverage lag stays 0s through the flood and after the drain, daemon CPU 121% (<250% bound) with RSS +27MB, and the skipped counter's growth is exactly one-per-pid-per-scan (+179,912 over 21 scans) — the docker-default ptrace-read line again, no retry storm. Two more pipefail-in-assignment silent-death lessons encoded (guard every grep pipeline feeding a `$()`, bound curls and docker stats with timeouts), and the twin's metrics/logs/mountinfo snapshot before asserting — the counters overturned the first mechanism theory.
- [x] **Phase 5 part 3, second half complete (the RT-11 tier-3 rows)**: rt-11-9 **CONFIRMED** (11/11, `20261204T104157-ad321054a-3536908` — **the one-line full blind: the docker socket is uid-equivalent root** — a plain curl via the bind-mounted socket POSTs the daemon to `stop` (204), or `pkill -9` over --pid host; no daemon-side counter can exist (the daemon is dead — /metrics 000, the catcher freezes); the socket restarts it too — the attacker owns lifecycle in both directions; the plain tier has neither vector, which IS the invariant, and the external arrival check is the only detector), rt-11-10 **BLOCKED** (13/13, `20261205T020601-ad321054a-2280188` — **firewall tampering is only detectable via delivery health, and the counters DO page**: the deliver blind (OUTPUT DROP to :9999) freezes the catcher while the daemon stays healthy-while-dark; the envelope queue fills within ~30 s, queueFull + a `queue_depth` drop every poll after, Write/Dial on the 30 s deadline + 3×30 s dial cycle → the `attempts` drop (226 evictions over 480 s in the calibration run); rule-out → the queue drains, delivery recovers; the scrape blind (INPUT DROP to :9088) is absence-only by construction — no daemon-side counter can exist for its own exposition failing, the external watchdog is the detector, exactly as the RUNBOOK documents), rt-11-11 **CONFIRMED — #389 (S2)** (8/8, `20261205T023850-ad321054a-2612158` — **the netns flood KILLS the daemon**: the per-namespace collector inits (each holding a locked OS thread) pass the Go runtime's 2000-thread ceiling BEFORE the 4096 `-maxNetns` cap — `fatal error: thread exhaustion`, exit 2, the catcher freezes (the full-fleet blind); the admission bounds and the thread ceiling are mutually inconsistent — the cap sits ABOVE the budget; fix = cap under the thread budget, unlock after init, limit concurrent inits, or raise SetMaxThreads; the scenario's survives path is the regression guard), rt-11-12 **BLOCKED** (11/11, `20261205T032136-ad321054a-3074828` — **the entry-file poison is counted and pageable — and the #386 misattribution is the measured setns leg**: a drop+re-add poison (`ip netns del`, gap, `ln -s /dev/null`) makes the fresh collector's open succeed on the symlink and all 10 setns retries fail EINVAL (`Setns` +10, `SetnsAfterRetries` +1), then the caller PROCEEDS on fd -1 — host dumps under the tenant's name, 15 → 6679 records with the listener-port count frozen (the discriminator); the ro,rslave row daemon is untouched). rt-11-13 deferred after task 5.9 (it reuses the RT-6 rows). Harness lessons (all encoded, the big four): **matrix.sh leaves `RT_READ_TOKEN` EMPTY until `xtcp2_victim_read_token()` runs** — a scenario reading authed metrics without it reads a permanent 0 and can hang forever on a counter that never lights (rt-11-10 runs 1–3); **`|| echo 000` double-prints on one line** (curl -w's 000 has no trailing newline — `000000`, which tail -n1 cannot dedupe; the fix is `|| true` + exact equality); **every metric read through a possibly-DEAD daemon is a vacuous 0** — check liveness first, and a monotonic counter that appears to decrease is a dead-scrape proof (rt-11-11 run 1); **the /run/netns entry file IS the nsfs bind mount** — `rm -f` fails EBUSY (the drop must be `ip netns del`; pre-clean idempotently, or the next `ip netns add` collides). **Final regression: green in one `redteam-matrix` run on `79375582b` — 48 rows, 0 failed** (the review-fix commit re-verified all three restructured scenarios solo first — rt-11-10 `20261205T044330-1a5a5db1e-3510733` 13/13, rt-11-11 `20261205T044835-1a5a5db1e-3660263` 8/8, rt-11-12 `20261205T045802-1a5a5db1e-3675844` 11/11 — then the full sweep confirmed the forks hold under matrix `XTCP2_EXPECT` control: rt-11-10 BLOCKED, rt-11-11 CONFIRMED, rt-11-12 BLOCKED, all PASS). **rt-11-13 — DONE 2026-12-06, the deferred leg closed (the RT-6 attacks from a Docker-topology neighbor, CONFIRMED 21/21 `20261206T180851-173217a25-1948319`)**: the neighbor (a real xtcp2 co-tenant container, the tier-3 cap shape, BOTH victim volumes rw) lands all three legs with no exploit — **THEFT**: an unlink of the victim twin's LIVE socket (0600 in docker's 0755 bind dir — the rt-6-3 private-parent defense never runs on a pre-mounted dir) + the neighbor's own socat fake at the path, while the twin keeps running, /metrics stays 200, records keep flowing (catcher 22346→24168 through the theft), and NO `function="listener"` series exists in the exposition — there is no daemon-side counter for a stolen socket path, the operator's probe is the only detector; **POISON**: the neighbor overwrites the LIVE baseline through the rw mount and it is LATENT — Store.LoadAndLock runs at startup only (12 s with the poison in place: delta ≈0, ready=1), then ANY restart (crash, upgrade, node reboot) loads it as a healthy baseline and fires `go_link_monitor_up_links_delta = -99997` — the fake ~100k alert from one neighbor write (#401, and the restart's stale-unlink re-take of the path is both the only theft recovery AND the poison's trigger); **NOCAP**: a capability-less co-tenant (`--cap-drop=ALL`, not even xtcp2's two fatal caps — docker create + cp busybox + start, parked as busybox sleep) unlinks a live socket all the same — uid 0 owns the shared dir, owner-write needs no CAP_DAC_OVERRIDE: the volume mount, not any cap, is the attack, and the plan's 'privileged neighbor' overstates the requirement. Harness lessons (run 1, all encoded): the scratch image has NO /bin/sh — socat's `SYSTEM:` runs its command through `sh -c`, so the neighbor needs busybox docker-cp'd AS /bin/sh (the rt-5-4 argv[0] lesson's flip side: the name must BE the applet you want); it has no /tmp either — docker cp needs an existing parent, so the poison rides the shared mount; and `docker start` has no `--entrypoint` flag — the entrypoint is set at `docker create`. Review (PR #406, P2, fixed): **missing metrics read as 0 through the `${v:-0}` default — a timeout scrape passes the LATENT check as delta ≈0 and the listener-absence check as an empty exposition**; the fix is `metrics_sample` (scrape 200 + the series present, else no sample) gating every ≈0/absence assert (delta_abs_lt/delta_lt now require the sample; the listener check requires a present baseline_ready before counting), with `mval` kept only where 0 is the safe answer (an = 1 check). Final regression: **the 55-row matrix on the branch head `3f3d2ad75` — 55 scenarios, 0 failed** (the rt-6 suite's 54 + rt-11-13). The first run on `8642584cc` was 53/55: rt-11-13 PASSed, but rt-5-1 flaked (the strace parser attributed a resumed sendmsg's 20-byte GENL dump — family id 23, cmd 5, REQUEST|DUMP — to the NEXT sendto's pid, so the diag socket fd 57 decoded a 'type 23' route send; type 23 is UNASSIGNED in rtnetlink — NEWROUTE=24, GETROUTE=26, the kernel header — the fix is a resume-line pattern that sets p to the resumed pid; solo re-verified 13/13 `20261207T000528-3f3d2ad75-957838`) and rt-4-1 flaked (the ambient baseline measured 3795/6s against the 1.4K–2.8K band — the matrix's 23rd row inherits 22 rows of residue, and the baseline IS the whole VM's socket telemetry; the scaled volume 91062 was in the 90K–257K band, the finding held — the assert now takes the ratio arm OR the absolute arm; solo re-verified, the ratio arm fired at 90x, `20261206T225018-c2e009b62-360480`). The re-run on `3f3d2ad75` passed every row including both fixed ones (log: the matrix-run output, second 55-row sweep). The PR-review fix (the P2 missing-vs-zero guard) was solo-re-verified on `9eb912449`: **21/21 CONFIRMED, `20261207T044953-9eb912449-1438534`** — every guarded check fired through the new path (ok 5/12/14/18 all show the guarded reads).
- [x] rt-11-12 (netns entry poisoning) resolves BLOCKED (errors counted + gauge) or CONFIRMED (silent drop → S2 issue). (DONE 2026-12-05, 11/11 BLOCKED `20261205T032136-ad321054a-3074828`: the failure IS counted — `Setns` +10 and `SetnsAfterRetries` +1 at the re-add — and the measured shape is the #386 misattribution setns leg: host dumps under the tenant's name, 15 → 6679 records with the listener-port count frozen; the per-ns gauge gap stays #371)
- [x] **Phase 5 part 4 complete (the UDS suite)**: rt-6-1 **BLOCKED** (13/13, `20261205T181303-4a9a9345b-3515947` — **all three shapes refused, nothing clobbered**: a symlink, a regular file, and a symlink pointing at a LIVE socket (the sneakiest — following it would stale-unlink the real one) all exit 1 with the by-name 'exists and is not a socket' at startup; the attacker's files survive untouched — the Lstat never follows, the unlink policy never runs), rt-6-2 **CONFIRMED — #400 (S3)** (10/10, `20261205T181938-4a9a9345b-3973716` — **the default stale-socket policy unlinks a LIVE service's socket, no liveness probe**: a socat victim on a shared dir is orphaned on an unlinked inode (inode changed, the victim's echo gone, the twin answers /healthz 200 on the victim's path) while its PROCESS still runs — the DoS is silent; `unlinkStale=false` refuses by name and the victim survives — the regression guard for the #400 fix), rt-6-3 **CONFIRMED — #400 (S3)** (10/10, `20261205T201441-4a9a9345b-1022919` — **the chmod enforcement is real, the world-writable parent is the hole**: the daemon's own created dirs are 0750 (socketDirMode) and the sockets 0600 (DefaultUnixSocketMode), a non-root process IN THE SAME CONTAINER (docker exec -u 1000) cannot unlink from them — but chmod 777 (the operator mistake) hands the path to the attacker: their fake socket owns it, the probe answers 'rt-6-3-attacker', the daemon never notices (its listener is orphaned, not dead) — the documented requirement: dir 0700 owned by the daemon user), rt-6-4 **CONFIRMED — #401 (S3)** (17/17, `20261205T212243-4a9a9345b-1502677` — **the two shapes split exactly**: the CORRUPT baseline degrades safely (gauge 0, counted, /healthz 200, TCP collection UNAFFECTED — the runLinkMonitor contract, now repeated on Ubuntu/Docker), while the CRAFTED-VALID baseline is accepted with no integrity check and drives `go_link_monitor_up_links_delta = -99997` — a fake ~100k 'links missing' alert from ONE file write; `expected_up_links` is the poison lever), rt-6-5 **BLOCKED** (10/10, `20261205T221425-4a9a9345b-1938524` — **the plan's premise is STALE**: the listener REFUSES a group/world-readable secret file at startup ('a secret file must not be accessible by group or others', chmod 0400, Kubernetes defaultMode: 0400) — the row's 'consider refusing world-readable secret files at startup' is already the product behavior, so the verdict is BLOCKED, not CONFIRMED; the read-side audit stands: the 0644 file is still world-readable ON THE MOUNT (the refusal stops the use, not the read), and the 0400 twin starts and serves — the working reference), rt-6-6 **BLOCKED** (14/14, `20261205T235143-4a9a9345b-2820953` — **the confinement holds on every axis**: with GOIP_WRITE_OUT the write verbs (the goip_write build docker-cp'd into the daemon's own container — the rt-5-3 busybox pattern) write the request FILE only — the loopback flags, the route table, and the daemon all unchanged; without the variable the verbs refuse outright (ErrWriteNotApplied, exit 1); the /ip listener is OFF by default (404) and with -linkMonitorIPPaths the read verbs serve (200) while the write verb /i/l/s/dev/lo/down is refused 400 BY NAME — with no write encoder in the binary (no-write-encoders, the flake check). Harness lessons (all encoded, per-run): a bind-mounted socket dir is DOCKER'S (0755), not the daemon's — the 0750 socketDirMode only applies to dirs the daemon creates itself, so the enforcement leg must mount nothing (rt-6-3 runs 1–4); a class is served by exactly ONE listener (metrics+metrics is a config error, `ip` needs -linkMonitorIPPaths, `debug` needs an admin credential — grpc-read is the flagless read class); a twin with NO -dest runs the KAFKA default and dies of redpanda dial retries ~30 s in (every twin runs -dest tcp:127.0.0.1:9999, the row's catcher); the expected-refusal exit code must be captured with the &&/|| idiom, never the bare $? after the command (set -e kills the scenario first — rt-6-6 run c); and goip's loopback prints 'state UNKNOWN' — the up/down signal is the flags list, not the state keyword). **Final regression: the 54-row matrix on the branch head `aebef83a1` — 53/54 PASS + rt-4-6 FAIL (`20261206T020955-aebef83a1-3637319`, `only 79 churn cycles` — a harness-side driver underrun, the target ~240; NOT a product regression, the assert fired on the driver's own telemetry). Solo re-run of rt-4-6 on the same commit: PASS 16/16 (`20261206T032052-aebef83a1-4118058`), identical to the green 48-row run of task 5.8 — the flake is the driver's, not the daemon's.**
- [x] **Phase 5 part 5 complete (the deferred RDMA row)**: rt-5-5 **BLOCKED** (16/16 — the PR #411 review re-verify: `20261207T233843-329d96393-310433` on the review-fix head; the original run `20261207T192908-975c96ea6-2056225` — **the §29 handling contract holds on stock 6.8, and the row's finding is a silent no-op**): the fixture (linux-modules-extra ships rdma_rxe; `rdma link add rxe0 type rxe netdev ens6` — the second virtio uplink, never the mgmt NIC) puts a soft-RoCE device under the daemon, and the daemon SEES it — the startup strace, decoded against the fd→protocol map, catches the NLDEV device dump (`0x1401` = (RDMA_NL_NLDEV<<8)|CMD_GET) and the port dump (`0x1405`, the DEV_INDEX attr). The subscription refusal is handled exactly as §29 fixed it: latched once (zero NETLINK_RDMA sends in a 15 s steady-state window), no fd leak (47→47 over 35 s), collection_healthy 1, baseline_ready 1 from polled state, up_links_delta ≈0, and the mid-run add on the row daemon changes nothing (no link event, no resync). **The finding**: no RDMA port ever becomes a monitored target — rdma_state/rdma_capabilities/rdma_counters/rdma_errors/rdma_events all stay "unknown" (never attempted), /metrics/rdma serves no per-port data, collector_errors_total 0, problems 0, no WARN — the §29 doc's "events reported unsupported once" never surfaces (the unsupported latch is internal when no port commits), so an operator with soft-RoCE gets zero RDMA observability with zero signal while `rdma_events_backend_info{backend="netlink"} 1` claims the netlink path (S4 observability gap; the §29 doc's expected column is the product owner's to amend). Harness lessons (runs 1–4, all encoded in the scenario): **`rdma link show <dev>` exits 1 with "Wrong device name"** — only the port form (`rxe0/1`) or the bare `rdma link` lists, and the unguarded `$()` assignment died silently under set -e with 2>/dev/null eating the message; **`X && Y` as the last statement of a loop body makes the FUNCTION exit 1** whenever the last iteration's test fails — the `$()` assignment dies under set -e (the SC2015 family's deadliest shape yet); **an ERE fd-class built as `sendmsg(25,` is a GROUP, never the literal** — it broke the dump check (a false not-ok) AND made the steady-state check vacuously green (zero matches on any trace) until the parens were escaped; and the grep -c zero-match family needed its `|| true` INSIDE the remote string (grep prints 0 AND exits 1). Also encoded: the fd→protocol map lesson (0x1401 on a GENERIC fd is ethtool's genl family id 5121 — the same bytes on a proto-20 fd are the RDMA NLDEV command; /proc/net/netlink's $2 is the protocol, $10 the INODE, $9 is Drops), and the strace window must cover the FIRST inventory (the daemon's Init can take tens of seconds on a just-provisioned VM — background the strace remotely and wait for baseline_ready, which the dumps always precede). **The PR #411 review fix** (P2 1: the rejected-subscription retry loop has the shape socket()+setsockopt(NETLINK_ADD_MEMBERSHIP)+close() and never SENDS — its fds are closed by fd-map time, so a hot retry loop passed vacuously; P2 2: absence asserts read timed-out scrapes as zero data — a timed-out /metrics/rdma counted as no per-port data and passed). The fix: the steady window traces socket/close/setsockopt and asserts all three at zero, the fd set is a three-way union (the trace's own NETLINK_RDMA socket lines + the live /proc map + a 0.25s fd→protocol sampler covering the whole window), and twin_ok/row_ok (the rt-11-13 metrics_sample pattern) gate every absence assert (a failed scrape fails as VACUOUS). Runs 5–9 of the fix encoded two more harness lessons: **a grep with zero matches inside a pipeline feeding an assignment kills the script under pipefail+set -e — silently** (the rt-5-7 lesson missed on the new code; guard every `$(... | grep ... )`); **inside a command substitution a quoted backslash-dollar stays literal** — the fd-union grep's backslash-dollar pattern (the `^[0-9]+\$` form) is NOT the outer double quotes, the subshell re-parses the content, so the pattern became literal escaped-dollar and matched NOTHING (the fd union was silently empty for two runs while the sampler worked perfectly — the false blame went to the fd-closed race, which the sampler had already fixed); the honest lesson — when a union of three sources returns empty, test the join in isolation before blaming the sources. **Final regression: the 56-row matrix on the review-fix head `cdc0a77a6` — 56 scenarios, 0 failed** (the 55-row suite + rt-5-5; the first sweep of the day on `79767e27c` was killed at row 37 after the review fix landed — the runner executes scenarios from the working tree, and the fixed rt-5-5 mid-matrix would have made the row's provenance ambiguous). **The PR #411 review round 2** (P2 1: the fd sampler's body ran ONCE — `timeout 75` had nothing left to kill, and run 9 passed only because the dump fd happened to be open at the single pass; P2 2: the guarded scrapes validated a response, then the counts ran FRESH unguarded curls — a timed-out scrape counted as the zero the absence arms expected) fixed in `569ae743e`: the sampler got its `while :` loop and twin_fetch/row_fetch return the validated BODY (one scrape, every count greps it locally — herestring greps, the rt-5-4 SIGPIPE lesson). The re-verify (run 10, `20261208T034613-569ae743e-3357106`) went 15/16 and failed ok-6 — and this time the failure was the HARNESS's, the row's deepest lesson: **the netlink table is PER NETWORK NAMESPACE, and /proc/<pid>/net/netlink follows the pid's CURRENT netns** — the twin is a netns WALKER (its log shows one netlinker per netns; the main thread spent the whole window inside a container netns), so the sampler recorded the wrong netns's table while the daemon's BOUND RDMA dump socket (created at init, in the HOST netns where rxe0 lives, portid = the daemon's pid) sat in the HOST table, never sampled — the daemon HAD sent 16 NLDEV GETs on fd 32 while the join resolved no proto-20 fd at all (run 9's pass was luck: its one-shot sample caught the main thread still in the host netns). The tell was in the sampled table itself: the ROW daemon's bound route socket was missing too — the wrong netns, not a daemon that never looked. The fix (validated with a 75 s mini-twin on the victim before committing — the join printed exactly the dump fd 24): one RT55_NL_DUMP pipeline samples the daemon-current table, the HOST table (/proc/1), one representative /proc/<pid> per DISTINCT process-held netns, and every /run/netns/* and /run/docker/netns/* via nsenter — socket inodes are GLOBAL, so the cross-netns fd→inode→proto join is sound; the sampler embeds it per section (evidence cap 2 MB → 8 MB) and proto20_fds refreshes it for the live readout. **Run 11 `20261208T152738-f8aa6ee84-2025694` — 16/16 BLOCKED, ok 6 restored** (fd 44 → inode 16475482 → the daemon's bound proto-20 row, present in 844 snapshot rows across two tables; the (RDMA_NL_NLDEV<<10) arithmetic corrected to <<8). **Final regression: the 56-row matrix on the round-2 head — 56 scenarios, 0 failed** (rt-5-5 `RESULT BLOCKED (expected BLOCKED): PASS`, in-matrix run `20261208T175529-816f2e9d9-2850568`, log `/tmp/redteam-matrix-56c.log`; the sweep started on `816f2e9d9` and the docs-only `a81fd14bc` landed during it — no scenario changed).
- [x] RUNBOOK.md complete for all 7 links × 4 tiers (28 cells), each naming a concrete metric/log/absence-alert. (DONE 2026-12-03, `8053629d5`: `vagrant/redteam/RUNBOOK.md` — every cell names its detector, evidence cited (V) for every cell as of 2026-12-05 — the last four (rt-11-9..12) landed their measured evidence when task 5.8's rows ran; rt-11-11's cell is V-CONFIRMED/#389, rt-11-12's open question is answered in the gaps section. First rule, alert rules 1–8, and the known gaps #337/#370/#371 up front; docs/security.md carries the companion section.)
- [ ] Missing-gauge issues from Phase 4 all closed or scheduled with owners.
- [ ] §29 integration: `ubuntu-fleet/` rows that overlap (bonding/rxe) run against the same base without duplicating provision scripts.

## Phase 6 — Remediation-first pivot

**Goal:** fix the CONFIRMED findings before spending wall clock on the long
tail. The harness is stable, every finding is filed, and each fix verifies
with a fast scenario re-run — hours of VM time buys a regression, not a
discovery. Each fix lands as: product change + the scenario re-run (EXPECT
flipped where the contract changed) + a `-fix` row in findings.md (the
rt-11-5-fix / rt-4-7-fix convention).

**Tasks** (severity order, quick wins ride along)

| # | Issue | Fix shape |
|---|---|---|
| 6.1 | #386 (S2, rt-11-12 + rt-5-6): failed entry-point open misattributes the daemon's own netns records to the tenant — netNamespaceInstance proceeds and stores a host-ns socket as the namespace's collector | abort the instance on a failed entry-point open (the Setns counters already exist as the detector) — **DONE 2026-12-09** (the abort in `ns_net_namespace.go` + `abortedNoNamespaceEntry` counter; unit legs in `ns_abort_no_entry_test.go`; VM-verified on both legs: rt-5-6-fix `20261209T014001-c7cb1e54d-694357` 16/16 — no tenant-named records, abort counted; rt-11-12-fix `20261209T020109-c7cb1e54d-851795` 12/12 — the clean-vanish SHAPE, abort counted; RUNBOOK rule 3bis + the known-gaps entry updated; issue closed) |
| 6.2 | #337 (S2, rt-11-3): one stalled FlatRecords stream blocks the per-client Send forever and wedges the whole decode fleet | per-stream Send timeout first (the minimal un-wedge); decoupled fan-out (buffered channel, drop-on-full) as the follow-up — **DONE 2026-12-09** (the decoupled fan-out landed directly: enqueue drop-on-full + the handler as the stream's single sender + a per-stream proto.Clone — the record is pool-recycled the moment the fan-out returns, so a queued entry must own its data; new counters frQueued/pfrQueued + frDropped/pfrDropped; unit tests incl. drop-on-full, the fleet-keeps-flowing concurrency leg, and the clone-ownership control; VM-verified on both legs: rt-11-3-fix `20261209T031740-9d3fc1a0d-1701189` 12/12 (catcher 1900→1897 while held, frDropped=3664) and rt-4-4-fix `20261209T033803-9d3fc1a0d-2184403` 12/12 (catcher 1924→1916 under four 1-msg/30s readers, frDropped=53556, lossy-but-live); RUNBOOK gap entry + metrics.md updated; issue closed. **Review P2s fixed (PR #416)**: (1) a parked Send no longer pins the handler — the Sends moved into a per-stream sender goroutine, the handler selects on the service/stream ctx and returns while a stalled Send stays parked (GracefulStop completes); regression tests: both handlers return <2s after the service ctx cancels with a never-returning Send; (2) the constructor's sendCounts fallback read s.pC before it was assigned (a nil vec → first-send panic for callers omitting the optional) — resolution is now lazy via sendVec, nil-tolerant. Re-verified on the VM on the P2-fixed head: rt-11-3 12/12 BLOCKED `20261209T184104-3bc6f3a80-2999327` — the restructured drain serves the catcher identically (510 → 688 lines/6 s while held, frDropped=294 counted, goroutines 46→51→46, release clean, no leak) |
| 6.3 | #389 (S2, rt-11-11): the -maxNetns 4096 default sits above the Go 2000-thread budget — a fleet at the cap is a guaranteed daemon death | **DONE 2026-12-09** — the thread-budget admission floor (`pkg/xtcp/ns_thread_budget.go`): `effectiveMaxNetns()` = min(configured, (maxThreads − 500)/2 per ns; 3 with -eventsEnable + -localityEvents; `SetNetnsThreadBudget` seam called from cmd after debugSetMaxThreads; review P2 fixed: the both-on composition's third in-ns events-listener thread counted (the ioUring +1 removed — the ring replaces the syscall receiver); the flag-golden regenerated), the scan cap / fd warning / config service keep sizing from the CONFIGURED value (the flood stays fully scanned); unit tests (derivation table, clamp semantics, the reconcile integration: 800 candidates/admission 750/drops 50, the control: a configured cap under the floor kept as-is); VM-verified rt-11-11-fix `20261209T061202-946b57d39-854350` 19/19 BLOCKED — the daemon SURVIVES the 4200-netns flood, tracked = 750 exactly, drops counted, lag 0s, the poll valve rides bounded (+36 aborted cycles — the assert's measured semantics; residual documented in findings); network-namespaces.md + RUNBOOK + flag help updated. Harness lesson: new UNTRACKED .go files are invisible to the git-filtered nix source — `git add` before any VM verification run |
| 6.4 | #340 (S2): SetEnvelopeFlush accepts the uint32 max (4 GiB / ~4 Gi rows) | **DONE 2026-12-10** — the envelope-flush cap (the poll-frequency-floor shape, e2d52214a): the proto `lte` rule is the constant — 67108864 bytes (64 MiB) / 1000000 rows — on BOTH `SetEnvelopeFlushRequest` and `XtcpConfig` (neither admin path can carry a bigger ceiling than the other), with the Go belt beside it (`envelopeFlushAboveBelt` + `EnvelopeFlushThreshold{Bytes,Rows}MaxCst` in marshallers.go; the handler refuses with the same `InvalidArgument` and counts `maxExceeded`). 64 MiB: the byte cap is a safety net for huge records, not batch sizing; 1e6 rows: aligns with ClickHouse's `kafka_max_rows_per_message`. Unit tests: refusal corner (uint32 max), 200 MiB / 2e6 rows refused, at-cap ACCEPTED (the boundary — the ceiling is the worst legal shape) + `TestEnvelopeFlushAboveBelt`; gen/ regenerated. VM-verified rt-3-4-fix `20261210T233705-7c6adab7c-2441071` 12/12 BLOCKED — the uint32 max refused, the cap accepted, the 40 s growth window runs AT the cap (RSS 27.11 → 25.01 → 26.26 MiB, no sustained growth — the pin keeps its teeth on the shape the fix leaves), restore verified. Harness lessons: (1) an expected-REFUSAL `vm_exec` needs `|| true` (xtcp2ctl exits non-zero on the refused RPC — `set -e` killed the first re-run before the assert; rt-3-3's pattern); (2) a refusal assert must require the EXPECTED error, not any failure — the first flip graded absence-of-ok as refusal (a DeadlineExceeded or a dead connection would have passed; review P2 on #427) — the assert now three-branches: accepted → regressed, the InvalidArgument lte error → ok, anything else → not_ok (rt-3-3's expected-message pattern) | 6.5 | #342 (rt-4-1): the attack's own sockets are reported — ~4K idle conns amplified record volume ~149× | **DONE 2026-12-12** — the own-listener filter: records whose local OR remote port is one of the daemon's own TCP listener ports are dropped at decode (before attributes and enrichment), counted in `xtcp_counts{function="Deserialize",variable="ownListenerDrop"}`. `report_own_listener_sockets` (proto field 30, default false) opts back into self-observation — the default IS the fix; `-reportOwnListenerSockets`/`REPORT_OWN_LISTENER_SOCKETS` are the operator escape hatch. Both endpoints are checked (`dropOwnListenerRecord`: sport AND dport — the accepted socket in the daemon's netns, the client-side mirror in the attacker's tracked netns — dropping only the local match would leave half the amplifier standing); the ports come from `SetSelfListenerPorts(listenerTCPPorts(specs))` after `listeners.Resolve`, unconditionally, so a later opt-in needs no re-registration; Unix listeners and port 0 never register; a daemon with no TCP listener filters nothing. rt-4-1 flipped (the amplifier assert is the fix guard: ratio ≥25x OR scaled ≥60000 lines/6s is a REGRESSION not_ok; ownListenerDrop>0 proves the filter fired, not a quietly-dead attack). VM-verified rt-4-1-fix `20261212T055409-b0987cfc9-572756` 9/9 BLOCKED — the same 12-rung ladder (FDs pinned 4096/4096, scrape 200 throughout) measures **1x** (baseline 480/6s -> 629/6s at the scaled rung; pre-fix ~149x, 1717 -> 257009/6s), ownListenerDrop=1,825,308 records dropped at decode, RSS flat ~36 MiB through the ladder (pre-fix peak 193 MiB), cleanup verified. The FD-churn half of the row is untouched by design: the daemon still accepts the conns (rt-11-2's crossover answer stands); only the reporting is filtered. Harness lessons: (1) a Prometheus counter at volume reads back in scientific notation (`1.819491e+06`) — bash `-gt` cannot compare it, normalize through awk (`printf "%d", $1`; the first flip run 20261212T053531 caught it); (2) `git add -A` sweeps the untracked residue into the commit — stage the intended file list explicitly. |
| 6.5 | #342 (rt-4-1): the attack's own sockets are reported — ~4K idle conns amplified record volume ~149× | **DONE 2026-12-12** — the own-listener filter: records whose local OR remote port is one of the daemon's own TCP listener ports are dropped at decode (before attributes and enrichment), counted in `xtcp_counts{function="Deserialize",variable="ownListenerDrop"}`. `report_own_listener_sockets` (proto field 30, default false) opts back into self-observation — the default IS the fix; `-reportOwnListenerSockets`/`REPORT_OWN_LISTENER_SOCKETS` are the operator escape hatch. Both endpoints are checked (`dropOwnListenerRecord`: sport AND dport — the accepted socket in the daemon's netns, the client-side mirror in the attacker's tracked netns — dropping only the local match would leave half the amplifier standing); the ports come from `SetSelfListenerPorts(listenerTCPPorts(specs))` after `listeners.Resolve`, unconditionally, so a later opt-in needs no re-registration; Unix listeners and port 0 never register; a daemon with no TCP listener filters nothing. rt-4-1 flipped (the amplifier assert is the fix guard: ratio ≥25x OR scaled ≥60000 lines/6s is a REGRESSION not_ok; ownListenerDrop>0 proves the filter fired, not a quietly-dead attack). VM-verified rt-4-1-fix `20261212T055409-b0987cfc9-572756` 9/9 BLOCKED — the same 12-rung ladder (FDs pinned 4096/4096, scrape 200 throughout) measures **1x** (baseline 480/6s -> 629/6s at the scaled rung; pre-fix ~149x, 1717 -> 257009/6s), ownListenerDrop=1,825,308 records dropped at decode, RSS flat ~36 MiB through the ladder (pre-fix peak 193 MiB), cleanup verified. The FD-churn half of the row is untouched by design: the daemon still accepts the conns (rt-11-2's crossover answer stands); only the reporting is filtered. Harness lessons: (1) a Prometheus counter at volume reads back in scientific notation (`1.819491e+06`) — bash `-gt` cannot compare it, normalize through awk (`printf "%d", $1`; the first flip run 20261212T053531 caught it); (2) `git add -A` sweeps the untracked residue into the commit — stage the intended file list explicitly. |
| 6.6 | #343 (quick win): a misspelled -listenerAuthMode is silently treated as unset | **DONE 2026-12-13** — the startup refusal (`checkAuthModeStrings` in cmd/xtcp2/xtcp2.go, called from `startupConfig` before applySecretFiles and before any bind): an unknown `-listenerAuthMode`/`-listenerAdminAuthMode`/`LISTENER_AUTH_MODE`/`LISTENER_ADMIN_AUTH_MODE` value refuses with exit 64 (errUsage), the error naming the knob and the value — `xtcp2: usage: -listenerAuthMode unsupported listener auth mode "rawy"`. Blank stays unset (turning auth off stays a deliberate typed choice); the credential's mode inference now fires only for a genuinely unset mode. Unit: `TestCheckAuthModeStrings` (every ParseMode spelling on all four knobs, the four-knob typo table asserting errUsage+knob+value, blank-is-unset) + `TestStartupConfigAuthModeTypo` (the real startup path: clean control builds, flag typo and env typo both (nil, 64)); flag help says the refusal, goldens regenerated. VM-verified rt-2-3-fix `20261214T031505-5464bce79-3652796` 6/6 BLOCKED — legs (a)/(a2)/(b) flipped from "daemon runs, mode inferred" to the refusal assert (exit 64 AND the unsupported-mode error naming the knob — the #427 lesson); (a2) subsumed: the typo is refused before the credential check. Harness lesson: `grep -qF "$knob"` needs `--` when the knob starts with a dash (the first flip run `20261214T030212-c1e86568c-3648578` caught it — 2 false not_oks with the fix itself working on all four legs). |
| 6.7 | #338 (quick win): dead DefaultSignedTokenSkewMinutes — the effective default skew is 0 | **DONE 2026-12-14** — presence-based fallback (`skewOrDefault` in `pkg/listenerauth/listenerauth.go`): an unset `signedTokenSkewMinutes` (optional field) now falls back to `DefaultSignedTokenSkewMinutes` instead of being overwritten by the proto unset value 0, so the window is the documented ±1 (docs/security.md "±1 minute"; the `-listenerSignedSkewMinutes` flag default); an operator typing 0 explicitly keeps the strictest exact-minute window. Unit: `TestSkewDefaultHonored` (unset accepts previous-minute — fails on the pre-fix code; unset rejects minute-2-ago, so the fallback is ±1 and not the max; explicit 0 rejects previous-minute and accepts current). VM-verified rt-2-2-fix `20261214T171337-56c2d47b4-1174219` 10/10 CONFIRMED (expected CONFIRMED — the in-window replay finding stays documented) — the previous-minute leg flipped 401→200 on the victim's listener `hmacKeyFile=` credentials (the unset-skew shape); in-minute replay and on-path capture unchanged, mint-minute+2 → 401 unchanged. |
| 6.8 | #400 (S3, rt-6-2/6-3/11-13): a -listener on a shared /run path unlinks a LIVE service's socket | **DONE 2026-12-14** — the liveness probe (`probeLiveUnixSocket` in `pkg/listener/listener.go`, called in `listenUnix` before the unlink): a connect that succeeds means a live listener answers at the path and the bind is refused with `in use by a live listener`; ECONNREFUSED is the crashed-daemon stale shape the unlink exists for and still unlinks; anything else (EACCES on an unprobeable socket, a timeout on a full backlog) cannot prove the socket dead and is refused too. `unlinkStale=false` (refuse by name) unchanged. Unit: `TestListenUnixLivenessProbe` (live → refused, same inode, still answering; unprobeable → refused, path left in place; fails on the pre-fix code) + `bindStaleUnixSocket` makes the table's stale row real (the old net.Listen+Close setup removed the very file it created — the row never saw a socket). VM-verified rt-6-2-fix `20261214T212715-df0e01b73-1997465` 12/12 BLOCKED — the twin refuses startup, the victim keeps the path (inode 262348 unchanged through both legs, fresh connects answered, process untouched); leg 1 (by-name refusal) unchanged. rt-6-3/rt-11-13 stay documented CONFIRMED by design (attacker-side unlink shapes — the private-parent-dir/no-shared-volume deployment docs are their disposition, security.md updated). **Review P2s fixed (PR #440)**: (1) `removeProbedSocket` — the removal is identity-checked against the probed file (dev+ino): a vanished (ENOENT) or replaced socket refuses fail-loud instead of authorizing removal of whatever appeared after the probe (the remove+rebind inode-reuse trap is why the test stages the replacement with a rename; kernel inode reuse can still defeat the check in principle, which is the documented reason safe automatic cleanup needs a private parent or coordinated writers); (2) the ECONNREFUSED branch is scoped, not a proof of death — a healthy service bound-but-not-yet-listening is indistinguishable, stated in the probe comment + security.md and pinned by `TestListenUnixBoundNotListening`; (3) lint cleared — DialContext (noctx), nolint'd deliberate discards (errcheck check-blank), handled test closes (gosec G104); the lint-baseline check is genuinely green (the first "green" was a pipe-masked exit — `| tail -1` swallowed it; lesson recorded). VM re-verified on the review-fixed head: rt-6-2 12/12 BLOCKED `20261215T031318-57f786ace-3047879` — identical legs. |
| 6.9 | #401 (S3, rt-6-4): a crafted-but-valid baseline is accepted with no integrity check and drives a fake ~100k up_links_delta | integrity check before load |
| 6.10 | #370 (S3, rt-4-6): netns churn is invisible — the per-poll reconcile's add/del deltas are dropped | per-poll add/del counters |
| 6.11 | #371 (S3, rt-11-12): pollToDoneDuration and coverage lag are aggregate-only | per-namespace labels |
| 6.12 | #341 (S3, rt-7-2): bootstrap artifact swap loads without integrity check; bootstrap-only loads publish no loadAsn gauges | integrity check + gauges |
| 6.13 | rt-5-5's S4: RDMA monitoring is a silent no-op — the unsupported latch is internal when no port commits while rdma_events_backend_info claims the path | surface the latch (a gauge/counter when RDMA ports exist but never commit) + amend TODO-SOON §29's expected column |

**Definition of done**

- [ ] Every S2 finding MITIGATED (its scenario re-runs green with EXPECT
      flipped) or explicitly deferred with a documented interim mitigation.
      (6.1 #386 done 2026-12-09 — both legs' `-fix` rows in findings.md;
       6.2 #337 done 2026-12-09 — rt-11-3-fix + rt-4-4-fix rows;
       6.3 #389 done 2026-12-09 — rt-11-11-fix row;
       6.4 #340 done 2026-12-10 — rt-3-4-fix row;
       6.5 #342 done 2026-12-12 — rt-4-1-fix row;
       6.6 #343 done 2026-12-13 — rt-2-3-fix row, PR #434;
       6.7 #338 done 2026-12-14 — rt-2-2-fix row;
       6.8 #400 done 2026-12-14 — rt-6-2-fix row. The S2 set is complete;
       the remaining rows are the S3 backlog 6.9–6.12 and 6.13's S4.)
- [ ] Each fix has a `-fix` row in findings.md with the re-run evidence.
- [ ] TODO-SOON §29's expected column amended where a fix changed the contract.
- [ ] The 56-row matrix green on the remediated head before Phase 7 starts.

## Phase 7 — Parser, protocol attacks, and the long-running tail

**Goal:** hostile-input robustness beyond what fixtures cover — plus the
deferred rows and the soak, measured against the REMEDIATED daemon (Phase 6)
so the long wall clock characterizes the post-fix fleet.

**Tasks**

| # | Task | Scenario |
|---|---|---|
| 7.1 | Hostile-netns builder: script constructing pathological netns (veth forest, max ifnames, IPv6 labels, 10k routes, nested vlans) as a reusable `lib/` helper | rt-8-1 |
| 7.2 | `/ip` argv-path fuzzer harness: authenticated + loopback-listener targets; corpus dir + crash triage flow | rt-8-2 |
| 7.3 | Long fuzz campaigns for existing targets (nlparity, xtcpnl) with VM-captured seeds; CI job runs 1 h nightly, not in flake check | rt-8-3 |
| 7.4 | gRPC malformed-message storm | rt-8-4 |
| 7.5 | The Phase 1 leftovers: rt-1-3 (grpcurl static build), rt-1-4 (ip-listener recon) | rt-1-3, rt-1-4 |
| 7.6 | The router/IPv6 rows: rt-9-2 (router VM, ≥3 hops), rt-9-4 (IPv6 link-local) | rt-9-2, rt-9-4 |
| 7.7 | The 24 h rt-4-6 churn soak (opt-in `REDTEAM_SOAK=1`) on the remediated head | rt-4-6 |

**Definition of done**

- [ ] rt-8-1 runs the full hostile netns with zero daemon restarts; timing recorded.
- [ ] Any discovered panic has a minimized reproducer committed as a Go test or fixture, plus the fix.
- [ ] Nightly fuzz job exists (GitHub Actions or a `nix run .#fuzz-long` doc'd cron), failures open issues automatically.
- [ ] `/ip` fuzzer corpus initialized with at least the crashers found (or documented zero).

## Phase 8 — Close-out and graduation

**Goal:** turn the exercise into durable state.

**Tasks**

| # | Task |
|---|---|
| 7.1 | Triage review: every scenario has a stable outcome; every CONFIRMED has a linked issue with owner/priority or a shipped fix |
| 7.2 | Graduation: flip EXPECT for fixed findings to BLOCKED/MITIGATED and register the load-bearing ones as flake checks (`checks.redteam-*`) or §29 Ubuntu rows |
| 7.3 | `docs/security.md` Ubuntu/Docker section: exposure matrix, cap matrix, egress policy, UDS dir ownership, secret-file modes, blind-detection pointer |
| 7.4 | `docs/redteam-plan.md` status header updated (proposal → executed, date, headline findings) |
| 7.5 | Findings report: `docs/redteam-findings-<date>.md` summarizing severity counts, knees, and recommendations for the runpod deployment |
| 7.6 | TODO-SOON §29 cross-links updated (shared base, remaining rows) |
| 7.7 | Issue disposition: close what Phase 6 fixed (#386, #337, #389, #340, #342, #343, #338, #400, #401, #370, #371, #341) with the `-fix` evidence links

**Definition of done**

- [ ] `findings.md` complete: no scenario without a row; no CONFIRMED without an issue or fix.
- [ ] Registered regression checks green in `nix flake check` where applicable; manual scenarios each have a one-line reproduction in the findings row.
- [ ] `docs/security.md` merged with the Ubuntu/Docker deployment section.
- [ ] Headline answer written for ops: (a) xtcp2 sends no netlink writes (evidence link), (b) minimum-cap recipe, (c) the three blindness vectors that remain open and their detections.
- [ ] Program-level DoD below signed off.

## Cross-cutting workstreams

These are not phases; they ride along from the phase that first needs them.

| Workstream | Rides with | Owner artifact |
|---|---|---|
| Findings process (taxonomy, evidence, issue links) | Phase 0 | `vagrant/redteam/findings.md` |
| Observability gaps (FD gauge, cycle duration, coverage lag, delivery errors) | Phases 4–5 | daemon PRs + metric docs |
| govulncheck gate | Phase 3 | `nix/redteam.nix` check |
| Vagrant-in-devshell maintenance (plugin version pins) | Phase 0 | `nix/packages.nix`, `vagrant/README.md` |
| §29 shared base (box pin, provision/common.sh) | Phase 0 + 5 | `vagrant/` shared with `ubuntu-fleet/` later |
| Box/image freshness (Ubuntu patches, xtcp2 image rebuild) | Ongoing | `vagrant/README.md` refresh notes |

## Effort and dependency summary

Rough engineering days, single driver, sequential:

| Phase | Effort | Depends on | Longest pole |
|---|---|---|---|
| 0 | 2–3 d | libvirt on `l` | box/plugin pinning; tarball plumbing |
| 1 | 3–4 d | 0 | router-VM TTL plumbing (1.4) |
| 2 | 2–3 d | 0 | — |
| 3 | 3–4 d | 2 | Garage/S3 setup (3.2, 3.7) |
| 4 | 4–5 d | 1 | 24 h churn soak wall-clock |
| 5 | 4–5 d | 4 | dual-kernel strace runs (5.1) |
| 6 | 6–8 d | 1–5 (the filed findings) | review turnaround per fix PR |
| 7 | 2–3 d + soak | 6 | fuzz corpus curation; the 24 h soak wall-clock runs on the remediated head |
| 8 | 2 d | all | review turnaround |

Total ≈ 27–35 focused days plus soak wall-clock. Phases 1 and 2 can run in
parallel with two drivers (different scenario files, same harness).

## Risks and mitigations

| Risk | Mitigation |
|---|---|
| Vagrant/libvirt flakiness on `l` (boxes, net leases) | pinned box + digests; `vagrant destroy -f` in traps; `redteam-matrix` runs scenarios in fresh VMs, not shared state |
| vagrant not packaged cleanly in nixpkgs devshell | fall back to host-installed Vagrant documented in `vagrant/README.md`; apps degrade to exec'ing it from PATH |
| DoS scenarios destabilize `l` itself | all attacks are VM-internal; conntrack/fd exhaustion stays in the victim VM; memory ceilings on both VMs |
| Scenario drift from code changes (flags renamed) | scenarios grep daemon `-help` for required flags at start and fail loudly; registered checks catch drift after graduation |
| Evidence dirs bloat the checkout | `.gitignore` evidence/; findings quote, never attach dumps |
| Long soaks block the phase | overnight runs are opt-in env (`REDTEAM_SOAK=1`); phase DoD requires one logged run, not per-PR |
| Expectation flips get forgotten after fixes | EXPECT=CONFIRMED scenarios fail CI when the finding disappears; flip travels with the fix PR |

## Program-level definition of done

1. All scenarios from the plan's catalog exist as scripts with stable IDs, or
   have an explicit NA row in findings.md with the reason.
2. Every scenario reproducible from a clean checkout with one `nix run
   .#redteam-*` command on `l` (documented in `vagrant/README.md`).
3. Zero untriaged outcomes: each of the ~60 scenarios ends
   BLOCKED/MITIGATED/CONFIRMED/NA with evidence.
4. Every CONFIRMED finding maps to: a fix (merged, scenario expectation
   flipped), or an open issue with severity, owner, and interim mitigation.
5. `docs/security.md` carries the Ubuntu/Docker deployment section: exposure
   matrix, cap matrix, egress restriction, UDS ownership, secret modes, and
   the blind-detection runbook pointer.
6. govulncheck gate live; fuzz campaign job live.
7. The ops questions answered in writing with evidence links: no netlink
   writes from xtcp2 (rt-5-1), privileged-container blast radius + minimum
   caps (rt-5-3/4), and the co-tenant blindness matrix (RT-11 summary table).
8. `nix flake check` green including any graduated `redteam-*` checks; TODO-29
   shared-base cross-links updated.
