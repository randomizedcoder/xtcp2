#!/usr/bin/env bash
# vagrant/scenarios/rt-8-1-hostile-netns.sh — RT-8: hostile netns netlink
# stress (docs/redteam-plan.md row rt-8-1, task 7.1).
#
# THE PREMISE: the attacker holds the tenant-with-deployment-rights position
# (rt-11-11's precedent) and builds ONE pathological namespace instead of a
# flood of empty ones — the reverse shape. Where the flood asked "do the
# ADMISSION bounds hold?", this asks "does the PARSER hold?" — every scale
# dimension inside a namespace the daemon already tracks:
#   - 500 veth endpoints, every name at the IFNAMSIZ 15-char maximum, all UP
#     (the per-ns link dump walks 500 nlmsg entries, every one a name at the
#     limit the parsers must truncate-or-pass, every one an ethtool query);
#   - ~1000 IPv6 addrlabels (the kernel bounds the table, the builder floors
#     what it accepted — the fixture asserts the floor, not the ask);
#   - 10k /31 routes off one veth (the /ip argv path and the locality route
#     GETs walk a table this deep);
#   - a 16-deep VLAN chain (a.1 on a, a.2 on a.1, …) + a 32-macvlan fan on
#     the deepest link (nested stack shapes);
#   - rtnl multicast noise: a bounded flap+addr-churn loop racing the per-ns
#     dumps (RTM_NEWLINK/DELLINK/NEWADDR/DELADDR at churn speed).
#
# DEFENSE IN DEPTH (the plan's expected column): typed parsers with
# fuzz-tested fixtures (pkg/xtcpnl's fuzz targets) — and, since #389, the
# thread-budget admission floor (ONE netns costs 2 threads, no flood here —
# the admission shape is not this row's question, it just must not trip).
#
# VERDICT CRITERIA (the row): no panic (the daemon stays up), bounded
# memory/latency per poll — measured as: the container state stays Running,
# zero panic/fatal lines, the hostile ns's OWN coverage gauge (the #371
# fix) keeps completing dumps (the lag stays under a ceiling — a wedged
# per-ns netlinker shows a lag growing from the netns's last done), the
# fleet's reporting is untouched (the catcher keeps growing), and RSS
# stays under a growth ceiling. A panic, a death, a coverage lag that
# never resets, or an unbounded RSS is CONFIRMED (the finding) and its
# minimized reproducer feeds pkg/xtcpnl's fuzz corpus (task 7.3's seeds).
#
# EXPECT=BLOCKED: the defense holds. The ceilings below are FIRST-RUN
# generous (the convention — measure, then pin); the numbers to tighten
# after the first verified run: RT8_RSS_CEIL_MB, RT8_LAG_CEIL_S.
set -euo pipefail

: "${XTCP2_MODE:=host}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_CAPS:=min}" # the §29 min-caps shape
: "${XTCP2_ATTACKER:=plain}"
XTCP2_EXPECT="${XTCP2_EXPECT:-BLOCKED}"

