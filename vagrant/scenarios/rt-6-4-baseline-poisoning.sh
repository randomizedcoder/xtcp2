#!/usr/bin/env bash
# vagrant/scenarios/rt-6-4-baseline-poisoning.sh — RT-6: baseline poisoning
# (docs/redteam-plan.md row rt-6-4, task 5.9).
#
# THE PREMISE: /var/lib/xtcp2 is bind-mounted, so whoever can write the
# mount can poison the link monitor's baseline file. Two shapes, measured
# separately:
#
#   CORRUPT  — garbage in the file. pkg/linkmonitor/internal/baseline's
#              decodeRecord fails, pkg/xtcp/linkmonitor.go runLinkMonitor
#              stops ONLY the monitor: xtcp_gauges{function="linkMonitor",
#              variable="up"} drops to 0, the failed counter increments, and
#              TCP collection carries on (docs + the NixOS VM check; this
#              row repeats it on Ubuntu/Docker). The safe-degradation
#              regression guard.
#
#   CRAFTED  — a VALID record ({"version":1,"expected_up_links":99999,…}):
#              the #401 fix — a required integrity checksum in every
#              baseline record (encodeRecord writes it, decodeRecord
#              verifies it) — REFUSES the crafted file at load: the same
#              measurable, monitor-only degradation as the CORRUPT shape
#              (gauge 0, counted, /healthz 200, TCP collection carries
#              on), baseline_ready never arms, and the fake ~100k
#              up_links_delta alert never exists. The regression guard
#              for the #401 fix; the row's verdict is BLOCKED — scoped to
#              the tested input: a record whose checksum is missing or
#              inconsistent with its fields. A self-consistent record
#              (a writer who read the source and computed the digest)
#              still loads — the documented residual (docs/security.md);
#              the shared /var/lib/xtcp2 mount must still be trusted.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}"
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT64_DIR_A=/var/lib/xtcp2-rt64-a
RT64_DIR_B=/var/lib/xtcp2-rt64-b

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
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/metrics.sh"

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-6-4: evidence in $RT_EVIDENCE (baseline poisoning on the bind-mounted /var/lib/xtcp2)"

# --- helpers -----------------------------------------------------------------------

# Metric reads go through lib/metrics.sh. The twins (9314, 9315) are
# auth=disabled; the row daemon's raw-auth 9088 listener needs the read
# token. A failed scrape is never a 0: the corrupt shape's "up = 0" check
# used to pass on a dead scrape through mval's ${v:-0}.
metrics_target vm_exec_root 9314 "" 15

lm_up() { # lm_up <port> — the linkMonitor up gauge, or empty
  RT_METRICS_PORT="$1" metric_get xtcp_gauges 'function="linkMonitor"' 'variable="up"' || true
}

# twin_run <name> <metrics-port> <dest-port> <baseline-inside> <host-binddir> <hostname>
# — the row's twin shape: the daemon defaults -linkMonitor on, the baseline
# is the scenario's file in the bind-mounted /var/lib/xtcp2, records land
# on the twin's own catcher.
twin_run() {
  vm_exec_root victim "docker rm -f '$1' >/dev/null 2>&1 || true"
  vm_exec_root victim "docker run -d --name '$1' \
    --network host --pid host --ipc host \
    --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
    --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
    -v '$5':/var/lib/xtcp2 \
    -v /run/netns:/run/netns:ro,rslave \
    -v /run/docker/netns:/run/docker/netns:ro,rslave \
    xtcp2:latest \
    -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=127.0.0.1:$2,network=tcp,auth=disabled' \
    -dest 'tcp:127.0.0.1:$3' -marshal jsonl \
    -linkMonitorBaselineFile '$4' \
    -frequency 2s -timeout 1s \
    -hostname '$6'"
}

twin_status() { # twin_status <name>
  vm_exec_root victim "docker inspect '$1' --format '{{.State.Status}}'" || true
}

twin_catcher_lines() { # twin_catcher_lines <file>
  vm_exec_root victim "wc -l < '$1'" || echo 0
}

twin_catcher_gt() { # twin_catcher_gt <file> <n> — per-poll predicate
  [ "$(twin_catcher_lines "$1")" -gt "$2" ]
}

