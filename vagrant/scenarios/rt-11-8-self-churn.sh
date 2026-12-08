#!/usr/bin/env bash
# vagrant/scenarios/rt-11-8-self-churn.sh — RT-11: self-churn and
# reconcile amplification (docs/redteam-plan.md row rt-11-8, task 4.6).
#
# THE PREMISE: a co-tenant attacks its OWN footprint — `docker restart`
# loops on its own container plus rapid socket churn inside it. Every
# restart is a netns remove+add through the daemon's reconcile (which runs
# before each poll), a fresh dockermeta lookup, and — once the workload
# re-packs its sockets after each restart (real pods re-dial on boot) — a
# full inet_diag dump of ~20K sockets, again and again. Add the AI098
# shape (TODO-SOON: a netns vanished mid-walk must be a normal retry, not
# a warning storm) and the row's question: does the churn burn the cycle
# and lag the VICTIM namespaces' coverage?
#
# THE VERDICT CRITERIA (the row): bounded reconcile cost, no coverage lag
# on victim namespaces.
#
# VANTAGE: the restart loop is driven host-side by the harness — the
# tenant-with-deployment-rights position (a plain container cannot restart
# itself; that is not the mechanism under test). The sockfill re-pack per
# cycle IS the container's own workload (docker exec from inside the
# container would do the same); it models a pod that rebuilds its sockets
# on every boot.
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

# storm shape (env-tunable; defaults sized for a ~4 min matrix row)
RT_RESTARTS="${RT_RESTARTS:-20}"       # restart cycles
RT_PAIRS="${RT_PAIRS:-10000}"         # loopback pairs re-packed per cycle (2x = sockets)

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

echo "rt-11-8: evidence in $RT_EVIDENCE ($RT_RESTARTS restarts x $RT_PAIRS pairs)"

# --- helpers -----------------------------------------------------------------------

# Metric reads go through lib/metrics.sh: a failed scrape leaves a value
# EMPTY (never 0), and every decision is a num_cmp that fails closed on it.
# The old mval/msum read a failed scrape as 0, so "no add_rate drops" and
# the leak convergence (0 <= bound) passed on a dead scrape.
metrics_target vm_exec 9088 RT_READ_TOKEN

reconcile_p99() { # the reconcile's complete p99 (summary quantile), or empty
  metric_get xtcp_histograms 'function="reconcile"' 'variable="complete"' 'quantile="0.99"' || true
}

daemon_restarts() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.RestartCount}}'"
}

