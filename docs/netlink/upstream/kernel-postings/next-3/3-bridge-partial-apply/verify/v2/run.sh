bash /scratch/k1/demo.sh; echo "demo-exit=$?"
cd /scratch/v2br
echo "=== rtnetlink.sh bridge cases"
bash rtnetlink.sh -t "kci_test_bridge kci_test_bridge_promisc_netlink kci_test_bridge_promisc_sysfs kci_test_bridge_parent_id" 2>&1 | grep -E 'PASS|FAIL|SKIP'
