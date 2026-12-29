#!/bin/sh
# Run in the guest by the initrd; the run that made the logs had no shebang and no "|| exit 1".
bash /scratch/k1/demo.sh; echo "demo-exit=$?"
cd /scratch/k1/st/net || exit 1
echo "=== rtnetlink.sh bridge cases"
bash rtnetlink.sh -t "kci_test_bridge kci_test_bridge_promisc_netlink kci_test_bridge_promisc_sysfs kci_test_bridge_parent_id" 2>&1 | grep -E 'PASS|FAIL|SKIP'
