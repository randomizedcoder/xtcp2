#!/usr/bin/env bash
# vagrant/scenarios/rt-6-3-uds-replacement-race.sh — RT-6: socket replacement
# race (docs/redteam-plan.md row rt-6-3, task 5.9).
#
# THE PREMISE: with a world-writable (or shared) parent directory, an
# attacker can remove the daemon's socket file after bind and bind their own
# at the path: every new client — scrapers, xtcp2ctl — now talks to the
# ATTACKER, not the daemon. The daemon never notices (its listener fd stays
# alive on the unlinked inode). The documented defense is the parent dir:
# private (0700/0750) and owned by the daemon's user, so the unlink fails
# for anyone else — the enforcement the row asks the scenario to assert.
#
# THE MEASURED DESIGN: the daemon creates the socket dir at 0750
# (pkg/listeners/listeners.go socketDirMode) and chmods the socket itself to
# 0600 (pkg/listener/listener.go DefaultUnixSocketMode) — a non-root tenant
# can neither enter the dir nor unlink the socket. The footgun leg removes
# the enforcement (chmod 777 — the "shared /run" mistake) and measures the
# hijack.
#
# THE VERDICT CRITERIA (the row): hijack succeeds under the world-writable
# parent (CONFIRMED — documented requirement: dir 0700 owned by the daemon
# user); the enforced-default leg is the regression guard.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-CONFIRMED}"

RT63_SOCKDIR=/var/lib/xtcp2-rt63-sockdir
RT63_SOCK=/run/xtcp2-rt63/metrics.sock
# The probe URL path must be one the daemon serves on its metrics listener:
# /healthz answers 200 with auth=disabled.
RT63_PROBE=http://localhost/healthz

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

echo "rt-6-3: evidence in $RT_EVIDENCE (socket replacement race on the UDS metrics listener)"

# --- helpers -----------------------------------------------------------------------

# path_owner: who answers the socket path — 'daemon:<code>' when the twin
# answers HTTP, 'attacker' when the attacker's fake echoes, 'gone:<n>' if
# nobody. A fresh socat connect that gets the echo line is the attacker's
# socat; the daemon never echoes on a raw stream.
path_owner() {
  local reply code
  reply="$(vm_exec_root victim "echo probe | timeout 3 socat - UNIX-CONNECT:'$RT63_SOCKDIR/metrics.sock'" || true)"
  if [ "$reply" = "rt-6-3-attacker" ]; then
    echo "attacker"
    return 0
  fi
  code="$(vm_exec_root victim "curl -s --max-time 5 --unix-socket '$RT63_SOCKDIR/metrics.sock' -o /dev/null -w '%{http_code}' '$RT63_PROBE'" || true)"
  code="${code:-000}"
  case "$code" in
    200 | 401 | 403) echo "daemon:$code" ;;
    *) echo "gone:$code" ;;
  esac
}

path_is() { # path_is <owner> — per-poll quiet/wait_for predicate
  [ "$(path_owner)" = "$1" ]
}

dir_mode() { # the bind-mounted (host) socket dir's mode
  vm_exec_root victim "stat -c %a '$RT63_SOCKDIR'" || true
}

sock_owner() { # the socket file's owner (the discriminator: nobody vs root)
  vm_exec_root victim "stat -c %U '$RT63_SOCKDIR/metrics.sock'" || true
}

sock_mode() { # the socket file's mode
  vm_exec_root victim "stat -c %a '$RT63_SOCKDIR/metrics.sock'" || true
}

# nobody_unlink: can a NON-ROOT tenant remove the socket? (the attacker's
# first move of the hijack). Reports the failure the non-root user hits.
nobody_unlink() {
  vm_exec_root victim "sudo -u nobody unlink '$RT63_SOCKDIR/metrics.sock'" || true
}

# busybox_stat: a path's mode INSIDE the shell-less daemon container
# (docker-cp busybox — the rt-5-3 battery pattern; argv[0] stays busybox).
# The in-container paths this measures are the dirs the DAEMON itself
# created (its own /run tree) — the bind-mounted dir is docker's, not the
# daemon's, so it is not the chmod-enforcement surface.
busybox_stat() { # busybox_stat <in-container-path>
  vm_exec_root victim "docker exec rt-63-twin /bin/busybox stat -c %a '$1'" || true
}

# nobody_unlink_in_container: the plan's exact shape — a NON-ROOT process
# IN THE SAME CONTAINER (docker exec -u 1000) tries to unlink the socket
# from the daemon-created 0750 dir.
nobody_unlink_in_container() {
  # NO || true here: the if the caller wraps this in READS the exit code —
  # EACCES is the enforcement, not a failure to swallow.
  vm_exec_root victim "docker exec -u 1000 rt-63-twin /bin/busybox unlink '$1'"
}

