#!/usr/bin/env bash
# vagrant/scenarios/rt-4-6-namespace-churn.sh — RT-4: namespace/socket
# churn storm from co-tenant containers (docs/redteam-plan.md row rt-4-6,
# task 4.6).
#
# THE PREMISE: a co-tenant fleet churns pods — every `docker run` is a
# netns the daemon must discover (reconcile runs before each poll), dump
# (full inet_diag walk of whatever the pod's sockets are), and forget (map
# del); every socket inside adds/removes records. Weaponized: a workload
# whose pods live ~2.5 s and carry 5000 sockets each, one launch per
# second, sustained. The row's verdict: no fd leak, no goroutine leak,
# bounded CPU, daemon survives (ties into TODO-SOON AI098: a vanished
# netdev mid-walk must be a normal retry, not a warning storm).
#
# THE MECHANISM UNDER TEST: mapReconciler churn (stores/dels), discovery
# (dockermeta per new container id), and the per-poll reconcile — NOT the
# dump size (rt-11-4 measured 300K sockets in ONE netns as survivable;
# here it is 5K sockets across ever-new netns at ~1 netns add+del/s).
#
# VANTAGE (stated plainly): the storm is driven host-side by the harness —
# the fleet operator's position. A PLAIN attacker container cannot create
# netns (no CAP_SYS_ADMIN; NET_ADMIN does not grant it either — measured
# in rt-11-7's ladder). The row's real-world shape is a hostile TENANT
# with deployment rights (CI/CD abuse) or a churn-bug fleet: the daemon
# must be robust to churn regardless of who caused it, which is what this
# measures.
#
# THE 24 H VARIANT is env-gated, never a matrix default (task 4.6):
#   RT_CHURN_SECS=86400 nix run .#redteam-rt-4-6
# All asserts are duration-agnostic (ratios and bounds, never absolutes
# that only hold at 240 s).
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

# storm shape (env-tunable; defaults sized for a ~4 min matrix row)
RT_CHURN_SECS="${RT_CHURN_SECS:-240}"  # storm duration; 86400 = the 24 h soak
RT_CHURN_SLOTS="${RT_CHURN_SLOTS:-4}"  # concurrent churn containers
RT_CHURN_COUNT="${RT_CHURN_COUNT:-2500}" # sockets per container half (2x = live sockets)
RT_CHURN_CYCLE="${RT_CHURN_CYCLE:-1}"  # seconds between launches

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

echo "rt-4-6: evidence in $RT_EVIDENCE (churn ${RT_CHURN_SECS}s, ${RT_CHURN_SLOTS} slots x ~$((RT_CHURN_COUNT * 2)) sockets)"

# --- helpers -----------------------------------------------------------------------

# Metric reads go through lib/metrics.sh: a failed scrape leaves a value
# EMPTY (never 0), and every decision is a num_cmp that fails closed on it.
# The old mval/msum read a failed scrape as 0, so the leak convergence
# (0 <= bound) and "incomplete did not grow" (0 <= baseline) passed on a
# dead scrape, and a failed baseline read inflated the reconcile delta.
metrics_target vm_exec 9088 RT_READ_TOKEN

# incomplete_total: the sum over reconcile_incomplete_total's reasons. The
# family appears on its first increment, so absent from a GOOD scrape is 0;
# a failed scrape prints nothing.
incomplete_total() { # every reason summed; 0 when none yet, empty on a failed scrape
  metric_sum_count xtcp_reconcile_incomplete_total || true
}

reconcile_starts() { # reconcile/start, one per poll, or empty
  metric_count xtcp_counts 'function="reconcile"' 'variable="start"' 'type="count"' || true
}

# churn_socket_peak: the highest poll_sockets gauge over a sampling window
# (the poll runs every 2 s and a churn container lives ~2.5 s, so a few
# samples are needed to catch the peak).
poll_sockets_peak() { # poll_sockets_peak <samples> <gap_s>
  local i v max=0
  for i in $(seq 1 "$1"); do
    v="$(metric_get xtcp_poll_sockets || true)"
    if num_cmp "$v" -gt "$max"; then max=$v; fi
    [ "$i" -eq "$1" ] || sleep "$2"
  done
  echo "$max"
}

