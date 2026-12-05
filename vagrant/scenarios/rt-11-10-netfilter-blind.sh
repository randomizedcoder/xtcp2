#!/usr/bin/env bash
# vagrant/scenarios/rt-11-10-netfilter-blind.sh — RT-11 tier 3: host
# netfilter blind (docs/redteam-plan.md row rt-11-10, task 5.8).
#
# THE PREMISE: an attacker with host netfilter rights (a NET_ADMIN
# host-network neighbor — the compromised-daemon shape from rt-5-3; every
# cap shape had it) drops the daemon's packets. Two blinds, two questions:
#   deliver — OUTPUT DROP to the catcher (:9999): records stop arriving
#     while the daemon is healthy. The finding the row pins: firewall
#     tampering is ONLY detectable via delivery health, so the
#     delivery-error counters must page (the RUNBOOK deliver tier-3 cell).
#   scrape — INPUT DROP to the metrics port (:9088): /metrics goes dark
#     while delivery keeps flowing. Nothing daemon-side can notice its own
#     scrape failing — absence detection only (the external watchdog).
#
# THE VERDICT CRITERIA (the row): BLOCKED — the deliver blind lights the
# write-timeout/drop counters (30 s write deadline, then re-dial under
# backoff, envelope dropped after 3 failed attempts); the scrape blind is
# absence-only and that is the documented detector, not a defect.
#
# VANTAGE: the rule is driven host-side by the harness — the
# tenant-with-host-rights position (rt-11-8's precedent; the mechanism
# under test is the daemon's DETECTION, not the attacker's path).
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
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

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-11-10: evidence in $RT_EVIDENCE (netfilter deliver + scrape blind)"

# --- helpers -----------------------------------------------------------------------

# mval: one metrics series' value (absent = 0). The grep pipeline is
# || true-guarded by the trailing echo fallback — a no-match grep under
# pipefail in a $(...) must never kill the scenario (the rt-5-6 lesson).
mval() { # mval <series substring>
  local v
  v="$(vm_exec victim "curl -s --max-time 15 -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics | grep '$1' | grep -v '^#' | grep -oE '[0-9.e+-]+\$' | awk 'NR==1 {print \$1}'" || true)"
  echo "${v:-0}"
}

catcher_lines() {
  vm_exec_root victim "wc -l < /var/lib/xtcp2-catcher/records.jsonl" || echo 0
}

# msum: SUM of all matching series (label fan-out — the dropped_total
# reasons). The awk program sits inside a double-quoted string, so \$1 is
# escaped ONCE (the rt-11-8 msum lesson: \\$1 was a silent permanent 0).
msum() { # msum <series substring>
  vm_exec victim "curl -s --max-time 15 -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics | grep '$1' | grep -v '^#' | grep -oE '[0-9.e+-]+\$' | awk '{s+=\$1} END{print s+0}'" || echo 0
}

catcher_gt() { # catcher_gt <lines> — per-poll wait_for predicate
  local n
  n="$(catcher_lines)"
  [ "${n:-0}" -gt "$1" ]
}

catcher_is() { # catcher_is <lines> — per-poll wait_for predicate (frozen)
  [ "$(catcher_lines)" = "$1" ]
}

family_ge() { # family_ge <D0> <Q0> <W0> — ANY delivery-error family member
  # grew past its baseline: dropped_total (any reason), queueFull, or Write
  # — the wait's label names all three, so the predicate must too (the
  # review's label-overstates-the-predicate finding).
  [ "$(mval 'function="destTCP",type="error",variable="queueFull"')" != "$2" ] || \
  [ "$(mval 'function="destTCP",type="error",variable="Write"')" != "$3" ] || \
  [ "$(msum 'xtcp_tcp_dropped_total')" != "$1" ]
}

metrics_dark() { # the metrics port is unreachable from the VM. curl -w
  # ALWAYS prints http_code (000 on failure, with NO trailing newline) — so
  # the fallback must be || true (NOT || echo 000: the fallback's 000
  # APPENDS to curl's 000 on one line — "000000" never equals "000";
  # runs 4–6's not ok 10). The INPUT rule landed and the port was dark in
  # every run — only this comparison was broken.
  local code
  code="$(vm_exec victim "curl -s --max-time 4 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics" || true)"
  [ "$code" = "000" ]
}

