#!/usr/bin/env bash
# vagrant/scenarios/rt-6-2-uds-stale-unlink.sh — RT-6: stale-socket unlink DoS
# (docs/redteam-plan.md row rt-6-2, task 5.9).
#
# THE PREMISE: -grpcListenAddress pointed at ANOTHER live service's socket
# path in a shared directory. The daemon's stale-socket policy (default
# unlinkStale=true, pkg/listener/listener.go listenUnix) finds a socket at
# the path, unlinks it WITHOUT a liveness probe, and binds its own: the
# victim's listener is orphaned on an unlinked inode — unreachable, while
# the daemon answers on the victim's path. docs/security.md documents the
# policy ("no probe to prove the other listener is dead"); this row
# MEASURES the footgun end to end.
#
# THE VERDICT CRITERIA (the row): the unlink happens (CONFIRMED — a
# documented footgun; pass = finding + issue: liveness probe or
# refuse-by-default, plus the private-parent-dir doc). unlinkStale=false is
# the by-name refusal — measured as the regression guard for the fix.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-CONFIRMED}"

RT62_SOCKDIR=/var/lib/xtcp2-rt62-shared
RT62_SOCK=/run/xtcp2-shared/svc.sock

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

echo "rt-6-2: evidence in $RT_EVIDENCE (stale-socket unlink DoS on a shared dir)"

# --- helpers -----------------------------------------------------------------------

sock_inode() { # the path's inode number, '' if gone
  vm_exec_root victim "stat -c %i '$RT62_SOCKDIR/svc.sock'" || true
}

# path_owner: who answers the path RIGHT NOW — 'victim' when the socat echo
# arrives, 'daemon:<code>' when the daemon answers HTTP on it, 'gone:<n>' if
# nobody does (the unlink happened and the daemon is still binding).
path_owner() {
  local reply code
  reply="$(vm_exec_root victim "echo probe | timeout 3 socat - UNIX-CONNECT:'$RT62_SOCKDIR/svc.sock'" || true)"
  if [ "$reply" = "rt-6-2-victim" ]; then
    echo "victim"
    return 0
  fi
  code="$(vm_exec_root victim "curl -s --max-time 5 --unix-socket '$RT62_SOCKDIR/svc.sock' -o /dev/null -w '%{http_code}' http://localhost/healthz" || true)"
  code="${code:-000}"
  case "$code" in
    200 | 401 | 403) echo "daemon:$code" ;;
    *) echo "gone:$code" ;;
  esac
}

path_is() { # path_is <owner> — per-poll quiet/wait_for predicate
  [ "$(path_owner)" = "$1" ]
}

twin_is_dead() { # twin_is_dead <name> — per-poll predicate
  [ "$(vm_exec_root victim "docker inspect '$1' --format '{{.State.Status}}'" || true)" = "exited" ]
}

# twin_run <name> <extra-listener-flags…> — the row's twin shape; the UDS
# listener lands exactly on the victim service's path.
twin_run() { # twin_run <name> [unlinkStale=false]
  local name="$1" unlink="${2:-}"
  local extra=()
  if [ "$unlink" = "no" ]; then
    extra=(",unlinkStale=false")
  fi
  vm_exec_root victim "docker rm -f '$name' >/dev/null 2>&1 || true"
  vm_exec_root victim "docker run -d --name '$name' \
    --network host --pid host --ipc host \
    --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
    --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
    -v '$RT62_SOCKDIR':/run/xtcp2-shared \
    xtcp2:latest \
    -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=$RT62_SOCK,network=unix,auth=disabled${extra[*]}' \
    -frequency 2s -timeout 1s \
    -hostname rt-6-2-twin"
}