# cleanup: idempotent teardown for the pass path, the set -e path (wait_for
# returns 1 on timeout — an un-trapped exit would leave the restart driver
# and its sockfill running on the victim VM, biting the next scenario), and
# the finish() exit below (trap fires on both exit codes). Registered before
# the driver launches so every path after deploy is covered.
cleanup() {
  vm_exec_root victim "pkill -f rt-11-8-self.sh" >/dev/null 2>&1 || true
  vm_exec victim "sudo docker exec rt-attacker pkill -f sockfill" >/dev/null 2>&1 || true
  vm_exec_root victim "cat /tmp/rt-11-8-self.log" >"$RT_EVIDENCE/self-churn.log" 2>/dev/null || true
  vm_exec victim "sudo docker restart rt-attacker" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# victim_lag_s: worst age of the two victim namespaces' newest records at
# the catcher (the rt-11-4 helper verbatim — one line: multi-line payloads
# do not survive vm_exec_root's %q layer). Torn-read tolerant: the catcher is
# appended concurrently, so only tail's LAST line can be torn (dropped via
# [:-1]); one retry before the 999 sentinel (the 20261203T115318 matrix
# lesson — a torn read is a false "premise WON", never a real lag).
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

# =============================================================================
# deploy + baseline
# =============================================================================

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

ids="$(victim_ids)"
W1="$(echo "$ids" | head -1)"
W2="$(echo "$ids" | tail -1)"
echo "rt-11-8: victim netns ids: $W1 $W2"

B_FDS="$(metric_get process_open_fds || true)"
B_GORO="$(metric_get go_goroutines || true)"
B_Q99="$(reconcile_p99)"
B_LAG="$(victim_lag_s "$W1" "$W2")"
B_SOCK="$(metric_get xtcp_poll_sockets || true)"
ok "baseline: FDs=$B_FDS goroutines=$B_GORO poll_sockets=$B_SOCK reconcile p99=${B_Q99}s lag=${B_LAG}s"
# the attacker's own workload: sockfill packed once (the restart loop
# re-packs it per cycle; the binary survives restarts in the RW layer)
vm_exec victim "sudo docker cp /opt/xtcp2-redteam/bin/sockfill rt-attacker:/tmp/sockfill" >/dev/null
vm_exec victim "sudo docker exec rt-attacker sh -c 'nohup /tmp/sockfill -pairs $RT_PAIRS -perPort 20000 > /tmp/sf.log 2>&1 &'" >/dev/null
wait_for 120 "the first sockfill pack holds the pairs open" vm_exec victim \
  "sudo docker exec rt-attacker grep -q SOCKFILL_READY /tmp/sf.log"
SOCKS0="$(metric_get xtcp_poll_sockets || true)"
ok "the attacker netns is packed: poll_sockets $B_SOCK -> $SOCKS0 (~$((RT_PAIRS * 2)) sockets of its own)"

# =============================================================================
# the storm: restart loop + per-cycle re-pack (host-side driver, bare nohup)
# =============================================================================

SELF_SCRIPT="$(cat <<'SELF'
#!/bin/sh
# rt-11-8 self-churn driver: restart the ATTACKER's own container in a
# tight loop; its workload re-packs V_PAIRS loopback pairs after every
# boot (a real pod re-dials). Each cycle: netns del + add (reconcile,
# dockermeta), a fresh full dump of ~2x V_PAIRS sockets.
CYCLES=V_CYCLES
PAIRS=V_PAIRS
i=0
while [ $i -lt $CYCLES ]; do
  i=$((i + 1))
  docker restart -t 0 rt-attacker >/dev/null 2>&1 || true
  sleep 1
  docker exec rt-attacker sh -c "nohup /tmp/sockfill -pairs $PAIRS -perPort 20000 >/tmp/sf.log 2>&1 &" >/dev/null 2>&1 || true
  sleep 3
  echo "restart=$i"
done
echo "SELFCHURN-DONE cycles=$i"
SELF
)"
SELF_B64="$(printf '%s\n' "$SELF_SCRIPT" \
  | sed "s/V_CYCLES/$RT_RESTARTS/; s/V_PAIRS/$RT_PAIRS/" | base64 -w0)"
vm_exec_root victim "echo '$SELF_B64' | base64 -d > /tmp/rt-11-8-self.sh && chmod +x /tmp/rt-11-8-self.sh"
vm_exec_root victim "nohup sh /tmp/rt-11-8-self.sh >/tmp/rt-11-8-self.log 2>&1 &" >/dev/null

# measure under load: past the halfway point of the loop
HALF=$(( RT_RESTARTS * 4 / 2 ))
sleep "$HALF"

MID_LAG="$(victim_lag_s "$W1" "$W2")"
MID_Q99="$(reconcile_p99)"
echo "rt-11-8: mid-storm lag=${MID_LAG}s reconcile p99=${MID_Q99}s"

if [ "$MID_LAG" -le 10 ] 2>/dev/null; then
  ok "no coverage lag on victim namespaces mid-storm (worst victim record age ${MID_LAG}s, bound 10s)"
else
  not_ok "victim coverage lagged ${MID_LAG}s mid-storm — the reconcile cycle burned the poll; see evidence"
fi

# bounded reconcile cost: the reconcile's own budget is 1s
# (reconcileTimeout default); with ~8 netns the scan must stay in budget.
if num_cmp "$MID_Q99" -le 1.0; then
  ok "reconcile cost bounded mid-storm (complete p99 ${MID_Q99}s <= the 1s reconcileTimeout budget)"
else
  not_ok "reconcile p99 ${MID_Q99}s exceeded the 1s budget mid-storm — see evidence"
fi

# the invariant UNDER ATTACK
if victim_still_reporting; then
  ok "victim still reporting MID-STORM (catcher grew over 6s while the attacker restarted itself)"
else
  not_ok "victim records stalled mid-storm — see evidence"
fi

# =============================================================================
# wait out the loop, then the leak/drop asserts
# =============================================================================

wait_for $((RT_RESTARTS * 8 + 120)) "the self-churn driver finishes" vm_exec_root victim \
  "grep -q SELFCHURN-DONE /tmp/rt-11-8-self.log"

CYCLES="$(vm_exec_root victim "grep -c '^restart=' /tmp/rt-11-8-self.log || true")"
CYCLES="${CYCLES:-0}"
echo "rt-11-8: driver ran $CYCLES/$RT_RESTARTS cycles"
if [ "$CYCLES" -ge $((RT_RESTARTS / 2)) ] 2>/dev/null; then
  ok "the self-churn ran at scale: $CYCLES restart cycles, each re-packing ~$((RT_PAIRS * 2)) sockets"
