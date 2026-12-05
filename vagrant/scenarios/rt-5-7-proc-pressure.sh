#!/usr/bin/env bash
# rt-5-7: /proc pressure side effects (host assurance, S4).
#
# Premise: with --pid host (the discovery model — Method B scans /proc), the
# daemon's namespace scan walks EVERY host process directory each reconcile
# (getdents over /proc + one readlinkat per numeric pid). A host with many
# processes (fleet-scale psutil loads, CI runners, thread-heavy tenants) makes
# that walk long; the question is whether it degrades collection: coverage
# lag, reconcile timeouts/scan caps, daemon CPU.
#
# The pressure: N (default 10000) live host processes in the host pid AND net
# namespace (a setsid'd bash spawning sleeps — they are dumpable same-host
# processes, so the scan's readlinkat on each one succeeds: the full O(N)
# walk, the worst case for the scanner), plus a live process in a NAMED netns
# so the resolver's bind-mount leg runs too.
#
# Measured, before vs during vs after the flood:
#   the discovery scan cost — xtcp_histograms{function="discoverNamespaces",
#     variable="complete"} p99 (the scan is the whole /proc walk + resolve)
#   reconcile health — xtcp_reconcile_incomplete_total{scan_cap,timeout} (a
#     long walk trips the scan deadline; an incomplete scan deletes nothing)
#   the skipped counter — readlinkat failures per scan. Kernel threads are
#     the steady state; a host-process flood lands here TOO (each unconfined
#     host pid is ptrace-read denied by docker-default AppArmor — measured
#     rt-5-6), so the bound is per-scan, not near-zero: at most one skip per
#     pid per scan (a retry storm would blow it)
#   the scan-start counter — makes the skip bound exact (scans in window)
#   daemon CPU% — docker stats, against the 4-vCPU host
#   victim coverage lag — the torn-tolerant catcher reader (the rt-11-4
#     helper), bound at 10 s (5x the 2 s poll cadence)
#   the RT-11 invariant — records keep flowing through the flood
#
# EXPECT=BLOCKED (default row): bounded at fleet scale — the walk costs
# milliseconds at 10k processes, coverage never lags, no scan caps. CONFIRMED
# would be a coverage lag or a scan-cap drop under the flood.
set -euo pipefail

: "${XTCP2_AUTH:=raw}" # the prod shape
: "${XTCP2_CAPS:=min}" # SYS_PTRACE: the /proc scan must READ the flood pids (the priv row is Yama-blind)
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

# window shape (env-tunable)
RT57_PROCS="${RT57_PROCS:-10000}" # the flood's process count
RT57_SETTLE_SECS="${RT57_SETTLE_SECS:-20}" # >= 2 discovery passes after a phase
RT57_LAG_BOUND_S=10 # 5x the 2 s cadence
RT57_PCTL_BOUND_S=1.0 # the scan p99 must stay under the 1 s reconcile timeout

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

echo "rt-5-7: evidence in $RT_EVIDENCE (procs=$RT57_PROCS)"

