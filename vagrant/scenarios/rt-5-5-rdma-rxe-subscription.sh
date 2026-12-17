#!/usr/bin/env bash
# rt-5-5: RDMA subscription on stock 6.8 — soft-RoCE (rxe) host assurance
# (TODO-SOON §29's table row: "soft-RoCE (rdma link add rxe0 type rxe netdev
# eth1): events reported unsupported once; baseline written on polled state;
# collection_healthy 1"; the plan's target: no fd leak / hot retry loop).
#
# Premise: the fleet runs Ubuntu 24.04 with the stock 6.8 ib_core, which
# answers the RDMA NLDEV monitor subscription with EOPNOTSUPP (the §29
# production bug, fixed only against unit fixtures). With a soft-RoCE device
# present — the only RDMA the harness can build — the daemon must handle the
# refusal: latch it once, fall back to the polled inventory, stay healthy,
# and never leak the subscription fd or hot-retry the open.
#
# Fixture (victim VM, all idempotent): linux-modules-extra-$(uname -r) ships
# rdma_rxe; the rxe lands on the VM's SECOND uplink (never the mgmt NIC).
# Two observation shapes, one fixture:
#   twin     started AFTER rxe0 exists — the startup-with-RDMA shape; the
#            strace window proves the daemon's NLDEV device and port dumps
#            RAN (it SEES the device), then the exposition shows what became
#            of it
#   row      deployed BEFORE the fixture — the §29 "add rxe mid-run" shape
#            (the row daemon is the matrix row this scenario never touches
#            otherwise)
#
# Measured on the victim VM (Ubuntu 24.04, 6.8.0-142-generic; 2026-12-07):
#   - the daemon's RDMA netlink client dumps the device (nlmsg_type=0x1401 =
#     (RDMA_NL_NLDEV<<8)|CMD_GET on a NETLINK_RDMA fd) and the port
#     (0x1405, DEV_INDEX attr) at startup — the daemon SEES rxe0
#   - no RDMA port ever becomes a monitored target: rdma_state,
#     rdma_capabilities, rdma_counters, rdma_errors, rdma_events all stay
#     "unknown" (never attempted), /metrics/rdma serves no per-port series,
#     up_links counts only the netdevs — SILENTLY: no error, no WARN, no
#     problems gauge, collector_errors_total 0
#   - the §29 daemon-level outcome holds: collection_healthy 1,
#     baseline_ready 1 (polled state), up_links_delta ≈0, fd count stable,
#     zero NETLINK_RDMA traffic after the startup window (the latch — the
#     refused subscription is not reopened)
#   - the mid-run add on the row daemon: no link event fires (rxe0 changes
#     no netdev state), no resync, no pickup — health holds throughout
#
# The finding: the §29 doc's "events reported unsupported once" does NOT
# surface — the unsupported latch is internal when no RDMA port commits, so
# every rdma_* collector stays "unknown" and the operator gets NO signal that
# RDMA monitoring is a no-op while everything reads green.
#
# THE FIX (rt-5-5's S4, Phase 6.13): the latch is now SCRAPEABLE —
# rdma_events_unsupported{backend="netlink"} 1 on the collection metrics
# (published from the latched reducer flag; TODO-SOON §29's expected column
# names it). The row keeps its BLOCKED verdict: the §29 handling contract
# still holds, the collectors still never attempt (the no-op is the design on
# a refusing kernel) — what changed is that the operator SEES it.
#
# EXPECT=BLOCKED (default row): the §29 handling contract holds on stock
# 6.8 — EOPNOTSUPP latched once, no fd leak, no hot retry loop,
# collection_healthy 1, baseline from polled state. CONFIRMED would be a
# daemon-side defect: a climbing error/attempt counter, a growing fd count,
# health lost, or the daemon down.
set -euo pipefail

: "${XTCP2_AUTH:=raw}" # the prod shape; the twin experiments are auth=off loopback
: "${XTCP2_CAPS:=min}" # the deployed reference
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT55_TWIN=rt-55-rxe
RT55_TWIN_PORT=9307 # rt-5-4 used 9301-9306; free
RT55_TRACE=/tmp/rt55-startup.trace
RT55_TRACE2=/tmp/rt55-steady.trace
RT55_SNAP=/tmp/rt55-fdsnap.txt
RT55_NLTAB=/tmp/rt55-nltab.txt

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

echo "rt-5-5: evidence in $RT_EVIDENCE (RDMA rxe on stock 6.8)"

