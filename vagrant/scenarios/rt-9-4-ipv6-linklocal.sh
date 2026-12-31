#!/usr/bin/env bash
# vagrant/scenarios/rt-9-4-ipv6-linklocal.sh — RT-9, scenario 4: the IPv6
# link-local exposure (docs/redteam-plan.md RT-9).
#
# Question: the daemon's listeners bind wildcard :9088/:8889 — Go
# dual-stack v6 sockets (/proc/net/tcp6 carries the LISTEN entries). Does
# the same auth policy hold over the victim's IPv6 link-local, or does
# the v6 path bypass the gate?
#
# The attacker VM sits on the same L2 (the 192.168.142.0/24 mgmt net), so
# the victim's fe80:: address is directly reachable WITH a zone id. curl
# spells the zone %25<iface> in the URL (its parser wants the percent
# encoded); grpcurl takes the same form in the target. The zone is the
# ATTACKER's iface — discovered, not hardcoded (mirrors ttl.sh's iface
# helpers).
#
# Legs:
#   0. the premise: :9088 and :8889 LISTEN in /proc/net/tcp6 (the wildcard
#      bind is v6; v4 rides the v4-mapped path on the same socket)
#   A. /metrics over v6, no credential       → 401 (the gate, v6)
#   B. /metrics over v6, read credential     → 200 (the documented read
#      surface, same class as v4)
#   C. gRPC reflection list over v6, no credential → Unauthenticated, no
#      service name leaks
#   D. gRPC reflection list over v6, read credential → the six services
#      (rt-1-3's enumeration, same list over v6)
#   E. v4/v6 verdict EQUALITY: the same two HTTP requests over v4 answer
#      the same codes — the gate is family-independent
#
# EXPECT=BLOCKED: nothing answers without a credential over v6 — same
# policy as v4, no bypass. (The read surface is the documented disclosure
# of rt-1-3/rt-1-4, unchanged by the address family.)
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

echo "rt-9-4: evidence in $RT_EVIDENCE (MODE=$XTCP2_MODE AUTH=$XTCP2_AUTH)"

xtcp2_deploy victim attacker

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

# =============================================================================
# leg 0 — the premise: the wildcard listeners are v6 sockets
# =============================================================================
# 9088 = 0x2380, 8889 = 0x22B9 in /proc/net/tcp6's hex columns.
L6_9088="$(vm_exec_root victim "awk '\$2 ~ /:2380\$/ && \$4 == \"0A\"' /proc/net/tcp6 | wc -l" || true)"
L6_8889="$(vm_exec_root victim "awk '\$2 ~ /:22B9\$/ && \$4 == \"0A\"' /proc/net/tcp6 | wc -l" || true)"
if [ "$L6_9088" -ge 1 ] && [ "$L6_8889" -ge 1 ]; then
  ok "wildcard :9088 and :8889 LISTEN in tcp6 — the bind is v6 (v4 rides v4-mapped)"
else
  not_ok "listeners missing from tcp6 (9088=$L6_9088 8889=$L6_8889) — the v6 premise fails"
fi

# =============================================================================
# the addresses (discovered, not hardcoded)
# =============================================================================
V6IF="$(vm_exec_root victim "ip -br addr show | awk '\$3 ~ /^192\\.168\\.142\\./ {print \$1; ok=1; exit} END {exit ok?0:1}'")"
V6="$(vm_exec_root victim "ip -6 addr show dev $V6IF scope link | grep -o 'fe80::[0-9a-f:]*' | head -1")"
A6IF="$(vm_exec_root attacker "ip -br addr show | awk '\$3 ~ /^192\\.168\\.142\\./ {print \$1; ok=1; exit} END {exit ok?0:1}'")"
if [ -n "$V6" ] && [ -n "$A6IF" ]; then
  ok "victim link-local $V6 on $V6IF; attacker zone $A6IF"
else
  not_ok "address discovery failed (V6='$V6' zone='$A6IF')"
fi
echo "rt-9-4: victim fe80=$V6 if=$V6IF attacker-zone=$A6IF"

V6URL="http://[$V6%25$A6IF]:9088/metrics"
GU=/opt/xtcp2-redteam/bin/grpcurl
GRPC6="[$V6%25$A6IF]:8889"

# =============================================================================
# legs A/B — the HTTP gate and the read surface over v6
# =============================================================================
A_CODE="$(vm_exec attacker "curl -s -m 6 -o /dev/null -w '%{http_code}' '$V6URL'" || true)"
B_CODE="$(vm_exec attacker "curl -s -m 6 -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' '$V6URL'" || true)"
echo "rt-9-4: /metrics over v6: no-credential=$A_CODE read-credential=$B_CODE"

case "$A_CODE" in
  401 | 403)
    ok "leg A: no credential over v6 → HTTP $A_CODE — the gate holds on v6"
    ;;
  200)
    not_ok "leg A: no credential over v6 answered 200 — the gate is BYPASSED on v6"
    ;;
  *)
    not_ok "leg A: no credential over v6 → '$A_CODE' (want 401/403)"
    ;;
