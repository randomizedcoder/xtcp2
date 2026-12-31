# nix/devshell.nix
#
# Developer environment. `nix develop` lands here.
#
# Goals:
#   - Every contributor tool already on PATH (Go, buf, golangci-lint, gosec,
#     qemu, expect, etc.)
#   - Helper commands (regen-protos, lint-quick, lint, lint-comprehensive,
#     lint-fix, lint-new) discoverable via `xtcp2-help` in the shell.
#   - No magic env vars — keep the shell predictable.
#
# Those helpers used to be bash functions defined in the shellHook below. They
# are now writeShellApplication packages on `packages`, because a shellHook
# function is never shellcheck'd — writeShellApplication's build-time check is
# the only shell linting in this repo — and it is unreachable from anywhere
# but an interactive `nix develop`. The shellHook is down to one export and
# one call as a result.
#
# On macOS (nix/darwin.nix) the shell is the portable subset: the Go, lint and
# protobuf tools, regen-protos and fuzz-all. The Linux-only tools (iproute2,
# tracers, microvm stack) and the five lint tiers stay on Linux; the tiers compare
# against a baseline measured there.
#
{ pkgs }:

let
  packages = import ./packages.nix { inherit pkgs; };
  isDarwin = pkgs.stdenv.hostPlatform.isDarwin;
  # Same generator as `nix run .#regen-protos` — a single offline, nix-pinned
  # implementation so the dev-shell helper and the flake app can't drift. The
  # derivation is already named regen-protos, so putting it on `packages` puts
  # the command on PATH directly; the shell function that used to wrap it was
  # pure indirection.
  regenProtos = import ./protos/buf-generate.nix { inherit pkgs; };
  # The five golangci-lint tiers, shared verbatim with nix/default.nix's
  # `packages` so the shell and the flake cannot drift.
  lintTiers = import ./lint-tiers.nix { inherit pkgs; };
  # Every Go fuzz target, found by `go test -list` (FP-7). Shared with
  # `nix run .#fuzz-all` and checks.test-fuzz-all (nix/fuzz-all.nix).
  fuzzAll = (import ./fuzz-all.nix { inherit pkgs; }).script;

  # Shell-entry banner. A writeShellApplication rather than a shellHook
  # function so its (admittedly trivial) bash is shellcheck'd like everything
  # else, and so `xtcp2-help` still resolves after the user runs `exec bash`.
  xtcp2Help = pkgs.writeShellApplication {
    name = "xtcp2-help";
    runtimeInputs = [ pkgs.coreutils ]; # cat
    text = ''
      cat <<'EOF'

      xtcp2 dev shell
      ===============
      Build:
        nix build .#xtcp2                       Build the main binary
        nix build .#xtcp2-all                   Build every cmd/* binary
        nix build .#oci-xtcp2                   Build the scratch OCI image

      Protos:
        regen-protos                            Re-run `buf generate` (needs network)
        buf lint                                Proto lint (fetches module deps)

      Static analysis (fix issues, do not ignore):
        lint-quick                              Tier 0  (~90s, pre-commit)
        lint                                    Tier 1  (~2min, CI gating)
        lint-comprehensive                      Tier 2  (~10min, ratchet-gated)
        lint-fix                                Apply auto-fixable findings
        lint-new                                Lint only the diff since HEAD~1
                                                All five take relative config
                                                paths, so they must run from the
                                                repo root; they exit 2 otherwise.

      Quality report (every tier + audits, aggregated):
        nix run .#quality-report                Print the latest report to stdout
        nix run .#update-quality-report         Refresh docs/quality-report.md
        nix build .#quality-report              Build the report artifact (result/)
        nix run .#lint-fix-one -- <linter>      Auto-fix one linter at a time

      Lint ratchet (the one check that is green at baseline, so its red means a
      regression landed rather than inherited debt):
        nix build .#checks.x86_64-linux.lint-baseline
                                                Diff every tier against
                                                docs/lint-baseline.txt. Fails
                                                only when a GATED tier gains a
                                                finding; Tier 1 and 2 print as
                                                advisory until a phase empties
                                                them.
        nix run .#update-lint-baseline          Regenerate docs/lint-baseline.txt.
                                                Not doable by hand: the tier
                                                configs use vendor mode and there
                                                is no committed vendor/ tree, so
                                                golangci-lint only runs inside
                                                the Nix sandbox.

      Tests:
        go test ./...                           Unit tests
        go test -tags 'enrich_asn enrich_locality' ./pkg/xtcp/ ./cmd/xtcp2/
                                                The gated enrichers. Untagged runs
                                                skip enrich_{asn,locality}.go
                                                entirely, so their tests never
                                                compile without this.
                                                Same for dest_* — see
                                                nix/tests/go-test-flavors.nix,
                                                which nix flake check runs for you.
        nix build .#test-microvm-lifecycle-x86_64
                                                Boot xtcp2 in a VM and verify.
                                                (NOT .#tests.microvm-lifecycle —
                                                flake.nix does not export `tests`,
                                                so that name has never resolved.)

      Fuzzing:
        fuzz-all                                Fuzz every Fuzz* target in turn
                                                (FUZZTIME=10s per target; set
                                                FUZZ_FILTER=<regex> to pick some;
                                                also nix run .#fuzz-all)
        nix build .#checks.x86_64-linux.test-fuzz-all
                                                The same, sandboxed, 10 s each

      Nix:
        nix flake check                         Tier 0+1 lint + all custom audits
        nixfmt --check **/*.nix                 Verify nix formatting

      Red-team harness (vagrant/, docs/redteam-plan.md):
        nix run .#redteam-rt-1-1               Boot the Ubuntu+Docker victim VM and
                                              attack it (harness host only: KVM,
                                              libvirtd, network)
        nix run .#redteam-destroy              Tear the VMs down
        make redteam-lint                      shellcheck the harness tree

      EOF
    '';
  };

  # The macOS banner: what this shell can and cannot do on a Mac.
  xtcp2HelpDarwin = pkgs.writeShellApplication {
    name = "xtcp2-help";
    runtimeInputs = [ pkgs.coreutils ]; # cat
    text = ''
      cat <<'EOF'

      xtcp2 dev shell (macOS)
      ========================
      The macOS slice of the flake (nix/darwin.nix). The Linux surface —
      microvms, OCI images, iproute2/ss, the lint tiers — is not built here.

      Build:
        nix build .#xtcp2-mac                   Build the macOS TCP collector
        go build ./cmd/xtcp2-mac               The same, without nix

      Run it (the kernel hides the PCB list from unprivileged callers on
      macOS 27, so live collection needs sudo):
        sudo ./result/bin/xtcp2-mac -count 1
        ./result/bin/xtcp2-mac -replay capture.bin   Decode a capture, no root
        ./result/bin/xtcp2-mac -layout                Print the struct layout

      Tests:
        go test ./pkg/bsdtcp/... ./cmd/xtcp2-mac/...
        nix flake check                         Unit tests, C-vs-Go layout oracle

      Protos:
        regen-protos                            Re-run `buf generate` (needs network)

      Nix:
        nixfmt --check **/*.nix                 Verify nix formatting

      Fuzzing:
        fuzz-all                                Every Fuzz* target, 10 s each

      Design: docs/design-macos-tcp-collection.md

      EOF
    '';
  };
in
pkgs.mkShell {
  name = "xtcp2-dev";

  packages =
    if isDarwin then
      packages.nativeBuildInputs
      ++ packages.buildInputs
      ++ packages.devTools
      ++ [
        regenProtos
        xtcp2HelpDarwin
        fuzzAll
      ]
    else
      packages.allDevPackages
      ++ lintTiers.all
      ++ [
        regenProtos
        xtcp2Help
        fuzzAll
      ];

  shellHook = ''
    export CGO_ENABLED=0
    # Resolves from PATH (the xtcp2Help package), not as a shell function.
    xtcp2-help
  '';
}
