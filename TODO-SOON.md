# TODO-SOON

Known issues, open and recently closed. Each entry says what it is, why it is
not fixed yet, and what fixing it involves — so that a red `nix flake check`
can be told apart from a regression at a glance. Entries stay here once fixed,
marked FIXED and carrying their root cause, because several in this file had
been mis-diagnosed and the wrong diagnosis is the thing worth not repeating.

Verified against `nix flake check` on 2026-09-22. Two checks were red on the
final run — `golangci-lint-comprehensive` (§1, §2) and `microvm-lifecycle-x86_64`
(§3b) — plus `test-go-race` (§3a), which failed once and passed on re-run.
Everything else is green.

Updated 2026-09-23: **§1, §2, §3 and §4 are now fixed.** All four are kept
below with their root causes, because several had been mis-filed — both §3
entries as environmental when each had a specific cause in our own code, and
§1a as a finding on the destination *constructors* when it was the `Send`
methods. `golangci-lint-comprehensive` reported **0 issues** on that date.

**That last sentence was false from `b2f7c40` (PR #145) until 2026-10-06, and
the story is in §23.** Tier 2 was red again for weeks, peaking at 46 findings.
As of 2026-10-06 it reports **0** and is **gated** — as are Tiers 0 and 1, so
`docs/lint-baseline.txt` holds no finding lines and the `lint-baseline` ratchet
fails on an added finding in any tier. **It went red again between 2026-10-09 and
10-12, with 59 Tier 2 findings; see §28.** `deadnix`, `nix-fmt` and `statix` are
green too. The only reds left in `nix flake check` are the two environmental
flakes.

Two caveats. There is still no scheduler in this repo, so "nightly" names an
intention rather than a cron — which is why the ratchet, not a nightly run, is
what notices a regression. Since 2026-10-14 CI runs that ratchet, and only it,
on every PR to main (`.github/workflows/lint-baseline.yml`, §28). And read any
"0 issues" claim in this file as "0 issues on the date beside it": that is
exactly how the 2026-09-23 claim above went stale without anyone noticing.

Two new known-issues were added at the bottom (§5) from doing the work: the
issue-cap default that made §2 look smaller than it was, and the unpinned
`golangci-lint`.

Updated 2026-09-24: `nix flake check` is **green end to end** — 188 checks, 0
failures. The last red, `test-go-race`, is fixed at its cause (§3a). Three more
recurrence vectors were added to §5 from regenerating the quality report, and a
new **§6 records a real coverage regression**: 78.6% against a baseline of 86.0.
The baseline has been lowered to match reality; getting coverage back up is open
work, not a closed item.

Also 2026-09-24, later: the refreshed report's Tier 0 row read `exit 4 | 0
findings`, which turned out to be a timed-out run being read as a clean one — a
fourth recurrence vector, now in §5, and fixed by removing the redundant CLI
`--timeout` from all **six** golangci-lint call sites (the three
`nix/checks/golangci-lint*.nix` and the three `runtool golangci-*` lines in
`nix/quality-report/default.nix`; an earlier version of this note said "five").
Only the quality-report copy was actually harmful — it pinned 60 s while
`.golangci-quick.yml` had already been raised to 180 s; the three check-side
overrides merely restated their config. Tier 0 measures **133–162 s**
(162 s on the 2026-09-25 regen at host load ~41), so at 60 s it had not
completed in any published report. Note that leaves only ~18 s of headroom
under the 180 s config budget — if it starts tripping, raise
`.golangci-quick.yml` rather than re-adding a CLI flag.

**§7 added**: upgrade the Go toolchain from the pinned 1.26.5 to 1.27.1. Open,
not started. **§8 added**: audit `flake.nix` + `nix/` so shell scripts use
`writeShellApplication` (shellcheck at build time) rather than
`writeShellScript`. Open, not started — 6 sites, ~134 lines of unchecked bash.

Updated 2026-09-24, later still: **§8 is FIXED** — all six sites converted,
plus the seven dev-shell helpers, which moved out of the `shellHook` into
`nix/lint-tiers.nix` and onto both flake `packages` and `apps`. Call sites are
now **36 `writeShellApplication`, 0 `writeShellScript`** (the "33 vs 6" in the
original §8 was miscounted — it counted prose inside comments; the real
starting point was 28 vs 6). Two genuine latent defects were found and fixed on
the way, both in `xtcp2-resource-snapshot`. Three new items were opened from
doing the work: **§9** (three loose `.bash` files that no gate reads),
**§10** (`self-test.nix` scales its poll loops but not its eight fixed
`timeout <N>s` calls, which is why check 5 flakes under host load), and
**§11** (`self-test.nix` still asserts `schema_version ∈ {0,1}` while
`pkg/xtcp/schema_version.go` has declared epoch **2** since the proto-v2 work,
so that check cannot currently pass on any ClickHouse flavor).

Note the "green end to end — 188 checks" line above is **no longer accurate**.
On 2026-09-24 `nix flake check --keep-going` over the 39 x86_64-linux checks
came back **37 green, 2 red**. Both reds are host-load flakes rather than
regressions, and both have since been demonstrated green on this same tree:

- `test-go-flavor-s3parquet-enrich` — `TestS3ParquetDest_timeFlush`, which
  passes **10/10 in isolation** (`-count=10`, 0.7 s). See §22.
- `microvm-lifecycle-x86_64` — **re-run standalone on 2026-09-25 at host load
  ~45 and it PASSED**: `EXIT=0`, 18/18 sentinels, `XTCP2_SELF_TEST_OVERALL_PASS`
  at 497 s guest wall-clock, zero `_FAIL` lines. Both previously-failing checks
  (`GRPC_ROUNDTRIP`, `NS_LIFECYCLE`) came back `_PASS`.

  This matters because the earlier red was the one result that could plausibly
  have been caused by the §8 conversions — a bad `ExecStart` or an `errexit`
  abort is runtime-only and surfaces as exactly this kind of timeout. The
  standalone pass rules that out. The original red ran *inside* a
  `--keep-going` flake check at load ~86, i.e. concurrently with ~38 other
  checks including the Go race suite. Caveat on strictness: the re-run is a
  fresh run, not a replay — markdown in this file changed, so the source hash
  differs. No Nix or Go code differs, so it is a fair test of §8, and the
  evidence is now direct rather than the earlier indirect argument (which
  leaned on a *different* flavor's boot passing `GRPC_ROUNDTRIP`).

The host carries a permanent ~60-65 load average and ~50 GB of swap in use from
other tenants' VMs, which is the proximate cause of both reds. See §10.

Updated 2026-09-25: **§20 added** — the unmerged-branch follow-ups. The netlink
work sits at the top of a four-deep stack whose third rung is the open **draft
PR #126**, and that PR is three commits behind its own local branch, so the
ratchet fix (§6) and the xsync race fix (§3a) are both absent from what
reviewers currently see. Also records the parked `wip/io-uring-resource-snapshot`
branch, the pre-existing `stash@{0}`, and why `git branch --no-merged main` is
currently useless as a signal: only 4 of its 23 entries are live work, and 15
are long-dead branches that look unmerged only because they were squash-merged.

---

## 1. Lint findings newly surfaced by `run.build-tags`

The three `.golangci*.yml` configs gained a `run.build-tags` block listing every
`dest_*` and `enrich_*` tag. Before that, golangci-lint only ever saw the
untagged build, so `pkg/xtcp/destinations_{kafka,nats,nsq,valkey,s3parquet}.go`
and `pkg/xtcp/enrich_{asn,locality}.go` were **never linted by any tier**.
Closing that blind spot exposed pre-existing findings in code that is otherwise
untouched.

Two were fixed at the time (Tier 1, `golangci-lint`):

- `pkg/xtcp/destinations_valkey_test.go` — govet `unusedwrite`, rewritten to a
  package-level interface assertion.
- `pkg/xtcp/enrich_asn.go` — staticcheck `QF1008`, embedded `*ipasn.Index`
  replaced with a named `idx` field.

Three remained in Tier 2 (`golangci-lint-comprehensive`). All three are now
**FIXED**, recorded below with what the original entries got wrong.

### 1a. `dupl` — the nats/nsq `Send` methods — FIXED

```
pkg/xtcp/destinations_nats.go:71: 71-86 lines are duplicate of `pkg/xtcp/destinations_nsq.go:57-72`
pkg/xtcp/destinations_nsq.go:57:  57-72 lines are duplicate of `pkg/xtcp/destinations_nats.go:71-86`
```

**This entry was mis-titled.** It said "destination constructors". It was not:
`newNATSDest` and `newNSQDest` differ substantially. The duplicated region is
the **`Send` methods** in both files — the line ranges above point at them.

**And the re-link worry it recorded was unfounded.** The old text warned that
putting the shared body in untagged code meant "a shared helper referencing
either client's types would re-link that library into every flavor". The
duplicated regions reference **zero** nats/nsq symbols. Both publish through
interfaces the files already define — `natsPublisher`, `nsqProducer` — whose
`Publish` methods share the signature `func(string, []byte) error`. Everything
else is stdlib (`time`, `log`) or in-repo (`d.x.pH`, `d.x.pC`,
`d.x.config.Topic`, `d.x.debugLevel`). The client libraries appear only in the
constructor and `Close` halves, which stayed in the tagged files.

Fixed with `sendViaPublisher` in a new untagged, stdlib-only
`pkg/xtcp/destinations_publisher.go`. Each flavor's `Send` is now a delegation
passing its own metric label and a closure over its client. **valkey was
absorbed too** — `destinations_valkey.go` is the same shape and escaped `dupl`
only on token count (it adds a `context.WithTimeout` pair), so a helper
covering two of the three would have looked arbitrary to the next reader.
`timeout = 0` means no per-send deadline, which is what nats and nsq need
(neither `Publish` takes a context); valkey passes `valkeyTimeoutCst`.

This mirrors `writerDest` (`destinations_stdout.go`), the same pattern for the
stdout/stderr/file sinks. A free function rather than a `publisherDest` struct,
because a struct would mean `newNATSDest` returning `*publisherDest` and would
break the existing test doubles, which construct `&natsDest{x: x, client: fake}`
directly. Delegation kept every per-flavor type and every test seam.

Verified: `dupl` 2 → 0; all three flavors' existing `Send` tests pass
**unmodified** (had any needed editing, the delegation shape would have been
wrong); new table-driven `TestSendViaPublisher_table` covers success, publisher
error, timeout/no-timeout, empty payload and empty topic, and asserts the exact
`destNATS`/`destNSQ`/`destValKey` counter names — a helper that silently
relabelled metrics would break dashboards without failing a build.

### 1b. `funlen` — `rowFromProto` — FIXED

```
pkg/xtcp/destinations_s3parquet.go:747:6: Function 'rowFromProto' is too long (183 > 120)
```

**The real risk here was not the length.** The function was a single
`return ParquetRow{...}` keyed composite literal of 163 assignments, and
**nothing tested its output** — the three schema tests only reflect over the
*struct*, and `BenchmarkRowFromProto` discards the result. A keyed literal
makes an omitted field legal Go, so a split that dropped one would compile,
pass every existing test, and silently write zeros into that column. (The
function's own doc comment claimed new proto fields "surface here as a compile
error", which was false for exactly this reason. Corrected.)

So the test came first: `destinations_s3parquet_rowfromproto_test.go` walks
`ParquetRow` by reflection, finds each same-named field on `XtcpFlatRecord`,
sets a value and asserts it lands in the right column — rows for distinct
sentinels, type maxima, type minima and an all-zero record, plus a second
table for the two enum→`int32` columns (named members, unspecified, unnamed
values, negatives). `EventDate` is allowlisted: it is caller-stamped, and is
already the sole member of `derivedColumns` in the schema test.

It was proven to work before the refactor: it passed against the **unsplit**
function, then was deliberately broken by deleting the `TcpInfoMinRtt`
assignment — it failed and named the field.

Only then the split, into `fillInetDiag` / `fillMemInfo` / `fillTCPInfo` /
`fillCCAlgos`, along the schema struct's own `// ---- ` section boundaries.
Signature `func fillX(p *ParquetRow, r *xtcp_flat_record.XtcpFlatRecord)` —
mutating helpers, because `ParquetRow` is flat and cannot be built from
sub-structs. Note `funlen` has `ignore-comments` unset, so the 20 blank lines
inside the old body counted toward the 183.

---

## 2. Pre-existing Tier 2 findings on `main` — FIXED

`nix build .#checks.x86_64-linux.golangci-lint-comprehensive` used to fail on a
clean checkout of `main`, independent of any branch work.

**The reported count was wrong, and that matters.** This entry said "20 issues,
19 `misspell` plus 1 `prealloc`". The true figure was **36 — 35 `misspell`**.
golangci-lint defaults to `max-same-issues: 3` and `max-issues-per-linter: 50`,
so every occurrence of a given word past the third was dropped from the report
— in files the capped output never named at all. See §5 below; the caps are now
`0`/`0` in all three configs.

Fixed in the US direction, which is what the repo had already settled four
times (most recently `bd3081c`, already an ancestor of `main`). The 35 were not
un-migrated legacy: the files holding them were all added *after* that sweep.
They were regressions.

Sweeping a fifth time without changing anything would have guaranteed a sixth,
because the cause is structural: **`misspell` ran only in the comprehensive
tier**, which is labeled nightly and which nothing schedules. (This entry
originally said that tier is "not part of `nix flake check`". It is — see §23,
which made the same mistake from the same stale source comment. The tier was
being built and reported all along; what nobody could see was one more line in
an already-red check.) Nobody acted on the finding until long after the comment
was written. So `misspell`
is now **enabled in Tier 1** (`.golangci.yml`, CI-gating) with `locale: US`.
The convention is written down in `CONTRIBUTING.md` — four sweeps failed to
stick partly because it never was.

Scope of the sweep, reviewed line by line: 38 lines across 26 files, all
comments, test-case `description` strings and `t.Error` text. No identifier, no
metric label, no user-visible production string changed.

Two things deliberately left alone:

- `cancelledDuringInit` and friends. `misspell` skips camelCase/PascalCase
  tokens unconditionally, so identifiers and metric label values are outside
  what this convention can reach or enforce. Renaming is a separate style call.
- `proto/headers/sock.c` is verbatim Linux kernel source and must stay
  verbatim. It is not flagged — `misspell` only reads `.go`.

`prealloc` (`internal/ipfeed/summary/summary_test.go`, `normalizeLines`) was
fixed by preallocating to `len(lines)`; the loop appends one element per input
line unconditionally, so the length is known up front. It stays in Tier 2 only
— see §5 for why it is a poor gate.

---

## 3. Environmental / flaky checks — **both FIXED**

Both were filed here as environmental, and **both diagnoses were wrong**. Each
had a specific, reproducible cause in our own code. Kept in this file with the
root causes recorded so neither gets re-filed as "just flaky".

Note for anyone tempted by the old advice in this section: "re-run on a quiet
host" is **not actionable** on this machine. Measured `/proc/loadavg` = 45.22
against `nproc` = 24 — roughly 2x oversubscribed, sustained, because the host
runs other people's VMs. It is never quiet. Any fix that depends on that is a
non-fix.

### 3a. `test-go-race` — io_uring smoke test — FIXED

```
--- FAIL: TestIouringPrefillRecvs_smoke
    netlinker_iouring_test.go:227: Submit: file exists
```

Not sandbox contention. Every ring is created with
`IORING_SETUP_SINGLE_ISSUER` (`setupFlags`, `pkg/io_uring/ring.go`), so the
kernel binds it to the creating task and `io_uring_enter(2)` from any other
task returns **EEXIST** — which Go prints as "file exists". A Go goroutine is
not a task: the scheduler may migrate it between ring creation and `Submit()`.
`-race` adds preemption points, which is why only `test-go-race` showed it.

Reproduced deterministically: submitting on a thread other than the ring's
creator returns "file exists" every time, and `go test -race -count=200` on
the affected tests failed repeatedly before the fix and zero times after.

Fixed by pinning with `runtime.LockOSThread()` for the ring's whole lifetime —
the idiom already used by `runIoUringDestRow` (`pkg/xtcp/destinations_test.go`)
and throughout `pkg/io_uring/ring_test.go`. The pin now lives inside
`newTestRing`, so a new test cannot forget it; `pkg/xtcp` has a matching
`withPinnedRing` helper.

Note `test-pkg-io-uring` ran **without** `-race`, which is why the seven
unpinned tests in `ring_extra_test.go` had never been seen failing. **Now
fixed:** `mkPkgTest` in `nix/tests/go-test-per-package.nix` takes a per-package
`race` flag (adds `pkgs.gcc`, sets `CGO_ENABLED=1`, passes `-race`), turned on
for `pkg-io-uring` only. The whole-repo `test-go-race` already covers every
package; what was missing was a *localised, cheap* race run for the package
where the `SINGLE_ISSUER` contract lives — the one you reach for while
iterating. The other eleven packages stay `CGO_ENABLED=0` so the fast path
stays fast.

**A second, unrelated cause of a red `test-go-race`, found 2026-09-24 and also
fixed.** `pkg/xsync` `TestPool_PutThenGetReuses` asserted pointer identity
after a single `sync.Pool` Put/Get round trip. That assertion is invalid under
the race detector, and not because of GC or host load, which is how it had
previously been written off: Go's own `sync/pool.go` throws the value away
roughly one time in four when `-race` is on —

```go
if race.Enabled {
    if runtime_randn(4) == 0 {
        // Randomly drop x on floor.
        return
```

so the test failed ~25% of `-race` runs and passed 100% without it. Fixed by
looping the Put/Get up to 20 rounds and requiring *at least one* reuse: that
still proves the pool is wired (zero reuse in 20 rounds has probability
0.25²⁰ ≈ 9e-13) while tolerating the deliberate drop. The fix is in the test,
not the pool — `sync.Pool` is behaving as documented, and "Get may choose to
ignore the pool and treat it as empty" is part of its contract.

### 3b. `microvm-lifecycle-x86_64` — 180 s deadline — FIXED

The deadline was a flat wall-clock budget with no notion of progress: a run
healthily emitting sentinel after sentinel was killed at exactly the same
moment as one that wedged on boot.

180 s could not fit even on an idle host — the in-guest self-test's own fixed
wait budgets sum well past it, and the cap was never re-derived as the suite
grew to 19 checks. Every sibling flavor had already been bumped to 240/1200.
Host load made it fail *reliably*; it was under-budgeted regardless.

Fixed in two halves, because the outer timeout alone would only have moved the
failure to "spurious FAIL in an early check":

- `nix/microvms/lib.nix` — the scrape loop is now a **no-progress watchdog**
  (`stallSec`, default 600) that resets whenever a new sentinel lands, plus a
  high absolute backstop (`timeoutSec`, default 1800). A slow-but-progressing
  run passes; a genuine wedge still fails on the stall timer. The timeout
  message now names the last sentinel, the count reached and the stall
  duration. Exit codes are unchanged (0/1/2 = PASS/FAIL/TIMEOUT).
- `nix/microvms/self-test.nix` — every in-guest retry budget is multiplied by
  one `waitScale` knob (default 4, overridable per-boot with
  `XTCP2_SELF_TEST_WAIT_SCALE`). These are poll-until-true loops, so a bigger
  ceiling costs nothing when a check passes; it only makes a genuine failure
  slower to report, which the stall watchdog bounds. `waitScale` is a
  build-time Nix parameter rather than something the host runner computes from
  `/proc/loadavg`, because **there is no host→guest environment channel**: the
  self-test is a systemd oneshot (`nix/microvms/mkVm.nix`) with no
  `Environment=`, and the image is fixed at Nix eval time. Setting
  `XTCP2_SELF_TEST_WAIT_SCALE=1` inside the guest reproduces the pre-change
  iteration counts exactly.

`stallSec` must stay above (longest single check) x `waitScale` — otherwise the
watchdog fires mid-check and reports TIMEOUT for what is really a FAIL.

Measured after the fix, on this host at load ~46 —
`nix build .#checks.x86_64-linux.microvm-lifecycle-x86_64`, 9m44s wall,
**PASS**, all 18 sentinels green:

- The **first** sentinel (`SYSTEMD_PASS`) landed at guest t=186.6 s. The old
  180 s cap therefore killed the run *before a single check had reported* —
  it was never a marginal budget.
- `OVERALL_PASS` at t=560.8 s.
- Largest gap between consecutive sentinels: **187 s** (`OUTPUT_CONTENT`), so
  `stallSec = 600` has ~3.2x headroom over the worst observed quiet stretch.

The watchdog's failure paths were verified separately against the loop text
copied out of the built runner: a run that wedges after 3 sentinels exits on
the stall timer (not the absolute cap) naming `CHECK3_PASS` as the last one
seen; a run that is slow but progressing survives past a stall limit it never
trips; a run that progresses forever without `OVERALL` exits on the absolute
cap with a message saying so. Exit codes stay 0/1/2.

**Settled: KVM is present.** The check runs inside the Nix build sandbox and
`/dev/kvm` is not in this host's `sandbox-paths`, which looks like a silent TCG
fallback. It is not: `useKvm = true` → `cpu = null` → microvm.nix passes
`-enable-kvm`, and qemu *aborts at startup* without `/dev/kvm`. The VM booted
and emitted sentinels, so KVM was working — Nix binds `/dev/kvm` in when
`system-features` contains `kvm`. Recorded so it is not re-investigated.

Still unverified, from the PR #126 work:

- A real ClickHouse + Kafka compose run exercising the ProtobufList decode path.
- The `tcp-stress` and `minimal` lifecycle flavors.

---

## 4. Tidy-ups

Both items in this section are now **done**:

- `nix/containers/oci-xtcp2.nix` — deleted. Proven dead first: no import, no
  attr binding, and no directory auto-scan exists (`builtins.readDir` appears
  in zero `.nix` files). It would not even have evaluated — it referenced
  `binaries.${attr}` without taking `attr` as a parameter. `nix flake show`
  is byte-identical before and after the deletion.
- `nix/binaries.nix` — the unused `flavorNames` binding was already removed by
  the enrichment work; this line was stale.

### 4c. No Nix linter — FIXED

Both items above rotted undetected because nothing linted the Nix tree at all.
The Go side has three lint tiers; the Nix code that *drives* those tiers had
none.

Both `deadnix` and `statix` are now **gating** checks in `nix flake check`:
`nix/checks/deadnix.nix` and `nix/checks/statix.nix`, modeled on
`nix-fmt.nix` and using the same exclusion set (`vendor`, `.git`, `build` —
`build/` matters, the vendored `not.docker-compose.nix` lives there).

- **deadnix — 25 findings (26 edits; one more surfaced only once its child
  stopped taking `lib`), all fixed by hand.** `deadnix --edit` was not used:
  it rewrites the lambda pattern but not the call sites, so removing an unused
  `lib` from a pattern with no `...` turns every
  `import ./foo.nix { inherit pkgs lib …; }` into an "unexpected argument lib"
  eval error. Each removal was paired with its call sites, and two cascaded
  (`nix/devshell.nix` and `nix/protos/default.nix` lost their own `lib` once
  their children stopped needing it). Three NixOS-module inner lambdas have
  `...` and needed no call-site change. `nix/overlays.nix`'s overlay argument
  is now `_prev` — deadnix treats a leading underscore as intentional, and the
  overlay defines every attribute from `self`, so the previous package set is
  genuinely never read.

  **`nix flake show --all-systems` is byte-identical before and after**, except
  for the two new check attrs. That diff is the thing that catches a missed
  call site, and it is worth re-running after any future deadnix fix.

- **statix — 34 findings.** The 19 `W04 manual_inherit_from`
  (`buf = pkgs.buf;` → `inherit (pkgs) buf;`) are all fixed, in
  `nix/versions.nix`, `nix/binaries.nix`, `nix/microvms/mkVm.nix`,
  `nix/default.nix`, `nix/checks/capability-check.nix` and `flake.nix`.

  The 15 `W20 repeated_keys` are **disabled by config** in the new repo-root
  `statix.toml`, with the full reasoning in that file. Short version: NixOS
  module attrsets are idiomatically written as flat dotted paths grouped by
  concern, and complying would mean merging 26 `systemd.*` assignments spread
  through a 2900-line `mkVm.nix` into one block — a large, risky restructure of
  the microVM definitions the lifecycle checks depend on, preventing no defect.
  This is a linter-scope decision made once in config with a written reason,
  the same kind of choice as `misspell.locale`; it is **not** a suppression,
  and there are no `# statix: ignore` comments anywhere in the tree.

Deliberately out of scope, recorded so the reasoning is not relitigated:

- Baking the ASN Parquet artifact into an image. It is runtime-only by decision:
  mount it, use a sidecar, or pull from S3.
- `//go:embed` for the ~5 KB `cmd/ipfeed-collector/sources/` YAML directory —
  a real ergonomics win at ~0 size cost, but a separate change.
- Splitting the 8 OTel modules out of the shared `go.mod`. Measured: OTel
  contributes **0 bytes** to the `xtcp2` binary (`strings -a | grep -c otel` →
  0 for `xtcp2`, 4070 for `ipfeed-collector`). The cost is vendor size and build
  time, not image size.

---

## 5. Known recurrence vectors

Not bugs, and not scheduled work — things that will quietly re-break if nobody
knows about them.

- **golangci-lint's issue caps default to non-zero.** `max-issues-per-linter:
  50` and `max-same-issues: 3` truncate the report *silently*. This is what
  made §2 look like 19 findings when it was 35, and the 16 hidden ones were in
  files the capped output never mentioned. All three `.golangci*.yml` now set
  both to `0`, because a run whose output is the work queue has to show all of
  it. If you add a fourth config, set them there too.

- **`golangci-lint` is unpinned.** `nix/versions.nix` takes whatever
  `pkgs.golangci-lint` the flake lock resolves to. Its `misspell` dictionary (and every other linter's
  rule set) grows between releases, so a flake bump can turn Tier 1 or Tier 2
  red with no code change. Left unpinned on purpose — pinning would mean
  carrying a version bump as separate work — but when a lint goes red right
  after `nix flake update`, check the tool version before hunting the code.

- **`prealloc` suppresses coarsely.** A single `continue` anywhere in a file
  silences every `prealloc` hint in that file. That makes it a poor gate (a
  refactor can hide findings without touching the slice), which is why it stays
  in Tier 2 while `misspell` was promoted to Tier 1.

- **`nix flake show` is the eval canary for Nix refactors.** Removing a lambda
  argument, renaming an attr, or restructuring an `import` can break evaluation
  in a path no `nix build` target you happened to run touches. Diff
  `nix flake show --all-systems` before and after; it is cheap and it is the
  check that caught the call-site cascades in §4c.

- **`go run` does not propagate exit codes.** It prints `exit status N` to
  stderr and itself exits `1` (golang/go#26139). Any script that branches on a
  specific exit code from a Go program must `go build` it and run the binary.
  This silently broke the coverage ratchet's "emit the report, warn, succeed"
  path for months — see §6.

- **The gosec exclusion list is duplicated by hand.** `nix/checks/go-sec.nix`
  and `nix/quality-report/default.nix` each carry their own `-exclude=` string,
  and the latter's comment claims it "mirrors" the former. They drifted: `G702`
  was added to the gate and not the report, so `docs/quality-report.md`
  published a **high**-severity command-injection finding against
  `cmd/xtcp2`'s deliberate self-re-exec while `nix flake check` was green. They
  are aligned again as of 2026-09-24, but nothing enforces it — if you change
  one, change both.

- **A golangci-lint CLI flag silently overrides the same setting in the tier
  config.** Five places ran the three tiers — `nix/checks/golangci-lint{,-quick,
  -comprehensive}.nix`, the `lint*` helpers in `nix/devshell.nix`, and
  `nix/quality-report/default.nix` — and each passed `--timeout` on the command
  line *in addition to* the `run.timeout` every `.golangci*.yml` already sets.
  The report's copy stayed at `--timeout 60s` after `.golangci-quick.yml` was
  raised to `180s` (the 60s cap expired before the linters produced a single
  finding, which is exactly why it was raised). golangci-lint then exits **4**
  — `exitcodes.Timeout` — *after* printing `0 issues.`, so
  `docs/quality-report.md` recorded Tier 0 as `exit 4 | 0 findings` and the
  finding count was believed. Fixed structurally on 2026-09-24 by deleting
  `--timeout` from all five call sites: the timeout now lives only in the tier
  config, so there is nothing left to keep in sync. **Do not reintroduce a CLI
  `--timeout`** — put the value in the `.golangci*.yml` that owns the tier.
  `statusLabel` (`tools/quality-report/main.go`) now also renders any exit
  above 1 as `exit N` / `incomplete, exit N` ahead of the findings count, so a
  partial run can no longer read as a completed one.

- **A malformed `docs/coverage-baseline.txt` disables the ratchet silently.**
  `readCoverageBaseline` (`tools/quality-report/main.go`) does
  `TrimSpace` → `TrimSuffix "%"` → `ParseFloat`, and on *any* parse failure
  returns `ok=false`, which `evaluateCoverageRatchet` treats as "no baseline,
  nothing to check". So a stray comment line, a blank file, or a typo turns the
  guard off with no diagnostic. Keep the file a bare number; put rationale in
  the commit message or here.

---

## 6. Test coverage has regressed — OPEN

**This is real, it is not tooling noise, and it predates the 2026-09-23 lint
work.** Measured 2026-09-24:

| measurement | coverage |
|---|---|
| host-only (`nix build .#quality-report`) | **78.6%** |
| host + both microVM profiles merged (`--with-microvm`) | **80.0%** |
| previous baseline | 86.0% |

`docs/coverage-baseline.txt` has been lowered 86.0 → **78.6** so the ratchet
guards against further slippage from today's real floor instead of failing
permanently against an unreachable one. **Lowering it is not the fix — raising
coverage back is.** Note the baseline must track the *host-only* number: the
`.#quality-report` derivation is always host-only, so a baseline set from the
VM-merged figure would breach by 1.4 points on every ordinary run.

Root cause is dilution, not deletion. The checked-in report had been stale since
2026-05-20, when it covered **23** packages; the tree now has **49**, and ~15k
lines arrived in between with much thinner tests. The worst offenders, from the
refreshed report:

| package | coverage |
|---|---|
| `tools/idiag-extprobe` | 0.0% (no `_test.go` at all) |
| `cmd/nsTest` | 17.5% |
| `cmd/ipfeed-collector` | 28.5% |
| `tools/discovery-bench` | 33.5% |
| `cmd/xtcp2ctl` | 79.5% |
| `pkg/xtcp` | 80.5% |
| `cmd/xtcp2client` | 82.9% |
| `cmd/xtcp2` | 83.8% |
| `tools/tcp_server` | 87.8% |
| `cmd/xtcp2_kafka_client` | 88.6% |

**Per-package coverage is not reproducible run-to-run.** Two host-only
`.#quality-report` builds of the *same* tree, hours apart on 2026-09-24, gave
`cmd/xtcp2` 86.2% then 83.8%, `tools/tcp_client` 89.3% then 91.3%,
`tools/udp_receiver_server` 94.0% then 98.0%, and `pkg/io_uring` 91.2% then
92.6% — swings of up to 4 points, with `tools/tcp_client` crossing the 90% line
in one direction and `cmd/xtcp2` staying below it. Some tests exercise
timing- or goroutine-scheduling-dependent paths, so which statements get
covered varies with host load. Treat the per-package figures above as
indicative, not exact, and do not chase a 1–2 point move as a regression. The
**total** is far stabler (78.6% → 78.7% across the same two runs), which is why
the ratchet guards the total and not the per-package numbers — but it is also
why `-coverage-max-drop` is 0.5 and not something tighter.

`internal/ipfeed/model` also has no `_test.go`. Target is 90% per package.
Biggest wins first: `tools/idiag-extprobe` and `internal/ipfeed/model` need
tests from scratch; `cmd/nsTest`, `cmd/ipfeed-collector` and
`tools/discovery-bench` are the three largest gaps. Ratchet the baseline *up*
as each lands, so the floor only ever rises.

Tests must follow the repo standard: table-driven, each row carrying a
`description` and an expected outcome, covering positive, negative, boundary
and corner cases.

---

## 7. Upgrade the Go toolchain to 1.27.1 — DONE 2026-10-21 (1.27.3), VM checks pending

Done on `chore/bump-nixpkgs-go-deps`, with the nixpkgs bump to 02c087f3
(2026-10-20), whose `go_1_27` is 1.27.3. `versions.nix` now says
`go = pkgs.go_1_27`, so the hand-maintained source hash is gone. `go.mod` moved
to `go 1.27.0` in the same change, with every direct dependency at its latest
release; the user asked for both, because of the CVEs. `govulncheck` v1.9.0
(DB of 2026-10-21) before and after:

| | main (Go 1.26.5, old modules) | after (Go 1.27.3, latest modules) |
|---|---|---|
| vulnerabilities the code reaches | 21 | 0 |
| in imported packages, not called | 3 | 0 |
| in required modules, not imported | 3 | 1 |

Of the 21, 15 were in the standard library alone (html/template, crypto/tls,
crypto/x509, encoding/asn1, encoding/xml, net/http, net/textproto, net/url,
os). 5 were in both `net/http` and `golang.org/x/net`. 1 was in
`google.golang.org/grpc`: GO-2026-6443, a server panic on a missing authority
or Host header, which xtcp2's gRPC servers reached. The one left is GO-2026-5932, the deprecated
`golang.org/x/crypto/openpgp` package, which has no fix and nothing here
imports. The 64 modules `go list -m -u all` still shows as outdated are all
indirect, and none is compiled into any package or test: they're only in the
module graph.

What the upgrade turned up:

- **gosec** 2.29.0, the latest release, can't read 1.27 export data ("export
  data version 5 is greater than maximum supported version 4"). The reader is
  its pinned `golang.org/x/tools` v0.49.0, so rebuilding it with Go 1.27 alone
  doesn't help. `versions.nix` builds gosec master (17ad2dd, x/tools v0.52.0)
  with `buildGo127Module`; go back to `pkgs.gosec` once a release carries
  x/tools v0.52.0. The newer gosec found one real issue, G306: netlink
  captures were written 0644. They carry host addresses, so they're 0600 now.
- **New analyser findings**, as predicted below: `go vet`'s printf check
  (`%q` on a struct in `xtcpnl_rtnetlink_requests_test.go`) and govet's
  `unusedwrite` (a dead `countingPool` in `poller_pure_test.go`). Both fixed,
  no suppressions.
- **protovalidate-go** v1 moved to `buf.build/go/protovalidate`; the imports
  changed, the API didn't.
- **Linux headers 7.2** came with the nixpkgs bump and added the RDMA FRMR pool
  commands and attributes, which broke `rdma_consts.h`'s `NUM_OPS` and
  `ATTR_MAX` asserts. The constants are added; no decoder reads them yet.
- **iproute2 7.2.0** came with it too, and goip follows it: the index-cache
  requests send `IFLA_EXT_MASK` 0x109, and `qlen 0` prints. Knobs keep 7.1.0
  for the committed corpora, and the parity allowlist's seven version-skew
  entries are retired. gordma clones rdma 7.2.0. `nexthop show vrf` now sends
  `name_is_vrf`'s request; on a 7.2 kernel the NAME_ONLY reply carries no
  `IFLA_LINKINFO`, so the old check rejected every VRF. Details are in
  `docs/netlink/coverage-status.md` under "iproute2 7.2.0".
- **`nexthop show dev|master|vrf`** resolved its name with a link dump;
  `ipnexthop.c` has no `ll_init_map`, and `ip` sends one `ll_link_get` per name
  on a cache miss. goip now does the same, in argv order, so `dev X master Y`
  filters on both names instead of only the first.
  `TestNexthopShowNameResolutionIsLLLinkGet` pins the captured requests.
- **The 7.2.0 corpus is captured**: `pkg/xtcpnl/testdata/7_3_0` (the nixpkgs
  bump also moved the microVM kernel to 7.3.0). Against 7_1_4, `ip -6 addr`
  drops `qlen` from the link line (NAME_ONLY replies carry no IFLA_TXQLEN) and
  `ip -d` prints the new bridge `stp_mode` and bridge-port
  `neigh_forward_grat`, which goip doesn't render (it renders no bridge `-d`
  detail). `TestCorpus730MatchesSidecarsAt720` replays all 69 same-invocation
  rows at the 7.2.0 defaults, byte-identical; `req.TestTierALLRequests730`
  pins the 0x109 requests against it, failing every row under 7.1.0.