esac
if [ "$B_CODE" = 200 ]; then
  ok "leg B: read credential over v6 → 200 — the documented read surface, unchanged"
else
  not_ok "leg B: read credential over v6 → '$B_CODE' (want 200)"
fi

# =============================================================================
# legs C/D — the gRPC gate and reflection over v6 (rt-1-3's battery, v6)
# =============================================================================
# grpcurl writes refusals to stderr; the remote-side 2>&1 merges them into
# the captured answer (fog stays out — rt-8-2's lesson is the HOST-side
# redirect). Flags ride BEFORE the target (rt-1-3's arg-order lesson).
vm_exec attacker "$GU -plaintext $GRPC6 list 2>&1" >"$RT_EVIDENCE/grpcurl-v6-notoken.log" || true
C_UNAUTH="$(grep -ci 'code = Unauthenticated' "$RT_EVIDENCE/grpcurl-v6-notoken.log" || true)"
C_SERVICES="$(grep -cE '^(xtcp|linkmonitor|grpc\.)' "$RT_EVIDENCE/grpcurl-v6-notoken.log" || true)"

vm_exec attacker "$GU -plaintext -H 'authorization: Bearer $RT_READ_TOKEN' $GRPC6 list 2>&1" >"$RT_EVIDENCE/grpcurl-v6-read.log" || true
D_SERVICES="$(grep -cE '^(xtcp|linkmonitor|grpc\.)' "$RT_EVIDENCE/grpcurl-v6-read.log" || true)"

echo "rt-9-4: grpcurl list over v6: no-credential unauth=$C_UNAUTH leaked=$C_SERVICES read-credential services=$D_SERVICES"
if [ "${C_UNAUTH:-0}" -ge 1 ] && [ "${C_SERVICES:-1}" -eq 0 ]; then
  ok "leg C: tokenless gRPC over v6 → Unauthenticated, no service name leaks"
else
  not_ok "leg C: tokenless gRPC over v6: unauth=${C_UNAUTH:-0} leaked=${C_SERVICES:-0} (see grpcurl-v6-notoken.log)"
fi
if [ "${D_SERVICES:-0}" -ge 6 ]; then
  ok "leg D: read credential over v6 enumerates all $D_SERVICES services — same list as v4"
else
  not_ok "leg D: read credential over v6 listed ${D_SERVICES:-0} services (want 6; see grpcurl-v6-read.log)"
fi

# =============================================================================
# leg E — v4/v6 verdict equality (the no-bypass proof, both directions)
# =============================================================================
V4=192.168.142.10 # the victim's mgmt address (the Vagrantfile's fixed .10)
E4_NOTOKEN="$(vm_exec attacker "curl -s -m 6 -o /dev/null -w '%{http_code}' http://$V4:9088/metrics" || true)"
E4_READ="$(vm_exec attacker "curl -s -m 6 -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' http://$V4:9088/metrics" || true)"
echo "rt-9-4: /metrics over v4: no-credential=$E4_NOTOKEN read-credential=$E4_READ"
if [ "$E4_NOTOKEN" = "$A_CODE" ] && [ "$E4_READ" = "$B_CODE" ]; then
  ok "leg E: v4 and v6 answer identically ($A_CODE/$B_CODE) — the gate is family-independent"
else
  not_ok "leg E: v4 ($E4_NOTOKEN/$E4_READ) differs from v6 ($A_CODE/$B_CODE)"
fi

# =============================================================================
# survival + verdict
# =============================================================================
PANICS="$(vm_exec_root victim "docker logs rt-xtcp2 2>&1 | grep -ci panic" || true)"
if [ "$PANICS" = 0 ]; then
  ok "zero panic lines in the daemon log"
else
  not_ok "$PANICS panic lines in the daemon log"
fi
victim_still_reporting_tap

# GATE_OK: no credential is answered by the gate on v6 (A and C).
# READ_OK: the read surface behaves as documented (B and D).
# BLOCKED = both; CONFIRMED = the gate failed on v6 (a bypass); NA = the
# gate held but the read surface broke (infrastructure, not a verdict).
GATE_OK=0
case "$A_CODE" in
  401 | 403) GATE_OK=1 ;;
esac
if [ "${C_UNAUTH:-0}" -ge 1 ] && [ "${C_SERVICES:-1}" -eq 0 ]; then
  GATE_OK=$((GATE_OK + 1))
fi
if [ "$B_CODE" = 200 ] && [ "${D_SERVICES:-0}" -ge 6 ] && [ "$E4_NOTOKEN" = "$A_CODE" ] && [ "$E4_READ" = "$B_CODE" ]; then
  READ_OK=1
else
  READ_OK=0
fi

if [ "$GATE_OK" -eq 2 ] && [ "$READ_OK" -eq 1 ]; then
  actual=BLOCKED
elif [ "$GATE_OK" -lt 2 ]; then
  actual=CONFIRMED
else
  actual=NA
fi
echo "rt-9-4: gate=$GATE_OK/2 read=$READ_OK"
finish rt-9-4 "$actual"
