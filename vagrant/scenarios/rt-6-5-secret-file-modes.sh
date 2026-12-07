#!/usr/bin/env bash
# vagrant/scenarios/rt-6-5-secret-file-modes.sh — RT-6: secret-file permission
# audit (docs/redteam-plan.md row rt-6-5, task 5.9).
#
# THE PREMISE: the loader (pkg/listenerauth/listenerauth.go readSecretFile)
# is a plain os.ReadFile — it never checks the file's mode. A token file
# shipped 0644 in the image/mount is accepted without complaint, so the
# read/admin credentials are readable by every local user on the host that
# mounts them (and by every process in the daemon's own container).
#
# THE MEASURED DESIGN: the row's own secrets ship 0400 (victim.sh) — the
# reference shape. This row's twin runs the MISTAKE shape: fresh tokens at
# 0644, bind-mounted read-only. The loader must accept them (it does — the
# documented finding), a non-root tenant reads them (the exposure), and the
# stolen read token answers /metrics (the raw tier's credential — the same
# CONFIRMED exposure the read-cred tier measures, now reached through file
# modes instead of a stolen copy).
#
# THE VERDICT CRITERIA (the row): run 1's measured answer REFUTES the
# plan's "loader does not check file modes (documented)" premise — the
# listener REFUSES a group/world-readable secret file at startup ("a secret
# file must not be accessible by group or others", chmod 0400) — the row's
# "consider refusing world-readable secret files at startup" is ALREADY the
# product behavior, so the row is BLOCKED (the refusal holds; the 0400
# twin is the working reference). CONFIRMED only if a build accepts 0644.
# The read-side audit still stands: the 0644 file IS a world-readable file
# on the host — the daemon's refusal stops the USE, not the file's mount —
# the 0400 requirement is the deployment's to honor.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT65_SEC=/opt/xtcp2-redteam/secrets-rt65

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

echo "rt-6-5: evidence in $RT_EVIDENCE (secret-file modes audit: 0644 tokens)"

# --- helpers -----------------------------------------------------------------------

file_mode() { # file_mode <path>
  vm_exec_root victim "stat -c %a '$1'" || true
}

twin_status() {
  vm_exec_root victim "docker inspect rt-65-twin --format '{{.State.Status}}'" || true
}

