#!/bin/sh
# krun.sh BZIMAGE: boot it (KVM), run the selftest and the extack demo, dump dmesg warnings
timeout 600 qemu-system-x86_64 -enable-kvm -m 2048 -nographic -no-reboot \
	-kernel "$1" -initrd $S/initrd2.gz \
	-append "console=ttyS0 quiet panic=-1 rdinit=/init" \
	-virtfs local,path=/nix/store,mount_tag=store,security_model=none,readonly=on \
	-virtfs local,path=$S/vm,mount_tag=scratch,security_model=none,readonly=on \
	2>&1 | sed -n '/=== uname/,/=== end/p'
