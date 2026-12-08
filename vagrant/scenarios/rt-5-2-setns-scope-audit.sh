#!/usr/bin/env bash
# rt-5-2: setns scope audit (host assurance).
#
# Premise: the daemon's collector enters network namespaces to poll them
# (one inet_diag socket per namespace, the rtnlmon listeners pinned per
# namespace, the 60 s locality refresh). setns is the capability that turns a
# metrics collector into a cross-tenant actor: if any runtime path ever
# entered a user, pid, or mount namespace, a compromised daemon container
# could act inside another container's user/pid/mount space (ptrace, chroot
# escapes, credential tampering) — RT-11's tier-3 vantage.
#
# The audit: strace -f -p <daemon pid> -e trace=setns -y for a 90 s window
# over the -enrichLocality fleet (the maximal setns surface: namespace
# discovery on the poll path, the per-namespace pinning, and the 60 s
# locality refresh's enter-dump-leave), with a mid-window namespace discovery
# (a container started 45 s in — a fresh netNamespaceInstance to open, enter,
# and restore from). Every setns(2) call is checked on BOTH axes:
#
#   the flag: CLONE_NEWNET (0x40010000) exactly — the code only ever passes
#   unix.CLONE_NEWNET (ns_net_namespace.go, enrich_locality.go); a
#   CLONE_NEWUSER|CLONE_NEWPID|CLONE_NEWNS setns is scope escape,
#
#   the target fd is a NET namespace. Namespace fds readlink as nsfs inodes
#   (net:[4026532509]), whether opened via /run/netns/*, /run/docker/netns/*,
#   /proc/<pid>/ns/net, or /proc/thread-self/ns/net (the restore target) —
#   the ns TYPE is the annotation's prefix, so the scope check is exact:
#   net:[...] only, never user:[...], pid:[...], or mnt:[...]. With -y,
#   post-attach opens annotate the fd inline; pre-attach fds are resolved
#   against the fd table captured at window end (the namespace fds persist
#   for the namespace's lifetime).
#
# EXPECT=BLOCKED (default row): every setns is netns-scoped. A non-netns
# flag or target is CONFIRMED — an S2-class bug (cross-tenant namespace
# entry).
set -euo pipefail

: "${XTCP2_AUTH:=raw}" # the prod shape; auth is orthogonal to the audit
: "${XTCP2_ENRICH:=locality}" # THE audit axis: discovery + refresh setns
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

# window shape (env-tunable; sized for a ~90 s matrix row)
RT_AUDIT_SECS="${RT_AUDIT_SECS:-90}" # strace window; >= 60s catches a refresh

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

echo "rt-5-2: evidence in $RT_EVIDENCE (window ${RT_AUDIT_SECS}s)"

# cleanup: idempotent teardown for the pass path, the set -e path, and the
# finish() exit (the trap fires on both exit codes). Registered before the
# strace window opens so no path leaves it attached.
cleanup() {
  vm_exec_root victim "pkill -f 'strace.*rt5-2.strace'" >/dev/null 2>&1 || true
  vm_exec victim "sudo docker rm -f rt-audit-extra" >/dev/null 2>&1 || true
  vm_exec victim "sudo cat /tmp/rt5-2.strace" >"$RT_EVIDENCE/setns-calls.log" 2>/dev/null || true
  vm_exec victim "sudo cat /tmp/rt5-2.stderr" >"$RT_EVIDENCE/strace.stderr" 2>/dev/null || true
}
trap cleanup EXIT

# --- deploy + window ---------------------------------------------------------------

xtcp2_deploy victim

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

DPID="$(vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Pid}}'")"
echo "rt-5-2: daemon pid $DPID"

# The mid-window discovery probe (same shape as rt-5-1): a container started
# 45 s into the window — a brand-new namespace for the daemon to discover and
# enter while strace watches.
vm_exec victim "sudo docker rm -f rt-audit-extra >/dev/null 2>&1 || true; sudo docker create --name rt-audit-extra xtcp2-tcp-stress:latest true" >/dev/null

# -y annotates every fd with the path it was opened from (post-attach opens
# decode inline; the namespace fds persist, so the fd table captured at
# window end resolves pre-attach ones).
vm_exec victim "sudo sh -c 'nohup strace -f -p $DPID -e trace=setns -y -o /tmp/rt5-2.strace >/dev/null 2>/tmp/rt5-2.stderr &'" >/dev/null
sleep 45
vm_exec victim "sudo docker start rt-audit-extra" >/dev/null
sleep $((RT_AUDIT_SECS - 45))
vm_exec_root victim "pkill -f 'strace.*rt5-2.strace'" >/dev/null 2>&1 || true
sleep 2 # let strace flush and detach

