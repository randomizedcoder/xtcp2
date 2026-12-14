#!/bin/sh
# message-commands.sh TREE : the commands of the commit messages, as written. Run under unshare -rn.
PATH=$1/ip:$1/bridge:$PATH
r() { echo "# $*"; "$@" 2>&1; echo "rc $?"; }
echo "== patch 1"
r ip link add br0 type bridge vlan_filtering 1
r ip link add d0 type dummy
r ip link set d0 master br0
r bridge vlan add dev d0 vid 5
r bridge vlan show dev d0 vid abc
r bridge vlan tunnelshow dev d0 vid abc
r bridge vlan global show dev br0 vid abc
r bridge mdb show dev br0 vid abc
r bridge fdb show dev d0 vlan abc
r bridge vlan show dev d0 vid 4096
r bridge vlan show dev d0 vid 5
echo "== patch 2"
r ip link add vx0 type vxlan dstport 4789 external
r ip link set vx0 master br0
r bridge link set dev vx0 vlan_tunnel on
r bridge vlan add dev vx0 vid 10
r bridge vlan add dev vx0 vid 10 tunnel_info id 100
r bridge -s vlan tunnelshow dev vx0
r bridge vlan tunnelshow dev vx0
r bridge -s vlan show dev vx0
r bridge -s -d vlan tunnelshow dev vx0
r bridge -j -s vlan tunnelshow dev vx0