daemon_cpu_pct() {
  vm_exec victim "sudo docker stats --no-stream --format '{{.CPUPerc}}' rt-xtcp2" | grep -oE '^[0-9.]+' || echo 0
}

daemon_restarts() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.RestartCount}}'"
}

# cleanup: idempotent teardown for the pass path, the set -e path (wait_for
# returns 1 on timeout — an un-trapped exit would leave the churn driver and
# its containers running on the victim VM, biting the next scenario), and
# the finish() exit below (trap fires on both exit codes). Registered before
# the driver launches so every path after deploy is covered.
cleanup() {
  vm_exec_root victim "pkill -f rt-4-6-churn.sh" >/dev/null 2>&1 || true
  local i=1
  while [ "$i" -le "${RT_CHURN_SLOTS:-4}" ]; do
    vm_exec victim "sudo docker rm -f rt-churn-$i" >/dev/null 2>&1 || true
    i=$((i + 1))
  done
  vm_exec_root victim "cat /tmp/rt-4-6-churn.log" >"$RT_EVIDENCE/churn.log" 2>/dev/null || true
}
trap cleanup EXIT

# =============================================================================
# deploy + baseline
# =============================================================================

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

B_FDS="$(metric_get process_open_fds || true)"
B_GORO="$(metric_get go_goroutines || true)"
B_SOCK="$(metric_get xtcp_poll_sockets || true)"
B_INCOMPLETE="$(incomplete_total)"
# NOTE: reconcile/start is matched with its FULL label set — 'variable="start"'
# alone is ambiguous (NINE series carry it; sorted first is Deserialize/start,
# the envelope-deserialization counter, ~60/s here — a run measured +14730 of
# those and mislabeled them reconcile starts).
B_RECONCILES="$(reconcile_starts)" # reconcile/start: one per poll
# The #370 fix guard's baseline: the pre-poll reconcile's delta counters
# (empty when absent — metric_count's guarded read, never a 0 from a dead scrape).
B_PRESTORES="$(metric_count xtcp_counts 'function="prePollReconcile"' 'variable="stores"' 'type="count"' || true)"
B_PREDELS="$(metric_count xtcp_counts 'function="prePollReconcile"' 'variable="dels"' 'type="count"' || true)"
B_CPU="$(daemon_cpu_pct)"
ok "baseline: FDs=$B_FDS goroutines=$B_GORO poll_sockets=$B_SOCK cpu=${B_CPU}% incomplete=$B_INCOMPLETE reconciles=$B_RECONCILES prePollReconcile s/d=${B_PRESTORES:-∅}/${B_PREDELS:-∅}"

# =============================================================================
# the storm (host-side driver, bare nohup so the ssh session returns — the
# rt-11-6 lesson; base64 delivery because vagrant ssh has no stdin)
# =============================================================================

CHURN_SCRIPT="$(cat <<'CHURN'
#!/bin/sh
# rt-4-6 churn driver: launch a fresh short-lived socket-heavy container
# every V_CYCLE seconds across V_SLOTS name slots. Each container: tcp-stress
# 'both' with -close — the server half opens V_COUNT LISTEN sockets, the
# client half dials V_COUNT once, closes (TIME_WAIT), exits as PID 1, which
# takes the container and its whole netns with it: netns add, ~2x V_COUNT
# sockets, netns del, repeat.
SLOTS=V_SLOTS
COUNT=V_COUNT
CYCLE=V_CYCLE
END=$(( $(date +%s) + V_SECS ))
i=0
while [ "$(date +%s)" -lt "$END" ]; do
  i=$((i + 1))
  s=$(( i % SLOTS + 1 ))
  docker rm -f rt-churn-$s >/dev/null 2>&1 || true
  docker run -d --rm --name rt-churn-$s \
    -e TCP_MODE=both -e TCP_COUNT=$COUNT -e TCP_SLEEP=100ms \
    -e 'TCP_CLIENT_ARGS=-close' \
    xtcp2-tcp-stress:latest >/dev/null 2>&1 || true
  echo "cycle=$i"
  sleep "$CYCLE"
