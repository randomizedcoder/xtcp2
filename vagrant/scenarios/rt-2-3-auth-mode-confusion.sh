#!/usr/bin/env bash
# vagrant/scenarios/rt-2-3-auth-mode-confusion.sh — RT-2: the auth-mode
# confusion footguns (docs/redteam-plan.md RT-2, plan row rt-2-3).
#
# The plan row's premise: a typo'd mode flag, an unsupported env mode, or an
# unreadable _FILE leaves the daemon unauthenticated (documented-broken,
# EXPECT=CONFIRMED with a hardening issue).
#
# REFUTED 2026-11-23 (verified on the VM): every confusion path already
# failed closed — a typo left the mode unset, the credential inferred raw,
# and an unreadable _FILE refused startup.
#
# FIXED 2026-12-13 (#343, the REFUTED row's residual, verified on the VM as
# rt-2-3-fix): the residual — a typo'd mode silently treated as unset — is
# closed. checkAuthModeStrings (startupConfig, before any file read or
# bind) refuses an unknown -listenerAuthMode, -listenerAdminAuthMode,
# LISTENER_AUTH_MODE or LISTENER_ADMIN_AUTH_MODE value with exit 64
# (errUsage), naming the knob and the value, so the credential's mode
# inference now fires only for a genuinely UNSET mode:
#   (a)  -listenerAuthMode rawy (CLI typo) + a token: exit 64, the error
#        names -listenerAuthMode and "rawy";
#   (a2) the same typo with no credential: exit 64 — the typo is refused
#        BEFORE the credential check subsumes it (the pre-fix exit-64 leg
#        was the token-required refusal; the refusal reason moved);
#   (b)  LISTENER_AUTH_MODE=unsupported + a token: exit 64, the error
#        names LISTENER_AUTH_MODE;
#   (c)  LISTENER_RAW_TOKEN_FILE=<unreadable>: exit 64 — unchanged
#        (a valid mode with an unreadable secret file).
#
# So EXPECT=BLOCKED: no confusion path yields an unauthenticated daemon —
# and none of the typo legs yields a daemon at all.
set -euo pipefail

: "${XTCP2_AUTH:=raw}"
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

echo "rt-2-3: evidence in $RT_EVIDENCE"

xtcp2_deploy victim
victim_still_reporting_tap
xtcp2_victim_read_token
token="$RT_READ_TOKEN"

# The confusion probes run as EXTRA daemon containers next to the prod-shape
# one (the default-listener shape: UDS metrics, env/flag credentials) — the
# daemon image is scratch, so every assertion reads logs + docker inspect,
# never exec.
CAPS="--cap-add=NET_ADMIN --cap-add=SYS_ADMIN --cap-add=SYS_CHROOT"
cleanup() {
  vm_exec victim 'sudo docker rm -f rt2a rt2b rt2c rt2d >/dev/null 2>&1 || true'
}
trap 'cleanup || true' EXIT
cleanup

start() { # start <name> <run-tail>: docker args AND the command (docker run
  # takes its options before the image, the daemon's flags after it)
  local name="$1" tail="$2"
  vm_exec victim "sudo docker run -d --name $name $CAPS $tail" \
    >>"$RT_EVIDENCE/$name.run" 2>&1
  sleep 4
}

state() { # state <name>: "running" or "exited:<code>"
  local st ec
  st="$(vm_exec victim "sudo docker inspect $1 --format '{{.State.Status}}'")"
  ec="$(vm_exec victim "sudo docker inspect $1 --format '{{.State.ExitCode}}'")"
  if [ "$st" = running ]; then
    echo "running"
  else
    echo "exited:$ec"
  fi
}

log() { # log <name>: the container's log, saved to evidence
  vm_exec victim "sudo docker logs $1 2>&1" >"$RT_EVIDENCE/$1.log" 2>&1
}

refused() { # refused <name> <knob>: exit 64 AND the log names the knob and
  # the unsupported-mode error — the #427 review lesson: a refusal assert
  # requires the EXPECTED error, not just any failure (an exit-64 from a
  # dead mount or a bad token file would otherwise pass this leg).
  local st
  st="$(state "$1")"
  log "$1"
  if [ "$st" = "exited:64" ] \
    && grep -qF -- "$2" "$RT_EVIDENCE/$1.log" \
    && grep -q 'unsupported listener auth mode' "$RT_EVIDENCE/$1.log" \
    && grep -q 'usage:' "$RT_EVIDENCE/$1.log"; then
    ok "$1: refuses startup, the error names $2 (exit 64, fail closed)"
  else
    not_ok "$1: state $st — want exited:64 naming $2 with the unsupported-mode error; see evidence"
  fi
}

# --- (a) CLI typo + a token: the typo itself is refused ---------------------
start rt2a "-e LISTENER_RAW_TOKEN=$token xtcp2:latest -listenerAuthMode rawy"
refused rt2a "-listenerAuthMode"

# --- (a2) the same typo with NO credential: subsumed — the typo is refused
# before the credential check (pre-fix this leg exited 64 for the
# token-required refusal; the reason moved, the refusal stayed) ----------
start rt2b "xtcp2:latest -listenerAuthMode rawy"
refused rt2b "-listenerAuthMode"

# --- (b) invalid env mode + a token: the env knob refuses identically ------
start rt2c "-e LISTENER_AUTH_MODE=unsupported -e LISTENER_RAW_TOKEN=$token xtcp2:latest"
refused rt2c "LISTENER_AUTH_MODE"

# --- (c) unreadable _FILE (a VALID mode): refuse to start (exit 64) --------
start rt2d "-e LISTENER_RAW_TOKEN_FILE=/run/secrets/nosuchfile xtcp2:latest"
log rt2d
s="$(state rt2d)"
echo "rt-2-3: (c) unreadable token file -> $s"
if [ "$s" = "exited:64" ]; then
  ok "(c) unreadable token file: daemon refuses to start (exit 64, fail closed)"
else
  not_ok "(c) unreadable token file: daemon $s (want exited:64 — see evidence)"
fi

# The prod-shape daemon (valid raw mode) keeps reporting authenticated —
# with no token on its listener the scrape 401s (victim_still_reporting_tap
# checks both sides of that).
victim_still_reporting_tap
cleanup
trap - EXIT

# BLOCKED = no confusion path produced an unauthenticated daemon.
finish rt-2-3 BLOCKED
