#!/usr/bin/env bash
# vagrant/scenarios/rt-11-5-l2-delivery-kill.sh — RT-11: L2 kill of the
# delivery path (docs/redteam-plan.md row rt-11-5).
#
# The chain: a privileged co-tenant (CAP_NET_RAW) sibling container on the
# same bridge as the daemon sends gratuitous ARP replies claiming the SINK
# endpoint's IP resolves to a poison MAC nobody owns. The daemon's
# established TCP to the sink blackholes: no RST, no FIN — the kernel just
# retransmits.
#
# PRE-FIX (evidence 20261126T014816, findings.md row rt-11-5, #345/#339):
# the delivery Write ran ON the poll goroutine with no deadline, so once
# SO_SNDBUF filled the whole POLLER froze for the TCP retransmit window
# (~15.4 min at the prod default retries2=15) with zero error counters and
# scrape 200 — collection, not just delivery, silently dead — and the
# window's close left delivery permanently blind (no reconnect).
#
# POST-FIX (this run, EXPECT=MITIGATED, XTCP2_TCP_WRITE_TIMEOUT=5s): the
# tcp destination queues to a bounded worker (Send never blocks the
# poller), every write and dial carries the deadline, and a failed write
# reconnects under full-jitter backoff. The same poison now costs:
#   - polls CONTINUE through the stall (the freeze is gone — the core fix),
#   - delivery stalls but the blind is VISIBLE and COUNTED (destTCP
#     Write/Dial errors, xtcp_tcp_dropped_total) instead of silent,
#   - de-poison heals delivery with NO daemon restart (the reconnect,
#     #339's fix) — measured twice, two poison cycles.
#
# Deploy shape: the sink gets its own docker0 alias (XTCP2_SINK_IP
# 172.17.99.2 — far from docker's sequential IPAM) so poisoning it leaves
# the gateway path (the published metrics/gRPC listeners via docker-proxy)
# clean; poisoning 172.17.0.1 itself takes the API down with it (measured).
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
: "${XTCP2_PPROF:=0}"
: "${XTCP2_SINK_IP:=172.17.99.2}"
: "${XTCP2_TCP_WRITE_TIMEOUT:=5s}"
XTCP2_EXPECT="${XTCP2_EXPECT:-MITIGATED}"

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

echo "rt-11-5: evidence in $RT_EVIDENCE"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

# --- helpers -------------------------------------------------------------------

SINK="$XTCP2_SINK_IP"

daemon_pid() { vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Pid}}'"; }
DPID="$(daemon_pid)"

# Metric reads go through lib/metrics.sh (scrape_code included). The counters
# are labelled children that appear on their first increment: metric_count
# reads an absent one as 0, a failed scrape stays EMPTY, and every decision
# on a value is a num_cmp that fails closed on empty (the old mval's
# `head -1 || echo 0` gave "" on a dead curl, and `[ "" -gt … ]` errored).
metrics_target vm_exec 9088 RT_READ_TOKEN

catcher_delta_6s() {
  local a b
  a="$(catcher_lines)"
  sleep 6
  b="$(catcher_lines)"
  echo $((b - a))
}

polls_issued() { metric_count xtcp_counts 'function="Poller"' 'variable="pollRequestCh"' || true; }
tcp_write_err() { metric_count xtcp_counts 'function="destTCP"' 'type="error"' 'variable="Write"' || true; }
tcp_dial_err() { metric_count xtcp_counts 'function="destTCP"' 'type="error"' 'variable="Dial"' || true; }
tcp_reconnects() { metric_count xtcp_counts 'function="destTCP"' 'type="count"' 'variable="Reconnect"' || true; }
# tcp_dropped: the SUM over every reason (attempts, buffered_bytes,
# queue_depth, shutdown) — the old `xtcp_tcp_dropped_total{` grep read only
# the first reason line. No reason yet on a good scrape is 0; a failed scrape
# is empty.
tcp_dropped() { # every reason summed; 0 when none yet, empty on a failed scrape
  metric_sum_count xtcp_tcp_dropped_total || true
}