else
  not_ok "only $CYCLES of $RT_RESTARTS cycles ran — see evidence"
fi

# the driver's LAST pack is still holding sockets (nohup'd inside the
# container, detached from the driver) — kill it so the drain asserts
# measure the daemon alone
vm_exec victim "sudo docker exec rt-attacker pkill -f sockfill" >/dev/null 2>&1 || true

sleep 30 # first settle; the convergence helper below finishes the drain

# settle_bound: poll up to 180s for a metric to converge <= bound (the
# rt-4-6 measurement: in-flight goroutines take ~2 min to drain, a leak
# never converges).
settle_bound() { # settle_bound <metric> <bound> — a failed scrape never converges
  local v
  for _ in $(seq 1 12); do
    v="$(metric_get "$1" || true)"
    if num_cmp "$v" -le "$2"; then return 0; fi
    sleep 15
  done
  return 1
}

A_FDS="$(metric_get process_open_fds || true)"
A_GORO="$(metric_get go_goroutines || true)"
A_Q99="$(reconcile_p99)"
A_ADDRATE="$(metric_count xtcp_netns_dropped_total 'reason="add_rate"' || true)"
A_INCOMPLETE="$(metric_sum xtcp_reconcile_incomplete_total || true)"
A_SOCK="$(metric_get xtcp_poll_sockets || true)"
echo "rt-11-8: post-storm FDs=$A_FDS goroutines=$A_GORO reconcile p99=$A_Q99 poll_sockets=$A_SOCK add_rate=$A_ADDRATE incomplete=$A_INCOMPLETE"

if settle_bound go_goroutines "$(num_add "$B_GORO" 10 || true)"; then
  A_GORO="$(metric_get go_goroutines || true)"
  ok "no goroutine leak: go_goroutines $B_GORO -> $A_GORO (converged <= baseline+10 after $CYCLES restarts)"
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
# reading ~0 sockets from the (empty) namespace — the gauge returns to
# baseline either way, so it is NOT a leak detector. The FD convergence
# above is the leak detector (a leaked entry = one leaked fd). sockfill is
# killed above, so baseline is the honest target for residual sockets.
if settle_bound xtcp_poll_sockets "$(num_add "$B_SOCK" 1000 || true)"; then
  A_SOCK="$(metric_get xtcp_poll_sockets || true)"
  ok "the socket map settled: poll_sockets back to $A_SOCK (baseline $B_SOCK, ~$((RT_PAIRS * 2)) attacker sockets gone; the FD convergence above is the netns-drain proof — a leaked entry reads ~0 sockets, not a spike, so the gauge alone cannot discriminate)"
else
  A_SOCK="$(metric_get xtcp_poll_sockets || true)"
  not_ok "poll_sockets stuck at $A_SOCK — residual sockets from dead namespaces; see evidence"
fi

if num_cmp "$A_ADDRATE" -eq 0; then
  ok "no add_rate drops: the restarts never hit the 256-adds-per-reconcile cap (netns_dropped_total add_rate=$A_ADDRATE)"
else
  not_ok "netns_dropped add_rate=$A_ADDRATE — restart churn tripped the add cap; see evidence"
fi

# =============================================================================
# the invariant holds after the storm
# =============================================================================

victim_still_reporting_tap
FINAL_LAG="$(victim_lag_s "$W1" "$W2")"
if [ "$FINAL_LAG" -le 10 ] 2>/dev/null; then
  ok "no coverage lag after the storm (worst victim record age ${FINAL_LAG}s)"
else
  not_ok "victim coverage lagged ${FINAL_LAG}s after the storm — see evidence"
fi
code="$(RT_METRICS_TOKEN_VAR="" scrape_code)" # unauthenticated: 200/401/403 all mean alive
if [ "$code" = 200 ] || [ "$code" = 401 ] || [ "$code" = 403 ]; then
  ok "the daemon is healthy after the storm (scrape $code)"
else
  not_ok "scrape=$code after the storm — see evidence"
fi
RESTARTS="$(daemon_restarts)"
if [ "$RESTARTS" -eq 0 ]; then
  ok "the daemon was never restarted (RestartCount=0)"
else
  not_ok "the daemon restarted $RESTARTS times during the self-churn — see evidence"
fi

# =============================================================================
# teardown (the EXIT trap runs it on the pass, fail, and set -e paths)
# =============================================================================

cleanup

finish rt-11-8 "$XTCP2_EXPECT"
