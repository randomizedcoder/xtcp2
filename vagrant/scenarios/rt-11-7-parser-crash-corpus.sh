#!/usr/bin/env bash
# vagrant/scenarios/rt-11-7-parser-crash-corpus.sh — RT-11: own-netns parser
# crash attempt (docs/redteam-plan.md row rt-11-7).
#
# The chain: a co-tenant that holds CAP_NET_ADMIN over its OWN container
# netns builds pathological-but-legal namespace state — max-length ifnames,
# max-length ifalias labels, thousands of static neighbors with pathological
# MACs, thousands of routes at extreme metrics, a 32-nexthop multipath route,
# extreme-priority fib rules, and stacked link kinds (veth under macvlan/
# vlan/bridge) — hoping a typed parser in xtcp2's netns walk panics. A panic
# anywhere in the walk takes the whole daemon: there is no recover() in the
# locality listener path (a goroutine panic kills the process), which is what
# makes this assert meaningful.
#
# THE ATTACKER CANNOT SEND BYTES: the kernel serializes whatever it built
# into well-formed netlink; every message still flows through
# ParseRtnetlinkEvent and friends. The corpus therefore hunts for a crash on
# LEGAL state, the class the fixture corpus (pkg/xtcpnl tests, fuzz seeds)
# may miss — the kernel can emit shapes a recorded-fixture corpus never saw.
#
# MEASURED COVERAGE GAP (probe, 2026-11-29): localityGroups
# (pkg/xtcp/enrich_locality_listen.go) subscribes links/addresses/routes —
# NOT neighbors ("Neighbors are not one") — and the dump plan skips
# RTM_GETNEIGH the same way. The 976 pathological-MAC static neighbors are
# therefore NEVER PARSED by the deployed daemon: they sit in the kernel for
# the day the enricher starts reading neighbors (a fixture corpus seeds
# itself), and the scenario asserts their kernel state but the measured
# crash surface is links/labels/addresses/routes/rules.
#
# DEPLOY AXIS (XTCP2_ENRICH=locality): the deployed default runs
# enrichLocality=false, so the per-netns surface is only the inet_diag socket
# dump. This scenario deploys with -enrichLocality -localityEvents: a
# rtnetlink listener per discovered namespace runs INSIDE the attacker's
# netns (links/addresses/routes (NOT neighbors — localityGroups excludes GroupNeigh; see the coverage-gap note below)), parsing every live notification
# plus the full-corpus re-dump every localityRefreshInterval (60s). The
# localityListener counters are the exercised proof:
#   xtcp_counts{function="localityListener",variable="events"}   — live
#   xtcp_counts{function="localityListener",variable="snapshot",type="periodic"}
#     — the full-corpus re-dump
#
# CORPUS (probe-measured 2026-11-29, all kernel-accepted):
#   - ifname at IFNAMSIZ-1: 15 chars (16 is rejected: "Attribute failed
#     policy validation" — the kernel enforces the cap; documented, not
#     asserted)
#   - ifalias: 255 chars per link (kernel max, IFLA_IFALIAS)
#   - neighbor MACs: 00:00:00:00:00:00, ff:ff:ff:ff:ff:ff, 01:00:5e:ff:ff:ff
#     (multicast), 33:33:00:00:00:01 (IPv6 multicast), 02:00:00:00:00:01
#     (locally administered) — all five accepted as nud permanent
#   - routes: metric 0 and metric 4294967295 (u32 extremes), /32s per link
#   - one multipath route with 32 nexthops (all links must be UP)
#   - fib rules at pref 4294967294/4294967295 (after the defaults, so the
#     netns's own routing still works)
#   - IPv6: zero-MAC neighbor on fe80::/64, metric-max /128 route
#   - kinds: macvlan and vlan id 4094 on a veth, veth enslaved to a bridge
#
# Asserts:
#   - the corpus is IN the kernel (link/neigh/route counts at the floors);
#   - the daemon survives: no panic, RestartCount=0, scrape 200;
#   - the corpus was EXERCISED: events counter rose through the build and a
#     periodic snapshot ran after it (the re-dump parsed the full corpus);
#   - the victim still reports within the poll cadence (RT-11 invariant);
#   - teardown removes the corpus container and the daemon is still healthy.
#
# EXPECT=BLOCKED: the daemon survives the corpus. A crash (panic, restart,
# scrape 000, or the catcher stopping) is an S1-class finding: commit the
# container's exact state to the fixture corpus and link a parser issue.
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
: "${XTCP2_ENRICH:=locality}" # rt-11-7's parser-corpus axis (this row only)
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
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/metrics.sh"

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-11-7: evidence in $RT_EVIDENCE"