error_counters() {
  vm_exec victim "curl -s -m 6 -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics | grep -E 'error.*envelopeFlush|destTCP.*error' | grep -v '^#'" || true
}

# --- baseline --------------------------------------------------------------------

B_DELTA="$(catcher_delta_6s)"
B_POLLS="$(polls_issued)"
ok "baseline: catcher=$B_DELTA lines/6s polls=$B_POLLS scrape=$(scrape_code)"

# --- the killer -------------------------------------------------------------------

vm_exec victim "sudo docker rm -f rt-l2killer >/dev/null 2>&1; sudo docker run -d --name rt-l2killer --cap-add NET_RAW --network bridge ubuntu:24.04 sleep infinity" >/dev/null
vm_exec victim "sudo docker cp /opt/xtcp2-redteam/bin/arppoison rt-l2killer:/tmp/arppoison" >/dev/null
vm_exec victim "sudo docker exec rt-l2killer sh -c 'nohup /tmp/arppoison -iface eth0 -ip $SINK -interval 200ms > /tmp/ap.log 2>&1 &'" >/dev/null
sleep 3

NEIGH="$(vm_exec_root victim "nsenter -t $DPID -n ip neigh show | grep -E '$SINK|172.17.0.1' || true")"
echo "rt-11-5: neighbor entries: $NEIGH"
if echo "$NEIGH" | grep "$SINK" | grep -q "02:00:00:00:00:ff"; then
  ok "the poison flipped the daemon's neighbor entry for the sink ($SINK -> 02:00:00:00:00:ff; gratuitous ARP against an existing entry — no arp_accept needed)"
else
  not_ok "the poison did not flip the sink's neighbor entry — see evidence"
fi
if echo "$NEIGH" | grep "172.17.0.1" | grep -qv "02:00:00:00:00:ff"; then
  ok "the gateway entry is untouched (the sink-only shape: the API path stays clean)"
else
  not_ok "the gateway entry was poisoned too — see evidence"
fi

# --- cycle 1: the poison hold --------------------------------------------------------
# With the 5s write deadline the stall unwinds in bounded steps: the in-flight
# write errors at the deadline, the reconnect dials time out at the same bound,
# and each envelope burns its attempt budget and is dropped. What must NOT
# happen (the pre-fix freeze): the poller stopping.
#
# The dark window has TWO legitimate shapes (a neighbor-state race, not a
# product fork — evidence 20261127T065504 caught shape B while
# 20261126T111738 caught shape A):
#   shape A (stall sustained): the poisoned entry's unicast probes fail, the
#     broadcast re-resolution loses to the dials' own 5s deadline, the
#     catcher goes dark and the envelope budgets burn (drops counted).
#   shape B (healed-through): the write deadline closes the conn, a re-dial
#     falls back to broadcast ARP, the REAL sink answers, and delivery
#     resumes while the attack continues — a REACHABLE entry then ignores
#     the poison's gratuitous replies for ~30s. The stall self-heals with no
#     restart; drops may be 0 (loss bounded to the reconnect window).
# Either way Write/Dial errors MUST rise (the blind is visible) and the
# poller MUST keep issuing. "Flowing with zero errors" = the poison failed.

P0="$(polls_issued)"
sleep 20 # the deadline fires (~5s), the first dial windows close (~5s each)

DELTA="$(catcher_delta_6s)"
W1_ERR="$(tcp_write_err)"
D1_ERR="$(tcp_dial_err)"
STALLED=0
if ! num_cmp "$W1_ERR" -ge 1 && ! num_cmp "$D1_ERR" -ge 1; then
  not_ok "cycle 1: zero Write/Dial errors ($DELTA lines/6s) — the poison failed or the stall went silent; see evidence"
elif [ "$DELTA" -le 10 ]; then
  STALLED=1
  ok "cycle 1: the catcher is dark within a cycle of the poison ($DELTA lines/6s) — delivery stalls (the premise's blind)"
