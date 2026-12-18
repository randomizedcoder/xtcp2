# shellcheck shell=bash
# vagrant/lib/hostile-netns.sh — the RT-8 hostile-netns builder (task 7.1,
# docs/redteam-implementation.md; the plan's rt-8-1 row).
#
# One pathological namespace, built stage by stage — the privileged
# co-tenant's position (rt-11-11's precedent: the harness drives host-side
# tools, the tenant-with-deployment-rights shape). Every function is a
# HOST-side wrapper: one vm_exec_root per stage, the loops live in the remote
# string (few round trips), the per-stage exit is `ip`'s own nonzero on a
# partial build. Sizes are parameters with the plan row's defaults; every
# builder prints the number of things it built so the scenario can assert
# the fixture is real before measuring the daemon against it.
#
# Requirements: sourced AFTER lib/ssh.sh (vm_exec_root) by the calling
# scenario. The target VM needs `ip` (iproute2) — the victim provision
# already ships it.
#
# Quoting: the pattern is rt-11-11's — the remote string is one argument;
# \$i stays literal for the remote shell, $COUNT expands host-side, and the
# `printf %0NNNd` padding runs on the VM. The 15-char IFNAMSIZ budget is
# the ifname stress itself: "h8"+13 digits, "h8p"+12 digits — both exactly
# 15, the maximum the kernel accepts.
#
# ONE LINE PER REMOTE STRING (found live, 2026-12-17): the victim's vagrant
# shell is /bin/sh (dash), and vm_exec_root's `printf %q` emits the $'...'
# ANSI-C form for any string with a NEWLINE — dash does not decode ANSI-C
# quoting, so a multiline remote script arrives at `bash -c` with literal
# `\n` and a leading `$` ("bash: -c: line 1: `$n=0; for i in …"). A
# single-line string makes %q emit plain backslash-escaping, which sh
# parses fine — every remote loop below is semicolon-joined, one line.
#
# NOTE (measured, not guessed — re-verify on a kernel change): a /31 dst
# with an even last octet is a legal unicast route; IPv6 addrlabels take
# one entry per unique prefix (the kernel's table, not ours, bounds the
# count — the scenario asserts a FLOOR, not the ask); the VLAN chain
# nests one layer per ip link add and the kernel bounds the depth (32
# nesting — bind, §7.1, before assuming).

hostile_netns_ensure() { # hostile_netns_ensure <netns> — idempotent
  vm_exec_root victim "ip netns add $1 2>/dev/null || true; ip netns exec $1 true && echo ok" || return 1
}

hostile_veth_forest() { # hostile_veth_forest <netns> <interfaces> [iface-count]
  # <interfaces> veth ENDPOINTS (pairs = interfaces/2), each named to the full
  # IFNAMSIZ 15 chars, all UP. Prints the endpoint count built.
  local ns="$1" count="${2:-500}" built
  built="$(vm_exec_root victim "n=0; for i in \$(seq 0 \$(( ($count+1)/2-1 ))); do a=\$(printf 'h8%013d' \$i); b=\$(printf 'h8p%012d' \$i); ip -n $ns link add \"\$a\" type veth peer name \"\$b\" 2>/dev/null || continue; ip -n $ns link set \"\$a\" up 2>/dev/null; ip -n $ns link set \"\$b\" up 2>/dev/null; n=\$(( n+2 )); done; echo \$n" || return 1)"
  [ -n "$built" ] && echo "$built"
}

hostile_ipv6_labels() { # hostile_ipv6_labels <netns> [count]
  # One addrlabel per unique 2001:db8:<i/256>:<i%256>::/64 (the mask must
  # hold: bits past /64 in the 4th group would be nonzero and the kernel
  # rejects the label), label = i. Prints the count the kernel accepted
  # (the table is the kernel's, the ask is ours).
  local ns="$1" count="${2:-1000}" built
  built="$(vm_exec_root victim "n=0; for i in \$(seq 1 $count); do ip -n $ns -6 addrlabel add prefix 2001:db8:\$(( i/256 )):\$(( i%256 ))::/64 label \$i 2>/dev/null && n=\$(( n+1 )); done; echo \$n" || return 1)"
  [ -n "$built" ] && echo "$built"
}

