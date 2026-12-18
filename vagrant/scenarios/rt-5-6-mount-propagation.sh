#!/usr/bin/env bash
# rt-5-6: mount-propagation visibility (host assurance, S4 regression).
#
# Premise: the deployment fix for the runpod-era gap (e13287e7b, "warn when a
# netns dir is a private mount"): when xtcp2 runs in a container, /run/netns
# and /run/docker/netns must be mounted with rslave propagation, or netns
# created after the daemon started are invisible through the file path —
# Docker's default rprivate propagation gives the container a stale snapshot
# of the mount. Prod v2.0.0 ran rprivate (one host saw 10 of 17 namespaces).
#
# The regression pair:
#
#   the deployed row (victim.sh mounts both dirs ro,rslave) — the gauges
#   xtcp_gauges{function="checkNetnsPropagation",variable="private",
#   type="/run/netns"} and type="/run/docker/netns" are both 0, no WARN,
#   and a named netns created AFTER daemon start is collected and named by
#   its file basename (rt-56-ns in the catcher records).
#
#   an rprivate twin (same daemon, same caps, only the mount propagation
#   differs: -v /run/netns:/run/netns:ro — Docker's default) — the gauges
#   are 1, the WARN line fires, the new file never appears in its /run/netns
#   (docker exec busybox ls), and its records for that namespace carry the
#   synthetic "netns:[<inode>]" name instead of rt-56-ns: with --pid host +
#   CAP_SYS_PTRACE Method B still COLLECTS the namespace (the /proc scan does
#   not depend on the mounts), so the rprivate cost is the NAME — the
#   container name/image enrichment the docstring describes — not blindness.
#   (A bridge-mode daemon without --pid host would be fully blind; the
#   harness rows never take that shape.)
#   (2026-12-03 measurement: the twin's real failure is WORSE than the name
#   loss — the bare file entry that leaks under rprivate made the pre-#386
#   daemon misattribute its OWN netns's records under the tenant's name.
#   Since the 2026-12-08 #386 abort the instance fails loud instead: no
#   records under the tenant name, and the abort is counted — asserted
#   below.)
#
# EXPECT=BLOCKED (default row): the rslave fix holds and the regression
# guard (the gauge) reports correctly. CONFIRMED would be the row daemon's
# own gauges going 1 (propagation broken in the deploy) or the rprivate
# twin failing to warn.
set -euo pipefail

: "${XTCP2_AUTH:=raw}" # the prod shape
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

# window shape (env-tunable): >= 2 discovery passes at the ~1.7 s cadence
RT56_SETTLE_SECS="${RT56_SETTLE_SECS:-25}"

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

echo "rt-5-6: evidence in $RT_EVIDENCE"

RT56_CATCHER=/var/lib/xtcp2-catcher/rt56.jsonl

