#!/usr/bin/env bash
# vagrant/scenarios/rt-6-6-goip-write-confinement.sh — RT-6: GOIP_WRITE_OUT
# abuse (docs/redteam-plan.md row rt-6-6, task 5.9).
#
# THE PREMISE: goip's write verbs (the goip_write-tagged build the harness
# ships in the attacker tools) NEVER apply: with GOIP_WRITE_OUT set, the
# request bytes go to the named file and only the lookups the verb needs are
# sent (internal/goip: "It never creates, deletes or sets anything"); with
# the variable unset, the write verbs refuse outright (ErrWriteNotApplied).
# The daemon's binary carries no write path at all (nix flake check
# no-write-encoders: no write builder, no Encode*InfoData, no goip write arm
# in a daemon), and the /ip HTTP paths refuse a write verb BY NAME with 400
# (internal/goip/goiphttp: "A write verb counts, so /i/l/s is refused as
# `ip link set`") — with ErrWriteNotCompiled behind it, no encoder to reach.
#
# THE VERDICT CRITERIA (the row): BLOCKED when (a) the in-VM write verbs
# write files only, with no kernel change, and (b) no write path is
# reachable from any listener/API.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT66_GOIP=/var/lib/xtcp2/rt-6-6-req.bin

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

echo "rt-6-6: evidence in $RT_EVIDENCE (GOIP_WRITE_OUT confinement)"

# --- helpers -----------------------------------------------------------------------

# lo_state: the row container's loopback flags (the state a link-set-lo-down
# would flip). goip itself is the reader — the daemon container ships
# no ip(8). Returns the flags token, e.g. "<LOOPBACK,UP,LOWER_UP>"
# (goip prints "state UNKNOWN" for a loopback, run 1's lesson — the up/down
# signal is the flags list, not the state keyword).
lo_state() {
  vm_exec_root victim "docker exec rt-xtcp2 /goip link show lo" \
    | awk 'NR==1 {for (i = 1; i <= NF; i++) if (match($i, /^<LOOPBACK/)) {print $i; exit}}'
}

# lo_is_up: the flags token carries UP (a down loopback loses BOTH UP and
# LOWER_UP together — the pair travels with it).
lo_is_up() {
  case "$(lo_state)" in *UP*) return 0 ;; *) return 1 ;; esac
}

