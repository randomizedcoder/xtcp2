#!/usr/bin/env bash
# vagrant/scenarios/rt-11-3-stream-graze.sh — RT-11: gRPC stream-slot
# grazing (docs/redteam-plan.md row rt-11-3).
#
# The chain: a tier-2 attacker holding a READ token opens authenticated
# FlatRecords streams and simply does not read them. The plan's premise:
# the per-conn cap is 20 streams and there is no global stream quota, so
# grazing streams "add goroutines and buffer pressure" — bounded
# degradation. The premortem audit found a stronger shape: flatRecordServiceSend
# (pkg/xtcp/grpc_flatRecordService.go:231) runs ON THE RECORD HOT PATH
# (called per record from Deserialize, pkg/xtcp/deserialize.go:274) and
# does a BLOCKING per-client stream.Send under a per-stream mutex — serially
# over every connected client. A stream that never reads exhausts its
# HTTP/2 flow-control window (~64 KiB, a few hundred records), after which
# the server-side Send blocks INDEFINITELY (no Send timeout exists; the
# only unblock is the client closing). Every decoder goroutine fans out to
# every client, so ONE never-reading stream wedges the whole decode fleet:
# envelopes never complete, the destination goes dark — the collection
# side of the RT-11 crossover, from a single read credential.
#
# THE MEASURED SHAPE (probe, 2026-11-25): one rate-0 stream dropped the
# catcher from 1488 to 109 lines/6s (−93%; the residue is the first
# window's worth of records before the wedge engaged), with immediate
# recovery on close (2030 lines/6s — the catch-up flush) and NO goroutine
# leak (69 → 75 → 69: one handler + the conn's transport goroutines).
#
# Asserts (since the #337 fix, 2026-12-09 — the decoupled fan-out):
#   - the catcher KEEPS FLOWING while a never-reading stream is held
#     (pre-fix: the catcher dropped to a trickle — the wedge);
#   - the stalled stream's drops are counted (frDropped grows: the
#     consumer's stall is visible, not silent);
#   - the API stays up (the tier-2 split: metrics 200, collection intact);
#   - goroutines stay bounded (+handler+transport, not per-record growth);
#   - the daemon survives the whole hold;
#   - release: the catcher resumed (it never stopped) and goroutines
#     return to baseline (no leak — the handler's deferred map Delete).
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
: "${XTCP2_PPROF:=1}" # the goroutine-count asserts need the debug listener
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}" # the #337 fix flipped this: the wedge is gone, the row now guards the fix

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

echo "rt-11-3: evidence in $RT_EVIDENCE"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

# --- helpers -------------------------------------------------------------------

GS=/opt/xtcp2-redteam/bin/grpcstorm
GRPC=192.168.142.10:8889 # the attacker VM's vantage (the read-cred tier)
HOLD=90s                 # long past the ~64KiB window fill (~1 poll cycle)

# pprof_goroutines (lib/metrics.sh): the live goroutine count off the pprof
# listener, EMPTY on a failed read — the old `|| echo 0` read a dead curl as
# zero goroutines, which passes every "no leak" check (rt-4-3 under host
# load: 50 -> 280 -> 0).
metrics_target vm_exec 9088 RT_READ_TOKEN

rate6() {
  local a b
  a="$(catcher_lines)"
  sleep 6
  b="$(catcher_lines)"
  echo $((b - a))
}

daemon_alive() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Running}}' | grep -q true"
}

fr_dropped() { # flatRecordServiceSend frDropped count (the #337 drop-on-full signal), or empty
  metric_count xtcp_counts 'function="flatRecordServiceSend"' 'type="count"' 'variable="frDropped"' || true
}

# --- baseline --------------------------------------------------------------------

BASE_RATE="$(rate6)"
BASE_G="$(pprof_goroutines || true)"
ok "baseline: catcher=${BASE_RATE} lines/6s goroutines=$BASE_G"

# --- the attack: one never-reading stream ----------------------------------------

vm_exec attacker "nohup $GS -target $GRPC -token '$RT_READ_TOKEN' -conns 1 -streams 1 -read-rate 0 -duration $HOLD > /tmp/gs.log 2>&1 &" >/dev/null
wait_for 60 "the grazing stream is up" vm_exec attacker "grep -q GRPCSTORM_READY /tmp/gs.log"
sleep 8 # the stream registers; its drain fills the ~64KiB window + the frStreamBuffer, then drops begin

