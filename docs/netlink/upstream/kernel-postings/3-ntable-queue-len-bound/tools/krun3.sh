#!/bin/sh
# krun3.sh BZIMAGE SCRIPT: boot it (KVM), run vm3/SCRIPT, dump dmesg warnings
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/13c6ac6e-b45c-49a9-933a-9481ce3a43f9/scratchpad
timeout 900 qemu-system-x86_64 -enable-kvm -m 2048 -nographic -no-reboot \
	-kernel "$1" -initrd $S/initrd3.gz \
	-append "console=ttyS0 quiet panic=-1 rdinit=/init krun=$2" \
	-virtfs local,path=/nix/store,mount_tag=store,security_model=none,readonly=on \
	-virtfs local,path=$S/vm3,mount_tag=scratch,security_model=none,readonly=on \
	2>&1 | sed -n '/=== uname/,/=== end/p'
