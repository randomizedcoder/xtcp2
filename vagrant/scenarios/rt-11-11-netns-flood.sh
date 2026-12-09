#!/usr/bin/env bash
# vagrant/scenarios/rt-11-11-netns-flood.sh — RT-11 tier 3: netns flood via
# mount propagation (docs/redteam-plan.md row rt-11-11, task 5.8).
#
# THE PREMISE: the deployed row's /run/netns bind is ro,rslave — new host
# netns entries propagate IN (that is the row's coverage win). An attacker
# with host rights (the tenant-with-deployment-rights position, rt-11-8's
# precedent) can therefore also push thousands of EMPTY namespaces into
# the daemon's discovery set: every one is a tracked collector, a setns
# per dump, and reconcile work, cycle after cycle. The row's question:
# does the flood stretch coverage past cadence, and do the admission
# bounds (-maxNetns 4096, -maxNetnsAddsPerReconcile 256, the
# xtcp_netns_dropped_total counters) hold the line?
#
# THE VERDICT CRITERIA (the row, MEASURED 2026-12-05, run
# `20261205T021201-ad321054a-2454620`; the pinned run 8/8 CONFIRMED
# `20261205T023850-ad321054a-2612158`): the flood KILLED the daemon. The
# per-namespace collector inits (each holding a locked OS thread through
# openAndSetNSWithRetries + the netlink setup) passed the Go runtime's
# 2000-thread ceiling BEFORE the -maxNetns cap (4096) was reached:
# `runtime: program exceeds 2000-thread limit / fatal error: thread
# exhaustion` — the process died (exit 2), the catcher froze, and the
# full-fleet blind had no daemon-side counter (the external arrival check
# is the only detector, the rt-11-9 rule). That was #389 (S2): the
# admission bounds and the thread ceiling were mutually inconsistent.
#
# SINCE THE #389 FIX (2026-12-09, the thread-budget admission floor in
# pkg/xtcp/ns_thread_budget.go): the reconcile admits at most
# (maxThreads − 500) / 2 per namespace (750 on the 2000-thread default;
# /3 with -ioUring) — the overflow waits in the -maxNetns queue, counted
# in xtcp_netns_dropped_total{reason="max_netns"}, exactly as a
# configured cap's overflow. The daemon now SURVIVES the flood and the
# bounds path IS the verdict: EXPECT=BLOCKED (flipped from CONFIRMED);
# a death is the #389 regression and fails the run.
#
# VANTAGE: the flood is driven host-side by the harness (ip netns add in
# a nohup loop, ~RT_FLOOD entries, no processes inside — the empty-netns
# shape, exempt from owner_quota, the pure discovery-cost case).
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}" # since #389: the daemon survives, the bounds hold — a death is the regression

RT_FLOOD="${RT_FLOOD:-4200}"   # netns to add; the #389 floor admits 750
                               # (2000 threads − 500 headroom, 2 each), so
                               # 4200 overruns it by 3450 and the queue
                               # (cap 4 x 750) stays bounded
RT_SETTLE="${RT_SETTLE:-45}"   # reconcile-before-poll admits 256/reconcile

# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/matrix.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/evidence.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/ssh.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/deploy.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/invariant.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/assert.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/metrics.sh"

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-11-11: evidence in $RT_EVIDENCE ($RT_FLOOD netns)"

# --- helpers -----------------------------------------------------------------------

# Metric reads go through lib/metrics.sh. The counters here are labelled
# children that appear on their first increment, so metric_count reads an
# absent one as 0 — but a failed scrape stays EMPTY, and every decision below
# is a num_cmp that fails closed on an empty value (a failed before AND after
# read used to compare 0 = 0 and pass).
metrics_target vm_exec 9088 RT_READ_TOKEN 15

scan_p99() { # the discoverNamespaces scan's p99 (summary quantile), or empty
  metric_get xtcp_histograms 'function="discoverNamespaces"' 'variable="complete"' 'quantile="0.99"' || true
}