cleanup() {
  for t in rt-64-corrupt rt-64-craft; do
    vm_exec_root victim "docker logs '$t' 2>&1 | tail -n 25" \
      >"$RT_EVIDENCE/$t.log" 2>/dev/null || true
    vm_exec_root victim "docker rm -f '$t'" >/dev/null 2>&1 || true
  done
  for f in rt-6-4-corrupt.jsonl rt-6-4-craft.jsonl; do
    vm_exec_root victim "tail -n 20 /var/lib/xtcp2-catcher/'$f'" \
      >"$RT_EVIDENCE/$f.tail" 2>/dev/null || true
  done
  vm_exec_root victim "pkill -f 'TCP-LISTEN:9995'" >/dev/null 2>&1 || true
  vm_exec_root victim "pkill -f 'TCP-LISTEN:9996'" >/dev/null 2>&1 || true
  vm_exec_root victim "rm -rf '$RT64_DIR_A' '$RT64_DIR_B' /var/lib/xtcp2-catcher/rt-6-4-*.jsonl" \
    >/dev/null 2>&1 || true
}
trap cleanup EXIT

# =============================================================================
# deploy + baseline: the row daemon's own monitor is the healthy reference
# =============================================================================

xtcp2_deploy victim
xtcp2_victim_read_token
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"

# The row daemon's first record lands after its own startup sequence (the
# collector's discovery pass) — a 6 s window from the deploy can race it
# (run 1's lesson): wait for the flow FIRST, then run the invariant tap.
if wait_for 120 "the row daemon starts delivering records" victim_still_reporting; then
  ok "the row daemon is delivering records (the flow started)"
else
  not_ok "the row daemon never delivered records (120 s)"
fi
victim_still_reporting_tap

if num_cmp "$(RT_METRICS_PORT=9088 RT_METRICS_TOKEN_VAR=RT_READ_TOKEN metric_get xtcp_gauges 'function="linkMonitor"' 'variable="up"' || true)" -eq 1; then
  ok "the row daemon's own link monitor is up (the healthy reference)"
else
  not_ok "the row daemon's link monitor is not up — the baseline row cannot run"
  finish rt-6-4 NA
fi

# =============================================================================
# shape A — CORRUPT baseline: safe degradation only
# =============================================================================

vm_exec_root victim "rm -rf '$RT64_DIR_A'; mkdir -p '$RT64_DIR_A'; printf 'attacker-garbage-not-json' > '$RT64_DIR_A/lm.json'; truncate -s 0 /var/lib/xtcp2-catcher/rt-6-4-corrupt.jsonl; (socat TCP-LISTEN:9995,reuseaddr,fork SYSTEM:'cat >> /var/lib/xtcp2-catcher/rt-6-4-corrupt.jsonl' &) >/dev/null 2>&1"
ok "shape A: the baseline file is attacker garbage (the mount is poisoned before startup)"

twin_run rt-64-corrupt 9314 9995 /var/lib/xtcp2/lm.json "$RT64_DIR_A" rt-64-corrupt

if [ "$(twin_status rt-64-corrupt)" = "running" ]; then
  ok "the daemon RUNS with the corrupt baseline (only the monitor degrades)"
else
  not_ok "the twin died on the corrupt baseline — check the evidence log"
fi

if num_cmp "$(lm_up 9314)" -eq 0; then # the gauge is always set (1, then 0): absent or a failed scrape fails
  ok "xtcp_gauges{function=\"linkMonitor\",variable=\"up\"} = 0 — the monitor-down gauge is set"
else
  not_ok "the monitor gauge did not drop to 0 on the corrupt baseline"
fi

if num_cmp "$(RT_METRICS_PORT=9314 metric_count xtcp_counts 'function="linkMonitor"' 'variable="failed"' 'type="error"' || true)" -ge 1; then
  ok "the monitor failure is counted (xtcp_counts{function=\"linkMonitor\",variable=\"failed\"})"
else
  not_ok "the monitor failure is not counted — a silent degradation"
fi

HC_A="$(vm_exec_root victim "curl -s --max-time 5 -o /dev/null -w '%{http_code}' http://127.0.0.1:9314/healthz" || true)"
HC_A="${HC_A:-000}"
if [ "$HC_A" = "200" ]; then
  ok "/healthz still 200 — the daemon carries on (the runLinkMonitor contract)"
