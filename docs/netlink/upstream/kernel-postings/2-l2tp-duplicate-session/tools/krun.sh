#!/bin/sh
# krun.sh BZIMAGE : boot it, run $S/ktest.sh, print the console between the markers
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/13c6ac6e-b45c-49a9-933a-9481ce3a43f9/scratchpad
timeout 600 qemu-system-x86_64 -enable-kvm -cpu host -m 3072 -nographic -no-reboot -kernel "$1" -initrd $S/initrd.gz \
 -append "console=ttyS0 quiet panic=-1 rdinit=/init" \
 -virtfs local,path=/nix/store,mount_tag=store,security_model=none,readonly=on \
 -virtfs local,path=$S,mount_tag=scratch,security_model=none,readonly=on 2>&1 | tr -d '\r' | sed -n '/=== uname/,/=== end/p'
