#!/bin/sh
# Run in the guest by the initrd; the run that made the logs had no shebang and no "|| exit 1".
cd /scratch/k4/st/net || exit 1
bash ntable_queue.sh; echo "ntable_queue-exit=$?"
echo "=== commands from the message"
ip link add d0 type dummy; ip link set d0 up
for q in 2055009 4294967295 1027504 1027505; do
	echo "# ip ntable change name arp_cache dev d0 queue $q"
	ip ntable change name arp_cache dev d0 queue $q; echo "rc=$?"
	ip ntable show name arp_cache dev d0 | grep -o 'queue [0-9]*'
	sysctl net.ipv4.neigh.d0.unres_qlen_bytes
done
echo "# sysctl -w net.ipv4.neigh.d0.unres_qlen=1027505"
sysctl -w net.ipv4.neigh.d0.unres_qlen=1027505; echo "rc=$?"