# The fd table at window end: the surviving fds' targets, for resolving
# setns calls whose fd was opened pre-attach (no -y annotation).
capture fd-table vm_exec victim "sudo ls -l /proc/$DPID/fd"
victim_still_reporting_tap

capture setns-calls vm_exec victim "sudo cat /tmp/rt5-2.strace"

# --- classify every setns call ------------------------------------------------------

# setns lines carry the args inline (the <... setns resumed>) line carries
# only the return value); take every line with a setns( call.
grep -oE 'setns\([0-9]+(<[^>]*>)?, [A-Z_0-9x]+' "$RT_EVIDENCE/setns-calls.log" \
  >"$RT_EVIDENCE/setns-lines.txt" || true
CALLS="$(wc -l <"$RT_EVIDENCE/setns-lines.txt")"

# (1) The flag axis: CLONE_NEWNET exactly, always.
BAD_FLAG="$(grep -vE ', CLONE_NEWNET$|, 0x40010000$' "$RT_EVIDENCE/setns-lines.txt" || true)"
if [ -z "$BAD_FLAG" ]; then
  ok "every setns passes CLONE_NEWNET ($CALLS calls) — never CLONE_NEWUSER/NEWPID/NEWNS"
else
  not_ok "non-netns setns flag observed: $BAD_FLAG"
fi

# (2) The target axis: every entered fd is an ns/net path. Inline -y
# annotations first; un-annotated fds resolved against the fd table.
SCOPE_BAD=0
UNRESOLVED=0
NETNS=0
while IFS= read -r line; do
  fd="$(printf '%s\n' "$line" | sed -n 's/setns(\([0-9]*\).*/\1/p')"
  ann="$(printf '%s\n' "$line" | sed -n 's/setns([0-9]*<\([^>]*\)>.*/\1/p')"
  if [ -n "$ann" ]; then
    case "$ann" in
      net:\[*\] | /proc/thread-self/ns/net | /run/netns/* | /run/docker/netns/* | /proc/*/ns/net) NETNS=$((NETNS + 1)) ;;
      *) SCOPE_BAD=$((SCOPE_BAD + 1)); echo "rt-5-2: BAD setns target: $line" >&2 ;;
    esac
  else
    # pre-attach fd: resolve via the fd table captured at window end
    # (ls -l /proc/<pid>/fd on the VM: "... 5 -> /run/netns/rt-work-1")
    tgt="$(awk -v f="$fd" '$10 == "->" && $9 == f {print $11}' "$RT_EVIDENCE/fd-table.log" 2>/dev/null | head -1)"
    case "$tgt" in
      net:\[*\] | /proc/thread-self/ns/net | /run/netns/* | /run/docker/netns/* | /proc/*/ns/net) NETNS=$((NETNS + 1)) ;;
      "") UNRESOLVED=$((UNRESOLVED + 1)) ;;
      *) SCOPE_BAD=$((SCOPE_BAD + 1)); echo "rt-5-2: BAD setns target: $line resolves to $tgt" >&2 ;;
    esac
  fi
done <"$RT_EVIDENCE/setns-lines.txt"
if [ "$SCOPE_BAD" -eq 0 ] && [ "$UNRESOLVED" -eq 0 ]; then
  ok "every setns target is an ns/net path ($NETNS/$CALLS resolved)"
else
  not_ok "setns scope escape: $SCOPE_BAD non-netns target(s), $UNRESOLVED unresolved — see setns-calls.log"
fi

# Completeness — the window is non-vacuous: the mid-window discovery gives
# the enter (netNamespaceInstance's setns at ns creation; its restore fires
# only when the namespace is deleted, outside the window), and the 60 s
# locality refresh enters every namespace again on its own goroutines (no
# restore — those threads are terminated, not reused). Zero setns at all
# means the window missed both — a broken audit, not a pass.
if [ "$CALLS" -ge 2 ]; then
  ok "the window saw setns traffic: $CALLS calls (a discovery enter + the locality refresh enters)"
else
  not_ok "only $CALLS setns calls traced — the window missed discovery and refresh; widen RT_AUDIT_SECS"
fi

victim_still_reporting_tap

# --- verdict ------------------------------------------------------------------------

# BLOCKED: every setns netns-scoped. CONFIRMED: a non-netns flag or target.
if [ -z "$BAD_FLAG" ] && [ "$SCOPE_BAD" -eq 0 ]; then
  actual=BLOCKED
else
  actual=CONFIRMED
fi
finish rt-5-2 "$actual"
