bash /scratch/k3a3/example.sh
cd /scratch/k3a3
for t in test_vxlan_fdb_changelink.sh mutant-new.sh mutant-old.sh; do
echo "=== $t"; bash $t 2>&1 | grep -E 'TEST|after|did not|expected|accepted|failed'
done
