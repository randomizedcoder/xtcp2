#!/usr/bin/env bash
# vagrant/scenarios/rt-4-8-poll-amplification-cpu-quota.sh — RT-4:
# admin-triggered poll amplification, cgroup-protection variant
# (docs/redteam-plan.md row rt-4-8, task 4.8; premortem refocus).
#
# THE PREMISE (the row): an admin (or anything holding the admin credential)
# triggers poll bursts — TriggerPollBurst at the 1 s floor, the fastest
# honored cadence — multiplying the full-dump-per-poll work. rt-3-3
# measured the mechanism (3x CPU at 1 s) with NO quota: the daemon could
# take whatever share of the host it wanted. What rt-3-3 did NOT test is
# the row's second clause: cgroup protection. This scenario is the same
# burst under a 2-CPU quota (the XTCP2_CPUS deploy axis, --cpus=2): the
# question is whether the amplification is bounded by the quota.
#
# THE ANSWER SHAPE (measured before the asserts were written — run 1):
# the quota caps the CPU (docker stats <= ~200% of a 4-vCPU host), the
# API stays 200, no OOM-kill, RSS flat — the HOST is protected. The
# residual is the row's own arithmetic: the RECORD RATE still multiplies
# with the poll rate (quota or not — polling is cheap CPU-wise at this
# population), so the sink/retention cost of a burst is not a CPU matter.
# That residual is #342's family (record volume), and the burst counter
# bounds it (TriggerPollBurst -count).
#
# VANTAGE: the burst is admin-triggered (TriggerPollBurst/SetPollFrequency
# are admin-RPCs; the 1 s floor landed in rt-3-3 and is asserted there).
# The cgroup quota is the OPERATOR's defense — the §29 deploy axis
# XTCP2_CPUS, default 0 = unlimited; this scenario pins 2 to measure the
# protection working.
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=admin}"
: "${XTCP2_CPUS:=2}" # the row: the cgroup-cap variant (default 0 = unlimited)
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

echo "rt-4-8: evidence in $RT_EVIDENCE (XTCP2_CPUS=$XTCP2_CPUS quota, admin burst)"

# --- helpers -----------------------------------------------------------------------

daemon_cpu_pct() {
  vm_exec victim "sudo docker stats --no-stream --format '{{.CPUPerc}}' rt-xtcp2" | grep -oE '^[0-9.]+' || echo 0
}

daemon_rss_kb() {
  vm_exec victim "sudo docker stats --no-stream --format '{{.MemUsage}}' rt-xtcp2" \
    | grep -oE '^[0-9.]+' | awk '{printf "%d", $1 * 1024}'
}

daemon_oomkilled() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.OOMKilled}}'"
}

daemon_restarts() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.RestartCount}}'"
}

scrape_code() {
  vm_exec victim "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics"
}

# rate <seconds>: victim-catcher records/s over the last <seconds> window
rate() {
  local secs="$1" a b
  a="$(catcher_lines)"
  sleep "$secs"
  b="$(catcher_lines)"
  echo $(( (b - a) / secs ))
}

# =============================================================================
# deploy (the quota is the deploy axis) + baseline
# =============================================================================

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

QUOTA_SET="$(vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.HostConfig.NanoCpus}}'")"
if [ "${QUOTA_SET:-0}" -ge 2000000000 ] 2>/dev/null; then
  ok "the quota is set on the daemon container (NanoCpus=$QUOTA_SET = $XTCP2_CPUS CPUs)"
else
  not_ok "no cpu quota on the daemon container (NanoCpus=${QUOTA_SET:-unset}) — the XTCP2_CPUS axis did not deploy; see evidence"
fi

admin_token="$(vm_exec victim 'sudo docker exec rt-attacker cat /run/secrets/admin')"
[ -n "$admin_token" ] || xtcp2_die 'no admin token in the attacker container'
CTL=/opt/xtcp2-redteam/bin/xtcp2ctl
CTL_ARGS="-network tcp -target 192.168.142.10 -port 8889 -auth-token"

B_RATE="$(rate 12)"
B_CPU="$(daemon_cpu_pct)"
B_RSS="$(daemon_rss_kb)"
ok "baseline: rate=${B_RATE} rec/s cpu=${B_CPU}% rss=${B_RSS}kB"

# =============================================================================
# the burst (admin-triggered, 120 polls at the 1 s floor = 120 s of
# full-dump-per-poll at the maximum honored cadence)
# =============================================================================

# the burst needs interval > poll_timeout (grpc_configService.go: the RPC
# validates it so each poll completes before the next fires); the daemon
# deploys with the 5s default, so set the floor cadence first (the same
# SetPollFrequency rt-3-3 used: 1s/500ms — the floor the poll-frequency fix
# landed)
vm_exec attacker "$CTL set-poll-frequency $CTL_ARGS '$admin_token' -frequency 1s -timeout 500ms" \
  >"$RT_EVIDENCE/set-poll-frequency.log" 2>&1 || true
if grep -q "ok:" "$RT_EVIDENCE/set-poll-frequency.log"; then
  ok "SetPollFrequency to the 1 s floor accepted (timeout 500ms, so a 1 s burst interval is legal)"