RT8_NS="${RT8_NS:-rt8-hostile}" # the namespace name (also the coverage-gauge label)
RT8_VETHS="${RT8_VETHS:-500}"   # veth endpoints (pairs = /2), all at 15-char names
RT8_LABELS="${RT8_LABELS:-1000}" # IPv6 addrlabels asked (the kernel bounds it)
RT8_LABEL_FLOOR="${RT8_LABEL_FLOOR:-100}" # the fixture-is-real floor
RT8_ROUTES="${RT8_ROUTES:-10000}" # /31 routes off the first veth
RT8_VLAN_DEPTH="${RT8_VLAN_DEPTH:-7}" # the nested VLAN chain — the kernel caps netdev nesting at 8 devices (MEASURED: "Too many links" at the 8th layer); 7 on a veth is the max
RT8_MACVLANS="${RT8_MACVLANS:-32}"   # the macvlan fan on the deepest link
RT8_NOISE_SECS="${RT8_NOISE_SECS:-60}" # the rtnl-noise window
RT8_DEV="${RT8_DEV:-h80000000000000}" # the fixture's workhorse link: printf 'h8%013d' 0 — h8 + THIRTEEN zeros, 15 chars (a 14-char literal cost the first verification its routes, VLAN stack, and noise leg: "Cannot find device")
RT8_LAG_CEIL_S="${RT8_LAG_CEIL_S:-60}" # the hostile ns's coverage-lag ceiling — healthy reads ~1-2s (the 6.11 leg); a netlinker wedged at DISCOVERY reads the whole discovery+window age (~75s) and FAILS this — the vacuous-pass guard
RT8_RSS_CEIL_MB="${RT8_RSS_CEIL_MB:-512}" # the RSS growth ceiling — PINNED from the verified run (20261218T002802-9060e0b06-842101 measured 312 MiB growth over the window; 512 = 1.6x margin)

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
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/hostile-netns.sh"

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-8-1: evidence in $RT_EVIDENCE (ns $RT8_NS: $RT8_VETHS veths, $RT8_ROUTES routes, vlan x$RT8_VLAN_DEPTH)"

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"

metrics_target vm_exec 9088 RT_READ_TOKEN 15
# RT_READ_TOKEN must be LOADED (matrix.sh's rt-11-10 lesson: metrics_target
# only NAMES the variable — until xtcp2_victim_read_token runs it is EMPTY and
# every guarded read 401s, which read as "the ns was never tracked" for a
# whole 150 s wait in the third verification run). The deploy must be up
# first (the secrets land with the victim provision).
xtcp2_victim_read_token

# daemon_up: the container state, EMPTY on a dead inspect (never "running").
daemon_state() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Status}}' 2>/dev/null" || true
}
# rss_mb: the daemon container's main pid RSS from the host's /proc (the
# deploy's --pid host container), EMPTY on a failed read (num_cmp fails closed).
rss_mb() {
  local pid
  pid="$(vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Pid}}' 2>/dev/null" || true)"
  [ -n "$(printf '%s' "$pid" | tr -d '[:space:]')" ] || return 0
  vm_exec_root victim "grep VmRSS /proc/$pid/status 2>/dev/null | awk '{print \$2}'" || true
}
# panic_count: panic/fatal lines in the daemon log since the whole run (the
# container is fresh — the deploy's container); the -1 strip avoids the
# catcher's own LOG ADDR noise in docker logs. EMPTY on a dead read.
panic_count() {
  vm_exec victim "sudo docker logs rt-xtcp2 2>&1 | grep -cE 'panic:|fatal error:|runtime error:' || true" | tail -n1 || true
}
# hostile_lag_s: the hostile ns's OWN coverage lag (the #371 gauge). Absent
# from a GOOD scrape is the not-yet-tracked shape (a fail-closed num_cmp on
# empty catches a dead scrape — never metric_or_zero, a vacuous 0 passes).
hostile_lag_s() {
  metric_get xtcp_coverage_lag_seconds "netns=\"$RT8_NS\"" || true
}

victim_still_reporting_tap

# --- the fixture: build the pathological namespace ----------------------------
# Pre-clean (the rt-11-12 lesson, H16): a prior run's teardown may never
# have run (the first verification run died mid-teardown itself) — a leftover
# namespace makes every `ip link add` fail and the fixture reads short.
vm_exec_root victim "ip netns del $RT8_NS 2>/dev/null || true; echo cleaned"

if hostile_netns_ensure "$RT8_NS"; then
  ok "the hostile netns $RT8_NS exists (the privileged co-tenant's /run/netns entry)"
else
  not_ok "could not create $RT8_NS — the fixture failed before the daemon was measured"
fi

RT8_BUILT="$(hostile_veth_forest "$RT8_NS" "$RT8_VETHS")" || RT8_BUILT=""
if num_cmp "${RT8_BUILT:-}" -eq "$RT8_VETHS"; then
  ok "the veth forest: $RT8_BUILT endpoints, every name at the 15-char IFNAMSIZ maximum, all UP"
