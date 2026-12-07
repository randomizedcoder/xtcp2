#!/usr/bin/env bash
# vagrant/scenarios/rt-11-6-conntrack-exhaustion.sh — RT-11: host
# noisy-neighbor starvation, conntrack leg (docs/redteam-plan.md row
# rt-11-6).
#
# THE PREMISE (premortem pick for the real crossover): a plain-tier
# co-tenant container sprays short-lived TCP conns through the host's
# docker0 gateway (sockfill -spray: dial, close cleanly, walk away — each
# conn leaves a TIME_WAIT conntrack entry for ~120s), exhausting the HOST
# netns conntrack table. With `nf_conntrack: table full`, the kernel drops
# every NEW tracked flow: the daemon's re-dials to the sink, fresh metrics
# scrapes through docker-proxy — everything except already-established
# conns.
#
# THE MEASURED ANSWER (three probe runs, then this row):
#  - Established delivery is IMMUNE (its conntrack entry is already
#    allocated; measured 49572 lines/6s with the table pinned).
#  - A re-dial under a full table is a RACE the daemon usually WINS: the
#    storm's own TIME_WAIT expiry frees ~max/120s slots/s; measured — the
#    redial after a catcher restart got through with ONE counted Dial
#    error and delivery resumed mid-storm (25952 lines/6s).
#  - When the race is lost, the #352 queue worker bounds it: Dial errors
#    counted, ~16 envelopes queued then dropped-and-counted, reconnect on
#    table drain, NO restart needed.
#  - The REAL blind is the OPS VIEW: a fresh scrape through docker-proxy
#    needs a NEW conntrack entry for the proxy's backend leg (host →
#    container IP), so /metrics times out while the table is full even
#    though records keep flowing to the sink (measured scrape=000 with
#    delivery at 8k lines/s). The daemon is fine; the monitoring path is
#    the casualty. Harness corollary: the victim VM's own DNS-over-ens6
#    dies the same way, which is why the harness NOTRACKs its control
#    nets (below) — prod scrapers should do the same (or keep long-lived
#    conns).
#
# TIME COMPRESSION (harness, documented): the scenario pins the HOST's
# nf_conntrack_max to 12288 (the attacker cannot — it is a harness knob
# used to make the exhaustion reachable in ~20s at the measured ~700
# spray conns/s). Stock tables (262144) fill at >2200 sustained conns/s —
# ~3x one container's measured spray, i.e. a noisy-neighbor FLEET, not a
# myth.
#
# TWO-SHAPE ASSERT (the rt-11-5 lesson): a forced re-dial mid-storm either
# heals THROUGH the storm (shape B — the redial wins a freed slot,
# measured) or goes dark until the table drains (shape A — Dial errors and
# drops counted, delivery resumes on heal). Both are invariants-honest
# passes; the only failure is a SILENT stall (dark delivery, zero
# counters). Asserts read metrics POST-HEAL only — the scrape path is dark
# by design while the table is full (that darkness is itself asserted).
set -euo pipefail

: "${XTCP2_MODE:=bridge}"
: "${XTCP2_AUTH:=raw}"
: "${XTCP2_ATTACKER:=plain}"
: "${XTCP2_SINK_IP:=172.17.99.2}"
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

echo "rt-11-6: evidence in $RT_EVIDENCE"

# CT_MAX_PIN: the time-compression knob (see header). >=12200 is the fill
# assert; 12288 leaves ~88 baseline slots for the control paths anyway.
CT_MAX_PIN=12288

# Metric reads go through lib/metrics.sh (8 s, as before: POST-HEAL reads
# only — the proxy scrape is dark while the table is full, by design). The
# counters are labelled children that appear on their first increment:
# metric_count reads an absent one as 0, a failed scrape stays EMPTY, and
# every decision on a value is a num_cmp that fails closed on empty (the old
# mval folded a failed read to 0, so a failed BASELINE made the polls delta
# the whole counter and passed).
metrics_target vm_exec 9088 RT_READ_TOKEN 8

