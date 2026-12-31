#!/bin/sh
# krun5.sh BZIMAGE SCRIPT TESTS: like krun3.sh, 4 CPUs, 4G, 40 min, tests=a,b,c
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/13c6ac6e-b45c-49a9-933a-9481ce3a43f9/scratchpad
timeout 7200 qemu-system-x86_64 -enable-kvm -smp 5 -m 4096 -nographic -no-reboot \
	-kernel "$1" -initrd $S/initrd3.gz \
	-append "console=ttyS0 quiet panic=-1 rdinit=/init krun=$2 tests=$3" \
	-virtfs local,path=/nix/store,mount_tag=store,security_model=none,readonly=on \
	-virtfs local,path=$S/vm3,mount_tag=scratch,security_model=none,readonly=on \
	2>&1 | sed -n '/=== uname/,/=== end/p'
