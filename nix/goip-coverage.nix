# nix/goip-coverage.nix
#
# `nix run .#goip-coverage` from a checkout: measures internal/goip's unit-test
# statement coverage and writes it, by object, into the coverage block of
# docs/netlink/coverage-status.md, refreshing the static tables beside it
# (tools/goipcov).
#
# Coverage is runtime, not static: `go test -coverprofile` records the
# statements that ran, including those reached through goip's dispatcher, the
# table tests and the parity harness's offline rows, which an AST walk of the
# test files cannot see. -coverpkg instruments internal/goip/... from every
# test binary, so internal/goipparity's offline replays count too; a block
# that two binaries share counts once (tools/goipcov readProfile).
#
# Not a check: it runs the full goip test suite, and its result changes with
# every test added. The static tables are checked (test-goipcov-table).
{ pkgs }:

pkgs.writeShellApplication {
  name = "xtcp2-goip-coverage";
  runtimeInputs = with pkgs; [
    coreutils
    git
    go
  ];
  text = ''
    set -euo pipefail
    root="$(git rev-parse --show-toplevel)"
    cd "$root"
    tmp="$(mktemp -d)"
    trap 'rm -rf "''${tmp:?}"' EXIT
    # A short TMPDIR: pkg/listener's tests bind unix sockets under it, and a
    # long nix-shell TMPDIR overflows sun_path.
    export TMPDIR=/tmp
    go test -count=1 -tags goip_write \
      -coverprofile="$tmp/cover.out" \
      -coverpkg=./internal/goip/... \
      ./internal/goip/... ./internal/goipparity/...
    go run -tags goip_write ./tools/goipcov -root . -write -cover "$tmp/cover.out"
    git --no-pager diff --stat -- docs/netlink/coverage-status.md
  '';
}