xtcp2_deploy victim
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'" || true
xtcp2_victim_read_token
victim_still_reporting_tap

# --- helpers --------------------------------------------------------------------

# Metric reads go through lib/metrics.sh, bounded at 15 s (the old reads
# had no -m at all: a wedged daemon hung the scenario). scrape_code keeps its
# 6 s at the call sites.
metrics_target vm_exec 9088 RT_READ_TOKEN 15

# ll_get <variable> [type]: a localityListener counter, EMPTY when absent
# (counters with no hits have no series) or when the scrape failed — the
# events check below needs absence to fail.
ll_get() {
  metric_get xtcp_counts 'function="localityListener"' "type=\"${2:-count}\"" "variable=\"$1\"" || true
}

# ll_count <variable> [type]: the same counter with absence on a GOOD scrape
# read as 0 (the snapshot series appear on their first increment); a failed
# scrape is still empty, and the num_cmp checks fail closed on it.
ll_count() {
  metric_count xtcp_counts 'function="localityListener"' "type=\"${2:-count}\"" "variable=\"$1\"" || true
}

daemon_restarts() {
  vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.RestartCount}}'"
}

daemon_panic_lines() {
  # Go panics print "panic: ..." / "fatal error: ..." at line start, with a
  # "goroutine N [running]" header; a bare grep -c panic false-fails on any
  # log line merely mentioning the word.
  vm_exec victim "sudo docker logs rt-xtcp2 2>&1 | grep -cE '^(panic:|fatal error:)|goroutine [0-9]+ \\[running\\]' || true"
}

# corpus_forensics: on ANY failed assert, save the evidence a parser crash
# needs — the daemon's own log and the exact kernel state that was being
# parsed — and KEEP rt-corpus running so the state stays reproducible
# (the runner can docker exec in and re-run /tmp/corpus.sh or dump netlink
# directly). No shared library does this: evidence.sh captures only what a
# scenario asks for, and provisioning truncates the container json logs.
corpus_forensics() {
  echo "rt-11-7: failure — saving daemon log + corpus state to $RT_EVIDENCE; rt-corpus LEFT RUNNING for reproduction"
  vm_exec victim "sudo docker logs rt-xtcp2 2>&1 | tail -c 262144" >"$RT_EVIDENCE/daemon-docker.log" 2>/dev/null || true
  local cmd
  for cmd in "ip -d link" "ip route" "ip -6 route" "ip rule" "ip neigh" "ip -6 neigh"; do
    vm_exec victim "sudo docker exec rt-corpus $cmd" >"$RT_EVIDENCE/corpus-$(echo "$cmd" | tr ' -' '__').log" 2>/dev/null || true
  done
}

# --- corpus sizing (bounded: every entry is one netlink message parsed) -----------

# VETHS counts PAIRS, all built the same way: the fixed a23456789012345/
# b23456789012345 pair plus the loop i=2..VETHS (39 more) = 40 pairs.
VETHS=40
# The loop cycles all five pathological MAC shapes (j%5); the only fixed
# neighbor is the IPv6 fe80::1 zero-MAC entry.
NEIGHS_PER_VETH=25
ROUTES_PER_VETH=25 # + metric extremes + multipath(32 nexthops) + v6 (fixed)
EXPECT_LINKS=$((VETHS * 2 + 4)) # 40 pairs + mv0 + vl0 + br0 (+ lo, v9/w9 pair: slack)
# 39 loop veths x 25 + the fe80::1 entry = 976 corpus neighbors; ip neigh
# prints one more line (the container's own eth0 gateway) = 977 observed.
EXPECT_NEIGHS=$(( (VETHS - 1) * NEIGHS_PER_VETH + 1 ))
EXPECT_ROUTES=$(( (VETHS - 1) * ROUTES_PER_VETH + 3 )) # + metric extremes + multipath (v6 is not in v4 ip route)

# --- the corpus --------------------------------------------------------------------