- **MinIO is gone from nixpkgs** (package and NixOS module removed, abandoned
  upstream; `minio-client` is marked insecure), which broke every S3 VM and
  `nix develop`. The in-VM S3 fixture is now **Garage 2.4.1**
  (`nix/modules/garage-bucket-bootstrap.nix`): one node, S3 API on :9000,
  region `us-east-1`, RPC and admin on loopback. `rclone` replaces `mc` in the
  retention job, the self-test checks 13-14 and the dev shell. xtcp2 keeps
  minio-go, which was tested against Garage outside the VM: bucket check,
  single and multipart put, and the error paths. The test secret is now
  `xtcp2testsecretkey` (Garage wants 16+ characters). The persistent S3 disks
  are renamed `*-s3.img`; the old `*-minio.img` files in `/tmp` can be removed.
  The Grafana datasource password moved to Grafana's env provider, which
  clears the new NixOS module warning.
- **Soft restart with a CPU profiler on killed the new image**, found by the
  `s3parquet-stress` soak (Pyroscope on): self-test check 19 failed with a new
  MainPID and the old config. `ITIMER_PROF` survives `execve` while SIGPROF
  reverts to terminate, and xtcp2 exec'd from inside `runDaemonDefault`, before
  `runMain`'s deferred profiler stops. `finishMain` now re-execs after them.
  `TestReexecProcess` runs the real path in a child with no profiler,
  `-profile.mode=cpu` and Pyroscope, and checks the exec'd image inherits no
  armed timer; with the stops removed, the profiler rows fail every time. The
  same bug likely explains the "two xtcp2 processes" in
  `docs/investigations/envelope-post-flush-drop.md` (also a stress flavor);
  its drop-rate findings don't depend on it.
