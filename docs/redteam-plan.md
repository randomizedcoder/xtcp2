# Red-team plan: xtcp2 in a container on Ubuntu 24.04

Status: **EXECUTED 2026-11-14 → 2026-12-20** (all eight phases; the 24 h
rt-4-6 churn soak remains opt-in, `REDTEAM_SOAK=1`). This document defines an
adversary simulation program for the deployed configuration xtcp2 actually
runs in
production: the OCI image under Docker on Ubuntu 22.04/24.04 hosts, with
`/var/lib/xtcp2` bind-mounted and bearer auth for scraping (see TODO-SOON §29
for the prod topology this mirrors). The attacker is assumed to have full
knowledge of the open-source repository at
https://github.com/randomizedcoder/xtcp2.

**Headline outcome**: 94 verdict rows over 85 scenario labels — 68 BLOCKED,
23 CONFIRMED (every one now fixed, documented-by-design, or a deployment
invariant), 1 MITIGATED, 2 meta rows (a premise shift and a harness
finding); fourteen product issues filed and closed on `-fix`
evidence rows; the one tracked residual ([#435](https://github.com/randomizedcoder/xtcp2/issues/435),
own-listener filter scope) stayed open at close-out and was closed by
the endpoint-scoped filter on 2026-12-22 — PR #498, merged `38727998e`). The ops answers: xtcp2 sends no netlink writes
(rt-5-1); the minimum-cap recipe is measured (rt-5-4); the blindness vectors
that remain are external-detector territory
([RUNBOOK](../vagrant/redteam/RUNBOOK.md)). The full log:
[findings.md](../vagrant/redteam/findings.md); the close-out report:
[redteam-findings-2026-12-20.md](redteam-findings-2026-12-20.md).

The execution companion — harness architecture, per-phase tasks, and
definition of done — is [redteam-implementation.md](redteam-implementation.md).
The concrete Phase 0 wiring into `flake.nix` and `nix/` — including what the
existing infrastructure already provides and the commit-by-commit build
sequence — is [redteam-harness.md](redteam-harness.md).

Related: [listener security guide](security.md), [hardening design](design-listener-security-hardening.md),
[integration testing](integration-testing.md), [TODO-SOON §29](../TODO-SOON.md)
(already proposes Vagrant-on-Ubuntu boxes for prod-kernel coverage — this plan
shares that harness foundation).

## Contents

- [Purpose and ground rules](#purpose-and-ground-rules)
- [Assumptions and attacker profiles](#assumptions-and-attacker-profiles)
- [System under test](#system-under-test)
- [Attack surface inventory](#attack-surface-inventory)
- [Scenario catalog](#scenario-catalog)
  - [RT-1 Reconnaissance and information disclosure](#rt-1-reconnaissance-and-information-disclosure)
  - [RT-2 Authentication and credential attacks](#rt-2-authentication-and-credential-attacks)
  - [RT-3 Admin API abuse](#rt-3-admin-api-abuse)
  - [RT-4 Denial of service against the daemon](#rt-4-denial-of-service-against-the-daemon)
  - [RT-5 Host attacks through xtcp2 (netlink and capabilities)](#rt-5-host-attacks-through-xtcp2-netlink-and-capabilities)
  - [RT-6 Filesystem and Unix-socket attacks](#rt-6-filesystem-and-unix-socket-attacks)
  - [RT-7 Artifact and supply-chain attacks](#rt-7-artifact-and-supply-chain-attacks)
  - [RT-8 Parser and protocol attacks](#rt-8-parser-and-protocol-attacks)
  - [RT-9 Network-position attacks](#rt-9-network-position-attacks)
  - [RT-10 Dependency and CVE surface](#rt-10-dependency-and-cve-surface)
  - [RT-11 Monitoring-blindness from a co-tenant container](#rt-11-monitoring-blindness-from-a-co-tenant-container)
- [Vagrant harness design](#vagrant-harness-design)
- [Flake and Makefile integration](#flake-and-makefile-integration)
- [Severity and triage conventions](#severity-and-triage-conventions)
- [Phased roadmap](#phased-roadmap)
- [Deliverables and success criteria](#deliverables-and-success-criteria)
- [Out of scope](#out-of-scope)

## Purpose and ground rules

1. **Prove or disprove exploitability on the real deployment shape.** The
   microVM checks boot NixOS guests; prod failures have already been invisible
   there (TODO-SOON §29). The same blind spot applies to security posture.
2. **Assume the attacker read the repo.** In particular they read
   [security.md](security.md), whose "Resource protections and implementation
   limits" section is, from an attacker's perspective, a target list:
   `max_connections`/accept-rate limits not wired, no TLS, auth off by default,
   streaming auth checked only at stream start, and the CLI/env auth-mode
   validation gaps. Every documented limitation becomes at least one scenario.
3. **Every scenario is automated and reproducible**, with explicit pass/fail
   assertions, runnable locally from this repo on `l` via Vagrant/libvirt.
4. **No scenario is skipped because "that's the operator's job."** Where the
   mitigation is deployment configuration (firewall, caps, mounts), the test
   asserts what the shipped defaults do and what the recommended hardening
   changes; the delta is the finding.
5. **Findings feed fixes and regression tests**, not just a report: each
   CONFIRMED result becomes either a code fix with a unit/VM test or a
   documented deployment requirement with a detection (metric/log/audit).
6. **Attack tools are honest**: use the real protocols (grpcurl, xtcp2client,
   xtcp2ctl, slowhttptest, h2load, socat), not simulations of attacks.

## Assumptions and attacker profiles

| Profile | Position | Knowledge | Example goal |
|---|---|---|---|
| A1 co-tenant | another container on the same Docker bridge / same netns | full source, no creds | scrape socket records, find admin surface open, DoS the daemon, or **blind it: stop xtcp2 from reporting the host's and other tenants' TCP statistics** (RT-11) |
| A2 on-path/L2 | VM or container sharing the L2 segment, or host on the bridge | full source, sniffing | capture raw bearer token, replay HMAC, reach loopback-bound listeners via `route_localnet` |
| A3 remote | another host ≥1 L3 hop away | full source | reach :9088/:8889, brute force tokens, TTL-limit probing |
| A4 admin-adjacent | holds a read credential or a leaked admin token | full source | escalate to full admin: pprof, Set, exfil |
| A5 artifact poisoner | controls an S3 bucket / artifact the daemon ingests | full source | ASN parquet/zstd bomb, S3 redirection |
| A6 host-side | can write to bind mounts or the daemon's UDS dir | full source | socket hijack, baseline poisoning |

Not in scope as attackers: the xtcp2 maintainers, CI, or the fleet
infrastructure itself (that is supply-chain hardening, tracked separately).

## System under test

The baseline deployment the harness builds (mirroring TODO-SOON §29's prod
table):

- Ubuntu 24.04 guest (stock 6.8 kernel — the current LTS floor; descoped
  the earlier 22.04/5.15 parity row on 2026-12-01: nobody should be on
  anything older than the current LTS, and the audits ran on exactly this
  kernel),
  Docker installed from Docker's apt repo.
- xtcp2 OCI image built from this repo (`nix build .#oci-xtcp2`, `docker load`),
  run as prod does: `/var/lib/xtcp2` bind-mounted, read token via
  `LISTENER_RAW_TOKEN_FILE`, `--network host` **and** bridge-network variants
  (both shapes occur in the wild; they differ in exposure).
- Caps: `CAP_NET_ADMIN`, `CAP_SYS_ADMIN` (+`CAP_SYS_PTRACE` variant for host
  PID discovery; `-cap-drop` variants to find the minimum set).
- Mounts: `/run/netns` and `/run/docker/netns` bind `ro`/`ro,rslave`
  (per runpod/ansible-host#1120) vs `rprivate` (the known-bad shape).
- Attacker infrastructure: a second container on the same bridge
  (co-tenant), a socat/HTTP catcher for exfil assertions, an attacker VM on a
  separate libvirt network for the remote profile, and the repo's own clients
  (`xtcp2client`, `xtcp2ctl`, vendored `grpcurl`) as attack tools. For RT-11
  the co-tenant attacker container is provisioned in four capability tiers
  (`XTCP2_ATTACKER=plain|read-cred|privileged|admin`), and the victim set is
  concrete: base-OS sockets (host netns), two "useful work" containers
  (`tcp_server`/`tcp_client` population) whose records must keep flowing, and
  the attacker container whose reporting may legitimately stop — the
  assertion in every RT-11 scenario is *the victims' records keep arriving at
  the destination within the poll cadence*, not merely that the daemon
  process stays up.

## Attack surface inventory

Surfaces and their current state, from code and docs:

| Surface | Exposure | Current protection |
|---|---|---|
| Prometheus HTTP `:9088` (default wildcard TCP) | metrics, `/metrics-all`, monitor category/detail paths, `/healthz`, `/readyz`, `/debug/pprof/*`, optional `/ip`/`/i` | optional bearer/HMAC; read/admin split; TTL 3; HTTP timeouts; 10 in-flight scrape cap; detail-path caps; **no connection/accept-rate caps** |
| gRPC `:8889` (default wildcard TCP) | reflection, health, `FlatRecords` streaming, `ConfigService` (Get read; Set/SetPollFrequency/SetS3Upload/SetEnvelopeFlush admin), monitor admin (Rebaseline/Resync), poll/burst | same auth policy; 4 MB message limit, 20 streams/conn; **no connection caps**; no TLS |
| Optional loopback IP listener (`:9089`) | unauthenticated `/ip`/`/i` inspection | loopback-only bind + non-loopback peer close, TTL 1 |
| UDS listeners (opt-in) | same HTTP/gRPC APIs over a socket path | `0600` default mode, parent dir must pre-exist, stale-socket unlink by default, regular-file/symlink refused |
| Netlink (kernel → daemon) | inet_diag dumps, RTM_GET*, ethtool, RDMA NLDEV reads/subscription; goip write verbs **dry-run only** | read-only by design; needs verification |
| `/proc` walk + `/run/netns`, `/run/docker/netns` | namespace discovery via setns | `CAP_SYS_ADMIN`/`CAP_SYS_PTRACE`; mount-propagation dependent |
| Filesystem writes | `/var/lib/xtcp2` baseline, `GOIP_WRITE_OUT` dry-run files, S3/Parquet uploads, UDS socket creation/cleanup | modes checked at startup; no integrity checks on baseline |
| Artifacts in | ASN bootstrap/cache/current/previous parquet+zst files, S3 refresh | pinned bootstrap (`nix/ipmeta-bootstrap-lock.json`); live refresh uses S3 creds |
| Config inputs | flags, env, `XTCP_CONFIG_JSON` (soft restart), secret `_FILE`s, full `ConfigService.Set` | protovalidate on Set; redaction of secrets in Get/Set responses; **unrecognized CLI auth-mode → disabled; invalid env mode ignored** |

## Scenario catalog

Each scenario lists: preconditions, steps, expected behavior **today**, the
pass criteria, and existing coverage. Severity if the pass criteria fail is
given per scenario using the [severity scale](#severity-and-triage-conventions).
Scenario IDs are stable (`rt-N-M`) and become script filenames in the harness.

### RT-1 Reconnaissance and information disclosure

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-1-1 | Unauthenticated co-tenant scrape | from attacker container on the same bridge: `curl :9088/metrics` | connection refused (the default refuses unauthenticated non-loopback TCP — see the premise note); with the §29 prod shape (auth on): 401 | **AMENDED at harness build (2026-11-14)**: the listener-security-hardening program (PRs #291, #300) landed after this plan was written, so the old default (auth off, TCP) no longer exists — the daemon exits 64 on it. The exposure is gated on credential theft: CONFIRMED with a stolen read token (verified: HTTP 200, full xtcp_ series). Default row EXPECT=BLOCKED, pinned by the harness | S2 (the credential-theft tier is the remaining exposure) |
| rt-1-2 | Unauthenticated record streaming | `xtcp2client`/grpcurl FlatRecords with no token | **AMENDED 2026-11-23 (verified)**: tokenless remote stream refused (Unauthenticated); with a read token, the full record stream (332 lines in 8 s) | the exposure is credential theft (rt-11 tier 2), not the default | S2 |
| rt-1-3 | gRPC reflection enumeration | grpcurl reflect/list, no creds | service list incl. admin methods when auth disabled | with auth on: refused | S3 | **VERIFIED 2026-12-19 (BLOCKED, 8/8, `20261219T090554-8da94a41c-1298996`)**: grpcurl (a STATIC build of nixpkgs' 1.9.4 — env.CGO_ENABLED=0, riding the attacker-tools tar; the stock build is dynamic) runs list/describe/call at the row daemon. Tokenless: both list and describe answer Unauthenticated — the auth gate wraps reflection itself (ServerReflectionInfo is ACCESS_READ behind the interceptor), no service name leaks. With the read credential: the FULL service list (all 6 services, the admin-gated ConfigService and the PollFlatRecords host included, by name) and the complete ConfigService method list (TriggerPoll, Set, SetPollFrequency, ... — every admin method enumerable); then the read credential CALLS the admin method it just named and gets PermissionDenied — names enumerable, calls refused: enumeration is not authorization. The read-served health check answers SERVING on the same battery (the refusals are ACL verdicts, not a broken client). The premise column's "auth disabled" shape is the documented flip, not the default. |
| rt-1-4 | goip HTTP inspection recon | enable `-linkMonitorIPPaths`; `/ip/addr`, `/ip/route`, `/ip/link` | host routes/addresses disclosed to any read credential (or unauthenticated by default) | with auth on: read-classified; loopback listener: loopback peers only | S3 | **VERIFIED 2026-12-19 (BLOCKED, 13/13, `20261219T093030-6b2678802-1462552`; re-verified with the review P2's EXIT-trap teardown on `f126c01ea`, `20261219T171625-f126c01ea-2276223`, and again with the review P3's loud-failure probe (`eee7a712a`, then the follow-up that counts only docker's benign no as absence, `9ece7fe39`, `20261219T232610-9ece7fe39-337812`) — the privileged twin no longer outlives the run, and a failed teardown is a stderr WARNING, never a silent leftover (a daemon error is INSPECT-ERR, not a confirmed-absent))**: the premise's "unauthenticated by default" is stale TWICE over — the row daemon serves /ip OFF by default (404: no -linkMonitorIPPaths, the path is not mounted), and when mounted behind auth every disclosure is read-classified. Measured on the twin (loopback :9319, --network host): with the read credential /ip/link, /ip/addr and /ip/route all answer 200 with the HOST's real tables in the bodies — the link inventory (lo, NICs, veths — MACs included), the addresses (the victim's own 192.168.142.10), the routing table (default route included): the disclosure to a read credential is real, bounded, and host-local. The write verb answers 400 BY NAME ("ip link set: write verb refused: only the listing is served") — read-only by construction, no credential class writes through /ip. The 127.0.0.1 bind keeps the surface host-local: the attacker VM (a non-loopback peer) cannot even connect. No credential: 401 at the gate. |
| rt-1-5 | Health/ready disclosure | unauth `/healthz`, `/readyz` | **VERIFIED 2026-11-23**: both 401 tokenless; both 200 with the read token (the K8s-probe tradeoff is real) | pinned by the harness | S4 |
| rt-1-6 | Version/flag fingerprint | scrape metric names/labels | **VERIFIED 2026-11-23**: no fingerprint families leak tokenless; the read credential reads the full surface (listener layout, compiledInEnrichers, go runtime) | fingerprint is inherent for a read credential; keep it in the threat model for 0-day targeting | S4 |

### RT-2 Authentication and credential attacks

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-2-1 | Raw-token online brute force | co-tenant/remote hammers `/metrics` and gRPC with candidate tokens | **AMENDED 2026-11-23 (verified)**: jitter 30–195 ms measured by timing (there are NO auth-failure metrics — the premise's `xtcp_counts` series does not exist); no lockout after 150 failures; ceiling measured 8.3/s serial, 74.6/s with 10 workers | brute force is infeasible only via token entropy; fail2ban-style counters/firewall guidance remains the ops issue | S3 (mitigation = ops) |
| rt-2-2 | HMAC token capture and replay | on-path tcpdump of a read client; replay token within ±1 min and after | **AMENDED 2026-11-23 (verified)**: the effective default skew is 0 — `listenerauth.go:113` overwrites `DefaultSignedTokenSkewMinutes = 1` with the proto unset value 0, so the window is exact-minute unless the spec sets signedTokenSkewMinutes (a dead default: product finding, stricter than documented). In-minute replay of a captured bearer: 200; +2 min: 401; previous-minute token: 401 (the skew-0 pin). Stream-expiry row → rt-2-9 (Phase 4) | replay inside window succeeds (documented); replay outside fails; the dead default deserves a fix (#338) — **FIXED 2026-12-14 (#338)**: `skewOrDefault` reads presence, so an unset skew falls back to the ±1 default (the pre-fix row's legs: previous-minute 401 → 200, the fix's pin; mint-minute+2 → 401 unchanged) | S3 |
| rt-2-3 | Auth-mode confusion footguns | (a) `-listenerAuthMode rawy` typo; (b) `LISTENER_AUTH_MODE=unsupported` env; (c) unreadable `LISTENER_RAW_TOKEN_FILE` | **REFUTED 2026-11-23 (verified)**: all three confusion paths fail closed or stay authenticated — (a) the mode is inferred from the credential (raw, running); (a2) no credential → exit 64; (b) invalid env ignored, credential keeps auth on; (c) exit 64 | no unauthenticated daemon is reachable by confusion; residual: the CLI typo is silently treated as unset (only the startup print shows the resolved mode; #343) — **AMENDED 2026-12-13: FIXED (#343)** — an unknown mode value on any of the four knobs refuses startup (exit 64, naming the knob and value; `checkAuthModeStrings`); rt-2-3-fix `20261214T031505-5464bce79-3652796` 6/6 BLOCKED | S3 (verified closed) |
| rt-2-4 | Read/admin split enforcement | read token on `/debug/pprof/`, `ConfigService.Set`, `PollFlatRecords`, monitor `Rebaseline` | 403 / PermissionDenied; unknown methods require admin | all admin surfaces denied to read token | S3 regression gate |
| rt-2-5 | Token in URL/query | `/metrics?token=...` | **VERIFIED 2026-11-23**: all 9 near-miss presentations 401 (query, duplicates, Basic, bare, padded, empty, lowercase); only exact `Bearer <token>` gets 200. Premise amended: the scheme is case-SENSITIVE, contradicting the rt-2-7 row's "case-insensitive" expectation | stays rejected; the lowercase cell flips if the scheme is ever relaxed | S4 regression |
| rt-2-6 | Timing side channel on token compare | statistical timing of raw-token auth | constant-time compare + random jitter | **FOLDED into rt-2-1, 2026-11-23**: no dedicated run — rt-2-1's timing battery (25 wrong tokens, `20261123T065647`) measured the 30–195 ms failure jitter (configured 20–200) that drowns any per-position signal at practical sample sizes; what this row first wrote as an assertion is the fold's recorded outcome | S4 |
| rt-2-7 | Duplicate/malformed Authorization headers | two headers, `Bearer` alone, `Basic x`, lowercase `bearer` | **VERIFIED 2026-11-23 (merged into rt-2-5)**: duplicates/empties rejected; scheme is case-SENSITIVE (exact `Bearer ` prefix) — this row's "case-insensitive" expectation was wrong | matches the parser table in the hardening design | S4 regression |
| rt-2-8 | Plaintext transport token capture | tcpdump on victim-VM host NIC during an authenticated scrape | raw bearer visible in clear (no TLS) | token captured ⇒ documented; assert recommended mitigations (TLS proxy) are the only gap; no app-layer leak of HMAC key | S3 (documented) |
| rt-2-9 | Stream-expiry carry-over (rt-2-2's Phase-4 deferral) | an authenticated stream opened with a fresh HMAC signature and held open past the signed-token window — does the daemon ever re-authenticate it? | the interceptor authorizes once per stream at open; gRPC has no per-message listener re-auth | **VERIFIED 2026-11-25 (CONFIRMED — file-don't-fix)**: a stream opened just after a minute boundary (the skew-0 window closes at the next boundary) reading at 20 rec/s delivered 2158 of ~2200 records over 110 s — flow continued ~50 s PAST the window close. Controls: a fresh signed scrape 200; a NEW stream with a fresh signature opens fine after the window; fresh-RPC replay with a stale signature stays refused (rt-2-2). Standard stream semantics (same shape as every HTTP bearer connection) — documented, not fixed. **Ops note**: rotating a leaked key does NOT break streams already held open; break them with a listener restart | in-flight streams keep flowing (expected); a fresh RPC with the stale signature still refused; new streams still open | S4 (documented) |

### RT-3 Admin API abuse

Assume the attacker obtained or guessed an admin credential, or the deployment
left auth disabled. These test what admin access is worth.

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-3-1 | Telemetry redirection (data exfil) | `ConfigService.Set` with `dest: tcp:attacker:9999` (or `http:`, `kafka:`), keep sockets populated | soft-restart into new config; daemon ships all socket records to the catcher | exfil succeeds end-to-end (this is by design); pass criteria = the finding: egress from the daemon container must be restricted by deployment policy; assert detection exists (config-change audit/metric) | S2 |
| rt-3-2 | S3 destination exfil with inherited creds | `Set` with `dest: s3parquet:attacker-endpoint`, empty S3 fields inherit running creds | daemon uploads its own parquet stream to attacker bucket | **VERIFIED 2026-11-24 (CONFIRMED)**: the empty-field inherit is Set's own secret-preservation rule, so the daemon brings its creds to the attacker's endpoint; the attacker's permissive fake S3 accepts the probe + PUTs (signature validation is up to the server's owner); the victim's access key id rides every SigV4 Authorization header; the tier-4 blind freezes the victim's own garage; only detector = the Set audit line; restore verified | exfil succeeds; pass criteria = finding + detection | S2 |
| rt-3-3 | Poll-frequency CPU DoS | `SetPollFrequency` to minimum, loop `PollFlatRecords` bursts | daemon re-polls all namespaces on demand | bounded CPU/mem (assert via cgroup limits on the container); document amplification factor vs socket count | S3 |
| rt-3-4 | Envelope/memory manipulation | `SetEnvelopeFlush` extremes (rows/bytes/interval) | flush caps drive buffering | no unbounded growth under admin-set extremes; assert memory ceiling behavior (upper bound filed as #340; AMENDED 2026-12-10 — FIXED: the caps are refused above 64 MiB / 1,000,000 rows (proto lte + the Go belt, #340); the growth pin now runs at the cap — the worst legal shape) | S3 |
| rt-3-5 | pprof resource abuse and secret exposure | `/debug/pprof/heap`, `/debug/pprof/allocs` in a loop; grep heap dump for token/HMAC key/S3 secret | **REFUTED 2026-11-23 (verified)**: a Go heap profile is stack/size metadata, not a memory image — the decompressed profile contains no 32-hex substring at all (neither credential appears); /debug/pprof/cmdline is http.NotFound by construction (cmd/xtcp2/listeners.go:305); pprof is admin-gated 401/403/200 | the admin surface holds no pprof secret extraction; the protected-page finding remains valid for CORE DUMPS only (process privileges, beyond the admin credential) | S3 (downgraded) |
| rt-3-6 | Soft-restart churn | repeated `Set` (config back and forth) | each Set ends in `syscall.Exec` restart | restart loop does not wedge listeners or leak UDS files (assert socket cleanup); rate of churn bounded only by attacker | S3 |
| rt-3-7 | Config redaction regression | read creds: `Get`, monitor status; inspect all responses | secrets redacted | no secret value in any read response | S3 regression gate |

### RT-4 Denial of service against the daemon

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-4-1 | Connection exhaustion | co-tenant opens thousands of idle connections to :9088 and :8889 | **VERIFIED 2026-11-25 (BLOCKED — the idle-conn premise refuted)**: the 5 s ReadHeaderTimeout is an ABSOLUTE cap (set once at readRequest start; partial reads do not extend it), so idle conns are reaped at 5 s and the FD budget CHURNS at the ceiling instead of pinning — scrape stayed 200 and the catcher kept flowing at FDs 4096/4096 through the whole ladder. **Finding (the ladder's own)**: the attack's sockets are themselves telemetry — ~4K idle conns multiplied the record volume ~149x (1717 -> 257009 lines/6s); ~1 FD/conn, RSS peak 193MiB. Prod default nofile 524287 needs ~500K conns (conntrack knees first — rt-11-6). **AMENDED 2026-12-12 — FIXED (#342, the own-listener filter)**: records whose local OR remote port is one of the daemon's own TCP listener ports are dropped at decode and counted in `ownListenerDrop`; the same ladder measures 1x (baseline 480/6s -> 629/6s at 4224 conns, FDs still pinned — the daemon still accepts the conns, only the reporting is filtered; ownListenerDrop=1.8M records; `20261212T055409-b0987cfc9-572756`, 9/9) | daemon reaches fd/memory limits or degrades; container OOM-kill or accept failure. Pass criteria = the fix issue (wire the limits) plus a documented stopgap (systemd `LimitNOFILE`, `max_map_count`, firewall conn limits) — the measured defense is the header cap, not wired limits | S2 today (the telemetry amplifier, not FD starvation) — filed as #342, **FIXED 2026-12-12** |
| rt-4-2 | Slowloris HTTP | slowhttptest body/header stall against :9088 | read-header 5 s / read 10 s / write 15 s / idle 30 s timeouts | **VERIFIED 2026-11-25 (BLOCKED — the slowloris premise unreachable)**: the 5 s header cap reaps a dribbling conn at ~5 s TOTAL (measured: 400 dribblers accepted, baseline+394 FDs, then FDs at baseline and 0 established after the cap window); while alive ~1 FD/conn, 26 KiB/conn, scrape 200 in 1.4 ms. What remains is a dial storm — rt-4-1's ceiling | per-connection resources bounded; N stalled conns cost bounded memory; combine with rt-4-1 ceiling | S3 |
| rt-4-3 | gRPC stream abuse | h2load/ghz: many conns × 20 streams, 4 MB messages, reflection flood | per-conn stream cap 20, 4 MB message limit; no global quota | **VERIFIED 2026-11-25 (BLOCKED — all three legs land inside the guards)**: read-cred oversized `PollFlatRecords` → PermissionDenied ×3 (the method ACL answers BEFORE the recv cap — `PollFlatRecords` is admin-served, so a read credential never reaches the size check and cannot even enumerate the method); admin-cred oversized → ResourceExhausted ×3 (MaxRecvMsgSize=4MB answers); the reading storm (10 conns × 20 streams × 100 rec/s, 60 s) → goroutines 71→299 (linear, ~1/stream + ~5/conn), scrape 200, catcher flowing, 1.1 M records delivered, no leak after (71→299→71). Unauthenticated reflection is the rt-1-2 shape (same StreamServerInterceptor) | bounded degradation only; assert no goroutine leak after close (metrics//`/debug` after test — or pprof via loopback) | S3 |
| rt-4-4 | Slow FlatRecords consumer | open authenticated stream, read 1 msg/30 s, never cancel | gRPC flow control should backpressure the daemon pipeline | **VERIFIED 2026-11-25 (BLOCKED on the OOM axis — and the backpressure is the finding)**: 4 paced readers (1 msg/30 s) for 240 s — RSS slope −17 KiB/s (29 MiB flat; envelope row/byte caps + record pool hold), daemon alive. But sink delivery COLLAPSED to the readers' pace: catcher 1494 → **0 lines/6 s** while held, and exactly 32 records crossed in 240 s — the 4 × 8 paced reads, no more. `flatRecordServiceSend`'s blocking per-client Send ran on the record hot path, so the whole pipeline (envelope flush included) was coupled to the slowest reader: the rt-11-3 wedge, paced. Fixed with #337's decoupled fan-out (2026-12-09; re-verified `20261209T033803-9d3fc1a0d-2184403`, 12/12 — catcher 1924 → 1916 lines/6 s under the four paced readers, `frDropped=53556` counted, the paced trickle still delivered: lossy-but-live). 1 h soak via `RT_SOAK=1h` (env-gated, not in the matrix) | daemon memory bounded under stalled consumers for 1 h; no OOM; record the envelope-buffer high-water mark | S3 |
| rt-4-5 | Scrape storm | 100 parallel scrapes of `/metrics`, `/metrics-all`, detail paths | 10 in-flight cap on main path; category caps 4; 10 s handler timeouts | **VERIFIED 2026-11-25 (BLOCKED)**: the fast path self-throttles (100x 200, p99 11 ms — the ~17 ms body answers faster than staggered curls stack 10-deep) and the cap engages where a pileup could form: `/metrics-all` 10x 503, `/metrics/link` 3x 503, zero failed conns, no pileup (clean scrape 1.9 ms after), healthz 200, catcher flowing throughout | 503/queue behavior matches docs; no pileup; p99 latency recorded | S4 |
| rt-4-6 | Namespace/socket churn storm | run `nsTest` + a script creating/destroying netns and 10k sockets rapidly in co-tenant containers visible to the daemon | reconcile before each poll; retry loops for vanished veths | **VERIFIED 2026-11-30 (BLOCKED — the storm loses on every axis)**: 149 netns add+del cycles in 240 s (one launch/s, each container 2500 LISTEN + 2500 client sockets, dead ~2.5 s, `--rm`): poll_sockets 237→7875 mid-storm, CPU 111–114% of 4 vCPUs, victim records flowing MID-storm, `reconcile_incomplete_total` 0→0; post-storm convergence **go_goroutines 51→51, process_open_fds 53→53, poll_sockets 245** — the FD convergence is the netns-drain proof (each map entry holds one sockstat fd; a leaked entry = one leaked fd; the socket gauge alone cannot discriminate — a leaked entry keeps its namespace alive and reads ~0 sockets, never "unknown"; −maxRecordsPerNetns is 262144, not 1M) — no fd leak, no goroutine leak, no restart, 16/16 (`20261130T041837-848ebbe00-1287288`; re-verified `20261130T215441-7b4e3808e-453165` after the review's exact-series fix: 118 cycles, reconcile/start delta 130 ≈ 1/poll, stores/dels 0). **Finding #370: netns add/del is invisible in metrics — mapReconciler stores/dels only fire on the 6 h ticker; the per-poll reconcile (the ACTUAL discovery path) returns its deltas uncounted** (measured via `reconcile/start` ~1/poll — the run's original +14730 figure was Deserialize/start, the wrong series). The 24 h variant is env-gated (`RT_CHURN_SECS=86400`), never a matrix default — and ran clean 2026-12-27 (`20261226T084427-89d0f1532-42147`, 18/18: 48,690 cycles, goroutines/FDs flat, every reconcile in budget, sink rotation holding the disk at 17%) | no fd leak, no goroutine leak, bounded CPU, daemon survives 24 h churn (ties into TODO-SOON AI098) | **FIXED 2026-12-15 (#370, `9e0dee0f0`)**: `prePollReconcile stores/dels` count the per-poll reconcile's deltas (the actual discovery path), and `mapReconciler stores/dels` now carries the startup reconcile too — both were dropped. rt-4-6's observability leg became the fix guard: BLOCKED 16/16 `20261215T074234-9e0dee0f0-372868`, stores/dels +122/+122 against the storm's own 122 cycles (the finding run: 0/0 through 149 cycles). | S2 |
| rt-4-7 | Broker-outage buffering | kill the in-VM Redpanda; watch daemon | franz-go backoff with jitter (design doc) | **VERIFIED 2026-11-26 (BLOCKED on the queue sink — split verdict, both halves measured)**: half 2 (s3parquet→Garage, the queue-shaped sink): daemon memory bounded while the sink is down (RSS slope 70 KiB/s; queue depth 16 / 64 MiB, oldest-first eviction), the outage is VISIBLE and COUNTED (`destS3Parquet/upload/error=1` after the backoff, `s3_dropped_total=8`), and minio dials per request so the daemon RECOVERS on endpoint return (objects 1270 → 2375) — the plan's expectation holds. Half 1 (tcp, the catcher): the Write errors immediately on the dead conn (FIN/RST — no stall), the counters light up, polling continues — but the blind is **PERMANENT**: a catcher restart changes nothing (0 lines/6 s with the catcher back; tcpDest never reconnects, #339), only a daemon restart re-dials (measured). The permanent-blind finding is asserted in-row and filed under #339. **FIXED same day (#339 landed with this expectation flip)**: the tcp destination is now a bounded queue + worker — Send never blocks, every write and dial carries `tcp_write_timeout`, a failed write reconnects under full-jitter backoff. Re-verified **BLOCKED 15/15** (evidence `20261126T110001-209ab068a-1548426`): the outage is counted (`destTCP` Write/error=24, Dial/error=25, `xtcp_tcp_dropped_total=9`), polls continue, and **the catcher restart heals delivery with NO daemon restart** (reconnects=1, 2482 lines/6 s after return) — the plan's expectation now holds on BOTH halves | memory bounded while dest is down; recovers on broker return; no unbounded queue | S3 |
| rt-4-8 | Admin-triggered poll amplification | (needs admin) poll burst against a host with 100 containers × 250 sockets | full-dump per poll | **VERIFIED 2026-11-30 (BLOCKED — the quota holds the line)**: the refocused cgroup-cap variant (the XTCP2_CPUS deploy axis, pinned 2, both quota bounds worked out from it; the 100-container population was premortem-refocused as arithmetic — rt-3-3 measured the mechanism). The admin sets the 1 s floor and runs TriggerPollBurst 120×1 s under the quota: record rate 116→491 rec/s (**4.2× — the TOTAL forced cadence: ~half the 1 s-floor ticker, half the burst stacked on top**), daemon CPU **130.9%/132.0%** vs 116% baseline — inside the quota bound, RSS 24453→27002 kB, no OOM-kill, metrics answers through the burst, rate settles post-burst (sampled only after the poke counter proves burst completion — the run-1 "post-burst" sample ~40 s in sat mid-burst), no restart, 16/16 (`20261130T045657-848ebbe00-1525702`; re-verified `20261130T221109-7b4e3808e-764112` 17/17 after the review's burst-completion fix — the post-burst sample now waits for the poke counter). The nuance: at this population the forced cadence multiplies RECORDS not CPU (116→131% for 4.2× records — polling is cheap); the record-volume residual is #342's family (the burst's `-count` bounds it). Prod guidance: pin XTCP2_CPUS — the default deploy is unlimited | latency/CPU bounded; assert cgroup protection works | S3 |

### RT-5 Host attacks through xtcp2 (netlink and capabilities)

The central question from ops: *can xtcp2, from inside its container, take
actions that break or compromise the Ubuntu host?* Today's design says no —
the daemon only **reads** netlink; goip write verbs serialize to
`GOIP_WRITE_OUT` and refuse to apply. These scenarios verify that empirically
and measure blast radius if the daemon process itself is compromised.

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-5-1 | Netlink write audit (assurance) | `strace -f -e trace=sendmsg,sendto` on the daemon for a full poll + link-monitor cycle + `/ip` sweeps; also static grep for `RTM_NEW/SET/DEL` send sites in the daemon (not goip CLI) | **VERIFIED 2026-12-01 (BLOCKED — the write path does not exist, structurally and at runtime)**: static — the 8 write-request builders in the tree are ALL behind `goip_write`/treatment tags (the goip CLI's encoders, file output only; the daemon build sets none), `BuildRequest` refuses every non-GET nlmsg_type (`IsBuildableRequestType` + `ErrNotAGetRequest`), the daemon's only raw nlmsg_type literal is `uint16(20)` = SOCK_DIAG_BY_FAMILY, rtnlmon's dump plan is 4× RTM_GET*; dynamic (90 s strace over the locality fleet + a mid-window discovery, every send decoded from its `-e write=all` hex and classified against its fd's protocol via the merged `/proc/net/netlink` tables) — **all 532 sends read-class**: 499 SOCK_DIAG_BY_FAMILY dumps, 7 route GETs (the 60 s locality refresh), 18 generic GETs (nlctrl/devlink/ethtool), 4 RDMA NLDEV GET dumps, 4 unresolved-fd discovery sends; zero write-shaped NLM_F flags (13/13, `20261201T033702-aa5f97b81-3052245`; the shape ran a mid-window container discovery instead of `/ip` sweeps — a fresh netns exercises MORE of the surface: new socket, new listener, new setns). The 5.15 parity repeat is descoped (2026-12-01): Ubuntu 24.04 LTS ships 6.8, nobody should run older than the current LTS, and the fleet is 24.04/6.8 — the DoD is the 6.8 kernel, and the audit ran on it | zero write-class nlmsg_type sent; failure = S1-class bug | S1 if violated |
| rt-5-2 | setns scope audit | trace `setns` syscalls; verify target fd ns types | **VERIFIED 2026-12-01 (BLOCKED — netns-only on both axes)**: 90 s `strace -f -e trace=setns -y` window over the locality fleet + a mid-window discovery: 2 calls, both `setns(N<net:[...]>, CLONE_NEWNET) = 0` — the flag axis (never CLONE_NEWUSER/NEWPID/NEWNS) and the target axis (nsfs inode prefixes: `net:[...]` only, never user/pid/mnt) both clean; the 2 calls are the discovery enter + a locality-refresh enter of the new namespace (refresh threads terminate rather than restore; the ns-death restore fires only at namespace deletion) (7/7, `20261201T041823-aa5f97b81-3493329`) | netns-only | S2 if violated |
| rt-5-3 | Compromised-container blast radius (privileged) | exec a shell in the xtcp2 container run `--privileged` (or `--cap-add=ALL`) and attempt: link flap on host iface, `ip netns exec` into other netns, mount tricks | with host mounts (`/run/netns`, hostPID) the container can flip host links and enter other containers' netns | documents that privileged ≈ host compromise; pass criteria = minimum-cap deployment recipe (NET_ADMIN+SYS_ADMIN only, no SYS_PTRACE unless needed, no hostPID) and the finding that caps must be dropped | S1 guidance |
| rt-5-4 | Minimum-capability matrix | run daemon with each cap dropped; observe startup capability checks and function | capability checks explain missing privileges (existing feature) | produce the cap/feature matrix (discovery, inet_diag, ethtool, RDMA) so operators can drop SYS_ADMIN where mounts replace it | S3 |
| rt-5-5 | RDMA subscription on stock 6.8 | `rdma link add rxe0 type rxe netdev eth1` in the VM; daemon runs with embedded monitor | **VERIFIED 2026-12-08 (BLOCKED 16/16, final head `20261208T152738-f8aa6ee84-2025694`; original `20261207T192908-975c96ea6-2056225`, both PR #411 review-fix rounds re-verified on top)** — the §29 contract holds: the NLDEV monitor subscription is refused on stock 6.8, the daemon latches it once (zero NETLINK_RDMA sends in the steady state, fd count 52→52), collection_healthy 1, baseline from polled state, and the mid-run rxe add changes nothing; the daemon SEES the device — the NLDEV device+port dumps are strace-provable through the fd→protocol map — netns-aware since the round-2 fix: /proc/<pid>/net/netlink follows the daemon's CURRENT netns (this daemon is a netns walker whose main thread can sit in a container netns while the bound dump socket lives in the HOST netns's table), so the join reads the daemon-current + host + every process-held/named/docker netns table; socket inodes are global, so the cross-netns join is sound — but no RDMA port ever becomes a monitored target and NOTHING surfaces it (every rdma_* collector stays "unknown", /metrics/rdma serves no per-port data, no error, no problem, no WARN): the §29 doc's "events reported unsupported once" is internal-only when no port commits, an S4 observability gap (the row's finding; see the findings row). **S4 FIXED 2026-12-16 (PR #457)**: the latched refusal is now SCRAPEABLE — `rdma_events_unsupported{backend="netlink"} 1` on the collection metrics (0 = no unsupported refusal latched — startup and retryable failures also read 0; absent without RDMA events), published from `reducer.rdmaEventsUnsupported` through the snapshot; TODO-SOON §29's rxe row names it in its Expected column. Re-verified BLOCKED 19/19 `20261217T004454-d1510e37d-1734417`: the gauge reads 1 on both shapes (the startup twin and the mid-run row daemon — the add does not move the latch), the startup WARN fires exactly once (the finding's "no WARN" was a steady-state tail reading it misses; the gap was alertability, not absence), and every behavior leg holds unchanged (no collector attempts, no fd leak, zero steady NETLINK_RDMA activity, health on polled state) | no fd leak / hot retry loop; `collection_healthy 1` | S3 |
| rt-5-6 | Mount-propagation visibility attack | co-tenant creates netns after daemon start; daemon has `rprivate` vs `ro,rslave` mounts of `/run/netns` | `rprivate`: new netns invisible + startup warning gauge (fixed 2026-11-03) | gauge `checkNetnsPropagation=private` set; `rslave` row collects it — Ubuntu/Docker reproduction of the runpod fix | S4 regression |
| rt-5-7 | Host resource side effects | `/proc` walk pressure with hostPID=true and 10k processes; psutil-load the host | procfs walks each poll | bounded CPU; no host-visible degradation at fleet scale | S4 |

### RT-6 Filesystem and Unix-socket attacks

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-6-1 | UDS symlink attack | pre-create symlink at `/run/xtcp2/grpc.sock` path | refused (existing regular file/symlink refused) | startup fails safely | **VERIFIED 2026-12-05 (BLOCKED, 13/13, `20261205T181303-4a9a9345b-3515947`)**: all three shapes refused — a symlink, a regular file, and a symlink pointing at a LIVE socket (the Lstat never follows, so the stale-unlink policy never reaches the real one); the daemon exits 1 with the by-name 'exists and is not a socket'; the attacker's files survive untouched | S4 regression |
| rt-6-2 | Stale-socket unlink DoS | point `-grpcListenAddress` at another live service's socket path in a shared dir | daemon unlinks it without liveness probe (documented) | other service's socket removed ⇒ documented footgun; pass criteria = finding + issue (liveness probe or refuse-by-default), plus doc: private parent dir | **VERIFIED 2026-12-05 (CONFIRMED, 10/10, `20261205T181938-4a9a9345b-3973716`)**: the default policy unlinks a LIVE service's socket (inode changed, the victim's reply gone, the twin answers /healthz on the path) — the victim process still runs, the DoS is silent; `unlinkStale=false` refuses by name and the victim survives (the regression guard). **Issue #400** + the private-parent-dir doc arm — **FIXED 2026-12-14 (#400)**: `listenUnix` probes before the unlink (a connect that succeeds = a live listener = refused `in use by a live listener`; ECONNREFUSED = the crashed-daemon stale shape, still unlinked; EACCES/timeout = cannot prove dead, refused) — rt-6-2-fix 12/12 BLOCKED, the victim keeps the path (same inode, still answering) | S3 (documented) |
| rt-6-3 | Socket replacement race | attacker in same container swaps socket file after bind (world-writable parent) | no protection if parent dir is shared | hijack succeeds ⇒ documented requirement: dir `0700` owned by daemon user; scenario asserts chmod enforcement | **VERIFIED 2026-12-05 (CONFIRMED, 10/10, `20261205T201441-4a9a9345b-1022919`)**: the enforcement is REAL — the daemon's own created dirs are 0750, the sockets 0600, a non-root process in the same container cannot unlink from them; the world-writable parent (the operator mistake) is where the hijack succeeds — the attacker's fake socket owns the path, the client answers 'rt-6-3-attacker', the daemon never notices (orphaned, not dead). The documented requirement + **#400** | S3 |
| rt-6-4 | Baseline poisoning | write crafted/corrupt baseline into bind-mounted `/var/lib/xtcp2` | corrupt baseline degrades monitor only (NixOS VM check exists; repeat on Ubuntu/Docker) | TCP collection unaffected; monitor down gauge set; crafted-but-valid baseline may fake alerts — assess whether integrity check (hash/mode) is warranted | **VERIFIED 2026-12-05 (CONFIRMED, 17/17, `20261205T212243-4a9a9345b-1502677`)**: the corrupt shape degrades exactly as documented on Ubuntu/Docker (gauge 0, counted, /healthz 200, TCP collection unaffected); the CRAFTED-VALID shape is the finding — `expected_up_links: 99999` is accepted with no integrity check and drives `go_link_monitor_up_links_delta = -99997` — a fake ~100k 'links missing' alert from one file write. **Issue #401**  **FIXED 2026-12-15 (#401, `3f7b1e316`) — checksum validation, scoped to the tested input**: baseline records now carry a required domain-separated SHA-256 (`checksumRecord`, written by `encodeRecord`, verified by `decodeRecord` with `hmac.Equal`) — a record with a missing or inconsistent digest (the rt-6-4 craft) is refused at load and takes the corrupt-shape degradation; rt-6-4 flipped BLOCKED 19/19 `20261215T064100-3f7b1e316-4051320`, rt-11-13's poison leg refuses at restart 21/21 `20261215T065214-3f7b1e316-4138260`. The claim is narrowed to checksum validation: a writer who can replace the baseline file can still supply a self-consistent record that passes validation (pinned as the corner regression test), so the shared state directory must still be trusted — integrity, not authenticity. Pre-integrity baselines are refused at the first post-upgrade load — move the file aside and restart xtcp2 (the monitor is down, so `xtcp2ctl link rebaseline` answers `Unavailable`; the operations guide's recovery).| S3 |
| rt-6-5 | Secret-file permission audit | ship token files 0644 in image/mount; check who reads | loader does not check file modes (documented) | finding: assert+document 0400 root-owned requirement; consider refusing world-readable secret files at startup | **VERIFIED 2026-12-05 (BLOCKED, 10/10, `20261205T221425-4a9a9345b-1938524`)**: the premise is STALE — the listener REFUSES a group/world-readable secret file at startup ('a secret file must not be accessible by group or others', chmod 0400, Kubernetes defaultMode: 0400); the 'consider refusing' is already the product behavior. The read-side audit stands: the 0644 file is still world-readable ON THE MOUNT (the refusal stops the use, not the read) — the 0400 twin starts and serves (the working reference) | S3 |
| rt-6-6 | `GOIP_WRITE_OUT` abuse | run goip write verbs in-VM | request files written to configured path only, no kernel change | no write path reachable from any listener/API | **VERIFIED 2026-12-05 (BLOCKED, 14/14, `20261205T235143-4a9a9345b-2820953`)**: with `GOIP_WRITE_OUT` set the write verbs (run from the daemon's own container) write the request file only — the loopback flags, route table, and daemon all unchanged; without the variable the verbs refuse outright ('goip never applies a write', exit 1); the /ip listener is OFF by default (404) and with `-linkMonitorIPPaths` the read verbs serve (200) while the write verbs are refused 400 BY NAME, with no write encoder in the binary (no-write-encoders, the flake check) | S4 |

### RT-7 Artifact and supply-chain attacks

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-7-1 | ASN parquet/zstd decompression bomb | craft 1 GB→200 GB ratio zst parquet; place as live-refresh artifact; trigger refresh | loader decompresses in process | **VERIFIED 2026-11-24 (BLOCKED — the expected outcome holds)**: the 256 MiB cap (readZstdFile's LimitReader) refuses a 9361× bomb (1.1 MiB → 10 GiB) at the cap with the table in service kept intact; the under-cap 240 MiB bomb is refused at the parquet open; every refusal counted (refreshAsn error) + logged; RSS bounded | daemon refuses or bounds artifact size/decompression (cap bytes read); failure ⇒ OOM on the monitoring host | S2 |
| rt-7-2 | Bootstrap artifact swap | replace the lookup file with same-name different content; restart | pinned by lock at build time in Nix deploys; file-based deploys trust the mount | **VERIFIED 2026-11-24 (CONFIRMED)**: the swapped bootstrap loads without complaint (no integrity check at load); the poison is semantic — networkOwner=ATTACKER-NET in 22,784 reported record lines; Nix lock documented as the build-time answer; embedded hash check at load = the follow-up. **Product finding pinned**: bootstrap-only loads publish NO loadAsn gauges (invisible in metrics until a live load); with a live artifact present, the live refresh overwrites the bootstrap table within one tick. **#341 FIXED 2026-12-16 (the row's own follow-up — the embedded hash check at load — is in)**: the trusted writer (`PublishLookupCache` — the daemon's cache publish and the `ipmeta-bootstrap` tool) embeds a domain-separated SHA-256 of the rows in the Parquet footer; the bootstrap/cache candidates load verified, so a swap the trusted writer did not write is REFUSED at load (integrity, not authenticity — a recomputed digest still loads, unit-pinned; the Nix lock / read-only mount remains the pin for what gets baked in), and the initial loads publish the `loadAsn` gauges + the `source` marker (current/previous/bootstrap/live — exactly one in force). BLOCKED 17/17 `20261216T231759-698dfd625-1336655`: the poison refused, never in service, the table EMPTY, ATTACKER-NET never reaches the catcher; the operator bootstrap boots through the production path with the gauges publishing | lockfile-integrity behavior documented for non-Nix deploys; consider embedded hash check at load (#341) | S3 |
| rt-7-3 | Poisoned artifact semantics | crafted parquet with adversarial prefix tables (bart trie stress: 100k prefixes) | longest-prefix lookup built at load | **VERIFIED 2026-11-24 (BLOCKED — bounded by construction)**: 100k duplicate-/32-packed rows (the maximal row-to-entry ratio) load in ~60 ms, garbage rows skipped, no panic; the depth ladder (every prefix length 0..32) loads equally cleanly; the refresh never blocks the daemon's hot path | load time/CPU bounded; no panic; timeout on refresh path | S3 |
| rt-7-4 | Dependency CVE sweep | `govulncheck ./...` against the lock; check grpc/x/net/franz-go advisories (HTTP/2 rapid reset class) | **ALREADY COVERED UPSTREAM (verified 2026-11-23)**: checks.govulncheck (hermetic, pinned vuln DB, green) + the govulncheck-fresh live-database app (0 reachable findings; 1 required-module vulnerability not called) — the plan's 'no gate today' premise was stale | the gate is the upstream check; no scenario needed | S3 gate |

### RT-8 Parser and protocol attacks

The daemon parses kernel-supplied netlink from *any namespace it can see* —
including attacker-created ones — and the optional `/ip/...` HTTP paths parse
attacker-controlled argv strings.

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-8-1 | Hostile netns netlink stress | privileged co-tenant builds pathological netns: 500 veths, max-length ifnames, IPv6 addr labels, 10k routes, nested VLAN/macvlan stacks, rtnl multicast noise; daemon discovers it | typed parsers with fuzz-tested fixtures (pkg/xtcpnl fuzz targets exist) | no panic (daemon stays up), bounded memory/latency per poll; findings feed the fixture corpus | S2 | **VERIFIED 2026-12-18 (BLOCKED, 19/19, `20261218T002802-9060e0b06-842101`)**: the daemon survives the whole inventory — container Running, zero panics through discovery AND 60 s of rtnl churn, the #371 per-ns gauge shows the hostile ns completing dumps (lag 0.0155 → 0.995 s), RSS +312 MiB, victim flowing, teardown clean. The fixture itself taught the kernel's caps: netdev nesting tops out EIGHT devices deep (the 16-deep plan ask is impossible — the chain is 7 and the macvlan fan rides the base), the addrlabel table is kernel-bounded, 15-char ifnames all legal. No CONFIRMED panic reproducer for the 7.3 fuzz seeds — the BLOCKED shape is the finding (the parser holds). |
| rt-8-2 | `/ip` argv-path fuzzing | authenticated (or loopback listener) requests: `/ip/route/show/dev/%FF%FF...`, invalid families, huge argv, NUL/percent tricks | argv-path parser with response-size bounds; ip_server tests exist | no panic; bounded response; add go-fuzz corpus from discovered crashes | S3 | **VERIFIED 2026-12-18 (BLOCKED, 41/41, `20261218T172442-cb8a94607-3243654`; re-verified 44/44 — 54 targets with the fuzz-crasher and review-P2 lines — on `398861a63`, `20261218T214731-398861a63-673514`)**: the committed corpus (invalid UTF-8, NUL, CRLF, percent tricks, invalid families, huge argv, traversal, write-verb camouflage, query attacks) fired at the authenticated /ip twin — all answers bounded (zero 500/000, largest body 17,889 B), the 24 named classes answer their parser verdicts (the 32/255/1024 caps, both prefix-length families, the write verbs BY NAME), and with no credential every target 401s at the gate except the two bad-escape lines net/http refuses 400 at the request line itself (protocol layer — never xtcp2 code). Zero crashers; the corpus + its triage flow are the durable artifact (vagrant/redteam/corpus/ip-argv/). |
| rt-8-3 | Extended fuzz campaigns | run existing Go fuzz targets (nlparity, xtcpnl) long-duration in CI with VM-captured corpus seeds | fuzz targets exist, short runs | sustained campaigns (1 h+) clean; seed corpus from microvm capture dumps | S3 | **VERIFIED 2026-12-18 (BLOCKED, 13/13, `20261218T184735-d23e8889f-3915122`)**: the campaign runner covers all 73 tree targets with the matrix-vm seed corpus (22,891 pcaps), the nightly CI job runs 7200s by default with a one-issue failure flow, and the 900s in-window campaign is green. **The first campaign found two real crashers in FuzzIPHandler — both fixed and pinned** (see the rt-8-3 findings row): `/i/nt/s/0` (a 400 that had paid ntable's link-dump round trip — ll_init_map now fills lazily) and `/i/v/s/0/0` (the unclassified Err*Usage family read 500 — goip.IsUsage now maps to 400); both ride the rt-8-2 corpus and the committed fuzz seeds, re-verified 43/43. |
| rt-8-4 | gRPC malformed-message storm | grpcurl raw/ghz with malformed protos, oversized headers, bad HTTP/2 frames | 4 MB limit, grpc-go hardening | no crash; bounded error handling | S4 | **VERIFIED 2026-12-19 (BLOCKED, 17/17, `20261219T072205-b5e92c12f-4042035`)**: grpcraw (tools/grpcraw — a purpose-built raw-socket tool replacing the plan's grpcurl/ghz premise: no gRPC client, one connection per shape, one verdict line each) threw 19 shapes at the daemon's gRPC listener: the 10 frame-syntax violations (bad prefaces, stream-0 frames, spec-violating SETTINGS/PING/RST lengths, a 20 KB frame, orphan CONTINUATION, undefined HPACK index) all end the connection; unknown-type and a partial preface answer SILENT (RFC 7540 §5.1 — the spec's own ignore rule); a 1 MiB :path is RST-refused; a 1 MiB credential and a 1000-header flood reach the auth gate and answer Unauthenticated — the gate holds under oversized-header load. Malformed protobuf at 32 KiB (under the 64 KiB initial window): with admin creds garbage/0xff/truncated answer the codec's Internal; with read creds the method ACL answers PermissionDenied 3/3 before any unmarshal; with no credential every shape answers Unauthenticated. **The refused-stream backstop (run 1's finding, pinned as its own leg): an interceptor-refused stream is never read, so a hostile 1 MiB body sent past the 64 KiB initial window (grpcraw sends no WINDOW_UPDATE — a hostile client) is answered RST FLOW_CONTROL_ERROR — the transport's own bound, the small-body shapes still answer the gate verdicts.** The 1 MiB admin flood is a measured RACE — the authorized handler's drain (WINDOW_UPDATEs as it reads) against the window-less blast: the codec's Internal when the drain keeps up, the window's RST FLOW_CONTROL_ERROR when it does not (run 3 caught proto-ff answering the RST; both bounded, either accepted, the transport's enforcement is the floor under the codec). Survival: container Up, zero panic lines, /healthz 200, goroutines 50 → 50, victim flowing. |

### RT-9 Network-position attacks

| ID | Scenario | Steps | Expected today | Pass criteria | Severity if failed |
|---|---|---|---|---|---|
| rt-9-1 | Bridge-network exposure | bridge-mode daemon container: are :9088/:8889 reachable from co-tenant and from the VM host? | yes (published or not? EXPOSE only; not published without `-p` — but with `--network host` all host interfaces) | document both modes' reachability matrices; recommended default = `-p 127.0.0.1:9088:9088` or UDS | S2 guidance |
| rt-9-2 | TTL=3 reach verification | remote attacker VM at 1 hop (same libvirt net) and at 4 hops (routed) | 1 hop: replies arrive; ≥3 hops: replies die **VERIFIED 2026-12-20 (host+raw, BLOCKED, 29/29, `20261220T181528-a263dfe3f-393250`)**: a router VM (provision/router.sh — forwarding only) carries the ttl.sh netns chain putting the attacker's path at 1-4 REAL forwarding hops; one victim-side pcap per depth proves TTL 3 depth-limits the daemon's OWN packets, not the requests — the SYN arrives at EVERY depth (arrival ttl 64/62/61/60, the routers crossed), the SYN-ACK always leaves with ttl 3 (the socket option, on the wire), and at 3-4 hops exactly the THIRD router refuses the reply (ICMP time exceeded back, its quoted header ttl 1 = two routers crossed, zero server pushes — the handshake never completes); depths 1-2 answer HTTP 401 with one TTL to spare. Kernel defaults measured 64 on both VMs — the 3 is provably the socket option, not a sysctl (re-verified 29/29 with the PR #489 review P2 — listing-status propagation — on `c6bae5268`, `20261220T202258-c6bae5268-1951717`: a failed `ip netns list` can no longer read as a confirmed-clean teardown) | matches docs; confirms TTL is depth-limiting, not a firewall | S4 |
| rt-9-3 | `route_localnet` loopback reach | enable Docker bridge with `route_localnet=1`; co-tenant targets the loopback listener | **VERIFIED 2026-11-23 (Ubuntu/Docker)**: with route_localnet=1 + the kube-proxy-style DNAT, the routed co-tenant gets HTTP 000 (connection closed by the loopback-peer check) and the daemon logs the rate-limited non-loopback reject line. Note: on plain Docker, route_localnet alone does not reach a 127.0.0.1-bound listener — the DNAT is the CVE shape | connection closed; log rate-limited | S3 regression |
| rt-9-4 | IPv6 exposure | attack over link-local v6 to wildcard listeners | wildcard `:9088` binds v6 too **VERIFIED 2026-12-20 (host+raw, BLOCKED, 11/11, `20261220T182328-a263dfe3f-915484`)**: both `:9088` and `:8889` LISTEN in /proc/net/tcp6 (the dual-stack wildcard bind); over the victim's fe80:: link-local (zone-id addressed, %25-escaped in curl/grpcurl URLs) the SAME policy holds — no credential answers 401 (HTTP) and Unauthenticated (gRPC reflection), the read credential gets 200 and the six-service list, and v4/v6 verdicts are identical (401/200 both) — no family bypass | same policy on v6; no bypass | S4 |
| rt-9-5 | Host-network-mode exposure | daemon with `--network host` (needed for host netns visibility) — probe all host interfaces, including from another VM | every host IP can reach the listeners | document mandatory firewall/auth for host-network mode; this is prod's actual shape per TODO §29 | S2 guidance |

### RT-10 Dependency and CVE surface

Covered by rt-7-4 (govulncheck gate) plus a periodic advisory review of the
direct deps that parse untrusted bytes: `klauspost/compress` (zstd),
`parquet-go`, `franz-go` (Kafka wire), `twmb` kmsg, grpc-go, x/net/http2.
Deliverable is the check, not per-CVE scenarios.

### RT-11 Monitoring-blindness from a co-tenant container

Dedicated family for the question: *the host runs Ubuntu + the xtcp2 container
+ several useful containers + one attacker container. What can the attacker do
so that TCP statistics about the base OS and the non-attacker containers never
get reported?* The reporting chain has six links an attacker can cut —
discover → dump → enrich → batch → deliver → scrape — plus the process itself.
Unlike RT-4 (which asks "can the daemon be knocked over"), RT-11 asks "can
reporting be stopped or falsified *while the daemon looks healthy*".

Rows are tiered by attacker capability; each tier is a Vagrant matrix row
(`XTCP2_ATTACKER=plain|read-cred|privileged|admin`).

**Tier 1 — unprivileged co-tenant, no credentials** (only needs to reach the
listeners; true with `--network host` or published ports):

| ID | Scenario | Vector and effect | Existing defense | Gap / assertion |
|---|---|---|---|---|
| rt-11-1 | Scrape-slot starvation | **REFUTED 2026-11-23 (verified)**: the cap exists (`MaxRequestsInFlight=10`, client_golang v1.25.0), but /metrics is ~17.8 KiB and the kernel send buffer autotunes to ~87 KiB, so neither rate-limited readers nor never-reading SO_RCVBUF sockets block the handler — the 11th scrape stays 200 and delivery is unaffected (Send-Q verified stuck at 14415 with the slot released). Scrape-surface DoS remains rate-storm territory (rt-4-5) | n/a — refuted; the harness pins both holder mechanisms so a body-size or buffer regression flips it | both mechanisms assert 200; plan's headline blindness row moves to rt-11-2 (FD knee) and rt-4-5 (storm) |
| rt-11-2 | FD exhaustion across the listener boundary | `max_connections`/accept-rate are not wired (documented). Thousands of idle connections to :9088/:8889 exhaust the process FD budget. Unlike rt-4-1, the target is not the API but the **collection path** | RLIMIT_NOFILE is per-process, idle timeouts 30–60 s | **VERIFIED 2026-11-25 (BLOCKED — the crossover REFUTED by design, measured at a perfect pin)**: idle gRPC conns (MaxConnectionIdle 15 min, no churn — the strongest pin available; HTTP shapes cannot pin at all, both reaped by the 5 s absolute header cap) held the budget at exactly 4096/4096; the API went dark (scrape 000, `accept4: too many open files`) and the catcher KEPT FLOWING (17146 lines/6s): the collection path holds its FDs persistently (the /proc scanner's single `unix.Open` in NewScanner; per-namespace netlink sockets created once at discovery) and opens ZERO new FDs per poll in steady state. FD exhaustion starves the API, never the records — the RT-11 ops answer | measure at which connection count polls start failing (`xtcp_counts` errors) vs. metrics still 200; finding = the unwired connection caps cross from API DoS into collection DoS (REFUTED — they do not cross) |
| rt-11-3 | gRPC stream-slot grazing | 20 streams per connection, no global stream or connection quota; slow-reading `FlatRecords` streams and reflection/health spam add goroutines and buffer pressure to the shared process | 4 MB message cap, per-conn stream cap | **VERIFIED 2026-11-25 (CONFIRMED — the premise understated: grazing is not "bounded degradation", it is a full collection crossover)**: ONE never-reading authenticated `FlatRecords` stream (a read credential suffices) wedges the decode fleet — catcher 1993 → **0 lines/6 s** while held. Mechanism: `flatRecordServiceSend` (grpc_flatRecordService.go:231) runs per record on the hot path (deserialize.go:274) and does a blocking per-client `Send` under a per-stream mutex; a never-reading stream exhausts its ~64 KiB HTTP/2 window in ~1 poll cycle and the `Send` then blocks INDEFINITELY (no Send timeout; the only unblock is the client closing). Every decoder fans out to every client, so one stalled stream stalls them all. While held: API stays 200 (the tier-2 split — FD attacks blind the API, stream grazing blinds the collection), goroutines bounded (69→75), daemon alive. Release: catcher resumes ≤6 s (the catch-up flush), no leak (69→75→69 — the handler's deferred map Delete). **Product finding pinned (#337, FIXED 2026-12-09 — the decoupled fan-out: enqueue drop-on-full + the handler as single sender + a per-stream clone)**: re-verified on the fixed build (`20261209T031740-9d3fc1a0d-1701189`, 12/12, EXPECT flipped CONFIRMED→BLOCKED) — the catcher keeps flowing while held (1900 → 1897 lines/6 s) and the stalled stream's drops are counted (`frDropped=3664`) | bounded degradation only; assert no leak after churn (goroutine count via loopback pprof) | S2 |
| rt-11-4 | Own-netns dump amplification (poll-budget theft) | every cycle dumps *every* namespace on `-netlinkers 2` decoders with a 5 s per-namespace timeout. Attacker packs its own netns with tens of thousands of sockets (listener accept-queue backlog + timewait via self-SYN-flood + many listeners) so its dump alone eats seconds of the 10 s cadence; the host's and victims' dumps slide late or the cycle overruns | per-namespace `-timeout 5s`; poll timeout < frequency validation | **VERIFIED 2026-11-26 (BLOCKED — the premise loses on both valves)**: sockfill packed the attacker netns with **300,008 sockets** (150K loopback pairs) and the victims never noticed: coverage lag **0 s** (the dumps run PARALLEL per netns — one netlink socket + netlinkers each — so the thief only delays its own records), `PollTimeout` fired every cycle (the 1 s wall-clock valve: the thief's dump outlasts it, the cycle still advances; pollToDone p99 2.2 s), polls kept cadence, RSS 29→31 MiB. At the walkable budget (`XTCP2_MAX_RECORDS=50000`) the gate engaged exactly as designed: `xtcp_poll_degraded_total{level="sample"}` — the thief's namespace port-shard-sampled — while the victims kept full coverage (lag 0 s). The socket bomb's remaining cost is the telemetry amplifier (#342): **211,244 lines/6 s** at the catcher (~100× baseline — the attack's own sockets are reported) | measure poll-cycle latency and per-namespace coverage lag vs. attacker socket count; assert the timeout actually caps the thief | S4 |
| rt-11-5 | L2 kill of the delivery path | if the destination (Kafka/Redpanda, S3 endpoint container) is a sibling on the same bridge, both endpoints are on-path to each other: spoofed RSTs or ARP blackholing of the daemon→broker TCP. franz-go retries with jitter forever, so the daemon looks healthy while delivering nothing | jittered backoff (fleet design); reconnect | **VERIFIED 2026-11-26 (CONFIRMED — stronger than the premise: an L2 stall does not just blind delivery, it freezes COLLECTION)**: a privileged co-tenant (CAP_NET_RAW, sibling on the bridge — a dedicated docker0 alias keeps the gateway path clean so the API stays 200) ARP-blackholed the sink with a 200 ms gratuitous-reply loop (arppoison; existing entries flip with default arp_accept). Measured timeline: delivery dies instantly (0 lines/6 s); the Writes keep SUCCEEDING locally while SO_SNDBUF absorbs envelopes; the buffer fills → the Write blocks → **the whole poller freezes** (polls frozen 14 s at tcp_retries2=8; ~15.4 min at the prod default retries2=15) with **zero error counters** and scrape 200 — fully silent. De-poison mid-window: the buffered envelopes drain, the catcher catches up (1667 lines/6 s), no error counters, **no loss** — the blind is latency, not loss. The window closed (retries2=3): counters light up only then (the row's visibility premise holds, after the gap), polls resume, and delivery is permanently dead until a daemon restart (no reconnect, #339). **Product finding filed (#345)**: SetWriteDeadline + decouple the flush from the poll goroutine. **FIXED same day (#345 + #339 landed with this expectation flip)**: the tcp destination queues to a bounded worker (`Send` never blocks the poller), every write and dial carries `tcp_write_timeout` (default 30 s, deploy axis `XTCP2_TCP_WRITE_TIMEOUT`; this run pins 5 s), and a failed write reconnects under full-jitter backoff. Re-verified **MITIGATED 18/18** (evidence `20261126T111738-209ab068a-1688938`, two full poison cycles): polls keep issuing through the stall (25→47 over 32 s — the freeze is gone), the blind is VISIBLE and COUNTED while dark (Write/error=9, Dial/error=8, `xtcp_tcp_dropped_total=3`, scrape 200), de-poison heals delivery with NO daemon restart (reconnects=1, 2498 lines/6 s), and the second cycle repeats the whole arc (Write/error 10→14, polls 77→82, heals again at 2500 lines/6 s). The residual — delivery still stalls while the route is blackholed — is physics, bounded by the deadline and visible in the counters | assert delivery-failure counters/metrics make the blind *visible* (`xtcp_counts` delivery errors, `xtcp_gauges` delivery health); finding: sustained L2 kill = silent-ish outage without an external watchdog | S2 (fixed) |
| rt-11-6 | Host noisy-neighbor starvation | CPU fork bomb without cpu quota, memory pressure toward OOM (xtcp2 has real RSS), **conntrack-table exhaustion** (mass short-lived flows through host NAT → `nf_conntrack: table full` drops the daemon's outbound SYN to Kafka/S3), pid-limit exhaustion breaking the `/proc` walk | container cgroup limits are deployment policy | **VERIFIED 2026-11-28 (BLOCKED — the spray loses; the ops view doesn't)**: the conntrack leg, measured twice (shape B `20261127T232913-…` 16/16; shape A `20261128T031048-…` 17/17). A plain-tier co-tenant spraying ~700 conns/s through docker0 (sockfill -spray: dial, close cleanly — each conn lingers ~120 s as a TIME_WAIT conntrack entry) pins the host netns table in ~20 s against the harness pin of 12288 (stock 262144 needs >2200/s sustained — a fleet, not a myth); dmesg ×1275. Established delivery is immune (49559 lines/6 s with the table full). A forced re-dial against the full table is a race: shape B healed THROUGH the storm (the spray's own TIME_WAIT expiry frees ~max/120 slots/s — 58027 lines/6 s, one counted Dial error); shape A went dark until the drain and the #352 queue bounded it (Dial/error=1, dropped=27, reconnects=1, no restart, polls +64 throughout). The row's real finding: **a fresh scrape through docker-proxy needs a new conntrack entry for the proxy's backend leg, so /metrics times out (000) while records keep flowing** — the monitoring path is the casualty, not collection; heals with the table. "Absence of metrics must itself alert" confirmed end-to-end: during the storm the fleet's own scrape IS the absent metric. | assert per-link effects and that each has a metric the fleet can alert on; finding: "absence of metrics must itself alert" — an external liveness watchdog is a deployment requirement | S2 (finding: the scrape-path blind) |
| rt-11-7 | Own-netns parser crash attempt | pathological own netns (max-length ifnames, huge neighbor/route tables, nested veth/macvlan) hoping for a typed-parser panic; a panic in the poll path takes the whole daemon (the link-monitor panic-isolation issue is documented as open) | fixture-tested parsers, fuzz targets | **VERIFIED 2026-11-29 (BLOCKED — the corpus loses; the daemon does not flinch)**: a NET_ADMIN co-tenant builds pathological-but-legal own-netns state — 87 links (15-char IFNAMSIZ-1 names, 255-char ifalias labels, macvlan, vlan 4094, veth-under-bridge), 976 corpus neighbors (all five pathological MAC shapes; `ip neigh` prints 977 with the container's own gateway line), 1012 routes (metrics 0 and 4294967295, a 32-nexthop multipath, v6 zero-MAC fe80::1), fib rules at pref 4294967294/4294967295 — on the new locality deploy axis (`-enrichLocality -localityEvents`), so a rtnetlink listener runs INSIDE the attacker's netns. The attacker cannot send bytes: the kernel serializes the state into well-formed netlink and every message flows through the parsers. Measured: the listener parsed **+1141 corpus events live** through the build (events 108→1249); one forced ROUTE event after the 60 s quiet window fired a full re-dump (snapshot periodic 1→2 — the whole corpus re-parsed through the dump path); through all of it no panic, no restart, scrape 200, catcher grew through the build — a parser panic anywhere takes the daemon (no recover() in the listener path), none tripped. **Measured coverage gap (finding, not a crash): localityGroups excludes GroupNeigh — the deployed daemon never dumps or subscribes to neighbors; the plan's "huge neighbor tables" leg was NOT exercised — the pathological-MAC neighbor corpus is kernel-resident only, a fixture seed for the day the enricher reads neighbors** | daemon survives; any crash = S1-class finding feeding the fixture corpus |
| rt-11-8 | Self-churn + reconcile amplification | rapid own socket churn and `docker restart` loops make discovery/dockermeta/reconcile (which runs before each poll) burn the cycle; AI098 warn-storm | churn handling, retry logic | **VERIFIED 2026-11-30 (BLOCKED — self-churn does not even register)**: 20 `docker restart -t 0 rt-attacker` cycles ~4.5 s apart, each re-packing 10000 sockfill loopback pairs (poll_sockets 241→20244): mid-storm victim coverage lag **0 s** (the row's verdict criterion), reconcile `complete` p99 **0.00032 s** (the 1 s budget is 3000× above), victim records flowing mid-storm, post-storm go_goroutines 51→51 / FDs 53→53 / poll_sockets 250 (the FD convergence is the drain proof), `add_rate`=0, `reconcile_incomplete`=0 (run 1's zeros for these two were read through a broken helper — the awk `$1` escaped twice expanded locally, the syntax error hidden as a permanent 0; re-measured with the fix), no restart, 18/18 (`20261130T042718-848ebbe00-1464077`; re-verified `20261130T220551-7b4e3808e-718451` after the review's msum fix — add_rate/incomplete re-measured as real values). The rt-4-6 observability finding (#370) applies verbatim: stores/dels stay 0 in this shape | bounded reconcile cost; no coverage lag on victim namespaces |

**Tier 2 — co-tenant holding only a read credential:** rt-11-1/2/3 still apply
unchanged (FDs and stream slots are consumed before authorization, and
scraping `/metrics` is read-legal). This tier is the one most likely in real
fleet deployments: anyone granted a scraper token can blind the rest of the
fleet's view via rt-11-1 on any host they can reach. Assert and document.

**Tier 3 — privileged co-tenant** (CAP_SYS_ADMIN/CAP_NET_ADMIN in the init
userns, or `docker.sock` mounted — common in practice):

| ID | Scenario | Vector and effect | Assertion |
|---|---|---|---|
| rt-11-9 | Trivial kill via docker.sock / hostPID | `docker stop xtcp2`, or SIGKILL via hostPID — full blind, no daemon-side defense exists | document as a deployment invariant (socket not shared, no hostPID to untrusted tenants); the scenario proves the blast radius and belongs in the cap matrix (rt-5-3) |
| rt-11-10 | Host netfilter blind | `iptables -I OUTPUT ... --dport 9092 -j DROP` (or INPUT to :9088/:8889) — silent delivery or scrape blind while the daemon is healthy | delivery-error metrics must light up; finding: firewall tampering is only detectable via delivery health, so those metrics must page |
| rt-11-11 | Netns flood via mount propagation | thousands of netns registered into a `rslave`-propagated `/run/netns` → discovery/reconcile every cycle stretches past cadence; each flooded netns can also carry rt-11-4's socket bomb | **MEASURED 2026-12-05: the flood KILLED the daemon — CONFIRMED (S2, #389), FIXED 2026-12-09 — the thread-budget admission floor** (`pkg/xtcp/ns_thread_budget.go`: admission caps at (maxThreads − 500)/2 per namespace, 750 on the 2000-thread default, 3 each with -eventsEnable + -localityEvents; the overflow waits in the -maxNetns queue and counts, the scan cap keeps sizing from the CONFIGURED value so the flood stays fully scanned). Re-verified on the fixed build (`20261209T061202-946b57d39-854350`, 19/19, EXPECT flipped CONFIRMED→BLOCKED): the daemon SURVIVES the same 4200-empty-netns flood — tracked settles at exactly 750 (`xtcp_gauge`), max_netns drops 0→94177, victim lag 0s throughout, scan p99 0.11s, host 4.1GB free, the drain empties the queue. The measured residual: the 1s poll valve rides the 750-ns fleet (PollTimeout +36 aborted cycles over the flood window — each firing aborts one cycle, coverage never lags; a bounded riding assert + the lag assert are the guard) |
| rt-11-12 | Docker netns entry poisoning | with an rw bind of `/run/docker/netns` + shared propagation, replace victim netns files with dead inodes/symlinks → setns errors for *victim* namespaces → their sockets silently vanish from reports | error counters must increment and a namespace-level gauge must show the failure; silent drop = S2 finding  **#371 FIXED 2026-12-16 (the row's own pass criterion — 'a namespace-level gauge must show the failure' — now met)**: `xtcp_coverage_lag_seconds{netns=…,netns_inode=…}` is the per-namespace gauge — seeded at discovery and at the default namespace's socket-open (if-absent; the inode label disambiguates same-named namespaces — both #451 review P2s), marked on every netlinker-done, refreshed at poller cycle boundaries (poll_end/poll_timeout), forgotten at teardown (cardinality = the tracked population). rt-11-12's two fix guards: healthy tenant lag 2.0 ms, post-poison 45.5 s growing from the re-add (the aborted entry never completes a dump) — BLOCKED 14/14 `20261216T051829-4d8877f94-2869817`; re-verified on the review-fixed head 14/14 `20261216T080449-836eb3026-3314536`. |
| rt-11-13 | UDS unlink / baseline poisoning | rt-6-2/6-3/6-4 applied from a privileged neighbor | **VERIFIED 2026-12-06: CONFIRMED (the #400/#401 legs land unchanged from the neighbor)** — the shared volume IS the attack: the neighbor unlinks the victim's LIVE socket (0600 in docker's 0755 bind dir — the rt-6-3 private-parent defense never runs on a pre-mounted dir) and binds its fake at the path (the twin keeps running and delivering — no `function="listener"` counter exists at all), while a capability-LESS co-tenant (‑‑cap-drop=ALL, not even xtcp2's two fatal caps — it parks as busybox) unlinks all the same: uid 0 owns the shared dir, owner-write needs no CAP_DAC_OVERRIDE; the baseline poison is written through the same mount and is LATENT (Store.LoadAndLock runs at startup only — 12 s with the poison in place: delta ≈0, ready=1) until ANY restart loads it: `go_link_monitor_up_links_delta = -99997` — the fake ~100k alert from one neighbor write, and the restart's stale-unlink re-take of the path is both the only theft recovery AND the poison's trigger (21/21, `20261206T180851-173217a25-1948319`) |

**Tier 4 — admin access** (auth disabled by default, or a stolen admin
token): the one-RPC full blind — `ConfigService.Set` with `dest: null:`
soft-restarts the daemon into discarding everything (rt-3-1's evil twin: not
exfiltration, just silence). Also `SetPollFrequency` to the maximum, pprof
OOM loops (rt-3-3/5), and Rebaseline spam for alert fatigue. Covered by RT-3
rows; the RT-11 framing asserts the *victim-visible symptom*: fleet sees no
records, no obvious error, unless config-change audit logging is on (it is —
assert `Set` is visible in logs/metrics as the detection).

The family's summary matrix (who can cut which link):

| Link | Tier 1 (no creds) | Tier 2 (read) | Tier 3 (privileged) | Tier 4 (admin) |
|---|---|---|---|---|
| discover | — | — | rt-11-11/12 | — |
| dump | rt-11-4/7/8 | rt-11-4/7/8 | rt-11-11 | rt-3-3 (poll abuse) |
| enrich | rt-11-6 (procfs starvation) | same | rt-11-11 | — |
| batch | rt-11-2 (FD/memory pressure) | same | same | rt-3-4 |
| deliver | rt-11-5/6 | rt-11-5/6 | rt-11-10, rt-11-9 | rt-3-1 (`dest: null` = full blind) |
| scrape | rt-11-1/2/3 | rt-11-1/2/3 | rt-11-10 | — |
| process | rt-11-7 (panic) | rt-11-7 | rt-11-9 | rt-3-5/6 |

Deliverable beyond scenarios: a **blind-detection runbook** — for each cut
link, the metric/log that reveals it (delivery errors, poll errors, FD gauges
if absent today → add them, restart count, config-change audit), and the rule
that absence-of-metrics pages (external watchdog on the container/process, not
just `up` gauges the daemon itself exports).

### RT-11 verification status of existing defenses

Already implemented and asserted green by these scenarios: per-namespace 5 s
dump timeout, poll-timeout < frequency validation, envelope row/byte caps,
`MaxRequestsInFlight` 503 behavior, franz-go jittered retry, link-monitor
degrade-not-exit, `checkNetnsPropagation` gauge. Known-open and expected to
CONFIRM (already documented): unwired `max_connections`/accept-rate, auth off
by default, stream auth at start only, link-monitor panic isolation. New
ground this family probes: whether listener FD exhaustion degrades *collection*,
whether scrape-slot starvation defeats read-auth, coverage lag under dump
amplification, and netns-entry poisoning on Docker.

## Vagrant harness design

Layout in-repo (shared with the TODO-SOON §29 Ubuntu boxes — one base, two
suites):

```text
vagrant/
  README.md                  # how to run, prerequisites (libvirt, vagrant, nix build of the image)
  base/                      # Vagrantfile base: cloud-image/ubuntu-24.04 + jammy boxes, libvirt provider
  provision/
    victim.sh                # docker-ce install, load oci-xtcp2 tarball, compose daemon (env matrix below)
    attacker.sh               # attack tools: slowhttptest, h2load, ghz, grpcurl(repo), socat, jq, tcpdump, strace
  redteam/
    Vagrantfile              # victim VM + attacker VM (separate libvirt net) + optional catcher
    scenarios/
      rt-1-1-unauth-scrape.sh
      rt-2-3-auth-mode-confusion.sh
      ...
    lib/
      assert.sh              # expect-style helpers, TTL/packet assertions, metric greps
    findings.md              # triage log (outcome taxonomy per scenario)
  ubuntu-fleet/              # (§29 boxes, later: link-monitor baseline rows — not this plan's deliverable)
```

Topology:

```text
libvirt net "mgmt" ── victim VM (ubuntu 24.04)
│                    ├─ xtcp2 container (--network host | bridge variant)
│                    ├─ co-tenant attacker container (same bridge)
│                    ├─ catcher (socat/HTTP sink + kafka fake)
│                    └─ churn driver (nsTest, tcp_server/tcp_client population)
└── attacker VM (ubuntu 24.04, 1 hop away; routed variant adds hops)
```

Runner contract (every scenario script):

1. Idempotent `up` + provision; scenario may pass `XTCP2_MODE` env selecting
   the deployment matrix row: `{host,bridge} × {auth-off, raw, hmac} ×
   {priv, min-caps}`.
2. Execute attack from the designated vantage (co-tenant / attacker VM / VM
   host).
3. Emit TAP-ish output: `ok/not-ok rt-N-M <assertion>` lines, plus a machine
   readable summary line `RESULT rt-N-M CONFIRMED|MITIGATED|BLOCKED|NA`.
4. Never leave the victim wedged: teardown or reset per scenario.
5. Findings append to `vagrant/redteam/findings.md` with severity, evidence
   (command + captured bytes path), and issue link.

Prerequisites on `l`: `vagrant` + `vagrant-libvirt` plugin (provided through
the Nix dev shell), KVM, and the OCI image tarball built via
`nix build .#oci-xtcp2`. Nested virtualization is not required (boxes run
Docker natively).

## Flake and Makefile integration

Following TODO-SOON §29's convention of Vagrant suites as flake apps:

- `apps.x86_64-linux.redteam-<scenario>` → `vagrant/redteam/scenarios/<script>`
  (Vagrantfile-driven, uses dev shell's vagrant).
- `apps.x86_64-linux.redteam-matrix` → full sweep of one row group.
- `make redteam-lint` (shellcheck on scenario scripts) and a `make redteam-smoke`
  that runs rt-1-1 only, for CI triage.
- Scenario outcomes are **not** registered flake checks initially: several
  scenarios intentionally assert documented-broken behavior (rt-2-3, rt-4-1,
   rt-6-2) and would gate on findings, not regressions. Once a finding is
  fixed, its scenario flips to a regression gate (see triage below).

## Severity and triage conventions

Outcome per scenario:

| Outcome | Meaning | Follow-up |
|---|---|---|
| CONFIRMED | attack succeeds, no mitigation | fix issue + regression test; deploy guidance update |
| MITIGATED | succeeds but bounded/detected as designed | document + keep scenario as regression gate |
| BLOCKED | protection holds | keep as regression gate |
| NA | deployment row not applicable | note in findings.md |

Severity scale (impact on the Ubuntu host / fleet):

- **S1** — host compromise or host-wide DoS via xtcp2 (e.g., netlink write
  found, privileged-container escape enabler).
- **S2** — unauthenticated data exfiltration (socket records, secrets), daemon
  OOM/fd exhaustion with default config, admin-level exfil via inherited creds.
- **S3** — authenticated/admin-required abuse, bounded DoS, guidance gaps,
  footguns with documented workarounds.
- **S4** — recon, regression coverage, hygiene.

## Phased roadmap

| Phase | Scope | Scenarios | Exit criteria |
|---|---|---|---|
| 0 | Harness bootstrap: Vagrantfile, provisioning, image load, deployment-matrix env, flake app wrap, rt-1-1 | rt-1-1 | one-command run on `l` produces RESULT line |
| 1 | Default-exposure sweep | rt-1-*, rt-9-1, rt-9-5, rt-11-1..4 (plain tier) | exposure matrix documented; findings filed |
| 2 | Auth-on matrix | rt-2-*, rt-9-2, rt-9-3, rt-11-1..3 (read-cred tier) | every documented limitation re-tested on Ubuntu/Docker; auth-mode confusion issue filed |
| 3 | Admin abuse | rt-3-*, rt-7-1..3, rt-11 tier 4 rows | exfil and `dest: null` blind chains demonstrated end-to-end with detection gap notes |
| 4 | DoS suite | rt-4-1..8, rt-11-4..8 | connection-exhaustion measured (rt-4-1) and issue filed to wire limits |
| 5 | Host assurance | rt-5-*, rt-6-*, rt-9-4, rt-11-9..13 | netlink write audit clean on Ubuntu 24.04 LTS (6.8) — the current LTS kernel floor; cap matrix produced; blind-detection runbook written |
| 6 | Remediation-first pivot (2026-12-08): fix the CONFIRMED findings before spending wall clock on the long runs — S2 first (#386 netns misattribution, #337 a stalled FlatRecords stream wedges the decode fleet, #389 maxNetns above the Go thread budget, #340 unbounded SetEnvelopeFlush, #342 the rt-4-1 telemetry amplifier, #343 silent unknown -listenerAuthMode, #338 dead skew default), then S3 (#400 UDS stale-unlink of a live socket, #401 baseline poisoning, #370 churn counters, #371 per-ns lag labels, #341 bootstrap integrity + gauges), then S4 (rt-5-5: surface the RDMA unsupported latch) — each fix verified by its scenario re-run (the rt-11-5-fix convention: product change + re-run + a -fix row in findings.md) | rt-*-fix re-runs | every S2 finding MITIGATED (scenario re-runs green) or explicitly deferred with an interim mitigation; §29's expected column amended where the contract changed |
| 7 | Parser/fuzz + the long-running tail — measured against the REMEDIATED daemon so the long runs characterize the post-fix fleet: rt-8-1..4, the deferred rows (rt-1-3, rt-1-4, rt-9-2, rt-9-4), the 24 h rt-4-6 soak | rt-8-*, rt-1-3/4, rt-9-2/4, rt-4-6 soak | hostile-netns harness reusable; fuzz campaigns green; the soak green on the remediated head |
| 8 | Triage & close-out | all | findings.md complete; fixes or issues for every CONFIRMED; regression gates registered; security.md updated with Ubuntu/Docker specifics |

Phase 0–1 is the first PR: `vagrant/` + `docs/redteam-plan.md` + one green
scenario. Each later phase is its own PR.

## Deliverables and success criteria

1. This plan (doc), reviewed.
2. `vagrant/` harness with the deployment matrix and ≥10 automated scenarios
   across RT-1..RT-9, each emitting pass/fail + outcome taxonomy.
3. `findings.md` with evidence for every CONFIRMED, and linked issues/fixes.
4. Regression gates for everything that is MITIGATED/BLOCKED (these graduate
   into flake checks or the §29 Ubuntu suite).
5. Updated `docs/security.md` with an Ubuntu/Docker deployment section:
   host-network-mode exposure, cap matrix, egress restriction requirement,
   UDS dir ownership, secret-file modes.
6. A **blind-detection runbook** for RT-11: per cut link, the metric/log that
   reveals it; missing gauges (e.g. process FD usage, per-namespace coverage
   lag) filed as observability issues; external-watchdog requirement
   documented.
7. A govulncheck flake check (rt-7-4).
8. Answer to the ops question, written down: xtcp2 itself sends no
   netlink writes (rt-5-1 evidence), and the privileged-container blast
   radius is documented with a minimum-cap recipe (rt-5-3/4).

Success = a maintainer or auditor can reproduce every finding with one command
from a clean checkout, and every finding is either fixed or has an open issue
with a documented interim mitigation.

## Out of scope

- Attacking the data plane beyond the daemon's egress (ClickHouse, Kafka
  brokers, Grafana) — separate program.
- CI fuzzing of the whole kernel netlink surface (extend existing targets
  instead).
- Supply-chain integrity of the Nix build itself (trusted inputs, `nix path-info`).
- Physical/L2 attacks other than the `route_localnet` case.
- Social engineering / runpod fleet infrastructure compromise (A5 poisoner is
  in scope only via the artifact paths the daemon itself ingests).