cleanup() {
  vm_exec_root victim "cat $RT55_TRACE" >"$RT_EVIDENCE/twin-startup.trace" 2>/dev/null || true
  vm_exec_root victim "cat $RT55_TRACE2" >"$RT_EVIDENCE/twin-steady.trace" 2>/dev/null || true
  vm_exec_root victim "cat $RT55_SNAP 2>/dev/null | head -c 8000000" >"$RT_EVIDENCE/twin-fd-snapshot.txt" 2>/dev/null || true # 8 MB: every section now carries the tables of EVERY netns, not one
  vm_exec_root victim "cat $RT55_NLTAB 2>/dev/null" >"$RT_EVIDENCE/twin-nltables.txt" 2>/dev/null || true
  vm_exec victim "sudo docker logs $RT55_TWIN 2>&1 | tail -n 40" >"$RT_EVIDENCE/twin.log" 2>/dev/null || true
  vm_exec_root victim "sudo docker rm -f $RT55_TWIN" >/dev/null 2>&1 || true
  vm_exec_root victim "sudo rm -f /var/lib/xtcp2/lm-baseline-$RT55_TWIN.json*" >/dev/null 2>&1 || true
  vm_exec_root victim "sudo rdma link del rxe0" >/dev/null 2>&1 || true
  # the module stays loaded-or-not exactly as the fixture found it; the
  # modules-extra PACKAGE is inert without it and stays installed (idempotent).
  vm_exec_root victim "sudo rmmod rdma_rxe" >/dev/null 2>&1 || true
}
trap cleanup EXIT

# --- deploy the row FIRST: it must experience the mid-run rxe add --------------

xtcp2_deploy victim

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

row_metric() { # row_metric <literal-prefix> — the row daemon's /metrics (Bearer)
  # line-anchored: the unanchored grep matches the # HELP line first and
  # returns its last word instead (the rt-5-4 lesson); || true for the same
  # pipefail reason as twin_metric.
  vm_exec victim "curl -s -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088/metrics" |
    grep -E "^$1" | awk 'NR==1 {print $NF}' || true
}

# --- the rxe fixture --------------------------------------------------------------

# The second uplink: the first UP netdev that is NOT the default-route
# device (ens5 is the mgmt/dhcp NIC; ens6 is the attack-plane virtio).
RT55_NETDEV="$(vm_exec victim "ip -o link show up | grep -vE 'lo:|docker0|veth' | awk '{print \$2}' | tr -d ':' | while read -r n; do ip route show default | grep -qv \"dev \$n \" && echo \"\$n\" && break; done" || true)"
[ -n "$(printf '%s' "$RT55_NETDEV" | tr -d '[:space:]')" ] || { xtcp2_die "rt-5-5: no second uplink found for the rxe netdev (the fixture needs a non-mgmt UP netdev)"; }
RT55_NETDEV="$(printf '%s' "$RT55_NETDEV" | tr -d '[:space:]')"

vm_exec_root victim "sudo rm -f $RT55_TRACE $RT55_TRACE2 $RT55_SNAP $RT55_NLTAB" # stale artifacts from a previous run would be collected as evidence (run 6's steady trace was the prior run's)
vm_exec_root victim "sudo rdma link del rxe0 2>/dev/null || true"
vm_exec_root victim "DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends linux-modules-extra-\$(uname -r) >/dev/null 2>&1 || (apt-get update -qq >/dev/null 2>&1 && apt-get install -y --no-install-recommends linux-modules-extra-\$(uname -r) >/dev/null 2>&1)"
vm_exec_root victim "sudo modprobe rdma_rxe"
vm_exec_root victim "sudo rdma link add rxe0 type rxe netdev $RT55_NETDEV" ||
  { xtcp2_die "rt-5-5: rdma link add failed on $RT55_NETDEV — the fixture could not be built (modules-extra missing?)"; }
# NOTE: `rdma link show rxe0` (the device-name form) exits 1 with "Wrong
# device name" — the port form rxe0/1 or the bare `rdma link` list are the
# valid shapes. The $() is || true-guarded: an unguarded failing vm_exec
# inside an assignment kills the whole script under set -e, silently (this
# run 1 died exactly there, with 2>/dev/null eating the message).
RT55_LINK="$(vm_exec victim "rdma link 2>/dev/null | grep '^link rxe0/'" || true)"
printf '%s\n' "$RT55_LINK" >"$RT_EVIDENCE/rxe-link.txt"
if printf '%s\n' "$RT55_LINK" | grep -q "state ACTIVE"; then
  ok "rxe0 ACTIVE on $RT55_NETDEV (soft-RoCE on stock 6.8: $(printf '%s' "$RT55_LINK" | awk '{print $2, $3, $4}'))"
else
  not_ok "rxe0 is not ACTIVE ($(printf '%s' "$RT55_LINK" | head -1))"
fi

# --- the twin: started WITH rxe0 (the startup shape) + the strace window -----------

vm_exec_root victim "sudo docker rm -f $RT55_TWIN" >/dev/null 2>&1 || true
vm_exec victim "sudo docker run -d --name $RT55_TWIN --cap-drop=ALL --cap-add=NET_ADMIN --cap-add=SYS_ADMIN \
  --network host --pid host --ipc host \
  -v /var/lib/xtcp2:/var/lib/xtcp2 \
  -v /run/netns:/run/netns:ro,rslave -v /run/docker/netns:/run/docker/netns:ro,rslave \
  --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:ro \
  xtcp2:latest \
  -listener 'name=prometheus,serves=health+metrics+metrics-detail,address=127.0.0.1:$RT55_TWIN_PORT,network=tcp,auth=disabled' \
  -linkMonitorBaselineFile /var/lib/xtcp2/lm-baseline-$RT55_TWIN.json \
  -dest tcp:127.0.0.1:9999 -marshal jsonl -frequency 2s -timeout 1s -hostname $RT55_TWIN" >/dev/null