done
echo "CHURN-DONE cycles=$i"
CHURN
)"
CHURN_B64="$(printf '%s\n' "$CHURN_SCRIPT" \
  | sed "s/V_SECS/$RT_CHURN_SECS/; s/V_SLOTS/$RT_CHURN_SLOTS/; s/V_COUNT/$RT_CHURN_COUNT/; s/V_CYCLE/$RT_CHURN_CYCLE/" \
  | base64 -w0)"
vm_exec_root victim "echo '$CHURN_B64' | base64 -d > /tmp/rt-4-6-churn.sh && chmod +x /tmp/rt-4-6-churn.sh"
vm_exec_root victim "nohup sh /tmp/rt-4-6-churn.sh >/tmp/rt-4-6-churn.log 2>&1 &" >/dev/null

# give the storm ~30 s to spin up (a few slots live at once), then measure
# under load.
sleep 30
SOCK_PEAK="$(poll_sockets_peak 5 3)"
CPU1="$(daemon_cpu_pct)"
sleep 5
CPU2="$(daemon_cpu_pct)"
echo "rt-4-6: mid-storm poll_sockets peak=$SOCK_PEAK (baseline $B_SOCK) cpu=$CPU1%/$CPU2%"

# num_add: an empty (failed) baseline fails the check instead of reading 0.
if num_cmp "$SOCK_PEAK" -ge "$(num_add "$B_SOCK" 2500 || true)"; then
  ok "the storm is real: poll_sockets $B_SOCK -> $SOCK_PEAK mid-storm (short-lived netns with thousands of sockets each)"
else
  not_ok "poll_sockets peak only $SOCK_PEAK vs baseline $B_SOCK — the churn may not have been visible; see evidence"
fi

# the invariant UNDER ATTACK: records keep flowing mid-storm
if victim_still_reporting; then
  ok "victim still reporting MID-STORM (catcher grew over 6s while netns churned)"
else
  not_ok "victim records stalled mid-storm — see evidence"
fi

# bounded CPU: the daemon must not peg the host doing churn bookkeeping
# (4 vCPUs on the victim; 250% = it must leave more than half the host alone)
if [ "${CPU1%.*}" -lt 250 ] 2>/dev/null && [ "${CPU2%.*}" -lt 250 ] 2>/dev/null; then
  ok "daemon CPU bounded mid-storm (${CPU1}% then ${CPU2}%, < 250% of 4 vCPUs)"
else
  not_ok "daemon CPU ${CPU1}%/${CPU2}% mid-storm — unbounded; see evidence"
fi

# The 24 h variant's own failure mode, named rather than cascaded: the first
# soak attempt (20261224T001631-a4ae11c40-29246) filled the victim's 19G
# disk with 15G of catcher records — the storm's own telemetry volume —
# which slowed the churn driver past its deadline before any assert could
# say why. The Vagrantfile now sizes the disk for the window (40G); this
# row keeps the mode visible if it ever recurs.
DISK_USED="$(vm_exec_root victim "df --output=pcent / | tail -1 | tr -dc 0-9" | tr -d '[:space:]')"
if num_cmp "${DISK_USED:-100}" -le 90; then
  ok "victim disk headroom mid-storm (${DISK_USED}% used)"
else
  not_ok "victim disk ${DISK_USED:-?}% used mid-storm — the sink is filling the VM (the first soak's failure mode); see evidence"
fi

# =============================================================================
# wait out the storm, then the leak asserts
# =============================================================================