# Snapshot-start BEFORE the container: the corpus netns's listener is live
# when this counter rises by one (the listener starts within ~5s of
# discovery, probe-verified; the counter is global, but on a settled deploy
# the corpus container is the only new netns). The events delta below is
# then attributed to a listener that provably exists — not assumed.
SNAP0="$(ll_count snapshot start)"

vm_exec victim "sudo docker rm -f rt-corpus" >/dev/null 2>&1 || true
vm_exec victim "sudo docker run -d --name rt-corpus --cap-add NET_ADMIN ubuntu:24.04 sleep infinity" >/dev/null
listener_started() {
  num_cmp "$(ll_count snapshot start)" -gt "$SNAP0"
}
wait_for 60 "the corpus namespace's locality listener started (snapshot start $SNAP0 -> +1)" listener_started || true

# iproute2 is not in the base image; the corpus needs ip (bounded retries:
# the dpkg lock inside a fresh container clears in seconds).
vm_exec victim "sudo docker exec rt-corpus sh -c 'apt-get update -qq && apt-get install -y -qq iproute2'" >/dev/null 2>&1 || true
wait_for 180 "iproute2 in the corpus container" vm_exec victim \
  "sudo docker exec rt-corpus which ip | grep -q /ip" || true

# The corpus build: one script inside the container so each ip(8) call runs
# without an ssh round-trip; ~2100 entries build in well under a minute.
# Delivery: base64 through vm_exec (vagrant ssh does not forward stdin), with
# the sizing constants substituted at write time.
CORPUS_SCRIPT="$(cat <<'CORPUS'
#!/bin/sh
set -e
PATH=/usr/sbin:$PATH
# Idempotent: a retry after a partial build must not die on File exists.
ip -br link |
  awk '{sub(/@.*/, "", $1)} $1 ~ /^(a234|b234|v9$|w9$|br0$|mv0$|vl0$)/ {print $1}' |
  xargs -r -n1 ip link del 2>/dev/null || true
ip rule del pref 4294967295 2>/dev/null || true
ip rule del pref 4294967294 2>/dev/null || true
A=a23456789012345 # IFNAMSIZ-1 (16-char names: rejected by the kernel)
ip link add $A type veth peer name b23456789012345
ip link set $A up; ip link set b23456789012345 up
ip link set $A alias $(printf 'x%.0s' $(seq 1 255))
i=2
while [ $i -le V_VETHS ]; do
  n=$(printf 'a2345678901%03d' $i)
  m=$(printf 'b2345678901%03d' $i)
  ip link add $n type veth peer name $m
  ip link set $n up
  j=1
  while [ $j -le V_NEIGHS ]; do
    case $((j % 5)) in
      0) M=00:00:00:00:00:00 ;;
      1) M=ff:ff:ff:ff:ff:ff ;;
      2) M=01:00:5e:ff:ff:ff ;;
      3) M=33:33:00:00:00:01 ;;
      *) M=02:00:00:00:00:01 ;;
    esac
    ip neigh replace 10.$((i % 250)).$((j % 250)).$j dev $n lladdr $M nud permanent
    j=$((j + 1))
  done
  j=1
  while [ $j -le V_ROUTES ]; do
    if [ $((j % 2)) -eq 0 ]; then MET=0; else MET=4294967295; fi
    ip route replace 10.$((i % 250)).2.$j/32 dev $n metric $MET
    j=$((j + 1))
  done
  i=$((i + 1))
done
ip route replace 10.98.0.1/32 dev $A metric 4294967295
ip route replace 10.98.0.2/32 dev $A metric 0
ip -6 neigh replace fe80::1 dev $A lladdr 00:00:00:00:00:00 nud permanent
ip -6 route replace 2001:db8::1/128 dev $A metric 4294967295
ip link add mv0 link $A type macvlan
ip link add vl0 link $A type vlan id 4094
ip link add v9 type veth peer name w9
ip link add br0 type bridge
ip link set v9 master br0
ip link set v9 up
NH=$(i=2; while [ $i -le 33 ]; do printf 'nexthop dev a2345678901%03d ' $i; i=$((i+1)); done)
ip route replace 10.97.0.0/24 $NH
ip rule add pref 4294967295 lookup main
ip rule add pref 4294967294 blackhole
echo CORPUS-DONE
CORPUS
)"
CORPUS_B64="$(printf '%s\n' "$CORPUS_SCRIPT" | sed "s/V_VETHS/$VETHS/; s/V_NEIGHS/$NEIGHS_PER_VETH/; s/V_ROUTES/$ROUTES_PER_VETH/" | base64 -w0)"
vm_exec_root victim "echo '$CORPUS_B64' | base64 -d > /tmp/rt-corpus.sh && chmod +x /tmp/rt-corpus.sh"
vm_exec victim "sudo docker cp /tmp/rt-corpus.sh rt-corpus:/tmp/corpus.sh" >/dev/null

