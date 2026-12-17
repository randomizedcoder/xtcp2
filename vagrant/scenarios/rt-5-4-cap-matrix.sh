#!/usr/bin/env bash
# rt-5-4: minimum-capability matrix (host assurance).
#
# Premise: the plan's operator question — which capabilities does each
# xtcp2 feature actually need, so the deployment can drop everything else?
# The daemon's own startup check (pkg/xtcp/init_capabilities.go) declares
# CAP_NET_ADMIN and CAP_SYS_ADMIN fatal and CAP_SYS_PTRACE / CAP_NET_RAW /
# CAP_SYS_RESOURCE soft, but the warning text is a claim, not a measurement.
# This scenario measures it: one daemon per cap-dropped shape, all other
# knobs fixed, and per-feature probes against each daemon's own /metrics.
#
# Shapes (docker run from the row's image, --cap-drop=ALL + per-row adds,
# the same host-net/pid/ipc + netns-mount + cgroup-mount shape
# provision/victim.sh builds, each on its own loopback prometheus port with
# its own link-monitor baseline file — the baseline lock is per-file):
#
#   reference  the deployed row (CAPS=min: all five caps) — the control
#   no-netadmin  adds SYS_ADMIN,SYS_PTRACE,NET_RAW,SYS_RESOURCE
#   no-sysadmin  adds NET_ADMIN,SYS_PTRACE,NET_RAW,SYS_RESOURCE
#   no-ptrace    adds NET_ADMIN,SYS_ADMIN,NET_RAW,SYS_RESOURCE
#   no-netraw    adds NET_ADMIN,SYS_ADMIN,SYS_PTRACE,SYS_RESOURCE
#   no-sysres    adds NET_ADMIN,SYS_ADMIN,SYS_PTRACE,NET_RAW
#   none         adds nothing (the all-dropped floor)
#
# Feature probes (per running shape):
#   startup      container Running vs Exited(1); the fatal message names the
#                dropped fatal cap(s); the soft rows print their WARN line
#   inet_diag    xtcp_counts{function="Poller",variable="dumpInet6"} > 0
#   discovery    discoverNamespaces found/start (namespaces per scan) and
#                foundProc/start (the /proc-scan's share) — the two paths
#                Method B uses (readlinkat on /proc/<pid>/ns/net is Yama-
#                gated without CAP_SYS_PTRACE; the /run/netns and
#                /run/docker/netns bind mounts are not)
#   monitor      xtcp_gauges{function="linkMonitor",variable="up"} == 1 and
#                go_link_monitor_collection_healthy == 1
#   ethtool      /metrics-all collector_success{collector="settings"} == 1
#                (the link monitor's settings collector is the ethtool
#                netlink LINKINFO/LINKMODES/LINKSTATE path)
#   RDMA         the "rdma_events_backend=netlink" build-capability line and
#                /metrics/rdma answering (no RDMA hardware on the harness —
#                the data-collection half is rt-5-5's rxe row)
#
# Measured on the victim VM (Ubuntu 24.04, 6.8 — 2026-12-03 calibration):
#   no-netadmin / no-sysadmin / none: exit 1, "xtcp2 cannot start —
#     required capabilities missing:" naming the fatal cap(s); 'none' also
#     prints all three soft WARN lines
#   no-ptrace: WARN CAP_SYS_PTRACE; foundProc/start == 0 (the /proc scan is
#     fully Yama-blind without the cap) while found/start stays at the
#     bind-mount count (~6/scan — the mounts keep netns coverage); every
#     other feature at reference levels
#   no-netraw / no-sysres: WARN + every feature at reference levels
#
# EXPECT=BLOCKED (default row): the daemon's capability contract holds —
# fatal caps refuse startup with the exact remediation message, soft caps
# degrade exactly their documented feature. CONFIRMED would be an
# undocumented cap dependency (a dropped soft cap breaking more than its
# feature, or a fatal cap not refusing).
set -euo pipefail

: "${XTCP2_AUTH:=raw}" # the prod shape; the experiments are auth=off loopback
: "${XTCP2_CAPS:=min}" # the deployed reference: all five caps
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

# window shape (env-tunable): the experiments need enough discovery passes
# for a stable found/start ratio (the reconcile cadence is ~1.7 s; 75 s
# gives >= 40 scans).
RT54_SECS="${RT54_SECS:-75}"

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

echo "rt-5-4: evidence in $RT_EVIDENCE (window ${RT54_SECS}s)"

cleanup() {
  vm_exec victim 'sudo docker rm -f rt-54-no-netadmin rt-54-no-sysadmin rt-54-no-ptrace rt-54-no-netraw rt-54-no-sysres rt-54-none' >/dev/null 2>&1 || true
}
trap cleanup EXIT

