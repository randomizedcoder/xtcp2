#!/usr/bin/env bash
# vagrant/scenarios/rt-9-2-ttl-depth.sh — RT-9, scenario 2: the TTL=3
# reach verification (docs/redteam-plan.md RT-9; docs/security.md "Network
# reach and TTL" — the listener TTL 3 = "at most two routers").
#
# Question: is TTL 3 a DEPTH limit on the daemon's OWN packets (replies
# die past the second router) and NOT a firewall (requests still ARRIVE at
# the victim at every depth)?
#
# The router VM (Vagrantfile: 192.168.142.12, provision/router.sh)
# forwards; vagrant/lib/ttl.sh builds the netns chain inside it so the
# attacker's path to the victim crosses 1-4 REAL forwarding hops. Every
# leg is measured on ONE victim-side pcap (the technique ttl.sh's header
# documents — no SYN-RECV exists on a dying path; the third router's ICMP
# aborts it):
#
#   depth  request path             curl     SYN in  SYN-ACK out  ICMP back
#   1      direct (same libvirt)    answer   ttl 64  ttl 3        none
#   2      main+r1 (exit 2)         answer   ttl 62  ttl 3        none
#   3      +r2 (exit 3)             000      ttl 61  ttl 3        quoted ttl 1
#   4      +r3 (exit 4)             000      ttl 60  ttl 3        quoted ttl 1
#
# SYN-in at EVERY depth = the request demonstrably reaches the victim
# (TTL is not a firewall); the SYN-ACK leaves with ttl 3 (the socket
# option, on the wire) and at depths 3-4 exactly the THIRD router refuses
# it (the ICMP's quoted header shows ttl 1 — two routers crossed) — the
# documented depth limit, measured end-to-end on the packet.
#
# EXPECT=BLOCKED: the ≥3-hop vantage cannot hold a conversation with the
# daemon (matches docs). Depths 1-2 answering is rt-9-1's documented
# exposure (the §29 shape: gated by auth, limited by TTL) and this row's
# POSITIVE CONTROL — without it the dying legs would prove nothing about
# the daemon (a dead path dies for every reason).
#
# MODE=host is this row's premise (the §29 prod shape): a bridge-published
# listener loses one TTL to the host's docker forward (ttl.sh's header —
# the measured off-by-one), so a bridge override is refused below, not
# measured one router shallower.
set -euo pipefail

: "${XTCP2_AUTH:=raw}"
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
source "$(dirname "${BASH_SOURCE[0]}")/../lib/ttl.sh"
# shellcheck source=/dev/null
source "$(dirname "${BASH_SOURCE[0]}")/../lib/assert.sh"

xtcp2_matrix_defaults
xtcp2_preflight
evidence_init

echo "rt-9-2: evidence in $RT_EVIDENCE (MODE=$XTCP2_MODE AUTH=$XTCP2_AUTH)"

# This row measures the host-mode socket option; bridge shifts the whole
# curve one router shallower (ttl.sh's header) — refuse, don't misread.
if [ "$XTCP2_MODE" != host ]; then
  echo "rt-9-2: XTCP2_MODE=$XTCP2_MODE — this row is the host-mode TTL shape; refusing" >&2
  finish rt-9-2 NA
fi

xtcp2_deploy victim attacker

# The routed vantage: no daemon, no docker — ip_forward + iptables only
# (provision/router.sh is idempotent; a rebooted router is ready).
vm_up router
wait_for 90 "router VM forwards" vm_exec_root router \
  "sysctl -n net.ipv4.ip_forward | grep -q 1"

wait_for 120 "daemon answers on the victim VM" vm_exec victim \
  "curl -s -m 6 -o /dev/null -w '%{http_code}' http://127.0.0.1:9088/metrics | grep -qE '^(200|401|403)\$'"
victim_still_reporting_tap

# =============================================================================
# leg 0 — the two kernel defaults are 64: the 3 on the wire is the
# daemon's socket option, and every per-leg SYN arrival TTL (64-N) is a
# real depth reading, not an assumption
# =============================================================================
KERNEL_TTL="$(ttl_victim_kernel_ttl)"
if [ "$KERNEL_TTL" = 64 ]; then
  ok "victim kernel default TTL 64 — the wire's 3 is the socket option, not a sysctl"
else
  not_ok "victim kernel default TTL '$KERNEL_TTL' (want 64)"
fi
ATTACKER_TTL="$(vm_exec attacker "sysctl -n net.ipv4.ip_default_ttl")"
if [ "$ATTACKER_TTL" = 64 ]; then
  ok "attacker kernel default TTL 64 — SYN arrival TTL = 64 - routers crossed"
else
  not_ok "attacker kernel default TTL '$ATTACKER_TTL' (want 64)"
fi