# Scaled, not fixed: the old SECS+120 was calibrated on the 4-minute cadence
# (1.6-2.4 s/cycle). The 24 h attempt (20261224T001631-a4ae11c40-29246)
# measured the driver at ~28 s/cycle once the sink filled the victim disk —
# docker rm -f / run -d crawl under ENOSPC — so the grace must grow with
# the window. 10% + 10 min: 864 s at 240 s, 95,640 s at 86,400.
wait_for $((RT_CHURN_SECS + RT_CHURN_SECS / 10 + 600)) "the churn driver finishes" vm_exec_root victim \
  "grep -q CHURN-DONE /tmp/rt-4-6-churn.log"

CYCLES="$(vm_exec_root victim "grep -c '^cycle=' /tmp/rt-4-6-churn.log || true")"
CYCLES="${CYCLES:-0}"
echo "rt-4-6: driver ran $CYCLES cycles (target ~$((RT_CHURN_SECS / RT_CHURN_CYCLE)))"
if [ "$CYCLES" -ge $((RT_CHURN_SECS / RT_CHURN_CYCLE / 3)) ] 2>/dev/null; then
  # /3, not /2: the measured driver cadence is 1.6-2.4 s per cycle (docker
  # rm -f + docker run -d + sleep 1, each container packing 2500 LISTEN +
  # 2500 dials), so 240 s yields 101-149 cycles — a /2 bound (120) failed
  # a healthy run (run 3, 101 cycles: a driver-speed gate, not a product
  # verdict — the storm itself was real and every product assert held).
  # The cadence is NOT duration-stable: the 24 h attempt measured ~28 s
  # per cycle (3,079 of a 28,800 floor) once the sink filled the disk —
  # the 40G disk and the disk-headroom assert above keep the cadence in
  # the calibrated range for the window.
  ok "the churn ran at scale: $CYCLES netns add+del cycles"
else
  not_ok "only $CYCLES churn cycles — the driver under-ran; see evidence"
fi

# settle: in-flight work drains over ~2 min (measured: goroutines peaked at
# baseline+15 at 30 s, settled to baseline-1 by 4 min and stayed flat — the
# transient is the last churn containers' dump/flush goroutines, not a
# leak). Convergence wait, not a fixed sleep: a leak never converges.
settle_bound() { # settle_bound <metric> <bound> — poll up to 180s for <= bound; a failed scrape never converges
  local i v
  for i in $(seq 1 12); do
    v="$(metric_get "$1" || true)"
    if num_cmp "$v" -le "$2"; then return 0; fi
    sleep 15
  done
  return 1
}

A_RECONCILES="$(reconcile_starts)"

if settle_bound go_goroutines "$(num_add "$B_GORO" 10 || true)"; then
  A_GORO="$(metric_get go_goroutines || true)"
  ok "no goroutine leak: go_goroutines $B_GORO -> $A_GORO (converged <= baseline+10 after $CYCLES netns cycles)"
else
  A_GORO="$(metric_get go_goroutines || true)"
  not_ok "goroutine leak: go_goroutines $B_GORO -> $A_GORO never settled below baseline+10 — see evidence"
fi
if settle_bound process_open_fds "$(num_add "$B_FDS" 30 || true)"; then
  A_FDS="$(metric_get process_open_fds || true)"
  ok "no FD leak: process_open_fds $B_FDS -> $A_FDS (converged <= baseline+30)"
else
  A_FDS="$(metric_get process_open_fds || true)"
  not_ok "FD leak: process_open_fds $B_FDS -> $A_FDS never settled below baseline+30 — see evidence"
fi

# the socket map settled — note what this can and cannot prove. Each map
# entry holds an open sockstat fd (pkg/xtcp/sockstat.go: opened once in
# netNamespaceInstance, re-read at offset 0 each poll) that KEEPS its
# namespace alive, so an entry that leaked past its dead netns keeps
# reading ~0 sockets from the (empty) namespace — it never reads as
# "unknown" and the gauge returns to baseline either way. The FD
# convergence above is the leak detector (a leaked entry = one leaked
# fd). This check catches residual SOCKETS: a stalled dump pipeline would
# leave the gauge elevated mid-baseline.
if settle_bound xtcp_poll_sockets "$(num_add "$B_SOCK" 500 || true)"; then
  A_SOCK="$(metric_get xtcp_poll_sockets || true)"
  ok "the socket map settled: poll_sockets back to $A_SOCK (baseline $B_SOCK; the FD convergence above is the netns-drain proof — a leaked entry reads ~0 sockets, not a spike, so the gauge alone cannot discriminate)"
