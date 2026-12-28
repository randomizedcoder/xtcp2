#!/bin/sh
# build-san.sh DIR "SUBDIRS" : clang ASan+UBSan build. The flags go in EXTRA_CFLAGS, which is the
# variable the compile rule in config.mk reads. The conf dir is the tree's own etc/iproute2.
set -eu
PATH=/nix/store/7gmwi845j9w2a9vml9v8fcmldcjh7vdx-bison-3.8.2/bin:/nix/store/0v45b06l886mlbbw54y5pxgq1nh6pj6p-flex-2.6.4/bin:$PATH
CC=/nix/store/2lpivvfc9izw43sgwivn6kxjail5c560-clang-wrapper-21.1.8/bin/clang
export LDLIBS='-L/nix/store/g5r5v78yig5lf2srpcm1dwcnzs2g522v-libbpf-1.8.0/lib -lbpf'
export LDFLAGS='-fsanitize=address,undefined'
cd "$1"
make clean >/dev/null 2>&1 || true
cp /tmp/ipr-fix/config.mk .
make -j16 CC="$CC" SUBDIRS="$2" CONF_USR_DIR="$1/etc/iproute2" \
  EXTRA_CFLAGS='-fsanitize=address,undefined -g -O1 -fno-omit-frame-pointer -D_GNU_SOURCE'