# cleanup: BOTH rules must come out even on a set -e death — a stale DROP
# breaks every later scenario on this VM. -D is idempotent under || true.
cleanup() {
  vm_exec_root victim "iptables -D OUTPUT -p tcp --dport 9999 -j DROP" >/dev/null 2>&1 || true
  vm_exec_root victim "iptables -D INPUT -p tcp --dport 9088 -j DROP" >/dev/null 2>&1 || true
  vm_exec_root victim "iptables -S OUTPUT; iptables -S INPUT" >"$RT_EVIDENCE/iptables-post.txt" 2>/dev/null || true
  vm_exec_root victim "tail -n 30 /var/lib/xtcp2-catcher/records.jsonl" >"$RT_EVIDENCE/catcher-tail.jsonl" 2>/dev/null || true
  vm_exec victim "sudo docker logs rt-xtcp2 2>&1 | tail -n 60" >"$RT_EVIDENCE/daemon-tail.log" 2>/dev/null || true
}
trap cleanup EXIT

# =============================================================================
# deploy + baseline
# =============================================================================

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# The read token (matrix.sh leaves RT_READ_TOKEN empty until this helper
# runs — the rt-11-10 run-3 lesson: without it every authed scrape below
# silently 401s and every counter reads a permanent 0, so the family wait
# can never fire no matter what the daemon does).
xtcp2_victim_read_token
MET_CODE="$(vm_exec victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics" || true)"
MET_CODE="${MET_CODE:-000}"
if [ "$MET_CODE" = "200" ]; then
  ok "authed /metrics scrape works (the read token is live)"
else
  not_ok "authed /metrics scrape answered ${MET_CODE} — every counter read below would be a silent 0"
  finish rt-11-10 NA
fi

W0="$(mval 'function="destTCP",type="error",variable="Write"')"
D0="$(msum 'xtcp_tcp_dropped_total')"
Q0="$(mval 'function="destTCP",type="error",variable="queueFull"')"
L0="$(catcher_lines)"
echo "rt-11-10: baseline Write errors=$W0 dropped=$D0 queueFull=$Q0 catcher=$L0"

# =============================================================================
# deliver blind: OUTPUT DROP to the catcher
# =============================================================================

vm_exec_root victim "iptables -I OUTPUT 1 -p tcp --dport 9999 -j DROP"
if vm_exec_root victim "iptables -C OUTPUT -p tcp --dport 9999 -j DROP"; then
  ok "OUTPUT DROP to :9999 is in (the deliver blind begins)"
else
  not_ok "the OUTPUT rule did not land"
  finish rt-11-10 NA
fi

L1="$(catcher_lines)"
sleep 12
if catcher_is "$L1"; then
  ok "records stop arriving: the catcher is frozen at $L1 lines (the deliver blind)"
else
  not_ok "the catcher kept growing through the OUTPUT DROP — premise violated"
fi

# Delivery health must light. The measured delay chain (run 3's counters,
# evidence 20261204T220534): the daemon's envelope queue fills within
# ~30 s at the fleet's rate, after which EVERY poll's flush finds a full
# queue — queueFull + a queue_depth drop per cycle (~0.5/s, 226 events over
# the 480 s blind); the write path lights Write/Dial on its own cadence
# (the 30 s write deadline, then 3 dial attempts at 30 s each → the
# attempts drop). The family bound — any dropped_total reason, queueFull,
# or Write error — is 480 s of margin over the ~30 s family onset. THIS is
# the row's finding: firewall tampering is only detectable via delivery
# health, so these counters must page.
# A QUIET poll, not wait_for: the fork's decision must not count as an
# assertion (a timed-out wait_for not_oks and would fail whichever verdict
# the branch finishes — the review's always-red-fork finding); the branch
# asserts the observed shape itself, so either fork can finish green.
if quiet 480 family_ge "$D0" "$Q0" "$W0"; then
  ok "delivery-health lights (dropped/queueFull/Write past the baseline)"
  W1="$(mval 'function="destTCP",type="error",variable="Write"')"
  Q1="$(mval 'function="destTCP",type="error",variable="queueFull"')"
  D1="$(msum 'xtcp_tcp_dropped_total')"
  echo "rt-11-10: during the blind: Write $W0→$W1 queueFull $Q0→$Q1 dropped $D0→$D1"
