#!/bin/bash
# extack-demo.sh: print the error for each refused setting and the
# hairpin flag afterwards.
ip netns add demo
ip -n demo link add br0 type bridge
ip -n demo link set dev br0 up
ip -n demo link add p1 type dummy
ip -n demo link add p3 type dummy
ip -n demo link set dev p1 up master br0
for s in "cost 70000" "priority 64" "state 5" "mcast_router 4" \
	 "group_fwd_mask 2" "backup_port p3" "backup_port p1"; do
	echo "\$ ip link set dev p1 type bridge_slave hairpin on $s"
	# shellcheck disable=SC2086
	ip -n demo link set dev p1 type bridge_slave hairpin on $s
	echo "rc=$? hairpin=$(ip -n demo -j -d link show dev p1 |
		jq -r '.[0].linkinfo.info_slave_data.hairpin')"
	ip -n demo link set dev p1 type bridge_slave hairpin off
done