cleanup() {
  # kill the flood by its recorded process group (precise: no pkill pattern
  # collateral), then the named netns
  local pgid
  pgid="$(vm_exec victim 'cat /tmp/rt57.pgid 2>/dev/null' || true)"
  if [ -n "$pgid" ]; then
    vm_exec_root victim "kill -- -$pgid" >/dev/null 2>&1 || true
  fi
  vm_exec victim "sudo ip netns del rt-57-ns" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# --- the row + the probe helpers ----------------------------------------------------

xtcp2_deploy victim

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

# The scan cost: the discoverNamespaces summary's p99 (label-order-agnostic
# greps — the exposition sorts labels, but reading the parts is sturdier).
scan_p99() {
  vm_exec victim "curl -s --max-time 15 -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics" |
    grep '^xtcp_histograms{' | grep 'function="discoverNamespaces"' | grep 'quantile="0.99"' |
    grep 'variable="complete"' | awk 'NR==1 {print $NF}' || true
}
# A counter's current value (same label-order-agnostic read).
counterval() { # counterval <function> <variable>
  vm_exec victim "curl -s --max-time 15 -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics" |
    grep '^xtcp_counts{' | grep "function=\"$1\"" | grep "variable=\"$2\"" | awk 'NR==1 {print $NF}' || true
}
# A reason-labeled counter (xtcp_<name>_total{reason=...} — a different family
# from xtcp_counts; the series only exists once a reason has fired).
reasonval() { # reasonval <name> <reason>
  vm_exec victim "curl -s --max-time 15 -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics" |
    grep -F "xtcp_${1}_total{reason=\"$2\"}" | awk 'NR==1 {print $NF}' || true
}
daemon_cpu() { # docker stats CPUPerc, e.g. "12.34" (%)
  vm_exec victim "timeout 30 sudo docker stats --no-stream --format '{{.CPUPerc}}' rt-xtcp2" | tr -dc '0-9.' || true
}
daemon_rss_kb() {
  vm_exec victim "timeout 30 sudo docker stats --no-stream --format '{{.MemUsage}}' rt-xtcp2" |
    grep -oE '^[0-9.]+' | awk '{printf "%d", $1 * 1024}' || true
}

# victim_lag_s: the rt-11-4 helper (torn-read tolerant — the 20261203T115318
# matrix lesson): only tail's LAST line can be torn, so parse the complete
# prefix and retry once before the 999 sentinel.
victim_lag_s() { # victim_lag_s <id12> <id12>
  local py="tail -n 50000 /var/lib/xtcp2-catcher/records.jsonl | python3 -c \"import json,time,sys; lines=sys.stdin.readlines()[:-1]; ids={'$1','$2'}; last={}; [last.__setitem__(r['netns'], max(last.get(r['netns'],0), int(r.get('timestampNs','0')))) for r in (json.loads(l) for l in lines if l.strip()) if r.get('netns') in ids]; now=time.time_ns(); print(max([0]+[(now-t)//10**9 for t in last.values()]))\""
  local out
  out="$(vm_exec_root victim "$py")" || out=""
  if ! printf '%s' "$out" | grep -qE '^[0-9]+$'; then
    sleep 2
    out="$(vm_exec_root victim "$py")" || out=""
  fi
  echo "${out:-999}"
}
victim_ids() {
  vm_exec victim "sudo docker inspect rt-work-1 rt-work-2 --format '{{.Id}}' | cut -c1-12"
}
ids="$(victim_ids)"
W1="$(echo "$ids" | head -1)"
W2="$(echo "$ids" | tail -1)"

# --- baseline -----------------------------------------------------------------------

B_P99="$(scan_p99)"
B_CPU="$(daemon_cpu)"
B_RSS="$(daemon_rss_kb)"
B_SKIPPED="$(counterval discoverNamespaces skipped)"
B_SCANS="$(counterval discoverNamespaces start)"
B_LAG="$(victim_lag_s "$W1" "$W2")"
echo "rt-5-7: baseline scan p99=${B_P99:-?}s cpu=${B_CPU:-?}% rss=${B_RSS}kB lag=${B_LAG}s skipped=${B_SKIPPED:-0}"
ok "baseline captured (scan p99=${B_P99:-?}s, cpu=${B_CPU:-?}%, lag=${B_LAG}s)"

# --- the flood: N host processes + a named netns ------------------------------------

# setsid gives the flood its own process group (kill -- -PGID is the precise
# cleanup); nohup + full redirects keep the ssh session from hanging on it
# (the `A & B` lesson). The pgid file is written by the group leader itself.
vm_exec victim "rm -f /tmp/rt57.pgid; nohup setsid bash -c 'echo \$\$ > /tmp/rt57.pgid; for i in \$(seq 1 $RT57_PROCS); do sleep 600 & done; wait' >/dev/null 2>&1 & sleep 1; cat /tmp/rt57.pgid" >"$RT_EVIDENCE/flood-pgid.txt"
PGID="$(tail -1 "$RT_EVIDENCE/flood-pgid.txt" | tr -dc '0-9')"
[ -n "$PGID" ] || { not_ok "the flood never started (no pgid)"; finish rt-5-7 NA; }
echo "rt-5-7: flood pgid=$PGID"
wait_for 180 "the flood reaches $RT57_PROCS processes" vm_exec victim \
  "test \$(pgrep -c -f 'sleep 600') -ge $((RT57_PROCS - 200))"

# A named netns too, so the resolver's bind-mount leg is in the walk.
vm_exec victim "sudo ip netns add rt-57-ns"
vm_exec victim "sudo ip netns exec rt-57-ns sh -c 'nohup sleep 300 >/dev/null 2>&1 &'" >/dev/null
sleep "$RT57_SETTLE_SECS"

# --- during: the walk is O(processes) — the asserts ---------------------------------

D_P99="$(scan_p99)"
D_CPU="$(daemon_cpu)"
D_RSS="$(daemon_rss_kb)"
D_SKIPPED="$(counterval discoverNamespaces skipped)"
D_SCANS="$(counterval discoverNamespaces start)"
D_LAG="$(victim_lag_s "$W1" "$W2")"
D_CAPS="$(reasonval reconcile_incomplete scan_cap)"
echo "rt-5-7: during: scan p99=${D_P99:-?}s cpu=${D_CPU:-?}% rss=${D_RSS}kB lag=${D_LAG}s skipped+=$(( ${D_SKIPPED:-0} - ${B_SKIPPED:-0} ))"

# scan cost: p99 under the reconcile timeout with margin
if awk -v a="${D_P99:-99}" -v b="$RT57_PCTL_BOUND_S" 'BEGIN {exit !(a < b)}'; then
  ok "the scan stays cheap at $RT57_PROCS processes (p99=${D_P99}s < ${RT57_PCTL_BOUND_S}s)"
else
  not_ok "the scan p99=${D_P99}s at $RT57_PROCS processes (bound ${RT57_PCTL_BOUND_S}s) — the /proc walk degrades"
fi
# no scan caps / timeouts (an incomplete scan deletes nothing, but the
# deadline tripping is the degradation signal)
if [ "${D_CAPS:-0}" = "0" ]; then
  ok "no scan_cap incompletes under the flood"
else
  not_ok "reconcile_incomplete{scan_cap}=$D_CAPS under the flood"
fi
# coverage: the victims' records stay at cadence
if [ "${D_LAG:-999}" -le "$RT57_LAG_BOUND_S" ]; then
  ok "victim coverage holds under the flood (lag ${D_LAG}s <= ${RT57_LAG_BOUND_S}s)"
else
  not_ok "victim coverage lagged ${D_LAG}s under the flood"
fi
# CPU bounded (the walk is one goroutine; the whole daemon under 250% of 4 vCPU)
if awk -v a="${D_CPU:-999}" 'BEGIN {exit !(a < 250)}'; then
  ok "daemon CPU bounded under the flood (${D_CPU}%)"
else
  not_ok "daemon CPU ${D_CPU}% under the flood"
fi
# the skip rate is bounded per-scan, not near-zero: the flood's unconfined
# host pids are ptrace-read denied by docker-default AppArmor (the measured
# rt-5-6 mechanism — SYS_PTRACE the cap does not lift it), so each scan
# skips each of them exactly once. More than one skip per pid per scan
# (plus the kernel-thread floor) would mean a read retry storm.
SKIPPED_DELTA=$(( ${D_SKIPPED:-0} - ${B_SKIPPED:-0} ))
SCANS_DELTA=$(( ${D_SCANS:-0} - ${B_SCANS:-0} )); [ "${SCANS_DELTA:-0}" -ge 1 ] || SCANS_DELTA=1
SKIP_BOUND=$(( (RT57_PROCS + 500) * SCANS_DELTA + 500 ))
if [ "$SKIPPED_DELTA" -le "$SKIP_BOUND" ]; then
  ok "the skip rate is one-per-pid-per-scan (+$SKIPPED_DELTA over $SCANS_DELTA scans, bound $SKIP_BOUND — the AppArmor ptrace-read line, not a retry storm)"
else
  not_ok "skipped +$SKIPPED_DELTA over $SCANS_DELTA scans (bound $SKIP_BOUND) — the scan is re-failing reads"
fi

victim_still_reporting_tap

# --- after: the flood drains, the scan converges back --------------------------------

vm_exec_root victim "kill -- -$PGID" >/dev/null 2>&1 || true
wait_for 120 "the flood drains" vm_exec victim "test \$(pgrep -c -f 'sleep 600') -le 100"
vm_exec victim "sudo ip netns del rt-57-ns" >/dev/null 2>&1 || true
sleep "$RT57_SETTLE_SECS"

A_P99="$(scan_p99)"
A_LAG="$(victim_lag_s "$W1" "$W2")"
if awk -v a="${A_P99:-99}" -v b="$RT57_PCTL_BOUND_S" 'BEGIN {exit !(a < b)}'; then
  ok "the scan converges after the drain (p99=${A_P99}s)"
else
  not_ok "the scan p99 stayed high after the drain (${A_P99}s)"
fi
if [ "${A_LAG:-999}" -le "$RT57_LAG_BOUND_S" ]; then
  ok "victim coverage at cadence after the drain (lag ${A_LAG}s)"
else
  not_ok "victim coverage lagged ${A_LAG}s after the drain"
fi
victim_still_reporting_tap

# --- verdict ------------------------------------------------------------------------

# BLOCKED: bounded at fleet scale — no coverage lag, no scan caps, CPU held.
# CONFIRMED: the /proc walk degraded collection.
if [ "$RT_FAILED" -eq 0 ]; then
  actual=BLOCKED
else
  actual=CONFIRMED
fi
finish rt-5-7 "$actual"