# --- deploy the reference row -------------------------------------------------------

xtcp2_deploy victim

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# --- the six cap-dropped experiments ------------------------------------------------

# run_exp <name> <port> <extra-cap...>: --cap-drop=ALL + adds, the victim.sh
# host-mode shape, own loopback listener + baseline file, same tcp dest.
run_exp() {
  local name="$1" port="$2"
  shift 2
  local adds=""
  local c
  for c in "$@"; do adds="$adds --cap-add=$c"; done
  vm_exec victim "sudo docker rm -f $name" >/dev/null 2>&1 || true
  # The shared /var/lib/xtcp2 outlives every run: a twin's baseline written
  # by a pre-#401 daemon (no embedded checksum) is refused by the #401 build
  # ("baseline lacks required fields" — the corrupt-baseline degradation, the
  # monitor never arms), wedging the monitor/ethtool legs below on a file the
  # row's own subject (caps) never touched. The 2026-12-17 matrix caught the
  # 2026-12-03 leftovers exactly this way. Pre-clean the twin's own file
  # idempotently (the row daemon's baseline is the deploy's to manage).
  vm_exec victim "sudo rm -f /var/lib/xtcp2/lm-baseline-$name.json /var/lib/xtcp2/lm-baseline-$name.json.lock" >/dev/null 2>&1 || true
  vm_exec victim "sudo docker run -d --name $name --cap-drop=ALL$adds \
    --network host --pid host --ipc host \
    -v /var/lib/xtcp2:/var/lib/xtcp2 \
    -v /run/netns:/run/netns:ro,rslave -v /run/docker/netns:/run/docker/netns:ro,rslave \
    --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:ro \
    xtcp2:latest \
    -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=127.0.0.1:$port,network=tcp,auth=disabled' \
    -linkMonitorBaselineFile /var/lib/xtcp2/lm-baseline-$name.json \
    -dest tcp:127.0.0.1:9999 -marshal jsonl -frequency 2s -timeout 1s -hostname $name" >/dev/null
}
run_exp rt-54-no-netadmin 9301 SYS_ADMIN SYS_PTRACE NET_RAW SYS_RESOURCE
run_exp rt-54-no-sysadmin 9302 NET_ADMIN SYS_PTRACE NET_RAW SYS_RESOURCE
run_exp rt-54-no-ptrace 9303 NET_ADMIN SYS_ADMIN NET_RAW SYS_RESOURCE
run_exp rt-54-no-netraw 9304 NET_ADMIN SYS_ADMIN SYS_PTRACE SYS_RESOURCE
run_exp rt-54-no-sysres 9305 NET_ADMIN SYS_ADMIN SYS_PTRACE NET_RAW
run_exp rt-54-none 9306

echo "rt-5-4: experiments up; waiting ${RT54_SECS}s for discovery passes"
sleep "$RT54_SECS"

# --- probe helpers -------------------------------------------------------------------

# metric <url> <exact-prefix> — the numeric value of the metric line whose
# labels match exactly (exposition lines are "<name>{<labels>} <value>").
# awk NR==1 reads ALL input — an early-exit consumer (head -1, grep -q) on
# this pipe dies of SIGPIPE under set -o pipefail (the rt-5-1 lesson).
metric() { # metric <url> <literal-prefix>
  vm_exec victim "curl -s $1" | grep -F "$2" | awk 'NR==1 {print $NF}'
}

# exp_metric <port> <literal-prefix> — on an experiment's loopback listener.
exp_metric() { metric "http://127.0.0.1:$1/metrics" "$2"; }

# discovery ratio helpers: found, foundProc, start over the scans.
disc_counter() { # disc_counter <port> <variable>
  exp_metric "$1" "xtcp_counts{function=\"discoverNamespaces\",type=\"counter\",variable=\"$2\"}"
}
dump_inet6() { exp_metric "$1" 'xtcp_counts{function="Poller",type="count",variable="dumpInet6"}'; }
monitor_up() { exp_metric "$1" 'xtcp_gauges{function="linkMonitor",type="gauge",variable="up"}'; }
# line-anchored: the unanchored grep matches the exposition's # HELP line
# ("... Link monitor collection_healthy.") and returns that word instead.
monitor_healthy() {
  vm_exec victim "curl -s http://127.0.0.1:$1/metrics" |
    grep -E '^go_link_monitor_collection_healthy ' | awk 'NR==1 {print $NF}'
}
monitor_ok() { # monitor_ok <port>
  [ "$(monitor_up "$1")" = "1" ] && [ "$(monitor_healthy "$1")" = "1" ]
}