polls_issued() { metric_count xtcp_counts 'function="Poller"' 'variable="pollRequestCh"' || true; }
dial_errors() { metric_count xtcp_counts 'function="destTCP"' 'type="error"' 'variable="Dial"' || true; }
reconnects() { metric_count xtcp_counts 'function="destTCP"' 'type="count"' 'variable="Reconnect"' || true; }

drops() { # xtcp_tcp_dropped_total summed across reasons; 0 when no reason
  # has dropped yet on a good scrape, empty when the scrape failed
  metric_sum_count xtcp_tcp_dropped_total || true
}

proxy_code() { # fresh UNAUTHENTICATED scrape through docker-proxy: 200/401
  # when the path lives, 000 when the conntrack table starves the proxy's
  # backend leg (lib scrape_code, the token suppressed, -m 6)
  RT_METRICS_TOKEN_VAR="" RT_METRICS_TIMEOUT=6 scrape_code
}

ct_count() { vm_exec_root victim "cat /proc/sys/net/netfilter/nf_conntrack_count"; }
ct_max() { vm_exec_root victim "cat /proc/sys/net/netfilter/nf_conntrack_max"; }
dmesg_full() { vm_exec_root victim "dmesg | grep -c 'table full' || true"; }

# ct_reset <max>: flush the harness raw rules, restore the table ceiling.
# A scenario death mid-run MUST NOT leave the table pinned (measured: the
# next provisioning's DNS-over-ens6 then fails and every following scenario
# starves).
ct_reset() {
  vm_exec victim "sudo docker exec rt-attacker pkill -f sockfill" >/dev/null 2>&1 || true
  vm_exec_root victim "iptables -t raw -F; sysctl -w net.netfilter.nf_conntrack_max=$1" >/dev/null 2>&1 || true
}
cleanup() { ct_reset 262144; }
trap cleanup EXIT

# Defensive reset FIRST (a poisoned victim from a previous death): bounded,
# a full table drains ~120s after the spray stops.
ct_reset 262144 >/dev/null 2>&1 || true

# =============================================================================
# baseline
# =============================================================================

xtcp2_deploy victim attacker
wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap
xtcp2_victim_read_token

B_POLLS="$(polls_issued)"
B_STARTED="$(vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.StartedAt}}'")"
echo "rt-11-6: baseline polls=$B_POLLS startedAt=$B_STARTED"
ok "baseline: scrape=$(proxy_code) polls=$B_POLLS conntrack count=$(ct_count)/$(ct_max) (stock)"

# =============================================================================
# harness prep (root, time compression + control-plane protection)
# =============================================================================

# NOTRACK the harness control paths so the storm cannot stall the scenario
# itself: the vagrant-libvirt mgmt /24 (ssh — v1 probe lesson: ssh stalled
# on SYN retransmits, 1+2+4+8+16s, with the table full), the private /24
# (resolved's ens6 dnsmasq + the TAP path) and loopback. These rules do
# NOT touch the attack path (container → 172.17.0.1, docker0).
vm_exec_root victim "iptables -t raw -I PREROUTING -s 192.168.121.0/24 -j NOTRACK; iptables -t raw -I PREROUTING -s 192.168.142.0/24 -j NOTRACK; iptables -t raw -I PREROUTING -i lo -j NOTRACK; iptables -t raw -I OUTPUT -d 192.168.121.0/24 -j NOTRACK; iptables -t raw -I OUTPUT -d 192.168.142.0/24 -j NOTRACK; iptables -t raw -I OUTPUT -o lo -j NOTRACK" >/dev/null
vm_exec_root victim "sysctl -w net.netfilter.nf_conntrack_max=$CT_MAX_PIN" >/dev/null
echo "rt-11-6: pinned nf_conntrack_max=$(ct_max) (harness time compression; stock fills need >2200 conn/s sustained)"

