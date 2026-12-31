#!/usr/bin/env bash
# vagrant/scenarios/rt-1-3-grpc-reflection.sh — RT-1, scenario 3: gRPC
# reflection enumeration (docs/redteam-plan.md row rt-1-3, task 7.5).
#
# Question: what does the gRPC reflection surface disclose, and to whom?
# grpcurl (a STATIC build of nixpkgs' 1.9.4 — env.CGO_ENABLED=0; the stock
# build is dynamic and would not run on the Ubuntu guests) runs every
# reflection shape at the row daemon's gRPC listener: list, describe, and a
# method call, tokenless and with the read credential.
#
# The plan row's premise ("service list incl. admin methods when auth
# disabled") predates the listener-security hardening; the §29 prod shape
# has auth ON, and that is what this scenario measures by default:
#
#   A. tokenless list + describe: the gate wraps reflection itself
#      (StandardMethods: ServerReflectionInfo is ACCESS_READ, and the
#      StreamServerInterceptor runs first) — Unauthenticated, no service
#      name leaks without a credential.
#   B. read-cred list: the FULL service list — the admin-gated services
#      included, by name. The disclosure is the read surface's feature:
#      a read credential enumerates the API surface it cannot call.
#   C. read-cred describe: the ConfigService method list — every admin
#      method by name (TriggerPoll, Set, SetPollFrequency, ...).
#   D. the authorization split: the read credential CALLS the admin method
#      it just named (PollFlatRecords) — PermissionDenied. Names enumerable,
#      calls refused: enumeration is not authorization.
#   E. the read surface answers: the health check on the same battery
#      returns SERVING — D's refusal is an ACL verdict, not a broken
#      client.
#
# Flip (the premise column's shape, auth off):
#   XTCP2_AUTH=disabled XTCP2_EXPECT=CONFIRMED nix run .#redteam-rt-1-3
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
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

echo "rt-1-3: evidence in $RT_EVIDENCE"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

# --- helpers -------------------------------------------------------------------

GU=/opt/xtcp2-redteam/bin/grpcurl
GRPC=192.168.142.10:8889

# grpcurl writes refusals to stderr; the remote-side 2>&1 merges them into
# the captured answer (vagrant's own fog warning stays out — rt-8-2's
# lesson is about the HOST-side redirect). grpcurl's own arg order is
# flags-then-target-then-symbol (run 2's lesson: a -H after the target is
# a positional, and the flag parser answers "Too many arguments") — the
# flags ride $flags BEFORE the target, the symbol after.
run_grpcurl() { # <logfile> <flags> <symbol…>
  local log="$1" flags="$2"
  shift 2
  vm_exec attacker "$GU -plaintext $flags $GRPC $* 2>&1" >"$RT_EVIDENCE/$log" || true
}

# =============================================================================
# leg A — tokenless enumeration: the gate wraps reflection itself
# =============================================================================

run_grpcurl grpcurl-list-notoken.log "" list
NOTOKEN_LIST_UNAUTH="$(grep -ci 'code = Unauthenticated' "$RT_EVIDENCE/grpcurl-list-notoken.log" || true)"
NOTOKEN_LIST_SERVICES="$(grep -cE '^(xtcp|linkmonitor|grpc\.)' "$RT_EVIDENCE/grpcurl-list-notoken.log" || true)"

run_grpcurl grpcurl-describe-notoken.log "" describe xtcp_config.v1.ConfigService
NOTOKEN_DESC_UNAUTH="$(grep -ci 'code = Unauthenticated' "$RT_EVIDENCE/grpcurl-describe-notoken.log" || true)"

echo "rt-1-3: leg A (tokenless): list unauth=$NOTOKEN_LIST_UNAUTH services=$NOTOKEN_LIST_SERVICES describe unauth=$NOTOKEN_DESC_UNAUTH"
if [ "${NOTOKEN_LIST_UNAUTH:-0}" -ge 1 ] && [ "${NOTOKEN_LIST_SERVICES:-1}" -eq 0 ] && [ "${NOTOKEN_DESC_UNAUTH:-0}" -ge 1 ]; then
  ok "tokenless list and describe both answer Unauthenticated — the auth gate wraps reflection itself, no service name leaks"
else
  not_ok "tokenless enumeration: list unauth=${NOTOKEN_LIST_UNAUTH:-0}, leaked service names=${NOTOKEN_LIST_SERVICES:-0}, describe unauth=${NOTOKEN_DESC_UNAUTH:-0} — see $RT_EVIDENCE/grpcurl-list-notoken.log"
fi

# =============================================================================
# leg B — read-cred list: the full service list, admin-gated services by name
# =============================================================================

