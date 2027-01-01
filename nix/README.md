# Nix development, builds, captures, and tests

Run commands from the repository root. [flake.nix](../flake.nix) exposes the
packages, checks, apps and development shell assembled by [default.nix](default.nix).
Tool versions come from [versions.nix](versions.nix) and the locked flake inputs.
The flake currently exports `x86_64-linux` only. See
[build flavors](../docs/build-flavors.md) for the binary/container matrix and
[integration testing](../docs/integration-testing.md) for guest internals.

## Choose a workflow

| Goal | Command from the repository root |
|---|---|
| Enter the pinned development environment | `nix develop` (then `xtcp2-help`) |
| Build the complete daemon | `nix build path:.#xtcp2` |
| Test netlink parsing | `nix build path:.#test-go-unit -L` |
| Test goip or enrichment changes | `nix run path:.#focused-quality` |
| Run the focused monitor gates | `nix build path:.#test-linkmonitor -L` |
| Run cached guest checks sequentially | `nix build path:.#checks.x86_64-linux.vm-all -L -j1` |
| Run the daemon lifecycle/parity sweep freshly | `nix run path:.#integration-all` |
| Capture netlink dump fixtures in a guest | `nix run path:.#microvm-x86_64-netlink-dump-capture -- --out /tmp/xtcp2-dumps` |
| Run all registered flake checks | `nix flake check path:. -L -j1` |
| Measure monitor performance freshly | `nix run path:.#bench-linkmonitor -- --output /tmp/xtcp2-bench` |
| Run a red-team scenario on the harness host | `nix run path:.#redteam-rt-1-1` (KVM + libvirtd; see [docs/redteam-harness.md](../docs/redteam-harness.md)) |

### Contents

