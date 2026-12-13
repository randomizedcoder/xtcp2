#!/bin/sh
# cmd.sh TREE: real commands, run under unshare -rn
T=$1; ip=$T/ip/ip
$ip link set lo up
run() { desc=$1; shift; out=$("$@" 2>&1); echo "[$desc] rc $?: $out"; }
run "u64 -1: bridge mcast_membership_interval" $ip link add br0 type bridge mcast_membership_interval -1
$ip -d link show br0 2>/dev/null | grep -o 'mcast_membership_interval [0-9]*'
$ip link del br0 2>/dev/null
run "u64 5: bridge mcast_membership_interval" $ip link add br0 type bridge mcast_membership_interval 500
$ip -d link show br0 2>/dev/null | grep -o 'mcast_membership_interval [0-9]*'
$ip link del br0 2>/dev/null
run "u32 wrap: hmac -18446744073709551611" $ip -6 route add 2001:db8:5::/64 dev lo encap seg6 mode encap segs 2001:db8::1 hmac -18446744073709551611
$ip -6 route show 2001:db8:5::/64 | grep -o 'hmac [0-9A-Fa-fx]*'
$ip -6 route flush 2001:db8:5::/64 2>/dev/null
run "u32 -1: mtu" $ip link set lo mtu -1
run "u32 ok: mtu 1500" $ip link set lo mtu 1500
run "s32 still takes a minus: bclim -1" $ip link add mv0 link lo type macvlan mode bridge bclim -1
run "addr lifetime forever" $ip addr add 192.0.2.1/24 dev lo valid_lft forever
