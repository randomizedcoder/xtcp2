#!/bin/sh
# va-msan.sh TREE : build lib/ with clang MemorySanitizer and run the boundary test and dump
V=/home/das/Downloads/xtcp2/docs/netlink/upstream/next-postings/series-2-lib-overflow
cd "$1" || exit 1
PKG_CONFIG_PATH=/nix/store/k213swd7crjmz075h4pzrgglsf57bpji-libmnl-1.0.5-dev/lib/pkgconfig nix shell nixpkgs#clang nixpkgs#gnumake nixpkgs#pkg-config nixpkgs#bison nixpkgs#flex nixpkgs#libmnl nixpkgs#libmnl.dev -c sh -c '
[ -f config.mk ] || CC=clang ./configure >/dev/null 2>&1
make -j16 SUBDIRS=lib CC=clang CCOPTS="-O1 -g -fsanitize=memory -fno-omit-frame-pointer" 2>&1 | grep -E "error:"
for p in boundary-test:bt-msan verify/dump:dump-msan; do
clang -O1 -g -fsanitize=memory -fno-omit-frame-pointer -Iinclude -Iinclude/uapi '$V'/${p%%:*}.c lib/libutil.a lib/libnetlink.a -L/nix/store/jrv8c12l249m8xacb6vbgsbjzjk1z79h-libmnl-1.0.5/lib -lmnl -lm -o ${p#*:} || exit 1; done'
MSAN_OPTIONS=halt_on_error=0 ./bt-msan > bt-msan.out 2> bt-msan.err; echo "boundary rc=$? msan reports=$(grep -c 'WARNING: MemorySanitizer' bt-msan.err)"