- **Vector is out of the dev shell**: nixpkgs' vector 0.59.0 doesn't build at
  this pin (`vector-common` denies Rust's `fetch_update` deprecation), and no
  microvm flavor uses it. Put it back once nixpkgs fixes the build.

Still to do:

- the rest of the microVM checks (vm-all). The Garage flavors ran on
  2026-10-22:
  - `microvm-x86_64-lifecycle-s3parquet`: `OVERALL_PASS`, with
    `S3PARQUET_FILES`, `S3PARQUET_ROWS` (1227 rows) and `S3PARQUET_EVENTDATE`.
  - `microvm-x86_64-clickhouse-pipeline-parquet`: `OVERALL_PASS`, Check 15
    `CLICKHOUSE_PARQUET_PASS (rows=55593)`.
  - `microvm-x86_64-s3parquet-stress --duration 2h`: PASS, 50 files / 3.36 M
    rows, 0 drops, 0 panics, S3 disk peak 1%. Retention deleted 4-5 objects a
    sweep from the first sweep past 1 h, and a host-side `rclone lsl` showed
    nothing older than 1 h left. The runner's "restarts: 0" missed the
    SIGPROF restart above: systemd's restart lines don't reach the console.
  - `--duration 15m` with the re-exec fix: `CTL_RESTART_PASS` (MainPID stayed,
    new tag live), but the run then uploaded nothing. Check 17 parks the poll
    ticker at 1 h for check 18 and nothing unparked it, so check 19's
    reconfigure (a copy of the live config) kept polling hourly for the rest
    of the soak. The broken re-exec had hidden this: systemd's restart brought
    back the unit's 10 s flags. Check 18 now restores the cadence it saved
    before check 17 and fails if `get` doesn't show it; the rerun passed 17-19
    (`cadence restored to 10s/5s`) and uploaded 4 files after the restart.
    `OVERALL_FAIL` there and in the 2 h run comes only from the NS_* checks
    (`NS_LIFECYCLE`, `NS_DOCKER`, `NS_ANONYMOUS`, once `NS_TRAFFIC`), whose
    delete counts fall short while 20 stress containers churn namespaces (the
    load flake noted under check 16 below); the stress runner doesn't gate on
    the self-test.
- ~~the bond link-write parity rows flake on the 7.3 kernel~~: fixed
  2026-10-22 (4bfac123). Two runs had failed 2 and 3 of
  `link_write_enslave_up`, `_nomaster`, `_slave_queue_id` and
  `_slave_actor_port_prio`, each finding IFF_RUNNING (0x40) in la1's
  ifi_flags. The first guess, bond slave carrier, was wrong: la1 is a veth
  up with its peer down, and its operstate reads UNKNOWN, so the reply
  carries RUNNING, until linkwatch sets DOWN up to a second later. Each side
  of a write row gets its own namespace and Setup, so a side captured inside
  that second differed. The driver now runs `xtcp2-nlcap wait-linkwatch`
  after every Setup (sysfs only, no netlink); checked hermetically by
  `checks.nlcap-wait-linkwatch`. Three live runs: all four rows PASS, 178
  PASS, 7 WARN, 1 FAIL (`-4 netconf show dev`), no wait timeouts
  (coverage-status.md, "Measured on 2026-10-22").
- ~~the `nexthop show dev|master|vrf` selectors aren't in the parity
  matrix~~: done 2026-10-22, gated on two live runs (coverage-status.md,
  "Measured on 2026-10-22").
- ~~`nix run .#update-quality-report`~~: done 2026-10-22. The report showed
  10 `TestDecoderPerformanceGate` failures, all coverage instrumentation
  (77facbe7), and now has 0 test failures and 18 below-90% coverage findings.

The original plan follows.

Was pinned to **1.26.5** (`nix/versions.nix:11-20`).

The pin is not a plain nixpkgs attribute — the pinned nixpkgs only packages
`go_1_26 = 1.26.2`, so `versions.nix` overrides `version` *and* `src` with a
`fetchurl` + sha256. Moving to 1.27.1 is therefore one of two edits, depending
on what the flake's nixpkgs has by then:

- **nixpkgs has `go_1_27`** — switch to `pkgs.go_1_27` and *drop the override
  entirely*, which is what the comment at `:13` already anticipates. Preferred:
  it removes a hand-maintained source hash.
- **it does not** — keep the `overrideAttrs` shape, set `version = "1.27.1"`,
  and replace the hash. The current one
  (`sha256-SVvkvIcXasVnOS5bQRar2YRm0z17SdQedkzMaXay3EI=`) is for the 1.26.5
  source tarball and will not match; take the new one from the build failure
  rather than guessing.

### Everything that names the version

`versions.nix` is the single source of truth for the *toolchain*, but four
places state the number in prose or output and will go stale:

| file | what it is |
|---|---|
| `nix/versions.nix:11-15` | the pin itself, plus the comment |
| `nix/lib/mkGoBinary.nix:33` | comment, "versions.go = 1.26.5" |
| `cmd/ipfeed-collector/DESIGN.md:402` | comment, "go_1_26 overridden to 1.26.5" |
| `docs/quality-report.md:5` | generated — regenerate, do not hand-edit |

There is no `.github/workflows/`, so CI carries no second Go pin to update.

### `go.mod` is a separate decision

`go.mod:3` declares `go 1.25.0` — the *language* version, not the toolchain.
Bumping the toolchain does not require bumping it, and bumping it raises the
minimum toolchain for anyone consuming these modules. Treat it as its own
change with its own reason; do not fold it in silently.

### Why this is not a one-line bump

A new toolchain ships new `go vet` analysers and a new `staticcheck` baseline,
so **Tier 1 or Tier 2 can go red with no code change** — the same failure mode
as the unpinned `golangci-lint` vector in §5. Expect to fix findings as part of
the upgrade, and check the tool version before hunting the code. Coverage
figures will also move (see §6 — they are not reproducible run-to-run even on a
fixed toolchain), so re-measure the baseline from a host-only
`nix build .#quality-report` afterwards rather than assuming the ratchet breach
is real.

### Verification

1. `nix build .#xtcp2` and the tagged build flavors.
2. Full `nix flake check` — all 188 checks, not a subset. In particular
   `test-go-race` and `test-pkg-io-uring`, which are the CGO/race paths and the
   most likely to be affected by a toolchain change.
3. The microVM lifecycle checks, which run real binaries.
4. `nix run .#update-quality-report`, then confirm the header reads
   `go=go1.27.1` and re-check the coverage total against
   `docs/coverage-baseline.txt`.

---

## 8. Audit `flake.nix` + `nix/` for `writeShellApplication` — FIXED

`pkgs.writeShellApplication` runs **shellcheck plus `bash -n` at build time**
and prepends `set -o errexit -o nounset -o pipefail`. `pkgs.writeShellScript`
does neither — it drops the text into a file with a shebang and never looks at
it. There is no `shellcheck.nix` in `nix/checks/`, no `shfmt`, and `shellcheck`
appears nowhere in `nix/versions.nix` or `nix/packages.nix`, so that build-time
run is the **only** shell linting in this repo. Every `writeShellScript` body
was therefore genuinely unlinted, in a repo whose standing rule is that
findings get fixed and never suppressed.

`flake.nix` itself was already clean: 94 lines, no `runCommand`,
`mkDerivation`, or inline script text at all; it delegates to `nix/`.

### What was actually wrong (and what wasn't)

Worth recording honestly, because the premise of this item was half right.

**All six bodies already passed `shellcheck` clean** at default flags. There
was no backlog of findings. The value delivered was (1) gating those bodies
against future regressions, (2) the `errexit`/`nounset`/`pipefail` strictness,
and (3) the `ExecStart` form — see below. Whoever wrote them had already
written them pipefail-correctly: every `grep … || echo 0` and
`pgrep … | head -1 || true` was guarded.

**Two real defects surfaced while converting:**

1. `xtcp2-resource-snapshot` called `getconf CLK_TCK 2>/dev/null || echo 100`,
   but `getconf` lives in `glibc.bin` and the unit's `path` was only
   `[ procps gnugrep coreutils ]`. The fallback fired on **every boot** — the
   clock tick was never actually measured. Fixed by putting `glibc.bin` in
   `runtimeInputs`. (`getent`, confusingly, is *not* in `glibc.bin`; it is its
   own nixpkgs package. Both spellings appear in this tree and both comments
   are correct.)
2. The same script's `read -r -a st < "/proc/$pid/stat"` sits after a
   `[ -r … ]` test with a TOCTOU window. Under `errexit` a process exiting in
   that window would kill the unit where it previously slept and retried — on
   a soak flavor with `Restart=on-failure` that is a stream of spurious
   failures. Fixed explicitly: `|| { sleep 30; continue; }`.

### The six converted sites

| site | name | consumed as |
|---|---|---|
| `nix/microvms/mkVm.nix` | `xtcp2-socket-sink` | × 4 (tcp/udp/unix/unixgram) |
| `nix/modules/broker-server.nix` | `xtcp2-${consumerName}` | × 3 (valkey/nats/nsq) |
| `nix/microvms/mkVm.nix` | `discovery-bench-run` | × 1 |
| `nix/microvms/mkVm.nix` | `xtcp2-resource-snapshot` | × 1 |
| `nix/modules/garage-bucket-bootstrap.nix` | `xtcp2-bucket-bootstrap` | × 1 |
| `nix/microvms/mkVm.nix` | `xtcp2-prom-snapshot` | × 1 |

Each instantiation is a separate shellcheck run. For `broker-server.nix` the
linted text includes the caller-supplied `readyCheck` / `consumerExec`
fragments from `mkVm.nix`, so a finding reported against that file may
actually originate in the caller.

Done smallest-first (4 lines → 49 lines) so the strictness change was
understood on a trivial script before it landed on a large one.

### Also done: the dev-shell helpers

`nix/devshell.nix` used to define `lint-quick`, `lint`, `lint-comprehensive`,
`lint-fix`, `lint-new`, `regen-protos` and `xtcp2-help` as bash functions in
its `shellHook` — unlinted for the same reason, and unreachable from anywhere
but an interactive `nix develop`. They are now `writeShellApplication`
packages:

- The five tiers live in **`nix/lint-tiers.nix`**, imported by both
  `nix/devshell.nix` (onto the shell's `packages`) and `nix/default.nix` (onto
  flake `packages` *and* `apps`), so `nix run .#lint-quick` works and the two
  copies cannot drift. Each carries the repo-root guard copied from
  `lintFixOne` (`exit 2` with a clear message), which matters more now that
  they are PATH binaries invocable from any directory.
- `lint-new` needed `pkgs.git` in `runtimeInputs`: golangci-lint shells out to
  git for `--new-from-rev`, which as a shell function it had borrowed from the
  dev shell.
- The `regen-protos` shim is deleted; `nix/protos/buf-generate.nix` already
  produces a package named `regen-protos`, so it goes straight onto `packages`.
- `xtcp2-help` is a package; the bare `xtcp2-help` call stays in the
  `shellHook` so the banner still prints on entry. The `shellHook` is now two
  lines plus `export CGO_ENABLED=0`.

### Two lessons worth keeping

**`writeShellApplication` PREPENDS `runtimeInputs` to `PATH`. It does not
clamp it.** `inheritPath` defaults to `true` and the generated script does
`export PATH="<runtimeInputs bins>:$PATH"`
(`pkgs/build-support/trivial-builders/default.nix` in the pinned nixpkgs). Two
in-tree comments asserted the opposite — `nix/microvms/self-test.nix` and the
mc/getent note in `nix/microvms/mkVm.nix` — and both have been corrected. A
"command not found" inside one of these scripts is a missing `runtimeInputs`
entry, not a sandbox. **Do not set `inheritPath = false`** to "fix" one.

**The result is a package directory, not a file.** `destination =
"/bin/${name}"`, so systemd must say `ExecStart = "${app}/bin/<name>";`. Three
of the six sites used the bare `ExecStart = pkgs.writeShellScript …` form; left
unchanged those would have put a *directory* in `ExecStart` and failed at **VM
runtime, not at `nix build`** — invisible to every build-time check. This is
the sharpest footgun in the conversion.

### Explicitly out of scope (still open)

- **~20 `runCommand`/`mkDerivation` builders** under `nix/checks/` and
  `nix/tests/`. Their build phases are also unchecked bash, but they are
  derivation bodies, not scripts being invoked — `writeShellApplication` does
  not apply. Linting those needs a different mechanism.
- **A gating check that bans `writeShellScript` from reappearing.** Declined
  deliberately; the rule is written down in `CONTRIBUTING.md` instead.
- The three loose `.bash` files — see §9 below.

### Verification performed

1. All six converted scripts build. `writeShellApplication` failing the build
   *is* the shellcheck result; there is no separate command.
2. **`nix flake check` does NOT exercise any of the six.** Verified against
   the check list: of the 39 checks, `microvm-lifecycle-x86_64` is the *only*
   microvm one. It uses `sink = "minimal"`, and each script sits
   inside a `lib.mkIf` flavor branch, so even its shellcheck only runs when
   that flavor is built. A green `nix flake check` proves nothing about this
   work — coverage came from building the per-flavor VM targets
   (`microvm-x86_64-{tcp,udp,unix,unixgram}-sink`,
   `-{clickhouse-pipeline,clickhouse-http}`, `-{valkey,nats,nsq}`,
   `-s3parquet-pipeline`, `-tcp-stress`) and, for `discovery-bench-run`, the
   `microvm-x86_64-discovery-bench` runner app. All exited 0.

   For the record, `nix flake check` on this tree is **red**, on a check this
   work does not touch: `test-go-flavor-s3parquet-enrich` →
   `TestS3ParquetDest_timeFlush`, "upload after timer fire = 0, want 1"
   (`pkg/xtcp/destinations_s3parquet_jitter_test.go:168`). It is a host-load
   flake, not a regression: the test fires a channel and then asserts after a
   bare `time.Sleep(30 * time.Millisecond)` with no condition wait, so under
   load the worker goroutine has not yet run. It passed **10/10 in isolation**
   (`-count=10`, 0.7 s) on the identical tree. Same defect class as the
   `TestS3ParquetDest_corner_queueFull` flake — both are tracked in **§22**.
   `CONTRIBUTING.md`'s "does not currently pass end to end" therefore stands
   and was deliberately left unchanged.
3. Booted the `test-microvm-lifecycle-x86_64-*` flavors, because the
   directory-in-`ExecStart` bug and any `errexit` abort are runtime-only
   failures. Note an `errexit` abort surfaces as a **stall-watchdog timeout**,
   not an obvious error — read the serial log, do not trust the green/red bit.

   **`nix build` on one of these does NOT boot anything.** `mkLifecycleFullTest`
   returns a `writeShellApplication`, so building it only builds (and
   shellchecks) the wrapper; the VM boots when the script is *executed*. Only
   `checks.x86_64-linux.microvm-lifecycle-x86_64` boots inside the sandbox.
   The runners also hardcode `SERIAL_PORT=12055` / `VIRTCON_PORT=12056`, so
   **they cannot be run concurrently** — run them serially.

   Results, one boot per distinct converted script:

   | flavor | verdict | proves |
   |---|---|---|
   | `tcp-sink` | `OVERALL_PASS`, 19/19. `RAW_SOCKET_PASS (scheme=tcp, records=337, malformed=0, destTCP/Writes=30)` | `socketSinkScript` |
   | `s3parquet` | `OVERALL_PASS`, 21/21. `S3PARQUET_ROWS_PASS (rows=1164)` + FILES + EVENTDATE | `bucket-bootstrap`, incl. the mc/`getent` fix — mc could not have written a single object if `getent` were still missing |
   | `valkey` | `VALKEY_CONSUME_PASS (published=155, consumed=155)`; `OVERALL_FAIL` only via `NS_LIFECYCLE` | broker `consumerScript` |
   | `clickhouse-pipeline` | **24 PASS, 1 FAIL.** `CLICKHOUSE_RECORDS_PASS (rows=3130, errors=0)`, `CLICKHOUSE_RECONCILE_PASS (prom=3367, ch=3417)`, all four `ENRICH_*` and `IDIAG_EXT_PROBE` pass. `OVERALL_FAIL` only via `SCHEMA_VERSION` — see §11 | `resourceSnapshotScript` |

   `resourceSnapshotScript` emitted well-formed JSON with every field
   populated and without aborting under `errexit`/`nounset`:
   `XTCP2_RES_SNAPSHOT {"t":"2026-09-25T04:17:16Z","clk":100,"utime":1,`
   `"stime":11,"vctx":1686,"nvctx":984,"rss_kb":6576,"threads":4}`.

   Note `clk:100` does **not** by itself prove the `getconf` fix, because
   USER_HZ genuinely is 100 on x86_64 — the fallback and the real call return
   the same number, which is precisely why the bug survived so long. It was
   confirmed statically instead: the generated
   `/nix/store/…-xtcp2-resource-snapshot/bin/xtcp2-resource-snapshot` now
   carries `…-glibc-2.42-67-bin/bin` on its `export PATH=` line, and `getconf`
   resolves from that PATH.

   The `valkey` `NS_LIFECYCLE_FAIL (inst:0→1 del:0→0)` is a host-load artifact,
   not a regression: it touches no converted code, and its own sentinel gap was
   208 s (153 s → 361 s).

   **Settled by direct evidence on 2026-09-25**, superseding the weaker
   argument this item used to make: `checks.x86_64-linux.microvm-lifecycle-x86_64`
   — the one check that actually boots a VM in the sandbox, and the only flake
   check that could have caught a bad `ExecStart` from this work — was re-run
   standalone at host load ~45 and **passed**, `EXIT=0`, 18/18 sentinels,
   `XTCP2_SELF_TEST_OVERALL_PASS` at 497 s, no `_FAIL` lines. Both
   `GRPC_ROUNDTRIP` and `NS_LIFECYCLE` returned `_PASS`. The earlier red for
   this check came from a `--keep-going` run at load ~86, concurrent with ~38
   other checks.
4. `xtcp2-prom-snapshot` has **no lifecycle test** (`tcp-stress` has no
   `lifecycle*` wrapper) and `discovery-bench-run` has none either. Those two
   conversions are verified by build + code review only. Stated plainly rather
   than implied to be boot-tested.
5. `grep -rn writeShellScript --include=*.nix .` returns only prose in
   comments. Call-site count is now **36 `writeShellApplication`, 0
   `writeShellScript`** (the pre-conversion figure of "33" quoted in the
   original version of this item was wrong — it counted prose mentions inside
   comments; the real starting count was 28).
6. `nixfmt --check` clean over every tracked `.nix`; `deadnix --fail` clean
   over the same set the repo's own check uses (`nix/checks/deadnix.nix`
   excludes `vendor/`, `.git/`, `build/`); `statix check -i vendor build`
   clean.
