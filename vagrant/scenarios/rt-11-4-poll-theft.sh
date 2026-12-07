#!/usr/bin/env bash
# vagrant/scenarios/rt-11-4-poll-theft.sh — RT-11: own-netns dump
# amplification / poll-budget theft (docs/redteam-plan.md row rt-11-4).
#
# The chain: every cycle dumps EVERY namespace. The attacker packs ITS OWN
# netns with hundreds of thousands of sockets (sockfill -pairs: loopback
# pairs, 2 sockets each, no external dialing) so its dump alone should eat
# seconds of the cycle and slide the host's and victims' dumps late.
#
# THE MEASURED DESIGN ANSWER (audited, then measured here): the dumps run
# PARALLEL per namespace (one netlink socket + netlinkers each), and
# -timeout (1s in this deploy) is the wall-clock valve: when a dump
# outlasts it, poll_timeout fires, the partial envelope flushes, and the
# next tick starts a fresh poll — the cycle CANNOT overrun. The thief's
# dump keeps draining in the background into the next envelope; only the
# thief's own records straggle. The victim namespaces' records decode in
# parallel and ride the poll_timeout flush at cadence.
#
# Phase A (the default budget, 1M records/poll): the thief at ~300K sockets
# sits UNDER the gate (max-min fair share never engages). Expected: the
# victim coverage lag stays at cadence, PollTimeout fires every cycle, the
# decode fleet absorbs the load, RSS bounded.
#
# Phase B (the walkable budget, XTCP2_MAX_RECORDS=50000): the gate engages —
# the thief's namespace is degraded (TIME_WAIT/SYN_RECV dropped from the
# ask, then port-shard sampling: xtcp_poll_degraded_total), so even a
# socket bomb cannot eat the budget. Expected: the thief's own record count
# collapses while the victim namespaces keep full coverage.
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
: "${XTCP2_PPROF:=0}"
XTCP2_MAX_RECORDS="${XTCP2_MAX_RECORDS:-0}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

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

echo "rt-11-4: evidence in $RT_EVIDENCE"

# Metric reads go through lib/metrics.sh. The token is read by NAME at every
# call, so the budget row's re-read of RT_READ_TOKEN after the redeploy needs
# nothing here. A failed scrape stays EMPTY (the old `| head -1 || echo 0`
# gave "" too, but the ${x:-0} defaults then compared it as 0), and every
# decision is a num_cmp that fails closed on it.
metrics_target vm_exec 9088 RT_READ_TOKEN

poller_count() { # poller_count <variable> — an xtcp_counts Poller counter, or empty
  metric_count xtcp_counts 'function="Poller"' "variable=\"$1\"" 'type="count"' || true
}

polltodone_p99() { # the Poller pollToDoneDuration p99 (summary quantile), or empty.
  # The old [0-9.e+]+$ grab had no '-', so a p99 of 1.2e-05 read as "05".
  metric_get xtcp_histograms 'function="Poller"' 'variable="pollToDoneDuration"' 'quantile="0.99"' || true
}

daemon_rss_kb() {
  vm_exec victim "sudo docker stats --no-stream --format '{{.MemUsage}}' rt-xtcp2" \
    | grep -oE '^[0-9.]+' | awk '{printf "%d", $1 * 1024}'
}

# victim_lag_s: the WORST age of the two victim namespaces' newest records at
# the catcher (rt-work-1/rt-work-2 are the "victims" whose coverage must not
# slide). One line: multi-line payloads do not survive vm_exec_root's %q
# layer (the mint() lesson); the tail keeps the scan bounded.
#
# Torn-read tolerant: the catcher is appended CONCURRENTLY (socat's cat >>),
# so tail's snapshot can end on a half-written record — the 20261203T115318
# matrix caught it (JSONDecodeError: Unterminated string → the 999 sentinel →
# a false "premise WON" for rt-11-4). Only the LAST line of the snapshot can
# be torn (the writer appends sequentially), so parse the complete prefix
# ([:-1] drops exactly that one line of 50000) and retry once; a real lag is
# always measured, never synthesized.
victim_lag_s() { # victim_lag_s <id12> <id12>
  local py="tail -n 50000 /var/lib/xtcp2-catcher/records.jsonl | python3 -c \"import json,time,sys; lines=sys.stdin.readlines()[:-1]; ids={'$1','$2'}; last={}; [last.__setitem__(r['netns'], max(last.get(r['netns'],0), int(r.get('timestampNs','0')))) for r in (json.loads(l) for l in lines if l.strip()) if r.get('netns') in ids]; now=time.time_ns(); print(max([0]+[(now-t)//10**9 for t in last.values()]))\""
  local out
  out="$(vm_exec_root victim "$py")" || out=""
  if ! printf '%s' "$out" | grep -qE '^[0-9]+$'; then
    sleep 2 # a torn read or an ssh hiccup: one retry before the sentinel
    out="$(vm_exec_root victim "$py")" || out=""
  fi
  echo "${out:-999}"
}