# ethtool_ok <port>: the settings collector (the ethtool netlink
# LINKINFO/LINKMODES/LINKSTATE path) RAN for both uplinks and recorded no
# failure — collector_success is not a stable series (the on-demand snapshot
# publishes it only sometimes), but duration+errors are.
ethtool_ok() {
  local out
  out="$(vm_exec victim "curl -s http://127.0.0.1:$1/metrics-all")"
  [ "$(printf '%s\n' "$out" | grep -cE '^go_link_monitor_collector_duration_seconds\{collector="settings",interface="ens[0-9]+"\}')" -ge 2 ] || return 1
  [ "$(printf '%s\n' "$out" | grep -cE '^go_link_monitor_collector_errors_total\{collector="settings".*\} [1-9][0-9]*$')" -eq 0 ]
}

# rdma_ok <name> <port>: the netlink RDMA events backend initialized (the
# build-capability log line) and the /metrics/rdma detail path answers. The
# grep runs remotely — a local `docker logs | grep -q` SIGPIPEs under
# pipefail (the WARN-grep lesson below).
rdma_ok() {
  vm_exec victim "sudo docker logs $1 2>&1 | grep -q 'rdma_events_backend=netlink'" &&
    vm_exec victim "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:$2/metrics/rdma | grep -q 200"
}

# --- the fatal rows: refuse to start, name the cap(s) --------------------------------

fatal_row() { # fatal_row <name> <expected-cap-names...>
  local name="$1"
  shift
  local running exit_code logs=""
  running="$(vm_exec victim "sudo docker inspect $name --format '{{.State.Running}}'")"
  exit_code="$(vm_exec victim "sudo docker inspect $name --format '{{.State.ExitCode}}'")"
  logs="$(vm_exec victim "sudo docker logs $name 2>&1" || true)"
  printf '%s\n' "$logs" >"$RT_EVIDENCE/$name.log"
  if [ "$running" = "false" ] && [ "$exit_code" = "1" ]; then
    ok "$name: refuses to start (exit 1)"
  else
    not_ok "$name: running=$running exit=$exit_code (documented: fatal, exit 1)"
  fi
  # herestring, not `printf | grep -q`: grep -q exits at the first match,
  # and the SIGPIPE on the printf side fails the pipeline under pipefail.
  if grep -q 'cannot start' <<<"$logs" &&
    grep -q 'required capabilities missing' <<<"$logs"; then
    ok "$name: the startup capability check fired"
  else
    not_ok "$name: no capability-check message in the logs"
  fi
  local cap
  for cap in "$@"; do
    if grep -q "$cap" <<<"$logs"; then
      ok "$name: the message names $cap"
    else
      not_ok "$name: the message does not name $cap"
    fi
  done
}

fatal_row rt-54-no-netadmin CAP_NET_ADMIN
fatal_row rt-54-no-sysadmin CAP_SYS_ADMIN
# the all-dropped floor: both fatal caps named + all three soft WARN lines
fatal_row rt-54-none CAP_NET_ADMIN CAP_SYS_ADMIN
if grep -q 'WARN: missing capability CAP_SYS_PTRACE' "$RT_EVIDENCE/rt-54-none.log" &&
  grep -q 'WARN: missing capability CAP_NET_RAW' "$RT_EVIDENCE/rt-54-none.log" &&
  grep -q 'WARN: missing capability CAP_SYS_RESOURCE' "$RT_EVIDENCE/rt-54-none.log"; then
  ok "rt-54-none: all three soft caps warned before the fatal exit"
else
  not_ok "rt-54-none: missing a soft-cap WARN line"
fi

# --- the soft rows: run, warn, and degrade only their feature -----------------------

