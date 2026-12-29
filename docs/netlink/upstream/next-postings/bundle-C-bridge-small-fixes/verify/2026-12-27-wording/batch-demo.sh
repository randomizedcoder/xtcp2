#!/bin/sh
# batch-demo.sh TREE: "vlan show" then "vlan tunnelshow" in one bridge -s -batch
T="${1:?tree}"; export BR="$T/bridge/bridge" IP="$T/ip/ip" ASAN_OPTIONS=detect_leaks=0
unshare -Urmn sh -c '
$IP link add br0 type bridge vlan_filtering 1
$IP link add vx0 type vxlan dstport 4789 external
$IP link set vx0 master br0
$BR link set dev vx0 vlan_tunnel on
$BR vlan add dev vx0 vid 10
$BR vlan add dev vx0 vid 10 tunnel_info id 100
printf "%s\n" "vlan show dev vx0" "vlan tunnelshow dev vx0" | $BR -s -batch - 2>/tmp/bd.err
echo "rc=$?"; echo "stderr lines: $(wc -l < /tmp/bd.err)"; grep "runtime error" /tmp/bd.err | sed "s/^[^ ]*\///" | sort | uniq -c
'
