#!/bin/sh
# nic-guest.sh TAG BZIMAGE: run the checks in a guest that owns both ports.
# No sudo: uses libvirt (qemu:///system). Uploads the kernel and initramfs as
# two volumes in the default pool, starts the transient guest k3a-nic, saves
# its console to nic-guest-TAG.log, then deletes the two volumes.
set -e
D=$(cd "$(dirname "$0")" && pwd); V="virsh -c qemu:///system"
TAG=$1; BZ=$2; K=k3a-nic-bz-$TAG
up() { $V vol-delete --pool default "$1" >/dev/null 2>&1 || true
       $V vol-create-as default "$1" "$(stat -c %s "$2")" --format raw >/dev/null
       $V vol-upload --pool default "$1" "$2"; }
up $K "$BZ"; up k3a-nic-initrd.gz "$D/../nicvm/initrd-nic.gz"
sed "s/KERNEL/$K/" "$D/k3a-nic.xml" > "$D/k3a-nic-$TAG.xml"
$V create "$D/k3a-nic-$TAG.xml"
# the console ends when the guest powers off; 10 minute limit
timeout 600 script -qec "$V console k3a-nic" /dev/null | tr -d '\r' | sed -n '/=== uname/,/=== end/p' > "$D/nic-guest-$TAG.log" || true
$V destroy k3a-nic >/dev/null 2>&1 || true
$V vol-delete --pool default $K >/dev/null; $V vol-delete --pool default k3a-nic-initrd.gz >/dev/null
sleep 3; ip -br link show | grep -E "enp65s0f[01]" || echo "ports not back on the host yet"
