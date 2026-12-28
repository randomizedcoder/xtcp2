#!/bin/sh
# run.sh TREE TESTDIR : the commands of the two commit messages, then the two testsuite files
IP=$1/ip/ip; BRIDGE=$1/bridge/bridge; T=$2
DASH=dash
export ASAN_OPTIONS=detect_leaks=0
run() { echo "# $*"; "$@"; echo "rc=$?"; }

echo "## demo 1: bridge mst show, MST off"
$IP link add br0 type bridge
$IP link add d0 type dummy
$IP link set d0 master br0
run $BRIDGE mst show
run $BRIDGE -j mst show
run $BRIDGE mst show dev d0
$IP link del d0
$IP link del br0

echo "## demo 1b: MST on, d0 in VLAN 10, d1 in none; then the other way round"
for first in d0 d1; do
	$IP link add br0 type bridge vlan_filtering 1 vlan_default_pvid 0 mst_enabled 1
	for d in d0 d1; do $IP link add $d type dummy; $IP link set $d master br0; done
	$BRIDGE vlan add dev $first vid 10
	echo "(VLAN 10 on $first only)"
	run $BRIDGE mst show
	$IP link del d0; $IP link del d1; $IP link del br0
done

echo "## demo 2: bridge -s vlan tunnelshow"
$IP link add br0 type bridge vlan_filtering 1
$IP link add vx0 type vxlan dstport 4789 external
$IP link set vx0 master br0
$BRIDGE link set dev vx0 vlan_tunnel on
$BRIDGE vlan add dev vx0 vid 10
$BRIDGE vlan add dev vx0 vid 10 tunnel_info id 100
run $BRIDGE vlan tunnelshow dev vx0
run $BRIDGE -s vlan tunnelshow dev vx0
run $BRIDGE -s -j vlan tunnelshow dev vx0
run $BRIDGE -s -d vlan tunnelshow dev vx0
run $BRIDGE -s vlan show dev vx0
$IP link del vx0
$IP link del br0

cd "$T" || exit 1
for t in tests/bridge/mst/show.t tests/bridge/vlan/tunnelshow_stats.t; do
	echo "## testsuite file $t"
	e=$(mktemp); o=$(mktemp); f=$(mktemp)
	IP=$IP BRIDGE=$BRIDGE STD_ERR=$e STD_OUT=$o ERRF=$f $DASH "$t"
	echo "test rc=$?"
	echo "rows failed: $(grep -c 'expected \[' "$f")"
	echo "## errf"; cat "$f"
	echo "## stdout"; cat "$o"
	echo "## stderr"; cat "$e"
	rm -f "$e" "$o" "$f"
	$IP link del br0 2>/dev/null; $IP link del vx0 2>/dev/null; $IP link del d0 2>/dev/null
done