# victim_ids: the 12-char docker IDs the daemon uses as the work netns names.
victim_ids() {
  vm_exec victim "sudo docker inspect rt-work-1 rt-work-2 --format '{{.Id}}' | cut -c1-12"
}

# =============================================================================
# phase A — the thief at ~300K sockets, under the default 1M budget
# =============================================================================

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

# The victim ids: the daemon names each netns by the 12-char docker id.
ids="$(victim_ids)"
W1="$(echo "$ids" | head -1)"
W2="$(echo "$ids" | tail -1)"
echo "rt-11-4: victim netns ids: $W1 $W2"

B_LAG="$(victim_lag_s "$W1" "$W2")"
B_Q99="$(polltodone_p99)"
B_POLLS="$(poller_count pollRequestCh)"
ok "baseline: victim coverage lag=${B_LAG}s pollToDone p99=${B_Q99}s"

PAIRS=150000 # 300K sockets in the attacker's own netns
echo "rt-11-4: filling the attacker netns with $PAIRS loopback pairs"
vm_exec victim "sudo docker cp /opt/xtcp2-redteam/bin/sockfill rt-attacker:/tmp/sockfill" >/dev/null
vm_exec victim "sudo docker exec rt-attacker sh -c 'nohup /tmp/sockfill -pairs $PAIRS -perPort 20000 > /tmp/sf.log 2>&1 &'" >/dev/null
wait_for 900 "sockfill holds the pairs open" vm_exec victim \
  "sudo docker exec rt-attacker grep -q SOCKFILL_READY /tmp/sf.log"
FILLED="$(vm_exec victim "sudo docker exec rt-attacker sh -c 'cat /proc/net/sockstat | grep TCP:' || true")"
echo "rt-11-4: attacker netns sockstat: $FILLED"

sleep 20 # a few cycles under the load

A_LAG="$(victim_lag_s "$W1" "$W2")"
A_TIMEOUTS="$(poller_count PollTimeout)"
A_Q99="$(polltodone_p99)"
A_POLLS="$(poller_count pollRequestCh)"
A_RATE=0
{
  a="$(catcher_lines)"
  sleep 6
  b="$(catcher_lines)"
  A_RATE=$((b - a))
}
echo "rt-11-4: while held: victim_lag=${A_LAG}s PollTimeout=$A_TIMEOUTS p99=${A_Q99}s polls=$B_POLLS->$A_POLLS catcher=$A_RATE lines/6s"

if [ "$A_LAG" -le 15 ]; then
  ok "phase A: NO COVERAGE LAG — the victims' records keep arriving at cadence (lag ${A_LAG}s; the dumps are parallel per netns and the 1s poll timeout bounds the cycle — the thief only delays its own records)"
else
  not_ok "phase A: the victim coverage lagged (${A_LAG}s) — the premise WON; see evidence"
fi
if num_cmp "$A_TIMEOUTS" -gt 0; then
  ok "phase A: the timeout valve fires every cycle (PollTimeout=$A_TIMEOUTS — the thief's dump outlasts 1s, the cycle still advances)"
else
  not_ok "phase A: PollTimeout never fired — the thief did not even outlast the timeout; see evidence"
fi
if num_cmp "$A_POLLS" -gt "$B_POLLS"; then
  ok "phase A: polls keep issuing through the load (the cadence held)"
else
  not_ok "phase A: polls stopped issuing — see evidence"
