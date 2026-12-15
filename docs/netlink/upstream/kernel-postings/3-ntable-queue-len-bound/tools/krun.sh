#!/bin/sh
# krun.sh BZIMAGE: boot it (KVM), run the RT5 selftest, print the
# console. 2026-12-14: the patched and stock runs in verify/ were made
# with this command and tools/init as the initramfs /init (initrd
# built with: cp -r busybox-static/bin initrd/bin/ + init; chmod +x;
# cpio -o -H newc | gzip).
timeout 600 qemu-system-x86_64 -enable-kvm -m 2048 -nographic -no-reboot \
	-kernel "$1" -initrd /tmp/jw/rt5s/initrd.gz \
	-append "console=ttyS0 quiet panic=-1 rdinit=/init" \
	-virtfs local,path=/nix/store,mount_tag=store,security_model=none,readonly=on \
	-virtfs local,path=/tmp/jw/rt5s,mount_tag=scratch,security_model=none,readonly=on \
	2>&1 | sed -n '/=== uname/,/=== end/p'