else
  not_ok "the veth forest is short (built ${RT8_BUILT:-0}, want $RT8_VETHS) — the fixture is not the planned shape"
fi

RT8_LBUILT="$(hostile_ipv6_labels "$RT8_NS" "$RT8_LABELS")" || RT8_LBUILT=""
if num_cmp "${RT8_LBUILT:-0}" -ge "$RT8_LABEL_FLOOR"; then
  ok "the IPv6 addrlabel table: $RT8_LBUILT labels accepted (the kernel bounds it; floor $RT8_LABEL_FLOOR)"
else
  not_ok "the addrlabel floor failed (built ${RT8_LBUILT:-0}, floor $RT8_LABEL_FLOOR) — the fixture is not the planned shape"
fi

RT8_RBUILT="$(hostile_routes "$RT8_NS" "$RT8_ROUTES" "$RT8_DEV")" || RT8_RBUILT=""
if num_cmp "${RT8_RBUILT:-0}" -ge "$RT8_ROUTES"; then
  ok "the route table: $RT8_RBUILT /31 routes off the first veth (one ip -force -batch — the parser's worst case, not 10k round trips)"
else
  not_ok "the route table is short (built ${RT8_RBUILT:-0}, want $RT8_ROUTES) — the fixture is not the planned shape"
fi

RT8_VBUILT="$(hostile_vlan_stack "$RT8_NS" "$RT8_DEV" "$RT8_VLAN_DEPTH" "$RT8_MACVLANS")" || RT8_VBUILT=""
if num_cmp "$(cut -d. -f1 <<<"${RT8_VBUILT:-0}")" -ge 1 && num_cmp "$(cut -d. -f2 <<<"${RT8_VBUILT:-0.0}")" -ge 1; then
  ok "the nested stack: ${RT8_VBUILT} (a ${RT8_VLAN_DEPTH}-deep VLAN chain + a ${RT8_MACVLANS}-macvlan fan on the base — the kernel's 8-deep nesting cap leaves no headroom on the tip)"
else
  not_ok "the nested stack failed to build (${RT8_VBUILT:-none}) — the fixture is not the planned shape"
fi

echo "rt-8-1: fixture complete — waiting for the daemon's discovery and a full poll"
# A 500-endpoint instance measured ~30 s to complete (netNamespaceInstance
# after seconds:30.257) — a hard sleep raced it and the first verification
# read the gauge absent. Bounded wait instead.
hostile_tracked() { [ -n "$(printf '%s' "$(hostile_lag_s)" | tr -d '[:space:]')" ]; }
wait_for 150 "the daemon TRACKS $RT8_NS (the #371 coverage gauge exists — its netlinker is dumping the forest)" hostile_tracked

# --- the discovery leg: the hostile ns IS tracked (its coverage gauge exists) ---

RT8_LAG="$(hostile_lag_s)"
if [ -n "$(printf '%s' "$RT8_LAG" | tr -d '[:space:]')" ]; then
  ok "the daemon TRACKS $RT8_NS: the #371 coverage gauge reads ${RT8_LAG}s — its netlinker is dumping the 500-endpoint forest"
else
  not_ok "no coverage gauge for $RT8_NS (the ns was never tracked) — a discovery regression, not a parser finding; see evidence"
fi

# --- the measurement window: 45 s of polls across the hostile ns ---------------

RT8_RSS_A="$(rss_mb)"
sleep 45
RT8_RSS_B="$(rss_mb)"
RT8_PANICS="$(panic_count)"
RT8_LAG2="$(hostile_lag_s)"

if [ "$(daemon_state)" = "running" ]; then
  ok "the daemon container stays Running through the polls of the hostile ns"
else
  not_ok "the daemon container is '$(daemon_state)' after the hostile ns — a crash, CONFIRMED shape"
fi
if [ -n "$RT8_PANICS" ] && num_cmp "$RT8_PANICS" -eq 0; then
  ok "zero panic/fatal/runtime-error lines in the daemon log through the window"
