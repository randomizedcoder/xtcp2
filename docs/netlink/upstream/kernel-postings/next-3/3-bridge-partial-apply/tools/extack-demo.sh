#!/bin/bash
# extack-demo.sh: show the refusal message for the K25 reproducer
# under this kernel. (bridge cost 70000 is ERANGE both before and
# after the fix; the difference is the extack text and whether the
# earlier hairpin flag was already applied.)
set -x
ip netns add demo
ip -n demo link add br0 type bridge
ip -n demo link add p1 type dummy
ip -n demo link set dev p1 up master br0
ip -n demo link set dev p1 type bridge_slave hairpin on cost 70000
echo "cost-rc=$?"
ip -n demo -j -d link show dev p1 | jq -r '.[0].linkinfo.info_slave_data.hairpin'
ip -n demo link add p2 type dummy
ip -n demo link set dev p2 up master br0
ip -n demo link set dev p1 type bridge_slave hairpin on backup_port 99
echo "backup-rc=$?"
ip -n demo -j -d link show dev p1 | jq -r '.[0].linkinfo.info_slave_data.hairpin'