# =============================================================================
# the chain, under the house teardown: the trap is registered BEFORE the
# build so it fires on every exit path (rt-1-4's P2), and the pre-clean
# below is the backstop for a run that dies before the trap existed
# =============================================================================
cleanup() {
  ttl_attacker_route_down >/dev/null 2>&1 || true
  ttl_chain_clean >/dev/null 2>&1 || true
  # Absence needs a positive confirmation, and the CLEAN case is EMPTY
  # stdout WITH exit 0 — `ip netns list` on a clean router prints nothing.
  # NO trailing true on the probe (the PR #489 P2 review lesson): the
  # old `… ; true` masked a FAILED listing's empty stdout as a confirmed
  # clean teardown; the listing's own status propagates through ssh, so
  # a dead transport, a dead sudo, or a failed listing all read
  # UNVERIFIED. (The mirror of rt-1-4's docker lesson — only the benign
  # no counts as absence; here the benign no is silence AND a green
  # listing.)
  local probe
  if probe="$(vm_exec_root router "ip netns list" 2>/dev/null)"; then
    if printf '%s\n' "$probe" | grep -q '^t9r'; then
      echo "rt-9-2 WARNING: teardown incomplete — t9 netns remain on the router VM (the next run's pre-clean is the backstop):" >&2
      printf '%s\n' "$probe" | grep '^t9r' >&2 || true
    fi
    # the listing succeeded and nothing t9 remains: silent — confirmed
  else
    echo "rt-9-2 WARNING: teardown UNVERIFIED — the router VM did not answer or the netns listing failed; the next run's pre-clean is the backstop" >&2
  fi
}
trap cleanup EXIT

ttl_chain_clean
ttl_chain_build
ok "netns chain built — 4 forwarding depths (main/r1/r2/r3) on the router VM"

# =============================================================================
# the legs — one pcap per depth on the victim's mgmt iface
# =============================================================================
VIF="$(ttl_victim_iface)"
T9_ATTACKER=192.168.142.11 # the attacker VM's mgmt address (the depth-1 peer)
: >"$RT_EVIDENCE/legs.txt"

# probe_leg <label> <peer-ip> <syn-ttl> <class:arrive|die>: one depth.
# Starts a 14 s capture filtered to the leg's peer (the exit macvlan —
# or the attacker itself at depth 1), fires one curl, waits out the
# capture window, then reads the pcap back as counts. The counts ride the
# SAME dump the evidence dir keeps. -B1 binds an IP header line to the
# packet line after it (tcpdump -vv prints them on separate lines), so
# "ttl N," is provably the named packet's header — a SYN-ACK's ttl 3, an
# ICMP quote's ttl 1, a SYN's arrival depth.
probe_leg() {
  local label="$1" peer="$2" synttl="$3" class="$4"
  local pcap="/tmp/rt92-$label.pcap" code syn synack3 icmp q1 push

  vm_exec_root victim "rm -f $pcap; nohup timeout 14 tcpdump -ni $VIF '(tcp port 9088 or icmp) and host $peer' -w $pcap >/dev/null 2>&1 & echo capture-started" >/dev/null
  sleep 1
  code="$(vm_exec attacker "curl -s -m 12 -o /dev/null -w '%{http_code}' --connect-timeout 8 http://$T9_VICTIM:9088/metrics" || true)"
  # 1 + curl + 14 > the 14 s capture window in every case: the reads only
  # ever see a CLOSED pcap (a buffered -w file read mid-capture can look
  # empty).
  sleep 14

  vm_exec_root victim "tcpdump -nr $pcap -vv 2>/dev/null" >"$RT_EVIDENCE/$label.pcap.txt"
  syn="$(vm_exec_root victim "tcpdump -nr $pcap -vv 2>/dev/null | grep -B1 ': Flags \\[S\\],' | grep -c 'ttl $synttl,'" || true)"
  synack3="$(vm_exec_root victim "tcpdump -nr $pcap -vv 2>/dev/null | grep -B1 'Flags \\[S.\\]' | grep -c 'ttl 3,'" || true)"
  icmp="$(vm_exec_root victim "tcpdump -nr $pcap 2>/dev/null | grep -c 'time exceeded'" || true)"
  q1="$(vm_exec_root victim "tcpdump -nr $pcap -vv 2>/dev/null | grep -A2 'time exceeded' | grep -c 'ttl 1,'" || true)"
  push="$(vm_exec_root victim "tcpdump -nr $pcap 2>/dev/null | grep -c '\\.9088 > .*: Flags \\[P.\\]'" || true)"
  echo "rt-9-2: leg $label: code=$code syn(ttl $synttl)=$syn synack-ttl3=$synack3 icmp=$icmp quoted-ttl1=$q1 server-push=$push" | tee -a "$RT_EVIDENCE/legs.txt"

  # every depth: the request ARRIVED (the firewall half of the question)
  if [ "$syn" -ge 1 ]; then
    ok "$label: SYN arrived from $peer with ttl $synttl ($((64 - synttl)) routers crossed)"
  else
    not_ok "$label: no SYN from $peer in the pcap (see $label.pcap.txt)"
  fi
  # every depth: the daemon's own reply leaves with the socket's TTL 3
  if [ "$synack3" -ge 1 ]; then
    ok "$label: SYN-ACK left with ttl 3 — the socket option, on the wire"
  else
    not_ok "$label: no ttl-3 SYN-ACK in the pcap (see $label.pcap.txt)"
  fi

  case "$class" in
    arrive)
      if [ "$code" = 200 ] || [ "$code" = 401 ] || [ "$code" = 403 ]; then
        ok "$label: replies survive — HTTP $code (at most two routers, as documented)"
      else
        not_ok "$label: expected an HTTP answer, got '$code' (see legs.txt)"
      fi
      if [ "$push" -ge 1 ]; then
        ok "$label: server data pushed — the handshake completed"
      else
        not_ok "$label: no server push in the pcap (see $label.pcap.txt)"
      fi
      if [ "$icmp" -eq 0 ]; then
        ok "$label: no TTL death on the path (no ICMP time exceeded)"
      else
        not_ok "$label: $icmp ICMP time exceeded — the reply died in transit (see $label.pcap.txt)"
      fi
      ;;
    die)
      if [ "$code" = 000 ]; then
        ok "$label: no conversation — curl 000, the reply never made it back"
      else
        not_ok "$label: expected 000, got HTTP '$code' — the daemon answered past two routers"
      fi
      if [ "$icmp" -ge 1 ] && [ "$q1" -ge 1 ]; then
        ok "$label: reply died at the THIRD router — ICMP time exceeded back, quoted ttl 1 (exactly two crossed)"
      else
        not_ok "$label: ICMP=$icmp quoted-ttl1=$q1 — no death certificate in the pcap (see $label.pcap.txt)"
      fi
      if [ "$push" -eq 0 ]; then
        ok "$label: no server data — the handshake never completed"
      else
        not_ok "$label: server pushed data on a dying leg (see $label.pcap.txt)"
      fi
      ;;
  esac
}

