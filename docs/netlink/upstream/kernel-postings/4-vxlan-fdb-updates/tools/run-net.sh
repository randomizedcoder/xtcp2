cd /scratch/net
bash test_vxlan_fdb_src_vni.sh; echo "src_vni-exit=$?"
echo "=== demo"
ip link add vx0 type vxlan id 100 dstport 4789 nolearning
set -x
bridge fdb add 02:00:00:00:0b:01 dev vx0 self dst 192.0.2.1 src_vni 300
bridge fdb get 02:00:00:00:0b:01 dev vx0 self
bridge fdb del 02:00:00:00:0b:01 dev vx0 self
bridge fdb del 02:00:00:00:0b:01 dev vx0 self src_vni 300
bridge fdb add 02:00:00:00:0b:01 dev vx0 self dst 192.0.2.2
bridge fdb show dev vx0
set +x
ip link del vx0
echo "=== other tests"
bash fdb_flush.sh 2>&1 | tail -4; echo "fdb_flush-exit=$?"
bash test_vxlan_fdb_changelink.sh; echo "changelink-exit=$?"
bash fib_nexthops.sh -t "ipv4_fdb_grp_fcnal ipv6_fdb_grp_fcnal" 2>&1 | tail -5