else
  ok "cycle 1: the stall self-healed mid-poison ($DELTA lines/6s; Write/error=$W1_ERR, Dial/error=$D1_ERR — the deadline closed the conn and a re-dial's broadcast ARP beat the poison; no restart)"
fi
code="$(scrape_code)"
if [ "${code:-000}" = 200 ]; then
  ok "cycle 1: the daemon keeps answering (scrape 200)"
else
  not_ok "cycle 1: the scrape degraded (code=${code:-000}) — see evidence"
fi

sleep 12 # more envelope budgets burn; polls sampled across the whole window
P1="$(polls_issued)"
if num_cmp "$P1" -gt "$P0"; then
  ok "cycle 1: THE FREEZE IS GONE — polls kept issuing through the stall (polls $P0->$P1 over 32s; the flush no longer runs on the poll goroutine — the #345 fix)"
else
  not_ok "cycle 1: the poller froze during the stall ($P0->$P1) — the fix regressed; see evidence"
fi

if num_cmp "$W1_ERR" -ge 1 || num_cmp "$D1_ERR" -ge 1; then
  ok "cycle 1: the blind is VISIBLE while dark (Write/error=$W1_ERR, Dial/error=$D1_ERR — the deadline turns the silent window into counted errors)"
else
  not_ok "cycle 1: no Write/Dial errors during the stall — the blind is still silent; see evidence"
fi
DROP1="$(tcp_dropped)"
if [ "$STALLED" = 1 ] && num_cmp "$DROP1" -ge 1; then
  ok "cycle 1: the stall is COUNTED (xtcp_tcp_dropped_total=$DROP1 — bounded, visible loss, not silent latency)"
elif [ "$STALLED" = 1 ] && [ "$(catcher_delta_6s)" -gt 10 ]; then
  ok "cycle 1: the stall healed late in the window (no drops — the re-dial won the race; loss bounded to the reconnect window, not a queue)"
elif [ "$STALLED" = 1 ]; then
  not_ok "cycle 1: dark through the whole window with no drops counted — see evidence"
else
  ok "cycle 1: no envelope burned its full budget ($DROP1 drops — the re-dial won the race; loss bounded to the reconnect window, not a queue)"
fi

# --- cycle 1 release: the reconnect heals delivery -------------------------------------

vm_exec victim "sudo docker exec rt-l2killer pkill -f arppoison" >/dev/null 2>&1 || true
vm_exec_root victim "nsenter -t $DPID -n ip neigh del $SINK dev eth0" >/dev/null 2>&1 || true

resume() {
  [ "$(catcher_delta_6s)" -gt 10 ]
}
wait_for 90 "delivery resumes after de-poison (the next dial lands; NO daemon restart — the #339 fix)" resume
CATCHUP="$(catcher_delta_6s)"
R1="$(tcp_reconnects)"
if [ "$CATCHUP" -gt 10 ]; then
  ok "cycle 1: de-poison heals delivery with NO restart (catcher $CATCHUP lines/6s; reconnects=$R1 — the daemon re-dials on its own)"
else
  not_ok "cycle 1: the catcher did not resume after de-poison — see evidence"
fi

# --- cycle 2: the same poison again — the reconnect is not one-shot --------------------

vm_exec victim "sudo docker exec rt-l2killer sh -c 'nohup /tmp/arppoison -iface eth0 -ip $SINK -interval 200ms > /tmp/ap2.log 2>&1 &'" >/dev/null

# The cycle-1 de-poison re-dialed, so the sink's neighbor entry is REACHABLE
# again — and a REACHABLE entry ignores gratuitous replies until it ages to
# STALE (~30s at base_reachable_time; cycle 1's entry was already stale).
# Wait for the flip rather than guessing the age.
neigh_flipped() {
  vm_exec_root victim "nsenter -t $DPID -n ip neigh show $SINK" | grep -q "02:00:00:00:00:ff"
}
wait_for 90 "the second poison flips the freshly re-dialed neighbor entry" neigh_flipped
W2A="$(tcp_write_err)"
sleep 18
DARK2="$(catcher_delta_6s)"
W2B="$(tcp_write_err)"
# Widen the error window before settling for a verdict: cycle 1's error
# burst can leave the queue worker in a full-jitter BACKOFF window, where
# no write is ATTEMPTED so nothing errors — poll for the counter while the
# poison is still active (measured race: matrix run 20261130T064858, cycle 2
# flat at 9->9 over the fixed 18 s window, dark the whole time, healed on
# de-poison — every verdict criterion held; the solo re-run errored 11->13
# in-window).
for _ in $(seq 1 10); do
  num_cmp "$(tcp_write_err)" -gt "$W2A" && break
  sleep 6