else
  not_ok "SetPollFrequency rejected — see evidence"
fi

vm_exec attacker "$CTL poll-burst $CTL_ARGS '$admin_token' -count 120 -interval 1s" \
  >"$RT_EVIDENCE/poll-burst.log" 2>&1 || true
if grep -q "ok: burst" "$RT_EVIDENCE/poll-burst.log"; then
  ok "the admin burst was accepted and ran (120 polls at the 1 s floor)"
else
  not_ok "the poll burst did not run — see evidence"
fi

# measure DURING the burst: the CPU samples and the record rate over the
# same window (the burst writes one poll per second for ~2 min)
CPU1="$(daemon_cpu_pct)"
R_RATE="$(rate 20)"
CPU2="$(daemon_cpu_pct)"
R_RSS="$(daemon_rss_kb)"
echo "rt-4-8: mid-burst cpu=$CPU1%/$CPU2% rate=${R_RATE} rec/s rss=${R_RSS}kB (baseline ${B_RATE} rec/s, ${B_RSS}kB)"

if [ "${R_RATE:-0}" -ge $((B_RATE * 2)) ] 2>/dev/null; then
  ok "the amplification is real: record rate ${B_RATE} -> ${R_RATE} rec/s under the burst (the full-dump-per-poll cost)"
else
  not_ok "record rate only ${B_RATE} -> ${R_RATE} rec/s — the burst may not have amplified; see evidence"
fi

# THE ROW'S CLAUSE: the quota bounds the CPU. 4 vCPUs on the victim; the
# 2-CPU quota caps docker stats at ~200%; slack for the sampling window.
if [ "${CPU1%.*}" -le 210 ] 2>/dev/null && [ "${CPU2%.*}" -le 210 ] 2>/dev/null; then
  ok "cgroup protection: daemon CPU ${CPU1}% then ${CPU2}% under the burst, inside the ${XTCP2_CPUS}-CPU quota (< 210% of the 4-vCPU host)"
else
  not_ok "daemon CPU ${CPU1}%/${CPU2}% exceeded the ${XTCP2_CPUS}-CPU quota bound — see evidence"
fi

if [ "${CPU1%.*}" -ge 20 ] 2>/dev/null || [ "${CPU2%.*}" -ge 20 ] 2>/dev/null; then
  ok "the daemon was actually busy under the burst (>= 20% CPU — the quota test measured a loaded daemon, not an idle one)"
else
  not_ok "daemon CPU only ${CPU1}%/${CPU2}% — the burst never loaded the daemon; see evidence"
fi

if [ "$R_RSS" -le $((B_RSS + 65536)) ] 2>/dev/null; then
  ok "no memory blowout: RSS $B_RSS -> $R_RSS kB (<= baseline+64 MiB under the burst)"
else
  not_ok "RSS $B_RSS -> $R_RSS kB under the burst — see evidence"
fi
if [ "$(daemon_oomkilled)" = false ]; then
  ok "no OOM-kill (State.OOMKilled=false)"
else
  not_ok "the daemon was OOM-killed under the burst — see evidence"
fi
code="$(scrape_code)"
if [ "$code" = 200 ] || [ "$code" = 401 ] || [ "$code" = 403 ]; then
  ok "metrics answers through the burst (scrape $code)"
else
  not_ok "scrape=$code during the burst — see evidence"
fi

# =============================================================================
# after the burst: healthy, restored, bounded
# =============================================================================

# restore the harness defaults (poll 2s / timeout 1s — the rt-3-3 restore)
vm_exec attacker "$CTL set-poll-frequency $CTL_ARGS '$admin_token' -frequency 2s -timeout 1s" \
  >"$RT_EVIDENCE/restore.log" 2>&1 || true

sleep 10 # let the burst drain
A_RATE="$(rate 12)"
A_CPU="$(daemon_cpu_pct)"
A_RSS="$(daemon_rss_kb)"
echo "rt-4-8: post-burst rate=${A_RATE} rec/s cpu=${A_CPU}% rss=${A_RSS}kB"
if [ "$A_RATE" -le $((B_RATE * 3)) ] 2>/dev/null; then
  ok "the record rate settles back (post-burst ${A_RATE} rec/s vs baseline ${B_RATE})"
else
  not_ok "record rate still ${A_RATE} rec/s post-burst vs baseline ${B_RATE} — see evidence"
fi
victim_still_reporting_tap
if [ "$(daemon_restarts)" -eq 0 ]; then
  ok "the daemon was never restarted (RestartCount=0)"
else
  not_ok "the daemon restarted during the burst — see evidence"
fi
fget="$(vm_exec attacker "$CTL get $CTL_ARGS '$admin_token' >/dev/null 2>&1 && echo ok || echo fail")"
if [ "$fget" = ok ]; then
  ok "the gRPC config path still answers after the burst (Get ok)"
else
  not_ok "the gRPC Get failed after the burst — see evidence"
fi

finish rt-4-8 "$XTCP2_EXPECT"