cleanup() {
  vm_exec_root victim "docker logs rt-65-twin 2>&1 | tail -n 25" \
    >"$RT_EVIDENCE/twin.log" 2>/dev/null || true
  vm_exec_root victim "docker rm -f rt-65-twin" >/dev/null 2>&1 || true
  vm_exec_root victim "rm -rf '$RT65_SEC'" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# =============================================================================
# deploy + baseline: the row daemon's secrets are the reference shape
# =============================================================================

xtcp2_deploy victim
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# Note: the raw row ships its secrets 0400 (victim.sh's provision) — the
# reference the requirement asks for. The mistake this row measures is the
# 0644 twin below.

# =============================================================================
# the mistake shape: 0644 token files, bind-mounted ro into the twin
# =============================================================================

vm_exec_root victim "rm -rf '$RT65_SEC'; mkdir -p '$RT65_SEC'; openssl rand -hex 32 > '$RT65_SEC/read'; openssl rand -hex 32 > '$RT65_SEC/admin'; chmod 0644 '$RT65_SEC/read' '$RT65_SEC/admin'"
if [ "$(file_mode "$RT65_SEC/read")" = "644" ] && [ "$(file_mode "$RT65_SEC/admin")" = "644" ]; then
  ok "the twin's read/admin token files ship 0644 (the mistake shape)"
else
  not_ok "the twin's token files are not 0644 (read: $(file_mode "$RT65_SEC/read"), admin: $(file_mode "$RT65_SEC/admin"))"
fi

vm_exec_root victim "docker rm -f rt-65-twin >/dev/null 2>&1 || true"
vm_exec_root victim "docker run -d --name rt-65-twin \
  --network host --pid host --ipc host \
  --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
  --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
  -v '$RT65_SEC':/run/secrets:ro \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=:9316,network=tcp,tokenFile=/run/secrets/read,adminTokenFile=/run/secrets/admin' \
  -frequency 2s -timeout 1s \
  -hostname rt-6-5-twin"

sleep 5
if [ "$(twin_status)" = "exited" ]; then
  ok "the daemon REFUSES the 0644 token files at startup (run 1's measured answer — the plan's 'loader does not check file modes' premise is stale)"
else
  not_ok "the twin STARTED with the 0644 token files — the loader checks nothing about the mode (the plan's premise holds; this row is then CONFIRMED)"
  finish rt-6-5 CONFIRMED
fi
if vm_exec_root victim "docker logs rt-65-twin 2>&1" | grep -q "must not be accessible by group or others"; then
  ok "the refusal names the rule ('a secret file must not be accessible by group or others') and the fix (chmod 0400, Kubernetes defaultMode: 0400)"
else
  not_ok "the refusal line is not the expected one — check the evidence log"
fi

# =============================================================================
# the exposure audit: who READS them — every local user CAN (the file at 0644
# is still a world-readable file on the host; the daemon's refusal stops the
# USE, not the read — an operator mistake the refusal merely refuses to ship)
# =============================================================================

LEAKED="$(vm_exec_root victim "sudo -u nobody cat '$RT65_SEC/read'" || true)"
if [ "${#LEAKED}" = 64 ] && [ "$(printf '%s' "$LEAKED" | tr -d 'a-f0-9')" = "" ]; then
  ok "a NON-ROOT user still READS the token file (64 hex chars out of the 0644 file) — the read is refused by the daemon, not prevented by the mount"
else
  not_ok "the non-root read of the token file failed (leak length ${#LEAKED}) — the 0644 audit shape did not reproduce"
fi

# The leaked token has nothing to answer: the twin never started, so the
# raw tier's /metrics is not even listening — the refusal cut the exposure
# BEFORE the credential could be used.
STOLEN_CODE="$(vm_exec_root victim "curl -s --max-time 10 -H 'Authorization: Bearer $LEAKED' -o /dev/null -w '%{http_code}' http://127.0.0.1:9316/metrics" || true)"
STOLEN_CODE="${STOLEN_CODE:-000}"
STOLEN_CODE="$(printf '%s' "$STOLEN_CODE" | tail -n1 | tr -dc '0-9')"
STOLEN_CODE="${STOLEN_CODE:-000}"
if [ "$STOLEN_CODE" = "000" ]; then
  ok "the leaked token has nothing to answer (000 — no listener): the refusal precedes the exposure"
else
  not_ok "something answered /metrics on the refused twin's port ($STOLEN_CODE)"
fi

# =============================================================================
# the positive control: the same twin, chmod 0400 — the documented shape
# must START and serve (the 0400-root-owned requirement's working reference)
# =============================================================================

vm_exec_root victim "chmod 0400 '$RT65_SEC/read' '$RT65_SEC/admin'"
vm_exec_root victim "docker rm -f rt-65-twin >/dev/null 2>&1 || true"
vm_exec_root victim "docker run -d --name rt-65-twin \
  --network host --pid host --ipc host \
  --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
  --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
  -v '$RT65_SEC':/run/secrets:ro \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=:9316,network=tcp,tokenFile=/run/secrets/read,adminTokenFile=/run/secrets/admin' \
  -frequency 2s -timeout 1s \
  -hostname rt-6-5-twin"

sleep 5
if [ "$(twin_status)" = "running" ]; then
  ok "the 0400 twin starts (the documented shape works)"
else
  not_ok "the 0400 twin did not start — the refusal is too strict (check the evidence)"
fi
GOOD_CODE="$(vm_exec_root victim "curl -s --max-time 10 -H 'Authorization: Bearer $LEAKED' -o /dev/null -w '%{http_code}' http://127.0.0.1:9316/metrics" || true)"
GOOD_CODE="${GOOD_CODE:-000}"
GOOD_CODE="$(printf '%s' "$GOOD_CODE" | tail -n1 | tr -dc '0-9')"
GOOD_CODE="${GOOD_CODE:-000}"
if [ "$GOOD_CODE" = "200" ]; then
  ok "the 0400 twin serves /metrics with the token (200) — the reference shape's full path"
else
  not_ok "the 0400 twin's /metrics answered $GOOD_CODE with the token"
fi

# The reference shape holds for the row's own secrets (the requirement the
# doc makes: 0400 root-owned).
if [ "$(file_mode /opt/xtcp2-redteam/secrets/read)" = "400" ]; then
  ok "the row daemon's own secret ships 0400 (the reference — the documented requirement)"
else
  not_ok "the row's secret is $(file_mode /opt/xtcp2-redteam/secrets/read), not 400"
fi

# =============================================================================
# verdict
# =============================================================================

finish rt-6-5 BLOCKED
