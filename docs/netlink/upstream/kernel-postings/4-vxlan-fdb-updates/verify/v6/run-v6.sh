#!/bin/sh
# run-v6.sh: all runs on the two net-next images; logs in v6log/
S=${S:?set S to the scratch directory}
cd $S; mkdir -p v6log
clean() { sed 's/\x1b\[[0-9;]*[a-zA-Z]//g; s/\r//g'; }
for k in stock vx; do
	n=$k; [ $k = vx ] && n=patched
	timeout 900 sh krun6.sh kimg/bz-v6-$k run-k3a6.sh x 2>&1 | clean > v6log/fwd-nn-$n.txt
	timeout 900 sh krun6.sh kimg/bz-v6-$k run-frr.sh x 2>&1 | cut -c1-400 | clean > v6log/frr-nn-$n.log
	timeout 3000 sh krun6.sh kimg/bz-v6-$k run-k3a8.sh test_vxlan_fdb_changelink.sh,fdb_flush.sh,test_vxlan_vnifiltering.sh,test_vxlan_under_vrf.sh,test_vxlan_nolocalbypass.sh,fib_nexthops.sh,forwarding/vxlan_bridge_1d.sh,forwarding/vxlan_bridge_1q.sh,test_vxlan_mdb.sh 2>&1 | clean > v6log/selftest-nn-$n.txt
done
echo done
# 2026-12-21: the selftest logs kept here come from one VM at a time, in three runs per kernel:
#   test_vxlan_fdb_changelink.sh,fdb_flush.sh,test_vxlan_vnifiltering.sh,test_vxlan_under_vrf.sh,test_vxlan_nolocalbypass.sh,fib_nexthops.sh
#   forwarding/vxlan_bridge_1d.sh,forwarding/vxlan_bridge_1q.sh
#   test_vxlan_mdb.sh