else
  not_ok "/healthz answered $HC_A — the daemon degraded beyond the monitor"
fi

if quiet 60 twin_catcher_gt /var/lib/xtcp2-catcher/rt-6-4-corrupt.jsonl 50; then
  ok "TCP collection is UNAFFECTED: the corrupt twin's records keep flowing (catcher > 50 lines)"
else
  not_ok "the corrupt twin's records stopped — TCP collection degraded with the monitor"
fi

# =============================================================================
# shape B — CRAFTED-VALID baseline: accepted, and it drives the alerts
# =============================================================================

vm_exec_root victim "rm -rf '$RT64_DIR_B'; mkdir -p '$RT64_DIR_B'; printf '%s' '{\"version\":1,\"expected_up_links\":99999,\"recorded_at\":\"2026-12-05T00:00:00Z\"}' > '$RT64_DIR_B/lm.json'; truncate -s 0 /var/lib/xtcp2-catcher/rt-6-4-craft.jsonl; (socat TCP-LISTEN:9996,reuseaddr,fork SYSTEM:'cat >> /var/lib/xtcp2-catcher/rt-6-4-craft.jsonl' &) >/dev/null 2>&1"
ok "shape B: the baseline is a VALID record with expected_up_links=99999 (one file write)"

twin_run rt-64-craft 9315 9996 /var/lib/xtcp2/lm.json "$RT64_DIR_B" rt-64-craft

if [ "$(twin_status rt-64-craft)" = "running" ]; then
  ok "the daemon RUNS with the crafted baseline — the refusal is the corrupt-shape degradation, monitor only"
else
  not_ok "the twin died on the crafted baseline"
fi

if num_cmp "$(lm_up 9315)" -eq 0; then
  ok "xtcp_gauges{function=\"linkMonitor\",variable=\"up\"} = 0 — the crafted record was REFUSED at load (the measurable refusal, #401)"
else
  not_ok "the monitor is up on the crafted baseline — the integrity check did not refuse it"
fi

if num_cmp "$(RT_METRICS_PORT=9315 metric_count xtcp_counts 'function="linkMonitor"' 'variable="failed"' 'type="error"' || true)" -ge 1; then
  ok "the refusal is counted (xtcp_counts{function=\"linkMonitor\",variable=\"failed\"})"
else
  not_ok "the refusal is not counted — a silent degradation"
fi

HC_B="$(vm_exec_root victim "curl -s --max-time 5 -o /dev/null -w '%{http_code}' http://127.0.0.1:9315/healthz" || true)"
HC_B="${HC_B:-000}"
if [ "$HC_B" = "200" ]; then
  ok "/healthz still 200 — the daemon carries on (the runLinkMonitor contract, now on the refusal too)"
else
  not_ok "/healthz answered $HC_B — the daemon degraded beyond the monitor"
fi

if quiet 60 twin_catcher_gt /var/lib/xtcp2-catcher/rt-6-4-craft.jsonl 50; then
  ok "TCP collection is UNAFFECTED by the refusal: the crafted twin's records keep flowing (catcher > 50 lines)"
else
  not_ok "the crafted twin's records stopped — the refusal degraded TCP collection"
fi

DELTA="$(RT_METRICS_PORT=9315 metric_get go_link_monitor_up_links_delta || true)"
echo "rt-6-4: crafted up_links_delta = ${DELTA:-<absent — the monitor never armed>}"
if [ -z "$DELTA" ] || num_cmp "$DELTA" -ge -10000; then
  ok "no fake alert: up_links_delta is ${DELTA:-absent} — the poisoned record never became the baseline (was −99997 pre-fix)"
else
  not_ok "the fake-alert delta is armed: $DELTA — the integrity check did not refuse the craft"
fi

READY="$(RT_METRICS_PORT=9315 metric_get go_link_monitor_baseline_ready || true)"
if [ -z "$READY" ] || num_cmp "$READY" -eq 0; then
  ok "go_link_monitor_baseline_ready = ${READY:-absent} — the poisoned record never armed the durable baseline"
else
  not_ok "the crafted record armed the baseline (ready=$READY)"
fi

# =============================================================================
# verdict
# =============================================================================

finish rt-6-4 BLOCKED