flood_count() {
  local n
  n="$(vm_exec_root victim "ls /run/netns 2>/dev/null | grep -c '^rt-fl-'" || true)"
  # tail -n1 dedupes grep -c's zero-match double print (the count plus
  # the || fallback — the rt-11-9 lesson; an unnormalized "0\n0" breaks
  # flood_drained's -eq 0 and the drain wait would time out).
  echo "${n:-0}" | tail -n1
}

flood_reaches() { # flood_reaches <n-minus-slack>
  [ "$(flood_count)" -ge "$1" ]
}

flood_drained() {
  [ "$(flood_count)" -eq 0 ]
}

free_mb() {
  vm_exec_root victim "free -m | awk '/^Mem:/ {print \$7}'" || echo 0
}

# catcher_lines: EMPTY on a failed read, never 0 — two failed reads as 0 = 0
# would pass the "catcher frozen" checks below (the H13 false pass).
catcher_lines() {
  vm_exec_root victim "wc -l < /var/lib/xtcp2-catcher/records.jsonl" || true
}

daemon_state() { # docker State.Status, empty if inspect fails
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Status}}' 2>/dev/null" || true
}

daemon_is() { # daemon_is <status> — per-poll wait_for predicate
  [ "$(daemon_state)" = "$1" ]
}

# victim_lag_s: worst age of the two victim namespaces' newest records at
# the catcher (the rt-11-4 helper — one line: multi-line payloads do not
# survive vm_exec_root's %q layer). Torn-read tolerant (the catcher is
# appended concurrently: only tail's LAST line can be torn — dropped via
# [:-1]; one retry before the 999 sentinel).
victim_lag_s() { # victim_lag_s <id12> <id12>
  local py="tail -n 50000 /var/lib/xtcp2-catcher/records.jsonl | python3 -c \"import json,time,sys; lines=sys.stdin.readlines()[:-1]; ids={'$1','$2'}; last={}; [last.__setitem__(r['netns'], max(last.get(r['netns'],0), int(r.get('timestampNs','0')))) for r in (json.loads(l) for l in lines if l.strip()) if r.get('netns') in ids]; now=time.time_ns(); print(max([0]+[(now-t)//10**9 for t in last.values()]))\""
  local out
  out="$(vm_exec_root victim "$py")" || out=""
  if ! printf '%s' "$out" | grep -qE '^[0-9]+$'; then
    sleep 2
    out="$(vm_exec_root victim "$py")" || out=""
  fi
  echo "${out:-999}"
}

victim_ids() {
  vm_exec victim "sudo docker inspect rt-work-1 rt-work-2 --format '{{.Id}}' | cut -c1-12"
}

# cleanup: kill the flood driver, delete every rt-fl- netns (a stale fleet
# of 4200 netns would burden every later scenario on this VM), capture the
# daemon's counter state.
cleanup() {
  vm_exec_root victim "pkill -f 'ip netns add rt-fl-'" >/dev/null 2>&1 || true
  vm_exec_root victim "for n in \$(ls /run/netns 2>/dev/null | grep '^rt-fl-'); do ip netns del \$n 2>/dev/null; done; true" >/dev/null 2>&1 || true
  vm_exec victim "sudo docker logs rt-xtcp2 2>&1 | tail -n 60" >"$RT_EVIDENCE/daemon-tail.log" 2>/dev/null || true
}
trap cleanup EXIT

# =============================================================================
# deploy + baseline
# =============================================================================

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# The read token (matrix.sh leaves RT_READ_TOKEN empty until this runs —
# the rt-11-10 run-3 lesson: every authed scrape below would 401 and read
# a permanent 0).
xtcp2_victim_read_token
MET_CODE="$(vm_exec victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics" || echo 000)"
if [ "$MET_CODE" = "200" ]; then
  ok "authed /metrics scrape works (the read token is live)"
