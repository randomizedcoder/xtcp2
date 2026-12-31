#!/bin/sh
# build.sh DIR MODE : MODE gccplain (no hardening at all), gcchard (FORTIFY 2 + stack protector),
# clang (plain), asan (clang ASan+UBSan). Flags go in EXTRA_CFLAGS, the variable config.mk reads.
set -eu
PATH=/nix/store/7gmwi845j9w2a9vml9v8fcmldcjh7vdx-bison-3.8.2/bin:/nix/store/0v45b06l886mlbbw54y5pxgq1nh6pj6p-flex-2.6.4/bin:$PATH
CLANG=/nix/store/2lpivvfc9izw43sgwivn6kxjail5c560-clang-wrapper-21.1.8/bin/clang
export LDLIBS='-L/nix/store/g5r5v78yig5lf2srpcm1dwcnzs2g522v-libbpf-1.8.0/lib -lbpf'
cd "$1"
make clean >/dev/null 2>&1 || true
cp /tmp/ipr-fix/config.mk .
case "$2" in
gccplain) export NIX_HARDENING_ENABLE=""; CC=gcc; X='-U_FORTIFY_SOURCE -fno-stack-protector' ;;
gcchard)  CC=gcc; X='-D_FORTIFY_SOURCE=2 -fstack-protector-strong' ;;
clang)    export NIX_HARDENING_ENABLE=""; CC=$CLANG; X='-U_FORTIFY_SOURCE -fno-stack-protector -D_GNU_SOURCE' ;;
asan)     CC=$CLANG; export LDFLAGS='-fsanitize=address,undefined'
          X='-fsanitize=address,undefined -g -O1 -fno-omit-frame-pointer -D_GNU_SOURCE' ;;
esac
make -j16 CC="$CC" SUBDIRS="lib ip tc bridge genl" CONF_USR_DIR="$1/etc/iproute2" EXTRA_CFLAGS="$X"