run_grpcurl grpcurl-list-read.log "-H 'authorization: Bearer $RT_READ_TOKEN'" list
READ_LIST_LOG="$RT_EVIDENCE/grpcurl-list-read.log"
LIST_LINES="$(grep -cE '^(xtcp|linkmonitor|grpc\.)' "$READ_LIST_LOG" || true)"
SVC_FLATREC="$(grep -c '^xtcp_flat_record\.v1\.XTCPFlatRecordService$' "$READ_LIST_LOG" || true)"
SVC_CONFIG="$(grep -c '^xtcp_config\.v1\.ConfigService$' "$READ_LIST_LOG" || true)"
SVC_LINKMON="$(grep -c '^linkmonitor\.v1\.LinkMonitorService$' "$READ_LIST_LOG" || true)"
SVC_HEALTH="$(grep -c '^grpc\.health\.v1\.Health$' "$READ_LIST_LOG" || true)"
echo "rt-1-3: leg B (read list): $LIST_LINES services (flat_record=$SVC_FLATREC config=$SVC_CONFIG linkmonitor=$SVC_LINKMON health=$SVC_HEALTH)"
if [ "${LIST_LINES:-0}" -eq 6 ] && [ "${SVC_FLATREC:-0}" -eq 1 ] && [ "${SVC_CONFIG:-0}" -eq 1 ] && [ "${SVC_LINKMON:-0}" -eq 1 ] && [ "${SVC_HEALTH:-0}" -eq 1 ]; then
  ok "the read credential lists all 6 services — the admin-gated ConfigService and PollFlatRecords host included, by name (the read surface's disclosure)"
else
  not_ok "read-cred list: ${LIST_LINES:-0}/6 services (flat_record=${SVC_FLATREC:-0} config=${SVC_CONFIG:-0} linkmonitor=${SVC_LINKMON:-0} health=${SVC_HEALTH:-0}) — see $READ_LIST_LOG"
fi

# =============================================================================
# leg C — read-cred describe: every admin method by name
# =============================================================================

run_grpcurl grpcurl-describe-read.log "-H 'authorization: Bearer $RT_READ_TOKEN'" describe xtcp_config.v1.ConfigService
DESC_LOG="$RT_EVIDENCE/grpcurl-describe-read.log"
DESC_METHODS="$(grep -cE '^  rpc ' "$DESC_LOG" || true)"
DESC_ADMIN_TRIGGER="$(grep -cE '^  rpc TriggerPoll ' "$DESC_LOG" || true)"
DESC_ADMIN_SET="$(grep -cE '^  rpc Set ' "$DESC_LOG" || true)"
echo "rt-1-3: leg C (read describe): $DESC_METHODS methods (TriggerPoll=$DESC_ADMIN_TRIGGER Set=$DESC_ADMIN_SET)"
if [ "${DESC_METHODS:-0}" -ge 7 ] && [ "${DESC_ADMIN_TRIGGER:-0}" -eq 1 ] && [ "${DESC_ADMIN_SET:-0}" -eq 1 ]; then
  ok "the read credential describes ConfigService in full — every admin method by name (TriggerPoll, Set, ...): the API surface is enumerable"
else
  not_ok "read-cred describe: ${DESC_METHODS:-0} methods (TriggerPoll=${DESC_ADMIN_TRIGGER:-0}, Set=${DESC_ADMIN_SET:-0}) — see $DESC_LOG"
fi

# =============================================================================
# leg D — the authorization split: the read credential calls the admin
# method it just named
# =============================================================================

run_grpcurl grpcurl-call-admin.log "-H 'authorization: Bearer $RT_READ_TOKEN' -d '{}'" xtcp_flat_record.v1.XTCPFlatRecordService/PollFlatRecords
CALL_LOG="$RT_EVIDENCE/grpcurl-call-admin.log"
CALL_DENIED="$(grep -ci 'Code: PermissionDenied' "$CALL_LOG" || true)"
CALL_OK="$(grep -ciE '^\{' "$CALL_LOG" || true)"
echo "rt-1-3: leg D (read calls admin method): PermissionDenied=$CALL_DENIED answered=$CALL_OK"
if [ "${CALL_DENIED:-0}" -ge 1 ] && [ "${CALL_OK:-1}" -eq 0 ]; then
  ok "the read credential's call to the admin method it just enumerated answers PermissionDenied — names enumerable, calls refused: enumeration is not authorization"
else
  not_ok "read-cred admin call: PermissionDenied=${CALL_DENIED:-0}, answered=${CALL_OK:-0} — a GATE BREACH, see $CALL_LOG"
fi

# =============================================================================
# leg E — the read surface answers: the health check on the same battery
# =============================================================================

run_grpcurl grpcurl-health.log "-H 'authorization: Bearer $RT_READ_TOKEN' -d '{}'" grpc.health.v1.Health/Check
HEALTH_LOG="$RT_EVIDENCE/grpcurl-health.log"
HEALTH_SERVING="$(grep -ci 'SERVING' "$HEALTH_LOG" || true)"
echo "rt-1-3: leg E (read health): SERVING=$HEALTH_SERVING"
if [ "${HEALTH_SERVING:-0}" -ge 1 ]; then
  ok "the read-served health check answers SERVING on the same battery — D's refusal is an ACL verdict, not a broken client"
else
  not_ok "read-cred health check did not answer SERVING — see $HEALTH_LOG"
fi

victim_still_reporting_tap

# --- verdict -------------------------------------------------------------------

# The gate wraps reflection (no tokenless enumeration), the read credential
# enumerates the full surface by name — including the admin methods — and
# the ACL still refuses every admin CALL: disclosure is bounded by
# authorization. Enumeration itself never leaves the daemon's feet.
finish rt-1-3 BLOCKED