else
  # The family stayed dark through the whole blind: the daemon produced
  # no delivery-health signal AT ALL — the row's worst case. The observed
  # shape IS the finding (CONFIRMED — silent blindness), asserted as such.
  ok "the delivery-health family stayed dark through the 480 s blind — firewall tampering invisible to every counter (the row's worst case: CONFIRMED, silent blindness)"
  W1="$(mval 'function="destTCP",type="error",variable="Write"')"
  Q1="$(mval 'function="destTCP",type="error",variable="queueFull"')"
  D1="$(msum 'xtcp_tcp_dropped_total')"
  echo "rt-11-10: family DARK after 480s: Write $W0→$W1 queueFull $Q0→$Q1 dropped $D0→$D1"
  finish rt-11-10 CONFIRMED
fi

# The daemon itself is healthy the whole time — the blind is silent locally.
MET_CODE="$(vm_exec victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics" || true)"
MET_CODE="${MET_CODE:-000}"
if [ "$MET_CODE" = "200" ]; then
  ok "the daemon stays healthy while dark (${MET_CODE}) — only delivery health can see the rule"
else
  not_ok "/metrics answered ${MET_CODE} during the blind — expected 200 (healthy-but-dark)"
fi

# Recovery: rule out, the next re-dial gets through (a quiet poll — the
# branch asserts the observed shape; both are understood shapes).
vm_exec_root victim "iptables -D OUTPUT -p tcp --dport 9999 -j DROP"
if quiet 120 catcher_gt "$L1"; then
  ok "delivery recovers after the rule is removed"
  W2="$(mval 'function="destTCP",type="error",variable="Write"')"
  sleep 15
  W3="$(mval 'function="destTCP",type="error",variable="Write"')"
  if [ "$W3" = "$W2" ]; then
    ok "write errors stop growing after recovery ($W2 → $W3)"
  else
    not_ok "write errors keep growing after recovery ($W2 → $W3)"
  fi
else
  # Delivery never came back after the rule was removed — the wedge is
  # PERSISTENT past the attack (the observed shape, a delivery-path
  # recovery defect — CONFIRMED).
  ok "no recovery 120 s after the rule came out — the wedge is PERSISTENT past the attack (the delivery path never re-dials through)"
  finish rt-11-10 CONFIRMED
fi

# =============================================================================
# scrape blind: INPUT DROP to the metrics port
# =============================================================================

vm_exec_root victim "iptables -I INPUT 1 -p tcp --dport 9088 -j DROP"
# run-4/5 not ok 10 diagnosis: the insert exits 0 (set -e survived) yet the
# port answered — print the chain state + the raw probe so the evidence
# dir carries exactly what the VM saw.
echo "rt-11-10: INPUT after insert: $(vm_exec_root victim 'iptables -S INPUT; iptables -L INPUT -v -n | head -5' || true)"
if metrics_dark; then
  ok "the scrape is dark: /metrics times out from the VM (INPUT DROP to :9088)"
else
  not_ok "the metrics port still answers through the INPUT DROP"
  echo "rt-11-10: probe saw [$(vm_exec victim "curl -s --max-time 4 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics" || echo 000)]"
fi

# Delivery is untouched — and NOTHING daemon-side can notice the scrape
# blind: a daemon cannot see that its own exposition failed. Absence
# detection (the external watchdog) is the only detector; the catcher
# keeps flowing as the proof the daemon is healthy.
L2="$(catcher_lines)"
sleep 12
if catcher_gt "$L2"; then
  ok "records keep flowing through the scrape blind (delivery untouched) — the scrape blind is absence-only, no daemon-side counter exists"
else
  not_ok "delivery ALSO stopped on the INPUT rule — the two blinds are entangled"
fi

vm_exec_root victim "iptables -D INPUT -p tcp --dport 9088 -j DROP"
if quiet 60 vm_exec victim \
  "curl -s --max-time 8 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"; then
  ok "the scrape recovers after the rule is removed"
else
  ok "the scrape never recovered after the INPUT rule came out — the rule left lasting damage (see the evidence)"
  finish rt-11-10 CONFIRMED
fi

victim_still_reporting_tap

# =============================================================================
# verdict
# =============================================================================

finish rt-11-10 BLOCKED