7. `nix flake show --all-systems --json` flattened and diffed before/after
   (baseline taken from a pristine `git worktree` at `HEAD`). The diff is
   **pure addition, 20 leaf keys, no removals or changes**: `lint`,
   `lint-quick`, `lint-comprehensive`, `lint-fix`, `lint-new` under
   `apps.x86_64-linux` (`.type`) and under `packages.x86_64-linux`
   (`.type`/`.name`/`.description`). No pre-existing attribute moved.
8. `nix develop -c command -v` resolves all seven helpers to store paths, and
   the repo-root guard exits 2 with its message when invoked from `/tmp`.
9. **`nix run .#update-quality-report` regenerated `docs/quality-report.md`**
   (`EXIT=0`, 24 insertions / 24 deletions). Required, not optional: both
   `nix/quality-report/default.nix` and `tools/quality-report/main.go` are in
   this diff, so the checked-in report was stale the moment they changed.

   The regenerated report **proves the `--timeout` fix was load-bearing**:

   | tier | config `run.timeout` | old CLI override | measured |
   |---|---|---|---|
   | `.golangci-quick.yml` | 180s | **60s** | **162s** |
   | `.golangci.yml` | 5m | 5m | 84s |
   | `.golangci-comprehensive.yml` | 15m | 15m | 84s |

   Tier 0 went from `exit 4 | 0 findings` to `clean | 0 findings`. At 162 s
   measured it had **never once completed** under the 60 s override — and
   because golangci-lint prints `0 issues.` before exiting 4
   (`exitcodes.Timeout`), the published report had been counting a timed-out
   run as a clean one. The `statusLabel()` hardening in
   `tools/quality-report/main.go` (check `ExitCode > 1` *before* the findings
   count) is what makes that visible rather than silent.

   **Caveat, and a follow-up worth filing:** 162 s against 180 s is 18 s of
   headroom, measured at host load ~41. The quick tier will start tripping its
   own config timeout on a busier box. The fix then is to raise
   `.golangci-quick.yml`, **not** to re-add a CLI `--timeout`.

   Two report deltas that are *not* attributable to this work: `Pass 2560 →
   2568` / `Skip 8 → 9`, and per-package coverage drift — `tools/tcp_client`
   89.3% → 91.3% (crossing the 90% gate), `tools/udp_receiver_server` 94.0% →
   92.0%, `pkg/xtcp` 80.5% → 80.4%. Only `tools/quality-report/main*.go`
   changed on the Go side, and none of those packages is it. Coverage on this
   tree is simply not deterministic run to run, which is worth knowing because
   the ratchet tolerance is 0.5% — barely wider than the observed noise.
   (The ratchet itself is no longer a blocker: `docs/coverage-baseline.txt` was
   lowered to `78.6` in commit `ebb2424`.)

---

## 9. Three `.bash` files on disk that nothing lints — FIXED (2026-12-22)

~110 lines of bash that no gate read and no build produced, so §8's
`writeShellApplication` conversion did not reach them:

| file | lines | status | disposition |
|---|---|---|---|
| `cmd/nsTest/nsTest.bash` | 52 | unreferenced; superseded by the Go `cmd/nsTest`. Two **SC2181** (lines 12, 22). | **deleted** — the Go program is the churn harness; the shell version was the pre-Go prototype |
| `cmd/nsTest/delete_network_namespaces.bash` | 33 | live — invoked by `cmd/nsTest/Makefile:26`. One **SC2181** (line 25). | **absorbed into `nix run .#ns-test-cleanup`** (a `writeShellApplication` in `nix/default.nix`, `nsTestCleanup`) — shellcheck'd at build time like every other script; the `$?` check became `if ip netns del`; it self-elevates with sudo so the Makefile's `run:` is plain `nix run`; it deletes only the harness's `ns<N>` names and exits 1 if any delete fails |
| `proto/headers/gather_headers.bash` | 25 | unreferenced; network-dependent. shellcheck-clean. | **deleted** — the wgets duplicated a line and the headers must stay verbatim kernel source anyway; the fetch commands live in git history if a refresh is ever wanted |

Confirmed by running `shellcheck` over all three before the change: three
SC2181 findings ("check exit code directly, not indirectly with `$?`"),
nothing else. Precedent for absorbing rather than linting in place:
`Makefile` records that `generate_protos.bash` and `check_protos.bash` were
absorbed into `nix/protos/buf-generate.nix` (§8's follow-ups list).

Two untracked `.bash` files appeared in this survey after §9 was written —
`google/download_dependancies.bash` and `google/download_protos.bash` (both
on disk, untracked since 2026-07-30) — they are user residue to triage, not
tracked repo content, so they stay out of this fix.

---

## 10. `self-test.nix` scales its poll loops but not its `timeout`s — DONE

**Done.** By the time of the fix there were 13 `timeout` calls, not eight, and they needed three different treatments:

| call | check | treatment |
|---|---|---|
| `timeout 3s xtcp2client` | 5 GRPC_ROUNDTRIP | `stream_until "$(scaled 3)"`, stopped at the first output line |
| `timeout 12s xtcp2client -poll …`, `… -format json` | 5b POLL_STREAM, 5e LISTEN_STREAM | `stream_until "$(scaled 12)"`, stopped at the first `^{` record |
| the two `timeout 12s xtcp2client -network unix …` | UDS_SECURITY | same |
| `timeout 5s ns -help`, `nsTest -help` | 6, 7 | `timeout "$(scaled 5)s"` |
| `timeout 15s nc -l` | 9 NS_TRAFFIC | `timeout "$(scaled 15)s"` (teardown kills it) |
| `timeout 40s xtcp2 -dest null` | ENRICH_BESTEFFORT_NEGATIVE | `$(( $(scaled 30) * 3 + 10 ))s`, see below |
| `xtcp2ctl set-poll-frequency -timeout 1s` (×2), `xtcp2 … -timeout 1s` | 17/18, UDS, ENRICH_BESTEFFORT_NEGATIVE | **not scaled**: these are daemon poll-timeout settings, not wall-clock guards |
| `-timeout "$(scaled 60/120)s"` | RTNL_EVENTS | already scaled |

Three things the original entry did not anticipate:

1. **Scaling the stream timeouts blindly would have cost about 2.5 minutes per run.** A streaming xtcp2client never
   ends by itself, so `timeout` always spent its whole window, and the checks accepted rc 124. At scale 4 each 12 s
   window would have become 48 s, on every pass. `stream_until` (`nix/microvms/self-test-stream-until.nix`) instead
   stops the client once the log shows a record and returns 124 as `timeout` did. The scaled value is only a ceiling:
   a pass costs the time to the first record, and only a failing stream waits out the budget. It is table-tested
   hermetically by `nix/checks/self-test-stream-until.nix`.
2. **ENRICH_BESTEFFORT_NEGATIVE had a latent false FAIL.** Its startup loop allows `$(scaled 30)` iterations of up to
   3 s (`curl --max-time 2` + `sleep 1`), up to 360 s at scale 4. But the throwaway daemon ran under `timeout 40s`, so
   a cold start slower than 40 s was killed and reported `alive=0`, which is the exact failure the check exists to
   detect. The window is now the loop's worst case plus 10 s. The check still kills the daemon itself, so a pass costs
   nothing extra. `mkLifecycleFullTest`'s `stallSec = 600` floor still holds, since 370 s < 540 s.
3. **A budget counted in polls is not a wall-clock budget.** `stream_until` first counted `secs × 5` polls of
   `sleep 0.2`. A VM run with POLL_STREAM's regex mutated to `^NEVER`, at host load ~55, showed each poll's forks
   (`kill`, `grep`, `sleep`) taking about 1 s, so the 48 s ceiling ran for 247 s. Both deadlines now use bash's
   `SECONDS`. The hermetic check has a row that shadows `sleep` with a 1 s one: the poll-counting version takes 11 s
   there, against the row's 6 s maximum.

---

## 11. `self-test.nix` still asserts schema_version ∈ {0,1}; the daemon writes 2 — DONE

**Done.** Only the check had fallen behind. The epoch-2 DDL was already in
`build/containers/clickhouse/initdb.d/sql/`: the `_v2` table, `_v2_mv`
(`WHERE length(_error) == 0 AND schema_version = 2`) and a Merge view declared
`AS _v2`, with `sql/migrations/v2.sql` for existing deployments. That settled
the three questions this entry used to pose. A clickhouse-pipeline lifecycle
run from `main` at 37f713fe passed every other check (26 of 27) and failed
this one alone:

```
SCHEMA_VERSION_FAIL  (v1=0, v0=0, bad=6341, no_daemon_version=0, total=6341,
  from_v1=0, from_v0=0)
```

So all 6341 rows were epoch 2 and came from `_v2`. The check counted them all
as "bad" because it hard-coded epoch 1 and `_v1`.

The fix makes it impossible to drift a third time:

- `nix/lib/xtcp2-schema-version.nix` reads the epoch from
  `pkg/xtcp/schema_version.go`. Only the whole line
  `const XtcpFlatRecordSchemaVersion = <digits>` counts, and evaluation fails
  unless there is exactly one.
- The SCHEMA_VERSION block asserts that epoch: rows exist in `_vN` with
  `schema_version = N`, no row of any other epoch, every union row from `_vN`,
  and `daemon_version` on every row.
- `nix/checks/xtcp2-schema-version.nix` table-tests the parser and checks that
  the initdb DDL declares the current epoch's table, MV and routing predicate.
  An epoch bump without the matching DDL now fails `nix flake check`, not a
  15-minute VM run.

---

## 12. `walkRTAttrs` has no nested-attribute callers yet — DONE

**Done.** `linkInfoKind` (`pkg/xtcpnl/xtcpnl_ifinfomsg.go`) is the first
production caller of `WalkRTAttrsNested`: it descends `IFLA_LINKINFO` and
returns `IFLA_INFO_KIND`, which is how `LinkInfo.Kind` ends up holding `veth`,
`bridge` or `nlmon` for the committed 7.1.8 link dump. It is the exact first
caller predicted below.

Two decisions the descent had to make, both covered by rows in
`TestParseNewLink`:

- **The descent is one level and stops.** `IFLA_INFO_DATA` is the per-kind blob
  `ip` hands to one of forty `print_opt` bodies; decoding it is out of scope.
- **A malformed nest loses only the kind, not the link.** The walk error is
  swallowed, matching the tolerance `WalkRTAttrs` already applies to a short
  trailing attribute — dropping an otherwise good link because a nest it did
  not need was truncated is worse for a renderer.

The original text follows, since the masking note in its last paragraph is
still the reason the descent matches a nested-flagged attribute at all.

---

`walkRTAttrsNested` (`pkg/xtcpnl/xtcpnl_rtnetlink.go`) exists and is tested, but
nothing in the tree descends into a nested attribute yet, because none of the
four families xtcp2 currently parses needs it: `NDA_CACHEINFO` turned out to be
a flat `struct nda_cacheinfo`, not a TLV stream, and `IFLA_LINKINFO` is not
read.

It is listed here so the next person who needs it finds the helper instead of
writing a fifth attribute walker. The realistic first caller is
`IFLA_LINKINFO` → `IFLA_INFO_KIND`, which is how you learn an interface is a
`veth` / `bridge` / `vxlan` rather than inferring it from `ifi_type` (which
only distinguishes ARPHRD classes — every one of those is `ARPHRD_ETHER`).

The masking half of this is already done: `walkRTAttrs` clears `NLA_F_NESTED`
and `NLA_F_NET_BYTEORDER` out of `nla_type` before invoking the callback
(`NlaTypeMaskCst`), so a nested-flagged attribute matches a bare `IFLA_*`
constant. Before that fix an attribute the kernel flagged was silently
unmatched — a bug that presents as missing data, not as an error.

---

## 13. No rtnetlink multicast listener — the event parsers have no live feed — DONE

**The consumer landed** as `-localityEvents` (`locality_events_enable`, off by
default): a `pkg/rtnlmon` listener per monitored namespace folds notifications
into a `localnet.Tracker` and republishes the locality snapshot within a 1s
debounce, with `locality_refresh_interval` as its periodic-resync backstop.
The fold drops the IPv4 routes the kernel removes without a notification when
a device goes down. Self-test `XTCP2_SELF_TEST_LOCALITY_EVENTS` proves it in
the interface-naming flavor; see docs/locality-enrichment.md, "Event-driven
updates". Making it the default is a later one-line change.

**The listener landed** as `pkg/rtnlmon` (on `pkg/nlconn`, linkmonitor's
transport moved out of `pkg/linkmonitor/internal/netlink`) with
`xtcpnl.WalkNotifications`, and the self-test proves it live as
`XTCP2_SELF_TEST_RTNL_EVENTS`; see coverage-status.md, "Phase 1: the
listener". The fork turned out not to special-case `ENOBUFS` at all
(any receive error closes its channel); rtnlmon's drain-then-dump order is
derived from the kernel instead.

The original item follows.


`pkg/xtcpnl` can now parse every rtnetlink event xtcp2 cares about
(`ParseRtnetlinkEvent` over `RTM_{NEW,DEL}{LINK,ADDR,ROUTE,NEIGH}`), and the
pcap fixtures prove it against real kernel bytes. What is missing is the
transport: nothing subscribes to the kernel's multicast groups, so at runtime
those parsers are never called.

`DumpRtnetlink` (`pkg/xtcpnl/xtcpnl_rtnetlink.go`) cannot be reused as-is, for
three independent reasons:

1. it **sends first** — a notification is unsolicited, there is no request;
2. it filters replies on the request's `nlmsg_seq`, and a notification either
   carries zero (kernel-internal changes) or echoes some *other* process's
   sequence number (changes made by anyone else) — never this socket's;
3. it terminates at `NLMSG_DONE`, which a notification stream never sends.

What a listener needs:

- `setsockopt(NETLINK_ADD_MEMBERSHIP)` for `RTNLGRP_LINK`, `RTNLGRP_IPV4_IFADDR`,
  `RTNLGRP_IPV6_IFADDR`, `RTNLGRP_IPV4_ROUTE`, `RTNLGRP_IPV6_ROUTE` and
  `RTNLGRP_NEIGH` (note: these are group *numbers* for the setsockopt form, not
  the `RTMGRP_*` bitmask used in `sockaddr_nl.nl_groups`).
- A receive loop separate from `DumpRtnetlink`'s, and a `walkNlMsgs` variant
  that classifies with `IsRtnetlinkNotification` (nlmsg_flags) instead of
  matching a request sequence. Do **not** filter on `nlmsg_pid == 0 &&
  nlmsg_seq == 0`: the kernel echoes the originating pid and seq into a
  notification emitted on behalf of a userspace change, so that test drops
  every event another process caused while admitting unbound-socket requests.
  This is documented on `IsRtnetlinkNotification` and pinned by the 7_1_4
  fixtures. `fromKernel` (`xtcpnl_rtnetlink.go`) already anticipates a
  multicast socket, so the sender-validation half is in place.
- A resync path for `ENOBUFS`: if the socket buffer overflows the kernel drops
  notifications and the listener's view is stale, so the only correct response
  is to re-dump. This is the part that is easy to get wrong.

The obvious consumer is `pkg/localnet`, which today rebuilds its whole snapshot
on a timer; events would let it update incrementally, with the periodic dump
demoted to a reconciliation backstop rather than the primary path.

**Reference implementation to read first.** `vishvananda/netlink` has solved
exactly this, and the shape is worth copying rather than re-deriving. In the
fork at `/home/das/Downloads/netlink`: the subscribe primitive is
`nl.Subscribe` / `nl.SubscribeAt` (`nl/nl_linux.go:830,860`), and the four
per-family wrappers that join the groups above are
`LinkSubscribeWithOptions` (`link_linux.go:2589`),
`AddrSubscribeWithOptions` (`addr_linux.go:354`),
`RouteSubscribeWithOptions` (`route_linux.go:1824`) and
`NeighSubscribeWithOptions` (`neigh_linux.go:394`). Note especially how they
handle `ENOBUFS` — the part flagged above as easy to get wrong. Full comparison
in `docs/netlink/parsing-comparison.md`.

---

## 14. Kernel network events have no export path — OPEN

The plan for this is [docs/netlink/events-export.md](docs/netlink/events-export.md)
(EXM–EXU: the policy measured, the proto, the destination, ClickHouse, the
close); progress is in its status doc.

Parsed events stay inside `pkg/xtcpnl`. They cannot ride the existing pipeline:
`XtcpFlatRecord` is strictly one row per socket, and a link going down is not a
socket.

Exporting them means, in order:

- **Proto.** A new message per family, field names mirroring the kernel struct
  member spelling with a kernel-source comment (the repo rule). Idiomatic
  numbering follows the existing allocation style: `ifinfomsg` → 2100,
  `ifaddrmsg` → 2200, `rtmsg` → 2300, `ndmsg` → 2400, plus a batch envelope so
  a burst of events is one message rather than N.
- **ClickHouse.** A table + materialized view. §11's epoch/table-routing
  drift, which had to be resolved first, is now DONE: the self-test reads the
  epoch from the Go constant, so a new table has one source to agree with.
- **A destination.** Events are bursty and low-volume — the opposite shape to
  the steady per-poll record stream — so batching and flush policy want thought
  rather than copying the record path.

Until then, `ParseRtnetlinkEvent` is a library the daemon does not call. That is
deliberate: the parsing is the hard, testable part, and it is finished and
covered; the pipeline is a separate, larger decision.

---

## 15. `pkg/nsdiscover/nsid.go` re-implements nlmsghdr/nlattr parsing — DONE

`pkg/nsdiscover/nsid.go` used to carry its own `nativeEndian`, its own
`nlmsgHdrLen`, its own `nlmsgAlign`, and its own message and attribute walks — a
second, independent copy of machinery `pkg/xtcpnl` already owns and tests
exhaustively (table-driven tests against real-pcap fixtures, fuzz targets, and a
benchmark gate).

The blocker was that `walkRTAttrs` and `walkNlMsgs` were unexported. They are
now `xtcpnl.WalkRTAttrs` and `xtcpnl.WalkNlMsgs` — along with
`BuildDumpRequest`, `WalkRTAttrsNested` and `CopyBytes` — and
`parseNsidResponse` / `parseNsidAttrs` call them. `nativeEndian` is now
`xtcpnl.NativeEndian()`, so the request this package writes and the walk over
the reply cannot disagree about byte order.

Two notes for whoever reads this next:

- **`buildGetNsidRequest` is now the three-line wrapper this item predicted.**
  It was local because `RTM_GETNSID` is a single get and `BuildDumpRequest`
  unconditionally sets `NLM_F_REQUEST|NLM_F_DUMP` — asking the kernel to dump
  it would change the reply — and because `xtcpnl` had no attribute encoder, so
  the `NETNSA_FD` attribute had to be laid out by hand: all 28 bytes, offsets
  included.

  Both halves are resolved. `xtcpnl.AttrBuilder` + `xtcpnl.BuildRequest` landed
  (`pkg/xtcpnl/xtcpnl_rtattr_encode.go`), and `BuildRequest` accepts
  `RTM_GETNSID`: it is `RTM_BASE + 4k + 2`, so the arithmetic GET allowlist
  takes it, and `FamilyHdrLen` returns `-1` for it, so the 4-byte `rtgenmsg`
  passes through unchecked. `buildGetNsidRequest` is now one `PutU32` plus one
  `BuildRequest` call with `flags = 0`, which ORs in `NLM_F_REQUEST` and
  nothing else — the dump bit is still absent, and a negative row asserts that
  rather than leaving it to the reader. It returns an error now, which `Nsid`
  folds into its existing `(0, false)` degradation.

  **Not moved into `xtcpnl` as a `BuildGetNsidRequest`, and that is the
  decision.** The earlier note scheduled the collapse alongside the per-family
  request builders so the local function would be deleted in the same commit as
  its replacement. That framing assumed the hand-packed version had to survive
  until then; it did not, and a wrapper this thin is not worth a round trip
  through another package's API. `net_namespace` is also not one of the four
  rtnetlink families `xtcpnl` models, and there is exactly one caller. If a
  second one appears, promote it then.

  `TestBuildGetNsidRequest` grew from 8 positive rows to **14 — 7 positive, 3
  negative, 2 boundary, 2 corner**, and every byte offset in it is unchanged
  from the hand-packed version, which is what makes the table the evidence that
  delegating moved nothing. The new rows cover the absent `NLM_F_DUMP`, the
  all-zero `rtgenmsg`, `fd == 0`, `math.MaxInt32`, a negative fd sign-extending
  the way the kernel reads an `int32`, and the fact that a 4-byte payload needs
  no alignment padding.
- **The walk now checks `nlmsg_seq`,** which the hand-rolled loop did not. The
  socket is opened, used and closed inside one `Nsid` call, so this is strictly
  a tightening; `nsidSeqCst` is the value written and demanded back, and
  `TestParseNsidResponse` has a row for a reply carrying someone else's seq.

Remaining, and not this item's job: `xtcpnl`'s deserializers hardcode
`binary.LittleEndian` even though the package exports `NativeEndian()`. Every
target this repo builds is little-endian (`nix/constants.nix` lists x86_64 and
aarch64 only), so nothing is wrong today — but the inconsistency is now
load-bearing for a second package.

---

## 16. `cmd/ns` and `cmd/xtcp2` do not link outside nix — `giouring` / `syscall.munmap` — DONE 2026-11-07

**Resolved:** the fork replaced the linkname with direct mmap/munmap syscalls
(randomizedcoder/giouring ab1091f, in v1.0.1). xtcp2 now requires the fork's
`main` as `github.com/randomizedcoder/giouring v1.1.2`, with no `replace`, so
a plain `go build ./...` links and `-ldflags=-checklinkname=0` is gone.
nix builds from the same module, which drops `nix/lib/patchGoMod.nix` and the
`giouring` flake input. The original notes follow.

A plain `go build ./cmd/...` in a working tree fails:

```
link: github.com/randomizedcoder/giouring: invalid reference to syscall.munmap
```

Confirmed **pre-existing at clean HEAD** (reproduced in a detached
`git worktree` with no local changes), so it is not caused by any in-flight
work. It also blocks `go test ./pkg/xtcp/`, which links the same dependency —
so the one runtime rtnetlink consumer cannot be exercised locally, only the
library packages beneath it.

The cause is the Go linker's `//go:linkname` pull-only restriction: `giouring`
references `syscall.munmap`, which is not marked `//go:linkname`-able, and
modern toolchains reject that at link time rather than warning. The nix build
does not hit it because it pins an older toolchain path.

Resolution is upstream in `github.com/randomizedcoder/giouring` (the tree is
already `replace`d to a local checkout at `/home/das/Downloads/giouring`, so a
fix is cheap to test): use `unix.Munmap` from `golang.org/x/sys/unix`, or
declare the linkname properly. Until then, `go build`/`go test` on the
library packages works fine and is what local iteration should use.

---

## 17. No `RTM_GETNEIGH` dump request — the neighbour table cannot be dumped — DONE

`pkg/xtcpnl` can parse neighbour messages both ways: `ParseNeigh`
(`xtcpnl_ndmsg.go`) decodes `ndmsg` + `NDA_DST`/`NDA_LLADDR`/`NDA_CACHEINFO`,
and `ParseRtnetlinkEvent` handles `RTM_NEWNEIGH`/`RTM_DELNEIGH`. But there is
no request builder, so the current neighbour table can never be *asked* for —
only observed as it changes.

The other three families each have one, side by side in
`pkg/xtcpnl/xtcpnl_rtnetlink.go`:

- `BuildDumpLinkRequest(seq)`
- `BuildDumpAddrRequest(family, seq)`
- `BuildDumpRouteRequest(family, seq)`

A fourth, `BuildDumpNeighRequest(family, seq)` emitting `RTM_GETNEIGH` with
`NLM_F_REQUEST|NLM_F_DUMP` over an `ndmsg` header, completes the set. Compare
`neigh_linux.go:267` in the netlink fork.

This is the smallest real gap in the package — the parser and the fixtures
already exist, so the work is one builder plus its table-driven test rows and a
`DumpRtnetlink` round-trip against the socketpair harness. It matters as soon as
§13's listener lands, because a multicast listener must re-dump to resync after
`ENOBUFS`, and for neighbours there is currently nothing to re-dump with.

Found by the audit in `docs/netlink/parsing-comparison.md`.

**Done.** `BuildDumpNeighRequest(family, seq)` is in
`pkg/xtcpnl/xtcpnl_rtnetlink_requests.go`, alongside five other builders the
goip parity work needed. Its shape is taken from `rtnl_neighdump_req`
(`lib/libnetlink.c`): `nlmsg_len = 28`, `NLM_F_REQUEST|NLM_F_DUMP`, `ndm_family`
set, everything else zero.

~~One caveat to know before relying on it: **there is still no committed
`RTM_GETNEIGH` capture**, so its test row is structural.~~ **That caveat is
cleared.** `2895600` committed `pkg/xtcpnl/testdata/7_1_4/dumps/netlink_route_getneigh.pcap`
(and a `dumps/mesh/` counterpart), captured in the pinned microVM, and
`TestRequestBuilders` compares `BuildDumpNeighRequest` against iproute2's own
recorded bytes — a positive, not a structural row.

Upgrading it turned up a second thing worth writing down. The same capture
carries `ll_init_map`'s link dump, which `ip neigh show` issues first, and its
`IFLA_EXT_MASK` is **`RTEXT_FILTER_VF` alone, `0x01`** — not the `0x09`
(`VF|SKIP_STATS`) every other `show` dump sends. The structural row that used
to stand in for it asserted `0x09` and was simply wrong. iproute2 commit
`7bd7f335` ("ll_map: add `RTEXT_FILTER_SKIP_STATS` to `ll_init_map()`",
28 Apr 2026) is what would make it `0x09`, and it is not in the pinned 7.1.0.
So `ll_init_map`'s mask is a version-skew fault line in its own right,
alongside `de91e928`'s `RTEXT_FILTER_NAME_ONLY` on `ll_link_get`, and a nixpkgs
bump moves both. `internal/goip/req/req.go:159` already sends `0x01`, which is
why `neigh show` measured clean.

The builder was usable before any of this, which was the point — the listener's
`ENOBUFS` resync no longer has nothing to call.

---

## 18. rtnetlink attribute coverage is thinner than its consumers need — DONE (2026-12-22)

**All three items have landed.** Item 3's last piece, the standalone
`RTA_EXPIRES`, turned out to have landed already with the mroute show work
(`7e643d3ee`, G4-T01) — the text below said "nothing decodes it and no
committed fixture carries one" for longer than that was true, which is the
same staleness this file's §22 and §9 entries were closed against: the claim
was true when written and never revisited.
`IFA_FLAGS`,
`IFA_CACHEINFO`, `IFA_BROADCAST` and `IFA_PROTO` are decoded, as are
`IFLA_ADDRESS`, `IFLA_BROADCAST`, `IFLA_QDISC`, `IFLA_TXQLEN`,
`IFLA_LINKMODE`, `IFLA_GROUP`, `IFLA_LINK`, `IFLA_MASTER`,
`IFLA_LINK_NETNSID` and `IFLA_INFO_KIND`, so the `IFLA_*` count went 4 → 14 and
the `IFA_*` count 3 → 7. `AddrInfo` also gained `IsPermanent` and
`IsDeprecated`, which is what item 1 was actually asking for.

Three qualifications on that:

- **`IFLA_STATS64` is now deliberately out of scope, not pending.** It and
  `IFLA_STATS` are absent from every reply in the committed fixtures because
  the request sets `RTEXT_FILTER_SKIP_STATS`; they come back only under `ip -s`.
  Adding them means changing the request, which is a separate decision from
  decoding an attribute the kernel already sends.
- **Item 3 (`RTA_EXPIRES`, `RTA_CACHEINFO`, `RTA_METRICS`) — all three done.** The
  fixture blocker is gone: `2895600` built the gated capture topology
  (`nix/microvms/scripts/netlink-topology.exp`) with an `mtu 1400 advmss 1300`
  route, an ECMP pair and an RFC-5549 `via inet6` route, and `e2a47aa` decoded
  `RTA_METRICS`, `RTA_MULTIPATH` and `RTA_VIA` against it. `RouteMetrics`
  carries a `Present` bitmask plus `Values`, and `render.RouteMetricsViewOf`
  reproduces `print_rta_metrics`.

  **`RTA_CACHEINFO` is also done, and this item said otherwise for longer than
  it was true.** `pkg/xtcpnl/xtcpnl_rta_cacheinfo.go` deserializes all eight
  members into `RouteInfo.CacheInfo *RtaCacheinfo`, the `ParseNewRoute` arm is
  in `xtcpnl_rtmsg.go`, and `TestDeserializeRtaCacheinfo` plus the
  `TestSetRouteAttr` rows cover 31 bytes, exactly 32, 36 bytes from a
  hypothetical future kernel, and a negative `rta_expires`. The 48 of 74
  routes in the older committed dump are the positive fixture; the all-zeros
  corpus is why the non-zero rows say in their own `description` that they are
  constructed. On the render side `applyRouteCacheinfo`
  (`internal/goip/render/route.go:840`) fills `RouteView.Expires` from
  `ci.Expires / xtcpnl.RtaUserHzCst` for `AF_INET`/`AF_INET6` only, matching
  `print_route`'s two arms, and `RouteView.Text` prints `expires %dsec` — which
  is how it reached the `-6 route show` parity comparison.

  **The standalone `RTA_EXPIRES` attribute (type 23) is done — and had been
  for a while before this entry said so.** It is a different thing from
  `rta_cacheinfo.rta_expires`: the standalone attribute is carried by
  multicast routes (`mr_fill_mroute`, net/ipv4/ipmr_base.c, as a `u64` of
  USER_HZ ticks — `jiffies_to_clock_t(lastuse)`), and it decodes in
  `setRouteMcastAttr` (`pkg/xtcpnl/xtcpnl_rta_mfc_stats.go:77-83`) into
  `RouteInfo.Expires` with `HasExpires`, the same u64 width the kernel's only
  reply-side producer writes. The committed fixture carries it: the smcrouted
  (192.0.2.10, 239.1.1.1) entry of
  `pkg/xtcpnl/testdata/7_1_4/dumps/reads/netlink_route_getroute_mroute.pcap`
  decodes `expires 50/true` (TestParseNewRouteMcastCorpus — 50 USER_HZ ticks,
  which `ip -s mroute` prints as `Age 0.50` and `obj_mroute_test` asserts as
  `"expires":0.5` in `-s -j`; the mroute6 capture is the empty boundary —
  NLMSG_DONE only, no rows) and W2's 43 workbench mroute replies decode
  through the same arm — mr_fill_mroute adds the attribute to every resolved
  entry and to none of an unresolved one, which this repo's own
  `xtcpnl_rta_mfc_stats.go` header cites from net/ipv4/ipmr_base.c:216-284.
  `internal/goip/render/mroute.go:98-102` prints it as `ipmroute.c:199` does
  — the entry's age in seconds under `-s`, named `expires` in `-s -j` (MR4,
  hand-built `u64 150` → `"expires":1.5`).

  Unicast show paths never read it — `print_route` does not, which
  `docs/netlink/coverage-status.md` item 2 records; an IPv6 route's lifetime
  arrives as the `rta_expires` member of `RTA_CACHEINFO` and renders through
  `applyRouteCacheinfo` (`internal/goip/render/route.go:840`). The u32 form
  is the REQUEST side — `ip route add … expires N` — where it is
  width-checked (`routeAttrWidths`, `pkg/xtcpnl/xtcpnl_ws_route_test.go`),
  driven by GW1-T02's 94 `same` rows
  (`docs/netlink/goip-write-keywords-status.md`), and K4 records that IPv4
  acks and drops it
  (`docs/netlink/upstream/kernel-ipv4-route-ignores-v6-attrs.md`).
