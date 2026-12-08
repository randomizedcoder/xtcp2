# vagrant/lib/tests/tap.sh — the TAP helpers the offline lib tests share.
# t_ prefixed so they never collide with assert.sh's ok/not_ok under test.
# shellcheck shell=bash

T_NUM=0
T_FAIL=0

# t_check <description> <expected> <got>: one TAP line; on a mismatch, both
# values %q-quoted so whitespace and newlines show.
t_check() {
  T_NUM=$((T_NUM + 1))
  if [ "$2" = "$3" ]; then
    echo "ok $T_NUM - $1"
    return 0
  fi
  echo "not ok $T_NUM - $1"
  printf '#   expected: %q\n#   got:      %q\n' "$2" "$3"
  T_FAIL=$((T_FAIL + 1))
}

# t_done: the plan line; rc 1 if any check failed.
t_done() {
  echo "1..$T_NUM"
  [ "$T_FAIL" -eq 0 ]
}