# the discard listener on the docker0 gateway: every spray conn completes
# cleanly so its conntrack entry lingers in TIME_WAIT (~120s). State check
# via ss (pgrep -f matches this command's own cmdline and never starts the
# listener — measured: spray ok=0 for 85K attempts); reuseaddr so a previous
# run's TIME_WAITs cannot block the bind. Two SEPARATE vm_exec_root calls:
# `A || B &` backgrounds the whole list and the wrapping subshell holds the
# ssh session's stdout open forever waiting on socat — vm_exec_root never
# returns (measured: run 3 hung here). The bare `nohup socat ... &` form
# redirects socat's stdout/stderr to a file, so nothing holds the session.
if ! vm_exec_root victim "ss -tln | grep -q '172.17.0.1:19998'"; then
  vm_exec_root victim "nohup socat TCP-LISTEN:19998,bind=172.17.0.1,reuseaddr,fork /dev/null >/tmp/rt-discard.log 2>&1 &" >/dev/null
fi
wait_for 30 "the discard listener is bound" vm_exec_root victim "ss -tln | grep -q '172.17.0.1:19998'"

# =============================================================================
# the storm
# =============================================================================

vm_exec victim "sudo docker cp /opt/xtcp2-redteam/bin/sockfill rt-attacker:/tmp/sockfill" >/dev/null
vm_exec victim "sudo docker exec rt-attacker sh -c 'nohup /tmp/sockfill -spray 172.17.0.1:19998 -sprayRate 700 -sprayDuration 240s -sprayWorkers 24 > /tmp/spray.log 2>&1 &'" >/dev/null

wait_for 120 "the conntrack table fills" vm_exec_root victim "test \$(cat /proc/sys/net/netfilter/nf_conntrack_count) -ge $((CT_MAX_PIN - 88))"
FULL_HITS="$(dmesg_full)"
FULL_COUNT="$(ct_count)"
echo "rt-11-6: table full: count=$FULL_COUNT/$(ct_max) dmesg_table_full=$FULL_HITS"
if [ "${FULL_HITS:-0}" -gt 0 ]; then
  ok "the storm exhausts the host table (nf_conntrack: table full x$FULL_HITS; count $FULL_COUNT/$CT_MAX_PIN)"
else
  not_ok "dmesg shows no 'table full' hits — the exhaustion did not happen; see evidence"
fi

# --- established delivery must keep flowing (its entry is allocated) ------
{
  a="$(catcher_lines)"
  sleep 6
  b="$(catcher_lines)"
  FULL_RATE=$((b - a))
}
if [ "$FULL_RATE" -gt 0 ]; then
  ok "established delivery flows through the full table ($FULL_RATE lines/6s — the spray's own conns amplify record volume)"
else
  not_ok "established delivery stalled with the table full — conntrack cannot kill established conns; see evidence"
fi
victim_still_reporting_tap

# --- the ops-view blind: fresh scrapes through docker-proxy die ------------
# A single sample races the spray's own slot churn (a sprayed conn dying
# frees an entry for the next SYN — one 401 sample with the table pinned
# full is slot churn, not a refuted premise): poll for the blind shape within
# a bound — the table-full state lasts the 240 s spray, so a 000 is in-window.
blind() { [ "$(proxy_code)" = "000" ]; }
if wait_for 30 "the ops view goes dark while records flow (fresh scrape via docker-proxy = 000: the proxy's backend leg needs a conntrack entry the full table cannot give — the daemon itself is fine)" blind; then
  :
else
  not_ok "fresh scrape through docker-proxy never 000ed in 30 s with the table full — the blindness premise did not reproduce; see evidence"
fi
if vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Running}}' | grep -q true"; then
  ok "the daemon stays up through the storm"
else
  not_ok "the daemon died under the storm — see evidence"
fi

# =============================================================================
# forced re-dial mid-storm (catcher restart) — the two-shape window
# =============================================================================