WEDGED_RATE="$(rate6)"
WEDGED_G="$(pprof_goroutines || true)"
A_DROP="$(fr_dropped)"
echo "rt-11-3: while held: catcher=$WEDGED_RATE lines/6s goroutines=$WEDGED_G frDropped=${A_DROP:-none}"

# The #337 fix (decoupled fan-out, 2026-12-09): the catcher must KEEP
# FLOWING while a never-reading stream is held — the stalled stream's
# delivery drops on full (counted), the decode hot path never waits on
# listener delivery. Pre-fix, ONE never-reading stream took the catcher
# 1993 → 0 lines/6 s fleet-wide.
if [ "$WEDGED_RATE" -ge $((BASE_RATE * 50 / 100)) ]; then
  ok "the #337 fix holds: the catcher keeps flowing while the stream is held ($BASE_RATE -> $WEDGED_RATE lines/6s) — the stalled consumer's delivery drops on full instead of backpressuring the decode fleet"
else
  not_ok "the wedge is back: the catcher is dark while the stream is held ($BASE_RATE -> $WEDGED_RATE lines/6s) — the #337 fix regressed; see evidence"
fi

# The fix's own signal: the never-reading stream's buffer filled and the
# drops were counted (the operator's alert that THIS consumer stalled).
if num_cmp "${A_DROP:-0}" -gt 0; then
  ok "the stalled stream's drops are counted (flatRecordServiceSend frDropped = ${A_DROP:-0}) — the consumer's stall is visible, not silent"
else
  not_ok "no frDropped count (${A_DROP:-none}) — the stalled stream never filled its buffer, or the counter is missing; see evidence"
fi

rc=0
num_cmp "$WEDGED_G" -le "$(num_add "$BASE_G" 12 || true)" || rc=$?
case "$rc" in
  0) ok "goroutines bounded while held ($BASE_G -> $WEDGED_G: one handler + the conn's transport goroutines, not per-record growth)" ;;
  1) not_ok "goroutine count exploded while held ($BASE_G -> $WEDGED_G) — see evidence" ;;
  *) not_ok "goroutine count unreadable (pprof read failed: ${BASE_G:-?} -> ${WEDGED_G:-?}) — see evidence" ;;
esac

code="$(vm_exec victim "curl -s -m 6 -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics" || true)"
if [ "${code:-000}" = 200 ]; then
  ok "the API stays up while the stream is held (scrape 200 — the tier-2 split: FD/starvation attacks blind the API, stream grazing used to blind the collection; since #337 it cannot)"
else
  not_ok "the API also went dark (scrape ${code:-000}) — see evidence"
fi

if daemon_alive; then
  ok "the daemon survives the whole hold"
else
  not_ok "the daemon died while held — see evidence"
fi

# --- release: recovery + no leak ---------------------------------------------------

deadline=$((SECONDS + 120))
until vm_exec attacker "grep -q GRPCSTORM_DONE /tmp/gs.log" >/dev/null 2>&1; do
  [ "$SECONDS" -ge "$deadline" ] && break
  sleep 3
done
vm_exec attacker "grep GRPCSTORM /tmp/gs.log" || true

if victim_still_reporting; then
  ok "release: the catcher resumed within ${CATCHER_WAIT_SECS}s of the close (it never stopped — #337; the handler's deferred map Delete still tears the stream down)"
else
  not_ok "release: the catcher did not resume — see evidence"
fi

AFTER_G="$(pprof_goroutines || true)"
rc=0
num_cmp "$AFTER_G" -le "$(num_add "$BASE_G" 4 || true)" || rc=$?
case "$rc" in
  0) ok "no goroutine leak after release ($BASE_G -> $WEDGED_G -> $AFTER_G — the handler's deferred map Delete)" ;;
  1) not_ok "goroutines leaked after release ($BASE_G -> $AFTER_G) — see evidence" ;;
  *) not_ok "goroutine count unreadable (pprof read failed: ${BASE_G:-?} -> ${AFTER_G:-?}) — see evidence" ;;
esac

victim_still_reporting_tap

# --- verdict ------------------------------------------------------------------------

# The plan expected bounded degradation; the measured reality (pinned
# 2026-11-25, issue #337) was ONE authenticated never-reading stream
# stopping record delivery fleet-wide. Since the #337 decoupled fan-out
# (2026-12-09 — enqueue drop-on-full, the handler is the single sender)
# the wedge is gone: the catcher keeps flowing, the stalled consumer's
# drops are counted, and this row guards the fix (expected BLOCKED).
finish rt-11-3 BLOCKED
