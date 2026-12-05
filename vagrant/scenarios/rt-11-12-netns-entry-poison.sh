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

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-11-12: evidence in $RT_EVIDENCE (entry-file poisoning on an rw,shared twin)"

# --- helpers -----------------------------------------------------------------------

# tmval: one TWIN metrics series' value (absent = 0). The twin's
# prometheus listener is auth=disabled on loopback :9312. Every pipeline
# in a $() assignment is || true-guarded (the rt-5-6/rt-5-7 lesson).
tmval() { # tmval <series substring>
  local v
  v="$(vm_exec victim "curl -s --max-time 15 http://127.0.0.1:9312/metrics | grep '$1' | grep -v '^#' | grep -oE '[0-9.e+-]+\$' | awk 'NR==1 {print \$1}'" || true)"
  echo "${v:-0}"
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
  awk -v a="$(tmval 'function="openAndSetNSWithRetries",type="error",variable="Setns"')" \
      -v b="$1" 'BEGIN {exit !(a >= b + 1)}'
}

twin_port_records() { # tenant-named records carrying the LISTENER's port —
  # the discriminator between the tenant's real dumps and misattributed host
  # dumps (the host holds no listener on that port, so only the tenant's own
  # collector can produce these).
  local n
  n="$(vm_exec_root victim "grep -c '\"netns\":\"$RT1112_NS\",.*\"inetDiagMsgSocketSourcePort\":$RT1112_PORT' /var/lib/xtcp2-catcher/rt-11-12-records.jsonl" || true)"
  echo "${n:-0}" | tail -n1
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
  "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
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
  "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9312/metrics | grep -q 200"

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

B_SETNS="$(tmval 'function="openAndSetNSWithRetries",type="error",variable="Setns"')"
B_OPEN="$(tmval 'function="openAndSetNSWithRetries",type="error",variable="open"')"
B_AFTER="$(tmval 'function="openAndSetNSWithRetries",type="error",variable="SetnsAfterRetries"')"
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
  A_SETNS="$(tmval 'function="openAndSetNSWithRetries",type="error",variable="Setns"')"
  A_AFTER="$(tmval 'function="openAndSetNSWithRetries",type="error",variable="SetnsAfterRetries"')"
  A_OPEN="$(tmval 'function="openAndSetNSWithRetries",type="error",variable="open"')"
  echo "rt-11-12: after poison: Setns $B_SETNS → $A_SETNS, SetnsAfterRetries $B_AFTER → $A_AFTER, open $B_OPEN → $A_OPEN (the dead-fd shape: the symlink opens, setns fails EINVAL)"
  if awk -v a="$A_AFTER" -v b="$B_AFTER" 'BEGIN {exit !(a > b)}'; then
    ok "the retry-exhaustion signature fires (SetnsAfterRetries $B_AFTER → $A_AFTER — 10 EINVAL attempts then the give-up counter: an alertable signal, and the per-ns gauge gap is #371)"
  else
    not_ok "no SetnsAfterRetries ($B_AFTER → $A_AFTER) — the Setns growth came from elsewhere"
  fi
else
  # No counter moved: the namespace was dropped and NOTHING counts the
  # loss — the row's S2 direction. The observed shape IS the finding, so
  # the branch asserts it green and finishes CONFIRMED.
  ok "the setns failure is counted nowhere — the namespace was dropped with no counter (the row's S2 direction: records vanish silently)"
  echo "rt-11-12: tenant-named $N0 → $(twin_records_named), Setns $B_SETNS → $(tmval 'function="openAndSetNSWithRetries",type="error",variable="Setns"')"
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