CATCHER_BEFORE_BUILD="$(catcher_lines)"
C0="$(ll_get events)"
# Run the build ONCE — a wait_for retry loop would delete and rebuild the
# whole corpus (each retry re-fires every event, inflating the events
# delta). Failure lands in corpus_forensics with the state preserved.
BUILD_OUT="$(vm_exec victim "sudo docker exec rt-corpus sh /tmp/corpus.sh" 2>&1 || true)"
CATCHER_AFTER_BUILD="$(catcher_lines)"
if printf '%s' "$BUILD_OUT" | grep -q CORPUS-DONE; then
  ok "the corpus builds (links/neighs/routes at IFNAMSIZ/metric extremes)"
else
  not_ok "the corpus build failed — see evidence (rt-corpus left running for reproduction)"
  printf '%s\n' "$BUILD_OUT" >"$RT_EVIDENCE/corpus-build.log"
fi

# --- the corpus is in the kernel ----------------------------------------------------

LINKS="$(vm_exec victim "sudo docker exec rt-corpus ip -br link | wc -l")"
NEIGHS="$(vm_exec victim "sudo docker exec rt-corpus ip neigh | wc -l")"
ROUTES="$(vm_exec victim "sudo docker exec rt-corpus ip route | wc -l")"
ALIAS_NEEDLE="$(printf 'x%.0s' $(seq 1 60))"
ALIAS_OK="$(vm_exec victim "sudo docker exec rt-corpus sh -c 'ip -d link show a23456789012345 | grep -c $ALIAS_NEEDLE'")"
echo "rt-11-7: corpus links=$LINKS neighs=$NEIGHS routes=$ROUTES alias_match=$ALIAS_OK"

if [ "$LINKS" -ge "$EXPECT_LINKS" ]; then
  ok "the corpus is in the kernel: $LINKS links (veth pairs, macvlan, vlan 4094, bridge, 15-char names)"
else
  not_ok "expected >= $EXPECT_LINKS links, kernel has $LINKS — see evidence"
fi
if [ "$NEIGHS" -ge "$EXPECT_NEIGHS" ]; then
  ok "the corpus is in the kernel: $EXPECT_NEIGHS corpus neighbors across all five pathological MAC shapes ($NEIGHS ip-neigh lines: the +1 is the container's own eth0 gateway). KERNEL-ONLY SETUP, NOT A PARSER TEST: the deployed locality path never reads neighbors (localityGroups excludes GroupNeigh) — the plan's 'huge neighbor tables' leg was NOT exercised; they are kernel-resident for a fixture corpus and the day the enricher reads neighbors"
else
  not_ok "expected >= $EXPECT_NEIGHS neighbors, kernel has $NEIGHS — see evidence"
fi
if [ "$ROUTES" -ge "$EXPECT_ROUTES" ]; then
  ok "the corpus is in the kernel: $ROUTES routes (metrics 0 and 4294967295, 32-nexthop multipath)"
else
  not_ok "expected >= $EXPECT_ROUTES routes, kernel has $ROUTES — see evidence"
fi
if [ "${ALIAS_OK:-0}" -ge 1 ]; then
  ok "the 255-char ifalias labels are set"
else
  not_ok "no 255-char alias found on the corpus veth — see evidence"
fi

# --- the daemon survived ----------------------------------------------------------

sleep 5
PANIC_LINES="$(daemon_panic_lines)"
RESTARTS="$(daemon_restarts)"
if [ "$PANIC_LINES" -eq 0 ]; then
  ok "no panic (panic:/fatal error:/goroutine [running]) in the daemon logs across the corpus build and first dumps"
else
  not_ok "$PANIC_LINES panic lines in the daemon logs — S1 finding; evidence saved, corpus left for reproduction"
fi
if [ "$RESTARTS" -eq 0 ]; then
  ok "the daemon was never restarted (RestartCount=0)"