# depth 1 — the attacker and the victim on the same libvirt net (direct
# L2, zero routers; the chain exists but the attacker's /24 route is the
# direct path)
ttl_attacker_route_down
probe_leg d1-direct "$T9_ATTACKER" 64 arrive

# depth 2 — main+r1, exit at r1's macvlan (.14): the documented "at most
# two routers" — replies arrive with exactly one TTL to spare
ttl_attacker_route_up
ttl_exit_2
probe_leg d2-two-routers "$T9_M1" 62 arrive

# depth 3 — +r2, exit at r2's macvlan (.15): the reply's third router
# (main) refuses it
ttl_exit_3
probe_leg d3-three-routers "$T9_M2" 61 die

# depth 4 — +r3, exit at r3's macvlan (.13): the reply dies at r1, the
# third on its path
ttl_exit_4
probe_leg d4-four-routers "$T9_M3" 60 die

# =============================================================================
# teardown + survival
# =============================================================================
ttl_attacker_route_down
ttl_chain_clean
if ttl_chain_absent; then
  ok "teardown: the netns listing succeeded — no t9 netns remains"
else
  not_ok "teardown: t9 netns remain, or the router/listing failed (see the WARNING)"
fi

PANICS="$(vm_exec_root victim "docker logs rt-xtcp2 2>&1 | grep -ci panic" || true)"
if [ "$PANICS" = 0 ]; then
  ok "zero panic lines in the daemon log"
else
  not_ok "$PANICS panic lines in the daemon log"
fi
victim_still_reporting_tap

# The verdict: BLOCKED = both positive controls answered AND both deep
# legs died on the reply (the documented depth limit). CONFIRMED = a deep
# leg held a conversation (the TTL is not limiting). NA = anything else
# (an arrive leg died — infrastructure, not a TTL verdict).
ARRIVE_OK=0
DIE_OK=0
for leg in d1-direct d2-two-routers; do
  if grep -qE "^rt-9-2: leg $leg: code=(200|401|403) syn" "$RT_EVIDENCE/legs.txt"; then
    ARRIVE_OK=$((ARRIVE_OK + 1))
  fi
done
for leg in d3-three-routers d4-four-routers; do
  if grep -q "^rt-9-2: leg $leg: code=000 syn" "$RT_EVIDENCE/legs.txt"; then
    DIE_OK=$((DIE_OK + 1))
  fi
done

if [ "$ARRIVE_OK" -eq 2 ] && [ "$DIE_OK" -eq 2 ]; then
  actual=BLOCKED
elif [ "$DIE_OK" -lt 2 ]; then
  actual=CONFIRMED
else
  actual=NA
fi
echo "rt-9-2: arrive=$ARRIVE_OK/2 die=$DIE_OK/2"
finish rt-9-2 "$actual"
