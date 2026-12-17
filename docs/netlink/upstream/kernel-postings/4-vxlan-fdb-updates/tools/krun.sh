#!/bin/sh
# krun.sh BZIMAGE: boot it (KVM), run the K63/K69 vxlan fdb selftest,
# print the console. The patched and stock runs in verify/ were made
# with this command and /tmp/jw/kvxs/initrd.gz as the initramfs /init.
timeout 600 qemu-system-x86_64 -enable-kvm -m 2048 -nographic -no-reboot \
	-kernel "$1" -initrd /tmp/jw/kvxs/initrd.gz \
	-append "console=ttyS0 quiet panic=-1 rdinit=/init" \
	-virtfs local,path=/nix/store,mount_tag=store,security_model=none,readonly=on \
	-virtfs local,path=/tmp/jw/kvxs,mount_tag=scratch,security_model=none,readonly=on \
	2>&1 | sed -n '/=== uname/,/=== end/p'
