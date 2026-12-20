# shellcheck shell=bash
# vagrant/lib/ttl.sh — RT-9's routed-vantage helpers (task 7.6,
# docs/redteam-implementation.md; the plan's rt-9-2 row).
#
# The ROUTER VM (Vagrantfile: 192.168.142.12, provision/router.sh) forwards;
# this lib builds the netns chain inside it that puts the attacker's path to
# the victim at a CHOSEN forwarding depth:
#
#   attacker(.11) --ens--> [main .12] --t9a0/1--> [t9r1] --t9b0/1--> [t9r2]
#                                        |t9m1(.14)        |t9m2(.15)   --t9c0/1--> [t9r3]
#                                                                                     |t9m3(.13)
#
#   Every netns also owns a macvlan on the router's mgmt interface — but
#   pinned to a /32 (an L2 presence for ONE address: .14/.15/.13), never
#   the whole /24 — plus a MASQUERADE rule on it. The /32 matters: a /24
#   would put the entire victim subnet on-link in EVERY netns, and each
#   netns would then L2-shortcut any /24 address straight out its own
#   macvlan, skipping the routers above it (measured live: the 3- and
#   4-hop legs both collapsed to 2 hops — the de-NAT'd reply (dst .11)
#   hit r1's on-link /24 route and jumped straight out t9m1, never
#   reaching main). With /32s the only on-link address a netns can reach
#   is its own, so a request exiting at depth N arrives at the victim FROM
#   the macvlan's address and the reply is carried back UP the chain to
#   the attacker, crossing the same N routers again. Without the SNAT the
#   victim would answer the attacker's own /24 address directly at L2 and
#   the reply would never touch the chain.
#
#   exit 2 (ttl_exit_2): r1 routes the victim out t9m1 → the request
#        crosses main+r1, the reply crosses r1+main — 2 forwarding hops,
#        the documented "at most two routers" — replies SURVIVE TTL 3.
#   exit 3 (ttl_exit_3): r1 forwards down, r2 exits t9m2 → 3 hops each
#        way; the reply's TTL hits 0 at the third router — dies.
#   exit 4 (ttl_exit_4): r2 forwards down too, r3 exits t9m3 → 4 hops each
#        way — dies at the third router (the plan's "at 4 hops (routed)").
#
# The victim never needs a route (every reply's destination — the macvlan —
# is same-/24) and the daemon is untouched: what is under test is the
# listener socket's TTL 3 (docs/security.md "Network reach and TTL"), the
# victim's kernel default (64) asserted separately so the 3 is provably
# the socket option, not a sysctl.
#
# Requirements: sourced AFTER lib/ssh.sh (vm_exec_root) by the calling
# scenario. The router needs `ip` (iproute2, in the cloud image) and
# `iptables` (router.sh installs it) with ip_forward on.
#
# Quoting: hostile-netns.sh's pattern — vm_exec_root runs bash -c, and the
# remote string stays ONE line (printf %q of a newline-bearing string is
# the $'…' form, which not every sudo/sh pair decodes); \$var stays literal
# for the remote shell, host-side $VARS expand before the send.
#
# The veth/macvlan/netns names carry the t9 marker, so a stale chain from a
# died run is fully covered by `ip netns del` of the three namespaces (a
# deleted netns takes its interfaces — and their veth peers — with it).
#
# A partial BUILD fails loudly: each stage is a && chain, so ip's own
# nonzero propagates and the scenario dies before measuring against a
# half-built path.
#
# THE EVIDENCE TECHNIQUE (measured 2026-12-20, rt-9-2's live runs): there
# is NO `ss`/SYN-RECV leg on a dying path — and the reason is itself the
# depth proof. The daemon's SYN-ACK leaves with TTL 3, crosses exactly two
# routers, and the third answers ICMP time exceeded; that ICMP reaches the
# victim's kernel and ABORTS the request socket on arrival, so every
# retransmitted SYN builds a fresh one (the SYN-ACK ISNs churn and no
# sampling window catches a socket — 40 reads at 0.2 s saw none). A
# CONTROLLED dying handshake (iptables OUTPUT drop — no ICMP ever returns)
# holds a perfectly ordinary 63 s SYN-RECV in /proc/net/tcp6: the socket is
# not special, the path is. So the request-arrived/reply-died evidence is
# ONE pcap on the victim, three packets: the SYN IN from the leg's exit
# macvlan (its arrival TTL names the request's depth: 64-N), the SYN-ACK
# OUT with ttl 3 (the socket option, on the wire), and the ICMP time
# exceeded BACK whose QUOTED header shows ttl 1 — the reply had crossed
# exactly two routers when the third refused it (the quote is the
# pre-decrement value). The ICMP is MASQUERADE'd through the exit netns
# on the way back, so its SOURCE is the leg's own macvlan (.15 at exit 3,
# .13 at exit 4).
#
# BRIDGE-MODE OFF-BY-ONE (measured, recorded in the findings): a
# bridge-published listener loses one TTL to the host's docker forward —
# the daemon's SYN-ACK leaves the container with 3, the host emits it with
# 2, and the whole depth curve reads one router shallower (the documented
# "two routers" would die at one). The row measures MODE=host (the §29
# prod shape), where the on-wire TTL is exactly the socket option.