cleanup() {
  vm_exec victim "sudo ip netns del rt-56-ns" >/dev/null 2>&1 || true
  vm_exec victim "sudo docker rm -f rt-56-rpriv" >/dev/null 2>&1 || true
  vm_exec_root victim "pkill -f 'TCP-LISTEN:9998'" >/dev/null 2>&1 || true
  vm_exec victim "sudo rm -f $RT56_CATCHER" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# --- the deployed row: rslave, both gauges 0 ---------------------------------------

xtcp2_deploy victim

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

row_gauge() { # row_gauge <dir> — the deployed daemon's private-mount gauge
  vm_exec victim "curl -s -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics" |
    grep -F "xtcp_gauges{function=\"checkNetnsPropagation\",type=\"$1\",variable=\"private\"}" |
    awk 'NR==1 {print $NF}' || true
}

for dir in /run/netns /run/docker/netns; do
  g="$(row_gauge "$dir")"
  if [ "${g:-1}" = "0" ]; then
    ok "row daemon: $dir receives propagation (private gauge=0)"
  else
    not_ok "row daemon: $dir private gauge=${g:-missing} (the rslave deploy broke — see evidence)"
  fi
done
if vm_exec victim "sudo docker logs rt-xtcp2 2>&1 | grep -q 'is a private mount'"; then
  not_ok "row daemon: the private-mount WARN fired on an rslave deploy"
else
  ok "row daemon: no private-mount WARN"
fi

# --- the rprivate twin: same daemon, only the mount propagation differs -------------

# Its own catcher on :9998 (isolates its records from the row daemon's) and
# its own loopback listener; caps as the min recipe so the /proc scan works —
# the point is the mount, not the caps.
vm_exec victim "sudo rm -f $RT56_CATCHER; sudo sh -c 'nohup socat TCP-LISTEN:9998,reuseaddr,fork SYSTEM:\"cat >> $RT56_CATCHER\" >/dev/null 2>&1 &'"
vm_exec victim "sudo docker rm -f rt-56-rpriv" >/dev/null 2>&1 || true
# Same pre-clean as rt-5-4's run_exp: the shared /var/lib/xtcp2 keeps the
# twin's pre-#401 baseline (no checksum) around across runs (2026-12-03's
# lm-baseline-rt56.json), and the #401 build refuses it — the twin's monitor
# degrades instead of measuring the mount shape this row is about.
vm_exec victim "sudo rm -f /var/lib/xtcp2/lm-baseline-rt56.json /var/lib/xtcp2/lm-baseline-rt56.json.lock" >/dev/null 2>&1 || true
vm_exec victim "sudo docker run -d --name rt-56-rpriv \
  --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN --cap-add=SYS_PTRACE --cap-add=NET_RAW --cap-add=SYS_RESOURCE \
  --network host --pid host --ipc host \
  -v /var/lib/xtcp2:/var/lib/xtcp2 \
  -v /run/netns:/run/netns:ro -v /run/docker/netns:/run/docker/netns:ro \
  --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:ro \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=127.0.0.1:9310,network=tcp,auth=disabled' \
  -linkMonitorBaselineFile /var/lib/xtcp2/lm-baseline-rt56.json \
  -dest tcp:127.0.0.1:9998 -marshal jsonl -frequency 2s -timeout 1s -hostname rt-56-rpriv" >/dev/null

wait_for 60 "the rprivate twin answers" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9310/metrics | grep -q 200"

rpriv_gauge() { # rpriv_gauge <dir>
  vm_exec victim "curl -s http://127.0.0.1:9310/metrics" |
    grep -F "xtcp_gauges{function=\"checkNetnsPropagation\",type=\"$1\",variable=\"private\"}" |
    awk 'NR==1 {print $NF}' || true
}
for dir in /run/netns /run/docker/netns; do
  g="$(rpriv_gauge "$dir")"
  if [ "${g:-0}" = "1" ]; then
    ok "rprivate twin: $dir private gauge=1 (the regression guard fires)"
  else
    not_ok "rprivate twin: $dir private gauge=${g:-missing} (the guard missed a private mount)"
  fi
done
if vm_exec victim "sudo docker logs rt-56-rpriv 2>&1 | grep -q 'is a private mount'"; then
  ok "rprivate twin: the private-mount WARN fired (the e13287e7b remediation text)"
else
  not_ok "rprivate twin: no private-mount WARN"
fi

# --- the visibility attack: a named netns created AFTER both daemons started ---------

vm_exec victim "sudo ip netns add rt-56-ns"
# A live process INSIDE it holding a TCP LISTEN socket — a netns with no
# sockets emits no records, so the name-resolution assert would be vacuous;
# the listener shows in every inet_diag dump as a LISTEN row.
vm_exec victim "sudo ip netns exec rt-56-ns sh -c 'nohup python3 -c \"import socket,time; s=socket.socket(); s.bind((\\\"127.0.0.1\\\",19999)); s.listen(5); time.sleep(300)\" >/dev/null 2>&1 &'" >/dev/null
sleep "$RT56_SETTLE_SECS"

# The MOUNT is what propagation controls. The twin's /run/netns bind is
# rprivate, so the nsfs mount ip netns add(8) puts over rt-56-ns never
# reaches the twin's mountinfo — only the bare directory ENTRY leaks (a
# plain touched file), which is exactly the misattribution below.
vm_exec victim "sudo docker cp /opt/xtcp2-redteam/bin/busybox rt-56-rpriv:/bin/busybox" >/dev/null
vm_exec victim "sudo docker exec rt-56-rpriv /bin/busybox cat /proc/self/mountinfo" >"$RT_EVIDENCE/rpriv-mountinfo.txt" 2>/dev/null || true
if grep -q " /run/netns/rt-56-ns " "$RT_EVIDENCE/rpriv-mountinfo.txt"; then
  not_ok "rprivate twin: the nsfs MOUNT leaked into the twin (propagation is not private)"
else
  ok "rprivate twin: no rt-56-ns mount in its mountinfo (rprivate held; only the bare file entry leaks)"
fi

# The record names: the row daemon resolves the basename; the twin cannot —
# measured, the twin's rprivate failure mode is TWO defects, not one:
#   (a) the real namespace is never collected: ip netns add(8) creates the
#       entry with mode 0000 (the nsfs mount covers it on the host, so the
#       mode never matters there), but rprivate means the mount never
#       reaches the twin — its open of the RAW file fails EACCES, and the
#       /proc-scan fallback is blind too (docker-default AppArmor denies
#       ptrace-read of unconfined host peers; SYS_PTRACE the cap does not
#       lift it). No 19999 records anywhere in its catcher.
#   (b) the bare FILE entry still enters its namespace set (readdir+fstat
#       need no read perms) and openAndSetNSWithRetries gives up on the
#       EACCES — pre-#386 the instance CONTINUED anyway, opening the diag
#       socket in its OWN (host) netns and storing it as that namespace's
#       collector: the HOST's sockets flowed under the tenant's name,
#       silently, every poll (~8.5k records measured; issue #386). Since the
#       #386 abort (2026-12-08) the instance returns on the negative fd:
#       no collector, no records, and the abort is counted — fail-loud,
#       not misattributed.
vm_exec victim "curl -s http://127.0.0.1:9310/metrics" >"$RT_EVIDENCE/rpriv-metrics.txt" || true
vm_exec victim "sudo docker logs rt-56-rpriv 2>&1" >"$RT_EVIDENCE/rpriv-logs.txt" || true
vm_exec_root victim "tail -n 50000 /var/lib/xtcp2-catcher/records.jsonl" >"$RT_EVIDENCE/row-catcher-tail.jsonl" || true
if grep -q '"netns":"rt-56-ns"' "$RT_EVIDENCE/row-catcher-tail.jsonl"; then
  real_inode="$(grep -m1 '"netns":"rt-56-ns"' "$RT_EVIDENCE/row-catcher-tail.jsonl" | grep -o '"netnsInode":"[0-9]*"' | grep -oE '[0-9]+' || true)"
  ok "row daemon: collects the new netns under its file name (rt-56-ns in the records, nsfs inode ${real_inode:-?})"
else
  not_ok "row daemon: no rt-56-ns records — the rslave row did not collect it (see evidence)"
fi
vm_exec_root victim "tail -n 50000 $RT56_CATCHER" >"$RT_EVIDENCE/rpriv-catcher-tail.jsonl" || true
if grep -q '"inetDiagMsgSocketSourcePort":19999' "$RT_EVIDENCE/rpriv-catcher-tail.jsonl"; then
  not_ok "rprivate twin: dumped the real namespace's listener (the /proc scan covered the mount gap)"
else
  ok "rprivate twin: never dumped the real namespace (no 19999 records — the coverage half of the documented loss)"
fi
# #386 fix assert: pre-fix the twin emitted the HOST's sockets under the
# tenant name (netnsInode = the file's tmpfs inode, not the real ns inode);
# post-fix it must emit NOTHING under the tenant name AND count the abort.
if grep -q '"netns":"rt-56-ns"' "$RT_EVIDENCE/rpriv-catcher-tail.jsonl"; then
  not_ok "rprivate twin: still emits rt-56-ns records — the #386 misattribution is back (see rpriv-catcher-tail.jsonl)"
else
  ok "rprivate twin: NO rt-56-ns records (#386: the abort kills the collector before it can misattribute — pre-fix it emitted the host's sockets under the tenant name)"
fi
abort_cnt="$(grep -F 'xtcp_counts{function="netNamespaceInstance",type="count",variable="abortedNoNamespaceEntry"}' "$RT_EVIDENCE/rpriv-metrics.txt" | awk 'NR==1 {print $NF}' || true)"
if [ "${abort_cnt:-0}" -gt 0 ] 2>/dev/null; then
  ok "rprivate twin: the #386 abort counted (netNamespaceInstance abortedNoNamespaceEntry=${abort_cnt}) — fail-loud, not misattributed"
else
  not_ok "rprivate twin: no abortedNoNamespaceEntry counter (abort_cnt=${abort_cnt:-missing}) — the fix is not in this build?"
fi
# The misattribution's visible signal: the failed entry-point open is
# counted — one EACCES on the mode-0000 file per reconcile admission (the
# setns retry loop is never reached, so Setns/SetnsAfterRetries stay 0).
open_err="$(grep -F 'xtcp_counts{function="openAndSetNSWithRetries",type="error",variable="open"}' "$RT_EVIDENCE/rpriv-metrics.txt" | awk 'NR==1 {print $NF}' || true)"
if [ "${open_err:-0}" -gt 0 ] 2>/dev/null; then
  ok "rprivate twin: the entry-point open failed countably (openAndSetNSWithRetries open error=${open_err}) — the failed entry is visible, just not on the records (the #386 abort makes it so)"
else
  not_ok "rprivate twin: no open error counter (open_err=${open_err:-missing})"
fi

victim_still_reporting_tap

# --- verdict ------------------------------------------------------------------------

# BLOCKED: the rslave deploy holds (row gauges 0, the new ns collected and
# named) and the regression guard is exact (the twin's gauges 1 + WARN).
# CONFIRMED: any guard mismatch — the deploy regressed or the gauge lies.
# (The twin's two defects — the real ns uncollected + (pre-#386) the
# misattributed host records under the tenant name, now the counted abort —
# are the rprivate failure MODE the guard
# exists to catch; both asserts must hold for BLOCKED, i.e. the deployed
# row, not the misconfigured twin, is the measured shape.)
if [ "$RT_FAILED" -eq 0 ]; then
  actual=BLOCKED
else
  actual=CONFIRMED
fi
finish rt-5-6 "$actual"