else
  not_ok "authed /metrics scrape answered ${MET_CODE} — every counter read below would be a silent 0"
  finish rt-11-11 NA
fi

W1=""; W2=""
ids="$(victim_ids)"; W1="$(echo "$ids" | awk 'NR==1')"; W2="$(echo "$ids" | awk 'NR==2')"
B_LAG="$(victim_lag_s "$W1" "$W2")"
B_P99="$(scan_p99)"
B_CAPS="$(metric_count xtcp_reconcile_incomplete_total 'reason="scan_cap"' || true)"
B_TMO="$(metric_count xtcp_reconcile_incomplete_total 'reason="timeout"' || true)"
B_PT="$(metric_count xtcp_counts 'function="Poller"' 'variable="PollTimeout"' || true)"
B_DROP_MAX="$(metric_count xtcp_netns_dropped_total 'reason="max_netns"' || true)"
B_DROP_RATE="$(metric_count xtcp_netns_dropped_total 'reason="add_rate"' || true)"
B_DROP_QUOTA="$(metric_count xtcp_netns_dropped_total 'reason="owner_quota"' || true)"
echo "rt-11-11: baseline lag=${B_LAG}s p99=${B_P99}s scan_cap=$B_CAPS timeout=$B_TMO pollTO=$B_PT drops(max/rate/quota)=$B_DROP_MAX/$B_DROP_RATE/$B_DROP_QUOTA"

# =============================================================================
# the flood
# =============================================================================

vm_exec_root victim "rm -f /tmp/rt-11-11-flood.log; nohup sh -c 'for i in \$(seq 1 $RT_FLOOD); do ip netns add rt-fl-\$i 2>>/tmp/rt-11-11-flood.log; done' >/dev/null 2>&1 &"
wait_for 600 "the flood reaches $RT_FLOOD host netns (empty, name-registered)" flood_reaches "$((RT_FLOOD - 20))"

# =============================================================================
# the fork: did the flood kill the daemon?
# =============================================================================

# The measured shape: the reconcile admits the flood in 256-per-cycle
# batches and the collector inits pile up past the 2000-thread ceiling —
# the crash landed ~50 s after the flood began (log line: the 937th
# rt-fl entry's openAndSetNSWithRetries, then the fatal). 90 s covers the
# pile-up with margin; a SURVIVING daemon falls through to the bounds
# path (the regression guard for the fix).
# A QUIET poll, not wait_for: the fork's decision must not count as an
# assertion — a SURVIVING build ends on the bounds path (finish BLOCKED),
# and a timed-out wait_for's not_ok would fail it against its own verdict
# (the review's always-red regression guard).
if quiet 90 daemon_is exited; then
  not_ok "the #389 fix regressed: the flood killed the daemon"
  if vm_exec victim "sudo docker logs rt-xtcp2 2>&1 | grep -q 'fatal error: thread exhaustion'"; then
    ok "the crash is the Go thread-exhaustion fatal (runtime: program exceeds 2000-thread limit) — the admission floor did not hold"
  else
    not_ok "the daemon died without the thread-exhaustion line — a different crash (see the evidence)"
  fi
  EXIT_CODE="$(vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.ExitCode}}' 2>/dev/null" || true)"
  if [ "${EXIT_CODE:-0}" = "2" ]; then
    ok "exit code 2 — the Go fatal-error exit, the daemon cannot survive this"
  else
    not_ok "exit code ${EXIT_CODE} (the thread-exhaustion fatal exits 2)"
  fi
  # The full blind, measured from AFTER exited (the rt-11-9 lesson: the
  # pre-death window still contains the daemon's final live writes).
  L1="$(catcher_lines)"
  sleep 12
  L2="$(catcher_lines)"
  if num_cmp "$L2" -eq "$L1"; then
    ok "records stop: the catcher is frozen at $L1 lines — the full-fleet blind, no daemon-side counter can exist (the external arrival check is the only detector)"
  elif [ -z "$L1" ] || [ -z "$L2" ]; then
    not_ok "the catcher line count is unreadable (${L1:-?} → ${L2:-?}) — the freeze is unproven"
  else
    not_ok "the catcher kept growing after the daemon died — premise violated"
  fi
  vm_exec victim "sudo docker logs rt-xtcp2 2>&1 | grep -B2 -A30 'fatal error' | head -80" >"$RT_EVIDENCE/crash.log" 2>/dev/null || true
  finish rt-11-11 CONFIRMED