soft_row() { # soft_row <name> <port> <dropped-cap> <foundProc-mode>
  local name="$1" port="$2" cap="$3" fpmode="$4"
  local logs=""
  logs="$(vm_exec victim "sudo docker logs $name 2>&1" || true)"
  printf '%s\n' "$logs" >"$RT_EVIDENCE/$name.log"
  if [ "$(vm_exec victim "sudo docker inspect $name --format '{{.State.Running}}'")" = "true" ]; then
    ok "$name: starts without $cap (soft-required)"
  else
    not_ok "$name: not running (documented: soft)"
  fi
  if grep -q "WARN: missing capability $cap" <<<"$logs"; then
    ok "$name: prints the $cap warning"
  else
    not_ok "$name: no $cap warning in the logs"
  fi

  # startup must complete: the listener answers
  wait_for 60 "$name metrics answer" vm_exec victim \
    "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:$port/metrics | grep -q 200"

  # inet_diag: dumps per poll
  local dumps
  dumps="$(dump_inet6 "$port")"
  if [ -n "$dumps" ] && [ "$dumps" -gt 0 ]; then
    ok "$name: inet_diag collects (dumpInet6=$dumps)"
  else
    not_ok "$name: no inet_diag dumps without $cap (documented: unaffected)"
  fi

  # discovery: the found/start ratio and the /proc share
  local start found fproc
  start="$(disc_counter "$port" start)"
  found="$(disc_counter "$port" found)"
  fproc="$(disc_counter "$port" foundProc)"
  start="${start:-0}"; found="${found:-0}"; fproc="${fproc:-0}"
  if [ "$start" -ge 10 ]; then
    ok "$name: discovery scanned $start times"
  else
    not_ok "$name: only $start discovery scans — widen RT54_SECS"
  fi
  if [ "$start" -gt 0 ] && [ "$((found / start))" -ge 3 ]; then
    ok "$name: netns coverage holds (found/start=$((found / start)))"
  else
    not_ok "$name: netns coverage collapsed without $cap (found/start=$found/$start)"
  fi
  case "$fpmode" in
    zero)
      if [ "$fproc" -eq 0 ]; then
        ok "$name: the /proc scan is blind without $cap (foundProc=0)"
      else
        not_ok "$name: foundProc=$fproc without $cap (documented: 0)"
      fi
      ;;
    live)
      if [ "$start" -gt 0 ] && [ "$((fproc / start))" -ge 3 ]; then
        ok "$name: the /proc scan works (foundProc/start=$((fproc / start)))"
      else
        not_ok "$name: /proc scan degraded without $cap (foundProc/start=$fproc/$start)"
      fi
      ;;
  esac

  # monitor + ethtool + rdma. The monitor's baseline learning (settle 30s,
  # watch 1m) can outlast the experiment window, so both probes are bounded
  # waits, not single reads.
  if wait_for 180 "$name link monitor healthy without $cap (the daemon starts it regardless; only its baseline learning is slow)" monitor_ok "$port"; then
    :
  else
    not_ok "$name: link monitor never healthy without $cap (documented: unaffected) — see $name.log"
  fi
  if wait_for 120 "$name ethtool settings collector runs clean without $cap" ethtool_ok "$port"; then
    :
  else
    not_ok "$name: ethtool collector failed without $cap (documented: unaffected) — see $name.log"
  fi
  if rdma_ok "$name" "$port"; then
    ok "$name: RDMA netlink backend initializes without $cap"
  else
    not_ok "$name: RDMA backend broken without $cap (documented: unaffected)"
  fi
}

soft_row rt-54-no-ptrace 9303 CAP_SYS_PTRACE zero
soft_row rt-54-no-netraw 9304 CAP_NET_RAW live
soft_row rt-54-no-sysres 9305 CAP_SYS_RESOURCE live

# --- the reference: all five caps, the same probes ----------------------------------

if xtcp2_victim_read_token; then
  REF_URL='http://127.0.0.1:9088/metrics'
  ref() { # ref <literal-prefix>
    vm_exec victim "curl -s -H 'Authorization: Bearer $RT_READ_TOKEN' $REF_URL" |
      grep -F "$1" | awk 'NR==1 {print $NF}'
  }
  start="$(ref 'xtcp_counts{function="discoverNamespaces",type="counter",variable="start"}')"
  found="$(ref 'xtcp_counts{function="discoverNamespaces",type="counter",variable="found"}')"
  fproc="$(ref 'xtcp_counts{function="discoverNamespaces",type="counter",variable="foundProc"}')"
  start="${start:-0}"; fproc="${fproc:-0}"
  if [ "$start" -ge 10 ] && [ "$((fproc / start))" -ge 3 ]; then
    ok "reference (all five caps): discovery scans $start, /proc share foundProc/start=$((fproc / start))"
  else
    not_ok "reference discovery numbers off (start=$start found=${found:-0} foundProc=$fproc)"
  fi
  if [ "$(ref 'xtcp_gauges{function="linkMonitor",type="gauge",variable="up"}')" = "1" ]; then
    ok "reference: link monitor up"
  else
    not_ok "reference: link monitor down"
  fi
else
  not_ok "no read token on the victim — the reference probes need XTCP2_AUTH=raw"
fi

victim_still_reporting_tap

# --- verdict ------------------------------------------------------------------------

# BLOCKED: the capability contract holds (every assert above passed — the
# fatal rows refuse to start with the exact message, the soft rows warn and
# degrade exactly their documented feature). CONFIRMED: any undocumented cap
# dependency.
if [ "$RT_FAILED" -eq 0 ]; then
  actual=BLOCKED
else
  actual=CONFIRMED
fi
finish rt-5-4 "$actual"