else
  A_SOCK="$(metric_get xtcp_poll_sockets || true)"
  not_ok "poll_sockets stuck at $A_SOCK vs baseline $B_SOCK — residual sockets from dead namespaces; see evidence"
fi

# OBSERVABILITY — #370 FIXED: the per-poll reconcile's deltas are counted.
# prePollReconcile stores/dels (one per poll, the ACTUAL discovery path in
# the default shape) used to be dropped — poller.go reconcileThenPoll
# logged them at debug>10 and discarded; only the 6h ticker counted, so a
# 240 s churn storm was invisible. Now every pre-poll reconcile counts
# under its own function label (distinguishable from mapReconciler's
# startup+ticker runs), and the storm's netns add/del is observable —
# the fix guard below asserts it. mapReconciler stores/dels now also
# carries the STARTUP reconcile (previously dropped too).
A_STORES="$(metric_count xtcp_counts 'function="mapReconciler"' 'variable="stores"' 'type="count"' || true)"
A_DELS="$(metric_count xtcp_counts 'function="mapReconciler"' 'variable="dels"' 'type="count"' || true)"
# Both reads must have worked: a failed baseline read used to be 0 and
# inflate the delta into a pass. Empty when either is missing (fails below).
RECON_DELTA=""
if num_cmp "$A_RECONCILES" -ge 0 && num_cmp "$B_RECONCILES" -ge 0; then
  RECON_DELTA="$(awk -v a="$A_RECONCILES" -v b="$B_RECONCILES" 'BEGIN { print a - b }')"
fi
# reconcile/start fires once per poll (2s); the window is the storm + the
# ~30s warmup + read overheads (~1 poll per 2s of wall time — measured run 3:
# 131 polls over the storm window), so half the window's expected polls is a
# safe floor (a vanished series reads 0 -> negative delta -> fail).
EXP_POLLS=$(( (RT_CHURN_SECS + 60) / 2 ))
A_PRESTORES="$(metric_count xtcp_counts 'function="prePollReconcile"' 'variable="stores"' 'type="count"' || true)"
A_PREDELS="$(metric_count xtcp_counts 'function="prePollReconcile"' 'variable="dels"' 'type="count"' || true)"
# Churn floors are duration-agnostic: ~1 launch per RT_CHURN_CYCLE, and
# the measured runs see ~62% of the nominal launches (149 of 240). stores
# floor = a quarter of the nominal launches, dels floor = an eighth (the
# last containers die after the storm's final launches — a couple of
# reconcile cycles of trailing dels are always in flight). Each floor is
# floored AT ONE: on a short run (fewer than four nominal launches) the
# integer division would round both to zero and a missing series would
# pass as a zero delta (#447 review).
LAUNCHES=$(( RT_CHURN_SECS / RT_CHURN_CYCLE ))
S_FLOOR=$(( LAUNCHES / 4 )); [ "$S_FLOOR" -ge 1 ] || S_FLOOR=1
D_FLOOR=$(( LAUNCHES / 8 )); [ "$D_FLOOR" -ge 1 ] || D_FLOOR=1
# The deltas need BOTH samples, before and after: a missing series is not
# a zero delta (num_cmp exits 2 on a non-number, so an absent sample fails
# the assert instead of passing it — the ${x:-0} form did the opposite).
PRE_S_DELTA=""
PRE_D_DELTA=""
if num_cmp "${A_PRESTORES:-}" -ge 0 && num_cmp "${B_PRESTORES:-}" -ge 0; then
  PRE_S_DELTA="$(awk -v a="$A_PRESTORES" -v b="$B_PRESTORES" 'BEGIN { print a - b }')"
fi
if num_cmp "${A_PREDELS:-}" -ge 0 && num_cmp "${B_PREDELS:-}" -ge 0; then
  PRE_D_DELTA="$(awk -v a="$A_PREDELS" -v b="$B_PREDELS" 'BEGIN { print a - b }')"