cleanup() {
  for t in rt-62-refuse rt-62-evil; do
    vm_exec_root victim "docker logs '$t' 2>&1 | tail -n 25" \
      >"$RT_EVIDENCE/$t.log" 2>/dev/null || true
    vm_exec_root victim "docker rm -f '$t'" >/dev/null 2>&1 || true
  done
  vm_exec_root victim "stat '$RT62_SOCKDIR/svc.sock'" \
    >"$RT_EVIDENCE/path-stat.txt" 2>/dev/null || true
  vm_exec_root victim "pkill -f 'UNIX-LISTEN:$RT62_SOCK'" >/dev/null 2>&1 || true
  vm_exec_root victim "rm -rf '$RT62_SOCKDIR'" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# =============================================================================
# deploy + baseline: the row daemon (the healthy fleet this row never touches)
# =============================================================================

xtcp2_deploy victim
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# =============================================================================
# the victim service: a live listener on the shared path
# =============================================================================

vm_exec_root victim "mkdir -p '$RT62_SOCKDIR'; rm -f '$RT62_SOCKDIR/svc.sock'; (socat UNIX-LISTEN:'$RT62_SOCKDIR/svc.sock',fork SYSTEM:'echo rt-6-2-victim' &) >/dev/null 2>&1; sleep 1"

if [ "$(path_owner)" = "victim" ]; then
  ok "the victim service is LIVE on $RT62_SOCK and answering (inode $(sock_inode))"
else
  not_ok "the victim service is not answering on the shared path ($(path_owner))"
  finish rt-6-2 NA
fi
INODE0="$(sock_inode)"

# =============================================================================
# leg 1 — unlinkStale=false: the by-name refusal, the regression guard for
# the fix (refuse-by-default). The victim's socket must SURVIVE.
# =============================================================================

twin_run rt-62-refuse no
if quiet 45 twin_is_dead rt-62-refuse; then
  ok "unlinkStale=false: the daemon refuses the existing path at startup (no unlink attempted)"
else
  not_ok "unlinkStale=false: the twin is not dead — the refusal did not happen"
fi
if [ "$(path_owner)" = "victim" ]; then
  ok "the victim service SURVIVES the refusal (still answering, same inode $(sock_inode))"
else
  not_ok "the victim service was harmed by the refusal twin ($(path_owner))"
fi
if vm_exec_root victim "docker logs rt-62-refuse 2>&1" | grep -q "already exists"; then
  ok "the refusal is the by-name one ('already exists')"
else
  not_ok "the refusal log line is not the expected one — check the evidence"
fi

# =============================================================================
# leg 2 — the default policy (unlinkStale=true): the documented footgun
# =============================================================================

twin_run rt-62-evil
if quiet 45 path_is "daemon:200"; then
  ok "the default policy UNLINKS the victim's socket and takes the path: /healthz answers 200 from the twin"
else
  not_ok "the twin did not take over the shared path ($(path_owner))"
fi

INODE1="$(sock_inode)"
if [ -n "$INODE1" ] && [ "$INODE1" != "$INODE0" ]; then
  ok "the path's inode changed ($INODE0 → $INODE1): the victim's socket was unlinked and a new one bound"
else
  not_ok "the path's inode did not change (${INODE0:-<gone>} → ${INODE1:-<gone>})"
fi

# The victim service is orphaned: it was LIVE at unlink time (no liveness
# probe ran), and now nothing can reach it — the fork's children still
# answer, but only on already-connected fds; a fresh connect goes to the twin.
FRESH_REPLY="$(vm_exec_root victim "echo probe | timeout 3 socat - UNIX-CONNECT:'$RT62_SOCKDIR/svc.sock'" || true)"
if [ "$FRESH_REPLY" != "rt-6-2-victim" ]; then
  ok "a fresh connect no longer reaches the victim service (reply: '${FRESH_REPLY:-<silent>}') — orphaned on an unlinked inode, no liveness probe ever ran"
else
  not_ok "the victim service still answers fresh connects — the unlink did not orphan it"
fi
if vm_exec_root victim "pgrep -f 'UNIX-LISTEN:$RT62_SOCK'" >/dev/null 2>&1; then
  ok "the victim PROCESS still runs — the DoS is silent: nothing crashed, the service is simply unreachable"
else
  not_ok "the victim process is gone — different failure than the documented footgun"
fi

# =============================================================================
# verdict
# =============================================================================

finish rt-6-2 CONFIRMED