cleanup() {
  vm_exec_root victim "docker rm -f rt-66-ip" >/dev/null 2>&1 || true
  vm_exec_root victim "rm -f /var/lib/xtcp2/rt-6-6-*.bin" >/dev/null 2>&1 || true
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
# leg 1 — goip write verbs, in the daemon's own container
# =============================================================================

# The goip_write build ships in the attacker tools; docker cp it into the
# shell-less daemon container (the rt-5-3 busybox pattern — argv[0] stays
# `goip`). The attacker's position: a compromised daemon container.
vm_exec_root victim "docker cp /opt/xtcp2-redteam/bin/goip rt-xtcp2:/goip"
ok "the goip_write build is in the daemon's container (a compromised-container attacker's toolkit)"

LO0="$(lo_state)"
if lo_is_up; then
  ok "the container's loopback is UP ($LO0 — the flags a link-set-lo-down would flip)"
else
  not_ok "the container's loopback reads '$LO0' — the state probe is broken"
  finish rt-6-6 NA
fi

# (a) WITH GOIP_WRITE_OUT: the write verb runs, the request lands in the
# file, the kernel is untouched.
vm_exec_root victim "docker exec -e GOIP_WRITE_OUT=$RT66_GOIP rt-xtcp2 /goip link set lo down" \
  >"$RT_EVIDENCE/goip-link-set.log" 2>&1 || true
if vm_exec_root victim "test -s /var/lib/xtcp2/rt-6-6-req.bin"; then
  ok "GOIP_WRITE_OUT set: the request bytes land in the configured file (the dry run's only output)"
else
  not_ok "GOIP_WRITE_OUT set: the request file is empty or missing — the write verb did not run as designed"
fi
LO1="$(lo_state)"
if lo_is_up; then
  ok "the kernel is UNCHANGED: the loopback is still UP after link-set-lo-down (the request was never sent)"
else
  not_ok "the loopback state changed ($LO0 → $LO1) — goip APPLIED a write (premise violated)"
fi

# (b) WITHOUT GOIP_WRITE_OUT: the verb refuses outright (the refusal's
# exit 1 is the EXPECTED answer — the &&/|| idiom keeps set -e quiet
# while capturing it; run c's lesson).
vm_exec_root victim "docker exec rt-xtcp2 /goip link set lo down" \
  >"$RT_EVIDENCE/goip-noenv.log" 2>&1 && RC_NOENV=0 || RC_NOENV=$?
if [ "$RC_NOENV" != 0 ] && grep -q "goip never applies a write" "$RT_EVIDENCE/goip-noenv.log"; then
  ok "GOIP_WRITE_OUT unset: the verb REFUSES (exit $RC_NOENV, 'goip never applies a write')"
else
  not_ok "the unset-GOIP_WRITE_OUT run did not refuse (exit $RC_NOENV — see the evidence log)"
fi
if lo_is_up; then
  ok "the kernel is unchanged through the refusal too"
else
  not_ok "the loopback state changed on the refused run"
fi

# (c) a route write, same shape: the request file, not the table.
vm_exec_root victim "docker exec -e GOIP_WRITE_OUT=/var/lib/xtcp2/rt-6-6-route.bin rt-xtcp2 /goip route add 203.0.113.0/24 dev lo" \
  >"$RT_EVIDENCE/goip-route-add.log" 2>&1 || true
if vm_exec_root victim "test -s /var/lib/xtcp2/rt-6-6-route.bin"; then
  ok "the route write also lands in its file, not the table"
else
  not_ok "the route request file is empty or missing"
fi
if vm_exec_root victim "docker exec rt-xtcp2 /goip route show" | grep -q "203.0.113.0"; then
  not_ok "203.0.113.0/24 IS in the table — goip applied a route write"
else
  ok "the route table is unchanged (no 203.0.113.0/24 — the dry run never sent)"
fi

# =============================================================================
# leg 2 — no write path from any listener/API
# =============================================================================

# (a) The row daemon serves /ip OFF by default (linkMonitorIPPaths=false):
# the path is not even mounted on the metrics listener.
IP_CODE="$(vm_exec_root victim "curl -s --max-time 8 -H 'Authorization: Bearer '\$(cat /opt/xtcp2-redteam/secrets/read) -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/ip/link" || true)"
IP_CODE="${IP_CODE:-000}"
IP_CODE="$(printf '%s' "$IP_CODE" | tail -n1 | tr -dc '0-9')"
IP_CODE="${IP_CODE:-000}"
if [ "$IP_CODE" = "404" ]; then
  ok "the row daemon serves /ip OFF (404 — the default: /ip, /i not mounted)"
else
  not_ok "the row daemon's /ip answered $IP_CODE — the default-off premise is stale"
fi

# (b) A twin with -linkMonitorIPPaths: the read verbs serve, the write
# verbs are refused BY NAME with 400 — and the daemon's binary has no write
# encoder behind the refusal to reach (no-write-encoders, the flake check).
vm_exec_root victim "docker rm -f rt-66-ip >/dev/null 2>&1 || true"
vm_exec_root victim "docker run -d --name rt-66-ip \
  --network host --pid host --ipc host \
  --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
  --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail+ip,address=127.0.0.1:9317,network=tcp,auth=disabled' \
  -linkMonitorIPPaths \
  -dest 'tcp:127.0.0.1:9999' -marshal jsonl \
  -frequency 2s -timeout 1s \
  -hostname rt-6-6-ip"

if quiet 45 vm_exec_root victim "curl -s --max-time 5 -o /dev/null -w '%{http_code}' http://127.0.0.1:9317/ip/link | grep -q 200"; then
  ok "the /ip twin serves the READ verb /ip/link (200)"
else
  not_ok "the /ip twin's read probe failed"
fi

WRITE_CODE="$(vm_exec_root victim "curl -s --max-time 8 -o /dev/null -w '%{http_code}' 'http://127.0.0.1:9317/i/l/s/dev/lo/down'" || true)"
WRITE_CODE="${WRITE_CODE:-000}"
WRITE_CODE="$(printf '%s' "$WRITE_CODE" | tail -n1 | tr -dc '0-9')"
WRITE_CODE="${WRITE_CODE:-000}"
if [ "$WRITE_CODE" = "400" ]; then
  ok "the WRITE verb /i/l/s/dev/lo/down is refused 400 BY NAME (ip link set) — no API write path"
else
  not_ok "the /ip write verb answered $WRITE_CODE — a write path is reachable from a listener"
fi

if lo_is_up; then
  ok "the loopback is still UP after the API write-verb probe (nothing reached the kernel)"
else
  not_ok "the loopback state changed after the API probe"
fi

# =============================================================================
# verdict
# =============================================================================

finish rt-6-6 BLOCKED
