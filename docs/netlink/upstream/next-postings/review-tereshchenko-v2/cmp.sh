#!/bin/sh
# cmp.sh TREE : run under unshare -rn
T=$1; tc=$T/tc/tc; ip=$T/ip/ip
$ip link set lo up
q() { $tc qdisc del dev lo root 2>/dev/null; out=$($tc qdisc add dev lo root $* 2>&1); rc=$?; echo "rc=$rc | $(echo "$out" | head -1) | $($tc qdisc show dev lo | head -1 | grep -o 'lat [^ ]*\|burst [^ ]*' | tr '\n' ' ')   <= $*"; }
h() { $tc qdisc del dev lo root 2>/dev/null; $tc qdisc add dev lo root handle 1: hfsc; out=$($tc class add dev lo parent 1: classid 1:1 hfsc $* 2>&1); rc=$?; echo "rc=$rc | $(echo "$out" | head -1) | $($tc class show dev lo | grep -o 'm1.*' | head -1)   <= hfsc $*"; }
e() { out=$($ip link add t1 type ip6tnl remote 2001:db8::1 local 2001:db8::2 $* 2>&1); rc=$?; echo "rc=$rc | $out | $($ip -d link show t1 2>/dev/null | grep -o 'encaplimit [0-9a-z]*')   <= ip6tnl $*"; $ip link del t1 2>/dev/null; }
e encaplimit 300
e encaplimit x
e encaplimit 255
e encaplimit none
q tbf rate 4gbit burst 10k latency 8s
q tbf rate 4gbit burst 10k latency 9s
q tbf rate 100gbit burst 10k latency 1s
q tbf rate 100gbit burst 5gb limit 10k
q tbf rate 1kbit burst 10k limit 1mb
h rt rate 0
h rt umax 0 dmax 10ms rate 0
h sc rate 1bit
h sc umax 1500b dmax 0 rate 0
h sc umax 1500b dmax 10ms rate 0bit
h sc umax 10kb dmax 100ms rate 1mbit
h rt umax 5000 dmax 100ms rate 100mbit
h sc umax 4295b dmax 1us rate 1mbit
h rt umax 100000 dmax 1us rate 1mbit