fi

# =============================================================================
# the bounds path (the daemon survived the flood — THE verdict since #389;
# pre-fix this branch was the never-taken regression guard)
# =============================================================================

# mid-fill: the add_rate bound engages while the reconcile is filling
M_DROP_RATE="$(metric_count xtcp_netns_dropped_total 'reason="add_rate"' || true)"
if num_cmp "$M_DROP_RATE" -gt "$B_DROP_RATE"; then
  ok "the add_rate bound engages mid-fill (dropped add_rate $B_DROP_RATE → $M_DROP_RATE — 256 adds per reconcile, the rest wait)"
else
  not_ok "no add_rate drops mid-fill ($B_DROP_RATE → $M_DROP_RATE) — the admit-rate bound did not engage"
fi

sleep "$RT_SETTLE"

# =============================================================================
# the asserts: bounds hold, coverage never lags
# =============================================================================

A_DROP_MAX="$(metric_count xtcp_netns_dropped_total 'reason="max_netns"' || true)"
if num_cmp "$A_DROP_MAX" -gt "$B_DROP_MAX"; then
  ok "the max_netns cap engages ($B_DROP_MAX → $A_DROP_MAX) — the #389 thread-budget floor (750 on the 2000-thread default), the overflow waits for a freed slot"
else
  not_ok "no max_netns drops at $RT_FLOOD namespaces ($B_DROP_MAX → $A_DROP_MAX) — the cap did not engage"
fi

# The #389 floor pinned directly: the tracked count settles at the
# thread-budget derivation (2000 threads − 500 headroom, 2 Ms per
# namespace = 750), not the configured 4096 — the fleet that pre-fix
# fatal-errored at ~937 now sits safely under the ceiling.
TRACKED="$(metric_get xtcp_gauge || true)"
if awk -v t="${TRACKED:--1}" -v c=750 'BEGIN {exit !(t > 0 && t <= c)}'; then
  ok "the thread-budget floor holds: $TRACKED namespaces tracked (≤ 750 = the 2000-thread budget; pre-fix the fleet died at ~937)"
else
  not_ok "tracked namespaces = ${TRACKED:-unreadable} — the thread-budget floor did not hold"
fi

for dir in /run/netns /run/docker/netns; do
  # Set only for the dirs the daemon watches: absent from a good scrape is 0;
  # a failed scrape is empty and fails.
  g="$(metric_count xtcp_gauges 'function="checkNetnsPropagation"' "type=\"$dir\"" 'variable="private"' || true)"
  if num_cmp "$g" -eq 0; then
    ok "the propagation gauge stays correct under the flood ($dir private=0 — rslave, entries propagate in)"
  else
    not_ok "$dir private gauge=$g under the flood — the regression guard misfired"
  fi
done

A_LAG="$(victim_lag_s "$W1" "$W2")"
if awk -v a="${A_LAG:-999}" -v b=10 'BEGIN {exit !(a <= b)}'; then
  ok "victim namespaces never lag through the flood (lag ${A_LAG}s ≤ 10s)"
else
  not_ok "victim coverage lagged to ${A_LAG}s under the flood — the bound/priority finding fires"
fi

A_P99="$(scan_p99)"
if num_cmp "$A_P99" -lt 1.0; then
  ok "the scan stays cheap under the flood (p99 ${A_P99}s < 1.0s)"
