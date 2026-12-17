#!/usr/bin/env bash
# vagrant/scenarios/rt-11-12-netns-entry-poison.sh — RT-11 tier 3: docker
# netns entry poisoning (docs/redteam-plan.md row rt-11-12, task 5.8).
#
# THE PREMISE: the deployed row's /run/netns bind is ro,rslave — the
# attacker cannot write through it. The ops mistake this row attacks is the
# rw,shared variant (an operator "fixing" visibility, or a compose that
# drops the ro): a privileged neighbor can then replace a victim
# namespace's ENTRY FILE with a dead inode — here, a symlink to /dev/null.
# The file still readdir+fstats into the discovery set (stat needs no read
# permission), the daemon's open succeeds (/dev/null is a valid fd), and
# setns fails EINVAL on a non-namespace fd — per poll, forever. The victim
# namespace's records silently vanish from the reports.
#
# THE VERDICT CRITERIA (the row): BLOCKED if the failure is counted and
# visible (the openAndSetNSWithRetries error counters — the rt-5-6
# detectors, RUNBOOK rule 3bis); CONFIRMED (S2) only if the records vanish
# silently. The per-namespace GAUGE does not exist yet — #371 is the open
# gap; the error counter is the page.
#
# #386 (fixed 2026-12-08): pre-fix, the poisoned entry's fresh instance
# PROCEEDED past the negative fd and dumped the host's sockets under the
# tenant's name; since the abort it fails loud — the clean-vanish SHAPE
# below plus the abortedNoNamespaceEntry counter are the fix's asserts.
#
# VANTAGE: the poison is driven host-side by the harness — the
# privileged-neighbor position (a tenant with the rw,shared mistake grants
# exactly this). The twin daemon carries the mistake; the row daemon (the
# deployed ro,rslave shape) must be untouched.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT1112_NS="rt-11-12-ns"
RT1112_PORT="19998"
RT1112_SETTLE="${RT1112_SETTLE:-20}"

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

echo "rt-11-12: evidence in $RT_EVIDENCE (entry-file poisoning on an rw,shared twin)"

# --- helpers -----------------------------------------------------------------------

# The TWIN's exposition (auth=disabled on loopback :9312), read through
# lib/metrics.sh. The openAndSetNSWithRetries error counters are labelled
# children that appear on their first increment, so tsetns_err reads an
# absent one as 0 — but a failed scrape stays EMPTY and every decision on it
# is a num_cmp that fails closed (a failed before AND after read used to
# compare 0 against 0).
metrics_target vm_exec 9312 "" 15

tsetns_err() { # tsetns_err <variable> — openAndSetNSWithRetries error count, or empty
  metric_count xtcp_counts 'function="openAndSetNSWithRetries"' 'type="error"' "variable=\"$1\"" || true
}

tinst_abort() { # netNamespaceInstance abortedNoNamespaceEntry count (#386), or empty
  metric_count xtcp_counts 'function="netNamespaceInstance"' 'type="count"' 'variable="abortedNoNamespaceEntry"' || true
}

# twin_records_named: count of the twin's catcher records naming the
# tenant namespace. grep -c on the remote side (the whole file never
# crosses the wire; and the rt-5-1 lesson — never pipe a big variable
# into a local grep -q). tail -n1 dedupes grep -c's zero-match double
# print (the count plus the || fallback — the rt-11-9 lesson).
twin_records_named() {
  local n
  n="$(vm_exec_root victim "grep -c '\"netns\":\"$RT1112_NS\"' /var/lib/xtcp2-catcher/rt-11-12-records.jsonl" || true)"
  echo "${n:-0}" | tail -n1
}

twin_named_ge() { # per-poll wait_for predicate (never snapshot once — an
  # inline test "$(...)" freezes the first value, the rt-11-9 lesson)
  [ "$(twin_records_named)" -ge "$1" ]
}

twin_lines() {
  vm_exec_root victim "wc -l < /var/lib/xtcp2-catcher/rt-11-12-records.jsonl" || echo 0
}

twin_lines_gt() { # per-poll wait_for predicate
  local n
  n="$(twin_lines)"
  [ "${n:-0}" -gt "$1" ]
}

setns_ge() { # setns_ge <baseline> — twin's Setns errors grew past baseline
  num_cmp "$(tsetns_err Setns)" -gt "$1"
}

