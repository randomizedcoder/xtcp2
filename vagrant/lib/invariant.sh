# vagrant/lib/invariant.sh — the RT-11 "victim still reporting" invariant.
#
# The pass criterion of every RT-11 attack (docs/redteam-plan.md RT-11): the
# work population's records keep arriving at the CATCHER within the poll
# cadence — consumed host-side, not from a daemon gauge, so a blinded or
# attacker-controlled daemon cannot forge it. The catcher file is root-owned;
# the scenario reads it via sudo.
# shellcheck shell=bash

CATCHER_FILE=/var/lib/xtcp2-catcher/records.jsonl
CATCHER_WAIT_SECS=6 # 3× the 2s poll cadence provision/victim.sh configures

# catcher_lines: number of jsonl records the daemon has delivered.
catcher_lines() {
  vm_exec_root victim "wc -l < $CATCHER_FILE 2>/dev/null || echo 0"
}

# victim_still_reporting: records arrived over the last CATCHER_WAIT_SECS.
# Shrink-aware: victim.sh caps the catcher (xtcp2-catcher-trim truncates
# records.jsonl in place), and a trim landing inside the sample window makes
# after < before. A shrink is a trim, not a stall — a stall reads
# after == before — so it retries the whole sample (up to 2 retries) rather
# than failing the invariant on the harness's own housekeeping.
victim_still_reporting() {
  local before after tries=0
  while :; do
    before="$(catcher_lines)"
    sleep "$CATCHER_WAIT_SECS"
    after="$(catcher_lines)"
    if [ "$after" -gt "$before" ]; then
      return 0
    fi
    if [ "$after" -lt "$before" ] && [ "$tries" -lt 2 ]; then
      tries=$((tries + 1))
      continue
    fi
    return 1
  done
}

# victim_still_reporting_tap: the invariant as a TAP assertion.
victim_still_reporting_tap() {
  if victim_still_reporting; then
    ok "victim still reporting (catcher grew over ${CATCHER_WAIT_SECS}s)"
  else
    not_ok "victim still reporting (catcher did not grow over ${CATCHER_WAIT_SECS}s)"
  fi
}