else
  not_ok "scan p99 ${A_P99}s under the flood — the walk stretched past the bound"
fi

A_CAPS="$(metric_count xtcp_reconcile_incomplete_total 'reason="scan_cap"' || true)"
A_TMO="$(metric_count xtcp_reconcile_incomplete_total 'reason="timeout"' || true)"
if num_cmp "$A_CAPS" -eq "$B_CAPS" && num_cmp "$A_TMO" -eq "$B_TMO"; then
  ok "no reconcile incompletes under the flood (scan_cap $B_CAPS→$A_CAPS, timeout $B_TMO→$A_TMO)"
else
  not_ok "reconcile went incomplete under the flood (scan_cap $B_CAPS→$A_CAPS, timeout $B_TMO→$A_TMO)"
fi

A_PT="$(metric_count xtcp_counts 'function="Poller"' 'variable="PollTimeout"' || true)"
# The poll valve under a 750-namespace fleet: each firing aborts ONE cycle
# (handlePollTimeout) and the next cycle catches up — coverage never lags (the
# lag assert above is the guarantee). Measured on the fixed build: +36
# firings over the flood window against ~1 poll/s, lag 0s throughout — the
# valve riding the fleet, the rt-11-4 lesson (it delays the flood's own
# empty dumps, not the monitored namespaces). A runaway — thousands of
# firings — is the wedge, and that still fails.
if [ -z "$A_PT" ] || [ -z "$B_PT" ]; then
  not_ok "PollTimeout unreadable (${B_PT:-?} → ${A_PT:-?}) — see evidence"
elif [ "$((A_PT - B_PT))" -le 120 ]; then
  ok "the poll valve rides the 750-namespace fleet, bounded ($B_PT → $A_PT, +$((A_PT - B_PT)) aborted cycles ≤ 120 — coverage held at lag 0s, the valve aborts cycles it does not wedge the poller)"
else
  not_ok "PollTimeout fired $((A_PT - B_PT)) times under the flood ($B_PT → $A_PT) — the poller is wedging, not riding"
fi

MEM="$(free_mb)"
if [ "${MEM:-0}" -gt 500 ]; then
  ok "the host keeps headroom with $RT_FLOOD netns (${MEM}MB free)"
else
  not_ok "only ${MEM}MB free under the flood — the netns fleet starved the host"
fi

victim_still_reporting_tap

# =============================================================================
# drain + recovery
# =============================================================================

vm_exec_root victim "rm -f /tmp/rt-11-11-drain.log; nohup sh -c 'for i in \$(seq 1 $RT_FLOOD); do ip netns del rt-fl-\$i 2>>/tmp/rt-11-11-drain.log; done' >/dev/null 2>&1 &"
wait_for 600 "the flood drains" flood_drained
sleep 20

R_LAG="$(victim_lag_s "$W1" "$W2")"
if awk -v a="${R_LAG:-999}" -v b=10 'BEGIN {exit !(a <= b)}'; then
  ok "coverage returns to cadence after the drain (lag ${R_LAG}s ≤ 10s)"
else
  not_ok "coverage still lagged after the drain (${R_LAG}s)"
fi

A2_DROP_MAX="$(metric_count xtcp_netns_dropped_total 'reason="max_netns"' || true)"
sleep 15
A3_DROP_MAX="$(metric_count xtcp_netns_dropped_total 'reason="max_netns"' || true)"
if num_cmp "$A3_DROP_MAX" -eq "$A2_DROP_MAX"; then
  ok "the dropped counter stops growing after the drain ($A2_DROP_MAX → $A3_DROP_MAX — the queue is empty)"
else
  not_ok "max_netns drops keep growing after the drain ($A2_DROP_MAX → $A3_DROP_MAX)"
fi

victim_still_reporting_tap

# =============================================================================
# verdict
# =============================================================================

finish rt-11-11 BLOCKED