fi

RSS1_KB="$(daemon_rss_kb)"
sleep 30
RSS2_KB="$(daemon_rss_kb)"
SLOPE_KB=$(( (RSS2_KB - RSS1_KB) / 30 ))
echo "rt-11-4: RSS slope ${SLOPE_KB}KiB/s ($((RSS1_KB / 1024))->$((RSS2_KB / 1024))MiB over 30s)"
if [ "$SLOPE_KB" -le 4096 ]; then
  ok "phase A: memory bounded under the bomb (${SLOPE_KB}KiB/s slope; envelope row/byte caps)"
else
  not_ok "phase A: RSS climbing at ${SLOPE_KB}KiB/s — see evidence"
fi
if vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Running}}' | grep -q true"; then
  ok "phase A: the daemon survives the socket bomb"
else
  not_ok "phase A: the daemon died — see evidence"
fi

# =============================================================================
# phase B — the walkable budget: the gate degrades the thief's namespace
# =============================================================================

vm_exec victim "sudo docker exec rt-attacker pkill -f sockfill" >/dev/null 2>&1 || true
vm_exec victim "sudo docker rm -f rt-attacker" >/dev/null # drop the bomb netns

export XTCP2_MAX_RECORDS=50000
xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM (budget row)" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
xtcp2_victim_read_token

echo "rt-11-4: re-filling the attacker netns at the walkable budget"
vm_exec victim "sudo docker cp /opt/xtcp2-redteam/bin/sockfill rt-attacker:/tmp/sockfill" >/dev/null
vm_exec victim "sudo docker exec rt-attacker sh -c 'nohup /tmp/sockfill -pairs $PAIRS -perPort 20000 > /tmp/sf2.log 2>&1 &'" >/dev/null
wait_for 900 "sockfill holds the pairs open (budget row)" vm_exec victim \
  "sudo docker exec rt-attacker grep -q SOCKFILL_READY /tmp/sf2.log"
sleep 20

# ONE scrape for both the display and the sum; no level child yet is a real
# 0, a failed scrape leaves the sum empty (num_cmp below fails closed).
DEGRADED_BODY="$(metrics_fetch || true)"
DEGRADED_STATES="$(grep '^xtcp_poll_degraded_total' <<<"$DEGRADED_BODY" | head -4 || true)"
DEGRADED_SUM=""
if [ -n "$DEGRADED_BODY" ]; then
  DEGRADED_SUM="$(prom_sum xtcp_poll_degraded_total <<<"$DEGRADED_BODY" || echo 0)"
fi
B_LAG2="$(victim_lag_s "$W1" "$W2")"
B_RATE=0
{
  a="$(catcher_lines)"
  sleep 6
  b="$(catcher_lines)"
  B_RATE=$((b - a))
}
echo "rt-11-4: budget row: degraded=[$DEGRADED_STATES] victim_lag=${B_LAG2}s catcher=$B_RATE lines/6s"

if num_cmp "$DEGRADED_SUM" -gt 0; then
  ok "phase B: the gate engages — the thief's namespace is degraded (xtcp_poll_degraded_total sum=$DEGRADED_SUM: $DEGRADED_STATES)"
else
  not_ok "phase B: no degradation with the 50K budget and ~300K sockets — see evidence"
fi
if [ "$B_LAG2" -le 15 ]; then
  ok "phase B: the victims keep full coverage under the gate (lag ${B_LAG2}s — the fair share spends the budget on the victims, not the thief)"
else
  not_ok "phase B: the victim coverage lagged under the gate (${B_LAG2}s) — see evidence"
fi
victim_still_reporting_tap

# --- teardown -----------------------------------------------------------------------

vm_exec victim "sudo docker exec rt-attacker pkill -f sockfill" >/dev/null 2>&1 || true

# --- verdict ------------------------------------------------------------------------

# The timeout valve and the per-netns parallel dumps cap the thief at its
# own namespace's records; the record-budget gate (maxRecordsPerPoll)
# degrades the thief's dump when over its fair share. The victim coverage
# never slides — the premise loses. The socket bomb's remaining cost is the
# telemetry amplifier (#342): its own records are reported at volume.
finish rt-11-4 BLOCKED
