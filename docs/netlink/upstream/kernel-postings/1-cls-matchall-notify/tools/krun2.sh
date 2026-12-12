#!/bin/sh
# krun.sh BZIMAGE : boot it, run ktest.sh, print the console
S=/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad
timeout 900 qemu-system-x86_64 -enable-kvm -m 2048 -nographic -no-reboot -kernel "$1" -initrd $S/initrd2.gz \
 -append "console=ttyS0 quiet panic=-1 rdinit=/init" \
 -virtfs local,path=/nix/store,mount_tag=store,security_model=none,readonly=on \
 -virtfs local,path=$S,mount_tag=scratch,security_model=none,readonly=on 2>&1 | sed -n '/=== uname/,/=== end/p'
