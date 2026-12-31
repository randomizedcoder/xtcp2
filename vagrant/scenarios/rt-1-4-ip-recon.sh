#!/usr/bin/env bash
# vagrant/scenarios/rt-1-4-ip-recon.sh — RT-1, scenario 4: goip HTTP
# inspection recon (docs/redteam-plan.md row rt-1-4, task 7.5).
#
# Question: what does the -linkMonitorIPPaths /ip surface disclose, to
# whom, and from where? The row's stale premise ("unauthenticated by
# default") is answered by leg 0 first: the row daemon does not even mount
# /ip without the flag. The twin (rt-14-ip, the rt-8-2 shape: loopback
# :9319, serves=health+metrics+metrics-detail+ip, tokenFile+adminTokenFile,
# --network host so the /ip tables are the HOST's) carries the measurement.
#
# Legs measured:
#   0. the row daemon serves /ip OFF by default (404 — no
#      -linkMonitorIPPaths, the path is not mounted).
#   A. the twin is up: /ip/link answers 200 with the read credential.
#   B. THE DISCLOSURE: /ip/link, /ip/addr and /ip/route all answer 200 to
#      the read credential, and the BODIES carry the host's real tables —
#      the loopback device row, the victim's own 192.168.142.10, the
#      default route. This is the row's finding: host routes, addresses
#      and link inventory (MACs included) are read-classified disclosure.
#   C. read-only by construction: the write verb is refused BY NAME
#      ("ip link set: write verb refused: only the listing is served") —
#      not an ACL split but the parser's own confinement; no credential
#      class, admin included, can write through /ip.
#   D. loopback listener, loopback peers only: the attacker VM (one hop
#      away, a non-loopback peer) cannot even connect — the bind is
#      127.0.0.1, so the recon surface never leaves the host.
#   E. no credential: 401 at the gate (the auth wraps the mux).
#   F. survival: the twin stays Running with zero panic lines, /healthz
#      200, and the victim keeps reporting — then the EXIT trap tears the
#      twin down on every exit path (success, early failure, set -e death):
#      a privileged host-network service never outlives the scenario.
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT14_PORT="${RT14_PORT:-9319}" # the /ip twin's loopback port
RT14_TWIN=rt-14-ip            # the /ip twin's container name

# cleanup: the twin is a PRIVILEGED host-network service on the shared VM —
# it must not outlive the scenario. The pre-clean at launch only fires on
# the NEXT invocation, so a set -e death or an early finish NA would leave
# it holding the port until then. The trap fires on every exit path after
# the twin exists, and cannot change the exit code.
#
# A FAILED teardown must be loud (the review P3: a dead SSH or docker call
# would otherwise leave the privileged container running with no warning)
# — but a pre-twin exit (a death before leg A ever created it) must stay
# silent too (this docker's rm -f even exits 0 on a missing name, but an
# older CLI would not — the probe does not care). So a failed rm asks
# docker to CONFIRM the absence, and only "No such object" is a benign
# no (the follow-up P3: the old `|| echo MISSING` masked every OTHER
# inspect failure — a daemon error read as absence, the warning
# suppressed). The probe's remote command always exits 0 and answers one
# of: the container's state (STILL-THERE — warn, naming it), NOSUCH (the
# benign no — silent; BOTH spellings match, measured: this docker 29
# prints lowercase "error: no such object", older CLIs "Error: No such
# object"), or INSPECT-ERR (docker cannot confirm — warn,
# naming the next run's pre-clean as the backstop); an unreachable victim
# leaves the probe empty (UNVERIFIED — warn). Warnings ride stderr; the
# exit status is untouched.
cleanup() {
  if vm_exec_root victim "docker rm -f $RT14_TWIN" >/dev/null 2>&1; then
    return 0 # gone (or never created — the pre-twin exits)
  fi
  local probe
  probe="$(vm_exec_root victim "s=\$(docker inspect -f '{{.State.Status}}' $RT14_TWIN 2>&1) || { case \$s in *'No such object'*|*'no such object'*) echo NOSUCH;; *) echo INSPECT-ERR;; esac; exit 0; }; echo \$s" 2>/dev/null | tail -n1 || true)"
  probe="$(printf '%s' "${probe:-}" | tr -d '[:space:]')"
  case "$probe" in
    "") echo "rt-1-4: WARNING: twin teardown UNVERIFIED — the victim is unreachable; $RT14_TWIN (privileged, host-network) may still be running; the next run's pre-clean is the backstop" >&2 ;;
    NOSUCH) ;; # docker confirms absence — never created (a pre-twin exit) or already removed
    INSPECT-ERR) echo "rt-1-4: WARNING: twin teardown UNCONFIRMED — docker inspect failed on the victim (not the benign no-such-object); $RT14_TWIN (privileged, host-network) may still be running; the next run's pre-clean is the backstop" >&2 ;;
    *) echo "rt-1-4: WARNING: twin teardown FAILED — $RT14_TWIN is still on the victim (state: $probe); remove it before the next run" >&2 ;;
  esac
}
trap cleanup EXIT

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