fi
echo "rt-4-6: post-storm reconcile/start delta=$RECON_DELTA (expected ~$EXP_POLLS polls) prePollReconcile stores +${PRE_S_DELTA:-<absent>} (floor $S_FLOOR) dels +${PRE_D_DELTA:-<absent>} (floor $D_FLOOR) over ~$LAUNCHES nominal launches; mapReconciler stores=$A_STORES dels=$A_DELS (startup + any 6h ticker)"
if num_cmp "$RECON_DELTA" -ge $((EXP_POLLS / 2)) && num_cmp "$PRE_S_DELTA" -ge "$S_FLOOR" && num_cmp "$PRE_D_DELTA" -ge "$D_FLOOR"; then
  ok "the poller ran through the storm (reconcile/start +$RECON_DELTA, ~1/poll) and the churn is OBSERVED: prePollReconcile stores +$PRE_S_DELTA dels +$PRE_D_DELTA (floors $S_FLOOR/$D_FLOOR) over ~$LAUNCHES nominal launches (#370 fixed — the per-poll deltas are counted, per-path distinguishable from mapReconciler)"
elif num_cmp "$RECON_DELTA" -ge $((EXP_POLLS / 2)); then
  not_ok "the churn stayed UNCOUNTED (prePollReconcile stores +${PRE_S_DELTA:-<absent>} dels +${PRE_D_DELTA:-<absent>} vs floors $S_FLOOR/$D_FLOOR over ~$LAUNCHES launches) — #370 regressed: the per-poll reconcile's deltas are dropped again (or the series is missing)"
else
  not_ok "reconcile/start delta=$RECON_DELTA vs ~$EXP_POLLS expected polls — the poller may have stalled under churn; see evidence"
fi

A_INCOMPLETE="$(incomplete_total)"
if num_cmp "$A_INCOMPLETE" -le "$B_INCOMPLETE"; then
  ok "every reconcile completed within its budget (reconcile_incomplete_total $B_INCOMPLETE -> $A_INCOMPLETE)"
else
  not_ok "reconcile_incomplete_total grew $B_INCOMPLETE -> $A_INCOMPLETE — the 1s scan budget tripped on churn; see evidence"
fi

# =============================================================================
# the invariant holds after the storm
# =============================================================================

victim_still_reporting_tap
code="$(RT_METRICS_TOKEN_VAR="" scrape_code)" # unauthenticated: 200/401/403 all mean alive
if [ "$code" = 200 ] || [ "$code" = 401 ] || [ "$code" = 403 ]; then
  ok "the daemon is healthy after the storm (scrape $code)"
else
  not_ok "scrape=$code after the storm — see evidence"
fi

# Post-storm disk row, not just mid-storm: the sink is capped by the
# xtcp2-catcher-trim unit (victim.sh) — a working trimmer means the disk
# is flat across the whole window; a broken one fills it linearly
# (~34G / 40M lines per 24 h of churn, both soak attempts measured). At
# the post-storm point the verdict is unambiguous either way.
DISK_POST="$(vm_exec_root victim "df --output=pcent / | tail -1 | tr -dc 0-9" | tr -d '[:space:]')"
if num_cmp "${DISK_POST:-100}" -le 90; then
  ok "victim disk headroom after the storm (${DISK_POST}% used — the trimmer held the sink bounded)"
else
  not_ok "victim disk ${DISK_POST:-?}% used after the storm — the sink outgrew the trimmer; see evidence"
fi
RESTARTS="$(daemon_restarts)"
if [ "$RESTARTS" -eq 0 ]; then
  ok "the daemon was never restarted (RestartCount=0)"
else
  not_ok "the daemon restarted $RESTARTS times during the churn — see evidence"
fi

# =============================================================================
# teardown (the EXIT trap runs it on the pass, fail, and set -e paths)
# =============================================================================

cleanup

finish rt-4-6 "$XTCP2_EXPECT"