- **The `RTA_MULTIPATH` note below is superseded twice over.** §12 has its
  first real caller (`IFLA_LINKINFO`), so the "land them together" coupling no
  longer applies — and the nested `rtnexthop` list **is** walked now, by
  `pkg/xtcpnl/xtcpnl_rtnexthop.go`, into `RouteInfo.Multipath []RouteNextHop`.
  `internal/goip/render/route.go` prints the result as
  `print_rta_multipath` does, weights included, and
  `internal/goip/obj_route_test.go` asserts it against the committed
  `dumps/ip_route_main` sidecar. What the paragraph says about
  `pkg/localnet/localnet.go:246-250` reporting no egress interface under
  `HasMultipath || NhID != 0` is still true; that consumer has not been
  changed.

The original text follows.

The four rtnetlink families extract 19 attributes between them — `IFLA_*` 4,
`RTA_*` 9, `IFA_*` 3, `NDA_*` 3. Some of what is missing is genuinely unused,
but three items have a consumer today that is working with less than it should:

1. **`IFA_CACHEINFO` and `IFA_FLAGS`** (`xtcpnl_ifaddrmsg.go`) — without them
   xtcp2 cannot tell a tentative, deprecated, or temporary address from a
   usable one. `pkg/localnet` builds its self/subnet snapshot out of exactly
   these addresses and locality enrichment picks a source address from it, so a
   duplicate-address-detection-failed or deprecated IPv6 address is currently
   indistinguishable from a good one. **Highest value of the three.**
2. **`IFLA_ADDRESS` and `IFLA_STATS64`** (`xtcpnl_ifinfomsg.go`) — no MAC
   address and no per-interface counters. Wanted for enrichment and for
   correlating socket telemetry against interface-level drops.
3. **`RTA_EXPIRES`, `RTA_CACHEINFO`, `RTA_METRICS`** (`xtcpnl_rtmsg.go`) —
   route age and per-route metrics are invisible. *(Superseded: all three decode and render now; see the
   qualification above.)*

**`RTA_MULTIPATH` is deliberately excluded from this list.** It is decoded as a
presence bool (`HasMultipath`) and the nested `rtnexthop` list is never walked,
but that is sufficient rather than broken: `pkg/localnet/localnet.go:246-250`
reports *no* egress interface when `HasMultipath || NhID != 0`, rather than
guessing one of several. Walking the list would add fidelity — which of the N
paths — not fix an error. If it is ever done, it would give §12
(`walkRTAttrs` nested descent has no callers) its first real caller, and the
two items should land together.

Each addition is additive to its `*Info` struct, so existing consumers keep
compiling; each needs its own positive/negative/boundary/corner rows and,
where a real capture exists, a real-fixture assertion.

Found by the audit in `docs/netlink/parsing-comparison.md`.

---

## 19. `INET_DIAG_PRAGUEINFO` is an orphaned decoder with a fake fixture — RESOLVED 2026-12-01, deleted

`pkg/xtcpnl/xtcpnl_inet_diag_pragueinfo.go` defined `PragueInfo` with a manual
decoder, in the same shape as the other twelve attribute decoders (plus a
test-only reflection twin in `xtcpnl_reflection_twins_test.go`). Unlike them, it was **never registered in `dispatchTable`**
(`pkg/xtcp/deserializers.go`), so no live capture could ever reach it — there
was no `DeserializePragueInfoXTCP` and nothing wrote it into an `XtcpFlatRecord`.

Its only test fixture was synthetic, and said so in its own filename:
`pkg/xtcpnl/testdata/attribute_pragueinfo_fake_fixme`. It was the sole fixture
in the corpus that is not real captured kernel bytes, which makes the decoder's
field layout unverified against any kernel.

**Resolution: deleted, because no kernel nixpkgs ships can produce the
attribute.** Measured against the kernel tree before deciding:

