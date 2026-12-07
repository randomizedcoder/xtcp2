#!/usr/bin/env bash
# vagrant/lib/tests/assert_test.sh — the scenario verdict contract in
# vagrant/lib/assert.sh: TAP numbering, finish's exit code, and the
# wait_for/quiet polls with a stubbed clock (no real sleeping).
set -uo pipefail

dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=/dev/null
source "$dir/tap.sh"
ASSERT="$dir/../assert.sh"

# scenario <body>: run body in a fresh bash that has sourced assert.sh, with
# sleep advancing SECONDS instead of sleeping. Prints the output, then
# "rc=<exit code>" as the last line.
scenario() {
  local out rc
  out="$(
    bash -c '
      set -uo pipefail
      # shellcheck source=/dev/null
      source "$1"
      sleep() { SECONDS=$((SECONDS + ${1%.*})); }
      RT_EVIDENCE=/nonexistent
      XTCP2_EXPECT=CONFIRMED
      eval "$2"
    ' _ "$ASSERT" "$1" 2>&1
  )"
  rc=$?
  printf '%s\nrc=%s' "$out" "$rc"
}

last() { tail -n1 <<<"$1"; }
has() { # has <haystack> <line>: "yes" if the exact line is present
  if grep -qxF -- "$2" <<<"$1"; then echo yes; else echo no; fi
}

# positive
r="$(scenario 'ok a; ok b; finish rt-x CONFIRMED')"
t_check "finish: PASS exits 0" "rc=0" "$(last "$r")"
t_check "finish: the plan line counts both" "yes" "$(has "$r" "1..2")"
t_check "finish: the PASS line" "yes" "$(has "$r" "RESULT rt-x CONFIRMED (expected CONFIRMED): PASS")"
t_check "ok: numbered from 1" "yes" "$(has "$r" "ok 1 - a")"
r="$(scenario 'n=0; wait_for 10 "came up" bash -c "exit 0"; finish rt-x CONFIRMED')"
t_check "wait_for: immediate success is one ok" "yes" "$(has "$r" "ok 1 - came up")"

# negative
r="$(scenario 'ok a; not_ok b; finish rt-x CONFIRMED')"
t_check "finish: a failed assertion exits 1" "rc=1" "$(last "$r")"
t_check "finish: names the failure count" "yes" "$(has "$r" "RESULT rt-x CONFIRMED (expected CONFIRMED, 1 failed assertion(s)): FAIL")"
t_check "not_ok: numbered after ok" "yes" "$(has "$r" "not ok 2 - b")"
r="$(scenario 'ok a; finish rt-x BLOCKED')"
t_check "finish: the wrong outcome exits 1" "rc=1" "$(last "$r")"
r="$(scenario 'ok a; XTCP2_EXPECT=BLOCKED; finish rt-x BLOCKED')"
t_check "finish: an overridden EXPECT is honoured" "rc=0" "$(last "$r")"

# boundary
r="$(scenario 'finish rt-x CONFIRMED')"
t_check "finish: no assertions exits 0" "rc=0" "$(last "$r")"
t_check "finish: no assertions plans 1..0" "yes" "$(has "$r" "1..0")"

# corner
r="$(scenario 'wait_for 6 "never" false; echo "wf=$?"; finish rt-x CONFIRMED')"
t_check "wait_for: a timeout is one not_ok naming the wait" "yes" "$(has "$r" "not ok 1 - never (waited 6s)")"
t_check "wait_for: a timeout returns 1" "yes" "$(has "$r" "wf=1")"
t_check "wait_for: a timeout fails the scenario" "rc=1" "$(last "$r")"
r="$(scenario 'quiet 6 false; echo "q=$?"; finish rt-x CONFIRMED')"
t_check "quiet: a timeout returns 1" "yes" "$(has "$r" "q=1")"
t_check "quiet: emits no TAP line" "yes" "$(has "$r" "1..0")"
t_check "quiet: does not fail the scenario" "rc=0" "$(last "$r")"
r="$(scenario 'quiet 6 true; echo "q=$?"; finish rt-x CONFIRMED')"
t_check "quiet: success returns 0" "yes" "$(has "$r" "q=0")"

t_done
