#!/usr/bin/env bash
# vagrant/lib/tests/run.sh — run every offline lib test (no VM, no /dev/kvm).
# Each *_test.sh is its own bash process emitting TAP; this exits 1 if any
# file fails. Run from anywhere:
#   bash vagrant/lib/tests/run.sh
# or hermetically: nix build .#checks.x86_64-linux.redteam-lib-test
set -euo pipefail

dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
failed=0
for t in "$dir"/*_test.sh; do
  echo "# $(basename "$t")"
  if ! bash "$t"; then
    echo "# FAILED: $(basename "$t")"
    failed=1
  fi
done
if [ "$failed" -ne 0 ]; then
  echo "redteam-lib-test: FAIL"
  exit 1
fi
echo "redteam-lib-test: OK"
