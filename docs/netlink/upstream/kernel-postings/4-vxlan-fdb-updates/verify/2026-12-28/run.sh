#!/bin/sh
# Run in the guest by the initrd; the run that made the logs had no shebang and no "|| exit 1".
cd /scratch/k3b/st/net || exit 1
bash fib_nexthops.sh -t "ipv4_fdb_grp_fcnal ipv6_fdb_grp_fcnal" 2>&1; echo "fib_nexthops-exit=$?"
echo "=== demo"
ip link add vx0 type vxlan id 100 dstport 4789 nolearning
ip nexthop add id 1 via 192.0.2.254 fdb
ip nexthop add id 10 group 1 fdb
set -x
bridge fdb add 02:00:00:00:0b:02 dev vx0 self nhid 10
bridge fdb replace 02:00:00:00:0b:02 dev vx0 self dst 192.0.2.9
bridge fdb replace 02:00:00:00:0b:02 dev vx0 self static
bridge fdb show dev vx0
bridge fdb add 02:00:00:00:0b:03 dev vx0 self dst 192.0.2.3
bridge fdb replace 02:00:00:00:0b:03 dev vx0 self nhid 10
set +x
bash test_vxlan_fdb_changelink.sh; echo "changelink-exit=$?"