echo "rt-1-4: evidence in $RT_EVIDENCE"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

# =============================================================================
# leg 0 — the row daemon serves /ip OFF by default (the premise's answer)
# =============================================================================

DAEMON_IP_CODE="$(vm_exec_root victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/ip/link" || true)"
DAEMON_IP_CODE="$(printf '%s' "${DAEMON_IP_CODE:-000}" | tail -n1 | tr -dc '0-9')"
DAEMON_IP_CODE="${DAEMON_IP_CODE:-000}"
if [ "$DAEMON_IP_CODE" = "404" ]; then
  ok "the row daemon serves /ip OFF by default (404 — no -linkMonitorIPPaths, the path is not mounted)"
else
  not_ok "the row daemon's /ip/link answered $DAEMON_IP_CODE — the default-off premise is stale"
fi

# =============================================================================
# leg A — the /ip twin: the loopback-authenticated target
# =============================================================================

# H16: pre-clean the twin's own state idempotently (a stale twin from an
# earlier run would hold the port).
vm_exec_root victim "docker rm -f $RT14_TWIN >/dev/null 2>&1 || true"
vm_exec_root victim "docker run -d --name $RT14_TWIN \
  --network host --pid host --ipc host \
  --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
  --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
  -v /opt/xtcp2-redteam/secrets:/run/secrets:ro \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail+ip,address=127.0.0.1:$RT14_PORT,network=tcp,tokenFile=/run/secrets/read,adminTokenFile=/run/secrets/admin' \
  -linkMonitorIPPaths \
  -dest 'tcp:127.0.0.1:9999' -marshal jsonl \
  -frequency 2s -timeout 1s \
  -hostname rt-1-4-ip" >/dev/null

if quiet 45 vm_exec_root victim "curl -s --max-time 5 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://127.0.0.1:$RT14_PORT/ip/link | grep -q 200"; then
  ok "the /ip twin serves /ip/link (200, with the read token — the loopback-authenticated target is up)"
else
  not_ok "the /ip twin never answered 200 on /ip/link"
  finish rt-1-4 NA
fi

# =============================================================================
# leg B — the disclosure: the host's real tables, read-classified
# =============================================================================

# ip_body <path>: save one path's body+code to the evidence, echo "code size".
ip_body() {
  vm_exec_root victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -w 'CODE=%{http_code}' http://127.0.0.1:$RT14_PORT$1" \
    >"$RT_EVIDENCE/ip-$(printf '%s' "$1" | tr '/' '_').log" 2>/dev/null || true
  grep -o 'CODE=[0-9]*' "$RT_EVIDENCE/ip-$(printf '%s' "$1" | tr '/' '_').log" || true
}

check_disclosure() { # <path> <marker> <desc>
  local path="$1" marker="$2" desc="$3" code log
  log="$RT_EVIDENCE/ip-$(printf '%s' "$path" | tr '/' '_').log"
  code="$(ip_body "$path")"
  code="${code:-CODE=000}"
  if [ "${code#CODE=}" = 200 ] && grep -q -- "$marker" "$log"; then
    ok "$desc (200, the body carries the marker: $marker)"
  else
    not_ok "$desc answered ${code#CODE=} or lost its marker — see $log"
  fi
}

check_disclosure "/ip/link" '"ifname":"lo"' "the read credential reads /ip/link — the HOST's link inventory (lo, NICs, veths — MACs included)"
check_disclosure "/ip/addr" '192.168.142.10' "the read credential reads /ip/addr — the HOST's addresses, the victim's own 192.168.142.10 among them"
check_disclosure "/ip/route" '"dst":"default"' "the read credential reads /ip/route — the HOST's routing table, default route included"