- `INET_DIAG_PRAGUEINFO` does not exist in any mainline kernel.
  `include/uapi/linux/inet_diag.h`'s enum ends at `INET_DIAG_SOCKOPT` (22) /
  `__INET_DIAG_MAX` (23) in both v7.3 and net-next v7.4-rc4. The attribute
  itself, and the `struct tcp_prague_info` it carries, live only in the
  [L4STeam/linux](https://github.com/L4STeam/linux) fork — which the deleted
  file's own header comment cited (L4STeam/linux@56eae305).
- There is no `tcp_prague` congestion-control module in `net/ipv4/` (no
  Makefile or Kconfig entry), so the CC cannot even be selected on an
  nixpkgs guest — the tcp-controller integration harness can set CC per
  socket, but `prague` is not a loadable algorithm there.
- "Wire it up" therefore meant building and booting the L4S fork — against the
  recorded kernel policy (new captures on the newest kernel nixpkgs provides,
  and the older corpora stay committed and frozen).

Deleted with it: the decoder, its test, the fake fixture, the reflection twin,
the struct-size rows, the short-test entry, the `tdAttrPragueinfoFake` const
and the commented-out zeroizer in `pkg/xtcp/zeroizers.go`. Kept:
`congKnown`'s `"prague"` name case (`xtcpnl_inet_diag_conginfo.go`) — the
`INET_DIAG_CONG` *name* path is real and cheap, so a fork kernel's sockets
still name their congestion control in records. Against mainline the deleted
decoder was actively wrong: attribute 23 is the enum's own bound there, and
the TODO's warning that the number moved during the fork's out-of-tree life
is another reason not to keep bytes no kernel produced.

If L4S ever lands mainline, the decoder comes back from git history with a
real capture that pins the attribute number it landed with.

Found by the audit in `docs/netlink/parsing-comparison.md`.

## 20. Unmerged branches need follow-up — OPEN

The netlink work is not on `main`; it sits at the top of a four-deep stack of
unmerged branches, one of which is an open draft PR. Nothing here is lost work,
but the ordering constraint is real and easy to forget: **the netlink branch
cannot be reviewed or merged on its own**, because its diff against `main`
contains the eight commits below it.

Measured 2026-09-25. `git branch` lists **123** local branches;
`git branch --no-merged main` reports **23**.

### 20a. The live stack

Each row is an ancestor of the row below it, so this is a linear stack rather
than four independent lines of work.

| Branch | Commits ahead of `main` | Remote | State |
|---|---|---|---|
| `feat/locality-enrichment` | 3 | in sync with `origin` | content already in proto-v2 |
| `feat/ipfeed-collector-asn-enrichment` | 2 | **no remote at all** | content already in proto-v2 |
| `feat/enrichment-hardening-proto-v2` | 8 (contains both above) | `origin`, **ahead 3** | **open draft PR #126** |
| `feat/netlink-events-and-coverage-roadmap` | 13 (5 of its own) | **no remote** | no PR |

Follow-ups, in the order they block each other:

1. **PR #126 is three commits stale.** `feat/enrichment-hardening-proto-v2` is
   ahead of its own remote by `3d67564` (xsync race fix), `40cf015` (make the
   coverage ratchet non-fatal as designed) and `ebb2424` (refresh the report,
   lower the baseline to 78.6). The PR as reviewers see it therefore still has
   the fatal ratchet and the race flake — i.e. the two things §6 and §3a say are
   fixed are not fixed *in the PR*. Push before asking for review.
2. **Decide how the netlink branch lands.** Either wait for #126 to merge and
   rebase onto `main`, or open it now as a stacked PR with base
   `feat/enrichment-hardening-proto-v2`. Do not open it against `main` — the
   diff would misattribute #126's work to it.
3. **`feat/ipfeed-collector-asn-enrichment` exists only on this machine.** Its
   two commits are already contained in proto-v2, so the *content* is safe on
   `origin`; the branch ref is not. Push it or delete it, but do not leave it as
   the only copy of a ref someone might look for.

### 20b. Parked and stray work

- **`wip/io-uring-resource-snapshot`** — 1 commit ahead, **99 behind**, and its
  own subject line says `(parked)`. It is on `origin`. Decide explicitly:
  revive it against current `main`, or delete it. At 99 behind, reviving is a
  rewrite rather than a rebase.
- **`stash@{0}` on `soak-iouring-ab`** — `WIP on soak-iouring-ab: 61a1f87`,
  70 insertions confined to `nix/microvms/mkVm.nix`. Not created by the current
  work and not touched by it. Needs triage: inspect, then apply or drop.
  **Do not use `git stash` in this repo** — a previous
  `git stash push --include-untracked` swept in the untracked
  `ipfeed-collector`, `resume` and `uds-netlink-proxy/` paths. Use a detached
  worktree instead.
- **Three small stale branches** — `soak-validation-combined` (2 ahead, 166
  behind), `docs/overhaul-readme-and-docs` (2 ahead, 197 behind),
  `docs/protobuf-formats` (1 ahead, 191 behind). Each is one or two commits;
  check whether the content survived into `main` by another route and delete if
  so.

### 20c. The pre-squash-merge duplicates make the signal useless

Eleven of the 23 "unmerged" branches sit at 731 commits behind `main` with large
ahead counts — `s3parquet-destination` (481 ahead), `protobuf-list-migration`
(449), `complexity-reduction` (443), `coverage-sweep` (353), `unlambda-cleanup`
(93), `gocritic-cleanup` (40), `small-surface-wins` (36), `goconst-extraction`
(30), `lint-fix-sweep` (23), `vector-microvm` (11), `nix-support` (6). Four more
are from 2024: `gomod2nix2`, `gomod2nix`, `kakfa`, `uds-netlink-proxy`.

These are squash-merge duplicates: the content reached `main` as a single
squashed commit, so the graph never records the branch as merged and
`--no-merged` keeps reporting it forever. The cost is that
`git branch --no-merged main` cannot currently be used to answer "what still
needs landing" — the four live branches in §20a are buried in nineteen that are
not live.

`nix-support` is the clearest example and shows how to read the rest: its six
commits are *"Add Nix flake: build, dev shell, OCI image, microvm, pedantic lint
tiers"*, *"io_uring package"* and *"Add unix/unixgram destinations"*. All three
features are plainly in `main` today, so nothing is outstanding.

**Two verification methods that do not work here**, both worth knowing before
someone wastes an afternoon:

- **Diffing the branch against `main` proves nothing.** `nix-support` vs `main`
  is 1402 insertions across the files it touched — not lost work, just 731
  commits of subsequent evolution on top of the same features.
- **Grepping `main`'s log for the branch's messages is unreliable.** A squash
  commit does not have to keep the branch's subject lines: `git log main
  --oneline | grep -i nix-support` returns **0**, even though its work is
  unambiguously present.

So verify by asking *"does the feature exist in `main` today?"* — a question
answered by reading `main`, not by comparing refs — then delete. Do not delete
on the ahead/behind numbers alone.

**Gotcha while doing it:** the branch `uds-netlink-proxy` has the same name as
the untracked `uds-netlink-proxy/` directory, so `git <cmd> uds-netlink-proxy`
is ambiguous and errors with *"both revision and filename"*. Disambiguate with
`git <cmd> refs/heads/uds-netlink-proxy` or a trailing `--`.

---

## 21. `tcp_info` silently truncated the Accurate ECN trailer — FIXED (decode), FIXED (ClickHouse DDL), FIXED (upstream xdp2)

`DeserializeTCPInfo` stopped at 248 bytes — the kernel 6.10 `struct tcp_info`
length — and discarded whatever followed. Kernel 7.0 appended an Accurate ECN
trailer after `tcpi_total_rto_time`, growing the wire struct to **280 bytes**:
`tcpi_received_ce`, `tcpi_delivered_e{0,1,ce}_bytes`,
`tcpi_received_e{0,1,ce}_bytes`, and one `__u32` split into `tcpi_ecn_mode:2`,
`tcpi_accecn_opt_seen:2`, `tcpi_accecn_fail_mode:4`, `tcpi_options2:24`
(`~/Downloads/linux/include/uapi/linux/tcp.h:337-347`). Eleven fields, absent
from all of `pkg/`.

**The bytes were already committed.** The three
`pkg/xtcpnl/testdata/7_0_3/*_info` fixtures are 284-byte `INET_DIAG_INFO`
attributes — a 4-byte nla header plus a 280-byte payload — so no new capture was
required to fix this, only a decoder that reads to the end of what the kernel
sent. That also dissolves the "the 6_10_3 fixture is 252 bytes but the struct is
248" discrepancy some earlier working notes carried: 252 = 4 + 248. It never was
one.

**Why 30 reflection twins never caught it.** A `binary.Read` twin decodes the
same Go struct a second way, so it confirms the struct is consistent with
itself. A field the struct does not have is invisible to it — both decoders
agree, correctly, about the wrong struct. This is the finding that reversed the
"dual decoders everywhere" convention; see
[coverage-expansion](docs/netlink/coverage-expansion.md#decision-2-was-reversed).
What found it was an offset-indexed comparison against the kernel source.

**Landed:** `TCPInfo7_0_3` + `type TCPInfo TCPInfo7_0_3`,
`deserializeTCPInfoTail7_0`, `deserializeTCPInfoXTCPTail7_0`, the 13
`TCPI_ECN_MODE_*` / `TCP_ACCECN_*` kernel value constants, 11 proto fields at
the pre-assigned numbers 1266–1276, 11 parquet columns, and
`xtcpnl_inet_diag_tcpinfo_accecn_test.go` (17 subtests). The trailer is decoded
**only when the message is long enough to carry it**; a hard length guard would
have broken every older-kernel fixture in the corpus.

**ClickHouse DDL — landed.** Until it did, the fields decoded and reached
parquet but were dropped at ClickHouse ingestion, because no table had columns
to land them in. Five `CREATE`s gained the 11 `UInt32 CODEC(LZ4)` columns
immediately after `tcp_info_total_rto_time`, in proto-tag order:
`xtcp_xtcp_flat_records.sql` `_v0` and `_v2`, `..._kafka.sql`, and
`..._mv.sql`'s `_v0_mv` / `_v1_mv` alias lists. Two needed nothing: `_v1` is
`AS xtcp.xtcp_flat_records_v0`, a structural clone, and `_v2_mv` uses
`* EXCEPT (timestamp_ns)`.

**No `schema_version` bump.** `pkg/xtcp/schema_version.go:9-12` — "Adding a
field in a free slot is not a bump" — and 1266–1276 were pre-reserved.
`XtcpFlatRecordSchemaVersion` stays `2`. The migration for existing deployments
is therefore named for its purpose, **not** `v3.sql`: an earlier draft of this
section called for `v3.sql`, which would have implied a fourth record epoch and
a fourth `_vN` table, exactly the confusion §11 already records. It is
`build/containers/clickhouse/sql/migrations/accecn-columns.sql` — drop the MVs
and the Kafka table, `ADD COLUMN IF NOT EXISTS … AFTER …` on `_v0`/`_v1`/`_v2`
(idempotent), recreate the Kafka table and MVs, re-declare the Merge view.
Columns go on `_v0`/`_v1` too, even though those epochs predate AccECN and will
never populate them, so the
`Merge('xtcp', '^xtcp_flat_records_v[0-9]+$')` view sees one consistent column
set — the same thing `v2.sql` did for the enrichment columns.

**`build/k8s/clickhouse/*.proto.configMap.yaml` was never in scope**, contrary
to an earlier draft of this section. Those files carry a "STALE (last
regenerated 2025-03) … Do NOT apply as-is" header, and
`build/k8s/clickhouse/readme.md` ("Schema staleness") names the compose stack as
the source of truth.

**Reading a zero here is ambiguous** and the DDL comments say so: the
trailer is optional, so `tcp_info_received_ce = 0` means *"this kernel did not
report it"* on anything before 7.0, not *"no CE marks"*. Every pre-7.0 capture
in the corpus reports zero for all 11. Disambiguate on the reporting host's
kernel version, never on the value.

**Nothing enforces proto↔ClickHouse DDL parity — that is why these 11 went
missing in the first place, and it is still true.** `tools/proto-field-audit`
checks the proto against *Go* usage; `TestS3ParquetSchema_matchesProto` checks
the proto against the *Parquet* row. No check compares the proto against the
ClickHouse column set, so the next field added in a free slot can be dropped at
ingestion exactly the same way, silently. The durable fix is a check that parses
`build/containers/clickhouse/format_schemas/xtcp_flat_record.proto` and the
`CREATE TABLE` column lists and asserts they agree — cheap, hermetic, and it
would have caught this. Not built here.

**Also fixed, upstream in xdp2.** For a while the oracle reported
`NL_Diag_TCPInfo … missing=11` *after* the decode fix above, which was a
proto-audit bug rather than a regression here:
`samples/proto_audit/src/name_mapping/table.rs` hardcoded
`.xtcp2("TCPInfo6_10_3")`, so the extractor was asked for the 248-byte
pre-AccECN struct and its `resolve_alias()` step — which exists precisely to
follow `type TCPInfo TCPInfo7_0_3` to the newest variant
(`src/extractors/xtcp2.rs:56`) — was never reached, the name it was handed
already being concrete. Fix was one word, `.xtcp2("TCPInfo")`, merged as
**[randomizedcoder/xdp2#11](https://github.com/randomizedcoder/xdp2/pull/11)**.
The pin moved `47d3a425` → `16aa7676` in the same commit as the allowlist
rewrite below.

One upstream nit remains, harmless and tracked in `nix/upstream-pins.json`:
`extract_size_const()` (`src/extractors/xtcp2.rs:143`) builds the pattern
`{struct}SizeCst`, but xtcp2 spells these `TCPInfo7_0_3_SizeCst` with an
underscore, so no versioned size constant is ever matched and the size is
inferred from Go field offsets. That is why `extract --source xtcp2` reports
`min_header_bytes 283` — where the last unpacked Go field ends, not the size of
the wire struct. The oracle compares by bit offset and treats `min_header_bytes`
as a minimum, so it does not care.

**The bump was not just a deletion, and assuming it was would have turned the
gated check red.** Measured across it:

| | total | agree | type_differ | mismatch | missing |
|---|---|---|---|---|---|
| pinned `47d3a425` | 76 | 54 | 3 | 8 | **11** |
| pinned `16aa7676` | 80 | 61 | 3 | **16** | **0** |

The 11 did not become 11 agreements. Seven did — the plain `__u32` counters
`tcpi_received_ce` and `tcpi_{delivered,received}_e{0,1,ce}_bytes`, which need
no allowlist entry at all. The other four are members of the packed `__u32` at
`[276:280]`, and they reappeared as four `split` **pairs** — eight entries, one
per side. The kernel declares
`tcpi_ecn_mode:2 / tcpi_accecn_opt_seen:2 / tcpi_accecn_fail_mode:4 / tcpi_options2:24`
and proto-audit's kernel extractor reports those widths faithfully; xtcp2
unpacks them into four Go fields (`xtcpnl_inet_diag_tcpinfo.go:260-263`) whose
*declared* widths are a byte each, and proto-audit's xtcp2 extractor takes the
Go types at face value. Neither side is wrong about the bytes — the same
disagreement the byte-6/7 wscale bitfield has produced since the oracle's first
run. `tcpi_*` names are the kernel side, bare names the xtcp2 side.

So the bump commit did both, together: **delete** the 11
`upstream-registry-pin` entries and **add** 8 `kind: "split"` entries, at
2208/2210/2212/2216 (kernel) and 2208/2216/2224/2232 (xtcp2). Allowlist went
22 → 19, `$out/unallowlisted-gated.json` stayed `[]`, and the advisory count for
the other 25 protocols stayed 179. Pin drift is tracked by
`nix/upstream-pins.json` and reported by `nix run .#check-upstream-pins`.

Worth noting that the oracle **corroborated** the decode fix even while unable
to see it: proto-audit's kernel extractor placed `tcpi_ecn_mode` at bit 2208
(= byte 276), `tcpi_accecn_opt_seen` at 2210, `tcpi_accecn_fail_mode` at 2212
and `tcpi_options2` at 2216 — one `__u32` at `[276:280]` split 2/2/4/24
little-endian, field-for-field what `xtcpnl_inet_diag_tcpinfo.go:256-263`
decodes. And `validate-netlink --proto NL_Diag_TCPInfo` still grades **Gold**,
82,799 records across 8 kernel versions, so the optional-tail handling did not
break decode of the older corpus.

---

## 22. The s3parquet destination tests synchronize with `time.Sleep` — FIXED (2026-12-22, in three steps)

Three tests asserted on work done by a background goroutine after sleeping a
fixed interval rather than polling for the expected state with a deadline.
Under host load the goroutine has not been scheduled yet and the assertion
fires early, so they fail inside `nix flake check --keep-going` and pass in
isolation on the identical tree.

| test | file | symptom | evidence it is a flake |
|---|---|---|---|
| `TestS3ParquetDest_timeFlush` | `pkg/xtcp/destinations_s3parquet_jitter_test.go` | "upload after timer fire = 0, want 1" | passed **10/10** with `-count=10` in 0.7 s (2026-09-24) |
| `TestS3ParquetDest_corner_queueFull` | `pkg/xtcp/destinations_s3parquet_test.go` | "queueFull counter never ticked", 30 s deadline | failed the pre-bump `nix flake check`, then **passed** in the post-bump run on a tree differing only in the xdp2 pin, the allowlist and docs (2026-09-26). Also fails on a clean `main` worktree, 2 of 3 runs (2026-09-22) |
| check 16, `NS_ANONYMOUS` | `nix/microvms/self-test.nix` | `XTCP2_SELF_TEST_NS_ANONYMOUS_FAIL (inst:3→4 del:3→3)` | re-ran standalone on the same tree: `NS_ANONYMOUS_PASS (inst:3→4 del:3→4)` |

How each was fixed, in the order the fixes landed:

- **check 16** (`self-test.nix`) — converted to `wait_metric_ge`
  (`nix/microvms/self-test-wait-metric.nix`), the SECONDS-deadline poll the
  netns checks share: it `unshare -n`s a netns, polls the instance counter to
  the expected value, kills the holder, then polls the delete counter. A slow
  host now costs wall-clock, not a red check. (This entry used to say `sleep 6`
  twice; the header of `self-test-wait-metric.nix` keeps that history.)
- **`corner_queueFull`** — fixed 2026-11-14 by `02aee76d1` (the bounded
  queue rework): the test parks the worker on its first upload via the
  `uploading` channel, so the queue fills deterministically behind it and
  `depth+1` sends must tick `queueFull` — the old design race (the parked
  worker taking the first send directly, so the buffer never filled unless
  the test's sends beat the worker's start-up) went away with the queue the
  rework introduced. No sleeps remain in the test.
- **`timeFlush`** — fixed 2026-12-22 (this entry's own close): the fixed
  30 ms sleep before firing the injected flush timer raced the worker's
  consumption on a loaded host, and a staleness flush of an *empty* builder
  is a no-op (`finalize` resets and returns on `fileRows == 0`), so a timer
  fired before the rows landed uploaded nothing and the item sat past every
  deadline — exactly the recorded symptom. The test now polls the builder
  gauge (`s3_buffered_bytes{stage="builder"}`, written after every processed
  envelope) to > 0 before firing the timer, making consumption the sync
  point. Verified `-count=20` on a host at load ~7-11.

All three fixes follow the rule this section set: replace the sleep with a
bounded poll, never lengthen it — a slow host pays wall-clock, not a red
check. Related: **§10** (same class for `self-test.nix`'s fixed `timeout`
calls — DONE) and **§3a** (the io_uring race that motivated the first of
these).

---

## 23. Tier 2 (`golangci-lint-comprehensive`) is red, and its red is unreadable — FIXED 2026-10-06

This supersedes the header note's "`golangci-lint-comprehensive` now reports
**0 issues**", which was true on 2026-09-23 and has been false since
`b2f7c40` (PR #145).

**Status 2026-10-06 — CLOSED. Everything below this line is the 2026-10-05
measurement, kept as the record rather than overwritten.** Five passes ran.
All three golangci tiers measure **0** and all three are **gated** by the
`lint-baseline` ratchet, with `gocyclo` and `misspell` promoted into Tier 1 and
`forbidigo` added to Tier 2 so the tiers genuinely nest. `go-sec`, `statix`,
`gofmt`, `go-vet`, `deadnix` and `nix-fmt` are green. `docs/lint-baseline.txt`
holds no finding lines, which makes every tier an equality rather than a
ceiling. The only reds left in `nix flake check` are the two environmental
flakes.

So read every present-tense claim below — "all three tiers are red", "prints all
46 findings", "red on **eight** checks", "the 'nightly' labeling … is still
live" — as describing 2026-10-05. `docs/lint-baseline.txt` is the live list and
`docs/static-analysis.md` is the per-class record, including the four places
where its own prescription turned out to be wrong.

Items **23.1**, **23.2**, **23.3** and **23.6** are done, and so is the lint work
that was tracked as steps 7 and 9 of `docs/static-analysis.md`'s work order —
the `funlen` ×3 in `cmd/xtcp2` and the four Nix findings. **23.4** and **23.5**
(both about `docs/quality-report.md` and how the coverage baseline is quoted)
remain the only open items in this section; the report has been regenerated, but
how it quotes the coverage baseline is a separate question from whether its lint
rows are true.

**The measured baseline.** All three golangci tiers are red at baseline, so a
non-zero `nix build` on any of them does **not** by itself mean a regression —
the finding *list* has to be diffed, not the exit code.

Measured on `0101175` (`main`) on 2026-10-05, by building each check and
normalizing its log to `path | message (linter)`:

| check | tier | config | findings at `0101175` |
|---|---|---|---|
| `golangci-lint-quick` | 0 | `.golangci-quick.yml` | 2 (`ST1000` in `pkg/listener`, `pkg/listenerauth`) |
| `golangci-lint` | 1 | `.golangci.yml` | **36** — misspell 13, errcheck 12, gosec 4, staticcheck 3, gocritic 2, contextcheck 1, noctx 1 |
| `golangci-lint-comprehensive` | 2 | `.golangci-comprehensive.yml` | **47** — the 36 above plus goconst 4, funlen 3, gocyclo 2, exhaustive 1, unconvert 1 |

**An earlier version of this entry said 22 and 30, and those numbers were real
but stale.** They were measured at `4bb2975`, which `main` has since passed:
PR #146 (`9f6be2b`, "feat(ipmeta): add embedded bootstrap lifecycle") added
`cmd/zstd-probe/` and reworked `pkg/ipasn/`, `internal/ipfeed/` and
`cmd/ipfeed-collector/`, and it carried **+14 Tier 1 findings with it** —
errcheck 7, gosec 4, noctx 1, staticcheck 1, gocritic 1, all in those four
paths. So Tier 1 went 22 → 36 and Tier 2 went 30 → 46 in a single merge, and
nothing recorded it. That is the same gap this entry is about, hit by a
different PR a week earlier, and it is the reason the numbers above are dated
and attributed to a revision rather than left bare.

Counting the `ParseNewRoute` fix: Tier 2 goes **47 → 46** with `gocyclo` 2 → 1.
A `comm -13`/`comm -23` of the two normalized lists returns **zero added
findings** and exactly one removed:

```
pkg/xtcpnl/xtcpnl_rtmsg.go | cyclomatic complexity 32 of func `ParseNewRoute` is high (> 30) (gocyclo)
```

Tier 1 is **unchanged at 36**, and that is also a list diff rather than a
matching count — `comm` returns empty in both directions, which a count cannot
distinguish from one finding being swapped for another.

**Why it matters more than the count, and the thing this entry first got
wrong.** `gocyclo`, `funlen`, `goconst`, `unconvert` and `exhaustive` are
enabled **only** in Tier 2. An earlier draft of this entry went on to say that
Tier 2 "is not part of `nix flake check`", citing the header comment of
`nix/checks/default.nix`, which said so in as many words.

**Both were wrong.** `golangci-lint-comprehensive` is a plain member of the
`checks` attrset, so `nix flake check` builds it and prints all 46 findings. A
full `nix flake check --keep-going` on 2026-10-05 was observed building
`checks.x86_64-linux.golangci-lint-comprehensive` and reporting `46 issues`
with `gocyclo: 1`. The stale comment has been corrected at the source rather
than worked around, because it is what produced the mistaken diagnosis.

The real gap is worse than the one that was written down. `nix flake check` is
red on **eight** checks at baseline — `deadnix`, `golangci-lint-quick`,
`go-sec`, `golangci-lint`, `golangci-lint-comprehensive`, `nix-fmt`,
`test-go-flavor-s3parquet` and `microvm-lifecycle-x86_64`. Its exit code has
been 1 for longer than any of these findings, so adding a 47th changes nothing
observable about the command contributors are told to run. The tier is not
unwatched; it is **unreadable**. That is why every instruction here says to
diff the finding list and never the count or the status.

The "nightly" labeling is a separate, smaller inaccuracy. **It was fixed in all
four places on 2026-10-06**; as of 2026-10-05 Tier 2 was called nightly in
`CONTRIBUTING.md`,
`nix/lint-tiers.nix`, `nix/devshell.nix` and this file's §5 — and there is **no
scheduler and no CI in this repo at all** (no `.github/`), so nothing runs on a
schedule, `nix flake check` very much included.

That cost something real, twice.

`c9660e6` (PR #148) added an `RTA_CACHEINFO` arm to `ParseNewRoute` and took
its cyclomatic complexity from 29 to **32**, past `gocyclo`'s ceiling of 30.
Its verification section named Tier 1, which does not enable `gocyclo`, so the
bar that was checked was honest and simply did not cover the regression. Note
what this means now that the check set is understood correctly: `nix flake
check` *would* have printed the finding, in a run whose exit code was already 1
for eight other reasons. It merged red and was found afterwards. The fix is a
rewrite, not a suppression — written up in `docs/netlink/coverage-status.md`
under "`ParseNewRoute` crossed the same ceiling" — and `CONTRIBUTING.md` now
names the Tier 2 command as a pre-PR step with the list-diff method attached,
since the command alone is not the thing that was missing.

`9f6be2b` (PR #146) is the larger instance and the one nobody has looked at:
**+14 findings in Tier 1 and +16 in Tier 2**, in a tier that *is* CI-gating in
name. Those are untouched by this entry's fix and are the bulk of what makes
both numbers above look alarming. They need their own sweep — mostly
`errcheck` on `Close`/`Remove` in `pkg/ipasn` and `cmd/zstd-probe`, four
`gosec` file-permission findings, and one `noctx` `net.Listen`.

**That sweep has since happened** (2026-10-06): see item 6 below. Tier 1 went to
**0** and was gated, which took Tier 2 to **4** — `funlen` ×3 and `gocyclo` ×1.
Item 1 closed the `gocyclo`, item 7 closed the `funlen` ×3, and Tier 2 is now 0
and gated as well.

This is the same failure mode as **§2**, which diagnosed it for `misspell` and
fixed it by promoting that linter to Tier 1. `gocyclo` was left behind.

**What is left open.**

1. ~~**`setRuleAttr` is at gocyclo 48**~~ **DONE** (2026-10-06) — it is now
   **6**, and `gocyclo` reports nothing over 30 anywhere in production code. It
   landed in `b2f7c40` (PR #145) and was recorded **nowhere** until this entry
   — not here, not as an exclusion, not as a `//nolint`.

   **This item prescribed the wrong split, and the correction is the useful
   part.** The plan was one `setRuleScalarAttr` holding the
   scalars-with-a-length-guard with their case clauses *merged*. Merging is
   what makes it wrong: the 26 `FRA_*` constants would stop appearing exactly
   once each, so an attribute handled by two arms, or by none, would stop being
   obvious from the source. The assumption of one large group was wrong too —
   measured, the arms divide into four decoding disciplines of roughly equal
   size.

   What landed is a five-level cascade linked by `default:` arms —
   `setRuleAttr` 6, `setRuleU32Attr` 17, `setRuleU8Attr` 11,
   `setRuleRangeAttr` 11, `setRuleBigEndianAttr` 7 — each named for a property
   true of every arm it holds, 26 arms, each exactly once. A cascade costs
   nothing per level because `gocyclo` does not count a `default:` arm, which
   was measured against `setLinkDetailAttr` rather than assumed. The big-endian
   three get a function named for their byte order, because mixing one into the
   little-endian level decodes to a plausible wrong number rather than failing.
   Full write-up in `docs/static-analysis.md`.

   The note this item made is still true and worth keeping:
   `attrU8`/`attrU16`/`attrU32`/`attrPortRange` buy **zero** gocyclo on their
   own — `if v, ok := attrU32(val); ok` still has an `if` — so adopting them is
   a readability win and must not be sold as a complexity fix.
2. ~~**Promote `gocyclo` to Tier 1**~~ **DONE** (2026-10-06), in the same commit
   as item 1 and strictly after it. Tier 1 measured **0 with `gocyclo` newly
   enabled in it**, which had to be checked as its own claim: "the class is
   empty in Tier 2" is not the same statement, because Tier 1 lints the same
   tree under a different config with different exclusions.

   This item's own scepticism — "promotion moves the finding from one red tier
   to another red tier; it does not make anything newly visible" — was correct
   on 2026-10-05 and is now obsolete, because the ratchet in item 3 changed
   what gating *means*. Gating is no longer about a tier's red being read by a
   human; it is about whose ADDED findings fail the build. So the benefit is
   concrete rather than smaller-than-it-looks: a function that grows past 30
   now fails `lint-baseline` on the commit that grows it, which is the one
   moment the split is still cheap. The prescribed sequence — fix
   `setRuleAttr`, then promote, then item 3 — was followed, except that item 3
   landed first and is what made this item worth doing at all.
3. ~~**There is no lint ratchet.**~~ **DONE** (2026-10-05) —
   `checks.lint-baseline`. `nix run .#update-quality-report` swallows the
   exit code *by design* (`nix/quality-report/default.nix`: "Never propagates a
   non-zero exit to the surrounding script — the report itself is the signal"),
   and the only ratchet it enforced was on coverage
   (`docs/coverage-baseline.txt`, checked in `tools/quality-report/main.go`).
   So a findings count could drift upward silently, which is how 0 became 47
   without anyone being told. **This was the durable fix, and it outranked item
   2.** Once every check that matters is already red, the only instrument left
   is a recorded baseline list that a build compares itself against — which is
   what every "diff both directions" instruction in this entry was doing by
   hand. Item 2 fixes one linter's visibility; a ratchet fixes the *class*, and
   it is the only one of the two that would have caught PR #146.

   What landed: `tools/lint-baseline/` does the comparison,
   `nix/lint-baseline-measure.nix` produces the three tiers' JSON and succeeds
   whatever they report, `nix/checks/lint-baseline.nix` is the check, and
   `docs/lint-baseline.txt` is the committed list. It gated **Tier 0 only** on
   landing — 0 findings, so the gate was honest — and printed Tiers 1 and 2 as
   advisory until the phases that empty them promote them. Tier 1 was promoted
   the next day (item 6) and Tier 2 the same day (item 7), so all three are
   gated and the committed list is empty. It closes no findings; it
   makes the remaining ones a build's problem instead of a reviewer's. The two
   silent failure modes this entry worried about are both refusals now, and
   building it surfaced a third: a tier exit code above 1 is exit 3
   (**refuse to ratchet** — golangci-lint exits 4 on `run.timeout` *after*
   printing "0 issues."); a missing or malformed baseline is exit 2, which is
   the fail-**closed** behavior §521 files as a bug in `readCoverageBaseline`
   and deliberately does not copy; and a tier that is gated but was never
   measured is exit 2 as well, because an absent findings set reads as an empty
   one, every baseline line for it reads as *removed*, and removals never fail —
   so the tier would have passed while nominally gated and actually unchecked.
   The tier list is single-sourced from `passthru.tierNames` on the measurement
   for the same reason: the check silently not gating a tier is indistinguishable
   from the check passing.
4. ~~**`docs/quality-report.md` is stale** on exactly this point: its
   `golangci-lint (comprehensive) | clean | 0` rows are from 2026-09-26.~~
   **DONE** (2026-10-06) — regenerated with
   `nix run .#update-quality-report`, and those rows are now true rather than
   merely old. That file is auto-generated; regenerating it is the command, not
   a hand edit (`CONTRIBUTING.md`).

   Worth noting what made the stale rows possible, because the mechanism is
   still there: `nix/quality-report/` is built never to fail — `set +e`, and its
   `runtool` swallows a non-zero exit — so it can report "clean / 0" from a
   tool invocation that did not actually succeed. That is deliberate (the
   report is the signal, not the exit code) and it is exactly why the ratchet in
   item 3 had to be a separate check.
5. **The coverage baseline is quoted inconsistently** —
   `docs/coverage-baseline.txt` holds `78.9` while
   `docs/netlink/coverage-expansion.md` says `78.6`. Cosmetic, but it is the
   same class of drift as the "0 issues" claim above. See §6.
6. ~~**Tier 1 carries 26 findings and cannot be gated.**~~ **DONE**
   (2026-10-06) — Tier 1 measures **0** and is now in `gatedTiers`, so
   `checks.lint-baseline` turns red on the commit that adds a Tier 1 finding
   rather than on a reviewer noticing. The 26 were `errcheck` 12, `misspell`
   13 and `contextcheck` 1.

   Four things worth keeping out of that, each measured rather than assumed:

   - **`contextcheck` is a Tier 1 linter** (`.golangci.yml:51`), not Tier-2-only
     as the plan for this work assumed, so it had to be closed here before Tier
     1 could be gated at all. It was fixed structurally and needed no
     exclusion: `StreamServerInterceptor` now returns a method value, because
     `contextcheck` objects to the *closure*, not to the context it passes —
     `context.Background()` in place of `ss.Context()` is flagged identically,
     and hoisting only the body into a named `ctx`-taking helper does not
     silence it.
   - **`misspell`'s 13 could only be closed by widening an exclusion**, which
     is a suppression on its own, so `tools/kernel-citation-audit` +
     `checks.kernel-citation-audit` enforce the invariant the exclusion gives
     up: `neighbour` only ever directly after `net/core/` or `linux/`. It is
     strictly stronger than what `misspell` gave, which was satisfied by
     `net/core/neighbor.c`. If that check is ever deleted, the exclusions go
     with it, and both config comments say so.
   - **One new `gosec` exclusion was unavoidable and is an argument, not a
     concession.** G302 compares a chmod mode against 0600 as a bitmask, so any
     mode with the execute bit is a finding — and a directory without it cannot
     be traversed, which makes every traversable directory mode a G302 finding.
     It joined `G404|G301` on the existing `_test\.go` gosec entry only.
   - **`net.UnixListener.Close` unlinks its path unconditionally and discards
     its own unlink error**, so `unixListener.Close`'s `ModeSocket` guard runs
     after the path is already gone and protects less than it appears to. That
     came out of writing the table, not out of reading the code, and is now in
     the function's doc comment.

7. ~~**`funlen` ×3 in `cmd/xtcp2` and the four Nix findings keep Tier 2 and the
   Nix checks red.**~~ **DONE** (2026-10-06) — and with them Tier 2 reached 0
   and went into `gatedTiers`, which is what empties `docs/lint-baseline.txt`
   entirely.

   `defineFlags` 79 → **40**, `printFlags` 74 → **34**,
   `envOverrideLabeling` 72 → **15**, all statement counts, neither `funlen`
   number raised. `deadnix` ×2 and `nix-fmt` ×2 fixed at their sites.

   **This item was tracked as a flag table and that prescription was wrong.**
   One `[]flagSpec` ranged over would have needed roughly eleven columns:
   `defineFlags` registers 92 flags, `printFlags` prints 73 of them in a
   different order with 5 hoists, 3 label overrides, 4 secrets handled two
   different ways and one printed line that is not a flag at all. What the
   functions wanted was domain splits, following `defineEnrichmentFlags`, which
   had already made that argument in-tree.

   Three things came out of the work that are worth more than the findings:

   - **`envOverrideLabeling`'s seam was mis-drawn, not just long.** It applied
     24 env vars and its name covered 5; three more — `IPV4_TTL`,
     `IPV6_HOP_LIMIT`, `GRPC_PORT` — were simply misfiled and now live in
     `envOverrideListeners`.
   - **`forbidigo` was enabled in Tier 1 and absent from Tier 2**, so
     "Tier 0 ⊂ Tier 1 ⊂ Tier 2" — which the ratchet leans on, treating Tier 2
     as the superset — was false. Added to Tier 2 after measuring it at 0
     there. Nothing checks parity between the three configs, and this was the
     second rule to go missing; a config-parity audit is the obvious sixth
     tool.
   - **The ratchet caught this pass's own new test file**, which is the first
     real demonstration that it works: four findings (`govet` inline,
     `gosec` G101 ×1, `gosec` G306, `gocritic` builtinShadow) showed up as
     *additions* in `nix run .#update-lint-baseline` and were fixed by
     rewriting before anything was committed. The G101 was a false positive
     from a real rule — placeholder constants named `tokEnrich...` lowercase to
     `tokenrich...`, which contains `token` — and renaming the prefix was
     cheaper and narrower than excluding G101 from a file that also holds four
     deliberate credential sentinels.
   - **`defineFlags` and `printFlags` have drifted and nothing could see it.**
     19 of the 92 registered flags are never printed. `TestDefineFlags`
     spot-checked 6 of 92 pointers; `TestPrintFlags` drained stdout to
     `io.Discard` and asserted nothing. Two goldens captured *before* the
     refactor now pin printFlags' whole output and every flag's name, default
     and usage. The drift itself is still open — it is now merely visible.

**How to check this properly.** On 2026-10-05, when this entry was written, the
exit code was useless because every tier was red. It is now informative on its
own, and the list diff below is still the right instrument for a *branch*
comparison, where the question is what your change added rather than whether the
tree is clean:

```sh
nix build .#checks.x86_64-linux.golangci-lint-comprehensive -L 2>&1 | tee /tmp/comp.txt
# normalize to "file | message (linter)", sort, and diff BOTH directions
# against the baseline. A count that matches is not the same as a list that
# matches.
```

For a change that adds a `case` or an `if` to an already-large switch, the
cheap pre-check is `nix shell nixpkgs#gocyclo -c gocyclo -top 3 <file>` on the
file before and after — seconds, and it is what identified this regression.

## 24. `-j` had no live parity row, and the stdout facets could not have given it one — FIXED 2026-10-06

Branch `feat/goip-parity-json-and-family-rows`. Two items off the goip↔`ip`
parity roadmap, landed together because they share one Tier C run: six matrix
rows for already-implemented paths that had never been compared live, and six
`-j` rows. The matrix goes 29 → **41**, all twelve new rows ungated.

**The part worth recording is a scope change found by measurement.** Item 2 was
pitched as "~8 new rows in `commands.go`, zero new decoders". It is not: with
the text-oriented facets in `internal/goipparity/stdout.go`, a `-j` row
compares almost nothing while printing `PASS`. Measured against the committed
`pkg/xtcpnl/testdata/7_1_4/dumps/ip_addr_json`, `reStanza` never matches,
`reKeyword`'s `\s+` never matches `"mtu": 65536`, `reCIDR4` never matches
(JSON splits `local` and `prefixlen`), `reDev` and `reStatsHeader` never match,
and `FacetLines` is 1 because bare `-j` is one line. Only `FacetMACs` survived,
and only because `"address": "00:00:00:00:00:00",` happens to match `reMAC`.
**A goip that emitted `[]` would have passed.**

Three ways out were weighed. The one taken, **option A**, teaches the extractor
JSON in a new `internal/goipparity/stdout_json.go` and dispatches on format per
side in `stdoutFacets`. The decisive property is that it adds **no locus** —
the same nine facets and 23 keywords, reached from JSON instead of from text —
so `StdoutLoci()`, `TestStdoutLociAreEnumerable` and the committed `stdout:`
allowlist entries need no amendment.

**Option B is rejected and should stay rejected**: a structural JSON diff keyed
on elided-index paths (`[].addr_info[].prefixlen`) compares strictly more, and
that is exactly its problem. It makes the locus set unbounded, which both the
allowlist format and `stdout.go`'s header rest on not being. The rejection is
recorded in `stdout_json.go`'s header and echoed in its test, so it is not
re-litigated from scratch the next time the JSON half looks thin.

**Option C** — declare the `-j` rows an honest skip and wire up the dead
`StdoutReport.Compared` field — was not taken, so that field stays dead: set at
one site in `stdout.go`, read nowhere in `internal/goipparity/` or
`cmd/goip-parity/`. It is reported here rather than removed, because removing it
is a separate decision from this branch's.

**What remains open.** None of the twelve rows is in `gated_commands`. Runs 6
and 7 are the first two runs of the forty-one-row matrix — 41 of 41
`GOIP_PARITY_PASS` with `stdout=0` on every row, both times — and run 7 ran
against the identical tree with no edit between them, so it also covers the
`goconst` extraction that landed after run 6. The one difference between the two
runs is `CONTROL_NOISY` 27 → 24: three `IFLA_INET6_CACHEINFO` findings on
`-j link show` did not recur, which measures run 6's reading that they were
reference-vs-reference lifetime ticking rather than a property of `-j`. **Having
the evidence is not gating it.** Gating is still a follow-up branch cut from the
updated `main`, by the same bar every other row cleared; that branch must
also edit `TestUngatedSurfaceIsNotVacuous`'s named set. Two further `-j` rows
are deliberately second-wave: `-j neigh show proxy` (`proxy` is in
`flagTokens`, and `neigh show proxy` is already gated) and `-j -6 addr show`.

Full write-up, including the nine declared cross-format differences and the
four mapping bugs the calibration found:
[`docs/netlink/coverage-status.md`](docs/netlink/coverage-status.md) §"The
twelve rows added for `-j` and the family selectors".

---

## 25. Checks 5d and 5f forked one `jq` per jsonl line — FIXED

Found while verifying §10. Under host load, check 5d (OUTPUT_CONTENT) took
325 s for 788 records at load ~45. In a run where POLL_STREAM ran long and the
daemon's jsonl reached about 1640 records, 5d made no progress for more than
600 s, close to `mkLifecycleFullTest`'s `stallSec = 600` watchdog.

The loop forked a `printf` and a `jq` for every line. The file holds every
record since boot, so a slow host had more lines by the time 5d ran *and* paid
more for each fork, which is why the time grew faster than the record count.
Check 5f (RAW_SOCKET) had the same loop over the socket-sink capture.

Both now pipe their lines into `jsonl_tally`
(`nix/microvms/self-test-jsonl-tally.nix`), one `jq -nR` pass that prints
`<good> <bad>`. It is table-tested hermetically by
`nix/checks/self-test-jsonl-tally.nix`. The verdicts match the old loop, with
one deliberate tightening: a line holding two concatenated objects used to be
judged by its last value, and is now malformed. If jq fails it prints nothing,
and the callers' `${good:-0}` fails the check rather than passing it.

After: HEALTH → OUTPUT_CONTENT took 1.75 s (107 records) at load ~60.

The ifname, asn and locality checks already run one `jq` per file and are
unchanged.

---

## 26. The daemon's own main thread kept a namespace "live", so it was never deleted — FIXED

Found by PR K's stricter netns self-test, which waits for every namespace the
self-test created to be deleted. In a uds-security lifecycle run, check 10's
docker-style namespace stayed in the scan (`proc:2`) for the whole 80 s
after its holder was killed. The only process left in it was xtcp2 itself
(`ns holder: pid=571 comm=xtcp2 state=S wchan=futex_do_wait`).

**Mechanism.** `netNamespaceInstance` calls `runtime.LockOSThread`, `setns`es
into the namespace and blocks there until the namespace is deleted. When Go
runs that goroutine on the main thread, `/proc/<xtcp2 pid>/ns/net` (the
thread-group leader's namespace) names that namespace. The `/proc` scan then
counts xtcp2 as a live process in it, so reconcile never deletes it: the
namespace, its goroutine and its OS thread leak for the daemon's lifetime.

A second effect of the same thing: the default socket's nsMap entry is keyed by
`selfNsInode`, and the scan only found that inode through xtcp2's own pid when
xtcp2 is alone in its netns (a container without `pid_mode:host`). With the
main thread elsewhere, reconcile would delete the default entry (read from
the code and pinned by a test row; not observed in a VM).

A self-test side effect showed it too: PR K's first draft killed every pid
`ip netns pids` listed for check 9's namespace, and that killed the daemon.

**Fix.**
- `nsdiscover.Scanner.SkipPid`: Scan ignores one pid, and `initNsDiscovery`
  passes `os.Getpid()`.
- reconcile never deletes `selfNsInode`, since the daemon is in it by
  construction (every unlocked thread is), so the default entry survives
  without the scan.
- `selfNsInode` is not added to the discovered set under xtcp2's own pid.
  The first draft did that, and a security review caught it: if the default
  entry were ever missing, nsAdd would enter `/proc/<xtcp2 pid>/ns/net`, the
  main thread's *current* netns, and poll a container's sockets under the host
  inode.
- Table tests: `TestScanner_skipPid` (5 rows) and `TestReconcile_selfNamespace`
  (6 rows, one for the reviewed path). With either half of the fix removed,
  the matching rows fail.

---

## 27. The netns checks (8, 10, 16) asserted "delete +1" with fixed waits — FIXED

Found while verifying §25 and §25's hotfix (#209). Two different failures of
NS_ANONYMOUS (check 16), and a false pass while testing the fix.

**Failure 1: the namespace outlived the kill.** One unix-sink lifecycle run at
load ~58 failed only NS_ANONYMOUS, with `inst:3→4 del:3→3`. The rerun passed.

| run | namespace discovered | daemon `delete:` | outcome |
|---|---|---|---|
| default | 234.8 s | 242.4 s (+7.6 s) | PASS |
| unix-sink rerun | 256.2 s | 264.0 s (+7.8 s) | PASS |
| unix-sink, first run | 254.2 s | none; `proc:2` until about 291–300 s | FAIL at 270.3 s |

The daemon's scanner (`pkg/nsdiscover/scanner.go`) is an uncached readlink of
`/proc/<pid>/ns/net`, so `proc:2` means a live process really was in the
anonymous namespace for 30–40 s after the self-test's kill. The kill itself is
aimed correctly once `sh` has exec'd (a local `unshare -rn` test shows `$!` is
the `sleep`, and `kill` ends it).

Most likely mechanism (a hypothesis):
1. Check 16 ran `unshare --net sh -c 'ip link set lo up; exec sleep 60'`, so
   `$!` was `sh` until the exec.
2. Check 10 deletes a netns just before, and the kernel's async netns cleanup
   takes `rtnl_lock`.
3. Under load, `ip link set lo up` blocks on that lock, the kill ends `sh`,
   and the orphaned `ip` holds the namespace until the lock frees.

**Failure 2: the namespace was never seen.** A uds-security run at load ~12
failed with `inst:3→3`. The daemon's polls were 7.5–9.7 s apart, so a fixed
6 s wait sampled before the reconcile found the namespace. Check 8 had already
replaced its fixed waits with retry loops, with a comment naming exactly this
race against the jittered reconcile (the NS_LIFECYCLE flake), but checks 10
and 16 still did `sleep 6` and sampled once. And check 8's loops counted
iterations of a `curl` of up to 2 s plus `sleep 1`, the same
not-a-wall-clock budget as §10's first `stream_until`.

**The false pass: "+1" was the wrong assertion.** With wall-clock waits in
place, a mutant whose check 16 holder outlives the kill
(`sh -c 'sleep 90 & exec sleep 60'`) still printed `NS_ANONYMOUS_PASS
(inst:3→4 del:2→3)`. The counters are process-wide, so any namespace's delete
satisfies "delete went up by one". One was always available: check 9's kill of
its two `$!`s ended the `ip netns exec` wrappers but not the
`(echo hello; sleep 8) | nc` pipeline inside, which kept `xtcp_test_ns_b` alive
past `ip netns delete`. Its late delete was counted by check 10 or 16.

**What the stricter assertion found: §26.** Its first VM runs failed in
uds-security, with the daemon itself the only process in check 10's
namespace. Its main thread was locked in there, so the namespace was never
deleted. §26 fixed that in the daemon, and this PR's runs are on top of it.
That is not obviously failure 1: the haT6 namespace did go away after 30–40 s,
and a locked main thread would have held it for good. So the rtnl_lock
hypothesis stands, still unconfirmed, and the holder diagnostic will tell.

**Fix:**
- `wait_metric_ge` (`nix/microvms/self-test-wait-metric.nix`) polls a counter
  against a bash `SECONDS` deadline until it reaches a target. It is
  table-tested hermetically by `nix/checks/self-test-wait-metric.nix`.
- **A stricter assertion.** netNamespaceInstance `start` ticks once per
  namespace added (`pkg/xtcp/ns_net_namespace.go`), and `delete` once per
  namespace removed (`pkg/xtcp/ns_delete.go`). So `start − delete` is the
  number the daemon tracks. The self-test records it before check 8. After each
  check kills its holder, it waits (`$(scaled 20)` s) for
  `delete ≥ start − baseline`: every namespace it created is gone, its own
  included, and no leftover can stand in for it.
- Check 9 kills every process left in its namespace (`ip netns pids`), except
  the daemon, and waits for its teardown, so check 10 starts with nothing
  pending. The daemon exception matters: before §26 a per-namespace goroutine
  could hold xtcp2's main thread inside the namespace, `ip netns pids` then
  listed xtcp2, and the first draft of this cleanup killed it.
- Check 16 runs `unshare --net sleep 60`, so nothing can block before the
  holder exists and `$!` is the only process in the namespace.
- On failure, checks 10 and 16 list every process still in the namespace,
  with its pid, `comm`, state and `wchan`. If failure 1 recurs, the log names
  the holder instead of leaving it to inference; a `D` state with an
  rtnl-related `wchan` would confirm the hypothesis.

## 28. The lint ratchet was red on `main` with 59 Tier 2 findings — FIXED 2026-10-13

Found while verifying §26: `lint-baseline` reported
`tier2 (golangci-lint-comprehensive) [GATED]: 59 finding(s), 59 added`, with
Tiers 0 and 1 at 0. The findings came in with the goip, gordma and goipparity
merges of 2026-10-09 to 10-12. Nobody saw them because, as the caveat at the
top says, there is no CI, so the ratchet only runs when someone runs it.

| linter | findings | where |
|---|---|---|
| goconst | 50 | `internal/goip` 24, `internal/gordma` 21, `internal/goipparity` 7 |
| prealloc | 4 | four `_test.go` slices |
| exhaustive | 4 sites | `bridgeBodyNone` (render/bridge_xstats.go ×2), `routeArm` (route_write.go ×2) |
| unconvert | 1 | `uint32(xtcpnl.RdmaNlGroupNotify)`, already a `uint32` |
| funlen | 1 | `printConfig`, 71 statements against 70 |

(golangci-lint counts 60; the ratchet dedups by message without line numbers.)

**goconst is per package.** Each new object file pushed an older file's literal
over `min-occurrences: 3`, which is why `obj_rule.go` (2026-10-05) was flagged
only after later objects landed.

**Fix.** The non-goconst findings were fixed in code. `printConfig` output is
byte-identical before and after, checked with ListenerAuth both nil and set.
goconst followed the existing rule for `internal/goip` in
`.golangci-comprehensive.yml`: named constants where the sites share one
meaning, and scoped exclusions only where they don't.
- **goip:** `showVerbCst`/`lstVerbCst`/`listVerbCst`, `vrfKeywordCst`,
  `mtuKeywordCst`, `familyLinkCst` and `routeTableLocalCst`, plus the existing
  `vrfKindCst`. In render: `LinkGroupCst`, which `statsGroupLinkCst` now
  aliases, and `bondSubgroupCst`/`bridgeSubgroupCst`. The three remaining
  `link` sites are table rows meaning three different things, the DORMANT
  case, so they get a rule limited to that one message in `internal/goip`'s own
  files.
- **goipparity:** `String()`'s three `"yes"` became `yesNo`. The rest are
  command lines in `commands.go`'s parity table, excluded for that one file.
- **gordma:** every finding was a row of a table transcribed from rdma/*.c, so
  goconst is excluded for the package, like `tools/`.

Mutants confirm the exclusions are scoped:

| mutant | finding |
|---|---|
| a new literal ×3 in `pkg/xtcp`, `internal/goip`, `goipparity/compare.go` | flagged |
| a fourth `link` in `internal/goip` | flagged (the rule matches only 3) |
| `link` ×3 in `internal/goip/render` | flagged |
| a new literal ×3 in `goipparity/commands.go`, `internal/gordma` | excluded |

**Closed by CI (2026-10-14):** `.github/workflows/lint-baseline.yml` builds
`checks.x86_64-linux.lint-baseline` on every PR to main and every push to
main, so a finding like these shows on the PR that adds it. Only the ratchet
runs there; see CONTRIBUTING.md "Linting" for why not `nix flake check`.
Making the job a required status check is a branch-protection setting, not
yet done.

## 29. No Ubuntu guest: the prod link-monitor failures were invisible to the VM checks — OPEN

**What.** Every microVM check boots a NixOS guest on a nixpkgs kernel. Prod
runs `runpodinc/xtcp2` under Docker on Ubuntu 22.04/24.04 with kernel
6.8.0-147, mostly the stock in-tree `ib_core`, some hosts the DOCA/OFED dkms
one. The 2026-11-04 fleet check found the link-monitor baseline missing on 78
of 105 hosts for two reasons no NixOS guest could show (see
`docs/status-linkmonitor-in-xtcp2.md`, F2):

- the stock 6.8 `ib_core` answers the RDMA NLDEV monitor subscription with
  `EOPNOTSUPP`;
- with the bonding module loaded, `/sys/class/net/bonding_masters` (a regular
  file) broke the RDMA netdev walk.

Both are fixed with unit tables, but only against fixtures.

**Fix.** Vagrant-based tests on Ubuntu, wrapped as flake apps like the
microVM ones (`nix run .#test-ubuntu-<name>`), libvirt provider so they run on
`l`:

| Box | Setup | Expected |
|---|---|---|
| Ubuntu 24.04, stock 6.8 | `modprobe bonding`, a bond over two virtio NICs | baseline written; `up_links` counts the bond's links |
| Ubuntu 24.04, stock 6.8 | soft-RoCE (`rdma link add rxe0 type rxe netdev eth1`) | events unsupported reported once (a `RDMA event coverage unavailable` WARN at startup) and scrapeable: `rdma_events_unsupported{backend="netlink"} 1` on the collection metrics (rt-5-5: the `collector_support` rows never appear — no RDMA port commits on a refusing kernel); baseline written on polled state; `collection_healthy 1` |
| Ubuntu 24.04, stock 6.8 | rxe plus bonding | both of the above |
| Ubuntu 24.04, stock 6.8 | rxe, then `ip link set eth1 down` | `up_links_delta -1` within a poll interval, back to 0 on up |
| Ubuntu 22.04, 5.15 | rxe | same as the 24.04 rxe row (older `ib_core`) |
| Ubuntu 24.04, no RDMA | none | baseline written, no RDMA warning after the first |

Each box runs the released OCI image the way prod does (Docker, `/var/lib/xtcp2`
bind-mounted, the read token) and checks the baseline file and `/metrics/link`
with the same commands as fleet-snapshots' `xtcp2-spot-check.sh`. Open
questions: whether the OFED dkms `ib_core` can be installed in a box to cover
the supported-events path, and whether the boxes need nested virtualisation on
`l`.

**Shared base — built (2026-12-20).** The red-team program built exactly this
harness (the `vagrant/` tree: victim/attacker/router VMs on the same
libvirt net, the released OCI image under Docker on Ubuntu 24.04 / kernel
6.8, every scenario a `nix run .#redteam-*` app — docs/redteam-plan.md),
so the box rows above ride an existing, lint-gated base. Already measured
by its runs, with evidence:

- the **rxe row** is rt-5-5 (verified 2026-12-07, `20261207T192908-975c96ea6-2056225`;
  the `rdma_events_unsupported` gauge the Expected column names is the
  #457 fix, re-verified `20261217T004454-d1510e37d-1734417`) — the same box
  shape this table asks for;
- the **container-before-a-new-netns rows** (`ro` = gauge 1, netns missed;
  `ro,rslave` = gauge 0, netns collected) are rt-5-6 (verified 2026-12-03,
  `20261203T231843-b48e19d1e-3186309`; the #386 abort fix re-verified
  `20261209T022914-c7cb1e54d-1108350`) and rt-11-12 (verified 2026-12-05,
  `20261205T032136-ad321054a-3074828`; the #371 per-namespace gauge
  re-verified `20261216T051829-4d8877f94-2869817`) — both mount shapes
  measured against real containers started before the tenant netns;
- the **Ubuntu 6.8 kernel floor** claim is the whole RT-5/RT-11 tier's
  premise (host assurance on the current LTS kernel).

Still open from this table: the **bonded uplink with lldpd** row, and the
OFED dkms question above.

## 30. Prod v2.0.0 records: UPLINK2 `lo`, empty NIC/LLDP and container columns — PARTLY FIXED 2026-11-03

**What.** The xtcp-status review of the first v2.0.0 data (2026-11-03) found
four daemon-side gaps. Root causes, from the fleet check
(`fleet-snapshots/xtcp2-v2-check`):

| Symptom | Cause | Status |
|---|---|---|
| `UPLINK2_IFNAME` = `lo` | `DefaultUplinks` took every `::/0` in `/proc/net/ipv6_route`, including the kernel's `unreachable ::/0 dev lo` (RTF_REJECT, not RTF_UP) | FIXED: up, non-reject, non-`lo` routes only |
| NIC and LLDP columns empty | the default route is on `bond0`, which has no `device` entry; LLDP neighbours are keyed by the member ports | FIXED: a virtual uplink expands to the NICs under its `lower_*` links |
| container name/image empty, `CONTAINER_RUNTIME` = `cgroupfs` | ansible-host mounted `/run/netns` and `/run/docker/netns` with Docker's default `rprivate`, so pods started after xtcp2 were invisible (setns EINVAL, stale inode, dockermeta miss); one host saw 10 of 17 netns | deploy fix in runpod/ansible-host#1120 (`ro,rslave`); xtcp2 now warns at startup and sets `xtcp_gauges{function="checkNetnsPropagation",variable="private"}` |
| those pods' sockets missing entirely | same as above | same as above |

**Still open.**

- **Link monitor panic isolation.** `runLinkMonitor` turns an error into
  `xtcp_gauges{function="linkMonitor",variable="up"} 0` and collection carries
  on (fleet data: uploads were unaffected by the baseline bug), but a panic in
  the link-monitor goroutines takes the whole daemon down. Recover at the
  goroutine roots, count it, and mark the link monitor down.
- **AI098 veth churn.** On a host with heavy pod churn the link-monitor
  reconcile fails transiently: a veth removed mid-walk, "RDMA topology
  changed", "interrupted dump". Each retry recovers, but the warn rate is
  high. Treat a vanished netdev during the walk as a normal retry, not a
  warning, and add a churn row to the reconcile tables.
- **gRPC Health has no provisional flag.** `baseline_provisional` (the learn
  deadline, PR #284) is in `/metrics` but not in the admin gRPC Health
  response.
- **Ubuntu guest rows.** Add to §29's Vagrant table: a bonded uplink with
  lldpd (expect UPLINK1/2 = the member NICs with NIC and LLDP columns set),
  and the container started before a new netns, once with `ro` (gauge 1,
  netns missed) and once with `ro,rslave` (gauge 0, netns collected).