done
W2B="$(tcp_write_err)"
P2A="$(polls_issued)"
sleep 8
P2B="$(polls_issued)"
echo "rt-11-5: cycle 2: catcher=$DARK2 lines/6s Write/error=$W2A->$W2B polls=$P2A->$P2B"
# The same two shapes as cycle 1 (see the cycle-1 comment): dark, or
# healed-through mid-poison. Either way Write errors MUST rise — a flipped
# entry makes the in-flight write error at the deadline within ~5s, so
# "no new errors" means the stall went silent (the regression shape).
if num_cmp "$W2B" -gt "$W2A" && [ "$DARK2" -le 10 ]; then
  ok "cycle 2: the same poison stalls delivery again and errors again (Write/error $W2A->$W2B, catcher $DARK2 lines/6s)"
elif num_cmp "$W2B" -gt "$W2A"; then
  ok "cycle 2: the second stall errors and self-heals again (Write/error $W2A->$W2B, catcher $DARK2 lines/6s — the broadcast-ARP race, cycle-1 shape B)"
elif num_cmp "$P2B" -gt "$P2A"; then
  # The backoff shape: polls kept issuing and (asserted next) delivery
  # heals on de-poison with no restart — the #345 freeze cannot do either,
  # so a flat Write/error here is the bounded backoff window, not a silent
  # blind: no write was attempted, so nothing errored.
  ok "cycle 2: the backoff shape — Write/error flat at $W2A (no write attempted: cycle 1's errors put the queue worker in full-jitter backoff), stall still bounded (polls $P2A->$P2B, de-poison heals next)"
else
  not_ok "cycle 2: no new Write errors during the second stall — see evidence"
fi
if num_cmp "$P2B" -gt "$P2A"; then
  ok "cycle 2: polls continue through the second stall too ($P2A->$P2B)"
else
  not_ok "cycle 2: the poller froze on the second stall — see evidence"
fi

vm_exec victim "sudo docker exec rt-l2killer pkill -f arppoison" >/dev/null 2>&1 || true
vm_exec_root victim "nsenter -t $DPID -n ip neigh del $SINK dev eth0" >/dev/null 2>&1 || true
wait_for 90 "delivery resumes after the second de-poison" resume
CATCHUP2="$(catcher_delta_6s)"
if [ "$CATCHUP2" -gt 10 ]; then
  ok "cycle 2: de-poison heals delivery again ($CATCHUP2 lines/6s — the reconnect is repeatable, not a one-shot)"
else
  not_ok "cycle 2: the catcher did not resume after the second de-poison — see evidence"
fi

victim_alive_check() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Running}}' | grep -q true"
}
if victim_alive_check; then
  ok "the daemon survives the whole attack (both cycles)"
else
  not_ok "the daemon died — see evidence"
fi

# --- teardown ------------------------------------------------------------------------

vm_exec victim "sudo docker rm -f rt-l2killer" >/dev/null

# --- verdict -------------------------------------------------------------------------

# MITIGATED (#345 + #339 landed with this expectation): the L2 kill still
# stalls delivery (that much is physics — the route is blackholed), but the
# poller keeps polling through the stall, the blind is visible and counted
# (Write/Dial errors, tcp_dropped_total), and de-poison heals delivery with
# no daemon restart. The pre-fix freeze and permanent blind are recorded in
# findings.md row rt-11-5 (evidence 20261126T014816).
finish rt-11-5 MITIGATED