T9_VICTIM=192.168.142.10
T9_ROUTER=192.168.142.12
T9_M1=192.168.142.14 # r1's macvlan — the 2-hop exit
T9_M2=192.168.142.15 # r2's macvlan — the 3-hop exit
T9_M3=192.168.142.13 # r3's macvlan — the 4-hop exit

ttl_router_iface() { # prints the router's interface on 192.168.142.0/24
  vm_exec_root router "ip -br addr show | awk '\$3 ~ /^192\\.168\\.142\\./ {print \$1; ok=1; exit} END {exit ok?0:1}'"
}

ttl_chain_clean() { # remove a stale chain (idempotent; also the teardown)
  vm_exec_root router "ip netns del t9r1 2>/dev/null; ip netns del t9r2 2>/dev/null; ip netns del t9r3 2>/dev/null; true"
}

ttl_chain_absent() { # true iff the netns LISTING SUCCEEDED and no t9
  # netns remains. No trailing true (the PR #489 P2 review lesson:
  # `… ; true` masked a FAILED listing's empty stdout as a confirmed
  # clean teardown) — `ip netns list`'s own status propagates through
  # ssh, so a dead transport (255), a dead sudo, or a failed listing
  # all read as not-absent. The CLEAN case is empty stdout WITH exit 0
  # (rt-9-2's first run misread that as "did not answer" before the
  # transport signal was added — the two fixes together: absence needs
  # a successful listing, and success needs the listing's own status).
  local out
  out="$(vm_exec_root router "ip netns list" 2>/dev/null)" || return 1
  ! printf '%s\n' "$out" | grep -q '^t9r'
}

ttl_netns_forward() { # ttl_netns_forward <netns> — on + rp_filter off
  vm_exec_root router "ip netns exec $1 sysctl -qw net.ipv4.ip_forward=1 net.ipv4.conf.all.rp_filter=0 net.ipv4.conf.default.rp_filter=0"
}

ttl_macvlan() { # ttl_macvlan <netns> <name> <iface> <ip> — macvlan on the
  # mgmt iface, pinned /32, + SNAT. The /32 (the header's measured
  # lesson): the netns is on-link for exactly one address — its own —
  # so its /24-wide peers are reachable only by going up the chain; the
  # exit-2/3/4 routes below add the victim's /32 dev-scope explicitly
  # when the netns is the exit.
  vm_exec_root router "ip link add $2 link $3 type macvlan mode bridge && ip link set $2 netns $1 && ip netns exec $1 ip link set $2 up && ip netns exec $1 ip addr add $4/32 dev $2 && ip netns exec $1 iptables -t nat -A POSTROUTING -o $2 -j MASQUERADE"
}

