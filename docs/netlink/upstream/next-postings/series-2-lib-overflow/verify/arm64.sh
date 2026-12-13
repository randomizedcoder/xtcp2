#!/bin/sh
# va-a64.sh TREE INPUTS : cross-build lib/ for arm64, run boundary test and dump under qemu-aarch64
V=/home/das/Downloads/xtcp2/docs/netlink/upstream/next-postings/series-2-lib-overflow
IN=$2
cd "$1" || exit 1
nix shell nixpkgs#pkgsCross.aarch64-multiplatform.stdenv.cc nixpkgs#qemu-user nixpkgs#gnumake nixpkgs#pkg-config nixpkgs#bison nixpkgs#flex -c sh -c '
X=aarch64-unknown-linux-gnu-
[ -f config.mk ] || CC=${X}gcc AR=${X}ar ./configure >/dev/null 2>&1
make -j16 SUBDIRS=lib CC=${X}gcc AR=${X}ar CCOPTS="-O2 -g" 2>&1 | grep -E "error:"
for p in boundary-test:bt-a64 verify/dump:dump-a64; do
${X}gcc -O2 -Iinclude -Iinclude/uapi '$V'/${p%%:*}.c lib/libutil.a lib/libnetlink.a -lm -o ${p#*:} || exit 1; done
qemu-aarch64 ./bt-a64 > bt-a64.out 2>&1; echo "a64 boundary rc=$?"
qemu-aarch64 ./dump-a64 < '$IN' > dump-a64.out 2>dump-a64.err; echo "a64 dump rc=$? rows=$(wc -l < dump-a64.out)"'
grep -h HAVE_MNL config.mk