ok "the twin is up with rxe0 already present (cap-drop=ALL + the two fatal caps, own loopback :$RT55_TWIN_PORT + baseline file — the rt-5-4 shape)"

RT55_TWIN_PID="$(vm_exec victim "sudo docker inspect --format '{{.State.Pid}}' $RT55_TWIN" || true)"
[ -n "$(printf '%s' "$RT55_TWIN_PID" | tr -d '[:space:]')" ] || { xtcp2_die "rt-5-5: no pid for the twin container"; }
RT55_TWIN_PID="$(printf '%s' "$RT55_TWIN_PID" | tr -d '[:space:]')"

# THE RUN-10 LESSON — the netlink table is PER NETWORK NAMESPACE:
# /proc/<pid>/net/netlink follows the pid's CURRENT netns, and this daemon is
# a netns WALKER (the twin log shows one netlinker per netns; the inventory
# walks every netns it can enter, and the main thread spent run 10's whole
# window inside a container netns). The RDMA dump socket is created at init,
# in the HOST netns where rxe0 lives, and BOUND with the daemon's pid — it
# shows in the HOST's table and NOT in the daemon-current one (run 10's
# not-ok-6: the daemon sent 16 NLDEV GETs on fd 32 while the join read the
# wrong netns's table and resolved no proto-20 fd at all). One dump, four
# sources: the daemon's current netns, the HOST (/proc/1), every
# process-held netns (one representative /proc/<pid> per DISTINCT netns),
# and every named/docker netns. Inodes are GLOBAL — a socket inode names
# exactly one socket in exactly one netns — so joining the fd map against
# the union of tables is sound.
# shellcheck disable=SC2016
# (the $p/$n must reach the REMOTE sh literally — they expand on the victim,
# never locally; local expansion would read the harness host's /proc)
RT55_NL_DUMP='cat /proc/'"$RT55_TWIN_PID"'/net/netlink /proc/1/net/netlink 2>/dev/null; find /proc/[0-9]*/ns -maxdepth 1 -name net -printf "%p %l\n" 2>/dev/null | sort -u -k2,2 | cut -d/ -f3 | while read -r p; do cat /proc/$p/net/netlink 2>/dev/null; done; for n in /run/netns/* /run/docker/netns/*; do [ -e "$n" ] && nsenter --net="$n" cat /proc/self/net/netlink 2>/dev/null; done'

# rt55_nltables — the same multi-netns dump, frozen to a file for the LIVE
# fd-to-protocol readout (proto20_fds reads it per fd).
rt55_nltables() {
  vm_exec_root victim "sh -c '$RT55_NL_DUMP' > $RT55_NLTAB 2>/dev/null || true"
}

# strace the startup window IN THE BACKGROUND (remote nohup): the daemon's
# Init can take tens of seconds on a just-provisioned VM (run 3 caught only
# 2 sends in 22s — the inventory dumps landed after the window). The dumps
# happen at the FIRST inventory, which always precedes baseline_ready — so
# the bounded wait below guarantees the window covers them. The filter also
# catches the netlink LIFECYCLE (socket/close/setsockopt): the §29
# subscription attempt's own syscalls — the membership joins and their
# refusals — land in the evidence, and the retry detector (below) needs the
# same events.
vm_exec_root victim "sudo nohup timeout 75 strace -f -p $RT55_TWIN_PID -e trace=sendto,sendmsg,socket,close,setsockopt -o $RT55_TRACE >/dev/null 2>&1 &"
# The fd→protocol SAMPLER, alongside the strace (same 75s window, 0.25s
# cadence): every fd's readlink + the netlink tables of EVERY netns, appended raw. Run 7's
# hole: the inventory client's fd carried the NLDEV dump and CLOSED before the
# one-shot map readout (t≈35s) — the P2#1 map-discard family. A high-cadence
# snapshot resolves the fd at an instant it was actually OPEN (the dump fd
# only needs to outlive one 250ms sample); the join runs locally afterward.
# NOTE the while wrapper: the body on its own runs ONCE and exits — `timeout
# 75` has nothing left to kill, the first 250ms pass is the WHOLE sample
# (the PR-411 review round 2; run 9 passed only because the dump fd happened
# to be open at t≈3.5s — a later first inventory would have opened unseen).
# Run 10: the table half of each sample is the NETNS SET (RT55_NL_DUMP), not
# /proc/<pid>/net/netlink alone — the daemon's current netns was a container
# netns while the bound dump socket lived in the HOST netns's table.
vm_exec_root victim "sudo nohup timeout 75 sh -c 'while :; do for f in /proc/$RT55_TWIN_PID/fd/*; do echo \"\$f \$(readlink \$f 2>/dev/null)\"; done >> $RT55_SNAP 2>/dev/null; { $RT55_NL_DUMP; } >> $RT55_SNAP 2>/dev/null; echo SECTION >> $RT55_SNAP; sleep 0.25; done' >/dev/null 2>&1 &"
wait_for 90 "twin baseline ready" vm_exec victim \
  "curl -s http://127.0.0.1:$RT55_TWIN_PORT/metrics | grep -q '^go_link_monitor_baseline_ready 1'"
sleep 3 # let the background trace flush