ttl_chain_build() { # the full chain, left in the 2-hop exit mode
  local iface
  iface="$(ttl_router_iface)" || return 1

  # main <-> r1: veth t9a0/t9a1, main's route toward the chain.
  vm_exec_root router "ip netns add t9r1 && ip link add t9a0 type veth peer name t9a1 && ip link set t9a0 up && ip addr add 10.12.0.1/30 dev t9a0 && ip link set t9a1 netns t9r1 && ip route replace $T9_VICTIM/32 via 10.12.0.2 && ip netns exec t9r1 ip link set lo up && ip netns exec t9r1 ip link set t9a1 up && ip netns exec t9r1 ip addr add 10.12.0.2/30 dev t9a1 && ip netns exec t9r1 ip route replace default via 10.12.0.1" || return 1
  ttl_netns_forward t9r1 || return 1
  ttl_macvlan t9r1 t9m1 "$iface" "$T9_M1" || return 1

  # r1 <-> r2: veth t9b0/t9b1 (t9b0 in r1, t9b1 in r2).
  vm_exec_root router "ip netns add t9r2 && ip link add t9b0 type veth peer name t9b1 && ip link set t9b0 netns t9r1 && ip link set t9b1 netns t9r2 && ip netns exec t9r1 ip link set t9b0 up && ip netns exec t9r1 ip addr add 10.23.0.1/30 dev t9b0 && ip netns exec t9r2 ip link set lo up && ip netns exec t9r2 ip link set t9b1 up && ip netns exec t9r2 ip addr add 10.23.0.2/30 dev t9b1 && ip netns exec t9r2 ip route replace default via 10.23.0.1" || return 1
  ttl_netns_forward t9r2 || return 1
  ttl_macvlan t9r2 t9m2 "$iface" "$T9_M2" || return 1

  # r2 <-> r3: veth t9c0/t9c1 (t9c0 in r2, t9c1 in r3).
  vm_exec_root router "ip netns add t9r3 && ip link add t9c0 type veth peer name t9c1 && ip link set t9c0 netns t9r2 && ip link set t9c1 netns t9r3 && ip netns exec t9r2 ip link set t9c0 up && ip netns exec t9r2 ip addr add 10.34.0.1/30 dev t9c0 && ip netns exec t9r3 ip link set lo up && ip netns exec t9r3 ip link set t9c1 up && ip netns exec t9r3 ip addr add 10.34.0.2/30 dev t9c1 && ip netns exec t9r3 ip route replace default via 10.34.0.1" || return 1
  ttl_netns_forward t9r3 || return 1
  ttl_macvlan t9r3 t9m3 "$iface" "$T9_M3" || return 1

  # The deepest exits are installed for good (r3 always exits at t9m3; r2
  # exits at t9m2 unless told down); the flips below only steer r1/r2.
  vm_exec_root router "ip netns exec t9r3 ip route replace $T9_VICTIM/32 dev t9m3 && ip netns exec t9r2 ip route replace $T9_VICTIM/32 dev t9m2" || return 1
  ttl_exit_2
}

ttl_exit_2() { # r1 answers the victim at L2 — request/reply cross 2 routers
  # (the dev-scope /32 route: with the macvlan's own address /32, the
  # victim's /32 is the ONLY other on-link address this netns has)
  vm_exec_root router "ip netns exec t9r1 ip route replace $T9_VICTIM/32 dev t9m1"
}

ttl_exit_3() { # r1 forwards down; r2 answers — 3 routers each way
  vm_exec_root router "ip netns exec t9r1 ip route replace $T9_VICTIM/32 via 10.23.0.2 && ip netns exec t9r2 ip route replace $T9_VICTIM/32 dev t9m2"
}

ttl_exit_4() { # r1 and r2 forward down; r3 answers — 4 routers each way
  vm_exec_root router "ip netns exec t9r1 ip route replace $T9_VICTIM/32 via 10.23.0.2 && ip netns exec t9r2 ip route replace $T9_VICTIM/32 via 10.34.0.2 && ip netns exec t9r3 ip route replace $T9_VICTIM/32 dev t9m3"
}

ttl_attacker_route_up() { # send the victim's traffic via the router
  vm_exec_root attacker "ip route replace $T9_VICTIM/32 via $T9_ROUTER"
}

ttl_attacker_route_down() { # restore the direct /24 path (idempotent)
  vm_exec_root attacker "ip route del $T9_VICTIM/32 via $T9_ROUTER 2>/dev/null || ip route del $T9_VICTIM/32 2>/dev/null || true"
}

ttl_victim_kernel_ttl() { # prints the victim's kernel default TTL (64: the
  # listener's 3 is the socket option, not a sysctl)
  vm_exec_root victim "sysctl -n net.ipv4.ip_default_ttl"
}

ttl_victim_iface() { # prints the victim's interface on 192.168.142.0/24
  # (the pcap leg's capture iface — same shape as ttl_router_iface)
  vm_exec_root victim "ip -br addr show | awk '\$3 ~ /^192\\.168\\.142\\./ {print \$1; ok=1; exit} END {exit ok?0:1}'"
}

# (ttl_synrecv_from is GONE — measured dead end, see the header's THE
# EVIDENCE TECHNIQUE: the third router's ICMP aborts the request socket
# faster than any sampling can see it, so `ss` shows nothing on a dying
# path. The pcap carries the same proof — better: it names the depth.)