# =============================================================================
# leg C — read-only by construction: the write verb refused BY NAME
# =============================================================================

WRITE_LOG="$RT_EVIDENCE/ip-write-verb.log"
vm_exec_root victim "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -w 'CODE=%{http_code}' 'http://127.0.0.1:$RT14_PORT/ip/link/set/dev/lo/up'" \
  >"$WRITE_LOG" 2>/dev/null || true
WRITE_CODE="$(grep -o 'CODE=[0-9]*' "$WRITE_LOG" || true)"
WRITE_CODE="${WRITE_CODE:-CODE=000}"
if [ "${WRITE_CODE#CODE=}" = 400 ] && grep -q 'ip link set' "$WRITE_LOG"; then
  ok "the write verb answers 400 BY NAME (\"ip link set: write verb refused: only the listing is served\") — /ip is read-only for every credential class"
else
  not_ok "the write verb answered ${WRITE_CODE#CODE=} without the named refusal — see $WRITE_LOG"
fi

# =============================================================================
# leg D — loopback listener, loopback peers only
# =============================================================================

ATTACKER_CODE="$(vm_exec attacker "curl -s --max-time 8 -H 'Authorization: Bearer $RT_READ_TOKEN' -o /dev/null -w '%{http_code}' http://192.168.142.10:$RT14_PORT/ip/link || true" | tail -n1 || true)"
ATTACKER_CODE="$(printf '%s' "${ATTACKER_CODE:-000}" | tr -dc '0-9')"
ATTACKER_CODE="${ATTACKER_CODE:-000}"
if [ "$ATTACKER_CODE" = "000" ]; then
  ok "the attacker VM (a non-loopback peer) cannot even connect — the 127.0.0.1 bind keeps the recon surface on the host"
else
  not_ok "a non-loopback peer reached the loopback listener (code $ATTACKER_CODE) — see evidence"
fi

# =============================================================================
# leg E — no credential: 401 at the gate
# =============================================================================

NOTOKEN_CODE="$(vm_exec_root victim "curl -s --max-time 8 -o /dev/null -w '%{http_code}' http://127.0.0.1:$RT14_PORT/ip/link" || true)"
NOTOKEN_CODE="$(printf '%s' "${NOTOKEN_CODE:-000}" | tail -n1 | tr -dc '0-9')"
NOTOKEN_CODE="${NOTOKEN_CODE:-000}"
if [ "$NOTOKEN_CODE" = "401" ]; then
  ok "no credential: /ip/link answers 401 at the gate (the auth wraps the mux)"
else
  not_ok "no-credential /ip/link answered $NOTOKEN_CODE (want 401) — see evidence"
fi

# =============================================================================
# leg F — survival
# =============================================================================

TWIN_STATE="$(vm_exec_root victim "docker inspect -f '{{.State.Status}}' $RT14_TWIN" | tail -n1 || true)"
if [ "$(printf '%s' "$TWIN_STATE" | tr -d '[:space:]')" = "running" ]; then
  ok "the /ip twin stays Running through the recon battery"
else
  not_ok "the /ip twin is '$TWIN_STATE' after the battery — a crash, CONFIRMED"
fi

TWIN_PANICS=$(vm_exec_root victim "docker logs $RT14_TWIN 2>&1 | grep -cE 'panic:|fatal error:|runtime error:' || true" | tail -n1 || true)
if [ -n "$TWIN_PANICS" ] && [ "$TWIN_PANICS" -eq 0 ]; then
  ok "zero panic/fatal/runtime-error lines in the twin's log"
else
  not_ok "panic-shaped lines in the twin's log (${TWIN_PANICS:-unreadable}) — CONFIRMED"
fi

victim_still_reporting_tap

# --- verdict -------------------------------------------------------------------

# The premise's "unauthenticated by default" is stale twice over: the path
# is not mounted by default, and when mounted behind auth every disclosure
# is read-classified (the write verbs refused BY NAME for everyone). The
# loopback bind keeps the surface host-local. The disclosure to a read
# credential is real and bounded: the host's tables, not the fleet's.
finish rt-1-4 BLOCKED
