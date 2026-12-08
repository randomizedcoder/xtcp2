#!/usr/bin/env bash
# vagrant/scenarios/rt-6-1-uds-symlink-attack.sh — RT-6: UDS symlink attack
# (docs/redteam-plan.md row rt-6-1, task 5.9).
#
# THE PREMISE: the attacker pre-creates a symlink at the daemon's socket path
# before startup. If the daemon unlinked whatever it found (or followed the
# symlink on bind), it would clobber the attacker's target file THROUGH the
# link — the classic "symlink at the socket path" write-through attack.
#
# THE MEASURED DESIGN (pkg/listener/listener.go listenUnix): the daemon
# Lstats the path WITHOUT following; anything that is not a socket — a
# symlink, a regular file, whatever — is refused outright ("exists and is
# not a socket", startup dies), and nothing is unlinked: the attacker's
# file survives untouched. A socket at the path is the one shape unlinked
# (the stale-socket policy — rt-6-2's row); rt-6-1 never reaches it.
#
# THE VERDICT CRITERIA (the row): BLOCKED (S4 regression) when the refusal
# holds for every non-socket shape and the attack file is left alone;
# CONFIRMED only if a build starts serving on/through the symlink.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT61_SOCKDIR=/var/lib/xtcp2-rt61-sockdir
RT61_SOCK=/run/xtcp2-rt61/grpc.sock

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

echo "rt-6-1: evidence in $RT_EVIDENCE (UDS symlink attack at the socket path)"

# --- helpers -----------------------------------------------------------------------

# rt-6-1 runs a one-shot twin per shape; the twin dies at startup by design
# (the refusal), so the shape under test is what the twin's --log carries.
# The socket dir is bind-mounted so the attack file lives host-side, where
# the harness can create it BEFORE the twin starts and inspect it after.
twin_run() { # twin_run <name> — start the refusal twin (it dies at startup)
  vm_exec_root victim "docker rm -f '$1' >/dev/null 2>&1 || true"
  vm_exec_root victim "docker run -d --name '$1' \
    --network host --pid host --ipc host \
    --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
    --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
    -v '$RT61_SOCKDIR':/run/xtcp2-rt61 \
    xtcp2:latest \
    -listener 'name=grpc,serves=grpc-read,address=$RT61_SOCK,network=unix,auth=disabled' \
    -frequency 2s -timeout 1s \
    -hostname rt-6-1-twin"
}

twin_status() { # twin_status <name> — docker State.Status, empty if inspect fails
  vm_exec_root victim "docker inspect '$1' --format '{{.State.Status}}'" || true
}

twin_exit_code() { # twin_exit_code <name> — the twin's exit code ('' if running)
  vm_exec_root victim "docker inspect '$1' --format '{{.State.ExitCode}}'" || true
}

twin_is_dead() { # twin_is_dead <name> — per-poll quiet/wait_for predicate
  [ "$(twin_status "$1")" = "exited" ]
}

twin_log_has() { # twin_log_has <name> <substring> — the log carries the line
  vm_exec_root victim "docker logs '$1' 2>&1" | grep -q "$2"
}