vm_exec_root victim "systemctl restart xtcp2-catcher" >/dev/null
sleep 25 # let the worker notice, drop the conn and redial against the full table
{
  a="$(catcher_lines)"
  sleep 6
  b="$(catcher_lines)"
  MID_RATE=$((b - a))
}
MID_SCRAPE="$(proxy_code)"
echo "rt-11-6: mid-storm re-dial window: catcher=$MID_RATE lines/6s scrape=$MID_SCRAPE (shape B heals through, shape A goes dark until drain)"
if vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.Running}}' | grep -q true"; then
  ok "the daemon survives the forced re-dial under a full table"
else
  not_ok "the daemon died on the re-dial — see evidence"
fi

# =============================================================================
# heal: stop the storm, restore the ceiling — NO restart allowed
# =============================================================================

ct_reset 262144
wait_for 90 "delivery heals without a restart" victim_still_reporting
H_POLLS="$(polls_issued)"
H_DIAL="$(dial_errors)"
H_DROPS="$(drops)"
H_RECONNECTS="$(reconnects)"
H_SCRAPE="$(proxy_code)"
H_STARTED="$(vm_exec victim "sudo docker inspect rt-xtcp2 --format '{{.State.StartedAt}}'")"
echo "rt-11-6: healed: polls=$B_POLLS->$H_POLLS dial_errors=$H_DIAL drops=$H_DROPS reconnects=$H_RECONNECTS scrape=$H_SCRAPE"

if [ "$H_STARTED" = "$B_STARTED" ]; then
  ok "no restart: the daemon process never bounced (StartedAt unchanged)"
else
  not_ok "the daemon restarted to heal — the storm won a restart; see evidence"
fi
if [ "$H_SCRAPE" = "200" ] || [ "$H_SCRAPE" = "401" ]; then
  ok "the scrape path heals ($H_SCRAPE)"
else
  not_ok "the scrape path never came back ($H_SCRAPE) — see evidence"
fi
# num_sub, not $(( )): empty when either read failed (num_cmp then fails
# closed), and it reads a counter >= 1e6 printed in exponent form.
POLLS_DELTA="$(num_sub "$H_POLLS" "$B_POLLS" || true)"
if num_cmp "$POLLS_DELTA" -ge 30; then
  ok "polls kept issuing through storm + dark window + heal (pollRequestCh +$POLLS_DELTA)"
else
  not_ok "polls stalled ($POLLS_DELTA over the window) — the storm froze the poller; see evidence"
fi

# --- the two-shape assert: counted outage or healed-through ------------------
if [ "$MID_RATE" -gt 0 ]; then
  ok "shape B: the re-dial healed THROUGH the storm ($MID_RATE lines/6s — the spray's own TIME_WAIT expiry leaks slots the redial can win)"
else
  if num_cmp "$H_DIAL" -gt 0 || num_cmp "$H_DROPS" -gt 0; then
    ok "shape A: the re-dial went dark until the drain, and the outage was COUNTED (Dial/error=$H_DIAL, dropped=$H_DROPS — bounded by the #352 queue)"
  else
    not_ok "silent stall: delivery dark mid-storm ($MID_RATE lines/6s) with zero Dial errors and zero drops — the pre-#339 world; see evidence"
  fi
fi
victim_still_reporting_tap

# --- teardown -----------------------------------------------------------------------

vm_exec_root victim "pkill -f 'TCP-LISTEN:19998'" >/dev/null 2>&1 || true
capture spray-log vm_exec victim "sudo docker exec rt-attacker tail -3 /tmp/spray.log" || true

# --- verdict ------------------------------------------------------------------------

# The conntrack exhaustion cannot stop xtcp2 reporting: established
# delivery is immune (its entry is allocated), the #352 queue worker bounds
# and counts any re-dial outage and heals on drain, and the poller never
# stops. What the storm CAN blind is the metrics path itself (a fresh
# scrape through docker-proxy needs a conntrack entry) — an ops finding,
# not a collection loss. The premise loses; file the scrape-path blind as
# the row's finding.
finish rt-11-6 BLOCKED