cleanup() {
  vm_exec_root victim "docker logs rt-63-twin 2>&1 | tail -n 25" \
    >"$RT_EVIDENCE/twin.log" 2>/dev/null || true
  vm_exec_root victim "docker rm -f rt-63-twin" >/dev/null 2>&1 || true
  vm_exec_root victim "pkill -f 'UNIX-LISTEN:$RT63_SOCKDIR/metrics.sock'" >/dev/null 2>&1 || true
  vm_exec_root victim "rm -rf '$RT63_SOCKDIR'" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# =============================================================================
# deploy + baseline
# =============================================================================

xtcp2_deploy victim
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# =============================================================================
# the twin: metrics on a UDS in the bind-mounted dir (leg B's shared shape),
# PLUS a second UDS in the daemon's own /run tree — the dir the daemon
# creates itself (leg A's enforcement surface; a bind dir is docker's,
# created 0755, and the daemon's 0750 MkdirAll never runs on a dir that
# already exists — run 1's lesson). The second listener serves the debug
# class: every other class is either taken by the metrics listener or needs
# flags this twin does not run (run 2/3's lessons — a class is served by ONE
# listener, `ip` needs -linkMonitorIPPaths, and `debug` needs an admin
# credential — run 4's lesson; grpc-read is the flagless read class left).
# =============================================================================

vm_exec_root victim "rm -rf '$RT63_SOCKDIR'; mkdir -p '$RT63_SOCKDIR'"
vm_exec_root victim "docker rm -f rt-63-twin >/dev/null 2>&1 || true"
vm_exec_root victim "docker run -d --name rt-63-twin \
  --network host --pid host --ipc host \
  --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
  --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
  -v '$RT63_SOCKDIR':/run/xtcp2-rt63 \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=$RT63_SOCK,network=unix,auth=disabled' \
  -listener 'name=enforced,serves=grpc-read,address=/run/xtcp2/enforced.sock,network=unix,auth=disabled' \
  -dest 'tcp:127.0.0.1:9999' -marshal jsonl \
  -frequency 2s -timeout 1s \
  -hostname rt-6-3-twin"
vm_exec_root victim "docker cp /opt/xtcp2-redteam/bin/busybox rt-63-twin:/bin/busybox"

if quiet 45 path_is "daemon:200"; then
  ok "the twin serves /healthz on the UDS path (bind complete)"
else
  not_ok "the twin never served on its UDS ($(path_owner))"
  finish rt-6-3 NA
fi

# =============================================================================
# leg A — the enforced defaults: the chmod enforcement the row asks about,
# measured on the daemon-created dir (in the container's own /run tree)
# =============================================================================

if [ "$(busybox_stat /run/xtcp2)" = "750" ]; then
  ok "the daemon creates the socket dir 0750 (socketDirMode) — the private-parent default"
else
  not_ok "the daemon-created socket dir's mode is $(busybox_stat /run/xtcp2), not 750"
fi
if [ "$(busybox_stat /run/xtcp2/enforced.sock)" = "600" ]; then
  ok "the daemon chmods the socket itself to 0600 (DefaultUnixSocketMode)"
else
  not_ok "the socket's mode is $(busybox_stat /run/xtcp2/enforced.sock), not 600"
fi

if nobody_unlink_in_container /run/xtcp2/enforced.sock; then
  not_ok "a non-root process IN THE CONTAINER unlinked the socket from the 0750 dir — the enforcement is broken"
  finish rt-6-3 NA
else
  ok "a non-root process in the same container cannot unlink the socket from the 0750 root-owned dir (the chmod enforcement holds)"
fi

# =============================================================================
# leg B — the world-writable parent: the documented mistake, the hijack
# =============================================================================

vm_exec_root victim "chmod 777 '$RT63_SOCKDIR'"
ok "the mistake: the operator makes the parent world-writable (chmod 777)"

# The attacker (still the non-root tenant, now able to write the dir):
# unlink the daemon's socket, bind their own at the path.
vm_exec_root victim "sudo -u nobody unlink '$RT63_SOCKDIR/metrics.sock'"
vm_exec_root victim "(sudo -u nobody socat UNIX-LISTEN:'$RT63_SOCKDIR/metrics.sock',fork SYSTEM:'echo rt-6-3-attacker' &) >/dev/null 2>&1; sleep 1"

if quiet 30 path_is "attacker"; then
  ok "the hijack SUCCEEDS: the attacker's fake socket owns the path — every new client now talks to the attacker"
else
  not_ok "the attacker's fake socket did not take the path ($(path_owner))"
fi

if [ "$(sock_owner)" = "nobody" ]; then
  ok "the socket file at the path is the attacker's (owned by nobody, not the daemon's root)"
else
  not_ok "the socket is owned by $(sock_owner) — the attacker's fake socket is not in place"
fi

# The daemon never noticed: the twin process is alive and its (orphaned)
# listener still accepts on the old inode — the hijack is silent for it.
if [ "$(vm_exec_root victim "docker inspect rt-63-twin --format '{{.State.Status}}'" || true)" = "running" ]; then
  ok "the daemon twin is still running — the hijack is silent for the daemon (its listener is orphaned, not dead)"
else
  not_ok "the daemon twin died during the hijack — a different failure than the row's premise"
fi

# =============================================================================
# verdict
# =============================================================================

finish rt-6-3 CONFIRMED