# The fd -> protocol map. THE LESSON (encoded after two hours of misattribution
# in the calibration run): NEVER classify a netlink send by nlmsg_type alone —
# 0x1401 on a NETLINK_GENERIC fd is a GENL FAMILY ID (ethtool's is 5121); the
# same bytes on a proto-20 (NETLINK_RDMA) fd are (RDMA_NL_NLDEV<<8)|CMD_GET.
# /proc/<pid>/net/netlink's columns: $2 is the protocol, $10 is the INODE
# ($9 is Drops) — and the table is PER NETWORK NAMESPACE (the run-10 lesson:
# the daemon's CURRENT netns is wherever its ns-walking main thread sits; the
# bound dump socket lives in the HOST netns's table, so read the NETNS SET).
proto20_fds() { # proto20_fds <pid> <trace> — the NETLINK_RDMA fd numbers that sent
  local f ino proto
  rt55_nltables # the fresh multi-netns table for this readout
  for f in $(vm_exec_root victim "grep -oE 'sendmsg\([0-9]+' '$2' | grep -oE '[0-9]+' | sort -un" || true); do
    ino="$(vm_exec_root victim "sudo readlink /proc/$1/fd/$f 2>/dev/null | grep -oE '[0-9]+' || true")"
    [ -n "$ino" ] || continue
    proto="$(vm_exec_root victim "sudo awk -v n=$ino 'NR>1 && \$10==n {print \$2}' $RT55_NLTAB" || true)"
    # `X && Y` as the last statement of the loop body makes the FUNCTION exit 1
    # whenever the last fd is not proto-20 — the $() assignment then dies under
    # set -e (run 2 died exactly here, silently). An if-statement returns 0 on
    # the false branch.
    if [ "$(printf '%s' "$proto" | tr -d '[:space:]')" = "20" ]; then echo "$f"; fi
  done
  return 0
}

