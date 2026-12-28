#!/bin/sh
# mst-demo.sh TREE: MST on, d0 in no VLAN, d1 in VLAN 10
T="${1:?tree}"; export BR="$T/bridge/bridge" IP="$T/ip/ip" ASAN_OPTIONS=detect_leaks=0
unshare -Urmn sh -c '
set -x
$IP link add br0 type bridge vlan_filtering 1 vlan_default_pvid 0 mst_enabled 1
$IP link add d0 type dummy
$IP link add d1 type dummy
$IP link set d0 master br0
$IP link set d1 master br0
$BR vlan add dev d1 vid 10
$BR mst show
echo "rc=$?"
'
