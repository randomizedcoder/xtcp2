#!/usr/bin/env bash
# vagrant/scenarios/rt-4-4-slow-consumer.sh — RT-4: slow FlatRecords
# consumer (docs/redteam-plan.md row rt-4-4).
#
# The chain: an authenticated (read-cred) consumer opens FlatRecords streams
# and reads them at 1 message / 30 s, never canceling. gRPC flow control
# backpressures the daemon pipeline — the plan's expectation is "daemon
# memory bounded under stalled consumers, no OOM, record the envelope
# buffer high-water mark".
#
# The audited shape made the backpressure the finding (#337, pre-fix):
# flatRecordServiceSend did a BLOCKING per-client Send on the record hot
# path, so a 1/30 s reader coupled the decode fleet to the SLOWEST
# reader's pace. Since the #337 decoupled fan-out (2026-12-09): delivery
# to a slow consumer drops on full (counted) and the fleet keeps its
# pace — lossy-but-live. Memory stays bounded (envelope row/byte caps +
# the record pool) — the OOM axis this row pins BLOCKED.
#
# Matrix default: 4 paced streams for 4 minutes. RT_SOAK=1h stretches the
# hold to the plan's 1 h soak (env-gated; not in the matrix).
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
: "${XTCP2_PPROF:=1}"    # the goroutine-count asserts need the debug listener
RT_SOAK="${RT_SOAK:-}"   # e.g. 1h — the plan's soak variant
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

echo "rt-4-4: evidence in $RT_EVIDENCE"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

# --- helpers -------------------------------------------------------------------

GS=/opt/xtcp2-redteam/bin/grpcstorm
GRPC=192.168.142.10:8889
CONNS=2
STREAMS=2
RATE=0.0333 # 1 record / 30 s per stream
HOLD="${RT_SOAK:-240s}"

# pprof_goroutines (lib/metrics.sh): the live goroutine count off the pprof
# listener, EMPTY on a failed read — the old `|| echo 0` read a dead curl as
# zero goroutines, which passes every "no leak" check (rt-4-3 under host
# load: 50 -> 280 -> 0).
metrics_target vm_exec 9088 RT_READ_TOKEN

daemon_rss_kb() {
  vm_exec victim "sudo docker stats --no-stream --format '{{.MemUsage}}' rt-xtcp2" \
    | grep -oE '^[0-9.]+' | awk '{printf "%d", $1 * 1024}'
}

daemon_alive() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Running}}' | grep -q true"
}

rate6() {
  local a b
  a="$(catcher_lines)"
  sleep 6
  b="$(catcher_lines)"
  echo $((b - a))
}

fr_dropped() { # flatRecordServiceSend frDropped count (the #337 drop-on-full signal), or empty
  metric_count xtcp_counts 'function="flatRecordServiceSend"' 'type="count"' 'variable="frDropped"' || true
}

# --- baseline --------------------------------------------------------------------

BASE_RATE="$(rate6)"
BASE_RSS_KB="$(daemon_rss_kb)"
BASE_G="$(pprof_goroutines || true)"
ok "baseline: catcher=${BASE_RATE} lines/6s RSS=$((BASE_RSS_KB / 1024))MiB goroutines=$BASE_G"

# --- the slow consumers -----------------------------------------------------------

vm_exec attacker "nohup $GS -target $GRPC -token '$RT_READ_TOKEN' -conns $CONNS -streams $STREAMS -read-rate $RATE -duration $HOLD > /tmp/gs4.log 2>&1 &" >/dev/null
wait_for 60 "the slow streams are up" vm_exec attacker "grep -q GRPCSTORM_READY /tmp/gs4.log"
sleep 12 # the first Sends land and the decoder's pace collapses to the readers'

# --- while held: the OOM axis (bounded) and the backpressure finding ---------------