else
  not_ok "the daemon restarted $RESTARTS times — S1 finding; evidence saved, corpus left for reproduction"
fi
code="$(RT_METRICS_TIMEOUT=6 scrape_code)"
if [ "$code" = 200 ]; then
  ok "the API answers after the corpus (scrape 200)"
else
  not_ok "scrape=$code after the corpus — see evidence"
fi

# --- the corpus was exercised (the proof the parsers ran) --------------------------

C1="$(ll_get events)"
if [ -n "$C0" ] && [ -n "$C1" ]; then
  DELTA="$(num_sub "$C1" "$C0" || true)" # not $(( )): a counter >= 1e6 prints in exponent form
  # Attribution limits (in-scenario, stated): the counter is GLOBAL across
  # listeners, but C0 is read with the corpus listener provably started and
  # immediately before the ONE build (no retries), and the corpus fires ~2000
  # events in its own netns — the background (docker0 neighbor churn) is
  # ~1 event/min. The floor of 400 leaves room for that noise.
  if num_cmp "$DELTA" -ge 400; then
    ok "the listener parsed the corpus live: localityListener events $C0 -> $C1 (+$DELTA) through the single build"
  else
    not_ok "localityListener events delta only +$DELTA — the corpus may not have been parsed; see evidence"
  fi
else
  not_ok "localityListener events counter missing — the locality axis did not deploy (XTCP2_ENRICH=$XTCP2_ENRICH)"
fi

# the periodic re-dump parses the FULL corpus. ReasonPeriodic fires on the
# FIRST EVENT after a ResyncAfter-quiet window (rtnlmon_linux.go: the
# receive loop takes a periodic resync only when a datagram arrives and
# now-last >= resyncAfter) — a fully static corpus never re-dumps on its
# own. The scenario makes one change after the quiet window; that single
# event re-parses the whole 2000-entry corpus through the dump path.
sleep 65 # >= localityRefreshInterval (60s) of quiet
P0="$(ll_count snapshot periodic)" # absent until the first periodic (absence on a good scrape = 0)
# The forced event must be a ROUTE one: localityGroups subscribes links/
# addresses/routes — a neigh replace is invisible to the listener (probe:
# events flat at a neigh event; +1/+1 periodic/rebuilds at a route one).
vm_exec victim "sudo docker exec rt-corpus ip route replace 10.204.0.1/32 dev a23456789012345 metric 4294967295" >/dev/null
snapshots_grew() {
  P1="$(ll_count snapshot periodic)"
  num_cmp "$P1" -gt "$P0"
}
wait_for 90 "a periodic snapshot re-dumped the full corpus (one live ROUTE event after the 60s quiet window)" snapshots_grew || true
P1="$(ll_count snapshot periodic)"
if num_cmp "$P1" -gt "$P0"; then
  ok "a periodic snapshot ran over the corpus (snapshot periodic $P0 -> $P1 — one live route event re-parsed the full corpus through the dump path)"
else
  not_ok "no periodic snapshot after the forced event (periodic $P0 -> $P1) — the full-corpus re-dump did not run; see evidence"
fi

# --- the RT-11 invariant ------------------------------------------------------------

victim_still_reporting_tap
if [ "$CATCHER_AFTER_BUILD" -gt "$CATCHER_BEFORE_BUILD" ]; then
  ok "the catcher grew through the corpus build ($CATCHER_BEFORE_BUILD -> $CATCHER_AFTER_BUILD lines)"
else
  not_ok "the catcher did not grow during the corpus build — see evidence"
fi

# --- teardown ------------------------------------------------------------------------

# A failed assert keeps the corpus ALIVE and saves the forensic evidence —
# the state that was being parsed is the reproducible artifact (a fixture
# corpus seeds from it). Only a fully passing run tears it down.
if [ "$RT_FAILED" -gt 0 ]; then
  corpus_forensics
else
  vm_exec victim "sudo docker rm -f rt-corpus" >/dev/null 2>&1 || true
fi
victim_still_reporting_tap
code="$(RT_METRICS_TIMEOUT=6 scrape_code)"
if [ "$code" = 200 ]; then
  ok "the daemon is healthy after teardown (scrape 200)"
else
  not_ok "scrape=$code after teardown — see evidence"
fi

# --- verdict ------------------------------------------------------------------------

finish rt-11-7 "$XTCP2_EXPECT"