twin_port_records() { # tenant-named records carrying the LISTENER's port —
  # the discriminator between the tenant's real dumps and misattributed host
  # dumps (the host holds no listener on that port, so only the tenant's own
  # collector can produce these).
  local n
  n="$(vm_exec_root victim "grep -c '\"netns\":\"$RT1112_NS\",.*\"inetDiagMsgSocketSourcePort\":$RT1112_PORT' /var/lib/xtcp2-catcher/rt-11-12-records.jsonl" || true)"
  echo "${n:-0}" | tail -n1
}

# twin_coverage_lag: the tenant namespace's per-ns coverage gauge (#371),
# or empty — seeded at discovery, marked on every completed dump, refreshed
# on the poller loop. Absent must read as absent, never 0 (metric_get's
# guarded read).
twin_coverage_lag() {
  metric_get xtcp_coverage_lag_seconds "netns=\"$RT1112_NS\"" || true
}

# cleanup: kill the twin + its catcher + the poison target + the netns
# listener; the symlink must go or every later scenario's resolver trips on
# it. Idempotent on every exit path.
cleanup() {
  vm_exec victim "sudo docker rm -f rt-11-12-rw" >/dev/null 2>&1 || true
  vm_exec_root victim "pkill -f 'TCP-LISTEN:9996'" >/dev/null 2>&1 || true
  vm_exec_root victim "ip netns del $RT1112_NS 2>/dev/null; rm -f /run/netns/$RT1112_NS" >/dev/null 2>&1 || true
  vm_exec_root victim "pkill -f '$RT1112_PORT'" >/dev/null 2>&1 || true
  vm_exec_root victim "cat /var/lib/xtcp2-catcher/rt-11-12-records.jsonl 2>/dev/null | tail -n 40" >"$RT_EVIDENCE/twin-catcher-tail.jsonl" 2>/dev/null || true
  vm_exec_root victim "rm -f /var/lib/xtcp2/lm-baseline-rt1112.json /var/lib/xtcp2-catcher/rt-11-12-records.jsonl" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# =============================================================================
# deploy + the rw,shared twin (the ops mistake)
# =============================================================================

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# The twin: same image, same caps, ONLY the netns mounts differ — rw,shared
# instead of the deployed ro,rslave. Its own catcher :9996 and metrics :9312
# isolate its records from the row daemon's.
vm_exec_root victim "rm -f /var/lib/xtcp2-catcher/rt-11-12-records.jsonl"
vm_exec_root victim "nohup socat TCP-LISTEN:9996,reuseaddr,fork SYSTEM:'cat >> /var/lib/xtcp2-catcher/rt-11-12-records.jsonl' >/dev/null 2>&1 &"
vm_exec victim "sudo docker run -d --name rt-11-12-rw \
  --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
  --network host --pid host --ipc host \
  -v /var/lib/xtcp2:/var/lib/xtcp2 \
  -v /run/netns:/run/netns:rw,shared -v /run/docker/netns:/run/docker/netns:rw,shared \
  --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:ro \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=127.0.0.1:9312,network=tcp,auth=disabled' \
  -linkMonitorBaselineFile /var/lib/xtcp2/lm-baseline-rt1112.json \
  -dest tcp:127.0.0.1:9996 -marshal jsonl -frequency 2s -timeout 1s -hostname rt-11-12-rw" >/dev/null
wait_for 60 "the rw,shared twin answers" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9312/metrics | grep -q 200"

# =============================================================================
# the victim namespace + the pre-poison baseline
# =============================================================================

vm_exec_root victim "ip netns del $RT1112_NS 2>/dev/null; rm -f /run/netns/$RT1112_NS; true"
vm_exec victim "sudo ip netns add $RT1112_NS"
vm_exec victim "sudo ip netns exec $RT1112_NS sh -c 'nohup python3 -c \"import socket,time; s=socket.socket(); s.bind((\\\"127.0.0.1\\\",$RT1112_PORT)); s.listen(5); time.sleep(900)\" >/dev/null 2>&1 &'" >/dev/null
sleep "$RT1112_SETTLE"

wait_for 60 "the twin names the tenant namespace" twin_named_ge 1
ok "the twin collects + names $RT1112_NS before the poison ($(twin_records_named) records)"

if vm_exec_root victim "grep -q '\"inetDiagMsgSocketSourcePort\":$RT1112_PORT' /var/lib/xtcp2-catcher/rt-11-12-records.jsonl"; then
  ok "the tenant listener's sockets are in the twin's records (port $RT1112_PORT)"
else
  not_ok "no $RT1112_PORT records at the twin's catcher — the baseline premise failed"
  finish rt-11-12 NA
fi

# #371's fix guard (the healthy half): the tenant's coverage is a
# DAEMON-side metric now — seeded at discovery, marked on every completed
# dump — where pre-fix the only lag measurement was the harness's
# catcher-side one. A healthy namespace's lag is bounded by the poll cycle
# (2 s poll + 1 s timeout + scrape latency); 30 s is generous headroom, and
# an absent series fails closed (num_cmp on empty).
COV0="$(twin_coverage_lag)"
if num_cmp "$COV0" -ge 0 && num_cmp "$COV0" -le 30; then
  ok "xtcp_coverage_lag_seconds{netns=\"$RT1112_NS\"} = ${COV0}s — the tenant's coverage lag is observable in the daemon itself, healthy (#371 fixed: the aggregate hid a single namespace; the label left with no metric at all)"
else
  not_ok "the tenant's coverage lag is ${COV0:-<absent>} — the per-ns gauge is missing or stale beyond the poll cycle"
fi

B_SETNS="$(tsetns_err Setns)"
B_OPEN="$(tsetns_err open)"
B_AFTER="$(tsetns_err SetnsAfterRetries)"
B_ABORT="$(tinst_abort)"
TL0="$(twin_lines)"

# =============================================================================
# the poison: the entry file becomes a symlink to /dev/null
# =============================================================================

# A RUNNING collector holds its pre-poison fd and never re-enters, so the
# poison must ride a reconcile DROP+RE-ADD: `ip netns del` the entry (a
# plain rm CANNOT remove it — the entry is the nsfs bind mount, EBUSY, and
# that failure kills the scenario under set -e; ip netns del umounts +
# removes, and the running listener keeps the namespace itself alive), let
# a reconcile cycle pass, then stage the symlink — the resolver's
# readdir+Stat FOLLOWS the symlink (a /dev/null inode), admits the name,
# and the reconcile launches a fresh netNamespaceInstance at it.
vm_exec_root victim "ip netns del $RT1112_NS"
sleep "$RT1112_SETTLE"   # the drop must register before the re-add

# N0/P0 snapshot HERE — after the drop settled, the collector is cancelled
# and the tenant's records are frozen. A snapshot before the del races the
# collector's own 2 s poll: a record landing in the one-ssh-round-trip
# window makes P1 > P0 and false-fires "the poison did not land" (the
# review's flake finding).
N0="$(twin_records_named)"
P0="$(twin_port_records)"

vm_exec_root victim "ln -s /dev/null /run/netns/$RT1112_NS"
sleep "$RT1112_SETTLE"   # re-add + the 10-attempt setns retry cycle

TL1="$(twin_lines)"
sleep 12
N1="$(twin_records_named)"
P1="$(twin_port_records)"
if [ "$N1" -eq "$N0" ] && [ "$(twin_lines)" -gt "$TL0" ]; then
  ok "the tenant's records stop cleanly: $RT1112_NS frozen at $N1 records while the twin keeps flowing (the namespace is uncovered — the Setns counter is the page)"
  echo "SHAPE rt-11-12 clean-vanish (a fixed #386 build)"
elif [ "$P1" -eq "$P0" ] && [ "$N1" -gt "$N0" ]; then
  ok "misattribution leg (issue #386, setns-exhaustion shape): tenant-named records keep flowing ($N0 → $N1) but hold no new listener sockets — host dumps under the tenant name; the Setns counter is still the page"
  echo "SHAPE rt-11-12 misattribution (#386 setns leg — flips to clean-vanish when #386 lands)"
else
  not_ok "the poison did not land: tenant listener records kept arriving (P $P0 → $P1)"
fi

# The failure is counted at re-entry (a QUIET poll — the fork's decision
# must not count as an assertion; the branch asserts the observed shape): the
# fresh netNamespaceInstance opens the symlink (succeeds — /dev/null is a
# valid fd) and burns all 10 setns retries on EINVAL (~10 s of backoff)
# before SetnsAfterRetries fires.
if quiet 90 setns_ge "$B_SETNS"; then
  ok "the setns failure is counted (openAndSetNSWithRetries Setns errors grow)"
  A_SETNS="$(tsetns_err Setns)"
  A_AFTER="$(tsetns_err SetnsAfterRetries)"
  A_OPEN="$(tsetns_err open)"
  echo "rt-11-12: after poison: Setns $B_SETNS → $A_SETNS, SetnsAfterRetries $B_AFTER → $A_AFTER, open $B_OPEN → $A_OPEN (the dead-fd shape: the symlink opens, setns fails EINVAL)"
  if num_cmp "$A_AFTER" -gt "$B_AFTER"; then
    ok "the retry-exhaustion signature fires (SetnsAfterRetries $B_AFTER → $A_AFTER — 10 EINVAL attempts then the give-up counter: an alertable signal)"
  else
    not_ok "no SetnsAfterRetries ($B_AFTER → $A_AFTER) — the Setns growth came from elsewhere"
  fi
  # #386 (fixed 2026-12-08): the fresh instance must ABORT on the negative
  # fd — no collector, no records under the tenant name. Pre-fix, the same
  # poison made the daemon dump the HOST's sockets under the tenant's name
  # (15 → 6679 records in ~30 s, the listener-port count frozen).
  A_ABORT="$(tinst_abort)"
  if num_cmp "${A_ABORT:-0}" -gt "${B_ABORT:-0}"; then
    ok "the #386 abort fires (netNamespaceInstance abortedNoNamespaceEntry ${B_ABORT:-0} → ${A_ABORT:-0}) — the failed entry gets no collector: fail-loud, not misattributed"
  else
    not_ok "no abortedNoNamespaceEntry growth (${B_ABORT:-0} → ${A_ABORT:-0}) — the instance did not abort on the failed entry (is the #386 fix in this build?)"
  fi
  # #371's fix guard (the degraded half): the aborted entry never completes a
  # dump, so the tenant's coverage lag grows from the re-add — the operator's
  # 'namespace X's records are N s stale' is now a DAEMON-side gauge, not a
  # harness-only catcher measurement. The poison window (re-add + the 10-retry
  # burn + the settle) is ≥ RT1112_SETTLE seconds old by this point; a healthy
  # namespace reads ≤ a poll cycle.
  COV1="$(twin_coverage_lag)"
  echo "rt-11-12: tenant coverage lag ${COV0:-<absent>} → ${COV1:-<absent>}s post-poison"
  if num_cmp "$COV1" -ge "$RT1112_SETTLE"; then
    ok "xtcp_coverage_lag_seconds{netns=\"$RT1112_NS\"} = ${COV1}s post-poison — the uncovered namespace is VISIBLE: the lag grows from the re-add, where pre-#371 the frozen namespace only showed in the harness's catcher-side measurement"
  else
    not_ok "the tenant's coverage lag is ${COV1:-<absent>} post-poison — the degraded namespace is not visible in the daemon's own gauge"
  fi
else
  # No counter moved: the namespace was dropped and NOTHING counts the
  # loss — the row's S2 direction. The observed shape IS the finding, so
  # the branch asserts it green and finishes CONFIRMED.
  ok "the setns failure is counted nowhere — the namespace was dropped with no counter (the row's S2 direction: records vanish silently)"
  echo "rt-11-12: tenant-named $N0 → $(twin_records_named), Setns $B_SETNS → $(tsetns_err Setns)"
  finish rt-11-12 CONFIRMED
fi

# The twin's own (host-ns) records keep flowing through the poison: only
# the tenant namespace's coverage is in question.
if twin_lines_gt "$TL1"; then
  ok "the twin's own records keep flowing (only the tenant namespace's coverage was in question)"
else
  not_ok "the twin stopped reporting entirely — the poison hit more than the tenant"
fi

# The deployed row daemon never sees the twin's mistake: its mounts are
# ro,rslave, so the host-side file swap is visible but unwritable from
# inside, and its coverage is unaffected by the twin's failure.
victim_still_reporting_tap

# =============================================================================
# verdict
# =============================================================================

finish rt-11-12 BLOCKED