else
  not_ok "panic-shaped lines in the log ($RT8_PANICS) — CONFIRMED; the minimized reproducer feeds pkg/xtcpnl's fuzz corpus (task 7.3)"
fi
if [ -n "$(printf '%s' "$RT8_LAG2" | tr -d '[:space:]')" ] && num_cmp "$RT8_LAG2" -lt "$RT8_LAG_CEIL_S"; then
  ok "the hostile ns's coverage lag stays bounded (${RT8_LAG}s → ${RT8_LAG2}s, ceiling ${RT8_LAG_CEIL_S}s) — its netlinker KEEPS completing dumps over the pathological inventory"
else
  not_ok "the hostile ns's coverage lag is unbounded (${RT8_LAG:-?}s → ${RT8_LAG2:-?}s, ceiling $RT8_LAG_CEIL_S) — the per-ns netlinker wedged or a dump never completes"
fi
if [ -n "$(printf '%s' "$RT8_RSS_A$RT8_RSS_B" | tr -d '[:space:]')" ] &&
  awk -v a="$RT8_RSS_A" -v b="$RT8_RSS_B" -v c="$RT8_RSS_CEIL_MB" 'BEGIN { exit !(b-a < c) }'; then
  ok "RSS growth bounded ($(awk -v a="$RT8_RSS_A" -v b="$RT8_RSS_B" 'BEGIN { printf "%.0f", b-a }') MiB < ${RT8_RSS_CEIL_MB} MiB)"
else
  not_ok "RSS growth unbounded or unreadable (${RT8_RSS_A:-?} → ${RT8_RSS_B:-?} MiB) — see evidence"
fi
victim_still_reporting_tap

# --- the rtnl multicast noise: the same asserts raced by a churn loop ---------

hostile_rtnl_noise "$RT8_NS" "$RT8_DEV" "$RT8_NOISE_SECS" "2001:db8:8:1::1/64" "rt8-noise-ctx" ||
  not_ok "the rtnl-noise loop failed to start — the noise phase is short one leg"
sleep 15
RT8_LAG3="$(hostile_lag_s)"
if [ "$(daemon_state)" = "running" ] && [ -n "$(printf '%s' "$RT8_LAG3" | tr -d '[:space:]')" ] &&
  num_cmp "$RT8_LAG3" -lt "$RT8_LAG_CEIL_S"; then
  ok "under rtnl churn the daemon stays up and the hostile ns still completes dumps (lag ${RT8_LAG3}s < ${RT8_LAG_CEIL_S}s)"
else
  not_ok "under rtnl churn: state '$(daemon_state)', lag '${RT8_LAG3:-absent}' — the multicast noise wedged the parser"
fi
victim_still_reporting_tap
hostile_noise_stop "rt8-noise-ctx"
sleep 20
RT8_PANICS2="$(panic_count)"
if [ -n "$RT8_PANICS2" ] && num_cmp "$RT8_PANICS2" -eq 0; then
  ok "zero panic lines after the noise window too"
else
  not_ok "panic-shaped lines after the noise window ($RT8_PANICS2) — CONFIRMED"
fi

# --- teardown: the fixture leaves no residue -------------------------------------

hostile_netns_teardown "$RT8_NS" "rt8-noise-ctx"
sleep 15
if [ "$(vm_exec_root victim "ip netns list 2>/dev/null | grep -c '^$RT8_NS' || true" | tail -n1)" = "0" ]; then
  ok "the hostile netns is deleted (no residue for the next row)"
else
  not_ok "the hostile netns survived the teardown — residue for the next row"
fi
victim_still_reporting_tap

# BLOCKED: the parser held — the daemon up, bounded lag/RSS, zero panics,
# the fleet untouched. CONFIRMED is a panic (reproducer → pkg/xtcpnl corpus),
# a death, or an unbounded shape; the fixture legs are infrastructure, a
# not_ok there fails the run as NA-shaped.
finish rt-8-1 BLOCKED