hostile_routes() { # hostile_routes <netns> <count> <dev>
  # <count> /31 routes off one veth, one ip -force -batch (10k in one go —
  # the batch is the parser's worst case, not 10k round trips). Prints the
  # lines the batch accepted.
  local ns="$1" count="${2:-10000}" dev="$3" built
  [ -n "$dev" ] || return 1
  built="$(vm_exec_root victim "for i in \$(seq 0 $(( count-1 ))); do echo \"route add 198.18.\$(( i/128 )).\$(( (i%128)*2 ))/31 dev $dev\"; done | ip -n $ns -force -batch - >/dev/null 2>&1; ip -n $ns route show | wc -l" || return 1)"
  [ -n "$built" ] && echo "$built"
}

hostile_vlan_stack() { # hostile_vlan_stack <netns> <base> [depth] [macvlans]
  # A <depth>-deep VLAN chain on <base>, each layer UP, then <macvlans>
  # macvlans on <base> — NOT on the tip: the kernel's netdev nesting is
  # capped at EIGHT devices deep (MEASURED: 'RTNETLINK answers: Too many
  # links' at the 8th layer — the plan's original 16-deep ask is impossible
  # on this kernel), so a 7-deep chain leaves no upper headroom on the
  # deepest link; the base takes the fan (a lower may carry many uppers —
  # the workhorse wears the chain's first link AND the fan). Prints
  # "vlan.macvlan" counts. The chain's names are SHORT (h8v.<i>, h8m<i>):
  # the 15-char IFNAMSIZ budget is spent by <base> itself, and a name
  # derived from it (base+"."+i = 17) is EINVAL — the first verification's
  # 0.0. The link UNDER the chain is the workhorse; the chain's own names
  # are what the parser sees.
  local ns="$1" base="$2" depth="${3:-7}" macs="${4:-32}" out
  out="$(vm_exec_root victim "v=0; last=$base; for i in \$(seq 1 $depth); do nx=h8v.\$i; ip -n $ns link add link \"\$last\" name \"\$nx\" type vlan id \$i 2>/dev/null || break; ip -n $ns link set \"\$nx\" up 2>/dev/null; last=\$nx; v=\$(( v+1 )); done; m=0; for i in \$(seq 1 $macs); do ip -n $ns link add link $base name h8m\$i type macvlan 2>/dev/null || break; ip -n $ns link set h8m\$i up 2>/dev/null; m=\$(( m+1 )); done; echo \$v.\$m" || return 1)"
  [ -n "$out" ] && echo "$out"
}

hostile_rtnl_noise() { # hostile_rtnl_noise <netns> <dev> <seconds> <addr> <marker>
  # A bounded flap+addr churn loop under one <marker> — the rtnl multicast
  # the daemon's per-ns link dumps race against. Returns immediately (the
  # noise runs in the VM); the `: $marker` prefix embeds the marker in the
  # child's cmdline so hostile_noise_stop's pkill -f finds it; <seconds>
  # bounds the loop itself, so a teardown that misses the pkill still
  # self-stops. vm_exec_root is already root (sudo bash -c).
  local ns="$1" dev="$2" secs="$3" addr="$4" marker="$5"
  vm_exec_root victim "nohup timeout $secs sh -c ': $marker; while :; do ip -n $ns link set $dev down 2>/dev/null; ip -n $ns link set $dev up 2>/dev/null; ip -n $ns addr add $addr dev $dev 2>/dev/null; ip -n $ns addr del $addr dev $dev 2>/dev/null; done' >/dev/null 2>&1 & echo $marker" || return 1
}

hostile_noise_stop() { # hostile_noise_stop <marker>
  # The bracket trick is load-bearing: the remote `bash -c` wrapper carries
  # the marker in its own cmdline, so a plain -f match kills the wrapper
  # shell mid-command (ssh exits nonzero, set -e kills the scenario — the
  # second verification run died exactly here). "[m]arker" matches the
  # noise loop's cmdline but never the wrapper's own "[m]arker" text.
  local marker="$1"
  vm_exec_root victim "pkill -f '[${marker%"${marker#?}"}]${marker#?}' >/dev/null 2>&1 || true; echo stopped" || return 0
}

hostile_netns_teardown() { # hostile_netns_teardown <netns> [marker]
  local marker="${2:-nomarkernomatch}"
  vm_exec_root victim "pkill -f '[${marker%"${marker#?}"}]${marker#?}' >/dev/null 2>&1 || true; ip netns del $1 2>/dev/null || true; echo ok" || return 0
}