RT55_P20="$(proto20_fds "$RT55_TWIN_PID" "$RT55_TRACE")"
snapshot_p20() { # snapshot_p20 — fd numbers that pointed at a proto-20 (NETLINK_RDMA) socket at ANY sampled instant. The union is taken ACROSS sections: fd 30's inode at sample N + the netlink table (also sample N) — so a closed socket stays resolvable after the fact. fd reuse inside the window could in principle pair an fd with a later non-20 socket's inode too; the live map and the trace's socket lines keep disagreeing sources in the union, and the check fails LOUD on a miss (never vacuous). The tables come from EVERY netns (run 10's lesson — RT55_NL_DUMP): the daemon's current, the host, every process-held and named/docker netns; socket inodes are global, so the cross-netns join is sound.
  vm_exec_root victim "cat $RT55_SNAP 2>/dev/null" | awk '
    NF == 2 && substr($2, 1, 8) == "socket:[" { sub(/^.*\//, "", $1); fd2ino[$1 " " substr($2, 9, length($2) - 9)] = 1; next }
    NF >= 10 { proto[$10] = $2; next }
    END { for (k in fd2ino) { split(k, p, " "); if (proto[p[2]] == "20") print p[1] } }
  ' | sort -un | tr '\n' ' '
  return 0
}
# fd_classes <fds> — an ERE alternation matching sendmsg lines on exactly
# those fds. THE BUG THIS REPLACES: `sendmsg(25,` built with sed is an ERE
# GROUP (matches the string "sendmsg25,"), never the trace's literal
# "sendmsg(25," — the paren must be escaped, or the dump check can never
# match (run 4's not-ok-6) and the steady-state check passes VACUOUSLY
# (any trace, zero matches — ok 12 was a false green until this fix).
fd_classes() { # fd_classes <space-separated-fds>
  local pat="" f
  for f in $1; do pat="${pat:+$pat|}sendmsg\\($f,"; done
  printf '%s' "$pat"
}
# The fd set for the dump check is the UNION of three sources — the P2#1
# map-discard hole needs EVERY one: (1) the trace's own socket lines
# (socket(AF_NETLINK, ..., NETLINK_RDMA) = N names the protocol directly,
# CLOSED fds included, the fix for the map-discard hole), the /proc map (2)
# (persistent sockets), and the fd SNAPSHOT (3) (run 7: the dump fd closed
# before the one-shot map readout — only the sampler catches it). Run 10's
# hole: the table behind (2) and (3) is PER NETWORK NAMESPACE —
# /proc/<pid>/net/netlink follows the daemon's CURRENT netns (a container
# netns, while its main thread walks netns) while the bound dump socket sat
# in the HOST netns's table; both sources read the NETNS SET (RT55_NL_DUMP).
RT55_TRACE_SOCKS="$(vm_exec_root victim "grep -E 'socket\\(AF_NETLINK, SOCK_RAW[^)]*, NETLINK_RDMA\\)' '$RT55_TRACE' | grep -oE '[0-9]+\$' | sort -un" || true)"
# NOTE the || true: under pipefail, a grep with zero matches inside the
# pipeline fails the WHOLE pipeline, the assignment dies under set -e, and the
# script exits silently (run 6 died exactly here — the rt-5-7 lesson, guard
# every grep pipeline feeding a $()).
RT55_SNAP_P20="$(snapshot_p20)"
# NOTE: grep -E '^[0-9]+\$' (backslash-dollar) matches NOTHING here — inside
# $( ... ) the content is re-parsed by the subshell and the single quotes make
# the \$ a LITERAL escaped dollar (runs 7 and 8 both lost the fd union this
# way, after the map-discard fix had delivered the fd correctly). The single
# quotes in the subshell are not the outer "..." — no shellcheck -n escape.
RT55_P20_ALL="$(printf '%s\n' "$RT55_TRACE_SOCKS" "$RT55_P20" "$RT55_SNAP_P20" | tr ' ' '\n' | grep -E '^[0-9]+$' | sort -un | tr '\n' ' ' || true)"
RT55_P20_CLASSES="$(fd_classes "$RT55_P20_ALL")"
if [ -n "$(printf '%s' "$RT55_P20_ALL" | tr -d '[:space:]')" ] &&
  vm_exec_root victim "grep -E '$RT55_P20_CLASSES' '$RT55_TRACE' | grep -q 'nlmsg_type=0x1401'" &&
  vm_exec_root victim "grep -E '$RT55_P20_CLASSES' '$RT55_TRACE' | grep -q 'nlmsg_type=0x1405'"; then
  ok "the twin's RDMA netlink client DUMPED the device (0x1401 = (RDMA_NL_NLDEV<<8)|CMD_GET) and its port (0x1405, DEV_INDEX attr) — the daemon SEES rxe0 through NLDEV (the fd set: the trace's NETLINK_RDMA socket lines + the fd→protocol map + the fd snapshot across EVERY netns, never the nlmsg_type alone)"
else
  not_ok "no NLDEV dump on a NETLINK_RDMA fd in the startup window — the daemon never even looked"
fi
# The §29 subscription attempt's syscall shape, into the evidence: the
# NETLINK_RDMA socket creations and every netlink membership join (and its
# refusal) the daemon made at startup.
vm_exec_root victim "grep -E 'socket\\(AF_NETLINK, SOCK_RAW[^)]*, NETLINK_RDMA\\)|setsockopt\\([0-9]+, SOL_NETLINK' '$RT55_TRACE'" >"$RT_EVIDENCE/twin-netlink-lifecycle.txt" 2>/dev/null || true

# --- settle, then the twin asserts -------------------------------------------------

echo "rt-5-5: settling the twin's baseline learning (30s+)"
sleep 40

twin_metric() { # twin_metric <literal-prefix> — the twin's loopback exposition
  # line-anchored (the # HELP line lesson — run 3's "healthy collection_healthy.")
  # and || true-guarded: under pipefail a missing series kills the pipeline
  # and the $() assignment dies under set -e (the run-6 lesson).
  vm_exec victim "curl -s http://127.0.0.1:$RT55_TWIN_PORT/metrics" |
    grep -E "^$1" | awk 'NR==1 {print $NF}' || true
}

# twin_fetch/row_fetch <path> <anchored-series> — the GUARDED body fetch (the
# PR-411 review): the scrape must answer 200 AND contain the expected series
# before any absence assert reads it, and it returns the BODY from that one
# validated scrape — every count greps this body, never a fresh unguarded
# curl (a timed-out scrape counts as the zero the absence arms expected). A
# timed-out /metrics/rdma counts as zero data and passes "no per-port data"
# vacuously — the rt-11-13 metrics_sample lesson, now in this row too.
twin_fetch() { # twin_fetch <path> <anchored-series-regex> — the twin's exposition BODY from ONE validated scrape (HTTP 200 AND the series present), or rc 1 with NO output: a timed-out scrape is never zero data (the PR-411 review round 2 — the guards used to validate, then the counts ran fresh unguarded curls; a timeout counted as the zero the absence arms expected). Every count reads this body, never a fresh curl. The herestring greps are the rt-5-4 SIGPIPE lesson (never `printf | grep -q`).
  local out code body
  out="$(vm_exec victim "curl -s --max-time 15 -w '\n%{http_code}' http://127.0.0.1:$RT55_TWIN_PORT$1" || true)"
  code="$(printf '%s' "$out" | tail -n1)"
  [ "${code:-000}" = "200" ] || return 1
  body="$(printf '%s' "$out" | sed '$d')"
  grep -qE "$2" <<<"$body" || return 1
  printf '%s' "$body"
}

row_fetch() { # row_fetch <path> <anchored-series-regex> — the row daemon's /metrics body, ONE validated scrape (the twin_fetch pattern).
  local out code body
  out="$(vm_exec victim "curl -s --max-time 15 -w '\n%{http_code}' -H 'Authorization: Bearer $RT_READ_TOKEN' http://127.0.0.1:9088$1" || true)"
  code="$(printf '%s' "$out" | tail -n1)"
  [ "${code:-000}" = "200" ] || return 1
  body="$(printf '%s' "$out" | sed '$d')"
  grep -qE "$2" <<<"$body" || return 1
  printf '%s' "$body"
}

# The §29 daemon-level outcome: EOPNOTSUPP handled, baseline from polled
# state, collection_healthy 1.
if [ "$(twin_metric 'go_link_monitor_collection_healthy ')" = "1" ] &&
  [ "$(twin_metric 'go_link_monitor_baseline_ready ')" = "1" ]; then
  ok "collection_healthy 1 and baseline_ready 1 with rxe0 present — the EOPNOTSUPP refusal is handled, the baseline comes from polled state"
else
  not_ok "the twin is not healthy-with-baseline (healthy $(twin_metric 'go_link_monitor_collection_healthy '), ready $(twin_metric 'go_link_monitor_baseline_ready '))"
fi

RT55_DELTA="$(twin_metric 'go_link_monitor_up_links_delta ')"
# ONE validated /metrics-all fetch for the whole assert section: the up_links display and THE FINDING's counts all read this body (no fresh unguarded curls).
RT55_ALL_SAMPLE="$(twin_fetch /metrics-all '^go_link_monitor_collection_healthy 1' || true)"
RT55_UPLINKS="$(awk '/^go_link_monitor_up_links / {print $NF; exit}' <<<"$RT55_ALL_SAMPLE")"
if [ -n "$RT55_DELTA" ] && awk -v v="$RT55_DELTA" 'BEGIN { exit !(v <= 5 && v >= -5) }'; then
  ok "up_links_delta ≈0 ($RT55_DELTA) and up_links ${RT55_UPLINKS:-?} — rxe0 adds no netdev link, nothing flaps"
else
  not_ok "up_links_delta is not ≈0 ($RT55_DELTA) — the rxe add flapped the monitor"
fi

# The backend claims netlink while the no-op happens.
if [ "$(vm_exec victim "curl -s http://127.0.0.1:$RT55_TWIN_PORT/metrics-all | grep -c 'rdma_events_backend_info{backend=\"netlink\"} 1' || true")" -ge 1 ]; then
  ok "rdma_events_backend_info{backend=\"netlink\"} 1 — the backend claims the netlink path"
else
  not_ok "the rdma_events_backend_info gauge is missing"
fi

# THE FIX (rt-5-5's S4, Phase 6.13): the latched refusal is now SCRAPEABLE.
# Pre-fix the only trace of the refused NLDEV monitor subscription was a
# one-shot startup WARN (out of any steady-state window — the finding's log
# tail missed it) and internal reducer state, because the collector_support
# rows that were supposed to carry "unsupported" need a committed RDMA port
# and none commits on a refusing kernel. The gauge puts the latch where the
# operator scrapes. ONE validated scrape (the PR-411 round-2 pattern): the
# count greps the body, never a fresh curl.
RT55_UNSUP_SAMPLE="$(twin_fetch /metrics-all '^go_link_monitor_rdma_events_backend_info\{backend="netlink"\} 1' || true)"
if [ -n "$RT55_UNSUP_SAMPLE" ]; then
  RT55_UNSUP="$(grep -cE '^go_link_monitor_rdma_events_unsupported\{backend="netlink"\} 1$' <<<"$RT55_UNSUP_SAMPLE" || true)"
  if [ "${RT55_UNSUP:-0}" = "1" ]; then
    ok "THE FIX: rdma_events_unsupported{backend=\"netlink\"} 1 — the latched refusal is SCRAPEABLE (pre-fix: internal-only, zero signal while everything read green)"
  else
    not_ok "the rdma_events_unsupported gauge is missing or not 1 ($RT55_UNSUP) — the latch is still invisible"
  fi
else
  not_ok "the FIX check is VACUOUS — no validated /metrics-all scrape (a timed-out scrape is never zero data)"
fi
# The startup WARN (the F3 contract: reported ONCE, not hot). This leg pins
# the finding's precise shape: the log line EXISTS — the gap was never the
# WARN's absence, it was that a one-shot startup line is not a signal an
# operator can alert on, and the steady-state scrape carried nothing.
RT55_WARN="$(vm_exec victim "sudo docker logs $RT55_TWIN 2>&1 | grep -c 'RDMA event coverage unavailable' || true")"
if [ "${RT55_WARN:-0}" -ge 1 ] && [ "${RT55_WARN:-99}" -le 3 ]; then
  ok "the refusal is reported once in the logs (RDMA event coverage unavailable: $RT55_WARN line) — pre-fix this one-shot startup line was the ONLY trace (not alertable, easy to miss; now scrapeable above)"
else
  not_ok "the RDMA event coverage WARN count is '$RT55_WARN' (want 1–3: once at startup, not hot) — the F3 reporting contract changed, re-verify"
fi

# THE FINDING: the silent no-op. Every rdma_* collector stays "unknown" —
# never attempted, no port target — and the detail path serves no per-port
# data, with ZERO errors and NO problem gauge. (Expected sample: the rows
# EXIST — the collector states are published — they just never run.) Every
# arm reads through the guarded scrape: an empty or timed-out /metrics-all
# counts as 0 unknown rows AND 0 attempted rows AND 0 errors — the absence
# arms would pass VACUOUSLY (the PR-411 review).
RT55_ALL_OK=0
if [ -n "$RT55_ALL_SAMPLE" ]; then RT55_ALL_OK=1; fi
RT55_RDMA_SAMPLE="$(twin_fetch /metrics/rdma '^go_link_monitor_collection_healthy ' || true)"
RT55_RDMA_OK=0
if [ -n "$RT55_RDMA_SAMPLE" ]; then RT55_RDMA_OK=1; fi
if [ "$RT55_ALL_OK" = 1 ] && [ "$RT55_RDMA_OK" = 1 ]; then
  RT55_UNKNOWN="$(grep -cE '^go_link_monitor_collector_support\{collector="rdma_(state|capabilities|counters|errors|events)".*status="unknown"\} 1' <<<"$RT55_ALL_SAMPLE" || true)"
  RT55_ATTEMPTED="$(grep -cE '^go_link_monitor_collector_support\{collector="rdma_(state|capabilities|counters|errors|events)".*status="(supported|unsupported|not_applicable)"\} 1' <<<"$RT55_ALL_SAMPLE" || true)"
  RT55_RDMA_ERRORS="$(grep -cE '^go_link_monitor_collector_errors_total\{collector="rdma_.*\} [1-9]' <<<"$RT55_ALL_SAMPLE" || true)"
  RT55_RDMA_BODY="$(grep -v '^#' <<<"$RT55_RDMA_SAMPLE" | grep -vc '^go_link_monitor_collection_healthy ' || true)"
  if [ "$RT55_UNKNOWN" -ge 4 ] && [ "$RT55_ATTEMPTED" -eq 0 ] && [ "$RT55_RDMA_ERRORS" -eq 0 ] && [ "$RT55_RDMA_BODY" -eq 0 ]; then
    ok "THE FINDING (the behavior stands, post-fix): no rdma_* collector ever attempts ($RT55_UNKNOWN unknown rows, 0 attempted, 0 errors) and /metrics/rdma serves no per-port data — the no-op itself is the design on a refusing kernel (no committed port, no link event); the S4 gap — its INVISIBILITY — is closed by the gauge leg (rdma_events_unsupported 1)"
  else
    not_ok "the rdma collector rows are not the silent-unknown shape (unknown $RT55_UNKNOWN, attempted $RT55_ATTEMPTED, errors $RT55_RDMA_ERRORS, extra /metrics/rdma lines $RT55_RDMA_BODY) — re-verify the row's premise against this kernel"
  fi
else
  not_ok "the FINDING check is VACUOUS — a failed scrape counts as zero data (metrics-all ${#RT55_ALL_SAMPLE}B, /metrics/rdma ${#RT55_RDMA_SAMPLE}B); require 200 + the expected sample before asserting absence"
fi

# No fd leak: the fd count is stable across a window (the refused
# subscription's socket must be closed, not accumulated).
fd_count() { # fd_count <pid>
  vm_exec_root victim "sudo ls /proc/$1/fd | wc -l"
}
RT55_FDA="$(fd_count "$RT55_TWIN_PID")"
sleep 35
RT55_FDB="$(fd_count "$RT55_TWIN_PID")"
if [ -n "$RT55_FDA" ] && [ -n "$RT55_FDB" ] && awk -v a="$RT55_FDA" -v b="$RT55_FDB" 'BEGIN { exit !(b - a <= 2 && a - b <= 2) }'; then
  ok "the twin's fd count is stable ($RT55_FDA → $RT55_FDB over 35s) — the refused subscription does not leak"
else
  not_ok "the twin's fd count moved ($RT55_FDA → $RT55_FDB) — a leak"
fi

# No hot retry loop — the LIFECYCLE check (the PR-411 review's rework):
# tracing sends alone misses the actual retry shape. A rejected subscription
# retries socket() + setsockopt(NETLINK_ADD_MEMBERSHIP) + close() and never
# SENDS a datagram — and its short-lived fds are CLOSED by fd-map time, so
# the fd→protocol resolution discards them: a hot retry loop passed
# VACUOUSLY. The window now watches the full lifecycle — NETLINK_RDMA socket
# creations, netlink membership joins, and sends on any proto-20 fd (the fd
# set: the trace's own socket lines union the /proc map — closed sockets
# included).
vm_exec_root victim "sudo timeout 15 strace -f -p $RT55_TWIN_PID -e trace=sendto,sendmsg,socket,close,setsockopt -o $RT55_TRACE2" >/dev/null 2>&1 || true
RT55_NEW_SOCKS="$(vm_exec_root victim "grep -cE 'socket\\(AF_NETLINK, SOCK_RAW[^)]*, NETLINK_RDMA\\)' '$RT55_TRACE2' || true")"
RT55_MEMBERSHIP="$(vm_exec_root victim "grep -cE 'setsockopt\\([0-9]+, SOL_NETLINK, NETLINK_ADD_MEMBERSHIP' '$RT55_TRACE2' || true")"
RT55_P20B="$(proto20_fds "$RT55_TWIN_PID" "$RT55_TRACE2")"
RT55_SOCKS_B="$(vm_exec_root victim "grep -E 'socket\\(AF_NETLINK, SOCK_RAW[^)]*, NETLINK_RDMA\\)' '$RT55_TRACE2' | grep -oE '[0-9]+\$' | sort -un" || true)"
RT55_P20_ALL_B="$(printf '%s\n' "$RT55_SOCKS_B" "$RT55_P20B" | tr ' ' '\n' | grep -E '^[0-9]+$' | sort -un | tr '\n' ' ' || true)"
RT55_STEADY_SENDS=0
if [ -n "$(printf '%s' "$RT55_P20_ALL_B" | tr -d '[:space:]')" ]; then
  # grep -c prints its count (0 included) and exits 1 on zero matches — the
  # || true keeps the count as the output (never `|| echo 0`: that appends a
  # second line, the double-print trap).
  RT55_STEADY_SENDS="$(vm_exec_root victim "grep -cE '$(fd_classes "$RT55_P20_ALL_B")' '$RT55_TRACE2' || true")"
fi
if [ "$RT55_NEW_SOCKS" -eq 0 ] && [ "$RT55_MEMBERSHIP" -eq 0 ] && [ "$RT55_STEADY_SENDS" -eq 0 ]; then
  ok "the steady state creates no NETLINK_RDMA sockets (0), joins no netlink groups (0), and sends nothing (0) over 15s — the EOPNOTSUPP latch holds; a rejected-subscription retry loop would show as socket+membership+close churn even with ZERO sends"
else
  not_ok "RDMA lifecycle activity in the steady state (new NETLINK_RDMA sockets $RT55_NEW_SOCKS, membership joins $RT55_MEMBERSHIP, sends $RT55_STEADY_SENDS) — the refused subscription is being retried"
fi

# --- the row daemon: the mid-run add shape -----------------------------------------

echo "rt-5-5: watching the row daemon for ${RT55_ROW_SECS:-90}s after the mid-run rxe add"
RT55_ROW_SECS="${RT55_ROW_SECS:-90}"
sleep "$RT55_ROW_SECS"

if [ "$(row_metric 'go_link_monitor_collection_healthy ')" = "1" ]; then
  ok "the row daemon (rxe0 added mid-run) stays collection_healthy 1 — no restart, no crash"
else
  not_ok "the row daemon lost health after the mid-run rxe add"
fi
RT55_ROW_DELTA="$(row_metric 'go_link_monitor_up_links_delta ')"
if [ -n "$RT55_ROW_DELTA" ] && awk -v v="$RT55_ROW_DELTA" 'BEGIN { exit !(v <= 5 && v >= -5) }'; then
  ok "the row daemon's up_links_delta ≈0 ($RT55_ROW_DELTA) — the rxe add flapped nothing"
else
  not_ok "the row daemon's up_links_delta is not ≈0 ($RT55_ROW_DELTA)"
fi
RT55_ROW_PICKUP=0
RT55_ROW_SAMPLE="$(row_fetch /metrics-all '^go_link_monitor_collection_healthy 1' || true)"
if [ -n "$RT55_ROW_SAMPLE" ]; then
  RT55_ROW_PICKUP="$(grep -cE '^go_link_monitor_collector_support\{collector="rdma_.*".*status="(supported|unsupported)"\} 1' <<<"$RT55_ROW_SAMPLE" || true)"
  if [ "$RT55_ROW_PICKUP" -eq 0 ]; then
    ok "the row daemon never picks the rxe0 port up either (0 attempted rdma collector rows) — no link event fires, no resync, the silent no-op from the mid-run side"
  else
    not_ok "the row daemon picked the rxe0 port up ($RT55_ROW_PICKUP rows) — the mid-run shape differs from the startup shape, re-verify"
  fi
  # The fix from the mid-run side: the row daemon (started WITHOUT rxe0, the
  # subscription refused at its own startup) latched the same refusal, and the
  # mid-run add must not move the gauge — the latch is once, forever, exactly
  # as the schedule promises (the invalidation path re-marks diagnostics but
  # never re-reports). The row's RT55_ROW_SAMPLE body is already validated.
  RT55_ROW_UNSUP="$(grep -cE '^go_link_monitor_rdma_events_unsupported\{backend="netlink"\} 1$' <<<"$RT55_ROW_SAMPLE" || true)"
  if [ "${RT55_ROW_UNSUP:-0}" = "1" ]; then
    ok "the row daemon also publishes rdma_events_unsupported{backend=\"netlink\"} 1 after the mid-run add — the latch is stable across the add, once and scrapeable on both shapes"
  else
    not_ok "the row daemon's rdma_events_unsupported is not 1 ($RT55_ROW_UNSUP) — the mid-run shape lost the latch"
  fi
else
  not_ok "the row-pickup check is VACUOUS — the row daemon's /metrics-all scrape failed (a validated scrape must answer 200 + the expected sample) — a failed scrape counts as zero attempted rows"
fi

# The victim's own invariant still holds (the fleet keeps reporting).
victim_still_reporting_tap

# Verdict: BLOCKED when every assert held — the §29 handling contract
# (EOPNOTSUPP latched once, no fd leak, no hot retry loop, collection_healthy
# 1, baseline from polled state) now WITH the surfaced latch
# (rdma_events_unsupported 1 on both the startup and mid-run shapes). Any
# failed assert is a daemon-side defect shape: CONFIRMED (the finish FAILs
# on the failed count either way).
if [ "$RT_FAILED" -eq 0 ]; then
  actual=BLOCKED
else
  actual=CONFIRMED
fi
finish rt-5-5 "$actual"
