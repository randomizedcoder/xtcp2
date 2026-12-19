#!/usr/bin/env bash
# tools/fuzz-long.sh — the sustained fuzz campaign (rt-8-3, task 7.3).
#
# Discovers every Go fuzz target in the tree (go test -list, so a new
# target joins the campaign the day it lands), splits the campaign time
# across them, and runs each with -fuzztime. The seeds are the in-code
# corpora the targets carry — including the VM-captured netlink pcaps
# (pkg/xtcpnl/testdata/<kernel>/…, the matrix-vm-all capture campaign).
#
# On a failing target Go writes the crasher to the package's
# testdata/fuzz/<FuzzTarget>/ — commit that file as the reproducer, pin it
# as a regression row in the target's unit tests, and keep the line in any
# red-team corpus that named the shape. This script exits 1 so the caller
# (CI, a cron, the rt-8-3 scenario) sees the failure.
#
# Environment:
#   FUZZ_SECONDS  total campaign seconds (default 7200 — the nightly's 1 h+)
#   FUZZ_MIN_PER  per-target floor seconds   (default 20)
#   FUZZ_PKGS     space-separated package import paths to restrict to
#                 (default: every package under the module)
#   FUZZ_DRY_RUN  set to list the targets and the per-target split, run none
set -euo pipefail

FUZZ_SECONDS="${FUZZ_SECONDS:-7200}"
FUZZ_MIN_PER="${FUZZ_MIN_PER:-20}"
FUZZ_PKGS="${FUZZ_PKGS:-}"
FUZZ_DRY_RUN="${FUZZ_DRY_RUN:-}"

cd "$(git rev-parse --show-toplevel)"

# --- discover: every package with at least one Fuzz target -----------------

mapfile -t all_pkgs < <(go list ./...)
# FUZZ_PKGS restricts the campaign (space-separated import paths); empty
# means every package under the module.
if [ -n "$FUZZ_PKGS" ]; then
  # shellcheck disable=SC2206
  all_pkgs=($FUZZ_PKGS)
fi
pkgs=()
targets=()
for pkg in "${all_pkgs[@]}"; do
  while IFS= read -r name; do
    pkgs+=("$pkg")
    targets+=("$name")
  done < <(go test "$pkg" -list 'Fuzz.*' -run '^$' 2>/dev/null | grep '^Fuzz' || true)
done

n=${#targets[@]}
if [ "$n" -eq 0 ]; then
  echo "fuzz-long: no fuzz targets discovered" >&2
  exit 1
fi

# --- split: the campaign time across the targets, with a floor --------------

per=$((FUZZ_SECONDS / n))
if [ "$per" -lt "$FUZZ_MIN_PER" ]; then
  per=$FUZZ_MIN_PER
fi

echo "fuzz-long: $n targets, ${per}s each ($((per * n))s of fuzzing, FUZZ_SECONDS=$FUZZ_SECONDS floor=$FUZZ_MIN_PER)"

if [ -n "$FUZZ_DRY_RUN" ]; then
  for i in "${!targets[@]}"; do
    printf '%s\t%s\n' "${pkgs[$i]}" "${targets[$i]}"
  done
  exit 0
fi

# --- run: one target at a time, fail on the first crasher -------------------

# A crasher exits non-zero AND lands in testdata/fuzz/<Target>/ (committed
# by the triage flow above). The campaign continues past a failing target
# only to collect every crasher in one run; the exit code is still 1.
fails=0
for i in "${!targets[@]}"; do
  pkg="${pkgs[$i]}"
  name="${targets[$i]}"
  echo "=== $name ($pkg, ${per}s) ==="
  if ! go test "$pkg" -run '^$' -fuzz "^${name}\$" -fuzztime "${per}s" 2>&1 | tee "/tmp/fuzz-long-${name}.log"; then
    echo "fuzz-long: $name FAILED — crasher in $pkg/testdata/fuzz/$name/ (see /tmp/fuzz-long-${name}.log)" >&2
    fails=$((fails + 1))
  fi
done

if [ "$fails" -gt 0 ]; then
  echo "fuzz-long: $fails of $n targets failed" >&2
  exit 1
fi
echo "fuzz-long: $n targets clean over $((per * n))s of fuzzing"