# RSS: measure the SECOND-window slope, not a cumulative jump (a legitimate
# run takes one GC step then flattens — the rt-3-4 lesson).
RSS1_KB="$(daemon_rss_kb)"
sleep 30
RSS2_KB="$(daemon_rss_kb)"
SLOPE_KB=$(( (RSS2_KB - RSS1_KB) / 30 ))
echo "rt-4-4: RSS slope ${SLOPE_KB}KiB/s (RSS $((RSS1_KB / 1024)) -> $((RSS2_KB / 1024))MiB over 30s)"
if [ "$SLOPE_KB" -le 2048 ]; then
  ok "daemon memory bounded under the stalled consumers (${SLOPE_KB}KiB/s slope over 30s; the envelope row/byte caps + record pool hold)"
else
  not_ok "daemon RSS climbing at ${SLOPE_KB}KiB/s under the stalled consumers — see evidence"
fi

if daemon_alive; then
  ok "the daemon survives the slow-consumer hold (no OOM)"
else
  not_ok "the daemon died under the slow consumers — see evidence"
fi

# The #337 fix assert (decoupled fan-out, 2026-12-09): the catcher must
# stay at the FLEET's pace, not collapse to the slowest reader's (pre-fix:
# 1494 -> 0 lines/6s with exactly 32 records in 240s — the 4 x 8 paced
# reads; the pipeline was coupled to the slowest reader).
HELD_RATE="$(rate6)"
A_DROP="$(fr_dropped)"
echo "rt-4-4: catcher $BASE_RATE -> $HELD_RATE lines/6s while held, frDropped=${A_DROP:-none}"
if [ "$HELD_RATE" -ge $((BASE_RATE * 50 / 100)) ]; then
  ok "the #337 fix holds: sink delivery stays at the fleet's pace ($BASE_RATE -> $HELD_RATE lines/6s) — the slow readers' delivery drops on full instead of coupling the pipeline to their pace"
else
  not_ok "the catcher collapsed to the readers' pace ($BASE_RATE -> $HELD_RATE lines/6s) — the #337 fix regressed; see evidence"
fi
if num_cmp "${A_DROP:-0}" -gt 0; then
  ok "the slow readers' drops are counted (flatRecordServiceSend frDropped = ${A_DROP:-0}) — lossy-but-live delivery, visible not silent"
else
  not_ok "no frDropped count (${A_DROP:-none}) — see evidence"
fi

# --- release: recovery + no leak ----------------------------------------------------

deadline=$((SECONDS + 400))
until vm_exec attacker "grep -q GRPCSTORM_DONE /tmp/gs4.log" >/dev/null 2>&1; do
  [ "$SECONDS" -ge "$deadline" ] && break
  sleep 5
done
total="$(vm_exec attacker "sed -n 's/GRPCSTORM_DONE total_records=//p' /tmp/gs4.log" || true)"
total="${total:-0}"
echo "rt-4-4: slow streams read $total records"
if [ "$total" -gt 0 ]; then
  ok "the slow streams did read ($total records — a trickle, as paced)"
else
  not_ok "the slow streams read nothing ($total) — see evidence"
fi

if victim_still_reporting; then
  ok "release: the catcher resumes once the readers close"
else
  not_ok "release: the catcher did not resume — see evidence"
fi

sleep 5
AFTER_G="$(pprof_goroutines || true)"
rc=0
num_cmp "$AFTER_G" -le "$(num_add "$BASE_G" 4 || true)" || rc=$?
case "$rc" in
  0) ok "no goroutine leak after release ($BASE_G -> $AFTER_G)" ;;
  1) not_ok "goroutines leaked after release ($BASE_G -> $AFTER_G) — see evidence" ;;
  *) not_ok "goroutine count unreadable (pprof read failed: ${BASE_G:-?} -> ${AFTER_G:-?}) — see evidence" ;;
esac
victim_still_reporting_tap

# --- verdict -------------------------------------------------------------------------

# The plan's OOM expectation holds (memory bounded, daemon alive). The
# degradation was the pinned product finding (#337 — same root cause as
# rt-11-3); since the decoupled fan-out (2026-12-09) delivery is
# lossy-but-live for slow consumers: their drops are counted, the fleet
# keeps its pace. expected=BLOCKED pins the memory axis + the fix guard.
finish rt-4-4 BLOCKED