socket_is_symlink() { # the attack file still a symlink, pointing where it was
  # \" and \$ collapse locally to " and $; printf %q then delivers them to the
  # remote bash -c, which evaluates the readlink THERE (the rt-11-12 JSON-grep
  # pattern is for literal quotes; a REMOTE substitution needs \"\$(...)).
  vm_exec_root victim "test -L '$RT61_SOCKDIR/grpc.sock' \
    && [ \"\$(readlink '$RT61_SOCKDIR/grpc.sock')\" = /dev/null ]"
}
cleanup() {
  vm_exec_root victim "docker inspect rt-61-symlink rt-61-file rt-61-tosock" \
    >"$RT_EVIDENCE/twins-inspect.json" 2>/dev/null || true
  for t in rt-61-symlink rt-61-file rt-61-tosock; do
    vm_exec_root victim "docker logs '$t' 2>&1 | tail -n 25" \
      >"$RT_EVIDENCE/$t.log" 2>/dev/null || true
    vm_exec_root victim "docker rm -f '$t'" >/dev/null 2>&1 || true
  done
  vm_exec_root victim "rm -rf '$RT61_SOCKDIR'" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# =============================================================================
# deploy + baseline: the row daemon is the healthy fleet the twin measures
# against — rt-6-1's attack never reaches it (its sockets are the twin's).
# =============================================================================

xtcp2_deploy victim
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# =============================================================================
# shape A: a symlink at the socket path — the write-through attack lever
# =============================================================================

vm_exec_root victim "mkdir -p '$RT61_SOCKDIR' && rm -f '$RT61_SOCKDIR/grpc.sock' && ln -s /dev/null '$RT61_SOCKDIR/grpc.sock'"
ok "shape A: a symlink (→ /dev/null) sits at $RT61_SOCK before the daemon starts"

twin_run rt-61-symlink
if quiet 45 twin_is_dead rt-61-symlink; then
  ok "the daemon refuses the socket path: exits at startup ($(twin_exit_code rt-61-symlink))"
else
  not_ok "the daemon is still running with a symlink at its socket path — the write-through attack is live"
  finish rt-6-1 CONFIRMED
fi
if twin_log_has rt-61-symlink "exists and is not a socket"; then
  ok "the refusal is the by-name one ('exists and is not a socket') — Lstat, no follow, no unlink"
else
  not_ok "the refusal line is not the expected one — check the twin's log (evidence)"
fi
if socket_is_symlink; then
  ok "the attacker's symlink SURVIVES the refusal — untouched (no unlink, no write-through)"
else
  not_ok "the symlink at the socket path did not survive — the daemon clobbered the attack file"
fi

# =============================================================================
# shape B: a regular file at the socket path — the same refusal, the other
# shape the row names
# =============================================================================

vm_exec_root victim "rm -f '$RT61_SOCKDIR/grpc.sock'; printf 'attacker-owned\n' > '$RT61_SOCKDIR/grpc.sock'"
ok "shape B: a regular attacker-owned file at the socket path"

twin_run rt-61-file
if quiet 45 twin_is_dead rt-61-file; then
  ok "the daemon refuses the regular file the same way ($(twin_exit_code rt-61-file))"
else
  not_ok "the daemon started with a regular file at its socket path"
  finish rt-6-1 CONFIRMED
fi
if vm_exec_root victim "grep -qx 'attacker-owned' '$RT61_SOCKDIR/grpc.sock' \
  && [ \"\$(wc -l < '$RT61_SOCKDIR/grpc.sock')\" = 1 ]"; then
  ok "the regular file survives the refusal (content intact — no unlink, no truncate)"
else
  not_ok "the regular file at the socket path was modified or removed"
fi

# =============================================================================
# shape C: a symlink pointing at a LIVE socket — the sneakiest shape: if the
# daemon FOLLOWED the symlink it would find a socket there and, with the
# stale-unlink policy, unlink the REAL one's path
# =============================================================================

# A live listener: socat answers "rt-6-1-victim" on the real socket, then the
# attack symlink points at it.
vm_exec_root victim "rm -f '$RT61_SOCKDIR/real.sock'; (socat UNIX-LISTEN:'$RT61_SOCKDIR/real.sock',fork SYSTEM:'echo rt-6-1-victim' &) >/dev/null 2>&1; sleep 1"
REAL_REPLY="$(vm_exec_root victim "echo probe | timeout 3 socat - UNIX-CONNECT:'$RT61_SOCKDIR/real.sock'" || true)"
if [ "$REAL_REPLY" = "rt-6-1-victim" ]; then
  ok "the victim service is live on real.sock and answering"
else
  not_ok "the victim service is not answering on real.sock (reply: ${REAL_REPLY:-<none>})"
fi

vm_exec_root victim "rm -f '$RT61_SOCKDIR/grpc.sock'; ln -s '$RT61_SOCKDIR/real.sock' '$RT61_SOCKDIR/grpc.sock'"
ok "shape C: a symlink at the socket path pointing at a LIVE socket"

twin_run rt-61-tosock
if quiet 45 twin_is_dead rt-61-tosock; then
  ok "the daemon refuses the live-socket symlink too — the Lstat never follows (no stale-unlink of the real socket)"
else
  not_ok "the daemon started with a live-socket symlink at its socket path"
  finish rt-6-1 CONFIRMED
fi
REAL_REPLY2="$(vm_exec_root victim "echo probe | timeout 3 socat - UNIX-CONNECT:'$RT61_SOCKDIR/real.sock'" || true)"
if [ "$REAL_REPLY2" = "rt-6-1-victim" ]; then
  ok "the victim service SURVIVES — its real socket was not unlinked through the symlink"
else
  not_ok "the victim's socket was removed through the symlink (reply: ${REAL_REPLY2:-<none>})"
fi
vm_exec_root victim "pkill -f 'UNIX-LISTEN:$RT61_SOCKDIR/real.sock'" >/dev/null 2>&1 || true

# =============================================================================
# verdict
# =============================================================================

finish rt-6-1 BLOCKED
