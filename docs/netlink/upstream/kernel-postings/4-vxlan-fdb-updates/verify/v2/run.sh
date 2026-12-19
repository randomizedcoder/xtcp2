bash /scratch/k3a/demo.sh; echo "demo-exit=$?"
cd /scratch/v2vx
echo "=== test_vxlan_fdb_changelink.sh"
bash test_vxlan_fdb_changelink.sh 2>&1 | grep -E 'TEST|obtain'; echo "changelink done"
echo "=== fdb_flush.sh"
bash fdb_flush.sh 2>&1 | grep -E 'FAIL|Tests|SKIP' | tail -8
echo "=== fib_nexthops.sh FDB cases"
bash fib_nexthops.sh -t "ipv4_fdb_grp_fcnal ipv6_fdb_grp_fcnal" 2>&1 | grep -E 'FAIL|Tests'