- [Target names, execution, and caching](#target-names-execution-and-caching)
- [Development and maintenance](#development-and-maintenance)
- [Binaries, images, and artifacts](#binaries-images-and-artifacts)
- [Unit, flavor, and quality checks](#unit-flavor-and-quality-checks)
- [Fuzzing](#fuzzing)
- [Nix integration testing](#nix-integration-testing)
- [Netlink and RDMA fixture collection](#netlink-and-rdma-fixture-collection)
- [Golden records](#golden-records)
- [Link-monitor verification](#link-monitor-verification)
- [Monitor performance measurements](#monitor-performance-measurements)
- [Guest tests as checks](#guest-tests-as-checks)
- [Module map and keeping this guide current](#module-map-and-keeping-this-guide-current)

## Target names, execution, and caching

Enable Nix's `nix-command` and `flakes` experimental features. Builds may fetch
locked dependencies and substitutes; the flake advertises the microVM binary
cache. `path:.` includes untracked files during development; `.` uses the Git
source view, including edits to tracked files but excluding untracked files.
If a running VM leaves a Unix socket in the checkout, `path:.` can fail with
"unsupported type" while copying the tree. Use `.` when all required source
files are tracked, or wait for the owning runner to clean up its runtime files.

| Output | How to use it | What happens |
|---|---|---|
| `packages.x86_64-linux.NAME` | `nix build path:.#NAME` | Builds a binary, image, runner, or test-result artifact; default symlink is `result` |
| `apps.x86_64-linux.NAME` | `nix run path:.#NAME -- ARGS` | Builds dependencies, then runs the app each time |
| Runnable package | `nix run path:.#NAME -- ARGS` | Falls back to the package executable when no matching app exists, e.g. `test-linkmonitor-embedding-vm` |
| `checks.x86_64-linux.NAME` | `nix build path:.#checks.x86_64-linux.NAME -L` | Runs the check during an uncached build; successful results are reusable |
| `devShells.x86_64-linux.default` | `nix develop` | Enters the pinned tool environment |
| `overlays.default` | Import into another Nix configuration | Adds `pkgs.xtcp2`, `pkgs.xtcp2-all`, and `pkgs.xtcp2-oci`; see [overlays.nix](overlays.nix) |

**A build is not necessarily a test run.** `test-go-unit` executes tests while
building; `test-microvm-lifecycle-x86_64` builds a launcher and guest closure.
Run that launcher with `nix run`, or build the corresponding registered check
where one exists. Likewise, building a `microvm-x86_64-*` package does not boot
the guest, and building `test-go-bench` does not execute benchmarks.

`nix flake check` runs the registered `checks`, not every package or app. It
includes KVM guest checks, all three lint tiers, and the large upstream
`proto-audit-netlink` dependency closure. It is broader than a focused test,
but is not a replacement for `integration-all` or fixture capture.

Use `-o result-NAME` to keep multiple outputs, `--no-link` when no symlink is
needed, `-L` for build logs, and `nix log path:.#NAME` for a derivation's log.
Successful checks are cached by their inputs; use the measurement/VM apps when
you need a fresh execution. Many Go/guest artifacts use filtered Go sources,
so documentation edits need not rebuild them.

Inspect exact exported names without building targets:

```sh
nix eval --json path:.#packages.x86_64-linux --apply builtins.attrNames
nix eval --json path:.#apps.x86_64-linux --apply builtins.attrNames
nix eval --json path:.#checks.x86_64-linux --apply builtins.attrNames
```

There is no public `tests` flake output and no exported `formatter`. Use the
`test-*` packages, explicit `checks` paths, or `nixfmt` from the dev shell.

## Development and maintenance

The shell provides Go, buf/protobuf generators, linters, audit tools, QEMU,
Expect, and supporting utilities; it sets `CGO_ENABLED=0`. Nix race-test targets
enable cgo where needed. [packages.nix](packages.nix) lists shell tools;
[versions.nix](versions.nix) selects versions and hashes.

Run these helpers with `nix run path:.#NAME -- ARGS`. The five lint helpers and
`regen-protos` are also available directly inside `nix develop`.

| Name | Purpose and effects |
|---|---|
| `lint-quick`, `lint`, `lint-comprehensive` | Run lint tiers 0, 1, and 2 against the working tree |
| `lint-new` | Lint changes since `HEAD~1` |
| `lint-fix` | Apply automatic lint fixes to the working tree |
| `lint-fix-one -- LINTER` | Apply fixes from one comprehensive-tier linter |
| `regen-protos` | Updates buf dependencies, lints/builds protos, regenerates code and schema copies; writes the checkout and needs network for module dependencies; generators are Nix-pinned local binaries |
| `quality-report` | Print the built quality report; `nix build path:.#quality-report` retains the artifact |
| `update-quality-report` | Refresh `docs/quality-report.md` in the checkout |
| `update-lint-baseline` | Regenerate `docs/lint-baseline.txt`; review changes as ratchet-policy changes |
| `update-ipmeta-bootstrap-lock` | Fetch feeds, compact the bootstrap snapshot, rewrite and stage `nix/ipmeta/bootstrap.lookup.parquet.zst` and its lock; requires network and all sources to succeed unless `IPFEED_MIN_SUCCESSFUL_SOURCES` lowers the threshold |
| `focused-quality` | Build the four `test-focused-*` targets below; defaults to `path:.`, overridable with `XTCP2_FLAKE_REF` |
| `check-upstream-pins` | Query upstream revisions over the network; `--strict` enables strict reporting; the offline consistency check is `checks.x86_64-linux.upstream-pins` |
| `oci-size-report` | Measure streamed image sizes as CSV; `--default`/`--slim`, `--fat`, or `--all` |
| `coverage-merge` | Merge host and guest coverage: `--host HOST.out --vm-dir COVDIR [--vm-dir COVDIR] --out MERGED.out` |

`lint-baseline-measure` is a buildable JSON findings artifact, not a pass/fail
gate. `buf lint` is available in the shell, but `proto-lint` is not a registered
flake check because its module dependencies need network access.

Local source overrides keep the same workflow:

```sh
nix build path:.#checks.x86_64-linux.proto-audit-netlink \
  --override-input xdp2 path:/path/to/xdp2
nix run path:.#test-linkmonitor-ionic-vm \
  --override-input rocm-ernic path:/path/to/rocm-ernic
```

## Binaries, images, and artifacts

Use `nix build path:.#NAME` for these packages. Brace notation in tables denotes
a family of exact names; choose one expanded name, rather than passing braces
literally to Nix.

| Package or family | Contents |
|---|---|
| `default`, `xtcp2`, `xtcp2-debug`, `xtcp2-stripped` | Main daemon, with all destination/enrichment code; `default` aliases `xtcp2` |
| `xtcp2-all`, `xtcp2-all-debug`, `xtcp2-all-stripped` | Joins of the packaged command-line binaries |
| `xtcp2-{min,kafka,nats,nsq,valkey,s3parquet}` | Destination flavors; each also has `-asn`, `-locality`, and `-enrich` variants |
| `xtcp2-full-{none,asn,locality,enrich}` | All library destinations with the selected enrichment build tags |
| `xtcp2-cover` | Coverage-instrumented daemon for the guest coverage runs |
| `go-link-monitor`, `go-link-monitor-core` | Standalone monitor; the latter is an alias, both include native RDMA |
| `xtcp2client`, `xtcp2ctl`, `xtcp2_kafka_client` | Streaming/configuration clients and Kafka record consumer |
| `goip`, `goip-parity`, `gordma`, `rtnlmon-probe`, `ns` | Network inspection, parity, events, and namespace tools |
| `ipfeed-collector`, `ipmeta-bootstrap`, `zstd-probe` | IP metadata production, compact bootstrap artifacts, and compression investigation |
| `tcp_client`, `tcp_server`, `nsTest`, `discovery-bench` | Traffic, namespace churn, and discovery benchmark tools |
| `register_schema`, `kafka_to_clickhouse`, `clickhouse_protobuflist`, `clickhouse_protobuflist_db`, `clickhouse_http_insert_protobuflist` | Schema registration and ingestion tools |
| `oci-xtcp2`, `oci-xtcp2-debug`, `oci-xtcp2-stripped` | Full tool-suite OCI images |
| `oci-xtcp2-{min,kafka,nats,nsq,valkey,s3parquet}` | Slim daemon OCI images; each also has `-asn`, `-locality`, and `-enrich` variants |
| `oci-xtcp2client`, `oci-xtcp2ctl`, `oci-ipfeed-collector`, `oci-xtcp2-tcp-stress` | Standalone client, metadata collector, and load-generator images |
| `ipmeta-bootstrap-artifact` | Normalized lookup data from `ipmeta-bootstrap-lock.json`, which selects the checked-in `ipmeta/bootstrap.lookup.parquet.zst` snapshot |
| `oci-xtcp2{,-debug,-stripped}-bootstrap` and `oci-xtcp2-DEST-{asn,enrich}-bootstrap` | Bootstrap-enabled images; `DEST` is one of the six slim destination flavors |
| `xtcp-flat-record-desc` | Protobuf FileDescriptorSet for external consumers |
| `proto-audit` | Pinned upstream netlink layout oracle executable |

Enrichment build tags make code available; runtime flags still enable it.
The authoritative flavor/OCI instructions are in
[build flavors](../docs/build-flavors.md). Image results are streaming scripts:

```sh
nix build path:.#oci-xtcp2-min -o result-image
./result-image | docker load
```

## Unit, flavor, and quality checks

### Go and artifact tests

These `test-*` packages run during `nix build`, except `test-go-bench`, which
must be executed with `nix run`. Most emit `test.log` and sometimes
`coverage.out`; `test-go-unit` instead writes its log directly to the output
file. Package names alone do not imply inclusion in `nix flake check`.

| Target | Scope |
|---|---|
| `test-go-unit` | `pkg/xtcpnl/...` only, not the whole repository |
| `test-go-race` | Whole-repository race detector; also a registered check |
| `test-go-bench` | Fresh netlink parser benchmarks via `nix run path:.#test-go-bench` |
| `test-focused-asn-locality` | IP lookup and local-network classification |
| `test-focused-goip` | goip command/library and parity CLI |
| `test-focused-gordma` | RDMA command/library and strace replay |
| `test-focused-xtcp-enrich` | Daemon/package tests with both enrichment tags |
| `test-pkg-{xtcp,xtcpnl,io-uring,misc}` | Individual package trees; io-uring includes race checks |
| `test-cmd-{xtcp2,xtcp2client,xtcp2ctl}` | Individual command packages |
| `test-tools-{quality-report,netlink-audit,iouring-audit,metrics-audit,proto-field-audit}` | Individual audit/report tools |
| `test-go-flavor-{kafka,nats,nsq,valkey,s3parquet,asn,locality,enrich,s3parquet-enrich,all}` | Tag-aware daemon tests; all are registered checks. `all` enables all tags together, not a join of separate runs |
| `test-listener-security` | Listener authentication and security tests |
| `test-proto-deserialize-golden` | Deserialization golden test when `pkg/xtcp/deserialize` exists; otherwise records a skip |
| `test-ipmeta-bootstrap-artifact`, `test-oci-ipmeta-bootstrap-contents` | Fixture-backed bootstrap artifact and OCI content checks |
| `test-ipmeta-bootstrap-snapshot`, `test-oci-ipmeta-bootstrap-snapshot-contents` | Real snapshot size/lookup checks and byte-identical contents in `oci-xtcp2-s3parquet-enrich-bootstrap`; both are also registered checks |
| `test-oci-link-monitor-env` | Monitor environment/defaults in OCI images |
| `test-linkmonitor` and its leaves | Monitor tests, lint, replay, fuzzing, artifacts, and documentation; [full reference below](#link-monitor-verification) |
| `test-linkmonitor-rdma-native-bench` | Native RDMA benchmark-runner gate, separate from the monitor aggregate |

Some Go checks require working host `io_uring` and deliberately fail instead
of skipping when rings cannot be created. See the target definitions under
[tests/](tests/default.nix) for tag sets and environment requirements.

```sh
nix build path:.#test-focused-goip -L -o result-goip
cat result-goip/test.log
nix build path:.#test-go-flavor-all -L -o result-flavors
```

### Registered static and harness checks

Use the full path: `nix build path:.#checks.x86_64-linux.NAME -L`.

| Check name or family | Purpose |
|---|---|
| `gofmt`, `go-vet`, `go-sec` | Go formatting, vet, and security analysis |
| `golangci-lint-quick`, `golangci-lint`, `golangci-lint-comprehensive` | Lint tiers 0, 1, and 2 |
| `lint-baseline` | Finding ratchet across all three tiers |
| `nix-fmt`, `deadnix`, `statix` | Nix formatting, unused bindings, and static policy |
| `netlink-audit`, `iouring-audit`, `metrics-audit`, `proto-field-audit`, `kernel-citation-audit` | Repository-specific semantic audits |
| `proto-audit-netlink` | Kernel-layout comparison through the pinned xdp2 oracle; cold builds can be substantial |
| `upstream-pins` | Locked-source/manifest consistency without querying upstream |
| `xtcp2-exec`, `xtcp2-schema-version` | NixOS ExecStart quoting and record-epoch/schema agreement |
| `cli-help-smoke-NAME` | Help invocation for the registered binary matrix; enumerate exact names with `nix eval` above |
| `capability-check-no-caps`, `capability-check-names-sys-admin` | Missing-capability rejection and diagnostics |
| `vm-lib-exp`, `vm-check-runner`, `nlcap-wait-linkwatch` | Host-side capture/VM-runner regression checks using stand-ins, not real guests |
| `self-test-flavors`, `self-test-stream-until`, `self-test-jsonl-tally`, `self-test-wait-metric` | Guest self-test script build and helper regressions |
| `vm-linkmonitor-performance-bundle` | Performance evidence-bundle validation |
| `test-go-race`, `test-go-flavor-*`, `test-linkmonitor` | Behavioral suites registered alongside static checks |
| `test-ipmeta-bootstrap-artifact`, `test-oci-ipmeta-bootstrap-contents`, `test-ipmeta-bootstrap-snapshot`, `test-oci-ipmeta-bootstrap-snapshot-contents` | Fixture and real-snapshot bootstrap checks, also available as packages above |
| `microvm-lifecycle-x86_64`, `vm-*`, `vm-all` | Actual guest checks described next; `vm-*` here refers to guest checks, not the host helpers above |

## Fuzzing

`fuzz-all` (in the dev shell and as `nix run .#fuzz-all`; source `nix/scripts/fuzz-all.bash`, wired in `nix/fuzz-all.nix`) finds every `Fuzz*` target with `go test -list` and fuzzes each in turn, so a new fuzzer needs no list entry. It runs every target even after a failure, then names the failures and the crasher files Go wrote under `<pkg>/testdata/fuzz/<Target>/`.

```bash
nix develop -c fuzz-all                                   # every target, 10 s each
FUZZ_FILTER=dockermeta FUZZTIME=5m nix develop -c fuzz-all  # one package, longer
FUZZTIME=2m nix run .#fuzz-all                            # long run, from the checkout root
nix build .#checks.x86_64-linux.test-fuzz-all -L          # sandboxed, 10 s each
```

| Variable | Default | Meaning |
|---|---|---|
| `FUZZTIME` | `10s` | Budget per target |
| `FUZZ_PARALLEL` | `2` | Fuzz workers per target |
| `FUZZ_MINIMIZE` | `5s` | `-fuzzminimizetime`. Go's 60 s default spends a short budget minimizing new inputs on slow targets |
| `FUZZ_TAGS` | `dest_s3parquet enrich_asn enrich_locality gotc_write` | Build tags, so tagged fuzzers such as `FuzzRowFromProto` and `FuzzGotcFilterWrite` are found |
| `FUZZ_FILTER` | none | Extended regex on `pkg:target` |
| `FUZZ_MIN_TARGETS` | `50` | Fail if discovery finds fewer, so a broken discovery can't pass |
| `FUZZ_LOG_DIR` | a temporary directory | One log per target |

`checks.test-fuzz-all` runs it in the sandbox at 10 s per target (about 10-16 min), so `nix flake check` fuzzes every target again whenever the source changes; its logs are kept in `result/logs/`. Being a cached derivation, it does not fuzz again for unchanged source: use the app with a longer `FUZZTIME` for a campaign. Crashers from the app land in the checkout; from the check, in the failing log. Fix the bug, then commit the crasher file and add the input as a row of the fuzzer's table, which its unit test and seed corpus share.

`test-linkmonitor-fuzz` still fuzzes its own 10 targets for 30 s each under `nix build`.

## Nix integration testing

### Prerequisites and suite boundaries

The microVM lifecycle/capture runners use `/dev/kvm` and fixed console ports
12055/12056; the LACP partner additionally uses 12057/12058. Run those apps
sequentially on one host. Guests perform privileged networking inside the VM;
the host normally needs KVM access rather than root. Container-based pipeline
guests may need network access for image pulls and several GiB of RAM; the
mixed ClickHouse/Parquet guest is configured for 16 GiB. See
[microvms/constants.nix](microvms/constants.nix) for resource/port assignments.

The newer serial-console `test-*-vm` runners use the shared
[mkVmCheck](microvms/mkVmCheck.nix) framework. Most support
`--accel=auto|kvm|tcg`; the software-RDMA runner requires KVM. Cached guest
checks require a builder advertising the `kvm` system feature. Ionic fault
injection additionally needs `/dev/net/tun` in the sandbox. Missing facilities
are failures/unverified runs, not passing skips.

| Entry point | Runs | Does not cover |
|---|---|---|
| `checks.x86_64-linux.vm-all` | Registered monitor/goip/controller guest checks; cached | Daemon lifecycle flavor sweep, captures, long soaks |
| `checks.x86_64-linux.microvm-lifecycle-x86_64` | Base daemon lifecycle guest; cached | Other lifecycle flavors |
| `integration-all` app | Sequential lifecycle flavor sweep, TCP controller and goip parity; fresh | Monitor `vm-all`, interface-naming/ipmeta-bootstrap lifecycle cases, capture jobs, discovery/rate benchmarks |
| `integration-all -- --soak --duration 1h` | The sweep plus each configured soak for the given duration | Other investigation variants and physical-hardware validation |
| `nix flake check` | All registered checks, including the cached guest groups above | Unregistered lifecycle runners, capture apps, fresh performance/soak measurements |

Use [VM-CHECKS-STATUS.md](VM-CHECKS-STATUS.md) for recorded execution evidence;
building a runner or listing a target is not evidence that its guest passed.

### Experimental inet_diag kernel patches

[kernel/inet-diag-all-netns](../kernel/inet-diag-all-netns/README.md) contains
the ordered patch workspace, module feasibility assessment and paired control/
patched-guest test plan. The opt-in
[kernel patch module](modules/inet-diag-all-netns.nix) is exported as
`nixosModules.inet-diag-all-netns` and can be passed through `mkVm.nix`'s
`extraModules`. It requires a nonempty series and a matching explicit kernel
version. The pinned kernel/guest definitions live in
[kernel/inet-diag-all-netns.nix](kernel/inet-diag-all-netns.nix). Build the cached
kernel with `nix build path:.#inet-diag-all-netns-kernel`, then run both
`nix run path:.#test-inet-diag-all-netns-control-vm -- --accel=auto` and
`nix run path:.#test-inet-diag-all-netns-vm -- --accel=auto`. The corresponding
`checks.x86_64-linux.vm-inet-diag-all-netns{,-control}` require KVM. The apps
also support TCG and retain evidence; see the workspace for coverage limits.
Additional `test-inet-diag-all-netns-SUFFIX-vm` apps cover `stress`, `kasan`, `kcsan`,
`modular`, `no-sysctl` and `xtcp2`, with corresponding KVM checks named
`vm-inet-diag-all-netns-SUFFIX`. The stress guest reuses the default kernel;
the other kernel configurations are separate cached builds. The xtcp2 guest
runs existing namespace/dump regressions plus live namespace lifecycles with
the experimental policy off and on. These targets stay outside the ordinary
VM aggregate. Patch artifacts/results and kernel guest scripts are excluded
from Go build sources so validation edits do not rebuild the daemon.
Paired `benchmark` / `benchmark-control` apps require KVM. Their `-smoke`
variants support TCG for harness validation. Workload definitions, raw sample
fields and measurement limits are in
[BENCHMARKING.md](../kernel/inet-diag-all-netns/BENCHMARKING.md).
The separately pinned net-next candidate exports the same targets with
`inet-diag-all-netns-next` in their names, for example
`test-inet-diag-all-netns-next-vm`. Its source pin and series live in
`kernel/inet-diag-all-netns/net-next/`; the original targets retain their
tested source and cached kernels. Check the workspace status before treating
any candidate configuration as validated.
The bounded six-patch revision uses `inet-diag-all-netns-bounded` targets,
including an enforcing SELinux guest and an i686 decoder check.
See the [commands and case matrix](../kernel/inet-diag-all-netns/net-next-bounded/README.md).
Separate `kcsan-frame` and `kcsan-frame-control` suffixes retain strict KCSAN
while replacing guessed stack traces with frame-pointer unwinding.
`kcsan-boot-control` and `kcsan-flags-control` provide focused unpatched
diagnostics for the retained boot report. Their purpose and execution status
are in
[KCSAN-DIAGNOSIS.md](../kernel/inet-diag-all-netns/KCSAN-DIAGNOSIS.md).

### Daemon lifecycle flavors

Use `nix run path:.#test-microvm-lifecycle-x86_64-SUFFIX` to build and run one
case; the base target omits `-SUFFIX`. These are runnable packages.
`nix build` alone only builds their launchers. A passing run requires the
guest's overall self-test sentinel; failure/timeouts return nonzero.

| Suffix | Integration coverage | In `integration-all` |
|---|---|---|
| Base (no suffix) | Daemon startup, collection, namespace lifecycle, and self-tests | Yes |
| `uds-security` | Unix listeners and access controls | Yes |
| `s3parquet`, `s3parquet-iouring` | Parquet output into in-VM S3 storage, with optional io_uring | Yes |
| `clickhouse-http`, `clickhouse-pipeline` | HTTP ingestion or Kafka/Redpanda-to-ClickHouse pipeline | Yes |
| `valkey`, `nats`, `nsq` | Broker-specific delivery | Yes |
| `tcp-sink`, `udp-sink`, `unix-sink`, `unixgram-sink` | Stream/datagram output to local guest receivers | Yes |
| `udp-sink-iouring`, `unix-sink-iouring` | io_uring destination-send paths | Yes |
| `coverage`, `coverage-iouring` | Instrumented daemon execution and extracted Go coverage | Yes |
| `interface-naming` | Interface/locality and live ASN enrichment checks | No; run explicitly |
| `ipmeta-bootstrap` | Cold bootstrap, delayed feed recovery, cache rotation, bad-update rejection | No; run explicitly |

All the “Yes” rows also have `microvm-x86_64-lifecycle[-SUFFIX]` app aliases.
There are no corresponding lifecycle app aliases for `interface-naming` or
`ipmeta-bootstrap`; use their `test-microvm-lifecycle-*` package names.

```sh
nix run path:.#test-microvm-lifecycle-x86_64-interface-naming
nix run path:.#test-microvm-lifecycle-x86_64-ipmeta-bootstrap
nix run path:.#integration-all
```

Lifecycle runners print transcript paths in temporary storage. The base cached
check preserves `summary.txt`, `serial.log`, and `qemu.log`. Coverage runners
extract into `XTCP2_COVERDIR` (default `/tmp/xtcp2cov`); choose separate directories
for separate runs before using `coverage-merge`.

### Socket families

`nix run .#microvm-x86_64-tcp-families` checks that xtcp2 records both IPv4 and IPv6 sockets. It runs the `s3parquet` flavor over this workload:

- `fam-v4`: a `tcp4` pair on `127.0.0.1`.
- `fam-v6`: a `tcp6` pair on `::1`.
- `fam-dual`: a dual-stack `0.0.0.0` listener with IPv4 clients, so the accepted sockets are `AF_INET6` with `::ffff:127.0.0.1` peers.
- A named netns `fam-ns`, holding a `tcp6` pair.

After xtcp2's second poll, the guest compares each namespace's rows per family against `ss -4` / `ss -6`. It prints one `ROW <name> <category> PASS|FAIL <detail>` line per check:

- the per-family counts;
- a family that doesn't match the address;
- exactly two `poll_end` flushes and no `poll_timeout`;
- the host namespace.

The runner fails if any row fails.

### Monitor and goip guests

Each pair below offers a fresh runnable package and a cached check. See
[guest tests as checks](#guest-tests-as-checks) for flags, evidence, and sandbox setup.

| Runnable package (`nix run path:.#NAME`) | Check (`checks.x86_64-linux.NAME`) | Coverage |
|---|---|---|
| `test-goip-argv-paths-vm` | `vm-goip-argv-paths` | HTTP command paths versus goip/ip |
| `test-linkmonitor-embedding-vm` | `vm-linkmonitor-embedding` | Library embedding, netlink lifecycle, and xtcp coexistence |
| `test-linkmonitor-ionic-vm` | `vm-linkmonitor-ionic` | Emulated NIC with real ionic/ionic_rdma drivers |
| `test-linkmonitor-ionic-faults-vm` | `vm-linkmonitor-ionic-faults` | Emulated Ethernet/RDMA faults and recovery |
| `test-linkmonitor-rdma-vm` | `vm-linkmonitor-rdma` | Software RoCE, events, and native RDMA I/O |
| `test-linkmonitor-performance-vm` | `vm-linkmonitor-performance` | Privileged live tests, profiles, benchmarks, and nlmon evidence |
| `test-xtcp2-linkmonitor-vm` | `vm-xtcp2-linkmonitor` | Real xtcp2 NixOS service, baseline persistence/reload, missing-link and degradation behavior |
| `test-xtcp2-scrape-auth-vm` | `vm-xtcp2-scrape-auth` | vmagent read-token scraping, 401/403 authorization, healthcheck, and token rotation |
| `test-xtcp2-ip-listen-vm` | `vm-xtcp2-ip-listen` | Separate unauthenticated loopback inspection listener, route separation, and rejection of a non-loopback peer through `route_localnet` |
| `test-tcp-controller-vm` | `vm-tcp-controller` | Go-driven seven-guest TCP/netem test: ClickHouse evidence, reviewed canaries, holds, persistence, harmful-treatment rollback and watchdog expiry |
| `test-tcp-controller-soak-vm` | `vm-tcp-controller-soak` (opt-in, outside `vm-all`) | Repeated RTT changes, scheduled discovery, test-operator approval, automatic rollback and cooldown; defaults to ~30m, configurable with `--cycles=2..6 --interval=3m\|4m\|5m` |

`demo-linkmonitor-ionic-profiles` is a separate interactive/emulator scenario
runner: `nix run path:.#demo-linkmonitor-ionic-profiles -- --out=/tmp/ionic-demo`.
It supports `--accel=auto|kvm|tcg`, `--vcpus=N`, and scenario arguments. It is not
one of the `vm-all` checks.

### Soaks, pipeline inspection, and investigation runners

The following names are `nix run path:.#NAME` apps. Duration-bounded runners
accept `-- --duration 1h`; discovery and rate runners accept `-- --timeout SECONDS`.
The pipeline inspection apps boot a guest for manual use and do not imply a
self-terminating test verdict.

| Name | Purpose |
|---|---|
| `microvm-x86_64-soak` | Sustained namespace/socket churn |
| `microvm-x86_64-tcp-stress` | Container TCP load and resource monitoring |
| `microvm-x86_64-clickhouse-pipeline` | Inspect a live Kafka/Redpanda-to-ClickHouse stack |
| `microvm-x86_64-clickhouse-pipeline-parquet` | Inspect ClickHouse and S3/Parquet together |
| `microvm-x86_64-clickhouse-pipeline-stress` | Duration-bounded end-to-end pipeline stress |
| `microvm-x86_64-nats-pipeline-stress` | The same stress through NATS JetStream, with periodic NATS outages |
| `microvm-x86_64-clickhouse-pipeline-rate-runner` | Finite throughput verdict grid |
| `microvm-x86_64-s3parquet-pipeline` | Inspect Parquet uploads to in-VM Garage S3 |
| `microvm-x86_64-s3parquet-runner` | Duration-bounded Parquet/S3 soak |
| `microvm-x86_64-s3parquet-stress` | TCP load plus upload/storage/resource checks |
| `microvm-x86_64-s3parquet-lowfreq` | Timer-driven flushing with sparse sockets and infrequent polls; allow about two hours |
| `microvm-x86_64-s3parquet-stress-{nl1,nl4,nl8,iouring,cpuload,cpuload-nl1}` | Decoder-count, io_uring, and CPU-contention investigation variants |
| `microvm-x86_64-discovery-bench` | Namespace-discovery method comparison |

`integration-all --soak` adds `soak`, `tcp-stress`, `clickhouse-pipeline-stress`,
`nats-pipeline-stress`,
`s3parquet-runner`, `s3parquet-stress`, `s3parquet-stress-iouring`, and
`s3parquet-lowfreq` sequentially, each for `--duration` (default 1h). A short
duration is a wiring smoke, especially for low-frequency timer flushing.

### Raw guest packages

`nix build path:.#microvm-x86_64-SUFFIX` builds a guest closure/launcher.
These raw packages are useful for preparing images and interactive debugging;
prefer the verdict/lifecycle apps for verification. The raw base package is
`microvm-x86_64`. Exported suffixes are:

- `coverage`, `coverage-iouring`, `soak`, `tcp-stress`, `interface-naming`, `ipmeta-bootstrap`, `capcheck-fail`.
- `clickhouse-http`, `clickhouse-pipeline`, `clickhouse-pipeline-rate`, `clickhouse-pipeline-stress`, `clickhouse-pipeline-parquet`, `nats-pipeline-stress`.
- `s3parquet-pipeline`, `s3parquet-long`, `s3parquet-stress`, `s3parquet-lowfreq`, plus the six `s3parquet-stress-*` variants above.
- `valkey`, `tcp-sink`, `udp-sink`, `unix-sink`, `unixgram-sink`, `nats`, `nsq`.
- `netlink-dump-capture`, `goip-parity`, `link-write-capture`, `lacp-a`, `lacp-b`.
  (The `nlmon-capture` oneshot was retired in V401 — see
  `docs/netlink/goip-parity-events.md`, EG2-T02.)

An app may share a raw package name but execute a different wrapper. For
example, building `microvm-x86_64-goip-parity` prepares the guest; running that
name selects the parity app that drives it and checks its verdict.

## Netlink and RDMA fixture collection

Use the controlled guest capture paths for reproducible fixtures. They run
privileged commands inside a disposable namespace/VM without requiring host
root. These apps are outside `nix flake check` and can write fixture files to
the checkout. Start with an explicit temporary output directory: default
capture destinations can replace existing fixtures, not just append new ones.

| App (`nix run path:.#NAME -- ARGS`) | Capture or verification | Output / useful arguments |
|---|---|---|
| `microvm-x86_64-netlink-dump-capture` | Clean RTM_GET dump corpus, matching text/JSON sidecars, optional bridge/veth mesh | `<kernel>/dumps/`; `--out DIR`, `--timeout SECONDS`, `--skip-mesh` |
| `microvm-x86_64-link-write-capture` | Bond/LACP readbacks with a real partner in two guest namespaces | `<kernel>/link-write/`; `--out DIR`, `--timeout SECONDS` |
| `microvm-x86_64-lacp-pair-capture` | LACP partner in a second VM over virtio-net links, including link loss/recovery | `<kernel>/link-write/lacp-pair/`; `--out DIR`, `--timeout SECONDS` |
| `microvm-x86_64-goip-parity` | Capture ip/goip/ip transactions and compare requests/output inside the guest | `--out DIR`, `--timeout SECONDS`, `--keep-going`, `--no-allowlist`, `--timing`; nonzero on failed verdict |
| `microvm-x86_64-goip-parity-wide` | The same run in a 16-vCPU, 12 GiB VM, for `--preview`: replays the run in 1 or more copies at once, times only | Same flags, plus `--timing --preview VCPUSxCOPIES,...`; not the gate |
| `goip-parity-timing` | Where a run's time went, from the `timing.log` that `--timing` leaves in `--out` | `LOG` |
| `microvm-x86_64-rdma-capture` | Software-RoCE RDMA requests/replies and native collector data | `--out DIR`, `--native-out DIR`, `--timeout SECONDS`, `--dry-run` |
| `microvm-x86_64-rdma-capture-{6_1,6_6,6_12,6_18,7_2}` | Same RDMA capture on the pinned kernel matrix | Same flags; unsuffixed app uses the latest kernel selected by nixpkgs |
| `capture-netlink-fixtures` | Host netlink dump capture, diagnostic fallback | Requires host root; other host traffic can contaminate captures |
| `capture-rdma-testdata` | Host RDMA capture, redaction, and manifest creation | `--dev DEV`, `--source NAME`, `--out ROOT`, `--dry-run`; live capture needs appropriate host/device privileges |

```sh
nix run path:.#microvm-x86_64-netlink-dump-capture -- --out /tmp/xtcp2-dumps
nix run path:.#microvm-x86_64-goip-parity -- --out /tmp/xtcp2-parity --keep-going
nix run path:.#microvm-x86_64-rdma-capture -- \
  --out /tmp/xtcp2-rdma --native-out /tmp/xtcp2-rdma-native
```

`nlmon` does not capture `NETLINK_RDMA`; RDMA fixtures use the separate
strace/native capture path. Buildable/runnable support tools are
`rdma-native-capture` and `rdma-capture-manifest`; the host wrapper handles
capture staging, redaction, and manifests. Host RDMA capture is observational
unless trigger/management options such as `--gid-trigger` or `--umad` are used.
Dry-run output checks tooling, not a real device.

The ionic runner also captures native fixtures:
`nix run path:.#test-linkmonitor-ionic-vm -- --capture --native-out=/tmp/ionic-native`.
Add `--promote` only when ready to copy fixtures into the checkout. See
[netlink fixture documentation](../docs/netlink/collection.md#regenerating-the-fixtures),
[goip coverage](../docs/netlink/coverage-status.md), and
[RDMA implementation status](../cmd/go-link-monitor/GO-NATIVE-RDMA-STATUS.md)
for evidence requirements and coverage limits.

## Golden records

A golden capture is one poll of the production binary
(`xtcp2-s3parquet-enrich`) as Parquet, scrubbed so it can be committed. Later
changes diff against it: FP-9 (no `CAP_NET_ADMIN`) and FP-12 (broker versus
direct `container_*` columns).

- `nix run .#capture-golden-records` boots the `s3parquet-golden` microVM.
  - The workload: containers `golden-1` to `golden-3` (4 loopback connections each), a named netns `golden-ns`, the host, and four named netns pairs joined by veth (`nix/microvms/scripts/golden-workload.sh`):
    - `golden-cc-a/b` (MTU 1500): one idle connection per congestion algorithm the kernel offers, IPv4 and IPv6. Every `tcp_*` module is loaded first, and the list (`tcp_available_congestion_control`) goes into the manifest as `cong_available`, so a new kernel's new algorithm is covered unasked. dctcp clients dial a dctcp listener: a SYN that dctcp marks ECT gets ECN back only from a listener whose algorithm needs ECN (`tcp_ecn_create_request`), and without ECN dctcp falls back to `dctcp-reno`.
    - `golden-bulk-a/b` (MTU 1500, netem delay 5 ms, loss 2 %, reorder 1 % both ways): a 4 MiB echo each for cubic, bbr, dctcp and vegas, done before xtcp2 starts, so the loss counters are settled.
    - `golden-ernic-b` (ionic1 at 10.0.4.16–17): the same four echoes from the root namespace over ionic0, whose emulator drops every 50th frame it transmits (ionic1 every 64th it receives); static neighbors, no IPv6, LLMNR or timesyncd, and no segmentation offloads, so only the transfers' frames reach the fault counters.
    - `golden-ernic-c/d` (ionic2 at 10.0.5.15, ionic3 at 10.0.5.16, on their own bridge): one cubic 4 MiB one-way transfer to a discarding server (`tcp_server -discard`, `tcp_client -bulkOneWay`), through ionic2's fixed drop sequence (frame 501, 1002–1004, 1505–1512: 12 drops). Every frame ionic2 sends is data, so `seq_retrans` requires exactly 12 retransmits.
    - `golden-metric-a/b`: two veths, `m1` and `m2`, with a default route over each (metric 100 and 200); the one connection's egress must be `m1`, the route the kernel uses.
    - `golden-opts-a/b` (MTU 1450): TOS 0x08 and 0xb8 (traffic class on IPv6), priority 6 (`class_id`), freebind, transparent and bind-no-port (`sockopt`), receive buffers of 64 KiB, 1 MiB and 16 MiB (three window scales), and one client bound with `SO_BINDTODEVICE`.
    - `golden-states-a/b` (MTU 1300): a FIN_WAIT2/CLOSE_WAIT pair. After poll 1 the capture adds exactly 3 TIME_WAIT sockets (they last 60 s; polls are 30 s apart) and 2 SYN_SENT ones (to 192.0.2.1, blackholed past `golden-states-b`; the SYN retries outlast poll 2).
    - `golden-loc-a/b` and `golden-remote`: one connection per locality from `golden-loc-a` (its own address, `golden-loc-b`'s, and `golden-remote`'s 203.0.113.10 and 2001:db8:113::10 through `golden-loc-b` as a router).
    - All in named netns, so root sets any algorithm or option without container capabilities, and no host TCP is opened before poll 2.
  - The collector adds `-enrichLocality` and `-enrichAsn`. The ASN artifact is built with the VM from documentation prefixes only (203.0.113.0/24 → AS64500, 2001:db8:113::/48 → AS64501; `goldenAsnDb` in `mkVm.nix`), so no feed or internet is involved.
  - Two uplinks, ranked by default-route metric: an emulated AMD Pensando ionic NIC (`ionic0`, metric 512) is uplink 1, and an emulated e1000e on its own restricted SLiRP net (metric 2048) is uplink 2, each with a real PCI vendor/device, firmware version and bus address. The ionic NIC is a [rocm-ernic](https://github.com/ROCm/rocm-ernic) vfio-user server started by `ernic-run-many` (`nix/ernic/`) beside QEMU; its profile `nix/ernic/profiles/golden-uplink.ini` sets 100000 Mb/s and firmware `xtcp2-golden-1.0`. A second ionic NIC (`ionic1`) shares a bridge with it in the servers' own user and network namespace, so no host root is needed. The virtio NIC keeps SLiRP for management with its default route at metric 4096, so it is not an uplink ([design](../docs/design-rocm-ernic-nics.md)). A fleet NIC's driver and IDs (`bnxt_en` and so on) can't be reproduced in a VM; `shape-diff` against a fleet profile still shows them.
  - netem loses and reorders at random, so `xtcp2-golden diff` doesn't compare the columns seen to vary between captures (`goldenrec.lossyColumns`: dsack_dups, reord_seen, rwnd_limited, probes, delivery_rate_app_limited, idiag_retrans, dctcp alpha, reordering, listener drops, rqueue and receive memory, and the RTO group: total_rto, its recoveries and time, rehash) in rows of `golden-bulk-a/b` (`goldenrec.DefaultLossyNetns`). Their other columns, such as total_retrans and bytes_received, are compared, and `coverage.json` still requires the loss counters populated.
  - The ionic echo transfers' rows (in `golden-ernic-b`, or out of ionic0) skip the same columns plus the servers' total_retrans and bytes_retrans (`goldenrec.DefaultFaultNetns`, `DefaultFaultEgress`): the drops are exact per frame, but which segments they hit depends on timing. The one-way sequence flow's rows (`golden-ernic-c/d`) are compared but for rwnd_limited, which follows how fast the discarding server reads (`goldenrec.DefaultSeqNetns`).
  - After the guest's checks the runner powers the VM off and stops the rocm-ernic servers cleanly, so each prints its fault report. `ernic-oracle` (`nix/ernic/oracle.nix`, `checks.ernic-oracle`) compares each report with the guest's counters (`GOLDEN_ERNIC_COUNTERS` on the console), and the frames each emulated NIC sent or delivered with the `tcp_info_segs_out` / `segs_in` xtcp2 recorded, which must be exactly equal. The server logs go to `<transcript>.ernic/`; `ERNIC_PCAP=<bridge or TAP>` also records that interface's frames there.
  - `ROW <name> <category> PASS|FAIL` lines on the console check the pairs: a row per algorithm and family, the info structs, the options, loss only where netem is, the state counts, and pmtu/snd_mss per pair.
  - The netem rows check xtcp2 against the kernel: `netem_retrans_a`/`_b` require the sum of `total_retrans` in each namespace to equal its `TcpRetransSegs` (`nstat`), and `netem_kernel_agrees` each bulk client's to equal `ss`'s. `bulk_dctcp_ecn` requires the dctcp bulk client to keep dctcp: golden-bulk-a sets `net.ipv4.tcp_ecn_fallback=0`, so a SYN netem drops is resent with ECN and dctcp does not fall back to dctcp-reno.
  - Idle sockets use `-keepalive 1h`: with Go's default of 15 s a poll could catch a keepalive probe before its ACK, which inet_diag reports as a retransmit.
  - The runner keeps xtcp2's second poll, uploaded as its own object. The first poll is immediate and can miss a namespace whose netlink socket is still opening.
  - Each container's rows must match `ss -Htan` (both families). Its Go listeners on `0.0.0.0` are dual-stack (`AF_INET6`), as are the connections they accept, whose IPv4 peers read `::ffff:a.b.c.d`.
  - The runner scrubs it into `pkg/xtcp/testdata/golden/<guest kernel>/`: `records.parquet`, `records.jsonl` (normalized, for review) and `manifest.json`.
  - The raw object stays in a temporary directory. Run from the repo root; `--out DIR`, `--timeout SECONDS`.
- `checks.golden-records` checks each fixture: the JSONL matches the Parquet file, every address is documentation, loopback or unspecified, the hostname is a placeholder, and the manifest's row count is right.
- Coverage: `pkg/xtcp/testdata/golden/coverage.json` lists what every fixture must exercise, and `check` fails a fixture that falls short. A workload change can't quietly stop populating a column.
  - `populated`: columns nonzero in at least one row. `values`: values a listed column must take. `families` and `kinds`: rows per family and kind of namespace.
  - A value `@manifest.KEY` stands for the list under `KEY` in the fixture's `manifest.json`, so a requirement can follow the guest kernel (e.g. every congestion algorithm it offers).
  - Widen it with the workload: add the requirement first and watch `check` fail, then recapture.
- `nix build .#xtcp2-golden` builds the tool:
  - `xtcp2-golden diff [-columns RE] GOLDEN CANDIDATE` exits 0 when equal, 1 on differences (at most 50 printed), and 2 on error.
  - `scrub`, `normalize` and `check` are the runner's steps.
  - `xtcp2-golden profile CAPTURE` prints a capture's shape as JSON: per column, its class, how many rows are nonzero and how many distinct values there are (`64+` past 64); the value set of enum columns; rows per family and per kind of namespace (container, host, docker, anon, named). It records no identity: values are listed only for the columns `profileListed` (`pkg/goldenrec/profile.go`) allows, such as socket states and options, congestion control and NIC driver; ASNs, uids, container names and the like are only counted.
  - `xtcp2-golden shape-diff A B` compares the shapes of two captures, each a `.parquet` file or a profile `.json`, for captures whose workloads differ, such as a real host's against the fixture. It ignores row counts and how many distinct values a column has, and reports a column populated on one side only, an enum value seen on one side only, a column or family or kind of namespace missing on one side, and an empty capture. Exit codes as `diff`.
- Run-to-run noise doesn't count as a difference:
  - timestamps, cookies, inodes and ephemeral ports;
  - RTTs and counters, which compare only as zero or nonzero;
  - addresses, which compare only by kind (a v4-mapped `::ffff:a.b.c.d` takes its IPv4 address's documentation number, written `::ffff:192.0.2.N`);
  - namespace names that change per run: `netns:[inode]` and Docker's 12-hex sandbox names compare only by kind.
- Column classes are in `pkg/goldenrec/classes.go`. Recapture after a schema change: a new `ParquetRow` column fails `TestGoldenClassesComplete` until it is classified, and `check` rejects the old fixture as schema drift.

## Link-monitor verification

Run the focused monitor checks with one target:

```sh
nix build path:.#test-linkmonitor -L
```

Use `path:.` during development to include untracked implementation and Nix
files. Once files are tracked, `nix build .#test-linkmonitor -L` also works.
Nix builds missing results and reuses successful cached results for the same
inputs. Any failing check fails the aggregate.

The targets are defined in [tests/linkmonitor.nix](tests/linkmonitor.nix):

| Target | Scope |
|---|---|
| `test-linkmonitor-unit` | Complete command, `pkg/linkmonitor/...`, `pkg/nlconn` and `pkg/xtcpnl` suites with CGO disabled |
| `test-linkmonitor-race` | Same packages with CGO and the race detector |
| `test-linkmonitor-vet` | Go vet over both package trees |
| `test-linkmonitor-lint` | Existing comprehensive lint policy over both package trees |
| `test-linkmonitor-format` | Gofmt verification of both package trees |
| `test-linkmonitor-replay` | All 40 link-state kernel/scenario fixture combinations; no skips |
| `test-linkmonitor-fuzz` | One 30-second session, two workers, per `fuzzTargets` entry |
| `test-linkmonitor-rdma-abi` | Go-native RDMA ABI guard: `nix/tests/linkmonitor-abi.c` against the pinned uapi and rdma-core headers must match the committed layout, then `TestABILayout` |
| `test-linkmonitor-parse-guards` | Go-native RDMA parsing rules: no package of go-link-monitor or pkg/linkmonitor has cgo files under any build tag (R4-T02), no bounds check outside the length hint in each listed decoder file (`bce.txt`), the `-m` report (`escape.txt`), zero-allocation and manifest tests |
| `test-linkmonitor-rdma-capture` | Go-native RDMA capture tooling: the `rdmacapture` redaction and manifest tests, a dry run of `rdma-native-capture` through `rdma-capture-manifest` with no real value left, `TestCaptureManifests` on the result, and a tampered copy that must fail verify |
| `test-linkmonitor-docs` | Monitor documentation links, metric references and tracker consistency; checker regression tests |
| `test-linkmonitor-rdma-unit` | Full monitor suite with `CGO_ENABLED=0`, then race tests (cgo only for the race detector), RDMA fuzzing and benchmarks |
| `test-linkmonitor-rdma-lint` | Vet, including the VM tags, and unchanged comprehensive lint policy |
| `test-linkmonitor-rdma-runtime` | Test tooling only: the uapi constant header check and libibmad's PortInfo decoder, which rdmacaps' decode is checked against |
| `test-linkmonitor-rdma-build` | Public-library smoke executable and the VM test binaries, none with `NEEDED` entries; every remaining tag combination builds with `CGO_ENABLED=0`; explicit missing-sysfs diagnostics with continued host publication |
| `test-linkmonitor-command` | The single `CGO_ENABLED=0` executable (`go-link-monitor-core` is an alias): help/version, no `NEEDED` entries, no rdma-core and no source tree in its closure (`share/go-link-monitor/source.txt` names the source without referencing it), binary and closure sizes, clean-environment live HTTP/host metrics, signals, shutdown/restart and command tests |
| `test-linkmonitor-embedding` | Actual xtcp collector coexistence, repeated embedding races, xtcp unit/vet/lint and compiled disposable guest tests; xtcp's `TestLinkMonitorOnDemandScrape` needs `/sys`, so it skips in the sandbox and the guest runs it |

The aggregate compiles the embedding guest test executables but does not boot a
VM. Execute the disposable integration gate separately:

```sh
nix run path:.#test-linkmonitor-embedding-vm -- --accel=auto
```

`auto` tries KVM and falls back to QEMU software emulation. Use `--accel=tcg`
to force software execution or `--accel=kvm` to require acceleration. The runner
has a 15-minute deadline, isolates temporary files, preserves its serial log
and artifact paths, and requires the guest success sentinel.
Missing KVM never counts as a passing skipped integration test. The guest tests
real veth events, classification exclusion, test-only eligible inventory,
missed-event recovery, baseline ownership and restart in disposable namespaces,
and runs xtcp's on-demand scrape test against the guest's sysfs.
No host network changes or physical/RDMA hardware claims are involved.

The four RDMA targets and executable gate are defined in `tests/linkmonitor-rdma.nix`.
Since R4-T02 (cmd/go-link-monitor/GO-NATIVE-RDMA-IMPLEMENTATION-PLAN.md) every
build is `CGO_ENABLED=0`: RDMA events come from rtnetlink and the NLDEV
monitor, and InfiniBand PortInfo from a native umad exchange, so no binary
links libibverbs or libibumad. rdma-core from the existing nixpkgs lock
remains as test tooling only (the uapi header check, libibmad's PortInfo
decoder, and `rdma`/`ibv_devinfo` in the VM guests). The build output
contains the smoke executable and the VM test binaries. Device enumeration
opens no HCA contexts and explicitly does not count as hardware validation.
The unit target adds capability fuzzing, repeated races and cached-counter
benchmarks. These software checks send no real management packets.

### Monitor performance measurements

`test-linkmonitor-performance` is included in the monitor aggregate.
It builds the `CGO_ENABLED=0` benchmark executables and checks equivalence, synthetic
lifecycle behavior, races, benchmark probes and report validation with pinned
tools. Build caching applies to these correctness checks and executables.

The repeatable performance commands are assembled in
[tests/linkmonitor-perf](tests/linkmonitor-perf), while the compiled artifact
remains the cached `test-linkmonitor-performance` leaf:

| Command | Purpose |
|---|---|
| `nix run path:.#bench-linkmonitor-smoke` | Short runner wiring check; evidence is explicitly smoke-only |
| `nix run path:.#bench-linkmonitor` | Ten-repetition microbenchmarks and the bounded synthetic scenario matrix |
| `nix run path:.#bench-linkmonitor-soak` | Fresh ten-minute warmed large-schema profiles and resource samples |
| `nix run path:.#bench-linkmonitor-rdma-native -- --output DIR` | Go-native RDMA benchmarks: the native decoders, event path, netlink receive, umad codec and exchange, and the existing rtnetlink decoder baseline, with `-count=10`, CPU and heap `pprof -top`, and `benchstat`; `--baseline DIR` compares the event path and umad exchange with the committed cgo output of an earlier run (the cgo backends were removed in R4-T02); `--smoke` checks the wiring, and `nix build path:.#test-linkmonitor-rdma-native-bench` gates it |
| `nix run path:.#bench-linkmonitor-startup -- --output DIR LABEL=BINARY...` | Start-up of whole `go-link-monitor` builds, e.g. this tree against an earlier revision's package: exec to the first healthy `/metrics` reply, `-version` to exit and RSS at ready, alternating runs (`--count`, default 20), compared with `benchstat`. The monitor's logs are not kept, since they name host interfaces |
| `nix run path:.#siege-linkmonitor -- --url URL --output DIR` | External Siege load: 90% `/metrics`, 5% `/healthz`, 5% `/readyz` |
| `nix run path:.#profile-linkmonitor -- --url URL --output DIR --profile` | Capture and validate endpoint CPU/heap/block/mutex pprof data |
| `nix run path:.#pgo-linkmonitor -- --profile CPU.pprof --output BIN` | Build with pinned Go profile-guided optimization |
| `nix run path:.#compare-linkmonitor-pgo -- BASE.txt PGO.txt` | Compare identical benchmark outputs with `benchstat` |

The benchmark runners accept `--output DIR`; use a new directory for each run.
Other tools have their own output contracts: PGO writes a binary, while the
comparison tool takes two existing benchmark files. Nix caches compilation
and correctness checks, but measurement results are
written to the requested directory outside the store. The ten-minute soak uses
256 ports, 64 fields, one scraper and a 15-second cadence so RSS/thread
plateaus are measurable on the shared host. The 256-port/1,024-field case and
ten-scraper slow/disconnected cases remain in the bounded diagnostic matrix;
ten concurrent 524,288-sample gathers exceed this host's memory budget.

Run fresh measurements separately, without other builds or tests:

```sh
nix run path:.#bench-linkmonitor -- --output /tmp/linkmonitor-baseline
```

The output directory must not exist. The default is a unique temporary directory.
The runner uses ten one-second microbenchmark repetitions, a separate warmup,
and sequential synthetic scenarios with five-second warmup and thirty-second
measurement. `--gomaxprocs` defaults to at most four permitted CPUs; affinity is
recorded, not changed. `--smoke` exercises the runner but produces **smoke-only**
evidence. `--baseline /path/to/previous` requires a compatible completed manifest
and runs the pinned benchstat comparison. Raw logs, per-command provenance,
CPU/resource summaries, scenario reports and benchstat variance are retained.
Incorrect metrics, failed tests and incomplete execution leave an incomplete
manifest and return nonzero. A scenario that has not populated its full schema
after warmup is retained as `capacity-limited`, with present/expected counts;
this can reflect cold-start cost or host contention, not just steady-state
capacity. Its latency is not an equal-size steady-state comparison. Benchstat
compares the fully populated microbenchmarks only. P09-T02 investigates these
limitations rather than the runner silently dropping the workload.
Individual latency probes and final reconciliation have five-minute safety
bounds within the ten-minute scenario timeout. Actual elapsed time is reported; this is not a
recovery-latency service-level objective. Recovery must still produce a fresh
complete reconciliation and the exact expected link count.

These are synthetic source measurements, not physical Ethernet, RoCE or
InfiniBand latency. The umad exchange benchmark runs the native transport over
a socketpair fake device; it performs no management I/O.
P09-T02 retains detailed profiles, syscall accounting and ten-minute soaks.

For root-only live-netlink tests and reproducible kernel evidence, run the
privileged disposable guest:

```sh
nix run path:.#test-linkmonitor-performance-vm            # ~/.cache/xtcp2-vm/linkmonitor-performance/<UTC>
nix run path:.#test-linkmonitor-performance-vm -- DIR     # or into DIR, e.g. to promote with --from DIR/linkmonitor-performance
```

The guest reuses the cached `test-linkmonitor-performance` artifact, boots with
four CPUs and 4 GiB of memory, captures rtnetlink traffic through `nlmon0`,
runs the live tests and representative benchmarks as root, and returns a
compressed evidence bundle containing the serial log, benchmark output, CPU /
heap / block / mutex profiles and `netlink.pcap`, plus the go-native RDMA
native benchmarks from `bench-linkmonitor-rdma-native --native` in `rdma-native/`. The bundle is
unpacked as `linkmonitor-performance/` beside `serial.log`. Pass `--accel=tcg`
when KVM is unavailable. Each benchmark runs for the guest's default 5 s:
`LINKMONITOR_BENCHTIME` is read inside the guest, and the host's environment
does not reach it. `checks.vm-linkmonitor-performance` is the same guest as a
cached check: it proves the live tests pass and every benchmark and profile
completes, and its timings are evidence of that build, not a fresh
measurement. For a measurement, run the app on a quiet host.

Build the standalone artifact:

```sh
nix build path:.#go-link-monitor       # CGO_ENABLED=0, RDMA events from netlink
nix build path:.#go-link-monitor-core  # an alias of the same package
```

It installs `bin/go-link-monitor`; `nix run path:.#go-link-monitor -- -help`
prints the flags without opening devices or baseline files. The package retains
its source provenance under `share/go-link-monitor`. The standalone package
does not change the cgo configuration of xtcp2. The embedded-monitor service
and OCI behavior have separate integration targets described above. Remaining
netclass metadata coverage and physical RDMA validation are tracked in the
monitor STATUS.

`checks.vm-linkmonitor-rdma`, or by hand `nix run path:.#test-linkmonitor-rdma-vm`, uses the existing microVM
constructor and lifecycle runner for software RoCE discovery/association,
the netlink event source against recorded expectations, denied uverbs access,
deletion/recreation, native umad, and a strace check that the monitor opens no
libibverbs, libibumad or provider library. It requires
accessible `/dev/kvm`; the app (not the check, whose sandbox has its own
network namespace) also needs the standard microVM console ports free. Each
step's sentinel must appear, and the guest's netlink recordings are kept as
`nlrecord/` in the evidence. It is outside the focused monitor
aggregate. Missing KVM is unverified, not pass.
Physical InfiniBand capability validation remains separate. Production device classification still excludes virtual links.

The opt-in `nix run path:.#test-linkmonitor-ionic-vm` boots a qemu-vm.nix guest
with the `rocm-ernic` flake input's `nixosModules.ernic-guest`, under its
`ernic-run` wrapper, so the in-tree `ionic` and `ionic_rdma` drivers bind to an
emulated AMD Pensando NIC. It needs `/dev/kvm` and no console ports. Hot-unplug
is a guest PCI remove and rescan: QMP `device_del` of the vfio-user device aborts
QEMU 11.0.2 (`memory_region_del_subregion` assertion). `--promote` copies the
recorded netlink fixtures into the linuxio testdata. Try a local rocm-ernic
checkout with `--override-input rocm-ernic path:$HOME/Downloads/rocm-ernic`.

### Guest tests as checks

The serial-console guest tests are also flake checks, built by
`nix/microvms/mkVmCheck.nix`: the guest runs inside the build sandbox with
`/dev/kvm` (`requiredSystemFeatures = [ "kvm" ]`), the result keeps
`serial.log` (terminal escapes stripped) and `summary.txt`, and a pass is
cached by its inputs, so a rerun with nothing changed boots nothing:

```sh
nix build --no-link -L -j1 path:.#checks.x86_64-linux.vm-all   # one guest at a time
nix build -L path:.#checks.x86_64-linux.vm-linkmonitor-ionic -o result-vm-ionic
cat result-vm-ionic/summary.txt
```

| check | guest |
|---|---|
| `vm-goip-argv-paths` | `/ip/...` paths against `goip` and `ip` |
| `vm-linkmonitor-embedding` | the embedding API, in-process and in xtcp2 |
| `vm-linkmonitor-ionic` | the real ionic/ionic_rdma drivers on rocm-ernic |
| `vm-linkmonitor-ionic-faults` | rocm-ernic fault injection through a TAP |
| `vm-linkmonitor-rdma` | software RoCE (rxe) on the microVM constructor; netlink recordings in `nlrecord/` |
| `vm-linkmonitor-performance` | root-only live tests, benchmarks, profiles and an nlmon pcap, unpacked as `linkmonitor-performance/` |
| `vm-xtcp2-linkmonitor` | the real xtcp2 NixOS unit with the monitor on by default: paths, baseline modes, persistence across restart, `systemctl reload`, a missing link on `/metrics`, a corrupt baseline degrading, clean stop |
| `vm-xtcp2-scrape-auth` | vmagent scraping xtcp2 with a raw read token: 401 without it, 403 on pprof, healthcheck, token rotation without a vmagent restart |
| `vm-xtcp2-ip-listen` | `/ip` on a loopback listener of its own: no token there, gone from the Prometheus listener, bound on 127.0.0.1 only, a `route_localnet` neighbour closed |

`vm-all` builds all nine. The fault run's TAP needs `/dev/net/tun`, which a
build sandbox has only when the builder sets `extra-sandbox-paths =
[ "/dev/net/tun?" ]` (host `l` does); without it the check fails with
`VM_CHECK_NO_TUN`. A failing check prints the log's last 60 lines;
`--keep-failed` keeps the tree.

`nix run path:.#test-<name>-vm -- [--accel=auto|kvm|tcg] [--keep=N]` runs
the same guest outside the sandbox (TCG where supported), keeps the last N runs (default
5) under `~/.cache/xtcp2-vm/<name>/` and prints only the summary, plus the
log's tail on a failure. `test-linkmonitor-ionic-vm` adds `--capture`,
`--promote` and `--dry-run`, which write into the checkout.
`test-linkmonitor-performance-vm` also takes a `DIR` in place of the cache.
`checks.vm-check-runner` covers the runner itself with stand-in guests, and
`checks.vm-linkmonitor-performance-bundle` the performance guest's bundle
check.
`checks.microvm-lifecycle-x86_64` (the xtcp2 self-test microVM) also requires
`kvm` and keeps `summary.txt`, `serial.log` and `qemu.log` in its result.

Individual gate example:

```sh
nix build path:.#test-linkmonitor-race -L --out-link result-linkmonitor-race
cat result-linkmonitor-race/check.log
```

The aggregate exposes logs under `result/test-linkmonitor-*/`. Each check
retains its command, tool version, build environment, kernel identity and
immutable source paths. Tests use pinned tools and vendored dependencies;
the live netlink tests perform read-only queries in the build namespace.
See [VALIDATION.md](../cmd/go-link-monitor/VALIDATION.md) for detailed evidence
formats and coverage limits.

The aggregate is also registered as `checks.x86_64-linux.test-linkmonitor`.
It does not include the separate Nix formatting/static-analysis targets. To
run the monitor suite and those three checks together:

```sh
nix build path:.#test-linkmonitor \
  path:.#checks.x86_64-linux.nix-fmt \
  path:.#checks.x86_64-linux.deadnix \
  path:.#checks.x86_64-linux.statix -L
```

`nix flake check path:. -L` runs every registered repository check, including
the monitor aggregate and those Nix policy checks. It is broader than the
focused monitor suite, and it includes the `vm-*` guest checks, which boot
as many guests at once as `max-jobs` allows; add `-j1` for one at a time.

## Module map and keeping this guide current

| Module | Responsibility |
|---|---|
| [../flake.nix](../flake.nix) | Inputs, supported system, public outputs, and overlay |
| [default.nix](default.nix) | Export names, package/app/check wiring, `integration-all` membership |
| [versions.nix](versions.nix), [packages.nix](packages.nix), [devshell.nix](devshell.nix) | Tool versions, developer tools, and shell helpers |
| [scripts/fuzz-all.bash](scripts/fuzz-all.bash) | `fuzz-all`: discover and fuzz every Go fuzz target (dev shell and CI) |
| [binaries.nix](binaries.nix), [containers/default.nix](containers/default.nix) | Binary and OCI flavor generation |
| [lib/goSource.nix](lib/goSource.nix), [lib/goModules.nix](lib/goModules.nix) | Source filtering and vendored dependency preparation |
| [checks/default.nix](checks/default.nix) | Static audits, lint tiers, and host harness checks |
| [tests/default.nix](tests/default.nix) | Go, flavor, package, metadata, and monitor test derivations |
| [tests/linkmonitor.nix](tests/linkmonitor.nix), [tests/linkmonitor-rdma.nix](tests/linkmonitor-rdma.nix) | Focused monitor aggregate and native-RDMA gates |
| [tests/linkmonitor-perf/default.nix](tests/linkmonitor-perf/default.nix) | Fresh performance measurement apps |
| [microvms/default.nix](microvms/default.nix), [microvms/mkVm.nix](microvms/mkVm.nix), [microvms/lib.nix](microvms/lib.nix) | Guest flavors, construction, lifecycle/capture/soak runners |
| [microvms/mkVmCheck.nix](microvms/mkVmCheck.nix) | Shared cached guest-check and fresh-runner framework |
| [modules/xtcp2-service.nix](modules/xtcp2-service.nix) | Daemon NixOS service configuration used in guests |
| [modules/broker-server.nix](modules/broker-server.nix), [modules/garage-bucket-bootstrap.nix](modules/garage-bucket-bootstrap.nix), [modules/pyroscope-server.nix](modules/pyroscope-server.nix) | Guest broker, S3 bootstrap, and profiling services |
| [protos/default.nix](protos/default.nix), [quality-report/default.nix](quality-report/default.nix), [ipmeta-bootstrap/default.nix](ipmeta-bootstrap/default.nix) | Code generation, quality reporting, and bootstrap artifacts |

Most `modules/` files are imported directly by the Nix implementation. The
experimental kernel patch module is also exported as
`nixosModules.inet-diag-all-netns`. Consult each file's options/arguments when
reusing it.

When adding a target, update its workflow table and the relevant suite membership
description here. Use the three `nix eval ... --apply builtins.attrNames`
commands above to compare **actual exports**, including generated flavor names,
with the guide. Keep build-only runners, cached checks, fresh measurements, and
fixture-writing commands distinct. Record executed VM evidence in
[VM-CHECKS-STATUS.md](VM-CHECKS-STATUS.md); keep detailed testing methodology in
[integration testing](../docs/integration-testing.md) and
[stability testing](../docs/stability-testing.md).
